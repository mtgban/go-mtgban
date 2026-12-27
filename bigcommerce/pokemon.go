package bigcommerce

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/mtgban/go-mtgban/matcher"
)

var (
	// pokemonRE reads a card of a set, "XY Base Set 22/146 Pansear".
	pokemonRE = regexp.MustCompile(`^(.*?) ([A-Z]{0,4}\d+[a-z]?/[A-Z]{0,4}\d+) (.+)$`)

	// pokemonPromoRE reads one numbered on its own, "Sun & Moon Promo SM180
	// Stakataka".
	pokemonPromoRE = regexp.MustCompile(`^(.*?) ([A-Z]{2,4}\d+[a-z]?) (.+)$`)

	// pokemonEnergyRE reads an energy of the Mega Evolution series, "Mega
	// Evolution MEE 16 Basic Metal Energy".
	pokemonEnergyRE = regexp.MustCompile(`^(Mega Evolution MEE) (\d+) (.+)$`)

	// pokemonTailRE finds a number told again after the name, "Pikachu 01/30"
	// and "Black Belt's Training #219".
	pokemonTailRE = regexp.MustCompile(` ?#\d+$| \d+/\d+$`)

	// pokemonEraRE finds the series ahead of a set's name, "SM Guardians
	// Rising".
	pokemonEraRE = regexp.MustCompile(`^(?:BW|DP|EX|HS|HGSS|ME|PL|SM|SV|SWSH|XY) `)
)

func readPokemon(p product) (listing, error) {
	if !strings.HasPrefix(p.SKU, "PE-") {
		return listing{}, matcher.ErrUnsupported
	}
	m := pokemonRE.FindStringSubmatch(p.Name)
	if m == nil {
		m = pokemonPromoRE.FindStringSubmatch(p.Name)
	}
	energy := pokemonEnergyRE.FindStringSubmatch(p.Name)
	if energy != nil {
		m = energy
	}
	if m == nil {
		return listing{}, errUnread
	}
	number, total, _ := strings.Cut(m[2], "/")
	l := listing{edition: p.field("Pokémon Set"), rarity: p.field("Rarity"), numbers: []string{number}, total: total}
	if l.edition == "" || l.edition == "Energy Cards" || l.edition == "League Promo" || energy != nil ||
		strings.HasSuffix(m[1], "n Classic Collection") || strings.HasSuffix(m[1], "s Classic Collection") {
		// A shelf of several sets, or of another one, where the title has the
		// set
		l.edition = m[1]
	}
	name, groups := cutGroups(m[3])
	name = pokemonTailRE.ReplaceAllString(name, "")
	l.name = strings.NewReplacer("♀", " F", "♂", " M").Replace(cmp.Or(misspelt[matcher.GamePokemon][name], name))
	for _, word := range groups {
		word = strings.Join(strings.Fields(word), " ")
		// The datastore has the stamped cards of the store without the word
		word = strings.Replace(word, "Toys R Us Stamp", "Toys R Us", 1)
		switch strings.ToLower(word) {
		case "reverse holo":
			l.finish = "Reverse Holofoil"
		case "non-holo":
			l.finish = "Nonfoil"
		case "holo":
			l.finish = "Holofoil"
		case "male":
			l.name += " M"
		case "female":
			l.name += " F"
		default:
			if strings.Contains(word, "Non-Holo") {
				l.finish = "Nonfoil"
			}
			l.words = append(l.words, word)
		}
	}
	return l, nil
}

// pokemonSets are the sets the datastore has under another name.
var pokemonSets = map[string]string{
	"Black & White (Base Set)":            "Black and White",
	"BW Black & White (Base Set)":         "Black and White",
	"30th Celebration Classic Collection": "ME: 30th Celebration Classic Collection",
	"Celebrations Classic Collection":     "Celebrations: Classic Collection",
	"Classic Collection":                  "Trading Card Game Classic",
	"HeartGold & SoulSilver":              "HeartGold SoulSilver",
	"Mega Evolution MEE":                  "MEE: Mega Evolution Energies",
	"Mega Evolution Promo":                "ME: Mega Evolution Promo",
	"Scarlet & Violet Basic Energy":       "SVE: Scarlet & Violet Energies",
	"Generations - 20th Anniversary Set":  "Generations",
	"Scarlet & Violet Promo":              "SV: Scarlet & Violet Promo Cards",
	"Sun & Moon (Base Set)":               "SM Base Set",
	"Sun & Moon Promo":                    "SM Promos",
	"Sword & Shield Promo":                "SWSH: Sword & Shield Promo Cards",
	"XY (Base Set)":                       "XY Base Set",
	"XY Promo":                            "XY Promos",
}

