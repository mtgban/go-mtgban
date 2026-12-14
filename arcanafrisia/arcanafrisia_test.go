package arcanafrisia

import (
	"math"
	"os"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"

	_ "github.com/mtgban/go-mtgban/matcher/magic"
)

// TestPriceMapsEachRow reads a feed holding a card in every grade and foil,
// a grade the store does not use and an id the datastore does not know: each
// grade lands on its own, the foil on the foil printing, in USD.
func TestPriceMapsEachRow(t *testing.T) {
	body, err := os.ReadFile("testdata/buylist.txt")
	if err != nil {
		t.Fatal(err)
	}
	cards, cut, err := parseBuylist(body)
	if err != nil || cut {
		t.Fatalf("parseBuylist: cut %v, err %v", cut, err)
	}

	b := gametest.Backend(t, matcher.GameMagic)
	af := NewScraper(b)
	const rate = 2
	af.price(cards, rate)

	if len(af.buylist) != 2 {
		t.Fatalf("buylist holds %d printings, want Leonin Abunas and its foil", len(af.buylist))
	}
	want := map[bool]map[mtgban.Condition]float64{
		false: {mtgban.NM: 0.77, mtgban.SP: 0.74, mtgban.MP: 0.57, mtgban.HP: 0.40},
		true:  {mtgban.NM: 3.10},
	}
	for uuid, entries := range af.buylist {
		co, err := b.GetUUID(uuid)
		if err != nil || co.SetCode != "MRD" || co.Number != "8" {
			t.Errorf("%s is not Leonin Abunas MRD 8", uuid)
			continue
		}
		grades := want[co.Foil]
		if len(entries) != len(grades) {
			t.Errorf("foil %v holds %d grades, want %d", co.Foil, len(entries), len(grades))
		}
		for _, entry := range entries {
			eur, found := grades[entry.Conditions]
			if !found || math.Abs(entry.BuyPrice-eur*rate) > 1e-9 {
				t.Errorf("foil %v %s bought at %v, want %v", co.Foil, entry.Conditions, entry.BuyPrice, eur*rate)
			}
			if entry.URL == "" || entry.Quantity == 0 {
				t.Errorf("foil %v %s carries no link or limit: %+v", co.Foil, entry.Conditions, entry)
			}
		}
	}
}
