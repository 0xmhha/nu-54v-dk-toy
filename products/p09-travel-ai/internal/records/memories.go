package records

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/0xmhha/nu-54v-dk-toy/products/p09-travel-ai/internal/places"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	validMoods = map[string]bool{
		"happy": true, "amazed": true, "relaxed": true, "hungry": true,
		"challenged": true, "grateful": true, "inspired": true,
	}
	validMemoryPurposes = map[string]bool{
		"memories": true, "memory_journal": true,
	}
)

const (
	maxMemoryExpenseKRW int64 = 1000000000
	maxMemoryRetention        = 365 * 24 * time.Hour
)

// TravelMemory represents a consent-gated visited place memory and route waypoint.
type TravelMemory struct {
	ID               string    `json:"id"`
	ConsentRevision  int64     `json:"consentRevision"`
	ConsentPurpose   string    `json:"consentPurpose,omitempty"`
	PlaceID          string    `json:"placeId,omitempty"`
	Region           string    `json:"region,omitempty"`
	BranchID         string    `json:"branchId,omitempty"`
	SaleID           string    `json:"saleId,omitempty"`
	LinkedPaymentRef string    `json:"linkedPaymentRef,omitempty"`
	Title            string    `json:"title"`
	Note             string    `json:"note,omitempty"`
	Mood             string    `json:"mood"`
	Lat              *float64  `json:"lat,omitempty"`
	Lng              *float64  `json:"lng,omitempty"`
	VisitedAt        time.Time `json:"visitedAt"`
	ExpenseKRW       int64     `json:"expenseKrw"`
	TaxSavedKRW      int64     `json:"taxSavedKrw"`
	PhotoDigest      string    `json:"photoDigest,omitempty"`
	DeleteAfter      time.Time `json:"deleteAfter"`
}

// NormalizeAndValidate applies safe defaults and strictly validates a memory entry.
func (m *TravelMemory) NormalizeAndValidate(now time.Time) error {
	if m.ConsentRevision < 1 || m.ConsentRevision > maxConsentRevision {
		return errors.New("invalid consent revision")
	}
	if m.ConsentPurpose == "" {
		m.ConsentPurpose = "memories"
	}
	if !validMemoryPurposes[m.ConsentPurpose] {
		return errors.New("invalid memory consent purpose")
	}
	if m.ID != "" && !uuid.MatchString(m.ID) {
		return errors.New("invalid memory id")
	}
	m.PlaceID = strings.TrimSpace(m.PlaceID)
	if m.PlaceID != "" && !placeCode.MatchString(m.PlaceID) {
		return errors.New("invalid place id")
	}
	m.Region = strings.TrimSpace(m.Region)
	if m.Region != "" && !placeCode.MatchString(m.Region) {
		return errors.New("invalid region")
	}
	if m.BranchID != "" && !uuid.MatchString(m.BranchID) {
		return errors.New("invalid branch id")
	}
	if m.SaleID != "" && !uuid.MatchString(m.SaleID) {
		return errors.New("invalid sale id")
	}
	m.LinkedPaymentRef = strings.TrimSpace(m.LinkedPaymentRef)
	if len(m.LinkedPaymentRef) > 128 {
		return errors.New("payment ref too long")
	}
	m.Title = strings.TrimSpace(m.Title)
	if m.Title == "" || utf8.RuneCountInString(m.Title) > 160 {
		return errors.New("invalid memory title")
	}
	m.Note = strings.TrimSpace(m.Note)
	if utf8.RuneCountInString(m.Note) > 2000 {
		return errors.New("memory note too long")
	}
	if m.Mood == "" {
		m.Mood = "happy"
	}
	if !validMoods[m.Mood] {
		return errors.New("invalid mood")
	}
	if (m.Lat == nil) != (m.Lng == nil) {
		return errors.New("incomplete memory coordinates")
	}
	if m.Lat != nil && !places.IsValidCoord(*m.Lat, *m.Lng) {
		return errors.New("invalid memory coordinates")
	}
	if m.VisitedAt.IsZero() {
		m.VisitedAt = now.UTC()
	}
	if m.ExpenseKRW < 0 || m.ExpenseKRW > maxMemoryExpenseKRW {
		return errors.New("invalid expense krw")
	}
	if m.TaxSavedKRW < 0 || m.TaxSavedKRW > m.ExpenseKRW && m.ExpenseKRW > 0 {
		return errors.New("invalid tax saved krw")
	}
	if m.TaxSavedKRW < 0 || m.TaxSavedKRW > maxMemoryExpenseKRW {
		return errors.New("invalid tax saved krw")
	}
	if m.PhotoDigest != "" && !fingerprint.MatchString(m.PhotoDigest) {
		return errors.New("invalid photo digest")
	}
	if m.DeleteAfter.IsZero() {
		m.DeleteAfter = now.UTC().Add(90 * 24 * time.Hour)
	}
	if !m.DeleteAfter.After(now) || m.DeleteAfter.Sub(now) > maxMemoryRetention {
		return errors.New("invalid retention horizon")
	}
	return nil
}

