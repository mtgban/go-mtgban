package magic

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// One card and three sealed products: s1 has two ids, s2 has no identifiers
// at all, and s3 has a Cardmarket id and no TCGplayer one.
const sealedIDsFixture = `{"meta":{"date":"2026-12-15"},"data":{"AAA":{
"code":"AAA","name":"Set A","type":"expansion","releaseDate":"2020-01-01","baseSetSize":1,"totalSetSize":1,
"cards":[{"name":"One","uuid":"c1","setCode":"AAA","number":"1","rarity":"common","language":"English",
"finishes":["nonfoil"],"identifiers":{"tcgplayerProductId":"100"}}],
"sealedProduct":[
{"name":"Box One","uuid":"s1","setCode":"AAA","category":"booster_box","identifiers":{"tcgplayerProductId":"200","csiId":"9"}},
{"name":"Box Two","uuid":"s2","setCode":"AAA","category":"booster_box"},
{"name":"Box Three","uuid":"s3","setCode":"AAA","category":"booster_box","identifiers":{"mcmId":"5"}}
]}}}`

func openSealedIDs(t *testing.T, opts ...matcher.OpenOption) *matcher.Backend {
	t.Helper()
	b, err := matcher.Open(matcher.GameMagic, strings.NewReader(sealedIDsFixture), opts...)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func readSealedIDs(t *testing.T, file string) matcher.SealedIDs {
	t.Helper()
	ids, err := matcher.ReadSealedIDs(strings.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

// merged opens the fixture with the file's ids and answers the backend and
// what the merge reported.
func merged(t *testing.T, file string) (*matcher.Backend, matcher.SealedIDReport) {
	t.Helper()
	var report matcher.SealedIDReport
	b := openSealedIDs(t, matcher.WithSealedIDs(readSealedIDs(t, file), &report))
	return b, report
}

// setProduct is the entry a set lists for a sealed product.
func setProduct(t *testing.T, b *matcher.Backend, uuid string) matcher.SealedProduct {
	t.Helper()
	for _, product := range b.Sets["AAA"].SealedProduct {
		if product.UUID == uuid {
			return product
		}
	}
	t.Fatalf("set AAA lists no product %s", uuid)
	return matcher.SealedProduct{}
}

func TestSealedIDsFillAMissingID(t *testing.T) {
	b, report := merged(t, `{"s1":{"miniaturemarketId":"abc"}}`)
	if got := b.UUIDs["s1"].Identifiers["miniaturemarketId"]; got != "abc" {
		t.Errorf("uuid view holds %q, want abc", got)
	}
	if got := setProduct(t, b, "s1").Identifiers["miniaturemarketId"]; got != "abc" {
		t.Errorf("set view holds %q, want abc", got)
	}
	if want := (matcher.SealedIDReport{Filled: 1}); report != want {
		t.Errorf("report = %+v, want %+v", report, want)
	}
}

func TestSealedIDsKeepTheDatastoresID(t *testing.T) {
	b, report := merged(t, `{"s1":{"csiId":"10"}}`)
	if got := b.UUIDs["s1"].Identifiers["csiId"]; got != "9" {
		t.Errorf("csiId = %q, want the datastore's 9", got)
	}
	if want := (matcher.SealedIDReport{Conflicts: 1}); report != want {
		t.Errorf("report = %+v, want %+v", report, want)
	}

	_, report = merged(t, `{"s1":{"csiId":"9"}}`)
	if want := (matcher.SealedIDReport{Redundant: 1}); report != want {
		t.Errorf("report = %+v, want %+v", report, want)
	}
}

// A store id another product holds, in the datastore or by an earlier line of
// the file, is given to no second one.
func TestSealedIDsLeaveAnotherProductsIDAlone(t *testing.T) {
	b, report := merged(t, `{"s2":{"csiId":"9","scgId":"X"},"s3":{"scgId":"X"}}`)
	if got := b.UUIDs["s2"].Identifiers["csiId"]; got != "" {
		t.Errorf("s2 holds csiId %q, want none", got)
	}
	if got := b.UUIDs["s3"].Identifiers["scgId"]; got != "" {
		t.Errorf("s3 holds scgId %q, want none", got)
	}
	if want := (matcher.SealedIDReport{Filled: 1, Conflicts: 2}); report != want {
		t.Errorf("report = %+v, want %+v", report, want)
	}
}

func TestSealedIDsGiveAProductWithNoIdentifiersAMap(t *testing.T) {
	b, _ := merged(t, `{"s2":{"scgId":"X"}}`)
	if got := b.UUIDs["s2"].Identifiers["scgId"]; got != "X" {
		t.Errorf("uuid view holds %q, want X", got)
	}
	if got := setProduct(t, b, "s2").Identifiers["scgId"]; got != "X" {
		t.Errorf("set view holds %q, want X", got)
	}
	// The two views share one map from then on
	b.UUIDs["s2"].Identifiers["probe"] = "1"
	if got := setProduct(t, b, "s2").Identifiers["probe"]; got != "1" {
		t.Errorf("set view holds %q after a write through the uuid view, want 1", got)
	}
}

func TestSealedIDsFileAFilledTCGplayerID(t *testing.T) {
	b, _ := merged(t, `{"s3":{"tcgplayerProductId":"300"}}`)
	got, err := b.MatchID("300")
	if err != nil || got != "s3" {
		t.Errorf("MatchID(300) = %q, %v, want s3", got, err)
	}
}

func TestSealedIDsLeaveAClaimedTCGplayerIDAlone(t *testing.T) {
	b, report := merged(t, `{"s3":{"tcgplayerProductId":"100"}}`)
	if got := b.UUIDs["s3"].Identifiers["tcgplayerProductId"]; got != "" {
		t.Errorf("s3 holds tcgplayerProductId %q, want none", got)
	}
	got, err := b.MatchID("100")
	if err != nil || got != "c1_n" {
		t.Errorf("MatchID(100) = %q, %v, want c1_n", got, err)
	}
	if want := (matcher.SealedIDReport{Conflicts: 1}); report != want {
		t.Errorf("report = %+v, want %+v", report, want)
	}
}

func TestSealedIDsGiveASharedNewTCGplayerIDToTheLowerUUID(t *testing.T) {
	b, report := merged(t, `{"s3":{"tcgplayerProductId":"400"},"s2":{"tcgplayerProductId":"400"}}`)
	got, err := b.MatchID("400")
	if err != nil || got != "s2" {
		t.Errorf("MatchID(400) = %q, %v, want s2", got, err)
	}
	if got := b.UUIDs["s3"].Identifiers["tcgplayerProductId"]; got != "" {
		t.Errorf("s3 holds tcgplayerProductId %q, want none", got)
	}
	if want := (matcher.SealedIDReport{Filled: 1, Conflicts: 1}); report != want {
		t.Errorf("report = %+v, want %+v", report, want)
	}
}

func TestSealedIDsSkipUnknownUUIDs(t *testing.T) {
	plain := openSealedIDs(t)
	b, report := merged(t, `{"c1_n":{"csiId":"1"},"nope":{"csiId":"2"}}`)
	if got := b.UUIDs["c1_n"].Identifiers["csiId"]; got != "" {
		t.Errorf("card c1 holds csiId %q, want none", got)
	}
	if !bytes.Equal(snapshot(t, b), snapshot(t, plain)) {
		t.Error("the backend changed")
	}
	if want := (matcher.SealedIDReport{Unknown: 2}); report != want {
		t.Errorf("report = %+v, want %+v", report, want)
	}
}

// snapshot writes out what the merge could touch.
func snapshot(t *testing.T, b *matcher.Backend) []byte {
	t.Helper()
	out, err := json.Marshal([]any{b.UUIDs, b.Sets})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSealedIDsEmptyFileChangesNothing(t *testing.T) {
	plain := snapshot(t, openSealedIDs(t))
	empty, report := merged(t, `{}`)
	if !bytes.Equal(snapshot(t, empty), plain) {
		t.Error("an empty file changed the backend")
	}
	if report != (matcher.SealedIDReport{}) {
		t.Errorf("report = %+v, want zero", report)
	}
}

func TestOpenWithNilSealedIDsIsANoOp(t *testing.T) {
	a := snapshot(t, openSealedIDs(t))
	b := snapshot(t, openSealedIDs(t, matcher.WithSealedIDs(nil, nil)))
	if !bytes.Equal(a, b) {
		t.Error("a nil set of ids changed the backend")
	}
}

func TestReadSealedIDsRefusesMalformedFiles(t *testing.T) {
	for _, file := range []string{
		`not json`,
		`[]`,
		`{"s1":"x"}`,
		`{"":{"csiId":"1"}}`,
		`{"s1":{"":"1"}}`,
		`{"s1":{"csiId":""}}`,
		`{"s1":{"csiId":"1"}} {}`,
	} {
		_, err := matcher.ReadSealedIDs(strings.NewReader(file))
		if err == nil {
			t.Errorf("%s: no error", file)
		}
	}
}

func TestReadSealedIDsLeavesOutTheIgnoredSection(t *testing.T) {
	ids, err := matcher.ReadSealedIDs(strings.NewReader(`{"s1":{"csiId":"1"},"ignored":{"mcmId":{"7":"Playmat"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids["s1"]["csiId"] != "1" {
		t.Errorf("ids = %v, want s1 csiId 1 alone", ids)
	}
}

func TestReadSealedIDsAcceptsTrailingWhitespace(t *testing.T) {
	ids, err := matcher.ReadSealedIDs(strings.NewReader("{\"s1\":{\"csiId\":\"1\"}}\n  \n"))
	if err != nil {
		t.Fatal(err)
	}
	if ids["s1"]["csiId"] != "1" {
		t.Errorf("ids = %v, want s1 csiId 1", ids)
	}
}

func TestSealedProductWithNoIdentifiersKeepsItsMTGJSONID(t *testing.T) {
	b := openSealedIDs(t)
	if got := setProduct(t, b, "s2").Identifiers["mtgjsonId"]; got != "s2" {
		t.Errorf("set view holds mtgjsonId %q, want s2", got)
	}
	if got := b.UUIDs["s2"].Identifiers["mtgjsonId"]; got != "s2" {
		t.Errorf("uuid view holds mtgjsonId %q, want s2", got)
	}
}
