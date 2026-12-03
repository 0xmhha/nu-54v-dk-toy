package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/charge"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/commerce"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/settlement"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

func writeTestFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o600)
}

func TestDevServerExposesV3RoutesEndToEnd(t *testing.T) {
	ds, err := NewDevServer(context.Background(), "http://localhost:5173")
	if err != nil {
		t.Fatal(err)
	}

	// 1. Store state + instant tax-free toggle persists across GET requests.
	toggleBody, _ := json.Marshal(map[string]any{"enabled": true, "minWon": "15000", "maxWon": "500000", "feeBps": 100})
	req := httptest.NewRequest(http.MethodPost, "/v2/operations/state/"+devBranchID+"/instant-tax-refund", bytes.NewReader(toggleBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	ds.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("instant-tax-refund POST got %d: %s", rec.Code, rec.Body.String())
	}
	getRec := httptest.NewRecorder()
	ds.Handler.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/v2/operations/state/"+devBranchID, nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("state GET got %d", getRec.Code)
	}
	var st devBranchState
	if err := json.Unmarshal(getRec.Body.Bytes(), &st); err != nil || st.InstantTaxRefund == nil || st.InstantTaxRefund.MaxWon != "500000" || st.InstantTaxRefund.FeeBps != 100 {
		t.Fatalf("state did not persist instantTaxRefund: %+v (%v)", st, err)
	}

	// 2. Exchange overview shows seeded completed swap & separated role addresses.
	ovRec := httptest.NewRecorder()
	ds.Handler.ServeHTTP(ovRec, httptest.NewRequest(http.MethodGet, "/v2/operations/exchange/overview", nil))
	if ovRec.Code != http.StatusOK {
		t.Fatalf("exchange overview got %d: %s", ovRec.Code, ovRec.Body.String())
	}
	var ov struct {
		Roles         map[string]string `json:"roles"`
		ForwardOrders []any             `json:"forwardOrders"`
	}
	if err := json.Unmarshal(ovRec.Body.Bytes(), &ov); err != nil || len(ov.ForwardOrders) < 1 ||
		ov.Roles["quoter"] == ov.Roles["witness"] || ov.Roles["quoter"] == ov.Roles["relayer"] {
		t.Fatalf("unexpected overview: %+v (%v)", ov, err)
	}

	// 3. Support escalation via HMAC works and shows up in /v2/operations/support/tickets.
	escPayload, _ := json.Marshal(commerce.EscalateSupportRequest{
		EscalationRef: "88888888-8888-4888-8888-888888888888",
		SourceProduct: "p09",
		BranchID:      devBranchID,
		SubjectAlias:  "traveler-cdp-test",
		Category:      "swap_stuck",
		Severity:      "high",
		Message:       "Reverse swap taking > 2 minutes",
	})
	ts := time.Now().Unix()
	escReq := httptest.NewRequest(http.MethodPost, "/v2/internal/support/escalate", bytes.NewReader(escPayload))
	escReq.Header.Set("X-NU54-Timestamp", strconv.FormatInt(ts, 10))
	escReq.Header.Set("X-NU54-Signature", commerce.SignSupportRequest(ds.SupportSecret, ts, escPayload))
	escRec := httptest.NewRecorder()
	ds.Handler.ServeHTTP(escRec, escReq)
	if escRec.Code != http.StatusCreated {
		t.Fatalf("support escalate got %d: %s", escRec.Code, escRec.Body.String())
	}

	listRec := httptest.NewRecorder()
	ds.Handler.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/v2/operations/support/tickets", nil))
	var listed struct {
		Tickets []commerce.SupportTicket `json:"tickets"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil || len(listed.Tickets) != 2 {
		t.Fatalf("expected 2 support tickets (1 seeded + 1 escalated), got %+v (%v)", listed, err)
	}
}

func TestProductionMuxRouteCoexistence(t *testing.T) {
	dir := t.TempDir()
	writeKey := func(name string) string {
		path := dir + "/" + name
		k := devDeterministicKey("mux-" + name)
		b := k.D.Bytes()
		padded := make([]byte, 32)
		copy(padded[32-len(b):], b)
		var hexBuf [64]byte
		const digits = "0123456789abcdef"
		for i, v := range padded {
			hexBuf[i*2] = digits[v>>4]
			hexBuf[i*2+1] = digits[v&0x0f]
		}
		if err := writeTestFile(path, string(hexBuf[:])); err != nil {
			t.Fatal(err)
		}
		return path
	}
	t.Setenv("P05_EXCHANGE_ENABLED", "1")
	t.Setenv("P05_EXCHANGE_QUOTER_KEY_FILE", writeKey("quoter"))
	t.Setenv("P05_EXCHANGE_WITNESS_KEY_FILE", writeKey("witness"))
	t.Setenv("P05_EXCHANGE_RELAYER_KEY_FILE", writeKey("relayer"))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mux := http.NewServeMux()
	entrance := http.NewServeMux()
	handlers := commerce.HTTP{
		Support: &commerce.SupportOps{
			Store:      commerce.NewMemorySupportStore(nil),
			HMACSecret: []byte("test-secret"),
		},
	}
	handlers.Register(mux)
	closeEx, err := installExchangeAndRentalRedeem(ctx, ctx, "", nil, "https://ops.nu54.test", mux, entrance)
	if err != nil {
		t.Fatalf("installExchangeAndRentalRedeem failed: %v", err)
	}
	defer closeEx()

	// Unauthenticated request to operator exchange overview must not panic and must reject (404).
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v2/operations/exchange/overview", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 without mTLS cert, got %d", rec.Code)
	}
}

func TestDevModeStartupGuardFailsClosedOnNonLoopbackAndProdDSNs(t *testing.T) {
	// Ensure clean env for all forbidden vars.
	for _, envVar := range devForbiddenProdEnvVars {
		t.Setenv(envVar, "")
	}

	// 1. Disabled without P05_DEV_MODE=1.
	t.Setenv("P05_DEV_MODE", "")
	if err := validateDevModeStartup("127.0.0.1:8090"); !errors.Is(err, errDevModeDisabled) {
		t.Fatalf("expected errDevModeDisabled, got %v", err)
	}

	// 2. Non-loopback addresses MUST fail closed.
	t.Setenv("P05_DEV_MODE", "1")
	for _, badAddr := range []string{":8090", "0.0.0.0:8090", "[::]:8090", "192.168.1.10:8090", "ops.nu54.prod:8090", "invalid-no-port"} {
		if err := validateDevModeStartup(badAddr); !errors.Is(err, errDevModeUnsafeHost) {
			t.Fatalf("addr %q: expected errDevModeUnsafeHost, got %v", badAddr, err)
		}
	}

	// 3. Loopback addresses pass when no prod DSN env vars are set.
	for _, goodAddr := range []string{"127.0.0.1:8090", "localhost:8090", "[::1]:8090"} {
		if err := validateDevModeStartup(goodAddr); err != nil {
			t.Fatalf("loopback addr %q failed unexpectedly: %v", goodAddr, err)
		}
	}

	// 4. ANY production DSN env var MUST fail closed.
	for _, envVar := range devForbiddenProdEnvVars {
		t.Run("prod-env-"+envVar, func(t *testing.T) {
			t.Setenv("P05_DEV_MODE", "1")
			t.Setenv(envVar, "postgres://prod:secret@db.internal:5432/nu54")
			if err := validateDevModeStartup("127.0.0.1:8090"); !errors.Is(err, errDevModeProdEnvActive) {
				t.Fatalf("env %s: expected errDevModeProdEnvActive, got %v", envVar, err)
			}
		})
	}
}

func TestDevServerParityRoutesZero404sAndStateMutations(t *testing.T) {
	ds, err := NewDevServer(context.Background(), "http://localhost:5173")
	if err != nil {
		t.Fatal(err)
	}

	// Verify RentalRedeemOrchestrator has zero nil collaborators and deterministic Ed25519 key.
	if ds.RentalRedeem == nil || ds.RentalRedeem.Store == nil || ds.RentalRedeem.OpenOrders == nil ||
		ds.RentalRedeem.Balances == nil || ds.RentalRedeem.Swapper == nil || ds.RentalRedeem.DeviceKeys == nil || ds.RentalRedeem.Now == nil {
		t.Fatalf("dev RentalRedeemOrchestrator has nil fields: %+v", ds.RentalRedeem)
	}
	pub := ds.RentalRedeem.DeviceKeys(devBranchID, devDeviceID)
	if len(pub) != ed25519.PublicKeySize || !bytes.Equal(pub, ds.DevDevicePubKey) {
		t.Fatalf("unexpected dev Ed25519 DeviceKeys lookup: len=%d", len(pub))
	}

	reqJSON := func(method, path string, body any, want int) []byte {
		t.Helper()
		var rdr *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, rdr)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		ds.Handler.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, rec.Code, want, rec.Body.String())
		}
		return rec.Body.Bytes()
	}

	// 1. Mode persistence: busyMinutes and resumeAt survive GET /v2/operations/state/{branch}.
	reqJSON(http.MethodPost, "/v2/operations/state/"+devBranchID+"/mode", map[string]any{"mode": "busy", "busyMinutes": 25}, http.StatusOK)
	var st devBranchState
	_ = json.Unmarshal(reqJSON(http.MethodGet, "/v2/operations/state/"+devBranchID, nil, http.StatusOK), &st)
	if st.Mode != "busy" || st.BusyMinutes == nil || *st.BusyMinutes != 25 || st.ResumeAt != nil {
		t.Fatalf("busyMinutes did not persist: %+v", st)
	}
	reqJSON(http.MethodPost, "/v2/operations/state/"+devBranchID+"/mode", map[string]any{"mode": "paused", "resumeAt": "14:30"}, http.StatusOK)
	_ = json.Unmarshal(reqJSON(http.MethodGet, "/v2/operations/state/"+devBranchID, nil, http.StatusOK), &st)
	if st.Mode != "paused" || st.ResumeAt == nil || *st.ResumeAt != "14:30" || st.BusyMinutes != nil {
		t.Fatalf("resumeAt did not persist: %+v", st)
	}

	// 2. Closed-day and sold-out persistence.
	reqJSON(http.MethodPost, "/v2/operations/state/"+devBranchID+"/closed-day", map[string]any{"day": "2026-12-25", "closed": true}, http.StatusOK)
	reqJSON(http.MethodPost, "/v2/operations/state/"+devBranchID+"/sold-out", map[string]any{"products": []string{"americano"}, "soldOut": true}, http.StatusOK)
	_ = json.Unmarshal(reqJSON(http.MethodGet, "/v2/operations/state/"+devBranchID, nil, http.StatusOK), &st)
	if len(st.ClosedDays) != 1 || st.ClosedDays[0].Day != "2026-12-25" || len(st.SoldOut) != 1 || st.SoldOut[0].SKU != "americano" {
		t.Fatalf("closed-day/sold-out did not persist: %+v", st)
	}

	// 3. Order lookup, pickup-scan, and cancel.
	reqJSON(http.MethodGet, "/v2/operations/state/"+devBranchID+"/order?number=101", nil, http.StatusOK)
	scanBody := reqJSON(http.MethodPost, "/v2/operations/pickup-scan/"+devBranchID+"/"+devOrderReadyID, map[string]any{"token": "dev-qr-token-101"}, http.StatusOK)
	if !strings.Contains(string(scanBody), devOrderReadyID) {
		t.Fatalf("unexpected pickup-scan reply: %s", string(scanBody))
	}
	reqJSON(http.MethodPost, "/v2/operations/state/"+devBranchID+"/cancel", map[string]any{
		"sale": devOrderMakingID, "revision": 1, "key": "11111111-1111-4111-8111-111111111111",
	}, http.StatusOK)
	var cancelled devOrder
	_ = json.Unmarshal(reqJSON(http.MethodGet, "/v2/operations/state/"+devBranchID+"/order?number=102", nil, http.StatusOK), &cancelled)
	if cancelled.Stage != "unfulfillable" || cancelled.Refund != "final" {
		t.Fatalf("order cancel did not transition stage: %+v", cancelled)
	}

	// 4. Every P05 Web tab GET route returns 200 OK (ZERO 404s!).
	getRoutes := []string{
		"/healthz",
		"/v2/operations/scopes",
		"/v2/finance/scopes",
		"/v2/operations/dev/info",
		"/v2/operations/catalog/" + devBranchID,
		"/v2/operations/access/" + devBranchID,
		"/v2/operations/access/" + devBranchID + "/handoffs",
		"/v2/operations/audit/" + devBranchID,
		"/v2/operations/store-page/" + devBranchID,
		"/v2/operations/payout/" + devBranchID,
		"/v2/operations/experience/" + devBranchID,
		"/v2/operations/legacy/" + devBranchID,
		"/v2/operations/rental/" + devBranchID + "/" + devDeviceID,
		"/v2/operations/rental/redeem-wipes",
		"/v2/operations/fota/" + devBranchID + "/" + devDeviceID,
		"/v2/operations/escrow/" + devBranchID,
		"/v2/operations/claims/" + devBranchID,
		"/v2/operations/disputes/" + devBranchID,
		"/v2/finance/overview",
		"/v2/operations/exchange/overview",
		"/v2/operations/support/tickets",
		"/v2/customer/stores",
		"/v2/customer/stores/" + devBranchID,
		"/v2/customer/stores/" + devBranchID + "/menu/0",
	}
	for _, route := range getRoutes {
		reqJSON(http.MethodGet, route, nil, http.StatusOK)
	}

	// 5. POST /v2/operations/access/{branch}/name, POST store-page, POST /v2/finance/*.
	reqJSON(http.MethodPost, "/v2/operations/access/"+devBranchID+"/name", map[string]any{"name": "NU54 Myeongdong Cafe"}, http.StatusOK)
	reqJSON(http.MethodPost, "/v2/operations/store-page/"+devBranchID, map[string]any{
		"published": true, "listed": true, "kind": "카페", "intro": "즉시 면세 카페",
	}, http.StatusOK)
	for _, finOp := range []string{"escrow-orders", "escrow-batches", "report", "reconciliation", "refund-queue", "deployment-profile", "payment-evidence"} {
		reqJSON(http.MethodPost, "/v2/finance/"+finOp, map[string]any{"branchId": devBranchID}, http.StatusOK)
	}

	// 6. POST /v2/customer/commerce reserve with touristTaxRefund returns exact taxBreakdown.
	reserveRaw := reqJSON(http.MethodPost, "/v2/customer/commerce", map[string]any{
		"operation": "reserve",
		"branch":    devBranchID,
		"cart": map[string]any{
			"origin":      "menu",
			"originRef":   "22222222-2222-4222-8222-222222222222",
			"menuVersion": 1,
			"items":       []map[string]any{{"sku": "beans", "option_key": "standard", "quantity": 1}},
		},
		"touristTaxRefund": map[string]any{
			"eligible":       true,
			"countryCode":    "JP",
			"passportDigest": "0x" + strings.Repeat("d", 64),
		},
	}, http.StatusOK)
	var reserveResp struct {
		ResultRef    string                     `json:"resultRef"`
		TaxBreakdown *commerce.TaxBreakdownJSON `json:"taxBreakdown"`
	}
	if err := json.Unmarshal(reserveRaw, &reserveResp); err != nil || reserveResp.ResultRef == "" || reserveResp.TaxBreakdown == nil ||
		!reserveResp.TaxBreakdown.InstantRefundApplied || reserveResp.TaxBreakdown.NetPayable != "2000000" || reserveResp.TaxBreakdown.TaxRefundDeduction != "200000" {
		t.Fatalf("unexpected customer commerce reserve response: %s (%v)", string(reserveRaw), err)
	}

	// 7. GET /v2/internal/support/tickets/{id}/messages enforces HMAC even in dev mode and returns operator replies!
	var listResp struct {
		Tickets []commerce.SupportTicket `json:"tickets"`
	}
	_ = json.Unmarshal(reqJSON(http.MethodGet, "/v2/operations/support/tickets", nil, http.StatusOK), &listResp)
	ticketID := listResp.Tickets[0].ID
	reqJSON(http.MethodPost, "/v2/operations/support/tickets/"+ticketID+"/action", map[string]any{
		"action": "reply", "body": "Instant tax-free discount confirmed on your receipt!",
	}, http.StatusOK)

	// Without HMAC -> 401.
	noSigRec := httptest.NewRecorder()
	ds.Handler.ServeHTTP(noSigRec, httptest.NewRequest(http.MethodGet, "/v2/internal/support/tickets/"+ticketID+"/messages", nil))
	if noSigRec.Code != http.StatusUnauthorized {
		t.Fatalf("internal messages without HMAC expected 401, got %d", noSigRec.Code)
	}

	// With valid "<ts>." HMAC -> 200 with operator reply.
	ts := time.Now().Unix()
	msgReq := httptest.NewRequest(http.MethodGet, "/v2/internal/support/tickets/"+ticketID+"/messages", nil)
	msgReq.Header.Set("X-NU54-Timestamp", strconv.FormatInt(ts, 10))
	msgReq.Header.Set("X-NU54-Signature", "sha256="+commerce.SignSupportRequest(ds.SupportSecret, ts, nil))
	msgRec := httptest.NewRecorder()
	ds.Handler.ServeHTTP(msgRec, msgReq)
	if msgRec.Code != http.StatusOK {
		t.Fatalf("internal messages expected 200, got %d: %s", msgRec.Code, msgRec.Body.String())
	}
	var pulled struct {
		TicketID string                    `json:"ticketId"`
		Status   string                    `json:"status"`
		Messages []commerce.SupportMessage `json:"messages"`
	}
	if err := json.Unmarshal(msgRec.Body.Bytes(), &pulled); err != nil || pulled.TicketID != ticketID || len(pulled.Messages) != 2 || pulled.Messages[1].SenderRole != "operator" {
		t.Fatalf("unexpected pulled internal messages: %+v (%v)", pulled, err)
	}
}

func TestProductionSupportOpsAndOrchestratorWiring(t *testing.T) {
	// 1. P05_INTERNAL_HMAC_KEY alias with base64: prefix is loaded cleanly.
	rawSecret := []byte("0123456789abcdef0123456789abcdef")
	t.Setenv("P05_SUPPORT_HMAC_SECRET", "")
	t.Setenv("P05_SUPPORT_HMAC_SECRET_FILE", "")
	t.Setenv("P05_INTERNAL_HMAC_KEY", "base64:"+base64.StdEncoding.EncodeToString(rawSecret))
	t.Setenv("P05_SUPPORT_DATABASE_URL", "")

	sup, closeSup, err := loadSupportOps(context.Background(), "")
	if err != nil {
		t.Fatalf("loadSupportOps with P05_INTERNAL_HMAC_KEY failed: %v", err)
	}
	defer closeSup()
	if sup == nil || !bytes.Equal(sup.HMACSecret, rawSecret) {
		t.Fatalf("expected decoded base64 secret, got %+v", sup)
	}

	// 2. DeviceKeys, OpenOrders, Balances, Store, Now are never nil in buildRentalRedeemOrchestrator.
	pub, _ := devDeterministicEd25519("prod-device-01")
	keysJSON, _ := json.Marshal(map[string]string{
		devBranchID + "/dev-01": "0x" + hex.EncodeToString(pub),
	})
	t.Setenv("P05_RENTAL_DEVICE_KEYS_JSON", string(keysJSON))
	t.Setenv("P05_RENTAL_REDEEM_DATABASE_URL", "")

	orch, closeOrch, err := buildRentalRedeemOrchestrator(context.Background(), "", nil, nil)
	if err != nil {
		t.Fatalf("buildRentalRedeemOrchestrator failed: %v", err)
	}
	defer closeOrch()
	if orch.Store == nil || orch.OpenOrders == nil || orch.Balances == nil || orch.DeviceKeys == nil || orch.Now == nil {
		t.Fatalf("orchestrator had nil field(s): %+v", orch)
	}
	gotPub := orch.DeviceKeys(devBranchID, "dev-01")
	if !bytes.Equal(gotPub, pub) {
		t.Fatalf("DeviceKeys lookup mismatch: got %x want %x", gotPub, pub)
	}
	if unknown := orch.DeviceKeys(devBranchID, "unknown-dev"); unknown != nil {
		t.Fatalf("expected nil key for unprovisioned device, got %x", unknown)
	}
}

func makeDevWipeAttestation(t *testing.T, priv ed25519.PrivateKey, wipeNonce []byte, gen uint64) string {
	t.Helper()
	body := make([]byte, 64)
	body[0] = 0x8d
	body[1] = 0x04
	body[2] = 0x00
	body[3] = 0x01
	copy(body[4:20], []byte("NU54-DEV-UID-001"))
	seedDigest := sha256.Sum256([]byte("dev-prev-seed"))
	copy(body[20:52], seedDigest[:])
	binary.BigEndian.PutUint64(body[52:60], gen)
	binary.BigEndian.PutUint32(body[60:64], 0x00020100)
	preimage, err := settlement.ModeAttestationPreimageV2(body, wipeNonce)
	if err != nil {
		t.Fatalf("ModeAttestationPreimageV2: %v", err)
	}
	sig := ed25519.Sign(priv, preimage[:])
	out := make([]byte, 128)
	copy(out[:64], body)
	copy(out[64:], sig)
	return "0x" + hex.EncodeToString(out)
}

func TestDevServerRedeemWipeAntiReplay(t *testing.T) {
	ds, err := NewDevServer(context.Background(), "http://localhost:5173")
	if err != nil {
		t.Fatal(err)
	}

	assignmentA := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1"
	assignmentB := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2"
	nonceA := sha256.Sum256([]byte("dev-wipe-nonce-A"))
	nonceB := sha256.Sum256([]byte("dev-wipe-nonce-B"))
	attestA := makeDevWipeAttestation(t, ds.DevDevicePrivKey, nonceA[:], 1)

	postWipe := func(payload settlement.RentalRedeemWipeRequest) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/v2/operations/rental/"+devBranchID+"/"+devDeviceID+"/redeem-wipe", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		ds.Handler.ServeHTTP(rec, req)
		return rec
	}

	zeroBalBoard := common.HexToAddress("0x000000000000000000000000000000000000beef").Hex()
	baseReq := settlement.RentalRedeemWipeRequest{
		AssignmentID:       assignmentA,
		Generation:         1,
		BoardAddr:          zeroBalBoard,
		ReturnEvmAddr:      "0x1234567890abcdef1234567890abcdef12345678",
		ResidualWonAmount:  "0",
		WipeNonce:          "0x" + hex.EncodeToString(nonceA[:]),
		WipeAttestationHex: attestA,
	}

	// 1. First valid 128B 0x8d attestation -> 200 OK, wipeVerified=true.
	rec1 := postWipe(baseReq)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first valid redeem-wipe expected 200, got %d: %s", rec1.Code, rec1.Body.String())
	}
	var firstReply struct {
		Status     string                        `json:"status"`
		Settlement settlement.RentalRedeemRecord `json:"settlement"`
	}
	if err := json.Unmarshal(rec1.Body.Bytes(), &firstReply); err != nil {
		t.Fatal(err)
	}
	if !firstReply.Settlement.WipeVerified || firstReply.Settlement.State != "closed" {
		t.Fatalf("expected closed & wipeVerified, got %+v", firstReply.Settlement)
	}
	firstUpdatedAt := firstReply.Settlement.UpdatedAt

	// Ensure measurable wall-clock separation if updatedAt were erroneously bumped.
	time.Sleep(5 * time.Millisecond)

	// 2. Replay #1: Same 128B attestation + same assignmentId + same wipeNonce -> 409 Conflict.
	recReplay1 := postWipe(baseReq)
	if recReplay1.Code != http.StatusConflict {
		t.Fatalf("replay #1 (same assignmentId) expected 409, got %d: %s", recReplay1.Code, recReplay1.Body.String())
	}
	if !strings.Contains(recReplay1.Body.String(), "WIPE_ATTESTATION_REPLAY") {
		t.Fatalf("replay #1 expected WIPE_ATTESTATION_REPLAY, got: %s", recReplay1.Body.String())
	}

	// 3. Replay #2: Same 128B attestation + different assignmentId + same wipeNonce -> 409 Conflict.
	replay2 := baseReq
	replay2.AssignmentID = assignmentB
	recReplay2 := postWipe(replay2)
	if recReplay2.Code != http.StatusConflict {
		t.Fatalf("replay #2 (different assignmentId) expected 409, got %d: %s", recReplay2.Code, recReplay2.Body.String())
	}
	if !strings.Contains(recReplay2.Body.String(), "WIPE_ATTESTATION_REPLAY") {
		t.Fatalf("replay #2 expected WIPE_ATTESTATION_REPLAY, got: %s", recReplay2.Body.String())
	}

	// Verify persisted record was NOT mutated and updatedAt was NOT bumped.
	getRec := httptest.NewRecorder()
	ds.Handler.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/v2/operations/rental/"+devBranchID+"/"+devDeviceID+"/redeem-wipe", nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET redeem-wipe failed: %d %s", getRec.Code, getRec.Body.String())
	}
	var fetched struct {
		Settlement settlement.RentalRedeemRecord `json:"settlement"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &fetched); err != nil {
		t.Fatal(err)
	}
	if fetched.Settlement.AssignmentID != assignmentA || !fetched.Settlement.UpdatedAt.Equal(firstUpdatedAt) {
		t.Fatalf("closed settlement mutated on replay: got assignment=%s updatedAt=%v, want assignment=%s updatedAt=%v",
			fetched.Settlement.AssignmentID, fetched.Settlement.UpdatedAt, assignmentA, firstUpdatedAt)
	}

	// 4. Replay #3: Same 128B attestation + new wipeNonce -> 400 INVALID_WIPE_ATTESTATION.
	replay3 := baseReq
	replay3.WipeNonce = "0x" + hex.EncodeToString(nonceB[:])
	recReplay3 := postWipe(replay3)
	if recReplay3.Code != http.StatusBadRequest || !strings.Contains(recReplay3.Body.String(), "INVALID_WIPE_ATTESTATION") {
		t.Fatalf("replay #3 (new wipeNonce) expected 400 INVALID_WIPE_ATTESTATION, got %d: %s", recReplay3.Code, recReplay3.Body.String())
	}

	// 5. Zero wipeNonce & tampered 1-byte signature -> 400 INVALID_WIPE_ATTESTATION.
	zeroReq := baseReq
	zeroReq.WipeNonce = "0x" + strings.Repeat("00", 32)
	if rec := postWipe(zeroReq); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "INVALID_WIPE_ATTESTATION") {
		t.Fatalf("zero wipeNonce expected 400 INVALID_WIPE_ATTESTATION, got %d: %s", rec.Code, rec.Body.String())
	}

	rawAttest, err := hex.DecodeString(strings.TrimPrefix(attestA, "0x"))
	if err != nil {
		t.Fatal(err)
	}
	rawAttest[127] ^= 0x01 // tamper 1 bit in Ed25519 signature
	tamperedReq := baseReq
	tamperedReq.WipeAttestationHex = "0x" + hex.EncodeToString(rawAttest)
	if rec := postWipe(tamperedReq); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "INVALID_WIPE_ATTESTATION") {
		t.Fatalf("tampered 1-byte sig expected 400 INVALID_WIPE_ATTESTATION, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDevServerRedeemWipeAuthoritativeResidualEnforcement(t *testing.T) {
	ds, err := NewDevServer(context.Background(), "http://localhost:5173")
	if err != nil {
		t.Fatal(err)
	}

	postWipe := func(payload settlement.RentalRedeemWipeRequest) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/v2/operations/rental/"+devBranchID+"/"+devDeviceID+"/redeem-wipe", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		ds.Handler.ServeHTTP(rec, req)
		return rec
	}

	nonce1 := sha256.Sum256([]byte("dev-authoritative-nonce-1"))
	attest1 := makeDevWipeAttestation(t, ds.DevDevicePrivKey, nonce1[:], 1)

	// a. Client sending ResidualWonAmount: "0" against ds.DevBoardAddr (seeded 1,400,000 KRWC) -> 409 RESIDUAL_BALANCE_MISMATCH.
	mismatchReq := settlement.RentalRedeemWipeRequest{
		AssignmentID:       "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1",
		Generation:         1,
		BoardAddr:          ds.DevBoardAddr.Hex(),
		ReturnEvmAddr:      "0x1234567890abcdef1234567890abcdef12345678",
		ResidualWonAmount:  "0",
		WipeNonce:          "0x" + hex.EncodeToString(nonce1[:]),
		WipeAttestationHex: attest1,
	}
	recMismatch := postWipe(mismatchReq)
	if recMismatch.Code != http.StatusConflict {
		t.Fatalf("client '0' against seeded DevBoardAddr expected 409, got %d: %s", recMismatch.Code, recMismatch.Body.String())
	}
	var mismatchBody struct {
		Error      string                        `json:"error"`
		Settlement settlement.RentalRedeemRecord `json:"settlement"`
	}
	if err := json.Unmarshal(recMismatch.Body.Bytes(), &mismatchBody); err != nil {
		t.Fatal(err)
	}
	if mismatchBody.Error != "RESIDUAL_BALANCE_MISMATCH" || mismatchBody.Settlement.RemainingKRWC != "1400000" {
		t.Fatalf("unexpected mismatch body: %+v", mismatchBody)
	}

	// b1. Client omitting ResidualWonAmount ("") against ds.DevBoardAddr without 0x87 auth -> 400.
	omittedNoAuth := mismatchReq
	omittedNoAuth.AssignmentID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb2"
	omittedNoAuth.ResidualWonAmount = ""
	recNoAuth := postWipe(omittedNoAuth)
	if recNoAuth.Code != http.StatusBadRequest {
		t.Fatalf("omitted residual without 0x87 auth expected 400, got %d: %s", recNoAuth.Code, recNoAuth.Body.String())
	}

	// b2. Client omitting ResidualWonAmount ("") against ds.DevBoardAddr WITH valid 0x87 EIP-3009 sig -> sweeps 1,400,000 and closes.
	boardKey := devDeterministicKey("demo-board")
	deploy := ds.Exchange.Deployment
	authNonce := crypto.Keccak256Hash([]byte("dev-authoritative-0x87-nonce"))
	validBefore := uint64(time.Now().Add(15 * time.Minute).Unix())
	authDigest, err := charge.TransferWithAuthorizationDigest(
		"NU54 Test KRW", "1",
		big.NewInt(int64(deploy.WonChainID)),
		deploy.WonAssetAddr,
		ds.DevBoardAddr,
		deploy.ReturnVaultAddr,
		big.NewInt(1_400_000),
		big.NewInt(0),
		new(big.Int).SetUint64(validBefore),
		authNonce,
	)
	if err != nil {
		t.Fatal(err)
	}
	authSig, err := charge.SignDigest(boardKey, authDigest)
	if err != nil {
		t.Fatal(err)
	}
	omittedWithAuth := omittedNoAuth
	omittedWithAuth.ValidAfter = 0
	omittedWithAuth.ValidBefore = validBefore
	omittedWithAuth.AuthNonce = authNonce.Hex()
	omittedWithAuth.EIP3009AuthSig = "0x" + hex.EncodeToString(authSig)
	recSweepOK := postWipe(omittedWithAuth)
	if recSweepOK.Code != http.StatusOK {
		t.Fatalf("omitted residual with valid 0x87 auth expected 200, got %d: %s", recSweepOK.Code, recSweepOK.Body.String())
	}
	var sweepReply struct {
		Settlement settlement.RentalRedeemRecord `json:"settlement"`
	}
	if err := json.Unmarshal(recSweepOK.Body.Bytes(), &sweepReply); err != nil {
		t.Fatal(err)
	}
	if sweepReply.Settlement.RemainingKRWC != "1400000" || sweepReply.Settlement.State != "closed" ||
		!sweepReply.Settlement.WipeVerified || sweepReply.Settlement.TxHash8283 == "" || sweepReply.Settlement.TxHash11155111 == "" {
		t.Fatalf("unexpected sweep+wipe settlement: %+v", sweepReply.Settlement)
	}

	// c. Client omitting ResidualWonAmount ("") against a zero-balance board completes clean wipe (200 OK).
	nonce2 := sha256.Sum256([]byte("dev-authoritative-nonce-2"))
	attest2 := makeDevWipeAttestation(t, ds.DevDevicePrivKey, nonce2[:], 2)
	zeroBoardReq := settlement.RentalRedeemWipeRequest{
		AssignmentID:       "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb3",
		Generation:         2,
		BoardAddr:          common.HexToAddress("0x000000000000000000000000000000000000beef").Hex(),
		ReturnEvmAddr:      "0x1234567890abcdef1234567890abcdef12345678",
		ResidualWonAmount:  "",
		WipeNonce:          "0x" + hex.EncodeToString(nonce2[:]),
		WipeAttestationHex: attest2,
	}
	recZeroOK := postWipe(zeroBoardReq)
	if recZeroOK.Code != http.StatusOK {
		t.Fatalf("omitted residual on zero-balance board expected 200, got %d: %s", recZeroOK.Code, recZeroOK.Body.String())
	}
	var zeroReply struct {
		Settlement settlement.RentalRedeemRecord `json:"settlement"`
	}
	if err := json.Unmarshal(recZeroOK.Body.Bytes(), &zeroReply); err != nil {
		t.Fatal(err)
	}
	if zeroReply.Settlement.RemainingKRWC != "0" || zeroReply.Settlement.State != "closed" || !zeroReply.Settlement.WipeVerified {
		t.Fatalf("unexpected zero-balance clean wipe settlement: %+v", zeroReply.Settlement)
	}
}
