package ebaymatch

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/auctionmatch"
	"github.com/mtgban/go-mtgban/internal/matchrun"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/sealedtitle"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// sealedReadTime is the database clock the recorder's sealed read carries in
// its last column; each sealed save must bind it as matched_at ($17).
var sealedReadTime = time.Date(2026, 12, 7, 10, 12, 0, 0, time.UTC)

func TestSealedPendingReadsLiveSealedListingsOfTheGame(t *testing.T) {
	mustContain(t, "pendingSealedQuery", pendingSealedQuery, append([]string{
		"SELECT l.item_id, l.title, coalesce(l.segment, ''), statement_timestamp() - interval '5 minutes'\n",
		"FROM ebaysealedlistingmodel l",
		"LEFT JOIN ebaymatchmodel m ON m.kind = 'sealed' AND m.item_id = l.item_id",
		"WHERE l.game = $1",
		"AND l.status = 'live'",
		"AND $2::text IS NOT NULL AND l.item_id > $3",
		"m.matched_at < l.title_changed_at",
		"ORDER BY l.item_id\nLIMIT $6",
	}, versionClause("l.title_changed_at")...))
	for _, unwanted := range []string{
		"ebaylistingmodel", "ebayproductmodel", "'listing'", "'product'", "m.status", "m.source",
		"last_seen_at", "price",
	} {
		if strings.Contains(pendingSealedQuery, unwanted) {
			t.Errorf("the sealed read names %s", unwanted)
		}
	}
}

// The sealed prune removes only sealed verdicts, of the game's own sealed
// family, whose listing row the crawl has deleted: a gone listing keeps its
// row, and its verdict with it.
func TestSealedPruneTakesOnlyTheGamesSealedVerdicts(t *testing.T) {
	want := `
DELETE FROM ebaymatchmodel m
WHERE $1::text IS NOT NULL
  AND m.kind = 'sealed'
  AND m.matcher_version ~ $2
  AND NOT EXISTS (SELECT 1 FROM ebaysealedlistingmodel l WHERE l.item_id = m.item_id)`
	if pruneSealedQuery != want {
		t.Errorf("pruneSealedQuery =\n%s\nwant\n%s", pruneSealedQuery, want)
	}
	family, _, err := slabtitle.SplitVersion(sealedtitle.Version(matcher.GamePokemon))
	if err != nil {
		t.Fatal(err)
	}
	args := matchrun.PruneArgs("Pokemon", family)
	if args[1] != "^ebay-sealed-pokemon-[0-9]+$" {
		t.Errorf("the Pokemon sealed prune pattern is %v", args[1])
	}
	pattern := regexp.MustCompile(args[1].(string))
	for version, want := range map[string]bool{
		"ebay-sealed-pokemon-3": true, "ebay-sealed-pokemon-32": true, "ebay-pokemon-1": false,
		"ebay-sealed-magic-3": false, "ebay-sealed-pokemon-": false, "xebay-sealed-pokemon-3": false,
	} {
		if pattern.MatchString(version) != want {
			t.Errorf("pattern %s takes %q: %v, want %v", pattern, version, !want, want)
		}
	}
	// No other game's sealed version, nor any marketplace one, is in the family.
	for _, game := range sealedtitle.Games() {
		if theirs := sealedtitle.Version(game); pattern.MatchString(theirs) != (game == matcher.GamePokemon) {
			t.Errorf("pattern %s takes %s: %v", pattern, theirs, pattern.MatchString(theirs))
		}
	}
	for _, game := range slabtitle.MarketplaceGames() {
		if theirs := slabtitle.MarketplaceVersion(game); pattern.MatchString(theirs) {
			t.Errorf("pattern %s takes the marketplace version %s", pattern, theirs)
		}
	}
}

