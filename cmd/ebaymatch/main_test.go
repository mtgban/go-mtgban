package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/auctionmatch"
	"github.com/mtgban/go-mtgban/ebaymatch"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/sealedtitle"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// stubMatcher and stubProducts stand in for the game's marketplace matchers,
// which the command only hands on.
type stubMatcher struct{}

func (stubMatcher) Match(slabtitle.Row) slabtitle.Verdict { return slabtitle.Verdict{} }

type stubProducts struct{}

func (stubProducts) Match(slabtitle.ProductRow) slabtitle.Verdict { return slabtitle.Verdict{} }

// fake records what the command asked of the database, the datastore and the
// package's run.
type fake struct {
	loads     []loadCall
	matches   []matchCall
	matchErr  error
	logLines  func(opts ebaymatch.Options)
	opened    int
	reported  []string
	reportErr error
	data      reportData
}

type loadCall struct {
	game, path string
	products   bool
}

type matchCall struct {
	game  matcher.Game
	date  time.Time
	opts  ebaymatch.Options
	m     slabtitle.Matcher
	pm    slabtitle.ProductMatcher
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
		load: func(game, path string, products bool) (slabtitle.Matcher, slabtitle.ProductMatcher, time.Time, error) {
			f.loads = append(f.loads, loadCall{game, path, products})
			if products {
				return stubMatcher{}, stubProducts{}, datastoreDay, nil
			}
			return stubMatcher{}, nil, datastoreDay, nil
		},
		match: func(_ context.Context, db *sql.DB, game matcher.Game, m slabtitle.Matcher, pm slabtitle.ProductMatcher,
			date time.Time, opts ebaymatch.Options) (ebaymatch.Result, error) {
			f.matches = append(f.matches, matchCall{game: game, date: date, opts: opts, m: m, pm: pm, dbNil: db == nil})
			if f.logLines != nil {
				f.logLines(opts)
			}
			return ebaymatch.Result{}, f.matchErr
		},
		report: func(_ context.Context, _ *sql.DB, game string) (reportData, error) {
			f.reported = append(f.reported, game)
			return f.data, f.reportErr
		},
		out: out,
	}, out
}

func TestMatchLoadsBothReadingsAndRuns(t *testing.T) {
	f := &fake{}
	d, out := harness(f, "postgres://x")
	code := run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if want := []loadCall{{"pokemon", "p.json", true}}; !slices.Equal(f.loads, want) {
		t.Errorf("loads %v, want %v", f.loads, want)
	}
	if len(f.matches) != 1 {
		t.Fatalf("%d runs, want 1", len(f.matches))
	}
	call := f.matches[0]
	if call.game != matcher.GamePokemon || !call.date.Equal(datastoreDay) || call.dbNil {
		t.Errorf("game %q date %v database nil %v", call.game, call.date, call.dbNil)
	}
	if call.m == nil || call.pm == nil {
		t.Errorf("matchers %v %v, want both", call.m, call.pm)
	}
	got := call.opts
	if !slices.Equal(got.Kinds, []string{"listing", "product"}) || got.All || got.DryRun || got.Batch != 1000 || got.Log == nil {
		t.Errorf("options %+v", got)
	}
}

// Every game with a marketplace reading is one -game away: Magic's,
// Yu-Gi-Oh!'s and One Piece's runs are each handed their game, its own
// datastore and both its readings.
func TestMatchRunsAnotherGame(t *testing.T) {
	for _, game := range []matcher.Game{matcher.GameMagic, matcher.GameYuGiOh, matcher.GameOnePiece} {
		f := &fake{}
		d, out := harness(f, "postgres://x")
		code := run(context.Background(), []string{"match", "-game", string(game), "-datastore", "m.json"}, d)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", game, code, out)
		}
		if want := []loadCall{{string(game), "m.json", true}}; !slices.Equal(f.loads, want) {
			t.Errorf("%s: loads %v, want %v", game, f.loads, want)
		}
		if len(f.matches) != 1 || f.matches[0].game != game {
			t.Errorf("runs %+v, want one of %s", f.matches, game)
		}
	}
}

