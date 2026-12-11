package slabtitle

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// Fanatics Collect writes a series number of its own beside a card's: "30th
// Celebration Pikachu Rare #28 Pikachu #50" is the 28th of the set's thirty
// Pikachu Rares, card #050, and "Play! Prize Pack #7" names the seventh Prize
// Pack series. Such a number belongs to the series wording before it
// (house_series_numbers), not to a second card. The 30th Celebration Pikachu
// Rares are #023 to #052 (products 712934 to 716318), one Holofoil printing
// each, and no other set sells a Pikachu of those numbers and the set's total
// of 128. Every title below is a real Alt or Fanatics Collect title with the
// number and year the house stated beside it, unless its comment says it is
// written for the test.

func TestPokemonReadsTheHousesSeriesNumbers(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct {
		title, number string
		year          int
		product       int64
	}{
		{"2026 Pokemon 30th Celebration Pikachu Rare #28 Pikachu #50 CGC 10 GEM MINT", "050", 2026, 712950},
		{"2026 Pokemon 30th Celebration Pikachu Rare #3 Pikachu #25 CGC 9.5 MINT+", "025", 2026, 712935},
		{"2026 Pokemon 30th Celebration Pikachu Rare #10 Holo Pikachu #32 CGC 10 GEM MINT", "032", 2026, 712939},
		{"2026 Pokemon 30th Celebration Pikachu Rare #24 Pikachu #046 CGC 10 GEM MINT", "046", 0, 716315},
		{"2026 Pokemon 30th Celebration Pikachu Rare #1 Pikachu #23 CGC 10 GEM MINT", "023", 2026, 712934},
		// Fanatics pads a series number to two digits too, as the grader's
		// label prints it. The first written for the test.
		{"2026 Pokemon 30th Celebration Pikachu Rare #06 Pikachu #28 CGC 10 GEM MINT", "028", 2026, 712937},
		{"2026 Pokemon 30th Celebration Pikachu Rare #03 Pikachu #25 CGC 9 MINT", "025", 2026, 712935},
		{"2026 Pokemon 30th Celebration Pikachu Rare #07 Pikachu #29 CGC 10 GEM MINT", "029", 2026, 716311},
		{"2026 Pokemon 30th Celebration Pikachu Rare #30 Holo Pikachu #52 CGC 10 GEM MINT", "052", 2026, 716318},
		// The rarity's name alone, with no series number.
		{"2026 Pokemon 30th Celebration Pikachu Rare Pikachu #42 CGC 9.5", "42", 2026, 712946},
		// The card number stated by the house only. Written for the test.
		{"2026 Pokemon 30th Celebration Pikachu Rare #28 Pikachu CGC 10 GEM MINT", "050", 2026, 712950},
	} {
		got := p.Match(stated(tt.title, tt.number, tt.year))
		if got.Status != Matched || got.ProductID != tt.product || got.Printing != finishHolofoil {
			t.Errorf("%q #%s: got %s %d %q (%s %v), want matched %d Holofoil", tt.title, tt.number,
				got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.product)
		}
	}
	// Alt states the grade "PRI" leaves out.
	alt := stated("2026 Pokemon 30th Celebration Pikachu Rare #27 Pikachu #049 CGC PRI", "049", 2026)
	alt.Source, alt.Grader, alt.Grade, alt.GradeLabel = "alt", "CGC", 10, "pristine"
	got := p.Match(alt)
	if got.Status != Matched || got.ProductID != 712949 || got.Printing != finishHolofoil {
		t.Errorf("%q: got %s %d %q (%s %v), want matched 712949 Holofoil", alt.Title, got.Status, got.ProductID,
			got.Printing, got.Reason, got.Candidates)
	}
}