// RouteWaypoint captures a geo-tagged step along the traveler's Korea route polyline.
type RouteWaypoint struct {
	MemoryID             string    `json:"memoryId"`
	PlaceID              string    `json:"placeId,omitempty"`
	Region               string    `json:"region,omitempty"`
	Title                string    `json:"title"`
	Mood                 string    `json:"mood"`
	Lat                  float64   `json:"lat"`
	Lng                  float64   `json:"lng"`
	VisitedAt            time.Time `json:"visitedAt"`
	LegDistanceKm        float64   `json:"legDistanceKm"`
	CumulativeDistanceKm float64   `json:"cumulativeDistanceKm"`
}

// RecapHighlight captures a memorable stop featured in the generated Trip Recap.
type RecapHighlight struct {
	MemoryID    string    `json:"memoryId"`
	Title       string    `json:"title"`
	PlaceID     string    `json:"placeId,omitempty"`
	Region      string    `json:"region,omitempty"`
	Mood        string    `json:"mood"`
	VisitedAt   time.Time `json:"visitedAt"`
	ExpenseKRW  int64     `json:"expenseKrw"`
	TaxSavedKRW int64     `json:"taxSavedKrw"`
	NoteExcerpt string    `json:"noteExcerpt,omitempty"`
}

// TripRecap is the shareable souvenir summary of a traveler's Korea journey.
type TripRecap struct {
	ID                string           `json:"id"`
	ConsentRevision   int64            `json:"consentRevision"`
	ConsentPurpose    string           `json:"consentPurpose,omitempty"`
	TripTitle         string           `json:"tripTitle"`
	PreferredLang     string           `json:"preferredLang"`
	StartAt           time.Time        `json:"startAt"`
	EndAt             time.Time        `json:"endAt"`
	TotalPlaces       int              `json:"totalPlaces"`
	UniqueRegions     []string         `json:"uniqueRegions"`
	TotalDistanceKm   float64          `json:"totalDistanceKm"`
	TotalSpentKRW     int64            `json:"totalSpentKrw"`
	TotalTaxSavedKRW  int64            `json:"totalTaxSavedKrw"`
	MoodSummary       map[string]int   `json:"moodSummary"`
	TopMood           string           `json:"topMood"`
	RoutePolyline     []RouteWaypoint  `json:"routePolyline"`
	Highlights        []RecapHighlight `json:"highlights"`
	NarrativeSummary  string           `json:"narrativeSummary"`
	FarewellMessage   string           `json:"farewellMessage"`
	ShareableMarkdown string           `json:"shareableMarkdown"`
	Provider          string           `json:"provider,omitempty"`
	GeneratedAt       time.Time        `json:"generatedAt"`
}

// BuildRoutePolyline computes ordered geo waypoints and cumulative Haversine distance in km.
func BuildRoutePolyline(memories []TravelMemory) ([]RouteWaypoint, float64) {
	ordered := append([]TravelMemory(nil), memories...)
	sort.Slice(ordered, func(i, j int) bool {
		if !ordered[i].VisitedAt.Equal(ordered[j].VisitedAt) {
			return ordered[i].VisitedAt.Before(ordered[j].VisitedAt)
		}
		return ordered[i].ID < ordered[j].ID
	})

	waypoints := make([]RouteWaypoint, 0, len(ordered))
	var cumulative float64
	for _, m := range ordered {
		if m.Lat == nil || m.Lng == nil || !places.IsValidCoord(*m.Lat, *m.Lng) {
			continue
		}
		var leg float64
		if n := len(waypoints); n > 0 {
			prev := waypoints[n-1]
			leg = places.HaversineKm(prev.Lat, prev.Lng, *m.Lat, *m.Lng)
			cumulative += leg
		}
		waypoints = append(waypoints, RouteWaypoint{
			MemoryID:             m.ID,
			PlaceID:              m.PlaceID,
			Region:               m.Region,
			Title:                m.Title,
			Mood:                 m.Mood,
			Lat:                  *m.Lat,
			Lng:                  *m.Lng,
			VisitedAt:            m.VisitedAt,
			LegDistanceKm:        round2(leg),
			CumulativeDistanceKm: round2(cumulative),
		})
	}
	return waypoints, round2(cumulative)
}

