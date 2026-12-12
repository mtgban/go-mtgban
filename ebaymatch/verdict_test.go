package ebaymatch

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/slabtitle"
)

// listing is a listing verdict with a slab; only a matched one has a printing
// (stating gives another one the printing its title states).
func listing(status slabtitle.Status, product int64, reason string, candidates ...int64) *Verdict {
	v := &Verdict{
		Kind: KindListing, ItemID: "v1|1|0", Status: status, ProductID: product, Reason: reason, Candidates: candidates,
		CardID: "listing-card", Grader: "PSA", Grade: 9, GradeLabel: "Mint",
	}
	if status == slabtitle.Matched {
		v.Printing = "Holofoil"
	}
	return v
}

func stating(v *Verdict, printing string) *Verdict {
	v.Printing = printing
	return v
}

// product is a product verdict made by Pokemon's marketplace version, whose
// product verdicts may supply a listing's match.
func product(status slabtitle.Status, id int64) *Verdict {
	return &Verdict{Kind: KindProduct, ItemID: "100", Status: status, ProductID: id, Printing: "Normal", CardID: "product-card",
		MatcherVersion: slabtitle.PokemonMarketVersion}
}

func ambiguousProduct(candidates ...int64) *Verdict {
	return &Verdict{Kind: KindProduct, ItemID: "100", Status: slabtitle.Ambiguous, Candidates: candidates,
		MatcherVersion: slabtitle.PokemonMarketVersion}
}

func withoutSlab(v *Verdict) *Verdict {
	v.Grader, v.Grade, v.GradeLabel = "", 0, ""
	return v
}