func TestPokemonRefusesASeriesNumberTheCardDoesNotAgreeWith(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct {
		name, title, number string
		status              Status
		reason              string
	}{
		// Series #19 is #041; the house states #040.
		{"house disagrees", "2026 Pokemon 30th Celebration Pikachu Rare #19 Pikachu #41 CGC 10 GEM MINT", "040",
			Ambiguous, ReasonNumberMismatch},
		{"house disagrees, padded", "2026 Pokemon 30th Celebration Pikachu Rare #19 Pikachu #041 CGC 9.5 MINT+", "040",
			Ambiguous, ReasonNumberMismatch},
		// Series #3 is #025, not #050. Written for the test.
		{"series disagrees", "2026 Pokemon 30th Celebration Pikachu Rare #3 Pikachu #50 CGC 10 GEM MINT", "050",
			Ambiguous, ReasonNumberMismatch},
		{"series disagrees, stated only", "2026 Pokemon 30th Celebration Pikachu Rare #3 Pikachu CGC 10", "050",
			Ambiguous, ReasonNumberMismatch},
		// Two card numbers beside the series number are still two cards.
		{"two card numbers", "2026 Pokemon 30th Celebration Pikachu Rare #19 Pikachu #37 #41 CGC 10 GEM MINT", "041",
			Rejected, ReasonNonSetProduct},
		// No card number anywhere: the series number alone picks no card.
		// Written for the test.
		{"series number only", "2026 Pokemon 30th Celebration Pikachu Rare #28 Pikachu CGC 10 GEM MINT", "",
			Unmatched, ReasonNoCard},
		// A series has thirty cards: "#31" is no series number, so the title
		// lists two numbers. Written for the test.
		{"past the series", "2026 Pokemon 30th Celebration Pikachu Rare #31 Pikachu #53 CGC 10", "053",
			Rejected, ReasonNonSetProduct},
		// Two numbers after no series wording are two cards. Written for the
		// test.
		{"no series wording", "2026 Pokemon 30th Celebration Holo Pikachu #28 Pikachu #50 CGC 10 GEM MINT", "050",
			Rejected, ReasonNonSetProduct},
		{"ungraded", "2026 Pokemon 30th Celebration Pikachu Rare #24 Pikachu #46", "", Rejected, ReasonNotGraded},
		{"authentic only", "2026 Pokemon 30th Celebration Pikachu Rare #28 Pikachu #50 CGC AUTH", "050",
			Rejected, ReasonNoGrade},
		{"Japanese", "2026 Pokemon Japanese 30th Celebration Pikachu Rare #22 Pikachu #38 CGC 10 PRISTINE", "038",
			Rejected, ReasonLanguage},
		{"a lot of thirty", "2026 Pokemon 30th Celebration Pikachu Rare Holo Pikachu CGC GEM MINT 10 Collection (30)", "",
			Rejected, ReasonNonSetProduct},
	} {
		got := p.Match(stated(tt.title, tt.number, 2026))
		if got.Status != tt.status || got.Reason != tt.reason {
			t.Errorf("%s: %q #%s: got %s %s %d %v, want %s %s", tt.name, tt.title, tt.number,
				got.Status, got.Reason, got.ProductID, got.Candidates, tt.status, tt.reason)
		}
	}
}

func TestPokemonPikachuRareWordsReachOnlyPikachuRares(t *testing.T) {
	// A guard, passing before "Pikachu Rare" was a house rarity word too:
	// it is explained only on a card the catalog calls one, so Scarlet &
	// Violet 151's Pikachu #025 keeps the words left over, and a Pikachu Rare
	// series number holds no card of another set. Written for the test.
	p := pokemon(t)
	got := p.Match(stated("2023 Pokemon Scarlet & Violet 151 Pikachu Rare Pikachu #25 CGC 10", "025", 2023))
	if got.Status == Matched {
		t.Errorf("151 Pikachu Rare Pikachu #25: matched %d", got.ProductID)
	}
	got = p.Match(stated("2023 Pokemon Scarlet & Violet 151 Pikachu Rare #3 Pikachu #25 CGC 10", "025", 2023))
	if got.Status == Matched {
		t.Errorf("151 Pikachu Rare #3 Pikachu #25: matched %d", got.ProductID)
	}
}

// rePrizePackSeries finds a Prize Pack series number, to write a title as the
// house would without it.
var rePrizePackSeries = regexp.MustCompile(`(Prize Pack) #[0-9]+`)

