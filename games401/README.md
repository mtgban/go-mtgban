# 401 Games

401 Games sells on Shopify and runs its buylist on a site of its own,
`buylist.401games.ca`. Both modes read the Shopify product: its tags, its
variants with their SKUs and prices, and its product page. Prices are
Canadian dollars, converted once per run.

Retail reads the storefront's Storefront API without a token
(`/api/2025-01/graphql.json`): every product of the game's singles type
that is available for sale. That access answers whether a variant is in
stock but not how many, so every entry is one copy and the scraper sets
`NoQuantityInventory`. One query serves 25,000 products at most, so the
walk goes oldest first and starts a new query from the creation time it
reached.

The buylist page embeds its configuration as a `site-data` JSON: each game's
key, the conditions it buys and its singles' product type. `/api/cards`
lists the cards one game's buylist offers on, a cash price per condition
bought; `/api/filters` lists its sets. A listing stops at page
1,000, so the crawl walks each set on its own. A card names its storefront
product by id alone, so the buylist reads its tags, SKUs and sell prices
from the Storefront API. Past about a hundred pages
a minute the buylist answers 429 with a `Retry-After`, which the client
waits out.

## Games

Magic, Pokemon, Yu-Gi-Oh, One Piece, Lorcana, Gundam and Riftbound, under
the keys the buylist's `site-data` names. Its Japanese Pokemon is a game of
its own there, and on the storefront shares the Pokemon singles type under
a `Language_Japanese` tag, which the retail search leaves out: it is sold
under TCGplayer's Japanese catalog, which the Pokemon datastore does not
load.

## How a Magic product is placed

Every product carries its TCGplayer id as a `TCG_<id>` Shopify tag, which
both modes read.

An id's printing is kept only where it is the card the title names, under
its own name or a flavor name, and agrees with the set the title ends on
(`(MH3)`, `(PLST)`). A two-sided token sheet names its faces in either
order, "Beast // Human Soldier (004) Token" for the datastore's "Human
Soldier // Beast", writes an emblem "Emblem - Lolth, Spider Queen" for
"Lolth, Spider Queen Emblem", and agrees with the set of either face: a
Commander sheet backed by its expansion's token lands `TFIN` under
"(TFIC)". A title code the datastore does not know (`RMH1` for
its `H1R`) says nothing, but a promo code over the landed set does: a promo
pack or prerelease listing tagged with the plain card's id writes `(PECL)`
or `(PLCI)` and lands `ECL` or `LCI`, and is refused, silently where it is
a double-faced card those two sets hold no printing of: Scryfall deleted
those stamped copies as never printed. `unprinted` lists by product id the
other printings the store lists that were never made. The reverse, a promo
the title files under its set (`Intro Pack (SOI)` landing `PSOI`), is kept.
So is a Launch Party or Release Event promo whose id lands in the
expansion MTGJSON files it in, `(P2X2)` for a `2X2` printing with the
release or buy-a-box promo type. So is one whose SKU names the landed set
where the title names another: "Calamity Bearer - Resale Promo (Foil)
(KLD)" is `MTGF-F086-PKHM-125`, and its id lands `PKHM`.

The number comes from the near mint SKU (`MTGF-FNR_009-MH3-177`). The store
numbers some printings its own way (Mystery Booster 2's test cards,
Portal), so a plain number that differs refuses the id only where it names
another printing of the card in that set; one the SKU writes without the
catalog's promo letter (`164` for a prerelease `164s`) agrees. A List number
names its origin (`EVG-33`) and has to agree outright; where the tag's
printing is another origin's, the printing of that name at the SKU's own
number is the one.

Wording is read only for a row whose ids the datastore does not know. Where
an id is known and lands elsewhere, wording would only file the price on a
printing the id disagrees with, so the row is refused. So is a row whose
SKU writes no number, a hand-written slab title such as "Island (A) -
Summer Magic - PSA Graded 8": wording landing there could not be checked.
The one exception is a one-off copy titled exactly "Name - Set - Grade"
("Plateau - Unlimited Edition - SP"), placed by name and set where that set
prints the card once.

