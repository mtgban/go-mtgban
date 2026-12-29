# coolstuffinc

## Current storefront

The scheduled singles scrapers read the English retail catalogs for Magic,
Pokémon, Yu-Gi-Oh, One Piece and Riftbound. The storefront has no Palworld
search and returned zero singles for Lorcana and Gundam. Those three
schedules and all sealed schedules are paused in `internal/workflowgen/targets.go`.
The targets remain registered for dispatch. Online buying is unavailable,
so bantool runs singles as retail only. A buylist-only or sealed load fails
before fetching any pages.

`catalog.go` requests `GET /?catalog=search` with the game's slug, list view,
singles scope and 50 products per page. By default it asks for in-stock
products. `WithIncludeOOS` broadens the search, but sold-out offers are
never priced. The first page establishes the total and page width.
Each subsequent page must agree with its expected range and row count.
A failed request, changed total, empty catalog or verification page leaves
the previous inventory and timestamp intact.

Each `article.magic-gallery-card` supplies the name, edition, collector
number, rarity and product URL. The offer table gives the finish, printing
details, grade, quantity and price. Yu-Gi-Oh lists the rarity in the finish
column. The product link carries both `item` and `variant`. Keep `item` as
the original ID, but never use it as a legacy PID override. The per-game
retail resolvers still decide which matcher UUID to price.

## Historical feeds and matching rules

The following notes describe the previous storefront and the fixtures
retained for its matching rules. The old search POST, buylist JSON and
sealed queries are no longer used by scheduled loads.

## The core problem

**CSI publishes no outside identifier, for any game, on either feed.** The
buylist (`CSIPriceEntry`) carries a `PID` - CSI's own internal product id,
which the datastore knows for sealed product alone (below) - and nothing
else that names a printing independently of its wording. The retail HTML
search carries the same id as a row's `data-pid` and nothing more: no
scryfall id, no tcgplayer id, in the row markup for any game. So every
singles resolution for every game, and outside Magic every sealed one the
datastore holds no id for, on both sides, is **wording- and
shelf-driven**: the printing is whatever `Name` + `ItemSet`/shelf +
`Variation` (built from `Notes`/`Number`) + `Foil` happens to name, and
when the shelf itself names the wrong thing, nothing catches it.

This is the opposite failure mode from Star City Games, whose problem is a
vendor id that is *present and sometimes wrong*. Here there is usually no
id to be wrong - the vendor's whole data model for a listing is prose, and
the scraper is what turns prose into an identity. That makes this package
much larger than a single defect class fixed several times; it is one
translation layer per game, independently discovered and independently
broken.

The **one** identifier-driven path in the whole package is sealed product:
`NewScraperSealed` builds `productMap` from `co.Identifiers["csiId"]` on
every sealed uuid the datastore carries, in every game. The field is one
this scraper reads but never writes, populated upstream
(MTGJSON/datastore-gen), and it is the id space of the buylist's `PID`, the
retail row's `data-pid` and the `/p/<id>` link path alike. Every other
resolution, sealed or singles, any game, goes through wording.

## Legacy data sources

- **Retail/singles**: an HTML search, `POST https://www.coolstuffinc.com/sq/`,
  one request per storefront "Item Set" shelf (the checkbox list at
  `csiInventoryURL`), each shelf paged. `processSearch` parses one
  `product-search-row` per card and one `offers` block per condition/price
  row inside it.
- **Buylist**: `GET .../GeneratedFiles/SellList/Section-<shelf>.json` -
  `CSIPriceEntry`, one JSON array for the whole shelf (all editions, all
  conditions, tens of thousands of rows). `LoadBuylistEditions` separately
  scrapes an HTML `<select>` for the edition-name→id map used only to build
  a debug link.
- **Sealed**: Magic sealed rides a fixed saved-query URL (`sealedURL`,
  literally `/sq/2293832`) and resolves purely by the `csiId` product-map
  above; the other sealed-wired games (`Sealed.scrapeBysets`) instead
  run the *same* search endpoint as singles, once per sealed-product word
  ("booster", "deck", "trove", "gift", "bundle", "case", "box", "kit",
  "vault", "collection"). A hit whose `data-pid` is in the product-map is
  settled by it, with no name clean-up, language check or resolver; any
  other resolves through `matcher.ResolveSealed` - a card row simply fails
  to resolve and drops out. Lorcana's sealed carries no `ItemSet` facet at
  all, which is why the sealed search goes by name rather than by shelf.

