package sealedtitle

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// The gate reads a title as its seller wrote it, before the cleaning drops
// anything, and finds what makes the listing something other than one sealed
// product: more than one unit, a case, an opened product, a piece of one, a
// graded one, a repack, another language. A product's own name may say what a
// gate reads - Pokemon sells a figure collection "On the Case", Magic a
// "Mystery Booster" and a Secret Lair drop "A Lot to Learn", Pokemon a tin
// "[Set of 3]" - so most findings carry the words that excuse them: a title
// is let through to the resolver, and stands only if the product it reaches
// says those words in its own name too. A finding no product name can excuse
// ("x2", a title opening with a count) refuses the title at once.

// Reasons a verdict carries, in the reason column.
const (
	// ReasonSeveralUnits: Rejected, the title sells more than one unit (a
	// lot, "x2", "set of 3", two products joined by "+").
	ReasonSeveralUnits = "several_units"
	// ReasonCase: Rejected, the title sells a case of boxes or packs, or a
	// protective case for one.
	ReasonCase = "case"
	// ReasonOpened: Rejected, the product is opened, emptied or sold to be
	// opened (rip and ship).
	ReasonOpened = "opened"
	// ReasonPartOfProduct: Rejected, the title sells a piece out of a
	// product (a code card, a box topper, the promos alone).
	ReasonPartOfProduct = "part_of_product"
	// ReasonGraded: Rejected, the product is graded or slabbed.
	ReasonGraded = "graded"
	// ReasonRepack: Rejected, a repack, mystery or custom product, a seller's
	// own Christmas bundle included.
	ReasonRepack = "repack"
	// ReasonLanguage: Rejected, the title says the product is not English,
	// or is written partly in another script.
	ReasonLanguage = "language"
	// ReasonWrongType: Rejected, the product reached is a box and the
	// listing is filed under packs, or the reverse.
	ReasonWrongType = "wrong_type"
	// ReasonDamaged: Matched, the title says the product's packaging is
	// damaged (dented, torn, creased): the product sold, but not at a sound
	// one's price.
	ReasonDamaged = "damaged"
	// ReasonSeveralProducts: Ambiguous, the title names several products
	// equally well; Candidates holds their TCGplayer ids.
	ReasonSeveralProducts = "several_products"
	// ReasonNoProduct: Unmatched, no sealed product answers the title.
	ReasonNoProduct = "no_product"
)

// gateOrder is the order the gate's reasons are reported in when a title
// trips several: what the listing is (graded, repacked, foreign, opened, a
// piece) before how many of it there are.
var gateOrder = []string{
	ReasonGraded, ReasonRepack, ReasonLanguage, ReasonOpened, ReasonPartOfProduct, ReasonCase, ReasonSeveralUnits,
}

// finding is one thing the gate read in a title.
type finding struct {
	reason string
	// excuse is the phrase a product's own name must say for the title to
	// name that product in spite of the finding; "" when nothing excuses it.
	excuse string
	// contents is a count of packs a product that holds that many answers
	// for, as the excuse does; 0 for a finding that is no such count.
	contents int
}

// foldAccents drops the marks off accented letters: "Pokémon" is "Pokemon".
var foldAccents = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

// fold lower-cases a title with its accents dropped.
func fold(s string) string {
	out, _, err := transform.String(foldAccents, s)
	if err == nil {
		s = out
	}
	return strings.ToLower(s)
}

// reDashedCode is a set code written with a dash, "op-17" or "eb-05": joined,
// it is one word the cleaning can recognise as a code.
var reDashedCode = regexp.MustCompile(`\b([a-z]{1,5})-(\d{1,4})\b`)

// words folds a title to the words the gate and the cleaning read: lower-case
// ASCII letters and digits, a dashed set code joined, "+" and "&" kept as
// words of their own, a multiplication sign read as an "x", and every other
// mark a space.
func words(title string) []string {
	s := reDashedCode.ReplaceAllString(fold(title), "$1$2")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+', r == '&':
			b.WriteString(" " + string(r) + " ")
		case r == '\u00d7':
			b.WriteString(" x ")
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Fields(b.String())
}

// line joins words into the text the phrase rules match against.
func line(ws []string) string {
	return strings.Join(ws, " ")
}

// otherScripts are the scripts a title in another language is written in.
// words turns their letters to spaces, so the language rule's words never
// see them: a title saying any is not English, whatever else it says.
// Accented Latin letters ("Pokémon") are none of them.
var otherScripts = []*unicode.RangeTable{
	unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Thai, unicode.Cyrillic, unicode.Greek,
}

// otherScript reports whether a title says a letter of another script.
func otherScript(title string) bool {
	return strings.ContainsFunc(title, func(r rune) bool { return unicode.In(r, otherScripts...) })
}

// gateRule refuses a title whose words match re, for reason. Its finding is
// excused by a product whose own name says the words matched.
type gateRule struct {
	reason string
	re     *regexp.Regexp
}