func TestPokemonReadsAPrizePackSeriesNumberAsTheSeriesWording(t *testing.T) {
	// "Play! Prize Pack #7" reads as "Play! Prize Pack" does: the stamped
	// Prize Pack copy, never the set card; none of these matches today, as the
	// set card or its copies are left open.
	p := pokemon(t)
	for _, tt := range []struct {
		title, number string
		year          int
	}{
		{"2025 Pokemon Scarlet & Violet Prismatic Evolutions Play! Prize Pack #7 Holo Budew #4 CGC 8.5", "004", 2025},
		{"2025 Pokemon Scarlet & Violet Prismatic Evolutions Play! Prize Pack #7 Budew #4 CGC 9 MINT", "004", 2025},
		{"2025 Pokemon SV Journey Together Play! Prize Pack #7 Hop's Snorlax #117 CGC 9 MINT", "117", 2025},
		{"2025 Pokemon Twilight Masquerade Play Prize Pack #7 Holo Conkeldurr #105 CGC 10 GEM MINT", "105", 2025},
		{"2026 Pokemon Mega Evolution Ascended Heroes Play! Prize Pack #9 Psyduck #39 CGC 8 NM-MT", "039", 2026},
		{"2026 Pokemon Mega Evolution Ascended Heroes Play! Prize Pack #9 N's Zekrom #155 CGC 8.5 NM-MT+", "155", 2026},
		{"2026 Pokemon Mega Evolution Perfect Order Play! Prize Pack #9 Haunter #49 CGC 9 MINT", "049", 2026},
		{"2026 Pokemon Mega Evolution Play! Prize Pack #8 Holo Latios #101 CGC 10 GEM MINT", "101", 2026},
		{"2026 Pokemon Scarlet & Violet Journey Together Play Prize Pack #8 Hop's Snorlax #117 CGC 8.5", "117", 2026},
	} {
		got := p.Match(stated(tt.title, tt.number, tt.year))
		plain := rePrizePackSeries.ReplaceAllString(tt.title, "$1")
		want := p.Match(stated(plain, tt.number, tt.year))
		if got.Status == Rejected && got.Reason == ReasonNonSetProduct {
			t.Errorf("%q: still refused as several cards", tt.title)
		}
		if got.Status != want.Status || got.Reason != want.Reason || got.ProductID != want.ProductID ||
			!slices.Equal(got.Candidates, want.Candidates) {
			t.Errorf("%q: got %s %s %d %v, without the series number %s %s %d %v", tt.title, got.Status,
				got.Reason, got.ProductID, got.Candidates, want.Status, want.Reason, want.ProductID, want.Candidates)
		}
	}
	// A Prize Pack series past the ones listed is no series number.
	got := p.Match(stated("2026 Pokemon Mega Evolution Play! Prize Pack #12 Holo Latios #101 CGC 10", "101", 2026))
	if got.Status != Rejected || got.Reason != ReasonNonSetProduct {
		t.Errorf("Prize Pack #12: got %s %s, want rejected non_set_product", got.Status, got.Reason)
	}
}

func TestPokemonSeriesNumberHoldsTheMatchToTheSeriesSet(t *testing.T) {
	// A series naming a set holds a match to a card of that set: the Prize
	// Pack series to the Prize Pack Series Cards (Budew #4 is 648328 there and
	// 610359 in Prismatic Evolutions), the Pikachu Rare series to the 30th
	// Celebration card its number maps to.
	p := pokemon(t)
	prizePack := seriesNamed(t, p, "play prize pack")
	pikachuRare := seriesNamed(t, p, "pikachu rare")
	for _, tt := range []struct {
		name    string
		series  seriesNumber
		number  string
		product int64
		kept    bool
	}{
		{"Prize Pack copy", seriesNumber{series: prizePack, number: 7}, "004", 648328, true},
		{"set card", seriesNumber{series: prizePack, number: 7}, "004", 610359, false},
		{"its Pikachu Rare", seriesNumber{series: pikachuRare, number: 28}, "050", 712950, true},
		{"another Pikachu Rare", seriesNumber{series: pikachuRare, number: 27}, "050", 712950, false},
	} {
		verdict := Verdict{Status: Matched, ProductID: tt.product, Printing: finishHolofoil}
		got := p.offHouseSeries(verdict, tt.number, []seriesNumber{tt.series})
		if kept := got.Status == Matched; kept != tt.kept {
			t.Errorf("%s: got %s %s %v, want kept %v", tt.name, got.Status, got.Reason, got.Candidates, tt.kept)
		}
		if !tt.kept && (got.Reason != ReasonNumberMismatch || !slices.Equal(got.Candidates, []int64{tt.product})) {
			t.Errorf("%s: got %s %s %v, want ambiguous number_mismatch [%d]", tt.name, got.Status, got.Reason,
				got.Candidates, tt.product)
		}
	}
}

// seriesNamed answers the house series of a wording.
func seriesNamed(t *testing.T, p *Pokemon, wording string) *houseSeries {
	t.Helper()
	for i := range p.houseSeries {
		if p.houseSeries[i].wording == wording {
			return &p.houseSeries[i]
		}
	}
	t.Fatalf("no house series %q", wording)
	return nil
}