func TestEffective(t *testing.T) {
	fromListing := Match{ProductID: 7, Printing: "Holofoil", CardID: "listing-card", Grader: "PSA", Grade: 9, GradeLabel: "Mint"}
	fromProduct := func(id int64) Match {
		return Match{ProductID: id, Printing: "Normal", CardID: "product-card", Grader: "PSA", Grade: 9, GradeLabel: "Mint"}
	}
	tests := []struct {
		name    string
		listing *Verdict
		product *Verdict
		want    Match
		wantWhy string
		wantOK  bool
	}{
		{"nil listing, no product", nil, nil, Match{}, NoMatchUnmatched, false},
		{"nil listing, matched product", nil, product(slabtitle.Matched, 7), Match{}, NoMatchUnmatched, false},
		{"matched, no product verdict", listing(slabtitle.Matched, 7, ""), nil, fromListing, "", true},
		{"matched, product not matched", listing(slabtitle.Matched, 7, ""), product(slabtitle.Ambiguous, 0), fromListing, "", true},
		{"matched, product unmatched", listing(slabtitle.Matched, 7, ""), product(slabtitle.Unmatched, 0), fromListing, "", true},
		{"matched, product matched to the same", listing(slabtitle.Matched, 7, ""), product(slabtitle.Matched, 7), fromListing, "", true},
		{"matched, product matched to another", listing(slabtitle.Matched, 7, ""), product(slabtitle.Matched, 8), Match{}, NoMatchMismatch, false},
		{"ambiguous, product matched and a candidate", listing(slabtitle.Ambiguous, 0, "", 7, 8), product(slabtitle.Matched, 8), fromProduct(8), "", true},
		{"ambiguous, product matched and not a candidate", listing(slabtitle.Ambiguous, 0, "", 7, 8), product(slabtitle.Matched, 9), Match{}, NoMatchMismatch, false},
		{"ambiguous, stating the product's printing", stating(listing(slabtitle.Ambiguous, 0, "", 8), "Normal"), product(slabtitle.Matched, 8), fromProduct(8), "", true},
		{"ambiguous, stating another printing", stating(listing(slabtitle.Ambiguous, 0, "", 8), "1st Edition"), product(slabtitle.Matched, 8), Match{}, NoMatchMismatch, false},
		{"ambiguous, stating another printing, no slab", withoutSlab(stating(listing(slabtitle.Ambiguous, 0, "", 8), "Holofoil")), product(slabtitle.Matched, 8), Match{}, NoMatchMismatch, false},
		{"unmatched, refusing reason, product matched", listing(slabtitle.Unmatched, 0, slabtitle.ReasonLanguage), product(slabtitle.Matched, 7), Match{}, NoMatchRefused, false},
		{"rejected, refusing reason, no product", listing(slabtitle.Rejected, 0, slabtitle.ReasonSeveralCards), nil, Match{}, NoMatchRefused, false},
		{"rejected, refusing reason, listing without a slab", withoutSlab(listing(slabtitle.Rejected, 0, slabtitle.ReasonNotGraded)), product(slabtitle.Matched, 7), Match{}, NoMatchRefused, false},
		{"unmatched, deferring reason, product matched", listing(slabtitle.Unmatched, 0, slabtitle.ReasonNoCard), product(slabtitle.Matched, 7), fromProduct(7), "", true},
		{"rejected, empty reason, product matched", listing(slabtitle.Rejected, 0, ""), product(slabtitle.Matched, 7), fromProduct(7), "", true},
		{"unmatched, deferring reason, no product", listing(slabtitle.Unmatched, 0, slabtitle.ReasonNoCard), nil, Match{}, NoMatchUnmatched, false},
		{"unmatched, deferring reason, product not matched", listing(slabtitle.Unmatched, 0, slabtitle.ReasonYear), product(slabtitle.Unmatched, 0), Match{}, NoMatchUnmatched, false},
		{"matched, no grader", withoutSlab(listing(slabtitle.Matched, 7, "")), nil, Match{}, NoMatchNoSlab, false},
		{"matched, grade 0", func() *Verdict { v := listing(slabtitle.Matched, 7, ""); v.Grade = 0; return v }(), nil, Match{}, NoMatchNoSlab, false},
		{"matched, grader without grade, same product", func() *Verdict { v := listing(slabtitle.Matched, 7, ""); v.Grade = 0; return v }(), product(slabtitle.Matched, 7), Match{}, NoMatchNoSlab, false},
		{"ambiguous, candidate product, no slab", withoutSlab(listing(slabtitle.Ambiguous, 0, "", 7, 8)), product(slabtitle.Matched, 8), Match{}, NoMatchNoSlab, false},
		{"deferring reason, product matched, no slab", withoutSlab(listing(slabtitle.Unmatched, 0, slabtitle.ReasonPrinting)), product(slabtitle.Matched, 7), Match{}, NoMatchNoSlab, false},
		{"unmatched with candidates is anything else", listing(slabtitle.Unmatched, 0, slabtitle.ReasonNumberMismatch, 7, 8), product(slabtitle.Matched, 7), Match{}, NoMatchUnmatched, false},
		{"unmatched, a reason in neither list", listing(slabtitle.Unmatched, 0, "never_heard_of"), product(slabtitle.Matched, 7), Match{}, NoMatchUnmatched, false},
		{"unknown status", listing("odd", 0, ""), product(slabtitle.Matched, 7), Match{}, NoMatchUnmatched, false},
		{"matched listing, product ambiguous without it", listing(slabtitle.Matched, 7, ""), ambiguousProduct(8, 9), Match{}, NoMatchMismatch, false},
		{"matched listing, product ambiguous with it", listing(slabtitle.Matched, 7, ""), ambiguousProduct(7, 9), fromListing, "", true},
		{"matched listing, product ambiguous, no candidates", listing(slabtitle.Matched, 7, ""), ambiguousProduct(), fromListing, "", true},
		{"matched listing without slab, product ambiguous without it", withoutSlab(listing(slabtitle.Matched, 7, "")), ambiguousProduct(8), Match{}, NoMatchMismatch, false},
		// Edge rows beyond the table.
		{"matched to product 0 is unmatched", listing(slabtitle.Matched, 0, ""), product(slabtitle.Matched, 7), Match{}, NoMatchUnmatched, false},
		{"product matched to 0 counts as no product verdict", listing(slabtitle.Matched, 7, ""), product(slabtitle.Matched, 0), fromListing, "", true},
		{"ambiguous, no candidates, product matched", listing(slabtitle.Ambiguous, 0, ""), product(slabtitle.Matched, 7), Match{}, NoMatchUnmatched, false},
		{"ambiguous, no product", listing(slabtitle.Ambiguous, 0, "", 7, 8), nil, Match{}, NoMatchUnmatched, false},
		{"ambiguous, product not matched", listing(slabtitle.Ambiguous, 0, "", 7, 8), product(slabtitle.Ambiguous, 0), Match{}, NoMatchUnmatched, false},
		{"matched, no slab and a different product is a mismatch", withoutSlab(listing(slabtitle.Matched, 7, "")), product(slabtitle.Matched, 8), Match{}, NoMatchMismatch, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, why, ok := Effective(tt.listing, tt.product)
			if got != tt.want || why != tt.wantWhy || ok != tt.wantOK {
				t.Errorf("Effective = %+v, %q, %v; want %+v, %q, %v", got, why, ok, tt.want, tt.wantWhy, tt.wantOK)
			}
		})
	}
}

