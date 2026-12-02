package slabtitle

// What a verdict writes has to fit two readers that already exist.
//
// The newspaper database's auctionmatchmodel table stores a Verdict column
// for column. mtgban-website reads it back and resolves ProductID and
// Printing exactly as it does for pokemonpricetracker's rows:
//
//	b.Match(&matcher.InputCard{ID: productID, Finish: printing, Foil: printing != "Normal"})
//
// So Printing is TCGplayer's own name for the printing ("Normal", "Holofoil",
// "Reverse Holofoil", "1st Edition Holofoil"), and a matcher answers Matched
// only after that very call has resolved. GradeLabel is one of the labels
// the site knows: "", LabelGemMint, LabelPristine, LabelBlackLabel,
// LabelPerfect.

// Status is how a match ended.
type Status string

// The four ways a match ends.
const (
	// Matched: one card and one printing.
	Matched Status = "matched"
	// Ambiguous: several cards or printings are left and nothing in the
	// title tells them apart; Candidates lists the products.
	Ambiguous Status = "ambiguous"
	// Rejected: the row is not a card this catalog can hold, or the nearest
	// card is not the card. Reason says which.
	Rejected Status = "rejected"
	// Unmatched: no card in the catalog fits.
	Unmatched Status = "unmatched"
)

// Reasons a verdict carries.
const (
	ReasonLanguage      = "language"
	ReasonNonSetProduct = "non_set_product"
	ReasonNotGraded     = "not_graded"
	// ReasonVariant: Rejected, the title names a copy priced apart from the
	// card (stamped, signed, misprinted); or Ambiguous, the only product left
	// is such a copy and the title does not name it.
	ReasonVariant      = "variant"
	ReasonNoSetOverlap = "no_set_overlap"
	ReasonNoCard       = "no_card"
	ReasonSeveralCards = "several_cards"
	ReasonPrinting     = "printing"
	// ReasonGradeMismatch: Rejected, the title's grader is not the house's,
	// or the house's grade field and the grade the title writes differ in a
	// way the data does not resolve (no grader, grade or label is
	// published); or on a Matched
	// verdict, they differ in the one way it does (resolvedDisagreements: a
	// CGC slab the house lists as 10 and the title calls 9.5) and the
	// title's grade was taken.
	ReasonGradeMismatch = "grade_mismatch"
	// ReasonUnexplained: the title has words the card, its set and the
	// harmless descriptions do not account for.
	ReasonUnexplained = "unexplained_words"
	// ReasonYear: the set came out years from the title's year.
	ReasonYear = "year"
	// ReasonNoGrade: the slab carries no numeric grade (AUTH, ALTERED).
	ReasonNoGrade = "no_grade"
	// ReasonQualifiedGrade: the grade carries a qualifier such as (OC).
	ReasonQualifiedGrade = "qualified_grade"
	// ReasonNumberMismatch: the collector number the house states is not the
	// one its title carries, and the title's names a card (or the title
	// carries another number without a "#"), and the numbers are what stand
	// between the row and a match: where both end the same unmatched way for
	// another reason, that reason is given instead. Candidates lists what
	// each number would have matched.
	ReasonNumberMismatch = "number_mismatch"
)

// Grade labels the site reads.
const (
	LabelGemMint    = "gemMint"
	LabelPristine   = "pristine"
	LabelBlackLabel = "blackLabel"
	LabelPerfect    = "perfect"
)

// Row is one sale or lot to match.
type Row struct {
	// Kind is "sale" or "lot"; Source and ID name the row at its house.
	Kind, Source, ID string
	// Game is the catalog's game.
	Game string
	// Title is the house's title for the lot.
	Title string
	// Grader and Grade are the house's own fields, "" and 0 where it states
	// none and the title is the only source. A title grade that differs from
	// the house's is taken only in the one case the stored data shows (CGC
	// 10 in the house's field, 9.5 in the title: Matched with
	// ReasonGradeMismatch); in any other the row is Rejected with
	// ReasonGradeMismatch.
	Grader string
	Grade  float64
	// Number and Year are the collector number and print year the house
	// states beside its title, "" and 0 where it states none, and either is
	// ignored where it cannot be read. A stated year replaces the title's
	// for the near-year rule. A stated number supplies one the title lacks,
	// or replaces the title's where that names no card; where it disagrees
	// with a title number that names a card, or with a number the title
	// carries without a "#", the row is Ambiguous with ReasonNumberMismatch
	// (or keeps the reason both numbers end with, when they share one). The
	// name, set, variant and leftover-words gates read the title either way.
	Number string
	Year   int
}

// Verdict is a matcher's answer for one row.
type Verdict struct {
	Status Status
	// ProductID and Printing name the match, set when Status is Matched.
	ProductID int64
	Printing  string
	// CardID is the catalog's id for the printing at match time, kept for
	// inspection only.
	CardID string
	// Grader, Grade and GradeLabel are the slab as read: the house's fields
	// where it states them, the title's otherwise, and the title's grade
	// where it differs from the house's in a resolved case. They are empty on
	// a row refused for a grade that differs in any other. A row refused for
	// a grader that differs keeps the house's grader and no grade.
	Grader     string
	Grade      float64
	GradeLabel string
	// Method names the rule that decided; Reason says why a row was not
	// matched, or what was odd about one that was.
	Method, Reason string
	// Score is how well the set fit. It is 1 for every verdict that reached
	// a set, since a set is only accepted when the title spells it in full;
	// the column exists for matchers that will score partial fits.
	Score float64
	// Candidates are the products left when Status is Ambiguous.
	Candidates []int64
}
