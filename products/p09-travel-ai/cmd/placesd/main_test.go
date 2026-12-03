package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/products/p09-travel-ai/internal/places"
)

type placesRoundTripFunc func(*http.Request) (*http.Response, error)

func (f placesRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func makePlacesTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 230, G: 240, B: 235, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPlacesDevModeFailClosedProdDatabaseEnvVars(t *testing.T) {
	for _, k := range forbiddenPlacesDevEnvVars {
		t.Setenv(k, "")
	}
	if err := validatePlacesDevConfig("127.0.0.1:8098"); err != nil {
		t.Fatalf("clean loopback config rejected: %v", err)
	}

	requiredBlocked := []string{
		"P09_DATABASE_URL",
		"P09_APPROVED_CATALOG_DATABASE_URL",
		"P09_PUBLIC_REVIEW_DATABASE_URL",
		"DATABASE_URL",
		"PGHOST",
		"PGDSN",
	}
	for _, envKey := range requiredBlocked {
		t.Run(envKey, func(t *testing.T) {
			t.Setenv(envKey, "postgres://prod-db:5432/nu54")
			if err := validatePlacesDevConfig("127.0.0.1:8098"); err == nil {
				t.Fatalf("expected fail-closed error when %s is set", envKey)
			}
			srv, err := NewDevPlacesServer(DevPlacesConfig{
				ListenAddr: "127.0.0.1:8098",
				CacheDir:   t.TempDir(),
			})
			if err == nil {
				srv.Close()
				t.Fatalf("NewDevPlacesServer must refuse to start when %s is set", envKey)
			}
		})
	}
}

func TestPlacesDevModeFailClosedNonLoopbackBind(t *testing.T) {
	for _, k := range forbiddenPlacesDevEnvVars {
		t.Setenv(k, "")
	}
	for _, bad := range []string{"", ":8098", "0.0.0.0:8098", "[::]:8098", "192.168.1.5:8098", "places.example:8098", "127.0.0.1"} {
		if err := validatePlacesDevConfig(bad); err == nil {
			t.Errorf("validatePlacesDevConfig(%q) succeeded, expected error", bad)
		}
	}
	for _, ok := range []string{"127.0.0.1:8098", "localhost:8098", "[::1]:8098"} {
		if err := validatePlacesDevConfig(ok); err != nil {
			t.Errorf("validatePlacesDevConfig(%q) failed: %v", ok, err)
		}
	}
}

func TestPlacesDevServerCatalogAndMapProxyEndToEnd(t *testing.T) {
	for _, k := range forbiddenPlacesDevEnvVars {
		t.Setenv(k, "")
	}
	tilePNG := makePlacesTestPNG(t)
	client := &http.Client{
		Transport: placesRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(bytes.NewReader(tilePNG)),
			}, nil
		}),
	}

	srv, err := NewDevPlacesServer(DevPlacesConfig{
		ListenAddr:       "127.0.0.1:8098",
		CacheDir:         t.TempDir(),
		PrimaryUpstream:  places.DefaultMapPrimaryUpstream,
		FallbackUpstream: places.DefaultMapFallbackUpstream,
		HTTPClient:       client,
		Now:              time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("NewDevPlacesServer failed: %v", err)
	}
	defer srv.Close()

	// 1. /healthz
	hRec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(hRec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if hRec.Code != http.StatusOK || !strings.Contains(hRec.Body.String(), `"ok":true`) {
		t.Fatalf("GET /healthz failed: %d %s", hRec.Code, hRec.Body.String())
	}

	// 2. /v1/regions includes seoul, busan, jeju, gyeongju
	rRec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rRec, httptest.NewRequest(http.MethodGet, "/v1/regions", nil))
	var regions []string
	if rRec.Code != http.StatusOK || json.Unmarshal(rRec.Body.Bytes(), &regions) != nil {
		t.Fatalf("GET /v1/regions failed: %d %s", rRec.Code, rRec.Body.String())
	}
	for _, want := range []string{"seoul", "busan", "jeju", "gyeongju"} {
		if !slices.Contains(regions, want) {
			t.Errorf("GET /v1/regions missing %q: %v", want, regions)
		}
	}

	// 3. /v1/places?region=seoul includes nu54-flagship-cafe with tax_free capability
	pRec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(pRec, httptest.NewRequest(http.MethodGet, "/v1/places?region=seoul", nil))
	if pRec.Code != http.StatusOK || !strings.Contains(pRec.Body.String(), `"nu54-flagship-cafe"`) || !strings.Contains(pRec.Body.String(), `"tax_free"`) {
		t.Fatalf("GET /v1/places?region=seoul unexpected: %d %s", pRec.Code, pRec.Body.String())
	}

	// 4. /v1/map & /v1/map/14/13972/6343.png (PNG magic bytes 89 50 4E 47)
	mRec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(mRec, httptest.NewRequest(http.MethodGet, "/v1/map", nil))
	if mRec.Code != http.StatusOK || !strings.Contains(mRec.Body.String(), `"minZoom":6`) || !strings.Contains(mRec.Body.String(), `"maxZoom":18`) ||
		!strings.Contains(mRec.Body.String(), `"attribution":"© OpenStreetMap contributors"`) {
		t.Fatalf("GET /v1/map unexpected: %d %s", mRec.Code, mRec.Body.String())
	}

	tRec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(tRec, httptest.NewRequest(http.MethodGet, "/v1/map/14/13972/6343.png", nil))
	if tRec.Code != http.StatusOK || tRec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("GET tile failed: %d headers=%v", tRec.Code, tRec.Header())
	}
	pngMagic := []byte{0x89, 0x50, 0x4E, 0x47}
	if !bytes.HasPrefix(tRec.Body.Bytes(), pngMagic) {
		t.Fatalf("tile response missing PNG magic header")
	}

	// Second tile request hits disk cache.
	tRec2 := httptest.NewRecorder()
	srv.Handler.ServeHTTP(tRec2, httptest.NewRequest(http.MethodGet, "/v1/map/14/13972/6343.png", nil))
	if tRec2.Code != http.StatusOK || tRec2.Header().Get("X-NU54-Tile-Source") != "cache" {
		t.Fatalf("second tile request expected cache hit, got code=%d source=%q", tRec2.Code, tRec2.Header().Get("X-NU54-Tile-Source"))
	}
}

