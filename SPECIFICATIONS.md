# go-mtgban - Architecture & Development Specification

**Module**: `github.com/mtgban/go-mtgban` (Go 1.26)
**License**: dual AGPLv3 + commercial (see [LICENSING.md](LICENSING.md))

go-mtgban is a trading-card market-data platform: it scrapes retail
inventories and buylists from many card stores and marketplaces,
normalizes every listing to a canonical card identity, and computes arbitrage
opportunities between them. Magic: The Gathering is the primary game; others
are supported alongside it - Disney Lorcana, Riftbound (the League of
Legends TCG), One Piece, Yu-Gi-Oh, Flesh and Blood, Pokemon, Gundam and
Palworld - each with its own datastore, its own matching rules, and its own
set of scraper targets.

The system has three layers. `cmd/bantool` runs the scrapers under scheduled
GitHub Actions and uploads per-store JSON snapshots; a long-running consumer
(the reference one is `mtgban-website`, see §7) loads those snapshots plus the
matcher datastore and serves search / pricing / arbitrage.

```
cmd/* tools, GitHub Actions                          orchestration & ops
─────────────────────────────────────────────
scraper packages (tcgplayer/, cardkingdom/, ...)     one package per store
slabtitle/, auctionmatch/                            auction titles → cards (§2.8)
ebaymatch/                                           eBay listings → cards (§2.9)
internal/matchrun/                                   the loop both share
─────────────────────────────────────────────
matcher/                                             game-agnostic core
  + matcher/{magic,lorcana,riftbound,onepiece,     per-game loaders & rules
      yugioh,fleshandblood,pokemon,gundam,palworld}    (one per game)
─────────────────────────────────────────────
mtgban/                                              interfaces, records, analysis
```

---

## 1. `mtgban/` - core framework

### 1.1 Interface hierarchy (`mtgban/mtgban.go`)

Two disjoint half-hierarchies - sell-side and buy-side - over a shared
`Scraper` base, plus a `MultiScraper` mixin for aggregate platforms:

```
Scraper        Load(ctx) error; Info() ScraperInfo
├── Seller     + Inventory() InventoryRecord
│   └── Market + MarketNames() []string   (also embeds MultiScraper)
└── Vendor     + Buylist() BuylistRecord
    └── Trader + TraderNames() []string    (also embeds MultiScraper)

MultiScraper   InfoForScraper(name) ScraperInfo + Scraper
Carter         Activate(ctx, user, pass) error; Add(ctx, InventoryEntry) error
GenericEntry   Pricing() float64; Condition() Condition; Qty() int
ScraperConfig  SetConfig(ScraperOptions)   // DisableRetail / DisableBuylist
```

A `Market` is **purely sell-side** and a `Trader` **purely buy-side** - there
is no cross-half method. A platform that both sells and buys (TCGplayer,
Cardtrader, Cardmarket) implements *both* interfaces on one type; because both
embed `MultiScraper`, the shared `InfoForScraper` is unambiguous. Its
`Inventory()` returns one merged record where each entry carries `SellerName`,
and `InventoryForSeller(market, name)` (`mtgban/base.go`) projects out a single
seller by filtering on that field; `BuylistForVendor` is the buy-side twin.

`GenericEntry` abstracts over the differently-named price fields - both
`InventoryEntry` and `BuylistEntry` implement it, with `Pricing()` returning
`Price` and `BuyPrice` respectively (do **not** assume a single field name).

`Carter` is an optional cart-automation hook; it does *not* embed `Scraper`,
and no scraper in this repository or in mtgban-website implements or asserts
it. (Its `Add` is unrelated to `InventoryRecord.Add`.) `ScraperConfig` is an
optional mixin that `mtgban.NewScraper` applies by type assertion when a
caller asks for one half alone; a scraper that does not implement it is
refused a half-only run. `Inventory()` and `Buylist()` return what `Load`
collected; nothing loads lazily.

### 1.2 Records and entries

`InventoryRecord = map[string][]InventoryEntry` and
`BuylistRecord = map[string][]BuylistEntry` - both keyed by the matcher
UUID. The key is a string by convention; the `Add*` path does **not**
type-check it against the backend (sealed scrapers, for instance, insert the
product UUID directly without calling `Match()` - see §3). A key exists only
with at least one entry: `Add*` is the one way to write a record, and it only
appends, so readers such as `Arbit` take a card's first entry as given. A
record built by hand or a dump written by anything else must keep to this.

- `InventoryEntry`: `Quantity` (the copies sold at `Price`), `Available`
  (every copy of the entry's variant on sale at any price, zero where the
  store does not say), `Conditions` (a `Condition`, named by `NM` through
  `PO`), `Price` (USD), `URL`, `SellerName`, `Bundle` (part of a
  direct-shipping hub), `OriginalID` (store product id), `InstanceID` (SKU),
  `CustomFields map[string]string`, `ExtraValues map[string]float64`, and
  `Slab` (a grading service's label - grader, score, label - for a copy
  sold in a slab, nil for a raw one; see ADR-0006).
- `BuylistEntry`: swaps `Price` for `BuyPrice` + `PriceRatio` (buy/sell
  ratio, a desirability signal) and `SellerName` for `VendorName`.

A scraper reads a store's grade text with `ParseCondition`, which knows the
spellings stores share and returns `ErrInvalidCondition` for anything else.
A slab's grade is `Slab.Fold()` (PSA 9 is NM), set by the scraper; a slab
scored by a grader with no fold table (TAG, SGC) is
`Slab.ScoredWithoutFoldTable()` and published as NM under its score, with
nothing logged (`Slab.GraderWithoutFoldTable()` asks the grader alone; see
ADR-0008); any other slab it cannot read is published as NM with
`UnreadSlab`, keeping the store's wording, and logged with `UnreadSlabFormat`.

**Insertion semantics** (`add()` in `mtgban/base.go`) - the de-dup engine
every scraper relies on. Defaults are applied first, and the two sides differ:
both default an empty condition to `NM`, but only the inventory side
defaults a zero quantity to `1`. An inventory entry with a `Slab` is checked
first: with no condition, an unsupported grader, or a score off the 1-10
half steps it is refused with `ErrInvalidCondition`, never defaulted. A
buylist entry with quantity `0` keeps that value, which `Arbit` reads as
"unlimited". Conditions outside
`FullGradeTags = [NM SP MP HP PO]` are rejected with `ErrInvalidCondition`,
a NaN, infinite or negative `Price` or `BuyPrice` with `ErrInvalidPrice`, and
a negative quantity with `ErrInvalidQuantity`. A price of zero is kept: Card
Kingdom publishes an out-of-stock card as an entry carrying its link alone.
Then a strictness cascade against existing entries for the same card. An
entry whose `Slab` differs from an existing one's (two slabs, or a slab and
a raw copy) is another offer and never meets that entry in the cascade:

| Method       | strict | Behavior on duplicate                                          |
|--------------|--------|----------------------------------------------------------------|
| `AddRelaxed` | 0      | same condition+price+seller → merge `Quantity` and `Available`, unless their `InstanceID`s differ |
| `Add`        | 1      | merge as `AddRelaxed`, but error if URL, quantity and Bundle are also identical |
| `AddStrict`  | 2      | error if condition+price+seller already present                |
| `AddUnique`  | 3      | error if condition+seller already present - **ignores price** (one per condition) |

`AddUnique`'s gate is the strictest and deliberately *ignores price* - its
check is separate from `AddStrict`'s, not a nested superset. Where several of
a store's listings land on one card, `AddCheapest` keeps the cheapest offer per
condition and seller, holding the `Available` copies of all of them, and every
slab. The buylist has no `AddStrict`: `AddRelaxed` (strictness 0, merges; a
duplicate with quantity 0 is a no-op), `Add` (1, error on identical
quantity+condition+price+vendor) and `AddUnique` (2, error on a second entry
at one condition and vendor, whatever the price). Duplicates wrap
`ErrDuplicateEntry`. Each entry is placed by `insert()` (`base.go`) with a
binary search: condition index in `FullGradeTags` first, then price
**ascending** for inventory / **descending** for buylist, then quantity
descending; ties go last, and a merge deletes the entry and re-inserts it.

Where a store's buy grade is the worst copy its price takes, the scraper ends
its load with `BuylistRecord.FloorGrades`, which files each better grade at the
offer below it, per vendor. With `raise` (abugames, facetofacegames) that offer
also replaces a better grade's lower one; without it (strikezone) a grade's own
offer always stands.

**This sort produces a load-bearing invariant: `entries[0]` is the NM entry**
(more precisely, the lowest-index *present* grade). `Arbit` reads
`blEntries[0]` as the NM offer - the comment in `mtgban/arbit.go` states it
outright - and the CSV writers emit rows in the same order. Any change that
reorders entries, or flips the sort direction in `insert()`, silently corrupts
both. `TestSort` in `base_test.go` pins the order; run it after touching
the add path.

`ScraperInfo` carries identity (`Name`, `Shorthand`, `CountryFlag`, and
`Game`) plus behavior flags consumed by the analysis layer. `Game` is of type
`matcher.Game`, the game's own lowercase name, the one its datastore loader
registers under: the constants `matcher.GameMagic`, `GameLorcana`,
`GameRiftbound` and the rest (`matcher.AllGames` lists every one).
Every scraper sets `Game` explicitly, `GameMagic` included: the zero value
names no real game, so an unset field is a bug to fix rather than a reading
of Magic. Giving it a type of its own is what settles which naming a scraper is *built*
from: a multi-game scraper reads `b.Game` off its datastore, converts it to the
vendor's own naming through one unexported map, and reports `Game` back from
the backend. The vendor's spellings stay exported - each package's API
helpers take one - but nothing outside has to know them to ask for a game. The scrapers that serve more than one game are
cardgamecorner, cardmarket, cardtrader, coolstuffinc, facetofacegames,
gamenerdz, games401, miniaturemarket, starcitygames, strikezone, tcgplayer's
`TCGGame`/`TCGGameIndex`/`TCGSYPList`, and vegassingles. The behavior flags
are `MetadataOnly` (index prices only, no conditions or quantities),
`QuantityPriority` (a `MetadataOnly` source whose quantities still count;
set only by `tcg_syplist`), `NoQuantityInventory`,
`SealedMode`, `GradedMode` (a singles seller of slabs only, every entry
with its `Slab`; it is named for its store, so the flag and the shorthand
are what tell it apart), `AuctionMode` (a live auction house: every price is a
bid, not an ask, so it stays out of price comparisons; ADR-0007), `CreditMultiplier`
(store-credit ratio), `Family` (the store's short code, shared by all its
scrapers and required by `NewScraper`; lowercased, it is the store's key in
the site's API plans, so it never changes), plus
`InventoryTimestamp`/`BuylistTimestamp` (`*time.Time`; **nil = never
loaded** - used as the load-completion sentinel).

`BaseSeller`/`BaseVendor` with `NewSellerFromInventory`/`NewVendorFromBuylist`
wrap pre-built records (used when deserializing and when unfolding markets, or
when a consumer already holds an `InventoryRecord`/`BuylistRecord`).
`UnfoldScrapers` decomposes a mixed `[]Scraper` into flat
`[]Seller, []Vendor` - it must run **after** `Load()`. A Market or Trader is
split per name through `InventoryForSeller`/`BuylistForVendor`, each part
taking `InfoForScraper(name)`, and any half whose record is empty is dropped;
timestamps are not read. `CountScrapers` is the pre-Load-safe counterpart:
it counts Market and Trader names, and a plain seller or vendor as one.
`ErrInventoryLoad`/`ErrBuylistLoad` mark which half of a `Load` failed, so a
caller can keep the other.

### 1.3 Arbitrage engine (`mtgban/arbit.go`)

`ArbitOpts` is resolved into an internal `resolvedOpts` with
`Rate` defaulting to 1.0 and `ProfitabilityConstant` defaulting to **0** (it
is only applied when the caller sets it `> 0`). Card-level filtering
(`filterCard`) runs once per UUID in this order: rarity denylist → foil/etched
(`NoFoil`/`OnlyFoil` - etched counts as foil) → sealed-without-decklist skip
(`SealedDecklist`) → reserved-list-only → edition deny/allow lists (matching
either edition name or set code) → `Languages`/`OnlyLanguages` →
per-edition collector-number range (numeric numbers only) →
`CustomCardFilter(co)`, which can both skip the card and return a price
multiplier. A card the backend does not hold is skipped first. The shared
`arbitrage` step skips a pair priced zero on either side.

`Arbit(b, opts, vendor, seller)` then, for each buylist card present in the
inventory:

1. Take `blEntries[0]` (NM by sort invariant); skip if
   `PriceRatio > MaxPriceRatio` or `BuyPrice < MinBuyPrice`.
2. For each inventory entry: condition denylist, seller allowlist (also
   matched against `CustomFields["SubSellerName"]`, a Cardtrader detail),
   `OnlyBundles`, `MinQuantity` (skipped when the seller reports
   `NoQuantityInventory`), `MinPrice`, then `CustomPriceFilter` (its factor
   composes multiplicatively with the card factor).
3. Effective sell price = `Price × customFactor × Rate`. If the entry is not
   NM, linear-scan `blEntries` for the same condition; no matching condition
   → skip (no cross-grade arbitrage is fabricated).
4. Compute `difference = buy − sell` and `spread = 100·difference/sell`
   straight from the buylist entry's `BuyPrice`; enforce `MinDiff`,
   `MinSpread`, `MaxSpread`. `Arbit` does **not** apply
   `CreditMultiplier` - that field is metadata a consumer (or
   `WriteBuylistToCSV`) applies for itself when it wants store-credit
   pricing.
5. Tradable `qty = min(invQty, blQty)` (buylist quantity 0 = unlimited).
   **Profitability** = `difference^0.4 · (difference / (sell + k))^0.6 · (1 + log10(qty)/4)`,
   or **0** when the difference is not positive (the powers are NaN there;
   the website's negative modes reach these rows with `MinSpread` -30),
   where the quantity weight is 1 for qty ≤ 1 and is exported as
   `ProfitabilityQuantityWeight(qty)`: ten copies weigh 1.25, a hundred
   1.5, so a stack of copies does not lift a thin spread over a wide one.
   The return weighs more
   than the profit: 0.50 → 1 outranks 50 → 55, and 25 → 30 outranks
   5 → 6. `k` is `ProfitabilityConstant`, added to the price the return is
   measured on to dampen cheap cards (default 0). The exported
   `Profitability(sell, buy, qty, k)` is the one place the index is
   computed, for a consumer scoring rows of its own. Enforce
   `MinProfitability`.

Results are `[]ArbitEntry{CardId, BuylistEntry, InventoryEntry, Difference,
Spread, AbsoluteDifference (= diff·qty), Quantity, Profitability}`.

`Mismatch(b, opts, reference, probe)` is the seller-vs-seller analogue. It
shares the card filter, applies the condition denylist and `MinPrice` to
reference entries as well as probe entries, and does not apply
`MaxPriceRatio` or `MinBuyPrice`. It compares across grades instead of
requiring an exact condition match. `defaultGradeMap` is the ladder
`NM=1, SP=0.8, MP=0.6, HP=0.4, PO=0`, and the reference price is scaled by
`invGrade / refGrade` - dividing out the reference entry's own grade before
applying the probe's, so a non-NM reference is not compared against a
rescaled copy of itself. A pair whose grade is missing from the map or is
`≤ 0` (which `PO` is) is skipped with `continue` rather than silently priced
at zero. The result carries `ReferenceEntry` instead of `BuylistEntry`, and
`NoQuantityInventory` bypasses the qty gate here too.

`mtgban` imports no game package; a report that reads one game's rarities,
borders or promo types lives with its caller.

### 1.4 Concurrency, serialization, utilities

`WorkerPool[T,R]` (`mtgban/pool.go`) is the standard fetch primitive:
N worker goroutines (a concurrency below 1 is raised to 1) consume an
unbuffered item channel and push results to a result channel; a dispatcher
goroutine feeds items until done or `ctx` is cancelled - cancellation stops
*dispatch* but lets in-flight workers finish, so partial results are
preserved. `consume(R)` runs on the caller's goroutine, so consumers need no
locking. Worker errors go to a `logErr` callback and `WorkerPool` returns
nothing, so whether a lost item fails a run is each scraper's own choice
(some count failures and fail the run, others publish a partial walk).
Logging across the codebase is via injected
`LogCallbackFunc = func(format string, a ...interface{})` fields, never
globals.

`NewHTTPClient(opts...)` (`mtgban/http.go`) is the one way a scraper builds
an HTTP client: a retryablehttp client exposed as `*http.Client`, quiet by
default, bounded per attempt (2m to the response headers, 10m in all, 10s
dial, 30s keep-alive) and retrying with retryablehttp's defaults. Options
change one thing each: `WithHTTPLogCallback` (logs each retry, query
stripped), `WithHTTPTimeout`, `WithHTTPHeaderTimeout`, `WithHTTPRetries`,
`WithHTTPRetryWait`, `WithHTTPBackoff`, `WithHTTPCheckRetry`,
`WithHTTPErrorHandler`, `WithHTTPCheckRedirect`, `WithHTTPTransport` (wraps
inside the retries) and `WithHTTPWritesOnce` (a POST or PATCH is retried
only on a dial failure or a 429).

**Registry and options** (`registry.go`, `options.go`, `auth.go`). A
scraper package calls `Register(name, games, Constructor)` from `init`;
it panics on a nil constructor, an empty game list or a name registered twice
for one game, and `Registered(game)` lists the names sorted.
`NewScraper(b, name, opts...)` refuses a nil backend, one naming no game, an
unregistered name (listing what is registered) and a request disabling both
halves; it wraps the constructor's error with the name, refuses a scraper
whose `Info().Family` is empty, and for a half-only request requires
`ScraperConfig`. `Options` carries `Authenticator` (`Secret(name)`;
`MapAuthenticator` treats an empty value as missing, and no authenticator
answers `ErrMissingSecret`), `LogCallback`, `MaxConcurrency`, `Affiliate`,
`TargetEdition`, the two `Disable*` flags, and typed resources set with
`WithResource(name, v)` and read with `Resource[T](o, name)`, which packages
wrap as `WithCatalog`, `WithBridge` and the like.

**Collision reports** (`suspect.go`). `SuspectPricings(inv, bl, threshold)`
lists cards whose best buy at a grade is at least `SuspectRatioThreshold`
(90) percent of the lowest ask at it; `CollapsedPricings(bl, threshold)`
lists one vendor paying several prices at one grade, high over low at least
`CollapsedRatioThreshold` (2). bantool logs both after every run.
`sealed.go` holds the sealed scrapers' placement bookkeeping (`SealedVia`,
`SealedMatch`, `CountSealedVia`, `DropSealedExtras`).

`mtgban/json.go` round-trips `{info, inventory, buylist}`
(`WriteSellerToJSON`/`ReadVendorFromJSON`, etc., reconstructing
`BaseSeller`/`BaseVendor`). The reader decodes as a stream, one card at a
time; unknown keys are skipped, a `null` side reads as empty, and a
truncated file is an error. The writers nil the timestamp of a side they do
not write. `mtgban/csv.go` defines layered headers -
`CardHeader` (UUID/Name/Edition/Finish/Number/Rarity) extended into
`InventoryHeader`, `MarketHeader` (+Seller/Bundle), `CartHeader` (+ids),
`BuylistHeader` (+Trade Price), `ArbitHeader`, `MismatchHeader` - with
writers auto-selecting the header from the data shape (the inventory
writer takes the widest any entry needs: `CartHeader` if one carries an id,
else `MarketHeader` if one names a seller or is a bundle; the arbitrage and
mismatch writers add Seller/Bundle on the same any-row rule), and loaders
(`LoadInventoryFromCSV(b, r, flags...)`, `LoadBuylistFromCSV`) skipping bad
rows when passed `false` instead of stopping at the first one. Every writer
refuses a nil backend and silently skips a card it cannot resolve; a
four-field pipe id (`id|name|edition|finish`) is written as given. The
inventory loader accepts pipe ids, the buylist loader refuses ids the
datastore does not hold.
**`WriteBuylistToCSV(b, buylist, multiplier float64, w)` is the one
writer with a multiplier argument** (all others are `(b, data, w)`); it
computes the Trade Price column as `BuyPrice × multiplier`.

`mtgban/utils.go` supplies `GetExchangeRates(ctx)` and
`GetExchangeRate(ctx, currency)` (fawazahmed0 currency CDN,
`@latest`/unpinned), which return the **reciprocal**, i.e. a
*multiply-to-USD* factor, not the raw quoted rate. A currency quoted at zero
or below is left out. It is one GET through `NewHTTPClient`; its test
reaches the network and skips when the feed is unreachable.

---

## 2. `matcher/` - the matching engine

The hard problem: store listings name cards inconsistently
("Lightning Bolt (Borderless) - MH2 *F*"), while prices must key on an exact
printing. matcher resolves free text to a unique UUID across hundreds of
sets and dozens of promo classes.

The package is **game-agnostic core plus one package per game**. Core owns the
`Backend` data model, the `Match()` skeleton, normalization, the search API and
the sealed-product API; the `matcher/<game>` packages (`magic`,
`lorcana`, `riftbound`, `onepiece`, `yugioh`, `fleshandblood`, `pokemon`,
`gundam`, `palworld`) each own their datastore loader and the game-specific
identification logic that core dispatches through the `GameRules` interface.
The dependency runs one way only - the game packages import core, core never
imports a game package - which is what keeps the vocabularies from bleeding
into each other.

### 2.1 Games, loaders, and the `Backend`

**Registration.** Loaders register themselves in the style of `database/sql`
drivers (`matcher/datastore.go`):

```go
type GameLoader func(io.Reader) (*Backend, error)

func RegisterGame(name Game, load GameLoader)  // panics on nil or duplicate
func RegisteredGames() []Game                  // registration order
```

Each game package has a `register.go` whose `init()` calls `RegisterGame`,
under the name of its own package - `"magic"`, `"lorcana"`, `"riftbound"`,
`"onepiece"`, `"yugioh"`, `"fleshandblood"`, `"pokemon"`, `"gundam"`,
`"palworld"` - so a consumer activates a game with a blank import and pays
for nothing it does not use:

```go
import _ "github.com/mtgban/go-mtgban/matcher/magic"
```

`matcher/games` is a meta-package that blank-imports every game, for
consumers that want them all with a single import; `cmd/bantool` does
exactly that. The trade-off is spelled out in its doc comment: it links every
game and its transitive dependencies into the binary.

**Loading.** The caller names the game:

```go
func Open(name Game, reader io.Reader) (*Backend, error)
```

`Open` loads exactly the named game and returns the `Backend`, stamped with
the name it was loaded as (`b.Game`). There is no global datastore to install
it into: a caller holds the backend and asks it. Asking for a game nothing
registered fails with an error naming the games that are.
There is no auto-detection: trying every registered loader in turn would
decode AllPrintings through each foreign decoder before Magic's, behind a
buffer of the whole file. bantool reads the game off the registry key its
target sits under; a suite names its own in the helper that loads it.

**No global backend.** Every lookup is a method on `*Backend`; the package
keeps no datastore of its own and no package-level logger (`b.Logger`, read
through `b.Logf`, is the caller's to set). A scraper is built on a backend
with `mtgban.NewScraper(b, name, opts...)` and matches against that one
alone; two games can be priced in one process by two backends. A backend is
immutable once loaded: maps, slices, card pointers and rules are shared by
everything built on it. Replacing a datastore is loading another backend and
building new scrapers on it. See
[ADR-0004](docs/adr/0004-localized-matcher-and-scraper-registry.md), which
supersedes the global publication of ADR-0002 and ADR-0003.

**Backend as a type.** `Open()` returns an independent `*Backend`. Magic's
identification callbacks search that backend, including The List's Game Day
exception and the token lookup in its generic-promo check; its exported
`Has*Printing` helpers take the backend first. A process serving several
games keeps one backend per game and asks each.

**Rarities and colours.** A set lists its rarities and colours in its game's
order: rarities rarest first, each one lower-case word as `RarityName`
spells it ("Super Rare" is `superrare`), and colours as the game names
them, with `colorless` and `multicolor` last. The backend keeps both
orders, `b.Rarities` and `b.Colors` (`mtgRarities` and `mtgColors` for
Magic), for a caller listing a game's values without walking its sets.
`b.RarityRank` places any spelling of a rarity in that order with one map
lookup, built by `IndexRarities` at load, so ranking every card a search
examines allocates nothing. A card carries its rarity spelled the same way,
through `b.AddRarity`, which keeps the words the datastore published it as
in `b.RarityLabels`. A reader wanting those words asks `b.RarityLabel`:
Yu-Gi-Oh's rules split a rarity into words, Gundam's look for it in a
listing's wording, and a page displays it. Cards carry their colours by the
names their sets list, Magic's colour identity included: its loader spells
MTGJSON's letters out (`W` is `white`).

`Arbit`, `Mismatch` and the CSV readers and writers take the
backend as their first parameter; `ArbitOpts` carries optional filters and
nothing else, and a nil backend gives a nil report. Custom callbacks doing
auxiliary lookups use the same backend, and so does a caller naming the card
behind an `ArbitEntry`, since the entry stores a card ID rather than its
datastore.

Every accessor is an instance method, `GetUUIDsInSet`, `GetSealedUUIDsInSet`
and `Names` included; `AllPromoTypes` is a field.
`ExtractNumber` reads no datastore and stays a package-level function.

**What the Magic loader does** - data *repair*, not just indexing. This is the
heavyweight path, and it lives entirely in `matcher/magic/mtgjson.go`
(`magic.Load`), with its companion tables in `matcher/magic/table.go`
(the missing PALP/PELP tag lists, `forcedLanguages`, `languageSets`,
`packedLike`, `commanderKeywords`, `sldJPNLangDupes`, the guild lists and the
Magic color-name map) and the two-sided token minting in
`matcher/magic/tokenpairs.go`. Core's `matcher/table.go` retains only the
language maps (`LanguageCode2LanguageTag` and its inverse).

- `skipSet()` drops online-only / art-series / empty sets. Tokens are filed
  under the set mtgjson names in `tokenSetCode`, called `"<set> Tokens"`, and
  promoted into its card list; a token whose name a real card answers to gets
  a `" Token"` suffix.
- A per-card patch `switch set.Code` (STA/PLST frame strips, SLD per-number
  finish/tag/frame fixes, CMB1/CMB2/MB2 playtest renames, PALP/PELP flavor
  tags, PMIC/PPC1 promo flags, DFT/SLX/TBTH/TMC/UNK tweaks) fixes upstream
  MTGJSON gaps; FBB and 4BB take Italian and Japanese names and images from
  the `forcedLanguages` table rather than from the switch. Border and frame
  effects are filed as promo types (borderless, extendedart, showcase,
  retroframe after `PromosForEverybodyYay`, except PLST/ULST), and an
  attraction's lights go in `Identifiers["attractionLights"]`.
- `deriveTokenPairs` mints the two-sided token entities and files them under
  both face orders and each face (`Identifiers["derivedTokenPair"]` and the
  `TokenPair*` indexes); the package exports the lookups scrapers use
  (`MatchTokenPairing*`, `TokenPairAgrees`, `SplitTokenPairName`,
  `NamesTwoFaces`, `NormalizeTokenFace` and the rest).
- `tcgplayerAlternativeFoilProductId` cards are split into a second foil card
  with a `_f` UUID and `★` number suffix; some sets are duplicated
  (LEGITA/DRKITA/4EDALT, the foreign black-border language sets such as
  FBBFR and FWBDE from `languageSets`, `packLike`, and the SLD/PURL JPN
  language dupes; see `docs/foreign-black-border-languages.md`). Every copy's UUID
  carries its tag (`_ita`, `_alt`, `_jpn`); only a copy filed in its
  original's set carries it on the number too, and a copy in the original's
  language loses a tie to it (`FinalizeCandidates`).
- Same-name double-faced cards collapse to one name, flagged via
  `Identifiers["isDFCSameName"]`. Scryfall image URLs and `ReleaseDateTime`
  are precomputed. `SourceProducts[finish]` is filtered through
  `isBaseSealed`/`contentsContainCard` (direct containment per finish - it
  deliberately does *not* recurse into nested sealed sub-products).

The non-Magic loaders are far simpler converters with no patch
tables. Each keeps the game's rarity and colour orders on the backend, read
from the datastore's `properties` (`b.Rarities` through `RarityNames`,
`b.Colors` through `ColorNames`), and derives each set's `Rarities`/`Colors`
by them once the cards are in, through `matcher.RaritiesOf`/`ColorsOf`;
Lorcana additionally derives `IsFoilOnly`/`IsNonFoilOnly`.
Lorcana, Pokemon and Riftbound read `BaseSetSize` from the datastore's
`baseSetSize`; the other datastores publish none. Each loader sets a
card's `Language` to `"English"` where the datastore names none (Lorcana,
One Piece, Yu-Gi-Oh, Flesh and Blood and Pokemon through
`cmp.Or(card.Language, "English")`; Riftbound, Gundam and Palworld, whose
datastores publish no language, always), on
purpose: core `Match`'s language filter drops candidates whose `Language`
differs from English whenever more than one survives, so leaving the field
empty would turn every legitimate aliasing result into a bogus wrong-variant
error.

