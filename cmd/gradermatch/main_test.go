package main

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"

	"github.com/mtgban/go-mtgban/auctionmatch"
	"github.com/mtgban/go-mtgban/gradermatch"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// stubMatcher stands in for the game's title matcher, which the command only
// hands on.
type stubMatcher struct{}

func (stubMatcher) Match(slabtitle.Row) slabtitle.Verdict { return slabtitle.Verdict{} }

// fake records what the command asked of the database, the datastore and the
// package's run.
type fake struct {
	loads     [][2]string
	matches   []matchCall
	matchErr  error
	logLines  func(opts gradermatch.Options)
	opened    int
	reported  []matcher.Game
	reportErr error
	data      reportData
}

type matchCall struct {
	game  matcher.Game
	date  time.Time
	opts  gradermatch.Options
	m     slabtitle.Matcher
	dbNil bool
}

// datastoreDay is the meta.date the harness's datastore states.
var datastoreDay = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func harness(f *fake, dsn string) (*deps, *bytes.Buffer) {
	out := &bytes.Buffer{}
	return &deps{
		getenv: func(name string) string {
			if name == "AUCTION_DSN" {
				return dsn
			}
			return ""
		},
		// sql.Open connects lazily, so no database is reached.
		open: func(string) (*sql.DB, error) {
			f.opened++
			return sql.Open("postgres", "postgres://nobody@127.0.0.1:1/none")
		},
		load: func(game, path string) (slabtitle.Matcher, time.Time, error) {
			f.loads = append(f.loads, [2]string{game, path})
			return stubMatcher{}, datastoreDay, nil
		},
		match: func(_ context.Context, db *sql.DB, game matcher.Game, m slabtitle.Matcher, date time.Time,
			opts gradermatch.Options) (gradermatch.Result, error) {
			f.matches = append(f.matches, matchCall{game: game, date: date, opts: opts, m: m, dbNil: db == nil})
			if f.logLines != nil {
				f.logLines(opts)
			}
			return gradermatch.Result{}, f.matchErr
		},
		report: func(_ context.Context, _ *sql.DB, game matcher.Game) (reportData, error) {
			f.reported = append(f.reported, game)
			return f.data, f.reportErr
		},
		out: out,
	}, out
}

func TestMatchLoadsTheDatastoreAndRuns(t *testing.T) {
	f := &fake{}
	d, out := harness(f, "postgres://x")
	code := run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if want := [][2]string{{"pokemon", "p.json"}}; !slices.Equal(f.loads, want) {
		t.Errorf("loads %v, want %v", f.loads, want)
	}
	if len(f.matches) != 1 {
		t.Fatalf("%d runs, want 1", len(f.matches))
	}
	call := f.matches[0]
	if call.game != matcher.GamePokemon || !call.date.Equal(datastoreDay) || call.dbNil || call.m == nil {
		t.Errorf("game %q date %v database nil %v matcher %v", call.game, call.date, call.dbNil, call.m)
	}
	got := call.opts
	if got.All || got.DryRun || got.Batch != 1000 || got.Log == nil {
		t.Errorf("options %+v", got)
	}
}

func TestMatchRunsEveryStoredGame(t *testing.T) {
	for _, game := range slabtitle.Games() {
		f := &fake{}
		d, out := harness(f, "postgres://x")
		code := run(context.Background(), []string{"match", "-game", string(game), "-datastore", "m.json"}, d)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", game, code, out)
		}
		if len(f.matches) != 1 || f.matches[0].game != game {
			t.Errorf("%s: runs %+v, want one of the game", game, f.matches)
		}
	}
}

func TestTheFlagsReachTheRun(t *testing.T) {
	f := &fake{}
	d, out := harness(f, "postgres://x")
	args := []string{"match", "-game", "magic", "-datastore", "m.json", "-all", "-dry-run", "-batch", "7"}
	code := run(context.Background(), args, d)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	got := f.matches[0].opts
	if !got.All || !got.DryRun || got.Batch != 7 {
		t.Errorf("options %+v", got)
	}
}

