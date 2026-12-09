package matchrun

import (
	"context"
	"database/sql"
	"encoding/json"
	"regexp"
	"time"

	"github.com/lib/pq"

	"github.com/mtgban/go-mtgban/slabtitle"
)

// Store is what a pass needs of the database for one kind, game and matcher
// version: RunKind's is the database itself, a test's may stand in for it.
type Store[R any] interface {
	// Pending reads the page of rows after the key, at most limit, that need
	// a verdict, and readAt, the database's clock at the read, which Save
	// stamps their verdicts with; a page with no rows answers the zero time.
	Pending(ctx context.Context, after Key, limit int) (rows []R, readAt time.Time, err error)
	// Save writes a batch of verdicts, each matched_at readAt, and answers
	// how many it left alone because a newer verdict holds them.
	Save(ctx context.Context, rows []R, verdicts []slabtitle.Verdict, readAt time.Time) (skipped int, err error)
	// Prune removes the game's verdicts the kind's Prune statement names and
	// answers how many.
	Prune(ctx context.Context) (removed int64, err error)
}

// dbStore is a kind's Store over the caller's database, which it neither
// opens nor closes.
type dbStore[R any] struct {
	db            *sql.DB
	kind          Kind[R]
	game, version string
	all           bool
	datastoreDate time.Time
}

// Pending runs the kind's pending statement. Its last column is the read's
// clock, one value for the page (statement_timestamp() in auctionmatch's).
func (s *dbStore[R]) Pending(ctx context.Context, after Key, limit int) ([]R, time.Time, error) {
	family, count, err := slabtitle.SplitVersion(s.version)
	if err != nil {
		return nil, time.Time{}, err
	}
	found, err := s.db.QueryContext(ctx, s.kind.Pending,
		s.game, after.Source, after.ID, s.all, family, limit, s.datastoreDate, count)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer found.Close()
	var out []R
	var readAt time.Time
	for found.Next() {
		row, at, err := s.kind.Scan(found, s.game)
		if err != nil {
			return nil, time.Time{}, err
		}
		out = append(out, row)
		readAt = at
	}
	return out, readAt, found.Err()
}

func (s *dbStore[R]) Save(ctx context.Context, rows []R, verdicts []slabtitle.Verdict, readAt time.Time) (int, error) {
	keys := make([]Key, len(rows))
	for i, row := range rows {
		keys[i] = s.kind.Key(row)
	}
	return SaveBatch(ctx, s.db, s.kind.Save, s.kind.Name, keys, verdicts, s.version, s.datastoreDate, readAt)
}

