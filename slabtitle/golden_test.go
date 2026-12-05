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
// printing, reason, and the slab it reads, slabOf), then what the house
// states beside the title (grader, grade, number, year) and, for Riftbound,
// the house.
const (
	colTitle = iota
	colStatus
	colProduct
	colPrinting
	colReason
	colSlab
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
	slab   string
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
	return &goldenRow{fields: fields, in: in, want: want, slab: fields[colSlab]}, nil
}

// slabOf spells the slab a verdict reads as a golden row's slab column: its
// grader, grade and grade label key, each left out where the verdict has
// none ("PSA 10 gemMint", "BGS 9.5", "").
func slabOf(verdict Verdict) string {
	var parts []string
	if verdict.Grader != "" {
		parts = append(parts, verdict.Grader)
	}
	if verdict.Grade != 0 {
		parts = append(parts, strconv.FormatFloat(verdict.Grade, 'f', -1, 64))
	}
	if verdict.GradeLabel != "" {
		parts = append(parts, verdict.GradeLabel)
	}
	return strings.Join(parts, " ")
}

// sameVerdict reports whether got is the verdict a golden row pins.
func sameVerdict(got Verdict, golden *goldenRow) bool {
	want := golden.want
	return got.Status == want.Status && got.ProductID == want.ProductID &&
		got.Printing == want.Printing && got.Reason == want.Reason && slabOf(got) == golden.slab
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
			t.Log("refused, its allowance: " + move)
		}
		for _, line := range regen.unused {
			t.Logf("%s: %q allows no move", allow, line)
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s: %d rows changed", path, len(regen.changes))
		if len(regen.unused) > 0 {
			t.Errorf("%s lists %d allowances that allow no move: the table is written, delete the file",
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
			if !sameVerdict(got, golden) {
				want := golden.want
				t.Errorf("got %s %d %q %q %q, want %s %d %q %q %q",
					got.Status, got.ProductID, got.Printing, got.Reason, slabOf(got),
					want.Status, want.ProductID, want.Printing, want.Reason, golden.slab)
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
// refusal, that would be written), the allowance line each guarded move
// refused would need, and the allow file's lines that allowed no move.
type goldenRegen struct {
	changes, refused, unused []string
}

// allowance spells the allow file's line letting a row with a title take a
// verdict: the title, the status, the product id and the printing, tab
// separated. A move is allowed only to the verdict its line names.
func allowance(title string, got Verdict) string {
	return strings.Join([]string{title, string(got.Status), strconv.FormatInt(got.ProductID, 10), got.Printing}, "\t")
}

// regenerateGolden matches every row of the table at path again and rewrites the verdicts that changed and the
// version line, keeping every other byte. A guarded move (see guardedMove) is refused unless the allow file holds
// its allowance (see allowance); with any move refused nothing is written.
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
		if sameVerdict(got, golden) {
			continue
		}
		want := golden.want
		change := fmt.Sprintf("%q: %s %d %q %q %q -> %s %d %q %q %q", golden.in.Title,
			want.Status, want.ProductID, want.Printing, want.Reason, golden.slab,
			got.Status, got.ProductID, got.Printing, got.Reason, slabOf(got))
		if guardedMove(want, got) {
			line := allowance(golden.in.Title, got)
			if !allowed[line] {
				regen.refused = append(regen.refused, line)
				continue
			}
			used[line] = true
		}
		regen.changes = append(regen.changes, change)
		golden.fields[colStatus] = string(got.Status)
		golden.fields[colProduct] = strconv.FormatInt(got.ProductID, 10)
		golden.fields[colPrinting] = got.Printing
		golden.fields[colReason] = got.Reason
		golden.fields[colSlab] = slabOf(got)
		table.lines[i].text = strings.Join(golden.fields, "\t")
	}
	for line := range allowed {
		if !used[line] {
			regen.unused = append(regen.unused, line)
		}
	}
	slices.Sort(regen.unused)
	if len(regen.refused) > 0 {
		return regen, fmt.Errorf("%d rows move between matched and not matched, or to another product "+
			"or printing; %s left untouched (add a refused move's allowance to %s to allow it)", len(regen.refused), path, allow)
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

// readFlipAllowances reads the allowances (see allowance), one a line; an
// absent file allows none.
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
		line = strings.TrimSuffix(line, "\r")
		if line != "" {
			allowed[line] = true
		}
	}
	return allowed, nil
}
