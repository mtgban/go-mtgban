package atomicempire

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

var conditions = map[string]mtgban.Condition{
	// The shop vouches for the lower of the two alone
	"NM":    mtgban.NM,
	"SP/NM": mtgban.SP,
	"MP":    mtgban.MP,
	"HP":    mtgban.HP,
	"D":     mtgban.PO,
}

// editions are the sets the datastore has under another name. The shelves of
// promos of many sets are left as they are, for the matcher to look into.
var editions = map[string]string{
	"4th Edition (1995)":                       "Fourth Edition",
	"5th Edition (1997)":                       "Fifth Edition",
	"APAC Land Program":                        "Asia Pacific Land Program",
	"Ajani vs. Nicol Bolas":                    "Duel Decks: Ajani vs. Nicol Bolas",
	"Anthologies (1993-1998)":                  "Anthologies",
	"Anthology: Divine vs. Demonic (2014)":     "Duel Decks Anthology: Divine vs. Demonic",
	"Anthology: Elves vs. Goblins (2014)":      "Duel Decks Anthology: Elves vs. Goblins",
	"Anthology: Garruk vs. Liliana (2014)":     "Duel Decks Anthology: Garruk vs. Liliana",
	"Anthology: Jace vs. Chandra (2014)":       "Duel Decks Anthology: Jace vs. Chandra",
	"Battle Royale Box Set (1993-1999)":        "Battle Royale Box Set",
	"Blessed vs. Cursed":                       "Duel Decks: Blessed vs. Cursed",
	"Chronicles (1995)":                        "Chronicles",
	"Coldsnap Theme Deck Reprints (1993-2006)": "Coldsnap Theme Decks",
	"Deckmasters: Garfield vs. Finkle":         "Deckmasters",
	"Divine vs. Demonic":                       "Duel Decks: Divine vs. Demonic",
	"Elspeth vs. Kiora":                        "Duel Decks: Elspeth vs. Kiora",
	"Elspeth vs. Tezzeret":                     "Duel Decks: Elspeth vs. Tezzeret",
	"Elves Vs Inventors":                       "Duel Decks: Elves vs. Inventors",
	"Elves vs. Goblins":                        "Duel Decks: Elves vs. Goblins",
	"From the Vault: 20":                       "From the Vault: Twenty",
	"Garruk vs. Liliana":                       "Duel Decks: Garruk vs. Liliana",
	"Guru Promos":                              "Guru",
	"Heroes vs. Monsters":                      "Duel Decks: Heroes vs. Monsters",
	"Izzet vs. Golgari":                        "Duel Decks: Izzet vs. Golgari",
	"Jace vs. Chandra":                         "Duel Decks: Jace vs. Chandra",
	"Jace vs. Vraska":                          "Duel Decks: Jace vs. Vraska",
	"Jumpstart 2025":                           "Foundations Jumpstart",
	"Knights vs. Dragons":                      "Duel Decks: Knights vs. Dragons",
	"Merfolk vs Goblins":                       "Duel Decks: Merfolk vs. Goblins",
	"Mind Vs Might":                            "Duel Decks: Mind vs. Might",
	"Modern Horizons 2 Timeshifts (2024)":      "Modern Horizons 2 Timeshifts",
	"Modern Masters (2013)":                    "Modern Masters",
	"Nissa vs. Ob Nixilis":                     "Duel Decks: Nissa vs. Ob Nixilis",
	"Phyrexia vs. The Coalition":               "Duel Decks: Phyrexia vs. the Coalition",
	"Planechase (2009)":                        "Planechase",
	"Planechase (2009) Planes":                 "Planechase Planes",
	"Planechase 2012 Planes and Phenoms":       "Planechase 2012 Planes",
	"Sorin vs. Tibalt":                         "Duel Decks: Sorin vs. Tibalt",
	"Speed vs. Cunning":                        "Duel Decks: Speed vs. Cunning",
	"Timeshifted":                              "Time Spiral Timeshifted",
	"Venser vs. Koth":                          "Duel Decks: Venser vs. Koth",
	"Zendikar vs. Eldrazi":                     "Duel Decks: Zendikar vs. Eldrazi",
}

// secretLair has the cards of Secret Lair's other sets too.
const secretLair = "Secret Lair Drop"

