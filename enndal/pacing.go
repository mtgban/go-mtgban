package enndal

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// buylistPause and storePause keep one request in flight, with a pause after
// each response. The store's firewall blocked two workers with no pause after
// about 80 pages in 75 seconds, and let a walk at 36 a minute through.
const (
	buylistPause = time.Second
	storePause   = 2 * time.Second
)

// storeBlock is how long a store page waits after the firewall's 403, which
// lifts once the rate falls.
const storeBlock = 5 * time.Minute

// buylistBudget is how long the buylist may spend on throttled requests and
// the waits after them in one walk. A blocked runner's 429s last the whole
// run, and a walk that waits them out loses the store's prices too when the
// job is killed.
const buylistBudget = 30 * time.Minute

// throttle keeps the server's cooldown attached to the failed page.
type throttle struct{ retryAfter time.Duration }

func (*throttle) Error() string { return errTooManyRequests.Error() }
func (*throttle) Unwrap() error { return errTooManyRequests }

func parseRetryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	delay, err := time.ParseDuration(value + "s")
	if err == nil && delay >= 0 {
		return delay
	}
	until, err := http.ParseTime(value)
	if err == nil && until.After(now) {
		return until.Sub(now)
	}
	return time.Minute
}

type pacer struct {
	name         string
	floor, pause time.Duration
	wait         func(context.Context, time.Duration) error
	logf         func(string, ...any)

	// budget caps the time spent on throttled requests and the waits after
	// them, across every call; zero is no cap.
	budget, throttled time.Duration
}

// do doubles the pace after a throttle, up to the cooldown, and halves it back
// toward the floor after each success. Only cancellation or a spent budget
// stops a repeated throttle, and either fails the walk rather than drop a page.
func (p *pacer) do(ctx context.Context, request func() error) error {
	delay := p.pause
	for {
		err := p.wait(ctx, delay)
		if err != nil {
			return err
		}
		start := time.Now()
		err = request()
		spent := time.Since(start).Round(time.Second)
		if err == nil {
			p.pause = max(p.pause/2, p.floor)
		}
		if !errors.Is(err, errTooManyRequests) {
			return err
		}
		delay = time.Minute
		var t *throttle
		if errors.As(err, &t) {
			delay = t.retryAfter
		}
		// The pace never grows past the cooldown, so a long block keeps
		// retrying at it and a few successes bring the pace back.
		p.pause = max(p.floor, min(p.pause*2, delay))
		delay = max(delay, p.pause)
		if p.budget > 0 && p.throttled+spent+delay > p.budget {
			return fmt.Errorf("%s throttled for %s: %w", p.name, p.throttled+spent, err)
		}
		p.throttled += spent + delay
		if p.logf != nil {
			p.logf("%s throttled: waiting %s; following requests paced at %s", p.name, delay, p.pause)
		}
	}
}

func waitPace(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
