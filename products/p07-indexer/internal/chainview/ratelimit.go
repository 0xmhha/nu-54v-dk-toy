package chainview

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
	defaultPublicRateLimitRPS   = 30.0
	defaultPublicRateLimitBurst = 60
	defaultRateLimitMaxEntries  = 4096
	rateLimitIdleTTL            = 5 * time.Minute
)

type ipTokenBucket struct {
	tokens     float64
	lastRefill time.Time
	lastSeen   time.Time
}

type ipRateLimiter struct {
	mu         sync.Mutex
	rps        float64
	burst      float64
	maxEntries int
	buckets    map[string]*ipTokenBucket
}

func newIPRateLimiter(rps float64, burst, maxEntries int) *ipRateLimiter {
	if rps <= 0 {
		rps = defaultPublicRateLimitRPS
	}
	if burst <= 0 {
		burst = defaultPublicRateLimitBurst
	}
	if maxEntries <= 0 {
		maxEntries = defaultRateLimitMaxEntries
	}
	return &ipRateLimiter{
		rps:        rps,
		burst:      float64(burst),
		maxEntries: maxEntries,
		buckets:    make(map[string]*ipTokenBucket),
	}
}

func newPublicRateLimiterFromEnv() *ipRateLimiter {
	rps := defaultPublicRateLimitRPS
	if raw := strings.TrimSpace(os.Getenv("P07_PUBLIC_RATE_LIMIT_RPS")); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil && parsed > 0 {
			rps = parsed
		}
	}
	burst := defaultPublicRateLimitBurst
	if raw := strings.TrimSpace(os.Getenv("P07_PUBLIC_RATE_LIMIT_BURST")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			burst = parsed
		}
	}
	return newIPRateLimiter(rps, burst, defaultRateLimitMaxEntries)
}

func (l *ipRateLimiter) allow(ip string, now time.Time) bool {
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
		bucket = &ipTokenBucket{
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

func (l *ipRateLimiter) pruneLocked(now time.Time) {
	cutoff := now.Add(-rateLimitIdleTTL)
	for key, b := range l.buckets {
		if b.lastSeen.Before(cutoff) {
			delete(l.buckets, key)
		}
	}
}

func (l *ipRateLimiter) evictOldestLocked() {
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

func clientIPFromRequest(r *http.Request) string {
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

func (l *ipRateLimiter) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !l.allow(clientIPFromRequest(r), time.Now()) {
			webHeaders(w)
			w.Header().Set("Retry-After", "1")
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (l *ipRateLimiter) wrapFunc(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !l.allow(clientIPFromRequest(r), time.Now()) {
			webHeaders(w)
			w.Header().Set("Retry-After", "1")
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next(w, r)
	}
}
