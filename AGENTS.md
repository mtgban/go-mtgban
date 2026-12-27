# AGENTS.md

Guidance for AI coding agents working on **go-mtgban**, a trading-card
market-data platform: scrape store inventories and buylists, normalize every
listing to a canonical card identity, then compute arbitrage across stores.
The supported games are Magic: The Gathering, Lorcana, Riftbound, One
Piece, Yu-Gi-Oh, Flesh and Blood, Pokemon, Gundam, and Palworld. Read
`SPECIFICATIONS.md` for the full architecture and `docs/adr/` for the
reasoning behind the load-bearing decisions.

## The one rule that matters

**Everything keys on the `matcher` UUID.** Scrapers are thin translators;
correctness lives in `matcher`. If a card matches wrong, fix it in
`matcher` - usually in a data table, and for Magic inside the
`matcher/magic` sub-package - not in the scraper.

The exception is a vendor's own identifier being wrong, or shared between
two genuinely different products - that's the vendor's data to distrust,
which makes it the scraper's fix, not `matcher`'s.
`starcitygames/README.md` works through that whole defect class end to end:
how it's found, the fix shapes (a general rule, a closed table, a
refusal), and the repeatable method for catching the next one.

The opposite exception is a vendor that publishes **no** identifier at
all: Cool Stuff Inc's singles buylist and retail feeds carry none, for any
game it prices, so every singles resolution is wording- and shelf-driven
and the shelf itself is sometimes wrong. Its sealed products resolve by the
store's own id first, where the datastore holds one (`csiId`).
`coolstuffinc/README.md` names the recurring shape found independently across
several games - a promo shelf holding a printing that collides with a real
set's, told apart only by a note or bracket the code has to read - and where
it has, and hasn't yet, been fixed.

