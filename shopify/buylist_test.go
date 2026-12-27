package shopify

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/internal/storepass"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// TestBuylist reads a page of Hobbiesville's Magic buylist: a plain offer, one
// with a hidden and an unpriced grade, a Japanese copy, a sealed product and
// another card under Zhulodok's title.
func TestBuylist(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	page, err := os.ReadFile("testdata/hobbiesville_buylist.json")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") != "" && r.URL.Query().Get("page") != "1" {
			_, _ = fmt.Fprint(w, `{"products":[]}`)
			return
		}
		_, _ = w.Write(page)
	}))
	defer server.Close()

	i := slices.IndexFunc(stores, func(s store) bool { return s.key == "hobbiesville" })
	s, err := newScraper(b, stores[i])
	if err != nil {
		t.Fatal(err)
	}
	buying, err := newBuyer(s)
	if err != nil {
		t.Fatal(err)
	}
	buying.rates = map[string]float64{"cad": 0.5}
	crawler := storepass.Crawler{Client: storepass.NewClient(server.URL, "store", "line"), MaxConcurrency: 1, Strict: true}
	_, err = crawler.Crawl(context.Background(), storepass.ModeBuylist, buying.processOffers)
	if err != nil {
		t.Fatal(err)
	}

	if buying.refused != 1 {
		t.Errorf("%d offers refused, want the one pictured as another card", buying.refused)
	}
	got := map[string][]mtgban.BuylistEntry{}
	for cardID, entries := range buying.Buylist() {
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		got[co.String()] = entries
	}
	if len(got) != 2 {
		t.Errorf("%d cards bought, want 2: %v", len(got), got)
	}
	plain := got["Arcane Denial|DRC|70|nonfoil"]
	if len(plain) != 3 || plain[0].Conditions != mtgban.NM || plain[0].BuyPrice != 0.845 || plain[1].Conditions != mtgban.SP || plain[2].Conditions != mtgban.MP {
		t.Errorf("Arcane Denial: got %+v", plain)
	}
	hidden := got["Aatchik, Emerald Radian|DFT|187|foil"]
	if len(hidden) != 1 || hidden[0].Conditions != mtgban.NM {
		t.Errorf("Aatchik: got %+v", hidden)
	}
}

// TestBuyerHalves runs either half alone, and only where the shop has two.
func TestBuyerHalves(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	scraper, err := mtgban.NewScraper(b, "hobbiesville", mtgban.WithBuylistOnly())
	if err != nil {
		t.Fatal(err)
	}
	buying, ok := scraper.(*buyer)
	if !ok || !buying.disableRetail || buying.disableBuylist {
		t.Errorf("got %+v", scraper)
	}
	scraper, err = mtgban.NewScraper(b, "spankys")
	if err != nil {
		t.Fatal(err)
	}
	_, ok = scraper.(mtgban.Vendor)
	if ok {
		t.Error("a shop with no buylist is a vendor")
	}
}

// TestBuyFoils files a foil by StorePass's finish where the tag says Normal.
func TestBuyFoils(t *testing.T) {
	b := gametest.Backend(t, matcher.GameFleshAndBlood)
	i := slices.IndexFunc(stores, func(s store) bool { return s.key == "hobbiesville" })
	s, err := newScraper(b, stores[i])
	if err != nil {
		t.Fatal(err)
	}
	buying, err := newBuyer(s)
	if err != nil {
		t.Fatal(err)
	}
	buying.rates = map[string]float64{"cad": 1}
	for finish, price := range map[string]float64{"Normal": 0.3, "Rainbow Foil": 0.9} {
		offer := storepass.BuyVariant{ID: 1, Title: "NM", OfferPrice: price}
		offer.NativeBuylist.Schedule.Currency = "CAD"
		buying.processOffers(storepass.Product{
			DisplayName: "Aether Quickening (Blue) (DYN199) - Dynasty", Vendor: "Dynasty", ProductType: "Single",
			SelectedFinish: finish, Tags: []string{"Finish_Normal"},
			RetailVariants: []storepass.RetailVariant{{ID: 1, SKU: "FAB-DYN199-N-453423-1"}},
			BuyVariants:    []storepass.BuyVariant{offer},
		})
	}
	got := map[string]float64{}
	for cardID, entries := range buying.Buylist() {
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		got[co.String()] = entries[0].BuyPrice
	}
	if len(got) != 2 || got["Aether Quickening (Blue)|DYN|DYN199|nonfoil"] != 0.3 || got["Aether Quickening (Blue)|DYN|DYN199|rainbowfoil"] != 0.9 {
		t.Errorf("got %v", got)
	}
}

