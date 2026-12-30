package bigcommerce

import (
	"cmp"
	"errors"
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
var magicSKURE = regexp.MustCompile(`^M[EX]-([A-Z0-9]{3,4})-(T?)([A-J]?)(\d{1,5})([A-Z]*)$`)

// hashRE finds the number a basic land's title has, "Forest #411".
var hashRE = regexp.MustCompile(`#(\d+[a-z]?)`)

// tokenTitleRE finds the name in a token's title, "Commander Masters - Clue
// Token".
var tokenTitleRE = regexp.MustCompile(`^.+ - (.+?)(?: Token)?$`)

// guildKitRE finds what a guild kit's land has after its name, "Island (#27)
// Azorius Guild Kit - Island".
var guildKitRE = regexp.MustCompile(` \w+ Guild Kit( -)? .+$`)

// planeRE finds what the title of an oversized card opens with.
var planeRE = regexp.MustCompile(`^(Plane|Phenomenon|Scheme) -\s*`)

// conditionRE finds a grade in a title, "(foil) - Condition: Mint / Near Mint".
var conditionRE = regexp.MustCompile(` - Condition: [^|]*[^| ]`)

// lightsRE finds the lit numbers of an attraction, "Centrifuge (3/6)".
var lightsRE = regexp.MustCompile(`\(\d(/\d)+\)`)

// notCardRE finds what is sold beside the cards. The substitutes stand in for
// a double-faced card in a deck.
var notCardRE = regexp.MustCompile(`Front Summary Card|Code Card|Punch Card|Checklist Card|Substitute Card|Double-Faced (Token #|Helper Card)|^Guild Token - `)

const promoShelf = "Promotional Cards"

func readMagic(p product) (listing, error) {
	title, edition, found := cutLast(conditionRE.ReplaceAllString(p.Name, ""), " | ")
	if !found {
		edition = p.field("Magic Set")
	}
	kind := p.field("Single Cards")
	if !strings.HasPrefix(p.SKU, "ME-") && !strings.HasPrefix(p.SKU, "MX-") {
		// Sealed products, dice and cards in other languages
		return listing{}, matcher.ErrUnsupported
	}
	if strings.Contains(kind, "Art Series") || edition == "" || notCardRE.MatchString(title) {
		return listing{}, matcher.ErrUnsupported
	}
	l := listing{edition: edition}
	plane := planeRE.MatchString(title)
	l.name, l.words = cutGroups(planeRE.ReplaceAllString(title, ""))
	l.name = flavorRE.ReplaceAllString(l.name, "")
	l.name = cmp.Or(misspelt[matcher.GameMagic][title], misspelt[matcher.GameMagic][l.name], l.name)
	l.foil = slices.ContainsFunc(append([]string{kind}, l.words...), saysFoil)

	token := tokenTitleRE.FindStringSubmatch(l.name)
	if token != nil && strings.HasPrefix(kind, "Token") {
		l.name = token[1]
	}

	m := magicSKURE.FindStringSubmatch(p.SKU)
	reprint := strings.Contains(title, "The List Reprint")
	promo := m != nil && !plane && (strings.HasPrefix(m[5], "P") || m[5] == "AM")
	if edition == promoShelf {
		l.name = strings.TrimPrefix(l.name, "GURU ")
		l.filed = promoSet(title, p.SKU)
	}
	if reprint && m != nil && m[3] == "" {
		l.filed = "PLST"
		l.numbers = []string{m[1] + "-" + strings.TrimLeft(m[4], "0")}
	}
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
	case plane && slices.Contains([]string{"ARC", "HOP", "PC2"}, m[1]):
		l.setCode = "O" + m[1]
		if len(l.words) > 0 {
			l.setCode = "DCI"
		}
		l.numbers = []string{strconv.Itoa(n - 800)}
	case m[5] == "O":
		l.setCode = "O" + m[1]
		l.numbers = []string{strconv.Itoa(n - 700), strconv.Itoa(n - 800)}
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

	letter := ""
	switch {
	case m[1] == "UNF" && !l.token && m[5] != "" && lightsRE.MatchString(title):
		letter = m[5][len(m[5])-1:]
	case strings.Contains(title, "Neon Ink") && len(m[5]) == 2:
		letter = m[5][:1]
	}
	if letter != "" {
		l.numbers = []string{digits(l.numbers[0]) + strings.ToLower(letter)}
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

// promoSet is the set the datastore files a promo in, by the event in its
// title. A yearly one takes the year from the code, "ME-016-GOB".
func promoSet(title, sku string) string {
	_, code, _ := strings.Cut(sku, "-")
	code, _, _ = strings.Cut(code, "-")
	for _, promo := range []struct{ words, set string }{
		{"Promo Pack", "P" + code},
		{"World Magic Cup", "WMC"},
		{"Worlds", "PWOR"},
		{"Pro Tour", "PPRO"},
		{"PTQ", "PPRO"},
		{"Players Tour", "PPRO"},
		{"Guru", "PGRU"},
		{"2017 Gift Pack", "G17"},
		{"HASCON", "H17"},
		{"GP Promo", "PGPX"},
		{"Fat Pack", "PMEI"},
		{"MagicFest", "PF" + strings.TrimPrefix(code, "0")},
		{"FNM", "F" + strings.TrimPrefix(code, "0")},
	} {
		if strings.Contains(title, promo.words) {
			return promo.set
		}
	}
	return ""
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

// matchMagic asks the matcher for the printing of a listing, and settles what
// it refuses by the one card the listing's set has under its name and number.
func matchMagic(b *matcher.Backend, l listing) (string, error) {
	cardID, err := matchWorded(b, l)
	if err == nil || errors.Is(err, matcher.ErrUnsupported) || l.token {
		return cardID, err
	}
	only, found := l.onlyCard(b)
	if !found {
		return "", err
	}
	return only, l.sameFoil(b, only)
}

// onlyCard finds the one card a listing can be in the set it is filed in.
func (l listing) onlyCard(b *matcher.Backend) (string, bool) {
	held := b.MatchInSet(l.name, cmp.Or(l.filed, l.setCode))
	if l.setCode == "MB1" {
		held = b.MatchInSet(l.name, "PLST")
	}
	held = slices.DeleteFunc(held, func(card matcher.Card) bool {
		_, indexed := b.UUIDs[card.UUID]
		return !indexed || strings.HasSuffix(card.Number, "†") ||
			slices.Contains(card.PromoTypes, magic.PromoTypeSChineseAltArt) ||
			l.setCode == "MB1" && laterThanMB1(b, card)
	})
	for _, same := range []func(number, try string) bool{
		func(number, try string) bool { return number == try },
		func(number, try string) bool { return digits(number) == digits(try) },
	} {
		for _, try := range l.numbers {
			under := slices.DeleteFunc(slices.Clone(held), func(card matcher.Card) bool { return !same(card.Number, try) })
			if len(under) > 0 {
				held = under
				break
			}
		}
	}
	if len(held) != 1 {
		return "", false
	}
	cardID, err := b.MatchID(held[0].UUID, l.foil)
	return cardID, err == nil
}

// laterThanMB1 is a card of The List whose own set came out after Mystery
// Booster, which cannot have it.
func laterThanMB1(b *matcher.Backend, card matcher.Card) bool {
	code, _, _ := strings.Cut(card.Number, "-")
	set, err := b.GetSet(code)
	return err != nil || set.ReleaseDate > "2019-11-07"
}

// matchWorded asks the matcher by the number the code has, where the set
// holds the card under it, and by the wording alone where the code counts
// otherwise.
func matchWorded(b *matcher.Backend, l listing) (string, error) {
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
	_, worded := magic.VariantsTable[set.Name][l.name][strings.ToLower(wording)]
	if worded {
		in.Variation = wording
		number = ""
	}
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
