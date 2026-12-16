# ADR-0009: Slab titles are read by hand, and a silent title is left open

**Status:** Accepted
**Date:** 2026-12-04

## Context

ADR-0007 shows auction lots beside the graded stores. The lots and the sales
are stored raw in the newspaper database, one row per lot with the house's
title ("2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5
GEM MINT") and, where the house states them, a grader, a grade, a grade
label, a card number and a year. `auctionmatch` writes one verdict per row;
package `slabtitle` decides it.

The repository's rule is that every scraper matches through `b.Match` and no
game has a separate search path (AGENTS.md, "Search API"). `b.Match` is built
for storefront wording, and two of its properties are right for a store and
wrong for a slab title:

- It fills in what the listing leaves out. An edition naming no set that
  holds the card widens to every printing, Magic's `FilterCards` passes a lone
  candidate without reading its number, and a loader picks the printing a
  silent listing means (`matcher.DefaultPrinting`: the plain printing for the
  nonfoil flag). A store lists the copy it has, so the guess is usually the
  copy. An auction title is written by a house for collectors, and what it
  leaves out is often the very thing the price depends on.
- It does not read what a title carries beside the card: the grader and
  grade, a serial number ("#23/50"), a lot of several cards, a stamp or a
  prize, an altered card, a population count, a house's own wording for a
  set.

The site shows a lot's price under the card the verdict names. A wrong card
under a real price is worse than no row.

The seven games' readers grew separately and disagreed on what a title that
says nothing means. Pokemon and Lorcana read a title naming no finish as the
plain printing; Magic, One Piece and Yu-Gi-Oh! left it ambiguous. Riftbound
and Gundam refused a serial-numbered copy; Magic matched one. Riftbound's
organized-play words ("Release Event", "Nexus Night") took whichever untagged
copy the catalog held.

## Decision

### 1. Each game reads its titles in `slabtitle`, and `b.Match` confirms

Package `slabtitle` holds a reader per game (Gundam, Lorcana, Magic, One Piece,
Pokemon, Riftbound, Yu-Gi-Oh!). Each indexes the game's backend once, at
construction, and reads a title through stages it writes for its own catalog:
the body's spelling, the cards a title names, the sets it names, the words a
product explains. The gates every game shares run once, in `run` (see
SPECIFICATIONS.md §2.8). A reader answers `Matched` only when one product and
one printing are left, and only after the site's own resolution of that
product and printing, `b.Match(&matcher.InputCard{ID, Finish, Foil})`, gives
the card the reader chose (`settle`). Anything else is `Ambiguous`, `Rejected`
or `Unmatched`, with the reason kept.

This is the one exception to "no game has a separate search path". It holds for
slab titles only: stores, buylists and every scraper keep matching through
`b.Match`. What a game's matcher already names (its edition aliases, promo type
labels, set rewrites, slug runs) `slabtitle` reads from `matcher/<game>` rather
than copying; what is a house's way of writing stays in `slabtitle/data`. A
wording only the houses write (Pokemon's `house_aliases` and `house_era_sets`:
"Sword & Shield GO", "Celebrations Classic", "Hs" on a card of its era's years,
"Sun & Moon" alone for its first set) is read in the house reading only, beside
the plain reading of the same title, so it neither moves a seller's verdict
(§2.9 of SPECIFICATIONS.md) nor costs a house title a match it has without it.
Where only the plain reading is left open among cards, its cards stand; where
both are, the house's reading answers. An era written alone reads
exactly as the title naming the era's first set would, except that a card of
the same name and number in another expansion of the era leaves it ambiguous: a
title that says less never gets a more confident answer than one that says
more. The houses' harmless words ("English", "FUR" on a Futuristic Rare), the
tin or pack a catalog promo type names, their words for a variant ("Pokemon
Center Elite Trainer Box") and their reject phrases ("Action Flipz") are
house-only too; a box or tin word is explained only on a card the catalog sells
as one product, with no jumbo, miscellaneous or stamped copy of its name. So
are a series number a house writes after a series' wording ("30th Celebration
Pikachu Rare #28 Pikachu #50", "Play! Prize Pack #7"), which is the series' and
no second card's, held to the series' set and, where the series numbers its
cards, to the card its number names; a range of numbers ("#1-30"), refused as
several cards; and a promo box's shorter name ("Tech Sticker"), read as the
box's full name. The title of the box a promo came in ("Paldea Adventure
Chest"; `house_promo_box_titles`, each keyed by the sealed product of the
catalog it names, though nothing holds it to that product's promos) is
explained on any promo that is the one product of its set and number, with no
other numbered product of its name and number in any set, and was not given out
only at an event: the set, name and number fix the card, the only copy of them,
so the box's title picks none. A title ending in the start of such a card's
name is none, as it would take part of the name. A variant the title does not
name refuses even the card's one product, as the houses write such a variant
when they mean it; in the house reading only, a finish they leave unnamed
(Cosmos Holo) does not, on a product sold only in foil printings that is the one
of its set and number, with no other numbered product of its name and number in
any set (a copy under another name, or with no number, is not seen), where the
title names no promo set series the card is not of.

### 2. One policy for what a title does not say

**P1. A title naming no finish is ambiguous where the product sells more than
one.** The verdict is `ambiguous / printing`, with the product as its one
candidate. A finish word, or a product sold in one printing, decides. Where
the houses always state a copy, a title that does not state it does not hold
that copy open: the houses always name Magic's etched and serial-numbered
copies, so a title naming neither is read among the other products of its
name and set (`silentChoice`).

*The Pokemon edition exception.* A Pokemon title that names no edition is read
as the Unlimited printing where the product also sells a 1st Edition one. In
about 1,960 vintage English titles from three houses, 12 say "Unlimited",
about 35% say "1st Edition" and about 63% name no edition. The houses state
1st Edition and leave Unlimited unsaid; a rule that left the silent title
open would leave most vintage Pokemon rows unmatched to guard against a
wording the houses do not use. The project
owner decided this exception on that evidence. Finish words ("Holo",
"Reverse Holo") follow P1 as for every game.

**P2. A serial-numbered copy is never matched.** A title that would match,
or leaves only its printing open, ends `ambiguous / variant`: a title that
would match lists the one product it would have matched, and one left open
between printings keeps the products it was left between. A serial is a
fraction whose number is no larger than its run ("23/50"), or a run alone
("/500"), unless the game reads the fraction as something else:

- a set fraction: a number over the total the named set prints beside its
  numbers ("12/204" in Lorcana, a run of a named set in Riftbound) is the
  collector number. Magic compares the total with what the catalog records
  for the named set, its base set size or its card count, not with the
  total printed on the card: "#653/1067" of Commander Masters is read as its
  number, but Commander Legends records 511 and 718, so its printed "/361"
  reads as a serial and "Jeweled Lotus 319/361" ends `ambiguous / variant`,
  a missed match;
- a product's print run: a run every copy of one product carries ("/5250" of
  the Kids WB Pikachu in Pokemon, the runs listed for Lorcana) names that
  product. Print runs are listed for Lorcana and Pokemon only (`print_runs`
  in their data files).