func TestTheRunsLogIsPrintedWithThePrefixAndTheCountsIndented(t *testing.T) {
	f := &fake{}
	f.logLines = func(opts gradermatch.Options) {
		opts.Log("%s: %d %s matched with %s (%s)", "Magic", 5, "cards", "graders-magic-1", "saved")
		opts.Log("  %-28s %d", "unmatched", 5)
	}
	d, out := harness(f, "postgres://x")
	code := run(context.Background(), []string{"match", "-game", "magic", "-datastore", "m.json"}, d)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	want := "[GRADERMATCH] Magic: 5 cards matched with graders-magic-1 (saved)\n  unmatched                    5\n"
	if out.String() != want {
		t.Errorf("output %q, want %q", out, want)
	}
}

func TestAGameWithoutATitleMatcherIsRefused(t *testing.T) {
	for _, game := range []string{"", "fleshandblood", "nonsense"} {
		f := &fake{}
		d, out := harness(f, "postgres://x")
		code := run(context.Background(), []string{"match", "-game", game, "-datastore", "m.json"}, d)
		if code != 2 || len(f.loads) != 0 || !strings.Contains(out.String(), "magic") {
			t.Errorf("-game %q: exit %d, %d loads, output %s; want 2, none and the games listed", game, code,
				len(f.loads), out)
		}
	}
}

func TestMissingDSNIsAnError(t *testing.T) {
	for _, args := range [][]string{
		{"match", "-game", "magic", "-datastore", "m.json"},
		{"report", "-game", "magic"},
	} {
		f := &fake{}
		d, out := harness(f, "")
		code := run(context.Background(), args, d)
		if code != 1 || len(f.loads) != 0 || f.opened != 0 {
			t.Errorf("%v: exit %d, %d loads, %d opened; want 1 and nothing touched", args, code, len(f.loads), f.opened)
		}
		if !strings.Contains(out.String(), "AUCTION_DSN") {
			t.Errorf("%v: the message does not name the variable: %s", args, out)
		}
	}
}

func TestAFailureExitsOneAndPrintsTheError(t *testing.T) {
	f := &fake{matchErr: errors.New("interrupted after 2 cards matched (all saved): context canceled")}
	d, out := harness(f, "postgres://x")
	code := run(context.Background(), []string{"match", "-game", "magic", "-datastore", "m.json"}, d)
	if code != 1 || !strings.Contains(out.String(), "[GRADERMATCH] interrupted after 2 cards matched") {
		t.Errorf("exit %d, output %s", code, out)
	}

	f = &fake{}
	d, _ = harness(f, "postgres://x")
	d.load = func(string, string) (slabtitle.Matcher, time.Time, error) {
		return nil, time.Time{}, errors.New("no such file")
	}
	code = run(context.Background(), []string{"match", "-game", "magic", "-datastore", "m.json"}, d)
	if code != 1 || len(f.matches) != 0 {
		t.Errorf("a datastore error: exit %d, %d runs; want 1 and none", code, len(f.matches))
	}

	d, out = harness(f, "postgres://x")
	d.open = func(string) (*sql.DB, error) { return nil, errors.New("connection refused") }
	code = run(context.Background(), []string{"match", "-game", "magic", "-datastore", "m.json"}, d)
	if code != 1 || !strings.Contains(out.String(), "connection refused") {
		t.Errorf("a database error: exit %d, output %s", code, out)
	}

	f = &fake{reportErr: errors.New("permission denied")}
	d, out = harness(f, "postgres://x")
	code = run(context.Background(), []string{"report", "-game", "magic"}, d)
	if code != 1 || !strings.Contains(out.String(), "permission denied") {
		t.Errorf("a report error: exit %d, output %s", code, out)
	}
}

