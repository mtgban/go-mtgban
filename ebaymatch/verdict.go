package ebaymatch

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/slabtitle"
)

// The kinds of verdict ebaymatchmodel holds: one per graded card listing, one
// per eBay product (an epid) shared by every listing of it, and one per sealed
// listing (RunSealed), which Effective and the listing readers never select.
const (
	KindListing = "listing"
	KindProduct = "product"
	KindSealed  = "sealed"
)

// Verdict is one row of ebaymatchmodel.
type Verdict struct {
	Kind, ItemID string
	Status       slabtitle.Status
	// ProductID is 0 when the column is NULL.
	ProductID int64
	// Printing is a matched verdict's printing; an ambiguous listing's
	// verdict carries the printing its title states, "" for none.
	Printing       string
	CardID         string
	Grader         string
	Grade          float64
	GradeLabel     string
	Method, Reason string
	Score          float64
	Candidates     []int64
	MatcherVersion string
	DatastoreDate  time.Time
	MatchedAt      time.Time
}

// columns is the select list, in the order Scan reads it.
var columns = []string{
	"kind", "item_id", "status", "tcgplayer_product_id", "printing", "card_id", "grader", "grade", "grade_label",
	"method", "reason", "score", "candidates", "matcher_version", "datastore_date", "matched_at",
}

// VerdictColumns is the select list, in the order Scan reads it, for a table
// alias ("" for none).
func VerdictColumns(alias string) string {
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	return prefix + strings.Join(columns, ", "+prefix)
}

// Scan reads one verdict from the columns VerdictColumns lists: targets are
// the pointers to give rows.Scan, in that order, and finish, called after a
// successful scan, copies them into dest. Every column may be NULL (a LEFT
// JOIN that found nothing), in which case found is false and dest is left
// alone. The columns the table writes as NULL for what a verdict does not say
// (product, printing, card id, slab, method, reason, score, candidates) read as
// the zero value.
func Scan(dest *Verdict) (targets []any, finish func() (found bool, err error)) {
	var (
		kind, itemID, status, printing, cardID, grader, label sql.NullString
		method, reason, candidates, version                   sql.NullString
		product                                               sql.NullInt64
		grade, score                                          sql.NullFloat64
		datastoreDate, matchedAt                              sql.NullTime
	)
	targets = []any{
		&kind, &itemID, &status, &product, &printing, &cardID, &grader, &grade, &label,
		&method, &reason, &score, &candidates, &version, &datastoreDate, &matchedAt,
	}
	finish = func() (bool, error) {
		if !kind.Valid && !itemID.Valid {
			return false, nil
		}
		var ids []int64
		if candidates.Valid && candidates.String != "" {
			err := json.Unmarshal([]byte(candidates.String), &ids)
			if err != nil {
				return false, fmt.Errorf("candidates of %s %s: %w", kind.String, itemID.String, err)
			}
		}
		if len(ids) == 0 {
			ids = nil
		}
		*dest = Verdict{
			Kind: kind.String, ItemID: itemID.String, Status: slabtitle.Status(status.String),
			ProductID: product.Int64, Printing: printing.String, CardID: cardID.String,
			Grader: grader.String, Grade: grade.Float64, GradeLabel: label.String,
			Method: method.String, Reason: reason.String, Score: score.Float64, Candidates: ids,
			MatcherVersion: version.String, DatastoreDate: datastoreDate.Time, MatchedAt: matchedAt.Time,
		}
		return true, nil
	}
	return targets, finish
}

// Match is the product, printing and slab a listing may be shown under.
type Match struct {
	ProductID        int64
	Printing, CardID string
	Grader           string
	Grade            float64
	GradeLabel       string
}

// Why a listing has no match, as Effective reports it.
const (
	// NoMatchUnmatched: no verdict, or none that names a product.
	NoMatchUnmatched = "unmatched"
	// NoMatchMismatch: the listing's title and its eBay product name different products.
	NoMatchMismatch = "epid_mismatch"
	// NoMatchNoSlab: a product is known but the listing has no grader and grade.
	NoMatchNoSlab = "no_slab"
	// NoMatchRefused: the listing is not a card to show whatever its product says.
	NoMatchRefused = "refused"
)

