# sealedev

Prices sealed product by what opening it is worth, rather than by reading a
storefront. There is no site behind this scraper: it asks `matcher` what a
product can contain and with what probability, prices those contents against
the MTGBAN price API, and publishes the total. Registered as `sealed_ev`, for
Magic alone - `banAPIURL` hardcodes `www.mtgban.com`, which serves Magic's
prices and nothing else, and `register.go` names `matcher.GameMagic` as the
only game it answers for.

It needs `BAN_API_KEY` (`SecretBanKey`), and nothing else. One API call
fetches the whole price snapshot; everything after that is arithmetic.

## Entries and shapes

`evParameters` is the whole configuration surface. Each entry names a price
source and how to reduce a product's openings to one number, and each becomes
its own sub-seller:

| Name | Shorthand | Source | Shape |
| --- | --- | --- | --- |
| Singles Buylist (est.) | `SS` | `CK`, `SCG` | buylist |
| TCG Low EV / Sim | `TCGLowEV` / `TCGLowSim` | `TCGItemLow` | retail |
| TCG Direct (net) EV / Sim | `TCGDirectNetEV` / `TCGDirectNetSim` | `TCGDirectNet` | retail, priced off the buylist side |
| CT Zero EV / Sim | `CTZeroEV` / `CTZeroSim` | `CT0` | retail |
| Mana Pool EV / Sim | `MPEV` / `MPSim` | `MP` | retail |
| Cardmarket EV / Sim | `MKMEV` / `MKMSim` | `MKM` | retail |
| TCG Direct SYP (net) EV | `TCGDirectSYPNetEV` | `TCGDirectSYPNet` | retail, priced off the buylist side |

`FoundInBuylist` says which side of the snapshot a source is read from;
`TargetsBuylist` says which side the result is published to. Only
`Singles Buylist (est.)` sets the second, which is why `MarketNames` returns
every entry but that one, and why `InfoForScraper` marks every one of those
`MetadataOnly` - they are derived numbers, not an offer anyone can take.

**EV and Sim are two answers to the same question, not two sources.** An EV
entry sums every possible card weighted by its probability: one deterministic
number, the mean of infinitely many openings. A Sim entry opens the product
`repetitions` times (5,000 by default) through
`sealed.ProductPicks` and takes the median, which is what a person
opening one box is more likely to actually see. The gap between them is the
skew, and it is large for anything with a chase card. Sim entries also carry
`stdDev` and `iqr` in `ExtraValues`; EV entries carry neither, having no
distribution to describe.

A product whose contents are fixed - `sealed.IsRandom` says so -
skips the Monte Carlo entirely and copies the deterministic value, because
simulating a deck that always contains the same cards 5,000 times answers the
same number 5,000 times.

A product made of whole sealed products, and of fixed cards and decks beside
them - a case of boxes, a box of boosters, a fat pack's boosters and lands, a
Festival in a Box - is not opened card by card either. Each of its openings is
a base plus one opening of everything it holds, drawn from the openings already
simulated for those products, which `Load` keeps for every product held this
way; one draw is valued under every parameter. The base is the product's
expected value less the mean of those kept openings, so its openings average
to its expected value: it is what the fixed cards and decks are worth, plus
however far a finite sample of what it holds strays from that product's own
expected value. A deck that rolls foils is not fixed. A bonus skipped in a
drop is skipped in a bundle of drops too, since the rule reads its chance in
one copy, so the drop's openings value it the same way the bundle would.

## The price pass

`loadPrices` fetches the API's version 2 `all[/SET].json` once, reads it
into one price per card and store, and then makes one pass over the
catalog, and that pass does more than it looks like:

- **`readPrice` reads near mint, then lightly played**, from the finish the
  card is sold in. A card with no NM quote is priced from its SP one rather
  than dropped; an index price, which carries no condition, counts as NM.
  Each store's price in a condition is its best one there, the lowest
  retail or the highest buylist offer.
- **A price over `MaxSinglePrice` ($10,000) is discarded as broken**, except
  in LEA, LEB, 3ED, ARN and LEG, where five figures is a real price.
- **A price the adjustments below leave at nothing is dropped**, so a card
  CardTrader Zero's fee eats entirely counts as unpriced there rather than
  at its price before the fee.

Bulk is kept in the snapshot. **A card under `BulkThreshold` ($0.50) counts
for nothing in a product whose contents are drawn at random**, and at its
price in one whose contents are fixed, both decided per product in
`simulate` by `sealed.IsRandom`. The floor is what stops a booster's worth of
$0.03 commons from accumulating into a meaningful-looking EV. A deck holds
its commons for certain, so a product made of them, such as the two hundred
cards of a Foundations Beginner Box, is worth what they sell for. A random
product holding a fixed one, a bundle with a deck in it, floors the deck's
cards too: the rule is the product's, not the card's.

The floor is applied after every estimate and the same for every store on
purpose: the EV columns are meant to be compared to each other, and a source
with its own threshold would read as cheaper for a reason that has nothing to
do with its prices.

## Two of the sources are estimated, not read

This is the part most likely to surprise someone reading an EV number.

