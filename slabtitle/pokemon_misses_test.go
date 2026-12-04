package slabtitle

import "testing"

// matchedAs is one title and the catalog card and printing it names.
type matchedAs struct {
	title    string
	product  int64
	printing string
}

// expectMatches checks that each title matches its card and printing.
func expectMatches(t *testing.T, p *Pokemon, cases []matchedAs) {
	t.Helper()
	for _, tt := range cases {
		got := p.Match(row(tt.title))
		if got.Status != Matched || got.ProductID != tt.product || got.Printing != tt.printing {
			t.Errorf("%q: got %s %d %q (%s %v), want matched %d %q",
				tt.title, got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.product, tt.printing)
		}
	}
}

// The titles below are real Goldin and Fanatics Collect titles, sold or
// listed in late November 2026, that the matcher missed.

func TestPokemonReadsALetteredNumberWithoutItsZeros(t *testing.T) {
	// The catalog numbers the Aquapolis and Skyridge holos H01 to H32; the
	// houses write H1.
	expectMatches(t, pokemon(t), []matchedAs{
		{"2003 Pokemon Skyridge Holo #H4 Beedrill - PSA GEM MT 10", 83764, "Holofoil"},
		{"2003 Pokemon Aquapolis Holo #H2 Arcanine - PSA GEM MT 10", 83576, "Holofoil"},
		{"2003 Pokemon Skyridge Holo Gengar #H9 BGS 9.5 GEM MINT", 85668, "Holofoil"},
	})
}

func TestPokemonReadsANumberWithALetterTheCatalogKeepsApart(t *testing.T) {
	// SM104a is the gold Solgaleo GX, a product of its own beside SM104.
	expectMatches(t, pokemon(t), []matchedAs{
		{"2019 Pokemon Sun & Moon Promo Gold Rare Solgaleo GX #SM104a PSA 10 GEM MINT", 202637, "Holofoil"},
	})
	got := pokemon(t).Match(row("2019 Pokemon Sun & Moon Promo Solgaleo GX #SM104 PSA 10 GEM MINT"))
	if got.ProductID == 202637 {
		t.Error("SM104 matched the SM104a card")
	}
}

func TestPokemonReadsAGoldStarWhereverTheTitleWritesIt(t *testing.T) {
	// The catalog names a gold star card "Rayquaza Star"; Goldin writes "Gold
	// Star" before the number and the name after it.
	expectMatches(t, pokemon(t), []matchedAs{
		{"2005 Pokemon EX Deoxys Gold Star Holo #107 Rayquaza - PSA MINT 9", 88636, "Holofoil"},
		{"2006 Pokemon EX Holon Phantoms Holo #104 Gold Star Pikachu - PSA VG-EX 4", 88111, "Holofoil"},
		{"2006 Pokemon Gold Star ex Holon Phantoms Holo #102 Gyarados - PSA NM 7", 86003, "Holofoil"},
		{"2006 Pokemon EX Dragon Frontiers Gold Star Holo #100 Charizard - PSA GEM MT 10", 84198, "Holofoil"},
		{"2005 Pokemon EX Gold Star EX Delta Species Holo #111 Groudon - PSA PR 1", 85927, "Holofoil"},
		{"2006 Pokemon EX Legend Maker Holo #90 Gold Star Regice - PSA GEM MT 10", 88658, "Holofoil"},
		{"2007 Pokemon POP Series 5 Espeon Gold Star #16 BGS 9 MINT", 85329, "Normal"},
	})
}

func TestPokemonDoesNotReadAGoldStarIntoAPlainCard(t *testing.T) {
	p := pokemon(t)
	// EX Deoxys #22 is the plain Rayquaza; a title calling it a gold star
	// describes another card.
	got := p.Match(row("2005 Pokemon EX Deoxys Gold Star Holo #22 Rayquaza - PSA MINT 9"))
	if got.Status == Matched {
		t.Errorf("gold star title matched the plain card %d", got.ProductID)
	}
	// Without "Gold Star" the title does not name the star card.
	got = p.Match(row("2004 Pokemon EX Team Rocket Returns Holo #107 Mudkip - CGC GEM MINT 10"))
	if got.Status == Matched {
		t.Errorf("a title without Gold Star matched %d", got.ProductID)
	}
}

