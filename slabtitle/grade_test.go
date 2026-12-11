package slabtitle

import (
	"fmt"
	"testing"
)

// A population count is not a grade: Parse reads no score from it.
func TestParseDoesNotReadAPopulationCountAsTheScore(t *testing.T) {
	for _, tc := range []struct {
		title string
		score float64
		label string
	}{
		{"2023 Pokemon Charizard ex #199 PSA Pop 3", 0, ""},
		{"2023 Pokemon Charizard ex #199 PSA 10 GEM MT Pop 3", 10, "GEM MT"},
		{"2023 Pokemon Charizard ex #199 PSA GEM MT 10 - Pop 4", 10, "GEM MT"},
		{"2023 Pokemon Charizard ex #199 CGC 9.5 GEM MINT Pop 1 of 1", 9.5, "GEM MINT"},
		{"2023 Pokemon Charizard ex #199 PSA 9 None Higher", 9, ""},
		{"2023 Pokemon Charizard ex #199 PSA Pop 2, None Higher", 0, ""},
		{"2023 Pokemon Charizard ex #199 PSA Pop 7 with 3 higher", 0, ""},
		{"2023 Pokemon Charizard ex #199 PSA Population 3", 0, ""},
		{"2023 Pokemon Charizard ex #199 PSA Pop. 3", 0, ""},
		{"2023 Pokemon Charizard ex #199 PSA 10 Population 3", 10, ""},
		{"2023 Pokemon Charizard ex #199 PSA 10 Pop. 3", 10, ""},
		{"2023 Pokemon Charizard ex #199 PSA 10 Pop 10", 10, ""},
		{"2023 Pokemon Charizard ex #199 PSA Pop: 3", 0, ""},
		{"2023 Pokemon Charizard ex #199 PSA Pop-3", 0, ""},
		{"2023 Pokemon Charizard ex #199 PSA Pop3", 0, ""},
		{"2023 Pokemon Charizard ex #199 PSA 9 POP:3", 9, ""},
		// A name or set before the grader is not the tail.
		{"2006 Pokemon POP Series 5 Popplio #17 PSA 9", 9, ""},
	} {
		got := parseTitle(t, tc.title)
		if got.Score != tc.score || got.Label != tc.label {
			t.Errorf("Parse(%q) score %v label %q, want %v %q", tc.title, got.Score, got.Label, tc.score, tc.label)
		}
	}
	// The tail is kept whole for the tail gate.
	kept := parseTitle(t, "2023 Pokemon Charizard ex #199 PSA Pop 3")
	if kept.Tail != "Pop 3" {
		t.Errorf("Tail = %q, want it kept as written", kept.Tail)
	}
}

// The title's grade is taken over the house's only for a disagreement the
// stored data has shown (an old-scale CGC 9.5 slab a house lists as 10); any
// other is refused, not resolved by choosing a side.
func TestReadSlabResolvesOnlyTheEvidencedDisagreement(t *testing.T) {
	grades, err := parseGrades()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name         string
		grader       string
		house        float64
		title        string
		wantRefusal  string
		wantVerdict  string
		wantGradeOut float64
	}{
		{"CGC house 10, title 9.5", "CGC", 10, "2023 Pokemon Mew #1 CGC 9.5 GEM MINT", "", ReasonGradeMismatch, 9.5},
		{"PSA house 10, title 9", "PSA", 10, "2023 Pokemon Mew #1 PSA 9 MINT", ReasonGradeMismatch, "", 0},
		{"CGC house 9, title 9.5", "CGC", 9, "2023 Pokemon Mew #1 CGC 9.5 GEM MINT", ReasonGradeMismatch, "", 0},
		{"CGC house 10, title 9", "CGC", 10, "2023 Pokemon Mew #1 CGC 9", ReasonGradeMismatch, "", 0},
		{"PSA house 10, title 9.5", "PSA", 10, "2023 Pokemon Mew #1 PSA 9.5", ReasonGradeMismatch, "", 0},
		{"equal", "PSA", 10, "2023 Pokemon Mew #1 PSA 10 GEM MT", "", "", 10},
		{"house states none", "PSA", 0, "2023 Pokemon Mew #1 PSA 9 MINT", "", "", 9},
		{"title states none", "PSA", 8, "2023 Pokemon Mew #1 PSA", "", "", 8},
		{"title has only a population", "PSA", 10, "2023 Pokemon Mew #1 PSA Pop 3", "", "", 10},
	} {
		r := Row{Title: tc.title, Grader: tc.grader, Grade: tc.house}
		got, refusal := grades.readSlab(r, parseTitle(t, tc.title))
		if refusal != tc.wantRefusal || got.Reason != tc.wantVerdict || got.Grade != tc.wantGradeOut {
			t.Errorf("%s: refusal %q reason %q grade %v, want %q %q %v",
				tc.name, refusal, got.Reason, got.Grade, tc.wantRefusal, tc.wantVerdict, tc.wantGradeOut)
		}
	}
}

