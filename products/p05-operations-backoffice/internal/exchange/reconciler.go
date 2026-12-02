package exchange

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const exchangeReconcilerAdvisoryLockID int64 = 0x4e553534_45584348 // "NU54EXCH"

// Discrepancy describes a mismatch or completion lag detected by the Reconciler.
type Discrepancy struct {
	OrderID    string    `json:"orderId"`
	Direction  string    `json:"direction"` // "forward" | "reverse"
	State      string    `json:"state"`
	Reason     string    `json:"reason"`
	AgeSeconds int64     `json:"ageSeconds"`
	DetectedAt time.Time `json:"detectedAt"`
}

// ReconcileReport summarizes one ReconcileOnce sweep.
type ReconcileReport struct {
	CheckedAt          time.Time     `json:"checkedAt"`
	ForwardRetried     int           `json:"forwardRetried"`
	ReverseRetried     int           `json:"reverseRetried"`
	CircuitBreakerTrip bool          `json:"circuitBreakerTripped"`
	Skipped            bool          `json:"skipped,omitempty"`
	Discrepancies      []Discrepancy `json:"discrepancies"`
}

// Reconciler monitors in-flight forward & reverse swaps, retries stuck payouts idempotently,
// and trips the CircuitBreaker automatically whenever completion lag exceeds MaxCompletionLag (6h).
type Reconciler struct {
	store            Store
	relayer          *Relayer
	breaker          *CircuitBreaker
	maxCompletionLag time.Duration
	chainviewURL     string
	httpClient       *http.Client
	clock            func() time.Time

	runMu      sync.Mutex // non-overlapping single-runner guard
	mu         sync.RWMutex
	lastReport ReconcileReport
}

// NewReconciler creates a Reconciler bound to Store, Relayer, and CircuitBreaker.
func NewReconciler(
	store Store,
	relayer *Relayer,
	breaker *CircuitBreaker,
	maxCompletionLag time.Duration,
	chainviewURL string,
	clock func() time.Time,
) *Reconciler {
	if maxCompletionLag <= 0 {
		maxCompletionLag = DefaultMaxCompletionLag
	}
	if clock == nil {
		clock = time.Now
	}
	return &Reconciler{
		store:            store,
		relayer:          relayer,
		breaker:          breaker,
		maxCompletionLag: maxCompletionLag,
		chainviewURL:     strings.TrimRight(chainviewURL, "/"),
		httpClient:       &http.Client{Timeout: 3 * time.Second},
		clock:            clock,
	}
}

// LastReport returns the latest reconciliation snapshot for /v2/operations/exchange/overview.
func (rec *Reconciler) LastReport() ReconcileReport {
	rec.mu.RLock()
	defer rec.mu.RUnlock()
	out := rec.lastReport
	out.Discrepancies = append([]Discrepancy(nil), rec.lastReport.Discrepancies...)
	return out
}