func TestPokemonHouseSeriesMapTheirRaritysCards(t *testing.T) {
	// The Pikachu Rare series maps #1 to #30 onto the thirty 30th Celebration
	// Pikachu Rares in number order. A run that is not exactly its rarity's
	// cards is a problem of the catalog, reported, and the series is not read;
	// data that is no series (no wording, no run, a set the catalog lacks, a
	// first card with no rarity) fails the constructor.
	p := pokemon(t)
	pikachuRare := seriesNamed(t, p, "pikachu rare")
	if len(pikachuRare.cards) != 30 || pikachuRare.cards[0] != "23" || pikachuRare.cards[29] != "52" {
		t.Errorf("Pikachu Rare series cards %v, want 23 to 52", pikachuRare.cards)
	}
	for _, off := range []houseSeriesEntry{
		{Wording: "Pikachu Rare", Set: "30th Celebration", From: 1, To: 30, Rarity: "Pikachu Rare", FirstCard: "024"},
		{Wording: "Pikachu Rare", Set: "30th Celebration", From: 1, To: 29, Rarity: "Pikachu Rare", FirstCard: "023"},
	} {
		_, problem, err := p.newHouseSeries(off)
		if err != nil || problem == "" {
			t.Errorf("%+v: error %v, problem %q; want a problem and no error", off, err, problem)
		}
	}
	for _, bad := range []houseSeriesEntry{
		{Wording: "Pikachu Rare", Set: "31st Celebration", From: 1, To: 30, Rarity: "Pikachu Rare", FirstCard: "023"},
		{Wording: "Pikachu Rare", Set: "30th Celebration", From: 1, To: 30, FirstCard: "023"},
		{Wording: "Play! Prize Pack", Set: "Prize Pack Series Cards", From: 9, To: 1},
		{Wording: "", Set: "Prize Pack Series Cards", From: 1, To: 9},
	} {
		_, _, err := p.newHouseSeries(bad)
		if err == nil {
			t.Errorf("%+v: accepted", bad)
		}
	}
}

func TestThePinnedCatalogBearsOutEveryPokemonSeries(t *testing.T) {
	// The pinned datastore holds every card the series name: a datastore
	// that no longer does fails here, before a run reads its titles without
	// the series.
	if problems := pokemon(t).CatalogProblems(); len(problems) != 0 {
		t.Errorf("catalog problems: %q", problems)
	}
}

// pokemonOver builds a Pokemon matcher over a copy of the pinned catalog
// whose set code holds the cards change answers.
func pokemonOver(t *testing.T, code string, change func([]matcher.Card) []matcher.Card) *Pokemon {
	t.Helper()
	b := gametest.Backend(t, matcher.GamePokemon)
	copied := *b
	copied.Sets = maps.Clone(b.Sets)
	set := *b.Sets[code]
	set.Cards = change(slices.Clone(set.Cards))
	copied.Sets[code] = &set
	p, err := NewPokemon(&copied)
	if err != nil {
		t.Fatalf("a %s catalog changed: %v", code, err)
	}
	return p
}

// withoutNumber answers cards without the one numbered number.
func withoutNumber(number string) func([]matcher.Card) []matcher.Card {
	return func(cards []matcher.Card) []matcher.Card {
		return slices.DeleteFunc(cards, func(card matcher.Card) bool { return card.Number == number })
	}
}