var wantRefusing = []string{
	"language", "not_graded", "no_grade", "qualified_grade", "grade_mismatch", "non_set_product", "variant",
	"several_cards",
}
var wantDeferring = []string{
	"no_card", "no_set_overlap", "printing", "unexplained_words", "year", "number_mismatch", "",
}

func TestReasonSetsAreThoseOfC81(t *testing.T) {
	for name, tt := range map[string]struct{ got, want []string }{
		"refusing": {refusingReasons, wantRefusing}, "deferring": {deferringReasons, wantDeferring},
	} {
		got, want := slices.Sorted(slices.Values(tt.got)), slices.Sorted(slices.Values(tt.want))
		if !slices.Equal(got, want) {
			t.Errorf("%s reasons %q; want %q", name, got, want)
		}
	}
}

func TestEffectiveByReason(t *testing.T) {
	for _, reason := range wantRefusing {
		t.Run("refusing "+reason, func(t *testing.T) {
			_, why, ok := Effective(listing(slabtitle.Rejected, 0, reason), product(slabtitle.Matched, 7))
			if ok || why != NoMatchRefused {
				t.Errorf("got %q, %v; want %q, false", why, ok, NoMatchRefused)
			}
		})
	}
	for _, reason := range wantDeferring {
		t.Run("deferring "+reason, func(t *testing.T) {
			got, why, ok := Effective(listing(slabtitle.Unmatched, 0, reason), product(slabtitle.Matched, 7))
			want := Match{ProductID: 7, Printing: "Normal", CardID: "product-card", Grader: "PSA", Grade: 9, GradeLabel: "Mint"}
			if !ok || why != "" || got != want {
				t.Errorf("got %+v, %q, %v; want %+v", got, why, ok, want)
			}
		})
	}
}

func TestEffectiveMismatchWhenListingNamesAnotherProduct(t *testing.T) {
	_, why, ok := Effective(listing(slabtitle.Matched, 7, ""), product(slabtitle.Matched, 8))
	if ok || why != NoMatchMismatch {
		t.Errorf("got %q, %v; want %q, false", why, ok, NoMatchMismatch)
	}
}

func TestEffectiveMismatchWhenCandidatesLeaveTheProductOut(t *testing.T) {
	_, why, ok := Effective(listing(slabtitle.Ambiguous, 0, "", 7, 8), product(slabtitle.Matched, 9))
	if ok || why != NoMatchMismatch {
		t.Errorf("got %q, %v; want %q, false", why, ok, NoMatchMismatch)
	}
}

func TestEffectiveNeedsASlab(t *testing.T) {
	for _, grader := range []string{"", "PSA"} {
		l := listing(slabtitle.Matched, 7, "")
		l.Grader, l.Grade = grader, 0
		_, why, ok := Effective(l, nil)
		if ok || why != NoMatchNoSlab {
			t.Errorf("grader %q, grade 0: got %q, %v; want %q, false", grader, why, ok, NoMatchNoSlab)
		}
	}
	l := listing(slabtitle.Matched, 7, "")
	l.Grader = ""
	_, why, ok := Effective(l, nil)
	if ok || why != NoMatchNoSlab {
		t.Errorf("no grader, grade 9: got %q, %v; want %q, false", why, ok, NoMatchNoSlab)
	}
}

// sameVerdict compares two verdicts field by field (Candidates by content).
func sameVerdict(a, b Verdict) bool {
	ac, bc := a.Candidates, b.Candidates
	a.Candidates, b.Candidates = nil, nil
	return a.Kind == b.Kind && a.ItemID == b.ItemID && a.Status == b.Status && a.ProductID == b.ProductID &&
		a.Printing == b.Printing && a.CardID == b.CardID && a.Grader == b.Grader && a.Grade == b.Grade &&
		a.GradeLabel == b.GradeLabel && a.Method == b.Method && a.Reason == b.Reason && a.Score == b.Score &&
		a.MatcherVersion == b.MatcherVersion && a.DatastoreDate.Equal(b.DatastoreDate) && a.MatchedAt.Equal(b.MatchedAt) &&
		slices.Equal(ac, bc)
}

