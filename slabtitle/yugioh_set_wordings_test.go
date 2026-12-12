package slabtitle

import (
	"testing"
)

// The houses name a set in words of their own: "Tin of the Pharoah's Gods",
// "25th Anniversary Tin", "BoL Armageddon", "Streets Battle City", "DSOD",
// "Collector Tins", "Starter Deck" for any of the starter decks. set_words
// spells a set's own name so, set_families a wording naming every set whose
// catalog name holds a phrase (the number says which), and code_words a
// wording naming the cards whose number opens with its letters, filed in a
// set of another name (Nike's in Miscellaneous Promotional Cards).
func TestYuGiOhReadsTheHousesSetWordings(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2022 Yu-Gi-Oh Tin of the Pharoah's Gods 1st Edition Red-Eyes Dark Dragoon #MP22EN264", Matched, 285226, "1st Edition", ""},
		{"2022 Yu-Gi-Oh Tin of the Pharoah's Gods 1st Edition Prism Secret Rare Zs Ascended Sage #MP22EN059", Matched, 284979, "1st Edition", ""},
		{"2023 Yu-Gi-Oh! 25th Anniversary Tin Limited Edition Dark Magician #TN23-EN001 CGC 7 NRMT", Matched, 514571, "Limited", ""},
		{"2023 Yu-Gi-Oh! 25th Anniversary Tin Red Eyes Black Dragon #TN23-EN003 CGC 7.5 NRMT+", Matched, 514576, "Limited", ""},
		{"2024 25th Anniv. Tin: Mirrors Tyrant Red Dragon Archfiend #MP24-EN043", Matched, 579519, "1st Edition", ""},
		{"2020 Yu-Gi-Oh! BoL Armageddon 1st Ed Secret Rare Fossil Warrior Skull Bone #BLAR-EN008 CGC 9", Matched, 217951, "1st Edition", ""},
		{"2023 Yu-Gi-Oh! Streets Battle City 1st Edition Secret Rare Dark Magician #SBC1-ENG01 CGC 10 GEM", Matched, 512387, "1st Edition", ""},
		{"2023 Yu-Gi-Oh! SD: Streets Of Battle City 1st Edition Secret Rare Exchange #SBC1-ENI16 CGC 8.5", Matched, 512459, "1st Edition", ""},
		{"2017 Yu-Gi-Oh! DSOD: Gold Edition Limited Edition Krystal Dragon #MVP1-ENGV2 CGC 8.5 NM-MT+", Matched, 126638, "Limited", ""},
		{"2017 Yu-Gi-Oh! DSOD Limited Edition Blue-Eyes White Dragon #MVP1-ENGV4 CGC 9 MINT", Matched, 126640, "Limited", ""},
		{"2020 Yu-Gi-Oh! DSOD Movie Pack 1st Ed Secret Rare Dark Magician Girl #MVP1-ENS56 PSA 9 MINT", Matched, 207867, "1st Edition", ""},
		{"2004 Yu-Gi-Oh! Master Collection Vol.1 Limited Edition Dark Necrofear #MC1-EN005 CGC 8 NM-MT", Matched, 25378, "Limited", ""},
		{"2012 Yu-Gi-Oh! Gold Haunted Mine Ghost Rare Blue-Eyes White Dragon #GLD5-EN001 PSA 10 GEM MINT", Matched, 59728, "Limited", ""},
		{"2019 Yu-Gi-Oh! Speed Duel Tournament 1 Dark Magician Girl #STP1-EN002 PSA 10 GEM MINT", Matched, 188972, "Unlimited", ""},
		{"2025 Yu-Gi-Oh! eFootball Collaboration Limited Edition Rescue Rabbit #EFC1-EN001 CGC 9 MINT", Matched, 656252, "Limited", ""},
		{"2007 Yu-Gi-Oh Dark Revelation 4 D.D. Assailant Scr #DR04-EN244", Matched, 80864, "Unlimited", ""},
		{"2010 Yu-Gi-Oh Turbo Pack 2 Foolish Burial #TU02-EN004", Matched, 66693, "Unlimited", ""},
		{"2004 Yu-Gi-Oh Dark Beginnings 1 the Masked Beast #DB1EN214", Matched, 23750, "Unlimited", ""},
		{"2007 Yu-Gi-Oh! Duelist Pack Zane Truesdale 1st Edition Cyberdark Dragon #DP04EN014", Matched, 26512, "1st Edition", ""},
		// Wordings naming a family of sets: the number says which.
		{"2002 Yu-Gi-Oh Collector Tins Lord of D #BPT004", Matched, 22797, "Limited", ""},
		{"2003 Yu-Gi-Oh! Collector Tins Blue-Eyes White Dragon #BPT-009", Matched, 22802, "Unlimited", ""},
		{"2005 Yu-Gi-Oh Collector Tins Panther Warrior #CT2EN006", Matched, 24516, "Limited", ""},
		{"2006 Yu-Gi-Oh Collector Tins Raviel, Lord of Phantasms #CT03EN003", Matched, 26454, "Limited", ""},
		{"2017 Yu-Gi-Oh Mega Tin Promo Blue-Eyes White Dragon #CT14-EN002", Matched, 141273, "Limited", ""},
		{"2017 Yu-Gi-Oh Mega Tin Promos Dark Magician #CT14EN001", Matched, 141268, "Limited", ""},
		{"2002 Yu-Gi-Oh! Starter Deck 1st Edition Dark Magician #SDY-006 PSA 10", Matched, 22612, "1st Edition", ""},
		{"2010 Yu-Gi-Oh Legendary Collection Limited Edition Ultra Rare Obelisk the Tormentor #LC01EN001", Matched, 79079, "Limited", ""},
		// Wordings naming the cards of a number's letters.
		{"2025 Yu Gi Oh Promo Nike Collaboration Red Eyes Black Dragon #NKC1-EN002 PSA 10", Matched, 682794, "Limited", ""},
		{"2019 Yu-Gi-Oh! Legacy Duelist Link Evo Progleo #LOD2-EN001 PSA 10 GEM MINT", Matched, 197569, "Unlimited", ""},
		{"2004 Yu-Gi-Oh! Promo Capsule Monster Coliseum Super Rare Abyss Soldier #CMCEN001 PSA 5", Matched, 23409, "Limited", ""},
		// A product sold in two editions the title does not name.
		{"2002 Yu-Gi-Oh! Starter Deck Dark Magician #SDY-006 PSA 9", Ambiguous, 0, "", ReasonPrinting},
		// Words beside the set's that name nothing: the tin's wave.
		{"2006 Yu Gi Oh Collectible Tins Wave 1 Elemental Hero Neos #CT03-EN001", Ambiguous, 0, "", ReasonUnexplained},
		// Two rarities at the number, the title naming neither.
		{"2008 Yu-Gi-Oh Starter Deck 5d's 1st Edition Junk Warrior #5DS1-EN041", Ambiguous, 0, "", ReasonSeveralCards},
	})
}

