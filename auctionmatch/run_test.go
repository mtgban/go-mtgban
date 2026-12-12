package auctionmatch

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/internal/matchrun"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// fakeStore hands out rows in batches and records what it was asked.
type fakeStore struct {
	rows      []slabtitle.Row
	allAsked  []bool
	gameAsked []string
	// versionAsked are the matcher versions pending was asked with, and
	// versionSaved those save was.
	versionAsked []string
	versionSaved []string
	kindAsked    []string
	saved        [][]slabtitle.Verdict
	savedRows    []slabtitle.Row
	saveErrAt    int // 1-based batch whose save fails; 0 for none
	// skipping is how many rows of each save a higher version holds.
	skipping   int
	pendingErr error
	// calls logs pending and prune in the order they came.
	calls    []string
	pruned   []string
	prunedAs []string
	// afterSave runs after each successful save.
	afterSave func()
	// beforePending runs before each read; an error it answers is the
	// read's, as a driver's would be.
	beforePending func() error
	// beforePrune runs as the prune starts; pruneErr fails the prune.
	beforePrune func()
	pruneErr    error
	// deadlined and live record, for each save then each prune, whether its
	// context had a deadline and was not cancelled when it ran.
	saveCtx, pruneCtx []ctxState
	// readAt are the times each read answered, one per read that found
	// rows (the database's clock at the read: readTime(n) for the nth), and
	// savedReadAt those each save was handed.
	readAt      []time.Time
	savedReadAt []time.Time
}

// readTime is the time the fake database's clock showed at its nth read (1-based).
func readTime(n int) time.Time { return day.Add(time.Duration(n) * time.Minute) }

type ctxState struct{ deadline, cancelled bool }

func stateOf(ctx context.Context) ctxState {
	_, deadline := ctx.Deadline()
	return ctxState{deadline: deadline, cancelled: ctx.Err() != nil}
}

// The fake fails a call made under a cancelled context, as the driver does.

func (f *fakeStore) prune(ctx context.Context, game, family string) (int64, error) {
	f.calls = append(f.calls, "prune")
	if f.beforePrune != nil {
		f.beforePrune()
	}
	f.pruneCtx = append(f.pruneCtx, stateOf(ctx))
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if f.pruneErr != nil {
		return 0, f.pruneErr
	}
	f.pruned = append(f.pruned, game)
	f.prunedAs = append(f.prunedAs, family)
	return 4, nil
}

// after reports whether the key comes after the other in the pending
// query's order: by source, then by id.
func (k rowKey) after(other rowKey) bool {
	if k.source != other.source {
		return k.source > other.source
	}
	return k.id > other.id
}

func (f *fakeStore) pending(ctx context.Context, kind, game, version string, all bool, after rowKey, limit int, _ time.Time) ([]slabtitle.Row, time.Time, error) {
	if f.pendingErr != nil {
		return nil, time.Time{}, f.pendingErr
	}
	if f.beforePending != nil {
		err := f.beforePending()
		if err != nil {
			return nil, time.Time{}, err
		}
	}
	if ctx.Err() != nil {
		return nil, time.Time{}, ctx.Err()
	}
	f.calls = append(f.calls, "pending "+kind)
	f.kindAsked = append(f.kindAsked, kind)
	f.allAsked = append(f.allAsked, all)
	f.gameAsked = append(f.gameAsked, game)
	f.versionAsked = append(f.versionAsked, version)
	var out []slabtitle.Row
	for _, row := range f.rows {
		if row.Kind == kind && (rowKey{row.Source, row.ID}).after(after) && len(out) < limit {
			out = append(out, row)
		}
	}
	if len(out) == 0 {
		return nil, time.Time{}, nil
	}
	f.readAt = append(f.readAt, readTime(len(f.readAt)+1))
	return out, f.readAt[len(f.readAt)-1], nil
}

