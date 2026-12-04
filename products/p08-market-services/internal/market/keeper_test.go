package market

import (
	"bytes"
	"context"
	"errors"
	"math/big"
	"sync"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/headerhash"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// memKeeperStore is an in-memory keeperStore mirroring PostgreSQL keeper_attempt
// semantics for fast -race unit tests without requiring an external database.
type memKeeperStore struct {
	mu       sync.Mutex
	attempts []attempt
}

func (s *memKeeperStore) ensureVenue(context.Context, Profile) error { return nil }

func (s *memKeeperStore) lookupUnresolved(context.Context) (attempt, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.attempts {
		if a.State == "prepared" || a.State == "submitted" || a.State == "unknown" || a.State == "reorged" {
			return cloneAttempt(a), true, nil
		}
	}
	return attempt{}, false, nil
}

func (s *memKeeperStore) listUnresolvedPositions(context.Context) (map[string]struct{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	blocked := make(map[string]struct{})
	for _, a := range s.attempts {
		if a.State == "prepared" || a.State == "submitted" || a.State == "unknown" || a.State == "reorged" {
			blocked[a.Position] = struct{}{}
		}
	}
	return blocked, nil
}

func (s *memKeeperStore) listRecentWithHeight(_ context.Context, limit int) ([]attempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []attempt
	for i := len(s.attempts) - 1; i >= 0 && len(out) < limit; i-- {
		if s.attempts[i].Height != nil {
			out = append(out, cloneAttempt(s.attempts[i]))
		}
	}
	return out, nil
}

func (s *memKeeperStore) insertPrepared(_ context.Context, item attempt) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.attempts {
		if existing.job == item.job {
			return false, nil
		}
		if existing.State == "prepared" || existing.State == "submitted" || existing.State == "unknown" || existing.State == "reorged" {
			return false, errors.New("market_one_unresolved conflict")
		}
	}
	item.State = "prepared"
	s.attempts = append(s.attempts, cloneAttempt(item))
	return true, nil
}

func (s *memKeeperStore) updateState(_ context.Context, item attempt, state string, height *int64, blockHash []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.attempts {
		if bytes.Equal(s.attempts[i].Hash, item.Hash) {
			s.attempts[i].State = state
			if height != nil {
				h := *height
				s.attempts[i].Height = &h
			} else {
				s.attempts[i].Height = nil
			}
			s.attempts[i].BlockHash = bytes.Clone(blockHash)
			return nil
		}
	}
	return errors.New("attempt not found")
}

func (s *memKeeperStore) snapshot() []attempt {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]attempt, len(s.attempts))
	for i, a := range s.attempts {
		out[i] = cloneAttempt(a)
	}
	return out
}

func cloneAttempt(a attempt) attempt {
	out := a
	out.Hash = bytes.Clone(a.Hash)
	out.Raw = bytes.Clone(a.Raw)
	out.BlockHash = bytes.Clone(a.BlockHash)
	if a.Height != nil {
		h := *a.Height
		out.Height = &h
	}
	return out
}

