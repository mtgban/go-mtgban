package enndal

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
)

// buylistPause keeps one request in flight, with a pause after each response.
const buylistPause = time.Second

// buylistThrottle keeps the server's cooldown attached to the failed page.
type buylistThrottle struct{ retryAfter time.Duration }

func (*buylistThrottle) Error() string { return errTooManyRequests.Error() }
func (*buylistThrottle) Unwrap() error { return errTooManyRequests }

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

type buylistPacer struct {
	pause time.Duration
	wait  func(context.Context, time.Duration) error
	logf  func(string, ...any)
}

// do doubles the pace after a throttle and halves it back toward
// buylistPause after each success. Only cancellation stops a repeated 429; no
// attempt limit can silently drop a collection.
func (p *buylistPacer) do(ctx context.Context, request func() error) error {
	delay := p.pause
	for {
		err := p.wait(ctx, delay)
		if err != nil {
			return err
		}
		err = request()
		if err == nil {
			p.pause = max(p.pause/2, buylistPause)
		}
		if !errors.Is(err, errTooManyRequests) {
			return err
		}
		p.pause *= 2
		delay = time.Minute
		var throttle *buylistThrottle
		if errors.As(err, &throttle) {
			delay = throttle.retryAfter
		}
		if delay < p.pause {
			delay = p.pause
		}
		if p.logf != nil {
			p.logf("buylist throttled: waiting %s; following requests paced at %s", delay, p.pause)
		}
	}
}

func waitBuylist(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
