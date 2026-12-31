# go-mtgban - Architecture & Development Specification

**Module**: `github.com/mtgban/go-mtgban` (Go 1.26)
**License**: dual AGPLv3 + commercial (see [LICENSING.md](LICENSING.md))

go-mtgban is a trading-card market-data platform: it scrapes retail
inventories and buylists from many card stores and marketplaces,
normalizes every listing to a canonical card identity, and computes arbitrage
opportunities between them. Magic: The Gathering is the primary game; others
are supported alongside it - Disney Lorcana, Riftbound (the League of
Legends TCG), One Piece, Yu-Gi-Oh, Flesh and Blood, Pokemon and
Gundam - each with its own datastore, its own matching rules, and its own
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
ebaymatch/                                           eBay listings → cards, sealed → products (§2.9)
gradermatch/                                         graders' cards → cards (§2.10)
internal/matchrun/                                   the loop all three share
─────────────────────────────────────────────
matcher/                                             game-agnostic core
  + matcher/{magic,lorcana,riftbound,onepiece,     per-game loaders & rules
      yugioh,fleshandblood,pokemon,gundam}             (one per game)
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
  `Slab` (a grading service's label - grader, score, label, and the copy's
  certificate number where the store sends one - for a copy sold in a slab,
  nil for a raw one; see ADR-0006).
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
helpers take one - but nothing outside has to know them to ask for a game.
The games a scraper serves are the ones its `register.go` hands
`mtgban.Register`. The behavior flags are `MetadataOnly` (index prices only,
no conditions or quantities),
`QuantityPriority` (a `MetadataOnly` source whose quantities still count;
set only by `tcg_syplist`), `NoQuantityInventory`,
`SealedMode`, `GradedMode` (a singles seller of slabs only, every entry
with its `Slab`; it is named for its store, so the flag and the shorthand
are what tell it apart), `AuctionMode` (a live auction house: every price is a
bid, not an ask, so callers leave it out of price comparisons, which `Arbit`
and `Mismatch` do not do for them; ADR-0007), `CreditMultiplier`
(store-credit ratio), `Currency` and `CurrencyRate` (the currency a store
quotes where that is not USD, and the dollars per unit every price of the run
was converted at, from which `LocalPrice` gives the store's own price back;
empty where the prices do not share one currency and rate, and on Card Trader,
which prices by the country of the account asking), `DomesticOnly` (the store ships what it sells only within
its own country or region, the US where `CountryFlag` is empty; it says nothing
of where the store buys from), `Family` (the store's short code, shared by all
its scrapers and required by `NewScraper`; lowercased, it is the store's key in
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
locking. Worker errors go to a `logErr` callback, and `WorkerPool` returns how
many items did not finish, failed or never dispatched. Whether a lost item
fails a run is each scraper's own choice (§3, "Partial loads").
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
inside the retries), `WithHTTPProxy` (one connection per request, so a
rotating pool gives each its own IP) and `WithHTTPWritesOnce` (a POST or
PATCH is retried only on a dial failure or a 429).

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
`gundam`) each own their datastore loader and the game-specific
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
`"onepiece"`, `"yugioh"`, `"fleshandblood"`, `"pokemon"`, `"gundam"` -
so a consumer activates a game with a blank import and pays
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
`matcher/magic/tokenpairs.go`. Before anything is indexed,
`correctIdentifiers` puts the store ids of `scryfallCorrections` on the
printings Scryfall gives them wrongly or not at all, or takes a wrong one off
where the row names none, only where the printing still carries the wrong
value. Core's `matcher/table.go` retains only the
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
  carries its tag (`_ita`, `_a`, `_jpn`); only a copy filed in its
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
`cmp.Or(card.Language, "English")`; Riftbound and Gundam, whose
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
carries the card's `identifiers`. Every datastore loader skips a card whose
set is not listed (`b.Sets[code] == nil`). The loaders build a name's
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
Gundam loader does.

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
product ids included), Multiverse (Magic) and Cardmarket (Flesh and Blood,
Lorcana, One Piece, Pokemon, Yu-Gi-Oh). A bare id walks MTGJSON, then
Scryfall, then TCGplayer; Multiverse and Cardmarket ids answer only through
`ConvertID`. Then `AlternateProps`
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
Magic's are the printing's uuid plus the finish, always: `_n` for nonfoil,
`_f` for foil, `_e` for etched, even where the printing is sold in one finish
(split foil printings also carry `★`/`†` number suffixes). An Alternate Fourth
Edition copy, nonfoil alone, is the printing's uuid plus `_a`. mtgjson's bare
uuid is therefore no card id of ours, only an external one (`IDSpaceMTGJSON`),
and a sealed product keeps its uuid as is. `magic.CurrentID(b, id)` reads an id
that another release spelled, bare ones included. The datastore games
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
   per-card fixups. Lorcana and Riftbound keep the default
   `AdjustEdition`, whose `AliasEdition` trims the storefront noise ("Disney Lorcana: …",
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
kept inside the package. Lorcana keeps to those source files;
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
and Blood, Pokemon and Gundam publish one entry per finish, folded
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
Lorcana and Riftbound also take `DefaultRules.AdjustEdition`, which
applies the game's own `AliasEdition` and nothing else. A few override one hook further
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
Riftbound `*`, and Pokemon letters and zero padding.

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

**Store ids on sealed products.** A sealed product carries at most one id per
store, in `Identifiers`. Magic's come from MTGJSON, and what it lacks from
the ancillary file below. The datastore loaders read a sealed entry's
optional `identifiers` object, string values keyed by go-mtgban's identifier
names, where each store has its own, and hand `AddSealed` its map through
`matcher.SealedIdentifiers`, which fills `tcgplayerProductId` from
`externalLinks.tcgPlayerId` when the object lacks it; `AddSealed` drops empty
values.

The ids are collected from the scrapers' own output, in every game. A sealed
scraper publishes the store's product id as each entry's `OriginalID`,
however it placed the product. Once a day `mtgban/non-mtg-sealed` reads the
published files of the `*_sealed` scrapers its `stores.yaml` lists, keeps
each new id beside the product it was priced as, and publishes the ids per
game; what it cannot settle waits for a person there. datastore-gen puts them
in the next datastore, except Magic's, which `bantool` reads directly. So a
product is placed by its name until its id is collected and by the id from
then on, and no store is read a second time for it. A new sealed scraper
follows the checklist in `AGENTS.md`, "Adding a sealed scraper".

Outside Magic, the sealed scrapers try the store's id first, per product, and
fall back for the rest: Cardmarket to its print runs, the CardTrader bridge
and the name, CardTrader to the TCGplayer id and the name, Cool Stuff Inc (by
the retail row's `data-pid` and the buylist's `PID`), Star City Games,
Miniature Market, Game Nerdz, Bazaar of Magic, the Shopify stores and the
CrystalCommerce ones to the name. The last four do the same for Magic. Cool Stuff Inc, Star City Games and
Miniature Market skip a Magic product with no id, so a new one of theirs is
priced only once MTGJSON or a person gives its id. A fallback never lands on
a product holding that store's id (for Cardmarket and CardTrader, one that is
a number): the listing is refused as "product holds its own id" (each store
words it its own way), logged and, where the scraper tallies drops, counted.
Each of them ends its run, for every game, on the line "Priced <n>
products by id, <n> through a bridge, <n> by name", counting each store
product it priced once. It counts distinct store products with a recorded
price, which is why its total can differ from a scraper's older "Priced N"
line, which counts uuids or listings.
Cardmarket and CardTrader, whose catalogs a run reads whole, also log each
product whose id the store does not list as sealed; CardTrader only when every
expansion's blueprints were read. The other stores' runs see only what is listed
at the time, where a missing id says no more than that.

**Ancillary ids on sealed products.** `matcher.Open` takes
`matcher.WithSealedIDs(ids, report)`, the file non-mtg-sealed publishes for
Magic, read by `matcher.ReadSealedIDs`:
`{"<sealed uuid>": {"<id name>": "<id>"}}`, every value a non-empty string. It
fills gaps only, inside `Open` and before the backend is returned: an id a
product already holds is never changed, and one another sealed product holds,
in the datastore or earlier in the file, is refused, as is a
`tcgplayerProductId` another uuid owns in the TCGplayer index. The report
counts ids filled, redundant, in conflict and uuids that are no sealed product
of the backend.

**Ignored sealed products.** What a person settles there as no product of the
datastore (a foreign print, an accessory, a box TCGplayer does not list) is
published in the `ignored` section of the game's sealed ids file, as
`{"<id name>": {"<id>": "<the store's name>"}}`. `matcher.Open` takes it
through `matcher.WithIgnoredSealedIDs`, and a sealed scraper asks
`b.IgnoresSealedID` about an id no product holds before it tries the bridge or
the name: an ignored product is `SealedSkipped`, never priced, logged or
counted. An id on a product wins over the list.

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
| `mcmId` | `cardmarketId` | Flesh and Blood, Lorcana, One Piece, Pokemon, Yu-Gi-Oh |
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
cardtrader (with a hint), coolstuffinc, starcitygames, miniaturemarket,
gamenerdz, bazaarofmagic, shopify and crystalcommerce.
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
word; anything else is `ErrCardDoesNotExist`.
`ResolveSealedTied(name)` returns `ResolveSealed`'s uuid and error for every
name and, on a refusal that is a tie, the uuids it could not choose between
(sorted, distinct, two or more): several exact matches the outer container
did not settle, or several contained candidates level on all three keys that
the forgiveness rule would each have accepted alone. A name nothing reaches,
or a candidate refused for what the vendor said beyond it, is no match and
leaves the list nil. `SealedNameSubsumed` tells a
scraper when a vendor name strictly over-says a catalog entry
(`mtgban.DropSealedExtras` asks it of a whole catalog),
`SealedIsLanguageVariant` flags non-English wording, and
`SealedIsEmptyPackaging` flags a box, tin or tube sold without what it
holds. `RoutePrintRuns` lets a store product sold in both print runs of a
sealed product (a Yu-Gi-Oh! or early Pokemon 1st Edition and Unlimited box)
price each run: where the product it landed on has a twin in the other run that no store id
reaches, the store product takes both.

Sealed products are modeled end-to-end, in `matcher/sealed`, whose
functions take the backend first:

