package mtgban

import (
	"context"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

func TestSealedCatalogs(t *testing.T) {
	old := registeredCatalogs
	registeredCatalogs = nil
	defer func() { registeredCatalogs = old }()

	answer := func(_ context.Context, _ *matcher.Backend, opts Options) ([]SealedMatch, error) {
		secret, err := opts.Secret("KEY")
		return []SealedMatch{{StoreID: secret}}, err
	}
	// registry_test is registered for Magic and Pokemon.
	RegisterSealedCatalog("registry_test", SealedCatalog{IDName: "zId", Numeric: true}, answer)
	RegisterSealedCatalog("registry_test", SealedCatalog{IDName: "aId", Complete: true}, answer)

	want := []SealedCatalog{{IDName: "aId", Complete: true}, {IDName: "zId", Numeric: true}}
	if got := SealedCatalogs(matcher.GamePokemon); !slices.Equal(got, want) {
		t.Errorf("Pokemon catalogs = %+v, want %+v", got, want)
	}
	if got := SealedCatalogs(matcher.GameMagic); len(got) != 0 {
		t.Errorf("Magic catalogs = %+v, want none", got)
	}

	pokemon := &matcher.Backend{Game: matcher.GamePokemon}
	matches, err := MatchSealedCatalog(t.Context(), pokemon, "aId", WithAuthenticator(MapAuthenticator{"KEY": "7"}))
	if err != nil || len(matches) != 1 || matches[0].StoreID != "7" {
		t.Errorf("matches = %+v, %v", matches, err)
	}
	for name, b := range map[string]*matcher.Backend{"aId": {Game: matcher.GameMagic}, "noId": pokemon, "zId": nil} {
		_, err := MatchSealedCatalog(t.Context(), b, name)
		if err == nil {
			t.Errorf("%s was matched", name)
		}
	}
}

func TestRegisterSealedCatalogRefuses(t *testing.T) {
	old := registeredCatalogs
	registeredCatalogs = nil
	defer func() { registeredCatalogs = old }()

	match := func(context.Context, *matcher.Backend, Options) ([]SealedMatch, error) { return nil, nil }
	RegisterSealedCatalog("registry_test", SealedCatalog{IDName: "takenId"}, match)
	for what, register := range map[string]func(){
		"no matcher":        func() { RegisterSealedCatalog("registry_test", SealedCatalog{IDName: "xId"}, nil) },
		"no id name":        func() { RegisterSealedCatalog("registry_test", SealedCatalog{}, match) },
		"the TCGplayer id":  func() { RegisterSealedCatalog("registry_test", SealedCatalog{IDName: "tcgplayerProductId"}, match) },
		"an id name twice":  func() { RegisterSealedCatalog("registry_test", SealedCatalog{IDName: "takenId"}, match) },
		"an unknown store":  func() { RegisterSealedCatalog("nobody", SealedCatalog{IDName: "xId"}, match) },
		"a Magic-only game": func() { RegisterSealedCatalog("registry_plain", SealedCatalog{IDName: "xId"}, match) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s was registered", what)
				}
			}()
			register()
		}()
	}
}
