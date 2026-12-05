package slabtitle

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// goldenSample is a golden table of three rows: a match, an ambiguous title
// and a refusal, with a stale version line and CRLF line ends.
const goldenSample = "# matcher version: gundam-1\r\n" +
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
	path := filepath.Join(dir, "gundam_golden.tsv")
	err := os.WriteFile(path, []byte(goldenSample), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	return path, filepath.Join(dir, "gundam_flips.txt")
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
	return strings.Replace(table, "gundam-1", Version(matcher.GameGundam), 1)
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
	regen, err := regenerateGolden(path, allow, matcher.GameGundam, fakeMatch(sampleVerdicts()))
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
	regen, err := regenerateGolden(path, allow, matcher.GameGundam, fakeMatch(verdicts))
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
	regen, err := regenerateGolden(path, allow, matcher.GameGundam, fakeMatch(verdicts))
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
			regen, err := regenerateGolden(path, allow, matcher.GameGundam, fakeMatch(verdicts))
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
	regen, err := regenerateGolden(path, allow, matcher.GameGundam, fakeMatch(verdicts))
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
	regen, err := regenerateGolden(path, allow, matcher.GameGundam, fakeMatch(verdicts))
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
	regen, err := regenerateGolden(path, allow, matcher.GameGundam, fakeMatch(verdicts))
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
	path := filepath.Join(dir, "gundam_golden.tsv")
	allow := filepath.Join(dir, "gundam_flips.txt")
	sample := "# matcher version: gundam-1\n" +
		"Card A #1\tmatched\t11\tNormal\t\t\tPSA\t10\t1\t0\n" +
		"Card A #1\tmatched\t11\tNormal\t\t\tCGC\t9\t1\t0\n"
	err := os.WriteFile(path, []byte(sample), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	verdicts := map[string]Verdict{"Card A #1": {Status: Ambiguous, Reason: "printing"}}
	regen, err := regenerateGolden(path, allow, matcher.GameGundam, fakeMatch(verdicts))
	if err == nil || len(regen.refused) != 2 {
		t.Fatalf("err = %v, refused = %q, want both rows refused", err, regen.refused)
	}
	writeAllow(t, allow, "Card A #1\tambiguous\t0\t")
	regen, err = regenerateGolden(path, allow, matcher.GameGundam, fakeMatch(verdicts))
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
	_, err := readGolden(path, matcher.GameGundam)
	if err == nil {
		t.Error("a table of gundam-1 was read")
	}
	err = os.WriteFile(path, []byte(withCurrentVersion(goldenSample)), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, err = readGolden(path, matcher.GameGundam)
	if err != nil {
		t.Error(err)
	}
}

func TestParseGoldenWantsOneVersionLine(t *testing.T) {
	_, err := parseGolden(matcher.GameGundam, []byte("Card A #1\tmatched\t11\tNormal\t\t\tPSA\t10\t1\t0\n"))
	if err == nil {
		t.Error("a table with no version line was read")
	}
	_, err = parseGolden(matcher.GameGundam, []byte("# matcher version: a\n# matcher version: b\n"))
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
	regen, err := regenerateGolden(path, allow, matcher.GameGundam, fakeMatch(verdicts))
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
	regen, err := regenerateGolden(path, allow, matcher.GameGundam, fakeMatch(verdicts))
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
	table, err := parseGolden(matcher.GameGundam, []byte(goldenSample))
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