// GenerateTripRecap compiles memories into a chronological souvenir timeline, distance stats,
// exact-integer KRWC & Tax-Free savings summary, mood profile, warm Korea farewell, and shareable Markdown.
func GenerateTripRecap(
	recapID string,
	consentRev int64,
	purpose string,
	customTitle string,
	lang string,
	memories []TravelMemory,
	now time.Time,
) TripRecap {
	if lang != "ko" {
		lang = "en"
	}
	if purpose == "" {
		purpose = "memories"
	}
	ordered := append([]TravelMemory(nil), memories...)
	sort.Slice(ordered, func(i, j int) bool {
		if !ordered[i].VisitedAt.Equal(ordered[j].VisitedAt) {
			return ordered[i].VisitedAt.Before(ordered[j].VisitedAt)
		}
		return ordered[i].ID < ordered[j].ID
	})

	waypoints, totalDist := BuildRoutePolyline(ordered)
	moodCounts := make(map[string]int)
	regionSet := make(map[string]bool)
	var totalSpent, totalTaxSaved int64
	startAt, endAt := now.UTC(), now.UTC()

	for i, m := range ordered {
		if i == 0 || m.VisitedAt.Before(startAt) {
			startAt = m.VisitedAt.UTC()
		}
		if i == 0 || m.VisitedAt.After(endAt) {
			endAt = m.VisitedAt.UTC()
		}
		totalSpent += m.ExpenseKRW
		totalTaxSaved += m.TaxSavedKRW
		moodCounts[m.Mood]++
		if m.Region != "" {
			regionSet[m.Region] = true
		}
	}

	uniqueRegions := make([]string, 0, len(regionSet))
	for r := range regionSet {
		uniqueRegions = append(uniqueRegions, r)
	}
	sort.Strings(uniqueRegions)

	topMood := computeTopMood(moodCounts)

	highlights := selectRecapHighlights(ordered, 5)
	tripTitle := strings.TrimSpace(customTitle)
	if tripTitle == "" {
		if lang == "ko" {
			tripTitle = "나의 대한민국 여행 기억 카드"
		} else {
			tripTitle = "My Korea Journey Memory Card"
		}
	}

	narrative, farewell := buildRecapMessages(lang, len(ordered), uniqueRegions, totalDist, totalSpent, totalTaxSaved, topMood)
	markdown := renderRecapMarkdown(tripTitle, lang, startAt, endAt, len(ordered), uniqueRegions, totalDist, totalSpent, totalTaxSaved, moodCounts, highlights, narrative, farewell)

	return TripRecap{
		ID:                recapID,
		ConsentRevision:   consentRev,
		ConsentPurpose:    purpose,
		TripTitle:         tripTitle,
		PreferredLang:     lang,
		StartAt:           startAt,
		EndAt:             endAt,
		TotalPlaces:       len(ordered),
		UniqueRegions:     uniqueRegions,
		TotalDistanceKm:   totalDist,
		TotalSpentKRW:     totalSpent,
		TotalTaxSavedKRW:  totalTaxSaved,
		MoodSummary:       moodCounts,
		TopMood:           topMood,
		RoutePolyline:     waypoints,
		Highlights:        highlights,
		NarrativeSummary:  narrative,
		FarewellMessage:   farewell,
		ShareableMarkdown: markdown,
		Provider:          "deterministic_fallback",
		GeneratedAt:       now.UTC(),
	}
}

func computeTopMood(moodCounts map[string]int) string {
	topMood := "happy"
	topMoodCount := -1
	for mood, count := range moodCounts {
		if !validMoods[mood] {
			continue
		}
		if count > topMoodCount || (count == topMoodCount && mood < topMood) {
			topMood = mood
			topMoodCount = count
		}
	}
	return topMood
}

