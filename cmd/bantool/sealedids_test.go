package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/ulikunitz/xz"

	"github.com/mtgban/go-mtgban/matcher"
)

const sealedIDsEnv = "MAGIC_SEALED_IDS_PATH"

const sealedIDsJSON = `{"s1":{"csiId":"1"}}`

func writeSealedIDs(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	err := os.WriteFile(path, data, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSealedIDsOptionsOnlyForMagic(t *testing.T) {
	t.Setenv(sealedIDsEnv, writeSealedIDs(t, "ids.json", []byte(sealedIDsJSON)))
	opts, report, err := sealedIDsOptions(matcher.GameLorcana)
	if err != nil {
		t.Fatal(err)
	}
	if opts != nil || report != nil {
		t.Errorf("got %d options and report %v for lorcana, want none", len(opts), report)
	}
}

func TestSealedIDsOptionsUnsetIsNoMerge(t *testing.T) {
	t.Setenv(sealedIDsEnv, "")
	opts, report, err := sealedIDsOptions(matcher.GameMagic)
	if err != nil {
		t.Fatal(err)
	}
	if opts != nil || report != nil {
		t.Errorf("got %d options and report %v when unset, want none", len(opts), report)
	}
}

func TestSealedIDsOptionsReadsTheFile(t *testing.T) {
	t.Setenv(sealedIDsEnv, writeSealedIDs(t, "ids.json", []byte(sealedIDsJSON)))
	opts, report, err := sealedIDsOptions(matcher.GameMagic)
	if err != nil {
		t.Fatal(err)
	}
	if len(opts) != 1 || report == nil {
		t.Errorf("got %d options and report %v, want one option and a report", len(opts), report)
	}
}

func TestSealedIDsOptionsReadsXZ(t *testing.T) {
	var buf bytes.Buffer
	w, err := xz.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.Write([]byte(sealedIDsJSON))
	if err != nil {
		t.Fatal(err)
	}
	err = w.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(sealedIDsEnv, writeSealedIDs(t, "ids.json.xz", buf.Bytes()))
	opts, report, err := sealedIDsOptions(matcher.GameMagic)
	if err != nil {
		t.Fatal(err)
	}
	if len(opts) != 1 || report == nil {
		t.Errorf("got %d options and report %v, want one option and a report", len(opts), report)
	}
}

func TestSealedIDsOptionsRefusesABadFile(t *testing.T) {
	for name, path := range map[string]string{
		"missing":    filepath.Join(t.TempDir(), "nope.json"),
		"not json":   writeSealedIDs(t, "bad.json", []byte("not json")),
		"corrupt xz": writeSealedIDs(t, "bad.json.xz", []byte("not xz")),
	} {
		t.Setenv(sealedIDsEnv, path)
		opts, report, err := sealedIDsOptions(matcher.GameMagic)
		if err == nil {
			t.Errorf("%s: no error, want one", name)
		}
		if opts != nil || report != nil {
			t.Errorf("%s: got options or a report alongside the error", name)
		}
	}
}
