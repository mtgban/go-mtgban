package bazaarofmagic

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
	"github.com/mtgban/go-mtgban/mtgban"
)

// errSkip marks a listing this scraper does not price: a signed, altered or
// graded copy, an insert, or a promo whose title does not say which it is.
var errSkip = errors.New("not priced")

// qualifierRe matches the last parenthesised qualifier of a title:
// "A Good Day to Die (#438) (Klingon) (foil) (showcase)".
var qualifierRe = regexp.MustCompile(`\s*\(([^()]*)\)$`)

// numberRe matches a collector number qualifier, "#428" or "#551f".
var numberRe = regexp.MustCompile(`^#\s*(\S+)$`)

// artRe matches the art a basic land is, counted in collector number order
// within its set: "Forest (3)", and past nine in the promo sets.
var artRe = regexp.MustCompile(`^[1-9][0-9]?$`)

// bomCondition maps the store's grades onto ours. It grades on its own
// scale, M, NM, EX, VG, GD and Poor, so it keeps its own table.
var bomCondition = map[string]mtgban.Condition{
	"M":    mtgban.NM,
	"NM":   mtgban.NM,
	"EX":   mtgban.SP,
	"VG":   mtgban.MP,
	"GD":   mtgban.HP,
	"Poor": mtgban.PO,
	"P":    mtgban.PO,
}

// slabRe matches a grading house's label: "Timetwister (BGS 8.5)".
var slabRe = regexp.MustCompile(`^(BGS|CGC|PSA) [0-9.]+$`)

var languages = map[string]bool{
	"Chinese":    true,
	"French":     true,
	"German":     true,
	"Italian":    true,
	"Japanese":   true,
	"Korean":     true,
	"Portuguese": true,
	"Russian":    true,
	"Spanish":    true,
}

// setSuffixes are the endings of the store's set names that file a part of
// a set under its own entry, with what the matcher reads for each.
var setSuffixes = []struct {
	suffix  string
	edition string
	variant string
}{
	{" Varianten", "", ""},
	{" Variants", "", ""},
	{" Planeswalker Stamped", " Promos", "Planeswalker Stamp"},
	{" Prerelease Promo's", " Promos", "Prerelease"},
	{" Promo's", " Promos", ""},
	{" Godzilla series", "", "Godzilla"},
	{" Dracula series", "", "Dracula"},
}

// showcaseWords is what the store's "showcase" means in the sets where it is
// not the showcase frame. It numbers the listings of a card that has both.
var showcaseWords = map[string]string{
	"cbot": "Shattered Glass",
	"cbrr": "Schematic",
	"cdmr": "Retro Frame",
	"cinr": "Retro Frame",
	"crvr": "Retro Frame",
}

// listing is a title read apart: the card the matcher reads and the copy's
// grade.
type listing struct {
	card *matcher.InputCard
	cond mtgban.Condition
	// retro says the title names a retro frame.
	retro bool
	// listSet and listNumber are the printing a card on The List names.
	listSet    string
	listNumber string
	// chase says the title names the borderless art of a Lorcana card, and
	// edition is the set that card is in, empty for a promo.
	chase   bool
	edition string
}

// storeCodes are the store's set codes the datastore spells another way, or
// gives to another set: evg is the first Elves vs. Goblins, EVG its Anthology
// reprint. The store dates cmb1 2019, but playtest cards without the
// planeswalker symbol are the 2021 printing.
var storeCodes = map[string]string{
	"apa":     "PALP",
	"avb":     "DDH",
	"clc":     "CLB",
	"cmb1":    "CMB2",
	"cmc":     "CMM",
	"dd3_dvd": "DVD",
	"dd3_evg": "EVG",
	"dd3_gvl": "GVL",
	"dd3_jvc": "JVC",
	"dvd":     "DDC",
	"ecmr":    "CMR",
	"eur":     "PELP",
	"evg":     "DD1",
	"evt":     "DDF",
	"gvl":     "DDD",
	"hvm":     "DDL",
	"ivg":     "DDJ",
	"jvc":     "DD2",
	"jvv":     "DDM",
	"kvd":     "DDG",
	"pvc":     "DDE",
	"svt":     "DDK",
	"vvk":     "DDI",
}

