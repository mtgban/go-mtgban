package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/auctionmatch"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// fake stands in for the database, the datastore and the package's run, and
// records what the command asked of them.
type fake struct {
	matchCalls []matchCall
	matchErr   error
	logLines   func(opts auctionmatch.Options)
	// reported are the kinds the report was asked for.
	reportKinds [][]string
	reportErr   error
	empty       bool
	reported    bool
	// loaded are the game and datastore path load was asked for; opened the
	// databases open handed out.
	loaded []loadCall
	opened []*sql.DB
}

type loadCall struct{ game, path string }

type matchCall struct {
	game matcher.Game
	date time.Time
	opts auctionmatch.Options
	db   *sql.DB
	m    slabtitle.Matcher
}

// datastoreDay is the meta.date the harness's datastore states.
var datastoreDay = time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)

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
			db, err := sql.Open("postgres", "postgres://nobody@127.0.0.1:1/none")
			f.opened = append(f.opened, db)
			return db, err
		},
		load: func(game, path string) (slabtitle.Matcher, time.Time, error) {
			f.loaded = append(f.loaded, loadCall{game, path})
			return nil, datastoreDay, nil
		},
		match: func(_ context.Context, db *sql.DB, game matcher.Game, m slabtitle.Matcher, date time.Time, opts auctionmatch.Options) (auctionmatch.Result, error) {
			f.matchCalls = append(f.matchCalls, matchCall{game: game, date: date, opts: opts, db: db, m: m})
			if f.logLines != nil {
				f.logLines(opts)
			}
			return auctionmatch.Result{}, f.matchErr
		},
		report: func(_ context.Context, _ *sql.DB, _ string, kinds []string) ([]reportLine, []titleCount, error) {
			f.reported = true
			f.reportKinds = append(f.reportKinds, kinds)
			if f.reportErr != nil {
				return nil, nil, f.reportErr
			}
			if f.empty {
				return nil, nil, nil
			}
			return []reportLine{{"sale", "fanatics", "matched", "", 7}, {"sale", "fanatics", "rejected", "language", 3},
					{"lot", "fanatics", "ambiguous", "year", 2}},
				[]titleCount{{"lot", "1999 Pokemon Some Title", 2}}, nil
		},
		out: out,
	}, out
}

func TestMatchHandsThePackageTheGameTheDatastoreDateAndTheFlags(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want auctionmatch.Options
	}{
		{nil, auctionmatch.Options{Kinds: []string{"sale", "lot"}, Batch: 1000}},
		{[]string{"-kind", "lot", "-all"}, auctionmatch.Options{Kinds: []string{"lot"}, All: true, Batch: 1000}},
		{[]string{"-kind", "sale", "-dry-run", "-batch", "7"}, auctionmatch.Options{Kinds: []string{"sale"}, DryRun: true, Batch: 7}},
	} {
		f := &fake{}
		d, out := harness(f, "postgres://x")
		args := append([]string{"match", "-game", "onepiece", "-datastore", "p.json"}, tt.args...)
		code := run(context.Background(), args, d)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", tt.args, code, out)
		}
		if len(f.matchCalls) != 1 {
			t.Fatalf("%v: %d runs, want 1", tt.args, len(f.matchCalls))
		}
		call := f.matchCalls[0]
		if call.game != matcher.GameOnePiece || !call.date.Equal(datastoreDay) {
			t.Errorf("%v: game %q date %v", tt.args, call.game, call.date)
		}
		got := call.opts
		got.Log = nil
		if got.All != tt.want.All || got.DryRun != tt.want.DryRun || got.Batch != tt.want.Batch || !slices.Equal(got.Kinds, tt.want.Kinds) {
			t.Errorf("%v: options %+v, want %+v", tt.args, got, tt.want)
		}
	}
}

func TestTheRunsLogIsPrintedWithThePrefixAndTheCountsIndented(t *testing.T) {
	f := &fake{}
	f.logLines = func(opts auctionmatch.Options) {
		opts.Log("%s: %d %s matched with %s (%s)", "Pokemon", 5, "sales", "pokemon-9", "saved")
		opts.Log("  %-28s %d", "unmatched", 5)
	}
	d, out := harness(f, "postgres://x")
	code := run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	want := "[AUCTIONMATCH] Pokemon: 5 sales matched with pokemon-9 (saved)\n  unmatched                    5\n"
	if out.String() != want {
		t.Errorf("output %q, want %q", out, want)
	}
}

