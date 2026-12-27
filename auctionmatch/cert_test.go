package auctionmatch

import (
	"cmp"
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// sameVerdict reports whether two verdicts say the same, field by field (a
// nil list of candidates is not an empty one).
func sameVerdict(a, b slabtitle.Verdict) bool { return fmt.Sprintf("%#v", a) == fmt.Sprintf("%#v", b) }

// The certificate's card in the tests of applyCert.
var holoSeven = certCard{ProductID: 7, Printing: "Holofoil", CardID: "card-7"}

// Every row of the rule: what a title's verdict becomes beside a
// certificate's card, and whether the two disagree.
func TestApplyCertFollowsTheRule(t *testing.T) {
	slab := slabtitle.Verdict{Grader: "PSA", Grade: 10, GradeLabel: "gemMint"}
	with := func(v slabtitle.Verdict) slabtitle.Verdict {
		v.Grader, v.Grade, v.GradeLabel = slab.Grader, slab.Grade, slab.GradeLabel
		return v
	}
	matched := with(slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 7, Printing: "Holofoil", CardID: "t-7",
		Method: "number_name_set", Score: 1})
	byCert := with(slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 7, Printing: "Holofoil", CardID: "card-7",
		Method: MethodCert, Score: 1})
	otherProduct := matched
	otherProduct.ProductID = 8
	otherPrinting := matched
	otherPrinting.Printing = "Reverse Holofoil"
	unmatched := with(slabtitle.Verdict{Status: slabtitle.Unmatched, Reason: slabtitle.ReasonNoCard})
	ambiguousNone := with(slabtitle.Verdict{Status: slabtitle.Ambiguous, Reason: slabtitle.ReasonPrinting})
	among := with(slabtitle.Verdict{Status: slabtitle.Ambiguous, Reason: slabtitle.ReasonSeveralCards,
		Candidates: []int64{5, 7}, Score: 1})
	notAmong := with(slabtitle.Verdict{Status: slabtitle.Ambiguous, Reason: slabtitle.ReasonSeveralCards,
		Candidates: []int64{5, 6}, Score: 1})
	rejected := with(slabtitle.Verdict{Status: slabtitle.Rejected, Reason: slabtitle.ReasonVariant})
	for _, tt := range []struct {
		name      string
		title     slabtitle.Verdict
		card      certCard
		found     bool
		want      slabtitle.Verdict
		disagrees bool
	}{
		{"matched, no certificate known", matched, certCard{}, false, matched, false},
		{"unmatched, no certificate known", unmatched, certCard{}, false, unmatched, false},
		{"ambiguous, no certificate known", among, certCard{}, false, among, false},
		{"rejected, no certificate known", rejected, certCard{}, false, rejected, false},
		{"matched, same product and printing", matched, holoSeven, true, matched, false},
		{"matched, another product", otherProduct, holoSeven, true, otherProduct, true},
		{"matched, another printing", otherPrinting, holoSeven, true, otherPrinting, true},
		{"unmatched, no candidates", unmatched, holoSeven, true, byCert, false},
		{"ambiguous, no candidates", ambiguousNone, holoSeven, true, byCert, false},
		{"ambiguous, the certificate's product among the candidates", among, holoSeven, true, byCert, false},
		{"ambiguous, the certificate's product not among the candidates", notAmong, holoSeven, true, notAmong, true},
		{"rejected, a certificate known", rejected, holoSeven, true, rejected, false},
	} {
		got, disagrees := applyCert(tt.title, tt.card, tt.found)
		if !sameVerdict(got, tt.want) || disagrees != tt.disagrees {
			t.Errorf("%s:\n got %+v, disagrees %v\nwant %+v, disagrees %v", tt.name, got, disagrees, tt.want, tt.disagrees)
		}
	}
}

// A certificate whose card names no printing is compared on the product
// alone, and places a row with the title's printing.
func TestACertificateWithoutAPrintingIsComparedOnTheProduct(t *testing.T) {
	bare := certCard{ProductID: 7}
	title := slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 7, Printing: "Holofoil", Method: "name_set"}
	got, disagrees := applyCert(title, bare, true)
	if disagrees || !sameVerdict(got, title) {
		t.Errorf("got %+v, disagrees %v; want the title unchanged and no disagreement", got, disagrees)
	}
	title.ProductID = 8
	_, disagrees = applyCert(title, bare, true)
	if !disagrees {
		t.Error("another product with no printing on the certificate is no disagreement")
	}
	printings := slabtitle.Verdict{Status: slabtitle.Ambiguous, Printing: "Holofoil", Candidates: []int64{7}}
	got, _ = applyCert(printings, bare, true)
	if got.Status != slabtitle.Matched || got.Printing != "Holofoil" || got.Method != MethodCert {
		t.Errorf("got %+v, want matched by the certificate with the title's printing", got)
	}
}

