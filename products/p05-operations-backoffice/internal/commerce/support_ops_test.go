package commerce

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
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
	branchID := "44444444-4444-4444-8444-444444444444"
	auth := func(*http.Request) (service.Principal, bool) {
		return service.Principal{
			Tenant:  "11111111-1111-4111-8111-111111111111",
			Subject: operatorID,
			Role:    "operator",
			Grants:  []service.Grant{{Domain: branchID}},
		}, true
	}

	mux := http.NewServeMux()
	ops.RegisterInternal(mux)
	ops.RegisterOperator(mux, auth, origin)

	escRef := "33333333-3333-4333-8333-333333333333"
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

func TestSupportHMACRejectsMissingEmptyZeroNonNumericFutureAndExpiredTimestamp(t *testing.T) {
	now := time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC)
	secret := []byte("0123456789abcdef0123456789abcdef")
	ops := &SupportOps{
		Store:      NewMemorySupportStore(func() time.Time { return now }),
		HMACSecret: secret,
		Now:        func() time.Time { return now },
	}
	mux := http.NewServeMux()
	ops.RegisterInternal(mux)

	payload, _ := json.Marshal(EscalateSupportRequest{
		EscalationRef: "66666666-6666-4666-8666-666666666661",
		SourceProduct: "p09",
		SubjectAlias:  "trv_deadbeef01020304",
		Category:      "general",
		Severity:      "low",
		Message:       "Need help finding pickup counter",
	})

	// Compute legacy body-only MAC to prove missing timestamp CANNOT bypass replay protection.
	rawMac := hmac.New(sha256.New, secret)
	rawMac.Write(payload)
	bodyOnlySig := hex.EncodeToString(rawMac.Sum(nil))

	cases := []struct {
		name string
		ts   string
		sig  string
	}{
		{"missing-header", "", bodyOnlySig},
		{"whitespace-only", "   ", bodyOnlySig},
		{"non-numeric", "not-a-timestamp", SignSupportRequest(secret, now.Unix(), payload)},
		{"zero", "0", SignSupportRequest(secret, 0, payload)},
		{"negative", "-100", SignSupportRequest(secret, -100, payload)},
		{"expired-301s", strconv.FormatInt(now.Unix()-301, 10), SignSupportRequest(secret, now.Unix()-301, payload)},
		{"future-301s", strconv.FormatInt(now.Unix()+301, 10), SignSupportRequest(secret, now.Unix()+301, payload)},
		{"wrong-newline-separator", strconv.FormatInt(now.Unix(), 10), func() string {
			m := hmac.New(sha256.New, secret)
			m.Write([]byte(strconv.FormatInt(now.Unix(), 10) + "\n"))
			m.Write(payload)
			return "sha256=" + hex.EncodeToString(m.Sum(nil))
		}()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v2/internal/support/escalate", bytes.NewReader(payload))
			if tc.ts != "" {
				req.Header.Set("X-NU54-Timestamp", tc.ts)
			}
			req.Header.Set("X-NU54-Signature", tc.sig)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("%s: expected 401, got %d: %s", tc.name, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestParseHMACSecretBase64AndUTF8(t *testing.T) {
	raw, err := ParseHMACSecret("  utf8-secret-key-32-bytes-minimum!!  ")
	if err != nil || string(raw) != "utf8-secret-key-32-bytes-minimum!!" {
		t.Fatalf("UTF-8 secret parse failed: %q (%v)", string(raw), err)
	}

	orig := []byte{0x01, 0x02, 0x03, 0xff, 0xee, 0xdd, 0xcc, 0xbb}
	b64, err := ParseHMACSecret("base64:" + base64.StdEncoding.EncodeToString(orig))
	if err != nil || !bytes.Equal(b64, orig) {
		t.Fatalf("base64 padded parse failed: %x (%v)", b64, err)
	}
	b64Raw, err := ParseHMACSecret("base64:" + base64.RawStdEncoding.EncodeToString(orig))
	if err != nil || !bytes.Equal(b64Raw, orig) {
		t.Fatalf("base64 unpadded parse failed: %x (%v)", b64Raw, err)
	}
	if empty, err := ParseHMACSecret("   "); err != nil || len(empty) != 0 {
		t.Fatalf("empty secret expected nil, got %v (%v)", empty, err)
	}
	if _, err := ParseHMACSecret("base64:%%%invalid%%%"); err == nil {
		t.Fatal("expected error for invalid base64 HMAC secret")
	}
	if _, err := ParseHMACSecret("base64:"); err == nil {
		t.Fatal("expected error for empty base64 HMAC secret")
	}
}

func TestEscalateUnifiedSchemaValidationAndBookingRefUUID(t *testing.T) {
	now := time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC)
	secret, _ := ParseHMACSecret("base64:" + base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")))
	ops := &SupportOps{
		Store:      NewMemorySupportStore(func() time.Time { return now }),
		HMACSecret: secret,
		Now:        func() time.Time { return now },
	}
	mux := http.NewServeMux()
	ops.RegisterInternal(mux)

	post := func(body []byte) *httptest.ResponseRecorder {
		ts := now.Unix()
		req := httptest.NewRequest(http.MethodPost, "/v2/internal/support/escalate", bytes.NewReader(body))
		req.Header.Set("X-NU54-Timestamp", strconv.FormatInt(ts, 10))
		req.Header.Set("X-NU54-Signature", "sha256="+SignSupportRequest(secret, ts, body))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// 1. Canonical P09 payload with valid UUID bookingRef and rich contextSnapshot succeeds (201).
	validBody, _ := json.Marshal(map[string]any{
		"escalationRef": "77777777-7777-4777-8777-777777777771",
		"sourceProduct": "p09",
		"branchId":      "44444444-4444-4444-8444-444444444444",
		"bookingRef":    "88888888-8888-4888-8888-888888888888",
		"subjectAlias":  "trv_1122334455667788",
		"category":      "order_delay",
		"severity":      "high",
		"message":       "Running 15 minutes late for pickup.",
		"summary":       "Late arrival escalation",
		"contextSnapshot": map[string]any{
			"sessionId":          "99999999-9999-4999-8999-999999999999",
			"placeId":            "seoul-cafe-01",
			"orderRef":           "ORD-101",
			"resolutionPlaybook": "reservation_delay",
			"preferredLang":      "en",
			"recentMessages":     []string{"User: Running late"},
			"createdAt":          now.Format(time.RFC3339),
		},
	})
	if rec := post(validBody); rec.Code != http.StatusCreated {
		t.Fatalf("canonical payload expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Non-UUID bookingRef is rejected (400).
	badBooking, _ := json.Marshal(EscalateSupportRequest{
		BookingRef:   "NOT-A-UUID",
		SubjectAlias: "trv_1",
		Category:     "general",
		Severity:     "low",
		Message:      "test",
	})
	if rec := post(badBooking); rec.Code != http.StatusBadRequest {
		t.Fatalf("non-UUID bookingRef expected 400, got %d", rec.Code)
	}

	// 3. Unknown JSON field is rejected (400) via DisallowUnknownFields.
	unknownField := []byte(`{"subjectAlias":"trv_1","category":"general","severity":"low","unexpectedField":true}`)
	if rec := post(unknownField); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field expected 400, got %d", rec.Code)
	}

	// 4. Summary > 500 chars rejected (400).
	longSummary, _ := json.Marshal(EscalateSupportRequest{
		SubjectAlias: "trv_1",
		Category:     "general",
		Severity:     "low",
		Summary:      strings.Repeat("a", 501),
	})
	if rec := post(longSummary); rec.Code != http.StatusBadRequest {
		t.Fatalf("overlong summary expected 400, got %d", rec.Code)
	}
}

func TestInternalSupportTicketMessagesReplyPull(t *testing.T) {
	now := time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC)
	store := NewMemorySupportStore(func() time.Time { return now })
	secret := []byte("shared-hmac-secret-between-p09-and-p05")
	ops := &SupportOps{
		Store:      store,
		HMACSecret: secret,
		Now:        func() time.Time { return now },
	}
	origin := "https://ops.nu54.test"
	operatorID := "22222222-2222-4222-8222-222222222222"
	auth := func(*http.Request) (service.Principal, bool) {
		return service.Principal{
			Tenant:  "11111111-1111-4111-8111-111111111111",
			Subject: operatorID,
			Role:    "operator",
			Grants:  []service.Grant{{Domain: "44444444-4444-4444-8444-444444444444"}},
		}, true
	}
	mux := http.NewServeMux()
	ops.RegisterInternal(mux)
	ops.RegisterOperator(mux, auth, origin)

	// 1. Escalate ticket from P09.
	escPayload, _ := json.Marshal(EscalateSupportRequest{
		EscalationRef: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
		SourceProduct: "p09",
		SubjectAlias:  "trv_replysync01",
		Category:      "tax_refund",
		Severity:      "medium",
		Message:       "Please verify my instant tax-free deduction.",
	})
	ts := now.Unix()
	escReq := httptest.NewRequest(http.MethodPost, "/v2/internal/support/escalate", bytes.NewReader(escPayload))
	escReq.Header.Set("X-NU54-Timestamp", strconv.FormatInt(ts, 10))
	escReq.Header.Set("X-NU54-Signature", "sha256="+SignSupportRequest(secret, ts, escPayload))
	escRec := httptest.NewRecorder()
	mux.ServeHTTP(escRec, escReq)
	if escRec.Code != http.StatusCreated {
		t.Fatalf("escalate got %d: %s", escRec.Code, escRec.Body.String())
	}
	var created struct {
		TicketID string `json:"ticketId"`
	}
	_ = json.Unmarshal(escRec.Body.Bytes(), &created)

	// 2. Operator posts a reply via SupportQueue.
	replyBody, _ := json.Marshal(SupportTicketActionRequest{
		Action: "reply",
		Body:   "Verified! Your 2,000 KRW VAT instant refund was applied at checkout.",
	})
	actReq := httptest.NewRequest(http.MethodPost, "/v2/operations/support/tickets/"+created.TicketID+"/action", bytes.NewReader(replyBody))
	actReq.Header.Set("Origin", origin)
	actReq.Header.Set("Content-Type", "application/json")
	actRec := httptest.NewRecorder()
	mux.ServeHTTP(actRec, actReq)
	if actRec.Code != http.StatusOK {
		t.Fatalf("operator reply got %d: %s", actRec.Code, actRec.Body.String())
	}

	// 3. GET /v2/internal/support/tickets/{id}/messages rejects missing/expired timestamp (401).
	noTSReq := httptest.NewRequest(http.MethodGet, "/v2/internal/support/tickets/"+created.TicketID+"/messages", nil)
	noTSReq.Header.Set("X-NU54-Signature", SignSupportRequest(secret, ts, nil))
	noTSRec := httptest.NewRecorder()
	mux.ServeHTTP(noTSRec, noTSReq)
	if noTSRec.Code != http.StatusUnauthorized {
		t.Fatalf("GET messages without timestamp expected 401, got %d", noTSRec.Code)
	}

	expiredTS := now.Add(-6 * time.Minute).Unix()
	expReq := httptest.NewRequest(http.MethodGet, "/v2/internal/support/tickets/"+created.TicketID+"/messages", nil)
	expReq.Header.Set("X-NU54-Timestamp", strconv.FormatInt(expiredTS, 10))
	expReq.Header.Set("X-NU54-Signature", "sha256="+SignSupportRequest(secret, expiredTS, nil))
	expRec := httptest.NewRecorder()
	mux.ServeHTTP(expRec, expReq)
	if expRec.Code != http.StatusUnauthorized {
		t.Fatalf("GET messages with expired timestamp expected 401, got %d", expRec.Code)
	}

	// 4. Valid HMAC over "<ts>." returns ticketId, status, and messages including operator reply.
	getReq := httptest.NewRequest(http.MethodGet, "/v2/internal/support/tickets/"+created.TicketID+"/messages", nil)
	getReq.Header.Set("X-NU54-Timestamp", strconv.FormatInt(ts, 10))
	getReq.Header.Set("X-NU54-Signature", "sha256="+SignSupportRequest(secret, ts, nil))
	getRec := httptest.NewRecorder()
	mux.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET messages expected 200, got %d: %s", getRec.Code, getRec.Body.String())
	}
	var pulled struct {
		TicketID string           `json:"ticketId"`
		Status   string           `json:"status"`
		Messages []SupportMessage `json:"messages"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &pulled); err != nil {
		t.Fatal(err)
	}
	if pulled.TicketID != created.TicketID || pulled.Status != "in_progress" || len(pulled.Messages) != 2 {
		t.Fatalf("unexpected pulled messages: %+v", pulled)
	}
	if pulled.Messages[1].SenderRole != "operator" || !strings.Contains(pulled.Messages[1].Body, "2,000 KRW VAT") {
		t.Fatalf("operator reply missing from pulled messages: %+v", pulled.Messages)
	}

	// 5. Filtering by senderRole=operator returns strictly operator messages.
	filtReq := httptest.NewRequest(http.MethodGet, "/v2/internal/support/tickets/"+created.TicketID+"/messages?senderRole=operator", nil)
	filtReq.Header.Set("X-NU54-Timestamp", strconv.FormatInt(ts, 10))
	filtReq.Header.Set("X-NU54-Signature", SignSupportRequest(secret, ts, nil))
	filtRec := httptest.NewRecorder()
	mux.ServeHTTP(filtRec, filtReq)
	if filtRec.Code != http.StatusOK {
		t.Fatalf("filtered GET messages got %d", filtRec.Code)
	}
	var filtered struct {
		Messages []SupportMessage `json:"messages"`
	}
	_ = json.Unmarshal(filtRec.Body.Bytes(), &filtered)
	if len(filtered.Messages) != 1 || filtered.Messages[0].SenderRole != "operator" {
		t.Fatalf("expected 1 operator message, got %+v", filtered.Messages)
	}

	// 6. Unknown ticket UUID returns 404.
	missReq := httptest.NewRequest(http.MethodGet, "/v2/internal/support/tickets/bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb/messages", nil)
	missReq.Header.Set("X-NU54-Timestamp", strconv.FormatInt(ts, 10))
	missReq.Header.Set("X-NU54-Signature", SignSupportRequest(secret, ts, nil))
	missRec := httptest.NewRecorder()
	mux.ServeHTTP(missRec, missReq)
	if missRec.Code != http.StatusNotFound {
		t.Fatalf("unknown ticket expected 404, got %d", missRec.Code)
	}
}

func TestSupportOpsBranchScopedRBAC(t *testing.T) {
	now := time.Date(2026, 12, 3, 4, 0, 0, 0, time.UTC)
	store := NewMemorySupportStore(func() time.Time { return now })
	secret := []byte("support-rbac-hmac-secret-32-bytes")
	ops := &SupportOps{
		Store:      store,
		HMACSecret: secret,
		Now:        func() time.Time { return now },
	}
	origin := "https://ops.nu54.test"
	branchA := "44444444-4444-4444-8444-444444444441"
	branchB := "44444444-4444-4444-8444-444444444442"
	tenant := "11111111-1111-4111-8111-111111111111"
	opID := "22222222-2222-4222-8222-222222222222"

	// Seed one ticket in branchA and one ticket in branchB.
	ticketA, _, err := store.Escalate(t.Context(), EscalateSupportRequest{
		EscalationRef: "11111111-1111-4111-8111-111111111101",
		SourceProduct: "p09",
		BranchID:      branchA,
		SubjectAlias:  "trv_a",
		Category:      "general",
		Severity:      "low",
		Message:       "Branch A ticket",
	})
	if err != nil {
		t.Fatal(err)
	}
	ticketB, _, err := store.Escalate(t.Context(), EscalateSupportRequest{
		EscalationRef: "11111111-1111-4111-8111-111111111102",
		SourceProduct: "p09",
		BranchID:      branchB,
		SubjectAlias:  "trv_b",
		Category:      "general",
		Severity:      "low",
		Message:       "Branch B ticket",
	})
	if err != nil {
		t.Fatal(err)
	}

	var activePrincipal service.Principal
	auth := func(*http.Request) (service.Principal, bool) {
		return activePrincipal, true
	}
	mux := http.NewServeMux()
	ops.RegisterOperator(mux, auth, origin)

	// 1. Operator with zero branch grants is rejected fail-closed (404) on list and action.
	activePrincipal = service.Principal{Tenant: tenant, Subject: opID, Role: "operator"}
	recListEmpty := httptest.NewRecorder()
	mux.ServeHTTP(recListEmpty, httptest.NewRequest(http.MethodGet, "/v2/operations/support/tickets", nil))
	if recListEmpty.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for 0-grant operator list, got %d", recListEmpty.Code)
	}
	replyBody, _ := json.Marshal(SupportTicketActionRequest{Action: "reply", Body: "hi"})
	actNoGrant := httptest.NewRequest(http.MethodPost, "/v2/operations/support/tickets/"+ticketA.ID+"/action", bytes.NewReader(replyBody))
	actNoGrant.Header.Set("Origin", origin)
	actNoGrant.Header.Set("Content-Type", "application/json")
	recActNoGrant := httptest.NewRecorder()
	mux.ServeHTTP(recActNoGrant, actNoGrant)
	if recActNoGrant.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for 0-grant operator action, got %d", recActNoGrant.Code)
	}

	// 2. Operator granted ONLY branchA cannot query branchB, sees only branchA in unfiltered list,
	//    cannot act on branchB ticket, and CAN act on branchA ticket.
	activePrincipal = service.Principal{
		Tenant:  tenant,
		Subject: opID,
		Role:    "operator",
		Grants:  []service.Grant{{Domain: branchA}},
	}
	recCrossFilter := httptest.NewRecorder()
	mux.ServeHTTP(recCrossFilter, httptest.NewRequest(http.MethodGet, "/v2/operations/support/tickets?branchId="+branchB, nil))
	if recCrossFilter.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-branch filter, got %d", recCrossFilter.Code)
	}

	recFiltered := httptest.NewRecorder()
	mux.ServeHTTP(recFiltered, httptest.NewRequest(http.MethodGet, "/v2/operations/support/tickets", nil))
	if recFiltered.Code != http.StatusOK {
		t.Fatalf("expected 200 on branchA list, got %d", recFiltered.Code)
	}
	var listed struct {
		Tickets []SupportTicket `json:"tickets"`
	}
	if err := json.Unmarshal(recFiltered.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Tickets) != 1 || listed.Tickets[0].ID != ticketA.ID {
		t.Fatalf("expected only branchA ticket (%s), got %+v", ticketA.ID, listed.Tickets)
	}

	actCross := httptest.NewRequest(http.MethodPost, "/v2/operations/support/tickets/"+ticketB.ID+"/action", bytes.NewReader(replyBody))
	actCross.Header.Set("Origin", origin)
	actCross.Header.Set("Content-Type", "application/json")
	recActCross := httptest.NewRecorder()
	mux.ServeHTTP(recActCross, actCross)
	if recActCross.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-branch ticket action, got %d", recActCross.Code)
	}

	actOwn := httptest.NewRequest(http.MethodPost, "/v2/operations/support/tickets/"+ticketA.ID+"/action", bytes.NewReader(replyBody))
	actOwn.Header.Set("Origin", origin)
	actOwn.Header.Set("Content-Type", "application/json")
	recActOwn := httptest.NewRecorder()
	mux.ServeHTTP(recActOwn, actOwn)
	if recActOwn.Code != http.StatusOK {
		t.Fatalf("expected 200 on authorized branchA ticket action, got %d: %s", recActOwn.Code, recActOwn.Body.String())
	}
}