// The sealed statements take matchrun's arguments, each named, and the read
// stamps its verdicts with the clock five minutes back, as every read does.
func TestTheSealedStatementsNameTheirArgumentsAndTheClock(t *testing.T) {
	for name, tt := range map[string]struct {
		query string
		args  int
	}{
		"pendingSealedQuery": {pendingSealedQuery, 8},
		"pruneSealedQuery":   {pruneSealedQuery, len(matchrun.PruneArgs("Pokemon", "ebay-sealed-pokemon"))},
	} {
		got := placeholders(tt.query)
		if !slices.Equal(got, numbered(tt.args)) {
			t.Errorf("%s names %v, want $1 to $%d", name, got, tt.args)
		}
	}
	if strings.Count(pendingSealedQuery, "statement_timestamp() - interval '5 minutes'\nFROM") != 1 ||
		strings.Count(pendingSealedQuery, "statement_timestamp()") != 1 || strings.Contains(pendingSealedQuery, "now()") {
		t.Error("the sealed read does not select the clock five minutes back once, as its last column")
	}
}

func TestTheSealedKindNamesItsStatementsAndKey(t *testing.T) {
	kind := sealedKind(func(sealedtitle.Row) slabtitle.Verdict { return slabtitle.Verdict{} })
	if kind.Name != KindSealed || kind.Plural != "sealed listings" || kind.Pending != pendingSealedQuery ||
		kind.Save != saveQuery || kind.Prune != pruneSealedQuery || kind.PruneOf != "sealed listings no longer stored" {
		t.Errorf("sealed kind %+v: wrong statements", kind)
	}
	if got := kind.Key(sealedtitle.Row{ID: "S7"}); got != (matchrun.Key{Source: "ebay", ID: "S7"}) {
		t.Errorf("key %+v", got)
	}
	if KindSealed != "sealed" {
		t.Errorf("KindSealed is %q", KindSealed)
	}
}

// sealedRecorder is the recorder with the sealed table: it answers the
// sealed read with its rows (the first page only) and logs the sealed
// prune, and hands every other statement, the shared save among them, to the
// recorder.
type sealedRecorder struct {
	*recorder
	sealed [][]driver.Value
}

type sealedConn struct {
	recConn
	s *sealedRecorder
}

func (s *sealedRecorder) Open(string) (driver.Conn, error) {
	return sealedConn{recConn{s.recorder}, s}, nil
}

func (c sealedConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if query == pruneSealedQuery {
		c.r.log("prune sealed %d args: %v %v", len(args), args[0].Value, args[1].Value)
		return driver.RowsAffected(3), nil
	}
	return c.recConn.ExecContext(ctx, query, args)
}

func (c sealedConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if query != pendingSealedQuery {
		return c.recConn.QueryContext(ctx, query, args)
	}
	c.r.log("pending sealed %d args: game %v after %q all %v family %v limit %v date %v count %v", len(args),
		args[0].Value, args[2].Value, args[3].Value, args[4].Value, args[5].Value, args[6].Value, args[7].Value)
	rows := &recRows{cols: []string{"item_id", "title", "segment", "read_at"}}
	if args[2].Value == "" {
		rows.rows = c.s.sealed
	}
	return rows, nil
}

// openSealedRecorder opens a database over a sealed recorder holding the
// rows given, whose saves report writing every row they are given.
func openSealedRecorder(t *testing.T, rows ...[]driver.Value) (*sql.DB, *recorder) {
	t.Helper()
	rec := &sealedRecorder{recorder: &recorder{written: -1}, sealed: rows}
	name := fmt.Sprintf("ebaymatch-sealed-recorder-%p", rec)
	sql.Register(name, rec)
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	return db, rec.recorder
}

// sealedRow is a pending sealed listing as the sealed read answers it.
func sealedRow(id, title, segment string) []driver.Value {
	return []driver.Value{id, title, segment, sealedReadTime}
}