// A certificate is named by its grader as the house wrote it, upper-cased
// and trimmed, and its number trimmed; one without either names nothing.
func TestACertificateIsKeyedByGraderAndNumber(t *testing.T) {
	key, ok := keyOfCert(" psa ", " 0123 ")
	if !ok || key != (certKey{Grader: "PSA", Cert: "0123"}) {
		t.Errorf("key %+v %v, want PSA 0123", key, ok)
	}
	// Only spaces are trimmed, as PostgreSQL's trim() does.
	key, ok = keyOfCert("PSA\t", "12\n")
	if !ok || key != (certKey{Grader: "PSA\t", Cert: "12\n"}) {
		t.Errorf("key %+v %v, want the tab and newline kept", key, ok)
	}
	for _, tt := range [][2]string{{"", "123"}, {"PSA", ""}, {" ", " "}} {
		_, ok := keyOfCert(tt[0], tt[1])
		if ok {
			t.Errorf("%q %q names a certificate", tt[0], tt[1])
		}
	}
}

// A card read from the verdict of one row only is not that row's own
// certificate's card: a row is never placed by its own earlier verdict.
func TestARowIsNotPlacedByItsOwnVerdict(t *testing.T) {
	key := certKey{Grader: "PSA", Cert: "1"}
	alone := holoSeven
	alone.only = rowRef{kind: kindSale, source: "fanatics", id: "S1"}
	book := certBook{key: alone}
	row := func(kind, id, grader, cert string) certRow {
		return certRow{Row: slabtitle.Row{Kind: kind, Source: "fanatics", ID: id, Grader: grader}, Cert: cert}
	}
	if _, found := book.cardOf(row(kindSale, "S1", "PSA", "1")); found {
		t.Error("a row found its own verdict as its certificate's card")
	}
	for _, other := range []certRow{row(kindSale, "S2", "psa", "1"), row(kindLot, "S1", "PSA", " 1 ")} {
		card, found := book.cardOf(other)
		if !found || card.ProductID != 7 {
			t.Errorf("%+v: card %+v %v, want product 7", other, card, found)
		}
	}
	if _, found := book.cardOf(row(kindSale, "S2", "CGC", "1")); found {
		t.Error("a certificate was found under another grader")
	}
	if _, found := certBook(nil).cardOf(row(kindSale, "S2", "PSA", "1")); found {
		t.Error("an empty book found a card")
	}
}

// The pass counts each disagreement and keeps the first rows of them for
// the log; a row placed by its certificate is no disagreement.
func TestThePassCountsTheDisagreements(t *testing.T) {
	book := certBook{{Grader: "PSA", Cert: "1"}: holoSeven}
	tally := &certTally{book: book}
	match := tally.match(func(row slabtitle.Row) slabtitle.Verdict {
		if row.ID == "placed" {
			return slabtitle.Verdict{Status: slabtitle.Unmatched}
		}
		return slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 9, Printing: "Normal"}
	})
	row := func(id, cert string) certRow {
		return certRow{Row: slabtitle.Row{Kind: kindSale, Source: "alt", ID: id, Grader: "PSA"}, Cert: cert}
	}
	for i := range certSamples + 5 {
		match(row(fmt.Sprint("D", i), "1"))
	}
	placed := match(row("placed", "1"))
	match(row("none", "2"))
	if placed.Method != MethodCert {
		t.Errorf("placed %+v, want matched by the certificate", placed)
	}
	if tally.disagrees != certSamples+5 || len(tally.samples) != certSamples {
		t.Errorf("%d disagreements, %d kept; want %d and %d", tally.disagrees, len(tally.samples), certSamples+5,
			certSamples)
	}
	if want := "    alt D0: title 9, certificate 7"; tally.samples[0] != want {
		t.Errorf("first kept %q, want %q", tally.samples[0], want)
	}
	other := &certTally{book: book}
	unplaced := other.match(func(slabtitle.Row) slabtitle.Verdict {
		return slabtitle.Verdict{Status: slabtitle.Ambiguous, Candidates: []int64{5, 6}}
	})
	unplaced(row("A", "1"))
	if want := []string{"    alt A: title among [5 6], certificate 7"}; !slices.Equal(other.samples, want) {
		t.Errorf("kept %q, want %q", other.samples, want)
	}
}

