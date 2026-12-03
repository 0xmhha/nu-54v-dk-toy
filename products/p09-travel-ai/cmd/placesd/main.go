package main

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/0xmhha/nu-54v-dk-toy/products/p09-travel-ai/internal/places"
	"github.com/0xmhha/nu-54v-dk-toy/products/p09-travel-ai/internal/records"
)

const (
	defaultPlacesDevListen   = "127.0.0.1:8098"
	defaultPlacesDevCacheDir = ".tmp-demo-map-cache"
	placesWriteTimeout       = 10 * time.Second
)

var forbiddenPlacesDevEnvVars = []string{
	"P09_DATABASE_URL",
	"P09_PRIVATE_DATABASE_URL",
	"P09_APPROVED_CATALOG_DATABASE_URL",
	"P09_PUBLIC_REVIEW_DATABASE_URL",
	"DATABASE_URL",
	"PGHOST",
	"PGDSN",
}

// DevPlacesConfig configures loopback-only placesd --dev mode.
type DevPlacesConfig struct {
	ListenAddr       string
	CacheDir         string
	PrimaryUpstream  string
	FallbackUpstream string
	Attribution      string
	MinZoom          int
	MaxZoom          int
	HTTPClient       *http.Client
	Now              time.Time
}

// DevPlacesServer wraps the loopback dev placesd HTTP handler and disk cache root lifecycle.
type DevPlacesServer struct {
	Handler   http.Handler
	Catalog   places.Catalog
	cacheRoot *os.Root
}

// Close releases the opened map cache root directory handle.
func (d *DevPlacesServer) Close() {
	if d != nil && d.cacheRoot != nil {
		_ = d.cacheRoot.Close()
		d.cacheRoot = nil
	}
}

func validatePlacesDevConfig(listenAddr string) error {
	for _, key := range forbiddenPlacesDevEnvVars {
		if strings.TrimSpace(os.Getenv(key)) != "" {
			return fmt.Errorf("refusing to start placesd --dev: production database env %s must not be set", key)
		}
	}
	trimmed := strings.TrimSpace(listenAddr)
	if trimmed == "" {
		return errors.New("refusing to start placesd --dev: listen address is required")
	}
	host, port, err := net.SplitHostPort(trimmed)
	if err != nil || strings.TrimSpace(port) == "" {
		return fmt.Errorf("refusing to start placesd --dev: invalid listen address %q", listenAddr)
	}
	if host == "" {
		return fmt.Errorf("refusing to start placesd --dev: non-loopback wildcard bind %q is forbidden", listenAddr)
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("refusing to start placesd --dev: non-loopback bind host %q is forbidden", host)
	}
	return nil
}

// NewDevPlacesServer constructs a fail-closed loopback-only placesd server backed by
// places.SeedDevCatalog and proxied/disk-cached Web Mercator map tiles with offline fallback.
func NewDevPlacesServer(cfg DevPlacesConfig) (*DevPlacesServer, error) {
	if strings.TrimSpace(cfg.ListenAddr) == "" {
		cfg.ListenAddr = defaultPlacesDevListen
	}
	if err := validatePlacesDevConfig(cfg.ListenAddr); err != nil {
		return nil, err
	}
	now := cfg.Now
	if now.IsZero() {
		now = time.Now()
	}
	catalog := places.SeedDevCatalog(now)

	cacheDir := strings.TrimSpace(cfg.CacheDir)
	if cacheDir == "" {
		cacheDir = defaultPlacesDevCacheDir
	}
	if err := os.MkdirAll(cacheDir, 0o750); err != nil {
		return nil, fmt.Errorf("create map cache dir: %w", err)
	}
	cacheRoot, err := os.OpenRoot(cacheDir)
	if err != nil {
		return nil, fmt.Errorf("open map cache dir: %w", err)
	}

	primary := strings.TrimSpace(cfg.PrimaryUpstream)
	fallback := strings.TrimSpace(cfg.FallbackUpstream)
	if strings.EqualFold(primary, "none") || strings.EqualFold(primary, "offline") {
		primary = ""
		fallback = ""
	} else {
		if primary == "" {
			primary = places.DefaultMapPrimaryUpstream
		}
		if fallback == "" {
			if primary == places.DefaultMapPrimaryUpstream {
				fallback = places.DefaultMapFallbackUpstream
			} else {
				fallback = places.DefaultMapPrimaryUpstream
			}
		} else if strings.EqualFold(fallback, "none") || strings.EqualFold(fallback, "offline") {
			fallback = ""
		}
	}

	mux := http.NewServeMux()
	catalog.Register(mux)
	if err := places.RegisterMapProxy(mux, places.MapProxyConfig{
		CacheRoot:             cacheRoot,
		Attribution:           cfg.Attribution,
		MinZoom:               cfg.MinZoom,
		MaxZoom:               cfg.MaxZoom,
		PrimaryUpstream:       primary,
		FallbackUpstream:      fallback,
		HTTPClient:            cfg.HTTPClient,
		EnableOfflineFallback: true,
	}); err != nil {
		_ = cacheRoot.Close()
		return nil, err
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":          true,
			"mode":        "dev",
			"service":     "p09-placesd",
			"placesCount": len(catalog.Places),
			"mapProxy":    primary != "",
		})
	})

	return &DevPlacesServer{
		Handler:   withPlacesDevCORS(mux),
		Catalog:   catalog,
		cacheRoot: cacheRoot,
	}, nil
}

