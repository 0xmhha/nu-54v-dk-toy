package places

import (
	"errors"
	"math"
	"slices"
	"sort"
	"strconv"
)

const (
	earthRadiusKm          = 6371.0088
	defaultNearbyRadiusKm  = 5.0
	maxNearbyRadiusKm      = 50.0
	defaultNearbyLimit     = 20
	maxNearbyLimit         = 100
	instantTaxFreeMinKRW   = 15000
	walkingSpeedKmPerHour  = 4.5
	transitSpeedKmPerHour  = 22.0
	transitBoardingMinutes = 5
)

// NearbyQuery filters and ranks published places around a geographic anchor.
type NearbyQuery struct {
	Latitude   float64
	Longitude  float64
	RadiusKm   float64
	Region     string
	Category   string
	Capability string
	MaxCostKRW *uint64
	Limit      int
}

// NearbyPlace enriches a published Place with geo-distance, travel ETA,
// KRWC prepay/tax-free readiness, and deterministic discovery tags.
type NearbyPlace struct {
	Place           Place    `json:"place"`
	DistanceKm      float64  `json:"distanceKm"`
	WalkMinutes     int      `json:"walkMinutes"`
	TransitMinutes  int      `json:"transitMinutes"`
	Bookable        bool     `json:"bookable"`
	PickupReady     bool     `json:"pickupReady"`
	KRWCPrepayReady bool     `json:"krwcPrepayReady"`
	TaxFreeEligible bool     `json:"taxFreeEligible"`
	Tags            []string `json:"tags"`
}

// IsValidCoord checks whether latitude and longitude are finite WGS-84 coordinates.
func IsValidCoord(lat, lng float64) bool {
	return !math.IsNaN(lat) && !math.IsInf(lat, 0) &&
		!math.IsNaN(lng) && !math.IsInf(lng, 0) &&
		lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180
}

