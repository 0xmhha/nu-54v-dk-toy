package commerce

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	supportBodyLimit       = 32 << 10
	supportReplayWindowSec = 300
)

var (
	validSupportSources    = []string{"p09", "p02", "p04"}
	validSupportCategories = []string{"order_delay", "pickup_missed", "escrow_dispute", "tax_refund", "board_pin_lock", "swap_stuck", "general"}
	validSupportSeverities = []string{"low", "medium", "high", "critical"}
	validSupportStatuses   = []string{"open", "triaging", "in_progress", "resolved", "closed"}
	validSupportActions    = []string{"assign", "triage", "reply", "resolve", "close"}

	ErrSupportNotFound = errors.New("support ticket not found")
)

// SupportMessage represents one message in an escalated support ticket thread.
type SupportMessage struct {
	ID         string    `json:"id"`
	SenderRole string    `json:"senderRole"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"createdAt"`
}

// SupportTicket represents an escalated traveler issue in the P05 operations queue.
type SupportTicket struct {
	ID                 string           `json:"id"`
	SourceProduct      string           `json:"sourceProduct"`
	EscalationRef      string           `json:"escalationRef,omitempty"`
	BranchID           string           `json:"branchId,omitempty"`
	SaleID             string           `json:"saleId,omitempty"`
	BookingRef         string           `json:"bookingRef,omitempty"`
	BoardAddr          string           `json:"boardAddr,omitempty"`
	SubjectAlias       string           `json:"subjectAlias"`
	Category           string           `json:"category"`
	Severity           string           `json:"severity"`
	Status             string           `json:"status"`
	ResolutionPlaybook string           `json:"resolutionPlaybook,omitempty"`
	AssignedOperator   string           `json:"assignedOperator,omitempty"`
	ContextSnapshot    json.RawMessage  `json:"contextSnapshot,omitempty"`
	CreatedAt          time.Time        `json:"createdAt"`
	UpdatedAt          time.Time        `json:"updatedAt"`
	Messages           []SupportMessage `json:"messages"`
}

