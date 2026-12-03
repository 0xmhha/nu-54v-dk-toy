package records

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type memMemoryStore struct {
	mu       sync.Mutex
	consents map[string]map[string]int64 // subject -> purpose -> active revision
	memories map[string][]TravelMemory
	recaps   map[string]TripRecap
	now      func() time.Time
}

func newMemMemoryStore(now func() time.Time) *memMemoryStore {
	return &memMemoryStore{
		consents: make(map[string]map[string]int64),
		memories: make(map[string][]TravelMemory),
		recaps:   make(map[string]TripRecap),
		now:      now,
	}
}

func (m *memMemoryStore) SetConsent(subject, purpose string, rev int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.consents[subject] == nil {
		m.consents[subject] = make(map[string]int64)
	}
	m.consents[subject][purpose] = rev
}

func (m *memMemoryStore) activeRev(subject, purpose string) int64 {
	if m.consents[subject] == nil {
		return 0
	}
	return m.consents[subject][purpose]
}

func (m *memMemoryStore) AddMemory(_ *http.Request, actor Principal, mem TravelMemory) (TravelMemory, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeRev(actor.Subject, mem.ConsentPurpose) != mem.ConsentRevision {
		return TravelMemory{}, &pgconn.PgError{Code: "42501", Message: "memory scope unavailable"}
	}
	m.memories[actor.Subject] = append(m.memories[actor.Subject], mem)
	return mem, nil
}

func (m *memMemoryStore) ListMemories(_ context.Context, subject string) ([]TravelMemory, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	out := make([]TravelMemory, 0)
	for _, mem := range m.memories[subject] {
		if m.activeRev(subject, mem.ConsentPurpose) == mem.ConsentRevision && mem.DeleteAfter.After(now) {
			out = append(out, mem)
		}
	}
	return out, nil
}

func (m *memMemoryStore) SaveRecap(_ *http.Request, actor Principal, recap TripRecap) (TripRecap, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeRev(actor.Subject, recap.ConsentPurpose) != recap.ConsentRevision {
		return TripRecap{}, &pgconn.PgError{Code: "42501", Message: "recap scope unavailable"}
	}
	m.recaps[actor.Subject] = recap
	return recap, nil
}

func (m *memMemoryStore) LatestRecap(_ context.Context, subject string) (TripRecap, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	recap, ok := m.recaps[subject]
	if !ok || m.activeRev(subject, recap.ConsentPurpose) != recap.ConsentRevision {
		return TripRecap{}, false, nil
	}
	return recap, true, nil
}

func (m *memMemoryStore) CheckConsent(_ context.Context, subject, purpose string, revision int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeRev(subject, purpose) != revision {
		return &pgconn.PgError{Code: "42501", Message: "consent scope unavailable"}
	}
	return nil
}

func TestTravelMemoryValidation(t *testing.T) {
	now := time.Date(2026, 11, 20, 3, 0, 0, 0, time.UTC)
	valid := TravelMemory{
		ConsentRevision:  1,
		ConsentPurpose:   "memory_journal",
		PlaceID:          "gyeongbokgung",
		Region:           "jongno",
		Title:            "Morning at Gyeongbokgung",
		Note:             "Wore hanbok and watched the royal guard ceremony!",
		Mood:             "amazed",
		Lat:              fltPtr(37.5796),
		Lng:              fltPtr(126.9770),
		VisitedAt:        now.Add(-time.Hour),
		ExpenseKRW:       44000,
		TaxSavedKRW:      4000,
		LinkedPaymentRef: "KRWC-TX-1001",
		PhotoDigest:      strings.Repeat("ab", 32),
		DeleteAfter:      now.Add(60 * 24 * time.Hour),
	}
	if err := valid.NormalizeAndValidate(now); err != nil {
		t.Fatalf("valid memory rejected: %v", err)
	}

	invalids := map[string]TravelMemory{
		"zero_consent":     {ConsentRevision: 0, Title: "x"},
		"bad_purpose":      {ConsentRevision: 1, ConsentPurpose: "voice", Title: "x"},
		"empty_title":      {ConsentRevision: 1, Title: "   "},
		"bad_mood":         {ConsentRevision: 1, Title: "x", Mood: "furious"},
		"half_coords":      {ConsentRevision: 1, Title: "x", Lat: fltPtr(37.5)},
		"negative_expense": {ConsentRevision: 1, Title: "x", ExpenseKRW: -500},
		"tax_exceeds_exp":  {ConsentRevision: 1, Title: "x", ExpenseKRW: 10000, TaxSavedKRW: 20000},
		"bad_photo_digest": {ConsentRevision: 1, Title: "x", PhotoDigest: "not-sha256"},
		"past_delete":      {ConsentRevision: 1, Title: "x", DeleteAfter: now.Add(-time.Minute)},
		"too_long_retain":  {ConsentRevision: 1, Title: "x", DeleteAfter: now.Add(400 * 24 * time.Hour)},
	}
	for name, tc := range invalids {
		if err := tc.NormalizeAndValidate(now); err == nil {
			t.Errorf("expected error for %s", name)
		}
	}
}