**Every card's set is listed.** datastore-gen refuses to publish a card
filed under a set the file does not list. Its `validate.Check` fails with
`card %q in unknown set %s` (`internal/validate/validate.go`), and each of
its builders `log.Fatalln`s on a validation error before it writes
the file. MTGJSON, Magic's source, files every card inside its set and always
carries the card's `identifiers`. Every datastore loader but Lorcana's skips
a card whose set is not listed (`b.Sets[code] == nil`); Lorcana's has no such
guard and would dereference a nil set. The loaders build a name's
`Printings` from every card without checking its set, the rules read each of
those codes back through `b.Sets[code]`, and the Magic loader writes its own
entries (`mtgjsonId`, `tokenSetCode`) into a card's `Identifiers` without
making the map first. A datastore written by anything else has to keep to
the same rule.

**Riftbound in particular.** The datastore is the official card-gallery
payload served by the Riftbound site, enriched by
`github.com/mtgban/datastore-gen`, which stamps every printing with its
TCGplayer product id and appends the promotional printings the gallery does
not carry; that repository publishes a ready-made file daily to a private
bucket. Two consequences show up in the rules: the datastore builder
marks the sets it appends with `Type == "promo"`, and Riftbound's `FilterCards`
refuses those printings unless the input edition itself resolves to a promo set
(promos reuse the main sets' collector numbers, so they would otherwise alias
every base card). Each printing is registered in the finishes its card's
`printings` list publishes, keyed by `FinishSlug`; most of the game is sold
in one finish only, and a card with no usable printing is skipped. The
gallery publishes no language, so the loader sets `"English"` itself, as the
Gundam and Palworld loaders do.

**Building a backend.** A datastore game's loader calls
`matcher.NewBackend(spaces...)` (`datastore.go`), which makes the maps and
one empty `ExternalIdentifiers[space]` per id space the game publishes. It
then fills `Sets` and files cards through the build helpers:
`AddPrinting(card, uuid, finish, names...)` (makes the `CardObject`, appends
to `AllUUIDs` and to each name's `Hashes` bucket; a uuid already filed keeps
what it holds), `AddCanonicalName` (the first spelling of a normalized name
keeps the key) and `AddName` (the search lists), `AddPromoType`,
`AddRarity`, and `AddSealed(uuid, name, setCode, image, ids)` with
`SealedIdentifiers`. `GroupProducts`, `SoldFinishes` and `DefaultPrinting`
fold per-finish datastore entries into products. Every loader, Magic
included, ends with `b.Complete(rules)`, which sorts `AllSets`, the name
lists and `AllPromoTypes`, runs `IndexSets` (lowest code wins a normalized
name), `SortSealed` (which builds the sealed-name index), `IndexSetUUIDs`,
`IndexRarities` and `sharePrintings` (every entry of a name shares one
read-only `Printings` slice), and attaches the rules with `SetRules` last,
because it reads every printing's `FoilUUIDs` into the set of known finishes.
Nothing else in production calls those steps. The Magic loader assigns its
maps directly rather than through the `Add*` helpers, and builds the
`Backend` as a literal, but finishes with `Complete` like the others. A
datastore id is opaque: no loader or lookup parses it for shape.

**Indexes on `Backend`** (`matcher/backend.go`): `AllSets` and `Sets`
(code → `*Set`); `NormalizedSets` (normalized set name → `*Set`); `UUIDs`
(UUID → `*CardObject`); `CanonicalNames` (normalized → canonical); `Tokens`;
`Hashes` (normalized name → UUID list); `ExternalIdentifiers`, one map per
`IDSpace` (`idspace.go`): MTGJSON, Scryfall, TCGplayer (Magic's etched
product ids included), Multiverse (Magic) and Cardmarket (Lorcana, One Piece,
Pokemon). A bare id walks MTGJSON, then Scryfall, then TCGplayer; Multiverse
and Cardmarket ids answer only through `ConvertID`. Then `AlternateProps`
(flavor and face names); `PromoTypeLabels` and `RarityLabels` (the words a
datastore published); the sorted name and sealed-name arrays backing prefix
and contains search (`SearchRegexp` scans card names over `AllUUIDs`
instead, and `SearchEquals` reads `Hashes`); `SetUUIDs` and `SetSealedUUIDs`
(per-set sorted UUID buckets); `AllPromoTypes`, `SLDDeckNames`,
`CommanderKeywordMap` and the Magic token-pair indexes (`TokenPairIndex`,
`TokenPairIDByUUIDs`, `TokenPairIDByBothNames`); the partitioned
`AllUUIDs`/`AllSealedUUIDs`; `Logger`, the one field a caller sets, before
sharing the backend; and the unexported sealed-name index, known finishes and
`rules GameRules` that `Complete` builds and attaches.

A few of those deserve their own note:

- **`UUIDs` holds pointers.** `map[string]*CardObject`, and `GetUUID` hands
  the pointer straight back. The object is shared with every other caller and
  **must never be modified after the load completes** - both the field and the
  accessor say so in-source. Copy before mutating.
- **`NormalizedSets` is built by `IndexSets()`**, called from `Complete`. It
  visits set codes in sorted order so that two sets normalizing to the same
  name resolve deterministically - lowest code wins.
- **`SetUUIDs` is built by `IndexSetUUIDs()`**, also called from `Complete`,
  once `UUIDs` and `AllUUIDs` are in. Nothing else fills this bucket -
  unlike `SetSealedUUIDs`, which `AddSealed` builds as each sealed product is
  filed - so a backend that skips `Complete` (a hand-built test fixture, say)
  answers `GetUUIDsInSet` with nothing and no error. Scraper and site tests
  that build a backend by hand call the steps directly.

**UUID scheme and finishes.** The source datastore's UUID identifies a
printing; a card that exists in several finishes registers each one
explicitly in `Card.FoilUUIDs`, a finish → UUID map the loaders populate.
Magic's carry a suffix there (`_f` for foil, `_e` for etched, and
split foil printings also carry `★`/`†` number suffixes). The datastore games
key every finish by the name TCGplayer prices it under (`FinishSlug`:
`nonfoil`, `coldfoil`, `1steditionholofoil`), read off the finish the entry
publishes and never off its uuid; `nonfoil` and `foil` also name the printings
a caller's bare flags answer with. `Card.Finish` records that name for the
specific stored UUID, which is what keeps two entries apart when the `Foil`
boolean alone cannot. `matcher.Finishes` is the table of those names, their
TCGplayer spellings, print runs and foilness; `docs/finishes.md` has the rules
around it.
These UUIDs are first-class: resolve them only via `GetUUID`/`ConvertID`.

**Data model.** `Card`, `CardObject`, `Set` and `SealedProduct` are core types
declared in `matcher/backend.go`; the MTGJSON-shaped `AllPrintings`
structures are the Magic loader's own, in `matcher/magic/mtgjson.go`.
`CardObject` is a `Card` plus the resolved `Edition`/`Foil`/`Etched`/`Sealed`.
`Card` carries the MTGJSON field set, including `Legalities map[string]string`
(JSON tag `legalities`, format → legality) - populated only by the Magic
loader and **nil for every other game's** cards, so consumers must handle
that. It also carries the cross-game additions described above:
`FoilUUIDs`, `Finish`, `Images` (at minimum a `"full"` and a `"thumbnail"`
URL) and `PlainNumber` (the collector number as a person writes it, the game's
marks and decorations off).

**No compatibility shims.** The Magic promo-type constants live only in
`matcher/magic`; core keeps no re-declared copies of them, and code
reading `PromoTypeBoosterfun` and friends imports the `magic` package. Core
cannot import `magic` (it would cycle), so a shim would have to duplicate the
values rather than alias them, and a duplicated constant that silently
drifts is worse than a build error that names the symbol.

### 2.2 Normalization (`matcher/replacer.go`, `matcher/utils.go`)

`Normalize()` trims, lowercases and runs a single `strings.Replacer` that
deletes spaces, punctuation, brackets, quotes, dashes, invisible formatting
marks and the `/` and `|` separators, drops `" and "`, `" to "` and `" & "`,
folds accented letters to plain ASCII and shortens a run of underscores (a
blank in a card name) to five, and folds the Roman-numeral codepoints.
*Protection* entries map a name to itself so it keeps what the rest would
strip (`"waste land"` stays distinct from "Wasteland", `"trial and error"`
from "Trial // Error", `"goblin // soldier"` keeps its separator), and
`"welcome to"` becomes `"welcometo"` so the `" to "` rule leaves it whole.
`Normalize` is memoized in a bounded cache (an `atomic.Pointer[sync.Map]`,
keys over 160 bytes not cached, reset when full), the codebase's one
`sync.Map`. `Equals`/`Contains`/`HasPrefix` are normalized comparisons used
everywhere, and `CloseName` allows a prefix, a suffix or an edit distance of
two. Editing this table can silently re-alias unrelated cards; **run the full
matcher test suite after any change.**

