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

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// sealedProduct is a product of the shop's sealed sections, as it answers it.
func sealedProduct(id int, name, language string, price float64, stock int) string {
	return fmt.Sprintf(`{"node": {"entityId": %d, "name": %q, "path": "/p%d",
"customFields": {"edges": [{"node": {"name": "Language", "value": %q}}]},
"variants": {"edges": [{"node": {"entityId": %d, "prices": {"price": {"value": %v}},
"inventory": {"isInStock": %t, "aggregated": {"availableToSell": %d}}}}]}}}`, id, name, id, language, id*10, price, stock > 0, stock)
}

// TestSealedDearest leaves a copy out of stock out of the price a title is
// judged by: at 900 "Odyssey Play Booster" would be a box, not the pack.
func TestSealedDearest(t *testing.T) {
	const pack = "Odyssey Play Booster Pack"
	b := &matcher.Backend{
		Game:           matcher.GameMagic,
		UUIDs:          map[string]*matcher.CardObject{},
		CanonicalNames: map[string]string{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets:           map[string]*matcher.Set{"ODY": {Name: "Odyssey", Code: "ODY"}},
	}
	b.AddSealed(pack, pack, "ODY", "", nil)
	b.SortSealed()
	b.IndexSets()

	var p product
	err := json.Unmarshal([]byte(`{"entityId": 1, "name": "Odyssey Play Boosters", "path": "/p1", "variants": {"edges": [
{"node": {"entityId": 10, "prices": {"price": {"value": 900}}, "inventory": {"isInStock": false}}},
{"node": {"entityId": 11, "prices": {"price": {"value": 5}}, "inventory": {"isInStock": true, "aggregated": {"availableToSell": 3}}}}]}}`), &p)
	if err != nil {
		t.Fatal(err)
	}
	s := newSealedScraper(b, store{})
	s.price([]product{p})
	if got := s.Inventory()[pack]; len(got) != 1 || got[0].Price != 5 {
		t.Errorf("got %+v, want the pack at 5", got)
	}
}

func TestSealedLoad(t *testing.T) {
	const box, pack = "Odyssey Booster Box", "Odyssey Booster Pack"
	b := &matcher.Backend{
		Game:           matcher.GameMagic,
		UUIDs:          map[string]*matcher.CardObject{},
		CanonicalNames: map[string]string{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets:           map[string]*matcher.Set{"ODY": {Name: "Odyssey", Code: "ODY"}},
	}
	b.AddSealed(box, box, "ODY", "", nil)
	b.AddSealed(pack, pack, "ODY", "", nil)
	b.SortSealed()
	b.IndexSets()

	// A category holds products that are not in English too
	shelves := map[int][]string{
		1: {
			sealedProduct(5, "Odyssey Booster | Odyssey", "English", 70, 3),
			sealedProduct(6, "Odyssey Booster Box | Odyssey", "Japanese", 100, 1),
		},
		2: {
			sealedProduct(7, "Odyssey Booster Box | Odyssey", "English", 900, 2),
			sealedProduct(5, "Odyssey Booster | Odyssey", "English", 70, 3),
		},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			fmt.Fprint(w, testToken)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		var query struct {
			Variables struct {
				ID int `json:"id"`
			} `json:"variables"`
		}
		err = json.Unmarshal(body, &query)
		if err != nil {
			t.Error(err)
		}
		fmt.Fprintf(w, `{"data": {"site": {"category": {"products": {"edges": [%s]}}}}}`, strings.Join(shelves[query.Variables.ID], ","))
	}))
	defer server.Close()

	s := newSealedScraper(b, store{key: "shop", shorthand: "SHOP", currency: "USD", url: server.URL,
		sealed: map[matcher.Game][]int{matcher.GameMagic: {1, 2}}})
	s.client.pause = 0
	var log []string
	s.logCallback = func(format string, a ...any) { log = append(log, fmt.Sprintf(format, a...)) }
	err := s.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for uuid, want := range map[string]mtgban.InventoryEntry{
		pack: {Price: 70, Quantity: 3, OriginalID: "5", InstanceID: "50", URL: server.URL + "/p5"},
		box:  {Price: 900, Quantity: 2, OriginalID: "7", InstanceID: "70", URL: server.URL + "/p7"},
	} {
		got := s.Inventory()[uuid]
		if len(got) != 1 {
			t.Errorf("%s: got %+v, want one", uuid, got)
			continue
		}
		if g := got[0]; g.Price != want.Price || g.Quantity != want.Quantity || g.OriginalID != want.OriginalID ||
			g.InstanceID != want.InstanceID || g.URL != want.URL || g.Conditions != mtgban.NM {
			t.Errorf("%s: got %+v, want %+v", uuid, g, want)
		}
	}
	if joined := strings.Join(log, "\n"); !strings.Contains(joined, "2 by name") || strings.Contains(joined, "5 \"Odyssey") {
		t.Errorf("log: %s", joined)
	}
}
