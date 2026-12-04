package slabtitle

import (
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// matcherVersions are the games with a title matcher and the version each
// one's stored verdicts were matched with: a game joins with one line, and
// must not make another's verdicts stale.
var matcherVersions = map[matcher.Game]string{
	matcher.GamePokemon:   "pokemon-10",
	matcher.GameOnePiece:  "onepiece-9",
	matcher.GameYuGiOh:    "yugioh-7",
	matcher.GameMagic:     "magic-6",
	matcher.GameGundam:    "gundam-6",
	matcher.GameRiftbound: "riftbound-6",
	matcher.GameLorcana:   "lorcana-7",
}

// gameWithoutMatcher is a game no title matcher is built for.
const gameWithoutMatcher = matcher.GameFleshAndBlood

func TestEachGameHasItsOwnMatcherVersion(t *testing.T) {
	for game, want := range matcherVersions {
		if got := Version(game); got != want {
			t.Errorf("Version(%s) = %q, want %q", game, got, want)
		}
	}
	if got := Version(gameWithoutMatcher); got != "" {
		t.Errorf("Version(%s) = %q, want none: it has no title matcher", gameWithoutMatcher, got)
	}
}

func TestAVersionNamesItsGame(t *testing.T) {
	// The command removes a game's stale lot verdicts by the family its
	// versions share, so no two games may share one.
	families := map[string]matcher.Game{}
	for _, game := range Games() {
		family := VersionFamily(game)
		if family == "" || !strings.HasPrefix(Version(game), family+"-") {
			t.Errorf("%s: version %q does not open with its family %q and a dash", game, Version(game), family)
		}
		if other, taken := families[family]; taken {
			t.Errorf("%s and %s share the version family %q", game, other, family)
		}
		families[family] = game
	}
	if len(families) != len(matcherVersions) {
		t.Errorf("games with a matcher: %v, want those of matcherVersions", Games())
	}
}

func TestNewRefusesAGameWithNoMatcher(t *testing.T) {
	if _, err := New(gameWithoutMatcher, nil); err == nil {
		t.Error("New built a matcher for a game that has none")
	}
}
