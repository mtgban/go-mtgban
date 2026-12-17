// Package ebaymatch matches a game's stored eBay listings and products and
// saves their verdicts (Run, through internal/matchrun), matches its stored
// sealed listings to sealed products in a pass of their own (RunSealed,
// verdicts of kind sealed, which no listing reader selects), and holds what
// the match job and the website share about those verdicts: the row of
// ebaymatchmodel as a Verdict, the select list and scan that read it back
// (VerdictColumns, Scan), and Effective, the one rule that combines a
// listing's verdict with the verdict of its eBay product into the match a page
// may show. SPECIFICATIONS.md §2.9 describes them all.
package ebaymatch
