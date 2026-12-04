package chainview

import (
	"context"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/internal/ingest"
)

func TestPublicCORSPreParsedAndWildcardProtection(t *testing.T) {
	proj := NewExchangeProjector(big.NewInt(1))

	// 1. Wildcard '*' MUST be rejected unless P07_CORS_ALLOW_WILDCARD_DEV=1.
	t.Setenv("P07_CORS_ALLOW_WILDCARD_DEV", "")
	t.Setenv("P07_CORS_ORIGIN", "*, https://explorer.example.com")
	h := ExchangeHandler(proj)

	// Mutating env AFTER construction must NOT affect pre-parsed config.
	t.Setenv("P07_CORS_ORIGIN", "https://mutated.example.com")
	t.Setenv("P07_CORS_ALLOW_WILDCARD_DEV", "1")

	recEvil := httptest.NewRecorder()
	reqEvil := httptest.NewRequest(http.MethodGet, "/v2/explorer/exchange", nil)
	reqEvil.Header.Set("Origin", "https://evil.example.com")
	h.ServeHTTP(recEvil, reqEvil)
	if recEvil.Code != http.StatusOK || recEvil.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("wildcard should be rejected without opt-in at startup: code=%d acao=%q",
			recEvil.Code, recEvil.Header().Get("Access-Control-Allow-Origin"))
	}
	if recEvil.Header().Get("Vary") != "Origin" {
		t.Fatalf("expected Vary: Origin even on rejected origin, got %q", recEvil.Header().Get("Vary"))
	}

	recMutated := httptest.NewRecorder()
	reqMutated := httptest.NewRequest(http.MethodGet, "/v2/explorer/exchange", nil)
	reqMutated.Header.Set("Origin", "https://mutated.example.com")
	h.ServeHTTP(recMutated, reqMutated)
	if recMutated.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("handler must pre-parse P07_CORS_ORIGIN once at construction, got acao=%q",
			recMutated.Header().Get("Access-Control-Allow-Origin"))
	}

	recAllowed := httptest.NewRecorder()
	reqAllowed := httptest.NewRequest(http.MethodGet, "/v2/explorer/exchange", nil)
	reqAllowed.Header.Set("Origin", "https://explorer.example.com")
	h.ServeHTTP(recAllowed, reqAllowed)
	if recAllowed.Header().Get("Access-Control-Allow-Origin") != "https://explorer.example.com" ||
		recAllowed.Header().Get("Vary") != "Origin" {
		t.Fatalf("expected allowlisted origin and Vary: Origin, got headers=%+v", recAllowed.Header())
	}

	// 2. Explicit P07_CORS_ALLOW_WILDCARD_DEV=1 enables wildcard AND still emits Vary: Origin.
	t.Setenv("P07_CORS_ALLOW_WILDCARD_DEV", "1")
	t.Setenv("P07_CORS_ORIGIN", "*")
	hWild := ExchangeHandler(proj)
	recWild := httptest.NewRecorder()
	reqWild := httptest.NewRequest(http.MethodGet, "/v2/explorer/exchange", nil)
	reqWild.Header.Set("Origin", "https://any-dev.example.com")
	hWild.ServeHTTP(recWild, reqWild)
	if recWild.Header().Get("Access-Control-Allow-Origin") != "*" || recWild.Header().Get("Vary") != "Origin" {
		t.Fatalf("expected wildcard ACAO + Vary: Origin when dev opt-in enabled, got headers=%+v", recWild.Header())
	}

	// 3. Requests without Origin still emit Vary: Origin.
	recNoOrigin := httptest.NewRecorder()
	h.ServeHTTP(recNoOrigin, httptest.NewRequest(http.MethodGet, "/v2/explorer/exchange", nil))
	if recNoOrigin.Header().Get("Vary") != "Origin" {
		t.Fatalf("expected Vary: Origin when Origin header omitted, got %q", recNoOrigin.Header().Get("Vary"))
	}
}

