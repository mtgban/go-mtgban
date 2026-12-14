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

- [ ] **1.1 One datastore helper for every test suite** (medium-high, S-M).
  `starcitygames`' `withGameDatastore`
  (`catalog_lorcana_resolve_test.go:18-30`) re-reads the datastore on every
  call; `gamenerdz`
  `readLorcanaDatastore`, `miniaturemarket` and `vegassingles`
  `withGameDatastore` re-read too; `cardmarket`,
  `coolstuffinc`, `cardtrader` and `cardgamecorner` carry their own Once
  loaders; `slabtitle`'s `backendOf` (`matchers_test.go:72-83`) does not
  cache Magic, and `ownMatcher` at `magic_label_finish_test.go:161` parses
  AllPrintings again. Let `gametest.Backend` answer `matcher.GameMagic` from
  `ALLPRINTINGS5_PATH`, then move every helper onto it. Proof: the same
  tests pass and skip; peak memory drops.
- [ ] **1.2 `internal/vocabulary` parses each datastore more than once per
  job** (low, S). `loader_test.go:34`, `finishes_test.go:20` and
  `ReadLoaded` (`read.go:260`). Cache per binary in the test files and let
  `ReadLoaded` take a `*matcher.Backend` (`gametest` cannot be used here: it
  imports vocabulary).
- [ ] **1.3 Pin the `Match` stage order** (medium, S). Extend the stub rules
  in `matcher/candidates_test.go` to record their calls and assert the
  sequence for a name hit, an `AdjustName` miss and an id hit.
- [ ] **1.4 Cover `UnfoldScrapers`' Market/Trader paths and
  `CountScrapers`** (medium, S). `mtgban/unfold_test.go` covers no
  Market, while every multi-seller dump goes through
  `InventoryForSeller`/`BuylistForVendor`.
- [ ] **1.5 Tests for untested scraper paths** (low, S). `hareruya/sealed.go`,
  `abugames/sealed.go`, `facetofacegames/sealed.go`, arcanafrisia's
  `afCondition` and Load mapping; a `TestEveryGameHasAResolver` for
  starcitygames' `catalogResolvers`, as cardmarket and coolstuffinc have.

## Phase 2 - shared mechanisms

Each removes a copy that has already cost repeated edits.

- [ ] **2.1 One marketplace base for the slabtitle readings** (high,
  M). The constructors repeat the same setup
  (`slabtitle/market_magic.go:90-171`, `market_yugioh.go:86-166`,
  `market_onepiece.go:108-221`, `market_pokemon.go:92-176`), and the
  label-drop tail, the `refused` prologue, `screen` and `readTitle` loops
  are copied across the readings; df324b96f, d881b86c8 and 52e00b025 each
  made the same edit in every reading.
  A `marketBase` embedded by each `<Game>Market`, keeping only each game's
  own differences. Proof: the
  `ebay_<game>_cases.tsv` and the private `EBAY_GOLDEN_DIR` tables
  byte-identical with no version bump.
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
- [ ] **2.3 Share cardmarket's catalog walk between `Index` and `Market`**
  (medium-high, M). Duplicated code: expansion building
  (`cardmarket/idmap.go:103-135` against `market.go:288-320`), the resolve
  sequence (`idmap.go:144-157` against `market.go:411-423`) and the refusal
  tally (`idmap.go:166-196` against `market.go:455-471`); they have drifted
  once already. Proof: the cardmarket suite, plus a per-product census walk
  diff on Magic and one bridged game.
- [ ] **2.4 One buylist grade-floor routine** (medium, S).
  `abugames.floorGrades` (`abugames.go:398-436`) and
  `facetofacegames.floorGrades` (`facetofacegames.go:178-212`) are one
  algorithm; `strikezone.fillBetterGrades` (`strikezone.go:566-596`) is the
  variant that never overrides a grade's own offer. A pure helper in
  `mtgban`, grouped by `VendorName`. Proof: `TestFloorGrades`, abugames'
  grade tests, a per-listing buylist diff.