`cardmarket/README.md` is a different kind of read: not a defect class,
but the design of `Market` (the live-listing singles scraper built
alongside `Sealed`'s existing one) and the investigation trail behind
it - a per-token concurrency limit measured directly rather than assumed,
listings that turned out not to be strictly price-ascending once replayed
against real data, and an offline pre-filter whose price snapshot is
published one host per game, not shared, where a fetch from the wrong host
reads as "nothing passed the filter" rather than "the fetch hit the wrong
server." Read it before touching any of the
Cardmarket scrapers or the `resolver` `Index` and `Market` share.

`sealedev/README.md` covers the one "scraper" with no site behind it: it
prices sealed product by what opening it is worth, against the MTGBAN price
API rather than a storefront. Read it before changing anything an EV reads,
because some of its price sources are *estimated* rather than quoted - TCG
Direct (net) where the buylist has no number or an implausible one, and
Cardmarket for the part of the catalog its market scraper never polls - so
an EV can move between runs without any price having moved. It also names
what silently never counts toward a total (serialized, cosmic foil,
unfixed Secret Lair bonuses, bulk in anything drawn at random) and why
that floor is deliberately the same for every source.

`cardkingdom/README.md` covers what a store's feed cannot say: Card Kingdom
publishes one buy price per card, so every lower grade comes from its schedule.
Read it before changing `gradedBuyPrices` or `paidAsFoil`, because `is_foil` is
not what picks the Foils row, and a URL suffix inferred from the data is. It
also says which rows of the schedule no payout has confirmed, and how to measure
them.

A third case tempers "fix it in `matcher`" without contradicting it: a
shared matcher rule reaches every vendor and every printing of its class,
so size the fix to the evidence behind it. When one vendor's evidence would
justify a rule that moves far more landings than that evidence covers, put
a guard in that vendor's scraper instead. A fix made for one vendor must
not move TCGplayer, Star City Games, Card Kingdom or Cool Stuff Inc
landings unless each move is a named correction - those packages'
tests passing is not that proof, since their fixtures need not reach
the changed path; a count in the datastore of what the rule would
touch does (#716).

## Layout

```
mtgban/                    interfaces (Scraper/Seller/Vendor), records,
                           Arbit/Mismatch, CSV I/O, WorkerPool
matcher/                   game-agnostic core: Backend and its build helpers
                           (NewBackend, Add*, Complete), b.Match and the
                           MatchID family, the GameRules seam, the game
                           registry, the search API, the finish table, id
                           validation and the sealed-name resolver
matcher/magic/             Magic rules, MTGJSON loader, promo/frame vocabulary,
                           replay corpus
matcher/lorcana/           Lorcana rules, loader, replay corpus
matcher/riftbound/         Riftbound rules, loader, replay corpus
matcher/fleshandblood/     Flesh and Blood rules, loader, replay corpus
matcher/gundam/            Gundam rules, loader, replay corpus
matcher/onepiece/          One Piece rules, loader, replay corpus
matcher/palworld/          Palworld rules, loader, replay corpus
matcher/pokemon/           Pokemon rules, loader, replay corpus
matcher/yugioh/            Yu-Gi-Oh rules, loader, replay corpus
matcher/games/             meta-package that blank-imports every game
matcher/sealed/            opening sealed product: picks, decklists and
                           expected counts per product, booster and deck
<store>/                   one package per store (tcgplayer, cardkingdom,
                           cardmarket, ...)
slabtitle/                 auction slab titles read against a game's backend,
                           one reader per game it covers, confirmed
                           through b.Match (ADR-0009)
auctionmatch/              matches the auction rows stored in the newspaper
                           database with slabtitle and upserts their verdicts
sealedtitle/               eBay sealed listing titles read against a game's
                           sealed catalogue: gate, clean, then the sealed
                           resolver
ebaymatch/                 matches the eBay listings and products stored in the
                           newspaper database with slabtitle's marketplace reading,
                           and the sealed listings with sealedtitle, and upserts
                           their verdicts (ADR-0010)
gradermatch/               matches the cards the graders list, stored in the
                           newspaper database, by the slab title a house would
                           give each, and upserts their verdicts (ADR-0011)
internal/matchrun/         the paging, saving and pruning loop auctionmatch,
                           ebaymatch and gradermatch share
cmd/                       tools; cmd/bantool is the production orchestrator,
                           cmd/auctionmatch runs auctionmatch, cmd/ebaymatch runs
                           ebaymatch, cmd/gradermatch runs gradermatch
```

`slabtitle` keeps the shared run in `runner.go` (`run`, `titleRules`,
`titleDefaults`), what the readers share in `shared.go`, the title parser in
`parse.go`, the verdict in `verdict.go` and the versions in `games.go`; each
game is one file (`gundam.go`, `lorcana.go`, `magic.go`, `onepiece.go`,
`pokemon.go`, `riftbound.go`, `yugioh.go`; Pokemon's house reading and what
only it reads apart in `pokemon_house.go`) with its houses' wordings in
`data/<game>_*.json`. Every game with a marketplace reading keeps the words
only the houses' reading reads in a struct of its own (`houseOnly` for
Pokemon, `magicHouseOnly`, `yugiohHouseOnly`, `onePieceHouseOnly`), which
`withoutHouseReading()` zeroes in the copy the marketplace reads through.
`readData` refuses a data file key the reader does not hold, so a note on an
entry goes in its field's doc, not in the file. `data/grade_words.json` is
read by every reading, so editing it moves the marketplaces' verdicts too. A
reader's test file is named for its game and what it tests
(`onepiece_set_names_test.go`, `pokemon_variants_test.go`,
`riftbound_numbers_test.go`); `golden_test.go`
holds the golden runner, `golden_runner_test.go` its own tests, and
`matchers_test.go` builds each game's matcher once per test binary.
The marketplace reading keeps its registry in `market.go`, beside
`marketBase`, which every game's reading embeds and builds through
`newMarketBase`, the slab a
seller's title states in `market_slab.go`, the years Magic and Yu-Gi-Oh!
read in `market_years.go`, Pokemon's collector numbers and the span cutting
every reading shares (`cutSpans`, `partsBetween`) in `market_numbers.go`,
and the words every game's reading cuts or refuses in `market_words.go`;
Pokemon's reading is `market_pokemon.go`, with its product records in
`market_pokemon_product.go` and its set evidence beyond a set's name, and
its data file's struct, in `market_pokemon_sets.go`, and its words in
`data/market.json`
(every game's) and `data/market_pokemon.json`; Magic's is
`market_magic.go`, with its words in `data/market_magic.json`; Yu-Gi-Oh!'s
is `market_yugioh.go`, with its words in `data/market_yugioh.json`; One
Piece's is `market_onepiece.go`, with its words in `data/market_onepiece.json`.
SPECIFICATIONS.md §2.8 describes the auction packages, and §2.9 the
marketplace reading, `sealedtitle` and `ebaymatch`.

Magic's edition aliases, variants, replay corpus and promo dates live in
`matcher/magic`. Its `CandidateSets` hook owns promo sibling expansion,
Secret Lair widening and edition-selection policy; `FinalizeCandidates` owns
the World Championship trim and drops a minted copy in the same language as
its original. Core materializes the selected sets and applies
language filtering after the final game hook.

The dependency runs one way: a game package imports core `matcher`, and no
non-test file in core imports a game package. That one-directional rule is
what keeps the core game-agnostic, and it is worth remembering before reaching
for a Magic symbol from core, since the import would cycle. Core's own tests
get away with importing `magic`, to load the Magic datastore, only because
they are an external test package (`package matcher_test`), which is
outside the import graph of the library itself.

## Build, test, format

To match CI, set `GOTOOLCHAIN` to the release on `go.mod`'s `toolchain` line
and use that release's formatter at `$(go env GOROOT)/bin/gofmt`. The
`toolchain` directive permits newer local Go versions, whose formatter can
report alignment-only differences in untouched files.

```sh
go build ./...              # must stay green
gofmt -s -l .               # must print nothing
go vet ./...
scripts/lint.sh github.com/mgechev/revive@v1.17.1
go run honnef.co/go/tools/cmd/staticcheck@2026.2.2 ./...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
go test ./... -v
```

Run them all before committing. CI (`.github/workflows/ci.yml`) runs every
one, plus a datastore-free `go test -race ./...` and, nightly, the whole tree
under `-race` with the Magic datastore, reporting coverage. The formatting
check is a hard gate: the job lists the offending files and exits non-zero,
so a stray unformatted file fails the build rather than merely drawing a
review comment. The tree is gofmt-clean today; keep it that way.

Do not narrow the test or vet invocation to a subset of packages. Tests live
in `mtgban/`, in `matcher/`, every `matcher/<game>`
sub-package and `matcher/sealed`, in `slabtitle/`, `sealedtitle/`,
`auctionmatch/`, `ebaymatch/`, `gradermatch/`, `cmd/auctionmatch/`,
`cmd/ebaymatch/`, `cmd/gradermatch/` and `cmd/bantool/`, in `internal/`
(`datastore`, `matchrun`, `sealedname`, `storefront`, `storepass`,
`testrules`, `vocabulary` and `workflowgen`), and in most of the scraper packages
(only `mtgstocks` has none).
A subset run can pass while CI fails. `matcher/magic`'s tests include
the Magic replay suite (see "The golden suites" below).

### Datastores

The matcher suites exercise real data, one datastore per game, located through
environment variables:

- `ALLPRINTINGS5_PATH` - MTGJSON `AllPrintings.json`. Feeds the core `matcher`
  suite and `matcher/magic`, both of which load it through `magic.Load`, as
  well as every scraper suite that needs a real Magic datastore (abugames,
  arcanafrisia, atomicempire, bazaarofmagic, bigcommerce, cardgamecorner,
  cardkingdom, cardmarket, cardrush, cardtrader, coolstuffinc, crystalcommerce,
  enndal, facetofacegames, gamenerdz, games401, hareruya, ideal808,
  magicstronghold, manaleak, manapool, mintcard, mtgseattle, sealedev, shopify,
  starcitygames, strikezone, tcgplayer, toamagic, tokyomtg,
  vegassingles, and wisdomguild), and `slabtitle`'s Magic tests. Magic is the
  one game whose datastore is not built by `datastore-gen`.
- `LORCANA_PATH`, `RIFTBOUND_PATH`, `ONEPIECE_PATH`, `YUGIOH_PATH`,
  `FLESHANDBLOOD_PATH`, `POKEMON_PATH`, `GUNDAM_PATH`, and `PALWORLD_PATH` -
  one datastore per remaining game, all built by
  `github.com/mtgban/datastore-gen`. Each feeds its matching
  `matcher/<game>` suite (`matcher/lorcana`, `matcher/riftbound`,
  and so on), and all but Flesh and Blood and Palworld feed `slabtitle`.

Every suite, Magic and core `matcher` included, loads its datastore
lazily, once per test binary, and calls
`t.Skip("Need <VAR> set to run this test")` on the tests that need it, so a
contributor missing every datastore still gets a green, if
much thinner, `go test ./...` run. Every suite outside `matcher` and
`matcher/magic` calls `gametest.Backend(t, game)` from `internal/gametest`,
Magic included, which it reads from `ALLPRINTINGS5_PATH`. Core and
`matcher/magic` keep a `sync.Once`-guarded `realDatastore(t)` of their own,
since their internal tests cannot import `gametest` without a cycle.
`matcher/magic`'s `TestMain` calls
`log.Fatalln` only if its own golden `testdata/magic_test_data.json` fails
to open or parse - a repo integrity fault, not a missing-env-var one.
`slabtitle` builds each game's matcher once per test binary
(`sharedMatcher` in `matchers_test.go`) on `gametest.Backend`; a test
calling `ownMatcher` builds a matcher of its own on that same backend.

Scraper suites read the non-Magic datastores too: bazaarofmagic, bigcommerce,
cardgamecorner, cardmarket, cardtrader, coolstuffinc, crystalcommerce,
facetofacegames, gamenerdz, games401, ideal808, magicstronghold,
miniaturemarket, shopify, starcitygames and vegassingles, all through
`gametest.Backend(t, game)`, which caches per binary and skips with the
standard message. Call it directly rather than wrapping it in a helper of the
package's own.
`internal/testrules`' CI-job check follows the games a package hands to
`gametest.Backend`, so it fails a package missing from a game's job.

Reuse a datastore a suite already loads rather than adding another loader.
Each helper costs a full parse, seconds and gigabytes of memory, per test
binary, and a test file cannot import another package's helper (which is
why `internal/gametest` is an ordinary package), so tests
for a new package that only needs the Magic datastore belong in a suite that
already loads it: `matcher/sealed`'s datastore-backed tests live in
`matcher`'s external test package, on its `testBackend`, and only the ones
needing no datastore sit in its own directory.

Use absolute paths for every variable. A relative path is resolved against
the directory of the package under test, so a single relative value cannot
serve suites that sit at different depths in the tree - and they do:
`ALLPRINTINGS5_PATH` is read from `matcher` one level down and from
`matcher/magic` two. CI passes every one as an absolute path, per game,
for that reason.

**Locally**, `go test` does not source `.env` on its own - only
`cmd/bantool`, `cmd/auctionmatch`, `cmd/ebaymatch` and `cmd/gradermatch` do,
via a blank `godotenv/autoload` import in their own `main.go`. Export the
variables yourself before running a suite that needs
one, e.g. `set -a; . .env; set +a; go test ./matcher/...`, or
`source .env && go test ./...` if your shell's `source` does the same. CI
needs none of this: it exports every `<GAME>_PATH` directly as job env
(below), so this is a local-checkout step only.

CI restores every datastore from `actions/cache` before testing, one
`cache-<game>` job per game. Only Magic has a public URL: `cache-datastore`
calls the reusable `cache-file.yml` with `vars.DATASTORE_MAGIC`. Every other
game calls the reusable `cache-b2.yml` with its object in the private
`mtgban-datastore` B2 bucket, which it caches under a key built from the
object's own metadata, since B2 serves no HTTP etag.

`internal/vocabulary` runs checks across the datastore-gen boundary, each
gated on the `<GAME>_PATH` variables above and skipping the games whose
variable is unset (`TestLoaderContracts` and
`TestPublishedFinishesHaveARow` beside those below; `TestLoadersRefuse`
needs no datastore). `TestLoadersReadWhatIsPublished` holds every loader's
promo-type word table to what the published datastore actually states, so a
loader that folds or drops a word cannot drift unnoticed.
`TestReplayCatalogNames` matches every product name in a `REPLAY_CATALOG`
TCGplayer catalog dump and writes the verdicts to `REPLAY_OUT`, for diffing
two checkouts against each other rather than against a fixed assertion.

### The golden suites

Every game owns a replay corpus of *(input card →
expected verdict)* pairs under its own `testdata/` directory, each with its
own regeneration flag. The flag belongs to the test
binary, not to `go test`, so the package has to come first - `go test -u
./matcher/magic/` fails with "no Go files in" the repository root, having
read `-u` as a `go` flag and dropped the path.

```sh
# matcher/magic        -> testdata/magic_test_data.json
go test ./matcher/magic/ -run TestMatch -u

# every other game     -> testdata/<game>_test_data.json
go test ./matcher/lorcana/        -update-lorcana
go test ./matcher/riftbound/      -update-riftbound
go test ./matcher/onepiece/       -update-onepiece
go test ./matcher/yugioh/         -update-yugioh
go test ./matcher/fleshandblood/ -update-fleshandblood
go test ./matcher/gundam/         -update-gundam
go test ./matcher/palworld/       -update-palworld
go test ./matcher/pokemon/        -update-pokemon
```

The Magic regeneration flag is the odd one out: it is the bare `-u` it has
always been, rather than `-update-magic`. Every other game follows
`-update-<game>` exactly.

Regenerate only after an *intentional* matching change, and read the
resulting diff line by line. Every regenerator refuses to flip a case
between success and error: a verdict-class flip fails the test, and the
non-Magic regenerators then leave the golden file untouched. Magic's
`-u` refuses a success-to-error flip the same way, but still writes the
file when a case only moved from error to success or changed its error.
The non-Magic games share one runner,
`gametest.Replay`; each package registers its own flag and hands over its
own hand-authored seed cases (`<game>Seeds`, e.g. `lorcanaSeeds`,
`riftboundSeeds`), which the regeneration re-inserts and which pin the
contract edges the sampled corpus cannot reach. A seed's description
opening with `negative:` declares it expects an error. A seed the corpus
does not hold with the same input fails the replay until it is
regenerated. Magic's corpus is
curated by hand and has none. The
Magic regenerator still rewrites the expected uuid of any case that now
resolves to a different card, and trusts you to read that diff.

**The Magic corpus is an invariant, not a scoreboard.** It pins Magic
behavior exactly, quirks included - `magic.Rules.FilterCards` short-circuits
a lone candidate only to keep the answers the corpus records. Refactoring
must therefore leave `magic/testdata/magic_test_data.json` byte-identical.
If a change forces a regeneration, Magic matching has drifted: stop and find
the cause. Do not accept the diff as a new baseline.

`slabtitle` pins a verdict per auction title in
`slabtitle/testdata/<game>_golden.tsv`, one table for each game it
reads, all read by one runner, `runGolden` in `slabtitle/golden_test.go`,
which registers an `-update-<game>` flag for every game `Games()` answers.
Each table opens with a `# matcher version:` line, and the test fails when
that line is not the game's current `Version`, so a version bump needs a
regeneration:

```sh
go test ./slabtitle/ -run TestGundamGolden    -update-gundam
go test ./slabtitle/ -run TestLorcanaGolden   -update-lorcana
go test ./slabtitle/ -run TestMagicGolden     -update-magic
go test ./slabtitle/ -run TestOnePieceGolden  -update-onepiece
go test ./slabtitle/ -run TestPokemonGolden   -update-pokemon
go test ./slabtitle/ -run TestRiftboundGolden -update-riftbound
go test ./slabtitle/ -run TestYuGiOhGolden    -update-yugioh
```

The regeneration matches every row again, logs each changed row, and
rewrites only the verdict columns of those rows (status, product, printing,
reason and the slab read, "PSA 10 gemMint") and the version line; row
order, the inputs and the comments stay as they are. A row that moves
between `matched` and any other status, or stays `matched` on another
product or printing, fails the test and leaves the table untouched, unless
`slabtitle/testdata/<game>_flips.txt`, the allow file for that run, holds
its allowance: the title, status, product id and printing it moves to, tab
separated, as the refused run logs it. An allowance covers every row of
that title moving to that verdict and no other. A refused run logs every
change, refused or not, so the whole plan is in view. Any other change
(`ambiguous` to `rejected`, a new reason, another slab) is logged and
written without one. An allowance that allowed no move fails the run once
the table is written. Git ignores the allow file; delete it once the table
is written.

`gradermatch`'s tables, `gradermatch/testdata/<game>_golden.tsv`, one per
game above, state the matcher version too (`gradermatch.Version`, which
moves with the game's `slabtitle` version and with `composeRevision`), and
fail even without a datastore when it is stale: a game's `slabtitle` bump
needs its table regenerated, and a `composeRevision` raise all seven, each
under its datastore, e.g. `go test ./gradermatch/ -run 'TestGolden/magic$'
-update-graders-magic`. That regeneration refuses no move, so read the rows
it logs.

The marketplace reading has tables of its own, run the same way by
`runMarketGolden`: `slabtitle/testdata/ebay_<game>_cases.tsv`, of titles
written for the tests, and, from the directory `EBAY_GOLDEN_DIR` names,
`ebay_<game>_golden.tsv` of real titles, skipped where the variable is
unset or the directory holds no such file. Their version line is the game's
`MarketplaceVersion`, and `-update-ebay-<game>` rewrites both, with
`ebay_<game>_flips.txt` beside each as its allow file:

```sh
go test ./slabtitle/ -run TestMagicMarketGolden    -update-ebay-magic
go test ./slabtitle/ -run TestOnePieceMarketGolden -update-ebay-onepiece
go test ./slabtitle/ -run TestPokemonMarketGolden  -update-ebay-pokemon
go test ./slabtitle/ -run TestYuGiOhMarketGolden   -update-ebay-yugioh
```

The private golden is pinned to the latest version: a bisect over commits
that change a marketplace reading leaves `EBAY_GOLDEN_DIR` unset.

`sealedtitle`'s `TestGolden` reads `ebay_sealed_<game>_golden.tsv` of real
sealed listing titles from the same directory, against the game's datastore,
skipped likewise. Its version line is the game's `sealedtitle.Version`, and
`-update-ebay-sealed-<game>` rewrites the table, logging each changed row;
a row holding only a segment and a title is filled in, which is how a table
is first built:

```sh
go test ./sealedtitle/ -run TestGolden -update-ebay-sealed-pokemon
```

## Conventions

- **gofmt always.** CI enforces it; `gofmt -s -l .` must print nothing.
- **No `reflect`**, tests included: revive's `imports-blocklist` rejects the
  import. Compare with `slices`/`maps` or a comparison written for the type,
  and ask questions about types through `go/types` (see
  `cardmarket/register_test.go`). The reasons are mtgban-website's
  `docs/adr/0002-no-reflect.md`.
- **No global loggers.** Each scraper takes a
  `LogCallback mtgban.LogCallbackFunc` and logs through a tagged `printf`
  helper (`[TAG] `-prefixed). The matcher logs through the `Logger` on the
  `Backend` it is asked through (`b.Logf`), and is quiet while that is nil.
- **Insert via the `Add*` family**, never by appending to the map directly.
  The inventory's `Add`/`AddRelaxed`/`AddStrict`/`AddUnique` enforce
  defaults (NM, qty 1; the buylist's `AddRelaxed`/`Add`/`AddUnique` default
  NM only and keep quantity 0, which means unlimited),
  validate conditions against `FullGradeTags`, refuse a NaN, infinite or
  negative price and a negative quantity, merge duplicates, and keep each
  slice sorted. `Arbit` depends on that sort leaving the NM entry at
  `entries[0]`. `AddUnique` is the strictest gate and **ignores price**;
  `AddCheapest` keeps the cheapest offer per grade and seller.
- **Grades go through `mtgban.ParseCondition`.** It reads the spellings
  stores share; a word a store reads its own way (CardTrader's "Played",
  Cardmarket's scale) is mapped first, in that scraper's `<tag>Condition`
  helper. A refusal logs `printf("unsupported %s condition", text)`.
- **`ErrUnsupported` is a silent-skip signal**, not a failure. In a scraper's
  preprocess loop: skip `ErrUnsupported`, but log `AliasingError` (call
  `.Probe()` to dump the candidates) and every other error as a data-quality
  alarm.
- **Concurrency = `mtgban.WorkerPool`.** New fetch code uses it; do not
  hand-roll goroutine/channel pools. Cancelling the context stops dispatch but
  lets in-flight workers finish.
- **`sync.Map` is a last resort.** First, no shared state: compute per
  call, or precompute at load into the immutable `Backend`, as the game
  rules do with their tables. Then the simple shapes: an immutable
  snapshot swapped through an `atomic.Pointer`, an atomic counter or flag,
  or one goroutine that owns the state. Only when none of those fit, a
  plain map behind a `sync.Mutex`, which says what it is and is read with
  the lock held. Reach for `sync.Map` only for a read-mostly cache of
  unbounded keys whose reads measurably cannot afford a lock, and put the
  measurement in the comment. The one such use is the `Normalize`
  cache in `matcher/replacer.go`, and #1380 is about removing the need
  for it.
- **No call folded into an `if`'s init-statement**, tests included: assign
  first, then test - `id := f(x)` then `if id != ""`, and `err := f()` then
  `if err != nil`. A bare comma-ok map lookup, `if v, ok := m[k]; ok`, is the
  only form that stays combined; a comma-ok with an added condition splits
  too. This is for new code - older code still folds calls, and that is not
  a sweep target.

## matcher: the game seam

### GameRules

`Match()` is one pipeline shared by every game. The steps that differ per game
are dispatched through the `GameRules` interface in `matcher/rules.go`:
`Prefilter`, `AdjustName`, `AdjustEdition`, `AliasEdition`,
`FilterPrintings`, `CandidateSets`, `FinalizeCandidates`, `FilterCards`,
`IsUnsupported`, `IsToken`, and `PlainNumber` (read `rules.go` itself - each
method carries a paragraph explaining what it owns and why). `IsUnsupported`
is asked at every `Stage`, each seeing different text: the storefront's
wording, the canonical name and edition, and the resolved printing. A game's
loader attaches its implementation through `b.Complete(rules)`, its last
call, which runs `SetRules` once every finish is filed; a `Backend` that
never got rules returns `ErrDatastoreEmpty` from `Match` rather than
panicking. `DefaultRules` implements every hook but `Prefilter`,
`AdjustName`, `AliasEdition`, `FilterCards` and `PlainNumber`, so a game
always writes those.
One optional capability sits outside the interface: `ValidatePrinting`
(`matcher/validate.go`) asks a `printingValidator`, which only Magic
implements and only abugames reaches.

Two properties of the seam matter when writing a hook. First, core retains
language handling and shared token/oversize admission, but games own candidate
edition selection and final ambiguity policy. `DefaultRules.CandidateSets`
tries exact names, partial names, then all editions; `PromoWildcard` requests
all editions. Magic overrides this policy and trims World Championship cards
before the core language filter, preserving its historical ordering. Second,
hooks receive `InputCard` by pointer and may mutate it; those mutations persist
through the rest of the pipeline and remain visible to the caller.

`FilterCards` receives its candidates as a `[]CandidateSet`, one per set
`CandidateSets` admitted, sorted by set code. An implementation keeps that
order, or imposes its own as Magic does, so the slice it returns is the same
on every call: it feeds the user-visible aliasing diagnostics.

### Games register themselves

Each game package ships `rules.go` (its `GameRules` implementation), a
`Load(io.Reader) (*matcher.Backend, error)` function, and a `register.go`
whose `init()` calls `matcher.RegisterGame(name, Load)` - the
`database/sql` driver idiom - under the name of its own package: `magic`,
`lorcana`, `riftbound`, `onepiece`, `yugioh`, `fleshandblood`, `pokemon`,
`gundam`, and `palworld`.

The consequence is that **a game only exists if something imports it**. A
consumer blank-imports the games it needs, or blank-imports
`matcher/games` to get all of them (`cmd/bantool` does the latter); asking
`Open` for a game nothing registered is an error naming the games that are.

### Datastore loading

`matcher.Open(name, reader, opts...)` loads the named game's datastore: it runs
exactly one loader and hands back the `*Backend`, stamped with the game it
was loaded as (`b.Game`). Options such as `WithSealedIDs` act inside
`Open`, before the backend is returned, so the immutability rule holds.
There is no global datastore: every lookup is a method on the backend a
caller holds, a scraper is built on one
(`mtgban.NewScraper(b, name, opts...)`) and matches against it alone,
and a test builds the backend it needs and passes it. `RegisteredGames()`
lists what is currently linked in. `internal/datastore.Read(game, path)` is
`Open` over a path that may be a file, an `http(s)://` URL or a `b2://`
object, `.xz` or not; a suite reads its game's file that way once, in a
helper that hands the backend to each test. `ReadDated` is `Read` that also
answers the envelope's `meta.date`, from the same single read;
`cmd/auctionmatch` loads its `-datastore` that way, so any of those paths
serves, and the date it stores on a verdict is the datastore's own.

There is no auto-detection. The caller always knows the game - bantool reads
it off the registry key its target sits under, a test off the package it sits
in - and trying every registered loader in turn would decode AllPrintings
once per game before reaching Magic's, behind a buffer of the whole file.

`Backend` is exported and every lookup is one of its methods (`b.Match`,
`b.GetUUID`, `b.GetSetByName`, ...); there are no package-level functions
of the same name, and no backend the package keeps for you.

The non-Magic loaders share one shape, and a new or changed loader
keeps it:
- `Load` reads only the `{"meta":…,"data":…}` envelope. It refuses
  anything else, and any card missing its id or name, as "not a <Game>
  datastore". The per-finish loaders (One Piece, Yu-Gi-Oh, Flesh and
  Blood, Pokemon, Gundam, Palworld) also refuse an entry with no finish and
  check the envelope's `game`; Lorcana and Riftbound, which publish a
  `printings` list per card, skip a card with no usable printing and check
  no `game`. A card filed in a set the file does not list is skipped.
- The loader builds with `matcher.NewBackend(spaces...)`, files through
  `AddPrinting`, `AddCanonicalName`/`AddName`, `AddPromoType`, `AddRarity`
  and `AddSealed`, folds per-finish entries with `GroupProducts`,
  `SoldFinishes` and `DefaultPrinting`, and ends with `b.Complete(rules)`,
  which builds every index.
- Cards are read by the names every datastore publishes: `setCode`,
  `number`, `image`, and `baseSetSize`, `language` and `watermark` where
  the game has them. The exceptions read a game's own fields: Lorcana's
  `images` (a thumbnail the common `image` lacks), `fullName`, `variant`
  and `printings`, and Riftbound's gallery-native fields under
  `pageProps.page.blades[]`.
- A card's store ids are read from its `identifiers` object first and from
  `externalLinks` when `identifiers` lacks one. A new loader decodes
  `identifiers` and fills its links through `matcher.LinkID` and
  `matcher.LinkString` right after `Load` decodes and checks the envelope, before
  anything reads them.
- `IsOversized` comes from the game's oversized promo type (Pokemon also
  reads the Jumbo Cards set, `PR-1528`). `Language` is
  `cmp.Or(card.Language, "English")`, since core's filter drops a
  non-English candidate; Riftbound, Gundam and Palworld, whose datastores
  publish no language, set `"English"` outright. `Complete` sorts `AllSets`
  before `IndexSets`.
- `b.Rarities` and `b.Colors` are the datastore's `properties` orders,
  through `RarityNames` and `ColorNames`, and each set's `Rarities` and
  `Colors` are sorted by them with `RaritiesOf` and `ColorsOf`. A card's
  rarity is stored through `b.AddRarity`, spelled by `RarityName`
  ("superrare"); a rule or display wanting the published words ("Super
  Rare") asks `b.RarityLabel`.

### Tables before code

New-set and new-promo support is almost always **data**, not logic:

- edition name aliases → `matcher/magic/editions.go` (`EditionTable`) for
  Magic; One Piece, Pokemon and Yu-Gi-Oh keep their own `editionAliases`,
  Riftbound its `storefrontEditions`;
- card↔number disambiguation → `matcher/magic/variants.go`
  (`VariantsTable`), which scrapers reach as `magic.VariantsTable`;
- Magic promo detection rules → `matcher/magic/callbacks.go`
  (`promoTypeElements`);
- per-set special cases that genuinely need code → the filter callbacks in
  `magic/callbacks.go`, or the load-time patch tables in `magic/mtgjson.go`
  (the `switch set.Code` blocks) together with the companion data in
  `magic/table.go`.

Adding a `switch` case to a `Rules` hook is the last resort. The terminal
per-card `switch inCard.Name` at the end of `magic.Rules.AdjustEdition` is
itself a standing "tables before code" violation; do not grow it without a
good reason. Read the `Match` pipeline in `matcher/matcher.go`, and the
ordering notes in `SPECIFICATIONS.md`, before editing any stage.

Every non-Magic game needs far less of this, and shares the shape: each
embeds `matcher.DefaultRules` (`Rules struct{ DefaultRules }`, and Lorcana,
Flesh and Blood and Pokemon carry tables built at load beside it) and
overrides only what it actually needs different. All of them rely on
`DefaultRules` - a real no-op - for `FinalizeCandidates` and `IsToken`, and
all but Pokemon for `FilterPrintings`, which Pokemon uses to hold oversized
and metal-card listings to those printings. All of them
implement their own `Prefilter`, `AdjustName`, `AliasEdition`, `FilterCards`
and `PlainNumber`, which is where a game's actual vocabulary - its editions
and its number shapes - lives, and all but Lorcana, Palworld and Riftbound
their own `AdjustEdition`;
`DefaultRules.AdjustEdition` applies the game's `AliasEdition` and nothing
else. Finishes are
not a game's to name: every one is read through `matcher.FinishSlug`, as
TCGplayer prices it, and `matcher.Finishes` is the table of those names
(`docs/finishes.md`). A few games additionally override one hook for a
narrow, real check: Lorcana and Yu-Gi-Oh override `IsUnsupported` at the
wording stage (Lorcana drops puzzle-insert, story-insert and cruise-promo
products and the `"Discard" Card` markers; Yu-Gi-Oh drops its unsupported
shelves, storefront character-art cards that carry no collector number, OTS
Tournament Pack numbers past the set's English run, and foreign-language
numbers the datastore does not carry),
Pokemon at the answer stage (a metal-card listing that answered
with a plain printing), and Pokemon overrides `CandidateSets` to fold
`*Promos` shelves into its loose-edition pass and to add, on every pass,
the subsets filed inside a set it selects: a set coded `<parent>-<suffix>`
whose name opens with its parent's, such as a Trainer Gallery. The
real, shared work across all of them is edition and number normalization in
`Prefilter`/`AdjustName`/`AdjustEdition`/`AliasEdition` and the
number-and-finish disambiguation in `FilterCards`.

### Search API

Every scraper matches through `Match()`; no game has a separate search
path for store listings. The one exception is `slabtitle`, which reads
auction slab titles with a reader per game and calls `Match()` only to
confirm the product and printing it chose, because `Match()` fills in what a
storefront leaves out and a title's silence must stay open
(`docs/adr/0009-slab-titles-matched-by-hand.md`). The core lookup surface is
in `matcher/api.go`: `GetUUIDs`, `GetUUIDsInSet`, `GetSealedUUIDsInSet`,
`Names`, and the `Search*` family.

## Adding a scraper

1. New package with the standard layout: `<store>.go` (struct plus
   `Load`/`Inventory`/`Buylist`/`Info`), `api.go` (client and auth),
   `preprocess.go` (store text → `InputCard` → `b.Match()`), optional
   `sealed.go`.
2. Keep the scraper's state in unexported fields: `logCallback`,
   `maxConcurrency` where it fans out, inventory/buylist plus timestamps,
   and the `*matcher.Backend` the constructor was handed. Follow
   `starcitygames` for an API-backed store or `strikezone` for an
   HTML-scraped one. The `register.go` constructor (step 4) copies what
   bantool passes in `mtgban.Options` (`LogCallback`, `Affiliate`,
   `TargetEdition`, and secrets through `opts.Secret`) onto those fields.
   A store whose retail and buylist halves can run alone implements
   `mtgban.ScraperConfig`, whose `SetConfig` receives `DisableRetail` and
   `DisableBuylist`; the registry refuses to build half of a store that
   does not.
3. Fetch with `WorkerPool` plus a client from `mtgban.NewHTTPClient`.
4. Add a `register.go` whose `init()` calls `mtgban.Register(name, games,
   constructor)`: `name` is the bare registry key the store has always
   been known by (`coolstuffinc_sealed`, `starcitygames_sealed`), the same
   spelling under every game, and `games` is every game the scraper prices.
   Blank-import the package in `cmd/bantool/main.go`: `targets()` walks
   `matcher.AllGames` × `mtgban.Registered(game)` to build the option
   table, so a registered scraper needs no entry written there by hand,
   only the import, and is immediately selectable as `-game <game> -store
   name`. Add one row per target to `internal/workflowgen/targets.go`
   and run `go generate ./internal/workflowgen`, which writes its
   `bantool-<game>-<store>.yml` workflow, dispatched on `<game>-<store>` and
   `<game>-all`; never edit a generated file by hand, since the package's
   test fails CI on any file its row does not reproduce.
   `cmd/bantool/workflows_test.go`'s
   `TestEveryTargetIsScheduledByItsOwnWorkflow` fails the build if a
   registered target has no workflow scheduling it, a workflow names a
   target that is not registered, or a file's dispatch types are wrong.
   `.github/workflows/README.md` says what a row holds.
5. Set the right `ScraperInfo` flags: `MetadataOnly`, `QuantityPriority`,
   `NoQuantityInventory`, `SealedMode`, `GradedMode`, `AuctionMode`,
   `CreditMultiplier`, `CountryFlag`, `Family`, and `Game` - every scraper sets
   `Game` explicitly, `matcher.GameMagic` included; nothing reads as Magic
   by default. `Family` is the store's short code (`CK`, `TCG`), the same
   on every scraper of that store and on every game; `mtgban.NewScraper`
   refuses a scraper without one. A new store picks a code no other store
   uses, and keeps it: lowercased, it is the store's key in mtgban-website's
   API plans, which subscriptions store, so a rename strands them.
6. The constructor takes the datastore first and nothing naming a game:
   `NewScraper(b *matcher.Backend, ...) (*T, error)`. A scraper that prices
   more than one game reads which one from `b.Game`, so it cannot be
   told one game and matched against another's datastore. The vendor's own
   naming for its games - slugs, catalog ids, department numbers - stays
   exported, because the package's own API helpers take one (`Search`,
   `SCGBuylistURL`, `NewGNClient`); what a caller does not need it for is
   building a scraper. One `map[matcher.Game]<vendor value>` per package sits
   between the two and both converts and validates, and a game the map does
   not hold is refused at the constructor, a datastore that names no game
   included, rather than anything silently defaulting to Magic. A
   single-game scraper keeps no map and relies on its registration, which
   `mtgban.NewScraper` checks against `b.Game`. `Info()`
   reads the game back off the backend, `info.Game = x.backend.Game`, rather
   than switching a vendor value back into one; keep every read that drives
   a run on the vendor value.
7. A scraper that takes a catalog, a bridge or another typed input needs a
   case in bantool's `scraperResources`, and one that can only run one half
   for some game needs a half override in `targets()` (or, better, to
   disable that half itself from `b.Game`).

### Adding a sealed scraper

A sealed scraper reads the store once: the run that prices a product also
publishes the store's id for it, `mtgban/non-mtg-sealed` collects that id
from the price file, and later runs match by it (`SPECIFICATIONS.md` §2.6,
"Store ids on sealed products"). `bazaarofmagic/sealed.go` is the one to
copy. On top of the steps above:

1. Register it as `<store>_sealed`. Both halves of the loop go by that
   ending: non-mtg-sealed reads the price files of `*_sealed` scrapers only,
   and the workflow hands Magic's id file to those alone.
2. Set `OriginalID` on every inventory and buylist entry to the store's own
   product id: the product's, not a variant's or SKU's, and the same on both
   sides. Without it nothing is collected and the store stays matched by
   name.
3. Choose the identifier name, `<store>Id` in the style of `gamenerdzId`,
   and keep it: the id files and the datastores store it.
4. Match in this order, in every game: the product whose `Identifiers` hold
   the store's id; then nothing at all where `b.IgnoresSealedID` knows the id,
   skipped without a line; then an outside id the store publishes; then the name.
   Read names through `b.ResolveSealed`, for Magic too; where a store's
   Magic titles order their words freely it answers too few of them, and
   `bazaarofmagic`'s `sealedIndex` is the way out. Do not skip a product for
   having no id: no price is published for it, so its id is never collected.
5. Refuse a name match on a product that already holds an id of the store,
   and refuse what is unsure: an id collected from a wrong match keeps it
   wrong until a person corrects it.
6. Return an `mtgban.SealedMatch` from the matching, log the refusals by
   reason (a product that is no sealed product at all is skipped without a
   line), and end the run on `CountSealedVia`'s "Priced <n> products by id,
   <n> through a bridge, <n> by name".
7. Add the store at the end of non-mtg-sealed's `stores.yaml`, its `id` and
   its `scraper`. That is all the change there, for every game, and the two
   can merge in either order.

To see it working, run the scraper, then non-mtg-sealed's `sync`: the run
after that should count its products "by id". Outside Magic the ids come back
through the datastore, so that takes its next build too.

### Adding a game

A game is named in `matcher` first and reaches the scrapers from there:

1. Add the `matcher.Game` constant in `matcher/game.go` and list it in
   `matcher.AllGames`. Its value is the game's own lowercase name, the one
   its loader registers under and the one flags, workflows, bucket paths and
   every dump spell it with. `matcher/game_test.go` pins it and checks
   every constant has a loader behind it, so pick it once and do not rename
   it later.
2. Register the matcher side: a loader (`NewBackend`, the `Add*` helpers,
   `Complete`), a `GameRules` implementation and a `register.go` under
   `matcher/<game>/` calling `RegisterGame` with the constant from step 1,
   plus the blank import in `matcher/games/games.go`.
3. Per storefront that carries it: one constant naming the vendor's own
   spelling beside that package's existing ones, and one line in its
   `<recv>Games` map. cardmarket, coolstuffinc and starcitygames also need
   the game's resolver in their per-game resolver map (`gameResolvers`,
   `retailResolvers`/`buylistResolvers`, `catalogResolvers`), and cardmarket
   a `BridgeUseOf` row and, to pre-filter `Market`, a `marketFilterParams`
   row.
