package records

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/0xmhha/nu-54v-dk-toy/products/p09-travel-ai/internal/places"
	"github.com/jackc/pgx/v5"
)

var (
	countryCodePattern = regexp.MustCompile(`^[A-Z]{2}$`)
	profileTagPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

	validTravelStyles = map[string]bool{
		"foodie": true, "culture": true, "shopping": true, "nature": true,
		"nightlife": true, "family": true, "balanced": true, "trendy": true, "relaxing": true,
	}
	validTripPurposes = map[string]bool{
		"leisure": true, "business": true, "medical": true, "transit": true,
		"study": true, "honeymoon": true, "family": true, "solo": true,
	}
	validCompanions = map[string]bool{
		"solo": true, "couple": true, "family": true, "friends": true,
	}
	validBudgetTiers = map[string]bool{
		"budget": true, "moderate": true, "premium": true, "luxury": true,
	}
	validLanguages = map[string]bool{
		"ko": true, "en": true, "ja": true, "zh": true,
	}
)

const (
	defaultDailyBudgetKRW int64 = 150000
	maxDailyBudgetKRW     int64 = 50000000
	maxConsentRevision    int64 = 9007199254740991
	maxTripSpan                 = 90 * 24 * time.Hour
)

// TravelerProfile stores private, consent-gated traveler preferences and accommodation anchor.
type TravelerProfile struct {
	ConsentRevision    int64      `json:"consentRevision"`
	TravelStyle        string     `json:"travelStyle"`
	TripPurpose        string     `json:"tripPurpose"`
	Companions         string     `json:"companions,omitempty"`
	BudgetTier         string     `json:"budgetTier,omitempty"`
	DailyBudgetKRW     int64      `json:"dailyBudgetKrw"`
	HomeCountry        string     `json:"homeCountry,omitempty"`
	PreferredLang      string     `json:"preferredLang"`
	DietaryTags        []string   `json:"dietaryTags,omitempty"`
	AccessibilityNeeds []string   `json:"accessibilityNeeds,omitempty"`
	StayRegion         string     `json:"stayRegion,omitempty"`
	StayName           string     `json:"stayName,omitempty"`
	StayLat            *float64   `json:"stayLat,omitempty"`
	StayLng            *float64   `json:"stayLng,omitempty"`
	ArrivalAt          *time.Time `json:"arrivalAt,omitempty"`
	DepartureAt        *time.Time `json:"departureAt,omitempty"`
	MobilityNotes      string     `json:"mobilityNotes,omitempty"`
	UpdatedAt          time.Time  `json:"updatedAt,omitempty"`
}

// NormalizeAndValidate fills safe defaults for optional enums and strictly validates all fields.
func (p *TravelerProfile) NormalizeAndValidate() error {
	if p.ConsentRevision < 1 || p.ConsentRevision > maxConsentRevision {
		return errors.New("invalid consent revision")
	}
	if p.TravelStyle == "" {
		p.TravelStyle = "balanced"
	}
	if !validTravelStyles[p.TravelStyle] {
		return errors.New("invalid travel style")
	}
	if p.TripPurpose == "" {
		p.TripPurpose = "leisure"
	}
	if !validTripPurposes[p.TripPurpose] {
		return errors.New("invalid trip purpose")
	}
	if p.Companions == "" {
		p.Companions = "solo"
	}
	if !validCompanions[p.Companions] {
		return errors.New("invalid companions")
	}
	if p.BudgetTier == "" {
		p.BudgetTier = "moderate"
	}
	if !validBudgetTiers[p.BudgetTier] {
		return errors.New("invalid budget tier")
	}
	if p.DailyBudgetKRW == 0 {
		p.DailyBudgetKRW = defaultDailyBudgetKRW
	}
	if p.DailyBudgetKRW < 1 || p.DailyBudgetKRW > maxDailyBudgetKRW {
		return errors.New("invalid daily budget")
	}
	if p.HomeCountry == "" {
		p.HomeCountry = "US"
	}
	p.HomeCountry = strings.ToUpper(strings.TrimSpace(p.HomeCountry))
	if !countryCodePattern.MatchString(p.HomeCountry) {
		return errors.New("invalid home country")
	}
	if p.PreferredLang == "" {
		p.PreferredLang = "en"
	}
	if !validLanguages[p.PreferredLang] {
		return errors.New("invalid preferred language")
	}
	if err := validateTags(p.DietaryTags); err != nil {
		return errors.New("invalid dietary tags")
	}
	if err := validateTags(p.AccessibilityNeeds); err != nil {
		return errors.New("invalid accessibility needs")
	}
	p.StayRegion = strings.TrimSpace(p.StayRegion)
	if p.StayRegion != "" && !placeCode.MatchString(p.StayRegion) {
		return errors.New("invalid stay region")
	}
	p.StayName = strings.TrimSpace(p.StayName)
	if utf8.RuneCountInString(p.StayName) > 160 {
		return errors.New("stay name too long")
	}
	if (p.StayLat == nil) != (p.StayLng == nil) {
		return errors.New("incomplete accommodation coordinates")
	}
	if p.StayLat != nil && !places.IsValidCoord(*p.StayLat, *p.StayLng) {
		return errors.New("invalid accommodation coordinates")
	}
	if p.ArrivalAt != nil && p.DepartureAt != nil {
		if p.DepartureAt.Before(*p.ArrivalAt) || p.DepartureAt.Sub(*p.ArrivalAt) > maxTripSpan {
			return errors.New("invalid trip date window")
		}
	}
	p.MobilityNotes = strings.TrimSpace(p.MobilityNotes)
	if utf8.RuneCountInString(p.MobilityNotes) > 400 {
		return errors.New("mobility notes too long")
	}
	if p.DietaryTags == nil {
		p.DietaryTags = []string{}
	}
	if p.AccessibilityNeeds == nil {
		p.AccessibilityNeeds = []string{}
	}
	return nil
}

