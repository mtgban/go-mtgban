package storefront

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