- [ ] **2.5 Read "Emblem - X" in Magic's `AdjustName`** (medium-low, M).
  Scrapers respell it by hand: `coolstuffinc/preprocess.go:1641`,
  `trolltrader/trolltrader.go:92`, `games401/preprocess.go:244`,
  `manaleak/manaleak.go:175`, `hareruya/preprocess.go:736`,
  `mintcard/preprocess.go:244`. A vocabulary rule belongs in
  `matcher/magic`. Proof: Magic corpus byte-identical (no such input);
  replay those vendors and name every TCGplayer, SCG, CK or CSI move (#716).
- [ ] **2.6 Small duplicated helpers across scrapers** (low, S each).
  - `pruneSubsumed`: `cardmarket/sealed.go:703-738` and
    `cardtrader/sealed.go:509-537`, into `mtgban/sealed.go`.
  - keep-cheapest-per-grade fold: `cardtrader.addCheapestOffer`
    (`cardtrader.go:1029-1056`) and `manapool.addCheapest`
    (`manapool.go:242-259`), as an `InventoryRecord` method so no scraper
    edits record slices directly.
  - `namesTwoFaces` (`hareruya/preprocess.go:716`, `mintcard/preprocess.go:237`)
    into `matcher/magic` beside `SplitTokenPairName`.
  - Card Kingdom's partner `utm_*` blocks (`cardkingdom.go:128, 208`,
    `graded.go:116`, `sealed.go:104, 149`); manapool's duplicated
    token-sheet block (`manapool.go:126-138`, `index.go:~85-100`).
- [ ] **2.7 Sealed id lookups without the nested scan** (low-medium, S).
  `cardkingdom/sealed.go:58-80` and `manapool/sealed.go:48-70` scan every
  set's products against the whole pricelist and carry the same skip list
  (`FBB`, `4BB`, `DRKITA`, `LEGITA`, `RIN`, `4EDALT`, `BCHR`). Index the
  pricelist once and look products up through `BuildSealedProductMap`.
  It adds the Secret Lair foil fallback and drops the skip list, so prove
  it with a per-listing diff of both sealed dumps.
- [ ] **2.8 slabtitle house constructors** (low-medium, S-M). Every house
  reader copies the rejects/serials/grade-words load (`gundam.go:325-360`
  and siblings): one `titleDefaults.loadRejects`. Then read house files
  strictly; only `onepiece_words.json`'s `_why` prose keys would fail, and
  their text belongs in the field's doc. Also move `grader_labels` into
  `grade_words.json`, read once. Proof: the house goldens
  byte-identical.
- [ ] **2.9 One game-prefix and "Singles" trim for `AliasEdition`** (low,
  S-M). The same loop in every non-Magic game (`lorcana/rules.go:326`,
  `riftbound:395`, `onepiece:382`, `yugioh:1055`, `fleshandblood:746`,
  `pokemon:508`, `gundam:292`, `palworld:118`). A wording helper beside
  `IsPromoHeading`, not loader code, so it is not the closed #1390. Proof:
  the non-Magic goldens byte-identical and a catalog replay per game.
