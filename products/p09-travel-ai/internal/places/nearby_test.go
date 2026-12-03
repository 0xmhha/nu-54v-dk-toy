package places

import (
	"math"
	"slices"
	"testing"
	"time"
)

func ptrFloat(v float64) *float64 { return &v }
func ptrStr(v string) *string     { return &v }

func TestHaversineAndRouteDistance(t *testing.T) {
	// Same point -> 0 km.
	if d := HaversineKm(37.5796, 126.9770, 37.5796, 126.9770); d != 0 {
		t.Fatalf("expected 0 km, got %f", d)
	}
	// Gyeongbokgung Palace to Myeongdong Cathedral (~1.95 km).
	seoulShort := HaversineKm(37.5796, 126.9770, 37.5633, 126.9873)
	if seoulShort < 1.7 || seoulShort > 2.3 {
		t.Fatalf("unexpected Gyeongbokgung-Myeongdong distance: %f km", seoulShort)
	}
	// Seoul City Hall to Busan Station (~325 km).
	seoulBusan := HaversineKm(37.5665, 126.9780, 35.1152, 129.0422)
	if seoulBusan < 315 || seoulBusan > 335 {
		t.Fatalf("unexpected Seoul-Busan distance: %f km", seoulBusan)
	}

	route := [][2]float64{
		{37.5796, 126.9770}, // Gyeongbokgung
		{37.5826, 126.9830}, // Bukchon
		{37.5633, 126.9873}, // Myeongdong
	}
	leg1 := HaversineKm(route[0][0], route[0][1], route[1][0], route[1][1])
	leg2 := HaversineKm(route[1][0], route[1][1], route[2][0], route[2][1])
	total := RouteDistanceKm(route)
	if math.Abs(total-(leg1+leg2)) > 0.01 {
		t.Fatalf("route distance mismatch: got %f want ~%f", total, leg1+leg2)
	}
	if RouteDistanceKm([][2]float64{{37.5, 126.9}}) != 0 {
		t.Fatal("single waypoint should have 0 distance")
	}
}