// Through a matcher: a population count is not a grade, so the house's is
// used with no mismatch; another disagreement is refused with no grade.
func TestPokemonReadsThePopulationNotAsAGradeAndRefusesOtherDisagreements(t *testing.T) {
	p := pokemon(t)
	r := row("1999 Pokemon Base Set Holo Clefairy #5 PSA Pop 3")
	r.Grader, r.Grade = "PSA", 10
	got := p.Match(r)
	if got.Status != Matched || got.Grade != 10 || got.Reason != "" {
		t.Errorf("Pop 3: got %s %s grade %v, want matched grade 10, no reason", got.Status, got.Reason, got.Grade)
	}
	r = row("1999 Pokemon Base Set Holo Clefairy #5 PSA 9 MINT")
	r.Grader, r.Grade = "PSA", 10
	got = p.Match(r)
	if got.Status != Rejected || got.Reason != ReasonGradeMismatch || got.Grade != 0 || got.ProductID != 0 {
		t.Errorf("PSA 10 vs 9: got %s %s grade %v product %d, want rejected grade_mismatch, no grade", got.Status, got.Reason, got.Grade, got.ProductID)
	}
}

// "Pop Series" is a real set family and "Popplio" a card: neither is a
// population wording, in the parser or the tail gate, and a set named for it
// still matches.
func TestPopSeriesAndPopplioAreNotPopulationWordings(t *testing.T) {
	got := parseTitle(t, "2006 Pokemon POP Series 3 Holo Ho-Oh Ex #17 PSA 9")
	if got.Score != 9 || got.Body != "POP Series 3 Holo Ho-Oh Ex #17" {
		t.Errorf("Parse: score %v body %q, want 9 and the whole set and card", got.Score, got.Body)
	}
	words, err := readGradeWords()
	if err != nil {
		t.Fatal(err)
	}
	// In a tail, only a count after the word is a population.
	kept := words.tailWords("9 Pop Series Popplio", 9)
	if kept != "pop series popplio" {
		t.Errorf("tailWords kept %q, want the words that are no count", kept)
	}
	kept = words.tailWords("9 Population 3", 9)
	if kept != "" {
		t.Errorf("tailWords kept %q of a population count", kept)
	}
	r := row("2006 Pokemon POP Series 3 Holo Ho-Oh Ex #17 PSA 9")
	r.Grader, r.Grade = "PSA", 9
	m := pokemon(t).Match(r)
	if m.Status != Matched || m.ProductID != 97809 || m.Grade != 9 || m.Reason != "" {
		t.Errorf("got %s %s product %d grade %v, want matched 97809 grade 9", m.Status, m.Reason, m.ProductID, m.Grade)
	}
}

// A row refused for a grade that differs carries no grader, grade or label,
// in any game.
func TestAGradeDisagreementRefusalStoresNoSlab(t *testing.T) {
	g := row("2025 Gundam Card Game Newtype Rising LR+ Gundam Deathscythe #GD01-025 CGC 9 MINT")
	g.Grader, g.Grade = "CGC", 10
	pk := row("1999 Pokemon Base Set Holo Clefairy #5 PSA 9 MINT")
	pk.Grader, pk.Grade = "PSA", 10
	for name, got := range map[string]Verdict{"gundam": gundam(t).Match(g), "pokemon": pokemon(t).Match(pk)} {
		if got.Status != Rejected || got.Reason != ReasonGradeMismatch || got.Grader != "" || got.Grade != 0 || got.GradeLabel != "" {
			t.Errorf("%s: got %s %s grader %q grade %v label %q, want rejected grade_mismatch with no slab",
				name, got.Status, got.Reason, got.Grader, got.Grade, got.GradeLabel)
		}
	}
	grades, err := parseGrades()
	if err != nil {
		t.Fatal(err)
	}
	verdict, refusal := grades.readSlab(Row{Grader: "PSA", Grade: 10}, parseTitle(t, "2023 Pokemon Mew #1 PSA 9 MINT"))
	if refusal != ReasonGradeMismatch || verdict.Grader != "" || verdict.Grade != 0 || verdict.GradeLabel != "" {
		t.Errorf("readSlab handed back %+v with %q, want empty and grade_mismatch", verdict, refusal)
	}
}

