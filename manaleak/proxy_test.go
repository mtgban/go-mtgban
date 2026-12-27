package manaleak

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"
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

// cutTransport cuts short the body of its first answers.
type cutTransport struct {
	attempts, cut int
}

func (c *cutTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	c.attempts++
	body := io.Reader(strings.NewReader("<html></html>"))
	if c.attempts <= c.cut {
		body = io.MultiReader(strings.NewReader("<html>"), iotest.ErrReader(io.ErrUnexpectedEOF))
	}
	return &http.Response{Request: req, StatusCode: http.StatusOK, Body: io.NopCloser(body)}, nil
}

func TestCutBody(t *testing.T) {
	for _, tc := range []struct {
		cut, attempts int
		want          error
	}{
		{0, 1, nil},
		{bodyRetries, bodyRetries + 1, nil},
		{bodyRetries + 1, bodyRetries + 1, io.ErrUnexpectedEOF},
	} {
		c := newClient(nil, nil)
		c.tick.Reset(time.Millisecond)
		transport := &cutTransport{cut: tc.cut}
		c.client.Transport.(*retryablehttp.RoundTripper).Client.HTTPClient.Transport = transport
		_, err := c.get(t.Context(), inventoryURL)
		c.tick.Stop()
		if !errors.Is(err, tc.want) || transport.attempts != tc.attempts {
			t.Errorf("%d cut: got %d attempts and %v, want %d and %v", tc.cut, transport.attempts, err, tc.attempts, tc.want)
		}
	}
}
