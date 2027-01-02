# CrystalCommerce stores

Card shops selling on CrystalCommerce, each a row of the table in `stores.go`:
retail singles and sealed product in English, of Magic and of the other games a shop stocks,
and the singles it buys, converted to dollars from the shop's currency. A shop needs that row and one
per game in `internal/workflowgen/targets.go`, Magic last: it is the long one.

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

Two page designs are in use, told apart by the markup of each result. A variant
is described by grade and language in either order, and a shop with several
branches adds the branch: "Light Play: Tucson, English". Amazing MTG sometimes
gives the branch alone, which is filed as SP for its price. What is picked up in
store, by its grade or by the badge a shop puts on the whole product, signed or
graded is left out, and so are the sleeves, boxes and decks some shops shelve
with the singles.

Brute Force Games is on the platform too, and has no row: it shows no prices.

The platform does not publish where a shop ships, so `domesticOnly` is set in a
row by hand. `sealedDomesticOnly` is for a shop that ships its singles abroad
but not its sealed product, as Le Secret des Korrigans does.

## Buylist

`/buylist/advanced_search` lists what a shop buys the way the retail search
lists what it sells, by the same categories, 1,000 products a page. A row's
`buys` names the games it is read for, and `credit` what the shop pays in store
credit against cash, one ratio for all it buys.

A variant is an offer only with a form to sell it beside it: the shops list
others with a wishlist button in its place. A product with the form in one of its
layouts and the wishlist in the others is left out, for its own page does not
offer to buy it. A shop with no layout of every variant has the best of them read
alone. The branches of a shop make the same offer, which is read once. An
offer stating no limit is kept with a quantity of 0, which means none, and one
stating a limit of 0 is left out.

The retail and the buylist of a shop load on their own, so one failing keeps the
other. A shop whose buylist held next to nothing of a game has it left out of
`buys`, and so has Magic at The End Games, whose search of it times out. Le
Secret des Korrigans has none: it takes what it buys in person alone. Nor have
L'arène des Dieux and Le Valet d'Coeur, which closed theirs: `/buylist` sends to
`/inactive_buylist` there, while the search still answers with the old offers.

## Sealed

`<shop>_sealed` prices the new, unopened product a shop has in stock, from the
categories in its row's `sealed`. It is found by the shop's product id where the
datastore holds it, and by name otherwise, as `internal/sealedname` does for
the Shopify stores too; see [shopify/README.md](../shopify/README.md).

Shops word the grade of what is new differently, a few by the branch holding it
alone (`sealedGrades`). Each branch's copies are an entry of their own. Opened
product is left out, and what is only sold in store; a card's grade beside a
copy called sealed is an opened one's.

Next Ridge Games and Terra Crux have sealed product alone, stocking next to no
singles. Hot Sauce Games sells its sealed product in store, and Cape Fear Games
and Pastimes had none or one when read, so they have no `sealed`; neither has a
game of which a shop had under three products.

## Matching

A name is a list parted by dashes, `Dr. Facilier - Remarkable Gentleman -
39/204 - Rare - Cold Foil`: the name runs to the number, or in Magic to the
first dash, and what follows is rarity, finish and the wording that tells one
printing from another.

The shelf a card is on is its set, under the shop's own name for it. `setNamed`
strips the era, code or print run a shop puts around the name, and `editions`
holds the names that differ altogether. A shelf that holds every set, "Promos"
or "Starter Decks", leaves the set to the number, and `spellings` and `misspelt`
hold the ways a shop writes a name or a number that the game does not.

Magic goes to the matcher with its wording. Of several printings it returns, the
finish, the artist or The List's source may leave one, within a single set; the
year of a prerelease, and what sets were out when a promo pack was, tell the set
itself. The matcher passes over a "Showcase" it cannot place and takes an etched
card for a plain one, so a listing with no number has its frame checked against
the printing's, and traded within the set. Graded copies, misprints and artist
proofs are skipped. A frame listed by itself is not the rarer foil's, nor is a
"Showcase" the borderless one. The arts of old sets that share a number are left
out, unless the listing counts them as TCGplayer does, "(2)" or "[Version 2]",
and the card has two. Art cards and land packs are no cards of ours, and are
skipped once the matcher has refused them. An emblem is named the datastore's
way, "Tamiyo, the Moon Sage Emblem", in full where the shop leaves it at
"Tamiyo" and the set has one.

The other games go to the matcher too, with the finish the name closes with.
Where it returns several printings, the finish, the set, the print run and the
rarity may leave one. What it returns is checked against the listing: it passes
over a number, a print run or a reverse foil the set does not have, and such a
listing is left out and logged.

Yu-Gi-Oh reprints keep the numbers of the first print, so a "2020 Reprint" is
looked for among the sets of that year alone. Flesh and Blood listings mostly
have no number, and the run and the foil make one finish: "1st Edition Rainbow
Foil". A set printed in one run takes a listing that says Limited or Unlimited,
never one that says 1st Edition. A Yu-Gi-Oh card under its French name is read
by its number where that is the English card's, and a misprint lands only on a
printing the datastore calls one. A Gundam shop grades its cards "Brand New",
which is Near Mint on a card and sealed on anything else.

Pokemon has rules of its own in `pokemon.go`. The shops file galleries and
energies under the set they came with, so the sets a listing can be of are
tried in turn, and a promo is not taken for the card whose number it has. They
word the product a promo was sold in, which the datastore does not hold: such
words are passed over unless they name a stamp or a pattern. A stamp is passed
over as well where the number has but one print, so there is nothing to tell
apart. A World Championship deck is found by its year, a Battle Academy card by
its place in its deck, and an oversized promo among the Jumbo Cards. The shelves
of sets sold in Asia alone, and of another maker's cards, are skipped.
