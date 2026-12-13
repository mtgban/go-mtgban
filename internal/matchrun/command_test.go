package matchrun

import (
	"context"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// After the first signal the signal handling is stopped, so a second signal
// kills a process stuck in a save or prune that no cancellation reaches.
func TestTheFirstSignalRestoresTheDefaultHandling(t *testing.T) {
	stopped := make(chan struct{})
	var once sync.Once
	var cancelSignal context.CancelFunc
	var asked []os.Signal
	notify := func(parent context.Context, signals ...os.Signal) (context.Context, context.CancelFunc) {
		asked = signals
		ctx, cancel := context.WithCancel(parent)
		cancelSignal = cancel
		return ctx, func() { once.Do(func() { close(stopped) }); cancel() }
	}
	ctx, stop := NotifyContext(context.Background(), notify)
	defer stop()
	if !slices.Contains(asked, os.Interrupt) || !slices.Contains(asked, os.Signal(syscall.SIGTERM)) {
		t.Errorf("listened for %v, want an interrupt and SIGTERM", asked)
	}
	select {
	case <-stopped:
		t.Fatal("the handling stopped before any signal")
	default:
	}
	cancelSignal() // what the first signal does
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the first signal did not stop the signal handling")
	}
	if ctx.Err() == nil {
		t.Error("the run's context was not cancelled by the signal")
	}
}

func TestAFailedConnectionShowsNoDriverText(t *testing.T) {
	const invalid = "AUCTION_DSN is not a valid connection string"
	const unreachable = "cannot connect to the database named by AUCTION_DSN"
	for _, tt := range []struct {
		dsn, want string
		secrets   []string
	}{
		{"postgres://secret-user:secret-pass@db.invalid:notaport/x", invalid, []string{"secret", "notaport"}},
		{"postgres://secret-user:secret-pass@%zz/x", invalid, []string{"secret", "%zz"}},
		// A keyword-form string: the driver's parse error echoes one token.
		{"host=db.invalid password=secretpw badtoken", invalid, []string{"secretpw", "badtoken", "password"}},
		// Port 1 on the loopback refuses at once: no name to look up, nothing to wait for.
		{"host=127.0.0.1 port=1 password=secretpw badtoken= connect_timeout=1", unreachable,
			[]string{"secretpw", "badtoken", "password"}},
		// A quote or backslash changes how %q would print the string.
		{`host=127.0.0.1 port=1 user=us"er password='sec\\"ret' connect_timeout=1`, unreachable,
			[]string{`sec\\"ret`, "us\"er", "ret", "password"}},
		{"", invalid, nil},
	} {
		db, err := OpenDB("AUCTION_DSN", tt.dsn)
		if err == nil {
			_ = db.Close()
			t.Fatalf("%q opened", tt.dsn)
		}
		if err.Error() != tt.want {
			t.Errorf("%q: error %q, want %q", tt.dsn, err, tt.want)
		}
		for _, secret := range tt.secrets {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("%q: the error shows %q: %v", tt.dsn, secret, err)
			}
		}
	}
}
