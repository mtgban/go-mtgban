package slabtitle

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// A game's matcher version changes whenever a rule or data file changes what
// a title matches to; stored verdicts of another version are matched again.
// Each game has its own, so a change to one game's matcher leaves the
// other's verdicts standing. A version is the game's family name, a dash and
// a count: the command removes a game's stale lot verdicts by the family.
const (
	// PokemonVersion: pokemon-2 reads the house's stated collector number
	// and year (Row.Number, Row.Year); pokemon-3 reads the gold stars,
	// lettered numbers, promo sets, set wordings and lots the houses' titles
	// carried that pokemon-2 missed; pokemon-4 reads Alt's label-style
	// titles: a label's opening words, promos named by their box, Classic
	// Collection reprints, copies the title names and tag team names written
	// with a slash; pokemon-5 reads the words after the grade (Parsed.Tail)
	// through the same gates as the words before it; pokemon-6 excuses there
	// only the grade, the grade words beside it that fit it and the
	// population, and refuses a parenthesised count and an altered card;
	// pokemon-7 reads a promo's words through the unexplained-word gate as
	// a set card's, explaining its box and promo wordings by data but no word
	// a copy sold apart is told by, and lets no printing alone choose a
	// variant copy; pokemon-8 takes the title's grade over a house grade
	// that differs; pokemon-9 reads no population count as the grade and takes
	// the title's grade over the house's only for a CGC 10 the title calls 9.5,
	// refusing any other disagreement.
	PokemonVersion = "pokemon-9"
	// OnePieceVersion: onepiece-1 is the first One Piece matcher; onepiece-2
	// reads the words after the grade, refuses a choice made by a finish
	// word alone, by digits two cards of the set share, or of a
	// serial-numbered product, and dates a promo by its card's set;
	// onepiece-3 reads the tail as pokemon-6 does, reads a serial of any
	// length, and dates promos numbered under a two-part set code;
	// onepiece-4 takes a title silent on the variant, or on a label word a
	// sibling carries more, for no copy in particular where its set holds
	// another copy of the number; onepiece-5 reads promo, event and product
	// labels the houses name in part or in their own words, the SP and TR
	// "Alt Art" wordings, Carrying On His Will's manga copies and "Errata";
	// onepiece-6 takes no promo's plain copy beside its alternate art, no
	// alternate art beside its manga copy, no Tournament or Event Pack beside
	// its Winner Pack, no CS Top Player Pack beside its card sets, no copy of
	// a label named in part beside another that fits, and reads special tags
	// by whole words; onepiece-7 takes the title's grade over a house grade
	// that differs; onepiece-8 reads no population count as the grade and takes
	// the title's grade over the house's only for a CGC 10 the title calls 9.5,
	// refusing any other disagreement; onepiece-9 names a release event's set
	// by the catalog's spelling and the houses' ("Pre-Release", "2nd
	// Anniversary Tournament" with or without its set's name).
	OnePieceVersion = "onepiece-9"
	// YuGiOhVersion: yugioh-1 is the first Yu-Gi-Oh! matcher; yugioh-2 reads
	// a product's variant as a tag, the region of either number a row
	// carries, a print apart from its reprint by words or year, "Promo" only
	// of a promotion copy, no colourless Legendary Duelists listing, and the
	// Duel Terminal rarities; yugioh-3 takes no untagged product for a title
	// naming no variant where its set, number and rarity hold a tagged one;
	// yugioh-4 extends that to a tagged product beside one carrying its tags
	// and one more, and takes a tagged colourless product beside two or more
	// coloured ones carrying its tags for a listing too; yugioh-5 takes the
	// title's grade over a house grade that differs; yugioh-6 reads no
	// population count as the grade and takes the title's grade over the house's
	// only for a CGC 10 the title calls 9.5, refusing any other disagreement.
	YuGiOhVersion = "yugioh-6"
	// MagicVersion: magic-1 is the first Magic matcher; magic-2 chooses by a
	// title's silence only the base printing, never names a language-only
	// variant or a serial-numbered copy by the language or the set alone,
	// accepts the tags of a product its number names, ignores a house's
	// number for sets that print none, and keeps a language title's own
	// reason where the catalog sells the card in that language; magic-3 lets a
	// title's silence choose only a base set's printing that every other
	// printing of the name differs from by a word, reads a starred number,
	// and names a product by a tag only it carries among its name's printings;
	// magic-4 lets silence choose no printing beside another sold in its
	// printing, but takes the plain foil beside an etched or serial-numbered
	// copy in every set type, Secret Lair included (every stored etched and
	// serialized slab title names it), and, without a number, takes no
	// printing for lacking a tag the title leaves unsaid; magic-5 takes the
	// title's grade over a house grade that differs; magic-6 reads no population
	// count as the grade and takes the title's grade over the house's only for a
	// CGC 10 the title calls 9.5, refusing any other disagreement.
	MagicVersion = "magic-6"
	// GundamVersion: gundam-1 is the first Gundam Card Game matcher;
	// gundam-2 reads a plain rarity word as saying no more than silence,
	// placement words only of the product's label, a language in any
	// script, part of a card's name on a full number, and the subject of a
	// generic resource's art; gundam-3 defers part of a name to a card whose
	// whole name the title spells, wants a distinctive word of it, reads a
	// subject only as a unit's or pilot's name, the game's phrase anywhere,
	// and "Winner" of a number's sole Newtype Challenge Legend Rare;
	// gundam-4 reads a subject only as a whole unit's or pilot's name that
	// is not colour, finish or form words alone, and as the number's own
	// where the houses' titles settle it; gundam-5 takes the title's grade
	// over a house grade that differs; gundam-6 reads no population count as the
	// grade and takes the title's grade over the house's only for a CGC 10 the
	// title calls 9.5, refusing any other disagreement.
	GundamVersion = "gundam-6"
	// RiftboundVersion: riftbound-1 is the first Riftbound matcher;
	// riftbound-2 matches the unsigned copy of a number with a signed twin
	// only beside a stated number without the star, reads every way a star
	// is written, reads a card's subtitle as its epithet, a number over its
	// set's run, language abbreviations, the Arcane Box Set's #202b and
	// Vendetta's Crystal Rose SP cards; riftbound-3 reads a stated number
	// as evidence of a star, or of its absence, only from a house whose
	// stated number is its own (Fanatics), reads more star forms and
	// refuses another symbol beside a number, the publisher code's set, a
	// total only as the named set's run, and a signed copy's subtitle from
	// its twin; riftbound-4 matches no overnumbered copy that the title
	// does not call signed beside any but Fanatics' own starless stated
	// number, whether or not the catalog lists a signed twin; riftbound-5
	// takes the title's grade over a house grade that differs; riftbound-6 reads
	// no population count as the grade and takes the title's grade over the
	// house's only for a CGC 10 the title calls 9.5, refusing any other
	// disagreement.
	RiftboundVersion = "riftbound-6"
	// LorcanaVersion: lorcana-1 is the first Disney Lorcana matcher;
	// lorcana-2 keeps a placing off a participation copy, names a copy by
	// its own tag, reads silence as plain only under CGC and PSA, a twin's
	// finish, a language by its label or prefix, distributions by product,
	// and the D23 print run and extended art; lorcana-3 reads a starred
	// number as the twin, refuses a placing beside the participation
	// printing, takes 1/C1 Dragon Fire as a participation copy and reads a
	// grading label's language prefix as the language; lorcana-4 takes
	// "Prize" without "Participation" for no participation copy and no
	// promotion sold in no foil; lorcana-5 takes the title's grade over a
	// house grade that differs; lorcana-6 reads no population count as the grade
	// and takes the title's grade over the house's only for a CGC 10 the title
	// calls 9.5, refusing any other disagreement; lorcana-7 refuses a promotion title that names no version of
	// a card when another version of that name carries the same number and fits the
	// title's years (ambiguous, several_cards, where it used to match the one
	// copy the catalog sells as a plain promotion), and gives a title that
	// names a promotion set of its own (D23) beside "Promo" to that set alone,
	// so no longer offers it the plain promotion set's card.
	LorcanaVersion = "lorcana-7"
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
// with ("pokemon" of "pokemon-4"), "" for a game with no matcher.
func VersionFamily(game matcher.Game) string {
	family, _, _ := strings.Cut(Version(game), "-")
	return family
}

// New builds a game's title matcher from its catalog.
func New(game matcher.Game, b *matcher.Backend) (Matcher, error) {
	known, found := gameMatchers[game]
	if !found {
		return nil, fmt.Errorf("%s has no title matcher", game)
	}
	return known.build(b)
}
