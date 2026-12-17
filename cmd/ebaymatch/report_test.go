package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/ebaymatch"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// fakeConnector is a database/sql driver that answers the report's effective
// query with canned rows and everything else with none.
type fakeConnector struct {
	rows  [][]driver.Value
	cols  int
	asked []string
}

func (c *fakeConnector) Connect(context.Context) (driver.Conn, error) { return &fakeConn{c}, nil }
func (c *fakeConnector) Driver() driver.Driver                        { return nil }

type fakeConn struct{ c *fakeConnector }

func (f *fakeConn) Prepare(query string) (driver.Stmt, error) { return &fakeStmt{f.c, query}, nil }
func (f *fakeConn) Close() error                              { return nil }
func (f *fakeConn) Begin() (driver.Tx, error)                 { return nil, errors.New("no transactions") }

type fakeStmt struct {
	c     *fakeConnector
	query string
}

func (s *fakeStmt) Close() error  { return nil }
func (s *fakeStmt) NumInput() int { return -1 }
func (s *fakeStmt) Exec([]driver.Value) (driver.Result, error) {
	return nil, errors.New("the report writes nothing")
}
func (s *fakeStmt) Query([]driver.Value) (driver.Rows, error) {
	s.c.asked = append(s.c.asked, s.query)
	if strings.Contains(s.query, "SELECT l.title") {
		return &fakeRows{rows: s.c.rows, cols: s.c.cols}, nil
	}
	return &fakeRows{cols: 4}, nil
}

type fakeRows struct {
	rows [][]driver.Value
	cols int
	next int
}

func (r *fakeRows) Columns() []string {
	names := make([]string, r.cols)
	for i := range names {
		names[i] = fmt.Sprintf("c%d", i)
	}
	return names
}
func (r *fakeRows) Close() error { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.next >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.next])
	r.next++
	return nil
}

// verdictValues is a verdict as the columns ebaymatch.VerdictColumns lists
// them; nil is the row a LEFT JOIN did not find.
func verdictValues(v *ebaymatch.Verdict) []driver.Value {
	if v == nil {
		return make([]driver.Value, 16)
	}
	var candidates driver.Value
	if len(v.Candidates) > 0 {
		candidates = fmt.Sprint("[", strings.Trim(strings.ReplaceAll(fmt.Sprint(v.Candidates), " ", ","), "[]"), "]")
	}
	var product driver.Value
	if v.ProductID != 0 {
		product = v.ProductID
	}
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	return []driver.Value{v.Kind, v.ItemID, string(v.Status), product, v.Printing, v.CardID, v.Grader, v.Grade,
		v.GradeLabel, v.Method, v.Reason, v.Score, candidates, slabtitle.PokemonMarketVersion, day, day}
}

func effectiveRow(title string, listing, product *ebaymatch.Verdict) []driver.Value {
	return append(append([]driver.Value{title}, verdictValues(listing)...), verdictValues(product)...)
}

func slab(id string, status slabtitle.Status, product int64, reason string) *ebaymatch.Verdict {
	return &ebaymatch.Verdict{Kind: "listing", ItemID: id, Status: status, ProductID: product, Reason: reason,
		Grader: "PSA", Grade: 9, GradeLabel: "MINT 9"}
}

func productVerdict(epid string, id int64) *ebaymatch.Verdict {
	return &ebaymatch.Verdict{Kind: "product", ItemID: epid, Status: slabtitle.Matched, ProductID: id,
		Method: "product_record"}
}