4. Per scraper that should run it: add the game to that store's own
   `register.go` (its `mtgban.Register` games list) alongside the map entry
   from step 3, and add its row to `internal/workflowgen/targets.go`, then
   run `go generate ./internal/workflowgen` (`.github/workflows/README.md`).
   Nothing is
   written in `cmd/bantool/main.go` itself - `targets()` derives the entry
   from the registry, and it is reachable at `-game <game> -store <store>`
   as soon as the registration lands.
5. Wire the game's datastore into `.github/workflows/ci.yml`: a cache job
   calling `cache-b2.yml`, a `test-<game>` job whose `run:` is a single
   `go test ... -v` line listing every package whose tests read the game,
   and the job in `mtgban-ci`'s `needs`. Add its path variable to
   `internal/vocabulary/read.go`'s `Games`, keyed by that constant.

For TCGplayer specifically, the per-game scrapers `TCGGame` and `TCGGameIndex`
are built from the `tcgplayer` package's `tcgGames` map, which associates a
game with the TCGplayer category serving it. Adding a game there is one table
entry plus the bantool options and workflows; both scrapers read the products
they price from the game's catalog dump, which the datastore publish writes
beside the datastore. Magic is in that map like every other game.

## Gotchas

- A `Backend` is immutable once loaded: its maps, slices, cards and rules
  are shared by every scraper built on it and must not be mutated. Replacing
  a datastore means loading a new backend and building new scrapers on it;
  nothing is published process-wide. A report reads the backend it is
  handed as its first argument, and a nil one returns no rows at all;
  `ArbitOpts` only filters. See
  `docs/adr/0004-localized-matcher-and-scraper-registry.md`.
