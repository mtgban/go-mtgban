// Package sealedtitle reads the title of a marketplace listing for a sealed
// product - a booster box, a booster pack, an elite trainer box - and decides
// which sealed product of a game's catalogue it is, or why it is none.
//
// A title is read in three steps, in this order:
//
//  1. Gate (gate.go): the title as its seller wrote it is refused when it
//     sells more than one unit, a case, an opened product, a piece of one, a
//     graded one, a repack, or says it is not English.
//  2. Clean (clean.go): the words that say nothing about which product it
//     is - the game's names, "factory sealed", shipping, presale dates, a
//     set's code, the count of packs a box holds - are dropped.
//  3. Resolve: what is left goes to the catalogue's sealed resolver
//     (matcher.Backend.ResolveSealedTied), which answers one product, a tie,
//     or none; a product reached must then agree with what the title says
//     it is (a box, a blister, a display, a set the title names).
//
// The listing's segment (boxes or packs) only refuses a product of the other
// kind; it never picks between candidates. A wrong match is worse than none,
// so anything unsure is Ambiguous or Unmatched, never guessed.
package sealedtitle

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// The segment parts a listing is filed under, after the game's name and a
// slash ("Pokemon/boxes").
const (
	PartBoxes = "boxes"
	PartPacks = "packs"
)

// MethodSealedName is the method of a matched verdict: the title's name
// resolved to one sealed product.
const MethodSealedName = "sealed_name"

// versions are the matcher versions of the sealed pass, one family per game.
// A version changes whenever a rule or phrase list changes what a title
// matches to.
var versions = map[matcher.Game]string{
	matcher.GameMagic:    "ebay-sealed-magic-8",
	matcher.GamePokemon:  "ebay-sealed-pokemon-8",
	matcher.GameOnePiece: "ebay-sealed-onepiece-8",
	matcher.GameYuGiOh:   "ebay-sealed-yugioh-8",
}

// Games answers the games of the sealed pass: Magic, Pokemon, One Piece and
// Yu-Gi-Oh!.
func Games() []matcher.Game {
	return []matcher.Game{matcher.GameMagic, matcher.GamePokemon, matcher.GameOnePiece, matcher.GameYuGiOh}
}

// Version answers a game's sealed matcher version, "" for a game outside
// the sealed pass.
func Version(game matcher.Game) string {
	return versions[game]
}

// Row is one listing to match.
type Row struct {
	// ID names the listing; Title is the seller's title.
	ID, Title string
	// Segment is the listing's segment as stored: the game's name, a slash
	// and PartBoxes or PartPacks ("Pokemon/boxes").
	Segment string
}

// Matcher matches one game's sealed listings against its catalogue.
type Matcher struct {
	b    *matcher.Backend
	game matcher.Game
	// names are the game's own names, as sellers write them.
	names *regexp.Regexp
	// eras are the game's era names, nil for a game without them.
	eras *regexp.Regexp
	// vocabulary is every word of a set or sealed product name; a set code
	// in it is left for the resolver to read.
	vocabulary map[string]bool
	// bigrams are the pairs of words said one after the other in a set or
	// sealed product name.
	bigrams map[string]bool
	// possessives are the pairs of words a name says with a possessive "s"
	// between them ("marvel spider" for "Marvel's Spider-Man").
	possessives map[string]bool
	// codes are the game's set codes, lower case and without dashes.
	codes map[string]bool
	// sets are the words naming each set apart from the era it belongs to,
	// for the sets named by two or more.
	sets [][]string
	// characters are the Pokemon named in one word on a card, true for one
	// sellers may name a product's art by and false for one that names a set
	// too; nil for the other games.
	characters map[string]bool
	// waves are the waves a product is named in ("wave", its number and its
	// colour), each once.
	waves [][]string
	// unbracketed are the sealed products of each set by their name's words
	// outside brackets, keyed by the set's code and those words.
	unbracketed map[string][]string
}

