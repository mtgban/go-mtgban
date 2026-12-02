package slabtitle

import "testing"

// The titles below are the second review of pokemon-4's probes.

func TestPokemonExcusesAnExpansionOnlyBesideItsBox(t *testing.T) {
	// A set's name in a promo's title says where the promo came from only
	// beside a box sold for that expansion ("Paldean Fates Elite Trainer
	// Box"), and only for an expansion of the promo's era: a McDonald's,
	// deck, league or exclusives set names a copy sold apart.
	p := pokemon(t)
	for _, title := range []string{
		"2023 Pokemon Scarlet & Violet McDonald's Collection 2023 Promo Sprigatito #1 PSA 10",
		"2023 Pokemon Scarlet & Violet McDonald's Collection 2022 Promo Sprigatito #1 PSA 10",
		"2023 Pokemon Scarlet & Violet McDonald's Collection 2024 Promo Fuecoco #2 PSA 10",
		"2023 Pokemon Scarlet & Violet 2023 World Championship Decks Promo Pikachu #027 PSA 10",
		"2023 Pokemon Scarlet & Violet Battle Academy 2024 Promo Pikachu #027 PSA 10",
		"2024 Pokemon Scarlet & Violet Deck Exclusives Promo Pikachu #027 PSA 10",
		"2023 Pokemon Scarlet & Violet Trick or Trade Booster Bundle Promo Pikachu #027 PSA 10",
		"2023 Pokemon Scarlet & Violet Southeast Asia Exclusives Promo Pikachu #027 PSA 10",
		"2024 Pokemon Scarlet & Violet League and Championship Cards Promo Iron Treads ex #073 PSA 10",
		"2023 Pokemon Scarlet & Violet Paldea Evolved Promo Lucario ex #017 PSA 10",
	} {
		got := p.Match(row(title))
		if got.Status == Matched {
			t.Errorf("%q: matched %d %q, want no match", title, got.ProductID, got.Printing)
		}
	}
}

func TestPokemonRejectsTwoCardNumbersWhateverSeparatesThem(t *testing.T) {
	p := pokemon(t)
	for _, title := range []string{
		"2022 Pokemon Sword & Shield Ultra Premium Collection Charizard V #SWSH260 Charizard VMAX #SWSH261 PSA 10",
		"2022 Pokemon Sword & Shield Black Star Promo Charizard VMAX #SWSH261 / Charizard VSTAR #SWSH262 PSA 10",
		"2022 Pokemon Sword & Shield Black Star Promo Charizard VMAX #SWSH261 - Charizard VSTAR #SWSH262 PSA 10",
	} {
		got := p.Match(row(title))
		if got.Status != Rejected || got.Reason != ReasonNonSetProduct {
			t.Errorf("%q: got %s %s %d, want rejected non_set_product", title, got.Status, got.Reason, got.ProductID)
		}
	}
	// A "Pop N" count is no card number, and a deck's number before a
	// card's stays what it was.
	got := p.Match(row("2000 Pokemon Team Rocket 1st Edition Holo Dark Charizard #4, Pop 1 #3 PSA 10"))
	if got.Reason == ReasonNonSetProduct {
		t.Errorf("Pop count: got %s %s, want no lot", got.Status, got.Reason)
	}
	got = p.Match(row("2020 Pokemon Sun & Moon Battle Academy Deck #30 Pikachu #19 CGC 10 GEM MINT"))
	if got.Status != Ambiguous || got.Reason != ReasonSeveralCards {
		t.Errorf("deck number: got %s %s, want ambiguous several_cards", got.Status, got.Reason)
	}
}

func TestPokemonReadsAReprintWhoseNameHoldsItsOriginalsSet(t *testing.T) {
	// "Here Comes Team Rocket!" holds the name of the set it reprints.
	expectMatches(t, pokemon(t), []matchedAs{
		{"2021 Pokemon Celebrations Classic Collection Here Comes Team Rocket! #15 PSA 10", 250323, "Holofoil"},
	})
}
