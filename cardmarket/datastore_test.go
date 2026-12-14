package cardmarket

import (
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// datastoreBackend reads a datastore written inline as the game's.
func datastoreBackend(t *testing.T, game matcher.Game, doc string) *matcher.Backend {
	t.Helper()
	b, err := matcher.Open(game, strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
