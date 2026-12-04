package slabtitle

import "testing"

// The titles below are constructed in the houses' wording, each a wrong
// match or a lost match the box and promo rules must not make.

// notMatchedAs is a title, the product it must not match, and the one it
// may match instead (0 where only a refusal is right).
type notMatchedAs struct {
	row     Row
	wrong   int64
	allowed int64
}

// expectNoWrongMatch checks that no title matches its wrong product, and
// that a title that matches at all matches the allowed one.
func expectNoWrongMatch(t *testing.T, p *Pokemon, cases []notMatchedAs) {
	t.Helper()
	for _, tt := range cases {
		got := p.Match(tt.row)
		if got.Status == Matched && (got.ProductID == tt.wrong || got.ProductID != tt.allowed) {
			t.Errorf("%q: matched %d %q, want %d or no match (never %d)",
				tt.row.Title, got.ProductID, got.Printing, tt.allowed, tt.wrong)
		}
	}
}

func TestPokemonPairsACopyOnlyByAnEqualTotalAndAYearNearTheTitle(t *testing.T) {
	// A promo prints no total, so a copy filed elsewhere under its name and
	// number is no copy of it; a copy dated years from the title is not the
	// title's either.
	expectNoWrongMatch(t, pokemon(t), []notMatchedAs{
		{altRow(altCase{title: "2023 Pokemon Scarlet and Violet Black Star Promo Cosmos Holo Pikachu #027", number: "027", year: 2023, grader: "PSA", grade: 10}), 279927, 500263},
		{row("2023 Pokemon Scarlet & Violet Promo Cosmos Holo Pikachu #27 PSA 10 GEM MINT"), 279927, 500263},
		{row("2026 Pokemon Mega Promo Cosmos Holo Sobble #54 CGC 10 PRISTINE"), 212996, 699878},
		{row("2026 Pokemon Mega Evolution Promo Cosmos Holo Goodra #77 PSA 10 GEM MINT"), 173114, 0},
		{row("2009 Pokemon Platinum Supreme Victors Cosmos Holo Zapdos #48 PSA 9 MINT"), 489360, 0},
		{row("2006 Pokemon EX Crystal Guardians Cosmos Holo Bulbasaur #46 PSA 9 MINT"), 517271, 0},
		{row("2026 Pokemon Mega Evolution 30th Celebration Pokemon Center Exclusive Pikachu #27 PSA 10 GEM MINT"), 500264, 0},
	})
	// The promo set's own cosmos copies match.
	expectMatches(t, pokemon(t), []matchedAs{
		{"2023 Pokemon Scarlet & Violet Promo Cosmos Holo Pikachu #27 PSA 10 GEM MINT", 500263, "Holofoil"},
		{"2026 Pokemon Mega Promo Cosmos Holo Sobble #54 CGC 10 PRISTINE", 699878, "Holofoil"},
	})
}

func TestPokemonKeepsAPromoFromWordsThatNameAnotherCopy(t *testing.T) {
	// Prize Pack, Professor Program and McDonald's copies share the promo's
	// name and number; their words are no box the promo came in.
	expectNoWrongMatch(t, pokemon(t), []notMatchedAs{
		{row("2023 Pokemon Scarlet & Violet Prize Pack Series 3 Promo #017 Lucario ex - PSA GEM MT 10"), 484396, 0},
		{row("2025 Pokemon Scarlet & Violet Professor Program Promo #222 Professor's Research - PSA GEM MT 10"), 664827, 0},
		{row("2023 Pokemon Scarlet & Violet McDonald's Collection Promo Holo Sprigatito #1 PSA 10 GEM MINT"), 477184, 516512},
		{row("2023 Pokemon SV McDonald's Match Battle Promo #1 Sprigatito - PSA GEM MT 10"), 477184, 516512},
		{row("2023 Pokemon Scarlet & Violet Play! Pokemon Prize Pack Series 3 Promo Mimikyu ex #004 PSA 10"), 487435, 0},
		{row("2023 Pokemon Scarlet and Violet Paldea Evolved Elite Trainer Box Cosmos Holo Pikachu #027 PSA 10"), 500263, 0},
	})
}

func TestPokemonLeavesAnExOfItsEraUndecidedWithoutAFinish(t *testing.T) {
	// The catalog sells the EX-era ex cards as Normal and as Holofoil, as one
	// product or two; a title that names no finish has not said which.
	p := pokemon(t)
	for _, title := range []string{
		"2006 Pokemon Organized Play Pop Series 4 Deoxys Ex #17 PSA 10",
		"2006 Pokemon POP Series 3 Ho-Oh Ex #17 CGC 5 EX",
	} {
		got := p.Match(row(title))
		if got.Status != Ambiguous || got.Reason != ReasonPrinting {
			t.Errorf("%q: got %s %s %d %q, want ambiguous printing", title, got.Status, got.Reason, got.ProductID, got.Printing)
		}
	}
	expectMatches(t, p, []matchedAs{
		{"2006 Pokemon Organized Play Pop Series 4 Holo Deoxys Ex #17 PSA 10", 84774, "Holofoil"},
		{"2006 Pokemon POP Series 3 Holo Ho-Oh Ex #17 CGC 5 EX", 97809, "Holofoil"},
		// An ex card of today is printed one way.
		{"2023 Pokemon Scarlet & Violet 151 Gold Rare Mew EX #205 PSA 10 GEM MINT", 517051, "Holofoil"},
	})
}

