package slabtitle

import (
	"slices"
	"testing"
)

// stampedCase is one Alt row and the verdict it must end with.
type stampedCase struct {
	row  altCase
	want verdictAs
}

// expectStampedVerdicts checks each Alt row's status, reason, product,
// printing and, where given, candidates.
func expectStampedVerdicts(t *testing.T, p *Pokemon, cases []stampedCase) {
	t.Helper()
	for _, tt := range cases {
		got := p.Match(altRow(tt.row))
		want := tt.want
		if got.Status != want.status || got.Reason != want.reason || got.ProductID != want.product ||
			got.Printing != want.printing || (want.candidates != nil && !slices.Equal(got.Candidates, want.candidates)) {
			t.Errorf("%q: got %s %q %d %q %v, want %s %q %d %q %v", tt.row.title,
				got.Status, got.Reason, got.ProductID, got.Printing, got.Candidates,
				want.status, want.reason, want.product, want.printing, want.candidates)
		}
	}
}

// A stamped reissue is filed beside the plain card under the same name and
// number, its variant reading "<set> Stamped" (StampedCopies). Where the title
// names that set and says "Stamp" or "Stamped", it is the stamped copy, never
// its jumbo.
func TestPokemonReadsAStampedCopyTheTitleProves(t *testing.T) {
	expectStampedVerdicts(t, pokemon(t), []stampedCase{
		// "Stamped" names the copy whichever the plain card is, promo or not.
		{altCase{"2025 Pokemon Scarlet and Violet Black Star Promo Paldean Fates Stamped Great Tusk Ex #072", "072", 2025, "PSA", 10, 0, ""},
			verdictAs{status: Matched, product: 666591, printing: "Holofoil"}},
		{altCase{"2025 Pokemon Mega Evolution Stamped Bulbasaur #133", "133", 2025, "PSA", 10, 0, ""},
			verdictAs{status: Matched, product: 654703, printing: "Holofoil"}},
	})
}

// Paldean Fates' Great Tusk ex and Iron Treads ex promos were first packed in
// Paldean Fates products in 2024, and the stamped copies came in products of
// the same names: a title naming the set and the box cannot tell them apart,
// whatever its year, so it is refused between the two (never the jumbo).
func TestPokemonRefusesAStampedCopyTheTitleCannotTell(t *testing.T) {
	tusk, treads := []int64{538684, 666591}, []int64{538686, 666603}
	expectStampedVerdicts(t, pokemon(t), []stampedCase{
		{altCase{"2025 Pokemon Scarlet and Violet Black Star Promo Paldean Fates Tins Great Tusk Ex #072", "072", 2025, "CGC", 8, 0, ""},
			verdictAs{status: Ambiguous, reason: ReasonVariant, candidates: tusk}},
		{altCase{"2025 Pokemon Scarlet and Violet Black Star Promo Paldean Fates Tins Great Tusk Ex #072 CGC 8", "072", 2025, "CGC", 8, 0, ""},
			verdictAs{status: Ambiguous, reason: ReasonVariant, candidates: tusk}},
		{altCase{"2025 Pokemon Scarlet and Violet Black Star Promo Paldean Fates Premium Collection Iron Treads Ex #073", "073", 2025, "PSA", 10, 0, ""},
			verdictAs{status: Ambiguous, reason: ReasonVariant, candidates: treads}},
		{altCase{"2024 Pokemon Scarlet and Violet Black Star Promo Paldean Fates Tins Great Tusk Ex #072", "072", 2024, "PSA", 10, 0, ""},
			verdictAs{status: Ambiguous, reason: ReasonVariant, candidates: tusk}},
	})
}

