package gradermatch

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// day is the datastore date the tests run with.
var day = time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)

// pendingReadTime is the database clock the recorder's pending rows carry in
// their last column; the save must bind it as its 17th argument, matched_at.
var pendingReadTime = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

// recorder is a database/sql driver that answers the pending query with one
// card for the first page and none after, and logs every call it gets, so a
// test can pin what Run sends the database and in what order.
type recorder struct {
	mu     sync.Mutex
	events []string
	// written is how many rows each save reports it wrote.
	written int64
	// pending are the arguments of each pending query, saves those of each
	// save, as the driver got them.
	pending, saves [][]any
	// named are the set and variant rows the query for the sets that name a
	// finish answers.
	named [][]driver.Value
}

func (r *recorder) log(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, fmt.Sprintf(format, args...))
}

type recConn struct{ r *recorder }

func (r *recorder) Open(string) (driver.Conn, error) { return recConn{r}, nil }

func (recConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }
func (recConn) Close() error                        { return nil }
func (c recConn) Begin() (driver.Tx, error) {
	c.r.log("begin")
	return nil, errors.New("no transactions here")
}

func values(args []driver.NamedValue) []any {
	out := make([]any, len(args))
	for i, arg := range args {
		out[i] = arg.Value
	}
	return out
}

func (c recConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if query != saveQuery {
		c.r.log("unknown exec")
		return nil, errors.New("unknown exec")
	}
	got := values(args)
	c.r.log("save %d args: rows %v %v %v, version %v, matched_at %v, guard %v %v",
		len(args), got[0], got[1], got[2], got[14], got[16], got[17], got[18])
	c.r.mu.Lock()
	c.r.saves = append(c.r.saves, got)
	c.r.mu.Unlock()
	return driver.RowsAffected(c.r.written), nil
}

func (c recConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if query == namedQuery {
		c.r.log("named %d args: game %v", len(args), values(args)[0])
		return &recRows{cols: []string{"set_name", "variant"}, rows: c.r.named}, nil
	}
	if query != pendingQuery {
		c.r.log("unknown query")
		return nil, errors.New("unknown query")
	}
	got := values(args)
	c.r.log("pending %d args: game %v, after %q %q, family %v count %v", len(args), got[0], got[1], got[2],
		got[4], got[7])
	c.r.mu.Lock()
	c.r.pending = append(c.r.pending, got)
	c.r.mu.Unlock()
	rows := &recRows{cols: []string{"grader", "card_ref", "set_name", "name", "card_number", "year", "variant",
		"description", "language", "read_at"}}
	// The third argument is the key of the last card read: empty on the first page.
	if got[2] == "" {
		rows.rows = [][]driver.Value{{"cgc", "628", "Limited Edition (Alpha)", "Air Elemental", "", int64(1993), "",
			"Uncommon", "English", pendingReadTime}}
	}
	return rows, nil
}

type recRows struct {
	cols []string
	rows [][]driver.Value
	next int
}

func (r *recRows) Columns() []string { return r.cols }
func (*recRows) Close() error        { return nil }
func (r *recRows) Next(dest []driver.Value) error {
	if r.next >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.next])
	r.next++
	return nil
}

// stubMatcher answers every row with its verdict, and keeps the rows given.
type stubMatcher struct {
	mu      sync.Mutex
	verdict slabtitle.Verdict
	rows    []slabtitle.Row
}

func (m *stubMatcher) Match(row slabtitle.Row) slabtitle.Verdict {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, row)
	return m.verdict
}

// matched answers a card as one product, with the slab the title names.
func matched() *stubMatcher {
	return &stubMatcher{verdict: slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 1025, Printing: "Normal",
		CardID: "card-1025", Grader: "CGC", Grade: 10, Method: "name", Score: 1}}
}

// openRecorder opens a database over a new recorder whose saves report
// writing the rows given.
func openRecorder(t *testing.T, written int64) (*sql.DB, *recorder) {
	t.Helper()
	rec := &recorder{written: written}
	// A name of its own for each run: a driver's name cannot be registered
	// twice, and -count=2 runs the test twice in one process.
	name := fmt.Sprintf("gradermatch-recorder-%p", rec)
	sql.Register(name, rec)
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1) // a run that held a second connection would hang here
	return db, rec
}

