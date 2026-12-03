package places

import (
	"bytes"
	"container/list"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultMapPrimaryUpstream serves genuine OpenStreetMap street tiles (no API key required).
	DefaultMapPrimaryUpstream = "https://tile.openstreetmap.org/{z}/{x}/{y}.png"
	// DefaultMapFallbackUpstream serves OpenStreetMap Humanitarian tiles when primary upstream fails.
	DefaultMapFallbackUpstream = "https://tile.openstreetmap.fr/hot/{z}/{x}/{y}.png"
	// DefaultMapAttribution is the visible license attribution required by OpenStreetMap.
	DefaultMapAttribution = "© OpenStreetMap contributors"
	// DefaultMapUserAgent identifies NU-54 placesd per OSM Tile Usage Policy.
	DefaultMapUserAgent = "NU54-Travel-Placesd/1.0 (+https://nu54.local; demo)"

	defaultMapUpstreamTimeout     = 3500 * time.Millisecond
	defaultMaxCacheBytes          = int64(256 << 20) // 256 MiB
	defaultMaxCacheFiles          = 8192
	defaultMaxOutboundConcurrency = 8
	defaultMissRateLimitPerMin    = 120
	maxTrackedIPRateEntries       = 4096
	offlineTileCacheCap           = 256
	minTileSizeBytes              = 8
	maxTileSizeBytes              = 1 << 20 // 1 MiB
	tileDimensionPx               = 256
)

// MapProxyConfig configures server-proxied, disk-cached Web Mercator PNG tiles
// with single-flight deduplication, bounded LRU disk cache, outbound concurrency limits,
// per-IP cache-miss rate limiting, and deterministic stylized offline fallback.
type MapProxyConfig struct {
	CacheRoot              *os.Root
	Attribution            string
	MinZoom                int
	MaxZoom                int
	PrimaryUpstream        string
	FallbackUpstream       string
	HTTPClient             *http.Client
	EnableOfflineFallback  bool
	UserAgent              string
	MaxCacheBytes          int64
	MaxCacheFiles          int
	MaxOutboundConcurrency int
	MissRateLimitPerMin    int
	Clock                  func() time.Time
}

// RegisterMap serves an operator-approved, pre-rendered Web Mercator raster archive.
func RegisterMap(mux *http.ServeMux, root *os.Root, attribution string, minZoom, maxZoom int) error {
	if root == nil || strings.TrimSpace(attribution) == "" || len(attribution) > 200 ||
		minZoom < 0 || maxZoom > 19 || maxZoom < minZoom {
		return errors.New("invalid public map configuration")
	}
	cache := func(w http.ResponseWriter) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
	mux.HandleFunc("GET /v1/map", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		cache(w)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"minZoom": minZoom, "maxZoom": maxZoom, "attribution": attribution})
	})
	mux.HandleFunc("GET /v1/map/{z}/{x}/{tile}", func(w http.ResponseWriter, r *http.Request) {
		z, errZ := strconv.Atoi(r.PathValue("z"))
		x, errX := strconv.Atoi(r.PathValue("x"))
		y, errY := strconv.Atoi(strings.TrimSuffix(r.PathValue("tile"), ".png"))
		if errZ != nil || errX != nil || errY != nil || z < minZoom || z > maxZoom ||
			x < 0 || y < 0 || x >= 1<<z || y >= 1<<z || r.URL.RawQuery != "" ||
			r.PathValue("tile") != strconv.Itoa(y)+".png" {
			http.NotFound(w, r)
			return
		}
		f, err := root.Open(fmt.Sprintf("%d/%d/%d.png", z, x, y))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		stat, err := f.Stat()
		if err != nil || !stat.Mode().IsRegular() || stat.Size() < minTileSizeBytes || stat.Size() > maxTileSizeBytes {
			http.NotFound(w, r)
			return
		}
		info, err := png.DecodeConfig(f)
		if err != nil || info.Width != tileDimensionPx || info.Height != tileDimensionPx {
			http.NotFound(w, r)
			return
		}
		if _, err := f.Seek(0, 0); err != nil {
			http.NotFound(w, r)
			return
		}
		cache(w)
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, stat.Name(), stat.ModTime(), f)
	})
	return nil
}

type tileFetchResult struct {
	data   []byte
	source string // "cache" | "upstream" | "offline-fallback"
	err    error
}

type tileFlight struct {
	done chan struct{}
	res  tileFetchResult
}

