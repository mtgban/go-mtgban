package ebaymatch

import (
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/slabtitle"
)

func group(product int64, printing string, listings, titles int) listingGroup {
	return listingGroup{ProductID: product, Printing: printing, CardID: "card-" + printing, Listings: listings,
		Titles: titles}
}

func sameProductVerdict(t *testing.T, got, want slabtitle.Verdict) {
	t.Helper()
	if got.Status != want.Status || got.ProductID != want.ProductID || got.Printing != want.Printing ||
		got.CardID != want.CardID || got.Method != want.Method || got.Reason != want.Reason ||
		got.Score != want.Score || !slices.Equal(got.Candidates, want.Candidates) ||
		got.Grader != "" || got.Grade != 0 || got.GradeLabel != "" {
		t.Errorf("verdict %+v, want %+v (and no slab)", got, want)
	}
}

func TestThreeAgreeingListingsMatch(t *testing.T) {
	got := fromListings([]listingGroup{group(42, "Holofoil", 3, 2)})
	sameProductVerdict(t, got, slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 42, Printing: "Holofoil",
		CardID: "card-Holofoil", Method: methodListingsAgree, Score: 1})
}

// One seller's copies of one wrong title do not make a
// product verdict, however many there are.
func TestListingsAgreeNeedsTwoTitles(t *testing.T) {
	for _, listings := range []int{3, 4, 50} {
		got := fromListings([]listingGroup{group(42, "Holofoil", listings, 1)})
		sameProductVerdict(t, got, slabtitle.Verdict{Status: slabtitle.Unmatched, Reason: slabtitle.ReasonNoCard})
	}
}

func TestTwoAgreeingListingsDoNotMatch(t *testing.T) {
	got := fromListings([]listingGroup{group(42, "Holofoil", 2, 2)})
	sameProductVerdict(t, got, slabtitle.Verdict{Status: slabtitle.Unmatched, Reason: slabtitle.ReasonNoCard})
}

func TestADissentingListingMakesItAmbiguousWithBothCandidates(t *testing.T) {
	got := fromListings([]listingGroup{group(42, "Holofoil", 3, 3), group(77, "Normal", 1, 1)})
	sameProductVerdict(t, got, slabtitle.Verdict{Status: slabtitle.Ambiguous, Candidates: []int64{42, 77},
		Reason: slabtitle.ReasonSeveralCards})
}

func TestSameProductTwoPrintingsIsAmbiguousForPrinting(t *testing.T) {
	got := fromListings([]listingGroup{group(42, "Holofoil", 3, 3), group(42, "Reverse Holofoil", 1, 1)})
	sameProductVerdict(t, got, slabtitle.Verdict{Status: slabtitle.Ambiguous, Candidates: []int64{42},
		Reason: slabtitle.ReasonPrinting})
}

// Three products, two printings of one: every product is a candidate once,
// and the products differ.
func TestEveryGroupsProductIsACandidateOnce(t *testing.T) {
	got := fromListings([]listingGroup{
		group(42, "Holofoil", 1, 1), group(42, "Normal", 1, 1), group(77, "Normal", 5, 4), group(9, "Normal", 1, 1),
	})
	sameProductVerdict(t, got, slabtitle.Verdict{Status: slabtitle.Ambiguous, Candidates: []int64{42, 77, 9},
		Reason: slabtitle.ReasonSeveralCards})
}

func TestNoMatchedListingIsUnmatched(t *testing.T) {
	for _, groups := range [][]listingGroup{nil, {}} {
		got := fromListings(groups)
		sameProductVerdict(t, got, slabtitle.Verdict{Status: slabtitle.Unmatched, Reason: slabtitle.ReasonNoCard})
	}
}

// fromListings is pure: it changes nothing it is given.
func TestFromListingsChangesNothing(t *testing.T) {
	groups := []listingGroup{group(77, "Normal", 1, 1), group(42, "Holofoil", 3, 3)}
	before := slices.Clone(groups)
	_ = fromListings(groups)
	if !slices.Equal(groups, before) {
		t.Errorf("groups changed: %+v, were %+v", groups, before)
	}
}
