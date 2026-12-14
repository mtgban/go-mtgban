package slabtitle

import (
	"sync"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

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
		got.matcher, got.err = build(gametest.Backend(t, game))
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
	out, err := build(gametest.Backend(t, game))
	if err != nil {
		t.Fatalf("build the %s matcher: %v", game, err)
	}
	return out
}
