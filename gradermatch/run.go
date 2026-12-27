package gradermatch

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/internal/matchrun"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// DefaultBatch is the number of cards read, matched and saved at a time when
// Options.Batch is 0.
const DefaultBatch = matchrun.DefaultBatch

// Options says which cards a run takes. The zero value matches the pending
// cards. They are auctionmatch's, but for its kinds: a grader's table holds
// one kind of row.
type Options struct {
	All    bool                             // every card, not only the pending ones
	DryRun bool                             // match and count, save nothing
	Batch  int                              // cards per page; 0 means the default (1000)
	Log    func(format string, args ...any) // nil is silent
}

// Result counts one run.
type Result = matchrun.Result

// Run matches one game's graders' cards in db with m, the game's title
// matcher, and saves their verdicts under Version(game); it opens and closes
// nothing. datastoreDate is the datastore's own meta.date
// (datastore.ReadDated): it is stored on each verdict, and a card whose
// verdict carries an older one is pending again. For a game with a plain
// printing the sets in which CGC names a finish are read first, from every
// card of the game (readNamed). Each batch is saved whole before the next is
// read; a cancelled ctx stops Run between batches with the counts so far.
func Run(ctx context.Context, db *sql.DB, game matcher.Game, m slabtitle.Matcher, datastoreDate time.Time,
	opts Options) (Result, error) {
	if db == nil {
		return Result{}, errors.New("gradermatch: no database")
	}
	if m == nil {
		return Result{}, errors.New("gradermatch: no matcher")
	}
	stored, known := storedName(game)
	version := Version(game)
	if !known || version == "" {
		return Result{}, fmt.Errorf("gradermatch: game %q has no title matcher", game)
	}
	if opts.Batch < 0 {
		return Result{}, fmt.Errorf("gradermatch: batch %d is negative", opts.Batch)
	}
	var named map[setKey]bool
	if _, plain := plainPrintings[stored]; plain {
		var err error
		if named, err = readNamed(ctx, db, stored); err != nil {
			return Result{}, err
		}
	}
	kindOpts := matchrun.Options{All: opts.All, DryRun: opts.DryRun, Batch: opts.Batch, Log: opts.Log}
	var into Result
	err := matchrun.RunKind(ctx, db, describe(m.Match, named), stored, version, datastoreDate, kindOpts, &into)
	return into, err
}

// rowOf is the row the title matcher reads for a card: its title (Title),
// named by its grader and key. Nothing is stated beside the title: the title
// carries the number and year.
func rowOf(c Card) slabtitle.Row {
	return slabtitle.Row{Kind: kindCard, Source: c.Grader, ID: c.Ref, Game: c.Game, Title: Title(c)}
}

// ReasonNoSet is the reason of a card left Unmatched: the card has no set wording left to write (no set
// name, or a PSA brand that is only the game's words), so its title is not
// matched: a title naming no set could be placed under the wrong printing.
const ReasonNoSet = "no_set"

// verdictOf matches a card with match and answers the verdict stored for it:
// the title's, without the slab it reads (grader, grade and label), as a
// grader's card has no grade. A card with no set wording is not matched; it
// is Unmatched with ReasonNoSet. A CGC card whose title leaves its printing
// open, of a set in which CGC names finishes (named, from namedSets), is read
// again as its plain printing (plainVerdict).
func verdictOf(match func(slabtitle.Row) slabtitle.Verdict, named map[setKey]bool, c Card) slabtitle.Verdict {
	if setName(c, gameWords[c.Game]) == "" {
		return slabtitle.Verdict{Status: slabtitle.Unmatched, Reason: ReasonNoSet}
	}
	verdict := match(rowOf(c))
	if plain, found := plainVerdict(match, named, c, verdict); found {
		verdict = plain
	}
	verdict.Grader, verdict.Grade, verdict.GradeLabel = "", 0, ""
	return verdict
}

// MethodPlainPrinting is added to the method of a verdict plainVerdict
// settled.
const MethodPlainPrinting = "+cgc_plain_printing"

// plainVerdict reads a CGC card again where its title left the printing open
// (Ambiguous, ReasonPrinting, or ReasonSeveralCards where the catalog sells a
// card's finishes as products of their own, Pokemon's reverse holo patterns
// among them), its variant is none, or one CGC also writes with a finish, and
// its set is one in which CGC names a finish (named): CGC names the finish of
// every printing but the plain one (plainPrintings), so the card is the plain
// printing. Each of the game's plain words is written into the variant and
// the title matched again; the card is placed only where exactly one printing
// comes of them, a plain one, of a product the first reading left. Two (a
// card sold both non-holo and holo, neither of them named) leave it as it
// was. A card left on several products is read with the game's other
// finishes too, and placed only where those readings and the plain one,
// between them, reach every product it was left on (a finish's reading
// reaching each product it places the card on or leaves it between):
// products no finish reaches are other cards, not its finishes.
func plainVerdict(match func(slabtitle.Row) slabtitle.Verdict, named map[setKey]bool, c Card,
	verdict slabtitle.Verdict) (slabtitle.Verdict, bool) {
	plain, known := plainPrintings[c.Game]
	if c.Grader != "cgc" || !known || verdict.Status != slabtitle.Ambiguous ||
		(verdict.Reason != slabtitle.ReasonPrinting && verdict.Reason != slabtitle.ReasonSeveralCards) ||
		!plain.reads(c.Variant) || !named[setKey{c.Grader, strings.TrimSpace(c.SetName)}] {
		return slabtitle.Verdict{}, false
	}
	readWith := func(word string) slabtitle.Verdict {
		again := c
		again.Variant = strings.TrimSpace(c.Variant + " " + word)
		return match(rowOf(again))
	}
	var found []slabtitle.Verdict
	reached := map[int64]bool{}
	for _, word := range plain.words {
		read := readWith(word)
		if read.Status == slabtitle.Matched {
			reached[read.ProductID] = true
		}
		if read.Status != slabtitle.Matched || !slices.Contains(plain.printings, read.Printing) ||
			!slices.Contains(verdict.Candidates, read.ProductID) {
			continue
		}
		if !slices.ContainsFunc(found, func(v slabtitle.Verdict) bool {
			return v.ProductID == read.ProductID && v.Printing == read.Printing
		}) {
			found = append(found, read)
		}
	}
	if len(found) != 1 {
		return slabtitle.Verdict{}, false
	}
	if verdict.Reason == slabtitle.ReasonSeveralCards {
		for _, word := range plain.finishes {
			switch read := readWith(word); {
			case read.Status == slabtitle.Matched:
				reached[read.ProductID] = true
			case read.Status == slabtitle.Ambiguous && (read.Reason == slabtitle.ReasonSeveralCards ||
				read.Reason == slabtitle.ReasonPrinting):
				// The finish's products between them: Pokemon's reverse holo
				// patterns, each sold as a product of its own.
				for _, id := range read.Candidates {
					reached[id] = true
				}
			}
		}
		if slices.ContainsFunc(verdict.Candidates, func(id int64) bool { return !reached[id] }) {
			return slabtitle.Verdict{}, false
		}
	}
	found[0].Method += MethodPlainPrinting
	return found[0], true
}
