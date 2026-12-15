package magic

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/datastore"
)

// The loader reads the file a set at a time; these hold it to what decoding
// the whole document in one call answers.

const loadSetA = `{"code":"AAA","name":"Set A","cards":[{"name":"One","uuid":"u1","identifiers":{"scryfallId":"s1"}}]}`
const loadSetB = `{"code":"BBB","name":"Set B","tokens":[{"name":"Two","uuid":"u2"}]}`

// written answers a decoded value written back out, which is how two decodes
// are compared here: every field is written, a nil apart from an empty
// value, and a map with its keys in order.
func written(t *testing.T, value any) []byte {
	t.Helper()
	out, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDecodingASetAtATimeAnswersWhatOneDecodeDoes(t *testing.T) {
	documents := map[string]string{
		"meta first":           `{"meta":{"date":"2026-12-02","version":"5"},"data":{"AAA":` + loadSetA + `,"BBB":` + loadSetB + `}}`,
		"data first":           `{"data":{"AAA":` + loadSetA + `},"meta":{"date":"2026-12-02"}}`,
		"keys in another case": `{"Meta":{"date":"2026-12-02"},"DATA":{"AAA":` + loadSetA + `}}`,
		"a key it does not know, before and after": `{"extra":[1,{"a":"}"}],"data":{"AAA":` + loadSetA + `},"more":"x"}`,
		"a set that is null":                       `{"data":{"AAA":null,"BBB":` + loadSetB + `}}`,
		"a set given twice":                        `{"data":{"AAA":` + loadSetB + `,"AAA":` + loadSetA + `}}`,
		"data given twice":                         `{"data":{"AAA":` + loadSetA + `},"data":{"BBB":` + loadSetB + `}}`,
		"data null":                                `{"meta":{"date":"2026-12-02"},"data":null}`,
		"data null after data":                     `{"data":{"AAA":` + loadSetA + `},"data":null}`,
		"data empty":                               `{"data":{}}`,
		"no data":                                  `{"meta":{"date":"2026-12-02"}}`,
		"an empty object":                          `{}`,
		"null":                                     `null`,
		"something after the document":             `{"data":{"AAA":` + loadSetA + `}} trailing`,
		"space around everything":                  " {\n \"data\" : {\n \"AAA\" : " + loadSetA + "\n }\n }\n",
	}
	for name, document := range documents {
		var want AllPrintings
		err := json.NewDecoder(strings.NewReader(document)).Decode(&want)
		if err != nil {
			t.Fatalf("%s: one decode refuses the document: %v", name, err)
		}
		got, err := decodeAllPrintings(strings.NewReader(document))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !bytes.Equal(written(t, *got), written(t, want)) {
			t.Errorf("%s: got %+v, want %+v", name, *got, want)
		}
	}
}

func TestADocumentOneDecodeRefusesIsRefused(t *testing.T) {
	documents := map[string]string{
		"cut short inside a set":   `{"data":{"AAA":{"code":"AAA","cards":[{"name":"On`,
		"cut short after a set":    `{"data":{"AAA":` + loadSetA,
		"cut short after data":     `{"data":{"AAA":` + loadSetA + `}`,
		"an array":                 `[{"data":{}}]`,
		"data that is an array":    `{"data":[` + loadSetA + `]}`,
		"data that is a string":    `{"data":"AAA"}`,
		"a set that is an array":   `{"data":{"AAA":[]}}`,
		"a field of another type":  `{"data":{"AAA":{"code":7}}}`,
		"a meta of another type":   `{"meta":"today","data":{"AAA":` + loadSetA + `}}`,
		"not JSON":                 `<html>`,
		"nothing":                  ``,
		"a bad value past the set": `{"data":{"AAA":` + loadSetA + `,"BBB":}}`,
		"a key that is a number":   `{"data":{"AAA":` + loadSetA + `,7:` + loadSetB + `}}`,
		"a key that is an object":  `{{"data":1}:{}}`,
		"a comma and no key":       `{"data":{"AAA":` + loadSetA + `,}}`,
	}
	for name, document := range documents {
		var whole AllPrintings
		if json.NewDecoder(strings.NewReader(document)).Decode(&whole) == nil {
			t.Fatalf("%s: one decode accepts the document", name)
		}
		_, err := decodeAllPrintings(strings.NewReader(document))
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestLoadRefusesAFileWithNoSets(t *testing.T) {
	for _, document := range []string{`{}`, `null`, `{"data":{}}`, `{"data":null}`, `{"meta":{"date":"2026-12-02"}}`} {
		_, err := Load(strings.NewReader(document))
		if err == nil || err.Error() != "empty AllPrintings file" {
			t.Errorf("%s: %v, want the empty file error", document, err)
		}
	}
}

// TestTheRealDatastoreDecodesTheSameASetAtATime holds the two decodes to one
// answer over the whole published file. Only one decode is held at a time:
// of the first, a hash of each set written back out is all that is kept.
func TestTheRealDatastoreDecodesTheSameASetAtATime(t *testing.T) {
	path := os.Getenv("ALLPRINTINGS5_PATH")
	if path == "" {
		t.Skip("Need ALLPRINTINGS5_PATH set to run this test")
	}
	decode := func(read func(io.Reader) (*AllPrintings, error)) *AllPrintings {
		reader, err := datastore.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Close()
		payload, err := read(reader)
		if err != nil {
			t.Fatal(err)
		}
		return payload
	}
	whole := decode(func(r io.Reader) (*AllPrintings, error) {
		var payload AllPrintings
		return &payload, json.NewDecoder(r).Decode(&payload)
	})
	wantMeta := whole.Meta
	want := make(map[string][sha256.Size]byte, len(whole.Data))
	for code, set := range whole.Data {
		want[code] = sha256.Sum256(written(t, set))
		delete(whole.Data, code)
	}

	got := decode(decodeAllPrintings)
	if len(got.Data) != len(want) || got.Meta != wantMeta {
		t.Fatalf("got %d sets and meta %+v, want %d and %+v", len(got.Data), got.Meta, len(want), wantMeta)
	}
	for code, set := range got.Data {
		hash, found := want[code]
		if !found || sha256.Sum256(written(t, set)) != hash {
			t.Errorf("set %s differs", code)
		}
	}
}
