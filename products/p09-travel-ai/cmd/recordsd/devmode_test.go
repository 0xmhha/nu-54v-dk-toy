package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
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
		"PGHOST",
		"PGDSN",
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
	t.Setenv("OPENAI_API_KEY", "")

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

func TestDevModeAllRegionsRecommendationsAndOpenAIEndToEnd(t *testing.T) {
	for _, k := range forbiddenDevEnvVars {
		t.Setenv(k, "")
	}
	t.Setenv("OPENAI_API_KEY", "")

	const sentinelKey = "sk-devmode-sentinel-never-log-54321"
	var logBuf bytes.Buffer
	origLog := log.Writer()
	log.SetOutput(&logBuf)
	defer log.SetOutput(origLog)

	var openAICalls atomic.Int32
	mockOpenAI := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		openAICalls.Add(1)
		var chatReq struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&chatReq); err != nil || len(chatReq.Messages) < 2 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		userContent := chatReq.Messages[1].Content

		var content string
		switch {
		case strings.Contains(userContent, `"candidates"`):
			// Determine matching candidate ID from prompt so every region succeeds cleanly.
			switch {
			case strings.Contains(userContent, "busan-jagalchi-kitchen"):
				content = `{"recommendations":[{"placeId":"busan-jagalchi-kitchen","reasons":["Fresh Busan seafood with instant Tax-Free"]}]}`
			case strings.Contains(userContent, "jeju-aewol-roastery"):
				content = `{"recommendations":[{"placeId":"jeju-aewol-roastery","reasons":["Oceanfront Jeju citrus coffee and Tax-Free"]}]}`
			case strings.Contains(userContent, "gyeongju-hwangnidan-teahouse"):
				content = `{"recommendations":[{"placeId":"gyeongju-hwangnidan-teahouse","reasons":["Historic Gyeongju hanok tea with Tax-Free"]}]}`
			default:
				content = `{"recommendations":[{"placeId":"nu54-flagship-cafe","reasons":["Flagship Seoul specialty cafe with instant Tax-Free"]}]}`
			}
		case strings.Contains(userContent, `"userMessage"`):
			content = `{"reply":"Your pickup order is ready at NU54 Seoul Flagship Cafe with Instant Tax-Free.","actions":[{"kind":"open_screen","label":"View Map","target":"TravelMap"},{"kind":"check_order","label":"Check Orders","target":"CustomerOrders"}],"shouldEscalate":false}`
		default:
			content = `{"narrativeSummary":"A wonderful Seoul food and heritage adventure with instant KRWC Tax-Free savings.","farewellMessage":"Thank you for visiting Korea—see you again soon!"}`
		}
		respRaw, _ := json.Marshal(map[string]any{
			"id": "chatcmpl-dev-1",
			"choices": []map[string]any{
				{"index": 0, "message": map[string]any{"role": "assistant", "content": content}},
			},
		})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(respRaw)
	})

	openAIClient, err := records.NewOpenAIClient(records.OpenAIConfig{
		APIKey:  sentinelKey,
		Model:   "gpt-4o-mini",
		BaseURL: "http://127.0.0.1:18080/v1",
		Client:  &http.Client{Transport: devHandlerRoundTripper{handler: mockOpenAI}},
	})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mockOps := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/operations/state/"+devOpsBranchID {
			writeDevJSON(w, http.StatusOK, map[string]any{
				"orders": []map[string]any{
					{
						"saleId":          "bbbbbbbb-2222-4222-8222-bbbbbbbbbbbb",
						"number":          101,
						"status":          "ready",
						"escrowState":     "locked",
						"fulfillmentMode": "pickup",
						"taxFreeApplied":  true,
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	})

	ds, err := NewDevServer(ctx, DevConfig{
		ListenAddr:        "127.0.0.1:8091",
		P05URL:            defaultDevP05URL,
		HMACKeySpec:       defaultDevHMACSecret,
		HTTPClient:        &http.Client{Transport: devHandlerRoundTripper{handler: mockOps}},
		OpenAI:            openAIClient,
		Clock:             func() time.Time { return now },
		DispatchInterval:  time.Hour,
		ReplySyncInterval: time.Hour,
	})
	if err != nil {
		t.Fatalf("NewDevServer with OpenAI failed: %v", err)
	}
	defer ds.Close()

	doReq := func(method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		var reader io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			reader = bytes.NewReader(raw)
		}
		req := httptest.NewRequest(method, path, reader)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		ds.Handler.ServeHTTP(rec, req)
		return rec
	}

	// 1. /healthz exposes safe boolean openaiEnabled=true and NEVER exposes API key.
	hRec := doReq(http.MethodGet, "/healthz", nil)
	if hRec.Code != 200 || !strings.Contains(hRec.Body.String(), `"openaiEnabled":true`) {
		t.Fatalf("GET /healthz unexpected: %d %s", hRec.Code, hRec.Body.String())
	}
	if strings.Contains(hRec.Body.String(), sentinelKey) {
		t.Fatal("OPENAI_API_KEY leaked in /healthz")
	}

	// 2. Every P02 region tab (seoul, busan, jeju, gyeongju) succeeds with zero 409 errors and provider="openai".
	for _, region := range []string{"seoul", "busan", "jeju", "gyeongju"} {
		rec := doReq(http.MethodPost, "/v1/private/recommendations/hybrid", map[string]any{
			"id":              "a4aa517d-b258-4f88-bea1-00630c790cd5",
			"region":          region,
			"consentRevision": 1,
			"catalogVersion":  1,
			"expiresAt":       now.Add(48 * time.Hour),
			"start":           now.Add(30 * time.Minute),
			"end":             now.Add(5 * time.Hour),
			"days":            1,
		})
		if rec.Code != 200 {
			t.Fatalf("hybrid recommend for region=%s failed: %d %s", region, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"provider":"openai"`) || !strings.Contains(rec.Body.String(), `"rankingMode":"hybrid_70_30"`) {
			t.Fatalf("region=%s did not use OpenAI hybrid ranking: %s", region, rec.Body.String())
		}
	}

	// 3. Concierge non-emergency -> provider="openai", role="assistant"; emergency -> short-circuit playbook_fallback!
	sessID := "11111111-2222-4333-8444-555555555555"
	if rec := doReq(http.MethodPost, "/v1/private/concierge/sessions", map[string]any{
		"id":              sessID,
		"consentRevision": 1,
		"title":           "Order check",
		"category":        "general",
		"preferredLang":   "en",
		"linkedSaleId":    "bbbbbbbb-2222-4222-8222-bbbbbbbbbbbb",
	}); rec.Code != 200 {
		t.Fatalf("create concierge session failed: %d %s", rec.Code, rec.Body.String())
	}
	msgRec := doReq(http.MethodPost, "/v1/private/concierge/messages", map[string]any{
		"sessionId":       sessID,
		"consentRevision": 1,
		"body":            "Recommend a tax-free cafe near Myeongdong and check my order",
	})
	if msgRec.Code != 200 || !strings.Contains(msgRec.Body.String(), `"provider":"openai"`) || !strings.Contains(msgRec.Body.String(), `"role":"assistant"`) {
		t.Fatalf("non-emergency concierge with OpenAI failed: %d %s", msgRec.Code, msgRec.Body.String())
	}

	callsBeforeEmergency := openAICalls.Load()
	emRec := doReq(http.MethodPost, "/v1/private/concierge/messages", map[string]any{
		"sessionId":       sessID,
		"consentRevision": 1,
		"body":            "help 112",
	})
	if emRec.Code != 200 || openAICalls.Load() != callsBeforeEmergency ||
		!strings.Contains(emRec.Body.String(), `"provider":"playbook_fallback"`) ||
		!strings.Contains(emRec.Body.String(), "112") || !strings.Contains(emRec.Body.String(), "119") || !strings.Contains(emRec.Body.String(), "1330") {
		t.Fatalf("emergency short-circuit failed: code=%d callsDelta=%d body=%s", emRec.Code, openAICalls.Load()-callsBeforeEmergency, emRec.Body.String())
	}

	// 4. Memory + Recap -> provider="openai"
	if rec := doReq(http.MethodPost, "/v1/private/memories", map[string]any{
		"id":              "cccccccc-2222-4222-8222-cccccccccccc",
		"consentRevision": 1,
		"placeId":         "nu54-flagship-cafe",
		"region":          "jongno",
		"title":           "Flagship Coffee",
		"mood":            "grateful",
		"lat":             37.5706,
		"lng":             126.9756,
		"expenseKrw":      18000,
		"taxSavedKrw":     1600,
		"deleteAfter":     now.Add(15 * 24 * time.Hour),
	}); rec.Code != 200 {
		t.Fatalf("POST memory failed: %d %s", rec.Code, rec.Body.String())
	}
	recapRec := doReq(http.MethodPost, "/v1/private/recap/generate", map[string]any{
		"consentRevision": 1,
		"tripTitle":       "Seoul GPT Trip",
		"preferredLang":   "en",
	})
	if recapRec.Code != 200 || !strings.Contains(recapRec.Body.String(), `"provider":"openai"`) || !strings.Contains(recapRec.Body.String(), `"totalTaxSavedKrw":1600`) {
		t.Fatalf("POST recap with OpenAI failed: %d %s", recapRec.Code, recapRec.Body.String())
	}

	// 5. Secret hygiene: sentinel key never appeared in logs!
	if strings.Contains(logBuf.String(), sentinelKey) {
		t.Fatalf("OPENAI_API_KEY leaked into logs: %s", logBuf.String())
	}
}

func TestRecordsDevCORSOriginValidation(t *testing.T) {
	for _, k := range forbiddenDevEnvVars {
		t.Setenv(k, "")
	}
	t.Setenv("OPENAI_API_KEY", "")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ds, err := NewDevServer(ctx, DevConfig{ListenAddr: "127.0.0.1:8091"})
	if err != nil {
		t.Fatal(err)
	}
	defer ds.Close()

	allowed := []string{
		"http://localhost:5173",
		"http://127.0.0.1:8090",
		"http://[::1]:5173",
		"http://10.0.2.2:8081",
	}
	for _, origin := range allowed {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		ds.Handler.ServeHTTP(rec, req)
		if rec.Header().Get("Access-Control-Allow-Origin") != origin {
			t.Errorf("allowed origin %q rejected, got %q", origin, rec.Header().Get("Access-Control-Allow-Origin"))
		}
		if rec.Header().Get("Vary") != "Origin" {
			t.Errorf("expected Vary: Origin for %q, got %q", origin, rec.Header().Get("Vary"))
		}
	}

	rejected := []string{
		"http://localhost:80.attacker.com",
		"http://localhost.attacker.com",
		"http://127.0.0.1.attacker.com",
		"http://localhost:80@attacker.com",
		"https://evil.example",
		"http://localhost:5173/path",
		"http://localhost:5173?x=1",
		"*",
	}
	for _, origin := range rejected {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		ds.Handler.ServeHTTP(rec, req)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("malicious origin %q was allowed in CORS: %q", origin, got)
		}
	}
}