func TestPlacesDevCORSOriginValidation(t *testing.T) {
	for _, k := range forbiddenPlacesDevEnvVars {
		t.Setenv(k, "")
	}
	srv, err := NewDevPlacesServer(DevPlacesConfig{
		ListenAddr:      "127.0.0.1:8098",
		CacheDir:        t.TempDir(),
		PrimaryUpstream: "none",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	allowed := []string{
		"http://localhost:5173",
		"http://127.0.0.1:8080",
		"http://[::1]:5173",
		"http://10.0.2.2:8081",
	}
	for _, origin := range allowed {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		srv.Handler.ServeHTTP(rec, req)
		if rec.Header().Get("Access-Control-Allow-Origin") != origin {
			t.Errorf("allowed origin %q rejected, got %q", origin, rec.Header().Get("Access-Control-Allow-Origin"))
		}
		if rec.Header().Get("Vary") != "Origin" {
			t.Errorf("expected Vary: Origin for %q, got %q", origin, rec.Header().Get("Vary"))
		}
	}

	rejected := []string{
		"http://localhost:80.attacker.com",
		"http://localhost.attacker.com",
		"http://127.0.0.1.attacker.com",
		"http://localhost:80@attacker.com",
		"https://evil.example",
		"http://localhost:5173/path",
		"http://localhost:5173?x=1",
		"*",
	}
	for _, origin := range rejected {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		srv.Handler.ServeHTTP(rec, req)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("malicious origin %q was allowed in CORS: %q", origin, got)
		}
	}
}