func (f *fakeStore) save(ctx context.Context, rows []slabtitle.Row, verdicts []slabtitle.Verdict, version string, _, readAt time.Time) (int, error) {
	f.saveCtx = append(f.saveCtx, stateOf(ctx))
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if f.saveErrAt == len(f.saved)+1 {
		return 0, errors.New("connection lost")
	}
	f.saved = append(f.saved, verdicts)
	f.savedReadAt = append(f.savedReadAt, readAt)
	f.versionSaved = append(f.versionSaved, version)
	f.savedRows = append(f.savedRows, rows...)
	if f.afterSave != nil {
		f.afterSave()
	}
	return min(f.skipping, len(rows)), nil
}

func rows(n int) []slabtitle.Row { return rowsOf("sale", n) }

func rowsOf(kind string, n int) []slabtitle.Row {
	out := make([]slabtitle.Row, n)
	for i := range out {
		out[i] = slabtitle.Row{Kind: kind, Source: "fanatics", ID: "S" + string(rune('a'+i)), Title: "t"}
	}
	return out
}

var day = time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)

func unmatched(slabtitle.Row) slabtitle.Verdict {
	return slabtitle.Verdict{Status: slabtitle.Unmatched}
}

// do runs the game against the store, answering the result, the log and the error.
func do(ctx context.Context, store *fakeStore, game matcher.Game, matchTitle func(slabtitle.Row) slabtitle.Verdict, opts Options) (Result, string, error) {
	var log strings.Builder
	opts.Log = func(format string, args ...any) { fmt.Fprintf(&log, format+"\n", args...) }
	result, err := run(ctx, store, game, matchTitle, day, opts)
	return result, log.String(), err
}

func TestStoredNameIsTheNewspapersNameForEachGame(t *testing.T) {
	for game, want := range map[matcher.Game]string{
		matcher.GamePokemon: "Pokemon", matcher.GameOnePiece: "One-Piece", matcher.GameYuGiOh: "Yugioh",
		matcher.GameMagic: "Magic", matcher.GameGundam: "Gundam", matcher.GameRiftbound: "Riftbound",
		matcher.GameLorcana: "Lorcana",
	} {
		got, found := StoredName(game)
		if !found || got != want {
			t.Errorf("StoredName(%s) = %q, %v; want %q, true", game, got, found, want)
		}
	}
	name, found := StoredName(matcher.GameFleshAndBlood)
	if found {
		t.Errorf("StoredName(%s) = %q, true; want no name for a game without a title matcher", matcher.GameFleshAndBlood, name)
	}
}

func TestEveryGameWithAMatcherHasANewspaperName(t *testing.T) {
	for _, game := range slabtitle.Games() {
		_, found := StoredName(game)
		if !found {
			t.Errorf("%s has a title matcher and no newspaper name", game)
		}
	}
	for game := range storedNames {
		if slabtitle.Version(game) == "" {
			t.Errorf("%s has a newspaper name and no title matcher", game)
		}
	}
}

