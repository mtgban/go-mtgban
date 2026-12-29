# Game Nerdz

The storefront publishes two feeds per game. Retail carries the catalog's
TCGplayer id for nearly every product; the buylist carries none, but a product
shares the storefront's id with its retail record, and the crawl keeps that
record's TCGplayer id. Every game is read by id first - retail by its own,
the buylist by its retail record's. `resolveMagic` keeps a buylist id only
where the printing it names is the card the display writes; the other games
keep either only where it names that card and not another number than the
display writes, which is what turns down the few ids linked to another card.
Every other row is read by wording. A buylist-only run (`-vendors gamenerdz`)
crawls no retail record, so its buylist is read by wording alone.

## Sealed

`gamenerdz_sealed` reads its two halves in two places. Retail comes off the
store's own pages, `products.php?productId=`, one for each product whose id the
datastore holds, ten seconds apart: the feed lists no sealed product that is in
stock. A product without an id has no retail price, and its id has to be added
by hand.

The buylist comes off the feed's product line `Sealed`, which holds every game's
sealed product beside accessories, books, board games and stray singles. Magic,
Lorcana and One Piece each search it once, for the words opening their products'
names. `Pokemon` alone matches some thirty thousand records, mostly singles, and
crawling them all earns a 429, so Pokemon searches for one kind of product at a
time (`Pokemon booster`, `Pokemon tin`) and keeps each product once.

A product is matched by the storefront's `product_id`, which a datastore carries
as `gamenerdzId`; the store publishes no TCGplayer id for sealed. The ids are
kept in [non-mtg-sealed](https://github.com/mtgban/non-mtg-sealed). A product of
the feed whose id is not there yet is matched by its name. `MatchSealedCatalog`
reads the feed alone.

What is no sealed product is skipped without a line by the words of its name:
accessories (`sealedAccessory`), merchandise (`sealedMerchandise`) and comics
(`sealedManga`). Before adding a word, check that no sealed product's name in
any datastore holds it: "calendar" alone would drop Pokemon's Holiday Calendar.
A name no word reaches (a figure box, a toy, a book, an "(Assorted)" listing
that is no one product) goes in `notSealed`, keyed by product id.

## Guards on the wording rules

These guards keep the buylist rules from widening:

- The typed-energy and Greek respellings apply only where the storefront's own
  name is unknown to the catalog and the respelled one is known. Applied
  unguarded, the energy rule rewrote `Basic Darkness Energy` and
  `Aromatic Grass Energy` and lost 98 landings.
- The numberless basic-energy retry is kept only where it lands a printing the
  catalog files with no number.
- A One Piece listing with no card code is kept only where it lands a printing
  numbered `LEADER`; its label alone is too weak to trust anywhere else.
- The sized-number retry runs only after a refusal, on a dashed listing, and is
  taken only when it lands the shelf's own set at that number. Stripping the
  size always lost five Miscellaneous Cards cosmos promos.
- The finish tiebreak (every game but Magic) runs only on an aliasing refusal,
  and answers only when one candidate has the listing's finish and either all
  share a set and number or it is the shelf's own set. Without the shelf test
  `Seel 41`, whose body says Platinum, would land the plain Base Set card
  instead of the Shadowless one.
- The finish a Pokemon display name ends on wins over `selectedFinish` only by
  way of the landed card's own siblings (`MatchIDFinish`), so a finish the
  card was never printed in changes nothing. `VS Seeker (CLC)` is named
  Holofoil while its id and sku say Normal, and stays Normal for that reason.
  Only a print run the card was not printed in drops the listing: Lapras and
  Miracle Energy are sold as a plain `1st Edition` beside their real
  holofoils, and landed on the Unlimited Holofoil's id.

Converting every `[...]` to `(...)` is wrong as well: a bracket can name the
set a card was printed in, `[Diamond & Pearl]`, so only `[Winner]` and
Dragapult's `[Rebel Clash]`, which the catalog words as a label, are read.

## Known remaining

- Fairy Energy in Kalos Starter Set carries the id 85378, which TCGplayer
  deleted, and the datastore has no such energy: not a datastore gap. It is
  skipped by its storefront id with other listings for printings never made,
  or for products that are not cards (`unmadeProducts`).
- Buylist products whose retail twin is out of stock have no id from the
  crawl, and a few retail ids name the plain card of a holofoil; the ids
  those products should carry are kept in `storefrontTCGIDs`, keyed by
  storefront id, and win over the feed's.
- Aquapolis listings written over a plain number (`Drowzee 74/147`) name two
  printings (74a, 74b) and stay refused unless an id names one.
- A few retail ids name another card than their display: `Seel 41` carries
  Ludicolo's, `Beedrill 17/102` Ekans's, `Clickslither (VMA-156)` Necroblossom
  Snarl's. The buylist refuses them; Magic retail lands them as the id says.
- A One Piece listing whose wording lands outside the set its shelf names,
  while that set prints the card at the listing's code, is refused: Extra
  Booster Vol. 2 files its reprinted leaders as Heroine Leader and SP, and the
  storefront's `(Alternate Art)` label for them reaches another set's
  alternate art. One its retail id places stays where the id says.
- `Gum-Gum Mole Pistol (Premium Card Collection -Best Selection Vol.5)` has no
  card code and is not a leader, so it stays refused.
