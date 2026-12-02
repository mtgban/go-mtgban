package slabtitle

import (
	"slices"
	"testing"
)

// A title that names no variant says nothing of which copy it is. Two stored
// rows matched by onepiece-3 to the plain card were the parallel, by the
// houses' own slab photos: Goldin's Nami, whose Beckett label reads
// "#OP01016 NAMI R PAR" (its page address kept the "r-par" the title
// dropped), and Fanatics' Zoro, whose PSA label reads "RORONOA ZORO
// ALTERNATE ART". Such a title is the plain card only where the set it
// names holds no other copy of the number; else it is refused with them.
func TestOnePieceASilentTitleIsNotThePlainCopy(t *testing.T) {
	o := onePiece(t)
	for _, tt := range []struct {
		row  Row
		want []int64
	}{
		{Row{Kind: "sale", Source: "goldin", Title: "2022 One Piece Romance Dawn #OP01-016 Nami - BGS GEM MT 9.5"},
			[]int64{454534, 454536}},
		{Row{Kind: "sale", Source: "fanatics", Grader: "PSA", Grade: 10, Number: "OP01-025",
			Title: "2022 One Piece Romance Dawn SR Roronoa Zoro #OP01-025 PSA 10 GEM MINT"}, []int64{453510, 453511}},
		// A rarity word does not settle it: every copy of a number carries
		// the same rarity.
		{Row{Title: "2022 One Piece Romance Dawn R #OP01-016 Nami - BGS PRISTINE 10"}, []int64{454534, 454536}},
		{Row{Title: "2025 One Piece A Fist Of Divine Speed SEC Monkey D. Luffy #OP11-118 PSA 9 MINT"},
			[]int64{632497, 632498, 632499}},
	} {
		got := o.Match(tt.row)
		if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, tt.want) {
			t.Errorf("%q: got %s %s %d %v, want ambiguous variant %v", tt.row.Title, got.Status, got.Reason,
				got.ProductID, got.Candidates, tt.want)
		}
	}
	checkOnePiece(t, o, []onePieceCase{
		// Starter Deck 2 holds Kid's ST02-013 as one product: silence is that.
		{"2022 One Piece Starter Deck Worst Generation SR Eustass \"Captain\" Kid #ST02-013 CGC 10 GEM MINT", Matched, 288261, "Foil", ""},
		// A variant word still names its product.
		{"2023 One Piece Pillars of Strength Alternate Art Nami #OP03-040 PSA 10", Matched, 498254, "Foil", ""},
		{"2022 One Piece Romance Dawn L PAR #OP01-060 Donquixote Doflamingo - BGS PRISTINE/Black Label 10", Matched, 454586, "Foil", ""},
	})
}

// The copies counted include those TCGplayer does not sell: Starter Deck 3
// holds Doflamingo's ST03-009 as the plain card and an Alpha pre-errata
// printing with no product id, so a silent title cannot be told from that
// printing; only the product with an id is listed.
func TestOnePieceCountsCopiesWithNoProductID(t *testing.T) {
	got := onePiece(t).Match(row("2022 One Piece Starter Deck The Seven Warlords of the Sea Donquixote Doflamingo #ST03-009 PSA 10"))
	if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, []int64{288279}) {
		t.Errorf("got %s %s %d %v, want ambiguous variant [288279]", got.Status, got.Reason, got.ProductID, got.Candidates)
	}
}

// A title silent on a label word a sibling carries says nothing of which
// copy it is either: the same set holds the copy with that label and the
// one with more ("Finalist Ver.", "Winner", a pre-errata printing), and the
// houses leave the extra words off as they leave a variant off. A variant
// word more is such a word too: "Alternate Art" names no copy beside the
// manga copy that is an alternate art as well, since the houses write it on
// manga copies (onepiece-6).
func TestOnePieceASilentLabelWordIsNoCopyInParticular(t *testing.T) {
	o := onePiece(t)
	for title, want := range map[string][]int64{
		"2025 One Piece CS 25-26 Event Pack #OP05-067 Zoro-Juurou - PSA GEM MT 10":                        {649618, 649663},
		"2026 One Piece Release Event Tournament Promo Monkey D. Luffy #P-135 CGC 10 PRISTINE":            {697483, 697484},
		"2022 One Piece Romance Dawn Alternate Art Nami #OP01-016 PSA 10":                                 {454536},
		"2022 One Piece Romance Dawn Alternate Art Monkey D. Luffy #OP01-003 BGS 10":                      {453506},
		"2023 One Piece Awakening Of The New Era Alternate Art #OP05-119 Monkey D. Luffy - PSA GEM MT 10": {527026, 530122},
	} {
		got := o.Match(row(title))
		if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, want) {
			t.Errorf("%q: got %s %s %d %v, want ambiguous variant %v", title, got.Status, got.Reason, got.ProductID, got.Candidates, want)
		}
	}
	checkOnePiece(t, o, []onePieceCase{
		{"2025 One Piece CS 25-26 Event Pack Finalist #OP05-067 Zoro-Juurou - PSA GEM MT 10", Matched, 649663, "Foil", ""},
	})
}
