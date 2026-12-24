package matcher

import (
	"io"
	"strings"
	"testing"
)

// Open builds the sealed index, so a loader that never called SortSealed
// still answers ResolveSealed off one index rather than rebuilding it per
// call.
func TestOpenBuildsTheSealedIndex(t *testing.T) {
	// No game package can be registered from here - every one of them imports
	// this package - so Open is given a fake, for the length of this test
	// only: the registry is a package variable with no unregister hook, and
	// leaving a game in it that no datastore backs would answer
	// RegisteredGames for the whole binary.
	saved := registeredGames
	t.Cleanup(func() { registeredGames = saved })
	RegisterGame("opentest", func(io.Reader) (*Backend, error) {
		return &Backend{}, nil
	})

	b, err := Open("opentest", strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	if b.Game != "opentest" {
		t.Errorf("Game = %q", b.Game)
	}
	if b.sealedIdx == nil {
		t.Fatal("the sealed index was not built")
	}
	if got := b.sealedLookup(); got != b.sealedIdx {
		t.Error("sealedLookup rebuilt the index it already had")
	}
}

// An id is ignored under its own store's name alone, and a backend opened
// without the section ignores nothing.
func TestOpenKeepsIgnoredSealedIDs(t *testing.T) {
	saved := registeredGames
	t.Cleanup(func() { registeredGames = saved })
	RegisterGame("opentest", func(io.Reader) (*Backend, error) {
		return &Backend{}, nil
	})
	ids, err := ReadIgnoredSealedIDs(strings.NewReader(`{
		"SV1": {"Box": {"mcmId": "8"}},
		"ignored": {"mcmId": {"7": "Playmat"}, "scgId": {"SLD-1": "Pin"}}
	}`))
	if err != nil {
		t.Fatal(err)
	}

	b, err := Open("opentest", strings.NewReader(""), WithIgnoredSealedIDs(ids))
	if err != nil {
		t.Fatal(err)
	}
	if !b.IgnoresSealedID("mcmId", "7") || !b.IgnoresSealedID("scgId", "SLD-1") {
		t.Error("an id of the section is not ignored")
	}
	if b.IgnoresSealedID("scgId", "7") || b.IgnoresSealedID("mcmId", "8") {
		t.Error("an id the section does not hold is ignored")
	}

	b, err = Open("opentest", strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	if b.IgnoresSealedID("mcmId", "7") {
		t.Error("an id is ignored without the section")
	}
}
