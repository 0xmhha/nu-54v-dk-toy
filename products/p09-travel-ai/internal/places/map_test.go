package places

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func makeTestPNG(t *testing.T, width, height int, fill color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, fill)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeHTTPResponse(status int, contentType string, body []byte, headers map[string]string) *http.Response {
	h := make(http.Header)
	if contentType != "" {
		h.Set("Content-Type", contentType)
	}
	for k, v := range headers {
		h.Set(k, v)
	}
	return &http.Response{
		StatusCode: status,
		Header:     h,
		Body:       io.NopCloser(bytes.NewReader(body)),
	}
}

func TestMapProxyConfigValidationAndStaticBackwardCompat(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	badConfigs := map[string]MapProxyConfig{
		"non_loopback_http_primary": {
			CacheRoot:       root,
			PrimaryUpstream: "http://tile.openstreetmap.org/{z}/{x}/{y}.png",
		},
		"non_loopback_http_fallback": {
			CacheRoot:        root,
			PrimaryUpstream:  DefaultMapPrimaryUpstream,
			FallbackUpstream: "http://tile.openstreetmap.fr/hot/{z}/{x}/{y}.png",
		},
		"missing_placeholders": {
			CacheRoot:       root,
			PrimaryUpstream: "https://tile.openstreetmap.org/static.png",
		},
		"embedded_credentials": {
			CacheRoot:       root,
			PrimaryUpstream: "https://user:secret@tile.openstreetmap.org/{z}/{x}/{y}.png",
		},
		"fragment_rejected": {
			CacheRoot:       root,
			PrimaryUpstream: "https://tile.openstreetmap.org/{z}/{x}/{y}.png#frag",
		},
		"invalid_zoom_range": {
			CacheRoot:       root,
			PrimaryUpstream: DefaultMapPrimaryUpstream,
			MinZoom:         15,
			MaxZoom:         10,
		},
		"no_source_configured": {},
	}
	for name, cfg := range badConfigs {
		t.Run(name, func(t *testing.T) {
			mux := http.NewServeMux()
			if err := RegisterMapProxy(mux, cfg); err == nil {
				t.Fatalf("RegisterMapProxy(%s) succeeded, want validation error", name)
			}
		})
	}

	// Valid loopback HTTP upstream allowed for test fixtures.
	muxLoopback := http.NewServeMux()
	if err := RegisterMapProxy(muxLoopback, MapProxyConfig{
		CacheRoot:       root,
		PrimaryUpstream: "http://127.0.0.1:9999/{z}/{x}/{y}.png",
	}); err != nil {
		t.Fatalf("loopback upstream rejected: %v", err)
	}

	// Preserve existing static RegisterMap behavior (serves pre-placed PNG, 404 on miss).
	tileBytes := makeTestPNG(t, 256, 256, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	if err := os.MkdirAll(filepath.Join(dir, "14", "13972"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "14", "13972", "6343.png"), tileBytes, 0o640); err != nil {
		t.Fatal(err)
	}
	staticMux := http.NewServeMux()
	if err := RegisterMap(staticMux, root, "Static Archive", 0, 17); err != nil {
		t.Fatal(err)
	}
	hitRec := httptest.NewRecorder()
	staticMux.ServeHTTP(hitRec, httptest.NewRequest(http.MethodGet, "/v1/map/14/13972/6343.png", nil))
	if hitRec.Code != http.StatusOK || !bytes.Equal(hitRec.Body.Bytes(), tileBytes) {
		t.Fatalf("static RegisterMap hit failed: code=%d len=%d", hitRec.Code, hitRec.Body.Len())
	}
	missRec := httptest.NewRecorder()
	staticMux.ServeHTTP(missRec, httptest.NewRequest(http.MethodGet, "/v1/map/14/13972/6344.png", nil))
	if missRec.Code != http.StatusNotFound {
		t.Fatalf("static RegisterMap miss expected 404, got %d", missRec.Code)
	}
}

func TestMapProxyOSMSuccessAndDiskCacheHit(t *testing.T) {
	cacheDir := t.TempDir()
	root, err := os.OpenRoot(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	primaryPNG := makeTestPNG(t, 256, 256, color.RGBA{R: 220, G: 235, B: 245, A: 255})
	var upstreamHits atomic.Int32
	var seenUA, seenAccept, seenCookie, seenXFF, seenAuth string

	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			upstreamHits.Add(1)
			seenUA = req.Header.Get("User-Agent")
			seenAccept = req.Header.Get("Accept")
			seenCookie = req.Header.Get("Cookie")
			seenXFF = req.Header.Get("X-Forwarded-For")
			seenAuth = req.Header.Get("Authorization")
			if req.URL.Host != "tile.openstreetmap.org" {
				return makeHTTPResponse(http.StatusNotFound, "text/plain", []byte("wrong host"), nil), nil
			}
			return makeHTTPResponse(http.StatusOK, "image/png", primaryPNG, nil), nil
		}),
	}

	mux := http.NewServeMux()
	if err := RegisterMapProxy(mux, MapProxyConfig{
		CacheRoot:             root,
		PrimaryUpstream:       DefaultMapPrimaryUpstream,
		FallbackUpstream:      DefaultMapFallbackUpstream,
		HTTPClient:            client,
		EnableOfflineFallback: true,
	}); err != nil {
		t.Fatal(err)
	}

	// Verify /v1/map metadata.
	metaRec := httptest.NewRecorder()
	mux.ServeHTTP(metaRec, httptest.NewRequest(http.MethodGet, "/v1/map", nil))
	if metaRec.Code != http.StatusOK {
		t.Fatalf("GET /v1/map status = %d", metaRec.Code)
	}
	var meta struct {
		MinZoom     int    `json:"minZoom"`
		MaxZoom     int    `json:"maxZoom"`
		Attribution string `json:"attribution"`
	}
	if err := json.Unmarshal(metaRec.Body.Bytes(), &meta); err != nil {
		t.Fatal(err)
	}
	if meta.MinZoom != 6 || meta.MaxZoom != 18 || meta.Attribution != "© OpenStreetMap contributors" {
		t.Fatalf("unexpected /v1/map metadata: %+v", meta)
	}

	// First request -> cache miss -> fetches CartoDB upstream and persists atomically.
	req1 := httptest.NewRequest(http.MethodGet, "/v1/map/14/13972/6343.png", nil)
	req1.Header.Set("Cookie", "session=secret")
	req1.Header.Set("X-Forwarded-For", "203.0.113.10")
	req1.Header.Set("Authorization", "Bearer top-secret")
	rec1 := httptest.NewRecorder()
	mux.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first tile request status = %d", rec1.Code)
	}
	if rec1.Header().Get("Content-Type") != "image/png" || rec1.Header().Get("X-NU54-Tile-Source") != "upstream" {
		t.Fatalf("unexpected headers on upstream fetch: %v", rec1.Header())
	}
	if !bytes.Equal(rec1.Body.Bytes(), primaryPNG) {
		t.Fatal("first tile body mismatch")
	}
	if seenUA != DefaultMapUserAgent || seenAccept != "image/png" {
		t.Fatalf("unexpected upstream headers UA=%q Accept=%q", seenUA, seenAccept)
	}
	if seenCookie != "" || seenXFF != "" || seenAuth != "" {
		t.Fatalf("client privacy headers leaked upstream: cookie=%q xff=%q auth=%q", seenCookie, seenXFF, seenAuth)
	}

	// Verify file written cleanly with no leftover temp files.
	tileDir := filepath.Join(cacheDir, "14", "13972")
	entries, err := os.ReadDir(tileDir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "6343.png" {
		t.Fatalf("unexpected cache dir contents: %v err=%v", entries, err)
	}

	// Second request -> served straight from disk cache with zero additional upstream hits!
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/v1/map/14/13972/6343.png", nil))
	if rec2.Code != http.StatusOK || rec2.Header().Get("X-NU54-Tile-Source") != "cache" {
		t.Fatalf("second tile request failed cache hit: code=%d source=%q", rec2.Code, rec2.Header().Get("X-NU54-Tile-Source"))
	}
	if !bytes.Equal(rec2.Body.Bytes(), primaryPNG) {
		t.Fatal("cached tile body mismatch")
	}
	if upstreamHits.Load() != 1 {
		t.Fatalf("expected 1 upstream hit total, got %d", upstreamHits.Load())
	}

	// Invalid coordinates rejected with 404.
	for _, badPath := range []string{
		"/v1/map/5/0/0.png",          // below minZoom 6
		"/v1/map/19/0/0.png",         // above maxZoom 18
		"/v1/map/14/99999/6343.png",  // x >= 1<<14
		"/v1/map/14/13972/6343.jpg",  // non-png
		"/v1/map/14/13972/6343.png?a=1",
	} {
		badRec := httptest.NewRecorder()
		mux.ServeHTTP(badRec, httptest.NewRequest(http.MethodGet, badPath, nil))
		if badRec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", badPath, badRec.Code)
		}
	}
}

