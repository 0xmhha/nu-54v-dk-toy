package exchange

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/charge"
	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func mustKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

type testFixture struct {
	now       time.Time
	quoterKey *ecdsa.PrivateKey
	witKey    *ecdsa.PrivateKey
	relKey    *ecdsa.PrivateKey
	payerKey  *ecdsa.PrivateKey
	boardKey  *ecdsa.PrivateKey
	primary   *StaticRateProvider
	secondary *StaticRateProvider
	sim       *SimulatedDualChain
	engine    *Engine
	mux       *http.ServeMux
	origin    string
}

func newTestFixture(t *testing.T, withSecondary bool) *testFixture {
	t.Helper()
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	f := &testFixture{
		now:       now,
		quoterKey: mustKey(t),
		witKey:    mustKey(t),
		relKey:    mustKey(t),
		payerKey:  mustKey(t),
		boardKey:  mustKey(t),
		origin:    "https://ops.nu54.test",
	}
	clock := func() time.Time { return f.now }
	deploy := DefaultDeploymentConfig()
	f.primary = NewStaticRateProvider(deploy.RateProviderAddr, big.NewInt(140_000), "PrimaryOracle", false, clock)
	var sec RateProvider
	if withSecondary {
		f.secondary = NewStaticRateProvider(deploy.RateProviderAddr, big.NewInt(140_000), "SecondaryOracle", false, clock)
		sec = f.secondary
	}
	f.sim = NewSimulatedDualChain(
		deploy,
		crypto.PubkeyToAddress(f.quoterKey.PublicKey),
		crypto.PubkeyToAddress(f.witKey.PublicKey),
		big.NewInt(500_000_000),    // 5,000,000 KRW
		big.NewInt(50_000_000_000), // 50,000 USDC
	)
	f.sim.VerifyAuthSig = true

	eng, err := NewEngine(EngineConfig{
		Deployment:    deploy,
		QuoterKey:     f.quoterKey,
		WitnessKey:    f.witKey,
		RelayerKey:    f.relKey,
		Store:         NewMemoryStore(clock),
		PrimaryRate:   f.primary,
		SecondaryRate: sec,
		Liquidity:     f.sim,
		Verifier:      f.sim,
		Submitter:     f.sim,
		Clock:         clock,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.engine = eng
	f.mux = http.NewServeMux()
	eng.RegisterPublic(f.mux)
	eng.RegisterOperations(f.mux, func(*http.Request) (service.Principal, bool) {
		return service.Principal{Tenant: "11111111-1111-4111-8111-111111111111", Subject: "22222222-2222-4222-8222-222222222222", Role: "operator"}, true
	}, f.origin)
	return f
}

func TestKeySeparationEnforced(t *testing.T) {
	k1, k2 := mustKey(t), mustKey(t)
	deploy := DefaultDeploymentConfig()
	sim := NewSimulatedDualChain(deploy, crypto.PubkeyToAddress(k1.PublicKey), crypto.PubkeyToAddress(k2.PublicKey), nil, nil)
	if _, err := NewEngine(EngineConfig{
		Deployment: deploy, QuoterKey: k1, WitnessKey: k1, RelayerKey: k2,
		Verifier: sim, Submitter: sim, Liquidity: sim,
	}); !errors.Is(err, ErrSharedRoleKeys) {
		t.Fatalf("expected ErrSharedRoleKeys for quoter==witness, got %v", err)
	}
	if _, err := NewEngine(EngineConfig{
		Deployment: deploy, QuoterKey: k1, WitnessKey: k2, RelayerKey: k2,
		Verifier: sim, Submitter: sim, Liquidity: sim,
	}); !errors.Is(err, ErrSharedRoleKeys) {
		t.Fatalf("expected ErrSharedRoleKeys for witness==relayer, got %v", err)
	}
}

func TestForwardAndReverseEndToEndWithFirstPairCap(t *testing.T) {
	f := newTestFixture(t, false)
	ctx := context.Background()
	payerAddr := crypto.PubkeyToAddress(f.payerKey.PublicKey)
	boardAddr := crypto.PubkeyToAddress(f.boardKey.PublicKey)

	// 1. First-pair cap: 60,000 KRW (43 USDC * 1400 = 60,200 KRW > 50,000 KRW) must be refused!
	if _, err := f.engine.Quoter.QuoteForward(ctx, ForwardQuoteRequest{
		Board:      boardAddr.Hex(),
		Payer:      payerAddr.Hex(),
		USDCAmount: "43000000", // 43 USDC
	}); !errors.Is(err, ErrFirstPairCapExceeded) {
		t.Fatalf("expected ErrFirstPairCapExceeded on unseen pair, got %v", err)
	}

	// 2. 20 USDC (= 28,000 KRW <= 50,000 KRW) succeeds for first top-up!
	qResp, err := f.engine.Quoter.QuoteForward(ctx, ForwardQuoteRequest{
		Board:      boardAddr.Hex(),
		Payer:      payerAddr.Hex(),
		USDCAmount: "20000000",
	})
	if err != nil {
		t.Fatalf("QuoteForward failed: %v", err)
	}
	if qResp.Quote.WonAmount != "2800000" { // 28,000.00 KRW
		t.Fatalf("unexpected wonAmount: %s", qResp.Quote.WonAmount)
	}

	// Sign real EIP-3009 receiveWithAuthorization as payer
	depID := common.HexToHash(qResp.DepositID)
	authDigest, err := charge.ReceiveWithAuthorizationDigest(
		f.sim.SepoliaUSDName, "1",
		big.NewInt(int64(f.engine.Deployment.SourceChainID)),
		f.engine.Deployment.SepoliaUSDCAddr,
		payerAddr,
		f.engine.Deployment.ChargeDepositAddr,
		big.NewInt(20_000_000),
		big.NewInt(0),
		new(big.Int).SetUint64(qResp.ExpiresAt),
		depID,
	)
	if err != nil {
		t.Fatal(err)
	}
	authSig, err := charge.SignDigest(f.payerKey, authDigest)
	if err != nil {
		t.Fatal(err)
	}

	fwdOrder, err := f.engine.Relayer.SubmitForward(ctx, qResp.DepositID, "0x"+hex.EncodeToString(authSig), false)
	if err != nil {
		t.Fatalf("SubmitForward failed: %v", err)
	}
	if fwdOrder.State != "completed" || fwdOrder.TxHash11155111 == "" || fwdOrder.TxHash8283 == "" {
		t.Fatalf("unexpected forward order state: %+v", fwdOrder)
	}

	// 3. Now that (payer, board) completed a swap, 43 USDC (> 50,000 KRW) is allowed!
	q2, err := f.engine.Quoter.QuoteForward(ctx, ForwardQuoteRequest{
		Board:      boardAddr.Hex(),
		Payer:      payerAddr.Hex(),
		USDCAmount: "43000000",
	})
	if err != nil || q2.Quote.WonAmount != "6020000" {
		t.Fatalf("second pair top-up failed: %v %+v", err, q2)
	}

	// 4. Reverse swap: return 14,000.00 KRW (1,400,000) -> 10.000000 USDC back to payerAddr!
	revQ, err := f.engine.Quoter.QuoteReverse(ctx, ReverseQuoteRequest{
		OriginDepositID: qResp.DepositID,
		Board:           boardAddr.Hex(),
		Beneficiary:     payerAddr.Hex(),
		WonAmount:       "1400000",
	})
	if err != nil {
		t.Fatalf("QuoteReverse failed: %v", err)
	}
	if revQ.Quote.USDCAmount != "10000000" {
		t.Fatalf("unexpected reverse usdcAmount: %s", revQ.Quote.USDCAmount)
	}

	// Board signs 0x87 EIP-3009 transferWithAuthorization to WonReturnVault
	nonce := crypto.Keccak256Hash([]byte("board-return-nonce-1"))
	validBefore := uint64(f.now.Add(15 * time.Minute).Unix())
	revAuthDigest, err := charge.TransferWithAuthorizationDigest(
		f.sim.WonTokenName, "1",
		big.NewInt(int64(f.engine.Deployment.WonChainID)),
		f.engine.Deployment.WonAssetAddr,
		boardAddr,
		f.engine.Deployment.ReturnVaultAddr,
		big.NewInt(1_400_000), // tKRW decimals=2 -> unitScale=1
		big.NewInt(0),
		new(big.Int).SetUint64(validBefore),
		nonce,
	)
	if err != nil {
		t.Fatal(err)
	}
	revAuthSig, err := charge.SignDigest(f.boardKey, revAuthDigest)
	if err != nil {
		t.Fatal(err)
	}

	revOrder, err := f.engine.Relayer.SubmitReverse(ctx, ReverseSubmitInput{
		RedeemID:    revQ.RedeemID,
		ValidAfter:  0,
		ValidBefore: validBefore,
		AuthNonce:   nonce.Hex(),
		AuthSig:     "0x" + hex.EncodeToString(revAuthSig),
	})
	if err != nil {
		t.Fatalf("SubmitReverse failed: %v", err)
	}
	if revOrder.State != "usdc_redeemed_11155111" || revOrder.TxHash8283 == "" || revOrder.TxHash11155111 == "" {
		t.Fatalf("unexpected reverse order: %+v", revOrder)
	}

	// 5. Status HTTP route resolves both depositId and redeemId.
	for _, id := range []string{qResp.DepositID, revQ.RedeemID} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v2/exchange/status/"+id, nil)
		f.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status(%s) got %d: %s", id, rec.Code, rec.Body.String())
		}
	}
}

