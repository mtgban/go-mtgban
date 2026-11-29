# 401 Games

401 Games sells on Shopify and runs its buylist on StorePass, the platform
`gamenerdz` reads too; both read it through `internal/storepass`. One search
endpoint serves retail and buylist, and both modes carry the Shopify product:
its tags, its variants with their SKUs, prices and stock, and its product
page. Prices are Canadian dollars, converted once per run.

## How a product is placed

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
A language copy is named by the retail row's `lang`, a title (`Japanese`,
`(Japanese)`) or a SKU suffix (`_JP`, `_ITALIAN`), and lands on the copy
the English printing's id leads to; one the datastore does not carry is
skipped.

## Feed facts

- An unknown product line answers with rows of other games rather than an
  error, so a row whose `productType` is not the game's singles is skipped.
- Store credit is 130% of the cash offer on every offer of a dollar or
  more; smaller ones differ only by rounding. `CreditMultiplier` is 1.3.
- The feed states no buylist quantity cap, so entries carry none.
- Offers marked `offer_hidden` are kept off the store's own buylist page
  and are skipped.
- World Championship biography, decklist and advertisement cards are not
  cards and are skipped.

## Known remaining

- Game Day promos the title files under their expansion (`(MBS)`) where the
  datastore keeps them in `DCI`, and List reprints whose tag names another
  origin than the SKU, are refused.
- The Ultra Pro puzzle Black Lotus pieces carry ids the datastore does not
  know, and their wording names no printing.