// promoSets are the store's sets gathering promos from many of the
// datastore's, where a code the datastore also uses names only one of them.
// The value says whether the store's set name narrows the search: it does
// for its prerelease promos, and its Friday Night Magic set holds the promo
// packs handed out there, which no FNM edition does.
var promoSets = map[string]bool{
	"fnm": false,
	"mpr": true,
	"pov": true,
	"pre": true,
	"wpn": true,
}

// deadpoolDrop is the Secret Lair drop the store's "(Deadpool)" names, whose
// collector numbers carry letters; the confetti foils are five numbers on.
var deadpoolDrop = map[string]int{
	"Deadly Dispute":        1,
	"Lightning Bolt":        2,
	"Thrill of Possibility": 3,
	"Lightning Greaves":     4,
	"Sol Ring":              5,
}

// notCards end the names of the inserts a store sells beside its cards,
// which the datastore does not hold.
// The case matters: Codsworth, Handy Helper is a card.
var notCards = []string{" front card", " Front Card", " helper", " helper card", " reminder card", " substitute card", " sticker sheet"}

// setInserts are the inserts the datastore holds beside a set's tokens, by the
// store's name in lower case: the printing's name and the letter its set code
// opens with.
var setInserts = map[string]struct{ name, prefix string }{
	"companion card":       {"Companion", "T"},
	"on an adventure card": {"On an Adventure", "T"},
	"substitute card":      {"Double-Faced Substitute Card", "S"},
}

// landArts is the art each color of a basic land program names, in collector
// number order.
var landArts = map[string]map[string]string{
	"apa": {"red": "1", "blue": "2", "clear": "3"},
	"eur": {"blue": "1", "red": "2", "purple": "3"},
}

// neverMade are the cards the store lists on The List that were never printed
// there, as the name and the number the title gives, or the set where it gives
// no number. Scryfall's catalog has dropped them: not printed, or merged into
// the number beside it.
var neverMade = []string{
	"Plains 267", "Plains 277", "Plains 393",
	"Island 270", "Island 280", "Island 395",
	"Swamp 272", "Swamp 281", "Swamp 397",
	"Mountain 399",
	"Forest 275", "Forest 286", "Forest 291", "Forest 402",
	"Tetsuko Umezawa, Fugitive MOC",
}

// listCodeRe matches the set a card on The List was first printed in, which
// with its number makes the List's own number: "(#393) (LCI)" is LCI-393.
var listCodeRe = regexp.MustCompile(`^[A-Z0-9]{3,5}$`)

// ptRe matches a token's power and toughness, which the matcher does not
// read: "Spirit token (1/1)".
var ptRe = regexp.MustCompile(`^[0-9*X+]+/[0-9*X+]+$`)

// splitTitle parts a title from the parenthesised qualifiers that end it.
func splitTitle(title string) (name string, qualifiers []string) {
	name = title
	for {
		m := qualifierRe.FindStringSubmatchIndex(name)
		if m == nil || m[0] == 0 {
			break
		}
		qualifiers = append([]string{name[m[2]:m[3]]}, qualifiers...)
		name = name[:m[0]]
	}
	return strings.TrimSpace(name), qualifiers
}