func TestCircuitBreakerDualOracleSpreadStalenessAndJump(t *testing.T) {
	// 1. Spread > 1% (100 bps) trips breaker.
	f := newTestFixture(t, true)
	payer := crypto.PubkeyToAddress(f.payerKey.PublicKey).Hex()
	board := crypto.PubkeyToAddress(f.boardKey.PublicKey).Hex()
	f.secondary.SetRate(big.NewInt(142_000), f.now) // 142 bps spread > 100 bps
	if _, err := f.engine.Quoter.QuoteForward(context.Background(), ForwardQuoteRequest{Board: board, Payer: payer, USDCAmount: "10000000"}); !errors.Is(err, ErrRateSpreadExceeded) {
		t.Fatalf("expected ErrRateSpreadExceeded, got %v", err)
	}
	if !f.engine.Breaker.IsTripped() {
		t.Fatal("breaker did not trip on >1% spread")
	}

	// 2. Staleness > 120s trips breaker.
	f2 := newTestFixture(t, false)
	f2.primary.SetRate(big.NewInt(140_000), f2.now.Add(-125*time.Second))
	if _, err := f2.engine.Quoter.QuoteForward(context.Background(), ForwardQuoteRequest{Board: board, Payer: payer, USDCAmount: "10000000"}); !errors.Is(err, ErrRateStale) {
		t.Fatalf("expected ErrRateStale, got %v", err)
	}
	if !f2.engine.Breaker.IsTripped() {
		t.Fatal("breaker did not trip on >120s staleness")
	}

	// 3. Jump > 5% (500 bps) trips breaker.
	f3 := newTestFixture(t, false)
	f3.primary.SetRate(big.NewInt(148_000), f3.now) // 571 bps jump > 500 bps
	if _, err := f3.engine.Quoter.QuoteForward(context.Background(), ForwardQuoteRequest{Board: board, Payer: payer, USDCAmount: "10000000"}); !errors.Is(err, ErrRateJumpExceeded) {
		t.Fatalf("expected ErrRateJumpExceeded, got %v", err)
	}
	if !f3.engine.Breaker.IsTripped() {
		t.Fatal("breaker did not trip on >5% jump")
	}
}

