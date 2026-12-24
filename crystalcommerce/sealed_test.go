package crystalcommerce

import (
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func TestIsNew(t *testing.T) {
	for description, want := range map[string]bool{
		"":                             true,
		"Brand New":                    true,
		"Brand New, English":           true,
		"English, Sealed":              true,
		"NM-Mint, English":             true,
		"NM-Mint":                      true,
		"New and Sealed":               true,
		"New - Boar's Hat Direct":      true,
		"English, Tucson":              true,
		"Gilbert, English":             true,
		"Near Mint: Tucson, English":   true,
		"St-Romuald":                   true,
		"New - Unsealed":               false,
		"New (Website Direct)":         true,
		"New (In-Store Pickup/Sale)":   false,
		"Brand New, English, In-Store": false,
		"Brand New, English, In Store": false,
		"Preorder, English":            false,
		"Russian, Tucson":              false,
		"Brand New, Japanese":          false,
		"Light Play, English":          false,
		"Damaged, English":             false,
	} {
		if got, _ := isNew(description); got != want {
			t.Errorf("%q: got %v", description, got)
		}
	}
}

func TestSealedPrice(t *testing.T) {
	const box, bundle = "The Hobbit Play Booster Box", "The Hobbit Bundle"
	b := &matcher.Backend{
		Game:           matcher.GameMagic,
		UUIDs:          map[string]*matcher.CardObject{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets:           map[string]*matcher.Set{"HOB": {Name: "The Hobbit", Code: "HOB"}},
	}
	b.AddSealed(box, box, "HOB", "", map[string]string{"shopId": "7"})
	b.AddSealed(bundle, bundle, "HOB", "", nil)
	b.SortSealed()
	b.IndexSets()

	s := newSealedScraper(b, store{key: "shop", shorthand: "SHOP", url: "https://shop.test"})
	s.rate = 0.5
	s.price([]product{
		{id: "7", name: "Anything the id names", path: "/catalog/a/7", variants: []variant{
			{id: "70", description: "Damaged, English", price: 50, quantity: 1},
			{id: "71", description: "Brand New, English", price: 0, quantity: 4},
			{id: "72", description: "Brand New, English", price: 200, quantity: 3},
		}},
		{id: "8", name: "The Hobbit - Bundle", path: "/catalog/a/8", variants: []variant{
			{id: "80", description: "Tucson, English", price: 60, quantity: 2},
			{id: "81", description: "Gilbert, English", price: 60, quantity: 1},
			// Beside a sealed copy, a card's grade is an opened one's
			{id: "82", description: "NM-Mint, English", price: 40, quantity: 1},
		}},
		{id: "9", name: "The Hobbit Play Booster Box", variants: []variant{
			{id: "90", description: "Brand New, English", price: 150, quantity: 1},
		}},
	})
	want := map[string][]mtgban.InventoryEntry{
		box: {{Price: 100, Quantity: 3, OriginalID: "7", InstanceID: "72", URL: "https://shop.test/catalog/a/7"}},
		bundle: {
			{Price: 30, Quantity: 2, OriginalID: "8", InstanceID: "80", URL: "https://shop.test/catalog/a/8"},
			{Price: 30, Quantity: 1, OriginalID: "8", InstanceID: "81", URL: "https://shop.test/catalog/a/8"},
		},
	}
	for uuid, offers := range want {
		got := slices.SortedFunc(slices.Values(s.inventory[uuid]), func(a, b mtgban.InventoryEntry) int {
			return strings.Compare(a.InstanceID, b.InstanceID)
		})
		if len(got) != len(offers) {
			t.Errorf("%s: got %d offers", uuid, len(got))
			continue
		}
		for i, w := range offers {
			g := got[i]
			if g.Price != w.Price || g.Quantity != w.Quantity || g.OriginalID != w.OriginalID ||
				g.InstanceID != w.InstanceID || g.URL != w.URL || g.Conditions != mtgban.NM {
				t.Errorf("%s: got %+v", uuid, g)
			}
		}
	}
}
