package slabtitle

import "testing"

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
