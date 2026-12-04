package places

import (
	"sort"
	"time"
)

// DevOpsBranchID is the deterministic demo flagship branch UUID shared across
// P05 opsd --dev, P09 placesd --dev, and P09 recordsd --dev.
const DevOpsBranchID = "00000000-0000-4000-8000-000000000001"

// Attraction branch UUIDs are a cross-product contract: the P05 demo server
// registers the same branches so admission slots on these places can be reserved.
const (
	// GyeongbokgungBranchID is the booking branch of Gyeongbokgung Palace.
	GyeongbokgungBranchID = "a7000000-0000-4000-8000-000000000001"
	// NSeoulTowerBranchID is the booking branch of N Seoul Tower.
	NSeoulTowerBranchID = "a7000000-0000-4000-8000-000000000002"
	// SeongsuAtelierBranchID is the booking branch of the Seongsu atelier.
	SeongsuAtelierBranchID = "a7000000-0000-4000-8000-000000000003"
	// BusanHaeundaeBeachBranchID is the booking branch of Haeundae Beach.
	BusanHaeundaeBeachBranchID = "a7000000-0000-4000-8000-000000000004"
	// BusanGamcheonVillageBranchID is the booking branch of Gamcheon Culture Village.
	BusanGamcheonVillageBranchID = "a7000000-0000-4000-8000-000000000005"
	// JejuSeongsanIlchulbongBranchID is the booking branch of Seongsan Ilchulbong.
	JejuSeongsanIlchulbongBranchID = "a7000000-0000-4000-8000-000000000006"
	// GyeongjuBulguksaBranchID is the booking branch of Bulguksa Temple.
	GyeongjuBulguksaBranchID = "a7000000-0000-4000-8000-000000000007"
	// GyeongjuDonggungWoljiBranchID is the booking branch of Donggung and Wolji.
	GyeongjuDonggungWoljiBranchID = "a7000000-0000-4000-8000-000000000008"
)

// capabilityBooking is the only capability attractions publish: admission
// tickets are reservable but neither pickup nor tax-free goods.
const capabilityBooking = "booking"

func devFloatPtr(v float64) *float64 { return &v }
func devStringPtr(v string) *string  { return &v }

