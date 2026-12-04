package auctionmatch

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// DefaultBatch is the number of rows read, matched and saved at a time when
// Options.Batch is 0.
const DefaultBatch = 1000

// A save or a removal that has begun is not cut short by the caller's
// cancellation, so that no half-written batch is left; each is given this
// long to finish instead, so that a stuck database cannot hang a process that
// is shutting down. A batch is saved by one statement, so one that times out
// is cancelled whole: nothing of it is saved and it is pending for the next run.
const (
	saveTimeout  = 2 * time.Minute // one batch of verdicts
	pruneTimeout = 5 * time.Minute // the removal of the verdicts of lots no longer live
)

// plural names a kind's rows in the log.
var plural = map[string]string{kindSale: "sales", kindLot: "lots"}

// storedNames maps a game to the name the newspaper stores it under
// (auctionsalemodel.game). A game is here once it has a title matcher
// (slabtitle.Games).
var storedNames = map[matcher.Game]string{
	matcher.GamePokemon:   "Pokemon",
	matcher.GameOnePiece:  "One-Piece",
	matcher.GameYuGiOh:    "Yugioh",
	matcher.GameMagic:     "Magic",
	matcher.GameGundam:    "Gundam",
	matcher.GameRiftbound: "Riftbound",
	matcher.GameLorcana:   "Lorcana",
}

// Options says which rows a run takes. The zero value matches the pending
// sales and lots.
type Options struct {
	Kinds  []string                         // "sale", "lot"; empty means both
	All    bool                             // every row, not only the pending ones
	DryRun bool                             // match and count, save nothing
	Batch  int                              // rows per page; 0 means the default (1000)
	Log    func(format string, args ...any) // nil is silent
}

// Result counts one run.
type Result struct {
	Read, Matched, Ambiguous, Rejected, Unmatched int   // across the kinds run
	Skipped                                       int   // of those, verdicts not saved: a higher matcher version holds the row
	Pruned                                        int64 // verdicts of lots no longer live that were removed
}

// StoredName is the name the newspaper stores a game under ("One-Piece"), and
// whether the game has one.
func StoredName(game matcher.Game) (string, bool) {
	name, found := storedNames[game]
	return name, found
}

// Run matches one game's rows in db with m and saves their verdicts under
// slabtitle.Version(game). It opens nothing and closes nothing. datastoreDate
// is stored on each verdict.
//
// Sales are read first, then lots; after the lot pass, unless DryRun, the
// game's verdicts of lots no longer live are removed. Each batch is saved
// whole before the next is read. When ctx is cancelled Run stops between
// batches and returns an error wrapping ctx's, with the counts so far: what
// was saved stays saved, and the rest is pending for the next run. A save or
// removal already begun finishes, within saveTimeout (2 minutes) per batch
// and pruneTimeout (5 minutes) for the removal.
//
// Run holds at most one pooled connection at a time, and none while it is
// matching. It checks only that m is not a nil interface (a plain m == nil);
// a typed nil pointer inside m is the caller's to avoid.
//
// A save can, rarely, conflict with another run's removal of the same
// just-ended lot's verdict: PostgreSQL aborts one of the two with a deadlock
// error, Run returns it, and the next run recovers. A verdict from a higher
// matcher version of the game is never overwritten nor read again; one that
// reaches a save anyway (with All, or saved meanwhile by another run) is
// counted in Result.Skipped and logged.
func Run(ctx context.Context, db *sql.DB, game matcher.Game, m slabtitle.Matcher, datastoreDate time.Time, opts Options) (Result, error) {
	if db == nil {
		return Result{}, errors.New("auctionmatch: no database")
	}
	if m == nil {
		return Result{}, errors.New("auctionmatch: no matcher")
	}
	return run(ctx, newStore(db), game, m.Match, datastoreDate, opts)
}

// run is Run over a rowStore and a matching function, so tests can stand in
// for the database and the matcher.
func run(ctx context.Context, store rowStore, game matcher.Game, matchTitle func(slabtitle.Row) slabtitle.Verdict,
	datastoreDate time.Time, opts Options) (Result, error) {
	stored, known := StoredName(game)
	if !known {
		return Result{}, fmt.Errorf("auctionmatch: game %q has no title matcher", game)
	}
	kinds, err := kindsRun(opts.Kinds)
	if err != nil {
		return Result{}, err
	}
	batch := opts.Batch
	switch {
	case batch < 0:
		return Result{}, fmt.Errorf("auctionmatch: batch %d is negative", batch)
	case batch == 0:
		batch = DefaultBatch
	}
	logf := opts.Log
	if logf == nil {
		logf = func(string, ...any) {}
	}
	r := &runner{
		store: store, matchTitle: matchTitle, datastoreDate: datastoreDate, stored: stored, opts: opts, batch: batch,
		version: slabtitle.Version(game), logf: logf,
	}
	for _, kind := range kinds {
		err = r.matchKind(ctx, kind)
		if err != nil {
			return r.result, err
		}
		if kind == kindLot && !opts.DryRun {
			err = r.prune(ctx, slabtitle.VersionFamily(game))
			if err != nil {
				return r.result, err
			}
		}
	}
	return r.result, nil
}

