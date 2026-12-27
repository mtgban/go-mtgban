package bigcommerce

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
)

// magicSKURE reads a product's code: "ME-MID-276C", where a foil past 999 has
// a letter for its hundreds, "ME-WOE-C78R" of 278, and a token a T. The foil
// of a token can have the letter for its tens, "ME-DRC-TB0" of 10.
var magicSKURE = regexp.MustCompile(`^M[EX]-([A-Z0-9]{3,4})-(T?)([A-J]?)(\d{1,4})([A-Z]*)$`)

// hashRE finds the number a basic land's title has, "Forest #411".
var hashRE = regexp.MustCompile(`#(\d+[a-z]?)`)

// tokenTitleRE finds the name in a token's title, "Commander Masters - Clue
// Token".
var tokenTitleRE = regexp.MustCompile(`^.+ - (.+?)(?: Token)?$`)

// guildKitRE finds what a guild kit's land has after its name, "Island (#27)
// Azorius Guild Kit - Island".
var guildKitRE = regexp.MustCompile(` \w+ Guild Kit - .+$`)

const promoShelf = "Promotional Cards"

func readMagic(p product) (listing, error) {
	title, edition, found := cutLast(p.Name, " | ")
	if !found {
		edition = p.field("Magic Set")
	}
	kind := p.field("Single Cards")
	if !strings.HasPrefix(p.SKU, "ME-") && !strings.HasPrefix(p.SKU, "MX-") {
		// Sealed products, dice and cards in other languages
		return listing{}, matcher.ErrUnsupported
	}
	if strings.Contains(kind, "Art Series") || edition == "" {
		return listing{}, matcher.ErrUnsupported
	}
	l := listing{edition: edition}
	l.name, l.words = cutGroups(title)
	l.name = flavorRE.ReplaceAllString(l.name, "")
	l.name = cmp.Or(misspelt[matcher.GameMagic][l.name], l.name)
	l.foil = slices.ContainsFunc(append([]string{kind}, l.words...), saysFoil)

	token := tokenTitleRE.FindStringSubmatch(l.name)
	if token != nil && strings.HasPrefix(kind, "Token") {
		l.name = token[1]
	}

	m := magicSKURE.FindStringSubmatch(p.SKU)
	reprint := strings.Contains(title, "The List Reprint")
	promo := m != nil && (strings.HasPrefix(m[5], "P") || m[5] == "AM")
	if m == nil || edition == promoShelf || promo || reprint {
		return l, nil
	}
	l.setCode = m[1]
	l.token = m[2] != "" || m[5] == "T"
	n, err := strconv.Atoi(m[4])
	if err != nil {
		return listing{}, err
	}
	switch {
	case m[5] == "T":
		// The older sets' count from 400
		if n > 400 {
			l.numbers = append(l.numbers, strconv.Itoa(n-400))
		}
		l.numbers = append(l.numbers, strconv.Itoa(n))
	case m[3] != "":
		unit := 100
		if len(m[4]) == 1 {
			unit = 10
		}
		l.numbers = []string{strconv.Itoa(int(m[3][0]-'A')*unit + n), strconv.Itoa(n)}
	case l.foil && len(m[4]) == 3 && n > 500:
		l.numbers = []string{strconv.Itoa(n - 500), strconv.Itoa(n)}
		if m[1] == "STA" && n > 600 {
			l.numbers = []string{strconv.Itoa(n - 600)}
		}
	default:
		l.numbers = []string{strconv.Itoa(n)}
	}

	hash := hashRE.FindStringSubmatch(title)
	if hash != nil {
		// Of the arts of a land some titles count from 1, and some codes
		// count the lettered ones on their own
		number := strings.TrimLeft(hash[1], "0")
		if digits(number) == number {
			l.numbers = append(l.numbers, number)
		} else {
			l.numbers = append([]string{number}, l.numbers...)
		}
		l.name = strings.TrimSpace(hashRE.ReplaceAllString(l.name, ""))
		l.words = slices.DeleteFunc(l.words, func(word string) bool { return strings.HasPrefix(word, "#") })
	}
	l.name = guildKitRE.ReplaceAllString(l.name, "")
	if l.token {
		l.name = strings.TrimPrefix(l.name, edition+" ")
	}
	return l, nil
}

