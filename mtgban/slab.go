package mtgban

import (
	"math"
	"slices"
	"strconv"
)

// Slab is a grading service's label on one copy of a card, as the store
// lists it. Grader and Score are empty where the store does not give them;
// an entry with no Slab is a raw copy. See docs/adr/0006-graded-slabs.md.
type Slab struct {
	// Grader is one of the services in Graders.
	Grader string `json:"grader,omitempty"`

	// Score is from 1 to 10, in half steps, or zero when the store gives
	// none.
	Score float64 `json:"score,omitempty"`

	// Label is the rest of what the label says, kept as the store prints it:
	// "Pristine", "Black Label", or the whole wording of a slab the scraper
	// could not read.
	Label string `json:"label,omitempty"`

	// Cert is the certificate number the grader gave this copy, empty when
	// the store does not send one. It is text, as a number can start with
	// zeros, and names a slab only together with Grader. Two certs are two
	// copies, so a Slab holding one is no key for a grade.
	Cert string `json:"cert,omitempty"`
}

// The grade label keys a slab title's verdict stores (GradeLabel): data in
// the newspaper's database, so a key is never renamed. SlabLabel spells each.
const (
	GradeLabelGemMint    = "gemMint"
	GradeLabelPristine   = "pristine"
	GradeLabelBlackLabel = "blackLabel"
	GradeLabelPerfect    = "perfect"
)

// slabLabels spell each grade label key, and none, as a Slab's Label: a Gem
// Mint 10 is the plain score.
var slabLabels = map[string]string{
	"":                   "",
	GradeLabelGemMint:    "",
	GradeLabelPristine:   "Pristine",
	GradeLabelBlackLabel: "Black Label",
	GradeLabelPerfect:    "Perfect",
}

// SlabLabel answers a grade label key spelled as a Slab's Label ("pristine"
// is "Pristine"; "gemMint" and "" are ""), and false for a key it does not know.
func SlabLabel(key string) (string, bool) {
	label, found := slabLabels[key]
	return label, found
}

// graders are the grading services a Slab may name, in the order a list of
// slabs runs: the graders the stores name first, those with a fold table
// ahead of those without, then the two only CardTrader names.
var graders = []string{"PSA", "BGS", "CGC", "TAG", "SGC", "GRAAD", "AiGrading"}

// tablelessGraders are the graders in graders whose scale has no column in
// slabGrades, so Fold reads none of their slabs.
var tablelessGraders = []string{"TAG", "SGC"}

// Graders returns the grading services a Slab may name, in the order a list
// of slabs runs. The slice is the caller's to change.
func Graders() []string {
	return slices.Clone(graders)
}

// UnreadSlabFormat is the line a scraper logs, with the store's wording, for
// a slab it publishes as NM because it could not read it.
const UnreadSlabFormat = "unsupported slab %q, published as NM"

// UnreadSlab is the slab of a copy whose label a scraper could not read,
// keeping the store's wording, to be published as NM and logged with
// UnreadSlabFormat. A grader outside the supported ones is left out.
func UnreadSlab(grader, wording string) *Slab {
	if !slices.Contains(graders, grader) {
		grader = ""
	}
	return &Slab{Grader: grader, Label: wording}
}

// Fold reads a slab as a condition, for the singles view of it: PSA 9 is NM.
// A half point reads as the whole point below it; a slab with no score
// folds only by a label the grader's table names. It reports false for
// anything else: the scraper publishes a slab ScoredWithoutFoldTable as NM
// under its score, and any other as an UnreadSlab.
func (s Slab) Fold() (Condition, bool) {
	key := s.Label
	if s.Score > 0 {
		key = strconv.Itoa(int(s.Score))
	}
	grade, found := slabGrades[s.Grader][key]
	return grade, found
}

// ScoredWithoutFoldTable reports whether the slab carries a score from a
// grader whose scale has no fold table (TAG, SGC). Fold reads no such slab;
// its scraper publishes it as NM under its score, with nothing left to log.
// See docs/adr/0008-sgc-slabs.md.
func (s Slab) ScoredWithoutFoldTable() bool {
	return s.Score > 0 && s.GraderWithoutFoldTable()
}

// GraderWithoutFoldTable reports whether the slab's grader is one whose
// scale has no fold table (TAG, SGC), whatever the slab's score: a store
// shelf cannot grade such a slab, and only its score can.
func (s Slab) GraderWithoutFoldTable() bool {
	return slices.Contains(tablelessGraders, s.Grader)
}

// sameSlab reports whether two entries carry the same slab, or are both raw.
func sameSlab(a, b *Slab) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// valid reports whether the slab names a supported grader, or none, and a
// score in range, or none.
func (s Slab) valid() bool {
	if s.Grader != "" && !slices.Contains(graders, s.Grader) {
		return false
	}
	if s.Score == 0 {
		return true
	}
	half := s.Score * 2
	return s.Score >= 1 && s.Score <= 10 && half == math.Trunc(half)
}
