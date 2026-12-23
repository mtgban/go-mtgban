package magicstronghold

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

const settings = `{"success": true, "errors": [], "result": {"categories": [
	{"id": 1, "name": "Magic Singles", "categories": [{"uniqueDisplayName": "Alpha"}]},
	{"id": 38, "name": "Riftbound Singles", "categories": [
		{"uniqueDisplayName": "Origins"},
		{"uniqueDisplayName": "Riftbound Graded & Scanned Cards"},
		{"uniqueDisplayName": "Play Promos"}]}]}}`

// store answers as the shop's API does, and with replies in turn for a
// category that has more than one.
func store(t *testing.T, replies map[string][]string) *client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var query map[string]string
		err := json.NewDecoder(r.Body).Decode(&query)
		if err != nil || query["host"] != storeHost {
			t.Errorf("bad query %v: %v", query, err)
		}
		if r.URL.Path == "/getStoreSettings" {
			_, _ = io.WriteString(w, settings)
			return
		}
		name := query["category"]
		if len(replies[name]) == 0 || query["productTypeID"] != "38" {
			t.Errorf("unexpected query %v", query)
			return
		}
		_, _ = io.WriteString(w, replies[name][0])
		if len(replies[name]) > 1 {
			replies[name] = replies[name][1:]
		}
	}))
	t.Cleanup(server.Close)
	return &client{http: server.Client(), url: server.URL + "/"}
}

func listings(products string) string {
	return `{"success": true, "errors": [], "result": {"listings": [` + products + `]}}`
}

func TestProducts(t *testing.T) {
	c := store(t, map[string][]string{
		"Origins": {
			`{"success": false, "errors": ["busy"], "result": null}`,
			listings(`{"inventoryID": 1}, {"inventoryID": 2}`),
		},
		"Play Promos": {listings(`{"inventoryID": 2}, {"inventoryID": 3}`)},
	})
	var got []int
	err := c.products(context.Background(), 38, func(p *product) { got = append(got, p.ID) })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []int{1, 2, 3}) {
		t.Errorf("got %v", got)
	}
}

func TestProductsFailsOnARefusedCategory(t *testing.T) {
	for _, reply := range []string{
		`{"success": false, "errors": ["busy"], "result": null}`,
		`{"success": true, "errors": [], "result": {}}`,
	} {
		c := store(t, map[string][]string{"Origins": {reply}, "Play Promos": {listings("")}})
		err := c.products(context.Background(), 38, func(*product) {})
		if err == nil {
			t.Errorf("%s passed for a set", reply)
		}
	}
	err := store(t, nil).products(context.Background(), 99, func(*product) {})
	if err == nil {
		t.Error("a game the shop does not list passed for an empty one")
	}
}

func TestProductOffers(t *testing.T) {
	for _, tc := range []struct {
		json        string
		sells, buys bool
	}{
		{`{"variants": [{"quantity": 0}, {"quantity": 1}], "buyPrice": 2}`, true, true},
		{`{"variants": [{"quantity": 0}], "buyPrice": null}`, false, false},
		{`{"variants": [{"quantity": 1}], "inStorePickupOnly": 1}`, false, false},
		{`{"buyPrice": 0.05, "isBulk": 1}`, false, false},
		{`{"buyPrice": 5, "buyCPM": 1}`, false, false},
	} {
		var p product
		err := json.Unmarshal([]byte(tc.json), &p)
		if err != nil {
			t.Fatal(err)
		}
		if p.sells() != tc.sells || p.buys() != tc.buys {
			t.Errorf("%s: sells %v, buys %v", tc.json, p.sells(), p.buys())
		}
	}
}

func TestAdd(t *testing.T) {
	ms, err := NewScraper(&matcher.Backend{Game: matcher.GameRiftbound})
	if err != nil {
		t.Fatal(err)
	}
	ms.rate = 0.5
	p := &product{
		ID: 7, BuyPrice: 10, BuyLimit: 3,
		Variants: []variant{
			{ID: 71, Grade: "Near Mint", Price: 20},
			{ID: 72, Grade: "Lightly Played", Price: 18, Quantity: 2},
			{ID: 73, Grade: "Sleeve Playable", Price: 8, Quantity: 1},
		},
	}
	ms.addRetail("card", p)
	ms.addBuylist("card", p)

	sold := ms.inventory["card"]
	if len(sold) != 2 || sold[0].Conditions != mtgban.SP || sold[0].Price != 9 || sold[1].Conditions != mtgban.HP || sold[1].Price != 4 {
		t.Errorf("sold %+v", sold)
	}
	want := map[mtgban.Condition]float64{mtgban.NM: 5, mtgban.SP: 4, mtgban.MP: 3, mtgban.HP: 2, mtgban.PO: 0.5}
	bought := ms.buylist["card"]
	if len(bought) != len(want) {
		t.Errorf("bought %+v", bought)
	}
	for _, entry := range bought {
		if entry.BuyPrice != want[entry.Conditions] || entry.PriceRatio != 50 || entry.Quantity != 3 {
			t.Errorf("bought %+v", entry)
		}
	}
}