func isAllowedPlacesDevCORSOrigin(origin string) bool {
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") ||
		u.User != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if portStr := u.Port(); portStr != "" {
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1 || port > 65535 {
			return false
		}
	}
	switch strings.ToLower(u.Hostname()) {
	case "localhost", "127.0.0.1", "::1", "10.0.2.2":
		return true
	default:
		return false
	}
}

func withPlacesDevCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		w.Header().Add("Vary", "Origin")
		if isAllowedPlacesDevCORSOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func serveDevPlaces(cfg DevPlacesConfig) error {
	srvDev, err := NewDevPlacesServer(cfg)
	if err != nil {
		return err
	}
	defer srvDev.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	server := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srvDev.Handler,
		ReadHeaderTimeout: 3 * time.Second,
		WriteTimeout:      placesWriteTimeout,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Printf("placesd DEV mode listening on http://%s (places=%d)", cfg.ListenAddr, len(srvDev.Catalog.Places))
		errCh <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutCtx)
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	devMode := flag.Bool("dev", false, "run fail-closed loopback-only dev mode (no Postgres)")
	database := flag.String("database", "", "database URL (defaults to P09_DATABASE_URL)")
	anchor := flag.String("trust-key", "", "approved signing key file, Ed25519 raw public key in hex")
	install := flag.String("install", "", "signed catalog JSON to publish")
	signature := flag.String("signature", "", "64-byte detached Ed25519 signature of the supplied JSON")
	mapDir := flag.String("map-dir", os.Getenv("P09_MAP_DIR"), "approved offline XYZ raster archive directory")
	mapCacheDir := flag.String("map-cache-dir", os.Getenv("P09_MAP_CACHE_DIR"), "disk cache directory for proxied XYZ tiles")
	mapUpstream := flag.String("map-upstream", os.Getenv("P09_MAP_PROXY_UPSTREAM"), "primary external XYZ tile upstream template")
	mapFallbackUpstream := flag.String("map-fallback-upstream", os.Getenv("P09_MAP_FALLBACK_UPSTREAM"), "secondary external XYZ tile upstream template")
	mapAttribution := flag.String("map-attribution", os.Getenv("P09_MAP_ATTRIBUTION"), "visible source and license for map")
	mapMin := flag.Int("map-min-zoom", 0, "first zoom in map archive")
	mapMax := flag.Int("map-max-zoom", 17, "last zoom in map archive")
	addr := flag.String("listen", defaultPlacesDevListen, "HTTP address behind the public HTTPS ingress")
	flag.Parse()

	minSet, maxSet := false, false
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "map-min-zoom":
			minSet = true
		case "map-max-zoom":
			maxSet = true
		}
	})

	if *devMode || strings.TrimSpace(os.Getenv("P09_DEV_MODE")) == "1" {
		cacheDir := strings.TrimSpace(*mapCacheDir)
		if cacheDir == "" {
			cacheDir = strings.TrimSpace(*mapDir)
		}
		devMin, devMax := 0, 0
		if minSet || maxSet {
			devMin, devMax = *mapMin, *mapMax
		}
		return serveDevPlaces(DevPlacesConfig{
			ListenAddr:       strings.TrimSpace(*addr),
			CacheDir:         cacheDir,
			PrimaryUpstream:  strings.TrimSpace(*mapUpstream),
			FallbackUpstream: strings.TrimSpace(*mapFallbackUpstream),
			Attribution:      strings.TrimSpace(*mapAttribution),
			MinZoom:          devMin,
			MaxZoom:          devMax,
		})
	}

	if *database == "" {
		*database = os.Getenv("P09_DATABASE_URL")
	}
	if *database == "" || *anchor == "" {
		return errors.New("use P09_DATABASE_URL and -trust-key")
	}
	raw, err := os.ReadFile(*anchor)
	if err != nil {
		return err
	}
	public, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(public) != ed25519.PublicKeySize {
		return errors.New("invalid approved catalog key")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	store, err := places.Connect(ctx, *database, *install != "")
	if err != nil {
		return err
	}
	defer store.Close()
	if *install != "" {
		raw, err := os.ReadFile(*install)
		if err != nil {
			return err
		}
		sig, err := os.ReadFile(*signature)
		if err != nil {
			return err
		}
		return store.Publish(ctx, ed25519.PublicKey(public), raw, sig, time.Now())
	}
	catalog, err := store.Published(ctx, ed25519.PublicKey(public))
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	catalog.Register(mux)
	if strings.TrimSpace(*mapUpstream) != "" {
		cacheDir := strings.TrimSpace(*mapCacheDir)
		if cacheDir == "" {
			cacheDir = strings.TrimSpace(*mapDir)
		}
		var cacheRoot *os.Root
		if cacheDir != "" {
			if err := os.MkdirAll(cacheDir, 0o750); err != nil {
				return err
			}
			cacheRoot, err = os.OpenRoot(cacheDir)
			if err != nil {
				return err
			}
			defer cacheRoot.Close()
		}
		proxyMin, proxyMax := 0, 0
		if minSet || maxSet {
			proxyMin, proxyMax = *mapMin, *mapMax
		}
		proxyPrimary := strings.TrimSpace(*mapUpstream)
		proxyFallback := strings.TrimSpace(*mapFallbackUpstream)
		if proxyFallback == "" {
			if proxyPrimary == places.DefaultMapPrimaryUpstream {
				proxyFallback = places.DefaultMapFallbackUpstream
			} else {
				proxyFallback = places.DefaultMapPrimaryUpstream
			}
		} else if strings.EqualFold(proxyFallback, "none") || strings.EqualFold(proxyFallback, "offline") {
			proxyFallback = ""
		}
		if err := places.RegisterMapProxy(mux, places.MapProxyConfig{
			CacheRoot:             cacheRoot,
			Attribution:           strings.TrimSpace(*mapAttribution),
			MinZoom:               proxyMin,
			MaxZoom:               proxyMax,
			PrimaryUpstream:       proxyPrimary,
			FallbackUpstream:      proxyFallback,
			EnableOfflineFallback: true,
		}); err != nil {
			return err
		}
	} else if *mapDir != "" {
		root, err := os.OpenRoot(*mapDir)
		if err != nil {
			return err
		}
		defer root.Close()
		if err := places.RegisterMap(mux, root, *mapAttribution, *mapMin, *mapMax); err != nil {
			return err
		}
	}
	if reviewDB := os.Getenv("P09_PUBLIC_REVIEW_DATABASE_URL"); reviewDB != "" {
		key, err := records.LoadKey(os.Getenv("P09_REVIEW_KEY"))
		if err != nil {
			return err
		}
		reader, err := records.OpenReviewReader(ctx, reviewDB, key)
		clear(key)
		if err != nil {
			return err
		}
		defer reader.Close()
		guard, err := reader.RestorePublication(ctx, records.RestorePublicationConfig{
			ControlDSN:      os.Getenv("P09_RECOVERY_DATABASE_URL"),
			ErasureGuardDSN: os.Getenv("P09_LIVE_ERASURE_GUARD_DATABASE_URL"),
			Scope:           os.Getenv("P09_RECOVERY_SCOPE"), Manifest: os.Getenv("P09_RECOVERY_MANIFEST"),
		})
		if err != nil {
			return err
		}
		defer guard.Close()
		reader.RegisterGuarded(mux, guard)
	}
	server := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 3 * time.Second, WriteTimeout: placesWriteTimeout}
	return server.ListenAndServe()
}
