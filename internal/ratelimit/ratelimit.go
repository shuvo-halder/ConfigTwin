// Package ratelimit provides a small, process-local token-bucket limiter for
// unauthenticated endpoints. It deliberately avoids external dependencies and
// uses only in-memory state.
package ratelimit

import (
	"sync"
	"time"
)

const (
	// DefaultLimit is the default number of requests allowed per window.
	DefaultLimit = 10
	// MinLimit and MaxLimit bound configurable limits.
	MinLimit = 1
	MaxLimit = 1000
	// Window is the refill window for the default configuration.
	Window = time.Minute

	pruneEvery = 1024
)

// Limiter is a concurrency-safe token bucket keyed by an opaque string. Keys
// idle for ten windows are pruned opportunistically to bound memory.
type Limiter struct {
	mu      sync.Mutex
	rate    float64
	burst   float64
	window  time.Duration
	now     func() time.Time
	buckets map[string]*bucket
	calls   uint64
}

type bucket struct {
	tokens float64
	last   time.Time
}

// New returns a limiter that allows limit requests per window. Invalid values
// are clamped to the nearest supported bound so callers cannot disable limits
// accidentally.
func New(limit int, window time.Duration) *Limiter {
	if limit < MinLimit {
		limit = MinLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	if window <= 0 {
		window = Window
	}

	return &Limiter{
		rate:    float64(limit) / window.Seconds(),
		burst:   float64(limit),
		window:  window,
		now:     time.Now,
		buckets: make(map[string]*bucket),
	}
}

// Allow reports whether a request for key may proceed. When it may not, the
// returned duration is a lower bound for when a retry could succeed.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	if key == "" {
		key = "anonymous"
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.calls++
	if l.calls%pruneEvery == 0 {
		l.pruneLocked(now)
	}

	entry := l.buckets[key]
	if entry == nil {
		entry = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = entry
	} else if elapsed := now.Sub(entry.last).Seconds(); elapsed > 0 {
		entry.tokens += elapsed * l.rate
		if entry.tokens > l.burst {
			entry.tokens = l.burst
		}
		entry.last = now
	}

	if entry.tokens >= 1 {
		entry.tokens--
		return true, 0
	}

	wait := time.Duration((1 - entry.tokens) / l.rate * float64(time.Second))
	if wait < time.Second {
		wait = time.Second
	}
	return false, wait
}

// pruneLocked drops buckets that have been idle long enough to have refilled
// completely. The caller must hold l.mu.
func (l *Limiter) pruneLocked(now time.Time) {
	cutoff := l.window * 10
	for key, entry := range l.buckets {
		if now.Sub(entry.last) > cutoff {
			delete(l.buckets, key)
		}
	}
}
