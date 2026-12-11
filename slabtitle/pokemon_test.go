package slabtitle

import (
	"fmt"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/pokemon"
	"github.com/mtgban/go-mtgban/mtgban"
)

// pokemon answers the Pokemon matcher every test shares (sharedMatcher),
// skipping the test where the run carries no datastore of the game.
func pokemon(t *testing.T) *Pokemon {
	t.Helper()
	return sharedMatcher(t, matcher.GamePokemon, NewPokemon)
}

func row(title string) Row {
	return Row{Kind: "sale", Source: "fanatics", ID: "x", Game: "pokemon", Title: title}
}

func TestPokemonMatchesACardAndItsPrinting(t *testing.T) {
	p := pokemon(t)
	got := p.Match(row("2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5 GEM MINT"))
	if got.Status != Matched {
		t.Fatalf("Status = %s (%s), want matched", got.Status, got.Reason)
	}
	if got.ProductID != 89324 || got.Printing != "Reverse Holofoil" {
		t.Errorf("got product %d %q, want 89324 Reverse Holofoil", got.ProductID, got.Printing)
	}
	if got.CardID != "093-110_89324_reverseholofoil" {
		t.Errorf("CardID = %q", got.CardID)
	}
	if got.Grader != "CGC" || got.Grade != 9.5 || got.GradeLabel != mtgban.GradeLabelGemMint {
		t.Errorf("slab = %s %v %q, want CGC 9.5 gemMint", got.Grader, got.Grade, got.GradeLabel)
	}
	if got.Score != 1 {
		t.Errorf("Score = %v, want 1", got.Score)
	}
}

// A title that names no finish leaves a product sold in several printings
// undecided; the finish word, or a product sold one way, decides.
func TestPokemonLeavesASilentTitleAmbiguous(t *testing.T) {
	p := pokemon(t)
	dewgong := "2004 Pokemon EX FireRed & LeafGreen %sDewgong #3 PSA 9"
	expectVerdicts(t, p, []verdictAs{
		{fmt.Sprintf(dewgong, ""), Ambiguous, ReasonPrinting, 0, "", []int64{84789}},
		{"2002 Pokemon Legendary Collection Slowpoke #93 PSA 9 MINT", Ambiguous, ReasonPrinting, 0, "", []int64{89324}},
		{fmt.Sprintf(dewgong, "Holo "), Matched, "", 84789, finishHolofoil, nil},
		{fmt.Sprintf(dewgong, "Reverse Holo "), Matched, "", 84789, "Reverse Holofoil", nil},
		{fmt.Sprintf(dewgong, "Non-Holo "), Matched, "", 84789, finishNormal, nil},
		// Sold as a Holofoil only.
		{"2023 Pokemon Scarlet & Violet 151 Gold Rare Mew EX #205 PSA 10 GEM MINT", Matched, "", 517051, finishHolofoil,
			nil},
	})
	got := p.Match(row("2002 Pokemon Legendary Collection Non-Holo Slowpoke #93 PSA 9 MINT"))
	if got.Status != Matched || got.ProductID != 89324 || got.Printing != finishNormal {
		t.Errorf("got %s %d %q (%s), want matched 89324 Normal", got.Status, got.ProductID, got.Printing, got.Reason)
	}
	if got.GradeLabel != "" {
		t.Errorf("GradeLabel = %q, want none for MINT", got.GradeLabel)
	}
}

// A title that names no edition is the Unlimited printing beside a 1st
// Edition one; "1st Edition" or "Unlimited" names its own.
func TestPokemonReadsNoStatedEditionAsUnlimited(t *testing.T) {
	snorlax := "1999 Pokemon Jungle %sSnorlax #11 PSA 9"
	expectVerdicts(t, pokemon(t), []verdictAs{
		{fmt.Sprintf(snorlax, ""), Matched, "", 45122, "Unlimited Holofoil", nil},
		{fmt.Sprintf(snorlax, "1st Edition "), Matched, "", 45122, "1st Edition Holofoil", nil},
		{fmt.Sprintf(snorlax, "Unlimited "), Matched, "", 45122, "Unlimited Holofoil", nil},
	})
}

// A serial number with no card number before it ("/500") is a numbered
// copy, never matched; a run that is the set's base run is no serial.
func TestPokemonDoesNotMatchASerialNumberedCopy(t *testing.T) {
	p := pokemon(t)
	expectVerdicts(t, p, []verdictAs{
		{"2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 /500 CGC 9.5", Ambiguous, ReasonVariant, 0, "",
			[]int64{89324}},
		{"2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93/110 CGC 9.5", Matched, "", 89324,
			"Reverse Holofoil", nil},
	})
}

