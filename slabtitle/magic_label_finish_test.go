package slabtitle

import (
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// A Fanatics title of a numbered card's CGC slab that states no finish names
// the regular card of a product sold foil and nonfoil (SPECIFICATIONS.md
// says what was measured of the labels and titles).
func TestMagicReadsACGCFanaticsTitleNamingNoFinishAsTheRegularCard(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2023 Magic The Gathering MTG Commander Masters Bribery #0077 CGC 10 GEM MINT"), Matched, 504562, "Normal", ""},
		{titled("2019 Magic The Gathering MTG Modern Horizons Genesis #166 CGC 10 PRISTINE"), Matched, 190982, "Normal", ""},
		{Row{Kind: "lot", Source: "fanatics", Title: "2019 Magic The Gathering MTG Modern Horizons Genesis #166 CGC 10",
			Grader: "CGC", Grade: 10}, Matched, 190982, "Normal", ""},
		// A promo pack card is sold foil and nonfoil too.
		{titled("2020 Magic The Gathering MTG Zendikar Rising Promos Angel Of Destiny #2p CGC 10 GEM MINT"),
			Matched, 223890, "Normal", ""},
		// The title that says "Foil" still names the foil.
		{titled("2023 Magic The Gathering MTG Commander Masters Foil Bribery #0077 CGC 10 GEM MINT"), Matched, 504562, "Foil", ""},
		{titled("2023 Magic The Gathering MTG Commander Masters Non-Foil Bribery #0077 CGC 10 GEM MINT"),
			Matched, 504562, "Normal", ""},
	})
}

// The rule reaches no further than the evidence: a PSA or BGS slab, another
// house's title (the house as the rows name it, in lower case) and a title
// with no grader are left as before.
func TestMagicReadsNoFinishOnlyFromACGCFanaticsTitle(t *testing.T) {
	housed := func(source string) Row {
		row := titled("2023 Magic The Gathering MTG Commander Masters Bribery #0077 CGC 10 GEM MINT")
		row.Source = source
		return row
	}
	checkMagic(t, magic(t), []magicCase{
		{titled("2023 Magic The Gathering MTG Commander Masters Bribery #0077 PSA 10 GEM MINT"), Ambiguous, 504562, "", ReasonPrinting},
		{titled("2023 Magic The Gathering MTG Commander Masters Bribery #0077 BGS 9.5 GEM MINT"), Ambiguous, 504562, "", ReasonPrinting},
		{housed("goldin"), Ambiguous, 504562, "", ReasonPrinting},
		{housed("alt"), Ambiguous, 504562, "", ReasonPrinting},
		{housed("Fanatics"), Ambiguous, 504562, "", ReasonPrinting},
		{titled("2023 Magic The Gathering MTG Commander Masters Bribery #0077 10 GEM MINT"), Rejected, 0, "", ReasonNotGraded},
		{titled("2026 MTG SLD Masters Of The Universe Sol Ring #2783 PSA 10 GEM MINT"), Ambiguous, 715813, "", ReasonUnexplained},
	})
}

// A finish or treatment word the matcher does not read is no silence: the
// title is left as before, whatever else it says.
func TestMagicReadsNoUnreadFinishWordAsSilence(t *testing.T) {
	m := magic(t)
	for _, word := range []string{"Galaxy", "Surge", "Rainbow", "Confetti", "Gilded", "Raised", "Halo",
		"Step-and-Compleat", "Neon Ink", "Serialized", "Textured", "Etched", "Oil Slick", "Foils", "First Place",
		"Embossed", "Invisible Ink", "Fracture", "Mana Foil", "Dragonscale", "Dazzle", "Facet", "Cosmic", "Singularity",
		"Gleaming Gold", "Emerald", "Japan Showcase"} {
		title := "2023 Magic The Gathering MTG Commander Masters " + word + " Bribery #0077 CGC 10 GEM MINT"
		got := m.Match(titled(title))
		if got.Status == Matched {
			t.Errorf("%q: got matched %d %q, want it left unmatched", title, got.ProductID, got.Printing)
		}
		drop := "2026 MTG SLD Masters Of The Universe " + word + " Sol Ring #2783 CGC 10 GEM MINT"
		got = m.Match(titled(drop))
		if got.Status == Matched && got.Printing == "Normal" {
			t.Errorf("%q: got matched %d Normal, want no regular card", drop, got.ProductID)
		}
	}
	// The words of the catalog's foil-only treatments are finish words too,
	// though the matcher reads none of them: each takes the regular card away
	// from a title it would otherwise name.
	bribery := m.byName["bribery"][slices.IndexFunc(m.byName["bribery"],
		func(unit *magicProduct) bool { return unit.product == 504562 })]
	label := onLabel{finish: true}
	number := magicNumber{value: "77"}
	label.whole = magicWordsOf("2023 MTG Commander Masters Bribery #0077 CGC 10")
	if !m.regularOnLabel(bribery, reading{}, label, number) {
		t.Fatalf("%q: no regular card", label.whole)
	}
	for _, word := range []string{"First Place", "Embossed", "Invisible Ink", "Fracture", "Mana Foil", "Dragonscale",
		"Dazzle", "Facet", "Cosmic", "Singularity", "Gleaming Gold", "Emerald", "Japan Showcase"} {
		label.whole = magicWordsOf("2023 MTG Commander Masters " + word + " Bribery #0077 CGC 10")
		if m.regularOnLabel(bribery, reading{}, label, number) {
			t.Errorf("%q: read as the regular card", label.whole)
		}
	}
	// A finish word in the drop's own name ("Compleat Edition", whose foils
	// are step-and-compleat) is a finish word all the same.
	checkMagic(t, m, []magicCase{
		{titled("2021 MTG SLD Phyrexian Praetors Compleat Edition Elesh Norn Grand Cenobite #209 CGC 10 GEM MINT"),
			Ambiguous, 242368, "", ReasonUnexplained},
		{titled("2021 MTG SLD Phyrexian Praetors Elesh Norn Grand Cenobite #209 CGC 10 GEM MINT"),
			Matched, 242368, "Normal", ""},
	})
}

