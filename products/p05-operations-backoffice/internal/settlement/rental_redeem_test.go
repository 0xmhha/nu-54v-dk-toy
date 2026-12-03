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

type trackingReverseSwapper struct {
	called int
	order  exchange.RedeemSwapOrder
	err    error
}

func (s *trackingReverseSwapper) QuoteAndSubmitReverse(context.Context, exchange.ReverseQuoteRequest, uint64, uint64, string, string) (exchange.RedeemSwapOrder, error) {
	s.called++
	if s.err != nil {
		return exchange.RedeemSwapOrder{}, s.err
	}
	return s.order, nil
}

func makeWipeAttestationBody(gen uint64, mode, zeroized byte) []byte {
	body := make([]byte, modeAttestBodySize)
	body[0] = 0x8d
	body[1] = 0x04
	body[2] = mode
	body[3] = zeroized
	copy(body[4:20], []byte("NU54-HW-UID-0001"))
	seedDigest := sha256.Sum256([]byte("prev-rental-seed"))
	copy(body[20:52], seedDigest[:])
	binary.BigEndian.PutUint64(body[52:60], gen)
	binary.BigEndian.PutUint32(body[60:64], 0x00020100)
	return body
}

// makeWipeAttestationV2 builds a 128-byte 0x8d attestation signed over the Design v3.1 120-byte preimage:
// domain[24] ("NU54 mode attest v2\0\0\0\0\0") || wipeNonce[32] || body[64].
func makeWipeAttestationV2(t *testing.T, priv ed25519.PrivateKey, wipeNonce []byte, gen uint64, mode, zeroized byte) string {
	t.Helper()
	body := makeWipeAttestationBody(gen, mode, zeroized)
	preimage, err := ModeAttestationPreimageV2(body, wipeNonce)
	if err != nil {
		t.Fatalf("ModeAttestationPreimageV2: %v", err)
	}
	sig := ed25519.Sign(priv, preimage[:])
	buf := make([]byte, wipeAttestationBytes)
	copy(buf[:modeAttestBodySize], body)
	copy(buf[modeAttestBodySize:], sig)
	return "0x" + hex.EncodeToString(buf)
}

func TestVerifyWipeAttestationFailClosedAndReplayProtection(t *testing.T) {
	devPub, devPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, wrongPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	nonceA := sha256.Sum256([]byte("wipe-challenge-session-A"))
	nonceB := sha256.Sum256([]byte("wipe-challenge-session-B"))
	zeroNonce := make([]byte, 32)

	// Verify exact 120-byte preimage layout byte-for-byte.
	body := makeWipeAttestationBody(7, 0x00, 0x01)
	preimage, err := ModeAttestationPreimageV2(body, nonceA[:])
	if err != nil {
		t.Fatalf("ModeAttestationPreimageV2 failed: %v", err)
	}
	if len(preimage) != 120 {
		t.Fatalf("expected 120-byte preimage, got %d", len(preimage))
	}
	wantDomain := append([]byte("NU54 mode attest v2"), 0, 0, 0, 0, 0)
	if !bytes.Equal(preimage[0:24], wantDomain) {
		t.Fatalf("preimage domain mismatch: got %x want %x", preimage[0:24], wantDomain)
	}
	if !bytes.Equal(preimage[24:56], nonceA[:]) {
		t.Fatalf("preimage nonce mismatch")
	}
	if !bytes.Equal(preimage[56:120], body) {
		t.Fatalf("preimage body mismatch")
	}

	validHex := makeWipeAttestationV2(t, devPriv, nonceA[:], 7, 0x00, 0x01)

	// 1. Valid 120B v2 preimage + matching key + matching nonce succeeds and parses exact canonical offsets.
	parsed, err := VerifyWipeAttestationWithNonce(validHex, nonceA[:], 7, devPub)
	if err != nil {
		t.Fatalf("expected valid attestation to pass, got: %v", err)
	}
	if parsed.Opcode != 0x8d || parsed.SubOp != 0x04 || parsed.DeviceMode != 0x00 || parsed.ZeroizedFlag != 0x01 {
		t.Fatalf("unexpected header fields: %+v", parsed)
	}
	if string(parsed.HwUID[:]) != "NU54-HW-UID-0001" || parsed.RentalGen != 7 || parsed.FWVersion != 0x00020100 {
		t.Fatalf("unexpected decoded offsets: %+v", parsed)
	}

	// 2. Fail-closed when devicePubKey is nil, empty, or wrong length.
	for name, badKey := range map[string]ed25519.PublicKey{
		"nil":       nil,
		"empty":     ed25519.PublicKey{},
		"short_16b": make(ed25519.PublicKey, 16),
		"long_64b":  make(ed25519.PublicKey, 64),
	} {
		if _, err := VerifyWipeAttestationWithNonce(validHex, nonceA[:], 7, badKey); !errors.Is(err, ErrInvalidWipeAttestation) {
			t.Fatalf("key=%s: expected ErrInvalidWipeAttestation, got %v", name, err)
		}
	}

	// 3. Legacy 3-arg VerifyWipeAttestation MUST fail closed (both with nil key and with valid key, because nonce is absent).
	if _, err := VerifyWipeAttestation(validHex, 7, nil); !errors.Is(err, ErrInvalidWipeAttestation) {
		t.Fatalf("VerifyWipeAttestation(nil key): expected ErrInvalidWipeAttestation, got %v", err)
	}
	if _, err := VerifyWipeAttestation(validHex, 7, devPub); !errors.Is(err, ErrInvalidWipeAttestation) {
		t.Fatalf("VerifyWipeAttestation(missing nonce): expected ErrInvalidWipeAttestation, got %v", err)
	}

	// 4. Replay attack: valid signature under nonceA MUST fail when verified under nonceB!
	if _, err := VerifyWipeAttestationWithNonce(validHex, nonceB[:], 7, devPub); !errors.Is(err, ErrInvalidWipeAttestation) {
		t.Fatalf("replay under nonceB MUST fail with ErrInvalidWipeAttestation, got %v", err)
	}

	// 5. Missing, wrong-length, or all-zero wipeNonce MUST be rejected.
	for name, badNonce := range map[string][]byte{
		"nil":      nil,
		"empty":    {},
		"short":    nonceA[:16],
		"all_zero": zeroNonce,
	} {
		if _, err := VerifyWipeAttestationWithNonce(validHex, badNonce, 7, devPub); !errors.Is(err, ErrInvalidWipeAttestation) {
			t.Fatalf("nonce=%s: expected ErrInvalidWipeAttestation, got %v", name, err)
		}
	}

	// 6. Legacy v3.0 64B raw body signature and legacy 88B (domain||body) signature MUST be rejected.
	legacy64 := make([]byte, 128)
	copy(legacy64[:64], body)
	copy(legacy64[64:], ed25519.Sign(devPriv, body))
	if _, err := VerifyWipeAttestationWithNonce("0x"+hex.EncodeToString(legacy64), nonceA[:], 7, devPub); !errors.Is(err, ErrInvalidWipeAttestation) {
		t.Fatalf("legacy 64B-signed proof MUST fail, got %v", err)
	}
	var legacy88Preimage [88]byte
	copy(legacy88Preimage[0:24], "NU54 mode attest v2")
	copy(legacy88Preimage[24:88], body)
	legacy88 := make([]byte, 128)
	copy(legacy88[:64], body)
	copy(legacy88[64:], ed25519.Sign(devPriv, legacy88Preimage[:]))
	if _, err := VerifyWipeAttestationWithNonce("0x"+hex.EncodeToString(legacy88), nonceA[:], 7, devPub); !errors.Is(err, ErrInvalidWipeAttestation) {
		t.Fatalf("legacy 88B-signed proof MUST fail, got %v", err)
	}

	// 7. Wrong key, wrong generation, non-FACTORY mode, zeroized=0, zero prevSeedDigest all rejected.
	forged := makeWipeAttestationV2(t, wrongPriv, nonceA[:], 7, 0x00, 0x01)
	if _, err := VerifyWipeAttestationWithNonce(forged, nonceA[:], 7, devPub); !errors.Is(err, ErrInvalidWipeAttestation) {
		t.Fatalf("wrong signer key MUST fail, got %v", err)
	}
	if _, err := VerifyWipeAttestationWithNonce(validHex, nonceA[:], 8, devPub); !errors.Is(err, ErrInvalidWipeAttestation) {
		t.Fatalf("generation mismatch MUST fail, got %v", err)
	}
	notFactory := makeWipeAttestationV2(t, devPriv, nonceA[:], 7, 0x01, 0x01)
	if _, err := VerifyWipeAttestationWithNonce(notFactory, nonceA[:], 7, devPub); !errors.Is(err, ErrInvalidWipeAttestation) {
		t.Fatalf("non-FACTORY mode MUST fail, got %v", err)
	}
	notZeroized := makeWipeAttestationV2(t, devPriv, nonceA[:], 7, 0x00, 0x00)
	if _, err := VerifyWipeAttestationWithNonce(notZeroized, nonceA[:], 7, devPub); !errors.Is(err, ErrInvalidWipeAttestation) {
		t.Fatalf("zeroizedFlag=0 MUST fail, got %v", err)
	}
	zeroSeedBody := makeWipeAttestationBody(7, 0x00, 0x01)
	for i := 20; i < 52; i++ {
		zeroSeedBody[i] = 0
	}
	zeroSeedPre, _ := ModeAttestationPreimageV2(zeroSeedBody, nonceA[:])
	zeroSeedBuf := make([]byte, 128)
	copy(zeroSeedBuf[:64], zeroSeedBody)
	copy(zeroSeedBuf[64:], ed25519.Sign(devPriv, zeroSeedPre[:]))
	if _, err := VerifyWipeAttestationWithNonce("0x"+hex.EncodeToString(zeroSeedBuf), nonceA[:], 7, devPub); !errors.Is(err, ErrInvalidWipeAttestation) {
		t.Fatalf("zero prevSeedDigest MUST fail, got %v", err)
	}
}