// gateRules are the gates that are phrases. The counts, the plurals and the
// words joining two products are read by the functions below them.
var gateRules = []gateRule{
	{ReasonGraded, regexp.MustCompile(`\b(?:psa|bgs|cgc|sgc|beckett|graded|grade|slab|slabbed|gem mint)\b`)},
	{ReasonRepack, regexp.MustCompile(`\b(?:repack|repacks|repacked|re pack|mystery|custom|grab bag|grail|grails|` +
		`assorted|handmade|proxy|proxies|replica|orica|random (?:booster )?(?:packs|boosters)|` +
		`(?:christmas|xmas|holiday) bundles?)\b`)},
	// The crawl asks for English listings; these are the sellers who file
	// another language as English anyway. Asian English prints are their own
	// products, which the catalogues do not carry.
	{ReasonLanguage, regexp.MustCompile(`\b(?:japanese|japan|jp|jpn|jap|korean|kor|kr|chinese|chn|simplified|thai|` +
		`indonesian|indo|french|german|italian|spanish|portuguese|asia|asian|ocg|non english|` +
		`korea|china|taiwan|deutsch|espanol|francais|italiano|portugues|russian|dutch)\b`)},
	{ReasonOpened, regexp.MustCompile(`\b(?:empty|opened|open|resealed|unsealed|no packs|no cards|box only|` +
		`packs removed|contents only|rip (?:and|&|n|or) ship|rip ship|live break|break|breaks|wrapper|wrappers|missing|used)\b`)},
	{ReasonPartOfProduct, regexp.MustCompile(`\b(?:code cards?|online codes?|live codes?|ptcgo|ptcgl|` +
		`promo cards? only|promos? only|cards? only|art cards?|` +
		`(?:promo|promos|card|cards|code|codes|topper|coin|pin)(?: [a-z0-9]+){0,2} from (?:an? |the |my |one )?` +
		`(?:[a-z0-9]+ ){0,3}(?:box|boxes|pack|packs|booster|boosters|etb|bundle|tin|collection|display|blister|deck|kit))\b`)},
}

// reShipsFrom is where a seller ships from, which the part-of-product rule
// must not read as where a card came from.
var reShipsFrom = regexp.MustCompile(`\bship(?:s|ped|ping)? from\b`)

// reSaysNothing are phrases holding a gate's word that say nothing against a
// sealed product: art that varies from pack to pack, a box never opened and
// nothing missing from it.
var reSaysNothing = regexp.MustCompile(`\b(?:(?:random|assorted|various) (?:pack |cover |box )?` +
	`(?:art|arts|artwork|artworks|cover|covers)|never (?:been )?opened|not opened|nothing missing|none missing|` +
	`not missing)\b`)

// protectiveCase is a case a seller keeps a product in.
const protectiveCase = `(?:(?:(?:acrylic|magnetic|protective|plastic|hard|uv) )+(?:display )?(?:case|protector)|case protector)s?`

// reCaseKept are the ways a title says "case" about something other than
// what it sells: the case a box came out of, and the acrylic case a seller
// puts one in. A protective case is one only where the title says it comes
// with the product, or does not: named alone ("Acrylic Case for <set>
// Booster Box") it is what is sold. The cleaning drops them too.
var reCaseKept = regexp.MustCompile(`\b(?:case fresh|fresh (?:from |out of )?(?:a |the )?(?:sealed )?case|` +
	`(?:from|out of) (?:a |the )?(?:sealed |fresh |factory |new |master )*case|` +
	`(?:in|inside|with|w) (?:an? |the |its |own )*display case)\b|` +
	`(?:[+&]|\b(?:in|inside|with|w|and|plus|no|without)) (?:an? )?(?:(?:free|bonus|new) )?` + protectiveCase + `\b|` +
	`\b` + protectiveCase + ` (?:included|incl)\b`)

// reCase is the word a case is sold under once those are set aside.
var reCase = regexp.MustCompile(`\bcases?\b`)

// reSeveral are the words for more than one of a thing. A Secret Lair drop
// is called "A Lot to Learn", so the word is excusable like the others.
var reSeveral = regexp.MustCompile(`\b(?:lot|lots|bulk|wholesale|pair of|pairs|both)\b`)

// reSetOf is a set of two or more of a thing; a product named "[Set of 3]" is
// sold as one.
var reSetOf = regexp.MustCompile(`\bset of (\d+|two|three|four|five|six|seven|eight|nine|ten)\b`)

// reVolumes is two numbered volumes or series named together: "Vol. 9 &
// Vol. 10", "Series 1-3".
var reVolumes = regexp.MustCompile(`\b(?:vol|volume|series) (\d+) (?:& |and |to )?(?:(?:vol|volume|series) )?(\d+)\b`)

// reQuantity is a quantity said out loud: "Qty 2", "Quantity: 3".
var reQuantity = regexp.MustCompile(`\b(?:qty|quantity) (?:of )?(\d+)\b`)

// reJoinedCount is a count written as one word with its unit: "10ct",
// "5pcs", "2pk".
var reJoinedCount = regexp.MustCompile(`^(\d+)(ct|cts|pk|pks|pcs)$`)

// unitWords are the units a count of packs or of pieces is said in.
var unitWords = map[string]bool{
	"pack": true, "packs": true, "boosters": true, "ct": true, "cts": true, "pk": true, "pks": true,
	"pcs": true, "count": true,
}

// pieceWords are the units that count pieces without saying of what: "3ct"
// after a tin is as likely three tins as three packs.
var pieceWords = map[string]bool{"ct": true, "cts": true, "pcs": true, "count": true}

// reBracketCount is a number in brackets: "Booster Box (2)", "[2]", "{Two}".
// The catalogues bracket years ("Trainer's Toolkit (2021)"), never a count,
// so a number of two digits at most is read; held says what it counts by the
// word before the bracket.
var reBracketCount = regexp.MustCompile(`[\(\[\{] ?(\d{1,2}|two|three|four|five|double|triple) ?[\)\]\}]`)

// reCaseOf is a case said with how many it holds: a case "of 6" is a case,
// whatever case the words before call it.
var reCaseOf = regexp.MustCompile(`\bcases? of (?:\d+|two|three|four|five|six|eight|ten|twelve)\b`)

// reMultiplier is a count written with its "x": "x2", "2x".
var reMultiplier = regexp.MustCompile(`^(?:x(\d+)|(\d+)x)$`)

// reNumber is a bare number.
var reNumber = regexp.MustCompile(`^\d+$`)

// productNouns are the words a title names a sealed product with.
// Read by: the joiners (joinsProducts), what may stand between a count and
// its holder (between), a number word or a bracket after a product
// (mentions, held), and the cleaning's art rule.
var productNouns = map[string]bool{
	"box": true, "boxes": true, "etb": true, "etbs": true, "bundle": true, "bundles": true,
	"pack": true, "packs": true, "booster": true, "boosters": true, "tin": true, "tins": true,
	"deck": true, "decks": true, "collection": true, "display": true, "kit": true, "blister": true,
	"case": true,
}

