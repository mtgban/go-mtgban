package magicstronghold

import (
	"encoding/json"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func TestSealedPrice(t *testing.T) {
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

	var products []product
	err := json.Unmarshal([]byte(`[
{"inventoryID": 1, "inventoryName": "Odyssey Booster Box", "buyPrice": 500, "variants": [
	{"id": 10, "name": "Like New (Open/Slightly Damaged Box)", "price": 800, "quantity": 4},
	{"id": 11, "name": "New", "price": 1000, "quantity": 0}]},
{"inventoryID": 2, "inventoryName": "Odyssey Booster Pack", "variants": [
	{"id": 20, "name": "Used", "price": 30, "quantity": 1},
	{"id": 21, "name": "New", "price": 40, "quantity": 5}]},
{"inventoryID": 3, "inventoryName": "Odyssey Booster Pack", "inStorePickupOnly": 1, "variants": [
	{"id": 31, "name": "New", "price": 1, "quantity": 5}]},
{"inventoryID": 4, "inventoryName": "Odyssey Booster Box [RUSSIAN]", "variants": [
	{"id": 41, "name": "New", "price": 2, "quantity": 5}]}
]`), &products)
	if err != nil {
		t.Fatal(err)
	}
	s := newSealedScraper(b)
	s.rate = 0.5
	s.price(products)

	if got := s.Inventory(); len(got) != 1 || len(got[pack]) != 1 {
		t.Fatalf("got %+v, want the pack alone", got)
	}
	if got := s.Inventory()[pack][0]; got.Price != 20 || got.Quantity != 5 || got.Conditions != mtgban.NM || got.OriginalID != "2" || got.InstanceID != "21" {
		t.Errorf("got %+v", got)
	}
	if got := s.Buylist(); len(got) != 1 || len(got[box]) != 1 {
		t.Fatalf("got %+v, want the box alone", got)
	}
	if got := s.Buylist()[box][0]; got.BuyPrice != 250 || got.PriceRatio != 50 || got.Conditions != mtgban.NM || got.OriginalID != "1" {
		t.Errorf("got %+v", got)
	}

	s = newSealedScraper(b)
	s.rate = 0.5
	s.SetConfig(mtgban.ScraperOptions{DisableBuylist: true})
	s.price(products)
	if len(s.Inventory()) != 1 || len(s.Buylist()) != 0 {
		t.Errorf("got %d for sale and %d bought without the buylist", len(s.Inventory()), len(s.Buylist()))
	}
}