func (s *dbStore[R]) Prune(ctx context.Context) (int64, error) {
	family, _, err := slabtitle.SplitVersion(s.version)
	if err != nil {
		return 0, err
	}
	result, err := s.db.ExecContext(ctx, s.kind.Prune, PruneArgs(s.game, family)...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// SaveBatch writes a batch of verdicts of one kind through the save statement
// given, in one statement: all of it or none. The rows the statement did not
// write are skipped: a newer verdict holds them. It sets no deadline of its
// own: RunStore's loop gives each save SaveTimeout, out of the caller's cancel.
func SaveBatch(ctx context.Context, db *sql.DB, query, kind string, keys []Key, verdicts []slabtitle.Verdict,
	version string, datastoreDate, readAt time.Time) (skipped int, err error) {
	args, err := SaveArgs(kind, keys, verdicts, version, datastoreDate, readAt)
	if err != nil {
		return 0, err
	}
	result, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	written, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return len(keys) - int(written), nil
}

// SaveArgs spells a batch of verdicts of one kind, matched with the matcher
// version given, as a save statement's 19 arguments: one array per column
// ($1 to $14: kind, source, item_id, status, product, printing, card_id,
// grader, grade, grade_label, method, reason, score, candidates), then the
// version, the datastore's date, matched_at, and the version's family and
// count. What a verdict does not say is an array's NULL, never zero or "".
// keys[i] names verdicts[i]: the two are one length.
func SaveArgs(kind string, keys []Key, verdicts []slabtitle.Verdict, version string,
	datastoreDate, readAt time.Time) ([]any, error) {
	family, count, err := slabtitle.SplitVersion(version)
	if err != nil {
		return nil, err
	}
	text := func(value string) sql.NullString {
		return sql.NullString{String: value, Valid: value != ""}
	}
	n := len(keys)
	kinds, sources, ids, statuses := make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	products := make([]sql.NullInt64, n)
	printings, cardIDs, graders := make([]sql.NullString, n), make([]sql.NullString, n), make([]sql.NullString, n)
	grades := make([]sql.NullFloat64, n)
	labels, methods, reasons := make([]sql.NullString, n), make([]sql.NullString, n), make([]sql.NullString, n)
	scores := make([]sql.NullFloat64, n)
	candidates := make([]sql.NullString, n)
	for i, key := range keys {
		verdict := verdicts[i]
		kinds[i], sources[i], ids[i], statuses[i] = kind, key.Source, key.ID, string(verdict.Status)
		products[i] = sql.NullInt64{Int64: verdict.ProductID, Valid: verdict.ProductID != 0}
		printings[i], cardIDs[i], graders[i] = text(verdict.Printing), text(verdict.CardID), text(verdict.Grader)
		grades[i] = sql.NullFloat64{Float64: verdict.Grade, Valid: verdict.Grade != 0}
		labels[i], methods[i], reasons[i] = text(verdict.GradeLabel), text(verdict.Method), text(verdict.Reason)
		scores[i] = sql.NullFloat64{Float64: verdict.Score, Valid: verdict.Method != ""}
		if len(verdict.Candidates) > 0 {
			encoded, err := json.Marshal(verdict.Candidates)
			if err != nil {
				return nil, err
			}
			candidates[i] = text(string(encoded))
		}
	}
	return []any{
		pq.Array(kinds), pq.Array(sources), pq.Array(ids), pq.Array(statuses), pq.Array(products),
		pq.Array(printings), pq.Array(cardIDs), pq.Array(graders), pq.Array(grades), pq.Array(labels),
		pq.Array(methods), pq.Array(reasons), pq.Array(scores), pq.Array(candidates),
		version, datastoreDate, readAt, family, count,
	}, nil
}

// PendingCondition answers a pending statement's condition on a row's stored
// verdict, the verdict table aliased m, in Kind.Pending's arguments: $4 takes
// every row; otherwise a row is pending with no verdict, with one from another
// family of matcher versions than $5 ("pokemon" of "pokemon-10") or a lower
// count than $8, or, from the same version, with one made against an older
// datastore than $7 or, on the same datastore, before the row last changed
// (changedAt, a column). A datastore dated the day after $7 counts as the
// same one: a caller dating it by when it loaded can land a day late. A
// verdict SaveCondition keeps is never pending.
func PendingCondition(changedAt string) string {
	return `($4 OR m.item_id IS NULL
       OR substring(m.matcher_version from '^(.*)-[0-9]+$') IS DISTINCT FROM $5
       OR substring(m.matcher_version from '-([0-9]+)$')::numeric < $8
       OR (substring(m.matcher_version from '-([0-9]+)$')::numeric = $8
           AND (m.datastore_date < $7 OR (m.datastore_date <= $7::date + 1 AND m.matched_at < ` + changedAt + `))))`
}

// SaveCondition is a save statement's condition for replacing a stored
// verdict, the verdict table aliased m, in SaveArgs's arguments: one of a
// higher count of the same family ($18, $19), or of the same version made
// against a datastore dated two or more days after $16, is kept; any other is
// replaced, the same version's included, so a re-match finding the same
// answer is no longer pending.
const SaveCondition = `substring(m.matcher_version from '^(.*)-[0-9]+$') IS DISTINCT FROM $18
   OR substring(m.matcher_version from '-([0-9]+)$')::numeric < $19
   OR (substring(m.matcher_version from '-([0-9]+)$')::numeric = $19 AND m.datastore_date <= $16::date + 1)`

// PruneArgs answers a prune statement's arguments for a game: its stored
// name and the pattern of its matcher versions.
func PruneArgs(game, family string) []any {
	return []any{game, VersionPattern(family)}
}

// VersionPattern answers the regular expression a game's matcher versions
// match exactly: its family, a dash and a count ("pokemon-5").
func VersionPattern(family string) string {
	return "^" + regexp.QuoteMeta(family) + "-[0-9]+$"
}