func TestAPikachuRareRunTheCatalogNoLongerHoldsIsReportedAndNotRead(t *testing.T) {
	// A datastore adding a 31st 30th Celebration Pikachu Rare (#053 made
	// one), or dropping one (#052), no longer bears the series out: the
	// matcher still builds, says so, and reads a series number as before
	// series were read, two numbers being two cards. The marketplace's
	// matcher, which holds no house series, builds and reads as before.
	shared := pokemon(t)
	sharedMarket, err := NewPokemonMarket(shared)
	if err != nil {
		t.Fatal(err)
	}
	thirtyFirst := func(cards []matcher.Card) []matcher.Card {
		rarity := ""
		for _, card := range cards {
			if card.Number == "023" {
				rarity = card.Rarity
			}
		}
		for i := range cards {
			if cards[i].Number == "053" {
				cards[i].Rarity = rarity
			}
		}
		return cards
	}
	for name, change := range map[string]func([]matcher.Card) []matcher.Card{
		"a 31st": thirtyFirst, "one dropped": withoutNumber("052"),
	} {
		p := pokemonOver(t, "30C", change)
		problems := p.CatalogProblems()
		if len(problems) != 1 || !strings.Contains(problems[0], "Pikachu Rare") {
			t.Errorf("%s: problems %q, want one naming the Pikachu Rare series", name, problems)
		}
		if len(p.houseSeries) != 1 {
			t.Errorf("%s: %d house series read, want the Prize Pack's only", name, len(p.houseSeries))
		}
		got := p.Match(stated("2026 Pokemon 30th Celebration Pikachu Rare #28 Pikachu #50 CGC 10 GEM MINT", "050", 2026))
		if got.Status != Rejected || got.Reason != ReasonNonSetProduct {
			t.Errorf("%s: Pikachu Rare #28 Pikachu #50: got %s %s %d, want rejected non_set_product", name,
				got.Status, got.Reason, got.ProductID)
		}
		market, err := NewPokemonMarket(p)
		if err != nil {
			t.Fatalf("%s: the marketplace's matcher: %v", name, err)
		}
		reported := market.CatalogProblems()
		if len(reported) != 0 {
			t.Errorf("%s: the marketplace reports %q, a house series it does not read", name, reported)
		}
		// A seller's title, written for the test.
		r := Row{Kind: "listing", Source: "ebay", ID: "x", Game: "pokemon",
			Title: "Pokemon 30th Celebration Pikachu 050/128 PSA 10"}
		got, want := market.Match(r), sharedMarket.Match(r)
		if got.Status != want.Status || got.Reason != want.Reason || got.ProductID != want.ProductID {
			t.Errorf("%s: the marketplace reads %q as %s %s %d, the pinned catalog's as %s %s %d", name, r.Title,
				got.Status, got.Reason, got.ProductID, want.Status, want.Reason, want.ProductID)
		}
	}
}

func TestAPromoSeriesTheCatalogNoLongerHoldsIsReportedAndNotRead(t *testing.T) {
	// A datastore dropping MEP 037, the first card of the First Partner
	// Illustration S1, no longer bears that series out: the matcher still
	// builds, says so, and reads "S1" as before promo series were read, a
	// stray number disagreeing with the stated one. S2 is still read.
	p := pokemonOver(t, "MEP", withoutNumber("037"))
	problems := p.CatalogProblems()
	if len(problems) != 1 || !strings.Contains(problems[0], "promo_set_series") {
		t.Errorf("problems %q, want one naming promo_set_series", problems)
	}
	got := p.Match(stated(firstPartnerPiplup, "042", 2026))
	if got.Status != Ambiguous || got.Reason != ReasonNumberMismatch {
		t.Errorf("S1 Piplup: got %s %s %d, want ambiguous number_mismatch", got.Status, got.Reason, got.ProductID)
	}
	got = p.Match(stated(firstPartnerCyndaquil, "047", 2026))
	if got.Status != Matched || got.ProductID != 699871 {
		t.Errorf("S2 Cyndaquil: got %s %s %d, want matched 699871", got.Status, got.Reason, got.ProductID)
	}
	// The marketplace knows a series' wordings too, so it reports the series.
	market, err := NewPokemonMarket(p)
	if err != nil {
		t.Fatal(err)
	}
	reported := market.CatalogProblems()
	if !slices.Equal(reported, problems) {
		t.Errorf("the marketplace reports %q, want %q", reported, problems)
	}
}

