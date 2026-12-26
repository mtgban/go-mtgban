package manaleak

import (
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/hashicorp/go-retryablehttp"
)

type refusalTransport struct {
	attempts int
	recover  bool
}

func (r *refusalTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.attempts++
	status := http.StatusForbidden
	if r.recover && r.attempts > 1 {
		status = http.StatusOK
	}
	return &http.Response{Request: req, StatusCode: status, Body: http.NoBody}, nil
}

func TestPoolRefusals(t *testing.T) {
	pool := &url.URL{Scheme: "http", Host: "pool.invalid:8000"}
	for _, tc := range []struct {
		name     string
		proxy    *url.URL
		recover  bool
		attempts int
		want     error
	}{
		{"direct", nil, false, 1, errBlocked},
		{"next address", pool, true, 2, nil},
		{"pool exhausted", pool, false, 3, errBlocked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newClient(tc.proxy, nil)
			defer c.tick.Stop()
			c.tick.Reset(time.Millisecond)
			retry := c.client.Transport.(*retryablehttp.RoundTripper).Client
			retry.RetryMax = 2
			retry.RetryWaitMin = 0
			retry.RetryWaitMax = 0
			transport := &refusalTransport{recover: tc.recover}
			retry.HTTPClient.Transport = transport
			_, err := c.get(t.Context(), inventoryURL)
			if !errors.Is(err, tc.want) || transport.attempts != tc.attempts {
				t.Fatalf("got %d attempts and %v, want %d and %v", transport.attempts, err, tc.attempts, tc.want)
			}
		})
	}
}
