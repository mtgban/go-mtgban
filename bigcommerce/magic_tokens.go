package bigcommerce

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
)

// tokenFace is one side of a token, "Shapeshifter (#22)".
type tokenFace struct {
	name, number string
}

// asideRE finds what a token's title has in brackets beside a number, "(Secret
// Lair - The Walking Dead)".
var asideRE = regexp.MustCompile(` *\([^()#]*\)`)

// misspeltTokens are the faces the shop names in ways of its own.
var misspeltTokens = map[string]string{
	"Braniac":                     "Brainiac",
	"Event: Rat King's Evolution": "Event: Rat King's Revolution",
	"Start Your Engines! // Max Speed Helper": "Start Your Engines! // Max Speed",
	"Ob Nixilis Emblem":                       "Ob Nixilis Reignited Emblem",
	"Ob Nixilis Reignited":                    "Ob Nixilis Reignited Emblem",
	"Sarkan, the Dragonspeaker":               "Sarkhan, the Dragonspeaker Emblem",
	"Tezzerret Emblem":                        "Tezzeret the Schemer Emblem",
	"The Capitoline Triad":                    "The Capitoline Triad Emblem",
	"The Ring Emblem":                         "The Ring // The Ring Tempts You",
}

// tokenFaces reads the sides in a token's title: "Kamigawa: Neon Dynasty -
// Spirit (#2) / Treasure Token".
func tokenFaces(title string) []tokenFace {
	name := asideRE.ReplaceAllString(title, "")
	before, after, found := cutLast(name, " - ")
	if found {
		name = after
		if strings.HasSuffix(before, "Emblem") {
			name += " Emblem"
		}
	}
	halves := strings.Split(name, "//")
	if len(halves) == 1 {
		halves = strings.Split(name, " / ")
	}
	var faces []tokenFace
	for _, half := range halves {
		var face tokenFace
		hash := hashRE.FindStringSubmatch(half)
		if hash != nil {
			face.number = strings.TrimLeft(hash[1], "0")
			half = hashRE.ReplaceAllString(half, "")
		}
		face.name, _ = cutGroups(half)
		face.name = strings.TrimSuffix(face.name, " Token")
		face.name = strings.TrimSuffix(face.name, " Foil")
		faces = append(faces, face)
	}
	return faces
}

// matchToken finds a token on the sheet of its set by its name and number. It
// answers nothing for a single one the sheet does not have.
func matchToken(b *matcher.Backend, l listing) (string, error) {
	set := magicSet(b, l)
	if set == nil {
		return "", nil
	}
	if len(l.faces) == 2 {
		return matchTokenPair(b, l, set)
	}

	face := l.faces[0]
	numbers := l.numbers
	if face.number != "" {
		numbers = append(slices.Clone(numbers), face.number)
	}
	var cards []matcher.Card
	for _, number := range numbers {
		cards = tokenCards(b, set, l, tokenFace{face.name, number})
		if len(cards) > 0 {
			break
		}
	}
	if len(cards) == 0 && face.number == "" {
		// Some codes count otherwise, which does not matter to a name the
		// sheet has once
		cards = slices.DeleteFunc(tokenCards(b, set, l, face), func(card matcher.Card) bool {
			return !l.sameTreatment(card)
		})
	}
	if len(cards) != 1 {
		return "", nil
	}
	cardID, err := b.MatchID(cards[0].UUID, l.foil)
	if err != nil {
		return "", err
	}
	return cardID, l.sameFoil(b, cardID)
}

// matchTokenPair finds a token of two sides. One the datastore does not have
// is left out without a line.
func matchTokenPair(b *matcher.Backend, l listing, set *matcher.Set) (string, error) {
	first, second := l.faces[0], l.faces[1]
	for _, name := range []string{first.name + " // " + second.name, second.name + " // " + first.name} {
		for _, number := range l.numbers {
			cards := tokenCards(b, set, l, tokenFace{name, number})
			if len(cards) == 1 {
				cardID, err := b.MatchID(cards[0].UUID, l.foil)
				if err != nil {
					return "", err
				}
				return cardID, l.sameFoil(b, cardID)
			}
		}
	}

	var pairs []string
	for _, a := range tokenCards(b, set, l, first) {
		for _, z := range tokenCards(b, set, l, second) {
			if !l.sameTreatment(a) || !l.sameTreatment(z) {
				continue
			}
			id := magic.MatchTokenPairingByUUIDs(b, a.UUID, z.UUID, l.foil)
			if id != "" && !slices.Contains(pairs, id) {
				pairs = append(pairs, id)
			}
		}
	}
	switch len(pairs) {
	case 0:
		key := [2]string{magic.NormalizeTokenFace(first.name), magic.NormalizeTokenFace(second.name)}
		slices.Sort(key[:])
		if b.TokenPairIDByBothNames[key] != "" {
			return "", fmt.Errorf("%w: no %s // %s like it on %s", errElsewhere, first.name, second.name, set.Code)
		}
		return "", matcher.ErrUnsupported
	case 1:
		return b.MatchID(pairs[0], l.foil)
	}
	return "", fmt.Errorf("%w: %s has %d of %s // %s", errAmbiguous, set.Code, len(pairs), first.name, second.name)
}

// tokenCards lists the cards of a sheet under the name of a face, and under
// its number where it has one. The words of the set can open the name, "Core
// 2021 Bird", and so can "Enchantment", or "Eldrane" where Eldraine is misspelt.
func tokenCards(b *matcher.Backend, set *matcher.Set, l listing, face tokenFace) []matcher.Card {
	opens := strings.Fields(strings.ToLower(l.edition + " Enchantment Eldrane"))
	name := face.name
	for {
		name = cmp.Or(misspeltTokens[name], name)
		var cards []matcher.Card
		for _, card := range set.Cards {
			_, indexed := b.UUIDs[card.UUID]
			if indexed && (face.number == "" || digits(card.Number) == digits(face.number)) && namesToken(card.Name, name) {
				cards = append(cards, card)
			}
		}
		word, rest, found := strings.Cut(name, " ")
		if len(cards) > 0 || !found || !slices.ContainsFunc(opens, func(open string) bool { return strings.Trim(open, ".:") == strings.ToLower(strings.Trim(word, ".:")) }) {
			return cards
		}
		name = rest
	}
}

// namesToken reads the name a face has for a card, where an emblem can go by
// the first word of its planeswalker's.
func namesToken(cardName, name string) bool {
	cardName = strings.TrimSuffix(cardName, " Token")
	if matcher.Equals(cardName, name) {
		return true
	}
	walker, found := strings.CutSuffix(name, " Emblem")
	first, _, _ := strings.Cut(cardName, " ")
	return found && strings.HasSuffix(cardName, " Emblem") && strings.TrimSuffix(first, ",") == walker
}

// sameTreatment reports whether a card is of the sheet of foils a listing
// names, which has numbers of its own.
func (l listing) sameTreatment(card matcher.Card) bool {
	words := strings.ToLower(strings.Join(l.words, " "))
	return strings.Contains(words, "surge") == slices.Contains(card.PromoTypes, magic.PromoTypeSurgeFoil)
}
