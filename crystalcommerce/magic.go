package crystalcommerce

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
)

// letteredRE finds a championship deck's basic land told by a letter, "Tempest
// B", where the datastore numbers its arts.
var letteredRE = regexp.MustCompile(`^(?:Tempest|\d+th Edition) [A-D]$`)

// schemeSets are the sets of oversized schemes.
var schemeSets = []string{"Archenemy Schemes", "Archenemy: Nicol Bolas Schemes", "DCI Promos"}

// shelfSets are the sets of the shelves that hold several, the first with a
// card being its own.
var shelfSets = map[string][]string{
	"Archenemy Schemes":           schemeSets,
	"Archenemy Schemes Oversized": schemeSets,
	"Secret Lair Drop":            {"Secret Lair Drop", "Secret Lair Promo"},
	"Teenage Mutant Ninja Turtles Commander": {
		"Teenage Mutant Ninja Turtles Commander", "Teenage Mutant Ninja Turtles Source Material",
	},
}

// frames are the wordings of a frame that is not the plain one.
var frames = []string{"Alternate Art", "Borderless", "Dungeon Module", "Extended Art", "Showcase"}

// oddsRE finds the art cards and lots of lands named as such, which the
// matcher knows no card by.
var oddsRE = regexp.MustCompile(`\bArt Card\b|-Land Draft Set: `)

// artRE finds the letter telling two arts apart, "(a) - (red whip)".
var artRE = regexp.MustCompile(`^[ab]$`)

