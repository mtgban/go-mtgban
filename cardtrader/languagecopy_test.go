package cardtrader

import (
	"strconv"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// TestProcessProductsReadsLanguage pins where a blueprint's listings land in
// each language. Every blueprint is asked in one call: a listing matched on
// the card of the one before it would inherit its edition.
func TestProcessProductsReadsLanguage(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	for _, tt := range []struct {
		name, edition, number string
		scryfall              string
		tcg, mkm              int
		foil                  bool
		langs                 []string
		want                  []string
	}{
		{
			name: "Sylvan Library", edition: "Legends", number: "207",
			scryfall: "f486df00-7c4a-4ff0-bb0b-c8b5432ac742", tcg: 4035, mkm: 7092,
			langs: []string{"it", "en"}, want: []string{"LEGITA 207", "LEG 207"},
		},
		{
			// The ids name the Japanese printing
			name: "Shock", edition: "Media Inserts Promos", foil: true,
			scryfall: "843f290b-8c1d-4124-99c7-e11b8b4481cf", tcg: 197860, mkm: 382566,
			langs: []string{"en", "jp"}, want: []string{"PMEI 2024-9", "PMEI 2019-3"},
		},
		{
			// The ids name one printing each
			name: "Counterspell", edition: "Media Inserts Promos", number: "001", foil: true,
			scryfall: "791cc2f2-2ec6-4df0-8c59-a31dee319729", tcg: 692502, mkm: 569213,
			langs: []string{"en", "jp"}, want: []string{"PMEI 2025-15", "PMEI 2021-1"},
		},
		{
			// The Japanese printing has another art and its own product
			name: "Teferi, Time Raveler", edition: "War of the Spark", number: "221",
			scryfall: "5cb76266-ae50-4bbc-8f96-d98f309b02d3", tcg: 187194, mkm: 371841,
			langs: []string{"en", "jp"}, want: []string{"WAR 221", ""},
		},
	} {
		bp := &Blueprint{
			ID:            1,
			Name:          tt.name,
			GameID:        GameMagic,
			CategoryID:    CategoryMagicSingles,
			ScryfallID:    tt.scryfall,
			TCGplayerID:   tt.tcg,
			CardMarketIDs: []int{tt.mkm},
		}
		bp.Expansion.Name = tt.edition
		bp.Properties.Number = tt.number

		ct := &Market{
			backend:     b,
			gameID:      GameMagic,
			blueprints:  map[int]*Blueprint{bp.ID: bp},
			logCallback: func(string, ...any) {},
		}

		var products []Product
		for i, lang := range tt.langs {
			p := Product{ID: i, BlueprintID: bp.ID, Quantity: 1}
			p.Price = CTPrice{Cents: 100, Currency: "USD"}
			p.Properties.Condition = "Near Mint"
			p.Properties.Number = tt.number
			p.Properties.MTGLanguage = lang
			p.Properties.MTGFoil = tt.foil
			products = append(products, p)
		}

		ch := make(chan resultChan, len(products))
		ct.processProducts(ch, bp.ID, products)
		close(ch)

		got := map[string]string{}
		for result := range ch {
			co, err := b.GetUUID(result.cardID)
			if err != nil {
				t.Fatal(err)
			}
			got[result.invEntry.InstanceID] = co.SetCode + " " + co.Number
		}
		for i, lang := range tt.langs {
			landed := got[strconv.Itoa(i)]
			if landed != tt.want[i] {
				t.Errorf("%s in %s landed on %q, want %q", tt.name, lang, landed, tt.want[i])
			}
		}
	}
}
