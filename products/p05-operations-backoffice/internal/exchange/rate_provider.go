package exchange

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

const (
	// DefaultFixedRate is 1,400.00 KRW per 1 USDC (140,000 in 0.01 won units).
	DefaultFixedRate int64 = 140_000
	// DefaultMaxSpreadBps is 1% (100 bps) max spread between dual oracles.
	DefaultMaxSpreadBps = 100
	// DefaultMaxStaleness is 120 seconds max oracle observation age.
	DefaultMaxStaleness = 120 * time.Second
	// DefaultMaxJumpBps is 5% (500 bps) max deviation from baseline rate before tripping circuit breaker.
	DefaultMaxJumpBps = 500
	// DefaultMaxCompletionLag is 6 hours before reconciler automatically trips circuit breaker.
	DefaultMaxCompletionLag = 6 * time.Hour
)

var (
	ErrCircuitBreakerTripped = errors.New("exchange: circuit breaker tripped")
	ErrRateUnavailable       = errors.New("exchange: rate unavailable")
	ErrRateStale             = errors.New("exchange: rate observation stale")
	ErrRateSpreadExceeded    = errors.New("exchange: dual oracle spread exceeded")
	ErrRateJumpExceeded      = errors.New("exchange: rate jump exceeded circuit breaker threshold")

	fixedRateABI, _ = abi.JSON(strings.NewReader(`[{"inputs":[],"name":"latestRate","outputs":[{"internalType":"uint256","name":"rate","type":"uint256"},{"internalType":"uint64","name":"updatedAt","type":"uint64"},{"internalType":"string","name":"name","type":"string"}],"stateMutability":"view","type":"function"}]`))
)

// RateSnapshot represents one FX observation in 0.01 won per 1 whole USDC.
type RateSnapshot struct {
	Rate         *big.Int       `json:"rate"`
	UpdatedAt    time.Time      `json:"updatedAt"`
	Source       string         `json:"source"`
	ProviderAddr common.Address `json:"providerAddr"`
	// Fixed signals a constant on-chain FixedRateProvider whose setAt timestamp does not move.
	Fixed bool `json:"fixed,omitempty"`
}

// RateProvider supplies FX rates (0.01 won per 1 USDC).
type RateProvider interface {
	LatestRate(ctx context.Context) (RateSnapshot, error)
}

// StaticRateProvider returns a fixed or test-controlled rate snapshot.
type StaticRateProvider struct {
	mu       sync.RWMutex
	snapshot RateSnapshot
	clock    func() time.Time
}

// NewStaticRateProvider constructs a fixed rate provider (e.g., FixedRateProvider mirror or test fixture).
func NewStaticRateProvider(providerAddr common.Address, rate *big.Int, source string, fixed bool, clock func() time.Time) *StaticRateProvider {
	if clock == nil {
		clock = time.Now
	}
	return &StaticRateProvider{
		snapshot: RateSnapshot{
			Rate:         new(big.Int).Set(rate),
			UpdatedAt:    clock().UTC(),
			Source:       source,
			ProviderAddr: providerAddr,
			Fixed:        fixed,
		},
		clock: clock,
	}
}

func (p *StaticRateProvider) LatestRate(_ context.Context) (RateSnapshot, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.snapshot.Rate == nil || p.snapshot.Rate.Sign() <= 0 {
		return RateSnapshot{}, ErrRateUnavailable
	}
	cp := p.snapshot
	cp.Rate = new(big.Int).Set(p.snapshot.Rate)
	if cp.Fixed && cp.UpdatedAt.IsZero() {
		cp.UpdatedAt = p.clock().UTC()
	}
	return cp, nil
}

// SetRate updates the snapshot rate and timestamp (useful in tests and operator simulations).
func (p *StaticRateProvider) SetRate(rate *big.Int, updatedAt time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.snapshot.Rate = new(big.Int).Set(rate)
	p.snapshot.UpdatedAt = updatedAt.UTC()
}

// RPCFixedRateProvider reads latestRate() from an on-chain FixedRateProvider / IRateProvider contract.
type RPCFixedRateProvider struct {
	Client       *ethclient.Client
	ContractAddr common.Address
	Fixed        bool
}