// ReconcileOnce scans open orders, re-drives stuck in-flight payouts, and trips the circuit breaker
// if any open deposit or locked redeem exceeds MaxCompletionLag (6 hours).
// Overlapping invocations skip immediately so concurrent ticks cannot double-submit.
func (rec *Reconciler) ReconcileOnce(ctx context.Context) (ReconcileReport, error) {
	if !rec.runMu.TryLock() {
		skipped := rec.LastReport()
		skipped.Skipped = true
		return skipped, nil
	}
	defer rec.runMu.Unlock()

	if pgStore, ok := rec.store.(*PostgresStore); ok && pgStore != nil && pgStore.DB != nil {
		conn, err := pgStore.DB.Acquire(ctx)
		if err != nil {
			return rec.LastReport(), err
		}
		var acquired bool
		if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, exchangeReconcilerAdvisoryLockID).Scan(&acquired); err != nil {
			conn.Release()
			return rec.LastReport(), err
		}
		if !acquired {
			conn.Release()
			skipped := rec.LastReport()
			skipped.Skipped = true
			return skipped, nil
		}
		defer func() {
			unlockCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_, _ = conn.Exec(unlockCtx, `SELECT pg_advisory_unlock($1)`, exchangeReconcilerAdvisoryLockID)
			conn.Release()
		}()
	}

	now := rec.clock().UTC()
	report := ReconcileReport{
		CheckedAt:     now,
		Discrepancies: []Discrepancy{},
	}

	forwards, err := rec.store.ListForwardOrders(ctx, 200)
	if err != nil {
		return report, err
	}
	for _, o := range forwards {
		switch o.State {
		case "deposited", "witnessed", "won_paid":
			age := now.Sub(o.CreatedAt)
			if age >= rec.maxCompletionLag {
				reason := fmt.Sprintf("completion lag %s >= %s on forward deposit %s (state=%s)", age.Round(time.Second), rec.maxCompletionLag, o.DepositID, o.State)
				rec.breaker.Trip(ctx, reason)
				report.CircuitBreakerTrip = true
				report.Discrepancies = append(report.Discrepancies, Discrepancy{
					OrderID:    o.DepositID,
					Direction:  "forward",
					State:      o.State,
					Reason:     reason,
					AgeSeconds: int64(age.Seconds()),
					DetectedAt: now,
				})
			}
			// Even if the breaker tripped, continue settling in-flight deposits!
			if rec.relayer != nil {
				if updated, sErr := rec.relayer.ReconcileForward(ctx, o.DepositID); sErr == nil && updated.State != o.State {
					report.ForwardRetried++
				}
			}
		}
	}

	reverses, err := rec.store.ListReverseOrders(ctx, 200)
	if err != nil {
		return report, err
	}
	for _, o := range reverses {
		switch o.State {
		case "won_locked_8283", "witnessed":
			age := now.Sub(o.CreatedAt)
			if age >= rec.maxCompletionLag {
				reason := fmt.Sprintf("completion lag %s >= %s on reverse redeem %s (state=%s)", age.Round(time.Second), rec.maxCompletionLag, o.RedeemID, o.State)
				rec.breaker.Trip(ctx, reason)
				report.CircuitBreakerTrip = true
				report.Discrepancies = append(report.Discrepancies, Discrepancy{
					OrderID:    o.RedeemID,
					Direction:  "reverse",
					State:      o.State,
					Reason:     reason,
					AgeSeconds: int64(age.Seconds()),
					DetectedAt: now,
				})
			}
			if rec.relayer != nil {
				if updated, sErr := rec.relayer.ReconcileReverse(ctx, o.RedeemID); sErr == nil && (updated.State != o.State || updated.TxHash11155111 != o.TxHash11155111) {
					report.ReverseRetried++
				}
			}
		}
	}

	if rec.chainviewURL != "" {
		rec.checkChainviewDiscrepancies(ctx, forwards, &report, now)
	}

	rec.mu.Lock()
	rec.lastReport = report
	rec.mu.Unlock()
	return report, nil
}

func (rec *Reconciler) checkChainviewDiscrepancies(ctx context.Context, forwards []ChargeSwapOrder, report *ReconcileReport, now time.Time) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rec.chainviewURL+"/v2/explorer/exchange", nil)
	if err != nil {
		return
	}
	resp, err := rec.httpClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	var view struct {
		Deposits []struct {
			DepositID string `json:"depositId"`
			State     string `json:"state"`
		} `json:"deposits"`
	}
	if json.NewDecoder(resp.Body).Decode(&view) != nil {
		return
	}
	local := make(map[string]ChargeSwapOrder, len(forwards))
	for _, f := range forwards {
		local[strings.ToLower(f.DepositID)] = f
	}
	for _, d := range view.Deposits {
		id := strings.ToLower(d.DepositID)
		cur, exists := local[id]
		if !exists {
			report.Discrepancies = append(report.Discrepancies, Discrepancy{
				OrderID:    id,
				Direction:  "forward",
				State:      "missing_local",
				Reason:     "on-chain deposit indexed in P07 missing from P05 ledger",
				DetectedAt: now,
			})
			continue
		}
		if d.State == "open" && cur.State == "completed" {
			report.Discrepancies = append(report.Discrepancies, Discrepancy{
				OrderID:    id,
				Direction:  "forward",
				State:      cur.State,
				Reason:     "P05 marks completed while P07 finalized view still shows open",
				DetectedAt: now,
			})
		}
	}
}

// Run executes ReconcileOnce on a fixed cadence until ctx is cancelled.
func (rec *Reconciler) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, _ = rec.ReconcileOnce(ctx)
		}
	}
}
