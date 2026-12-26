# ideal808

Ideal808, in Honolulu, sells and buys Magic, Pokemon, Yu-Gi-Oh, One Piece,
Lorcana, Riftbound, Flesh and Blood and Gundam singles, in dollars.

## Source

`/Products/GetProducts` gives a page of 144 listings of one game, the same way
on `www.ideal808.com` and `buylist.ideal808.com`. Retail asks for what is in
stock, `stockStatus=1`; without it the list is some ten times longer. A run
reads a page a second, Yu-Gi-Oh the most with about 170. A page that fails,
or a list that ends early, fails that half of the run.

A copy "Available in-Store Only" is left out.

## Telling printings apart

The picture of a listing is TCGplayer's, named by its product id, and the
finish is spelled as TCGplayer spells it, so the two name the printing. A
listing is refused, and logged, where:

- the datastore has no such id, or does not sell it in that finish
- the id is of a card with neither the name nor the number of the listing
- the print run is another one, as 1st Edition is of Unlimited

The shop lists a product TCGplayer sells in one printing as Limited, as
Unlimited, or as both at two prices. Such a product is taken under either
word, once its list is read, unless the shop also lists it under TCGplayer's
own: then that listing alone is priced, and the other stays refused.

Cards in other languages, art cards, in an Art Series or among a set's
promos, code cards and unopened products are skipped.

## Sealed

`ideal808_sealed` asks for the shop's product type 1, which the buylist has
none of. Its pictures are TCGplayer's too, so a product is placed by that id,
and by name (`internal/sealedname`) where the datastore lacks it or the picture
is the shop's own. A product found by both goes to the listing with the id.
Flesh and Blood's is not run, all of it being sold out.

## Buylist

A listing has a cash price, which is the one filed, and a credit price 20%
higher. Both are for NM. The other grades are worked out from the shares on
the shop's buylist FAQ page, each less a 25 cent fee: 50% for SP, 25% for MP,
10% for HP and 1% for PO.
