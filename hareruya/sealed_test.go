package hareruya

import (
	"context"
	"maps"
	"net/http"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// TestSealedBuylistReadsTheProductsBought reads a buylist page holding a
// product being bought and one that is not, which carries no quantity box.
func TestSealedBuylistReadsTheProductsBought(t *testing.T) {
	ha := NewScraperSealed(matcher.NewBackend())
	ha.client = &http.Client{Transport: fixtureTransport{
		"/ja/purchase/search?page=1": "sealed_buylist.html",
	}}
	prices, err := ha.buylistPrices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"21753": 60000000}
	if !maps.Equal(prices, want) {
		t.Errorf("buylist prices = %v, want %v", prices, want)
	}
}

// TestSealedPricesTheProductsFiledUnderAnID prices the products the
// datastore files under a Hareruya id, and only those.
func TestSealedPricesTheProductsFiledUnderAnID(t *testing.T) {
	b := matcher.NewBackend()
	b.Sets["LEA"] = &matcher.Set{Code: "LEA", Name: "Limited Edition Alpha"}
	b.AllSets = []string{"LEA"}
	b.AddSealed("box", "Alpha Booster Box", "LEA", "", map[string]string{"hareruyaId": "21753"})
	b.AddSealed("pack", "Alpha Booster Pack", "LEA", "", map[string]string{"hareruyaId": "23636"})
	b.AddSealed("deck", "Alpha Starter Deck", "LEA", "", map[string]string{"hareruyaId": "30000"})
	b.AddSealed("set", "Alpha Gift Set", "LEA", "", nil)

	ha := NewScraperSealed(b)
	ha.exchangeRate = 0.01
	ha.price(map[string]Product{
		"21753": {Product: "21753", ProductClass: "157258", Price: "80000000"},
		// A price of zero, or one that does not read, is not a listing, and
		// leaves the product's buy price alone.
		"23636": {Product: "23636", ProductClass: "3", Price: "n/a"},
		"30000": {Product: "30000", ProductClass: "1", Price: "0"},
		"99999": {Product: "99999", ProductClass: "2", Price: "100"},
	}, map[string]float64{"21753": 60000000, "23636": 50, "30000": 1000})

	wantInventory := mtgban.InventoryRecord{"box": {{
		Conditions: mtgban.NM, Price: 800000, Quantity: 1,
		URL:        "https://www.hareruyamtg.com/en/products/detail/21753?lang=EN&class=157258",
		OriginalID: "21753", InstanceID: "157258",
	}}}
	if len(ha.inventory) != 1 || !inventoryEqual(ha.inventory["box"], wantInventory["box"]) {
		t.Errorf("inventory = %+v, want %+v", ha.inventory, wantInventory)
	}

	wantBuylist := mtgban.BuylistRecord{
		"box": {{
			Conditions: mtgban.NM, BuyPrice: 600000, PriceRatio: 75,
			URL: "https://www.hareruyamtg.com/ja/purchase/detail/21753", OriginalID: "21753",
		}},
		"pack": {{
			Conditions: mtgban.NM, BuyPrice: 0.5,
			URL: "https://www.hareruyamtg.com/ja/purchase/detail/23636", OriginalID: "23636",
		}},
		"deck": {{
			Conditions: mtgban.NM, BuyPrice: 10,
			URL: "https://www.hareruyamtg.com/ja/purchase/detail/30000", OriginalID: "30000",
		}},
	}
	if len(ha.buylist) != len(wantBuylist) {
		t.Errorf("buylist = %+v, want %+v", ha.buylist, wantBuylist)
	}
	for uuid, want := range wantBuylist {
		if !buylistEqual(ha.buylist[uuid], want) {
			t.Errorf("buylist of %s = %+v, want %+v", uuid, ha.buylist[uuid], want)
		}
	}
}

func inventoryEqual(got, want []mtgban.InventoryEntry) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i].Conditions != want[i].Conditions || got[i].Price != want[i].Price ||
			got[i].Quantity != want[i].Quantity || got[i].URL != want[i].URL ||
			got[i].OriginalID != want[i].OriginalID || got[i].InstanceID != want[i].InstanceID {
			return false
		}
	}
	return true
}

func buylistEqual(got, want []mtgban.BuylistEntry) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i].Conditions != want[i].Conditions || got[i].BuyPrice != want[i].BuyPrice ||
			got[i].PriceRatio != want[i].PriceRatio || got[i].URL != want[i].URL ||
			got[i].OriginalID != want[i].OriginalID {
			return false
		}
	}
	return true
}
