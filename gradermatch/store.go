package gradermatch

import (
	"database/sql"
	"time"

	"github.com/mtgban/go-mtgban/internal/matchrun"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// The tables are the newspaper database's, created by its graders job:
// gradercardmodel holds one card a grader lists per row, keyed (grader,
// card_ref), and is only read here; gradercardmatchmodel holds one verdict
// per card, keyed (kind, source, item_id) as auctionmatchmodel is, with kind
// "card", source the grader and item_id the card_ref, and is the only table
// written.

// kindCard is the kind gradercardmatchmodel.kind stores a card's verdict
// under.
const kindCard = "card"

// pendingQuery reads a page of a game's cards that need a verdict, by
// matchrun.PendingCondition, a card's last change being one of the words its
// title is written from (changed_at). $4 reads every card. $2 and $3 are the
// key of the last card read. A year the grader does not state reads as 0. The
// last column is the database's clock for the read (statement_timestamp(), as
// auctionmatch's).
var pendingQuery = `
SELECT c.grader, c.card_ref, coalesce(c.set_name, ''), coalesce(c.name, ''), coalesce(c.card_number, ''),
  coalesce(c.year, 0), coalesce(c.variant, ''), coalesce(c.description, ''), coalesce(c.language, ''),
  statement_timestamp()
FROM gradercardmodel c
LEFT JOIN gradercardmatchmodel m ON m.kind = 'card' AND m.source = c.grader AND m.item_id = c.card_ref
WHERE c.game = $1
  AND (c.grader, c.card_ref) > ($2, $3)
  AND ` + matchrun.PendingCondition("c.changed_at") + `
ORDER BY c.grader, c.card_ref
LIMIT $6`

// saveQuery upserts a batch in one statement, as auctionmatch's save does
// into its own table: one array per column ($1 to $14, NULL where a verdict
// does not say), and the version ($15), datastore date ($16) and matched_at
// ($17, the clock at the page's read) all share. A stored verdict is replaced
// by matchrun.SaveCondition.
const saveQuery = `
INSERT INTO gradercardmatchmodel AS m (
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

// describe answers the cards, matched with match, for matchrun: the pending
// query and the save. No removal follows the pass: no verdict is pruned.
func describe(match func(slabtitle.Row) slabtitle.Verdict) matchrun.Kind[Card] {
	return matchrun.Kind[Card]{
		Name: kindCard, Plural: "cards", Pending: pendingQuery, Scan: scanCard,
		Key:   func(c Card) matchrun.Key { return matchrun.Key{Source: c.Grader, ID: c.Ref} },
		Match: func(c Card) slabtitle.Verdict { return verdictOf(match, c) },
		Save:  saveQuery,
	}
}

// scanCard reads one card of the pending query, read for the game given (its
// stored name), and the read's clock.
func scanCard(found *sql.Rows, game string) (Card, time.Time, error) {
	c := Card{Game: game}
	var readAt time.Time
	err := found.Scan(&c.Grader, &c.Ref, &c.SetName, &c.Name, &c.Number, &c.Year, &c.Variant, &c.Description,
		&c.Language, &readAt)
	return c, readAt, err
}
