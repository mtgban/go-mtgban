package slabtitle

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// A game's matcher version changes whenever a rule or data file changes what
// a title matches to, and stored verdicts of another version are matched
// again. A version is the game's family, a dash and a count (SplitVersion).
const (
	// PokemonVersion: pokemon-11 leaves a silent title ambiguous where the
	// product sells several finishes, and a serial copy ambiguous for its variant;
	// a product's own print run (PrintRuns) names that product.
	PokemonVersion = "pokemon-11"
	// OnePieceVersion: onepiece-10 answers two numbers that disagree through
	// disagreement, and a serial on a product sold with none ambiguous.
	OnePieceVersion = "onepiece-10"
	// YuGiOhVersion: yugioh-8 leaves a serial-numbered copy ambiguous for its
	// variant, and answers two numbers that disagree through disagreement.
	YuGiOhVersion = "yugioh-8"
	// MagicVersion: magic-7 matches no serial-numbered copy, named or carrying
	// a serial: it ends ambiguous for its variant.
	MagicVersion = "magic-7"
	// GundamVersion: gundam-6 reads no population count as the grade, and takes
	// the title's grade over the house's only for a CGC 10 the title calls 9.5.
	GundamVersion = "gundam-6"
	// RiftboundVersion: riftbound-7 leaves an organized-play program's words
	// unexplained, and a serial on a product sold with none ambiguous.
	RiftboundVersion = "riftbound-7"
	// LorcanaVersion: lorcana-8 leaves a silent title and a serial copy
	// ambiguous, and answers two numbers that disagree through disagreement.
	LorcanaVersion = "lorcana-8"
)

// Matcher matches one game's titles.
type Matcher interface {
	Match(Row) Verdict
}

// gameMatcher is what a game with a title matcher supplies: its version and
// how its matcher is built from its catalog.
type gameMatcher struct {
	version string
	build   func(*matcher.Backend) (Matcher, error)
}

// gameMatchers are the games with a title matcher. A game joins with its
// version, a constructor in the shape of NewPokemon and its data files.
var gameMatchers = map[matcher.Game]gameMatcher{
	matcher.GamePokemon: {PokemonVersion, func(b *matcher.Backend) (Matcher, error) { return NewPokemon(b) }},
	matcher.GameOnePiece: {OnePieceVersion, func(b *matcher.Backend) (Matcher, error) {
		return NewOnePiece(b)
	}},
	matcher.GameYuGiOh: {YuGiOhVersion, func(b *matcher.Backend) (Matcher, error) {
		return NewYuGiOh(b)
	}},
	matcher.GameMagic: {MagicVersion, func(b *matcher.Backend) (Matcher, error) { return NewMagic(b) }},
	matcher.GameGundam: {GundamVersion, func(b *matcher.Backend) (Matcher, error) {
		return NewGundam(b)
	}},
	matcher.GameRiftbound: {RiftboundVersion, func(b *matcher.Backend) (Matcher, error) {
		return NewRiftbound(b)
	}},
	matcher.GameLorcana: {LorcanaVersion, func(b *matcher.Backend) (Matcher, error) {
		return NewLorcana(b)
	}},
}

// Games answers the games with a title matcher, sorted.
func Games() []matcher.Game {
	return slices.Sorted(maps.Keys(gameMatchers))
}

// Version answers a game's matcher version, "" for a game with no matcher.
func Version(game matcher.Game) string {
	return gameMatchers[game].version
}

// VersionFamily answers the name every version of a game's matcher opens
// with ("pokemon" of "pokemon-4"), "" for a game with no matcher. It is
// SplitVersion's family.
func VersionFamily(game matcher.Game) string {
	family, _, _ := SplitVersion(Version(game))
	return family
}

// SplitVersion splits a matcher version at its last dash into its family and
// count ("pokemon-jp-1" is "pokemon-jp" and 1); anything else is an error.
func SplitVersion(version string) (family string, count int64, err error) {
	at := strings.LastIndex(version, "-")
	if at <= 0 || at == len(version)-1 || strings.Trim(version[at+1:], "0123456789") != "" {
		return "", 0, fmt.Errorf("matcher version %q is not a family, a dash and a count", version)
	}
	count, err = strconv.ParseInt(version[at+1:], 10, 64)
	if err != nil {
		return "", 0, fmt.Errorf("matcher version %q: %w", version, err)
	}
	return version[:at], count, nil
}

// New builds a game's title matcher from its catalog.
func New(game matcher.Game, b *matcher.Backend) (Matcher, error) {
	known, found := gameMatchers[game]
	if !found {
		return nil, fmt.Errorf("%s has no title matcher", game)
	}
	return known.build(b)
}
