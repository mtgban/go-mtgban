package facetofacegames

import (
	"fmt"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// sealedBackend files a Magic set holding a product per TCGplayer id, and
// two products sharing one id.
func sealedBackend() *matcher.Backend {
	b := matcher.NewBackend()
	b.Game = matcher.GameMagic
	b.Sets["FDN"] = &matcher.Set{Code: "FDN", Name: "Foundations"}
	b.AllSets = []string{"FDN"}
	b.AddSealed("box", "Foundations Play Booster Box", "FDN", "", map[string]string{"tcgplayerProductId": "100"})
	b.AddSealed("bundle", "Foundations Bundle", "FDN", "", map[string]string{"tcgplayerProductId": "200"})
	b.AddSealed("deck1", "Foundations Starter Deck", "FDN", "", map[string]string{"tcgplayerProductId": "300"})
	b.AddSealed("deck2", "Foundations Starter Deck Bundle", "FDN", "", map[string]string{"tcgplayerProductId": "300"})
	b.AddSealed("etb", "Foundations Elite Trainer Box", "FDN", "", map[string]string{"tcgplayerProductId": "242434"})
	b.AddSealed("pack", "Foundations Jumpstart Booster Pack", "FDN", "", map[string]string{"mcmId": "400"})
	b.AddSealed("foilpack", "Foundations Collector Booster Pack", "FDN", "", map[string]string{"mcmId": "500"})
	return b
}

var sealedRows = []Row{
	// Another game's row comes first, so it would be the one kept.
	{Game: "Pokemon", TCGplayerID: "100", Sell: 999, Qty: 9, Buy: 999},
	{Game: "Magic: The Gathering", TCGplayerID: "100", Sell: 200, Qty: 3, Buy: 150, ShopifyURL: "https://facetofacegames.com/products/box"},
	{Game: "Magic: The Gathering", TCGplayerID: "200", Sell: 80, Qty: 0, Buy: 40, ShopifyURL: "https://facetofacegames.com/products/bundle"},
	// An id two products share names neither.
	{Game: "Magic: The Gathering", TCGplayerID: "300", Sell: 30, Qty: 1, Buy: 10},
	{Game: "Magic: The Gathering", TCGplayerID: "", Sell: 30, Qty: 1, Buy: 10},
	// A miniature files under the product it copies, here one out of stock.
	{Game: "Magic: The Gathering", Name: "World's Smallest - Foundations Bundle", TCGplayerID: "200", Sell: 40, Qty: 1},
}

// TestSealedPricesItsGamesRows prices the rows of the scraper's game whose
// TCGplayer id names one product, at the rate given, each half on its own.
func TestSealedPricesItsGamesRows(t *testing.T) {
	for _, tt := range []struct {
		desc                          string
		disableRetail, disableBuylist bool
		wantInventory, wantBuylist    []string
	}{
		{"both halves", false, false, []string{"box"}, []string{"box", "bundle"}},
		{"retail off", true, false, nil, []string{"box", "bundle"}},
		{"buylist off", false, true, []string{"box"}, nil},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			s, err := NewScraperSealed(sealedBackend(), "")
			if err != nil {
				t.Fatal(err)
			}
			s.SetConfig(mtgban.ScraperOptions{DisableRetail: tt.disableRetail, DisableBuylist: tt.disableBuylist})
			s.price(sealedRows, 0.5)

			if len(s.inventory) != len(tt.wantInventory) {
				t.Errorf("inventory holds %v, want %v", s.inventory, tt.wantInventory)
			}
			for _, uuid := range tt.wantInventory {
				entries := s.inventory[uuid]
				if len(entries) != 1 || entries[0].Price != 100 || entries[0].Quantity != 3 || entries[0].OriginalID != "100" {
					t.Errorf("inventory of %s = %+v, want 3 at 100", uuid, entries)
				}
			}
			if len(s.buylist) != len(tt.wantBuylist) {
				t.Errorf("buylist holds %v, want %v", s.buylist, tt.wantBuylist)
			}
			want := map[string][2]float64{"box": {75, 75}, "bundle": {20, 50}}
			for _, uuid := range tt.wantBuylist {
				entries := s.buylist[uuid]
				if len(entries) != 1 || entries[0].BuyPrice != want[uuid][0] || entries[0].PriceRatio != want[uuid][1] {
					t.Errorf("buylist of %s = %+v, want %v at a ratio of %v", uuid, entries, want[uuid][0], want[uuid][1])
				}
			}
		})
	}
}

func TestSealedCountsSkippedRows(t *testing.T) {
	s, err := NewScraperSealed(sealedBackend(), "")
	if err != nil {
		t.Fatal(err)
	}
	s.disableBuylist = true
	var last string
	s.logCallback = func(format string, a ...any) { last = fmt.Sprintf(format, a...) }
	s.price(sealedRows, 1)
	want := "[F2FSealed] Skipped rows: 1 of an id naming no one product, 1 with nothing to price, 1 without an id"
	if last != want {
		t.Errorf("closed on %q, want %q", last, want)
	}
}

// A row without a TCGplayer id is priced by its Cardmarket id or, for Magic,
// its name, and never as a language or a foil the product is not.
func TestSealedMatchesRowsWithoutATCGplayerID(t *testing.T) {
	s, err := NewScraperSealed(sealedBackend(), "")
	if err != nil {
		t.Fatal(err)
	}
	byTCG := s.backend.BuildSealedProductMap("tcgplayerProductId")
	byMkm := s.backend.BuildSealedProductMap("mcmId")
	for _, tt := range []struct {
		desc string
		row  Row
		want string
	}{
		{"its Cardmarket id", Row{Name: "Jumpstart Pack", CardmarketID: "400"}, "pack"},
		{"its name", Row{Name: "Foundations Bundle"}, "bundle"},
		{"a Pokemon Center id on the plain box", Row{Name: "Foundations Elite Trainer Box - Leafeon", TCGplayerID: "245376"}, "etb"},
		{"a Pokemon Center id on a Center box", Row{Name: "Foundations Elite Trainer Box - Pokemon Center", TCGplayerID: "245376"}, ""},
		{"a name another product's Cardmarket id contradicts", Row{Name: "Foundations Bundle", CardmarketID: "400"}, ""},
		{"a language the product is not", Row{Name: "Foundations Jumpstart Booster Pack - Japanese", CardmarketID: "400"}, ""},
		{"a copy in no named language", Row{Name: "Jumpstart Pack (Non-English)", CardmarketID: "400"}, ""},
		{"an English product naming Japan", Row{Name: "Jumpstart Pack (JP Exclusive)", CardmarketID: "400"}, "pack"},
		{"a count the id's is not", Row{Name: "Core Set Jumpstart Pack - Set of 4", CardmarketID: "400"}, ""},
		{"a kind of product the id's is not", Row{Name: "Foundations Jumpstart Booster Box", CardmarketID: "400"}, ""},
		{"a foil the product is not", Row{Name: "Foundations Collector Booster Pack - Foil Edition", CardmarketID: "500"}, ""},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			uuid, _, _ := s.match(tt.row, byTCG, byMkm)
			if uuid != tt.want {
				t.Errorf("match = %q, want %q", uuid, tt.want)
			}
		})
	}
}
