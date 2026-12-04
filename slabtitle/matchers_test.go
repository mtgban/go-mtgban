package slabtitle

import (
	"os"
	"sync"
	"testing"

	"github.com/mtgban/go-mtgban/internal/datastore"
	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// magicPathVariable names the Magic datastore (MTGJSON's AllPrintings), as
// every Magic suite of the repository reads it; internal/gametest knows
// only the games the datastore generator builds.
const magicPathVariable = "ALLPRINTINGS5_PATH"

// built holds each game's matcher once a test has asked for it, or the error
// building it gave, which then fails every test asking.
var (
	builtMu sync.Mutex
	built   = map[matcher.Game]builtMatcher{}
)

type builtMatcher struct {
	matcher any
	err     error
}

// sharedMatcher answers the game's matcher, built the first time a test of
// the binary asks for it and shared by all, which only read it; a test that
// changes a matcher builds its own (ownMatcher).
func sharedMatcher[M any](t *testing.T, game matcher.Game, build func(*matcher.Backend) (M, error)) M {
	t.Helper()
	builtMu.Lock()
	defer builtMu.Unlock()
	got, done := built[game]
	if !done {
		var b *matcher.Backend
		b, got.err = backendOf(t, game)
		if got.err == nil {
			got.matcher, got.err = build(b)
		}
		built[game] = got
	}
	if got.err != nil {
		t.Fatalf("build the %s matcher: %v", game, got.err)
	}
	out, ok := got.matcher.(M)
	if !ok {
		t.Fatalf("the %s matcher is a %T", game, got.matcher)
	}
	return out
}

// ownMatcher builds the game's matcher for one test, which may change it.
func ownMatcher[M any](t *testing.T, game matcher.Game, build func(*matcher.Backend) (M, error)) M {
	t.Helper()
	b, err := backendOf(t, game)
	if err != nil {
		t.Fatalf("read the %s datastore: %v", game, err)
	}
	out, err := build(b)
	if err != nil {
		t.Fatalf("build the %s matcher: %v", game, err)
	}
	return out
}

// backendOf reads the game's datastore, skipping the test where the run
// carries none. Magic is read here, the other games by internal/gametest,
// which reads each once per test binary.
func backendOf(t *testing.T, game matcher.Game) (*matcher.Backend, error) {
	t.Helper()
	if game != matcher.GameMagic {
		return gametest.Backend(t, game), nil
	}
	path := os.Getenv(magicPathVariable)
	if path == "" {
		t.Skipf("Need %s set to run this test", magicPathVariable)
	}
	return datastore.Read(game, path)
}