// kindsRun answers the kinds a run reads, sales before lots, each once.
func kindsRun(asked []string) ([]string, error) {
	if len(asked) == 0 {
		return []string{kindSale, kindLot}, nil
	}
	for _, kind := range asked {
		if kind != kindSale && kind != kindLot {
			return nil, fmt.Errorf("auctionmatch: %q is not a kind; want %q or %q", kind, kindSale, kindLot)
		}
	}
	var kinds []string
	for _, kind := range []string{kindSale, kindLot} {
		if slices.Contains(asked, kind) {
			kinds = append(kinds, kind)
		}
	}
	return kinds, nil
}

// runner is one run's state.
type runner struct {
	store         rowStore
	matchTitle    func(slabtitle.Row) slabtitle.Verdict
	datastoreDate time.Time
	stored        string // the game's name in the newspaper
	version       string // the game's matcher version, read against and saved
	opts          Options
	batch         int
	logf          func(format string, args ...any)
	result        Result
}

// prune deletes the game's verdicts of the lots no longer live: the pending
// query never reads them again, and their lots leave their table months
// later. family is the game's matcher version family (pruneLotsQuery).
func (r *runner) prune(ctx context.Context, family string) error {
	err := ctx.Err()
	if err != nil {
		return fmt.Errorf("interrupted before removing the verdicts of lots no longer live: %w", err)
	}
	// Once begun, the prune finishes: a stop does not cut it short.
	pruneCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), pruneTimeout)
	defer cancel()
	removed, err := r.store.prune(pruneCtx, r.stored, family)
	if err != nil {
		return fmt.Errorf("removing the verdicts of lots no longer live: %w", err)
	}
	r.result.Pruned += removed
	r.logf("%s: %d verdicts of lots no longer live removed", r.stored, removed)
	return nil
}

// matchKind pages through the pending rows of one kind, saving each batch
// before reading the next, so a run that stops keeps what it saved and the
// next run reads only what is left. A stop ends it between batches: a read
// the stop cuts short is that same stop, and a matched batch is saved whole.
func (r *runner) matchKind(ctx context.Context, kind string) error {
	counts := map[string]int{}
	total, kindSkipped := 0, 0
	var after rowKey
	interrupted := func() error {
		kept := "all saved"
		if r.opts.DryRun {
			kept = "dry run, nothing saved"
		}
		return fmt.Errorf("interrupted after %d %s matched (%s): %w", total, plural[kind], kept, ctx.Err())
	}
	for {
		// A stop lands here, between batches: what was saved is kept.
		if ctx.Err() != nil {
			return interrupted()
		}
		rows, readAt, err := r.store.pending(ctx, kind, r.stored, r.version, r.opts.All, after, r.batch, r.datastoreDate)
		if err != nil && ctx.Err() != nil {
			// The read was cut short by the stop, not failed by the database.
			return interrupted()
		}
		if err != nil {
			return fmt.Errorf("reading %s after %d matched: %w", plural[kind], total, err)
		}
		if len(rows) == 0 {
			break
		}
		verdicts := make([]slabtitle.Verdict, len(rows))
		for i, row := range rows {
			verdicts[i] = r.matchTitle(row)
		}
		if !r.opts.DryRun {
			// A matched batch is saved whole, even when a stop lands meanwhile.
			saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
			skipped, err := r.store.save(saveCtx, rows, verdicts, r.version, r.datastoreDate, readAt)
			cancel()
			if err != nil {
				return fmt.Errorf("saving verdicts for %s after %d saved: %w", plural[kind], total, err)
			}
			kindSkipped += skipped
			r.result.Skipped += skipped
		}
		// Counted once saved (or matched, in a dry run): the counts are what
		// is stored, but for the verdicts Result.Skipped counts.
		for _, verdict := range verdicts {
			counts[outcome(verdict)]++
			r.result.add(verdict)
		}
		total += len(rows)
		last := rows[len(rows)-1]
		after = rowKey{last.Source, last.ID}
	}

	saved := "saved"
	switch {
	case r.opts.DryRun:
		saved = "dry run, nothing saved"
	case kindSkipped > 0:
		saved = fmt.Sprintf("%d saved, %d not saved: a higher matcher version holds them", total-kindSkipped, kindSkipped)
	}
	r.logf("%s: %d %s matched with %s (%s)", r.stored, total, plural[kind], r.version, saved)
	outcomes := make([]string, 0, len(counts))
	for name := range counts {
		outcomes = append(outcomes, name)
	}
	slices.Sort(outcomes)
	for _, name := range outcomes {
		r.logf("  %-28s %d", name, counts[name])
	}
	return nil
}

// add counts one verdict.
func (r *Result) add(verdict slabtitle.Verdict) {
	r.Read++
	switch verdict.Status {
	case slabtitle.Matched:
		r.Matched++
	case slabtitle.Ambiguous:
		r.Ambiguous++
	case slabtitle.Rejected:
		r.Rejected++
	case slabtitle.Unmatched:
		r.Unmatched++
	}
}

// outcome names a verdict for the counts: its status, and its reason when
// it has one.
func outcome(verdict slabtitle.Verdict) string {
	if verdict.Reason == "" {
		return string(verdict.Status)
	}
	return string(verdict.Status) + " " + verdict.Reason
}
