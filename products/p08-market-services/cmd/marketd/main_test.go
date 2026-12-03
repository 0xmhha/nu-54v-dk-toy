package main

import (
	"testing"
)

func TestServeRateLimiterFromEnv(t *testing.T) {
	t.Setenv("P08_SERVE_RATE_LIMIT_RPS", "")
	t.Setenv("P08_SERVE_RATE_LIMIT_BURST", "")
	limiter, err := serveRateLimiterFromEnv()
	if err != nil || limiter == nil {
		t.Fatalf("expected default limiter, got %v (%v)", limiter, err)
	}

	t.Setenv("P08_SERVE_RATE_LIMIT_RPS", "5")
	t.Setenv("P08_SERVE_RATE_LIMIT_BURST", "10")
	limiter, err = serveRateLimiterFromEnv()
	if err != nil || limiter == nil {
		t.Fatalf("expected custom limiter, got %v (%v)", limiter, err)
	}

	for _, bad := range []string{"0", "-1", "abc"} {
		t.Setenv("P08_SERVE_RATE_LIMIT_RPS", bad)
		if _, err := serveRateLimiterFromEnv(); err == nil {
			t.Fatalf("expected invalid RPS %q to fail", bad)
		}
	}
	t.Setenv("P08_SERVE_RATE_LIMIT_RPS", "5")
	for _, bad := range []string{"0", "-1", "abc"} {
		t.Setenv("P08_SERVE_RATE_LIMIT_BURST", bad)
		if _, err := serveRateLimiterFromEnv(); err == nil {
			t.Fatalf("expected invalid burst %q to fail", bad)
		}
	}
}
