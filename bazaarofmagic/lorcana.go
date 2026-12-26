package bazaarofmagic

import (
	"cmp"
	"slices"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// lorcanaSets are the store's set names the datastore spells another way.
var lorcanaSets = map[string]string{
	"Reign of Jafar": "The Reign of Jafar",
}

// lorcanaPools are the store's promo sets, with what their cards print behind
// the collector number: "36/P1".
var lorcanaPools = map[string]string{
	"Promo Set 1": "P1",
	"Promo Set 2": "P2",
}

// lorcanaNames are the store's misspelled names.
var lorcanaNames = map[string]string{
	"Roger Radcliff, Dog Lover": "Roger Radcliffe, Dog Lover",
}

// lorcanaRefiled gives a listing filed in the wrong set its own, by the
// store's id: the promo Archimedes shares its title with the foil of The
// Reign of Jafar.
var lorcanaRefiled = map[string]string{
	"9155048": "Promo Set 2",
}

// chaseRarities are the rarities of the art the store calls borderless, of a
// card its set prints plain as well.
var chaseRarities = []string{"enchanted", "epic", "iconic"}

// preprocessLorcana reads a Lorcana listing title in one of the store's sets.
// Only a card the store sells in two printings has its number in the title,
// so the number of any other is looked up.
func preprocessLorcana(b *matcher.Backend, set storeSet, title string, finish string) (*listing, error) {
	name, qualifiers := splitTitle(title)
	// The datastore holds no token.
	if strings.HasSuffix(name, " token") {
		return nil, errSkip
	}

	out := &listing{
		card: &matcher.InputCard{
			Name: cmp.Or(lorcanaNames[name], name),
			Foil: finish != "" && finish != "0",
		},
		cond: mtgban.NM,
	}
	var number, letter string
	var variants []string
	for _, q := range qualifiers {
		if cond, found := bomCondition[q]; found {
			out.cond = cond
			continue
		}
		if slabRe.MatchString(q) {
			return nil, errSkip
		}
		if languages[q] {
			out.card.Language = q
			continue
		}
		m := numberRe.FindStringSubmatch(q)
		if m != nil {
			number = m[1]
			continue
		}
		switch q {
		case "signed", "altered", "oversized":
			return nil, errSkip
		case "foil":
			out.card.Foil = true
		case "double rainbow foil":
			out.card.Foil = true
			variants = append(variants, "Rainbow Pillars")
		case "borderless", "full art":
			out.chase = true
		case "errata version":
			out.card.Name += " (Errata Version)"
		case "a", "b", "c", "d", "e":
			letter = q
		default:
			variants = append(variants, q)
		}
	}

	pool, isPromo := lorcanaPools[set.Name]
	if isPromo {
		if number == "" {
			number = promoNumber(b, out.card.Name, pool)
		}
		if number != "" {
			number += "/" + pool
		}
	} else {
		out.edition = cmp.Or(lorcanaSets[set.Name], set.Name)
		known, err := b.GetSetByName(out.edition)
		if err != nil {
			return nil, err
		}
		out.edition = known.Name
		if number == "" {
			number = lorcanaNumber(b, known, out.card.Name, letter, out.chase)
		} else if quest := questSet(b, known, out.card.Name, number); quest != nil {
			out.edition = quest.Name
		}
	}
	out.card.Edition = out.edition
	if number != "" {
		variants = append([]string{number}, variants...)
	}
	out.card.Variation = strings.Join(variants, " ")
	return out, nil
}

// lorcanaNumber returns the collector number of name in set: the borderless
// art's or the plain card's, and the one ending in letter where the set
// prints several under one number. It returns "" where that leaves none or
// several.
func lorcanaNumber(b *matcher.Backend, set *matcher.Set, name, letter string, chase bool) string {
	numbers := numbersWhere(b, set, name, func(card matcher.Card) bool {
		return card.Rarity != "special" && chase == slices.Contains(chaseRarities, card.Rarity) &&
			strings.HasSuffix(card.Number, letter)
	})
	// A starred number is the foil of the card it follows.
	for i := range numbers {
		numbers[i] = strings.TrimSuffix(numbers[i], "★")
	}
	numbers = slices.Compact(numbers)
	if len(numbers) != 1 {
		return ""
	}
	return numbers[0]
}

// promoNumber returns the collector number of name in one promo pool, or ""
// where the pool holds none or several.
func promoNumber(b *matcher.Backend, name, pool string) string {
	promos, err := b.GetSet("DLPC")
	if err != nil {
		return ""
	}
	numbers := numbersWhere(b, promos, name, func(card matcher.Card) bool {
		return card.SetTotal == pool
	})
	if len(numbers) != 1 {
		return ""
	}
	return numbers[0]
}

// questSet returns the set holding name at number where the store's own set
// does not: it files the cards an Illumineer's Quest reprints beside the
// originals.
func questSet(b *matcher.Backend, set *matcher.Set, name, number string) *matcher.Set {
	if slices.Contains(numbersOf(b, set, name), number) {
		return nil
	}
	var quest *matcher.Set
	for _, code := range b.AllSets {
		other, err := b.GetSet(code)
		if err != nil || !slices.Contains(numbersOf(b, other, name), number) {
			continue
		}
		if quest != nil {
			return nil
		}
		quest = other
	}
	return quest
}

// acceptsLorcana reports whether the printing a listing landed on is one the
// listing can be: of its finish and its set, and borderless where it says so.
func acceptsLorcana(_ *matcher.Backend, _ storeSet, l *listing, co *matcher.CardObject) bool {
	if l.card.Foil != co.Foil {
		return false
	}
	if l.edition == "" {
		return co.Rarity == "special"
	}
	return co.Edition == l.edition &&
		(co.Rarity == "special" || l.chase == slices.Contains(chaseRarities, co.Rarity))
}