func TestMapProxyFallbackUpstreamOnPrimary503(t *testing.T) {
	cacheDir := t.TempDir()
	root, err := os.OpenRoot(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	fallbackPNG := makeTestPNG(t, 256, 256, color.RGBA{R: 180, G: 210, B: 180, A: 255})
	var primaryCalls, fallbackCalls atomic.Int32

	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host == "tile.openstreetmap.org" {
				primaryCalls.Add(1)
				return makeHTTPResponse(http.StatusServiceUnavailable, "text/plain", []byte("503"), nil), nil
			}
			if req.URL.Host != "tile.openstreetmap.fr" {
				return makeHTTPResponse(http.StatusNotFound, "text/plain", []byte("unexpected host"), nil), nil
			}
			fallbackCalls.Add(1)
			return makeHTTPResponse(http.StatusOK, "image/png", fallbackPNG, nil), nil
		}),
	}

	mux := http.NewServeMux()
	if err := RegisterMapProxy(mux, MapProxyConfig{
		CacheRoot:             root,
		PrimaryUpstream:       DefaultMapPrimaryUpstream,
		FallbackUpstream:      DefaultMapFallbackUpstream,
		HTTPClient:            client,
		EnableOfflineFallback: true,
	}); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/map/14/13972/6343.png", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("X-NU54-Tile-Source") != "upstream" {
		t.Fatalf("fallback upstream failed: code=%d source=%q", rec.Code, rec.Header().Get("X-NU54-Tile-Source"))
	}
	if !bytes.Equal(rec.Body.Bytes(), fallbackPNG) {
		t.Fatal("expected fallback PNG bytes")
	}
	if primaryCalls.Load() != 1 || fallbackCalls.Load() != 1 {
		t.Fatalf("unexpected call counts primary=%d fallback=%d", primaryCalls.Load(), fallbackCalls.Load())
	}

	// Next call served from cache without touching either upstream.
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/v1/map/14/13972/6343.png", nil))
	if rec2.Code != http.StatusOK || rec2.Header().Get("X-NU54-Tile-Source") != "cache" {
		t.Fatalf("expected cache hit after fallback upstream, got code=%d source=%q", rec2.Code, rec2.Header().Get("X-NU54-Tile-Source"))
	}
	if primaryCalls.Load() != 1 || fallbackCalls.Load() != 1 {
		t.Fatalf("cache hit unexpectedly hit upstreams: primary=%d fallback=%d", primaryCalls.Load(), fallbackCalls.Load())
	}
}