// A card sold in one printing is that printing, as before: a foil-only promo
// whose title leaves "Foil" out stays the foil, and silence names no foil-only
// card through its drop's name.
func TestMagicKeepsAFoilOnlyCardFoilWhenTheTitleIsSilent(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2019 Magic The Gathering MTG Judge Gift Cards 2019 Mox Opal CGC 9 MINT"), Matched, 188710, "Foil", ""},
		{titled("2005 Magic The Gathering MTG Friday Night Magic 2005 Rancor CGC 9 MINT"), Matched, 38143, "Foil", ""},
		{titled("2020 Magic The Gathering MTG Zendikar Rising Promos Angel Of Destiny #2s CGC 10 GEM MINT"),
			Matched, 223179, "Foil", ""},
		{titled("2023 Magic The Gathering Japanese Promo 30Th Anniversary Celebration Tokyo #0002 Shivan Dragon - CGC 7"),
			Matched, 515925, "Foil", ""},
		{titled("2026 Magic The Gathering MTG The Hobbit Borderless Gandalf Goblins' Bane #0278 CGC 9 MINT"),
			Matched, 707047, "Foil", ""},
		{titled("2026 Magic The Gathering MTG SLD The Hobbit Borderless Arcane Heist #2567 CGC 9 MINT"),
			Ambiguous, 711399, "", ReasonUnexplained},
	})
}

// A silent CGC title explains its Secret Lair drop's name as the drop's
// regular copy, where the product sells nonfoil: the Talisman sold etched and
// nonfoil is its nonfoil product, never the etched one.
func TestMagicReadsASilentDropTitleAsTheDropsRegularCopy(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2026 MTG SLD Masters Of The Universe Sol Ring #2783 CGC 10 GEM MINT"), Matched, 715813, "Normal", ""},
		{titled("2026 MTG SLD Masters Of The Universe Borderless Bone Throne #2792 CGC 10 PRISTINE"),
			Matched, 715976, "Normal", ""},
		{titled("2022 MTG SLD Dan Frazier Is Back Again Talisman Of Progress #1052 CGC 10"), Matched, 283293, "Normal", ""},
		// Another drop's name is still not the card's.
		{titled("2026 MTG SLD Life In Pelican Town Borderless Bone Throne #2792 CGC 10 PRISTINE"),
			Ambiguous, 715976, "", ReasonUnexplained},
	})
}

// Silence names the regular card only of a card whose collector number the
// row states, on the title or beside it, and that number names the product:
// a special foil is numbered apart from the regular card. A title with no
// number is read as before.
func TestMagicReadsSilenceOnlyOnANumberedCard(t *testing.T) {
	stated := func(title, number string) Row {
		row := titled(title)
		row.Number = number
		return row
	}
	checkMagic(t, magic(t), []magicCase{
		{titled("2017 Magic The Gathering MTG Ixalan Carnage Tyrant CGC 10"), Ambiguous, 142022, "", ReasonPrinting},
		{titled("2017 Magic The Gathering MTG Ixalan Carnage Tyrant #179 CGC 10"), Matched, 142022, "Normal", ""},
		{stated("2017 Magic The Gathering MTG Ixalan Carnage Tyrant CGC 10", "179"), Matched, 142022, "Normal", ""},
		{titled("2001 Magic The Gathering MTG Seventh Edition Shivan Dragon CGC 9 MINT"), Ambiguous, 3077, "", ReasonPrinting},
		{titled("2023 Magic The Gathering MTG Commander Masters Bribery CGC 10 GEM MINT"), Ambiguous, 504562, "", ReasonPrinting},
		// A drop's name is explained the same way: never without a number.
		{titled("2026 MTG SLD Masters Of The Universe Borderless Bone Throne CGC 10 PRISTINE"),
			Ambiguous, 715976, "", ReasonUnexplained},
		{stated("2026 MTG SLD Masters Of The Universe Borderless Bone Throne CGC 10 PRISTINE", "2792"),
			Matched, 715976, "Normal", ""},
		{stated("2026 MTG SLD Masters Of The Universe Sol Ring CGC 10 GEM MINT", "2783"), Matched, 715813, "Normal", ""},
	})
}