type tileCacheEntry struct {
	relPath string
	size    int64
	lastUse time.Time
	seq     uint64
}

type offlineTileEntry struct {
	key  string
	data []byte
}

type offlineTileLRUCache struct {
	mu      sync.Mutex
	cap     int
	order   *list.List
	entries map[string]*list.Element
}

func newOfflineTileLRUCache(capacity int) *offlineTileLRUCache {
	if capacity <= 0 {
		capacity = offlineTileCacheCap
	}
	return &offlineTileLRUCache{
		cap:     capacity,
		order:   list.New(),
		entries: make(map[string]*list.Element, capacity),
	}
}

func (c *offlineTileLRUCache) getOrRender(z, x, y int) []byte {
	key := fmt.Sprintf("%d/%d/%d", z, x, y)
	c.mu.Lock()
	if elem, ok := c.entries[key]; ok {
		c.order.MoveToFront(elem)
		data := elem.Value.(offlineTileEntry).data
		c.mu.Unlock()
		return data
	}
	c.mu.Unlock()

	rendered := renderOfflineTilePNG(z, x, y)

	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.entries[key]; ok {
		c.order.MoveToFront(elem)
		return elem.Value.(offlineTileEntry).data
	}
	elem := c.order.PushFront(offlineTileEntry{key: key, data: rendered})
	c.entries[key] = elem
	for c.order.Len() > c.cap {
		back := c.order.Back()
		if back == nil {
			break
		}
		c.order.Remove(back)
		delete(c.entries, back.Value.(offlineTileEntry).key)
	}
	return rendered
}

type mapTileProxy struct {
	cacheRoot             *os.Root
	attribution           string
	minZoom               int
	maxZoom               int
	primaryUpstream       string
	fallbackUpstream      string
	client                *http.Client
	enableOfflineFallback bool
	userAgent             string
	clock                 func() time.Time

	mu      sync.Mutex
	flights map[string]*tileFlight

	cacheMu         sync.Mutex
	maxCacheBytes   int64
	maxCacheFiles   int
	totalCacheBytes int64
	totalCacheFiles int
	cacheSeq        uint64
	cacheEntries    map[string]*tileCacheEntry

	outboundSem chan struct{}

	rateMu              sync.Mutex
	missRateLimitPerMin int
	ipMissHistory       map[string][]time.Time

	offlineCache *offlineTileLRUCache
}