func selectRecapHighlights(ordered []TravelMemory, limit int) []RecapHighlight {
	type scoredMem struct {
		mem   TravelMemory
		score int
		idx   int
	}
	ranked := make([]scoredMem, 0, len(ordered))
	for i, m := range ordered {
		s := 0
		if m.Note != "" {
			s += 3
		}
		if m.TaxSavedKRW > 0 {
			s += 2
		}
		if m.Mood == "amazed" || m.Mood == "inspired" || m.Mood == "grateful" {
			s += 2
		}
		if m.PlaceID != "" {
			s++
		}
		ranked = append(ranked, scoredMem{mem: m, score: s, idx: i})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		return ranked[i].idx < ranked[j].idx
	})
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	// Restore chronological order among chosen highlights for storytelling flow.
	sort.Slice(ranked, func(i, j int) bool { return ranked[i].idx < ranked[j].idx })

	out := make([]RecapHighlight, 0, len(ranked))
	for _, item := range ranked {
		excerpt := item.mem.Note
		if runes := []rune(excerpt); len(runes) > 140 {
			excerpt = string(runes[:137]) + "..."
		}
		out = append(out, RecapHighlight{
			MemoryID:    item.mem.ID,
			Title:       item.mem.Title,
			PlaceID:     item.mem.PlaceID,
			Region:      item.mem.Region,
			Mood:        item.mem.Mood,
			VisitedAt:   item.mem.VisitedAt,
			ExpenseKRW:  item.mem.ExpenseKRW,
			TaxSavedKRW: item.mem.TaxSavedKRW,
			NoteExcerpt: excerpt,
		})
	}
	return out
}

func buildRecapMessages(
	lang string,
	totalPlaces int,
	regions []string,
	totalDistKm float64,
	totalSpentKRW int64,
	totalTaxSavedKRW int64,
	topMood string,
) (string, string) {
	regionSummary := strings.Join(regions, ", ")
	if lang == "ko" {
		var b strings.Builder
		fmt.Fprintf(&b, "총 %d곳의 특별한 장소를 방문하며 %.2f km의 한국 여행 동선을 완성했습니다.", totalPlaces, totalDistKm)
		if regionSummary != "" {
			fmt.Fprintf(&b, " 주요 방문 지역은 %s이며,", regionSummary)
		}
		fmt.Fprintf(&b, " 가장 많이 기록된 기분은 '%s'였습니다.", topMood)
		if totalSpentKRW > 0 {
			fmt.Fprintf(&b, " KRWC로 총 %s원을 간편하게 결제했습니다.", formatKRW(totalSpentKRW))
		}
		if totalTaxSavedKRW > 0 {
			fmt.Fprintf(&b, " 즉시 Tax-Free 차감으로 %s원의 부가세를 현장에서 바로 절약했습니다!", formatKRW(totalTaxSavedKRW))
		}
		farewell := "한국에서의 소중한 발자취가 오래도록 따뜻한 추억으로 남기를 바랍니다. 다음 계절, 또 다른 한국의 맛과 풍경으로 다시 만나요! 감사합니다."
		return b.String(), farewell
	}

	var b strings.Builder
	fmt.Fprintf(&b, "You explored %d memorable spots across %.2f km of Korea.", totalPlaces, totalDistKm)
	if regionSummary != "" {
		fmt.Fprintf(&b, " Your journey spanned %s,", regionSummary)
	}
	fmt.Fprintf(&b, " with '%s' shining as your signature mood.", topMood)
	if totalSpentKRW > 0 {
		fmt.Fprintf(&b, " You paid smoothly with KRWC totaling %s KRW.", formatKRW(totalSpentKRW))
	}
	if totalTaxSavedKRW > 0 {
		fmt.Fprintf(&b, " Instant Tax-Free checkout saved you %s KRW right at the counter!", formatKRW(totalTaxSavedKRW))
	}
	farewell := "Thank you for visiting Korea! May these warm memories stay with you long after takeoff—we cannot wait to welcome you back in a new season."
	return b.String(), farewell
}

