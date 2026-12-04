package main

import (
	"context"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/commerce"
)

var strictTravelUUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func devTravelOptions(t *testing.T, ds *DevServer, branch string) (int, commerce.PublicTravelOptionsReply, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	ds.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v2/customer/travel/"+branch+"/options", nil))
	var reply commerce.PublicTravelOptionsReply
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
			t.Fatalf("decode options: %v", err)
		}
	}
	return rec.Code, reply, rec.Body.String()
}

func TestDevAttractionTravelOptions(t *testing.T) {
	ds, err := NewDevServer(context.Background(), "http://localhost:5173")
	if err != nil {
		t.Fatal(err)
	}
	if len(devAttractions) != 8 {
		t.Fatalf("attraction table has %d rows, want 8", len(devAttractions))
	}
	seenSlots := map[string]string{}
	for _, a := range devAttractions {
		t.Run(a.Label, func(t *testing.T) {
			code, reply, body := devTravelOptions(t, ds, a.ID)
			if code != http.StatusOK {
				t.Fatalf("options got %d: %s", code, body)
			}
			if len(reply.Slots) == 0 {
				t.Fatal("no slots")
			}
			wantKRW := a.TicketKRW
			if wantKRW == 0 {
				wantKRW = devGuidedTourKRW
			}
			want := big.NewInt(wantKRW * devWonBaseUnits)
			for _, s := range reply.Slots {
				if !strictTravelUUID.MatchString(s.ID) {
					t.Errorf("slot id %q is not a v4 UUID", s.ID)
				}
				if prev, dup := seenSlots[s.ID]; dup {
					t.Errorf("slot id %s reused (also %s)", s.ID, prev)
				}
				seenSlots[s.ID] = a.ID
				dep, ok1 := new(big.Int).SetString(s.Deposit, 10)
				bal, ok2 := new(big.Int).SetString(s.Balance, 10)
				if !ok1 || !ok2 {
					t.Fatalf("bad amounts %q %q", s.Deposit, s.Balance)
				}
				if dep.Sign() <= 0 || bal.Sign() < 0 {
					t.Errorf("deposit %s balance %s violate deposit>0, balance>=0", dep, bal)
				}
				if new(big.Int).Add(dep, bal).Cmp(want) != 0 {
					t.Errorf("deposit+balance=%s want %s", new(big.Int).Add(dep, bal), want)
				}
				unit := big.NewInt(devWonBaseUnits)
				if new(big.Int).Mod(dep, unit).Sign() != 0 || new(big.Int).Mod(bal, unit).Sign() != 0 {
					t.Errorf("amounts not whole won: %s %s", dep, bal)
				}
				if s.Remaining <= 0 {
					t.Errorf("remaining %d", s.Remaining)
				}
			}
		})
	}
}

func TestDevAttractionFreeSiteGetsGuidedTour(t *testing.T) {
	ds, err := NewDevServer(context.Background(), "http://localhost:5173")
	if err != nil {
		t.Fatal(err)
	}
	free := 0
	for _, a := range devAttractions {
		if a.TicketKRW != 0 {
			continue
		}
		free++
		_, reply, _ := devTravelOptions(t, ds, a.ID)
		dep, _ := new(big.Int).SetString(reply.Slots[0].Deposit, 10)
		bal, _ := new(big.Int).SetString(reply.Slots[0].Balance, 10)
		if got := new(big.Int).Add(dep, bal).Int64(); got != devGuidedTourKRW*devWonBaseUnits {
			t.Errorf("%s total %d, want guided tour %d", a.Label, got, devGuidedTourKRW*devWonBaseUnits)
		}
	}
	if free == 0 {
		t.Fatal("no free attraction in table")
	}
}

func TestDevTravelOptionsUnknownAndRestaurant(t *testing.T) {
	ds, err := NewDevServer(context.Background(), "http://localhost:5173")
	if err != nil {
		t.Fatal(err)
	}
	if code, _, _ := devTravelOptions(t, ds, "a7000000-0000-4000-8000-0000000000ff"); code != http.StatusNotFound {
		t.Fatalf("unknown branch got %d, want 404", code)
	}
	code, reply, body := devTravelOptions(t, ds, devBranchID)
	if code != http.StatusOK {
		t.Fatalf("restaurant got %d: %s", code, body)
	}
	if len(reply.Slots) != 2 {
		t.Fatalf("restaurant slots %d, want 2", len(reply.Slots))
	}
	want := []struct{ id, deposit, balance string }{
		{"00000000-0000-4000-8000-000000000701", "500000", "1500000"},
		{"00000000-0000-4000-8000-000000000702", "500000", "1500000"},
	}
	for i, w := range want {
		s := reply.Slots[i]
		if s.ID != w.id || s.Deposit != w.deposit || s.Balance != w.balance || s.Cancellation != "free_until_2h_before" {
			t.Errorf("restaurant slot %d changed: %+v", i, s)
		}
	}
	if len(reply.PickupWindows) != 1 || reply.PickupWindows[0].ID != "00000000-0000-4000-8000-000000000801" {
		t.Errorf("restaurant pickup windows changed: %+v", reply.PickupWindows)
	}
}

func TestDevAttractionBranchesKeepOtherEndpointsWorking(t *testing.T) {
	ds, err := NewDevServer(context.Background(), "http://localhost:5173")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range devAttractions {
		for _, path := range []string{
			"/v2/operations/state/" + a.ID,
			"/v2/customer/stores/" + a.ID,
			"/v2/customer/stores/" + a.ID + "/menu/main",
		} {
			rec := httptest.NewRecorder()
			ds.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code >= http.StatusInternalServerError {
				t.Errorf("%s got %d", path, rec.Code)
			}
		}
	}
	rec := httptest.NewRecorder()
	ds.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v2/customer/stores", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("stores got %d", rec.Code)
	}
}
