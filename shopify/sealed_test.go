package shopify

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/sealedname"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// sealedBackend is a game holding the named products, each under its name as
// uuid. A product is listed as "CODE|Set|Product".
func sealedBackend(game matcher.Game, ids map[string]string, products ...string) *matcher.Backend {
	b := &matcher.Backend{
		Game:           game,
		UUIDs:          map[string]*matcher.CardObject{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets:           map[string]*matcher.Set{},
	}
	for _, line := range products {
		part := strings.Split(line, "|")
		b.Sets[part[0]] = &matcher.Set{Name: part[1], Code: part[0]}
		b.AddSealed(part[2], part[2], part[0], "", shopID(ids[part[2]]))
	}
	b.SortSealed()
	b.IndexSets()
	return b
}

func shopID(id string) map[string]string {
	if id == "" {
		return nil
	}
	return map[string]string{"shopId": id}
}

func listed(id, title, price string) product {
	p := product{ID: "gid://shopify/Product/" + id, Title: title, Handle: "h" + id}
	var v variant
	v.ID, v.AvailableForSale = "gid://shopify/ProductVariant/1"+id, true
	v.Price.Amount, _ = strconv.ParseFloat(price, 64)
	v.Price.CurrencyCode = "CAD"
	p.Variants.Nodes = []variant{v}
	return p
}

func TestSealedPrice(t *testing.T) {
	const box, bundle = "The Hobbit Play Booster Box", "The Hobbit Bundle"
	b := sealedBackend(matcher.GameMagic, map[string]string{box: "7"},
		"HOB|The Hobbit|"+box, "HOB|The Hobbit|"+bundle)
	s, err := newSealedScraper(b, store{key: "shop", shorthand: "SHOP", url: "https://shop.test",
		sealed: map[matcher.Game]string{matcher.GameMagic: "tag:'sealed'"}})
	if err != nil {
		t.Fatal(err)
	}
	s.rates = map[string]float64{"cad": 0.5}
	var log []string
	s.logCallback = func(format string, a ...any) { log = append(log, fmt.Sprintf(format, a...)) }

	opened := listed("9", "The Hobbit Bundle", "60")
	opened.Variants.Nodes = append([]variant{opened.Variants.Nodes[0]}, opened.Variants.Nodes...)
	opened.Variants.Nodes[0].Title = "Damaged"
	opened.Variants.Nodes[0].Price.Amount = 20
	s.price([]product{
		listed("7", "Anything the id names", "200"),
		// Holds the shop's id of the listing above
		listed("8", "The Hobbit Play Booster Box", "150"),
		opened,
	})

	for uuid, want := range map[string]float64{box: 100, bundle: 30} {
		got := s.inventory[uuid]
		if len(got) != 1 || got[0].Price != want || got[0].Conditions != mtgban.NM {
			t.Errorf("%s: got %+v, want one at %v", uuid, got, want)
		}
	}
	if got := s.inventory[box][0]; got.OriginalID != "7" || got.URL != "https://shop.test/products/h7?variant=17" {
		t.Errorf("got id %q at %q", got.OriginalID, got.URL)
	}
	joined := strings.Join(log, "\n")
	if !strings.Contains(joined, sealedname.Held) || !strings.Contains(joined, "Priced 1 products by id, 0 through a bridge, 1 by name") {
		t.Errorf("log: %s", joined)
	}
}

// TestSealedURL sends a shop's sealed scraper to the site its row names.
func TestSealedURL(t *testing.T) {
	b := sealedBackend(matcher.GameMagic, nil, "HOB|The Hobbit|The Hobbit Bundle")
	s, err := newSealedScraper(b, store{key: "shop", shorthand: "SHOP", url: "https://singles.test", sealedURL: "https://shop.test",
		sealed: map[matcher.Game]string{matcher.GameMagic: "tag:'sealed'"}})
	if err != nil {
		t.Fatal(err)
	}
	s.rates = map[string]float64{"cad": 1}
	s.price([]product{listed("7", "The Hobbit Bundle", "50")})
	for _, entries := range s.inventory {
		if entries[0].URL != "https://shop.test/products/h7?variant=17" {
			t.Errorf("got %s", entries[0].URL)
		}
	}
	if len(s.inventory) != 1 {
		t.Errorf("got %d products, want 1", len(s.inventory))
	}
}

func TestDearest(t *testing.T) {
	p := listed("1", "The Hobbit Play Booster", "10")
	gone := listed("1", "The Hobbit Play Booster", "200").Variants.Nodes[0]
	gone.AvailableForSale = false
	p.Variants.Nodes = append(p.Variants.Nodes, gone)
	s := &Sealed{rates: map[string]float64{"cad": 0.5}}
	if got := s.dearest(p); got != 5 {
		t.Errorf("got %v, want what is for sale in dollars", got)
	}
}

func TestTypes(t *testing.T) {
	got := types("Collector's Sets", "Packs")
	if got != `(product_type:'Collector\'s Sets' OR product_type:'Packs')` {
		t.Error(got)
	}
}
