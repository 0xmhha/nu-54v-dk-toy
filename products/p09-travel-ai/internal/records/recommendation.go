package records

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/products/p09-travel-ai/internal/places"
)

type rankCandidate struct {
	ID       string `json:"id"`
	Category string `json:"category"`
}
type Ranker struct {
	client          *http.Client
	endpoint, model string
}

var localModel = regexp.MustCompile(`^[a-z0-9][a-z0-9_.:-]{0,80}$`)

func OpenLocalRanker(endpoint, model string) (*Ranker, error) {
	value, err := url.Parse(endpoint)
	if err != nil || value.Scheme != "http" || value.Hostname() != "127.0.0.1" || value.User != nil || value.RawQuery != "" ||
		value.Fragment != "" || value.Path != "/api/generate" || !localModel.MatchString(model) {
		return nil, errors.New("approved loopback ranker required")
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 60 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	return &Ranker{client, endpoint, model}, nil
}
func (r *Ranker) rank(ctx context.Context, candidates []rankCandidate, preference string) ([]string, error) {
	// Only approved public identifiers and a coarse category enter local inference.
	public, err := json.Marshal(struct {
		Candidates []rankCandidate `json:"publicCandidates"`
		Category   string          `json:"categoryPreference"`
	}{candidates, preference})
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(map[string]any{"model": r.model, "prompt": "Rank these public place IDs for the category preference. Use only listed IDs. Return JSON {\"order\":[\"id\"]}. Include every listed ID once. " + string(public),
		"stream": false, "format": "json", "keep_alive": 0, "options": map[string]any{"num_predict": 256, "temperature": 0}})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", r.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := r.client.Do(req)
	if err != nil {
		return nil, errors.New("local ranker unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New("local ranker unavailable")
	}
	var output struct {
		Response string `json:"response"`
		Done     bool   `json:"done"`
	}
	decoder := json.NewDecoder(io.LimitReader(res.Body, 65536))
	if err := decoder.Decode(&output); err != nil || !output.Done || len(output.Response) > 8192 {
		return nil, errors.New("inference incomplete")
	}
	var result struct {
		Order []string `json:"order"`
	}
	decoder = json.NewDecoder(bytes.NewBufferString(output.Response))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil {
		return nil, errors.New("invalid model candidate output")
	}
	if _, err := decoder.Token(); err != io.EOF || len(result.Order) == 0 || len(result.Order) > len(candidates) {
		return nil, errors.New("invalid model candidate output")
	}
	allowed := make(map[string]bool, len(candidates))
	for _, candidate := range candidates {
		allowed[candidate.ID] = true
	}
	for _, id := range result.Order {
		if !allowed[id] {
			return nil, errors.New("unknown or duplicate model candidate")
		}
		delete(allowed, id)
	}
	return result.Order, nil
}

type GeneratePlan struct {
	ID         string    `json:"id"`
	Region     string    `json:"region"`
	Preference string    `json:"preference"`
	Consent    int64     `json:"consentRevision"`
	Catalog    uint64    `json:"catalogVersion"`
	Expected   int64     `json:"expectedRevision"`
	Expires    time.Time `json:"expiresAt"`
	Start      time.Time `json:"start"`
	End        time.Time `json:"end"`
	Budget     string    `json:"budgetLimit"`
	BudgetUnit string    `json:"budgetUnit"`
}

func (s *Service) EnableLocalRanker(ranker *Ranker) { s.ranker = ranker }

func schedule(catalog places.Catalog, cmd GeneratePlan, order []string, now time.Time) (proposal, error) {
	plan := Plan{ID: cmd.ID, Consent: cmd.Consent, Catalog: cmd.Catalog, Expires: cmd.Expires, Budget: cmd.Budget, BudgetUnit: cmd.BudgetUnit}
	for _, id := range order {
		if len(plan.Stops) == 3 {
			break
		}
		begins := cmd.Start
		if n := len(plan.Stops); n > 0 {
			begins = plan.Stops[n-1].End.Add(45 * time.Minute)
		}
		for start := begins; !start.Add(45 * time.Minute).After(cmd.End); start = start.Add(15 * time.Minute) {
			trial := plan
			trial.Stops = append(append([]StopInput(nil), plan.Stops...), StopInput{Place: id, Start: start, End: start.Add(45 * time.Minute)})
			if _, err := validatePlan(catalog, trial, now); err == nil {
				plan = trial
				break
			}
		}
	}
	return validatePlan(catalog, plan, now)
}

func (s *Service) recommendationAllowed(ctx context.Context, subject string, revision int64, id string, until time.Time) error {
	if s.recCheck != nil {
		return s.recCheck(ctx, subject, revision, id, until)
	}
	var expires time.Time
	if err := s.pool.QueryRow(ctx, `SELECT travel_private.recommendation_allowed($1,$2,$3)`, subject, revision, id).Scan(&expires); err != nil {
		return err
	}
	if until.After(expires) {
		return errors.New("recommendation scope unavailable")
	}
	return nil
}

func (s *Service) generateItinerary(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.principal(r)
	if !ok || actor.Role != "private-user" || s.content == nil || s.catalog == nil || s.ranker == nil || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	var cmd GeneratePlan
	now := time.Now()
	budgetOK := func() bool {
		v, err := strconv.ParseUint(cmd.Budget, 10, 64)
		return err == nil && v > 0 && strconv.FormatUint(v, 10) == cmd.Budget
	}
	if !strictBody(w, r, 8192, &cmd) || !uuid.MatchString(cmd.ID) || !placeCode.MatchString(cmd.Region) ||
		(cmd.Preference != "all" && cmd.Preference != "restaurant" && cmd.Preference != "attraction") || cmd.Consent < 1 || cmd.Expected < 0 ||
		cmd.Consent > 9007199254740991 || cmd.Expected >= 9007199254740991 || !budgetOK() || (cmd.BudgetUnit != "KRW" && cmd.BudgetUnit != "TestUSDC") ||
		cmd.Start.Before(now) || cmd.End.Sub(cmd.Start) < 45*time.Minute || cmd.End.Sub(cmd.Start) > 24*time.Hour || cmd.End.After(cmd.Expires) {
		reply(w, 400, map[string]string{"error": "invalid_recommendation"})
		return
	}
	ctx := r.Context()
	allowed := func() error {
		return s.recommendationAllowed(ctx, actor.Subject, cmd.Consent, cmd.ID, cmd.Expires)
	}
	if err := allowed(); err != nil {
		authFailure(w, err)
		return
	}
	catalog, err := s.catalog(ctx)
	if err != nil || catalog.Version != cmd.Catalog {
		reply(w, 409, map[string]string{"error": "catalog_needs_comparison"})
		return
	}
	var candidates []rankCandidate
	localCatalog := places.Catalog{Version: catalog.Version}
	for _, place := range catalog.Places {
		if !places.RegionMatches(cmd.Region, place.Region) || len(place.Opening) == 0 || place.PlanningUnit == nil || *place.PlanningUnit != cmd.BudgetUnit || place.PlanningCost == nil {
			continue
		}
		for start := cmd.Start; !start.Add(45 * time.Minute).After(cmd.End); start = start.Add(15 * time.Minute) {
			one := []StopInput{{Place: place.ID, Start: start, End: start.Add(45 * time.Minute)}}
			mini := places.Catalog{Version: catalog.Version, Places: []places.Place{place}}
			plan := Plan{ID: cmd.ID, Consent: cmd.Consent, Catalog: cmd.Catalog, Expires: cmd.Expires, Budget: cmd.Budget, BudgetUnit: cmd.BudgetUnit, Stops: one}
			if _, err := validatePlan(mini, plan, now); err == nil {
				localCatalog.Places = append(localCatalog.Places, place)
				candidates = append(candidates, rankCandidate{place.ID, place.Category})
				break
			}
		}
		if len(candidates) == 12 {
			break
		}
	}
	if len(candidates) == 0 {
		reply(w, 409, map[string]string{"error": "no_open_public_places"})
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(65 * time.Second))
	if err := allowed(); err != nil {
		authFailure(w, err)
		return
	}
	if !s.stillAuthorized(r, actor) {
		http.NotFound(w, r)
		return
	}
	ordered, err := s.ranker.rank(ctx, candidates, cmd.Preference)
	if authErr := allowed(); authErr != nil {
		authFailure(w, authErr)
		return
	}
	if err != nil {
		reply(w, 503, map[string]string{"error": "local_provider_unavailable"})
		return
	}
	proposed, err := schedule(localCatalog, cmd, ordered, now)
	if err != nil {
		reply(w, 409, map[string]string{"error": "no_valid_generated_itinerary"})
		return
	}
	raw, err := json.Marshal(proposed)
	if err != nil {
		authFailure(w, err)
		return
	}
	if err := allowed(); err != nil {
		authFailure(w, err)
		return
	}
	code := s.content.dedup(actor.Subject+":itinerary:"+cmd.ID+":"+strconv.FormatInt(cmd.Expected, 10), raw)
	reply(w, 200, struct {
		Preview  proposal `json:"preview"`
		Code     string   `json:"confirmation"`
		Provider string   `json:"provider"`
	}{
		proposed, base64.RawURLEncoding.EncodeToString(code), "local/" + s.ranker.model,
	})
}

const (
	hybridLLMTimeout     = 1500 * time.Millisecond
	hybridTopKForLLM     = 12
	hybridMaxDays        = 7
	hybridDeterministicW = 0.70
	hybridLLMBoostMax    = 30.0
)

// HybridRecommendationRequest configures multi-factor deterministic + optional Ollama recommendations.
type HybridRecommendationRequest struct {
	ID              string           `json:"id"`
	Region          string           `json:"region,omitempty"`
	Consent         int64            `json:"consentRevision"`
	Catalog         uint64           `json:"catalogVersion"`
	Expected        int64            `json:"expectedRevision"`
	Expires         time.Time        `json:"expiresAt"`
	Start           time.Time        `json:"start"`
	End             time.Time        `json:"end"`
	Days            int              `json:"days,omitempty"`
	Budget          string           `json:"budgetLimit,omitempty"`
	BudgetUnit      string           `json:"budgetUnit,omitempty"`
	Preference      string           `json:"preference,omitempty"`
	Profile         *TravelerProfile `json:"profile,omitempty"`
	TaxFreeBranches []string         `json:"taxFreeBranches,omitempty"`
	MaxResults      int              `json:"maxResults,omitempty"`
}

// ScoreBreakdown exposes transparent scoring components (70% deterministic + 30% optional LLM boost).
type ScoreBreakdown struct {
	DistanceScore     float64 `json:"distanceScore"`
	StyleAffinity     float64 `json:"styleAffinity"`
	BudgetFit         float64 `json:"budgetFit"`
	BookingAndHours   float64 `json:"bookingAndHours"`
	TaxFreeAndKRWC    float64 `json:"taxFreeAndKrwc"`
	DeterministicRaw  float64 `json:"deterministicRaw"`
	DeterministicPart float64 `json:"deterministicPart"`
	LLMRankBoost      float64 `json:"llmRankBoost"`
	FinalScore        float64 `json:"finalScore"`
}

// RankedPlace pairs a published place with its hybrid score breakdown and explanation reasons.
type RankedPlace struct {
	Place           places.Place   `json:"place"`
	DistanceKm      *float64       `json:"distanceKm,omitempty"`
	KRWCPrepayReady bool           `json:"krwcPrepayReady"`
	TaxFreeEligible bool           `json:"taxFreeEligible"`
	Score           ScoreBreakdown `json:"score"`
	Reasons         []string       `json:"reasons"`
}

// DayItinerary represents one day in a multi-day recommended itinerary.
type DayItinerary struct {
	Day       int          `json:"day"`
	Date      string       `json:"date"`
	Stops     []StopInput  `json:"stops"`
	Details   []stopDetail `json:"details"`
	Projected string       `json:"projectedCost,omitempty"`
}

// HybridRecommendationResponse returns ranked places, optional multi-day schedule, and preview confirmation.
type HybridRecommendationResponse struct {
	CatalogVersion uint64         `json:"catalogVersion"`
	RankingMode    string         `json:"rankingMode"`
	Provider       string         `json:"provider"`
	Ranked         []RankedPlace  `json:"ranked"`
	Days           []DayItinerary `json:"days,omitempty"`
	Preview        *proposal      `json:"preview,omitempty"`
	Confirmation   string         `json:"confirmation,omitempty"`
}

type hybridLLMCandidate struct {
	ID           string `json:"id"`
	Category     string `json:"category"`
	DistanceBand string `json:"distanceBand"`
	BudgetBand   string `json:"budgetBand"`
	Bookable     bool   `json:"bookable"`
	TaxFree      bool   `json:"taxFree"`
}

func (r *Ranker) rerankHybrid(ctx context.Context, candidates []hybridLLMCandidate, profile TravelerProfile) ([]string, error) {
	if r == nil || len(candidates) == 0 {
		return nil, errors.New("local ranker unavailable")
	}
	llmCtx, cancel := context.WithTimeout(ctx, hybridLLMTimeout)
	defer cancel()
	// Strictly PII-scrubbed payload: coarse anonymous preferences and public candidate bands only.
	payload, err := json.Marshal(struct {
		Candidates []hybridLLMCandidate `json:"publicCandidates"`
		Style      string               `json:"travelStyle"`
		Purpose    string               `json:"tripPurpose"`
		Companions string               `json:"companions"`
		BudgetTier string               `json:"budgetTier"`
	}{
		Candidates: candidates,
		Style:      profile.TravelStyle,
		Purpose:    profile.TripPurpose,
		Companions: profile.Companions,
		BudgetTier: profile.BudgetTier,
	})
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(map[string]any{
		"model":      r.model,
		"prompt":     "Rank these public place IDs for the anonymous travel style and trip purpose. Use ONLY listed IDs, each at most once. Return JSON {\"order\":[\"id\"]}. " + string(payload),
		"stream":     false,
		"format":     "json",
		"keep_alive": 0,
		"options":    map[string]any{"num_predict": 256, "temperature": 0},
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(llmCtx, http.MethodPost, r.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := r.client.Do(req)
	if err != nil {
		return nil, errors.New("local ranker unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New("local ranker unavailable")
	}
	var output struct {
		Response string `json:"response"`
		Done     bool   `json:"done"`
	}
	decoder := json.NewDecoder(io.LimitReader(res.Body, 65536))
	if err := decoder.Decode(&output); err != nil || !output.Done || len(output.Response) > 8192 {
		return nil, errors.New("inference incomplete")
	}
	var result struct {
		Order []string `json:"order"`
	}
	decoder = json.NewDecoder(bytes.NewBufferString(output.Response))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil {
		return nil, errors.New("invalid model candidate output")
	}
	if _, err := decoder.Token(); err != io.EOF || len(result.Order) == 0 || len(result.Order) > len(candidates) {
		return nil, errors.New("invalid model candidate output")
	}
	allowed := make(map[string]bool, len(candidates))
	for _, c := range candidates {
		allowed[c.ID] = true
	}
	for _, id := range result.Order {
		if !allowed[id] {
			return nil, errors.New("unknown or duplicate model candidate")
		}
		delete(allowed, id)
	}
	return result.Order, nil
}

// ScorePlaceDeterministic computes the Stage-1 0..100 deterministic multi-factor score for a place.
func ScorePlaceDeterministic(
	p places.Place,
	profile TravelerProfile,
	start, end time.Time,
	preference string,
	taxFreeBranches map[string]bool,
) RankedPlace {
	reasons := make([]string, 0, 6)
	var distPtr *float64
	var distScore float64

	if profile.StayLat != nil && profile.StayLng != nil && p.Latitude != nil && p.Longitude != nil {
		d := places.HaversineKm(*profile.StayLat, *profile.StayLng, *p.Latitude, *p.Longitude)
		rounded := math.Round(d*1000) / 1000
		distPtr = &rounded
		switch {
		case d <= 0.5:
			distScore = 30
			reasons = append(reasons, "walkable_from_stay")
		case d <= 2.0:
			distScore = 30 - (d-0.5)*4.0
			reasons = append(reasons, "near_accommodation")
		case d <= 10.0:
			distScore = 24 - (d-2.0)*2.0
		case d <= 25.0:
			distScore = math.Max(0, 8.0-(d-10.0)*0.53)
		default:
			distScore = 0
		}
	} else if profile.StayRegion != "" && places.RegionMatches(profile.StayRegion, p.Region) {
		distScore = 22
		reasons = append(reasons, "same_stay_region")
	} else {
		distScore = 15
	}

	styleScore := scoreStyleAffinity(p, profile, preference)
	if styleScore >= 20 {
		reasons = append(reasons, "matches_travel_style")
	}

	dailyBudget := profile.DailyBudgetKRW
	if dailyBudget <= 0 {
		dailyBudget = defaultDailyBudgetKRW
	}
	budgetScore := scoreBudgetFit(p, uint64(dailyBudget))
	if budgetScore >= 16 {
		reasons = append(reasons, "fits_daily_budget")
	}

	bookable := slices.Contains(p.Capabilities, "booking")
	pickup := slices.Contains(p.Capabilities, "pickup")
	krwcReady := p.BranchRef != "" && len(p.Capabilities) > 0
	taxFree := places.IsTaxFreeEligible(p, taxFreeBranches)

	var bookingAndHours float64
	if hasOpeningSlot(p, start, end) {
		bookingAndHours += 9
		reasons = append(reasons, "open_in_window")
	}
	if krwcReady && bookable {
		bookingAndHours += 6
		reasons = append(reasons, "krwc_escrow_bookable")
	} else if krwcReady && pickup {
		bookingAndHours += 4
		reasons = append(reasons, "krwc_pickup_ready")
	}

	var taxAndKRWC float64
	if krwcReady {
		taxAndKRWC += 5
	}
	if taxFree {
		taxAndKRWC += 5
		reasons = append(reasons, "instant_tax_free_eligible")
	}

	raw := clamp100(round2(distScore + styleScore + budgetScore + bookingAndHours + taxAndKRWC))
	return RankedPlace{
		Place:           p,
		DistanceKm:      distPtr,
		KRWCPrepayReady: krwcReady,
		TaxFreeEligible: taxFree,
		Score: ScoreBreakdown{
			DistanceScore:     round2(distScore),
			StyleAffinity:     round2(styleScore),
			BudgetFit:         round2(budgetScore),
			BookingAndHours:   round2(bookingAndHours),
			TaxFreeAndKRWC:    round2(taxAndKRWC),
			DeterministicRaw:  raw,
			DeterministicPart: raw,
			LLMRankBoost:      0,
			FinalScore:        raw,
		},
		Reasons: reasons,
	}
}

func scoreStyleAffinity(p places.Place, profile TravelerProfile, preference string) float64 {
	var score float64 = 14
	if preference == "restaurant" {
		if p.Category == "restaurant" {
			score = 22
		} else {
			score = 8
		}
	} else if preference == "attraction" {
		if p.Category == "attraction" {
			score = 22
		} else {
			score = 8
		}
	} else {
		switch profile.TravelStyle {
		case "foodie":
			if p.Category == "restaurant" {
				score = 24
			} else {
				score = 11
			}
		case "culture", "nature", "relaxing":
			if p.Category == "attraction" {
				score = 24
			} else {
				score = 13
			}
		case "shopping", "trendy":
			if p.BranchRef != "" && len(p.Capabilities) > 0 {
				score = 23
			} else {
				score = 14
			}
		case "nightlife":
			if p.Category == "restaurant" || hasEveningOpening(p) {
				score = 22
			} else {
				score = 12
			}
		case "family":
			if p.Category == "attraction" || slices.Contains(p.Capabilities, "booking") {
				score = 22
			} else {
				score = 15
			}
		default: // balanced
			score = 19
		}
	}

	switch profile.TripPurpose {
	case "honeymoon":
		if slices.Contains(p.Capabilities, "booking") {
			score += 2
		}
	case "business":
		if p.Category == "restaurant" && slices.Contains(p.Capabilities, "booking") {
			score += 2
		}
	case "family":
		if p.Category == "attraction" {
			score += 2
		}
	case "solo":
		if slices.Contains(p.Capabilities, "pickup") || p.Category == "attraction" {
			score += 1.5
		}
	}
	if score > 25 {
		score = 25
	}
	return score
}

func scoreBudgetFit(p places.Place, dailyBudgetKRW uint64) float64 {
	cost, ok := places.ParseKRWCost(p)
	if !ok {
		return 10
	}
	if cost == 0 {
		return 20
	}
	if dailyBudgetKRW == 0 {
		return 10
	}
	// Exact integer ratio checks without floating-point money drift.
	switch {
	case cost*4 <= dailyBudgetKRW: // <= 25% of daily budget
		return 20
	case cost*2 <= dailyBudgetKRW: // <= 50% of daily budget
		return 16
	case cost*5 <= dailyBudgetKRW*4: // <= 80% of daily budget
		return 10
	case cost <= dailyBudgetKRW:
		return 5
	default:
		return 0
	}
}

func hasOpeningSlot(p places.Place, start, end time.Time) bool {
	if len(p.Opening) == 0 || !end.After(start) {
		return false
	}
	if end.Sub(start) < 45*time.Minute {
		return isOpenAt(p, start, end)
	}
	for slot := start; !slot.Add(45 * time.Minute).After(end); slot = slot.Add(15 * time.Minute) {
		if isOpenAt(p, slot, slot.Add(45*time.Minute)) {
			return true
		}
	}
	return false
}

func isOpenAt(p places.Place, slotStart, slotEnd time.Time) bool {
	for _, interval := range p.Opening {
		zone, err := time.LoadLocation(interval.Timezone)
		if err != nil {
			continue
		}
		s, e := slotStart.In(zone), slotEnd.In(zone)
		if int(s.Weekday()) == interval.Weekday && s.YearDay() == e.YearDay() &&
			s.Format("15:04") >= interval.Opens && e.Format("15:04") <= interval.Closes {
			return true
		}
	}
	return false
}

func hasEveningOpening(p places.Place) bool {
	for _, interval := range p.Opening {
		if interval.Closes >= "20:00" {
			return true
		}
	}
	return false
}

func distanceBand(km *float64) string {
	if km == nil {
		return "unknown"
	}
	switch {
	case *km <= 1.2:
		return "walkable"
	case *km <= 6.0:
		return "short-ride"
	default:
		return "far"
	}
}

func budgetBand(p places.Place, dailyBudgetKRW int64) string {
	cost, ok := places.ParseKRWCost(p)
	if !ok {
		return "unknown"
	}
	if cost == 0 {
		return "free"
	}
	if dailyBudgetKRW <= 0 {
		dailyBudgetKRW = defaultDailyBudgetKRW
	}
	budget := uint64(dailyBudgetKRW)
	switch {
	case cost*4 <= budget:
		return "low"
	case cost*2 <= budget:
		return "mid"
	default:
		return "high"
	}
}

// HybridRecommend executes Stage-1 deterministic scoring (70%) + Stage-2 optional local Ollama
// reranker boost (30%) with seamless 100% deterministic fallback when Ollama is offline or slow.
func HybridRecommend(
	ctx context.Context,
	catalog places.Catalog,
	req HybridRecommendationRequest,
	profile TravelerProfile,
	ranker *Ranker,
	now time.Time,
) (HybridRecommendationResponse, error) {
	return HybridRecommendWithAI(ctx, catalog, req, profile, ranker, nil, now)
}

// HybridRecommendWithAI executes Stage-1 deterministic scoring (70%) + Stage-2 AI reranking (30%)
// with strict precedence: OpenAIClient -> local Ollama Ranker -> deterministic fallback.
func HybridRecommendWithAI(
	ctx context.Context,
	catalog places.Catalog,
	req HybridRecommendationRequest,
	profile TravelerProfile,
	ranker *Ranker,
	openAI *OpenAIClient,
	now time.Time,
) (HybridRecommendationResponse, error) {
	if req.Preference != "" && req.Preference != "all" && req.Preference != "restaurant" && req.Preference != "attraction" {
		return HybridRecommendationResponse{}, errors.New("invalid preference")
	}
	if req.Region != "" && !placeCode.MatchString(req.Region) {
		return HybridRecommendationResponse{}, errors.New("invalid region")
	}
	days := req.Days
	if days <= 0 {
		days = 1
	}
	if days > hybridMaxDays {
		days = hybridMaxDays
	}
	maxResults := req.MaxResults
	if maxResults <= 0 {
		maxResults = hybridTopKForLLM
	}
	if maxResults > 50 {
		maxResults = 50
	}
	taxFreeSet := make(map[string]bool, len(req.TaxFreeBranches))
	for _, b := range req.TaxFreeBranches {
		taxFreeSet[b] = true
	}
	if len(taxFreeSet) == 0 {
		taxFreeSet = nil
	}

	scored := make([]RankedPlace, 0, len(catalog.Places))
	for _, p := range catalog.Places {
		if req.Region != "" && !places.RegionMatches(req.Region, p.Region) {
			continue
		}
		if req.Preference != "" && req.Preference != "all" && p.Category != "" && p.Category != req.Preference {
			continue
		}
		scored = append(scored, ScorePlaceDeterministic(p, profile, req.Start, req.End, req.Preference, taxFreeSet))
	}
	if len(scored) == 0 {
		return HybridRecommendationResponse{}, errors.New("no_matching_public_places")
	}
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].Score.DeterministicRaw != scored[j].Score.DeterministicRaw {
			return scored[i].Score.DeterministicRaw > scored[j].Score.DeterministicRaw
		}
		return scored[i].Place.ID < scored[j].Place.ID
	})

	resp := HybridRecommendationResponse{
		CatalogVersion: catalog.Version,
		RankingMode:    "deterministic_fallback",
		Provider:       "deterministic_fallback",
	}

	// Stage 2: PII-scrubbed AI reranking on top-K candidates (OpenAI -> local Ollama -> deterministic).
	topN := min(len(scored), hybridTopKForLLM)
	usedAI := false
	if openAI != nil && topN > 0 {
		if items, err := openAI.RerankRecommendations(ctx, scored[:topN], profile); err == nil && len(items) > 0 {
			boostByID := make(map[string]float64, len(items))
			reasonsByID := make(map[string][]string, len(items))
			total := float64(len(items))
			for idx, item := range items {
				boostByID[item.PlaceID] = round2(hybridLLMBoostMax * (total - float64(idx)) / total)
				reasonsByID[item.PlaceID] = item.Reasons
			}
			for i := range scored {
				detPart := round2(scored[i].Score.DeterministicRaw * hybridDeterministicW)
				boost := boostByID[scored[i].Place.ID]
				scored[i].Score.DeterministicPart = detPart
				scored[i].Score.LLMRankBoost = boost
				scored[i].Score.FinalScore = clamp100(round2(detPart + boost))
				if aiReasons := reasonsByID[scored[i].Place.ID]; len(aiReasons) > 0 {
					merged := make([]string, 0, maxOpenAIReasonsPerPlace)
					seenReason := make(map[string]bool, maxOpenAIReasonsPerPlace)
					addReason := func(text string) {
						text = strings.TrimSpace(text)
						if text == "" || seenReason[text] || len(merged) >= maxOpenAIReasonsPerPlace {
							return
						}
						seenReason[text] = true
						merged = append(merged, text)
					}
					for _, r := range aiReasons {
						addReason(r)
					}
					for _, r := range scored[i].Reasons {
						addReason(r)
					}
					scored[i].Reasons = merged
				}
			}
			sort.Slice(scored, func(i, j int) bool {
				if scored[i].Score.FinalScore != scored[j].Score.FinalScore {
					return scored[i].Score.FinalScore > scored[j].Score.FinalScore
				}
				return scored[i].Place.ID < scored[j].Place.ID
			})
			resp.RankingMode = "hybrid_70_30"
			resp.Provider = "openai"
			usedAI = true
		}
	}
	if !usedAI && ranker != nil && topN > 0 {
		llmCandidates := make([]hybridLLMCandidate, topN)
		for i := 0; i < topN; i++ {
			item := scored[i]
			llmCandidates[i] = hybridLLMCandidate{
				ID:           item.Place.ID,
				Category:     item.Place.Category,
				DistanceBand: distanceBand(item.DistanceKm),
				BudgetBand:   budgetBand(item.Place, profile.DailyBudgetKRW),
				Bookable:     slices.Contains(item.Place.Capabilities, "booking"),
				TaxFree:      item.TaxFreeEligible,
			}
		}
		if order, err := ranker.rerankHybrid(ctx, llmCandidates, profile); err == nil && len(order) > 0 {
			boostByID := make(map[string]float64, len(order))
			total := float64(len(order))
			for idx, id := range order {
				boostByID[id] = round2(hybridLLMBoostMax * (total - float64(idx)) / total)
			}
			for i := range scored {
				detPart := round2(scored[i].Score.DeterministicRaw * hybridDeterministicW)
				boost := boostByID[scored[i].Place.ID]
				scored[i].Score.DeterministicPart = detPart
				scored[i].Score.LLMRankBoost = boost
				scored[i].Score.FinalScore = clamp100(round2(detPart + boost))
			}
			sort.Slice(scored, func(i, j int) bool {
				if scored[i].Score.FinalScore != scored[j].Score.FinalScore {
					return scored[i].Score.FinalScore > scored[j].Score.FinalScore
				}
				return scored[i].Place.ID < scored[j].Place.ID
			})
			resp.RankingMode = "hybrid_70_30"
			resp.Provider = "local/" + ranker.model
		}
	}

	if len(scored) > maxResults {
		scored = scored[:maxResults]
	}
	resp.Ranked = scored

	// Build multi-day itinerary schedule if valid window and plan metadata are supplied.
	if uuid.MatchString(req.ID) && !req.Start.IsZero() && req.End.After(req.Start) && req.Expires.After(now) {
		budget := req.Budget
		if budget == "" {
			daily := profile.DailyBudgetKRW
			if daily <= 0 {
				daily = defaultDailyBudgetKRW
			}
			budget = strconv.FormatInt(daily, 10)
		}
		budgetUnit := req.BudgetUnit
		if budgetUnit == "" {
			budgetUnit = "KRW"
		}
		orderedIDs := make([]string, len(scored))
		for i, item := range scored {
			orderedIDs[i] = item.Place.ID
		}
		used := make(map[string]bool)
		windowDur := req.End.Sub(req.Start)
		if windowDur > 24*time.Hour {
			windowDur = 10 * time.Hour
		}
		for dayIdx := 0; dayIdx < days; dayIdx++ {
			dayStart := req.Start.Add(time.Duration(dayIdx) * 24 * time.Hour)
			dayEnd := dayStart.Add(windowDur)
			if dayEnd.After(req.Expires) {
				break
			}
			remaining := make([]string, 0, len(orderedIDs))
			for _, id := range orderedIDs {
				if !used[id] {
					remaining = append(remaining, id)
				}
			}
			if len(remaining) == 0 {
				break
			}
			cmd := GeneratePlan{
				ID: req.ID, Region: req.Region, Preference: req.Preference,
				Consent: req.Consent, Catalog: catalog.Version, Expected: req.Expected,
				Expires: req.Expires, Start: dayStart, End: dayEnd,
				Budget: budget, BudgetUnit: budgetUnit,
			}
			if proposed, err := schedule(catalog, cmd, remaining, now); err == nil && len(proposed.Stops) > 0 {
				for _, stop := range proposed.Stops {
					used[stop.Place] = true
				}
				resp.Days = append(resp.Days, DayItinerary{
					Day:       dayIdx + 1,
					Date:      dayStart.UTC().Format("2006-01-02"),
					Stops:     proposed.Stops,
					Details:   proposed.Details,
					Projected: proposed.Projected,
				})
				if dayIdx == 0 {
					copyProposal := proposed
					resp.Preview = &copyProposal
				}
			}
		}
	}
	return resp, nil
}

func (s *Service) hybridRecommendHandler(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.principal(r)
	if !ok || actor.Role != "private-user" || s.catalog == nil || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	var req HybridRecommendationRequest
	now := s.now()
	if !strictBody(w, r, 16384, &req) || !uuid.MatchString(req.ID) || req.Consent < 1 || req.Consent > maxConsentRevision ||
		req.Expected < 0 || req.Expected >= maxConsentRevision || req.Start.Before(now) ||
		req.End.Sub(req.Start) < 45*time.Minute || req.End.After(req.Expires) {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid_recommendation"})
		return
	}
	if req.Budget != "" {
		v, err := strconv.ParseUint(req.Budget, 10, 64)
		if err != nil || v == 0 || strconv.FormatUint(v, 10) != req.Budget {
			reply(w, http.StatusBadRequest, map[string]string{"error": "invalid_recommendation"})
			return
		}
	}
	if req.BudgetUnit != "" && req.BudgetUnit != "KRW" && req.BudgetUnit != "TestUSDC" {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid_recommendation"})
		return
	}
	ctx := r.Context()
	if err := s.recommendationAllowed(ctx, actor.Subject, req.Consent, req.ID, req.Expires); err != nil {
		authFailure(w, err)
		return
	}
	catalog, err := s.catalog(ctx)
	if err != nil || (req.Catalog != 0 && catalog.Version != req.Catalog) {
		reply(w, http.StatusConflict, map[string]string{"error": "catalog_needs_comparison"})
		return
	}
	var profile TravelerProfile
	if req.Profile != nil {
		profile = *req.Profile
		if profile.ConsentRevision == 0 {
			profile.ConsentRevision = req.Consent
		}
		if err := profile.NormalizeAndValidate(); err != nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": "invalid_profile"})
			return
		}
	} else if stored, found, err := s.loadProfile(ctx, actor.Subject); err == nil && found {
		profile = stored
	} else {
		profile = TravelerProfile{
			ConsentRevision: req.Consent,
			TravelStyle:     "balanced",
			TripPurpose:     "leisure",
			Companions:      "solo",
			BudgetTier:      "moderate",
			DailyBudgetKRW:  defaultDailyBudgetKRW,
			PreferredLang:   "en",
		}
	}
	if req.Region == "" && profile.StayRegion != "" {
		req.Region = profile.StayRegion
	}
	if !s.stillAuthorized(r, actor) {
		http.NotFound(w, r)
		return
	}
	resp, err := HybridRecommendWithAI(WithOpenAISubject(ctx, actor.Subject), catalog, req, profile, s.ranker, s.openAI, now)
	if authErr := s.recommendationAllowed(ctx, actor.Subject, req.Consent, req.ID, req.Expires); authErr != nil {
		authFailure(w, authErr)
		return
	}
	if err != nil {
		reply(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if resp.Preview != nil && s.content != nil {
		if raw, mErr := json.Marshal(resp.Preview); mErr == nil {
			code := s.content.dedup(actor.Subject+":itinerary:"+req.ID+":"+strconv.FormatInt(req.Expected, 10), raw)
			resp.Confirmation = base64.RawURLEncoding.EncodeToString(code)
		}
	}
	reply(w, http.StatusOK, resp)
}

type nearbyPlacesRequest struct {
	Latitude        *float64 `json:"latitude,omitempty"`
	Longitude       *float64 `json:"longitude,omitempty"`
	RadiusKm        float64  `json:"radiusKm,omitempty"`
	Region          string   `json:"region,omitempty"`
	Category        string   `json:"category,omitempty"`
	Capability      string   `json:"capability,omitempty"`
	MaxCostKRW      *uint64  `json:"maxCostKrw,omitempty"`
	TaxFreeBranches []string `json:"taxFreeBranches,omitempty"`
	Limit           int      `json:"limit,omitempty"`
}

func (s *Service) verifyNearbyConsent(ctx context.Context, subject string) error {
	if s.nearbyConsentCheck != nil {
		return s.nearbyConsentCheck(ctx, subject)
	}
	if s.pool != nil {
		return s.verifyAnyActiveConsent(ctx, subject, "location", "recommendation")
	}
	return nil
}

func (s *Service) nearbyPlacesHandler(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.principal(r)
	if !ok || actor.Role != "private-user" || s.catalog == nil || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	var req nearbyPlacesRequest
	if !strictBody(w, r, 4096, &req) {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid_nearby_query"})
		return
	}
	if (req.Latitude == nil) != (req.Longitude == nil) {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid_nearby_query"})
		return
	}
	ctx := r.Context()
	if err := s.verifyNearbyConsent(ctx, actor.Subject); err != nil {
		authFailure(w, err)
		return
	}
	anchorSource := "explicit"
	var lat, lng float64
	if req.Latitude != nil {
		lat, lng = *req.Latitude, *req.Longitude
	} else {
		profile, found, err := s.loadProfile(ctx, actor.Subject)
		if err != nil {
			authFailure(w, err)
			return
		}
		if !found || profile.StayLat == nil || profile.StayLng == nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": "anchor_coordinates_required"})
			return
		}
		lat, lng = *profile.StayLat, *profile.StayLng
		anchorSource = "profile_accommodation"
		if req.Region == "" && profile.StayRegion != "" {
			req.Region = profile.StayRegion
		}
	}
	catalog, err := s.catalog(ctx)
	if err != nil {
		authFailure(w, err)
		return
	}
	var tf map[string]bool
	if len(req.TaxFreeBranches) > 0 {
		tf = make(map[string]bool, len(req.TaxFreeBranches))
		for _, b := range req.TaxFreeBranches {
			tf[strings.TrimSpace(b)] = true
		}
	}
	foundPlaces, err := catalog.NearbyWithTaxFree(places.NearbyQuery{
		Latitude:   lat,
		Longitude:  lng,
		RadiusKm:   req.RadiusKm,
		Region:     req.Region,
		Category:   req.Category,
		Capability: req.Capability,
		MaxCostKRW: req.MaxCostKRW,
		Limit:      req.Limit,
	}, tf)
	if err != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid_nearby_query"})
		return
	}
	reply(w, http.StatusOK, map[string]any{
		"catalogVersion": catalog.Version,
		"anchorSource":   anchorSource,
		"count":          len(foundPlaces),
		"places":         foundPlaces,
	})
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func clamp100(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