func TestRoutePolylineAndBilingualTripRecap(t *testing.T) {
	base := time.Date(2026, 11, 20, 1, 0, 0, 0, time.UTC)
	// Deliberately pass memories out of chronological order to verify sorting!
	memories := []TravelMemory{
		{
			ID: "33333333-3333-4333-8333-333333333333", PlaceID: "n-seoul-tower", Region: "yongsan",
			Title: "N Seoul Tower Sunset", Note: "Golden sunset over the entire Seoul skyline.",
			Mood: "amazed", Lat: fltPtr(37.5512), Lng: fltPtr(126.9882),
			VisitedAt: base.Add(8 * time.Hour), ExpenseKRW: 21000, TaxSavedKRW: 0,
		},
		{
			ID: "11111111-1111-4111-8111-111111111111", PlaceID: "gyeongbokgung", Region: "jongno",
			Title: "Gyeongbokgung Palace", Note: "Peaceful palace courtyards in autumn leaves.",
			Mood: "amazed", Lat: fltPtr(37.5796), Lng: fltPtr(126.9770),
			VisitedAt: base, ExpenseKRW: 3000, TaxSavedKRW: 0,
		},
		{
			ID: "22222222-2222-4222-8222-222222222222", PlaceID: "myeongdong-shop", Region: "junggu",
			Title: "Myeongdong K-Beauty & Ginseng", Note: "Paid with KRWC and got instant VAT deduction right at checkout!",
			Mood: "happy", Lat: fltPtr(37.5633), Lng: fltPtr(126.9873),
			VisitedAt: base.Add(4 * time.Hour), ExpenseKRW: 55000, TaxSavedKRW: 5000,
		},
	}

	waypoints, totalDist := BuildRoutePolyline(memories)
	if len(waypoints) != 3 {
		t.Fatalf("expected 3 waypoints, got %d", len(waypoints))
	}
	if waypoints[0].PlaceID != "gyeongbokgung" || waypoints[1].PlaceID != "myeongdong-shop" || waypoints[2].PlaceID != "n-seoul-tower" {
		t.Fatalf("waypoints not ordered chronologically: %+v", waypoints)
	}
	if waypoints[0].LegDistanceKm != 0 || waypoints[1].LegDistanceKm <= 1.5 || waypoints[2].LegDistanceKm <= 1.0 || totalDist < 3.0 {
		t.Fatalf("unexpected leg/total distances: %+v total=%f", waypoints, totalDist)
	}

	// English Trip Recap.
	recapEN := GenerateTripRecap("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", 1, "memories", "", "en", memories, base.Add(10*time.Hour))
	if recapEN.TotalPlaces != 3 || recapEN.TotalSpentKRW != 79000 || recapEN.TotalTaxSavedKRW != 5000 || recapEN.TopMood != "amazed" {
		t.Fatalf("unexpected EN recap totals: %+v", recapEN)
	}
	if len(recapEN.UniqueRegions) != 3 || len(recapEN.Highlights) != 3 {
		t.Fatalf("unexpected regions/highlights: regions=%v highlights=%d", recapEN.UniqueRegions, len(recapEN.Highlights))
	}
	if !strings.Contains(recapEN.NarrativeSummary, "79,000 KRW") || !strings.Contains(recapEN.NarrativeSummary, "5,000 KRW") {
		t.Fatalf("EN narrative missing KRWC/Tax-Free figures: %s", recapEN.NarrativeSummary)
	}
	if !strings.Contains(recapEN.FarewellMessage, "welcome you back") || !strings.Contains(recapEN.ShareableMarkdown, "Highlights Timeline") {
		t.Fatalf("EN farewell or markdown incomplete: %s / %s", recapEN.FarewellMessage, recapEN.ShareableMarkdown)
	}

	// Korean Trip Recap.
	recapKO := GenerateTripRecap("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", 1, "memories", "서울 가을 여행", "ko", memories, base.Add(10*time.Hour))
	if recapKO.TripTitle != "서울 가을 여행" || !strings.Contains(recapKO.NarrativeSummary, "5,000원") ||
		!strings.Contains(recapKO.FarewellMessage, "다시 만나요") || !strings.Contains(recapKO.ShareableMarkdown, "하이라이트 타임라인") {
		t.Fatalf("KO recap formatting mismatch: %+v", recapKO)
	}
}

