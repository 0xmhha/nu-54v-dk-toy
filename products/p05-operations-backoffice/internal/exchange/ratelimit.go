package exchange

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	defaultQuoteIPBurst        = 20
	defaultQuoteIPPerMinute    = 10
	defaultQuoteBoardBurst     = 10
	defaultQuoteBoardPerMinute = 5
	defaultSubmitIPBurst       = 20
	defaultSubmitIPPerMinute   = 10
	defaultStatusIPBurst       = 60
	defaultStatusIPPerMinute   = 60
	defaultMaxQuotesPerIP      = 20
	defaultMaxQuotesPerBoard   = 5
	rateLimiterMaxEntries      = 4096
)

var (
	ErrRateLimited         = errors.New("exchange: rate limit exceeded")
	ErrTooManyActiveQuotes = errors.New("exchange: too many active unsubmitted quotes")
)

// RateLimitConfig tunes per-IP and per-board token buckets on public /v2/exchange/* routes.
type RateLimitConfig struct {
	QuoteIPBurst        int
	QuoteIPPerMinute    int
	QuoteBoardBurst     int
	QuoteBoardPerMinute int
	SubmitIPBurst       int
	SubmitIPPerMinute   int
	StatusIPBurst       int
	StatusIPPerMinute   int
	MaxActiveQuotesIP   int
}

func (c RateLimitConfig) withDefaults() RateLimitConfig {
	if c.QuoteIPBurst <= 0 {
		c.QuoteIPBurst = defaultQuoteIPBurst
	}
	if c.QuoteIPPerMinute <= 0 {
		c.QuoteIPPerMinute = defaultQuoteIPPerMinute
	}
	if c.QuoteBoardBurst <= 0 {
		c.QuoteBoardBurst = defaultQuoteBoardBurst
	}
	if c.QuoteBoardPerMinute <= 0 {
		c.QuoteBoardPerMinute = defaultQuoteBoardPerMinute
	}
	if c.SubmitIPBurst <= 0 {
		c.SubmitIPBurst = defaultSubmitIPBurst
	}
	if c.SubmitIPPerMinute <= 0 {
		c.SubmitIPPerMinute = defaultSubmitIPPerMinute
	}
	if c.StatusIPBurst <= 0 {
		c.StatusIPBurst = defaultStatusIPBurst
	}
	if c.StatusIPPerMinute <= 0 {
		c.StatusIPPerMinute = defaultStatusIPPerMinute
	}
	if c.MaxActiveQuotesIP <= 0 {
		c.MaxActiveQuotesIP = defaultMaxQuotesPerIP
	}
	return c
}

type bucketEntry struct {
	tokens   float64
	lastSeen time.Time
}

type tokenBucketLimiter struct {
	mu      sync.Mutex
	burst   float64
	perSec  float64
	clock   func() time.Time
	buckets map[string]*bucketEntry
}

func newTokenBucketLimiter(burst, perMinute int, clock func() time.Time) *tokenBucketLimiter {
	if clock == nil {
		clock = time.Now
	}
	return &tokenBucketLimiter{
		burst:   float64(max(1, burst)),
		perSec:  float64(max(1, perMinute)) / 60.0,
		clock:   clock,
		buckets: make(map[string]*bucketEntry),
	}
}

func (l *tokenBucketLimiter) allow(key string) (bool, time.Duration) {
	if l == nil || key == "" {
		return true, 0
	}
	now := l.clock().UTC()
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.buckets) >= rateLimiterMaxEntries {
		idleCutoff := now.Add(-15 * time.Minute)
		for k, e := range l.buckets {
			if e.lastSeen.Before(idleCutoff) {
				delete(l.buckets, k)
			}
		}
		if len(l.buckets) >= rateLimiterMaxEntries {
			// Evict oldest single key to bound memory strictly.
			var oldestKey string
			var oldestTime time.Time
			for k, e := range l.buckets {
				if oldestKey == "" || e.lastSeen.Before(oldestTime) {
					oldestKey = k
					oldestTime = e.lastSeen
				}
			}
			if oldestKey != "" {
				delete(l.buckets, oldestKey)
			}
		}
	}

	e, ok := l.buckets[key]
	if !ok {
		l.buckets[key] = &bucketEntry{tokens: l.burst - 1.0, lastSeen: now}
		return true, 0
	}
	elapsed := now.Sub(e.lastSeen).Seconds()
	if elapsed > 0 {
		e.tokens += elapsed * l.perSec
		if e.tokens > l.burst {
			e.tokens = l.burst
		}
		e.lastSeen = now
	}
	if e.tokens >= 1.0 {
		e.tokens -= 1.0
		return true, 0
	}
	need := (1.0 - e.tokens) / l.perSec
	wait := time.Duration(need * float64(time.Second))
	if wait < time.Second {
		wait = time.Second
	}
	return false, wait
}

type ipActiveQuoteTracker struct {
	mu      sync.Mutex
	maxOpen int
	clock   func() time.Time
	byIP    map[string][]time.Time
}

func newIPActiveQuoteTracker(maxOpen int, clock func() time.Time) *ipActiveQuoteTracker {
	if clock == nil {
		clock = time.Now
	}
	return &ipActiveQuoteTracker{
		maxOpen: max(1, maxOpen),
		clock:   clock,
		byIP:    make(map[string][]time.Time),
	}
}

func (t *ipActiveQuoteTracker) canOpen(ip string) bool {
	if t == nil || ip == "" {
		return true
	}
	now := t.clock().UTC()
	t.mu.Lock()
	defer t.mu.Unlock()
	active := pruneExpiredTimes(t.byIP[ip], now)
	if len(active) == 0 {
		delete(t.byIP, ip)
		return true
	}
	t.byIP[ip] = active
	return len(active) < t.maxOpen
}

func (t *ipActiveQuoteTracker) record(ip string, expiresAt time.Time) {
	if t == nil || ip == "" {
		return
	}
	now := t.clock().UTC()
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.byIP) >= rateLimiterMaxEntries {
		for k, list := range t.byIP {
			kept := pruneExpiredTimes(list, now)
			if len(kept) == 0 {
				delete(t.byIP, k)
			} else {
				t.byIP[k] = kept
			}
		}
	}
	active := pruneExpiredTimes(t.byIP[ip], now)
	t.byIP[ip] = append(active, expiresAt.UTC())
}

func pruneExpiredTimes(items []time.Time, now time.Time) []time.Time {
	if len(items) == 0 {
		return nil
	}
	out := items[:0]
	for _, ts := range items {
		if ts.After(now) {
			out = append(out, ts)
		}
	}
	return out
}

// exchangeClientIP extracts a canonical client address key from r.RemoteAddr
// without trusting spoofable X-Forwarded-For headers. IPv6 addresses are grouped by /64.
func exchangeClientIP(r *http.Request) string {
	remote := strings.TrimSpace(r.RemoteAddr)
	if remote == "" {
		return "unknown"
	}
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is4() {
		return addr.String()
	}
	pfx, _ := addr.Prefix(64)
	return pfx.String()
}