func renderRecapMarkdown(
	title, lang string,
	startAt, endAt time.Time,
	totalPlaces int,
	regions []string,
	totalDistKm float64,
	totalSpentKRW, totalTaxSavedKRW int64,
	moods map[string]int,
	highlights []RecapHighlight,
	narrative, farewell string,
) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	fmt.Fprintf(&b, "- **Period**: %s ~ %s\n", startAt.UTC().Format("2006-01-02"), endAt.UTC().Format("2006-01-02"))
	fmt.Fprintf(&b, "- **Visited Places**: %d\n", totalPlaces)
	fmt.Fprintf(&b, "- **Route Distance**: %.2f km\n", totalDistKm)
	if len(regions) > 0 {
		fmt.Fprintf(&b, "- **Regions**: %s\n", strings.Join(regions, ", "))
	}
	fmt.Fprintf(&b, "- **KRWC Total Spent**: %s KRW\n", formatKRW(totalSpentKRW))
	fmt.Fprintf(&b, "- **Instant Tax-Free Saved**: %s KRW\n", formatKRW(totalTaxSavedKRW))
	if len(moods) > 0 {
		keys := make([]string, 0, len(moods))
		for k := range moods {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%s (%d)", k, moods[k]))
		}
		fmt.Fprintf(&b, "- **Moods**: %s\n", strings.Join(parts, ", "))
	}
	b.WriteString("\n")
	b.WriteString(narrative)
	b.WriteString("\n\n")
	if len(highlights) > 0 {
		if lang == "ko" {
			b.WriteString("## 하이라이트 타임라인\n")
		} else {
			b.WriteString("## Highlights Timeline\n")
		}
		for _, h := range highlights {
			fmt.Fprintf(&b, "- **%s** — %s [%s]", h.VisitedAt.UTC().Format("2006-01-02 15:04"), h.Title, h.Mood)
			if h.TaxSavedKRW > 0 {
				fmt.Fprintf(&b, " (Tax-Free -%s KRW)", formatKRW(h.TaxSavedKRW))
			}
			if h.NoteExcerpt != "" {
				fmt.Fprintf(&b, ": %s", h.NoteExcerpt)
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "> %s\n", farewell)
	return b.String()
}

func formatKRW(v int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := fmt.Sprintf("%d", v)
	n := len(s)
	if n <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var out strings.Builder
	if neg {
		out.WriteByte('-')
	}
	rem := n % 3
	if rem == 0 {
		rem = 3
	}
	out.WriteString(s[:rem])
	for i := rem; i < n; i += 3 {
		out.WriteByte(',')
		out.WriteString(s[i : i+3])
	}
	return out.String()
}

// MemoryStore abstracts persistence for travel memories and generated trip recaps.
type MemoryStore interface {
	AddMemory(r *http.Request, actor Principal, mem TravelMemory) (TravelMemory, error)
	ListMemories(ctx context.Context, subject string) ([]TravelMemory, error)
	SaveRecap(r *http.Request, actor Principal, recap TripRecap) (TripRecap, error)
	LatestRecap(ctx context.Context, subject string) (TripRecap, bool, error)
}

// MemoryConsentChecker is an optional extension on MemoryStore to enforce active consent
// before invoking external LLMs during trip recap generation.
type MemoryConsentChecker interface {
	CheckConsent(ctx context.Context, subject, purpose string, revision int64) error
}

// SetMemoryStore injects a custom memory store (primarily for unit tests).
func (s *Service) SetMemoryStore(store MemoryStore) { s.memoryStore = store }

func (s *Service) addMemory(r *http.Request, actor Principal, mem TravelMemory) (TravelMemory, error) {
	if s.memoryStore != nil {
		return s.memoryStore.AddMemory(r, actor, mem)
	}
	if s.pool == nil {
		return TravelMemory{}, errors.New("private travel database unavailable")
	}
	var photoBytes []byte
	if mem.PhotoDigest != "" {
		b, err := hex.DecodeString(mem.PhotoDigest)
		if err != nil || len(b) != 32 {
			return TravelMemory{}, errors.New("invalid photo digest")
		}
		photoBytes = b
	}
	var id string
	err := s.mutationRow(r, actor, s.pool, `SELECT travel_private.add_travel_memory(
		$1, nullif($2,'')::uuid, $3, $4, nullif($5,''), nullif($6,''), nullif($7,'')::uuid, nullif($8,'')::uuid,
		nullif($9,''), $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)::text`,
		actor.Subject, mem.ID, mem.ConsentRevision, mem.ConsentPurpose, mem.PlaceID, mem.Region,
		mem.BranchID, mem.SaleID, mem.LinkedPaymentRef, mem.Title, mem.Note, mem.Mood,
		mem.Lat, mem.Lng, mem.VisitedAt, mem.ExpenseKRW, mem.TaxSavedKRW, photoBytes, mem.DeleteAfter,
	).Scan(&id)
	if err != nil {
		return TravelMemory{}, err
	}
	mem.ID = id
	return mem, nil
}

func (s *Service) listMemories(ctx context.Context, subject string) ([]TravelMemory, error) {
	if s.memoryStore != nil {
		return s.memoryStore.ListMemories(ctx, subject)
	}
	if s.pool == nil {
		return nil, errors.New("private travel database unavailable")
	}
	rows, err := s.pool.Query(ctx, `SELECT id::text, consent_revision, consent_purpose, place_id, region,
		branch_id::text, sale_id::text, linked_payment_ref, title, note, mood, lat, lng,
		visited_at, expense_won, tax_saved_won, photo_digest, delete_after
		FROM travel_private.list_travel_memories($1)`, subject)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (TravelMemory, error) {
		var (
			m                                         TravelMemory
			placeID, region, branchID, saleID, payRef *string
			photoDigestBytes                          []byte
		)
		scanErr := row.Scan(
			&m.ID, &m.ConsentRevision, &m.ConsentPurpose, &placeID, &region,
			&branchID, &saleID, &payRef, &m.Title, &m.Note, &m.Mood, &m.Lat, &m.Lng,
			&m.VisitedAt, &m.ExpenseKRW, &m.TaxSavedKRW, &photoDigestBytes, &m.DeleteAfter,
		)
		if scanErr != nil {
			return m, scanErr
		}
		if placeID != nil {
			m.PlaceID = *placeID
		}
		if region != nil {
			m.Region = *region
		}
		if branchID != nil {
			m.BranchID = *branchID
		}
		if saleID != nil {
			m.SaleID = *saleID
		}
		if payRef != nil {
			m.LinkedPaymentRef = *payRef
		}
		if len(photoDigestBytes) == 32 {
			m.PhotoDigest = hex.EncodeToString(photoDigestBytes)
		}
		return m, nil
	})
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []TravelMemory{}
	}
	return list, nil
}

