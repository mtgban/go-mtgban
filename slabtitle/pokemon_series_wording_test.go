package slabtitle

import (
	"slices"
	"testing"
)

// The Mega Evolution Promo First Partner Illustration cards are MEP 037 to
// 063, one Holofoil printing each; Fanatics writes the collection's series as
// "S1" to "S3" and states the card number in its own field. The titles below
// are real Fanatics Collect titles of December 2026; the refusals pair them
// with numbers, and the bare "S1" title, written for the test.
const (
	firstPartnerPiplup    = "2026 Pokemon Mega 30th Celebration Promo First Partner Illustration S1 Full Art Piplup CGC 9"
	firstPartnerCyndaquil = "2026 Pokemon Mega 30th Celebration Promo First Partner Illustration S2 Full Art Cyndaquil CGC 9"
	firstPartnerSobble    = "2026 Pokemon Mega 30th Celebration Promo First Partner Illustration S2 Full Art Sobble CGC 9"
	firstPartnerMudkip    = "2026 Pokemon Mega 30th Celebration Promo First Partner Illustration S3 Full Art Mudkip CGC 10"
	firstPartnerQuaxly    = "2026 Pokemon Mega 30th Celebration Promo First Partner Illustration S3 Full Art Quaxly CGC 10"
	firstPartnerLitten    = "2026 Pokemon Mega Evolution Promo First Partner Illustration S1 Full Art Litten CGC 10 GEM MINT"
)

func TestPokemonReadsTheFirstPartnerSeriesAsTheSetsWording(t *testing.T) {
	// "S1" is the collection's series, a wording of the promo set, and no
	// collector number disagreeing with the stated one. Sobble 054 and Mudkip
	// 57 are numbers other sets give a Sobble and a Mudkip too; the promo
	// set's wording rules those out.
	p := pokemon(t)
	for _, tt := range []struct {
		title, number string
		product       int64
	}{
		{firstPartnerPiplup, "042", 684466},
		{firstPartnerCyndaquil, "047", 699871},
		{firstPartnerSobble, "054", 699878},
		{firstPartnerMudkip, "057", 709971},
		{firstPartnerQuaxly, "063", 709977},
		{firstPartnerLitten, "044", 684468},
	} {
		got := p.Match(stated(tt.title, tt.number, 2026))
		if got.Status != Matched || got.ProductID != tt.product || got.Printing != finishHolofoil {
			t.Errorf("%q #%s: got %s %d %q (%s %v), want matched %d Holofoil",
				tt.title, tt.number, got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.product)
		}
	}
}

func TestPokemonKeepsRefusingAFirstPartnerTitleTheNumberDoesNotName(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct {
		name string
		row  Row
	}{
		// The stated 039 is Squirtle, not the Piplup the title names.
		{"name disagrees", stated(firstPartnerPiplup, "039", 2026)},
		// With no number anywhere, the name alone does not pick the card.
		{"no number", stated(firstPartnerQuaxly, "", 2026)},
		// "S1" outside the collection's wording is still a stray number.
		{"bare S1", stated("2026 Pokemon Mega Evolution Promo S1 Full Art Piplup CGC 9", "042", 2026)},
	} {
		got := p.Match(tt.row)
		if got.Status == Matched {
			t.Errorf("%s: %q matched %d", tt.name, tt.row.Title, got.ProductID)
		}
	}
	got := p.Match(stated("2026 Pokemon Mega Evolution Promo S1 Full Art Piplup CGC 9", "042", 2026))
	if got.Status != Ambiguous || got.Reason != ReasonNumberMismatch {
		t.Errorf("bare S1: got %s %s, want ambiguous number_mismatch", got.Status, got.Reason)
	}
}

func TestPokemonStillReadsACardNumberedS1(t *testing.T) {
	// The Legendary Collection box topper Charizard is numbered S1 in the
	// catalog; its titles keep their verdict.
	p := pokemon(t)
	for _, r := range []Row{
		row("2002 Pokemon Legendary Collection Box Topper #S1 Charizard - PSA MINT 9"),
		stated("2002 Pokemon  Legendary Collection Box Topper Charizard #S1 PSA 10 GEM MINT", "S1", 2002),
	} {
		got := p.Match(r)
		if got.Status != Rejected || got.Reason != ReasonNonSetProduct {
			t.Errorf("%q: got %s %s, want rejected non_set_product", r.Title, got.Status, got.Reason)
		}
	}
}