// extraNouns are what a seller adds to a product with a "+" without selling a
// second product: a topper, a promo, a coin.
// Read by: the joiners (joinsProducts) alone.
var extraNouns = map[string]bool{
	"topper": true, "toppers": true, "promo": true, "promos": true, "coin": true, "coins": true,
	"pin": true, "card": true, "cards": true, "sleeves": true, "dice": true, "playmat": true,
	"figure": true, "acrylic": true, "protector": true, "more": true,
}

// packHolders are the products that hold packs.
// Read by: holders alone, as what holds "packs" and "boosters".
var packHolders = map[string]bool{
	"box": true, "display": true, "bundle": true, "etb": true, "elite": true, "collection": true, "tin": true,
	"kit": true, "blister": true, "chest": true, "deck": true,
}

// holders are the products that hold packs, tins or boxes, by the plural
// held: what a title says of one of them may count what it holds, not how
// many are sold (held).
// Read by: held, for every place; mentions and said only to find a holder's
// end.
var holders = map[string]map[string]bool{
	"packs":    packHolders,
	"boosters": packHolders,
	"boxes":    {"display": true},
	"bundles":  {"display": true},
	"tins":     {"display": true},
	"decks":    {"box": true, "display": true, "collection": true},
	"blisters": {"display": true},
}

// plurals are the container words whose plural sells more than one, unless
// it is what a holder holds (held).
// Read by: mentions and multiplier, which find them for held.
var plurals = map[string]bool{
	"boxes": true, "packs": true, "boosters": true, "bundles": true, "tins": true, "displays": true,
	"decks": true, "blisters": true, "etbs": true, "kits": true, "collections": true,
}

// numberWords are the counts sellers spell out.
var numberWords = map[string]int{
	"two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
	"double": 2, "triple": 3,
}

// smallHolders hold a few packs: a tin, a blister, a collection, a kit, a
// chest, a deck, and a small box (smallBox). Any count of packs said of one
// is what it holds.
// Read by: held alone (TestHeldAlone).
var smallHolders = map[string]bool{
	"tin": true, "tins": true, "blister": true, "collection": true, "kit": true, "chest": true, "deck": true,
}

// smallBoxes are the words that make a box a small one: a mini box, a tuck
// box, a blaster box ("Mini Booster Box (4 Packs)").
var smallBoxes = map[string]bool{"mini": true, "tuck": true, "blaster": true}

// cardBoxes are the words that make a box right after them the box of one
// promo card: "Greninja ex Box", "Hoopa V Box", "Showcase Box".
var cardBoxes = map[string]bool{
	"ex": true, "gx": true, "v": true, "vmax": true, "vstar": true, "showcase": true,
}

// smallBox reports whether the words before a box make it a small one: one
// of smallBoxes among the last two, "special edition" or one of cardBoxes
// right before it, or a tin or a collection it is the box of, named at most
// four words before ("Figure Collection Mewtwo Box"). A "1st Edition Booster
// Box" is a booster box, and so is a "Lantern Collection Booster Box".
func smallBox(before []string) bool {
	n := len(before)
	if slices.ContainsFunc(before[max(0, n-2):], func(w string) bool { return smallBoxes[w] }) ||
		n >= 1 && cardBoxes[before[n-1]] || n >= 2 && before[n-2] == "special" && before[n-1] == "edition" {
		return true
	}
	for k := n - 1; k >= max(0, n-4); k-- {
		if before[k] == "collection" || before[k] == "tin" {
			return true
		}
		if productNouns[before[k]] || before[k] == "trainer" {
			return false
		}
	}
	return false
}

// minContents is the fewest packs a booster box, a display, a bundle or an
// elite trainer box holds. In the four catalogues no such product states a
// count under 6 (bundles hold 6, elite trainer boxes 8 to 11, booster boxes
// 12 to 36), while counts of 2 to 5 belong to blisters, mini tins and
// two-pack offers; so "Booster Box 2ct" or "w/ 3 packs" says more units, and
// "Booster Box 24ct" the box's contents.
const minContents = 6

// count reads a number a title wrote in digits or in words, or 0.
func count(s string) int {
	if n, found := numberWords[s]; found {
		return n
	}
	n, _ := strconv.Atoi(s)
	return n
}

// gate returns what a title's own words say against it.
func gate(title string) []finding {
	ws := words(title)
	text := line(ws)
	ruled := reSaysNothing.ReplaceAllString(text, " ")
	var out []finding
	if otherScript(title) {
		out = append(out, finding{ReasonLanguage, "", 0})
	}
	for _, rule := range gateRules {
		for _, match := range rule.re.FindAllString(ruled, -1) {
			if rule.reason == ReasonPartOfProduct && reShipsFrom.MatchString(match) {
				continue
			}
			out = append(out, finding{rule.reason, match, 0})
		}
	}
	out = append(out, gateTopper(ws)...)
	bare := reCaseKept.ReplaceAllString(text, " ")
	if reCase.MatchString(bare) {
		out = append(out, finding{ReasonCase, reCase.FindString(bare), 0})
	} else if reCaseOf.MatchString(text) {
		out = append(out, finding{ReasonCase, "", 0})
	}
	out = append(out, gateSeveral(ws, text)...)
	for _, m := range mentions(title, ws) {
		// A number beside a holder, or after one at a title's end, waits
		// for the product (besideUnits).
		ok, answer := held(ws, m)
		if !ok && m.place != placeBeside && m.place != placeTrailing {
			out = append(out, finding{ReasonSeveralUnits, m.excuse, answer})
		}
	}
	return out
}

// place is where in a title a count or a plural stands. held reads each
// place by its own rule, written out there and nowhere else.
type place int

