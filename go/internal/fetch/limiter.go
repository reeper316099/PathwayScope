package fetch

import (
	"context"
	"sync"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/allowlist"
)

// Limiter is the per-host rate limiter: each call waits until at least the host's minimum gap after the previous call to
// that host. Slots are reserved under a lock, so many goroutines asking at once still get evenly spaced slots.
type Limiter struct {
	Intervals map[string]time.Duration
	Now       func() time.Time
	Sleep     func(ctx context.Context, d time.Duration) error

	mu   sync.Mutex
	next map[string]time.Time
}

// NewLimiter returns a limiter with the production gaps and the real clock.
func NewLimiter() *Limiter {
	return &Limiter{Intervals: allowlist.MinInterval, Now: time.Now, Sleep: sleepContext, next: map[string]time.Time{}}
}

// sleepContext waits for d or until the context ends.
func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Wait reserves the next slot for a host and sleeps until it arrives.
func (l *Limiter) Wait(ctx context.Context, host string) error {
	gap, ok := l.Intervals[host]
	if !ok {
		gap = allowlist.DefaultInterval
	}
	l.mu.Lock()
	if l.next == nil {
		l.next = map[string]time.Time{}
	}
	now := l.Now()
	start := now
	if n := l.next[host]; n.After(start) {
		start = n
	}
	l.next[host] = start.Add(gap)
	l.mu.Unlock()
	if delay := start.Sub(now); delay > 0 {
		return l.Sleep(ctx, delay)
	}
	return nil
}