func TestMapProxyInvalidPNGRejectionAndOfflineFallbackDoesNotPolluteCache(t *testing.T) {
	cacheDir := t.TempDir()
	root, err := os.OpenRoot(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	wrongSizePNG := makeTestPNG(t, 512, 512, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	goodPNG := makeTestPNG(t, 256, 256, color.RGBA{R: 120, G: 180, B: 220, A: 255})
	var online atomic.Bool

	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if online.Load() && req.URL.Host == "tile.openstreetmap.org" {
				return makeHTTPResponse(http.StatusOK, "image/png", goodPNG, nil), nil
			}
			if req.URL.Host == "tile.openstreetmap.org" {
				// Return HTML captive portal page instead of PNG.
				return makeHTTPResponse(http.StatusOK, "text/html", []byte("<html>captive portal</html>"), nil), nil
			}
			// Fallback returns wrong dimensions (512x512).
			return makeHTTPResponse(http.StatusOK, "image/png", wrongSizePNG, nil), nil
		}),
	}

	mux := http.NewServeMux()
	if err := RegisterMapProxy(mux, MapProxyConfig{
		CacheRoot:             root,
		PrimaryUpstream:       DefaultMapPrimaryUpstream,
		FallbackUpstream:      DefaultMapFallbackUpstream,
		HTTPClient:            client,
		EnableOfflineFallback: true,
	}); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/map/14/13972/6343.png", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("offline fallback expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("X-NU54-Tile-Source") != "offline-fallback" {
		t.Fatalf("unexpected offline fallback headers: %v", rec.Header())
	}
	if rec.Header().Get("Cache-Control") != "public, max-age=30" {
		t.Fatalf("unexpected offline Cache-Control: %q", rec.Header().Get("Cache-Control"))
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(rec.Body.Bytes()))
	if err != nil || cfg.Width != 256 || cfg.Height != 256 {
		t.Fatalf("offline fallback tile is not a valid 256x256 PNG: cfg=%+v err=%v", cfg, err)
	}

	// Disk cache MUST NOT have persisted the offline fallback tile!
	if _, statErr := os.Stat(filepath.Join(cacheDir, "14", "13972", "6343.png")); !os.IsNotExist(statErr) {
		t.Fatalf("offline fallback polluted disk cache: statErr=%v", statErr)
	}

	// Once upstream comes back online, next fetch upgrades cleanly to real upstream & caches it!
	online.Store(true)
	recUp := httptest.NewRecorder()
	mux.ServeHTTP(recUp, httptest.NewRequest(http.MethodGet, "/v1/map/14/13972/6343.png", nil))
	if recUp.Code != http.StatusOK || recUp.Header().Get("X-NU54-Tile-Source") != "upstream" || !bytes.Equal(recUp.Body.Bytes(), goodPNG) {
		t.Fatalf("recovery after offline fallback failed: code=%d source=%q", recUp.Code, recUp.Header().Get("X-NU54-Tile-Source"))
	}
}

