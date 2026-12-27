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
)

// yugiohRE reads a Yu-Gi-Oh! title, "GFTP-EN042 Dragunity Oubliette".
var yugiohRE = regexp.MustCompile(`^([A-Z0-9]{2,5}-[A-Z]{0,4}\d{1,4})[A-Z]? (.+)$`)

// yugiohSKURE reads the number a title leaves out off the product's code,
// "YE-CH02-EN001A".
var yugiohSKURE = regexp.MustCompile(`^YE-([A-Z0-9]{2,5}-[A-Z]{0,4}\d{1,4})`)

func readYuGiOh(p product) (listing, error) {
	if !strings.HasPrefix(p.SKU, "YE-") {
		return listing{}, matcher.ErrUnsupported
	}
	number, title := "", p.Name
	m := yugiohRE.FindStringSubmatch(p.Name)
	if m != nil {
		number, title = m[1], m[2]
	} else {
		m = yugiohSKURE.FindStringSubmatch(p.SKU)
		if m == nil {
			return listing{}, errUnread
		}
		number = m[1]
	}
	l := listing{edition: p.field("Yugioh Set"), rarity: p.field("Rarity"), numbers: []string{number}}
	l.name, l.words = cutGroups(strings.NewReplacer("☆", "", "★", "").Replace(title))
	for _, word := range l.words {
		if strings.HasSuffix(word, "Rare") || word == "Common" {
			l.rarity = word
		}
	}
	if l.edition == "Hidden Arsenal: Chapter 1" {
		l.rarity = cmp.Or(hiddenArsenalRarities[l.rarity], l.rarity)
	}
	return l, nil
}

// hiddenArsenalRarities are the rarities the datastore has under another name
// in Hidden Arsenal: Chapter 1.
var hiddenArsenalRarities = map[string]string{
	"Duel Terminal Normal Parallel Rare": "Duel Terminal Technology Common",
	"Duel Terminal Ultra Parallel Rare":  "Duel Terminal Technology Ultra Rare",
}

// lorcanaSKURE reads the number in a Lorcana product's code, "LE-ITI-107U",
// where a foil has a letter for its hundreds: "LE-ARI-A89C" of 89. A card of
// Illumineer's Quest has a Q: "LE-USR-Q10".
var lorcanaSKURE = regexp.MustCompile(`^LE-([A-Z0-9]+)-([A-JQ]?)(\d{2,3})[A-Z]*$`)

// quests are the sets of Illumineer's Quest, by the code of the one each came
// out with.
var quests = map[string]string{"USR": "Illumineer's Quest: Deep Trouble"}

func readLorcana(p product) (listing, error) {
	title, edition, found := cutLast(p.Name, " | ")
	if !found || !strings.HasPrefix(p.SKU, "LE-") {
		return listing{}, matcher.ErrUnsupported
	}
	m := lorcanaSKURE.FindStringSubmatch(p.SKU)
	if m == nil {
		return listing{}, errUnread
	}
	n, err := strconv.Atoi(m[3])
	if err != nil {
		return listing{}, err
	}
	letter := m[2]
	if letter == "Q" {
		letter, edition = "", quests[m[1]]
	}
	if edition == "" {
		return listing{}, errUnread
	}
	if letter != "" {
		n += int(letter[0]-'A') * 100
	}
	// "Revive | Shimmering Skies | Shimmering Skies"
	title = strings.TrimSuffix(title, " | "+edition)
	l := listing{edition: edition, rarity: p.field("Rarity"), numbers: []string{strconv.Itoa(n)}, foil: letter != ""}
	l.name, l.words = cutGroups(title)
	l.name = cmp.Or(misspelt[matcher.GameLorcana][l.name], l.name)
	return l, nil
}

// matchGame finds the printing of a listing of any game but Magic, and checks
// it is what the listing says.
func matchGame(b *matcher.Backend, l listing) (string, error) {
	number := l.numbers[0]
	in := matcher.InputCard{
		Name:      l.name,
		Edition:   l.edition,
		Variation: strings.TrimSpace(number + " " + strings.Join(l.words, " ")),
		Foil:      l.foil,
		Finish:    l.finish,
	}
	if b.Game == matcher.GameYuGiOh {
		in.Variation = number + " " + l.rarity
		if l.otherArt() {
			in.Variation += " Alternate Art"
		}
		in.Variation = strings.TrimSpace(in.Variation + " " + l.color())
	}
	cardID, err := b.Match(&in)
	var alias *matcher.AliasingError
	if errors.As(err, &alias) {
		cardID, err = settle(b, l, alias)
	}
	if err != nil {
		return "", err
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	if !agrees(b, l, co) {
		return "", fmt.Errorf("%w: %s %s %q on %s", errElsewhere, l.edition, number, l.rarity, co)
	}
	if b.Game == matcher.GameYuGiOh && prints(co) > 1 {
		// The shop does not say which print run it sells
		return "", matcher.ErrUnsupported
	}
	return cardID, nil
}

// settle is the one printing agreeing with a listing of those the matcher
// could not tell apart.
func settle(b *matcher.Backend, l listing, alias *matcher.AliasingError) (string, error) {
	found := ""
	for _, cardID := range alias.Probe() {
		co, err := b.GetUUID(cardID)
		if err != nil || !agrees(b, l, co) {
			continue
		}
		if found != "" {
			return "", alias
		}
		found = cardID
	}
	if found == "" {
		return "", alias
	}
	return found, nil
}

// agrees reports whether a printing has the number and the rarity of a
// listing.
func agrees(b *matcher.Backend, l listing, co *matcher.CardObject) bool {
	if b.Game == matcher.GameYuGiOh {
		color := ""
		if slices.Contains(colors, co.Variant) {
			color = co.Variant
		}
		return strings.EqualFold(co.Number, l.numbers[0]) && l.color() == color && l.otherArt() == slices.ContainsFunc(co.PromoTypes, isOtherArt) &&
			slices.Contains([]string{slug(l.rarity), "prismatic" + slug(l.rarity)}, slug(b.RarityLabel(co.Rarity)))
	}
	return digits(co.Number) == digits(l.numbers[0])
}

// otherArt reports whether a title tells its card from the one of the same
// number by the art.
func (l listing) otherArt() bool {
	return slices.ContainsFunc(l.words, func(word string) bool { return isOtherArt(slug(word)) })
}

// colors tell apart the prints of one rare by the color of their name. A gold
// one is the ordinary print.
var colors = []string{"Blue", "Green", "Purple", "Red"}

// color is the color a title has its card's name in.
func (l listing) color() string {
	i := slices.IndexFunc(l.words, func(word string) bool { return slices.Contains(colors, word) })
	if i < 0 {
		return ""
	}
	return l.words[i]
}

func isOtherArt(mark string) bool {
	return slices.Contains([]string{"alternateart", "alternateartwork", "extendedart", "newart"}, mark)
}

// prints counts the print runs and finishes a card is sold in.
func prints(co *matcher.CardObject) int {
	uuids := map[string]bool{co.UUID: true}
	for _, uuid := range co.FoilUUIDs {
		uuids[uuid] = true
	}
	return len(uuids)
}

// slug drops all but the letters and digits of a wording.
func slug(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, strings.ToLower(s))
}