// preprocess reads a Magic listing title in one of the store's sets. The edition
// comes from the set code where the datastore knows it, and from the
// store's set name otherwise.
func preprocess(b *matcher.Backend, set storeSet, title string, finish string) (*listing, error) {
	name, qualifiers := splitTitle(title)
	if strings.HasPrefix(name, "Art Card ") || slices.ContainsFunc(notCards, func(s string) bool { return strings.HasSuffix(name, s) }) {
		return nil, errSkip
	}
	if base, found := strings.CutSuffix(name, " Token"); found {
		name = base + " token"
	}

	out := &listing{
		card: &matcher.InputCard{
			Name: name,
			Foil: finish != "" && finish != "0",
		},
		cond: mtgban.NM,
	}
	var number, art, listCode string
	var variants []string
	var blackBorder bool
	for _, q := range qualifiers {
		if artRe.MatchString(q) {
			art = q
			continue
		}
		if landArts[set.Code][q] != "" {
			art = landArts[set.Code][q]
			continue
		}
		if ptRe.MatchString(q) {
			continue
		}
		if cond, found := bomCondition[q]; found {
			out.cond = cond
			continue
		}
		if slabRe.MatchString(q) {
			return nil, errSkip
		}
		if languages[q] {
			out.card.Language = q
			// Where a card's Japanese printing is its own, the matcher
			// looks for the word.
			if q == magic.LanguageJapanese {
				variants = append(variants, q)
			}
			continue
		}
		m := numberRe.FindStringSubmatch(q)
		if m != nil {
			number = m[1]
			// "#398/501" is the copy's serial number.
			if strings.Contains(number, "/") {
				number = ""
				variants = append(variants, "Serialized")
			}
			continue
		}
		if set.Code == "plist" && listCodeRe.MatchString(q) {
			listCode = q
			continue
		}
		switch strings.ToLower(q) {
		case "signed", "altered":
			return nil, errSkip
		case "foil":
			out.card.Foil = true
			continue
		case "bb":
			blackBorder = true
			continue
		}
		if strings.Contains(strings.ToLower(q), "foil") {
			out.card.Foil = true
		}
		variants = append(variants, strings.Replace(q, "Comic-Con", "SDCC", 1))
	}

	out.retro = slices.Contains(variants, "retro frame")
	if out.retro {
		variants = slices.DeleteFunc(variants, isShowcase)
	}
	word, found := showcaseWords[set.Code]
	if found && number == "" {
		i := slices.IndexFunc(variants, isShowcase)
		if i >= 0 {
			variants[i] = word
		}
	}

	drop, found := deadpoolDrop[name]
	if found && set.Code == "sld" && number == "" && slices.Contains(variants, "Deadpool") {
		if slices.Contains(variants, "confetti foil") {
			drop += 5
		}
		number = "IFIYW-" + strconv.Itoa(drop)
	}

	if set.Code == "plist" {
		if slices.Contains(neverMade, name+" "+cmp.Or(number, listCode)) {
			return nil, errSkip
		}
		out.listSet, out.listNumber = listCode, number
	}
	if listCode != "" && number != "" {
		number = listCode + "-" + number
	} else if listCode != "" {
		variants = append(variants, listCode)
	}

	edition := set.Name
	if named, found := promoSets[set.Code]; found {
		// Secret Lair's bonus cards are filed here under their own numbers.
		lair, err := b.GetSet("SLD")
		if err == nil && number != "" && slices.Contains(numbersOf(b, lair, name), number) {
			out.card.Edition = lair.Name
			out.card.Variation = number
			return out, nil
		}
		// The art of a promo is counted across every set of the pool, so it
		// names a printing only beside the words saying which.
		if art != "" && len(variants) == 0 {
			return nil, errSkip
		}
		if named {
			out.card.Edition = edition
		}
		out.card.PromoWildcard = true
		if number != "" {
			variants = append([]string{number}, variants...)
		}
		out.card.Variation = strings.Join(variants, " ")
		return out, nil
	}
	code := cmp.Or(storeCodes[set.Code], strings.ToUpper(set.Code))
	insert, found := setInserts[strings.ToLower(name)]
	if found {
		name, code = insert.name, insert.prefix+code
		out.card.Name = name
	}
	known, err := b.GetSet(code)
	if err == nil {
		edition = known.Name
	} else {
		for _, s := range setSuffixes {
			base, found := strings.CutSuffix(set.Name, s.suffix)
			if !found {
				continue
			}
			edition = base + s.edition
			if s.variant != "" {
				variants = append(variants, s.variant)
			}
			break
		}
		known, _ = b.GetSetByName(edition)
	}
	if known != nil {
		if art != "" && number == "" {
			number = nthPrinting(b, known, name, art, out.card.Language, variants)
		} else if number != "" {
			number = setNumber(b, known, name, number)
		} else if set.Code == "m3c" && !slices.Contains(variants, "foil-etched") {
			number = plainCommander(b, known, name)
		}
	}
	if blackBorder {
		edition += " Foreign Black Border"
	}
	out.card.Edition = edition

	if number != "" {
		variants = append([]string{number}, variants...)
	}
	out.card.Variation = strings.Join(variants, " ")
	return out, nil
}