func TestRunSavesEachBatchBeforeReadingTheNext(t *testing.T) {
	store := &fakeStore{rows: rows(5)}
	result, log, err := do(context.Background(), store, matcher.GamePokemon, unmatched, Options{Batch: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.saved) != 3 || len(store.saved[0]) != 2 || len(store.saved[2]) != 1 {
		t.Errorf("saved batches %v, want sizes 2, 2, 1", store.saved)
	}
	if store.gameAsked[0] != "Pokemon" {
		t.Errorf("asked the database for game %q, want the newspaper's name Pokemon", store.gameAsked[0])
	}
	if store.allAsked[0] {
		t.Error("asked for every row without All")
	}
	if want := (Result{Read: 5, Unmatched: 5, Pruned: 4}); result != want {
		t.Errorf("result %+v, want %+v", result, want)
	}
	if !strings.Contains(log, "unmatched") || !strings.Contains(log, "5") {
		t.Errorf("the counts by status are missing from the log: %s", log)
	}
}

func TestResultCountsEachStatus(t *testing.T) {
	store := &fakeStore{rows: rows(4)}
	statuses := []slabtitle.Status{slabtitle.Matched, slabtitle.Ambiguous, slabtitle.Rejected, slabtitle.Matched}
	calls := 0
	match := func(slabtitle.Row) slabtitle.Verdict {
		calls++
		return slabtitle.Verdict{Status: statuses[calls-1]}
	}
	result, _, err := do(context.Background(), store, matcher.GamePokemon, match, Options{Kinds: []string{"sale"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := (Result{Read: 4, Matched: 2, Ambiguous: 1, Rejected: 1}); result != want {
		t.Errorf("result %+v, want %+v", result, want)
	}
}

func TestRunKeepsWhatItSavedWhenASaveFails(t *testing.T) {
	store := &fakeStore{rows: rows(5), saveErrAt: 2}
	result, _, err := do(context.Background(), store, matcher.GamePokemon, unmatched, Options{Batch: 2})
	if err == nil {
		t.Error("a failed save was not reported")
	}
	if len(store.saved) != 1 {
		t.Errorf("%d batches saved, want the first one kept", len(store.saved))
	}
	if result.Read != 2 {
		t.Errorf("counted %d rows, want the 2 saved", result.Read)
	}
}

func TestAllAsksForEveryRow(t *testing.T) {
	store := &fakeStore{rows: rows(1)}
	_, _, err := do(context.Background(), store, matcher.GamePokemon, unmatched, Options{All: true})
	if err != nil {
		t.Fatal(err)
	}
	if !store.allAsked[0] {
		t.Error("All did not ask for every row")
	}
}

func TestDryRunSavesNothing(t *testing.T) {
	store := &fakeStore{rows: rows(3)}
	result, log, err := do(context.Background(), store, matcher.GamePokemon, unmatched, Options{DryRun: true})
	if err != nil || len(store.saved) != 0 {
		t.Errorf("err %v, %d batches saved; want nil and none", err, len(store.saved))
	}
	if result.Read != 3 || result.Pruned != 0 {
		t.Errorf("result %+v, want 3 read and nothing pruned", result)
	}
	if !strings.Contains(log, "dry run") {
		t.Errorf("the log does not say it was a dry run: %s", log)
	}
}

func TestAZeroOptionsRunMatchesSalesAndLots(t *testing.T) {
	store := &fakeStore{rows: append(rowsOf("sale", 2), rowsOf("lot", 3)...)}
	result, log, err := do(context.Background(), store, matcher.GamePokemon, unmatched, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Read != 5 {
		t.Errorf("read %d rows, want 5", result.Read)
	}
	// Sales first, then lots; each kind reads until it comes back empty.
	if want := []string{"sale", "sale", "lot", "lot"}; !slices.Equal(store.kindAsked, want) {
		t.Errorf("asked for %v, want %v", store.kindAsked, want)
	}
	for _, want := range []string{"2 sales matched", "3 lots matched"} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q: %s", want, log)
		}
	}
	if strings.Index(log, "sales matched") > strings.Index(log, "lots matched") {
		t.Errorf("lots were logged before sales: %s", log)
	}
}

func TestKindsChooseWhichRowsAreRead(t *testing.T) {
	for _, tt := range []struct {
		kinds []string
		asked []string
		saved []string
	}{
		{[]string{"sale"}, []string{"sale", "sale"}, []string{"sale", "sale"}},
		// A lot-only run reads no sale.
		{[]string{"lot"}, []string{"lot", "lot"}, []string{"lot", "lot", "lot"}},
		{[]string{"lot", "sale"}, []string{"sale", "sale", "lot", "lot"}, []string{"sale", "sale", "lot", "lot", "lot"}},
		{[]string{"sale", "lot", "sale"}, []string{"sale", "sale", "lot", "lot"}, []string{"sale", "sale", "lot", "lot", "lot"}},
	} {
		store := &fakeStore{rows: append(rowsOf("sale", 2), rowsOf("lot", 3)...)}
		_, _, err := do(context.Background(), store, matcher.GamePokemon, unmatched, Options{Kinds: tt.kinds, Batch: 5})
		if err != nil {
			t.Fatalf("%v: %v", tt.kinds, err)
		}
		if !slices.Equal(store.kindAsked, tt.asked) {
			t.Errorf("%v: asked for %v, want %v", tt.kinds, store.kindAsked, tt.asked)
		}
		var saved []string
		for _, row := range store.savedRows {
			saved = append(saved, row.Kind)
		}
		if !slices.Equal(saved, tt.saved) {
			t.Errorf("%v: saved rows of kinds %v, want %v", tt.kinds, saved, tt.saved)
		}
	}
}

func TestRunRefusesWhatItCannotRun(t *testing.T) {
	for name, tt := range map[string]struct {
		game matcher.Game
		opts Options
	}{
		"a game without a matcher": {matcher.GameFleshAndBlood, Options{}},
		"a kind that is no table":  {matcher.GamePokemon, Options{Kinds: []string{"both"}}},
		"a negative batch":         {matcher.GamePokemon, Options{Batch: -1}},
	} {
		store := &fakeStore{rows: rows(1)}
		_, _, err := do(context.Background(), store, tt.game, unmatched, tt.opts)
		if err == nil {
			t.Errorf("%s: no error", name)
		}
		if len(store.calls) != 0 {
			t.Errorf("%s: touched the database before refusing: %v", name, store.calls)
		}
	}
}

func TestRunWithoutADatabaseOrMatcherIsAnError(t *testing.T) {
	_, err := Run(context.Background(), nil, matcher.GamePokemon, nil, day, Options{})
	if err == nil {
		t.Error("a nil database was accepted")
	}
}

func TestDryRunAllAndBatchApplyToBothKinds(t *testing.T) {
	store := &fakeStore{rows: append(rowsOf("sale", 3), rowsOf("lot", 3)...)}
	_, _, err := do(context.Background(), store, matcher.GamePokemon, unmatched, Options{All: true, DryRun: true, Batch: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.saved) != 0 {
		t.Errorf("a dry run saved %d batches", len(store.saved))
	}
	// Two pages and an empty one for each kind, every one asking for every row.
	if !slices.Equal(store.kindAsked, []string{"sale", "sale", "sale", "lot", "lot", "lot"}) {
		t.Errorf("asked for %v", store.kindAsked)
	}
	for i, all := range store.allAsked {
		if !all {
			t.Errorf("read %d (%s) did not ask for every row under All", i+1, store.kindAsked[i])
		}
	}
}

func TestTheLotPassRemovesTheVerdictsOfLotsNoLongerLive(t *testing.T) {
	for _, tt := range []struct {
		opts  Options
		calls []string
	}{
		{Options{}, []string{"pending sale", "pending sale", "pending lot", "pending lot", "prune"}},
		{Options{Kinds: []string{"lot"}}, []string{"pending lot", "pending lot", "prune"}},
		// Without a lot pass, or without saving, nothing is removed.
		{Options{Kinds: []string{"sale"}}, []string{"pending sale", "pending sale"}},
		{Options{DryRun: true}, []string{"pending sale", "pending sale", "pending lot", "pending lot"}},
	} {
		store := &fakeStore{rows: append(rowsOf("sale", 1), rowsOf("lot", 1)...)}
		result, log, err := do(context.Background(), store, matcher.GamePokemon, unmatched, tt.opts)
		if err != nil {
			t.Fatalf("%+v: %v", tt.opts, err)
		}
		if !slices.Equal(store.calls, tt.calls) {
			t.Errorf("%+v: calls %v, want %v", tt.opts, store.calls, tt.calls)
		}
		if slices.Contains(tt.calls, "prune") {
			if store.pruned[0] != "Pokemon" {
				t.Errorf("%+v: pruned game %q, want the newspaper's name Pokemon", tt.opts, store.pruned[0])
			}
			if result.Pruned != 4 || !strings.Contains(log, "4 verdicts of lots no longer live removed") {
				t.Errorf("%+v: the removal is not counted (%d) and logged: %s", tt.opts, result.Pruned, log)
			}
		}
	}
}

// A cancelled context after batch 1 leaves batch 1 saved, returns the
// context's error and the counts so far, and goes no further.
func TestACancelledRunStopsBetweenBatches(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := &fakeStore{rows: append(rowsOf("sale", 5), rowsOf("lot", 2)...), afterSave: cancel}
	result, _, err := do(ctx, store, matcher.GamePokemon, unmatched, Options{Batch: 2})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v, want the context's", err)
	}
	if len(store.saved) != 1 || len(store.saved[0]) != 2 {
		t.Errorf("saved %v, want the one batch saved before the stop", store.saved)
	}
	if slices.Contains(store.kindAsked, "lot") || len(store.pruned) != 0 {
		t.Errorf("went on after the stop: asked %v, pruned %v", store.kindAsked, store.pruned)
	}
	// The loop-top check stops it: no second read was even tried.
	if want := []string{"pending sale"}; !slices.Equal(store.calls, want) {
		t.Errorf("calls %v, want only the first read %v", store.calls, want)
	}
	if !strings.Contains(err.Error(), "interrupted after 2 sales matched") {
		t.Errorf("the error does not say how far it got: %v", err)
	}
	if result.Read != 2 {
		t.Errorf("result %+v, want the 2 rows saved counted", result)
	}
}

// A cancellation that lands while a batch is being matched does not lose the
// batch: it is saved whole, and the run stops before the next read.
func TestAnInterruptDuringABatchSavesItWhole(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := &fakeStore{rows: rowsOf("sale", 5)}
	match := func(slabtitle.Row) slabtitle.Verdict {
		cancel()
		return slabtitle.Verdict{Status: slabtitle.Unmatched}
	}
	result, _, err := do(ctx, store, matcher.GamePokemon, match, Options{Batch: 2})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err %v, want the context's", err)
	}
	if result.Read != 2 || result.Unmatched != 2 {
		t.Errorf("result %+v, want the 2 rows saved counted", result)
	}
	if len(store.saved) != 1 || len(store.saved[0]) != 2 {
		t.Errorf("saved %v, want the batch being matched saved whole", store.saved)
	}
	if err == nil || !strings.Contains(err.Error(), "interrupted after 2 sales matched (all saved)") {
		t.Errorf("the error does not say how far it got: %v", err)
	}
}

// A read that fails because the run was cancelled is the same clean stop, not
// a database error.
func TestAReadCutShortByACancelIsAStop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := &fakeStore{rows: rowsOf("sale", 5)}
	reads := 0
	store.beforePending = func() error {
		reads++
		if reads == 2 {
			cancel()
			return errors.New("pq: canceling statement due to user request")
		}
		return nil
	}
	_, _, err := do(ctx, store, matcher.GamePokemon, unmatched, Options{Batch: 2})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err %v, want the context's", err)
	}
	if len(store.saved) != 1 {
		t.Errorf("saved %v, want the first batch kept", store.saved)
	}
	if err == nil || !strings.Contains(err.Error(), "interrupted after 2 sales matched (all saved)") || strings.Contains(err.Error(), "reading") {
		t.Errorf("the error should name the stop, not a failed read: %v", err)
	}
}