- [ ] **2.10 Core and `matcher/sealed` small loops** (low, S each).
  `matcher/sealed`'s product lookup written out repeatedly (`sealed.go:396,
  442, 551, 592, 768`); the finish-twin walk, likewise
  (`matcher/matcher.go:43-51, 103-111, 242-256, 329-351`); `AddSealed`'s
  dedup copying `AddName`'s (`sealed.go:1133-1150`,
  `backend.go:605-623`). Proof: Magic corpus, finish and sealed tests,
  backend-equivalence harness.
- [ ] **2.11 auctionmatch and ebaymatch consistency** (low, S). Duplicated
  `kindsRun`; auctionmatch re-checks the batch `matchrun.RunStore` checks;
  `auctionmatch.Result` copied where ebaymatch aliases `matchrun.Result`;
  ebaymatch's `Run` lacks the nil guards. Then one recording SQL driver for
  the test suites (`auctionmatch/wiring_test.go`,
  `ebaymatch/wiring_test.go`, `internal/matchrun/run_test.go`), in an
  ordinary package like `internal/gametest`.
- [ ] **2.12 bantool's dump twins** (low, S). `dumpSeller`/`dumpVendor`
  (`cmd/bantool/main.go:453-530`) and the two NDJSON writers (`:410-441`)
  differ in a few lines. Proof: the dump tests unchanged.
- [ ] **2.13 Decision: boosterGen and boosterList onto `matcher/sealed`**
  (low-medium, M). boosterGen reimplements `BoosterPicks` with unbounded
  rerolls that can loop forever (`cmd/boosterGen/main.go:75-211`);
  boosterList samples one opening per pack where `ProductCounts` would list
  the contents. Output changes, so it needs a call.

## Phase 3 - files that hold more than one thing

Pure moves. Proof for each: build and vet, the package's tests and goldens
unchanged, and for Magic the corpus byte-identical.

- [ ] **3.1 cardmarket per-game files** (medium, M). Much of
  `resolver.go` is per game: Magic and its token pairing
  (`:401-808`) to `magic.go`, Flesh and Blood (`:250-400`, plus most of
  `utils.go`) to `fleshandblood.go`, `matchPokemon` and
  `matchYugioh` to their files. `preprocess.go`'s table rewrite stays
  parked.
- [ ] **3.2 starcitygames per-game files** (medium, M). `catalog.go`: Flesh
  and Blood, Magic, Lorcana and Riftbound out; stream and pipeline stay.
- [ ] **3.3 cardtrader and coolstuffinc leftovers** (low, S). cardtrader's
  slab reading (`cardtrader.go:123-260`) to `slab.go` and `tcgIDOverrides`
  (`:309-548`) to `table.go`; coolstuffinc's Yu-Gi-Oh-only helpers
  (`coolstuffinc.go:1209-1368`) to `yugioh.go`, `catalogTreatment` to
  `pokemon.go`.
- [ ] **3.4 Magic's loader in phases** (medium, M). Split `newBackend`
  (`matcher/magic/mtgjson.go:771-1535`): `patchCard` for the
  `switch set.Code`, the per-set pass, the alternates, the hash and id pass.
  Then split `mtgjson.go` by concern: the vocabulary constants and date
  thresholds to `vocabulary.go`, the language-set minting
  to `languages.go`. Proof: Magic corpus plus a sorted JSON dump of the
  whole Magic backend before and after.
- [ ] **3.5 Optional: Magic `rules.go` by hook** (low, M). Split into
  edition, printings, cards, names; `tokenpairs.go` split into minting and
  the exported lookups. `FilterPrintings`' long case bodies could become
  named functions in the same order; the per-card `AdjustEdition` switch
  stays, by decision.
- [ ] **3.6 Core file layout** (low-medium, S). `matcher/sealed.go` is the
  sealed-name resolver plus the build-phase filing: move `AddSealed`,
  `SealedIdentifiers`, `SortSealed` beside `AddName`, name the resolver file
  for what it is. Move the promo-type vocabulary out of `api.go`
  to `promotype.go`, and `BuildSealedProductMap` beside the sealed
  filing, hoisting its per-append `sort.Slice` out of the loop. Errors and
  `AliasingError` out of `utils.go`.
- [ ] **3.7 slabtitle shared helpers out of game files** (medium, S).
  `digitsOnly`, `numberWords`, `holdsGrader`, `unlabelled`, `hasSlug`
  (`onepiece.go`), `namesHolding` (`gundam.go`) and `cutSpans`/`partsBetween`
  (`market_numbers.go`) are used across games: to `shared.go` and
  `market_words.go`; replace the inline copies of `holdsGrader`;
  rename `houseOnly` to `pokemonHouseOnly`. Then split `NewPokemon`
  into data reading and index building as its siblings are, and
  merge the year regexes `reYear` and `reYearSpan`.
- [ ] **3.8 Scraper tables and single-file packages** (low, S).
  `hareruya/preprocess.go`'s `promoMap` to `table.go`;
  `miniaturemarket.go` into `api.go`, `preprocess.go`,
  `sealed.go`; `mtgban`'s `slabGrades` into `slab.go`.
- [ ] **3.9 tcgplayer's `Preprocess` next to its one caller** (medium-low,
  S-M). `tcgplayer/preprocess.go` is on no scrape path; only
  `cmd/tcgid4scryfall` calls it. Keep `GetProductNameAndVariant` and
  `GetProductNumber`, which `cataloglinks.go` uses. Proof: the tool's export
  identical.

## Phase 4 - API surface and conventions

- [ ] **4.1 `Complete` as the only build entry** (medium, M). `SetRules`,
  `IndexSets`, `IndexSetUUIDs`, `IndexRarities`, `SortSealed` are exported,
  but `Complete` is their only production caller. Hand-built test backends
  call `b.Complete(nil)` (safe: it only builds known finishes and shares
  printings); unexport them; drop `Open`'s unreachable `sealedIdx`
  branch. Scraper and site test files change; the site's at its next
  bump.
- [ ] **4.2 Magic-only constructors refuse other games** (low-medium, S).
  `cardkingdom`, `manapool` and `sealedev` constructors return no error and
  check no game. Return `(*T, error)` and refuse `b.Game != GameMagic`;
  only in-repo tests call them.
- [ ] **4.3 Trim exports with no caller** (low, S). Checked against the
  repository and mtgban-website: `HasNonfoilPrinting`; slabtitle's
  stub product matchers (one unexported `noRecords`), `VersionFamily`,
  `Parse`, and the house and market types (replace the cmds' compile-time
  assertions with a slabtitle test); `pokemon.NewRules`;
  `cardmarket.PreprocessError`; `hareruya.Preprocess` beside its unexported
  twin. Keep `matcher.ProductKeyOf`: deadcode flags it, but the site calls
  it.
- [ ] **4.4 Dead code and dead fields** (low, S). Palworld's `AdjustEdition`
  repeats the default (`palworld/rules.go:140`); cardgamecorner's
  `verboseLog` is never set; Lorcana's `AllCards` decodes fields nothing
  reads (Abilities, FullText, Errata and the rest), unlike every other
  loader. Proof: Palworld and Lorcana goldens, backend dump.
- [ ] **4.5 Decision: mtgseattle's buylist half** (low, S). bantool holds
  mtgseattle to its seller half (`cmd/bantool/main.go:201`), so
  `buylistOffers`, `grading` and `CreditMultiplier 1.33` never run, yet
  AGENTS.md names it the HTML template. Turn the half back on, or remove it
  and pick another template.
- [ ] **4.6 Move bantool's half overrides into the scrapers** (low, S-M).
  `targets()` (`cmd/bantool/main.go:200-202`) hard-codes them; the
  constructors know `b.Game` and can disable the half themselves.
- [ ] **4.7 Convention breaks** (low, S each).
  - Hand-rolled pools: `cmd/tcgid4scryfall/main.go:185-206` and sealedev's
    Monte Carlo (`sealedev/sealedev.go:344-392`) onto `WorkerPool`.
  - `cmd/manapoolOrders/main.go:153-163` builds its own retryablehttp
    client: `mtgban.NewHTTPClient` with retries and wait.
  - starcitygames' `catalogCondition` (`catalog.go:2041`) maps grades by
    hand: map "Played" to SP, then `ParseCondition` (measure first).
  - SYP drops unresolved skus silently (`tcgplayer/syplist.go:184-187`):
    count them as `skusToPrice` does.
  - `resolvedOpts` copies every `ArbitOpts` field (`mtgban/arbit.go:164-208`):
    embed it and apply its defaults.
  - One affiliate field name (`partner` in mintcard and facetofacegames,
    `affiliate` in miniaturemarket).
  - Calls folded into an `if` in code added since the rule: starcitygames
    (most in `catalog.go:1030-1060`), coolstuffinc, cardtrader,
    `slabtitle/market_pokemon.go:78, 611, 635, 779`,
    `market_pokemon_sets.go:49, 53`, `matcher/sealed.go:664`, cardmarket
    and tcgplayer.
- [ ] **4.8 Decision: starcitygames' per-product `recover()`** (low, S).
  `starcitygames.go:116`, `sealed.go:162, 382`; the only package that turns
  a panic into a log line. Removing it lets a nil dereference fail tests.
- [ ] **4.9 Decision: `internal/storepass`** (low, S). Only gamenerdz uses its
  client and crawler (`gamenerdz/api.go` is nothing but aliases); games401
  uses only its wording helpers. Fold it into gamenerdz, or keep it and fix its
  package doc. Leaning: keep, fix the doc.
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