// refusingReasons are the reasons that refuse a listing whatever its product
// says (SPECIFICATIONS.md §2.9, "Effective": the eight refusing reasons);
// deferringReasons let the product's verdict decide.
// slabtitle's Reason constants must each be in exactly one set (the test reads
// verdict.go to make sure of it).
var (
	refusingReasons = []string{
		slabtitle.ReasonLanguage, slabtitle.ReasonNotGraded, slabtitle.ReasonNoGrade,
		slabtitle.ReasonQualifiedGrade, slabtitle.ReasonGradeMismatch, slabtitle.ReasonNonSetProduct,
		slabtitle.ReasonVariant, slabtitle.ReasonSeveralCards,
	}
	deferringReasons = []string{
		slabtitle.ReasonNoCard, slabtitle.ReasonNoSetOverlap, slabtitle.ReasonPrinting,
		slabtitle.ReasonUnexplained, slabtitle.ReasonYear, slabtitle.ReasonNumberMismatch, "",
	}
)

// Effective combines a listing's verdict with the verdict of its eBay product
// into the match a page may show (SPECIFICATIONS.md §2.9, "Effective", and
// its table); either may be nil. why is "" when ok, else one of the NoMatch
// constants. It is pure: it reads its arguments and changes nothing.
//
// Where a listing matched to one product has a product verdict naming another
// the answer is NoMatchMismatch whether or not the listing has a slab, as it
// is where an ambiguous listing states a printing (its Printing) that is not
// the product verdict's.
func Effective(listing, product *Verdict) (match Match, why string, ok bool) {
	if listing == nil {
		return Match{}, NoMatchUnmatched, false
	}
	var named *Verdict // the product verdict, when it names a product
	if product != nil && product.Status == slabtitle.Matched && product.ProductID != 0 {
		named = product
	}
	// supplies: the product verdict may give a listing its title leaves open
	// the product's match (MarketplaceProductDecides: a Pokemon one); any
	// other can still refuse a listing's match, never supply one.
	supplies := named != nil && slabtitle.MarketplaceProductDecides(named.MatcherVersion)
	hasSlab := listing.Grader != "" && listing.Grade != 0
	// fromProduct is the match a product verdict gives a listing whose slab was read.
	fromProduct := func() (Match, string, bool) {
		if !hasSlab {
			return Match{}, NoMatchNoSlab, false
		}
		return Match{
			ProductID: named.ProductID, Printing: named.Printing, CardID: named.CardID,
			Grader: listing.Grader, Grade: listing.Grade, GradeLabel: listing.GradeLabel,
		}, "", true
	}

	switch listing.Status {
	case slabtitle.Matched:
		if listing.ProductID == 0 {
			return Match{}, NoMatchUnmatched, false
		}
		if named != nil && named.ProductID != listing.ProductID {
			return Match{}, NoMatchMismatch, false
		}
		// A product verdict that is ambiguous and leaves the listing's product out of its candidates rules it out.
		if product != nil && product.Status == slabtitle.Ambiguous && len(product.Candidates) > 0 &&
			!slices.Contains(product.Candidates, listing.ProductID) {
			return Match{}, NoMatchMismatch, false
		}
		if !hasSlab {
			return Match{}, NoMatchNoSlab, false
		}
		return Match{
			ProductID: listing.ProductID, Printing: listing.Printing, CardID: listing.CardID,
			Grader: listing.Grader, Grade: listing.Grade, GradeLabel: listing.GradeLabel,
		}, "", true
	case slabtitle.Ambiguous:
		// With no candidates the listing names nothing to disagree with: still
		// no match, but no mismatch either.
		if named == nil || len(listing.Candidates) == 0 {
			return Match{}, NoMatchUnmatched, false
		}
		// A product the title rules out is a mismatch, whether or not the
		// product supplies; so is a printing the title states that the
		// product's is not.
		if !slices.Contains(listing.Candidates, named.ProductID) ||
			(listing.Printing != "" && listing.Printing != named.Printing) {
			return Match{}, NoMatchMismatch, false
		}
		if !supplies {
			return Match{}, NoMatchUnmatched, false
		}
		return fromProduct()
	case slabtitle.Unmatched, slabtitle.Rejected:
		if len(listing.Candidates) > 0 {
			return Match{}, NoMatchUnmatched, false
		}
		if slices.Contains(refusingReasons, listing.Reason) {
			return Match{}, NoMatchRefused, false
		}
		if !supplies || !slices.Contains(deferringReasons, listing.Reason) {
			return Match{}, NoMatchUnmatched, false
		}
		return fromProduct()
	}
	return Match{}, NoMatchUnmatched, false
}