The finish comes from the title's bracket, folded to the finishes the
datastore sells, then the letter closing the SKU's `MTGN`, `MTGF` or `MTGE`,
and only then the storefront's `Finish_` tag.
A language copy is named by a title (`(Japanese)`, or any word past the
card's name, `M20 Reprint Spanish`) or a SKU suffix (`_JP`, `_ITALIAN`).
Phyrexian is read only as a segment of its
own (`- Phyrexian`), since it also names drops and frames (`Phyrexian
Faves`). A copy lands where the id leads, when that is already the named
language (`Portuguese (Brazil)` for Portuguese), or on the copy the English
printing's id leads to, or the one copy the set files under a lettered
number, The List's `M19-185j` for `M19-185`; one the datastore does not
carry is skipped. Read by wording, a copy may land in a set of its own
under the title's, Legends Italian (`LEGITA`) for an `Italian (LEG)`.

## How another game's product is placed

Every other game's titles read the way TCGplayer writes them, "Name -
Number - Rarity" with the finish in a bracket or a closing segment, and
name no set. So only the TCGplayer id places a row, and a row whose ids the
datastore does not know is refused rather than read by wording. A row with
no TCG_ tag has no id to place it by and is skipped (stamped promos,
Japanese editions, Bandai rows), unless the datastore holds a printing of the
card at the number the title writes with no TCGplayer product of its own
(`DL1-E002`): that one stays refused. The id's printing is
kept where it is the card the title names, read whole and without its
brackets too, since a name can carry a dash ("Ahri - Alluring") or a bracket
("Gundam (T-001) Token"). TCGplayer's own spelling ("Drowsee" for the
datastore's Drowzee) is read through `Match`, which holds the game's
respellings, and only where the title writes the id's own number, so a
title naming the next card of its set is never read as the id's. A number the
title writes in no segment refuses it only where it names another printing of
the card in that set: a Pokemon promo is written "MEP075" for its 075.

The finish is read from the title first: its print run ("1st Edition",
"Unlimited", "Limited Edition") joined to its treatment ("Reverse Holo",
"Holo", "(Foil)", "Non-Holo"), since two listings the feed tags and
finishes alike, "Energy Removal - ... - 1st Edition" and "- Shadowless", are
told apart only there. A title naming a treatment is held to it, so a
reverse holo the datastore does not keep is not priced as the plain card. A
Lorcana "Starter Deck Rainbow Foil" is the card's Holofoil. Otherwise the
storefront's `Finish_` tag follows, every reverse holo pattern (`Reverse
Holo Poke Ball`) read as one, without a Reverse Holofoil the title does not
name, and a title naming nothing is last read as Normal. Yu-Gi-Oh is tagged
no finish, so its
print run is read from its SKU instead: `YGO-N-1ST-099-BP03-EN006` is 1st
Edition and `YGO-N-UNL-013-DB1-EN128` Unlimited.
Where none of these is sold, a printing sold in one finish alone is kept,
unless the title named a foil and that finish is plain: "Keldeo - BW60 -
Holo Promo" is refused where the datastore keeps the promo plain only.
"Foil" reaches the foil each game prints, Lorcana's Cold Foil and Gundam's
Holofoil (`docs/finishes.md`). "Shatterfoil Rare" is a Yu-Gi-Oh rarity, not
a finish, and its played copies are graded `PLD`, the store's own Played.

A set-coded number (`BPW2-EN033`, `ST22-014`) names the set and has to agree
outright: 401 tags some War Gods Limited Edition listings with the 1st
Edition reprint's id. Where no printing of the card carries a number of that
set code (WGRT, which TCGplayer never listed) the row is skipped; a set the
datastore does not hold yet reads the same way. A title
bracketing a language (`(Chinese)`) lands on that copy or is skipped, unless
the datastore holds the title's number with no TCGplayer product, and a
misprint (`(No Set Symbol Misprint)`) shares its card's id and is skipped
unless that printing is filed as a misprint, as `(Unlimited Misprint)` cards
are.

The store tags its fixed-text Luffy (`Monkey.D.Luffy (Foil) (Errata)`) with
the pre-errata product's id, 288228, which would price it on the original
ST01-001. `storefrontIDs` gives it the Revision Pack's 599769 instead; the
`(Pre-Errata)` product keeps 288228. The table pins any game's product whose
tag names another card, or that has no tag, to a TCGplayer id, or to the
datastore's own id where TCGplayer has no product. A pinned product is read
without the title checks, so each entry is verified against the store's
picture, and a rightly tagged product those checks would refuse is pinned
too: Reality Fracture's promo pack Dark Matter Manipulator and Darklight
Phoenix carry each other's.

A copy the store lists alone, with one `Default Title` variant under a
`-999-` SKU, takes its grade from the title's last word, a trailing `+` or
`-` aside. Riftbound and Yu-Gi-Oh! place such a copy with no `TCG_` tag by
name, within the set a title segment names. Where the title writes a
collector number the landing has to carry it, star included ("188*" landing
189* is refused); where it writes none the landing has to be in a set the
title brackets. A title with a collector number and no grade the store's
conditions spell is refused loudly.

## Feed facts

- A product whose `productType` is not the game's singles is skipped, and so
  is one tagged `Sealed Product`: the storefront files sealed Secret Lairs
  as Magic singles. So is the buylist's `Easy-Buy Submissions` product, a
  lot sent in unsorted.
- Store credit is 130% of the cash offer on every offer of a dollar or
  more; smaller ones differ only by rounding. `CreditMultiplier` is 1.3,
  the `credit_bonus` of `site-data`.
- The buylist states no quantity cap, so entries carry none.
- `/api/cards` lists only cards with an offer, and only in the conditions
  `site-data` names for the game; an offer in any other condition would be
  skipped.
- A buylist card whose storefront product the Storefront API does not
  answer (Pro Tour decks, sealed Secret Lairs) carries no tags to place it
  by, and is skipped.
- World Championship biography, decklist and advertisement cards, and Ultra
  Pro Puzzle Quest pieces (`Black Lotus (1 of 9)`, accessories TCGplayer files
  under Media Promos), are not cards and are skipped. So are art series
  cards and art card sets, which the Magic loader does not load. So are bulk
  lots (`BulkCards`), graded slabs (a `Cert Number_` tag, or a grader in the
  title of a `Collector's Corner` product), theme cards (`Card Type_Theme
  Card`), misprints listed as error cards or misstamps, and Lorcana's puzzle
  inserts.
- Each mode closes with a line counting what it skipped and why: products
  of another type, unsupported products, variants out of stock or at no
  price, offers at no price or in a condition not bought, products the
  storefront does not publish, and products left with nothing to price.

## Known remaining

- Pokemon listings TCGplayer sells as one product the store lists twice
  (staff, sealed and retailer-exclusive stamps, Cosmos and Starlight holo)
  land on one printing.

- List reprints whose tag names another origin than the SKU, where the
  datastore holds no printing at the SKU's number, are refused.
