package storepass

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// Conditions reads the client's own product line out of the store's
// configuration, and refuses a line the configuration does not name.
func TestConditions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/retailer/store-info" || r.URL.Query().Get("store_id") != "store" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"store": {"buylist_settings": {"product_lines": [
			{"name": "Pokemon", "possible_conditions": [{"label": "NM"}, {"label": "SP"}]},
			{"name": "Magic: the Gathering", "possible_conditions": [
				{"label": "NM", "visibility": "All"}, {"label": "SP"}, {"label": "MP"}]}
		]}}}`))
	}))
	defer server.Close()

	c := NewClient(server.URL, "store", "Magic: the Gathering")
	got, err := c.Conditions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"NM", "SP", "MP"}
	if !slices.Equal(got, want) {
		t.Errorf("conditions %v, want %v", got, want)
	}

	c = NewClient(server.URL, "store", "Lorcana")
	got, err = c.Conditions(t.Context())
	if err == nil {
		t.Errorf("an unnamed line answered %v", got)
	}
}