// pokemonSet is the set of a listing, by the name the datastore has it under:
// "XY Break Point" is "XY - BREAKpoint", and "SM Team Up" "SM - Team Up".
func pokemonSet(b *matcher.Backend, edition string) *matcher.Set {
	// The lookup by name takes the nearest set, "Base Set" for "Black & White
	// (Base Set)", so only a name of its own is put to it
	if pokemonSets[edition] != "" {
		set, err := b.GetSetByName(pokemonSets[edition])
		if err != nil {
			return nil
		}
		return set
	}
	bare := slug(pokemonEraRE.ReplaceAllString(edition, ""))
	if bare == "" {
		return nil
	}
	var fits []*matcher.Set
	for _, code := range b.AllSets {
		name := b.Sets[code].Name
		_, tail, found := strings.Cut(name, ": ")
		if !found {
			_, tail, found = strings.Cut(name, " - ")
		}
		if slug(name) == bare || found && slug(tail) == bare {
			fits = append(fits, b.Sets[code])
		}
	}
	if len(fits) != 1 {
		return nil
	}
	return fits[0]
}

// leagueSet is where the datastore files the cards stamped for the leagues.
const leagueSet = "League & Championship Cards"

// prizePackSet has the cards of the leagues' prize packs, which the shop calls
// league promos too.
const prizePackSet = "Prize Pack Series Cards"

// professorSet has the cards of the Professor Program, league promos likewise.
const professorSet = "Professor Program Promos"

// matchPokemon finds a card in its set, or among the prints made for a product
// or an event where the title words one, which have the number of the set's.
func matchPokemon(b *matcher.Backend, l listing) (string, error) {
	set := pokemonSet(b, l.edition)
	wording := strings.Join(l.words, " ")
	var sets []*matcher.Set
	add := func(name string) {
		other, err := b.GetSetByName(name)
		if err == nil {
			sets = append(sets, other)
		}
	}
	if strings.Contains(wording, "Professor Program") {
		add(professorSet)
	}
	if strings.Contains(wording, "Prize Pack") {
		add(prizePackSet)
	} else if strings.Contains(wording, "League") {
		add(leagueSet)
	}
	number := l.numbers[0]
	// The datastore keeps a gallery apart from the set it came in
	switch strings.TrimRight(number, "0123456789") {
	case "SV":
		if strings.Contains(l.edition+wording, "Shining Fates") {
			add("Shining Fates: Shiny Vault")
		} else {
			add("Hidden Fates: Shiny Vault")
		}
	case "TG":
		if set != nil {
			add(set.Name + " Trainer Gallery")
		}
	case "GG":
		add("SWSH: Crown Zenith: Galarian Gallery")
	case "RC":
		if set != nil {
			add(set.Name + ": Radiant Collection")
		}
	}
	if set != nil {
		sets = append(sets, set)
	}
	if unicode.IsLower(rune(number[len(number)-1])) {
		add("Alternate Art Promos")
	}
	if len(l.words) > 0 || l.finish == "Nonfoil" || l.finish == "Holofoil" {
		add("Blister Exclusives")
		add("Deck Exclusives")
		add("Miscellaneous Cards & Products")
	}
	if set == nil && len(sets) == 0 {
		return "", fmt.Errorf("unknown set %q", l.edition)
	}
	var failed error
	for _, in := range sets {
		cardID, err := matchPokemonIn(b, l, in)
		if err == nil {
			return cardID, nil
		}
		failed = cmp.Or(failed, err)
	}
	return "", failed
}

// matchPokemonIn puts a listing to one set, with the total its number is out of
// first: the datastore has some totals wrong.
func matchPokemonIn(b *matcher.Backend, l listing, set *matcher.Set) (string, error) {
	if l.total != "" {
		cardID, err := matchPokemonNumber(b, l, set, l.numbers[0]+"/"+l.total)
		if err == nil {
			return cardID, nil
		}
	}
	return matchPokemonNumber(b, l, set, l.numbers[0])
}

