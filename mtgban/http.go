package mtgban

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hashicorp/go-retryablehttp"
)

// The slowest fetch a scraper makes, MTGBAN's 120 MB Magic price dump, takes
// about 11s to its headers and 100s in all; these bound a stalled one.
const (
	defaultHeaderTimeout = 2 * time.Minute
	defaultTimeout       = 10 * time.Minute
	// A host that takes this long to accept a connection is down; cleanhttp's
	// 30s spends minutes on one across the retries.
	defaultDialTimeout = 10 * time.Second
	// cleanhttp's TCP keep-alive, which a zero Dialer.KeepAlive would turn into
	// Go's 15s.
	defaultKeepAlive = 30 * time.Second
)

// HTTPOption configures a client from NewHTTPClient.
type HTTPOption func(*httpConfig)

type httpConfig struct {
	logCallback   LogCallbackFunc
	headerTimeout time.Duration
	timeout       time.Duration
	retries       int
	waitMin       time.Duration
	waitMax       time.Duration
	backoff       retryablehttp.Backoff
	checkRetry    retryablehttp.CheckRetry
	writesOnce    bool
	errorHandler  retryablehttp.ErrorHandler
	checkRedirect func(*http.Request, []*http.Request) error
	wraps         []func(http.RoundTripper) http.RoundTripper
	proxy         *url.URL
}

// WithHTTPLogCallback reports every retry through fn: the method and the
// address without its query, which can carry a signature.
func WithHTTPLogCallback(fn LogCallbackFunc) HTTPOption {
	return func(c *httpConfig) { c.logCallback = fn }
}

// WithHTTPTimeout bounds each attempt, body included.
func WithHTTPTimeout(d time.Duration) HTTPOption {
	return func(c *httpConfig) { c.timeout = d }
}

// WithHTTPHeaderTimeout bounds the wait for each attempt's response headers.
func WithHTTPHeaderTimeout(d time.Duration) HTTPOption {
	return func(c *httpConfig) { c.headerTimeout = d }
}

// WithHTTPRetries sets how many times a failed request is retried.
func WithHTTPRetries(n int) HTTPOption {
	return func(c *httpConfig) { c.retries = n }
}

// WithHTTPRetryWait sets the shortest and longest wait between attempts.
func WithHTTPRetryWait(minWait, maxWait time.Duration) HTTPOption {
	return func(c *httpConfig) { c.waitMin, c.waitMax = minWait, maxWait }
}

// WithHTTPBackoff replaces how long to wait before each retry.
func WithHTTPBackoff(fn retryablehttp.Backoff) HTTPOption {
	return func(c *httpConfig) { c.backoff = fn }
}

// WithHTTPWritesOnce retries a POST or PATCH only when the server never read
// it: its dial failed, or it was answered 429. Any other failure is returned
// as an error at once, so a POST or PATCH is never sent twice.
func WithHTTPWritesOnce() HTTPOption {
	return func(c *httpConfig) { c.writesOnce = true }
}

// WithHTTPCheckRetry replaces the decision whether a response or an error is
// retried.
func WithHTTPCheckRetry(fn retryablehttp.CheckRetry) HTTPOption {
	return func(c *httpConfig) { c.checkRetry = fn }
}

// WithHTTPErrorHandler replaces what a request answers once its retries run
// out.
func WithHTTPErrorHandler(fn retryablehttp.ErrorHandler) HTTPOption {
	return func(c *httpConfig) { c.errorHandler = fn }
}

// WithHTTPCheckRedirect replaces the redirect policy, on the client returned
// and on the one each attempt goes through, which would otherwise follow the
// redirect itself: return http.ErrUseLastResponse to read a 3xx as it is.
func WithHTTPCheckRedirect(fn func(*http.Request, []*http.Request) error) HTTPOption {
	return func(c *httpConfig) { c.checkRedirect = fn }
}

