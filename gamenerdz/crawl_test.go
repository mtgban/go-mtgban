package gamenerdz

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/internal/jsonflex"
	"github.com/mtgban/go-mtgban/internal/storepass"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// fakeStorePass serves a fixture the way the platform does: a result window
// of a few pages per ordering, a page size per mode, a page count that
// understates the feed, the three slicing filters, and one page that fails.
type fakeStorePass struct {
	products []GNProduct
	window   int
	pageSize map[string]int

	mu       sync.Mutex
	requests int
}

func (f *fakeStorePass) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests++
	f.mu.Unlock()

	q := r.URL.Query()
	if strings.HasSuffix(r.URL.Path, "/filters/sets") {
		names := map[string]bool{}
		for _, product := range f.products {
			names[product.ProductData.SetName] = true
		}
		var resp struct {
			Sets []map[string]string `json:"sets"`
		}
		for _, name := range slices.Sorted(maps.Keys(names)) {
			resp.Sets = append(resp.Sets, map[string]string{"name": name})
		}
		_ = json.NewEncoder(w).Encode(resp)
		return
	}

	mode := modeBuylist
	if q.Get(modeRetail) == "true" {
		mode = modeRetail
	}
	var rows []GNProduct
	for _, product := range f.products {
		if mode == modeRetail && q.Get("in_stock") == "true" && product.RetailVariants[0].InventoryLevel < 1 {
			continue
		}
		if q.Has("rarity") && product.ProductData.Rarity != q.Get("rarity") {
			continue
		}
		if q.Has("finish") && product.SelectedFinish != q.Get("finish") {
			continue
		}
		if q.Has("set_name") && product.ProductData.SetName != q.Get("set_name") {
			continue
		}
		rows = append(rows, product)
	}
	slices.SortFunc(rows, func(a, b GNProduct) int {
		return strings.Compare(a.DisplayName+a.ID, b.DisplayName+b.ID)
	})
	if q.Get("sort") == storepass.SortBackward {
		slices.Reverse(rows)
	}

	size := f.pageSize[mode]
	pages := (len(rows) + size - 1) / size
	if q.Get("with_count") == "true" {
		_ = json.NewEncoder(w).Encode(GNResponse{Count: len(rows), Pages: max(pages/2, 1)})
		return
	}

	page, _ := strconv.Atoi(q.Get("page"))
	if mode == modeBuylist && page == 2 && q.Get("sort") == storepass.SortBackward && len(q["rarity"]) == 0 {
		http.Error(w, "boom", http.StatusInternalServerError)
		return
	}
	var served []GNProduct
	if page >= 1 && page <= f.window {
		start := (page - 1) * size
		served = rows[min(start, len(rows)):min(start+size, len(rows))]
	}
	_ = json.NewEncoder(w).Encode(GNResponse{Products: served})
}

// crawlFixture lists two finishes of the first cards of a few sets, a
// retail stock that leaves some out of the in-stock feed, and the two kinds
// of product the crawl holds back until it has been everywhere.
func crawlFixture(t *testing.T, b *matcher.Backend) []GNProduct {
	t.Helper()
	var products []GNProduct
	add := func(product GNProduct) {
		n := len(products) + 1
		product.ID = fmt.Sprintf("p%04d", n)
		product.ProductID = int64(n)
		product.BuyVariants[0].ID = int64(n)
		products = append(products, product)
	}
	for _, code := range []string{"MH3", "WOE", "DFT"} {
		set, err := b.GetSet(code)
		if err != nil {
			t.Fatal(err)
		}
		cards := 0
		for _, card := range set.Cards {
			tcgID, _ := strconv.ParseInt(card.Identifiers["tcgplayerProductId"], 10, 64)
			if tcgID == 0 || !slices.Contains(card.Finishes, "nonfoil") || !slices.Contains(card.Finishes, "foil") {
				continue
			}
			cards++
			if cards > 40 {
				break
			}
			for _, foil := range []bool{false, true} {
				finish, marker, suffix := "nonfoil", "", ""
				if foil {
					finish, marker, suffix = "foil", "-F", " Foil"
				}
				price := float64(len(products)%17) + 1.5
				stock := len(products) % 3
				add(GNProduct{
					DisplayName:    fmt.Sprintf("%s (%s-%s) - %s%s", card.Name, code, card.Number, set.Name, suffix),
					Price:          price,
					SelectedFinish: finish,
					ProductData: GNProductData{
						Set:          jsonflex.String(strings.ToLower(code)),
						SetName:      set.Name,
						CatalogSet:   set.Name,
						Rarity:       card.Rarity,
						TCGProductID: tcgID,
						Number:       jsonflex.String(card.Number),
					},
					BuyVariants: []GNBuyVariant{{Title: "Default Title", OfferPrice: price / 2}},
					RetailVariants: []GNRetailVariant{{
						SKU:            fmt.Sprintf("MTG-%s-%s%s-%010d", code, card.Number, marker, len(products)),
						Price:          price,
						InventoryLevel: stock,
					}},
				})
			}
		}
	}

	held := func(sku, display, set, finish string, price float64) {
		product := product(sku, display, set)
		product.Price = price
		product.SelectedFinish = finish
		product.ProductData.SetName = "Held Products"
		product.ProductData.Rarity = "rare"
		product.BuyVariants = []GNBuyVariant{{Title: "Default Title", OfferPrice: price / 2}}
		product.RetailVariants[0].Price = price
		product.RetailVariants[0].InventoryLevel = 1
		add(product)
	}
	// A body another product's, told by the finish twin disagreeing.
	held("MTG-RNA-249-F-6NUARTU9FH", "Gruul Guildgate (RNA-249) - Ravnica Allegiance Foil", "rna", "foil", 0.62)
	held("MTG-RNA-249-6NUARTU9FH", "Gruul Guildgate (RNA-249) - Ravnica Allegiance", "pre", "nonfoil", 34.60)
	// A finish field alone saying foil, read against its sibling's price.
	held("MTG-9ED-289-F-AMGOSOAL3W", "Booby Trap (9ED-289) - 9th Edition Foil", "9ed", "foil", 9.89)
	held("MTG-9ED-289-AMGOSOAL3W", "Booby Trap (9ED-289) - 9th Edition", "9ed", "foil", 0.48)
	return products
}

