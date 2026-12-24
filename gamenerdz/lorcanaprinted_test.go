package gamenerdz

import (
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"

	_ "github.com/mtgban/go-mtgban/matcher/lorcana"
)

// TestResolveProductLorcanaUnsoldFinish pins the two skips. A "(N)" promo
// number names its printing without its finish, so a plain listing can land
// on a printing that was only ever made foil: Pegasus - Gift for Hercules (1)
// is sold Holofoil only. And a shelf ending on a foil finish over a card sold
// in none is a foil of the regular art: Agnarr's foil is its Panorama, which
// the storefront lists as a "(Foil)" product of its own.
func TestResolveProductLorcanaUnsoldFinish(t *testing.T) {
	b := gametest.Backend(t, matcher.GameLorcana)
	gn, err := NewScraper(b)
	if err != nil {
		t.Fatal(err)
	}
	products := []GNProduct{
		{
			ID:          "pegasus-normal",
			DisplayName: "Pegasus - Gift for Hercules (1) - Disney Lorcana Promo Cards",
			ProductData: GNProductData{SetName: "Disney Lorcana Promo Cards"},
		},
		{
			ID:             "TidBCfaGbJ",
			DisplayName:    "Agnarr - King of Arendelle (114/204) - Winterspell Cold Foil",
			SelectedFinish: "Normal",
			ProductData:    GNProductData{SetName: "Winterspell"},
		},
	}
	for _, product := range products {
		got, err := gn.resolveProduct(modeBuylist, product)
		if err != nil {
			t.Fatal(err)
		}
		if got != "" {
			co, _ := b.GetUUID(got)
			t.Errorf("resolveProduct(%q) = %s (%v), want skipped: the printing is not sold in that finish",
				product.DisplayName, got, co)
		}
	}
}