func TestReportCountsEffectiveMatches(t *testing.T) {
	noSlab := slab("4", slabtitle.Matched, 10, "")
	noSlab.Grader, noSlab.Grade = "", 0
	c := &fakeConnector{cols: 33, rows: [][]driver.Value{
		// Matched on its own title.
		effectiveRow("Invented Dragon 4/102 PSA 9", slab("1", slabtitle.Matched, 10, ""), nil),
		// Matched, but eBay's product names another card.
		effectiveRow("Invented Mismatch 5/102 PSA 9", slab("2", slabtitle.Matched, 10, ""), productVerdict("e1", 11)),
		// Title unreadable, eBay's product settles it.
		effectiveRow("Invented Rescue PSA 9", slab("3", slabtitle.Unmatched, 0, "no_card"), productVerdict("e2", 12)),
		// Matched but no slab read.
		effectiveRow("Invented Raw Card 4/102", noSlab, nil),
		// Refused whatever the product says.
		effectiveRow("Invented Spanish Card PSA 9", slab("5", slabtitle.Rejected, 0, "language"), productVerdict("e3", 13)),
		// Matched on its own title beside a record refused as Japanese.
		effectiveRow("Invented Japanese Record 6/102 PSA 9", slab("6", slabtitle.Matched, 10, ""),
			&ebaymatch.Verdict{Kind: "product", ItemID: "e4", Status: slabtitle.Rejected, Reason: "language"}),
		// Title unreadable, settled by listings that agree.
		effectiveRow("Invented Agreed PSA 9", slab("7", slabtitle.Unmatched, 0, "no_card"),
			&ebaymatch.Verdict{Kind: "product", ItemID: "e5", Status: slabtitle.Matched, ProductID: 14,
				Method: "listings_agree"}),
		// No verdict at all, twice the same title.
		effectiveRow("Invented Unknown Lot", nil, nil),
		effectiveRow("Invented Unknown Lot", nil, nil),
	}}
	db := sql.OpenDB(c)
	defer db.Close()

	data, err := queryReport(context.Background(), db, "Pokemon")
	if err != nil {
		t.Fatal(err)
	}
	if data.live != 9 || data.effective != 4 {
		t.Errorf("live %d effective %d, want 9 and 4", data.live, data.effective)
	}
	wantRoutes := []reasonCount{{"own title; no product verdict", 1}, {"own title; product rejected language", 1},
		{"product listings_agree; listing unmatched no_card", 1}, {"product product_record; listing unmatched no_card", 1}}
	if fmt.Sprint(data.routes) != fmt.Sprint(wantRoutes) {
		t.Errorf("routes %v, want %v", data.routes, wantRoutes)
	}
	wantNone := []reasonCount{{ebaymatch.NoMatchUnmatched, 2}, {ebaymatch.NoMatchMismatch, 1},
		{ebaymatch.NoMatchNoSlab, 1}, {ebaymatch.NoMatchRefused, 1}}
	if fmt.Sprint(data.none) != fmt.Sprint(wantNone) {
		t.Errorf("reasons %v, want %v", data.none, wantNone)
	}
	if len(data.titles) == 0 || data.titles[0] != (titleCount{"Invented Unknown Lot", 2}) {
		t.Errorf("titles %v, want the repeated one first", data.titles)
	}
	for _, title := range data.titles {
		if strings.Contains(title.title, "Dragon") || strings.Contains(title.title, "Rescue") {
			t.Errorf("%q ends with a card but is listed as without one", title.title)
		}
	}
	if len(c.asked) != 2 {
		t.Errorf("%d queries, want the counts and the listings", len(c.asked))
	}
}

func TestReportListsAtMostReportTitles(t *testing.T) {
	c := &fakeConnector{cols: 33}
	for i := range reportTitles + 10 {
		c.rows = append(c.rows, effectiveRow(fmt.Sprintf("Invented Title %03d", i), nil, nil))
	}
	db := sql.OpenDB(c)
	defer db.Close()
	data, err := queryReport(context.Background(), db, "Pokemon")
	if err != nil {
		t.Fatal(err)
	}
	if len(data.titles) != reportTitles || data.live != reportTitles+10 {
		t.Errorf("%d titles, %d live; want %d and %d", len(data.titles), data.live, reportTitles, reportTitles+10)
	}
}

// squash turns every run of whitespace into one space, so a shape test does
// not depend on where the query wraps.
func squash(query string) string { return strings.Join(strings.Fields(query), " ") }

