package main

import (
	"crypto/ecdsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/deploymentconfig"
	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/commerce"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

func testDeploymentOperatorKey(t *testing.T, label string) (*ecdsa.PrivateKey, common.Address) {
	t.Helper()
	key, err := crypto.ToECDSA(crypto.Keccak256([]byte(label)))
	if err != nil {
		t.Fatal(err)
	}
	return key, crypto.PubkeyToAddress(key.PublicKey)
}

func writeSignedDeploymentConfig(t *testing.T, path string, key *ecdsa.PrivateKey, cfg deploymentconfig.Config) deploymentconfig.Envelope {
	t.Helper()
	env, err := deploymentconfig.Sign(cfg, key)
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}
	body, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
	return env
}

func assertUnsupportedCapability(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected HTTP 400, got %d (body: %s)", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", got)
	}
	var reply service.Reply
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("invalid error JSON %q: %v", rec.Body.String(), err)
	}
	if reply.Status != "error" || reply.Error != service.Capability {
		t.Fatalf("expected UNSUPPORTED_CAPABILITY error reply, got %+v", reply)
	}
}

func TestDeploymentConfigLoadSettings(t *testing.T) {
	_, operator := testDeploymentOperatorKey(t, "opsd load test operator")
	absPath := filepath.Join(t.TempDir(), "deployment-config.json")

	// Both unset -> nil source, nil error.
	t.Setenv("P05_DEPLOYMENT_CONFIG_FILE", "")
	t.Setenv("P05_DEPLOYMENT_CONFIG_OPERATOR", "")
	t.Setenv("P05_NETWORK_LIST_OPERATOR", "")
	if src, err := loadDeploymentConfig(); err != nil || src != nil {
		t.Fatalf("expected nil, nil when unset; got %+v, %v", src, err)
	}

	// Only P05_NETWORK_LIST_OPERATOR set -> still nil, nil because file is unset.
	t.Setenv("P05_NETWORK_LIST_OPERATOR", operator.Hex())
	if src, err := loadDeploymentConfig(); err != nil || src != nil {
		t.Fatalf("expected nil, nil when file unset; got %+v, %v", src, err)
	}

	// Relative path -> error.
	t.Setenv("P05_DEPLOYMENT_CONFIG_FILE", "relative/config.json")
	t.Setenv("P05_DEPLOYMENT_CONFIG_OPERATOR", operator.Hex())
	if _, err := loadDeploymentConfig(); err == nil {
		t.Fatal("expected error for relative path")
	}

	// Missing operator (both env vars unset) -> error.
	t.Setenv("P05_DEPLOYMENT_CONFIG_FILE", absPath)
	t.Setenv("P05_DEPLOYMENT_CONFIG_OPERATOR", "")
	t.Setenv("P05_NETWORK_LIST_OPERATOR", "")
	if _, err := loadDeploymentConfig(); err == nil {
		t.Fatal("expected error when operator is missing")
	}

	// Zero address operator -> error.
	t.Setenv("P05_DEPLOYMENT_CONFIG_OPERATOR", "0x0000000000000000000000000000000000000000")
	if _, err := loadDeploymentConfig(); err == nil {
		t.Fatal("expected error for zero operator address")
	}

	// Fallback to P05_NETWORK_LIST_OPERATOR when P05_DEPLOYMENT_CONFIG_OPERATOR is empty.
	t.Setenv("P05_DEPLOYMENT_CONFIG_OPERATOR", "")
	t.Setenv("P05_NETWORK_LIST_OPERATOR", operator.Hex())
	src, err := loadDeploymentConfig()
	if err != nil || src == nil || src.Path != absPath || src.Operator != operator {
		t.Fatalf("expected fallback source, got %+v, %v", src, err)
	}

	// Explicit P05_DEPLOYMENT_CONFIG_OPERATOR takes precedence.
	_, otherOperator := testDeploymentOperatorKey(t, "opsd explicit operator")
	t.Setenv("P05_DEPLOYMENT_CONFIG_OPERATOR", otherOperator.Hex())
	src, err = loadDeploymentConfig()
	if err != nil || src == nil || src.Operator != otherOperator {
		t.Fatalf("expected explicit operator source, got %+v, %v", src, err)
	}
}

