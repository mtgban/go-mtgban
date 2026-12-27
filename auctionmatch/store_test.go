package auctionmatch

import (
	"database/sql/driver"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/internal/matchrun"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
	"github.com/mtgban/go-mtgban/slabtitle"
)

func TestQueriesNameTheContractColumns(t *testing.T) {
	for _, want := range []string{
		"FROM auctionsalemodel s",
		"LEFT JOIN auctionmatchmodel m ON m.kind = 'sale' AND m.source = s.source AND m.item_id = s.sale_id",
		"s.game = $1",
		"s.removed_at IS NULL",
		"(s.source, s.sale_id) > ($2, $3)",
		"$4 OR m.item_id IS NULL",
		"substring(m.matcher_version from '" + familyPattern + "') IS DISTINCT FROM $5",
		"substring(m.matcher_version from '" + countPattern + "')::numeric < $8",
		"(substring(m.matcher_version from '" + countPattern + "')::numeric = $8",
		"AND (m.datastore_date < $7 OR (m.datastore_date <= $7::date + 1 AND m.matched_at < s.updated_at))))",
		"ORDER BY s.source, s.sale_id",
		"LIMIT $6",
		"coalesce(s.grader, ''), coalesce(s.grade, 0), coalesce(s.grade_label, ''),\n",
		"coalesce(s.card_number, ''), 0, coalesce(s.cert, ''), statement_timestamp()",
	} {
		if !strings.Contains(pendingSalesQuery, want) {
			t.Errorf("pendingSalesQuery lacks %q", want)
		}
	}
	for _, query := range []string{pendingSalesQuery, pendingLotsQuery} {
		if strings.Contains(query, "m.status") || strings.Contains(query, "m.matcher_version <>") {
			t.Error("a pending query still leaves matched rows or compares versions as text")
		}
	}
}

// The sale query never reads a sale the house removed; the lot table has no
// such column, so the lot query does not name it.
func TestRemovedSalesAreNotRead(t *testing.T) {
	if !strings.Contains(pendingSalesQuery, "WHERE s.game = $1\n  AND s.removed_at IS NULL\n") {
		t.Errorf("the sale query reads removed sales:%s", pendingSalesQuery)
	}
	if strings.Contains(pendingLotsQuery, "removed_at") {
		t.Error("the lot query names removed_at, which auctionlotmodel lacks")
	}
}

// The save is one statement over one array per column, written whole.
func TestTheSaveIsOneStatementOverColumnArrays(t *testing.T) {
	want := `
INSERT INTO auctionmatchmodel AS m (
  kind, source, item_id, status, tcgplayer_product_id, printing, card_id, grader, grade, grade_label,
  method, reason, score, candidates, matcher_version, datastore_date, matched_at
)
SELECT v.kind, v.source, v.item_id, v.status, v.tcgplayer_product_id, v.printing, v.card_id,
       v.grader, v.grade, v.grade_label,
       v.method, v.reason, v.score, v.candidates, $15::text, $16::date, $17::timestamptz
FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::bigint[], $6::text[], $7::text[], $8::text[],
            $9::numeric[], $10::text[], $11::text[], $12::text[], $13::float8[], $14::jsonb[])
  AS v(kind, source, item_id, status, tcgplayer_product_id, printing, card_id, grader, grade, grade_label,
       method, reason, score, candidates)
ON CONFLICT (kind, source, item_id) DO UPDATE SET
  status = EXCLUDED.status,
  tcgplayer_product_id = EXCLUDED.tcgplayer_product_id,
  printing = EXCLUDED.printing,
  card_id = EXCLUDED.card_id,
  grader = EXCLUDED.grader,
  grade = EXCLUDED.grade,
  grade_label = EXCLUDED.grade_label,
  method = EXCLUDED.method,
  reason = EXCLUDED.reason,
  score = EXCLUDED.score,
  candidates = EXCLUDED.candidates,
  matcher_version = EXCLUDED.matcher_version,
  datastore_date = EXCLUDED.datastore_date,
  matched_at = EXCLUDED.matched_at
WHERE substring(m.matcher_version from '^(.*)-[0-9]+$') IS DISTINCT FROM $18
   OR substring(m.matcher_version from '-([0-9]+)$')::numeric < $19
   OR (substring(m.matcher_version from '-([0-9]+)$')::numeric = $19 AND m.datastore_date <= $16::date + 1)`
	if saveQuery != want {
		t.Errorf("saveQuery =\n%s\nwant\n%s", saveQuery, want)
	}
}

