package slabtitle

import (
	"fmt"
	"slices"
	"testing"
)

// The houses name the Mega Evolution Promo set (MEP) in words of their own:
// "Mega Evolution Black Star Promo(s)", "Mega Black Star Promo", "Promo 30th
// Celebration", "30th Celebration First Partner Illustration" and a run
// together "30th CelebrationPromo". "30th Celebration" alone is the name of
// another set (ME: 30th Celebration), and "30th Celebration Classic" of its
// Classic Collection, so only these whole wordings are read as the promo set.
// Every title below is a real Alt or Fanatics Collect title of November and
// December 2026, with the number and year the house stated beside it; Alt's
// Shining Celebi title is given the grade Alt states apart, and the title with
// no number loses the one Fanatics stated.

func TestPokemonReadsTheHousesWordingsOfTheMegaEvolutionPromoSet(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct {
		title, number string
		year          int
		product       int64
	}{
		{"2026 Pokemon Mega Evolution Black Star Promo Tin Mega Charizard X EX #29 CGC 9 MINT", "029", 0, 680639},
		// Sobble #54 is also a Sword & Shield card and a Blister Exclusives
		// Cosmos Holo; the promo set's wording rules both out.
		{"2026 Pokemon Mega Evolution Black Star Promos First Partner Illustration Collection Series 2 Sobble #54 PSA 10", "54", 2026, 699878},
		{"2025 Pokemon Mega Black Star Promo Ultra Premium Coll. MA Mega Charizard X EX #23 CGC 10 GEM", "023", 2025, 659612},
		// Drifblim #6 is sold only as a Cosmos Holo, which the title says.
		{"2025 Pokemon Mega Evolution Black Star Promo Cosmos Holo Drifblim #6 CGC 10 GEM MINT", "006", 2025, 656256},
		// Alakazam #9 is sold plain and as the Pokemon Center copy the title names.
		{"2025 Pokemon Mega Evolution Black Star Promo Center ETB Full Art Alakazam #9 CGC 8 NM-MT", "009", 2025, 656261},
		{"2026 Pokemon Mega 30th Celebration First Partner Illustration S3 Full Art Sprigatito #61 CGC 10", "061", 0, 709975},
		{"2026 Pokemon Mega 30th Celebration First Partner Illustration S3 Full Art Sprigatito #61 CGC 10", "", 2026, 709975},
		{"2026 Pokemon 30th Celebration First Partner Illustration S1 Full Art Popplio #45 CGC 10", "045", 2026, 684469},
		{"2026 Pokemon Mega 30th CelebrationPromo First Partner Illustration S3 Full Art Fuecoco CGC 10", "062", 2026, 709976},
		{"2026 Pokemon Promo 30th Celebration Poster Collection Articuno #97 CGC 10 PRISTINE", "097", 2026, 713265},
	} {
		got := p.Match(stated(tt.title, tt.number, tt.year))
		if got.Status != Matched || got.ProductID != tt.product || got.Printing != finishHolofoil {
			t.Errorf("%q #%s: got %s %d %q (%s %v), want matched %d Holofoil",
				tt.title, tt.number, got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.product)
		}
	}
}

