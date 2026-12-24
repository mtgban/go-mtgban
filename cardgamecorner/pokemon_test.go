package cardgamecorner

import (
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"

	_ "github.com/mtgban/go-mtgban/matcher/pokemon"
)

// TestPokemonFirstEdition pins a first edition copy to its first edition
// printing: a Base copy is the Shadowless product's, a Shining card is its
// holofoil, and a set printed in no first edition keeps its one printing.
func TestPokemonFirstEdition(t *testing.T) {
	b := gametest.Backend(t, matcher.GamePokemon)
	for _, tt := range []struct {
		card Card
		want string
	}{
		{Card{Name: "Shining Charizard", Edition: "Neo Destiny", Number: "107", Rarity: "Rare Secret"}, "107-105_89163_1steditionholofoil"},
		{Card{Name: "Wartortle ", Edition: "Base", Number: "42", Rarity: "Uncommon"}, "042-102_107039_1stedition"},
		{Card{Name: "Bebe's Search", Edition: "Mysterious Treasures", Number: "109", Rarity: "Uncommon"}, "109-123_83761"},
	} {
		card := tt.card
		card.Variants = []Variant{{Print: "First Edition", Language: "EN", Foil: "Non Foil"}}
		in, err := preprocessGame(b, &card, 0)
		if err != nil {
			t.Errorf("%s: preprocess: %v", card.Name, err)
			continue
		}
		id, err := b.Match(in)
		if err != nil || id != tt.want {
			t.Errorf("%s (%s): Match = %q, %v, want %q", card.Name, card.Edition, id, err, tt.want)
		}
	}
}

// TestEnergyName pins an energy's type letter to the spelling the catalog
// gives that energy: spelled out where that names a card, as it does for
// the lettered energies the matcher reads spelled out, and kept where not.
func TestEnergyName(t *testing.T) {
	b := gametest.Backend(t, matcher.GamePokemon)
	for _, tt := range []struct{ in, want string }{
		{"Wash [W] Energy", "Wash Water Energy"},
		{"Bubbly [W] Energy", "Bubbly Water Energy"},
		{"Heat [R] Energy", "Heat [R] Energy"},
		{"Unown [A] Lv.15", "Unown [A] Lv.15"},
	} {
		got := energyName(b, tt.in)
		if got != tt.want {
			t.Errorf("energyName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// TestMatchPokemon pins what a listing's wording does not say.
func TestMatchPokemon(t *testing.T) {
	b := gametest.Backend(t, matcher.GamePokemon)
	cgc := &Cardgamecorner{backend: b}
	for _, tt := range []struct {
		card Card
		want string
	}{
		{Card{Name: "Darkness Energy ", Edition: "Undaunted", Number: "79", Rarity: "Promo", SKU: "UD0079V2"}, "079-090_163857_reverseholofoil"},
	} {
		card := tt.card
		card.Variants = []Variant{{Print: "Unl.", Language: "EN", Foil: "Non Foil"}}
		in, err := preprocess(b, &card, 0)
		if err != nil {
			t.Errorf("%s: preprocess: %v", card.SKU, err)
			continue
		}
		id, err := matchPokemon(cgc, &card, 0, in)
		if err != nil || id != tt.want {
			t.Errorf("%s: matchPokemon = %q, %v, want %q", card.SKU, id, err, tt.want)
		}
	}
}
