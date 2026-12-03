package places

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestSignedRegionLookupHasSameMapListPlaceIDs(t *testing.T) {
	key, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"version":4,"provider":"local_fixture","environment":"synthetic","updatedAt":"2026-11-20T00:00:00Z","places":[
{"id":"landmark","region":"jongno","name":"Sample landmark","address":"Sample plaza","longitude":126.97,"latitude":37.57,"source":"lab gazetteer","updatedAt":"2026-11-20T00:00:00Z","opening":[{"weekday":1,"timezone":"Asia/Seoul","opens":"9:00","closes":"10:00"}]},
{"id":"merchant","region":"jongno","name":"Sample cafe","address":"Sample corner","branchRef":"11111111-1111-4111-8111-111111111111","capabilities":["booking","pickup"],"source":"lab operator","updatedAt":"2026-11-20T00:00:00Z"}
]}`)
	directory := t.TempDir()
	if err = Install(directory, key, raw, ed25519.Sign(private, raw), time.Date(2026, 11, 20, 1, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	catalog, err := Open(directory, key)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	catalog.Register(mux)
	request := func(query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/places?"+query, nil))
		return rec
	}
	list, pins := request("region=jongno&view=list"), request("region=jongno&view=map")
	if list.Code != 200 || !bytes.Equal(list.Body.Bytes(), pins.Body.Bytes()) || !bytes.Contains(list.Body.Bytes(), []byte("landmark")) ||
		!bytes.Contains(list.Body.Bytes(), []byte("branchRef")) || !bytes.Contains(list.Body.Bytes(), []byte(`"opens":"09:00"`)) {
		t.Fatalf("regional projection mismatch: %d %s", list.Code, list.Body)
	}
	if result := request("region=jongno&userLatitude=37"); result.Code != http.StatusBadRequest {
		t.Fatal("position input accepted")
	}
	if err = Install(directory, key, raw, ed25519.Sign(private, raw), time.Now()); err == nil {
		t.Fatal("older or equal version overwrote active catalog")
	}
	if err = os.WriteFile(filepath.Join(directory, "catalog.json"), []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = Open(directory, key); err == nil {
		t.Fatal("untrusted store opened")
	}
}

func TestSignedCatalogRejectsVersionAboveWirePrecision(t *testing.T) {
	key, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"version":9007199254740992,"provider":"local_fixture","environment":"synthetic","updatedAt":"2026-11-20T00:00:00Z","places":[]}`)
	if err := Install(t.TempDir(), key, raw, ed25519.Sign(private, raw), time.Date(2026, 11, 20, 1, 0, 0, 0, time.UTC)); err == nil {
		t.Fatal("catalog accepted a version above the wire's exact integer range")
	}
}

func TestCatalogTaxFreeCapabilitiesValidation(t *testing.T) {
	key, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 20, 1, 0, 0, 0, time.UTC)

	validRaw := []byte(`{"version":5,"provider":"local_fixture","environment":"public","updatedAt":"2026-11-20T00:00:00Z","places":[
{"id":"flagship","region":"jongno","name":"NU54 Flagship","address":"10 Sejong-daero","branchRef":"00000000-0000-4000-8000-000000000001","capabilities":["booking","pickup","tax_free","instant_tax_free"],"source":"operator","updatedAt":"2026-11-20T00:00:00Z"}
]}`)
	dir := t.TempDir()
	if err := Install(dir, key, validRaw, ed25519.Sign(private, validRaw), now); err != nil {
		t.Fatalf("expected tax_free & instant_tax_free capabilities accepted, got: %v", err)
	}
	cat, err := Open(dir, key)
	if err != nil || len(cat.Places) != 1 || !slices.Contains(cat.Places[0].Capabilities, "tax_free") || !slices.Contains(cat.Places[0].Capabilities, "instant_tax_free") {
		t.Fatalf("opened catalog missing tax_free capabilities: %+v err=%v", cat, err)
	}

	// Unknown capability like "delivery" must still be rejected.
	invalidRaw := []byte(`{"version":6,"provider":"local_fixture","environment":"public","updatedAt":"2026-11-20T00:00:00Z","places":[
{"id":"badcap","region":"jongno","name":"Bad Cap","address":"10 Sejong-daero","branchRef":"00000000-0000-4000-8000-000000000001","capabilities":["delivery"],"source":"operator","updatedAt":"2026-11-20T00:00:00Z"}
]}`)
	if err := Install(t.TempDir(), key, invalidRaw, ed25519.Sign(private, invalidRaw), now); err == nil {
		t.Fatal("catalog accepted unknown capability 'delivery'")
	}

	// Duplicate tax_free capability must be rejected.
	dupRaw := []byte(`{"version":7,"provider":"local_fixture","environment":"public","updatedAt":"2026-11-20T00:00:00Z","places":[
{"id":"dupcap","region":"jongno","name":"Dup Cap","address":"10 Sejong-daero","branchRef":"00000000-0000-4000-8000-000000000001","capabilities":["tax_free","tax_free"],"source":"operator","updatedAt":"2026-11-20T00:00:00Z"}
]}`)
	if err := Install(t.TempDir(), key, dupRaw, ed25519.Sign(private, dupRaw), now); err == nil {
		t.Fatal("catalog accepted duplicate tax_free capability")
	}
}