// "Promo" of a set card whose stamped copy's set the title names proves
// neither copy: slab photos found the plain ME01 Bulbasaur #133 under Alt's
// "Mega Evolution Promo" titles and the stamped Mimikyu ex under Fanatics'
// "Journey Together Promo" one. Such a title is refused among the plain card,
// the stamped copy and any other copy sold apart (never the jumbo).
func TestPokemonRefusesASetCardCalledAPromoBesideItsStampedCopy(t *testing.T) {
	bulbasaur, mimikyu := []int64{654472, 654703}, []int64{623496, 660074}
	expectStampedVerdicts(t, pokemon(t), []stampedCase{
		{altCase{"2025 Pokemon Mega Evolution Promo Illustration Rare Bulbasaur #133", "133", 2025, "PSA", 10, 0, ""},
			verdictAs{status: Ambiguous, reason: ReasonVariant, candidates: bulbasaur}},
		{altCase{"2025 Pokemon Mega Evolution Promo Illustration Rare Bulbasaur #133 PSA 9", "133", 2025, "PSA", 9, 0, ""},
			verdictAs{status: Ambiguous, reason: ReasonVariant, candidates: bulbasaur}},
		{altCase{"2025 Pokemon Scarlet & Violet Journey Together Promo Mimikyu Ex #69 CGC 10 GEM MINT", "69", 2025, "CGC", 10, 0, ""},
			verdictAs{status: Ambiguous, reason: ReasonVariant, candidates: mimikyu}},
		{altCase{"2025 Pokemon Scarlet & Violet Journey Together Black Star Promo Reshiram Ex #030", "030", 2025, "PSA", 10, 0, ""},
			verdictAs{status: Ambiguous, reason: ReasonVariant, candidates: []int64{623457, 660436}}},
		{altCase{"2025 Pokemon Scarlet & Violet Journey Together Promo N's Reshiram #167", "167", 2025, "PSA", 10, 0, ""},
			verdictAs{status: Ambiguous, reason: ReasonVariant, candidates: []int64{623594, 624677}}},
		{altCase{"2024 Pokemon Scarlet & Violet Stellar Crown Promo Venusaur Ex #001", "001", 2024, "PSA", 10, 0, ""},
			verdictAs{status: Ambiguous, reason: ReasonVariant, candidates: []int64{567227, 648585}}},
	})
}

// A Mega Evolution card called a Mega Evolution Promo one may be the promotion
// of its name and number sold apart: refused between them. With no such copy,
// or called no promo, it is the set's card. The titles are written for the
// test in the houses' shape.
func TestPokemonRefusesASetCardCalledItsErasPromoBesideAPromoCopy(t *testing.T) {
	kyogre := []int64{654373, 670787}
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2025 Pokemon Mega Evolution Black Star Promo Holo Kyogre #34 PSA 10", Ambiguous, ReasonVariant, 0, "", kyogre},
		{"2025 Pokemon Promo 30th Celebration Holo Kyogre #34 PSA 10", Ambiguous, ReasonVariant, 0, "", kyogre},
		{"2025 Pokemon Mega Evolution Black Star Promo Holo Cinderace #28 PSA 10", Ambiguous, ReasonVariant, 0, "",
			[]int64{654367, 671307, 703850, 714565, 716728}},
		{"2025 Pokemon Mega Evolution Holo Kyogre #34 PSA 10", Matched, "", 654373, "Holofoil", nil},
		{"2025 Pokemon Mega Evolution Black Star Promo Holo Delibird #152 PSA 10", Matched, "", 654491, "Holofoil", nil},
	})
}

