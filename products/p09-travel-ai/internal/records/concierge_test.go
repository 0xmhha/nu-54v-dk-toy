package records

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

type memConciergeStore struct {
	mu         sync.Mutex
	consents   map[string]int64
	sessions   map[string]map[string]ConciergeSession
	messages   map[string][]ConciergeMessage
	seenExtIDs map[string]bool
	outbox     map[string]EscalationOutboxItem
	now        func() time.Time
}

func newMemConciergeStore(now func() time.Time) *memConciergeStore {
	return &memConciergeStore{
		consents:   make(map[string]int64),
		sessions:   make(map[string]map[string]ConciergeSession),
		messages:   make(map[string][]ConciergeMessage),
		seenExtIDs: make(map[string]bool),
		outbox:     make(map[string]EscalationOutboxItem),
		now:        now,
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

func (m *memConciergeStore) OpenEscalatedSessions(_ context.Context, limit int) ([]EscalatedSessionRef, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]EscalatedSessionRef, 0)
	for subject, byID := range m.sessions {
		active := m.consents[subject]
		if active == 0 {
			continue
		}
		for _, sess := range byID {
			if sess.State == "escalated" && sess.EscalationTicketID != "" && sess.ConsentRevision == active {
				out = append(out, EscalatedSessionRef{
					Subject:     subject,
					SessionID:   sess.ID,
					P05TicketID: sess.EscalationTicketID,
				})
				if len(out) >= limit {
					return out, nil
				}
			}
		}
	}
	return out, nil
}

func (m *memConciergeStore) AppendOperatorMessage(_ context.Context, subject, sessionID, externalMessageID, body string, createdAt time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	active := m.consents[subject]
	sess, ok := m.sessions[subject][sessionID]
	if !ok || active == 0 || sess.ConsentRevision != active {
		return false, nil
	}
	dedupKey := subject + ":" + sessionID + ":" + externalMessageID
	if m.seenExtIDs[dedupKey] {
		return false, nil
	}
	m.seenExtIDs[dedupKey] = true
	msgKey := subject + ":" + sessionID
	msg := ConciergeMessage{
		Seq:       len(m.messages[msgKey]) + 1,
		Role:      "operator",
		Body:      body,
		CreatedAt: createdAt.UTC(),
	}
	m.messages[msgKey] = append(m.messages[msgKey], msg)
	sess.LastMessageAt = msg.CreatedAt
	m.sessions[subject][sessionID] = sess
	return true, nil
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
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&receivedPayload); err != nil {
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
	if kioskRec.Code != 200 || !strings.Contains(kioskRec.Body.String(), `"provider":"playbook_fallback"`) ||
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
	if receivedPayload.SourceProduct != "p09" || receivedPayload.EscalationRef != outboxID ||
		receivedPayload.Category != "escrow_dispute" || receivedPayload.SaleID != saleID ||
		receivedPayload.ContextSnapshot.SessionID != sessionID || receivedPayload.ContextSnapshot.OrderRef != "ORD-2026-001" {
		t.Fatalf("unexpected P05 payload: %+v", receivedPayload)
	}
	if receivedPayload.SubjectAlias == ids[0].subject || !strings.HasPrefix(receivedPayload.SubjectAlias, "trv_") {
		t.Fatalf("raw subject leaked or alias invalid: %s", receivedPayload.SubjectAlias)
	}
	if strings.Contains(receivedPayload.Summary, "bob@example.com") || strings.Contains(receivedPayload.Message, "bob@example.com") {
		t.Fatalf("email PII leaked into P05 escalation summary/message: %s / %s", receivedPayload.Summary, receivedPayload.Message)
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

func TestScrubPIIThreeDecimalCoordsAndTitleScrubbing(t *testing.T) {
	// 3+ decimal GPS coordinates must be redacted while normal decimal figures remain intact.
	raw := "Meet near 37.579, 126.977 or -33.868,151.209; fare is 3.50 USD and 15,000 KRW; call 112."
	scrubbed := ScrubPII(raw)
	if strings.Contains(scrubbed, "37.579") || strings.Contains(scrubbed, "126.977") ||
		strings.Contains(scrubbed, "-33.868") || strings.Contains(scrubbed, "151.209") {
		t.Fatalf("3-decimal GPS coordinates leaked: %s", scrubbed)
	}
	for _, keep := range []string{"3.50 USD", "15,000 KRW", "112"} {
		if !strings.Contains(scrubbed, keep) {
			t.Fatalf("expected %q preserved, got: %s", keep, scrubbed)
		}
	}

	// Session creation must scrub req.Title before persistence!
	now := time.Now().UTC().Truncate(time.Second)
	svc, mux, ids := newTestServiceHarness(t, now)
	store := newMemConciergeStore(func() time.Time { return now })
	store.SetConsent(ids[0].subject, 1)
	svc.SetConciergeStore(store)

	sessionID := "eeeeeeee-1111-4111-8111-eeeeeeeeeeee"
	rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/sessions", map[string]any{
		"id":              sessionID,
		"consentRevision": 1,
		"title":           "Lost M12345678 near 37.579, 126.977 email alice@example.com",
		"category":        "emergency",
		"preferredLang":   "en",
	})
	if rec.Code != 200 {
		t.Fatalf("create session failed: %d %s", rec.Code, rec.Body.String())
	}
	sess, _, found, err := store.GetSession(context.Background(), ids[0].subject, sessionID)
	if err != nil || !found {
		t.Fatalf("expected persisted session, found=%v err=%v", found, err)
	}
	for _, secret := range []string{"M12345678", "37.579", "126.977", "alice@example.com"} {
		if strings.Contains(sess.Title, secret) {
			t.Fatalf("PII token %q persisted in concierge session title: %s", secret, sess.Title)
		}
	}
	if !strings.Contains(sess.Title, "[REDACTED_PASSPORT]") || !strings.Contains(sess.Title, "[REDACTED_COORDS]") || !strings.Contains(sess.Title, "[REDACTED_EMAIL]") {
		t.Fatalf("expected redaction markers in scrubbed title, got: %s", sess.Title)
	}
}