- `BoosterPicks(set, boosterType)` performs MTGJSON-rule weighted sheet draws,
  walking each sheet's weights against their sum so that opening a booster
  builds nothing per call, honoring `BalanceColors` (an approximation citing
  magic-search-engine) and per-sheet `AllowDuplicates`; a weight below one is
  never drawn, and the published `totalWeight`/`boostersTotalWeight` are not
  read. A sheet allowing no duplicates is drawn among the cards
  not yet drawn, its balanced slots included, and asking for more cards than it holds is an error.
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
files each. `abugames`, `bazaarofmagic`, `cardgamecorner`, `cardkingdom`,
`cardmarket`, `gamenerdz`, `games401`, `mintcard`, `mtgseattle`, `starcitygames`, `tcgplayer`, and
`toamagic` have a
`preprocess_test.go` to copy the table-test shape from; several more
packages carry tests of some other shape (a `*_test.go` covering a specific
fix) without one, and `mtgstocks` has none.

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
a title listing several `#` numbers, oddities), `readSlab`, an altered card, a
refused language, then the choice between the title's number and the house's
stated one. `readSlab` takes the house's grader and grade over the title's. The
house's grade label fills in a title stating none; one that differs from the
title's, or that the slab's grader or grade cannot carry, refuses the row as
`grade_mismatch` with no slab, as does a grade the grader never issued
(`data/grade_words.json`'s `grader_labels` and `not_issued`). Two numbers that
disagree go through `disagreement`; every verdict a number lookup gives passes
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
`houseOnly` for Pokemon (`pokemon_house.go`), `magicHouseOnly` for
Magic (`finish_on_label`), `yugiohHouseOnly` for Yu-Gi-Oh! (`reprint_words`)
and `onePieceHouseOnly` for One Piece (`house_rejects`). `withoutHouseReading`
answers a shallow copy of the matcher with that struct zeroed, sharing the
catalog's index and every other word; the marketplace reads through the
copy, so a house's wording can be taught without moving a seller's verdict.
Each game's `Test<Game>MarketHoldsNothingOnlyTheHouseReads` holds the copy to
it.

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

**What the catalog must bear out.** An entry that could never apply fails the
constructor: a series with no wording or no run, a box given no title, a house
or a grader not spelled as the rows spell them, a Pokemon promo set the catalog
does not hold. A rule the catalog no longer bears out card by card (a run that
is not exactly its series' cards, a rarity, tag or promo type no card carries, a
box that is no sealed product, a reject phrase a set's name holds) is switched
off instead, its titles read as they would be with no such rule, and is reported
by the matcher's `CatalogProblems`. `cmd/auctionmatch` prints the problems once
before a run, and `cmd/ebaymatch` those of the marketplace's copy. Each game's
tests fail on any problem its pinned datastore reports, so a datastore that
stops bearing a rule out turns CI red while the runs go on without it. Magic's
reader reports none.

**Each game's wordings.** The tables below list the data keys (in
`data/<game>_words.json` unless another file is named) that decide which card a
title names, or refuse one, by a rule of their own, and a test of each. The
doc of the field that decodes a key is the rule's reference and the test's
titles are its cases; every other key (a set's words, rarities, finishes,
languages, harmless words) has its doc alone. The goldens pin them all on real
titles.

*Pokemon.* Every `house_` key and `stamped_copies` is the house reading's only.

| Key | Effect | Test |
|---|---|---|
| `house_aliases` (`pokemon_aliases.json`) | reads a set or card in the houses' words ("SWSH GO", "Promo 30th Celebration", "Birthday Pikachu"), beside the same title without them (`eitherReading`), so it never turns a match into a refusal; two readings of two cards are `several_cards`. `years` holds an era's wording to its cards (`offEra`), `renames_card` a promo to the title's year (`housedPromoYear`) | `TestPokemonReadsTheHousesWordingsOfASet`, `TestPokemonHouseAliasCostsNoMatch` |
| `house_era_sets` (`pokemon_aliases.json`) | an era written alone ("Sun & Moon") reads as the title naming the era's first set, except that a twin in another expansion of the era leaves it `several_cards` (`eraTwins`) | `TestPokemonAHouseEraReadsAsItsFirstSetsName` |
| `house_harmless_words` | "English" says nothing of the card | `TestPokemonReadsTheHousesHarmlessWords` |
| `house_rarity_words` | "FUR" is explained only on a card of that rarity, the one product of its name and number in its set | `TestPokemonHouseRarityWordsReachOnlyTheirRarity` |
| `house_trait_words`, `house_copy_sets` | a tin or pack is explained only on a card whose promo type names it and that is sold as one product: no twin in any set, no blister, jumbo, miscellaneous or stamped copy (`loneProduct`). A Mega Evolution card called a "Mega Evolution Promo" one is refused where those sets hold a promotion of its name and number (`stampedCopy`) | `TestPokemonHouseTraitWordsReachOnlyALoneProduct`, `TestPokemonRefusesASetCardCalledItsErasPromoBesideAPromoCopy` |
| `house_rejects` | "Flipz" and "Artbox" are `non_set_product` | `TestPokemonHouseRejectsNameNoCard` |
| `house_series_numbers` | the `#` number after a series' wording ("Pikachu Rare #28 Pikachu #50") is the series', no second card, and holds the match to the series' set and card (`offHouseSeries`) | `TestPokemonReadsTheHousesSeriesNumbers` |
| `house_box_wordings` | a promo box's shorter name ("Tech Sticker") is written as the box's, with no plain reading beside it | `TestPokemonReadsTechStickerAsTheCollection` |
| `house_promo_box_titles`, `house_box_event_types` | a box's title ("Paldea Adventure Chest") is explained on a promo that is the one numbered product of its name and number in any set and was not given out only at an event (`soleNamedPromo`); it picks no card | `TestPokemonReadsTheBoxAPromoCameIn` |
| `house_finish_variants` | a finish the houses leave unnamed (Cosmos Holo) refuses no match on the one numbered product of its name and number, sold only in foil (`soleFinishCopy`); any other unnamed variant does (`unnamedVariant`) | `TestPokemonReadsASoleFinishVariantTheTitleDoesNotName` |
| `house_variant_words` | the houses' words for a variant ("ETB Center") beside `variant_words_besides_label` | `TestPokemonReadsThePokemonCenterETBInTheHousesWords` |
| `stamped_copies` | a title naming the stamp's set and saying "Stamp" is the stamped reissue (ADR-0009, P3; `stampedCopy`) | `TestPokemonReadsAStampedCopyTheTitleProves` |
| `promo_set_series` | a series' wording ("First Partner Illustration S1") explains its set's cards, and in the house reading refuses a card outside it (`offSeries`); the marketplace holds a card to its number | `TestPokemonRefusesAFirstPartnerSeriesTheCardIsNotOf` |

The house reading also refuses a range of numbers ("#1-30") as several cards
(`listsARange`, `TestPokemonRefusesARangeOfNumbers`). Two limits are accepted.
The twin checks see only numbered English products matched by name and number,
so a copy under another name is not seen. `loneProduct` is stricter than a
tin's own copies: a Zapdos ex in Jumbo Cards keeps the EX Collector's Window
Tin's Zapdos ex unmatched.

*One Piece.*

| Key | Effect | Test |
|---|---|---|
| `house_rejects` | the houses' "CCG" names Bandai's Carddass games, `non_set_product` in the house reading only | `TestOnePieceRejectsWhatIsNotACard` |
| `phrases` (`onepiece_rejects.json`) | the license's products that are no card of the game; no catalog name may hold one | `TestOnePieceNoCatalogNameHoldsARejectPhrase` |
| `not_card_numbers_after` (`onepiece_rejects.json`) | the `#` number after a deck's name ("Luffy Deck #11") is the card's place in the deck, neither its number nor a second card | `TestOnePieceADecksPlaceIsNoSecondCard` |
| `variants`' `set_tags` | in Starter Decks 29 and 30 "Alt Art" names the Full Art too, and "Borderless" it alone | `TestOnePieceAltArtIsAStarterDecksFullArt` |
| `deck_tags` | a title naming a deck set may leave the deck unsaid; a deck it names must be the card's | `TestOnePieceADeckSetsCardIsNamedBySetAndNumber` |
| `denying_words` | "Participant" names the copy every player got, not the winner's | `TestOnePieceAParticipantIsNoWinner` |
| `onepiece_aliases.json` | the houses' names of a Premium Card Collection; a volume or season is read and must be the copy's | `TestOnePieceReadsPremiumCardCollectionWordings` |

*Yu-Gi-Oh!*

| Key | Effect | Test |
|---|---|---|
| `set_words` | the houses' own name of one set ("Tin of the Pharoah's Gods") | `TestYuGiOhReadsTheHousesSetWordings` |
| `set_families` | a wording naming every set of a family ("Collector Tins"); the number says which, and the title's year must fit it | `TestYuGiOhHoldsAFamilysSetToTheYear` |
| `code_words` | a wording naming the cards a number's letters open, filed under another set's name ("Nike Collaboration") | `TestYuGiOhReadsTheHousesSetWordings` |
| `reprint_words`, `reprint_floors` | "Reprint" picks, of twin prints, the one of a reprint set the title's year allows (`reprinted`); house reading only | `TestYuGiOhReadsReprintAsTheReprintSet` |

Twin prints (a print and its reprint) are told apart by their sets' words, then
by the year. A name only one of them spells names that print only where the
year names no other (`TestYuGiOhHoldsANameOnlyOneTwinSpellsToTheYear`).

*Magic.*

| Key | Effect | Test |
|---|---|---|
| `drop_printing` | the name of a card's Secret Lair drop is explained only where the title states this printing ("Foil") or is read as the regular card: a drop's cards are sold foil and nonfoil | `TestMagicReadsASecretLairDropNameBesideItsPrinting` |
| `drop_products`, `drop_partner`, `drop_finishes` | a card's drops are named by the sealed products selling it: the words such a product opens with, those that may follow ("Secret Lair x") and the finish it may end with are taken off its name | `TestMagicReadsADropNameOffItsProduct` |
| `drop_aliases` | a drop whose product words its name its own way ("40000", "Vol") is named in the drop's wording too ("40,000", "Volume") | `TestMagicReadsADropNameItsProductWordsOtherwise` |
| `promo_words`, `promo_tags` | "Promo" is explained on a card carrying one of the tags ("bundle") as on a promo set's, and picks it over no other copy | `TestMagicReadsPromoOnABundleCard` |
| `finish_on_label` | a numbered card's title naming no finish is the regular card, for the graders and houses listed; house reading only | `TestMagicReadsACGCFanaticsTitleNamingNoFinishAsTheRegularCard` |

`finish_on_label` is listed for CGC slabs in Fanatics Collect's titles, the one
pair whose labels were read: CGC prints a foil's finish on its label, and the
silent titles' slabs printed none. A Fanatics title can leave out a special
foil's name ("Surge Foil"), so the title or the row must state the card's
number, a special foil being numbered apart from the regular card. The accepted
risk is a title leaving "Foil" out for the plain foil of a card sold foil and
nonfoil, which is read as the regular card. Any finish word, read or not,
keeps the title `printing`, as does a title with no number.

*Lorcana.*

| Key | Effect | Test |
|---|---|---|
| `distributions` | the houses' words for how a promotion was handed out ("Movie Gift") name, and explain a word of, only the products listed, each borne out by the catalog's `PromoSource` or a stated source, or, where the entry gives neither, only by the catalog selling them | `TestLorcanaReadsTheHousesDistributionWords`, `TestLorcanaDistributionsAreBorneOut` |
| `promo_source_tags` | "Prerelease" names the promotions whose `PromoSource` is the pack given, and the expansion it names is the only one a title may name beside it | `TestLorcanaReadsPrereleaseFromThePromotionSource` |
| `participation_copies` | the promotions the publisher says every participant got | `TestLorcanaNeverTakesAParticipationCopyForAPlacing` |

*Riftbound.*

| Key | Effect | Test |
|---|---|---|
| `phrases` (`riftbound_rejects.json`) | "Trial Deck", a deck's sample, is `non_set_product` | `TestRiftboundRefusesATrialDeckSample` |
| `program_words` | "Release Event" and "Nexus Night" explain no product: the catalog ties no copy to either | `TestRiftboundReadsNoCopyByItsEvent` |
| `number_aliases` | a number the houses write for a product filed under another | `TestRiftboundReadsANumberAlias` |
| `numbered_words` | "Crystal Rose" is explained only on a number with the letters given | `TestRiftboundReadsTheCrystalRose` |

*Gundam.*

| Key | Effect | Test |
|---|---|---|
| `winner_words`, `winner_labels`, `winner_rarity` | a winner word beside "Newtype Challenge" names the prize copy `soleWinner` reads; a mission the title states must be the copy's | `TestGundamReadsANewtypeChallengeWinnerByTheChallenge` |
| `double_plus_unwritten` | a listed house's "LR+" leaves a card that is also sold as an LR++ `variant` between the two | `TestGundamReadsAFanaticsLRPlusAsEitherPlusCopy` |

`double_plus_unwritten` lists Fanatics Collect, which never writes "++": the
slabs of its "LR+" titles include LR++ ones. Alt writes "LR++" and
"Legend Rare++", so its "LR+" stays the LR+. A plain "LR" names no copy beside
a plus one from any house.

**A printing's label.** `matcher.Card.Variant` holds the words the catalog
prints beside a card's name to tell a printing apart. The Gundam and
Yu-Gi-Oh! loaders set it from the datastore's `variant`, the Riftbound
loader from the gallery `subtitle`; the other loaders leave it empty.
`slabtitle`'s Gundam, Riftbound and Yu-Gi-Oh! readers, and `matcher/yugioh`'s
rules, read it from the card.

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

**Certificates.** A sale or lot whose house states a grader and a
certificate (`cert`) is placed by it too (`auctionmatch/cert.go`). Before
its first page a run asks which of the newspaper's grader tables
(`gradercertmodel`, `gradercardmodel`, `gradercardmatchmodel`) are missing
(`to_regclass`) and which the run's role may not read
(`has_table_privilege(..., 'SELECT')`). Where one is missing or unreadable
it sends nothing more, logs one line, `<Game>: certificates not read,
matching by title alone:` and which tables are missing or may not be read,
and matches by title alone, as before: a run never fails on SQLSTATE 42P01
or 42501 from these tables. A slab matched by title in such a run gets its
certificate only when it is next pending (a newer datastore date or matcher
version), not at the moment access is granted. With them it reads, once per run, each
certificate's card: first the card of a certificate the grader found
(`status = 'found'`) whose card (`gradercardmodel`) is of the run's game and
whose card verdict (`gradercardmatchmodel`, `kind = 'card'`, `source` the
grader, `item_id` the `card_ref`) is `matched`, of the game's graders' family
(`auctionmatch.GraderFamily`, "graders-pokemon") and made at or after the
card's `changed_at`; then, for a certificate the graders do not place, the
card the title verdicts of the game's other sales and lots of that grader and
certificate agree on, those placed by a certificate aside. A card of another
game, a verdict of another game's family (a card whose game changed keeps its
old verdict, and its game is not among the words that move `changed_at`), or
a verdict older than its card places nothing. A row is never placed by its
own earlier verdict. Graders are compared upper-cased, and graders and
numbers trimmed of spaces only (as PostgreSQL's `trim`). `gradercertmodel` is
compared on its key as stored, the house's grader lower-cased and trimmed and
its number trimmed: the newspaper's graders job writes the grader as
`psa` and the number as the house's trimmed and all digits, so the primary key
serves both the read and the pending clause below. The card then meets the
title's verdict (`applyCert`):

| Title's verdict | Result |
|---|---|
| matched, the certificate's product and printing | unchanged |
| matched, another product or printing | unchanged, a disagreement |
| ambiguous or unmatched, no candidates | matched by the certificate, method `cert` |
| ambiguous or unmatched, the certificate's product a candidate | matched by the certificate, method `cert` |
| ambiguous or unmatched, the certificate's product no candidate | unchanged, a disagreement |
| rejected | unchanged: a rejection is about the listing, not the card |

A certificate whose card names no printing is compared on the product. Each
pass's log ends with `cert disagrees` and the first 20 rows that disagree,
each with both product ids, in the run's log only; for lots these follow the
line of the verdicts removed. With the grader tables the pending queries also
take a row whose certificate has a `gradercertmodel` row, or a card verdict
behind it, newer than the row's own `matched_at`, so a certificate looked up
after a row was matched reaches it. That clause takes only a verdict of the
run's own version against a datastore no more than a day newer, one the save
may replace: a verdict the save keeps would otherwise be read on every run.
The probe also reads the database's clock, and no page's verdicts are
stamped later than it, so a certificate looked up after the run read its
certificates is still newer than the verdict and reaches the row on the next
run. A lookup committed after that read but stamped before it is not caught,
as a crawl's rewrite committed after a page's read is not. The matcher
versions are not raised for this: a stored verdict changes only where a
certificate is known.

**How a run saves.** A page's verdicts carry, as `matched_at`, the
database's clock at the page's read, not the save's: the crawl stamps
`updated_at` with the same clock, so a title rewritten between the read and
the save is later than its verdict and pending on the next run. Where the
grader tables are read, `matched_at` is capped at the clock at which the
certificates were read ("Certificates" above). `Run` holds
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
| `ebaymatch/` | the run (`Run`): reads the pending rows from a `*sql.DB` it is handed, matches them, upserts `ebaymatchmodel`, prunes; the sealed pass (`RunSealed`, below `sealedtitle`); and what the match job and the website share: `Verdict` and `Effective` |
| `cmd/ebaymatch/` | the command: opens the database (`AUCTION_DSN`), loads the datastore, prints the matcher's `CatalogProblems` once, calls `ebaymatch.Run` (or, under `-kind sealed`, `ebaymatch.RunSealed`), prints counts and the `report` worklist |
| `internal/matchrun/` | the loop `auctionmatch` and `ebaymatch` share: page by key, match, save a batch, prune; and `OpenDB` and `NotifyContext`, which both commands open the database and stop on a signal with |

**Why a second reading.** The house reading of §2.8 expects what an auction
house writes: a title that ends with the grader and grade, and the grader,
grade, number and year often stated beside it. A seller on a marketplace
writes the card first and the slab anywhere ("PSA10", "Gem Mint 10 PSA",
"10 PSA"), adds words that say nothing about the card ("new cert", "grail"),
writes a collector number as "4/102", "#4/102" or a promo's code, or none at
all, and states nothing beside the title. The marketplace reading is a second
reading inside `slabtitle`, built on the first: it replaces how the slab and
the number are found. Its version family is its own (`ebay-<game>-<n>`), so a
change to either reading never makes the other's rows pending.
`slabtitle.MarketplaceVersion` answers a game's version, `MarketplaceGames`
lists the games, `NewMarketplace` builds the listing matcher from a backend,
and `NewMarketplaceProduct` makes the product matcher from that listing
matcher, so the two read through one index of the catalog and the caller
decides how long it is kept; a game with no marketplace reading, or a listing
matcher of another sort, is an error, never the house reading.

**The reading, for every game.** Each game's reading embeds `marketBase` and
runs the house's gates (`run`) around the marketplace's own steps. Each step
decides before the next reads:

1. The title is prepared: sellers' spellings written as the words the readings
   know (`spellings`, `symbols`), then the sales words and marks cut
   (`sales_words`, `sales_patterns`). A word inside a phrase the reading knows
   (a card's name, a set's) is the card's and stays, as do the words a game's
   own file keeps (`kept_words`).
2. The refusals that need no slab: a listing of several cards (`lots`), a raw
   card, or a grade the seller hopes for or asks about (`raw`: "PSA 10?"), a
   listing of no card the catalog sells (a game's `rejects`), and what the
   house reading refuses before the slab.
3. The slab: a grader and a grade on either side of each other, anywhere in
   the title. Two graders or two grades are `grade_mismatch` with no slab, as
   are a grade its label contradicts and one the grader never issues. A label
   counts only for the graders that print it (`grader_labels` of
   `data/grade_words.json`), and is a seller's ordinary word for any other. A
   grader no list names ("KSA 10") is read where the title names none the
   readings know (`otherGrader`, `no_grader_words`). Subgrades, a grade written
   again and a certification date contradict nothing. A title with no grader is
   `not_graded`, a slab with no numeric grade `no_grade` and one with a
   qualifier `qualified_grade`.
4. The language, refused once the slab is read, so the verdict keeps it: the
   house's words, the sellers' (a game's `languages`, outside `not_languages`
   and the catalog's names holding one), a flag of no English-speaking country
   (`english_flags`), or another script (`scripts`) in a title not saying in it
   that the card is English (`english_in_scripts`).
5. The number: what is no collector number is read out (`not_numbers`: a cert,
   a population, a long run of digits; the grade; the year), and what is left
   is read as the game writes its numbers.
6. The card, its printing and the leftover words, as the house reading decides
   them, confirmed by the same `settle`. Nothing only a house's title is read
   for is read (§2.8, "House-only words").

The words of steps 1 to 5 are in `data/market.json` for every game and
`data/market_<game>.json` for one; the docs of `marketFile` and each
`market<Game>File` say what each key does, and where an entry the catalog does
not hold is an error. `not_languages` is not held to the catalog: a name it
misses is at worst refused `language`. The case files
(`slabtitle/testdata/ebay_<game>_cases.tsv`) are the reference for the wordings
each step reads.

**The Pokemon reading** (`PokemonMarket.Match`, `ebay-pokemon-<n>`) goes by
number first. A number is "N/M", "#N" or a promo's code, and, for a title with
none, a bare number beside its set or name. The card is found by its number
and total, else its name, else its set and printing (`chooseAmong`), read
plainly and then widened; a title with no number is read the house's way
(`houseReading`). Numbers naming cards of different names are
`several_cards`; numbers naming one card's reprints leave it ambiguous among
them. The title must spell the whole name itself: an "ex" an alias writes into
a set's name never completes a card's. A title naming no edition is the
Unlimited printing, as for a house (ADR-0009, P1's exception).

A title left ambiguous on one product answers what it states that the product
is not (`stated`), since `Effective` would otherwise give it its eBay product's
card: a copy sold apart is refused `variant`, a finish or edition only such a
copy has is rejected `printing`, and one the card has is carried as the
verdict's printing.

| Key | Effect | Test |
|---|---|---|
| `aliases` | sellers' names of a set or era ("151", "S&V"), after the house's shared ones | cases, 'A bare "151"' |
| `promo_codes`, `promo_eras` | a promo set's letters before its number ("SVP 045"), and the years each Black Star set was printed | cases, "promo code" |
| `word_codes` | a set code that is also a word ("PAL") is set evidence only as a label writes it, before a language | cases, "label words" |
| `error_prints` | a copy the catalog sells apart for a printing error is read only where the title names the error | `TestErrorPrintsAreCopiesOfACard`; cases, "printing error" |

**The Magic reading** (`MagicMarket.Match`, `ebay-magic-<n>`) goes by name and
set, since old sets print no number; a number only has to agree. It reads no
foreign print, the catalog's own Japanese products included. The year is four
digits outside a known phrase ("Core Set 2021"), and the first one dates the
title. The body is the parts between the slab, the year and the digits read
out, with a gap between them, so no name reads across the slab. A set's code in
capitals ("LEB") names the set, unless it is a word of a card's name. Where no
`#` number is written, the one number padded with zeros as the card prints it
("R 0471") is the title's. A title naming no finish of a product sold foil and
nonfoil stays `printing`. A title naming no set but a number is read in the one
set whose products the name and number name, the set's year within
`magicYearsApart` of a year the title writes; a set whose cards come out over
years needs the year written, as a card not yet listed may share both.

| Key | Effect | Test |
|---|---|---|
| `aliases` | how sellers shorten a set's name ("P3K") | `TestMagicMarketRefusesDataNamingNoSet` |
| `not_set_codes` | capitals that are never read as a set's code ("WAR") | `TestMagicMarketReadsASetCodeWrittenInUpperCase` |
| `sheet_sets`, `sheet_codes` | print-sheet codes ("C1") are cut only beside their sets | `TestMagicMarketCutsPrintSheetCodesOnlyBesideTheirSets` |

**The Yu-Gi-Oh! reading** (`YuGiOhMarket.Match`, `ebay-yugioh-<n>`) goes by the
code printed on the card, read before the sales words are cut, however spaced
("LOB-EN001", "lob001", "LOB EN 001"): its letters must open a catalog number,
and its region's letters may name another language, refused as such. The
letters name the set, a print and its reprint told apart as the house does. A
code naming another card than the title's name is `no_card`; two codes are
`several_cards`. A title with no number is read among the products of the sets
it names, where the card's name is at one number of them (`resolveIn`), else
left `several_cards`. A title naming no edition of a product sold in two, or
naming two, stays `printing`.

| Key | Effect | Test |
|---|---|---|
| `editions` | sellers' edition words ("1st", "LE"), after the house's; a negated or questioned one states none | `TestYuGiOhMarketReadsSellersEditionWords` |
| `rarities` | sellers' rarity words ("QCR"), after the house's; one meaning two the code holds picks neither | `TestYuGiOhMarketReadsSellersRarityWords` |
| `rejects` | a proxy, an orica, another game, read outside the catalog's names ("Proxy Dragon") | `TestYuGiOhMarketKeepsCardNamesHoldingAReject` |

**The One Piece reading** (`OnePieceMarket.Match`, `ebay-onepiece-<n>`) goes by
the card's code, with or without "#", spaced or joined ("OP01-120",
"op01 120"), else the last `#` number that is a card's; two codes of two cards
name none. A title naming no set is read in its code's set only where every
product at the code and name stands in that one set, not a promotions' set. A
silent title beside other copies of its number in its set stays `variant`.

Sellers of either language often leave it unsaid, so silence names no language:
a match of a title with no English mark is left `ambiguous / language` on its
product, unless the title copies a grader's label line, which prints a Japanese
card's language (`labelLine`). Every language but English is refused, the
catalog's own Japanese products included.

| Key | Effect | Test |
|---|---|---|
| `japanese_only`, `language_patterns` | a product sold in Japan only ("Premium Bandai") or a yen sign is another language; no catalog name may hold such a product | `TestOnePieceMarketRefusesWhatIsNoEnglishSlabbedCard` |
| `english_patterns` | the marks saying a card is English | `TestOnePieceMarketReadsASilentTitleAsEnglishOnlyOnALabelLine` |
| `rejects`, `reject_patterns` | another game, a proxy, a sleeve, a DON!! card | `TestOnePieceMarketRefusesWhatIsNoEnglishSlabbedCard` |
| `silent_copies` | beside a Gift Collection's copy, a title naming neither leaves the set's card open | `TestOnePieceMarketLeavesASetCardBesideAGiftCollectionCopy` |
| `event_sets` | beside a release event's stamped copy, only a label line names the set's card | `TestOnePieceMarketLeavesASetCardBesideAReleaseEventCopy` |

**Product records.** Only Pokemon reads them: the other games'
`Market<Game>Product.Match` answers every record `unmatched / no_card`, since
none is stored. `PokemonMarketProduct.Match(ProductRow)` reads eBay's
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
`slabtitle/testdata/ebay_<game>_cases.tsv`, of titles written for these tests
in the shapes sellers use, which runs everywhere; and
`ebay_<game>_golden.tsv`, of real listing titles. Real marketplace titles
are not committed to this public repository: that table lives in the private
newspaper repository, and the test reads it from the directory named by
`EBAY_GOLDEN_DIR`, skipping where the variable is unset or the directory holds
no such file. A change to what a marketplace title matches bumps the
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
Pokemon's) supplies a match. Any other, Magic's, Yu-Gi-Oh!'s or One Piece's, a
version of no game with a marketplace reading, a house's, none or one that does
not read, supplies none: the rows above where the product's match is given ("the
product's") answer `unmatched` for it, while its refusal of a listing that names
another product or states another printing (`epid_mismatch`) stands. A Magic
card is printed alike in many sets, and a check of the listings that would take
their product's match found titles naming no set, and one naming another
printing (Summer Magic beside Revised), under products their agreeing listings
had matched; a Magic listing is shown only under the card its own title names.
One eBay product was found to hold several rarities and editions of one
Yu-Gi-Oh! code, or a One Piece card and its parallel, so neither game's decides
either. `ebaymatch` stores every verdict with its version (`matcher_version` is
not null), so no stored verdict lacks one.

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
listing|product|both|sealed] [-all] [-dry-run] [-batch N]` runs `Run` and prints
the counts; `-kind sealed` runs `RunSealed` instead, never as part of `both`
(see the sealed pass below). `ebaymatch report -game G` writes nothing: it prints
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
an unknown command, flag, game or kind, a game without a reading for the
kind asked (`-kind sealed` takes `sealedtitle.Games()`, the others
`slabtitle.MarketplaceGames()`), a word left after the flags, a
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

**Sealed listings - `sealedtitle`.** A listing filed under a sealed segment
(`<Game>/boxes` or `<Game>/packs`) sells a product, not a card, and is read by
`sealedtitle`, pure and without I/O like the card readings. `New(game,
backend)` builds the matcher for one of `Games()` (Magic, Pokemon, One Piece,
Yu-Gi-Oh!); any other game, or no backend, is an error. `Match(Row)` returns
a `slabtitle.Verdict`. A title is read in three steps, in this order:

1. Gate (`gate.go`): the title as the seller wrote it, before anything is
   dropped, is read for what refuses it: `graded`, `repack`, `language`,
   `opened`, `part_of_product`, `case` and `several_units`.

   - `language` is a language's name or code in the title, or any letter of
     kana, Han, Hangul, Thai, Cyrillic or Greek: the words are read in ASCII, so a title in
     another script would otherwise be read by its Latin words alone, and no
     product's name answers for it. Accented Latin letters ("Pokémon") are
     folded and raise nothing.
   - `repack` is a repack, a mystery, custom or proxy product, random packs,
     and a seller's own Christmas or holiday bundle ("Christmas Bundle"),
     which holds whatever the seller put in it.
   - `part_of_product` is a code card, a topper or promos sold alone
     ("Promo Cards Only"), and a card said to come from a product ("promo
     from <set> Booster Box"). A promo said after the product's name is not
     read as one: catalogue-style titles list what a box holds that way
     ("Elite Trainer Box Booster Promo", "Collection Box - Promo (6
     Cards)"), and no wording tells a lone promo card from them.
   - `several_units` is a lot, a leading count, "x2" or "×2", "Qty 2",
     "10 ct", "Booster Box (2)", plural boxes or packs, "Set of 3", or two
     products joined by "+", "&", "and", "with", "w/" or "plus". A booster
     listed beside a promo is what one box holds ("Elite Trainer Box w/
     Booster & Promo").
   - The words a product's own name may carry ("Mini Tins [Set of 3]",
     "Booster Box Case", "Mystery Booster", "Japanese Booster Box", "Figure
     Collection", "2 Booster Packs & ... Pin", "... with Two Mini Tins")
     excuse a finding: it is reported unless every product the
     title reaches says its words, so one of several tied products saying
     them is not enough.
   - "case fresh", "from a sealed case", "never opened", "nothing missing"
     and "assorted art" are no finding, nor is a display case or a
     protective one said to come with the product, or not to ("in display
     case", "w/ Acrylic Case", "no protective case"). A protective case
     named alone ("Acrylic Case for <set> Booster Box") is what is sold, and
     is refused as a `case`.

   A count or a plural that says what a product holds is no finding, and one
   function (`held`) decides that for every place a title says one:

   - Contents are said of a holder named in the same title. A booster box,
     display, bundle or elite trainer box holds 6 packs or more (no such
     product in the catalogues states fewer), so "Booster Box 2ct" or "w/ 3
     packs" is more units unless the product's own count is that number (a
     collector box the catalogue says holds 4); a tin, blister, collection,
     kit or mini, tuck or special edition box holds any count said in packs
     ("3 Pack Blister") but not one said in pieces ("Tin 2ct"). So does the
     box of a collection, a tin or one promo card ("Figure Collection Box 5
     Booster Packs", "Greninja ex Box 4 Packs"), but a box in a "2-Pack" or
     "3-Pack" is two or three boxes, and a collection or tin in a "2-Pack"
     is two.
   - A count said with its unit ("Booster Box 36 Packs", "24ct", "36 x
     Booster Packs", "with 8 Booster Packs"): the holder stands anywhere
     before it, or after it with at most the set's or the kind's name
     between ("36 Play Booster Packs <set> Booster Box"): never past another
     product, a joiner, a number, "from" or "out", so "36 packs from a
     booster box" is loose packs. A multiplied plural may carry the kind's
     name ("36 x Play Boosters").
   - A plural with no count is contents after its holder or right before it
     ("Booster Packs Booster Box", not "Booster Packs From Booster Box").
   - A number in brackets names no unit and is contents only right after a
     holder that is not small ("Booster Box (36)"), or, from 6 up, after a
     display, where it is the boxes held ("Booster Display (2)" is two);
     "Tin (2)" and a "(2)" after the product's whole name are units. Before
     the product is named, a bracketed number is a set's number only from 6
     up or after a roman numeral, "vol", "part" or "series" ("Collection II
     (2) Booster Box"; "<set> (3) Booster Box" is three).
   - A number of 2 to 5 with no unit right before a box, display, ETB,
     bundle, tin, collection, kit or deck, or before the holder's own name
     ("<set> 2 Booster Box", "Booster Box 2 Box", "<set> 4 Elite Trainer
     Box"), or ending the title right after one of them or a pack, with
     "sealed" or "new" alone around it ("<set> Booster Box 2", "Elite
     Trainer Box - 3"), is not reported by the gate, since only the
     catalogue knows a set's own number; the product reached is refused
     (`several_units`) unless its name or its set's says the number ("Base
     Set 2 Booster Box"). Before a holder, a number after a roman numeral or
     "vol", or counting toppers ("2 Box Toppers"), is left alone.
   - A digit right after the game's name, with no unit, product or other
     number after it ("Pokemon 2 Unova Heavy Hitters Premium Collection"),
     is how many are sold: the product reached is refused (`several_units`)
     unless its name or its set's says the number. Two digits there are the
     game's anniversary ("Pokemon 25 Celebrations").
   - A number written with a decimal point (a set's code "SV4.5", "3.5")
     and a weight ("21.35g", "21 g", "21 grams") are no count in any place:
     "SV4.5 Booster Pack" says no "5 pack", while "SV4.5 5 Booster Packs"
     still says five.
   - A number right after "series", "vol" or "volume" is a name's number
     whatever follows it ("Series 5 Booster Pack"); a count said after it
     still counts ("Series 5 3 Booster Packs").
   - A number of three digits is a set's number or a year, except a count
     said with its unit after its holder ("Bundle Display 120 Packs").
   - "N Pack", "Pack of N", a number word after a product noun ("Booster Box
     Two") and "[N]" or "{N}" are read as counts too, and a product whose
     name says the words ("3 Pack Blister", "Two Legends") answers for them.
2. Clean (`clean.go`): the game's names, condition, shipping, presale dates,
   set codes, art and topper words, the size of a promo card, and a seller's
   shorthand ("ETB", "UPC", "1st Ed") are dropped or spelled out, so the
   resolver is handed the
   product's words; a word a set or product name says beside its neighbour
   ("New" in "Awakening of the New Era", "Heavy" in "Heavy Hitters") stays,
   and so does the art named after a pack when a product name says "Art"
   with the word after it ("Booster Pack Art Bundle").
   A Pokemon title saying "Celebrations" beside "30th" is read as the 30th
   anniversary's "30th Celebration", not the earlier set "Celebrations".
   Damage to the packaging ("dented", "small defects", "shelf wear",
   "crushed corner", "hole in the seal") and a weighed pack's weight
   ("Heavy 21.35g") are condition too. A damaged "box" ("minor box damage",
   "box wear", "damaged box") goes with its damage only when the title
   names a box elsewhere: said once, it may be the product's own word and
   stays, unless the title names a pack before it or says "packs" or "from"
   right before it ("Booster Pack box damage", "from a damaged box"), where
   it is the box a loose pack came out of. A seller's bracketed tag is not dropped for being bracketed.
   In Pokemon, "Black Bolt & White Flare" is dropped beside "Unova": the
   collections holding packs of both are filed under one of the two sets.
3. Resolve: `matcher.Backend.ResolveSealedTied` is asked the cleaned name,
   then, when that reaches nothing, the name without the counts of what the
   product holds and the box a collection is called ("Figure Collection
   Mewtwo Box"), then the name without the era (Pokemon's "Scarlet &
   Violet", "Mega Evolution"), which may only settle a tie on one of its
   products. A Pokemon title that still reaches nothing is asked again
   without the one Pokemon it names, which sellers say of the art
   ("Elite Trainer Box Rayquaza"), unless that may be what tells the product
   (`withoutArt`): it names the box ("Dragonite ex Box"), the product is a
   blister, a deck or a tin, names a Pokemon or says nothing of its set, or
   another product of the set says it. A title that still reaches nothing is
   asked again with the words of each wave a product is named in ("Booster
   Box (Wave 1 - Blue)"), which sellers leave out or say by the colour
   alone (`byWave`): a title saying "wave" or a wave's colour is read with
   the waves it names ("wave" and the number, or the colour) and no other;
   one saying neither ties the products the waves reach. A product reached must agree with the
   title: a title naming a
   box alone is no pack, a "blister", "display", "sleeved", "collector" or
   similar word the title says must be said by the product or its set, a
   display (outside Magic, where a booster display is the box) is
   reached only
   by a title saying "display", a product line ("Secret Lair") must be the
   product's, and a title naming another set in full, or two of its own
   words, names that set. A product that does not agree is no match. A
   title naming a booster box beside the other kind of product it reached
   ("Booster Box ETB") sells two (`several_units`); every count of packs the
   gate read as contents, bracketed and multiplied ones included, is checked
   against what the product holds (its name's count; else the game's
   standard for its kind, such as a half booster box's 18 or a booster
   bundle display's 60, with the count Magic's catalogue states added, or in
   its place when smaller): a multiple of it is more units, and any other
   count it cannot hold is no match. A number the product is named with
   ("151") is no count, and a product naming another container after its
   kind ("Booster Box Case", "Elite Trainer Box and Tin") has no count to
   check.

One product is `matched` (method `sealed_name`, the product's uuid as
`CardID`, its TCGplayer id as `ProductID`, 0 where the catalogue has none, as
for many Magic products, so a reader goes by `CardID`), with reason `damaged`
when the title says its packaging is damaged ("dented", "small tear", "box
wear", "hole in the wrap"): still the product, but not at a sound one's
price, so a reader pricing the product leaves it out. Damage the title denies
("no tears", "damage free"), a word of the product's own name ("Damage
Counter Box") and, for a pack, damage said of the box it came out of are
none. Several are `ambiguous`
(`several_products`, their TCGplayer ids as `Candidates`, which leave out
a product with none, so a tie can list fewer than two); none is
`unmatched` (`no_product`). The segment never picks between candidates: it
only refuses a matched product of the other kind (`wrong_type`), read from
its name's words outside brackets, or the whole name when those say no
container ("Booster Bundle (35 mini packs)" is a bundle): box or display
against pack; a name saying both is what its last container word says
("Duelist Pack: X Booster Box" is a box); a name saying neither, or ending
in another container (a bundle, a tin, a blister), stands in either segment.
A row whose segment is empty or
names neither part gets no type check: the listings table's column is `NOT
NULL`, so this is a guard, not a path rows take. A title that states no
print run ("1st", "Unlimited", "Limited") matches a product whose name
brackets one only when its set holds the product in no other run, nor with
none named ("Booster Box (24 count)" beside "Booster Box [Unlimited
Edition]"); when both exist the title is `ambiguous`. The
version strings are `ebay-sealed-magic-8`, `ebay-sealed-pokemon-8`,
`ebay-sealed-onepiece-8` and `ebay-sealed-yugioh-8` (`Version`); every change to a rule or a word list
that changes what a title matches bumps the game's. The hand-written cases
are in `sealedtitle/testdata/cases.tsv`, and those on counts and plurals,
each rule's matching wording beside the nearest one it refuses, in
`sealedtitle/testdata/counts.tsv`; `TestMeasure` runs the matcher over
saved search pages and real catalogues when `SEALEDTITLE_CATALOGUES` and
`SEALEDTITLE_TITLES` name their folders, and is skipped otherwise.
`TestGolden` pins a verdict per real sealed listing title, from the tables
`EBAY_GOLDEN_DIR` holds (`ebay_sealed_<game>_golden.tsv`, kept out of the
repository like the marketplace's), and is skipped where there are none.

**The sealed pass - `ebaymatch.RunSealed`.** The newspaper's eBay job keeps
sealed listings in a table of their own, `ebaysealedlistingmodel`: the
columns of `ebaylistingmodel` and the `segment` the listing was found under
(`Pokemon/boxes`), its `game` holding the names `auctionmatch.StoredName`
gives. `RunSealed(ctx, db, game, m, datastoreDate, opts)` is the listings'
pass over it: through `matchrun.RunKind`, kind `sealed`, it reads the game's
live sealed listings page by page on `item_id` by `matchrun.PendingCondition`
(stale when the title changed, `title_changed_at`), matches each row's title
and segment with `m` (`sealedtitle.Row`), saves each batch through the
listings' save as kind `sealed` under `sealedtitle.Version(game)`, stamped
with the read's clock five minutes back, and, unless a dry run, removes the
sealed verdicts of the game's sealed family (`ebay-sealed-<game>-N`) whose
listing row the crawl has deleted. `opts.Kinds` is ignored. A game outside
`sealedtitle.Games()`, no database or no matcher is an error before the
database is touched. A sealed verdict is never read by `Effective`, the
listing readers or the product groups, which select kinds `listing` and
`product` only, and the sealed family's prune pattern takes no marketplace
version. The role needs `SELECT` on `ebaysealedlistingmodel` too.
`cmd/ebaymatch match -kind sealed -game G -datastore PATH` loads only the
game's catalogue (`datastore.ReadDated`, then `sealedtitle.New`), not the
slab matchers, and runs `RunSealed`; its log names the rows "sealed
listings". `report -kind sealed -game G` prints the game's live sealed
listings by their sealed verdict's status and reason, made since the title
last changed or else "not matched yet".

### 2.10 Graders' cards - `gradermatch`, `cmd/gradermatch`

The newspaper's graders job stores the cards the grading companies list: CGC's
population service and PSA's public API each give, per card, the words the
grader uses for it. `gradercardmodel` holds one card per row, keyed (grader,
card_ref), with the game under its stored name. The packages below place each
card among a game's cards and write one verdict per card to
`gradercardmatchmodel`, which the site reads (ADR-0011). The games are those
`slabtitle` has a title matcher for (Magic, Pokemon, One-Piece, Yugioh,
Lorcana, Riftbound, Gundam; `auctionmatch.StoredName` names them).

| Package | Role |
|---|---|
| `gradermatch/` | `Title` writes a card as a slab title; `Run` reads the pending cards from a `*sql.DB` it is handed, matches each title with the game's `slabtitle.Matcher`, upserts `gradercardmatchmodel`; `Version` |
| `cmd/gradermatch/` | the command: opens the database (`AUCTION_DSN`), loads the datastore, calls `gradermatch.Run`, prints counts and the `report` |
| `internal/matchrun/` | the paging, saving and stopping `auctionmatch`, `ebaymatch` and `gradermatch` share |

**A card becomes a title.** `Title` writes the card as an auction house would
write a slab: the year, the game's words ("Pokemon", "One Piece"), a language
other than English, the set name, the variant, the rarity (only where it tells
products apart, below), the card's name, `#` and the number, the grader in
capitals and a grade of 10, each part left out where the card has none. The game's title matcher (`slabtitle`) then reads that title,
so a grader's card is placed by the rules that place a house's slab and every
fix to them applies here. The grade is a stand-in: the title matchers place a
title only when it names a slab, and a grader's card has no grade, so the
verdict is stored without the slab it read (grader, grade and label are
empty). Where a grader names a set in words the matcher does not read,
`gradermatch/data/set_names.json` maps the grader's set name to the one the
matcher reads, by grader and game. A CGC name is looked up without its
language but with its set's code ("Mega-Pack Tin (MP25)"), so an alias never
takes in a set of another code; only a name with no alias loses its code.
PSA's brand opens with the game's words
("POKEMON ..."), which are dropped, as the title writes them itself.

CGC's words are written as the houses write them:

- Its set name loses the card's language (" - English") and the set's code,
  in brackets ("Unleashed (UNL)", "Hyperia City (EN 14)") or before "EN"
  ("Surging Sparks - SSP EN"); a year in brackets stays. A Magic set opening
  "SLD: " is the catalog's one Secret Lair Drop.
- A One Piece variant in CGC's words ("(Borderless) Alt Art", "SP Ver. (SP
  next to number)") is written in the houses' ("Alt Art", "SP").
- A Magic number loses the set's count CGC writes after it ("089/287" is
  "#089"), which the title readers do not take as a collector number.
