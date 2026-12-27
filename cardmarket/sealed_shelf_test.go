package cardmarket

import (
	"testing"

	cm "github.com/mtgban/go-cardmarket"
)

// TestSealedShelfHoldsNoProduct pins which of the catalog's own headings are
// read as holding nothing to price. Each game writes its own name in front of
// the heading, so the match is on the tail and not the whole.
func TestSealedShelfHoldsNoProduct(t *testing.T) {
	for _, tt := range []struct {
		category string
		want     bool
	}{
		{"Pokémon Coins", true},
		{"Yugioh Event Tickets", true},
		{"RB Set", true},
		{"Flesh And Blood Lots", true},
		{"Pokémon PCG Set", true},
		{"Magic Event Tickets", true},
		{"Magic Miscellaneous", true},
		// Four land packs and stations are linked on Magic's.
		{"Magic Lot", false},
		// The lots hold the odd real product, so they are priced like
		// anything else and refused one at a time where they are not.
		{"One Piece Lots", false},
		{"Yugioh Lot", false},
		{"Pokémon Lot", false},
		// What the datastore is missing is not what the catalog is not
		// selling, and only the second is shelved.
		{"Riftbound Champion Decks", false},
		{"Pokémon Booster", false},
		{"Lorcana Sets", false},
		{"Riftbound Box Sets", false},
		// The heading is the tail, not a word inside it.
		{"Coins of Elsewhere", false},
		{"Coins", true},
		{"", false},
	} {
		_, got := sealedShelfHoldsNoProduct(tt.category)
		if got != tt.want {
			t.Errorf("sealedShelfHoldsNoProduct(%q) = %v, want %v", tt.category, got, tt.want)
		}
	}
}

// TestSealedNotOurs pins the product names read as holding nothing to price:
// empty packaging in every game, and a game's own marks.
func TestSealedNotOurs(t *testing.T) {
	for _, tt := range []struct {
		game cm.Game
		name string
		want bool
	}{
		{cm.GamePokemon, "V Powers Tins: Eevee V Empty Tin", true},
		{cm.GameYuGiOh, "Empty Legendary Decks II Box", true},
		{cm.GameYuGiOh, "Rush Duel: Saga of Hope Booster Box", true},
		{cm.GameYuGiOh, "Legendary Decks II (OCG)", true},
		{cm.GameYuGiOh, "Structure Deck R: Undead World", true},
		{cm.GameYuGiOh, "Starter Deck: Pegasus (non-sealed)", true},
		{cm.GameYuGiOh, "Structure Deck: Marik Card Pack", true},
		{cm.GameYuGiOh, "World Championship 2011 Card Pack Booster", false},
		{cm.GameYuGiOh, "Speed Duel: Battle City Box Decks Only (4 Card Packs)", false},
		{cm.GameYuGiOh, "Legendary Decks II", false},
		{cm.GameYuGiOh, "Structure Deck: Rise of the True Dragons", false},
		{cm.GamePokemon, "Rush Duel Booster Box", false},
		{cm.GamePokemon, "Surging Sparks 24 Sleeved Booster Case", true},
		{cm.GamePokemon, "Surging Sparks Sleeved Booster Case", false},
		{cm.GameMagic, "Relic Tokens: Eternal Collection Booster", true},
		{cm.GameMagic, "100 random Commons", true},
		{cm.GameMagic, "Salvat: Elfos Deck", true},
		// A real product without an id stays logged.
		{cm.GameMagic, "Nauctis: The Sunken Realm Collector Booster", false},
		{cm.GameMagic, "Secrets of Strixhaven: \"Silverquill\" Seeded Booster", false},
	} {
		got := sealedNotOurs(tt.game, tt.name)
		if got != tt.want {
			t.Errorf("sealedNotOurs(%v, %q) = %v, want %v", tt.game, tt.name, got, tt.want)
		}
	}
}

// TestSealedIsLooseSet pins which names of Magic's shelf of sets are loose
// cards, and that the ending is read on no other shelf.
func TestSealedIsLooseSet(t *testing.T) {
	for _, tt := range []struct {
		category, name string
		want           bool
	}{
		{"MtG Set", "Portal Rare Set", true},
		{"MtG Set", "Secrets of Strixhaven: Mystical Archive: Full Set (V.1)", true},
		{"MtG Set", "Secret Lair Drop Series: My Arrakis, My Superdrop: Secret Lair x Dune: Spice Set (Halo Foil)", true},
		{"MtG Set", "Secret Lair Drop Series: My Arrakis, My Superdrop: Secret Lair x Dune: Spice (Halo Foil)", false},
		{"MtG Set", "Collectors' Edition: Full Set (Sealed)", false},
		{"MtG Set", "Hascon 2017 Promos: Full Set", false},
		{"MtG Set", "San Diego Comic-Con 2017 Promos: Full Set", true},
		{"Magic Theme Deck Display", "Commander Deck Set", false},
		{"Magic Theme Deck Display", "The Hobbit: Scene Box Set", false},
	} {
		got := sealedIsLooseSet(cm.ProductList{CategoryName: tt.category, Name: tt.name})
		if got != tt.want {
			t.Errorf("sealedIsLooseSet(%q, %q) = %v, want %v", tt.category, tt.name, got, tt.want)
		}
	}
}
