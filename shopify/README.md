# Shopify stores

Card shops selling on Shopify, each a row of the table in `stores.go`: retail
singles in English, of Magic and of the other games a shop stocks, converted
to dollars from the currency each price carries. A shop that spells its stock
like one already here needs that row and one per game in
`internal/workflowgen/targets.go`.

A row holds a product search per game. Astral lists five Pokemon cards and
Kingdom of the Titans seven Riftbound ones with no set or number, so neither
game is run.

## Retail

The Storefront API (`/api/2025-01/graphql.json`), which answers without a
token, 250 products a page and a page a second. A query serves 25,000 products
at most, so a longer walk starts again from the creation time it reached. The
API tells whether a variant is available but not how many there are
(`NoQuantityInventory`). A query refused in an answer of status 200, such as
`Throttled`, is asked again up to four times. A page that still fails fails
the run.

## Formats

| Reader | Shops | Spelling |
|---|---|---|
| `binderPOS` | Astral, Fusion, Game Theory, Gamezilla, Hairy Tarantula | `Name (Variation) [Edition]`, SKU `MH2-478-EN-NF-1`; Fusion's SKU holds no number |
| `hashSKU` | Spanky's | the same titles, SKU `MTG-ZEN-021-<hash>-1` |
| `cardCompanion` | Axion Now, Union County | `Forest (325) - PIP`, SKU `cc-pip-forest-325-nm-nf`, variants `Foil / Near Mint` |
| `codeTitle` | Smoke and Mirrors | `Name (Variation) (115) (MB2)` |
| `dashTitle` | Total Cards | `Magic the Gathering - Edition - Name - 5/88` |
| `pairTitle` | Kingdom of the Titans | `Name (Variation) [RVR - 361]`, handle closing with TCGplayer's id |
| `parenTitle` | Wizard's Tower | `Name (EOE) - Foil`, a number on lands and variants alone |

The other games have readers of their own in `games.go`, each spelled as that
shop's Magic is: `bracketGame`, `companionGame`, `codeGame`, `dashGame`,
`pairGame` and `parenGame`.

Grades follow `mtgban.ParseCondition`. Card Companion's scale is Troll
Trader's: Excellent is SP, Good and Light Played MP, Played HP. Gamezilla
names a branch after the grade, `LP+ Moncton`. Total Cards follows Cardmarket:
EX is SP, GD is MP, LP and PL are HP. Most of its listings name no grade at
all and are taken for NM.

## Matching

A listing is looked up by set code and number. The shops give one number to
printings the datastore letters apart, so the wording picks among them:

- prerelease (`96s`), promo pack (`210p`) and other promos;
- the plain lands (`251a`) of a set with full art ones;
- foils numbered with a `★`.

Mystery Booster and List cards go by the set they reprint. Art printed
in Japanese alone (`184★`, the Mystical Archive's) lands on its own printing;
any other foreign copy is left out. Two-sided tokens
go to the pair of their faces, and one the datastore does not pair is skipped. Old sets
without numbers, and numbers the datastore does not hold, are matched by
wording, and the answer is refused where its number, promo or treatment
contradicts the listing.

Listings that fit several printings are refused and logged, never guessed:
the arts of Unstable, the lights of Unfinity, the colors of Murders at Karlov
Manor, and the arts of Alliances and Homelands whose wording the matcher does
not know.

A listing without a number is matched where the set holds one printing that
fits, or one regular printing and no wording. Copies described as signed are
left out.

A picture settles what the title leaves open: Smoke and Mirrors names its
pictures by TCGplayer's id and Wizard's Tower most by Scryfall's. Some are
another printing's, so the id counts only for a listing refused otherwise, and
where its name, set, number, treatment and finish are the title's.

### Other games

`matchGame` reads the title, asks the game's matcher, and refuses an answer
whose set, number, rarity or finish the listing contradicts.

- A name is tried as the datastore can spell it: with a bracket that belongs
  to it (`Geara Zulu (Guards Type)`), a dash for a comma, a Flesh and Blood
  pitch the title leaves out, half of a Riftbound champion's.
- `gameSets` translates the set codes of pokemontcg.io and others. A code it
  does not know is refused, for a reprint keeps the number of the card it
  reprints: Celebrations' Garchomp is not Supreme Victors'.
- A Pokemon card worded with a stamp, a store or an event (`League Promo`,
  `EB Games Exclusive`, `Cosmos Holo`) goes to the one printing that carries
  it, whatever set files it, and is refused where none does. The matcher finds
  it (`shelvedStamp`).
- Yu-Gi-Oh!'s anniversary and dated reprints have sets of their own at the
  first print's numbers, told by the title. The matcher reads it
  (`tierByReprint`).
- A listing naming no print run is skipped where the card is sold in two, and
  one naming no rarity refused where the number holds several.
- Japanese and Chinese sets, inserts and `DON!!` cards without an id are left
  out.
