// Package gradermatch places the cards the grading companies list, stored
// in the newspaper database, among a game's cards, and writes one verdict per
// card back to it.
//
// A grader names a card by its own words: CGC by its set name, the card's
// name, number, year, variant and language; PSA by a brand that opens with
// the game's words, a subject, a variety and a number. Title writes those
// words as the slab title an auction house would give the card, and the
// game's own title matcher (slabtitle) places that title, so a grader's card
// is read by the same rules as a house's slab. Where a grader names a set in
// words the matcher does not read, data/set_names.json maps the name to the
// one it reads, CGC's looked up with its set's code, so that no alias takes in
// a set of another code. CGC's own words are written as the houses write
// them: its set names lose the language and the set's code, and its rarity is
// written only where it tells products apart (Title). The title names the grader and a
// grade of 10, as the title matchers place a title only when it names a slab;
// the verdict stores no slab, as a grader's card has no grade.
//
// CGC names a card's finish or edition and leaves the plain one unsaid, so a
// CGC card whose title leaves the printing open, of a set in which CGC names a
// finish on some card, is read again as its plain printing, and placed only
// where exactly one comes of it and, for a card left on several products,
// where those products are its finishes (plainVerdict). A finish counts as
// words, never after "Non" ("Winner (Non-Foil)" names none). Which sets name a
// finish is not part of the pending test: a set that gains a card naming one
// moves its other cards only when they are matched again, and one that loses
// its only such card leaves its earlier placements until an -all run.
//
// The caller hands Run an open *sql.DB, the game's slabtitle.Matcher and the
// date of the datastore the matcher was built from; the package opens no
// database, closes none and reads no environment variable. It reads
// gradercardmodel and writes gradercardmatchmodel, keyed (kind, source,
// item_id) as auctionmatchmodel is: kind "card", source the grader as stored
// ("cgc") and item_id its key for the card (card_ref).
//
// A card is pending as an auction row is (matchrun.PendingCondition), its
// last change being one of the words its title is written from
// (changed_at). Its verdicts are stored under Version: "graders-<game>-<n>",
// a family apart from the houses' and the marketplaces', whose count moves
// with the game's title matcher and with how Title writes a card, so either
// moving matches every card again. The paging, the saves, a stop between
// batches and two runs at once are matchrun's, as for auctionmatch.
//
// The pending test (a verdict's matched_at before the card's changed_at)
// relies on both stamps coming from the database's clock: the graders job
// stamps changed_at with the database's clock at the write, and each page of
// cards is read with statement_timestamp(), the database's clock when the
// read arrived, which its verdicts are saved with as their matched_at (never
// Go's clock). A card the graders job rewrites between the read and the save
// is then newer than its verdict and pending on the next run. As in
// auctionmatch, a write that began before the read and commits after it keeps
// a changed_at earlier than the read and is not caught; that window is one
// write's duration.
//
// No verdict is ever removed: cards are never deleted, and a card whose game
// changes keeps its old verdict until a run of its new game replaces it. A
// reader of gradercardmatchmodel must therefore join each verdict to its
// card in gradercardmodel (source = grader, item_id = card_ref) and filter on
// the card's game, not take the verdict's own version family for the game.
//
// The database role needs SELECT on gradercardmodel, and SELECT, INSERT and
// UPDATE on gradercardmatchmodel.
package gradermatch
