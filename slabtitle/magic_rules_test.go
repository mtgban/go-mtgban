package slabtitle

import (
	"slices"
	"testing"
)

// A title's silence chooses only the set's base printing: Enchanting Tales'
// anime Doubling Season (#81, outside the base set) carries only the set's
// own borderless frame, and is named only by its number.
func TestMagicSilenceChoosesOnlyTheBasePrinting(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2023 Magic: The Gathering Wilds of Eldraine: Enchanting Tales Foil Doubling Season - PSA GEM MT 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2023 Magic: The Gathering Wilds of Eldraine: Enchanting Tales Foil #81 Doubling Season - PSA GEM MT 10"), Matched, 509560, "Foil", ""},
		{titled("2023 Magic: The Gathering Wilds of Eldraine: Enchanting Tales Foil #52 Doubling Season - PSA GEM MT 10"), Matched, 509529, "Foil", ""},
	})
}

// A Japan-only variant is named by its own words or its own number, never
// by the language alone.
func TestMagicNamesAJapanOnlyVariantByItsWords(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2020 Magic The Gathering MTG Ikoria: Lair of Behemoths Japanese Foil Mysterious Egg CGC 10"), Ambiguous, 0, "", ReasonVariant},
		{titled("2020 Magic The Gathering MTG Ikoria: Lair of Behemoths Japanese Godzilla Series Borderless Foil Mysterious Egg CGC 10"), Matched, 212065, "Foil", ""},
		{titled("2021 Magic The Gathering MTG Strixhaven Mystical Archive Japanese Foil Time Warp CGC 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2021 Magic The Gathering MTG Strixhaven Mystical Archive Japanese Alternate Art Foil Time Warp CGC 10"), Matched, 235153, "Foil", ""},
		// "Etched" is a word the English Time Warp shares: it does not name the
		// Japanese one.
		{titled("2021 Magic The Gathering MTG Strixhaven Mystical Archive Japanese Etched Foil Time Warp CGC 10"), Ambiguous, 0, "", ReasonVariant},
		{titled("2021 Magic The Gathering MTG Strixhaven Mystical Archive Japanese Foil #85 Time Warp CGC 10"), Matched, 235153, "Foil", ""},
		{titled("2022 Magic The Gathering MTG Streets of New Capenna Japanese Foil Gala Greeters CGC 10"), Ambiguous, 0, "", ReasonVariant},
		// The catalog sells the card in Japanese: the row keeps its reason.
		{titled("2019 Magic The Gathering War of the Spark Japanese Alternate Art #97 Liliana, Dreadhorde General - PSA MINT 9"), Ambiguous, 0, "", ReasonPrinting},
	})
}

// A serial-numbered copy is never implied: the title must say it is one.
func TestMagicNeverImpliesASerialNumberedCopy(t *testing.T) {
	m := magic(t)
	for _, title := range []string{
		"2025 Magic The Gathering Tarkir Dragonstorm Retro Frame Foil Mox Jasper CGC 10",
		"2024 Magic The Gathering Ravnica Remastered Double Rainbow Foil Spark Double - PSA MINT 9",
		"2024 Magic The Gathering Ravnica Remastered Retro Frame Double Rainbow Foil #319 Spark Double - PSA MINT 9",
		"2023 Magic: The Gathering Tales Of Middle-Earth Double Rainbow Foil Sauron, The Dark Lord - PSA GEM MT 10",
	} {
		got := m.Match(titled(title))
		if got.Status == Matched && slices.ContainsFunc(m.productUnits(got.ProductID), func(unit *magicProduct) bool {
			return slices.Contains(unit.tags, "serialized")
		}) {
			t.Errorf("%q matched the serial-numbered %d", title, got.ProductID)
		}
	}
	checkMagic(t, m, []magicCase{
		{titled("2023 Magic: The Gathering Tales Of Middle-Earth Poster Borderless Foil Sauron, The Dark Lord - PSA GEM MT 10"), Matched, 518155, "Foil", ""},
		// "Poster" is not the plain card's word: it names the borderless poster,
		// its serial-numbered twin never implied.
		{titled("2023 Magic: The Gathering Tales Of Middle-Earth Poster Foil Sauron, The Dark Lord - PSA GEM MT 10"), Matched, 518155, "Foil", ""},
		{titled("2023 Magic: The Gathering Tales Of Middle-Earth Foil Sauron, The Dark Lord - PSA GEM MT 10"), Ambiguous, 0, "", ReasonSeveralCards},
	})
}