// TestBuyFinishes takes StorePass's finish where the title is silent, and
// skips an offer whose title says another or that states none beside its title's.
func TestBuyFinishes(t *testing.T) {
	b := gametest.Backend(t, matcher.GamePokemon)
	i := slices.IndexFunc(stores, func(s store) bool { return s.key == "hobbiesville" })
	s, err := newScraper(b, stores[i])
	if err != nil {
		t.Fatal(err)
	}
	buying, err := newBuyer(s)
	if err != nil {
		t.Fatal(err)
	}
	buying.rates = map[string]float64{"cad": 1}
	offer := storepass.BuyVariant{ID: 1, Title: "NM", OfferPrice: 92.63}
	offer.NativeBuylist.Schedule.Currency = "CAD"
	for _, sp := range []storepass.Product{
		{DisplayName: "Pichu (58/165) - Rare", Vendor: "Expedition", SelectedFinish: "Reverse Holofoil",
			RetailVariants: []storepass.RetailVariant{{ID: 1, SKU: "PKM-E-058-RH-R-88015-1"}}},
		{DisplayName: "Flygon (015/97) - Reverse Holofoil - Rare", Vendor: "Dragon", SelectedFinish: "Normal",
			RetailVariants: []storepass.RetailVariant{{ID: 1, SKU: "PKM-D-015-RH-R-85522-1"}}},
		{DisplayName: "Keldeo (BW60/101) Promo  Holofoil", Vendor: "Black and White Promos",
			RetailVariants: []storepass.RetailVariant{{ID: 1, SKU: "PKM-BBSP-BW60-H-1"}}},
	} {
		sp.ProductType, sp.BuyVariants = "Single", []storepass.BuyVariant{offer}
		buying.processOffers(sp)
	}
	if len(buying.buylist) != 1 || buying.refused != 2 {
		t.Fatalf("%d cards, %d refused", len(buying.buylist), buying.refused)
	}
	for cardID := range buying.buylist {
		co, err := b.GetUUID(cardID)
		if err != nil || co.String() != "Pichu|EX|58|reverseholofoil" {
			t.Errorf("got %s, %v", co, err)
		}
	}
}

// TestTakeFinish skips a Magic title naming a foil StorePass pays as nonfoil,
// and takes the foil a title leaves out.
func TestTakeFinish(t *testing.T) {
	b := &buyer{Shopify: &Shopify{backend: &matcher.Backend{Game: matcher.GameMagic}}}
	l := listing{foil: true}
	if b.takeFinish(&l, "nonfoil") {
		t.Error("a foil was taken at the nonfoil's price")
	}
	l = listing{etched: true}
	if b.takeFinish(&l, "nonfoil") {
		t.Error("an etched foil was taken at the nonfoil's price")
	}
	l = listing{}
	if b.takeFinish(&l, "") {
		t.Error("an offer of no finish was taken")
	}
	if !b.takeFinish(&l, "foil") || !l.foil || l.etched {
		t.Error("an unworded foil was not taken as one")
	}
	l = listing{}
	if !b.takeFinish(&l, "etched") || !l.etched {
		t.Error("an unworded etched foil was not taken as one")
	}
}