// RegisterMapProxy mounts GET /v1/map and GET /v1/map/{z}/{x}/{tile} backed by
// validated disk caching, single-flight external tile proxying, and deterministic
// stylized offline PNG fallback so mobile clients never lose the map on bad Wi-Fi.
func RegisterMapProxy(mux *http.ServeMux, cfg MapProxyConfig) error {
	primary := strings.TrimSpace(cfg.PrimaryUpstream)
	fallback := strings.TrimSpace(cfg.FallbackUpstream)
	if cfg.CacheRoot == nil && primary == "" && fallback == "" && !cfg.EnableOfflineFallback {
		return errors.New("invalid public map configuration")
	}
	if primary != "" {
		if err := validateTileUpstreamTemplate(primary); err != nil {
			return err
		}
	}
	if fallback != "" {
		if err := validateTileUpstreamTemplate(fallback); err != nil {
			return err
		}
	}

	attribution := strings.TrimSpace(cfg.Attribution)
	if attribution == "" && (primary != "" || fallback != "" || cfg.EnableOfflineFallback) {
		attribution = DefaultMapAttribution
	}
	if attribution == "" || len(attribution) > 200 {
		return errors.New("invalid public map attribution")
	}

	minZoom, maxZoom := cfg.MinZoom, cfg.MaxZoom
	if minZoom == 0 && maxZoom == 0 {
		minZoom = 6
		maxZoom = 18
	}
	if minZoom < 0 || maxZoom > 19 || maxZoom < minZoom {
		return errors.New("invalid public map zoom range")
	}

	userAgent := strings.TrimSpace(cfg.UserAgent)
	if userAgent == "" {
		userAgent = DefaultMapUserAgent
	}

	var client *http.Client
	if cfg.HTTPClient != nil {
		cloned := *cfg.HTTPClient
		if cloned.Timeout <= 0 {
			cloned.Timeout = defaultMapUpstreamTimeout
		}
		cloned.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
		client = &cloned
	} else {
		client = &http.Client{
			Timeout: defaultMapUpstreamTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}

	maxCacheBytes := cfg.MaxCacheBytes
	if maxCacheBytes <= 0 {
		maxCacheBytes = defaultMaxCacheBytes
	}
	maxCacheFiles := cfg.MaxCacheFiles
	if maxCacheFiles <= 0 {
		maxCacheFiles = defaultMaxCacheFiles
	}
	maxConcurrency := cfg.MaxOutboundConcurrency
	if maxConcurrency <= 0 {
		maxConcurrency = defaultMaxOutboundConcurrency
	}
	missLimit := cfg.MissRateLimitPerMin
	if missLimit <= 0 {
		missLimit = defaultMissRateLimitPerMin
	}
	clock := cfg.Clock
	if clock == nil {
		clock = time.Now
	}

	proxy := &mapTileProxy{
		cacheRoot:             cfg.CacheRoot,
		attribution:           attribution,
		minZoom:               minZoom,
		maxZoom:               maxZoom,
		primaryUpstream:       primary,
		fallbackUpstream:      fallback,
		client:                client,
		enableOfflineFallback: cfg.EnableOfflineFallback,
		userAgent:             userAgent,
		clock:                 clock,
		flights:               make(map[string]*tileFlight),
		maxCacheBytes:         maxCacheBytes,
		maxCacheFiles:         maxCacheFiles,
		cacheEntries:          make(map[string]*tileCacheEntry),
		outboundSem:           make(chan struct{}, maxConcurrency),
		missRateLimitPerMin:   missLimit,
		ipMissHistory:         make(map[string][]time.Time),
		offlineCache:          newOfflineTileLRUCache(offlineTileCacheCap),
	}
	proxy.initDiskCacheIndex()

	mux.HandleFunc("GET /v1/map", proxy.handleMeta)
	mux.HandleFunc("GET /v1/map/{z}/{x}/{tile}", proxy.handleTile)
	return nil
}

func validateTileUpstreamTemplate(tmpl string) error {
	if !strings.Contains(tmpl, "{z}") || !strings.Contains(tmpl, "{x}") || !strings.Contains(tmpl, "{y}") {
		return errors.New("map upstream template must include {z}, {x}, and {y}")
	}
	sample := expandTileTemplate(tmpl, 1, 0, 0)
	parsed, err := url.Parse(sample)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" {
		return errors.New("invalid map upstream URL")
	}
	switch parsed.Scheme {
	case "https":
		return nil
	case "http":
		if isLoopbackHostname(parsed.Hostname()) {
			return nil
		}
		return errors.New("non-loopback map upstream requires https")
	default:
		return errors.New("unsupported map upstream scheme")
	}
}

func isLoopbackHostname(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func expandTileTemplate(tmpl string, z, x, y int) string {
	r := strings.NewReplacer(
		"{z}", strconv.Itoa(z),
		"{x}", strconv.Itoa(x),
		"{y}", strconv.Itoa(y),
	)
	return r.Replace(tmpl)
}

func (p *mapTileProxy) handleMeta(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"minZoom":     p.minZoom,
		"maxZoom":     p.maxZoom,
		"attribution": p.attribution,
	})
}

func (p *mapTileProxy) handleTile(w http.ResponseWriter, r *http.Request) {
	z, errZ := strconv.Atoi(r.PathValue("z"))
	x, errX := strconv.Atoi(r.PathValue("x"))
	tileParam := r.PathValue("tile")
	y, errY := strconv.Atoi(strings.TrimSuffix(tileParam, ".png"))
	if errZ != nil || errX != nil || errY != nil || z < p.minZoom || z > p.maxZoom ||
		x < 0 || y < 0 || x >= 1<<z || y >= 1<<z || r.URL.RawQuery != "" ||
		tileParam != strconv.Itoa(y)+".png" {
		http.NotFound(w, r)
		return
	}

	// Fast path: disk cache hit validated as 256x256 PNG.
	if data, modTime, ok := p.readCachedTile(z, x, y); ok {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-NU54-Tile-Source", "cache")
		http.ServeContent(w, r, tileParam, modTime, bytes.NewReader(data))
		return
	}

	// No upstream configured: serve offline fallback if enabled, else 404.
	if p.primaryUpstream == "" && p.fallbackUpstream == "" {
		if p.enableOfflineFallback {
			writeTileBytes(w, p.offlineCache.getOrRender(z, x, y), "offline-fallback", "public, max-age=30")
			return
		}
		http.NotFound(w, r)
		return
	}

	// Enforce per-IP rate limit on cache-miss upstream fetches.
	if !p.allowCacheMiss(clientIPFromRequest(r)) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "map tile rate limit exceeded", http.StatusTooManyRequests)
		return
	}

	// Cache miss: deduplicate concurrent fetches for the same tile via single-flight.
	res := p.fetchSingleFlight(r.Context(), z, x, y)
	if res.err != nil {
		http.NotFound(w, r)
		return
	}
	cacheHeader := "public, max-age=86400"
	if res.source == "offline-fallback" {
		cacheHeader = "public, max-age=30"
	}
	writeTileBytes(w, res.data, res.source, cacheHeader)
}

