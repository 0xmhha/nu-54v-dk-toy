package settlement

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/charge"
	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/exchange"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type stubOpenOrders struct{ count int }

func (s *stubOpenOrders) CountOpenOrders(context.Context, common.Address) (int, error) {
	return s.count, nil
}

func makeWipeAttestation(t *testing.T, priv ed25519.PrivateKey, gen uint64, mode, zeroized byte) string {
	t.Helper()
	buf := make([]byte, 128)
	buf[0] = 0x8d
	buf[1] = 0x04
	buf[2] = mode
	buf[3] = zeroized
	copy(buf[4:20], []byte("NU54-HW-UID-0001"))
	seedDigest := sha256.Sum256([]byte("prev-rental-seed"))
	copy(buf[20:52], seedDigest[:])
	binary.BigEndian.PutUint64(buf[52:60], gen)
	binary.BigEndian.PutUint32(buf[60:64], 0x00020100)
	sig := ed25519.Sign(priv, buf[:64])
	copy(buf[64:128], sig)
	return "0x" + hex.EncodeToString(buf)
}

func TestRentalRedeemWipeEndToEndAndSecurityGuards(t *testing.T) {
	now := time.Date(2026, 12, 2, 14, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	quoterKey, _ := crypto.GenerateKey()
	witnessKey, _ := crypto.GenerateKey()
	relayerKey, _ := crypto.GenerateKey()
	boardKey, _ := crypto.GenerateKey()
	boardAddr := crypto.PubkeyToAddress(boardKey.PublicKey)
	returnAddr := common.HexToAddress("0x1234567890abcdef1234567890abcdef12345678")

	devPub, devPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	deploy := exchange.DefaultDeploymentConfig()
	sim := exchange.NewSimulatedDualChain(
		deploy,
		crypto.PubkeyToAddress(quoterKey.PublicKey),
		crypto.PubkeyToAddress(witnessKey.PublicKey),
		big.NewInt(500_000_000),
		big.NewInt(50_000_000_000),
	)
	sim.VerifyAuthSig = true

	eng, err := exchange.NewEngine(exchange.EngineConfig{
		Deployment: deploy,
		QuoterKey:  quoterKey,
		WitnessKey: witnessKey,
		RelayerKey: relayerKey,
		Store:      exchange.NewMemoryStore(clock),
		Liquidity:  sim,
		Verifier:   sim,
		Submitter:  sim,
		Clock:      clock,
	})
	if err != nil {
		t.Fatal(err)
	}

	openChecker := &stubOpenOrders{count: 2}
	branch := "11111111-1111-4111-8111-111111111111"
	device := "22222222-2222-4222-8222-222222222222"
	assignment := "33333333-3333-4333-8333-333333333333"
	origin := "https://ops.nu54.test"

	orch := &RentalRedeemOrchestrator{
		OpenOrders: openChecker,
		Swapper:    eng,
		DeviceKeys: func(b, d string) ed25519.PublicKey {
			if b == branch && d == device {
				return devPub
			}
			return nil
		},
		Store: NewMemoryRentalRedeemStore(clock),
		Now:   clock,
	}

	mux := http.NewServeMux()
	orch.Register(mux, func(*http.Request) (service.Principal, bool) {
		return service.Principal{Tenant: "44444444-4444-4444-8444-444444444444", Subject: "55555555-5555-4555-8555-555555555555", Role: "operator"}, true
	}, origin)

	// Sign board 0x87 EIP-3009 transferWithAuthorization for 14,000.00 KRW (1,400,000 in 0.01 won) -> 10 USDC.
	nonce := crypto.Keccak256Hash([]byte("rental-return-nonce-1"))
	validBefore := uint64(now.Add(15 * time.Minute).Unix())
	authDigest, err := charge.TransferWithAuthorizationDigest(
		sim.WonTokenName, "1",
		big.NewInt(int64(deploy.WonChainID)),
		deploy.WonAssetAddr,
		boardAddr,
		deploy.ReturnVaultAddr,
		big.NewInt(1_400_000),
		big.NewInt(0),
		new(big.Int).SetUint64(validBefore),
		nonce,
	)
	if err != nil {
		t.Fatal(err)
	}
	authSig, err := charge.SignDigest(boardKey, authDigest)
	if err != nil {
		t.Fatal(err)
	}

	call := func(body RentalRedeemWipeRequest) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/v2/operations/rental/"+branch+"/"+device+"/redeem-wipe", bytes.NewReader(raw))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	baseReq := RentalRedeemWipeRequest{
		AssignmentID:       assignment,
		Generation:         3,
		BoardAddr:          boardAddr.Hex(),
		ReturnEvmAddr:      returnAddr.Hex(),
		ResidualWonAmount:  "1400000",
		ValidAfter:         0,
		ValidBefore:        validBefore,
		AuthNonce:          nonce.Hex(),
		EIP3009AuthSig:     "0x" + hex.EncodeToString(authSig),
		WipeAttestationHex: makeWipeAttestation(t, devPriv, 3, 0x00, 0x01),
	}

	// 1. Non-zero open orders MUST be blocked with 409 OPEN_ORDERS_REMAINING.
	recOpen := call(baseReq)
	if recOpen.Code != http.StatusConflict {
		t.Fatalf("expected 409 with open orders, got %d: %s", recOpen.Code, recOpen.Body.String())
	}

	// 2. Clear open orders; forged wipe attestation signature MUST be rejected (400).
	openChecker.count = 0
	_, wrongPriv, _ := ed25519.GenerateKey(rand.Reader)
	forgedReq := baseReq
	forgedReq.ResidualWonAmount = "0"
	forgedReq.WipeAttestationHex = makeWipeAttestation(t, wrongPriv, 3, 0x00, 0x01)
	if recForged := call(forgedReq); recForged.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for forged Ed25519 wipe proof, got %d: %s", recForged.Code, recForged.Body.String())
	}

	// 3. Valid zero-open-order residual KRWC reverse-swap + valid 0x8d wipe proof closes settlement!
	recOK := call(baseReq)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 on full redeem-wipe, got %d: %s", recOK.Code, recOK.Body.String())
	}
	var reply struct {
		Status     string             `json:"status"`
		Settlement RentalRedeemRecord `json:"settlement"`
	}
	if err := json.Unmarshal(recOK.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	s := reply.Settlement
	if s.State != "closed" || !s.WipeVerified || s.WipeProofDigest == "" || s.USDCRedeemed != "10000000" || s.RedeemID == "" || s.TxHash8283 == "" || s.TxHash11155111 == "" {
		t.Fatalf("unexpected settlement result: %+v", s)
	}

	// 4. GET retrieves the persisted closed settlement.
	getRec := httptest.NewRecorder()
	mux.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/v2/operations/rental/"+branch+"/"+device+"/redeem-wipe", nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET redeem-wipe failed: %d %s", getRec.Code, getRec.Body.String())
	}
}