- Everything that reads a datastore is a method on `*Backend`, including
  the `magic.Has*Printing` helpers (they take the backend first).
  `ExtractNumber` and `ExtractNumberAny` read no datastore and stay
  package-level functions, along with `Normalize`, `Title`, `ExtractYear`,
  `SplitVariants` and the rest.
  Keep new identification lookups on `b`, including in callbacks.
- The Magic promo-type constants (`PromoTypeBoosterfun`, `PromoTypeBuyABox`,
  `PromoTypePrerelease`, `PromoTypePromoPack`, `PromoTypeThickDisplay` and the
  rest) live only in `matcher/magic`. Core keeps no shim copies, so code
  that resolved them from `matcher` fails to compile until it imports
  `magic` - deliberately, since core cannot import `magic` and a duplicated
  constant would drift silently where a build error names the symbol.
- Foil and etched flags coming from scrapers are often wrong. `output()`
  clamps them against the printing's real finishes - trust the matcher, not
  the input.
- A scraper probe (a retry or shelf redirect that calls `b.Match` on
  rewritten wording) must check where it landed, not only `err == nil`: an
  edition naming no set that holds the card widens to every printing, and
  Magic's `FilterCards` passes a lone candidate without reading its number.
  Compare the landed `SetCode` and `Number` with what the probe asked for,
  as `coolstuffinc`'s `pokemonLandsAt` does.