**TCG Direct (net)** is derived in `loadPrices`. Where the buylist carries no
Direct quote, it is estimated from TCG Market (falling back to TCG Low) put
through `tcgplayer.DirectPriceAfterFees`. Where it carries one that looks
wrong - `directNet/2 > tcgMarket`, i.e. Direct claims more than twice what
the card sells for - it is either capped at twice Low or dropped outright.
`TCGDirectSYPNet` is computed unconditionally from `TCGDirect`, or from
`TCGDirectHist` (the site's trailing average of recorded Direct prices, served
only for SYP cards with no live Direct price) where `TCGDirect` does not price
the card. `CT0` has its flat per-band fee (`getCT0fees`) subtracted in place.

**TCG Low** reads the lowest of these TCGplayer prices: the product `TCGLow`
the index scraper publishes, and the near mint and lightly played prices in
`TCGItemLow`, which `tcg_market` publishes per sku (the item price of the
lowest listing, without its shipping). A card with none of them counts
for nothing, as at every other store: TCGplayer's Market is a sales figure,
not a listing, and on a card nobody lists it is a few sales old.
`TCGItemLow` is kept off the site's pages by `api_only_stores`.

`TCGLow` already takes the cheaper of near mint and lightly played, so it
answers for almost every card. `TCGItemLow` counts where `TCGLow` is missing,
as on Japanese-only printings such as the Godzilla Lands, and where one of its
grades is cheaper still. It is not read near mint first, as other stores are:
a sku's lowest listing is picked with its shipping counted, so its item price
can sit well above what the card sells for, and a lone near mint listing on a
thin market can be priced at anything.

**Cardmarket** is the larger estimate, and `mkm.go` is entirely about it.
Cardmarket's market scraper only spends a live API call where one is worth
spending - a trend price over $7, or a wide enough spread, see
`cardmarket.marketCandidates` - so **most of the catalog has a published
guide price and no usable market price** (129,720 of the 151,466
Magic cards carrying a guide entry, measured 2026-09-22). A search page can
leave that blank. An EV cannot: a card with no price counts as zero, not as
unknown, and a booster is mostly cards that were never polled.

So the gap is filled from the guide's Low and Trend columns. Trend, scaled, is
the estimate; Low is a floor rather than half of an average. The scale is
fitted from the same snapshot being priced rather than written down, because
it differs per game and moves with the market. `mkm.go`'s own doc comment
carries the measured accuracy, the per-game breakdown, and the games the
estimate is not honest enough for.

The consequence worth internalising: **a Cardmarket EV can move between two
runs because the calibration moved, not because any price did.** The drift is
about 1% a day, which moves a priced catalog by 0.2%, and
`BenchmarkFitMKMCalibration` is where to read the fitted numbers off - nothing
in a run prints them.

## What never counts toward an EV

`skipFromEV` drops a card from the contents entirely:

- **Serialized** printings, which have no usable market price at all.
- **Cosmic foil** printings, same.
- **Secret Lair bonus cards** whose published distribution is not fixed:
  fewer than one copy, on average, in one copy of the product holding them.
  A fixed one counts. A bundle of ten drops whose bonus is 0.93 per drop
  skips it like each drop does.

These are dropped before pricing, so they cost nothing and contribute
nothing - the EV is the value of the openable rest.

Whole products are skipped earlier, in `Load`:

- Products of subtype `land_station`.
- Products with `Japanese` in the name that open to a card in another
  language, as War of the Spark's do.

## Running it

`WithTargetProduct` narrows to a single product by name or UUID;
`opts.TargetEdition` narrows to one set, and does double duty - it also
narrows the price fetch to `all/<SETCODE>.json`, which is the difference
between one small request and the whole catalog. Both are the way to iterate
on this without a multi-minute run.

`maxConcurrency` is the width of the simulation, not of any
network work - there is only ever one request. `repetitions` is settable in
tests to make a run that cannot finish, or to make one finish instantly.

Retail entries link to TCGplayer where the product carries a
`tcgplayerProductId`, with the Direct flag set for the TCG Direct (net)
entries only; the buylist entry links back to a `contents:` search on the
product's own name.

## Known gaps

- **Magic only, gated in two places.** `register.go` files this under
  `[]matcher.Game{matcher.GameMagic}`, and `lookup(game, name)` is how a
  scraper is found, so nothing can build a `sealed_ev` for another game in
  the first place; `banAPIURL` then hardcodes `www.mtgban.com`, which serves
  Magic's prices alone - each game's are published on its own subdomain, the
  way `cardmarket`'s `banAPIURL` spells them. Another game needs both
  changed, the registration before the URL. `mkm.go`'s calibration is
  already per-game and would follow on its own; the accuracy notes there say
  which games would survive the move.
- **`maxStorePrice` takes the highest price across a source's stores**, which
  matters only for `Singles Buylist (est.)` - the one entry naming more than
  one store (`CK`, `SCG`). Every other source names exactly one, so the max
  is over a single value.
- **An EV is only as good as the contents data.** `sealed.ProductCounts`
  returning nothing is reported per product and the product is skipped; a
  product whose contents are *wrong* is not detectable here at all, and shows
  up as an EV that looks fine.
- **The estimated sources are not marked as estimated** in the published
  entry. A consumer cannot tell a read Cardmarket price from a fitted one.