// A product's print run ("/5250" of the Kids WB Pikachu, PrintRuns) is no
// serial: it names that product, and on any other card it reads as a serial.
func TestPokemonReadsAProductsPrintRun(t *testing.T) {
	p := pokemon(t)
	// Alt's wording of the Kids WB set still names the card.
	got := p.Match(altRow(altCase{title: "2004 Pokemon Kids Wb Promo Poke Card Creator Pikachu #5 /5250 PSA 10",
		number: "5", year: 2004, grader: "PSA", grade: 10}))
	if got.Status != Matched || got.ProductID != 162272 {
		t.Errorf("Alt's Pikachu: got %s %d (%s), want matched 162272", got.Status, got.ProductID, got.Reason)
	}
	expectVerdicts(t, p, []verdictAs{
		{"2004 Pokemon Kids Wb Promo Poke Card Creator Pikachu #5 /5250 PSA 10", Matched, "", 162272, "Normal", nil},
		{"2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 /5250 CGC 9.5", Ambiguous, ReasonVariant, 0, "",
			[]int64{89324}},
	})
}

// namedProduct answers the product a verdict names: the match, or the one
// candidate of a title that leaves only the printing open; 0 for neither.
func namedProduct(v Verdict) int64 {
	switch {
	case v.Status == Matched:
		return v.ProductID
	case v.Status == Ambiguous && v.Reason == ReasonPrinting && len(v.Candidates) == 1:
		return v.Candidates[0]
	}
	return 0
}

func TestPokemonReadsANumberThatIsNotANumber(t *testing.T) {
	got := pokemon(t).Match(row("2019 Pokemon Sun & Moon Hidden Fates Vault Shiny Rare Lucario #SV22 CGC 10 GEM MINT"))
	if got.Status != Matched || got.ProductID != 197779 || got.Printing != "Holofoil" {
		t.Errorf("got %s %d %q (%s), want matched 197779 Holofoil", got.Status, got.ProductID, got.Printing, got.Reason)
	}
}

func TestPokemonRejectsAnotherLanguageBeforeLookingForACard(t *testing.T) {
	p := pokemon(t)
	for _, title := range []string{
		// Charizard #6 also exists in English (Expedition 006/165).
		"1997 Pokemon Japanese Bandai Carddass Vending Charizard #6 PSA 9 MINT",
		"2020 Pokemon Japanese Sword & Shield Shiny Star V Holo Gengar #71 CGC AUTH",
		"2022 Pokemon Korean Playing Cards Paper Safari Zapdos #10 CGC 10 PRISTINE",
	} {
		got := p.Match(row(title))
		if got.Status != Rejected || got.Reason != ReasonLanguage {
			t.Errorf("%q: got %s %s, want rejected language", title, got.Status, got.Reason)
		}
		if got.ProductID != 0 {
			t.Errorf("%q: a rejected row carries product %d", title, got.ProductID)
		}
	}
}

func TestPokemonRejectsAProductThatIsNotASetCard(t *testing.T) {
	p := pokemon(t)
	for _, title := range []string{
		"2025 Pokemon Mega Evolution Factory-Sealed Mega Charizard ex Ultra Premium Collection (18 Packs)",
		"1999 Pokemon Base Set Jumbo Charizard #4 PSA 8 NM-MT",
		"2021 Pokemon Celebrations Lot of 5 Charizard #4 PSA 10 GEM MINT",
	} {
		got := p.Match(row(title))
		if got.Status != Rejected || got.Reason != ReasonNonSetProduct {
			t.Errorf("%q: got %s %s, want rejected non_set_product", title, got.Status, got.Reason)
		}
	}
	// A box named in a single graded card's title is where the card came
	// from. The metal Charizard is a copy the catalog files under no set the
	// title names; "Celebrations", which the house reading also reads as
	// Celebrations: Classic Collection, reaches it as that set's metal copy,
	// and the box's words stay left over.
	got := p.Match(row("2021 Pokemon SWSH Celebrations Ultra Premium Collection Gold Metal Charizard #4 CGC 10 GEM MINT"))
	if got.Status != Ambiguous || got.Reason != ReasonUnexplained || !slices.Equal(got.Candidates, []int64{252517}) {
		t.Errorf("metal Charizard: got %s %s %d %v, want ambiguous %s [252517]", got.Status, got.Reason, got.ProductID,
			got.Candidates, ReasonUnexplained)
	}
}

