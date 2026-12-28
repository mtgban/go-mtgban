package bigcommerce

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testToken = "eyJ0eXAi.eyJjaWQi.c2ln"

// testProduct is one product of the shop, as it answers it.
const testProduct = `{"node": {"entityId": 525363, "name": "Abu - Bold Henchman | Azurite Sea", "sku": "LE-AZR-114C",
"path": "/disney-lorcana-abu-bold-henchman",
"customFields": {"edges": [{"node": {"name": "Language", "value": "English"}}]},
"variants": {"edges": [{"node": {"entityId": 932861, "prices": {"price": {"value": 0.4}},
"inventory": {"isInStock": true, "aggregated": {"availableToSell": 29}},
"options": {"edges": [{"node": {"values": {"edges": [{"node": {"label": "Mint / Near Mint"}}]}}}]}}}]}}}`

// testShop answers two pages of one product each, then calls again.
func testShop(t *testing.T, answer func(after string) string) *client {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			fmt.Fprintf(w, `<script>fetch("/graphql", {headers: {Authorization: "Bearer %s"}})</script>`, testToken)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Errorf("got authorization %q", r.Header.Get("Authorization"))
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		var query struct {
			Variables struct {
				ID       int    `json:"id"`
				After    string `json:"after"`
				Currency string `json:"currency"`
			} `json:"variables"`
		}
		err = json.Unmarshal(body, &query)
		if err != nil {
			t.Error(err)
		}
		if query.Variables.ID != 59612 || query.Variables.Currency != "GBP" {
			t.Errorf("got %+v", query.Variables)
		}
		fmt.Fprint(w, answer(query.Variables.After))
	}))
	t.Cleanup(server.Close)
	c := newClient(server.URL, "GBP")
	c.pause = 0
	c.refusal = 0
	return c
}

func testPage(next bool, cursor string) string {
	return fmt.Sprintf(`{"data": {"site": {"category": {"products": {"pageInfo": {"hasNextPage": %t, "endCursor": %q}, "edges": [%s]}}}}}`,
		next, cursor, testProduct)
}

func TestProducts(t *testing.T) {
	c := testShop(t, func(after string) string { return testPage(after == "", "second"+after) })
	var got []product
	err := c.products(context.Background(), 59612, func(p product) { got = append(got, p) })
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d products, want 2", len(got))
	}
	p := got[0]
	v := p.Variants.Edges[0].Node
	if p.ID != 525363 || p.field("Language") != "English" || v.price() != 0.4 || v.stock() != 29 || v.grade() != "Mint / Near Mint" {
		t.Errorf("got %+v", p)
	}
}

// TestProductsRecover walks a list whose token runs out and whose query is
// refused, then cut short, on the way.
func TestProductsRecover(t *testing.T) {
	asked, logins := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			logins++
			fmt.Fprintf(w, "eyJ0eXAi.eyJjaWQi.%d", logins)
			return
		}
		asked++
		switch {
		case r.Header.Get("Authorization") != "Bearer eyJ0eXAi.eyJjaWQi.2" && asked > 1:
			w.WriteHeader(http.StatusUnauthorized)
		case asked == 3:
			fmt.Fprint(w, `{"errors": [{"message": "Throttled"}]}`)
		case asked == 4:
			w.Header().Set("Content-Length", "1000")
			fmt.Fprint(w, `{"data": `)
		default:
			fmt.Fprint(w, testPage(asked == 1, "second"))
		}
	}))
	defer server.Close()
	c := newClient(server.URL, "GBP")
	c.pause, c.refusal = 0, 0

	products := 0
	err := c.products(context.Background(), 59612, func(product) { products++ })
	if err != nil {
		t.Fatal(err)
	}
	if products != 2 || logins != 2 || asked != 5 {
		t.Errorf("got %d products off %d queries and %d logins", products, asked, logins)
	}
}

func TestProductsEmptyCursor(t *testing.T) {
	c := testShop(t, func(after string) string {
		if after == "" {
			return testPage(true, "second")
		}
		return testPage(true, "")
	})
	products := 0
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := c.products(ctx, 59612, func(product) {
		products++
		if products > 10 {
			cancel()
		}
	})
	if err == nil || !strings.Contains(err.Error(), "does not move") {
		t.Errorf("got %v after %d products", err, products)
	}
}

func TestProductsFail(t *testing.T) {
	for want, answer := range map[string]string{
		"query refused":     `{"errors": [{"message": "too complex"}]}`,
		"no category 59612": `{"data": {"site": {"category": null}}}`,
		"does not move":     testPage(true, "same"),
	} {
		c := testShop(t, func(string) string { return answer })
		err := c.products(context.Background(), 59612, func(product) {})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}
