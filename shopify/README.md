# Shopify stores

Card shops selling on Shopify, each a row of the table in `stores.go`: retail
singles and sealed product in English, of Magic and of the other games a shop stocks, converted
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
(`NoQuantityInventory`). It is asked as a buyer from the shop's own country:
asked from none, Hobbiesville's counts copies its site shows as sold out. A
query refused in an answer of status 200, such as
`Throttled`, is asked again up to four times. A page that still fails fails
the run.

A shop's `/meta.json` lists where it ships in `ships_to_countries`, `*` being
the rest of the world. One listing only its own country is marked
`domesticOnly` in its row. Stomping Grounds' singles shop is such a one; the
shop its sealed product sells on ships abroad.

## Buylists

Hobbiesville's is the only one read, by `buyer` in `buylist.go`. StorePass
serves it at `buylist.hobbiesville.com`, the platform Game Nerdz buys through,
and `internal/storepass` reads both. Its products carry the shop's own titles,
tags and SKUs, so the `skuTitle` and `skuGame` readers place an offer as they
place a listing. An offer is priced for StorePass's
`selectedFinish`, which decides where the title names no finish; an offer whose
title names another, or a Magic one with no finish, is skipped. Offers are in
CAD per grade, with no limit on copies stated.
StorePass allows 300 points a minute, a page costing five, so the client asks
for one a second; Magic's crawl takes over an hour. One ending more than 2%
short of the feed's own count fails, for an empty page ends it early.

The others are not. Wizard's Tower has its buylist on a WooCommerce site of its own,
whose public product API gives the price and the stock of what it sells, not
what it buys. What it pays and how many it takes are on the category pages
alone, 16 cards each and thousands of pages, and are no fixed share of the
selling price.

Astral, Game Theory, Gamezilla and Hairy Tarantula have theirs behind a login;
Troll Trader and Union County on a service whose robots.txt closes it; Kingdom of
the Titans on a service that refuses scrapers; Spanky's on StorePass too, unread;
Fusion's was down when last looked at; and Smoke and Mirrors pays a fixed share of
TCGplayer's lowest price.

Troll Trader's buylist is a Card Companion app, `/tools/cc_buylist/buylist/search`,
that has no listing: a search returns at most 24 cards, so covering every set
takes about 15,000 of them, near nine hours one at a time. It is not scraped.

## Formats

| Reader | Shops | Spelling |
|---|---|---|
| `binderPOS` | Astral, Fusion, Game Theory, Gamezilla, Hairy Tarantula, Pokemon Plug | `Name (Variation) [Edition]`, SKU `MH2-478-EN-NF-1`; Fusion's SKU holds no number |
| `hashSKU` | Spanky's | the same titles, SKU `MTG-ZEN-021-<hash>-1` |
| `cardCompanion` | Axion Now, Troll Trader, Union County | `Forest (325) - PIP`, SKU `cc-pip-forest-325-nm-nf`, variants `Foil / Near Mint` |
| `codeTitle` | Smoke and Mirrors | `Name (Variation) (115) (MB2)` |
| `dashTitle` | Total Cards | `Magic the Gathering - Edition - Name - 5/88` |
| `pairTitle` | Kingdom of the Titans | `Name (Variation) [RVR - 361]`, handle closing with TCGplayer's id |
| `gradeTitle` | Card Monster Games | `Name (Variation) - Magic 2012 (M12) - Near Mint Foil`, no set code and rarely a number; the SKU is TCGplayer's |
| `parenTitle` | Wizard's Tower | `Name (EOE) - Foil`, a number on lands and variants alone |
| `skuTitle` | Hobbiesville | `Name (Variation) (CLB-591): (Extended Art) Foil`, SKU `MTG-CLB-591-F-272650-1`, holding TCGplayer's id |
| `vendorTitle` | Stomping Grounds | `Name (Variation) (FIC-454) - Commander: FINAL FANTASY Foil`, closing with the vendor, SKU `MTG-FIC-454-F-<hash>-1`; older stock is spelled as `binderPOS` |

The other games have readers of their own in `games.go`, each spelled as that
shop's Magic is: `bracketGame`, `companionGame`, `codeGame`, `dashGame`,
`pairGame`, `parenGame`, `skuGame` and `vendorGame`.

Total Cards leaves much unsaid: Battle Pack 3 words its shatterfoils alone, as
`(Foil)`, and a Flesh and Blood token goes by one of its two faces, taken where
a single product has that face under that number and skipped otherwise. Three
Yu-Gi-Oh! decks reprinted under their own numbers (`dashReprinted`) are skipped,
for no title says which print it is. So are the art cards, stickers and energy
bundles it files among the singles (`dashNoCardRE`).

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

Card Companion numbers its cards as MTGJSON does, so the number is looked up as
it stands first (`lookupExact`), in the set and then among its tokens, which
these shops file under the set's own code: `Temmet, Vizier of Naktamun (12)` is
the token and `(207)` the card. The number closing the SKU is tried after the
title's, which can name only the art or be wrong. A number neither holds is
refused, but for playtest cards, which MTGJSON renumbers.