func TestPokemonRejectsARowWithNoGrader(t *testing.T) {
	got := pokemon(t).Match(row("2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93"))
	if got.Status != Rejected || got.Reason != ReasonNotGraded {
		t.Errorf("got %s %s, want rejected not_graded", got.Status, got.Reason)
	}
}

func TestPokemonNeverGuessesBetweenTwoProducts(t *testing.T) {
	// The catalog has two Base Set Charizards it does not tell apart.
	got := pokemon(t).Match(row("1999 Pokemon Base Set Holo Charizard #4 PSA 8 NM-MT"))
	if got.Status != Ambiguous || got.Reason != ReasonSeveralCards {
		t.Fatalf("got %s %s, want ambiguous several_cards", got.Status, got.Reason)
	}
	slices.Sort(got.Candidates)
	if !slices.Equal(got.Candidates, []int64{42382, 657516}) {
		t.Errorf("Candidates = %v, want [42382 657516]", got.Candidates)
	}
	if got.ProductID != 0 || got.Printing != "" {
		t.Errorf("an ambiguous verdict names a match: %d %q", got.ProductID, got.Printing)
	}
}

// A number written without its letter is the unlettered card of the set
// and name: SM Black Star Promos hold Solgaleo GX as SM104 and SM104a.
func TestPokemonReadsANumberWithoutItsLetterAsTheUnletteredCard(t *testing.T) {
	p := pokemon(t)
	for title, want := range map[string]int64{
		"2018 Pokemon Sun & Moon Black Star Promo Holo Solgaleo GX #SM104 PSA 10":  177900,
		"2018 Pokemon Sun & Moon Black Star Promo Holo Solgaleo GX #SM104a PSA 10": 202637,
	} {
		got := p.Match(row(title))
		if got.Status != Matched || got.ProductID != want {
			t.Errorf("%q: got %s %d (%s %v), want matched %d", title, got.Status, got.ProductID, got.Reason,
				got.Candidates, want)
		}
	}
}

func TestPokemonReadsANameHoldingItsSetsName(t *testing.T) {
	p := pokemon(t)
	for title, want := range map[string]int64{
		"2000 Pokemon Team Rocket Holo Here Comes Team Rocket! #15 PSA 9": 86073,
		"2008 Pokemon Platinum Arceus Arceus Lv.X #94 PSA 10":             83602,
	} {
		got := p.Match(row(title))
		if got.Status != Matched || got.ProductID != want {
			t.Errorf("%q: got %s %d (%s %v), want matched %d", title, got.Status, got.ProductID, got.Reason,
				got.Candidates, want)
		}
	}
	// The set's name inside the card's name names no set.
	got := p.Match(row("2000 Pokemon Holo Here Comes Team Rocket! #15 PSA 9"))
	if got.Status != Rejected || got.Reason != ReasonNoSetOverlap {
		t.Errorf("got %s %s, want rejected no_set_overlap", got.Status, got.Reason)
	}
}

func TestPokemonPrefersTheSetNamedInFull(t *testing.T) {
	// "Base Set" is inside "Base Set 2": the longer name wins, it is not a tie.
	got := pokemon(t).Match(row("2000 Pokemon Base Set 2 Holo Charizard #4 PSA 9 MINT"))
	if got.Status != Matched || got.ProductID != 42479 {
		t.Errorf("got %s %d (%s), want matched 42479", got.Status, got.ProductID, got.Reason)
	}
}

func TestPokemonReadsASetThroughItsAlias(t *testing.T) {
	got := pokemon(t).Match(row("2000 Pokemon Game Base 2 Holo Charizard #4 PSA 9 MINT"))
	if got.Status != Matched || got.ProductID != 42479 {
		t.Errorf("got %s %d (%s), want matched 42479 through the alias", got.Status, got.ProductID, got.Reason)
	}
}

func TestPokemonRejectsTheNearestCardWhenTheSetIsNotNamed(t *testing.T) {
	// Slowpoke #93 exists; nothing in the title says Legendary Collection.
	got := pokemon(t).Match(row("2002 Pokemon Some Other Thing Slowpoke #93 PSA 9 MINT"))
	if got.Status != Rejected || got.Reason != ReasonNoSetOverlap {
		t.Errorf("got %s %s, want rejected no_set_overlap", got.Status, got.Reason)
	}
}

