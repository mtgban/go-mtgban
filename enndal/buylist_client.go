package enndal

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/RomainMichau/CycleTLS/cycletls"
	"github.com/RomainMichau/cloudscraper_go/cloudscraper"
)

// newBuylistClient uses the same browser transport as Card Kingdom. A plain
// Go client gets local_rate_limited even with a minute between requests.
func newBuylistClient(proxy *url.URL) (*http.Client, error) {
	client, err := cloudscraper.Init(false, false)
	if err != nil {
		return nil, err
	}
	return &http.Client{Transport: &buylistTransport{client: client, proxy: proxy}}, nil
}

// errNotSent is a request CycleTLS could not send, one the proxy refused
// among them, which it answers with a made-up response opening with
// syscallError.
var errNotSent = errors.New("request not sent")

const syscallError = "Request returned a Syscall Error"

type buylistTransport struct {
	client *cloudscraper.CloudScrapper
	proxy  *url.URL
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
	if t.proxy != nil {
		options.Proxy = t.proxy.String()
	}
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
