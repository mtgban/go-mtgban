# Refactor plan

What a whole-repository review of December 2026 left open, and what it
decided against.

## Open

- [ ] **Decision: one partial-load policy.** The stores that publish a partial
  walk log how much it lost ("Lost 3 of 120 expansions"); no run fails for it
  until there are numbers. Read a month of scheduled logs in mid-January 2027,
  then decide. A failure on one product or one row must not fail a run.
- [ ] **Decision: `Language: "English"` is not the default language**.
  Deferred: folding it into the default (#1744, closed) fixed nothing
  measurable and let English listings land on foreign-only printings.

## Not proposed

Already decided; not to be raised again unless asked:

- Hot-path micro-optimizations that add a mechanism, or grow the `Backend`
  API for speed (#1378); normalize-once on `InputCard` (#1380, #1387); a
  streamed TCGplayer catalog (#1382); moving Magic-shaped data out of core
  (#1388); a sealed-contents index in `magic.Load` (#1389); lifting loader
  code into core (#1390); a scraper scaffold (#1391); the Arbit NM rename
  (#1395).
- A trimmed datastore fixture, or a `-short` skip on datastore tests.
- Changes that only move or reshape working code, whose churn outweighs the
  gain (#1773): merging bantool's dump functions; moving boosterGen and
  boosterList onto `matcher/sealed`; splitting or renaming files by game or
  by concern (all of the former Phase 3); unexporting the build steps behind
  `Complete`, or exports with no caller; a game check in the Magic-only
  constructors (`mtgban.NewScraper` already refuses the datastore); moving
  bantool's half overrides into the scrapers; folding `internal/storepass`
  into gamenerdz; sweeping hand-rolled pools, folded `if` calls and field
  names to the conventions.
- Merging auctionmatch and ebaymatch, as packages or as commands: the loop
  they share is already `internal/matchrun`, and their tables, readings and
  kinds differ.
- Tests that pin `ci.yml` text (#1692); pins added for their own sake.
- A generic inventory/buylist record; `WorkerPool` panic recovery or
  buffering.
- Shared Shopify and Crystal Commerce clients; reviving or deleting the
  tabled scrapers (mtgstocks, cardsphere, secretdeskorrigans, toamagic).
- Deleting the debug options and the exports kept for local tools
  (`WithIncludeOOS`, `WithTargetProduct`, `NewABUClientWithBearer`,
  `ConvertProducts`, Card Kingdom's `CookieClient` and cart methods, the
  tcgplayer seller and cart clients).
- The per-vendor `Preprocess` table rewrite (parked); the Magic
  `AdjustEdition` per-card switch (kept).
- Set-name scans to `NormalizedSets` lookups, coolstuffinc id-first per
  finish, refusing `Add*` after `Complete`.
- Logging retry or currency-conversion network errors.
- Checked and fine: the loader boilerplate (that is #1390); the house
  readers' same-named stages (different algorithms); the alias-candidate
  logging block (a few lines each); grade-factor tables (each a store's own
  schedule); enndal's cloudscraper client; the per-game CI jobs as a
  matrix (a reusable call cannot hand each leg its own cache key).