func TestDeploymentConfigServesAndHotReloadsPerRequest(t *testing.T) {
	key, operator := testDeploymentOperatorKey(t, "opsd hot reload operator")
	path := filepath.Join(t.TempDir(), "deployment-config.json")
	now := time.Unix(1_800_000_000, 0)

	cfg1 := deploymentconfig.Config{
		Version:   1,
		IssuedAt:  1_799_999_000,
		ExpiresAt: 1_802_592_000,
		Sequence:  1,
		ChainID:   8283,
		Contract:  "0x19470d31730d4e37026b83a699b668abec435acc",
		Asset:     "0x31a89de62bcd75b32f8294c71afb657eb574c35d",
		RPC:       "https://api.test.stablenet.network/",
		ABISha256: deploymentconfig.OrderEscrowABIHash,
	}
	want1 := writeSignedDeploymentConfig(t, path, key, cfg1)

	src := &deploymentConfigSource{
		Path:     path,
		Operator: operator,
		Now:      func() time.Time { return now },
	}
	mux := http.NewServeMux()
	entrance := http.NewServeMux()
	registerDeploymentConfig(mux, entrance, nil, nil, src)

	for _, target := range []struct {
		handler http.Handler
		path    string
	}{
		{mux, "/v2/deployment-config"},
		{mux, "/v2/deployment.config"},
		{entrance, "/v2/customer/deployment-config"},
		{entrance, "/v2/deployment-config"},
		{entrance, "/v2/deployment.config"},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, target.path, nil)
		target.handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d (%s)", target.path, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: missing Cache-Control: no-store", target.path)
		}
		var reply deploymentConfigReply
		if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
			t.Fatalf("%s: invalid JSON: %v", target.path, err)
		}
		if reply.Status != "ok" || reply.DeploymentConfig != want1 {
			t.Fatalf("%s: unexpected reply %+v", target.path, reply)
		}
	}

	// Atomically replace with sequence 2 (tKRW token) and confirm immediate pickup without restart.
	dec2 := 2
	cfg2 := deploymentconfig.Config{
		Version:   1,
		IssuedAt:  1_799_999_500,
		ExpiresAt: 1_802_592_500,
		Sequence:  2,
		ChainID:   8283,
		Contract:  "0x7f331e90121513ec0246331509bdc58a15668997",
		Asset:     "0x6cc9a40694b62d37708c498f4f767f13807765ea",
		Token: &deploymentconfig.Token{
			Name:     "NU54 Test KRW",
			Symbol:   "tKRW",
			Label:    "tKRW",
			Decimals: &dec2,
		},
		RPC:       "https://api.test.stablenet.network/",
		ABISha256: deploymentconfig.OrderEscrowABIHash,
	}
	want2 := writeSignedDeploymentConfig(t, path, key, cfg2)

	rec := httptest.NewRecorder()
	entrance.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v2/customer/deployment-config", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("hot reload expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var reply2 deploymentConfigReply
	if err := json.Unmarshal(rec.Body.Bytes(), &reply2); err != nil {
		t.Fatal(err)
	}
	if reply2.DeploymentConfig != want2 {
		t.Fatalf("hot reload did not serve sequence 2: %+v", reply2)
	}

	// Removing the file causes the next request to fail closed with UNSUPPORTED_CAPABILITY.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	recRemoved := httptest.NewRecorder()
	entrance.ServeHTTP(recRemoved, httptest.NewRequest(http.MethodGet, "/v2/customer/deployment-config", nil))
	assertUnsupportedCapability(t, recRemoved)
}

func TestDeploymentConfigReturnsUnsupportedCapabilityWhenUnsetMissingOrInvalid(t *testing.T) {
	key, operator := testDeploymentOperatorKey(t, "opsd invalid cases operator")
	otherKey, _ := testDeploymentOperatorKey(t, "opsd wrong signer")
	now := time.Unix(1_800_000_000, 0)

	// 1. Nil source (unset env) -> UNSUPPORTED_CAPABILITY.
	recNil := httptest.NewRecorder()
	deploymentConfigHandler(nil).ServeHTTP(recNil, httptest.NewRequest(http.MethodGet, "/v2/deployment.config", nil))
	assertUnsupportedCapability(t, recNil)

	dir := t.TempDir()
	path := filepath.Join(dir, "deployment-config.json")
	currentNow := now
	src := &deploymentConfigSource{
		Path:     path,
		Operator: operator,
		Now:      func() time.Time { return currentNow },
	}
	handler := deploymentConfigHandler(src)

	// 2. Missing file -> UNSUPPORTED_CAPABILITY.
	recMissing := httptest.NewRecorder()
	handler.ServeHTTP(recMissing, httptest.NewRequest(http.MethodGet, "/v2/deployment.config", nil))
	assertUnsupportedCapability(t, recMissing)

	baseCfg := deploymentconfig.Config{
		Version:   1,
		IssuedAt:  1_799_999_000,
		ExpiresAt: 1_802_592_000,
		Sequence:  1,
		ChainID:   8283,
		Contract:  "0x19470d31730d4e37026b83a699b668abec435acc",
		Asset:     "0x31a89de62bcd75b32f8294c71afb657eb574c35d",
		RPC:       "https://api.test.stablenet.network/",
		ABISha256: deploymentconfig.OrderEscrowABIHash,
	}

	// 3. Expired config -> UNSUPPORTED_CAPABILITY.
	writeSignedDeploymentConfig(t, path, key, baseCfg)
	currentNow = time.Unix(baseCfg.ExpiresAt, 0)
	recExpired := httptest.NewRecorder()
	handler.ServeHTTP(recExpired, httptest.NewRequest(http.MethodGet, "/v2/deployment.config", nil))
	assertUnsupportedCapability(t, recExpired)

	// 4. Future-dated beyond clock allowance -> UNSUPPORTED_CAPABILITY.
	currentNow = time.Unix(baseCfg.IssuedAt-301, 0)
	recFuture := httptest.NewRecorder()
	handler.ServeHTTP(recFuture, httptest.NewRequest(http.MethodGet, "/v2/deployment.config", nil))
	assertUnsupportedCapability(t, recFuture)
	currentNow = now

	// 5. Signed by another operator -> UNSUPPORTED_CAPABILITY.
	writeSignedDeploymentConfig(t, path, otherKey, baseCfg)
	recWrongSigner := httptest.NewRecorder()
	handler.ServeHTTP(recWrongSigner, httptest.NewRequest(http.MethodGet, "/v2/deployment.config", nil))
	assertUnsupportedCapability(t, recWrongSigner)

	// 6. Unknown abiSha256 (even if validly signed by operator) -> UNSUPPORTED_CAPABILITY.
	badABI := baseCfg
	badABI.ABISha256 = strings.Repeat("d", 64)
	writeSignedDeploymentConfig(t, path, key, badABI)
	recBadABI := httptest.NewRecorder()
	handler.ServeHTTP(recBadABI, httptest.NewRequest(http.MethodGet, "/v2/deployment.config", nil))
	assertUnsupportedCapability(t, recBadABI)

	// 7. Corrupt JSON, unknown envelope field, tampered payload, oversized file -> UNSUPPORTED_CAPABILITY.
	validEnv, err := deploymentconfig.Sign(baseCfg, key)
	if err != nil {
		t.Fatal(err)
	}
	tamperedRaw, _ := json.Marshal(deploymentconfig.Envelope{
		Payload:   strings.Replace(validEnv.Payload, "api.test", "evil.test", 1),
		Signature: validEnv.Signature,
	})
	unknownEnvRaw, _ := json.Marshal(map[string]any{
		"payload":   validEnv.Payload,
		"signature": validEnv.Signature,
		"extra":     true,
	})
	for name, content := range map[string][]byte{
		"corrupt-json":     []byte("{not-json"),
		"tampered-payload": tamperedRaw,
		"unknown-field":    unknownEnvRaw,
		"oversized":        []byte(strings.Repeat(" ", deploymentconfig.Limit+1)),
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(path, content, 0o600); err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v2/deployment.config", nil))
			assertUnsupportedCapability(t, rec)
		})
	}
}