var secretLairCodes = []string{"SLD", "SLP", "SLC"}

// listSet has the cards of The List and of the first Mystery Booster.
const listSet = "The List & Mystery Booster"

var listCodes = []string{"PLST", "ULST", "MB1"}

// numberRE finds the collector number in the version of a card, "(290)" or
// "(281 - Full Art)", which is no year: "(2006)", "(428) (1997 - ...)".
var numberRE = regexp.MustCompile(`\((?:[A-Z][A-Za-z -]* - )?0*(\d{1,3})(?: - [A-Z][A-Za-z -]*)?\)`)

// drawnRE finds the number of a land beside its artist, "335-Springer".
var drawnRE = regexp.MustCompile(`^(\d{3})-[A-Z][a-z]+$`)

// names are the cards whose version is a part of their name.
var names = map[string]string{
	"Killbot (Curious)":    "Curious Killbot",
	"Killbot (Delighted)":  "Delighted Killbot",
	"Killbot (Despondent)": "Despondent Killbot",
	"Killbot (Enraged)":    "Enraged Killbot",
}

// versions word a version as the datastore has it.
var versions = strings.NewReplacer(
	// The posters of The Hobbit are the covers of the book
	"Book Cover", "Poster",
	"Guilds of Ravnica: Guild Kits", "GK1",
	"Ravnica Allegiance: Guild Kits", "GK2",
	"Japanese Showcase, English Language", "Japan Showcase",
	"English Language, Japanese Showcase", "Japan Showcase",
)

var (
	errElsewhere = errors.New("landed on another printing")
	errAmbiguous = errors.New("several printings fit")
	// errArtist is of a card that the artist on its page can tell.
	errArtist = errors.New("only the artist tells which printing")
)

// shelves are the sets the shop files under another, by what tells their cards.
var shelves = []struct{ set, words, edition string }{
	{"Media Inserts Promo", "SDCC 2013", "San Diego Comic-Con 2013"},
	{"Media Inserts Promo", "SDCC 2014", "San Diego Comic-Con 2014"},
	{"Media Inserts Promo", "SDCC 2015", "San Diego Comic-Con 2015"},
	{"Media Inserts Promo", "SDCC 2016", "San Diego Comic-Con 2016"},
	{"Media Inserts Promo", "SDCC 2017", "San Diego Comic-Con 2017"},
	{"Media Inserts Promo", "SDCC 2018", "San Diego Comic-Con 2018"},
	{"Media Inserts Promo", "SDCC 2019", "San Diego Comic-Con 2019"},
	{"Junior Series Promos", "Euro JSS", "Junior Series Europe"},
	{"Junior Series Promos", "European", "Junior Series Europe"},
	{"Junior Series Promos", "E08", "Junior Series Europe"},
	{"Junior Series Promos", "Junior APAC", "Junior APAC Series"},
	{"Junior Series Promos", "", "Junior Super Series"},
	{"Media Inserts Promo", "WotC Online Store", "Wizards of the Coast Online Store"},
	{"Unique", "Concept DMU", "Dominaria United"},
	{"Unique", "Concept", "Phyrexia: All Will Be One"},
	{"WPN & Gateway Promo", "Standard Showdown", "Cowboy Bebop"},
}

// unsold are the misprints, which are no card of the datastore, and what the
// shop leaves in its catalog by mistake.
var unsold = []string{"Miscut", "Crimped", "Misprint", "DO NOT USE"}

// ordinary are the versions of a card in the frame of its set.
var ordinary = []string{"White Border", "Black Border", "Modern Frame", "Extended Art", "Not Tournament Legal"}

// vagueLabels are the kinds of promo that tell no version apart.
var vagueLabels = []string{"boosterfun", "universesbeyond", "setpromo", "showcase", "borderless", "ravnicacity", "sldbonus"}

// listing is what a product says of the card it sells.
type listing struct {
	title  string
	name   string
	words  string
	number string
	set    string
	foil   bool
	etched bool

	// artist is on the page of the card alone, and empty until it is read.
	artist string
}

func (l *listing) finish() string {
	switch {
	case l.etched:
		return "etched"
	case l.foil:
		return "foil"
	}
	return "nonfoil"
}