func TestAnErrorNeverShowsTheDSN(t *testing.T) {
	const dsn = "postgres://secret-user:secret-pass@db.invalid/x"
	for _, args := range [][]string{
		{"match", "-game", "magic", "-datastore", "m.json"},
		{"report", "-game", "magic"},
	} {
		// The driver echoes the string it could not open.
		f := &fake{}
		d, out := harness(f, dsn)
		d.open = func(got string) (*sql.DB, error) { return nil, errors.New("cannot open " + got) }
		code := run(context.Background(), args, d)
		if code != 1 || strings.Contains(out.String(), "secret") || !strings.Contains(out.String(), "<dsn>") {
			t.Errorf("%v: open failure: exit %d, output %s", args, code, out)
		}
		// A run or report error that carries the string.
		f = &fake{matchErr: errors.New("dial " + dsn + ": refused"), reportErr: errors.New("dial " + dsn + ": refused")}
		d, out = harness(f, dsn)
		code = run(context.Background(), args, d)
		if code != 1 || strings.Contains(out.String(), "secret") || !strings.Contains(out.String(), "<dsn>") {
			t.Errorf("%v: later failure: exit %d, output %s", args, code, out)
		}
	}
}

func TestUsageErrorsExitTwoAndHelpExitsZero(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want int
	}{
		{nil, 2},
		{[]string{"polish"}, 2},
		{[]string{"match", "-game", "magic"}, 2},
		{[]string{"match", "-game", "magic", "-datastore", "m.json", "-batch", "0"}, 2},
		{[]string{"match", "-nonsense"}, 2},
		{[]string{"match", "-game", "magic", "-datastore", "m.json", "-kind", "sale"}, 2},
		{[]string{"match", "-game", "magic", "-datastore", "m.json", "card", "-dry-run"}, 2},
		{[]string{"match", "-h"}, 0},
	} {
		f := &fake{}
		d, _ := harness(f, "postgres://x")
		code := run(context.Background(), tt.args, d)
		if code != tt.want || len(f.matches) != 0 {
			t.Errorf("%v: exit %d, %d runs; want %d and none", tt.args, code, len(f.matches), tt.want)
		}
	}
}

func TestTheUsageStatesTheExitCodes(t *testing.T) {
	d, out := harness(&fake{}, "x")
	run(context.Background(), nil, d)
	if !strings.Contains(out.String(), "exit 0, 1 on a failure, 2 on a usage error") {
		t.Errorf("usage: %s", out)
	}
}

func TestEveryTitleGameIsStored(t *testing.T) {
	for _, game := range slabtitle.Games() {
		_, known := auctionmatch.StoredName(game)
		if !known || gradermatch.Version(game) == "" {
			t.Errorf("%s has a title matcher but no stored name or no graders' version", game)
		}
	}
}

func TestReportPrintsTheCountsAndTheUnplacedSets(t *testing.T) {
	f := &fake{data: reportData{
		lines: []reportLine{{"cgc", "matched", "", 7}, {"cgc", "unmatched", "no_set", 3}, {"cgc", "not matched yet", "", 1}},
		sets:  []setCount{{"cgc", "Invented Set", 2}},
	}}
	d, out := harness(f, "postgres://x")
	code := run(context.Background(), []string{"report", "-game", "onepiece"}, d)
	if code != 0 || !slices.Equal(f.reported, []matcher.Game{matcher.GameOnePiece}) {
		t.Fatalf("exit %d, reported %v: %s", code, f.reported, out)
	}
	for _, want := range []string{
		"[GRADERMATCH] One-Piece verdicts by grader, status and reason",
		"cgc      unmatched        no_set               3",
		"[GRADERMATCH] set names of the cards that most often end without a card",
		"     2  cgc  Invented Set",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if f.opened != 1 {
		t.Errorf("%d databases opened, want 1", f.opened)
	}
}

func TestAnEmptyReportIsNotAFailure(t *testing.T) {
	f := &fake{}
	d, out := harness(f, "postgres://x")
	code := run(context.Background(), []string{"report", "-game", "magic"}, d)
	if code != 0 || !strings.Contains(out.String(), "nothing stored") {
		t.Errorf("exit %d: %s", code, out)
	}
}

// The report's queries read the game's cards and the verdicts of its family,
// by the stored name and the family's pattern.
func TestTheReportQueriesTakeTheGameAndItsVersionFamily(t *testing.T) {
	for _, query := range []string{reportCountsQuery, reportSetsQuery} {
		for _, want := range []string{"FROM gradercardmodel c", "c.game = $1", "m.matcher_version LIKE $2",
			"m.matched_at >= c.changed_at"} {
			if !strings.Contains(query, want) {
				t.Errorf("a report query lacks %q:\n%s", want, query)
			}
		}
	}
	if got := familyPattern(matcher.GameOnePiece); got != "graders-onepiece-%" {
		t.Errorf("pattern %q, want graders-onepiece-%%", got)
	}
}

// undefinedTable is a database whose every statement fails as PostgreSQL does
// for a table that does not exist: the message names relation.
type undefinedTable struct {
	relation   string
	statements int
}

func (u *undefinedTable) Connect(context.Context) (driver.Conn, error) { return &undefinedConn{u}, nil }
func (u *undefinedTable) Driver() driver.Driver                        { return nil }

type undefinedConn struct{ u *undefinedTable }

func (c *undefinedConn) fail() error {
	c.u.statements++
	return &pq.Error{Code: "42P01", Message: `relation "` + c.u.relation + `" does not exist`}
}
func (c *undefinedConn) Prepare(string) (driver.Stmt, error) { return nil, c.fail() }
func (*undefinedConn) Close() error                          { return nil }
func (*undefinedConn) Begin() (driver.Tx, error)             { return nil, errors.New("no transactions") }
func (c *undefinedConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return nil, c.fail()
}
func (c *undefinedConn) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	return nil, c.fail()
}

