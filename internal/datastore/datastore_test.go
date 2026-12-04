package datastore

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/gundam"
)

// gundamData is the data value of a one-card Gundam datastore.
const gundamData = `{
	"game": "gundam",
	"sets": {"GD01-b": {"name": "Edition Beta", "releaseDate": "2025-02-06"}},
	"cards": [
		{"color": "Blue", "colors": ["Blue"], "externalLinks": {"tcgPlayerId": 616528}, "finish": "Holofoil", "id": "st01-001_616528_holofoil", "image": "x", "name": "Gundam", "number": "ST01-001", "rarity": "Legend Rare", "setCode": "GD01-b", "type": "Unit"}
	]
}`

func TestReadDatedAnswersTheBackendAndMetaDate(t *testing.T) {
	for _, document := range []string{
		`{"meta":{"date":"2026-12-03","version":"1"},"data":` + gundamData + `}`,
		"{\n  \"meta\" : {\"version\": \"1\", \"date\": \"2026-12-03\"},\n  \"data\": " + gundamData + "\n}\n",
	} {
		b, date, err := readDated(matcher.GameGundam, iotest.OneByteReader(strings.NewReader(document)))
		if err != nil {
			t.Fatal(err)
		}
		if !date.Equal(time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)) {
			t.Errorf("date %v, want 2026-12-03", date)
		}
		_, err = b.GetUUID("st01-001_616528_holofoil")
		if err != nil {
			t.Errorf("the backend lacks the datastore's card: %v", err)
		}
	}
}

// The reader metaDate hands on yields the document whole: the rebuilt head,
// what the decoder buffered and the rest, for a document past any buffer.
func TestMetaDateHandsOnTheWholeDocument(t *testing.T) {
	document := `{"meta":{"date":"2026-12-03"},"data":{"padding":"` + strings.Repeat("x", 1<<20) + `"}}`
	for name, r := range map[string]io.Reader{
		"whole":    strings.NewReader(document),
		"one byte": iotest.OneByteReader(strings.NewReader(document)),
	} {
		_, rest, err := metaDate(r)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, err := io.ReadAll(rest)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var compact bytes.Buffer
		err = json.Compact(&compact, got)
		if err != nil {
			t.Fatalf("%s: the document handed on is not JSON: %v", name, err)
		}
		if compact.String() != document {
			t.Errorf("%s: the document handed on differs from the one read (%d bytes, want %d)", name, compact.Len(), len(document))
		}
	}
}

func TestMetaDateRefusesWhatHasNoDateBeforeItsData(t *testing.T) {
	for _, tt := range []struct{ document, want string }{
		{`{"data":` + gundamData + `,"meta":{"date":"2026-12-03"}}`, "not meta"},
		{`{"meta":{"version":"1"},"data":{}}`, "no meta.date"},
		{`{"meta":{"date":""},"data":{}}`, "no meta.date"},
		{`{"meta":{"date":"12/03/2026"},"data":{}}`, `meta.date "12/03/2026" is not a date of the form YYYY-MM-DD`},
		{`{"meta":{"date":"2026-12-3"},"data":{}}`, `meta.date "2026-12-3" is not a date of the form YYYY-MM-DD`},
		{`{"meta":{"date":"2026-12-03T00:00:00Z"},"data":{}}`, "is not a date of the form YYYY-MM-DD"},
		{`{"meta":{"date":20261203},"data":{}}`, "meta.date 20261203 is not a string"},
		{`{"meta":{"Date":"2026-12-03"},"data":{}}`, `meta has "Date", and the key must be date, in lower case`},
		{`{"Meta":{"date":"2026-12-03"},"data":{}}`, `the envelope opens with "Meta": the key must be meta, in lower case`},
		{byteOrderMark + `{"meta":{"date":"2026-12-03"},"data":{}}`, "starts with a byte order mark"},
		{`{"meta":"2026-12-03","data":{}}`, "meta"},
		{`["meta"]`, "not a meta/data envelope"},
		{``, "EOF"},
	} {
		_, _, err := metaDate(strings.NewReader(tt.document))
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%.40q: err %v, want one saying %q", tt.document, err, tt.want)
		}
	}
}

func TestReadDatedNamesThePathOfADatastoreWithoutADate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gundam.json")
	err := os.WriteFile(path, []byte(`{"data":`+gundamData+`}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = ReadDated(matcher.GameGundam, path)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("err %v, want one naming %s", err, path)
	}
}

func TestReadDatedNamesThePathItCannotOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "gundam.json")
	_, _, err := ReadDated(matcher.GameGundam, path)
	if err == nil || !strings.Contains(err.Error(), path) || strings.HasPrefix(err.Error(), path+": ") {
		t.Errorf("err %v, want the open error naming %s with no path put before it", err, path)
	}
}
