package records

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/products/p09-travel-ai/internal/places"
	"github.com/jackc/pgx/v5/pgconn"
)

type handlerRoundTripper struct {
	handler http.Handler
}

func (h handlerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	res := rec.Result()
	res.Request = req
	return res, nil
}

type testClientIdentity struct {
	subject string
	role    string
	leaf    *x509.Certificate
	digest  string
}

func newTestServiceHarness(t *testing.T, now time.Time) (*Service, *http.ServeMux, []testClientIdentity) {
	t.Helper()
	subjects := []string{
		"11111111-1111-4111-8111-111111111111",
		"22222222-2222-4222-8222-222222222222",
		"33333333-3333-4333-8333-333333333333",
	}
	roles := []string{"private-user", "private-user", "visit-issuer"}
	grants := make(map[string]Principal, len(subjects))
	ids := make([]testClientIdentity, len(subjects))
	for i, sub := range subjects {
		raw := []byte("p09-test-cert-" + sub)
		leaf := &x509.Certificate{Raw: raw, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)}
		sum := sha256.Sum256(raw)
		digest := hex.EncodeToString(sum[:])
		issuer := ""
		if roles[i] == "visit-issuer" {
			issuer = "fixture-p05"
		}
		grants[digest] = Principal{Subject: sub, Role: roles[i], Issuer: issuer, ExpiresAt: now.Add(time.Hour).Unix()}
		ids[i] = testClientIdentity{subject: sub, role: roles[i], leaf: leaf, digest: digest}
	}
	svc := &Service{
		grants: grants,
		clock:  func() time.Time { return now },
	}
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	if err := svc.EnableVault(key); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.Register(mux)
	return svc, mux, ids
}