const (
	// placeOpening is the count a title opens with: "36 Packs Booster Box".
	placeOpening place = iota
	// placeCounted is a count said with its unit after a title's first
	// word: "Booster Box 36 Packs", "24ct", "Pack of 10".
	placeCounted
	// placeBare is a number word said with no unit right after a product
	// noun: "Booster Box Two".
	placeBare
	// placeBracketed is a number in brackets: "Booster Box (36)".
	placeBracketed
	// placeBeside is a number said with no unit right before a holder, after
	// a title's first word: "<set> 2 Booster Box".
	placeBeside
	// placeTrailing is a number said with no unit right after a holder, as
	// a title's last word: "<set> Booster Box 2".
	placeTrailing
	// placeMultiplied is a count said with an "x": "x2", "36 x Booster
	// Packs".
	placeMultiplied
	// placePlural is a plural container: "Booster Packs".
	placePlural
	// placeWith is what a title says after "with" or "w/": "with 8 Booster
	// Packs".
	placeWith
)

// mention is one count or plural a title says: what held is asked about.
type mention struct {
	place place
	// at and end are its first and last word. A bracketed count stands at
	// the word before its bracket, a multiplied one at its "x", and what is
	// said after "with" at the "with".
	at, end int
	// n is the count. A plural's is the count it is the unit of ("36
	// packs"), and what is said after "with" has the count said with it; 0
	// for either said without one.
	n int
	// unit is the unit the count named ("packs" in "36 packs", "ct" in
	// "24ct"), "" for a count that named none.
	unit string
	// noun is the plural counted: "packs" for a count of packs or pieces,
	// else the plural the title said ("boxes", "tins").
	noun string
	// excuse is the phrase a product's own name answers for the mention
	// with ("3 pack" for a "3 Pack Blister"), "" when no name can.
	excuse string
}

// maxCount is where numbers stop being counts: a number of three digits or
// more in a title is a set's number or a year ("151", "2026").
const maxCount = 100

// stops are the words that end what may stand between a count and its
// holder: the joiners, and the words for packs taken out of a product. "&"
// and "and" are left out, since set names say them ("Sword & Shield").
var stops = map[string]bool{"+": true, "plus": true, "with": true, "w": true, "from": true, "out": true}

// between reports whether the word at j may stand between a count, its unit
// and the holder that follows them, as a set's or a kind's name does ("36
// Play Booster Packs <set> Booster Box"): no product but "booster", no
// joiner, no number, no "from" or "out", and no "of" right after the unit
// ("36 packs of ...", "36 packs from a booster box" are loose packs).
func between(ws []string, j int) bool {
	switch w := ws[j]; {
	case pastSealed(ws, j) > j:
		return true
	case productNouns[w], stops[w], count(w) > 0, w == "of" && j > 0 && unitWords[ws[j-1]]:
		return false
	}
	return true
}

// pastSealed is the index of the first word from j on that is not "booster"
// or "sealed", the words sellers put between a count and what it counts.
func pastSealed(ws []string, j int) int {
	for j < len(ws) && (ws[j] == "booster" || ws[j] == "sealed") {
		j++
	}
	return j
}

// reDecimal is a number written with a decimal point, as a set's code is:
// "SV4.5", "3.5".
var reDecimal = regexp.MustCompile(`\d+\.\d+`)

// reWeight is the weight a seller of weighed packs states: "21.35g", "21 g",
// "38 grams". The cleaning drops it too.
var reWeight = regexp.MustCompile(`\b\d+(?:\.\d+)? ?(?:g|grams?)\b`)

// trailers are the words a title may still say after the number it ends
// with, and between that number and the holder before it.
var trailers = map[string]bool{"sealed": true, "new": true}

// reSetNumbered is a word a set's own number follows: a roman numeral, or
// "vol", "volume", "part", "series" ("Collection II (2)", "Vol. 3").
var reSetNumbered = regexp.MustCompile(`^(?:[ivx]+|vol|volume|part|series)$`)

// reSeries is a word a name's own number follows, whatever follows the
// number: "Series 5 Booster Pack", "Vol 3 Pack".
var reSeries = regexp.MustCompile(`^(?:series|vol|volume)$`)

// reVolume is the narrower list for a number with no bracket: a roman
// numeral, "vol" or "volume" ("Collection II 2 Booster Box").
var reVolume = regexp.MustCompile(`^(?:[ivx]+|vol|volume)$`)

// unitHolders are the holders a bare number right before them counts
// ("2 Booster Box"). A pack and a blister are left out: a number before
// them is a set's or a series' far more often than a count. A number that
// ends a title right after one counts it too ("Booster Box 2"), and there a
// pack is one of them.
// Read by: mentions alone, for the beside and trailing places.
var unitHolders = map[string]bool{
	"box": true, "display": true, "etb": true, "bundle": true, "tin": true, "collection": true, "kit": true,
	"deck": true,
}

// holderNames are the words of a holder's own name that stand before its
// noun: "Elite Trainer Box", "Play Booster Box", "Pokemon Center Elite
// Trainer Box".
// Read by: mentions alone, between a beside number and its holder.
var holderNames = map[string]bool{
	"booster": true, "sealed": true, "play": true, "collector": true, "elite": true, "trainer": true,
	"pokemon": true, "center": true,
}

