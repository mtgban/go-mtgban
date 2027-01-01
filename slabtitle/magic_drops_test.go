package slabtitle

import "testing"

// A Secret Lair drop's name the catalog gives the card counts as said when
// the title states the printing (DropPrinting): the drop's cards are sold
// in both, so a title silent on it stays unsettled (a CGC slab's Fanatics
// title aside: TestMagicReadsASilentDropTitleAsTheDropsRegularCopy), and
// another drop's name, or the drop name of a card outside Secret Lair, is
// not explained.
func TestMagicReadsASecretLairDropNameBesideItsPrinting(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2026 MTG SLD Masters Of The Universe Foil Borderless Bone Throne #2792 CGC 10 PRISTINE"),
			Matched, 715976, "Foil", ""},
		{titled("2026 Magic The Gathering MTG SLD Life In Pelican Town Foil Borderless Crop Rotation CGC 8.5"),
			Matched, 707363, "Foil", ""},
		{titled("2023 Magic The Gathering MTG Secret Lair Drop Foil Creepshow Zombie Master #1460 PSA 10 GEM"),
			Matched, 517923, "Foil", ""},
		{titled("2026 MTG SLD Masters Of The Universe Borderless Bone Throne #2792 PSA 10 GEM MT"),
			Ambiguous, 715976, "", ReasonUnexplained},
		{titled("2026 MTG SLD Masters Of The Universe Sol Ring #2783 PSA 10 GEM MT"),
			Ambiguous, 715813, "", ReasonUnexplained},
		{titled("2026 MTG SLD Life In Pelican Town Foil Borderless Bone Throne #2792 CGC 10 PRISTINE"),
			Ambiguous, 715976, "", ReasonUnexplained},
		{titled("2025 MTG Final Fantasy Masters Of The Universe Foil Vivi Ornitier #0570 CGC 10"),
			Ambiguous, 656848, "", ReasonUnexplained},
		// A drop whose foil has a name of its own ("Raised Foil").
		{titled("2025 MTG SLD Mana Symbiote Raised Foil Swamp #1952 CGC 9.5"),
			Matched, 653165, "Foil", ""},
	})
}

// A sealed product names one drop, the words it opens with, the partner and
// the finish it ends with aside; a bundle of drops names none.
func TestMagicReadsADropNameOffItsProduct(t *testing.T) {
	var vocabulary magicWords
	err := readData("data/magic_words.json", &vocabulary)
	if err != nil {
		t.Fatal(err)
	}
	for product, want := range map[string]string{
		"Secret Lair Drop A Box of Rocks":                                            "a box of rocks",
		"Secret Lair Drop Secret Lair x Creepshow Foil":                              "creepshow",
		"Secret Lair Drop Showcase Neon Dynasty Neon Ink Foil":                       "showcase neon dynasty",
		"Secret Lair Drop Dan Frazier Is Back Again The Allied Talismans Etched":     "dan frazier is back again the allied talismans",
		"Secret Lair Commander Deck Raining Cats and Dogs":                           "raining cats and dogs",
		"Secret Lair Bundle Spookydrop 2023 Fill My Cauldron with Almost Everything": "",
		"Dominaria Draft Booster Box":                                                "",
	} {
		got := vocabulary.dropName(product)
		if got != want {
			t.Errorf("dropName(%q) = %q, want %q", product, got, want)
		}
	}
}

// A drop's name counts as said in its own wording where the product selling
// the card words it otherwise (DropAliases), and in the product's.
func TestMagicReadsADropNameItsProductWordsOtherwise(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2022 MTG SLD Warhammer 40,000: Orks Foil Skysovereign, Consul Flagship #1029 PSA 10"),
			Matched, 450602, "Foil", ""},
		{titled("2020 MTG SLD Theros Stargazing Volume II Foil Kruphix, God of Horizons #73 PSA 10"),
			Matched, 209385, "Foil", ""},
		{titled("2020 MTG SLD Theros Stargazing Vol. II Foil Kruphix, God of Horizons #73 PSA 10"),
			Matched, 209385, "Foil", ""},
	})
}