// The house's grade label (Row.GradeLabel, the crawl's grade_label) is read as
// its grader and grade are: it fills in a label the title does not state, and a
// title stating another label, or a label no verdict stores, is refused with no
// slab, so no row is filed under a label neither the title nor the house gives.
func TestReadSlabReadsTheHousesGradeLabel(t *testing.T) {
	grades, err := parseGrades()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		title       string
		grader      string
		grade       float64
		label       string
		wantRefusal string
		wantSlab    string
	}{
		// Alt's sale titles carry no grade words; its grade_label is the slab's.
		{"black label stated by the house alone", "1999 Pokemon Game Holo Venusaur #15", "BGS", 10,
			"blackLabel", "", "BGS 10 blackLabel"},
		{"pristine stated by the house alone", "1999 Pokemon Game Holo Venusaur #15", "CGC", 10,
			"pristine", "", "CGC 10 pristine"},
		{"gem mint stated by the house alone", "1999 Pokemon Game Holo Venusaur #15", "PSA", 10,
			"gemMint", "", "PSA 10 gemMint"},
		{"perfect stated by the house alone", "1999 Pokemon Game Holo Venusaur #15", "CGC", 10,
			"perfect", "", "CGC 10 perfect"},
		{"title and house agree on pristine", "1999 Pokemon Game Holo Venusaur #15 CGC PRI", "CGC", 10,
			"pristine", "", "CGC 10 pristine"},
		{"title and house agree on black label", "1999 Pokemon Game Holo Venusaur #15 BGS 10 Black Label", "BGS", 10,
			"blackLabel", "", "BGS 10 blackLabel"},
		{"title black label, house pristine", "1999 Pokemon Game Holo Venusaur #15 BGS 10 Black Label", "BGS", 10,
			"pristine", ReasonGradeMismatch, ""},
		{"title pristine, house black label", "1999 Pokemon Game Holo Venusaur #15 BGS 10 PRISTINE", "BGS", 10,
			"blackLabel", ReasonGradeMismatch, ""},
		{"title gem mint, house pristine", "1999 Pokemon Game Holo Venusaur #15 CGC 10 GEM MINT", "CGC", 10,
			"pristine", ReasonGradeMismatch, ""},
		// A label no verdict stores is not read as another one, nor dropped.
		{"unknown house label", "1999 Pokemon Game Holo Venusaur #15", "BGS", 10,
			"goldLabel", ReasonGradeMismatch, ""},
		{"house label in another spelling", "1999 Pokemon Game Holo Venusaur #15", "BGS", 10,
			"Black Label", ReasonGradeMismatch, ""},
		{"unknown house label beside the title's own", "1999 Pokemon Game Holo Venusaur #15 CGC PRI", "CGC", 10,
			"PRI", ReasonGradeMismatch, ""},
		// A label the slab's grader does not print, or its grade cannot carry.
		{"black label on a PSA", "1999 Pokemon Game Holo Venusaur #15", "PSA", 10,
			"blackLabel", ReasonGradeMismatch, ""},
		{"pristine on a CGC 9", "1999 Pokemon Game Holo Venusaur #15", "CGC", 9,
			"pristine", ReasonGradeMismatch, ""},
		{"black label on a BGS 9.5", "1999 Pokemon Game Holo Venusaur #15", "BGS", 9.5,
			"blackLabel", ReasonGradeMismatch, ""},
		{"perfect on a BGS", "1999 Pokemon Game Holo Venusaur #15", "BGS", 10,
			"perfect", ReasonGradeMismatch, ""},
		{"pristine on a BGS 10", "1999 Pokemon Game Holo Venusaur #15", "BGS", 10,
			"pristine", "", "BGS 10 pristine"},
		{"pristine on an SGC 10", "1999 Pokemon Game Holo Venusaur #15", "SGC", 10,
			"pristine", "", "SGC 10 pristine"},
		{"gem mint on a BGS 9.5", "1999 Pokemon Game Holo Venusaur #15", "BGS", 9.5,
			"gemMint", "", "BGS 9.5 gemMint"},
		{"gem mint on a PSA 9", "1999 Pokemon Game Holo Venusaur #15", "PSA", 9,
			"gemMint", ReasonGradeMismatch, ""},
		// No house label: the title's, as before.
		{"no label anywhere", "1999 Pokemon Game Holo Venusaur #15", "BGS", 10, "", "", "BGS 10"},
		{"the title's label alone", "1999 Pokemon Game Holo Venusaur #15 CGC 10 PRISTINE", "CGC", 10, "", "",
			"CGC 10 pristine"},
	} {
		r := Row{Title: tc.title, Grader: tc.grader, Grade: tc.grade, GradeLabel: tc.label}
		got, refusal := grades.readSlab(r, parseTitle(t, tc.title))
		if refusal != tc.wantRefusal || slabOf(got) != tc.wantSlab || got.Reason != "" {
			t.Errorf("%s: refusal %q slab %q reason %q, want %q %q no reason",
				tc.name, refusal, slabOf(got), got.Reason, tc.wantRefusal, tc.wantSlab)
		}
	}
}

