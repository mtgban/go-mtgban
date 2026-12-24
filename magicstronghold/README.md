# magicstronghold

Magic Stronghold, in Vancouver, sells and buys Magic, Pokemon, One Piece,
Lorcana, Riftbound and Flesh and Blood singles, in Canadian dollars. It buys
next to no Flesh and Blood.

## Source

The site runs on Conduct Commerce and reads a JSON API anyone can,
`api.conductcommerce.com/v1`. `getStoreSettings` lists the sets of every game,
and `getProductListings` answers a whole set at once: each printing and finish
with its price and stock in every grade, and what the shop pays for it. Retail
and buylist so come from one walk, a set a second. A set the store will not
answer for, after three more tries, fails the run.

Slabs, the categories of graded and scanned cards, of art cards and of
Pokemon in other languages, and what is sold in the store alone are left out.

## Telling printings apart

The picture of a listing is named by an id: Scryfall's for Magic, TCGplayer's
product id for the rest. It names the printing with the finish, whose print run
is only in the title, "Ice (#7/9) - 1st Edition". A picture of the shop's own
has no id, and its listing is matched by name, wording and set, for Magic only
where the title has a number too.

The picture of a two-sided Magic token is of its front, and the title has the
name of its back, so the two find the pair.

A match is refused, and logged, where the title lacks the name of the card or
has another number, where the card has no such finish, or where the datastore
has no such pair. A Japanese copy under the picture of the English card is
skipped.

## Buylist

The price is the cash one for NM, and store credit pays 25% more. The other
grades are the shares on the shop's policies page: 80% for SP, 60% for MP, 40%
for HP and 10% for PO.

Bulk is left out. It is bought at a flat rate by rarity, without the store
credit bonus.

## Sealed

`magicstronghold_sealed` walks the categories of `sealedCategories`, for Magic,
Pokemon, Yu-Gi-Oh, One Piece, Lorcana, Gundam and Flesh and Blood. A product is
placed by the shop's id where the datastore holds it, and by name otherwise
(`internal/sealedname`). Only the "New" copies are priced, not the open or
damaged boxes. The buylist has a few products of Magic's.

Riftbound's sealed product was for pickup in the store alone when read, and of
Palworld there was one box, so neither is run.
