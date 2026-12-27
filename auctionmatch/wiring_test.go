package auctionmatch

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
	// certs answers the certificate statements; cert is the certificate the
	// pending rows carry.
	certs *certRecorder
	cert  string
	// saves are the arguments of each save, as the driver got them.
	saves [][]any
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
		c.r.mu.Lock()
		c.r.saves = append(c.r.saves, values)
		c.r.mu.Unlock()
		return driver.RowsAffected(c.r.written), nil
	case pruneLotsQuery:
		c.r.log("prune %d args", len(args))
	default:
		c.r.log("unknown exec")
	}
	return driver.RowsAffected(3), nil
}

func (c recConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	switch query {
	case graderTablesQuery, certCardsQuery, reusedCardsQuery:
		rows, err := c.r.certs.answer(query, args)
		c.r.log("%s %d args", c.r.certs.queries[len(c.r.certs.queries)-1], len(args))
		return rows, err
	}
	kind := map[string]string{
		pendingSalesQuery: "sale", pendingLotsQuery: "lot",
		pendingSalesCertQuery: "sale+certs", pendingLotsCertQuery: "lot+certs",
	}[query]
	if kind == "" {
		c.r.log("unknown query")
		return nil, errors.New("unknown query")
	}
	c.r.log("pending %s %d args, family %v count %v", kind, len(args), args[4].Value, args[7].Value)
	rows := &recRows{cols: []string{"source", "id", "title", "grader", "grade", "grade_label", "card_number", "year",
		"cert", "read_at"}}
	// The third argument is the id of the last row read: empty on the first page.
	if args[2].Value == "" {
		kind, _, _ = strings.Cut(kind, "+")
		rows.rows = [][]driver.Value{
			{"alt", kind + "-1", "a title", "BGS", int64(10), "blackLabel", "25", int64(1999), c.r.cert, pendingReadTime}}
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

// stubMatcher matches every row.
type stubMatcher struct{}

func (stubMatcher) Match(slabtitle.Row) slabtitle.Verdict {
	return slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 42, Printing: "Holofoil"}
}

// openRecorder opens a database over a new recorder whose saves report
// writing the rows given.
func openRecorder(t *testing.T, written int64) (*sql.DB, *recorder) {
	t.Helper()
	rec := &recorder{written: written, certs: &certRecorder{}}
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

// The real queries, through database/sql: the probe for the grader tables,
// the pending query, the one-statement save (no transaction around it) and
// the lot prune come in this order with these arguments, and a run needs only
// one connection at a time. Without the grader tables the run sends what it
// sent before certificates were read, and the probe.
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
		"graders 0 args",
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

// logRun runs Run over db, answering the result and the log.
func logRun(t *testing.T, db *sql.DB, m slabtitle.Matcher) (Result, string) {
	t.Helper()
	var log strings.Builder
	opts := Options{Log: func(format string, args ...any) { fmt.Fprintf(&log, format+"\n", args...) }}
	result, err := Run(context.Background(), db, matcher.GamePokemon, m, day, opts)
	if err != nil {
		t.Fatal(err)
	}
	return result, log.String()
}

// Without the grader tables, or without the right to read them, the run
// matches by title alone, with the plain pending queries, and its log says
// once, before the passes, that the certificates were not read and why; no
// pass counts disagreements.
func TestWithoutTheGraderTablesTheLogSaysSoOnce(t *testing.T) {
	for _, tt := range []struct {
		certs certRecorder
		why   string
	}{
		{certRecorder{}, "the database has no gradercertmodel, gradercardmodel, gradercardmatchmodel"},
		{certRecorder{present: true, denied: "gradercertmodel"}, "the database role may not read gradercertmodel"},
	} {
		db, rec := openRecorder(t, 1)
		rec.certs = &tt.certs
		rec.cert = "123"
		result, log := logRun(t, db, stubMatcher{})
		if result.Matched != 2 {
			t.Errorf("result %+v, want both rows matched by their titles", result)
		}
		want := "Pokemon: certificates not read, matching by title alone: " + tt.why + "\n"
		if !strings.HasPrefix(log, want) || strings.Count(log, "cert") != 2 {
			t.Errorf("the log does not open with %q alone of certificates:\n%s", want, log)
		}
		for _, event := range rec.events {
			if strings.Contains(event, "+certs") || strings.HasPrefix(event, "cards") {
				t.Errorf("events %q read the grader tables", rec.events)
				break
			}
		}
	}
}

// With the grader tables the run reads the certificates once, before the
// first page, and pages with the pending queries that also take a row whose
// certificate learnt something.
func TestWithTheGraderTablesTheRunReadsTheCertificatesFirst(t *testing.T) {
	db, rec := openRecorder(t, 1)
	rec.certs.present = true
	_, err := Run(context.Background(), db, matcher.GamePokemon, stubMatcher{}, day, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, event := range rec.events {
		name, _, _ := strings.Cut(event, ",")
		got = append(got, name)
	}
	want := []string{"graders 0 args", "cards 2 args", "reused 1 args",
		"pending sale+certs 8 args", "save 19 args: rows {\"sale\"} {\"alt\"} {\"sale-1\"}", "pending sale+certs 8 args",
		"pending lot+certs 8 args", "save 19 args: rows {\"lot\"} {\"alt\"} {\"lot-1\"}", "pending lot+certs 8 args",
		"prune 2 args"}
	if !slices.Equal(got, want) {
		t.Errorf("events\n%q\nwant\n%q", got, want)
	}
}

// A certificate whose card differs from a title placed with confidence
// leaves the title's verdict, and is counted and logged under each kind's
// counts.
func TestACertificateThatDisagreesIsCountedAndLogged(t *testing.T) {
	db, rec := openRecorder(t, 1)
	rec.certs.present = true
	rec.certs.cards = [][]driver.Value{{"BGS", "123", int64(7), "Holofoil", "card-7"}}
	rec.cert = " 123"
	result, log := logRun(t, db, stubMatcher{})
	if result.Matched != 2 {
		t.Errorf("result %+v, want both rows matched by their titles", result)
	}
	for _, save := range rec.saves {
		if save[4] != "{42}" || save[10] != "{NULL}" {
			t.Errorf("saved product %v, method %v; want the title's 42 and no method", save[4], save[10])
		}
	}
	for _, want := range []string{
		"Pokemon: 1 sales matched", "  matched                      1\n  cert disagrees               1\n" +
			"    alt sale-1: title 42, certificate 7\n",
		"Pokemon: 1 lots matched", "    alt lot-1: title 42, certificate 7\n",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("the log lacks %q:\n%s", want, log)
		}
	}
}

// ambiguousMatcher answers every title as one of two products.
type ambiguousMatcher struct{}

func (ambiguousMatcher) Match(slabtitle.Row) slabtitle.Verdict {
	return slabtitle.Verdict{Status: slabtitle.Ambiguous, Reason: slabtitle.ReasonSeveralCards,
		Candidates: []int64{7, 8}, Grader: "BGS", Grade: 10, Score: 1}
}

// A title left between two products, one of them the certificate's card, is
// saved as matched by the certificate.
func TestACertificatePlacesATitleLeftBetweenItsCandidates(t *testing.T) {
	db, rec := openRecorder(t, 1)
	rec.certs.present = true
	rec.certs.cards = [][]driver.Value{{"BGS", "123", int64(7), "Holofoil", "card-7"}}
	rec.cert = "123"
	result, log := logRun(t, db, ambiguousMatcher{})
	if result.Matched != 2 || result.Ambiguous != 0 {
		t.Errorf("result %+v, want both rows matched", result)
	}
	if len(rec.saves) != 2 {
		t.Fatalf("%d saves, want 2", len(rec.saves))
	}
	for _, save := range rec.saves {
		got := []any{save[3], save[4], save[5], save[6], save[10], save[11], save[13]}
		want := []any{`{"matched"}`, "{7}", `{"Holofoil"}`, `{"card-7"}`, `{"cert"}`, "{NULL}", "{NULL}"}
		if !slices.Equal(got, want) {
			t.Errorf("saved %v, want %v", got, want)
		}
	}
	if !strings.Contains(log, "  cert disagrees               0\n") {
		t.Errorf("the log does not count the disagreements:\n%s", log)
	}
}

// A probe that fails stops the run before it reads a row.
func TestAFailedProbeStopsTheRunBeforeItReads(t *testing.T) {
	db, rec := openRecorder(t, 1)
	rec.certs.probeErr = errors.New("connection refused")
	_, err := Run(context.Background(), db, matcher.GamePokemon, stubMatcher{}, day, Options{})
	if err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Errorf("err %v, want the probe's", err)
	}
	if want := []string{"graders 0 args"}; !slices.Equal(rec.events, want) {
		t.Errorf("events %q, want %q", rec.events, want)
	}
}

// A run it refuses sends nothing, not even the probe.
func TestARefusedRunSendsNoProbe(t *testing.T) {
	db, rec := openRecorder(t, 1)
	_, err := Run(context.Background(), db, matcher.GamePokemon, stubMatcher{}, day, Options{Batch: -1})
	if err == nil || !strings.Contains(err.Error(), "batch -1 is negative") {
		t.Errorf("err %v, want the batch refused", err)
	}
	if len(rec.events) != 0 {
		t.Errorf("events %q, want none", rec.events)
	}
}

// With the grader tables, no verdict is stamped later than the clock at
// which the certificates were read: a certificate looked up after that is not
// in the book, and must stay newer than the verdict so the next run reads the
// row again. Without them, and where the page was read first, the page's own
// read time is kept.
func TestNoVerdictIsStampedLaterThanTheCertificatesRead(t *testing.T) {
	earlier, later := pendingReadTime.Add(-time.Minute), pendingReadTime.Add(time.Minute)
	for _, tt := range []struct {
		present bool
		at      time.Time
		want    time.Time
	}{
		{true, earlier, earlier},
		{true, later, pendingReadTime},
		{false, earlier, pendingReadTime},
	} {
		db, rec := openRecorder(t, 1)
		rec.certs.present, rec.certs.at = tt.present, tt.at
		_, _ = logRun(t, db, stubMatcher{})
		if len(rec.saves) != 2 {
			t.Fatalf("%+v: %d saves, want 2", tt, len(rec.saves))
		}
		for _, save := range rec.saves {
			if got, ok := save[16].(time.Time); !ok || !got.Equal(tt.want) {
				t.Errorf("present %v, certificates read at %v: matched_at %v, want %v", tt.present, tt.at, save[16],
					tt.want)
			}
		}
	}
}

// Each pass's log ends with its disagreements: after the counts for sales,
// after the line of the verdicts removed for lots.
func TestTheDisagreementsEndEachPasssLog(t *testing.T) {
	db, rec := openRecorder(t, 1)
	rec.certs.present = true
	_, log := logRun(t, db, stubMatcher{})
	lines := strings.Split(strings.TrimSpace(log), "\n")
	var got []string
	for _, line := range lines {
		head, _, _ := strings.Cut(strings.TrimSpace(line), " ")
		if strings.HasPrefix(line, "Pokemon: 3 verdicts") {
			head = "removed"
		} else if strings.HasPrefix(line, "Pokemon:") {
			head = "matched with"
		}
		got = append(got, head)
	}
	want := []string{"matched with", "matched", "cert", "matched with", "matched", "removed", "cert"}
	if !slices.Equal(got, want) {
		t.Errorf("log lines %q, want %q:\n%s", got, want, log)
	}
}