func TestPublicRateLimitingPerIPAndRecovery(t *testing.T) {
	proj := NewExchangeProjector(big.NewInt(1))

	t.Setenv("P07_PUBLIC_RATE_LIMIT_RPS", "1")
	t.Setenv("P07_PUBLIC_RATE_LIMIT_BURST", "3")

	// 1. ExchangeHandlerWithCORS enforces per-IP token bucket.
	h := ExchangeHandlerWithCORS(proj, "https://explorer.example.com")
	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v2/explorer/exchange", nil)
		req.RemoteAddr = "203.0.113.10:40001"
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("burst request %d should succeed, got %d", i+1, rec.Code)
		}
	}
	rec429 := httptest.NewRecorder()
	req429 := httptest.NewRequest(http.MethodGet, "/v2/explorer/exchange", nil)
	req429.RemoteAddr = "203.0.113.10:40002"
	h.ServeHTTP(rec429, req429)
	if rec429.Code != http.StatusTooManyRequests || rec429.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After after burst, got %d headers=%+v", rec429.Code, rec429.Header())
	}

	// Different IP has independent bucket.
	recOtherIP := httptest.NewRecorder()
	reqOtherIP := httptest.NewRequest(http.MethodGet, "/v2/explorer/exchange", nil)
	reqOtherIP.RemoteAddr = "203.0.113.11:50001"
	h.ServeHTTP(recOtherIP, reqOtherIP)
	if recOtherIP.Code != http.StatusOK {
		t.Fatalf("other IP should not be throttled, got %d", recOtherIP.Code)
	}

	// 2. PublicStore.PublicHandler() enforces per-IP token bucket across endpoints.
	pub := &PublicStore{CORSOrigin: "https://explorer.example.com"}
	pubH := pub.PublicHandler()
	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodOptions, "/v2/explorer/exchange", nil)
		req.Header.Set("Origin", "https://explorer.example.com")
		req.RemoteAddr = "198.51.100.7:12345"
		pubH.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("PublicHandler burst %d failed: %d", i+1, rec.Code)
		}
	}
	pub429 := httptest.NewRecorder()
	reqPub429 := httptest.NewRequest(http.MethodGet, "/web/explorer.css", nil)
	reqPub429.RemoteAddr = "198.51.100.7:12346"
	pubH.ServeHTTP(pub429, reqPub429)
	if pub429.Code != http.StatusTooManyRequests {
		t.Fatalf("expected PublicHandler 429 after burst, got %d", pub429.Code)
	}

	// 3. Token bucket refills over time and keeps bucket map bounded under IP flood.
	limiter := newIPRateLimiter(2, 2, 8)
	t0 := time.Unix(1700000000, 0)
	if !limiter.allow("192.0.2.1", t0) || !limiter.allow("192.0.2.1", t0) {
		t.Fatal("expected initial burst of 2 to succeed")
	}
	if limiter.allow("192.0.2.1", t0) {
		t.Fatal("expected 3rd request at t0 to be rejected")
	}
	if !limiter.allow("192.0.2.1", t0.Add(time.Second)) {
		t.Fatal("expected token refill after 1s")
	}
	for i := 0; i < 32; i++ {
		limiter.allow(fmt.Sprintf("192.0.2.%d", i+10), t0.Add(time.Duration(i)*time.Millisecond))
	}
	if len(limiter.buckets) > 8 {
		t.Fatalf("expected bounded bucket map <= 8, got %d", len(limiter.buckets))
	}
}