func TestReconcilerSixHourCompletionLagTripsBreakerWhileSettlingInFlight(t *testing.T) {
	f := newTestFixture(t, false)
	ctx := context.Background()
	payerAddr := crypto.PubkeyToAddress(f.payerKey.PublicKey)
	boardAddr := crypto.PubkeyToAddress(f.boardKey.PublicKey)

	// Create a valid quote and record it directly as deposited on-chain (simulating relay crash after deposit).
	qResp, err := f.engine.Quoter.QuoteForward(ctx, ForwardQuoteRequest{Board: boardAddr.Hex(), Payer: payerAddr.Hex(), USDCAmount: "10000000"})
	if err != nil {
		t.Fatal(err)
	}
	cq, _ := wireToForwardQuote(qResp.Quote)
	qSig, _ := decodeHexBytes(qResp.QuoterSig)
	depID := common.HexToHash(qResp.DepositID)
	authDigest, _ := charge.ReceiveWithAuthorizationDigest(f.sim.SepoliaUSDName, "1", big.NewInt(11155111), f.engine.Deployment.SepoliaUSDCAddr, payerAddr, f.engine.Deployment.ChargeDepositAddr, big.NewInt(10_000_000), big.NewInt(0), new(big.Int).SetUint64(qResp.ExpiresAt), depID)
	authSig, _ := charge.SignDigest(f.payerKey, authDigest)
	txSep, err := f.sim.SubmitDepositWithAuthorization(ctx, cq, qSig, authSig)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.engine.Store.UpdateForwardState(ctx, qResp.DepositID, "deposited", txSep.Hex(), "", "", ""); err != nil {
		t.Fatal(err)
	}

	// Advance clock by 6h 5m: reconciler MUST trip the circuit breaker AND still settle the in-flight payout!
	f.now = f.now.Add(6*time.Hour + 5*time.Minute)
	report, err := f.engine.Reconciler.ReconcileOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !report.CircuitBreakerTrip || !f.engine.Breaker.IsTripped() {
		t.Fatalf("expected 6h lag to trip circuit breaker: %+v", report)
	}
	if report.ForwardRetried != 1 {
		t.Fatalf("expected in-flight deposit to be settled during reconcile: %+v", report)
	}
	settled, err := f.engine.Store.GetForwardOrder(ctx, qResp.DepositID)
	if err != nil || settled.State != "completed" {
		t.Fatalf("expected in-flight order to complete even after breaker trip: %+v (%v)", settled, err)
	}

	// New quotes are now blocked until operator resets the breaker!
	if _, err := f.engine.Quoter.QuoteForward(ctx, ForwardQuoteRequest{Board: boardAddr.Hex(), Payer: payerAddr.Hex(), USDCAmount: "10000000"}); !errors.Is(err, ErrCircuitBreakerTripped) {
		t.Fatalf("expected new quote blocked after breaker trip, got %v", err)
	}

	// Operator resets breaker via HTTP API.
	body, _ := json.Marshal(map[string]any{"action": "reset", "baselineRate": "140000"})
	req := httptest.NewRequest(http.MethodPost, "/v2/operations/exchange/circuit-breaker", bytes.NewReader(body))
	req.Header.Set("Origin", f.origin)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || f.engine.Breaker.IsTripped() {
		t.Fatalf("operator breaker reset failed: %d %s", rec.Code, rec.Body.String())
	}

	// Overview HTTP route works and exposes roles, liquidity, orders, and breaker state.
	ovRec := httptest.NewRecorder()
	f.mux.ServeHTTP(ovRec, httptest.NewRequest(http.MethodGet, "/v2/operations/exchange/overview", nil))
	if ovRec.Code != http.StatusOK {
		t.Fatalf("overview failed: %d %s", ovRec.Code, ovRec.Body.String())
	}
}

func TestPostgresExchangeStoreMigration131(t *testing.T) {
	dsn := os.Getenv("P05_COMMERCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable migrated PostgreSQL")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil || !strings.HasPrefix(cfg.Database, "nu54_commerce_") {
		t.Fatal("use disposable commerce database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())

	role := "nu54_exch_" + strings.TrimPrefix(cfg.Database, "nu54_commerce_")
	if _, err := admin.Exec(ctx, "CREATE ROLE "+pgx.Identifier{role}.Sanitize()+" LOGIN IN ROLE nu54_p05_exchange"); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), "DROP ROLE "+pgx.Identifier{role}.Sanitize())

	pool, err := pgxpool.New(ctx, cfg.ConnString()+" user="+role)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	// nu54_p05_exchange must have no direct table SELECT access.
	if _, err := pool.Exec(ctx, "SELECT 1 FROM ledger.charge_swap_order LIMIT 1"); err == nil {
		t.Fatal("nu54_p05_exchange had direct SELECT on ledger.charge_swap_order")
	}

	pgStore := &PostgresStore{DB: pool}
	deploy := DefaultDeploymentConfig()
	qKey, wKey, rKey, payerKey, boardKey := mustKey(t), mustKey(t), mustKey(t), mustKey(t), mustKey(t)
	sim := NewSimulatedDualChain(deploy, crypto.PubkeyToAddress(qKey.PublicKey), crypto.PubkeyToAddress(wKey.PublicKey), nil, nil)
	eng, err := NewEngine(EngineConfig{
		Deployment: deploy, QuoterKey: qKey, WitnessKey: wKey, RelayerKey: rKey,
		Store: pgStore, Liquidity: sim, Verifier: sim, Submitter: sim,
	})
	if err != nil {
		t.Fatal(err)
	}

	payer := crypto.PubkeyToAddress(payerKey.PublicKey)
	board := crypto.PubkeyToAddress(boardKey.PublicKey)
	qResp, err := eng.Quoter.QuoteForward(ctx, ForwardQuoteRequest{Board: board.Hex(), Payer: payer.Hex(), USDCAmount: "10000000"})
	if err != nil {
		t.Fatalf("QuoteForward on PG failed: %v", err)
	}
	fwd, err := eng.Relayer.SubmitForward(ctx, qResp.DepositID, "0x"+strings.Repeat("11", 64)+"1b", false)
	if err != nil || fwd.State != "completed" {
		t.Fatalf("SubmitForward on PG failed: %+v (%v)", fwd, err)
	}
	completed, err := pgStore.HasCompletedPair(ctx, payer, board)
	if err != nil || !completed {
		t.Fatalf("HasCompletedPair = %v (%v)", completed, err)
	}
	rev, err := eng.QuoteAndSubmitReverse(ctx, ReverseQuoteRequest{
		OriginDepositID: qResp.DepositID, Board: board.Hex(), Beneficiary: payer.Hex(), WonAmount: "700000",
	}, 0, uint64(time.Now().Add(time.Hour).Unix()), "0x"+strings.Repeat("22", 32), "0x"+strings.Repeat("33", 64)+"1b")
	if err != nil || rev.State != "usdc_redeemed_11155111" {
		t.Fatalf("QuoteAndSubmitReverse on PG failed: %+v (%v)", rev, err)
	}
	eng.Breaker.Trip(ctx, "pg test trip")
	loaded, err := pgStore.LoadCircuitBreaker(ctx, deploy.RateProviderAddr)
	if err != nil || loaded == nil || !loaded.Tripped {
		t.Fatalf("LoadCircuitBreaker failed: %+v (%v)", loaded, err)
	}
}

