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
	popRE    = regexp.MustCompile(`^POP Series Promos? (\d)$`)
	worldsRE = regexp.MustCompile(`^World Championships?(?: -)? (20\d\d)(?: Singles)?$`)

	oversizedRE = regexp.MustCompile(`(?i)\boversized\b|\bJumbo Promo`)

	championshipRE = regexp.MustCompile(`\bWCS (20\d\d)\b`)
	basicEnergyRE  = regexp.MustCompile(`^Basic \w+ Energy$`)
)

// pokemonEditions are the names of the sets a listing can be of, the likelier
// first: the shops file a gallery and the energies under the set they came
// with.
func pokemonEditions(l listing) []string {
	shelf := setNamed(matcher.GamePokemon, l.edition)
	_, total, _ := strings.Cut(l.number, "/")
	if shelf == "Platinum" {
		shelf = cmp.Or(platinumSets[total], shelf)
	}
	names := []string{shelf}
	prefix := strings.TrimRight(strings.Split(l.number, "/")[0], "0123456789")
	switch prefix {
	case "TG":
		names = []string{strings.TrimSuffix(shelf, " Trainer Gallery") + " Trainer Gallery"}
	case "GG":
		names = []string{shelf + ": Galarian Gallery"}
	case "RC":
		names = []string{shelf + ": Radiant Collection"}
	case "SV":
		if strings.HasSuffix(shelf, " Fates") {
			names = []string{shelf + ": Shiny Vault"}
		}
	}
	wording := l.name + " " + strings.Join(l.words, " ")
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
		m := mcdonaldsRE.FindStringSubmatch(wording)
		names = []string{"McDonald's Promos " + m[1] + m[2]}
	case strings.Contains(wording, "Best Buy"):
		names = []string{"Miscellaneous Cards & Products"}
	case oversizedRE.MatchString(wording):
		names = []string{"Jumbo Cards"}
	case strings.Contains(l.edition+wording, "Black Star Promo") && blackStars[prefix] != "":
		names = []string{blackStars[prefix]}
	case slices.Contains(pokemonPromos, l.edition):
		names = nil
		if blackStars[prefix] != "" {
			names = []string{blackStars[prefix]}
		}
		names = append(names,
			"Miscellaneous Cards & Products", "SWSH: Sword & Shield Promo Cards",
			"SV: Scarlet & Violet Promo Cards", "Blister Exclusives", "Deck Exclusives",
			"McDonald's 25th Anniversary Promos", "Kalos Starter Set", "WoTC Promo",
		)
	case strings.HasSuffix(l.edition, "Halloween Promos"):
		names = []string{"Trick or Trade BOOster Bundle", "Trick or Trade BOOster Bundle 2023", "Trick or Trade BOOster Bundle 2024"}
	// The reprints are numbered as in their own sets
	case shelf == "Celebrations" && !strings.HasSuffix(l.number, "/25"):
		names = append(names, "Celebrations: Classic Collection")
	case strings.HasSuffix(shelf, "30th Celebration") && basicEnergyRE.MatchString(l.name):
		names = append(names, "MEE: Mega Evolution Energies")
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

// platinumSets are the sets shelved with Platinum, by how many cards they
// number.
var platinumSets = map[string]string{
	"111": "Rising Rivals",
	"147": "Supreme Victors",
	"99":  "Arceus",
}

// pokemonPromos are the shelves of promos of every kind.
var pokemonPromos = []string{
	"Miscellaneous Pokemon Cards & Products (Promos)", "Miscellaneous Promos", "Miscellaneous Promos - Pokemon", "Other Promos", "Alt Holo & Theme Deck Exclusives", "Pokemon English Promos", "Pokemon Promo", "Pokemon Promos",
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

var mcdonaldsRE = regexp.MustCompile(`\bMcDonald's Promos? (20\d\d)\b|\b(20\d\d) McDonald's Campaign`)

// pokemonProducts are the sets the datastore keeps of the cards reprinted for
// a product, which the shops file under the set they are numbered in.
var pokemonProducts = []struct{ word, set string }{
	{"Alt Art", "Alternate Art Promos"},
	{"Alternate Art Promo", "Alternate Art Promos"},
	{"Blister Exclusive", "Blister Exclusives"},
	{"Deck Exclusive", "Deck Exclusives"},
	{"Cosmos", "Miscellaneous Cards & Products"},
	{"Cosmos", "Blister Exclusives"},
	{"Cracked Ice", "Deck Exclusives"},
	{"Cracked Ice", "Blister Exclusives"},
	{"Holiday Calendar", "Miscellaneous Cards & Products"},
	{"Stamp", "Miscellaneous Cards & Products"},
	{"Pokemon Day", "Miscellaneous Cards & Products"},
	{"Burger King", "Burger King Promos"},
	{"BK Promo", "Burger King Promos"},
	{"Classic Collection", "ME: 30th Celebration Classic Collection"},
	{"Trick or Trade Stamped", "Trick or Trade BOOster Bundle"},
	{"Trick or Trade Stamped", "Trick or Trade BOOster Bundle 2023"},
	{"Trick or Trade Stamped", "Trick or Trade BOOster Bundle 2024"},
	{"Trick or Trade BOOster Bundle 2024", "Trick or Trade BOOster Bundle 2024"},
	{"Trick or Trade BOOster Bundle 2023", "Trick or Trade BOOster Bundle 2023"},
	{"Professor Program", "Professor Program Promos"},
	{"Prerelease", "Miscellaneous Cards & Products"},
	{"Prerelease", "XY Promos"},
	{"Prerelease", "Black and White Promos"},
	{"Prerelease", "HGSS Promos"},
	{"Prerelease", "Diamond and Pearl Promos"},
	{"Prerelease", "Nintendo Promos"},
	{"Prize Pack Series", "Prize Pack Series Cards"},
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

// pokemonPrintRE finds the wording of a print of its own the datastore does not
// hold: the last of the Base Set's time, and the stamped cards of a preview,
// "EX Crystal Guardians Sneak Preview".
var pokemonPrintRE = regexp.MustCompile(`\bCopyright\b|\bSneak (?:Peek|Preview)$`)

// pokemonPromoRE finds the wording of a promo a shop files under the set whose
// number it has, "Snorlax - 80/106 - Build-A-Bear Promo".
var pokemonPromoRE = regexp.MustCompile(`(?i)\bpromos?\b|\bnationals\b`)

// pokemonPromoSetRE finds the sets holding promos.
var pokemonPromoSetRE = regexp.MustCompile(`Promo|Exclusive|Miscellaneous|Championship|Jumbo|POP Series|Prize Pack|Kalos Starter Set|First Partner Pack|McDonald|Southern Islands|Trainer Kit|Trick or Trade`)

// pokemonLoud are the marks a shop does not leave out: a listing silent on
// one is of another printing, held by the datastore or not.
var pokemonLoud = []string{
	"cosmosholo", "energysymbolpattern", "holidaycalendar", "masterballpattern", "metalcard", "mirageholo", "pokeballpattern", "staff", "stamped", "waterwebholo",
}

// pokemonSaid are the stamps a shop words on a promo that has but one print of
// its number, where there is nothing to tell apart.
var pokemonSaid = []string{"cosmo", "league", "prerelease", "release", "sheen", "water"}

// pokemonMarks are the marks a wording stands for but does not spell.
var pokemonMarks = map[string]string{
	"stamp":        "stamped",
	"symbol":       "stamped",
	"cosmoholo":    "cosmosholo",
	"energysymbol": "energysymbolpattern",
	"league":       "pokemonleague leaguepromo",
	"staff":        "prerelease",
}

// stamped reports whether a printing has the stamps a listing names, and none
// a listing would name.
func (l listing) stamped(b *matcher.Backend, co *matcher.CardObject) bool {
	inPromos := pokemonPromoSetRE.MatchString(setName(b, co))
	ownPrint := func(word string) bool {
		// "EX Delta Species Promo" has the logo of its set stamped
		return pokemonPrintRE.MatchString(word) || !inPromos && strings.EqualFold(word, setName(b, co)+" Promo")
	}
	if slices.ContainsFunc(l.words, ownPrint) {
		return false
	}
	if len(co.PromoTypes) == 0 && !inPromos && slices.ContainsFunc(l.words, pokemonPromoRE.MatchString) {
		return false
	}
	said := slug(l.name + " " + strings.Join(l.words, " ") + " " + l.edition)
	for word, mark := range pokemonMarks {
		if strings.Contains(said, word) {
			said += " " + mark
		}
	}
	for _, mark := range co.PromoTypes {
		if slices.Contains(pokemonLoud, mark) && !strings.Contains(said, mark) && !onlyStar(b, co) {
			return false
		}
	}
	if l.edition == "Deck Exclusives" || setName(b, co) == "Deck Exclusives" {
		return true
	}
	known := words(co.Name + " " + setName(b, co) + " " + l.edition)
	marks := strings.Join(co.PromoTypes, "")
	if strings.Contains(marks, "stamped") || strings.Contains(marks, "anniversary") {
		marks += " symbol stamp"
	}
	if strings.HasPrefix(setName(b, co), "Trick or Trade") {
		marks += " stamped"
	}
	if strings.HasPrefix(setName(b, co), "POP Series") {
		// Their foil is of no other kind
		marks += "cosmosholo"
	}
	for _, word := range words(strings.Join(l.words, " ")) {
		if slices.Contains(pokemonSaid, word) && !toldApart(b, co, word) {
			continue
		}
		if slices.Contains(pokemonStamps, word) && !slices.Contains(known, word) && !strings.Contains(marks, word) {
			return false
		}
	}
	return true
}

// onlyStar reports whether a black star promo is the one print of its number,
// which a shop has no need to tell from another.
func onlyStar(b *matcher.Backend, co *matcher.CardObject) bool {
	set := b.Sets[co.SetCode]
	if !strings.Contains(set.Name, "Promo") {
		return false
	}
	prints := 0
	for _, card := range set.Cards {
		if sameNumber(card.Number, co.Number) && card.Name == co.Name {
			prints++
		}
	}
	return prints == 1
}

// toldApart reports whether a promo has a print of its number marked with a
// word, which makes it one to tell the prints apart by.
func toldApart(b *matcher.Backend, co *matcher.CardObject, word string) bool {
	set := b.Sets[co.SetCode]
	if !strings.Contains(set.Name, "Promo") {
		return true
	}
	return slices.ContainsFunc(set.Cards, func(card matcher.Card) bool {
		return sameNumber(card.Number, co.Number) && card.Name == co.Name && strings.Contains(strings.Join(card.PromoTypes, ""), word)
	})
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

var battleRE = regexp.MustCompile(`^Battle Academy: (\w+) Deck$`)

// battleAcademy finds the card of a Battle Academy deck: the shops number
// it by its place there, "Bug Catcher - 34", which the datastore has as the
// card's mark, "34 charizard".
func battleAcademy(b *matcher.Backend, l listing) (string, bool) {
	set, _ := b.GetSetByName("Battle Academy")
	for _, word := range l.words {
		deck := battleRE.FindStringSubmatch(word)
		if deck == nil || set == nil {
			continue
		}
		mark := strings.ToLower(deck[1])
		if !strings.Contains(l.number, "/") {
			mark = l.number + " " + mark
		}
		for _, card := range set.Cards {
			if card.Name == l.name && card.Watermark == mark {
				return card.UUID, true
			}
		}
		return "", true
	}
	return "", false
}
