package auctionmatch

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

func TestQueriesNameTheContractColumns(t *testing.T) {
	for _, want := range []string{
		"FROM auctionsalemodel s",
		"LEFT JOIN auctionmatchmodel m ON m.kind = 'sale' AND m.source = s.source AND m.item_id = s.sale_id",
		"s.game = $1",
		"(s.source, s.sale_id) > ($2, $3)",
		"m.matcher_version <> $5",
		"m.matched_at < s.updated_at",
		"m.status <> 'matched' AND m.datastore_date < $7",
		"ORDER BY s.source, s.sale_id",
		"LIMIT $6",
		"coalesce(s.card_number, ''), 0, statement_timestamp()",
	} {
		if !strings.Contains(pendingSalesQuery, want) {
			t.Errorf("pendingSalesQuery lacks %q", want)
		}
	}
	for _, want := range []string{
		"INSERT INTO auctionmatchmodel",
		"kind, source, item_id, status, tcgplayer_product_id, printing, card_id, grader, grade, grade_label",
		"method, reason, score, candidates, matcher_version, datastore_date, matched_at",
		"ON CONFLICT (kind, source, item_id) DO UPDATE SET",
		"status = EXCLUDED.status",
		"matched_at = EXCLUDED.matched_at",
		"$15, $16, $17)",
	} {
		if !strings.Contains(saveQuery, want) {
			t.Errorf("saveQuery lacks %q", want)
		}
	}
	if strings.Contains(saveQuery, "auctionsalemodel") {
		t.Error("the save writes to the sale table; it may only write verdicts")
	}
}

func TestSaveArgsWriteNothingForWhatAVerdictDoesNotSay(t *testing.T) {
	day := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	read := time.Date(2026, 11, 28, 9, 30, 0, 0, time.UTC)
	row := slabtitle.Row{Kind: "sale", Source: "fanatics", ID: "WEEKLY1"}
	matched := saveArgs(row, slabtitle.Verdict{
		Status: slabtitle.Matched, ProductID: 89324, Printing: "Reverse Holofoil", CardID: "id",
		Grader: "CGC", Grade: 9.5, GradeLabel: "gemMint", Method: "number_name_set", Score: 1,
	}, "pokemon-4", day, read)
	want := []any{"sale", "fanatics", "WEEKLY1", "matched", int64(89324), "Reverse Holofoil", "id", "CGC", 9.5, "gemMint",
		"number_name_set", nil, 1.0, nil, "pokemon-4", day, read}
	if len(matched) != len(want) {
		t.Fatalf("%d args, want %d", len(matched), len(want))
	}
	for i := range want {
		if matched[i] != want[i] {
			t.Errorf("arg %d = %#v, want %#v", i+1, matched[i], want[i])
		}
	}

	rejected := saveArgs(row, slabtitle.Verdict{Status: slabtitle.Rejected, Reason: "language"}, "pokemon-4", day, read)
	for _, i := range []int{4, 5, 6, 7, 8, 9, 10, 13} {
		if rejected[i] != nil {
			t.Errorf("arg %d = %#v, want NULL for a rejected row", i+1, rejected[i])
		}
	}
	if rejected[11] != "language" {
		t.Errorf("reason = %#v", rejected[11])
	}

	ambiguous := saveArgs(row, slabtitle.Verdict{Status: slabtitle.Ambiguous, Candidates: []int64{42382, 657516}}, "pokemon-4", day, read)
	if ambiguous[13] != "[42382,657516]" {
		t.Errorf("candidates = %#v, want a JSON array", ambiguous[13])
	}
}

func TestTheLotQueryReadsLiveLotsByTheSalesRules(t *testing.T) {
	for _, want := range []string{
		"coalesce(l.grader, ''), coalesce(l.grade, 0), coalesce(l.card_number, ''), coalesce(l.year, 0)",
		"FROM auctionlotmodel l",
		"LEFT JOIN auctionmatchmodel m ON m.kind = 'lot' AND m.source = l.source AND m.item_id = l.lot_id",
		"l.game = $1",
		"l.status = 'live' AND l.ends_at > now()",
		"(l.source, l.lot_id) > ($2, $3)",
		"$4 OR m.item_id IS NULL",
		"m.matcher_version <> $5",
		"m.matched_at < l.updated_at",
		"m.status <> 'matched' AND m.datastore_date < $7",
		"ORDER BY l.source, l.lot_id",
		"LIMIT $6",
		"coalesce(l.year, 0), statement_timestamp()",
	} {
		if !strings.Contains(pendingLotsQuery, want) {
			t.Errorf("pendingLotsQuery lacks %q", want)
		}
	}
	if strings.Contains(pendingLotsQuery, "auctionsalemodel") || strings.Contains(pendingLotsQuery, "'sale'") {
		t.Error("the lot query reads sales")
	}
	if !strings.Contains(pendingSalesQuery, "coalesce(s.card_number, ''), 0, statement_timestamp()") {
		t.Error("the sale query does not read the stated card number")
	}
	if strings.Contains(pendingSalesQuery, "auctionlotmodel") || strings.Contains(pendingSalesQuery, "'lot'") {
		t.Error("the sale query reads lots")
	}
}

func TestEachKindReadsItsOwnQuery(t *testing.T) {
	for kind, want := range map[string]string{kindSale: pendingSalesQuery, kindLot: pendingLotsQuery} {
		got, err := pendingQuery(kind)
		if err != nil || got != want {
			t.Errorf("pendingQuery(%q) = another query or %v", kind, err)
		}
	}
	if _, err := pendingQuery("both"); err == nil {
		t.Error("pendingQuery accepted a kind that is no table")
	}
}

func TestALotsVerdictIsSavedUnderKindLot(t *testing.T) {
	day := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	args := saveArgs(slabtitle.Row{Kind: kindLot, Source: "fanatics", ID: "LOT9"},
		slabtitle.Verdict{Status: slabtitle.Unmatched, Reason: "no_card"}, "onepiece-1", day, day)
	if args[14] != "onepiece-1" {
		t.Errorf("version = %#v, want the one given", args[14])
	}
	if args[0] != "lot" || args[1] != "fanatics" || args[2] != "LOT9" {
		t.Errorf("key = %#v %#v %#v, want lot fanatics LOT9", args[0], args[1], args[2])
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
		args := pruneArgs(stored, slabtitle.VersionFamily(game))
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
