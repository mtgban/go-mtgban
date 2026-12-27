package coolstuffinc

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// Observe the response without changing what the catalog parser receives.
type catalogProbe struct {
	base         http.RoundTripper
	status, size int
	action       string
	challenge    bool
}

func (p *catalogProbe) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := p.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	p.status = resp.StatusCode
	p.size = len(data)
	p.action = resp.Header.Get("X-Amzn-Waf-Action")
	// Normal product pages also load challenge.js.
	p.challenge = p.action == "challenge" || p.action == "captcha" || bytes.Contains(data, []byte("verify that you're not a robot"))
	resp.Body = io.NopCloser(bytes.NewReader(data))
	return resp, nil
}

func TestCSILiveCatalog(t *testing.T) {
	if os.Getenv("CSI_LIVE_SMOKE") != "1" {
		t.Skip("set CSI_LIVE_SMOKE=1 to read three public pages")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	opts := mtgban.Options{Authenticator: mtgban.MapAuthenticator{
		"OXYLAB_PROXY_POOL": os.Getenv("OXYLAB_PROXY_POOL"),
	}}
	proxy, err := opts.ProxyPool()
	if err != nil || proxy == nil {
		t.Fatal("Oxylabs pool missing or invalid; refusing direct fallback")
	}
	t.Log("Using configured Oxylabs pool, no retries")
	client := newCSIHTTPClient(mtgban.WithHTTPRetries(0), mtgban.WithHTTPProxy(proxy))
	base := client.Transport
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
