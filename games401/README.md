# 401 Games

401 Games sells on Shopify and runs its buylist on StorePass, the platform
`gamenerdz` reads too; both read it through `internal/storepass`. One search
endpoint serves retail and buylist, and both modes carry the Shopify product:
its tags, its variants with their SKUs, prices and stock, and its product
page. Prices are Canadian dollars, converted once per run.

## Games

Magic, Pokemon, Yu-Gi-Oh, One Piece, Lorcana, Gundam and Riftbound, under
the product lines the buylist's own configuration
(`/retailer/store-info?store_id=USYSFNJ9bg`) names. Its Flesh and Blood line
holds nothing, and its Japanese Pokemon line is sold under TCGplayer's
Japanese catalog, which the Pokemon datastore does not load.

## How a Magic product is placed

Every row carries its TCGplayer id as a `TCG_<id>` Shopify tag, in both
modes, so the buylist needs no id from the retail crawl. A retail row also
carries the catalog card StorePass joined it to, whose
`tcgplayer_productId` is tried after the tag: the record names the plain
card where the store sells a Secret Lair rainbow foil under the foil-only
product of its own.

An id's printing is kept only where it is the card the title names, under
its own name or a flavor name, and agrees with the set the title ends on
(`(MH3)`, `(PLST)`). A title code the datastore does not know (`RMH1` for
its `H1R`) says nothing, but a promo code over the landed set does: a promo
pack or prerelease listing tagged with the plain card's id writes `(PECL)`
or `(PLCI)` and lands `ECL` or `LCI`, and is refused. The reverse, a promo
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
names its origin (`EVG-33`) and has to agree outright.

Wording is read only for a row whose ids the datastore does not know. Where
an id is known and lands elsewhere, wording would only file the price on a
printing the id disagrees with, so the row is refused.

The finish comes from the title's bracket, folded to the three the
datastore sells, then the letter closing the SKU's `MTGN`, `MTGF` or `MTGE`,
and only then the feed's own finish, which disagrees with both on some rows.
A language copy is named by the retail row's `lang`, a title (`(Japanese)`,
or any word past the card's name, `M20 Reprint Spanish`) or a SKU suffix
(`_JP`, `_ITALIAN`). The buylist carries no `lang`, so a buylist row reads
the one its product's retail row carries, retail being crawled first, and
otherwise its title and SKU alone. Phyrexian is read only as a segment of its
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
(`DL1-E002`): that one stays refused. The Celebratory Fanfare, which the store
lists with no tag, gets its id from `storefrontTCGIDs`. The id's printing is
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
Lorcana starter deck rainbow foil the datastore names no finish for is
unsupported rather than priced as the plain card. Otherwise the feed's finish follows,
without a Reverse Holofoil the title does not name, and a title naming
nothing is last read as Normal: the feed calls Pokemon commons Holofoil.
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
bracketing a language (`(Chinese)`) lands on that copy or is skipped, and a
misprint (`(No Set Symbol Misprint)`) shares its card's id and is skipped.

The store tags its fixed-text Luffy (`Monkey.D.Luffy (Foil) (Errata)`) with
the pre-errata product's id, 288228, which would price it on the original
ST01-001. `storefrontTCGIDs` gives it the Revision Pack's 599769 instead; the
`(Pre-Errata)` product keeps 288228.

## Feed facts

- An unknown product line answers with rows of other games rather than an
  error, so a row whose `productType` is not the game's singles is skipped.
- Store credit is 130% of the cash offer on every offer of a dollar or
  more; smaller ones differ only by rounding. `CreditMultiplier` is 1.3.
- The feed states no buylist quantity cap, so entries carry none.
- Offers marked `offer_hidden` are kept off the store's own buylist page
  and are skipped.
- The feed prices conditions the buylist page does not take: Magic's HP
  and DMG, Pokemon's MP, Yu-Gi-Oh's HP. The page offers only the product
  line's `possible_conditions` from the store's configuration, so offers in
  any other condition are skipped.
- World Championship biography, decklist and advertisement cards, and Ultra
  Pro Puzzle Quest pieces (`Black Lotus (1 of 9)`, accessories TCGplayer files
  under Media Promos), are not cards and are skipped.
- Most of a line's buylist offers are zero: on 2026-12-04, 2,950 of
  Lorcana's 3,310 singles carried no offer above zero, which is why its
  buylist priced 351 cards to the retail's 2,291. Each mode closes with a
  line counting what it skipped and why: rows of another type, unsupported
  products, variants out of stock or at no price, hidden offers, and
  products left with nothing to price.

## Known remaining

- Pokemon listings TCGplayer sells as one product the store lists twice
  (staff, sealed and retailer-exclusive stamps, Cosmos and Starlight holo)
  land on one printing.

- List reprints whose tag names another origin than the SKU are refused.