// New builds a game's sealed matcher from its catalogue.
func New(game matcher.Game, b *matcher.Backend) (*Matcher, error) {
	if versions[game] == "" {
		return nil, fmt.Errorf("sealedtitle: %s is no game of the sealed pass", game)
	}
	if b == nil {
		return nil, errors.New("sealedtitle: no catalogue")
	}
	m := &Matcher{
		b:           b,
		game:        game,
		names:       regexp.MustCompile(`\b(?:` + gameNames[game] + `|` + commonNames + `)\b`),
		vocabulary:  map[string]bool{},
		bigrams:     map[string]bool{},
		possessives: map[string]bool{},
		codes:       map[string]bool{},
		unbracketed: map[string][]string{},
	}
	eras := eraNames[game]
	if eras != "" {
		m.eras = regexp.MustCompile(`\b(?:` + eras + `)\b`)
	}
	learn := func(name string) {
		ws := words(name)
		for i, w := range ws {
			m.vocabulary[w] = true
			if i > 0 {
				m.bigrams[ws[i-1]+" "+w] = true
			}
			if i > 1 && ws[i-1] == "s" {
				m.possessives[ws[i-2]+" "+w] = true
			}
		}
	}
	for code, set := range b.Sets {
		m.codes[strings.ReplaceAll(strings.ToLower(code), "-", "")] = true
		learn(set.Name)
		own := m.ownWords(set.Name)
		if len(own) >= 2 {
			m.sets = append(m.sets, own)
		}
	}
	for _, uuid := range b.AllSealedUUIDs {
		co := b.UUIDs[uuid]
		if co == nil {
			continue
		}
		learn(co.Name)
		key := unbracketedKey(co)
		m.unbracketed[key] = append(m.unbracketed[key], uuid)
		for _, match := range reWave.FindAllStringSubmatch(fold(co.Name), -1) {
			wave := []string{"wave", match[1], match[2]}
			if !slices.ContainsFunc(m.waves, func(w []string) bool { return slices.Equal(w, wave) }) {
				m.waves = append(m.waves, wave)
			}
		}
	}
	if game == matcher.GamePokemon {
		m.characters = characters(b)
	}
	return m, nil
}

// generic are the words a set's name shares with others' or with what any
// product is called; they name no set on their own.
var generic = map[string]bool{
	"the": true, "of": true, "and": true, "a": true, "an": true, "&": true, "+": true, "s": true,
	"base": true, "set": true, "edition": true, "booster": true, "pack": true, "packs": true, "box": true,
	"collection": true, "series": true, "expansion": true, "promos": true, "promo": true, "deck": true,
	"decks": true, "cards": true, "card": true, "game": true, "trading": true, "tcg": true, "vol": true,
	"volume": true, "special": true, "premium": true, "anniversary": true, "new": true, "player": true,
	"online": true,
}

// reOrdinal is an ordinal written in digits: "25th", "1st".
var reOrdinal = regexp.MustCompile(`^\d+(?:st|nd|rd|th)$`)

// ownWords are the words of a set's name that tell it apart: no era's name,
// no code, no number, no generic word.
func (m *Matcher) ownWords(name string) []string {
	text := line(words(fold(name)))
	if m.eras != nil {
		text = m.eras.ReplaceAllString(text, " ")
	}
	var own []string
	for _, w := range strings.Fields(text) {
		if generic[w] || reNumber.MatchString(w) || reOrdinal.MatchString(w) || reCodeShaped.MatchString(w) || m.names.MatchString(w) {
			continue
		}
		own = append(own, w)
	}
	return own
}

