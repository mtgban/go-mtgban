# Refactor plan

A whole-repository review of master 52e00b025 (2026-12-13), in these slices:
`mtgban/` with `cmd/`, `internal/` and CI; core `matcher/`; the game
packages; `slabtitle` with the auction and eBay packages; the large API
scrapers; the other scrapers. The documentation drift it found is
fixed in the same change as this file. What is left is below, as one
checklist.

How to work it:

- One pull request per item, branched off `master`, never stacked.
- Each item names its proof. A refactor that claims no behaviour change
  proves it: the golden suites byte-identical (the Magic corpus always),
  the backend-equivalence harness (`docs/agents/loader-cleanup/`), a
  per-listing diff of a scraper's output, or a catalog replay
  (`internal/vocabulary`'s `TestReplayCatalogNames`). Run only the packages
  the change reaches.
- **Decision** marks an item that needs a maintainer's call before any code.
- Priority is high, medium or low; effort is S (an hour or two), M (a day)
  or L (several days).
- When an item's pull request merges, tick it, add the PR number and cut
  it to one line.

## Phase 0 - defects the review found

- [x] 0.1 Card Kingdom prints Match's own aliasing candidates (#1739).
- [x] 0.2 CardTrader's Magic `Preprocess` skips with `ErrUnsupported` and
  logs its other errors (#1740).
- [x] 0.3 CI runs facetofacegames' Pokemon, Lorcana and Yu-Gi-Oh tests, and
  `internal/testrules` follows `gametest.Backend` (#1741).
- [x] 0.4 auctionmatch and ebaymatch share `matchrun.OpenDB` and
  `NotifyContext`; no DSN in an error (#1742).
- [x] 0.5 bantool refuses an `http(s)` datastore that answers an error
  (#1743).
- [ ] **0.6 Decision: `Language: "English"` is not the default language**.
  Deferred: folding it into the default (#1744, closed) fixed nothing
  measurable and let English listings land on foreign-only printings.
- [x] 0.7 tcgplayer's site-facing calls have timeouts and check their
  status (#1745).
- [x] 0.8 A replay fails a seed the corpus does not hold (#1746). Magic's
  `-u` keeps writing when a case fails: that failure may be intentional.
- [x] 0.9 Lorcana's loader skips a card in an unlisted set (#1747).
- [x] 0.10 strikezone's unregistered Yu-Gi-Oh code is removed (#1748).

## Phase 1 - tests and CI memory

- [x] 1.1 Every scraper and slabtitle suite reads its datastore through
  `gametest.Backend`, Magic included (#1750).
- [x] 1.2 `internal/vocabulary` reads each datastore once per test binary
  (#1751).
- [x] 1.3 A test pins the order `Match` asks the game's hooks in (#1753).
- [x] 1.4 `UnfoldScrapers`' Market and Trader paths and `CountScrapers` are
  tested (#1754).
- [x] 1.5 Hareruya, ABU and Face to Face sealed, Arcana Frisia's mapping and
  Star City Games' resolvers are tested (#1756).

## Phase 2 - shared mechanisms

Each removes a copy that has already cost repeated edits.

- [x] 2.1 Every marketplace reading of slabtitle is built on one `marketBase`
  (#1758).
- [ ] **2.2 Decision: one partial-load policy** (medium-high, M).
  `WorkerPool` returns nothing, so packages smuggle failures out each its
  own way (`tcgplayer.loadPages`, `coolstuffinc.walkCount`,
  `starcitygames.sellListOffers` hijacking `logErr`, cardtrader counting
  `logf` calls), more count by hand, and the rest publish partial walks
  silently. Have `WorkerPool` (or one helper beside it) return the number
  of failed items; every call is a statement, so the change is
  source-compatible. Porting the counters is behaviour-neutral; changing
  cardtrader's, cardmarket `Sealed`'s, hareruya's, strikezone's or
  mtgseattle's policy from publish-partial to fail is the decision.
  Set aside undecided. The scheduled runs of 2026-12-07 to 12-14: cardmarket
  `Sealed` lost a third of its Magic products to 503s in 2 runs and published
  anyway, inside the site's half-size guard; cardtrader missed 1-2 expansions
  in 5 runs, 6 of the 7 skips "Data is not ready" for a new one; hareruya,
  strikezone, mtgseattle, gamenerdz and 401games lost no page. The candidate
  rule: fail on any lost item, counting "not ready" as an empty expansion.
- [x] 2.3 Cardmarket's `Index` and `Market` walk the catalog through one set of
  `resolver` methods (#1759).
- [x] 2.4 abugames, facetofacegames and strikezone fill better buylist grades
  through `BuylistRecord.FloorGrades` (#1761).
- [x] 2.5 `matcher/magic` reads "Emblem X" as "X Emblem" in `AdjustName`, and
  "Emblem - X" too in a token face; games401, hareruya and mintcard dropped
  their own copies (#1764).
- [x] 2.6 Small duplicated helpers now have one copy each:
  `mtgban.DropSealedExtras`, `InventoryRecord.AddCheapest`,
  `magic.NamesTwoFaces`, and cardkingdom's and manapool's own (#1765).
- [x] 2.7 Card Kingdom's and Mana Pool's sealed scrapers use
  `BuildSealedProductMap` in place of a nested loop and a skip list (#1769).
- [x] **2.8 slabtitle house constructors.** One `titleDefaults.loadGates`
  reads every game's rejects, serial patterns and grade words. Every data
  file is read strictly, notes on its entries moved to the fields' docs;
  `grader_labels` is in `grade_words.json`, read by both readings.
- [x] **2.9 One game-prefix and "Singles" trim for `AliasEdition`.**
  `matcher.TrimEdition`, called by every non-Magic game.
- [x] 2.10 Core and `matcher/sealed` small loops: closed (#1773), the churn is
  not worth the gain.
- [x] 2.11 auctionmatch and ebaymatch consistency: `Result` aliased, one batch
  check, nil guards in ebaymatch. `kindsRun` and the suites' SQL drivers stay
  apart: they differ in what they answer.
- [ ] **2.13 boosterGen's rerolls can loop forever** (low-medium, S). It
  redraws with no limit when a sheet cannot satisfy its colour or duplicate
  rule (`cmd/boosterGen/main.go:141-180`): give up with an error after a
  limit, as `matcher/sealed` does. Nothing else moves there.

## Phase 4 - API surface and conventions

- [ ] **4.4 Dead code and dead fields** (low, S). Palworld's `AdjustEdition`
  repeats the default (`palworld/rules.go:140`); cardgamecorner's
  `verboseLog` is never set; Lorcana's `AllCards` decodes fields nothing
  reads (Abilities, FullText, Errata and the rest), unlike every other
  loader. Proof: Palworld and Lorcana goldens, backend dump.
- [x] 4.5 mtgseattle's buylist half runs again, on the new storefront (#1766).
- [ ] **4.7 The SYP list drops skus silently** (low, S). It skips the ones it
  cannot find or match (`tcgplayer/syplist.go:184-192`): count and log them,
  as `skusToPrice` does.
- [ ] **4.8 Decision: starcitygames' per-product `recover()`** (low, S).
  `starcitygames.go:116`, `sealed.go:162, 382`; the only package that turns
  a panic into a log line. Removing it lets a nil dereference fail tests.
- [ ] **4.10 Code comments the docs sweep could not reach** (low, S). Each
  says something false about the code as it stands:
  - core: `rules.go:28-30` (names only two games), `rules.go:105` and
    `backend.go:506-535` ("every loader calls" the index steps; `Complete`
    does), `card.go:278-281` (`GetSetByName` runs `AliasEdition`, not the
    whole fixup), `utils.go:369-371` (orphan lines), `sealed.go:11-19` (two
    games named), `api.go:293-314` (`HasPrinting` reads `editions[0]` only),
    `api.go:625-649` (duplicate paragraph), `datastore.go:112-118`,
    `:297-300`, the `PlainNumber` doc (Palworld returns `""`; "owns its
    finish names");
  - games: the "_holo becoming _holofoil" history paragraphs
    (`gundam.go:318`, `onepiece.go:363`, `yugioh.go:358`,
    `fleshandblood.go:467`, `pokemon.go:461`, `palworld.go:308`), the
    orphaned `qualifiedName` doc in `riftbound.go:191`, the doubled sealed
    comments in `lorcana.go:659-666` and `riftbound.go:424-430`, and the
    `internal/gametest` package doc;
  - `mtgban`: the truncated `ScraperInfo` doc (`mtgban.go:135`), "If not
    already loaded, it will start scraping" (`:390, :405`), `base.go:396,
    413`, and the `creditMuliplier` parameter spelling;
  - cmds and internal: bantool's `-datastore` help ("AllPrintings file"),
    the `tcgid4scryfall` and `boosterList` package docs, the
    `internal/storepass` doc, the workflowgen template comment
    ("simplecloud.Open"), `internal/testrules`' loader list (names a
    nonexistent `datastore.Load`, misses `ReadDated` and
    `gametest.Backend`), the `ebaymatch` `Options.Batch` doc (names an
    internal constant), `ci.yml:256-257` (coolstuffinc no longer re-parses);
  - scrapers: `cardmarket/market.go:36-46, 266, 269` (the operator message
    should name `BAN_API_KEY`), `resolver.go:29-47` and `sealed.go:33`
    (exported-sounding field names, history), `market_filter.go:131-147`
    (sealedev cross-reference), `sealed.go:300-306` (contradicts
    `SealedBridgeUseOf`), `cardtrader/sealed.go:46`, `cardtrader.go:741,
    747` and `fleshandblood.go:115` ("see the commit"),
    `cardkingdom/register.go:18-20`, `secretdeskorrigans.go:40`,
    `sealedev.go:41`, and `slabtitle/doc.go:39-67` (a third copy of the
    Pokemon house rules).

## Phase 5 - documentation left for later

- [ ] **5.1 Condense SPECIFICATIONS.md §2.8 and §2.9** (medium, M). Most
  of their length is per-wording rules that the data files' field
  docs and the golden case files already state. Keep the architecture
  (pipeline, stages, house-only copies, data-file roles, the constructor
  versus `CatalogProblems` policy, versioning, database semantics, the
  `Effective` table) and give each game one table: data key, one-line
  effect, test name.
- [ ] **5.2 ADR follow-ups** (low, S). ADR-0009's Decision §1 has grown
  Pokemon reading rules that restate §2.8: an amendment
  note pointing there. ADR-0007's mtgban-website action items look done
  (`AuctionMode` and the `ExtraValues` keys are read there): verify and
  tick. ADR-0006 lists PSA, BGS and CGC for ABU and Hareruya, which now
  read TAG and SGC (and ARS at Hareruya): a note.
- [ ] **5.3 Decision: several spellings of the B2 credentials** (low, S).
  bantool reads `B2_KEY_ID`/`B2_APP_KEY` and `*_DATASTORE`;
  `internal/datastore` and `cache-b2.yml` read `B2_APPLICATION_KEY_ID`/
  `B2_APPLICATION_KEY`. Unify, or document the mapping in one place.
- [ ] **5.4 Re-check SPECIFICATIONS.md §7 against mtgban-website** (low, S).
  The names it gave for the site's seller lists (`GetSellers()`,
  `atomic.Pointer[[]mtgban.Seller]`) are not in the site; they were removed,
  not replaced. Describe what the site does today.
- [ ] **5.5 cardmarket/README.md: say which scrapers use the resolver**
  (low, S). "The shared resolver" says `Index` and `Market` share
  `resolver.go` but not that `Sealed` matches without it, and the paragraph
  still tells how the code moved there. Say what `Sealed` uses instead, and
  keep only what the resolver does.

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
