# ADR-0007: An auction house is a graded seller flagged `AuctionMode`

**Status:** Accepted
**Date:** 2026-11-29

## Context

We read live auction houses (`auctions/` in mtgban_newspaper) and want to
show their lots beside the graded stores of ADR-0006. The site builds that
seller from the newspaper database, where the lots are stored and matched
(package `auctionmatch`); it is not published as a dump. The flag below and
the three `ExtraValues` keys the entries carry are the contract either way:
a dump or the site's own seller reads the same. A lot is a slab, so it fits
the shape of a graded seller: a singles inventory, every entry with its
`Slab`. What it does not fit is the meaning of `Price`. A
store's price is an ask: pay it and the card is yours. A lot's price is the
current bid, or the opening bid when nobody has bid; the winner pays what the
auction ends at, plus the house's premium.

Every consumer of a seller compares sellers by price: the singles search, arbit,
Sleepers, the API. One that does not know about auctions would read a bid of
$40 as a $40 copy for sale, and rank it first.

## Decision

### 1. A flag on the seller, not a separate record type

`ScraperInfo` gains

```go
// Scraper is a live auction house: every entry's Price is a current or
// opening bid, not an ask.
AuctionMode bool `json:"auction,omitempty"`
```

An auction seller is an ordinary `Seller` with an `InventoryRecord`, written
and read by the same dump code as any other. `omitempty` keeps the key out of
every existing dump, and a dump without it reads as `false`.

### 2. An auction seller is also `GradedMode`

Its lots are slabs, so `GradedMode` is true for it too and every entry
carries its `Slab`. A reader that knows `GradedMode` but not `AuctionMode`
therefore files the lots with the graded stores; it is `AuctionMode` that
says their prices are bids.

This holds on the Graded page of ADR-0006 as well. That page searches
`GradedMode` sellers, and auction sellers are among them, so a reader that
shows graded sellers must treat `AuctionMode` sellers separately there too, not
only in price comparisons, or it lists bids among asks.

### 3. What the flag promises

Consumers must leave an `AuctionMode` seller out of price comparisons
(cheapest-seller ranking, arbitrage, Sleepers, API price fields) and out of
the asks on the Graded page. Showing its
lots in a view of their own, labelled as bids, is what the flag is for.

### 4. Three `ExtraValues` keys

The facts about a lot that a bid cannot carry travel in the entry's
`ExtraValues`, which is a `map[string]float64`, so every value below is a
number of that type. Their names and meaning are fixed here:

| Key | Meaning |
|---|---|
| `bids` | a count: the number of bids placed so far, e.g. 7 |
| `endsAt` | the lot's end time, as a number of Unix seconds, e.g. 1796000000 |
| `premiumPct` | a percentage: the buyer's premium the house adds to the winning bid, e.g. 20 for 20% |

## Alternatives

- **A separate record type for lots.** Honest about the difference, but every
  dump reader, the matcher join and the graded views would need a second
  path, and a reader that ignores an unknown record type loses the lots
  silently where a flag at least keeps them findable.
- **Fold the premium into `Price`.** Makes the bid look closer to an ask, but
  it is still not one, and the bid and premium become impossible to tell apart.
- **No flag; rely on the seller's name.** A name is for people, not for code.

## Consequences

- **A reader that predates the flag treats bids as prices.** Such a site
  ignores the unknown `auction` key and reads the seller as a graded store, so
  a bid reads as a store price. The auction seller is therefore switched on
  only after the site excludes `AuctionMode` sellers from price comparisons. The
  flag is a promise made to readers that know it, not a protection for those
  that do not.
- The Graded page lists `GradedMode` sellers, so until the site separates
  `AuctionMode` sellers there too, the auction seller would show bids as asks on
  that page as well as in price comparisons.
- `omitempty` means no existing dump changes by a byte.
- A consumer that does honour the flag has one place to test, the seller's
  `Info()`, not one per entry.

## Action items

- [x] go-mtgban: `ScraperInfo.AuctionMode`, with its round-trip test.
- [x] mtgban-website: exclude `AuctionMode` sellers from price comparisons,
      and keep them apart from asks on the Graded page (`splitSellers` in
      `load.go`).
- [x] mtgban-website: build the auction seller behind a switch that is off by
      default (`auction_lots_live`, the houses switched on for each game).
- [x] mtgban-website: constants for Decision 4's `ExtraValues` keys, beside
      the first code that reads them (`internal/auctionlots`); nothing in
      go-mtgban reads or writes them.
