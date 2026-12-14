package coolstuffinc

import (
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"

	_ "github.com/mtgban/go-mtgban/matcher/games"
)

// TestCatalogColor pins the four colours Duelist League 9 prints one number
// in. Nothing but the colour tells them apart, and this storefront names one
// of them differently: "Light Blue" says the word blue, so read as written it
// answers with the blue printing and two products meet on one id.
//
// Where the colour is written is the datastore's business and has moved: an
// ink is a mark a printing wears rather than a thing that promoted it, so it
// is published as a watermark now where it used to be a promo type. Both are
// read, because what this test is about is which printing the wording
// reaches, not which field says so.
func TestCatalogColor(t *testing.T) {
	b := gametest.Backend(t, matcher.GameYuGiOh)

	tests := []struct {
		name  string
		promo string
	}{
		{"Kuriboh (Blue)", "blue"},
		{"Kuriboh (Bronze)", "bronze"},
		{"Kuriboh (Light Green)", "green"},
		{"Kuriboh (Light Blue)", "silver"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			card := &matcher.InputCard{
				Name:      catalogColor(test.name),
				Edition:   "Duelist League 9",
				Variation: "DL09-EN003 Rare",
			}
			id, err := b.Match(card)
			if err != nil {
				t.Fatalf("Match(%q) = %v", test.name, err)
			}
			co, err := b.GetUUID(id)
			if err != nil {
				t.Fatal(err)
			}
			found := co.Watermark == test.promo
			for _, promoType := range co.PromoTypes {
				if promoType == test.promo {
					found = true
				}
			}
			if !found {
				t.Errorf("Match(%q) = %s inked %q %v, want %q", test.name, co.Number, co.Watermark, co.PromoTypes, test.promo)
			}
		})
	}
}