// sealedMatcher is the sealed matcher over an invented Pokemon catalogue of
// one set's booster box (TCGplayer id 5001) and booster pack (5002).
func sealedMatcher(t *testing.T) *sealedtitle.Matcher {
	t.Helper()
	b := matcher.NewBackend()
	b.Game = matcher.GamePokemon
	b.Sets["INVI"] = &matcher.Set{Name: "Invented Isle", Code: "INVI"}
	b.AddSealed("invi-box", "Invented Isle Booster Box", "INVI", "", map[string]string{"tcgplayerProductId": "5001"})
	b.AddSealed("invi-pack", "Invented Isle Booster Pack", "INVI", "", map[string]string{"tcgplayerProductId": "5002"})
	b.SortSealed()
	m, err := sealedtitle.New(matcher.GamePokemon, b)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// The sealed pass reads the game's pending sealed listings, matches each
// with the sealed matcher (its title and segment), saves one verdict per row
// of kind sealed under sealedtitle.Version(game) with the read's clock, and
// prunes the game's sealed family; nothing of the graded tables is read.
func TestRunSealedSavesOneVerdictPerRowUnderTheSealedVersion(t *testing.T) {
	db, rec := openSealedRecorder(t,
		sealedRow("S1", "Invented Isle Booster Box Factory Sealed", "Pokemon/boxes"),
		sealedRow("S2", "Lot of 3 Invented Isle Booster Boxes", "Pokemon/boxes"))
	counts, err := RunSealed(context.Background(), db, matcher.GamePokemon, sealedMatcher(t), datastoreDay, Options{})
	if err != nil {
		t.Fatal(err)
	}
	version := sealedtitle.Version(matcher.GamePokemon)
	family, count, err := slabtitle.SplitVersion(version)
	if err != nil {
		t.Fatal(err)
	}
	pending := func(after string) string {
		return fmt.Sprintf("pending sealed 8 args: game Pokemon after %q all false family %s limit 1000 date %v count %d",
			after, family, datastoreDay, count)
	}
	want := []string{
		pending(""),
		fmt.Sprintf(`save {"sealed","sealed"} 19 args: ids {"S1","S2"} statuses {"matched","rejected"} `+
			`products {5001,NULL} printings {NULL,NULL} methods {"sealed_name",NULL} reasons {NULL,"several_units"} `+
			`candidates {NULL,NULL}, version %s, date %v, matched_at %v`, version, datastoreDay, sealedReadTime),
		pending("S2"),
		"prune sealed 2 args: Pokemon " + matchrun.VersionPattern(family),
	}
	if !slices.Equal(rec.events, want) {
		t.Errorf("events\n%s\nwant\n%s", strings.Join(rec.events, "\n"), strings.Join(want, "\n"))
	}
	if wantCounts := (Counts{Read: 2, Matched: 1, Rejected: 1, Pruned: 3}); counts != wantCounts {
		t.Errorf("counts %+v, want %+v", counts, wantCounts)
	}
}

// The log names the rows sealed listings, and the prune what it removed.
func TestTheSealedLogSaysWhatItDid(t *testing.T) {
	var lines []string
	logf := func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	db, _ := openSealedRecorder(t, sealedRow("S1", "Invented Isle Booster Box", "Pokemon/boxes"))
	_, err := RunSealed(context.Background(), db, matcher.GamePokemon, sealedMatcher(t), datastoreDay,
		Options{Log: logf})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Pokemon: 1 sealed listings matched with ebay-sealed-pokemon-3 (saved)",
		"  matched                      1",
		"Pokemon: 3 verdicts of sealed listings no longer stored removed",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("log lacks %q:\n%s", want, strings.Join(lines, "\n"))
		}
	}
}