func TestPokemonAnswersUnmatchedWhenNoCardHasTheNumber(t *testing.T) {
	got := pokemon(t).Match(row("2002 Pokemon Legendary Collection Slowpoke #999 PSA 9 MINT"))
	if got.Status != Unmatched || got.Reason != ReasonNoCard {
		t.Errorf("got %s %s, want unmatched no_card", got.Status, got.Reason)
	}
}

func TestPokemonTakesTheHousesGraderAndTheTitlesGrade(t *testing.T) {
	// Fanatics states the grader and leaves the grade to the title.
	r := row("2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5 GEM MINT")
	r.Grader = "CGC"
	got := pokemon(t).Match(r)
	if got.Grader != "CGC" || got.Grade != 9.5 || got.Reason != "" {
		t.Errorf("got %s %v %q, want CGC 9.5 and no reason", got.Grader, got.Grade, got.Reason)
	}
}

// The label is read from the grade words the tail gate takes out, so an
// abbreviation or a label after a dash names it as the whole word does.
func TestGradeLabel(t *testing.T) {
	grades, err := parseGrades()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		slab  string
		house float64
		want  string
	}{
		{"PSA 10 GEM MINT", 0, mtgban.GradeLabelGemMint},
		{"PSA GEM MT 10", 0, mtgban.GradeLabelGemMint},
		{"CGC 10 PRISTINE", 0, mtgban.GradeLabelPristine},
		{"CGC 10 PRI", 0, mtgban.GradeLabelPristine},
		{"CGC PRI", 10, mtgban.GradeLabelPristine},
		{"CGC 10 PRSITINE", 0, mtgban.GradeLabelPristine},
		{"CGC 10 - Pristine", 0, mtgban.GradeLabelPristine},
		{"CGC 10 PERFECT", 0, mtgban.GradeLabelPerfect},
		{"BGS 10 Black Label", 0, mtgban.GradeLabelBlackLabel},
		{"BGS BL", 10, mtgban.GradeLabelBlackLabel},
		{"BGS PRISTINE 10 Black Label - Pop 5", 0, mtgban.GradeLabelBlackLabel},
		{"BGS 10 PRISTINE", 0, mtgban.GradeLabelPristine},
		{"CGC 9 PRISTINE", 0, ""},
		{"PSA 9 MINT", 0, ""},
		{"CGC 8.5 NM-MT+", 0, ""},
		{"CGC 8.5", 0, ""},
	} {
		title := "2023 Pokemon Mew #1 " + tt.slab
		got, refusal := grades.readSlab(Row{Title: title, Grade: tt.house}, parseTitle(t, title))
		if refusal != "" || got.GradeLabel != tt.want {
			t.Errorf("%q: label %q refused %q, want %q", tt.slab, got.GradeLabel, refusal, tt.want)
		}
	}
}

// A grade qualifier is refused however the tail spells it, and a word
// spelled like one elsewhere in the title is not.
func TestReadSlabRefusesAQualifiedGrade(t *testing.T) {
	grades, err := parseGrades()
	if err != nil {
		t.Fatal(err)
	}
	for slab, want := range map[string]string{
		"PSA 8 NM-MT (OC)":  ReasonQualifiedGrade,
		"PSA 9(OC) MINT":    ReasonQualifiedGrade,
		"PSA 9(oc) MINT":    ReasonQualifiedGrade,
		"PSA 8 OC":          ReasonQualifiedGrade,
		"PSA 8 [MC]":        ReasonQualifiedGrade,
		"PSA VG-EX 4(MK)":   ReasonQualifiedGrade,
		"PSA 10 Pop 1 of 3": "",
		"PSA 10 of 10":      "",
		"PSA 9 St. Louis":   "",
		"PSA 8":             "",
	} {
		title := "2023 Pokemon Mew #1 " + slab
		_, refusal := grades.readSlab(Row{Title: title}, parseTitle(t, title))
		if refusal != want {
			t.Errorf("%q: refused %q, want %q", slab, refusal, want)
		}
	}
	title := "2023 One Piece Starter Deck (ST) Luffy #ST01-001 PSA 9"
	_, refusal := grades.readSlab(Row{Title: title}, parseTitle(t, title))
	if refusal != "" {
		t.Errorf("%q: refused %q, want the body's word read as no qualifier", title, refusal)
	}
}

// TestPokemonGolden runs every row of testdata/pokemon_golden.tsv: title, status, product id, printing, reason, and
// for a row whose house states them, its grader, grade, collector number and year (0 for a sale, whose year is
// never stored). The file's header says how each expectation was checked.
func TestPokemonGolden(t *testing.T) {
	runGolden(t, matcher.GamePokemon, pokemon(t).Match)
}

