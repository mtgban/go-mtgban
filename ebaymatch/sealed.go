package ebaymatch

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/mtgban/go-mtgban/auctionmatch"
	"github.com/mtgban/go-mtgban/internal/matchrun"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/sealedtitle"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// ebaysealedlistingmodel is the newspaper's table of sealed listings, created
// by its eBay job beside ebaylistingmodel and with its columns, plus the
// segment the listing was found under ("Pokemon/boxes"); it is only read
// here. Its verdicts are kind sealed in ebaymatchmodel, which no reader of
// the listing or product verdicts selects.

// pendingSealedQuery reads a page of a game's live sealed listings that need a
// verdict, by the listings' rules (pendingListingsQuery): matchrun's
// PendingCondition, the last change being the title's (title_changed_at), $3
// the id of the last row read and $2 named only so that the statement takes
// matchrun's eight arguments. A sealed listing is read as its title and its
// segment, which the table holds on every row (coalesced only as a guard).
// The last column is the database's clock for the read (readClock).
var pendingSealedQuery = `
SELECT l.item_id, l.title, coalesce(l.segment, ''), ` + readClock + `
FROM ebaysealedlistingmodel l
LEFT JOIN ebaymatchmodel m ON m.kind = 'sealed' AND m.item_id = l.item_id
WHERE l.game = $1
  AND l.status = 'live'
  AND $2::text IS NOT NULL AND l.item_id > $3
  AND ` + matchrun.PendingCondition("l.title_changed_at") + `
ORDER BY l.item_id
LIMIT $6`

// pruneSealedQuery removes the sealed verdicts, of the game's family of
// sealed matcher versions ($2, matchrun.VersionPattern), whose sealed listing
// row the crawl has deleted; a gone listing keeps its row, and its verdict
// with it. $1 (the game) is named only so that the statement takes
// matchrun.PruneArgs's two arguments.
const pruneSealedQuery = `
DELETE FROM ebaymatchmodel m
WHERE $1::text IS NOT NULL
  AND m.kind = 'sealed'
  AND m.matcher_version ~ $2
  AND NOT EXISTS (SELECT 1 FROM ebaysealedlistingmodel l WHERE l.item_id = m.item_id)`

// sealedKind describes the sealed listings for matchrun, matched with match;
// they are saved through the shared save, and the prune removes the verdicts
// of sealed listings no longer stored.
func sealedKind(match func(sealedtitle.Row) slabtitle.Verdict) matchrun.Kind[sealedtitle.Row] {
	return matchrun.Kind[sealedtitle.Row]{
		Name: KindSealed, Plural: "sealed listings", Pending: pendingSealedQuery, Scan: scanSealed,
		Key:   func(row sealedtitle.Row) matchrun.Key { return matchrun.Key{Source: source, ID: row.ID} },
		Match: match, Save: saveQuery, Prune: pruneSealedQuery, PruneOf: "sealed listings no longer stored",
	}
}

// scanSealed reads a row of pendingSealedQuery and the read's clock.
func scanSealed(found *sql.Rows, _ string) (sealedtitle.Row, time.Time, error) {
	var row sealedtitle.Row
	var readAt time.Time
	err := found.Scan(&row.ID, &row.Title, &row.Segment, &readAt)
	return row, readAt, err
}

// RunSealed matches one game's stored sealed listings in db with m and saves
// their verdicts, of kind sealed, under sealedtitle.Version(game); it opens
// and closes nothing. It is the listings' pass (Run) over the sealed table:
// the pending rows page by page through matchrun, then, unless DryRun, the
// removal of the verdicts of sealed listings the crawl deleted, scoped by the
// game's sealed version family. datastoreDate is the datastore's own date,
// stored on each verdict. opts.Kinds is ignored. A game outside
// sealedtitle.Games(), no database or no matcher is refused before the
// database is touched; a cancelled ctx stops the run between batches with the
// counts so far.
func RunSealed(ctx context.Context, db *sql.DB, game matcher.Game, m *sealedtitle.Matcher, datastoreDate time.Time,
	opts Options) (Counts, error) {
	if db == nil {
		return Counts{}, errors.New("ebaymatch: no database")
	}
	version := sealedtitle.Version(game)
	if version == "" {
		return Counts{}, fmt.Errorf("ebaymatch: game %q has no sealed reading", game)
	}
	stored, known := auctionmatch.StoredName(game)
	if !known {
		return Counts{}, fmt.Errorf("ebaymatch: game %q of the sealed pass is not stored by the newspaper", game)
	}
	if m == nil {
		return Counts{}, errors.New("ebaymatch: no sealed matcher")
	}
	var counts Counts
	err := matchrun.RunKind(ctx, db, sealedKind(m.Match), stored, version, datastoreDate,
		matchrun.Options{All: opts.All, DryRun: opts.DryRun, Batch: opts.Batch, Log: opts.Log}, &counts)
	return counts, err
}