func TestReverseSwapCallsSubmitCompleteRedeemAndSweepsWonPool(t *testing.T) {
	f := newTestFixture(t, false)
	ctx := context.Background()
	payerAddr := crypto.PubkeyToAddress(f.payerKey.PublicKey)
	boardAddr := crypto.PubkeyToAddress(f.boardKey.PublicKey)

	poolBefore, _ := f.sim.WonPoolAvailableWon(ctx)

	// Forward swap 20 USDC -> 28,000 KRW (2,800,000 in 0.01 won).
	fq, err := f.engine.Quoter.QuoteForward(ctx, ForwardQuoteRequest{
		Board: boardAddr.Hex(), Payer: payerAddr.Hex(), USDCAmount: "20000000",
	})
	if err != nil {
		t.Fatal(err)
	}
	depID := common.HexToHash(fq.DepositID)
	fwdDigest, err := charge.ReceiveWithAuthorizationDigest(
		f.sim.SepoliaUSDName, "1", big.NewInt(int64(f.engine.Deployment.SourceChainID)),
		f.engine.Deployment.SepoliaUSDCAddr, payerAddr, f.engine.Deployment.ChargeDepositAddr,
		big.NewInt(20_000_000), big.NewInt(0), new(big.Int).SetUint64(fq.ExpiresAt), depID,
	)
	if err != nil {
		t.Fatal(err)
	}
	fwdSig, err := charge.SignDigest(f.payerKey, fwdDigest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.engine.Relayer.SubmitForward(ctx, fq.DepositID, "0x"+hex.EncodeToString(fwdSig), false); err != nil {
		t.Fatal(err)
	}

	poolAfterFwd, _ := f.sim.WonPoolAvailableWon(ctx)
	if new(big.Int).Sub(poolBefore, poolAfterFwd).Cmp(big.NewInt(2_800_000)) != 0 {
		t.Fatalf("expected WonPool reduced by 2,800,000; before=%s after=%s", poolBefore, poolAfterFwd)
	}

	// Reverse swap 14,000 KRW (1,400,000) -> 10 USDC, then verify WonReturnVault.completeRedeem ran!
	rq, err := f.engine.Quoter.QuoteReverse(ctx, ReverseQuoteRequest{
		OriginDepositID: fq.DepositID,
		Board:           boardAddr.Hex(),
		Beneficiary:     payerAddr.Hex(),
		WonAmount:       "1400000",
	})
	if err != nil {
		t.Fatal(err)
	}
	nonce := crypto.Keccak256Hash([]byte("complete-redeem-nonce"))
	validBefore := uint64(f.now.Add(15 * time.Minute).Unix())
	revDigest, err := charge.TransferWithAuthorizationDigest(
		f.sim.WonTokenName, "1", big.NewInt(int64(f.engine.Deployment.WonChainID)),
		f.engine.Deployment.WonAssetAddr, boardAddr, f.engine.Deployment.ReturnVaultAddr,
		big.NewInt(1_400_000), big.NewInt(0), new(big.Int).SetUint64(validBefore), nonce,
	)
	if err != nil {
		t.Fatal(err)
	}
	revSig, err := charge.SignDigest(f.boardKey, revDigest)
	if err != nil {
		t.Fatal(err)
	}
	revOrder, err := f.engine.Relayer.SubmitReverse(ctx, ReverseSubmitInput{
		RedeemID:    rq.RedeemID,
		ValidAfter:  0,
		ValidBefore: validBefore,
		AuthNonce:   nonce.Hex(),
		AuthSig:     "0x" + hex.EncodeToString(revSig),
	})
	if err != nil {
		t.Fatalf("SubmitReverse failed: %v", err)
	}
	redeemID := common.HexToHash(rq.RedeemID)
	if revOrder.State != "usdc_redeemed_11155111" || revOrder.CompleteTxHash8283 == "" {
		t.Fatalf("expected completed reverse with CompleteTxHash8283, got %+v", revOrder)
	}
	if !f.sim.IsRedeemCompleted(redeemID) {
		t.Fatal("expected WonReturnVault.completeRedeem to be recorded on chain 8283")
	}
	if f.sim.VaultLockedWon().Sign() != 0 {
		t.Fatalf("expected WonReturnVault locked KRWC to sweep to 0, got %s", f.sim.VaultLockedWon())
	}
	poolAfterRev, _ := f.sim.WonPoolAvailableWon(ctx)
	if new(big.Int).Sub(poolAfterRev, poolAfterFwd).Cmp(big.NewInt(1_400_000)) != 0 {
		t.Fatalf("expected WonPool reclaimed 1,400,000; afterFwd=%s afterRev=%s", poolAfterFwd, poolAfterRev)
	}

	// Direct AttestReverseComplete produces a valid EIP-712 RedeemCompleteDigest signature.
	sepBlock := crypto.Keccak256Hash([]byte("sepolia-finalized-block"))
	validUntil := big.NewInt(f.now.Add(30 * time.Minute).Unix())
	compSig, err := f.engine.Witness.AttestReverseComplete(ctx, redeemID, sepBlock, validUntil)
	if err != nil {
		t.Fatalf("AttestReverseComplete failed: %v", err)
	}
	vaultDomain, err := charge.RedeemDomain(big.NewInt(int64(f.engine.Deployment.WonChainID)), f.engine.Deployment.ReturnVaultAddr)
	if err != nil {
		t.Fatal(err)
	}
	compDigest, err := charge.RedeemCompleteDigest(vaultDomain, redeemID, sepBlock, big.NewInt(0), validUntil)
	if err != nil {
		t.Fatal(err)
	}
	if !charge.VerifySignature(compDigest, compSig, f.engine.Witness.Address()) {
		t.Fatal("AttestReverseComplete signature did not recover witness address")
	}
}

type handlerRoundTripper struct {
	handler http.Handler
}

func (rt handlerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	rt.handler.ServeHTTP(rec, req)
	return rec.Result(), nil
}

func newInProcEthClient(t *testing.T, handler http.HandlerFunc) *ethclient.Client {
	t.Helper()
	rc, err := rpc.DialOptions(context.Background(), "http://inproc.rpc", rpc.WithHTTPClient(&http.Client{
		Transport: handlerRoundTripper{handler: handler},
	}))
	if err != nil {
		t.Fatal(err)
	}
	client := ethclient.NewClient(rc)
	t.Cleanup(client.Close)
	return client
}

type pendingVerifierWrapper struct {
	ChainVerifier
	depositNotFinal bool
}

func (p *pendingVerifierWrapper) VerifyDepositReceipt(ctx context.Context, depositID, txHash common.Hash, payer, board common.Address, usdcAmt *big.Int, allowSafe bool) (FinalizedEvidence, error) {
	if p.depositNotFinal {
		return FinalizedEvidence{}, ErrReceiptNotFinal
	}
	return p.ChainVerifier.VerifyDepositReceipt(ctx, depositID, txHash, payer, board, usdcAmt, allowSafe)
}

func TestReceiptNotFinalReturnsHTTP202AndDistinguishesMismatch(t *testing.T) {
	ctx := context.Background()
	deploy := DefaultDeploymentConfig()
	depositID := crypto.Keccak256Hash([]byte("rpc-dep-1"))
	txHash := crypto.Keccak256Hash([]byte("rpc-tx-1"))
	payer := common.HexToAddress("0x1111111111111111111111111111111111111111")
	board := common.HexToAddress("0x2222222222222222222222222222222222222222")
	beneficiary := common.HexToAddress("0x3333333333333333333333333333333333333333")

	// Construct canonical header for block 10 so canonHeader.Hash() == receipt.BlockHash.
	blockHeader := &types.Header{
		Number:      big.NewInt(10),
		Difficulty:  big.NewInt(0),
		GasLimit:    30_000_000,
		Time:        1700000000,
		ParentHash:  common.HexToHash("0x01"),
		Root:        types.EmptyRootHash,
		TxHash:      types.EmptyTxsHash,
		ReceiptHash: types.EmptyReceiptsHash,
		UncleHash:   types.EmptyUncleHash,
	}
	blockHash := blockHeader.Hash()

	var rpcMode atomic.Value
	rpcMode.Store("not_found")

	depData, err := witnessEventsABI.Events["Deposited"].Inputs.NonIndexed().Pack(
		big.NewInt(20_000_000), big.NewInt(2_800_000), big.NewInt(140_000), uint8(1), uint64(1700000600), uint64(1700007800), depositID,
	)
	if err != nil {
		t.Fatal(err)
	}
	wrongDepData, err := witnessEventsABI.Events["Deposited"].Inputs.NonIndexed().Pack(
		big.NewInt(99_000_000), big.NewInt(2_800_000), big.NewInt(140_000), uint8(1), uint64(1700000600), uint64(1700007800), depositID,
	)
	if err != nil {
		t.Fatal(err)
	}
	paidData, err := witnessEventsABI.Events["Paid"].Inputs.NonIndexed().Pack(
		big.NewInt(2_800_000), big.NewInt(2_800_000), big.NewInt(140_000), true, big.NewInt(int64(deploy.SourceChainID)), deploy.ChargeDepositAddr, blockHash,
	)
	if err != nil {
		t.Fatal(err)
	}
	redeemInData, err := witnessEventsABI.Events["RedeemInitiated"].Inputs.NonIndexed().Pack(
		beneficiary, big.NewInt(1_400_000), big.NewInt(10_000_000), big.NewInt(140_000), uint64(1700003600),
	)
	if err != nil {
		t.Fatal(err)
	}
	redeemedData, err := witnessEventsABI.Events["Redeemed"].Inputs.NonIndexed().Pack(
		big.NewInt(1_400_000), big.NewInt(10_000_000), blockHash,
	)
	if err != nil {
		t.Fatal(err)
	}

	makeLog := func(addr common.Address, topics []common.Hash, data []byte) map[string]any {
		tHex := make([]string, len(topics))
		for i, tp := range topics {
			tHex[i] = tp.Hex()
		}
		return map[string]any{
			"address":          addr.Hex(),
			"topics":           tHex,
			"data":             "0x" + hex.EncodeToString(data),
			"blockNumber":      "0xa",
			"transactionHash":  txHash.Hex(),
			"transactionIndex": "0x0",
			"blockHash":        blockHash.Hex(),
			"logIndex":         "0x0",
			"removed":          false,
		}
	}

	client := newInProcEthClient(t, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     any               `json:"id"`
			Method string            `json:"method"`
			Params []json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		mode := rpcMode.Load().(string)
		var res any
		switch req.Method {
		case "eth_getTransactionReceipt":
			switch mode {
			case "not_found":
				res = nil
			case "reverted":
				res = map[string]any{
					"transactionHash": txHash.Hex(), "blockNumber": "0xa", "blockHash": blockHash.Hex(),
					"status": "0x0", "cumulativeGasUsed": "0x5208", "gasUsed": "0x5208",
					"logs": []any{}, "logsBloom": "0x" + strings.Repeat("00", 256),
				}
			case "wrong_amount":
				res = map[string]any{
					"transactionHash": txHash.Hex(), "blockNumber": "0xa", "blockHash": blockHash.Hex(),
					"status": "0x1", "cumulativeGasUsed": "0x5208", "gasUsed": "0x5208",
					"logs":      []any{makeLog(deploy.ChargeDepositAddr, []common.Hash{topicDeposited, depositID, common.BytesToHash(payer.Bytes()), common.BytesToHash(board.Bytes())}, wrongDepData)},
					"logsBloom": "0x" + strings.Repeat("00", 256),
				}
			case "valid_all":
				res = map[string]any{
					"transactionHash": txHash.Hex(), "blockNumber": "0xa", "blockHash": blockHash.Hex(),
					"status": "0x1", "cumulativeGasUsed": "0x5208", "gasUsed": "0x5208",
					"logs": []any{
						makeLog(deploy.ChargeDepositAddr, []common.Hash{topicDeposited, depositID, common.BytesToHash(payer.Bytes()), common.BytesToHash(board.Bytes())}, depData),
						makeLog(deploy.WonPoolAddr, []common.Hash{topicPaid, depositID, common.BytesToHash(board.Bytes()), common.BytesToHash(payer.Bytes())}, paidData),
						makeLog(deploy.ReturnVaultAddr, []common.Hash{topicRedeemIn, depositID, depositID, common.BytesToHash(board.Bytes())}, redeemInData),
						makeLog(deploy.WonRedeemAddr, []common.Hash{topicRedeemed, depositID, depositID, common.BytesToHash(beneficiary.Bytes())}, redeemedData),
					},
					"logsBloom": "0x" + strings.Repeat("00", 256),
				}
			}
		case "eth_getBlockByNumber":
			res = blockHeader
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": res})
	})

	v := &RPCChainVerifier{Sepolia: client, StableNet: client, Deployment: deploy}

	// 1. Missing receipt -> ErrReceiptNotFinal (NOT ErrReceiptMismatch).
	if _, err := v.VerifyDepositReceipt(ctx, depositID, txHash, payer, board, big.NewInt(20_000_000), false); !errors.Is(err, ErrReceiptNotFinal) {
		t.Fatalf("expected ErrReceiptNotFinal for nil receipt, got %v", err)
	}

	// 2. Reverted receipt -> ErrReceiptMismatch.
	rpcMode.Store("reverted")
	if _, err := v.VerifyDepositReceipt(ctx, depositID, txHash, payer, board, big.NewInt(20_000_000), false); !errors.Is(err, ErrReceiptMismatch) {
		t.Fatalf("expected ErrReceiptMismatch for reverted tx, got %v", err)
	}

	// 3. Mismatched event amount -> ErrReceiptMismatch.
	rpcMode.Store("wrong_amount")
	if _, err := v.VerifyDepositReceipt(ctx, depositID, txHash, payer, board, big.NewInt(20_000_000), false); !errors.Is(err, ErrReceiptMismatch) {
		t.Fatalf("expected ErrReceiptMismatch for wrong event amount, got %v", err)
	}

	// 4. Valid event data decoded cleanly across all 4 verifiers (including fast flag & beneficiary).
	rpcMode.Store("valid_all")
	if _, err := v.VerifyDepositReceipt(ctx, depositID, txHash, payer, board, big.NewInt(20_000_000), false); err != nil {
		t.Fatalf("VerifyDepositReceipt valid failed: %v", err)
	}
	paidEv, err := v.VerifyWonPaidReceipt(ctx, depositID, txHash, board, big.NewInt(2_800_000))
	if err != nil || !paidEv.Fast {
		t.Fatalf("VerifyWonPaidReceipt failed or fast not decoded: %+v (%v)", paidEv, err)
	}
	if _, err := v.VerifyRedeemInitiatedReceipt(ctx, depositID, txHash, board, beneficiary, big.NewInt(1_400_000), big.NewInt(10_000_000)); err != nil {
		t.Fatalf("VerifyRedeemInitiatedReceipt valid failed: %v", err)
	}
	if _, err := v.VerifyRedeemInitiatedReceipt(ctx, depositID, txHash, board, payer, big.NewInt(1_400_000), big.NewInt(10_000_000)); !errors.Is(err, ErrReceiptMismatch) {
		t.Fatalf("expected ErrReceiptMismatch on beneficiary mismatch, got %v", err)
	}
	if _, err := v.VerifyWonRedeemedReceipt(ctx, depositID, txHash, beneficiary, big.NewInt(1_400_000), big.NewInt(10_000_000)); err != nil {
		t.Fatalf("VerifyWonRedeemedReceipt valid failed: %v", err)
	}

	// 5. HTTP layer maps ErrReceiptNotFinal -> 202 Accepted (AWAITING_FINALITY).
	f := newTestFixture(t, false)
	wrapped := &pendingVerifierWrapper{ChainVerifier: f.sim, depositNotFinal: true}
	f.engine.Witness.verifier = wrapped
	f.sim.VerifyAuthSig = false
	fq, err := f.engine.Quoter.QuoteForward(ctx, ForwardQuoteRequest{Board: board.Hex(), Payer: payer.Hex(), USDCAmount: "10000000"})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"depositId": fq.DepositID, "authorization": "0x" + strings.Repeat("11", 64) + "1b"})
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v2/exchange/forward/submit", bytes.NewReader(body)))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected HTTP 202 Accepted on ErrReceiptNotFinal, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "AWAITING_FINALITY") {
		t.Fatalf("expected AWAITING_FINALITY body, got %s", rec.Body.String())
	}
}

