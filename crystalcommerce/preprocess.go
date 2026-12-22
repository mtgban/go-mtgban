package crystalcommerce

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// listing is a product's name taken apart.
type listing struct {
	name    string
	edition string
	number  string
	// words are what tells a printing from the others, "Extended Art".
	words  []string
	finish string

	foreign, signed bool
}

var (
	errAmbiguous = errors.New("several printings fit")
	errElsewhere = errors.New("landed on another printing")

	// Not the one in "Mr.3(Galdino)"
	bracketRE = regexp.MustCompile(`(?:^|\s+)\(([^()]*)\)`)

	// "143/219", "R06a", "OP03-003", "SDY-024", "TG26/TG30" and "4/DIS"
	numberRE = regexp.MustCompile(`^(?:[A-Z0-9]{1,5}-)?[A-Z]{0,5}\d{1,4}[a-z]?\*?(?:/[A-Z]{0,5}\d*[A-Z]*)?$|^[A-Z0-9]{3,5}-EN[A-Z]*\d*$`)

	// The number a shop gives a copy it sells from a photo, "#9465"
	copyRE = regexp.MustCompile(`^#\d+$`)

	// The name's color on a card sold in several, "Zubaba Knight - Red"
	colorRE = regexp.MustCompile(`^(?:Red|Blue|Green|Purple|Yellow|Gold|Silver|Bronze)$`)

	// "BGS 9.5", "Crimped", "PRINT ERROR"
	oneOffRE = regexp.MustCompile(`^(?:(?:BGS|CGC|PSA|SGC) \d|(?i:crimped|miscut|misprint|print error)$)`)

	setNumberRE = regexp.MustCompile(` \(Set \d+\)$`)

	foreignRE = regexp.MustCompile(`\b(?:Japanese|Korean|Chinese|German|French|Italian|Spanish|Portuguese|Russian)\b`)
)

// finishes are the closing words naming one, and what TCGplayer calls it. A
// bare foil is any the card is sold in.
var finishes = map[string]string{
	"Foil":              "Foil",
	"Cold Foil":         "Cold Foil",
	"Holofoil":          "Holofoil",
	"Holo Foil":         "Holofoil",
	"Reverse Holo":      "Reverse Holofoil",
	"Reverse Holofoil":  "Reverse Holofoil",
	"1st Edition":       "1st Edition",
	"Unlimited Edition": "Unlimited",
	"Unlimited":         "Unlimited",
	"Limited Edition":   "Limited",
	"Limited":           "Limited",
}

// readListing takes a name apart at its dashes: "Dr. Facilier - Remarkable
// Gentleman - 39/204 - Rare - Cold Foil" and "Park Heights Pegasus -
// Extended Art - Foil".
func readListing(game matcher.Game, p product) listing {
	l := listing{edition: setNumberRE.ReplaceAllString(p.category, "")}
	l.foreign = foreignRE.MatchString(p.name + " " + p.category)

	parts := strings.Split(p.name, " - ")
	// The name runs to the number, or in Magic to the first dash
	end := 1
	if game != matcher.GameMagic {
		end = len(parts)
		for i, part := range parts {
			if i > 0 && numberRE.MatchString(strings.TrimSpace(bracketRE.ReplaceAllString(part, ""))) {
				end = i
				break
			}
		}
	}
	l.name = strings.Join(parts[:end], " - ")
	if game == matcher.GamePokemon {
		l.name = strings.Replace(l.name, " Tag Team GX", " GX", 1)
		l.name = megaRE.ReplaceAllString(l.name, "M $1 EX")
	}
	for _, m := range bracketRE.FindAllStringSubmatch(l.name, -1) {
		l.addWord(m[1])
	}
	l.name = strings.TrimSpace(bracketRE.ReplaceAllString(l.name, ""))
	color := strings.LastIndex(l.name, " - ")
	if game == matcher.GameYuGiOh && color > 0 && colorRE.MatchString(l.name[color+3:]) {
		l.addWord(l.name[color+3:])
		l.name = l.name[:color]
	}
	for _, part := range parts[end:] {
		for _, m := range bracketRE.FindAllStringSubmatch(part, -1) {
			l.addWord(m[1])
		}
		l.addWord(bracketRE.ReplaceAllString(part, ""))
	}
	if game == matcher.GamePokemon && l.finish == "1st Edition" && slices.ContainsFunc(l.words, func(word string) bool { return pokemonFinish(word) == "Holofoil" }) {
		l.finish = "1st Edition Holofoil"
	}
	if game == matcher.GamePokemon && basicEnergyRE.MatchString(l.name) {
		// A set numbers its own energies without
		l.number = strings.TrimPrefix(l.number, "SVE")
	}
	if game == matcher.GamePokemon && l.finish == "" {
		for _, word := range l.words {
			l.finish = cmp.Or(pokemonFinish(word), l.finish)
			if l.finish == "" && word == "Shadowless Edition" {
				l.finish = "Unlimited"
			}
		}
	}
	return l
}

