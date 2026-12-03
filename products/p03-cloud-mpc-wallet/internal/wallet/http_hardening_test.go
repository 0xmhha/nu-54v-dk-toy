package wallet

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"crypto/ed25519"
	"github.com/0xmhha/nu-54v-dk-toy/products/p03-cloud-mpc-wallet/internal/ceremony"
)

func TestAPIRateLimitingPerIPAndRecovery(t *testing.T) {
	api := API{
		Identity:       IdentityVerifier{Issuer: "https://id.example.com"},
		RateLimitRPS:   1,
		RateLimitBurst: 3,
	}
	h := api.Handler()

	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/onboarding", nil)
		req.RemoteAddr = "203.0.113.50:1111"
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("burst request %d want 200, got %d", i+1, rec.Code)
		}
	}

	rec429 := httptest.NewRecorder()
	req429 := httptest.NewRequest(http.MethodGet, "/v1/onboarding", nil)
	req429.RemoteAddr = "203.0.113.50:2222"
	h.ServeHTTP(rec429, req429)
	if rec429.Code != http.StatusTooManyRequests || rec429.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got %d headers=%+v", rec429.Code, rec429.Header())
	}

	// Independent IP is unaffected.
	recOther := httptest.NewRecorder()
	reqOther := httptest.NewRequest(http.MethodGet, "/v1/onboarding", nil)
	reqOther.RemoteAddr = "203.0.113.51:3333"
	h.ServeHTTP(recOther, reqOther)
	if recOther.Code != http.StatusOK {
		t.Fatalf("other IP should not be rate limited, got %d", recOther.Code)
	}

	// Bounded memory under flood.
	limiter := newWalletIPRateLimiter(2, 2, 10)
	t0 := time.Unix(1700000000, 0)
	if !limiter.allow("198.51.100.1", t0) || !limiter.allow("198.51.100.1", t0) {
		t.Fatal("expected initial burst 2 to succeed")
	}
	if limiter.allow("198.51.100.1", t0) {
		t.Fatal("expected 3rd request at t0 to be rejected")
	}
	if !limiter.allow("198.51.100.1", t0.Add(time.Second)) {
		t.Fatal("expected refill after 1s")
	}
	for i := 0; i < 40; i++ {
		limiter.allow(fmt.Sprintf("198.51.100.%d", i+10), t0.Add(time.Duration(i)*time.Millisecond))
	}
	if len(limiter.buckets) > 10 {
		t.Fatalf("expected bounded bucket map <= 10, got %d", len(limiter.buckets))
	}
}

func makeTestCertPair(t *testing.T, cn string, isCA bool, parent *x509.Certificate, parentKey any) (*x509.Certificate, *ecdsa.PrivateKey, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(now.UnixNano()),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  isCA,
	}
	signerCert := tmpl
	signerKey := any(key)
	if parent != nil {
		signerCert = parent
		signerKey = parentKey
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, signerCert, &key.PublicKey, signerKey)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	pin := base64.StdEncoding.EncodeToString(sum[:])
	return cert, key, pin
}

