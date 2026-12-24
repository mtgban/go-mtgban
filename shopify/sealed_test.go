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

func TestVariantTitle(t *testing.T) {
	for _, test := range [][3]string{
		{"Delta Reign Booster Box", "Default Title", "Delta Reign Booster Box"},
		{"Delta Reign Booster Box", "1x Booster Box", "Delta Reign Booster Box"},
		{"Delta Reign Booster Box", "Factory Sealed Case of 6 Booster Boxes (FREE Double Box Shipping)", "Delta Reign Booster Box Case"},
		{"Destined Rivals Booster Boxes & Cases", "1 Sealed Booster Box (36 Packs) (Order 6 for Case)", "Destined Rivals Booster Box"},
		{"Destined Rivals Booster Boxes & Cases", "Factory Sealed Case of 6 Booster Boxes", "Destined Rivals Booster Box Case"},
		{"YuGiOh! Blazing Dominion Booster Packs & Boxes", "1 Booster Pack", "YuGiOh! Blazing Dominion Booster Pack"},
		{"Vibes TCG: Birb & Pengu Booster Box", "Booster Pack", "Vibes TCG: Birb & Pengu Booster Pack"},
		{"YuGiOh! Magnificent Monsters (MAMO)", "1 Booster Pack", "YuGiOh! Magnificent Monsters (MAMO) Booster Pack"},
		{"YuGiOh! Magnificent Monsters (MAMO)", "1 Box (3 Packs + Promo Pack)", "YuGiOh! Magnificent Monsters (MAMO) Box"},
		{"YuGiOh! Magnificent Monsters (MAMO)", "Factory Sealed Display of 10 Boxes", "YuGiOh! Magnificent Monsters (MAMO) Display"},
		{"Mega Zygarde ex Premium Collection", "1 Box", "Mega Zygarde ex Premium Collection"},
		{"Chaos Rising 3-Pack Booster Blister", "1x 3-Pack Blister (Charmander)", "Chaos Rising 3-Pack Booster Blister (Charmander)"},
		{"Delta Reign Sleeved Booster Packs", "1x Sleeved Booster Pack (Random)", "Delta Reign Sleeved Booster Packs"},
		{"Azurite Sea - Starter Deck (Disney Lorcana)", "Amber/Ruby", "Azurite Sea - Starter Deck (Disney Lorcana) (Amber/Ruby)"},
		{"Temporal Forces - Elite Trainer Box", "Walking Wake (Blue)", "Temporal Forces - Elite Trainer Box (Walking Wake)"},
		{"Destined Rivals - Elite Trainer Box", "Reprint", "Destined Rivals - Elite Trainer Box"},
		// Several, or any one of several
		{"Delta Reign Sleeved Booster Packs", "4x Sleeved Booster Packs (1 of Each Art)", ""},
		{"Mega Forces Tin (2026)", "1 Tin (Random)", ""},
		{"Mega Forces Tin (2026)", "Complete Set of 3 Tins", ""},
		{"Chaos Rising Checklane Blister Pack", "Factory Sealed Inner Case of 16 Checklane Blister Packs", ""},
	} {
		if got := variantTitle(test[0], test[1]); got != test[2] {
			t.Errorf("%s | %s: got %q, want %q", test[0], test[1], got, test[2])
		}
	}
}

// TestSealedVariants prices the variants of a listing as the products they
// are, each under an id of its own.
func TestSealedVariants(t *testing.T) {
	const pack, box = "Delta Reign Booster Pack", "Delta Reign Booster Box"
	b := sealedBackend(matcher.GamePokemon, nil, "DLR|ME06: Delta Reign|"+pack, "DLR|ME06: Delta Reign|"+box)
	s, err := newSealedScraper(b, store{key: "shop", url: "https://shop.test", sealedVariants: true,
		sealed: map[matcher.Game]string{matcher.GamePokemon: "tag:'sealed'"}})
	if err != nil {
		t.Fatal(err)
	}
	s.rates = map[string]float64{"cad": 1}
	p := listed("7", "Delta Reign Booster Packs & Boxes", "8")
	p.Variants.Nodes = append(p.Variants.Nodes, listed("8", "", "200").Variants.Nodes...)
	p.Variants.Nodes[0].Title, p.Variants.Nodes[1].Title = "1 Booster Pack", "1 Booster Box (36 Packs)"
	s.price([]product{p})
	for uuid, want := range map[string]string{pack: "17", box: "18"} {
		got := s.inventory[uuid]
		if len(got) != 1 || got[0].OriginalID != want || got[0].URL != "https://shop.test/products/h7?variant="+want {
			t.Errorf("%s: got %+v, want variant %s", uuid, got, want)
		}
	}
}
