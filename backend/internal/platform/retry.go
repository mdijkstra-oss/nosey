package platform

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// Backoff is a doubling delay with a cap.
type Backoff struct {
	Initial time.Duration
	Max     time.Duration
}

// DefaultBackoff matches BACKEND.md, Migration at start: 1 s, doubling, at most 10 s.
var DefaultBackoff = Backoff{Initial: time.Second, Max: 10 * time.Second}

// Next returns the delay after d.
func (b Backoff) Next(d time.Duration) time.Duration {
	if d <= 0 {
		return b.Initial
	}
	return min(2*d, b.Max)
}

// Retry calls fn until it succeeds or budget has passed. Scaleway notes that
// private network connections "can occasionally fail" and asks for retries.
func Retry(ctx context.Context, log *slog.Logger, what string, budget time.Duration, b Backoff, fn func(context.Context) error) error {
	deadline := time.Now().Add(budget)
	var delay time.Duration
	for attempt := 1; ; attempt++ {
		err := fn(ctx)
		if err == nil {
			return nil
		}
		delay = b.Next(delay)
		if time.Now().Add(delay).After(deadline) {
			return fmt.Errorf("%s: gave up after %d attempts: %w", what, attempt, err)
		}
		log.Warn("retrying", slog.String("what", what), slog.Int("attempt", attempt), slog.Duration("delay", delay), slog.String("error", err.Error()))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}