// A cancellation that lands while the prune runs lets the prune finish.
func TestACancelDuringThePruneLetsItFinish(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := &fakeStore{rows: rowsOf("lot", 1), beforePrune: cancel}
	result, log, err := do(ctx, store, matcher.GamePokemon, unmatched, Options{Kinds: []string{"lot"}})
	if err != nil {
		t.Errorf("err %v, want nil", err)
	}
	if result.Pruned != 4 || !strings.Contains(log, "4 verdicts of lots no longer live removed") {
		t.Errorf("the prune did not finish: %+v %s", result, log)
	}
}

// A failing prune is an error with the cause; the verdicts saved before it
// stay saved.
func TestAFailingPruneIsReportedAndKeepsTheVerdicts(t *testing.T) {
	store := &fakeStore{rows: append(rowsOf("sale", 2), rowsOf("lot", 3)...),
		pruneErr: errors.New("permission denied for table auctionmatchmodel")}
	_, _, err := do(context.Background(), store, matcher.GamePokemon, unmatched, Options{Batch: 2})
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{"removing the verdicts of lots no longer live", "permission denied"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q: %v", want, err)
		}
	}
	if len(store.savedRows) != 5 {
		t.Errorf("%d verdicts saved, want all 5 kept", len(store.savedRows))
	}
}

