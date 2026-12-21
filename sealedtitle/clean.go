package sealedtitle

import (
	"regexp"
	"slices"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// The cleaning hands the resolver a name it can work with. The resolver asks
// that every word of a product's name be said, and refuses a title saying a
// word that neither the product, its set, nor any of the game's set names
// accounts for; so a seller's "Factory Sealed NEW Ships Fast" has to go, and
// what is left should be the product's own words. Nothing here adds a word a
// title did not say.

// gameNames are the ways sellers write each game's name, the publisher's
// included.
var gameNames = map[matcher.Game]string{
	matcher.GameMagic:    `magic the gathering|magicthe gathering|magic gathering|mtg|wizards of the coast|wotc|woc`,
	matcher.GamePokemon:  `the pokemon company|pokemon|ptcg|tpci|nintendo`,
	matcher.GameOnePiece: `one piece card game|one piece|bandai namco|bandai|optcg|opcg`,
	matcher.GameYuGiOh:   `yu gi oh|yugioh|yu gi|ygo|konami|upper deck`,
}

// commonNames are what sellers call any of the games.
const commonNames = `trading card game|card game|trading cards|tcg|ccg|tgc`

// eraNames are the names of a game's eras, which sellers put before a set's
// name ("Scarlet & Violet Destined Rivals") and which are also the name of
// the era's first set. Said beside another set's name they tie the two, so a
// tie, or a title reaching nothing, is asked again without them.
var eraNames = map[matcher.Game]string{
	matcher.GamePokemon: `mega evolutions?|scarlet (?:& |and )?violet|s (?:& )?v|sword (?:& |and )?shield|swsh|` +
		`sun (?:& |and )?moon|black (?:& |and )?white|diamond (?:& |and )?pearl|heartgold (?:& |and )?soulsilver|` +
		`hgss|xy|sv|sm|me|bw|dp`,
	matcher.GameMagic: `universes beyond|ub`,
}

// lineNames are the product lines a title may name without naming a set: a
// title saying one is answered only by a product, or a set, that says it too.
// "Secret Lair" names a line of drops, and its words are forgiven in any
// title, so without this a drop's bundle reaches the set's own bundle.
var lineNames = map[matcher.Game][]string{
	matcher.GameMagic: {"secret lair"},
}

// shorthand is a seller's shorthand: what it is spelled out as, and the words
// that, said already, make it a repeat to drop.
type shorthand struct {
	re         *regexp.Regexp
	with, said string
}

// rewrites spell a seller's shorthand out the way the catalogue does. A
// shorthand said beside its spelled-out name is dropped instead, because a
// set's word said twice tells the resolver a second product is named.
var rewrites = []shorthand{
	{regexp.MustCompile(`\b1st ed\b`), "1st edition", ""},
	{regexp.MustCompile(`\betbs?\b`), "elite trainer box", "elite trainer"},
	{regexp.MustCompile(`\bupc\b`), "ultra premium collection", "ultra premium"},
	{regexp.MustCompile(`\bspc\b`), "super premium collection", "super premium"},
	{regexp.MustCompile(`\beng\b`), "english", ""},
	{regexp.MustCompile(`\benglish edition\b`), "english", ""},
	// A booster bundle comes in a box of its own; the catalogue names the
	// bundle.
	{regexp.MustCompile(`\bbundle box\b`), "bundle", ""},
	{regexp.MustCompile(`\bminibox(es)?\b`), "mini box$1", ""},
	{regexp.MustCompile(`\bcentre\b`), "center", ""},
	{regexp.MustCompile(`\btmnt\b`), "teenage mutant ninja turtles", "teenage mutant"},
}

// gameRewrites are a game's own shorthand, read like the rewrites.
var gameRewrites = map[matcher.Game][]shorthand{
	// Sellers call the 30th anniversary sets by the anniversary; the
	// catalogue calls them the celebration.
	matcher.GamePokemon: {
		{regexp.MustCompile(`\b30th anniversary\b`), "30th celebration", "celebration"},
		{regexp.MustCompile(`\b(day|night) edition\b`), "$1", ""},
		// The catalogue names no display of boosters: it is the booster box.
		{regexp.MustCompile(`\bbooster display(?: box)?\b`), "booster box", ""},
		{regexp.MustCompile(`\b(tin|chest) box\b`), "$1", ""},
	},
}

// unovaSets are Pokemon's twin sets, Black Bolt and White Flare, which
// sellers name together on the collections that hold packs of both. The
// catalogue files those under one set and names them for Unova, so beside
// that word the pair names no set.
var unovaSets = regexp.MustCompile(`\bblack bolt (?:(?:&|and|\+) )?white flare\b`)

// celebrations is the plural sellers give Pokemon's 30th anniversary set,
// "30th Celebration". Left alone it names the 25th anniversary's set,
// "Celebrations", which sells an elite trainer box and an ultra-premium
// collection too; a title that also says "30th" means the later set.
var (
	celebrations = regexp.MustCompile(`\bcelebrations\b`)
	thirtieth    = regexp.MustCompile(`\b30th\b`)
)

// rewrite replaces a shorthand with its spelled-out name, or, when the title
// already says that name, with nothing but what the shorthand shares with it.
func rewrite(text string, re *regexp.Regexp, with, said string) string {
	if said == "" || !strings.Contains(text, said) {
		return re.ReplaceAllString(text, with)
	}
	return re.ReplaceAllStringFunc(text, func(match string) string {
		var kept []string
		for _, w := range strings.Fields(match) {
			if strings.Contains(" "+with+" ", " "+w+" ") && !strings.Contains(said, w) {
				kept = append(kept, w)
			}
		}
		return " " + strings.Join(kept, " ") + " "
	})
}

// displayRewrites say what a title's "display" sells. A Magic seller's
// "Booster Display" and "Display Box" are the booster box; elsewhere a
// "Display Box" is the display holding the boxes or packs, which the
// catalogues name apart from the box ("Build & Battle Box Display").
var displayRewrites = map[bool][]struct {
	re   *regexp.Regexp
	with string
}{
	true: {
		{regexp.MustCompile(`\bbooster display\b`), "booster box"},
		{regexp.MustCompile(`\bdisplay box(es)?\b`), "box"},
		{regexp.MustCompile(`\bbox display\b`), "box"},
	},
	false: {
		{regexp.MustCompile(`\bdisplay box(es)?\b`), "display"},
		{regexp.MustCompile(`\bbox display\b`), "display"},
	},
}

// pokemonCenter is the sellers' shorthand for the editions Pokemon's own
// store sells.
var pokemonCenter = regexp.MustCompile(`\b(?:pc|pkc)\b`)

// reDate is a date written with slashes, read before the slashes become
// spaces: "1/29", "12/4/26".
var reDate = regexp.MustCompile(`\b\d{1,2}/\d{1,2}(?:/\d{2,4})?\b`)

// months are the months a presale date is written with.
const months = `jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec|january|february|march|april|june|july|` +
	`august|september|october|november|december`

// damaged are the words for damage to a product's packaging, which is still
// the product: "dented", "minor box damage", "shelf wear". Said alone they
// are noise words (noiseWords), which a name saying them keeps ("Damage
// Counter Box"); the phrases here take the packaging's own word with them,
// so that a damaged "box" names no box.
const damaged = `damaged?|dents?|dented|dings?|dinged|wear|defects?|tears?|creases?|creased|crushed|scuffs?|scuffed`

// damagedBox is a box said to be damaged: "minor box damage", "box wear",
// "damaged box". Its "box" goes with the damage only when the title names a
// box elsewhere; said once, the box may be the product's own word ("Booster
// Box Wear"), and stays. It is the box a loose pack came out of, and goes,
// when the title names a pack before it or says "packs" or "from" right
// before it ("Booster Pack box damage", "from a damaged box").
var damagedBox = regexp.MustCompile(`\b(?:(?:(?:minor|small|slight|tiny) )?box (?:` + damaged + `)|` +
	`(?:damaged|dented|dinged|creased|crushed|scuffed) box)\b`)

// dropDamagedBox drops what a title says of a damaged box.
func dropDamagedBox(text string) string {
	boxes := 0
	for _, w := range strings.Fields(text) {
		if w == "box" {
			boxes++
		}
	}
	var b strings.Builder
	last := 0
	for _, loc := range damagedBox.FindAllStringIndex(text, -1) {
		// start is where the phrase begins, its article included.
		start := loc[0]
		at := reArticles.FindStringIndex(text[last:start])
		if at != nil {
			start = last + at[0]
		}
		before := strings.Fields(text[:start])
		loose := slices.Contains(before, "pack") ||
			len(before) > 0 && (before[len(before)-1] == "packs" || before[len(before)-1] == "from")
		if !loose {
			start = loc[0]
		}
		b.WriteString(text[last:start])
		if boxes < 2 && !loose {
			b.WriteString(" box ")
		} else {
			b.WriteString(" ")
		}
		last = loc[1]
	}
	return b.String() + text[last:]
}

// reArticles are the words that may stand between "from" and a damaged
// box, at the end of what comes before it.
var reArticles = regexp.MustCompile(`\b(?:(?:a|an|the|my) )+$`)

// noise are the phrases that say nothing about which product a title names:
// condition, damage to the packaging, shipping, presale, the seller's own
// flourish, a single unit said out loud.
var noise = regexp.MustCompile(`\b(?:` +
	`(?:minor|small|slight|tiny) (?:(?:corner|shelf|seal|wrap|packaging) )?(?:` + damaged + `)(?: (?:corners?|packaging))?|` +
	`(?:corner|shelf|seal|wrap|packaging) (?:` + damaged + `)|` +
	`(?:damaged|dented|dinged|creased|crushed|scuffed) (?:corners?|packaging|wrap|seal)|` +
	`(?:(?:minor|small|slight|tiny) )?holes? in (?:the )?(?:seal|wrap|plastic|shrink)|` +
	`factory sealed|brand new|new in box|in hand|in stock|nm m|near mint|` +
	`ships? (?:now|today|fast|free|asap|tomorrow|quick|quickly|same day|next day|immediately)|` +
	`(?:free|fast|quick|same day|expedited|tracked) shipping|fast ship|free ship|` +
	`us seller|usa seller|trusted seller|us stock|` +
	`pre ?orders?|pre ?sales?|read (?:the )?(?:description|desc)|see (?:pics|photos|pictures|description)|` +
	`clean wrap|shrink ?wrap(?:ped)?|black friday|never (?:been )?opened|not opened|nothing missing|none missing|` +
	`ships? from (?:the )?[a-z]+|(?:\d+ )?(?:bonus )?(?:promo cards?|promos?) included|(?:bf )?doorbuster(?: \d+)?|(?:xmas|christmas|holiday|great) gift|` +
	`(?:random|assorted) (?:pack |cover |box )?art(?:work)?s?|(?:pack )?art(?:work)? (?:varies|random|may vary)|` +
	`\d+ ?(?:ct|pk|pks|pcs|count)|(?:qty|quantity) \d+|1 x|x 1|1x|x1|one 1|` +
	`(?:` + months + `) \d{1,2}|\d{1,2} (?:` + months + `)` +
	`)\b`)

// extras are what a seller adds to a product without selling a second one,
// said after "+", "&", "with" or "w/": a promo, a coin, a box topper.
var extras = regexp.MustCompile(`(?:^| )(?:w|with|\+|and|&) (?:\d+ )?(?:foil )?` +
	`(?:promo cards?|promos?|coins?|pins?|box toppers?|toppers?)\b`)

// artNamed is the art a pack is printed with, named after the pack: "Booster
// Pack Charizard Art". The words between the pack and "art" name a card, not
// the product; what goes is what follows the last word naming the product
// ("Booster Box Alt Art" keeps "Booster Box").
var artNamed = regexp.MustCompile(`\b(pack|booster|blister)(?: [a-z0-9]+){1,5}? (?:pack )?art(?:work)?s?\b`)

// dropArt drops the art named after a pack, unless "art" and the word after
// it are said together in a product name ("Booster Pack Art Bundle").
func (m *Matcher) dropArt(text string) string {
	var b strings.Builder
	last := 0
	for _, loc := range artNamed.FindAllStringIndex(text, -1) {
		ws := strings.Fields(text[loc[0]:loc[1]])
		end := 0
		for i, w := range ws {
			if productNouns[w] {
				end = i
			}
		}
		next := strings.Fields(text[loc[1]:])
		if len(next) > 0 && m.bigrams[ws[len(ws)-1]+" "+next[0]] {
			end = len(ws) - 1
		}
		b.WriteString(text[last:loc[0]])
		b.WriteString(strings.Join(ws[:end+1], " "))
		last = loc[1]
	}
	return b.String() + text[last:]
}

// toppers are the box toppers a title lists among what its box holds; the gate
// reads a topper named with no other box as sold alone.
var toppers = regexp.MustCompile(`\b(?:\d+ )?(?:foil )?(?:box )?toppers?(?: cards?)?\b`)

// contents are the counts of what a product holds: "36 packs", "36 x Play
// Boosters", "10 cards per pack". A catalogue sometimes names a box by them (a Yu-Gi-Oh! box of 24
// packs beside one of 36), so they are dropped only when the title read with
// them reaches nothing.
var contents = regexp.MustCompile(`\b(?:` +
	`\d+ (?:x )?(?:sealed )?(?:(?:play|collector|draft|set) )?(?:booster )?(?:packs|boosters)(?: per box| total| each| inside)?|` +
	`\d+ (?:cards?)(?: per pack| pack| total| each)?|` +
	`\d+ (?:mini )?boxes|\d+ tins` +
	`)\b`)

// dropCollectionBox drops the box a seller calls a collection, said right
// after it or after the few words it is told apart by ("Figure Collection
// Mewtwo Box"); the catalogues name the collection. A box naming a product
// of its own stays ("Binder Collection Booster Box", "Collection Sylveon ex
// Box"). Read, like the contents, only when the title as written reaches
// nothing.
func dropCollectionBox(ws []string) []string {
	var out []string
	for i, w := range ws {
		collection := false
		for k := i - 1; w == "box" && k >= max(0, i-4); k-- {
			collection = ws[k] == "collection"
			if collection || productNouns[ws[k]] || ws[k] == "trainer" || ws[k] == "ex" {
				break
			}
		}
		if !collection {
			out = append(out, w)
		}
	}
	return out
}

// dropOneBox drops a box counted once after the product is named ("Booster
// Bundle Box 1 Box"), but not the box of a numbered product ("Illustration
// Collection Series 1 Box").
func dropOneBox(text string) string {
	ws := strings.Fields(text)
	var out []string
	named := false
	for i := 0; i < len(ws); i++ {
		if named && count(ws[i]) == 1 && i+1 < len(ws) && ws[i+1] == "box" && !reSeries.MatchString(ws[i-1]) {
			i++
			continue
		}
		named = named || productNouns[ws[i]]
		out = append(out, ws[i])
	}
	return strings.Join(out, " ")
}

// noiseWords are single words that say nothing about the product. One that a
// set or product name says beside the next or the previous word of the title
// is left: "New" in "Awakening of the New Era", "Gift" in "Gift Bundle".
var noiseWords = map[string]bool{
	"sealed": true, "factory": true, "new": true, "nib": true, "nisb": true, "bnib": true, "nip": true,
	"nm": true, "mint": true, "unopened": true, "authentic": true, "official": true, "genuine": true,
	"original": true, "retail": true, "clean": true, "wrap": true, "wrapped": true, "shrink": true,
	"stock": true, "inhand": true, "ships": true, "ship": true, "shipping": true, "shipped": true,
	"free": true, "fast": true, "quick": true, "asap": true, "today": true, "tomorrow": true, "now": true,
	"presale": true, "preorder": true, "sale": true, "hot": true, "read": true, "description": true,
	"desc": true, "pics": true, "photos": true, "usa": true, "us": true, "seller": true, "gift": true,
	"christmas": true, "xmas": true, "holiday": true, "holidays": true, "deadstock": true, "vintage": true,
	"wizards": true, "sold": true, "available": true, "qty": true, "w": true, "with": true, "from": true,
	"+": true, "&": true, "brand": true, "listing": true, "item": true, "great": true, "awesome": true,
	"amazing": true, "rare": true, "htf": true, "oop": true, "uk": true, "dispatch": true, "seal": true,
	"release": true, "mpn": true, "confirmed": true,
	// The size of the promo card a collection holds.
	"oversized": true, "oversize": true,
	// A weighed pack, and damage to the packaging said in one word.
	"heavy": true, "weighed": true, "damaged": true, "damage": true, "dented": true, "dent": true,
	"dents": true, "dinged": true, "defect": true, "defects": true, "tear": true, "tears": true,
	"creased": true, "crushed": true, "scuffed": true, "wear": true,
}

// reCodeShaped is a word shaped like a set code or a seller's stock number:
// letters, then a digit ("op17", "sv10", "me06", "b011").
var reCodeShaped = regexp.MustCompile(`^[a-z]+\d[a-z0-9]*$`)

// cleaned is a title made ready for the resolver.
type cleaned struct {
	// names are what the resolver is asked, in order: the title as cleaned,
	// then with the contents dropped, then each without the era's name.
	names []string
	// bare is the title with the contents dropped, which the agreement checks
	// read.
	bare string
}

// clean makes a title ready for the resolver.
func (m *Matcher) clean(title string) cleaned {
	// A date and a weighed pack's weight ("21.35g") go before their marks
	// become spaces.
	text := line(words(reWeight.ReplaceAllString(reDate.ReplaceAllString(fold(title), " "), " ")))
	if m.game == matcher.GamePokemon && thirtieth.MatchString(text) {
		text = celebrations.ReplaceAllString(text, "celebration")
	}
	for _, rw := range append(rewrites[:len(rewrites):len(rewrites)], gameRewrites[m.game]...) {
		text = rewrite(text, rw.re, rw.with, rw.said)
	}
	for _, rw := range displayRewrites[m.game == matcher.GameMagic] {
		text = rw.re.ReplaceAllString(text, rw.with)
	}
	if m.game == matcher.GamePokemon {
		text = pokemonCenter.ReplaceAllString(text, "pokemon center")
		if strings.Contains(" "+text+" ", " unova ") {
			text = unovaSets.ReplaceAllString(text, " ")
		}
	}
	if gateTopper(strings.Fields(text)) == nil {
		text = toppers.ReplaceAllString(text, " ")
	}
	text = reCaseKept.ReplaceAllString(text, " ")
	text = m.names.ReplaceAllString(text, " ")
	text = dropDamagedBox(noise.ReplaceAllString(text, " "))
	text = dropOneBox(text)
	text = extras.ReplaceAllString(text, " ")
	text = m.dropArt(text)

	full := m.keep(strings.Fields(text))
	bare := m.keep(dropCollectionBox(strings.Fields(contents.ReplaceAllString(full, " "))))
	out := cleaned{bare: bare}
	add := func(name string) {
		name = strings.Join(strings.Fields(name), " ")
		if name != "" && !slices.Contains(out.names, name) {
			out.names = append(out.names, name)
		}
	}
	add(full)
	add(bare)
	if m.eras != nil {
		add(m.eras.ReplaceAllString(full, " "))
		add(m.eras.ReplaceAllString(bare, " "))
	}
	return out
}

// keep drops the noise words and the set codes from what is left of a title,
// and splits a possessive written without its apostrophe ("Kamis Island").
// A code is dropped only when no set or product name says it: then it can
// only be something the resolver cannot explain, and the set's own name, if
// the title says it, does the naming.
func (m *Matcher) keep(ws []string) string {
	var out []string
	for i, w := range ws {
		if noiseWords[w] && !m.named(ws, i) {
			continue
		}
		switch stem, possessive := strings.CutSuffix(w, "s"); {
		case m.vocabulary[w]:
			out = append(out, w)
		case reCodeShaped.MatchString(w) || m.codes[w]:
			continue
		case possessive && m.bigrams[stem+" s"]:
			out = append(out, stem, "s")
			continue
		default:
			out = append(out, w)
		}
		// A possessive the seller left out ("Marvel Spider-Man" for
		// "Marvel's Spider-Man"), said back where a name says it between
		// the same two words.
		if i+1 < len(ws) && m.possessives[w+" "+ws[i+1]] {
			out = append(out, "s")
		}
	}
	return strings.Join(out, " ")
}

// named reports whether the word at i is said, with the word before or after
// it, in a set or product name.
func (m *Matcher) named(ws []string, i int) bool {
	return i > 0 && m.bigrams[ws[i-1]+" "+ws[i]] || i+1 < len(ws) && m.bigrams[ws[i]+" "+ws[i+1]]
}
