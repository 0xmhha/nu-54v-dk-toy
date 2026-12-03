package market

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestValidateServeAuthToken(t *testing.T) {
	if err := ValidateServeAuthToken(""); err != nil {
		t.Fatalf("empty token should be allowed for loopback default: %v", err)
	}
	if err := ValidateServeAuthToken("too-short-token-23bytes"); err == nil {
		t.Fatal("expected <24-char token to be rejected")
	}
	if err := ValidateServeAuthToken("valid-token-at-least-24-bytes"); err != nil {
		t.Fatalf("expected >=24-char token to be accepted: %v", err)
	}
}

func TestServeRateLimitReturns429UnderFlood(t *testing.T) {
	quoteKey, _ := crypto.HexToECDSA(testHexKeyA)
	keeperKey, _ := crypto.HexToECDSA(testHexKeyB)
	quoteSigner, err := NewECDSASigner(quoteKey)
	if err != nil {
		t.Fatal(err)
	}
	defer quoteSigner.Close()

	rpc := newMockMarketRPC(t, quoteSigner.Address(), crypto.PubkeyToAddress(keeperKey.PublicKey))
	now := time.Unix(1_750_000_000, 0)
	var mu sync.Mutex
	limiter := newIPRateLimiterWithClock(2, 3, func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	})

	handler := (Handler{
		Chain:       rpc.chain,
		QuoteSigner: quoteSigner,
		RateLimiter: limiter,
	}).Routes()

	validQuoteBody, err := json.Marshal(QuoteRequest{
		User:   common.HexToAddress("0x5555555555555555555555555555555555555555"),
		Action: "fx-base",
		A:      "100000000",
		B:      "0",
		MinA:   "1",
		MinB:   "0",
	})
	if err != nil {
		t.Fatal(err)
	}

	postFrom := func(path, remoteAddr string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Exhaust burst=3 for 127.0.0.1 on POST /v1/quotes.
	for i := 0; i < 3; i++ {
		rec := postFrom("/v1/quotes", "127.0.0.1:40001", validQuoteBody)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d within burst expected 200, got %d (%s)", i, rec.Code, rec.Body.String())
		}
	}

	// 4th request from same IP (even on /v1/transactions) must return 429 + Retry-After.
	rec := postFrom("/v1/transactions", "127.0.0.1:40002", []byte(`{"raw":"0x01"}`))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 Too Many Requests after burst exhaustion, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429 response")
	}

	// Different IP has an independent bucket and succeeds.
	other := postFrom("/v1/quotes", "127.0.0.2:40001", validQuoteBody)
	if other.Code != http.StatusOK {
		t.Fatalf("expected independent IP to succeed with 200, got %d", other.Code)
	}

	// Advance clock by 1 second -> refills 2 tokens -> succeeds again.
	mu.Lock()
	now = now.Add(time.Second)
	mu.Unlock()
	refilled := postFrom("/v1/quotes", "127.0.0.1:40003", validQuoteBody)
	if refilled.Code != http.StatusOK {
		t.Fatalf("expected refilled bucket to return 200, got %d", refilled.Code)
	}
}

func TestServeRateLimiterConcurrentAndBounded(t *testing.T) {
	limiter := NewIPRateLimiter(100, 10)
	limiter.maxEntries = 64

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				limiter.Allow(fmt.Sprintf("10.0.%d.%d", id, i))
			}
		}(g)
	}
	wg.Wait()

	limiter.mu.Lock()
	count := len(limiter.buckets)
	limiter.mu.Unlock()
	if count > 64 {
		t.Fatalf("expected bounded bucket map <= 64, got %d", count)
	}
}

