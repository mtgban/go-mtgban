package slabtitle

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// updateGolden holds a -update-<game> flag per game with a title matcher:
// with it set, the game's golden test rewrites its table.
var updateGolden = goldenFlags()

func goldenFlags() map[matcher.Game]*bool {
	flags := map[matcher.Game]*bool{}
	for _, game := range Games() {
		flags[game] = flag.Bool("update-"+string(game), false,
			"rewrite testdata/"+string(game)+"_golden.tsv with the verdicts the matcher now gives")
	}
	return flags
}

// goldenVersionPrefix opens the table's comment line naming the matcher
// version its verdicts are from.
const goldenVersionPrefix = "# matcher version: "

// A golden row's columns: the title, the verdict (status, product id,
// printing, reason), then what the house states beside the title (grader,
// grade, number, year) and, for Riftbound, the house.
const (
	colTitle = iota
	colStatus
	colProduct
	colPrinting
	colReason
	colGrader
	colGrade
	colNumber
	colYear
	colHouse
)

// goldenColumns answers how many columns a game's golden rows carry.
func goldenColumns(game matcher.Game) int {
	if game == matcher.GameRiftbound {
		return colHouse + 1
	}
	return colHouse
}

// goldenLine is one line of a golden table: its text without the line end,
// the line end itself, and the row it holds (nil for a comment or a blank).
type goldenLine struct {
	text, end string
	row       *goldenRow
}

// goldenRow is a golden row: the input it gives the matcher and the verdict
// it pins.
type goldenRow struct {
	fields []string
	in     Row
	want   Verdict
}

// goldenTable is a golden table, line by line, with the index of its version
// line.
type goldenTable struct {
	lines   []goldenLine
	version int
}

// parseGolden reads a golden table of a game.
func parseGolden(game matcher.Game, data []byte) (goldenTable, error) {
	table := goldenTable{version: -1}
	columns := goldenColumns(game)
	for _, raw := range strings.SplitAfter(string(data), "\n") {
		if raw == "" {
			continue
		}
		text := strings.TrimSuffix(strings.TrimSuffix(raw, "\n"), "\r")
		line := goldenLine{text: text, end: raw[len(text):]}
		switch {
		case strings.HasPrefix(text, goldenVersionPrefix):
			if table.version >= 0 {
				return table, errors.New("two version lines")
			}
			table.version = len(table.lines)
		case text != "" && !strings.HasPrefix(text, "#"):
			row, err := parseGoldenRow(game, text, columns)
			if err != nil {
				return table, err
			}
			line.row = row
		}
		table.lines = append(table.lines, line)
	}
	if table.version < 0 {
		return table, fmt.Errorf("no %q line", strings.TrimSpace(goldenVersionPrefix))
	}
	return table, nil
}

func parseGoldenRow(game matcher.Game, text string, columns int) (*goldenRow, error) {
	fields := strings.Split(text, "\t")
	if len(fields) != columns {
		return nil, fmt.Errorf("golden row has %d fields, want %d: %q", len(fields), columns, text)
	}
	product, err := strconv.ParseInt(fields[colProduct], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("product of %q: %w", text, err)
	}
	grade, err := strconv.ParseFloat(fields[colGrade], 64)
	if err != nil {
		return nil, fmt.Errorf("grade of %q: %w", text, err)
	}
	year, err := strconv.Atoi(fields[colYear])
	if err != nil {
		return nil, fmt.Errorf("year of %q: %w", text, err)
	}
	in := Row{Kind: "sale", Source: "fanatics", ID: "x", Game: string(game), Title: fields[colTitle],
		Grader: fields[colGrader], Grade: grade, Number: fields[colNumber], Year: year}
	if columns > colHouse {
		in.Source = fields[colHouse]
	}
	want := Verdict{Status: Status(fields[colStatus]), ProductID: product, Printing: fields[colPrinting],
		Reason: fields[colReason]}
	return &goldenRow{fields: fields, in: in, want: want}, nil
}

// sameVerdict reports whether got pins what want does.
func sameVerdict(got, want Verdict) bool {
	return got.Status == want.Status && got.ProductID == want.ProductID &&
		got.Printing == want.Printing && got.Reason == want.Reason
}