// Match reads one listing's title.
func (m *Matcher) Match(row Row) slabtitle.Verdict {
	findings := gate(row.Title)

	// A title the gate refuses is still read through to the product it
	// names, because the product's own name may answer for what the gate
	// read. A finding is reported unless every product the title reached
	// says its words (one of several tied products saying them is not
	// enough), and the reason reported is the first of those left.
	c := m.clean(row.Title)
	uuid, tied := m.reach(c)
	if uuid == "" && tied == nil || uuid != "" && !m.agrees(c.bare, uuid) {
		plain, reached := m.withoutArt(c.bare)
		if reached != "" {
			c.bare, uuid, tied = plain, reached, nil
		}
	}
	if uuid == "" && tied == nil {
		uuid, tied = m.byWave(c)
	}
	if uuid != "" && !m.agrees(c.bare, uuid) {
		uuid = ""
	}
	if uuid != "" {
		// A product the title says more of, or says beside another,
		// is refused for that; one it cannot be is no match.
		reason := m.fits(row.Title, c.bare, uuid)
		if reason == ReasonSeveralUnits {
			findings = append(findings, finding{ReasonSeveralUnits, "", 0})
		}
		if reason != "" {
			uuid = ""
		}
	}
	if uuid != "" {
		runs := m.otherRuns(row.Title, c.bare, uuid)
		if runs != nil {
			uuid, tied = "", runs
		}
	}
	reached := tied
	if uuid != "" {
		reached = []string{uuid}
	}
	var left []finding
	for _, f := range findings {
		if !m.excusedByAll(f, reached) {
			left = append(left, f)
		}
	}
	f, found := firstFinding(left)
	if found {
		return rejected(f.reason)
	}

	switch {
	case uuid != "":
		name := m.b.UUIDs[uuid].Name
		kind, part := productKind(name), segmentPart(row.Segment)
		if kind != "" && part != "" && kind != part {
			return rejected(ReasonWrongType)
		}
		v := slabtitle.Verdict{
			Status:    slabtitle.Matched,
			ProductID: m.productID(uuid),
			CardID:    uuid,
			Method:    MethodSealedName,
			Score:     1,
		}
		if saysDamaged(row.Title, name) {
			v.Reason = ReasonDamaged
		}
		return v
	case tied != nil:
		var ids []int64
		for _, candidate := range tied {
			id := m.productID(candidate)
			if id != 0 {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		return slabtitle.Verdict{
			Status:     slabtitle.Ambiguous,
			Reason:     ReasonSeveralProducts,
			Candidates: slices.Compact(ids),
		}
	}
	return slabtitle.Verdict{Status: slabtitle.Unmatched, Reason: ReasonNoProduct}
}

// characters are the Pokemon whose name is one word on a card, apart from
// the words that name a kind of product; false for one a set's name says.
func characters(b *matcher.Backend) map[string]bool {
	out := map[string]bool{}
	for _, uuid := range b.AllUUIDs {
		co := b.UUIDs[uuid]
		if co == nil || len(co.Colors) == 0 {
			continue
		}
		ws := words(co.Name)
		if len(ws) == 1 && !generic[ws[0]] && !productNouns[ws[0]] {
			out[ws[0]] = true
		}
	}
	for _, set := range b.Sets {
		for _, w := range words(set.Name) {
			if out[w] {
				out[w] = false
			}
		}
	}
	return out
}

// artSuffixes are what a card's name adds to the Pokemon's: "Umbreon ex".
var artSuffixes = map[string]bool{"ex": true, "gx": true, "v": true, "vmax": true, "vstar": true}

// artNames are the products named by the Pokemon right before them.
var artNames = map[string]bool{"box": true, "tin": true, "collection": true, "deck": true, "blister": true}

// withoutArt reads a title again without the one Pokemon it names, which
// sellers say of a product's art: "Ultra-Premium Collection Night Umbreon
// ex". It answers the title read and the product reached, or nothing when
// the Pokemon may be what tells the product: the title names a box, a tin or
// a collection by it ("Dragonite ex Box"), the product is a blister, a deck
// or a tin, which are told apart by their Pokemon, its own name says one or
// says nothing of its set, or another product of its set is named with the
// title's. "Celebrations" is read for either of two sets, and a Pokemon
// beside it may tell which.
func (m *Matcher) withoutArt(title string) (string, string) {
	ws := strings.Fields(title)
	at := -1
	for i, w := range ws {
		if art, named := m.characters[w]; named {
			if !art || at >= 0 && ws[at] != w {
				return "", ""
			}
			at = i
		}
	}
	if at < 0 || celebrations.MatchString(title) {
		return "", ""
	}
	name := ws[at]
	next := at + 1
	for next < len(ws) && (artSuffixes[ws[next]] || ws[next] == "booster") {
		next++
	}
	if next < len(ws) && artNames[ws[next]] && (artSuffixes[ws[at+1]] || next == at+1) {
		return "", ""
	}
	var plain []string
	for i, w := range ws {
		mega := w == "mega" && i+1 < len(ws) && ws[i+1] == name
		suffix := artSuffixes[w] && i > 0 && ws[i-1] == name
		if w != name && !mega && !suffix {
			plain = append(plain, w)
		}
	}
	// A title saying both a pack and a box says neither for certain.
	if slices.Contains(plain, "pack") && slices.ContainsFunc(plain, isBoxWord) {
		return "", ""
	}
	rest := line(plain)
	names := []string{rest}
	if m.eras != nil {
		names = append(names, line(strings.Fields(m.eras.ReplaceAllString(rest, " "))))
	}
	uuid, _ := m.reach(cleaned{names: names})
	if uuid == "" || !m.agrees(rest, uuid) {
		return "", ""
	}
	co := m.b.UUIDs[uuid]
	for _, w := range words(co.Name) {
		_, named := m.characters[w]
		if named || w == "blister" || w == "deck" || w == "tin" {
			return "", ""
		}
	}
	set := words(co.Edition)
	if !slices.ContainsFunc(words(co.Name), func(w string) bool { return !generic[w] && slices.Contains(set, w) }) {
		return "", ""
	}
	for _, other := range m.b.AllSealedUUIDs {
		kin := m.b.UUIDs[other]
		if kin != nil && kin.SetCode == co.SetCode && productSays(kin.Name, name) {
			return "", ""
		}
	}
	return rest, uuid
}

// runWords are the words a catalogue's bracket names a print run by:
// "[1st Edition]", "[Unlimited Edition]".
var runWords = []string{"1st", "unlimited", "limited"}

// unbracketedKey is a product's set code and the words of its name outside
// brackets and parentheses.
func unbracketedKey(co *matcher.CardObject) string {
	return co.SetCode + "|" + line(words(reAside.ReplaceAllString(co.Name, " ")))
}

// otherRuns answers the products a title stating no print run ties: the one
// it reached, named with a run ("Booster Box [Unlimited Edition]"), and those
// of its set named the same outside brackets ("Booster Box (24 count)") that
// the title agrees with and fits. It answers nil when there are none.
func (m *Matcher) otherRuns(title, cleaned, uuid string) []string {
	co := m.b.UUIDs[uuid]
	inside := words(strings.Join(reAside.FindAllString(co.Name, -1), " "))
	said := strings.Fields(cleaned)
	named := slices.ContainsFunc(runWords, func(w string) bool { return slices.Contains(inside, w) })
	stated := slices.ContainsFunc(runWords, func(w string) bool { return slices.Contains(said, w) })
	if !named || stated {
		return nil
	}
	runs := []string{uuid}
	for _, other := range m.unbracketed[unbracketedKey(co)] {
		if other != uuid && m.agrees(cleaned, other) && m.fits(title, cleaned, other) == "" {
			runs = append(runs, other)
		}
	}
	if len(runs) < 2 {
		return nil
	}
	slices.Sort(runs)
	return runs
}

// reWave is how a catalogue names the wave a product was printed in, by
// its number and the colour of its box: "Booster Box (Wave 1 - Blue)".
var reWave = regexp.MustCompile(`\(wave (\d+) - ([a-z]+)\)`)

// byWave reads a title that reached nothing again with the words of each
// wave a product is named in, which sellers leave out or say by the colour
// alone. A title saying "wave" or a wave's colour is read with the waves it
// names ("wave" and the number, or the colour) and no other; one saying
// neither is read with each, and ties the products they reach.
func (m *Matcher) byWave(c cleaned) (string, []string) {
	said := strings.Fields(c.bare)
	says := func(wave []string) bool {
		return slices.Contains(said, wave[2]) || slices.Contains(said, wave[0]) && slices.Contains(said, wave[1])
	}
	named := slices.Contains(said, "wave") || slices.ContainsFunc(m.waves, says)
	var reached []string
	for _, wave := range m.waves {
		if named && !says(wave) {
			continue
		}
		var names []string
		for _, name := range c.names {
			ws := strings.Fields(name)
			for _, w := range wave {
				if !slices.Contains(ws, w) {
					ws = append(ws, w)
				}
			}
			names = append(names, line(ws))
		}
		uuid, _ := m.reach(cleaned{names: names})
		if uuid != "" && !slices.Contains(reached, uuid) {
			reached = append(reached, uuid)
		}
	}
	switch len(reached) {
	case 0:
		return "", nil
	case 1:
		return reached[0], nil
	}
	slices.Sort(reached)
	return "", reached
}

// reach asks the resolver the cleaned names in turn. The first name that
// reaches one product, or ties between several, answers; a later name, read
// with fewer words, may only settle a tie on one of its products, so that
// dropping words never leads away from what the title said.
func (m *Matcher) reach(c cleaned) (string, []string) {
	var tied []string
	for _, name := range c.names {
		uuid, t := m.resolve(name)
		switch {
		case uuid != "" && (tied == nil || slices.Contains(tied, uuid)):
			return uuid, nil
		case t != nil && tied == nil:
			tied = t
		}
	}
	return "", tied
}

// distinct are the words that tell one kind of product from its kin. A title
// saying one is answered only by a product, or a set, whose name says it too:
// a "Blister Booster Pack" is no plain "Booster Pack", although the resolver
// forgives "blister" for being a word of some product in the game.
// Read by: agrees alone.
var distinct = []string{
	"blister", "tin", "tins", "display", "sleeved", "collector", "draft", "set", "play", "jumpstart",
	"bundle", "prerelease", "commander", "collection", "premium", "elite", "build", "deck", "starter",
	"structure", "mini", "special", "ultra", "super", "jumbo", "gift", "kit", "chest", "portfolio",
}

// agrees reports whether a product the resolver reached says what the title
// says it is. The resolver forgives a title any word of any set's name, so a
// title may name a kind of product, or a whole other set, that the product
// it reached is not.
func (m *Matcher) agrees(title, uuid string) bool {
	co := m.b.UUIDs[uuid]
	inName := map[string]bool{}
	for _, w := range words(co.Name + " " + co.Edition) {
		inName[w] = true
	}
	ws := strings.Fields(title)
	tw := map[string]bool{}
	for _, w := range ws {
		tw[w] = true
	}
	// A title naming a box alone is no pack, and the other way round; the
	// counts of what a box holds are gone from the title by now.
	// Magic's sellers call the booster box a display, and so do the others'
	// for the display that holds boxes; either is a box here. A title saying
	// both box and pack ("Booster Box 12 Pack") is read as neither, since a
	// seller's word order says less than a catalogue's.
	kind := saysKind(words(title))
	if kind != "" && productKind(co.Name) != "" && kind != productKind(co.Name) {
		return false
	}
	for _, w := range distinct {
		if tw[w] && !inName[w] {
			return false
		}
	}
	// Outside Magic a display holds boxes or packs, and the resolver reads a
	// title's "box" as a display; a display is reached only by a title saying
	// so.
	if m.game != matcher.GameMagic && productSays(co.Name, "display") && !tw["display"] {
		return false
	}
	for _, phrase := range lineNames[m.game] {
		if strings.Contains(" "+title+" ", " "+phrase+" ") && !strings.Contains(line(words(co.Name+" "+co.Edition)), phrase) {
			return false
		}
	}
	// A title saying every word that names another set, or two of them that
	// the product and its set do not say, names that set.
	for _, own := range m.sets {
		named, answered, unsaid := true, true, 0
		for _, w := range own {
			named = named && tw[w]
			answered = answered && inName[w]
			if tw[w] && !inName[w] {
				unsaid++
			}
		}
		if named && !answered || unsaid >= 2 {
			return false
		}
	}
	return true
}

// boosterBox is what a title calls a booster box once cleaned (a Magic
// seller's "booster display" included).
const boosterBox = "booster box"

// productTypes are the kinds of product a title may name beside a booster
// box: said with "booster box" by a title that reached one of them, they
// are two products ("Booster Box ETB").
// Read by: fits alone.
var productTypes = []string{"elite trainer box", "bundle", "collection", "tin", "blister", "deck", "kit"}

// fits reports what keeps a product the title reached from being the one
// unit it sells: ReasonSeveralUnits for a title naming a booster box beside
// another kind of product the reached one is, stating a multiple of the
// packs the product holds, or a small number beside its holder that the
// product is not named with; ReasonNoProduct for a booster box named beside a
// product that is none, or a count of packs the product cannot hold; "" when
// nothing does.
func (m *Matcher) fits(title, cleaned, uuid string) string {
	name := " " + line(words(m.b.UUIDs[uuid].Name)) + " "
	asked := " " + cleaned + " "
	// A name saying "booster" and a box is a booster box however it orders
	// them ("Extra Booster: ... Edition Box").
	isBoosterBox := strings.Contains(name, " booster ") && (strings.Contains(name, " box ") || strings.Contains(name, " display "))
	if strings.Contains(asked, " "+boosterBox+" ") && !isBoosterBox {
		for _, kind := range productTypes {
			if strings.Contains(name, " "+kind+" ") && strings.Contains(asked, " "+kind+" ") {
				return ReasonSeveralUnits
			}
		}
		return ReasonNoProduct
	}
	// A small number right before a holder is how many are sold, unless
	// the product or its set is named with it ("Base Set 2 Booster Box").
	co := m.b.UUIDs[uuid]
	named := words(co.Name + " " + co.Edition)
	for _, n := range besideUnits(title) {
		if !slices.Contains(named, strconv.Itoa(n)) {
			return ReasonSeveralUnits
		}
	}
	n := m.openingCount(title)
	if n > 0 && !slices.Contains(named, strconv.Itoa(n)) {
		return ReasonSeveralUnits
	}
	known := m.contentsOf(uuid)
	if len(known) == 0 {
		return ""
	}
	for _, n := range statedContents(title) {
		// A number the product is named with ("151 Booster Bundle") is its
		// name wherever the title says it.
		if slices.Contains(known, n) || n >= maxCount && strings.Contains(name, " "+strconv.Itoa(n)+" ") {
			continue
		}
		for _, k := range known {
			if n%k == 0 && n/k >= 2 {
				return ReasonSeveralUnits
			}
		}
		return ReasonNoProduct
	}
	return ""
}

// openingCount is a digit a title says right after the game's name, with no
// unit, product or other number after it: "Pokemon 2 Unova Heavy Hitters
// Premium Collection" sells two. Two digits there are the game's anniversary
// ("Pokemon 25 Celebrations"). It answers 0 for any other title.
func (m *Matcher) openingCount(title string) int {
	text := line(words(title))
	rest := text
	for {
		loc := m.names.FindStringIndex(rest)
		if loc == nil || loc[0] != 0 {
			break
		}
		rest = strings.TrimSpace(rest[loc[1]:])
	}
	ws := strings.Fields(rest)
	if rest == text || len(ws) < 2 || len(ws[0]) != 1 || !reNumber.MatchString(ws[0]) {
		return 0
	}
	n, next := count(ws[0]), ws[1]
	if n < 2 || productNouns[next] || unitWords[next] || reNumber.MatchString(next) || next == "x" {
		return 0
	}
	return n
}

// reNamedContents is the count of packs a product's name states: "(24
// packs)", "36 Count", "(80 mini packs)", "(50 ct)".
var reNamedContents = regexp.MustCompile(`\b(\d+) (?:booster |mini )?(?:packs|count|ct)\b`)

// standardContents are the counts of packs a game's products hold when their
// names state none, by the words the name says, longest first. A product
// matching none, or naming another container after those words ("Booster
// Box Case", "Booster Box ... Mini Box", "Elite Trainer Box and Tin"), has
// no count to check: the catalogues say nothing of what those hold.
var standardContents = map[matcher.Game][]struct {
	says   string
	counts []int
}{
	matcher.GameMagic: {
		// The Masters sets' collector boxes hold 4; the catalogue says so
		// (statedPacks), and a stated count below these replaces them.
		{"collector booster box", []int{12}},
		{"play booster box", []int{30, 36}},
		{"draft booster box", []int{24, 36}},
		{"set booster box", []int{30}},
		{"jumpstart booster box", []int{18, 24}},
		{"booster box", []int{24, 36}},
	},
	matcher.GamePokemon: {
		{"elite trainer box", []int{8, 9, 10, 11}},
		// A display of bundles holds ten of them.
		{"booster bundle display", []int{60}},
		{"booster bundle", []int{6}},
		{"enhanced booster box", []int{18, 36}},
		{"half booster box", []int{18}},
		{"booster box", []int{36}},
	},
	matcher.GameOnePiece: {
		{"booster box", []int{24}},
	},
	matcher.GameYuGiOh: {
		{"booster box", []int{24, 36}},
	},
}

// contentsOf is what a product holds, in packs: the count its name states;
// else its game's standard count, with the count the catalogue states
// added, or put in its place when smaller (a Masters collector box's 4);
// else the stated count alone; or none.
func (m *Matcher) contentsOf(uuid string) []int {
	says := line(words(m.b.UUIDs[uuid].Name))
	match := reNamedContents.FindStringSubmatch(says)
	if match != nil {
		return []int{count(match[1])}
	}
	stated := m.statedPacks(uuid)
	var known []int
	for _, s := range standardContents[m.game] {
		at := strings.Index(" "+says+" ", " "+s.says+" ")
		if at < 0 {
			continue
		}
		if slices.ContainsFunc(strings.Fields(says[at+len(s.says):]), func(w string) bool { return containerWords[w] }) {
			return nil
		}
		known = s.counts
		break
	}
	switch {
	case stated == 0:
		return known
	case len(known) == 0 || stated < slices.Min(known):
		return []int{stated}
	case slices.Contains(known, stated):
		return known
	}
	return append(slices.Clone(known), stated)
}

// statedPacks is the count of packs the catalogue says a product holds
// (Magic's catalogue lists contents; the others do not), or 0.
func (m *Matcher) statedPacks(uuid string) int {
	co := m.b.UUIDs[uuid]
	if m.b.Sets[co.SetCode] == nil {
		return 0
	}
	set := m.b.Sets[co.SetCode]
	for _, product := range set.SealedProduct {
		if product.UUID != uuid {
			continue
		}
		n := 0
		for _, c := range product.Contents["pack"] {
			n += c.Count
		}
		for _, c := range product.Contents["sealed"] {
			if strings.HasSuffix(strings.ToLower(c.Name), " pack") {
				n += c.Count
			}
		}
		return n
	}
	return 0
}

// productSays reports whether a name says a word.
func productSays(name, word string) bool {
	return slices.Contains(words(name), word)
}

// rejected is the verdict refusing a title for a reason.
func rejected(reason string) slabtitle.Verdict {
	return slabtitle.Verdict{Status: slabtitle.Rejected, Reason: reason}
}

// excusedByAll reports whether every product reached answers for a finding;
// with none reached nothing does.
func (m *Matcher) excusedByAll(f finding, reached []string) bool {
	if len(reached) == 0 {
		return false
	}
	for _, uuid := range reached {
		name := m.b.UUIDs[uuid].Name
		if !excused(f, name) && (f.contents == 0 || !slices.Contains(m.contentsOf(uuid), f.contents)) {
			return false
		}
	}
	return true
}

// resolve asks the catalogue's resolver for a cleaned name: one product's
// uuid, or the products it tied between, or neither.
func (m *Matcher) resolve(name string) (string, []string) {
	uuid, tied, err := m.b.ResolveSealedTied(name)
	if err != nil {
		return "", tied
	}
	return uuid, nil
}

// productID is a product's TCGplayer id, or 0 for one the catalogue has none
// for.
func (m *Matcher) productID(uuid string) int64 {
	id, err := strconv.ParseInt(m.b.UUIDs[uuid].Identifiers["tcgplayerProductId"], 10, 64)
	if err != nil {
		return 0
	}
	return id
}

// segmentPart is the part of a segment after its game: PartBoxes, PartPacks,
// or "" for one the matcher does not know.
func segmentPart(segment string) string {
	part := strings.ToLower(segment[strings.LastIndex(segment, "/")+1:])
	if part != PartBoxes && part != PartPacks {
		return ""
	}
	return part
}

// isBoxWord reports whether a word names a box.
func isBoxWord(w string) bool {
	return w == "box" || w == "boxes" || w == "display" || w == "displays"
}

// saysKind reads whether words say box and not pack (PartBoxes), pack and not
// box (PartPacks), or both or neither ("").
func saysKind(ws []string) string {
	box := slices.ContainsFunc(ws, isBoxWord)
	pack := slices.Contains(ws, "pack") || slices.Contains(ws, "packs")
	switch {
	case box && !pack:
		return PartBoxes
	case pack && !box:
		return PartPacks
	}
	return ""
}

// productKind reads from a product's name whether it is a box or a pack:
// PartBoxes for a name saying box or display, PartPacks for one saying pack,
// and "" for one saying neither (a booster bundle, a tin), which stands in
// either segment. The words outside brackets are read, or the whole name
// when those say no container: "Booster Bundle (35 mini packs)" is a bundle.
// A name saying both is what its last container word says: "Duelist Pack:
// Crow Booster Box" is a box, "Box Topper Pack" a pack, and "... Trainer Box
// and Booster Bundle" a bundle, which stands in either.
func productKind(name string) string {
	ws := words(reAside.ReplaceAllString(name, " "))
	if !slices.ContainsFunc(ws, func(w string) bool { return containerWords[w] }) {
		ws = words(name)
	}
	kind := saysKind(ws)
	if kind != "" || !slices.ContainsFunc(ws, isBoxWord) {
		return kind
	}
	for i := len(ws) - 1; i >= 0; i-- {
		switch {
		case isBoxWord(ws[i]):
			return PartBoxes
		case ws[i] == "pack" || ws[i] == "packs":
			return PartPacks
		case containerWords[ws[i]] && ws[i] != "booster":
			return ""
		}
	}
	return ""
}
