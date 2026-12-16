// Package slabtitle reads the titles auction houses give graded cards and
// matches them to a card and printing in a game's catalog.
//
// The houses write one shape:
//
//	2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5 GEM MINT
//	year game    set                  finish       name     no. grader grade label
//
// Parse splits a title into those pieces without looking at a catalog. A
// per-game matcher (Gundam, Lorcana, Magic, OnePiece, Pokemon, Riftbound and
// YuGiOh, the games Games answers) then finds the card: New builds the
// matcher of a game, and Version answers the matcher version its verdicts
// are stored under. The gates every game repeats run once, in run
// (runner.go); what the matchers share besides (the data files, word
// spelling, the slab, the stated number and year) is in shared.go.
// SPECIFICATIONS.md §2.8 describes the stages, and ADR-0009 why titles are
// read here and not through matcher's Match. A wrong card under a real price
// is worse than no row, so a matcher answers Matched only when one card and
// one printing are left, confirmed through Match; anything else is
// Ambiguous, Rejected or Unmatched, with the reason kept.
//
// A house may state a collector number and a year beside its title
// (Row.Number, Row.Year). The stated year replaces the title's for the
// near-year rule. The stated number supplies a number the title lacks, or
// replaces one that names no card. Where it disagrees with a title number
// that names a card, or with a number the title carries without a "#", two
// of the house's own fields disagree and the row is Ambiguous with
// ReasonNumberMismatch (number_mismatch), unless both numbers end the same
// unmatched way for another reason, which is then the reason kept. A store's
// wording with a digit ("2-Pack") is not a number the title carries. Nor is a
// plausible print year (1995 to the year after the catalog's latest set), but
// only where the title opened with no year or the word is the house's stated
// year.
//
// Some wordings only the houses write (a set's name in their own words, a
// series number beside the card's, the box a promo came in). They are read in
// the house reading only, so teaching one moves no seller's verdict;
// SPECIFICATIONS.md §2.8 holds each game's.
//
// A game may have a second reading, for the titles sellers write on a
// marketplace, where nothing is stated beside the title (market.go):
// NewMarketplace builds its matcher for listings and NewMarketplaceProduct
// makes, from that matcher, the one for the marketplace's own product records
// (ProductRow), reading through the same index.
// MarketplaceGames answers the games with one. Its version,
// MarketplaceVersion, is ebay-<game>-<n>, a family apart from the house
// reading's, and it keeps golden tables of its own.
package slabtitle
