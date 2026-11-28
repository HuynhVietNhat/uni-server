package auth

import (
	"testing"
	"time"
)

func newTestThrottle(limit int, window time.Duration) (*LoginThrottle, *time.Time) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	th := NewLoginThrottle(limit, window)
	th.now = func() time.Time { return now }
	return th, &now
}

func TestLoginThrottleBlocksAfterLimit(t *testing.T) {
	th, now := newTestThrottle(3, time.Minute)

	for i := 0; i < 3; i++ {
		if d := th.RetryAfter("a@example.com"); d != 0 {
			t.Fatalf("attempt %d blocked for %v, want allowed", i+1, d)
		}
		th.RecordFailure("a@example.com")
	}

	if d := th.RetryAfter("a@example.com"); d != time.Minute {
		t.Fatalf("RetryAfter after 3 failures = %v, want 1m", d)
	}
	if d := th.RetryAfter("b@example.com"); d != 0 {
		t.Fatalf("another key is blocked for %v, want allowed", d)
	}

	*now = now.Add(time.Minute + time.Second)
	if d := th.RetryAfter("a@example.com"); d != 0 {
		t.Fatalf("still blocked for %v after the window passed", d)
	}
}

func TestLoginThrottleSlidingWindow(t *testing.T) {
	th, now := newTestThrottle(2, time.Minute)

	th.RecordFailure("k")
	*now = now.Add(40 * time.Second)
	th.RecordFailure("k")

	// The first failure expires 20 seconds from now.
	if d := th.RetryAfter("k"); d != 20*time.Second {
		t.Fatalf("RetryAfter = %v, want 20s", d)
	}
}

func TestLoginThrottleReset(t *testing.T) {
	th, _ := newTestThrottle(1, time.Minute)

	th.RecordFailure("k")
	if th.RetryAfter("k") == 0 {
		t.Fatal("expected key to be blocked")
	}
	th.Reset("k")
	if d := th.RetryAfter("k"); d != 0 {
		t.Fatalf("blocked for %v after Reset, want allowed", d)
	}
}