func TestRPCLiquidityReaderAndTokenVersion(t *testing.T) {
	ctx := context.Background()
	deploy := DefaultDeploymentConfig()
	deploy.WonAssetDecimals = 18

	balSel := hex.EncodeToString(erc20LiquidityABI.Methods["balanceOf"].ID)
	scaleSel := hex.EncodeToString(wonPoolReadABI.Methods["unitScale"].ID)
	heldSel := hex.EncodeToString(chargeDepositReadABI.Methods["totalHeld"].ID)
	verSel := hex.EncodeToString(erc20LiquidityABI.Methods["version"].ID)

	packU256 := func(v *big.Int) string {
		b := make([]byte, 32)
		v.FillBytes(b)
		return "0x" + hex.EncodeToString(b)
	}
	ten16 := new(big.Int).Exp(big.NewInt(10), big.NewInt(16), nil) // 10^(18-2)
	// WonPool holds 1,234,500 * 10^16 wei = 12,345.00 KRW (1,234,500 in 0.01 won).
	wonWei := new(big.Int).Mul(big.NewInt(1_234_500), ten16)

	var versionSupported atomic.Bool
	versionSupported.Store(true)

	client := newInProcEthClient(t, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     any               `json:"id"`
			Method string            `json:"method"`
			Params []json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var call struct {
			To    string `json:"to"`
			Data  string `json:"data"`
			Input string `json:"input"`
		}
		if len(req.Params) > 0 {
			_ = json.Unmarshal(req.Params[0], &call)
		}
		in := strings.TrimPrefix(strings.ToLower(call.Data), "0x")
		if in == "" {
			in = strings.TrimPrefix(strings.ToLower(call.Input), "0x")
		}
		to := common.HexToAddress(call.To)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(in, balSel) && to == deploy.WonAssetAddr:
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": packU256(wonWei)})
		case strings.HasPrefix(in, scaleSel) && to == deploy.WonPoolAddr:
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": packU256(ten16)})
		case strings.HasPrefix(in, heldSel) && to == deploy.ChargeDepositAddr:
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": packU256(big.NewInt(25_000_000))})
		case strings.HasPrefix(in, balSel) && to == deploy.SepoliaUSDCAddr:
			// Contract balance is higher than totalHeld (e.g. includes credited refunds); reader must pick min = totalHeld.
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": packU256(big.NewInt(40_000_000))})
		case strings.HasPrefix(in, verSel):
			if !versionSupported.Load() {
				_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32000, "message": "execution reverted"}})
				return
			}
			encoded, _ := erc20LiquidityABI.Methods["version"].Outputs.Pack("2")
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": "0x" + hex.EncodeToString(encoded)})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32000, "message": "unhandled call"}})
		}
	})

	reader := &RPCLiquidityReader{Sepolia: client, StableNet: client, Deployment: deploy}
	wonAvail, err := reader.WonPoolAvailableWon(ctx)
	if err != nil || wonAvail.Cmp(big.NewInt(1_234_500)) != 0 {
		t.Fatalf("WonPoolAvailableWon = %v (err=%v), want 1234500", wonAvail, err)
	}
	usdcAvail, err := reader.ChargeDepositAvailableUSDC(ctx)
	if err != nil || usdcAvail.Cmp(big.NewInt(25_000_000)) != 0 {
		t.Fatalf("ChargeDepositAvailableUSDC = %v (err=%v), want 25000000", usdcAvail, err)
	}

	if ver := ReadTokenVersion(ctx, client, deploy.SepoliaUSDCAddr, "1"); ver != "2" {
		t.Fatalf("ReadTokenVersion = %q, want 2", ver)
	}
	versionSupported.Store(false)
	if ver := ReadTokenVersion(ctx, client, deploy.SepoliaUSDCAddr, "1"); ver != "1" {
		t.Fatalf("ReadTokenVersion fallback = %q, want 1", ver)
	}
}