func TestDeploymentConfigRoutesAuthAndRateLimit(t *testing.T) {
	key, operator := testDeploymentOperatorKey(t, "opsd routes operator")
	path := filepath.Join(t.TempDir(), "deployment-config.json")
	now := time.Unix(1_800_000_000, 0)
	writeSignedDeploymentConfig(t, path, key, deploymentconfig.Config{
		Version:   1,
		IssuedAt:  1_799_999_000,
		ExpiresAt: 1_802_592_000,
		Sequence:  1,
		ChainID:   8283,
		Contract:  "0x19470d31730d4e37026b83a699b668abec435acc",
		Asset:     "0x31a89de62bcd75b32f8294c71afb657eb574c35d",
		ABISha256: deploymentconfig.OrderEscrowABIHash,
	})

	src := &deploymentConfigSource{
		Path:     path,
		Operator: operator,
		Now:      func() time.Time { return now },
	}
	mux := http.NewServeMux()
	entrance := http.NewServeMux()
	credentials := map[string]service.Principal{
		"cert-fp": {Tenant: "t1", Subject: "s1", Role: "customer", ExpiresAt: now.Unix() + 3600},
	}
	customer := &commerce.CustomerEntrance{
		ReadLimiter: commerce.NewRateLimiter(1, 1, func() time.Time { return now }),
	}
	registerDeploymentConfig(mux, entrance, credentials, customer, src)

	// Unauthenticated request to mTLS mux fails closed with 404.
	recNoCert := httptest.NewRecorder()
	mux.ServeHTTP(recNoCert, httptest.NewRequest(http.MethodGet, "/v2/deployment.config", nil))
	if recNoCert.Code != http.StatusNotFound {
		t.Fatalf("expected 404 without client cert, got %d", recNoCert.Code)
	}

	// Customer entrance allows 1st request, rate-limits 2nd request with 429 BUSY.
	req1 := httptest.NewRequest(http.MethodGet, "/v2/customer/deployment-config", nil)
	req1.RemoteAddr = "198.51.100.10:40001"
	rec1 := httptest.NewRecorder()
	entrance.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("1st customer request expected 200, got %d", rec1.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/v2/customer/deployment-config", nil)
	req2.RemoteAddr = "198.51.100.10:40002"
	rec2 := httptest.NewRecorder()
	entrance.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusTooManyRequests || rec2.Header().Get("Retry-After") == "" {
		t.Fatalf("2nd customer request expected 429 with Retry-After, got %d (%q)", rec2.Code, rec2.Header().Get("Retry-After"))
	}
	var busyReply service.Reply
	if err := json.Unmarshal(rec2.Body.Bytes(), &busyReply); err != nil || busyReply.Error != service.Busy {
		t.Fatalf("expected BUSY error reply, got %s (%v)", rec2.Body.String(), err)
	}
}