// direct prices every product of one mode the way the crawl does once it has
// seen them all, without paging: what a crawl that missed nothing it could
// reach has to arrive at.
func direct(gn *Gamenerdz, mode string, products []GNProduct) {
	state := &crawlState{bodies: map[string]map[string]bool{}, foilPrices: map[string]float64{}}
	for _, product := range products {
		if mode == modeRetail && product.RetailVariants[0].InventoryLevel < 1 {
			continue
		}
		if gn.admit(product, state) {
			state.held = append(state.held, product)
			continue
		}
		_ = gn.processProduct(mode, product)
	}
	gn.release(mode, state)
	if mode == modeBuylist {
		gn.dropUnbought()
	}
}

// The crawl reaches past the result window by paging both ways and slicing,
// and survives a failing page, so it prices exactly what processing every
// product directly does.
func TestCrawlMatchesDirect(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	products := crawlFixture(t, b)
	fake := &fakeStorePass{
		products: products,
		window:   4,
		pageSize: map[string]int{modeRetail: 10, modeBuylist: 12},
	}
	server := httptest.NewServer(fake)
	defer server.Close()

	var logMu sync.Mutex
	var logs []string
	crawled, err := NewScraper(b)
	if err != nil {
		t.Fatal(err)
	}
	crawled.client = storepass.NewClient(server.URL, storeID, GameMagic)
	crawled.logCallback = func(format string, a ...any) {
		logMu.Lock()
		logs = append(logs, fmt.Sprintf(format, a...))
		logMu.Unlock()
	}
	err = crawled.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	want, err := NewScraper(b)
	if err != nil {
		t.Fatal(err)
	}
	direct(want, modeRetail, products)
	direct(want, modeBuylist, products)

	if len(want.Inventory()) == 0 || len(want.Buylist()) == 0 {
		t.Fatal("the fixture prices nothing")
	}
	diffRecords(t, "inventory", inventoryLines(crawled.Inventory()), inventoryLines(want.Inventory()))
	diffRecords(t, "buylist", buylistLines(crawled.Buylist()), buylistLines(want.Buylist()))

	joined := strings.Join(logs, "\n")
	for _, axis := range []string{"splitting by rarity", "splitting by finish"} {
		if !strings.Contains(joined, axis) {
			t.Errorf("the fixture never needed %q; it no longer exercises the window", axis)
		}
	}
	if !strings.Contains(joined, "page 2") {
		t.Error("the failing page was never requested")
	}
}

func inventoryLines(record mtgban.InventoryRecord) []string {
	var lines []string
	for cardID, entries := range record {
		for _, e := range entries {
			lines = append(lines, fmt.Sprintf("%s %s %.2f %d %s %s", cardID, e.Conditions, e.Price, e.Quantity, e.OriginalID, e.InstanceID))
		}
	}
	slices.Sort(lines)
	return lines
}

func buylistLines(record mtgban.BuylistRecord) []string {
	var lines []string
	for cardID, entries := range record {
		for _, e := range entries {
			lines = append(lines, fmt.Sprintf("%s %s %.2f %.2f %d %s %s", cardID, e.Conditions, e.BuyPrice, e.PriceRatio, e.Quantity, e.OriginalID, e.InstanceID))
		}
	}
	slices.Sort(lines)
	return lines
}

func diffRecords(t *testing.T, what string, got, want []string) {
	t.Helper()
	if slices.Equal(got, want) {
		return
	}
	gotSet := map[string]bool{}
	for _, line := range got {
		gotSet[line] = true
	}
	wantSet := map[string]bool{}
	for _, line := range want {
		wantSet[line] = true
	}
	for _, line := range want {
		if !gotSet[line] {
			t.Errorf("%s: crawl missed %s", what, line)
		}
	}
	for _, line := range got {
		if !wantSet[line] {
			t.Errorf("%s: crawl added %s", what, line)
		}
	}
}