func TestEffectiveIsPure(t *testing.T) {
	l := listing(slabtitle.Ambiguous, 0, "", 8, 7)
	p := product(slabtitle.Matched, 7)
	l0, p0 := *l, *p
	l0.Candidates = slices.Clone(l.Candidates)
	Effective(l, p)
	Effective(l, p)
	if !sameVerdict(*l, l0) || !sameVerdict(*p, p0) {
		t.Errorf("arguments changed: %+v %+v", l, p)
	}
	if !slices.Equal(l.Candidates, []int64{8, 7}) {
		t.Errorf("candidates changed: %v", l.Candidates)
	}
}

// reasonConstants reads the Reason* constants of slabtitle/verdict.go: name to value.
func reasonConstants(t *testing.T) map[string]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "../slabtitle/verdict.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, decl := range file.Decls {
		gen, isGen := decl.(*ast.GenDecl)
		if !isGen || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs, isValue := spec.(*ast.ValueSpec)
			if !isValue {
				continue
			}
			for i, name := range vs.Names {
				if !strings.HasPrefix(name.Name, "Reason") {
					continue
				}
				if i >= len(vs.Values) {
					t.Fatalf("%s has no value; teach this test how to read it", name.Name)
				}
				lit, isLit := vs.Values[i].(*ast.BasicLit)
				if !isLit || lit.Kind != token.STRING {
					t.Fatalf("%s is not a string literal; teach this test how to read it", name.Name)
				}
				value, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatal(err)
				}
				found[name.Name] = value
			}
		}
	}
	return found
}

func TestEveryReasonIsRefusingOrDeferring(t *testing.T) {
	constants := reasonConstants(t)
	if len(constants) == 0 {
		t.Fatal("no Reason constants found in slabtitle/verdict.go")
	}
	for name, value := range constants {
		refusing, deferring := slices.Contains(refusingReasons, value), slices.Contains(deferringReasons, value)
		switch {
		case refusing && deferring:
			t.Errorf("%s (%q) is both refusing and deferring", name, value)
		case !refusing && !deferring:
			t.Errorf("%s (%q) is neither refusing nor deferring: classify it in verdict.go and SPECIFICATIONS.md §2.9", name, value)
		}
	}
	if len(refusingReasons) != 8 {
		t.Errorf("%d refusing reasons; SPECIFICATIONS.md §2.9 lists eight", len(refusingReasons))
	}
	for _, value := range append(slices.Clone(refusingReasons), deferringReasons...) {
		if value != "" && !slices.Contains(valuesOf(constants), value) {
			t.Errorf("reason %q is classified but no slabtitle constant has it", value)
		}
	}
}

func valuesOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

func TestVerdictColumns(t *testing.T) {
	got := VerdictColumns("m")
	if !strings.HasPrefix(got, "m.kind, m.item_id, m.status, ") || !strings.HasSuffix(got, ", m.matched_at") {
		t.Errorf("VerdictColumns(m) = %q", got)
	}
	got = VerdictColumns("")
	if !strings.HasPrefix(got, "kind, item_id, ") || strings.Contains(got, ".") {
		t.Errorf("VerdictColumns(\"\") = %q", got)
	}
	commas, want := strings.Count(VerdictColumns("m"), ","), len((&Verdict{}).targetsForTest())-1
	if commas != want {
		t.Errorf("%d separators for %d targets", commas, want+1)
	}
}

func (v *Verdict) targetsForTest() []any {
	targets, _ := Scan(v)
	return targets
}

// fakeDriver answers any query with one row of the values it holds.
type fakeDriver struct{ row []driver.Value }

func (d *fakeDriver) Open(string) (driver.Conn, error) { return &fakeConn{d}, nil }

type fakeConn struct{ d *fakeDriver }