func TestPokemonReadsTheDeltaSpeciesOfACardThatIsOne(t *testing.T) {
	p := pokemon(t)
	expectMatches(t, p, []matchedAs{
		{"2006 Pokemon EX Dragon Frontiers Reverse Holo #5 Milotic (Delta Species) - PSA GEM MT 10", 87458, "Reverse Holofoil"},
		{"2006 Pokemon EX Legend Maker Holo #93 Pikachu, Delta Species - PSA GEM MT 10", 88107, "Holofoil"},
		{"2006 Pokemon EX Holon Phantoms Gold Star Holo #102 Gyarados (Delta Species) - PSA NM 7", 86003, "Holofoil"},
	})
	// Holon Phantoms' gold star Mewtwo is no delta species: the words are
	// not the card's.
	got := p.Match(row("2006 Pokemon EX Holon Phantoms Gold Star Holo #103 Mewtwo (Delta Species) - PSA NM 7"))
	if got.Status == Matched {
		t.Errorf("matched %d for a card that is no delta species", got.ProductID)
	}
}

func TestPokemonReadsSetsTheHousesShorten(t *testing.T) {
	expectMatches(t, pokemon(t), []matchedAs{
		{"2000 Pokemon Rocket 1st Edition Holo #4 Dark Charizard - PSA GEM MT 10", 84572, "1st Edition Holofoil"},
		{"2000 Pokemon Rocket 1st Edition #21 Dark Charizard - PSA GEM MT 10", 84573, "1st Edition"},
		{"2000 Pokemon Rocket #12 Dark Slowbro First Edition Holo - PSA MINT 9", 84654, "1st Edition Holofoil"},
		{"2004 Pokemon EX Team Rocket Reverse Holo #20 Dark Tyranitar - PSA GEM MT 10", 84662, "Reverse Holofoil"},
		{"2004 Pokemon EX Team Rocket Returns Holo Rocket's Entei Ex #97 PSA 9 MINT", 88769, "Holofoil"},
		{"2004 Pokemon EX Team Magma Vs Aqua Holo Team Magma's Torkoal #12 CGC 5.5 EX+", 89845, "Holofoil"},
		{"2004 Pokemon EX Magma VS Aqua Reverse Holo Pikachu #43 CGC 10 GEM MINT", 88077, "Reverse Holofoil"},
		{"1999 Pokemon Shadowless Holo #4 Charizard - PSA MINT 9", 106999, "Unlimited Holofoil"},
		{"2005 Pokemon Unseen Forces Reverse Holo #55 Eevee - PSA GEM MT 10", 85081, "Reverse Holofoil"},
		{"2013 Pokemon Black & White Legendary Treasures Radiant Full Art Mew Ex #RC24 CGC 6.5 EXMT+", 87413, "Holofoil"},
		{"2004 Pokemon Kids' WB! Poke Card Creator Contest #2 Wurmple - CGC GEM MINT 10", 162269, "Normal"},
		{"2004 Pokemon Kids WB! Poke Card Creator Pikachu #5 BGS 8.5 NM-MT+", 162272, "Normal"},
	})
}

func TestPokemonReadsWhatTheHousesMisspell(t *testing.T) {
	// Each misspelling names no card or set in the catalog.
	expectMatches(t, pokemon(t), []matchedAs{
		{"2002 Pokemon Legendary Collection Reverse Holo #84 Onyx - BGS GEM MINT 9.5 - True Gem+ - Pop 6", 87877, "Reverse Holofoil"},
		{"2014 Pokemon XY Phanton Forces #34 Gengar EX - PSA MINT 9", 94167, "Holofoil"},
		{"2003 Pokemon Ex Ruby & Shappire Holo Mewtwo Ex #101 BGS 9.5 GEM MINT", 87428, "Holofoil"},
	})
}

