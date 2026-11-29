package enndal

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/RomainMichau/cloudscraper_go/cloudscraper"
)

// newBuylistClient uses the same browser transport as Card Kingdom. A plain
// Go client gets local_rate_limited even with a minute between requests.
func newBuylistClient() (*http.Client, error) {
	client, err := cloudscraper.Init(false, false)
	if err != nil {
		return nil, err
	}
	return &http.Client{Transport: buylistTransport{client: client}}, nil
}

type buylistTransport struct{ client *cloudscraper.CloudScrapper }

func (t buylistTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	err := req.Context().Err()
	if err != nil {
		return nil, err
	}
	headers := make(map[string]string, len(req.Header))
	for key := range req.Header {
		headers[key] = req.Header.Get(key)
	}
	response, err := t.client.Get(req.URL.String(), headers, "")
	if err != nil {
		return nil, err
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
