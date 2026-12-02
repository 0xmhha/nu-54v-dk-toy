package records

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

type memConciergeStore struct {
	mu       sync.Mutex
	consents map[string]int64
	sessions map[string]map[string]ConciergeSession
	messages map[string][]ConciergeMessage
	outbox   map[string]EscalationOutboxItem
	now      func() time.Time
}

func newMemConciergeStore(now func() time.Time) *memConciergeStore {
	return &memConciergeStore{
		consents: make(map[string]int64),
		sessions: make(map[string]map[string]ConciergeSession),
		messages: make(map[string][]ConciergeMessage),
		outbox:   make(map[string]EscalationOutboxItem),
		now:      now,
	}
}

func (m *memConciergeStore) SetConsent(subject string, rev int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.consents[subject] = rev
}

func (m *memConciergeStore) OpenSession(_ *http.Request, actor Principal, sess ConciergeSession) (ConciergeSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.consents[actor.Subject] == 0 || m.consents[actor.Subject] != sess.ConsentRevision {
		return ConciergeSession{}, &pgconn.PgError{Code: "42501", Message: "consent scope unavailable"}
	}
	if m.sessions[actor.Subject] == nil {
		m.sessions[actor.Subject] = make(map[string]ConciergeSession)
	}
	if existing, ok := m.sessions[actor.Subject][sess.ID]; ok {
		return existing, nil
	}
	now := m.now().UTC()
	sess.State = "active"
	sess.CreatedAt = now
	sess.LastMessageAt = now
	m.sessions[actor.Subject][sess.ID] = sess
	return sess, nil
}

func (m *memConciergeStore) GetSession(_ context.Context, subject, sessionID string) (ConciergeSession, []ConciergeMessage, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	active := m.consents[subject]
	sess, ok := m.sessions[subject][sessionID]
	if !ok || active == 0 || sess.ConsentRevision != active {
		return ConciergeSession{}, nil, false, nil
	}
	msgs := append([]ConciergeMessage(nil), m.messages[subject+":"+sessionID]...)
	if msgs == nil {
		msgs = []ConciergeMessage{}
	}
	return sess, msgs, true, nil
}

func (m *memConciergeStore) AppendMessage(_ *http.Request, actor Principal, sessionID string, consentRev int64, msg ConciergeMessage) (ConciergeMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	active := m.consents[actor.Subject]
	sess, ok := m.sessions[actor.Subject][sessionID]
	if !ok || active == 0 || active != consentRev || sess.ConsentRevision != consentRev {
		return ConciergeMessage{}, &pgconn.PgError{Code: "42501", Message: "concierge scope unavailable"}
	}
	key := actor.Subject + ":" + sessionID
	msg.Seq = len(m.messages[key]) + 1
	msg.CreatedAt = m.now().UTC()
	m.messages[key] = append(m.messages[key], msg)
	sess.LastMessageAt = msg.CreatedAt
	m.sessions[actor.Subject][sessionID] = sess
	return msg, nil
}

func (m *memConciergeStore) EnqueueEscalation(_ *http.Request, actor Principal, sessionID, outboxID string, consentRev int64, category, severity string, snapshot json.RawMessage) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	active := m.consents[actor.Subject]
	sess, ok := m.sessions[actor.Subject][sessionID]
	if !ok || active == 0 || active != consentRev || sess.ConsentRevision != consentRev {
		return "", &pgconn.PgError{Code: "42501", Message: "concierge scope unavailable"}
	}
	if _, exists := m.outbox[outboxID]; !exists {
		m.outbox[outboxID] = EscalationOutboxItem{
			ID:              outboxID,
			Subject:         actor.Subject,
			SessionID:       sessionID,
			Category:        category,
			Severity:        severity,
			ContextSnapshot: append(json.RawMessage(nil), snapshot...),
			DispatchState:   "pending",
			NextRetryAt:     m.now().UTC(),
			CreatedAt:       m.now().UTC(),
		}
	}
	sess.State = "escalated"
	sess.Severity = severity
	m.sessions[actor.Subject][sessionID] = sess
	return outboxID, nil
}