// troubledMatcher is a matcher whose catalog does not bear out some of its
// data (slabtitle's Pokemon.CatalogProblems).
type troubledMatcher struct{ problems []string }

func (troubledMatcher) Match(slabtitle.Row) slabtitle.Verdict { return slabtitle.Verdict{} }

func (m troubledMatcher) CatalogProblems() []string { return m.problems }

func TestTheMatchersCatalogProblemsArePrintedOnceBeforeTheRun(t *testing.T) {
	f := &fake{}
	f.logLines = func(opts auctionmatch.Options) { opts.Log("Pokemon: 5 sales matched") }
	d, out := harness(f, "postgres://x")
	d.load = func(string, string) (slabtitle.Matcher, time.Time, error) {
		return troubledMatcher{[]string{"a series is not read", "another is not"}}, datastoreDay, nil
	}
	code := run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	want := "[AUCTIONMATCH] pokemon datastore: a series is not read\n" +
		"[AUCTIONMATCH] pokemon datastore: another is not\n" +
		"[AUCTIONMATCH] Pokemon: 5 sales matched\n"
	if out.String() != want {
		t.Errorf("output %q, want %q", out, want)
	}
	d, out = harness(&fake{}, "postgres://x")
	d.load = func(string, string) (slabtitle.Matcher, time.Time, error) {
		return troubledMatcher{}, datastoreDay, nil
	}
	code = run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 0 || out.Len() != 0 {
		t.Errorf("no problems: exit %d, output %q; want 0 and nothing", code, out)
	}
}

func TestAFailedRunExitsOneAndPrintsTheError(t *testing.T) {
	f := &fake{matchErr: errors.New("interrupted after 2 sales matched (all saved): context canceled")}
	d, out := harness(f, "postgres://x")
	code := run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.Contains(out.String(), "[AUCTIONMATCH] interrupted after 2 sales matched") {
		t.Errorf("the error is not printed: %s", out)
	}
}

func TestADatastoreOrDatabaseErrorExitsOne(t *testing.T) {
	f := &fake{}
	d, _ := harness(f, "postgres://x")
	d.load = func(string, string) (slabtitle.Matcher, time.Time, error) {
		return nil, time.Time{}, errors.New("no such file")
	}
	code := run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 1 || len(f.matchCalls) != 0 {
		t.Errorf("exit %d, %d runs; want 1 and none", code, len(f.matchCalls))
	}
	d, out := harness(f, "postgres://x")
	d.open = func(string) (*sql.DB, error) { return nil, errors.New("connection refused") }
	code = run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.Contains(out.String(), "connection refused") {
		t.Errorf("the error is not printed: %s", out)
	}
	f = &fake{reportErr: errors.New("permission denied")}
	d, _ = harness(f, "postgres://x")
	code = run(context.Background(), []string{"report", "-game", "pokemon"}, d)
	if code != 1 {
		t.Errorf("report: exit %d, want 1", code)
	}
}

func TestNoDSNStopsBeforeTheDatastoreIsOpened(t *testing.T) {
	store := &fake{}
	d, out := harness(store, "")
	loaded := false
	d.load = func(string, string) (slabtitle.Matcher, time.Time, error) {
		loaded = true
		return nil, time.Time{}, nil
	}
	code := run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 1 || loaded {
		t.Errorf("exit %d, datastore loaded %v; want 1 and not loaded", code, loaded)
	}
	if !strings.Contains(out.String(), "AUCTION_DSN") {
		t.Errorf("the message does not name the variable: %s", out)
	}
}

func TestUnknownGameAndCommandAreRefused(t *testing.T) {
	for _, args := range [][]string{
		{"match", "-game", "chess", "-datastore", "p.json"},
		{"match", "-game", "pokemon"},
		{"match", "-game", "pokemon", "-datastore", "p.json", "lot", "-dry-run"},
		{"polish"},
		{},
	} {
		store := &fake{}
		d, _ := harness(store, "postgres://x")
		code := run(context.Background(), args, d)
		if code != 1 {
			t.Errorf("%v: exit %d, want 1", args, code)
		}
	}
}

