package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/products/p09-travel-ai/internal/places"
	"github.com/0xmhha/nu-54v-dk-toy/products/p09-travel-ai/internal/records"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	defaultDevListenAddr = "127.0.0.1:8091"
	defaultDevP05URL     = "http://127.0.0.1:8090"
	defaultDevHMACSecret = "dev-nu54-support-hmac-secret"
	devTravelerSubject   = "11111111-1111-4111-8111-111111111111"
	devOpsBranchID       = "00000000-0000-4000-8000-000000000001"
)

var (
	forbiddenDevEnvVars = []string{
		"P09_DATABASE_URL",
		"P09_PRIVATE_DATABASE_URL",
		"P09_APPROVED_CATALOG_DATABASE_URL",
		"DATABASE_URL",
		"P09_VISIT_DATABASE_URL",
		"P09_BENEFIT_DATABASE_URL",
		"P09_RESTORE_DATABASE_URL",
		"P09_RECOVERY_DATABASE_URL",
		"P09_LIVE_ERASURE_GUARD_DATABASE_URL",
	}

	devUUIDPattern = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$`)

	devAllowedPurposes = map[string]bool{
		"location": true, "voice": true, "transcription": true, "recommendation": true,
		"review": true, "challenge": true, "profile": true, "concierge": true,
		"memories": true, "memory_journal": true,
	}

	devAllowedErasureKinds = map[string]bool{
		"review": true, "visit-claim": true, "profile": true,
		"concierge": true, "memory": true, "recap": true,
	}
)

// DevConfig configures loopback-only recordsd --dev mode.
type DevConfig struct {
	ListenAddr        string
	P05URL            string
	HMACKeySpec       string
	HTTPClient        *http.Client
	Clock             func() time.Time
	DispatchInterval  time.Duration
	ReplySyncInterval time.Duration
}

// DevServer wraps the standalone in-memory P09 v3 dev server and its background worker lifecycle.
type DevServer struct {
	Service *records.Service
	Store   *devMemoryStore
	Handler http.Handler
	P05URL  string

	cancelWorkers context.CancelFunc
	workersWG     *sync.WaitGroup
}

// Close stops background workers cleanly and zeroes secrets held by Service.
func (d *DevServer) Close() {
	if d == nil {
		return
	}
	if d.cancelWorkers != nil {
		d.cancelWorkers()
	}
	if d.workersWG != nil {
		d.workersWG.Wait()
	}
	if d.Service != nil {
		d.Service.Close()
	}
}

// validateDevModeConfig fails closed if any production DB DSN env var is set or if addr is non-loopback.
func validateDevModeConfig(listenAddr string) error {
	for _, key := range forbiddenDevEnvVars {
		if strings.TrimSpace(os.Getenv(key)) != "" {
			return fmt.Errorf("refusing to start recordsd --dev: production database env %s must not be set", key)
		}
	}
	return validateLoopbackListenAddr(listenAddr)
}

func validateLoopbackListenAddr(addr string) error {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return errors.New("refusing to start recordsd --dev: listen address is required")
	}
	host, port, err := net.SplitHostPort(trimmed)
	if err != nil || strings.TrimSpace(port) == "" {
		return fmt.Errorf("refusing to start recordsd --dev: invalid listen address %q", addr)
	}
	if host == "" {
		return fmt.Errorf("refusing to start recordsd --dev: non-loopback wildcard bind %q is forbidden", addr)
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("refusing to start recordsd --dev: non-loopback bind host %q is forbidden", host)
	}
	return nil
}

// NewDevServer constructs a fail-closed loopback-only P09 v3 server backed by an in-memory store,
// pre-seeded Seoul tourist catalog, active consents, and live P05 outbox + operator reply workers.
func NewDevServer(ctx context.Context, cfg DevConfig) (*DevServer, error) {
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = defaultDevListenAddr
	}
	if err := validateDevModeConfig(cfg.ListenAddr); err != nil {
		return nil, err
	}
	if cfg.P05URL == "" {
		cfg.P05URL = defaultDevP05URL
	}
	if strings.TrimSpace(cfg.HMACKeySpec) == "" {
		cfg.HMACKeySpec = defaultDevHMACSecret
	}
	clock := cfg.Clock
	if clock == nil {
		clock = time.Now
	}
	now := clock().UTC()

	// Create a deterministic synthetic client cert matching the pre-enrolled dev traveler principal.
	certRaw := []byte("nu54-p09-dev-client-cert-" + devTravelerSubject)
	leaf := &x509.Certificate{
		Raw:       certRaw,
		NotBefore: now.Add(-24 * time.Hour),
		NotAfter:  now.Add(365 * 24 * time.Hour),
	}
	digestBytes := sha256.Sum256(certRaw)
	digest := hex.EncodeToString(digestBytes[:])
	grants := map[string]records.Principal{
		digest: {
			Subject:   devTravelerSubject,
			Role:      "private-user",
			ExpiresAt: now.Add(365 * 24 * time.Hour).Unix(),
		},
	}

	svc, err := records.NewDevService(grants, clock)
	if err != nil {
		return nil, err
	}

	store := newDevMemoryStore(clock)
	store.seedDefaultConsents(devTravelerSubject)

	svc.SetProfileStore(store)
	svc.SetConciergeStore(store)
	svc.SetMemoryStore(store)
	svc.SetRecommendationCheck(store.checkRecommendationConsent)

	catalog := seedSeoulDevCatalog(now)
	svc.EnableCatalog(func(context.Context) (places.Catalog, error) {
		return catalog, nil
	})

	hmacSecret, err := records.LoadHMACSecret(cfg.HMACKeySpec, 16)
	if err != nil {
		svc.Close()
		return nil, err
	}
	escalationEndpoint := strings.TrimRight(strings.TrimSpace(cfg.P05URL), "/") + "/v2/internal/support/escalate"
	err = svc.EnableSupportEscalation(escalationEndpoint, hmacSecret, cfg.HTTPClient)
	clear(hmacSecret)
	if err != nil {
		svc.Close()
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeDevJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"mode":    "dev",
			"service": "p09-recordsd",
			"subject": devTravelerSubject,
			"p05Url":  cfg.P05URL,
		})
	})
	mux.HandleFunc("GET /v1/private/consents", store.handleConsents)
	mux.HandleFunc("POST /v1/private/consents", store.handleConsents)
	mux.HandleFunc("GET /v1/private/erasure", store.handleErasure)
	mux.HandleFunc("POST /v1/private/erasure", store.handleErasure)
	mux.HandleFunc("GET /v1/private/erasure/{id}", store.handleErasure)
	svc.RegisterV3(mux)

	workerCtx, cancelWorkers := context.WithCancel(ctx)
	dispatchInterval := cfg.DispatchInterval
	if dispatchInterval <= 0 {
		dispatchInterval = 1 * time.Second
	}
	replyInterval := cfg.ReplySyncInterval
	if replyInterval <= 0 {
		replyInterval = 1 * time.Second
	}
	wg := startEscalationWorkers(workerCtx, svc, dispatchInterval, replyInterval)

	handler := withDevCORS(withDevLoopbackTLS(mux, leaf))
	return &DevServer{
		Service:       svc,
		Store:         store,
		Handler:       handler,
		P05URL:        cfg.P05URL,
		cancelWorkers: cancelWorkers,
		workersWG:     wg,
	}, nil
}

func serveDevMode(cfg DevConfig) error {
	if err := validateDevModeConfig(cfg.ListenAddr); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ds, err := NewDevServer(ctx, cfg)
	if err != nil {
		return err
	}
	defer ds.Close()

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           ds.Handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("recordsd DEV mode listening on http://%s (p05=%s, subject=%s)",
			cfg.ListenAddr, ds.P05URL, devTravelerSubject)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func withDevLoopbackTLS(next http.Handler, leaf *x509.Certificate) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil && r.URL.Path != "/healthz" {
			cloned := r.Clone(r.Context())
			cloned.TLS = &tls.ConnectionState{
				Version:          tls.VersionTLS13,
				PeerCertificates: []*x509.Certificate{leaf},
				VerifiedChains:   [][]*x509.Certificate{{leaf}},
			}
			next.ServeHTTP(w, cloned)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func withDevCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (strings.HasPrefix(origin, "http://localhost:") ||
			strings.HasPrefix(origin, "http://127.0.0.1:") ||
			strings.HasPrefix(origin, "http://10.0.2.2:")) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeDevJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func devUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func fltPtrDev(v float64) *float64 { return &v }
func strPtrDev(v string) *string   { return &v }

func seedSeoulDevCatalog(now time.Time) places.Catalog {
	updated := now.UTC().Truncate(time.Second)
	allHours := make([]places.OpeningInterval, 0, 7)
	for wd := 0; wd < 7; wd++ {
		allHours = append(allHours, places.OpeningInterval{
			Weekday:  wd,
			Timezone: "Asia/Seoul",
			Opens:    "00:00",
			Closes:   "23:59",
		})
	}
	return places.Catalog{
		Version:     1,
		Provider:    "korea_public_dev",
		Environment: "public",
		UpdatedAt:   updated,
		Places: []places.Place{
			{
				ID:           "nu54-flagship-cafe",
				Region:       "jongno",
				RegionName:   "Jongno-gu, Seoul",
				Category:     "restaurant",
				Name:         "NU54 Seoul Flagship Cafe",
				Address:      "10 Sejong-daero, Jongno-gu, Seoul",
				Latitude:     fltPtrDev(37.5706),
				Longitude:    fltPtrDev(126.9756),
				BranchRef:    devOpsBranchID,
				Capabilities: []string{"booking", "pickup"},
				PlanningCost: strPtrDev("18000"),
				PlanningUnit: strPtrDev("KRW"),
				Opening:      allHours,
				Source:       "operator",
				UpdatedAt:    updated,
			},
			{
				ID:           "seoul-galbi",
				Region:       "jongno",
				RegionName:   "Jongno-gu, Seoul",
				Category:     "restaurant",
				Name:         "Jongno Hanwoo Galbi House",
				Address:      "22 Jongno-1ga, Jongno-gu, Seoul",
				Latitude:     fltPtrDev(37.5718),
				Longitude:    fltPtrDev(126.9772),
				BranchRef:    "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
				Capabilities: []string{"booking", "pickup"},
				PlanningCost: strPtrDev("32000"),
				PlanningUnit: strPtrDev("KRW"),
				Opening:      allHours,
				Source:       "operator",
				UpdatedAt:    updated,
			},
			{
				ID:           "gyeongbokgung",
				Region:       "jongno",
				RegionName:   "Jongno-gu, Seoul",
				Category:     "attraction",
				Name:         "Gyeongbokgung Palace",
				Address:      "161 Sajik-ro, Jongno-gu, Seoul",
				Latitude:     fltPtrDev(37.5796),
				Longitude:    fltPtrDev(126.9770),
				PlanningCost: strPtrDev("3000"),
				PlanningUnit: strPtrDev("KRW"),
				Opening:      allHours,
				Source:       "kto",
				UpdatedAt:    updated,
			},
			{
				ID:           "bukchon-tea",
				Region:       "jongno",
				RegionName:   "Jongno-gu, Seoul",
				Category:     "restaurant",
				Name:         "Bukchon Hanok Tea House",
				Address:      "25 Bukchon-ro, Jongno-gu, Seoul",
				Latitude:     fltPtrDev(37.5826),
				Longitude:    fltPtrDev(126.9830),
				BranchRef:    "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
				Capabilities: []string{"pickup"},
				PlanningCost: strPtrDev("16000"),
				PlanningUnit: strPtrDev("KRW"),
				Opening:      allHours,
				Source:       "operator",
				UpdatedAt:    updated,
			},
			{
				ID:           "myeongdong-kbeauty",
				Region:       "junggu",
				RegionName:   "Jung-gu, Seoul",
				Category:     "restaurant",
				Name:         "Myeongdong K-Beauty & Ginseng Lounge",
				Address:      "42 Myeongdong-gil, Jung-gu, Seoul",
				Latitude:     fltPtrDev(37.5633),
				Longitude:    fltPtrDev(126.9873),
				BranchRef:    "cccccccc-cccc-4ccc-8ccc-cccccccccccc",
				Capabilities: []string{"booking", "pickup"},
				PlanningCost: strPtrDev("45000"),
				PlanningUnit: strPtrDev("KRW"),
				Opening:      allHours,
				Source:       "operator",
				UpdatedAt:    updated,
			},
			{
				ID:           "n-seoul-tower",
				Region:       "yongsan",
				RegionName:   "Yongsan-gu, Seoul",
				Category:     "attraction",
				Name:         "N Seoul Tower Observatory",
				Address:      "105 Namsangongwon-gil, Yongsan-gu, Seoul",
				Latitude:     fltPtrDev(37.5512),
				Longitude:    fltPtrDev(126.9882),
				PlanningCost: strPtrDev("21000"),
				PlanningUnit: strPtrDev("KRW"),
				Opening:      allHours,
				Source:       "kto",
				UpdatedAt:    updated,
			},
			{
				ID:           "hongdae-craft",
				Region:       "mapo",
				RegionName:   "Mapo-gu, Seoul",
				Category:     "restaurant",
				Name:         "Hongdae Indie Kitchen & Roastery",
				Address:      "19 Eoulmadang-ro, Mapo-gu, Seoul",
				Latitude:     fltPtrDev(37.5563),
				Longitude:    fltPtrDev(126.9236),
				BranchRef:    "dddddddd-dddd-4ddd-8ddd-dddddddddddd",
				Capabilities: []string{"pickup"},
				PlanningCost: strPtrDev("24000"),
				PlanningUnit: strPtrDev("KRW"),
				Opening:      allHours,
				Source:       "operator",
				UpdatedAt:    updated,
			},
			{
				ID:           "seongsu-atelier",
				Region:       "seongdong",
				RegionName:   "Seongdong-gu, Seoul",
				Category:     "attraction",
				Name:         "Seongsu Craft Atelier",
				Address:      "88 Yeonmujang-gil, Seongdong-gu, Seoul",
				Latitude:     fltPtrDev(37.5445),
				Longitude:    fltPtrDev(127.0560),
				PlanningCost: strPtrDev("12000"),
				PlanningUnit: strPtrDev("KRW"),
				Opening:      allHours,
				Source:       "kto",
				UpdatedAt:    updated,
			},
		},
	}
}

type devErasureRecord struct {
	ID          string
	Subject     string
	Kind        string
	Object      string
	RequestedAt time.Time
}

// devMemoryStore is a concurrency-safe in-memory implementation of ProfileStore, ConciergeStore,
// MemoryStore, consents, and object erasures strictly for recordsd --dev.
type devMemoryStore struct {
	mu            sync.Mutex
	clock         func() time.Time
	consents      map[string]map[string]records.Receipt // subject -> purpose -> latest receipt
	profiles      map[string]records.TravelerProfile
	sessions      map[string]map[string]records.ConciergeSession
	messages      map[string][]records.ConciergeMessage
	seenExtMsgIDs map[string]bool // subject:sessionID:externalMessageID
	outbox        map[string]records.EscalationOutboxItem
	memories      map[string][]records.TravelMemory
	recaps        map[string]records.TripRecap
	fencedObjects map[string]bool // subject:kind:objectID
	erasures      map[string]devErasureRecord
}

func newDevMemoryStore(clock func() time.Time) *devMemoryStore {
	if clock == nil {
		clock = time.Now
	}
	return &devMemoryStore{
		clock:         clock,
		consents:      make(map[string]map[string]records.Receipt),
		profiles:      make(map[string]records.TravelerProfile),
		sessions:      make(map[string]map[string]records.ConciergeSession),
		messages:      make(map[string][]records.ConciergeMessage),
		seenExtMsgIDs: make(map[string]bool),
		outbox:        make(map[string]records.EscalationOutboxItem),
		memories:      make(map[string][]records.TravelMemory),
		recaps:        make(map[string]records.TripRecap),
		fencedObjects: make(map[string]bool),
		erasures:      make(map[string]devErasureRecord),
	}
}

func (m *devMemoryStore) seedDefaultConsents(subject string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock().UTC()
	if m.consents[subject] == nil {
		m.consents[subject] = make(map[string]records.Receipt)
	}
	for _, purpose := range []string{"profile", "recommendation", "concierge", "memories", "memory_journal", "location"} {
		m.consents[subject][purpose] = records.Receipt{
			Purpose:   purpose,
			Revision:  1,
			Policy:    1,
			Recipient: "p09",
			Accepted:  true,
			Decided:   now,
			Expires:   now.Add(30 * 24 * time.Hour),
			Ref:       devUUIDv4(),
		}
	}
}

func (m *devMemoryStore) activeConsentLocked(subject, purpose string) (int64, time.Time, bool) {
	byPurpose := m.consents[subject]
	if byPurpose == nil {
		return 0, time.Time{}, false
	}
	rec, ok := byPurpose[purpose]
	if !ok || !rec.Accepted || !rec.Expires.After(m.clock().UTC()) {
		return 0, time.Time{}, false
	}
	return rec.Revision, rec.Expires, true
}

func (m *devMemoryStore) isFencedLocked(subject, kind, objectID string) bool {
	return m.fencedObjects[subject+":"+kind+":"+objectID]
}

func (m *devMemoryStore) checkRecommendationConsent(_ context.Context, subject string, revision int64, _ string, until time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	activeRev, expires, ok := m.activeConsentLocked(subject, "recommendation")
	if !ok || activeRev != revision || until.After(expires) {
		return &pgconn.PgError{Code: "42501", Message: "recommendation scope unavailable"}
	}
	return nil
}

// ProfileStore
func (m *devMemoryStore) GetProfile(_ context.Context, subject string) (records.TravelerProfile, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	activeRev, _, ok := m.activeConsentLocked(subject, "profile")
	if !ok || m.isFencedLocked(subject, "profile", subject) {
		return records.TravelerProfile{}, false, nil
	}
	p, exists := m.profiles[subject]
	if !exists || p.ConsentRevision != activeRev {
		return records.TravelerProfile{}, false, nil
	}
	return p, true, nil
}

func (m *devMemoryStore) UpsertProfile(_ *http.Request, actor records.Principal, profile records.TravelerProfile) (records.TravelerProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	activeRev, _, ok := m.activeConsentLocked(actor.Subject, "profile")
	if !ok || activeRev != profile.ConsentRevision || m.isFencedLocked(actor.Subject, "profile", actor.Subject) {
		return records.TravelerProfile{}, &pgconn.PgError{Code: "42501", Message: "profile scope unavailable"}
	}
	profile.UpdatedAt = m.clock().UTC()
	m.profiles[actor.Subject] = profile
	return profile, nil
}

// ConciergeStore
func (m *devMemoryStore) OpenSession(_ *http.Request, actor records.Principal, sess records.ConciergeSession) (records.ConciergeSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	activeRev, _, ok := m.activeConsentLocked(actor.Subject, "concierge")
	if !ok || activeRev != sess.ConsentRevision || m.isFencedLocked(actor.Subject, "concierge", sess.ID) {
		return records.ConciergeSession{}, &pgconn.PgError{Code: "42501", Message: "concierge scope unavailable"}
	}
	if m.sessions[actor.Subject] == nil {
		m.sessions[actor.Subject] = make(map[string]records.ConciergeSession)
	}
	if existing, exists := m.sessions[actor.Subject][sess.ID]; exists {
		return existing, nil
	}
	now := m.clock().UTC()
	sess.State = "active"
	sess.CreatedAt = now
	sess.LastMessageAt = now
	m.sessions[actor.Subject][sess.ID] = sess
	return sess, nil
}

func (m *devMemoryStore) GetSession(_ context.Context, subject, sessionID string) (records.ConciergeSession, []records.ConciergeMessage, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	activeRev, _, ok := m.activeConsentLocked(subject, "concierge")
	if !ok || m.isFencedLocked(subject, "concierge", sessionID) {
		return records.ConciergeSession{}, nil, false, nil
	}
	sess, exists := m.sessions[subject][sessionID]
	if !exists || sess.ConsentRevision != activeRev {
		return records.ConciergeSession{}, nil, false, nil
	}
	msgs := append([]records.ConciergeMessage(nil), m.messages[subject+":"+sessionID]...)
	if msgs == nil {
		msgs = []records.ConciergeMessage{}
	}
	return sess, msgs, true, nil
}

func (m *devMemoryStore) AppendMessage(_ *http.Request, actor records.Principal, sessionID string, consentRev int64, msg records.ConciergeMessage) (records.ConciergeMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	activeRev, _, ok := m.activeConsentLocked(actor.Subject, "concierge")
	sess, exists := m.sessions[actor.Subject][sessionID]
	if !ok || !exists || activeRev != consentRev || sess.ConsentRevision != consentRev || m.isFencedLocked(actor.Subject, "concierge", sessionID) {
		return records.ConciergeMessage{}, &pgconn.PgError{Code: "42501", Message: "concierge scope unavailable"}
	}
	key := actor.Subject + ":" + sessionID
	msg.Seq = len(m.messages[key]) + 1
	msg.CreatedAt = m.clock().UTC()
	m.messages[key] = append(m.messages[key], msg)
	sess.LastMessageAt = msg.CreatedAt
	m.sessions[actor.Subject][sessionID] = sess
	return msg, nil
}

func (m *devMemoryStore) EnqueueEscalation(_ *http.Request, actor records.Principal, sessionID, outboxID string, consentRev int64, category, severity string, snapshot json.RawMessage) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	activeRev, _, ok := m.activeConsentLocked(actor.Subject, "concierge")
	sess, exists := m.sessions[actor.Subject][sessionID]
	if !ok || !exists || activeRev != consentRev || sess.ConsentRevision != consentRev || m.isFencedLocked(actor.Subject, "concierge", sessionID) {
		return "", &pgconn.PgError{Code: "42501", Message: "concierge scope unavailable"}
	}
	if _, already := m.outbox[outboxID]; !already {
		now := m.clock().UTC()
		m.outbox[outboxID] = records.EscalationOutboxItem{
			ID:              outboxID,
			Subject:         actor.Subject,
			SessionID:       sessionID,
			Category:        category,
			Severity:        severity,
			ContextSnapshot: append(json.RawMessage(nil), snapshot...),
			DispatchState:   "pending",
			NextRetryAt:     now,
			CreatedAt:       now,
		}
	}
	sess.State = "escalated"
	sess.Severity = severity
	sess.LastMessageAt = m.clock().UTC()
	m.sessions[actor.Subject][sessionID] = sess
	return outboxID, nil
}

func (m *devMemoryStore) MarkOwnEscalation(_ *http.Request, actor records.Principal, outboxID, ticketID, state string, nextRetry *time.Time, errText string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.outbox[outboxID]
	if !ok || item.Subject != actor.Subject {
		return nil
	}
	return m.markOutboxLocked(outboxID, ticketID, state, nextRetry, errText)
}

func (m *devMemoryStore) PendingEscalations(_ context.Context, limit int) ([]records.EscalationOutboxItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock().UTC()
	out := make([]records.EscalationOutboxItem, 0)
	for _, item := range m.outbox {
		if (item.DispatchState == "pending" || item.DispatchState == "failed") &&
			!item.NextRetryAt.After(now) && item.Attempts < 10 {
			out = append(out, item)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].NextRetryAt.Equal(out[j].NextRetryAt) {
			return out[i].NextRetryAt.Before(out[j].NextRetryAt)
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *devMemoryStore) MarkEscalationWorker(_ context.Context, outboxID, ticketID, state string, nextRetry *time.Time, errText string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.markOutboxLocked(outboxID, ticketID, state, nextRetry, errText)
}

func (m *devMemoryStore) markOutboxLocked(outboxID, ticketID, state string, nextRetry *time.Time, errText string) error {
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

func (m *devMemoryStore) OpenEscalatedSessions(_ context.Context, limit int) ([]records.EscalatedSessionRef, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	refs := make([]records.EscalatedSessionRef, 0)
	for subject, byID := range m.sessions {
		activeRev, _, ok := m.activeConsentLocked(subject, "concierge")
		if !ok {
			continue
		}
		for _, sess := range byID {
			if sess.State == "escalated" && sess.EscalationTicketID != "" &&
				sess.ConsentRevision == activeRev && !m.isFencedLocked(subject, "concierge", sess.ID) {
				refs = append(refs, records.EscalatedSessionRef{
					Subject:     subject,
					SessionID:   sess.ID,
					P05TicketID: sess.EscalationTicketID,
				})
			}
		}
	}
	if len(refs) > limit {
		refs = refs[:limit]
	}
	return refs, nil
}

func (m *devMemoryStore) AppendOperatorMessage(_ context.Context, subject, sessionID, externalMessageID, body string, createdAt time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	activeRev, _, ok := m.activeConsentLocked(subject, "concierge")
	if !ok || m.isFencedLocked(subject, "concierge", sessionID) {
		return false, nil
	}
	sess, exists := m.sessions[subject][sessionID]
	if !exists || sess.ConsentRevision != activeRev {
		return false, nil
	}
	dedupKey := subject + ":" + sessionID + ":" + externalMessageID
	if m.seenExtMsgIDs[dedupKey] {
		return false, nil
	}
	m.seenExtMsgIDs[dedupKey] = true
	msgKey := subject + ":" + sessionID
	msg := records.ConciergeMessage{
		Seq:       len(m.messages[msgKey]) + 1,
		Role:      "operator",
		Body:      body,
		CreatedAt: createdAt.UTC(),
	}
	m.messages[msgKey] = append(m.messages[msgKey], msg)
	if msg.CreatedAt.After(sess.LastMessageAt) {
		sess.LastMessageAt = msg.CreatedAt
		m.sessions[subject][sessionID] = sess
	}
	return true, nil
}

// MemoryStore
func (m *devMemoryStore) AddMemory(_ *http.Request, actor records.Principal, mem records.TravelMemory) (records.TravelMemory, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	activeRev, _, ok := m.activeConsentLocked(actor.Subject, mem.ConsentPurpose)
	if !ok || activeRev != mem.ConsentRevision || m.isFencedLocked(actor.Subject, "memory", mem.ID) {
		return records.TravelMemory{}, &pgconn.PgError{Code: "42501", Message: "memory scope unavailable"}
	}
	list := m.memories[actor.Subject]
	replaced := false
	for i := range list {
		if list[i].ID == mem.ID {
			list[i] = mem
			replaced = true
			break
		}
	}
	if !replaced {
		list = append(list, mem)
	}
	m.memories[actor.Subject] = list
	return mem, nil
}

func (m *devMemoryStore) ListMemories(_ context.Context, subject string) ([]records.TravelMemory, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock().UTC()
	out := make([]records.TravelMemory, 0)
	for _, mem := range m.memories[subject] {
		activeRev, _, ok := m.activeConsentLocked(subject, mem.ConsentPurpose)
		if ok && activeRev == mem.ConsentRevision && mem.DeleteAfter.After(now) && !m.isFencedLocked(subject, "memory", mem.ID) {
			out = append(out, mem)
		}
	}
	return out, nil
}

func (m *devMemoryStore) SaveRecap(_ *http.Request, actor records.Principal, recap records.TripRecap) (records.TripRecap, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	activeRev, _, ok := m.activeConsentLocked(actor.Subject, recap.ConsentPurpose)
	if !ok || activeRev != recap.ConsentRevision || m.isFencedLocked(actor.Subject, "recap", recap.ID) {
		return records.TripRecap{}, &pgconn.PgError{Code: "42501", Message: "recap scope unavailable"}
	}
	m.recaps[actor.Subject] = recap
	return recap, nil
}

func (m *devMemoryStore) LatestRecap(_ context.Context, subject string) (records.TripRecap, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	recap, exists := m.recaps[subject]
	if !exists {
		return records.TripRecap{}, false, nil
	}
	activeRev, _, ok := m.activeConsentLocked(subject, recap.ConsentPurpose)
	if !ok || activeRev != recap.ConsentRevision || m.isFencedLocked(subject, "recap", recap.ID) {
		return records.TripRecap{}, false, nil
	}
	return recap, true, nil
}

// HTTP handlers for dev consents & selective erasure
func (m *devMemoryStore) handleConsents(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	subject := devTravelerSubject
	if r.Method == http.MethodGet {
		m.mu.Lock()
		byPurpose := m.consents[subject]
		entries := make([]records.Receipt, 0, len(byPurpose))
		for _, rec := range byPurpose {
			entries = append(entries, rec)
		}
		m.mu.Unlock()
		sort.Slice(entries, func(i, j int) bool { return entries[i].Purpose < entries[j].Purpose })
		writeDevJSON(w, http.StatusOK, map[string][]records.Receipt{"consents": entries})
		return
	}
	var cmd records.Decision
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 6144))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cmd); err != nil {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_consent"})
		return
	}
	if _, err := dec.Token(); err != io.EOF {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_consent"})
		return
	}
	if !devAllowedPurposes[cmd.Purpose] || cmd.Expected < 0 || cmd.Policy <= 0 ||
		strings.TrimSpace(cmd.Recipient) == "" || cmd.Accept == nil ||
		*cmd.Accept != (cmd.Expires != nil) || !devUUIDPattern.MatchString(cmd.Request) {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_consent"})
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.consents[subject] == nil {
		m.consents[subject] = make(map[string]records.Receipt)
	}
	current := m.consents[subject][cmd.Purpose]
	if current.Revision != cmd.Expected {
		writeDevJSON(w, http.StatusConflict, map[string]string{"error": "stale_or_conflicting_intent"})
		return
	}
	now := m.clock().UTC()
	var expires time.Time
	if cmd.Expires != nil {
		expires = cmd.Expires.UTC()
	} else {
		expires = now
	}
	ref := devUUIDv4()
	m.consents[subject][cmd.Purpose] = records.Receipt{
		Purpose:   cmd.Purpose,
		Revision:  current.Revision + 1,
		Policy:    cmd.Policy,
		Recipient: cmd.Recipient,
		Object:    cmd.Object,
		Accepted:  *cmd.Accept,
		Decided:   now,
		Expires:   expires,
		Ref:       ref,
	}
	writeDevJSON(w, http.StatusOK, map[string]string{"receipt": ref})
}

func (m *devMemoryStore) handleErasure(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	subject := devTravelerSubject
	id := r.PathValue("id")
	if r.Method == http.MethodGet && id == "" {
		m.mu.Lock()
		type receipt struct {
			Request   string    `json:"request"`
			Requested time.Time `json:"requestedAt"`
		}
		list := make([]receipt, 0, len(m.erasures))
		for _, rec := range m.erasures {
			if rec.Subject == subject {
				list = append(list, receipt{Request: rec.ID, Requested: rec.RequestedAt})
			}
		}
		m.mu.Unlock()
		writeDevJSON(w, http.StatusOK, map[string]any{"receipts": list})
		return
	}
	if r.Method == http.MethodPost {
		var input struct {
			Object  string `json:"object,omitempty"`
			Kind    string `json:"kind,omitempty"`
			Request string `json:"requestKey,omitempty"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&input); err != nil || !devUUIDPattern.MatchString(input.Object) ||
			!devUUIDPattern.MatchString(input.Request) || (input.Kind != "" && !devAllowedErasureKinds[input.Kind]) {
			writeDevJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_erasure"})
			return
		}
		kind := input.Kind
		if kind == "" {
			kind = "record"
		}
		m.mu.Lock()
		now := m.clock().UTC()
		m.fencedObjects[subject+":"+kind+":"+input.Object] = true
		switch kind {
		case "profile":
			delete(m.profiles, subject)
		case "concierge":
			if m.sessions[subject] != nil {
				delete(m.sessions[subject], input.Object)
			}
			delete(m.messages, subject+":"+input.Object)
		case "memory":
			kept := make([]records.TravelMemory, 0, len(m.memories[subject]))
			for _, item := range m.memories[subject] {
				if item.ID != input.Object {
					kept = append(kept, item)
				}
			}
			m.memories[subject] = kept
		case "recap":
			if rcp, ok := m.recaps[subject]; ok && rcp.ID == input.Object {
				delete(m.recaps, subject)
			}
		}
		m.erasures[input.Request] = devErasureRecord{
			ID:          input.Request,
			Subject:     subject,
			Kind:        kind,
			Object:      input.Object,
			RequestedAt: now,
		}
		m.mu.Unlock()
		id = input.Request
	}
	if !devUUIDPattern.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	m.mu.Lock()
	rec, ok := m.erasures[id]
	m.mu.Unlock()
	if !ok || rec.Subject != subject {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, map[string]any{
		"request":             rec.ID,
		"state":               "access-fenced",
		"localDeviceAck":      false,
		"localDeviceEvidence": "not-applicable",
		"providerPending":     false,
		"backupExpiry":        rec.RequestedAt.AddDate(0, 0, 90),
	})
}
