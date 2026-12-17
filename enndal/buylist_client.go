package enndal

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/RomainMichau/CycleTLS/cycletls"
	"github.com/RomainMichau/cloudscraper_go/cloudscraper"
	"github.com/hashicorp/go-retryablehttp"

	"github.com/mtgban/go-mtgban/mtgban"
)

// poolRetries is how many more exit IPs a request tries. The buylist refuses
// about half the pool's, so 16 tries all fail about once in 65,000 requests.
const poolRetries = 15

// newBuylistClient goes out plainly through the pool, where the buylist
// refuses the browser transport from nearly every IP. A refusal holds for the
// exit IP, so a 429 goes again from the next one without its Retry-After.
//
// With no pool it uses the same browser transport as Card Kingdom: a plain Go
// client gets local_rate_limited even with a minute between requests.
func newBuylistClient(proxy *url.URL) (*http.Client, error) {
	if proxy != nil {
		return mtgban.NewHTTPClient(
			mtgban.WithHTTPProxy(proxy),
			mtgban.WithHTTPRetries(poolRetries),
			mtgban.WithHTTPBackoff(func(time.Duration, time.Duration, int, *http.Response) time.Duration {
				return buylistPause
			}),
			mtgban.WithHTTPErrorHandler(retryablehttp.PassthroughErrorHandler),
		), nil
	}
	client, err := cloudscraper.Init(false, false)
	if err != nil {
		return nil, err
	}
	return &http.Client{Transport: &buylistTransport{client: client}}, nil
}

// errNotSent is a request CycleTLS could not send, which it answers with a
// made-up response opening with syscallError.
var errNotSent = errors.New("request not sent")

// errCutShort is an answer whose connection dropped before its end.
var errCutShort = errors.New("answer cut short")

const syscallError = "Request returned a Syscall Error"

type buylistTransport struct {
	client *cloudscraper.CloudScrapper
}

func (t *buylistTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	err := req.Context().Err()
	if err != nil {
		return nil, err
	}
	headers := make(map[string]string, len(req.Header))
	for key := range req.Header {
		headers[key] = req.Header.Get(key)
	}
	options := cycletls.Options{Headers: headers}
	response, err := t.client.Do(req.URL.String(), options, http.MethodGet)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(response.Body, syscallError) {
		reason, _, _ := strings.Cut(response.Body, "->")
		return nil, fmt.Errorf("%w: %s", errNotSent, strings.TrimSpace(reason))
	}
	err = req.Context().Err()
	if err != nil {
		return nil, err
	}
	out := make(http.Header, len(response.Headers))
	for key, value := range response.Headers {
		out.Set(key, value)
	}
	return &http.Response{
		StatusCode:    response.Status,
		Status:        fmt.Sprintf("%d %s", response.Status, http.StatusText(response.Status)),
		Header:        out,
		Body:          io.NopCloser(strings.NewReader(response.Body)),
		ContentLength: int64(len(response.Body)),
		Request:       req,
		Proto:         "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
	}, nil
}