// SeedDevCatalog builds the deterministic public Korea demo catalog shared by
// placesd --dev and recordsd --dev so place IDs, coordinates, Tax-Free capabilities,
// and flagship branch references stay 100% consistent across discovery and AI endpoints.
func SeedDevCatalog(now time.Time) Catalog {
	updated := now.UTC().Truncate(time.Second)
	allHours := make([]OpeningInterval, 0, 7)
	for wd := 0; wd < 7; wd++ {
		allHours = append(allHours, OpeningInterval{
			Weekday:  wd,
			Timezone: "Asia/Seoul",
			Opens:    "00:00",
			Closes:   "23:59",
		})
	}

	seeded := []Place{
		// Seoul districts (all matched by RegionMatches("seoul", ...))
		{
			ID:           "nu54-flagship-cafe",
			Region:       "jongno",
			RegionName:   "Jongno-gu, Seoul",
			Category:     "restaurant",
			Name:         "NU54 Seoul Flagship Cafe",
			Address:      "10 Sejong-daero, Jongno-gu, Seoul",
			Latitude:     devFloatPtr(37.5706),
			Longitude:    devFloatPtr(126.9756),
			BranchRef:    DevOpsBranchID,
			Capabilities: []string{"booking", "pickup", "tax_free", "instant_tax_free"},
			PlanningCost: devStringPtr("18000"),
			PlanningUnit: devStringPtr("KRW"),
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
			Latitude:     devFloatPtr(37.5718),
			Longitude:    devFloatPtr(126.9772),
			BranchRef:    "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
			Capabilities: []string{"booking", "pickup", "tax_free"},
			PlanningCost: devStringPtr("32000"),
			PlanningUnit: devStringPtr("KRW"),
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
			Latitude:     devFloatPtr(37.5796),
			Longitude:    devFloatPtr(126.9770),
			BranchRef:    GyeongbokgungBranchID,
			Capabilities: []string{capabilityBooking},
			PlanningCost: devStringPtr("3000"),
			PlanningUnit: devStringPtr("KRW"),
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
			Latitude:     devFloatPtr(37.5826),
			Longitude:    devFloatPtr(126.9830),
			BranchRef:    "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
			Capabilities: []string{"pickup", "tax_free"},
			PlanningCost: devStringPtr("16000"),
			PlanningUnit: devStringPtr("KRW"),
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
			Latitude:     devFloatPtr(37.5633),
			Longitude:    devFloatPtr(126.9873),
			BranchRef:    "cccccccc-cccc-4ccc-8ccc-cccccccccccc",
			Capabilities: []string{"booking", "pickup", "tax_free", "instant_tax_free"},
			PlanningCost: devStringPtr("45000"),
			PlanningUnit: devStringPtr("KRW"),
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
			Latitude:     devFloatPtr(37.5512),
			Longitude:    devFloatPtr(126.9882),
			BranchRef:    NSeoulTowerBranchID,
			Capabilities: []string{capabilityBooking},
			PlanningCost: devStringPtr("21000"),
			PlanningUnit: devStringPtr("KRW"),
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
			Latitude:     devFloatPtr(37.5563),
			Longitude:    devFloatPtr(126.9236),
			BranchRef:    "dddddddd-dddd-4ddd-8ddd-dddddddddddd",
			Capabilities: []string{"pickup", "tax_free"},
			PlanningCost: devStringPtr("24000"),
			PlanningUnit: devStringPtr("KRW"),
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
			Latitude:     devFloatPtr(37.5445),
			Longitude:    devFloatPtr(127.0560),
			BranchRef:    SeongsuAtelierBranchID,
			Capabilities: []string{capabilityBooking},
			PlanningCost: devStringPtr("12000"),
			PlanningUnit: devStringPtr("KRW"),
			Opening:      allHours,
			Source:       "kto",
			UpdatedAt:    updated,
		},
		// Busan
		{
			ID:           "busan-haeundae-beach",
			Region:       "busan",
			RegionName:   "Busan",
			Category:     "attraction",
			Name:         "Haeundae Beach & Coastal Walk",
			Address:      "264 Haeundaehaebyeon-ro, Haeundae-gu, Busan",
			Latitude:     devFloatPtr(35.1587),
			Longitude:    devFloatPtr(129.1604),
			BranchRef:    BusanHaeundaeBeachBranchID,
			Capabilities: []string{capabilityBooking},
			PlanningCost: devStringPtr("0"),
			PlanningUnit: devStringPtr("KRW"),
			Opening:      allHours,
			Source:       "kto",
			UpdatedAt:    updated,
		},
		{
			ID:           "busan-jagalchi-kitchen",
			Region:       "busan",
			RegionName:   "Busan",
			Category:     "restaurant",
			Name:         "Jagalchi Oceanfront Seafood Dining",
			Address:      "52 Jagalchihaean-ro, Jung-gu, Busan",
			Latitude:     devFloatPtr(35.0966),
			Longitude:    devFloatPtr(129.0306),
			BranchRef:    "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee",
			Capabilities: []string{"booking", "pickup", "tax_free", "instant_tax_free"},
			PlanningCost: devStringPtr("28000"),
			PlanningUnit: devStringPtr("KRW"),
			Opening:      allHours,
			Source:       "operator",
			UpdatedAt:    updated,
		},
		{
			ID:           "busan-gamcheon-village",
			Region:       "busan",
			RegionName:   "Busan",
			Category:     "attraction",
			Name:         "Gamcheon Culture Village",
			Address:      "203 Gamnae 2-ro, Saha-gu, Busan",
			Latitude:     devFloatPtr(35.0975),
			Longitude:    devFloatPtr(129.0106),
			BranchRef:    BusanGamcheonVillageBranchID,
			Capabilities: []string{capabilityBooking},
			PlanningCost: devStringPtr("3000"),
			PlanningUnit: devStringPtr("KRW"),
			Opening:      allHours,
			Source:       "kto",
			UpdatedAt:    updated,
		},
		// Jeju
		{
			ID:           "jeju-aewol-roastery",
			Region:       "jeju",
			RegionName:   "Jeju",
			Category:     "restaurant",
			Name:         "Aewol Oceanfront Citrus Roastery",
			Address:      "25 Aewolbukseo-gil, Aewol-eup, Jeju-si",
			Latitude:     devFloatPtr(33.4628),
			Longitude:    devFloatPtr(126.3106),
			BranchRef:    "ffffffff-ffff-4fff-8fff-ffffffffffff",
			Capabilities: []string{"booking", "pickup", "tax_free", "instant_tax_free"},
			PlanningCost: devStringPtr("19000"),
			PlanningUnit: devStringPtr("KRW"),
			Opening:      allHours,
			Source:       "operator",
			UpdatedAt:    updated,
		},
		{
			ID:           "jeju-seongsan-ilchulbong",
			Region:       "jeju",
			RegionName:   "Jeju",
			Category:     "attraction",
			Name:         "Seongsan Ilchulbong Sunrise Peak",
			Address:      "284-12 Ilchul-ro, Seongsan-eup, Seogwipo-si, Jeju",
			Latitude:     devFloatPtr(33.4581),
			Longitude:    devFloatPtr(126.9425),
			BranchRef:    JejuSeongsanIlchulbongBranchID,
			Capabilities: []string{capabilityBooking},
			PlanningCost: devStringPtr("5000"),
			PlanningUnit: devStringPtr("KRW"),
			Opening:      allHours,
			Source:       "kto",
			UpdatedAt:    updated,
		},
		{
			ID:           "jeju-black-pork-grill",
			Region:       "jeju",
			RegionName:   "Jeju",
			Category:     "restaurant",
			Name:         "Jeju Black Pork Heritage Grill",
			Address:      "14 Gwandeok-ro 15-gil, Jeju-si",
			Latitude:     devFloatPtr(33.4996),
			Longitude:    devFloatPtr(126.5312),
			BranchRef:    "12121212-1212-4121-8121-121212121212",
			Capabilities: []string{"booking", "tax_free"},
			PlanningCost: devStringPtr("36000"),
			PlanningUnit: devStringPtr("KRW"),
			Opening:      allHours,
			Source:       "operator",
			UpdatedAt:    updated,
		},
		// Gyeongju
		{
			ID:           "gyeongju-hwangnidan-teahouse",
			Region:       "gyeongju",
			RegionName:   "Gyeongju",
			Category:     "restaurant",
			Name:         "Hwangnidan-gil Hanok Dessert & Tea",
			Address:      "1080 Poseok-ro, Gyeongju-si, Gyeongsangbuk-do",
			Latitude:     devFloatPtr(35.8375),
			Longitude:    devFloatPtr(129.2096),
			BranchRef:    "34343434-3434-4343-8343-343434343434",
			Capabilities: []string{"booking", "pickup", "tax_free", "instant_tax_free"},
			PlanningCost: devStringPtr("17000"),
			PlanningUnit: devStringPtr("KRW"),
			Opening:      allHours,
			Source:       "operator",
			UpdatedAt:    updated,
		},
		{
			ID:           "gyeongju-bulguksa",
			Region:       "gyeongju",
			RegionName:   "Gyeongju",
			Category:     "attraction",
			Name:         "Bulguksa Temple Heritage Site",
			Address:      "385 Bulguk-ro, Gyeongju-si, Gyeongsangbuk-do",
			Latitude:     devFloatPtr(35.7901),
			Longitude:    devFloatPtr(129.3320),
			BranchRef:    GyeongjuBulguksaBranchID,
			Capabilities: []string{capabilityBooking},
			PlanningCost: devStringPtr("0"),
			PlanningUnit: devStringPtr("KRW"),
			Opening:      allHours,
			Source:       "kto",
			UpdatedAt:    updated,
		},
		{
			ID:           "gyeongju-donggung-wolji",
			Region:       "gyeongju",
			RegionName:   "Gyeongju",
			Category:     "attraction",
			Name:         "Donggung Palace & Wolji Pond",
			Address:      "102 Wonhwa-ro, Gyeongju-si, Gyeongsangbuk-do",
			Latitude:     devFloatPtr(35.8348),
			Longitude:    devFloatPtr(129.2266),
			BranchRef:    GyeongjuDonggungWoljiBranchID,
			Capabilities: []string{capabilityBooking},
			PlanningCost: devStringPtr("3000"),
			PlanningUnit: devStringPtr("KRW"),
			Opening:      allHours,
			Source:       "kto",
			UpdatedAt:    updated,
		},
	}

	sort.Slice(seeded, func(i, j int) bool { return seeded[i].ID < seeded[j].ID })
	return Catalog{
		Version:     1,
		Provider:    "korea_public_dev",
		Environment: "public",
		UpdatedAt:   updated,
		Places:      seeded,
	}
}