// accepts reports whether the printing a listing landed on is one the listing
// can be. The matcher settles for the nearest printing it knows, so a promo
// the datastore lacks lands on another of the same name.
func accepts(b *matcher.Backend, set storeSet, l *listing, co *matcher.CardObject) bool {
	if l.card.Foil != (co.Foil || co.Etched) {
		return false
	}
	// The List holds some cards in one printing only, whatever the title says.
	if co.SetCode == "PLST" {
		code, number, _ := strings.Cut(co.Number, "-")
		_, err := b.GetSet(l.listSet)
		wrongNumber := l.listNumber != "" && strings.TrimLeft(l.listNumber, "0") != number
		wrongSet := err == nil && l.listSet != code && "T"+l.listSet != code
		if wrongNumber || wrongSet {
			return false
		}
	}
	// The store files prerelease promos in sets of their own.
	prerelease := strings.Contains(set.Name, "Prerelease")
	if !prerelease && co.HasPromoType(magic.PromoTypePrerelease) {
		return false
	}
	if l.retro && co.FrameVersion != "1997" && co.FrameVersion != "1993" {
		return false
	}
	if strings.Contains(l.card.Variation, "foil-etched") && !co.Etched {
		return false
	}
	switch set.Code {
	case "fnm":
		if !co.HasPromoType(magic.PromoTypeFNM) && !co.HasPromoType(magic.PromoTypePromoPack) {
			return false
		}
	case "pov":
		// Arena League and Player Rewards cards have sets of their own, the
		// tokens aside.
		if co.HasPromoType(magic.PromoTypeArenaLeague) ||
			co.HasPromoType(magic.PromoTypePlayerRewards) && !co.HasPromoType(magic.PromoTypeToken) {
			return false
		}
		// The 30th Anniversary promos are filed here by name alone, which
		// the matcher answers with an older promo.
		plays, err := b.GetSet("P30A")
		if err == nil && l.card.Variation == "" && co.SetCode != plays.Code && len(numbersOf(b, plays, l.card.Name)) > 0 {
			return false
		}
	}
	_, pooled := promoSets[set.Code]
	if !pooled && !strings.HasSuffix(set.Name, " Promo's") {
		return true
	}
	landed, err := b.GetSet(co.SetCode)
	return err != nil || co.IsPromo || !slices.Contains(boosterSets, landed.Type)
}

// boosterSets are the types of the sets whose own printings are no promo.
var boosterSets = []string{"commander", "core", "draft_innovation", "expansion"}

// plainCommander returns the number of the printing Modern Horizons 3's
// Commander decks play a commander in, or "" for any other card: the matcher
// reads a listing naming no number as the etched one.
func plainCommander(b *matcher.Backend, set *matcher.Set, name string) string {
	etched := numbersWhere(b, set, name, func(card matcher.Card) bool {
		return card.HasFinish(matcher.FinishEtched)
	})
	if len(etched) == 0 {
		return ""
	}
	return numbersOf(b, set, name)[0]
}

func isShowcase(word string) bool {
	return word == "showcase"
}

// numbersOf returns the collector numbers of name in set, or in its token
// set for a token, in collector number order.
func numbersOf(b *matcher.Backend, set *matcher.Set, name string) []string {
	return numbersWhere(b, set, name, func(matcher.Card) bool { return true })
}

func numbersWhere(b *matcher.Backend, set *matcher.Set, name string, keep func(matcher.Card) bool) []string {
	cards := set.Cards
	token, isToken := strings.CutSuffix(name, " token")
	if isToken {
		tokens, err := b.GetSet(cmp.Or(set.TokenSetCode, "T"+set.Code))
		if err != nil {
			return nil
		}
		cards, name = tokens.Cards, token
	}
	norm := matcher.Normalize(name)
	var numbers []string
	for _, card := range cards {
		// The store names a double-faced card by its front.
		front, _, _ := strings.Cut(card.Name, " // ")
		named := matcher.Normalize(card.Name) == norm || !isToken && matcher.Normalize(front) == norm
		if named && keep(card) {
			numbers = append(numbers, card.Number)
		}
	}
	slices.SortFunc(numbers, func(a, b string) int {
		x, _ := strconv.Atoi(strings.TrimRightFunc(a, notDigit))
		y, _ := strconv.Atoi(strings.TrimRightFunc(b, notDigit))
		return cmp.Or(cmp.Compare(x, y), strings.Compare(a, b))
	})
	return numbers
}