// HaversineKm returns the great-circle distance in kilometers between two WGS-84 points.
func HaversineKm(lat1, lng1, lat2, lng2 float64) float64 {
	const rad = math.Pi / 180.0
	dLat := (lat2 - lat1) * rad
	dLng := (lng2 - lng1) * rad
	a := math.Pow(math.Sin(dLat/2), 2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Pow(math.Sin(dLng/2), 2)
	if a < 0 {
		a = 0
	} else if a > 1 {
		a = 1
	}
	return 2 * earthRadiusKm * math.Asin(math.Sqrt(a))
}

// RouteDistanceKm sums sequential Haversine leg distances across [lat, lng] waypoints.
func RouteDistanceKm(points [][2]float64) float64 {
	if len(points) < 2 {
		return 0
	}
	var total float64
	for i := 1; i < len(points); i++ {
		if !IsValidCoord(points[i-1][0], points[i-1][1]) || !IsValidCoord(points[i][0], points[i][1]) {
			continue
		}
		total += HaversineKm(points[i-1][0], points[i-1][1], points[i][0], points[i][1])
	}
	return round3(total)
}

// ParseKRWCost returns the exact integer KRW planning cost when published in KRW.
func ParseKRWCost(p Place) (uint64, bool) {
	if p.PlanningCost == nil || p.PlanningUnit == nil || *p.PlanningUnit != "KRW" {
		return 0, false
	}
	v, err := strconv.ParseUint(*p.PlanningCost, 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// IsTaxFreeEligible reports whether a published place supports KRWC instant Tax-Free
// based on explicit opt-in branch configuration, published tax_free capabilities,
// or Korea's 15,000 KRW threshold.
func IsTaxFreeEligible(p Place, taxFreeBranches map[string]bool) bool {
	if p.BranchRef == "" || len(p.Capabilities) == 0 {
		return false
	}
	if taxFreeBranches != nil {
		if allowed, exists := taxFreeBranches[p.BranchRef]; exists {
			return allowed
		}
	}
	if slices.Contains(p.Capabilities, "tax_free") || slices.Contains(p.Capabilities, "instant_tax_free") {
		return true
	}
	// Admission tickets are services, so the price threshold never makes an
	// attraction tax-free; only an explicit capability or branch override can.
	if cost, ok := ParseKRWCost(p); ok && cost >= instantTaxFreeMinKRW && p.Category != "attraction" {
		return true
	}
	return slices.Contains(p.Capabilities, "pickup")
}

// DeriveTags constructs deterministic discovery tags from approved public place fields.
func DeriveTags(p Place, taxFreeEligible bool) []string {
	tags := make([]string, 0, 8)
	if p.Region != "" {
		tags = append(tags, "region:"+p.Region)
	}
	switch p.Category {
	case "restaurant":
		tags = append(tags, "food", "dining")
	case "attraction":
		tags = append(tags, "sightseeing", "culture")
	}
	if p.BranchRef != "" && len(p.Capabilities) > 0 {
		tags = append(tags, "krwc-prepay")
	}
	if slices.Contains(p.Capabilities, "booking") {
		tags = append(tags, "booking")
	}
	if slices.Contains(p.Capabilities, "pickup") {
		tags = append(tags, "pickup")
	}
	if taxFreeEligible {
		tags = append(tags, "tax-free-15k")
	}
	if cost, ok := ParseKRWCost(p); ok {
		switch {
		case cost == 0:
			tags = append(tags, "free")
		case cost <= 15000:
			tags = append(tags, "budget-friendly")
		case cost <= 50000:
			tags = append(tags, "moderate")
		default:
			tags = append(tags, "premium")
		}
	}
	return tags
}

// Nearby returns catalog places within the requested radius sorted by ascending Haversine distance.
func (c Catalog) Nearby(q NearbyQuery) ([]NearbyPlace, error) {
	return c.NearbyWithTaxFree(q, nil)
}

// NearbyWithTaxFree filters and ranks nearby places using optional verified Tax-Free branch flags.
func (c Catalog) NearbyWithTaxFree(q NearbyQuery, taxFreeBranches map[string]bool) ([]NearbyPlace, error) {
	if !IsValidCoord(q.Latitude, q.Longitude) {
		return nil, errors.New("invalid anchor coordinates")
	}
	radius := q.RadiusKm
	if radius == 0 {
		radius = defaultNearbyRadiusKm
	}
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 || radius > maxNearbyRadiusKm {
		return nil, errors.New("invalid search radius")
	}
	if q.Region != "" && !slug.MatchString(q.Region) {
		return nil, errors.New("invalid region filter")
	}
	if q.Category != "" && q.Category != "all" && q.Category != "restaurant" && q.Category != "attraction" {
		return nil, errors.New("invalid category filter")
	}
	if q.Capability != "" && !IsValidCapability(q.Capability) {
		return nil, errors.New("invalid capability filter")
	}
	limit := q.Limit
	if limit <= 0 {
		limit = defaultNearbyLimit
	}
	if limit > maxNearbyLimit {
		limit = maxNearbyLimit
	}

	results := make([]NearbyPlace, 0)
	for _, p := range c.Places {
		if p.Latitude == nil || p.Longitude == nil || !IsValidCoord(*p.Latitude, *p.Longitude) {
			continue
		}
		if q.Region != "" && !RegionMatches(q.Region, p.Region) {
			continue
		}
		if q.Category != "" && q.Category != "all" && p.Category != q.Category {
			continue
		}
		if q.Capability != "" && !slices.Contains(p.Capabilities, q.Capability) {
			continue
		}
		if q.MaxCostKRW != nil {
			cost, ok := ParseKRWCost(p)
			if ok && cost > *q.MaxCostKRW {
				continue
			}
		}
		dist := HaversineKm(q.Latitude, q.Longitude, *p.Latitude, *p.Longitude)
		if dist > radius {
			continue
		}
		bookable := slices.Contains(p.Capabilities, "booking")
		pickupReady := slices.Contains(p.Capabilities, "pickup")
		krwcReady := p.BranchRef != "" && len(p.Capabilities) > 0
		taxFree := IsTaxFreeEligible(p, taxFreeBranches)
		results = append(results, NearbyPlace{
			Place:           p,
			DistanceKm:      round3(dist),
			WalkMinutes:     estimateWalkMinutes(dist),
			TransitMinutes:  estimateTransitMinutes(dist),
			Bookable:        bookable,
			PickupReady:     pickupReady,
			KRWCPrepayReady: krwcReady,
			TaxFreeEligible: taxFree,
			Tags:            DeriveTags(p, taxFree),
		})
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].DistanceKm != results[j].DistanceKm {
			return results[i].DistanceKm < results[j].DistanceKm
		}
		return results[i].Place.ID < results[j].Place.ID
	})
	if len(results) > limit {
		results = results[:limit]
	}
	return results, nil
}

func estimateWalkMinutes(distanceKm float64) int {
	mins := int(math.Ceil((distanceKm / walkingSpeedKmPerHour) * 60.0))
	if mins < 1 {
		return 1
	}
	return mins
}

func estimateTransitMinutes(distanceKm float64) int {
	if distanceKm <= 0.4 {
		return estimateWalkMinutes(distanceKm)
	}
	mins := transitBoardingMinutes + int(math.Ceil((distanceKm/transitSpeedKmPerHour)*60.0))
	if mins < 1 {
		return 1
	}
	return mins
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}