func readListing(p *product) listing {
	l := listing{title: p.name, name: p.name, set: p.set}
	l.name, l.foil = strings.CutPrefix(l.name, "[FOIL] ")
	if !l.foil {
		l.name, l.etched = strings.CutPrefix(l.name, "[ETCHED] ")
	}
	// "Emblem - Basri Ket" is the "Basri Ket Emblem"
	planeswalker, emblem := strings.CutPrefix(l.name, "Emblem - ")
	if emblem {
		l.name = planeswalker + " Emblem"
	}
	l.name = cmp.Or(names[l.name], l.name)
	name, words, found := strings.Cut(l.name, " (")
	if found {
		l.name = name
		l.words = versions.Replace(strings.Join(strings.Fields(strings.NewReplacer("(", " ", ")", " ").Replace(words)), " "))
	}
	m := numberRE.FindStringSubmatch(p.name)
	if m != nil {
		l.number = m[1]
	}
	m = drawnRE.FindStringSubmatch(l.words)
	if m != nil {
		l.number, l.words = m[1], m[1]
	}
	// "Gift Shop (2,3,6 lit)"
	lights, lit := strings.CutSuffix(l.words, " lit")
	if lit {
		l.words = strings.ReplaceAll(lights, ",", "/")
	}
	// "Scavenger Regent // Exude Toxin // Scavenger Regent" goes by the front
	faces := strings.Split(l.name, " // ")
	if len(faces) == 3 && faces[0] == faces[2] {
		l.name = faces[0]
	}
	return l
}