// arrayOf is the literal an array argument reaches the driver as.
func arrayOf(t *testing.T, arg any) any {
	t.Helper()
	valuer, ok := arg.(driver.Valuer)
	if !ok {
		t.Fatalf("%#v is not an array argument", arg)
	}
	value, err := valuer.Value()
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// A batch reaches the save as one array per column, each with one element
// per row in the batch's order and NULL where a verdict does not say, never
// zero or an empty string; the values every row shares follow.
func TestSaveArgsSpellABatchAsColumnArraysWithNulls(t *testing.T) {
	day := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	read := time.Date(2026, 11, 28, 9, 30, 0, 0, time.UTC)
	rows := []slabtitle.Row{
		{Kind: "sale", Source: "fanatics", ID: "WEEKLY1"},
		{Kind: "sale", Source: "fanatics", ID: "WEEKLY2"},
		{Kind: "sale", Source: "goldin", ID: `G"3`},
	}
	verdicts := []slabtitle.Verdict{
		{Status: slabtitle.Matched, ProductID: 89324, Printing: `Holo "Swirl"`, CardID: "id",
			Grader: "CGC", Grade: 9.5, GradeLabel: mtgban.GradeLabelGemMint, Method: "number_name_set", Score: 1},
		{Status: slabtitle.Rejected, Reason: "language"},
		{Status: slabtitle.Ambiguous, Candidates: []int64{42382, 657516}, Reason: "several_cards"},
	}
	args, err := matchrun.SaveArgs(kindSale, keysOf(rows), verdicts, "pokemon-jp-10", day, read)
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 19 {
		t.Fatalf("%d args, want 19", len(args))
	}
	for i, want := range []string{
		`{"sale","sale","sale"}`,
		`{"fanatics","fanatics","goldin"}`,
		`{"WEEKLY1","WEEKLY2","G\"3"}`,
		`{"matched","rejected","ambiguous"}`,
		`{89324,NULL,NULL}`,
		`{"Holo \"Swirl\"",NULL,NULL}`,
		`{"id",NULL,NULL}`,
		`{"CGC",NULL,NULL}`,
		`{9.5,NULL,NULL}`,
		`{"gemMint",NULL,NULL}`,
		`{"number_name_set",NULL,NULL}`,
		`{NULL,"language","several_cards"}`,
		`{1,NULL,NULL}`,
		`{NULL,NULL,"[42382,657516]"}`,
	} {
		got := arrayOf(t, args[i])
		if got != want {
			t.Errorf("$%d = %#v, want %#v", i+1, got, want)
		}
	}
	shared := []any{"pokemon-jp-10", day, read, "pokemon-jp", int64(10)}
	for i, want := range shared {
		if args[14+i] != want {
			t.Errorf("$%d = %#v, want %#v", 15+i, args[14+i], want)
		}
	}
}

func TestSaveArgsRefuseAVersionWithoutACount(t *testing.T) {
	_, err := matchrun.SaveArgs(kindSale, nil, nil, "pokemon", day, day)
	if err == nil {
		t.Error("SaveArgs took a version with no count")
	}
}

func TestTheLotQueryReadsLiveLotsByTheSalesRules(t *testing.T) {
	for _, want := range []string{
		"coalesce(l.grader, ''), coalesce(l.grade, 0), coalesce(l.grade_label, ''),\n",
		"coalesce(l.card_number, ''), coalesce(l.year, 0)",
		"FROM auctionlotmodel l",
		"LEFT JOIN auctionmatchmodel m ON m.kind = 'lot' AND m.source = l.source AND m.item_id = l.lot_id",
		"l.game = $1",
		"l.status = 'live' AND l.ends_at > now()",
		"(l.source, l.lot_id) > ($2, $3)",
		"$4 OR m.item_id IS NULL",
		"substring(m.matcher_version from '" + familyPattern + "') IS DISTINCT FROM $5",
		"substring(m.matcher_version from '" + countPattern + "')::numeric < $8",
		"(substring(m.matcher_version from '" + countPattern + "')::numeric = $8",
		"AND (m.datastore_date < $7 OR (m.datastore_date <= $7::date + 1 AND m.matched_at < l.updated_at))))",
		"ORDER BY l.source, l.lot_id",
		"LIMIT $6",
		"coalesce(l.year, 0), coalesce(l.cert, ''), statement_timestamp()",
	} {
		if !strings.Contains(pendingLotsQuery, want) {
			t.Errorf("pendingLotsQuery lacks %q", want)
		}
	}
	if strings.Contains(pendingLotsQuery, "auctionsalemodel") || strings.Contains(pendingLotsQuery, "'sale'") {
		t.Error("the lot query reads sales")
	}
	if !strings.Contains(pendingSalesQuery, "coalesce(s.card_number, ''), 0, coalesce(s.cert, ''), statement_timestamp()") {
		t.Error("the sale query does not read the stated card number")
	}
	if strings.Contains(pendingSalesQuery, "auctionlotmodel") || strings.Contains(pendingSalesQuery, "'lot'") {
		t.Error("the sale query reads lots")
	}
}

func TestEachKindReadsItsOwnQuery(t *testing.T) {
	for kind, want := range map[string][2]string{
		kindSale: {pendingSalesQuery, pendingSalesCertQuery}, kindLot: {pendingLotsQuery, pendingLotsCertQuery},
	} {
		for i, certs := range []bool{false, true} {
			got, err := pendingQuery(kind, certs)
			if err != nil || got != want[i] {
				t.Errorf("pendingQuery(%q, %v) = another query or %v", kind, certs, err)
			}
		}
	}
	_, err := pendingQuery("both", false)
	if err == nil {
		t.Error("pendingQuery accepted a kind that is no table")
	}
}

func TestALotsVerdictIsSavedUnderKindLot(t *testing.T) {
	day := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	args, err := matchrun.SaveArgs(kindLot, []matchrun.Key{{Source: "fanatics", ID: "LOT9"}},
		[]slabtitle.Verdict{{Status: slabtitle.Unmatched, Reason: "no_card"}}, "onepiece-1", day, day)
	if err != nil {
		t.Fatal(err)
	}
	if args[14] != "onepiece-1" {
		t.Errorf("version = %#v, want the one given", args[14])
	}
	key := []any{arrayOf(t, args[0]), arrayOf(t, args[1]), arrayOf(t, args[2])}
	if key[0] != `{"lot"}` || key[1] != `{"fanatics"}` || key[2] != `{"LOT9"}` {
		t.Errorf("key = %v, want lot fanatics LOT9", key)
	}
}

func TestThePruneRemovesOnlyTheGamesLotVerdictsOfLotsNoLongerLive(t *testing.T) {
	// Sources hold lots of several games, so a verdict is the game's when its
	// lot is, and, once its lot has left the table, when its matcher version
	// is of the game's family. A live lot's verdict is never removed.
	want := `
DELETE FROM auctionmatchmodel m
WHERE m.kind = 'lot'
  AND (EXISTS (
         SELECT 1 FROM auctionlotmodel g
         WHERE g.source = m.source AND g.lot_id = m.item_id AND g.game = $1)
       OR (NOT EXISTS (
             SELECT 1 FROM auctionlotmodel g
             WHERE g.source = m.source AND g.lot_id = m.item_id)
           AND m.matcher_version ~ $2))
  AND NOT EXISTS (
    SELECT 1 FROM auctionlotmodel l
    WHERE l.source = m.source AND l.lot_id = m.item_id AND l.status = 'live' AND l.ends_at > now())`
	if pruneLotsQuery != want {
		t.Errorf("pruneLotsQuery =\n%s\nwant\n%s", pruneLotsQuery, want)
	}
	if strings.Contains(pruneLotsQuery, "'sale'") || strings.Contains(pruneLotsQuery, "auctionsalemodel") {
		t.Error("the prune reaches sales")
	}
	if strings.Contains(pruneLotsQuery, "source IN") {
		t.Error("the prune is scoped by source, which other games share")
	}
}

// TestThePruneIsScopedToTheGamesOwnVerdicts tests what decides the prune's
// scope without a database: the arguments each game's run passes, and which
// stored versions the version pattern ($2) takes. It proves each game
// passes its own stored name and a pattern that takes exactly its own
// versions (family, dash, digits), not another game's nor a family that
// only opens with its name ("pokemon-jp-1"). It does not prove how
// PostgreSQL runs the query: the EXISTS scoping and the live-lot guard are
// pinned only by the query's text above, and the pattern is read here by
// Go's regexp, whose syntax for it (anchors, a class, "+") is POSIX's too.
func TestThePruneIsScopedToTheGamesOwnVerdicts(t *testing.T) {
	versions := map[string]matcher.Game{"pokemon-1": matcher.GamePokemon, "pokemon-12": matcher.GamePokemon,
		"onepiece-1": matcher.GameOnePiece, "magic-2": matcher.GameMagic, "magicx-1": "", "pokemon-jp-1": "",
		"pokemonjp-1": "", "onepiece-": "", "xpokemon-4": "", "pokemon-4x": "", "yugioh-1": matcher.GameYuGiOh}
	for _, game := range slabtitle.Games() {
		versions[slabtitle.Version(game)] = game
	}
	for _, game := range slabtitle.Games() {
		stored, _ := StoredName(game)
		args := matchrun.PruneArgs(stored, slabtitle.VersionFamily(game))
		if len(args) != 2 || args[0] != stored {
			t.Fatalf("%s: prune args %v, want its stored name %q first", game, args, stored)
		}
		pattern, err := regexp.Compile(args[1].(string))
		if err != nil {
			t.Fatalf("%s: version pattern %v: %v", game, args[1], err)
		}
		for version, owner := range versions {
			if pattern.MatchString(version) != (owner == game) {
				t.Errorf("%s: pattern %s takes %q: %v, want %v", game, pattern, version, !(owner == game), owner == game)
			}
		}
	}
}

// The patterns the queries split a stored matcher version with: its family
// is all before the last dash and digits, its count those digits.
const (
	familyPattern = `^(.*)-[0-9]+$`
	countPattern  = `-([0-9]+)$`
)

// storedOrder reads a stored version as the queries' substring calls do,
// with Go's regexp, whose reading of these two patterns is POSIX's too;
// found is false where the family is NULL.
func storedOrder(stored string) (family string, count int64, found bool) {
	parts := regexp.MustCompile(familyPattern).FindStringSubmatch(stored)
	if parts == nil {
		return "", 0, false
	}
	digits := regexp.MustCompile(countPattern).FindStringSubmatch(stored)
	count, err := strconv.ParseInt(digits[1], 10, 64)
	if err != nil {
		panic(err)
	}
	return parts[1], count, true
}

// TestTheVersionOrderGuardsTheSaveAndThePendingRead pins, without a
// database, the version rule of saveQuery's DO UPDATE condition and of the
// pending queries, written out here in Go over the queries' own patterns
// (the query tests above pin that the queries carry them): a stored
// verdict is overwritten, and pending, unless it comes from a higher count
// of the same family, counts compared as numbers; at the same version it
// is pending only when stale (changed since, or an older datastore).
func TestTheVersionOrderGuardsTheSaveAndThePendingRead(t *testing.T) {
	for _, tt := range []struct {
		stored, mine     string
		overwrites       bool
		pending, ifStale bool // pending when fresh, and when stale
	}{
		{"pokemon-9", "pokemon-10", true, true, true},
		{"pokemon-10", "pokemon-9", false, false, false},
		{"pokemon-10", "pokemon-10", true, false, true},
		{"pokemon-2", "pokemon-10", true, true, true},
		{"pokemon-jp-2", "pokemon-jp-1", false, false, false},
		{"pokemon-jp-1", "pokemon-jp-2", true, true, true},
		{"pokemon-jp-1", "pokemon-jp-1", true, false, true},
		{"pokemon-jp-5", "pokemon-2", true, true, true},
		{"pokemon-5", "pokemon-jp-2", true, true, true},
		{"onepiece-3", "pokemon-2", true, true, true},
		{"legacy", "pokemon-2", true, true, true},
		{"pokemon-", "pokemon-2", true, true, true},
	} {
		family, count, err := slabtitle.SplitVersion(tt.mine)
		if err != nil {
			t.Fatal(err)
		}
		storedFamily, storedCount, found := storedOrder(tt.stored)
		otherOrLower := !found || storedFamily != family || storedCount < count
		overwrites := !found || storedFamily != family || storedCount <= count
		pending := otherOrLower
		ifStale := otherOrLower || storedCount == count && storedFamily == family
		if overwrites != tt.overwrites || pending != tt.pending || ifStale != tt.ifStale {
			t.Errorf("stored %s, mine %s: overwrites %v, pending %v, pending if stale %v; want %v %v %v", tt.stored, tt.mine,
				overwrites, pending, ifStale, tt.overwrites, tt.pending, tt.ifStale)
		}
	}
}
