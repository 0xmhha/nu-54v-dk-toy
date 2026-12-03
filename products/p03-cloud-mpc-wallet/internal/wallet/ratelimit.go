package wallet

import (
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultWalletRateLimitRPS   = 60.0
	defaultWalletRateLimitBurst = 120
	walletRateLimitMaxEntries   = 4096
	walletRateLimitIdleTTL      = 5 * time.Minute
)

type walletIPBucket struct {
	tokens     float64
	lastRefill time.Time
	lastSeen   time.Time
}

type walletIPRateLimiter struct {
	mu         sync.Mutex
	rps        float64
	burst      float64
	maxEntries int
	buckets    map[string]*walletIPBucket
}

func newWalletIPRateLimiter(rps float64, burst, maxEntries int) *walletIPRateLimiter {
	if rps <= 0 {
		rps = defaultWalletRateLimitRPS
	}
	if burst <= 0 {
		burst = defaultWalletRateLimitBurst
	}
	if maxEntries <= 0 {
		maxEntries = walletRateLimitMaxEntries
	}
	return &walletIPRateLimiter{
		rps:        rps,
		burst:      float64(burst),
		maxEntries: maxEntries,
		buckets:    make(map[string]*walletIPBucket),
	}
}

func resolveWalletRateLimiter(explicitRPS float64, explicitBurst int) *walletIPRateLimiter {
	rps := explicitRPS
	if rps <= 0 {
		rps = defaultWalletRateLimitRPS
		if raw := strings.TrimSpace(os.Getenv("P03_API_RATE_LIMIT_RPS")); raw != "" {
			if parsed, err := strconv.ParseFloat(raw, 64); err == nil && parsed > 0 {
				rps = parsed
			}
		}
	}
	burst := explicitBurst
	if burst <= 0 {
		burst = defaultWalletRateLimitBurst
		if raw := strings.TrimSpace(os.Getenv("P03_API_RATE_LIMIT_BURST")); raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
				burst = parsed
			}
		}
	}
	return newWalletIPRateLimiter(rps, burst, walletRateLimitMaxEntries)
}

func (l *walletIPRateLimiter) allow(ip string, now time.Time) bool {
	if l == nil {
		return true
	}
	if ip == "" {
		ip = "unknown"
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	bucket, ok := l.buckets[ip]
	if !ok {
		if len(l.buckets) >= 1024 {
			l.pruneLocked(now)
		}
		if len(l.buckets) >= l.maxEntries {
			l.evictOldestLocked()
		}
		bucket = &walletIPBucket{
			tokens:     l.burst,
			lastRefill: now,
			lastSeen:   now,
		}
		l.buckets[ip] = bucket
	} else {
		elapsed := now.Sub(bucket.lastRefill).Seconds()
		if elapsed > 0 {
			bucket.tokens += elapsed * l.rps
			if bucket.tokens > l.burst {
				bucket.tokens = l.burst
			}
		}
		bucket.lastRefill = now
		bucket.lastSeen = now
	}
	if bucket.tokens < 1.0 {
		return false
	}
	bucket.tokens -= 1.0
	return true
}

func (l *walletIPRateLimiter) pruneLocked(now time.Time) {
	cutoff := now.Add(-walletRateLimitIdleTTL)
	for key, b := range l.buckets {
		if b.lastSeen.Before(cutoff) {
			delete(l.buckets, key)
		}
	}
}

func (l *walletIPRateLimiter) evictOldestLocked() {
	var oldestKey string
	var oldestTime time.Time
	first := true
	for key, b := range l.buckets {
		if first || b.lastSeen.Before(oldestTime) {
			oldestKey = key
			oldestTime = b.lastSeen
			first = false
		}
	}
	if !first {
		delete(l.buckets, oldestKey)
	}
}

func walletClientIP(r *http.Request) string {
	if r == nil {
		return "unknown"
	}
	raw := strings.TrimSpace(r.RemoteAddr)
	if raw == "" {
		return "unknown"
	}
	if host, _, err := net.SplitHostPort(raw); err == nil && host != "" {
		return host
	}
	return raw
}

func (l *walletIPRateLimiter) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !l.allow(walletClientIP(r), time.Now()) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Retry-After", "1")
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