func notDigit(r rune) bool {
	return r < '0' || r > '9'
}

// nthPrinting returns the collector number of the nth art of name in set,
// which is how the store tells apart a set's alternate arts, or "" where
// the set holds fewer. Showcase and borderless printings are counted on their
// own, and full-art lands before the others. A listing naming no language
// counts the English printings only.
func nthPrinting(b *matcher.Backend, set *matcher.Set, name, nth, language string, variants []string) string {
	n, _ := strconv.Atoi(nth)
	// The store calls every Strixhaven Mystical Archive card a showcase.
	showcase := slices.ContainsFunc(variants, isShowcase) && set.Code != "STA"
	borderless := slices.Contains(variants, "borderless")
	counted := func(keep func(matcher.Card) bool) func(matcher.Card) bool {
		return func(card matcher.Card) bool {
			return keep(card) && (language != "" || card.Language == "" || card.Language == "English")
		}
	}
	numbers := numbersWhere(b, set, name, counted(func(card matcher.Card) bool {
		return showcase && card.HasFrameEffect(magic.FrameEffectShowcase) ||
			borderless && card.BorderColor == "borderless"
	}))
	if len(numbers) == 0 {
		fullArt := func(card matcher.Card) bool { return card.IsFullArt && !strings.HasSuffix(name, " token") }
		numbers = append(numbersWhere(b, set, name, counted(fullArt)),
			numbersWhere(b, set, name, counted(func(card matcher.Card) bool { return !fullArt(card) }))...)
	}
	// A starred number is the foil copy of an art already counted.
	numbers = slices.DeleteFunc(numbers, func(number string) bool {
		return strings.Contains(number, "★")
	})
	if n > len(numbers) {
		return ""
	}
	return numbers[n-1]
}

// setNumber returns number as the set spells it. The store suffixes a "b"
// to the plain number of a printing whose sibling carries an "a", as
// Battle for Zendikar's full-art lands.
func setNumber(b *matcher.Backend, set *matcher.Set, name, number string) string {
	numbers := numbersOf(b, set, name)
	if len(numbers) == 0 || slices.Contains(numbers, number) {
		return number
	}
	bare := strings.TrimRightFunc(number, func(r rune) bool { return r >= 'a' && r <= 'z' })
	if bare != number && slices.Contains(numbers, bare) {
		return bare
	}
	return number
}

// setPromoTypes are the promos of a set its own catalog lists beside its other
// cards, which the store files apart.
var setPromoTypes = []string{magic.PromoTypePromoPack, magic.PromoTypeBundle, magic.PromoTypeBuyABox}

// solePromo returns the one promo of l's name and finish the store's promo set
// can hold, or "" where it holds none or several: a Friday Night Magic card or
// the promo pack card handed out there, or a set's own promos.
func solePromo(b *matcher.Backend, set storeSet, l *listing) (string, string) {
	base, isSetPromo := strings.CutSuffix(strings.TrimSuffix(set.Name, "'s"), " Promo")
	if !isSetPromo {
		base, isSetPromo = strings.CutSuffix(set.Name, " Promos")
	}
	var code string
	if isSetPromo {
		known, err := b.GetSetByName(base)
		if err != nil {
			return "", ""
		}
		code = known.Code
	} else if set.Code != "fnm" {
		return "", ""
	}
	var foundCode, found string
	for _, setCode := range b.AllSets {
		if code != "" && setCode != code {
			continue
		}
		in, err := b.GetSet(setCode)
		if err != nil {
			continue
		}
		numbers := numbersWhere(b, in, l.card.Name, func(card matcher.Card) bool {
			if card.HasPromoType(magic.PromoTypePlaneswalkerStamped) || l.card.Foil && !card.HasFinish(matcher.FinishFoil) || !l.card.Foil && !card.HasFinish(matcher.FinishNonfoil) {
				return false
			}
			if code == "" {
				return card.HasPromoType(magic.PromoTypeFNM) || card.HasPromoType(magic.PromoTypePromoPack)
			}
			return slices.ContainsFunc(setPromoTypes, card.HasPromoType)
		})
		if len(numbers) > 1 || len(numbers) == 1 && found != "" {
			return "", ""
		}
		if len(numbers) == 1 {
			foundCode, found = setCode, numbers[0]
		}
	}
	return foundCode, found
}
