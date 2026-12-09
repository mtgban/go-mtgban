package matchrun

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
	"sync/atomic"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/slabtitle"
)

// The statements of the test kind. The fake driver tells them apart by text
// only, so they need not be SQL.
const (
	testPending = "pending items"
	testSave    = "save items"
	testPrune   = "prune items"
)

var day = time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)

// readTime is the fake database's clock at its nth read (1-based).
func readTime(n int) time.Time { return day.Add(time.Duration(n) * time.Minute) }

// item is the test kind's row.
type item struct{ Source, ID, Title, Game string }

func scanItem(rows *sql.Rows, game string) (item, time.Time, error) {
	row := item{Game: game}
	var readAt time.Time
	err := rows.Scan(&row.Source, &row.ID, &row.Title, &readAt)
	return row, readAt, err
}

func unmatched(item) slabtitle.Verdict { return slabtitle.Verdict{Status: slabtitle.Unmatched} }

// testKind is a kind with a prune, matching every row as unmatched.
func testKind() Kind[item] {
	return Kind[item]{
		Name: "listing", Plural: "listings",
		Pending: testPending, Scan: scanItem,
		Key:   func(row item) Key { return Key{row.Source, row.ID} },
		Match: unmatched,
		Save:  testSave, Prune: testPrune,
	}
}

func items(n int) []item {
	out := make([]item, n)
	for i := range out {
		out[i] = item{Source: "ebay", ID: "I" + string(rune('a'+i)), Title: "t"}
	}
	return out
}

type ctxState struct{ deadline, cancelled bool }

func stateOf(ctx context.Context) ctxState {
	_, deadline := ctx.Deadline()
	return ctxState{deadline: deadline, cancelled: ctx.Err() != nil}
}

// fakeDB is a database/sql driver over a list of rows ordered by key. It
// pages them as the pending query does (after $2, $3; at most $6), ignoring
// what was saved, and logs every statement it gets.
type fakeDB struct {
	mu     sync.Mutex
	rows   []item
	events []string
	reads  int
	// held is how many rows of each save a newer verdict holds.
	held int
	// saves are the arguments of each save, as the driver got them.
	saves             [][]any
	pruneArgs         [][]any
	saveCtx, pruneCtx []ctxState
	// afterSave runs after each save, beforePrune as a prune starts.
	afterSave, beforePrune func()
	// queries counts the pending statements; beforeQuery runs before each,
	// given its number (1-based), and an error it answers is the statement's,
	// as a driver's would be.
	queries     int
	beforeQuery func(n int) error
}

func (f *fakeDB) log(format string, args ...any) {
	f.events = append(f.events, fmt.Sprintf(format, args...))
}

func (f *fakeDB) Open(string) (driver.Conn, error) { return fakeConn{f}, nil }

type fakeConn struct{ f *fakeDB }

func (fakeConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }
func (fakeConn) Close() error                        { return nil }
func (fakeConn) Begin() (driver.Tx, error)           { return nil, errors.New("no transactions here") }

func values(args []driver.NamedValue) []any {
	out := make([]any, len(args))
	for i, arg := range args {
		out[i] = arg.Value
	}
	return out
}