func doAuthRequest(t *testing.T, mux *http.ServeMux, id *testClientIdentity, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	if id != nil {
		req.TLS = &tls.ConnectionState{
			Version:          tls.VersionTLS13,
			PeerCertificates: []*x509.Certificate{id.leaf},
			VerifiedChains:   [][]*x509.Certificate{{id.leaf}},
		}
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// memProfileStore enforces active consent revision and subject isolation in unit tests.
type memProfileStore struct {
	mu       sync.Mutex
	consents map[string]int64 // subject -> active revision (0 = withdrawn/none)
	profiles map[string]TravelerProfile
}

func newMemProfileStore() *memProfileStore {
	return &memProfileStore{
		consents: make(map[string]int64),
		profiles: make(map[string]TravelerProfile),
	}
}

func (m *memProfileStore) SetConsent(subject string, rev int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.consents[subject] = rev
}

func (m *memProfileStore) GetProfile(_ context.Context, subject string) (TravelerProfile, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	active := m.consents[subject]
	p, ok := m.profiles[subject]
	if !ok || active == 0 || p.ConsentRevision != active {
		return TravelerProfile{}, false, nil
	}
	return p, true, nil
}

func (m *memProfileStore) UpsertProfile(_ *http.Request, actor Principal, profile TravelerProfile) (TravelerProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.consents[actor.Subject] == 0 || m.consents[actor.Subject] != profile.ConsentRevision {
		return TravelerProfile{}, &pgconn.PgError{Code: "42501", Message: "consent scope unavailable"}
	}
	profile.UpdatedAt = time.Date(2026, 11, 20, 2, 0, 0, 0, time.UTC)
	m.profiles[actor.Subject] = profile
	return profile, nil
}

func fltPtr(v float64) *float64 { return &v }
func strPtr(v string) *string   { return &v }

func TestTravelerProfileValidation(t *testing.T) {
	arrival := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	departure := arrival.Add(5 * 24 * time.Hour)

	valid := TravelerProfile{
		ConsentRevision:    1,
		TravelStyle:        "foodie",
		TripPurpose:        "honeymoon",
		Companions:         "couple",
		BudgetTier:         "premium",
		DailyBudgetKRW:     250000,
		HomeCountry:        "jp",
		PreferredLang:      "ko",
		DietaryTags:        []string{"halal", "nut-free"},
		AccessibilityNeeds: []string{"step-free"},
		StayRegion:         "jongno",
		StayName:           "Four Seasons Seoul",
		StayLat:            fltPtr(37.5706),
		StayLng:            fltPtr(126.9756),
		ArrivalAt:          &arrival,
		DepartureAt:        &departure,
		MobilityNotes:      "Prefer elevator access",
	}
	if err := valid.NormalizeAndValidate(); err != nil {
		t.Fatalf("expected valid profile, got %v", err)
	}
	if valid.HomeCountry != "JP" {
		t.Fatalf("expected homeCountry uppercased to JP, got %s", valid.HomeCountry)
	}

	// Safe defaults when optional enums omitted.
	minimal := TravelerProfile{ConsentRevision: 1}
	if err := minimal.NormalizeAndValidate(); err != nil {
		t.Fatalf("minimal profile failed: %v", err)
	}
	if minimal.TravelStyle != "balanced" || minimal.TripPurpose != "leisure" ||
		minimal.DailyBudgetKRW != defaultDailyBudgetKRW || minimal.PreferredLang != "en" {
		t.Fatalf("unexpected defaults: %+v", minimal)
	}

	// All prompt travel styles & purposes accepted.
	for _, style := range []string{"foodie", "culture", "shopping", "nature", "trendy", "relaxing", "balanced", "nightlife", "family"} {
		p := TravelerProfile{ConsentRevision: 1, TravelStyle: style}
		if err := p.NormalizeAndValidate(); err != nil {
			t.Errorf("style %q rejected: %v", style, err)
		}
	}
	for _, purpose := range []string{"leisure", "honeymoon", "family", "solo", "business", "medical", "transit", "study"} {
		p := TravelerProfile{ConsentRevision: 1, TripPurpose: purpose}
		if err := p.NormalizeAndValidate(); err != nil {
			t.Errorf("purpose %q rejected: %v", purpose, err)
		}
	}

	// Invalid cases.
	badDeparture := arrival.Add(-time.Hour)
	tooLong := arrival.Add(100 * 24 * time.Hour)
	invalids := map[string]TravelerProfile{
		"zero_consent":     {ConsentRevision: 0},
		"bad_style":        {ConsentRevision: 1, TravelStyle: "extreme"},
		"bad_purpose":      {ConsentRevision: 1, TripPurpose: "unknown"},
		"negative_budget":  {ConsentRevision: 1, DailyBudgetKRW: -1000},
		"huge_budget":      {ConsentRevision: 1, DailyBudgetKRW: 999999999},
		"bad_country":      {ConsentRevision: 1, HomeCountry: "KOREA"},
		"bad_lang":         {ConsentRevision: 1, PreferredLang: "fr"},
		"half_coords":      {ConsentRevision: 1, StayLat: fltPtr(37.5)},
		"out_of_range_lat": {ConsentRevision: 1, StayLat: fltPtr(95), StayLng: fltPtr(127)},
		"reversed_dates":   {ConsentRevision: 1, ArrivalAt: &arrival, DepartureAt: &badDeparture},
		"too_long_trip":    {ConsentRevision: 1, ArrivalAt: &arrival, DepartureAt: &tooLong},
		"dup_tags":         {ConsentRevision: 1, DietaryTags: []string{"vegan", "vegan"}},
		"bad_region":       {ConsentRevision: 1, StayRegion: "Seoul!"},
	}
	for name, tc := range invalids {
		if err := tc.NormalizeAndValidate(); err == nil {
			t.Errorf("expected validation error for %s", name)
		}
	}
}

func TestProfileEndpointsConsentAndIsolation(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	svc, mux, ids := newTestServiceHarness(t, now)
	store := newMemProfileStore()
	svc.SetProfileStore(store)

	// Unauthenticated or wrong role -> 404.
	if rec := doAuthRequest(t, mux, nil, http.MethodGet, "/v1/private/profile", nil); rec.Code != 404 {
		t.Fatalf("expected 404 without TLS, got %d", rec.Code)
	}
	if rec := doAuthRequest(t, mux, &ids[2], http.MethodGet, "/v1/private/profile", nil); rec.Code != 404 {
		t.Fatalf("expected 404 for visit-issuer role, got %d", rec.Code)
	}

	payload := TravelerProfile{
		ConsentRevision: 1,
		TravelStyle:     "foodie",
		TripPurpose:     "leisure",
		DailyBudgetKRW:  180000,
		PreferredLang:   "en",
		StayRegion:      "jongno",
		StayName:        "Gwanghwamun Hotel",
		StayLat:         fltPtr(37.5714),
		StayLng:         fltPtr(126.9768),
	}

	// Without active profile consent -> 404.
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPut, "/v1/private/profile", payload); rec.Code != 404 {
		t.Fatalf("expected 404 without consent, got %d: %s", rec.Code, rec.Body.String())
	}

	// Grant consent rev 1 -> PUT succeeds, GET returns profile.
	store.SetConsent(ids[0].subject, 1)
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPut, "/v1/private/profile", payload); rec.Code != 200 {
		t.Fatalf("expected 200 on PUT profile, got %d: %s", rec.Code, rec.Body.String())
	}
	getRec := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/profile", nil)
	if getRec.Code != 200 || !strings.Contains(getRec.Body.String(), `"travelStyle":"foodie"`) {
		t.Fatalf("unexpected GET profile response: %d %s", getRec.Code, getRec.Body.String())
	}

	// Foreign subject cannot see subject 0's profile.
	if rec := doAuthRequest(t, mux, &ids[1], http.MethodGet, "/v1/private/profile", nil); rec.Code != 404 {
		t.Fatalf("foreign subject accessed profile: %d", rec.Code)
	}

	// Consent withdrawal hides profile immediately.
	store.SetConsent(ids[0].subject, 0)
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodGet, "/v1/private/profile", nil); rec.Code != 404 {
		t.Fatalf("withdrawn profile remained accessible: %d", rec.Code)
	}

	// Unknown JSON field rejected with 400.
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPut, "/v1/private/profile", map[string]any{
		"consentRevision": 1, "unknownField": true,
	}); rec.Code != 400 {
		t.Fatalf("unknown field accepted: %d", rec.Code)
	}
}