// productUnits answers the indexed products of a TCGplayer product id.
func (m *Magic) productUnits(product int64) []*magicProduct {
	var out []*magicProduct
	for _, units := range m.byName {
		for _, unit := range units {
			if unit.product == product && !slices.Contains(out, unit) {
				out = append(out, unit)
			}
		}
	}
	return out
}

// A set code is no dimension, the "Japan" of "Japan Showcase" no language,
// and a card named by a finish word ("Foil") is not named by it.
func TestMagicReadsSetCodesTreatmentsAndFinishWordsInTheirPlace(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2022 Magic The Gathering 2X2 Textured Foil #574 Wrenn and Six - PSA GEM MT 10"), Matched, 276310, "Foil", ""},
		{titled("2024 Magic The Gathering MTG Foundations Japan Showcase Foil Doubling Season #428 BGS 9.5"), Matched, 590857, "Foil", ""},
		// The fracture foil #438 is a Japan showcase too.
		{titled("2024 Magic The Gathering MTG Foundations Japan Showcase Foil Doubling Season BGS 9.5"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2024 Magic The Gathering MTG Foundations Showcase Doubling Season BGS 9.5 GEM"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2019 Magic The Gathering Ultimate Masters Foil Snapcaster Mage PSA 10"), Matched, 179455, "Foil", ""},
	})
}

// A grading label's letters are read right after the card's name only, and
// "A" only on a colourless artifact.
func TestMagicReadsLabelLettersInTheirPlace(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("1993 Magic The Gathering MTG Unlimited Frozen Shade PSA 10 C K"), Ambiguous, 0, "", ReasonUnexplained},
		{titled("1993 Magic The Gathering MTG Unlimited C K Frozen Shade PSA 10"), Ambiguous, 0, "", ReasonUnexplained},
		{titled("1993 Magic The Gathering MTG Alpha Bayou A BGS 9"), Ambiguous, 0, "", ReasonUnexplained},
		{titled("1993 Magic The Gathering MTG Alpha Mox Pearl R A BGS 9"), Matched, 1198, "Normal", ""},
	})
}

// A test print is a copy priced apart, not a print; a number over its set's
// total is the card's collector number; a surge foil sold apart still makes
// its card sold foil.
func TestMagicReadsTheMinorWordings(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("1993 Magic The Gathering MTG Beta Test Print Black Lotus BGS 9"), Rejected, 0, "", ReasonVariant},
		{titled("2023 MTG Commander Masters Foil Borderless Arcane Signet #653/1067 CGC 10"), Matched, 503407, "Foil", ""},
		{Row{Title: "2023 MTG Commander Masters Foil Borderless Arcane Signet CGC 10", Number: "653/1067"}, Matched, 503407, "Foil", ""},
		{Row{Title: "2025 Magic The Gathering MTG Commander Final Fantasy Cloud's Limit Break CGC 9 MINT", Number: "0014"}, Ambiguous, 0, "", ReasonPrinting},
	})
}