func TestRefusalSPKIAllowlistEnforcement(t *testing.T) {
	caCert, caKey, caPin := makeTestCertPair(t, "test-ca", true, nil, nil)
	leafCert, _, leafPin := makeTestCertPair(t, "refusal-gw", false, caCert, caKey)
	_, _, wrongPin := makeTestCertPair(t, "wrong-gw", false, caCert, caKey)

	connState := &tls.ConnectionState{
		Version:          tls.VersionTLS13,
		PeerCertificates: []*x509.Certificate{leafCert},
		VerifiedChains:   [][]*x509.Certificate{{leafCert, caCert}},
	}

	// 1. ParseSPKIPins validates Base64 SHA-256 pins and rejects malformed input.
	pins, err := ParseSPKIPins([]string{leafPin})
	if err != nil || len(pins) != 1 {
		t.Fatalf("ParseSPKIPins valid failed: pins=%v err=%v", pins, err)
	}
	if _, err := ParseSPKIPins([]string{"not-valid-base64!!!"}); err == nil {
		t.Fatal("expected ParseSPKIPins to reject invalid base64")
	}
	if _, err := ParseSPKIPins([]string{base64.StdEncoding.EncodeToString([]byte("short"))}); err == nil {
		t.Fatal("expected ParseSPKIPins to reject non-32-byte digest")
	}

	// 2. VerifyConnection accepts matching leaf or CA pin, and rejects mismatch fail-closed.
	if err := RefusalVerifyConnection(pins)(*connState); err != nil {
		t.Fatalf("expected matching leaf SPKI to succeed, got %v", err)
	}
	caPins, err := ParseSPKIPins([]string{caPin})
	if err != nil {
		t.Fatal(err)
	}
	if err := RefusalVerifyConnection(caPins)(*connState); err != nil {
		t.Fatalf("expected matching CA SPKI in VerifiedChains to succeed, got %v", err)
	}
	wrongPins, err := ParseSPKIPins([]string{wrongPin})
	if err != nil {
		t.Fatal(err)
	}
	if err := RefusalVerifyConnection(wrongPins)(*connState); err == nil {
		t.Fatal("expected RefusalVerifyConnection to reject mismatched SPKI pin")
	}
	// Mobile JWT connection without client cert is unaffected by refusal SPKI check.
	if err := RefusalVerifyConnection(wrongPins)(tls.ConnectionState{Version: tls.VersionTLS13}); err != nil {
		t.Fatalf("expected connection without peer cert to pass TLS VerifyConnection, got %v", err)
	}

	// 3. HTTP handler enforces RefusalAllowedSPKIs on /v1/sign/refusals and /v1/recovery/refusals.
	for _, path := range []string{"/v1/sign/refusals", "/v1/recovery/refusals"} {
		// Mismatched SPKI fails closed with 404 before body parsing.
		apiMismatch := API{RefusalAllowedSPKIs: []string{wrongPin}}
		recMismatch := httptest.NewRecorder()
		reqMismatch := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString("{bad json"))
		reqMismatch.TLS = connState
		apiMismatch.Handler().ServeHTTP(recMismatch, reqMismatch)
		if recMismatch.Code != http.StatusNotFound {
			t.Fatalf("%s mismatch expected 404, got %d", path, recMismatch.Code)
		}

		// Malformed SPKI pin fails closed with 404.
		apiBadCfg := API{RefusalAllowedSPKIs: []string{"invalid-pin"}}
		recBadCfg := httptest.NewRecorder()
		reqBadCfg := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString("{bad json"))
		reqBadCfg.TLS = connState
		apiBadCfg.Handler().ServeHTTP(recBadCfg, reqBadCfg)
		if recBadCfg.Code != http.StatusNotFound {
			t.Fatalf("%s invalid pin config expected 404, got %d", path, recBadCfg.Code)
		}

		// Matching SPKI passes the TLS/SPKI gate and proceeds to JSON decoding (400 on invalid JSON).
		apiOK := API{RefusalAllowedSPKIs: []string{leafPin}}
		recOK := httptest.NewRecorder()
		reqOK := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString("{bad json"))
		reqOK.TLS = connState
		apiOK.Handler().ServeHTTP(recOK, reqOK)
		if recOK.Code != http.StatusBadRequest {
			t.Fatalf("%s matching pin expected to pass TLS gate and reach JSON decoder (400), got %d", path, recOK.Code)
		}

		// Empty RefusalAllowedSPKIs preserves lab compatibility (reaches 400).
		apiEmpty := API{}
		recEmpty := httptest.NewRecorder()
		reqEmpty := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString("{bad json"))
		reqEmpty.TLS = connState
		apiEmpty.Handler().ServeHTTP(recEmpty, reqEmpty)
		if recEmpty.Code != http.StatusBadRequest {
			t.Fatalf("%s empty SPKI list expected 400, got %d", path, recEmpty.Code)
		}
	}
}

func TestBindingsValidatesProductionAndLabRecoveryDelay(t *testing.T) {
	appPub, _, _ := ed25519.GenerateKey(rand.Reader)
	recPub, _, _ := ed25519.GenerateKey(rand.Reader)
	authPub, _, _ := ed25519.GenerateKey(rand.Reader)
	idPub, _, _ := ed25519.GenerateKey(rand.Reader)
	coordPub, _, _ := ed25519.GenerateKey(rand.Reader)
	opPub, _, _ := ed25519.GenerateKey(rand.Reader)

	peers := []ceremony.Peer{
		{ID: "p1", Role: ceremony.A, Epoch: 1},
		{ID: "p2", Role: ceremony.B, Epoch: 1},
		{ID: "p3", Role: ceremony.C, Epoch: 1},
	}
	endpoints := map[string]ceremony.Endpoint{
		"p1": {URL: "https://p1.example.com", CertificateSHA256: strings.Repeat("11", 32), SPKISHA256: strings.Repeat("a1", 32)},
		"p2": {URL: "https://p2.example.com", CertificateSHA256: strings.Repeat("22", 32), SPKISHA256: strings.Repeat("b2", 32)},
		"p3": {URL: "https://p3.example.com", CertificateSHA256: strings.Repeat("33", 32), SPKISHA256: strings.Repeat("c3", 32)},
	}
	profile := AccountProfile{
		Subject:     "6e8a535f-ac65-482e-bfe1-0a7fe2469eff",
		Issuer:      "https://id.example.com",
		ApprovalKey: appPub,
		RecoveryKey: recPub,
		Committees:  [][]ceremony.Peer{peers},
		Endpoints:   endpoints,
	}

	prodBindings := &Bindings{Authority: authPub, IdentityKey: idPub, CoordinatorKey: coordPub, OperatorKey: opPub}
	profile.DelaySeconds = 60
	if prodBindings.valid(profile) {
		t.Fatal("non-lab Bindings unexpectedly accepted DelaySeconds=60")
	}
	profile.DelaySeconds = 3600
	if !prodBindings.valid(profile) {
		t.Fatal("non-lab Bindings rejected valid DelaySeconds=3600")
	}

	labBindings := &Bindings{Authority: authPub, IdentityKey: idPub, CoordinatorKey: coordPub, OperatorKey: opPub, AllowLabRecoveryDelay: true}
	profile.DelaySeconds = 60
	if !labBindings.valid(profile) {
		t.Fatal("lab Bindings rejected valid DelaySeconds=60")
	}
	profile.DelaySeconds = 59
	if labBindings.valid(profile) {
		t.Fatal("lab Bindings accepted DelaySeconds=59")
	}
}
