package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/ethereum/go-ethereum/crypto"
)

func writeTempECDSAKeyFile(t *testing.T, dir, name string) string {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(hex.EncodeToString(crypto.FromECDSA(key))), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadExchangeEngineRejectsPlaceholderAndMalformedEnvAddresses(t *testing.T) {
	dir := t.TempDir()
	qPath := writeTempECDSAKeyFile(t, dir, "quoter.key")
	wPath := writeTempECDSAKeyFile(t, dir, "witness.key")
	rPath := writeTempECDSAKeyFile(t, dir, "relayer.key")

	setBaseEnv := func(t *testing.T) {
		t.Helper()
		t.Setenv("P05_EXCHANGE_ENABLED", "1")
		t.Setenv("P05_EXCHANGE_QUOTER_KEY_FILE", qPath)
		t.Setenv("P05_EXCHANGE_WITNESS_KEY_FILE", wPath)
		t.Setenv("P05_EXCHANGE_RELAYER_KEY_FILE", rPath)
		t.Setenv("P05_EXCHANGE_DATABASE_URL", "")
		t.Setenv("P05_SEPOLIA_RPC_URL", "http://127.0.0.1:1")
		t.Setenv("P05_STABLENET_RPC_URL", "http://127.0.0.1:2")
		t.Setenv("P05_EXCHANGE_RETURN_VAULT", "")
		t.Setenv("P05_EXCHANGE_WON_REDEEM", "")
		t.Setenv("P05_EXCHANGE_CHARGE_DEPOSIT", "")
		t.Setenv("P05_EXCHANGE_WON_POOL", "")
		t.Setenv("P05_EXCHANGE_RATE_PROVIDER", "")
	}

	cases := []struct {
		name   string
		envKey string
		envVal string
	}{
		{
			name:   "placeholder_return_vault",
			envKey: "P05_EXCHANGE_RETURN_VAULT",
			envVal: "0x0000000000000000000000000000000000008283",
		},
		{
			name:   "placeholder_won_redeem",
			envKey: "P05_EXCHANGE_WON_REDEEM",
			envVal: "0x0000000000000000000000000000000000011155",
		},
		{
			name:   "zero_return_vault",
			envKey: "P05_EXCHANGE_RETURN_VAULT",
			envVal: "0x0000000000000000000000000000000000000000",
		},
		{
			name:   "malformed_return_vault",
			envKey: "P05_EXCHANGE_RETURN_VAULT",
			envVal: "not-an-address",
		},
		{
			name:   "malformed_charge_deposit",
			envKey: "P05_EXCHANGE_CHARGE_DEPOSIT",
			envVal: "0x1234",
		},
		{
			name:   "malformed_won_pool",
			envKey: "P05_EXCHANGE_WON_POOL",
			envVal: "0xzzzz",
		},
		{
			name:   "malformed_rate_provider",
			envKey: "P05_EXCHANGE_RATE_PROVIDER",
			envVal: "bad-rate-addr",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setBaseEnv(t)
			t.Setenv(tc.envKey, tc.envVal)
			eng, _, cleanup, err := loadExchangeEngine(context.Background(), context.Background(), "")
			if cleanup != nil {
				cleanup()
			}
			if err == nil || eng != nil {
				t.Fatalf("expected fail-closed error for %s=%q, got eng=%v err=%v", tc.envKey, tc.envVal, eng, err)
			}
			if strings.Contains(err.Error(), "rpc dial failed") {
				t.Fatalf("expected config validation error before RPC dial, got: %v", err)
			}
		})
	}
}

func TestLoadExchangeEngineRejectsSharedRoleKeys(t *testing.T) {
	dir := t.TempDir()
	qPath := writeTempECDSAKeyFile(t, dir, "quoter.key")
	rPath := writeTempECDSAKeyFile(t, dir, "relayer.key")

	t.Setenv("P05_EXCHANGE_ENABLED", "1")
	t.Setenv("P05_EXCHANGE_QUOTER_KEY_FILE", qPath)
	t.Setenv("P05_EXCHANGE_WITNESS_KEY_FILE", qPath) // shared with quoter!
	t.Setenv("P05_EXCHANGE_RELAYER_KEY_FILE", rPath)
	t.Setenv("P05_EXCHANGE_DATABASE_URL", "postgres://ops:ops@127.0.0.1:1/nu54?sslmode=disable")
	t.Setenv("P05_SEPOLIA_RPC_URL", "http://127.0.0.1:1")
	t.Setenv("P05_STABLENET_RPC_URL", "http://127.0.0.1:2")

	eng, _, cleanup, err := loadExchangeEngine(context.Background(), context.Background(), "")
	if cleanup != nil {
		cleanup()
	}
	if err == nil || eng != nil || !strings.Contains(err.Error(), "distinct") {
		t.Fatalf("expected distinct role signer error, got eng=%v err=%v", eng, err)
	}
}

func makeTestClientCert(t *testing.T, cn string) (*x509.Certificate, string) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	fp := sha256.Sum256(cert.Raw)
	return cert, hex.EncodeToString(fp[:])
}