func TestExchangeProjectorMissingSecondaryWatermarkFailsClosed(t *testing.T) {
	proj := NewExchangeProjector(big.NewInt(1))
	const (
		depID  = "0x1212121212121212121212121212121212121212121212121212121212121299"
		redID  = "0x3434343434343434343434343434343434343434343434343434343434343499"
		board  = "0x2000000000000000000000000000000000000088"
		payer  = "0x1000000000000000000000000000000000000088"
		ben    = "0x3000000000000000000000000000000000000088"
		cdAddr = "0x5987011531b99084b1ff099be55fc53833bf704b"
		wpAddr = "0xfee0cc1e688f06707810915fc7f946375f5bb0f9"
		vrAddr = "0x3403d6c0651013ccfb384b221cbc8dbcabd5cd94"
		wrAddr = "0x82e8392ce1416cb4a06b0834e42f30ba17fc36c8"
		wonBlk = "0xcccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
		sepBlk = "0xdddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
	)

	for _, ev := range []ingest.ChargeExchangeEvent{
		{
			Kind: ingest.KindChargeDeposited, ChainID: ChainIDSepolia, Contract: cdAddr,
			TxHash: "0x0400000000000000000000000000000000000000000000000000000000000001", LogIndex: 0,
			BlockHeight: 10, BlockHash: sepBlk, DepositID: depID, Payer: payer, Board: board,
			UsdcAmount: "100000000", WonAmount: "14000000", Rate: "140000",
		},
		{
			Kind: ingest.KindWonPaid, ChainID: ChainIDStableNet, Contract: wpAddr,
			TxHash: "0x0400000000000000000000000000000000000000000000000000000000000002", LogIndex: 0,
			BlockHeight: 500, BlockHash: wonBlk, DepositID: depID, Board: board, Payer: payer,
			WonAmount: "14000000", AssetAmount: "14000000", Rate: "140000",
		},
		{
			Kind: ingest.KindRedeemInitiated, ChainID: ChainIDStableNet, Contract: vrAddr,
			TxHash: "0x0400000000000000000000000000000000000000000000000000000000000003", LogIndex: 0,
			BlockHeight: 500, BlockHash: wonBlk, RedeemID: redID, OriginDepositID: depID,
			Board: board, Beneficiary: ben, WonAmount: "7000000", UsdcAmount: "50000000", Rate: "140000",
			QuoteExpiry: 1800009000,
		},
		{
			Kind: ingest.KindUsdcRedeemed, ChainID: ChainIDSepolia, Contract: wrAddr,
			TxHash: "0x0400000000000000000000000000000000000000000000000000000000000004", LogIndex: 0,
			BlockHeight: 10, BlockHash: sepBlk, RedeemID: redID, OriginDepositID: depID,
			Beneficiary: ben, WonAmount: "7000000", UsdcAmount: "50000000", SourceBlockHash: wonBlk,
		},
	} {
		if ok, err := proj.Apply(ev); err != nil || !ok {
			t.Fatalf("Apply %s: ok=%v err=%v", ev.Kind, ok, err)
		}
	}

	// Only StableNet watermark is set (no Sepolia watermark yet):
	// Deposit has BlockHeight11155111=10 (no Sepolia watermark) and Redeem has BlockHeight11155111=10 (no Sepolia watermark).
	proj.SetWatermark(ChainIDStableNet, 500)
	res, err := proj.QueryExchange(context.Background(), ExchangeFilter{Board: board})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Deposits) != 0 || len(res.Redeems) != 0 {
		t.Fatalf("expected 0 deposits and 0 redeems without Sepolia watermark, got %+v", res)
	}
}

func TestMigration025ConformsToRunnerAndStrictSecurityRules(t *testing.T) {
	raw, err := os.ReadFile("../../migrations/025_charge_exchange_strict_views.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(raw)
	forbidden := regexp.MustCompile(`(?im)(?:^|;)[ \t]*(?:(?:BEGIN|COMMIT|ROLLBACK)\s*(?:;|TRANSACTION\b)|\\)`)
	if forbidden.MatchString(sql) {
		t.Fatal("025_charge_exchange_strict_views.sql contains forbidden transaction or psql directive")
	}
	if strings.Contains(sql, "pg_temp") {
		t.Fatal("025_charge_exchange_strict_views.sql must not reference pg_temp")
	}
	for _, forbiddenDDL := range []string{"CREATE TABLE", "ALTER TABLE", "ADD COLUMN", "DROP COLUMN"} {
		if strings.Contains(strings.ToUpper(sql), forbiddenDDL) {
			t.Fatalf("025_charge_exchange_strict_views.sql must be view/function-only, found %q", forbiddenDDL)
		}
	}
	for _, required := range []string{
		"ALTER FUNCTION chainview.upsert_chain_watermark(bigint, text, bigint, text)",
		"ALTER FUNCTION chainview.bootstrap_exchange_stream(uuid, uuid, text, text, bigint, text)",
		"SET search_path = pg_catalog",
		"CREATE OR REPLACE VIEW chainview.active_exchange_summary WITH (security_barrier = true)",
		"CREATE OR REPLACE VIEW chainview.active_exchange_redeem_summary WITH (security_barrier = true)",
		"w8283.finalized_height IS NULL OR w8283.finalized_height < d.block_height_8283",
		"w11155111.finalized_height IS NOT NULL AND w11155111.finalized_height >= d.block_height_11155111",
		"w8283.finalized_height IS NOT NULL AND w8283.finalized_height >= r.block_height_8283",
		"w11155111.finalized_height IS NOT NULL AND w11155111.finalized_height >= r.block_height_11155111",
		"TO nu54_p07_public",
	} {
		if !strings.Contains(sql, required) {
			t.Fatalf("025_charge_exchange_strict_views.sql missing required clause %q", required)
		}
	}
}