func writeTileBytes(w http.ResponseWriter, data []byte, source, cacheControl string) {
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-NU54-Tile-Source", source)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (p *mapTileProxy) fetchSingleFlight(reqCtx context.Context, z, x, y int) tileFetchResult {
	key := fmt.Sprintf("%d/%d/%d", z, x, y)

	p.mu.Lock()
	if flight, exists := p.flights[key]; exists {
		p.mu.Unlock()
		select {
		case <-flight.done:
			return flight.res
		case <-reqCtx.Done():
			return tileFetchResult{err: reqCtx.Err()}
		}
	}
	flight := &tileFlight{done: make(chan struct{})}
	p.flights[key] = flight
	p.mu.Unlock()

	defer func() {
		p.mu.Lock()
		delete(p.flights, key)
		close(flight.done)
		p.mu.Unlock()
	}()

	// Re-check disk cache inside leader in case a prior flight just finished.
	if data, _, ok := p.readCachedTile(z, x, y); ok {
		flight.res = tileFetchResult{data: data, source: "cache"}
		return flight.res
	}

	// Use a bounded independent context so one follower canceling never aborts other waiters.
	budget := p.client.Timeout*2 + 500*time.Millisecond
	if budget < 4*time.Second {
		budget = 4 * time.Second
	}
	fetchCtx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()

	var pngBytes []byte
	var err error
	if p.primaryUpstream != "" {
		pngBytes, err = p.fetchUpstreamTile(fetchCtx, expandTileTemplate(p.primaryUpstream, z, x, y))
	} else {
		err = errors.New("primary upstream unconfigured")
	}
	if err != nil && p.fallbackUpstream != "" {
		pngBytes, err = p.fetchUpstreamTile(fetchCtx, expandTileTemplate(p.fallbackUpstream, z, x, y))
	}

	if err == nil {
		if p.cacheRoot != nil {
			_ = p.writeCachedTile(z, x, y, pngBytes)
		}
		flight.res = tileFetchResult{data: pngBytes, source: "upstream"}
		return flight.res
	}

	if p.enableOfflineFallback {
		// Deliberately do NOT write offline placeholder tiles into disk cache so future
		// online requests upgrade seamlessly when connectivity returns.
		flight.res = tileFetchResult{
			data:   p.offlineCache.getOrRender(z, x, y),
			source: "offline-fallback",
		}
		return flight.res
	}

	flight.res = tileFetchResult{err: err}
	return flight.res
}

