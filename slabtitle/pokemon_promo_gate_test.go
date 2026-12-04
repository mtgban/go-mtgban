package slabtitle

import (
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// The titles below are real Fanatics Collect titles that pokemon-6 matched
// to a promo, because a promo's title skipped the unexplained-word gate.

func TestPokemonLeavesAPromoWithWordsItCannotExplain(t *testing.T) {
	// Each carries a word that names another copy, or a copy the catalog
	// does not say this card is: a Pokemon Center copy, an unstamped or an
	// error copy, a world championships copy, and an expansion's name with no
	// box after it beside a number that names no promo set on its own.
	p := pokemon(t)
	for _, title := range []string{
		"2020 Pokemon Sword & Shield Promo Center Canada Holo Special Delivery Pikachu #74 PSA 10 GEM",
		"2004 Pokemon Black Star Promo World Championships Unstamped Tropical Wind #26 CGC 8 NM-MT",
		"2000 Pokemon Wizards of the Coast Black Star Promos Pokemon the Movie Incorrect Illustrator Moltres #21 PSA 9",
		"2024 Pokemon Scarlet & Violet Promo World Championships Pikachu #190 CGC 10 GEM MINT",
		"2023 Pokemon Scarlet & Violet Promo Obsidian Flames Eevee #43 CGC 10 GEM MINT",
	} {
		got := p.Match(row(title))
		if got.Status != Ambiguous || got.Reason != ReasonUnexplained {
			t.Errorf("%q: got %s %s %d, want ambiguous %s", title, got.Status, got.Reason, got.ProductID, ReasonUnexplained)
		}
	}
}

func TestPokemonExplainsAPromosPackageAndWordings(t *testing.T) {
	// A promo's title may name the package it came in (PromoPackaging), the
	// name that package is sold under or the set it was sold for, right
	// before it (PromoBoxNames), and the words its own promo set is known by
	// (PromoSetWordings).
	expectMatches(t, pokemon(t), []matchedAs{
		{"2026 Pokemon Mega Promo First Partner Illustration S3 Full Art Fuecoco #62 CGC 9 MINT", 709976, finishHolofoil},
		{"2026 Pokemon Mega Evolution Promo Mega Moonlit Tin Mega Clefable Ex #72 CGC 10 PRISTINE", 696607, finishHolofoil},
		{"2016 Pokemon XY Promo Red & Blue Collection Full Art Pikachu EX #XY124 CGC 3.5 VG+", 123436, finishHolofoil},
		{"2022 Pokemon Sword & Shield Promo Ultra Premium Coll. Alt Art Charizard V #SWSH260 PSA 10 GEM", 285384, finishHolofoil},
		{"2016 Pokemon XY Black Star Promo Battle Heart Tins Pikachu EX #XY174 PSA 10 GEM MINT", 123454, finishHolofoil},
		{"2010 Pokemon Heartgold and Soulsilver Black Star Promo Triumphant 3 Pack Blister Holo Porygon #HGSS22 PSA 8", 88313, finishHolofoil},
		{"2025 Pokemon Mega Promo Mega Gengar ex Mega Battle Deck Full Art Haunter #27 PSA 8 NM-MT", 659232, finishHolofoil},
		{"2020 Pokemon Sword & Shield Promo Champion's Path ETB Full Art Charizard V #SWSH050 CGC 9 MINT", 223754, finishHolofoil},
		{"2013 Pokemon Black & White Promo Team Plasma Box Full Art Darkrai #BW73 CGC 9 MINT", 84703, finishHolofoil},
		{"1999 Pokemon Movie Black Star Promo Electabuzz #2 PSA 10 GEM MINT", 85107, finishNormal},
		{"2023 Pokemon Scarlet & Violet Promo Van Gogh Full Art Pikachu With Grey Felt Hat #85 PSA 9 MINT", 518861, finishNormal},
	})
}

func TestPokemonExplainsPromoWordsOnlyInAPromosTitle(t *testing.T) {
	// A package's words describe a promo; on a set card they may name a
	// copy sold apart, and stay unexplained.
	got := pokemon(t).Match(row("2002 Pokemon Legendary Collection Battle Heart Tin Reverse Holo Slowpoke #93 PSA 9 MINT"))
	if got.Status != Ambiguous || got.Reason != ReasonUnexplained {
		t.Errorf("got %s %s %d, want ambiguous %s", got.Status, got.Reason, got.ProductID, ReasonUnexplained)
	}
}

func TestPokemonKeepsAPromoFromWordsThatNameACopySoldApart(t *testing.T) {
	// Each promo number is sold again as another product the words name: a
	// Battle Academy deck's stamped copy, a General Mills box's copy, a
	// Prize Pack Series copy, a World Championship Deck's copy. The first
	// two General Mills titles and the Battle Academy Eevees matched the
	// plain promo in pokemon-7.
	p := pokemon(t)
	for title, wrong := range map[string]int64{
		"2022 Pokemon Sword & Shield Black Star Promo Battle Academy Eevee V #SWSH065 PSA 8 NM-MT":              220317,
		"2022 Pokemon Sword & Shield Promo Battle Academy Deck Eevee V #SWSH065 CGC 9 MINT":                     220317,
		"2020 Pokemon Sun & Moon Black Star Promo Battle Academy Flareon #SM186 PSA 10 GEM MINT":                189759,
		"2022 Pokemon Sword & Shield Black Star Promo Battle Academy Galarian Obstagoon #SWSH193 PSA 10 GEM":    268708,
		"2021 Pokemon Sword & Shield Promo General Mills 25th Anniversary Holo Pikachu #SWSH039 CGC 8.5":        220268,
		"2021 Pokemon Sword & Shield Black Star Promo General Mills Pikachu #SWSH039 CGC 9 MINT":                220268,
		"2017 Pokemon SM Black Star Promo General Mills Box Pikachu #SM04 PSA 10":                               147224,
		"2022 Pokemon Sword & Shield Promo Series 2 Flareon V #SWSH149 PSA 10 GEM MINT":                         247295,
		"2022 Pokemon Sword & Shield Promo S1 Flareon V #SWSH149 PSA 10 GEM MINT":                               247295,
		"2017 Pokemon SM Black Star Promo Deck Tapu Koko #SM30 PSA 10":                                          131733,
		"2017 Pokemon SM Black Star Promo Tapu Koko GX Box #SM30 PSA 10":                                        131733,
		"2016 Pokemon SM Black Star Promo Detective Pikachu Bulbasaur #SM198 PSA 10":                            188320,
		"2000 Pokemon Black Star Promo Pokemon League Eevee #11 BGS 9":                                          618732,
		"2000 Pokemon Black Star Promo Pokemon League Eevee #11 CGC 8":                                          618732,
		"2021 Pokemon Sword & Shield Black Star Promo General Mills 25th Anniversary Holo Pikachu #SWSH039 CGC": 220268,
	} {
		got := p.Match(row(title))
		if got.Status == Matched {
			t.Errorf("%q: matched %d %q (%d is a wrong card for it)", title, got.ProductID, got.Printing, wrong)
		}
	}
}

func TestPokemonDoesNotLetAFinishChooseACopy(t *testing.T) {
	// The plain Wizards Eevee #11 (85074) is sold Holofoil only and its JR
	// East Stamp Rally copy (618732) Normal only. A title naming neither the
	// stamp rally nor "Holo" leaves both copies undecided; one that says "Holo"
	// is the plain card, as the stamped copy is printed no such way.
	p := pokemon(t)
	got := p.Match(row("2000 Pokemon Black Star Promo Pokemon League Eevee #11 BGS 9"))
	both := []int64{85074, 618732}
	if got.Status != Ambiguous || got.Reason != ReasonSeveralCards || !slices.Equal(got.Candidates, both) {
		t.Errorf("no finish named: got %s %s %v, want ambiguous several_cards [85074 618732]", got.Status, got.Reason,
			got.Candidates)
	}
	expectMatches(t, p, []matchedAs{{"2000 Pokemon Black Star Promo Holo Eevee #11 PSA 9 MINT", 85074, finishHolofoil}})
}

func TestPokemonRejectsAPromoSetWordingForNoPromoSet(t *testing.T) {
	known := map[string]bool{"wotc promo": true}
	err := checkSetWordings(map[string][]string{"wotc promo": {"movie"}}, known)
	if err != nil {
		t.Errorf("a known set: %v", err)
	}
	err = checkSetWordings(map[string][]string{"wotc promos": {"movie"}}, known)
	if err == nil {
		t.Error("a misspelled set: no error")
	}
}

func TestPokemonReadsAnEraExpansionBeforeAPromoBox(t *testing.T) {
	// ME07: Flowing Fists has no base run in the catalog, so it is no
	// expansion name explained anywhere; before a box it is the expansion
	// the Mega Evolution box was sold for, and alone it is unexplained.
	p := pokemon(t)
	expectMatches(t, p, []matchedAs{
		{"2026 Pokemon Mega Evolution Promo Flowing Fists Elite Trainer Box Alakazam #9 PSA 10 GEM MINT", 656259, finishHolofoil},
	})
	got := p.Match(row("2026 Pokemon Mega Evolution Promo Flowing Fists Alakazam #9 PSA 10 GEM MINT"))
	if got.Status != Ambiguous || got.Reason != ReasonUnexplained {
		t.Errorf("got %s %s %d, want ambiguous %s", got.Status, got.Reason, got.ProductID, ReasonUnexplained)
	}
}

func TestPokemonReadsNintendosTinAndTargetCopies(t *testing.T) {
	// Nintendo's #16-19 are each sold as an EX Deck Tin holo and a Target
	// non-holo, and no plain card: the copy the title names is the card, and
	// a title naming neither is refused whatever printing it says.
	p := pokemon(t)
	expectMatches(t, p, []matchedAs{
		{"2004 Pokemon Nintendo Black Star Promo EX Deck Tin Mudkip #18 PSA 9 MINT", 87609, finishHolofoil},
		{"2004 Pokemon Nintendo Black Star Promo Target Treecko #16 PSA 9 MINT", 153316, finishNormal},
		// The set's own word, beside copies in the same set.
		{"2004 Pokemon Black Star Promo Nintendo EX Deck Tin Holo Torchic #17 PSA 9 MINT", 89953, finishHolofoil},
	})
	for _, title := range []string{
		"2004 Pokemon Nintendo Black Star Promo Holo Treecko #16 PSA 9 MINT",
		"2004 Pokemon Nintendo Black Star Promo Tin Holo Torchic #17 PSA 9 MINT",
	} {
		got := p.Match(row(title))
		if got.Status == Matched {
			t.Errorf("%q: matched %d %q, names neither copy", title, got.ProductID, got.Printing)
		}
	}
}

func TestPokemonReadsATinselHoloOnlyWhereTheTitleSaysTinsel(t *testing.T) {
	// Keldeo #BW60 is sold Normal (96885) and as a tinsel holo (86435), its
	// only foil product: "Holo" alone does not name the tinsel holo.
	p := pokemon(t)
	expectMatches(t, p, []matchedAs{
		{"2012 Pokemon Black & White Black Star Promo Tinsel Holo Keldeo #BW60 PSA 10 GEM MINT", 86435, finishHolofoil},
	})
	got := p.Match(row("2012 Pokemon Black & White Black Star Promo Holo Keldeo #BW60 PSA 10 GEM MINT"))
	if got.Status == Matched {
		t.Errorf("matched %d %q for a title that does not say tinsel", got.ProductID, got.Printing)
	}
}

func TestPokemonReadsTheNewYorkPokemonCenterCopy(t *testing.T) {
	// Wizards' Rapidash #51 is sold plain (88575) and as the Pokemon Center
	// NY copy (244347): the New York words name the copy, and a title
	// without them is the plain card. Lucky Stadium #41, the opening's own
	// promo, is sold once, and the same words describe it.
	expectMatches(t, pokemon(t), []matchedAs{
		{"2001 Pokemon Black Star Promo Pokemon Center NY Rapidash #51 PSA 9 MINT", 244347, finishNormal},
		{"2001 Pokemon Black Star Promo New York Center Rapidash #51 PSA 9 MINT", 244347, finishNormal},
		{"2002 Pokemon Black Star Promo Center New York Ho-Oh #52 CGC 10 GEM MINT", 244348, finishNormal},
		{"2001 Pokemon Black Star Promo Rapidash #51 PSA 9 MINT", 88575, finishNormal},
		{"2001 Pokemon New York Center Black Star Promo #41 Lucky Stadium - PSA GEM MT 10", 86894, finishNormal},
	})
}

func TestPokemonLetsNoPrintingChooseATypeTheTitleDoesNotName(t *testing.T) {
	// A synthetic catalog: the chosen card is a copy of types A and B, the
	// other product of A alone. A title naming A names nothing between them;
	// only a word for B does.
	p := &Pokemon{
		variants: map[string][]string{"typea": {"alpha"}, "typeb": {"beta"}},
		traits:   map[string][]string{},
	}
	chosen := &pokemonCard{card: &matcher.Card{PromoTypes: []string{"typea", "typeb"}}, product: 1}
	other := &pokemonCard{card: &matcher.Card{PromoTypes: []string{"typea"}}, product: 2}
	cards := []*pokemonCard{chosen, other}
	if !p.finishChoseCopy(cards, chosen, "alpha pikachu") {
		t.Error("a title naming only the shared type chose the copy")
	}
	if p.finishChoseCopy(cards, chosen, "beta pikachu") {
		t.Error("a title naming the type the other product lacks was refused")
	}
	if p.finishChoseCopy(cards, other, "pikachu") {
		t.Error("the product carrying fewer types was refused")
	}
}

func TestPokemonReadsTheNewYorkWordsOfTheOpeningsOwnPromos(t *testing.T) {
	// Lucky Stadium #41 and Pokemon Center #40 were handed out at the New
	// York Pokemon Center's opening and are sold once: every New York
	// wording describes them. On Rapidash #51 and Ho-Oh #52, sold plain and
	// as the Pokemon Center NY copy, the same words name only the copy.
	p := pokemon(t)
	expectMatches(t, p, []matchedAs{
		{"2001 Pokemon Black Star Promo Ny Pokemon Center Opening Lucky Stadium #41 PSA 10", 86894, finishNormal},
		{"2001 Pokemon Black Star Promo Pokemon Center NY Lucky Stadium #41 PSA 10", 86894, finishNormal},
		{"2001 Pokemon Black Star Promo Pokemon Center New York Pokemon Center #40 PSA 10", 88213, finishNormal},
	})
	plain := map[string]int64{"rapidash": 88575, "ho oh": 86120}
	checked := 0
	for _, number := range []string{"51", "52"} {
		for _, candidate := range p.byNumber[number] {
			if candidate.product != plain[candidate.name] {
				continue
			}
			for _, wording := range p.setWordings["wotc promo"] {
				if !slices.ContainsFunc(p.variants["pokemoncenterny"], func(word string) bool { return hasPhrase(wording, word) }) {
					continue
				}
				checked++
				body := "wotc promo " + wording + " " + candidate.name
				if len(p.unexplained(body, body, candidate)) == 0 {
					t.Errorf("%q explained on the plain %s #%s", wording, candidate.name, number)
				}
			}
		}
	}
	if checked < 2*len(p.variants["pokemoncenterny"]) {
		t.Errorf("checked %d wordings on the plain cards, want every New York wording on both", checked)
	}
}