func TestTheFlagsReachTheRun(t *testing.T) {
	f := &fake{}
	d, out := harness(f, "postgres://x")
	args := []string{"match", "-game", "pokemon", "-datastore", "p.json", "-kind", "listing", "-all", "-dry-run", "-batch", "7"}
	code := run(context.Background(), args, d)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	got := f.matches[0].opts
	if !slices.Equal(got.Kinds, []string{"listing"}) || !got.All || !got.DryRun || got.Batch != 7 {
		t.Errorf("options %+v", got)
	}
	// Listings alone need no product reading.
	if want := []loadCall{{"pokemon", "p.json", false}}; !slices.Equal(f.loads, want) {
		t.Errorf("loads %v, want %v", f.loads, want)
	}
	if f.matches[0].pm != nil {
		t.Error("a product matcher was handed to a listings-only run")
	}
}

func TestTheRunsLogIsPrintedWithThePrefixAndTheCountsIndented(t *testing.T) {
	f := &fake{}
	f.logLines = func(opts ebaymatch.Options) {
		opts.Log("%s: %d %s matched with %s (%s)", "Pokemon", 5, "listings", "ebay-1", "saved")
		opts.Log("  %-28s %d", "unmatched", 5)
	}
	d, out := harness(f, "postgres://x")
	code := run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	want := "[EBAYMATCH] Pokemon: 5 listings matched with ebay-1 (saved)\n  unmatched                    5\n"
	if out.String() != want {
		t.Errorf("output %q, want %q", out, want)
	}
}

// troubledMatcher is a marketplace matcher whose catalog does not bear out
// some of its data (slabtitle's PokemonMarket.CatalogProblems).
type troubledMatcher struct{ problems []string }

func (troubledMatcher) Match(slabtitle.Row) slabtitle.Verdict { return slabtitle.Verdict{} }

func (m troubledMatcher) CatalogProblems() []string { return m.problems }

func TestTheMatchersCatalogProblemsArePrintedOnceBeforeTheRun(t *testing.T) {
	f := &fake{}
	f.logLines = func(opts ebaymatch.Options) { opts.Log("Pokemon: 5 listings matched") }
	d, out := harness(f, "postgres://x")
	d.load = func(string, string, bool) (slabtitle.Matcher, slabtitle.ProductMatcher, time.Time, error) {
		return troubledMatcher{[]string{"a series is not read", "another is not"}}, stubProducts{}, datastoreDay, nil
	}
	code := run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	want := "[EBAYMATCH] pokemon datastore: a series is not read\n" +
		"[EBAYMATCH] pokemon datastore: another is not\n" +
		"[EBAYMATCH] Pokemon: 5 listings matched\n"
	if out.String() != want {
		t.Errorf("output %q, want %q", out, want)
	}
	d, out = harness(&fake{}, "postgres://x")
	d.load = func(string, string, bool) (slabtitle.Matcher, slabtitle.ProductMatcher, time.Time, error) {
		return troubledMatcher{}, stubProducts{}, datastoreDay, nil
	}
	code = run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 0 || out.Len() != 0 {
		t.Errorf("no problems: exit %d, output %q; want 0 and nothing", code, out)
	}
}

func TestAGameWithoutAMarketplaceReadingIsRefused(t *testing.T) {
	for _, args := range [][]string{
		{"match", "-game", "gundam", "-datastore", "p.json"},
		{"report", "-game", "gundam"},
		{"match", "-game", "chess", "-datastore", "p.json"},
		{"match", "-datastore", "p.json"},
		{"report"},
	} {
		f := &fake{}
		d, out := harness(f, "postgres://x")
		code := run(context.Background(), args, d)
		if code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
		if f.opened != 0 || len(f.loads) != 0 || len(f.matches) != 0 || len(f.reported) != 0 {
			t.Errorf("%v: the database was opened %d times, datastore loaded %d, run %d, reported %d",
				args, f.opened, len(f.loads), len(f.matches), len(f.reported))
		}
		if !strings.Contains(out.String(), "pokemon") {
			t.Errorf("%v: the games with a reading are not named: %s", args, out)
		}
	}
}