func TestMemoriesAndRecapHTTPEndpointsAndConsent(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	svc, mux, ids := newTestServiceHarness(t, now)
	store := newMemMemoryStore(func() time.Time { return now })
	svc.SetMemoryStore(store)

	mem1 := map[string]any{
		"consentRevision": 1,
		"consentPurpose":  "memories",
		"placeId":         "gyeongbokgung",
		"region":          "jongno",
		"title":           "Gyeongbokgung Morning",
		"note":            "Breathtaking autumn colors.",
		"mood":            "amazed",
		"lat":             37.5796,
		"lng":             126.9770,
		"visitedAt":       now.Add(-3 * time.Hour),
		"expenseKrw":      3000,
		"taxSavedKrw":     0,
		"deleteAfter":     now.Add(30 * 24 * time.Hour),
	}
	mem2 := map[string]any{
		"consentRevision":  1,
		"consentPurpose":   "memories",
		"placeId":          "myeongdong-shop",
		"region":           "junggu",
		"title":            "Myeongdong Tax-Free Shopping",
		"note":             "Instant KRWC Tax-Free deduction!",
		"mood":             "happy",
		"lat":              37.5633,
		"lng":              126.9873,
		"visitedAt":        now.Add(-1 * time.Hour),
		"expenseKrw":       33000,
		"taxSavedKrw":      3000,
		"linkedPaymentRef": "ORDER-ESCROW-8283-01",
		"deleteAfter":      now.Add(30 * 24 * time.Hour),
	}

	// Without consent -> 404.
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/memories", mem1); rec.Code != 404 {
		t.Fatalf("expected 404 without memories consent, got %d", rec.Code)
	}

	// Grant consent -> add 2 memories.
	store.SetConsent(ids[0].subject, "memories", 1)
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/memories", mem1); rec.Code != 200 {
		t.Fatalf("POST memory 1 failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/memories", mem2); rec.Code != 200 {
		t.Fatalf("POST memory 2 failed: %d %s", rec.Code, rec.Body.String())
	}

	// GET /v1/private/memories returns chronological waypoints & totals.
	listRec := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/memories", nil)
	if listRec.Code != 200 {
		t.Fatalf("GET memories failed: %d %s", listRec.Code, listRec.Body.String())
	}
	var listResp struct {
		Memories         []TravelMemory  `json:"memories"`
		RoutePolyline    []RouteWaypoint `json:"routePolyline"`
		TotalDistanceKm  float64         `json:"totalDistanceKm"`
		TotalSpentKRW    int64           `json:"totalSpentKrw"`
		TotalTaxSavedKRW int64           `json:"totalTaxSavedKrw"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil ||
		len(listResp.Memories) != 2 || len(listResp.RoutePolyline) != 2 ||
		listResp.TotalSpentKRW != 36000 || listResp.TotalTaxSavedKRW != 3000 || listResp.TotalDistanceKm <= 1.5 {
		t.Fatalf("unexpected GET memories payload: %+v err=%v", listResp, err)
	}

	// Foreign user sees zero memories.
	foreignList := doAuthRequest(t, mux, &ids[1], http.MethodGet, "/v1/private/memories", nil)
	if foreignList.Code != 200 || !strings.Contains(foreignList.Body.String(), `"memories":[]`) {
		t.Fatalf("foreign user saw memories: %s", foreignList.Body.String())
	}

	// Generate & fetch Trip Recap.
	genRec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/recap/generate", map[string]any{
		"consentRevision": 1,
		"tripTitle":       "Autumn in Seoul",
		"preferredLang":   "en",
	})
	if genRec.Code != 200 || !strings.Contains(genRec.Body.String(), `"tripTitle":"Autumn in Seoul"`) ||
		!strings.Contains(genRec.Body.String(), `"totalTaxSavedKrw":3000`) {
		t.Fatalf("POST recap generate failed: %d %s", genRec.Code, genRec.Body.String())
	}
	getRecap := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/recap", nil)
	if getRecap.Code != 200 || !strings.Contains(getRecap.Body.String(), `"shareableMarkdown"`) {
		t.Fatalf("GET recap failed: %d %s", getRecap.Code, getRecap.Body.String())
	}
	var gotRecapEnv struct {
		Recap TripRecap `json:"recap"`
	}
	if err := json.Unmarshal(getRecap.Body.Bytes(), &gotRecapEnv); err != nil {
		t.Fatal(err)
	}
	if gotRecapEnv.Recap.ConsentPurpose != "memories" || gotRecapEnv.Recap.TopMood != "amazed" ||
		gotRecapEnv.Recap.TotalPlaces != 2 || gotRecapEnv.Recap.TotalSpentKRW != 36000 ||
		gotRecapEnv.Recap.TotalTaxSavedKRW != 3000 || gotRecapEnv.Recap.TotalDistanceKm <= 1.5 {
		t.Fatalf("inconsistent GET recap totals/metadata: %+v", gotRecapEnv.Recap)
	}
	if foreignRecap := doAuthRequest(t, mux, &ids[1], http.MethodGet, "/v1/private/recap", nil); foreignRecap.Code != 404 {
		t.Fatalf("foreign user read recap: %d", foreignRecap.Code)
	}

	// Withdrawing consent hides both memories and recap immediately.
	store.SetConsent(ids[0].subject, "memories", 0)
	afterWithdrawList := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/memories", nil)
	if afterWithdrawList.Code != 200 || !strings.Contains(afterWithdrawList.Body.String(), `"memories":[]`) {
		t.Fatalf("withdrawn memories remained visible: %s", afterWithdrawList.Body.String())
	}
	if afterWithdrawRecap := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/recap", nil); afterWithdrawRecap.Code != 404 {
		t.Fatalf("withdrawn recap remained visible: %d", afterWithdrawRecap.Code)
	}
}

func TestConciergeProfileMemoriesPostgres(t *testing.T) {
	dsn := os.Getenv("P09_PRIVATE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires a freshly migrated disposable P09 database")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil || !strings.HasPrefix(cfg.Database, "nu54_p09_private") ||
		!(strings.HasPrefix(cfg.Host, "/tmp/") || strings.HasPrefix(cfg.Host, "/private/tmp/")) {
		t.Fatal("use private temporary PG socket")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	admin, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())

	var nonce [6]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	login := "p09_v3_test_" + hex.EncodeToString(nonce[:])
	role := pgx.Identifier{login}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" LOGIN IN ROLE nu54_p09_private_user"); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), "DROP ROLE "+role)

	// Verify least-privilege separation: private user has zero direct table privileges on v3 tables.
	for _, tbl := range []string{
		"travel_private.traveler_profile",
		"travel_private.concierge_session",
		"travel_private.concierge_message",
		"travel_private.issue_escalation_outbox",
		"travel_private.travel_memory",
		"travel_private.trip_recap",
	} {
		var hasDirect bool
		if err := admin.QueryRow(ctx, `SELECT has_table_privilege($1, $2, 'SELECT,INSERT,UPDATE,DELETE')`, login, tbl).Scan(&hasDirect); err != nil || hasDirect {
			t.Fatalf("role %s must not have direct table access to %s (has=%v err=%v)", login, tbl, hasDirect, err)
		}
	}

	// Register active v3 consent policies.
	if _, err := admin.Exec(ctx, `INSERT INTO travel_private.policy VALUES
		('profile', 1, 'p09', gen_random_uuid(), 7776000, false, true),
		('concierge', 1, 'p09', gen_random_uuid(), 2592000, false, true),
		('memories', 1, 'p09', gen_random_uuid(), 31536000, false, true),
		('memory_journal', 1, 'p09', gen_random_uuid(), 31536000, false, true)
		ON CONFLICT (purpose, version, recipient) DO NOTHING`); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	_, _, ids := newTestServiceHarness(t, now)
	grants := make(map[string]Principal, len(ids))
	for _, id := range ids {
		issuer := ""
		if id.role == "visit-issuer" {
			issuer = "fixture-p05"
		}
		grants[id.digest] = Principal{Subject: id.subject, Role: id.role, Issuer: issuer, ExpiresAt: now.Add(time.Hour).Unix()}
	}
	svc, err := Open(ctx, dsn+" user="+login, grants)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	// Real loopback mock P05 server verifying HMAC-SHA256 escalation & operator reply polling end-to-end.
	hmacSecret := []byte("0123456789abcdef0123456789abcdef")
	p05TicketID := "88888888-8888-4888-8888-888888888888"
	p05Server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !VerifyEscalationSignature(hmacSecret, r.Header.Get("X-NU54-Timestamp"), body, r.Header.Get("X-NU54-Signature")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/v2/internal/support/escalate" {
			reply(w, http.StatusCreated, map[string]string{"ticketId": p05TicketID, "status": "open"})
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v2/internal/support/tickets/"+p05TicketID+"/messages" {
			reply(w, http.StatusOK, TicketMessagesResponse{
				TicketID: p05TicketID,
				Status:   "in_progress",
				Messages: []OperatorReplyMessage{
					{ID: "pg-op-reply-1", SenderRole: "operator", Body: "Confirmed tax-free receipt on P05!", CreatedAt: time.Now().UTC()},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer p05Server.Close()
	if err := svc.EnableSupportEscalation(p05Server.URL+"/v2/internal/support/escalate", hmacSecret, nil); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	svc.Register(mux)

	accept, reject := true, false
	expiry := now.Add(30 * time.Minute)
	grantConsent := func(purpose string) {
		t.Helper()
		reqKey, err := newUUIDv4()
		if err != nil {
			t.Fatal(err)
		}
		dec := Decision{Purpose: purpose, Expected: 0, Policy: 1, Recipient: "p09", Accept: &accept, Expires: &expiry, Request: reqKey}
		if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/consents", dec); rec.Code != 200 {
			t.Fatalf("grant consent %s failed: %d %s", purpose, rec.Code, rec.Body.String())
		}
	}
	withdrawConsent := func(purpose string) {
		t.Helper()
		reqKey, err := newUUIDv4()
		if err != nil {
			t.Fatal(err)
		}
		dec := Decision{Purpose: purpose, Expected: 1, Policy: 1, Recipient: "p09", Accept: &reject, Request: reqKey}
		if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/consents", dec); rec.Code != 200 {
			t.Fatalf("withdraw consent %s failed: %d %s", purpose, rec.Code, rec.Body.String())
		}
	}

	// 1. Profile PG roundtrip + consent enforcement.
	prof := TravelerProfile{
		ConsentRevision: 1, TravelStyle: "culture", TripPurpose: "honeymoon", DailyBudgetKRW: 200000,
		PreferredLang: "ko", StayRegion: "jongno", StayName: "Hanok Stay", StayLat: fltPtr(37.582), StayLng: fltPtr(126.983),
	}
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPut, "/v1/private/profile", prof); rec.Code != 404 {
		t.Fatalf("expected 404 before profile consent, got %d", rec.Code)
	}
	grantConsent("profile")
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPut, "/v1/private/profile", prof); rec.Code != 200 {
		t.Fatalf("PUT profile PG failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/profile", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"stayName":"Hanok Stay"`) {
		t.Fatalf("GET profile PG failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Concierge PG session + message + HMAC escalation to real loopback P05 mock.
	grantConsent("concierge")
	sessID, _ := newUUIDv4()
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/sessions", map[string]any{
		"id": sessID, "consentRevision": 1, "title": "Tax Free Question", "category": "tax_refund", "preferredLang": "ko",
	}); rec.Code != 200 {
		t.Fatalf("open PG concierge session failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/messages", map[string]any{
		"sessionId": sessID, "consentRevision": 1, "body": "15,000 KRW 즉시환급 텍스리펀 안내 부탁해요",
	}); rec.Code != 200 || !strings.Contains(rec.Body.String(), "15,000 KRW") {
		t.Fatalf("send PG concierge message failed: %d %s", rec.Code, rec.Body.String())
	}
	escRec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/concierge/escalate", map[string]any{
		"sessionId": sessID, "consentRevision": 1, "category": "tax_refund", "severity": "medium", "reason": "Need receipt check",
	})
	if escRec.Code != 200 || !strings.Contains(escRec.Body.String(), `"dispatchState":"acked"`) || !strings.Contains(escRec.Body.String(), p05TicketID) {
		t.Fatalf("PG concierge escalate failed: %d %s", escRec.Code, escRec.Body.String())
	}
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/concierge/sessions/"+sessID, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), p05TicketID) {
		t.Fatalf("GET PG concierge session failed: %d %s", rec.Code, rec.Body.String())
	}
	// Verify PostgreSQL-backed SyncOperatorReplies idempotency (migration 021).
	synced1, err := svc.SyncOperatorReplies(ctx)
	if err != nil || synced1 != 1 {
		t.Fatalf("PG SyncOperatorReplies #1: synced=%d err=%v, want 1", synced1, err)
	}
	synced2, err := svc.SyncOperatorReplies(ctx)
	if err != nil || synced2 != 0 {
		t.Fatalf("PG SyncOperatorReplies #2 must be idempotent: synced=%d err=%v", synced2, err)
	}
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/concierge/sessions/"+sessID, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Confirmed tax-free receipt on P05!") {
		t.Fatalf("GET PG concierge session missing synced operator reply: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Memories + Trip Recap PG roundtrip (including consentPurpose & topMood from migration 021).
	grantConsent("memories")
	memID, _ := newUUIDv4()
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/memories", map[string]any{
		"id": memID, "consentRevision": 1, "placeId": "gyeongbokgung", "region": "jongno",
		"title": "경복궁 단풍", "note": "가을 풍경이 최고였어요", "mood": "amazed",
		"lat": 37.5796, "lng": 126.9770, "expenseKrw": 22000, "taxSavedKrw": 2000,
		"deleteAfter": now.Add(20 * time.Minute),
	}); rec.Code != 200 {
		t.Fatalf("POST PG memory failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/recap/generate", map[string]any{
		"consentRevision": 1, "preferredLang": "ko",
	}); rec.Code != 200 || !strings.Contains(rec.Body.String(), "다시 만나요") {
		t.Fatalf("POST PG recap generate failed: %d %s", rec.Code, rec.Body.String())
	}
	getRecapPG := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/recap", nil)
	if getRecapPG.Code != 200 || !strings.Contains(getRecapPG.Body.String(), `"totalTaxSavedKrw":2000`) ||
		!strings.Contains(getRecapPG.Body.String(), `"consentPurpose":"memories"`) ||
		!strings.Contains(getRecapPG.Body.String(), `"topMood":"amazed"`) {
		t.Fatalf("GET PG recap failed: %d %s", getRecapPG.Code, getRecapPG.Body.String())
	}

	// 3b. Selective object erasure on v3 kind='memory' immediately fences memory from reads.
	eraseKey, _ := newUUIDv4()
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/erasure", map[string]any{
		"object": memID, "kind": "memory", "requestKey": eraseKey,
	}); rec.Code != 200 {
		t.Fatalf("POST PG v3 object erasure failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/memories", nil); rec.Code != 200 || strings.Contains(rec.Body.String(), memID) {
		t.Fatalf("erased memory remained visible in PG: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Consent withdrawal immediately revokes access across all v3 endpoints.
	withdrawConsent("profile")
	withdrawConsent("concierge")
	withdrawConsent("memories")
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/profile", nil); rec.Code != 404 {
		t.Fatalf("profile remained accessible after withdrawal: %d", rec.Code)
	}
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/concierge/sessions/"+sessID, nil); rec.Code != 404 {
		t.Fatalf("concierge session remained accessible after withdrawal: %d", rec.Code)
	}
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/recap", nil); rec.Code != 404 {
		t.Fatalf("recap remained accessible after withdrawal: %d", rec.Code)
	}

	// 5. Restore fence trigger purges fenced v3 rows.
	if _, err := admin.Exec(ctx, `INSERT INTO travel_private.restore_fence(sequence,subject_ref,kind,purpose,through_revision,cutoff,expire_after)
		VALUES (900001, $1, 'purpose', 'profile', 1, clock_timestamp(), clock_timestamp()+interval '91 days'),
		       (900002, $1, 'purpose', 'concierge', 1, clock_timestamp(), clock_timestamp()+interval '91 days'),
		       (900003, $1, 'purpose', 'memories', 1, clock_timestamp(), clock_timestamp()+interval '91 days')`, ids[0].subject); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := admin.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM travel_private.traveler_profile WHERE subject_ref=$1) +
		(SELECT count(*) FROM travel_private.concierge_session WHERE subject_ref=$1) +
		(SELECT count(*) FROM travel_private.travel_memory WHERE subject_ref=$1) +
		(SELECT count(*) FROM travel_private.trip_recap WHERE subject_ref=$1)`, ids[0].subject).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("restore_v3_travel_fence did not purge fenced rows: remaining=%d err=%v", remaining, err)
	}
}

func TestFenceValidAllV3ObjectKinds(t *testing.T) {
	now := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	subject := "11111111-1111-4111-8111-111111111111"
	token := "22222222-2222-4222-8222-222222222222"

	allowedObjectKinds := []string{
		"record", "job", "review", "itinerary", "visit-claim",
		"profile", "concierge", "memory", "recap",
	}
	for _, kind := range allowedObjectKinds {
		k := kind
		f := Fence{
			Sequence:    "1",
			Kind:        "object",
			Subject:     subject,
			ObjectKind:  &k,
			ObjectToken: &token,
			Cutoff:      now,
			Expires:     now.Add(91 * 24 * time.Hour),
		}
		if !f.valid() {
			t.Errorf("Fence.valid() rejected allowed object kind %q", kind)
		}
	}

	for _, badKind := range []string{"", "unknown", "session", "outbox"} {
		k := badKind
		f := Fence{
			Sequence:    "1",
			Kind:        "object",
			Subject:     subject,
			ObjectKind:  &k,
			ObjectToken: &token,
			Cutoff:      now,
			Expires:     now.Add(91 * 24 * time.Hour),
		}
		if f.valid() {
			t.Errorf("Fence.valid() accepted forbidden object kind %q", badKind)
		}
	}

	// Purpose fences accept all v3 purposes too.
	for _, purpose := range []string{"profile", "concierge", "memories", "memory_journal"} {
		p := purpose
		rev := "1"
		f := Fence{
			Sequence: "2",
			Kind:     "purpose",
			Subject:  subject,
			Purpose:  &p,
			Revision: &rev,
			Cutoff:   now,
			Expires:  now.Add(91 * 24 * time.Hour),
		}
		if !f.valid() {
			t.Errorf("Fence.valid() rejected allowed v3 purpose %q", purpose)
		}
	}
}

func TestErasureV3ObjectKindValidation(t *testing.T) {
	for _, validKind := range []string{"review", "visit-claim", "profile", "concierge", "memory", "recap"} {
		if !isValidObjectErasureKind(validKind) {
			t.Errorf("isValidObjectErasureKind(%q) = false, want true", validKind)
		}
	}
	for _, invalidKind := range []string{"", "record", "job", "unknown", "session"} {
		if isValidObjectErasureKind(invalidKind) {
			t.Errorf("isValidObjectErasureKind(%q) = true, want false", invalidKind)
		}
	}

	// Verify HTTP handler rejects unknown kind and invalid combinations with 400.
	now := time.Now().UTC().Truncate(time.Second)
	_, mux, ids := newTestServiceHarness(t, now)
	badKindRec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/erasure", map[string]any{
		"object":     "11111111-1111-4111-8111-111111111111",
		"requestKey": "22222222-2222-4222-8222-222222222222",
		"kind":       "not-a-valid-kind",
	})
	if badKindRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid erasure kind, got %d %s", badKindRec.Code, badKindRec.Body.String())
	}
	mixedAckRec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/erasure", map[string]any{
		"object":            "11111111-1111-4111-8111-111111111111",
		"requestKey":        "22222222-2222-4222-8222-222222222222",
		"kind":              "memory",
		"localDeviceErased": true,
	})
	if mixedAckRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for mixing kind with localDeviceErased, got %d", mixedAckRec.Code)
	}
}

func TestGenerateRecapConsentCheckedBeforeOpenAI(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	svc, mux, ids := newTestServiceHarness(t, now)
	store := newMemMemoryStore(func() time.Time { return now })
	store.SetConsent(ids[0].subject, "memories", 1)
	svc.SetMemoryStore(store)

	var openAICalls atomic.Int32
	mockOpenAI := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		openAICalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(openAIChatSuccessBody(t, `{"narrativeSummary":"ok","farewellMessage":"bye"}`))
	})
	oa, err := NewOpenAIClient(OpenAIConfig{
		APIKey:  "sk-recap-consent-test",
		BaseURL: "http://127.0.0.1:18080/v1",
		Client:  &http.Client{Transport: handlerRoundTripper{handler: mockOpenAI}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer oa.Close()
	svc.EnableOpenAI(oa)

	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/memories", map[string]any{
		"consentRevision": 1,
		"consentPurpose":  "memories",
		"placeId":         "gyeongbokgung",
		"region":          "jongno",
		"title":           "Secret Palace Memory",
		"mood":            "amazed",
		"deleteAfter":     now.Add(24 * time.Hour),
	}); rec.Code != 200 {
		t.Fatalf("POST memory failed: %d %s", rec.Code, rec.Body.String())
	}

	// 1. Request recap with missing/revoked memory_journal consent -> MUST fail 404 WITHOUT calling OpenAI!
	recNoJournal := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/recap/generate", map[string]any{
		"consentRevision": 1,
		"consentPurpose":  "memory_journal",
		"tripTitle":       "My Journal",
		"preferredLang":   "en",
	})
	if recNoJournal.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when memory_journal consent missing, got %d %s", recNoJournal.Code, recNoJournal.Body.String())
	}
	if openAICalls.Load() != 0 {
		t.Fatalf("P09-H03 violation: OpenAI was called %d times without active memory_journal consent!", openAICalls.Load())
	}

	// 2. Withdraw memories consent -> MUST fail 404 WITHOUT calling OpenAI!
	store.SetConsent(ids[0].subject, "memories", 0)
	recRevoked := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/recap/generate", map[string]any{
		"consentRevision": 1,
		"consentPurpose":  "memories",
		"tripTitle":       "My Memories",
		"preferredLang":   "en",
	})
	if recRevoked.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when memories consent withdrawn, got %d", recRevoked.Code)
	}
	if openAICalls.Load() != 0 {
		t.Fatalf("P09-H03 violation: OpenAI was called %d times after memories consent withdrawal!", openAICalls.Load())
	}
}
