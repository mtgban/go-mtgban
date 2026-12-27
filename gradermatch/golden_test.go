package gradermatch

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// updateGolden holds a -update-graders-<game> flag per game with a title
// matcher: with it set, the game's golden test rewrites its table.
var updateGolden = goldenFlags()

func goldenFlags() map[matcher.Game]*bool {
	flags := map[matcher.Game]*bool{}
	for _, game := range slabtitle.Games() {
		flags[game] = flag.Bool("update-graders-"+string(game), false,
			"rewrite testdata/"+string(game)+"_golden.tsv with the verdicts the graders' cards now get")
	}
	return flags
}

// goldenVersionPrefix opens the table's comment line naming the version its
// verdicts are from.
const goldenVersionPrefix = "# matcher version: "

// A golden row's columns: the card as the grader's table stores it, then the
// verdict it pins.
const (
	colGrader = iota
	colRef
	colSetName
	colName
	colNumber
	colYear
	colVariant
	colDescription
	colLanguage
	colStatus
	colProduct
	colPrinting
	goldenColumns
)

// goldenLine is one line of a golden table: its text without the line end,
// the line end, and the card it holds (nil for a comment or a blank).
type goldenLine struct {
	text, end string
	fields    []string
	card      *Card
}

// readGoldenTable reads a golden table of the game's stored name, and the
// index of its version line.
func readGoldenTable(data []byte, stored string) ([]goldenLine, int, error) {
	var lines []goldenLine
	version := -1
	for _, raw := range strings.SplitAfter(string(data), "\n") {
		if raw == "" {
			continue
		}
		text := strings.TrimSuffix(strings.TrimSuffix(raw, "\n"), "\r")
		line := goldenLine{text: text, end: raw[len(text):]}
		switch {
		case strings.HasPrefix(text, goldenVersionPrefix):
			if version >= 0 {
				return nil, 0, errors.New("two version lines")
			}
			version = len(lines)
		case text != "" && !strings.HasPrefix(text, "#"):
			fields := strings.Split(text, "\t")
			if len(fields) != goldenColumns {
				return nil, 0, fmt.Errorf("golden row has %d fields, want %d: %q", len(fields), goldenColumns, text)
			}
			year, err := strconv.Atoi(fields[colYear])
			if err != nil {
				return nil, 0, fmt.Errorf("year of %q: %w", text, err)
			}
			_, err = strconv.ParseInt(fields[colProduct], 10, 64)
			if err != nil {
				return nil, 0, fmt.Errorf("product of %q: %w", text, err)
			}
			line.fields = fields
			line.card = &Card{Grader: fields[colGrader], Ref: fields[colRef], Game: stored,
				SetName: fields[colSetName], Name: fields[colName], Number: fields[colNumber], Year: year,
				Variant: fields[colVariant], Description: fields[colDescription], Language: fields[colLanguage]}
		}
		lines = append(lines, line)
	}
	if version < 0 {
		return nil, 0, fmt.Errorf("no %q line", strings.TrimSpace(goldenVersionPrefix))
	}
	return lines, version, nil
}

// verdictColumns spells a verdict as a golden row's last columns.
func verdictColumns(verdict slabtitle.Verdict) []string {
	return []string{string(verdict.Status), strconv.FormatInt(verdict.ProductID, 10), verdict.Printing}
}

// Each game's golden table of graders' cards, testdata/<game>_golden.tsv,
// is matched under the game's datastore (gametest.Backend) exactly as Run
// matches a card, and each row's status, product and printing hold; a game
// whose table is absent is skipped. With -update-graders-<game> the table is
// rewritten with the verdicts given now and the current version, every
// other byte kept.
func TestGolden(t *testing.T) {
	for _, game := range slabtitle.Games() {
		t.Run(string(game), func(t *testing.T) {
			runGolden(t, game)
		})
	}
}

func runGolden(t *testing.T, game matcher.Game) {
	path := filepath.Join("testdata", string(game)+"_golden.tsv")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		t.Skipf("no %s: no samples of this game's graders' cards yet", path)
	}
	if err != nil {
		t.Fatal(err)
	}
	stored, _ := storedName(game)
	lines, version, err := readGoldenTable(data, stored)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	updating := *updateGolden[game]
	stated := strings.TrimPrefix(lines[version].text, goldenVersionPrefix)
	if !updating && stated != Version(game) {
		t.Fatalf("%s holds verdicts of %s, the version is %s: regenerate it with -update-graders-%s",
			path, stated, Version(game), game)
	}
	b := gametest.Backend(t, game)
	m, err := slabtitle.New(game, b)
	if err != nil {
		t.Fatal(err)
	}
	rows := 0
	for i, line := range lines {
		if line.card == nil {
			continue
		}
		rows++
		got := verdictColumns(verdictOf(m.Match, *line.card))
		want := line.fields[colStatus:]
		if updating {
			if strings.Join(got, "\t") != strings.Join(want, "\t") {
				t.Logf("%s %s %q: %q -> %q", line.card.Grader, line.card.Ref, Title(*line.card), want, got)
			}
			lines[i].text = strings.Join(append(line.fields[:colStatus:colStatus], got...), "\t")
			continue
		}
		t.Run(line.card.Grader+" "+line.card.Ref, func(t *testing.T) {
			if strings.Join(got, "\t") != strings.Join(want, "\t") {
				t.Errorf("%q: got %q, want %q", Title(*line.card), got, want)
			}
		})
	}
	if rows == 0 {
		t.Fatalf("%s holds no rows", path)
	}
	if !updating {
		return
	}
	lines[version].text = goldenVersionPrefix + Version(game)
	var out strings.Builder
	for _, line := range lines {
		out.WriteString(line.text)
		out.WriteString(line.end)
	}
	err = os.WriteFile(path, []byte(out.String()), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s: %d rows", path, rows)
}