func (c *fakeConn) Prepare(string) (driver.Stmt, error) { return &fakeStmt{c.d}, nil }
func (c *fakeConn) Close() error                        { return nil }
func (c *fakeConn) Begin() (driver.Tx, error)           { return nil, io.ErrUnexpectedEOF }

type fakeStmt struct{ d *fakeDriver }

func (s *fakeStmt) Close() error                               { return nil }
func (s *fakeStmt) NumInput() int                              { return -1 }
func (s *fakeStmt) Exec([]driver.Value) (driver.Result, error) { return nil, io.ErrUnexpectedEOF }
func (s *fakeStmt) Query([]driver.Value) (driver.Rows, error) {
	return &fakeRows{cols: columns, row: s.d.row}, nil
}

type fakeRows struct {
	cols []string
	row  []driver.Value
	done bool
}

func (r *fakeRows) Columns() []string { return r.cols }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	copy(dest, r.row)
	return nil
}

var driverCount int

// scanRow runs Scan against a database/sql driver that answers with row.
func scanRow(t *testing.T, row []driver.Value) (Verdict, bool, error) {
	t.Helper()
	driverCount++
	name := "ebaymatch-fake-" + strconv.Itoa(driverCount)
	sql.Register(name, &fakeDriver{row: row})
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.QueryContext(context.Background(), "SELECT "+VerdictColumns("m"))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatal("no row")
	}
	var v Verdict
	v.ItemID = "untouched"
	targets, finish := Scan(&v)
	err = rows.Scan(targets...)
	if err != nil {
		t.Fatal(err)
	}
	found, err := finish()
	return v, found, err
}

func TestScanReadsAllNullsAsNotFound(t *testing.T) {
	v, found, err := scanRow(t, make([]driver.Value, len(columns)))
	if err != nil || found {
		t.Fatalf("found %v, err %v; want false, nil", found, err)
	}
	if v.ItemID != "untouched" {
		t.Errorf("dest changed on a miss: %+v", v)
	}
}

func TestScanReadsAWrittenRow(t *testing.T) {
	date := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	at := time.Date(2026, 12, 7, 3, 4, 5, 0, time.UTC)
	// Types as lib/pq returns them: numeric and jsonb as []byte, ids as int64.
	row := []driver.Value{
		"listing", "v1|123|0", "matched", int64(42), "Holofoil", "card-1", "PSA", []byte("9.5"), "Gem Mint",
		"title", "", float64(1), []byte("[7,8]"), "pokemon-3", date, at,
	}
	v, found, err := scanRow(t, row)
	if err != nil || !found {
		t.Fatalf("found %v, err %v", found, err)
	}
	want := Verdict{
		Kind: KindListing, ItemID: "v1|123|0", Status: slabtitle.Matched, ProductID: 42, Printing: "Holofoil",
		CardID: "card-1", Grader: "PSA", Grade: 9.5, GradeLabel: "Gem Mint", Method: "title", Score: 1,
		Candidates: []int64{7, 8}, MatcherVersion: "pokemon-3", DatastoreDate: date, MatchedAt: at,
	}
	if !sameVerdict(v, want) {
		t.Errorf("got  %+v\nwant %+v", v, want)
	}
}

func TestScanReadsNullColumnsAsZero(t *testing.T) {
	at := time.Date(2026, 12, 7, 3, 4, 5, 0, time.UTC)
	row := []driver.Value{
		"product", "100", "unmatched", nil, nil, nil, nil, nil, nil, nil, "no_card", nil, nil, "pokemon-3", at, at,
	}
	v, found, err := scanRow(t, row)
	if err != nil || !found {
		t.Fatalf("found %v, err %v", found, err)
	}
	if v.ProductID != 0 || v.Printing != "" || v.Grade != 0 || v.Candidates != nil || v.Reason != "no_card" || v.Status != slabtitle.Unmatched {
		t.Errorf("got %+v", v)
	}
}