- `Normalize()` has deliberate *protection* entries that map a string to
  itself (`"waste land"`, `"trial and error"`, `"goblin // soldier"`, and
  `"welcome to"` kept whole as `"welcometo"`).
  Changing the replacer table can silently re-alias unrelated cards; run the
  full matcher suite after any edit there.
- The insert-time sort invariant matters: `Arbit` assumes `entries[0]` is the
  NM entry, and that ordering is a *side effect* of `insert()`, which `add()`
  calls. A
  change to that sort breaks `Arbit` silently. Pin the ordering in
  `mtgban/base_test.go` before touching it.
- `Mismatch`'s `defaultGradeMap` covers NM/SP/MP/HP plus `PO` at 0. A
  condition that is unknown, or that maps to zero, causes the pair to be
  *skipped* - not zero-priced - because a zero factor cannot be divided by.
  The reference's own grade is divided out before the probe's is applied, so a
  non-NM reference is not compared against a rescaled copy of itself.
- `Card.Legalities` is populated only by the MTGJSON loader, so it is nil for
  every non-Magic card.
- `Card.Variant`, the words that tell a printing apart, is set only by the
  Gundam and Yu-Gi-Oh! loaders (the datastore's `variant`) and the Riftbound
  loader (the gallery `subtitle`); it is empty for the other games.
  `Card.PromoSource` is set only by Lorcana.
- `Backend.Logger` is the one field a caller sets on a loaded backend; set
  it before sharing the backend, since a write races with `b.Logf`.
- An `InputCard` whose `Language` is `"English"` keeps that spelling (only
  the code `"en"` folds to the default), so it counts as a named language:
  a listing that matches nothing returns `ErrUnsupported`, which scrapers
  skip silently, rather than a logged wrong-variant error, and an id hit on
  a token is refused.
- `WriteBuylistToCSV` is the one CSV writer taking a middle `creditMultiplier`
  argument; `GetExchangeRate` returns the *reciprocal* - a multiply-to-USD
  factor.

## Git / commits

- **No `Co-Authored-By` lines** in commit messages.
- **Wrap commit subject and body at 80 columns.**
- **Keep the subject short, case by case, and the body to a few lines**:
  the why and the number that proves it. An investigation or table that
  runs longer goes in a file under `docs/`, committed with the change, and
  the body points at it. Comments stay two or three lines the same way.
- Commit messages follow the existing `area: imperative summary` style, e.g.
  `matcher: dedup hashes via per-norm membership set`. Game sub-packages
  use their full path as the area, e.g. `matcher/riftbound: ...`.
- Do not commit compiled binaries, datastore JSON, or scraped CSVs. The
  current `.gitignore` catches `*.exe`/`*.dll`/`*.so`/`*.dylib`/`*.test` and
  `*.csv`, but **not** extensionless Go binaries and **not** datastore
  `*.json` files, so check `git status` before staging.

## Task-specific guides

- **Scraper log noise, refusals, or a suspicious cross-vendor / buy-vs-ask
  price**: read `docs/agents/noise-sweep/README.md` before starting. It
  covers ranking targets from CI refusal lines and site-captured spreads,
  replaying a vendor's feed through the production path rather than
  hand-built `Match()` calls, classifying each shape into scraper table /
  matcher rule / datastore gap, and the report format the work is graded by.
- **Aligning the datastore loaders, or changing what a datastore
  publishes**: read `docs/agents/loader-cleanup/README.md` before starting.
  It covers:
  - auditing what the datastores publish against what the loaders read;
  - proving a refactor changes no backend, with the harness beside it;
  - proving a matching change on the scrapers' own paths;
  - the order a field change needs across datastore-gen, this repo and the
    site.
- **Auditing a game's whole Cardmarket catalog**: read
  `docs/agents/cardmarket-census/README.md` before starting. It walks every
  product the way `Index.walkCatalog` does, grades each landing against the
  datastore's Cardmarket ids, CardTrader's links and the published dumps, and
  lists the shapes found so far with the layer that fixed each.
