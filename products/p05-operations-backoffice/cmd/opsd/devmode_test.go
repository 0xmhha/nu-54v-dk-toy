package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/commerce"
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