func TestPokemonDoesNotReadTheCardNumberAsPartOfTheSetName(t *testing.T) {
	// "#2" must not make "Base Set 2" out of a Shadowless Base Set card.
	got := pokemon(t).Match(row("1999 Pokemon Base Set Shadowless 1st Edition Holo Blastoise #2 PSA 1 PR"))
	if got.Status != Matched || got.ProductID != 106997 || got.Printing != "1st Edition Holofoil" {
		t.Errorf("got %s %d %q (%s %v), want matched 106997 1st Edition Holofoil", got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates)
	}
}

func TestPokemonDoesNotCallAnUnlimitedCardFirstEdition(t *testing.T) {
	got := pokemon(t).Match(row("1999 Pokemon Base Set Shadowless Holo Blastoise #2 PSA 5 EX"))
	if got.Status != Matched || got.ProductID != 106997 || got.Printing != "Unlimited Holofoil" {
		t.Errorf("got %s %d %q (%s), want matched 106997 Unlimited Holofoil", got.Status, got.ProductID, got.Printing, got.Reason)
	}
}

func TestPokemonPicksThePatternTheTitleNames(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct {
		title   string
		product int64
	}{
		{"2025 Pokemon Scarlet & Violet Prismatic Evolutions Master Ball Holo Leafeon #5 CGC 9 MINT", 610641},
		{"2025 Pokemon Scarlet & Violet Prismatic Evolutions Poke Ball Reverse Holo Leafeon #5 CGC 9 MINT", 610540},
		{"2025 Pokemon Scarlet & Violet Prismatic Evolutions Holo Leafeon #5 CGC 9 MINT", 610360},
		// The metal card shares the gold card's name and number; no "metal" in the title means the card.
		{"2023 Pokemon Scarlet & Violet 151 Gold Rare Mew EX #205 PSA 10 GEM MINT", 517051},
	} {
		got := p.Match(row(tt.title))
		if got.Status != Matched || got.ProductID != tt.product {
			t.Errorf("%q: got %s %d %q (%s %v), want matched %d", tt.title, got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.product)
		}
	}
}

func TestPokemonTellsTwoProductsApartByTheirFinish(t *testing.T) {
	p := pokemon(t)
	// The Non-Holo and the Holo Ho-Oh ex are two products; a title that names
	// no finish has not said which (exUndecided).
	plain := p.Match(row("2006 Pokemon POP Series 3 Ho-Oh Ex #17 CGC 5 EX"))
	if plain.Status != Ambiguous || plain.Reason != ReasonPrinting {
		t.Errorf("no finish word: got %s %s %d, want ambiguous printing", plain.Status, plain.Reason, plain.ProductID)
	}
	holo := p.Match(row("2006 Pokemon POP Series 3 Holo Ho-Oh Ex #17 CGC 5 EX"))
	if holo.Status != Matched || holo.ProductID != 97809 || holo.Printing != "Holofoil" {
		t.Errorf("holo: got %s %d %q, want matched 97809 Holofoil", holo.Status, holo.ProductID, holo.Printing)
	}
}

func TestPokemonReadsAFinishWrittenWithAHyphenOrReversed(t *testing.T) {
	expectMatches(t, pokemon(t), []matchedAs{
		{"2000 Pokemon Rocket 1st Edition Holo Dark Charizard #4 PSA 9", 84572, "1st Edition Holofoil"},
		{"2000 Pokemon Rocket 1st-Edition Holo Dark Charizard #4 PSA 9", 84572, "1st Edition Holofoil"},
		{"2002 Pokemon Legendary Collection Charizard Reverse-Holo #3 PSA 9", 84196, "Reverse Holofoil"},
		{"2002 Pokemon Legendary Collection Charizard Holo Reverse #3 PSA 9", 84196, "Reverse Holofoil"},
	})
}

func TestPokemonDoesNotIgnoreAFinishWordItDoesNotRead(t *testing.T) {
	// A finish word the printing is not chosen by may name another printing:
	// the title is not matched to the plain one.
	p := pokemon(t)
	for _, title := range []string{
		"2002 Pokemon Legendary Collection Charizard Reverse #3 PSA 9",
		"2002 Pokemon Legendary Collection Charizard Foil #3 PSA 9",
		"2000 Pokemon Rocket Edition Holo Dark Charizard #4 PSA 9",
		"2000 Pokemon Rocket 1st Edition Unlimited Holo Dark Charizard #4 PSA 9",
		"1999 Pokemon Jungle Shadowless Holo Snorlax #11 PSA 5 EX",
	} {
		got := p.Match(row(title))
		if got.Status != Ambiguous || got.Reason != ReasonUnexplained {
			t.Errorf("%q: got %s %s %d %q, want ambiguous %s", title, got.Status, got.Reason, got.ProductID,
				got.Printing, ReasonUnexplained)
		}
	}
}