// The one disagreement readSlab resolves, an old-scale CGC "9.5 GEM MINT" slab
// a house lists as 10, stays resolved for the title's grade where the house
// states no label or the title's own (gemMint fits a 9.5); a house label the
// title contradicts refuses it.
func TestReadSlabResolvesTheOldScaleCGCWithTheHousesLabel(t *testing.T) {
	grades, err := parseGrades()
	if err != nil {
		t.Fatal(err)
	}
	title := "2023 Pokemon Mew #1 CGC 9.5 GEM MINT"
	for _, tc := range []struct {
		label, wantRefusal, wantReason, wantSlab string
	}{
		{"", "", ReasonGradeMismatch, "CGC 9.5 gemMint"},
		{"gemMint", "", ReasonGradeMismatch, "CGC 9.5 gemMint"},
		{"pristine", ReasonGradeMismatch, "", ""},
	} {
		r := Row{Title: title, Grader: "CGC", Grade: 10, GradeLabel: tc.label}
		got, refusal := grades.readSlab(r, parseTitle(t, title))
		if refusal != tc.wantRefusal || got.Reason != tc.wantReason || slabOf(got) != tc.wantSlab {
			t.Errorf("house label %q: refusal %q reason %q slab %q, want %q %q %q",
				tc.label, refusal, got.Reason, slabOf(got), tc.wantRefusal, tc.wantReason, tc.wantSlab)
		}
	}
}

// A grader prints only the grades it issues: PSA has no 9.5 (its half grades
// run 1.5 to 8.5, then 9 and 10), so a "PSA 9.5" is a house's wrong grader, in
// the title or in its fields, and the row is refused with no slab. Every other
// grader's half grades read as they did.
func TestReadSlabRefusesAGradeItsGraderDoesNotIssue(t *testing.T) {
	grades, err := parseGrades()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, title, grader string
		grade               float64
		wantRefusal         string
		wantSlab            string
	}{
		{"PSA 9.5 from the title", "2023 Pokemon Mew #1 PSA 9.5 GEM MINT", "", 0, ReasonGradeMismatch, ""},
		{"PSA 9.5 from the title, house agrees", "2023 Pokemon Mew #1 PSA 9.5", "PSA", 9.5, ReasonGradeMismatch, ""},
		{"PSA 9.5 from the house's fields", "2023 Pokemon Mew #1", "PSA", 9.5, ReasonGradeMismatch, ""},
		{"PSA/DNA 9.5 from the title", "2023 Pokemon Mew #1 PSA/DNA 9.5", "", 0, ReasonGradeMismatch, ""},
		{"PSA 8.5", "2023 Pokemon Mew #1 PSA 8.5 NM-MT+", "", 0, "", "PSA 8.5"},
		{"PSA 9", "2023 Pokemon Mew #1 PSA 9 MINT", "", 0, "", "PSA 9"},
		{"PSA 10", "2023 Pokemon Mew #1 PSA 10 GEM MINT", "", 0, "", "PSA 10 gemMint"},
		{"PSA 9 from the house's fields", "2023 Pokemon Mew #1", "PSA", 9, "", "PSA 9"},
		{"BGS 9.5", "2023 Pokemon Mew #1 BGS 9.5 GEM MINT", "", 0, "", "BGS 9.5 gemMint"},
		{"CGC 9.5", "2023 Pokemon Mew #1 CGC 9.5 GEM MINT", "", 0, "", "CGC 9.5 gemMint"},
		{"SGC 9.5", "2023 Pokemon Mew #1 SGC 9.5", "", 0, "", "SGC 9.5"},
		{"TAG 9.5", "2023 Pokemon Mew #1 TAG 9.5", "", 0, "", "TAG 9.5"},
	} {
		r := Row{Title: tc.title, Grader: tc.grader, Grade: tc.grade}
		got, refusal := grades.readSlab(r, parseTitle(t, tc.title))
		if refusal != tc.wantRefusal || slabOf(got) != tc.wantSlab {
			t.Errorf("%s: refusal %q slab %q, want %q %q", tc.name, refusal, slabOf(got), tc.wantRefusal, tc.wantSlab)
		}
		if tc.wantRefusal != "" && fmt.Sprintf("%#v", got) != fmt.Sprintf("%#v", Verdict{}) {
			t.Errorf("%s: handed back %+v, want an empty verdict", tc.name, got)
		}
	}
	// The old-scale CGC "9.5 GEM MINT" slab a house lists as 10 still resolves.
	title := "2023 Pokemon Mew #1 CGC 9.5 GEM MINT"
	got, refusal := grades.readSlab(Row{Title: title, Grader: "CGC", Grade: 10}, parseTitle(t, title))
	if refusal != "" || got.Reason != ReasonGradeMismatch || slabOf(got) != "CGC 9.5 gemMint" {
		t.Errorf("old-scale CGC: refusal %q reason %q slab %q", refusal, got.Reason, slabOf(got))
	}
}
