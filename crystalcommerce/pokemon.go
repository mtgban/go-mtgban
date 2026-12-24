package crystalcommerce

import (
	"cmp"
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
	shelf := setNamed(matcher.GamePokemon, l.edition)
	names := []string{shelf}
	prefix := strings.TrimRight(strings.Split(l.number, "/")[0], "0123456789")
	switch prefix {
	case "TG":
		names = []string{shelf + " Trainer Gallery"}
	case "GG":
		names = []string{shelf + ": Galarian Gallery"}
	case "RC":
		names = []string{shelf + ": Radiant Collection"}
	case "SV":
		if strings.HasSuffix(shelf, " Fates") {
			names = []string{shelf + ": Shiny Vault"}
		}
	}
	wording := strings.Join(l.words, " ")
	year := championshipRE.FindStringSubmatch(wording)
	switch {
	case year != nil:
		names = []string{year[1] + " World Championship Decks"}
	// The first print of the base set has no shadow either
	case shelf == "Base Set" && (strings.Contains(wording, "Shadowless") || strings.HasPrefix(l.finish, "1st Edition")):
		names = []string{"Base Set (Shadowless)"}
	// A black star promo's number, but not its print
	case strings.Contains(wording, "Cereal Box") || strings.Contains(wording, "General Mills"):
		names = []string{"Miscellaneous Cards & Products"}
	case mcdonaldsRE.MatchString(wording):
		names = []string{"McDonald's Promos " + mcdonaldsRE.FindStringSubmatch(wording)[1]}
	case strings.Contains(wording, "Best Buy"):
		names = []string{"Miscellaneous Cards & Products"}
	case slices.Contains(pokemonPromos, l.edition):
		names = nil
		if blackStars[prefix] != "" {
			names = []string{blackStars[prefix]}
		}
		names = append(names,
			"Miscellaneous Cards & Products", "Miscellaneous Promos", "SWSH: Sword & Shield Promo Cards",
			"SV: Scarlet & Violet Promo Cards", "Blister Exclusives", "Deck Exclusives",
			"McDonald's 25th Anniversary Promos", "Kalos Starter Set",
		)
	// The reprints are numbered as in their own sets
	case shelf == "Celebrations" && !strings.HasSuffix(l.number, "/25"):
		names = append(names, "Celebrations: Classic Collection")
	case basicEnergyRE.MatchString(l.name):
		names = append(names, "SVE: Scarlet & Violet Energies", "MEE: Mega Evolution Energies")
	}
	if letteredNumberRE.MatchString(l.number) {
		names = append(names, "Alternate Art Promos")
	}
	for _, product := range pokemonProducts {
		if strings.Contains(wording, product.word) {
			names = append(names, product.set)
		}
	}
	return names
}

// pokemonPromos are the shelves of promos of every kind.
var pokemonPromos = []string{
	"Miscellaneous Pokemon Cards & Products (Promos)", "Miscellaneous Promos", "Pokemon English Promos", "Pokemon Promo", "Pokemon Promos",
}

// blackStars are the sets of the black star promos, by what their numbers open
// with.
var blackStars = map[string]string{
	"BW":   "Black and White Promos",
	"DP":   "Diamond and Pearl Promos",
	"HGSS": "HGSS Promos",
	"MEP":  "ME: Mega Evolution Promo",
	"SM":   "SM Promos",
	"SVP":  "SV: Scarlet & Violet Promo Cards",
	"SWSH": "SWSH: Sword & Shield Promo Cards",
	"XY":   "XY Promos",
}

// letteredNumberRE finds the letter of another art of a number, "39a/147".
var letteredNumberRE = regexp.MustCompile(`\d[a-z](?:/|$)`)

var mcdonaldsRE = regexp.MustCompile(`\bMcDonald's Promos? (20\d\d)\b`)

// pokemonProducts are the sets the datastore keeps of the cards reprinted for
// a product, which the shops file under the set they are numbered in.
var pokemonProducts = []struct{ word, set string }{
	{"Alt Art", "Alternate Art Promos"},
	{"Alternate Art Promo", "Alternate Art Promos"},
	{"Blister Exclusive", "Blister Exclusives"},
	{"Deck Exclusive", "Deck Exclusives"},
	{"League", "League & Championship Cards"},
	{"Championship", "League & Championship Cards"},
	{"Play! Pokemon", "League & Championship Cards"},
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
	if l.edition == "Deck Exclusives" || setName(b, co) == "Deck Exclusives" {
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

// datedRE finds the year a shop dates a card by, "2022 Unnumbered".
var datedRE = regexp.MustCompile(`\b(?:19|20)\d\d\b`)

// numberless reports whether a card can be the one a listing sells whose
// number the reader found none of: on the shelf of a single set, a card whose
// number the wording holds all the same, "62/122 Holo Rare", the copy of the
// player it names, or a card with no number either: of the year it dates or,
// where it dates none, of a mark it words or the only such card of its name.
func (l listing) numberless(b *matcher.Backend, card matcher.Card) bool {
	if slices.Contains(pokemonPromos, l.edition) {
		return false
	}
	wording := l.name + " " + strings.Join(l.words, " ")
	if card.Number != "" {
		numbered := slices.ContainsFunc(strings.Fields(wording), func(field string) bool { return sameNumber(card.Number, field) })
		return numbered || card.Watermark != "" && strings.Contains(slug(wording), slug(card.Watermark))
	}
	printed := cmp.Or(card.OriginalReleaseDate, b.Sets[card.SetCode].ReleaseDate)
	year := datedRE.FindString(wording)
	if year != "" {
		return strings.HasPrefix(printed, year)
	}
	alike := 0
	for _, other := range b.Sets[card.SetCode].Cards {
		if other.Number == "" && other.Name == card.Name {
			alike++
		}
	}
	said := slug(wording)
	return alike == 1 || slices.ContainsFunc(card.PromoTypes, func(mark string) bool { return strings.Contains(said, mark) })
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
