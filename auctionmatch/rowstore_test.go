package auctionmatch

import (
	"context"
	"time"

	"github.com/mtgban/go-mtgban/internal/matchrun"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// rowKey orders rows the way the pending query pages them.
type rowKey struct{ source, id string }

// rowStore is what the tests stand in for the database with: one store for
// every kind, game and version, which boundStore binds to one pass.
type rowStore interface {
	// pending reads a page of the rows of one kind that need a verdict
	// (see pendingSalesQuery) under the game's matcher version. Beside
	// the rows it answers readAt, the database's clock at the read, which
	// save stamps the verdicts of those rows with; a page with no rows
	// answers the zero time and is not saved.
	pending(ctx context.Context, kind, game, version string, all bool, after rowKey, limit int,
		datastoreDate time.Time) (rows []slabtitle.Row, readAt time.Time, err error)
	// save writes a batch of verdicts under the game's matcher version,
	// each matched_at readAt: the time pending answered for the page. It
	// answers how many it left alone because a higher version holds them.
	save(ctx context.Context, rows []slabtitle.Row, verdicts []slabtitle.Verdict, version string,
		datastoreDate, readAt time.Time) (skipped int, err error)
	// prune removes the game's verdicts of the lots no longer live, the
	// game known by its stored name and its version family (see
	// pruneLotsQuery), and answers how many it removed.
	prune(ctx context.Context, game, family string) (int64, error)
}

// run is Run over a rowStore and a matching function: the same checks and
// passes, each through matchrun.RunStore where Run's go through RunKind.
func run(ctx context.Context, store rowStore, game matcher.Game, matchTitle func(slabtitle.Row) slabtitle.Verdict,
	datastoreDate time.Time, opts Options) (Result, error) {
	return runKinds(ctx, game, matchTitle, opts, noGraderTables,
		func(ctx context.Context, kind matchrun.Kind[certRow], stored, version string, kindOpts matchrun.Options,
			into *matchrun.Result) error {
			bound := boundStore{store: store, kind: kind.Name, game: stored, version: version, all: kindOpts.All,
				datastoreDate: datastoreDate}
			return matchrun.RunStore(ctx, bound, kind, stored, version, kindOpts, into)
		})
}

// noGraderTables is the certificates of a database without the grader tables.
func noGraderTables(context.Context, string) (certs, error) { return certs{}, nil }

// boundStore is a rowStore bound to one pass: a matchrun.Store. Its rows
// state no certificate.
type boundStore struct {
	store               rowStore
	kind, game, version string
	all                 bool
	datastoreDate       time.Time
}

func (b boundStore) Pending(ctx context.Context, after matchrun.Key, limit int) ([]certRow, time.Time, error) {
	rows, readAt, err := b.store.pending(ctx, b.kind, b.game, b.version, b.all, rowKey{after.Source, after.ID}, limit,
		b.datastoreDate)
	var out []certRow
	for _, row := range rows {
		out = append(out, certRow{Row: row})
	}
	return out, readAt, err
}

func (b boundStore) Save(ctx context.Context, rows []certRow, verdicts []slabtitle.Verdict,
	readAt time.Time) (int, error) {
	plain := make([]slabtitle.Row, len(rows))
	for i, row := range rows {
		plain[i] = row.Row
	}
	return b.store.save(ctx, plain, verdicts, b.version, b.datastoreDate, readAt)
}

func (b boundStore) Prune(ctx context.Context) (int64, error) {
	family, _, err := slabtitle.SplitVersion(b.version)
	if err != nil {
		return 0, err
	}
	return b.store.prune(ctx, b.game, family)
}

// keysOf answers the keys the rows' verdicts are saved under.
func keysOf(rows []slabtitle.Row) []matchrun.Key {
	keys := make([]matchrun.Key, len(rows))
	for i, row := range rows {
		keys[i] = rowKeyOf(row)
	}
	return keys
}