func TestPokemonReadsAFinishOnlyFromWordsTheTitleKeepsTogether(t *testing.T) {
	// Finish words side by side, punctuation between them or not, are one
	// wording; words the number or the grade stands between are not, and a
	// word left unread keeps the title from any printing.
	const (
		lc, dragonite, lugia, evolutions = int64(84196), int64(106520), int64(86903), int64(124026)
		reverse, first                   = "Reverse Holofoil", "1st Edition Holofoil"
	)
	unread := func(title string, product int64) verdictAs {
		return verdictAs{title, Ambiguous, ReasonUnexplained, 0, "", []int64{product}}
	}
	expectVerdicts(t, pokemon(t), []verdictAs{
		unread("2002 Pokemon Legendary Collection Charizard Holo #3 Reverse PSA 9", lc),
		unread("2002 Pokemon Legendary Collection Charizard Rev #3 Holo PSA 9", lc),
		unread("2002 Pokemon Legendary Collection Charizard #3 Holo PSA 9 Reverse", lc),
		unread("2016 Pokemon Evolutions Charizard Holo #11 Reverse PSA 9", evolutions),
		unread("1999 Pokemon Fossil Holo Dragonite 1st #4 Edition PSA 9", dragonite),
		unread("1999 Pokemon Fossil Holo Dragonite #4 1st PSA 9 Edition", dragonite),
		{"2002 Pokemon Legendary Collection Charizard Reverse, Holo #3 PSA 9", Matched, "", lc, reverse, nil},
		{"2002 Pokemon Legendary Collection Charizard (Reverse) Holo #3 PSA 9", Matched, "", lc, reverse, nil},
		{"2002 Pokemon Legendary Collection Charizard Reverse/Holo #3 PSA 9", Matched, "", lc, reverse, nil},
		{"2002 Pokemon Legendary Collection Charizard Holo/Reverse #3 PSA 9", Matched, "", lc, reverse, nil},
		{"2002 Pokemon Legendary Collection Charizard Holo Reverse Foil #3 PSA 9", Matched, "", lc, reverse, nil},
		{"2002 Pokemon Legendary Collection Charizard Holo Reverse Holo #3 PSA 9", Matched, "", lc, reverse, nil},
		{"1999 Pokemon Fossil Holo Dragonite 1st/Edition #4 PSA 9", Matched, "", dragonite, first, nil},
		{"2000 Pokemon Neo Genesis Lugia Holo 1st. Edition #9 PSA 9", Matched, "", lugia, first, nil},
	})
}

func TestPokemonReadsANameOrSetAcrossTheNumber(t *testing.T) {
	// The number splits only finish wordings: a name or a set the title
	// writes around it is read as one.
	expectMatches(t, pokemon(t), []matchedAs{
		{"2020 Pokemon Vivid Voltage Pikachu #44 VMAX PSA 10", 226432, "Holofoil"},
		{"2000 Pokemon Team Rocket Holo Dark #4 Charizard PSA 9", 84572, "Unlimited Holofoil"},
		{"2002 Pokemon Legendary #3 Collection Charizard Holo PSA 9", 84196, "Holofoil"},
		{"2023 Pokemon Scarlet & Violet #199 151 Charizard ex PSA 10", 517045, "Holofoil"},
	})
}

func TestPokemonReadsAPlusBetweenFinishWordsAsAnd(t *testing.T) {
	const lc, dragonite = int64(84196), int64(106520)
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2002 Pokemon Legendary Collection Charizard Holo + Reverse #3 PSA 9", Ambiguous, ReasonUnexplained, 0, "",
			[]int64{lc}},
		{"2002 Pokemon Legendary Collection Charizard Holo & Reverse #3 PSA 9", Ambiguous, ReasonUnexplained, 0, "",
			[]int64{lc}},
		{"1999 Pokemon Fossil Holo Dragonite 1st + Edition #4 PSA 9", Ambiguous, ReasonUnexplained, 0, "",
			[]int64{dragonite}},
		{"1999 Pokemon Fossil Holo Dragonite 1st & Edition #4 PSA 9", Ambiguous, ReasonUnexplained, 0, "",
			[]int64{dragonite}},
	})
}

