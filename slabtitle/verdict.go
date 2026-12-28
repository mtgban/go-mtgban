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
// only after that very call has resolved. GradeLabel is "" or one of the
// grade label keys mtgban.SlabLabel spells (mtgban.GradeLabelGemMint, ...).

// Status is how a match ended.
type Status string

// The four ways a match ends.
const (
	// Matched: one card and one printing.
	Matched Status = "matched"
	// Ambiguous: the title leaves the card, its copy or its printing open, or
	// says something the one card left does not account for. Reason says
	// which, and Candidates lists the products left.
	Ambiguous Status = "ambiguous"
	// Rejected: the row is not a card this catalog can hold, or the nearest
	// card is not the card. Reason says which.
	Rejected Status = "rejected"
	// Unmatched: no card in the catalog fits.
	Unmatched Status = "unmatched"
)

// Reasons a verdict carries.
const (
	// ReasonLanguage: Rejected, the title names a language the reading
	// refuses; or Ambiguous, One Piece's marketplace reading of a title that
	// names none and is no grader's label line, the product its candidate.
	ReasonLanguage      = "language"
	ReasonNonSetProduct = "non_set_product"
	ReasonNotGraded     = "not_graded"
	// ReasonVariant: Rejected, the title names a copy priced apart from the
	// card (stamped, signed, misprinted); or Ambiguous, the title may mean
	// such a copy and does not settle which, or means one numbered by serial,
	// which the catalog does not price apart.
	ReasonVariant      = "variant"
	ReasonNoSetOverlap = "no_set_overlap"
	ReasonNoCard       = "no_card"
	// ReasonSeveralCards: Ambiguous, more than one product fits the title,
	// each a candidate; or Rejected, a marketplace title lists several cards
	// (a lot, or numbers naming different cards). Read it with its status.
	ReasonSeveralCards = "several_cards"
	ReasonPrinting     = "printing"
	// ReasonGradeMismatch: Rejected where the title's grader, grade or label
	// is not the house's, or the house's label is no label key or not the
	// slab's to carry; on a Matched verdict, the one disagreement readSlab
	// resolves (resolvedDisagreements) was settled by the title's grade.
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
	// ReasonNumberMismatch: the house's stated number and the title's disagree
	// and stand between the row and a match (disagreement); Candidates lists
	// what each number would have matched, if they were looked up.
	ReasonNumberMismatch = "number_mismatch"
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
	// none; a title grade that differs is taken only as readSlab resolves it,
	// and any other disagreement is Rejected with ReasonGradeMismatch.
	Grader string
	Grade  float64
	// GradeLabel is the house's label for the slab (mtgban.SlabLabel's key,
	// "" for none), filling in one the title omits; a clashing, unknown or
	// uncarriable one is Rejected with ReasonGradeMismatch.
	GradeLabel string
	// Number and Year are what the house states beside its title, "" and 0
	// for none or unreadable; the package doc says how each is read, and the
	// name, set, variant and leftover-words gates read the title either way.
	Number string
	Year   int
}

// Verdict is a matcher's answer for one row.
type Verdict struct {
	Status Status
	// ProductID and Printing name the match, set when Status is Matched. A
	// marketplace reading may set Printing on an Ambiguous verdict too: the
	// printing its title states of its one candidate.
	ProductID int64
	Printing  string
	// CardID is the catalog's id for the printing at match time, kept for
	// inspection only.
	CardID string
	// Grader, Grade and GradeLabel are the slab as readSlab reads it, empty
	// on a row refused for a grade that differs; a row refused for a grader
	// that differs keeps the house's grader and no grade.
	Grader     string
	Grade      float64
	GradeLabel string
	// Method names the rule that decided; Reason says why a row was not
	// matched, or what was odd about one that was.
	Method, Reason string
	// Score is 1 for a verdict that reached a set, 0 otherwise; stored by
	// auctionmatch.
	Score float64
	// Candidates are the products left when Status is Ambiguous, none where
	// the row was settled before any lookup.
	Candidates []int64
}
