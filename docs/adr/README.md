# Architecture Decision Records

Load-bearing decisions for go-mtgban, extracted from `SPECIFICATIONS.md` so the
*reasoning* - context, alternatives, consequences - lives somewhere durable and
reviewable. An ADR is immutable once **Accepted**; to change a decision, add a
new ADR that supersedes it rather than rewriting history.

| ADR | Title | Status |
|-----|-------|--------|
| [0001](0001-uuid-universal-key.md) | The mtgmatcher UUID is the universal key | Accepted |
| [0002](0002-global-immutable-matcher-backend.md) | Global, immutable-after-load, unsynchronized matcher backend | Superseded by ADR-0003, then ADR-0004 |
| [0003](0003-atomic-backend-snapshots.md) | Atomically publish immutable backend snapshots | Superseded by ADR-0004 |
| [0004](0004-localized-matcher-and-scraper-registry.md) | No global state in mtgmatcher; scrapers build on the datastore they are handed | Accepted |
| [0005](0005-matcher-package-name.md) | The matcher package is named `matcher` | Accepted |
| [0006](0006-graded-slabs.md) | Graded slabs carry their label; graded stores are flagged singles | Accepted; amendment proposed in ADR-0008 |
| [0007](0007-auction-sellers.md) | An auction house is a graded seller flagged `AuctionMode` | Proposed; Accepted when merged upstream |
| [0008](0008-sgc-slabs.md) | SGC is a grader, read the way TAG is (amends ADR-0006) | Proposed; Accepted when merged upstream |
| [0009](0009-slab-titles-matched-by-hand.md) | Slab titles are read by hand, and a silent title is left open | Proposed; Accepted when merged upstream |
| [0010](0010-sellers-titles-read-number-first.md) | Sellers' titles are read number-first, and a product's verdict needs its record or three agreeing listings | Proposed; Accepted when merged upstream |

## Format

`Status / Context / Decision / Alternatives / Consequences / Action items`.
Statuses: Proposed · Accepted · Deprecated · Superseded by ADR-NNNN.