// Silence never chooses between products. Here the catalog is given a second
// Bone Throne in the same drop, sold foil only at a number of its own: a
// title with no number names neither, a numbered one the product of its
// number, and the foil-only card's number on a silent title names no regular
// card.
func TestMagicSilencePicksNoProductOfTheDrop(t *testing.T) {
	m := ownMatcher(t, matcher.GameMagic, NewMagic)
	at := slices.IndexFunc(m.byName["bone throne"], func(unit *magicProduct) bool { return unit.product == 715976 })
	if at < 0 {
		t.Fatal("no Bone Throne 715976 in the catalog")
	}
	regular := m.byName["bone throne"][at]
	twin := *regular
	twin.product, twin.numbers, twin.plainNumbers = 999999901, []string{"9792"}, []string{"9792"}
	twin.cards = nil
	for _, card := range regular.cards {
		foilOnly := *card
		foilOnly.Number, foilOnly.Finishes = "9792", []string{matcher.FinishFoil}
		twin.cards = append(twin.cards, &foilOnly)
	}
	for _, name := range twin.names {
		m.byName[name] = append(m.byName[name], &twin)
	}
	m.bySet[twin.set] = append(m.bySet[twin.set], &twin)
	shareSiblings(m.bySet[twin.set])
	if len(twin.printingsFor(finishNormal)) != 0 || len(twin.printingsFor(finishFoilName)) != 1 {
		t.Fatalf("the made-up Bone Throne is sold %v, want foil only", twin.printingsFor(""))
	}
	got := m.Match(titled("2026 MTG SLD Masters Of The Universe Borderless Bone Throne CGC 10 PRISTINE"))
	if got.Status == Matched {
		t.Errorf("a title with no number: got matched %d %q, want it left unmatched", got.ProductID, got.Printing)
	}
	checkMagic(t, m, []magicCase{
		{titled("2026 MTG SLD Masters Of The Universe Borderless Bone Throne #2792 CGC 10 PRISTINE"),
			Matched, 715976, "Normal", ""},
		{titled("2026 MTG SLD Masters Of The Universe Borderless Bone Throne #9792 CGC 10 PRISTINE"),
			Ambiguous, 999999901, "", ReasonUnexplained},
	})
}

// Sets with no foil, and foils sold as a product of their own, are read as
// before: the silence picks no product among several, and names no product
// whose foil is sold apart (Dr. Eggman's alternative foil).
func TestMagicReadsSilenceOnlyWithinOneProduct(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("1993 Magic The Gathering MTG Alpha Black Lotus CGC 9 MINT"), Matched, 1042, "Normal", ""},
		{titled("2025 Magic The Gathering MTG Secret Lair Borderless Damnation #2000 CGC 9 MINT"),
			Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2025 Magic The Gathering MTG Commander Final Fantasy Cloud's Limit Break CGC 9 MINT"),
			Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2025 Magic The Gathering MTG SLD Sonic Mythic Rare Borderless Dr. Eggman #2084 CGC 8.5 NM-MT+"),
			Ambiguous, 0, "", ReasonUnexplained},
	})
}

// finish_on_label names its graders as a slab is read (upper case, a grader
// the titles name) and its houses as the rows name them (lower case), and
// names some of each: a block that could never apply is an error, not a rule
// silently off.
func TestMagicWordsNameFinishOnLabelAsTheRowsDo(t *testing.T) {
	var vocabulary magicWords
	err := readData("data/magic_words.json", &vocabulary)
	if err != nil {
		t.Fatal(err)
	}
	if vocabulary.FinishOnLabel == nil || len(vocabulary.FinishOnLabel.Graders) == 0 ||
		len(vocabulary.FinishOnLabel.Sources) == 0 {
		t.Fatalf("finish_on_label = %+v, want graders and sources", vocabulary.FinishOnLabel)
	}
	err = checkFinishOnLabel(&vocabulary)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		graders, sources []string
		want             string
	}{
		{[]string{"CCG"}, []string{"fanatics"}, `"CCG"`},
		{[]string{"cgc"}, []string{"fanatics"}, `"cgc"`},
		{[]string{"CGC"}, []string{"Fanatics"}, `"Fanatics"`},
		{[]string{"CGC"}, []string{""}, `""`},
		{[]string{"CGC"}, []string{" fanatics"}, `" fanatics"`},
		{nil, []string{"fanatics"}, "no grader"},
		{[]string{"CGC"}, nil, "no house"},
	} {
		changed := vocabulary
		changed.FinishOnLabel = &finishOnLabel{Graders: tt.graders, Sources: tt.sources}
		err = checkFinishOnLabel(&changed)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("graders %q, sources %q: got %v, want an error naming %s", tt.graders, tt.sources, err, tt.want)
		}
	}
	absent := vocabulary
	absent.FinishOnLabel = nil
	err = checkFinishOnLabel(&absent)
	if err != nil {
		t.Errorf("no finish_on_label: got %v, want none", err)
	}
}