func TestConciergeHMACCanonicalizationAndSecretLoader(t *testing.T) {
	secret := []byte("dev-nu54-support-hmac-secret")
	ts := "1733200000"
	body := []byte(`{"escalationRef":"11111111-1111-4111-8111-111111111111"}`)

	// Canonical signing MUST match P05 "<ts>.<body>" and MUST NOT match legacy "<ts>\n<body>".
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	wantDot := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	got := SignEscalationPayload(secret, ts, body)
	if got != wantDot {
		t.Fatalf("SignEscalationPayload = %s, want %s (<ts>.<body>)", got, wantDot)
	}
	if !VerifyEscalationSignature(secret, ts, body, got) {
		t.Fatal("valid signature rejected")
	}

	legacyMac := hmac.New(sha256.New, secret)
	legacyMac.Write([]byte(ts + "\n"))
	legacyMac.Write(body)
	legacySig := "sha256=" + hex.EncodeToString(legacyMac.Sum(nil))
	if VerifyEscalationSignature(secret, ts, body, legacySig) {
		t.Fatal("legacy newline-delimited signature must be rejected")
	}
	if VerifyEscalationSignature(secret, "", body, got) || VerifyEscalationSignature(secret, "0", body, got) || VerifyEscalationSignature(secret, "not-a-ts", body, got) {
		t.Fatal("empty/invalid timestamp must be rejected")
	}

	// Empty body (GET reply poller) signs "<ts>.".
	getMac := hmac.New(sha256.New, secret)
	getMac.Write([]byte(ts + "."))
	wantGet := "sha256=" + hex.EncodeToString(getMac.Sum(nil))
	if gotGet := SignEscalationPayload(secret, ts, nil); gotGet != wantGet {
		t.Fatalf("GET signature = %s, want %s", gotGet, wantGet)
	}

	// ParseHMACSecret supports raw UTF-8 and base64: prefix.
	rawKey, err := ParseHMACSecret("  dev-nu54-support-hmac-secret\n")
	if err != nil || string(rawKey) != "dev-nu54-support-hmac-secret" {
		t.Fatalf("ParseHMACSecret raw UTF-8 failed: %q err=%v", string(rawKey), err)
	}
	b32 := bytes.Repeat([]byte{0x42}, 32)
	b64Spec := "base64:" + base64.StdEncoding.EncodeToString(b32)
	decoded, err := ParseHMACSecret(b64Spec)
	if err != nil || !bytes.Equal(decoded, b32) {
		t.Fatalf("ParseHMACSecret base64 failed: len=%d err=%v", len(decoded), err)
	}
	if _, err := ParseHMACSecret("short"); err == nil {
		t.Fatal("expected error for short secret")
	}
	if _, err := ParseHMACSecret("base64:%%%invalid%%%"); err == nil {
		t.Fatal("expected error for invalid base64 secret")
	}

	// LoadHMACSecret supports 0600 files (compatible with LoadKey), rejects 0644 files, and enforces minBytes.
	tmpDir := t.TempDir()
	keyPath := filepath.Join(tmpDir, "hmac.key")
	if err := os.WriteFile(keyPath, []byte(base64.StdEncoding.EncodeToString(b32)), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadHMACSecret(keyPath, 32)
	if err != nil || !bytes.Equal(loaded, b32) {
		t.Fatalf("LoadHMACSecret 0600 file failed: err=%v", err)
	}
	insecurePath := filepath.Join(tmpDir, "world.key")
	if err := os.WriteFile(insecurePath, []byte(base64.StdEncoding.EncodeToString(b32)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadHMACSecret(insecurePath, 32); err == nil {
		t.Fatal("expected error for world-readable 0644 key file")
	}
	if _, err := LoadHMACSecret("dev-nu54-support-hmac-secret", 32); err == nil {
		t.Fatal("expected error when 28-byte dev secret is loaded with 32-byte prod minimum")
	}
	if devLoaded, err := LoadHMACSecret("dev-nu54-support-hmac-secret", 16); err != nil || len(devLoaded) != 28 {
		t.Fatalf("expected 28-byte dev secret allowed with minBytes=16, got len=%d err=%v", len(devLoaded), err)
	}
}

func TestConciergeEscalationP05SchemaDisallowUnknownFieldsAndBookingRef(t *testing.T) {
	// Exact mirror of P05 commerce.EscalateSupportRequest (strict DisallowUnknownFields).
	type p05EscalateSupportRequest struct {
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

	now := time.Now().UTC().Truncate(time.Second)
	svc, mux, ids := newTestServiceHarness(t, now)
	store := newMemConciergeStore(func() time.Time { return now })
	store.SetConsent(ids[0].subject, 1)
	svc.SetConciergeStore(store)

	hmacSecret := []byte("0123456789abcdef0123456789abcdef")
	var captured []p05EscalateSupportRequest
	mockP05 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body []byte
		if r.Body != nil {
			body, _ = io.ReadAll(r.Body)
		}
		if !VerifyEscalationSignature(hmacSecret, r.Header.Get("X-NU54-Timestamp"), body, r.Header.Get("X-NU54-Signature")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req p05EscalateSupportRequest
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			t.Errorf("P05 DisallowUnknownFields rejected P09 payload: %v body=%s", err, string(body))
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if len(req.Message) > 2000 || len(req.Summary) > 2000 {
			t.Errorf("P05 text length exceeded 2000 bytes: msg=%d sum=%d", len(req.Message), len(req.Summary))
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		captured = append(captured, req)
		reply(w, http.StatusCreated, map[string]string{"ticketId": "77777777-7777-4777-8777-777777777777"})
	})
	if err := svc.EnableSupportEscalation("http://127.0.0.1:8090/v2/internal/support/escalate", hmacSecret, &http.Client{
		Transport: handlerRoundTripper{handler: mockP05},
	}); err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	// Case 1: Non-UUID linkedBookingRef must NOT be placed in top-level bookingRef; must move to contextSnapshot.orderRef.
	sess1 := "11111111-aaaa-4aaa-8aaa-111111111111"
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/sessions", map[string]any{
		"id":               sess1,
		"consentRevision":  1,
		"title":            "Late arrival",
		"category":         "booking",
		"linkedBookingRef": "BK-SEOUL-2026-09",
	}); rec.Code != 200 {
		t.Fatalf("create session 1 failed: %d %s", rec.Code, rec.Body.String())
	}
	longKorean := strings.Repeat("예약시간변경요청 ", 120) // > 2000 UTF-8 bytes, < 1000 runes? 9 runes * 100 = 900 runes = 2500+ bytes
	longKorean = truncateRunes(longKorean, 950)
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/escalate", map[string]any{
		"sessionId":       sess1,
		"consentRevision": 1,
		"category":        "booking",
		"reason":          longKorean,
	}); rec.Code != 200 {
		t.Fatalf("escalate session 1 failed: %d %s", rec.Code, rec.Body.String())
	}

	// Case 2: Valid UUID linkedBookingRef stays in top-level bookingRef.
	sess2 := "22222222-bbbb-4bbb-8bbb-222222222222"
	bookingUUID := "33333333-cccc-4ccc-8ccc-333333333333"
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/sessions", map[string]any{
		"id":               sess2,
		"consentRevision":  1,
		"title":            "UUID booking help",
		"category":         "booking",
		"linkedBookingRef": bookingUUID,
	}); rec.Code != 200 {
		t.Fatalf("create session 2 failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/escalate", map[string]any{
		"sessionId":       sess2,
		"consentRevision": 1,
	}); rec.Code != 200 {
		t.Fatalf("escalate session 2 failed: %d %s", rec.Code, rec.Body.String())
	}

	if len(captured) != 2 {
		t.Fatalf("expected 2 escalations captured, got %d", len(captured))
	}
	if captured[0].BookingRef != "" {
		t.Fatalf("non-UUID bookingRef must not be sent at top level: %q", captured[0].BookingRef)
	}
	var snap1 EscalationContextSnapshot
	if err := json.Unmarshal(captured[0].ContextSnapshot, &snap1); err != nil || snap1.OrderRef != "BK-SEOUL-2026-09" {
		t.Fatalf("expected non-UUID bookingRef in contextSnapshot.orderRef, got %+v err=%v", snap1, err)
	}
	if captured[1].BookingRef != bookingUUID {
		t.Fatalf("valid UUID bookingRef = %q, want %q", captured[1].BookingRef, bookingUUID)
	}
}

