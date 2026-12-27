package gradermatch

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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
// verdict carries an older one is pending again. Each batch is saved whole
// before the next is read; a cancelled ctx stops Run between batches with the
// counts so far.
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
	kindOpts := matchrun.Options{All: opts.All, DryRun: opts.DryRun, Batch: opts.Batch, Log: opts.Log}
	var into Result
	err := matchrun.RunKind(ctx, db, describe(m.Match), stored, version, datastoreDate, kindOpts, &into)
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
// is Unmatched with ReasonNoSet.
func verdictOf(match func(slabtitle.Row) slabtitle.Verdict, c Card) slabtitle.Verdict {
	if setName(c, gameWords[c.Game]) == "" {
		return slabtitle.Verdict{Status: slabtitle.Unmatched, Reason: ReasonNoSet}
	}
	verdict := match(rowOf(c))
	verdict.Grader, verdict.Grade, verdict.GradeLabel = "", 0, ""
	return verdict
}