Mystery Booster and List cards go by the set they reprint. A Japanese copy is
matched and kept where the printing it lands on is itself Japanese, the art
printed in that language alone (`184★`, the Mystical Archive's); any other
foreign copy is left out. Two-sided tokens
go to the pair of their faces, and one the datastore does not pair is skipped. Old sets
without numbers, and numbers the datastore does not hold, are matched by
wording, and the answer is refused where its number, promo or treatment
contradicts the listing.

Listings that fit several printings are refused and logged, never guessed:
the arts of Unstable, the lights of Unfinity, the colors of Murders at Karlov
Manor, and the arts of Alliances and Homelands whose wording the matcher does
not know.

A listing without a number is matched where the set holds one printing that
fits, or one regular printing and no wording. So can be one whose number the
set does not hold, where the shop numbers cards its own way. It is refused
where the shop's TCGplayer id is not that printing's, since the number can be
that of a card the datastore lacks. Copies described as signed are left out.

`trueSet` gives the set of a code or an edition a shop spells its own way,
from two tables: `shopSets` by code (`EOSG` and the other Special Guests are
`SPG`, `PHED` and `PLIST` the List, `PWP09` the DCI promos) and `shopEditions`
by name, read where the code is none of the datastore's.

A treatment the title words is checked against the printing: the frames, the
foils with a promo type of their own (Halo, Surge, Ripple, Fracture, Confetti),
a serialized copy, a thick Display Commander, filed in the deck's set or its
oversized one. A treated foil under the number of the card's other foil goes
to the one printing of the set that has the treatment.

A promo shelf (WPN, MagicFest, Standard Showdown, media and Pro Tour promos)
numbers its cards from 1 and can span several sets, so its number says
nothing. Such a listing lands on the one printing of the card in its finish in
the promo set its title names, and on no other set. A code the edition does
not name can be the shop's own for another set (`PSPL` is the Spider-Man
prerelease promos at Astral Games and the Spotlight Series in the datastore),
so it counts only where that printing is the prerelease the edition names and
has every treatment the title words.

A picture settles what the title leaves open. Kingdom of the Titans, Smoke and
Mirrors and part of the BinderPOS shops name pictures by TCGplayer's id,
Spanky's and Wizard's Tower by Scryfall's; Total Cards' digits are no id. Some
pictures are another printing's, so `picturedCard` counts only for a listing
refused otherwise, and where the name, the finish and any treatment are the
title's. The number and the set code do not have to be, for the shops mistype
them, count a promo shelf their own way and leave the art of an old set out.
For the other games the picture's id is tried after the title too, where the
name and the number agree.

Spanky's titles a serialized copy `[493/500] (Serial Numbered)` and a
photographed one `(LP #2) [...] [PICS]`, graded in the title.

Art cards, minigames and blank World Championship cards are skipped without a
line. Left refused on purpose: a foil of a card never made in foil, a foil
treatment worded on a nonfoil, and a promo shelf holding two printings of the
card in one finish with no picture to tell them apart.

Stomping Grounds names its pictures by one id or the other in every game
(`pictured`), and gives a surge foil or a retro frame the number of the regular
card. Its picture is asked first where the title is worded or gives the
picture's number, and again where the title is refused, whatever set code the
shop uses. The name and finish still have to be the title's. A copy in Japanese
is taken only where its art was printed in no other language.

Card Monster Games names its pictures by TCGplayer's id too, but gives no set
code and mixes some pictures up between a name's printings, so where the
datastore knows the set a title names, the picture's card has to be of it.

Hobbiesville names its pictures by either id too, and has cards listed under
another's title and SKU, 73 of them as `Zhulodok, Void Gorger (CMM-779)`, so a
picture of a card of another name refuses the listing (`checked`).

Hobbiesville tags each card with a finish, but the tag contradicts the title of
some Pokemon and Magic cards, and the title is right. The tag is read for Flesh
and Blood, whose titles leave part of the finish out, and for the Magic cards
made in foil alone.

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

## Sealed

`<shop>_sealed` prices the new, unopened product a shop sells, from the
searches in its row's `sealed`. Game Theory sells none, and Card Monster Games'
is not run. CollectorStore, Paladin Cards and The Game Capital sell no singles
here. Smoke and Mirrors' One Piece shelf was all Japanese when read, so it is
not run. Stomping Grounds sells its sealed product on a shop of its own
(`sealedURL`), which keeps event tickets under no product type.

Pokemon Plug and The Game Capital list several products as the variants of one
(`sealedVariants`): `1 Booster Pack` beside `1 Booster Box`, a starter deck by
its colors, a sealed case. Each is titled as the product it is and goes by its
variant's id; several copies, and one of several at random, are left out.
Paladin Cards files nothing by game, so all but its supplies are read for
Pokemon and the name decides.

A product is found by the shop's product id where the datastore holds it, and
by name otherwise (`internal/sealedname`, the CrystalCommerce stores' too):

1. The title loses the game's name and the notes on the sale, and is respelled
   the datastore's way (`wordings`): a Magic "Booster Display" is a
   Booster Box, a Riftbound one is not.
2. It goes to the one product whose name it spells out. It may leave out words
   of the product's set (`Duskmourn Bundle`) and give the set by its code
   (`OP-18 Booster Box`), but may not name a shorter set in full: `Double
   Masters Collector Booster` is not Double Masters 2022's.
3. Failing that, `ResolveSealed` is asked, and its answer refused where the two
   disagree on a count or on what sort of product it is (`kindWords`).

Hobbiesville sells model kits, figures and books by the makers of the games, so
its searches (`titledSealed`) ask for the maker and the game's name in the title.

A Magic booster of no named kind is the draft booster, unless the set has a
set booster too. Refused and logged: assortments, lots, worn boxes, a "Play
Booster" at a box's price and a box among the packs at a pack's. Other
languages, accessories and other games' product on the same shelf are skipped.
