package storepass

import (
	"encoding/json"
	"testing"
)

// TestVariantTypes reads the values a feed types more than one way: ids and
// prices in quotes, and a hidden flag given as a number.
func TestVariantTypes(t *testing.T) {
	var retail RetailVariant
	err := json.Unmarshal([]byte(`{"id":"50544202186890","title":"Near Mint","price":"462.24","sku":"RIF-RAD-179S-F-724664-1"}`), &retail)
	if err != nil || retail.ID != 50544202186890 || retail.Price != 462.24 || retail.SKU != "RIF-RAD-179S-F-724664-1" {
		t.Errorf("got %+v, %v", retail, err)
	}
	for hidden, want := range map[string]bool{`0`: false, `1`: true, `true`: true, `false`: false, `null`: false} {
		var offer BuyVariant
		err := json.Unmarshal([]byte(`{"id":1,"title":"NM","offer_price":16.95,"offer_price_credit":null,"offer_hidden":`+hidden+`}`), &offer)
		if err != nil || offer.OfferHidden != want || offer.ID != 1 || offer.Title != "NM" || offer.OfferPrice != 16.95 {
			t.Errorf("%s: got %+v, %v", hidden, offer, err)
		}
	}
}
