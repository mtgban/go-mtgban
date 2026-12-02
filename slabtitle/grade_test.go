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
		got := Parse(tc.title)
		if got.Score != tc.score || got.Label != tc.label {
			t.Errorf("Parse(%q) score %v label %q, want %v %q", tc.title, got.Score, got.Label, tc.score, tc.label)
		}
	}
	// The tail is kept whole for the tail gate.
	if got := Parse("2023 Pokemon Charizard ex #199 PSA Pop 3"); got.Tail != "Pop 3" {
		t.Errorf("Tail = %q, want it kept as written", got.Tail)
	}
}

// The title's grade is taken over the house's only for a disagreement the
// stored data has shown (an old-scale CGC 9.5 slab a house lists as 10); any
// other is refused, not resolved by choosing a side.
func TestReadSlabResolvesOnlyTheEvidencedDisagreement(t *testing.T) {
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
		got, refusal := readSlab(r, Parse(tc.title))
		if refusal != tc.wantRefusal || got.Reason != tc.wantVerdict || got.Grade != tc.wantGradeOut {
			t.Errorf("%s: refusal %q reason %q grade %v, want %q %q %v",
				tc.name, refusal, got.Reason, got.Grade, tc.wantRefusal, tc.wantVerdict, tc.wantGradeOut)
		}
	}
}