func TestPokemonReadsAPromoSetFromItsNumber(t *testing.T) {
	// A promo number's letters are its set's ("SM60" is SM Promos): a title
	// that calls the card a promo or a black star needs no more of the set's
	// name, whatever box it names between.
	expectMatches(t, pokemon(t), []matchedAs{
		{"2017 Pokemon Sun & Moon Charizard GX Premium Collection Black Star Promo Holo #SM60 Charizard GX - PSA GEM MT 10", 148151, "Holofoil"},
		{"2019 Pokemon Black Star Unified Minds Promo Holo #SM206 Pikachu - PSA GEM MT 10", 198771, "Holofoil"},
		{"2017 Pokemon Sun & Moon Black Star Premium Pikachu Sidekick Collection Holo #SM98 Pikachu - PSA GEM MT 10", 166411, "Holofoil"},
		{"2013 Pokemon Team Plasma Box Black Star Promo #BW73 Darkrai - CGC GEM MINT 10", 84703, "Holofoil"},
		{"2007 Pokemon Diamond & Pearl Black Star Promo Blister Exclusive Holo #DP03 Piplup - PSA MINT 9", 88147, "Holofoil"},
	})
}

func TestPokemonReadsAPromoNumberWrittenWithoutItsLetters(t *testing.T) {
	// The title names the set; its numbers all open with SWSH.
	expectMatches(t, pokemon(t), []matchedAs{
		{"2021 Pokemon Sword & Shield Promo Battle Styles Single-Pack Blister Holo Charmander #092 PSA 10", 234282, "Holofoil"},
		{"2022 Pokemon Sword & Shield Promo GO Premium Collection Holo Radiant Eevee #230 PSA 10 GEM MINT", 270724, "Holofoil"},
	})
}

func TestPokemonReadsABlackStarPromoByItsYear(t *testing.T) {
	// "Black Star Promo" with no era is the promo set of the title's years:
	// Wizards' until 2003, Nintendo's from then.
	p := pokemon(t)
	expectMatches(t, p, []matchedAs{
		{"2000 Pokemon Black Star Promo Holo #13 Venusaur - PSA GEM MT 10 - Pop 9", 90311, "Holofoil"},
		{"2002 Pokemon League Black Star Promo #48 Articuno - PSA GEM MT 10", 83648, "Normal"},
		{"2003 Pokemon Black Star Promo Holo #012 Pikachu - PSA GEM MT 10", 88067, "Holofoil"},
		{"2006 Pokemon Black Star Promo Holo #040 Mew - PSA MINT 9", 87402, "Holofoil"},
		{"2002 Pokemon Wizards of the Coast Black Star Promo #45 Scyther - PSA GEM MT 10", 88993, "Normal"},
		{"2006 Pokemon Nintendo Black Star Promos Cosmos Holo #039 Rayquaza ex - PSA NM 7", 88644, "Holofoil"},
	})
	// A promo set that began after the title's year is not the card's.
	got := p.Match(row("2000 Pokemon Black Star Promo Holo #032 Articuno ex - PSA 9 MINT"))
	if got.Status == Matched {
		t.Errorf("a 2000 title matched %d of a promo set that began in 2003", got.ProductID)
	}
}

func TestPokemonPicksThePromoCopyTheTitleNames(t *testing.T) {
	// Each of these shares its name and number with another product of its
	// set; the title's words say which.
	p := pokemon(t)
	expectMatches(t, p, []matchedAs{
		{"2010 Pokemon HeartGold & SoulSilver Promo Unleashed Blisters Cosmos Holo Latias #HGSS10 CGC 8", 86653, "Holofoil"},
		{"2003 Pokemon Best of Game Promos Reverse Holo #1 Electabuzz Winner - PSA GEM MT 10", 167078, "Reverse Holofoil"},
		{"2003 Pokemon Best Of Game Winner Dark Ivysaur #6 PSA 10 GEM MINT", 107876, "Normal"},
		{"2003 Pokemon Best Of Game Dark Ivysaur #6 PSA 10 GEM MINT", 84616, "Normal"},
		{"2023 Pokemon SV Promo Obsidian Flames Center ETB Charmander #44 PSA 10 GEM MINT", 512036, "Holofoil"},
		{"2023 Pokemon SV Promo Obsidian Flames ETB Charmander #44 PSA 10 GEM MINT", 512035, "Holofoil"},
	})
	// The cosmos holo Gengar is a blister product, not the Perfect Order card.
	got := p.Match(row("2026 Pokemon Mega Evolution Perfect Order Cosmos Holo Gengar #50 CGC 10 PRISTINE"))
	if got.Status == Matched {
		t.Errorf("cosmos holo title matched %d", got.ProductID)
	}
}