func (p *RPCFixedRateProvider) LatestRate(ctx context.Context) (RateSnapshot, error) {
	if p == nil || p.Client == nil || p.ContractAddr == (common.Address{}) {
		return RateSnapshot{}, ErrRateUnavailable
	}
	calldata, err := fixedRateABI.Pack("latestRate")
	if err != nil {
		return RateSnapshot{}, err
	}
	raw, err := p.Client.CallContract(ctx, ethereum.CallMsg{To: &p.ContractAddr, Data: calldata}, nil)
	if err != nil {
		return RateSnapshot{}, fmt.Errorf("%w: %v", ErrRateUnavailable, err)
	}
	vals, err := fixedRateABI.Unpack("latestRate", raw)
	if err != nil || len(vals) != 3 {
		return RateSnapshot{}, ErrRateUnavailable
	}
	rate, ok1 := vals[0].(*big.Int)
	updatedAt, ok2 := vals[1].(uint64)
	name, ok3 := vals[2].(string)
	if !ok1 || !ok2 || !ok3 || rate == nil || rate.Sign() <= 0 {
		return RateSnapshot{}, ErrRateUnavailable
	}
	return RateSnapshot{
		Rate:         new(big.Int).Set(rate),
		UpdatedAt:    time.Unix(int64(updatedAt), 0).UTC(),
		Source:       name,
		ProviderAddr: p.ContractAddr,
		Fixed:        p.Fixed,
	}, nil
}

// DualOracleConfig tunes circuit breaker thresholds.
type CircuitBreakerConfig struct {
	ProviderAddr     common.Address
	BaselineRate     *big.Int
	MaxSpreadBps     int
	MaxStaleness     time.Duration
	MaxJumpBps       int
	MaxCompletionLag time.Duration
}

func (c CircuitBreakerConfig) withDefaults() CircuitBreakerConfig {
	if c.MaxSpreadBps <= 0 {
		c.MaxSpreadBps = DefaultMaxSpreadBps
	}
	if c.MaxStaleness <= 0 {
		c.MaxStaleness = DefaultMaxStaleness
	}
	if c.MaxJumpBps <= 0 {
		c.MaxJumpBps = DefaultMaxJumpBps
	}
	if c.MaxCompletionLag <= 0 {
		c.MaxCompletionLag = DefaultMaxCompletionLag
	}
	if c.BaselineRate == nil || c.BaselineRate.Sign() <= 0 {
		c.BaselineRate = big.NewInt(DefaultFixedRate)
	}
	return c
}