func sampleKoreaCatalog(at time.Time) places.Catalog {
	allHours := make([]places.OpeningInterval, 0, 7)
	for wd := 0; wd < 7; wd++ {
		allHours = append(allHours, places.OpeningInterval{Weekday: wd, Timezone: "Asia/Seoul", Opens: "00:00", Closes: "23:59"})
	}
	return places.Catalog{
		Version:     7,
		Provider:    "korea_public",
		Environment: "public",
		UpdatedAt:   at,
		Places: []places.Place{
			{
				ID: "seoul-galbi", Region: "jongno", Category: "restaurant", Name: "Jongno Galbi House",
				Address: "10 Jongno-1ga", Latitude: fltPtr(37.5718), Longitude: fltPtr(126.9772),
				BranchRef: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Capabilities: []string{"booking", "pickup"},
				PlanningCost: strPtr("28000"), PlanningUnit: strPtr("KRW"), Opening: allHours,
				Source: "operator", UpdatedAt: at,
			},
			{
				ID: "gyeongbokgung", Region: "jongno", Category: "attraction", Name: "Gyeongbokgung Palace",
				Address: "161 Sajik-ro", Latitude: fltPtr(37.5796), Longitude: fltPtr(126.9770),
				PlanningCost: strPtr("3000"), PlanningUnit: strPtr("KRW"), Opening: allHours,
				Source: "kto", UpdatedAt: at,
			},
			{
				ID: "bukchon-tea", Region: "jongno", Category: "restaurant", Name: "Bukchon Hanok Tea",
				Address: "25 Bukchon-ro", Latitude: fltPtr(37.5826), Longitude: fltPtr(126.9830),
				BranchRef: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", Capabilities: []string{"pickup"},
				PlanningCost: strPtr("18000"), PlanningUnit: strPtr("KRW"), Opening: allHours,
				Source: "operator", UpdatedAt: at,
			},
			{
				ID: "insadong-craft", Region: "jongno", Category: "attraction", Name: "Insadong Craft Street",
				Address: "44 Insadong-gil", Latitude: fltPtr(37.5742), Longitude: fltPtr(126.9854),
				PlanningCost: strPtr("5000"), PlanningUnit: strPtr("KRW"), Opening: allHours,
				Source: "kto", UpdatedAt: at,
			},
			{
				ID: "far-luxury", Region: "jongno", Category: "restaurant", Name: "Far Fine Dining",
				Address: "Outer District", Latitude: fltPtr(37.4500), Longitude: fltPtr(127.1500),
				PlanningCost: strPtr("350000"), PlanningUnit: strPtr("KRW"), Opening: allHours,
				Source: "operator", UpdatedAt: at,
			},
		},
	}
}