`MatchSealedCatalog` reports that matching without pricing anything, for
every sealed game but Magic: the same searches and the buylist's boxes,
one `mtgban.SealedMatch` per CSI id, decided by `matchProduct`, the function
`Load` prices through. An out-of-stock row is still reported. The search
mixes card rows in, so a search row is reported only when it is placed: a
skipped or refused one is left out. Every buylist box is reported, placed,
skipped or refused. A row of either feed with no id is left out. When the
two feeds place one id on different products, the export refuses that id
and names both products, while the scraper prices each feed's own answer.
A lost search, searches answering no row at all, or rows none of which
carries a product id (the markup may have moved it), is an error.

Every request the package makes (the search POSTs and pages, the edition
lists, the Magic sealed pages and the buylist download) treats a non-2xx
answer as an error (`checkStatus`). A retail walk that loses any edition,
sealed query or page stops there and fails (`walkCount`), so a short
inventory never replaces a full one.

Retail (`preprocess()`, used by `retailMagic`) reads the shelf names
`Ikoria: Lair of Behemoths: Variants`, `Portal 3 Kingdoms`, `Double Masters:
Variants`, and `Dominaria United: Variants` through its generic wording,
with no case of their own. `Black Bordered (foreign)` has its own case:
`csiForeignBlackBorder` reads the language word in a listing's note or
bracket, which names both the run (Italian, French, and German are `FBB`;
Japanese, Spanish, Portuguese, Korean, and Chinese are `4BB`) and the
language the matcher picks the set from (`FBBFR`, `4BBES`, and so on). A
listing naming none of those languages is `ErrUnsupported`.

## fetchWhole - the resume saga

The buylist download is a large uncompressed file, and the storefront
truncates it mid-stream roughly one fetch in three: HTTP 200, a short body,
no transport error - nothing notices until the JSON decode reports an
unexpected EOF. Retrying the whole file is not enough, since three bad
attempts in a row is a ~1-in-25 event, so these rules handle it:

