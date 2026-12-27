package bigcommerce

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// listing is what a product says of the card it sells.
type listing struct {
	name    string
	edition string
	rarity  string

	// setCode and numbers are read off the product's code, which has a foil
	// 500 past its number: both readings of one are here.
	setCode string
	numbers []string

	// total is how many cards the set of a Pokemon card numbers.
	total string

	// words are the parts of the title telling printings apart.
	words []string

	token  bool
	foil   bool
	finish string
}

var (
	errUnread    = errors.New("unread listing")
	errAmbiguous = errors.New("ambiguous listing")
	errElsewhere = errors.New("landed on another printing")
)

// groupRE finds the parts of a title in parentheses.
var groupRE = regexp.MustCompile(`\s*\(([^()]*)\)`)

// flavorRE finds the name a card also goes by, "[Minas Morgul]".
var flavorRE = regexp.MustCompile(`\s*\[([^\[\]]*)\]`)

// conditions are the grades of a British shop: "Excellent" is what others
// call lightly played, and "Good" played.
var conditions = map[string]mtgban.Condition{
	"Mint/Near Mint": mtgban.NM,
	"Excellent":      mtgban.SP,
	"Good":           mtgban.MP,
	"Heavily Played": mtgban.HP,
	"Poor":           mtgban.PO,
}

func condition(grade string) (mtgban.Condition, error) {
	cond, found := conditions[strings.ReplaceAll(grade, " / ", "/")]
	if !found {
		return "", fmt.Errorf("%w: %q", mtgban.ErrInvalidCondition, grade)
	}
	return cond, nil
}

// misspelt are the names the shop spells in ways of its own.
var misspelt = map[matcher.Game]map[string]string{
	matcher.GameMagic: {
		"Carnage Alter":            "Carnage Altar",
		"Khalni Heart Expedtion":   "Khalni Heart Expedition",
		"Nemsis Trap":              "Nemesis Trap",
		"Quest for Ancient Screts": "Quest for Ancient Secrets",
		"Quest of the Gemblades":   "Quest for the Gemblades",
	},
	matcher.GameLorcana: {
		"Abu - Bold Henchman":       "Abu - Bold Helmsman",
		"Mad Hatter,Sinister Host":  "Mad Hatter - Sinister Host",
		"Mattias - Arendelle Guard": "Mattias - Arendelle General",
	},
	matcher.GamePokemon: {
		"Amonguss":        "Amoonguss",
		"Dewpidier":       "Dewpider",
		"Duoblade":        "Doublade",
		"Farfetche'd":     "Farfetch'd",
		"Flaafy":          "Flaaffy",
		"Flecthinder":     "Fletchinder",
		"Formantis":       "Fomantis",
		"Meinfoo":         "Mienfoo",
		"Patat":           "Patrat",
		"Tool Retriver":   "Tool Retriever",
		"Unit Energy GFW": "Unit Energy GRW",
	},
}

func readListing(game matcher.Game, p product) (listing, error) {
	language := p.field("Language")
	if language != "" && language != "English" {
		return listing{}, matcher.ErrUnsupported
	}
	switch game {
	case matcher.GameMagic:
		return readMagic(p)
	case matcher.GameLorcana:
		return readLorcana(p)
	case matcher.GamePokemon:
		return readPokemon(p)
	case matcher.GameYuGiOh:
		return readYuGiOh(p)
	}
	return listing{}, matcher.ErrUnsupported
}

// cutGroups takes the parenthesized parts off a title.
func cutGroups(title string) (string, []string) {
	var groups []string
	for _, m := range groupRE.FindAllStringSubmatch(title, -1) {
		groups = append(groups, strings.TrimSpace(m[1]))
	}
	return strings.TrimSpace(groupRE.ReplaceAllString(title, "")), groups
}

func match(b *matcher.Backend, l listing) (string, error) {
	switch b.Game {
	case matcher.GameMagic:
		return matchMagic(b, l)
	case matcher.GamePokemon:
		return matchPokemon(b, l)
	}
	return matchGame(b, l)
}

// digits reads the number a collector number is ordered by.
func digits(number string) string {
	start := strings.IndexAny(number, "0123456789")
	if start < 0 {
		return ""
	}
	number = number[start:]
	end := strings.IndexFunc(number, func(r rune) bool { return r < '0' || r > '9' })
	if end >= 0 {
		number = number[:end]
	}
	n, err := strconv.Atoi(number)
	if err != nil {
		return ""
	}
	return strconv.Itoa(n)
}