// saysFoil reads a wording for a foil: "Foils (English)", "Surge Foil", but
// not "Variants - Non-Foil (English)".
func saysFoil(wording string) bool {
	wording = strings.ToLower(wording)
	return strings.Contains(wording, "foil") && !strings.Contains(wording, "non-foil")
}

// cutLast cuts a string around the last of a separator.
func cutLast(s, sep string) (before, after string, found bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+len(sep):], true
}

// matchMagic asks the matcher for the printing of a listing by the number its
// code has, where the set holds the card under it, and by its wording alone
// where the code counts otherwise.
func matchMagic(b *matcher.Backend, l listing) (string, error) {
	wording := strings.Join(l.words, " ")
	in := matcher.InputCard{Name: l.name, Edition: l.edition, Variation: wording, Foil: l.foil}
	set := magicSet(b, l)
	if set == nil {
		cardID, err := b.Match(&in)
		if err != nil {
			return "", err
		}
		return cardID, l.sameFoil(b, cardID)
	}

	held := b.MatchInSet(l.name, set.Code)
	bare, found := strings.CutSuffix(l.name, " Token")
	if l.token && found && len(held) == 0 {
		// Few tokens have the word in their name
		in.Name = bare
		held = b.MatchInSet(bare, set.Code)
	}
	number := ""
	for _, try := range l.numbers {
		if slices.ContainsFunc(held, func(card matcher.Card) bool { return digits(card.Number) == digits(try) }) {
			number = try
			break
		}
	}
	in.Edition = set.Name
	in.Variation = strings.TrimSpace(number + " " + wording)
	cardID, err := b.Match(&in)
	if err != nil {
		return "", err
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	// The thick copies of a deck's commander are a set of their own
	display := strings.Contains(wording, "Display Commander") && co.SetCode == "O"+set.Code
	if co.SetCode != set.Code && !display || number != "" && digits(co.Number) != digits(number) {
		return "", fmt.Errorf("%w: %s %s on %s", errElsewhere, set.Code, number, co)
	}
	// A token's number is the real one, however the name is spelled
	if l.token && !slices.ContainsFunc(l.numbers, func(try string) bool { return digits(try) == digits(co.Number) }) {
		return "", fmt.Errorf("%w: token %q on %s", errElsewhere, l.numbers, co)
	}
	// A dagger marks a misprint, which the shop would name
	if wording == "" && strings.HasSuffix(co.Number, "†") {
		return "", fmt.Errorf("%w: %s %s on %s", errElsewhere, set.Code, number, co)
	}
	held = slices.DeleteFunc(held, func(card matcher.Card) bool { return strings.HasSuffix(card.Number, "†") })
	// Left to the wording, which the matcher refuses where it tells nothing
	if number == "" && wording == "" && len(held) > 1 {
		return "", fmt.Errorf("%w: %s holds %d and none under %q", errAmbiguous, set.Code, len(held), l.numbers)
	}
	return cardID, l.sameFoil(b, cardID)
}

// sameFoil refuses the plain copy of a card a listing has in foil. A foil the
// shop does not call one is of a card with no other copy.
func (l listing) sameFoil(b *matcher.Backend, cardID string) error {
	co, err := b.GetUUID(cardID)
	if err != nil {
		return err
	}
	if l.foil && !matcher.IsFoilFinish(co.Finish) {
		return fmt.Errorf("%w: a foil on %s", errElsewhere, co)
	}
	return nil
}

// magicSet is the set of a listing's code, nil where the datastore has no
// cards under it: those of Mystery Booster are filed in The List.
func magicSet(b *matcher.Backend, l listing) *matcher.Set {
	code := l.setCode
	if l.token {
		code = magic.SetTokenSetCode(b, code)
	}
	set, err := b.GetSet(code)
	if err != nil || len(set.Cards) == 0 {
		return nil
	}
	return set
}