// mentions finds every count and plural a title says, but for what follows
// a "with", which joinsProducts asks held about (said). It only finds them:
// whether one is contents or units is for held to say.
func mentions(title string, ws []string) []mention {
	var out []mention
	// bracketed are the words that are a number in brackets.
	bracketed := map[int]bool{}
	folded := fold(title)
	for _, loc := range reBracketCount.FindAllStringSubmatchIndex(folded, -1) {
		// A bracket a title opens with is its opening count, read below.
		raw := folded[loc[2]:loc[3]]
		at := len(words(folded[:loc[0]])) - 1
		if at >= 0 && at+1 < len(ws) {
			bracketed[at+1] = true
			out = append(out, mention{placeBracketed, at, at, count(raw), "", "packs", ws[at] + " " + raw})
		}
	}
	// unread are the words that are no count whatever stands beside them:
	// the digits either side of a decimal point (the "5" of a set's code
	// "SV4.5" or "3.5") and a weight ("21.35g", "21 g").
	unread := map[int]bool{}
	for _, re := range []*regexp.Regexp{reDecimal, reWeight} {
		for _, loc := range re.FindAllStringIndex(folded, -1) {
			first := len(words(folded[:loc[0]]))
			if loc[0] > 0 && len(words(folded[loc[0]-1:loc[0]])) > 0 {
				// The letters written joined before it are the same word.
				first--
			}
			for i := first; i < len(words(folded[:loc[1]])); i++ {
				unread[i] = true
			}
		}
	}
	// units are the counts whose unit each word is.
	units := map[int]int{}
	counted := func(start, end, unit, n int) {
		if n < 1 {
			return
		}
		units[unit] = n
		m := mention{placeCounted, start, end, n, ws[unit], "packs", line(ws[start : end+1])}
		match := reJoinedCount.FindStringSubmatch(ws[unit])
		if match != nil {
			m.unit = match[2]
		}
		if start == 0 {
			m.place = placeOpening
		}
		out = append(out, m)
	}
	unsaid := func(w string) bool { return !trailers[w] }
	for i, w := range ws {
		if unread[i] {
			continue
		}
		switch {
		case reJoinedCount.MatchString(w):
			counted(i, i, i, count(reJoinedCount.FindStringSubmatch(w)[1]))
		case reNumber.MatchString(w) || numberWords[w] > 0:
			j := pastSealed(ws, i+1)
			// A number word before a pack and "set" names a product line,
			// and so does "Double Pack" (One Piece's "Double Pack Set Vol.
			// 12"), not a count.
			// A number right after "series", "vol" or "volume" is a name's
			// number ("Series 5 Booster Pack").
			named := numberWords[w] > 0 && j+1 < len(ws) && ws[j+1] == "set" || w == "double" ||
				i > 0 && reNumber.MatchString(w) && reSeries.MatchString(ws[i-1])
			switch {
			case j < len(ws) && unitWords[ws[j]] && !named:
				counted(i, j, j, count(w))
			case i > 0 && productNouns[ws[i-1]] && numberWords[w] > 0:
				out = append(out, mention{placeBare, i, i, count(w), "", "packs", w})
			case i > 0 && reNumber.MatchString(w) && !bracketed[i]:
				// The holder's own name may stand before its noun: "4 Elite
				// Trainer Box", "2 Play Booster Box".
				k := j
				for k < len(ws) && holderNames[ws[k]] {
					k++
				}
				// before is the last word before the number, past "sealed".
				before := i - 1
				for before > 0 && trailers[ws[before]] {
					before--
				}
				switch {
				case k < len(ws) && unitHolders[ws[k]]:
					out = append(out, mention{placeBeside, i, k, count(w), "", "", ""})
				case (unitHolders[ws[before]] || ws[before] == "pack") && !slices.ContainsFunc(ws[i+1:], unsaid):
					out = append(out, mention{placeTrailing, i, i, count(w), "", "", ""})
				}
			case i == 0 && len(ws) > 1 && ws[1] != "x" && !named:
				// The count a title opens with takes the first unit said
				// after it, across a set's or a kind's name ("36 Play
				// Booster Packs"). A product named for its count ("2
				// Booster Packs & ...", "Two Captains Booster Box") answers
				// for it.
				m := mention{placeOpening, 0, 0, count(w), "", "packs", w + " " + ws[1]}
				for j := 1; j < len(ws) && !holders["packs"][ws[j]] && (unitWords[ws[j]] || between(ws, j)); j++ {
					if unitWords[ws[j]] {
						m.end, m.unit, units[j] = j, ws[j], m.n
						break
					}
				}
				out = append(out, m)
			}
		case (w == "pack" || w == "packs") && i+2 < len(ws) && ws[i+1] == "of" &&
			(i+3 >= len(ws) || ws[i+3] != "card" && ws[i+3] != "cards"):
			// "Packs of 7 Cards" counts cards, not packs.
			counted(i, i+2, i, count(ws[i+2]))
		}
		m, found := multiplier(ws, i)
		if found {
			out = append(out, m)
		}
	}
	for i, w := range ws {
		if plurals[w] {
			out = append(out, mention{placePlural, i, i, units[i], "", w, w})
		}
	}
	return out
}

// multiplier reads the word at i as a count said with an "x": "x2", "2x", or
// an "x" beside a number, with the plural it multiplies when one follows
// ("36 x Booster Packs").
func multiplier(ws []string, i int) (mention, bool) {
	var n, next int
	switch match := reMultiplier.FindStringSubmatch(ws[i]); {
	case match != nil:
		n, next = count(match[1]+match[2]), i+1
	case ws[i] != "x":
		return mention{}, false
	case i > 0 && reNumber.MatchString(ws[i-1]):
		// In "2 x 36 Packs" the first number multiplies.
		n, next = count(ws[i-1]), i+1
	case i+1 < len(ws) && reNumber.MatchString(ws[i+1]):
		n, next = count(ws[i+1]), i+2
	}
	if n < 1 {
		return mention{}, false
	}
	// The kind of pack may stand before the plural: "36 x Play Boosters".
	for next < len(ws) && !plurals[ws[next]] && between(ws, next) {
		next++
	}
	m := mention{placeMultiplied, i, i, n, "", "", ""}
	if next < len(ws) {
		m.end, m.noun = next, ws[next]
	}
	return m, true
}

// said is what a title says after the "with" at i, as held is asked about
// it: the product noun at j, or the plural right after it ("booster
// packs"), and the count said between the two.
func said(ws []string, i, j int) mention {
	m := mention{place: placeWith, at: i, end: j, noun: ws[j]}
	if holders[m.noun] == nil && j+1 < len(ws) {
		m.noun = ws[j+1]
	}
	for k := i + 1; k < j; k++ {
		n := count(ws[k])
		if n > 0 {
			m.n = n
			break
		}
	}
	return m
}