func (p *mapTileProxy) fetchUpstreamTile(ctx context.Context, targetURL string) ([]byte, error) {
	select {
	case p.outboundSem <- struct{}{}:
		defer func() { <-p.outboundSem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	reqCtx, cancel := context.WithTimeout(ctx, p.client.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	// Privacy & OSM Tile Usage Policy compliance: set app User-Agent and Accept only;
	// zero cookies, zero X-Forwarded-For, zero auth tokens.
	req.Header.Set("User-Agent", p.userAgent)
	req.Header.Set("Accept", "image/png")

	res, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upstream tile status %d", res.StatusCode)
	}
	if isWatermarkTileETag(res.Header.Get("ETag")) {
		return nil, errors.New("upstream returned watermark placeholder tile")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxTileSizeBytes+1))
	if err != nil {
		return nil, err
	}
	if !isValidPNG256(data) {
		return nil, errors.New("upstream returned invalid 256x256 PNG")
	}
	return data, nil
}

func isWatermarkTileETag(rawETag string) bool {
	etag := strings.TrimSpace(rawETag)
	if etag == "" {
		return false
	}
	etag = strings.TrimPrefix(etag, "W/")
	etag = strings.TrimPrefix(etag, "w/")
	etag = strings.Trim(etag, "\"")
	return strings.HasPrefix(strings.ToLower(etag), "wm-")
}

func isValidPNG256(data []byte) bool {
	if len(data) < minTileSizeBytes || len(data) > maxTileSizeBytes {
		return false
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	return err == nil && cfg.Width == tileDimensionPx && cfg.Height == tileDimensionPx
}

func (p *mapTileProxy) readCachedTile(z, x, y int) ([]byte, time.Time, bool) {
	if p.cacheRoot == nil {
		return nil, time.Time{}, false
	}
	relPath := fmt.Sprintf("%d/%d/%d.png", z, x, y)
	f, err := p.cacheRoot.Open(relPath)
	if err != nil {
		return nil, time.Time{}, false
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() < minTileSizeBytes || stat.Size() > maxTileSizeBytes {
		return nil, time.Time{}, false
	}
	data, err := io.ReadAll(io.LimitReader(f, maxTileSizeBytes+1))
	if err != nil || !isValidPNG256(data) {
		return nil, time.Time{}, false
	}
	p.touchCacheEntry(relPath, int64(len(data)), stat.ModTime())
	return data, stat.ModTime(), true
}

func (p *mapTileProxy) writeCachedTile(z, x, y int, data []byte) error {
	if p.cacheRoot == nil || !isValidPNG256(data) {
		return errors.New("cache unavailable or invalid PNG")
	}
	if p.maxCacheBytes > 0 && int64(len(data)) > p.maxCacheBytes {
		return errors.New("tile exceeds max cache size")
	}
	dir := fmt.Sprintf("%d/%d", z, x)
	if err := p.cacheRoot.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	var suffix [6]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	tmpPath := fmt.Sprintf("%s/.tmp-%d-%s.png", dir, y, hex.EncodeToString(suffix[:]))
	finalPath := fmt.Sprintf("%s/%d.png", dir, y)

	f, err := p.cacheRoot.OpenFile(tmpPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = p.cacheRoot.Remove(tmpPath)
		}
	}()

	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := p.cacheRoot.Rename(tmpPath, finalPath); err != nil {
		return err
	}
	cleanup = false
	p.recordCacheWrite(finalPath, int64(len(data)))
	return nil
}

func clientIPFromRequest(r *http.Request) string {
	raw := strings.TrimSpace(r.RemoteAddr)
	if raw == "" {
		return "unknown"
	}
	if host, _, err := net.SplitHostPort(raw); err == nil && host != "" {
		raw = host
	}
	if ip := net.ParseIP(raw); ip != nil {
		return ip.String()
	}
	return raw
}

func (p *mapTileProxy) allowCacheMiss(clientIP string) bool {
	if p.missRateLimitPerMin <= 0 {
		return true
	}
	now := p.clock()
	cutoff := now.Add(-1 * time.Minute)

	p.rateMu.Lock()
	defer p.rateMu.Unlock()

	if len(p.ipMissHistory) >= maxTrackedIPRateEntries {
		for ip, stamps := range p.ipMissHistory {
			kept := stamps[:0]
			for _, ts := range stamps {
				if ts.After(cutoff) {
					kept = append(kept, ts)
				}
			}
			if len(kept) == 0 {
				delete(p.ipMissHistory, ip)
			} else {
				p.ipMissHistory[ip] = kept
			}
		}
	}

	stamps := p.ipMissHistory[clientIP]
	kept := stamps[:0]
	for _, ts := range stamps {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= p.missRateLimitPerMin {
		p.ipMissHistory[clientIP] = kept
		return false
	}
	kept = append(kept, now)
	p.ipMissHistory[clientIP] = kept
	return true
}

func (p *mapTileProxy) initDiskCacheIndex() {
	if p.cacheRoot == nil {
		return
	}
	rootFS := p.cacheRoot.FS()
	p.cacheMu.Lock()
	defer p.cacheMu.Unlock()

	_ = fs.WalkDir(rootFS, ".", func(rel string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(rel, ".png") || strings.HasPrefix(filepath.Base(rel), ".tmp-") {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		p.cacheSeq++
		p.cacheEntries[rel] = &tileCacheEntry{
			relPath: rel,
			size:    info.Size(),
			lastUse: info.ModTime(),
			seq:     p.cacheSeq,
		}
		p.totalCacheBytes += info.Size()
		p.totalCacheFiles++
		return nil
	})
	p.evictOverflowLocked("")
}

func (p *mapTileProxy) touchCacheEntry(relPath string, size int64, modTime time.Time) {
	p.cacheMu.Lock()
	defer p.cacheMu.Unlock()

	now := p.clock()
	if now.IsZero() {
		now = modTime
	}
	p.cacheSeq++
	if existing, ok := p.cacheEntries[relPath]; ok {
		p.totalCacheBytes += size - existing.size
		existing.size = size
		existing.lastUse = now
		existing.seq = p.cacheSeq
		return
	}
	p.cacheEntries[relPath] = &tileCacheEntry{
		relPath: relPath,
		size:    size,
		lastUse: now,
		seq:     p.cacheSeq,
	}
	p.totalCacheBytes += size
	p.totalCacheFiles++
}

func (p *mapTileProxy) recordCacheWrite(relPath string, size int64) {
	p.cacheMu.Lock()
	defer p.cacheMu.Unlock()

	now := p.clock()
	p.cacheSeq++
	if existing, ok := p.cacheEntries[relPath]; ok {
		p.totalCacheBytes += size - existing.size
		existing.size = size
		existing.lastUse = now
		existing.seq = p.cacheSeq
	} else {
		p.cacheEntries[relPath] = &tileCacheEntry{
			relPath: relPath,
			size:    size,
			lastUse: now,
			seq:     p.cacheSeq,
		}
		p.totalCacheBytes += size
		p.totalCacheFiles++
	}
	p.evictOverflowLocked(relPath)
}

func (p *mapTileProxy) evictOverflowLocked(preservePath string) {
	for (p.maxCacheBytes > 0 && p.totalCacheBytes > p.maxCacheBytes) ||
		(p.maxCacheFiles > 0 && p.totalCacheFiles > p.maxCacheFiles) {
		var oldest *tileCacheEntry
		for _, entry := range p.cacheEntries {
			if entry.relPath == preservePath && len(p.cacheEntries) > 1 {
				continue
			}
			if oldest == nil ||
				entry.lastUse.Before(oldest.lastUse) ||
				(entry.lastUse.Equal(oldest.lastUse) && entry.seq < oldest.seq) {
				oldest = entry
			}
		}
		if oldest == nil {
			break
		}
		_ = p.cacheRoot.Remove(oldest.relPath)
		delete(p.cacheEntries, oldest.relPath)
		p.totalCacheBytes -= oldest.size
		if p.totalCacheBytes < 0 {
			p.totalCacheBytes = 0
		}
		p.totalCacheFiles--
		if p.totalCacheFiles < 0 {
			p.totalCacheFiles = 0
		}
	}
}

// renderOfflineTilePNG synthesizes a deterministic, stylized 256x256 PNG map tile
// using soft cream land (#F4F1EA), river/ocean tint (#DCEBF5), subtle 1px street grid (#E2DDD3),
// and crisp tile border tick (#CBD5E1) so mobile maps stay legible even when completely offline.
func renderOfflineTilePNG(z, x, y int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, tileDimensionPx, tileDimensionPx))

	land := color.RGBA{R: 0xF4, G: 0xF1, B: 0xEA, A: 0xFF}
	water := color.RGBA{R: 0xDC, G: 0xEB, B: 0xF5, A: 0xFF}
	minorRoad := color.RGBA{R: 0xE2, G: 0xDD, B: 0xD3, A: 0xFF}
	majorRoad := color.RGBA{R: 0xD6, G: 0xCF, B: 0xC2, A: 0xFF}
	borderTick := color.RGBA{R: 0xCB, G: 0xD5, B: 0xE1, A: 0xFF}

	// Deterministic subtle water ribbon orientation derived from tile coordinates.
	showWaterBand := (x+y+z)%5 == 0
	waterOffset := ((x * 37) + (y * 19) + (z * 11)) % 180

	for py := 0; py < tileDimensionPx; py++ {
		for px := 0; px < tileDimensionPx; px++ {
			c := land
			if showWaterBand {
				diag := px + py/2
				if diag >= waterOffset && diag < waterOffset+28 {
					c = water
				}
			}
			if px%32 == 0 || py%32 == 0 {
				c = minorRoad
			}
			if px == 128 || py == 128 {
				c = majorRoad
			}
			if px == 0 || py == 0 {
				c = borderTick
			}
			img.SetRGBA(px, py, c)
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