func TestPostgresRentalRedeemStoreMigration131(t *testing.T) {
	// The settlement package's PostgreSQL tests share one database; the integration suite sets only this one here.
	dsn := os.Getenv("P05_SETTLEMENT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL with P05 migrations")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil || !strings.HasPrefix(cfg.Database, "nu54_settlement_") {
		t.Fatal("use a disposable nu54_settlement_* database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())

	role := "nu54_rred_" + strings.TrimPrefix(cfg.Database, "nu54_settlement_")
	if _, err := admin.Exec(ctx, "CREATE ROLE "+pgx.Identifier{role}.Sanitize()+" LOGIN IN ROLE nu54_p05_settlement"); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), "DROP ROLE "+pgx.Identifier{role}.Sanitize())

	branch := "99999999-9999-4999-8999-999999999998"
	tenant := "99999999-9999-4999-8999-999999999997"
	assignment := "99999999-9999-4999-8999-999999999996"
	if _, err := admin.Exec(ctx, "INSERT INTO ledger.branch VALUES ($1,$2,'Asia/Seoul','04:00') ON CONFLICT DO NOTHING", branch, tenant); err != nil {
		t.Fatal(err)
	}

	pool, err := pgxpool.New(ctx, cfg.ConnString()+" user="+role)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, "SELECT 1 FROM ledger.rental_return_settlement LIMIT 1"); err == nil {
		t.Fatal("nu54_p05_settlement had direct SELECT on ledger.rental_return_settlement")
	}

	pgStore := &PostgresRentalRedeemStore{DB: pool}
	_, devPriv, _ := ed25519.GenerateKey(rand.Reader)
	wipeHex := makeWipeAttestation(t, devPriv, 2, 0x00, 0x01)
	parsed, err := VerifyWipeAttestation(wipeHex, 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := pgStore.Upsert(ctx, RentalRedeemRecord{
		AssignmentID:       assignment,
		BranchID:           branch,
		DeviceID:           "hw-dev-01",
		Generation:         2,
		BoardAddr:          "0x1111111111111111111111111111111111111111",
		ReturnEvmAddr:      "0x2222222222222222222222222222222222222222",
		RemainingKRWC:      "0",
		USDCRedeemed:       "0",
		WipeAttestationHex: wipeHex,
		WipeProofDigest:    "0x" + hex.EncodeToString(parsed.Digest[:]),
		State:              "closed",
	})
	if err != nil || saved.State != "closed" || !saved.WipeVerified {
		t.Fatalf("PostgresRentalRedeemStore.Upsert failed: %+v (%v)", saved, err)
	}
	got, err := pgStore.Get(ctx, branch, "hw-dev-01", 2)
	if err != nil || got.AssignmentID != assignment || got.WipeProofDigest != saved.WipeProofDigest {
		t.Fatalf("PostgresRentalRedeemStore.Get failed: %+v (%v)", got, err)
	}
}