func TestExchangeAdminAuthFuncSeparation(t *testing.T) {
	opCert, opFP := makeTestClientCert(t, "branch-operator")
	adminCert, adminFP := makeTestClientCert(t, "exchange-admin-1")
	grantCert, grantFP := makeTestClientCert(t, "grant-operator")

	exp := time.Now().Add(time.Hour).Unix()
	creds := map[string]service.Principal{
		opFP: {
			Subject:   "op-user-1",
			Role:      "operator",
			ExpiresAt: exp,
			Grants:    []service.Grant{{Domain: "00000000-0000-4000-8000-000000000001"}},
		},
		adminFP: {
			Subject:   "ex-admin-1",
			Role:      "exchange-admin",
			ExpiresAt: exp,
		},
		grantFP: {
			Subject:   "op-cb-grant",
			Role:      "operator",
			ExpiresAt: exp,
			Grants:    []service.Grant{{Domain: "exchange", Operations: []string{"exchange:circuit-breaker"}}},
		},
	}

	reqWithCert := func(cert *x509.Certificate) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/v2/operations/exchange/circuit-breaker", nil)
		r.TLS = &tls.ConnectionState{
			Version:          tls.VersionTLS13,
			PeerCertificates: []*x509.Certificate{cert},
			VerifiedChains:   [][]*x509.Certificate{{cert}},
		}
		return r
	}

	opAuth := operatorAuthFunc(creds)
	ovAuth := exchangeOverviewAuthFunc(creds)
	adminAuth := exchangeAdminAuthFunc(creds)

	// Regular branch operator: allowed on overview, DENIED on circuit-breaker admin auth.
	if _, ok := opAuth(reqWithCert(opCert)); !ok {
		t.Fatal("expected operatorAuthFunc to accept operator cert")
	}
	if _, ok := ovAuth(reqWithCert(opCert)); !ok {
		t.Fatal("expected exchangeOverviewAuthFunc to accept operator cert")
	}
	if _, ok := adminAuth(reqWithCert(opCert)); ok {
		t.Fatal("regular operator MUST NOT satisfy exchangeAdminAuthFunc")
	}

	// Dedicated exchange-admin role: allowed on overview and circuit-breaker, denied on branch operatorAuthFunc.
	if _, ok := opAuth(reqWithCert(adminCert)); ok {
		t.Fatal("exchange-admin role should not pass branch operatorAuthFunc")
	}
	if _, ok := ovAuth(reqWithCert(adminCert)); !ok {
		t.Fatal("expected exchangeOverviewAuthFunc to accept exchange-admin cert")
	}
	if _, ok := adminAuth(reqWithCert(adminCert)); !ok {
		t.Fatal("expected exchangeAdminAuthFunc to accept exchange-admin cert")
	}

	// Operator with explicit exchange:circuit-breaker grant passes adminAuth.
	if _, ok := adminAuth(reqWithCert(grantCert)); !ok {
		t.Fatal("expected operator with exchange:circuit-breaker grant to pass exchangeAdminAuthFunc")
	}

	// P05_EXCHANGE_ADMIN_SUBJECTS allowlist grants circuit-breaker control to listed subject.
	t.Setenv("P05_EXCHANGE_ADMIN_SUBJECTS", "op-user-1")
	if _, ok := adminAuth(reqWithCert(opCert)); !ok {
		t.Fatal("expected P05_EXCHANGE_ADMIN_SUBJECTS allowlisted operator to pass exchangeAdminAuthFunc")
	}
}

func TestOpsConsoleSecurityHeaders(t *testing.T) {
	wrapped := opsConsoleSecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// 1. Plain HTTP emits strict CSP, X-Frame-Options, nosniff, Referrer-Policy (and no HSTS).
	httpReq := httptest.NewRequest(http.MethodGet, "/ops/", nil)
	httpRec := httptest.NewRecorder()
	wrapped.ServeHTTP(httpRec, httpReq)
	csp := httpRec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") ||
		!strings.Contains(csp, "script-src 'self'") ||
		!strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("unexpected CSP header: %q", csp)
	}
	if got := httpRec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("expected X-Frame-Options=DENY, got %q", got)
	}
	if got := httpRec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options=nosniff, got %q", got)
	}
	if got := httpRec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("expected Referrer-Policy=no-referrer, got %q", got)
	}
	if got := httpRec.Header().Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("plain HTTP should not emit HSTS, got %q", got)
	}

	// 2. HTTPS request (TLS or X-Forwarded-Proto: https) also emits Strict-Transport-Security.
	httpsReq := httptest.NewRequest(http.MethodGet, "/ops/", nil)
	httpsReq.TLS = &tls.ConnectionState{Version: tls.VersionTLS13}
	httpsRec := httptest.NewRecorder()
	wrapped.ServeHTTP(httpsRec, httpsReq)
	if got := httpsRec.Header().Get("Strict-Transport-Security"); got != "max-age=31536000; includeSubDomains" {
		t.Fatalf("expected HSTS on TLS request, got %q", got)
	}

	fwdReq := httptest.NewRequest(http.MethodGet, "/ops/", nil)
	fwdReq.Header.Set("X-Forwarded-Proto", "https")
	fwdRec := httptest.NewRecorder()
	wrapped.ServeHTTP(fwdRec, fwdReq)
	if got := fwdRec.Header().Get("Strict-Transport-Security"); got != "max-age=31536000; includeSubDomains" {
		t.Fatalf("expected HSTS on X-Forwarded-Proto=https, got %q", got)
	}
}
