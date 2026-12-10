package ratelimit

import (
	"testing"
	"time"
)

func TestAllowLimitsAndRefills(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	limiter := New(2, time.Minute)
	limiter.now = func() time.Time { return now }

	if ok, _ := limiter.Allow("ip:one"); !ok {
		t.Fatal("first request was denied")
	}
	if ok, _ := limiter.Allow("ip:one"); !ok {
		t.Fatal("second request was denied")
	}
	ok, retryAfter := limiter.Allow("ip:one")
	if ok {
		t.Fatal("third request was allowed beyond the limit")
	}
	if retryAfter <= 0 {
		t.Fatalf("retryAfter = %v, want positive", retryAfter)
	}

	if ok, _ := limiter.Allow("ip:two"); !ok {
		t.Fatal("an independent key was denied")
	}

	now = now.Add(30 * time.Second)
	if ok, _ := limiter.Allow("ip:one"); !ok {
		t.Fatal("request after partial refill was denied")
	}
}

func TestAllowClampsInvalidConfiguration(t *testing.T) {
	limiter := New(0, 0)
	if ok, _ := limiter.Allow("key"); !ok {
		t.Fatal("clamped limiter denied the first request")
	}
	if ok, _ := limiter.Allow("key"); ok {
		t.Fatal("clamped limiter allowed two requests at limit one")
	}
}

func TestEmptyKeyUsesAnonymousBucket(t *testing.T) {
	limiter := New(1, time.Minute)
	if ok, _ := limiter.Allow(""); !ok {
		t.Fatal("first anonymous request was denied")
	}
	if ok, _ := limiter.Allow(""); ok {
		t.Fatal("second anonymous request was allowed")
	}
}