Pokemon reads only a run with no number before it as a serial ("#5 /500"),
and not where it is the base run of a set holding the title's number
("#93 /110"); a fraction with its number ("12/50") stays a fraction, and a
total no set prints is then a word left over (`unexplained_words`). In Magic any
other number over a total is a serial: a serialized twin can be numbered
within the run (Multiverse Legends' copies are numbered out of 500), so a
title cannot tell the card from its serialized copy.

**P3. An organized-play word the candidate's tags do not carry is left
over.** A program, prize or stamp word is explained only by a tag the
candidate carries; a word nothing explains leaves the title `ambiguous /
unexplained_words`. Riftbound's catalog tags no copy by its program, so its
`program_words` explain no product.

*Pokemon's stamped reissues.* The catalog files some cards' stamped reissue
beside the plain card, under the same name and number, its one promo type
`stamped` and its watermark the set it is stamped with ("Mega Evolution
Stamped"). A title naming that set (outside the card's name) is the stamped
copy only where it also says "Stamp" or "Stamped", not denied ("No Stamp",
"Non-Stamped"), and the stamped copy is the card's one copy sold apart; with
other copies sold apart, the row is `ambiguous / variant` among them all.
"Promo" or "Black Star" on a plain card that is a set card proves neither
copy: slab photos found the plain Mega Evolution Bulbasaur #133 under five
"Mega Evolution Promo" titles and the stamped Journey Together Mimikyu ex
under a "Journey Together Promo" one, so such a row is `ambiguous / variant`
among the plain card, the stamped copy and any other copy sold apart. Where
the plain card is itself a promo and the title names the set without a stamp
word (Paldean Fates' Great Tusk ex, sold unstamped in 2024 and stamped in 2025
in products of the same names), the title cannot tell the two, and the row is
`ambiguous / variant` between them, whatever its year: the catalog dates no
reissue. A set card's title naming its stamp set with neither word, and a
title naming no stamp set, keep the plain card; a jumbo copy and a Battle
Academy deck's mark, which is no set's name, are never read. The marketplace
reading (§2.9) does not read stamped copies.

**P4. Two numbers that disagree go through one `disagreement()`.** Where the
house's stated number and the title's name different cards, the row is
`ambiguous / number_mismatch`, unless both end the same unmatched way for
another reason, which is kept. `run` calls it for every game. Riftbound also
answers `number_mismatch` where the publisher's set codes of the two numbers
differ, or the code names another set than the product's.

## Alternatives

| Alternative | For | Against |
|---|---|---|
| Match titles through `b.Match`, with a title-to-`InputCard` translation per game | One search path | `b.Match` widens on an unknown edition, passes a lone candidate and defaults the printing: each is a confident wrong verdict on a title, and turning them off for one caller changes the matcher every store uses |
| Silence is the plain printing, as a store reads it | Higher match rate | Files a foil price under the non-foil card wherever a house drops the finish word; one wrong verdict costs more than a missed one |
| Silence is ambiguous for Pokemon editions too | One rule with no exception | About 63% of vintage Pokemon titles name no edition while only 12 of about 1,960 say "Unlimited": most vintage rows would end unmatched against a wording the houses do not write |
| Match a serial copy to its card's product | More rows matched | A serial copy is not the product it would be filed under, and TCGplayer prices a serialized copy apart where it sells one |

## Consequences

- The accepted cost is missed matches over wrong ones. Titles that name no
  finish, serial copies and titles with an organized-play word nothing
  explains end ambiguous; the report of `cmd/auctionmatch` lists the titles
  that most often end without a card, the worklist for data entries.
- A Pokemon title that names no edition but is in fact a 1st Edition copy is
  filed under Unlimited. The houses' habit makes that rare; a house that
  starts writing "Unlimited" changes nothing, as the word names its own
  printing.
- `slabtitle` depends on each `matcher/<game>`'s exported vocabulary. A
  matcher change that removes an edition alias or tag `slabtitle/data` names
  fails the `slabtitle` constructor, and with it the game's tests, rather than
  matching silently on a stale copy.
- Every change to what a title matches bumps the game's matcher version
  (`slabtitle/games.go`), and `auctionmatch` matches that game's stored rows
  again.

## Action items

- [x] go-mtgban: the readers on one `run`, with P1 to P4 pinned by tests
      and the golden tables.
- [x] go-mtgban: AGENTS.md and SPECIFICATIONS.md name the exception.

## Amendment (2026-12)

- Decision 1 tells some of the Pokemon house reading's rules as they stood.
  SPECIFICATIONS.md §2.8 has the current ones of every game, and holds where
  the two differ. What stands of them as a decision is that a wording only the
  houses write is read in the house reading only.
