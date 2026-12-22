package crystalcommerce

import (
	"context"
	"errors"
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
	products, err := parsePage(f)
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

func TestParsePageEnd(t *testing.T) {
	products, err := parsePage(strings.NewReader(`<p class="no-product">No products were found</p>`))
	if err != nil || len(products) != 0 {
		t.Errorf("got %v, %v", products, err)
	}
	_, err = parsePage(strings.NewReader("<h1>Down for maintenance</h1>"))
	if !errors.Is(err, errNoSearchPage) {
		t.Errorf("got %v, want %v", err, errNoSearchPage)
	}
}

func testProduct(id string) string {
	return `<li class="product"><a itemprop="url" href="/catalog/a/b/` + id + `"></a><h4 class="name">` + id + `</h4></li>`
}

// TestProducts walks a shop whose stock moved a page on while it was read.
func TestProducts(t *testing.T) {
	pages := map[string]string{
		"1": `<ul class="products">` + testProduct("1") + testProduct("2") + `</ul>`,
		"2": `<ul class="products">` + testProduct("2") + testProduct("3") + `</ul>`,
		"3": `<p class="no-product"></p>`,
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
	err := c.products(context.Background(), 8, func(p product) { got = append(got, p.id) })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"1", "2", "3"}) {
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
	err := c.products(context.Background(), 8, func(product) {})
	if err == nil {
		t.Error("a refused page passed")
	}
}
