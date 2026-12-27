package coolstuffinc

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/RomainMichau/cloudscraper_go/cloudscraper"
	"github.com/mtgban/go-mtgban/matcher"
)

// Observe the response without changing what the catalog parser receives.
type catalogProbe struct {
	base         *cloudscraper.CloudScrapper
	status, size int
	action       string
	challenge    bool
}

func (p *catalogProbe) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := p.base.Get(req.URL.String(), map[string]string{}, "")
	if err != nil {
		return nil, err
	}
	headers := http.Header{}
	for k, v := range res.Headers {
		headers.Set(k, v)
	}
	p.status = res.Status
	p.size = len(res.Body)
	p.action = headers.Get("X-Amzn-Waf-Action")
	p.challenge = p.action == "challenge" || p.action == "captcha" || strings.Contains(res.Body, "verify that you're not a robot")
	return &http.Response{Request: req, StatusCode: res.Status, Header: headers, Body: io.NopCloser(strings.NewReader(res.Body))}, nil
}

func TestCSILiveCatalog(t *testing.T) {
	if os.Getenv("CSI_LIVE_SMOKE") != "1" {
		t.Skip("set CSI_LIVE_SMOKE=1 to read three public pages")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	base, err := cloudscraper.Init(false, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("cloudscraper_go direct, no retries")
	client := &http.Client{}
	c := Coolstuffinc{client: client, backend: &matcher.Backend{Game: matcher.GameMagic}, logCallback: t.Logf}
	var size, total int
	for page := 1; page <= 3; page++ {
		probe := &catalogProbe{base: base}
		client.Transport = probe
		start := time.Now()
		result, err := c.catalogPage(ctx, page, size, total)
		elapsed := time.Since(start)
		products, offers := 0, 0
		if err == nil {
			products = result.cards.Length()
			if page == 1 {
				size, total = products, result.total
			}
			for i := range products {
				rows, parseErr := c.catalogCard(result.cards.Eq(i))
				if parseErr != nil {
					err = parseErr
					break
				}
				offers += len(rows)
			}
		}
		t.Logf("page=%d status=%d bytes=%d x-amzn-waf-action=%q challenge=%t products=%d offers=%d duration=%s", page, probe.status, probe.size, probe.action, probe.challenge, products, offers, elapsed)
		if err != nil || probe.challenge || probe.status != http.StatusOK || products != 50 || offers == 0 {
			t.Errorf("page %d failed catalog check (error type %T)", page, err)
			if err != nil || probe.challenge {
				return
			}
		}
	}
}
