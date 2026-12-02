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
		c.r.log("save %d args, matched_at %v", len(args), args[len(args)-1].Value)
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
	c.r.log("pending %s %d args", kind, len(args))
	rows := &recRows{}
	// The third argument is the id of the last row read: empty on the first page.
	if args[2].Value == "" {
		rows.rows = [][]driver.Value{{"fanatics", kind + "-1", "a title", "PSA", int64(10), "25", int64(1999), pendingReadTime}}
	}
	return rows, nil
}

type recRows struct {
	rows [][]driver.Value
	next int
}

func (*recRows) Columns() []string {
	return []string{"source", "id", "title", "grader", "grade", "card_number", "year", "read_at"}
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

// The real pgStore, through database/sql: the pending query, the save
// transaction and the lot prune come in this order with these argument counts,
// and a run needs only one connection at a time.
func TestRunIssuesTheRealQueriesInOrder(t *testing.T) {
	rec := &recorder{}
	// A name of its own for each run: a driver's name cannot be registered
	// twice, and -count=2 runs the test twice in one process.
	name := fmt.Sprintf("auctionmatch-recorder-%p", rec)
	sql.Register(name, rec)
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1) // a run that held a second connection would hang here

	result, err := Run(context.Background(), db, matcher.GamePokemon, stubMatcher{}, day, Options{})
	if err != nil {
		t.Fatal(err)
	}
	stamp := fmt.Sprint(pendingReadTime) // the read time, not the save's own clock
	want := []string{
		"pending sale 7 args", "begin", "save 17 args, matched_at " + stamp, "commit", "pending sale 7 args",
		"pending lot 7 args", "begin", "save 17 args, matched_at " + stamp, "commit", "pending lot 7 args",
		"prune 2 args",
	}
	if !slices.Equal(rec.events, want) {
		t.Errorf("events\n%v\nwant\n%v", rec.events, want)
	}
	if result != (Result{Read: 2, Matched: 2, Pruned: 3}) {
		t.Errorf("result %+v, want 2 read and matched, 3 pruned", result)
	}
}
