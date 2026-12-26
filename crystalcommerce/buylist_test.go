package crystalcommerce

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

const theoristName = "The Theorist, Jace Beleren - Fracture Foil - Showcase"

// TestParseBuying reads a buylist in the layouts the shops have it in. Each
// repeats the best variant ahead of the list of all.
func TestParseBuying(t *testing.T) {
	const path = "/buylist/reality_fracture/jace/792352"
	const head = `<a href="` + path + `" itemprop="url"><h4 class="name">` + theoristName + `</h4></a><span class="category">Reality Fracture</span>`
	const best = `<div class="list-variants list"><div class="variant-row"><span class="variant-short-info variant-description">NM-Mint, English</span>
<span class="variant-short-info variant-qty">Limit 4</span><form class="add-to-cart-form" data-vid="17"><div class="product-price-qty">
<span class="regular price"><span class="regular price">$1,233.00</span><span class="store-credit"> / $1,602.90</span></span></div></form></div></div>`
	for name, page := range map[string]string{
		"detailed": `<ul class="products"><li class="product">` + head + best + `<div class="variants"><div class="variant-row">
<span class="variant-short-info">NM-Mint, English, <em>Buylist Limit 4</em></span><form class="add-to-cart-form" data-vid="17">
<span class="regular price"><span class="regular price">$1,233.00</span></span></form></div>
<div class="variant-row"><span class="variant-short-info">Damaged, English</span><a>Wishlist</a></div></div></li></ul>`,
		"best alone": `<ul class="products"><li class="product">` + head + best + `<div class="variants"><div class="variant-row">
<span class="variant-short-info">NM-Mint, English</span><a>Wishlist</a></div></div></li></ul>`,
		"results": `<ul class="product-results"><li class="product"><h4 class="title"><a href="` + path + `" itemprop="url">` + theoristName + `</a></h4>
<span class="cat-name">Reality Fracture</span><div class="variants-container list"><div class="variant-row">
<span class="variant-short-info">NM-Mint, English, <em>Buy qty 4</em></span><form class="add-to-cart-form" data-vid="17">
<span class="regular price cash">Cash: $1,233.00</span><span class="regular price trade">Credit: $1,602.90</span></form></div></div></li></ul>`,
	} {
		products, err := parsePage(strings.NewReader(page), buylist)
		if err != nil || len(products) != 1 {
			t.Errorf("%s: got %v, %v", name, products, err)
			continue
		}
		p := products[0]
		if p.id != "792352" || p.path != path || p.name != theoristName || p.category != "Reality Fracture" {
			t.Errorf("%s: got %+v", name, p)
		}
		want := []variant{{id: "17", description: "NM-Mint, English", price: 1233, quantity: 4}}
		if !slices.Equal(p.variants, want) {
			t.Errorf("%s: got %+v, want %+v", name, p.variants, want)
		}
	}
}

// TestParseBuyingLimit reads how many copies a row says the shop takes.
func TestParseBuyingLimit(t *testing.T) {
	for limit, want := range map[string][]int{
		"Limit 17": {17}, "Buylist limit 4": {4}, "Buy qty 1,000": {1000}, "No limit": {0}, "": {0}, "Limit 0": nil,
	} {
		products, err := parsePage(strings.NewReader(`<ul class="products"><li class="product"><div class="variants"><div class="variant-row">
<span class="variant-short-info">NM-Mint, English, <em>`+limit+`</em></span><form class="add-to-cart-form" data-vid="17">
<span class="regular price">$12.00</span></form></div></div></li></ul>`), buylist)
		if err != nil || len(products) != 1 {
			t.Fatalf("%q: got %v, %v", limit, products, err)
		}
		var got []int
		for _, v := range products[0].variants {
			got = append(got, v.quantity)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", limit, got, want)
		}
	}
}

// TestBuyer loads both halves of a shop. Its branches offer one price for a
// grade, which is one offer.
func TestBuyer(t *testing.T) {
	b := gametest.Backend(t, matcher.GameLorcana)
	const product = `<li class="product"><a href="%s/fabled/circle/7" itemprop="url"><h4 class="name">Circle of Life - 225/204 - Enchanted - Holofoil</h4></a>
<span class="category">Fabled (Set 9)</span><div class="variants">%s</div></li>`
	row := func(description string, price float64) string {
		return fmt.Sprintf(`<div class="variant-row"><span class="variant-short-info">%s, <em>Limit 4</em></span>
<form class="add-to-cart-form" data-vid="1"><span class="regular price">$%.2f</span></form></div>`, description, price)
	}
	fails := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case fails != "" && strings.HasPrefix(r.URL.Path, fails):
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Query().Get("page") != "1":
			fmt.Fprint(w, `<p class="no-product"></p>`)
		case strings.HasPrefix(r.URL.Path, "/buylist/"):
			fmt.Fprintf(w, `<ul class="products">`+product+`</ul>`, "/buylist",
				row("Near Mint: Tucson", 50)+row("Near Mint: Glendale", 50)+row("Light Play: Tucson", 40))
		default:
			fmt.Fprintf(w, `<ul class="products">`+product+`</ul>`, "/catalog",
				`<div class="variant-row"><span class="variant-qty">2 In Stock</span><form class="add-to-cart-form" data-vid="1" data-variant="Near Mint" data-price="$100.00"></form></div>`)
		}
	}))
	defer server.Close()

	load := func(opt mtgban.ScraperOptions) (*Buyer, error) {
		scraper := newBuyer(newScraper(b, store{currency: "USD", url: server.URL, credit: 1.3, games: map[matcher.Game]int{matcher.GameLorcana: 8}}))
		scraper.client = &client{http: server.Client(), url: server.URL}
		scraper.SetConfig(opt)
		return scraper, scraper.Load(context.Background())
	}

	scraper, err := load(mtgban.ScraperOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(scraper.Inventory()) != 1 || len(scraper.Buylist()) != 1 {
		t.Fatalf("got %+v and %+v, want a card each", scraper.Inventory(), scraper.Buylist())
	}
	for _, offers := range scraper.Buylist() {
		if len(offers) != 2 {
			t.Fatalf("got %+v, want an offer for each grade", offers)
		}
		for i, want := range []mtgban.BuylistEntry{
			{Conditions: mtgban.NM, BuyPrice: 50, PriceRatio: 50},
			{Conditions: mtgban.SP, BuyPrice: 40, PriceRatio: 40},
		} {
			got := offers[i]
			if got.Conditions != want.Conditions || got.BuyPrice != want.BuyPrice || got.PriceRatio != want.PriceRatio ||
				got.Quantity != 4 || got.OriginalID != "7" || got.URL != server.URL+"/buylist/fabled/circle/7" {
				t.Errorf("got %+v, want %+v", got, want)
			}
		}
	}
	if scraper.Info().CreditMultiplier != 1.3 {
		t.Errorf("got a credit of %v", scraper.Info().CreditMultiplier)
	}

	scraper, err = load(mtgban.ScraperOptions{DisableRetail: true})
	if err != nil || len(scraper.Inventory()) != 0 || len(scraper.Buylist()) != 1 {
		t.Errorf("got %v and %v, %v without retail", scraper.Inventory(), scraper.Buylist(), err)
	}

	// One half failing says so of itself alone
	fails = "/buylist/"
	scraper, err = load(mtgban.ScraperOptions{})
	if !errors.Is(err, mtgban.ErrBuylistLoad) || errors.Is(err, mtgban.ErrInventoryLoad) || len(scraper.Inventory()) != 1 {
		t.Errorf("got %v with %d for sale", err, len(scraper.Inventory()))
	}
}