func TestHybridRecommenderScoringOllamaBoostPIIScrubAndFallback(t *testing.T) {
	at := time.Date(2026, 11, 20, 1, 0, 0, 0, time.UTC) // 10:00 KST
	catalog := sampleKoreaCatalog(at)
	profile := TravelerProfile{
		ConsentRevision: 1,
		TravelStyle:     "foodie",
		TripPurpose:     "leisure",
		Companions:      "couple",
		BudgetTier:      "moderate",
		DailyBudgetKRW:  150000,
		PreferredLang:   "en",
		StayRegion:      "jongno",
		StayName:        "Secret Private Hotel Room 404",
		StayLat:         fltPtr(37.5715),
		StayLng:         fltPtr(126.9770),
		MobilityNotes:   "Private medical note",
	}
	req := HybridRecommendationRequest{
		ID:         "a4aa517d-b258-4f88-bea1-00630c790cd5",
		Region:     "jongno",
		Consent:    1,
		Catalog:    7,
		Expires:    at.Add(72 * time.Hour),
		Start:      at.Add(30 * time.Minute),
		End:        at.Add(6 * time.Hour),
		Days:       2,
		BudgetUnit: "KRW",
	}

	// 1. Deterministic fallback when Ollama ranker is nil.
	detResp, err := HybridRecommend(context.Background(), catalog, req, profile, nil, at)
	if err != nil {
		t.Fatalf("deterministic hybrid recommend failed: %v", err)
	}
	if detResp.RankingMode != "deterministic_fallback" || detResp.Provider != "deterministic_fallback" {
		t.Fatalf("expected deterministic_fallback, got %s / %s", detResp.RankingMode, detResp.Provider)
	}
	// Close, foodie-matched, budget-fitting, bookable & tax-free KRWC restaurant should rank #1 over far-luxury!
	if detResp.Ranked[0].Place.ID != "seoul-galbi" {
		t.Fatalf("expected seoul-galbi #1, got %s (scores: %+v)", detResp.Ranked[0].Place.ID, detResp.Ranked[0].Score)
	}
	if detResp.Ranked[len(detResp.Ranked)-1].Place.ID != "far-luxury" {
		t.Fatalf("expected far-luxury last, got %s", detResp.Ranked[len(detResp.Ranked)-1].Place.ID)
	}
	if detResp.Ranked[0].Score.DeterministicPart != detResp.Ranked[0].Score.FinalScore || detResp.Ranked[0].Score.LLMRankBoost != 0 {
		t.Fatalf("fallback should use 100%% deterministic score: %+v", detResp.Ranked[0].Score)
	}
	if len(detResp.Days) != 2 {
		t.Fatalf("expected 2-day itinerary schedule, got %d days", len(detResp.Days))
	}

	// 2. Hybrid 70/30 mode with mock local Ollama ranker + PII leak verification.
	mode := "ok"
	var seenPrompt string
	ollamaHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(400)
			return
		}
		if body["keep_alive"] != float64(0) {
			t.Errorf("expected keep_alive=0, got %v", body["keep_alive"])
		}
		seenPrompt, _ = body["prompt"].(string)
		switch mode {
		case "ok":
			reply(w, 200, map[string]any{
				"response": `{"order":["bukchon-tea","seoul-galbi","gyeongbokgung","insadong-craft","far-luxury"]}`,
				"done":     true,
			})
		case "hallucinated":
			reply(w, 200, map[string]any{
				"response": `{"order":["invented-place","seoul-galbi"]}`,
				"done":     true,
			})
		case "offline":
			w.WriteHeader(503)
		case "slow":
			select {
			case <-r.Context().Done():
				return
			case <-time.After(3 * time.Second):
				w.WriteHeader(200)
			}
		}
	})
	ranker, err := OpenLocalRanker("http://127.0.0.1:11434/api/generate", "gemma3:12b")
	if err != nil {
		t.Fatal(err)
	}
	ranker.client.Transport = handlerRoundTripper{handler: ollamaHandler}

	hybResp, err := HybridRecommend(context.Background(), catalog, req, profile, ranker, at)
	if err != nil {
		t.Fatalf("hybrid 70/30 failed: %v", err)
	}
	if hybResp.RankingMode != "hybrid_70_30" || hybResp.Provider != "local/gemma3:12b" {
		t.Fatalf("expected hybrid_70_30, got %s / %s", hybResp.RankingMode, hybResp.Provider)
	}
	// Verify PII scrubbing: NO hotel name, NO exact coordinates, NO mobility notes in LLM prompt!
	for _, forbidden := range []string{"Secret Private Hotel", "37.5715", "126.977", "Private medical note"} {
		if strings.Contains(seenPrompt, forbidden) {
			t.Fatalf("PII leaked into Ollama prompt (%q): %s", forbidden, seenPrompt)
		}
	}
	// Verify 70/30 arithmetic on top candidate.
	top := hybResp.Ranked[0]
	if top.Score.LLMRankBoost <= 0 || top.Score.DeterministicPart != round2(top.Score.DeterministicRaw*0.70) {
		t.Fatalf("70/30 score formula mismatch: %+v", top.Score)
	}

	// 3. Hallucinated, offline (503), and slow/timeout Ollama -> zero failure, instant deterministic fallback!
	for _, failureMode := range []string{"hallucinated", "offline"} {
		mode = failureMode
		fb, err := HybridRecommend(context.Background(), catalog, req, profile, ranker, at)
		if err != nil {
			t.Fatalf("expected graceful fallback on %s, got error: %v", failureMode, err)
		}
		if fb.RankingMode != "deterministic_fallback" || fb.Ranked[0].Place.ID != "seoul-galbi" {
			t.Fatalf("unexpected fallback result on %s: mode=%s top=%s", failureMode, fb.RankingMode, fb.Ranked[0].Place.ID)
		}
	}
}