func (s *Service) saveRecap(r *http.Request, actor Principal, recap TripRecap) (TripRecap, error) {
	if s.memoryStore != nil {
		return s.memoryStore.SaveRecap(r, actor, recap)
	}
	if s.pool == nil {
		return TripRecap{}, errors.New("private travel database unavailable")
	}
	moodJSON, err := json.Marshal(recap.MoodSummary)
	if err != nil {
		moodJSON = []byte("{}")
	}
	highlightsJSON, err := json.Marshal(recap.Highlights)
	if err != nil {
		highlightsJSON = []byte("[]")
	}
	var id string
	err = s.mutationRow(r, actor, s.pool, `SELECT travel_private.save_trip_recap(
		$1, nullif($2,'')::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13::jsonb, $14::jsonb, $15, $16, $17)::text`,
		actor.Subject, recap.ID, recap.ConsentRevision, recap.ConsentPurpose, recap.TripTitle, recap.PreferredLang,
		recap.StartAt, recap.EndAt, recap.TotalPlaces, recap.TotalDistanceKm, recap.TotalSpentKRW, recap.TotalTaxSavedKRW,
		string(moodJSON), string(highlightsJSON), recap.NarrativeSummary, recap.FarewellMessage, recap.ShareableMarkdown,
	).Scan(&id)
	if err != nil {
		return TripRecap{}, err
	}
	recap.ID = id
	return recap, nil
}

func (s *Service) latestRecap(ctx context.Context, subject string) (TripRecap, bool, error) {
	if s.memoryStore != nil {
		return s.memoryStore.LatestRecap(ctx, subject)
	}
	if s.pool == nil {
		return TripRecap{}, false, errors.New("private travel database unavailable")
	}
	var (
		recap         TripRecap
		moodRaw       []byte
		highlightsRaw []byte
	)
	err := s.pool.QueryRow(ctx, `SELECT id::text, consent_revision, consent_purpose, trip_title, preferred_lang,
		start_at, end_at, total_places, total_distance_km, total_spent_won, total_tax_saved_won,
		mood_summary, top_mood, highlights, narrative_summary, farewell_message, shareable_markdown, generated_at
		FROM travel_private.latest_trip_recap($1)`, subject).Scan(
		&recap.ID, &recap.ConsentRevision, &recap.ConsentPurpose, &recap.TripTitle, &recap.PreferredLang,
		&recap.StartAt, &recap.EndAt, &recap.TotalPlaces, &recap.TotalDistanceKm,
		&recap.TotalSpentKRW, &recap.TotalTaxSavedKRW, &moodRaw, &recap.TopMood, &highlightsRaw,
		&recap.NarrativeSummary, &recap.FarewellMessage, &recap.ShareableMarkdown, &recap.GeneratedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return TripRecap{}, false, nil
	}
	if err != nil {
		return TripRecap{}, false, err
	}
	if len(moodRaw) > 0 {
		_ = json.Unmarshal(moodRaw, &recap.MoodSummary)
	}
	if len(highlightsRaw) > 0 {
		_ = json.Unmarshal(highlightsRaw, &recap.Highlights)
	}
	if recap.ConsentPurpose == "" {
		recap.ConsentPurpose = "memories"
	}
	if recap.MoodSummary == nil {
		recap.MoodSummary = map[string]int{}
	}
	if recap.TopMood == "" {
		recap.TopMood = computeTopMood(recap.MoodSummary)
	}
	if recap.Highlights == nil {
		recap.Highlights = []RecapHighlight{}
	}
	return recap, true, nil
}

