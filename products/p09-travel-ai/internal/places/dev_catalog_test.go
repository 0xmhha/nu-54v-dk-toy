package places

import (
	"slices"
	"testing"
	"time"
)

func TestDevCatalogAttractionsAreBookable(t *testing.T) {
	cat := SeedDevCatalog(time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC))
	byID := make(map[string]Place, len(cat.Places))
	for _, p := range cat.Places {
		byID[p.ID] = p
	}
	cases := []struct {
		id        string
		branchRef string
	}{
		{"gyeongbokgung", GyeongbokgungBranchID},
		{"n-seoul-tower", NSeoulTowerBranchID},
		{"seongsu-atelier", SeongsuAtelierBranchID},
		{"busan-haeundae-beach", BusanHaeundaeBeachBranchID},
		{"busan-gamcheon-village", BusanGamcheonVillageBranchID},
		{"jeju-seongsan-ilchulbong", JejuSeongsanIlchulbongBranchID},
		{"gyeongju-bulguksa", GyeongjuBulguksaBranchID},
		{"gyeongju-donggung-wolji", GyeongjuDonggungWoljiBranchID},
	}
	// Literal UUIDs pin the cross-product contract with the p05 demo server.
	wantUUIDs := []string{
		"a7000000-0000-4000-8000-000000000001", "a7000000-0000-4000-8000-000000000002",
		"a7000000-0000-4000-8000-000000000003", "a7000000-0000-4000-8000-000000000004",
		"a7000000-0000-4000-8000-000000000005", "a7000000-0000-4000-8000-000000000006",
		"a7000000-0000-4000-8000-000000000007", "a7000000-0000-4000-8000-000000000008",
	}
	attractions := 0
	for _, p := range cat.Places {
		if p.Category == "attraction" {
			attractions++
		}
	}
	if attractions != len(cases) {
		t.Fatalf("catalog has %d attractions, contract covers %d", attractions, len(cases))
	}
	for i, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			if tc.branchRef != wantUUIDs[i] {
				t.Fatalf("const = %q, want contract %q", tc.branchRef, wantUUIDs[i])
			}
			p, ok := byID[tc.id]
			if !ok || p.Category != "attraction" {
				t.Fatalf("attraction %q missing or wrong category: %+v", tc.id, p)
			}
			if p.BranchRef != tc.branchRef {
				t.Fatalf("BranchRef = %q, want %q", p.BranchRef, tc.branchRef)
			}
			if !slices.Equal(p.Capabilities, []string{"booking"}) {
				t.Fatalf("Capabilities = %v, want [booking]", p.Capabilities)
			}
		})
	}
}

func TestDevCatalogBranchRefsUnique(t *testing.T) {
	cat := SeedDevCatalog(time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC))
	seen := make(map[string]string)
	for _, p := range cat.Places {
		if p.BranchRef == "" {
			continue
		}
		if prev, dup := seen[p.BranchRef]; dup {
			t.Fatalf("BranchRef %q shared by %q and %q", p.BranchRef, prev, p.ID)
		}
		seen[p.BranchRef] = p.ID
	}
}

func TestDevCatalogNearbySeoulIncludesBookableAttraction(t *testing.T) {
	cat := SeedDevCatalog(time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC))
	got, err := cat.Nearby(NearbyQuery{
		Latitude: 37.5706, Longitude: 126.9756, RadiusKm: 10, Region: "seoul", Category: "attraction",
	})
	if err != nil {
		t.Fatalf("Nearby: %v", err)
	}
	found := false
	for _, np := range got {
		if np.Bookable && np.Place.Category == "attraction" {
			found = true
		}
		// Admission tickets are not tax-free goods, whatever their price.
		if np.TaxFreeEligible || np.PickupReady {
			t.Fatalf("attraction %q must not be tax-free/pickup ready: %+v", np.Place.ID, np)
		}
	}
	if !found {
		t.Fatalf("no bookable attraction in nearby Seoul results: %+v", got)
	}
}