func TestAListingWithNoEpidIsReadOnItsOwnVerdict(t *testing.T) {
	// A NULL epid joins no product: the product's columns come back NULL.
	c := &fakeConnector{cols: 33, rows: [][]driver.Value{
		effectiveRow("Invented No Epid PSA 9", slab("1", slabtitle.Matched, 10, ""), nil),
	}}
	db := sql.OpenDB(c)
	defer db.Close()
	data, err := queryReport(context.Background(), db, "Pokemon")
	if err != nil || data.live != 1 || data.effective != 1 {
		t.Errorf("live %d effective %d err %v, want 1, 1, nil", data.live, data.effective, err)
	}
}

func TestBothVerdictsAreReadOnlyWhileFresh(t *testing.T) {
	for _, want := range []string{
		"LEFT JOIN ebayproductmodel p ON p.epid = l.epid",
		"AND pm.item_id = l.epid AND (p.record_changed_at IS NULL OR pm.matched_at >= p.record_changed_at)",
		"AND lm.matched_at >= l.title_changed_at",
	} {
		if !strings.Contains(squash(reportEffectiveQuery), squash(want)) {
			t.Errorf("reportEffectiveQuery lacks %q", want)
		}
	}
	for _, want := range []string{
		"AND m.matched_at >= l.title_changed_at",
		"AND (p.record_changed_at IS NULL OR m.matched_at >= p.record_changed_at)",
	} {
		if !strings.Contains(reportCountsQuery, want) {
			t.Errorf("reportCountsQuery lacks %q", want)
		}
	}
}

func TestTheEffectiveQueryJoinsBothVerdictsAndFiltersOnTheGame(t *testing.T) {
	for _, want := range []string{
		"SELECT l.title, lm.kind, lm.item_id,",
		", pm.kind, pm.item_id,",
		"LEFT JOIN ebaymatchmodel lm ON lm.kind = 'listing' AND lm.item_id = l.item_id",
		"WHERE l.game = $1 AND l.status = 'live'",
	} {
		if !strings.Contains(squash(reportEffectiveQuery), want) {
			t.Errorf("reportEffectiveQuery lacks %q", want)
		}
	}
	for _, want := range []string{"WHERE l.game = $1 AND l.status = 'live'", "WHERE p.game = $1", "GROUP BY 1, 2, 3"} {
		if !strings.Contains(reportCountsQuery, want) {
			t.Errorf("reportCountsQuery lacks %q", want)
		}
	}
}

// The sealed report counts the live sealed listings of the game by their
// sealed verdict, fresh only (made since the title last changed), and reads
// nothing of the graded tables or verdicts.
func TestTheSealedReportCountsLiveSealedListingsByFreshVerdict(t *testing.T) {
	query := squash(reportSealedQuery)
	for _, want := range []string{
		"SELECT 'sealed', coalesce(m.status, 'not matched yet'), coalesce(m.reason, ''), count(*)",
		"FROM ebaysealedlistingmodel l",
		"LEFT JOIN ebaymatchmodel m ON m.kind = 'sealed' AND m.item_id = l.item_id AND m.matched_at >= l.title_changed_at",
		"WHERE l.game = $1 AND l.status = 'live'",
		"GROUP BY 1, 2, 3",
	} {
		if !strings.Contains(query, want) {
			t.Errorf("reportSealedQuery lacks %q", want)
		}
	}
	for _, unwanted := range []string{"ebaylistingmodel", "ebayproductmodel", "'listing'", "'product'"} {
		if strings.Contains(query, unwanted) {
			t.Errorf("reportSealedQuery names %s", unwanted)
		}
	}
	c := &fakeConnector{}
	db := sql.OpenDB(c)
	defer db.Close()
	lines, err := querySealedReport(context.Background(), db, "Pokemon")
	if err != nil || len(lines) != 0 || len(c.asked) != 1 || c.asked[0] != reportSealedQuery {
		t.Errorf("lines %v err %v asked %q, want the sealed query asked once", lines, err, c.asked)
	}
}