func TestReadBodySpellsAPlainAndASeamedBody(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct{ raw, tail, plain, seamed string }{
		{"Legendary #3 Collection Charizard Holo", "", "legendary collection charizard holo",
			"legendary ~ collection charizard holo"},
		{"Charizard Holo + Reverse #3", "", "charizard holo reverse", "charizard holo ~ reverse"},
		{"Charizard Holo #3", "reverse", "charizard holo reverse", "charizard holo ~ reverse"},
		{"Rocket #4 Dark Charizard", "", "team rocket dark charizard", "team rocket ~ dark charizard"},
	} {
		plain, seamed := p.readBody(tt.raw, tt.tail, false)
		if plain != tt.plain || seamed != tt.seamed {
			t.Errorf("readBody(%q, %q) = %q, %q, want %q, %q", tt.raw, tt.tail, plain, seamed, tt.plain, tt.seamed)
		}
	}
}

func TestPokemonLeavesAnUnreadFinishWordUndecided(t *testing.T) {
	lc, darkCharizard := []int64{84196}, []int64{84572}
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2002 Pokemon Legendary Collection LC Charizard Reverse #3 PSA 9", Ambiguous, ReasonUnexplained, 0, "", lc},
		{"2002 Pokemon Legendary Collection Charizard Foil #3 PSA 9", Ambiguous, ReasonUnexplained, 0, "", lc},
		{"2002 Pokemon Legendary Collection Charizard 1st Place #3 PSA 9", Rejected, ReasonVariant, 0, "", nil},
		{"2002 Pokemon Legendary Collection Charizard Special Edition #3 PSA 9", Ambiguous, ReasonUnexplained, 0, "", lc},
		{"2000 Pokemon Rocket 1st Edit Holo Dark Charizard #4 PSA 9", Ambiguous, ReasonUnexplained, 0, "", darkCharizard},
		{"2000 Pokemon Rocket 1st Edition Unlimited Holo Dark Charizard #4 PSA 9", Ambiguous, ReasonUnexplained, 0, "",
			darkCharizard},
		{"2023 Pokemon Scarlet & Violet 151 Pikachu Poke Ball Reverse Holo #25 PSA 10", Ambiguous, ReasonUnexplained, 0, "",
			[]int64{517033}},
		{"2022 Pokemon Brilliant Stars Charizard V 1st Edition #17 PSA 10", Ambiguous, ReasonPrinting, 0, "",
			[]int64{257299}},
	})
}

func TestPokemonReadsNonHoloAsTheNormalPrinting(t *testing.T) {
	// POP Series 3 sells Ho-Oh ex #17 as two products, Normal and Holofoil.
	both := []int64{86129, 97809}
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2006 Pokemon POP Series 3 Ho-Oh ex Non-Holo #17 PSA 9", Matched, "", 86129, "Normal", nil},
		{"2006 Pokemon POP Series 3 Ho-Oh ex Non Holo #17 PSA 9", Matched, "", 86129, "Normal", nil},
		{"2006 Pokemon POP Series 3 Ho-Oh ex Holo #17 PSA 9", Matched, "", 97809, "Holofoil", nil},
		{"2006 Pokemon POP Series 3 Ho-Oh ex #17 PSA 9", Ambiguous, ReasonPrinting, 0, "", both},
		{"2006 Pokemon POP Series 3 Ho-Oh ex Non-Holo Holo #17 PSA 9", Ambiguous, ReasonSeveralCards, 0, "", both},
		// Legendary Collection Charizard is sold Holofoil and Reverse Holofoil only.
		{"2002 Pokemon Legendary Collection Charizard Non-Holo #3 PSA 9", Ambiguous, ReasonPrinting, 0, "", []int64{84196}},
	})
}

func TestPokemonReadsBaseSetAndShadowlessWrittenApart(t *testing.T) {
	p := pokemon(t)
	expectMatches(t, p, []matchedAs{
		{"1999 Pokemon Base Set Holo Charizard Shadowless #4 PSA 9", 106999, "Unlimited Holofoil"},
		{"1999 Pokemon Base Set Holo Charizard 1st Edition Shadowless #4 PSA 9", 106999, "1st Edition Holofoil"},
		{"1999 Pokemon Base Set Shadowless Holo Charizard #4 PSA 9", 106999, "Unlimited Holofoil"},
	})
	// Base Set 2 is another set: its "2" is left over.
	got := p.Match(row("2000 Pokemon Base Set 2 Holo Charizard Shadowless #4 PSA 9"))
	if got.Status == Matched {
		t.Errorf("Base Set 2 Shadowless: got matched %d %q", got.ProductID, got.Printing)
	}
}