func (l *listing) addWord(word string) {
	word = strings.TrimSpace(word)
	finish, found := finishes[word]
	switch {
	case word == "" || copyRE.MatchString(word):
	case found:
		l.finish = finish
	case l.number == "" && numberRE.MatchString(word):
		l.number = word
	case word == l.number || word == l.edition:
	default:
		l.signed = l.signed || word == "Signed" || word == "Autographed"
		l.words = append(l.words, word)
	}
}

// readVariant is the condition of a variant, and whether it is in English.
func readVariant(description string) (mtgban.Condition, bool, error) {
	grade, language, _ := strings.Cut(description, ", ")
	grade = strings.Replace(grade, "NM-Mint", "NM", 1)
	cond, err := mtgban.ParseCondition(grade)
	return cond, language == "" || strings.HasPrefix(language, "English"), err
}

// match finds the printing of a listing.
func match(b *matcher.Backend, l listing) (string, error) {
	// The price of a graded or misprinted copy is not the card's
	if slices.ContainsFunc(l.words, oneOffRE.MatchString) {
		return "", matcher.ErrUnsupported
	}
	if b.Game == matcher.GameMagic {
		return matchMagic(b, l)
	}
	return matchGame(b, l)
}

// matchGame leaves a listing of any game but Magic to the matcher, settles
// what it finds several of and checks what it lands on.
func matchGame(b *matcher.Backend, l listing) (string, error) {
	if insertRE.MatchString(l.name) {
		return "", matcher.ErrUnsupported
	}
	if l.number == "" {
		return "", fmt.Errorf("no number in %q", l.name)
	}
	named := []string{cmp.Or(editions[b.Game][l.edition], l.edition)}
	switch b.Game {
	case matcher.GamePokemon:
		named = pokemonEditions(l)
	case matcher.GameOnePiece:
		for _, word := range l.words {
			m := releaseRE.FindStringSubmatch(word)
			if m != nil {
				named = []string{m[1] + " Release Event Cards"}
			}
		}
	}

	var failed error
	for _, edition := range named {
		cardID, err := matchIn(b, l, edition)
		if err == nil {
			return cardID, nil
		}
		failed = cmp.Or(failed, err)
	}
	return "", failed
}