- CGC's description is a rarity no house writes in a title, and is left out,
  except where the rarity tells one number's products apart: Gundam's ("R",
  "LR+", a plus naming the parallel) and Yu-Gi-Oh!'s, in the houses' words
  ("(Diag. Pat) Sec Rare" is "Secret Rare"; one still in brackets is left
  out). Lorcana's "Demo" marks The First Chapter's demo copies, which the
  catalog does not sell, and is written so that they are not read as the
  set's own copy.

**The plain printing.** CGC names a card's finish or edition ("Reverse Holo",
"Foil", "Cold Foil", "1st Edition") and leaves the plain one unsaid. Where a
CGC card's title leaves the printing open (Ambiguous, `printing` or
`several_cards`), its variant is none or one CGC also writes with a finish
("Borderless" beside "Foil Borderless"), and its set is one in which a card of
the game, pending or not, names one of the game's other finishes in its
variant ("Reverse Holo" or "1st Edition" for Pokemon, "Foil" for Magic, Lorcana
and Riftbound, "1st Edition" for Yu-Gi-Oh!; `Run` reads these sets before the
pass), the title is read again with each of the game's plain words
("Non-Holo" and "Holo" for Pokemon, "Non-Foil" for Magic, Lorcana and
Riftbound, "Unlimited" for Yu-Gi-Oh!). The card is placed only where exactly one plain printing of a
product the first reading left comes of them; a Pokemon card sold both
non-holo and holo stays Ambiguous. A card left on `several_cards` is placed
only where the catalog sells its finishes as products of their own: it is read
with each of the game's other finishes too, and every product it was left on
must be reached by a finish's reading (the product it places, or those it is
left between, as Pokemon's reverse holo patterns); a product no finish reaches
is another card, and the card stays Ambiguous. A set in which CGC names no
finish (a Buy-a-Box promo, a Secret Lair drop of borderless cards only) gives
no sign that its silence means the plain printing, and its cards stay as the
title left them. A finish is read as words, in any case, and not after "Non":
CGC's "Winner (Non-Foil)" or "Non-Foil Art/Text", written of 34 Magic cards in
13 sets, names the plain printing and is no sign of a foil, and "Foiled" is no
"Foil". This evidence is
not part of the pending test, in either direction: a card that first names a
finish in its set moves the set's other cards only when they are matched again
(`-all`, or a new version), and where the evidence is withdrawn (the only card
naming a finish is renamed or leaves the set) the cards it placed keep those
placements until an `-all` run. The verdict's method ends
`+cgc_plain_printing`.