func TestPokemonRefusesARangeOfNumbers(t *testing.T) {
	// "#1-30" names thirty cards, not a card, whatever number the house
	// states beside it; "#25/128" is a card and its set's total. A range is
	// "#A-B" with no space around the dash, or "#A to B", B the greater.
	// Written for the test.
	p := pokemon(t)
	for _, title := range []string{
		"2026 Pokemon 30th Celebration Pikachu Rare #1-30 Pikachu CGC 10",
		"2026 Pokemon 30th Celebration Pikachu Rare #1-30 CGC 10",
		"2026 Pokemon 30th Celebration Pikachu #23-52 CGC 10",
		"2026 Pokemon 30th Celebration Pikachu Rare #1 to 30 Pikachu CGC 10",
		"2026 Pokemon 30th Celebration Pikachu Rare #1 to #30 Pikachu CGC 10",
		// Two "#" numbers are two cards, a range or not.
		"2026 Pokemon 30th Celebration Pikachu #023 - #052 CGC 10",
	} {
		got := p.Match(stated(title, "023", 2026))
		if got.Status != Rejected || got.Reason != ReasonNonSetProduct {
			t.Errorf("%q: got %s %s %d, want rejected non_set_product", title, got.Status, got.Reason, got.ProductID)
		}
	}
	got := p.Match(stated("2026 Pokemon 30th Celebration Pikachu #25/128 CGC 10", "025", 2026))
	if got.Status != Matched || got.ProductID != 712935 {
		t.Errorf("#25/128: got %s %s %d, want matched 712935", got.Status, got.Reason, got.ProductID)
	}
	// Spaced around its dash, "#1 – 30" is no range: "#1" is the series'
	// first number, "30" a word left over, and no card is matched.
	got = p.Match(stated("2026 Pokemon 30th Celebration Pikachu Rare #1 – 30 Pikachu CGC 10", "023", 2026))
	if got.Status != Ambiguous || got.Reason != ReasonUnexplained {
		t.Errorf("#1 – 30: got %s %s %d, want ambiguous unexplained_words", got.Status, got.Reason, got.ProductID)
	}
}

func TestPokemonRangeIsTwoPlainNumbersInOrder(t *testing.T) {
	// The words of a title after "#" that make a range, and those that do not.
	p := pokemon(t)
	for title, want := range map[string]bool{
		"Pikachu Rare #1-30 Pikachu": true,
		"Cards #17-102":              true,
		"Pikachu #23–52":             true,
		"Pikachu Rare #1 to 30":      true,
		"Pikachu Rare #1 to #30":     true,
		"Charizard #4 - 10":          false,
		"Charizard #4 – 10":          false,
		"Charizard #4-1st Edition":   false,
		"Pikachu #25-25th":           false,
		"Charizard #11-2":            false,
		"Charizard #11-11":           false,
		"Charizard #5-10 of 10":      false,
		"Charizard #4-9.5":           false,
		"Charizard #4-102/102":       false,
		"Charizard #4 to 2":          false,
		"Charizard #4/102":           false,
	} {
		got := p.listsARange(title)
		if got != want {
			t.Errorf("listsARange(%q) = %v, want %v", title, got, want)
		}
	}
}

func TestPokemonReadsADashAfterANumberAsNoRange(t *testing.T) {
	// Goldin writes " - " before the slab ("- PSA GEM MT 10"), so a dash after
	// a card's number is common: a grade, a year, "1 of 1", an edition or an
	// ordinal after it is no range, and each title reads as it did before
	// ranges were refused (the verdicts pinned here). Written for the test,
	// with the grader and grade stated beside the title.
	p := pokemon(t)
	for _, tt := range []struct {
		title, number string
		year          int
		grade         float64
		status        Status
		reason        string
		candidates    []int64
	}{
		{"2023 Pokemon Scarlet & Violet Base Set Great Tusk ex #123 - 10 GEM MINT", "123", 2023, 10,
			Ambiguous, ReasonUnexplained, []int64{488012}},
		{"2023 Pokemon Scarlet & Violet Base Set Great Tusk ex #123 - 9 MINT", "123", 2023, 9,
			Ambiguous, ReasonUnexplained, []int64{488012}},
		{"2023 Pokemon Scarlet & Violet Base Set Great Tusk ex #123 - 2023", "123", 2023, 10,
			Ambiguous, ReasonUnexplained, []int64{488012}},
		{"2023 Pokemon Scarlet & Violet Base Set Great Tusk ex #123 - 1 of 1", "123", 2023, 10,
			Ambiguous, ReasonUnexplained, []int64{488012}},
		{"2023 Pokemon Scarlet & Violet Base Set Great Tusk ex #123 – 10", "123", 2023, 10,
			Ambiguous, ReasonUnexplained, []int64{488012}},
		{"1999 Pokemon Base Set Holo Charizard #4 - 1st Edition", "4", 1999, 9,
			Ambiguous, ReasonSeveralCards, []int64{42382, 657516}},
		{"2023 Pokemon Scarlet & Violet 151 Pikachu #25 - 25th Anniversary", "025", 2023, 10,
			Ambiguous, ReasonUnexplained, []int64{517033}},
		{"2016 Pokemon XY Evolutions Holo Charizard #11 - 2016", "011", 2016, 10,
			Ambiguous, ReasonUnexplained, []int64{124026}},
	} {
		r := stated(tt.title, tt.number, tt.year)
		r.Grader, r.Grade = "PSA", tt.grade
		got := p.Match(r)
		if got.Status != tt.status || got.Reason != tt.reason || !slices.Equal(got.Candidates, tt.candidates) {
			t.Errorf("%q: got %s %s %v, want %s %s %v", tt.title, got.Status, got.Reason, got.Candidates,
				tt.status, tt.reason, tt.candidates)
		}
	}
}