func TestDynamicChargeDepositRoundInForwardCompletion(t *testing.T) {
	f := newTestFixture(t, false)
	f.sim.VerifyAuthSig = false
	ctx := context.Background()
	payerAddr := crypto.PubkeyToAddress(f.payerKey.PublicKey)
	boardAddr := crypto.PubkeyToAddress(f.boardKey.PublicKey)

	fq, err := f.engine.Quoter.QuoteForward(ctx, ForwardQuoteRequest{
		Board: boardAddr.Hex(), Payer: payerAddr.Hex(), USDCAmount: "10000000",
	})
	if err != nil {
		t.Fatal(err)
	}
	depID := common.HexToHash(fq.DepositID)
	// Simulate an on-chain deposit whose round advanced to 3 (e.g., after contest/reject).
	f.sim.SetDepositRound(depID, 3)

	order, err := f.engine.Relayer.SubmitForward(ctx, fq.DepositID, "0x"+strings.Repeat("11", 64)+"1b", false)
	if err != nil {
		t.Fatalf("SubmitForward failed on dynamic round=3: %v", err)
	}
	if order.State != "completed" {
		t.Fatalf("expected completed state, got %+v", order)
	}
	// After ChargeDeposit.complete, simulated round should advance from 3 to 4.
	if round, _ := f.sim.ReadDepositRound(ctx, depID); round != 4 {
		t.Fatalf("expected post-complete round=4, got %d", round)
	}
}