func TestRentalRedeemOrchestratorFailClosedWhenDeviceKeysNilOrEmpty(t *testing.T) {
	now := time.Date(2026, 12, 2, 14, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	_, devPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	nonceA := sha256.Sum256([]byte("wipe-nonce-fail-closed"))
	wipeHex := makeWipeAttestationV2(t, devPriv, nonceA[:], 1, 0x00, 0x01)

	branch := "11111111-1111-4111-8111-111111111111"
	device := "22222222-2222-4222-8222-222222222222"
	assignment := "33333333-3333-4333-8333-333333333333"
	boardAddr := "0x2000000000000000000000000000000000000002"
	returnAddr := "0x1234567890abcdef1234567890abcdef12345678"

	req := RentalRedeemWipeRequest{
		AssignmentID:       assignment,
		Generation:         1,
		BoardAddr:          boardAddr,
		ReturnEvmAddr:      returnAddr,
		ResidualWonAmount:  "1400000",
		AuthNonce:          "0x" + hex.EncodeToString(nonceA[:]),
		EIP3009AuthSig:     "0x" + strings.Repeat("aa", 65),
		WipeNonce:          "0x" + hex.EncodeToString(nonceA[:]),
		WipeAttestationHex: wipeHex,
	}

	// Case 1: DeviceKeys == nil (even with DevMode: true!) MUST fail closed BEFORE invoking Swapper.
	swapper := &trackingReverseSwapper{
		order: exchange.RedeemSwapOrder{
			RedeemID:       "0x" + strings.Repeat("ab", 32),
			USDCAmount:     "10000000",
			TxHash8283:     "0x" + strings.Repeat("11", 32),
			TxHash11155111: "0x" + strings.Repeat("22", 32),
			State:          "usdc_redeemed_11155111",
		},
	}
	orchNil := &RentalRedeemOrchestrator{
		OpenOrders: &stubOpenOrders{count: 0},
		Swapper:    swapper,
		DeviceKeys: nil,
		Store:      NewMemoryRentalRedeemStore(clock),
		Now:        clock,
		DevMode:    true,
	}
	if _, err := orchNil.Execute(context.Background(), branch, device, req); !errors.Is(err, ErrInvalidWipeAttestation) {
		t.Fatalf("nil DeviceKeys MUST fail closed with ErrInvalidWipeAttestation, got %v", err)
	}
	if swapper.called != 0 {
		t.Fatalf("Swapper must not be invoked when wipe attestation fails closed, called=%d", swapper.called)
	}

	// Case 2: DeviceKeys returns empty / nil key MUST fail closed.
	orchEmptyKey := &RentalRedeemOrchestrator{
		OpenOrders: &stubOpenOrders{count: 0},
		Swapper:    swapper,
		DeviceKeys: func(_, _ string) ed25519.PublicKey { return nil },
		Store:      NewMemoryRentalRedeemStore(clock),
		Now:        clock,
	}
	if _, err := orchEmptyKey.Execute(context.Background(), branch, device, req); !errors.Is(err, ErrInvalidWipeAttestation) {
		t.Fatalf("empty returned DeviceKey MUST fail closed with ErrInvalidWipeAttestation, got %v", err)
	}
	if swapper.called != 0 {
		t.Fatalf("Swapper must not be invoked when DeviceKeys returns empty key, called=%d", swapper.called)
	}
}

func TestRentalRedeemWipeEndToEndAndSecurityGuards(t *testing.T) {
	now := time.Date(2026, 12, 2, 14, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	quoterKey, _ := crypto.GenerateKey()
	witnessKey, _ := crypto.GenerateKey()
	relayerKey, _ := crypto.GenerateKey()
	payerKey, _ := crypto.GenerateKey()
	boardKey, _ := crypto.GenerateKey()
	payerAddr := crypto.PubkeyToAddress(payerKey.PublicKey)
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

	// Seed one completed forward deposit (20 USDC -> 28,000 KRW) so WonRedeem has backing deposit liquidity.
	fq, err := eng.Quoter.QuoteForward(context.Background(), exchange.ForwardQuoteRequest{
		Board:      boardAddr.Hex(),
		Payer:      payerAddr.Hex(),
		USDCAmount: "20000000",
	})
	if err != nil {
		t.Fatalf("QuoteForward seed failed: %v", err)
	}
	fwdDigest, err := charge.ReceiveWithAuthorizationDigest(
		sim.SepoliaUSDName, "1",
		big.NewInt(int64(deploy.SourceChainID)),
		deploy.SepoliaUSDCAddr,
		payerAddr,
		deploy.ChargeDepositAddr,
		big.NewInt(20_000_000),
		big.NewInt(0),
		new(big.Int).SetUint64(fq.ExpiresAt),
		common.HexToHash(fq.DepositID),
	)
	if err != nil {
		t.Fatal(err)
	}
	fwdAuthSig, err := charge.SignDigest(payerKey, fwdDigest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Relayer.SubmitForward(context.Background(), fq.DepositID, "0x"+hex.EncodeToString(fwdAuthSig), false); err != nil {
		t.Fatalf("SubmitForward seed failed: %v", err)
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
		return service.Principal{
			Tenant:  "44444444-4444-4444-8444-444444444444",
			Subject: "55555555-5555-4555-8555-555555555555",
			Role:    "operator",
			Grants:  []service.Grant{{Domain: branch}},
		}, true
	}, origin)

	// Sign board 0x87 EIP-3009 receiveWithAuthorization for 14,000.00 KRW (1,400,000 in 0.01 won) -> 10 USDC (Contract A / H-01).
	nonce := crypto.Keccak256Hash([]byte("rental-return-nonce-1"))
	validBefore := uint64(now.Add(15 * time.Minute).Unix())
	authDigest, err := charge.ReceiveWithAuthorizationDigest(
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

	wipeNonceA := sha256.Sum256([]byte("wipe-nonce-A"))
	wipeNonceB := sha256.Sum256([]byte("wipe-nonce-B"))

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
		OriginDepositID:    fq.DepositID,
		ResidualWonAmount:  "1400000",
		ValidAfter:         0,
		ValidBefore:        validBefore,
		AuthNonce:          nonce.Hex(),
		EIP3009AuthSig:     "0x" + hex.EncodeToString(authSig),
		WipeNonce:          "0x" + hex.EncodeToString(wipeNonceA[:]),
		WipeAttestationHex: makeWipeAttestationV2(t, devPriv, wipeNonceA[:], 3, 0x00, 0x01),
	}

	// 1. Non-zero open orders MUST be blocked with 409 OPEN_ORDERS_REMAINING.
	recOpen := call(baseReq)
	if recOpen.Code != http.StatusConflict {
		t.Fatalf("expected 409 with open orders, got %d: %s", recOpen.Code, recOpen.Body.String())
	}

	// 2. Clear open orders; missing wipeNonce, zero wipeNonce, replay under nonceB, and forged signature MUST all be rejected (400).
	openChecker.count = 0

	missingNonceReq := baseReq
	missingNonceReq.ResidualWonAmount = "0"
	missingNonceReq.WipeNonce = ""
	if rec := call(missingNonceReq); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing wipeNonce, got %d: %s", rec.Code, rec.Body.String())
	}

	zeroNonceReq := baseReq
	zeroNonceReq.ResidualWonAmount = "0"
	zeroNonceReq.WipeNonce = "0x" + strings.Repeat("00", 32)
	if rec := call(zeroNonceReq); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for all-zero wipeNonce, got %d: %s", rec.Code, rec.Body.String())
	}

	replayReq := baseReq
	replayReq.ResidualWonAmount = "0"
	replayReq.WipeNonce = "0x" + hex.EncodeToString(wipeNonceB[:]) // proof was signed over wipeNonceA!
	if rec := call(replayReq); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for replayed attestation under different wipeNonce, got %d: %s", rec.Code, rec.Body.String())
	}

	_, wrongPriv, _ := ed25519.GenerateKey(rand.Reader)
	forgedReq := baseReq
	forgedReq.ResidualWonAmount = "0"
	forgedReq.WipeAttestationHex = makeWipeAttestationV2(t, wrongPriv, wipeNonceA[:], 3, 0x00, 0x01)
	if recForged := call(forgedReq); recForged.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for forged Ed25519 wipe proof, got %d: %s", recForged.Code, recForged.Body.String())
	}

	// 3. Valid zero-open-order residual KRWC reverse-swap + valid 120B v2 0x8d wipe proof closes settlement!
	// Also test bare 64-char hex wipeNonce (without 0x prefix).
	okReq := baseReq
	okReq.WipeNonce = hex.EncodeToString(wipeNonceA[:])
	recOK := call(okReq)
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
	// Verify WonReturnVault.completeRedeem swept locked KRWC back into WonPool on chain 8283!
	if !sim.IsRedeemCompleted(common.HexToHash(s.RedeemID)) || sim.VaultLockedWon().Sign() != 0 {
		t.Fatalf("expected WonReturnVault.completeRedeem finalized & vault unlocked, completed=%v locked=%s",
			sim.IsRedeemCompleted(common.HexToHash(s.RedeemID)), sim.VaultLockedWon().String())
	}

	// 4. GET retrieves the persisted closed settlement.
	getRec := httptest.NewRecorder()
	mux.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/v2/operations/rental/"+branch+"/"+device+"/redeem-wipe", nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET redeem-wipe failed: %d %s", getRec.Code, getRec.Body.String())
	}
}