// certRecorder answers loadCerts's statements with the rows given and logs
// which it was sent.
type certRecorder struct {
	// present is whether the grader tables exist; missing names those the
	// probe answers absent when they do not (all three where it is empty), and
	// denied those the role may not read.
	present                   bool
	missing, denied           string
	at                        time.Time // the probe's clock; zero reads as an hour after the pending rows' read
	probeErr                  error
	cards                     [][]driver.Value // certCardsQuery's rows
	reused                    [][]driver.Value // reusedCardsQuery's rows
	queries                   []string
	gameArgs                  []any
	failOnCards, failOnReused bool
}

func (c *certRecorder) answer(query string, args []driver.NamedValue) (driver.Rows, error) {
	switch query {
	case graderTablesQuery:
		c.queries = append(c.queries, "graders")
		if c.probeErr != nil {
			return nil, c.probeErr
		}
		at := c.at
		if at.IsZero() {
			at = pendingReadTime.Add(time.Hour)
		}
		missing := ""
		if !c.present {
			missing = cmp.Or(c.missing, "gradercertmodel, gradercardmodel, gradercardmatchmodel")
		}
		return &recRows{cols: []string{"missing", "denied", "read_at"},
			rows: [][]driver.Value{{missing, c.denied, at}}}, nil
	case certCardsQuery:
		c.queries = append(c.queries, "cards")
		c.gameArgs = append(c.gameArgs, args[0].Value, args[1].Value)
		if c.failOnCards {
			return nil, errors.New("relation does not exist")
		}
		return &recRows{cols: []string{"grader", "cert", "product", "printing", "card_id"}, rows: c.cards}, nil
	case reusedCardsQuery:
		c.queries = append(c.queries, "reused")
		c.gameArgs = append(c.gameArgs, args[0].Value)
		if c.failOnReused {
			return nil, errors.New("permission denied")
		}
		return &recRows{cols: []string{"grader", "cert", "product", "printing", "card_id", "rows", "kind", "source",
			"item_id"}, rows: c.reused}, nil
	}
	return nil, fmt.Errorf("unknown query %q", query)
}

// The grader tables absent, loadCerts sends the probe alone and knows no
// certificate.
func TestWithoutTheGraderTablesOnlyTheProbeIsSent(t *testing.T) {
	db, rec := openRecorder(t, 1)
	rec.certs = &certRecorder{}
	read, err := loadCerts(context.Background(), db, "Pokemon", "graders-pokemon")
	if err != nil {
		t.Fatal(err)
	}
	if read.present || len(read.book) != 0 {
		t.Errorf("present %v, book %v; want neither", read.present, read.book)
	}
	if want := []string{"graders"}; !slices.Equal(rec.certs.queries, want) {
		t.Errorf("sent %v, want %v", rec.certs.queries, want)
	}
	if want := "the database has no gradercertmodel, gradercardmodel, gradercardmatchmodel"; read.why != want {
		t.Errorf("why %q, want %q", read.why, want)
	}
}

// The grader tables there but the role allowed no SELECT on one of them
// (SQLSTATE 42501 had the run read it), loadCerts sends the probe alone,
// knows no certificate and says why; so too with one table missing and
// another unreadable.
func TestWithoutReadAccessOnlyTheProbeIsSent(t *testing.T) {
	for _, tt := range []struct {
		certs certRecorder
		why   string
	}{
		{certRecorder{present: true, denied: "gradercardmodel"}, "the database role may not read gradercardmodel"},
		{certRecorder{missing: "gradercertmodel", denied: "gradercardmodel, gradercardmatchmodel"},
			"the database has no gradercertmodel; the database role may not read gradercardmodel, " +
				"gradercardmatchmodel"},
	} {
		db, rec := openRecorder(t, 1)
		rec.certs = &tt.certs
		read, err := loadCerts(context.Background(), db, "Pokemon", "graders-pokemon")
		if err != nil {
			t.Fatal(err)
		}
		if read.present || len(read.book) != 0 || read.why != tt.why {
			t.Errorf("present %v, book %v, why %q; want neither and %q", read.present, read.book, read.why, tt.why)
		}
		if want := []string{"graders"}; !slices.Equal(rec.certs.queries, want) {
			t.Errorf("sent %v, want %v", rec.certs.queries, want)
		}
	}
}

