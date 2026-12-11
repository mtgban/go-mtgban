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
	matcher.GamePokemon:   "pokemon-26",
	matcher.GameOnePiece:  "onepiece-17",
	matcher.GameYuGiOh:    "yugioh-12",
	matcher.GameMagic:     "magic-12",
	matcher.GameGundam:    "gundam-10",
	matcher.GameRiftbound: "riftbound-11",
	matcher.GameLorcana:   "lorcana-11",
}

// gameWithoutMatcher is a game no title matcher is built for.
const gameWithoutMatcher = matcher.GameFleshAndBlood

func TestEachGameHasItsOwnMatcherVersion(t *testing.T) {
	for game, want := range matcherVersions {
		got := Version(game)
		if got != want {
			t.Errorf("Version(%s) = %q, want %q", game, got, want)
		}
	}
	got := Version(gameWithoutMatcher)
	if got != "" {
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

func TestSplitVersionSplitsAtTheLastDash(t *testing.T) {
	for version, want := range map[string]struct {
		family string
		count  int64
	}{
		"pokemon-10": {"pokemon", 10}, "pokemon-9": {"pokemon", 9}, "pokemon-jp-1": {"pokemon-jp", 1},
		"a-b-c-0": {"a-b-c", 0},
	} {
		family, count, err := SplitVersion(version)
		if err != nil || family != want.family || count != want.count {
			t.Errorf("SplitVersion(%q) = %q, %d, %v; want %q, %d", version, family, count, err, want.family, want.count)
		}
	}
	for _, version := range []string{"", "pokemon", "pokemon-", "-1", "pokemon-1x", "pokemon-+1", "pokemon- 1"} {
		_, _, err := SplitVersion(version)
		if err == nil {
			t.Errorf("SplitVersion(%q) took a version with no family or count", version)
		}
	}
	families := map[matcher.Game]string{
		matcher.GamePokemon: "pokemon", matcher.GameOnePiece: "onepiece", matcher.GameYuGiOh: "yugioh",
		matcher.GameMagic: "magic", matcher.GameGundam: "gundam", matcher.GameRiftbound: "riftbound",
		matcher.GameLorcana: "lorcana",
	}
	for _, game := range Games() {
		_, _, err := SplitVersion(Version(game))
		if err != nil {
			t.Errorf("%s: version %q does not split: %v", game, Version(game), err)
		}
		if VersionFamily(game) != families[game] {
			t.Errorf("%s: family %q, want %q", game, VersionFamily(game), families[game])
		}
	}
}

func TestNewRefusesAGameWithNoMatcher(t *testing.T) {
	_, err := New(gameWithoutMatcher, nil)
	if err == nil {
		t.Error("New built a matcher for a game that has none")
	}
}
