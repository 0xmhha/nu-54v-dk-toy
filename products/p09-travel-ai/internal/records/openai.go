package records

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/0xmhha/nu-54v-dk-toy/products/p09-travel-ai/internal/places"
)

const (
	defaultOpenAIModel           = "gpt-4o-mini"
	defaultOpenAIBaseURL         = "https://api.openai.com/v1"
	defaultOpenAITimeout         = 10 * time.Second
	minOpenAITimeout             = 500 * time.Millisecond
	maxOpenAITimeout             = 12 * time.Second
	maxOpenAIResponseBytes       = 128 * 1024
	openAIRecommendMaxTokens     = 500
	openAIRecapMaxTokens         = 500
	openAIConciergeMaxTokens     = 700
	maxOpenAIReasonRunes         = 120
	maxOpenAIReasonsPerPlace     = 4
	maxOpenAIConciergeMsgRunes   = 1500
	maxOpenAIMobilityNotesRunes  = 200
	maxOpenAIActionLabelRunes    = 60
	maxOpenAIActions             = 4
	maxOpenAIRecapNarrativeRunes = 800
	maxOpenAIRecapFarewellRunes  = 300
	maxOpenAIRecapHighlights     = 10
)

var (
	openAIModelPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,80}$`)

	allowedOpenAIActionKinds = map[string]bool{
		"open_screen": true,
		"open_place":  true,
		"check_order": true,
		"open_recap":  true,
		"open_map":    true,
		"call":        true,
		"escalate":    true,
		"guide":       true,
	}

	allowedOpenAIScreenTargets = map[string]bool{
		"TravelMap":      true,
		"CustomerOrders": true,
		"OrderPayment":   true,
		"TripEndReturn":  true,
		"TravelProfile":  true,
		"TravelMemories": true,
	}

	allowedOpenAICallTargets = map[string]bool{
		"tel:112":  true,
		"tel:119":  true,
		"tel:1330": true,
	}

	allowedOpenAIEscalateTargets = map[string]bool{
		"":               true,
		"escalate":       true,
		"general":        true,
		"order_delay":    true,
		"pickup_missed":  true,
		"escrow_dispute": true,
		"tax_refund":     true,
		"board_pin_lock": true,
		"swap_stuck":     true,
		"emergency":      true,
	}
)

// OpenAIConfig configures the PII-scrubbed OpenAI Chat Completions client.
type OpenAIConfig struct {
	APIKey  string        // os.Getenv("OPENAI_API_KEY"); never logged or exposed
	Model   string        // os.Getenv("OPENAI_MODEL"); default "gpt-4o-mini"
	BaseURL string        // os.Getenv("OPENAI_BASE_URL"); default "https://api.openai.com/v1"
	Timeout time.Duration // os.Getenv("OPENAI_TIMEOUT_MS"); default 10000ms (clamped 500..12000ms)
	Client  *http.Client  // optional test injection (e.g. handlerRoundTripper)
}

// OpenAIClient performs bounded, JSON-mode, PII-scrubbed requests to OpenAI Chat Completions.
type OpenAIClient struct {
	mu       sync.RWMutex
	apiKey   []byte
	model    string
	endpoint string
	timeout  time.Duration
	client   *http.Client
}

// OpenAIClientFromEnv initializes an OpenAIClient from environment variables.
// Returns (nil, nil) when OPENAI_API_KEY is unset so deterministic fallback operates cleanly.
func OpenAIClientFromEnv() (*OpenAIClient, error) {
	apiKey := strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	if apiKey == "" {
		return nil, nil
	}
	timeout := defaultOpenAITimeout
	if rawTimeout := strings.TrimSpace(os.Getenv("OPENAI_TIMEOUT_MS")); rawTimeout != "" {
		ms, err := strconv.Atoi(rawTimeout)
		if err != nil || ms <= 0 {
			return nil, errors.New("invalid OPENAI_TIMEOUT_MS")
		}
		timeout = time.Duration(ms) * time.Millisecond
	}
	return NewOpenAIClient(OpenAIConfig{
		APIKey:  apiKey,
		Model:   strings.TrimSpace(os.Getenv("OPENAI_MODEL")),
		BaseURL: strings.TrimSpace(os.Getenv("OPENAI_BASE_URL")),
		Timeout: timeout,
	})
}

// NewOpenAIClient validates OpenAI configuration and creates a redirect-hardened client.
func NewOpenAIClient(cfg OpenAIConfig) (*OpenAIClient, error) {
	key := strings.TrimSpace(cfg.APIKey)
	if key == "" {
		return nil, errors.New("openai api key is required")
	}

	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = defaultOpenAIModel
	}
	if !openAIModelPattern.MatchString(model) {
		return nil, errors.New("invalid openai model identifier")
	}

	baseURL := strings.TrimSpace(cfg.BaseURL)
	if baseURL == "" {
		baseURL = defaultOpenAIBaseURL
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("invalid openai base url")
	}
	switch parsed.Scheme {
	case "https":
		// Allowed.
	case "http":
		if !isOpenAILoopbackHost(parsed.Hostname()) {
			return nil, errors.New("non-loopback openai base url requires https")
		}
	default:
		return nil, errors.New("unsupported openai base url scheme")
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultOpenAITimeout
	}
	if timeout < minOpenAITimeout {
		timeout = minOpenAITimeout
	}
	if timeout > maxOpenAITimeout {
		timeout = maxOpenAITimeout
	}

	var httpClient *http.Client
	if cfg.Client != nil {
		cloned := *cfg.Client
		if cloned.Timeout <= 0 || cloned.Timeout > timeout {
			cloned.Timeout = timeout
		}
		cloned.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
		httpClient = &cloned
	} else {
		httpClient = &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}

	endpoint := strings.TrimRight(baseURL, "/") + "/chat/completions"
	return &OpenAIClient{
		apiKey:   []byte(key),
		model:    model,
		endpoint: endpoint,
		timeout:  timeout,
		client:   httpClient,
	}, nil
}

func isOpenAILoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Close zeroes the OpenAI API key bytes held in memory.
func (c *OpenAIClient) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.apiKey)
	c.apiKey = nil
}

// Model returns the configured OpenAI model name (safe non-secret metadata).
func (c *OpenAIClient) Model() string {
	if c == nil {
		return ""
	}
	return c.model
}

// String implements fmt.Stringer without ever exposing the API key.
func (c *OpenAIClient) String() string {
	if c == nil {
		return "OpenAIClient(disabled)"
	}
	return fmt.Sprintf("OpenAIClient(model=%s, timeout=%s)", c.model, c.timeout)
}

// EnableOpenAI attaches an optional PII-scrubbed OpenAI client to the private travel Service.
func (s *Service) EnableOpenAI(client *OpenAIClient) {
	if s.openAI != nil && s.openAI != client {
		s.openAI.Close()
	}
	s.openAI = client
}

// HasOpenAI reports whether OpenAI enrichment is enabled on this Service.
func (s *Service) HasOpenAI() bool {
	return s != nil && s.openAI != nil
}

// OpenAIModel returns the configured model identifier or "" when disabled.
func (s *Service) OpenAIModel() string {
	if s == nil || s.openAI == nil {
		return ""
	}
	return s.openAI.Model()
}

func (c *OpenAIClient) bearerHeader() (string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if len(c.apiKey) == 0 {
		return "", errors.New("openai client closed")
	}
	return "Bearer " + string(c.apiKey), nil
}

func (c *OpenAIClient) chatJSON(ctx context.Context, systemPrompt, userPrompt string, maxTokens int) (string, error) {
	if c == nil {
		return "", errors.New("openai client unconfigured")
	}
	authHeader, err := c.bearerHeader()
	if err != nil {
		return "", err
	}

	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	body, err := json.Marshal(map[string]any{
		"model": c.model,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
		"response_format": map[string]string{"type": "json_object"},
		"temperature":     0.3,
		"max_tokens":      maxTokens,
	})
	if err != nil {
		return "", errors.New("openai request encoding failed")
	}

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", errors.New("openai request initialization failed")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", authHeader)

	res, err := c.client.Do(req)
	if err != nil {
		return "", errors.New("openai request unavailable")
	}
	defer res.Body.Close()

	rawResp, err := io.ReadAll(io.LimitReader(res.Body, maxOpenAIResponseBytes+1))
	if err != nil || len(rawResp) > maxOpenAIResponseBytes {
		return "", errors.New("openai response unreadable")
	}
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("openai request rejected with status %d", res.StatusCode)
	}

	var completion struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(rawResp, &completion); err != nil || len(completion.Choices) == 0 {
		return "", errors.New("openai response invalid")
	}
	content := strings.TrimSpace(completion.Choices[0].Message.Content)
	if content == "" {
		return "", errors.New("openai returned empty content")
	}
	return content, nil
}

func decodeSingleJSONObject(raw string, target any) error {
	dec := json.NewDecoder(strings.NewReader(raw))
	if err := dec.Decode(target); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("unexpected trailing json")
	}
	return nil
}

// OpenAIRecommendationItem holds one validated GPT recommendation ranking entry.
type OpenAIRecommendationItem struct {
	PlaceID string   `json:"placeId"`
	Reasons []string `json:"reasons"`
}

type openAIRankCandidate struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Region          string   `json:"region"`
	Category        string   `json:"category,omitempty"`
	CostKRW         *uint64  `json:"costKrw,omitempty"`
	Capabilities    []string `json:"capabilities,omitempty"`
	TaxFreeEligible bool     `json:"taxFreeEligible"`
	DistanceBand    string   `json:"distanceBand"`
}

type openAIRankProfile struct {
	TravelStyle    string   `json:"travelStyle"`
	TripPurpose    string   `json:"tripPurpose"`
	Companions     string   `json:"companions"`
	BudgetTier     string   `json:"budgetTier"`
	DailyBudgetKRW int64    `json:"dailyBudgetKrw"`
	PreferredLang  string   `json:"preferredLang"`
	StayRegion     string   `json:"stayRegion,omitempty"`
	DietaryTags    []string `json:"dietaryTags,omitempty"`
	MobilityNotes  string   `json:"mobilityNotes,omitempty"`
}

func openAIDistanceBand(km *float64) string {
	if km == nil {
		return "unknown"
	}
	switch {
	case *km <= 1.2:
		return "walkable"
	case *km <= 6.0:
		return "short_transit"
	default:
		return "cross_city"
	}
}

// RerankRecommendations sends strictly PII-scrubbed coarse traveler preferences and up to 12
// public catalog candidates to OpenAI, returning anti-hallucination-filtered rankings and reasons.
func (c *OpenAIClient) RerankRecommendations(
	ctx context.Context,
	candidates []RankedPlace,
	profile TravelerProfile,
) ([]OpenAIRecommendationItem, error) {
	if c == nil || len(candidates) == 0 {
		return nil, errors.New("openai reranker unavailable")
	}
	limit := min(len(candidates), hybridTopKForLLM)
	allowed := make(map[string]bool, limit)
	publicCandidates := make([]openAIRankCandidate, 0, limit)
	for i := 0; i < limit; i++ {
		item := candidates[i]
		allowed[item.Place.ID] = true
		var costPtr *uint64
		if cost, ok := places.ParseKRWCost(item.Place); ok {
			v := cost
			costPtr = &v
		}
		publicCandidates = append(publicCandidates, openAIRankCandidate{
			ID:              item.Place.ID,
			Name:            item.Place.Name,
			Region:          item.Place.Region,
			Category:        item.Place.Category,
			CostKRW:         costPtr,
			Capabilities:    item.Place.Capabilities,
			TaxFreeEligible: item.TaxFreeEligible,
			DistanceBand:    openAIDistanceBand(item.DistanceKm),
		})
	}

	lang := profile.PreferredLang
	if !validLanguages[lang] {
		lang = "en"
	}
	safeProfile := openAIRankProfile{
		TravelStyle:    profile.TravelStyle,
		TripPurpose:    profile.TripPurpose,
		Companions:     profile.Companions,
		BudgetTier:     profile.BudgetTier,
		DailyBudgetKRW: profile.DailyBudgetKRW,
		PreferredLang:  lang,
		StayRegion:     profile.StayRegion,
		DietaryTags:    profile.DietaryTags,
		MobilityNotes:  truncateRunes(strings.TrimSpace(ScrubPII(profile.MobilityNotes)), maxOpenAIMobilityNotesRunes),
	}

	payloadBytes, err := json.Marshal(map[string]any{
		"profile":    safeProfile,
		"candidates": publicCandidates,
	})
	if err != nil {
		return nil, err
	}

	systemPrompt := "You are a Korea travel curator. Rank the supplied public candidates for the anonymous traveler profile. " +
		"STRICT RULES: Use ONLY candidate `id` values from the input list, each at most once. Never invent place IDs. " +
		"Write 1-2 short personalized reasons per place (<= 100 chars each) in the profile's preferredLang (ko/en/ja/zh). " +
		"Return ONLY valid JSON matching {\"recommendations\":[{\"placeId\":\"<id>\",\"reasons\":[\"...\"]}]}."

	content, err := c.chatJSON(ctx, systemPrompt, string(payloadBytes), openAIRecommendMaxTokens)
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Recommendations []struct {
			PlaceID string   `json:"placeId"`
			Reasons []string `json:"reasons"`
		} `json:"recommendations"`
	}
	if err := decodeSingleJSONObject(content, &parsed); err != nil {
		return nil, errors.New("invalid openai recommendation json")
	}
	if len(parsed.Recommendations) == 0 {
		return nil, errors.New("openai returned empty recommendations")
	}

	seen := make(map[string]bool, len(parsed.Recommendations))
	out := make([]OpenAIRecommendationItem, 0, len(parsed.Recommendations))
	for _, rec := range parsed.Recommendations {
		id := strings.TrimSpace(rec.PlaceID)
		if !allowed[id] || seen[id] {
			continue
		}
		seen[id] = true
		reasons := make([]string, 0, maxOpenAIReasonsPerPlace)
		for _, r := range rec.Reasons {
			cleaned := truncateRunes(strings.TrimSpace(ScrubPII(r)), maxOpenAIReasonRunes)
			if cleaned == "" {
				continue
			}
			reasons = append(reasons, cleaned)
			if len(reasons) >= maxOpenAIReasonsPerPlace {
				break
			}
		}
		out = append(out, OpenAIRecommendationItem{
			PlaceID: id,
			Reasons: reasons,
		})
	}
	if len(out) == 0 {
		return nil, errors.New("openai returned no valid catalog place ids")
	}
	return out, nil
}

// OpenAIConciergePlace is a strictly public catalog summary provided as concierge context.
type OpenAIConciergePlace struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Region          string `json:"region"`
	Category        string `json:"category,omitempty"`
	PlanningCost    string `json:"planningCost,omitempty"`
	TaxFreeEligible bool   `json:"taxFreeEligible"`
}

// OpenAIConciergeOrder is a strictly non-PII coarse order status summary (no SaleID or OrderRef).
type OpenAIConciergeOrder struct {
	OrderState             string `json:"orderState,omitempty"`
	EscrowState            string `json:"escrowState,omitempty"`
	PickupState            string `json:"pickupState,omitempty"`
	InstantTaxFreeEligible bool   `json:"instantTaxFreeEligible"`
	FulfillmentMode        string `json:"fulfillmentMode,omitempty"`
}

// OpenAIConciergeInput carries strictly PII-scrubbed non-emergency concierge prompt context.
type OpenAIConciergeInput struct {
	Lang          string                 `json:"lang"`
	Category      string                 `json:"category"`
	UserMessage   string                 `json:"userMessage"`
	Order         *OpenAIConciergeOrder  `json:"order,omitempty"`
	NearbyPlaces  []OpenAIConciergePlace `json:"nearbyPlaces,omitempty"`
	PlaybookFacts string                 `json:"playbookFacts,omitempty"`
}

// OpenAIConciergeReply is the validated response synthesized by OpenAI for a non-emergency turn.
type OpenAIConciergeReply struct {
	Reply          string
	Actions        []StructuredAction
	ShouldEscalate bool
}

type openAIRawAction struct {
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Target string `json:"target"`
}

// SynthesizeConcierge generates a localized, PII-scrubbed non-emergency concierge reply with
// strictly allowlisted UI actions. Callers MUST enforce the deterministic emergency safety gate BEFORE calling this.
func (c *OpenAIClient) SynthesizeConcierge(
	ctx context.Context,
	input OpenAIConciergeInput,
	allowedPlaceIDs map[string]bool,
) (OpenAIConciergeReply, error) {
	if c == nil {
		return OpenAIConciergeReply{}, errors.New("openai concierge unavailable")
	}
	lang := input.Lang
	if !validLanguages[lang] {
		lang = "en"
	}
	safeMessage := truncateRunes(strings.TrimSpace(ScrubPII(input.UserMessage)), maxOpenAIConciergeMsgRunes)
	if safeMessage == "" {
		return OpenAIConciergeReply{}, errors.New("empty concierge message")
	}

	nearby := input.NearbyPlaces
	if len(nearby) > 5 {
		nearby = nearby[:5]
	}
	var safeOrder *OpenAIConciergeOrder
	if input.Order != nil {
		safeOrder = &OpenAIConciergeOrder{
			OrderState:             truncateRunes(strings.TrimSpace(ScrubPII(input.Order.OrderState)), 40),
			EscrowState:            truncateRunes(strings.TrimSpace(ScrubPII(input.Order.EscrowState)), 40),
			PickupState:            truncateRunes(strings.TrimSpace(ScrubPII(input.Order.PickupState)), 40),
			InstantTaxFreeEligible: input.Order.InstantTaxFreeEligible,
			FulfillmentMode:        truncateRunes(strings.TrimSpace(ScrubPII(input.Order.FulfillmentMode)), 40),
		}
	}

	payloadBytes, err := json.Marshal(map[string]any{
		"lang":          lang,
		"category":      input.Category,
		"userMessage":   safeMessage,
		"order":         safeOrder,
		"nearbyPlaces":  nearby,
		"playbookFacts": truncateRunes(strings.TrimSpace(input.PlaybookFacts), 1200),
	})
	if err != nil {
		return OpenAIConciergeReply{}, err
	}

	systemPrompt := "You are a helpful Korea travel concierge for a KRWC payment & Instant Tax-Free app. " +
		"Respond warmly and concisely in the requested `lang` (ko/en/ja/zh) using ONLY the supplied nearbyPlaces, order status, and playbookFacts. " +
		"Never invent external URLs, phone numbers, or policies. " +
		"Return ONLY valid JSON: {\"reply\":\"...\",\"actions\":[{\"kind\":\"open_screen|open_place|check_order|open_recap|open_map|escalate|guide\",\"label\":\"...\",\"target\":\"TravelMap|CustomerOrders|OrderPayment|TripEndReturn|TravelProfile|TravelMemories|place:<id>|escalate\"}],\"shouldEscalate\":false}."

	content, err := c.chatJSON(ctx, systemPrompt, string(payloadBytes), openAIConciergeMaxTokens)
	if err != nil {
		return OpenAIConciergeReply{}, err
	}

	var parsed struct {
		Reply          string            `json:"reply"`
		Actions        []openAIRawAction `json:"actions"`
		ShouldEscalate bool              `json:"shouldEscalate"`
	}
	if err := decodeSingleJSONObject(content, &parsed); err != nil {
		return OpenAIConciergeReply{}, errors.New("invalid openai concierge json")
	}

	replyText := strings.TrimSpace(ScrubPII(parsed.Reply))
	if replyText == "" || utf8.RuneCountInString(replyText) > maxConciergeBodyRunes || strings.EqualFold(replyText, safeMessage) {
		return OpenAIConciergeReply{}, errors.New("invalid openai concierge reply")
	}

	actions := sanitizeConciergeActions(parsed.Actions, allowedPlaceIDs)
	return OpenAIConciergeReply{
		Reply:          replyText,
		Actions:        actions,
		ShouldEscalate: parsed.ShouldEscalate,
	}, nil
}

func sanitizeConciergeActions(raw []openAIRawAction, allowedPlaceIDs map[string]bool) []StructuredAction {
	if len(raw) == 0 {
		return nil
	}
	valid := make([]StructuredAction, 0, maxOpenAIActions)
	for _, act := range raw {
		if len(valid) >= maxOpenAIActions {
			break
		}
		kind := strings.TrimSpace(act.Kind)
		if !allowedOpenAIActionKinds[kind] {
			continue
		}
		label := truncateRunes(strings.TrimSpace(ScrubPII(act.Label)), maxOpenAIActionLabelRunes)
		if label == "" {
			continue
		}
		target := strings.TrimSpace(act.Target)
		normalizedTarget, ok := validateConciergeActionTarget(kind, target, allowedPlaceIDs)
		if !ok {
			continue
		}
		valid = append(valid, StructuredAction{
			ID:     fmt.Sprintf("gpt_act_%d", len(valid)+1),
			Label:  label,
			Kind:   kind,
			Target: normalizedTarget,
		})
	}
	return valid
}

func validateConciergeActionTarget(kind, target string, allowedPlaceIDs map[string]bool) (string, bool) {
	lower := strings.ToLower(target)
	if strings.Contains(lower, "://") ||
		strings.HasPrefix(lower, "javascript:") ||
		strings.HasPrefix(lower, "data:") ||
		strings.HasPrefix(lower, "vbscript:") ||
		strings.ContainsAny(target, " \t\r\n") {
		return "", false
	}

	switch kind {
	case "call":
		if allowedOpenAICallTargets[target] {
			return target, true
		}
		return "", false
	case "escalate":
		if allowedOpenAIEscalateTargets[target] {
			return target, true
		}
		return "", false
	case "open_place":
		if strings.HasPrefix(target, "place:") {
			placeID := strings.TrimPrefix(target, "place:")
			if allowedPlaceIDs[placeID] {
				return "place:" + placeID, true
			}
			return "", false
		}
		if allowedPlaceIDs[target] {
			return "place:" + target, true
		}
		return "", false
	case "open_screen":
		if allowedOpenAIScreenTargets[target] {
			return target, true
		}
		if strings.HasPrefix(target, "place:") {
			placeID := strings.TrimPrefix(target, "place:")
			if allowedPlaceIDs[placeID] {
				return "place:" + placeID, true
			}
		}
		return "", false
	case "check_order":
		if target == "" || target == "CustomerOrders" || target == "OrderPayment" {
			return target, true
		}
		return "", false
	case "open_map":
		if target == "" || target == "TravelMap" {
			return target, true
		}
		return "", false
	case "open_recap":
		if target == "" || target == "TravelMemories" || target == "TripEndReturn" {
			return target, true
		}
		return "", false
	case "guide":
		if target == "" || allowedOpenAIScreenTargets[target] {
			return target, true
		}
		return "", false
	default:
		return "", false
	}
}

// OpenAIRecapHighlight is a strictly non-PII highlight entry sent to OpenAI for trip recap prose.
type OpenAIRecapHighlight struct {
	Title  string `json:"title"`
	Mood   string `json:"mood"`
	Region string `json:"region,omitempty"`
}

// OpenAIRecapInput carries aggregate quantitative trip stats and scrubbed highlight titles only.
type OpenAIRecapInput struct {
	Lang             string                 `json:"lang"`
	TripTitle        string                 `json:"tripTitle,omitempty"`
	TotalPlaces      int                    `json:"totalPlaces"`
	UniqueRegions    []string               `json:"uniqueRegions"`
	TotalDistanceKm  float64                `json:"totalDistanceKm"`
	TotalSpentKRW    int64                  `json:"totalSpentKrw"`
	TotalTaxSavedKRW int64                  `json:"totalTaxSavedKrw"`
	TopMood          string                 `json:"topMood"`
	Highlights       []OpenAIRecapHighlight `json:"highlights"`
}

// OpenAIRecapOutput holds validated warm narrative & farewell copy authored by OpenAI.
type OpenAIRecapOutput struct {
	NarrativeSummary string `json:"narrativeSummary"`
	FarewellMessage  string `json:"farewellMessage"`
}

// EnrichTripRecap authors warm localized narrativeSummary and farewellMessage copy while keeping
// all quantitative trip statistics 100% deterministic and never transmitting coordinates or IDs.
func (c *OpenAIClient) EnrichTripRecap(ctx context.Context, input OpenAIRecapInput) (OpenAIRecapOutput, error) {
	if c == nil {
		return OpenAIRecapOutput{}, errors.New("openai recap unavailable")
	}
	lang := input.Lang
	if !validLanguages[lang] {
		lang = "en"
	}
	highlights := make([]OpenAIRecapHighlight, 0, min(len(input.Highlights), maxOpenAIRecapHighlights))
	for i, h := range input.Highlights {
		if i >= maxOpenAIRecapHighlights {
			break
		}
		highlights = append(highlights, OpenAIRecapHighlight{
			Title:  truncateRunes(strings.TrimSpace(ScrubPII(h.Title)), 120),
			Mood:   h.Mood,
			Region: h.Region,
		})
	}
	safeInput := OpenAIRecapInput{
		Lang:             lang,
		TripTitle:        truncateRunes(strings.TrimSpace(ScrubPII(input.TripTitle)), 160),
		TotalPlaces:      input.TotalPlaces,
		UniqueRegions:    input.UniqueRegions,
		TotalDistanceKm:  input.TotalDistanceKm,
		TotalSpentKRW:    input.TotalSpentKRW,
		TotalTaxSavedKRW: input.TotalTaxSavedKRW,
		TopMood:          input.TopMood,
		Highlights:       highlights,
	}

	payloadBytes, err := json.Marshal(safeInput)
	if err != nil {
		return OpenAIRecapOutput{}, err
	}

	systemPrompt := "You are a warm Korea travel storyteller. Using ONLY the provided trip stats and highlight titles, " +
		"write a concise souvenir narrativeSummary (<= 500 chars) and a warm farewellMessage (<= 200 chars) in `lang` (ko/en/ja/zh). " +
		"Preserve exact KRW/km numbers if mentioned; never invent places or personal details. " +
		"Return ONLY valid JSON: {\"narrativeSummary\":\"...\",\"farewellMessage\":\"...\"}."

	content, err := c.chatJSON(ctx, systemPrompt, string(payloadBytes), openAIRecapMaxTokens)
	if err != nil {
		return OpenAIRecapOutput{}, err
	}

	var parsed OpenAIRecapOutput
	if err := decodeSingleJSONObject(content, &parsed); err != nil {
		return OpenAIRecapOutput{}, errors.New("invalid openai recap json")
	}
	narrative := strings.TrimSpace(ScrubPII(parsed.NarrativeSummary))
	farewell := strings.TrimSpace(ScrubPII(parsed.FarewellMessage))
	if narrative == "" || farewell == "" ||
		utf8.RuneCountInString(narrative) > maxOpenAIRecapNarrativeRunes ||
		utf8.RuneCountInString(farewell) > maxOpenAIRecapFarewellRunes {
		return OpenAIRecapOutput{}, errors.New("invalid openai recap text bounds")
	}
	return OpenAIRecapOutput{
		NarrativeSummary: narrative,
		FarewellMessage:  farewell,
	}, nil
}