func (m *memConciergeStore) MarkOwnEscalation(_ *http.Request, actor Principal, outboxID, ticketID, state string, nextRetry *time.Time, errText string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.outbox[outboxID]
	if !ok || item.Subject != actor.Subject {
		return nil
	}
	return m.markLocked(outboxID, ticketID, state, nextRetry, errText)
}

func (m *memConciergeStore) PendingEscalations(_ context.Context, limit int) ([]EscalationOutboxItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now().UTC()
	out := make([]EscalationOutboxItem, 0)
	for _, item := range m.outbox {
		if (item.DispatchState == "pending" || item.DispatchState == "failed") &&
			!item.NextRetryAt.After(now) && item.Attempts < maxEscalationAttempts {
			out = append(out, item)
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (m *memConciergeStore) MarkEscalationWorker(_ context.Context, outboxID, ticketID, state string, nextRetry *time.Time, errText string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.markLocked(outboxID, ticketID, state, nextRetry, errText)
}

func (m *memConciergeStore) markLocked(outboxID, ticketID, state string, nextRetry *time.Time, errText string) error {
	item, ok := m.outbox[outboxID]
	if !ok {
		return nil
	}
	if ticketID != "" {
		item.P05TicketID = ticketID
		if sess, exists := m.sessions[item.Subject][item.SessionID]; exists {
			sess.EscalationTicketID = ticketID
			sess.State = "escalated"
			m.sessions[item.Subject][item.SessionID] = sess
		}
	}
	item.DispatchState = state
	item.Attempts++
	if nextRetry != nil {
		item.NextRetryAt = *nextRetry
	}
	item.LastError = errText
	m.outbox[outboxID] = item
	return nil
}

func TestScrubPIIPreservesEmergencyNumbers(t *testing.T) {
	raw := "Call 112 or 119 or 1330! My passport M12345678, email alice@example.com, phone +82 10-1234-5678, " +
		"wallet 0x5987011531B99084b1ff099Be55fC53833bF704b, btc tb1qw508d6qejxtdg4y5r3zarvary0c5xw7kxpjzsx, " +
		"key 0x0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef, coords 37.57961, 126.97704, " +
		"card 4111-1111-1111-1111, total 15,000 KRW."
	scrubbed := ScrubPII(raw)

	// Emergency shortcodes & KRW amount must remain intact.
	for _, keep := range []string{"112", "119", "1330", "15,000 KRW"} {
		if !strings.Contains(scrubbed, keep) {
			t.Errorf("expected %q preserved, got: %s", keep, scrubbed)
		}
	}
	// All sensitive PII & crypto secrets must be removed.
	for _, secret := range []string{
		"M12345678", "alice@example.com", "1234-5678",
		"0x5987011531B99084b1ff099Be55fC53833bF704b",
		"tb1qw508d6qejxtdg4y5r3zarvary0c5xw7kxpjzsx",
		"0x0123456789abcdef", "37.57961", "4111-1111",
	} {
		if strings.Contains(scrubbed, secret) {
			t.Errorf("sensitive token %q leaked after ScrubPII: %s", secret, scrubbed)
		}
	}
}

func TestConciergeBilingualPlaybooks(t *testing.T) {
	cases := []struct {
		name           string
		lang           string
		category       string
		msg            string
		order          *OrderStatusSnapshot
		wantPlaybook   string
		wantSubstrings []string
		wantEscalate   bool
		wantSeverity   string
	}{
		{
			name:           "emergency_en_passport_medical",
			lang:           "en",
			msg:            "I lost my passport and need hospital ambulance help!",
			wantPlaybook:   "emergency_korea_hotlines",
			wantSubstrings: []string{"112", "119", "1330", "embassy"},
			wantEscalate:   true,
			wantSeverity:   "critical",
		},
		{
			name:           "emergency_ko",
			lang:           "ko",
			msg:            "여권 분실하고 다쳤어요 응급실 가야 해요",
			wantPlaybook:   "emergency_korea_hotlines",
			wantSubstrings: []string{"112", "119", "1330", "대사관"},
			wantEscalate:   true,
			wantSeverity:   "critical",
		},
		{
			name:           "hardware_wallet_pin_lock_en",
			lang:           "en",
			msg:            "My hardware wallet PIN locked after 10 wrong attempts!",
			wantPlaybook:   "hardware_wallet_lockout_return_safety",
			wantSubstrings: []string{"10", "0x7fffffff", "SW1", "WonReturnVault"},
			wantEscalate:   true,
			wantSeverity:   "high",
		},
		{
			name:           "hardware_wallet_lost_ko",
			lang:           "ko",
			msg:            "하드월렛 기기 분실했어요 핀 잠금 되나요?",
			wantPlaybook:   "hardware_wallet_lockout_return_safety",
			wantSubstrings: []string{"10회", "SW1", "0x7fffffff", "고정 반납 주소"},
			wantEscalate:   true,
			wantSeverity:   "high",
		},
		{
			name:           "tax_free_15k_en",
			lang:           "en",
			msg:            "How does Instant Tax-Free VAT deduction work?",
			order:          &OrderStatusSnapshot{TaxFreeApplied: true},
			wantPlaybook:   "instant_tax_free_15k_policy",
			wantSubstrings: []string{"15,000 KRW", "1,000,000 KRW", "netPayable", "passport"},
			wantSeverity:   "low",
		},
		{
			name:           "tax_free_15k_ko",
			lang:           "ko",
			msg:            "즉시환급 텍스리펀 부가세 기준이 얼마인가요?",
			wantPlaybook:   "instant_tax_free_15k_policy",
			wantSubstrings: []string{"15,000 KRW", "즉시 차감", "passportDigest"},
			wantSeverity:   "low",
		},
		{
			name:           "kiosk_double_scan_escrow_en",
			lang:           "en",
			msg:            "Kiosk froze and I think it double-scanned my KRWC payment!",
			order:          &OrderStatusSnapshot{EscrowState: "locked"},
			wantPlaybook:   "escrow_payment_kiosk_protection",
			wantSubstrings: []string{"OrderEscrow", "markDelivered", "auto-refund", "locked"},
			wantEscalate:   true,
			wantSeverity:   "high",
		},
		{
			name:           "reservation_cancel_ko",
			lang:           "ko",
			msg:            "예약 취소하면 예약금 환불되나요?",
			order:          &OrderStatusSnapshot{EscrowState: "locked"},
			wantPlaybook:   "reservation_deposit_refund_policy",
			wantSubstrings: []string{"OrderEscrow", "환불", "locked"},
			wantSeverity:   "medium",
		},
		{
			name:           "transport_en",
			lang:           "en",
			msg:            "How do I take the subway from airport?",
			wantPlaybook:   "korea_transit_guide",
			wantSubstrings: []string{"T-money", "AREX", "1330"},
			wantSeverity:   "low",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := EvaluatePlaybook(tc.msg, tc.category, tc.lang, tc.order)
			if res.PlaybookID != tc.wantPlaybook {
				t.Fatalf("playbook = %s, want %s", res.PlaybookID, tc.wantPlaybook)
			}
			if res.Severity != tc.wantSeverity {
				t.Fatalf("severity = %s, want %s", res.Severity, tc.wantSeverity)
			}
			if res.RecommendEscalate != tc.wantEscalate {
				t.Fatalf("recommendEscalate = %v, want %v", res.RecommendEscalate, tc.wantEscalate)
			}
			for _, sub := range tc.wantSubstrings {
				if !strings.Contains(strings.ToLower(res.Reply), strings.ToLower(sub)) {
					t.Errorf("reply missing %q: %s", sub, res.Reply)
				}
			}
		})
	}
}

func TestConciergeSessionMessagesOllamaFallbackAndHMACEscalation(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	svc, mux, ids := newTestServiceHarness(t, now)
	store := newMemConciergeStore(func() time.Time { return now })
	svc.SetConciergeStore(store)

	// Attach non-PII order status lookup.
	svc.EnableOrderStatusLookup(func(_ context.Context, saleID, orderRef, _ string) (*OrderStatusSnapshot, error) {
		return &OrderStatusSnapshot{
			SaleID:      saleID,
			OrderRef:    orderRef,
			EscrowState: "locked",
		}, nil
	})

	// Mock local Ollama that omits 112/119/1330 on emergency -> safety guard must keep them!
	ollamaOnline := true
	var lastOllamaPrompt string
	ranker, err := OpenLocalRanker("http://127.0.0.1:11434/api/generate", "gemma3:12b")
	if err != nil {
		t.Fatal(err)
	}
	ranker.client.Transport = handlerRoundTripper{handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ollamaOnline {
			w.WriteHeader(503)
			return
		}
		var cmd map[string]any
		_ = json.NewDecoder(r.Body).Decode(&cmd)
		lastOllamaPrompt, _ = cmd["prompt"].(string)
		reply(w, 200, map[string]any{
			"response": `{"reply":"Stay calm, help is on the way."}`,
			"done":     true,
		})
	})}
	svc.EnableLocalRanker(ranker)

	// Mock P05 /v2/internal/support/escalate server with strict HMAC-SHA256 verification.
	hmacSecret := []byte("super-secret-32-byte-p09-p05-key")
	p05Online := true
	p05TicketID := "99999999-9999-4999-8999-999999999999"
	var (
		receivedPayload EscalationPayload
		receivedSigOK   bool
		receivedPath    string
	)
	mockP05Handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		if !p05Online {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		body, _ := io.ReadAll(r.Body)
		ts := r.Header.Get("X-NU54-Timestamp")
		sig := r.Header.Get("X-NU54-Signature")
		if !VerifyEscalationSignature(hmacSecret, ts, body, sig) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		// Ensure tampered body fails verification.
		if VerifyEscalationSignature(hmacSecret, ts, append(body, 'x'), sig) {
			t.Error("tampered escalation body verified")
		}
		receivedSigOK = true
		if err := json.Unmarshal(body, &receivedPayload); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reply(w, http.StatusCreated, map[string]string{"ticketId": p05TicketID, "status": "open"})
	})
	if err := svc.EnableSupportEscalation("http://127.0.0.1:8085/v2/internal/support/escalate", hmacSecret, &http.Client{
		Transport: handlerRoundTripper{handler: mockP05Handler},
	}); err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	// Without concierge consent -> 404.
	sessionID := "aaaaaaaa-1111-4111-8111-aaaaaaaaaaaa"
	saleID := "bbbbbbbb-2222-4222-8222-bbbbbbbbbbbb"
	branchID := "cccccccc-3333-4333-8333-cccccccccccc"
	createReq := map[string]any{
		"id":              sessionID,
		"consentRevision": 1,
		"title":           "Kiosk double scan help",
		"category":        "payment",
		"preferredLang":   "en",
		"linkedSaleId":    saleID,
		"linkedBranchId":  branchID,
		"linkedPlaceId":   "seoul-galbi",
		"linkedOrderRef":  "ORD-2026-001",
	}
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/sessions", createReq); rec.Code != 404 {
		t.Fatalf("expected 404 without concierge consent, got %d", rec.Code)
	}

	// Grant consent rev 1 -> create session succeeds.
	store.SetConsent(ids[0].subject, 1)
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/sessions", createReq); rec.Code != 200 {
		t.Fatalf("create session failed: %d %s", rec.Code, rec.Body.String())
	}

	// Send emergency message containing PII (passport + wallet address) -> scrubbed before Ollama, and 112/119/1330 preserved!
	msgRec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/messages", map[string]any{
		"sessionId":       sessionID,
		"consentRevision": 1,
		"body":            "Emergency! My passport M98765432 was stolen near 0x5987011531B99084b1ff099Be55fC53833bF704b",
	})
	if msgRec.Code != 200 {
		t.Fatalf("send message failed: %d %s", msgRec.Code, msgRec.Body.String())
	}
	if strings.Contains(lastOllamaPrompt, "M98765432") || strings.Contains(lastOllamaPrompt, "0x5987011531B99084b1ff099Be55fC53833bF704b") {
		t.Fatalf("PII leaked to Ollama prompt: %s", lastOllamaPrompt)
	}
	if !strings.Contains(msgRec.Body.String(), "112") || !strings.Contains(msgRec.Body.String(), "119") || !strings.Contains(msgRec.Body.String(), "1330") {
		t.Fatalf("emergency numbers missing from response: %s", msgRec.Body.String())
	}

	// Ollama offline -> instant deterministic fallback on kiosk/payment message with zero error!
	ollamaOnline = false
	kioskRec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/messages", map[string]any{
		"sessionId":       sessionID,
		"consentRevision": 1,
		"body":            "Kiosk got stuck and scanned twice!",
	})
	if kioskRec.Code != 200 || !strings.Contains(kioskRec.Body.String(), `"provider":"deterministic_playbook"`) ||
		!strings.Contains(kioskRec.Body.String(), "OrderEscrow") || !strings.Contains(kioskRec.Body.String(), "locked") {
		t.Fatalf("deterministic fallback failed: %d %s", kioskRec.Code, kioskRec.Body.String())
	}

	// GET session returns all 4 ordered messages for subject 0, and 404 for subject 1.
	getRec := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/concierge/sessions/"+sessionID, nil)
	if getRec.Code != 200 {
		t.Fatalf("get session failed: %d %s", getRec.Code, getRec.Body.String())
	}
	var sessionView struct {
		Session  ConciergeSession   `json:"session"`
		Messages []ConciergeMessage `json:"messages"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &sessionView); err != nil || len(sessionView.Messages) != 4 {
		t.Fatalf("expected 4 messages, got %d err=%v", len(sessionView.Messages), err)
	}
	if foreign := doAuthRequest(t, mux, &ids[1], http.MethodGet, "/v1/private/concierge/sessions/"+sessionID, nil); foreign.Code != 404 {
		t.Fatalf("foreign subject read concierge session: %d", foreign.Code)
	}

	// Escalate while P05 is temporarily down -> queued in outbox as "failed", NO "error" key in JSON response!
	p05Online = false
	outboxID := "dddddddd-4444-4444-8444-dddddddddddd"
	escDown := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/escalate", map[string]any{
		"sessionId":       sessionID,
		"escalationId":    outboxID,
		"consentRevision": 1,
		"category":        "payment",
		"severity":        "high",
		"reason":          "Kiosk froze for email bob@example.com",
	})
	if escDown.Code != 200 || !strings.Contains(escDown.Body.String(), `"dispatchState":"failed"`) {
		t.Fatalf("expected queued failed escalation, got %d %s", escDown.Code, escDown.Body.String())
	}
	var rawMap map[string]any
	if err := json.Unmarshal(escDown.Body.Bytes(), &rawMap); err != nil {
		t.Fatal(err)
	}
	if _, hasErrKey := rawMap["error"]; hasErrKey {
		t.Fatalf("200 OK escalation response must not include top-level 'error' key: %s", escDown.Body.String())
	}

	// P05 recovers -> advance clock past retry backoff & run outbox dispatcher!
	p05Online = true
	now = now.Add(time.Minute)
	sent, err := svc.DispatchPendingEscalations(context.Background(), 10)
	if err != nil || sent != 1 {
		t.Fatalf("expected 1 outbox escalation dispatched, got sent=%d err=%v", sent, err)
	}
	if !receivedSigOK || receivedPath != "/v2/internal/support/escalate" {
		t.Fatalf("P05 HMAC escalation verification failed: sigOK=%v path=%s", receivedSigOK, receivedPath)
	}
	if receivedPayload.SourceProduct != "p09" || receivedPayload.P09EscalationRef != outboxID ||
		receivedPayload.Category != "escrow_dispute" || receivedPayload.SaleID != saleID {
		t.Fatalf("unexpected P05 payload: %+v", receivedPayload)
	}
	if receivedPayload.SubjectAlias == ids[0].subject || !strings.HasPrefix(receivedPayload.SubjectAlias, "trv_") {
		t.Fatalf("raw subject leaked or alias invalid: %s", receivedPayload.SubjectAlias)
	}
	if strings.Contains(receivedPayload.Summary, "bob@example.com") {
		t.Fatalf("email PII leaked into P05 escalation summary: %s", receivedPayload.Summary)
	}

	// Session now reflects persisted P05 ticketId!
	afterRec := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/concierge/sessions/"+sessionID, nil)
	if !strings.Contains(afterRec.Body.String(), p05TicketID) {
		t.Fatalf("expected P05 ticketId persisted on session: %s", afterRec.Body.String())
	}

	// Consent withdrawal immediately hides session.
	store.SetConsent(ids[0].subject, 0)
	if gone := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/concierge/sessions/"+sessionID, nil); gone.Code != 404 {
		t.Fatalf("withdrawn concierge session remained accessible: %d", gone.Code)
	}
}