func TestPokemonReadsAPaddedNumberAfterTheSeriesWordingAsTheCards(t *testing.T) {
	// A series number is written with one or two digits, a collector number
	// with three: "#025" after "Pikachu Rare" is the card's number, read as
	// it was before series were read (matched #025), and "#028 Pikachu #50"
	// two cards. Written for the test.
	p := pokemon(t)
	got := p.Match(stated("2026 Pokemon 30th Celebration Pikachu Rare #025 CGC 10", "025", 2026))
	if got.Status != Matched || got.ProductID != 712935 {
		t.Errorf("Pikachu Rare #025: got %s %s %d, want matched 712935", got.Status, got.Reason, got.ProductID)
	}
	got = p.Match(stated("2026 Pokemon 30th Celebration Pikachu Rare #028 Pikachu #50 CGC 10", "050", 2026))
	if got.Status != Rejected || got.Reason != ReasonNonSetProduct {
		t.Errorf("Pikachu Rare #028 Pikachu #50: got %s %s, want rejected non_set_product", got.Status, got.Reason)
	}
}

func TestPokemonReadsAnUnpaddedNumberAfterPikachuRareAsTheSeries(t *testing.T) {
	// Intended: "Pikachu Rare #25" is series number 25, card #047, not card
	// #025, which the title matched before series were read. With no card
	// number it picks no card, and with the house stating #025 the two
	// disagree. Written for the test.
	p := pokemon(t)
	title := "2026 Pokemon 30th Celebration Pikachu Rare #25 CGC 10"
	got := p.Match(stated(title, "", 2026))
	if got.Status != Unmatched || got.Reason != ReasonNoCard {
		t.Errorf("no stated number: got %s %s %d, want unmatched no_card", got.Status, got.Reason, got.ProductID)
	}
	got = p.Match(stated(title, "025", 2026))
	if got.Status != Ambiguous || got.Reason != ReasonNumberMismatch {
		t.Errorf("stated 025: got %s %s %d, want ambiguous number_mismatch", got.Status, got.Reason, got.ProductID)
	}
}

func TestPokemonReadsTechStickerAsTheCollection(t *testing.T) {
	// "Tech Sticker" and "Tech Sticker Coll." name the Tech Sticker
	// Collection, a promo box: each title reads as the one writing the
	// collection's name in full.
	p := pokemon(t)
	full := regexp.MustCompile(`(?i)tech sticker(?: coll\.)?`)
	for _, tt := range []struct {
		title, number string
		year          int
	}{
		{"2025 Pokemon SV Promo Black Bolt Tech Sticker Coll. Full Art Reuniclus #212 CGC 10 PRISTINE", "212", 2025},
		{"2026 Pokemon 30th Celebration Promo Tech Sticker Alolan Exeggutor #94 CGC 10 PRISTINE", "094", 2026},
		{"2026 Pokemon 30th Celebration Promo Tech Sticker Holo Alolan Exeggutor #94 CGC 9 MINT", "094", 2026},
		{"2025 Pokemon SV Promo Prismatic Evolutions Tech Sticker Leafeon #170 CGC 10 PRISTINE", "170", 2025},
		{"2025 Pokemon SV Promo Prismatic Evolution Tech Sticker Cosmos Holo Glaceon #171 CGC 10 GEM MINT", "171", 2025},
		{"2026 Pokemon Mega Evolution Ascended Heroes Mega Gengar Tech Sticker Gastly #123 CGC 9 MINT", "123", 2026},
		{"2026 Pokemon Mega Ascended Heroes Mega Charizard Y Tech Sticker Charmander #20 CGC 9 MINT", "020", 2026},
	} {
		got := p.Match(stated(tt.title, tt.number, tt.year))
		written := full.ReplaceAllString(tt.title, "Tech Sticker Collection")
		want := p.Match(stated(written, tt.number, tt.year))
		if got.Status == Rejected && got.Reason == ReasonNonSetProduct {
			t.Errorf("%q: still refused as a sticker", tt.title)
		}
		if got.Status != want.Status || got.Reason != want.Reason || got.ProductID != want.ProductID ||
			got.Printing != want.Printing || !slices.Equal(got.Candidates, want.Candidates) {
			t.Errorf("%q: got %s %s %d %v, with the collection's name %s %s %d %v", tt.title, got.Status,
				got.Reason, got.ProductID, got.Candidates, want.Status, want.Reason, want.ProductID, want.Candidates)
		}
	}
	// The Black Bolt Tech Sticker Collection's Reuniclus is SVP #212, sold
	// as one product.
	got := p.Match(stated("2025 Pokemon SV Promo Black Bolt Tech Sticker Coll. Full Art Reuniclus #212 CGC 10 PRISTINE",
		"212", 2025))
	if got.Status != Matched || got.ProductID != 647309 || got.Printing != finishHolofoil {
		t.Errorf("Reuniclus #212: got %s %s %d %v, want matched 647309 Holofoil", got.Status, got.Reason,
			got.ProductID, got.Candidates)
	}
	// A sticker of no collection is still refused. Written for the test.
	got = p.Match(stated("2026 Pokemon 30th Celebration Sticker Alolan Exeggutor #94 CGC 10", "094", 2026))
	if got.Status != Rejected || got.Reason != ReasonNonSetProduct {
		t.Errorf("a sticker: got %s %s, want rejected non_set_product", got.Status, got.Reason)
	}
}

