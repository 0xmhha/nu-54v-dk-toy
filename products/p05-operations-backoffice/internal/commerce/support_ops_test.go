package commerce

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
)

func TestSupportEscalationHMACAndOperatorWorkflow(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	store := NewMemorySupportStore(func() time.Time { return now })
	secret := []byte("super-secret-p09-p05-hmac-key-v3")
	ops := &SupportOps{
		Store:      store,
		HMACSecret: secret,
		Now:        func() time.Time { return now },
	}
	origin := "https://ops.nu54.test"
	operatorID := "22222222-2222-4222-8222-222222222222"
	auth := func(*http.Request) (service.Principal, bool) {
		return service.Principal{Tenant: "11111111-1111-4111-8111-111111111111", Subject: operatorID, Role: "operator"}, true
	}

	mux := http.NewServeMux()
	ops.RegisterInternal(mux)
	ops.RegisterOperator(mux, auth, origin)

	escRef := "33333333-3333-4333-8333-333333333333"
	branchID := "44444444-4444-4444-8444-444444444444"
	saleID := "55555555-5555-4555-8555-555555555555"
	payload, _ := json.Marshal(EscalateSupportRequest{
		EscalationRef: escRef,
		SourceProduct: "p09",
		BranchID:      branchID,
		SaleID:        saleID,
		BoardAddr:     "0x1111111111111111111111111111111111111111",
		SubjectAlias:  "traveler-jp-01",
		Category:      "escrow_dispute",
		Severity:      "high",
		Message:       "Order not received after pickup window",
	})

	// 1. Missing or invalid HMAC is rejected (401).
	reqNoSig := httptest.NewRequest(http.MethodPost, "/v2/internal/support/escalate", bytes.NewReader(payload))
	recNoSig := httptest.NewRecorder()
	mux.ServeHTTP(recNoSig, reqNoSig)
	if recNoSig.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without HMAC, got %d", recNoSig.Code)
	}

	// 2. Stale timestamp (> 300s) is rejected (401).
	staleTS := now.Add(-10 * time.Minute).Unix()
	reqStale := httptest.NewRequest(http.MethodPost, "/v2/internal/support/escalate", bytes.NewReader(payload))
	reqStale.Header.Set("X-NU54-Timestamp", strconv.FormatInt(staleTS, 10))
	reqStale.Header.Set("X-NU54-Signature", SignSupportRequest(secret, staleTS, payload))
	recStale := httptest.NewRecorder()
	mux.ServeHTTP(recStale, reqStale)
	if recStale.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on stale timestamp, got %d", recStale.Code)
	}

	// 3. Valid HMAC creates ticket (201), and replaying the same escalationRef is idempotent (200).
	ts := now.Unix()
	sig := SignSupportRequest(secret, ts, payload)
	reqOK := httptest.NewRequest(http.MethodPost, "/v2/internal/support/escalate", bytes.NewReader(payload))
	reqOK.Header.Set("X-NU54-Timestamp", strconv.FormatInt(ts, 10))
	reqOK.Header.Set("X-NU54-Signature", "sha256="+sig)
	recOK := httptest.NewRecorder()
	mux.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", recOK.Code, recOK.Body.String())
	}
	var created struct {
		TicketID string        `json:"ticketId"`
		Ticket   SupportTicket `json:"ticket"`
	}
	if err := json.Unmarshal(recOK.Body.Bytes(), &created); err != nil || created.TicketID == "" {
		t.Fatalf("bad escalate reply: %v %s", err, recOK.Body.String())
	}

	reqReplay := httptest.NewRequest(http.MethodPost, "/v2/internal/support/escalate", bytes.NewReader(payload))
	reqReplay.Header.Set("X-NU54-Timestamp", strconv.FormatInt(ts, 10))
	reqReplay.Header.Set("X-NU54-Signature", sig)
	recReplay := httptest.NewRecorder()
	mux.ServeHTTP(recReplay, reqReplay)
	if recReplay.Code != http.StatusOK {
		t.Fatalf("expected 200 on idempotent replay, got %d", recReplay.Code)
	}
	var replayed struct {
		TicketID string `json:"ticketId"`
	}
	_ = json.Unmarshal(recReplay.Body.Bytes(), &replayed)
	if replayed.TicketID != created.TicketID {
		t.Fatalf("idempotent replay minted new ticket: %s vs %s", replayed.TicketID, created.TicketID)
	}

	// 4. Operator lists tickets.
	reqList := httptest.NewRequest(http.MethodGet, "/v2/operations/support/tickets?status=open&branchId="+branchID, nil)
	recList := httptest.NewRecorder()
	mux.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("list failed: %d", recList.Code)
	}
	var listed struct {
		Tickets []SupportTicket `json:"tickets"`
	}
	if err := json.Unmarshal(recList.Body.Bytes(), &listed); err != nil || len(listed.Tickets) != 1 {
		t.Fatalf("expected 1 open ticket, got %+v (%v)", listed, err)
	}

	// 5. Operator replies and resolves.
	act := func(body map[string]any, want int) SupportTicket {
		t.Helper()
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/v2/operations/support/tickets/"+created.TicketID+"/action", bytes.NewReader(b))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("action %v got %d, want %d: %s", body, rec.Code, want, rec.Body.String())
		}
		var resp struct {
			Ticket SupportTicket `json:"ticket"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		return resp.Ticket
	}
	replied := act(map[string]any{"action": "reply", "body": "Checking escrow delivery log now"}, http.StatusOK)
	if replied.Status != "in_progress" || replied.AssignedOperator != operatorID || len(replied.Messages) != 2 {
		t.Fatalf("unexpected reply state: %+v", replied)
	}
	resolved := act(map[string]any{"action": "resolve", "playbook": "escrow_refund_issued", "body": "Refund confirmed"}, http.StatusOK)
	if resolved.Status != "resolved" || resolved.ResolutionPlaybook != "escrow_refund_issued" || len(resolved.Messages) != 3 {
		t.Fatalf("unexpected resolved state: %+v", resolved)
	}
}
