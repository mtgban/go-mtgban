# ADR-0011: A grader's card is matched as a title

**Status:** Accepted
**Date:** 2026-12-27

## Context

The newspaper's graders job stores the cards the grading companies list: for
each card, CGC's population service gives a set name, the card's name, number,
year, variant, description and language, and PSA's public API gives a brand
that opens with the game's words, a subject, a variety and a number. The site
shows what a grader says about a card beside the card's prices, so each stored
card needs the card (the TCGplayer product and printing) it is.

Every game already has a title matcher (`slabtitle`, ADR-0009) that places a
slab's title written by an auction house, and the grader's words are the same
facts a house writes: the year, the game, the set, the name and the number. A
grader's own words differ in two ways: the set name is the grader's (CGC's
"Pokemon Surging Sparks", PSA's brand), not always one the matcher reads, and
a grader's card has no grade, while the title matchers place a title only when
it names a slab.

## Decision

### 1. A card is written as a slab title and placed by the game's matcher

`gradermatch.Title` writes a card as a house would write its slab: year, the
game's words, a language other than English, set name, variant, name, `#` and
number, then the grader in capitals and a grade of 10, which every game reads
as the grade with no label. The game's `slabtitle.Matcher` places that title,
and the verdict is stored without the slab (grader, grade and label are
empty), as the grade is a stand-in. A fix to a game's title reading therefore
fixes its graders' cards too, and a second reading per game is not kept.

Where a grader names a set in words the matcher does not read,
`gradermatch/data/set_names.json` maps it, by grader and game. A card with no
set wording left (`no_set`) is not matched, as a title that names no set can
be placed under the wrong printing.

### 2. A family of versions of their own, and the loop is shared

Verdicts are stored in `gradercardmatchmodel`, keyed (kind, source, item_id)
as `auctionmatchmodel` is, under `graders-<game>-<n>`, where n is the game's
title matcher count times 100 plus a count of the changes to how `Title`
writes a card. Either moving matches every card of the game again, and a
change to the houses' readings never makes another family's rows pending. The
paging, saving and stopping are `internal/matchrun`'s, as for auctions and
eBay.

### 3. The command runs on the runner, and waits for the tables

`cmd/gradermatch` (`match`, `report`) matches from the cron on the runner, not
on the site, with the same options, exit codes and `<dsn>` scrubbing as
`cmd/ebaymatch`. Where `gradercardmodel` does not exist yet (SQLSTATE 42P01
naming that table) it says so and exits 0, as the binary may reach the runner
before the newspaper job that creates the tables has run. Any other missing
table, `gradercardmatchmodel` included, is a failure (exit 1), so a dropped
or misnamed table is not silent.

### 4. No verdict is removed

Cards are never deleted, so nothing is pruned. A card whose game changes keeps
its old verdict until a run of the new game replaces it; a reader joins each
verdict to its card and filters on the card's game. `auctionmatch` also
requires the verdict to be of that game's graders' family, since a card's
game is not among the fields that mark it changed.

### 5. The graders' figures are display-only

The `grader*` tables hold the graders' own figures and are shown on our own
pages only: never served through an API, feed, export or dataset, and never
joined into the `ppt*` or `ebay*` tables.

### 6. CGC's words are written as the houses write them

CGC adds words of its own to a set name (the card's language, the set's
code), writes a Magic number with the set's count, and keeps the rarity in a
description; `Title` drops them, writes One Piece variants in the houses'
words, and writes the rarity only where it tells one number's products apart
(Gundam, Yu-Gi-Oh!) or marks a copy the catalog does not sell (Lorcana's
"Demo").

### 7. A plain printing is read only where its set shows CGC names finishes

CGC names a card's finish or edition and leaves the plain one unsaid. A CGC
card whose title leaves the printing open is read again with the game's plain
words ("Non-Holo", "Non-Foil", "Unlimited") and placed only where exactly one
plain printing comes of it; a card left on several products is placed only
where each of them is one of its finishes. This is done only in a set in
which some card of the game names one of the game's other finishes in its
variant, read as words and never after "Non" ("Winner (Non-Foil)" names
none): elsewhere nothing shows that CGC's silence means the plain printing.
That evidence is read from every card of the game before the pass but is not
part of the pending test, so a set that gains or loses its evidence moves its
other cards only when they are matched again (`-all`, or a new version).

## Alternatives

- **A reading of its own per game, working on the grader's fields.** It
  would keep the set, name and number apart and skip the title, but every
  game's catalogue quirks (promos, variants, number formats) are already
  handled by the title readings, and a second copy would drift.
- **Match by name and number through the backend directly.** The same
  objection, and it drops the confirmation through `b.Match` the title
  readings do.
- **Write the grade the card's grader lists.** A grader's card has none; a
  made-up grade would be stored as if it were a fact.
- **Prune verdicts of cards no longer listed.** Cards are never deleted.
- **Read every card of no finish as its plain printing.** In a set where CGC
  names no finish on any card (a Buy-a-Box promo, a Secret Lair drop of
  borderless cards only) its silence says nothing of the printing.

## Consequences

- A grader's card is read by the rules that read a house's slab. A game that
  gains a title matcher is matched with one `Game` entry in `slabtitle` and a
  line in `gradermatch`'s `gameWords`.
- Moving how `Title` writes a card, or the alias file, means raising
  `composeRevision`, which re-matches every game's cards once.
- A set name the matcher does not read is `unmatched` until
  `set_names.json` maps it; `gradermatch report` lists the worklist.
- Readers must filter on the card's game, as the verdict table has no game
  column.
- The golden tables (`gradermatch/testdata/<game>_golden.tsv`) hold the
  graders' own words and no seller's, one for each game with a title
  matcher. Each states the version its verdicts are from, so a move of a
  game's title matcher version or of `composeRevision` means regenerating
  the tables under the games' datastores.

## Action items

- [x] go-mtgban: `gradermatch`, `cmd/gradermatch`, the CI jobs and
      SPECIFICATIONS.md §2.10.
- [x] other games: a golden table each, then the alias file's entries.
- [ ] newspaper: create `gradercardmodel` and `gradercardmatchmodel` and run
      `gradermatch match` from the runner's cron.