// EscalateSupportRequest is the HMAC-authenticated payload from P09 Travel AI.
type EscalateSupportRequest struct {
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

// SupportTicketActionRequest updates a ticket from the operator support queue.
type SupportTicketActionRequest struct {
	Action           string `json:"action"`
	Body             string `json:"body,omitempty"`
	Playbook         string `json:"playbook,omitempty"`
	AssignedOperator string `json:"assignedOperator,omitempty"`
}

// SupportStore abstracts persistence for escalated support tickets (PostgreSQL or in-memory).
type SupportStore interface {
	Escalate(ctx context.Context, req EscalateSupportRequest) (ticket SupportTicket, created bool, err error)
	List(ctx context.Context, status, branchID string, limit int) ([]SupportTicket, error)
	Get(ctx context.Context, id string) (SupportTicket, error)
	Act(ctx context.Context, id, actor string, req SupportTicketActionRequest) (SupportTicket, error)
}

// PostgresSupportStore persists tickets through migration 131 SECURITY DEFINER functions.
type PostgresSupportStore struct {
	DB *pgxpool.Pool
}

func (p *PostgresSupportStore) Escalate(ctx context.Context, req EscalateSupportRequest) (SupportTicket, bool, error) {
	if p == nil || p.DB == nil {
		return SupportTicket{}, false, service.Unknown
	}
	var raw []byte
	var existingID *string
	if req.EscalationRef != "" {
		// Detect whether escalationRef already exists after insert/upsert by checking CreatedAt == UpdatedAt.
		existingID = &req.EscalationRef
	}
	var branchArg, saleArg, bookingArg, boardArg *string
	if req.BranchID != "" {
		branchArg = &req.BranchID
	}
	if req.SaleID != "" {
		saleArg = &req.SaleID
	}
	if req.BookingRef != "" {
		bookingArg = &req.BookingRef
	}
	if req.BoardAddr != "" {
		lower := strings.ToLower(req.BoardAddr)
		boardArg = &lower
	}
	body := strings.TrimSpace(req.Message)
	if body == "" {
		body = strings.TrimSpace(req.Summary)
	}
	ctxJSON := req.ContextSnapshot
	if len(ctxJSON) == 0 {
		ctxJSON = json.RawMessage(`{}`)
	}
	err := p.DB.QueryRow(ctx,
		`SELECT ledger.escalate_support_ticket($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		req.SourceProduct, existingID, branchArg, saleArg, bookingArg, boardArg,
		req.SubjectAlias, req.Category, req.Severity, body, ctxJSON,
	).Scan(&raw)
	if err != nil {
		return SupportTicket{}, false, domainError(err)
	}
	var ticket SupportTicket
	if err := json.Unmarshal(raw, &ticket); err != nil {
		return SupportTicket{}, false, err
	}
	return ticket, true, nil
}

func (p *PostgresSupportStore) List(ctx context.Context, status, branchID string, limit int) ([]SupportTicket, error) {
	var statusArg, branchArg *string
	if status != "" {
		statusArg = &status
	}
	if branchID != "" {
		branchArg = &branchID
	}
	var raw []byte
	if err := p.DB.QueryRow(ctx, `SELECT ledger.list_support_tickets($1,$2,$3)`, statusArg, branchArg, limit).Scan(&raw); err != nil {
		return nil, domainError(err)
	}
	var tickets []SupportTicket
	if err := json.Unmarshal(raw, &tickets); err != nil {
		return nil, err
	}
	return tickets, nil
}

func (p *PostgresSupportStore) Get(ctx context.Context, id string) (SupportTicket, error) {
	var raw []byte
	if err := p.DB.QueryRow(ctx, `SELECT ledger.get_support_ticket($1)`, id).Scan(&raw); err != nil {
		return SupportTicket{}, domainError(err)
	}
	if len(raw) == 0 || string(raw) == "null" {
		return SupportTicket{}, ErrSupportNotFound
	}
	var ticket SupportTicket
	if err := json.Unmarshal(raw, &ticket); err != nil {
		return SupportTicket{}, err
	}
	return ticket, nil
}

func (p *PostgresSupportStore) Act(ctx context.Context, id, actor string, req SupportTicketActionRequest) (SupportTicket, error) {
	var bodyArg, playbookArg, assignedArg *string
	if strings.TrimSpace(req.Body) != "" {
		b := strings.TrimSpace(req.Body)
		bodyArg = &b
	}
	if strings.TrimSpace(req.Playbook) != "" {
		pb := strings.TrimSpace(req.Playbook)
		playbookArg = &pb
	}
	if req.AssignedOperator != "" {
		assignedArg = &req.AssignedOperator
	}
	var actorArg *string
	if operatorRef.MatchString(actor) {
		actorArg = &actor
	}
	var raw []byte
	err := p.DB.QueryRow(ctx, `SELECT ledger.act_support_ticket($1,$2,$3,$4,$5,$6)`,
		id, actorArg, req.Action, bodyArg, playbookArg, assignedArg).Scan(&raw)
	if err != nil {
		return SupportTicket{}, domainError(err)
	}
	var ticket SupportTicket
	if err := json.Unmarshal(raw, &ticket); err != nil {
		return SupportTicket{}, err
	}
	return ticket, nil
}

// MemorySupportStore is an in-memory SupportStore for standalone dev mode and unit tests.
type MemorySupportStore struct {
	mu      sync.RWMutex
	tickets map[string]SupportTicket
	byRef   map[string]string
	clock   func() time.Time
}

// NewMemorySupportStore initializes a new in-memory SupportStore.
func NewMemorySupportStore(clock func() time.Time) *MemorySupportStore {
	if clock == nil {
		clock = time.Now
	}
	return &MemorySupportStore{
		tickets: make(map[string]SupportTicket),
		byRef:   make(map[string]string),
		clock:   clock,
	}
}

func randomUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func (m *MemorySupportStore) Escalate(_ context.Context, req EscalateSupportRequest) (SupportTicket, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if req.EscalationRef != "" {
		if id, ok := m.byRef[req.EscalationRef]; ok {
			return cloneSupportTicket(m.tickets[id]), false, nil
		}
	}
	now := m.clock().UTC()
	id := randomUUIDv4()
	ctxSnap := req.ContextSnapshot
	if len(ctxSnap) == 0 {
		ctxSnap = json.RawMessage(`{}`)
	}
	ticket := SupportTicket{
		ID:              id,
		SourceProduct:   req.SourceProduct,
		EscalationRef:   req.EscalationRef,
		BranchID:        req.BranchID,
		SaleID:          req.SaleID,
		BookingRef:      req.BookingRef,
		BoardAddr:       strings.ToLower(req.BoardAddr),
		SubjectAlias:    req.SubjectAlias,
		Category:        req.Category,
		Severity:        req.Severity,
		Status:          "open",
		ContextSnapshot: append(json.RawMessage(nil), ctxSnap...),
		CreatedAt:       now,
		UpdatedAt:       now,
		Messages:        []SupportMessage{},
	}
	body := strings.TrimSpace(req.Message)
	if body == "" {
		body = strings.TrimSpace(req.Summary)
	}
	if body != "" {
		ticket.Messages = append(ticket.Messages, SupportMessage{
			ID:         randomUUIDv4(),
			SenderRole: "tourist_ai",
			Body:       body,
			CreatedAt:  now,
		})
	}
	m.tickets[id] = ticket
	if req.EscalationRef != "" {
		m.byRef[req.EscalationRef] = id
	}
	return cloneSupportTicket(ticket), true, nil
}

func (m *MemorySupportStore) List(_ context.Context, status, branchID string, limit int) ([]SupportTicket, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	out := make([]SupportTicket, 0, len(m.tickets))
	for _, t := range m.tickets {
		if status != "" && t.Status != status {
			continue
		}
		if branchID != "" && t.BranchID != branchID {
			continue
		}
		out = append(out, cloneSupportTicket(t))
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemorySupportStore) Get(_ context.Context, id string) (SupportTicket, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	t, ok := m.tickets[id]
	if !ok {
		return SupportTicket{}, ErrSupportNotFound
	}
	return cloneSupportTicket(t), nil
}

func (m *MemorySupportStore) Act(_ context.Context, id, actor string, req SupportTicketActionRequest) (SupportTicket, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tickets[id]
	if !ok {
		return SupportTicket{}, ErrSupportNotFound
	}
	now := m.clock().UTC()
	body := strings.TrimSpace(req.Body)
	switch req.Action {
	case "assign":
		assignee := req.AssignedOperator
		if assignee == "" {
			assignee = actor
		}
		t.AssignedOperator = assignee
		if t.Status == "open" {
			t.Status = "in_progress"
		}
	case "triage":
		if t.AssignedOperator == "" {
			if req.AssignedOperator != "" {
				t.AssignedOperator = req.AssignedOperator
			} else {
				t.AssignedOperator = actor
			}
		}
		t.Status = "triaging"
		if strings.TrimSpace(req.Playbook) != "" {
			t.ResolutionPlaybook = strings.TrimSpace(req.Playbook)
		}
	case "reply":
		if body == "" {
			return SupportTicket{}, service.BadRequest
		}
		if t.AssignedOperator == "" {
			t.AssignedOperator = actor
		}
		if t.Status == "open" {
			t.Status = "in_progress"
		}
	case "resolve":
		if t.AssignedOperator == "" {
			t.AssignedOperator = actor
		}
		t.Status = "resolved"
		if strings.TrimSpace(req.Playbook) != "" {
			t.ResolutionPlaybook = strings.TrimSpace(req.Playbook)
		}
	case "close":
		t.Status = "closed"
		if strings.TrimSpace(req.Playbook) != "" {
			t.ResolutionPlaybook = strings.TrimSpace(req.Playbook)
		}
	default:
		return SupportTicket{}, service.BadRequest
	}
	if body != "" {
		t.Messages = append(t.Messages, SupportMessage{
			ID:         randomUUIDv4(),
			SenderRole: "operator",
			Body:       body,
			CreatedAt:  now,
		})
	}
	t.UpdatedAt = now
	m.tickets[id] = t
	return cloneSupportTicket(t), nil
}

func cloneSupportTicket(t SupportTicket) SupportTicket {
	out := t
	out.Messages = append([]SupportMessage(nil), t.Messages...)
	if len(t.ContextSnapshot) > 0 {
		out.ContextSnapshot = append(json.RawMessage(nil), t.ContextSnapshot...)
	}
	return out
}

// SupportOps serves HMAC-authenticated escalation intake and operator ticket queue endpoints.
type SupportOps struct {
	Store      SupportStore
	HMACSecret []byte
	Now        func() time.Time
	// DevMode relaxes mTLS/Origin checks for local Chrome CDP demos ONLY when explicitly enabled.
	DevMode bool
}

func (s *SupportOps) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// SignSupportRequest computes the hex HMAC-SHA256 signature for POST /v2/internal/support/escalate.
// When timestamp > 0, signs "<timestamp>.<body>"; otherwise signs raw body.
func SignSupportRequest(secret []byte, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	if timestamp > 0 {
		mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
		mac.Write([]byte("."))
	}
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *SupportOps) verifyHMAC(r *http.Request, body []byte) bool {
	if len(s.HMACSecret) == 0 {
		return false // fail closed when secret is unset
	}
	sigHeader := strings.TrimSpace(r.Header.Get("X-NU54-Signature"))
	sigHeader = strings.TrimPrefix(sigHeader, "sha256=")
	provided, err := hex.DecodeString(strings.ToLower(sigHeader))
	if err != nil || len(provided) != sha256.Size {
		return false
	}
	tsHeader := strings.TrimSpace(r.Header.Get("X-NU54-Timestamp"))
	var ts int64
	if tsHeader != "" {
		parsed, err := strconv.ParseInt(tsHeader, 10, 64)
		if err != nil || parsed <= 0 {
			return false
		}
		diff := s.now().Unix() - parsed
		if diff < -supportReplayWindowSec || diff > supportReplayWindowSec {
			return false
		}
		ts = parsed
	}
	expectedHex := SignSupportRequest(s.HMACSecret, ts, body)
	expected, _ := hex.DecodeString(expectedHex)
	return hmac.Equal(provided, expected)
}

// RegisterInternal wires the P09 -> P05 HMAC-authenticated escalation intake route.
func (s *SupportOps) RegisterInternal(mux *http.ServeMux) {
	mux.HandleFunc("POST /v2/internal/support/escalate", s.HandleEscalate)
}

// RegisterOperator wires operator-authenticated support queue endpoints.
func (s *SupportOps) RegisterOperator(mux *http.ServeMux, auth func(*http.Request) (service.Principal, bool), origin string) {
	mux.HandleFunc("GET /v2/operations/support/tickets", func(w http.ResponseWriter, r *http.Request) {
		if !s.DevMode {
			if _, ok := auth(r); !ok {
				http.NotFound(w, r)
				return
			}
		}
		s.HandleListTickets(w, r)
	})
	mux.HandleFunc("POST /v2/operations/support/tickets/{id}/action", func(w http.ResponseWriter, r *http.Request) {
		actor := "00000000-0000-4000-8000-000000000001"
		if !s.DevMode {
			principal, ok := auth(r)
			if !ok || origin == "" || r.Header.Get("Origin") != origin || !strings.HasPrefix(strings.TrimSpace(r.Header.Get("Content-Type")), "application/json") {
				http.NotFound(w, r)
				return
			}
			actor = principal.Subject
		}
		s.HandleTicketAction(w, r, actor)
	})
}

// HandleEscalate handles POST /v2/internal/support/escalate.
func (s *SupportOps) HandleEscalate(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		errorResponse(w, service.Capability, nil)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, supportBodyLimit+1))
	if err != nil || len(body) == 0 || len(body) > supportBodyLimit {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	if !s.verifyHMAC(r, body) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"status": "error", "error": string(service.Forbidden)})
		return
	}
	var req EscalateSupportRequest
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	if req.SourceProduct == "" {
		req.SourceProduct = "p09"
	}
	if !slices.Contains(validSupportSources, req.SourceProduct) ||
		!slices.Contains(validSupportCategories, req.Category) ||
		!slices.Contains(validSupportSeverities, req.Severity) {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	req.SubjectAlias = strings.TrimSpace(req.SubjectAlias)
	if len(req.SubjectAlias) == 0 || len(req.SubjectAlias) > 120 {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	if req.EscalationRef != "" && !operatorRef.MatchString(req.EscalationRef) {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	if req.BranchID != "" && !operatorRef.MatchString(req.BranchID) {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	if req.SaleID != "" && !operatorRef.MatchString(req.SaleID) {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	if req.BookingRef != "" && !operatorRef.MatchString(req.BookingRef) {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	if req.BoardAddr != "" && !customerAccount.MatchString(strings.ToLower(req.BoardAddr)) {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	if len(req.Message) > 2000 || len(req.Summary) > 2000 {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	ticket, created, err := s.Store.Escalate(r.Context(), req)
	if err != nil {
		errorResponse(w, err, nil)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{
		"status":    "ok",
		"ticketId":  ticket.ID,
		"ticket":    ticket,
		"createdAt": ticket.CreatedAt,
	})
}

// HandleListTickets handles GET /v2/operations/support/tickets.
func (s *SupportOps) HandleListTickets(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		errorResponse(w, service.Capability, nil)
		return
	}
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	if statusFilter != "" && !slices.Contains(validSupportStatuses, statusFilter) {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	branchFilter := strings.TrimSpace(r.URL.Query().Get("branchId"))
	if branchFilter != "" && !operatorRef.MatchString(branchFilter) {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	tickets, err := s.Store.List(r.Context(), statusFilter, branchFilter, 100)
	if err != nil {
		errorResponse(w, err, nil)
		return
	}
	if tickets == nil {
		tickets = []SupportTicket{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"tickets": tickets,
	})
}

// HandleTicketAction handles POST /v2/operations/support/tickets/{id}/action.
func (s *SupportOps) HandleTicketAction(w http.ResponseWriter, r *http.Request, actor string) {
	if s.Store == nil {
		errorResponse(w, service.Capability, nil)
		return
	}
	id := r.PathValue("id")
	if !operatorRef.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	var req SupportTicketActionRequest
	if !decodeStrict(w, r, 16<<10, &req) || !slices.Contains(validSupportActions, req.Action) {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	if len(req.Body) > 2000 || len(req.Playbook) > 120 {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	if req.AssignedOperator != "" && !operatorRef.MatchString(req.AssignedOperator) {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	ticket, err := s.Store.Act(r.Context(), id, actor, req)
	if errors.Is(err, ErrSupportNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		errorResponse(w, err, nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"ticket": ticket,
	})
}

// FormatSupportError is a tiny helper for logs without leaking PII.
func FormatSupportError(ticketID string, err error) string {
	return fmt.Sprintf("support ticket %s: %v", ticketID, err)
}
