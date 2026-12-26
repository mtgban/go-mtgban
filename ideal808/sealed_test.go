package ideal808

import (
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// TestSealedPrice places a product by TCGplayer's id whatever its title, and
// by its name where the datastore lacks the id.
func TestSealedPrice(t *testing.T) {
	const box, pack, deck = "Odyssey Booster Box", "Odyssey Booster Pack", "Odyssey Theme Deck"
	b := &matcher.Backend{
		Game:           matcher.GameMagic,
		UUIDs:          map[string]*matcher.CardObject{},
		CanonicalNames: map[string]string{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets:           map[string]*matcher.Set{"ODY": {Name: "Odyssey", Code: "ODY"}},
	}
	b.AddSealed(box, box, "ODY", "", map[string]string{"tcgplayerProductId": "11"})
	b.AddSealed(pack, pack, "ODY", "", nil)
	b.AddSealed(deck, deck, "ODY", "", map[string]string{"tcgplayerProductId": "15"})
	b.SortSealed()
	b.IndexSets()

	s := newSealedScraper(b)
	s.price([]product{
		// A box with a picture of the shop's own, ahead of the one with the id
		{id: "7", name: "Odyssey - Booster Box", set: "Odyssey", path: "/late", price: 6, quantity: 1},
		{id: "1", tcgID: "11", name: "Unlimited Edition", set: "Odyssey", path: "/box", price: 900, quantity: 2},
		{id: "2", tcgID: "12", name: "Odyssey - Booster Pack", set: "Odyssey", path: "/pack", price: 70, quantity: 3},
		// Another product, whose title is the first one's
		{id: "3", tcgID: "13", name: "Odyssey - Booster Box", set: "Odyssey", path: "/other", price: 5, quantity: 1},
		{id: "4", tcgID: "14", name: "Odyssey - Booster Pack (Japanese)", set: "Odyssey", path: "/jp", price: 9, quantity: 1},
		// Two with pictures of the shop's own, which say no id
		{id: "5", name: "Odyssey - Theme Deck", set: "Odyssey", path: "/deck", price: 20, quantity: 1},
		{id: "6", name: "Odyssey - Mystery Tin", set: "Odyssey", path: "/tin", price: 30, quantity: 1},
	})
	for uuid, want := range map[string]mtgban.InventoryEntry{
		box:  {Price: 900, Quantity: 2, OriginalID: "11", InstanceID: "1", URL: retailURL + "/box"},
		pack: {Price: 70, Quantity: 3, OriginalID: "12", InstanceID: "2", URL: retailURL + "/pack"},
		deck: {Price: 20, Quantity: 1, InstanceID: "5", URL: retailURL + "/deck"},
	} {
		got := s.Inventory()[uuid]
		if len(got) != 1 {
			t.Errorf("%s: got %+v, want one", uuid, got)
			continue
		}
		if g := got[0]; g.Price != want.Price || g.Quantity != want.Quantity || g.OriginalID != want.OriginalID ||
			g.InstanceID != want.InstanceID || g.URL != want.URL || g.Conditions != mtgban.NM {
			t.Errorf("%s: got %+v, want %+v", uuid, g, want)
		}
	}
}