// "Reprint" names the print of a reprint set (a name holding a
// reprint_floors phrase) where the title's year is no earlier than that
// set's floor and release: the Legendary Collection Kaiba of 2025 over the
// one of 2018, the 25th Anniversary Pharaoh's Servant over the worldwide one.
// It names no other print: the worldwide LOB-EN Red-Eyes the title's name
// spells, a reprint set the title's year comes before.
func TestYuGiOhReadsReprintAsTheReprintSet(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2025 Yu-Gi-Oh! LCKC Reprint Mega Pack Secret Rare Delinquent Duo #LCKC-EN101 CGC 9 MINT", Matched, 658927, "Unlimited", ""},
		{"2025 Yu-Gi-Oh! LCKC Reprint Mega Pack Blue-Eyes Ultimate Dragon #LCKC-EN057 CGC 10 GEM MINT", Matched, 658906, "Unlimited", ""},
		{"2024 Yu-Gi-Oh! Legendary Decks II Reprint Ultra Rare Black Stone Of Legend #LDK2-ENJ05 CGC 8.5", Matched, 543038, "Unlimited", ""},
		{"2023 Yu-Gi-Oh Pharaoh's Servant Reprint Ultra Rare Thousand Eyes Restrict #PSVEN084", Matched, 486769, "Unlimited", ""},
		{"2023 Yu-Gi-Oh! Pharaoh's Servant Reprint Secret Rare Jinzo #PSV-EN000 CGC 7.5 NRMT+", Matched, 486603, "Unlimited", ""},
		{"2023 Yu-Gi-Oh! Metal Raiders Reprint Ultra Rare Summoned Skull #MRD-EN003 CGC 7.5 NRMT+", Matched, 486240, "Unlimited", ""},
		{"2023 Yu-Gi-Oh! Spell Ruler Reprint Secret Rare Blue-Eyes Toon Dragon #SRL-EN000 CGC 8 NM-MT", Matched, 486495, "Unlimited", ""},
		// The worldwide copy is no reprint set's, whatever the year.
		{"2023 Yu-Gi-Oh! LOB Reprint Ultra Rare Red Eyes B Dragon #LOB-EN070 CGC 7 NRMT", Ambiguous, 0, "", ReasonUnexplained},
		{"2017 Yu-Gi-Oh! LOB Reprint Ultra Rare Left Leg Of The Forbidden One #LOB-121 CGC 8.5 NM-MT+", Ambiguous, 0, "", ReasonUnexplained},
		// A year before the reprint set's is the earlier print, which
		// "Reprint" does not explain.
		{"2018 Yu-Gi-Oh! LCKC Reprint Mega Pack Secret Rare Delinquent Duo #LCKC-EN101 CGC 9 MINT", Ambiguous, 0, "", ReasonUnexplained},
		{"2020 Yu-Gi-Oh! Pharaoh's Servant Reprint Secret Rare Jinzo #PSV-EN000 CGC 7.5 NRMT+", Ambiguous, 0, "", ReasonUnexplained},
		// Without the word, the year alone does not tell an untrusted date's
		// twins apart.
		{"2025 Yu-Gi-Oh! LCKC Mega Pack Secret Rare Delinquent Duo #LCKC-EN101 CGC 9 MINT", Ambiguous, 0, "", ReasonYear},
		{"2023 Yu-Gi-Oh! Pharaoh's Servant Secret Rare Jinzo #PSV-EN000 CGC 7.5 NRMT+", Ambiguous, 0, "", ReasonYear},
	})
}