// held decides whether a count or a plural a title says is what the product
// holds, or counts the units sold. It is the one place that decides it: the
// gate, the joiners (joinsProducts) and the contents check (statedContents)
// all ask here, and a change to what counts as contents is a change to the
// rules below and to nothing else. testdata/counts.tsv holds, for each rule,
// the wording it lets through beside the nearest one it refuses.
//
// The rules:
//
//  1. Contents are said of a holder: a word of the same title that holds
//     the thing counted (holders). With no holder where its place allows
//     one, a mention counts units.
//
//  2. The holder must be able to hold the count. A booster box, a display,
//     a bundle or an elite trainer box holds minContents or more. A small
//     holder (smallHolders, smallBox) holds any count said in packs; a
//     count said in pieces ("3ct", "3 count": pieceWords) may as well be
//     three of the holder, so it needs minContents too. A box said in a
//     "2-Pack" or a "3-Pack" is two or three boxes, and a collection or a
//     tin in a "2-Pack" is two. A plural said with no
//     count has none to check.
//
//  3. Where the holder may stand depends on the place:
//
//     opening ("36 Packs Booster Box"): only after the count. The count
//     must say its unit before the holder, and a set's or a kind's name may
//     stand around the unit (between): no other product, joiner or number,
//     no "from" or "out".
//
//     counted ("Booster Box 36 Packs", "24ct", "Pack of 10"): anywhere
//     before the count; or after it, as for an opening count.
//
//     bare ("Booster Box Two"): never contents.
//
//     beside ("<set> 2 Booster Box", "Booster Box 2 Box"): never contents.
//     A number under minContents right before a box, display, elite
//     trainer box, bundle, tin, collection, kit or deck, with at most the
//     holder's own name between ("4 Elite Trainer Box"), counts units,
//     unless it follows a roman numeral or "vol" ("Collection II 2 Booster
//     Box") or counts toppers ("2 Box Toppers"). It may still be the
//     set's own number ("Base Set 2 Booster Box"), which only the
//     catalogue knows: the gate does not report it, and a product reached
//     is refused unless its name or its set's says the number (besideUnits,
//     fits). A larger number there says nothing.
//
//     trailing ("<set> Booster Box 2", "Elite Trainer Box - 3 Sealed"):
//     never contents. A number under minContents that ends the title right
//     after one of the same holders or a pack, with "sealed" or "new"
//     alone around it, counts units unless the product's name or its set's says it, as
//     for a number beside a holder. A larger number there says nothing.
//
//     bracketed ("Booster Box (36)"): the word right before the bracket,
//     and only a holder that is not small, since a bracket names no unit
//     ("Tin (2)" is two tins). After a display, minContents or more is the
//     boxes it holds and fewer is units ("Booster Display (2)"). After a
//     word that is no product it is a set's number when it is minContents
//     or more, or follows a roman numeral or "vol", "part", "series"
//     ("Collection II (2) Booster Box"), and the product is still to be
//     named; any other counts units ("<set> (3) Booster Box", "Mini Tin
//     <name> (2)").
//
//     multiplied ("36 x Booster Packs", "36 x Play Boosters"): anywhere
//     before the "x", and only for a plural said after it, past the kind's
//     name; "x2" alone counts units.
//
//     plural ("Booster Packs"): anywhere before it; or, for packs, at once
//     after it, with "booster" and "sealed" alone between ("Booster Packs
//     Booster Box"). "Booster Packs From Booster Box" and "Booster Packs
//     <set> Booster Box" are loose packs. A plural that is the unit of a
//     count is read with its count, not here.
//
//     with ("with 8 Booster Packs"): before the "with".
//
//  4. One of a thing ("1 pack", "(1)") says nothing. Neither does a number
//     of maxCount or more, which is a set's number or a year; but said with
//     its unit after its holder, a count of up to 999 is what the holder
//     holds ("Bundle Display 120 Packs").
//
//  5. A number written with a decimal point ("SV4.5", "3.5") and a weight
//     ("21.35g", "21 g") are no mention at all: mentions leaves them out
//     of every place, so "SV4.5 Booster Pack" says no "5 pack".
//
// ok is false for a mention that counts units. packs is then the count a
// product's own contents may still answer for: a count said with its unit
// of a holder in its place that is only too small for the holder's kind (a
// "Collector Booster Box 4 Packs" that really holds 4); 0 for any other.
// With ok true, packs is the count of packs the title says the product
// holds, for the product to be checked against, or 0 when it says none.
func held(ws []string, m mention) (ok bool, packs int) {
	// before is the last word before a point that holds the noun, or -1.
	before := func(end int) int {
		for k := end - 1; k >= 0; k-- {
			if holders[m.noun][ws[k]] {
				return k
			}
		}
		return -1
	}
	// after is the holder of packs that follows a unit from a point, or -1:
	// at once, with "booster", "sealed" and further unit words alone before
	// it, or with a set's name between too.
	after := func(from int, setBetween bool) int {
		for j := from; j < len(ws); j++ {
			switch {
			case holders["packs"][ws[j]]:
				return j
			case unitWords[ws[j]], pastSealed(ws, j) > j:
			case !setBetween, !between(ws, j):
				return -1
			}
		}
		return -1
	}
	small := func(k int) bool {
		return smallHolders[ws[k]] || ws[k] == "box" && smallBox(ws[:k])
	}
	// mayHold is rule 2 for the holder at k.
	mayHold := func(k int) bool {
		switch {
		case m.place == placePlural || m.n == 0:
			return true
		case m.unit == "pack" && m.end > 0 && ws[m.end-1] != "booster" &&
			(ws[k] == "box" && m.n <= 3 || (ws[k] == "collection" || ws[k] == "tin") && m.n == 2):
			return false
		case small(k) && !pieceWords[m.unit]:
			return true
		}
		return m.n >= minContents
	}
	isProduct := func(w string) bool { return productNouns[w] }

	k := -1
	switch m.place {
	case placeOpening:
		if m.n < 2 || m.n >= maxCount {
			return true, 0
		}
		if m.unit != "" {
			k = after(m.end+1, true)
		}
	case placeCounted:
		k = before(m.at)
		if m.n < 2 || m.n >= maxCount {
			if m.n >= maxCount && m.n < 1000 && k >= 0 {
				return true, m.n
			}
			return true, 0
		}
		if k < 0 || !mayHold(k) {
			a := after(m.end+1, true)
			if a >= 0 {
				k = a
			}
		}
	case placeBare:
		return false, 0
	case placeBeside:
		// "2 Box Toppers" counts toppers. Any other extra after the noun
		// ("3 Booster Box Promo Card") leaves the number counting boxes.
		extra := m.end+1 < len(ws) && (ws[m.end+1] == "topper" || ws[m.end+1] == "toppers")
		return m.n < 2 || m.n >= minContents || reVolume.MatchString(ws[m.at-1]) || extra, 0
	case placeTrailing:
		return m.n < 2 || m.n >= minContents, 0
	case placeBracketed:
		switch holder := ws[m.at]; {
		case m.n < 2:
			return true, 0
		case holder == "display":
			return m.n >= minContents, 0
		case !productNouns[holder]:
			setNumber := m.n >= minContents || reSetNumbered.MatchString(holder)
			named := slices.ContainsFunc(ws[:m.at], isProduct)
			return setNumber && (!named || slices.ContainsFunc(ws[m.at+1:], isProduct)), 0
		case holders["packs"][holder] && !small(m.at) && m.n >= minContents:
			return true, m.n
		}
		return false, 0
	case placeMultiplied:
		if m.n < 2 {
			return true, 0
		}
		k = before(m.at)
	case placePlural:
		if m.n >= 2 && m.n < maxCount {
			return true, 0
		}
		k = before(m.at)
		if k < 0 && unitWords[m.noun] {
			k = after(m.at+1, false)
		}
	case placeWith:
		k = before(m.at)
	}
	switch {
	case k < 0:
		return false, 0
	case !mayHold(k) && m.unit != "":
		return false, m.n
	case !mayHold(k):
		return false, 0
	case m.n >= 2 && m.place != placePlural && m.place != placeWith && (m.noun == "packs" || m.noun == "boosters"):
		return true, m.n
	}
	return true, 0
}

