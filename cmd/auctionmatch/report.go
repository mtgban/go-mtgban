package main

import (
	"context"
	"database/sql"
	"slices"
)

// The kinds of row, as auctionmatchmodel.kind stores them.
const (
	kindSale = "sale"
	kindLot  = "lot"
)

// The report reads auctionsalemodel, auctionlotmodel and auctionmatchmodel and writes nothing.

// reportCountsQuery counts a game's rows by kind, source and outcome: its
// sales not removed when $2, its live lots when $3 (the rows the pending
// queries read).
const reportCountsQuery = `
SELECT kind, source, status, reason, count(*) FROM (
  SELECT 'sale' AS kind, s.source, coalesce(m.status, 'not matched yet') AS status, coalesce(m.reason, '') AS reason
  FROM auctionsalemodel s
  LEFT JOIN auctionmatchmodel m ON m.kind = 'sale' AND m.source = s.source AND m.item_id = s.sale_id
  WHERE $2 AND s.game = $1 AND s.removed_at IS NULL
  UNION ALL
  SELECT 'lot' AS kind, l.source, coalesce(m.status, 'not matched yet'), coalesce(m.reason, '')
  FROM auctionlotmodel l
  LEFT JOIN auctionmatchmodel m ON m.kind = 'lot' AND m.source = l.source AND m.item_id = l.lot_id
  WHERE $3 AND l.game = $1 AND l.status = 'live' AND l.ends_at > now()
) counted
GROUP BY 1, 2, 3, 4
ORDER BY 1 DESC, 2, 5 DESC`

// reportTitlesQuery lists the titles that most often end without a card for
// a reason a new alias or reject phrase could settle, each with its kind, so
// a lot and the sale it became are not one title counted twice. $2 and $3
// pick sales and live lots as in reportCountsQuery.
const reportTitlesQuery = `
SELECT kind, title, count(*) FROM (
  SELECT 'sale' AS kind, s.title
  FROM auctionsalemodel s
  JOIN auctionmatchmodel m ON m.kind = 'sale' AND m.source = s.source AND m.item_id = s.sale_id
  WHERE $2 AND s.game = $1 AND s.removed_at IS NULL
    AND (m.status IN ('unmatched', 'ambiguous') OR m.reason = 'no_set_overlap')
  UNION ALL
  SELECT 'lot' AS kind, l.title
  FROM auctionlotmodel l
  JOIN auctionmatchmodel m ON m.kind = 'lot' AND m.source = l.source AND m.item_id = l.lot_id
  WHERE $3 AND l.game = $1 AND l.status = 'live' AND l.ends_at > now()
    AND (m.status IN ('unmatched', 'ambiguous') OR m.reason = 'no_set_overlap')
) titles
GROUP BY 1, 2
ORDER BY 3 DESC, 2, 1
LIMIT $4`

const reportTitles = 50

// reportLine is how many of a source's sales, or of its lots, ended one way.
type reportLine struct {
	kind, source, status, reason string
	count                        int
}

// titleCount is a title and how many unmatched rows of one kind carry it.
type titleCount struct {
	kind, title string
	count       int
}

// reportKinds answers whether the kinds given take in sales and lots: the
// report queries' $2 and $3.
func reportKinds(kinds []string) (sales, lots bool) {
	return slices.Contains(kinds, kindSale), slices.Contains(kinds, kindLot)
}

// queryReport counts the game's rows of the kinds given, and lists the titles that most often end without a card.
func queryReport(ctx context.Context, db *sql.DB, game string, kinds []string) ([]reportLine, []titleCount, error) {
	sales, lots := reportKinds(kinds)
	counts, err := db.QueryContext(ctx, reportCountsQuery, game, sales, lots)
	if err != nil {
		return nil, nil, err
	}
	defer counts.Close()
	var lines []reportLine
	for counts.Next() {
		var line reportLine
		err = counts.Scan(&line.kind, &line.source, &line.status, &line.reason, &line.count)
		if err != nil {
			return nil, nil, err
		}
		lines = append(lines, line)
	}
	err = counts.Err()
	if err != nil {
		return nil, nil, err
	}

	found, err := db.QueryContext(ctx, reportTitlesQuery, game, sales, lots, reportTitles)
	if err != nil {
		return nil, nil, err
	}
	defer found.Close()
	var titles []titleCount
	for found.Next() {
		var title titleCount
		err = found.Scan(&title.kind, &title.title, &title.count)
		if err != nil {
			return nil, nil, err
		}
		titles = append(titles, title)
	}
	return lines, titles, found.Err()
}
