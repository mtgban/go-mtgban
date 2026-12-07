package datastore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
		path := filepath.Join(t.TempDir(), "gundam.json")
		err := os.WriteFile(path, []byte(document), 0o600)
		if err != nil {
			t.Fatal(err)
		}
		b, date, err := ReadDated(matcher.GameGundam, path)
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