// With the tables, the grader's own placing of a certificate comes first;
// another row's placing is read for the certificates the graders do not
// place, and only for the game.
func TestTheGradersCardComesBeforeAnotherRowsVerdict(t *testing.T) {
	db, rec := openRecorder(t, 1)
	rec.certs = &certRecorder{
		present: true,
		cards: [][]driver.Value{
			{"PSA", "1", int64(7), "Holofoil", "card-7"},
		},
		reused: [][]driver.Value{
			{"PSA", "1", int64(9), "Normal", "card-9", int64(2), "lot", "alt", "L1"},
			{"PSA", "3", int64(9), "Normal", "card-9", int64(2), "lot", "alt", "L1"},
			{"CGC", "4", int64(5), "", "", int64(1), "sale", "fanatics", "S4"},
		},
	}
	rec.certs.at = pendingReadTime.Add(-time.Minute)
	read, err := loadCerts(context.Background(), db, "Pokemon", "graders-pokemon")
	if err != nil {
		t.Fatal(err)
	}
	if !read.present || !read.readAt.Equal(rec.certs.at) {
		t.Errorf("present %v at %v; want the tables found at %v", read.present, read.readAt, rec.certs.at)
	}
	book := read.book
	want := certBook{
		{Grader: "PSA", Cert: "1"}: holoSeven,
		{Grader: "PSA", Cert: "3"}: {ProductID: 9, Printing: "Normal", CardID: "card-9"},
		{Grader: "CGC", Cert: "4"}: {ProductID: 5, only: rowRef{kind: "sale", source: "fanatics", id: "S4"}},
	}
	if !maps.Equal(book, want) {
		t.Errorf("book\n%+v\nwant\n%+v", book, want)
	}
	if want := []string{"graders", "cards", "reused"}; !slices.Equal(rec.certs.queries, want) {
		t.Errorf("sent %v, want %v", rec.certs.queries, want)
	}
	if want := []any{"Pokemon", "graders-pokemon", "Pokemon"}; !slices.Equal(rec.certs.gameArgs, want) {
		t.Errorf("games %v, want %v", rec.certs.gameArgs, want)
	}
}

func TestAFailedCertificateReadIsAnError(t *testing.T) {
	for name, tt := range map[string]struct {
		certs *certRecorder
		want  string
	}{
		"probe":  {&certRecorder{probeErr: errors.New("connection refused")}, "looking for the certificate tables"},
		"cards":  {&certRecorder{present: true, failOnCards: true}, "reading the graders' certificates"},
		"reused": {&certRecorder{present: true, failOnReused: true}, "reading the certificates other rows placed"},
	} {
		db, rec := openRecorder(t, 1)
		rec.certs = tt.certs
		_, err := loadCerts(context.Background(), db, "Pokemon", "graders-pokemon")
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err %v, want one saying %q", name, err, tt.want)
		}
	}
}

