package sealedstores

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// A store package that registers a catalog and is not imported here is never
// asked.
func TestEveryCatalogIsImported(t *testing.T) {
	files, err := filepath.Glob("../*/*.go")
	if err != nil {
		t.Fatal(err)
	}
	self, err := os.ReadFile("sealedstores.go")
	if err != nil {
		t.Fatal(err)
	}
	exports, registers := map[string]bool{}, map[string]bool{}
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		store := filepath.Base(filepath.Dir(file))
		if store == "mtgban" || strings.HasSuffix(file, "_test.go") {
			continue
		}
		exports[store] = exports[store] || strings.Contains(string(source), "\nfunc MatchSealedCatalog(")
		registers[store] = registers[store] || strings.Contains(string(source), "mtgban.RegisterSealedCatalog(")
	}
	found := 0
	for store := range exports {
		if !exports[store] && !registers[store] {
			continue
		}
		found++
		if !exports[store] || !registers[store] || !strings.Contains(string(self), "/"+store+"\"") {
			t.Errorf("%s: exports MatchSealedCatalog %v, registers it %v; it must do both and be imported here",
				store, exports[store], registers[store])
		}
	}
	if found == 0 {
		t.Error("found no store with a sealed catalog")
	}
}

func TestCatalogs(t *testing.T) {
	names := map[matcher.Game][]string{
		matcher.GameLorcana:       {"cardtraderId", "csiId", "gamenerdzId", "mcmId", "miniaturemarketId", "scgId"},
		matcher.GameRiftbound:     {"cardtraderId", "csiId", "mcmId", "miniaturemarketId", "scgId"},
		matcher.GameOnePiece:      {"cardtraderId", "csiId", "gamenerdzId", "mcmId", "miniaturemarketId"},
		matcher.GamePokemon:       {"cardtraderId", "csiId", "gamenerdzId", "mcmId"},
		matcher.GameYuGiOh:        {"cardtraderId", "csiId", "mcmId"},
		matcher.GameFleshAndBlood: {"cardtraderId", "mcmId", "miniaturemarketId", "scgId"},
		matcher.GameGundam:        {"cardtraderId", "mcmId", "miniaturemarketId"},
	}
	for _, game := range matcher.AllGames {
		var got []string
		for _, catalog := range mtgban.SealedCatalogs(game) {
			got = append(got, catalog.IDName)
		}
		if !slices.Equal(got, names[game]) {
			t.Errorf("%s catalogs = %v, want %v", game, got, names[game])
		}
	}
}

// What a store needs beyond the datastore is asked for before any request.
func TestMissingInputIsAnError(t *testing.T) {
	b := &matcher.Backend{Game: matcher.GameLorcana}
	for _, name := range []string{"cardtraderId", "scgId"} {
		_, err := mtgban.MatchSealedCatalog(t.Context(), b, name)
		if !errors.Is(err, mtgban.ErrMissingSecret) {
			t.Errorf("%s without its secret: %v", name, err)
		}
	}
	_, err := mtgban.MatchSealedCatalog(t.Context(), b, "mcmId")
	if err == nil || !strings.Contains(err.Error(), "WithBridge") {
		t.Errorf("mcmId without its bridge: %v", err)
	}
}