func TestADatabaseErrorIsReported(t *testing.T) {
	store := &fakeStore{rows: rows(2), pendingErr: errors.New("connection refused")}
	_, _, err := do(context.Background(), store, matcher.GamePokemon, unmatched, Options{})
	if err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Errorf("err %v, want the database's", err)
	}
}

func TestANilLogIsSilent(t *testing.T) {
	store := &fakeStore{rows: rows(2)}
	_, err := run(context.Background(), store, matcher.GamePokemon, unmatched, day, Options{})
	if err != nil {
		t.Fatal(err)
	}
}

func TestEachGameIsMatchedWithItsOwnVersion(t *testing.T) {
	for _, tt := range []struct {
		game                    matcher.Game
		stored, version, family string
	}{
		{matcher.GamePokemon, "Pokemon", "pokemon-26", "pokemon"},
		{matcher.GameOnePiece, "One-Piece", "onepiece-17", "onepiece"},
		{matcher.GameYuGiOh, "Yugioh", "yugioh-14", "yugioh"},
		{matcher.GameMagic, "Magic", "magic-14", "magic"},
		{matcher.GameGundam, "Gundam", "gundam-12", "gundam"},
		{matcher.GameRiftbound, "Riftbound", "riftbound-12", "riftbound"},
		{matcher.GameLorcana, "Lorcana", "lorcana-12", "lorcana"},
	} {
		store := &fakeStore{rows: append(rowsOf("sale", 1), rowsOf("lot", 1)...)}
		_, log, err := do(context.Background(), store, tt.game, unmatched, Options{})
		if err != nil {
			t.Fatalf("%s: %v", tt.game, err)
		}
		for _, game := range store.gameAsked {
			if game != tt.stored {
				t.Errorf("%s: asked the database for game %q, want %q", tt.game, game, tt.stored)
			}
		}
		for _, version := range slices.Concat(store.versionAsked, store.versionSaved) {
			if version != tt.version {
				t.Errorf("%s: read or saved with version %q, want %q", tt.game, version, tt.version)
			}
		}
		if len(store.versionAsked) == 0 || len(store.versionSaved) == 0 {
			t.Errorf("%s: no read or save carried a version", tt.game)
		}
		if !slices.Equal(store.pruned, []string{tt.stored}) || !slices.Equal(store.prunedAs, []string{tt.family}) {
			t.Errorf("%s: pruned %v as %v, want %s as %s", tt.game, store.pruned, store.prunedAs, tt.stored, tt.family)
		}
		if !strings.Contains(log, "matched with "+tt.version) {
			t.Errorf("%s: the log does not name %s: %s", tt.game, tt.version, log)
		}
	}
}

