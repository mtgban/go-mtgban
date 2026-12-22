package crystalcommerce

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// letteredRE finds a championship deck's basic land told by a letter, "Tempest
// B", where the datastore numbers its arts.
var letteredRE = regexp.MustCompile(`^(?:Tempest|\d+th Edition) [A-D]$`)

// frames are the wordings of a frame that is not the plain one.
var frames = []string{"Alternate Art", "Borderless", "Dungeon Module", "Extended Art", "Showcase"}

// artRE finds the letter telling two arts apart, "(a) - (red whip)".
var artRE = regexp.MustCompile(`^[ab]$`)

// matchMagic leaves the wording to the matcher, then settles what it finds
// several of and checks the frame it lands on.
func matchMagic(b *matcher.Backend, l listing) (string, error) {
	if l.edition == "Artist Proof" {
		return "", matcher.ErrUnsupported
	}
	if slices.ContainsFunc(l.words, letteredRE.MatchString) {
		return "", fmt.Errorf("%w: %q", errAmbiguous, l.words)
	}
	wording := strings.Join(l.words, " ")
	if len(l.words) == 2 && artRE.MatchString(l.words[0]) {
		// What the art shows is no wording the matcher knows
		wording = l.words[0]
	}
	in := matcher.InputCard{
		Name:      l.name,
		Edition:   setNamed(b.Game, l.edition),
		Variation: strings.TrimSpace(l.number + " " + wording),
		Foil:      l.finish != "",
	}
	if slices.ContainsFunc(l.words, func(word string) bool { return strings.Contains(word, "Grand Prix") }) {
		// Its shelf holds MagicFest's too
		in.Edition = "Grand Prix Promos"
	}
	edition := in.Edition
	cardID, err := b.Match(&in)
	var aliasing *matcher.AliasingError
	if errors.As(err, &aliasing) {
		held := settle(b, l, edition, aliasing.Probe())
		if len(held) != 1 {
			return "", err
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
	if astray(b, edition, co) {
		return "", fmt.Errorf("%w: %q is no set of %s", errElsewhere, edition, co)
	}
	if len(l.words) == 0 && l.number == "" && sister(b, edition, co) {
		return "", fmt.Errorf("%w: %q for %s", errAmbiguous, edition, co)
	}
	if co.HasPromoType("prerelease") && slices.Contains(l.words, "Media Promo") {
		return "", fmt.Errorf("%w: %q on %s", errElsewhere, l.words, co)
	}
	return reframe(b, l, co)
}

// mixedRE finds the shelves holding cards of any set.
var mixedRE = regexp.MustCompile(`(?i)\bpromos?\b|pre-?release|\bFNM\b|friday night|mystery booster|the list\b|judge|gateway|shooting star|\bmisc|promotional|universes beyond|planeswalker deck`)

// astray reports whether a printing is of a set that a shelf does not name.
// The matcher takes a name it does not know for no name at all, and finds the
// card in any set that has it alone.
func astray(b *matcher.Backend, shelf string, co *matcher.CardObject) bool {
	_, err := b.GetSetByName(shelf)
	if err == nil || mixedRE.MatchString(shelf) {
		return false
	}
	named := words(shelf)
	return !slices.ContainsFunc(words(setName(b, co)), func(word string) bool {
		return len(word) > 3 && slices.Contains(named, word)
	})
}

// sidelineRE finds the sets that come with one, which a wording tells.
var sidelineRE = regexp.MustCompile(` (?:Promos|Tokens|Substitute Cards)$`)

// sister reports whether a printing is of one of several sets its shelf's own
// goes along with, the shelf's having no such card: "Secrets of Strixhaven"
// says nothing of its commander decks or its archive.
func sister(b *matcher.Backend, shelf string, co *matcher.CardObject) bool {
	own, err := b.GetSetByName(shelf)
	if err != nil || own.Code == co.SetCode || sidelineRE.MatchString(setName(b, co)) || mixedRE.MatchString(shelf) {
		return false
	}
	named := words(own.Name)
	shared := func(set *matcher.Set) int {
		n := 0
		for _, word := range words(set.Name) {
			if len(word) > 3 && slices.Contains(named, word) {
				n++
			}
		}
		return n
	}
	least := max(1, shared(b.Sets[co.SetCode]))
	held := 0
	for _, set := range b.Sets {
		if set == own || sidelineRE.MatchString(set.Name) || shared(set) < least {
			continue
		}
		if slices.ContainsFunc(set.Cards, func(card matcher.Card) bool { return card.Name == co.Name }) {
			held++
		}
	}
	return held > 1
}

// settle narrows the printings the matcher could not tell apart to those of
// the listing's set, finish, artist and, on The List, source. Those of several
// sets are left alone, a finish saying nothing of the set.
func settle(b *matcher.Backend, l listing, edition string, cardIDs []string) []*matcher.CardObject {
	var held []*matcher.CardObject
	for _, cardID := range cardIDs {
		co, err := b.GetUUID(cardID)
		if err == nil {
			held = append(held, co)
		}
	}
	set, _ := b.GetSetByName(edition)
	if set != nil {
		held = keep(held, func(co *matcher.CardObject) bool { return co.SetCode == set.Code })
	}
	if slices.ContainsFunc(held, func(co *matcher.CardObject) bool { return co.SetCode != held[0].SetCode }) {
		return nil
	}
	held = keep(held, func(co *matcher.CardObject) bool { return co.Etched == l.etched() })
	held = keep(held, func(co *matcher.CardObject) bool { return (co.Foil || co.Etched) == l.shiny() })
	held = keep(held, func(co *matcher.CardObject) bool { return slices.Contains(l.words, co.Artist) })
	return keep(held, func(co *matcher.CardObject) bool {
		source, _, found := strings.Cut(co.Number, "-")
		return found && (source == l.number || slices.Contains(l.words, source))
	})
}

// reframe trades a printing whose frame is not the one listed for the one of
// its set that is: the matcher passes over a "Showcase" it cannot place, and
// takes an etched card for a plain one. A number settles the frame by itself,
// but not that it is etched. A frame the set does not have is refused.
func reframe(b *matcher.Backend, l listing, co *matcher.CardObject) (string, error) {
	if l.framed(co) || l.number != "" && (co.Etched || !l.etched()) {
		return co.UUID, nil
	}
	set, err := b.GetSet(co.SetCode)
	if err != nil {
		return "", err
	}
	front, _, _ := strings.Cut(co.Name, " // ")
	var fits []*matcher.CardObject
	for _, card := range set.Cards {
		// A reversible card goes by its front alone
		name, _, _ := strings.Cut(card.Name, " // ")
		if name != front || l.number != "" && card.Number != co.Number {
			continue
		}
		cardID, err := b.MatchID(card.UUID, l.finish != "", l.etched())
		if err != nil {
			continue
		}
		other, err := b.GetUUID(cardID)
		if err == nil && (other.Foil || other.Etched) == l.shiny() && l.framed(other) {
			fits = append(fits, other)
		}
	}
	switch len(fits) {
	case 0:
		if l.etched() || l.saysFrame() || slices.Contains(l.words, "Bundle Promo") {
			return "", fmt.Errorf("%w: %q on %s", errElsewhere, l.words, co)
		}
		return co.UUID, nil
	case 1:
		return fits[0].UUID, nil
	}
	return "", fmt.Errorf("%w: %s and %s", errAmbiguous, fits[0], fits[1])
}

func (l listing) etched() bool {
	return slices.Contains(l.words, "Foil Etched")
}

// shiny reports whether a listing is of any foil, an etched one included.
func (l listing) shiny() bool {
	return l.finish != "" || l.etched()
}

func (l listing) saysFrame() bool {
	return slices.ContainsFunc(l.words, func(word string) bool { return slices.Contains(frames, word) })
}

// framed reports whether a printing's frame is the one listed, one of no
// wording at all being the plain one.
func (l listing) framed(co *matcher.CardObject) bool {
	special := co.BorderColor == "borderless" || co.HasPromoType("boosterfun") ||
		co.HasFrameEffect("showcase") || co.HasFrameEffect("extendedart")
	switch {
	case l.etched() != co.Etched:
		return false
	case slices.Contains(l.words, "Bundle Promo"):
		return co.HasPromoType("bundle")
	case l.saysFrame():
		foil := l.finish != "" || slices.ContainsFunc(l.words, func(word string) bool { return strings.Contains(word, "Foil") })
		return special && (foil || !co.Foil)
	case len(l.words) == 0:
		return !special
	}
	return true
}
