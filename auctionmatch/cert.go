package auctionmatch

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// A slab's certificate is the grader's number for the copy. A sale or lot
// whose house states a grader and a certificate is placed by it too: the
// certificate's card is the one the grader's own record names, once that
// record's card is matched (gradercertmodel, gradercardmatchmodel, written by
// the newspaper's graders job and gradermatch), or else the card another sale
// or lot of the same certificate was matched to by its title. applyCert says
// how that card and the title's verdict meet. SPECIFICATIONS.md §2.8,
// "Certificates", has the rule.

// MethodCert is the method of a verdict its certificate decided.
const MethodCert = "cert"

// certSamples is how many of a pass's disagreeing rows its log names.
const certSamples = 20

// certKey names a certificate: the grader as the house wrote it, upper-cased
// and trimmed of spaces, and the number trimmed of spaces. Only spaces are
// trimmed, as PostgreSQL's trim() does, so the statements key a certificate
// as Go does. A number alone names no slab.
type certKey struct{ Grader, Cert string }

// keyOfCert answers the key of a grader and certificate, and whether both
// are stated.
func keyOfCert(grader, cert string) (certKey, bool) {
	key := certKey{Grader: strings.ToUpper(strings.Trim(grader, " ")), Cert: strings.Trim(cert, " ")}
	return key, key.Grader != "" && key.Cert != ""
}

// certCard is a certificate's card: the product and printing its verdict
// names (Printing "" where it names none), and the catalog's id.
type certCard struct {
	ProductID        int64
	Printing, CardID string
	// only is the row whose verdict alone this card was read from, the zero
	// value when it came from the grader or from several rows. That row is not
	// placed by it: its own earlier verdict says nothing new of its slab.
	only rowRef
}

// rowRef names a sale's or lot's verdict.
type rowRef struct{ kind, source, id string }

// certBook holds one game's certificates' cards.
type certBook map[certKey]certCard

// certRow is a pending row and the certificate its house states beside it.
type certRow struct {
	slabtitle.Row
	Cert string
}

// cardOf answers the row's certificate's card, and whether one is known.
func (b certBook) cardOf(row certRow) (certCard, bool) {
	key, stated := keyOfCert(row.Grader, row.Cert)
	if !stated {
		return certCard{}, false
	}
	card, found := b[key]
	if !found || card.only == (rowRef{kind: row.Kind, source: row.Source, id: row.ID}) {
		return certCard{}, false
	}
	return card, true
}

// agrees reports whether a placed title names the certificate's card: the
// same product, and the same printing where the certificate names one.
func (c certCard) agrees(title slabtitle.Verdict) bool {
	return title.ProductID == c.ProductID && (c.Printing == "" || c.Printing == title.Printing)
}

// applyCert answers what the title's verdict becomes beside its certificate's
// card (found false: none is known), and whether the two disagree. A title
// placed keeps its verdict, and disagrees where the card is another; a title
// left unplaced (ambiguous or unmatched) is placed by the certificate where
// it has no candidates or the card's product is one of them, and disagrees
// otherwise. A rejection stands: it is about the listing, not the card.
func applyCert(title slabtitle.Verdict, cert certCard, found bool) (out slabtitle.Verdict, disagrees bool) {
	if !found {
		return title, false
	}
	switch title.Status {
	case slabtitle.Matched:
		return title, !cert.agrees(title)
	case slabtitle.Ambiguous, slabtitle.Unmatched:
		if len(title.Candidates) > 0 && !slices.Contains(title.Candidates, cert.ProductID) {
			return title, true
		}
		out = title
		out.Status = slabtitle.Matched
		out.ProductID, out.CardID = cert.ProductID, cert.CardID
		if cert.Printing != "" {
			out.Printing = cert.Printing
		}
		out.Method, out.Reason, out.Candidates, out.Score = MethodCert, "", nil, 1
		return out, false
	}
	return title, false
}

// certTally matches a pass's rows by title, then by certificate, and counts
// where the two disagree, keeping the first certSamples of them for the log.
type certTally struct {
	book      certBook
	disagrees int
	samples   []string
}

// match answers the pass's matching function over matchTitle.
func (t *certTally) match(matchTitle func(slabtitle.Row) slabtitle.Verdict) func(certRow) slabtitle.Verdict {
	return func(row certRow) slabtitle.Verdict {
		title := matchTitle(row.Row)
		card, found := t.book.cardOf(row)
		out, disagrees := applyCert(title, card, found)
		if disagrees {
			t.disagrees++
			if len(t.samples) < certSamples {
				said := fmt.Sprint(title.ProductID)
				if title.Status != slabtitle.Matched {
					said = fmt.Sprintf("among %v", title.Candidates)
				}
				t.samples = append(t.samples, fmt.Sprintf("    %s %s: title %s, certificate %d", row.Source, row.ID,
					said, card.ProductID))
			}
		}
		return out
	}
}