func TestMultiDepositRedeemZeroOriginAndSplit(t *testing.T) {
	f := newTestFixture(t, false)
	f.sim.VerifyAuthSig = false
	ctx := context.Background()
	payerAddr := crypto.PubkeyToAddress(f.payerKey.PublicKey)
	boardAddr := crypto.PubkeyToAddress(f.boardKey.PublicKey)

	// Create 2 completed forward deposits of 10 USDC each (20 USDC total).
	var depIDs []string
	for i := 0; i < 2; i++ {
		fq, err := f.engine.Quoter.QuoteForward(ctx, ForwardQuoteRequest{
			Board: boardAddr.Hex(), Payer: payerAddr.Hex(), USDCAmount: "10000000",
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.engine.Relayer.SubmitForward(ctx, fq.DepositID, "0x"+strings.Repeat("11", 64)+"1b", false); err != nil {
			t.Fatal(err)
		}
		depIDs = append(depIDs, fq.DepositID)
	}

	// 1. Reverse swap with zero originDepositId for 15 USDC (21,000 KRW = 2,100,000) -> auto-splits across depIDs[0] & depIDs[1].
	rq, err := f.engine.Quoter.QuoteReverse(ctx, ReverseQuoteRequest{
		OriginDepositID: "",
		Board:           boardAddr.Hex(),
		Beneficiary:     payerAddr.Hex(),
		WonAmount:       "2100000",
	})
	if err != nil {
		t.Fatalf("QuoteReverse zero origin failed: %v", err)
	}
	rev1, err := f.engine.Relayer.SubmitReverse(ctx, ReverseSubmitInput{
		RedeemID:    rq.RedeemID,
		ValidAfter:  0,
		ValidBefore: uint64(f.now.Add(15 * time.Minute).Unix()),
		AuthNonce:   crypto.Keccak256Hash([]byte("multi-nonce-1")).Hex(),
		AuthSig:     "0x" + strings.Repeat("22", 64) + "1b",
	})
	if err != nil {
		t.Fatalf("SubmitReverse zero origin failed: %v", err)
	}
	if rev1.State != "usdc_redeemed_11155111" || rev1.CompleteTxHash8283 == "" {
		t.Fatalf("unexpected multi-deposit reverse result: %+v", rev1)
	}
	if f.sim.MultiRedeemCalls != 1 {
		t.Fatalf("expected MultiRedeemCalls=1, got %d", f.sim.MultiRedeemCalls)
	}

	// 2. Reverse swap with explicit SplitDeposits across both deposits (remaining 5 USDC -> 2 + 3).
	f.sim.SetDepositLeft(common.HexToHash(depIDs[0]), big.NewInt(2_000_000))
	f.sim.SetDepositLeft(common.HexToHash(depIDs[1]), big.NewInt(3_000_000))
	rq2, err := f.engine.Quoter.QuoteReverse(ctx, ReverseQuoteRequest{
		OriginDepositID: depIDs[0],
		Board:           boardAddr.Hex(),
		Beneficiary:     payerAddr.Hex(),
		WonAmount:       "700000", // 7,000 KRW -> 5 USDC
	})
	if err != nil {
		t.Fatal(err)
	}
	rev2, err := f.engine.Relayer.SubmitReverse(ctx, ReverseSubmitInput{
		RedeemID:    rq2.RedeemID,
		ValidAfter:  0,
		ValidBefore: uint64(f.now.Add(15 * time.Minute).Unix()),
		AuthNonce:   crypto.Keccak256Hash([]byte("multi-nonce-2")).Hex(),
		AuthSig:     "0x" + strings.Repeat("33", 64) + "1b",
		SplitDeposits: []DepositSplitWire{
			{DepositID: depIDs[0], Amount: "2000000"},
			{DepositID: depIDs[1], Amount: "3000000"},
		},
	})
	if err != nil {
		t.Fatalf("SubmitReverse explicit split failed: %v", err)
	}
	if rev2.State != "usdc_redeemed_11155111" || f.sim.MultiRedeemCalls != 2 {
		t.Fatalf("expected MultiRedeemCalls=2 and completed state, got %+v calls=%d", rev2, f.sim.MultiRedeemCalls)
	}
}

func TestEVMChainSubmitterDynamicGasAndReceiptTimeout(t *testing.T) {
	ctx := context.Background()
	relKey := mustKey(t)
	deploy := DefaultDeploymentConfig()

	var estimateCalls atomic.Int32
	var receiptPolls atomic.Int32
	var mineOnPoll atomic.Int32
	mineOnPoll.Store(999) // never mine during first test

	client := newInProcEthClient(t, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     any               `json:"id"`
			Method string            `json:"method"`
			Params []json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		var res any
		switch req.Method {
		case "eth_getTransactionCount":
			res = "0x1"
		case "eth_gasPrice":
			res = "0x3b9aca00"
		case "eth_estimateGas":
			estimateCalls.Add(1)
			res = "0x30d40" // 200,000 -> padded +20% = 240,000
		case "eth_sendRawTransaction":
			res = crypto.Keccak256Hash([]byte("sent-tx")).Hex()
		case "eth_getTransactionReceipt":
			n := receiptPolls.Add(1)
			if n >= mineOnPoll.Load() {
				res = map[string]any{
					"transactionHash": crypto.Keccak256Hash([]byte("sent-tx")).Hex(),
					"blockNumber":     "0x5", "blockHash": crypto.Keccak256Hash([]byte("blk5")).Hex(),
					"status": "0x1", "cumulativeGasUsed": "0x30d40", "gasUsed": "0x30d40",
					"logs": []any{}, "logsBloom": "0x" + strings.Repeat("00", 256),
				}
			} else {
				res = nil
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": res})
	})

	sub := &EVMChainSubmitter{
		Sepolia:        client,
		StableNet:      client,
		RelayerKey:     relKey,
		Deployment:     deploy,
		ReceiptTimeout: 60 * time.Millisecond,
		PollInterval:   15 * time.Millisecond,
	}

	// 1. Unmined tx returns ErrReceiptNotFinal after bounded timeout (and called eth_estimateGas).
	txHash, err := sub.SubmitCompleteRedeem(ctx, crypto.Keccak256Hash([]byte("r1")), crypto.Keccak256Hash([]byte("b1")), big.NewInt(1800000000), make([]byte, 65))
	if !errors.Is(err, ErrReceiptNotFinal) || txHash == (common.Hash{}) {
		t.Fatalf("expected (txHash, ErrReceiptNotFinal), got (%s, %v)", txHash.Hex(), err)
	}
	if estimateCalls.Load() != 1 {
		t.Fatalf("expected dynamic eth_estimateGas call, got %d", estimateCalls.Load())
	}

	// 2. Tx that mines on poll #2 succeeds.
	receiptPolls.Store(0)
	mineOnPoll.Store(2)
	txHash2, err := sub.SubmitCompleteRedeem(ctx, crypto.Keccak256Hash([]byte("r2")), crypto.Keccak256Hash([]byte("b2")), big.NewInt(1800000000), make([]byte, 65))
	if err != nil || txHash2 == (common.Hash{}) {
		t.Fatalf("expected mined receipt success, got (%s, %v)", txHash2.Hex(), err)
	}
}

type blockingStore struct {
	Store
	entered chan struct{}
	release chan struct{}
}

func (b *blockingStore) ListForwardOrders(ctx context.Context, limit int) ([]ChargeSwapOrder, error) {
	select {
	case b.entered <- struct{}{}:
	default:
	}
	<-b.release
	return b.Store.ListForwardOrders(ctx, limit)
}

func TestReconcilerNonOverlappingGuard(t *testing.T) {
	f := newTestFixture(t, false)
	bs := &blockingStore{
		Store:   f.engine.Store,
		entered: make(chan struct{}, 1),
		release: make(chan struct{}),
	}
	rec := NewReconciler(bs, f.engine.Relayer, f.engine.Breaker, DefaultMaxCompletionLag, "", func() time.Time { return f.now })

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = rec.ReconcileOnce(context.Background())
	}()

	<-bs.entered
	// Concurrent second tick MUST skip immediately instead of double-submitting.
	second, err := rec.ReconcileOnce(context.Background())
	if err != nil || !second.Skipped {
		t.Fatalf("expected overlapping ReconcileOnce to skip cleanly, got %+v (err=%v)", second, err)
	}
	close(bs.release)
	wg.Wait()
}

func TestDefaultDeploymentConfigAndProductionValidation(t *testing.T) {
	cfg := DefaultDeploymentConfig()

	wantReturnVault := common.HexToAddress("0x105d94e2690E5d672Fbff63C2fc11117527885Ba")
	wantWonRedeem := common.HexToAddress("0x8270890C8F2B84785F42a41cCdD695aaC3fb1053")
	if cfg.ReturnVaultAddr != wantReturnVault {
		t.Fatalf("ReturnVaultAddr = %s, want %s", cfg.ReturnVaultAddr.Hex(), wantReturnVault.Hex())
	}
	if cfg.WonRedeemAddr != wantWonRedeem {
		t.Fatalf("WonRedeemAddr = %s, want %s", cfg.WonRedeemAddr.Hex(), wantWonRedeem.Hex())
	}
	if err := ValidateProductionDeploymentConfig(cfg); err != nil {
		t.Fatalf("DefaultDeploymentConfig failed ValidateProductionDeploymentConfig: %v", err)
	}

	placeholderVault := common.HexToAddress("0x0000000000000000000000000000000000008283")
	placeholderRedeem := common.HexToAddress("0x0000000000000000000000000000000000011155")

	cases := []struct {
		name   string
		mutate func(*DeploymentConfig)
	}{
		{"zero_charge_deposit", func(c *DeploymentConfig) { c.ChargeDepositAddr = common.Address{} }},
		{"zero_sepolia_usdc", func(c *DeploymentConfig) { c.SepoliaUSDCAddr = common.Address{} }},
		{"zero_won_pool", func(c *DeploymentConfig) { c.WonPoolAddr = common.Address{} }},
		{"zero_won_asset", func(c *DeploymentConfig) { c.WonAssetAddr = common.Address{} }},
		{"zero_return_vault", func(c *DeploymentConfig) { c.ReturnVaultAddr = common.Address{} }},
		{"zero_won_redeem", func(c *DeploymentConfig) { c.WonRedeemAddr = common.Address{} }},
		{"zero_rate_provider", func(c *DeploymentConfig) { c.RateProviderAddr = common.Address{} }},
		{"placeholder_return_vault", func(c *DeploymentConfig) { c.ReturnVaultAddr = placeholderVault }},
		{"placeholder_won_redeem", func(c *DeploymentConfig) { c.WonRedeemAddr = placeholderRedeem }},
		{"placeholder_charge_deposit", func(c *DeploymentConfig) { c.ChargeDepositAddr = placeholderVault }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bad := cfg
			tc.mutate(&bad)
			if err := ValidateProductionDeploymentConfig(bad); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
