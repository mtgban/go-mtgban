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
		card storeCard
		want string
	}{
		{storeCard{Name: "Shining Charizard", Edition: "Neo Destiny", Number: "107", Rarity: "Rare Secret"}, "107-105_89163_1steditionholofoil"},
		{storeCard{Name: "Wartortle ", Edition: "Base", Number: "42", Rarity: "Uncommon"}, "042-102_107039_1stedition"},
		{storeCard{Name: "Bebe's Search", Edition: "Mysterious Treasures", Number: "109", Rarity: "Uncommon"}, "109-123_83761"},
	} {
		card := tt.card
		card.Variants = []storeVariant{{Print: "First Edition", Language: "EN", Foil: "Non Foil"}}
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

// TestMatchPokemon pins what a listing's wording does not say: the set a
// shelf of the store's own name holds, the energies the catalog calls basic,
// the printing a SKU is listed for, and the promo or jumbo a later version of
// a number is, or the pattern of a reverse holo, which its image names.
func TestMatchPokemon(t *testing.T) {
	b := gametest.Backend(t, matcher.GamePokemon)
	cgc := &Cardgamecorner{backend: b, bridge: map[int]int{363935: 169944, 870135: 676992}}
	hoOh := "/products/pokemon/ho-/ho-oh-gx/sm-black-star-promos-ho-oh-gx-363935.jpg"
	for _, tt := range []struct {
		card storeCard
		want string
	}{
		{storeCard{Name: "Pikachu", Edition: "McDonald's Collection 2019", Number: "6", Rarity: "Promo", SKU: "MCD190006"}, "006-012_200967_holofoil"},
		{storeCard{Name: "Litten (Holo)", Edition: "McDonald's Collection 25th", Number: "15", Rarity: "Promo", SKU: "MCD250015V2"}, "015-025_232341_holofoil"},
		{storeCard{Name: "Grass Energy", Edition: "Scarlet & Violet Energies", Number: "001", Rarity: "Common", SKU: "SVEen0001"}, "001_475425"},
		{storeCard{Name: "Fire Energy (Cosmo Holo)", Edition: "Scarlet & Violet Energies", Number: "002", Rarity: "Rare Holo", SKU: "SVE0002"}, "002_517178_holofoil"},
		{storeCard{Name: "Darkness Energy ", Edition: "Undaunted", Number: "79", Rarity: "Promo", SKU: "UD0079V2"}, "079-090_163857_reverseholofoil"},
		{storeCard{Name: "Ho-Oh GX", Edition: "Sun & Moon: Black Star Promos", Number: "80", Rarity: "Oversized", SKU: "SM0080V2", Extra: hoOh}, "sm80_169944_holofoil"},
		{storeCard{Name: "Ho-Oh GX", Edition: "Sun & Moon: Black Star Promos", Number: "80", Rarity: "Promo", SKU: "SM0080", Extra: hoOh}, "sm80_148425_holofoil"},
		{storeCard{Name: "Erika's Oddish (Energy Reverse)", Edition: "Ascended Heroes: Additionals", Number: "001", Rarity: "Common", SKU: "xASC0001", Extra: "/prodotti/singles/pokemon/images/xasc/erikas-oddish-energy-reverse_870135.jpg", Variants: []storeVariant{{Print: "Unl.", Language: "EN", Foil: "Reverse Holo"}}}, "001-217_676992_reverseholofoil"},
	} {
		card := tt.card
		if card.Variants == nil {
			card.Variants = []storeVariant{{Print: "Unl.", Language: "EN", Foil: "Non Foil"}}
		}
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
