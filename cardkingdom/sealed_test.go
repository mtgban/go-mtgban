package cardkingdom

import (
	"testing"

	"github.com/mtgban/go-cardkingdom"
	"github.com/mtgban/go-mtgban/matcher"
)

// TestSealedPricesThePlainDrop pins that a Secret Lair listing prices the
// plain drop alone. The foil drop carries no Card Kingdom id here, so the
// lookup files it under the plain one's too.
func TestSealedPricesThePlainDrop(t *testing.T) {
	b := matcher.NewBackend()
	b.Sets["SLD"] = &matcher.Set{Name: "Secret Lair Drop", Code: "SLD"}
	b.AddSealed("foil", "Secret Lair Drop Garfield Foil", "SLD", "", nil)
	b.AddSealed("plain", "Secret Lair Drop Garfield", "SLD", "", map[string]string{"cardKingdomId": "330089"})
	b.SortSealed()
	b.IndexSets()
	shared := b.BuildSealedProductMap("cardKingdomId")[330089]
	if len(shared) != 2 {
		t.Fatalf("the id is filed on %v, want both drops", shared)
	}

	ck := NewScraperSealed(b)
	ck.price([]cardkingdom.Product{
		{ID: 330089, Name: "Garfield - Non-Foil", PriceRetail: 38.99, QtyRetail: 2, PriceBuy: 17, QtyBuying: 1},
		{ID: 1, Name: "Not in the datastore", PriceRetail: 10, QtyRetail: 1},
	})
	if len(ck.inventory) != 1 || len(ck.inventory["plain"]) != 1 {
		t.Errorf("sells %v, want the plain drop alone", ck.inventory)
	}
	if len(ck.buylist) != 1 || len(ck.buylist["plain"]) != 1 {
		t.Errorf("buys %v, want the plain drop alone", ck.buylist)
	}
}