// The statements read what the rule says, and the pending clause asks only
// the grader tables.
func TestTheCertificateStatementsNameTheirColumns(t *testing.T) {
	for _, want := range []string{
		"FILTER (WHERE to_regclass(t) IS NULL)",
		"FILTER (WHERE NOT has_table_privilege(to_regclass(t), 'SELECT'))",
		"statement_timestamp()",
		"unnest(ARRAY['gradercertmodel', 'gradercardmodel', 'gradercardmatchmodel']) WITH ORDINALITY AS g(t, n)",
	} {
		if !strings.Contains(graderTablesQuery, want) {
			t.Errorf("graderTablesQuery lacks %q", want)
		}
	}
	for _, want := range []string{
		"c.status = 'found'", "v.status = 'matched'", "v.kind = 'card'", "v.source = c.grader",
		"v.item_id = c.card_ref", "game = $1",
		// On the stored key, which the graders job writes lower-cased and trimmed.
		"JOIN gradercertmodel c ON c.grader = lower(h.grader) AND c.cert = h.cert",
	} {
		if !strings.Contains(certCardsQuery, want) {
			t.Errorf("certCardsQuery lacks %q", want)
		}
	}
	if strings.Contains(certCardsQuery, "trim(c.") || strings.Contains(certCardsQuery, "upper(trim(c.") {
		t.Error("certCardsQuery reads the stored key through a function, which no index serves")
	}
	for _, want := range []string{
		"m.status = 'matched'", "m.method IS DISTINCT FROM 'cert'", "s.removed_at IS NULL", "s.game = $1",
		"l.game = $1", "HAVING count(DISTINCT product) = 1 AND count(DISTINCT printing) = 1",
	} {
		if !strings.Contains(reusedCardsQuery, want) {
			t.Errorf("reusedCardsQuery lacks %q", want)
		}
	}
	if strings.Contains(reusedCardsQuery, "gradercertmodel") || strings.Contains(reusedCardsQuery, "gradercardmatch") {
		t.Error("the reuse of another row's verdict reads the grader tables")
	}
	for kind, alias := range map[string]string{kindSale: "s", kindLot: "l"} {
		plain, err := pendingQuery(kind, false)
		if err != nil {
			t.Fatal(err)
		}
		withCerts, err := pendingQuery(kind, true)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(plain, "gradercertmodel") || strings.Contains(plain, "gradercardmatchmodel") {
			t.Errorf("%s: the plain pending query reads the grader tables", kind)
		}
		for _, want := range []string{
			"coalesce(" + alias + ".cert, ''), statement_timestamp()",
			"FROM gradercertmodel c",
			"LEFT JOIN gradercardmatchmodel v ON v.kind = 'card' AND v.source = c.grader AND v.item_id = c.card_ref",
			"WHERE c.grader = lower(trim(" + alias + ".grader)) AND c.cert = trim(" + alias + ".cert)",
			"c.looked_up_at > m.matched_at OR v.matched_at > m.matched_at",
			// Only a verdict the save may replace: the run's own version, a
			// datastore no more than a day newer.
			"OR (substring(m.matcher_version from '" + familyPattern + "') = $5\n" +
				"           AND substring(m.matcher_version from '" + countPattern + "')::numeric = $8\n" +
				"           AND m.datastore_date <= $7::date + 1\n" +
				"           AND trim(" + alias + ".grader) <> ''",
		} {
			if !strings.Contains(withCerts, want) {
				t.Errorf("%s: the pending query with certificates lacks %q", kind, want)
			}
		}
		if strings.Contains(withCerts, "trim(c.") || strings.Contains(withCerts, "upper(trim(c.") {
			t.Errorf("%s: the pending clause reads the stored key through a function, which no index serves", kind)
		}
		if !strings.Contains(plain, "coalesce("+alias+".cert, ''), statement_timestamp()") {
			t.Errorf("%s: the plain pending query does not read the certificate", kind)
		}
	}
}

// A certificate whose grader's record is a card of another game places
// nothing: a Pokemon lot stating a PSA certificate whose record is a Magic
// card, its verdict matched by the Magic run, is left to its title. The card
// must be of the run's game ($1) and its verdict of the run's graders' family
// ($2), as a card whose game changes keeps the old game's verdict.
func TestACertificateOfAnotherGamesCardPlacesNothing(t *testing.T) {
	for _, want := range []string{
		"JOIN gradercardmodel g ON g.grader = c.grader AND g.card_ref = c.card_ref AND g.game = $1",
		"substring(v.matcher_version from '^(.*)-[0-9]+$') = $2",
	} {
		if !strings.Contains(certCardsQuery, want) {
			t.Errorf("certCardsQuery lacks %q", want)
		}
	}
	if GraderFamily(matcher.GamePokemon) != "graders-pokemon" {
		t.Errorf("GraderFamily(pokemon) = %q", GraderFamily(matcher.GamePokemon))
	}
	db, rec := openRecorder(t, 1)
	rec.certs.present = true
	_, err := Run(context.Background(), db, matcher.GamePokemon, stubMatcher{}, day, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []any{"Pokemon", "graders-pokemon", "Pokemon"}; !slices.Equal(rec.certs.gameArgs, want) {
		t.Errorf("certificates read with %v, want %v", rec.certs.gameArgs, want)
	}
}

// A card verdict made before the card last changed is stale and places
// nothing: until gradermatch matches the card again its certificate is left
// to the title.
func TestAStaleCardVerdictPlacesNothing(t *testing.T) {
	if !strings.Contains(certCardsQuery, "v.matched_at >= g.changed_at") {
		t.Error("certCardsQuery takes a card verdict made before the card changed")
	}
}
