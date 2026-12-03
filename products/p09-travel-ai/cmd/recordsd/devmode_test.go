package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/products/p09-travel-ai/internal/records"
)

func TestDevModeFailClosedProdDatabaseEnvVars(t *testing.T) {
	// Ensure clean baseline first.
	for _, k := range forbiddenDevEnvVars {
		t.Setenv(k, "")
	}
	if err := validateDevModeConfig("127.0.0.1:8091"); err != nil {
		t.Fatalf("clean loopback dev config unexpectedly rejected: %v", err)
	}

	requiredBlocked := []string{
		"P09_DATABASE_URL",
		"P09_PRIVATE_DATABASE_URL",
		"P09_APPROVED_CATALOG_DATABASE_URL",
		"DATABASE_URL",
	}
	for _, envVar := range requiredBlocked {
		t.Run(envVar, func(t *testing.T) {
			t.Setenv(envVar, "postgres://user:pass@prod-db:5432/nu54")
			if err := validateDevModeConfig("127.0.0.1:8091"); err == nil {
				t.Fatalf("expected fail-closed error when %s is set", envVar)
			}
			ds, err := NewDevServer(context.Background(), DevConfig{ListenAddr: "127.0.0.1:8091"})
			if err == nil {
				ds.Close()
				t.Fatalf("NewDevServer must refuse to start when %s is set", envVar)
			}
		})
	}
}

func TestDevModeFailClosedNonLoopbackBind(t *testing.T) {
	for _, k := range forbiddenDevEnvVars {
		t.Setenv(k, "")
	}

	forbiddenAddrs := []string{
		"",
		":8091",
		"0.0.0.0:8091",
		"[::]:8091",
		"192.168.1.20:8091",
		"10.0.0.5:8091",
		"travel.example.com:8091",
		"127.0.0.1",
	}
	for _, addr := range forbiddenAddrs {
		if err := validateDevModeConfig(addr); err == nil {
			t.Errorf("validateDevModeConfig(%q) succeeded, expected fail-closed error", addr)
		}
	}

	allowedAddrs := []string{
		"127.0.0.1:8091",
		"localhost:8091",
		"[::1]:8091",
	}
	for _, addr := range allowedAddrs {
		if err := validateDevModeConfig(addr); err != nil {
			t.Errorf("validateDevModeConfig(%q) failed: %v", addr, err)
		}
	}
}

type devHandlerRoundTripper struct {
	handler http.Handler
}

func (h devHandlerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	res := rec.Result()
	res.Request = req
	return res, nil
}