func TestPokemonRejectsTheCopiesTheHousesNameAsVariants(t *testing.T) {
	// A stamp, a placing, a test print or a print error: each shares the
	// card's name and number and is priced as something else.
	p := pokemon(t)
	for _, title := range []string{
		"2005 Pokemon EX Deoxys Gold Star Holo #107 Rayquaza - EU Print - PSA GEM MT 10",
		"2001 Pokemon Neo Revelation Double Holo Ho-Oh #7 CGC 8.5 NM-MT+",
		"2005 Pokemon EX Unseen Forces Stamp Reverse Holo #27 Ho-Oh - PSA GEM MT 10",
		"2005 Pokemon EX Unseen Forces Stamp Holo #I/28 Unown - PSA GEM MT 10",
		"1999 Pokemon Base Set 1st Edition Holo #4 Charizard, Thick Stamp - BGS MINT 9",
		"1999 Pokemon Base Set Shadowless 1st Edition Thin Stamp Holo Charizard #4 BGS 8.5 NM-MT+",
		"2017 Pokemon Sun & Moon Burning Shadows 1st Place Pokemon League Reverse Holo #41 Raichu - PSA GEM MT 10",
		"2016 Pokemon XY Steam Siege League 3rd Place Reverse Holo Volcarona #15 PSA 10 GEM MINT",
		"2024 Pokemon Mew English Scarlet & Violet 151 Ultra Ball League - Top Prize #151 Mew ex - PSA GEM MT 10",
		"2003 Pokemon EX Dragon City Championships Holo #98 Charmander - PSA GEM MT 10",
		"2003 Pokemon EX Dragon State Champions Holo #99 Charmeleon - PSA GEM MT 10",
		"2000 Pokemon Team Rocket Test Prints UV Coated Spectratech Foil #3/#14 Dark Blastoise/Dark Weezing - CGC EXCELLENT 5",
		"2012 Pokemon Next Destinies Test Print Without Text Mewtwo EX - CGC NM/MINT 8",
		"2000 Pokemon Gym Challenge Holo #21 Blaine's Charizard, Corrected Symbol - CGC GEM MINT 10 - Pop 7",
		"2003 Pokemon Best Of Game Promo Winner #6 Dark Ivysaur - Faded - PSA MINT 9",
		"2002 Pokemon Expedition For Position Only Charizard #39 CGC 9 MINT",
		"2007 Pokemon POP Series 5 Inverted Back Holo Pikachu #12 PSA 6 EXMT",
		"2004 Pokemon World Championships Promo No Stamp Tropical Wind #26 PSA 9 MINT",
	} {
		got := p.Match(row(title))
		if got.Status != Rejected || got.Reason != ReasonVariant {
			t.Errorf("%q: got %s %s %d, want rejected variant", title, got.Status, got.Reason, got.ProductID)
		}
	}
}

func TestPokemonDoesNotTakeACardsNameForAVariantWord(t *testing.T) {
	// "Faded" marks a faded print, and Faded Town is a card.
	expectMatches(t, pokemon(t), []matchedAs{
		{"2015 Pokemon XY Ancient Origins Reverse Holo Faded Town #73 PSA 10 GEM MINT", 101495, "Reverse Holofoil"},
	})
}

func TestPokemonDoesNotTakePartOfACardsNameForAVariantWord(t *testing.T) {
	// "Stamp Reverse Holo" marks a stamped copy; Reset Stamp is a card.
	got := pokemon(t).Match(row("2019 Pokemon Sun & Moon Unified Minds Reset Stamp Reverse Holo #206 PSA 10 GEM MINT"))
	if got.Status == Rejected {
		t.Errorf("got rejected %s for the card Reset Stamp", got.Reason)
	}
}

