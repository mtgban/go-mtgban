package auctionmatch

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// pendingReadTime is the database clock the recorder's pending rows carry in
// their last column; the save must bind it as its 17th argument, matched_at.
var pendingReadTime = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

// recorder is a database/sql driver that answers the pending queries with one
// row for the first page of each kind and none after, and logs every call it
// gets, so a test can pin what Run sends the database and in what order.
type recorder struct {
	mu     sync.Mutex
	events []string
	// written is how many rows each save reports it wrote.
	written int64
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
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c recConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	c.r.log("begin")
	return recTx(c), nil
}

type recTx struct{ r *recorder }

func (t recTx) Commit() error   { t.r.log("commit"); return nil }
func (t recTx) Rollback() error { t.r.log("rollback"); return nil }

func (c recConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	switch query {
	case saveQuery:
		values := make([]any, len(args))
		for i, arg := range args {
			values[i] = arg.Value
		}
		c.r.log("save %d args: rows %v %v %v, version %v, matched_at %v, guard %v %v",
			len(args), values[0], values[1], values[2], values[14], values[16], values[17], values[18])
		return driver.RowsAffected(c.r.written), nil
	case pruneLotsQuery:
		c.r.log("prune %d args", len(args))
	default:
		c.r.log("unknown exec")
	}
	return driver.RowsAffected(3), nil
}

func (c recConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	kind := map[string]string{pendingSalesQuery: "sale", pendingLotsQuery: "lot"}[query]
	if kind == "" {
		c.r.log("unknown query")
		return nil, errors.New("unknown query")
	}
	c.r.log("pending %s %d args, family %v count %v", kind, len(args), args[4].Value, args[7].Value)
	rows := &recRows{}
	// The third argument is the id of the last row read: empty on the first page.
	if args[2].Value == "" {
		rows.rows = [][]driver.Value{
			{"alt", kind + "-1", "a title", "BGS", int64(10), "blackLabel", "25", int64(1999), pendingReadTime}}
	}
	return rows, nil
}

type recRows struct {
	rows [][]driver.Value
	next int
}

func (*recRows) Columns() []string {
	return []string{"source", "id", "title", "grader", "grade", "grade_label", "card_number", "year", "read_at"}
}
func (*recRows) Close() error { return nil }
func (r *recRows) Next(dest []driver.Value) error {
	if r.next >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.next])
	r.next++
	return nil
}

// stubMatcher matches every row.
type stubMatcher struct{}

func (stubMatcher) Match(slabtitle.Row) slabtitle.Verdict {
	return slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 42, Printing: "Holofoil"}
}

// openRecorder opens a database over a new recorder whose saves report
// writing the rows given.
func openRecorder(t *testing.T, written int64) (*sql.DB, *recorder) {
	t.Helper()
	rec := &recorder{written: written}
	// A name of its own for each run: a driver's name cannot be registered
	// twice, and -count=2 runs the test twice in one process.
	name := fmt.Sprintf("auctionmatch-recorder-%p", rec)
	sql.Register(name, rec)
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1) // a run that held a second connection would hang here
	return db, rec
}

// The real queries, through database/sql: the pending query, the one-statement
// save (no transaction around it) and the lot prune come in this order with
// these arguments, and a run needs only one connection at a time.
func TestRunIssuesTheRealQueriesInOrder(t *testing.T) {
	db, rec := openRecorder(t, 1)
	result, err := Run(context.Background(), db, matcher.GamePokemon, stubMatcher{}, day, Options{})
	if err != nil {
		t.Fatal(err)
	}
	stamp := fmt.Sprint(pendingReadTime) // the read time, not the save's own clock
	version := slabtitle.Version(matcher.GamePokemon)
	family, count, err := slabtitle.SplitVersion(version)
	if err != nil {
		t.Fatal(err)
	}
	pending := fmt.Sprintf(" 8 args, family %s count %d", family, count)
	save := func(kind string) string {
		return fmt.Sprintf(`save 19 args: rows {"%s"} {"alt"} {"%s-1"}, version %s, matched_at %s, guard %s %d`,
			kind, kind, version, stamp, family, count)
	}
	want := []string{
		"pending sale" + pending, save("sale"), "pending sale" + pending,
		"pending lot" + pending, save("lot"), "pending lot" + pending,
		"prune 2 args",
	}
	if !slices.Equal(rec.events, want) {
		t.Errorf("events\n%q\nwant\n%q", rec.events, want)
	}
	if result != (Result{Read: 2, Matched: 2, Pruned: 3}) {
		t.Errorf("result %+v, want 2 read and matched, 3 pruned", result)
	}
}

// A row the save did not write, held by a higher version, is counted as
// skipped from the statement's own count of rows written.
func TestRowsTheSaveDidNotWriteAreSkipped(t *testing.T) {
	db, _ := openRecorder(t, 0)
	result, err := Run(context.Background(), db, matcher.GamePokemon, stubMatcher{}, day, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result != (Result{Read: 2, Matched: 2, Skipped: 2, Pruned: 3}) {
		t.Errorf("result %+v, want 2 read, matched and skipped, 3 pruned", result)
	}
}

// rowsMatcher matches every row and keeps the rows it was given.
type rowsMatcher struct {
	mu   sync.Mutex
	rows []slabtitle.Row
}

func (m *rowsMatcher) Match(row slabtitle.Row) slabtitle.Verdict {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, row)
	return stubMatcher{}.Match(row)
}

// What the house states beside its title, its grade label included, reaches
// the matcher for sales and lots alike.
func TestTheHousesFieldsReachTheMatcher(t *testing.T) {
	db, _ := openRecorder(t, 1)
	m := &rowsMatcher{}
	_, err := Run(context.Background(), db, matcher.GamePokemon, m, day, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var want []slabtitle.Row
	for _, kind := range []string{kindSale, kindLot} {
		want = append(want, slabtitle.Row{Kind: kind, Source: "alt", ID: kind + "-1", Game: "Pokemon",
			Title: "a title", Grader: "BGS", Grade: 10, GradeLabel: "blackLabel", Number: "25", Year: 1999})
	}
	if !slices.Equal(m.rows, want) {
		t.Errorf("rows\n%+v\nwant\n%+v", m.rows, want)
	}
}
