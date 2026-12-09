package games401

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeStorefront serves the products query the way the Storefront API
// does: oldest first, 250 a page, refusing a page past the window.
type fakeStorefront struct {
	products []shopifyProduct
	requests int
}

func (f *fakeStorefront) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.requests++
	var body struct {
		Variables struct {
			Query string `json:"query"`
			After string `json:"after"`
		} `json:"variables"`
	}
	err := json.NewDecoder(r.Body).Decode(&body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var matched []shopifyProduct
	_, since, found := strings.Cut(body.Variables.Query, "created_at:>='")
	since, _, _ = strings.Cut(since, "'")
	for _, product := range f.products {
		if !found || product.CreatedAt >= since {
			matched = append(matched, product)
		}
	}
	offset := 0
	if body.Variables.After != "" {
		offset, _ = strconv.Atoi(body.Variables.After)
	}
	w.Header().Set("Content-Type", "application/json")
	if offset+storefrontPage > storefrontWindow {
		fmt.Fprint(w, `{"errors":[{"message":"Platform limit for pagination exceeded"}]}`)
		return
	}
	end := min(offset+storefrontPage, len(matched))
	var response struct {
		Data struct {
			Products struct {
				PageInfo struct {
					HasNextPage bool   `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
				Nodes []shopifyProduct `json:"nodes"`
			} `json:"products"`
		} `json:"data"`
	}
	response.Data.Products.Nodes = matched[offset:end]
	response.Data.Products.PageInfo.HasNextPage = end < len(matched)
	response.Data.Products.PageInfo.EndCursor = strconv.Itoa(end)
	err = json.NewEncoder(w).Encode(response)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// A walk past the window starts a new query from the creation time it
// reached, and hands over the products sharing that time once.
func TestStorefrontProductsPastTheWindow(t *testing.T) {
	fake := &fakeStorefront{}
	start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range storefrontWindow + 600 {
		// Three products a second, so the window ends inside a second.
		created := start.Add(time.Duration(i/3) * time.Second)
		fake.products = append(fake.products, shopifyProduct{
			ID:        productGID + strconv.Itoa(i+1),
			CreatedAt: created.Format(time.RFC3339),
		})
	}
	server := httptest.NewServer(fake)
	defer server.Close()

	c := newClient()
	c.storefrontURL = server.URL
	handed := map[string]int{}
	err := c.storefrontProducts(t.Context(), `product_type:"Singles"`, func(product shopifyProduct) {
		handed[product.ID]++
	})
	if err != nil {
		t.Fatal(err)
	}
	if fake.requests <= storefrontWindow/storefrontPage {
		t.Errorf("%d requests never started a second query", fake.requests)
	}
	if len(handed) != len(fake.products) {
		t.Errorf("handed over %d of %d products", len(handed), len(fake.products))
	}
	for id, n := range handed {
		if n != 1 {
			t.Errorf("%s handed over %d times", id, n)
		}
	}
}

// A set is walked until a page comes back short.
func TestBuylistSetStopsAtAShortPage(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		var response buylistPage
		response.Page = page
		response.PerPage = 24
		for i := (page - 1) * 24; i < min(page*24, 50); i++ {
			response.Cards = append(response.Cards, buylistCard{ProductID: int64(i + 1)})
		}
		w.Header().Set("Content-Type", "application/json")
		err := json.NewEncoder(w).Encode(response)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	c := newClient()
	c.buylistURL = server.URL
	cards, err := c.buylistSet(t.Context(), "magic", "Alpha")
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 50 || requests != 3 {
		t.Errorf("read %d cards in %d requests, want 50 in 3", len(cards), requests)
	}
}

// A retired endpoint redirecting to the site's page is named as such.
func TestRedirectToAPageIsNotJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<!doctype html>")
	}))
	defer server.Close()

	c := newClient()
	c.buylistURL = server.URL
	_, err := c.buylistSets(t.Context(), "magic")
	if err == nil || !strings.Contains(err.Error(), "not JSON") {
		t.Errorf("got %v, want a refusal naming the page", err)
	}
}
