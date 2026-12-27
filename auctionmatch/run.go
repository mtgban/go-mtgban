package auctionmatch

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mtgban/go-mtgban/internal/matchrun"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// DefaultBatch is the number of rows read, matched and saved at a time when
// Options.Batch is 0.
const DefaultBatch = matchrun.DefaultBatch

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

// Result counts one run, across the kinds run; Pruned are the verdicts of lots
// no longer live.
type Result = matchrun.Result

// StoredName is the name the newspaper stores a game under ("One-Piece"), and
// whether the game has one.
func StoredName(game matcher.Game) (string, bool) {
	name, found := storedNames[game]
	return name, found
}

// Run matches one game's rows in db with m and saves their verdicts under
// slabtitle.Version(game); it opens and closes nothing. datastoreDate is the
// datastore's own meta.date (datastore.ReadDated): it is stored on each
// verdict, and a row whose verdict carries an older one is pending again.
// Before the first page it reads the game's certificates' cards (loadCerts),
// which place a slab its title leaves unplaced; where the grader tables are
// absent, or the role may not read them, it only asks for them, logs one line
// saying why the certificates were not read, and matches by title alone.
// Sales are read
// first, then lots, each batch saved whole before the next is read; a
// cancelled ctx stops Run between batches with the counts so far. After the
// lot pass, unless DryRun, the verdicts of lots no longer live are removed.
// SPECIFICATIONS.md §2.8 has the timeouts, locking and limits.
func Run(ctx context.Context, db *sql.DB, game matcher.Game, m slabtitle.Matcher, datastoreDate time.Time,
	opts Options) (Result, error) {
	if db == nil {
		return Result{}, errors.New("auctionmatch: no database")
	}
	if m == nil {
		return Result{}, errors.New("auctionmatch: no matcher")
	}
	load := func(ctx context.Context, stored string) (certs, error) {
		return loadCerts(ctx, db, stored, GraderFamily(game))
	}
	return runKinds(ctx, game, m.Match, opts, load,
		func(ctx context.Context, kind matchrun.Kind[certRow], stored, version string, kindOpts matchrun.Options,
			into *matchrun.Result) error {
			return matchrun.RunKind(ctx, db, kind, stored, version, datastoreDate, kindOpts, into)
		})
}

// passFunc runs one kind's pass for a game, known by its stored name, under
// its matcher version, adding to into: Run's goes to the database through
// matchrun.RunKind, and the tests' to a stand-in through matchrun.RunStore.
type passFunc func(ctx context.Context, kind matchrun.Kind[certRow], stored, version string,
	opts matchrun.Options, into *matchrun.Result) error

// certsFunc reads a game's certificates' cards, by its stored name, whether
// the grader tables exist and may be read (and why not), and the clock it
// read them at (loadCerts).
type certsFunc func(ctx context.Context, stored string) (certs, error)

// runKinds refuses what a run cannot run before it touches the database,
// reads the certificates once (logging why where they were not read), then
// makes one pass of each kind asked, sales
// before lots, matching with matchTitle and then by certificate, and answers
// the counts so far. Where the grader tables exist each pass's log ends with
// its disagreements between title and certificate (for lots, after the line
// of the verdicts removed).
func runKinds(ctx context.Context, game matcher.Game, matchTitle func(slabtitle.Row) slabtitle.Verdict, opts Options,
	load certsFunc, pass passFunc) (Result, error) {
	stored, known := StoredName(game)
	if !known {
		return Result{}, fmt.Errorf("auctionmatch: game %q has no title matcher", game)
	}
	kinds, err := kindsRun(opts.Kinds)
	if err != nil {
		return Result{}, err
	}
	if opts.Batch < 0 {
		return Result{}, fmt.Errorf("auctionmatch: batch %d is negative", opts.Batch)
	}
	read, err := load(ctx, stored)
	if err != nil {
		return Result{}, err
	}
	if read.why != "" && opts.Log != nil {
		opts.Log("%s: certificates not read, matching by title alone: %s", stored, read.why)
	}
	kindOpts := matchrun.Options{All: opts.All, DryRun: opts.DryRun, Batch: opts.Batch, Log: opts.Log}
	var into Result
	for _, name := range kinds {
		tally := &certTally{book: read.book}
		kind, err := describe(name, tally.match(matchTitle), read)
		if err != nil {
			return into, err
		}
		err = pass(ctx, kind, stored, slabtitle.Version(game), kindOpts, &into)
		if err != nil {
			return into, err
		}
		if read.present {
			tally.report(opts.Log)
		}
	}
	return into, nil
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
