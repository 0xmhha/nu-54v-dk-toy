package market

import (
	"fmt"
	"math"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	DefaultServeRateLimitRPS   float64 = 20
	DefaultServeRateLimitBurst int     = 40
	MinServeAuthTokenLen       int     = 24
	defaultLimiterMaxEntries   int     = 10_000
	defaultLimiterStaleAfter           = 10 * time.Minute
)

type ipBucket struct {
	tokens   float64
	lastSeen time.Time
}

// IPRateLimiter implements a memory-bounded per-IP token-bucket rate limiter.
type IPRateLimiter struct {
	mu         sync.Mutex
	rps        float64
	burst      float64
	buckets    map[string]*ipBucket
	now        func() time.Time
	maxEntries int
	staleAfter time.Duration
}

// NewIPRateLimiter constructs a per-IP token-bucket limiter with rps refill rate and burst capacity.
func NewIPRateLimiter(rps float64, burst int) *IPRateLimiter {
	return newIPRateLimiterWithClock(rps, burst, time.Now)
}

func newIPRateLimiterWithClock(rps float64, burst int, now func() time.Time) *IPRateLimiter {
	if rps <= 0 {
		rps = DefaultServeRateLimitRPS
	}
	if burst <= 0 {
		burst = DefaultServeRateLimitBurst
	}
	if now == nil {
		now = time.Now
	}
	return &IPRateLimiter{
		rps:        rps,
		burst:      float64(burst),
		buckets:    make(map[string]*ipBucket),
		now:        now,
		maxEntries: defaultLimiterMaxEntries,
		staleAfter: defaultLimiterStaleAfter,
	}
}

// Allow consumes one token for ip if available and returns whether the request is permitted.
func (l *IPRateLimiter) Allow(ip string) bool {
	if ip == "" {
		ip = "unknown"
	}
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	bucket, ok := l.buckets[ip]
	if !ok {
		if len(l.buckets) >= l.maxEntries {
			l.evictLocked(now)
		}
		bucket = &ipBucket{
			tokens:   l.burst,
			lastSeen: now,
		}
		l.buckets[ip] = bucket
	} else {
		elapsed := now.Sub(bucket.lastSeen).Seconds()
		if elapsed > 0 {
			bucket.tokens = min(l.burst, bucket.tokens+elapsed*l.rps)
		}
		bucket.lastSeen = now
	}
	if bucket.tokens < 1.0 {
		return false
	}
	bucket.tokens -= 1.0
	return true
}

func (l *IPRateLimiter) evictLocked(now time.Time) {
	for k, b := range l.buckets {
		if now.Sub(b.lastSeen) > l.staleAfter {
			delete(l.buckets, k)
		}
	}
	for len(l.buckets) >= l.maxEntries {
		var oldestKey string
		var oldestTime time.Time
		first := true
		for k, b := range l.buckets {
			if first || b.lastSeen.Before(oldestTime) {
				oldestKey = k
				oldestTime = b.lastSeen
				first = false
			}
		}
		if oldestKey == "" {
			break
		}
		delete(l.buckets, oldestKey)
	}
}

// RetryAfterSeconds returns a positive Retry-After header value in seconds.
func (l *IPRateLimiter) RetryAfterSeconds() int {
	if l.rps <= 0 {
		return 1
	}
	secs := int(math.Ceil(1.0 / l.rps))
	if secs < 1 {
		return 1
	}
	return secs
}

// ValidateServeAuthToken verifies that an optional P08_SERVE_AUTH_TOKEN meets the minimum length.
func ValidateServeAuthToken(token string) error {
	if token == "" {
		return nil
	}
	if len(token) < MinServeAuthTokenLen {
		return fmt.Errorf("P08_SERVE_AUTH_TOKEN must be at least %d characters", MinServeAuthTokenLen)
	}
	return nil
}

func clientIP(r *http.Request) string {
	addr := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(addr); err == nil && host != "" {
		return host
	}
	if addr != "" {
		return addr
	}
	return "unknown"
}