func validateTags(tags []string) error {
	if len(tags) > 10 {
		return errors.New("too many tags")
	}
	seen := make(map[string]bool, len(tags))
	for _, t := range tags {
		if !profileTagPattern.MatchString(t) || seen[t] {
			return errors.New("invalid or duplicate tag")
		}
		seen[t] = true
	}
	return nil
}

// ProfileStore abstracts persistence for traveler profiles (PostgreSQL SECURITY DEFINER by default).
type ProfileStore interface {
	GetProfile(ctx context.Context, subject string) (TravelerProfile, bool, error)
	UpsertProfile(r *http.Request, actor Principal, profile TravelerProfile) (TravelerProfile, error)
}

// SetProfileStore injects a custom profile store (primarily for unit tests).
func (s *Service) SetProfileStore(store ProfileStore) { s.profileStore = store }

func (s *Service) loadProfile(ctx context.Context, subject string) (TravelerProfile, bool, error) {
	if s.profileStore != nil {
		return s.profileStore.GetProfile(ctx, subject)
	}
	if s.pool == nil {
		return TravelerProfile{}, false, errors.New("private travel database unavailable")
	}
	var (
		p                 TravelerProfile
		stayRegion        *string
		accommodationName *string
	)
	err := s.pool.QueryRow(ctx, `SELECT consent_revision, travel_style, trip_purpose, companions, budget_tier,
		daily_budget_won, home_country, preferred_lang, dietary_tags, accessibility_needs,
		stay_region, accommodation_name, accommodation_lat, accommodation_lng,
		arrival_at, departure_at, mobility_notes, updated_at
		FROM travel_private.get_profile($1)`, subject).Scan(
		&p.ConsentRevision, &p.TravelStyle, &p.TripPurpose, &p.Companions, &p.BudgetTier,
		&p.DailyBudgetKRW, &p.HomeCountry, &p.PreferredLang, &p.DietaryTags, &p.AccessibilityNeeds,
		&stayRegion, &accommodationName, &p.StayLat, &p.StayLng,
		&p.ArrivalAt, &p.DepartureAt, &p.MobilityNotes, &p.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return TravelerProfile{}, false, nil
	}
	if err != nil {
		return TravelerProfile{}, false, err
	}
	if stayRegion != nil {
		p.StayRegion = *stayRegion
	}
	if accommodationName != nil {
		p.StayName = *accommodationName
	}
	if p.DietaryTags == nil {
		p.DietaryTags = []string{}
	}
	if p.AccessibilityNeeds == nil {
		p.AccessibilityNeeds = []string{}
	}
	return p, true, nil
}

func (s *Service) saveProfile(r *http.Request, actor Principal, profile TravelerProfile) (TravelerProfile, error) {
	if s.profileStore != nil {
		return s.profileStore.UpsertProfile(r, actor, profile)
	}
	if s.pool == nil {
		return TravelerProfile{}, errors.New("private travel database unavailable")
	}
	var updatedAt time.Time
	err := s.mutationRow(r, actor, s.pool, `SELECT travel_private.upsert_profile(
		$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,nullif($12,''),nullif($13,''),$14,$15,$16,$17,$18)`,
		actor.Subject, profile.ConsentRevision, profile.TravelStyle, profile.TripPurpose,
		profile.Companions, profile.BudgetTier, profile.DailyBudgetKRW, profile.HomeCountry,
		profile.PreferredLang, profile.DietaryTags, profile.AccessibilityNeeds,
		profile.StayRegion, profile.StayName, profile.StayLat, profile.StayLng,
		profile.ArrivalAt, profile.DepartureAt, profile.MobilityNotes,
	).Scan(&updatedAt)
	if err != nil {
		return TravelerProfile{}, err
	}
	profile.UpdatedAt = updatedAt
	return profile, nil
}

func (s *Service) profileHandler(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.principal(r)
	if !ok || actor.Role != "private-user" || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodGet {
		profile, found, err := s.loadProfile(r.Context(), actor.Subject)
		if err != nil {
			authFailure(w, err)
			return
		}
		if !found {
			reply(w, http.StatusNotFound, map[string]string{"error": "profile_not_found"})
			return
		}
		reply(w, http.StatusOK, map[string]TravelerProfile{"profile": profile})
		return
	}
	var input TravelerProfile
	if !strictBody(w, r, 8192, &input) || input.NormalizeAndValidate() != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid_profile"})
		return
	}
	saved, err := s.saveProfile(r, actor, input)
	if err != nil {
		authFailure(w, err)
		return
	}
	reply(w, http.StatusOK, map[string]TravelerProfile{"profile": saved})
}

func newUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
