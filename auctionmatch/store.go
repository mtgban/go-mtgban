package auctionmatch

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/mtgban/go-mtgban/slabtitle"
)

// The tables are the newspaper database's, created by its auctions job:
// auctionsalemodel holds one sold lot per row and auctionlotmodel one lot on
// sale per row, both only read here; auctionmatchmodel holds one verdict per
// row and is the only table written. A sale's verdict and a lot's never share
// a row: the verdict's key is (kind, source, item_id).

// The kinds of row a verdict is for, as auctionmatchmodel.kind stores them.
const (
	kindSale = "sale"
	kindLot  = "lot"
)

// pendingSalesQuery reads a page of a game's sales that need a verdict: those
// with none, with one from another matcher version, with one older than the
// sale's last change (the house rewrote the title or stated a card number),
// or with one that found no card against an older datastore than $7 (a new
// set may hold it now). $4 reads every sale. $2 and $3 are the key of the
// last row already read. A sale's year is not stored, so it reads as 0, not
// stated. The last column is the database's clock for the read
// (statement_timestamp(), see readAt).
const pendingSalesQuery = `
SELECT s.source, s.sale_id, s.title, coalesce(s.grader, ''), coalesce(s.grade, 0), coalesce(s.card_number, ''), 0, statement_timestamp()
FROM auctionsalemodel s
LEFT JOIN auctionmatchmodel m ON m.kind = 'sale' AND m.source = s.source AND m.item_id = s.sale_id
WHERE s.game = $1
  AND (s.source, s.sale_id) > ($2, $3)
  AND ($4 OR m.item_id IS NULL OR m.matcher_version <> $5 OR m.matched_at < s.updated_at
       OR (m.status <> 'matched' AND m.datastore_date < $7))
ORDER BY s.source, s.sale_id
LIMIT $6`

// pendingLotsQuery reads a page of a game's live lots that need a verdict,
// by the sales' rules: a lot is pending with no verdict, with one from
// another matcher version, with one older than the lot's last change, or
// with one that found no card against an older datastore than $7. Only a lot
// still open is read: an ended lot is the sale's business. $4 reads every
// live lot; $2 and $3 are the key of the last row already read.
const pendingLotsQuery = `
SELECT l.source, l.lot_id, l.title, coalesce(l.grader, ''), coalesce(l.grade, 0), coalesce(l.card_number, ''), coalesce(l.year, 0), statement_timestamp()
FROM auctionlotmodel l
LEFT JOIN auctionmatchmodel m ON m.kind = 'lot' AND m.source = l.source AND m.item_id = l.lot_id
WHERE l.game = $1
  AND l.status = 'live' AND l.ends_at > now()
  AND (l.source, l.lot_id) > ($2, $3)
  AND ($4 OR m.item_id IS NULL OR m.matcher_version <> $5 OR m.matched_at < l.updated_at
       OR (m.status <> 'matched' AND m.datastore_date < $7))
ORDER BY l.source, l.lot_id
LIMIT $6`

// pendingQuery answers the pending query of a kind of row.
func pendingQuery(kind string) (string, error) {
	switch kind {
	case kindSale:
		return pendingSalesQuery, nil
	case kindLot:
		return pendingLotsQuery, nil
	}
	return "", fmt.Errorf("no table holds rows of kind %q", kind)
}

// saveQuery writes one verdict, replacing the stored one for the same row.
// matched_at ($17) is the database's clock at the read of the row's page (the
// pending query's last column), not the save's: the pending query and the
// site compare it with updated_at, which the crawl stamps with the same
// database's clock, so two hosts' clocks cannot disagree. A save that stamped
// its own now() would date a verdict of the old title later than a rewrite
// that landed between the read and the save, and the row would never be read
// again. Stamped with the read, that rewrite's updated_at is later than
// matched_at and the row is pending on the next run.
const saveQuery = `
INSERT INTO auctionmatchmodel (
  kind, source, item_id, status, tcgplayer_product_id, printing, card_id, grader, grade, grade_label,
  method, reason, score, candidates, matcher_version, datastore_date, matched_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
ON CONFLICT (kind, source, item_id) DO UPDATE SET
  status = EXCLUDED.status,
  tcgplayer_product_id = EXCLUDED.tcgplayer_product_id,
  printing = EXCLUDED.printing,
  card_id = EXCLUDED.card_id,
  grader = EXCLUDED.grader,
  grade = EXCLUDED.grade,
  grade_label = EXCLUDED.grade_label,
  method = EXCLUDED.method,
  reason = EXCLUDED.reason,
  score = EXCLUDED.score,
  candidates = EXCLUDED.candidates,
  matcher_version = EXCLUDED.matcher_version,
  datastore_date = EXCLUDED.datastore_date,
  matched_at = EXCLUDED.matched_at`

// pruneLotsQuery removes a game's verdicts of lots no longer live, which the
// pending query never reads again and whose lots leave their table some
// months after they end. auctionmatchmodel has no game column and a source
// holds lots of several games, so a verdict is the game's ($1) when its lot
// is, and, once its lot has left the table, when its matcher version is of
// the game's family ($2, versionPattern: "pokemon-" and digits, so not a
// "pokemon-jp-1"). Another game's verdict is never removed, nor one whose
// lot is live.
const pruneLotsQuery = `
DELETE FROM auctionmatchmodel m
WHERE m.kind = 'lot'
  AND (EXISTS (
         SELECT 1 FROM auctionlotmodel g
         WHERE g.source = m.source AND g.lot_id = m.item_id AND g.game = $1)
       OR (NOT EXISTS (
             SELECT 1 FROM auctionlotmodel g
             WHERE g.source = m.source AND g.lot_id = m.item_id)
           AND m.matcher_version ~ $2))
  AND NOT EXISTS (
    SELECT 1 FROM auctionlotmodel l
    WHERE l.source = m.source AND l.lot_id = m.item_id AND l.status = 'live' AND l.ends_at > now())`

