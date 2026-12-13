// Package matchrun is the loop that matches the pending rows of one kind
// stored in the newspaper database and writes one verdict per row back to
// it, shared by the packages that match a source's rows (auctionmatch for
// auction sales and lots, ebaymatch for eBay listings and products).
// A kind is described by data: its statements and how its rows are read,
// keyed and matched. The loop pages the pending rows by key, saves each
// batch whole before it reads the next, and stops between batches when its
// context is cancelled; a save or a prune that has begun finishes.
// It also holds what cmd/auctionmatch and cmd/ebaymatch share around a run:
// OpenDB and NotifyContext.
package matchrun

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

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
	SaveTimeout  = 2 * time.Minute // one batch of verdicts
	PruneTimeout = 5 * time.Minute // the removal of the verdicts the prune names
)

// Kind describes one sort of row: where it is read, how it is matched, where
// its verdict goes.
type Kind[R any] struct {
	// Name is the kind as the verdict table stores it ("sale"); Plural names
	// its rows in the log ("sales").
	Name, Plural string
	// Pending selects a page of rows after a key. Arguments, in order: $1
	// game, $2 after.Source, $3 after.ID, $4 all, $5 version family, $6
	// limit, $7 datastore date, $8 version count. Its last column is the
	// database's clock at the read.
	Pending string
	// Scan reads one row of Pending, read for the game given, and the read's
	// clock.
	Scan func(rows *sql.Rows, game string) (R, time.Time, error)
	// Key names a row as Pending pages it, and as its verdict is stored.
	Key func(R) Key
	// Match answers a row's verdict.
	Match func(R) slabtitle.Verdict
	// Save writes a batch, with SaveArgs's 19 arguments.
	Save string
	// Prune removes verdicts after the pass, unless a dry run; "" is none.
	// Arguments (PruneArgs): $1 game, $2 version pattern.
	Prune string
	// PruneOf names, in the prune's log line and errors, what the verdicts it
	// removes were of ("listings no longer stored"); "" is Plural and "no
	// longer live".
	PruneOf string
}

// Key orders rows the way the pending statement pages them: by source, then id.
type Key struct{ Source, ID string }

// Options says which rows a pass takes. The zero value matches the pending
// rows, DefaultBatch at a time.
type Options struct {
	All    bool                             // every row, not only the pending ones
	DryRun bool                             // match and count, save nothing
	Batch  int                              // rows per page; 0 means DefaultBatch
	Log    func(format string, args ...any) // nil is silent
}

// Result counts passes; each adds to it.
type Result struct {
	Read, Matched, Ambiguous, Rejected, Unmatched int   // across the passes
	Skipped                                       int   // of those, not saved: a newer verdict holds the row
	Pruned                                        int64 // verdicts the prunes removed
}

// RunKind matches the game's pending rows of one kind in db and saves their
// verdicts under the matcher version given; it opens and closes nothing.
// game is the name the rows store it under; datastoreDate is stored on each
// verdict, and a row whose verdict carries an older one is pending again.
// It adds its counts to into, so a run of several kinds sums them, and
// answers how far it got when it stops.
func RunKind[R any](ctx context.Context, db *sql.DB, kind Kind[R], game, version string, datastoreDate time.Time,
	opts Options, into *Result) error {
	store := &dbStore[R]{db: db, kind: kind, game: game, version: version, all: opts.All, datastoreDate: datastoreDate}
	return RunStore(ctx, store, kind, game, version, opts, into)
}

// RunStore is RunKind over a Store, which already knows the game, version,
// datastore date and Options.All; game and version here name the pass in
// the log. A cancelled ctx stops it between batches with the counts so far.
func RunStore[R any](ctx context.Context, store Store[R], kind Kind[R], game, version string, opts Options,
	into *Result) error {
	batch := opts.Batch
	switch {
	case batch < 0:
		return fmt.Errorf("matchrun: batch %d is negative", batch)
	case batch == 0:
		batch = DefaultBatch
	}
	logf := opts.Log
	if logf == nil {
		logf = func(string, ...any) {}
	}
	p := &pass[R]{store: store, kind: kind, game: game, version: version, opts: opts, batch: batch, logf: logf,
		result: into}
	err := p.match(ctx)
	if err != nil {
		return err
	}
	if kind.Prune != "" && !opts.DryRun {
		return p.prune(ctx)
	}
	return nil
}