// The real statements, through database/sql: the sets of the game in which
// CGC names a finish, then the pending query filtered by
// the game's stored name, the one-statement save (no transaction around it)
// keyed (kind, source, item_id) with kind "card", then the pending query
// after the card saved, which answers none; no removal follows.
func TestRunIssuesTheRealQueriesInOrder(t *testing.T) {
	db, rec := openRecorder(t, 1)
	result, err := Run(context.Background(), db, matcher.GameMagic, matched(), day, Options{})
	if err != nil {
		t.Fatal(err)
	}
	version := Version(matcher.GameMagic)
	family, count, err := slabtitle.SplitVersion(version)
	if err != nil {
		t.Fatal(err)
	}
	if family != "graders-magic" {
		t.Errorf("family %q, want graders-magic", family)
	}
	want := []string{
		"named 1 args: game Magic",
		fmt.Sprintf(`pending 8 args: game Magic, after "" "", family %s count %d`, family, count),
		fmt.Sprintf(`save 19 args: rows {"card"} {"cgc"} {"628"}, version %s, matched_at %s, guard %s %d`,
			version, pendingReadTime, family, count),
		fmt.Sprintf(`pending 8 args: game Magic, after "cgc" "628", family %s count %d`, family, count),
	}
	if !slices.Equal(rec.events, want) {
		t.Errorf("events\n%q\nwant\n%q", rec.events, want)
	}
	if result != (Result{Read: 1, Matched: 1}) {
		t.Errorf("result %+v, want 1 read and matched", result)
	}
	if rec.pending[0][3] != false || rec.pending[0][6] != day {
		t.Errorf("pending all %v, datastore %v; want false and %v", rec.pending[0][3], rec.pending[0][6], day)
	}
}

// The pending query reads the game's cards beside their verdicts by
// (kind, source, item_id), pages them by (grader, card_ref) and takes the
// pending ones by matchrun's condition on the card's last change.
func TestThePendingQueryJoinsTheVerdictsByKey(t *testing.T) {
	for _, want := range []string{
		"FROM gradercardmodel c\n",
		"LEFT JOIN gradercardmatchmodel m ON m.kind = 'card' AND m.source = c.grader AND m.item_id = c.card_ref\n",
		"WHERE c.game = $1\n",
		"AND (c.grader, c.card_ref) > ($2, $3)\n",
		"m.matched_at < c.changed_at",
		// The page's read clock is the database's, as changed_at is, never Go's.
		"statement_timestamp()\nFROM gradercardmodel c",
		"ORDER BY c.grader, c.card_ref\nLIMIT $6",
	} {
		if !strings.Contains(pendingQuery, want) {
			t.Errorf("the pending query lacks %q:\n%s", want, pendingQuery)
		}
	}
	for _, want := range []string{"INSERT INTO gradercardmatchmodel AS m (", "ON CONFLICT (kind, source, item_id)"} {
		if !strings.Contains(saveQuery, want) {
			t.Errorf("the save lacks %q:\n%s", want, saveQuery)
		}
	}
}

