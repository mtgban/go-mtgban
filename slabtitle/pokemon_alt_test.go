package slabtitle

import "testing"

// The titles below are real Alt titles, sold or listed in November 2026. Alt writes a title in the grading label's
// words ("1999 Pokemon Game Holo Charizard #4") and states the grader, grade, card number and year beside it; a
// sale's title carries no grader of its own.

// altCase is one Alt row: its title and stated fields, and the card and
// printing it names (product 0 when the row must stay unmatched).
type altCase struct {
	title    string
	number   string
	year     int
	grader   string
	grade    float64
	product  int64
	printing string
}

// altRow is the row the command builds from one of Alt's.
func altRow(tt altCase) Row {
	return Row{Kind: "sale", Source: "alt", ID: "x", Game: "pokemon", Title: tt.title,
		Grader: tt.grader, Grade: tt.grade, Number: tt.number, Year: tt.year}
}

// expectAltMatches checks that each Alt row matches its card and printing.
func expectAltMatches(t *testing.T, p *Pokemon, cases []altCase) {
	t.Helper()
	for _, tt := range cases {
		got := p.Match(altRow(tt))
		if got.Status != Matched || got.ProductID != tt.product || got.Printing != tt.printing {
			t.Errorf("%q: got %s %d %q (%s %v), want matched %d %q",
				tt.title, got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.product, tt.printing)
		}
	}
}

// expectAltRefusals checks that no Alt row given is matched.
func expectAltRefusals(t *testing.T, p *Pokemon, cases []altCase) {
	t.Helper()
	for _, tt := range cases {
		got := p.Match(altRow(tt))
		if got.Status == Matched {
			t.Errorf("%q: matched %d %q, want no match", tt.title, got.ProductID, got.Printing)
		}
	}
}

func TestPokemonReadsTheLabelsOpeningWords(t *testing.T) {
	// PSA's label calls Base Set "Pokemon Game": the 1st Edition and
	// Shadowless printings are Base Set (Shadowless)'s, the rest Base Set's.
	p := pokemon(t)
	expectAltMatches(t, p, []altCase{
		{"1999 Pokemon Game 1st Edition Holo Charizard #4 PSA 8", "4", 1999, "PSA", 8, 106999, "1st Edition Holofoil"},
		{"1999 Pokemon Game 1st Edition Holo Venusaur #15", "15", 1999, "BGS", 8.5, 107010, "1st Edition Holofoil"},
		{"1999 Pokemon Game Holo Blastoise #2", "2", 1999, "PSA", 9, 42360, "Holofoil"},
		{"1999 Pokemon Game Holo Raichu #14", "14", 1999, "PSA", 9, 42354, "Holofoil"},
		{"1999 Pokemon Game Holo Venusaur #15", "15", 1999, "CGC", 10, 42355, "Holofoil"},
		{"1999 Pokemon Game Shadowless Charmander #46", "46", 1999, "PSA", 6, 107043, "Unlimited"},
		// Base 2 and a promo the label also opens with "Game" stay theirs.
		{"2000 Pokemon Game Base 2 Holo Charizard #4", "4", 2000, "PSA", 9, 42479, "Holofoil"},
		{"2003 Pokemon Game Black Star Promo Holo Pikachu #012", "012", 2003, "PSA", 10, 88067, "Holofoil"},
	})
	// Base Set Charizard is two products (one the black dot error); the
	// label's wording tells them apart no better than "Base Set" does.
	got := p.Match(altRow(altCase{title: "1999 Pokemon Game Holo Charizard #4", number: "4", year: 1999, grader: "PSA", grade: 8}))
	if got.Status != Ambiguous || got.Reason != ReasonSeveralCards {
		t.Errorf("Game Holo Charizard: got %s %s %d, want ambiguous several_cards", got.Status, got.Reason, got.ProductID)
	}
	// The label calls the Pokemon GO set "Pokemon Go" and 151 "Pokemon Mew".
	expectAltMatches(t, p, []altCase{
		{"2022 Pokemon Go Radiant Venusaur #004", "004", 2022, "PSA", 10, 274465, "Holofoil"},
		{"2022 Pokemon Go Secret Rare Mewtwo Vstar #86", "86", 2022, "PSA", 9, 277024, "Holofoil"},
		{"2023 Pokemon Mew Special Illustration Rare Blastoise Ex #200", "200", 2023, "PSA", 9, 517046, "Holofoil"},
	})
	// "Game" anywhere else is no set: Trading Card Game Classic stays that.
	expectAltMatches(t, p, []altCase{
		{"2023 Pokemon Trading Card Game Classic Charmander #001", "001", 2023, "PSA", 9, 527936, "Holofoil"},
	})
}