func TestPokemonKeepsRefusingAMegaEvolutionPromoTitleThatCannotTellTheCard(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct {
		name, title, number string
		year                int
		status              Status
		reason              string
	}{
		// Slowpoke #86 is sold only as a Cosmos Holo, which the title need not
		// say (TestPokemonReadsASoleFinishVariantTheTitleDoesNotName), but
		// "Pitch Black" explains nothing.
		{"Cosmos only", "2026 Pokemon Mega Evolution Black Star Promo Pitch Black Slowpoke #86 CGC 9 MINT", "", 2026,
			Ambiguous, ReasonUnexplained},
		// Pikachu #93 is sold plain and as the Winner copy; "Worlds
		// Celebration" explains neither.
		{"unexplained", "2026 Pokemon Mega Evolution Black Star Promo Worlds Celebration Pikachu #93 CGC 9 MINT", "093", 2026,
			Ambiguous, ReasonUnexplained},
		// Nidorina #101 is sold as the Elite Trainer Box copy and the Pokemon
		// Center one.
		{"two copies", "2026 Pokemon Promo 30th Celebration ETB Full Art Nidorina #101 CGC 9 MINT", "101", 2026,
			Ambiguous, ReasonSeveralCards},
		// With no number anywhere, the name alone does not pick the card.
		{"no number", "2026 Pokemon Mega 30th Celebration First Partner Illustration S1 Full Art Charmander CGC 8.5", "", 2026,
			Unmatched, ReasonNoCard},
		// "30th Celebration" alone is the 30th Celebration set and its Classic
		// Collection, never the promo set: Shining Celebi #106 is a Classic
		// Collection card (the promo set's #106 is Ditto). "30th Celebration
		// Classic" is the Classic Collection (TestPokemonReadsTheHousesWordingsOfASet).
		{"Classic Collection", "2026 Pokemon TCG 30th Celebration Shining Celebi #106 CGC 10", "106", 0,
			Rejected, ReasonNoSetOverlap},
	} {
		got := p.Match(stated(tt.title, tt.number, tt.year))
		if got.Status != tt.status || got.Reason != tt.reason {
			t.Errorf("%s: %q got %s %s %d %v, want %s %s",
				tt.name, tt.title, got.Status, got.Reason, got.ProductID, got.Candidates, tt.status, tt.reason)
		}
	}
	// Mew ex #158 is the 30th Celebration set's, a Futuristic Rare ("FUR").
	got := p.Match(stated("2026 Pokemon 30th Celebration FUR Mew Ex #158 CGC 10 GEM MINT", "158", 0))
	if got.Status != Matched || got.ProductID != 696688 {
		t.Errorf("30th Celebration FUR Mew ex #158: got %s %d (%s), want matched 696688", got.Status, got.ProductID, got.Reason)
	}
	// The Classic Collection keeps its own cards.
	got = p.Match(row("2026 Pokemon 30th Celebration Classic Collection Holo Charizard #4 CGC 10 GEM MINT"))
	if got.Status != Matched || got.ProductID != 714372 {
		t.Errorf("Classic Collection Charizard #4: got %s %d (%s), want matched 714372", got.Status, got.ProductID, got.Reason)
	}
}