func (c fakeConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	f := c.f
	f.mu.Lock()
	defer f.mu.Unlock()
	if query != testPending {
		return nil, fmt.Errorf("unknown query %q", query)
	}
	f.queries++
	if f.beforeQuery != nil {
		err := f.beforeQuery(f.queries)
		if err != nil {
			return nil, err
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	v := values(args)
	f.log("pending after %v/%v limit %v, %d args, family %v count %v", v[1], v[2], v[5], len(v), v[4], v[7])
	after := Key{fmt.Sprint(v[1]), fmt.Sprint(v[2])}
	limit, ok := v[5].(int64)
	if !ok {
		return nil, fmt.Errorf("limit %#v is not an int64", v[5])
	}
	out := &fakeRows{}
	for _, row := range f.rows {
		if (row.Source > after.Source || row.Source == after.Source && row.ID > after.ID) && int64(len(out.rows)) < limit {
			out.rows = append(out.rows, []driver.Value{row.Source, row.ID, row.Title, nil})
		}
	}
	if len(out.rows) > 0 {
		f.reads++
		for _, row := range out.rows {
			row[3] = readTime(f.reads)
		}
	}
	return out, nil
}

func (c fakeConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	f := c.f
	switch query {
	case testSave:
		f.mu.Lock()
		f.saveCtx = append(f.saveCtx, stateOf(ctx))
		v := values(args)
		f.saves = append(f.saves, v)
		f.log("save %v", v[2])
		n := strings.Count(fmt.Sprint(v[2]), ",") + 1
		f.mu.Unlock()
		if f.afterSave != nil {
			f.afterSave()
		}
		return driver.RowsAffected(n - min(f.held, n)), nil
	case testPrune:
		if f.beforePrune != nil {
			f.beforePrune()
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.pruneCtx = append(f.pruneCtx, stateOf(ctx))
		f.pruneArgs = append(f.pruneArgs, values(args))
		f.log("prune")
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return driver.RowsAffected(4), nil
	}
	return nil, fmt.Errorf("unknown statement %q", query)
}

type fakeRows struct {
	rows [][]driver.Value
	next int
}

func (*fakeRows) Columns() []string { return []string{"source", "id", "title", "read_at"} }
func (*fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.next >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.next])
	r.next++
	return nil
}

var opened atomic.Int64

// open answers a database over the fake, one connection at a time.
func open(t *testing.T, f *fakeDB) *sql.DB {
	t.Helper()
	// A driver's name is registered once per process: one for each open.
	name := fmt.Sprintf("matchrun-fake-%d", opened.Add(1))
	sql.Register(name, f)
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	return db
}

// runKind runs the kind over the fake for the game "Pokemon", answering the
// result, the log and the error.
func runKind(ctx context.Context, t *testing.T, f *fakeDB, kind Kind[item], opts Options) (Result, string, error) {
	t.Helper()
	var log strings.Builder
	opts.Log = func(format string, args ...any) { fmt.Fprintf(&log, format+"\n", args...) }
	var result Result
	err := RunKind(ctx, open(t, f), kind, "Pokemon", "pokemon-13", day, opts, &result)
	return result, log.String(), err
}

func TestRunKindSavesEachBatchBeforeReadingTheNext(t *testing.T) {
	f := &fakeDB{rows: items(5), held: 1}
	result, log, err := runKind(context.Background(), t, f, testKind(), Options{Batch: 2})
	if err != nil {
		t.Fatal(err)
	}
	pending := " limit 2, 8 args, family pokemon count 13"
	want := []string{
		"pending after /" + pending, `save {"Ia","Ib"}`,
		"pending after ebay/Ib" + pending, `save {"Ic","Id"}`,
		"pending after ebay/Id" + pending, `save {"Ie"}`,
		"pending after ebay/Ie" + pending,
		"prune",
	}
	if !slices.Equal(f.events, want) {
		t.Errorf("events\n%q\nwant\n%q", f.events, want)
	}
	// Each batch is saved with the time its own page was read, as $17.
	for i, args := range f.saves {
		if args[16] != readTime(i+1) {
			t.Errorf("save %d: matched_at %v, want %v", i+1, args[16], readTime(i+1))
		}
	}
	// Skipped is the rows minus the rows the statement wrote: one per batch.
	if want := (Result{Read: 5, Unmatched: 5, Skipped: 3, Pruned: 4}); result != want {
		t.Errorf("result %+v, want %+v", result, want)
	}
	for _, line := range []string{
		"Pokemon: 5 listings matched with pokemon-13 (2 saved, 3 not saved:",
		"  unmatched                    5",
		"Pokemon: 4 verdicts of listings no longer live removed",
	} {
		if !strings.Contains(log, line) {
			t.Errorf("the log lacks %q:\n%s", line, log)
		}
	}
}

// A cancel that lands during a save leaves that batch saved, and the run
// stops before the next read, with the counts so far.
func TestRunKindStopsBetweenBatchesOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := &fakeDB{rows: items(5), afterSave: cancel}
	result, _, err := runKind(ctx, t, f, testKind(), Options{Batch: 2})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v, want the context's", err)
	}
	if want := []string{"pending after / limit 2, 8 args, family pokemon count 13", `save {"Ia","Ib"}`}; !slices.Equal(f.events, want) {
		t.Errorf("events %q, want %q", f.events, want)
	}
	if !strings.Contains(err.Error(), "interrupted after 2 listings matched (all saved)") {
		t.Errorf("the error does not say how far it got: %v", err)
	}
	if result != (Result{Read: 2, Unmatched: 2}) {
		t.Errorf("result %+v, want the 2 rows saved counted", result)
	}
}