func TestPokemonHouseBoxWordingsNamePromoBoxes(t *testing.T) {
	// Each house box wording names a promo box, so it is explained only where
	// the box would be.
	p := pokemon(t)
	if len(p.houseBoxes) == 0 {
		t.Fatal("the house matcher holds no house box wordings")
	}
	for _, box := range p.houseBoxes {
		if !slices.Contains(p.boxes, box.box) {
			t.Errorf("house box %q is no promo box", box.box)
		}
	}
	_, err := p.newHouseBoxes(map[string][]string{"tech sticker box": {"tech sticker"}})
	if err == nil {
		t.Error("a house box wording naming no promo box is accepted")
	}
}

func TestPokemonMarketDoesNotReadTheHousesSeriesNumbers(t *testing.T) {
	// The marketplace's matcher holds no house series and no house box
	// wording: a seller's title keeps the verdict a matcher with none gives.
	p := pokemon(t)
	market, err := NewPokemonMarket(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(market.pokemon.houseSeries) != 0 || len(market.pokemon.houseBoxes) != 0 || market.pokemon.refusesRanges {
		t.Errorf("the marketplace's matcher holds house series %v, boxes %v or refuses ranges (%v)",
			market.pokemon.houseSeries, market.pokemon.houseBoxes, market.pokemon.refusesRanges)
	}
	bare := *p
	bare.houseSeries, bare.houseBoxes, bare.housed = nil, nil, nil
	plain, err := NewPokemonMarket(&bare)
	if err != nil {
		t.Fatal(err)
	}
	// Seller-style titles, written for the test.
	for _, title := range []string{
		"Pokemon 30th Celebration Pikachu Rare #28 Pikachu #50 PSA 10",
		"Pokemon 30th Celebration Pikachu Rare Pikachu 050/128 PSA 10",
		"Pokemon Prismatic Evolutions Play! Prize Pack #7 Budew #4 PSA 10",
		"Pokemon 30th Celebration Promo Tech Sticker Alolan Exeggutor #94 PSA 10",
		"Pokemon 30th Celebration Pikachu Rare #1-30 Pikachu PSA 10",
	} {
		r := Row{Kind: "listing", Source: "ebay", ID: "x", Game: "pokemon", Title: title}
		got, want := market.Match(r), plain.Match(r)
		if got.Status != want.Status || got.Reason != want.Reason || got.ProductID != want.ProductID ||
			!slices.Equal(got.Candidates, want.Candidates) {
			t.Errorf("%q: got %s %s %d %v, without the house series %s %s %d %v", title, got.Status, got.Reason,
				got.ProductID, got.Candidates, want.Status, want.Reason, want.ProductID, want.Candidates)
		}
		if strings.Contains(title, "#28") && got.Status == Matched {
			t.Errorf("%q: a seller's two numbers matched %d", title, got.ProductID)
		}
	}
}