func TestPokemonTriesTheWidenedReadingOnlyWhereThePlainFindsNoMatch(t *testing.T) {
	// The label's opening word, the slash and a name read outside its set's
	// name are readings tried after the plain one, never in its place.
	p := pokemon(t)
	expectMatches(t, p, []matchedAs{
		{"2023 Pokemon Mew ex Scarlet & Violet 151 #151 PSA 10", 516566, "Holofoil"},
		{"2021 Pokemon Mew V Fusion Strike #113 PSA 10", 253274, "Holofoil"},
		{"2024 Pokemon Mew ex Paldean Fates SIR #232 PSA 10", 534919, "Holofoil"},
		{"1999 Pokemon Base Set 1st Edition/Shadowless Holo Chansey #3 PSA 8", 106998, "1st Edition Holofoil"},
		{"2019 Pokemon Detective Pikachu #10 PSA 10", 186015, "Holofoil"},
		{"2009 Pokemon Platinum Arceus #AR1 PSA 10", 83592, "Holofoil"},
		{"2005 Pokemon EX Deoxys Non-Holo #17 PSA 9", 84759, "Normal"},
	})
	expectAltMatches(t, p, []altCase{
		{"2023 Pokemon Mew Special Illustration Rare Blastoise Ex #200", "200", 0, "PSA", 9, 517046, "Holofoil"},
		{"2019 Pokemon Sun and Moon Team Up Latias/Latios Gx #170 PSA 10", "170", 2019, "PSA", 10, 183899, "Holofoil"},
		{"2016 Pokemon XY Trainer Kit Half Deck Pikachu Libre #14", "14", 0, "PSA", 10, 118819, "Normal"},
	})
}

func TestPokemonRejectsATitleListingSeveralCards(t *testing.T) {
	p := pokemon(t)
	for _, title := range []string{
		"2022 Pokemon Sword & Shield Ultra Premium Collection Charizard V #SWSH260, Charizard VMAX #SWSH261, Charizard VSTAR #SWSH262 - PSA GEM MT 10",
		"2023 Pokemon Scarlet & Violet 151 Ultra Premium Collection #053 Mew ex & #052 Mewtwo PSA 10",
	} {
		got := p.Match(row(title))
		if got.Status != Rejected || got.Reason != ReasonNonSetProduct {
			t.Errorf("%q: got %s %s %d, want rejected non_set_product", title, got.Status, got.Reason, got.ProductID)
		}
	}
	// A number with its total and a set's own number are one card.
	expectMatches(t, p, []matchedAs{
		{"2013 Pokemon Black and White Legendary Treasures Radiant Collection Pikachu #RC7/RC25 PSA 10", 88105, "Holofoil"},
		{"2000 Pokemon Base Set 2 Holo Charizard #4/130 PSA 9 MINT", 42479, "Holofoil"},
	})
}

func TestPokemonReadsTheFinishWordsInEitherOrder(t *testing.T) {
	expectAltMatches(t, pokemon(t), []altCase{
		{"1999 Pokemon Game Holo 1st Edition Charizard #4", "4", 0, "PSA", 9, 106999, "1st Edition Holofoil"},
		{"1999 Pokemon Base Set Holo 1st Edition Venusaur #15 PSA 9", "15", 1999, "PSA", 9, 107010, "1st Edition Holofoil"},
	})
}

func TestPokemonReadsEitherHalfOfATrainerKit(t *testing.T) {
	// A trainer kit's set is named after its two half decks, each numbered
	// from 1: "Half Deck Suicune" is the kit's, and the name picks the card.
	expectAltMatches(t, pokemon(t), []altCase{
		{"2016 Pokemon XY Trainer Kit Half Deck Suicune #14", "14", 0, "PSA", 10, 118850, "Normal"},
		{"2016 Pokemon XY Trainer Kit Half Deck Pikachu Libre #14", "14", 0, "PSA", 10, 118819, "Normal"},
	})
}

func TestPokemonReadsANumberWithALetteredTotalWithoutItsHash(t *testing.T) {
	// The stated RC7 is the title's "RC7/RC25" written without "#": the two numbers agree (the total is read off as
	// "#RC7/RC25" reads it), so no number_mismatch. The number left in the body is no word the card explains, as
	// for any number written without "#".
	got := pokemon(t).Match(altRow(altCase{title: "2013 Pokemon Black and White Legendary Treasures Radiant Collection Pikachu RC7/RC25 PSA 10",
		number: "RC7", year: 2013, grader: "PSA", grade: 10}))
	if got.Reason == ReasonNumberMismatch {
		t.Errorf("got %s %s %v, want the numbers to agree", got.Status, got.Reason, got.Candidates)
	}
}

func TestPokemonExcusesAnExpansionOnlyBesideItsBox(t *testing.T) {
	// A set's name in a promo's title says where the promo came from only beside a box sold for that expansion
	// ("Paldean Fates Elite Trainer Box"), and only for an expansion of the promo's era: a McDonald's, deck, league
	// or exclusives set names a copy sold apart.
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