// report logs the pass's disagreements under its counts: indented, so the
// command prints them without its prefix.
func (t *certTally) report(logf func(format string, args ...any)) {
	if logf == nil {
		return
	}
	logf("  %-28s %d", "cert disagrees", t.disagrees)
	for _, sample := range t.samples {
		logf("%s", sample)
	}
}

// GraderFamily is the family of matcher versions gradermatch stores a game's
// card verdicts under ("graders-pokemon").
func GraderFamily(game matcher.Game) string { return "graders-" + string(game) }

// graderTablesQuery asks which of the grader tables the certificates are read
// from are missing, and which of the rest the run's role may not read
// (has_table_privilege, of an oid that is NULL for a missing table, is NULL
// and names none): the newspaper creates them with its graders job, and a
// database without them, or a role not granted SELECT on them, is matched as
// before, by title alone, where a read would fail with SQLSTATE 42P01 or
// 42501. Each answer is the tables' names, comma separated, "" for none. Its
// third column is the database's clock before the certificates are read
// (certs.readAt).
const graderTablesQuery = `
SELECT coalesce(string_agg(t, ', ' ORDER BY n) FILTER (WHERE to_regclass(t) IS NULL), ''),
       coalesce(string_agg(t, ', ' ORDER BY n) FILTER (WHERE NOT has_table_privilege(to_regclass(t), 'SELECT')), ''),
       statement_timestamp()
FROM unnest(ARRAY['gradercertmodel', 'gradercardmodel', 'gradercardmatchmodel']) WITH ORDINALITY AS g(t, n)`

// heldCerts are the certificates of a game's ($1) sales and lots, keyed as
// keyOfCert keys them.
const heldCerts = `
WITH held AS (
  SELECT upper(trim(s.grader)) AS grader, trim(s.cert) AS cert FROM auctionsalemodel s
  WHERE s.game = $1 AND s.removed_at IS NULL AND trim(s.grader) <> '' AND trim(s.cert) <> ''
  UNION
  SELECT upper(trim(l.grader)), trim(l.cert) FROM auctionlotmodel l
  WHERE l.game = $1 AND trim(l.grader) <> '' AND trim(l.cert) <> ''
)`

// certCardsQuery reads the card of each certificate a game's ($1) rows hold
// that its grader found and whose card the grader's own record places: the
// certificate's gradercertmodel row is found, its card is of the game, and the
// card's verdict, of the game's graders' family ($2, GraderFamily) and made
// since the card last changed, is matched. A card of another game, or one
// whose game changed and still carries the old game's verdict (verdicts are
// never removed, and a game is not among the words that move changed_at), or
// a verdict older than the card, places nothing. gradercertmodel is joined on
// its key as stored: the graders job writes the grader lower-cased ("psa")
// and the number trimmed, so the primary key serves the join.
const certCardsQuery = heldCerts + `
SELECT h.grader, h.cert, v.tcgplayer_product_id, coalesce(v.printing, ''), coalesce(v.card_id, '')
FROM held h
JOIN gradercertmodel c ON c.grader = lower(h.grader) AND c.cert = h.cert
JOIN gradercardmodel g ON g.grader = c.grader AND g.card_ref = c.card_ref AND g.game = $1
JOIN gradercardmatchmodel v ON v.kind = 'card' AND v.source = c.grader AND v.item_id = c.card_ref
WHERE c.status = 'found' AND v.status = 'matched' AND v.tcgplayer_product_id IS NOT NULL
  AND substring(v.matcher_version from '^(.*)-[0-9]+$') = $2 AND v.matched_at >= g.changed_at`

// reusedCardsQuery reads, for each certificate a game's ($1) sales and lots
// hold, the card their verdicts placed it on by title (a sale the house
// removed aside), where those verdicts all name one product and printing; it
// answers how many verdicts did, and the kind and key of the one when one did.
const reusedCardsQuery = `
WITH placed AS (
  SELECT upper(trim(s.grader)) AS grader, trim(s.cert) AS cert, m.kind, m.source, m.item_id,
         m.tcgplayer_product_id AS product, coalesce(m.printing, '') AS printing, coalesce(m.card_id, '') AS card_id
  FROM auctionsalemodel s
  JOIN auctionmatchmodel m ON m.kind = 'sale' AND m.source = s.source AND m.item_id = s.sale_id
  WHERE s.game = $1 AND s.removed_at IS NULL AND trim(s.grader) <> '' AND trim(s.cert) <> ''
    AND m.status = 'matched' AND m.tcgplayer_product_id IS NOT NULL AND m.method IS DISTINCT FROM '` + MethodCert + `'
  UNION ALL
  SELECT upper(trim(l.grader)), trim(l.cert), m.kind, m.source, m.item_id,
         m.tcgplayer_product_id, coalesce(m.printing, ''), coalesce(m.card_id, '')
  FROM auctionlotmodel l
  JOIN auctionmatchmodel m ON m.kind = 'lot' AND m.source = l.source AND m.item_id = l.lot_id
  WHERE l.game = $1 AND trim(l.grader) <> '' AND trim(l.cert) <> ''
    AND m.status = 'matched' AND m.tcgplayer_product_id IS NOT NULL AND m.method IS DISTINCT FROM '` + MethodCert + `'
)
SELECT grader, cert, min(product), min(printing), min(card_id), count(*), min(kind), min(source), min(item_id)
FROM placed
GROUP BY grader, cert
HAVING count(DISTINCT product) = 1 AND count(DISTINCT printing) = 1`