// statedContents are the counts of packs a title says its product holds.
func statedContents(title string) []int {
	ws := words(title)
	var out []int
	for _, m := range mentions(title, ws) {
		ok, packs := held(ws, m)
		if ok && packs > 0 {
			out = append(out, packs)
		}
	}
	return out
}

// besideUnits are the small numbers a title says with no unit right before
// a holder, or right after one as its last word, which count units unless
// the product reached, or its set, is named with the number.
func besideUnits(title string) []int {
	ws := words(title)
	var out []int
	for _, m := range mentions(title, ws) {
		ok, _ := held(ws, m)
		if !ok && (m.place == placeBeside || m.place == placeTrailing) {
			out = append(out, m.n)
		}
	}
	return out
}

// gateTopper reads a box topper sold alone: a title saying "box topper" and
// no other box. One that names a box beside it lists the topper as part of
// what the box holds.
func gateTopper(ws []string) []finding {
	var toppers, boxes int
	for i, w := range ws {
		switch w {
		case "topper", "toppers":
			toppers++
		case "box", "boxes", "display":
			if i+1 < len(ws) && (ws[i+1] == "topper" || ws[i+1] == "toppers") {
				continue
			}
			boxes++
		}
	}
	if toppers == 0 || boxes > 0 {
		return nil
	}
	return []finding{{ReasonPartOfProduct, "topper", 0}}
}

// gateSeveral reads the ways a title says in words that it sells more than
// one unit: a lot, a set of, two volumes, a quantity, a second product
// joined to the first. The counts and plurals it says are read by mentions
// and decided by held.
func gateSeveral(ws []string, text string) []finding {
	var out []finding
	for _, match := range reSeveral.FindAllString(text, -1) {
		out = append(out, finding{ReasonSeveralUnits, match, 0})
	}
	for _, match := range reSetOf.FindAllStringSubmatch(text, -1) {
		if count(match[1]) >= 2 {
			out = append(out, finding{ReasonSeveralUnits, match[0], 0})
		}
	}
	for _, match := range reVolumes.FindAllStringSubmatch(text, -1) {
		first, second := count(match[1]), count(match[2])
		if first != second && second < 100 {
			out = append(out, finding{ReasonSeveralUnits, "", 0})
		}
	}
	for _, match := range reQuantity.FindAllStringSubmatch(text, -1) {
		if count(match[1]) >= 2 {
			out = append(out, finding{ReasonSeveralUnits, "", 0})
		}
	}
	for i, w := range ws {
		if joiners[w] {
			end, joined := joinsProducts(ws, i)
			if joined {
				out = append(out, finding{ReasonSeveralUnits, joinExcuse(ws, i, end), 0})
			}
		}
	}
	return out
}

// joiners are the words that may join a second product to the first.
var joiners = map[string]bool{"+": true, "&": true, "and": true, "with": true, "w": true, "plus": true}

// joinExcuse is the phrase a product's own name must say to answer for two
// products joined: the joining sign, or for a word ("with", "plus") the
// words from it to the second product's noun, as a name would spell them.
func joinExcuse(ws []string, i, end int) string {
	if ws[i] == "+" || ws[i] == "&" || ws[i] == "and" {
		return ws[i]
	}
	phrase := slices.Clone(ws[i : end+1])
	if phrase[0] == "w" {
		phrase[0] = "with"
	}
	return line(phrase)
}

