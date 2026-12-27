package auctionmatch

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/mtgban/go-mtgban/internal/matchrun"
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

// pendingSales answers the query that reads a page of a game's sales that
// need a verdict. A sale the house removed (removed_at set) is never read. Of
// the rest a sale is pending by matchrun.PendingCondition, its last change
// being the house rewriting the title or stating a card number (updated_at);
// a newer datastore matters as a new set or a re-keyed product may change a
// verdict. With certs, where the grader tables exist, a sale whose
// certificate learnt something since its verdict is pending too
// (certPendingCondition). $4 reads every sale. $2 and $3 are the key of the
// last row already read. A sale's year is not stored, so it reads as 0, not
// stated. The grade label is the house's own (Alt's sale titles carry none;
// see slabtitle.Row). The certificate follows; the last column is the
// database's clock for the read (statement_timestamp(), see readAt).
func pendingSales(certs bool) string {
	return `
SELECT s.source, s.sale_id, s.title,
  coalesce(s.grader, ''), coalesce(s.grade, 0), coalesce(s.grade_label, ''),
  coalesce(s.card_number, ''), 0, coalesce(s.cert, ''), statement_timestamp()
FROM auctionsalemodel s
LEFT JOIN auctionmatchmodel m ON m.kind = 'sale' AND m.source = s.source AND m.item_id = s.sale_id
WHERE s.game = $1
  AND s.removed_at IS NULL
  AND (s.source, s.sale_id) > ($2, $3)
  AND ` + pendingCondition("s", certs) + `
ORDER BY s.source, s.sale_id
LIMIT $6`
}

// pendingLots answers the query that reads a page of a game's live lots that
// need a verdict, by the sales' rules (a lot has no removed_at). Only a lot
// still open is read: an ended lot is the sale's business. $4 reads every
// live lot; $2 and $3 are the key of the last row already read.
func pendingLots(certs bool) string {
	return `
SELECT l.source, l.lot_id, l.title,
  coalesce(l.grader, ''), coalesce(l.grade, 0), coalesce(l.grade_label, ''),
  coalesce(l.card_number, ''), coalesce(l.year, 0), coalesce(l.cert, ''), statement_timestamp()
FROM auctionlotmodel l
LEFT JOIN auctionmatchmodel m ON m.kind = 'lot' AND m.source = l.source AND m.item_id = l.lot_id
WHERE l.game = $1
  AND l.status = 'live' AND l.ends_at > now()
  AND (l.source, l.lot_id) > ($2, $3)
  AND ` + pendingCondition("l", certs) + `
ORDER BY l.source, l.lot_id
LIMIT $6`
}

// pendingCondition is matchrun.PendingCondition over the row's table aliased
// as given, and with certs the certificates' clause beside it.
func pendingCondition(alias string, certs bool) string {
	condition := matchrun.PendingCondition(alias + ".updated_at")
	if !certs {
		return condition
	}
	return "(" + condition + certPendingCondition(alias) + ")"
}

// The pending queries, without and with the certificates' clause.
var (
	pendingSalesQuery     = pendingSales(false)
	pendingSalesCertQuery = pendingSales(true)
	pendingLotsQuery      = pendingLots(false)
	pendingLotsCertQuery  = pendingLots(true)
)

// pendingQuery answers the pending query of a kind of row, with the
// certificates' clause when certs.
func pendingQuery(kind string, certs bool) (string, error) {
	switch {
	case kind == kindSale && certs:
		return pendingSalesCertQuery, nil
	case kind == kindSale:
		return pendingSalesQuery, nil
	case kind == kindLot && certs:
		return pendingLotsCertQuery, nil
	case kind == kindLot:
		return pendingLotsQuery, nil
	}
	return "", fmt.Errorf("no table holds rows of kind %q", kind)
}