**`no_set`.** A card with no set wording left to write (no set name, or a PSA
brand that is only the game's words) is not matched: a title naming no set
could be placed under the wrong printing. Its verdict is `unmatched` with the
reason `no_set`.

**The version.** Verdicts are stored under `graders-<game>-<n>` (for example
`graders-magic-101`): a family apart from the houses' and the marketplaces',
with n the count of the game's title matcher version times 100 plus
`composeRevision`, the count of changes to how `Title` writes a card (the alias
file included). Either moving matches every card of the game again.

**When a card is matched again.** A card is pending as an auction row is
(`matchrun.PendingCondition`): it has no verdict, or a verdict made under an
older version, or from an older datastore, or before the card's `changed_at`.
`changed_at` is the database's clock, stamped by the graders job when it
writes a change to one of the words the title is written from; the read that
finds the pending cards and the save of their verdicts use the database's
clock too (`statement_timestamp()`), never Go's, so the two stamps compare.
A write that began before a read and commits after it keeps an earlier
`changed_at` and is not caught; that window is one write's duration, as for
auctions.

**No verdict is removed.** Cards are never deleted, and a card whose game
changes keeps its old verdict until a run of its new game replaces it. A
reader joins each verdict to its card (`gradercardmodel.grader = source` and
`card_ref = item_id`) and filters on the card's game, never taking the
verdict's version family as the game.

**The command.** `gradermatch match -game G -datastore PATH [-all] [-dry-run]
[-batch N]` loads the datastore (`datastore.ReadDated`, then `slabtitle.New`)
and runs `gradermatch.Run`, printing the run's log with the prefix
`[GRADERMATCH] `. `-all` reads every card of the game; `-dry-run` matches and
counts without saving; `-batch` (default 1000) is the cards read, matched and
saved at a time. An interrupt or SIGTERM stops the run between batches.
`gradermatch report -game G` prints the game's verdicts by grader, status and
reason (a card with no verdict of the game's family made since it last
changed counts as "not matched yet") and the set names that most often end
without a card, the worklist for `set_names.json`. The connection string is
read from `AUCTION_DSN` and replaced by `<dsn>` in anything printed. Exit
codes: 0, 1 on a failure, 2 on a usage error. Where `gradercardmodel` does
not exist (PostgreSQL SQLSTATE 42P01, the relation read from the error's
message, as the error carries no table name), `match` and `report` print
`the graders' tables are not there yet` and exit 0: the runner may get the
binary before the newspaper's graders job has created the tables. A missing
`gradercardmatchmodel` or any other missing table is a failure (exit 1), so a
dropped or misnamed table is not silent. The database role needs `SELECT` on
`gradercardmodel`, and `SELECT`, `INSERT` and `UPDATE` on
`gradercardmatchmodel`.

**Tests.** `gradermatch`'s tests pin the title, the version and the real
statements against a recording `database/sql` driver; `TestGolden` places the
cards of `testdata/<game>_golden.tsv` under the game's datastore (each game
with a title matcher has one; a game whose table is absent is skipped), the
table's own cards telling the sets in which CGC names a finish; a row may hold
a thirteenth column, the verdict's method, which then holds too. The CI job of
each game that has a title matcher runs `./gradermatch/...`, so the golden
runs under that game's datastore (§2.7); the Gundam job, which runs
`cmd/auctionmatch`, runs `./cmd/gradermatch/...` too.

