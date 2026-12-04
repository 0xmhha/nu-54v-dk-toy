package settlement

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
)

func TestFinanceCredentialExpiresDuringBody(t *testing.T) {
	credential := &x509.Certificate{Raw: []byte("finance fixture"), NotAfter: time.Now().Add(time.Hour)}
	fingerprint := sha256.Sum256(credential.Raw)
	expiry := time.Now().Unix() + 1
	h := FinanceHTTP{Credentials: map[string]service.Principal{
		hex.EncodeToString(fingerprint[:]): {Role: "finance", ExpiresAt: expiry},
	}}
	reader, writer := io.Pipe()
	defer reader.Close()
	req := httptest.NewRequest("POST", "/v2/finance/day-close", reader)
	req.TLS = &tls.ConnectionState{Version: tls.VersionTLS13, PeerCertificates: []*x509.Certificate{credential}, VerifiedChains: [][]*x509.Certificate{{credential}}}
	req.SetPathValue("operation", "day-close")
	go func() {
		defer writer.Close()
		time.Sleep(time.Until(time.Unix(expiry, 0)) + time.Millisecond)
		_, _ = io.Copy(writer, strings.NewReader(`{"branchId":"838403f1-2888-41f2-b7bb-766a14110001","businessDay":"2026-11-20","asset":"0x1111111111111111111111111111111111111111","gross":"0","refunds":"0","evidenceRef":"838403f1-2888-41f2-b7bb-766a14110002"}`))
	}()
	recorder := httptest.NewRecorder()
	h.serve(recorder, req)
	if recorder.Code != 404 {
		t.Fatalf("expired finance credential returned status %d", recorder.Code)
	}
}

// A travel store cancel is an escrow finance operation: it needs the escrow capability, an escrow branch, the operator
// origin and a booking and key that are references.
func TestTravelStoreCancelRoute(t *testing.T) {
	const branch = "838403f1-2888-41f2-b7bb-766a14110001"
	const booking = "838403f1-2888-41f2-b7bb-766a14110002"
	const key = "838403f1-2888-41f2-b7bb-766a14110003"
	const origin = "https://operator.example"
	if got := financeCapabilities[operationTravelStoreCancel]; len(got) != 1 || got[0] != "escrow_claim" {
		t.Fatalf("capabilities %v", got)
	}
	credential := &x509.Certificate{Raw: []byte("finance fixture"), NotAfter: time.Now().Add(time.Hour)}
	fingerprint := sha256.Sum256(credential.Raw)
	h := FinanceHTTP{
		Credentials:    map[string]service.Principal{hex.EncodeToString(fingerprint[:]): {Role: "finance", ExpiresAt: time.Now().Add(time.Hour).Unix()}},
		OperatorOrigin: origin,
		Targets:        map[string]Target{branch: {ABI: EscrowABIHash}, key: {}},
	}
	for name, test := range map[string]struct {
		body, origin string
		want         int
	}{
		"no booking":           {`{"branchId":"` + branch + `","idempotencyKey":"` + key + `"}`, origin, 400},
		"booking not a ref":    {`{"branchId":"` + branch + `","bookingId":"x","idempotencyKey":"` + key + `"}`, origin, 400},
		"no key":               {`{"branchId":"` + branch + `","bookingId":"` + booking + `"}`, origin, 400},
		"wrong origin":         {`{"branchId":"` + branch + `","bookingId":"` + booking + `","idempotencyKey":"` + key + `"}`, "https://other.example", 404},
		"not an escrow branch": {`{"branchId":"` + key + `","bookingId":"` + booking + `","idempotencyKey":"` + key + `"}`, origin, 404},
	} {
		req := httptest.NewRequest("POST", "/v2/finance/"+operationTravelStoreCancel, strings.NewReader(test.body))
		req.Header.Set("Origin", test.origin)
		req.Header.Set("Content-Type", "application/json")
		req.TLS = &tls.ConnectionState{Version: tls.VersionTLS13, PeerCertificates: []*x509.Certificate{credential}, VerifiedChains: [][]*x509.Certificate{{credential}}}
		req.SetPathValue("operation", operationTravelStoreCancel)
		recorder := httptest.NewRecorder()
		h.serve(recorder, req)
		if recorder.Code != test.want {
			t.Errorf("%s: status %d, want %d", name, recorder.Code, test.want)
		}
	}
}

// The finance route answers a conflict for the store cancel's refusals and for a booking already over, and not found
// for a scope that is not the caller's.
func TestTravelStoreCancelErrorMapping(t *testing.T) {
	for code, want := range map[string]service.Code{"P1070": service.Conflict, "P1001": service.Conflict, "42501": service.Forbidden} {
		if got := service.CodeOf(sqlError(&pgconn.PgError{Code: code})); got != want {
			t.Errorf("%s maps to %s, want %s", code, got, want)
		}
	}
}
