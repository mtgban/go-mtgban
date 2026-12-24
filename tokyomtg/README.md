# Tokyo MTG

A Japanese Magic store, shorthand `TM`. English singles, retail alone, in
the dollars its storefront converts its yen prices to.

## Retail

`cardpage.html` lists one shelf (a set, or its `Variants`) at a time, twenty
cards a page, in stock only. A search across every shelf stops at about 2,000
results, so each is walked on its own.

- The page language and the currency live in the session, set by
  `index.html?l=e` and `?cx=usd`. Each worker holds its own session, and a
  page priced in anything but dollars opens the session anew.
- The site's English filter lets Italian and French cards through, so the
  language badge on each card decides. A listing of a printing made in one
  other language alone, Phyrexian or Klingon, is taken where
  `listingPrintings` tells it.
- A page that fails to read is asked for three times, and a shelf still
  unread fails the run.
- Regular is NM and Played is MP.
- High-end copies are sold one by one from their own photos, `Mox Jet
  (14735)`, with no grade. They are a seller of their own, `Tokyo MTG
  Scans`, shorthand `TMScans`, so that none passes for its printing's
  price. Each is filed at NM for want of a grade, at PO where its name says
  `(Inked)` and at HP where it says `(Signed)`: the photo its link opens tells
  the condition.
- They are read from the high-end page (`cardpage.html?p=s&s=312`), in every
  language, since the search leaves out the shelves some sit on: Gaea's Cradle
  has an Urza's Saga of its own.
- Left out: signed cards from the graded stock, artwork and playmats.

## Matching

A listing gives a name, a shelf and a picture, and no collector number.
`listingPrintings` in `preprocess.go` tells the printing by the store's
listing id where none of the steps below can, as for Unfinity's attractions,
which differ in their lights alone. A listing it names is taken in any
language and is not held to the set its shelf names. Otherwise, in order:

1. a picture hosted by Scryfall carries the printing's Scryfall id;
2. one from magiccards.info carries its set and number;
3. the name, the foiling and the shelf leave out the printings it is not. One
   left needs nothing more, unless the listings around it give its number to
   another id;
4. the listing's own id places it. The store numbered a set's cards in
   collector number order, two apart where each is listed in English and
   Japanese, so the listings around one tell which number its id stands for;
5. the listing's own page, `carddetails.html?sc=<id>`, gives the artist and the
   flavor text, which tell apart the arts sharing a number, Homarid `19a` to
   `19d`. Only the listings still open have theirs read, about 700 a run;
6. the frame decides last, plain on a set's own shelf and special on its
   `Variants` one.

What step 3 goes by:

- The foil's tab names its treatment, `Surge` or `Silver`, and plain `Foil`
  where it has none. The datastore keeps some treatments on the foil copy of a
  printing alone, so that is the one asked.
- A serialized copy, most numbered with a `z`, is only ever matched by a listing
  called `Serialized`, and such a listing by nothing else. None has been in
  stock yet, so the label is the one the store's other treatments suggest.
- `Bridge of Khazad-dûm (Ensnaring Bridge)` is the printing with that flavor
  name.
- A shelf holds a set's regular printings alone only where the set has a
  `Variants` shelf, and not for a name it lists twice. Commander sets number
  some regular printings past their base size, so only the frame counts there.
- A `(Holiday)` shelf holds the printings released after their set.
- An `Etched` shelf holds etched foils, which the listing calls foil.

A listing still open after that is logged and left out, as is one that lands
outside the set its shelf names. A new one, its printing told from its
picture, goes in `listingPrintings`.

## Buylist

Not scraped: the hot buylist page holds no readable text.