// A save runs under a deadline of its own that the caller's cancel does not
// reach.
func TestSaveRunsUnderADeadlineACancelDoesNotReach(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := &fakeDB{rows: items(2)}
	kind := testKind()
	kind.Match = func(item) slabtitle.Verdict {
		cancel() // lands while the batch is matched, before its save
		return slabtitle.Verdict{Status: slabtitle.Unmatched}
	}
	_, _, err := runKind(ctx, t, f, kind, Options{})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err %v, want the context's", err)
	}
	if want := []ctxState{{deadline: true}}; !slices.Equal(f.saveCtx, want) {
		t.Errorf("save contexts %+v, want one with a deadline, not cancelled", f.saveCtx)
	}
	if SaveTimeout != 2*time.Minute || PruneTimeout != 5*time.Minute {
		t.Errorf("timeouts %v and %v, want 2m and 5m", SaveTimeout, PruneTimeout)
	}
}

func TestPruneRunsOnlyWhenTheKindHasOneAndNotInADryRun(t *testing.T) {
	noPrune := testKind()
	noPrune.Prune = ""
	for name, tt := range map[string]struct {
		kind   Kind[item]
		opts   Options
		pruned bool
	}{
		"a kind with a prune":    {testKind(), Options{}, true},
		"a kind without a prune": {noPrune, Options{}, false},
		"a dry run":              {testKind(), Options{DryRun: true}, false},
	} {
		f := &fakeDB{rows: items(1)}
		result, log, err := runKind(context.Background(), t, f, tt.kind, tt.opts)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		pruned := slices.Contains(f.events, "prune")
		if pruned != tt.pruned || f.events[len(f.events)-1] != "prune" && tt.pruned {
			t.Errorf("%s: events %q, want a prune last: %v", name, f.events, tt.pruned)
		}
		if !tt.pruned {
			if result.Pruned != 0 || strings.Contains(log, "removed") {
				t.Errorf("%s: a prune was counted or logged: %+v %s", name, result, log)
			}
			continue
		}
		if want := []any{"Pokemon", "^pokemon-[0-9]+$"}; !slices.Equal(f.pruneArgs[0], want) {
			t.Errorf("%s: prune args %v, want %v", name, f.pruneArgs[0], want)
		}
		if result.Pruned != 4 {
			t.Errorf("%s: pruned %d, want 4", name, result.Pruned)
		}
	}
	// A cancel that lands as the prune starts lets it finish, under its own deadline.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := &fakeDB{rows: items(1), beforePrune: cancel}
	result, _, err := runKind(ctx, t, f, testKind(), Options{})
	if err != nil || result.Pruned != 4 {
		t.Errorf("err %v, pruned %d; want the prune finished", err, result.Pruned)
	}
	if want := []ctxState{{deadline: true}}; !slices.Equal(f.pruneCtx, want) {
		t.Errorf("prune contexts %+v, want one with a deadline, not cancelled", f.pruneCtx)
	}
}

// A kind may word what its prune's verdicts were of; left empty, the line
// says its rows no longer live (TestRunKindSavesEachBatchBeforeReadingTheNext).
func TestAKindMayWordItsPruneLine(t *testing.T) {
	kind := testKind()
	kind.PruneOf = "listings no longer stored"
	_, log, err := runKind(context.Background(), t, &fakeDB{rows: items(1)}, kind, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log, "Pokemon: 4 verdicts of listings no longer stored removed\n") ||
		strings.Contains(log, "no longer live") {
		t.Errorf("the log does not word the prune as the kind does:\n%s", log)
	}
}