func (s *Service) memoriesHandler(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.principal(r)
	if !ok || actor.Role != "private-user" || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodGet {
		list, err := s.listMemories(r.Context(), actor.Subject)
		if err != nil {
			authFailure(w, err)
			return
		}
		waypoints, totalDist := BuildRoutePolyline(list)
		var totalSpent, totalTaxSaved int64
		for _, m := range list {
			totalSpent += m.ExpenseKRW
			totalTaxSaved += m.TaxSavedKRW
		}
		reply(w, http.StatusOK, map[string]any{
			"memories":         list,
			"routePolyline":    waypoints,
			"totalDistanceKm":  totalDist,
			"totalSpentKrw":    totalSpent,
			"totalTaxSavedKrw": totalTaxSaved,
		})
		return
	}
	var input TravelMemory
	if !strictBody(w, r, 16384, &input) || input.NormalizeAndValidate(s.now()) != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid_memory"})
		return
	}
	if input.ID == "" {
		id, err := newUUIDv4()
		if err != nil {
			authFailure(w, err)
			return
		}
		input.ID = id
	}
	saved, err := s.addMemory(r, actor, input)
	if err != nil {
		authFailure(w, err)
		return
	}
	reply(w, http.StatusOK, map[string]TravelMemory{"memory": saved})
}

type generateRecapRequest struct {
	ID              string `json:"id,omitempty"`
	ConsentRevision int64  `json:"consentRevision"`
	ConsentPurpose  string `json:"consentPurpose,omitempty"`
	TripTitle       string `json:"tripTitle,omitempty"`
	PreferredLang   string `json:"preferredLang,omitempty"`
}

func (s *Service) verifyRecapConsent(ctx context.Context, subject string, revision int64, purpose string) error {
	effectivePurpose := purpose
	if effectivePurpose == "" {
		effectivePurpose = "memories"
	}
	if !validMemoryPurposes[effectivePurpose] {
		return &pgconn.PgError{Code: "42501", Message: "recap scope unavailable"}
	}
	if s.recapConsentCheck != nil {
		return s.recapConsentCheck(ctx, subject, revision, effectivePurpose)
	}
	if s.memoryStore != nil {
		if checker, ok := s.memoryStore.(MemoryConsentChecker); ok {
			return checker.CheckConsent(ctx, subject, effectivePurpose, revision)
		}
		return nil
	}
	if s.pool != nil {
		return s.verifyActiveConsentRevision(ctx, subject, effectivePurpose, revision)
	}
	return errors.New("private travel database unavailable")
}

func (s *Service) generateRecapHandler(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.principal(r)
	if !ok || actor.Role != "private-user" || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	var req generateRecapRequest
	if !strictBody(w, r, 4096, &req) {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid_recap_request"})
		return
	}
	if req.ConsentPurpose == "" {
		req.ConsentPurpose = "memories"
	}
	if req.ConsentRevision < 1 || req.ConsentRevision > maxConsentRevision ||
		!validMemoryPurposes[req.ConsentPurpose] ||
		(req.ID != "" && !uuid.MatchString(req.ID)) ||
		(req.PreferredLang != "" && !validLanguages[req.PreferredLang]) ||
		utf8.RuneCountInString(req.TripTitle) > 160 {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid_recap_request"})
		return
	}
	ctx := r.Context()
	if err := s.verifyRecapConsent(ctx, actor.Subject, req.ConsentRevision, req.ConsentPurpose); err != nil {
		authFailure(w, err)
		return
	}
	memories, err := s.listMemories(ctx, actor.Subject)
	if err != nil {
		authFailure(w, err)
		return
	}
	lang := req.PreferredLang
	if lang == "" {
		if profile, found, pErr := s.loadProfile(ctx, actor.Subject); pErr == nil && found && profile.PreferredLang != "" {
			lang = profile.PreferredLang
		} else {
			lang = "en"
		}
	}
	recapID := req.ID
	if recapID == "" {
		id, err := newUUIDv4()
		if err != nil {
			authFailure(w, err)
			return
		}
		recapID = id
	}
	recap := GenerateTripRecap(recapID, req.ConsentRevision, req.ConsentPurpose, req.TripTitle, lang, memories, s.now())
	provider := "deterministic_fallback"
	if s.openAI != nil && len(memories) > 0 {
		openAICtx := WithOpenAISubject(ctx, actor.Subject)
		if enriched, gptErr := s.openAI.EnrichTripRecap(openAICtx, buildOpenAIRecapInput(recap, memories)); gptErr == nil {
			recap.NarrativeSummary = enriched.NarrativeSummary
			recap.FarewellMessage = enriched.FarewellMessage
			recap.ShareableMarkdown = renderRecapMarkdown(
				recap.TripTitle, recap.PreferredLang, recap.StartAt, recap.EndAt,
				recap.TotalPlaces, recap.UniqueRegions, recap.TotalDistanceKm,
				recap.TotalSpentKRW, recap.TotalTaxSavedKRW, recap.MoodSummary,
				recap.Highlights, recap.NarrativeSummary, recap.FarewellMessage,
			)
			provider = "openai"
		}
	}
	recap.Provider = provider
	saved, err := s.saveRecap(r, actor, recap)
	if err != nil {
		authFailure(w, err)
		return
	}
	// Preserve computed routePolyline & topMood/uniqueRegions/provider in response even if DB stores normalized subset.
	saved.RoutePolyline = recap.RoutePolyline
	saved.UniqueRegions = recap.UniqueRegions
	saved.TopMood = recap.TopMood
	saved.Provider = provider
	if math.IsNaN(saved.TotalDistanceKm) {
		saved.TotalDistanceKm = 0
	}
	reply(w, http.StatusOK, map[string]TripRecap{"recap": saved})
}

