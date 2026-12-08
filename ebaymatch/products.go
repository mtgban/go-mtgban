package ebaymatch

import (
	"slices"

	"github.com/mtgban/go-mtgban/slabtitle"
)

// A product with no record is matched when enough of its live listings agree:
// at least agreeMinListings fresh matched listing verdicts, from at least
// agreeMinTitles different titles (so that one seller's copies of one wrong
// title cannot make it), all naming one product and printing.
const (
	agreeMinListings    = 3
	agreeMinTitles      = 2
	methodListingsAgree = "listings_agree"
)

// listingGroup is the live listings of one product whose fresh matched
// verdicts name the same product and printing: how many, and how many
// different titles they have between them.
type listingGroup struct {
	ProductID        int64
	Printing, CardID string
	Listings, Titles int
}

// fromListings answers the verdict of a product with no record from the
// groups of its live listings' matched verdicts, one per product and printing
// they name. No group (no listing matched) or one group short of either bar
// is Unmatched with ReasonNoCard; one group that clears both is Matched with
// methodListingsAgree; two or more are Ambiguous, every group's product a
// candidate once, with ReasonSeveralCards when the products differ and
// ReasonPrinting when only the printings do. A product verdict never carries a
// slab. It is pure: it changes nothing it is given.
func fromListings(groups []listingGroup) slabtitle.Verdict {
	switch len(groups) {
	case 0:
		return slabtitle.Verdict{Status: slabtitle.Unmatched, Reason: slabtitle.ReasonNoCard}
	case 1:
		agreed := groups[0]
		if agreed.Listings < agreeMinListings || agreed.Titles < agreeMinTitles {
			return slabtitle.Verdict{Status: slabtitle.Unmatched, Reason: slabtitle.ReasonNoCard}
		}
		return slabtitle.Verdict{
			Status: slabtitle.Matched, ProductID: agreed.ProductID, Printing: agreed.Printing, CardID: agreed.CardID,
			Method: methodListingsAgree, Score: 1,
		}
	}
	var candidates []int64
	for _, group := range groups {
		if !slices.Contains(candidates, group.ProductID) {
			candidates = append(candidates, group.ProductID)
		}
	}
	reason := slabtitle.ReasonSeveralCards
	if len(candidates) == 1 {
		reason = slabtitle.ReasonPrinting
	}
	return slabtitle.Verdict{Status: slabtitle.Ambiguous, Candidates: candidates, Reason: reason}
}