func TestDevModeEndToEndRoutesOutboxAndOperatorReplySync(t *testing.T) {
	for _, k := range forbiddenDevEnvVars {
		t.Setenv(k, "")
	}

	// Mock P05 opsd --dev enforcing strict DisallowUnknownFields & canonical "<ts>.<body>" HMAC.
	secret := []byte(defaultDevHMACSecret)
	ticketID := "99999999-8888-4777-8666-555555555555"

	type p05StrictEscalateReq struct {
		EscalationRef   string          `json:"escalationRef,omitempty"`
		SourceProduct   string          `json:"sourceProduct,omitempty"`
		BranchID        string          `json:"branchId,omitempty"`
		SaleID          string          `json:"saleId,omitempty"`
		BookingRef      string          `json:"bookingRef,omitempty"`
		BoardAddr       string          `json:"boardAddr,omitempty"`
		SubjectAlias    string          `json:"subjectAlias"`
		Category        string          `json:"category"`
		Severity        string          `json:"severity"`
		Message         string          `json:"message,omitempty"`
		Summary         string          `json:"summary,omitempty"`
		ContextSnapshot json.RawMessage `json:"contextSnapshot,omitempty"`
	}

	verifyP05HMAC := func(r *http.Request, body []byte) bool {
		tsStr := strings.TrimSpace(r.Header.Get("X-NU54-Timestamp"))
		ts, err := strconv.ParseInt(tsStr, 10, 64)
		if err != nil || ts <= 0 {
			return false
		}
		sig := strings.TrimPrefix(strings.TrimSpace(r.Header.Get("X-NU54-Signature")), "sha256=")
		mac := hmac.New(sha256.New, secret)
		mac.Write([]byte(tsStr + "."))
		mac.Write(body)
		expected := hex.EncodeToString(mac.Sum(nil))
		return hmac.Equal([]byte(sig), []byte(expected))
	}

	var (
		p05Mu      sync.Mutex
		p05Fail    = true // Start down to test live background outbox retry!
		p05Replies = []records.OperatorReplyMessage{
			{ID: "op-reply-dev-1", SenderRole: "operator", Body: "Seoul Ops confirmed your instant Tax-Free refund!", CreatedAt: time.Now().UTC()},
		}
		gotEscalate p05StrictEscalateReq
	)
	mockOpsHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body []byte
		if r.Body != nil {
			body, _ = io.ReadAll(r.Body)
		}
		if !verifyP05HMAC(r, body) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		p05Mu.Lock()
		failNow := p05Fail
		replies := append([]records.OperatorReplyMessage(nil), p05Replies...)
		p05Mu.Unlock()

		if r.Method == http.MethodPost && r.URL.Path == "/v2/internal/support/escalate" {
			if failNow {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			var req p05StrictEscalateReq
			dec := json.NewDecoder(bytes.NewReader(body))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&req); err != nil {
				t.Errorf("strict P05 schema rejected devmode payload: %v body=%s", err, string(body))
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			p05Mu.Lock()
			gotEscalate = req
			p05Mu.Unlock()
			writeDevJSON(w, http.StatusCreated, map[string]string{"ticketId": ticketID, "status": "open"})
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v2/internal/support/tickets/"+ticketID+"/messages" {
			writeDevJSON(w, http.StatusOK, records.TicketMessagesResponse{
				TicketID: ticketID,
				Status:   "in_progress",
				Messages: replies,
			})
			return
		}
		http.NotFound(w, r)
	})

	now := time.Now().UTC().Truncate(time.Second)
	var clockMu sync.Mutex
	currentTime := now
	clock := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return currentTime
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ds, err := NewDevServer(ctx, DevConfig{
		ListenAddr:        "127.0.0.1:8091",
		P05URL:            defaultDevP05URL,
		HMACKeySpec:       defaultDevHMACSecret,
		HTTPClient:        &http.Client{Transport: devHandlerRoundTripper{handler: mockOpsHandler}},
		Clock:             clock,
		DispatchInterval:  40 * time.Millisecond,
		ReplySyncInterval: 40 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewDevServer failed: %v", err)
	}
	defer ds.Close()

	doReq := func(method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		var reader io.Reader
		if body != nil {
			raw, mErr := json.Marshal(body)
			if mErr != nil {
				t.Fatal(mErr)
			}
			reader = bytes.NewReader(raw)
		}
		req := httptest.NewRequest(method, path, reader)
		req.Header.Set("Origin", "http://127.0.0.1:5173")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		ds.Handler.ServeHTTP(rec, req)
		return rec
	}

	// 1. /healthz + CORS
	if rec := doReq(http.MethodGet, "/healthz", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("GET /healthz failed: %d %s", rec.Code, rec.Body.String())
	} else if rec.Header().Get("Access-Control-Allow-Origin") != "http://127.0.0.1:5173" {
		t.Fatalf("expected dev CORS header, got %q", rec.Header().Get("Access-Control-Allow-Origin"))
	}

	// 2. GET /v1/private/consents returns pre-seeded active consents
	if rec := doReq(http.MethodGet, "/v1/private/consents", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"concierge"`) {
		t.Fatalf("GET /v1/private/consents failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. PUT + GET /v1/private/profile
	if rec := doReq(http.MethodPut, "/v1/private/profile", map[string]any{
		"consentRevision": 1,
		"travelStyle":     "foodie",
		"tripPurpose":     "leisure",
		"dailyBudgetKrw":  180000,
		"preferredLang":   "en",
		"stayRegion":      "jongno",
		"stayName":        "Gwanghwamun Stay",
		"stayLat":         37.5710,
		"stayLng":         126.9765,
	}); rec.Code != 200 {
		t.Fatalf("PUT /v1/private/profile failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodGet, "/v1/private/profile", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"stayName":"Gwanghwamun Stay"`) {
		t.Fatalf("GET /v1/private/profile failed: %d %s", rec.Code, rec.Body.String())
	}

	// 4. POST /v1/private/places/nearby (uses profile accommodation anchor & finds Tax-Free flagship cafe)
	if rec := doReq(http.MethodPost, "/v1/private/places/nearby", map[string]any{
		"radiusKm": 3.0,
	}); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"nu54-flagship-cafe"`) || !strings.Contains(rec.Body.String(), `"taxFreeEligible":true`) {
		t.Fatalf("POST /v1/private/places/nearby failed: %d %s", rec.Code, rec.Body.String())
	}

	// 5. POST /v1/private/recommendations/hybrid
	planID := "a4aa517d-b258-4f88-bea1-00630c790cd5"
	if rec := doReq(http.MethodPost, "/v1/private/recommendations/hybrid", map[string]any{
		"id":              planID,
		"consentRevision": 1,
		"catalogVersion":  1,
		"expiresAt":       now.Add(48 * time.Hour),
		"start":           now.Add(30 * time.Minute),
		"end":             now.Add(5 * time.Hour),
		"days":            1,
	}); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ranked":[`) || !strings.Contains(rec.Body.String(), `"confirmation":`) {
		t.Fatalf("POST /v1/private/recommendations/hybrid failed: %d %s", rec.Code, rec.Body.String())
	}

	// 6. Concierge session + message + escalation + live background outbox retry + live operator reply sync
	sessionID := "aaaaaaaa-1111-4111-8111-aaaaaaaaaaaa"
	if rec := doReq(http.MethodPost, "/v1/private/concierge/sessions", map[string]any{
		"id":               sessionID,
		"consentRevision":  1,
		"title":            "Tax-free issue at 37.570, 126.975",
		"category":         "tax_refund",
		"preferredLang":    "en",
		"linkedBranchId":   devOpsBranchID,
		"linkedBookingRef": "BK-DEV-001",
	}); rec.Code != 200 || strings.Contains(rec.Body.String(), "37.570") {
		t.Fatalf("POST concierge session failed or leaked coords: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodPost, "/v1/private/concierge/messages", map[string]any{
		"sessionId":       sessionID,
		"consentRevision": 1,
		"body":            "How does 15,000 KRW instant tax-free deduction work?",
	}); rec.Code != 200 || !strings.Contains(rec.Body.String(), "15,000 KRW") {
		t.Fatalf("POST concierge message failed: %d %s", rec.Code, rec.Body.String())
	}
	// Escalate while mockOps returns 503 -> queued as failed; then mockOps recovers and background worker dispatches + syncs reply!
	if rec := doReq(http.MethodPost, "/v1/private/concierge/escalate", map[string]any{
		"sessionId":       sessionID,
		"consentRevision": 1,
		"category":        "tax_refund",
		"severity":        "medium",
		"reason":          "Please verify my instant tax-free receipt",
	}); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"dispatchState":"failed"`) {
		t.Fatalf("POST concierge escalate while ops down failed: %d %s", rec.Code, rec.Body.String())
	}

	p05Mu.Lock()
	p05Fail = false
	p05Mu.Unlock()
	clockMu.Lock()
	currentTime = currentTime.Add(2 * time.Minute)
	clockMu.Unlock()

	deadline := time.Now().Add(3 * time.Second)
	synced := false
	for time.Now().Before(deadline) {
		getSess := doReq(http.MethodGet, "/v1/private/concierge/sessions/"+sessionID, nil)
		if getSess.Code == 200 &&
			strings.Contains(getSess.Body.String(), ticketID) &&
			strings.Contains(getSess.Body.String(), "Seoul Ops confirmed your instant Tax-Free refund!") {
			synced = true
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !synced {
		getSess := doReq(http.MethodGet, "/v1/private/concierge/sessions/"+sessionID, nil)
		t.Fatalf("background outbox worker / reply poller did not complete roundtrip: %d %s", getSess.Code, getSess.Body.String())
	}
	p05Mu.Lock()
	if gotEscalate.SourceProduct != "p09" || gotEscalate.BookingRef != "" || gotEscalate.BranchID != devOpsBranchID {
		p05Mu.Unlock()
		t.Fatalf("unexpected P05 escalation envelope: %+v", gotEscalate)
	}
	p05Mu.Unlock()

	// 7. Memories + Trip Recap generate & GET consistency
	memID := "bbbbbbbb-2222-4222-8222-bbbbbbbbbbbb"
	if rec := doReq(http.MethodPost, "/v1/private/memories", map[string]any{
		"id":              memID,
		"consentRevision": 1,
		"placeId":         "nu54-flagship-cafe",
		"region":          "jongno",
		"title":           "NU54 Flagship Coffee",
		"note":            "Instant Tax-Free deduction worked seamlessly!",
		"mood":            "grateful",
		"lat":             37.5706,
		"lng":             126.9756,
		"expenseKrw":      22000,
		"taxSavedKrw":     2000,
		"deleteAfter":     now.Add(15 * 24 * time.Hour),
	}); rec.Code != 200 {
		t.Fatalf("POST /v1/private/memories failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodGet, "/v1/private/memories", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"totalTaxSavedKrw":2000`) {
		t.Fatalf("GET /v1/private/memories failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodPost, "/v1/private/recap/generate", map[string]any{
		"consentRevision": 1,
		"tripTitle":       "Seoul Dev Trip",
		"preferredLang":   "en",
	}); rec.Code != 200 {
		t.Fatalf("POST /v1/private/recap/generate failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodGet, "/v1/private/recap", nil); rec.Code != 200 ||
		!strings.Contains(rec.Body.String(), `"consentPurpose":"memories"`) ||
		!strings.Contains(rec.Body.String(), `"topMood":"grateful"`) ||
		!strings.Contains(rec.Body.String(), `"totalTaxSavedKrw":2000`) {
		t.Fatalf("GET /v1/private/recap failed: %d %s", rec.Code, rec.Body.String())
	}

	// 8. Selective v3 object erasure fences memory immediately
	if rec := doReq(http.MethodPost, "/v1/private/erasure", map[string]any{
		"object":     memID,
		"kind":       "memory",
		"requestKey": "cccccccc-3333-4333-8333-cccccccccccc",
	}); rec.Code != 200 {
		t.Fatalf("POST /v1/private/erasure failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodGet, "/v1/private/memories", nil); rec.Code != 200 || strings.Contains(rec.Body.String(), memID) {
		t.Fatalf("erased memory still listed: %d %s", rec.Code, rec.Body.String())
	}

	// 9. Withdrawing profile consent via POST /v1/private/consents immediately hides profile
	reject := false
	if rec := doReq(http.MethodPost, "/v1/private/consents", map[string]any{
		"purpose":          "profile",
		"expectedRevision": 1,
		"policyVersion":    1,
		"recipient":        "p09",
		"accept":           reject,
		"requestKey":       "dddddddd-4444-4444-8444-dddddddddddd",
	}); rec.Code != 200 {
		t.Fatalf("POST /v1/private/consents withdrawal failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodGet, "/v1/private/profile", nil); rec.Code != 404 {
		t.Fatalf("profile remained accessible after consent withdrawal: %d", rec.Code)
	}
}
