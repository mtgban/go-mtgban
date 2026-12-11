package slabtitle

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// goldenSample is a golden table of three rows: a match, an ambiguous title
// and a refusal, with a stale version line and CRLF line ends.
const goldenSample = "# matcher version: lorcana-1\r\n" +
	"# title\tstatus\tproduct id\tprinting\treason\tslab\tgrader\tgrade\tstated number\tstated year\r\n" +
	"# A section\r\n" +
	"Card A #1\tmatched\t11\tNormal\t\tPSA 10 gemMint\tPSA\t10\t1\t0\r\n" +
	"\r\n" +
	"Card B #2\tambiguous\t0\t\tseveral_cards\tCGC 9.5\tCGC\t9.5\t\t2024\r\n" +
	"Card C #3\trejected\t0\t\tlanguage\t\t\t0\t\t0\r\n"

// sampleVerdicts are the verdicts goldenSample pins, by title.
func sampleVerdicts() map[string]Verdict {
	return map[string]Verdict{
		"Card A #1": {Status: Matched, ProductID: 11, Printing: "Normal", Grader: "PSA", Grade: 10, GradeLabel: "gemMint"},
		"Card B #2": {Status: Ambiguous, Reason: "several_cards", Grader: "CGC", Grade: 9.5},
		"Card C #3": {Status: Rejected, Reason: "language"},
	}
}

// writeSample writes goldenSample to a temporary directory, answering the
// table's path and the allow file's.
func writeSample(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "lorcana_golden.tsv")
	err := os.WriteFile(path, []byte(goldenSample), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	return path, filepath.Join(dir, "lorcana_flips.txt")
}