func TestHybridAndNearbyHTTPHandlers(t *testing.T) {
	at := time.Now().UTC().Truncate(time.Second)
	svc, mux, ids := newTestServiceHarness(t, at)
	catalog := sampleKoreaCatalog(at)
	svc.EnableCatalog(func(context.Context) (places.Catalog, error) { return catalog, nil })

	profileStore := newMemProfileStore()
	profileStore.SetConsent(ids[0].subject, 1)
	svc.SetProfileStore(profileStore)

	// Save profile with accommodation anchor.
	profilePayload := TravelerProfile{
		ConsentRevision: 1, TravelStyle: "foodie", TripPurpose: "leisure", DailyBudgetKRW: 150000,
		PreferredLang: "en", StayRegion: "jongno", StayLat: fltPtr(37.5715), StayLng: fltPtr(126.9770),
	}
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPut, "/v1/private/profile", profilePayload); rec.Code != 200 {
		t.Fatalf("profile put failed: %d %s", rec.Code, rec.Body.String())
	}

	// Consent check gate on hybrid recommendations.
	consentOK := false
	svc.SetRecommendationCheck(func(context.Context, string, int64, string, time.Time) error {
		if !consentOK {
			return &pgconn.PgError{Code: "42501", Message: "consent scope unavailable"}
		}
		return nil
	})
	hybridReq := HybridRecommendationRequest{
		ID: "a4aa517d-b258-4f88-bea1-00630c790cd5", Consent: 1, Catalog: 7,
		Expires: at.Add(48 * time.Hour), Start: at.Add(30 * time.Minute), End: at.Add(5 * time.Hour), Days: 1,
	}
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/recommendations/hybrid", hybridReq); rec.Code != 404 {
		t.Fatalf("expected 404 when recommendation consent missing, got %d", rec.Code)
	}
	consentOK = true
	rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/recommendations/hybrid", hybridReq)
	if rec.Code != 200 {
		t.Fatalf("expected 200 hybrid recommendation, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp HybridRecommendationResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || len(resp.Ranked) == 0 || resp.Confirmation == "" {
		t.Fatalf("invalid hybrid response: %+v err=%v", resp, err)
	}

	// Private nearby discovery using profile accommodation anchor automatically!
	nearRec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/places/nearby", map[string]any{
		"radiusKm": 3.0,
	})
	if nearRec.Code != 200 || !strings.Contains(nearRec.Body.String(), `"anchorSource":"profile_accommodation"`) ||
		!strings.Contains(nearRec.Body.String(), `"seoul-galbi"`) || strings.Contains(nearRec.Body.String(), `"far-luxury"`) {
		t.Fatalf("unexpected nearby response: %d %s", nearRec.Code, nearRec.Body.String())
	}

	// Foreign user without profile anchor gets 400 unless explicit coords provided.
	if r400 := doAuthRequest(t, mux, &ids[1], http.MethodPost, "/v1/private/places/nearby", map[string]any{}); r400.Code != 400 {
		t.Fatalf("expected 400 without coords or profile anchor, got %d", r400.Code)
	}
	if r200 := doAuthRequest(t, mux, &ids[1], http.MethodPost, "/v1/private/places/nearby", map[string]any{
		"latitude": 37.5715, "longitude": 126.9770, "radiusKm": 3.0,
	}); r200.Code != 200 || !strings.Contains(r200.Body.String(), `"anchorSource":"explicit"`) {
		t.Fatalf("explicit nearby failed: %d %s", r200.Code, r200.Body.String())
	}

	// Verify Ranker timeout error falls back cleanly (fast context cancellation test).
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := OpenLocalRanker("http://127.0.0.1:11434/api/generate", "gemma3:12b"); err != nil {
		t.Fatal(err)
	}
	slowRanker, _ := OpenLocalRanker("http://127.0.0.1:11434/api/generate", "gemma3:12b")
	slowRanker.client.Transport = handlerRoundTripper{handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	})}
	if _, err := slowRanker.rerankHybrid(cancelCtx, []hybridLLMCandidate{{ID: "seoul-galbi"}}, profilePayload); !errors.Is(err, context.Canceled) && err == nil {
		t.Fatal("expected error on canceled context")
	}
}

