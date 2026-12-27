package main

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/mtgban/go-mtgban/auctionmatch"
	"github.com/mtgban/go-mtgban/gradermatch"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// The report reads gradercardmodel and gradercardmatchmodel and writes
// nothing. The verdict table has no game column: a game's verdicts are those
// of its cards (by the card's game) whose matcher version is in the game's
// family ("graders-<game>-<n>"), as SPECIFICATIONS.md §2.10 says readers must
// take them.

// reportCountsQuery counts the verdicts of a game's cards by grader, status
// and reason. A card with no verdict of the game's family (any count), or
// only one made before the card last changed, counts as "not matched yet".
// It does not apply the pending query's version and datastore tests, so a
// verdict of an older version still counts as its status. $2 is the family's
// LIKE pattern.
const reportCountsQuery = `
SELECT c.grader, coalesce(m.status, 'not matched yet'), coalesce(m.reason, ''), count(*)
FROM gradercardmodel c
LEFT JOIN gradercardmatchmodel m ON m.kind = 'card' AND m.source = c.grader AND m.item_id = c.card_ref
  AND m.matcher_version LIKE $2 AND m.matched_at >= c.changed_at
WHERE c.game = $1
GROUP BY 1, 2, 3
ORDER BY 1, 4 DESC, 2, 3`

// reportSetsQuery counts the cards a current verdict of the game's family
// did not place ($3 is the matched status) by grader and set name: the
// worklist for new entries in data/set_names.json.
const reportSetsQuery = `
SELECT c.grader, coalesce(c.set_name, ''), count(*)
FROM gradercardmodel c
JOIN gradercardmatchmodel m ON m.kind = 'card' AND m.source = c.grader AND m.item_id = c.card_ref
  AND m.matcher_version LIKE $2 AND m.matched_at >= c.changed_at
WHERE c.game = $1 AND m.status <> $3
GROUP BY 1, 2
ORDER BY 3 DESC, 1, 2
LIMIT ` + reportSetLimit

// reportSetLimit is how many set names the report lists.
const reportSetLimit = "50"

// reportLine is how many cards of a grader ended one way.
type reportLine struct {
	grader, status, reason string
	count                  int
}

// setCount is how many cards of a grader, under one set name, no verdict
// placed.
type setCount struct {
	grader, set string
	count       int
}

// reportData is what the report prints.
type reportData struct {
	lines []reportLine
	sets  []setCount
}

// familyPattern is the LIKE pattern of every matcher version of a game's
// graders' verdicts.
func familyPattern(game matcher.Game) string {
	family, _, err := slabtitle.SplitVersion(gradermatch.Version(game))
	if err != nil {
		return ""
	}
	return likeEscaped(family) + "-%"
}

// likeEscaped writes s for a LIKE pattern so that it matches itself: the
// backslash, the default escape character, and _ and % are escaped.
func likeEscaped(s string) string {
	return strings.NewReplacer(`\`, `\\`, `_`, `\_`, `%`, `\%`).Replace(s)
}

// queryReport counts the game's verdicts and lists the set names that most
// often end without a card.
func queryReport(ctx context.Context, db *sql.DB, game matcher.Game) (reportData, error) {
	stored, _ := auctionmatch.StoredName(game)
	pattern := familyPattern(game)
	var data reportData
	counts, err := db.QueryContext(ctx, reportCountsQuery, stored, pattern)
	if err != nil {
		return data, err
	}
	defer counts.Close()
	for counts.Next() {
		var line reportLine
		err = counts.Scan(&line.grader, &line.status, &line.reason, &line.count)
		if err != nil {
			return data, err
		}
		data.lines = append(data.lines, line)
	}
	err = counts.Err()
	if err != nil {
		return data, err
	}

	sets, err := db.QueryContext(ctx, reportSetsQuery, stored, pattern, string(slabtitle.Matched))
	if err != nil {
		return data, err
	}
	defer sets.Close()
	for sets.Next() {
		var set setCount
		err = sets.Scan(&set.grader, &set.set, &set.count)
		if err != nil {
			return data, err
		}
		data.sets = append(data.sets, set)
	}
	return data, sets.Err()
}

func report(ctx context.Context, d *deps, dsn string, game matcher.Game, stored string) error {
	db, err := d.open(dsn)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer db.Close()
	data, err := d.report(ctx, db, game)
	if err != nil {
		return err
	}
	if len(data.lines) == 0 {
		fmt.Fprintf(d.out, "%snothing stored for %s: no graders' cards\n", logPrefix, stored)
		return nil
	}
	fmt.Fprintf(d.out, "%s%s verdicts by grader, status and reason\n", logPrefix, stored)
	for _, line := range data.lines {
		fmt.Fprintf(d.out, "  %-8s %-16s %-20s %d\n", line.grader, line.status, line.reason, line.count)
	}
	fmt.Fprintf(d.out, "%sset names of the cards that most often end without a card\n", logPrefix)
	for _, set := range data.sets {
		fmt.Fprintf(d.out, "  %4d  %s  %s\n", set.count, set.grader, strings.TrimSpace(set.set))
	}
	return nil
}