func TestServeBearerAuthEnforcement(t *testing.T) {
	quoteKey, _ := crypto.HexToECDSA(testHexKeyA)
	keeperKey, _ := crypto.HexToECDSA(testHexKeyB)
	quoteSigner, err := NewECDSASigner(quoteKey)
	if err != nil {
		t.Fatal(err)
	}
	defer quoteSigner.Close()

	rpc := newMockMarketRPC(t, quoteSigner.Address(), crypto.PubkeyToAddress(keeperKey.PublicKey))
	validQuoteBody, err := json.Marshal(QuoteRequest{
		User:   common.HexToAddress("0x5555555555555555555555555555555555555555"),
		Action: "fx-base",
		A:      "100000000",
		B:      "0",
		MinA:   "1",
		MinB:   "0",
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Unauthenticated loopback default (AuthToken == "") stays open for anvil.sh.
	unauthHandler := (Handler{
		Chain:       rpc.chain,
		QuoteSigner: quoteSigner,
	}).Routes()
	req := httptest.NewRequest(http.MethodPost, "/v1/quotes", bytes.NewReader(validQuoteBody))
	rec := httptest.NewRecorder()
	unauthHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected unauthenticated loopback default to return 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. Configured bearer token (>= 24 chars) enforces constant-time auth on POST /v1/quotes & POST /v1/transactions.
	const token = "p08-super-secret-serve-bearer-token-32b"
	authHandler := (Handler{
		Chain:       rpc.chain,
		QuoteSigner: quoteSigner,
		AuthToken:   token,
	}).Routes()

	for _, tc := range []struct {
		name   string
		path   string
		body   []byte
		header string
		want   int
	}{
		{"quotes missing auth", "/v1/quotes", validQuoteBody, "", http.StatusUnauthorized},
		{"quotes wrong scheme", "/v1/quotes", validQuoteBody, "Basic " + token, http.StatusUnauthorized},
		{"quotes wrong token", "/v1/quotes", validQuoteBody, "Bearer wrong-token-value-1234567890", http.StatusUnauthorized},
		{"tx missing auth", "/v1/transactions", []byte(`{"raw":"0x01"}`), "", http.StatusUnauthorized},
		{"tx wrong token", "/v1/transactions", []byte(`{"raw":"0x01"}`), "Bearer invalid-token", http.StatusUnauthorized},
		{"quotes valid token", "/v1/quotes", validQuoteBody, "Bearer " + token, http.StatusOK},
		// Valid auth on /v1/transactions passes auth middleware and hits tx validation (400).
		{"tx valid token", "/v1/transactions", []byte(`{"raw":"0x01"}`), "Bearer " + token, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, tc.path, bytes.NewReader(tc.body))
			if tc.header != "" {
				r.Header.Set("Authorization", tc.header)
			}
			w := httptest.NewRecorder()
			authHandler.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("got HTTP %d, want %d (%s)", w.Code, tc.want, w.Body.String())
			}
			if tc.want == http.StatusUnauthorized && w.Header().Get("WWW-Authenticate") == "" {
				t.Fatal("expected WWW-Authenticate header on 401 response")
			}
		})
	}

	// Read-only GET /v1/profile remains accessible.
	profileReq := httptest.NewRequest(http.MethodGet, "/v1/profile", nil)
	profileRec := httptest.NewRecorder()
	authHandler.ServeHTTP(profileRec, profileReq)
	if profileRec.Code != http.StatusOK {
		t.Fatalf("expected GET /v1/profile to return 200, got %d", profileRec.Code)
	}

	// 3. Too-short configured token fails closed even if matching header is sent.
	weakHandler := (Handler{
		Chain:       rpc.chain,
		QuoteSigner: quoteSigner,
		AuthToken:   "short",
	}).Routes()
	weakReq := httptest.NewRequest(http.MethodPost, "/v1/quotes", bytes.NewReader(validQuoteBody))
	weakReq.Header.Set("Authorization", "Bearer short")
	weakRec := httptest.NewRecorder()
	weakHandler.ServeHTTP(weakRec, weakReq)
	if weakRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected short AuthToken to fail closed with 401, got %d", weakRec.Code)
	}
}