// runGolden matches every row of the game's golden table and fails each
// whose verdict is not the one pinned; with -update-<game> set it rewrites
// the table instead.
func runGolden(t *testing.T, game matcher.Game, match func(Row) Verdict) {
	t.Helper()
	path := filepath.Join("testdata", string(game)+"_golden.tsv")
	if *updateGolden[game] {
		allow := filepath.Join("testdata", string(game)+"_flips.txt")
		regen, err := regenerateGolden(path, allow, game, match)
		for _, change := range regen.changes {
			t.Log(change)
		}
		for _, move := range regen.refused {
			t.Log("refused: " + move)
		}
		for _, title := range regen.unused {
			t.Logf("%s: %q allows no move", allow, title)
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s: %d rows changed", path, len(regen.changes))
		if len(regen.unused) > 0 {
			t.Errorf("%s lists %d titles that allow no move: the table is written, delete the file",
				allow, len(regen.unused))
		}
		return
	}

	table, err := readGolden(path, game)
	if err != nil {
		t.Fatal(err)
	}
	rows := 0
	for _, line := range table.lines {
		if line.row == nil {
			continue
		}
		rows++
		golden := line.row
		t.Run(golden.in.Title, func(t *testing.T) {
			got := match(golden.in)
			if !sameVerdict(got, golden.want) {
				want := golden.want
				t.Errorf("got %s %d %q %q, want %s %d %q %q",
					got.Status, got.ProductID, got.Printing, got.Reason,
					want.Status, want.ProductID, want.Printing, want.Reason)
			}
		})
	}
	if rows == 0 {
		t.Fatal("the golden table is empty")
	}
}

// readGolden reads the game's golden table at path and refuses one whose
// version line is not the game's current Version.
func readGolden(path string, game matcher.Game) (goldenTable, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return goldenTable{}, err
	}
	table, err := parseGolden(game, data)
	if err != nil {
		return table, fmt.Errorf("%s: %w", path, err)
	}
	stated := strings.TrimPrefix(table.lines[table.version].text, goldenVersionPrefix)
	if stated != Version(game) {
		return table, fmt.Errorf("%s holds verdicts of %s, the matcher is %s: regenerate it with -update-%s",
			path, stated, Version(game), game)
	}
	return table, nil
}

// guardedMove reports whether a row moving from want to got needs the allow
// file: it moves between matched and not matched, or stays matched on
// another product or printing.
func guardedMove(want, got Verdict) bool {
	if (got.Status == Matched) != (want.Status == Matched) {
		return true
	}
	return got.Status == Matched && (got.ProductID != want.ProductID || got.Printing != want.Printing)
}

// goldenRegen is what a regeneration found: a line per row written (or, on a
// refusal, that would be written), a line per guarded move refused, and the
// allow file's titles that allowed no move.
type goldenRegen struct {
	changes, refused, unused []string
}

// regenerateGolden matches every row of the table at path again and rewrites
// the verdicts that changed and the version line, keeping every other byte.
// A guarded move (see guardedMove) is refused unless the row's title is a
// line of the allow file, which then covers every row with that title; with
// any move refused nothing is written.
func regenerateGolden(path, allow string, game matcher.Game, match func(Row) Verdict) (goldenRegen, error) {
	var regen goldenRegen
	data, err := os.ReadFile(path)
	if err != nil {
		return regen, err
	}
	table, err := parseGolden(game, data)
	if err != nil {
		return regen, fmt.Errorf("%s: %w", path, err)
	}
	allowed, err := readFlipAllowances(allow)
	if err != nil {
		return regen, err
	}

	used := map[string]bool{}
	for i := range table.lines {
		golden := table.lines[i].row
		if golden == nil {
			continue
		}
		got := match(golden.in)
		if sameVerdict(got, golden.want) {
			continue
		}
		want := golden.want
		change := fmt.Sprintf("%q: %s %d %q %q -> %s %d %q %q", golden.in.Title,
			want.Status, want.ProductID, want.Printing, want.Reason,
			got.Status, got.ProductID, got.Printing, got.Reason)
		if guardedMove(want, got) {
			if !allowed[golden.in.Title] {
				regen.refused = append(regen.refused, change)
				continue
			}
			used[golden.in.Title] = true
		}
		regen.changes = append(regen.changes, change)
		golden.fields[colStatus] = string(got.Status)
		golden.fields[colProduct] = strconv.FormatInt(got.ProductID, 10)
		golden.fields[colPrinting] = got.Printing
		golden.fields[colReason] = got.Reason
		table.lines[i].text = strings.Join(golden.fields, "\t")
	}
	for title := range allowed {
		if !used[title] {
			regen.unused = append(regen.unused, title)
		}
	}
	slices.Sort(regen.unused)
	if len(regen.refused) > 0 {
		return regen, fmt.Errorf("%d rows move between matched and not matched, or to another product "+
			"or printing; %s left untouched (list a title in %s to allow its move)", len(regen.refused), path, allow)
	}

	table.lines[table.version].text = goldenVersionPrefix + Version(game)
	var out strings.Builder
	for _, line := range table.lines {
		out.WriteString(line.text)
		out.WriteString(line.end)
	}
	err = os.WriteFile(path, []byte(out.String()), 0o644)
	if err != nil {
		return regen, err
	}
	return regen, nil
}

// readFlipAllowances reads the titles, one a line, allowed a guarded move;
// an absent file allows none.
func readFlipAllowances(path string) (map[string]bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		title := strings.TrimSuffix(line, "\r")
		if title != "" {
			allowed[title] = true
		}
	}
	return allowed, nil
}