// A drop's name is said only beside "Foil", and names the product that sells
// that foil: "Foil" on a card sold etched and nonfoil, or nonfoil only, names
// no printing, and "Non-Foil" leaves the drop's name unexplained. An etched
// foil is a product of its own, which "Foil Etched" names.
func TestMagicReadsADropNameOnlyBesideItsFoil(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2022 MTG SLD Dan Frazier Is Back Again Foil Talisman Of Progress #1052 CGC 10"),
			Ambiguous, 283293, "", ReasonPrinting},
		{titled("2022 MTG SLD Dan Frazier Is Back Again Foil Etched Talisman Of Progress #1052 CGC 10"),
			Matched, 283294, "Foil", ""},
		{titled("2020 MTG SLD Full Sleeves The Tattoo Pack Foil Eternal Witness #43 CGC 10"),
			Ambiguous, 214888, "", ReasonPrinting},
		{titled("2026 MTG SLD Masters Of The Universe Non-Foil Borderless Bone Throne #2792 CGC 10 PRISTINE"),
			Ambiguous, 715976, "", ReasonUnexplained},
		{titled("2025 MTG SLD Iron Maiden Borderless Foil Lethal Scheme #2187 PSA 10"),
			Matched, 656596, "Foil", ""},
	})
}

// "Chocobo Mythic Track Foil" names the Final Fantasy track foil, which is
// sold foil only; a card without that foil is not named by it.
func TestMagicReadsTheChocoboTrackFoil(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2025 MTG Final Fantasy Chocobo Mythic Track Foil Vivi Ornitier #0570 CGC 10 PRISTINE"),
			Matched, 656848, "Foil", ""},
		{Row{Title: "2025 MTG Commander Final Fantasy Chocobo Mythic Track Foil Snapcaster Mage CGC 10 PRISTINE",
			Number: "0469"}, Matched, 656787, "Foil", ""},
		{titled("2025 MTG Final Fantasy Chocobo Mythic Track Foil Bartz And Boko #469 CGC 10"),
			Ambiguous, 0, "", ReasonVariant},
	})
}

// "Promo" describes a card the catalog marks with a promotional tag
// (PromoTags) though its set is no promo set: every bundle promotion, the
// Commander bundle's Paradise Chocobo (named by its flavour name), Kaldheim's
// basic lands and Modern Horizons 3's Ral among them. "Promo" on a card with
// no such tag is still not explained, and it settles nothing between a
// bundle card and the card's other copies: Piper of the Swarm and Ral, also
// sold as prerelease and promo pack copies, stay unmatched without a number.
func TestMagicReadsPromoOnABundleCard(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2021 MTG Kaldheim Promo Foil Plains CGC 10"), Matched, 230464, "Foil", ""},
		{titled("2024 MTG Modern Horizons 3 Promo Foil Ral Monsoon Mage #445 CGC 10"), Matched, 552360, "Foil", ""},
		{titled("2019 MTG Throne of Eldraine Promo Foil Piper of the Swarm CGC 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2019 MTG Promo Foil Piper of the Swarm CGC 10"), Rejected, 0, "", ReasonNoSetOverlap},
		{titled("2024 MTG Modern Horizons 3 Promo Foil Ral, Monsoon Mage CGC 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2025 Magic The Gathering MTG Promo Commander Final Fantasy Foil Paradise Chocobo #0483 CGC 10"),
			Matched, 656844, "Foil", ""},
		{Row{Title: "2025 Magic The Gathering Promo Commander Final Fantasy Foil Paradise Chocobo CGC 10 PRISTINE",
			Number: "0483"}, Matched, 656844, "Foil", ""},
		{titled("2025 MTG Final Fantasy Promo Chocobo Mythic Track Foil Vivi Ornitier #0570 CGC 10"),
			Ambiguous, 656848, "", ReasonUnexplained},
	})
}

// A promo tag that is no promo type of matcher/magic, and a drop printing
// that is none of the printings the words name, are errors.
func TestMagicWordsNameOnlyKnownPromoTagsAndPrintings(t *testing.T) {
	var vocabulary magicWords
	err := readData("data/magic_words.json", &vocabulary)
	if err != nil {
		t.Fatal(err)
	}
	misspelt := vocabulary
	misspelt.PromoTags = []string{"bundel"}
	err = checkTags(&misspelt)
	if err == nil {
		t.Error("checkTags took the misspelt promo tag \"bundel\"")
	}
	misspelt = vocabulary
	misspelt.DropPrinting = "Foiled"
	err = checkTags(&misspelt)
	if err == nil {
		t.Error("checkTags took the drop printing \"Foiled\"")
	}
}