func TestPokemonRejectsALotOfSeveralCards(t *testing.T) {
	p := pokemon(t)
	for _, title := range []string{
		"1999 Pokemon Jungle Holo PSA MINT 9 Collection (16 Different) - Featuring Snorlax, Flareon, Vaporeon",
		"2002 E-Promos Hole-Punched Kiosk Demo BGS NM-MT+ 8.5 Collection (3) - Featuring Manhole-e, Hoppip Glossy C, Pichu Glossy C",
		"2019 Pokemon Sun & Moon Black Star Promo Holo #SM190 Detective Pikachu CGC GEM MINT 10 Collection (5)",
		"2000 Pokemon Gym Heroes Rare Holos PSA MINT 9 Complete Set (19) - Featuring Blaine's Moltres, Sabrina's Gengar, Rocket's Scyther",
		"2010 Pokemon HeartGold & SoulSilver Holo #113/#114 Lugia Legend PSA GEM MT 10 Pair (2 Different)",
		"2004 Pokemon EX Hidden Legends Reverse Holo Pair #67/69 Minun/Plusle - PSA MINT 9 (2)",
		"2006 Pokemon EX Holon Phantoms Holo CGC PRISTINE 10 Graded Pair (2) Featuring Latios (Delta Species), Latias (Delta Species)",
		"1999 Pokemon Base Set #98 Fire Energy (Set of 6) Shadowless - PSA MINT 9",
		"Lot(2) 2006 Pokemon EX Dragon Frontiers Holo & Reverse Holo Snorlax #10 PSA 9 MINT ALL",
		"2023 Pokemon Black Star Promo Pokemon X Van Gogh Pikachu With Grey Felt Hat 2-Card Pack - PSA GEM MT 10",
		"2007 Pokemon POP Series 5 Unopened Ho-Oh Foil Pack (2 Cards) - Possible Gold Star Umbreon, Espeon - PSA GEM MT 10",
	} {
		got := p.Match(row(title))
		if got.Status != Rejected || got.Reason != ReasonNonSetProduct {
			t.Errorf("%q: got %s %s %d, want rejected non_set_product", title, got.Status, got.Reason, got.ProductID)
		}
	}
	// A box named "Collection" is where a single promo came from.
	expectMatches(t, p, []matchedAs{
		{"2022 Pokemon Sword & Shield Promo GO Premium Collection Holo Radiant Eevee #230 PSA 10 GEM MINT", 270724, "Holofoil"},
		{"2013 Pokemon Black & White Promo Sylveon Collection Holo Leafeon #BW87 PSA 9 MINT", 91600, "Holofoil"},
	})
}

func TestPokemonRejectsWhatIsNoPokemonCard(t *testing.T) {
	p := pokemon(t)
	for _, title := range []string{
		"Oct. 1998 Pokemon Power #3 Gengar Cover (Newsstand) - CGC 4.5 - Included With Nintendo Power #113 - Featuring Tangela",
		"2025 One Piece OP13 Carrying on His Will Red Manga Alternate Art #OP13-118 Monkey D. Luffy - PSA GEM MT 10",
		"1998 Pocket Monsters Sealdass Fancy Graffiti #12 Pikachu & Kusaihana - PSA GEM MT 10",
		"2026 Pokemon B-Side Label Stickers 30th Anniversary CGC 10 PRISTINE",
		"1998 Pokemon Merlin Series 1 Poster Special Glitter Misty #S28 CGC 10 GEM MINT",
	} {
		got := p.Match(row(title))
		if got.Status != Rejected || got.Reason != ReasonNonSetProduct {
			t.Errorf("%q: got %s %s %d, want rejected non_set_product", title, got.Status, got.Reason, got.ProductID)
		}
	}
}