func buildOpenAIRecapInput(recap TripRecap, memories []TravelMemory) OpenAIRecapInput {
	highlights := make([]OpenAIRecapHighlight, 0, min(len(memories), maxOpenAIRecapHighlights))
	for i, m := range memories {
		if i >= maxOpenAIRecapHighlights {
			break
		}
		highlights = append(highlights, OpenAIRecapHighlight{
			Title:  truncateRunes(strings.TrimSpace(ScrubPII(m.Title)), 120),
			Mood:   m.Mood,
			Region: m.Region,
		})
	}
	return OpenAIRecapInput{
		Lang:             recap.PreferredLang,
		TripTitle:        truncateRunes(strings.TrimSpace(ScrubPII(recap.TripTitle)), 160),
		TotalPlaces:      recap.TotalPlaces,
		UniqueRegions:    recap.UniqueRegions,
		TotalDistanceKm:  recap.TotalDistanceKm,
		TotalSpentKRW:    recap.TotalSpentKRW,
		TotalTaxSavedKRW: recap.TotalTaxSavedKRW,
		TopMood:          recap.TopMood,
		Highlights:       highlights,
	}
}

func (s *Service) getRecapHandler(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.principal(r)
	if !ok || actor.Role != "private-user" || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	recap, found, err := s.latestRecap(ctx, actor.Subject)
	if err != nil {
		authFailure(w, err)
		return
	}
	if !found {
		reply(w, http.StatusNotFound, map[string]string{"error": "recap_not_found"})
		return
	}
	// Normalize persisted recap fields so GET /v1/private/recap always matches generateRecapHandler.
	if recap.ConsentPurpose == "" {
		recap.ConsentPurpose = "memories"
	}
	if recap.MoodSummary == nil {
		recap.MoodSummary = map[string]int{}
	}
	if recap.TopMood == "" {
		recap.TopMood = computeTopMood(recap.MoodSummary)
	}
	if recap.Highlights == nil {
		recap.Highlights = []RecapHighlight{}
	}
	if recap.TotalPlaces < 0 {
		recap.TotalPlaces = 0
	}
	if math.IsNaN(recap.TotalDistanceKm) || math.IsInf(recap.TotalDistanceKm, 0) || recap.TotalDistanceKm < 0 {
		recap.TotalDistanceKm = 0
	} else {
		recap.TotalDistanceKm = round2(recap.TotalDistanceKm)
	}
	if recap.TotalSpentKRW < 0 {
		recap.TotalSpentKRW = 0
	}
	if recap.TotalTaxSavedKRW < 0 {
		recap.TotalTaxSavedKRW = 0
	}
	// Enrich route polyline dynamically from currently active, non-fenced memories.
	if memories, mErr := s.listMemories(ctx, actor.Subject); mErr == nil {
		waypoints, _ := BuildRoutePolyline(memories)
		recap.RoutePolyline = waypoints
		regionSet := make(map[string]bool)
		for _, m := range memories {
			if m.Region != "" {
				regionSet[m.Region] = true
			}
		}
		regions := make([]string, 0, len(regionSet))
		for reg := range regionSet {
			regions = append(regions, reg)
		}
		sort.Strings(regions)
		recap.UniqueRegions = regions
	}
	if recap.RoutePolyline == nil {
		recap.RoutePolyline = []RouteWaypoint{}
	}
	if recap.UniqueRegions == nil {
		recap.UniqueRegions = []string{}
	}
	reply(w, http.StatusOK, map[string]TripRecap{"recap": recap})
}