// A title naming no stamp family, or one giving no word the plain card cannot
// explain, keeps the plain card.
func TestPokemonKeepsThePlainCardWithoutAStampedCopysWords(t *testing.T) {
	expectStampedVerdicts(t, pokemon(t), []stampedCase{
		{altCase{"2025 Pokemon Mega Evolution Illustration Rare Bulbasaur #133", "133", 2025, "PSA", 10, 0, ""},
			verdictAs{status: Matched, product: 654472, printing: "Holofoil"}},
		{altCase{"2023 Pokemon Scarlet and Violet Black Star Promo Great Tusk Ex #072", "072", 2023, "PSA", 10, 0, ""},
			verdictAs{status: Matched, product: 538684, printing: "Holofoil"}},
		{altCase{"2025 Pokemon Scarlet & Violet Journey Together Mimikyu Ex #069", "069", 2025, "PSA", 10, 0, ""},
			verdictAs{status: Matched, product: 623496, printing: "Holofoil"}},
		// A Battle Academy deck's mark ("Eevee") is no set's name: the deck's
		// copy is never read off the card's own name.
		{altCase{"2020 Pokemon Sword & Shield Promo Holo Eevee V #SWSH065", "SWSH065", 2020, "CGC", 10, 0, ""},
			verdictAs{status: Matched, product: 220317, printing: "Holofoil"}},
	})
	// A stamp the title names beside words the stamped copy does not explain
	// stays the oddity gate's refusal.
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2025 Pokemon Scarlet and Violet Stellar Crown Promo Stamp Venusaur Ex & Blastoise Ex Premium Collection Blastoise Ex #030 PSA 10",
			Rejected, ReasonVariant, 0, "", nil},
	})
}

// "Stamped" beside other copies sold apart is undecided among them all, as
// "Promo" is: never a bare refusal that drops the candidates.
func TestPokemonLeavesAStampAmongOtherCopiesUndecided(t *testing.T) {
	eevee, latias, mewtwo := []int64{610430, 618089, 648359}, []int64{589983, 648669, 663020, 680955},
		[]int64{263772, 277678, 283785, 478252}
	expectStampedVerdicts(t, pokemon(t), []stampedCase{
		{altCase{"2025 Pokemon Prismatic Evolutions Stamped Eevee Ex #075", "075", 2025, "PSA", 10, 0, ""},
			verdictAs{status: Ambiguous, reason: ReasonVariant, candidates: eevee}},
		{altCase{"2025 Pokemon Prismatic Evolutions Promo Eevee Ex #075", "075", 2025, "PSA", 10, 0, ""},
			verdictAs{status: Ambiguous, reason: ReasonVariant, candidates: eevee}},
		{altCase{"2025 Pokemon Surging Sparks Stamped Latias Ex #076", "076", 2025, "PSA", 10, 0, ""},
			verdictAs{status: Ambiguous, reason: ReasonVariant, candidates: latias}},
		{altCase{"2022 Pokemon Brilliant Stars Stamped Mewtwo #056", "056", 2022, "PSA", 10, 0, ""},
			verdictAs{status: Ambiguous, reason: ReasonVariant, candidates: mewtwo}},
	})
}

// final keeps a stamp word only for a stamped copy of the card the title's
// number and name name, in the stamp family the title names.
func TestPokemonKeepsAStampOnlyForTheTitlesOwnStampedCopy(t *testing.T) {
	p := pokemon(t)
	pass := pokemonPass{Pokemon: p}
	readingOf := func(title, number string) *titleReading {
		r := altRow(altCase{title, number, 2025, "PSA", 10, 0, ""})
		s := pass.screen(r)
		return &titleReading{screening: s, row: r, parsed: *s.parsed}
	}
	for _, tt := range []struct {
		title, number string
		verdict       Verdict
		kept          bool
	}{
		// The title's own stamped copy, matched or among the candidates.
		{"2025 Pokemon Mega Evolution Stamped Bulbasaur #133", "133", Verdict{Status: Matched, ProductID: 654703}, true},
		{"2025 Pokemon Prismatic Evolutions Stamped Eevee Ex #075", "075",
			Verdict{Status: Ambiguous, Reason: ReasonVariant, Candidates: []int64{610430, 618089, 648359}}, true},
		// Another card's stamped copy (Great Tusk ex's), another family's
		// (Bulbasaur's is Mega Evolution's), or no stamped copy at all.
		{"2025 Pokemon Mega Evolution Stamped Bulbasaur #133", "133", Verdict{Status: Matched, ProductID: 666591}, false},
		{"2025 Pokemon Stellar Crown Stamped Bulbasaur #133", "133", Verdict{Status: Matched, ProductID: 654703}, false},
		{"2025 Pokemon Mega Evolution Stamped Bulbasaur #133", "133", Verdict{Status: Matched, ProductID: 654472}, false},
		{"2025 Pokemon Mega Evolution Stamped Bulbasaur #133", "133",
			Verdict{Status: Ambiguous, Reason: ReasonVariant, Candidates: []int64{654472, 666591}}, false},
	} {
		got := pass.final(tt.verdict, readingOf(tt.title, tt.number))
		refused := got.Status == Rejected && got.Reason == ReasonVariant && len(got.Candidates) == 0
		if refused == tt.kept {
			t.Errorf("%q with %v: got %s %q %d %v, kept want %v", tt.title, tt.verdict, got.Status, got.Reason,
				got.ProductID, got.Candidates, tt.kept)
		}
	}
}