// A number over a total the catalog does not record for the named set (its
// base set size or card count) is a serial: a serialized twin may be
// numbered within the run (Multiverse Legends /500). Commander Legends
// records 511 and 718, so its printed /361 is read as a serial too.
func TestMagicReadsANumberOverATotalAsASerial(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2023 Magic The Gathering Multiverse Legends Sheoldred Whispering One #146/500 PSA 10"), Ambiguous,
			491982, "", ReasonVariant},
		{titled("2023 Magic The Gathering Multiverse Legends Sheoldred Whispering One #146/281 PSA 10"), Ambiguous,
			491982, "", ReasonVariant},
		{titled("2023 Magic The Gathering Multiverse Legends Baral, Chief of Compliance #138/500 PSA 10"), Ambiguous,
			491974, "", ReasonVariant},
		{titled("2023 Magic The Gathering Multiverse Legends Kaheera, the Orphanguard #177/500 PSA 10"), Ambiguous,
			492013, "", ReasonVariant},
		{titled("2023 Magic The Gathering LTC Cabal Coffers #390/500 PSA 10"), Ambiguous, 518198, "", ReasonVariant},
		{titled("2020 Magic The Gathering Commander Legends Jeweled Lotus 319/361 PSA 10"), Ambiguous, 0, "",
			ReasonVariant},
	})
}

// A stated number replaces a title's that names no card of the name, and a
// house's number for a set that prints none is not compared, though a name
// of several arts still refuses.
func TestMagicFollowsTheRowContractForNumbers(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{Row{Title: "2023 MTG Commander Masters Foil Bribery #0653 CGC 10", Number: "0077"}, Matched, 504562, "Foil", ""},
		{Row{Title: "2023 MTG Commander Masters Foil Bribery #0077 CGC 10", Number: "0078"}, Ambiguous, 0, "", ReasonNumberMismatch},
		// Both numbers name a Black Lotus of the set, and both end refused for
		// the foil word: that reason is kept.
		{Row{Title: "2022 Magic The Gathering 30th Anniversary Foil #228 Black Lotus - BGS MINT 9", Number: "525"}, Ambiguous, 0, "", ReasonPrinting},
		{Row{Title: "1993 Magic The Gathering MTG Unlimited Serra Angel CGC 9 MINT", Number: "231"}, Matched, 9201, "Normal", ""},
		{Row{Title: "1993 Magic The Gathering MTG Unlimited Blue Sky Island CGC 9 MINT", Number: "999"}, Ambiguous, 0, "", ReasonSeveralCards},
		{titled("1993 Magic The Gathering MTG Unlimited Serra Angel #231 CGC 9 MINT"), Unmatched, 0, "", ReasonNoCard},
	})
}

// A one-word set phrase inside a card's name does not name the set.
func TestMagicReadsNoSetOutOfACardName(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2010 Magic The Gathering Darksteel Juggernaut PSA 9"), Rejected, 0, "", ReasonNoSetOverlap},
		{titled("1994 Magic The Gathering Dark Heart of the Wood PSA 9"), Rejected, 0, "", ReasonNoSetOverlap},
	})
}

// A reject, oddity or language word inside a card's or a set's name is the
// name's; the same word beside it still refuses the title.
func TestMagicReadsNoRefusalOutOfANameItHolds(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("1996 Magic The Gathering Mirage Phyrexian Dreadnought PSA 9"), Matched, 5170, "Normal", ""},
		{titled("1996 Magic The Gathering Mirage Sealed Fate PSA 9"), Matched, 5218, "Normal", ""},
		{titled("2018 Magic The Gathering Signature Spellbook Jace Foil Mystical Tutor #6 PSA 10"), Matched, 162752, "Foil", ""},
		{titled("2019 Magic The Gathering Mystery Booster Playtest Cards Rift PSA 9"), Matched, 202666, "Normal", ""},
		{titled("2021 Magic The Gathering Mystery Booster Playtest Cards Rift PSA 9"), Matched, 246939, "Normal", ""},
		{titled("2019 Magic The Gathering Mystery Booster Playtest Cards Rift Signed PSA 9"), Rejected, 0, "", ReasonVariant},
		{titled("1996 Magic The Gathering Mirage Phyrexian Dreadnought Japanese PSA 9"), Rejected, 0, "", ReasonLanguage},
		{titled("1996 Magic The Gathering Mirage Sealed Fate Misprint PSA 9"), Rejected, 0, "", ReasonVariant},
	})
}