1. **`fetchWhole`** (#547): the response honours `Range` and states
   `Content-Length`, so ask only for the missing bytes each pass, and stop
   when the body is whole or a pass adds nothing.
2. **Stop resuming a body that stops growing** (6dcb7f68): a server that
   will not honour `Range` re-answers 200 with the whole file from byte 0
   every time, which "adds" the same truncated length forever. Track the
   *longest* body any pass has held and stop when a pass does not beat it,
   not when the latest pass alone adds nothing.
3. **Ask about the header before trusting it** (#548): `Content-Length`
   only means anything while the transport doesn't touch the body - ask
   for `identity` encoding explicitly (checked live: CSI serves this path
   uncompressed regardless of what's offered, though it gzips its PHP
   pages). A response with no length at all (`-1`, e.g. chunked) has
   nothing to resume against and must be reported as a short read:
   accepting it as the whole file is a truncation with **no error**.

This works around what can be worked around: a chunked body that ends
cleanly at the wrong byte is indistinguishable from a real end of stream,
by construction.

## offerSeen - the two-shelf-twin dedupe

A card the search lists on two shelves at once (the One Piece Heroines
Edition card, filed both under its own set and a crossover promo shelf)
arrives as the same offer twice: same url, same condition, same seller.
Url, condition, and seller are not enough to key `offerSeen` on: a product
row's *other* offers - its foil, its graded copies, its first-edition
run - are also filed at the same url and the same `NM` condition as the
plain copy, and that key drops them as "the same offer already seen" (a
quarter of Magic's retail rows, 40% of Lorcana's, #555). The key also
includes the **resolved card id** and the **offer row id**: an offer is
the printing it resolved to, at its condition, from its seller,
behind its url, on its row. The row id is what keeps two unique copies of
one card (two "Only 1 In Stock Unique" rows on /p/92911, each at its own
price) as two entries.

## Cross-cutting mechanics

- **The condition column is overloaded.** CSI's per-row condition text is
  sometimes a real condition ("Near Mint"), sometimes a **print run**
  ("1st Edition Holofoil" - `conditionRun`/`matchRun`, which refuses
  rather than silently pricing the run as the ordinary printing when the
  match doesn't actually carry that finish), sometimes a **printing of its
  own** ("PRE-ERRATA" - `conditionPrinting`), sometimes a **slab**
  ("PSA 10", "CGC 10 Pristine", "PRE-ERRATA BGS 10" - `slabCondition`, which
  reads the `Slab` and reroutes the row to the `Cool Stuff Inc Graded`
  sub-seller), sometimes a **one-off** ("Unique", "Non-Foil", "Shadowless",
  "No Set Symbol" - `isUnique`, which reroutes it to
  `Cool Stuff Inc (unique)` rather than pricing it as a normal NM copy),
  and sometimes a **skip signal** ("Asian" -
  `isSkippedCondition`, since the one Evolving Wilds sold that way carries
  no language, set or number to resolve against). A slab `slabCondition`
  cannot read is published as NM with its wording kept and logged (ADR-0006).
  A grading service or print run these tables don't know about is refused
  with a logged "unsupported <text> condition", not silently dropped as if it
  matched NM.
- **Graded and unique copies are sellers of their own, not conditions.**
  `slabCondition`, `uniqueMarkers`, `isUnique`, `AddRelaxed` (so a genuine
  finish collision - a Foil-etched card's Near Mint and Near Mint Foil rows -
  doesn't refuse itself out) and `availableMarketNames`/`name2shorthand`
  (`Cool Stuff Inc` / `Cool Stuff Inc (unique)` / `Cool Stuff Inc Graded`,
  shorthands `CSI`/`CSIUnique`/`CSIGraded`, the last in `GradedMode` and
  published as `Cool Stuff Inc`) all
  serve one fact: a single graded/unique copy sold on a printing's page is
  not that printing's market price, and pricing it as one prints a $500 slab
  as a card's going rate.
- **Each entry keeps the store's own row id.** A sale offer's
  `InstanceID` is the row id its Add to Cart button names
  (`atc[<product>][<row>]`, `offerRowID`), one per condition and finish of
  a product; a buylist entry's is the row's `PPQID`. Sealed entries carry
  none.
- **Bundles divide the price, not the quantity.** `bundleRe`/`bundledCopies`
  ("Buy 1 get 3 free!") divides the listed price by the bundle size; the
  displayed quantity is left as the stock figure the page shows (capped at
  "20+" like any other row), not scaled to match.

## The recurring shape: a promo shelf collides with a real one

Found three times, independently, in three different games - first on the
**buylist** path in each case, where it was fixed and shipped; the retail
path turned out to carry the identical live listings, unfixed, until the
measurement lower down in this section closed that gap too:

> A card is sold under CSI's catch-all `Promo` shelf, and the wording
> beside it - a note, a bracket in the name - names the *real* set or
> event it actually belongs to. The promo shelf holds its own printing at
> that same number, so if nothing reads the wording, the two meet: the real
> printing's price lands on the promo shelf's card instead.

- **One Piece** (#379): `onePieceShelf` - a Starter Deck reprint sits on
  `Promo` with `(Starter Deck 18)` in the name; `P-041` is both the plain
  promo and the deck card. Redirect to `"Starter Deck " + N`, but **only**
  when the shelf is exactly `"Promo"` - every other listing naming a deck
  already arrives on a real set, where the bracket names the deck the card
  was *reprinted from*, not where it lives now.
- **Pokemon** (#391): `pokemonPromoShelf` - the Pokemon Day 2025 Eevee sits
  on `Promo`... no, sits on `SV Prismatic Evolutions` at `074/131`, the
  same number as that set's own Eevee, told apart from it only by
  `RarityName == "Promo"`. Here the direction is reversed from One Piece:
  the fix *probes* `Edition: "Promo"` first and only takes it if that
  resolves; twenty of the fifty candidate rows name a printing no promo
  shelf holds at all (the Pokemon Rumble cards, holo promos that are
  genuinely their own set's foil) and must keep the shelf they arrived on.
- **Riftbound** (#393): `riftboundShelf` - the Nexus Night runes sit on
  `Promo` with the issuing set written at the head of the note
  (`"UNL-R05b"`, `"SFD-R05b"`); the promo shelf holds an Organized Play
  printing at that same number. Redirect to the set the note's prefix
  names, but **only** when that set actually holds the printing - Vendetta
  issued no b-lettered rune of its own, so its six listings correctly stay
  on `Promo`, which is where their printing really is.

Two of the three - `pokemonPromoShelf` and `riftboundShelf` - share the
same guard: *redirect only when the redirect target resolves*, verified
with an actual `matcher.Match` probe before committing to it.
`riftboundShelf` also requires the probe to land in the set it asked for,
at the number the note or listing names (`riftboundLandsAt`).
`onePieceShelf` is looser: it redirects on the shelf-plus-bracket pattern
alone, with no resolve check, trusting that nothing else on the `Promo`
shelf ever carries a `(Starter Deck N)`-shaped bracket that isn't this
collision. That has held so far, but it is a real difference in rigor,
not just a simpler special case - if a fourth game needs this shape,
copy the probing version, not `onePieceShelf`'s.

All three are wired into each game's retail resolver as well as its
buylist one - confirmed as a live gap, not a hypothetical one, by fetching
each game's affected shelf live and replaying every row through the pre-
and post-fix resolution:

```
                          shelf                          compared  same  moved  gained  lost
One Piece                "Promo"                              220   213      7       0     0
Riftbound                "Promo"                               99    87     12       0     0
Pokemon                  "SV Prismatic Evolutions"             459   457      2       0     0
```

Every move landed on the correct printing - the same six Starter Deck
cards, the same twelve Nexus Night runes, and the Pokemon Day 2025 Eevee
*and* a Sylveon carrying the identical bracket that hadn't turned up in
the buylist capture. `pokemonPromoShelf` and `riftboundShelf` were
refactored to take primitive fields instead of `CSIPriceEntry` so both
paths could share one implementation; `onePieceShelf` needed no change,
since it already took primitives.

`nameQualifiers` remains buylist-only by design - One Piece's retail
`notes` field genuinely describes the artwork rather than the printing
(see "Per-game wording" below), which is a different, still-open question
from the shelf collision this section is about.

## Per-game wording, briefly

- **Magic**: two independent translation layers, not the game's own
  identifier - this game still has none in either feed. `preprocess.go`'s
  `Preprocess`/`preprocess` (retail) reconstructs set+number from the
  **image filename** when the wording alone won't resolve
  (`numFixes`, then a set-code/number split at length 3 and 4, then a
  letter-marked treatment split - `"TMCS0032"` is TMC #32's surge foil,
  where three or four raw characters read as no valid set/number pair at
  all); `PreprocessBuylist` instead trusts the buylist's own `Number`
  field first. Ahead of either, `finishSplitCard` reads a note offering one
  number per finish ("Card number can be 210 or 265", "Nonfoil is number
  0765, Foil is 0720") and answers the single printing at either number
  with the row's finish; a range or a longer list is not read. The image
  names the foil number on those listings, so the retail path needs the
  offer row's finish, passed into `preprocess`. Basic lands read their
  number off the image, or their letter's position among the set's plain
  numbers; a 32-character hash image names no number. `basicSibling`
  picks the unsuffixed or "a" printing where Zendikar or Battle for
  Zendikar files a lettered sibling under the same digits, and
  `anthologyDecks` moves a Duel Decks: Anthology basic to the deck its
  note names. Both funnel into `card2promo`, a large closed table of
  named promo printings the wording alone can't place (`card2promo` is a
  `switch cardName` - see AGENTS.md's "tables before code" on why this
  shape is a last resort, tolerated here only because the wording truly
  carries nothing else). `magicShelfFixups` is shared by both paths:
  emblems named "Emblem" with the planeswalker in the notes instead of the
  name, `"Duel Deck:"` singularized to the catalog's `"Duel Decks:"`,
  blank cards refused outright, and a `"NT Token"` note rewritten to
  `"N Token"`.
- **Pokemon**: `pokemonListing` is the single largest per-game function -
  many independent rewrites (Classic Collection reprints sold
  under Celebrations, "Special Metal Energy"→"Metal Energy" + Special
  variation, Imposter/Impostor Oak's Base-Set-only misspelling, Elite Four
  "Alakazam 4"→"Alakazam E4", prefixed energy/promo numbers like
  `MEE007`→set `MEE`, several literal misspellings, Non-Stamped/Illus.
  noise words stripped, a stamped promo redirected to the `Promo` shelf,
  Team Galactic invention names completed from their number, typed-energy
  letter spelling, and Nidoran's sex resolved by trying both). Layered on
  top: `firstEditionShelf`/`conditionRuns`/`matchRun` (a "1st Edition
  <Set>" *shelf name*, not a condition, is a whole other print run -
  refuse rather than silently answer with Unlimited), `pokemonNonHolo` (a
  `(Non-Holo)` bracket refused when the rarity says the card was never
  printed that way, and deliberately *not* refused the other direction - a
  holo bracket on a plain-rare row - because the catalog simply holding no
  nonfoil for a plain rare is a catalog gap rather than the storefront
  inventing a printing, and refusing those would drop real listings to
  catch nothing; see the function's own doc comment for the full
  reasoning), and `pokemonPromoShelf` above. More rules re-ask a
  listing where the catalog files it elsewhere, each kept only where the
  finished listing lands on the shelf's own set: `pokemonNoteShelves`
  (a note naming a regional championship, a Build & Battle kit, an XY
  prerelease or a Dragon Vault blister, whose stamp wording would
  otherwise demand a stamp the catalog does not label),
  `pokemonCosmosHolo` (a Promo-rarity listing bracketed Holo Promo, Cosmo
  Holo or Holo is the collection-box cosmos holo on the miscellaneous
  shelf, at the set's own number), `pokemonProfessor` (the other
  Prof./Professor spelling, taken only when it lands at the listing's
  number and the listing's own does not), and the jumbo shelf
  (`Pokemon Oversized Cards` is the catalog's Jumbo Cards, without the
  programme prefix on its number). `ME094` is the catalog's `MEP094`.
  `pokemonRespellings` is a replacer, so a bracket behind a misspelled
  name keeps matching. `pokemonCatalogShelves` is a closed table of
  listings the storefront files on a main or promo shelf for holo
  printings the catalog keeps elsewhere (the Shadowless Machamp deck
  card, Ancient Mew, the 2017 wave foil energies), and `pokemonListingIDs`
  names the product, keyed by name and edition, of the listings no matcher
  reads: the 30th Celebration Mews and a jumbo by their bare-letter
  numbers, the Pokemon Day Pikachus the POP Series catalog labels
  without the word Stamp, the prerelease Meganium its note only calls
  Stamped, and the Non-Holo Professor's Research SWSH178 a promo type
  keeps the matcher off. The shelf probes (`pokemonNonHoloShelf`,
  `pokemonCosmosHolo`, `pokemonDeckHoloRedirect`) take a shelf only where
  the probe lands on that shelf's set at the listing's number
  (`pokemonLandsAt`).
- **One Piece**: `onePiecePIDs` is a closed table of storefront product
  ids mapped to their TCGplayer product id, for the DON!! cards and
  reprinted promos the storefront words in prose the catalog never uses;
  it is read first, on both feeds, because the pid is shared by both and
  no wording reaches those printings (the catalog tells DON!! apart by
  promo types and watermarks the storefront does not write). Past that,
  both feeds build the variation the same way: `nameQualifiers` (the
  brackets the name carries behind the card's own) plus the notes, then
  `onePieceEvents`/`eventNamed` (a closed table of storefront nicknames
  for a catalog event - "afro luffy promo", a playmat SKU, a participation
  pack - one entry per nickname, deliberately not generalized: a nickname
  names one product). After the match, `onePieceRefined` corrects a
  landing the wording could not reach: `onePieceRenamedTreatment` (the
  Gear5 starter deck calls its premium printing "Full Art" where the
  catalog calls every premium printing in that set "Parallel" - the guard
  requires the word to name a real catalog label *somewhere*, the card's
  own number to hold no printing under that label, a single alternate
  printing at that number, and the name to carry no second qualifier, so a
  genuine Full Art is never touched) and `onePieceParallelPrinting` (OP01
  and OP02 file their alternate arts as Parallel, so the storefront's
  "Alternate Art" matched the PRB-01 reprint or the manga row: the shelf's
  own set answers when it holds one parallel printing of the number and no
  plain alternate art of it, unless the note names the matched set as the
  reprint, "PRB01 Reprint - OP01-120"). `onePieceAlternatePromo` files the 25th
  Edition premium card collection on the promo shelf as the card's
  Alternate Art. `onePieceSpellings` is a replacer that rewrites the part
  that differs and keeps the number or bracket behind it, and
  `onePieceShelf` is above.
- **Yu-Gi-Oh**: `catalogSpelling`/`csiSpellings` (hand-typos, kept as an
  exact table rather than nearest-match - many name pairs inside one set
  are a single edit apart, e.g. "Harpie Lady 1"/"2", so a distance-based
  corrector would silently answer a card the datastore is merely missing
  with its differently-numbered neighbour), `catalogColor`/`csiColors`
  ("(Light Blue)"→"(Silver)" for Duelist League prints, a *replace* not an
  *add* - the word "blue" on its own already names the blue printing, so
  leaving both would tie two printings where one used to resolve),
  `catalogRarity`/`csiRarities` (foil-tier spelling differences),
  `printRunEdition`/`csiPrintRuns` (editions reprinted under their
  own original name, told apart only by the copyright date CSI writes into
  the note - deliberately left out of `matcher`'s own edition aliases
  for this exact reason), and `unknownPrinting`/`csiUnknownPrintings` (two
  hand-verified listings selling a rarity/number pair the catalog does not
  carry at all - refusing the general shape "rarity the card's number
  doesn't have" would drop 55 listings to catch these 2, and ~35 of the 55
  are legitimately-named decorated rarities). `yugiohWording` rewrites the
  words in a name or note the matcher would misread (a bare digit taken
  for the number, "No Stamp" read as the stamp, a mistyped GBI-001), and
  `yugiohArtNotes` asks the 26LP alternate art, described by its border
  and lettering, as the catalog's Emblazoned Alternate Art without the
  bracket or rarity that make the matcher read the Emblazoned Secret Rare.
  The buylist also needs `yugiohCodes` (SD9/HL3 for the catalog's
  SD09/HL03, in the Number and the note) and `yugiohNumbers` (numbers it
  mistypes, keyed by name and the trimmed number since one typo
  is another card's real number). Both feeds retry a refused listing by its image, and
  accept the retry only on a card of the same name at that number:
  `yugiohImageCard` puts the code the buylist image sku carries where the
  row's corrected Number stood, and `yugiohSKUCard` reads a sale image's
  file name as a catalog number with its dash left out, through an index
  built once per run (`skuNumbers`). `yugiohRetries` keeps the retry off a
  listing the matcher skipped and off a "Can be" note on both.
  `csiAmbiguousNote` is shared with Pokemon: a note opening "Can be" says
  the product is one of several printings, and a refusal of one is not
  logged.
- **Gundam**: `gundam.go` - the shelf name
  carries a set-code prefix that narrows nothing (the same number repeats
  across GD01/its beta/the deck-build box) and is stripped
  (`gundamShelf`); the card's own name and the run's wording are split by
  the **position** of the collector-number parenthetical between them,
  not by bracket-counting, because a card's own name can itself end in a
  parenthetical (`gundamCard`); a handful of storefront misspellings
  (`gundamNames`, exact-keyed for the reason `csiSpellings` gives) and a
  symbol-name rewrite (`gundamSymbolWord`, "Xi (Symbol) Gundam" → the
  literal Greek letter); and the storefront's number spelling disagrees
  with the catalog's in several ways at once - a dropped digit, an extra
  zero, and a rarity letter suffixed onto a card number that carries none
  (`gundamNumberSpelling`). `gundamNicknames` reads a promo run the
  storefront names after its art, the Green Dress Cagalli being the
  Championship Participation Pack 01 printing. `gundamPIDs` names by
  product id the starter deck reprints (ST05, ST07, ST08, and most of all
  the Destiny Ignition ST09) the storefront shelves under the card's first
  set, told apart only by a description of the art.
- **Palworld**: `palworld.go` - the storefront
  sometimes glues a rarity code onto the number's tail
  (`"EBP01-025RR"`), inconsistently even with itself (plain-spaced on one
  shelf, glued on another). Its buylist sometimes leaves the number empty
  and writes it in the note, so that feed reads `buylistVariation`.
  `palworldBaseRarities` is an *enumerated allow-list* of codes that are
  safe to split off, deliberately excluding the rarities (OSR, SP, SR,
  SSP, TSP, TSR) the catalog numbers as printings of their own - splitting
  those apart would answer the base card for a parallel. A rarity code
  nobody here has heard of is left glued to the number rather than
  guessed at. The LA Release Party souls are named "Soul - Dawn of
  Palpagos" with a colour tail where the catalog names every Soul promo
  "Soul" (`palworldSpellings`).
- **Lorcana**: `lorcana.go` - a storefront
  misspelling (`lorcanaSpellings`, exact-keyed for the reason
  `csiSpellings` gives, and the more so here: a name is a character and a
  title joined by a dash, the title is the whole of what tells one
  printing of a character from another, and Rise of the Floodborn sells
  three Basils at consecutive numbers 138-140), and the Illumineer's Quest
  prize cards, which the storefront shelves on the set whose card they
  repeat at a number that set does not reach: `lorcanaQuestNotes` maps the
  frame the note names to its quest, kept only where the card exists
  there. Both feeds otherwise pass edition and the raw note/number
  straight through to `matcher.Match` untranslated. It also reads
  sealed wording: `lorcanaSealedWords` turns the storefront's "Two-Player
  Starter Deck" and "Booster Case" into the catalog's "2-Player Starter
  Set" and "Booster Box Case" before the sealed resolver reads them.
- **Riftbound**: `riftboundShelf` redirects a Nexus Night rune by the set
  code its note opens with, and a promo whose name carries `(Prerelease)`
  or `(Origins Stamp)` to the Release Event Promos shelf, where the promo
  shelf holds a printing of its own at the same number. `riftboundNotes`
  drops the year from "Worlds Bundle 2025 Promo", and `riftboundSpellings`
  corrects a storefront misspelling of a card name before the shelf probe
  reads it. `riftboundPIDs` names by product id, read first on both feeds,
  the runes the promo shelf sells that the catalog files in the set that
  issued them (Unleashed's c-lettered and Origins' b-lettered), where
  neither the shelf nor the note names that set.

## Known gaps

- `GameDragonBallSuper` (`"dbs"`) and `GameStarWarsUnlimited` (`"swu"`) are
  shelf-name constants CSI itself uses, sitting unwired in this file -
  `matcher.Game` has no constant for either game yet (`matcher/game.go`),
  so `csiGames` can't map them. Whoever adds either game to `matcher`
  should check back here; the shelf name is already known.
- `coolstuffinc_sealed` is not registered for Gundam or Palworld
  (`sealedGames` in `register.go`), though `NewScraperSealed` itself would
  accept either game (both are in `csiGames`).

## Environment

- Affiliate id - optional, appended to every outbound link
  (`utm_referrer`). It arrives as `opts.Affiliate`, from bantool's
  `AFFILIATE` variable, which CI sets from the repository variable
  `CSI_PARTNER`. Not a credential; nothing here requires auth.
- Tests load a live datastore per game through `gametest.Backend`, which
  reads each game's file once and skips a test whose variable is unset. Every game has tests here, gated on
  `ALLPRINTINGS5_PATH`, `POKEMON_PATH`, `ONEPIECE_PATH`, `RIFTBOUND_PATH`,
  `YUGIOH_PATH`, `LORCANA_PATH`, `GUNDAM_PATH` and `PALWORLD_PATH`. CI runs
  `coolstuffinc/...` under each non-Magic game's job, and the Magic job's
  repo-wide `go test ./... -v` picks up the Magic tests.