func matchPokemonNumber(b *matcher.Backend, l listing, set *matcher.Set, number string) (string, error) {
	in := matcher.InputCard{
		Name:      l.name,
		Edition:   set.Name,
		Variation: number + " " + strings.Join(l.words, " "),
		Foil:      matcher.IsFoilFinish(matcher.FinishSlug(l.finish)),
		Finish:    l.finish,
	}
	cardID, err := b.Match(&in)
	var alias *matcher.AliasingError
	if errors.As(err, &alias) {
		var held []*matcher.CardObject
		for _, probe := range alias.Probe() {
			co, err := b.GetUUID(probe)
			if err == nil && co.SetCode == set.Code && l.isPokemon(b, co) {
				held = append(held, co)
			}
		}
		if len(held) != 1 {
			return "", alias
		}
		cardID, err = held[0].UUID, nil
	}
	if err != nil {
		return "", err
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	if co.SetCode != set.Code || !l.isPokemon(b, co) {
		return "", fmt.Errorf("%w: %s %s %q %q on %s %v", errElsewhere, l.edition, l.numbers[0], l.words, l.finish, co, co.PromoTypes)
	}
	run := strings.HasPrefix(co.Finish, "1stedition") || strings.HasPrefix(co.Finish, "unlimited")
	if run && prints(co) > 1 {
		// The shop does not say which print run it sells
		return "", matcher.ErrUnsupported
	}
	return cardID, nil
}

// isPokemon reports whether a printing has the number, the finish and the
// stamps of a listing.
func (l listing) isPokemon(b *matcher.Backend, co *matcher.CardObject) bool {
	number, _, _ := strings.Cut(co.Number, "/")
	listed := l.numbers[0]
	if number != "" && unicode.IsDigit(rune(number[0])) {
		// The datastore counts some promos without their series, "SVP001"
		listed = promoSeriesRE.ReplaceAllString(listed, "")
	}
	if !strings.EqualFold(trimZeros(number), trimZeros(listed)) || !l.stamped(b, co) {
		return false
	}
	switch l.finish {
	case "Reverse Holofoil":
		return co.Finish == "reverseholofoil"
	case "Nonfoil":
		return !matcher.IsFoilFinish(co.Finish)
	case "Holofoil":
		return matcher.IsFoilFinish(co.Finish) && co.Finish != "reverseholofoil"
	}
	return co.Finish != "reverseholofoil" || prints(co) == 1
}

// promoSeriesRE finds the series ahead of a promo's or an energy's number.
var promoSeriesRE = regexp.MustCompile(`^(?:SVP|MEP|EN)`)

// numberRE parts a number from the letters and the zeros ahead of it.
var numberRE = regexp.MustCompile(`^([A-Za-z]*)0*(\d.*)$`)

func trimZeros(number string) string {
	return numberRE.ReplaceAllString(number, "$1$2")
}

// pokemonStamps are the words making a card a printing of its own. The others
// a title has name its rarity, or the product it came in.
var pokemonStamps = []string{
	"america", "arena", "calendar", "center", "championship", "confetti", "cosmo", "cracked", "crosshatch", "cup", "europe",
	"jumbo", "league", "logo", "metal", "oceania", "place", "prerelease", "professor", "regional", "shatter", "sheen",
	"sparkle", "staff", "stamp", "symbol", "tinsel", "winner",
}

// pokemonLoud are the marks a title does not leave out, with the words that
// name each: one silent on them is of another printing.
var pokemonLoud = map[string][]string{
	"cosmosholo":          {"cosmo"},
	"crackediceholo":      {"cracked", "shatter"},
	"energysymbolpattern": {"energy"},
	"holidaycalendar":     {"calendar", "holiday"},
	"jumbo":               {"jumbo"},
	"masterballpattern":   {"master", "masterball"},
	"metalcard":           {"metal"},
	"pokeballpattern":     {"poke", "poké", "pokeball"},
	"staff":               {"staff"},
	"stamped":             {"stamp", "stamped"},
	"waterwebholo":        {"web", "waterweb"},
}

// stamped reports whether a printing has the stamps a listing names, and none
// a listing would name.
func (l listing) stamped(b *matcher.Backend, co *matcher.CardObject) bool {
	said := words(strings.Join(l.words, " "))
	marks := strings.Join(co.PromoTypes, " ")
	known := append(words(co.Name+" "+b.Sets[co.SetCode].Name), words(marks)...)
	switch b.Sets[co.SetCode].Name {
	case prizePackSet, professorSet:
		known = append(known, "league")
	case "Deck Exclusives":
		// The foil of the theme decks, which the shop calls shattered
		known = append(known, "shatter")
	}
	if co.HasPromoType("toysrus") {
		known = append(known, "cosmo", "logo")
	}
	for _, mark := range co.PromoTypes {
		if mark == "cosmosholo" && onlyPrint(b, co) {
			// Many a promo has no other print to tell it from
			continue
		}
		names, loud := pokemonLoud[mark]
		if loud && !slices.ContainsFunc(said, func(word string) bool { return slices.Contains(names, word) }) {
			return false
		}
	}
	return !slices.ContainsFunc(said, func(word string) bool {
		return slices.Contains(pokemonStamps, word) && !slices.Contains(known, word) && !strings.Contains(marks, word)
	})
}

// onlyPrint reports whether a promo is the one of its number.
func onlyPrint(b *matcher.Backend, co *matcher.CardObject) bool {
	set := b.Sets[co.SetCode]
	if !strings.Contains(set.Name, "Promo") {
		return false
	}
	count := 0
	for _, card := range set.Cards {
		if card.Number == co.Number {
			count++
		}
	}
	return count == 1
}

// words are the words of a wording in lower case, less a plural's s. The s
// after an apostrophe is a word of its own.
func words(s string) []string {
	fields := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for i, word := range fields {
		if len(word) > 1 {
			fields[i] = strings.TrimSuffix(word, "s")
		}
	}
	return fields
}
