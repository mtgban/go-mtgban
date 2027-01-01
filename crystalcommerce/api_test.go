package crystalcommerce

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestParsePage(t *testing.T) {
	f, err := os.Open("testdata/page.html")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	products, err := parsePage(f, retail)
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 1 {
		t.Fatalf("got %d products, want 1", len(products))
	}
	p := products[0]
	if p.id != "767796" || p.name != "Adaptatron - 056/298 - Uncommon" || p.category != "Riftbound: Origins" ||
		!strings.HasPrefix(p.path, "/catalog/") {
		t.Errorf("got %+v", p)
	}
	// The page repeats a variant in each of its layouts
	want := []variant{
		{id: "17371659", description: "NM-Mint", price: 0.35, quantity: 4},
		{id: "17371660", description: "Lightly Played", price: 0.33, quantity: 1},
	}
	if !slices.Equal(p.variants, want) {
		t.Errorf("got %+v, want %+v", p.variants, want)
	}
}

func TestPageURL(t *testing.T) {
	c := newClient("https://shop.test", nil)
	const category = "search%5Bcategory_ids_with_descendants%5D%5B%5D="
	got := c.pageURL(retail, []int{12, 385}, 2)
	if !strings.Contains(got, category+"12&"+category+"385&") {
		t.Errorf("%s does not ask for both categories", got)
	}
	if !strings.Contains(got, "per_page=250&") {
		t.Errorf("%s does not ask for 250 products", got)
	}
	got = c.pageURL(buylist, []int{12}, 2)
	if !strings.HasPrefix(got, "https://shop.test/buylist/advanced_search?") || strings.Contains(got, "in_stock") {
		t.Errorf("%s is not the buylist's", got)
	}
	if !strings.Contains(got, "per_page=1000&") {
		t.Errorf("%s does not ask for 1,000 products", got)
	}
}

// TestParseResult reads the other theme, and what a discounted card costs.
func TestParseResult(t *testing.T) {
	const page = `<ul class="product-results"><li class="product">
<h4 class="title"><a href="/catalog/unstable/rumors_of_my_death/730393" itemprop="url">
<span itemprop="name">"Rumors of My Death..."<br><span>Unstable</span></span></a></h4>
<div class="variants-container list"><div class="variant-row">
<span class="variant-short-info">Lightly Played, English, <em>20 available</em></span>
<form class="add-to-cart-form" data-vid="21194975"><div class="product-price-qty">%s</div></form>
</div></div></li></ul>`
	for prices, want := range map[string]float64{
		`<span class="regular price">$0.45</span>`:                                       0.45,
		`<span class="msrp price">$0.95</span><span class="regular price">$0.90</span>`:  0.90,
		`<span class="regular price">$0.95</span><span class="other price">$0.90</span>`: 0,
	} {
		products, err := parsePage(strings.NewReader(fmt.Sprintf(page, prices)), retail)
		if err != nil || len(products) != 1 {
			t.Fatalf("got %v, %v", products, err)
		}
		p := products[0]
		if p.id != "730393" || p.name != `"Rumors of My Death..."` || p.category != "Unstable" {
			t.Errorf("got %+v", p)
		}
		sold := []variant{{id: "21194975", description: "Lightly Played, English", price: want, quantity: 20}}
		if !slices.Equal(p.variants, sold) {
			t.Errorf("%s: got %+v, want %+v", prices, p.variants, sold)
		}
	}
}

// TestParsePageLayouts reads what the shops' own changes to a theme moved:
// the image's link, the category and the variant's description.
func TestParsePageLayouts(t *testing.T) {
	const row = `<div class="variant-row"><span class="variant-short-info">NM-Mint, English, <em>4 In Stock</em></span>
<form class="add-to-cart-form" data-vid="9974813"><div class="product-price-qty"><span class="regular price">CAD$ 1,000.49</span></div></form></div>`
	for _, page := range []string{
		`<ul class="products"><li class="product"><a href="https://example.com/large/198.jpg" itemprop="url"></a>
<a href="/catalog/unfinity/brims/873039" itemprop="url"><h4 class="name">"Brims" Barone</h4></a><span class="category">Unfinity</span>
<div class="variants">` + row + `</div></li></ul>`,
		`<ul class="product-results"><li class="product"><h4 class="title" itemprop="name">
<a href="/catalog/unfinity/brims/873039" itemprop="url">"Brims" Barone</a></h4><span class="cat-name">Unfinity</span>
<div class="variants-container list">` + row + `</div></li></ul>`,
	} {
		products, err := parsePage(strings.NewReader(page), retail)
		if err != nil || len(products) != 1 {
			t.Fatalf("got %v, %v", products, err)
		}
		p := products[0]
		if p.id != "873039" || p.path != "/catalog/unfinity/brims/873039" || p.name != `"Brims" Barone` || p.category != "Unfinity" {
			t.Errorf("got %+v", p)
		}
		sold := []variant{{id: "9974813", description: "NM-Mint, English", price: 1000.49, quantity: 4}}
		if !slices.Equal(p.variants, sold) {
			t.Errorf("got %+v, want %+v", p.variants, sold)
		}
	}
}

func TestParsePageEnd(t *testing.T) {
	products, err := parsePage(strings.NewReader(`<p class="no-product">No products were found</p>`), retail)
	if err != nil || len(products) != 0 {
		t.Errorf("got %v, %v", products, err)
	}
	_, err = parsePage(strings.NewReader("<h1>Down for maintenance</h1>"), retail)
	if !errors.Is(err, errNoSearchPage) {
		t.Errorf("got %v, want %v", err, errNoSearchPage)
	}
}

func testProduct(id string) string {
	return `<li class="product"><a itemprop="url" href="/catalog/a/b/` + id + `"></a><h4 class="name">` + id + `</h4></li>`
}

// testPickup is a product sold only in store.
func testPickup(id string) string {
	return strings.Replace(testProduct(id), "<h4", `<span class="badge store-pickup">In-Store Pickup Only</span><h4`, 1)
}

// TestProducts walks a shop whose stock moved a page on while it was read, and
// which has a page of products sold only in store.
func TestProducts(t *testing.T) {
	pages := map[string]string{
		"1": `<ul class="products">` + testProduct("1") + testProduct("2") + `</ul>`,
		"2": `<ul class="products">` + testProduct("2") + testProduct("3") + `</ul>`,
		"3": `<ul class="products">` + testPickup("4") + testPickup("5") + `</ul>`,
		"4": `<ul class="products">` + testProduct("6") + `</ul>`,
		"5": `<p class="no-product"></p>`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("search[category_ids_with_descendants][]") != "8" || q.Get("search[in_stock]") != "1" {
			t.Errorf("asked for %s", r.URL)
		}
		_, _ = w.Write([]byte(pages[q.Get("page")]))
	}))
	defer srv.Close()

	c := &client{http: srv.Client(), url: srv.URL}
	var got []string
	err := c.products(context.Background(), retail, []int{8}, func(p product) { got = append(got, p.id) })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"1", "2", "3", "6"}) {
		t.Errorf("got %v", got)
	}
}

// TestProductsFails keeps a walk cut short from passing for a whole one.
func TestProductsFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "2" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`<ul class="products">` + testProduct("1") + `</ul>`))
	}))
	defer srv.Close()

	c := &client{http: srv.Client(), url: srv.URL}
	err := c.products(context.Background(), retail, []int{8}, func(product) {})
	if err == nil {
		t.Error("a refused page passed")
	}
}