func TestKindFlag(t *testing.T) {
	for _, tt := range []struct {
		kind  string
		want  []string
		usage bool
	}{
		{"listing", []string{"listing"}, false},
		{"product", []string{"product"}, false},
		{"both", []string{"listing", "product"}, false},
		{"lot", nil, true},
		{"", nil, true},
		{"Listing", nil, true},
	} {
		f := &fake{}
		d, out := harness(f, "postgres://x")
		code := run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json", "-kind", tt.kind}, d)
		if tt.usage {
			if code != 2 || len(f.matches) != 0 || f.opened != 0 || len(f.loads) != 0 {
				t.Errorf("-kind %q: exit %d, %d runs, %d opened; want 2 and nothing touched", tt.kind, code, len(f.matches), f.opened)
			}
			if !strings.Contains(out.String(), tt.kind) {
				t.Errorf("-kind %q: the message does not name it: %s", tt.kind, out)
			}
			continue
		}
		if code != 0 || len(f.matches) != 1 || !slices.Equal(f.matches[0].opts.Kinds, tt.want) {
			t.Errorf("-kind %q: exit %d, runs %+v, want kinds %v", tt.kind, code, f.matches, tt.want)
		}
	}
}

func TestMissingDSNIsAnError(t *testing.T) {
	for _, args := range [][]string{
		{"match", "-game", "pokemon", "-datastore", "p.json"},
		{"report", "-game", "pokemon"},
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

func TestTheDSNIsNeverPrinted(t *testing.T) {
	f := &fake{matchErr: errors.New("boom")}
	d, out := harness(f, "postgres://secret-user:secret-pass@db/x")
	run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	run(context.Background(), []string{"report", "-game", "pokemon"}, d)
	if strings.Contains(out.String(), "secret") {
		t.Errorf("the connection string is printed: %s", out)
	}
}

func TestAFailureExitsOneAndPrintsTheError(t *testing.T) {
	f := &fake{matchErr: errors.New("interrupted after 2 listings matched (all saved): context canceled")}
	d, out := harness(f, "postgres://x")
	code := run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 1 || !strings.Contains(out.String(), "[EBAYMATCH] interrupted after 2 listings matched") {
		t.Errorf("exit %d, output %s", code, out)
	}

	f = &fake{}
	d, _ = harness(f, "postgres://x")
	d.load = func(string, string, bool) (slabtitle.Matcher, slabtitle.ProductMatcher, time.Time, error) {
		return nil, nil, time.Time{}, errors.New("no such file")
	}
	code = run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 1 || len(f.matches) != 0 {
		t.Errorf("a datastore error: exit %d, %d runs; want 1 and none", code, len(f.matches))
	}

	d, out = harness(f, "postgres://x")
	d.open = func(string) (*sql.DB, error) { return nil, errors.New("connection refused") }
	code = run(context.Background(), []string{"match", "-game", "pokemon", "-datastore", "p.json"}, d)
	if code != 1 || !strings.Contains(out.String(), "connection refused") {
		t.Errorf("a database error: exit %d, output %s", code, out)
	}

	f = &fake{reportErr: errors.New("permission denied")}
	d, out = harness(f, "postgres://x")
	code = run(context.Background(), []string{"report", "-game", "pokemon"}, d)
	if code != 1 || !strings.Contains(out.String(), "permission denied") {
		t.Errorf("a report error: exit %d, output %s", code, out)
	}
}

func TestUsageErrorsExitTwoAndHelpExitsZero(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want int
	}{
		{nil, 2},
		{[]string{"polish"}, 2},
		{[]string{"match", "-game", "pokemon"}, 2},
		{[]string{"match", "-game", "pokemon", "-datastore", "p.json", "-batch", "0"}, 2},
		{[]string{"match", "-nonsense"}, 2},
		{[]string{"match", "-game", "pokemon", "-datastore", "p.json", "listing", "-dry-run"}, 2},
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

func TestReportPrintsCountsTheShareAndTheTitles(t *testing.T) {
	f := &fake{data: reportData{
		lines:     []reportLine{{"listing", "matched", "", 7}, {"listing", "rejected", "language", 3}, {"product", "matched", "", 2}},
		live:      10,
		effective: 6,
		routes:    []reasonCount{{"own title; product matched", 5}, {"product product_record; listing unmatched no_card", 1}},
		none:      []reasonCount{{"unmatched", 3}, {"refused", 1}},
		titles:    []titleCount{{"Invented Dragon 4/102 PSA 9", 2}},
	}}
	d, out := harness(f, "postgres://x")
	code := run(context.Background(), []string{"report", "-game", "pokemon"}, d)
	if code != 0 || !slices.Equal(f.reported, []string{"Pokemon"}) {
		t.Fatalf("exit %d, reported %v: %s", code, f.reported, out)
	}
	for _, want := range []string{
		"[EBAYMATCH] Pokemon verdicts by kind, status and reason",
		"listing  rejected         language             3",
		"[EBAYMATCH] live listings with an effective match: 6 of 10 (60.0%)",
		"       5  own title; product matched",
		"[EBAYMATCH] live listings with none, by why",
		"  unmatched        3",
		"[EBAYMATCH] titles that most often end without a card",
		"     2  Invented Dragon 4/102 PSA 9",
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
	code := run(context.Background(), []string{"report", "-game", "pokemon"}, d)
	if code != 0 || !strings.Contains(out.String(), "nothing stored") {
		t.Errorf("exit %d: %s", code, out)
	}
}

func TestAnErrorNeverShowsTheDSN(t *testing.T) {
	const dsn = "postgres://secret-user:secret-pass@db.invalid/x"
	for _, args := range [][]string{
		{"match", "-game", "pokemon", "-datastore", "p.json"},
		{"report", "-game", "pokemon"},
	} {
		// The driver echoes the string it could not open.
		f := &fake{}
		d, out := harness(f, dsn)
		d.open = func(got string) (*sql.DB, error) { return nil, errors.New("cannot open " + got) }
		code := run(context.Background(), args, d)
		if code != 1 || strings.Contains(out.String(), "secret") {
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

func TestEveryMarketplaceGameIsStored(t *testing.T) {
	for _, game := range slabtitle.MarketplaceGames() {
		_, known := auctionmatch.StoredName(game)
		if !known {
			t.Errorf("%s has a marketplace reading but no stored name", game)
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

// sealedFake records what the command asked of the sealed pass: its
// datastore loads, its runs and its reports.
type sealedFake struct {
	loads    []loadCall
	matches  []sealedCall
	reported []string
	lines    []reportLine
	logLines func(opts ebaymatch.Options)
}

type sealedCall struct {
	game  matcher.Game
	date  time.Time
	opts  ebaymatch.Options
	m     *sealedtitle.Matcher
	dbNil bool
}

// sealedHarness is harness with the sealed pass standing in too; its
// matcher is an empty one, which the command only hands on.
func sealedHarness(t *testing.T, f *fake, s *sealedFake) (*deps, *bytes.Buffer) {
	t.Helper()
	d, out := harness(f, "postgres://x")
	d.sealedLoad = func(game, path string) (*sealedtitle.Matcher, time.Time, error) {
		s.loads = append(s.loads, loadCall{game: game, path: path})
		m, err := sealedtitle.New(matcher.Game(game), matcher.NewBackend())
		return m, datastoreDay, err
	}
	d.sealedMatch = func(_ context.Context, db *sql.DB, game matcher.Game, m *sealedtitle.Matcher, date time.Time,
		opts ebaymatch.Options) (ebaymatch.Counts, error) {
		s.matches = append(s.matches, sealedCall{game: game, date: date, opts: opts, m: m, dbNil: db == nil})
		if s.logLines != nil {
			s.logLines(opts)
		}
		return ebaymatch.Counts{}, f.matchErr
	}
	d.sealedReport = func(_ context.Context, _ *sql.DB, game string) ([]reportLine, error) {
		s.reported = append(s.reported, game)
		return s.lines, f.reportErr
	}
	return d, out
}

// -kind sealed runs the sealed pass alone: it loads the game's catalogue
// for the sealed matcher, never the slab matchers, and hands the run the
// flags; neither the listing nor the product pass is run.
func TestKindSealedRunsTheSealedPassAlone(t *testing.T) {
	f, s := &fake{}, &sealedFake{}
	d, out := sealedHarness(t, f, s)
	args := []string{"match", "-kind", "sealed", "-game", "pokemon", "-datastore", "p.json", "-all", "-dry-run",
		"-batch", "7"}
	code := run(context.Background(), args, d)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if len(f.loads) != 0 || len(f.matches) != 0 {
		t.Errorf("the slab matchers were loaded %d times and run %d times", len(f.loads), len(f.matches))
	}
	if want := []loadCall{{game: "pokemon", path: "p.json"}}; !slices.Equal(s.loads, want) {
		t.Errorf("sealed loads %v, want %v", s.loads, want)
	}
	if len(s.matches) != 1 {
		t.Fatalf("%d sealed runs, want 1", len(s.matches))
	}
	call := s.matches[0]
	if call.game != matcher.GamePokemon || !call.date.Equal(datastoreDay) || call.dbNil || call.m == nil {
		t.Errorf("game %q date %v database nil %v matcher %v", call.game, call.date, call.dbNil, call.m)
	}
	if !call.opts.All || !call.opts.DryRun || call.opts.Batch != 7 || call.opts.Log == nil {
		t.Errorf("options %+v", call.opts)
	}
	if f.opened != 1 {
		t.Errorf("%d databases opened, want 1", f.opened)
	}
}

// Every game of the sealed pass is one -game away.
func TestKindSealedRunsEverySealedGame(t *testing.T) {
	for _, game := range sealedtitle.Games() {
		f, s := &fake{}, &sealedFake{}
		d, out := sealedHarness(t, f, s)
		code := run(context.Background(), []string{"match", "-kind", "sealed", "-game", string(game), "-datastore",
			"m.json"}, d)
		if code != 0 || len(s.matches) != 1 || s.matches[0].game != game {
			t.Errorf("%s: exit %d, runs %+v: %s", game, code, s.matches, out)
		}
	}
}

// both is still the listings and the products: it never runs the sealed pass.
func TestKindBothDoesNotRunTheSealedPass(t *testing.T) {
	for _, kind := range []string{"both", "listing", "product"} {
		f, s := &fake{}, &sealedFake{}
		d, out := sealedHarness(t, f, s)
		code := run(context.Background(), []string{"match", "-kind", kind, "-game", "pokemon", "-datastore", "p.json"}, d)
		if code != 0 || len(f.matches) != 1 || len(s.loads) != 0 || len(s.matches) != 0 {
			t.Errorf("-kind %s: exit %d, %d runs, %d sealed loads, %d sealed runs: %s", kind, code, len(f.matches),
				len(s.loads), len(s.matches), out)
		}
	}
}

// A game outside the sealed pass is a usage error under -kind sealed, before
// anything is loaded or opened, and the message names the sealed games.
func TestKindSealedRefusesAGameOutsideTheSealedPass(t *testing.T) {
	for _, args := range [][]string{
		{"match", "-kind", "sealed", "-game", "lorcana", "-datastore", "p.json"},
		{"match", "-kind", "sealed", "-game", "gundam", "-datastore", "p.json"},
		{"match", "-kind", "sealed", "-datastore", "p.json"},
		{"report", "-kind", "sealed", "-game", "lorcana"},
	} {
		f, s := &fake{}, &sealedFake{}
		d, out := sealedHarness(t, f, s)
		code := run(context.Background(), args, d)
		if code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
		if f.opened != 0 || len(s.loads) != 0 || len(s.matches) != 0 || len(s.reported) != 0 {
			t.Errorf("%v: opened %d, sealed loads %d, runs %d, reports %d", args, f.opened, len(s.loads),
				len(s.matches), len(s.reported))
		}
		if !strings.Contains(out.String(), "sealed") || !strings.Contains(out.String(), "onepiece") {
			t.Errorf("%v: the message does not name the sealed games: %s", args, out)
		}
	}
	// A sealed match still needs its datastore.
	f, s := &fake{}, &sealedFake{}
	d, _ := sealedHarness(t, f, s)
	if code := run(context.Background(), []string{"match", "-kind", "sealed", "-game", "pokemon"}, d); code != 2 ||
		len(s.loads) != 0 {
		t.Errorf("no -datastore: exit %d, %d loads; want 2 and none", code, len(s.loads))
	}
}

// The sealed run's log is printed as the others' are: a heading with the
// prefix, the counts indented.
func TestTheSealedRunsLogIsPrintedWithThePrefix(t *testing.T) {
	f, s := &fake{}, &sealedFake{}
	s.logLines = func(opts ebaymatch.Options) {
		opts.Log("%s: %d %s matched with %s (%s)", "Pokemon", 3, "sealed listings", "ebay-sealed-pokemon-2", "saved")
		opts.Log("  %-28s %d", "matched", 3)
	}
	d, out := sealedHarness(t, f, s)
	code := run(context.Background(), []string{"match", "-kind", "sealed", "-game", "pokemon", "-datastore", "p.json"}, d)
	want := "[EBAYMATCH] Pokemon: 3 sealed listings matched with ebay-sealed-pokemon-2 (saved)\n" +
		"  matched                      3\n"
	if code != 0 || out.String() != want {
		t.Errorf("exit %d, output %q, want %q", code, out, want)
	}
}

// A failure of the sealed run, its datastore or its database exits 1.
func TestASealedFailureExitsOne(t *testing.T) {
	args := []string{"match", "-kind", "sealed", "-game", "pokemon", "-datastore", "p.json"}
	f, s := &fake{matchErr: errors.New("interrupted after 2 sealed listings matched")}, &sealedFake{}
	d, out := sealedHarness(t, f, s)
	if code := run(context.Background(), args, d); code != 1 ||
		!strings.Contains(out.String(), "[EBAYMATCH] interrupted after 2 sealed listings matched") {
		t.Errorf("a run error: exit %d, output %s", code, out)
	}
	f, s = &fake{}, &sealedFake{}
	d, out = sealedHarness(t, f, s)
	d.sealedLoad = func(string, string) (*sealedtitle.Matcher, time.Time, error) {
		return nil, time.Time{}, errors.New("no such file")
	}
	if code := run(context.Background(), args, d); code != 1 || len(s.matches) != 0 || f.opened != 0 ||
		!strings.Contains(out.String(), "datastore: no such file") {
		t.Errorf("a datastore error: exit %d, %d runs, %d opened, output %s", code, len(s.matches), f.opened, out)
	}
	f, s = &fake{}, &sealedFake{}
	d, out = sealedHarness(t, f, s)
	d.open = func(string) (*sql.DB, error) { return nil, errors.New("connection refused") }
	if code := run(context.Background(), args, d); code != 1 || len(s.matches) != 0 ||
		!strings.Contains(out.String(), "database: connection refused") {
		t.Errorf("a database error: exit %d, output %s", code, out)
	}
}

// report -kind sealed prints the sealed counts by status and reason, and
// nothing of the listings; report without it does not read the sealed ones.
func TestReportKindSealedPrintsTheSealedCounts(t *testing.T) {
	f, s := &fake{}, &sealedFake{lines: []reportLine{
		{"sealed", "matched", "", 7}, {"sealed", "rejected", "several_units", 3},
		{"sealed", "not matched yet", "", 1},
	}}
	d, out := sealedHarness(t, f, s)
	code := run(context.Background(), []string{"report", "-kind", "sealed", "-game", "pokemon"}, d)
	if code != 0 || !slices.Equal(s.reported, []string{"Pokemon"}) || len(f.reported) != 0 {
		t.Fatalf("exit %d, sealed reported %v, reported %v: %s", code, s.reported, f.reported, out)
	}
	want := "[EBAYMATCH] Pokemon sealed verdicts by status and reason (the live sealed listings)\n" +
		"  sealed   matched                               7\n" +
		"  sealed   rejected         several_units        3\n" +
		"  sealed   not matched yet                       1\n"
	if out.String() != want {
		t.Errorf("output\n%s\nwant\n%s", out, want)
	}

	f, s = &fake{}, &sealedFake{}
	d, out = sealedHarness(t, f, s)
	code = run(context.Background(), []string{"report", "-kind", "sealed", "-game", "magic"}, d)
	if code != 0 || out.String() != "[EBAYMATCH] nothing stored for Magic: no live sealed listings\n" {
		t.Errorf("an empty sealed report: exit %d, output %q", code, out)
	}

	f, s = &fake{}, &sealedFake{}
	d, _ = sealedHarness(t, f, s)
	code = run(context.Background(), []string{"report", "-game", "pokemon"}, d)
	if code != 0 || len(s.reported) != 0 || len(f.reported) != 1 {
		t.Errorf("a plain report: exit %d, sealed reported %v, reported %v", code, s.reported, f.reported)
	}
}

// Every game of the sealed pass is stored by the newspaper, under the name
// its sealed rows are read by.
func TestEverySealedGameIsStored(t *testing.T) {
	for _, game := range sealedtitle.Games() {
		if _, known := auctionmatch.StoredName(game); !known {
			t.Errorf("%s is in the sealed pass but has no stored name", game)
		}
	}
}