`ExtractNumber()` pulls the first collector number `< 1993` from a string
(1993 separates numbers from years), refusing a string that names a month
(a date) and skipping ordinal fields (`30th`) to read on; it preserves
single-letter suffixes lowercased (`123s` prerelease, `123p` promo pack) and
understands PLST's `SET-123` format. `ExtractYear()` handles `'06`/`M15`
style abbreviations. `SplitVariants()` splits the parenthesized fields stores
use to distinguish printings while protecting legitimately-parenthesized
names such as *Erase (Not the Urza's Legacy One)* and *B.F.M.*; every
game's `Prefilter` hook but Pokemon's calls it. The
other shared word and number helpers games and scrapers use live in
`utils.go` too: `SaysWord` (a whole word, case-folded), `PlainOrdinal`,
`CanonicalTail`, `IsPromoHeading`, `TrimEdition`, `Cut`, `Title` and
`ParsePrice`.

Magic's promo dates live in `matcher/magic/mtgjson.go`, including
`BuyABoxInExpansionSetsDate` (2018-04) and `PromosForEverybodyYay` (2019-10).
Magic's candidate-set policy consults them; core does not know which dates
admit promo siblings. The other date thresholds and the
`PromoType*`/`FrameEffect*`/`BorderColor*` vocabulary also live in that game
package.

### 2.3 Input and ID matching

`InputCard` (`matcher/card.go`) is
`{ID, Name, Variation, Edition, Foil, Finish, Language}` plus flags that are
exported because the per-game rules packages set and read them across the
package boundary: `BeyondBaseSet` and `OriginalName` are internal matcher
state (`json:"-"`), while `PromoWildcard` is part of the serialized input
(`json:"PromoWildcard,omitempty"`). It carries the exported `Is*()`
predicates `IsFoil()` and `IsEtched()`, built on normalized comparisons. The
promo wording a game reads lives in that game's package, Magic's in
`matcher/magic/inputcard.go`.

`(b *Backend) MatchID(inputID string, finishes ...bool)`: `finishes[0]` = foil,
`finishes[1]` = etched. The id is looked up as sent, never parsed for shape:
first in `UUIDs` (which is how an `_f`/`_e` UUID hits directly), then in
`ExternalIdentifiers` along the MTGJSON, Scryfall, TCGplayer walk. If the
stored finish already matches the request it returns immediately, else it
re-derives via `output()`. If the requested finish lives on a *different
printing*, it scans the card's `Variations` for a finish twin: a set-mate
with the same `ExtractNumberValue`, the same language and no primary finish
in common. An etched request nothing sells etched is asked again as foil.

The other id entry points:

- `MatchIDFinish(id, finish)` answers a finish by name. A sealed id answers
  itself; the name goes through `FinishSlug`, and an empty slug is
  `ErrCardUnnamedFinish`. `FinishUUID` answers `FoilUUIDs[slug]`, else
  reaches a print run of the same treatment for a finish the datastore
  knows; for a vendor id an etched printing answers foil, and set-mates sold
  under the same product are tried next. A miss is `ErrCardUnnamedFinish`
  when no printing in the datastore is sold in that finish, else
  `ErrCardWrongFinish`.
- `MatchIDLanguage(id, language)` answers the printing's copy in another
  language, where the datastore loads one (Magic's foreign data).
- `FinishSiblings(id)` lists every uuid of a printing (base, foil, etched,
  then the rest sorted, then its twins' finishes); `IsFinishTwin` asks the
  twin test alone.
- `ValidateID(in, opts)` (`validate.go`) is strict: the name must be the
  card's name, face, flavor name or front half; the language and finish must
  resolve (with `AllowFinishSiblings`, through a sibling, two different
  answers being an `AliasingError`); and `Match` on the same input must
  return the same id. `ValidatePrinting` asks an optional
  `printingValidator` interface outside `GameRules`, which only Magic
  implements. abugames is their one caller.
- `MatchInSet`, `MatchInSetNumber` and `MatchWithNumber` scan one set by
  name or number.

`output(card, foil, etched)` is the finish reconciler. It first clamps the
requested flags against the printing's actual `Finishes` - a foil request for
a nonfoil-only printing degrades gracefully, a foil-only printing upgrades
automatically - and then resolves the clamped finish through `card.FoilUUIDs`,
where every loader registers a UUID per finish. Only a `Card` without a
registered map falls back to the `_f`/`_e` suffix rules. Lorcana adds a
wrinkle here: when a variation names a foil sub-type, its `FilterCards`
re-keys a copy of `FoilUUIDs` so that the flag-driven resolution lands on
that sub-type's UUID rather than the primary foil's - a direct mention of the
exported sub-type name wins, and failing that, TCGplayer's convention of calling
every sub-type past the primary cold foil "Holofoil" resolves when the card
stores exactly one such sub-type. The tolerance for wrong foil flags from
scrapers is a deliberate design point - **trust the matcher's finish, not the
scraper's input.**

### 2.4 The `Match()` pipeline and `GameRules`

`Match` is a `Backend` method (`matcher/matcher.go`). It owns the
skeleton; game-specific stages are dispatched through
the `GameRules` value the loader attached. `matcher/rules.go` defines
its methods:

```go
type GameRules interface {
    Prefilter(b *Backend, inCard *InputCard)
    AdjustName(b *Backend, inCard *InputCard)
    AdjustEdition(b *Backend, inCard *InputCard)
    AliasEdition(b *Backend, edition string) string
    FilterPrintings(b *Backend, inCard *InputCard, editions []string) []string
    CandidateSets(b *Backend, inCard *InputCard, editions []string) []string
    FinalizeCandidates(b *Backend, inCard *InputCard, cards []Card) []Card
    FilterCards(b *Backend, inCard *InputCard, candidates []CandidateSet) []Card
    IsUnsupported(b *Backend, inCard *InputCard, co *CardObject, stage Stage) bool
    IsToken(b *Backend, name string) bool
    PlainNumber(number string) string
}
```

`AliasEdition` spells an edition string the way the datastore names its set,
card-free, for `GetSetByName`'s last resort; `IsToken` names a token by
wording alone, for a game whose checklists and rules tips describe one
without a token type of its own; `PlainNumber` (described above, under "Data
model") names a game's collector-number shorthand. Finish names are no
game's hook: every one is read through `FinishSlug`.

Two contracts matter when implementing it. **Hooks receive the `InputCard` by
pointer and may mutate it**; mutations persist for the rest of the pipeline
*and* are visible to the caller after `Match` returns - the Magic
`AdjustEdition` sets `PromoWildcard` and `BeyondBaseSet` that way, and later
stages read them. And **`FilterCards` receives its candidates in order**:
core hands it one `CandidateSet` per admitted set, sorted by set code, each
with the printings of the input's name filed there (a set holding none is
still listed, with no cards). An implementation keeps its result in an order
that does not change between calls, because that result feeds the
user-visible aliasing diagnostics; the datastore games return it in set code
order, and Magic sorts its own by set code and number.

A `Backend` with no rules attached returns `ErrDatastoreEmpty` from the name
path - checked explicitly before the prefilter runs.

The pipeline:

0. A backend with no sets returns `ErrDatastoreEmpty`, before the id path.
1. **Language resolution** (`language.go`) - the foil flag is read off the
   variation; `Language` is mapped through `LanguageCode2LanguageTag` (`"en"`
   becomes `""`), or else title-cased word by word to the first known tag;
   then the first tag `SaysWord` finds in the edition or the variation (never
   the name) overrides it. `"English"` is neither a code nor a tag, so it is
   kept as `"English"` and counts as a named language below. Core owns this.
2. **Id fast path** - if `ID` is set, `MatchIDFinish` when `Finish` is set,
   else `MatchID`. `ErrCardWrongFinish` is returned at once; any other error
   falls through to the wording. A hit in another language than the listing
   names first tries `MatchIDLanguage`; then the hit is *validated*. A wrong
   language resets the input to the resolved card's name, edition and number
   and falls through to full matching; a token id with any language named
   returns `ErrUnsupported`; and `rules.IsUnsupported` at `StageAnswer`
   rejects prerelease / promo-pack / serialized claims the resolved card does
   not carry (upstream tags lag releases), and for Pokemon a metal-card
   claim. This runs before the rules are known non-nil, so the hook call is
   guarded.
3. **Name surgery** - `rules.Prefilter`. Magic's version handles the
   Binderpos `Name [Edition]` syntax (resolving the bracket as a set name,
   falling back to variation, with the TCG `PP`-prefix promo-pack quirk),
   parenthesized variants via `SplitVariants()`, ` - ` suffix variants, and a
   prefilter renaming playtest/token name collisions (Red Herring,
   Unquenchable Fury, Shapeshifter). Lorcana splits only the parenthetical,
   because its names are themselves "Character - Title". Riftbound splits the
   parenthetical too but first gates on promo-only names, since promotional
   printings keep their storefront names verbatim. Core re-checks the foil
   flag afterwards, in case the prefilter moved a finish hint into the
   variant.
4. **Unsupported gate** - `rules.IsUnsupported` at `StageWording`, checked
   before name resolution on the storefront's own wording.
5. **Canonicalization** - `CanonicalNames[Normalize(name)]`. A token whose
   normalized name a card also answers to is filed under
   `Normalize(name)+"token"`, and that key wins when the edition names a
   token set or the variation says "Token". On a miss, `rules.AdjustName`
   (Magic: typo/token/number fixups and flavor-name resolution via
   `AlternateProps`; Lorcana and Riftbound: a prefix fallback for feeds that
   truncate "Character - Title" names, plus Riftbound's champion-first legend
   remapping) sets `OriginalName` when it changed the name, and the lookup is
   retried. Final miss → `ErrUnsupported` for tokens/oversize, else
   `ErrCardDoesNotExist`.
6. **Edition adjustment** - `rules.AdjustEdition`. For Magic this is the
   long ladder in `matcher/magic/rules.go`: `EditionTable`
   aliases ("Alpha" → "Limited Edition Alpha", Universes Beyond names, …),
   variation-implies-edition rules ("Invocation" → Amonkhet Invocations),
   Commander-product parsing, and a terminal `default: switch inCard.Name` of
   per-card fixups. Lorcana and Riftbound keep the default `AdjustEdition`,
   whose `AliasEdition` trims the storefront noise ("Disney Lorcana: …",
   "Riftbound: League of Legends …", a trailing "Singles"). Core then
   returns `ErrUnsupported` for a listing saying "Oversize" when the card
   has no oversized printing, and asks `rules.IsUnsupported` again at
   `StageEdition`, now with the canonical name and adjusted edition.
7. **Set selection** - `Printings4Card()`, then `rules.FilterPrintings` when
   more than one printing survives, the token key was used, *or* the name
   after `AdjustName` ends in "Token" (single-printing token names still
   need filtering). An empty result is `ErrCardNotInEdition`, or
   `ErrUnsupported` for tokens/oversize. Then a call to `rules.CandidateSets`
   chooses the set codes, core sorts and dedupes them, and fills one
   `CandidateSet` per code from the name index: every
   printing filed under the name's `Normalize` spelling in those sets, once
   whatever finishes it is sold in, so printings spelled apart by case or
   punctuation stay reachable. A derived token pair is skipped, so a
   listing reaches one by id alone.

   `DefaultRules` tries exact normalized edition names, then partial names,
   then all printings. `PromoWildcard` keeps all printings, as used by Gundam
   and One Piece. It applies no Magic promo or World Championship policy.

   Pokemon overrides the loose pass to retain its promo-shelf fallback: when
   generic promo wording names no exact edition, `*Promos` shelves join loose
   edition matches before the fallback to all printings. This prevents an
   unresolved promo edition from resolving straight to an ordinary printing.

   Pokemon's `FilterPrintings` holds a listing saying oversized to the sets
   printing the card oversized at its number, and one naming a metal card to
   the sets holding its metal printing. TCGplayer files both on shelves (Jumbo
   Cards, Miscellaneous Cards & Products) that the card's own set, which is
   what a storefront writes, never reaches.

   Magic owns its passes in `magic/candidates.go`: exact
   edition matches can enroll the `P<code>` promo sibling (or the base set in
   reverse); loose matches admit generic promos and recent bundle/BaB sets;
   and the final fallback admits all printings, skipping the minted language
   sets when an edition was given. Japanese wording suppresses
   sibling expansion, World Championship skips loose matching, and Secret
   Lair or `PromoWildcard` skips both narrowing passes. A lone printing still
   bypasses expansion. Date thresholds retain strict before/after boundaries.
8. **Card-level disambiguation** - `rules.FilterCards`, run
   **unconditionally**, a lone candidate included: Lorcana enforces the
   collector number in this hook, and skipping it would let a wrong-numbered
   card through. Magic short-circuits *inside* its own hook - a single card
   in a single set is returned as-is, so a lone candidate matches even when
   the variation carries junk - which is the game's choice rather than the
   skeleton's. `rules.FinalizeCandidates` then applies final game policy.
   Magic keeps only the first World Championship candidate and drops a
   minted copy in the same language as its original (`originalOverCopy`);
   other games retain ambiguity. This hook runs **before** core's language
   filter, so Magic keeps its first candidate even when it is in another
   language. The language filter then runs when a language is named or more
   than one card survives: it keeps a card whose language contains the named
   one, and with none named drops every non-English card.
9. **Verdict** - 0 cards: `ErrCardWrongVariant` (or `ErrCardMissingVariant`
   if no variation was given, `ErrUnsupported` if a language was named,
   `"English"` included);
   1 card: `output()` plus a final `rules.IsUnsupported` at `StageAnswer`;
   2+: `AliasingError`, whose `Probe()` returns all candidate UUIDs -
   consumers log these as data-quality alarms (and, like `mtgban-website`,
   may pick the newest printing from `Probe()`).

Error taxonomy (`matcher/utils.go`): `ErrDatastoreEmpty`,
`ErrCardUnknownID`, `ErrCardDoesNotExist`, `ErrCardNotInEdition`,
`ErrCardWrongVariant`, `ErrCardMissingVariant`, `ErrCardWrongFinish`,
`ErrCardUnnamedFinish`, `ErrUnsupported`, and `*AliasingError{Message,
Dupes}`, which reports `errors.Is(err, ErrAliasing)` (a sentinel) and whose
`Probe()` returns `Dupes`. `ErrCardWrongFinish` means the finish is one the
datastore sells but this printing is not, and `Match` returns it;
`ErrCardUnnamedFinish` means no printing is sold under that finish name, and
`Match` falls back to the wording. `ErrUnsupported` doubles as a silent-skip
channel *and* a found-but-invalid-promo-tag signal.

### 2.5 The per-game rules packages

Each game package has the same shape: a `Load()` datastore converter, a
`rules.go` holding the `GameRules` implementation, a `register.go` whose
`init()` calls `RegisterGame`, and a golden replay suite
kept inside the package. Lorcana and Palworld keep to those source files;
the others add a `table.go` and/or a `promolabels.go` (the promo-type
word list a game's storefronts spell out, checked against the published
datastore by `internal/vocabulary`; One Piece keeps the table itself in
`promolabels_table.go`). Magic has many more:
`mtgjson.go` (the loader, MTGJSON types, the promo-type, frame and border
constants and the date thresholds), `rules.go` (every hook but
`CandidateSets`, `FinalizeCandidates` and `IsToken`), `candidates.go`,
`tokens.go`, `editions.go` (`EditionTable`), `variants.go`
(`VariantsTable`, `MultiPromosTable`), `callbacks.go` (`promoTypeElements`
and the filter callbacks), `table.go`, `tokenpairs.go` (two-sided token
minting and lookups), `inputcard.go` (the promo wording a listing says),
`validate.go` (`ValidatePrinting`), `wrappers.go`, `vocabulary.go`
(`PromoTypes()`, `FrameEffects()`), `promolabels.go`, `attractions.go`,
`utils.go`, `doc.go` and `register.go`. Its replay suite, `TestMatch` over
`testdata/magic_test_data.json`, is `matcher/magic/matcher_test.go` (§2.7).
What differs between the games is how much identification logic each needs.

The datastore loaders come in two shapes. One Piece, Yu-Gi-Oh, Flesh
and Blood, Pokemon, Gundam and Palworld publish one entry per finish, folded
into products with `GroupProducts` keyed by the TCGplayer id (else a
per-game fallback: `fabId`, `tcgdexId`, the Yu-Gi-Oh number) and given their
finishes by `SoldFinishes` (Yu-Gi-Oh files every run under its own slug
instead); these refuse an entry missing its id, name or finish, and
check the envelope's `game`. Lorcana and Riftbound publish one entry per
card with a `printings` list, skip a card with no usable printing, and check
no `game` field. Rules values that carry state built at load: Lorcana's
(`treatments`), Flesh and Blood's (`newRules(b)`, fused-card indexes) and
Pokemon's (`NewRules(b)`: tails, runs, subsets); the others are zero-size.

**Magic** (`matcher/magic/rules.go`) carries essentially all of it.
`FilterPrintings` eliminates whole sets using the input's promo
predicates against set type, release dates and name patterns - dedicated,
repetitive blocks for prerelease vs promo-pack, release/launch promos, BaB,
bundles, Secret Lair vs Mystery List, WCD, MagicFest, Duel Decks, 30th
Anniversary, judge promos, and a wildcard-promo mode. `FilterCards`
disambiguates within sets, consulting in order:

1. the hand-curated `VariantsTable` (`matcher/magic/variants.go`, pure
   data: set → card → variant tag → collector number, alongside
   `MultiPromosTable`), with the `EditionTable` aliases beside it in
   `matcher/magic/editions.go`;
2. `ExtractNumber` with its suffix semantics;
3. for a Secret Lair listing naming a flavor name, the printings sold under
   it; naming neither a number nor a flavor name, the card's own unflavored
   printing when there is exactly one (a number and its ★ foil) - both
   ahead of the passes below, which would otherwise veto the printing for a
   treatment or a finish the listing never mentioned;
4. promo-type validation through the `promoTypeElements` table (each entry:
   tag strings, an optional `TagFunc`, an activation date, wildcard
   eligibility, `SilentKeeps` and `OnlyWhenNamed`);
5. per-set `simpleFilterCallbacks` / `complexFilterCallbacks` /
   `numberFilterCallbacks` (`matcher/magic/callbacks.go`) for sets whose
   disambiguation needs real code;
6. per-set promo dedup via `MultiPromosTable`, then finish/frame
   separation - etched (gated on `SeparateFinishCollectorNumberDate`),
   borderless, extended art (gated on `PromosForEverybodyYay`) and showcase -
   each pass discarding its result rather than the candidates when it would
   filter everything away;
7. a plain listing drops foil-only printings within one set, a token's
   colour narrows the candidates, and the result is sorted by set code and
   number.

This three-tier design - **data tables first, generic number/promo logic
second, per-set code last** - is the Magic package's core maintenance pattern:
most new-set support lands as table entries, not code.

One narrow language case runs just ahead of stage 3: a listing naming the
Phyrexian language keeps only the Phyrexian-language printings when there are
any, since stage 3 and the passes after it read such a printing's flavor name
(the card's own, in Phyrexian script), showcase frame and dual finish as things
the listing left unsaid.

**The other games** need far less of that, and share a common shape: each
game's `Rules` type embeds `matcher.DefaultRules` and overrides only the
hooks its own catalog forces. `DefaultRules` implements the hooks
(`AdjustEdition`, `FilterPrintings`, `CandidateSets`, `FinalizeCandidates`,
`IsUnsupported`, `IsToken`), so every game writes `Prefilter`,
`AdjustName`, `AliasEdition`, `FilterCards` and `PlainNumber` itself.
`FinalizeCandidates` and `IsToken` fall through to `DefaultRules` - a
genuine no-op - for all of them, and `FilterPrintings` for all but Pokemon.
Lorcana and Riftbound also take `DefaultRules.AdjustEdition`, which applies
the game's own `AliasEdition` and nothing else; Palworld's own
`AdjustEdition` does the same. A few override one hook further
where their catalog has a real, narrow case to handle: Lorcana and Yu-Gi-Oh
give `IsUnsupported` real logic at `StageWording` (Lorcana drops
puzzle-insert, story-insert and cruise-promo products and the `"Discard"
Card` markers; Yu-Gi-Oh drops its unsupported shelves, the storefront's own
character-art cards, which carry no collector number and no catalog row,
OTS Tournament Pack numbers past the set's English run, and foreign-language
numbers the datastore does not carry), and Pokemon
overrides `CandidateSets` to fold `*Promos` shelves into the loose pass
before falling back to every printing, and to add, on every pass, the
subsets filed inside a set it selects: a set coded `<parent>-<suffix>` whose
name opens with its parent's (the Trainer Galleries and Radiant Collections
among them), since the storefronts file those cards under the parent. Pokemon
also holds oversized and metal-card listings to those printings in
`FilterPrintings` (§2.4, stage 7), and refuses in `IsUnsupported` at
`StageAnswer` a metal-card listing that answered with a card that is not one.
The real, shared work across all of them is name + collector number + finish
narrowing in `FilterCards`, with the edition breaking ties when it resolves.
Every non-Magic `AliasEdition` strips a per-game list of game-name prefixes
and a trailing "Singles". The interesting details are the
ones each game's own data forces: Lorcana strips leading zeros from numbers
while keeping a genuine `"0"` reachable; Riftbound canonicalizes numbers out of the
public code ("OGN-066a/298" → "66a") and refuses promo sets unless explicitly
targeted; One Piece, Yu-Gi-Oh, Flesh and Blood and Gundam share
`matcher.PlainOrdinal` for the ordinal a person actually types
(`PlainNumber`, §2.1's "Data model"), while Lorcana trims ★ and letters,
Riftbound `*`, Pokemon letters and zero padding, and Palworld splits its
code from the rarity tail.

### 2.6 Sealed products (`matcher/sealed`) & search API (`matcher/api.go`)

Lookups: `GetUUID`, `GetSet`, `GetSetByName`, `GetAllSets`, `GetUUIDs`/
`GetSealedUUIDs`, the per-set `GetUUIDsInSet`/`GetSealedUUIDsInSet` (backed by
the `SetUUIDs`/`SetSealedUUIDs` buckets - the result aliases the index and must
not be modified), `Printings4Card`, `CardReleaseDate`, `ConvertID`,
`Names(form NameForm, sealed)`, `NameIsToken`, `IsToken`, `PlainNumber`,
`RarityRank`, `RarityLabel`, `PromoTypeLabel` and `BuildSealedProductMap`;
`AllPromoTypes` is a field.

Search: `SearchHasPrefix`/`SearchContains` over the sorted name arrays,
`SearchEquals` over `Hashes`, `SearchRegexp` over the card names in
`AllUUIDs`, and `SearchSealedEquals`/`SearchSealedContains` for products.
`SearchEquals("")` and `SearchHasPrefix("")` return every uuid.

`api.go` also holds the promo-type vocabulary the game packages, `slabtitle`
and the site share: `PromoTypeSlug`, `SlugDescribes`, `SlugDescribesAny`,
`SlugRuns`, `DescribedVariants` and `PromoTypeLabel`.

`HasPrinting(name, field, value, editions...)` is the exported generic
"does any printing of this name carry X" query (`field` is `promo_type`,
`frame_effect`, `border_color`, `frame_version` or `finish`); it falls back
to `AdjustName` for an unknown name and narrows by `editions[0]` alone. The finish-based
`HasNonfoilPrinting`/`HasFoilPrinting`/`HasEtchedPrinting` stay in core
because every game has finishes; the Magic-vocabulary wrappers
(`HasBorderlessPrinting`, `HasExtendedArtPrinting`, `HasShowcasePrinting`,
`HasPromoPackPrinting`, `HasSerializedPrinting`, `HasRetroFramePrinting`) live
in `matcher/magic/wrappers.go`, where the treatments they name do.

**Name buckets are not one-card-per-bucket.** `Hashes` deliberately hashes a
card under its face, flavor and printed names as well as its full name, so a
query naming a single face still finds the card - which means one bucket can
hold several *distinct* cards ("Servo" hashes both the Servo token and
"Servo // Thopter"). `entry4Name` is the disambiguator behind
`Printings4Card` and `NameIsToken`: it prefers the entry whose name matches
verbatim, then any entry whose name normalizes the same (normalization folds
case and punctuation, so "Mr. 1 (Daz.Bonez)" and "Mr.1 (Daz.Bonez)" are
distinct cards sharing a bucket), and only then falls back to the first
entry, which is the right answer for alias-only buckets such as flavor names.
A derived token pair (`Identifiers["derivedTokenPair"]`) is filed under its
own name, either face first, and in each face's bucket, where a search finds
it; `entry4Name` passes over it at every step, the fallback included.

**Store ids on sealed products.** A sealed product carries at most one id
per store, in `Identifiers`. Magic's come from MTGJSON. The datastore
loaders read a sealed entry's optional `identifiers` object, string values
keyed by go-mtgban's identifier names, where each store has its own, and hand
`AddSealed` its map through `matcher.SealedIdentifiers`, which fills
`tcgplayerProductId` from `externalLinks.tcgPlayerId` when the object lacks
it; `AddSealed` drops empty values. Outside Magic, the sealed scrapers
try the store's id first, per product, and fall back for the rest:
Cardmarket to its print runs, the CardTrader bridge and the name, CardTrader
to the TCGplayer id and the name, Cool Stuff Inc (by the retail row's
`data-pid` and the buylist's `PID`), Star City Games, Miniature Market and
Game Nerdz to the name. A fallback never lands on a product holding that store's id (for
Cardmarket and CardTrader, one that is a number): the listing is refused as
"product holds its own id" (each store words it its own way), logged and,
where the scraper tallies drops, counted.
Each of them ends its run, for every game, on the line "Priced <n>
products by id, <n> through a bridge, <n> by name", counting each store
product it priced once. It counts distinct store products with a recorded
price, which is why its total can differ from a scraper's older "Priced N"
line, which counts uuids or listings.

**Ancillary ids on sealed products.** `matcher.Open` takes
`matcher.WithSealedIDs(ids, report)`, a curated file read by
`matcher.ReadSealedIDs` of `{"<sealed uuid>": {"<id name>": "<id>"}}`, every
value a non-empty string. It fills gaps only, inside `Open` and before the
backend is returned: an id a product already holds is never changed, and a
`tcgplayerProductId` another uuid already owns in the TCGplayer index is
refused. The report counts ids filled, redundant, in conflict and uuids
that are no sealed product of the backend.

**Store ids on cards.** The datastore loaders read a card's store
ids from its optional `identifiers` object, string values, first and from
the older `externalLinks` object when `identifiers` lacks one, through
`matcher.LinkID` and `matcher.LinkString`. An `identifiers` value wins over
the link it stands for; an absent or empty one keeps the link, and so does
a numeric id that is not a positive decimal (no sign, space or leading
zero).

| `identifiers` name | Fills | Games |
|---|---|---|
| `tcgplayerProductId` | `tcgPlayerId` | all |
| `mcmId` | `cardmarketId` | Lorcana, One Piece, Pokemon |
| `cardtraderId` | `cardTraderId` | Lorcana |
| `fabId`, `bandaiId`, `konamiId`, `tcgdexId` | the link of the same name | Flesh and Blood, One Piece, Yu-Gi-Oh, Pokemon |
| `formerTcgPlayerId` | `formerTcgPlayerIds` | Pokemon |
| `tcgplayerAlternativeProductId` | `tcgPlayerExtraIds` | Lorcana |
| `mcmAlternativeId` | `cardmarketExtraIds` | Lorcana |

`formerTcgPlayerId`, `tcgplayerAlternativeProductId` and `mcmAlternativeId`
hold one id, which replaces the whole list, so a card whose
`externalLinks` list holds more than one is only read in full from the list.
Every `identifiers` value must be a JSON string: a value of another type
refuses the datastore, while a string that is not a usable id counts as
absent. A loaded card's
own `Identifiers` holds the same keys as before: the datastore's map is
not copied onto it. Sealed entries go through `matcher.SealedIdentifiers`
as above.

**The sealed-name resolver** (core `matcher/sealed.go`) places a vendor's
product name on one catalog product, for the sealed scrapers of cardmarket,
cardtrader (with a hint), coolstuffinc, starcitygames and miniaturemarket.
Its rule is *unique or nothing*: a wrong sealed match reroutes a product's
whole price history, while a refusal only loses coverage. `SortSealed`
builds the index once at load: each product's tokens (ASCII-folded,
lower-cased, filler words dropped, container words folded so box and boxes
read as display and booster, boosters and packs as pack), its set's words,
its bracket qualifiers and the card lists inside them, its box-only or
display-only flags, and its narrower and wider shelf words.
`ResolveSealed(name, set)` takes an exact token match, a tie broken by the
outer container the vendor spelled; otherwise the candidates whose tokens
are a subset of the vendor's (modulo forgiven qualifiers) with safe extras,
ranked by fewest unexplained vendor words, then most shared words, then
fewest unsaid brackets. `ResolveSealedWithHint` breaks a remaining tie by
the hint's run words only. A forgiven candidate must explain every vendor
word; anything else is `ErrCardDoesNotExist`. `SealedNameSubsumed` tells a
scraper when a vendor name strictly over-says a catalog entry
(`mtgban.DropSealedExtras` asks it of a whole catalog), and
`SealedIsLanguageVariant` flags non-English wording.

Sealed products are modeled end-to-end, in `matcher/sealed`, whose
functions take the backend first:

- `BoosterPicks(set, boosterType)` performs MTGJSON-rule weighted sheet draws,
  walking each sheet's weights against their sum so that opening a booster
  builds nothing per call, honoring `BalanceColors` (an approximation citing
  magic-search-engine) and per-sheet `AllowDuplicates`; a weight below one is
  never drawn, and the published `totalWeight`/`boostersTotalWeight` are not
  read. Its single hard-fail is `maxRerollThreshold = 50` ("reroll threshold
  reached").
- `ProductPicks` recursively expands product contents
  (card/pack/deck/sealed/variable), opening the config a variable entry
  draws with the same code as the product, and `DeckCards` lists a named
  deck. `ProductDecklist`/`HasDecklist` distinguish fixed-content products,
  and `IsRandom` flags random ones. These and `ProductCounts` read a
  product's contents kind by kind in one
  fixed order (`sealedKinds`), decks open in the product's language
  (`productLanguages`), and the Magic data's special cases each have
  one named place: the Countdown Kit decks' three-in-ten foil roll
  (`deckFoilTenths`, with `DeckIsRandom`), the sample pack a product may
  fail to open (`optionalSealed`), and the deck tokens the datastore does
  not hold (`DeckCards`). `MB1PLSTNumber` answers the PLST number of a
  Mystery Booster card, for enndal and toamagic.
- `ProductCounts`, `BoosterCounts` and `SheetCounts` compute how many copies
  of each card a product, a booster or one sheet draw yields on average - the
  inputs to `sealedev`'s EV computation. Each `Count` is per copy of the
  product its card comes from, with `Copies` saying how many copies a held
  product contributes, so a rule can read a chance in one copy and a total
  is `Count.Total()`, `ExpectedCount * Copies`. They read the same summed
  weights the draw does, so a count describes what `BoosterPicks` actually
  draws.
- Outside `matcher/sealed`: core's `BuildSealedProductMap(idName)` maps a
  store id to sealed uuids, with the listing id a Secret Lair foil drop
  shares (`secretLairFoilID`), and the Magic loader's reverse index
  (`fillinSealedContents`) links single cards back to the products
  containing them.

### 2.7 Testing - strategy & coverage map

**What exists.** Every game has a data-driven golden replay
suite that matches a corpus of real inputs against expected UUIDs or errors,
gated on an environment variable pointing at a real datastore, with a flag
that regenerates expectations after intentional changes:

| Game | Suite | Corpus | Env var | Regenerate |
|---|---|---|---|---|
| Magic | `matcher/magic/matcher_test.go` | `matcher/magic/testdata/magic_test_data.json` | `ALLPRINTINGS5_PATH` | `-u` |
| Lorcana | `matcher/lorcana/matcher_test.go` | `matcher/lorcana/testdata/lorcana_test_data.json` | `LORCANA_PATH` | `-update-lorcana` |
| Riftbound | `matcher/riftbound/matcher_test.go` | `matcher/riftbound/testdata/riftbound_test_data.json` | `RIFTBOUND_PATH` | `-update-riftbound` |
| One Piece | `matcher/onepiece/matcher_test.go` | `matcher/onepiece/testdata/onepiece_test_data.json` | `ONEPIECE_PATH` | `-update-onepiece` |
| Yu-Gi-Oh | `matcher/yugioh/matcher_test.go` | `matcher/yugioh/testdata/yugioh_test_data.json` | `YUGIOH_PATH` | `-update-yugioh` |
| Flesh and Blood | `matcher/fleshandblood/matcher_test.go` | `matcher/fleshandblood/testdata/fleshandblood_test_data.json` | `FLESHANDBLOOD_PATH` | `-update-fleshandblood` |
| Gundam | `matcher/gundam/matcher_test.go` | `matcher/gundam/testdata/gundam_test_data.json` | `GUNDAM_PATH` | `-update-gundam` |
| Palworld | `matcher/palworld/matcher_test.go` | `matcher/palworld/testdata/palworld_test_data.json` | `PALWORLD_PATH` | `-update-palworld` |
| Pokemon | `matcher/pokemon/matcher_test.go` | `matcher/pokemon/testdata/pokemon_test_data.json` | `POKEMON_PATH` | `-update-pokemon` |

These are the regression harness for the heuristic tables. Run the relevant
regeneration after a *deliberate* matching change and **review the diff** -
never blindly accept it. The non-Magic suites all run through one shared
runner, `internal/gametest.Replay`, and additionally carry hand-authored seed
cases whose expected verdicts are baked by the regeneration rather than
hard-coded, with a `"negative:"` description prefix declaring the author's
intent so the regeneration fails loudly when the outcome class changes.

Every suite behaves alike when its datastore is missing, Magic included:
each loads its backend lazily, once per test binary (through
`internal/gametest.Backend`, except core `matcher` and `matcher/magic`), and calls
`t.Skip("Need <VAR> set to run this test")` on the tests that need it.
Magic's `TestMain` calls `log.Fatalln` only if its own golden
`testdata/magic_test_data.json` fails to open or parse, a repo integrity
fault rather than a missing-datastore one. Set the relevant `<GAME>_PATH`
variables before running `go test ./matcher/...` to exercise more than
the datastore-free tests.

Unit tests cover normalization, number/year extraction, variants-table
integrity, the set index, the search surface, `HasPrinting`, CSV write-error
propagation (`mtgban/csv_error_test.go`), the `Add*` family (in
`mtgban/base_test.go`), and `Arbit` and `Mismatch` (in the
`mtgban/arbit*_test.go` files). Datastore-free tests pin the pipeline
contract: `matcher/rules_test.go` builds a `Backend` by hand (so `SetRules`
was never called) and asserts that every rules-dependent entry point returns
`ErrDatastoreEmpty` rather than panicking on the nil hooks, and
`matcher/candidates_test.go` uses stub rules to pin the `CandidateSets`
materialization and the order of `FinalizeCandidates` then the language
filter. `slabtitle` pins a verdict per title in its golden tables (§2.8,
§2.9), and `internal/matchrun`, `auctionmatch` and `ebaymatch` are tested
against recording `database/sql` drivers.

**The pyramid is inverted here.** Card identity is only meaningful against a
large real dataset (AllPrintings alone is a few hundred MB), so the *largest*
test surface - the matcher - is a data-backed integration replay rather than a
unit test, while the most business-critical code, the money path, needs **no**
external data and is tested on synthetic records. The strategy follows from
that asymmetry:

| Layer | Targets | Test type | Needs dataset? | Today |
|-------|---------|-----------|----------------|-------|
| **Money path** (top risk) | `Arbit`, `Mismatch`, `add()` invariants, profitability formula | unit / golden on synthetic records | **No**, runs in CI | tests in `arbit*_test.go`, plus `Add*` and sort in `base_test.go` |
| **Matcher** (data integrity) | `Match`/`MatchID`, normalization, variants/editions, sealed API | data-backed regression replay | **Yes** - one per game | replay + unit |
| **Scraper preprocess** (breadth) | per-store title → `InputCard` → `Match` | table tests on captured fixtures | partial | most packages |

Principles: (1) **the money path is unit-tested**, with in-test records and
no datastore dependency; (2)
**characterization before refactor** - pin `Arbit`/`Mismatch`/`add()` outputs
*before* changing them, and refactor under green; (3) **assert invariants, not
just functions** - the `entries[0] == NM` ordering is a sort side effect that
`Arbit` and the CSV writers depend on, and `TestSort` in `mtgban/base_test.go`
pins it directly; (4) **scrapers:
breadth over depth** - a few fixture table tests for the gnarliest
preprocessors catch the realistic break; `cardmarket` and `cardtrader` have
grown well past table-test fixtures into many narrow, named `*_test.go`
files each. `abugames`, `cardgamecorner`, `cardkingdom`, `cardmarket`,
`gamenerdz`, `mintcard`, `mtgseattle`, `starcitygames`, `tcgplayer`, and
`toamagic` have a
`preprocess_test.go` to copy the table-test shape from; several more
packages carry tests of some other shape (a `*_test.go` covering a specific
fix) without one, and `cardsphere`, `mtgstocks`, and `secretdeskorrigans`
have none.

**CI provisions every game's datastore.** `.github/workflows/ci.yml` runs one
`cache-<game>` job per game. Only `cache-datastore` (Magic) uses the reusable
`cache-file.yml` against a public URL (`vars.DATASTORE_MAGIC`). Every other
game calls the reusable `cache-b2.yml`, which pulls its `.json.xz` from the
private `mtgban-datastore` B2 bucket (built by `datastore-gen`) and caches it
under a key built from the object's own metadata, since B2 serves no HTTP
etag. Each
`test-<game>` job then exports only its own game's `<GAME>_PATH`:
`test-magic` runs `go test -v` over the whole tree, split by package across
its shards, and the others run a scoped list: their `matcher/<game>`
suite, the scraper packages whose tests read that game, `internal/vocabulary`,
and `slabtitle` for the games it reads (Gundam's job also runs
`internal/matchrun`, `ebaymatch`, `cmd/auctionmatch` and `cmd/ebaymatch`). A
data-backed
suite outside its game's list skips green in every job.
`internal/testrules` checks that a package sits in a game's job when a test
file names that game's `<GAME>_PATH` literal, calls `vocabulary.PathOf`, or
hands the game to `gametest.Backend`, directly or through a helper of the
package's own.

### 2.8 Auction titles - `slabtitle`, `auctionmatch`, `cmd/auctionmatch`

Auction lots and sales are stored raw in the newspaper database by its
auctions job, one row per lot with the house's title and, where the house
states them, a grader, a grade, a grade label, a card number and a year.
These packages turn those rows into verdicts the site reads (ADR-0007,
ADR-0009):

| Package | Role |
|---|---|
| `slabtitle/` | reads one title against one game's backend and answers a `Verdict`; pure, no I/O |
| `auctionmatch/` | the run: reads the pending rows from a `*sql.DB` it is handed, matches them, upserts `auctionmatchmodel`, prunes the verdicts of ended lots |
| `cmd/auctionmatch/` | the command: opens the database (`AUCTION_DSN`), loads the datastore, prints the matcher's `CatalogProblems` once, calls `auctionmatch.Run`, prints counts and the `report` worklist |

**Why by hand.** Slab titles are the one place a game is matched outside
`b.Match`. `b.Match` fills in what a storefront leaves out (it widens an
unknown edition, passes a lone Magic candidate, defaults a silent printing),
and a guessed card under an auction price is worse than no row. Each reader
narrows to one product and one printing itself, then confirms it through the
site's own call, `b.Match(&matcher.InputCard{ID, Finish, Foil})` (`settle` in
`runner.go`). ADR-0009 records the exception and the silent-title policy
(P1 to P4) every reader follows.

**Files.**

| File | Holds |
|---|---|
| `doc.go` | the package contract: the title shape, `Parse`, the verdicts, the stated number and year |
| `verdict.go` | `Verdict`, `Status`, the `Reason*` constants, what the newspaper and the site read |
| `parse.go` | `Parse`: grader, grade, label, year, number and finish words, with no catalog |
| `shared.go` | the data files, word spelling, `readSlab`, the stated number and year, `disagreement` |
| `runner.go` | `run`, `titleRules`, `titleDefaults` and the helpers every reader calls |
| `games.go` | each game's matcher version and constructor: `Games`, `Version`, `VersionFamily`, `SplitVersion`, `New` |
| `gundam.go`, `lorcana.go`, `magic.go`, `onepiece.go`, `pokemon.go`, `riftbound.go`, `yugioh.go` | one reader per game: its index, built once at construction, and its stages |
| `pokemon_house.go` | what only Pokemon's house reading reads (`houseOnly`): its constructors, checks and gates |
| `market.go`, `market_words.go`, `market_slab.go`, `market_numbers.go`, `market_years.go`, `market_magic.go`, `market_onepiece.go`, `market_pokemon.go`, `market_pokemon_product.go`, `market_pokemon_sets.go`, `market_yugioh.go` | the marketplace reading (§2.9) |
| `data/` | the houses' wordings, read at construction: `<game>_rejects.json` and `<game>_words.json` for every game, `<game>_aliases.json` for Gundam, Magic, One Piece and Pokemon, and `grade_words.json`; `market.json` and `market_<game>.json` are the marketplace reading's (§2.9), which reads `grade_words.json` too |
| `testdata/<game>_golden.tsv` | one pinned verdict per stored title (AGENTS.md, "The golden suites") |
| `testdata/ebay_<game>_cases.tsv` | the marketplace reading's titles written for the tests (§2.9) |

**The shared run.** `run(rules titleRules, row Row)` owns the gates every game
repeats, in order: the refusals before the slab (reject phrases, lot patterns,
a title listing several `#` numbers, oddities), `readSlab` (the house's grader
and grade over the title's; the house's grade label fills in a title stating
none, and one that differs from the title's, is no label key, or is one the
slab's grader does not print (`data/grade_words.json`'s `grader_labels`) or its
grade cannot carry, refuses the row as `grade_mismatch` with no slab, as does
a grade the grader never issued, `data/grade_words.json`'s `not_issued`:
PSA's 9.5), an altered card, a refused language, then the choice between the
title's number and the house's stated one. Two numbers that disagree go
through `disagreement`; every verdict a number lookup gives passes
`serialCopy` (P2) before the game's `final`. `titleRules`'s stages are
`defaults`, `screen`, `refused`, `readTitle`, `pickNumber`, `resolveNumber`
and `final`.
A game embeds `titleDefaults`, which holds the vocabulary the gates read (its
rejects, oddities, lot and serial patterns, grader words) and answers
`defaults`, `refused` and `final`; it writes `screen`, `readTitle`,
`pickNumber` and `resolveNumber`, and overrides `refused` (Magic, One Piece,
Pokemon) and `final` (Magic, Pokemon, Riftbound) where its catalog needs it. `run`
calls every stage through the interface, the way `Match` calls `GameRules`,
so an override is always reached. The loop that pages, matches and saves the
stored rows, and the verdict writer, live in `internal/matchrun`; a package
such as `auctionmatch` describes each kind of row to it by data; `ebaymatch`
(§2.9) calls it too.