func TestPokemonMarketDoesNotReadTheHousesMegaEvolutionPromoWordings(t *testing.T) {
	// The house wordings are the house reading's: a seller's title keeps the
	// marketplace reading's verdict, which these wordings would change.
	p := pokemon(t)
	market, err := NewPokemonMarket(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{
		"Mega Evolution Black Star Promo Piplup 042 Holo PSA 10",
		"Mega Evolution Black Star Promo Tin Mega Charizard Y ex 030 PSA 9",
	} {
		got := market.Match(Row{Kind: "listing", Source: "ebay", ID: "x", Game: "pokemon", Title: title})
		if got.Status == Matched {
			t.Errorf("%q matched %d", title, got.ProductID)
		}
	}
}

func TestPokemonMarketHoldsNoHouseAlias(t *testing.T) {
	// The marketplace reads a numberless title the house's way (houseReading)
	// with a matcher of its own that holds no house alias: by construction,
	// not because no seller's title happens to hold a house's wording.
	p := pokemon(t)
	if len(p.houseAliases) == 0 {
		t.Fatal("the house matcher holds no house alias")
	}
	market, err := NewPokemonMarket(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(market.pokemon.houseAliases) != 0 {
		t.Errorf("the marketplace's matcher holds house aliases %v", market.pokemon.houseAliases)
	}
	if len(p.houseAliases) == 0 {
		t.Error("building the marketplace took the house matcher's aliases")
	}
	bare := *p
	bare.houseAliases = nil
	unaliased, err := NewPokemonMarket(&bare)
	if err != nil {
		t.Fatal(err)
	}
	// Seller-style titles, written for the test, with no collector number
	// and a house's wording of the Mega Evolution Promo set.
	for _, title := range []string{
		"Pokemon Promo 30th Celebration Kyogre Holo PSA 10",
		"Mega Evolution Black Star Promo Tin Mega Charizard X ex PSA 9",
		"30th Celebration First Partner Illustration S1 Piplup Full Art CGC 10",
	} {
		r := Row{Kind: "listing", Source: "ebay", ID: "x", Game: "pokemon", Title: title}
		got, want := market.Match(r), unaliased.Match(r)
		if got.Status != want.Status || got.Reason != want.Reason || got.ProductID != want.ProductID ||
			!slices.Equal(got.Candidates, want.Candidates) {
			t.Errorf("%q: got %s %s %d %v, without the house aliases %s %s %d %v", title,
				got.Status, got.Reason, got.ProductID, got.Candidates, want.Status, want.Reason, want.ProductID, want.Candidates)
		}
	}
}

func TestPokemonHouseAliasCostsNoMatch(t *testing.T) {
	// "Promo 30th Celebration" is the houses' wording of the promo set, and
	// also how a house may title a card of ME: 30th Celebration or its
	// Classic Collection. A title is read with and without the house aliases;
	// a match only the plain reading makes stands. The titles are written for
	// the test in the houses' shape.
	p := pokemon(t)
	for _, tt := range []struct {
		title   string
		product int64
	}{
		{"2026 Pokemon Promo 30th Celebration Pikachu #25 CGC 10", 712935},
		{"2026 Pokemon Promo 30th Celebration Greninja ex #21 CGC 10", 696676},
		{"2026 Pokemon Promo 30th Celebration Victini #13 CGC 10", 696830},
		{"2026 Pokemon Promo 30th Celebration Lucario #83 CGC 10", 716479},
		{"2026 Pokemon Promo 30th Celebration Moltres #11 CGC 10", 716445},
		{"2026 Pokemon Promo 30th Celebration Mew ex #158 CGC 10", 696688},
		{"2026 Pokemon Promo 30th Celebration Umbreon ex #92 CGC 10", 696835},
		{"2026 Pokemon Promo 30th Celebration Espeon ex #70 CGC 10", 696834},
		{"2026 Pokemon Promo 30th Celebration Sylveon ex #71 CGC 10", 696677},
		{"2026 Pokemon Promo 30th Celebration Classic Collection Charizard #4 CGC 10", 714372},
		{"2026 Pokemon Promo 30th Celebration Classic Collection Pikachu #58 CGC 10", 716194},
		// The other way: the promo set's own 30th Celebration promos, real
		// Alt titles, still read as the promo set's.
		{"2026 Pokemon Promo 30th Celebration Tech Sticker Collection Lucario #95 CGC 10 GEM MINT", 713263},
		{"2026 Pokemon Promo 30th Celebration Poster Collection Zapdos #98 CGC 9 MINT", 713266},
		{"2026 Pokemon Mega Promo 30th Celebration Box/Tin Greninja Ex #99 CGC 10 GEM MINT", 713268},
		// Documented, not endorsed: the promo set's Kyogre #117, whose name
		// and number agree though the catalog marks it no 30th Celebration promo.
		{"2026 Pokemon Promo 30th Celebration Kyogre #117 PSA 10", 731799},
	} {
		got := p.Match(row(tt.title))
		if got.Status != Matched || got.ProductID != tt.product {
			t.Errorf("%q: got %s %s %d %v, want matched %d",
				tt.title, got.Status, got.Reason, got.ProductID, got.Candidates, tt.product)
		}
	}
}

func TestPokemonTwoReadingsOfTwoCardsAreAmbiguous(t *testing.T) {
	slab := Verdict{Grader: "CGC", Grade: 10, Method: methodNumberNameSet, Score: 1}
	matched := func(product int64, printing string) Verdict {
		v := slab
		v.Status, v.ProductID, v.Printing, v.CardID = Matched, product, printing, "card"
		return v
	}
	refused := answer(slab, Rejected, ReasonNoSetOverlap)
	for _, tt := range []struct {
		name               string
		withAliases, plain Verdict
		status             Status
		reason             string
		product            int64
		candidates         []int64
	}{
		{"house reading only", matched(1, finishHolofoil), refused, Matched, "", 1, nil},
		{"plain reading only", refused, matched(2, finishHolofoil), Matched, "", 2, nil},
		{"one card both ways", matched(1, finishHolofoil), matched(1, finishHolofoil), Matched, "", 1, nil},
		{"two cards", matched(1, finishHolofoil), matched(2, finishHolofoil), Ambiguous, ReasonSeveralCards, 0,
			[]int64{1, 2}},
		// One product in two printings is open on its printing, as the rest of
		// the reader says.
		{"two printings", matched(1, finishHolofoil), matched(1, finishNormal), Ambiguous, ReasonPrinting, 0,
			[]int64{1}},
		{"neither", refused, answer(slab, Unmatched, ReasonNoCard), Rejected, ReasonNoSetOverlap, 0, nil},
		// Where neither matched, a reading left open among cards says more
		// than a refusal: where only the plain reading is, its candidates
		// stand. Where both are open, the house reading answers.
		{"neither, the plain open", refused, ambiguous(slab, ReasonUnexplained, []int64{3}), Ambiguous,
			ReasonUnexplained, 0, []int64{3}},
		{"neither, the house reading open", ambiguous(slab, ReasonUnexplained, []int64{3}),
			answer(slab, Unmatched, ReasonNoCard), Ambiguous, ReasonUnexplained, 0, []int64{3}},
		{"neither, both open", ambiguous(slab, ReasonYear, []int64{3}), ambiguous(slab, ReasonUnexplained, []int64{4}),
			Ambiguous, ReasonYear, 0, []int64{3}},
		{"neither, the house reading open on nothing", ambiguous(slab, ReasonUnexplained, nil),
			ambiguous(slab, ReasonUnexplained, []int64{4}), Ambiguous, ReasonUnexplained, 0, []int64{4}},
	} {
		got := eitherReading(tt.withAliases, tt.plain)
		if got.Status != tt.status || got.Reason != tt.reason || got.ProductID != tt.product ||
			!slices.Equal(got.Candidates, tt.candidates) || got.Grader != "CGC" {
			t.Errorf("%s: got %s %s %d %v %s", tt.name, got.Status, got.Reason, got.ProductID, got.Candidates, got.Grader)
		}
		if got.Status != Matched && (got.Printing != "" || got.CardID != "") {
			t.Errorf("%s: a refusal keeps printing %q and card %q", tt.name, got.Printing, got.CardID)
		}
	}
}

func TestPokemonNoMegaPromoCardIsA30thCelebrationCard(t *testing.T) {
	// A title saying "Promo 30th Celebration" is read as the promo set (MEP)
	// and as ME: 30th Celebration or its Classic Collection, so a card of
	// both, of one name and number, would read two ways at once.
	p := pokemon(t)
	celebration := map[string]bool{"30C": true, "30C-24837": true, "30TH-C": true}
	var promos, others int
	var shared []string
	for number, cards := range p.byNumber {
		for _, promo := range cards {
			if promo.card.SetCode != "MEP" || promo.number != number {
				continue
			}
			promos++
			for _, other := range cards {
				if celebration[other.card.SetCode] && other.name == promo.name {
					shared = append(shared, fmt.Sprintf("MEP #%s %s and %s #%s", number, promo.name,
						other.card.SetCode, other.card.Number))
				}
			}
		}
		for _, card := range cards {
			if celebration[card.card.SetCode] {
				others++
			}
		}
	}
	if promos == 0 || others == 0 {
		t.Fatalf("the catalog holds %d MEP cards and %d 30th Celebration ones: a set code moved", promos, others)
	}
	if len(shared) > 0 {
		slices.Sort(shared)
		t.Errorf("a Mega Evolution Promo card shares its name and number with a 30th Celebration card: %v. "+
			"Re-check the \"30th Celebration\" house_aliases in data/pokemon_aliases.json: a title of such a card "+
			"now reads as both, and is refused as ambiguous (eitherReading), where one of them may be right.", shared)
	}
}
