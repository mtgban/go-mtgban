# bigcommerce

One scraper for the card shops selling on BigCommerce. A shop is a row in
`stores.go`, with the category holding the singles of each game, and one row
per game in `internal/workflowgen/targets.go`.

| Shop | Country | Games |
|---|---|---|
| Magic Madhouse (`magicmadhouse`) | GB, GBP | Magic, Pokemon, Yu-Gi-Oh, Lorcana |

It prices singles and sealed product in English that are in stock. There is no
buylist.

## Reading a shop

The home page hands every visitor a token for the storefront's GraphQL API at
`/graphql`. A run walks one category per game, 50 products a page, the most
the API gives, a page a second. A page that fails, fails the run. Magic is
about 1,600 pages.

## Grades

| Shop | Filed as |
|---|---|
| Mint / Near Mint | NM |
| Excellent | SP |
| Good | MP |
| Heavily Played | HP |
| Poor | PO |

## Telling printings apart

A listing is left out, and logged, where what it says fits several printings
or none.

**Magic.** The product code has the set and the number, `ME-MID-276C`. A foil
adds 500 to the number, `ME-ZEN-735C` of 235, or has a letter for its
hundreds, `ME-WOE-C78R` of 278. `MX` is a card of The List, and a `T` a token.
The number is used where the set has the card under it. Promos, and some old
sets, are numbered the shop's own way, so their wording decides, and after it
the set the promo's event has. A card the set has only once needs neither. An
`AM` code is an Ampersand promo, which has the number of the set's own foil.
The last letter of an attraction's code is that of its number, and an `O` is an
oversized card, filed like most planes and schemes in a set of its own.

Mystery Booster cards are filed in The List, under the number of the set they
come from. Of several, those of sets released after Mystery Booster are ruled
out.

A token is looked for on the set's own sheet by its name and number, and one of
two sides by both. A pair the datastore does not have is left out without a log
line, unless another set has it. Summary, code, punch and checklist cards are
skipped too.

**Pokemon.** The title has the number, and the shop's field the set. League
promos, alternate arts and theme deck prints share the number of the set's
card, and are looked for in the sets the datastore files them in. A title
naming a stamp, a pattern or a symbol is matched only to a card that has it.
A "Prize Pack League Promo" is a card of the prize packs' own set. The shop
files Mega Evolution energies under Scarlet & Violet, so their title has the
set.

**Yu-Gi-Oh.** The title has the number and, where a card has several, the
rarity. The shop never says which print run it sells, so a card printed in
more than one is left out without a log line.

**Lorcana.** The code has the number, with a letter in it for a foil.

## Sealed

`magicmadhouse_sealed` walks the categories in its row's `sealed`, for the four
games above and for One Piece, Riftbound, Gundam and Palworld. A product is
found by the shop's id where the datastore holds it, and by name otherwise
(`internal/sealedname`, see [shopify](../shopify/README.md#sealed)).

The shop repeats the set behind a title, `Odyssey Booster | Odyssey`, which is
cut off, and always says when a booster is a box, so a bare "Booster" is a pack
at any price. Left out and logged: damaged packaging, a product of several
print runs or tins where the title does not say which, and what the datastore
does not have. Other languages, empty boxes and accessories are skipped.