What stays per game is how a title names a card: `named` (the cards a body
spells), `inNamedSet` (the sets it names), `unexplained` (the words a product
does not explain; Gundam reads them in `readAs`) and `readBody` (the body's
spelling). These are different algorithms, not one with different data:
Pokemon reads a title twice (plain, then widened), Magic keys products by
name since old sets print no number and one name sits in sets that look alike
(Alpha, Beta, Unlimited, the Collectors' Editions) and in the many treatments
of a modern set, Yu-Gi-Oh! tells twin sets apart by year, Riftbound reads
publisher codes. Each game's stages and index are built once in its
constructor, from the backend, and its fixed vocabulary is ordered there; a
list that depends on the title or the card (Pokemon's packaging and box
names beside a promo's variants, a card's own traits and set wordings) is
built per title.

**House-only words.** Each game with a marketplace reading (§2.9) keeps
what only the houses' titles are read for in a struct its matcher embeds:
`houseOnly` for Pokemon (`pokemon_house.go`, below), `magicHouseOnly` for
Magic (`finish_on_label`), `yugiohHouseOnly` for Yu-Gi-Oh! (`reprint_words`)
and `onePieceHouseOnly` for One Piece (`house_rejects`). `withoutHouseReading`
answers a shallow copy of the matcher with that struct zeroed, sharing the
catalog's index and every other word; the marketplace reads through the
copy, so a house's wording can be taught without moving a seller's verdict.

**Vocabulary ownership.** What a game's matcher already names, `slabtitle`
reads from it instead of copying:

| From | `slabtitle` reads |
|---|---|
| `matcher/magic` | `EditionTable` (for `data/magic_aliases.json`'s `edition_table`), `PromoTypes()`, `FrameEffects()` |
| `matcher/pokemon` | `EditionAlias` (for `data/pokemon_aliases.json`'s `edition_aliases`), `PromoTypeLabel` |
| `matcher/onepiece` | `PromoDate`, `ReleaseEventName` |
| `matcher` | `SlugRuns`, `PromoTypeSlug`, `FinishSlug` and the finish table |

A data file naming an edition the matcher holds no alias for, or, for Magic,
a tag that is no promo type or frame effect of `matcher/magic`, fails the
constructor (`resolveMagicAliases`, `checkTags`, `resolvePokemonAliases`),
so a matcher change that drops it fails the game's tests. A house's own
wording ("SWSH Black Star Promo" for Sword & Shield's promos, "Fire Red and
Leaf Green", a box name) stays in `slabtitle/data`.

**Pokemon.** Pokemon reads a stamped reissue filed beside the plain card
(promo type `stamped`, watermark a set's name; `stamped_copies` in
`data/pokemon_words.json`) in `stampedCopy`, called only from `choose` with
`stamps` set, which `resolve` passes where the matcher reads stamps
(`readsStamps`; `stampNamed` and `final`'s check below ask it too). Only the
house reading's matcher does: the marketplace's copy holds nothing of
`houseOnly`, the flag and the stamp words among it, so neither its own
choosing (`chooseAmong`) nor its reading of a title with no collector number the house's way
(`houseReading`) ever reads a stamp. It reads the stamped copy where the title
names its set and says "Stamp" or "Stamped" undenied (`negations`),
`ambiguous / variant` where it calls a set card a promo (slab photos found
both copies under such titles) or cannot tell a promo from its stamped copy,
and the plain card where a set card's title says neither (ADR-0009, P3). A
stamp word the oddity gate would refuse is let through only beside such a
set, and `final` refuses it again unless the reading matched the title's own
stamped copy (`titlesStamp`: a copy of the card its number and name name, in
the family it names), or left an `ambiguous / variant` verdict with that copy
among the candidates.

Its aliases (`data/pokemon_aliases.json`) reach the marketplace reading
too (§2.9); those under `house_aliases` do not: the marketplace reads
through a copy of the matcher that holds nothing only the house reading reads
(`withoutHouseReading` clears `houseOnly`, the house aliases among it), so a
house's wording can be taught without moving a seller's verdict. They name
the Mega Evolution Promo set in the houses' words ("Mega Evolution Black Star
Promo", "Promo 30th Celebration", "30th Celebration First Partner
Illustration"), where "30th
Celebration" alone stays the 30th Celebration set's and its Classic
Collection's name. A house title they rewrite is read with them and without
them (`eitherReading`): the reading that matches is taken, two readings
matching different cards leave the title ambiguous (`several_cards`), and two
matching one card in different printings leave it open on its printing
(`printing`). So a house alias never turns the plain title's match into a
refusal, as "Promo 30th Celebration Pikachu #25" of the 30th Celebration set
shows; it can only leave it ambiguous beside a match of its own, which
`TestPokemonNoMegaPromoCardIsA30thCelebrationCard` guards the catalog against.
Where neither reading matches, the aliased one answers, unless only the plain
one is left open among cards (`openAmong`): then the plain reading's
candidates stand ("Celebrations Collecion Dark Sylveon V #134" stays
ambiguous among the Sword & Shield promo). Where both are open among cards,
the aliased reading, which read the house's wording, answers with its own.

The house aliases also name sets the houses write in words of their own:
"Sword & Shield GO" and "SWSH GO" for Pokemon GO, "Fire Red Leaf Green" for
EX FireRed & LeafGreen, Alt's "Hs" for the HeartGold & SoulSilver era
("2010 Pokemon Hs Triumphant", read as "HGSS" is, but only on a card whose set
came out within the alias's `years`, 2010 to 2011: elsewhere the match is
left `ambiguous / unexplained_words` on its card, `offEra`), "Celebrations
Classic (Coll.)" for Celebrations: Classic Collection (also after "SWSH
Promo"), "Celebrations" alone for it too, beside the plain reading of
Celebrations (no card of the two sets shares a name and number:
`TestPokemonNoCelebrationsCardIsAClassicCollectionCard`; as for the set's
name in full, "Metal" then reaches the metal copy of a Classic Collection
card, which the catalog files in Miscellaneous Cards & Products: "Celebrations
Metal Charizard #4"), "30th Celebration Classic" for
ME: 30th Celebration Classic Collection, and "Birthday Pikachu" for the card
the catalog names "______'s Pikachu" (the WotC promo #24, the Pikachu World
Collection promo #24 and the Classic Collection reprint #24, which the
title's set words and year tell apart). A title naming a Classic Collection
and the set it reprints is the reprint (`originals`). Under
`house_era_sets`, an era written alone names the era's first set in the house
reading only ("Sun & Moon" for SM Base Set, "Scarlet & Violet" for Scarlet &
Violet Base Set; the shared `era_sets` already read "XY", "Sword & Shield" and
"HeartGold & SoulSilver" so for every source): the house reading reads through
a copy of the matcher holding them (`housed`), and a title holding one is read
the plain way too (`eitherReading`). Such an era names its first set only
where the title, the card's name and the era taken out, spells no other set's
name, no other era, no promo word and no promo box (`namesOtherSet`). A title
naming the era alone then reads exactly as the same title would with the
first set's name in place of the era, with one refusal added: a card of the
same name and number in another expansion of the era leaves the row
`ambiguous / several_cards` among them all (`eraTwins`). An expansion is a set
`expansionNames` holds (no promo set, no reprint, a known base run), out
within the era's `from` and `to`, the first and last years the era's
expansions came out in as released (`copyYear`, never a set's placeholder
year); a copy in a set that is no expansion (a Prize Pack's, a deck's, a
blister's, an oversized card) is decided by the copy and variant rules as it
is for a title naming the first set, whatever the title's year.
`TestPokemonAHouseEraReadsAsItsFirstSetsName` holds every card of both first
sets to this. A match of a promo whose set the title does not spell (the
"Black Star Promo" reading), made by a house alias marked `renames_card` (one
rewriting a card's name, today "Birthday Pikachu" only), is refused as
`ambiguous / year` where the set came out more than two years from the
title's year (`housedPromoYear`): "2021 Black Star Promo Birthday Pikachu #24"
is no WotC promo of 1999. A set's wording or an era never triggers it, since a
promo set runs for years: "2022 SWSH GO Black Star Promo Mewtwo V #SWSH223" is
SWSH223.

The houses also write words beside a card that tell no product apart, read in
the house reading only (`pokemon_words.json`'s `house_harmless_words`,
`house_rarity_words` and `house_trait_words`; the marketplace's copy of the
matcher holds none). "English" is harmless; a title naming another language is
still refused for it first, and the "Non" of "Non-English" stays a word left
over. "FUR" and "Futuristic Rare" are explained only on a card the catalog
calls a Futuristic Rare and sells as the one product of its name and number in
its set (`soleInSet`): 30th Celebration Mewtwo ex #157 and Mew ex #158, and
the Mega Evolution Energies' Futuristic Rare energies (#9 to #16). That
check is weaker than the one for a tin's words below, and the energies have
copies of the same name and number in other sets that are no Futuristic Rare
(Scarlet & Violet Energies and the Prize Pack Series Cards for each, 2024
World Championship Decks for some). It suffices for a rarity word because the
word is explained only on a card of its rarity, so it stays left over on every
such copy, and because the set gate refuses a title whose set it cannot read
(`no_set_overlap`) before the leftover-word check reads the word on one card:
without that refusal, "2026 Pokemon FUR Basic Fire Energy #10" would match the
Mega Evolution Energies' Fire Energy. A tin or pack a promo came from is
explained only on a card whose catalog promo type names that product
("Collector's Window Tin" on an `excollectorswindowtins` promo, "EX Series
Value Pack" on an `exseriesvaluepack` one), and only where the catalog sells
the card as one product (`loneProduct`): no other product of its name and
number in any set, oversized ones included, none of its name in Jumbo Cards or
Miscellaneous Cards & Products (`house_copy_sets`), and no stamped copy of its
name (the `stamped` promo type, which the catalog files in many sets) in any
set, since a box's or tin's card is so often a jumbo or stamped copy. The EX
Collector's Window Tin's Zapdos ex stays refused: the catalog sells a Zapdos
ex in Jumbo Cards (#049, a Scarlet & Violet-era jumbo, not the tin's card), so
the rule, stricter than the tin's card's own copies, costs that match by
design.
`pokemon_words.json`'s `house_rejects` ("Flipz", "Artbox") refuse the
houses' Action Flipz and Artbox lenticulars as `non_set_product`, in the house
reading only; no catalog card or set holds them.

The houses number some cards in a series of their own beside the collector
number, and a title writing both was refused as listing two cards. A `#` number
right after a series' wording in `pokemon_words.json`'s `house_series_numbers`,
within the series' run, is the series' and not a card's (`seriesNumbersOut`,
house reading only): "30th Celebration Pikachu Rare #28 Pikachu #50" is the
28th of the set's Pikachu Rares, "Pikachu Rare #03 Pikachu #25" the third, and
"Play! Prize Pack #7" the seventh Prize Pack series. A number of three digits
("Pikachu Rare #028") is a card's, written as a collector number is. Any
other second `#` number is still a second card (`non_set_product`), as is one
past the run ("Pikachu Rare #31"), and so is a range of two numbers ("#1-30",
"#1 to 30"; "#25/128" is a card and its total), whatever number the house
states (`listsARange`, house reading only). A range is two plain numbers
joined by a dash with no space around it or by "to", the second the greater
and followed by no letter, decimal, total or "of": the dash Goldin writes
before a slab ("#123 - 10", "#4 - 1st Edition") is no range, nor are "#4-1st",
"#11-2" and "#5-10 of 10", and such a title reads as it would without the
rule. A series names its set, and a match to a card of another set is
refused as `number_mismatch` (`offHouseSeries`). The Pikachu Rare series also
names its cards: numbers 1 to 30 are the 30th Celebration Pikachu Rares #023
to #052 in order, and a series number naming another card than the title's or
the house's number is `number_mismatch` too; with no card number anywhere the
series number alone picks no card. So a title "Pikachu Rare #23" to "#30" with
no other card number names series number 23 to 30 (cards #045 to #052): it picks no card, or is
`number_mismatch` where the house states #023 to #030. "Pikachu Rare" is a
house rarity word, read on a Pikachu Rare only, and the house words a card may
carry are taken out before its set and name, since this one holds the name. A
Prize Pack series names no card, so its title reads as "Play! Prize Pack"
without the number does, held to the Prize Pack set. `house_box_wordings`
gives a promo box's shorter names in the houses' titles ("Tech Sticker", "Tech
Sticker Coll."), each written as the box's name (`boxesNamed`) before anything
else reads the title, so it reads exactly as the title naming the Tech Sticker
Collection in full; a box it names must be one of `promo_boxes`. Unlike a
house alias, a box wording is not read twice: the title is read only as
rewritten, with no plain reading beside it (`eitherReading` never sees it), so
it could cost a match the title written by the house would make. The
marketplace's copy of the matcher holds neither list and refuses no range.

A product carrying a variant the title does not name is refused as
`ambiguous / variant` (`unnamedVariant`), even where it is the one product of
the card. The house reading excepts a finish the houses leave unnamed
(`pokemon_words.json`'s `house_finish_variants`, today Cosmos Holo only;
`soleFinishCopy`): "2025 Scarlet & Violet Promo Destined Rivals 1 Pack Blister
Eevee #200" is the Scarlet & Violet Promo Eevee #200 the catalog sells only as
its Cosmos Holo copy. Every variant the title leaves unnamed must be such a
finish; every printing the product sells a foil one (Porygon2 #138, Cosmos Holo
but sold only as Normal, stays refused); the product the one of its set and
number; no other numbered product of its name and number in any set, letters
the number opens with and padding dropped (`nameNumberKey`: an Eevee #184 of
any set would be a twin of the SM Promos' Eevee SM184); the title naming no
`promo_set_series` the card is not of, by the wording its series' wordings
open with ("First Partner Illustration", with or without a series number: the
Cosmos Holo Chikorita #069 is no First Partner Illustration card); and the
title naming, or hinting at, no variant the product does not carry ("Cracked
Ice", "Target"). The twin check sees only the numbered English products the
reading indexes, matched by name and number: a copy sold under another name,
or with no number, is not seen. So the Scarlet & Violet Promo Bulbasaur #046,
whose name and number EX Crystal Guardians' #46 shares, and the SM Promos'
Cosmos Holo Regice #28, Regirock #53 and Registeel #68 stay refused. On such a
product the houses' own words for the finish (`house_finish_variants`' list:
"Cosmos", "Cosmo Holo") are explained too, so that "Cosmos Squirtle #48" fares
as "Holo Squirtle #48" does; elsewhere they explain nothing. The printing is
chosen as for any card, and the other words explained as for any card.
The marketplace's copy of the matcher holds no finish variant. The family's
wording holds any card the house reading matches to the family's numbers, as
a series' own wording does (`offSeries`): "First Partner Illustration Cosmos
Holo Charmeleon #79" is `ambiguous / number_mismatch`.

A variant's words are its label's and `variant_words_besides_label`'s, read
by every source. `pokemon_words.json`'s `house_variant_words` adds the words
the houses name a variant by, read in the house reading only, as the shared
ones are (`variantWords`): "Pokemon Center Elite Trainer Box" and "ETB
Center" for the Pokemon Center copy of an Elite Trainer Box promo
(`pokemoncenterexclusive`), so that "Surging Sparks Pokemon Center Elite
Trainer Box Magneton #159" is that copy, where "Elite Trainer Box" alone stays
the plain promo's box. A promo type the list names that has no
`variant_words_besides_label` entry fails the constructor; an empty list of
the houses' words passes. The marketplace's copy of the matcher holds none of
them.

The houses also name the box a promo came in by its title ("Hoopa EX
Legendary Collection Full Art White Kyurem #XY81", "Arcanine Evolution Box
Holo Mandibuzz BREAK #XY182", "Paldea Adventure Chest Pikachu #88").
`pokemon_words.json`'s
`house_promo_box_titles` maps a sealed product of the catalog to the houses'
titles of it, each written out in full ("mega charizard tin", "hoopa ex
legendary collection"), none a card's or a set's name, and none ending in the
start of the name of a card it may be read on or opening with the end of one,
as read first it would take part of that name ("Shiny M Gyarados" and "Shiny
Mega Gyarados" end in the start of "Gyarados EX", and are not read). The key
only says which product the houses mean (both Mega Charizard Tins for "mega
charizard tin", each year's Trainer's Toolkit for "trainers toolkit"): nothing
holds a title to the promos that product held. The house reading explains a
title, as a house word taken out first (`houseWordsOf`), on any card of a
promo set that is the one product of its set and number, with no other
numbered product of its name and number in any set (`soleNamedPromo`, the
twin check `soleFinishCopy` makes, with the same blind spot for a copy under
another name or with no number), and not given out only at an event (every
promo type of it one of `house_box_event_types`: prerelease, staff, league,
winner and the like), as no box held such a promo. The title then picks no
card: the set, name and number fix it, and it is the only copy of them, so the
box's words add nothing a title without them does not already say, even on a
promo the box never held ("Terapagos Ex Premium Collection Pikachu #88" is the
Paldea Adventure Chest's Pikachu). Any other word is read as without a box
title: a retailer, event or stamp word beside a box title ("Pokemon Center", "Costco",
"Staff") keeps the row unmatched, and a box title on a set card, on a promo
with another product of its name and number (Arcanine BREAK XY180, Charizard &
Braixen GX SM230) or on an event's promo (the prerelease Deoxys SWSH170),
stays a word left over. `TestPokemonBoxTitlesNameSealedProductsAndNoCard`
holds the titles to the catalog's names. The marketplace's copy of the
matcher holds no box title.

**One Piece.** `onepiece_words.json`'s `house_rejects` (the houses' "CCG", for
Bandai's Carddass games) refuse a title as `non_set_product` in the house
reading only (`onePieceHouseOnly`); the rest below is read by both readings.
`onepiece_rejects.json` refuses the license's products that are no card of
the game as `non_set_product`: playing cards ("Log Deck", "Golden
Deck", "Wanted Deck", "Strong World Deck", Ensky's), Mattel's UNO, hanafuda,
gummy and wafer cards, Panini, holo stickers, Baskin Robbins cards, the
Hyakunin Isshu, the Weekly Jump Illustration Collection and a shikishi. No
card or set name of the catalog holds one of its phrases
(`TestOnePieceNoCatalogNameHoldsARejectPhrase`). A `#` number after a Learn
Together or Set Sail deck's name ("Luffy Deck", "Zoro Deck", "Nami Deck",
"Ace Deck": `not_card_numbers_after`) is the card's place in that deck
("Learn Together Luffy Deck #11 Nico Robin #ST21-010"), not a card number: it
is no second card, nor the title's number, so a title writing no other names
its card by the house's stated number, or names none. A starter deck's `#`
number ("Starter Deck #ST03-009") stays its card's.

`onepiece_words.json` holds a few readings that name one copy and no other.
In Starter Decks 29 and 30 the `set_tags` of the alternate-art wordings ("Alt
Art", "Alternate Art", "Alternative Art", "Alt Art Rare", "Alternate Art
Rare") read them as the Full Art too, the houses' and PSA's name for it there,
and those of "Borderless", CGC's, as the Full Art alone; "Parallel", "Par" and
"Parallel Rare" name an alternate art or parallel there as elsewhere, never the
Full Art, and "Borderless" names no copy elsewhere. The pinned catalog sells
each number of those sets plain and Full Art or plain and parallel, never
both; where a number is sold both ways, an alternate-art wording names two
products and is left ambiguous by construction (`ReasonSeveralCards`), while
"Full Art" or "Borderless" names the Full Art. A deck
set's card is tagged with the deck it came in ("luffydeck", `deck_tags`), a
tag a title naming the card's set (Learn Together, Set Sail) may leave unsaid:
the set's number then names the card, a number the set sells in two decks
names two, and a deck the title does name must be the card's. A
`denying_words` entry's words ("Participant", "Participation") are read on a
product carrying every tag of its `on` ("anniversary") and none of its
`denies` ("winner"), where a copy carrying a denied tag is no copy the title is
silent on: "4th Anniversary Participant Monkey D. Luffy #P-110" is the copy
every player got, and a title naming neither stays ambiguous between it and the
winner's. A set tag no product of its set carries, a deck tag or a denying
entry's tag no product carries names no product, and is reported
(`CatalogProblems`); a denying entry lacking its words or tags fails the
constructor.

`onepiece_aliases.json` spells the houses' names of a Premium Card Collection
as the catalog's: "Premium Collection Film Red" is its Film Red Edition (the
Film Red promos name no collection, and "Film Red" alone stays theirs as much
as the collection's), "Best Selection Vol. N" (also after "PC", "Premium" or
"Premium Coll. Best Vol.") its Best Selection volume, "Bandai Games Fest
'23-'24" its 23-24 edition, "Premium Live Action" its Live Action Edition. A
volume or season is read as part of the label, so a title naming another, or
none ("Best Selection" alone), names no copy; "Premium Best Vol. N" without
the collection is the Premium Booster The Best's too and is not read. The
catalog files no card under the 25th anniversary collection, nor under a
World Tour edition at a leader's number, so neither wording is read.

**Yu-Gi-Oh!** reads the houses' names of a set as its own. `yugioh_words.json`'s
`set_words` spell one set's name their way ("Tin of the Pharoah's Gods", "BoL
Armageddon", "Streets Battle City", "Pharaoh's Servant" for the worldwide and
25th Anniversary prints alike, "Mega Pack" for both Legendary Collection
Kaiba prints, each sold as Mega Packs); `set_families` give a wording every
set whose catalog name holds one of a family's names ("Collector Tins" for
each "Collectors Tin", "Starter Deck", "Legendary Collection", "DSOD" for each
Dark Side of Dimensions Movie Pack), so the number says which, and a
number without its set's letters naming cards of two sets is several cards.
A set named only so, or by its name without the year it opens with
("Collectors Tin"), is held to the title's year: no earlier than its release
and at most a year after, so "2005 Collector Tins ... #BPT-009" names no
2003 tin and stays `year`; a title with no year is read by its number, as
any set named without a year is. `code_words` name the cards a number's
letters open with where the catalog
files them under another set's name ("Nike Collaboration" for NKC1 in
Miscellaneous Promotional Cards). No wording is read from a code alone: a
house's set words are left over unless one of these lists reads them, so a
title naming a tin's wave ("Collectible Tins Wave 1") stays
`unexplained_words`. The rarity and edition gates read these titles as any
other: a product sold in two editions the title does not name stays `printing`.
`reprint_words` ("Reprint", "Re-Print", "Reprinted") names, of twin prints the
year does not tell apart, the one print of a reprint set (a set whose name
holds a `reprint_floors` phrase) where the title's year is no earlier than
that set's floor and release year and every other print is of no reprint set,
and is explained on such a print only: "2025 LCKC Reprint Mega Pack" is the
2020 Date Reprint, "2023 Pharaoh's Servant Reprint" the 25th Anniversary
Edition, while "2023 LOB Reprint Red Eyes B Dragon #LOB-EN070", whose name
only the worldwide print spells, and "2018 LCKC Reprint" stay ambiguous.
Twin prints (a print and its reprint) are told apart by their sets' words,
then by the year. A name only one of them spells names that print only where
the title's year does not name another: at MRD-EN018 a 2002 title spelling
"Black Skull Dragon", as only the 25th Anniversary Edition does, stays
`year`, while one spelling "B. Skull Dragon" is the worldwide print, which
graders label with the set's first year. A
`set_words` set the catalog does not hold and a family no set's name holds
name no set, and `code_words` letters no catalog number opens with and a
`promo_sets` set whose code and name are not the catalog's are not read; each
is reported (`CatalogProblems`).
The reprint words are the house reading's own (`yugiohHouseOnly`): the
marketplace reads through a copy without them (§2.9); the set words and the
families' words are read in sellers' titles too.

**Magic** reads the name of the Secret Lair drop the catalog files a card
under (its `subsets`, whole or cut at a colon from either end: "Masters of
the Universe", "Life in Pelican Town") as said where the title states the
printing `drop_printing` names ("Foil"): a drop's cards are sold foil and
nonfoil, so "SLD Masters Of The Universe Borderless Bone Throne" of a PSA
slab stays `unexplained_words`, as does another drop's name on the card. A
drop name is read beside "Foil", or on a title read as the regular card
(below), and names the product that sells that printing; an etched or
alternative foil is its own product. "Chocobo Mythic Track Foil"
is a treatment phrase of the `chocobotrackfoil` tag, sold foil.
`promo_words` are read on a card carrying a `promo_tags` promo type as on a
promo set's: "bundle" is every card the catalog tags a bundle promotion (the
Commander bundle's Paradise Chocobo, Kaldheim's and both Modern Horizons'
bundle basics, Modern Horizons 3's #442-446). "Promo" is explained on such
a card but does not pick it over the card's prerelease or promo pack copies:
Piper of the Swarm and Ral are named by their numbers, and stay unmatched
without one. A
`promo_tags` tag that is no promo type of `matcher/magic`, or a
`drop_printing` that is no printing of `printings`, fails the constructor.

A Magic title naming no finish is read as the regular (Normal) card only
where `magic_words.json`'s `finish_on_label` reaches, and only for a
numbered card. The slab's grader must be one of its `graders` (CGC) and the
row's house one of its `sources` (Fanatics Collect), and the row must state
the card's collector number, on the title ("#179") or in the house's number
field, a number that names the product; a title with no number stays
`printing` ("Ixalan Carnage Tyrant"). A Fanatics title can leave out the
name of a special foil the grader's label prints ("Surge Foil"); the number
guards against it, as a special foil is numbered apart from the regular
card, so the number that names a product sold foil and nonfoil is never the
special foil's. The accepted risk: a title that leaves "Foil" out for the
plain foil of a numbered card sold foil and nonfoil is read as the regular
card. Other graders' slabs (PSA, BGS) and other houses' titles (Goldin,
Alt) are not covered and stay `printing`.
The title must name no printing (`printings`: "Non-Foil" names the nonfoil),
no treatment that sells one, and no `finish_words` word ("Galaxy", "Surge",
"Confetti", "Serialized", the catalog's foil-only treatments such as "First
Place", "Embossed" or "Japan Showcase"...) outside the card's name, read or
not; the product chosen must be neither an etched product nor one whose foil
is sold as a product of its own, and must sell a nonfoil printing. Silence
picks no product among several: it explains a drop's name only where one
product is left. A product sold in one printing is that printing:
a foil-only promo whose title leaves "Foil" out stays the foil, and a silent
title names no foil-only drop card ("SLD The Hobbit Borderless Arcane Heist
#2567" stays `unexplained_words`). A `finish_on_label` that names no grader
or no house, a grader that is no grader the titles name or is not in upper
case, as a slab is read, or a house not in lower case, as the rows name it,
fails the constructor (`checkFinishOnLabel`).

**Lorcana** names a promotion by the house's words for how it was handed out
(`distributions`: "Zootopia 2 Purchase", "Movie Gift" for the Moana 2 release
card, "Starter Set"), each explaining a word of the products listed for it
only. An entry's `catalog_source` must be words of each product's catalog
promotion source (the loader keeps it as `PromoSource`: "Movie Gift" is
"'Moana 2' release"); its `source` states an outside source for a product the
catalog sells as the only promotion of its name and version (the grader's
label names Rapunzel, Ethereal Protector 2/PD1 "Collection Starter Set"). An
entry stating neither is not held to the catalog.
`promo_source_tags` give a label's tag to the promotions whose catalog
promotion source is the one given (the prerelease packs), so
"Prerelease" names those and no expansion card of the name; the expansion the
source names is the only one a title may name beside it ("Hyperia City
Prerelease" on an Attack of the Vine! pack card stays `unexplained_words`).
"Attack Vine" and "AOTV" name Attack of the Vine!. A title silent on the
printing of a card sold plain and in Cold Foil stays `printing`. A product
`distributions`, `participation_copies` or `promo_source_tags` lists that is
no promotion of the catalog, or an entry its source does not bear out, leaves
that entry unread and is reported (`CatalogProblems`); a source tag no label
names, or a distribution stating two sources, fails the constructor.

**Riftbound** refuses a trial deck's sample ("Trial Deck") as
`non_set_product`, a reject phrase: the catalog sells none. A reject phrase a
set's name holds is not read, and is reported (`CatalogProblems`). "Release Event" and "Nexus Night"
explain no product, as the catalog ties no copy to either.

**Gundam** reads a prize copy `soleWinner` names (the catalog's one Newtype
Challenge copy of its number, a Legend Rare) by its `winner_labels` words
("Newtype Challenge") and a winner word ("Winner", "Winner Card"): the
title may leave out the rest of its label but a year (the mission), and a
mission it states must be the copy's ("Newtype Challenge Mission 3 Winner"
on the Mission 2 copy stays `unexplained_words`). "Newtype Challenge 02" is
an alias of "Newtype Challenge Mission 2", and a label's "Mission1" reads as
"Mission 1". A Store Tournament winner pack's
title, which does not say "Newtype Challenge", is not read so. A plain
"Legend Rare" or "LR" still names no copy beside an LR+ or LR++: Alt's
"Legend Rare Gundam #GD01-001" is the LR++ and a Fanatics "LR" slab of it
reads "Legendary Rare+". A `winner_labels` type with no winner words fails
the constructor; one no product carries, or with a product whose label lacks
the words, is not read, and is reported (`CatalogProblems`).

A Gundam title from a house `double_plus_unwritten` lists (Fanatics
Collect) does not tell a card's LR+ copy from its LR++ one: Fanatics never
writes "++", and its "LR+" titles hold LR++ slabs too. Alt
writes "LR++" and "Legend Rare++", so its "LR+" stays the LR+. Where such a
house's title reads as the LR+ by a rarity word ("LR+", "Legend Rare Plus",
"Legendary Rare+"...) and the catalog sells an LR++ of the card's number and
name, in any set (ST10-006's LR++ is sold in Eternal Nexus, its LR+ in the
starter deck), the title stays `variant` with both products as candidates.
A card with no LR++ is matched to its LR+, and a title that writes "++"
reads as the LR++ from any house. A
plain "LR" stays `variant` beside the plus copies, as above. A
`double_plus_unwritten` block naming no house or no rarity, a house that is
not one the rows name (`houses`: lower case), or a rarity the catalog does
not hold fails the constructor.

**What the catalog must bear out.** Data naming something the catalog or the
data itself lacks entirely fails the constructor: a series with no wording or
no run, a set the catalog does not hold (a promo set series', a house series',
a house era's), a box that is no promo box, a
`house_promo_box_titles` box given no title. A rule
the catalog no longer bears out card by card is switched off instead, and
reported (`Pokemon.CatalogProblems`), so that its titles read as they would
with no such rule and every other Pokemon title is still matched: a house series'
run that is not exactly its set's cards of its rarity (its numbers stay card
numbers, a title writing one beside a card number two cards), a
`promo_set_series` one of whose numbers is no card of its set (its wordings no
wordings of the set, "S1" a stray number again), a house rarity or promo type
no card is of (its words explain nothing), a `house_copy_sets` set the catalog
does not hold (no trait word explains anything, since `loneProduct` can no
longer be trusted), a `house_finish_variants` promo type no card is of (a
title must name it again), a `house_promo_box_titles` box that is no sealed
product of the catalog (its titles explain nothing: the key names a product
the datastore may rename), a `promo_set_wordings` key naming no promo set (its
words explain nothing) and a `house_box_event_types` promo type no card is
of (no box title explains anything, as the event guard can no longer be
trusted). A finish variant `variant_words_besides_label` does
not list fails the constructor. `cmd/auctionmatch` prints the problems once
before a run, and `cmd/ebaymatch` prints those of the marketplace's copy, a
promo set series being the one rule of them it reads. The Gundam, Lorcana,
One Piece, Riftbound and Yu-Gi-Oh! readers report theirs the same way, and
the marketplace's One Piece and Yu-Gi-Oh! copies their house reader's. Each
game's tests fail on any problem its pinned datastore reports, so a datastore
that stops bearing a rule out turns CI red while the runs go on without it.

**A printing's label.** `matcher.Card.Variant` holds the words the catalog
prints beside a card's name to tell a printing apart. The Gundam and
Yu-Gi-Oh! loaders set it from the datastore's `variant`, the Riftbound
loader from the gallery `subtitle`; the Flesh and Blood, Lorcana, Magic, One
Piece, Palworld and Pokemon loaders leave it empty. `slabtitle`'s Gundam,
Riftbound and Yu-Gi-Oh! readers, and `matcher/yugioh`'s rules, read it from
the card.

**`Verdict.Score`** is 1 for every verdict that reached a set and 0
otherwise. It is kept because `auctionmatch` stores it in the newspaper's
`score` column.

**When a row is matched again.** `auctionmatch` reads a row as pending when
it has no verdict; when its verdict's matcher version is of another family,
or of a lower count in the same family (`slabtitle.SplitVersion` splits
"pokemon-11" into "pokemon" and 11; counts compare as numbers); or, at the
same version, when the verdict was made against an older datastore than the
run's, or on the same datastore when the row changed after its verdict
(`updated_at` later than `matched_at`). A datastore dated the day after the
run's counts as the same one, since a caller dating its datastore by when it
loaded it can land a day late. `internal/matchrun` spells this rule once, for
every package that matches stored rows: `PendingCondition` for the pending
reads and `SaveCondition` for the save. The datastore's date is its own
`meta.date`, read with the backend in one pass by
`internal/datastore.ReadDated`, so `-datastore` takes a file, an
`http(s)://` URL or a `b2://` object. A sale with `removed_at` set and a lot
not live are never read. Each page is saved as one multi-row upsert
(`unnest` over one array per column) on `(kind, source, item_id)`; a stored
verdict of a higher count of the same family, or of the same version made
against a datastore dated two or more days later, is never overwritten, and
the saves it refused are counted in `Result.Skipped`.

**How a run saves.** A page's verdicts carry, as `matched_at`, the
database's clock at the page's read, not the save's: the crawl stamps
`updated_at` with the same clock, so a title rewritten between the read and
the save is later than its verdict and pending on the next run. `Run` holds
at most one pooled connection, and none while it matches. A cancelled run
stops between batches and keeps what it saved; a save or removal already
begun finishes within `matchrun.SaveTimeout` (2 minutes) per batch and
`matchrun.PruneTimeout` (5 minutes) for the removal. A save can, rarely, meet another run's removal
of the same just-ended lot's verdict: PostgreSQL aborts one with a deadlock
error, `Run` returns it, and the next run recovers. `Run` checks only that
its matcher is not a nil interface; a typed nil pointer inside it is the
caller's to avoid.

Known limits:

- A runner holding a datastore dated two or more days before a row's verdict
  leaves that row alone, even after the row changes: it waits for a runner on
  the newer datastore. Going back to an older datastore on purpose takes a
  matcher version bump.
- A sale the house removes keeps the verdict it had; only lots no longer live
  have their verdicts removed (`pruneLotsQuery`).
- No test runs the statements against PostgreSQL: `internal/matchrun`,
  `auctionmatch` and `ebaymatch` are tested against recording `database/sql`
  drivers that pin the statements, their arguments and their order.
- A run handed a newer datastore matches every stored row of the game
  again, so a daily datastore means a daily full re-match. This is
  deliberate: a re-keyed product or a newly added sibling corrects a stale
  match on the next run.

### 2.9 Marketplace titles - `slabtitle` marketplace reading, `ebaymatch`, `cmd/ebaymatch`

The newspaper's eBay job stores every live eBay listing raw (its title and its
eBay product id, the epid) and, for some products, the record eBay keeps of
the card (its number, name, set, finish and language). The packages below turn
those rows into verdicts the site reads (ADR-0010). The games are Pokemon,
Magic, Yu-Gi-Oh! and One Piece. A game joins by entering `marketMatchers` in
`slabtitle/market.go` with its version and its constructors, with its
reading in `market_<game>.go` embedding `marketBase` (built by
`newMarketBase` from the shared and the game's word files), its words in `data/market_<game>.json`, its
cases in `testdata/ebay_<game>_cases.tsv`, its house-only words split into a
`<game>HouseOnly` struct, and its stored name in `auctionmatch.StoredName`.

| Package | Role |
|---|---|
| `slabtitle/` (`market*.go`) | reads a seller's title, and a product record, against one game's backend; pure, no I/O |
| `ebaymatch/` | the run (`Run`): reads the pending rows from a `*sql.DB` it is handed, matches them, upserts `ebaymatchmodel`, prunes; and what the match job and the website share: `Verdict` and `Effective` |
| `cmd/ebaymatch/` | the command: opens the database (`AUCTION_DSN`), loads the datastore, prints the matcher's `CatalogProblems` once, calls `ebaymatch.Run`, prints counts and the `report` worklist |
| `internal/matchrun/` | the loop `auctionmatch` and `ebaymatch` share: page by key, match, save a batch, prune; and `OpenDB` and `NotifyContext`, which both commands open the database and stop on a signal with |

**Why a second reading.** The house reading of §2.8 expects what an auction
house writes: a title that ends with the grader and grade, and the grader,
grade, number and year often stated beside it. A seller on a marketplace
writes the card first and the slab anywhere ("PSA10", "Gem Mint 10 PSA",
"10 PSA"), adds words that say nothing about the card ("new cert", "grail"),
writes a collector number as "4/102", "#4/102" or a promo's code, or none at
all, and states nothing beside the title. The marketplace reading is a second
reading inside `slabtitle`, built on the first: it reuses the house gates
(`run`, `titleRules`), the catalog index, the finish and edition words and
`settle`'s confirmation through `b.Match`, and replaces how the slab and the
number are found. Its version family is its own (`ebay-pokemon-<n>`, family
`ebay-pokemon`), so a change to either reading never makes the other's rows
pending. `slabtitle.MarketplaceVersion` answers a game's version,
`MarketplaceGames` lists the games, `NewMarketplace` builds the listing
matcher from a backend, and `NewMarketplaceProduct` makes the product matcher
from that listing matcher, so the two read through one index of the catalog
and the caller decides how long it is kept; a game with no marketplace
reading, or a listing matcher of another sort, is an error, never the house
reading.

**The Pokemon reading** (`PokemonMarket.Match`, `ebay-pokemon-<n>`). The
order of evidence for a title; each step decides before the next reads:

1. The title is prepared: symbols written as the catalog's words, a number's
   slash closed up ("58 / 102" is "58/102"), the sales words taken out
   (`data/market.json` for every game, and Pokemon's own in
   `data/market_pokemon.json`). A grade word beside the grade is the slab's,
   and a word the reading knows from a card's name or set is the card's, so
   neither is lost.
2. The refusals that need no catalog: a listing of several cards (a lot,
   several `#` numbers, or slabs certified in a row: "sequential",
   "consecutive", "both" but not a photo's "both sides", "both pictured",
   "both shown", `lots` and `not_lots` in `data/market_pokemon.json`), a raw card
   the title hopes will grade or asks about ("Raw", "PSA 10 Candidate",
   "PSA 10 Contender", "PSA 10?", `raw` in `data/market.json`, every game's:
   `not_graded`, whatever slab it names), and what the house
   reading refuses before the slab.
   A language other than English waits for the slab; besides the house's
   words, "JPN", "Jap" and "JP" name Japanese, "CHN" and "CN" Chinese, and
   "KR", "KOR", "Korea" and "KO" Korean (`languages` in
   `data/market_pokemon.json`), outside the known phrases and the catalog's
   names holding one ("JP Exclusive" of a set, `not_languages`). The
   `not_languages` names are not held to the catalog: where the catalog
   renames one, a title writing the new name is at worst refused `language`,
   the conservative answer, and never matched to another card. A flag names
   a language too: any but the US, UK, Canadian and Australian flags
   (`english_flags` in `data/market.json`), read from the title as written,
   and so does kana, kanji, hangul or Thai script (`scripts`, every game's),
   unless the title says in that script that the card is the English
   printing ("英語", as in "英語版", `english_in_scripts`).
3. The slab the title states: a grader and a grade on either side of each
   other. A title naming two graders, or two slabs, is rejected
   (`grade_mismatch`) and keeps none. Where the title names no grader in the
   vocabulary, a word of two to five capitals right before a grade is read as
   a grader no list names ("KSA 10", "TCCG 9.5"), unless it is a grade word,
   a word of a phrase the reading knows, or a word naming no grader ("GRADE",
   "POP", "NM-MT"; `no_grader_words` in `data/market.json`); a site files such
   a slab apart from the graders it lists. A grade the
   title's own grade label puts more than a grade away is not taken, wherever
   the label stands ("PSA 7 Mint", "Gem Mint ... PSA 6"); the words sellers
   write for the card's condition ("NM", "Near Mint") contradict nothing, and
   a number after "#" or "No" is no grade. A label word counts only for the
   graders whose slabs print it, as the houses list them: Black Label for
   BGS, Pristine for BGS, CGC, SGC and TAG, Perfect for CGC
   (`grader_labels` in `data/grade_words.json`). For any other grader it is an
   ordinary word of the title, before the grader or after the grade ("Black
   Label PSA 10", "PSA 10 Pristine"), and the verdict carries no label;
   between the grader and the grade it is passed over, a seller's praise of
   the slab ("PSA Pristine 10" is a PSA 10 with no label). A slab with no
   numeric grade or a qualified one ends `no_grade` or `qualified_grade`; a
   title with no grader is `not_graded`. A grade its grader never issues
   (`not_issued` in `data/grade_words.json`: PSA's 9.5) is rejected
   `grade_mismatch` with no slab, as in the house reading. A month and year
   of certification ("New Cert 10/2026"), "original owner" and words about
   the slab ("stackable", "slab guard", "blue label", the "Grade" of "PSA
   Grade 9") are sales words, and a certification date is no year of the card. A whole grade is read with its
   decimal or without ("BGS 9.0"), and a grade written again after its label
   is one grade ("PSA 10 Gem Mint 10"). Subgrades listed after the grade, two
   scores or more in a row or three or more joined by "/" ("BGS 9.5 Gem Mint
   10 9.5 9.5 10", "10/9.5/9.5/10"), are the slab's and contradict nothing.
4. The collector numbers. What is no card's number is read out first (a
   grade, a year, a cert or serial, a population count, a long run of digits,
   a set's code before a colon). What is left is read as "N/M", "#N" or a
   promo's code, and for a title with none, a bare number standing beside its
   set or name.
5. The card: by its number (and total), else by its name, else by its set and
   printing, as the house reading chooses (`chooseAmong`), read plainly and
   then widened. Numbers naming cards of different names are a listing of
   several cards, rejected `several_cards`; numbers naming one card's reprints
   ("4/102 4/130") leave it ambiguous among them. A number naming nothing
   beside one naming a card leaves a word unexplained.
   The title must spell the card's whole name itself: an ex card's "ex" is
   the title's own, after the Pokemon's name, and an "ex" an alias writes in
   ("Unseen Forces" read as "EX Unseen Forces") never completes a name, so
   "Lugia 105/115 Unseen Forces" is no card. An upper-case "EX" right before
   an EX-era set's name is the set's; a lower-case "ex" is the name's, so a
   title calling a plain card by its name and "ex" names no card. An ex card's
   title that spells its EX-era set without "EX" is read with the one word
   serving both ("Exploud ex 92/100 Crystal Guardians"), and the distinctive
   EX-era set names written alone are aliases of their sets
   (`data/market_pokemon.json`). A set's code from a grader's label ("DRI",
   the "SV10" of "SV10: Destined Rivals") is set evidence where no set is
   spelled; a code that is also a word ("Pal", "Evo", `word_codes`) counts
   only written as a label writes it, right before a language ("PAL EN").
   A bare "151" is the set Scarlet & Violet 151; a collector number or total
   of 151 is read out before the aliases and is none. An error copy the
   catalog sells apart from its card (`error_prints`, Base Set's Black Dot
   Charizard) is dropped where the title does not name the error.
6. The printing and the leftover words are the house reading's. A serial copy
   that did not match is `variant`. A promo set series' wording ("First
   Partner Illustration S1", `promo_set_series`) explains words of its set's
   cards here as in the house reading, but only the house reading refuses a
   card outside the series the title names (`offSeries`): a seller's "First
   Partner Illustration S2 ... #042" is read by its number.
7. A title left ambiguous on one product answers what it states that the
   product is not (`stated`), since `Effective` would otherwise give it its
   eBay product's card. A copy the catalog sells apart that the title names
   by its promo words (Cosmos, Cracked Ice) is refused `variant`. A finish or
   edition the card was not printed in, but a copy sold apart was, is
   rejected `printing`, the candidate kept. A finish or edition naming one
   printing of the card is carried as the verdict's printing, the verdict
   still ambiguous; a title naming no edition leaves either edition open here,
   the Unlimited default being no statement. A finish the title negates
   ("Not 1st Edition", "Non 1st Edition", "No Reverse Holo", "not a 1st
   edition") states nothing; "Non-Holo" states the non-holo finish.

The case file (`slabtitle/testdata/ebay_pokemon_cases.tsv`) is the reference
for the wordings each step reads: every rule above has rows there.

A seller's title keeps the house default for what it leaves out: a Pokemon
title naming no edition is read as the Unlimited printing where the product
also sells a 1st Edition one (ADR-0009, P1's exception).

**The Magic reading** (`MagicMarket.Match`, `ebay-magic-<n>`). A Magic title
names its card by name and set (old sets print no number), so the reading is
the house reading of Magic (§2.8) around the marketplace's own steps:

1. The title is prepared: the words sellers write their own way respelled
   ("NM/Mint" read as the grade words it is, "Beckett" as BGS), a BGS
   grade's "Q" taken off ("9.5Q++" is 9.5), a seller's tag taken out (words
   in square brackets, or one word between hyphens, holding no phrase the
   reading knows, no grader and no digit: "[Limited Edition Alpha]", "[R]"
   and "[PSA 10]" stay), then the sales words and marks
   (`data/market.json` and `data/market_magic.json`: the game's names,
   "Reserved List", four digits alone in parentheses, notes on
   subgrades and quads, a population "of" a total, "not foil", "no foil"
   and "foil?", which state no finish). A sales word inside a
   card's name, a set's or a Secret Lair drop's ("Look at the Kitties") is
   the name's and stays.
2. The refusals before the slab are Pokemon's (several cards, a raw card,
   two slabs) and the house's; the languages sellers write besides the
   house's ("JPN") are refused once the slab is read, as is every language
   other than English: the reading reads no foreign print, the catalog's own
   Japanese products included. "Japan Showcase" names a frame, not a
   language. A flag names a language too: any but the US, UK, Canadian and
   Australian flags (`english_flags` in `data/market.json`), read from the
   title as written, is refused as `language`, as is another script read as
   Pokemon's is. A grade a seller asks about ("PSA 10?", "BGS 9.5 ?", any
   grader) or hopes for ("PSA 10 Contender") is no slab: the title is
   refused as `not_graded` (`raw` in `data/market.json`).
3. The slab is read anywhere in the title (step 3 of the Pokemon reading).
   What is no collector number (a cert or serial number, a population, a
   long run of digits) is read out, and so is a year: four digits from 1993
   to the catalog's last year, not after "#" and not inside a phrase the
   reading knows ("Core Set 2021", "Double Masters 2022"). The first year
   read dates the title for the house's year gate, wherever it stands.
4. The body is the title's parts between all of those, each spelled as the
   house spells a body, with a gap between them, so no name reads across the
   slab. The last "#" number among them is the title's number. A set's code
   written in capitals ("LEB", "MH2") is read as the set's name, or taken
   out where the part names the set otherwise ("Beta LEB"); a code that is a
   word of some card's name ("ONE", "WAR", "ICE") is no code, nor is a word
   on `not_set_codes`, English, slab and language words that are or could
   become a set's code ("MID", "MAT", "FRA", "GEM", "JPN"), and lower case
   is none. The marketplace's aliases follow the house's: the ways sellers
   shorten a set's name ("Alpha Edition", "Ltd Ed Beta", "Revised Ed", "2nd
   Ed", "4th Ed", "P3K", "LOTR"), each naming one of the catalog's sets.
   Where no "#" number is written, a number padded with zeros as the card
   prints it ("0471"), after its rarity letter or not ("R 0471", "M0398"),
   is the title's number when it is the only one; digits joined to others
   by a comma, point, slash or hyphen ("1,000") are none. Sellers' finish
   and frame wordings are respelled as the house reads them ("Ext Art" is
   Extended Art, "Fractured Foil" Fracture Foil), and the wordings of a
   series are aliases of its set ("Ultimate Masters Box Topper" is the set
   Ultimate Box Topper). "Non-Foil" states the nonfoil, as in the house; a
   title naming no finish of a product sold foil and nonfoil stays
   `ambiguous / printing`. A title naming Alpha or Beta (`sheet_sets`) has
   the print-sheet codes sellers write beside those cards taken out
   (`sheet_codes`: "C1", "U3", a rarity and colour letter as "U B"); a
   title naming neither keeps them, and they stay unexplained.
5. The card is the house's: its name and set, the number agreeing where one
   is written, its treatment and finish words, the leftover words explained.
   Nothing a house's label states is read: the house reading's own state
   (`magicHouseOnly`: the rule reading a Fanatics CGC title naming no finish
   as the regular card) is cleared in the copy of the matcher the
   marketplace reads through, so a seller's title naming no finish of a
   product sold foil and nonfoil stays `ambiguous / printing`.
6. A title naming no set (`rejected / no_set_overlap`) with a number names
   the set where every product of the card's name that the number names is
   of one set, and the card is then read in that set as in step 5, so its
   other words must still fit. The set's year must be within a year of one
   the title writes (`magicYearsApart`; a promo set's own year, not
   open-ended), and a set whose
   cards come out over years (a promo set, a box like Secret Lair) needs the
   year written: a card the catalog does not list yet may share a name and a
   low number with one of it.

The reading's cases are `slabtitle/testdata/ebay_magic_cases.tsv`. Magic
reads no product record: none is stored, and `MagicMarketProduct.Match`
answers every record `unmatched / no_card` (method `product_record`), so a
Magic product's verdict comes from its listings (`listings_agree`) or not at
all, and serves only to refuse a listing whose title names another product
(`Effective`, below).

**The Yu-Gi-Oh! reading** (`YuGiOhMarket.Match`, `ebay-yugioh-<n>`). The
reading is the house reading of Yu-Gi-Oh! (§2.8) around the marketplace's
own steps:

1. The title is prepared: the words sellers write their own way respelled
   ("Beckett" as BGS, but "BCCG Beckett" as BCCG), the code printed on the
   card read as its set's letters and its number ("LOB-EN001", "lob001",
   "LOB EN 001", "#SDK-001": `LOB #LOB-EN001`), then the sales words and
   marks taken out (`data/market.json` and `data/market_yugioh.json`: the
   game's names, "(1)", "not PSA", notes on subgrades). "Ultra Rare" and
   "Secret Rare", sales words of other games, name a rarity here and stay
   (`kept_words`); "Rare" and "Common" alone still go, so a title's "RARE"
   states no rarity.
2. The refusals before the slab are Pokemon's (several cards, "Playset", a
   raw card, two slabs), a listing of no card the catalog sells (another
   game, a proxy, an orica, a custom or oversized card: `rejects`, read
   outside the catalog's names holding one, so "Proxy Dragon" is a card),
   and the house's. A language other than English, by the house's words,
   the sellers' ("Jap", "KOR", "Deutsch", `languages`), a flag other than an
   English-speaking country's or another script read as Pokemon's is, is
   refused once the slab is read. A grade a seller asks about ("PSA 10?")
   is no slab (`raw`).
3. The slab is read anywhere in the title, and what is no collector number
   (a cert, a population) and a year (four digits from 1999 to the
   catalog's last year, not after "#", not inside a known phrase) are read
   out; a card named by digits alone ("7") is read as its card only beside
   its number, never in place of the grade.
4. The body is the title's parts between those, a gap between each. The last
   "#" number among them is the title's number, else the one bare number of
   three digits (the house's `bare_number`). A printed code is read where its
   set's letters open a catalog number (letters, not digits alone: "2018" of
   "2018-JPP01" is a year), its region's letters are the catalog's or a
   language's, and the catalog holds the number, with its "EN" or without
   ("FOTB18"), or the region names another language ("AP01-KR019", refused
   as `language`); letters and digits apart by a space alone need the digits
   padded to three ("SDK 001", not "SDK 10"). The code is read before the
   sales words are cut, so a seller's "LOB EN 001" is no "LOB-001". Its
   set's letters name the set, as the house reads a number's letters: every
   set holding the number, a print and its reprint told apart as the house
   tells them: by their sets' words, then by the year, a name only one of
   them spells naming that print only where the year names no other (§2.8).
   A code naming another card than the title's name
   names none (`unmatched / no_card`), two different codes list several
   cards (`rejected / several_cards`), and a European print the catalog
   lists under no TCGplayer product ("LON-E048") is none either. A title
   with no number is read among the products of the sets it names, through
   the same gates (`resolveIn`), where the card's name is at one number of
   every set whose name holds the longest set phrase named: a North
   American set printing the card at a European number too, or a set with
   a worldwide or 25th Anniversary print ("Invasion of Chaos (Worldwide
   English)" holding "Invasion of Chaos"), leaves it
   `ambiguous / several_cards`.
5. The card is the house's: its number, name and set, rarity, edition and
   tags, the leftover words explained. Sellers' edition words ("1st",
   "Unl", "LE", "Limited": `editions`) are read after the house's; a negated
   or questioned edition ("Not 1st Edition", "1st ed?") is cut as a sales
   mark and states none.
   Sellers' rarity words ("QCR", "PSR", "CR", "Platinum", "Prismatic":
   `rarities`) are read after the house's, each meaning the catalog's
   rarities listed for it; one meaning two the code holds ("Prismatic" on a
   Rarity Collection card) picks neither. A
   title naming no edition of a product sold in two, or naming two, stays
   `ambiguous / printing`. The houses' set wordings and family words
   (`set_words`, `set_families`: "Astral Pack One", "Legend of Blue Eyes",
   "Shonen Jump Promo") name a set in a seller's title as in a house's.
   Nothing only a house's title is read for is read: the house reading's own
   state (`yugiohHouseOnly`: the "Reprint" words that pick a reprint set's
   print) is cleared in the copy of the matcher the marketplace reads
   through, so a seller's "Reprint" is a word left over.

The reading's cases are `slabtitle/testdata/ebay_yugioh_cases.tsv`. Yu-Gi-Oh!
reads no product record (`YuGiOhMarketProduct.Match` answers every record
`unmatched / no_card`). As for Magic, a product's verdict is worked out from
its agreeing listings (`listings_agree`) or not at all, and is stored; it may
refuse a listing whose title names another product (`epid_mismatch`) but
never supplies a listing's match (`MarketplaceProductDecides` is false for
its family): one eBay product was found to hold several rarities and
editions of one code.

**The One Piece reading** (`OnePieceMarket.Match`, `ebay-onepiece-<n>`). The
reading is the house reading of One Piece (§2.8) around the marketplace's own
steps:

1. The title is prepared: the words sellers write their own way respelled
   ("Beckett" as BGS, "AA" as Alt Art), then the sales words and marks taken
   out (`data/market.json` and `data/market_onepiece.json`: the game's names,
   "Bandai", "Namco", "TCG", "CCG", "Holo", "Pre-Owned", notes on
   subgrades), none of which names a copy. "Secret Rare" names a rarity here
   and stays (`kept_words`).
2. The refusals before the slab are Pokemon's (several cards, "Playset",
   "Sequential", a raw card, two slabs; a raw card's mark inside a known
   name, "Future" ending the set's name "500 Years in the Future" before a
   grade, is the name's), a listing of no card the catalog sells (`rejects`:
   another game such as Weiss Schwarz, Carddass, Union Arena or a Shonen Jump
   insert, a proxy, a custom card, a sleeve, an uncut sheet;
   `reject_patterns`: a DON!! card, which the catalog files under no number),
   and the house's. The houses' "CCG" names Bandai's Carddass games and is
   refused there; the house reading's own state (`onePieceHouseOnly`: those
   words) is cleared in the copy of the matcher the marketplace reads
   through, so a seller's "CCG" is a sales word. A grade a seller asks about
   ("PSA 10?") is no slab (`raw`).
3. Every language other than English is refused once the slab is read, the
   catalog's own Japanese products included: the house's words, the
   sellers' ("JPN", "Jap", "CN", "Simplified", "KR", "FR", "Asia",
   `languages`), a title holding kana, kanji, hangul or Thai script read as
   Pokemon's is (`scripts`), a yen sign (`language_patterns`), a product
   sold in Japan only ("Premium
   Bandai", "V Jump", "Saikyo Jump", "Flagship Battle", "Standard Battle",
   "Card Gym", `japanese_only`), and a flag other than an English-speaking
   country's. A title's fullwidth forms ("ＪＰＮ") are read as their ASCII
   ones first. No catalog name, a card's or a set's, may hold a product
   sold in Japan only, and an English mark is never read inside one ("Swallow
   Bond en Avant"): the reading is not built otherwise. A title naming no
   language is read as English only where it copies a grader's label line
   (`labelLine`): after the slab or nothing, a year and "ONE PIECE", then a
   "#" and the card's number or code, then the slab where none came first,
   nine in ten of the line's letters in capitals. A grader's label prints a
   Japanese card's language ("2023 ONE PIECE JAPANESE OP05-..."). Any
   other match of a title with no English mark ("English", "ENG", "EN",
   `english_patterns`) is left `ambiguous / language`, the product its one
   candidate and the slab kept; `Effective` reads it as any ambiguous
   listing. Sellers of either language leave the mark out of many
   titles, so a title's silence names no language.
4. The slab is read anywhere in the title, and what is no collector number
   (a cert, a population) and the year dating the title (the first four
   digits from 1997 to the catalog's last year, not after "#" nor inside a
   known phrase, with a span's end: "2022-23") are read out; a later year
   stays in the body, where a promotion's label may spell it. The number is
   the card's code where the title writes one, with or without "#", spaced
   or joined ("OP01-120", "op01 120", "OP-01 120", "OP01120", "P-001"),
   else the last "#" number that is a card's; two codes naming two cards, a
   code and a "#" number that do, a code inside two sets' joined code
   ("OP14-EB04-093") or inside a known name reaching past it ("OP07-500
   Years in the Future") name none. The body is the title's parts between
   those, a gap between each.
5. The card is the house's: its number, name, set, variant words, labels and
   year, the leftover words explained, and a silent title beside other
   copies of its number in its set left `ambiguous / variant`. A title
   naming no set is read in the set its code names where every product at
   the code and the name stands in that one set, not a promotions' set; a
   copy of the number and name in any other set (a reprint, a promotion, a
   Japanese product) leaves the set unsaid (`no_set_overlap`). More
   copies are left open (`ambiguous / variant`): a label the catalog sells in
   another language too (an Anniversary Set's English and Japanese
   Versions), named by a title with no English mark ("English", "EN",
   "ENG", `english_patterns`); a set's card with no tags beside a Gift
   Collection's copy of it at its number and name (`silent_copies`), named by
   a title spelling neither the collection nor another label; and a set's
   card with no tags beside a release event's copy with none at its number
   and name (a set whose code ends "-RE", "-PRE" or "-ANN", `event_sets`),
   named by a title that is no label line (step 3). The copy is stamped and
   its label prints the event.

The reading's cases are `slabtitle/testdata/ebay_onepiece_cases.tsv`. One
Piece reads no product record (`OnePieceMarketProduct.Match` answers every
record `unmatched / no_card`). A product's verdict comes from its agreeing
listings (`listings_agree`) or not at all; it may refuse a listing that
names another product (`epid_mismatch`) but supplies no listing's match
(`MarketplaceProductDecides` is false for its family): some eBay products
that two or more matched listings name hold two catalog products (a card
and its parallel, or its reprint in a later set).

**Product records.** `PokemonMarketProduct.Match(ProductRow)` reads eBay's
own record of a card the way the title reading reads a title, with no graded
gate and no slab: a record is a card, not a copy. A language other than
English, or none stated, is `language`. The stated number, name, set and
finish are read as fields. Every verdict names the method `product_record`
and carries no grader. Unlike a seller's title, a record never defaults what
it does not state: it has no edition field and no Shadowless field, so a card
sold as both a Base Set and a Base Set Shadowless product, with neither
named, is `ambiguous / no_set_overlap`, and a product sold as 1st Edition and
Unlimited with neither named is `ambiguous / printing`.

**The golden files.** Each game's reading is pinned by one verdict per
title, as the houses' are (AGENTS.md, "The golden suites"), in two tables:
`slabtitle/testdata/ebay_<game>_cases.tsv` (magic, onepiece, pokemon,
yugioh), of titles written for these tests in the shapes sellers use, which
runs everywhere; and `ebay_<game>_golden.tsv`, of real listing titles. Real marketplace titles
are not committed to this public repository: that table lives in the private
newspaper repository, and the test reads it from the directory named by
`EBAY_GOLDEN_DIR`, skipping where the variable is unset or the directory holds
no such file. `TestMagicMarketGolden`, `TestOnePieceMarketGolden`,
`TestPokemonMarketGolden` and `TestYuGiOhMarketGolden` run them, and
`-update-ebay-<game>` rewrites both from the matcher's present answers; a person runs it and
reviews the diff. A change to what a marketplace title matches bumps the
version in `slabtitle/market_<game>.go`.

**Product verdicts.** `ebayproductmodel` holds one row per epid. A product's
verdict (kind `product`, keyed by epid) comes from its record when it has one
(`card_number` not null). A product with no record has one worked out from
its live listings (`fromListings`): it is `matched` (method `listings_agree`)
only when at least three live listings have a fresh `matched` verdict naming
the same product and printing, from at least two different titles, so that
one seller's copies of one wrong title cannot decide it. A listing's verdict
counts only when it is current: made since the listing's title last changed,
by the run's matcher version and on the run's datastore or a newer one.
Fewer listings or titles, or none matched, is `unmatched / no_card`; listings
naming two products or two printings are `ambiguous`, each product a
candidate (`several_cards` where the products differ, `printing` where only
the printings do). A product verdict never carries a slab.

**`Effective`.** A listing is shown under a product and printing only through
`ebaymatch.Effective(listing, product *Verdict)`, the one rule the report and
the site share. It is pure: it returns the match, or the reason for none
(`unmatched`, `epid_mismatch`, `no_slab` or `refused`). The slab is always
the listing's (a listing has one when it carries a grader and a grade); the
product and printing come from the table below. The caller gives the
listing's verdict (kind `listing`) as the first and its product's (kind
`product`) as the second; `Effective` does not check the kinds.

| Listing verdict | Product verdict | Result |
|---|---|---|
| none | any | `unmatched` |
| matched, no product id | any | `unmatched` |
| matched | matched, another product | `epid_mismatch`, with a slab or not |
| matched | matched, the same product | the listing's own match, its printing included; `no_slab` if it has no slab |
| matched | ambiguous, with candidates that leave the listing's product out | `epid_mismatch` |
| matched | none, unmatched, rejected, or ambiguous with the listing's product among its candidates (or with none) | the listing's own match; `no_slab` if it has no slab |
| ambiguous, no candidates | any | `unmatched` |
| ambiguous | matched | the product's, if it is one of the listing's candidates and the listing states no printing or the product's (else `epid_mismatch`); `no_slab` if it has no slab |
| ambiguous | anything else | `unmatched` |
| unmatched or rejected, with candidates | any | `unmatched` |
| unmatched or rejected, a refusing reason | any | `refused` |
| unmatched or rejected, a deferring reason | matched | the product's; `no_slab` if it has no slab |
| unmatched or rejected, a deferring reason | anything else | `unmatched` |

Only a product verdict made by a version of a game listed as deciding
(`slabtitle.MarketplaceProductDecides`, by the verdict's version family:
Pokemon's) supplies a match. Any other, Magic's, Yu-Gi-Oh!'s or One Piece's, a version of no game with a
marketplace reading, a house's, none or one that does not read, supplies
none: the rows above where the product's match is given ("the product's")
answer `unmatched` for it, while its refusal of a listing that names another
product or states another printing (`epid_mismatch`) stands. A Magic card is
printed alike in many sets, and a check of the listings that would take their
product's match found titles naming no set, and one naming another printing
(Summer Magic beside Revised), under products their agreeing listings had
matched; a Magic listing is shown only under the card its own title names.
`ebaymatch` stores every verdict with its version (`matcher_version` is not
null), so no stored verdict lacks one.

The refusing reasons say the listing is not a card to show whatever its
product says: `language`, `not_graded`, `no_grade`, `qualified_grade`,
`grade_mismatch`, `non_set_product`, `variant` and `several_cards`. The
deferring reasons let the product's verdict decide: `no_card`,
`no_set_overlap`, `printing`, `unexplained_words`, `year`, `number_mismatch`
and no reason. A test reads `slabtitle/verdict.go` and fails a `Reason*`
constant that is in neither set or in both, so a new reason is a decision.

`Effective` is not stored: `ebaymatchmodel` holds the two verdicts, and the
website calls `Effective` on them when it reads the listings. A change to
`Effective` therefore ships with the website's go-mtgban version, on every
stored verdict at once and with no new match run; a change to the reading
ships with the marketplace version and the run that matches again.

For importers: `Effective` does not check staleness, so the caller drops
stale verdicts before it calls it (the report reads only verdicts made since
the title's or the record's last change). A product without a record is
worked out from its listings only by a run of both kinds, so after a run of
the listings alone its verdict is still the last full run's, even where its
listings' verdicts have since changed. `Run` takes a non-nil database
and a matcher for each kind it is asked to run; the matcher of a kind it is
not asked to run may be nil, and is never called.
`Run`'s `Log` lines carry no prefix of their own; the caller adds one. The
read of the products without a record is unpaged: it holds every such
product of the game in memory for the run.

**When a row is matched again.** §2.8's rule, through the same
`matchrun.PendingCondition` and `SaveCondition`, a datastore dated a day late
included, with the change that makes a verdict stale measured from the
listing's title or epid (`title_changed_at`) and, for a product, from its
record (`record_changed_at`). A listing seen again or repriced is not read
again. The products without a
record are not paged by staleness: they are worked out from their listings on
every run, since a listing's new verdict can change theirs.

**What `Run` does, in order.**

1. Checks its arguments (a game the newspaper stores and that has a
   marketplace version; the kinds asked) and orders the kinds: listings, then
   products. The batch is `matchrun`'s to check and default: below 0 is an
   error, 0 is `matchrun.DefaultBatch`.
2. Listings: reads the pending live listings page by page on the primary key
   (`item_id` after the last read, in order), matches each by its title alone,
   and saves each batch whole in one multi-row upsert on `(kind, item_id)`
   before reading the next. `matched_at` is the database's clock at the
   page's read, set five minutes back. The crawl's upsert sets
   `title_changed_at` to its statement's start and commits later, so a read
   beginning in between still sees the old title; five minutes is longer
   than any crawl statement runs, so that read's verdict is never stamped
   after the change it missed. The cost: a title changed less than five
   minutes before a run is matched again on the next run. Every read of the
   run (the listings, the products with a record, the groups) uses that
   clock. A gone listing is not read, and keeps its verdict for as long as
   its row stays.
3. Unless a dry run, prunes the listing verdicts of the game's version family
   whose listing row the crawl has deleted.
4. Products with a record: the same loop over `ebayproductmodel`, by epid, for
   the products with a live listing, matched by the record alone.
5. Products without a record, only in a run that matched the listings and
   is not a dry run: one
   unpaged read of their live listings grouped by the product and printing
   the listings' current verdicts name, held in memory (so it reads what
   step 2 has just written), worked out by `fromListings` and saved through
   the same loop. A run of the products alone leaves them as they are: the
   listing verdicts may be of an older version or datastore, which would
   leave every one of them unmatched until the next full run.
6. Unless a dry run, prunes the product verdicts of the game's version family
   whose product no live listing names; the product's own row stays.

A cancelled context stops the run between batches and between these steps,
with the counts so far; a save or removal that has begun finishes within
`matchrun.SaveTimeout` or `matchrun.PruneTimeout`. `Run` stops at the first
error, a prune's included, and returns what ran before it. A dry run matches
and counts the listings and the products with a record, and saves and prunes
nothing; it skips the products without a record, which are read from listing
verdicts it did not save. The prunes are scoped by
the version family, not by the game, because a deleted listing's game is not
known; a run of one game never removes another game's verdicts. `Run` writes
only `ebaymatchmodel`: its role needs `SELECT` on `ebaylistingmodel` and
`ebayproductmodel`, and `SELECT`, `INSERT`, `UPDATE` and `DELETE` on
`ebaymatchmodel`.

**`cmd/ebaymatch`.** `ebaymatch match -game G -datastore PATH [-kind
listing|product|both] [-all] [-dry-run] [-batch N]` runs `Run` and prints
the counts. `ebaymatch report -game G` writes nothing: it prints
the verdicts by kind, status and reason, the share of live listings with an
effective match (`Effective` over each listing and its product), how each
was made (on the listing's own title, beside what its product's verdict
says, or through the product's verdict, by its method), why the others have
none, and the titles that most often end without a card, the
worklist for new aliases and reject phrases. The report holds real titles and
is for the terminal only; never paste it into a pull request, an issue or a
fixture. The connection string is `AUCTION_DSN`. Exit codes: 0 for success;
1 for a failure (the datastore, the database, a missing `AUCTION_DSN`, a
run's error, an interrupted run included); 2 for a usage error (no command,
an unknown command, flag, game or kind, a word left after the flags, a
match without `-datastore` or with a batch under 1). Neither it nor
`cmd/auctionmatch` prints the DSN: the database's own
errors are replaced by one fixed message each, and any other error text that
contains the string has it replaced by `<dsn>`.

Known limits:

- A product with no record needs three live listings from two titles to
  agree; a rare card with fewer stays unmatched, and its listings then stand
  on their own verdicts.
- Only Pokemon, Magic, Yu-Gi-Oh! and One Piece have a marketplace reading; the other
  games' listings are not matched.
- The reading follows sellers' habits, which move; new phrases are found
  through `report`, and each fix is a version bump and a re-match of the
  game's rows.

---

## 3. Scraper packages

Idealized shape: `NewScraper(b, creds...)`, a `*matcher.Backend` first,
always, returning a struct that holds `b` alongside unexported fields that
its `register.go` sets from `mtgban.Options` (`logCallback`,
`maxConcurrency`, optional `partner`/`affiliate`), `disableRetail`/
`disableBuylist` set through `SetConfig` where the store can run one half
alone (cardrush, coolstuffinc, enndal, facetofacegames, gamenerdz, games401,
hareruya, manaleak, mtgseattle and strikezone; every other two-sided scraper
runs both), and `inventory`/`buylist` + `inventoryDate`/`buylistDate`. A
package that fans out does it via `mtgban.WorkerPool`; a store read in one
request (cardkingdom, manapool, mintcard, merlion, arcanafrisia,
facetofacegames' export) or paced one page at a time (wisdomguild, enndal,
mtgseattle) does not. Every client comes from `mtgban.NewHTTPClient` except enndal's
buylist, whose cloudscraper transport keeps its own pace, Card Kingdom's
storefront clients (cloudscraper too), and the `cleanhttp` clients in
tcgplayer's site-facing helpers. Clients that change the defaults: toamagic
(`RateLimitLinearJitterBackoff`), cardsphere and mtgstocks
(`LinearJitterBackoff`), abugames (`WithHTTPWritesOnce`), games401 (more
retries) and trolltrader (longer timeouts). A `preprocess.go` translates
store naming into `InputCard` + `b.Match()`, skipping `ErrUnsupported`,
logging `AliasingError`s; results inserted via the `Add*` family. Every
scraper has a tagged `printf` helper (`x.logCallback("[TAG] "+format,
a...)`). File convention: `<store>.go` / `api.go` / `preprocess.go` /
optional `sealed.go` (a *separate* scraper struct with its own `SealedMode`
`Info`, holding the same `b`). Deviations: strikezone,
miniaturemarket, toamagic and secretdeskorrigans have no `api.go`, and
cardmarket and cardkingdom take their clients from `go-cardmarket` and
`go-cardkingdom`; manaleak, wisdomguild, trolltrader, vegassingles, merlion,
arcanafrisia, cardsphere, miniaturemarket and manapool have no
`preprocess.go`; miniaturemarket keeps its sealed scraper in
`miniaturemarket.go`; the largest packages add one file per game
(cardmarket, coolstuffinc, cardtrader).

**Constructors and games.** A scraper pricing more than one game keeps one
`map[matcher.Game]<vendor value>` and refuses a game it does not hold at the
constructor, with `unsupported game`. A single-game scraper (the Magic-only
stores, and merlion for Riftbound) accepts any backend and relies on its
registration, which `mtgban.NewScraper` checks against `b.Game`; the
cardkingdom, manapool and sealedev constructors return no error at all.
cardmarket, coolstuffinc and starcitygames also keep a per-game resolver map
(`gameResolvers`, `retailResolvers`/`buylistResolvers`, `catalogResolvers`)
that a new game needs an entry in; cardmarket and coolstuffinc test that
their maps stay in step with the games registered.

**Partial loads.** `WorkerPool` only logs a worker's error, so each scraper
chooses what a lost page means. tcgplayer (`loadPages`), coolstuffinc
(`walkCount`), starcitygames (the sell list), cardgamecorner, manaleak,
trolltrader, miniaturemarket, abugames, vegassingles, cardrush and games401
count failures and fail the run; cardtrader, cardmarket's `Index` and
`Sealed`, Card Kingdom's graded scraper, hareruya, strikezone, mtgseattle,
toamagic and secretdeskorrigans log and publish what they read; cardmarket's
`Market` aborts after a run of consecutive failed requests. starcitygames is
the one package that recovers a panic per product.

**The preprocess → `b.Match()` contract** (per listing): free text goes
through `b.Match()`; an outside id through the `MatchID` family
(`MatchID(id, foil, etched)`, `MatchIDFinish`, `MatchIDLanguage`) or
`ConvertID`; sealed product through `BuildSealedProductMap` and
`ResolveSealed`. Magic's two-sided tokens have their own lookups in
`matcher/magic` (`MatchTokenPairing*`). Every scraper's free-text path runs
through the same `Match` pipeline on the backend it was built on, so a
matching improvement lands for all of them at once and no scraper carries a
private shortcut, and no scraper can be told one game while matching against
another's datastore - `b.Game` is the one source of truth for which game a
backend prices. On `ErrUnsupported` silently `continue`; on `AliasingError`
log and `Probe()` (several scrapers also use `Probe()` to break the tie:
abugames, strikezone, cardgamecorner, manaleak, gamenerdz, mintcard); on
other errors log with context (many scrapers suppress known-noisy editions
first); then insert with `Add*`. Deliberate exceptions: wisdomguild turns an
aliasing error into `ErrUnsupported`, facetofacegames skips its own
`errNoID`/`errNotHeld` sentinels silently, and the id-only scrapers log every
`MatchID` error. `PriceRatio` is usually computed by reading back
`inventory[cardId]` before inserting the buylist row (facetofacegames reads
the row's own sell price, manaleak a `listedNM` map, and enndal and cardrush
set none). Two scrapers delete a card's buylist entries: gamenerdz'
`dropUnbought` a card with no NM offer, and hareruya the entries of a
duplicate listing once the card's own listing turns up.

### API-based

| Package | Service & auth | Notes |
|---|---|---|
| `tcgplayer` | OAuth via `go-tcgplayer` + cookie-authed marketplace APIs | The table-driven market, index and sealed scrapers every game prices through (see below), plus the SYP-list scraper (Magic, Pokemon, `QuantityPriority`); TCG Direct modeled as a Vendor with net-after-fees pricing. The per-seller scraper and the cookie, cart and seller clients are exported for tools and are not registered; `preprocess.go` is on no scrape path, only `cmd/tcgid4scryfall` calls it |
| `cardmarket` | `Index` takes no credentials; `Market` and `Sealed` use OAuth 1.0 HMAC-SHA1 (gentle retry) | `Index` is a **Market** (`MarketNames → MKM Low/Trend`, `MetadataOnly`, `Family="MKM"`); `Market` prices live listings as `Cardmarket`/`Cardmarket Powersellers` (`MKM`/`MKMPS`), strictly one request at a time and pre-filtered by the site's price snapshot (`BAN_API_KEY`); `Sealed` prices sealed product; `Index` and `Market` share the `resolver` and need the id catalog (`CARDMARKET_CATALOG_PATH`) and, per `BridgeUseOf`, the CardTrader bridge; EUR→USD; every game but Palworld, each built from an `matcher.Game` and mapped to Cardmarket's id inside the package |
| `cardtrader` | Bearer token | `Market` (**Market**, seller tiers, each with a graded twin (`CTGraded`, `CT0Graded`, `CT1DRGraded`) whose slabs are read from the listing's description, `Family="CT"`, `CountryFlag="EU"`); every game, each built from a `matcher.Game` and mapped to Card Trader's id inside the package; `Sealed` mirror for all but Palworld; bulk upload + cart APIs |
| `cardkingdom` | Public pricelist via `go-cardkingdom`; the storefront through cloudscraper for slabs | Buylist at every condition from its published grade schedule, with price ratios; `CreditMultiplier 1.3`; out-of-stock listings kept for their link, with the `Card Kingdom (last known)` (`CKBLLast`) sub-vendor; singles + `sealed.go` + `graded.go` (slabs, as `CKGraded`, read page by page from the storefront) are separate scrapers |
| `manapool` | Public JSON API | Scrapers `Manapool` (aggregate, `MatchID` by Scryfall id, `NoQuantityInventory`), `Index` (`MetadataOnly`) and `Sealed` |
| `merlion` | Public buylist CSV | Riftbound buylist-only; matches by the TCGplayer id in each product link, and reads the finish out of the condition column |
| `arcanafrisia` | Public buylist endpoint | Buylist-only EU vendor, shorthand `AF`; matches by Scryfall id and maps the store's NM/EX/GD/PL grades onto NM/SP/MP/HP |
| `cardrush` | Public buylist page, its rows read from the page's Next.js data; the storefront's in-stock product list | Japanese store, shorthand `CR`, Magic alone (JPY); no identifiers, so each row and listing is read from its set and the treatment notes ahead of the name, and only English copies and printings made only in Japanese are priced. NM- and EX+ count as NM on both halves; slabs and sealed are skipped |
| `enndal` | The store's in-stock product list, walked edition by edition; its Shopify buylist, read from the JSON product lists of its collections | Japanese store, shorthand `ENN`, Magic alone (JPY), buylist paid 20% more in store credit; each product code names its set, number, language and finish (`ECL-MW-0004-EN-NM-normal`), so a card is found by set and number first and by name and set only where the code's number is the store's own. English copies, and other languages only where the printing was made in them; MT and NM are NM, EX SP, VG MP, PR HP, and the buylist's MT row is not bought |
| `gamenerdz` | StorePass search feed, retail and buylist, through `internal/storepass` | Magic, Lorcana, One Piece and Pokemon; `CreditMultiplier 1.25`; reads a product by the TCGplayer id on its retail record first, then by wording (see its README). `gamenerdz_sealed` covers the same games from the `Sealed` line, by the store's own id first |
| `games401` | Tokenless Shopify Storefront API for retail; its own buylist site (`site-data`, `/api/filters`, `/api/cards`) | Canadian store, shorthand `401` (CAD); `CreditMultiplier 1.3`, `NoQuantityInventory`; places rows by the `TCG_<id>` tag, and borrows only `internal/storepass`'s wording helpers; see its README |
| `starcitygames` | `SCG_API_KEY`: a JSON catalog export for retail, the Meilisearch sell-your-cards index for the buylist | Magic, Lorcana, Riftbound and Flesh and Blood (`scgGames`); every buylist grade by its own status, HP filed at MP too since SCG grades none, and at PL where SCG makes no PL bid; serialized detection; sealed; `CreditMultiplier 1.3` on singles; see its README |
| `facetofacegames` | Partner API key (`F2F_KEY`), one daily NDJSON export per game | Canadian store, shorthand `F2F`, retail and buylist from one row each (CAD, retail only where `qty` has copies in stock, `CreditMultiplier 1.3`; a Played copy on sale is listed at SP, a foil's at MP; the buylist files a Played offer at SP and MP, a foil's at MP alone, and is floored as `abugames`' is); singles for Magic, Pokemon, Lorcana, Riftbound and Yu-Gi-Oh, sealed for those and One Piece. Magic matches by Scryfall id, with the TCGplayer id deciding where the two land on different cards (token sheets); the rest by TCGplayer id and finish. Links append the partner id as `?dt_id=<id>` to the row's product page |
| `trolltrader` | Public Shopify storefront, one request a second | UK store, shorthand `TTC`, Magic retail alone (GBP, `NoQuantityInventory`); matches by MTGJSON set code and collector number; see [trolltrader/README.md](trolltrader/README.md) |
| `cardsphere` | Session cookie (gentle 3s) | Unregistered, not run by bantool; buylist-only; `BuyPrice ×0.87` fee **and** `CreditMultiplier 1.1` |
| `mtgstocks` | Public API, fixed `curl` User-Agent | Unregistered, not run by bantool; MetadataOnly index (average/market interests) |

**The tcgplayer game scrapers.** `TCGGame` (retail) and `TCGGameIndex`
(index pricing) in `tcgplayer/game.go` and `gameindex.go` price the
products the game's catalog dump lists (`TCGPLAYER_CATALOG_PATH`, handed to
them as `tcgplayer.WithCatalog`), with its skus and printings; only prices
come from the live API. Where the dump marks the category `isDirect` (Magic,
Pokemon and Yu-Gi-Oh today), they also publish TCG Direct, its net after fees as the
TCG Direct (net) buylist, and TCG Direct Low. They are built from one table:

```go
var tcgGames = map[matcher.Game]int{
    matcher.GameMagic:            tcgplayer.CategoryMagic,
    matcher.GameLorcana:          tcgplayer.CategoryLorcana,
    matcher.GameRiftbound:        tcgplayer.CategoryRiftbound,
    matcher.GameOnePiece:         tcgplayer.CategoryOnePiece,
    matcher.GameYuGiOh:           tcgplayer.CategoryYuGiOh,
    matcher.GameFleshAndBlood: tcgplayer.CategoryFleshAndBlood,
    matcher.GamePokemon:          tcgplayer.CategoryPokemon,
    matcher.GameGundam:           tcgplayer.CategoryGundam,
    matcher.GamePalworld:         tcgplayer.CategoryPalworld,
}
```

Every game is in the table today; supporting a new one would be one more
entry here, provided the matcher has a datastore for it. Both scrapers
resolve a sku before pricing it (`tcgplayer/resolve.go`): its product id and
printing name through `Match`, then for a sku in another language that
printing's copy in it, where the datastore loads one. For Magic, the catalog
links stand in for the products the datastore names no card for.

### HTML / crawler

`coolstuffinc` (every game except Flesh and Blood, `CreditMultiplier
1.25`, the slabs as `CSIGraded`, one-off copies as `CSIUnique`), `hareruya`
(JPY, **bespoke 403 → 5-min backoff**, slabs as `HAGraded`), `cardgamecorner`
(EUR, Italian, retail alone, with the CardTrader bridge for
One Piece, Pokemon and Yu-Gi-Oh),
`abugames` (Solr, MINT-aware grading, each buylist grade a floor, so every
grade is filed at the best offer at it or below, the one PLD skips included,
`InfoForScraper`, graded slabs as `ABUGraded`), `mtgseattle`
(the storefront's JSON, matched by TCGplayer product id; the buylist is asked
for a set at a time, since the site times out on the whole of it, at
one request a second, since it refuses a faster client for a minute,
`CreditMultiplier 1.2`), `mintcard` (rides TCG SKUs and
requires the TCGplayer catalog, `CreditMultiplier 1.1`), `vegassingles` (buylist alone, read from
Hippolink by TCGplayer product id), `manaleak` (GBP), `miniaturemarket` (sealed-only, `MM_PARTNER`),
`strikezone` (category pages, Magic, Lorcana, Pokemon and Flesh and Blood, no
identifiers), `wisdomguild` (JPY, Magic retail alone: the cheapest in-line
offer per printing and grade across Japanese shops, one page every 5s, on a
self-hosted runner; it crawls only cards over a $1 TCG Low, read from the
site's API with `BAN_API_KEY`), and the unregistered `secretdeskorrigans` (CAD, French) and `toamagic`
(retail alone, English), which bantool does not run.

`sealedev` builds sealed-EV "scrapers" from matcher probabilities or
5,000-run booster simulations priced against the MTGBAN API (a product made of
whole sealed products draws from the openings kept for those), emitting EV
entries with dispersion stats (std-dev/IQR), `Family="EV"`, `SealedMode`, and
`MetadataOnly` toggled per sub-scraper. Some of its sources are estimated
rather than read: TCG Direct (net) where the buylist is missing, and
Cardmarket for the products its market scraper never polls, which
`sealedev/mkm.go` scales from the published guide's Trend column using a
calibration fitted from the same snapshot being priced. That fit is per game
and not portable, and Pokemon and Yu-Gi-Oh do not estimate well
enough to publish, for reasons upstream of the scaling.

**Not templates.** Some directories in a working tree are untracked WIP and
are not part of the committed module - `synthetic/` (a *computed* buylist with
no site behind it, synthesizing prices from TCG/CK/SCG, `MetadataOnly`) and
`mvpsportsandgames/`, whose non-conforming `Inventory() (record, error)` does
**not** satisfy `mtgban.Seller`. For new work, copy `starcitygames` (API) or
`strikezone` (HTML) - never an untracked orphan.

---

## 4. Tooling - `cmd/` and CI

Committed tools: **bantool** (the production orchestrator), **auctionmatch**
(auction verdicts, §2.8), **ebaymatch** (eBay verdicts, §2.9), **boosterGen**, **boosterList**, **manapoolOrders**,
and **tcgid4scryfall** (TCG id → Scryfall id export). A long tail of further
tools exists only as untracked working-tree WIP: anything under `cmd/` not
listed above is local and unreviewed, and some of it embeds live
credentials.

- **bantool** - a table of `scraperOption{flags}`, one per target, derived
  from the scraper registry rather than written out by hand: `targets()` in
  `cmd/bantool/main.go` walks `matcher.AllGames` × `mtgban.Registered(game)`,
  each scraper package having filed its own keys with `mtgban`'s registry
  from `init`, so bantool builds no scrapers of its own and an entry is a
  name and its flags and nothing else. It holds a target for every game a
  scraper registers for (`internal/workflowgen/targets.go` has one row per
  target). The table is a
  `map[matcher.Game]map[string]*scraperOption`: the game is the outer key and
  the store's own name the inner one, so a target's game is which sub-map
  holds it rather than something composed into or re-derived from its name
  at runtime. A required `-game` selects the sub-map; `-store` (plus
  `-sellers`/`-vendors` for a single-half run) takes a comma list of the
  bare names that sub-map holds, so a store is never told which game it
  belongs to twice. `resolveGame` and `enableStore` refuse an unknown game
  or store up front, listing what is actually registered, rather than
  leaving `mtgban.NewScraper` to fail deeper in. A target whose entry
  already answers for one half alone is refused rather than overwritten
  when `-sellers`/`-vendors` names it too. A target and the `game` input of
  the workflow scheduling it are pinned against each other by
  `cmd/bantool/workflows_test.go`, one `bantool-<game>-<store>.yml` file per
  target. `targets()` also holds half overrides: Yu-Gi-Oh and Lorcana
  `coolstuffinc_sealed` run their seller half alone. `-format` json/csv/ndjson, optionally followed by any compression
  extension simplecloud handles (`.xz`, `.bz2`, `.gz`); output through
  `github.com/mtgban/simplecloud` to local/B2/GCS/S3/HTTP; optional HMAC
  signing (`BAN_SECRET`); all credentials via env vars (godotenv autoload).
  It blank-imports `matcher/games`, which is what lets `-datastore` accept
  a file for any game without further configuration. The log
  callback is one option among the rest: `scraperOptions` puts
  `mtgban.WithLogCallback(log.Printf)` on every target it builds, alongside
  `WithAuthenticator`, the concurrency cap, the half a target is held to and
  the partner code its key's family reads from the environment. Each
  registered constructor in a package's own `register.go` then reads what
  it needs out of `mtgban.Options` (`opts.LogCallback`, `opts.Affiliate`,
  `opts.TargetEdition`, `opts.MaxConcurrency`, `opts.Secret`) and sets the
  scraper's unexported fields from it. `scraperResources` is the per-key
  switch that loads typed inputs: the Cardmarket catalog
  (`CARDMARKET_CATALOG_PATH`) and CardTrader bridge (`CARDTRADER_TOKEN_BEARER`)
  for cardmarket, the bridge for cardgamecorner, the TCGplayer catalog dump
  (`TCGPLAYER_CATALOG_PATH`) for `tcg_index`, `tcg_market`, `tcg_sealed` and
  mintcard, and the SYP catalog. For `-game magic` only, bantool also reads
  the curated sealed ids file (`MAGIC_SEALED_IDS_PATH`, published at
  `b2://mtgban-datastore/magic/sealed/sealed-ids.json.xz`) through
  `openPath` with the datastore B2 keys, `.xz` supported, and has
  `matcher.Open` fill the sealed products' missing ids from it
  (`WithSealedIDs`, gaps only, never changing an id the datastore holds);
  unset means no merge, and an unreadable or malformed file exits 1.
  `MAX_CONCURRENCY` and `AFFILIATE` reach
  every scraper. Output credentials are `B2_KEY_ID`/`B2_APP_KEY` (or
  `AWS_*` for S3), and the datastore's `B2_KEY_ID_DATASTORE`/
  `B2_APP_KEY_DATASTORE` fall back to them; `internal/datastore`, which the
  match commands use, reads `B2_APPLICATION_KEY_ID`/`B2_APPLICATION_KEY`
  instead. An `http(s)` datastore path goes through bantool's own read-only
  `HTTPBucket`. Scrapers load one after another; a failure naming one half
  keeps the other. After the run bantool logs the collision reports
  (`SuspectPricings`, `CollapsedPricings`) and writes
  `<out>/retail|buylist/<shorthand>.<format>`, publishing only a clean
  encode. It exits 0 on success, 1 on a fatal error or no data at all, and 2
  when some halves failed to load or dump (`run-bantool.yml` then uploads and
  reloads, and fails the job). `-sign` signs a URL with `BAN_SECRET`,
  forcing the host to `www.mtgban.com` unless it is localhost.
- **auctionmatch** - `match` writes the verdicts of one game's stored
  auction sales and live lots, `report` prints their counts and the titles
  that most often end without a card (§2.8).
- **ebaymatch** - `match` writes the verdicts of one game's stored eBay
  listings and products, `report` prints their counts, the share of listings
  with an effective match and the titles that most often end without a card
  (§2.9).
- **manapoolOrders** - Mana Pool buyer-order CSV dumps.
- **boosterGen / boosterList** - boosterGen draws boosters itself from
  `set.Booster` with weightedrand, not through `matcher/sealed`; boosterList
  prints, per sealed product, the cards of one random opening, through
  `sealed.BoosterPicks` for packs. Both, and tcgid4scryfall, read a local
  AllPrintings file, and `ALLPRINTINGS5_PATH` overrides their flag.
- **tcgid4scryfall** - TCGplayer id → Scryfall id mapping export.

**CI** (`.github/workflows/`). `ci.yml` runs a datastore-free style job on its
own - **Check formatting** (`gofmt -s -l .`), **Vet** (`go vet ./...`),
**revive**, **staticcheck**, **govulncheck** and a build - and a datastore-free
`go test -race ./...`, split by package across the `test-nodatastore` shards,
alongside one job per game, each restoring its own datastore from cache
(§2.7); Magic's job runs `go test -v` over the whole tree, split by package
across shards, and the others each run a scoped list (§2.7).
The single required check is the `mtgban-ci` job, which needs every test job
and fails on a failure, a cancellation or a skip.
Nightly, `race-magic` reruns the whole tree under `-race` with the Magic
datastore, one package at a time on each of its shards, and `race-coverage`
joins their profiles and writes each package's coverage to the run's summary.
There is one `bantool-<game>-<store>.yml` file per scraper target, generated
by `go generate ./internal/workflowgen` from the rows of
`internal/workflowgen/targets.go` (never edited by hand; the
package's test fails CI on any file its row does not reproduce), such as
`bantool-lorcana-cardmarket.yml` and `bantool-riftbound-tcg_market.yml`,
each triggered by cron plus
`workflow_dispatch`/`repository_dispatch`, and each delegating to the reusable
`run-bantool.yml` with `store`, `game` and `datastore-filepath` inputs.
A dispatch of `<game>-<store>` reruns one store, the type the site sends,
and `<game>-all` runs every store of that game in one call, e.g. `gh api
repos/mtgban/go-mtgban/dispatches -f event_type=lorcana-all`.
`.github/workflows/README.md` describes the workflows in full.
`run-bantool.yml` uploads to `b2://mtgban-dumps/<game>/<store>` and then pings
a signed `http://<game>.mtgban.com/api/load/<store>` URL so the server reloads
the fresh snapshot, when `vars.RELOAD_GAMES` names the game. Magic targets on
hosted runners prepend a `cache-datastore` job and pass a cached local path;
Magic targets on self-hosted runners (`cardmarket_market`, `wisdomguild`)
pass `vars.DATASTORE_MAGIC` straight to bantool; every other game's targets
skip caching entirely and pass a `b2://` path that bantool reads directly
(which is why they need the datastore B2 keys). Cron cadence and concurrency
grouping are set per row: the `cardmarket` (index) rows run twice daily with
no group, while `cardmarket_market` (daily) and `cardmarket_sealed` share the
`bantool-cardmarket` group with `queue: max`. No Makefile or Docker - plain
`go build` per `cmd/` subdirectory.

**Key dependencies**: goquery (HTML), retryablehttp + cleanhttp
(HTTP), simplecloud (storage abstraction), weightedrand (variable sealed
configurations, and `cmd/boosterGen`'s boosters), montanaflynn/stats (EV),
golang.org/x/text (normalization), lib/pq (the match commands),
cloudscraper (enndal, Card Kingdom's storefront), godotenv, plus the
in-house `go-cardkingdom`, `go-cardmarket` and `go-tcgplayer` clients.

---

## 5. Design through-lines

> The load-bearing decisions below are recorded as ADRs in
> [`docs/adr/`](docs/adr/) with full context and alternatives: UUID-as-key
> (ADR-0001), the original global backend (ADR-0002), atomic snapshot
> publication (ADR-0003, superseding ADR-0002), the localized matcher and
> scraper registry (ADR-0004, superseding both), the `matcher` package name
> (ADR-0005), graded slabs (ADR-0006), auction sellers (ADR-0007), SGC slabs
> (ADR-0008), slab titles matched by hand (ADR-0009) and sellers' titles read
> number first (ADR-0010).

1. **Everything keys on the matcher UUID** - scrapers are thin
   translators; correctness lives in one place. (By convention, not
   type-enforced; sealed inserts the product UUID directly.)
2. **One pipeline, pluggable rules** - `Match()` is a single skeleton and
   every game-specific decision is a `GameRules` hook. Adding a game means
   adding a package, not adding a branch to shared code; and because core
   never imports a game package, a Magic-only concept cannot leak into the
   Lorcana path by accident. Auction slab titles are the one exception:
   they are read by hand in `slabtitle` and only confirmed through
   `Match()` (§2.8, ADR-0009).
3. **Games self-register, consumers opt in** - the `database/sql` idiom.
   `RegisterGame` from an `init()`, a blank import to activate, `Open` when
   the game is known and auto-detection is unnecessary. A binary links only
   the games it imports.
4. **Sorted-record invariants instead of queries** - `entries[0] == NM` is
   produced by `add()`'s sort and consumed by `Arbit`; the CSV writers rely on
   the ordering too.
5. **Tables before code** - new-set support is data (`VariantsTable`, the
   edition aliases, the promo elements); per-set callbacks are the escape
   hatch, and they live in the game package rather than in core.
6. **Graceful degradation on dirty input** - `output()` finish clamping, the
   Id-path validation/reset, non-strict CSV loading, `ErrUnsupported` as a
   silent-skip channel distinct from real errors.
7. **Injected logging + bounded worker pools** - uniform operational
   behavior across scrapers via `WorkerPool` and injected log callbacks.
   Shared mutable state is rare: first none at all, computed per call or
   precomputed into the immutable backend; then an atomic snapshot,
   counter or flag, or a single owning goroutine; then a plain map behind
   a mutex. `sync.Map` is a last resort for a read-mostly cache whose
   lock-free reads were measured to matter, and the `Normalize` cache is
   the only one.
8. **No global, no publication** - loaders build independent backends and
   hand them to callers directly; there is nothing ambient to swap and
   nothing to publish. Several related operations capture a backend
   explicitly and pass it through; its nested maps, slices and pointers
   must remain immutable once built, since every scraper and report built
   on it shares them. See ADR-0004.

## 6. Extending the system

**Adding a store**: create a package with the file layout of §3, its scraper
holding the `*matcher.Backend` it is built on; implement `Seller` and/or
`Vendor` (and `Market`/`Trader` if it has sub-sellers), fetch with
`WorkerPool` + `mtgban.NewHTTPClient`, write a `preprocess.go` that builds
`InputCard`s and calls `b.Match`/`b.MatchID`, handling the store's naming
quirks. Add a `register.go` whose `init()` calls `mtgban.Register(name,
games, constructor)` under the key name bantool has always used for the
target and every game the scraper prices, then blank-import the package in
`cmd/bantool/main.go` - `targets()` walks `matcher.AllGames` ×
`mtgban.Registered(game)`, so a registered scraper is immediately a valid
`-store` value for its games, with no entry to write by hand. A scraper that
takes a catalog or bridge also needs a case in bantool's `scraperResources`.
Add one row per target to `internal/workflowgen/targets.go` and run
`go generate ./internal/workflowgen` to write its workflow:
`cmd/bantool/workflows_test.go`'s
`TestEveryTargetIsScheduledByItsOwnWorkflow` enforces the pairing in both
directions, failing the build if a registered target has no
`bantool-<game>-<store>.yml` workflow scheduling it, or a workflow names a
target that is not registered. It also checks that each file's
`repository_dispatch` types are exactly `<game>-<store>, <game>-all`. Set the
right `ScraperInfo` flags (`MetadataOnly`, `QuantityPriority`,
`NoQuantityInventory`, `SealedMode`, `GradedMode`, `AuctionMode`,
`CreditMultiplier`, `CountryFlag`, `Family`, `Game`). The hard part is always
preprocessing - which is why matcher's typed errors, variant tables, and
per-set callbacks exist.

**Adding a game**: create `matcher/<game>/` with a `Load(io.Reader)
(*matcher.Backend, error)` that refuses anything that is not its game's
datastore envelope, builds the backend with `matcher.NewBackend(spaces...)`,
files sets and cards through `AddPrinting`, `AddCanonicalName`/`AddName`,
`AddPromoType`, `AddRarity` and `AddSealed` (with `SealedIdentifiers`),
reads store ids through `LinkID`/`LinkString`, and ends with
`b.Complete(rules)`, which builds every index and attaches the rules (§2.1);
a `rules.go` implementing `GameRules` (embed `matcher.DefaultRules` and
write `Prefilter`, `AdjustName`, `AliasEdition`, `FilterCards` and
`PlainNumber`); a `register.go` whose `init()` calls `RegisterGame`; and a
replay suite gated on a `<GAME>_PATH` environment variable, run through
`gametest.Replay` with its own regeneration flag and seeds. When you add a
new field to `Backend` that an index or a lookup depends on, build it in
`Complete` or in the `Add*` helper that files its sibling, rather than in
each loader separately. Add the game to `matcher/games`, add a `Game`
constant in `matcher/game.go` and list it in `matcher.AllGames`. Existing
storefronts often come cheaply: a TCGplayer category is one entry in
`tcgplayer`'s `tcgGames`, and cardmarket / cardtrader / coolstuffinc /
starcitygames each need one constant naming the storefront's own spelling plus
one line in their `map[matcher.Game]<vendor value>`, and for cardmarket,
coolstuffinc and starcitygames the game's resolver in that package's
resolver map (§3). See the *Adding a game* checklist in `AGENTS.md` for the
workflows and CI jobs that go with it.

---

## 7. Primary consumer - `mtgban-website` (usage reference)

The reference embedder demonstrates the intended production topology:
**scraping and serving are decoupled.** bantool scrapes and uploads per-store
`Seller`/`Vendor` JSON; the website loads those snapshots and the matcher
datastore, and never runs scrapers in-process. Canonical patterns:

- **Activate a game, then load the datastore once at startup** - the matcher
  can match nothing until a game package is linked in, so blank-import
  `matcher/games` (or just the games you serve) and then call
  `matcher.Open(game, reader)` streamed from a `simplecloud` bucket and
  keep the `*Backend` it returns: every lookup is a method on it, and a
  scraper is built on it with `mtgban.NewScraper`. Replacing the datastore
  is loading another backend; the old one stays valid for whatever still
  holds it, and must not be mutated (§2.1).
- **Consume pre-scraped JSON** - `mtgban.ReadSellerFromJSON` /
  `ReadVendorFromJSON` per `game/name/kind/shorthand`.
- **Build a store from records** - `mtgban.NewSellerFromInventory` /
  `NewVendorFromBuylist` when you already hold an `InventoryRecord` /
  `BuylistRecord`.
- **Match user input → UUID, handle aliasing** - `b.Match(&InputCard)` on the
  backend that holds the game, with `errors.As(err, &AliasingError)` →
  `Probe()` to pick the newest printing (the upload flow);
  `b.MatchID(scryfallID, foil, etched)` for the external-id fast path.
- **Search dispatcher** - switch over `SearchEquals`/`SearchContains`/
  `SearchHasPrefix`/`SearchRegexp`/`SearchSealedEquals`, falling back to
  `Match`.
- **Arbitrage pipeline** - construct one `mtgban.ArbitOpts`, tune it with
  `CustomCardFilter(co *matcher.CardObject)` and
  `CustomPriceFilter(cardId, mtgban.InventoryEntry)` closures, then dispatch
  `mtgban.Arbit`/`mtgban.Mismatch` by direction over the loaded sellers and
  vendors; sort the `[]ArbitEntry`. Apply `CreditMultiplier` yourself
  if you want store-credit pricing - `Arbit` does not.
- **Buylist pricing reducer** - range `GetVendors()`, filter by `SealedMode`/
  shorthand, fold `vendor.Buylist()` entries into a price map
  (`getVendorPrices`).
- **Sealed introspection** - `GetSealedUUIDs` and `matcher/sealed`'s
  `ProductDecklist`/`ProductPicks`/`IsRandom`/`HasDecklist` (the website
  surfaces booster/deck flags but delegates generation to the matcher). It
  does not call `BoosterPicks`
  directly - for that, the embedded `cmd/` tools are the example.
- **CSV export**: `mtgban.WriteBuylistToCSV(b, records, creditMultiplier, w)`
  straight to an HTTP writer.
- **Plumbing the site reuses** - `NewHTTPClient` and its `WithHTTP*`
  options, `WorkerPool`, `GetExchangeRates`, `ParseCondition`, the slab
  helpers (`SlabLabel`, the graders) and `Profitability`/
  `ProfitabilityQuantityWeight` for scoring rows of its own.
- **Rarities and colours of the game served** - the search reads `r:` words
  through `RarityName`, a single letter as each of `b.Rarities` it begins,
  and ranks `r>`/`r<` by `b.RarityRank`; the palette and the guide list
  `b.Rarities` and `b.Colors` rather than a list written for Magic (§2.1).