func TestRentalRedeemRetryWithNewAssignmentIDAndReceiptNotFinal(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	devPub, devPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	branch := "11111111-1111-4111-8111-111111111111"
	device := "22222222-2222-4222-8222-222222222222"
	assignmentA := "33333333-3333-4333-8333-333333333331"
	assignmentB := "33333333-3333-4333-8333-333333333332"
	boardAddr := "0x2000000000000000000000000000000000000002"
	returnAddr := "0x1234567890abcdef1234567890abcdef12345678"

	swapper := &trackingReverseSwapper{
		order: exchange.RedeemSwapOrder{
			RedeemID:       "0x" + strings.Repeat("cd", 32),
			USDCAmount:     "5000000",
			TxHash8283:     "0x" + strings.Repeat("83", 32),
			TxHash11155111: "0x" + strings.Repeat("11", 32),
			State:          "completed_8283",
		},
	}
	store := NewMemoryRentalRedeemStore(clock)
	orch := &RentalRedeemOrchestrator{
		OpenOrders: &stubOpenOrders{count: 0},
		Swapper:    swapper,
		DeviceKeys: func(b, d string) ed25519.PublicKey {
			if b == branch && d == device {
				return devPub
			}
			return nil
		},
		Store:   store,
		Now:     clock,
		DevMode: true,
	}

	// Step 1: Reverse swap only with assignmentA (no wipe attestation yet).
	step1, err := orch.Execute(context.Background(), branch, device, RentalRedeemWipeRequest{
		AssignmentID:      assignmentA,
		Generation:        4,
		BoardAddr:         boardAddr,
		ReturnEvmAddr:     returnAddr,
		ResidualWonAmount: "700000",
		AuthNonce:         "0x" + strings.Repeat("01", 32),
		EIP3009AuthSig:    "0x" + strings.Repeat("02", 65),
	})
	if err != nil {
		t.Fatalf("step1 failed: %v", err)
	}
	if step1.State != "redeemed_11155111" || step1.AssignmentID != assignmentA || step1.TxHash8283 == "" || step1.TxHash11155111 == "" {
		t.Fatalf("unexpected step1 result: %+v", step1)
	}

	// Step 2: Retry / upload wipe attestation with a NEW assignmentB for the same (branch, device, generation=4).
	wipeNonce := sha256.Sum256([]byte("retry-wipe-nonce"))
	step2, err := orch.Execute(context.Background(), branch, device, RentalRedeemWipeRequest{
		AssignmentID:       assignmentB,
		Generation:         4,
		BoardAddr:          boardAddr,
		ReturnEvmAddr:      returnAddr,
		ResidualWonAmount:  "700000",
		WipeNonce:          "0x" + hex.EncodeToString(wipeNonce[:]),
		WipeAttestationHex: makeWipeAttestationV2(t, devPriv, wipeNonce[:], 4, 0x00, 0x01),
	})
	if err != nil {
		t.Fatalf("step2 retry with new assignmentId failed: %v", err)
	}
	if step2.AssignmentID != assignmentA || step2.State != "closed" || !step2.WipeVerified ||
		step2.TxHash8283 != step1.TxHash8283 || step2.TxHash11155111 != step1.TxHash11155111 || step2.RedeemID != step1.RedeemID {
		t.Fatalf("retry did not preserve canonical settlement state: %+v", step2)
	}
	if swapper.called != 1 {
		t.Fatalf("reverse swap should not re-execute on step2 retry, called=%d", swapper.called)
	}
	listed, err := store.List(context.Background(), branch, 10)
	if err != nil || len(listed) != 1 {
		t.Fatalf("expected 1 deduplicated record in store, got %d (%v)", len(listed), err)
	}

	// Mismatched boardAddr for same (branch, device, gen=4) MUST fail.
	if _, err := orch.Execute(context.Background(), branch, device, RentalRedeemWipeRequest{
		AssignmentID: assignmentB,
		Generation:   4,
		BoardAddr:    "0x2000000000000000000000000000000000000099",
	}); !errors.Is(err, ErrInvalidRedeemWipeInput) {
		t.Fatalf("expected ErrInvalidRedeemWipeInput on boardAddr mismatch, got %v", err)
	}

	// Verify ErrReceiptNotFinal maps to HTTP 202 AWAITING_FINALITY in HandleRedeemWipe.
	pendingOrch := &RentalRedeemOrchestrator{
		OpenOrders: &stubOpenOrders{count: 0},
		Swapper:    &trackingReverseSwapper{err: exchange.ErrReceiptNotFinal},
		DeviceKeys: orch.DeviceKeys,
		Store:      NewMemoryRentalRedeemStore(clock),
		Now:        clock,
		DevMode:    true,
	}
	mux := http.NewServeMux()
	pendingOrch.Register(mux, nil, "")
	raw, _ := json.Marshal(RentalRedeemWipeRequest{
		AssignmentID:      assignmentA,
		Generation:        5,
		BoardAddr:         boardAddr,
		ReturnEvmAddr:     returnAddr,
		ResidualWonAmount: "700000",
		AuthNonce:         "0x" + strings.Repeat("01", 32),
		EIP3009AuthSig:    "0x" + strings.Repeat("02", 65),
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v2/operations/rental/"+branch+"/"+device+"/redeem-wipe", bytes.NewReader(raw)))
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), "AWAITING_FINALITY") {
		t.Fatalf("expected 202 AWAITING_FINALITY, got %d: %s", rec.Code, rec.Body.String())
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
	retryAssignment := "99999999-9999-4999-8999-999999999995"
	if _, err := admin.Exec(ctx, "INSERT INTO ledger.branch VALUES ($1,$2,'Asia/Seoul','04:00') ON CONFLICT DO NOTHING", branch, tenant); err != nil {
		t.Fatal(err)
	}

	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	poolCfg.ConnConfig.User = role
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, "SELECT 1 FROM ledger.rental_return_settlement LIMIT 1"); err == nil {
		t.Fatal("nu54_p05_settlement had direct SELECT on ledger.rental_return_settlement")
	}

	pgStore := &PostgresRentalRedeemStore{DB: pool}
	devPub, devPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	wipeNonce := sha256.Sum256([]byte("pg-test-wipe-nonce"))
	wipeHex := makeWipeAttestationV2(t, devPriv, wipeNonce[:], 2, 0x00, 0x01)
	parsed, err := VerifyWipeAttestationWithNonce(wipeHex, wipeNonce[:], 2, devPub)
	if err != nil {
		t.Fatal(err)
	}
	tx8283 := "0x" + strings.Repeat("83", 32)
	tx11155111 := "0x" + strings.Repeat("11", 32)
	saved, err := pgStore.Upsert(ctx, RentalRedeemRecord{
		AssignmentID:       assignment,
		BranchID:           branch,
		DeviceID:           "hw-dev-01",
		Generation:         2,
		BoardAddr:          "0x1111111111111111111111111111111111111111",
		ReturnEvmAddr:      "0x2222222222222222222222222222222222222222",
		RemainingKRWC:      "0",
		USDCRedeemed:       "0",
		TxHash8283:         tx8283,
		TxHash11155111:     tx11155111,
		OpenOrders:         0,
		WipeNonce:          "0x" + hex.EncodeToString(wipeNonce[:]),
		WipeAttestationHex: wipeHex,
		WipeProofDigest:    "0x" + hex.EncodeToString(parsed.Digest[:]),
		State:              "redeemed_11155111",
	})
	if err != nil || saved.State != "redeemed_11155111" || !saved.WipeVerified ||
		saved.WipeNonce != "0x"+hex.EncodeToString(wipeNonce[:]) {
		t.Fatalf("PostgresRentalRedeemStore.Upsert failed: %+v (%v)", saved, err)
	}
	// Retry with a different assignmentId for the same (branch, device, generation=2) must succeed cleanly
	// and preserve tx_hash_8283, tx_hash_11155111, and wipe_nonce via COALESCE.
	retried, err := pgStore.Upsert(ctx, RentalRedeemRecord{
		AssignmentID: retryAssignment,
		BranchID:     branch,
		DeviceID:     "hw-dev-01",
		Generation:   2,
		State:        "closed",
	})
	if err != nil || retried.AssignmentID != assignment || retried.State != "closed" ||
		retried.WipeProofDigest != saved.WipeProofDigest || retried.WipeNonce != saved.WipeNonce ||
		retried.TxHash8283 != tx8283 || retried.TxHash11155111 != tx11155111 {
		t.Fatalf("PostgresRentalRedeemStore retry with new assignmentId failed: %+v (%v)", retried, err)
	}
	got, err := pgStore.Get(ctx, branch, "hw-dev-01", 2)
	if err != nil || got.AssignmentID != assignment || got.WipeProofDigest != saved.WipeProofDigest ||
		got.WipeNonce != saved.WipeNonce || got.TxHash8283 != tx8283 || got.TxHash11155111 != tx11155111 || got.OpenOrders != 0 {
		t.Fatalf("PostgresRentalRedeemStore.Get failed: %+v (%v)", got, err)
	}
	// Migration 133 state-regression lock MUST reject overwriting a closed row directly in Postgres!
	freshPG := &PostgresRentalRedeemStore{DB: pool}
	if _, err := freshPG.Upsert(ctx, RentalRedeemRecord{
		AssignmentID: assignment,
		BranchID:     branch,
		DeviceID:     "hw-dev-01",
		Generation:   2,
		State:        "pending_sweep",
	}); !errors.Is(err, ErrWipeAttestationReplay) {
		t.Fatalf("expected state-regression lock ErrWipeAttestationReplay on closed PG row, got %v", err)
	}
	// Fresh PostgresRentalRedeemStore (zero in-memory cache) MUST detect consumed wipe_nonce via O(1) SQL RPC!
	if consumed, err := freshPG.HasConsumedWipe(ctx, "0x"+hex.EncodeToString(wipeNonce[:]), ""); err != nil || !consumed {
		t.Fatalf("fresh PG store HasConsumedWipe(wipeNonce) expected true, got consumed=%v err=%v", consumed, err)
	}
	if conflict, err := freshPG.HasAssignmentConflict(ctx, assignment, branch, "hw-dev-01", 2); err != nil || !conflict {
		t.Fatalf("fresh PG store HasAssignmentConflict expected true, got conflict=%v err=%v", conflict, err)
	}
	// Fresh orchestrator over the same Postgres store MUST reject replay of the finalized settlement (409).
	pgOrch := &RentalRedeemOrchestrator{
		OpenOrders: &stubOpenOrders{count: 0},
		DeviceKeys: func(_, _ string) ed25519.PublicKey { return devPub },
		Store:      &PostgresRentalRedeemStore{DB: pool},
		Now:        time.Now,
		DevMode:    true,
	}
	if _, err := pgOrch.Execute(ctx, branch, "hw-dev-01", RentalRedeemWipeRequest{
		AssignmentID:       retryAssignment,
		Generation:         2,
		BoardAddr:          "0x1111111111111111111111111111111111111111",
		ReturnEvmAddr:      "0x2222222222222222222222222222222222222222",
		ResidualWonAmount:  "0",
		WipeNonce:          "0x" + hex.EncodeToString(wipeNonce[:]),
		WipeAttestationHex: wipeHex,
	}); !errors.Is(err, ErrWipeAttestationReplay) {
		t.Fatalf("Postgres replay across fresh orchestrator expected ErrWipeAttestationReplay, got %v", err)
	}
}