func TestPokemonDoesNotInventAReverseHolo(t *testing.T) {
	// Base Set Blastoise has no reverse holo printing.
	got := pokemon(t).Match(row("1999 Pokemon Base Set Shadowless Reverse Holo Blastoise #2 PSA 5 EX"))
	if got.Status == Matched {
		t.Errorf("matched %d %q for a printing that does not exist", got.ProductID, got.Printing)
	}
}

func TestPokemonReadsSetsTheHousesSpellDifferently(t *testing.T) {
	p := pokemon(t)
	for _, title := range []string{
		"2004 Pokemon EX Fire Red & Leaf Green Reverse Holo Lickitung #37 CGC 8.5 NM-MT+",
		"2022 Pokemon Sword & Shield Astral Radiance CHR Starmie V #TG13 PSA 9 MINT",
		"2023 Pokemon Sword & Shield Crown Zenith Gold Rare Giratina VSTAR #GG69 CGC 10 PRISTINE",
		"2007 Pokemon POP Series 5 Espeon Gold Star #16 BGS 9 MINT",
		"2022 Pokemon Sword & Shield Promo GO Battle Deck Mewtwo V #SWSH223 CGC 10 PRISTINE",
		"2016 Pokemon XY Black Star Promo Battle Heart Tins Pikachu EX #XY174 PSA 10 GEM MINT",
	} {
		got := p.Match(row(title))
		if got.Status != Matched {
			t.Errorf("%q: got %s %s %v, want matched", title, got.Status, got.Reason, got.Candidates)
		}
	}
}

func TestPokemonRejectsACopyThatIsNotThePlainCard(t *testing.T) {
	// A signed, stamped or misprinted copy has the card's name and number and
	// another price; it must not be filed under the card.
	p := pokemon(t)
	for _, title := range []string{
		"2016 Pokemon XY Promo Ash-Greninja EX Sarah Natochenny AUTO DNA 10 #XY133 PSA AUTH",
		"2001 Pokemon Neo Revelation 1st Edition Double Holo Error Houndoom #8 PSA 8 NM-MT",
		"2025 Pokemon Scarlet & Violet Stellar Crown Holiday Calendar IR Crabominable #149 CGC 7.5 NRMT+",
		"2025 Pokemon Scarlet & Violet 151 Sam's Club Mini Tin Dragonite #149 CGC 9 MINT",
		"2011 Pokemon HGSS Call Of Legends Play! Crosshatch Holo Psychic Energy #92 PSA 10 GEM MINT",
		"1999 Pokemon Base Set Shadowless 1st Edition Gray Stamp Tangela #66 CGC 8.5",
	} {
		got := p.Match(row(title))
		if got.Status != Rejected || got.Reason != ReasonVariant {
			t.Errorf("%q: got %s %s %d, want rejected variant", title, got.Status, got.Reason, got.ProductID)
		}
	}
}

func TestPokemonFilesAFirstEditionBaseSetCardUnderShadowless(t *testing.T) {
	// Every 1st Edition Base Set card is shadowless, and the catalog files
	// them there; the houses do not always say so.
	got := pokemon(t).Match(row("1999 Pokemon Base Set 1st Edition Holo Gyarados #6 CGC 7 NRMT"))
	if got.Status != Matched || got.Printing != "1st Edition Holofoil" {
		t.Errorf("got %s %d %q (%s), want matched 1st Edition Holofoil", got.Status, got.ProductID, got.Printing, got.Reason)
	}
}

// Every edition alias pokemon_aliases.json names resolves against
// matcher/pokemon's edition aliases; a bogus one is an error.
func TestPokemonAliasesResolve(t *testing.T) {
	var file pokemonAliases
	err := readData("data/pokemon_aliases.json", &file)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := resolvePokemonAliases(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved) != len(file.EditionAliases)+len(file.Aliases) {
		t.Errorf("resolved %d aliases from %d rows", len(resolved), len(file.EditionAliases)+len(file.Aliases))
	}
	file.EditionAliases = append(file.EditionAliases, "No Such Edition")
	_, err = resolvePokemonAliases(file)
	if err == nil {
		t.Error("resolvePokemonAliases took the edition \"No Such Edition\"")
	}
}