func TestPokemonReadsTheEraAloneAsItsFirstSet(t *testing.T) {
	// HeartGold SoulSilver and XY Base Set are the first sets of their eras;
	// a title that names the era and no other set names them.
	expectMatches(t, pokemon(t), []matchedAs{
		{"2010 Pokemon HeartGold & SoulSilver Reverse Holo Gyarados #123 PSA 7 NRMT", 85995, "Reverse Holofoil"},
		{"2014 Pokemon XY Full Art Venusaur Ex #141 PSA 9 MINT", 90325, "Holofoil"},
		{"2011 Pokemon Black & White Holo Emboar #19 PSA 8 NM-MT", 85181, "Holofoil"},
	})
}

func TestPokemonDoesNotTakeTheEraForASetWhenTheTitleNamesAnother(t *testing.T) {
	p := pokemon(t)
	for _, title := range []string{
		// Emerging Powers #19 is no Emboar; Black and White #19 is, and the
		// title does not name that set.
		"2012 Pokemon Black & White Emerging Powers Holo Emboar #19 PSA 9 MINT",
		"2011 Pokemon HeartGold & SoulSilver Call Of Legends Holo Gyarados #123 PSA 9 MINT",
		// EX Dragon Frontiers #100 is the gold star; EX Dragon #100 is the
		// plain Charizard, and "EX Dragon" here is part of another set's name.
		"2003 Pokemon EX Dragon Frontiers Holo Charizard #100 PSA 9 MINT",
	} {
		got := p.Match(row(title))
		if got.Status == Matched {
			t.Errorf("%q: matched %d of a set the title does not name", title, got.ProductID)
		}
	}
}

func TestPokemonReadsTheRarityWordsOfAPrimeAndAnRGBRare(t *testing.T) {
	expectMatches(t, pokemon(t), []matchedAs{
		{"2010 Pokemon HeartGold & SoulSilver Triumphant Prime Holo #94 Gengar - PSA GEM MT 10", 85679, "Holofoil"},
		{"2010 Pokemon HeartGold & SoulSilver Undaunted Prime Holo #81 Espeon - PSA GEM MT 10", 85323, "Holofoil"},
		{"2026 Pokemon 30th Celebration RGB Rare #G Mew - PSA MINT 9", 717608, "Holofoil"},
		{"2026 Pokemon 30th Celebration RGB Mew #B PSA 9 MINT", 717609, "Holofoil"},
	})
}

func TestPokemonReadsTheVanGoghPromo(t *testing.T) {
	expectMatches(t, pokemon(t), []matchedAs{
		{"2023 Pokemon Scarlet & Violet Pokemon x Van Gogh Promo #085 Pikachu with Grey Felt Hat - PSA GEM MT 10", 518861, "Normal"},
	})
}

func TestPokemonReadsTheSetAndEraNamesGoldinWritesLonger(t *testing.T) {
	expectMatches(t, pokemon(t), []matchedAs{
		{"2026 Pokemon Mega Evolutions Chaos Rising #122 Mega Greninja ex - BGS NM-MT 8", 693518, "Holofoil"},
		{"2002 Pokemon Expedition Base Set Reverse Holo #80 Haunter - TAG GEM MINT 10", 86024, "Reverse Holofoil"},
	})
}

func TestPokemonDoesNotTakeAGoldStarForItsNormalPrinting(t *testing.T) {
	// A gold star is a holo; where the catalog sells it as a Holofoil and a
	// Normal, a title that does not say Holo has not said which.
	got := pokemon(t).Match(row("2007 Pokemon POP Series 5 Gold Star #17 Umbreon - PSA GEM MT 10"))
	if got.Status != Ambiguous || got.Reason != ReasonPrinting {
		t.Errorf("got %s %s %d %q, want ambiguous printing", got.Status, got.Reason, got.ProductID, got.Printing)
	}
	// Espeon's is sold as a Normal only.
	expectMatches(t, pokemon(t), []matchedAs{
		{"2007 Pokemon POP Series 5 Gold Star #16 Espeon - PSA GEM MT 10", 85329, "Normal"},
		{"2007 Pokemon POP Series 5 Gold Star Holo #17 Umbreon - PSA GEM MT 10", 90153, "Holofoil"},
	})
}