// certPendingCondition is the pending queries' clause, the row's table
// aliased as given, that takes a row whose certificate learnt something since
// its verdict: its gradercertmodel row, or the verdict of the card that row
// names, is newer than the row's own matched_at. Only a verdict of the run's
// own version ($5, $8) against a datastore no more than a day newer than the
// run's ($7) is taken, one matchrun.SaveCondition lets the run replace: any
// other is pending by matchrun.PendingCondition already, or is kept by the
// save and would be read again on every run. It is sent only where the
// grader tables exist and the role may read them. gradercertmodel is read on
// its key as stored (lower-cased grader, trimmed number; certCardsQuery), so
// each row's test is one lookup on the primary key, not a scan.
func certPendingCondition(alias string) string {
	return `
       OR (substring(m.matcher_version from '^(.*)-[0-9]+$') = $5
           AND substring(m.matcher_version from '-([0-9]+)$')::numeric = $8
           AND m.datastore_date <= $7::date + 1
           AND trim(` + alias + `.grader) <> '' AND trim(` + alias + `.cert) <> ''
           AND EXISTS (
             SELECT 1 FROM gradercertmodel c
             LEFT JOIN gradercardmatchmodel v ON v.kind = 'card' AND v.source = c.grader AND v.item_id = c.card_ref
             WHERE c.grader = lower(trim(` + alias + `.grader)) AND c.cert = trim(` + alias + `.cert)
               AND (c.looked_up_at > m.matched_at OR v.matched_at > m.matched_at)))`
}

// certs is what a run reads of its certificates before its first page.
type certs struct {
	book certBook
	// present is whether the grader tables exist and the role may read them.
	present bool
	// why says, where they are not present, why the certificates were not
	// read: which tables are missing and which the role may not read.
	why string
	// readAt is the database's clock before the book was read. A pass with
	// the grader tables stamps no verdict later than it: a certificate looked
	// up, or a card matched, after it is not in the book, and a verdict stamped
	// later would hide it from the pending clause for good.
	readAt time.Time
}

// loadCerts reads one game's certificates' cards from db, by the game's
// stored name and its graders' family (GraderFamily). It first asks whether
// the grader tables exist and may be read, and the clock; where one is
// missing or may not be read it sends nothing more, knows no certificate and
// says why, so a run matches as it did before certificates were read. With
// them it reads the cards the graders place, one a certificate, then, for the
// certificates they do not, the card other rows' title verdicts agree on.
func loadCerts(ctx context.Context, db *sql.DB, game, family string) (certs, error) {
	var read certs
	var missing, denied string
	err := db.QueryRowContext(ctx, graderTablesQuery).Scan(&missing, &denied, &read.readAt)
	if err != nil {
		return certs{}, fmt.Errorf("auctionmatch: looking for the certificate tables: %w", err)
	}
	read.book = certBook{}
	var why []string
	if missing != "" {
		why = append(why, "the database has no "+missing)
	}
	if denied != "" {
		why = append(why, "the database role may not read "+denied)
	}
	read.present, read.why = len(why) == 0, strings.Join(why, "; ")
	if !read.present {
		return read, nil
	}
	book := read.book
	err = eachRow(ctx, db, certCardsQuery, []any{game, family}, func(found *sql.Rows) error {
		var key certKey
		var card certCard
		err := found.Scan(&key.Grader, &key.Cert, &card.ProductID, &card.Printing, &card.CardID)
		if err != nil {
			return err
		}
		book[key] = card
		return nil
	})
	if err != nil {
		return certs{}, fmt.Errorf("auctionmatch: reading the graders' certificates: %w", err)
	}
	err = eachRow(ctx, db, reusedCardsQuery, []any{game}, func(found *sql.Rows) error {
		var key certKey
		var card certCard
		var verdicts int64
		var from rowRef
		err := found.Scan(&key.Grader, &key.Cert, &card.ProductID, &card.Printing, &card.CardID, &verdicts,
			&from.kind, &from.source, &from.id)
		if err != nil {
			return err
		}
		if _, placed := book[key]; placed {
			return nil
		}
		if verdicts == 1 {
			card.only = from
		}
		book[key] = card
		return nil
	})
	if err != nil {
		return certs{}, fmt.Errorf("auctionmatch: reading the certificates other rows placed: %w", err)
	}
	return read, nil
}

// eachRow runs query with args ($1, the game, first) and hands each row to
// read.
func eachRow(ctx context.Context, db *sql.DB, query string, args []any, read func(*sql.Rows) error) error {
	found, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer found.Close()
	for found.Next() {
		err = read(found)
		if err != nil {
			return err
		}
	}
	return found.Err()
}