// A promo of the Mega Evolution Promo set stays its promo; a stamp the title
// negates, or calls an error, is refused.
func TestPokemonStampedCopyLeavesPromosAndNegatedStampsAlone(t *testing.T) {
	expectStampedVerdicts(t, pokemon(t), []stampedCase{
		{altCase{"2025 Pokemon Mega Evolution Black Star Promo Ultra Premium Collection Mega Charizard X Ex #023", "023", 2025, "PSA", 9, 0, ""},
			verdictAs{status: Matched, product: 659612, printing: "Holofoil"}},
		{altCase{"2026 Pokemon Black Star Promo Mega Evolution Ascended Heroes Elite Trainer Box N's Zekrom #031", "031", 2026, "PSA", 9, 0, ""},
			verdictAs{status: Matched, product: 680480, printing: "Holofoil"}},
	})
	p := pokemon(t)
	for _, title := range []string{
		"2025 Pokemon Mega Evolution Promo No Stamp Illustration Rare Bulbasaur #133",
		"2025 Pokemon Mega Evolution Promo Non-Stamped Illustration Rare Bulbasaur #133",
		"2025 Pokemon Mega Evolution Promo Unstamped Illustration Rare Bulbasaur #133",
		"2025 Pokemon Mega Evolution Promo Stamp Error Illustration Rare Bulbasaur #133",
		"2025 Pokemon Mega Evolution Non-Stamped Bulbasaur #133",
		"2025 Pokemon Mega Evolution No Stamp Bulbasaur #133",
		"2025 Pokemon Mega Evolution Without Stamp Bulbasaur #133",
		"2025 Pokemon Scarlet and Violet Black Star Promo Paldean Fates No Stamp Great Tusk Ex #072",
	} {
		got := p.Match(altRow(altCase{title, "", 2025, "PSA", 10, 0, ""}))
		if got.Status == Matched {
			t.Errorf("%q: matched %d, want refused", title, got.ProductID)
		}
	}
}

// The marketplace reading does not read stamped copies: an invented seller's
// title the house reading would take as the stamped Bulbasaur is never matched
// to it (the marketplace's own reading leaves the two products open).
func TestPokemonMarketIgnoresStampedCopies(t *testing.T) {
	m := pokemonMarket(t)
	for _, title := range []string{
		"Bulbasaur 133/132 Mega Evolution Promo Illustration Rare PSA 10",
		"Bulbasaur 133/132 Mega Evolution Stamped PSA 10",
	} {
		got := m.Match(Row{Kind: "listing", Source: "ebay", ID: "x", Game: "pokemon", Title: title})
		if got.Status == Matched && got.ProductID == 654703 {
			t.Errorf("%q: got %s %d %v, want no stamped copy", title, got.Status, got.ProductID, got.Candidates)
		}
	}
}