func match(b *matcher.Backend, l listing) (string, error) {
	if slices.ContainsFunc(unsold, func(word string) bool { return strings.Contains(l.words, word) }) {
		return "", matcher.ErrUnsupported
	}
	card := &matcher.InputCard{Name: l.name, Variation: l.words, Edition: l.set, Foil: l.foil}
	edition, found := editions[l.set]
	if found {
		card.Edition = edition
	}
	for _, shelf := range shelves {
		if strings.Contains(l.words, shelf.words) && l.set == shelf.set {
			card.Edition = shelf.edition
			break
		}
	}
	if l.set == secretLair {
		for _, code := range secretLairCodes {
			if len(b.MatchInSet(l.name, code)) > 0 {
				card.Edition = b.Sets[code].Name
				break
			}
		}
	}
	if l.etched {
		card.Variation = strings.TrimSpace(card.Variation + " Etched")
	}
	cardID, err := b.Match(card)
	var alias *matcher.AliasingError
	if errors.As(err, &alias) && l.artist != "" {
		cardID, err = alias.Probe()[0], nil
		var set string
		for _, probe := range alias.Probe() {
			co, err := b.GetUUID(probe)
			if err != nil || !sameArtist(l.artist, co.Artist) {
				continue
			}
			if set != "" && set != co.SetCode {
				return "", alias
			}
			cardID, set = probe, co.SetCode
		}
	}
	if err != nil {
		return "", err
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	if l.artist != "" {
		co, err = drawn(b, l, co)
	} else {
		co, err = reword(b, l, co)
	}
	if err != nil {
		return "", err
	}
	if !l.agrees(co) {
		return "", fmt.Errorf("%w: %q of %s on %s", errElsewhere, l.title, l.set, co)
	}
	return co.UUID, nil
}

// reword trades a printing for the one of its set that carries the version
// listed. The matcher passes over what it does not know, a "Dossier", a "Vault
// Frame", an artist, and answers with the ordinary card.
func reword(b *matcher.Backend, l listing, co *matcher.CardObject) (*matcher.CardObject, error) {
	if l.etched && !co.Etched {
		// The matcher answers with the plain card
		return etch(b, l, co), nil
	}
	prints := reprints(b, l, co, co.Finish)
	silent := untold(l, prints)
	if l.number != "" || slices.Contains(ordinary, l.words) || l.words == "" && (!silent || len(prints) < 2) {
		return co, nil
	}
	if l.words == "" {
		return nil, fmt.Errorf("%w: %q of %s", errArtist, l.title, l.set)
	}
	for _, says := range []func(*matcher.CardObject) bool{l.saysName, l.saysArtist, l.saysLabel} {
		if says(co) {
			return co, nil
		}
		named := keep(prints, says)
		if len(named) > 1 {
			named = l.closest(named)
		}
		if len(named) == 1 {
			return named[0], nil
		}
		if len(named) > 1 {
			return nil, fmt.Errorf("%w: %q on %s and %s", errAmbiguous, l.title, named[0], named[1])
		}
	}
	if silent {
		framed := keep(prints, func(co *matcher.CardObject) bool {
			return l.words == "Borderless" && co.BorderColor == "borderless" || l.words == "Showcase" && co.HasFrameEffect("showcase")
		})
		if len(framed) == 1 {
			return framed[0], nil
		}
		return nil, fmt.Errorf("%w: %q of %s", errArtist, l.title, l.set)
	}
	if strings.Contains(l.words, "Tribble") {
		return nil, fmt.Errorf("%w: %q of %s", errArtist, l.title, l.set)
	}
	if special(co) || labelled(co) {
		return co, nil
	}
	framed := keep(prints, func(co *matcher.CardObject) bool { return special(co) && !labelled(co) })
	if strings.HasPrefix(l.words, "Scene") {
		framed = narrow(framed, func(co *matcher.CardObject) bool { return !co.HasFrameEffect("showcase") })
	}
	switch len(framed) {
	case 0:
		return co, nil
	case 1:
		return framed[0], nil
	}
	return nil, fmt.Errorf("%w: %q on %s and %s", errAmbiguous, l.title, framed[0], framed[1])
}

// untold reports a card whose title keeps silent about its version, and is the
// one of another too: any of Secret Lair, and those of Teenage Mutant Ninja
// Turtles with a Japan showcase.
func untold(l listing, prints []*matcher.CardObject) bool {
	return l.set == secretLair || l.set == "Teenage Mutant Ninja Turtles" && slices.ContainsFunc(prints, func(co *matcher.CardObject) bool {
		return co.HasPromoType("japanshowcase")
	})
}

// drawn trades a printing for the one of its set by the artist of a listing.
func drawn(b *matcher.Backend, l listing, co *matcher.CardObject) (*matcher.CardObject, error) {
	prints := keep(reprints(b, l, co, l.finish()), func(co *matcher.CardObject) bool {
		return sameArtist(l.artist, co.Artist) && l.agrees(co)
	})
	prints = narrow(prints, func(co *matcher.CardObject) bool { return matcher.Equals(l.artist, co.Artist) })
	if len(prints) == 0 {
		return nil, fmt.Errorf("%w: %q of %s, by %s", errElsewhere, l.title, l.set, l.artist)
	}
	if l.words != "" {
		prints = narrow(prints, l.saysName)
		prints = narrow(prints, l.saysLabel)
	}
	prints = l.closest(prints)
	if len(prints) > 1 {
		return nil, fmt.Errorf("%w: %q by %s on %s and %s", errAmbiguous, l.title, l.artist, prints[0], prints[1])
	}
	return prints[0], nil
}

// jointRE parts the names of a card that several drew.
var jointRE = regexp.MustCompile(` (?:&|//?) `)

// sameArtist reports whether two credits have an artist in common, since the
// shop can name one of the several who drew a card.
func sameArtist(a, b string) bool {
	return slices.ContainsFunc(jointRE.Split(a, -1), func(one string) bool {
		return slices.ContainsFunc(jointRE.Split(b, -1), func(other string) bool { return matcher.Equals(one, other) })
	})
}

// closest leaves out the languages, the borderless and the foils a listing does
// not say.
func (l *listing) closest(prints []*matcher.CardObject) []*matcher.CardObject {
	prints = narrow(prints, func(co *matcher.CardObject) bool {
		return co.Language == "English" || strings.Contains(l.words, co.Language)
	})
	prints = narrow(prints, func(co *matcher.CardObject) bool {
		return (co.BorderColor == "borderless") == strings.Contains(l.words, "Borderless")
	})
	return narrow(prints, func(co *matcher.CardObject) bool {
		return !slices.ContainsFunc(co.PromoTypes, func(label string) bool {
			// The artist said this one
			return !l.says(label) && (l.artist == "" || label != "japanshowcase")
		})
	})
}

// etch trades a printing for the one etched card of its name and set.
func etch(b *matcher.Backend, l listing, co *matcher.CardObject) *matcher.CardObject {
	etched := reprints(b, l, co, "etched")
	if len(etched) != 1 {
		return co
	}
	return etched[0]
}

// reprints returns the printings of a card in its set, in a finish.
func reprints(b *matcher.Backend, l listing, co *matcher.CardObject, finish string) []*matcher.CardObject {
	set, err := b.GetSet(co.SetCode)
	if err != nil {
		return nil
	}
	cards := set.Cards
	if l.set == secretLair {
		for _, code := range secretLairCodes {
			drops, err := b.GetSet(code)
			if err == nil && code != co.SetCode {
				cards = slices.Concat(cards, drops.Cards)
			}
		}
	}
	var prints []*matcher.CardObject
	for _, card := range cards {
		if card.Name != co.Name {
			continue
		}
		cardID, err := b.MatchID(card.UUID, l.foil, l.etched)
		if err != nil {
			continue
		}
		other, err := b.GetUUID(cardID)
		// The foil of a card with a star is a card of its own, and found twice
		twice := slices.ContainsFunc(prints, func(co *matcher.CardObject) bool { return co.UUID == cardID })
		if err == nil && other.Finish == finish && !twice {
			prints = append(prints, other)
		}
	}
	return prints
}

// keep returns the printings that pass.
func keep(prints []*matcher.CardObject, passes func(*matcher.CardObject) bool) []*matcher.CardObject {
	var kept []*matcher.CardObject
	for _, co := range prints {
		if passes(co) {
			kept = append(kept, co)
		}
	}
	return kept
}

// narrow is keep, unless nothing passes.
func narrow(prints []*matcher.CardObject, passes func(*matcher.CardObject) bool) []*matcher.CardObject {
	kept := keep(prints, passes)
	if len(kept) == 0 {
		return prints
	}
	return kept
}

func (l *listing) saysName(co *matcher.CardObject) bool {
	return strings.EqualFold(co.FlavorName, l.words)
}

func (l *listing) saysArtist(co *matcher.CardObject) bool {
	artist, _, _ := strings.Cut(l.words, " #")
	return strings.HasSuffix(co.Artist, artist)
}

func (l *listing) saysLabel(co *matcher.CardObject) bool {
	return !co.HasPromoType("serialized") && slices.ContainsFunc(co.PromoTypes, func(label string) bool {
		return !slices.Contains(vagueLabels, label) && l.says(label)
	})
}

// says reports whether a kind of promo starts the version, the "vault" of a
// "Vault Frame" or the "firstplacefoil" of a "Borderless First Place". The
// vague ones go without saying, and a scroll comes after its artist.
func (l *listing) says(label string) bool {
	words := strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(l.words, "Borderless "), " ", ""))
	return slices.Contains(vagueLabels, label) || strings.HasPrefix(words, strings.TrimSuffix(label, "foil")) || label == "scroll" && strings.HasSuffix(words, label)
}

// special reports a printing in a frame of its own, which is not how the shop
// calls an extended art.
func special(co *matcher.CardObject) bool {
	return co.HasFrameEffect("showcase") || co.BorderColor == "borderless" && !co.HasFrameEffect("extendedart")
}

// labelled reports a printing the shop would name a foil or a promo of.
func labelled(co *matcher.CardObject) bool {
	return slices.ContainsFunc(co.PromoTypes, func(label string) bool { return !slices.Contains(vagueLabels, label) })
}

var digitsRE = regexp.MustCompile(`\d+`)

// agrees reports whether a card has the finish, the old frame and the number of
// a listing, and is of the list it is filed in.
func (l *listing) agrees(co *matcher.CardObject) bool {
	if co.HasPromoType("prerelease") && strings.Contains(l.words, "SDCC") {
		return false
	}
	if strings.HasPrefix(l.words, "Retro") && !co.HasPromoType("retroframe") {
		return false
	}
	if l.foil != co.Foil || l.etched != co.Etched {
		return false
	}
	if l.set == listSet {
		return slices.Contains(listCodes, co.SetCode)
	}
	return l.number == "" || slices.Contains(digitsRE.FindAllString(co.Number, -1), l.number)
}