func TestCatalogNearbyFilteringRankingAndTags(t *testing.T) {
	now := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	catalog := Catalog{
		Version:     5,
		Provider:    "korea_fixture",
		Environment: "public",
		UpdatedAt:   now,
		Places: []Place{
			{
				ID: "gyeongbokgung", Region: "jongno", Category: "attraction", Name: "Gyeongbokgung Palace",
				Address: "161 Sajik-ro, Jongno-gu", Latitude: ptrFloat(37.5796), Longitude: ptrFloat(126.9770),
				PlanningCost: ptrStr("3000"), PlanningUnit: ptrStr("KRW"), Source: "kto", UpdatedAt: now,
			},
			{
				ID: "tosokchon", Region: "jongno", Category: "restaurant", Name: "Tosokchon Samgyetang",
				Address: "5 Jahamun-ro 5-gil", Latitude: ptrFloat(37.5777), Longitude: ptrFloat(126.9716),
				BranchRef: "11111111-1111-4111-8111-111111111111", Capabilities: []string{"booking", "pickup"},
				PlanningCost: ptrStr("22000"), PlanningUnit: ptrStr("KRW"), Source: "operator", UpdatedAt: now,
			},
			{
				ID: "myeongdong-shop", Region: "junggu", Category: "restaurant", Name: "Myeongdong Kyoja",
				Address: "29 Myeongdong 10-gil", Latitude: ptrFloat(37.5625), Longitude: ptrFloat(126.9856),
				BranchRef: "22222222-2222-4222-8222-222222222222", Capabilities: []string{"pickup"},
				PlanningCost: ptrStr("12000"), PlanningUnit: ptrStr("KRW"), Source: "operator", UpdatedAt: now,
			},
			{
				ID: "busan-haeundae", Region: "busan", Category: "attraction", Name: "Haeundae Beach",
				Address: "Haeundae-gu, Busan", Latitude: ptrFloat(35.1587), Longitude: ptrFloat(129.1604),
				PlanningCost: ptrStr("0"), PlanningUnit: ptrStr("KRW"), Source: "kto", UpdatedAt: now,
			},
			{
				ID: "no-coords", Region: "jongno", Category: "attraction", Name: "Unmapped Pop-up",
				Address: "Jongno-gu", Source: "kto", UpdatedAt: now,
			},
		},
	}

	// Anchor near Gyeongbokgung Palace.
	results, err := catalog.Nearby(NearbyQuery{
		Latitude: 37.5785, Longitude: 126.9750, RadiusKm: 5.0,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("expected 3 Seoul places within 5km (excluding Busan & unmapped), got %d", len(results))
	}
	if results[0].Place.ID != "gyeongbokgung" || results[1].Place.ID != "tosokchon" || results[2].Place.ID != "myeongdong-shop" {
		t.Fatalf("unexpected distance order: %s, %s, %s", results[0].Place.ID, results[1].Place.ID, results[2].Place.ID)
	}
	if !results[1].KRWCPrepayReady || !results[1].Bookable || !results[1].PickupReady || !results[1].TaxFreeEligible {
		t.Fatalf("tosokchon flags incorrect: %+v", results[1])
	}
	if !slices.Contains(results[1].Tags, "krwc-prepay") || !slices.Contains(results[1].Tags, "tax-free-15k") || !slices.Contains(results[1].Tags, "food") {
		t.Fatalf("tosokchon tags missing expected labels: %v", results[1].Tags)
	}
	if results[0].WalkMinutes < 1 || results[2].TransitMinutes < 1 {
		t.Fatalf("invalid ETA minutes: walk=%d transit=%d", results[0].WalkMinutes, results[2].TransitMinutes)
	}

	// Explicit Tax-Free branch override can disable a branch.
	overrideRes, err := catalog.NearbyWithTaxFree(NearbyQuery{
		Latitude: 37.5785, Longitude: 126.9750, RadiusKm: 5.0, Capability: "booking",
	}, map[string]bool{"11111111-1111-4111-8111-111111111111": false})
	if err != nil || len(overrideRes) != 1 || overrideRes[0].TaxFreeEligible {
		t.Fatalf("tax-free branch override not respected: %+v %v", overrideRes, err)
	}

	// MaxCostKRW & region & category filter.
	maxCost := uint64(15000)
	filtered, err := catalog.Nearby(NearbyQuery{
		Latitude: 37.5785, Longitude: 126.9750, RadiusKm: 5.0,
		Category: "restaurant", MaxCostKRW: &maxCost, Limit: 1,
	})
	if err != nil || len(filtered) != 1 || filtered[0].Place.ID != "myeongdong-shop" {
		t.Fatalf("budget/category filter failed: %+v %v", filtered, err)
	}

	// Validation errors.
	for name, q := range map[string]NearbyQuery{
		"bad_lat":        {Latitude: 95, Longitude: 127},
		"bad_lng":        {Latitude: 37, Longitude: 185},
		"nan":            {Latitude: math.NaN(), Longitude: 127},
		"negative_rad":   {Latitude: 37, Longitude: 127, RadiusKm: -1},
		"huge_rad":       {Latitude: 37, Longitude: 127, RadiusKm: 999},
		"bad_category":   {Latitude: 37, Longitude: 127, Category: "casino"},
		"bad_capability": {Latitude: 37, Longitude: 127, Capability: "teleport"},
		"bad_region":     {Latitude: 37, Longitude: 127, Region: "../etc"},
	} {
		if _, err := catalog.Nearby(q); err == nil {
			t.Errorf("expected error for %s", name)
		}
	}
}

func TestNearbyTaxFreeCapabilitiesAndSeoulRegionAggregation(t *testing.T) {
	now := time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC)
	cat := SeedDevCatalog(now)

	// Filtering by region="seoul" must match Jongno/Junggu/Yongsan places near central Seoul.
	seoulNearby, err := cat.Nearby(NearbyQuery{
		Latitude: 37.5706, Longitude: 126.9756, RadiusKm: 5.0, Region: "seoul",
	})
	if err != nil {
		t.Fatalf("Nearby(region=seoul) failed: %v", err)
	}
	if len(seoulNearby) < 5 {
		t.Fatalf("expected >=5 Seoul places within 5km, got %d", len(seoulNearby))
	}

	// Filtering by capability="tax_free" and "instant_tax_free" must succeed.
	tfNearby, err := cat.Nearby(NearbyQuery{
		Latitude: 37.5706, Longitude: 126.9756, RadiusKm: 10.0, Region: "seoul", Capability: "tax_free",
	})
	if err != nil || len(tfNearby) == 0 {
		t.Fatalf("Nearby(capability=tax_free) failed: count=%d err=%v", len(tfNearby), err)
	}
	itfNearby, err := cat.Nearby(NearbyQuery{
		Latitude: 37.5706, Longitude: 126.9756, RadiusKm: 10.0, Region: "seoul", Capability: "instant_tax_free",
	})
	if err != nil || len(itfNearby) == 0 {
		t.Fatalf("Nearby(capability=instant_tax_free) failed: count=%d err=%v", len(itfNearby), err)
	}

	// Explicit tax_free capability makes a place IsTaxFreeEligible even with cost < 15000 and no pickup.
	lowCostTaxFree := Place{
		ID:           "mini-boutique",
		Region:       "jongno",
		Name:         "Mini Souvenir Boutique",
		Address:      "1 Jongno",
		BranchRef:    "11111111-1111-4111-8111-111111111111",
		Capabilities: []string{"tax_free"},
		PlanningCost: ptrStr("10000"),
		PlanningUnit: ptrStr("KRW"),
		Source:       "operator",
		UpdatedAt:    now,
	}
	if !IsTaxFreeEligible(lowCostTaxFree, nil) {
		t.Fatal("place with explicit tax_free capability should be tax-free eligible")
	}
	if IsTaxFreeEligible(lowCostTaxFree, map[string]bool{lowCostTaxFree.BranchRef: false}) {
		t.Fatal("explicit taxFreeBranches=false override must still disable tax-free eligibility")
	}
}