// A card's name may leave out the "The" it opens with, and a set's name be
// written the way matcher/magic's EditionTable reads it.
func TestMagicReadsTheShorterNames(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2023 Magic The Gathering Lord of the Rings Tales Of Middle-Earth One Ring #246 PSA 10"), Ambiguous, 487805, "", ReasonPrinting},
		{titled("2014 Magic The Gathering 2015 Core Set Chord of Calling PSA 9"), Ambiguous, 91110, "", ReasonPrinting},
		{titled("1999 Magic The Gathering Sixth Edition Birds of Paradise PSA 9"), Matched, 2481, "Normal", ""},
		{titled("1997 Magic The Gathering 5th Edition Necropotence PSA 9"), Matched, 2290, "Normal", ""},
		{titled("1994 Magic The Gathering 3rd Edition Serra Angel PSA 9"), Matched, 1562, "Normal", ""},
		{titled("1994 Magic The Gathering 3rd Edition / Revised Wheel of Fortune PSA 9"), Matched, 1624, "Normal", ""},
	})
}

// A title naming a language matches only a product of its own in it.
func TestMagicNamesOnlyAProductOfItsOwnLanguage(t *testing.T) {
	m := magic(t)
	for _, unit := range m.byName["mana drain"] {
		if unit.set == "LEGITA" && unit.inLanguage("Italian") {
			t.Error("the Italian Legends copy, sold under the English product, is named by an Italian title")
		}
	}
}

// A title that names no treatment and no number chooses only a base set's
// one printing that every other printing of the name differs from by a
// word: never in The List or Secret Lair, never among art variants.
func TestMagicSilenceChoosesOnlyAPrintingAWordSetsApart(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2020 Magic The Gathering The List Reshape PSA 9"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2020 Magic The Gathering The List Storm Crow PSA 9"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2020 Magic The Gathering The List Eternal Witness PSA 9"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2019 Magic The Gathering Secret Lair Drop Goblin Lackey PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2019 Magic The Gathering Secret Lair Drop Vandalblast PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2025 Magic The Gathering Final Fantasy Foil Cid, Timeless Artificer PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2023 Magic The Gathering The Lord of the Rings: Tales of Middle-earth Foil Nazgûl PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2022 Magic The Gathering The Brothers' War Retro Artifacts Foil Adaptive Automaton PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2020 Magic The Gathering Theros Beyond Death Foil Plains PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2025 Magic The Gathering Avatar: The Last Airbender Eternal Aang, Air Nomad PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2024 Magic The Gathering Modern Horizons 3 Foil Snow-Covered Wastes PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2018 Magic The Gathering Battlebond Will Kenrith PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
		// A foil word narrows the printings before silence chooses.
		{titled("2016 Magic The Gathering Conspiracy: Take the Crown Foil Kaya, Ghost Assassin PSA 10"), Matched, 121934, "Foil", ""},
		{titled("2018 Magic The Gathering Battlebond Foil Will Kenrith PSA 10"), Matched, 168438, "Foil", ""},
		// A base printing beside another sold foil is no choice either: the
		// houses leave "Borderless" and "Extended Art" out.
		{titled("2021 Magic The Gathering Modern Horizons 2 Foil Cabal Coffers PSA 9"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2020 Magic The Gathering Commander Legends Foil Jeweled Lotus PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
	})
}

// A starred number is the language variant's own number: it names that
// product, and never the unstarred card.
func TestMagicReadsAStarredNumber(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2019 Magic The Gathering War of the Spark Foil Liliana, Dreadhorde General #97★ PSA 9"), Matched, 189007, "Foil", ""},
		{Row{Title: "2019 Magic The Gathering War of the Spark Foil Liliana, Dreadhorde General PSA 9", Number: "97★"}, Matched, 189007, "Foil", ""},
		{titled("2019 Magic The Gathering War of the Spark Foil #97 Liliana, Dreadhorde General PSA 9"), Matched, 187117, "Foil", ""},
	})
}