func TestReportPrintsCountsAndTheCommonestTitles(t *testing.T) {
	store := &fake{}
	d, out := harness(store, "postgres://x")
	code := run(context.Background(), []string{"report", "-game", "pokemon"}, d)
	if code != 0 || !store.reported {
		t.Fatalf("exit %d, reported %v", code, store.reported)
	}
	for _, want := range []string{"sale", "lot", "fanatics", "matched", "7", "language", "1999 Pokemon Some Title"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("report lacks %q: %s", want, out)
		}
	}
}

func TestAnEmptyReportAndHelpAreNotFailures(t *testing.T) {
	store := &fake{empty: true}
	d, out := harness(store, "postgres://x")
	code := run(context.Background(), []string{"report", "-game", "pokemon"}, d)
	if code != 0 {
		t.Errorf("empty report: exit %d, want 0", code)
	}
	if !strings.Contains(out.String(), "nothing stored") {
		t.Errorf("an empty report does not say so: %s", out)
	}
	d, _ = harness(&fake{}, "postgres://x")
	code = run(context.Background(), []string{"match", "-h"}, d)
	if code != 0 {
		t.Errorf("-h: exit %d, want 0", code)
	}
}

func TestAnUnknownCommandIsNamedBeforeAnythingElse(t *testing.T) {
	d, out := harness(&fake{}, "postgres://x")
	code := run(context.Background(), []string{"polish"}, d)
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.Contains(out.String(), "unknown command") {
		t.Errorf("the message should name the unknown command, not a missing game: %s", out)
	}
}

func TestAnUnknownKindIsAUsageError(t *testing.T) {
	store := &fake{}
	d, out := harness(store, "postgres://x")
	code := run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json", "-kind", "sales"}, d)
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if len(store.matchCalls) != 0 {
		t.Errorf("ran %d times before refusing the kind", len(store.matchCalls))
	}
	if !strings.Contains(out.String(), "-kind") {
		t.Errorf("the message does not name the flag: %s", out)
	}
}

func TestKindFiltersTheReport(t *testing.T) {
	for _, tt := range []struct {
		args  []string
		kinds []string
	}{
		{nil, []string{"sale", "lot"}},
		{[]string{"-kind", "both"}, []string{"sale", "lot"}},
		{[]string{"-kind", "lot"}, []string{"lot"}},
		{[]string{"-kind", "sale"}, []string{"sale"}},
	} {
		store := &fake{}
		d, out := harness(store, "postgres://x")
		code := run(context.Background(), append([]string{"report", "-game", "pokemon"}, tt.args...), d)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", tt.args, code, out)
		}
		if len(store.reportKinds) != 1 || !slices.Equal(store.reportKinds[0], tt.kinds) {
			t.Errorf("%v: report asked for kinds %v, want %v", tt.args, store.reportKinds, tt.kinds)
		}
	}
}

func TestTheReportNamesTheKindBesideATitle(t *testing.T) {
	d, out := harness(&fake{}, "postgres://x")
	run(context.Background(), []string{"report", "-game", "pokemon"}, d)
	if !strings.Contains(out.String(), "lot   1999 Pokemon Some Title") {
		t.Errorf("the title is not shown with its kind: %s", out)
	}
}

// After the first signal the signal handling is stopped, so a second signal
// kills a process stuck in a save or prune that no cancellation reaches.
func TestTheFirstSignalRestoresTheDefaultHandling(t *testing.T) {
	stopped := make(chan struct{})
	var once sync.Once
	var cancelSignal context.CancelFunc
	var asked []os.Signal
	notify := func(parent context.Context, signals ...os.Signal) (context.Context, context.CancelFunc) {
		asked = signals
		ctx, cancel := context.WithCancel(parent)
		cancelSignal = cancel
		return ctx, func() { once.Do(func() { close(stopped) }); cancel() }
	}
	ctx, stop := notifyContext(context.Background(), notify)
	defer stop()
	if !slices.Contains(asked, os.Interrupt) || !slices.Contains(asked, os.Signal(syscall.SIGTERM)) {
		t.Errorf("listened for %v, want an interrupt and SIGTERM", asked)
	}
	select {
	case <-stopped:
		t.Fatal("the handling stopped before any signal")
	default:
	}
	cancelSignal() // what the first signal does
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the first signal did not stop the signal handling")
	}
	if ctx.Err() == nil {
		t.Error("the run's context was not cancelled by the signal")
	}
}