---

## 3. Scraper packages

Idealized shape: `NewScraper(b, creds...)`, a `*matcher.Backend` first, always,
returning a struct that holds `b` alongside unexported fields that its
`register.go` sets from `mtgban.Options` (`logCallback`, `maxConcurrency`,
optional `partner`/`affiliate`), `disableRetail`/ `disableBuylist` set through
`SetConfig` where the store can run one half alone (bazaarofmagic, cardrush,
coolstuffinc, enndal, facetofacegames, gamenerdz, games401, hareruya, manaleak,
mtgseattle and strikezone; every other two-sided scraper runs both), and
`inventory`/`buylist` + `inventoryDate`/`buylistDate`. A package that fans out
does it via `mtgban.WorkerPool`; a store read in one request (cardkingdom,
manapool, mintcard, merlion, arcanafrisia, facetofacegames' export) or paced one
page at a time (wisdomguild, enndal, mtgseattle) does not. Every client comes
from `mtgban.NewHTTPClient` except Card Kingdom's storefront clients, which use
cloudscraper. shopify and enndal's buylist walk a shop's Storefront API through
`internal/storefront`. A store that needs another backoff, retry rule, timeout or
proxy names it in the options it passes there. `Options.ProxyPool` reads the
pool's URL from `OXYLAB_PROXY_POOL` for mtgseattle and enndal's buylist; unset,
both go out directly. A `preprocess.go` translates store naming into `InputCard`
and `b.Match()`, skipping `ErrUnsupported`, logging `AliasingError`s; results
inserted via the `Add*` family. Every scraper has a tagged `printf` helper
(`x.logCallback("[TAG] "+format, a...)`). File convention: `<store>.go` /
`api.go` / `preprocess.go` / optional `sealed.go` (a *separate* scraper struct
with its own `SealedMode` `Info`, holding the same `b`). Deviations: strikezone,
miniaturemarket and toamagic have no `api.go`, and
cardmarket and cardkingdom take their clients from `go-cardmarket` and
`go-cardkingdom`; manaleak, wisdomguild, vegassingles, merlion,
arcanafrisia, cardsphere, miniaturemarket, manapool and sealedev have no
`preprocess.go`; miniaturemarket keeps its sealed scraper in
`miniaturemarket.go`; the largest packages add one file per game (cardmarket,
coolstuffinc, cardtrader).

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

**Partial loads.** Each scraper chooses what a lost page means. tcgplayer
(`loadPages`), coolstuffinc (`walkCount`), starcitygames (the sell list),
cardgamecorner, manaleak, shopify, miniaturemarket, abugames, vegassingles,
cardrush, tokyomtg, games401's retail, bazaarofmagic's Lorcana singles and the sealed
scrapers of bazaarofmagic and gamenerdz count failures and fail the run;
cardtrader, cardmarket's `Index` and `Sealed`, Card Kingdom's graded scraper,
hareruya, strikezone, mtgseattle, enndal's retail, gamenerdz's singles,
games401's buylist, bazaarofmagic's Magic singles and toamagic
log and publish what they read, and those bantool runs,
`Index` apart, close with how much they lost ("Lost 3 of 120 expansions").
bazaarofmagic counts a Magic set short of the total its listing states as lost,
and cardtrader an expansion whose blueprints fail, on a line of its own.
cardmarket's `Market` aborts after a run of consecutive failed requests. No
scraper recovers a panic: a nil dereference fails the run, and the last dump
stands.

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
aliasing error into `ErrUnsupported`, facetofacegames counts its own
`errNoID`/`errNotHeld` sentinels in one closing line, and the id-only
scrapers log every `MatchID` error. `PriceRatio` is usually computed by reading back
`inventory[cardId]` before inserting the buylist row (facetofacegames reads
the row's own sell price, manaleak a `listedNM` map, and arcanafrisia,
cardrush, enndal, merlion and vegassingles set none). Two scrapers delete a card's buylist entries: gamenerdz'
`dropUnbought` a card with no NM offer, and hareruya the entries of a
duplicate listing once the card's own listing turns up.

### API-based

| Package | Service & auth | Notes |
|---|---|---|
| `tcgplayer` | OAuth via `go-tcgplayer` + cookie-authed marketplace APIs | The table-driven market, index and sealed scrapers every game prices through (see below), plus the SYP-list scraper (Magic, Pokemon, `QuantityPriority`; NM, or LP for a card listed in no NM); TCG Direct modeled as a Vendor with net-after-fees pricing. The per-seller scraper and the cookie, cart and seller clients are exported for tools and are not registered; `preprocess.go` is on no scrape path, only `cmd/tcgid4scryfall` calls it |
| `cardmarket` | `Index` takes no credentials; `Market` and `Sealed` use OAuth 1.0 HMAC-SHA1 (gentle retry) | `Index` is a **Market** (`MarketNames → MKM Low/Trend`, `MetadataOnly`, `Family="MKM"`); `Market` prices live listings as `Cardmarket`/`Cardmarket Powersellers`/`Cardmarket UK` (`MKM`/`MKMPS`/`MKMUK`), strictly one request at a time and pre-filtered by the site's price snapshot (`BAN_API_KEY`); `Sealed` prices sealed product; `Index` and `Market` share the `resolver` and need the id catalog (`CARDMARKET_CATALOG_PATH`) and, per `BridgeUseOf`, the CardTrader bridge; EUR→USD; every game, each built from an `matcher.Game` and mapped to Cardmarket's id inside the package |
| `cardtrader` | Bearer token | `Market` (**Market**, seller tiers, each with a graded twin (`CTGraded`, `CT0Graded`, `CT1DRGraded`) whose slabs are read from the listing's description, `Family="CT"`, `CountryFlag="EU"`); every game, each built from a `matcher.Game` and mapped to Card Trader's id inside the package; `Sealed` mirror for all of them; bulk upload + cart APIs |
| `cardkingdom` | Public pricelist via `go-cardkingdom`; the storefront through cloudscraper for slabs | Buylist at every condition from its published grade schedule, with price ratios; `CreditMultiplier 1.3`; out-of-stock listings kept for their link, with the `Card Kingdom (last known)` (`CKBLLast`) sub-vendor; singles + `sealed.go` + `graded.go` (slabs, as `CKGraded`, read page by page from the storefront) are separate scrapers |
| `magicstronghold` | The shop's public JSON API, one request a set, a set a second | Canadian; Magic, Pokemon, One Piece, Lorcana, Riftbound and Flesh and Blood singles, retail and buylist (CAD); matched by the Scryfall id (Magic) or TCGplayer product id (the rest) in the picture's name and the finish, by name where the picture is the shop's own; bulk is left off the buylist, whose lower grades follow its published shares. `magicstronghold_sealed` prices sealed product by name, of Yu-Gi-Oh and Gundam too but not of Riftbound, and what the shop pays for it; see [magicstronghold/README.md](magicstronghold/README.md) |
| `manapool` | Public JSON API | Scrapers `Manapool` (aggregate, `MatchID` by Scryfall id, `NoQuantityInventory`), `Graded` (slabs, as `MPGraded`, from the list of unique singles, whose grader and grade are fields of their own), `Index` (`MetadataOnly`) and `Sealed` |
| `merlion` | Public buylist CSV | Riftbound buylist-only; matches by the TCGplayer id in each product link, and reads the finish out of the condition column |
| `arcanafrisia` | Public buylist endpoint | Buylist-only EU vendor, shorthand `AF`; matches by Scryfall id and maps the store's NM/EX/GD/PL grades onto NM/SP/MP/HP |
| `atomicempire` | HTML card list | US shop, retail and buylist, shorthand `AE`; the buylist is for sales at its counter only; reads the artist off a card's own page where the title leaves a choice, and refuses the listings that still share a printing. `atomicempire_sealed` prices the sealed product of Magic and Lorcana it ships, by name, retail alone (`NoQuantityInventory`); see [atomicempire/README.md](atomicempire/README.md) |
| `cardrush` | Public buylist page, its rows read from the page's Next.js data; the storefront's in-stock product list | Japanese store, shorthand `CR`, Magic alone (JPY); no identifiers, so each row and listing is read from its set and the treatment notes ahead of the name, and only English copies and printings made only in Japanese are priced. NM- and EX+ count as NM on both halves; slabs and sealed are skipped |
| `crystalcommerce` | The in-stock search of each shop's storefront, 250 products a page, one page at a time | One scraper per row of its store table, `capefeargames` and 21 more; retail English singles of Magic and the games its row names, with real quantities, and the buylist of the games in its `buys`; matches by name, number and set, then by wording. Most have a `_sealed` scraper too, and `terracrux` and `nextridge` only that, by the store's own id first, then by name; see [crystalcommerce/README.md](crystalcommerce/README.md) |
| `enndal` | The store's in-stock product list, walked edition by edition; its Shopify buylist, walked through the Storefront API | Japanese store, shorthand `ENN`, Magic alone (JPY), buylist paid 20% more in store credit; each product code names its set, number, language and finish (`ECL-MW-0004-EN-NM-normal`), so a card is found by set and number first and by name and set only where the code's number is the store's own. English copies, and other languages only where the printing was made in them; MT and NM are NM, EX SP, VG MP, PR HP, and the buylist's MT row is not bought |
| `gamenerdz` | StorePass search feed, retail and buylist, through `internal/storepass` | Magic, Lorcana, One Piece and Pokemon; `CreditMultiplier 1.25`; reads a product by the TCGplayer id on its retail record first, then by wording (see its README). `gamenerdz_sealed` covers the same games: retail off the store's own page of each id the datastore holds, the buylist from the feed's `Sealed` line, by id first |
| `games401` | Tokenless Shopify Storefront API for retail; its own buylist site (`site-data`, `/api/filters`, `/api/cards`) | Canadian store, shorthand `401` (CAD); `CreditMultiplier 1.3`, `NoQuantityInventory`; places rows by the `TCG_<id>` tag, and borrows only `internal/storepass`'s wording helpers; see its README |
| `starcitygames` | `SCG_API_KEY`: a JSON catalog export for retail, the Meilisearch sell-your-cards index for the buylist | Magic, Lorcana, Riftbound and Flesh and Blood (`scgGames`); every buylist grade by its own status, HP filed at MP too since SCG grades none, and at PL where SCG makes no PL bid; serialized detection; sealed; `CreditMultiplier 1.3` on singles; see its README |
| `facetofacegames` | Partner API key (`F2F_KEY`), one daily NDJSON export per game | Canadian store, shorthand `F2F`, retail and buylist from one row each (CAD, retail only where `qty` has copies in stock, `CreditMultiplier 1.3`; a Played copy on sale is listed at SP, a foil's at MP; the buylist files a Played offer at SP and MP, a foil's at MP alone, and is floored as `abugames`' is); singles for Magic, Pokemon, Lorcana, Riftbound and Yu-Gi-Oh, sealed for those and One Piece. Magic matches by Scryfall id, with the TCGplayer id deciding where the two land on different cards (token sheets); the rest by TCGplayer id and finish, a Pokemon row only where its title writes the number of the printing the id names. Links append the partner id as `?dt_id=<id>` to the row's product page |
| `shopify` | Tokenless Shopify Storefront API, a page a second | One scraper per row of its store table: `astralgames`, `axionnow`, `cardmonstergames`, `fusiongaming`, `gametheory`, `gamezilla`, `hairyt`, `hobbiesville`, `kingdomtitans`, `pokemonplug`, `smokeandmirrors`, `spankys`, `stompinggrounds`, `totalcards`, `trolltrader`, `unioncounty` and `wizardtower`; retail alone but for `hobbiesville`, whose StorePass buylist is read through `internal/storepass`, for Magic and the games its row names, in each price's own currency (`NoQuantityInventory`); matches by set code and collector number, then by wording, and Kingdom of the Titans by TCGplayer id. All but `cardmonstergames` and `gametheory` have a `_sealed` scraper too, as do `collectorstore`, `paladincards` and `thegamecapital`, which have no other row here, by the store's own id first, then by name; see [shopify/README.md](shopify/README.md) |
| `ideal808` | The shop's own HTML product pages, 144 listings each, on one host for retail and one for the buylist, a page a second | Magic, Pokemon, Yu-Gi-Oh, One Piece, Lorcana, Riftbound, Flesh and Blood and Gundam singles, retail and buylist (USD); matched by the TCGplayer product id in the picture's name and the finish; the buylist's lower grades follow its published shares. `ideal808_sealed` prices the sealed product of all but Flesh and Blood by the same id, retail alone; see [ideal808/README.md](ideal808/README.md) |
| `bigcommerce` | The storefront GraphQL API of the shops on BigCommerce, with the token their home page hands every visitor; one category walked per game, a page a second | One table row per shop, so far the UK's Magic Madhouse, shorthand `MMADHOUSE` (GBP): Magic, Pokemon, Yu-Gi-Oh and Lorcana singles, retail alone; the product code gives Magic and Lorcana numbers, the title the others'. `magicmadhouse_sealed` prices its sealed product, of those games and of One Piece, Riftbound and Gundam, by the store's own id first, then by name; see [bigcommerce/README.md](bigcommerce/README.md) |
| `cardsphere` | `CARDSPHERE_AUTH`, the value of the site's `cardsphere-remember-5` login cookie (one page every 3s) | Magic buylist-only, from members' standing offers; matches by Cardsphere id, through the Scryfall ids of the site's public daily pricing file where the datastore lacks one; an expired cookie fails the run; `BuyPrice ×0.87` fee **and** `CreditMultiplier 1.1` |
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
One Piece, Pokemon and Yu-Gi-Oh), `cardgamecorner_sealed` (English
listings alone, by the store's own id, then the Cardmarket id its image is
named after, then by name, refused unless the product accounts for every
word),
`abugames` (Solr, MINT-aware grading, each buylist grade a floor, so every
grade is filed at the best offer at it or below, the one PLD skips included,
`InfoForScraper`, graded slabs as `ABUGraded`), `mtgseattle`
(the storefront's JSON, matched by TCGplayer product id; the buylist is asked
for a set at a time, since the site times out on the whole of it, at
one request a second, since it refuses a faster client for a minute; through
the pool, a 403 is tried again from another address; `CreditMultiplier 1.2`), `mintcard` (rides TCG SKUs and
requires the TCGplayer catalog, `CreditMultiplier 1.1`), `vegassingles` (buylist alone, read from
Hippolink by TCGplayer product id), `manaleak` (GBP), `tokyomtg` (Japanese, priced in USD, shorthand `TM`, English Magic retail
alone, the copies sold by photo as `TMScans`; no collector numbers, so a name with several printings is placed by its
listing id; see [tokyomtg/README.md](tokyomtg/README.md)), `miniaturemarket` (sealed-only, `MM_PARTNER`),
`bazaarofmagic` (EUR, Dutch, Magic and Lorcana, the buylist Magic alone
and listed in store credit, so a price is divided by the `CreditMultiplier 1.3`
before it is published as cash; every set walked under the 2,880 rows each listing
stops at),
`bazaarofmagic_sealed` (EUR, Dutch, every game but Yu-Gi-Oh,
by the store's own id first, then by name),
`strikezone` (category pages, Magic, Lorcana, Pokemon and Flesh and Blood, no
identifiers), `wisdomguild` (JPY, Magic retail alone: the cheapest in-line
offer per printing and grade across Japanese shops, one page every 5s, on a
self-hosted runner; it crawls only cards over a $1 TCG Low, read from the
site's API with `BAN_API_KEY`), and the unregistered `toamagic`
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

For new work, copy `starcitygames` (API) or `strikezone` (HTML).

---

## 4. Tooling - `cmd/` and CI

Committed tools: **bantool** (the production orchestrator), **auctionmatch**
(auction verdicts, §2.8), **ebaymatch** (eBay verdicts, §2.9), **gradermatch**
(graders' cards, §2.10), **boosterGen**, **boosterList**, **manapoolOrders**,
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
  `github.com/mtgban/simplecloud` to local/B2/GCS/S3; optional HMAC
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
  mintcard, and the SYP catalog. In every game bantool also reads
  the sealed ids file (`SEALED_IDS_PATH`, published at
  `b2://mtgban-datastore/<game>/sealed/sealed-ids.json.xz`) through
  `openPath` with the datastore B2 keys, `.xz` supported, for the store
  products to ignore (`WithIgnoredSealedIDs`), and for Magic has
  `matcher.Open` fill the sealed products' missing ids from it
  (`WithSealedIDs`, gaps only, never changing an id the datastore holds).
  Unset means neither; a file that cannot be read exits 1 for Magic, and is
  logged and passed over for any other game.
  `MAX_CONCURRENCY` and `AFFILIATE` reach
  every scraper. Output credentials are the dumps bucket's B2 pair (or
  `AWS_*` for S3), and the datastore's pair falls back to it;
  `.github/workflows/README.md` ("The B2 keys") gives their names.
  An `http(s)` datastore path goes through bantool's own read-only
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
  listings and products, or under `-kind sealed` of its sealed listings,
  `report` prints their counts, the share of listings with an effective match
  and the titles that most often end without a card, or under `-kind sealed`
  the sealed counts (§2.9).
- **gradermatch** - `match` writes the verdicts of one game's stored
  graders' cards, `report` prints their counts and the set names that most
  often end without a card; both exit 0 when `gradercardmodel` is not there
  yet (§2.10).
- **manapoolOrders** - Mana Pool buyer-order CSV dumps.
- **boosterGen / boosterList** - boosterGen draws boosters itself from
  `set.Booster` with weightedrand, not through `matcher/sealed`; boosterList
  prints, per sealed product, the cards of one opening, its packs drawn at
  random through `sealed.BoosterPicks` and every configuration of a variable
  product listed. Both, and tcgid4scryfall, read a local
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
a signed `https://<game>.mtgban.com/api/load/<store>` URL so the server reloads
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
cloudscraper (Card Kingdom's storefront), godotenv, plus the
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
`CreditMultiplier`, `CountryFlag`, `DomesticOnly`, `Family`, `Game`). A sealed
scraper must also publish the store's ids and match by them (§2.6; the
checklist is in `AGENTS.md`). The hard part is always preprocessing - which is
why matcher's typed errors, variant tables, and per-set callbacks exist.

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
  `ReadVendorFromJSON` per `<game>/<store>/<kind>/<shorthand>.json.xz` of the
  dumps bucket, fetched through a `WorkerPool`.
- **Publish the loaded stores as one snapshot** - the site's `prices` value
  holds the sellers, the vendors and every index over them. A load builds the
  next one whole and swaps it in, and nothing in a published one changes, so a
  page reads sides and indexes of the same load. The datastore and what is
  derived from it are swapped the same way.
- **Keep bids apart from asks** - the snapshot splits the `AuctionMode` sellers
  from the stores, and whatever compares prices walks the stores only
  (ADR-0007).
- **Build a store from records** - `mtgban.NewSellerFromInventory` /
  `NewVendorFromBuylist` when you already hold an `InventoryRecord` /
  `BuylistRecord`.
- **Match user input → UUID, handle aliasing** - `b.Match(&InputCard)` on the
  backend that holds the game, with `errors.As(err, &AliasingError)` →
  `Probe()` to pick the newest printing (the upload flow);
  `b.MatchID(scryfallID, foil, etched)` for the external-id fast path.
- **Search dispatcher** - switch over `SearchEquals`/`SearchContains`/
  `SearchHasPrefix`/`SearchRegexp`/`SearchSealedEquals`/
  `SearchSealedContains`, falling back to `Match` except in a search of sealed
  product.
- **Arbitrage pipeline** - construct one `mtgban.ArbitOpts`, tune it with
  `CustomCardFilter(co *matcher.CardObject)` and
  `CustomPriceFilter(cardId, mtgban.InventoryEntry)` closures, then dispatch
  `mtgban.Arbit`/`mtgban.Mismatch` by direction over the loaded sellers and
  vendors; sort the `[]ArbitEntry`. Apply `CreditMultiplier` yourself
  if you want store-credit pricing - `Arbit` does not.
- **Price reducer** - range the snapshot's vendors, or its stores, filter by
  `SealedMode`/shorthand, fold each `Buylist()` or `Inventory()` into a price
  map (`getVendorPrices`, `getSellerPrices`).
- **Sealed introspection** - `GetSealedUUIDs` and `matcher/sealed`'s
  `ProductDecklist`/`ProductCounts`/`ProductPicks`/`IsRandom`/`HasDecklist`:
  the website shows the booster and deck flags and the odds, and leaves working
  out the contents to the matcher. It does not call `BoosterPicks` directly;
  `cmd/boosterList` is the example for that.
- **CSV export**: `mtgban.WriteBuylistToCSV(b, records, creditMultiplier, w)`
  straight to an HTTP writer.
- **Plumbing the site reuses** - `NewHTTPClient` and its `WithHTTP*`
  options, `WorkerPool`, `GetExchangeRates`, `ParseCondition`, the slab
  helpers (`SlabLabel`, the graders) and `Profitability`/
  `ProfitabilityQuantityWeight` for scoring rows of its own.
- **Rarities and colours of the game served** - the search reads `r:` words
  through `RarityName`, a single letter as each of `b.Rarities` it begins,
  and ranks `r>`/`r<` by `b.RarityRank`; the palette lists `b.Rarities` and
  `b.Colors` rather than a list written for Magic (§2.1).
- **eBay listings** - the site reads the verdicts `cmd/ebaymatch` stored and
  asks `ebaymatch.Effective` which card each listing is shown under (§2.9).