func TestOperatorReplySyncIdempotency(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	svc, mux, ids := newTestServiceHarness(t, now)
	store := newMemConciergeStore(func() time.Time { return now })
	store.SetConsent(ids[0].subject, 1)
	svc.SetConciergeStore(store)

	hmacSecret := []byte("0123456789abcdef0123456789abcdef")
	ticketID := "99999999-9999-4999-8999-999999999991"

	var p05Mu sync.Mutex
	p05Messages := []OperatorReplyMessage{
		{ID: "msg-ai-1", SenderRole: "tourist_ai", Body: "Initial escalation", CreatedAt: now},
		{ID: "msg-op-1", SenderRole: "operator", Body: "Hello! We checked your escrow hold and confirmed auto-refund.", CreatedAt: now.Add(time.Minute)},
		{ID: "msg-sys-1", SenderRole: "system", Body: "Ticket assigned to Seoul desk.", CreatedAt: now.Add(2 * time.Minute)},
	}
	var pollCount int
	mockP05 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body []byte
		if r.Body != nil {
			body, _ = io.ReadAll(r.Body)
		}
		if !VerifyEscalationSignature(hmacSecret, r.Header.Get("X-NU54-Timestamp"), body, r.Header.Get("X-NU54-Signature")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/v2/internal/support/escalate" {
			reply(w, http.StatusCreated, map[string]string{"ticketId": ticketID, "status": "open"})
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v2/internal/support/tickets/"+ticketID+"/messages" {
			p05Mu.Lock()
			pollCount++
			msgs := append([]OperatorReplyMessage(nil), p05Messages...)
			p05Mu.Unlock()
			reply(w, http.StatusOK, TicketMessagesResponse{
				TicketID: ticketID,
				Status:   "in_progress",
				Messages: msgs,
			})
			return
		}
		http.NotFound(w, r)
	})
	if err := svc.EnableSupportEscalation("http://127.0.0.1:8090/v2/internal/support/escalate", hmacSecret, &http.Client{
		Transport: handlerRoundTripper{handler: mockP05},
	}); err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	sessionID := "44444444-4444-4444-8444-444444444444"
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/sessions", map[string]any{
		"id": sessionID, "consentRevision": 1, "title": "Escrow refund check", "category": "payment",
	}); rec.Code != 200 {
		t.Fatalf("create session failed: %d", rec.Code)
	}
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/escalate", map[string]any{
		"sessionId": sessionID, "consentRevision": 1, "reason": "Check escrow",
	}); rec.Code != 200 {
		t.Fatalf("escalate failed: %d %s", rec.Code, rec.Body.String())
	}

	// First sync imports operator + system messages (2), ignoring tourist_ai.
	n1, err := svc.SyncOperatorReplies(context.Background())
	if err != nil || n1 != 2 {
		t.Fatalf("first SyncOperatorReplies: n=%d err=%v, want 2", n1, err)
	}
	// Second and third syncs must be strict no-ops (0 duplicates).
	n2, err := svc.SyncOperatorReplies(context.Background())
	if err != nil || n2 != 0 {
		t.Fatalf("second SyncOperatorReplies must be idempotent: n=%d err=%v", n2, err)
	}
	// Add a new operator reply on P05 -> next sync appends exactly 1 message.
	p05Mu.Lock()
	p05Messages = append(p05Messages, OperatorReplyMessage{
		ID: "msg-op-2", SenderRole: "operator", Body: "Refund completed!", CreatedAt: now.Add(3 * time.Minute),
	})
	p05Mu.Unlock()
	n3, err := svc.SyncOperatorReplies(context.Background())
	if err != nil || n3 != 1 {
		t.Fatalf("third SyncOperatorReplies: n=%d err=%v, want 1", n3, err)
	}

	// Verify GET session contains the 3 operator messages in order and zero tourist_ai echoes.
	getRec := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/concierge/sessions/"+sessionID, nil)
	if getRec.Code != 200 {
		t.Fatalf("get session failed: %d", getRec.Code)
	}
	var view struct {
		Session  ConciergeSession   `json:"session"`
		Messages []ConciergeMessage `json:"messages"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Messages) != 3 {
		t.Fatalf("expected 3 synced operator messages, got %d: %+v", len(view.Messages), view.Messages)
	}
	for _, m := range view.Messages {
		if m.Role != "operator" {
			t.Fatalf("expected role='operator', got %q", m.Role)
		}
	}
	if pollCount != 3 {
		t.Fatalf("expected 3 polls to P05 messages endpoint, got %d", pollCount)
	}

	// Withdrawing concierge consent stops syncing replies for that subject.
	store.SetConsent(ids[0].subject, 0)
	p05Mu.Lock()
	p05Messages = append(p05Messages, OperatorReplyMessage{
		ID: "msg-op-3", SenderRole: "operator", Body: "Post-withdrawal", CreatedAt: now.Add(4 * time.Minute),
	})
	p05Mu.Unlock()
	n4, err := svc.SyncOperatorReplies(context.Background())
	if err != nil || n4 != 0 {
		t.Fatalf("expected 0 replies synced after consent withdrawal, got n=%d err=%v", n4, err)
	}
}

func TestScrubPIIHardenedPatternsAndNegatives(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		want     string
		noLeaks  []string
		preserve []string
	}{
		{
			name:     "unhyphenated_intl_and_kr_phones",
			input:    "Call +821012345678 or +14155551234 or 021234567 or 0212345678 or 07012345678 or 01012345678 or (415) 555-1234",
			want:     "[REDACTED_PHONE]",
			noLeaks:  []string{"+821012345678", "+14155551234", "021234567", "0212345678", "07012345678", "01012345678", "555-1234"},
			preserve: nil,
		},
		{
			name:    "nextgen_and_lowercase_passports",
			input:   "Passports: M123A4567, m12345678, AB123456, K1234567A, s123b4567",
			want:    "[REDACTED_PASSPORT]",
			noLeaks: []string{"M123A4567", "m12345678", "AB123456", "K1234567A", "s123b4567"},
		},
		{
			name:    "korean_rrn_variants",
			input:   "RRNs 900101-1234567 and 9001011234567 and 950505/2234567 and 020304.3123456",
			want:    "[REDACTED_RRN]",
			noLeaks: []string{"900101-1234567", "9001011234567", "950505/2234567", "020304.3123456"},
		},
		{
			name:    "bare_64_hex_secret_distinct_from_0x_hex",
			input:   "secret deadbeef0123456789abcdef0123456789abcdef0123456789abcdef01234567 and hex 0xdeadbeef0123456789abcdef0123456789abcdef0123456789abcdef01234567",
			want:    "[REDACTED_SECRET]",
			noLeaks: []string{"deadbeef0123456789abcdef"},
		},
		{
			name:    "space_and_label_separated_coordinates",
			input:   "Spot A 37.5665 126.9780; Spot B lat: 37.5665 lng: 126.9780; Spot C latitude=35.1796, longitude=129.0756",
			want:    "[REDACTED_COORDS]",
			noLeaks: []string{"37.5665", "126.9780", "35.1796", "129.0756"},
		},
		{
			name:     "preserve_non_pii_places_prices_uuids_timestamps_emergency",
			input:    "Visit Myeongdong & Gyeongbokgung Palace, Seoul Station Exit 4, flight KE123, order ORD-2026-001, uuid 550e8400-e29b-41d4-a716-446655440000, uuid2 12345678-1234-4123-8123-a12345678901, price 15000 or 15,000 KRW or 3.50 USD, ts 1700000000 and 1800009000, call 112/119/1330, my passport stolen.",
			preserve: []string{"Myeongdong", "Gyeongbokgung Palace", "Seoul Station Exit 4", "KE123", "ORD-2026-001", "550e8400-e29b-41d4-a716-446655440000", "12345678-1234-4123-8123-a12345678901", "15000", "15,000 KRW", "3.50 USD", "1700000000", "1800009000", "112", "119", "1330", "passport stolen"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ScrubPII(tc.input)
			if tc.want != "" && !strings.Contains(got, tc.want) {
				t.Fatalf("expected %q in ScrubPII output, got %q", tc.want, got)
			}
			for _, bad := range tc.noLeaks {
				if strings.Contains(got, bad) {
					t.Fatalf("PII %q leaked in %q", bad, got)
				}
			}
			for _, keep := range tc.preserve {
				if !strings.Contains(got, keep) {
					t.Fatalf("non-PII %q was corrupted/redacted in %q", keep, got)
				}
			}
		})
	}
}

func TestConciergeScrubsPIIBeforeOutboundLLMAndSanitizesDispatchError(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	svc, mux, ids := newTestServiceHarness(t, now)
	store := newMemConciergeStore(func() time.Time { return now })
	store.SetConsent(ids[0].subject, 1)
	svc.SetConciergeStore(store)

	var lastOpenAIBody string
	openAIClient, err := NewOpenAIClient(OpenAIConfig{
		APIKey:  "test-key",
		Model:   "gpt-4o-mini",
		BaseURL: "https://api.openai.com/v1",
		Client: &http.Client{
			Transport: handlerRoundTripper{handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				lastOpenAIBody = string(raw)
				reply(w, http.StatusOK, map[string]any{
					"choices": []map[string]any{
						{"message": map[string]string{"content": `{"reply":"Checked your order safely.","actions":[],"shouldEscalate":false}`}},
					},
				})
			})},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	svc.EnableOpenAI(openAIClient)

	// Simulate P05 transport failing with internal URL/IP/port in error.
	if err := svc.EnableSupportEscalation("https://p05-ops.internal:8443/v2/internal/support/escalate", []byte("super-secret-32-byte-p09-p05-key"), &http.Client{
		Transport: roundTripErr{err: errors.New(`Post "https://p05-ops.internal:8443/v2/internal/support/escalate": dial tcp 10.42.0.9:8443: connect: connection refused`)},
	}); err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	sessionID := "55555555-5555-4555-8555-555555555555"
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/sessions", map[string]any{
		"id": sessionID, "consentRevision": 1, "title": "Payment help", "category": "payment",
	}); rec.Code != 200 {
		t.Fatalf("create session failed: %d", rec.Code)
	}

	piiBody := "My phone +821012345678, RRN 900101-1234567, passport M123A4567, at lat: 37.5665 lng: 126.9780, digest deadbeef0123456789abcdef0123456789abcdef0123456789abcdef01234567"
	msgRec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/messages", map[string]any{
		"sessionId": sessionID, "consentRevision": 1, "body": piiBody,
	})
	if msgRec.Code != 200 {
		t.Fatalf("send message failed: %d %s", msgRec.Code, msgRec.Body.String())
	}
	for _, secret := range []string{"+821012345678", "900101-1234567", "M123A4567", "37.5665", "126.9780", "deadbeef0123456789abcdef"} {
		if strings.Contains(lastOpenAIBody, secret) {
			t.Fatalf("PII %q leaked into outbound OpenAI request: %s", secret, lastOpenAIBody)
		}
	}

	escRec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/escalate", map[string]any{
		"sessionId": sessionID, "consentRevision": 1, "reason": "Dial check",
	})
	if escRec.Code != 200 {
		t.Fatalf("escalate failed: %d %s", escRec.Code, escRec.Body.String())
	}
	var escOut struct {
		DispatchState string `json:"dispatchState"`
		DispatchError string `json:"dispatchError"`
	}
	if err := json.Unmarshal(escRec.Body.Bytes(), &escOut); err != nil {
		t.Fatal(err)
	}
	if escOut.DispatchState != "failed" || escOut.DispatchError != "concierge dispatch unavailable" {
		t.Fatalf("expected sanitized dispatchError, got %+v", escOut)
	}
	for _, leak := range []string{"p05-ops.internal", "8443", "10.42.0.9", "/v2/internal/support"} {
		if strings.Contains(escRec.Body.String(), leak) {
			t.Fatalf("internal P05 endpoint %q leaked in client response: %s", leak, escRec.Body.String())
		}
	}
}

type roundTripErr struct{ err error }

func (r roundTripErr) RoundTrip(*http.Request) (*http.Response, error) { return nil, r.err }