// CircuitBreakerState is persisted and exposed in /v2/operations/exchange/overview.
type CircuitBreakerState struct {
	ProviderAddr  string    `json:"providerAddr"`
	BaselineRate  string    `json:"baselineRate"`
	CurrentRate   string    `json:"currentRate"`
	DeviationBps  int       `json:"deviationBps"`
	Tripped       bool      `json:"tripped"`
	TrippedReason string    `json:"trippedReason,omitempty"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// CircuitBreaker enforces oracle spread, staleness, rate jump, and completion-lag protection.
// When tripped, new quotes and new deposits are halted while in-flight payouts still settle.
type CircuitBreaker struct {
	mu    sync.RWMutex
	cfg   CircuitBreakerConfig
	state CircuitBreakerState
	store Store
	clock func() time.Time
}

// NewCircuitBreaker initializes the breaker with baseline rate and optional store persistence.
func NewCircuitBreaker(cfg CircuitBreakerConfig, store Store, clock func() time.Time) *CircuitBreaker {
	cfg = cfg.withDefaults()
	if clock == nil {
		clock = time.Now
	}
	cb := &CircuitBreaker{
		cfg:   cfg,
		store: store,
		clock: clock,
		state: CircuitBreakerState{
			ProviderAddr: strings.ToLower(cfg.ProviderAddr.Hex()),
			BaselineRate: cfg.BaselineRate.String(),
			CurrentRate:  cfg.BaselineRate.String(),
			DeviationBps: 0,
			Tripped:      false,
			UpdatedAt:    clock().UTC(),
		},
	}
	return cb
}

// State returns a snapshot of the circuit breaker state.
func (cb *CircuitBreaker) State() CircuitBreakerState {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state
}

// IsTripped reports whether new quotes and deposits are currently halted.
func (cb *CircuitBreaker) IsTripped() bool {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state.Tripped
}

// Trip immediately opens the circuit breaker and persists the reason.
func (cb *CircuitBreaker) Trip(ctx context.Context, reason string) CircuitBreakerState {
	cb.mu.Lock()
	cb.state.Tripped = true
	cb.state.TrippedReason = strings.TrimSpace(reason)
	cb.state.UpdatedAt = cb.clock().UTC()
	snapshot := cb.state
	cb.mu.Unlock()
	if cb.store != nil {
		_ = cb.store.SaveCircuitBreaker(ctx, snapshot)
	}
	return snapshot
}

// Reset clears a tripped circuit breaker and optionally updates the baseline rate.
func (cb *CircuitBreaker) Reset(ctx context.Context, newBaseline *big.Int) CircuitBreakerState {
	cb.mu.Lock()
	if newBaseline != nil && newBaseline.Sign() > 0 {
		cb.cfg.BaselineRate = new(big.Int).Set(newBaseline)
		cb.state.BaselineRate = newBaseline.String()
		cb.state.CurrentRate = newBaseline.String()
		cb.state.DeviationBps = 0
	}
	cb.state.Tripped = false
	cb.state.TrippedReason = ""
	cb.state.UpdatedAt = cb.clock().UTC()
	snapshot := cb.state
	cb.mu.Unlock()
	if cb.store != nil {
		_ = cb.store.SaveCircuitBreaker(ctx, snapshot)
	}
	return snapshot
}

// DeviationBps computes |a - b| * 10000 / min(a, b) using exact integer math.
func DeviationBps(a, b *big.Int) int {
	if a == nil || b == nil || a.Sign() <= 0 || b.Sign() <= 0 {
		return 100_000
	}
	diff := new(big.Int).Sub(a, b)
	diff.Abs(diff)
	minVal := a
	if b.Cmp(a) < 0 {
		minVal = b
	}
	bps := new(big.Int).Mul(diff, big.NewInt(10000))
	bps.Quo(bps, minVal)
	if !bps.IsInt64() {
		return 100_000
	}
	return int(bps.Int64())
}

// Evaluate checks primary (and optional secondary) rate snapshots against staleness,
// dual-oracle spread (1% default), and jump vs baseline (5% default). Any violation
// automatically trips the circuit breaker.
func (cb *CircuitBreaker) Evaluate(ctx context.Context, primary RateSnapshot, secondary *RateSnapshot) (RateSnapshot, error) {
	now := cb.clock().UTC()
	cb.mu.RLock()
	alreadyTripped := cb.state.Tripped
	reason := cb.state.TrippedReason
	baseline := new(big.Int).Set(cb.cfg.BaselineRate)
	cfg := cb.cfg
	cb.mu.RUnlock()

	if alreadyTripped {
		return RateSnapshot{}, fmt.Errorf("%w: %s", ErrCircuitBreakerTripped, reason)
	}
	if primary.Rate == nil || primary.Rate.Sign() <= 0 {
		cb.Trip(ctx, "primary rate unavailable")
		return RateSnapshot{}, ErrRateUnavailable
	}
	// Check staleness for non-fixed market feeds.
	if !primary.Fixed && !primary.UpdatedAt.IsZero() && now.Sub(primary.UpdatedAt) > cfg.MaxStaleness {
		cb.Trip(ctx, fmt.Sprintf("primary oracle stale (%s > %s)", now.Sub(primary.UpdatedAt).Round(time.Second), cfg.MaxStaleness))
		return RateSnapshot{}, ErrRateStale
	}
	if secondary != nil {
		if secondary.Rate == nil || secondary.Rate.Sign() <= 0 {
			cb.Trip(ctx, "secondary oracle unavailable")
			return RateSnapshot{}, ErrRateUnavailable
		}
		if !secondary.Fixed && !secondary.UpdatedAt.IsZero() && now.Sub(secondary.UpdatedAt) > cfg.MaxStaleness {
			cb.Trip(ctx, fmt.Sprintf("secondary oracle stale (%s > %s)", now.Sub(secondary.UpdatedAt).Round(time.Second), cfg.MaxStaleness))
			return RateSnapshot{}, ErrRateStale
		}
		spread := DeviationBps(primary.Rate, secondary.Rate)
		if spread > cfg.MaxSpreadBps {
			cb.Trip(ctx, fmt.Sprintf("dual oracle spread %d bps > %d bps", spread, cfg.MaxSpreadBps))
			return RateSnapshot{}, ErrRateSpreadExceeded
		}
	}
	jump := DeviationBps(primary.Rate, baseline)
	cb.mu.Lock()
	cb.state.CurrentRate = primary.Rate.String()
	cb.state.DeviationBps = jump
	cb.state.UpdatedAt = now
	if jump > cfg.MaxJumpBps {
		cb.state.Tripped = true
		cb.state.TrippedReason = fmt.Sprintf("rate jump %d bps > %d bps (rate=%s baseline=%s)", jump, cfg.MaxJumpBps, primary.Rate.String(), baseline.String())
		snap := cb.state
		cb.mu.Unlock()
		if cb.store != nil {
			_ = cb.store.SaveCircuitBreaker(ctx, snap)
		}
		return RateSnapshot{}, ErrRateJumpExceeded
	}
	snap := cb.state
	cb.mu.Unlock()
	if cb.store != nil {
		_ = cb.store.SaveCircuitBreaker(ctx, snap)
	}
	return primary, nil
}