func TestKeeperFinalityDecouplingDoesNotStallOtherPositions(t *testing.T) {
	quoteKey, _ := crypto.HexToECDSA(testHexKeyA)
	keeperKey, _ := crypto.HexToECDSA(testHexKeyB)
	quoteSigner, err := NewECDSASigner(quoteKey)
	if err != nil {
		t.Fatal(err)
	}
	defer quoteSigner.Close()
	keeperSigner, err := NewECDSASigner(keeperKey)
	if err != nil {
		t.Fatal(err)
	}
	defer keeperSigner.Close()

	rpc := newMockMarketRPC(t, quoteSigner.Address(), keeperSigner.Address())
	// Set head=10, finalized=5 so height 10 is canonical on head but unfinalized.
	rpc.setHead(10, 5)
	rpc.addHealthyPositions(2)

	// Position 2 is under-collateralized and needs liquidation.
	rpc.mu.Lock()
	p2 := rpc.positions[2]
	p2.Equity = big.NewInt(50)
	p2.Maintenance = big.NewInt(100)
	rpc.positions[2] = p2
	unfinalizedHeight := int64(10)
	unfinalizedHash := headerhash.Hash(rpc.headers[10])
	rpc.mu.Unlock()

	store := &memKeeperStore{
		attempts: []attempt{
			{
				job:       job{Position: "1", Kind: "funding", Period: "1", Revision: "1", PriceVersion: "1"},
				Hash:      common.HexToHash("0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa").Bytes(),
				Raw:       []byte{0x01},
				State:     "confirmed",
				Height:    &unfinalizedHeight,
				BlockHash: unfinalizedHash.Bytes(),
			},
		},
	}

	keeper := &Keeper{
		Chain:  rpc.chain,
		Signer: keeperSigner,
		store:  store,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := keeper.Tick(ctx, nil); err != nil {
		t.Fatalf("expected confirmed-but-unfinalized tx on position 1 not to stall position 2, got error: %v", err)
	}

	if rpc.sentCount() != 1 {
		t.Fatalf("expected liquidation tx for position 2 to be broadcast, sentCount=%d", rpc.sentCount())
	}
	rows := store.snapshot()
	if len(rows) != 2 {
		t.Fatalf("expected 2 attempts in store, got %d", len(rows))
	}
	if rows[1].Position != "2" || rows[1].Kind != "liquidation" || rows[1].State != "submitted" {
		t.Fatalf("unexpected attempt for position 2: %+v", rows[1])
	}
}

func TestKeeperReorgDetectionMarksReorged(t *testing.T) {
	quoteKey, _ := crypto.HexToECDSA(testHexKeyA)
	keeperKey, _ := crypto.HexToECDSA(testHexKeyB)
	keeperSigner, err := NewECDSASigner(keeperKey)
	if err != nil {
		t.Fatal(err)
	}
	defer keeperSigner.Close()

	rpc := newMockMarketRPC(t, crypto.PubkeyToAddress(quoteKey.PublicKey), keeperSigner.Address())
	rpc.setHead(10, 5)
	rpc.addHealthyPositions(1)

	rpc.mu.Lock()
	oldHeight := int64(8)
	oldHash := headerhash.Hash(rpc.headers[8])
	rpc.mu.Unlock()

	// Mutate header 8 on the canonical chain to simulate a reorg.
	rpc.reorgHeader(8)

	store := &memKeeperStore{
		attempts: []attempt{
			{
				job:       job{Position: "1", Kind: "funding", Period: "1", Revision: "1", PriceVersion: "1"},
				Hash:      common.HexToHash("0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb").Bytes(),
				Raw:       []byte{0x01},
				State:     "confirmed",
				Height:    &oldHeight,
				BlockHash: oldHash.Bytes(),
			},
		},
	}

	keeper := &Keeper{Chain: rpc.chain, Signer: keeperSigner, store: store}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := keeper.Tick(ctx, nil); err != nil {
		t.Fatalf("Tick failed on reorg detection: %v", err)
	}
	rows := store.snapshot()
	if rows[0].State != "reorged" || rows[0].Height != nil {
		t.Fatalf("expected reorged attempt with cleared height, got %+v", rows[0])
	}
}

func TestKeeperCandidateSkipsInFlightPosition(t *testing.T) {
	quoteKey, _ := crypto.HexToECDSA(testHexKeyA)
	keeperKey, _ := crypto.HexToECDSA(testHexKeyB)
	keeperSigner, _ := NewECDSASigner(keeperKey)
	defer keeperSigner.Close()

	rpc := newMockMarketRPC(t, crypto.PubkeyToAddress(quoteKey.PublicKey), keeperSigner.Address())
	rpc.setHead(10, 10)
	rpc.addHealthyPositions(2)

	// Both position 1 and position 2 are liquidatable.
	rpc.mu.Lock()
	for _, id := range []uint64{1, 2} {
		p := rpc.positions[id]
		p.Equity = big.NewInt(10)
		p.Maintenance = big.NewInt(100)
		rpc.positions[id] = p
	}
	rpc.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	head, err := rpc.chain.Head(ctx)
	if err != nil {
		t.Fatal(err)
	}

	keeper := &Keeper{Chain: rpc.chain, Signer: keeperSigner}
	// Block position 1 (simulating in-flight prepared/submitted/unknown/reorged attempt).
	blocked := map[string]struct{}{"1": {}}
	next, err := keeper.candidateWithBlocked(ctx, head, blocked)
	if err != nil {
		t.Fatal(err)
	}
	if next.Position != "2" || next.Kind != "liquidation" {
		t.Fatalf("expected candidate to skip blocked position 1 and pick position 2, got %+v", next)
	}

	// When both are blocked, no job should be selected.
	blocked["2"] = struct{}{}
	none, err := keeper.candidateWithBlocked(ctx, head, blocked)
	if err != nil {
		t.Fatal(err)
	}
	if none != (job{}) {
		t.Fatalf("expected empty job when all actionable positions are blocked, got %+v", none)
	}
}

func TestKeeperPaginatesBeyond32Positions(t *testing.T) {
	quoteKey, _ := crypto.HexToECDSA(testHexKeyA)
	keeperKey, _ := crypto.HexToECDSA(testHexKeyB)
	keeperSigner, _ := NewECDSASigner(keeperKey)
	defer keeperSigner.Close()

	rpc := newMockMarketRPC(t, crypto.PubkeyToAddress(quoteKey.PublicKey), keeperSigner.Address())
	rpc.setHead(10, 10)
	rpc.addHealthyPositions(50)

	// Position 45 (past the old 32-position cap) is under-collateralized.
	rpc.mu.Lock()
	p45 := rpc.positions[45]
	p45.Equity = big.NewInt(5)
	p45.Maintenance = big.NewInt(100)
	rpc.positions[45] = p45
	rpc.mu.Unlock()

	store := &memKeeperStore{}
	keeper := &Keeper{Chain: rpc.chain, Signer: keeperSigner, store: store}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := keeper.Tick(ctx, nil); err != nil {
		t.Fatalf("Tick failed scanning >32 positions: %v", err)
	}
	if rpc.sentCount() != 1 {
		t.Fatalf("expected position 45 liquidation tx to be sent, sentCount=%d", rpc.sentCount())
	}
	rows := store.snapshot()
	if len(rows) != 1 || rows[0].Position != "45" || rows[0].Kind != "liquidation" {
		t.Fatalf("expected position 45 liquidation attempt, got %+v", rows)
	}

	// Verify funding window beyond index 32 as well (position 38).
	rpc.mu.Lock()
	rpc.nowTime = (rpc.nowTime/FundingInterval)*FundingInterval + 10 // inside <120s window
	rpc.headers[rpc.headHeight].Time = rpc.nowTime
	currentPeriod := new(big.Int).SetUint64(rpc.nowTime / FundingInterval)
	p45.Equity = big.NewInt(1000) // healthy again
	rpc.positions[45] = p45
	p38 := rpc.positions[38]
	p38.NextPeriod = currentPeriod
	rpc.positions[38] = p38
	rpc.mu.Unlock()

	store2 := &memKeeperStore{}
	keeper2 := &Keeper{Chain: rpc.chain, Signer: keeperSigner, store: store2}
	if err := keeper2.Tick(ctx, nil); err != nil {
		t.Fatalf("Tick failed on funding past index 32: %v", err)
	}
	rows2 := store2.snapshot()
	if len(rows2) != 1 || rows2[0].Position != "38" || rows2[0].Kind != "funding" {
		t.Fatalf("expected position 38 funding attempt, got %+v", rows2)
	}

	// Verify multi-tick cursor wraps and services multiple positions >32 (#35 and #48).
	rpc.mu.Lock()
	p35 := rpc.positions[35]
	p35.Equity = big.NewInt(5)
	p35.Maintenance = big.NewInt(100)
	rpc.positions[35] = p35
	p48 := rpc.positions[48]
	p48.Equity = big.NewInt(5)
	p48.Maintenance = big.NewInt(100)
	rpc.positions[48] = p48
	p38.NextPeriod = new(big.Int).SetUint64(rpc.nowTime/FundingInterval + 10)
	rpc.positions[38] = p38
	rpc.mu.Unlock()

	store3 := &memKeeperStore{}
	keeper3 := &Keeper{Chain: rpc.chain, Signer: keeperSigner, store: store3, next: 40}
	if err := keeper3.Tick(ctx, nil); err != nil {
		t.Fatalf("Tick 1 cursor wrap failed: %v", err)
	}
	rows3 := store3.snapshot()
	if len(rows3) != 1 || rows3[0].Position != "48" {
		t.Fatalf("expected cursor starting at 40 to hit position 48 first, got %+v", rows3)
	}
	// Mark 48 confirmed and clear its undercollateralization; next tick wraps around to 35.
	h := int64(10)
	_ = store3.updateState(ctx, rows3[0], "confirmed", &h, headerhash.Hash(rpc.headers[10]).Bytes())
	rpc.mu.Lock()
	p48.Equity = big.NewInt(1000)
	rpc.positions[48] = p48
	rpc.mu.Unlock()
	if err := keeper3.Tick(ctx, nil); err != nil {
		t.Fatalf("Tick 2 cursor wrap failed: %v", err)
	}
	rows3 = store3.snapshot()
	if len(rows3) != 2 || rows3[1].Position != "35" {
		t.Fatalf("expected cursor wrap to hit position 35 on tick 2, got %+v", rows3)
	}
}

func TestKeeperMaxGasPriceCeiling(t *testing.T) {
	// Env parsing checks
	t.Setenv("P08_KEEPER_MAX_GAS_PRICE_GWEI", "")
	defCap, err := KeeperMaxGasPriceFromEnv()
	if err != nil || defCap.Cmp(big.NewInt(100_000_000_000)) != 0 {
		t.Fatalf("expected default 100 gwei (100000000000 wei), got %v (%v)", defCap, err)
	}
	t.Setenv("P08_KEEPER_MAX_GAS_PRICE_GWEI", "25")
	customCap, err := KeeperMaxGasPriceFromEnv()
	if err != nil || customCap.Cmp(big.NewInt(25_000_000_000)) != 0 {
		t.Fatalf("expected 25 gwei, got %v (%v)", customCap, err)
	}
	for _, invalid := range []string{"0", "-5", "abc", "12.5"} {
		t.Setenv("P08_KEEPER_MAX_GAS_PRICE_GWEI", invalid)
		if _, err := KeeperMaxGasPriceFromEnv(); err == nil {
			t.Fatalf("expected invalid P08_KEEPER_MAX_GAS_PRICE_GWEI=%q to fail", invalid)
		}
	}
	t.Setenv("P08_KEEPER_MAX_GAS_PRICE_GWEI", "")

	quoteKey, _ := crypto.HexToECDSA(testHexKeyA)
	keeperKey, _ := crypto.HexToECDSA(testHexKeyB)
	keeperSigner, err := NewECDSASigner(keeperKey)
	if err != nil {
		t.Fatal(err)
	}
	defer keeperSigner.Close()

	rpc := newMockMarketRPC(t, crypto.PubkeyToAddress(quoteKey.PublicKey), keeperSigner.Address())
	rpc.setHead(10, 10)
	rpc.addHealthyPositions(1)
	rpc.mu.Lock()
	p1 := rpc.positions[1]
	p1.Equity = big.NewInt(10)
	p1.Maintenance = big.NewInt(100)
	rpc.positions[1] = p1
	// Spike gas price above default 100 gwei ceiling (101 gwei).
	rpc.gasPrice = big.NewInt(101_000_000_000)
	rpc.mu.Unlock()

	store := &memKeeperStore{}
	keeper := &Keeper{Chain: rpc.chain, Signer: keeperSigner, store: store}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = keeper.Tick(ctx, nil)
	if !errors.Is(err, ErrGasPriceTooHigh) {
		t.Fatalf("expected ErrGasPriceTooHigh when gas price is 101 gwei (>100 gwei default), got %v", err)
	}
	if len(store.snapshot()) != 0 || rpc.sentCount() != 0 {
		t.Fatalf("expected 0 DB attempts and 0 broadcasts when gas price exceeds ceiling")
	}

	// Custom lower ceiling (10 gwei) rejects 11 gwei.
	rpc.mu.Lock()
	rpc.gasPrice = big.NewInt(11_000_000_000)
	rpc.mu.Unlock()
	keeper.MaxGasPrice = big.NewInt(10_000_000_000)
	err = keeper.Tick(ctx, nil)
	if !errors.Is(err, ErrGasPriceTooHigh) {
		t.Fatalf("expected ErrGasPriceTooHigh with 10 gwei cap and 11 gwei price, got %v", err)
	}

	// Within ceiling (10 gwei <= 10 gwei) succeeds.
	rpc.mu.Lock()
	rpc.gasPrice = big.NewInt(10_000_000_000)
	rpc.mu.Unlock()
	if err := keeper.Tick(ctx, nil); err != nil {
		t.Fatalf("expected Tick to succeed at exact 10 gwei cap, got %v", err)
	}
	if rpc.sentCount() != 1 || len(store.snapshot()) != 1 {
		t.Fatalf("expected 1 broadcast and 1 attempt at cap")
	}

	// Lowering MaxGasPrice below an existing prepared/reorged attempt's GasPrice refuses broadcast.
	rows := store.snapshot()
	_ = store.updateState(ctx, rows[0], "reorged", nil, nil)
	keeper.MaxGasPrice = big.NewInt(5_000_000_000)
	err = keeper.Tick(ctx, nil)
	if !errors.Is(err, ErrGasPriceTooHigh) {
		t.Fatalf("expected ErrGasPriceTooHigh when re-broadcasting 10 gwei tx under 5 gwei cap, got %v", err)
	}
	if rpc.sentCount() != 1 {
		t.Fatalf("expected no additional broadcast when gas cap lowered, got sentCount=%d", rpc.sentCount())
	}
}
