package slabtitle

import "testing"

// Goldin's title below named a Beckett 9.5 slab as PSA's; PSA has no 9.5. The
// card is Mega Evolution Perfect Order's Mega Skarmory ex (684351), which the
// title alone matches, but a slab no grader issues is not stored.
func TestPokemonRefusesAGradeThePrintedGraderDoesNotIssue(t *testing.T) {
	p := pokemon(t)
	title := "2026 Pokemon Mega Evolution Perfect Order Double Rare #055 Mega Skarmory ex - PSA GEM MINT 9.5"
	for name, r := range map[string]Row{"title alone": row(title), "house fields": {Title: title, Grader: "PSA", Grade: 9.5}} {
		got := p.Match(r)
		if got.Status != Rejected || got.Reason != ReasonGradeMismatch || got.ProductID != 0 || got.Grader != "" ||
			got.Grade != 0 || got.GradeLabel != "" {
			t.Errorf("%s: got %s %s product %d slab %q, want rejected grade_mismatch with no slab",
				name, got.Status, got.Reason, got.ProductID, slabOf(got))
		}
	}
	bgs := row("2026 Pokemon Mega Evolution Perfect Order Double Rare #055 Mega Skarmory ex - BGS GEM MINT 9.5")
	got := p.Match(bgs)
	if got.Status != Matched || got.ProductID != 684351 || slabOf(got) != "BGS 9.5 gemMint" {
		t.Errorf("BGS 9.5: got %s product %d slab %q, want matched 684351 BGS 9.5 gemMint", got.Status, got.ProductID, slabOf(got))
	}
}