func TestScanDecodesCandidates(t *testing.T) {
	at := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name string
		json driver.Value
		want []int64
	}{
		{"bytes", []byte("[3, 1, 2]"), []int64{3, 1, 2}},
		{"string", "[5]", []int64{5}},
		{"empty array", []byte("[]"), nil},
		{"null", nil, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			row := []driver.Value{"listing", "x", "ambiguous", nil, nil, nil, nil, nil, nil, "m", nil, nil, tt.json, "pokemon-3", at, at}
			v, found, err := scanRow(t, row)
			if err != nil || !found {
				t.Fatalf("found %v, err %v", found, err)
			}
			if !slices.Equal(v.Candidates, tt.want) {
				t.Errorf("candidates %v; want %v", v.Candidates, tt.want)
			}
		})
	}
	row := []driver.Value{"listing", "x", "ambiguous", nil, nil, nil, nil, nil, nil, "m", nil, nil, []byte("not json"), "pokemon-3", at, at}
	_, _, err := scanRow(t, row)
	if err == nil {
		t.Error("malformed candidates gave no error")
	}
}

// A Magic product verdict refuses a listing that names another product, as
// any does, but supplies no listing its title leaves open; a Pokemon one
// still does, and one of any other version, or none, does not.
func TestEffectiveTakesNoMagicListingsCardFromItsProduct(t *testing.T) {
	withVersion := func(v *Verdict, version string) *Verdict {
		v.MatcherVersion = version
		return v
	}
	magic := slabtitle.MarketplaceVersion("magic")
	pokemon := slabtitle.MarketplaceVersion("pokemon")
	for _, tc := range []struct {
		name     string
		listing  *Verdict
		product  *Verdict
		ok       bool
		why      string
		fromProd bool
	}{
		{"magic ambiguous", listing(slabtitle.Ambiguous, 0, "", 7, 8),
			withVersion(product(slabtitle.Matched, 7), magic), false, NoMatchUnmatched, false},
		{"magic ambiguous, not a candidate", listing(slabtitle.Ambiguous, 0, "", 7, 8),
			withVersion(product(slabtitle.Matched, 9), magic), false, NoMatchMismatch, false},
		{"magic ambiguous, stating another printing", stating(listing(slabtitle.Ambiguous, 0, "", 7), "Foil"),
			withVersion(product(slabtitle.Matched, 7), magic), false, NoMatchMismatch, false},
		{"no version, ambiguous", listing(slabtitle.Ambiguous, 0, "", 7, 8),
			withVersion(product(slabtitle.Matched, 7), ""), false, NoMatchUnmatched, false},
		{"no version, deferring", listing(slabtitle.Rejected, 0, slabtitle.ReasonNoSetOverlap),
			withVersion(product(slabtitle.Matched, 7), ""), false, NoMatchUnmatched, false},
		{"magic deferring", listing(slabtitle.Rejected, 0, slabtitle.ReasonNoSetOverlap),
			withVersion(product(slabtitle.Matched, 7), magic), false, NoMatchUnmatched, false},
		{"magic mismatch", listing(slabtitle.Matched, 8, ""),
			withVersion(product(slabtitle.Matched, 7), magic), false, NoMatchMismatch, false},
		{"magic same product", listing(slabtitle.Matched, 7, ""),
			withVersion(product(slabtitle.Matched, 7), magic), true, "", false},
		{"pokemon ambiguous", listing(slabtitle.Ambiguous, 0, "", 7, 8),
			withVersion(product(slabtitle.Matched, 7), pokemon), true, "", true},
		{"pokemon deferring", listing(slabtitle.Rejected, 0, slabtitle.ReasonNoSetOverlap),
			withVersion(product(slabtitle.Matched, 7), pokemon), true, "", true},
	} {
		got, why, ok := Effective(tc.listing, tc.product)
		if ok != tc.ok || why != tc.why || (ok && (got.Printing == "Normal") != tc.fromProd) {
			t.Errorf("%s: got %+v, %q, %v; want ok %v %q", tc.name, got, why, ok, tc.ok, tc.why)
		}
	}
	if magic == "" || pokemon == "" {
		t.Fatalf("versions %q %q", magic, pokemon)
	}
	for _, version := range []string{"", "ebay-gundam-1", "ebay-", "garbage", "pokemon-3", "magic-12", magic,
		slabtitle.MarketplaceVersion("yugioh"), slabtitle.MarketplaceVersion("onepiece"), strings.ToUpper(pokemon)} {
		if slabtitle.MarketplaceProductDecides(version) {
			t.Errorf("a product verdict of %q supplies a listing's match", version)
		}
	}
	if !slabtitle.MarketplaceProductDecides(pokemon) {
		t.Errorf("a product verdict of %q supplies no listing's match", pokemon)
	}
}