// saveQuery upserts a batch in one statement: one array per column ($1 to
// $14, NULL where a verdict does not say), and the version ($15), datastore
// date ($16) and matched_at ($17, the clock at the page's read) all share. A
// stored verdict is replaced by matchrun.SaveCondition.
const saveQuery = `
INSERT INTO auctionmatchmodel AS m (
  kind, source, item_id, status, tcgplayer_product_id, printing, card_id, grader, grade, grade_label,
  method, reason, score, candidates, matcher_version, datastore_date, matched_at
)
SELECT v.kind, v.source, v.item_id, v.status, v.tcgplayer_product_id, v.printing, v.card_id,
       v.grader, v.grade, v.grade_label,
       v.method, v.reason, v.score, v.candidates, $15::text, $16::date, $17::timestamptz
FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::bigint[], $6::text[], $7::text[], $8::text[],
            $9::numeric[], $10::text[], $11::text[], $12::text[], $13::float8[], $14::jsonb[])
  AS v(kind, source, item_id, status, tcgplayer_product_id, printing, card_id, grader, grade, grade_label,
       method, reason, score, candidates)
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
  matched_at = EXCLUDED.matched_at
WHERE ` + matchrun.SaveCondition

// pruneLotsQuery removes a game's verdicts of lots no longer live, which the
// pending query never reads again and whose lots leave their table some
// months after they end. auctionmatchmodel has no game column and a source
// holds lots of several games, so a verdict is the game's ($1) when its lot
// is, and, once its lot has left the table, when its matcher version is of
// the game's family ($2, matchrun.VersionPattern: "pokemon-" and digits, so
// not a "pokemon-jp-1"). Another game's verdict is never removed, nor one
// whose lot is live.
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

// describe answers the kind of row named, matched with match, for
// matchrun: its pending query (with the certificates' clause where the grader
// tables are present), the save every kind shares, and for lots the removal
// of the verdicts of lots no longer live. Where they are present no page's
// read time is later than the certificates' (certs.readAt).
func describe(name string, match func(certRow) slabtitle.Verdict, read certs) (matchrun.Kind[certRow], error) {
	pending, err := pendingQuery(name, read.present)
	if err != nil {
		return matchrun.Kind[certRow]{}, err
	}
	var latest time.Time
	if read.present {
		latest = read.readAt
	}
	kind := matchrun.Kind[certRow]{
		Name: name, Plural: plural[name], Pending: pending, Scan: scanRow(name, latest),
		Key: func(row certRow) matchrun.Key { return rowKeyOf(row.Row) }, Match: match, Save: saveQuery,
	}
	if name == kindLot {
		kind.Prune = pruneLotsQuery
	}
	return kind, nil
}

// rowKeyOf names a row as the pending queries page it and its verdict is stored.
func rowKeyOf(row slabtitle.Row) matchrun.Key { return matchrun.Key{Source: row.Source, ID: row.ID} }

// scanRow answers the reader of a pending query's row of the kind given. Each
// row carries statement_timestamp() as its last column: the database's clock
// when the statement arrived, within the statement's own latency of the
// snapshot its rows were read from. now() would be the start of the
// transaction and clock_timestamp() the moment each row is produced; the
// three differ here only by that latency. The read time is taken from the
// rows, one value for the page. updated_at (the crawl stamps it with the
// database's now()) and matched_at come from the same server's clock, so
// clock skew cannot arise. A crawl transaction that began before the read and
// commits after it keeps an updated_at earlier than the read and is not
// caught; that window is one upsert batch's duration. A read time later than
// latest, when it is not the zero time, reads as latest: the clock at which
// the certificates were read (certs.readAt), so that what the graders learn
// after it is newer than the verdicts and pending on the next run. The same
// window holds for a lookup committed after that read and stamped before it.
func scanRow(kind string, latest time.Time) func(*sql.Rows, string) (certRow, time.Time, error) {
	return func(found *sql.Rows, game string) (certRow, time.Time, error) {
		row := certRow{Row: slabtitle.Row{Kind: kind, Game: game}}
		var readAt time.Time
		err := found.Scan(&row.Source, &row.ID, &row.Title, &row.Grader, &row.Grade, &row.GradeLabel, &row.Number,
			&row.Year, &row.Cert, &readAt)
		if !latest.IsZero() && readAt.After(latest) {
			readAt = latest
		}
		return row, readAt, err
	}
}