// A save or prune runs under a deadline of its own and is not cancelled
// when the caller's context is, so a stuck database cannot hang a shutdown.
func TestASaveRunsUnderADeadlineTheCallersCancelDoesNotReach(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := &fakeStore{rows: rowsOf("sale", 2)}
	match := func(slabtitle.Row) slabtitle.Verdict {
		cancel() // lands while the batch is matched, before its save
		return slabtitle.Verdict{Status: slabtitle.Unmatched}
	}
	_, _, _ = do(ctx, store, matcher.GamePokemon, match, Options{Kinds: []string{"sale"}})
	if want := []ctxState{{deadline: true}}; !slices.Equal(store.saveCtx, want) {
		t.Errorf("save contexts %+v, want one with a deadline, not cancelled", store.saveCtx)
	}
}

func TestAPruneRunsUnderADeadlineTheCallersCancelDoesNotReach(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := &fakeStore{rows: rowsOf("lot", 1), beforePrune: cancel}
	_, _, err := do(ctx, store, matcher.GamePokemon, unmatched, Options{Kinds: []string{"lot"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := []ctxState{{deadline: true}}; !slices.Equal(store.pruneCtx, want) {
		t.Errorf("prune contexts %+v, want one with a deadline, not cancelled", store.pruneCtx)
	}
}

func TestTheTimeoutsAreBoundedAndDocumented(t *testing.T) {
	if matchrun.SaveTimeout != 2*time.Minute || matchrun.PruneTimeout != 5*time.Minute {
		t.Errorf("timeouts %v and %v, want 2m and 5m", matchrun.SaveTimeout, matchrun.PruneTimeout)
	}
}

func TestRunWithADatabaseButNoMatcherIsAnError(t *testing.T) {
	db := new(sql.DB) // never used: Run refuses first
	_, err := Run(context.Background(), db, matcher.GamePokemon, nil, day, Options{})
	if err == nil || !strings.Contains(err.Error(), "no matcher") {
		t.Errorf("err %v, want a refusal naming the matcher", err)
	}
}

// Each batch is saved with the database's time at the read of its own page,
// not one time for the run.
func TestEachBatchIsSavedWithTheTimeItsPageWasRead(t *testing.T) {
	store := &fakeStore{rows: rows(5)}
	_, _, err := do(context.Background(), store, matcher.GamePokemon, unmatched, Options{Batch: 2})
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Time{readTime(1), readTime(2), readTime(3)}
	if !slices.Equal(store.savedReadAt, want) {
		t.Errorf("batches saved with read times %v, want %v", store.savedReadAt, want)
	}
}

// A page with no rows is not saved, and has no read time to save with.
func TestAnEmptyPageSavesNothing(t *testing.T) {
	store := &fakeStore{}
	_, _, err := do(context.Background(), store, matcher.GamePokemon, unmatched, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.saved) != 0 || len(store.savedReadAt) != 0 {
		t.Errorf("%d batches saved from empty pages", len(store.saved))
	}
}

// timelineStore is a rowStore with the pending rule of the queries (a row is
// read when it has no verdict or its verdict is older than its last change)
// over a clock the test moves.
type timelineStore struct {
	updatedAt map[string]time.Time // the crawl's last change of each row
	matchedAt map[string]time.Time // the stored verdicts' matched_at
	clock     time.Time
	// beforeSave runs once the batch is read and before it is saved: the
	// crawl rewrites a row there.
	beforeSave func()
}

func (s *timelineStore) pending(_ context.Context, kind, _, _ string, _ bool, after rowKey, _ int, _ time.Time) ([]slabtitle.Row, time.Time, error) {
	var out []slabtitle.Row
	for _, id := range slices.Sorted(maps.Keys(s.updatedAt)) {
		matched, has := s.matchedAt[id]
		if (rowKey{"fanatics", id}).after(after) && (!has || matched.Before(s.updatedAt[id])) {
			out = append(out, slabtitle.Row{Kind: kind, Source: "fanatics", ID: id, Title: "t"})
		}
	}
	if len(out) == 0 {
		return nil, time.Time{}, nil
	}
	s.clock = s.clock.Add(time.Minute)
	return out, s.clock, nil
}

func (s *timelineStore) save(_ context.Context, rows []slabtitle.Row, _ []slabtitle.Verdict, _ string, _, readAt time.Time) (int, error) {
	if s.beforeSave != nil {
		s.beforeSave()
	}
	for _, row := range rows {
		s.matchedAt[row.ID] = readAt
	}
	return 0, nil
}

func (*timelineStore) prune(context.Context, string, string) (int64, error) { return 0, nil }

// A row the crawl rewrites after it was read and before its verdict is saved
// has a verdict stamped with the read, older than the rewrite, so the next
// run reads it again; a row left alone is not read again.
func TestARowRewrittenBetweenTheReadAndTheSaveIsPendingAgain(t *testing.T) {
	store := &timelineStore{
		updatedAt: map[string]time.Time{"left alone": day, "rewritten": day},
		matchedAt: map[string]time.Time{},
		clock:     day,
	}
	store.beforeSave = func() {
		// After the read and before the save, whose own start a stamp of the
		// save's time would put past the rewrite.
		store.updatedAt["rewritten"] = store.clock.Add(time.Second)
		store.clock = store.clock.Add(time.Minute)
		store.beforeSave = nil
	}
	opts := Options{Kinds: []string{kindSale}}
	_, err := run(context.Background(), store, matcher.GamePokemon, unmatched, day, opts)
	if err != nil {
		t.Fatal(err)
	}
	pending, _, _ := store.pending(context.Background(), kindSale, "", "", false, rowKey{}, 10, day)
	if len(pending) != 1 || pending[0].ID != "rewritten" {
		t.Fatalf("pending after the first run: %v, want only the rewritten row", pending)
	}
	_, err = run(context.Background(), store, matcher.GamePokemon, unmatched, day, opts)
	if err != nil {
		t.Fatal(err)
	}
	pending, _, _ = store.pending(context.Background(), kindSale, "", "", false, rowKey{}, 10, day)
	if len(pending) != 0 {
		t.Errorf("pending after the second run: %v, want none", pending)
	}
}

// The verdicts a higher matcher version holds are left alone by the save and
// counted, per run and in the log, so a stale runner is visible.
func TestVerdictsAHigherVersionHoldsAreCountedAsSkipped(t *testing.T) {
	store := &fakeStore{rows: append(rowsOf("sale", 3), rowsOf("lot", 2)...), skipping: 1}
	result, log, err := do(context.Background(), store, matcher.GamePokemon, unmatched, Options{Batch: 2})
	if err != nil {
		t.Fatal(err)
	}
	// Two sale batches and one lot batch, each with one row skipped.
	if result.Skipped != 3 || result.Read != 5 {
		t.Errorf("result %+v, want 5 read and 3 skipped", result)
	}
	for _, want := range []string{
		"Pokemon: 3 sales matched with pokemon-", "(1 saved, 2 not saved: a higher matcher version or a newer datastore holds them)",
		"Pokemon: 2 lots matched with pokemon-", "(1 saved, 1 not saved: a higher matcher version or a newer datastore holds them)",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("the log lacks %q: %s", want, log)
		}
	}
	quiet := &fakeStore{rows: rows(2)}
	_, log, err = do(context.Background(), quiet, matcher.GamePokemon, unmatched, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(log, "not saved") {
		t.Errorf("a run that skipped nothing says it did: %s", log)
	}
}

// When every row is pending, as after the datastore's date moves, a run
// still reads each row once: the pages follow the key, not the verdicts.
func TestARunWhereEveryRowStaysPendingReadsEachRowOnce(t *testing.T) {
	store := &fakeStore{rows: rows(5)} // its pending ignores what was saved
	result, _, err := do(context.Background(), store, matcher.GamePokemon, unmatched, Options{Batch: 2, Kinds: []string{kindSale}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Read != 5 || len(store.savedRows) != 5 || len(store.kindAsked) != 4 {
		t.Errorf("read %d, saved %d rows over %d reads; want 5, 5 and 4 (three pages and the empty one)",
			result.Read, len(store.savedRows), len(store.kindAsked))
	}
}