// Only a missing gradercardmodel, the table the graders job creates first,
// is "not there yet"; any other missing table is a failure, reported.
func TestOnlyAMissingCardTableExitsZero(t *testing.T) {
	for _, tt := range []struct {
		relation string
		want     int
	}{
		{"gradercardmodel", 0},
		{"public.gradercardmodel", 0},
		{"gradercardmatchmodel", 1},
		{"somethingelse", 1},
	} {
		for _, args := range [][]string{
			{"match", "-game", "magic", "-datastore", "m.json"},
			{"report", "-game", "magic"},
		} {
			u := &undefinedTable{relation: tt.relation}
			f := &fake{}
			d, out := harness(f, "postgres://x")
			d.open = func(string) (*sql.DB, error) { return sql.OpenDB(u), nil }
			d.match = gradermatch.Run
			d.report = queryReport
			code := run(context.Background(), args, d)
			notice := strings.Contains(out.String(), "[GRADERMATCH] the graders' tables are not there yet")
			if code != tt.want || notice != (tt.want == 0) {
				t.Errorf("%v with %s missing: exit %d, output %s; want exit %d", args, tt.relation, code, out, tt.want)
			}
			if tt.want == 1 && !strings.Contains(out.String(), tt.relation) {
				t.Errorf("%v with %s missing: the error is not printed: %s", args, tt.relation, out)
			}
			if u.statements == 0 {
				t.Errorf("%v: no statement reached the database, the test proves nothing", args)
			}
		}
	}
}

// Any other database error still fails the run, a wrapped one too.
func TestGraderTablesMissingReadsTheCardTableOnly(t *testing.T) {
	for _, err := range []error{
		&pq.Error{Code: "42501", Message: "permission denied for table gradercardmodel"},
		&pq.Error{Code: "42P01", Message: `relation "gradercardmatchmodel" does not exist`},
		&pq.Error{Code: "42P01", Message: `relation "xgradercardmodel" does not exist`},
		&pq.Error{Code: "42703", Message: `relation "gradercardmodel" does not exist`},
		fmt.Errorf("reading cards: %w", &pq.Error{Code: "42703", Message: "column does not exist"}),
		errors.New(`relation "gradercardmodel" does not exist`),
	} {
		if graderTablesMissing(err) {
			t.Errorf("%v counted as the card table missing", err)
		}
	}
	wrapped := fmt.Errorf("reading cards after 0 matched: %w",
		&pq.Error{Code: "42P01", Message: `relation "gradercardmodel" does not exist`})
	if !graderTablesMissing(wrapped) {
		t.Error("a wrapped undefined_table of gradercardmodel was not recognised")
	}
}

func TestFamilyPatternEscapesLikeCharacters(t *testing.T) {
	if got := familyPattern(matcher.GameOnePiece); got != `graders-onepiece-%` {
		t.Errorf("pattern %q", got)
	}
	if got := likeEscaped(`a_b%c\d`); got != `a\_b\%c\\d` {
		t.Errorf("escaped %q", got)
	}
}