// rowKey orders rows the way the pending query pages them.
type rowKey struct{ source, id string }

func (k rowKey) after(other rowKey) bool {
	if k.source != other.source {
		return k.source > other.source
	}
	return k.id > other.id
}

// rowStore is what a run needs of the database.
type rowStore interface {
	// pending reads a page of the rows of one kind that need a verdict:
	// those with none, or one from another version than the game's. Beside
	// the rows it answers readAt, the database's clock at the read, which
	// save stamps the verdicts of those rows with; a page with no rows
	// answers the zero time and is not saved.
	pending(ctx context.Context, kind, game, version string, all bool, after rowKey, limit int, datastoreDate time.Time) (rows []slabtitle.Row, readAt time.Time, err error)
	// save writes a batch of verdicts under the game's matcher version,
	// each matched_at readAt: the time pending answered for the page.
	save(ctx context.Context, rows []slabtitle.Row, verdicts []slabtitle.Verdict, version string, datastoreDate, readAt time.Time) error
	// prune removes the game's verdicts of the lots no longer live, the
	// game known by its stored name and its version family (see
	// pruneLotsQuery), and answers how many it removed.
	prune(ctx context.Context, game, family string) (int64, error)
}

type pgStore struct {
	db *sql.DB
}

// newStore answers a rowStore over the caller's database, which it neither opens nor closes.
func newStore(db *sql.DB) rowStore { return &pgStore{db: db} }

// pending reads a page. Each row carries statement_timestamp() as its last
// column: the database's clock when the statement arrived, within the
// statement's own latency of the snapshot its rows were read from. now()
// would be the start of the transaction and clock_timestamp() the moment each
// row is produced; the three differ here only by that latency. The read time
// is taken from the rows, one value for the page. updated_at (the crawl
// stamps it with the database's now()) and matched_at come from the same
// server's clock, so clock skew cannot arise. A crawl transaction that began
// before the read and commits after it keeps an updated_at earlier than the
// read and is not caught; that window is one upsert batch's duration.
func (s *pgStore) pending(ctx context.Context, kind, game, version string, all bool, after rowKey, limit int, datastoreDate time.Time) ([]slabtitle.Row, time.Time, error) {
	query, err := pendingQuery(kind)
	if err != nil {
		return nil, time.Time{}, err
	}
	found, err := s.db.QueryContext(ctx, query,
		game, after.source, after.id, all, version, limit, datastoreDate)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer found.Close()
	var out []slabtitle.Row
	var readAt time.Time
	for found.Next() {
		row := slabtitle.Row{Kind: kind, Game: game}
		err = found.Scan(&row.Source, &row.ID, &row.Title, &row.Grader, &row.Grade, &row.Number, &row.Year, &readAt)
		if err != nil {
			return nil, time.Time{}, err
		}
		out = append(out, row)
	}
	return out, readAt, found.Err()
}

// save writes a batch of verdicts in one transaction: all of it or none. Each
// verdict's matched_at is readAt, the time of the page's read, not the
// transaction's.
func (s *pgStore) save(ctx context.Context, rows []slabtitle.Row, verdicts []slabtitle.Verdict, version string, datastoreDate, readAt time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	for i := range rows {
		_, err = tx.ExecContext(ctx, saveQuery, saveArgs(rows[i], verdicts[i], version, datastoreDate, readAt)...)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// saveArgs spells one verdict, matched with the matcher version given, as
// saveQuery's arguments, matched_at last. What a verdict does not say is
// written as NULL, never as zero or an empty string.
func saveArgs(row slabtitle.Row, verdict slabtitle.Verdict, version string, datastoreDate, readAt time.Time) []any {
	text := func(value string) any {
		if value == "" {
			return nil
		}
		return value
	}
	var product, grade, score, candidates any
	if verdict.ProductID != 0 {
		product = verdict.ProductID
	}
	if verdict.Grade != 0 {
		grade = verdict.Grade
	}
	if verdict.Method != "" {
		score = verdict.Score
	}
	if len(verdict.Candidates) > 0 {
		encoded, _ := json.Marshal(verdict.Candidates)
		candidates = string(encoded)
	}
	return []any{
		row.Kind, row.Source, row.ID, string(verdict.Status), product, text(verdict.Printing), text(verdict.CardID),
		text(verdict.Grader), grade, text(verdict.GradeLabel), text(verdict.Method), text(verdict.Reason), score,
		candidates, version, datastoreDate, readAt,
	}
}

func (s *pgStore) prune(ctx context.Context, game, family string) (int64, error) {
	result, err := s.db.ExecContext(ctx, pruneLotsQuery, pruneArgs(game, family)...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// pruneArgs answers pruneLotsQuery's arguments for a game: its stored name
// and the pattern of its matcher versions.
func pruneArgs(game, family string) []any {
	return []any{game, versionPattern(family)}
}

// versionPattern answers the regular expression a game's matcher versions
// match exactly: its family, a dash and a count ("pokemon-5").
func versionPattern(family string) string {
	return "^" + regexp.QuoteMeta(family) + "-[0-9]+$"
}
