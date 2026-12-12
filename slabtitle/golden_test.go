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

// updateMarketGolden holds a -update-ebay-<game> flag per game with a
// marketplace reading: with it set, the game's marketplace golden test
// rewrites its tables.
var updateMarketGolden = marketGoldenFlags()

func marketGoldenFlags() map[matcher.Game]*bool {
	flags := map[matcher.Game]*bool{}
	for _, game := range MarketplaceGames() {
		name := "ebay_" + string(game)
		flags[game] = flag.Bool("update-ebay-"+string(game), false,
			"rewrite testdata/"+name+"_cases.tsv and, with "+ebayGoldenDirVariable+" set, its "+name+
				"_golden.tsv with the verdicts the marketplace matcher now gives")
	}
	return flags
}

// ebayGoldenDirVariable names the directory holding the marketplace golden
// tables of real titles, which are kept out of this repository.
const ebayGoldenDirVariable = "EBAY_GOLDEN_DIR"

// marketCasesDir holds the marketplace golden tables of titles written for
// the tests.
var marketCasesDir = "testdata"

// goldenFile is a golden table: its path, the allow file beside it (see
// allowance), the matcher version its verdicts must be of, its update flag
// (nil for none) and its game. A marketplace table's rows are listings with
// nothing stated beside the title.
type goldenFile struct {
	path, flips, version string
	update               *bool
	game                 matcher.Game
	marketplace          bool
}

// houseGolden is a game's golden table of house titles.
func houseGolden(game matcher.Game) goldenFile {
	return goldenFile{path: filepath.Join("testdata", string(game)+"_golden.tsv"),
		flips: filepath.Join("testdata", string(game)+"_flips.txt"), version: Version(game),
		update: updateGolden[game], game: game}
}

// marketGolden is a game's marketplace golden table named file in dir, with
// the allow file beside it.
func marketGolden(game matcher.Game, dir, file string) goldenFile {
	return goldenFile{path: filepath.Join(dir, file), flips: filepath.Join(dir, "ebay_"+string(game)+"_flips.txt"),
		version: MarketplaceVersion(game), update: updateMarketGolden[game], game: game, marketplace: true}
}

// updateFlag names the flag that rewrites the table.
func (f goldenFile) updateFlag() string {
	if f.marketplace {
		return "update-ebay-" + string(f.game)
	}
	return "update-" + string(f.game)
}

// updating reports whether the table's update flag is set.
func (f goldenFile) updating() bool {
	return f.update != nil && *f.update
}

// goldenVersionPrefix opens the table's comment line naming the matcher
// version its verdicts are from.
const goldenVersionPrefix = "# matcher version: "

// goldenHousePrefix opens a house table's comment line naming the house the
// rows below it are sales of, until the next such line; rows above any are
// Fanatics Collect's, and a row's own house column comes first.
const goldenHousePrefix = "# house: "

// A golden row's columns: the title, the verdict (status, product id,
// printing, reason, and the slab it reads, slabOf), then what the house
// states beside the title (grader, grade, number, year) and, for Riftbound
// and Gundam, the house.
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