func TestEachGameIsLoadedAndRunUnderItsOwnName(t *testing.T) {
	for _, tt := range []struct{ game, path string }{
		{"pokemon", "pokemon.json"}, {"onepiece", "ops.json"}, {"yugioh", "ygo.json"}, {"magic", "m.json"},
		{"gundam", "g.json"}, {"riftbound", "r.json"}, {"lorcana", "l.json"},
	} {
		f := &fake{}
		d, out := harness(f, "postgres://x")
		code := run(context.Background(), []string{"match", "-game", tt.game, "-datastore", tt.path}, d)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", tt.game, code, out)
		}
		if !slices.Equal(f.loaded, []loadCall{{tt.game, tt.path}}) {
			t.Errorf("%s: loaded %v, want its own datastore %s", tt.game, f.loaded, tt.path)
		}
		if len(f.matchCalls) != 1 || string(f.matchCalls[0].game) != tt.game {
			t.Errorf("%s: ran %+v, want one run of that game", tt.game, f.matchCalls)
		}
	}
}

func TestTheOpenedDatabaseIsTheOneRunUsesAndIsClosedAfterwards(t *testing.T) {
	f := &fake{}
	d, out := harness(f, "postgres://x")
	code := run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if len(f.opened) != 1 || len(f.matchCalls) != 1 || f.matchCalls[0].db != f.opened[0] {
		t.Fatalf("opened %d databases; the run got another one than the opened one", len(f.opened))
	}
	err := f.opened[0].Ping()
	if err == nil || !strings.Contains(err.Error(), "closed") {
		t.Errorf("the database is not closed after the run: ping gave %v", err)
	}
}

// The datastore's date is its meta.date, whatever the file's own time: the
// Gundam datastore is rewritten to state 2001-02-03 and stamped 2020-01-02.
func TestTheDatastoreDateIsItsMetaDate(t *testing.T) {
	source := os.Getenv("GUNDAM_PATH")
	if source == "" {
		t.Skip("Need GUNDAM_PATH set to run this test")
	}
	document, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Meta struct {
			Date string `json:"date"`
		} `json:"meta"`
	}
	err = json.Unmarshal(document, &envelope)
	if err != nil {
		t.Fatal(err)
	}
	stated := []byte(`"date":"` + envelope.Meta.Date + `"`)
	if !bytes.Contains(document, stated) {
		t.Fatalf("the datastore does not spell its date as %s", stated)
	}
	path := filepath.Join(t.TempDir(), "gundam.json")
	err = os.WriteFile(path, bytes.Replace(document, stated, []byte(`"date":"2001-02-03"`), 1), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	stamp := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	err = os.Chtimes(path, stamp, stamp)
	if err != nil {
		t.Fatal(err)
	}
	m, date, err := loadMatcher("gundam", path)
	if err != nil {
		t.Fatal(err)
	}
	if m == nil || !date.Equal(time.Date(2001, 2, 3, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("matcher %v, date %v; want a matcher and 2001-02-03", m, date)
	}
}

// A datastore stating no date is refused before any matcher is built, with
// its path in the error.
func TestADatastoreWithoutADateIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "undated.json")
	err := os.WriteFile(path, []byte(`{"meta": {"version": "1"}, "data": {"game": "gundam", "sets": {}, "cards": []}}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = loadMatcher("gundam", path)
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "meta.date") {
		t.Errorf("err %v, want one naming %s and its missing meta.date", err, path)
	}
	err = match(context.Background(), &deps{load: loadMatcher}, "", matcher.GameGundam, path, auctionmatch.Options{})
	if err == nil || strings.Count(err.Error(), path) != 1 {
		t.Errorf("match: err %v, want one naming %s once", err, path)
	}
}