// fakeMatch answers the verdict verdicts holds for a row's title.
func fakeMatch(verdicts map[string]Verdict) func(Row) Verdict {
	return func(row Row) Verdict {
		return verdicts[row.Title]
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// withCurrentVersion is goldenSample with the version line the matcher
// writes.
func withCurrentVersion(table string) string {
	return strings.Replace(table, "lorcana-1", Version(matcher.GameLorcana), 1)
}

// writeAllow writes the allow file with the given lines.
func writeAllow(t *testing.T, allow string, lines ...string) {
	t.Helper()
	err := os.WriteFile(allow, []byte(strings.Join(lines, "\r\n")+"\r\n"), 0o644)
	if err != nil {
		t.Fatal(err)
	}
}

func TestRegenerateGoldenKeepsAnUnchangedTable(t *testing.T) {
	path, allow := writeSample(t)
	regen, err := regenerateGolden(path, allow, matcher.GameLorcana, fakeMatch(sampleVerdicts()))
	if err != nil {
		t.Fatal(err)
	}
	if len(regen.changes) != 0 {
		t.Errorf("changes = %q, want none", regen.changes)
	}
	got := readFile(t, path)
	want := withCurrentVersion(goldenSample)
	if got != want {
		t.Errorf("table =\n%q\nwant\n%q", got, want)
	}
}

func TestRegenerateGoldenWritesAChangeOnTheSameSide(t *testing.T) {
	path, allow := writeSample(t)
	verdicts := sampleVerdicts()
	verdicts["Card B #2"] = Verdict{Status: Rejected, Reason: "variant", Grader: "CGC", Grade: 9.5}
	verdicts["Card A #1"] = Verdict{Status: Matched, ProductID: 11, Printing: "Normal", Reason: "x", Grader: "PSA",
		Grade: 10, GradeLabel: "gemMint"}
	regen, err := regenerateGolden(path, allow, matcher.GameLorcana, fakeMatch(verdicts))
	if err != nil {
		t.Fatal(err)
	}
	if len(regen.changes) != 2 {
		t.Errorf("changes = %q, want two", regen.changes)
	}
	want := strings.NewReplacer(
		"Card A #1\tmatched\t11\tNormal\t\t", "Card A #1\tmatched\t11\tNormal\tx\t",
		"Card B #2\tambiguous\t0\t\tseveral_cards", "Card B #2\trejected\t0\t\tvariant",
	).Replace(withCurrentVersion(goldenSample))
	got := readFile(t, path)
	if got != want {
		t.Errorf("table =\n%q\nwant\n%q", got, want)
	}
}

func TestRegenerateGoldenRefusesAFlip(t *testing.T) {
	path, allow := writeSample(t)
	verdicts := sampleVerdicts()
	verdicts["Card B #2"] = Verdict{Status: Rejected, Reason: "variant"}
	verdicts["Card C #3"] = Verdict{Status: Matched, ProductID: 33, Printing: "Normal"}
	regen, err := regenerateGolden(path, allow, matcher.GameLorcana, fakeMatch(verdicts))
	if err == nil {
		t.Fatal("a row moving from rejected to matched was written")
	}
	if !slices.Equal(regen.refused, []string{"Card C #3\tmatched\t33\tNormal"}) {
		t.Errorf("refused = %q, want Card C #3's allowance alone", regen.refused)
	}
	if len(regen.changes) != 1 || !strings.Contains(regen.changes[0], "Card B #2") {
		t.Errorf("changes = %q, want Card B #2 alone", regen.changes)
	}
	got := readFile(t, path)
	if got != goldenSample {
		t.Errorf("table was changed:\n%q", got)
	}
}

func TestRegenerateGoldenRefusesAnotherProduct(t *testing.T) {
	for name, moved := range map[string]Verdict{
		"product":  {Status: Matched, ProductID: 12, Printing: "Normal"},
		"printing": {Status: Matched, ProductID: 11, Printing: "Foil"},
	} {
		t.Run(name, func(t *testing.T) {
			path, allow := writeSample(t)
			verdicts := sampleVerdicts()
			verdicts["Card A #1"] = moved
			regen, err := regenerateGolden(path, allow, matcher.GameLorcana, fakeMatch(verdicts))
			if err == nil {
				t.Fatal("a row matched to another product or printing was written")
			}
			if len(regen.refused) != 1 || !strings.Contains(regen.refused[0], "Card A #1") {
				t.Errorf("refused = %q, want Card A #1 alone", regen.refused)
			}
			got := readFile(t, path)
			if got != goldenSample {
				t.Errorf("table was changed:\n%q", got)
			}
		})
	}
}

func TestRegenerateGoldenWritesAnAllowedProduct(t *testing.T) {
	path, allow := writeSample(t)
	writeAllow(t, allow, "Card A #1\tmatched\t12\tFoil")
	verdicts := sampleVerdicts()
	verdicts["Card A #1"] = Verdict{Status: Matched, ProductID: 12, Printing: "Foil", Grader: "PSA", Grade: 10,
		GradeLabel: "gemMint"}
	regen, err := regenerateGolden(path, allow, matcher.GameLorcana, fakeMatch(verdicts))
	if err != nil {
		t.Fatal(err)
	}
	if len(regen.changes) != 1 || len(regen.unused) != 0 {
		t.Errorf("changes = %q, unused = %q, want one change", regen.changes, regen.unused)
	}
	want := strings.Replace(withCurrentVersion(goldenSample),
		"Card A #1\tmatched\t11\tNormal\t", "Card A #1\tmatched\t12\tFoil\t", 1)
	got := readFile(t, path)
	if got != want {
		t.Errorf("table =\n%q\nwant\n%q", got, want)
	}
}

func TestRegenerateGoldenWritesAnAllowedFlip(t *testing.T) {
	path, allow := writeSample(t)
	writeAllow(t, allow, "Card A #1\tambiguous\t0\t")
	verdicts := sampleVerdicts()
	verdicts["Card A #1"] = Verdict{Status: Ambiguous, Reason: "printing", Grader: "PSA", Grade: 10, GradeLabel: "gemMint"}
	regen, err := regenerateGolden(path, allow, matcher.GameLorcana, fakeMatch(verdicts))
	if err != nil {
		t.Fatal(err)
	}
	if len(regen.changes) != 1 {
		t.Errorf("changes = %q, want one", regen.changes)
	}
	want := strings.Replace(withCurrentVersion(goldenSample),
		"Card A #1\tmatched\t11\tNormal\t", "Card A #1\tambiguous\t0\t\tprinting", 1)
	got := readFile(t, path)
	if got != want {
		t.Errorf("table =\n%q\nwant\n%q", got, want)
	}
}

func TestRegenerateGoldenReportsUnusedAllowances(t *testing.T) {
	path, allow := writeSample(t)
	writeAllow(t, allow, "Card A #1\tambiguous\t0\t", "Card B #2\trejected\t0\t", "Card Z #9\tmatched\t9\tNormal")
	verdicts := sampleVerdicts()
	verdicts["Card A #1"] = Verdict{Status: Ambiguous, Reason: "printing"}
	verdicts["Card B #2"] = Verdict{Status: Rejected, Reason: "variant"}
	regen, err := regenerateGolden(path, allow, matcher.GameLorcana, fakeMatch(verdicts))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Card B #2\trejected\t0\t", "Card Z #9\tmatched\t9\tNormal"}
	if !slices.Equal(regen.unused, want) {
		t.Errorf("unused = %q, want %q", regen.unused, want)
	}
}

func TestRegenerateGoldenAllowsEveryRowOfATitleTheSameVerdict(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lorcana_golden.tsv")
	allow := filepath.Join(dir, "lorcana_flips.txt")
	sample := "# matcher version: lorcana-1\n" +
		"Card A #1\tmatched\t11\tNormal\t\t\tPSA\t10\t1\t0\n" +
		"Card A #1\tmatched\t11\tNormal\t\t\tCGC\t9\t1\t0\n"
	err := os.WriteFile(path, []byte(sample), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	verdicts := map[string]Verdict{"Card A #1": {Status: Ambiguous, Reason: "printing"}}
	regen, err := regenerateGolden(path, allow, matcher.GameLorcana, fakeMatch(verdicts))
	if err == nil || len(regen.refused) != 2 {
		t.Fatalf("err = %v, refused = %q, want both rows refused", err, regen.refused)
	}
	writeAllow(t, allow, "Card A #1\tambiguous\t0\t")
	regen, err = regenerateGolden(path, allow, matcher.GameLorcana, fakeMatch(verdicts))
	if err != nil {
		t.Fatal(err)
	}
	if len(regen.changes) != 2 {
		t.Errorf("changes = %q, want both rows", regen.changes)
	}
	want := withCurrentVersion(strings.ReplaceAll(sample, "matched\t11\tNormal\t\t", "ambiguous\t0\t\tprinting\t"))
	got := readFile(t, path)
	if got != want {
		t.Errorf("table =\n%q\nwant\n%q", got, want)
	}
}

func TestRegenerateGoldenKeepsTheHouse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "riftbound_golden.tsv")
	sample := "# matcher version: riftbound-0\r\n" +
		"Card A #1\tambiguous\t0\t\tprinting\t\tPSA\t10\t1\t2024\talt\r\n" +
		"Card B #2\tambiguous\t0\t\tprinting\t\t\t0\t\t0\tfanatics\r\n"
	err := os.WriteFile(path, []byte(sample), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	verdicts := map[string]Verdict{
		"Card A #1": {Status: Rejected, Reason: "variant"},
		"Card B #2": {Status: Ambiguous, Reason: "printing"},
	}
	_, err = regenerateGolden(path, filepath.Join(dir, "riftbound_flips.txt"), matcher.GameRiftbound,
		fakeMatch(verdicts))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer(
		"riftbound-0", Version(matcher.GameRiftbound),
		"ambiguous\t0\t\tprinting\t\tPSA", "rejected\t0\t\tvariant\t\tPSA",
	).Replace(sample)
	got := readFile(t, path)
	if got != want {
		t.Errorf("table =\n%q\nwant\n%q", got, want)
	}
}

func TestReadGoldenRefusesAStaleVersion(t *testing.T) {
	path, _ := writeSample(t)
	_, err := readGolden(path, matcher.GameLorcana)
	if err == nil {
		t.Error("a table of lorcana-1 was read")
	}
	err = os.WriteFile(path, []byte(withCurrentVersion(goldenSample)), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, err = readGolden(path, matcher.GameLorcana)
	if err != nil {
		t.Error(err)
	}
}

func TestParseGoldenWantsOneVersionLine(t *testing.T) {
	_, err := parseGolden(matcher.GameLorcana, []byte("Card A #1\tmatched\t11\tNormal\t\t\tPSA\t10\t1\t0\n"))
	if err == nil {
		t.Error("a table with no version line was read")
	}
	_, err = parseGolden(matcher.GameLorcana, []byte("# matcher version: a\n# matcher version: b\n"))
	if err == nil {
		t.Error("a table with two version lines was read")
	}
}

func TestParseGoldenReadsTheHouse(t *testing.T) {
	table, err := parseGolden(matcher.GameRiftbound,
		[]byte("# matcher version: x\nCard #1\tmatched\t1\tNormal\t\tPSA 10\tPSA\t10\t1\t2024\talt\n"))
	if err != nil {
		t.Fatal(err)
	}
	row := table.lines[1].row
	in := row.in
	if in.Source != "alt" || in.Grader != "PSA" || in.Grade != 10 || in.Number != "1" || in.Year != 2024 {
		t.Errorf("row = %+v", in)
	}
	if row.slab != "PSA 10" {
		t.Errorf("slab = %q, want PSA 10", row.slab)
	}
}

func TestRegenerateGoldenRefusesAMoveItsTitleIsNotAllowed(t *testing.T) {
	path, allow := writeSample(t)
	writeAllow(t, allow, "Card C #3\tambiguous\t0\t")
	verdicts := sampleVerdicts()
	verdicts["Card C #3"] = Verdict{Status: Matched, ProductID: 33, Printing: "Normal"}
	regen, err := regenerateGolden(path, allow, matcher.GameLorcana, fakeMatch(verdicts))
	if err == nil {
		t.Fatal("an allowance to ambiguous let the row match")
	}
	if !slices.Equal(regen.refused, []string{"Card C #3\tmatched\t33\tNormal"}) {
		t.Errorf("refused = %q, want Card C #3's allowance alone", regen.refused)
	}
	got := readFile(t, path)
	if got != goldenSample {
		t.Errorf("table was changed:\n%q", got)
	}
}

func TestRegenerateGoldenWritesAnotherSlab(t *testing.T) {
	path, allow := writeSample(t)
	verdicts := sampleVerdicts()
	verdicts["Card B #2"] = Verdict{Status: Ambiguous, Reason: "several_cards", Grader: "CGC", Grade: 10,
		GradeLabel: "pristine"}
	regen, err := regenerateGolden(path, allow, matcher.GameLorcana, fakeMatch(verdicts))
	if err != nil {
		t.Fatal(err)
	}
	if len(regen.changes) != 1 {
		t.Errorf("changes = %q, want one", regen.changes)
	}
	want := strings.Replace(withCurrentVersion(goldenSample), "several_cards\tCGC 9.5\t", "several_cards\tCGC 10 pristine\t", 1)
	got := readFile(t, path)
	if got != want {
		t.Errorf("table =\n%q\nwant\n%q", got, want)
	}
}

func TestGoldenPinsTheSlab(t *testing.T) {
	table, err := parseGolden(matcher.GameLorcana, []byte(goldenSample))
	if err != nil {
		t.Fatal(err)
	}
	golden := table.lines[3].row
	got := sampleVerdicts()["Card A #1"]
	if !sameVerdict(got, golden) {
		t.Errorf("%+v is not the verdict %q pins", got, golden.fields)
	}
	got.GradeLabel = ""
	if sameVerdict(got, golden) {
		t.Error("a verdict without the pinned grade label passed")
	}
}

// marketSample is a marketplace golden table of two rows, with a stale
// version line: its rows state no grader, grade, number or year.
const marketSample = "# matcher version: ebay-gundam-1\r\n" +
	"# title\tstatus\tproduct id\tprinting\treason\tslab\tgrader\tgrade\tstated number\tstated year\r\n" +
	"Card A #1 PSA 10\tmatched\t11\tNormal\t\tPSA 10\t\t\t\t\r\n" +
	"Card C #3 lot\trejected\t0\t\tnot_graded\t\t\t\t\t\r\n"

// recordingT is a goldenT that keeps what a run reports instead of failing
// the test running it; Fatal ends the goroutine it is called on, as
// testing.T's does.
type recordingT struct {
	*testing.T
	logs, errors, fatals []string
}

func (r *recordingT) Helper() {}

func (r *recordingT) Log(args ...any) {
	r.logs = append(r.logs, fmt.Sprint(args...))
}

func (r *recordingT) Logf(format string, args ...any) {
	r.logs = append(r.logs, fmt.Sprintf(format, args...))
}

func (r *recordingT) Error(args ...any) {
	r.errors = append(r.errors, fmt.Sprint(args...))
}

func (r *recordingT) Errorf(format string, args ...any) {
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}

func (r *recordingT) Fatal(args ...any) {
	r.fatals = append(r.fatals, fmt.Sprint(args...))
	runtime.Goexit()
}

func (r *recordingT) Fatalf(format string, args ...any) {
	r.fatals = append(r.fatals, fmt.Sprintf(format, args...))
	runtime.Goexit()
}

func (r *recordingT) Run(name string, _ func(*testing.T)) bool {
	r.errors = append(r.errors, "a recorded run asked for a subtest: "+name)
	return false
}

// recordGoldenFile runs runGoldenFile on its own goroutine, answering what it
// reported.
func recordGoldenFile(t *testing.T, file goldenFile, match func(Row) Verdict) *recordingT {
	t.Helper()
	rec := &recordingT{T: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		runGoldenFile(rec, file, match)
	}()
	<-done
	return rec
}

func TestRunGoldenFileRefusesAFlipInAMarketplaceFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ebay_gundam_cases.tsv")
	err := os.WriteFile(path, []byte(marketSample), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	update := true
	file := goldenFile{path: path, flips: filepath.Join(dir, "ebay_gundam_flips.txt"), version: "ebay-gundam-2",
		update: &update, game: matcher.GameGundam, marketplace: true}
	verdicts := map[string]Verdict{
		"Card A #1 PSA 10": {Status: Matched, ProductID: 11, Printing: "Normal", Grader: "PSA", Grade: 10},
		"Card C #3 lot":    {Status: Matched, ProductID: 33, Printing: "Normal"},
	}

	rec := recordGoldenFile(t, file, fakeMatch(verdicts))
	if len(rec.fatals) != 1 || !strings.Contains(rec.fatals[0], "move between matched and not matched") {
		t.Errorf("fatals = %q, want the flip guard's refusal", rec.fatals)
	}
	if !slices.Contains(rec.logs, "refused, its allowance: Card C #3 lot\tmatched\t33\tNormal") {
		t.Errorf("logs = %q, want Card C #3 lot's allowance", rec.logs)
	}
	got := readFile(t, path)
	if got != marketSample {
		t.Errorf("table was changed:\n%q", got)
	}

	writeAllow(t, file.flips, "Card C #3 lot\tmatched\t33\tNormal")
	rec = recordGoldenFile(t, file, fakeMatch(verdicts))
	if len(rec.fatals) != 0 || len(rec.errors) != 0 {
		t.Fatalf("fatals = %q, errors = %q, want an allowed move written", rec.fatals, rec.errors)
	}
	want := strings.NewReplacer(
		"ebay-gundam-1", "ebay-gundam-2",
		"Card C #3 lot\trejected\t0\t\tnot_graded\t", "Card C #3 lot\tmatched\t33\tNormal\t\t",
	).Replace(marketSample)
	got = readFile(t, path)
	if got != want {
		t.Errorf("table =\n%q\nwant\n%q", got, want)
	}

	update = false
	file.version = "ebay-gundam-3"
	rec = recordGoldenFile(t, file, fakeMatch(verdicts))
	if len(rec.fatals) != 1 || !strings.Contains(rec.fatals[0], "-update-ebay-gundam") {
		t.Errorf("fatals = %q, want a stale version naming -update-ebay-gundam", rec.fatals)
	}
}

func TestMarketplaceRowsCarryNoStatedFields(t *testing.T) {
	file := goldenFile{version: "ebay-riftbound-1", game: matcher.GameRiftbound, marketplace: true}
	table, err := parseGoldenFile(file, []byte("# matcher version: ebay-riftbound-1\n"+
		"Galio #003 PSA 10\tmatched\t1\tNormal\t\tPSA 10\t\t\t\t\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := Row{Kind: "listing", Source: "ebay", ID: "x", Game: "riftbound", Title: "Galio #003 PSA 10"}
	if got := table.lines[1].row.in; got != want {
		t.Errorf("row = %+v, want %+v", got, want)
	}

	for _, stated := range []string{"PSA\t\t\t", "\t10\t\t", "\t\t003\t", "\t\t\t2024", "\t0\t\t0"} {
		_, err := parseGoldenFile(file, []byte("# matcher version: ebay-riftbound-1\n"+
			"Galio #003\tmatched\t1\tNormal\t\t\t"+stated+"\n"))
		if err == nil {
			t.Errorf("a marketplace row stating %q was read", stated)
		}
	}
	_, err = parseGoldenFile(file, []byte("# matcher version: ebay-riftbound-1\n"+
		"Galio #003\tmatched\t1\tNormal\t\t\t\t\t\t\talt\n"))
	if err == nil {
		t.Error("a marketplace row naming a house was read")
	}
}

func TestRunMarketGoldenReadsTheRealTitlesOnlyFromEbayGoldenDir(t *testing.T) {
	registerMarketplace(t, matcher.GameGundam, "ebay-gundam-1", Verdict{})
	cases, realDir := t.TempDir(), t.TempDir()
	old := marketCasesDir
	marketCasesDir = cases
	t.Cleanup(func() { marketCasesDir = old })
	for path, table := range map[string]string{
		filepath.Join(cases, "ebay_gundam_cases.tsv"): "# matcher version: ebay-gundam-1\n" +
			"Case #1\trejected\t0\t\tnot_graded\t\t\t\t\t\n",
		filepath.Join(realDir, "ebay_gundam_golden.tsv"): "# matcher version: ebay-gundam-1\n" +
			"Real #2\tunmatched\t0\t\tno_card\t\t\t\t\t\n",
	} {
		err := os.WriteFile(path, []byte(table), 0o644)
		if err != nil {
			t.Fatal(err)
		}
	}
	verdicts := map[string]Verdict{
		"Case #1": {Status: Rejected, Reason: "not_graded"},
		"Real #2": {Status: Unmatched, Reason: "no_card"},
	}
	var seen []string
	match := func(row Row) Verdict {
		seen = append(seen, row.Title)
		return verdicts[row.Title]
	}

	t.Run("unset", func(t *testing.T) {
		seen = nil
		t.Setenv(ebayGoldenDirVariable, "")
		runMarketGolden(t, matcher.GameGundam, match)
		if !slices.Equal(seen, []string{"Case #1"}) {
			t.Errorf("matched %q, want the cases alone", seen)
		}
	})
	t.Run("set", func(t *testing.T) {
		seen = nil
		t.Setenv(ebayGoldenDirVariable, realDir)
		runMarketGolden(t, matcher.GameGundam, match)
		if !slices.Equal(seen, []string{"Case #1", "Real #2"}) {
			t.Errorf("matched %q, want the cases and the real titles", seen)
		}
	})
	t.Run("set, holding no table of the game", func(t *testing.T) {
		seen = nil
		t.Setenv(ebayGoldenDirVariable, t.TempDir())
		runMarketGolden(t, matcher.GameGundam, match)
		if !slices.Equal(seen, []string{"Case #1"}) {
			t.Errorf("matched %q, want the cases alone", seen)
		}
	})
}