// SaveBatch, called from outside RunKind's loop, binds the 19 arguments
// RunKind's save binds for the same verdicts, matched_at the 17th, and counts
// as skipped the rows not written.
func TestSaveBatchUsesTheSameArguments(t *testing.T) {
	looped := &fakeDB{rows: items(2)}
	kind := testKind()
	kind.Match = func(row item) slabtitle.Verdict {
		if row.ID == "Ia" {
			return slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 7, Printing: "Holofoil", Method: "m", Score: 1}
		}
		return slabtitle.Verdict{Status: slabtitle.Ambiguous, Candidates: []int64{1, 2}, Reason: "several_cards"}
	}
	_, _, err := runKind(context.Background(), t, looped, kind, Options{})
	if err != nil {
		t.Fatal(err)
	}
	direct := &fakeDB{held: 1}
	keys := []Key{{"ebay", "Ia"}, {"ebay", "Ib"}}
	verdicts := []slabtitle.Verdict{kind.Match(item{ID: "Ia"}), kind.Match(item{ID: "Ib"})}
	skipped, err := SaveBatch(context.Background(), open(t, direct), testSave, "listing", keys, verdicts,
		"pokemon-13", day, readTime(1))
	if err != nil {
		t.Fatal(err)
	}
	if skipped != 1 {
		t.Errorf("skipped %d, want the 1 row not written", skipped)
	}
	got, want := direct.saves[0], looped.saves[0]
	if len(got) != 19 || !slices.Equal(got, want) {
		t.Errorf("SaveBatch bound\n%v\nRunKind bound\n%v", got, want)
	}
	if got[0] != `{"listing","listing"}` || got[1] != `{"ebay","ebay"}` || got[2] != `{"Ia","Ib"}` {
		t.Errorf("key arrays %v %v %v, want the kind, sources and ids", got[0], got[1], got[2])
	}
	for i, value := range []any{"pokemon-13", day, readTime(1), "pokemon", int64(13)} {
		if got[14+i] != value {
			t.Errorf("$%d = %#v, want %#v", 15+i, got[14+i], value)
		}
	}
}

// A negative batch is refused before the database is touched.
func TestRunKindRefusesANegativeBatch(t *testing.T) {
	f := &fakeDB{rows: items(1)}
	_, _, err := runKind(context.Background(), t, f, testKind(), Options{Batch: -1})
	if err == nil || !strings.Contains(err.Error(), "batch -1 is negative") {
		t.Errorf("err %v, want the negative batch refused", err)
	}
	if len(f.events) != 0 || f.queries != 0 {
		t.Errorf("touched the database before refusing: %q", f.events)
	}
}

// A read the database fails is an error naming the kind and how far the
// pass got, with the cause; the batch saved before it is kept and counted.
func TestRunKindReportsAFailedRead(t *testing.T) {
	f := &fakeDB{rows: items(5)}
	f.beforeQuery = func(n int) error {
		if n == 2 {
			return errors.New("connection refused")
		}
		return nil
	}
	result, _, err := runKind(context.Background(), t, f, testKind(), Options{Batch: 2})
	if err == nil || !strings.Contains(err.Error(), "reading listings after 2 matched: connection refused") {
		t.Errorf("err %v, want the failed read named with the count and the cause", err)
	}
	if errors.Is(err, context.Canceled) || strings.Contains(fmt.Sprint(err), "interrupted") {
		t.Errorf("a failed read was reported as a stop: %v", err)
	}
	if len(f.saves) != 1 || result != (Result{Read: 2, Unmatched: 2}) {
		t.Errorf("%d saves, result %+v; want the first batch saved and counted", len(f.saves), result)
	}
	if slices.Contains(f.events, "prune") {
		t.Errorf("pruned after a failed read: %q", f.events)
	}
}

// A read that a cancel cuts short is the same clean stop as one between
// batches, not a database error.
func TestRunKindTreatsAReadACancelCutsShortAsAStop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := &fakeDB{rows: items(5)}
	f.beforeQuery = func(n int) error {
		if n == 2 {
			cancel()
			return errors.New("pq: canceling statement due to user request")
		}
		return nil
	}
	result, _, err := runKind(ctx, t, f, testKind(), Options{Batch: 2})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err %v, want the context's", err)
	}
	if err == nil || !strings.Contains(err.Error(), "interrupted after 2 listings matched (all saved)") ||
		strings.Contains(err.Error(), "reading") {
		t.Errorf("the error should name the stop, not a failed read: %v", err)
	}
	if len(f.saves) != 1 || result != (Result{Read: 2, Unmatched: 2}) {
		t.Errorf("%d saves, result %+v; want the first batch saved and counted", len(f.saves), result)
	}
}