func TestPokemonReadsAltsSetWordings(t *testing.T) {
	expectAltMatches(t, pokemon(t), []altCase{
		{"2008 Pokemon Diamond and Pearl Burger King Collection Manaphy #9", "9", 2008, "CGC", 8, 215634, "Reverse Holofoil"},
		{"2006 Pokemon Organized Play Pop Series 1 Holo Rayquaza #3 PSA 10", "3", 2006, "PSA", 10, 88624, "Holofoil"},
		{"2006 Pokemon Organized Play Series 4 Pokemon Fan Club #9", "9", 2006, "PSA", 9, 88226, "Normal"},
		{"2007 Pokemon Organized Play Series 5 Holo Pikachu #12", "12", 2007, "PSA", 9, 88085, "Holofoil"},
		{"2007 Pokemon Organized Play Pop Series 5 Holo Lugia #2 PSA 9", "2", 2007, "PSA", 9, 86907, "Holofoil"},
		{"2008 Pokemon Organized Play Series 7 Corsola #13", "13", 2008, "CGC", 9.5, 84442, "Normal"},
		{"2016 Pokemon XY Trainer Kit Half Deck Pikachu Libre #14", "14", 2016, "PSA", 10, 118819, "Normal"},
		{"2023 Pokemon Classic Charizard and Ho Oh Ex Deck Charmander #001", "001", 2023, "PSA", 9, 527936, "Holofoil"},
		{"2023 Pokemon Classic Venusaur and Lugia Ex Deck Lugia Ex #017", "017", 2023, "PSA", 10, 527905, "Holofoil"},
		{"2020 Pokemon Sword and Shield Snorlax V #197", "197", 2020, "PSA", 9, 208458, "Holofoil"},
		{"2004 Pokemon Team Rocket Returns Holo Rocket's Hitmonchan Ex #98 PSA 10", "98", 2004, "PSA", 10, 88774, "Holofoil"},
		{"2026 Pokemon TCG 30th Celebration Pikachu Ex #150", "150", 2026, "CGC", 10, 712954, "Holofoil"},
		{"2026 Pokemon TCG Mega Evolution Delta Reign Mega Rayquaza Ex #141", "141", 2026, "BGS", 9.5, 728062, "Holofoil"},
		{"2026 Pokemon Mega Evolution Ascended Heroes Mega Attack Rare Mega Gengar Ex #269", "269", 2026, "PSA", 10, 676081, "Holofoil"},
		{"2005 Pokeomon Ex Unseen Forces Holo Tyranitar Ex #111 CGC PRI", "111", 2005, "CGC", 10, 90125, "Holofoil"},
	})
}

func TestPokemonReadsANumberWrittenWithALetteredTotal(t *testing.T) {
	// RC7/RC25: the total carries the subset's letters too.
	expectAltMatches(t, pokemon(t), []altCase{
		{"2013 Pokemon Black and White Legendary Treasures Radiant Collection Pikachu #RC7/RC25 PSA 10", "RC7/RC25", 2013, "PSA", 10, 88105, "Holofoil"},
	})
}

func TestPokemonReadsANameTheHouseWritesWithASlash(t *testing.T) {
	// The catalog joins a tag team's names with "&"; Alt with "/". "Tag Team"
	// is the card's kind, not the TAG grader.
	expectAltMatches(t, pokemon(t), []altCase{
		{"2019 Pokemon Sun and Moon Team Up Latias/Latios Gx #170 PSA 10", "170", 2019, "PSA", 10, 183899, "Holofoil"},
		{"2019 Pokemon Sun and Moon Unbroken Bonds Gardevoir/Sylveon Gx #205", "205", 2019, "CGC", 10, 189316, "Holofoil"},
		{"2019 Pokemon Sun and Moon Hidden Fates Tag Team Articuno/Moltres/Zapdos Gx #66", "66", 2019, "PSA", 10, 197726, "Holofoil"},
	})
}

func TestPokemonDoesNotReadTagTeamAsAGrader(t *testing.T) {
	// "Tag Team" (data: grader_words_in_names) is the card's kind.
	p := pokemon(t)
	title := "2019 Pokemon Sun and Moon Hidden Fates Tag Team Articuno/Moltres/Zapdos Gx #66"
	got := p.grades.parse(joinGraderWords(title, p.graderWords))
	if got.Grader != "" {
		t.Errorf("Grader = %q, want none", got.Grader)
	}
	title = "2019 Pokemon Sun & Moon Tag Team Pikachu & Zekrom GX #33 TAG 10 PRISTINE"
	got = p.grades.parse(joinGraderWords(title, p.graderWords))
	if got.Grader != "TAG" || got.Score != 10 {
		t.Errorf("got %q %v, want TAG 10", got.Grader, got.Score)
	}
}