type concurrentReverseSwapper struct {
	called atomic.Int32
	delay  time.Duration
	order  exchange.RedeemSwapOrder
	err    error
}

func (s *concurrentReverseSwapper) QuoteAndSubmitReverse(context.Context, exchange.ReverseQuoteRequest, uint64, uint64, string, string) (exchange.RedeemSwapOrder, error) {
	if s.delay > 0 {
		time.Sleep(s.delay)
	}
	s.called.Add(1)
	if s.err != nil {
		return exchange.RedeemSwapOrder{}, s.err
	}
	return s.order, nil
}

func TestRentalRedeemWipeAntiReplayHTTP(t *testing.T) {
	currentNow := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	var clockMu sync.RWMutex
	clock := func() time.Time {
		clockMu.RLock()
		defer clockMu.RUnlock()
		return currentNow
	}
	advanceClock := func(d time.Duration) {
		clockMu.Lock()
		currentNow = currentNow.Add(d)
		clockMu.Unlock()
	}

	devPub, devPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	branch := "11111111-1111-4111-8111-111111111111"
	device := "22222222-2222-4222-8222-222222222222"
	otherDevice := "22222222-2222-4222-8222-222222222229"
	assignmentA := "33333333-3333-4333-8333-333333333331"
	assignmentB := "33333333-3333-4333-8333-333333333332"
	assignmentC := "33333333-3333-4333-8333-333333333333"
	boardAddr := "0x2000000000000000000000000000000000000002"
	returnAddr := "0x1234567890abcdef1234567890abcdef12345678"
	origin := "https://ops.nu54.test"

	swapper := &trackingReverseSwapper{
		order: exchange.RedeemSwapOrder{
			RedeemID:       "0x" + strings.Repeat("aa", 32),
			USDCAmount:     "10000000",
			TxHash8283:     "0x" + strings.Repeat("83", 32),
			TxHash11155111: "0x" + strings.Repeat("11", 32),
			State:          "usdc_redeemed_11155111",
		},
	}
	store := NewMemoryRentalRedeemStore(clock)
	orch := &RentalRedeemOrchestrator{
		OpenOrders: &stubOpenOrders{count: 0},
		Swapper:    swapper,
		DeviceKeys: func(b, _ string) ed25519.PublicKey {
			if b == branch {
				return devPub
			}
			return nil
		},
		Store: store,
		Now:   clock,
	}
	mux := http.NewServeMux()
	orch.Register(mux, func(*http.Request) (service.Principal, bool) {
		return service.Principal{
			Tenant:  "44444444-4444-4444-8444-444444444444",
			Subject: "55555555-5555-4555-8555-555555555555",
			Role:    "operator",
			Grants:  []service.Grant{{Domain: branch}},
		}, true
	}, origin)

	postTo := func(dev string, body RentalRedeemWipeRequest) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/v2/operations/rental/"+branch+"/"+dev+"/redeem-wipe", bytes.NewReader(raw))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	nonceA := sha256.Sum256([]byte("anti-replay-nonce-A"))
	nonceB := sha256.Sum256([]byte("anti-replay-nonce-B"))
	nonceC := sha256.Sum256([]byte("anti-replay-nonce-C"))
	nonceD := sha256.Sum256([]byte("anti-replay-nonce-D"))
	nonceE := sha256.Sum256([]byte("anti-replay-nonce-E"))
	attestA := makeWipeAttestationV2(t, devPriv, nonceA[:], 10, 0x00, 0x01)

	baseReq := RentalRedeemWipeRequest{
		AssignmentID:       assignmentA,
		Generation:         10,
		BoardAddr:          boardAddr,
		ReturnEvmAddr:      returnAddr,
		ResidualWonAmount:  "1400000",
		AuthNonce:          "0x" + strings.Repeat("55", 32),
		EIP3009AuthSig:     "0x" + strings.Repeat("66", 65),
		WipeNonce:          "0x" + hex.EncodeToString(nonceA[:]),
		WipeAttestationHex: attestA,
	}

	// 1. First valid 128B 0x8d attestation -> 200 OK, wipeVerified: true, state: closed.
	rec1 := postTo(device, baseReq)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first valid attestation expected 200, got %d: %s", rec1.Code, rec1.Body.String())
	}
	var reply1 struct {
		Status     string             `json:"status"`
		Settlement RentalRedeemRecord `json:"settlement"`
	}
	if err := json.Unmarshal(rec1.Body.Bytes(), &reply1); err != nil {
		t.Fatal(err)
	}
	if !reply1.Settlement.WipeVerified || reply1.Settlement.State != "closed" || reply1.Settlement.AssignmentID != assignmentA {
		t.Fatalf("unexpected first settlement: %+v", reply1.Settlement)
	}
	initialUpdatedAt := reply1.Settlement.UpdatedAt
	if swapper.called != 1 {
		t.Fatalf("expected swapper called once, got %d", swapper.called)
	}

	// Advance clock so any unintended upsert would bump updatedAt.
	advanceClock(30 * time.Second)

	// 2. Replay #1: Same 128B attestation + same assignmentId + same wipeNonce -> 409 Conflict, record untouched.
	recReplay1 := postTo(device, baseReq)
	if recReplay1.Code != http.StatusConflict {
		t.Fatalf("replay #1 expected 409 Conflict, got %d: %s", recReplay1.Code, recReplay1.Body.String())
	}
	var errReply1 struct {
		Status     string             `json:"status"`
		Error      string             `json:"error"`
		Settlement RentalRedeemRecord `json:"settlement"`
	}
	if err := json.Unmarshal(recReplay1.Body.Bytes(), &errReply1); err != nil {
		t.Fatal(err)
	}
	if errReply1.Error != "WIPE_ATTESTATION_REPLAY" || !errReply1.Settlement.UpdatedAt.Equal(initialUpdatedAt) || errReply1.Settlement.AssignmentID != assignmentA {
		t.Fatalf("replay #1 unexpected body: %+v (want updatedAt=%v)", errReply1, initialUpdatedAt)
	}
	if swapper.called != 1 {
		t.Fatalf("replay #1 must not invoke swapper, called=%d", swapper.called)
	}

	// 3. Replay #2: Same 128B attestation + different assignmentId + same wipeNonce -> 409 Conflict.
	advanceClock(30 * time.Second)
	replay2 := baseReq
	replay2.AssignmentID = assignmentB
	recReplay2 := postTo(device, replay2)
	if recReplay2.Code != http.StatusConflict || !strings.Contains(recReplay2.Body.String(), "WIPE_ATTESTATION_REPLAY") {
		t.Fatalf("replay #2 (different assignmentId) expected 409 WIPE_ATTESTATION_REPLAY, got %d: %s", recReplay2.Code, recReplay2.Body.String())
	}

	// 3b. Replay #2b: Same wipeNonce formatted uppercase without 0x prefix -> still 409 Conflict.
	replay2b := replay2
	replay2b.WipeNonce = strings.ToUpper(hex.EncodeToString(nonceA[:]))
	if rec := postTo(device, replay2b); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "WIPE_ATTESTATION_REPLAY") {
		t.Fatalf("replay #2b (uppercase bare nonce) expected 409 WIPE_ATTESTATION_REPLAY, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify persisted record is completely untouched and updatedAt was NOT bumped.
	persisted, err := store.Get(context.Background(), branch, device, 10)
	if err != nil {
		t.Fatalf("store.Get failed: %v", err)
	}
	if persisted.AssignmentID != assignmentA || !persisted.UpdatedAt.Equal(initialUpdatedAt) || !persisted.WipeVerified {
		t.Fatalf("persisted settlement mutated by replay: %+v (want assignment=%s updatedAt=%v)", persisted, assignmentA, initialUpdatedAt)
	}

	// 4. Replay #3: Same 128B attestation + NEW wipeNonce -> 400 Bad Request (INVALID_WIPE_ATTESTATION).
	replay3 := baseReq
	replay3.WipeNonce = "0x" + hex.EncodeToString(nonceB[:])
	recReplay3 := postTo(device, replay3)
	if recReplay3.Code != http.StatusBadRequest || !strings.Contains(recReplay3.Body.String(), "INVALID_WIPE_ATTESTATION") {
		t.Fatalf("replay #3 (new wipeNonce) expected 400 INVALID_WIPE_ATTESTATION, got %d: %s", recReplay3.Code, recReplay3.Body.String())
	}

	// 5. Zero wipeNonce -> 400 Bad Request (INVALID_WIPE_ATTESTATION).
	zeroReq := baseReq
	zeroReq.WipeNonce = "0x" + strings.Repeat("00", 32)
	if rec := postTo(device, zeroReq); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "INVALID_WIPE_ATTESTATION") {
		t.Fatalf("zero wipeNonce expected 400 INVALID_WIPE_ATTESTATION, got %d: %s", rec.Code, rec.Body.String())
	}

	// 6. Tampered 1-byte signature (tested with both consumed nonceA and fresh nonceC) -> 400 INVALID_WIPE_ATTESTATION.
	rawAttest, err := hex.DecodeString(strings.TrimPrefix(attestA, "0x"))
	if err != nil {
		t.Fatal(err)
	}
	rawAttest[96] ^= 0x80
	tamperedHex := "0x" + hex.EncodeToString(rawAttest)
	for _, tc := range []struct {
		name  string
		nonce [32]byte
	}{
		{"same_nonce", nonceA},
		{"fresh_nonce", nonceC},
	} {
		tamperedReq := baseReq
		tamperedReq.WipeNonce = "0x" + hex.EncodeToString(tc.nonce[:])
		tamperedReq.WipeAttestationHex = tamperedHex
		if rec := postTo(device, tamperedReq); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "INVALID_WIPE_ATTESTATION") {
			t.Fatalf("tampered 1-byte sig (%s) expected 400 INVALID_WIPE_ATTESTATION, got %d: %s", tc.name, rec.Code, rec.Body.String())
		}
	}

	// 7. Cross-generation & cross-device reuse of consumed wipeNonceA / attestA -> 409 WIPE_ATTESTATION_REPLAY.
	crossGenReq := baseReq
	crossGenReq.AssignmentID = assignmentB
	crossGenReq.Generation = 11
	crossGenReq.WipeAttestationHex = makeWipeAttestationV2(t, devPriv, nonceA[:], 11, 0x00, 0x01)
	if rec := postTo(device, crossGenReq); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "WIPE_ATTESTATION_REPLAY") {
		t.Fatalf("cross-gen consumed nonce reuse expected 409 WIPE_ATTESTATION_REPLAY, got %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := store.Get(context.Background(), branch, device, 11); !errors.Is(err, ErrRedeemRecordNotFound) {
		t.Fatalf("cross-gen replay must not persist gen=11, got err=%v", err)
	}
	crossDevReq := baseReq
	crossDevReq.AssignmentID = assignmentC
	if rec := postTo(otherDevice, crossDevReq); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "WIPE_ATTESTATION_REPLAY") {
		t.Fatalf("cross-device replay expected 409 WIPE_ATTESTATION_REPLAY, got %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := store.Get(context.Background(), branch, otherDevice, 10); !errors.Is(err, ErrRedeemRecordNotFound) {
		t.Fatalf("cross-device replay must not persist otherDevice, got err=%v", err)
	}
	if swapper.called != 1 {
		t.Fatalf("none of the rejected replays may invoke swapper, called=%d", swapper.called)
	}

	// 8. Legitimate new generation (gen=11) with fresh wipeNonceD -> 200 OK.
	freshGenReq := baseReq
	freshGenReq.AssignmentID = assignmentB
	freshGenReq.Generation = 11
	freshGenReq.ResidualWonAmount = "0"
	freshGenReq.WipeNonce = "0x" + hex.EncodeToString(nonceD[:])
	freshGenReq.WipeAttestationHex = makeWipeAttestationV2(t, devPriv, nonceD[:], 11, 0x00, 0x01)
	if rec := postTo(device, freshGenReq); rec.Code != http.StatusOK {
		t.Fatalf("fresh gen=11 with new wipeNonceD expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// 9. Restarted orchestrator backed by the same store MUST still reject replays (409).
	restartedOrch := &RentalRedeemOrchestrator{
		OpenOrders: &stubOpenOrders{count: 0},
		Swapper:    swapper,
		DeviceKeys: orch.DeviceKeys,
		Store:      store,
		Now:        clock,
		DevMode:    true,
	}
	if _, err := restartedOrch.Execute(context.Background(), branch, device, baseReq); !errors.Is(err, ErrWipeAttestationReplay) {
		t.Fatalf("restarted orchestrator replay #1 expected ErrWipeAttestationReplay, got %v", err)
	}
	if _, err := restartedOrch.Execute(context.Background(), branch, device, replay2); !errors.Is(err, ErrWipeAttestationReplay) {
		t.Fatalf("restarted orchestrator replay #2 expected ErrWipeAttestationReplay, got %v", err)
	}
	if _, err := restartedOrch.Execute(context.Background(), branch, device, RentalRedeemWipeRequest{
		AssignmentID:       assignmentC,
		Generation:         12,
		BoardAddr:          boardAddr,
		ReturnEvmAddr:      returnAddr,
		ResidualWonAmount:  "0",
		WipeNonce:          "0x" + hex.EncodeToString(nonceA[:]),
		WipeAttestationHex: makeWipeAttestationV2(t, devPriv, nonceA[:], 12, 0x00, 0x01),
	}); !errors.Is(err, ErrWipeAttestationReplay) {
		t.Fatalf("restarted orchestrator cross-gen consumed nonceA expected ErrWipeAttestationReplay, got %v", err)
	}

	// 10. Transient swap failure (ErrReceiptNotFinal -> 202) MUST NOT consume wipeNonceE;
	// legitimate retry after finality succeeds (200), then replay fails (409).
	swapper.err = exchange.ErrReceiptNotFinal
	pendingReq := RentalRedeemWipeRequest{
		AssignmentID:       assignmentC,
		Generation:         12,
		BoardAddr:          boardAddr,
		ReturnEvmAddr:      returnAddr,
		ResidualWonAmount:  "700000",
		AuthNonce:          "0x" + strings.Repeat("77", 32),
		EIP3009AuthSig:     "0x" + strings.Repeat("88", 65),
		WipeNonce:          "0x" + hex.EncodeToString(nonceE[:]),
		WipeAttestationHex: makeWipeAttestationV2(t, devPriv, nonceE[:], 12, 0x00, 0x01),
	}
	if rec := postTo(device, pendingReq); rec.Code != http.StatusAccepted {
		t.Fatalf("transient ErrReceiptNotFinal expected 202, got %d: %s", rec.Code, rec.Body.String())
	}
	swapper.err = nil
	if rec := postTo(device, pendingReq); rec.Code != http.StatusOK {
		t.Fatalf("retry after ErrReceiptNotFinal expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := postTo(device, pendingReq); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "WIPE_ATTESTATION_REPLAY") {
		t.Fatalf("replay after successful retry expected 409 WIPE_ATTESTATION_REPLAY, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRentalRedeemWipeAntiReplayConcurrent(t *testing.T) {
	now := time.Date(2026, 12, 3, 11, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	devPub, devPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	branch := "11111111-1111-4111-8111-111111111111"
	device := "22222222-2222-4222-8222-222222222222"
	assignmentA := "33333333-3333-4333-8333-333333333331"
	assignmentB := "33333333-3333-4333-8333-333333333332"
	boardAddr := "0x2000000000000000000000000000000000000002"
	returnAddr := "0x1234567890abcdef1234567890abcdef12345678"

	swapper := &concurrentReverseSwapper{
		delay: 15 * time.Millisecond,
		order: exchange.RedeemSwapOrder{
			RedeemID:       "0x" + strings.Repeat("cc", 32),
			USDCAmount:     "5000000",
			TxHash8283:     "0x" + strings.Repeat("83", 32),
			TxHash11155111: "0x" + strings.Repeat("11", 32),
			State:          "usdc_redeemed_11155111",
		},
	}
	store := NewMemoryRentalRedeemStore(clock)
	orch := &RentalRedeemOrchestrator{
		OpenOrders: &stubOpenOrders{count: 0},
		Swapper:    swapper,
		DeviceKeys: func(_, _ string) ed25519.PublicKey { return devPub },
		Store:      store,
		Now:        clock,
		DevMode:    true,
	}

	nonce := sha256.Sum256([]byte("concurrent-wipe-nonce"))
	attest := makeWipeAttestationV2(t, devPriv, nonce[:], 20, 0x00, 0x01)

	const workers = 12
	var wg sync.WaitGroup
	start := make(chan struct{})
	var succeeded atomic.Int32
	var replayed atomic.Int32
	var unexpectedErrs atomic.Int32

	for i := 0; i < workers; i++ {
		wg.Add(1)
		asg := assignmentA
		if i%2 == 1 {
			asg = assignmentB
		}
		go func(assignmentID string) {
			defer wg.Done()
			<-start
			rec, err := orch.Execute(context.Background(), branch, device, RentalRedeemWipeRequest{
				AssignmentID:       assignmentID,
				Generation:         20,
				BoardAddr:          boardAddr,
				ReturnEvmAddr:      returnAddr,
				ResidualWonAmount:  "700000",
				AuthNonce:          "0x" + strings.Repeat("12", 32),
				EIP3009AuthSig:     "0x" + strings.Repeat("34", 65),
				WipeNonce:          "0x" + hex.EncodeToString(nonce[:]),
				WipeAttestationHex: attest,
			})
			switch {
			case err == nil:
				if rec.WipeVerified && rec.State == "closed" {
					succeeded.Add(1)
				} else {
					unexpectedErrs.Add(1)
				}
			case errors.Is(err, ErrWipeAttestationReplay):
				replayed.Add(1)
			default:
				unexpectedErrs.Add(1)
			}
		}(asg)
	}
	close(start)
	wg.Wait()

	if succeeded.Load() != 1 || replayed.Load() != workers-1 || unexpectedErrs.Load() != 0 {
		t.Fatalf("concurrent replay guard mismatch: succeeded=%d replayed=%d unexpected=%d",
			succeeded.Load(), replayed.Load(), unexpectedErrs.Load())
	}
	if swapper.called.Load() != 1 {
		t.Fatalf("expected exactly 1 swap execution under concurrent replay, got %d", swapper.called.Load())
	}
	listed, err := store.List(context.Background(), branch, 10)
	if err != nil || len(listed) != 1 {
		t.Fatalf("expected 1 persisted settlement, got %d (%v)", len(listed), err)
	}
}

func TestRentalRedeemWipeAntiReplayWipedFactoryAndTwoStep(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	devPub, devPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	branch := "11111111-1111-4111-8111-111111111111"
	device := "22222222-2222-4222-8222-222222222222"
	assignmentA := "33333333-3333-4333-8333-333333333331"
	assignmentB := "33333333-3333-4333-8333-333333333332"
	assignmentC := "33333333-3333-4333-8333-333333333333"
	assignmentD := "33333333-3333-4333-8333-333333333334"
	boardAddr := "0x2000000000000000000000000000000000000002"
	returnAddr := "0x1234567890abcdef1234567890abcdef12345678"

	// Case A: wiped_factory state (swap still swept_8283, wipe verified) MUST reject replay with 409.
	swapper := &trackingReverseSwapper{
		order: exchange.RedeemSwapOrder{
			RedeemID:   "0x" + strings.Repeat("de", 32),
			USDCAmount: "5000000",
			TxHash8283: "0x" + strings.Repeat("83", 32),
			State:      "won_locked_8283",
		},
	}
	store := NewMemoryRentalRedeemStore(clock)
	orch := &RentalRedeemOrchestrator{
		OpenOrders: &stubOpenOrders{count: 0},
		Swapper:    swapper,
		DeviceKeys: func(_, _ string) ed25519.PublicKey { return devPub },
		Store:      store,
		Now:        clock,
		DevMode:    true,
	}
	nonce1 := sha256.Sum256([]byte("wiped-factory-nonce"))
	req1 := RentalRedeemWipeRequest{
		AssignmentID:       assignmentA,
		Generation:         30,
		BoardAddr:          boardAddr,
		ReturnEvmAddr:      returnAddr,
		ResidualWonAmount:  "700000",
		AuthNonce:          "0x" + strings.Repeat("aa", 32),
		EIP3009AuthSig:     "0x" + strings.Repeat("bb", 65),
		WipeNonce:          "0x" + hex.EncodeToString(nonce1[:]),
		WipeAttestationHex: makeWipeAttestationV2(t, devPriv, nonce1[:], 30, 0x00, 0x01),
	}
	res1, err := orch.Execute(context.Background(), branch, device, req1)
	if err != nil || res1.State != "wiped_factory" || !res1.WipeVerified {
		t.Fatalf("expected wiped_factory with wipeVerified=true, got %+v (%v)", res1, err)
	}
	now = now.Add(time.Minute)
	if _, err := orch.Execute(context.Background(), branch, device, req1); !errors.Is(err, ErrWipeAttestationReplay) {
		t.Fatalf("replay against wiped_factory expected ErrWipeAttestationReplay, got %v", err)
	}
	req1DiffAsg := req1
	req1DiffAsg.AssignmentID = assignmentB
	if _, err := orch.Execute(context.Background(), branch, device, req1DiffAsg); !errors.Is(err, ErrWipeAttestationReplay) {
		t.Fatalf("replay with different assignment against wiped_factory expected ErrWipeAttestationReplay, got %v", err)
	}
	got1, err := store.Get(context.Background(), branch, device, 30)
	if err != nil || !got1.UpdatedAt.Equal(res1.UpdatedAt) {
		t.Fatalf("wiped_factory settlement mutated on replay: %+v vs %+v", got1, res1)
	}

	// Reusing already-finalized assignmentA on a DIFFERENT generation (gen=31) MUST be rejected with 409
	// so it can never overwrite the finalized gen=30 record.
	swapper.order.State = "usdc_redeemed_11155111"
	if _, err := orch.Execute(context.Background(), branch, device, RentalRedeemWipeRequest{
		AssignmentID:      assignmentA,
		Generation:        31,
		BoardAddr:         boardAddr,
		ReturnEvmAddr:     returnAddr,
		ResidualWonAmount: "700000",
		AuthNonce:         "0x" + strings.Repeat("cc", 32),
		EIP3009AuthSig:    "0x" + strings.Repeat("dd", 65),
	}); !errors.Is(err, ErrWipeAttestationReplay) {
		t.Fatalf("reusing finalized assignmentA on gen=31 expected ErrWipeAttestationReplay, got %v", err)
	}
	got1After, err := store.Get(context.Background(), branch, device, 30)
	if err != nil || got1After.State != "wiped_factory" || !got1After.UpdatedAt.Equal(res1.UpdatedAt) {
		t.Fatalf("gen=30 settlement corrupted by assignmentA reuse: %+v", got1After)
	}

	// Case B: Two-step flow (step 1 redeemed without wipe -> step 2 wipe closes -> step 3 replay rejected).
	step1, err := orch.Execute(context.Background(), branch, device, RentalRedeemWipeRequest{
		AssignmentID:      assignmentC,
		Generation:        31,
		BoardAddr:         boardAddr,
		ReturnEvmAddr:     returnAddr,
		ResidualWonAmount: "700000",
		AuthNonce:         "0x" + strings.Repeat("cc", 32),
		EIP3009AuthSig:    "0x" + strings.Repeat("dd", 65),
	})
	if err != nil || step1.State != "redeemed_11155111" || step1.WipeVerified {
		t.Fatalf("two-step step1 unexpected: %+v (%v)", step1, err)
	}
	nonce2 := sha256.Sum256([]byte("two-step-wipe-nonce"))
	step2Req := RentalRedeemWipeRequest{
		AssignmentID:       assignmentD,
		Generation:         31,
		BoardAddr:          boardAddr,
		ReturnEvmAddr:      returnAddr,
		ResidualWonAmount:  "700000",
		WipeNonce:          "0x" + hex.EncodeToString(nonce2[:]),
		WipeAttestationHex: makeWipeAttestationV2(t, devPriv, nonce2[:], 31, 0x00, 0x01),
	}
	step2, err := orch.Execute(context.Background(), branch, device, step2Req)
	if err != nil || step2.State != "closed" || !step2.WipeVerified || step2.AssignmentID != assignmentC {
		t.Fatalf("two-step step2 unexpected: %+v (%v)", step2, err)
	}
	if _, err := orch.Execute(context.Background(), branch, device, step2Req); !errors.Is(err, ErrWipeAttestationReplay) {
		t.Fatalf("replay of two-step wipe expected ErrWipeAttestationReplay, got %v", err)
	}
}

func TestPostgresRentalRedeemStoreReplayTracking(t *testing.T) {
	pgStore := &PostgresRentalRedeemStore{}
	nonce := "0x" + strings.Repeat("ab", 32)
	digest := "0x" + strings.Repeat("cd", 32)

	consumed, err := pgStore.HasConsumedWipe(context.Background(), nonce, digest)
	if err != nil || consumed {
		t.Fatalf("fresh PostgresRentalRedeemStore must report not consumed, got consumed=%v err=%v", consumed, err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pgStore.RecordConsumedWipe(strings.ToUpper(strings.TrimPrefix(nonce, "0x")), digest, "33333333-3333-4333-8333-333333333331")
			_, _ = pgStore.HasConsumedWipe(context.Background(), nonce, "")
		}()
	}
	wg.Wait()

	if ok, err := pgStore.HasConsumedWipe(context.Background(), nonce, ""); err != nil || !ok {
		t.Fatalf("expected consumed nonce=true, got ok=%v err=%v", ok, err)
	}
	if ok, err := pgStore.HasConsumedWipe(context.Background(), "", strings.ToUpper(strings.TrimPrefix(digest, "0x"))); err != nil || !ok {
		t.Fatalf("expected consumed digest=true, got ok=%v err=%v", ok, err)
	}
	if conflict, err := pgStore.HasAssignmentConflict(context.Background(), "33333333-3333-4333-8333-333333333331", "11111111-1111-4111-8111-111111111111", "dev-1", 99); err != nil || !conflict {
		t.Fatalf("expected consumed assignment conflict=true, got conflict=%v err=%v", conflict, err)
	}
	if conflict, err := pgStore.HasAssignmentConflict(context.Background(), "33333333-3333-4333-8333-333333333399", "11111111-1111-4111-8111-111111111111", "dev-1", 99); err != nil || conflict {
		t.Fatalf("expected fresh assignment conflict=false, got conflict=%v err=%v", conflict, err)
	}
}

type stubBalanceReader struct {
	bal *big.Int
	err error
}

func (s stubBalanceReader) ResidualWon(context.Context, common.Address) (*big.Int, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.bal == nil {
		return new(big.Int), nil
	}
	return new(big.Int).Set(s.bal), nil
}

func TestRentalRedeemAuthoritativeBalanceCheck(t *testing.T) {
	now := time.Date(2026, 12, 3, 13, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	devPub, devPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	branch := "11111111-1111-4111-8111-111111111111"
	device := "22222222-2222-4222-8222-222222222222"
	boardAddr := "0x2000000000000000000000000000000000000002"
	returnAddr := "0x1234567890abcdef1234567890abcdef12345678"
	origin := "https://ops.nu54.test"

	newOrch := func(bal *big.Int) (*RentalRedeemOrchestrator, *trackingReverseSwapper, *MemoryRentalRedeemStore, *http.ServeMux) {
		swapper := &trackingReverseSwapper{
			order: exchange.RedeemSwapOrder{
				RedeemID:       "0x" + strings.Repeat("aa", 32),
				USDCAmount:     "10000000",
				TxHash8283:     "0x" + strings.Repeat("83", 32),
				TxHash11155111: "0x" + strings.Repeat("11", 32),
				State:          "usdc_redeemed_11155111",
			},
		}
		store := NewMemoryRentalRedeemStore(clock)
		orch := &RentalRedeemOrchestrator{
			OpenOrders: &stubOpenOrders{count: 0},
			Balances:   stubBalanceReader{bal: bal},
			Swapper:    swapper,
			DeviceKeys: func(_, _ string) ed25519.PublicKey { return devPub },
			Store:      store,
			Now:        clock,
		}
		mux := http.NewServeMux()
		orch.Register(mux, func(*http.Request) (service.Principal, bool) {
			return service.Principal{
				Tenant:  "44444444-4444-4444-8444-444444444444",
				Subject: "55555555-5555-4555-8555-555555555555",
				Role:    "operator",
				Grants:  []service.Grant{{Domain: branch}},
			}, true
		}, origin)
		return orch, swapper, store, mux
	}

	postReq := func(mux *http.ServeMux, req RentalRedeemWipeRequest) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(req)
		httpReq := httptest.NewRequest(http.MethodPost, "/v2/operations/rental/"+branch+"/"+device+"/redeem-wipe", bytes.NewReader(raw))
		httpReq.Header.Set("Origin", origin)
		httpReq.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httpReq)
		return rec
	}

	// 1. On-chain balance = 1,400,000, client sends "0" -> 409 RESIDUAL_BALANCE_MISMATCH, Swapper untouched, not closed.
	{
		orch, swapper, store, mux := newOrch(big.NewInt(1_400_000))
		nonce1 := sha256.Sum256([]byte("auth-bal-nonce-1"))
		req := RentalRedeemWipeRequest{
			AssignmentID:       "33333333-3333-4333-8333-333333333301",
			Generation:         41,
			BoardAddr:          boardAddr,
			ReturnEvmAddr:      returnAddr,
			ResidualWonAmount:  "0",
			WipeNonce:          "0x" + hex.EncodeToString(nonce1[:]),
			WipeAttestationHex: makeWipeAttestationV2(t, devPriv, nonce1[:], 41, 0x00, 0x01),
		}
		if _, err := orch.Execute(context.Background(), branch, device, req); !errors.Is(err, ErrResidualBalanceMismatch) {
			t.Fatalf("expected ErrResidualBalanceMismatch, got %v", err)
		}
		rec := postReq(mux, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409 Conflict, got %d: %s", rec.Code, rec.Body.String())
		}
		var body struct {
			Error      string             `json:"error"`
			Settlement RentalRedeemRecord `json:"settlement"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Error != "RESIDUAL_BALANCE_MISMATCH" || body.Settlement.RemainingKRWC != "1400000" {
			t.Fatalf("unexpected mismatch reply: %+v", body)
		}
		if swapper.called != 0 {
			t.Fatalf("Swapper must not be called on residual mismatch, called=%d", swapper.called)
		}
		if _, err := store.Get(context.Background(), branch, device, 41); !errors.Is(err, ErrRedeemRecordNotFound) {
			t.Fatalf("mismatched request must not persist closed record, got err=%v", err)
		}
	}

	// 2. On-chain balance = 1,400,000, client omits ResidualWonAmount ("") + no 0x87 auth -> 400; with 0x87 auth -> sweeps 1,400,000.
	{
		_, swapper, _, mux := newOrch(big.NewInt(1_400_000))
		nonce2 := sha256.Sum256([]byte("auth-bal-nonce-2"))
		attest2 := makeWipeAttestationV2(t, devPriv, nonce2[:], 42, 0x00, 0x01)
		noAuthReq := RentalRedeemWipeRequest{
			AssignmentID:       "33333333-3333-4333-8333-333333333302",
			Generation:         42,
			BoardAddr:          boardAddr,
			ReturnEvmAddr:      returnAddr,
			ResidualWonAmount:  "",
			WipeNonce:          "0x" + hex.EncodeToString(nonce2[:]),
			WipeAttestationHex: attest2,
		}
		if rec := postReq(mux, noAuthReq); rec.Code != http.StatusBadRequest {
			t.Fatalf("omitted residual without 0x87 auth expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
		if swapper.called != 0 {
			t.Fatalf("Swapper must not be called without 0x87 auth, called=%d", swapper.called)
		}

		withAuthReq := noAuthReq
		withAuthReq.AuthNonce = "0x" + strings.Repeat("55", 32)
		withAuthReq.EIP3009AuthSig = "0x" + strings.Repeat("66", 65)
		recOK := postReq(mux, withAuthReq)
		if recOK.Code != http.StatusOK {
			t.Fatalf("omitted residual with 0x87 auth expected 200, got %d: %s", recOK.Code, recOK.Body.String())
		}
		var reply struct {
			Settlement RentalRedeemRecord `json:"settlement"`
		}
		if err := json.Unmarshal(recOK.Body.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		if reply.Settlement.RemainingKRWC != "1400000" || reply.Settlement.State != "closed" || !reply.Settlement.WipeVerified || swapper.called != 1 {
			t.Fatalf("unexpected sweep+wipe result: %+v swapper.called=%d", reply.Settlement, swapper.called)
		}
	}

	// 3. On-chain balance = 0, client sends "100" -> 409 RESIDUAL_BALANCE_MISMATCH; omitting "" -> 200 OK clean wipe.
	{
		_, swapper, _, mux := newOrch(big.NewInt(0))
		nonce3 := sha256.Sum256([]byte("auth-bal-nonce-3"))
		attest3 := makeWipeAttestationV2(t, devPriv, nonce3[:], 43, 0x00, 0x01)
		mismatchReq := RentalRedeemWipeRequest{
			AssignmentID:       "33333333-3333-4333-8333-333333333303",
			Generation:         43,
			BoardAddr:          boardAddr,
			ReturnEvmAddr:      returnAddr,
			ResidualWonAmount:  "100",
			WipeNonce:          "0x" + hex.EncodeToString(nonce3[:]),
			WipeAttestationHex: attest3,
		}
		recMismatch := postReq(mux, mismatchReq)
		if recMismatch.Code != http.StatusConflict || !strings.Contains(recMismatch.Body.String(), "RESIDUAL_BALANCE_MISMATCH") {
			t.Fatalf("zero on-chain with client 100 expected 409 RESIDUAL_BALANCE_MISMATCH, got %d: %s", recMismatch.Code, recMismatch.Body.String())
		}

		omittedZeroReq := mismatchReq
		omittedZeroReq.ResidualWonAmount = ""
		recZeroOK := postReq(mux, omittedZeroReq)
		if recZeroOK.Code != http.StatusOK {
			t.Fatalf("zero on-chain with omitted residual expected 200, got %d: %s", recZeroOK.Code, recZeroOK.Body.String())
		}
		if swapper.called != 0 {
			t.Fatalf("zero on-chain must not invoke Swapper, called=%d", swapper.called)
		}
	}

	// 4. On-chain balance = 1,400,000, client sends matching "1400000" + valid 0x87 auth -> 200 OK.
	{
		_, swapper, _, mux := newOrch(big.NewInt(1_400_000))
		nonce4 := sha256.Sum256([]byte("auth-bal-nonce-4"))
		matchReq := RentalRedeemWipeRequest{
			AssignmentID:       "33333333-3333-4333-8333-333333333304",
			Generation:         44,
			BoardAddr:          boardAddr,
			ReturnEvmAddr:      returnAddr,
			ResidualWonAmount:  "1400000",
			AuthNonce:          "0x" + strings.Repeat("77", 32),
			EIP3009AuthSig:     "0x" + strings.Repeat("88", 65),
			WipeNonce:          "0x" + hex.EncodeToString(nonce4[:]),
			WipeAttestationHex: makeWipeAttestationV2(t, devPriv, nonce4[:], 44, 0x00, 0x01),
		}
		recOK := postReq(mux, matchReq)
		if recOK.Code != http.StatusOK || swapper.called != 1 {
			t.Fatalf("matching residual expected 200 and swapper=1, got %d called=%d: %s", recOK.Code, swapper.called, recOK.Body.String())
		}
	}
}

func TestWipeAuthorizationIssuancePreconditionsAndSignatureVerification(t *testing.T) {
	now := time.Date(2026, 12, 4, 0, 15, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	opPub, opPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	devPub, devPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	branch := "11111111-1111-4111-8111-111111111111"
	device := "rental-hw-c03"
	assignment := "33333333-3333-4333-8333-333333333355"
	boardAddr := "0x1111111111111111111111111111111111111111"
	origin := "https://ops.nu54.test"

	var hwUID [16]byte
	copy(hwUID[:], []byte("NU54-HW-UID-0001"))
	hwUIDHex := "0x" + hex.EncodeToString(hwUID[:])

	openOrders := &stubOpenOrders{count: 1}
	balances := &stubBalanceReader{bal: big.NewInt(500_000)}
	store := NewMemoryRentalRedeemStore(clock)
	orch := &RentalRedeemOrchestrator{
		OpenOrders:      openOrders,
		Balances:        balances,
		DeviceKeys:      func(_, _ string) ed25519.PublicKey { return devPub },
		OperatorWipeKey: opPriv,
		BoardLookup: func(_ context.Context, _, _ string, _ int64) (common.Address, error) {
			return common.HexToAddress(boardAddr), nil
		},
		Store: store,
		Now:   clock,
	}
	mux := http.NewServeMux()
	orch.Register(mux, func(*http.Request) (service.Principal, bool) {
		return service.Principal{
			Tenant:  "44444444-4444-4444-8444-444444444444",
			Subject: "55555555-5555-4555-8555-555555555555",
			Role:    "operator",
			Grants:  []service.Grant{{Domain: branch}},
		}, true
	}, origin)

	postWipeAuth := func(body RentalWipeAuthRequest) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/v2/operations/rental/"+branch+"/"+device+"/wipe-authorization", bytes.NewReader(raw))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	reqBody := RentalWipeAuthRequest{
		AssignmentID: assignment,
		Generation:   1,
		HwUIDHex:     hwUIDHex,
	}

	// 1. Open orders > 0 -> 409 OPEN_ORDERS_REMAINING.
	if rec := postWipeAuth(reqBody); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "OPEN_ORDERS_REMAINING") {
		t.Fatalf("openOrders=1 expected 409 OPEN_ORDERS_REMAINING, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Open orders == 0 but residual KRWC > 0 (and not yet settled) -> 409 RESIDUAL_BALANCE_REMAINING.
	openOrders.count = 0
	if rec := postWipeAuth(reqBody); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "RESIDUAL_BALANCE_REMAINING") {
		t.Fatalf("residual>0 expected 409 RESIDUAL_BALANCE_REMAINING, got %d: %s", rec.Code, rec.Body.String())
	}

	// 3. Residual == 0 -> 200 OK with valid Ed25519 signature over Contract C 76-byte SHA-256 digest!
	balances.bal = big.NewInt(0)
	recOK := postWipeAuth(reqBody)
	if recOK.Code != http.StatusOK {
		t.Fatalf("valid wipe-authorization expected 200, got %d: %s", recOK.Code, recOK.Body.String())
	}
	var resp RentalWipeAuthResponse
	if err := json.Unmarshal(recOK.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Status != "ok" || resp.BranchID != branch || resp.DeviceID != device ||
		resp.AssignmentID != assignment || resp.Generation != 1 || resp.HwUIDHex != hwUIDHex {
		t.Fatalf("unexpected wipe-authorization response: %+v", resp)
	}
	nonceBytes, err := parseWipeNonce(resp.WipeNonce)
	if err != nil {
		t.Fatalf("invalid issued wipeNonce: %v", err)
	}
	var nonce32 [32]byte
	copy(nonce32[:], nonceBytes)
	sigBytes, err := hex.DecodeString(strings.TrimPrefix(resp.OperatorWipeSigHex, "0x"))
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		t.Fatalf("invalid operatorWipeSigHex: len=%d err=%v", len(sigBytes), err)
	}
	expectedDigest, err := RentalWipeAuthDigest(hwUID, 1, nonce32)
	if err != nil {
		t.Fatal(err)
	}
	if !ed25519.Verify(opPub, expectedDigest[:], sigBytes) {
		t.Fatal("operatorWipeSigHex failed Ed25519 verification against Contract C SHA-256(76B) digest")
	}

	// 4. Reusing issued wipeNonce for a DIFFERENT device MUST be rejected; valid target succeeds and closes; subsequent wipe-authorization fails 409!
	attest := makeWipeAttestationV2(t, devPriv, nonceBytes, 1, 0x00, 0x01)
	rawAttest, _ := hex.DecodeString(strings.TrimPrefix(attest, "0x"))
	copy(rawAttest[4:20], hwUID[:])
	preimage, _ := ModeAttestationPreimageV2(rawAttest[:64], nonceBytes)
	copy(rawAttest[64:], ed25519.Sign(devPriv, preimage[:]))
	boundAttest := "0x" + hex.EncodeToString(rawAttest)

	if _, err := orch.Execute(context.Background(), branch, "other-device", RentalRedeemWipeRequest{
		AssignmentID:       assignment,
		Generation:         1,
		BoardAddr:          boardAddr,
		ResidualWonAmount:  "0",
		WipeNonce:          resp.WipeNonce,
		WipeAttestationHex: boundAttest,
	}); !errors.Is(err, ErrInvalidWipeAttestation) {
		t.Fatalf("cross-device reuse of issued wipeNonce expected ErrInvalidWipeAttestation, got %v", err)
	}

	saved, err := orch.Execute(context.Background(), branch, device, RentalRedeemWipeRequest{
		AssignmentID:       assignment,
		Generation:         1,
		BoardAddr:          boardAddr,
		ResidualWonAmount:  "0",
		WipeNonce:          resp.WipeNonce,
		WipeAttestationHex: boundAttest,
	})
	if err != nil || saved.State != "closed" || !saved.WipeVerified {
		t.Fatalf("Execute with issued wipeNonce failed: %+v (%v)", saved, err)
	}

	if recClosed := postWipeAuth(reqBody); recClosed.Code != http.StatusConflict || !strings.Contains(recClosed.Body.String(), "WIPE_ATTESTATION_REPLAY") {
		t.Fatalf("closed settlement wipe-authorization expected 409 WIPE_ATTESTATION_REPLAY, got %d: %s", recClosed.Code, recClosed.Body.String())
	}
}

func TestRentalRedeemBranchScopedRBAC(t *testing.T) {
	now := time.Date(2026, 12, 4, 0, 20, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	_, opPriv, _ := ed25519.GenerateKey(rand.Reader)
	devPub, _, _ := ed25519.GenerateKey(rand.Reader)

	branchA := "11111111-1111-4111-8111-111111111111"
	branchB := "22222222-2222-4222-8222-222222222222"
	origin := "https://ops.nu54.test"

	store := NewMemoryRentalRedeemStore(clock)
	_, _ = store.Upsert(context.Background(), RentalRedeemRecord{
		AssignmentID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1",
		BranchID:     branchA,
		DeviceID:     "dev-a",
		Generation:   1,
		BoardAddr:    "0x1111111111111111111111111111111111111111",
		State:        "pending_sweep",
	})
	_, _ = store.Upsert(context.Background(), RentalRedeemRecord{
		AssignmentID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1",
		BranchID:     branchB,
		DeviceID:     "dev-b",
		Generation:   1,
		BoardAddr:    "0x2222222222222222222222222222222222222222",
		State:        "pending_sweep",
	})

	orch := &RentalRedeemOrchestrator{
		OpenOrders:      &stubOpenOrders{count: 0},
		Balances:        stubBalanceReader{bal: big.NewInt(0)},
		DeviceKeys:      func(_, _ string) ed25519.PublicKey { return devPub },
		OperatorWipeKey: opPriv,
		Store:           store,
		Now:             clock,
	}

	var currentGrants []service.Grant
	mux := http.NewServeMux()
	orch.Register(mux, func(*http.Request) (service.Principal, bool) {
		return service.Principal{
			Tenant:  "44444444-4444-4444-8444-444444444444",
			Subject: "55555555-5555-4555-8555-555555555555",
			Role:    "operator",
			Grants:  currentGrants,
		}, true
	}, origin)

	// 1. Operator with zero branch grants fails closed (404) on all endpoints.
	currentGrants = nil
	for _, path := range []string{
		"/v2/operations/rental/" + branchA + "/dev-a/redeem-wipe",
		"/v2/operations/rental/redeem-wipes",
		"/v2/operations/rental/redeem-wipes?branchId=" + branchA,
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("zero-grant GET %s expected 404, got %d", path, rec.Code)
		}
	}

	// 2. Operator granted ONLY branchA can read branchA, CANNOT read branchB, and unfiltered list returns ONLY branchA!
	currentGrants = []service.Grant{{Domain: branchA}}

	recA := httptest.NewRecorder()
	mux.ServeHTTP(recA, httptest.NewRequest(http.MethodGet, "/v2/operations/rental/"+branchA+"/dev-a/redeem-wipe", nil))
	if recA.Code != http.StatusOK {
		t.Fatalf("branchA GET expected 200, got %d", recA.Code)
	}

	recB := httptest.NewRecorder()
	mux.ServeHTTP(recB, httptest.NewRequest(http.MethodGet, "/v2/operations/rental/"+branchB+"/dev-b/redeem-wipe", nil))
	if recB.Code != http.StatusNotFound {
		t.Fatalf("cross-branch GET branchB expected 404, got %d", recB.Code)
	}

	recListB := httptest.NewRecorder()
	mux.ServeHTTP(recListB, httptest.NewRequest(http.MethodGet, "/v2/operations/rental/redeem-wipes?branchId="+branchB, nil))
	if recListB.Code != http.StatusNotFound {
		t.Fatalf("cross-branch list ?branchId=branchB expected 404, got %d", recListB.Code)
	}

	recListAll := httptest.NewRecorder()
	mux.ServeHTTP(recListAll, httptest.NewRequest(http.MethodGet, "/v2/operations/rental/redeem-wipes", nil))
	if recListAll.Code != http.StatusOK {
		t.Fatalf("branchA list all expected 200, got %d", recListAll.Code)
	}
	var listed struct {
		Settlements []RentalRedeemRecord `json:"settlements"`
	}
	if err := json.Unmarshal(recListAll.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Settlements) != 1 || listed.Settlements[0].BranchID != branchA {
		t.Fatalf("expected strictly branchA records in filtered list, got %+v", listed.Settlements)
	}

	// 3. Cross-branch POST wipe-authorization to branchB MUST be rejected (404).
	waBody, _ := json.Marshal(RentalWipeAuthRequest{
		AssignmentID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1",
		Generation:   1,
		HwUIDHex:     "0x0102030405060708090a0b0c0d0e0f10",
	})
	waReq := httptest.NewRequest(http.MethodPost, "/v2/operations/rental/"+branchB+"/dev-b/wipe-authorization", bytes.NewReader(waBody))
	waReq.Header.Set("Origin", origin)
	waReq.Header.Set("Content-Type", "application/json")
	waRec := httptest.NewRecorder()
	mux.ServeHTTP(waRec, waReq)
	if waRec.Code != http.StatusNotFound {
		t.Fatalf("cross-branch POST wipe-authorization expected 404, got %d", waRec.Code)
	}
}
