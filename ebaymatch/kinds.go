package ebaymatch

import (
	"database/sql"
	"time"

	"github.com/mtgban/go-mtgban/internal/matchrun"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// The tables are the newspaper database's, created by its eBay job:
// ebaylistingmodel holds one listing per row and ebayproductmodel one eBay
// product (an epid) per row, both only read here; ebaymatchmodel holds one
// verdict per row and is the only table written. There is one source, so the
// verdict's key is (kind, item_id): a listing's item id, or a product's epid.

// source is the source every eBay row is keyed under, in the pages the
// pending statements read and in the save's source array, which the save
// takes but does not store.
const source = "ebay"

// readClock is the clock each read selects as its last column, which the
// verdicts made from the read are stamped with (matched_at): five minutes
// before the statement began, longer than any crawl statement runs. The
// crawl's upsert sets title_changed_at to its own statement's start and
// commits later, so a read beginning in between still sees the old title; at
// the statement's own clock its verdict would read as made after the change
// and never be redone. The cost: a title changed less than five minutes
// before a run is matched again by the next run.
const readClock = "statement_timestamp() - interval '5 minutes'"

// pendingListingsQuery reads a page of a game's live listings that need a
// verdict, by auctionmatch's version-order rules: no verdict, one from another
// family of matcher versions than $5 or a lower count than $8, or, from the
// same version, one made against an older datastore than $7 or, on the same
// datastore, before the listing's title or epid last changed
// (title_changed_at; SPECIFICATIONS.md §2.9, "When a row is matched again").
// A listing seen again or repriced is not read again. A gone listing is not
// read, and its verdict stays. $4 reads every live listing; $3 is the id of
// the last row read, from which the page starts on the primary key ($2, its
// source, is always ebay or "" and is named only so that the statement takes
// matchrun's eight arguments). A listing is read as its title alone: no
// stated grader, grade, number or year. The last column is the database's
// clock for the read (readClock).
const pendingListingsQuery = `
SELECT 'ebay', l.item_id, l.title, '', 0, '', 0, ` + readClock + `
FROM ebaylistingmodel l
LEFT JOIN ebaymatchmodel m ON m.kind = 'listing' AND m.item_id = l.item_id
WHERE l.game = $1
  AND l.status = 'live'
  AND $2::text IS NOT NULL AND l.item_id > $3
  AND ($4 OR m.item_id IS NULL
       OR substring(m.matcher_version from '^(.*)-[0-9]+$') IS DISTINCT FROM $5
       OR substring(m.matcher_version from '-([0-9]+)$')::numeric < $8
       OR (substring(m.matcher_version from '-([0-9]+)$')::numeric = $8
           AND (m.datastore_date < $7 OR (m.datastore_date = $7 AND m.matched_at < l.title_changed_at))))
ORDER BY l.item_id
LIMIT $6`

// pendingProductsQuery reads a page of a game's products that have a record
// (card_number is not null) and a live listing, and need a verdict: the
// listings' rules, with the record's last change (record_changed_at) in place
// of the title's. Each field of the record reads as "" when eBay stated none.
// The last column is the database's clock for the read (readClock).
const pendingProductsQuery = `
SELECT p.epid, coalesce(p.title, ''), coalesce(p.card_number, ''), coalesce(p.set_name, ''),
  coalesce(p.card_name, ''), coalesce(p.finish, ''), coalesce(p.language, ''),
  ` + readClock + `
FROM ebayproductmodel p
LEFT JOIN ebaymatchmodel m ON m.kind = 'product' AND m.item_id = p.epid
WHERE p.game = $1
  AND p.card_number IS NOT NULL
  AND EXISTS (SELECT 1 FROM ebaylistingmodel l WHERE l.epid = p.epid AND l.status = 'live')
  AND $2::text IS NOT NULL AND p.epid > $3
  AND ($4 OR m.item_id IS NULL
       OR substring(m.matcher_version from '^(.*)-[0-9]+$') IS DISTINCT FROM $5
       OR substring(m.matcher_version from '-([0-9]+)$')::numeric < $8
       OR (substring(m.matcher_version from '-([0-9]+)$')::numeric = $8
           AND (m.datastore_date < $7 OR (m.datastore_date = $7 AND m.matched_at < p.record_changed_at))))
ORDER BY p.epid
LIMIT $6`

// productGroupsQuery reads, whole, the game's products with no record ($1)
// and a live listing, each with its live listings grouped by the product and
// printing their verdicts name: only a matched verdict that is not stale
// counts, made since the listing's title last changed, by the run's matcher
// version ($2) and on the run's datastore ($3) or a newer one
// (SPECIFICATIONS.md §2.9, "Product verdicts"). The listing pass of the same
// run has just brought the rest up to date; a run of the products alone after
// a version bump finds the old listing verdicts stale. Each group counts its
// listings and their distinct titles; card_id, kept for inspection only, is
// the least of the group's. The live listings with no such verdict make one
// group of NULLs, so a product none of whose listings is matched still has a
// row. The products' own verdicts are not read: theirs are worked out every
// run.
// The last column is the database's clock for the read (readClock).
const productGroupsQuery = `
SELECT p.epid, m.tcgplayer_product_id, m.printing, min(m.card_id), count(*), count(DISTINCT l.title),
  ` + readClock + `
FROM ebayproductmodel p
JOIN ebaylistingmodel l ON l.epid = p.epid AND l.status = 'live'
LEFT JOIN ebaymatchmodel m ON m.kind = 'listing' AND m.item_id = l.item_id
  AND m.status = 'matched' AND m.matched_at >= l.title_changed_at
  AND m.matcher_version = $2::text AND m.datastore_date >= $3::date
WHERE p.game = $1
  AND p.card_number IS NULL
GROUP BY p.epid, m.tcgplayer_product_id, m.printing
ORDER BY p.epid, m.tcgplayer_product_id, m.printing`

// saveQuery is auctionmatch's save for ebaymatchmodel: one statement over one
// array per column, the source array ($2) taken but not stored, so that it
// takes matchrun.SaveArgs's 19 arguments. A stored verdict of a higher count
// of the same family ($18, $19), or of the same version made against a newer
// datastore, is kept; any other is replaced, the same version's included, so
// a re-match finding the same answer is no longer pending.
const saveQuery = `
INSERT INTO ebaymatchmodel AS m (
  kind, item_id, status, tcgplayer_product_id, printing, card_id, grader, grade, grade_label,
  method, reason, score, candidates, matcher_version, datastore_date, matched_at
)
SELECT v.kind, v.item_id, v.status, v.tcgplayer_product_id, v.printing, v.card_id,
       v.grader, v.grade, v.grade_label,
       v.method, v.reason, v.score, v.candidates, $15::text, $16::date, $17::timestamptz
FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::bigint[], $6::text[], $7::text[], $8::text[],
            $9::numeric[], $10::text[], $11::text[], $12::text[], $13::float8[], $14::jsonb[])
  AS v(kind, source, item_id, status, tcgplayer_product_id, printing, card_id, grader, grade, grade_label,
       method, reason, score, candidates)
ON CONFLICT (kind, item_id) DO UPDATE SET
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
WHERE substring(m.matcher_version from '^(.*)-[0-9]+$') IS DISTINCT FROM $18
   OR substring(m.matcher_version from '-([0-9]+)$')::numeric < $19
   OR (substring(m.matcher_version from '-([0-9]+)$')::numeric = $19 AND m.datastore_date <= $16::date)`

// pruneListingsQuery removes the listing verdicts, of the game's family of
// matcher versions ($2, matchrun.VersionPattern), whose listing row the crawl
// has deleted. A gone listing keeps its row for a while, and its verdict with
// it. A deleted listing's game is not known, so the version family scopes
// the removal; $1 (the game) is named only so that the statement takes
// matchrun.PruneArgs's two arguments.
const pruneListingsQuery = `
DELETE FROM ebaymatchmodel m
WHERE $1::text IS NOT NULL
  AND m.kind = 'listing'
  AND m.matcher_version ~ $2
  AND NOT EXISTS (SELECT 1 FROM ebaylistingmodel l WHERE l.item_id = m.item_id)`

// pruneProductsQuery removes the product verdicts, of the game's family of
// matcher versions, of the products no live listing names; the product's row
// stays, and its verdict is made again when a live listing names it.
const pruneProductsQuery = `
DELETE FROM ebaymatchmodel m
WHERE $1::text IS NOT NULL
  AND m.kind = 'product'
  AND m.matcher_version ~ $2
  AND NOT EXISTS (SELECT 1 FROM ebaylistingmodel l WHERE l.epid = m.item_id AND l.status = 'live')`

// listingKind describes the listings for matchrun, matched with match; its
// prune removes the verdicts of listings no longer stored (a gone listing
// keeps its verdict).
func listingKind(match func(slabtitle.Row) slabtitle.Verdict) matchrun.Kind[slabtitle.Row] {
	return matchrun.Kind[slabtitle.Row]{
		Name: KindListing, Plural: "listings", Pending: pendingListingsQuery, Scan: scanListing,
		Key:   func(row slabtitle.Row) matchrun.Key { return matchrun.Key{Source: source, ID: row.ID} },
		Match: match, Save: saveQuery, Prune: pruneListingsQuery, PruneOf: "listings no longer stored",
	}
}

// productKind describes the products with a record for matchrun, matched
// with match. It has no Prune: the product prune follows the products
// without a record (fromListingsKind).
func productKind(match func(slabtitle.ProductRow) slabtitle.Verdict) matchrun.Kind[slabtitle.ProductRow] {
	return matchrun.Kind[slabtitle.ProductRow]{
		Name: KindProduct, Plural: "products with a record", Pending: pendingProductsQuery, Scan: scanProduct,
		Key: func(row slabtitle.ProductRow) matchrun.Key {
			return matchrun.Key{Source: source, ID: row.ID}
		},
		Match: match, Save: saveQuery,
	}
}

// groupedProduct is a product without a record and the verdict its live
// listings gave it (fromListings), as the groups read worked it out.
type groupedProduct struct {
	Key     matchrun.Key
	Verdict slabtitle.Verdict
}

// fromListingsKind describes the products without a record for
// matchrun.RunStore. They are read by productGroupsQuery, once, into a
// groupsStore, so the kind has no Pending or Scan, and its Match answers the
// verdict already worked out. Its prune removes the verdicts of products no
// live listing names, with or without a record, after both product passes.
func fromListingsKind() matchrun.Kind[groupedProduct] {
	return matchrun.Kind[groupedProduct]{
		Name: KindProduct, Plural: "products without a record",
		Key:   func(row groupedProduct) matchrun.Key { return row.Key },
		Match: func(row groupedProduct) slabtitle.Verdict { return row.Verdict },
		Save:  saveQuery, Prune: pruneProductsQuery, PruneOf: "products no live listing names",
	}
}

// scanListing reads a row of pendingListingsQuery and the read's clock.
func scanListing(found *sql.Rows, game string) (slabtitle.Row, time.Time, error) {
	row := slabtitle.Row{Kind: KindListing, Game: game}
	var readAt time.Time
	err := found.Scan(&row.Source, &row.ID, &row.Title, &row.Grader, &row.Grade, &row.Number, &row.Year, &readAt)
	return row, readAt, err
}

// scanProduct reads a row of pendingProductsQuery and the read's clock.
func scanProduct(found *sql.Rows, _ string) (slabtitle.ProductRow, time.Time, error) {
	var row slabtitle.ProductRow
	var readAt time.Time
	err := found.Scan(&row.ID, &row.Title, &row.Number, &row.Set, &row.Name, &row.Finish, &row.Language, &readAt)
	return row, readAt, err
}
