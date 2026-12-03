package exchange

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrOrderNotFound = errors.New("exchange: order not found")
)

// ChargeSwapOrder tracks a forward top-up (Sepolia USDC -> StableNet KRWC).
type ChargeSwapOrder struct {
	DepositID        string          `json:"depositId"`
	BoardAddr        string          `json:"boardAddr"`
	PayerAddr        string          `json:"payerAddr"`
	USDCAmount       string          `json:"usdcAmount"`
	WonAmount        string          `json:"wonAmount"`
	Rate             string          `json:"rate"`
	QuoteExpiry      time.Time       `json:"quoteExpiry"`
	QuoterSig        string          `json:"quoterSig"`
	QuotePayload     json.RawMessage `json:"quotePayload,omitempty"`
	TxHash11155111   string          `json:"txHash11155111,omitempty"`
	TxHash8283       string          `json:"txHash8283,omitempty"`
	WitnessBlockHash string          `json:"witnessBlockHash,omitempty"`
	State            string          `json:"state"`
	ErrorReason      string          `json:"errorReason,omitempty"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
}

// RedeemSwapOrder tracks a reverse trip-end swap (StableNet KRWC -> Sepolia USDC).
type RedeemSwapOrder struct {
	RedeemID           string          `json:"redeemId"`
	OriginDepositID    string          `json:"originDepositId,omitempty"`
	BoardAddr          string          `json:"boardAddr"`
	BeneficiaryAddr    string          `json:"beneficiaryAddr"`
	WonAmount          string          `json:"wonAmount"`
	USDCAmount         string          `json:"usdcAmount"`
	Rate               string          `json:"rate"`
	QuoteExpiry        time.Time       `json:"quoteExpiry"`
	QuoterSig          string          `json:"quoterSig"`
	QuotePayload       json.RawMessage `json:"quotePayload,omitempty"`
	TxHash8283         string          `json:"txHash8283,omitempty"`
	CompleteTxHash8283 string          `json:"completeTxHash8283,omitempty"`
	TxHash11155111     string          `json:"txHash11155111,omitempty"`
	WitnessBlockHash   string          `json:"witnessBlockHash,omitempty"`
	State              string          `json:"state"`
	ErrorReason        string          `json:"errorReason,omitempty"`
	CreatedAt          time.Time       `json:"createdAt"`
	UpdatedAt          time.Time       `json:"updatedAt"`
}

// DailyUsage reports rolling 24h won usage in 0.01 won units.
type DailyUsage struct {
	BoardWon *big.Int
	PayerWon *big.Int
	TotalWon *big.Int
}

// Store persists exchange orders, circuit breaker state, and limit counters.
type Store interface {
	SaveForwardOrder(ctx context.Context, order ChargeSwapOrder) error
	UpdateForwardState(ctx context.Context, depositID, state, tx11155111, tx8283, witnessBlock, errReason string) (ChargeSwapOrder, error)
	GetForwardOrder(ctx context.Context, depositID string) (ChargeSwapOrder, error)
	ListForwardOrders(ctx context.Context, limit int) ([]ChargeSwapOrder, error)

	SaveReverseOrder(ctx context.Context, order RedeemSwapOrder) error
	UpdateReverseState(ctx context.Context, redeemID, state, tx8283, tx11155111, witnessBlock, errReason string) (RedeemSwapOrder, error)
	GetReverseOrder(ctx context.Context, redeemID string) (RedeemSwapOrder, error)
	ListReverseOrders(ctx context.Context, limit int) ([]RedeemSwapOrder, error)

	SaveCircuitBreaker(ctx context.Context, state CircuitBreakerState) error
	LoadCircuitBreaker(ctx context.Context, providerAddr common.Address) (*CircuitBreakerState, error)

	HasCompletedPair(ctx context.Context, payer, board common.Address) (bool, error)
	DailyForwardUsage(ctx context.Context, board, payer common.Address, now time.Time) (DailyUsage, error)
}

// ActiveQuoteCounter is an optional Store extension counting active unsubmitted quotes
// per board address to prevent quote-table exhaustion (H-05).
type ActiveQuoteCounter interface {
	CountActiveQuotesForBoard(ctx context.Context, board common.Address, now time.Time) (int, error)
}

// MemoryStore implements Store in memory for standalone dev mode and unit tests.
type MemoryStore struct {
	mu       sync.RWMutex
	forwards map[string]ChargeSwapOrder
	reverses map[string]RedeemSwapOrder
	breakers map[string]CircuitBreakerState
	clock    func() time.Time
}

// NewMemoryStore initializes a thread-safe in-memory exchange store.
func NewMemoryStore(clock func() time.Time) *MemoryStore {
	if clock == nil {
		clock = time.Now
	}
	return &MemoryStore{
		forwards: make(map[string]ChargeSwapOrder),
		reverses: make(map[string]RedeemSwapOrder),
		breakers: make(map[string]CircuitBreakerState),
		clock:    clock,
	}
}

func (m *MemoryStore) SaveForwardOrder(_ context.Context, order ChargeSwapOrder) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := strings.ToLower(order.DepositID)
	order.DepositID = id
	order.BoardAddr = strings.ToLower(order.BoardAddr)
	order.PayerAddr = strings.ToLower(order.PayerAddr)
	now := m.clock().UTC()
	if order.CreatedAt.IsZero() {
		order.CreatedAt = now
	}
	order.UpdatedAt = now
	m.forwards[id] = order
	return nil
}

func (m *MemoryStore) UpdateForwardState(_ context.Context, depositID, state, tx11155111, tx8283, witnessBlock, errReason string) (ChargeSwapOrder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := strings.ToLower(depositID)
	cur, ok := m.forwards[id]
	if !ok {
		return ChargeSwapOrder{}, ErrOrderNotFound
	}
	cur.State = state
	if tx11155111 != "" {
		cur.TxHash11155111 = strings.ToLower(tx11155111)
	}
	if tx8283 != "" {
		cur.TxHash8283 = strings.ToLower(tx8283)
	}
	if witnessBlock != "" {
		cur.WitnessBlockHash = strings.ToLower(witnessBlock)
	}
	cur.ErrorReason = errReason
	cur.UpdatedAt = m.clock().UTC()
	m.forwards[id] = cur
	return cur, nil
}

func (m *MemoryStore) GetForwardOrder(_ context.Context, depositID string) (ChargeSwapOrder, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	cur, ok := m.forwards[strings.ToLower(depositID)]
	if !ok {
		return ChargeSwapOrder{}, ErrOrderNotFound
	}
	return cur, nil
}

func (m *MemoryStore) ListForwardOrders(_ context.Context, limit int) ([]ChargeSwapOrder, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := make([]ChargeSwapOrder, 0, len(m.forwards))
	for _, o := range m.forwards {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].DepositID > out[j].DepositID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryStore) SaveReverseOrder(_ context.Context, order RedeemSwapOrder) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := strings.ToLower(order.RedeemID)
	order.RedeemID = id
	order.OriginDepositID = strings.ToLower(order.OriginDepositID)
	order.BoardAddr = strings.ToLower(order.BoardAddr)
	order.BeneficiaryAddr = strings.ToLower(order.BeneficiaryAddr)
	now := m.clock().UTC()
	if order.CreatedAt.IsZero() {
		order.CreatedAt = now
	}
	order.UpdatedAt = now
	m.reverses[id] = order
	return nil
}

func (m *MemoryStore) UpdateReverseState(_ context.Context, redeemID, state, tx8283, tx11155111, witnessBlock, errReason string) (RedeemSwapOrder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := strings.ToLower(redeemID)
	cur, ok := m.reverses[id]
	if !ok {
		return RedeemSwapOrder{}, ErrOrderNotFound
	}
	cur.State = state
	if tx8283 != "" {
		cur.TxHash8283 = strings.ToLower(tx8283)
	}
	if tx11155111 != "" {
		cur.TxHash11155111 = strings.ToLower(tx11155111)
	}
	if witnessBlock != "" {
		cur.WitnessBlockHash = strings.ToLower(witnessBlock)
	}
	cur.ErrorReason = errReason
	cur.UpdatedAt = m.clock().UTC()
	m.reverses[id] = cur
	return cur, nil
}

func (m *MemoryStore) GetReverseOrder(_ context.Context, redeemID string) (RedeemSwapOrder, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	cur, ok := m.reverses[strings.ToLower(redeemID)]
	if !ok {
		return RedeemSwapOrder{}, ErrOrderNotFound
	}
	return cur, nil
}

func (m *MemoryStore) ListReverseOrders(_ context.Context, limit int) ([]RedeemSwapOrder, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := make([]RedeemSwapOrder, 0, len(m.reverses))
	for _, o := range m.reverses {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].RedeemID > out[j].RedeemID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryStore) SaveCircuitBreaker(_ context.Context, state CircuitBreakerState) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.breakers[strings.ToLower(state.ProviderAddr)] = state
	return nil
}

func (m *MemoryStore) LoadCircuitBreaker(_ context.Context, providerAddr common.Address) (*CircuitBreakerState, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	st, ok := m.breakers[strings.ToLower(providerAddr.Hex())]
	if !ok {
		return nil, nil
	}
	cp := st
	return &cp, nil
}

func (m *MemoryStore) HasCompletedPair(_ context.Context, payer, board common.Address) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	pHex := strings.ToLower(payer.Hex())
	bHex := strings.ToLower(board.Hex())
	for _, o := range m.forwards {
		if o.PayerAddr == pHex && o.BoardAddr == bHex && (o.State == "won_paid" || o.State == "completed") {
			return true, nil
		}
	}
	return false, nil
}

func (m *MemoryStore) DailyForwardUsage(_ context.Context, board, payer common.Address, now time.Time) (DailyUsage, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	cutoff := now.Add(-24 * time.Hour)
	bHex := strings.ToLower(board.Hex())
	pHex := strings.ToLower(payer.Hex())
	usage := DailyUsage{BoardWon: new(big.Int), PayerWon: new(big.Int), TotalWon: new(big.Int)}
	for _, o := range m.forwards {
		if o.CreatedAt.Before(cutoff) {
			continue
		}
		switch o.State {
		case "deposited", "witnessed", "won_paid", "completed":
		default:
			// Exclude unsubmitted/expired 'quoted', 'failed', and 'refunded' rows (H-05).
			continue
		}
		amt, ok := new(big.Int).SetString(o.WonAmount, 10)
		if !ok {
			continue
		}
		usage.TotalWon.Add(usage.TotalWon, amt)
		if o.BoardAddr == bHex {
			usage.BoardWon.Add(usage.BoardWon, amt)
		}
		if o.PayerAddr == pHex {
			usage.PayerWon.Add(usage.PayerWon, amt)
		}
	}
	return usage, nil
}

func (m *MemoryStore) CountActiveQuotesForBoard(_ context.Context, board common.Address, now time.Time) (int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	bHex := strings.ToLower(board.Hex())
	count := 0
	for _, o := range m.forwards {
		if o.BoardAddr == bHex && o.State == "quoted" && o.QuoteExpiry.After(now) {
			count++
		}
	}
	for _, o := range m.reverses {
		if o.BoardAddr == bHex && o.State == "quoted" && o.QuoteExpiry.After(now) {
			count++
		}
	}
	return count, nil
}

// PostgresStore persists exchange state through migration 131 SECURITY DEFINER functions.
type PostgresStore struct {
	DB *pgxpool.Pool
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

type pgChargeSwapRow struct {
	DepositID        string          `json:"deposit_id"`
	BoardAddr        string          `json:"board_addr"`
	PayerAddr        string          `json:"payer_addr"`
	USDCAmount       json.Number     `json:"usdc_amount"`
	WonAmount        json.Number     `json:"won_amount"`
	Rate             json.Number     `json:"rate"`
	QuoteExpiry      time.Time       `json:"quote_expiry"`
	QuoterSig        string          `json:"quoter_sig"`
	QuotePayload     json.RawMessage `json:"quote_payload"`
	TxHash11155111   string          `json:"tx_hash_11155111"`
	TxHash8283       string          `json:"tx_hash_8283"`
	WitnessBlockHash string          `json:"witness_block_hash"`
	State            string          `json:"state"`
	ErrorReason      string          `json:"error_reason"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

func (r pgChargeSwapRow) toOrder() ChargeSwapOrder {
	return ChargeSwapOrder{
		DepositID:        r.DepositID,
		BoardAddr:        r.BoardAddr,
		PayerAddr:        r.PayerAddr,
		USDCAmount:       r.USDCAmount.String(),
		WonAmount:        r.WonAmount.String(),
		Rate:             r.Rate.String(),
		QuoteExpiry:      r.QuoteExpiry,
		QuoterSig:        r.QuoterSig,
		QuotePayload:     r.QuotePayload,
		TxHash11155111:   r.TxHash11155111,
		TxHash8283:       r.TxHash8283,
		WitnessBlockHash: r.WitnessBlockHash,
		State:            r.State,
		ErrorReason:      r.ErrorReason,
		CreatedAt:        r.CreatedAt,
		UpdatedAt:        r.UpdatedAt,
	}
}

type pgRedeemSwapRow struct {
	RedeemID         string          `json:"redeem_id"`
	OriginDepositID  string          `json:"origin_deposit_id"`
	BoardAddr        string          `json:"board_addr"`
	BeneficiaryAddr  string          `json:"beneficiary_addr"`
	WonAmount        json.Number     `json:"won_amount"`
	USDCAmount       json.Number     `json:"usdc_amount"`
	Rate             json.Number     `json:"rate"`
	QuoteExpiry      time.Time       `json:"quote_expiry"`
	QuoterSig        string          `json:"quoter_sig"`
	QuotePayload     json.RawMessage `json:"quote_payload"`
	TxHash8283       string          `json:"tx_hash_8283"`
	TxHash11155111   string          `json:"tx_hash_11155111"`
	WitnessBlockHash string          `json:"witness_block_hash"`
	State            string          `json:"state"`
	ErrorReason      string          `json:"error_reason"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

func (r pgRedeemSwapRow) toOrder() RedeemSwapOrder {
	return RedeemSwapOrder{
		RedeemID:         r.RedeemID,
		OriginDepositID:  r.OriginDepositID,
		BoardAddr:        r.BoardAddr,
		BeneficiaryAddr:  r.BeneficiaryAddr,
		WonAmount:        r.WonAmount.String(),
		USDCAmount:       r.USDCAmount.String(),
		Rate:             r.Rate.String(),
		QuoteExpiry:      r.QuoteExpiry,
		QuoterSig:        r.QuoterSig,
		QuotePayload:     r.QuotePayload,
		TxHash8283:       r.TxHash8283,
		TxHash11155111:   r.TxHash11155111,
		WitnessBlockHash: r.WitnessBlockHash,
		State:            r.State,
		ErrorReason:      r.ErrorReason,
		CreatedAt:        r.CreatedAt,
		UpdatedAt:        r.UpdatedAt,
	}
}

func decodePGJSON(raw []byte, dst any) error {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	return dec.Decode(dst)
}

func (p *PostgresStore) SaveForwardOrder(ctx context.Context, o ChargeSwapOrder) error {
	payload := o.QuotePayload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	var raw []byte
	return p.DB.QueryRow(ctx,
		`SELECT ledger.upsert_charge_swap_order($1,$2,$3,$4::text::numeric,$5::text::numeric,$6::text::numeric,$7,$8,$9,$10)`,
		o.DepositID, o.BoardAddr, o.PayerAddr, o.USDCAmount, o.WonAmount, o.Rate, o.QuoteExpiry, o.QuoterSig, payload, o.State,
	).Scan(&raw)
}

func (p *PostgresStore) UpdateForwardState(ctx context.Context, depositID, state, tx11155111, tx8283, witnessBlock, errReason string) (ChargeSwapOrder, error) {
	var raw []byte
	err := p.DB.QueryRow(ctx, `SELECT ledger.update_charge_swap_state($1,$2,$3,$4,$5,$6)`,
		depositID, state, nullIfEmpty(tx11155111), nullIfEmpty(tx8283), nullIfEmpty(witnessBlock), nullIfEmpty(errReason),
	).Scan(&raw)
	if err != nil {
		return ChargeSwapOrder{}, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return ChargeSwapOrder{}, ErrOrderNotFound
	}
	var row pgChargeSwapRow
	if err := decodePGJSON(raw, &row); err != nil {
		return ChargeSwapOrder{}, err
	}
	return row.toOrder(), nil
}

func (p *PostgresStore) GetForwardOrder(ctx context.Context, depositID string) (ChargeSwapOrder, error) {
	var raw []byte
	if err := p.DB.QueryRow(ctx, `SELECT ledger.get_charge_swap_order($1)`, depositID).Scan(&raw); err != nil {
		return ChargeSwapOrder{}, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return ChargeSwapOrder{}, ErrOrderNotFound
	}
	var row pgChargeSwapRow
	if err := decodePGJSON(raw, &row); err != nil {
		return ChargeSwapOrder{}, err
	}
	return row.toOrder(), nil
}

func (p *PostgresStore) ListForwardOrders(ctx context.Context, limit int) ([]ChargeSwapOrder, error) {
	var raw []byte
	if err := p.DB.QueryRow(ctx, `SELECT ledger.list_charge_swap_orders($1)`, limit).Scan(&raw); err != nil {
		return nil, err
	}
	var rows []pgChargeSwapRow
	if err := decodePGJSON(raw, &rows); err != nil {
		return nil, err
	}
	out := make([]ChargeSwapOrder, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toOrder())
	}
	return out, nil
}

func (p *PostgresStore) SaveReverseOrder(ctx context.Context, o RedeemSwapOrder) error {
	payload := o.QuotePayload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	var raw []byte
	return p.DB.QueryRow(ctx,
		`SELECT ledger.upsert_redeem_swap_order($1,$2,$3,$4,$5::text::numeric,$6::text::numeric,$7::text::numeric,$8,$9,$10,$11)`,
		o.RedeemID, nullIfEmpty(o.OriginDepositID), o.BoardAddr, o.BeneficiaryAddr, o.WonAmount, o.USDCAmount, o.Rate, o.QuoteExpiry, o.QuoterSig, payload, o.State,
	).Scan(&raw)
}

func (p *PostgresStore) UpdateReverseState(ctx context.Context, redeemID, state, tx8283, tx11155111, witnessBlock, errReason string) (RedeemSwapOrder, error) {
	var raw []byte
	err := p.DB.QueryRow(ctx, `SELECT ledger.update_redeem_swap_state($1,$2,$3,$4,$5,$6)`,
		redeemID, state, nullIfEmpty(tx8283), nullIfEmpty(tx11155111), nullIfEmpty(witnessBlock), nullIfEmpty(errReason),
	).Scan(&raw)
	if err != nil {
		return RedeemSwapOrder{}, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return RedeemSwapOrder{}, ErrOrderNotFound
	}
	var row pgRedeemSwapRow
	if err := decodePGJSON(raw, &row); err != nil {
		return RedeemSwapOrder{}, err
	}
	return row.toOrder(), nil
}

func (p *PostgresStore) GetReverseOrder(ctx context.Context, redeemID string) (RedeemSwapOrder, error) {
	var raw []byte
	if err := p.DB.QueryRow(ctx, `SELECT ledger.get_redeem_swap_order($1)`, redeemID).Scan(&raw); err != nil {
		return RedeemSwapOrder{}, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return RedeemSwapOrder{}, ErrOrderNotFound
	}
	var row pgRedeemSwapRow
	if err := decodePGJSON(raw, &row); err != nil {
		return RedeemSwapOrder{}, err
	}
	return row.toOrder(), nil
}

func (p *PostgresStore) ListReverseOrders(ctx context.Context, limit int) ([]RedeemSwapOrder, error) {
	var raw []byte
	if err := p.DB.QueryRow(ctx, `SELECT ledger.list_redeem_swap_orders($1)`, limit).Scan(&raw); err != nil {
		return nil, err
	}
	var rows []pgRedeemSwapRow
	if err := decodePGJSON(raw, &rows); err != nil {
		return nil, err
	}
	out := make([]RedeemSwapOrder, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toOrder())
	}
	return out, nil
}

func (p *PostgresStore) SaveCircuitBreaker(ctx context.Context, s CircuitBreakerState) error {
	var raw []byte
	return p.DB.QueryRow(ctx,
		`SELECT ledger.set_rate_circuit_breaker($1,$2::text::numeric,$3::text::numeric,$4,$5,$6)`,
		s.ProviderAddr, s.BaselineRate, s.CurrentRate, s.DeviationBps, s.Tripped, nullIfEmpty(s.TrippedReason),
	).Scan(&raw)
}

func (p *PostgresStore) LoadCircuitBreaker(ctx context.Context, providerAddr common.Address) (*CircuitBreakerState, error) {
	var raw []byte
	if err := p.DB.QueryRow(ctx, `SELECT ledger.get_rate_circuit_breaker($1)`, providerAddr.Hex()).Scan(&raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var row struct {
		ProviderAddr  string      `json:"provider_addr"`
		BaselineRate  json.Number `json:"baseline_rate"`
		CurrentRate   json.Number `json:"current_rate"`
		DeviationBps  int         `json:"deviation_bps"`
		Tripped       bool        `json:"tripped"`
		TrippedReason string      `json:"tripped_reason"`
		UpdatedAt     time.Time   `json:"updated_at"`
	}
	if err := decodePGJSON(raw, &row); err != nil {
		return nil, err
	}
	return &CircuitBreakerState{
		ProviderAddr:  row.ProviderAddr,
		BaselineRate:  row.BaselineRate.String(),
		CurrentRate:   row.CurrentRate.String(),
		DeviationBps:  row.DeviationBps,
		Tripped:       row.Tripped,
		TrippedReason: row.TrippedReason,
		UpdatedAt:     row.UpdatedAt,
	}, nil
}

func (p *PostgresStore) HasCompletedPair(ctx context.Context, payer, board common.Address) (bool, error) {
	var completed bool
	err := p.DB.QueryRow(ctx, `SELECT ledger.exchange_pair_completed($1,$2)`, payer.Hex(), board.Hex()).Scan(&completed)
	return completed, err
}

func (p *PostgresStore) DailyForwardUsage(ctx context.Context, board, payer common.Address, _ time.Time) (DailyUsage, error) {
	var bStr, pStr, tStr string
	err := p.DB.QueryRow(ctx, `SELECT board_won::text, payer_won::text, total_won::text FROM ledger.exchange_daily_usage($1,$2)`,
		board.Hex(), payer.Hex()).Scan(&bStr, &pStr, &tStr)
	if err != nil {
		return DailyUsage{}, err
	}
	b, _ := new(big.Int).SetString(bStr, 10)
	py, _ := new(big.Int).SetString(pStr, 10)
	tot, _ := new(big.Int).SetString(tStr, 10)
	return DailyUsage{BoardWon: b, PayerWon: py, TotalWon: tot}, nil
}

func (p *PostgresStore) CountActiveQuotesForBoard(ctx context.Context, board common.Address, now time.Time) (int, error) {
	var count int
	err := p.DB.QueryRow(ctx, `SELECT ledger.exchange_active_quotes($1)`, board.Hex()).Scan(&count)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "42883" {
		// Backward-compatible fallback for databases at migration 131/132 before 133.
		bHex := strings.ToLower(board.Hex())
		fwds, fErr := p.ListForwardOrders(ctx, 200)
		if fErr != nil {
			return 0, fErr
		}
		revs, rErr := p.ListReverseOrders(ctx, 200)
		if rErr != nil {
			return 0, rErr
		}
		total := 0
		for _, o := range fwds {
			if strings.EqualFold(o.BoardAddr, bHex) && o.State == "quoted" && o.QuoteExpiry.After(now) {
				total++
			}
		}
		for _, o := range revs {
			if strings.EqualFold(o.BoardAddr, bHex) && o.State == "quoted" && o.QuoteExpiry.After(now) {
				total++
			}
		}
		return total, nil
	}
	return count, err
}