func TestPokemonReadsAPromoByTheBoxItCameIn(t *testing.T) {
	// A promo's title names the box it came in, and often only the expansion
	// the box was sold for; the era's promo set is the card's set when the
	// card under the number and name is that set's.
	expectAltMatches(t, pokemon(t), []altCase{
		{"2022 Pokemon Sword and Shield Black Star Promo Ultra Premium Collection Charizard Vstar #262", "262", 2022, "PSA", 10, 285396, "Holofoil"},
		{"2023 Pokemon Scarlet and Violet 151 Ultra Premium Collection Mew Ex #053", "053", 2023, "PSA", 9, 518871, "Holofoil"},
		{"2025 Pokemon Mega Evolution Black Star Promo Ultra Premium Collection Mega Charizard X Ex #023", "023", 2025, "PSA", 10, 659612, "Holofoil"},
		{"2025 Pokemon Scarlet and Violet Black Star Promo Black Bolt Tech Sticker Collection Reuniclus #212", "212", 2025, "PSA", 10, 647309, "Holofoil"},
		{"2024 Pokemon Scarlet and Violet Paldean Fates Elite Trainer Box Mimikyu #075", "075", 2024, "PSA", 9, 535952, "Holofoil"},
		{"2025 Pokemon Scarlet and Violet Prismatic Evolutions Elite Trainer Box Eevee #173", "173", 2025, "PSA", 10, 610758, "Holofoil"},
		{"2025 Pokemon Scarlet and Violet Prismatic Evolutions Premium Figure Collection Espeon Ex #175", "175", 2025, "PSA", 10, 655095, "Holofoil"},
		{"2026 Pokemon Black Star Promo Mega Evolution Ascended Heroes Elite Trainer Box N's Zekrom #031", "031", 2026, "PSA", 9, 680480, "Holofoil"},
		{"2026 Pokemon Black Star Promo Mega Evolution Perfect Order Elite Trainer Box Tyrunt #070", "070", 2026, "PSA", 9, 685562, "Holofoil"},
		{"2026 Pokemon Mega Evolution Ascended Heroes Black Star Promo Premium Poster Collection Mega Lucario Ex #033", "033", 2026, "PSA", 10, 685511, "Holofoil"},
		{"2026 Pokemon Mega Evolution Black Star Promo First Partner Illustration Collection Series 1 Charmander #038", "038", 2026, "CGC", 10, 684462, "Holofoil"},
		{"2021 Pokemon Sword and Shield Black Star Celebrations Elite Trainer Box Gold Star Greninja #144", "144", 2021, "PSA", 1, 248731, "Holofoil"},
		{"2017 Pokemon Mega Powers Collection Promo M Lucario Ex #55a", "55a", 2017, "PSA", 9, 131695, "Holofoil"},
		{"2017 Pokemon Trainer XY Collection Promo Shaymin Ex #77a", "77a", 2017, "PSA", 9, 148350, "Holofoil"},
		// A promo prefix only one set numbers with names it without "promo".
		{"2010 Pokemon Heartgold and Soulsilver Holo Lugia #HGSS02 PSA 9", "HGSS02", 2010, "PSA", 9, 86909, "Holofoil"},
	})
}

// TestPokemonLeavesABoxWordOnASetCardUnexplained pins that the box rules
// do not reach an expansion's own card.
func TestPokemonLeavesABoxWordOnASetCardUnexplained(t *testing.T) {
	// A box named beside an expansion's own card may mean a copy priced apart: the 151 box holds a metal Mew ex
	// #205, Destined Rivals' a stamped Moltres ex, Prismatic Evolutions' surprise box a stamped Umbreon ex. A
	// sealed box is no card at all.
	expectAltRefusals(t, pokemon(t), []altCase{
		{"2023 Pokemon Scarlet and Violet 151 Ultra Premium Collection Mew Ex #205", "205", 2023, "PSA", 10, 0, ""},
		{"2025 Pokemon Scarlet and Violet Destined Rivals Ultra Premium Collection Team Rocket's Moltres Ex #208", "208", 2025, "PSA", 10, 0, ""},
		{"2025 Pokemon Scarlet and Violet Prismatic Evolutions Surprise Box Exclusive Umbreon Ex #060", "060", 2025, "PSA", 10, 0, ""},
		{"1999 Pokemon Fossil 1st Edition Sealed Box FACTORY SEALED", "", 1999, "Factory Sealed", 0, 0, ""},
		{"2025 Pokemon Mega Evolution Factory-Sealed Mega Charizard ex Ultra Premium Collection (18 Packs)", "", 2025, "", 0, 0, ""},
	})
}