// matchIn finds the printing of a listing in one of the sets it can be of.
func matchIn(b *matcher.Backend, l listing, edition string) (string, error) {
	in := matcher.InputCard{
		Name:      l.name,
		Edition:   edition,
		Variation: l.number + " " + strings.Join(l.words, " "),
		Foil:      matcher.IsFoilFinish(matcher.FinishSlug(l.finish)),
	}
	// A bare foil is any the card is sold in
	if l.finish != "Foil" {
		in.Finish = l.finish
	}
	cardID, err := b.Match(&in)
	var aliasing *matcher.AliasingError
	if errors.As(err, &aliasing) {
		held := settleGame(b, l, edition, aliasing.Probe())
		if len(held) == 1 {
			cardID, err = held[0].UUID, nil
		}
	}
	if err != nil {
		return "", err
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	// A Pokemon promo has the number of the card it reprints
	set, _ := b.GetSetByName(edition)
	elsewhere := b.Game == matcher.GamePokemon && set != nil && set.Code != co.SetCode
	if elsewhere || !l.agrees(b, co) {
		return "", fmt.Errorf("%w: %q %q on %s", errElsewhere, l.words, l.finish, co)
	}
	return cardID, nil
}

// settleGame narrows the printings the matcher could not tell apart to those
// that agree with the listing, then to its set and rarity. A later print run
// is one only where the listing says so.
func settleGame(b *matcher.Backend, l listing, edition string, cardIDs []string) []*matcher.CardObject {
	var held []*matcher.CardObject
	for _, cardID := range cardIDs {
		co, err := b.GetUUID(cardID)
		if err == nil && l.agrees(b, co) {
			held = append(held, co)
		}
	}
	held = keep(held, func(co *matcher.CardObject) bool {
		name := setName(b, co)
		return !slices.ContainsFunc([]string{"Reprint", "25th Anniversary"}, func(run string) bool {
			return strings.Contains(name, run) && !strings.Contains(l.edition, run)
		})
	})
	set, _ := b.GetSetByName(edition)
	if set != nil {
		held = keep(held, func(co *matcher.CardObject) bool { return co.SetCode == set.Code })
	}
	return keep(held, func(co *matcher.CardObject) bool { return slices.Contains(l.words, b.RarityLabel(co.Rarity)) })
}

// agrees reports whether a printing has the number and finish of a listing,
// which the matcher passes over where the set has no such card.
func (l listing) agrees(b *matcher.Backend, co *matcher.CardObject) bool {
	if !sameNumber(co.Number, l.number) || b.Game == matcher.GamePokemon && !l.stamped(b, co) {
		return false
	}
	said := matcher.FinishSlug(l.finish)
	first := strings.HasPrefix(co.Finish, "1stedition")
	switch {
	case said == "1steditionholofoil":
		return co.Finish == said
	case said == "1stedition":
		return first
	case said == "limited":
		// The datastore calls some promos of one run unlimited
		return co.Finish == said || !first && !severalFinishes(b, co)
	case strings.HasPrefix(said, "unlimited"):
		return !first && co.Finish != "limited"
	case said != "" && matcher.IsFoilFinish(said) != matcher.IsFoilFinish(co.Finish):
		return false
	}
	// A card of one foil has it called either
	reverse := co.Finish == "reverseholofoil"
	return reverse == (said == "reverseholofoil") || !severalFinishes(b, co)
}

// severalFinishes reports whether a printing is sold in another finish too.
func severalFinishes(b *matcher.Backend, co *matcher.CardObject) bool {
	for _, foil := range []bool{false, true} {
		cardID, err := b.MatchID(co.UUID, foil)
		if err == nil && cardID != co.UUID {
			return true
		}
	}
	for _, cardID := range co.FoilUUIDs {
		if cardID != co.UUID {
			return true
		}
	}
	return false
}

// releaseRE finds the set of a One Piece release event, "Wings of the Captain
// Pre-release Promo".
var releaseRE = regexp.MustCompile(`^(.+) Pre-release Promo$`)

// insertRE finds what comes in a pack and is no card.
var insertRE = regexp.MustCompile(`^DON!!`)

// editions are the names the shops give a set the datastore calls otherwise.
var editions = map[matcher.Game]map[string]string{
	matcher.GameMagic: {
		"Commander: AFR":                                "Forgotten Realms Commander",
		"Foundations - Jumpstart":                       "Foundations Jumpstart",
		"Promo: Ugin's Fate":                            "Ugin's Fate",
		"The Hobbit: Eternal Legal":                     "The Hobbit Eternal",
		"Universes Beyond: LOTR: Tales of Middle-earth": "The Lord of the Rings: Tales of Middle-earth",
	},
	matcher.GameOnePiece: {
		"One Piece Promos": "One Piece Promotion Cards",
		"Starter Deck 10: Ultra Deck: The Three Captains": "Ultra Deck The Three Captains",
	},
	matcher.GamePokemon: {
		"Celebrations Core Set":    "Celebrations",
		"BW Promos":                "Black and White Promos",
		"DP Promos":                "Diamond and Pearl Promos",
		"MEP Black Star Promos":    "ME: Mega Evolution Promo",
		"Pokemon Oversized Promos": "Jumbo Cards",
		"SV Black Star Promos":     "SV: Scarlet & Violet Promo Cards",
		"SWSH Black Star Promos":   "SWSH: Sword & Shield Promo Cards",
		"WoTC Promos":              "WoTC Promo",
	},
	matcher.GameRiftbound: {
		"Riftbound Organized Play Promos": "Riftbound Organized Play Promotional Cards",
		"Riftbound Promos":                "Riftbound Promotional Cards",
	},
}

// slug spells a wording the way the datastore spells a promo type.
func slug(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, s)
}

func setName(b *matcher.Backend, co *matcher.CardObject) string {
	set, err := b.GetSet(co.SetCode)
	if err != nil {
		return ""
	}
	return set.Name
}

// keep drops the printings failing a test some of them pass.
func keep(held []*matcher.CardObject, test func(*matcher.CardObject) bool) []*matcher.CardObject {
	if !slices.ContainsFunc(held, test) {
		return held
	}
	return slices.DeleteFunc(held, func(co *matcher.CardObject) bool { return !test(co) })
}

// partsRE parts a number from its set and the zeros ahead of it.
var partsRE = regexp.MustCompile(`^(.*?)0*(\d+)([A-Za-z]?\*?)$`)

// sameNumber compares two numbers past their padding, and past the set where
// one of them leaves it out.
func sameNumber(number, listed string) bool {
	number, _, _ = strings.Cut(strings.TrimSuffix(number, "★"), "/")
	listed, _, _ = strings.Cut(listed, "/")
	a, z := partsRE.FindStringSubmatch(number), partsRE.FindStringSubmatch(listed)
	if a == nil || z == nil {
		return strings.EqualFold(number, listed)
	}
	if !strings.EqualFold(a[2]+a[3], z[2]+z[3]) {
		return false
	}
	return a[1] == "" || z[1] == "" || strings.EqualFold(a[1], z[1])
}
