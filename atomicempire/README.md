# Atomic Empire

Magic singles of [Atomic Empire](https://www.atomicempire.com), a shop in
Durham, North Carolina. Retail and buylist, in US dollars.

## Fetching

`/Card/List` serves both halves as plain pages of 100 cards, `instock=1` the
stock and `buylist=1` everything the shop may buy. `robots.txt` asks for a second
between two pages, which `client` keeps: about 440 pages of stock and 710 of
buylist. A page without its count of results, or an empty one before the end of
the list, fails the half it is of.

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
- the printing two listings claim. The shop sells two different cards under one
  title at times, mostly of Secret Lair, and `place` leaves both out.

Everything refused is logged with its link.
