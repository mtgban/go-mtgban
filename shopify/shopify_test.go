package shopify

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// TestProducts walks two pages, handing over once a product both serve.
func TestProducts(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body struct {
			Variables struct {
				After string `json:"after"`
			} `json:"variables"`
		}
		err := json.NewDecoder(r.Body).Decode(&body)
		if err != nil {
			t.Error(err)
		}
		if body.Variables.After == "" {
			fmt.Fprint(w, `{"data":{"products":{"pageInfo":{"hasNextPage":true,"endCursor":"c"},"nodes":[{"id":"1"},{"id":"2"}]}}}`)
			return
		}
		fmt.Fprint(w, `{"data":{"products":{"pageInfo":{},"nodes":[{"id":"2"},{"id":"3"}]}}}`)
	}))
	defer server.Close()

	var got []string
	err := newClient(server.URL).products(t.Context(), "", func(p product) { got = append(got, p.ID) })
	if err != nil || calls != 2 || strings.Join(got, " ") != "1 2 3" {
		t.Errorf("got %q in %d calls (%v)", got, calls, err)
	}
}

func TestProductsError(t *testing.T) {
	calls, refusals := 0, 1
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls <= refusals {
			fmt.Fprint(w, `{"errors":[{"message":"Throttled"}]}`)
			return
		}
		fmt.Fprint(w, `{"data":{"products":{"nodes":[{"id":"1"}]}}}`)
	}))
	defer server.Close()
	c := newClient(server.URL)
	c.refusalPause = 0

	served := 0
	err := c.products(t.Context(), "", func(product) { served++ })
	if err != nil || served != 1 {
		t.Errorf("one refusal: got %d products (%v), want 1", served, err)
	}
	calls, refusals = 0, refusalTries
	err = c.products(t.Context(), "", func(product) {})
	if err == nil {
		t.Error("an error answer passed for an empty shop")
	}
}

func TestProcessProduct(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	row := store{shorthand: "TEST", url: "https://example.com", read: binderPOS,
		games: map[matcher.Game]string{matcher.GameMagic: mtgSingles}}
	s, err := newScraper(b, row)
	if err != nil {
		t.Fatal(err)
	}
	s.rates = map[string]float64{"cad": 0.5}

	var p product
	err = json.Unmarshal([]byte(`{"id":"gid://shopify/Product/7","handle":"defiant-strike",
"title":"Defiant Strike [Khans of Tarkir]","variants":{"nodes":[
{"id":"gid://shopify/ProductVariant/8","title":"Near Mint","sku":"KTK-7-EN-NF-1","availableForSale":true,"price":{"amount":"3.0","currencyCode":"CAD"}},
{"id":"gid://shopify/ProductVariant/9","title":"Lightly Played","sku":"KTK-7-EN-NF-2","availableForSale":false,"price":{"amount":"2.0","currencyCode":"CAD"}},
{"id":"gid://shopify/ProductVariant/10","title":"Damaged","sku":"KTK-7-EN-NF-5","availableForSale":true,"price":{"amount":"1.0","currencyCode":"XXX"}}]}}`), &p)
	if err != nil {
		t.Fatal(err)
	}
	s.processProduct(p)

	if len(s.inventory) != 1 {
		t.Fatalf("got %d cards, want 1", len(s.inventory))
	}
	for _, entries := range s.inventory {
		if len(entries) != 1 {
			t.Fatalf("got %d offers, want the one in stock with a rate", len(entries))
		}
		e := entries[0]
		if e.Price != 1.5 || e.OriginalID != "7" || e.InstanceID != "8" ||
			e.URL != "https://example.com/products/defiant-strike?variant=8" {
			t.Errorf("got %+v", e)
		}
	}
}

// TestStores holds the table to one row per name the outputs are keyed by.
func TestStores(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range stores {
		singles := s.read != nil && s.games[matcher.GameMagic] != "" && (len(s.games) == 1 || s.readGame != nil)
		if !singles && (len(s.games) > 0 || len(s.sealed) == 0) || strings.HasSuffix(s.url, "/") {
			t.Errorf("%s: incomplete row", s.key)
		}
		for _, name := range []string{s.key, s.name, s.shorthand} {
			if seen[name] {
				t.Errorf("%q names two stores", name)
			}
			seen[name] = true
		}
	}
}

func TestUnsupportedGame(t *testing.T) {
	_, err := newScraper(&matcher.Backend{Game: matcher.GamePokemon}, store{
		games: map[matcher.Game]string{matcher.GameMagic: mtgSingles},
	})
	if err == nil {
		t.Error("a game the shop does not sell was taken")
	}
}