// WithHTTPTransport wraps the transport every attempt goes through, inside
// the retries, so a wrapper that signs a request signs each attempt. Wraps
// apply in the order given, the last one outermost.
func WithHTTPTransport(wrap func(http.RoundTripper) http.RoundTripper) HTTPOption {
	return func(c *httpConfig) { c.wraps = append(c.wraps, wrap) }
}

// WithHTTPProxy sends every attempt through proxy, each on a connection of
// its own: a rotating pool picks the exit IP per connection, so a kept one
// would hold the whole run to a single address. A nil proxy changes nothing.
func WithHTTPProxy(proxy *url.URL) HTTPOption {
	return func(c *httpConfig) { c.proxy = proxy }
}

// NewHTTPClient returns the client scrapers fetch with: it logs nothing,
// retries a failed request with retryablehttp's policy unless told
// otherwise, and bounds every attempt, so a server that stops answering
// costs a retry instead of the whole run.
func NewHTTPClient(opts ...HTTPOption) *http.Client {
	client := retryablehttp.NewClient()
	client.Logger = nil

	config := httpConfig{
		headerTimeout: defaultHeaderTimeout,
		timeout:       defaultTimeout,
		retries:       client.RetryMax,
		waitMin:       client.RetryWaitMin,
		waitMax:       client.RetryWaitMax,
	}
	for _, opt := range opts {
		opt(&config)
	}

	transport, ok := client.HTTPClient.Transport.(*http.Transport)
	if ok {
		transport.ResponseHeaderTimeout = config.headerTimeout
		transport.DialContext = (&net.Dialer{Timeout: defaultDialTimeout, KeepAlive: defaultKeepAlive}).DialContext
		if config.proxy != nil {
			transport.Proxy = http.ProxyURL(config.proxy)
			transport.DisableKeepAlives = true
		}
	}
	for _, wrap := range config.wraps {
		client.HTTPClient.Transport = wrap(client.HTTPClient.Transport)
	}
	client.HTTPClient.Timeout = config.timeout
	client.HTTPClient.CheckRedirect = config.checkRedirect

	client.RetryMax = config.retries
	client.RetryWaitMin = config.waitMin
	client.RetryWaitMax = config.waitMax
	if config.backoff != nil {
		client.Backoff = config.backoff
	}
	if config.checkRetry != nil {
		client.CheckRetry = config.checkRetry
	}
	if config.writesOnce {
		client.CheckRetry = writesOnce(client.CheckRetry)
	}
	if config.errorHandler != nil {
		client.ErrorHandler = config.errorHandler
	}
	if config.logCallback != nil {
		logf := config.logCallback
		client.RequestLogHook = func(_ retryablehttp.Logger, req *http.Request, attempt int) {
			if attempt == 0 {
				return
			}
			logf("%s %s://%s%s: retry %d of %d", req.Method, req.URL.Scheme, req.URL.Host, req.URL.Path, attempt, config.retries)
		}
	}
	standard := client.StandardClient()
	standard.CheckRedirect = config.checkRedirect
	return standard
}

// writesOnce narrows policy for a POST or PATCH to the failures the server
// never read.
func writesOnce(policy retryablehttp.CheckRetry) retryablehttp.CheckRetry {
	return func(ctx context.Context, resp *http.Response, err error) (bool, error) {
		retry, checkErr := policy(ctx, resp, err)
		if !retry || !isWrite(resp, err) {
			return retry, checkErr
		}
		if resp != nil {
			if resp.StatusCode == http.StatusTooManyRequests {
				return true, checkErr
			}
			return false, fmt.Errorf("unexpected HTTP status %s, not retried: the server may have acted on it", resp.Status)
		}
		var opErr *net.OpError
		return errors.As(err, &opErr) && opErr.Op == "dial", checkErr
	}
}

// isWrite reads the method off the response or, with none, off the error
// net/http names it in ("Post").
func isWrite(resp *http.Response, err error) bool {
	var method string
	var urlErr *url.Error
	if resp != nil && resp.Request != nil {
		method = resp.Request.Method
	} else if errors.As(err, &urlErr) {
		method = strings.ToUpper(urlErr.Op)
	}
	return method == http.MethodPost || method == http.MethodPatch
}
