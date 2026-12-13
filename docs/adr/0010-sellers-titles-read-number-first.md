# ADR-0010: Sellers' titles are read number-first, and a product's verdict needs its record or three agreeing listings

**Status:** Accepted
**Date:** 2026-12-07

## Context

The newspaper's eBay job stores every live eBay listing raw, with the
seller's title and eBay's product id (an epid), and for some products the
record eBay keeps of the card (number, name, set, finish, language). The site
needs the card, the printing and the slab each listing is, to show a price
beside the graded stores of ADR-0006 and the auction lots of ADR-0007.

ADR-0009 reads auction titles by hand, one reader per game. The houses write
a title in a shape a reader can lean on: the card's name, its set, the grader
and grade last, and the grader, grade, number and year often stated apart from
the title. A seller on a marketplace gives no such shape:

- The slab stands anywhere and in many spellings ("PSA10", "Gem Mint 10 PSA"),
  a title can name two graders, and a grader outside the vocabulary the
  newspaper knows is no slab to us.
- The words around the card are the seller's own ("new cert", "grail") and
  carry nothing about the card.
- A collector number is written in several ways or not at all, while it is
  the surest evidence there is: a name and a set can read as several cards.
- Nothing is stated beside the title.

eBay's own product records are better evidence where they exist, but not all
products have one, and one record can disagree with the seller's title.
Matching each listing alone leaves a listing whose title is poor unmatched
though its product is known from the other listings of the same epid.

The rows the matching reads and writes are the same shape as the auctions',
so a second copy of the loop that pages, matches, saves and prunes would have
to be kept in step with the first. The newspaper repository is private,
and this repository is public: a real marketplace title, id, price or seller
cannot be a test fixture here.

## Decision

### 1. Sellers' titles are read number-first, inside `slabtitle`

`slabtitle` holds a marketplace reading beside the house one
(`market*.go`; Pokemon first). It runs the house gates, then finds the slab
the title states (a grader and grade on either side of each other, never two
slabs), reads out of the title what is no collector number, and looks the
card up by its collector number (and total), then its name, then its set and
printing. It keeps the house reading's confirmation through `b.Match`. Its
versions are a family of their own (`ebay-pokemon-<n>`). A title naming two
graders or two slabs is rejected as `grade_mismatch`; a grader outside the
vocabulary ends not graded. A seller's title keeps the house default for what
it leaves out (a Pokemon title naming no edition is the Unlimited printing,
ADR-0009 P1).

### 2. A product's verdict comes from its record, else from agreeing listings

A product has a verdict of its own (kind `product`, keyed by epid). A record
is read by the same lookups as a title, with no slab, and never defaults what
the record does not state (edition, Shadowless): that is left ambiguous. A
product without a record is matched only when at least three live listings
have current matched verdicts that name one product and printing, from at
least two distinct titles. Fewer, or none, leaves it unmatched; two answers
leave it ambiguous.

A listing is shown only through `ebaymatch.Effective`, the one rule that
combines the listing's verdict with its product's. Where they name different
products the listing has no match (`epid_mismatch`), including a listing
matched to a product that an ambiguous product verdict leaves out of its
candidates, and an ambiguous listing whose title states a printing the
product's verdict does not name. Eight reasons refuse a listing whatever its
product says; the others let the product's verdict decide. Sellers attach
listings to the wrong eBay product, so the reading answers what a title left
open on one product states that the product is not (a copy sold apart, a
printing the card lacks, another language, several slabs) rather than let
the product's card stand. `Effective` runs where the verdicts are read, not
when they are stored, so a change to it ships with the reader's go-mtgban
version.

### 3. The loop is shared through `internal/matchrun`

The loop lives in `internal/matchrun`: paging by primary key, matching, one
multi-row save per batch, the arguments each statement takes, and the
timeouts of a save and a prune. `auctionmatch` and `ebaymatch` each describe
their kinds of row to it by data (statements, scan, key, matcher). The
version-order staleness rule is spelled once, in `internal/matchrun`
(`PendingCondition`, `SaveCondition`), and each package's statements embed it:
`auctionmatch/store.go` for the auction tables and `ebaymatch/kinds.go` for
the eBay ones, each keeping its own prunes. `auctionmatch`'s exported API and
SQL do not change.

