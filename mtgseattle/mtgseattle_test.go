package mtgseattle

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// site answers the storefront's endpoints from bodies keyed by path.
type site map[string]string

func (s site) RoundTrip(req *http.Request) (*http.Response, error) {
	body, found := s[strings.TrimPrefix(req.URL.Path, "/api/v1/storefront")]
	status := http.StatusOK
	if !found {
		status = http.StatusNotFound
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

func testScraper(b *matcher.Backend, s site) *MTGSeattle {
	ms := NewScraper(b)
	ms.client = &Client{client: &http.Client{Transport: s}, tick: time.NewTicker(time.Millisecond)}
	return ms
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestLoad(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	ms := testScraper(b, site{
		"/products":         readFixture(t, "retail.json"),
		"/sets":             `[{"product_set_id":1,"set_name":"Weatherlight"}]`,
		"/buylist/products": readFixture(t, "buylist.json"),
	})
	err := ms.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	// Only the grades in stock are priced, and the slab is left out.
	if len(ms.inventory) != 1 {
		t.Errorf("got %d cards on sale, want 1", len(ms.inventory))
	}
	abbot, err := b.MatchID("100277")
	if err != nil {
		t.Fatal(err)
	}
	entries := ms.inventory[abbot]
	if len(entries) != 2 {
		t.Fatalf("got %v, want an NM and an SP entry", entries)
	}
	for i, want := range []mtgban.InventoryEntry{
		{Conditions: mtgban.NM, Price: 0.40, Quantity: 4},
		{Conditions: mtgban.SP, Price: 0.40, Quantity: 2},
	} {
		got := entries[i]
		if got.Conditions != want.Conditions || got.Price != want.Price || got.Quantity != want.Quantity {
			t.Errorf("got %v, want %v", got, want)
		}
		if got.URL != "https://www.mtgseattle.com/cards/magic-origins/abbot-of-keral-keep" {
			t.Errorf("got url %s", got.URL)
		}
	}

	// Each grade at its own price, for the copies not already on their way.
	abjure, err := b.MatchID("5970")
	if err != nil {
		t.Fatal(err)
	}
	offers := ms.buylist[abjure]
	if len(offers) != 4 {
		t.Fatalf("got %v, want four grades", offers)
	}
	for i, want := range []mtgban.BuylistEntry{
		{Conditions: mtgban.NM, BuyPrice: 0.11},
		{Conditions: mtgban.SP, BuyPrice: 0.08},
		{Conditions: mtgban.MP, BuyPrice: 0.07},
		{Conditions: mtgban.HP, BuyPrice: 0.06},
	} {
		got := offers[i]
		if got.Conditions != want.Conditions || got.BuyPrice != want.BuyPrice || got.Quantity != 13 {
			t.Errorf("got %v, want %v for 13 copies", got, want)
		}
	}
}

// A store that lists nothing has moved again, not sold out.
func TestLoadFailsWhenEmpty(t *testing.T) {
	const empty = `{"items":[],"total":0,"page":1,"page_size":100,"pages":0}`
	for _, sets := range []string{`[]`, `[{"product_set_id":1,"set_name":"Weatherlight"}]`} {
		ms := testScraper(&matcher.Backend{Game: matcher.GameMagic}, site{
			"/products":         empty,
			"/sets":             sets,
			"/buylist/products": empty,
		})
		err := ms.Load(context.Background())
		if !errors.Is(err, mtgban.ErrInventoryLoad) || !errors.Is(err, mtgban.ErrBuylistLoad) {
			t.Errorf("sets %s: got %v, want both halves to fail", sets, err)
		}
	}
}

// The site refuses some of the pool's addresses, and the next try leaves from
// another.
func TestClientMovesPastRefusedExit(t *testing.T) {
	var requests atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer proxy.Close()
	link, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := NewClient(link).client.Get("http://mtgseattle.example/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	served := requests.Load()
	if resp.StatusCode != http.StatusOK || served != 2 {
		t.Errorf("got %s after %d requests, want an answer on the second", resp.Status, served)
	}
}
