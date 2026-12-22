# CrystalCommerce stores

Card shops selling on CrystalCommerce, each a row of the table in `stores.go`:
retail singles in English, of Magic and of the other games a shop stocks,
converted to dollars from the shop's currency. A shop needs that row and one
per game in `internal/workflowgen/targets.go`.

A row holds the category of each game's singles, as the search box of the
shop's home page numbers them. Cape Fear Games also stocks Star Wars
Unlimited, which has no datastore here.

## Retail

`/advanced_search` lists what a category and those below it have in stock,
250 products a page, with the price, grade, language and quantity of every
variant, so no product page is read. Every shop is served by the same
machines, which refuse a client in a hurry: a walk asks for one page at a time
and rests two seconds between them. A page takes from three seconds to a
minute. A busy shop answers 503 and 504, for as long as twenty minutes at a
time, so the client keeps at a page for some 45 minutes, logging every retry. A
page still failing after that fails the run, and what the last one published
stands.

The platform's own product id is blank on what a shop lists by itself, so
`OriginalID` is the number closing the product's path.

`secretdeskorrigans` reads a CrystalCommerce shop too, on its own.

## Matching

A name is a list parted by dashes, `Dr. Facilier - Remarkable Gentleman -
39/204 - Rare - Cold Foil`: the name runs to the number, or in Magic to the
first dash, and what follows is rarity, finish and the wording that tells one
printing from another.

Magic goes to the matcher with its wording. Of several printings it returns, the
finish, the artist or The List's source may leave one, within a single set. The
matcher passes over a "Showcase" it cannot place and takes an etched card for a
plain one, so a listing with no number has its frame checked against the
printing's, and traded within the set. Graded copies, misprints and artist
proofs are skipped. The arts of old sets that share a number are left out.

The other games go to the matcher too, with the finish the name closes with.
Where it returns several printings, the finish, the set, the print run and the
rarity may leave one. What it returns is checked against the listing: it passes
over a number, a print run or a reverse foil the set does not have, and such a
listing is left out and logged.

Pokemon has rules of its own in `pokemon.go`. The shops file galleries and
energies under the set they came with, so the sets a listing can be of are
tried in turn, and a promo is not taken for the card whose number it has. They
word the product a promo was sold in, which the datastore does not hold: such
words are passed over unless they name a stamp or a pattern.