func TestMapProxySingleFlightConcurrentBurst(t *testing.T) {
	cacheDir := t.TempDir()
	root, err := os.OpenRoot(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	tilePNG := makeTestPNG(t, 256, 256, color.RGBA{R: 200, G: 210, B: 220, A: 255})
	var upstreamHits atomic.Int32
	gate := make(chan struct{})

	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			upstreamHits.Add(1)
			<-gate
			return makeHTTPResponse(http.StatusOK, "image/png", tilePNG, nil), nil
		}),
	}

	mux := http.NewServeMux()
	if err := RegisterMapProxy(mux, MapProxyConfig{
		CacheRoot:             root,
		PrimaryUpstream:       DefaultMapPrimaryUpstream,
		HTTPClient:            client,
		EnableOfflineFallback: true,
	}); err != nil {
		t.Fatal(err)
	}

	const concurrency = 16
	var wg sync.WaitGroup
	errs := make(chan string, concurrency)
	wg.Add(concurrency)
	for i := 0; i < concurrency; i++ {
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/map/14/13972/6343.png", nil))
			if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), tilePNG) {
				errs <- "unexpected tile response"
			}
		}()
	}
	time.Sleep(40 * time.Millisecond)
	close(gate)
	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Fatal(msg)
	}
	if hits := upstreamHits.Load(); hits != 1 {
		t.Fatalf("single-flight deduplication failed: expected 1 upstream hit across %d concurrent requests, got %d", concurrency, hits)
	}
}

func TestMapProxyBlocksRedirects(t *testing.T) {
	cacheDir := t.TempDir()
	root, err := os.OpenRoot(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	var redirectFollowed atomic.Bool
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host == "evil.example" {
				redirectFollowed.Store(true)
				return makeHTTPResponse(http.StatusOK, "image/png", makeTestPNG(t, 256, 256, color.RGBA{R: 1, A: 255}), nil), nil
			}
			return makeHTTPResponse(http.StatusFound, "text/plain", nil, map[string]string{
				"Location": "https://evil.example/tile.png",
			}), nil
		}),
	}

	mux := http.NewServeMux()
	if err := RegisterMapProxy(mux, MapProxyConfig{
		CacheRoot:             root,
		PrimaryUpstream:       DefaultMapPrimaryUpstream,
		HTTPClient:            client,
		EnableOfflineFallback: true,
	}); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/map/14/13972/6343.png", nil))
	if redirectFollowed.Load() {
		t.Fatal("map proxy must not follow HTTP redirects")
	}
	if rec.Code != http.StatusOK || rec.Header().Get("X-NU54-Tile-Source") != "offline-fallback" {
		t.Fatalf("expected offline-fallback after blocked redirect, got code=%d source=%q", rec.Code, rec.Header().Get("X-NU54-Tile-Source"))
	}
}