func TestRegionMatchesAndSeedDevCatalogEndpoints(t *testing.T) {
	for _, district := range []string{"seoul", "jongno", "junggu", "yongsan", "mapo", "seongdong"} {
		if !RegionMatches("seoul", district) {
			t.Errorf("RegionMatches(seoul, %q) = false, want true", district)
		}
	}
	for _, nonSeoul := range []string{"busan", "jeju", "gyeongju"} {
		if RegionMatches("seoul", nonSeoul) {
			t.Errorf("RegionMatches(seoul, %q) = true, want false", nonSeoul)
		}
		if !RegionMatches(nonSeoul, nonSeoul) {
			t.Errorf("RegionMatches(%q, %q) = false, want true", nonSeoul, nonSeoul)
		}
	}
	if RegionMatches("jongno", "junggu") {
		t.Error("RegionMatches(jongno, junggu) = true, want false")
	}

	now := time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC)
	cat := SeedDevCatalog(now)

	// Signed round-trip proves SeedDevCatalog satisfies every strict production catalog invariant!
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rawDoc, err := json.Marshal(cat)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parse(pub, sealed{Document: rawDoc, Signature: ed25519.Sign(priv, rawDoc)}); err != nil {
		t.Fatalf("SeedDevCatalog failed strict signed catalog validation: %v", err)
	}

	mux := http.NewServeMux()
	cat.Register(mux)

	// /v1/regions must include seoul, busan, jeju, gyeongju.
	regRec := httptest.NewRecorder()
	mux.ServeHTTP(regRec, httptest.NewRequest(http.MethodGet, "/v1/regions", nil))
	if regRec.Code != http.StatusOK {
		t.Fatalf("GET /v1/regions status = %d", regRec.Code)
	}
	var regions []string
	if err := json.Unmarshal(regRec.Body.Bytes(), &regions); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"seoul", "busan", "jeju", "gyeongju"} {
		if !slices.Contains(regions, want) {
			t.Errorf("/v1/regions missing %q: %v", want, regions)
		}
	}

	// /v1/region-options must include seoul, busan, jeju, gyeongju with non-empty names.
	optRec := httptest.NewRecorder()
	mux.ServeHTTP(optRec, httptest.NewRequest(http.MethodGet, "/v1/region-options", nil))
	if optRec.Code != http.StatusOK {
		t.Fatalf("GET /v1/region-options status = %d", optRec.Code)
	}
	var options []struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(optRec.Body.Bytes(), &options); err != nil {
		t.Fatal(err)
	}
	optMap := make(map[string]string, len(options))
	for _, o := range options {
		optMap[o.Code] = o.Name
	}
	for _, want := range []string{"seoul", "busan", "jeju", "gyeongju"} {
		if optMap[want] == "" {
			t.Errorf("/v1/region-options missing %q: %+v", want, options)
		}
	}

	// GET /v1/places?region=... returns non-empty places for seoul, busan, jeju, gyeongju,
	// and seoul includes nu54-flagship-cafe linked to DevOpsBranchID with tax_free capability.
	for _, region := range []string{"seoul", "busan", "jeju", "gyeongju"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/places?region="+region, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/places?region=%s status = %d", region, rec.Code)
		}
		var out Catalog
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if len(out.Places) == 0 {
			t.Fatalf("GET /v1/places?region=%s returned 0 places", region)
		}
		if region == "seoul" {
			foundFlagship := false
			for _, p := range out.Places {
				if p.ID == "nu54-flagship-cafe" {
					foundFlagship = true
					if p.BranchRef != DevOpsBranchID {
						t.Errorf("nu54-flagship-cafe BranchRef = %q, want %q", p.BranchRef, DevOpsBranchID)
					}
					if !slices.Contains(p.Capabilities, "tax_free") || !slices.Contains(p.Capabilities, "instant_tax_free") {
						t.Errorf("nu54-flagship-cafe missing tax_free capabilities: %v", p.Capabilities)
					}
				}
			}
			if !foundFlagship {
				t.Fatalf("GET /v1/places?region=seoul missing nu54-flagship-cafe")
			}
			if len(out.Places) < 8 {
				t.Errorf("GET /v1/places?region=seoul returned %d places, expected >= 8 across Seoul districts", len(out.Places))
			}
		}
	}
}