### 4. Real marketplace titles stay out of this repository

The marketplace reading is pinned by two golden tables: one of titles written
for the tests, which runs everywhere, and one of real titles, kept in the
private newspaper repository and read through `EBAY_GOLDEN_DIR`. No real
title, id, price or seller is committed here, in a fixture, a comment or a
document.

## Alternatives

| Alternative | For | Against |
|---|---|---|
| A separate package for the marketplace reading | No change to the house reading's package; a reader's files stay apart | It needs `run`, the catalog index, the finish and edition words and `settle`, all unexported in `slabtitle`; exporting them widens the package's contract, and copying them forks the rules |
| Product records only, no listing agreement | Simple; the only evidence eBay states itself | Not every product has a record, so every listing of such a product is matched alone, by a title that may be poor |
| Read a seller's title as the house reads an auction's | One reading | Misses the slab where the seller does not write it last, and takes a number for a year or a cert |
| One copy of the loop in each package | No shared package | The two copies of the loop, and of the staleness rule's SQL, would drift on paging, batching, timeouts and the rule itself |
| Real titles in the golden table in this repository | The whole suite runs in CI | Publishes sellers' listings in a public repository |

## Consequences

- A product known to eBay but with few listings stays unmatched: three
  listings from two titles must agree. A rare card is shown only through its
  listings' own verdicts.
- Each change to what a marketplace title matches bumps the game's
  marketplace version, and `ebaymatch` matches that game's rows again; the
  house reading's version, and with it `auctionmatch`'s rows, is untouched.
- The real-title table is checked only where `EBAY_GOLDEN_DIR` is set, by a
  person or the private repository's job, not by this repository's CI.
- `ebaymatchmodel` has no `source` column: its key is `(kind, item_id)`.
  Another marketplace needs its own table or a migration.
- `internal/matchrun` is a second caller's reason to keep `auctionmatch`'s
  behaviour identical: its tests pin it.

## Action items

- [x] go-mtgban: the Pokemon marketplace reading, `ebaymatch`, `cmd/ebaymatch`
      and `internal/matchrun`.
- [x] go-mtgban: SPECIFICATIONS.md §2.9 and the CI job list.
- [x] mtgban-website: read `ebaymatchmodel` through `ebaymatch.Effective`.
- [x] go-mtgban: the Magic marketplace reading (`ebay-magic-<n>`), read by
      name and set as the house reads Magic, with no product records.
- [x] go-mtgban: the Yu-Gi-Oh! marketplace reading (`ebay-yugioh-<n>`),
      read through the house reading's gates, with no product records.
- [x] go-mtgban: the One Piece marketplace reading (`ebay-onepiece-<n>`),
      read through the house reading's gates, every language but English
      refused, with no product records.
- [ ] other games: each joins `marketMatchers` with its own version and
      constructors.

## Amendment (2026-12)

- Pokemon, Magic, Yu-Gi-Oh! and One Piece have a marketplace reading
  (`marketMatchers` in `slabtitle/market.go`), each with its own
  version family (`ebay-<game>-<n>`) and case file
  (`slabtitle/testdata/ebay_<game>_cases.tsv`).
- A grader outside the vocabulary does not always end not graded: where a
  title names no grader the readings know, a word of two to five capitals
  right before a grade ("KSA 10") is read as an unlisted grader
  (`otherGrader` in `slabtitle/market_slab.go`), unless it is a grade word, a
  word of a known phrase or one of `data/market.json`'s `no_grader_words`.
- mtgban-website reads every verdict through `ebaymatch.Effective`
  (`internal/ebaylistings/load.go`), so its action item is done.
- Magic is not read number-first: a Magic title names its card by name and
  set, as the house reading of Magic does, and a number only has to agree.