func TestMapProxyRejectsWatermarkETagAndFallsBack(t *testing.T) {
	watermarkPNG := makeTestPNG(t, 256, 256, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	realOSMPNG := makeTestPNG(t, 256, 256, color.RGBA{R: 205, G: 225, B: 205, A: 255})

	// Case 1: CartoDB returns HTTP 200 256x256 PNG with watermark ETag "wm-da89c20e77c1-light"
	// -> MUST be rejected and fall back cleanly to genuine OSM fallback upstream (and cache OSM, never watermark).
	t.Run("watermark_falls_back_to_secondary_upstream", func(t *testing.T) {
		cacheDir := t.TempDir()
		root, err := os.OpenRoot(cacheDir)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()

		var primaryHits, fallbackHits atomic.Int32
		client := &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Host == "basemaps.cartocdn.com" {
					primaryHits.Add(1)
					return makeHTTPResponse(http.StatusOK, "image/png", watermarkPNG, map[string]string{
						"ETag": `"wm-da89c20e77c1-light"`,
					}), nil
				}
				fallbackHits.Add(1)
				return makeHTTPResponse(http.StatusOK, "image/png", realOSMPNG, map[string]string{
					"ETag": `"osm-real-tile-123"`,
				}), nil
			}),
		}

		mux := http.NewServeMux()
		if err := RegisterMapProxy(mux, MapProxyConfig{
			CacheRoot:             root,
			PrimaryUpstream:       "https://basemaps.cartocdn.com/rastertiles/voyager/{z}/{x}/{y}.png",
			FallbackUpstream:      DefaultMapPrimaryUpstream,
			HTTPClient:            client,
			EnableOfflineFallback: true,
		}); err != nil {
			t.Fatal(err)
		}

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/map/14/13972/6343.png", nil))
		if rec.Code != http.StatusOK || rec.Header().Get("X-NU54-Tile-Source") != "upstream" {
			t.Fatalf("expected fallback upstream tile, got code=%d source=%q", rec.Code, rec.Header().Get("X-NU54-Tile-Source"))
		}
		if !bytes.Equal(rec.Body.Bytes(), realOSMPNG) {
			t.Fatal("watermark PNG was returned instead of fallback OSM PNG")
		}
		if primaryHits.Load() != 1 || fallbackHits.Load() != 1 {
			t.Fatalf("unexpected hit counts primary=%d fallback=%d", primaryHits.Load(), fallbackHits.Load())
		}
	})

	// Case 2: Weak watermark ETag W/"wm-..." with no working fallback -> falls back to stylized offline PNG
	// and NEVER persists the watermark tile to disk cache.
	t.Run("watermark_never_cached_falls_back_to_offline", func(t *testing.T) {
		cacheDir := t.TempDir()
		root, err := os.OpenRoot(cacheDir)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()

		client := &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return makeHTTPResponse(http.StatusOK, "image/png", watermarkPNG, map[string]string{
					"ETag": `W/"wm-da89c20e77c1-light"`,
				}), nil
			}),
		}

		mux := http.NewServeMux()
		if err := RegisterMapProxy(mux, MapProxyConfig{
			CacheRoot:             root,
			PrimaryUpstream:       "https://basemaps.cartocdn.com/rastertiles/voyager/{z}/{x}/{y}.png",
			HTTPClient:            client,
			EnableOfflineFallback: true,
		}); err != nil {
			t.Fatal(err)
		}

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/map/14/13972/6343.png", nil))
		if rec.Code != http.StatusOK || rec.Header().Get("X-NU54-Tile-Source") != "offline-fallback" {
			t.Fatalf("expected offline-fallback on watermark tile, got code=%d source=%q", rec.Code, rec.Header().Get("X-NU54-Tile-Source"))
		}
		if bytes.Equal(rec.Body.Bytes(), watermarkPNG) {
			t.Fatal("watermark PNG leaked into offline fallback response")
		}
		if _, statErr := os.Stat(filepath.Join(cacheDir, "14", "13972", "6343.png")); !os.IsNotExist(statErr) {
			t.Fatalf("watermark tile polluted disk cache: statErr=%v", statErr)
		}
	})
}