func TestPokemonReadsOtherPromoSetsDigitsAsBefore(t *testing.T) {
	// Only a series wording (promo_set_series) is kept out of the stray
	// number: the digits of another promo set's wording still disagree with
	// a stated number, as "League Season 1" with 26 does (WOTC 26 is the
	// Snap copy of Pikachu, 03 the Movie copy of Mewtwo, 34 the Entei the
	// "3" does not number).
	p := pokemon(t)
	for _, tt := range []struct {
		title, number string
		year          int
		candidate     int64
	}{
		{"1999 Pokemon Black Star Promo League Season 1 Pikachu PSA 9", "26", 1999, 88068},
		{"2000 Pokemon Black Star Promo League Season 2 Mewtwo PSA 9", "3", 2000, 87414},
		{"2000 Pokemon Black Star Promo 3 The Movie Entei PSA 9", "34", 2000, 85270},
	} {
		got := p.Match(stated(tt.title, tt.number, tt.year))
		if got.Status != Ambiguous || got.Reason != ReasonNumberMismatch || !slices.Equal(got.Candidates, []int64{tt.candidate}) {
			t.Errorf("%q #%s: got %s %s %d %v, want ambiguous number_mismatch [%d]",
				tt.title, tt.number, got.Status, got.Reason, got.ProductID, got.Candidates, tt.candidate)
		}
	}
}

func TestPokemonRefusesAFirstPartnerSeriesTheCardIsNotOf(t *testing.T) {
	// Series 1 is MEP 037 to 045, Series 2 046 to 054 and Series 3 055 to
	// 063: Piplup 042 and Bulbasaur 037 are Series 1 cards, so a title
	// calling either another series names two cards at once.
	p := pokemon(t)
	for _, tt := range []struct {
		name string
		row  Row
		card int64
	}{
		{"stated, Series 2", stated("2026 Pokemon Mega Evolution Promo First Partner Illustration Series 2 Piplup PSA 10",
			"042", 2026), 684466},
		{"stated, S3", stated("2026 Pokemon Mega Evolution Promo First Partner Illustration S3 Bulbasaur PSA 10",
			"037", 2026), 684461},
		{"titled", row("2026 Pokemon Mega Evolution Promo First Partner Illustration S3 Bulbasaur #37 PSA 10"), 684461},
		{"titled and stated", stated("2026 Pokemon Mega Evolution Promo First Partner Illustration S3 Bulbasaur #37 PSA 10",
			"037", 2026), 684461},
	} {
		got := p.Match(tt.row)
		if got.Status != Ambiguous || got.Reason != ReasonNumberMismatch || !slices.Equal(got.Candidates, []int64{tt.card}) {
			t.Errorf("%s: %q got %s %s %d %v, want ambiguous number_mismatch [%d]",
				tt.name, tt.row.Title, got.Status, got.Reason, got.ProductID, got.Candidates, tt.card)
		}
	}
	// The series the card is of keeps its match.
	got := p.Match(row("2026 Pokemon Mega Evolution Promo First Partner Illustration S1 Bulbasaur #37 PSA 10"))
	if got.Status != Matched || got.ProductID != 684461 {
		t.Errorf("S1 Bulbasaur #37: got %s %s %d, want matched 684461", got.Status, got.Reason, got.ProductID)
	}
}

func TestPokemonSeriesNumbersAreTheSetsCards(t *testing.T) {
	// Every number a series lists is a card of its set, so a series cannot
	// name numbers the catalog does not hold.
	p := pokemon(t)
	if len(p.series) == 0 {
		t.Fatal("no promo set series read")
	}
	for _, series := range p.series {
		for _, number := range series.numbers {
			if !slices.ContainsFunc(p.byNumber[number], func(card *pokemonCard) bool { return card.set == series.set }) {
				t.Errorf("series %v: %s holds no card #%s", series.wordings, series.set, number)
			}
		}
	}
}