// columns answers how many columns the table's rows carry: a marketplace
// table names no house.
func (f goldenFile) columns() int {
	if (f.game == matcher.GameRiftbound || f.game == matcher.GameGundam) && !f.marketplace {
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

// parseGolden reads a golden table of a game's house titles.
func parseGolden(game matcher.Game, data []byte) (goldenTable, error) {
	return parseGoldenFile(goldenFile{game: game}, data)
}

// parseGoldenFile reads a golden table.
func parseGoldenFile(file goldenFile, data []byte) (goldenTable, error) {
	table := goldenTable{version: -1}
	house := "fanatics"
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
		case strings.HasPrefix(text, goldenHousePrefix):
			house = strings.TrimPrefix(text, goldenHousePrefix)
			if file.marketplace || !slices.Contains(houses, house) {
				return table, fmt.Errorf("house line %q: no house of a house table", text)
			}
		case text != "" && !strings.HasPrefix(text, "#"):
			row, err := parseGoldenRow(file, text, house)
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

func parseGoldenRow(file goldenFile, text, house string) (*goldenRow, error) {
	fields := strings.Split(text, "\t")
	if len(fields) != file.columns() {
		return nil, fmt.Errorf("golden row has %d fields, want %d: %q", len(fields), file.columns(), text)
	}
	product, err := strconv.ParseInt(fields[colProduct], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("product of %q: %w", text, err)
	}
	want := Verdict{Status: Status(fields[colStatus]), ProductID: product, Printing: fields[colPrinting],
		Reason: fields[colReason]}
	in, err := goldenInput(file, fields, text, house)
	if err != nil {
		return nil, err
	}
	return &goldenRow{fields: fields, in: in, want: want, slab: fields[colSlab]}, nil
}

// goldenInput is the row a golden row gives the matcher: a sale by the house
// (its own column, else the table's house line) with what the house states
// beside its title, or a marketplace listing, which states nothing.
func goldenInput(file goldenFile, fields []string, text, house string) (Row, error) {
	game := file.game
	if file.marketplace {
		if strings.Join(fields[colGrader:colHouse], "") != "" {
			return Row{}, fmt.Errorf("marketplace row states a grader, grade, number or year: %q", text)
		}
		return Row{Kind: "listing", Source: "ebay", ID: "x", Game: string(game), Title: fields[colTitle]}, nil
	}
	grade, err := strconv.ParseFloat(fields[colGrade], 64)
	if err != nil {
		return Row{}, fmt.Errorf("grade of %q: %w", text, err)
	}
	year, err := strconv.Atoi(fields[colYear])
	if err != nil {
		return Row{}, fmt.Errorf("year of %q: %w", text, err)
	}
	in := Row{Kind: "sale", Source: house, ID: "x", Game: string(game), Title: fields[colTitle],
		Grader: fields[colGrader], Grade: grade, Number: fields[colNumber], Year: year}
	if len(fields) > colHouse {
		in.Source = fields[colHouse]
	}
	return in, nil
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
	runGoldenFile(t, houseGolden(game), match)
}

// runMarketGolden runs runGoldenFile on the game's marketplace golden tables:
// ebay_<game>_cases.tsv in testdata, of titles written for the tests, and,
// with EBAY_GOLDEN_DIR set, ebay_<game>_golden.tsv there, of real titles,
// skipped where the directory holds none. With -update-ebay-<game> set it
// rewrites both.
func runMarketGolden(t *testing.T, game matcher.Game, match func(Row) Verdict) {
	t.Helper()
	if MarketplaceVersion(game) == "" {
		t.Fatalf("%s has no marketplace reading", game)
	}
	name := "ebay_" + string(game)
	t.Run("cases", func(t *testing.T) {
		runGoldenFile(t, marketGolden(game, marketCasesDir, name+"_cases.tsv"), match)
	})
	t.Run("real titles", func(t *testing.T) {
		dir := os.Getenv(ebayGoldenDirVariable)
		if dir == "" {
			t.Skipf("%s is not set: the real titles are kept outside this repository", ebayGoldenDirVariable)
		}
		file := marketGolden(game, dir, name+"_golden.tsv")
		_, err := os.Stat(file.path)
		if errors.Is(err, os.ErrNotExist) {
			t.Skipf("%s holds no %s_golden.tsv", ebayGoldenDirVariable, name)
		}
		runGoldenFile(t, file, match)
	})
}

// goldenT is what runGoldenFile reports through; *testing.T is one.
type goldenT interface {
	testing.TB
	Run(name string, f func(*testing.T)) bool
}

// runGoldenFile matches every row of a golden table and fails each whose
// verdict is not the one pinned; with the table's update flag set it
// rewrites the table instead.
func runGoldenFile(t goldenT, file goldenFile, match func(Row) Verdict) {
	t.Helper()
	path, allow := file.path, file.flips
	if file.updating() {
		regen, err := regenerateGoldenFile(file, match)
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

	table, err := readGoldenFile(file)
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

// readGolden reads the game's golden table of house titles at path and
// refuses one whose version line is not the game's current Version.
func readGolden(path string, game matcher.Game) (goldenTable, error) {
	return readGoldenFile(goldenFile{path: path, version: Version(game), game: game})
}

// readGoldenFile reads a golden table and refuses one whose version line is
// not the table's version.
func readGoldenFile(file goldenFile) (goldenTable, error) {
	path := file.path
	data, err := os.ReadFile(path)
	if err != nil {
		return goldenTable{}, err
	}
	table, err := parseGoldenFile(file, data)
	if err != nil {
		return table, fmt.Errorf("%s: %w", path, err)
	}
	stated := strings.TrimPrefix(table.lines[table.version].text, goldenVersionPrefix)
	if stated != file.version {
		return table, fmt.Errorf("%s holds verdicts of %s, the matcher is %s: regenerate it with -%s",
			path, stated, file.version, file.updateFlag())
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

// regenerateGolden is regenerateGoldenFile on the game's table of house titles at path, with the allow file allow.
func regenerateGolden(path, allow string, game matcher.Game, match func(Row) Verdict) (goldenRegen, error) {
	return regenerateGoldenFile(goldenFile{path: path, flips: allow, version: Version(game), game: game}, match)
}

// regenerateGoldenFile matches every row of a table again and rewrites the verdicts that changed and the version
// line, keeping every other byte. A guarded move (see guardedMove) is refused unless the allow file holds its
// allowance (see allowance); with any move refused nothing is written.
func regenerateGoldenFile(file goldenFile, match func(Row) Verdict) (goldenRegen, error) {
	var regen goldenRegen
	path, allow := file.path, file.flips
	data, err := os.ReadFile(path)
	if err != nil {
		return regen, err
	}
	table, err := parseGoldenFile(file, data)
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

	table.lines[table.version].text = goldenVersionPrefix + file.version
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
