package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/mtgban/go-mtgban/ebaymatch"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// The report reads ebaylistingmodel, ebayproductmodel and ebaymatchmodel, and
// under -kind sealed ebaysealedlistingmodel, and writes nothing.

// reportCountsQuery counts the verdicts of a game's live listings, and of the
// products those listings name, by kind, status and reason. A live listing
// with no verdict, or only a stale one (a verdict older than the title's or
// the record's last change; SPECIFICATIONS.md §2.9, "When a row is matched
// again"), counts as "not matched yet"; the same freshness
// reportEffectiveQuery applies, so the two sections agree.
const reportCountsQuery = `
SELECT kind, status, reason, count(*) FROM (
  SELECT 'listing' AS kind, coalesce(m.status, 'not matched yet') AS status, coalesce(m.reason, '') AS reason
  FROM ebaylistingmodel l
  LEFT JOIN ebaymatchmodel m ON m.kind = 'listing' AND m.item_id = l.item_id
    AND m.matched_at >= l.title_changed_at
  WHERE l.game = $1 AND l.status = 'live'
  UNION ALL
  SELECT 'product', coalesce(m.status, 'not matched yet'), coalesce(m.reason, '')
  FROM ebayproductmodel p
  LEFT JOIN ebaymatchmodel m ON m.kind = 'product' AND m.item_id = p.epid
    AND (p.record_changed_at IS NULL OR m.matched_at >= p.record_changed_at)
  WHERE p.game = $1
    AND EXISTS (SELECT 1 FROM ebaylistingmodel l WHERE l.epid = p.epid AND l.status = 'live')
) counted
GROUP BY 1, 2, 3
ORDER BY 1, 4 DESC, 2, 3`

// reportSealedQuery counts the sealed verdicts of a game's live sealed
// listings by status and reason, in reportCountsQuery's columns: a live sealed
// listing with no verdict, or only one made before its title last changed,
// counts as "not matched yet".
const reportSealedQuery = `
SELECT 'sealed', coalesce(m.status, 'not matched yet'), coalesce(m.reason, ''), count(*)
FROM ebaysealedlistingmodel l
LEFT JOIN ebaymatchmodel m ON m.kind = 'sealed' AND m.item_id = l.item_id
  AND m.matched_at >= l.title_changed_at
WHERE l.game = $1 AND l.status = 'live'
GROUP BY 1, 2, 3
ORDER BY 4 DESC, 2, 3`

// reportEffectiveQuery reads each live listing of a game with its listing
// verdict (one made since the title last changed) and its product's verdict
// (one made since the record last changed, or any when the product has no
// record time), both through LEFT JOINs: a missing one reads as NULLs, which
// ebaymatch.Scan answers as not found. The columns are the title, then
// the listing's verdict, then the product's, in ebaymatch.VerdictColumns's
// order.
var reportEffectiveQuery = `
SELECT l.title, ` + ebaymatch.VerdictColumns("lm") + `, ` + ebaymatch.VerdictColumns("pm") + `
FROM ebaylistingmodel l
LEFT JOIN ebaymatchmodel lm ON lm.kind = 'listing' AND lm.item_id = l.item_id AND lm.matched_at >= l.title_changed_at
LEFT JOIN ebayproductmodel p ON p.epid = l.epid
LEFT JOIN ebaymatchmodel pm ON pm.kind = 'product'
  AND pm.item_id = l.epid AND (p.record_changed_at IS NULL OR pm.matched_at >= p.record_changed_at)
WHERE l.game = $1 AND l.status = 'live'`

// reportTitles is how many titles the report lists.
const reportTitles = 50

// reportLine is how many verdicts of a kind ended one way.
type reportLine struct {
	kind, status, reason string
	count                int
}

// titleCount is a title and how many live listings carry it.
type titleCount struct {
	title string
	count int
}

// reasonCount is a reason a listing has no effective match, or the route of
// one it has (route), and how many.
type reasonCount struct {
	why   string
	count int
}

// reportData is what the report prints.
type reportData struct {
	lines []reportLine
	// live is the live listings read; effective those with an effective
	// match, and routes them by route; none the others, by why. Both most
	// frequent first.
	live, effective int
	routes, none    []reasonCount
	titles          []titleCount // the commonest titles of listings with none, most frequent first
}

// queryReport counts the game's verdicts, reads its live listings one at a
// time to count those with an effective match, and lists the titles that most
// often end without a card.
func queryReport(ctx context.Context, db *sql.DB, game string) (reportData, error) {
	var data reportData
	var err error
	data.lines, err = readLines(ctx, db, reportCountsQuery, game)
	if err != nil {
		return data, err
	}

	found, err := db.QueryContext(ctx, reportEffectiveQuery, game)
	if err != nil {
		return data, err
	}
	defer found.Close()
	return tally(found, data)
}

// querySealedReport counts the sealed verdicts of the game's live sealed
// listings by status and reason.
func querySealedReport(ctx context.Context, db *sql.DB, game string) ([]reportLine, error) {
	return readLines(ctx, db, reportSealedQuery, game)
}