func TestPokemonReadsAClassicCollectionReprintByItsOriginalSet(t *testing.T) {
	// Celebrations reprints a card with its original number and total; Alt
	// names the original's set too. The reprint is the card, never the
	// original.
	p := pokemon(t)
	expectAltMatches(t, p, []altCase{
		{"2021 Pokemon Celebrations Classic Collection Next Destinies Mewtwo Ex #54", "54", 2021, "PSA", 10, 250339, "Holofoil"},
		{"2021 Pokemon Celebrations Classic Collection Ex Legend Maker Holo Mew Ex #88", "88", 2021, "PSA", 10, 250330, "Holofoil"},
		{"2021 Pokemon Celebrations Classic Collection Pop Series 5 Gold Star Umbreon #17", "17", 2021, "PSA", 10, 250332, "Holofoil"},
		{"2021 Pokemon Supreme Victors Celebrations Classic Collection Holo Garchomp C Lv X #145", "145", 2021, "CGC", 10, 250335, "Holofoil"},
	})
	// Under the original's year the title still names the reprint, which
	// came out years later: no card.
	got := p.Match(altRow(altCase{title: "2009 Pokemon Supreme Victors Celebrations Classic Collection Holo Garchomp C Lv X #145",
		number: "145", year: 2009, grader: "PSA", grade: 10}))
	if got.Status == Matched {
		t.Errorf("original's year: matched %d", got.ProductID)
	}
	// The original's own title still names the original.
	expectAltMatches(t, p, []altCase{
		{"2009 Pokemon Supreme Victors Holo Garchomp C Lv X #145", "145", 2009, "PSA", 10, 85629, "Holofoil"},
	})
}

func TestPokemonReadsACopyTheTitleNames(t *testing.T) {
	// A cosmos, cracked ice, Toys R Us or Pokemon Day copy is a product of
	// its own, filed under another set, that prints the card's number and
	// total. A title naming the card's set and the copy means the copy.
	p := pokemon(t)
	expectAltMatches(t, p, []altCase{
		{"2026 Pokemon Scarlet and Violet Temporal Forces Pokemon Day Collection Pikachu #051", "051", 2026, "PSA", 9, 673358, "Holofoil"},
		{"2016 Pokemon Generations Promo Toys R US Pikachu #26", "26", 2016, "PSA", 8, 144670, "Holofoil"},
		{"2009 Pokemon Platinum Arceus Cracked Ice Holo Charizard #1", "1", 2009, "PSA", 4, 153234, "Holofoil"},
		{"2024 Pokemon Scarlet and Violet Paradox Rift Promo Cosmos Holo Play! Prize Pack Earthen Vessel #163", "163", 2024, "PSA", 9, 703817, "Holofoil"},
	})
	// Without the copy's words the title is the set's card.
	expectAltMatches(t, p, []altCase{
		{"2016 Pokemon Generations Non-Holo Pikachu #26", "26", 2016, "PSA", 8, 113684, "Normal"},
		{"2009 Pokemon Platinum Arceus Holo Charizard #1", "1", 2009, "PSA", 4, 84191, "Holofoil"},
	})
}

func TestPokemonRejectsWhatIsNoCardOfTheCatalog(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []altCase{
		{"2015 Pokemon Art Academy Competition Lily-Chan Pikachu PSA 7", "", 2015, "PSA", 7, 0, ""},
		{"2015 Pokemon Art Academy Competition North America Xime Pikachu #025 PSA 8", "025", 2015, "PSA", 8, 0, ""},
		{"2008 Pokemon Daimond and Pearl Pencil Board Pikachu/Giratina", "", 2008, "BGS", 8, 0, ""},
		{"2022 Pokemon Center X Bear Walker Collection Cards Blastoise", "", 2022, "PSA", 10, 0, ""},
		{"2000 Chrome Series 2 Pokemon Tv Ekno Dodrio #85 PSA 10", "85", 2000, "PSA", 10, 0, ""},
	} {
		got := p.Match(altRow(tt))
		if got.Status != Rejected || got.Reason != ReasonNonSetProduct {
			t.Errorf("%q: got %s %s, want rejected non_set_product", tt.title, got.Status, got.Reason)
		}
	}
}

