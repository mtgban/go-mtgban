package enndal

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

func TestBuylistPacerKeepsThrottledPage(t *testing.T) {
	var waits []time.Duration
	pace := buylistPacer{pause: 2 * time.Second, wait: func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}}
	attempts := 0
	err := pace.do(context.Background(), func() error {
		attempts++
		if attempts <= 5 {
			return &buylistThrottle{retryAfter: 130 * time.Second}
		}
		return nil
	})
	if err != nil || attempts != 6 {
		t.Fatalf("attempts %d, error %v", attempts, err)
	}
	want := []time.Duration{2 * time.Second, 130 * time.Second, 130 * time.Second, 130 * time.Second, 130 * time.Second, 130 * time.Second}
	if !slices.Equal(waits, want) {
		t.Fatalf("waits %v, want %v", waits, want)
	}
	// The pace reached 64s, and each success halves it back to buylistPause.
	waits = nil
	for range 7 {
		err = pace.do(context.Background(), func() error { return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	want = []time.Duration{32 * time.Second, 16 * time.Second, 8 * time.Second, 4 * time.Second, 2 * time.Second, buylistPause, buylistPause}
	if !slices.Equal(waits, want) {
		t.Errorf("following pages waited %v, want %v", waits, want)
	}
}

func TestBuylistPacerStopsOnOtherErrors(t *testing.T) {
	failure := errors.New("bad JSON")
	attempts := 0
	pace := buylistPacer{pause: time.Second, wait: func(context.Context, time.Duration) error { return nil }}
	err := pace.do(context.Background(), func() error { attempts++; return failure })
	if !errors.Is(err, failure) || attempts != 1 {
		t.Fatalf("attempts %d, error %v", attempts, err)
	}
}

func TestBuylistPacerCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	attempts := 0
	pace := buylistPacer{pause: time.Second, wait: waitBuylist}
	// Cancel from the response, while the next cooldown would be 130 seconds.
	pace.wait = func(ctx context.Context, d time.Duration) error {
		if attempts == 0 {
			return nil
		}
		return waitBuylist(ctx, d)
	}
	err := pace.do(ctx, func() error {
		attempts++
		cancel()
		return &buylistThrottle{retryAfter: 130 * time.Second}
	})
	if !errors.Is(err, context.Canceled) || attempts != 1 {
		t.Fatalf("attempts %d, error %v", attempts, err)
	}
}

func TestGetKeepsRetryAfter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "130")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	_, err := get(context.Background(), server.Client(), server.URL)
	var throttle *buylistThrottle
	if !errors.As(err, &throttle) {
		t.Fatalf("got %v, want throttle", err)
	}
	if throttle.retryAfter != 130*time.Second {
		t.Errorf("cooldown %s, want 130s", throttle.retryAfter)
	}
	if !errors.Is(err, errTooManyRequests) {
		t.Errorf("lost 429 identity: %v", err)
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 11, 29, 1, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		value string
		want  time.Duration
	}{
		{"130", 130 * time.Second},
		{"0", 0},
		{" 130 ", 130 * time.Second},
		{now.Add(3 * time.Minute).Format(http.TimeFormat), 3 * time.Minute},
		{"", time.Minute},
		{"bad", time.Minute},
		{"-1", time.Minute},
		{now.Add(-time.Minute).Format(http.TimeFormat), time.Minute},
	} {
		got := parseRetryAfter(tc.value, now)
		if got != tc.want {
			t.Errorf("Retry-After %q gave %s, want %s", tc.value, got, tc.want)
		}
	}
}