// A wording naming a family of sets ("Collector Tins"), or a dated set's
// name without its year ("Collectors Tin"), names the set the number says
// only where the title's year fits it: no earlier than its release and at
// most a year after. A title with no year is read by its number, as any set
// a title names without a year is.
func TestYuGiOhHoldsAFamilysSetToTheYear(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2003 Yu-Gi-Oh! Collector Tins Blue-Eyes White Dragon #BPT-009 PSA 9", Matched, 22802, "Unlimited", ""},
		{"2004 Yu-Gi-Oh! Collector Tins Blue-Eyes White Dragon #BPT-009 PSA 9", Matched, 22802, "Unlimited", ""},
		{"Yu-Gi-Oh! Collector Tins Blue-Eyes White Dragon #BPT-009 PSA 9", Matched, 22802, "Unlimited", ""},
		{"2005 Yu-Gi-Oh! Collector Tins Blue-Eyes White Dragon #BPT-009 PSA 9", Ambiguous, 0, "", ReasonYear},
		{"2010 Yu-Gi-Oh! Collector Tins Blue-Eyes White Dragon #BPT-009 PSA 9", Ambiguous, 0, "", ReasonYear},
		{"2002 Yu-Gi-Oh! Collector Tins Blue-Eyes White Dragon #BPT-009 PSA 9", Ambiguous, 0, "", ReasonYear},
		{"2005 Yu-Gi-Oh! Collectors Tin Blue-Eyes White Dragon #BPT-009 PSA 9", Ambiguous, 0, "", ReasonYear},
		{"2017 Yu-Gi-Oh Mega Tin Promo Blue-Eyes White Dragon #CT14-EN002", Matched, 141273, "Limited", ""},
		{"2020 Yu-Gi-Oh Mega Tin Promo Blue-Eyes White Dragon #CT14-EN002", Ambiguous, 0, "", ReasonYear},
	})
}

// "Re-Print" and "Reprinted" are read as "Reprint", under its guards: the
// worldwide LOB-EN Red-Eyes is still named by none of them.
func TestYuGiOhReadsTheSpellingsOfReprint(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2023 Yu-Gi-Oh! Pharaoh's Servant Re-Print Secret Rare Jinzo #PSV-EN000 CGC 7.5 NRMT+", Matched, 486603, "Unlimited", ""},
		{"2023 Yu-Gi-Oh! Pharaoh's Servant Reprinted Secret Rare Jinzo #PSV-EN000 CGC 7.5 NRMT+", Matched, 486603, "Unlimited", ""},
		{"2025 Yu-Gi-Oh! LCKC Re-Print Mega Pack Secret Rare Delinquent Duo #LCKC-EN101 CGC 9 MINT", Matched, 658927, "Unlimited", ""},
		{"2023 Yu-Gi-Oh! LOB Re-Print Ultra Rare Red Eyes B Dragon #LOB-EN070 CGC 7 NRMT", Ambiguous, 0, "", ReasonUnexplained},
		{"2023 Yu-Gi-Oh! LOB Reprinted Ultra Rare Red Eyes B Dragon #LOB-EN070 CGC 7 NRMT", Ambiguous, 0, "", ReasonUnexplained},
		{"2020 Yu-Gi-Oh! Pharaoh's Servant Re-Print Secret Rare Jinzo #PSV-EN000 CGC 7.5 NRMT+", Ambiguous, 0, "", ReasonUnexplained},
	})
}

// Data naming a set, a family or a number's letters the catalog lacks is
// reported, and the letters are not read.
func TestYuGiOhSetWordingsAreTheCatalogs(t *testing.T) {
	y := yuGiOh(t)
	var vocabulary yugiohWords
	err := readData("data/yugioh_words.json", &vocabulary)
	if err != nil {
		t.Fatal(err)
	}
	_, problems := y.setWordingProblems(vocabulary)
	if len(problems) != 0 {
		t.Fatalf("the data's own wordings: %q", problems)
	}
	for name, bad := range map[string]yugiohWords{
		"set":    {SetWords: map[string][]string{"NOSET": {"no set"}}},
		"family": {SetFamilies: []yugiohSetFamily{{Names: []string{"no such family"}, Words: []string{"nsf"}}}},
		"code":   {CodeWords: map[string][]string{"ZZZQ": {"no code"}}},
	} {
		unread, problems := y.setWordingProblems(bad)
		if len(problems) != 1 || len(unread) != len(bad.CodeWords) {
			t.Errorf("a %s the catalog lacks: problems %q, unread %q", name, problems, unread)
		}
	}
}

// The pinned datastore bears out every promo set and set wording: one that
// no longer does fails here, before a run reads its titles without it.
func TestThePinnedCatalogBearsOutEveryYuGiOhWording(t *testing.T) {
	problems := yuGiOh(t).CatalogProblems()
	if len(problems) != 0 {
		t.Errorf("catalog problems: %q", problems)
	}
}
