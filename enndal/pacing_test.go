package enndal

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestPacerKeepsThrottledPage(t *testing.T) {
	var waits []time.Duration
	pace := pacer{floor: buylistPause, pause: 2 * time.Second, wait: func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}}
	attempts := 0
	err := pace.do(context.Background(), func() error {
		attempts++
		if attempts <= 5 {
			return &throttle{retryAfter: 130 * time.Second}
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

func TestPacerLongBlock(t *testing.T) {
	var waits []time.Duration
	pace := pacer{floor: storePause, pause: storePause, wait: func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}}
	attempts := 0
	err := pace.do(context.Background(), func() error {
		attempts++
		if attempts <= 12 {
			return &throttle{retryAfter: storeBlock}
		}
		return nil
	})
	if err != nil || attempts != 13 {
		t.Fatalf("attempts %d, error %v", attempts, err)
	}
	for _, d := range waits[1:] {
		if d != storeBlock {
			t.Fatalf("waits %v, want each retry after %s", waits, storeBlock)
		}
	}
	if pace.pause != storeBlock/2 {
		t.Errorf("pace %s after the block lifted, want %s", pace.pause, storeBlock/2)
	}
}

func TestPacerStopsOnOtherErrors(t *testing.T) {
	failure := errors.New("bad JSON")
	attempts := 0
	pace := pacer{floor: buylistPause, pause: time.Second, wait: func(context.Context, time.Duration) error { return nil }}
	err := pace.do(context.Background(), func() error { attempts++; return failure })
	if !errors.Is(err, failure) || attempts != 1 {
		t.Fatalf("attempts %d, error %v", attempts, err)
	}
}

func TestPacerCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	attempts := 0
	pace := pacer{floor: buylistPause, pause: time.Second, wait: waitPace}
	// Cancel from the response, while the next cooldown would be 130 seconds.
	pace.wait = func(ctx context.Context, d time.Duration) error {
		if attempts == 0 {
			return nil
		}
		return waitPace(ctx, d)
	}
	err := pace.do(ctx, func() error {
		attempts++
		cancel()
		return &throttle{retryAfter: 130 * time.Second}
	})
	if !errors.Is(err, context.Canceled) || attempts != 1 {
		t.Fatalf("attempts %d, error %v", attempts, err)
	}
}

// TestPacerBudget checks the requests count against the budget too: a proxy
// that never answers takes 15s to say so, and the wait after it one.
func TestPacerBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pace := pacer{floor: buylistPause, pause: buylistPause, budget: buylistBudget, wait: waitPace}
		start := time.Now()
		err := pace.do(t.Context(), func() error {
			time.Sleep(15 * time.Second)
			return &throttle{retryAfter: buylistPause}
		})
		if !errors.Is(err, errTooManyRequests) {
			t.Errorf("got %v, want the throttle", err)
		}
		if spent := time.Since(start); spent > buylistBudget+time.Minute {
			t.Errorf("gave up after %s, want about %s", spent, buylistBudget)
		}
	})
}

func TestGetKeepsRetryAfter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "130")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	_, err := get(context.Background(), server.Client(), server.URL)
	var throttle *throttle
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

// TestGetForbidden checks a 403 is not read as a throttle: the store's walk
// waits one out, but the buylist's pacer would retry it forever.
func TestGetForbidden(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	_, err := get(context.Background(), server.Client(), server.URL)
	if !errors.Is(err, errForbidden) || errors.Is(err, errTooManyRequests) {
		t.Errorf("got %v, want a 403 that is not a throttle", err)
	}
}

func TestGetCutShort(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte("half"))
	}))
	defer server.Close()
	_, err := get(context.Background(), server.Client(), server.URL)
	if !errors.Is(err, errCutShort) {
		t.Errorf("got %v, want errCutShort", err)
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