// readLines runs a counting query for a game, whose columns are a kind, a
// status, a reason and a count, and answers its rows, closed before it returns.
func readLines(ctx context.Context, db *sql.DB, query, game string) ([]reportLine, error) {
	counts, err := db.QueryContext(ctx, query, game)
	if err != nil {
		return nil, err
	}
	defer counts.Close()
	var lines []reportLine
	for counts.Next() {
		var line reportLine
		err = counts.Scan(&line.kind, &line.status, &line.reason, &line.count)
		if err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	return lines, counts.Err()
}

// rowReader is the part of *sql.Rows tally reads.
type rowReader interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

// tally reads the rows of reportEffectiveQuery one at a time, combines each
// listing's two verdicts with ebaymatch.Effective, and adds the counts to
// data. Only the distinct titles of listings with no match are kept.
func tally(rows rowReader, data reportData) (reportData, error) {
	none, routes := map[string]int{}, map[string]int{}
	titles := map[string]int{}
	for rows.Next() {
		var (
			title              string
			listing, product   ebaymatch.Verdict
			haveL, haveP       bool
			listingT, productT []any
			finishL, finishP   func() (bool, error)
		)
		listingT, finishL = ebaymatch.Scan(&listing)
		productT, finishP = ebaymatch.Scan(&product)
		targets := append(append([]any{&title}, listingT...), productT...)
		err := rows.Scan(targets...)
		if err != nil {
			return data, err
		}
		haveL, err = finishL()
		if err != nil {
			return data, err
		}
		haveP, err = finishP()
		if err != nil {
			return data, err
		}
		var lp, pp *ebaymatch.Verdict
		if haveL {
			lp = &listing
		}
		if haveP {
			pp = &product
		}
		data.live++
		_, why, ok := ebaymatch.Effective(lp, pp)
		if ok {
			data.effective++
			routes[route(listing, pp)]++
			continue
		}
		none[why]++
		titles[title]++
	}
	err := rows.Err()
	if err != nil {
		return data, err
	}
	data.none, data.routes = byCount(none), byCount(routes)
	for title, n := range titles {
		data.titles = append(data.titles, titleCount{title, n})
	}
	slices.SortFunc(data.titles, func(a, b titleCount) int {
		if a.count != b.count {
			return b.count - a.count
		}
		return compareStrings(a.title, b.title)
	})
	if len(data.titles) > reportTitles {
		data.titles = data.titles[:reportTitles]
	}
	return data, nil
}

// route answers how an effective match was made: on the listing's own title,
// with what its product's verdict says beside it ("product rejected
// language"), or through the product's verdict, by its method, with why the
// title alone did not.
func route(listing ebaymatch.Verdict, product *ebaymatch.Verdict) string {
	if listing.Status == slabtitle.Matched {
		if product == nil {
			return "own title; no product verdict"
		}
		return "own title; product " + said(*product)
	}
	return "product " + product.Method + "; listing " + said(listing)
}

// said is a verdict's status and reason.
func said(v ebaymatch.Verdict) string {
	return strings.TrimSpace(string(v.Status) + " " + v.Reason)
}

// byCount answers the counts, most frequent first.
func byCount(counts map[string]int) []reasonCount {
	out := make([]reasonCount, 0, len(counts))
	for why, n := range counts {
		out = append(out, reasonCount{why, n})
	}
	slices.SortFunc(out, func(a, b reasonCount) int {
		if a.count != b.count {
			return b.count - a.count
		}
		return compareStrings(a.why, b.why)
	})
	return out
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func report(ctx context.Context, d *deps, dsn, stored string) error {
	db, err := d.open(dsn)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer db.Close()
	data, err := d.report(ctx, db, stored)
	if err != nil {
		return err
	}
	if len(data.lines) == 0 && data.live == 0 {
		fmt.Fprintf(d.out, "%snothing stored for %s: no live listings\n", logPrefix, stored)
		return nil
	}
	fmt.Fprintf(d.out, "%s%s verdicts by kind, status and reason (listings: the live ones)\n", logPrefix, stored)
	printLines(d.out, data.lines)
	share := 0.0
	if data.live > 0 {
		share = 100 * float64(data.effective) / float64(data.live)
	}
	fmt.Fprintf(d.out, "%slive listings with an effective match: %d of %d (%.1f%%)\n", logPrefix,
		data.effective, data.live, share)
	for _, route := range data.routes {
		fmt.Fprintf(d.out, "  %6d  %s\n", route.count, route.why)
	}
	fmt.Fprintf(d.out, "%slive listings with none, by why\n", logPrefix)
	for _, none := range data.none {
		fmt.Fprintf(d.out, "  %-16s %d\n", none.why, none.count)
	}
	fmt.Fprintf(d.out, "%stitles that most often end without a card\n", logPrefix)
	for _, title := range data.titles {
		fmt.Fprintf(d.out, "  %4d  %s\n", title.count, title.title)
	}
	return nil
}

// printLines prints the counts of verdicts by kind, status and reason.
func printLines(out io.Writer, lines []reportLine) {
	for _, line := range lines {
		fmt.Fprintf(out, "  %-8s %-16s %-20s %d\n", line.kind, line.status, line.reason, line.count)
	}
}

// reportSealed prints the sealed verdicts of the game's live sealed listings
// by status and reason.
func reportSealed(ctx context.Context, d *deps, dsn, stored string) error {
	db, err := d.open(dsn)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer db.Close()
	lines, err := d.sealedReport(ctx, db, stored)
	if err != nil {
		return err
	}
	if len(lines) == 0 {
		fmt.Fprintf(d.out, "%snothing stored for %s: no live sealed listings\n", logPrefix, stored)
		return nil
	}
	fmt.Fprintf(d.out, "%s%s sealed verdicts by status and reason (the live sealed listings)\n", logPrefix, stored)
	printLines(d.out, lines)
	return nil
}
