package mtgseattle

import (
	"errors"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"

	_ "github.com/mtgban/go-mtgban/matcher/magic"
)

func TestResolve(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	tests := []struct {
		product Product
		set     string
		number  string
		finish  string
	}{
		{Product{CardName: "Abbot of Keral Keep", TCGProductID: 100277, Finish: "nonfoil"}, "ORI", "127", matcher.FinishNonfoil},
		// One art of several, whose number is not the datastore's.
		{Product{CardName: "Abbey Matron [Version 2]", Number: "103", TCGProductID: 18266, Finish: "nonfoil"}, "HML", "2b", matcher.FinishNonfoil},
		{Product{CardName: "Dog // Griffin Double-Sided Token (Foil)", TCGProductID: 217788, Finish: "foil"}, "TM21", "3//19", matcher.FinishFoil},
		// The store calls a thick-stock display commander's etching foil.
		{Product{CardName: "Chishiro, the Shattered Blade (Display Commander) - Thick Stock (Foil)", TCGProductID: 264147, Finish: "foil"}, "NEC", "77", matcher.FinishEtched},
		{Product{CardName: "Simic Signet (Foil Etched)", TCGProductID: 242396, Finish: "etched"}, "SLD", "295", matcher.FinishEtched},
		// No TCGplayer product: read from the wording.
		{Product{CardName: "Crusade", SetName: "Alpha Edition", Number: "16", Finish: "nonfoil"}, "LEA", "16", matcher.FinishNonfoil},
		{Product{CardName: "Chaoslace (Retro Frame)", SetName: "30th Anniversary Edition", Finish: "nonfoil"}, "30A", "433", matcher.FinishNonfoil},
		// No TCGplayer product and wording that places no card: the photo names the printing.
		{Product{CardName: "Turtle Lair (Costco Bundle) (Foil)", Finish: "foil", Image: "https://cdn.example/scryfall/05533bc2-9045-43ab-82e9-dbe541537f0c_small.jpg?v=1"}, "PMEI", "2026-12", matcher.FinishFoil},
	}
	for _, test := range tests {
		cardID, err := resolve(b, test.product)
		if err != nil {
			t.Errorf("%s: %v", test.product.CardName, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		if co.SetCode != test.set || co.Number != test.number || co.Finish != test.finish {
			t.Errorf("%s: got %s %s %s, want %s %s %s", test.product.CardName, co.SetCode, co.Number, co.Finish, test.set, test.number, test.finish)
		}
	}

	_, err := resolve(b, Product{CardName: "Simic Signet", TCGProductID: 100277, Finish: "etched"})
	if err == nil {
		t.Error("a finish the product is not sold in resolved")
	}

}

// A slab is listed apart from the card's raw copies and is not priced as one.
func TestResolveRefusesSlabs(t *testing.T) {
	product := Product{CardName: "Black Lotus", SetName: "Alpha Edition", Finish: "nonfoil"}
	product.CustomGraded = &Graded{Grader: "BGS", Grade: "8.0"}
	_, err := resolve(nil, product)
	if !errors.Is(err, matcher.ErrUnsupported) {
		t.Errorf("got %v, want %v", err, matcher.ErrUnsupported)
	}
}
