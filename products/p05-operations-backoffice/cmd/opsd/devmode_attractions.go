package main

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/commerce"
)

const (
	// devWonBaseUnits is one won in base units of the dev won asset (2 decimals).
	// The ledger accepts booking terms in whole won only (migration 127).
	devWonBaseUnits int64 = 100

	// devGuidedTourKRW is the paid guided-tour price offered at attractions
	// that are free to enter, so that a booking always carries a payment.
	devGuidedTourKRW int64 = 10000

	devAttractionSlotCount = 3
	devAttractionSlotStep  = 2 * time.Hour
	devAttractionCapacity  = 20
)

// Attraction branch IDs. They match the branch refs of the p09 dev place catalog.
const (
	devGyeongbokgungID = "a7000000-0000-4000-8000-000000000001"
	devNSeoulTowerID   = "a7000000-0000-4000-8000-000000000002"
	devSeongsuID       = "a7000000-0000-4000-8000-000000000003"
	devHaeundaeID      = "a7000000-0000-4000-8000-000000000004"
	devGamcheonID      = "a7000000-0000-4000-8000-000000000005"
	devSeongsanID      = "a7000000-0000-4000-8000-000000000006"
	devBulguksaID      = "a7000000-0000-4000-8000-000000000007"
	devDonggungID      = "a7000000-0000-4000-8000-000000000008"
)

// devAttraction is one tourist attraction offered as a dev bookable branch.
type devAttraction struct {
	ID    string
	Label string
	// TicketKRW is the admission price in whole won. Zero means free entry.
	TicketKRW int64
}

// devAttractions is the single table of attraction branches. Adding an
// attraction is one more row here.
var devAttractions = []devAttraction{
	{devGyeongbokgungID, "Gyeongbokgung Palace", 3000},
	{devNSeoulTowerID, "N Seoul Tower Observatory", 21000},
	{devSeongsuID, "Seongsu Craft Atelier", 12000},
	{devHaeundaeID, "Haeundae Beach & Coastal Walk", 0},
	{devGamcheonID, "Gamcheon Culture Village", 3000},
	{devSeongsanID, "Seongsan Ilchulbong Sunrise Peak", 5000},
	{devBulguksaID, "Bulguksa Temple Heritage Site", 0},
	{devDonggungID, "Donggung Palace & Wolji Pond", 3000},
}

// devAttractionByID returns the attraction table row for a branch ID.
func devAttractionByID(id string) (devAttraction, bool) {
	for _, a := range devAttractions {
		if a.ID == id {
			return a, true
		}
	}
	return devAttraction{}, false
}

// payableKRW is what a visitor pays in whole won: the ticket, or the guided
// tour at free sites.
func (a devAttraction) payableKRW() int64 {
	if a.TicketKRW > 0 {
		return a.TicketKRW
	}
	return devGuidedTourKRW
}

// terms splits the payable amount into a deposit and a balance, both whole won.
// The deposit is half of the whole-won total rounded down, and at least one won,
// because the ledger requires deposit > 0.
func (a devAttraction) terms() (deposit, balance string) {
	total := a.payableKRW()
	dep := max(total/2, 1)
	return strconv.FormatInt(dep*devWonBaseUnits, 10), strconv.FormatInt((total-dep)*devWonBaseUnits, 10)
}

// newDevAttractionState returns an open branch state without a tax-free shop,
// instant tax refund or kiosk orders.
func newDevAttractionState(now time.Time) *devBranchState {
	return &devBranchState{
		Mode:       "open",
		ChangedBy:  devOperatorID,
		ChangedAt:  now,
		Today:      now.Format("2006-01-02"),
		ClosedDays: []devClosedDayEntry{},
		SoldOut:    []devSoldOutEntry{},
		Log:        []devStateLogEntry{},
		Me:         devOperatorID,
	}
}

// devAttractionSlotID derives a stable version-4 UUID for slot index of a branch.
func devAttractionSlotID(branch string, index int) string {
	sum := sha256.Sum256([]byte("nu54-dev-attraction-slot:" + branch + ":" + strconv.Itoa(index)))
	sum[6] = sum[6]&0x0f | 0x40
	sum[8] = sum[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

// devAttractionSlots builds admission or tour slots starting at base.
func devAttractionSlots(a devAttraction, base time.Time, asset string, chainID int32, priceVer int64, noShow string) []commerce.TravelSlot {
	deposit, balance := a.terms()
	slots := make([]commerce.TravelSlot, 0, devAttractionSlotCount)
	for i := range devAttractionSlotCount {
		starts := base.Add(time.Duration(i) * devAttractionSlotStep)
		slots = append(slots, commerce.TravelSlot{
			ID:     devAttractionSlotID(a.ID, i),
			Starts: starts,
			TravelTerms: commerce.TravelTerms{
				Terms:        1,
				Cancellation: "free_until_2h_before",
				Asset:        asset,
				Deposit:      deposit,
				Balance:      balance,
				PriceVersion: &priceVer,
				NoShow:       &noShow,
				ChainID:      &chainID,
				Cutoff:       starts.Add(-2 * time.Hour),
			},
			Remaining: devAttractionCapacity,
		})
	}
	return slots
}

// devBranchLabels returns the display labels of the restaurant and every attraction branch.
func devBranchLabels() map[string]string {
	labels := make(map[string]string, 1+len(devAttractions))
	labels[devBranchID] = "NU54 Seoul Flagship Cafe"
	for _, a := range devAttractions {
		labels[a.ID] = a.Label
	}
	return labels
}

// registerDevAttractions adds the attraction branches to the dev server.
// The caller must hold no lock; it is meant for construction time.
func (ds *DevServer) registerDevAttractions(now time.Time) {
	for _, a := range devAttractions {
		ds.branchState[a.ID] = newDevAttractionState(now)
	}
}
