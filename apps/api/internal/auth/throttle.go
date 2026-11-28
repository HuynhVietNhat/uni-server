package auth

import (
	"sync"
	"time"
)

// maxThrottleKeys bounds memory use: when more keys are tracked, expired
// entries are swept on the next recorded failure.
const maxThrottleKeys = 10000

// LoginThrottle limits failed login attempts per key (an email or a client
// IP) within a sliding window. State is kept in memory because the Control
// Plane runs as a single instance (spec 2.2).
type LoginThrottle struct {
	mu       sync.Mutex
	limit    int
	window   time.Duration
	now      func() time.Time
	failures map[string][]time.Time
}

// NewLoginThrottle allows up to limit failures per key within window.
func NewLoginThrottle(limit int, window time.Duration) *LoginThrottle {
	return &LoginThrottle{
		limit:    limit,
		window:   window,
		now:      time.Now,
		failures: make(map[string][]time.Time),
	}
}

// RetryAfter reports how long key must wait before its next attempt. Zero
// means the attempt is allowed.
func (t *LoginThrottle) RetryAfter(key string) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()

	recent := t.prune(key)
	if len(recent) < t.limit {
		return 0
	}
	return recent[0].Add(t.window).Sub(t.now())
}

// RecordFailure records a failed attempt for key.
func (t *LoginThrottle) RecordFailure(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if len(t.failures) >= maxThrottleKeys {
		for k := range t.failures {
			t.prune(k)
		}
	}
	recent := append(t.prune(key), t.now())
	if len(recent) > t.limit {
		recent = recent[len(recent)-t.limit:]
	}
	t.failures[key] = recent
}

// Reset clears the failures of key, for example after a successful login.
func (t *LoginThrottle) Reset(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.failures, key)
}

// prune drops failures older than the window and returns the rest. The
// caller must hold t.mu.
func (t *LoginThrottle) prune(key string) []time.Time {
	cutoff := t.now().Add(-t.window)
	recent := t.failures[key]
	i := 0
	for i < len(recent) && !recent[i].After(cutoff) {
		i++
	}
	recent = recent[i:]
	if len(recent) == 0 {
		delete(t.failures, key)
		return nil
	}
	t.failures[key] = recent
	return recent
}
