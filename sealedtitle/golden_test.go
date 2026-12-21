package sealedtitle

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// goldenDirVariable names the directory holding the tables of real sealed
// listing titles, kept out of this repository beside slabtitle's
// marketplace tables.
const goldenDirVariable = "EBAY_GOLDEN_DIR"

// goldenVersion opens a table's line naming the matcher version its
// verdicts are of.
const goldenVersion = "# matcher version: "

// updateGolden holds a -update-ebay-sealed-<game> flag per game: with it
// set, TestGolden rewrites the game's table.
var updateGolden = goldenFlags()

func goldenFlags() map[matcher.Game]*bool {
	flags := map[matcher.Game]*bool{}
	for _, game := range Games() {
		flags[game] = flag.Bool("update-ebay-sealed-"+string(game), false,
			"rewrite "+goldenDirVariable+"'s "+goldenName(game)+" with the verdicts the matcher now gives")
	}
	return flags
}

// goldenName is the file name of a game's table.
func goldenName(game matcher.Game) string {
	return "ebay_sealed_" + string(game) + "_golden.tsv"
}

// TestGolden matches every title of each game's table of real sealed listing
// titles, ebay_sealed_<game>_golden.tsv in EBAY_GOLDEN_DIR, against the
// game's datastore, and fails each row whose verdict is not the one pinned.
// It is skipped where the variable is unset or the directory holds no table
// for the game.
//
// A row is tab separated: the segment, the title, the status, the reason, the
// product (a match's card id, or the TCGplayer ids an ambiguous verdict
// lists, comma separated) and, for reading only, the matched product's set
// and name. A line starting with # is a comment, and the table's version
// line must name the game's Version. With -update-ebay-sealed-<game> the
// table is rewritten instead: every row's verdict columns and the version
// line, each changed row logged. A row holding only a segment and a title is
// filled in, which is how a table is first built.
func TestGolden(t *testing.T) {
	dir := os.Getenv(goldenDirVariable)
	if dir == "" {
		t.Skipf("%s is not set: the real titles are kept outside this repository", goldenDirVariable)
	}
	for _, game := range Games() {
		t.Run(string(game), func(t *testing.T) {
			path := filepath.Join(dir, goldenName(game))
			data, err := os.ReadFile(path)
			if errors.Is(err, os.ErrNotExist) {
				t.Skipf("%s holds no %s", goldenDirVariable, goldenName(game))
			}
			if err != nil {
				t.Fatal(err)
			}
			b := gametest.Backend(t, game)
			m, err := New(game, b)
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
			if *updateGolden[game] {
				rewriteGolden(t, path, lines, Version(game), m, b)
				return
			}
			checkGolden(t, lines, Version(game), m, b)
		})
	}
}

// checkGolden fails a table whose version line is not version, and each row
// whose verdict is not the one pinned.
func checkGolden(t *testing.T, lines []string, version string, m *Matcher, b *matcher.Backend) {
	t.Helper()
	versioned, rows := false, 0
	for i, text := range lines {
		if strings.HasPrefix(text, goldenVersion) {
			got := strings.TrimPrefix(text, goldenVersion)
			if got != version {
				t.Fatalf("the table is of %s, the matcher %s: run -update-ebay-sealed-<game> and read what it logs",
					got, version)
			}
			versioned = true
			continue
		}
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		cols := strings.Split(text, "\t")
		if len(cols) < 5 {
			t.Fatalf("line %d: %d columns, want 5 or 6: %q", i+1, len(cols), text)
		}
		rows++
		want := strings.Join(cols[2:5], " ")
		got := strings.Join(goldenVerdict(m, b, cols[0], cols[1])[:3], " ")
		if got != want {
			t.Errorf("line %d %q (%s): got %s, want %s", i+1, cols[1], cols[0], got, want)
		}
	}
	if !versioned {
		t.Fatalf("the table has no %q line", goldenVersion)
	}
	if rows == 0 {
		t.Fatal("the table is empty")
	}
}

// rewriteGolden writes the table back with every row's verdict as the
// matcher now gives it and the version line naming version, keeping the
// comments and the order of the rows, and logs each row that changed.
func rewriteGolden(t *testing.T, path string, lines []string, version string, m *Matcher, b *matcher.Backend) {
	t.Helper()
	var out []string
	versioned, changed := false, 0
	for i, text := range lines {
		if strings.HasPrefix(text, goldenVersion) {
			out = append(out, goldenVersion+version)
			versioned = true
			continue
		}
		if text == "" || strings.HasPrefix(text, "#") {
			out = append(out, text)
			continue
		}
		cols := strings.Split(text, "\t")
		if len(cols) < 2 {
			t.Fatalf("line %d: no segment and title: %q", i+1, text)
		}
		verdict := goldenVerdict(m, b, cols[0], cols[1])
		was := ""
		if len(cols) >= 5 {
			was = strings.Join(cols[2:5], " ")
		}
		now := strings.Join(verdict[:3], " ")
		if now != was {
			t.Logf("line %d %q (%s): %s -> %s %s", i+1, cols[1], cols[0], was, now, verdict[3])
			changed++
		}
		out = append(out, strings.Join(append(cols[:2:2], verdict...), "\t"))
	}
	if !versioned {
		out = append([]string{goldenVersion + version}, out...)
	}
	err := os.WriteFile(path, []byte(strings.Join(out, "\n")+"\n"), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s: %d rows changed", path, changed)
}

// goldenVerdict matches a title and answers a row's verdict columns: the
// status, the reason, the product and the matched product's set and name.
func goldenVerdict(m *Matcher, b *matcher.Backend, segment, title string) []string {
	v := m.Match(Row{Title: title, Segment: segment})
	product, name := v.CardID, ""
	switch v.Status {
	case slabtitle.Matched:
		co := b.UUIDs[v.CardID]
		name = co.Edition + " / " + co.Name
	case slabtitle.Ambiguous:
		ids := make([]string, 0, len(v.Candidates))
		for _, id := range v.Candidates {
			ids = append(ids, strconv.FormatInt(id, 10))
		}
		product = strings.Join(ids, ",")
	}
	return []string{string(v.Status), v.Reason, product, name}
}
