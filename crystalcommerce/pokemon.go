package crystalcommerce

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/mtgban/go-mtgban/matcher"
)

// pokemonHoloRE finds the finish a Pokemon rarity is worded with, "Reverse
// Holo Rare" and "Non-Holo Theme Deck Exclusive".
var pokemonHoloRE = regexp.MustCompile(`(?i)\b(reverse |non[- ])?holo\b`)

// pokemonFinish is the finish a wording names, "" for none.
func pokemonFinish(wording string) string {
	m := pokemonHoloRE.FindStringSubmatch(wording)
	switch {
	// "Holo Rare -Reverse Holo"
	case strings.HasSuffix(wording, "Reverse Holo"):
		return "Reverse Holofoil"
	case m == nil:
		return ""
	case strings.EqualFold(m[1], "reverse "):
		return "Reverse Holofoil"
	case m[1] != "":
		return "Nonfoil"
	}
	return "Holofoil"
}

// megaRE finds the Mega a card prints as M, "Mega-Charizard EX" and
// "Mega-Manectric-EX". Those of the Mega Evolution sets are "ex".
var megaRE = regexp.MustCompile(`^Mega[- ](.+)[- ]EX$`)

var (
	championshipRE = regexp.MustCompile(`\bWCS (20\d\d)\b`)
	basicEnergyRE  = regexp.MustCompile(`^Basic \w+ Energy$`)
)

// pokemonEditions are the names of the sets a listing can be of, the likelier
// first: the shops file a gallery and the energies under the set they came
// with.
func pokemonEditions(l listing) []string {
	names := []string{l.edition}
	named := editions[matcher.GamePokemon][l.edition]
	if named != "" {
		names = []string{named}
	}
	prefix := strings.TrimRight(strings.Split(l.number, "/")[0], "0123456789")
	switch prefix {
	case "TG":
		names = []string{l.edition + " Trainer Gallery"}
	case "GG":
		names = []string{l.edition + ": Galarian Gallery"}
	}
	wording := strings.Join(l.words, " ")
	year := championshipRE.FindStringSubmatch(wording)
	switch {
	case year != nil:
		names = []string{year[1] + " World Championship Decks"}
	// The first print of the base set has no shadow either
	case l.edition == "Base Set" && (strings.Contains(wording, "Shadowless") || strings.HasPrefix(l.finish, "1st Edition")):
		names = []string{"Base Set (Shadowless)"}
	// A black star promo's number, but not its print
	case strings.Contains(wording, "Cereal Box") || strings.Contains(wording, "General Mills"):
		names = []string{"Miscellaneous Cards & Products"}
	case l.edition == "Miscellaneous Promos" || l.edition == "Pokemon Promos":
		names = []string{
			"Miscellaneous Cards & Products", "Miscellaneous Promos", "SWSH: Sword & Shield Promo Cards",
			"SV: Scarlet & Violet Promo Cards", "Blister Exclusives",
		}
	case basicEnergyRE.MatchString(l.name):
		names = append(names, "SVE: Scarlet & Violet Energies", "MEE: Mega Evolution Energies")
	}
	return names
}

// pokemonStamps are the words making a Pokemon card a printing of its own.
// The others a listing has name the product it came in, which the datastore
// leaves out.
var pokemonStamps = []string{
	"ball", "calendar", "championship", "cosmo", "cracked", "eb", "finalist", "gamestop", "jumbo", "league",
	"line", "master", "metal", "pattern", "place", "play", "prerelease", "print", "prize", "release", "sequin", "shadowless", "sheen",
	"sparkle", "staff", "stamp", "stamped", "symbol", "water", "winner",
}

// pokemonLoud are the marks a shop does not leave out: a listing silent on
// one is of another printing, held by the datastore or not.
var pokemonLoud = []string{
	"cosmosholo", "energysymbolpattern", "holidaycalendar", "masterballpattern", "metalcard", "pokeballpattern", "staff", "stamped", "waterwebholo",
}

// pokemonMarks are the marks a wording stands for but does not spell.
var pokemonMarks = map[string]string{
	"energysymbol": "energysymbolpattern",
	"league":       "pokemonleague leaguepromo",
	"staff":        "prerelease",
}

// stamped reports whether a printing has the stamps a listing names, and none
// a listing would name.
func (l listing) stamped(b *matcher.Backend, co *matcher.CardObject) bool {
	said := slug(l.name + " " + strings.Join(l.words, " ") + " " + l.edition)
	for word, mark := range pokemonMarks {
		if strings.Contains(said, word) {
			said += " " + mark
		}
	}
	for _, mark := range co.PromoTypes {
		if slices.Contains(pokemonLoud, mark) && !strings.Contains(said, mark) {
			return false
		}
	}
	if l.edition == "Deck Exclusives" {
		return true
	}
	known := words(co.Name + " " + setName(b, co) + " " + l.edition)
	marks := strings.Join(co.PromoTypes, "")
	for _, word := range words(strings.Join(l.words, " ")) {
		if slices.Contains(pokemonStamps, word) && !slices.Contains(known, word) && !strings.Contains(marks, word) {
			return false
		}
	}
	return true
}

// words are the words of a wording in lower case, less a plural's s.
func words(s string) []string {
	fields := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for i, word := range fields {
		fields[i] = strings.TrimSuffix(word, "s")
	}
	return fields
}