// A tag the title names that no other printing of the name in the set carries names the product, with its other
// tags; serialized and etched must still be said, and a serial-numbered product so named is left ambiguous for its
// serial. The set's only printing of a name is named by it.
func TestMagicReadsATagOnlyOnePrintingCarries(t *testing.T) {
	m := magic(t)
	checkMagic(t, m, []magicCase{
		{titled("2023 Magic The Gathering Multiverse Legends Serialized Ragavan, Nimble Pilferer 123/500 PSA 10"),
			Ambiguous, 491987, "", ReasonVariant},
		{titled("2024 Magic The Gathering Ravnica Remastered Retro Frame Foil Serial Numbered Spark Double PSA 9"),
			Ambiguous, 531360, "", ReasonVariant},
		{titled("2020 Magic The Gathering Ikoria: Lair of Behemoths Japanese Godzilla Series Foil Mysterious Egg CGC 10"), Matched, 212065, "Foil", ""},
		{titled("2022 Magic The Gathering Secret Lair Drop Galaxy Foil Sol Ring PSA 10"), Matched, 528288, "Foil", ""},
		{titled("2022 Magic The Gathering 30th Anniversary Play Promos Foil Serra Angel PSA 10"), Matched, 284951, "Foil", ""},
		{titled("2023 Magic The Gathering Multiverse Legends Ragavan, Nimble Pilferer PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
	})
	if !slices.ContainsFunc(m.productUnits(491987), func(unit *magicProduct) bool { return slices.Contains(unit.tags, "serialized") }) {
		t.Error("491987 is not the serial-numbered Ragavan")
	}
}

// Silence chooses nothing in a set of drops (Secret Lair), outside a base set (Midnight Hunt's #380-383 lands),
// beside a printing that differs by a tag the houses have no word for (Dominaria United's promo-pack Cut Down), or
// beside one the catalog marks an alternative printing (Unfinity).
func TestMagicSilenceKeepsItsLimits(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2019 Magic The Gathering Secret Lair Drop Bitterblossom PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2021 Magic The Gathering Innistrad: Midnight Hunt Island PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2022 Magic The Gathering Dominaria United Cut Down PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2022 Magic The Gathering Unfinity Aerialephant PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
		// The catalog marks the plain Imotekh beside its surge foil an
		// alternative printing.
		{titled("2022 Magic The Gathering Warhammer 40,000 Commander Imotekh the Stormlord PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
	})
}

// A title silent on the treatment names no printing where another of the
// name in the set is sold in its printing: the house left "Borderless" out of
// fanatics WEEKLY5319191, stated #325. The number still names the card.
func TestMagicSilenceNamesNoPrintingBesideAnother(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2021 Magic The Gathering MTG Modern Horizons 2 Foil Cabal Coffers PSA 9 MINT"), Ambiguous, 0, "", ReasonSeveralCards},
		{Row{Title: "2021 Magic The Gathering MTG Modern Horizons 2 Foil Cabal Coffers PSA 9 MINT", Number: "325"}, Matched, 239397, "Foil", ""},
		{Row{Title: "2021 Magic The Gathering MTG Modern Horizons 2 Foil Cabal Coffers PSA 9 MINT", Number: "301"}, Matched, 239396, "Foil", ""},
		{titled("2021 Magic The Gathering MTG Modern Horizons 2 Foil Borderless Cabal Coffers PSA 9 MINT"), Matched, 239397, "Foil", ""},
		{Row{Title: "2020 Magic The Gathering Commander Legends Foil Jeweled Lotus PSA 10", Number: "319"}, Matched, 226669, "Foil", ""},
	})
}