// pass is one kind's run state.
type pass[R any] struct {
	store   Store[R]
	kind    Kind[R]
	game    string // the name the rows store the game under
	version string // the game's matcher version, read against and saved
	opts    Options
	batch   int
	logf    func(format string, args ...any)
	result  *Result
}

// prune deletes the verdicts the kind's prune names (for auctionmatch's lots,
// those of the lots no longer live, which the pending statement never reads
// again).
func (p *pass[R]) prune(ctx context.Context) error {
	of := p.kind.PruneOf
	if of == "" {
		of = p.kind.Plural + " no longer live"
	}
	err := ctx.Err()
	if err != nil {
		return fmt.Errorf("interrupted before removing the verdicts of %s: %w", of, err)
	}
	// Once begun, the prune finishes: a stop does not cut it short.
	pruneCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), PruneTimeout)
	defer cancel()
	removed, err := p.store.Prune(pruneCtx)
	if err != nil {
		return fmt.Errorf("removing the verdicts of %s: %w", of, err)
	}
	p.result.Pruned += removed
	p.logf("%s: %d verdicts of %s removed", p.game, removed, of)
	return nil
}

// match pages through the pending rows, saving each batch before reading the
// next, so a run that stops keeps what it saved and the next run reads only
// what is left. A stop ends it between batches: a read the stop cuts short is
// that same stop, and a matched batch is saved whole. The pages follow the
// key, not the verdicts, so a row that stays pending is still read once.
func (p *pass[R]) match(ctx context.Context) error {
	counts := map[string]int{}
	total, kindSkipped := 0, 0
	var after Key
	interrupted := func() error {
		kept := "all saved"
		if p.opts.DryRun {
			kept = "dry run, nothing saved"
		}
		return fmt.Errorf("interrupted after %d %s matched (%s): %w", total, p.kind.Plural, kept, ctx.Err())
	}
	for {
		// A stop lands here, between batches: what was saved is kept.
		if ctx.Err() != nil {
			return interrupted()
		}
		rows, readAt, err := p.store.Pending(ctx, after, p.batch)
		if err != nil && ctx.Err() != nil {
			// The read was cut short by the stop, not failed by the database.
			return interrupted()
		}
		if err != nil {
			return fmt.Errorf("reading %s after %d matched: %w", p.kind.Plural, total, err)
		}
		if len(rows) == 0 {
			break
		}
		verdicts := make([]slabtitle.Verdict, len(rows))
		for i, row := range rows {
			verdicts[i] = p.kind.Match(row)
		}
		if !p.opts.DryRun {
			// A matched batch is saved whole, even when a stop lands meanwhile.
			saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), SaveTimeout)
			skipped, err := p.store.Save(saveCtx, rows, verdicts, readAt)
			cancel()
			if err != nil {
				return fmt.Errorf("saving verdicts for %s after %d saved: %w", p.kind.Plural, total, err)
			}
			kindSkipped += skipped
			p.result.Skipped += skipped
		}
		// Counted once saved (or matched, in a dry run): the counts are what
		// is stored, but for the verdicts Result.Skipped counts.
		for _, verdict := range verdicts {
			counts[outcome(verdict)]++
			p.result.add(verdict)
		}
		total += len(rows)
		after = p.kind.Key(rows[len(rows)-1])
	}

	saved := "saved"
	switch {
	case p.opts.DryRun:
		saved = "dry run, nothing saved"
	case kindSkipped > 0:
		saved = fmt.Sprintf("%d saved, %d not saved: a higher matcher version or a newer datastore holds them",
			total-kindSkipped, kindSkipped)
	}
	p.logf("%s: %d %s matched with %s (%s)", p.game, total, p.kind.Plural, p.version, saved)
	outcomes := make([]string, 0, len(counts))
	for name := range counts {
		outcomes = append(outcomes, name)
	}
	slices.Sort(outcomes)
	for _, name := range outcomes {
		p.logf("  %-28s %d", name, counts[name])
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
