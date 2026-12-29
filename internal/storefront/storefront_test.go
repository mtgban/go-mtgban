package storefront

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

// TestProducts walks two pages, handing over once a product both serve.
func TestProducts(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body struct {
			Variables struct {
				After string `json:"after"`
			} `json:"variables"`
		}
		err := json.NewDecoder(r.Body).Decode(&body)
		if err != nil {
			t.Error(err)
		}
		if body.Variables.After == "" {
			fmt.Fprint(w, `{"data":{"products":{"pageInfo":{"hasNextPage":true,"endCursor":"c"},"nodes":[{"id":"1"},{"id":"2"}]}}}`)
			return
		}
		fmt.Fprint(w, `{"data":{"products":{"pageInfo":{},"nodes":[{"id":"2"},{"id":"3"}]}}}`)
	}))
	defer server.Close()

	var got []string
	err := New(server.Client(), server.URL).Products(t.Context(), "", func(p Product) { got = append(got, p.ID) })
	if err != nil || calls != 2 || strings.Join(got, " ") != "1 2 3" {
		t.Errorf("got %q in %d calls (%v)", got, calls, err)
	}
}

func TestProductsError(t *testing.T) {
	calls, refusals, cut := 0, 1, 2
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == cut {
			w.Header().Set("Content-Length", "100")
			fmt.Fprint(w, `{"data"`)
			return
		}
		if calls <= refusals {
			fmt.Fprint(w, `{"errors":[{"message":"Throttled"}]}`)
			return
		}
		fmt.Fprint(w, `{"data":{"products":{"nodes":[{"id":"1"}]}}}`)
	}))
	defer server.Close()
	c := New(server.Client(), server.URL)
	c.refusalPause = 0

	served := 0
	err := c.Products(t.Context(), "", func(Product) { served++ })
	if err != nil || served != 1 {
		t.Errorf("one refusal and one cut answer: got %d products (%v), want 1", served, err)
	}
	calls, refusals, cut = 0, refusalTries, 0
	err = c.Products(t.Context(), "", func(Product) {})
	if err == nil {
		t.Error("an error answer passed for an empty shop")
	}
}

// A walk past the window starts a new query from the creation time it
// reached, and hands over the products sharing that time once.
func TestProductsPastTheWindow(t *testing.T) {
	const total = searchWindow + 600
	start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	// Three products a second, so the window ends inside a second.
	created := func(i int) string { return start.Add(time.Duration(i/3) * time.Second).Format(time.RFC3339) }

	queries := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Variables struct {
				Query string `json:"query"`
				After string `json:"after"`
			} `json:"variables"`
		}
		err := json.NewDecoder(r.Body).Decode(&body)
		if err != nil {
			t.Error(err)
		}
		queries[body.Variables.Query] = true
		first := 0
		_, since, _ := strings.Cut(body.Variables.Query, "created_at:>='")
		since, _, _ = strings.Cut(since, "'")
		for since != "" && created(first) < since {
			first++
		}
		offset, _ := strconv.Atoi(body.Variables.After)
		if offset+PageSize > searchWindow {
			fmt.Fprint(w, `{"errors":[{"message":"Platform limit for pagination exceeded"}]}`)
			return
		}
		var page productPage
		for i := first + offset; i < min(first+offset+PageSize, total); i++ {
			page.Products.Nodes = append(page.Products.Nodes, Product{ID: strconv.Itoa(i), CreatedAt: created(i)})
		}
		page.Products.PageInfo.HasNextPage = first+offset+PageSize < total
		page.Products.PageInfo.EndCursor = strconv.Itoa(offset + PageSize)
		err = json.NewEncoder(w).Encode(map[string]any{"data": page})
		if err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	c := New(server.Client(), server.URL)
	c.PagePause, c.refusalPause = 0, 0

	handed := map[string]int{}
	err := c.Products(t.Context(), `product_type:"Singles"`, func(p Product) { handed[p.ID]++ })
	if err != nil {
		t.Fatal(err)
	}
	if len(queries) != 2 || len(handed) != total {
		t.Errorf("handed over %d of %d products in %d queries, want 2", len(handed), total, len(queries))
	}
	for id, n := range handed {
		if n != 1 {
			t.Errorf("%s handed over %d times", id, n)
		}
	}
}

// A product the shop does not publish is answered null.
func TestByID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"data":{"nodes":[{"id":"1"},null,{"id":"3"}]}}`)
	}))
	defer server.Close()

	products, err := New(server.Client(), server.URL).ByID(t.Context(), []string{"1", "2", "3"})
	if err != nil || len(products) != 2 || products[1].ID != "3" {
		t.Errorf("got %v (%v), want products 1 and 3", products, err)
	}
}

// TestCountry checks both queries name the buyer's country, and only when the
// client has one.
func TestCountry(t *testing.T) {
	var query string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Query string `json:"query"`
		}
		err := json.NewDecoder(r.Body).Decode(&body)
		if err != nil {
			t.Error(err)
		}
		query = body.Query
		fmt.Fprint(w, `{"data":{}}`)
	}))
	defer server.Close()

	for _, test := range []struct{ country, want string }{
		{"", ") {"},
		{"CA", ") @inContext(country: CA) {"},
	} {
		c := New(server.Client(), server.URL)
		c.Country = test.country
		err := c.Products(t.Context(), "", func(Product) {})
		head, _, _ := strings.Cut(query, "\n")
		if err != nil || !strings.HasSuffix(head, test.want) {
			t.Errorf("country %q: products asked with %q (%v)", test.country, head, err)
		}
		_, err = c.ByID(t.Context(), []string{"1"})
		if err != nil || !strings.Contains(query, "[ID!]!"+test.want) {
			t.Errorf("country %q: ids asked with %q (%v)", test.country, query, err)
		}
	}
}