// The matcher reads the card as a house's title, named by its grader and
// key.
func TestTheCardReachesTheMatcherAsATitle(t *testing.T) {
	db, _ := openRecorder(t, 1)
	m := matched()
	_, err := Run(context.Background(), db, matcher.GameMagic, m, day, Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := []slabtitle.Row{{Kind: "card", Source: "cgc", ID: "628", Game: "Magic",
		Title: "1993 Magic The Gathering MTG Limited Edition (Alpha) Air Elemental CGC 10"}}
	if !slices.Equal(m.rows, want) {
		t.Errorf("rows\n%+v\nwant\n%+v", m.rows, want)
	}
}

// A matched verdict keeps its product, printing, card, method and score; the
// slab the title names is not stored, as a grader's card has no grade.
func TestAMatchedVerdictIsStoredWithoutTheSlab(t *testing.T) {
	db, rec := openRecorder(t, 1)
	_, err := Run(context.Background(), db, matcher.GameMagic, matched(), day, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.saves) != 1 {
		t.Fatalf("%d saves, want 1", len(rec.saves))
	}
	save := rec.saves[0]
	got := save[3:14]
	want := []any{`{"matched"}`, "{1025}", `{"Normal"}`, `{"card-1025"}`, "{NULL}", "{NULL}", "{NULL}",
		`{"name"}`, "{NULL}", "{1}", "{NULL}"}
	if !slices.Equal(got, want) {
		t.Errorf("saved %v\nwant  %v", got, want)
	}
	if save[15] != day {
		t.Errorf("datastore date %v, want %v", save[15], day)
	}
}

// An ambiguous verdict stays ambiguous in the table, its candidates kept.
func TestAnAmbiguousVerdictStaysAmbiguous(t *testing.T) {
	db, rec := openRecorder(t, 1)
	m := &stubMatcher{verdict: slabtitle.Verdict{Status: slabtitle.Ambiguous, Reason: slabtitle.ReasonSeveralCards,
		Candidates: []int64{21707, 91371}, Grader: "CGC", Grade: 10, GradeLabel: "pristine", Score: 1}}
	result, err := Run(context.Background(), db, matcher.GameMagic, m, day, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result != (Result{Read: 1, Ambiguous: 1}) {
		t.Errorf("result %+v, want 1 read and ambiguous", result)
	}
	if len(rec.saves) != 1 {
		t.Fatalf("%d saves, want 1", len(rec.saves))
	}
	got := rec.saves[0][3:14]
	want := []any{`{"ambiguous"}`, "{NULL}", "{NULL}", "{NULL}", "{NULL}", "{NULL}", "{NULL}", "{NULL}",
		`{"several_cards"}`, "{NULL}", `{"[21707,91371]"}`}
	if !slices.Equal(got, want) {
		t.Errorf("saved %v\nwant  %v", got, want)
	}
}

// A row the save did not write, held by a higher version, is counted as
// skipped; a dry run saves nothing.
func TestSkippedAndDryRun(t *testing.T) {
	db, _ := openRecorder(t, 0)
	result, err := Run(context.Background(), db, matcher.GameMagic, matched(), day, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result != (Result{Read: 1, Matched: 1, Skipped: 1}) {
		t.Errorf("result %+v, want 1 read, matched and skipped", result)
	}
	db, rec := openRecorder(t, 1)
	result, err = Run(context.Background(), db, matcher.GameMagic, matched(), day, Options{DryRun: true, All: true})
	if err != nil {
		t.Fatal(err)
	}
	if result != (Result{Read: 1, Matched: 1}) || len(rec.saves) != 0 {
		t.Errorf("dry run: result %+v, %d saves; want 1 read and matched, none saved", result, len(rec.saves))
	}
	if rec.pending[0][3] != true {
		t.Errorf("all %v, want true", rec.pending[0][3])
	}
}

// A run it refuses sends nothing.
func TestARefusedRunSendsNothing(t *testing.T) {
	for _, tt := range []struct {
		name string
		game matcher.Game
		m    slabtitle.Matcher
		opts Options
		want string
	}{
		{"no matcher", matcher.GameMagic, nil, Options{}, "no matcher"},
		{"negative batch", matcher.GameMagic, matched(), Options{Batch: -1}, "batch -1 is negative"},
		{"no title matcher", matcher.GameFleshAndBlood, matched(), Options{}, "has no title matcher"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db, rec := openRecorder(t, 1)
			_, err := Run(context.Background(), db, tt.game, tt.m, day, tt.opts)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err %v, want %q", err, tt.want)
			}
			if len(rec.events) != 0 {
				t.Errorf("events %q, want none", rec.events)
			}
		})
	}
	_, err := Run(context.Background(), nil, matcher.GameMagic, matched(), day, Options{})
	if err == nil || !strings.Contains(err.Error(), "no database") {
		t.Errorf("err %v, want no database", err)
	}
}

// The log names the game and the version.
func TestTheLogNamesTheVersion(t *testing.T) {
	db, _ := openRecorder(t, 1)
	var log strings.Builder
	opts := Options{Log: func(format string, args ...any) { fmt.Fprintf(&log, format+"\n", args...) }}
	_, err := Run(context.Background(), db, matcher.GameMagic, matched(), day, opts)
	if err != nil {
		t.Fatal(err)
	}
	want := "Magic: 1 cards matched with " + Version(matcher.GameMagic) + " (saved)\n"
	if !strings.HasPrefix(log.String(), want) {
		t.Errorf("log\n%s\nwant it to open with %q", log.String(), want)
	}
}

// A game with no plain printing reads no sets: Gundam's first query is the
// pending one.
func TestAGameWithNoPlainPrintingReadsNoSets(t *testing.T) {
	db, rec := openRecorder(t, 1)
	_, err := Run(context.Background(), db, matcher.GameGundam, matched(), day, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.events) == 0 || !strings.HasPrefix(rec.events[0], "pending ") {
		t.Errorf("events %q, want the pending query first", rec.events)
	}
}

// plainMatcher leaves a title on its printing, and places it when its
// variant says Non-Foil.
type plainMatcher struct{}

func (plainMatcher) Match(row slabtitle.Row) slabtitle.Verdict {
	if strings.Contains(row.Title, "Non-Foil") {
		return slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 1025, Printing: "Normal", Method: "name"}
	}
	return slabtitle.Verdict{Status: slabtitle.Ambiguous, Reason: slabtitle.ReasonPrinting, Candidates: []int64{1025}}
}

// A card of no finish is placed on its plain printing only where another
// card of its set, pending or not, names a finish.
func TestThePlainPrintingNeedsASetThatNamesAFinish(t *testing.T) {
	for _, tt := range []struct {
		name  string
		named [][]driver.Value
		want  Result
	}{
		{"named", [][]driver.Value{{"Limited Edition (Alpha)", "Foil"}}, Result{Read: 1, Matched: 1}},
		{"another set named", [][]driver.Value{{"Limited Edition (Beta)", "Foil"}}, Result{Read: 1, Ambiguous: 1}},
		{"no finish named", [][]driver.Value{{"Limited Edition (Alpha)", "Prerelease"}}, Result{Read: 1, Ambiguous: 1}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db, rec := openRecorder(t, 1)
			rec.named = tt.named
			result, err := Run(context.Background(), db, matcher.GameMagic, plainMatcher{}, day, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if result != tt.want {
				t.Errorf("result %+v, want %+v", result, tt.want)
			}
		})
	}
}
