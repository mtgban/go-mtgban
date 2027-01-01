package shopify

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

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
	if s.Info().Currency != "CAD" {
		t.Errorf("got currency %q, want CAD", s.Info().Currency)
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

// TestQuoted names a shop's currency only where all its prices share it.
func TestQuoted(t *testing.T) {
	rates := map[string]float64{"cad": 0.5, "gbp": 1.25, "usd": 1}
	for _, tt := range []struct {
		currencies []string
		want       string
		rate       float64
	}{
		{nil, "", 0},
		{[]string{"CAD", "cad"}, "CAD", 0.5},
		{[]string{"CAD", "GBP"}, "", 0},
		{[]string{"USD"}, "", 0},
	} {
		s := Shopify{backend: &matcher.Backend{}, rates: rates}
		for _, currency := range tt.currencies {
			s.quoted.add(currency)
		}
		info := s.Info()
		if info.Currency != tt.want || info.CurrencyRate != tt.rate {
			t.Errorf("%v: got %q at %v, want %q at %v", tt.currencies, info.Currency, info.CurrencyRate, tt.want, tt.rate)
		}
	}
}

// TestStores holds the table to one row per name the outputs are keyed by.
func TestStores(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range stores {
		others := len(s.games)
		if s.games[matcher.GameMagic] != "" {
			others--
		}
		singles := len(s.games) > 0 && (s.read != nil) == (others < len(s.games)) && (others == 0 || s.readGame != nil)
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