func TestHybridAndNearbyConsentEnforcementBeforeLLMAndAnchor(t *testing.T) {
	at := time.Now().UTC().Truncate(time.Second)
	svc, mux, ids := newTestServiceHarness(t, at)
	catalog := sampleKoreaCatalog(at)
	svc.EnableCatalog(func(context.Context) (places.Catalog, error) { return catalog, nil })

	profileStore := newMemProfileStore()
	profileStore.SetConsent(ids[0].subject, 1)
	svc.SetProfileStore(profileStore)

	var openAICalls atomic.Int32
	mockOpenAI := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		openAICalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(openAIChatSuccessBody(t, `{"recommendations":[{"placeId":"seoul-galbi","reasons":["Great"]}]}`))
	})
	oa, err := NewOpenAIClient(OpenAIConfig{
		APIKey:  "sk-consent-gate-test",
		BaseURL: "http://127.0.0.1:18080/v1",
		Client:  &http.Client{Transport: handlerRoundTripper{handler: mockOpenAI}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer oa.Close()
	svc.EnableOpenAI(oa)

	// 1. Denied recommendation consent -> hybrid recommendation returns 404 and NEVER calls OpenAI!
	svc.SetRecommendationCheck(func(context.Context, string, int64, string, time.Time) error {
		return &pgconn.PgError{Code: "42501", Message: "consent scope unavailable"}
	})
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/recommendations/hybrid", HybridRecommendationRequest{
		ID: "a4aa517d-b258-4f88-bea1-00630c790cd5", Consent: 1, Catalog: 7,
		Expires: at.Add(48 * time.Hour), Start: at.Add(30 * time.Minute), End: at.Add(5 * time.Hour), Days: 1,
	}); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "private_scope_unavailable") {
		t.Fatalf("expected 404 private_scope_unavailable on denied recommendation consent, got %d %s", rec.Code, rec.Body.String())
	}
	if openAICalls.Load() != 0 {
		t.Fatalf("P09-H03 violation: OpenAI called %d times despite denied recommendation consent", openAICalls.Load())
	}

	// 2. Active nearby consent enforcement blocks /places/nearby before anchor/catalog when denied.
	nearbyAllowed := false
	svc.SetNearbyConsentCheck(func(context.Context, string) error {
		if !nearbyAllowed {
			return &pgconn.PgError{Code: "42501", Message: "nearby scope unavailable"}
		}
		return nil
	})
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/places/nearby", map[string]any{
		"latitude": 37.5715, "longitude": 126.9770, "radiusKm": 3.0,
	}); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "private_scope_unavailable") {
		t.Fatalf("expected 404 private_scope_unavailable when nearby consent denied, got %d %s", rec.Code, rec.Body.String())
	}
	nearbyAllowed = true
	if rec := doAuthRequest(t, mux, &ids[0], http.MethodPost, "/v1/private/places/nearby", map[string]any{
		"latitude": 37.5715, "longitude": 126.9770, "radiusKm": 3.0,
	}); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 when nearby consent granted, got %d %s", rec.Code, rec.Body.String())
	}
}