// joinsProducts reports whether the joiner at i ("+", "&", "and", "with",
// "w/", "plus") joins a second product, and where that product's noun is: a
// product noun within four words after it, before any extra (a topper, a
// promo, a coin adds to the one product, and so does a "box topper"). An "&"
// or "and" joins two only when a product noun comes right before it too:
// "Build & Battle" and "Sword & Shield" join words, not products. Packs said
// "with" a holder ("Elite Trainer Box with 8 Booster Packs") are its contents
// when held says so; packs added with a "+" or "plus" are more units.
func joinsProducts(ws []string, i int) (int, bool) {
	if (ws[i] == "&" || ws[i] == "and") && (i == 0 || !productNouns[ws[i-1]]) {
		return 0, false
	}
	// A case the product is kept in ("w/ Display Case") is no second product.
	loc := reCaseKept.FindStringIndex(line(ws[i:]))
	if loc != nil && loc[0] == 0 {
		return 0, false
	}
	for j := i + 1; j < min(len(ws), i+5); j++ {
		w := ws[j]
		if joiners[w] && w != "and" {
			break
		}
		if extraNouns[w] || productNouns[w] && j+1 < len(ws) && extraNouns[ws[j+1]] {
			return 0, false
		}
		if !productNouns[w] {
			continue
		}
		if listsBooster(ws, i, j) {
			return 0, false
		}
		if ws[i] == "with" || ws[i] == "w" {
			ok, _ := held(ws, said(ws, i, j))
			if ok {
				return 0, false
			}
		}
		return j, true
	}
	return 0, false
}

// listsBooster reports whether the booster at j, right after the joiner at i,
// ends a list of what one box holds: "Elite Trainer Box w/ Booster & Promo",
// "Greninja ex Box Promo + Booster". No product or number may follow it, and
// after a "+" a promo stands before: "Elite Trainer Box + Booster" sells a
// pack too.
func listsBooster(ws []string, i, j int) bool {
	if j != i+1 || ws[j] != "booster" && ws[j] != "boosters" {
		return false
	}
	if ws[i] != "with" && ws[i] != "w" && (i == 0 || ws[i-1] != "promo" && ws[i-1] != "promos" && ws[i-1] != "card") {
		return false
	}
	if slices.ContainsFunc(ws[j+1:], func(w string) bool { return productNouns[w] || count(w) > 0 && count(w) < maxCount }) {
		return false
	}
	for k := i - 1; k >= 0; k-- {
		if packHolders[ws[k]] {
			return k == 0 || ws[k-1] != "booster"
		}
	}
	return false
}

// containerWords are the words that say what kind of container a product
// is; the last one a name says is what it is ("Booster Box Case" is a case,
// "Mini Case Set" a set).
// Read by: isCase, productKind, and contentsOf for a name that goes on to
// another container.
var containerWords = map[string]bool{
	"box": true, "boxes": true, "pack": true, "packs": true, "display": true, "displays": true,
	"case": true, "cases": true, "tin": true, "tins": true, "bundle": true, "deck": true, "decks": true,
	"set": true, "collection": true, "kit": true, "blister": true, "booster": true,
}

// reAside is what a catalogue name brackets or puts in parentheses.
var reAside = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)`)

// isCase reports whether a catalogue name is a case: its last container
// word, outside brackets and parentheses, is "case".
//
// A pencil case or a carrying case packed with a product is no case of
// products ("Collector's Chest Plus Pencil Case").
func isCase(name string) bool {
	ws := words(reAside.ReplaceAllString(name, " "))
	for i := len(ws) - 1; i >= 0; i-- {
		if containerWords[ws[i]] {
			return (ws[i] == "case" || ws[i] == "cases") && (i == 0 || !objectCases[ws[i-1]])
		}
	}
	return false
}

// objectCases are the cases sold as things, not as cases of products.
var objectCases = map[string]bool{
	"pencil": true, "carrying": true, "storage": true, "travel": true, "zipper": true, "accessory": true,
}

// excused reports whether a product's name answers for a finding.
func excused(f finding, name string) bool {
	if f.excuse == "" {
		return false
	}
	says := " " + line(words(name)) + " "
	if !strings.Contains(says, " "+f.excuse+" ") {
		return false
	}
	return f.reason != ReasonCase || !isCase(name)
}

// firstFinding returns the finding reported first among those given, by
// gateOrder.
func firstFinding(fs []finding) (finding, bool) {
	for _, reason := range gateOrder {
		for _, f := range fs {
			if f.reason == reason {
				return f, true
			}
		}
	}
	return finding{}, false
}

// reDamage is damage to the packaging a title says: "dented", "small tear",
// "box wear", "holes in the wrap".
var reDamage = regexp.MustCompile(`\b(?:` + damaged + `|damages|torn|crush|flaws?|flawed|imperfect|imperfections?|holes? in)\b`)

// negations are the words that say a product is free of the damage named
// within the three words after them: "no tears", "no rips or dents".
var negations = map[string]bool{"no": true, "not": true, "zero": true, "without": true, "never": true}

// saysDamaged reports whether a title says the packaging of the product
// named name is damaged. Damage the title denies ("no tears", "damage free")
// is none, and neither is a word of the product's own name ("Damage Counter
// Box"). A pack keeps no damage said of the box it came out of.
func saysDamaged(title, name string) bool {
	text := line(words(title))
	if productKind(name) == PartPacks {
		text = damagedBox.ReplaceAllString(text, " ")
	}
	own := words(name)
	for _, loc := range reDamage.FindAllStringIndex(text, -1) {
		said := strings.Fields(text[loc[0]:loc[1]])[0]
		before := strings.Fields(text[:loc[0]])
		after := strings.Fields(text[loc[1]:])
		denied := len(after) > 0 && after[0] == "free" ||
			slices.ContainsFunc(before[max(0, len(before)-3):], func(w string) bool { return negations[w] })
		if !denied && !slices.Contains(own, said) {
			return true
		}
	}
	return false
}
