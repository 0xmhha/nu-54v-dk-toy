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
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/charge"
	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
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
