# ADR-0008: SGC is a grader, read the way TAG is

**Status:** Proposed. It becomes Accepted when the feature is merged upstream.
**Date:** 2026-11-29

Amends [ADR-0006](0006-graded-slabs.md):

- decision 1, whose closed list of graders gains SGC;
- decision 2, whose rule for TAG (a grader with no fold table) now covers SGC
  too, and whose example of an unread slab, "SGC 10", no longer is one.

## Context

ADR-0006 closes the list of graders a `Slab` may name at the six its stores
named then: PSA, BGS, CGC, TAG, GRAAD and AiGrading. It takes SGC as its
example of a grader outside the list: a slab it grades is published as NM
with an empty `Grader`, the store's wording in `Label`, and the loud line
`unsupported slab "SGC 10", published as NM`, which "is what says it is due".

It is due. The live auction house ADR-0007 publishes sells SGC slabs, and
three of our stores already list them: Card Kingdom ("Royal Assassin (Beta
SGC 9)"), ABU ("SGC 9" in its features) and Hareruya ("SGC 9" as condition
wording). A fourth, Cool Stuff Inc, reads SGC in its pattern although its
storefront has not yet printed it: its test files "SGC 10" among the
wordings other stores print. Each of those four reads SGC in its own
pattern, only to throw the grader and score away.

SGC grades on a 1-10 scale in half steps, like the others, but its labels
("Pristine 10", "Gem Mint 10") and how a seller's condition lines up with its
lower scores are not something we have measured. ADR-0006 met the same gap
for TAG and answered it by listing TAG with no column in the fold table.

## Decision

`mtgban.Graders` gains `"SGC"`, after TAG: PSA, BGS, CGC, TAG, SGC, GRAAD,
AiGrading. `add` therefore accepts a slab naming SGC, and `UnreadSlab` keeps
it.

The list is the order a list of slabs runs in: the graders the stores name
first, those with a fold table (PSA, BGS, CGC) ahead of those without, then
the two only CardTrader names (GRAAD, AiGrading). SGC sits beside TAG, the
other grader with no fold table. mtgban-website reads `mtgban.Graders()`
directly for its Graded page and its sales pane, so this position is what it
shows there, and it picks the new entry up from the list with no change of
its own.

SGC gets **no column** in the fold table (`slabGrades`), so `Slab.Fold()`
reports false for every SGC slab, as it does for TAG. Each scraper that
reads SGC treats it exactly as ADR-0006 treats TAG:

- An SGC slab with a score keeps its grader, score and label and is published
  as NM, without a log line.
- One with no score (a bare "SGC", or ABU's "SGC Less than 8") is unread:
  NM, `Grader` "SGC", the wording in `Label`, logged.

| Store (its wording) | Before | After |
|---|---|---|
| Card Kingdom ("SGC 9") | NM, `{Label: "SGC 9"}`, logged | NM, `{Grader: "SGC", Score: 9}`, no log |
| ABU Games ("SGC 9") | NM, `{Label: "SGC 9"}`, logged | NM, `{Grader: "SGC", Score: 9}`, no log |
| Cool Stuff Inc ("SGC 10", not yet seen on its storefront) | NM, `{Label: "SGC 10"}`, logged | NM, `{Grader: "SGC", Score: 10}`, no log |
| Hareruya ("SGC 9") | NM, `{Label: "SGC 9"}`, logged | NM, `{Grader: "SGC", Score: 9}`, no log |

The published condition does not move: NM before and after. What changes is
that it is NM by decision, pinned in each scraper's test, rather than by the
unread path.

The decision is carried in one place in `mtgban`: an unexported list of the
graders that are known but have no fold table (TAG, SGC), and
`Slab.ScoredWithoutFoldTable()`, true for a slab with a score from one of
them. `Fold()` keeps its meaning, a grade it read. Every scraper that
publishes such a slab as NM asks that method rather than naming the graders:
Card Kingdom, ABU, Cool Stuff Inc, Hareruya and CardTrader. Of a slab with
no bucket ABU asks `Slab.GraderWithoutFoldTable()`, the grader alone, and
reads it as unread rather than grading it by the shelf when its grader has
no table; `ScoredWithoutFoldTable` is that question and a score. A grader
that later gains a fold table leaves that list, and every scraper follows.

ADR-0006's sentence "A grader outside the list is an unread slab" still
holds; SGC is no longer outside it. Its example log line, `unsupported slab
"SGC 10"`, is now one no scraper writes; ARS is the grader our stores name
that remains outside the list.

CardTrader's singles do not read SGC: its patterns name no SGC, so an SGC
listing there stays an unread slab with an empty `Grader`. Its
scored-without-a-fold-table line does ask `ScoredWithoutFoldTable`, and so
accepts SGC, but that takes effect only once its patterns read SGC. Teaching
them waits, as ADR-0006's CardTrader work did, for a raw record showing how
its sellers write SGC.

## Alternatives

| Option | Benefit | Cost |
|---|---|---|
| An SGC column in `slabGrades` | SGC 6 would fold to SP, not NM | Needs a measured mapping of SGC's scale and labels onto ours; nothing has measured it |
| Let `Fold()` answer NM for TAG and SGC | One place, not a method beside it | Changes what `Fold()` means (a grade it read) for every caller, and hides the choice from each scraper |
| Name TAG and SGC in each scraper's helper | No new library API | Six copies of one decision, which drift: CardTrader's already named TAG alone |
| Leave SGC outside the list | No change | The auction house's slabs, and the stores', lose grader and score, and log as unread forever |

## Consequences

Dumps gain `"grader": "SGC"` and a `score` on the stores' SGC slabs, where
they had a graderless `Label`; the site's Graded page, grouping by grader in
the order of `Graders()` (ADR-0006 decision 4), shows them under SGC instead
of last as "Graded". A site on an older library reads them unchanged:
`decodeRecord` does not validate `Slab`. The Card Kingdom, ABU, Cool Stuff
Inc and Hareruya logs lose their `unsupported slab "SGC ..."` lines for
scored slabs. A scored SGC slab below
NM's quality still reads as NM in the singles view, as a TAG one does, until
SGC has its own column.

Until mtgban-website bumps to a library version that has SGC in `Graders()`,
an SGC slab sorts before PSA on its Graded page: the site looks each grader
up in that list, and one it does not find sorts first. This is cosmetic, and
ends with the bump.

## Action items

- [x] go-mtgban: `"SGC"` in `graders`; the four store helpers publish a
      scored SGC slab as NM under its score, and test it.
- [x] go-mtgban: `Slab.ScoredWithoutFoldTable()` carries the decision for
      all five scrapers.
- [ ] A fold-table column for SGC (and TAG), once their scales are measured.