// TestPokemonKeepsRefusingAltsPricedApartCopies pins Alt's titles of copies
// priced apart as refused.
func TestPokemonKeepsRefusingAltsPricedApartCopies(t *testing.T) {
	expectAltRefusals(t, pokemon(t), []altCase{
		// The prerelease and staff copies, the mini tin's cosmos Umbreon, the
		// stamped Blastoise ex: the oddity gate stays.
		{"2020 Pokemon Sword and Shield Black Star Promo Prerelease Holo Donphan #067", "067", 2020, "PSA", 10, 0, ""},
		{"2025 Pokemon Scarlet and Violet Prismatic Evolutions Promo 8 Pakc Mini Tin Umbreon #059", "059", 2025, "PSA", 9, 0, ""},
		{"2025 Pokemon Scarlet and Violet Stellar Crown Promo Stamp Venusaur Ex & Blastoise Ex Premium Collection Blastoise Ex #030", "030", 2025, "PSA", 10, 0, ""},
		// The league copy is a reverse holo the catalog files apart.
		{"2009 Pokemon Platinum Pokemon League Holo Dialga G #7", "7", 2009, "CGC", 7.5, 0, ""},
		// "Holo Cosmos" is not the catalog's words for the blister's copy.
		{"2020 Pokemon Sword and Shield Promo Holo Cosmos Enhanced 2 Pack Blisters Snorlax #140 PSA 10", "140", 2020, "PSA", 10, 0, ""},
		// No promo set the title names holds Team Rocket's Wobbuffet #203.
		{"2025 Pokemon Scarlet and Violet Destined Rivals Pokemon Center Elite Trainer Box Team Rocket's Wobbuffet #203", "203", 2025, "PSA", 9, 0, ""},
		// "Mega Charizard X Ex" before "Black Star Promo" is no box the data knows.
		{"2025 Pokemon Mega Evolution Mega Charizard X Ex Black Star Promo Oricorio Ex #024", "024", 2025, "PSA", 10, 0, ""},
		// Two catalog sets hold the movie Pikachu #4 and the title names neither.
		{"1999 Pokemon Game Mewtwo Strikes Back Movie Promo Pikachu #4", "4", 1999, "CGC", 9.5, 0, ""},
		// Latin American is no print the catalog sells.
		{"2026 Pokemon Mega Evolution Ascended Heroes Latin American Special Illustration Rare Surfer #293", "293", 2026, "PSA", 10, 0, ""},
	})
}

// An Alt sale's title states no grade words: the label the house states beside
// it (grade_label) is the slab's, so a Black Label 10 is not filed as a BGS 10,
// and a title naming another label than the house's is refused.
func TestPokemonFilesAnAltSaleUnderTheHousesLabel(t *testing.T) {
	p := pokemon(t)
	sale := altRow(altCase{title: "1999 Pokemon Game Holo Venusaur #15", number: "15", year: 1999,
		grader: "BGS", grade: 10})
	sale.GradeLabel = "blackLabel"
	got := p.Match(sale)
	if got.Status != Matched || got.ProductID != 42355 || slabOf(got) != "BGS 10 blackLabel" {
		t.Errorf("BGS BL: got %s %d %q (%s), want matched 42355 BGS 10 blackLabel",
			got.Status, got.ProductID, slabOf(got), got.Reason)
	}
	sale.Grader, sale.GradeLabel = "CGC", "pristine"
	got = p.Match(sale)
	if got.Status != Matched || got.ProductID != 42355 || slabOf(got) != "CGC 10 pristine" {
		t.Errorf("CGC PRI: got %s %d %q (%s), want matched 42355 CGC 10 pristine",
			got.Status, got.ProductID, slabOf(got), got.Reason)
	}
	sale.GradeLabel = ""
	got = p.Match(sale)
	if got.Status != Matched || slabOf(got) != "CGC 10" {
		t.Errorf("no label: got %s %q, want matched CGC 10", got.Status, slabOf(got))
	}
	sale.Title, sale.GradeLabel = "1999 Pokemon Game Holo Venusaur #15 CGC 10 GEM MINT", "pristine"
	got = p.Match(sale)
	if got.Status != Rejected || got.Reason != ReasonGradeMismatch || slabOf(got) != "" || got.ProductID != 0 {
		t.Errorf("GEM MINT vs pristine: got %s %s %q product %d, want rejected grade_mismatch with no slab",
			got.Status, got.Reason, slabOf(got), got.ProductID)
	}
}