// matchMagic leaves the wording to the matcher, then settles what it finds
// several of and checks the frame it lands on.
func matchMagic(b *matcher.Backend, l listing) (string, error) {
	if l.edition == "Artist Proof" {
		return "", matcher.ErrUnsupported
	}
	if l.edition == "Vintage Magic Singles" {
		// "Armageddon - Fourth Edition"
		for i, word := range l.words {
			_, err := b.GetSetByName(setNamed(b.Game, word))
			if err == nil {
				l.edition, l.words = word, slices.Delete(slices.Clone(l.words), i, i+1)
				break
			}
		}
	}
	if slices.ContainsFunc(l.words, letteredRE.MatchString) {
		return "", fmt.Errorf("%w: %q", errAmbiguous, l.words)
	}
	_, err := b.SearchEquals(l.name)
	if err != nil {
		// "Cecil Harvey Tymna the Weaver - Tymna the Weaver (Showcase)"
		for _, word := range l.words {
			_, err := b.SearchEquals(word)
			if err == nil && strings.HasSuffix(l.name, " "+word) {
				l.name = word
				break
			}
		}
	}
	who, isEmblem := strings.CutSuffix(l.name, " Emblem")
	if err != nil && isEmblem && !strings.Contains(who, "//") {
		l.name = emblem(b, l.edition, who)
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
	reframed := slices.Contains(l.words, "Future Frame") || slices.Contains(l.words, "White Border")
	if reframed && strings.Contains(in.Edition, "Mystery Booster") && in.Edition != "Mystery Booster Commander Edition" {
		in.Edition = "Mystery Booster 2"
	}
	if slices.Contains(l.words, "2024 Standard Showdown") {
		in.Edition = "MKM Standard Showdown"
	}
	year := eventYearRE.FindStringSubmatch(wording)
	if year != nil && holds(b, eventSets[year[1]]+" "+year[2], l.name) {
		in.Edition = eventSets[year[1]] + " " + year[2]
	}
	launch := slices.Contains(l.words, "Launch Promo")
	if launch {
		in.Edition = "Launch Party & Release Event Promos"
	}
	if slices.Contains(basicLands, l.name) {
		if l.edition == "Promos - Judge" && slices.Equal(l.words, []string{"Judge Promo"}) {
			// Pastimes words those of 2014 "Full Art" and "DCI Judge Promo"
			in.Edition = "Judge Gift Cards 2023"
		}
		id, err := landPrint(b, l, in.Edition)
		if id != "" || err != nil {
			return id, err
		}
	}
	if slices.ContainsFunc(l.words, deckOnlyRE.MatchString) {
		id := deckOnly(b, l)
		if id != "" {
			return id, nil
		}
	}
	if l.prereleaseYear() != 0 {
		id := prerelease(b, l)
		if id != "" {
			return id, nil
		}
	}
	version := l.number
	if len(l.words) == 1 && version == "" {
		version = strings.TrimPrefix(l.words[0], "Version ")
	}
	if versionRE.MatchString(version) {
		id, found := versioned(b, in.Edition, l.name, version)
		if found {
			return id, nil
		}
	}
	for _, name := range shelfSets[in.Edition] {
		if holds(b, name, l.name) {
			in.Edition = name
			break
		}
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
	if err != nil && oddsRE.MatchString(l.name) {
		return "", matcher.ErrUnsupported
	}
	if err != nil {
		return "", err
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(l.words, eventRE.MatchString) && !promo(b, co) {
		co, err = eventPrint(b, in, l.words, co)
		if err != nil {
			return "", err
		}
		return co.UUID, nil
	}
	if astray(b, edition, co) {
		return "", fmt.Errorf("%w: %q is no set of %s", errElsewhere, edition, co)
	}
	if len(l.words) == 0 && l.number == "" && sister(b, edition, co) {
		return "", fmt.Errorf("%w: %q for %s", errAmbiguous, edition, co)
	}
	if l.prereleaseYear() > released(b, co)+1 {
		// The shops are at times a year off, but this is a later card
		return "", fmt.Errorf("%w: %d on %s", errElsewhere, l.prereleaseYear(), co)
	}
	if co.HasPromoType("prerelease") && slices.Contains(l.words, "Media Promo") {
		return "", fmt.Errorf("%w: %q on %s", errElsewhere, l.words, co)
	}
	if launch && !co.HasPromoType("release") && !co.HasPromoType("draftweekend") {
		return "", fmt.Errorf("%w: %q on %s", errElsewhere, l.words, co)
	}
	cardID, err = reframe(b, l, co)
	if err != nil {
		return "", err
	}
	co, err = b.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	if l.shiny() && !co.Foil && !co.Etched {
		// The matcher settles for the nonfoil of a card with no foil
		return "", fmt.Errorf("%w: %q on %s", errElsewhere, l.finish, co)
	}
	return cardID, nil
}

// mixedRE finds the shelves holding cards of any set.
var mixedRE = regexp.MustCompile(`(?i)\bpromos?\b|pre-?release|\bFNM\b|friday night|mystery booster|the list\b|judge|gateway|shooting star|\bmisc|promotional|universes beyond|planeswalker deck|world championship`)

var (
	// eventRE finds the wording of a promo handed out at an event
	eventRE = regexp.MustCompile(`\bSDCC\b|^Arena \d{4}$|\bFNM\b|\b(?i:Buy[- ]a[- ]Box)\b|\bLaunch Promo\b|\bPrerelease\b`)

	eventYearRE = regexp.MustCompile(`\b(SDCC|Arena|FNM) (\d{4})\b`)
)

// eventSets name the yearly set of an event.
var eventSets = map[string]string{
	"Arena": "Arena League",
	"FNM":   "Friday Night Magic",
	"SDCC":  "San Diego Comic-Con",
}

// promo reports whether a printing is a promo, of a set of them or in its own.
func promo(b *matcher.Backend, co *matcher.CardObject) bool {
	set, found := b.Sets[co.SetCode]
	return len(co.PromoTypes) > 0 || found && (set.Type == "promo" || set.Type == "memorabilia")
}

// eventPrint finds the promo of a listing that a shop files under the set of
// the ordinary card, which the matcher then takes it for.
func eventPrint(b *matcher.Backend, in matcher.InputCard, said []string, plain *matcher.CardObject) (*matcher.CardObject, error) {
	names := []string{setName(b, plain) + " Promos"}
	year := eventYearRE.FindStringSubmatch(strings.Join(said, " "))
	if year != nil {
		names = []string{eventSets[year[1]] + " " + year[2]}
	}
	if year != nil && year[1] == "FNM" {
		// Those of 2018 on are kept with the set's
		names = append(names, setName(b, plain)+" Promos")
	}
	for _, name := range names {
		set, err := b.GetSetByName(name)
		if err != nil {
			continue
		}
		try := matcher.InputCard{Name: plain.Name, Edition: name, Variation: in.Variation, Foil: in.Foil}
		cardID, err := b.Match(&try)
		if err != nil {
			continue
		}
		co, err := b.GetUUID(cardID)
		if err == nil && co.SetCode == set.Code && (!in.Foil || co.Foil || co.Etched) {
			return co, nil
		}
	}
	return nil, fmt.Errorf("%w: %q on %s", errElsewhere, said, plain)
}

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
// the listing's set, finish, frame, artist and, on The List, source. Those of
// several sets are left alone, a finish saying nothing of the set.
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
		// or of one that came with it, as the Mystical Archive did
		held = keep(held, func(co *matcher.CardObject) bool {
			return co.SetCode == set.Code || b.Sets[co.SetCode].ParentCode == set.Code
		})
	}
	held = settleSet(b, l, held)
	if slices.ContainsFunc(held, func(co *matcher.CardObject) bool { return co.SetCode != held[0].SetCode }) {
		return nil
	}
	held = settleFrame(l, held)
	held = keep(held, func(co *matcher.CardObject) bool { return co.Etched == l.etched() })
	held = keep(held, func(co *matcher.CardObject) bool { return (co.Foil || co.Etched) == l.shiny() })
	held = keep(held, func(co *matcher.CardObject) bool { return slices.Contains(l.words, co.Artist) })
	held = keep(held, func(co *matcher.CardObject) bool { return slices.Contains(l.words, "Full Art") && co.IsFullArt })
	return keep(held, func(co *matcher.CardObject) bool {
		source, _, found := strings.Cut(co.Number, "-")
		return found && (source == l.number || slices.Contains(l.words, source))
	})
}

// yearRE finds the year of a prerelease, "Blast Zone (2022)".
var yearRE = regexp.MustCompile(`^20\d\d$`)

// prereleaseYear is when a prerelease card listed with its year came out, or 0.
func (l listing) prereleaseYear() int {
	if !slices.Equal(l.words, []string{"Prerelease Promo"}) || !yearRE.MatchString(l.number) {
		return 0
	}
	year, _ := strconv.Atoi(l.number)
	return year
}

func released(b *matcher.Backend, co *matcher.CardObject) int {
	date, _, _ := strings.Cut(b.Sets[co.SetCode].ReleaseDate, "-")
	year, _ := strconv.Atoi(date)
	return year
}

// prerelease finds the one prerelease card of a name in a year, which the
// matcher does not read: "Temple of Malady" was one in 2019 and in 2020.
func prerelease(b *matcher.Backend, l listing) string {
	cardIDs, err := b.SearchEquals(l.name)
	if err != nil {
		return ""
	}
	var fits []string
	for _, cardID := range cardIDs {
		co, err := b.GetUUID(cardID)
		if err != nil || !co.HasPromoType(magic.PromoTypePrerelease) || co.Language != "English" {
			continue
		}
		if released(b, co) == l.prereleaseYear() && (co.Foil || !l.shiny()) {
			fits = append(fits, cardID)
		}
	}
	if len(fits) != 1 {
		return ""
	}
	return fits[0]
}

// settleSet narrows the cards of a promo pack to the latest there were when it
// came out: it holds cards of the sets before its own, a reprint in its latest
// version.
func settleSet(b *matcher.Backend, l listing, held []*matcher.CardObject) []*matcher.CardObject {
	date := func(co *matcher.CardObject) string { return b.Sets[co.SetCode].ReleaseDate }
	name, packed := strings.CutPrefix(l.edition, "Promo Pack: ")
	pack, err := b.GetSetByName(setNamed(b.Game, name))
	if !packed || err != nil {
		return held
	}
	latest := ""
	for _, co := range held {
		if b.Sets[co.SetCode].Type == "promo" && date(co) <= pack.ReleaseDate {
			latest = max(latest, date(co))
		}
	}
	return keep(held, func(co *matcher.CardObject) bool {
		return b.Sets[co.SetCode].Type == "promo" && date(co) == latest
	})
}

// rareFoils mark the printings the shops never list by their frame alone.
var rareFoils = []string{
	magic.PromoTypeHeadliner, magic.PromoTypeNeonInk, magic.PromoTypeSurgeFoil, magic.PromoTypeTextured,
}

// settleFrame narrows the printings of a listing told by its frame alone. One
// both showcase and borderless is listed as "Borderless".
func settleFrame(l listing, held []*matcher.CardObject) []*matcher.CardObject {
	if len(l.words) != 1 || !l.saysFrame() {
		return held
	}
	held = keep(held, func(co *matcher.CardObject) bool { return !slices.ContainsFunc(rareFoils, co.HasPromoType) })
	if l.words[0] == "Showcase" {
		held = keep(held, func(co *matcher.CardObject) bool {
			return co.HasFrameEffect(magic.FrameEffectShowcase) && co.BorderColor != magic.BorderColorBorderless
		})
	}
	return held
}

// emblem finds the name of a set's emblem from its planeswalker's first, "Jace"
// for "Jace, Unraveler of Secrets", or gives it back where not just one fits.
func emblem(b *matcher.Backend, edition, who string) string {
	own, err := b.GetSetByName(setNamed(b.Game, edition))
	if err != nil {
		return who + " Emblem"
	}
	sets := []*matcher.Set{own}
	tokens, err := b.GetSetByName(own.Name + " Tokens")
	if err == nil && tokens != own {
		sets = append(sets, tokens)
	}
	var names []string
	for _, set := range sets {
		for _, card := range set.Cards {
			named := words(card.Name)
			if !strings.HasSuffix(card.Name, " Emblem") || slices.Contains(names, card.Name) {
				continue
			}
			if !slices.ContainsFunc(words(who), func(word string) bool { return !slices.Contains(named, word) }) {
				names = append(names, card.Name)
			}
		}
	}
	if len(names) != 1 {
		return who + " Emblem"
	}
	return names[0]
}

// deckOnlyRE finds the wording of the cards found only in the decks sold
// beside Core Set 2020, numbered after its own.
var deckOnlyRE = regexp.MustCompile(`^(?:Welcome|Spellslinger) Deck Exclusive$`)

func deckOnly(b *matcher.Backend, l listing) string {
	set, err := b.GetSetByName("Core Set 2020")
	if err != nil {
		return ""
	}
	for _, card := range set.Cards {
		number, _ := strconv.Atoi(card.Number)
		if card.Name == l.name && !l.shiny() && number > set.BaseSetSize {
			return card.UUID
		}
	}
	return ""
}

// reframe trades a printing whose frame is not the one listed for the one of
// its set that is: the matcher passes over a "Showcase" it cannot place, and
// takes an etched card for a plain one. A number settles the frame by itself,
// but not that it is etched. A frame the set does not have is refused.
func reframe(b *matcher.Backend, l listing, co *matcher.CardObject) (string, error) {
	if co.SetCode == "PLST" && l.saysFrame() {
		// It has no frames of its own, "ZNR-290" being Zendikar Rising's 290
		code, number, _ := strings.Cut(co.Number, "-")
		for _, card := range b.MatchInSetNumber(co.Name, code, number) {
			if l.framed(&matcher.CardObject{Card: card}) {
				return co.UUID, nil
			}
		}
	}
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
	case slices.Contains(l.words, "Thick Stock"):
		return co.HasPromoType("thick")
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

// versionRE finds which of its two prints a card of an old set is of, as
// TCGplayer counts them.
var versionRE = regexp.MustCompile(`^[12]$`)

// versions are how the numbers of those prints end: the two arts of a
// Homelands common, and the Portal cards printed again with a reminder text
// for the demo game.
var versions = map[string]map[string]*regexp.Regexp{
	"Homelands": {"1": regexp.MustCompile(`a$`), "2": regexp.MustCompile(`b$`)},
	"Portal":    {"1": regexp.MustCompile(`\d$`), "2": regexp.MustCompile(`d$`)},
}

// versioned finds a print of a card that has both of them.
func versioned(b *matcher.Backend, edition, name, version string) (string, bool) {
	set, _ := b.GetSetByName(edition)
	if set == nil {
		return "", false
	}
	found := map[string]string{}
	for said, ending := range versions[edition] {
		for _, card := range set.Cards {
			if card.Name == name && ending.MatchString(card.Number) {
				found[said] = card.UUID
			}
		}
	}
	return found[version], len(found) == 2 && found[version] != ""
}

// basicLands are in the order TCGplayer counts them, where the datastore goes
// by color.
var basicLands = []string{"Forest", "Island", "Mountain", "Plains", "Swamp"}

// landPackRE finds which pack of five a promo land came in, "APAC Set 2" and
// "Broceliande ES2".
var landPackRE = regexp.MustCompile(`^(APAC Set |.*\bES)([123])$`)

// landShifts are how far the numbers of an old set's lands run behind the
// datastore's, the arts being in one order in both.
var landShifts = map[string]map[string]int{
	"Mirage":  {"Forest": 55, "Island": 38, "Mountain": 42, "Plains": 25, "Swamp": 28},
	"Tempest": {"Forest": 39, "Island": 22, "Mountain": 24, "Plains": 7, "Swamp": 5},
}

// landPrint finds a basic land numbered in a way of the shops' own, and
// nothing of any other.
func landPrint(b *matcher.Backend, l listing, edition string) (string, error) {
	if l.shiny() {
		return "", nil
	}
	listed, _ := strconv.Atoi(l.number)
	if edition == "Portal" && l.name == "Mountain" && listed == 211 {
		// The shops' first art and the datastore's last
		return "", fmt.Errorf("%w: number %d", errAmbiguous, listed)
	}
	number := 0
	shift, shifted := landShifts[edition][l.name]
	if shifted {
		number = listed + shift
	}
	for _, word := range l.words {
		pack := landPackRE.FindStringSubmatch(word)
		if pack == nil {
			continue
		}
		edition = "European Land Program"
		if pack[1] == "APAC Set " {
			edition = "Asia Pacific Land Program"
		}
		nth, _ := strconv.Atoi(pack[2])
		number = 5*(nth-1) + slices.Index(basicLands, l.name) + 1
	}
	set, err := b.GetSetByName(edition)
	if err != nil || number == 0 {
		return "", nil
	}
	for _, card := range set.Cards {
		if card.Name == l.name && card.Number == strconv.Itoa(number) {
			return card.UUID, nil
		}
	}
	return "", nil
}

// holds reports whether a set has a card.
func holds(b *matcher.Backend, edition, name string) bool {
	set, err := b.GetSetByName(edition)
	return err == nil && slices.ContainsFunc(set.Cards, func(card matcher.Card) bool { return card.Name == name })
}
