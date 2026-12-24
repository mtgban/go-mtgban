# Atomic Empire

Magic singles of [Atomic Empire](https://www.atomicempire.com), a shop in
Durham, North Carolina. Retail and buylist, in US dollars.

## Fetching

`/Card/List` serves both halves as plain pages of 100 cards, `instock=1` the
stock and `buylist=1` everything the shop may buy. `robots.txt` asks for a second
between two pages, which `client` keeps: about 440 pages of stock and 710 of
buylist. Some 2,600 cards then need their own page, see below, and a run takes
about 85 minutes. A page without its count of results, or an empty one before the
end of the list, fails the half it is of.

## Prices

- The shop grades SP/NM, MP, HP and D. A card sold as SP/NM is only promised to
  be slightly played, and is filed as SP.
- The buylist pays one price, filed as NM, and 30% more in store credit. Cards
  it is not taking have no price and are left out.
- **The shop buys at its counter only.** Its help page says it takes cards from
  customers in person, and not by mail.

## Matching

A listing has a name, a set and at times a version in brackets, which can hold
the collector number. The matcher does the rest, but for:

- the names the shop has for some sets, in `editions` and `shelves`;
- the versions the matcher passes over, and answers with the ordinary card for:
  a "Dossier", a "Vault Frame", a Godzilla name, an artist. `reword` looks the
  printings of the set over for the one that carries it, and refuses the listing
  when several do;
- the titles that leave a choice. The shop sells different cards under one title,
  most of all of Secret Lair, and only the page of a card, `/Card/<id>`, names
  its artist. `place` reads it for the titles of Secret Lair with several
  printings, the foils of Teenage Mutant Ninja Turtles with a Japan showcase, the
  Tribbles of Star Trek, the titles the matcher finds ambiguous, and the listings
  that claim one card. A listing its artist does not settle is refused, and one
  printing two of them still claim is left out.

Everything refused is logged with its link.

## Sealed

`atomicempire_sealed` reads `/Item/List?cat=2914`, the sealed product of every
game, three pages when read. A title says little of the game, "Play Booster Box
(30) - Aetherdrift", so its publisher decides (`makers`). What is for pickup in
the store alone is left out, which is all the Riftbound there was. The list has
no quantities, and the shop's buylist has no sealed product.