func TestASealedDryRunSavesAndPrunesNothing(t *testing.T) {
	db, rec := openSealedRecorder(t, sealedRow("S1", "Invented Isle Booster Box", "Pokemon/boxes"))
	counts, err := RunSealed(context.Background(), db, matcher.GamePokemon, sealedMatcher(t), datastoreDay,
		Options{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := kindsOf(rec.events), []string{"pending sealed", "pending sealed"}; !slices.Equal(got, want) {
		t.Errorf("events %q, want %q", rec.events, want)
	}
	if counts != (Counts{Read: 1, Matched: 1}) {
		t.Errorf("counts %+v", counts)
	}
}

// -all and the batch reach the read; the kinds asked are not the sealed
// pass's to read, so a run given listing or product still reads sealed rows
// alone.
func TestRunSealedTakesAllAndBatchAndIgnoresTheKinds(t *testing.T) {
	db, rec := openSealedRecorder(t, sealedRow("S1", "Invented Isle Booster Box", "Pokemon/boxes"))
	_, err := RunSealed(context.Background(), db, matcher.GamePokemon, sealedMatcher(t), datastoreDay,
		Options{Kinds: []string{KindListing, KindProduct}, All: true, Batch: 7})
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range rec.events {
		if !strings.HasPrefix(event, "pending sealed") && !strings.HasPrefix(event, `save {"sealed"}`) &&
			!strings.HasPrefix(event, "prune sealed") {
			t.Errorf("a statement of another kind: %s", event)
		}
	}
	if len(rec.events) == 0 || !strings.Contains(rec.events[0], "all true") ||
		!strings.Contains(rec.events[0], "limit 7") {
		t.Errorf("events %q, want the first read with all true and limit 7", rec.events)
	}
}

// A game outside sealedtitle.Games(), a missing database or matcher, and a
// negative batch are refused before the database is touched.
func TestRunSealedRefusesWhatItCannotRun(t *testing.T) {
	m := sealedMatcher(t)
	for _, game := range []matcher.Game{matcher.GameLorcana, matcher.GameGundam, "nogame"} {
		db, rec := openSealedRecorder(t)
		_, err := RunSealed(context.Background(), db, game, m, datastoreDay, Options{})
		if err == nil || !strings.Contains(err.Error(), "sealed") {
			t.Errorf("%s: err %v, want a refusal naming the sealed pass", game, err)
		}
		if len(rec.events) > 0 {
			t.Errorf("%s: the run reached the database: %q", game, rec.events)
		}
	}
	db, rec := openSealedRecorder(t)
	for _, tt := range []struct {
		db   *sql.DB
		m    *sealedtitle.Matcher
		opts Options
		want string
	}{
		{nil, m, Options{}, "no database"},
		{db, nil, Options{}, "no sealed matcher"},
		{db, m, Options{Batch: -1}, "batch -1 is negative"},
	} {
		_, err := RunSealed(context.Background(), tt.db, matcher.GamePokemon, tt.m, datastoreDay, tt.opts)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("err %v, want %q", err, tt.want)
		}
	}
	if len(rec.events) > 0 {
		t.Errorf("a refused run reached the database: %q", rec.events)
	}
}

// Every game of the sealed pass is stored by the newspaper under the name
// the sealed table's game column holds, and runs under its own family.
func TestEverySealedGameRunsUnderItsOwnFamily(t *testing.T) {
	for _, game := range sealedtitle.Games() {
		db, rec := openSealedRecorder(t, sealedRow("S1", "a seller's title", "X/boxes"))
		_, err := RunSealed(context.Background(), db, game, sealedMatcherFor(t, game), datastoreDay, Options{})
		if err != nil {
			t.Fatalf("%s: %v", game, err)
		}
		stored, _ := auctionmatch.StoredName(game)
		family, _, err := slabtitle.SplitVersion(sealedtitle.Version(game))
		if err != nil {
			t.Fatal(err)
		}
		if family != "ebay-sealed-"+string(game) {
			t.Errorf("%s: family %s", game, family)
		}
		want := "prune sealed 2 args: " + stored + " " + matchrun.VersionPattern(family)
		if !slices.Contains(rec.events, want) || !strings.Contains(rec.events[0], "game "+stored+" ") {
			t.Errorf("%s: events %q, want the game's read and %q", game, rec.events, want)
		}
	}
}

// sealedMatcherFor is a game's sealed matcher over an empty catalogue.
func sealedMatcherFor(t *testing.T, game matcher.Game) *sealedtitle.Matcher {
	t.Helper()
	b := matcher.NewBackend()
	b.Game = game
	m, err := sealedtitle.New(game, b)
	if err != nil {
		t.Fatal(err)
	}
	return m
}
