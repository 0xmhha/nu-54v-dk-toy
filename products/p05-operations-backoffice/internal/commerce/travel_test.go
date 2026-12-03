package commerce

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
)

func TestTravelRejectsWrongModeAndMixedCommerceEnvelope(t *testing.T) {
	leaf := &x509.Certificate{Raw: []byte("scope-test"), NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Minute)}
	digest := sha256.Sum256(leaf.Raw)
	mux := http.NewServeMux()
	HTTP{Credentials: map[string]service.Principal{
		hex.EncodeToString(digest[:]): {Tenant: "11111111-1111-4111-8111-111111111111",
			Subject: "22222222-2222-4222-8222-222222222222", Role: "terminal", ExpiresAt: time.Now().Unix() + 60},
	}}.Register(mux)
	for _, body := range []string{
		`{"travel":{"operation":"options","branch":"11111111-1111-4111-8111-111111111111"}}`,
		`{"travel":{"operation":"options","branch":"11111111-1111-4111-8111-111111111111"},"command":null}`,
	} {
		request := httptest.NewRequest("POST", "/v2/commerce", bytes.NewBufferString(body))
		request.TLS = &tls.ConnectionState{Version: tls.VersionTLS13, PeerCertificates: []*x509.Certificate{leaf}, VerifiedChains: [][]*x509.Certificate{{leaf}}}
		reply := httptest.NewRecorder()
		mux.ServeHTTP(reply, request)
		if reply.Code != http.StatusNotFound && reply.Code != http.StatusForbidden {
			t.Fatalf("untrusted travel scope: %d", reply.Code)
		}
	}
}

func TestTravelLegRequestsBindExistingBookingOnly(t *testing.T) {
	req := TravelRequest{Operation: "start-deposit", Branch: "d6d10219-1c27-492c-9bdf-ec14d7d092bd", Booking: "5eb86d05-907a-4602-ab91-f85dd71d845c"}
	if !req.valid() {
		t.Fatal("existing booking cannot open its deposit checkout")
	}
	req.Operation = "start-balance"
	if !req.valid() {
		t.Fatal("existing booking cannot open its balance checkout")
	}
	req.Operation = "cancel-preview"
	if !req.valid() {
		t.Fatal("the preview must accept an existing booking scope")
	}
	withKey := req
	withKey.Key = req.Booking
	if withKey.valid() {
		t.Fatal("read-only preview must not accept a write request key")
	}
	req.Deposit = "10"
	if req.valid() {
		t.Fatal("caller supplied an amount for an already accepted booking")
	}
}

func TestPublicTravelOptionsRouteValidationAndRateLimit(t *testing.T) {
	mux := http.NewServeMux()
	now := time.Date(2026, 12, 3, 5, 0, 0, 0, time.UTC)
	h := HTTP{
		Customer: &CustomerEntrance{
			ReadLimiter: NewRateLimiter(2, 2, func() time.Time { return now }),
		},
	}
	h.RegisterCustomer(mux)

	validBranch := "d6d10219-1c27-492c-9bdf-ec14d7d092bd"

	// 1. Invalid branch UUID returns 404.
	reqBadUUID := httptest.NewRequest(http.MethodGet, "/v2/customer/travel/not-a-uuid/options", nil)
	reqBadUUID.RemoteAddr = "198.51.100.10:1234"
	recBadUUID := httptest.NewRecorder()
	mux.ServeHTTP(recBadUUID, reqBadUUID)
	if recBadUUID.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on invalid branch UUID, got %d", recBadUUID.Code)
	}

	// 2. Query parameters are strictly rejected (404).
	reqQuery := httptest.NewRequest(http.MethodGet, "/v2/customer/travel/"+validBranch+"/options?foo=bar", nil)
	reqQuery.RemoteAddr = "198.51.100.11:1234"
	recQuery := httptest.NewRecorder()
	mux.ServeHTTP(recQuery, reqQuery)
	if recQuery.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on non-empty query string, got %d", recQuery.Code)
	}

	// 3. Valid UUID without store returns 503 and consumes ReadLimiter tokens until 429.
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/v2/customer/travel/"+validBranch+"/options", nil)
		req.RemoteAddr = "198.51.100.12:1234"
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("attempt %d: expected 503 with nil store, got %d", i+1, rec.Code)
		}
	}
	reqLimited := httptest.NewRequest(http.MethodGet, "/v2/customer/travel/"+validBranch+"/options", nil)
	reqLimited.RemoteAddr = "198.51.100.12:1234"
	recLimited := httptest.NewRecorder()
	mux.ServeHTTP(recLimited, reqLimited)
	if recLimited.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 once ReadLimiter exhausted, got %d", recLimited.Code)
	}

	// 4. BookingWindow helper computes earliest/latest UTC bounds cleanly.
	t1 := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)
	win := BuildPublicTravelBookingWindow([]TravelSlot{
		{ID: "slot-2", Starts: t2},
		{ID: "slot-1", Starts: t1},
	})
	if win.SlotCount != 2 || win.EarliestStartsAt == nil || !win.EarliestStartsAt.Equal(t1) || win.LatestStartsAt == nil || !win.LatestStartsAt.Equal(t2) {
		t.Fatalf("unexpected booking window summary: %+v", win)
	}
}