// A treatment word two printings carry names neither where they differ only by a tag the houses leave out: FIC's
// surge foil Terra is #212 borderless and #223 not (fanatics WEEKLY6201510, stated #0212). Where one printing
// carries the word, it names it.
func TestMagicTreatmentWordNamesNoPrintingBesideAnUnsaidTag(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2025 Magic The Gathering MTG Commander FF Surge Foil Terra Herald Of Hope CGC 10 PRISTINE"), Ambiguous, 0, "", ReasonSeveralCards},
		{Row{Title: "2025 Magic The Gathering MTG Commander FF Surge Foil Terra Herald Of Hope CGC 10 PRISTINE", Number: "0212"}, Matched, 631064, "Foil", ""},
		{Row{Title: "2025 Magic The Gathering MTG Commander FF Surge Foil Terra Herald Of Hope CGC 10 PRISTINE", Number: "0223"}, Matched, 618884, "Foil", ""},
		{titled("2025 Magic The Gathering MTG Commander FF Surge Foil Tifa Martial Artist CGC 9.5 MINT+"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2025 Magic The Gathering MTG Commander FF Surge Foil Tifa Martial Artist #0214 CGC 9.5 MINT+"), Matched, 631066, "Foil", ""},
		{titled("2025 Magic The Gathering MTG Final Fantasy Surge Foil Aerith Gainsborough CGC 10"), Matched, 630867, "Foil", ""},
	})
}

// Silence leaves aside an etched or serial-numbered copy, which every stored
// slab title of one names: it takes the plain foil beside it in any set
// type, Secret Lair included.
func TestMagicSilenceLeavesAsideACopyATitleMustName(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2022 Magic The Gathering Secret Lair Foil Demonlord Belzenlok PSA 10"), Matched, 251772, "Foil", ""},
		{titled("2022 Magic The Gathering Secret Lair Drop Foil Dragonlord Ojutai PSA 10"), Matched, 625077, "Foil", ""},
		{titled("2023 Magic The Gathering Commander Masters Foil Demonlord Belzenlok PSA 10"), Matched, 504183, "Foil", ""},
	})
}

// A word only one of the printings left standing fits names it: of LTR's borderless One Rings only the bundle #451
// is a promo, only the poster #748 a poster (its serial-numbered twin never implied), and "Borderless" alone names
// neither.
func TestMagicNamesThePrintingEveryWordFits(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2023 Magic The Gathering MTG Promo Tales Of Middle-Earth Borderless Foil The One Ring CGC 10"), Matched, 488270, "Foil", ""},
		{titled("2023 Magic The Gathering MTG Tales Of Middle-Earth Borderless Foil The One Ring CGC 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2023 Magic The Gathering MTG Tales Of Middle-Earth Poster Foil The One Ring CGC 10"), Matched, 517451, "Foil", ""},
	})
}

// A bare number is read as a number is: the ripple foil #32★ beside the
// plain #32 is not named by "32" for lacking the tag the title leaves
// unsaid, nor is it taken for having it.
func TestMagicReadsABareNumberAsANumber(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2024 Magic The Gathering Modern Horizons 3 Commander Foil 32 Eldrazi Confluence PSA 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2024 Magic The Gathering Modern Horizons 3 Commander Foil 32 Ripple Foil Eldrazi Confluence PSA 10"), Matched, 553399, "Foil", ""},
	})
}

// Every tag magic_words.json names is a promo type or frame effect of
// matcher/magic, or its own oversized or language variant tag; a misspelt
// one is an error.
func TestMagicWordsNameOnlyTheMatchersTags(t *testing.T) {
	var vocabulary magicWords
	err := readData("data/magic_words.json", &vocabulary)
	if err != nil {
		t.Fatal(err)
	}
	err = checkTags(&vocabulary)
	if err != nil {
		t.Fatal(err)
	}
	vocabulary.NeverImplied = append(vocabulary.NeverImplied, "serialised")
	err = checkTags(&vocabulary)
	if err == nil {
		t.Error("checkTags took the misspelt tag \"serialised\"")
	}
}

// Every EditionTable edition magic_aliases.json names resolves against
// matcher/magic's table; a bogus one is an error.
func TestMagicAliasesResolve(t *testing.T) {
	var file magicAliases
	err := readData("data/magic_aliases.json", &file)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveMagicAliases(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved) != len(file.EditionTable)+len(file.Aliases) {
		t.Errorf("resolved %d aliases from %d rows", len(resolved), len(file.EditionTable)+len(file.Aliases))
	}
	file.EditionTable = append(file.EditionTable, "No Such Edition")
	_, err = resolveMagicAliases(file)
	if err == nil {
		t.Error("resolveMagicAliases took the edition \"No Such Edition\"")
	}
}
