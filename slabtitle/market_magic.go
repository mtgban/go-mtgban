package slabtitle

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// MagicMarketVersion is the version of the marketplace reading of Magic
// titles: the slab read anywhere in the title, sellers' words, tags and marks
// taken out (data/market.json, data/market_magic.json) and the card read by
// its name and set as the house reading does.
const MagicMarketVersion = "ebay-magic-10"

// marketMagicData is the Magic marketplace reading's own word list.
const marketMagicData = "data/market_magic.json"

// magicFirstYear is the year the first Magic cards were printed: a number of
// four digits from it to the catalog's last year is a year, no card's.
const magicFirstYear = 1993

// marketMagicFile is data/market_magic.json.
type marketMagicFile struct {
	// marketFile holds the words Magic sellers write that the shared file
	// does not ("MTG", "Reserved List"), which it adds to (marketFile.with).
	marketFile
	// Languages are the words sellers write for a language other than
	// English that the house does not ("JPN"), spelled by words.
	Languages []string `json:"languages"`
	// NotLanguages are phrases holding a language word that name no language
	// ("Japan Showcase"), read before the language words; the catalog's names
	// holding one are read so too.
	NotLanguages []string `json:"not_languages"`
	// SheetSets are the sets whose titles carry print-sheet codes ("C1", "U
	// B"), and SheetCodes the codes' patterns, cut only from a title naming one
	// of the sets. A set or pattern that does not read is an error.
	SheetSets  []string `json:"sheet_sets"`
	SheetCodes []string `json:"sheet_codes"`
	// Aliases rewrite how sellers name a set ("Alpha Edition", "P3K") into
	// one of the ways the catalog's set is named, spelled by words, after the
	// house's aliases; one naming no set is an error.
	Aliases []alias `json:"aliases"`
	// NotSetCodes are words of three capitals sellers write that are, or a
	// future set's code could be, a set's code ("WAR", "FRA", "GEM"): never
	// read as a set. One not written so is an error.
	NotSetCodes []string `json:"not_set_codes"`
}

// MagicMarket matches the titles sellers give graded Magic cards on a
// marketplace, through the Magic matcher's index, vocabulary and gates,
// finding the card by its name and set as the house reading does.
type MagicMarket struct {
	marketBase
	magic *Magic
	// lastYear is the catalog's last year.
	lastYear int
	// known are the phrases the reading knows, spelled by words, and
	// knownWords the most words one has: a seller's tag holding none of them
	// is taken out (untagged).
	known      map[string]bool
	knownWords int
	// sheetSets and sheetCodes are marketMagicFile's SheetSets and SheetCodes
	// (one pattern of them all, nil for none).
	sheetSets  []string
	sheetCodes *regexp.Regexp
	// codes are the catalog's set codes of three letters or digits, as a
	// title writes them in upper case, and the set each names
	// (marketMagicFile.NotSetCodes aside).
	codes map[string]string
}

// NewMagicMarket builds the marketplace reading of Magic titles around a Magic
// matcher (NewMagic), reading through a copy of it that holds nothing only the
// house reading reads (withoutHouseReading).
func NewMagicMarket(m *Magic) (*MagicMarket, error) {
	m = m.withoutHouseReading()
	var own marketMagicFile
	file, err := readMarketFiles(marketMagicData, &own, &own.marketFile)
	if err != nil {
		return nil, err
	}
	aliases, err := marketMagicAliases(m, own.Aliases)
	if err != nil {
		return nil, err
	}
	// The copy's own list: the house's aliases first, then the marketplace's.
	m.aliases = slices.Concat(m.aliases, aliases)
	codes, err := magicSetCodes(m, own.NotSetCodes)
	if err != nil {
		return nil, err
	}
	sheetCodes, err := magicSheetCodes(m, own.SheetSets, own.SheetCodes)
	if err != nil {
		return nil, err
	}
	known := magicKnownPhrases(m)
	base, err := newMarketBase(file, marketParts{grades: m.grades, defaults: m.titleDefaults, known: known,
		numbered: numberedPhrases(known), languages: own.Languages, notLanguages: own.NotLanguages})
	if err != nil {
		return nil, err
	}
	out := &MagicMarket{marketBase: base, magic: m, lastYear: magicFirstYear, known: map[string]bool{},
		codes: codes, sheetSets: own.SheetSets, sheetCodes: sheetCodes}
	for _, units := range m.bySet {
		for _, unit := range units {
			out.lastYear = max(out.lastYear, unit.setYear)
		}
	}
	for _, phrase := range known {
		out.known[phrase] = true
		out.knownWords = max(out.knownWords, len(strings.Fields(phrase)))
	}
	return out, nil
}

// marketMagicAliases answers the marketplace's aliases spelled by words; one
// whose rewrite names no set is an error.
func marketMagicAliases(m *Magic, list []alias) ([]alias, error) {
	named := map[string]bool{}
	for _, phrases := range m.setPhrases {
		for _, phrase := range phrases {
			named[phrase] = true
		}
	}
	out := make([]alias, 0, len(list))
	for _, rewrite := range list {
		to := words(rewrite.To)
		if !named[to] {
			return nil, fmt.Errorf("%s: alias %q names no set", marketMagicData, rewrite.To)
		}
		out = append(out, alias{From: words(rewrite.From), To: to})
	}
	return out, nil
}

// magicSheetCodes answers one pattern of the print-sheet codes given (nil for
// none); a set the catalog does not hold or a pattern that does not read is
// an error.
func magicSheetCodes(m *Magic, sets, patterns []string) (*regexp.Regexp, error) {
	for _, set := range sets {
		if len(m.setPhrases[set]) == 0 {
			return nil, fmt.Errorf("%s: sheet set %q is no set", marketMagicData, set)
		}
	}
	if len(patterns) == 0 {
		return nil, nil
	}
	sheet, err := regexp.Compile(`(?i)(?:` + strings.Join(patterns, `)|(?:`) + `)`)
	if err != nil {
		return nil, fmt.Errorf("%s: sheet codes: %w", marketMagicData, err)
	}
	return sheet, nil
}

// reMagicSetCode is a word of three letters or digits written in upper case,
// as a seller writes a set's code ("MH2", "LTR").
var reMagicSetCode = regexp.MustCompile(`\b[0-9A-Z]{3}\b`)

// magicSetCodes answers the codes of three letters or digits of the sets
// holding a product, each with its set's name spelled by words, but a grader,
// a word of a card's name ("ONE"), notCodes and the set's phrases ("SLD").
func magicSetCodes(m *Magic, notCodes []string) (map[string]string, error) {
	nameWords := map[string]bool{}
	for name := range m.byName {
		for _, word := range strings.Fields(name) {
			nameWords[word] = true
		}
	}
	out := map[string]string{}
	for code, units := range m.bySet {
		named := m.setPhrases[code]
		if reMagicSetCode.FindString(code) == code && len(units) > 0 && len(named) > 0 && !reIsGrader.MatchString(code) &&
			!nameWords[strings.ToLower(code)] && !slices.Contains(named, strings.ToLower(code)) {
			out[code] = named[0]
		}
	}
	for _, code := range notCodes {
		if reMagicSetCode.FindString(code) != code {
			return nil, fmt.Errorf("%s: %q is no word of three capitals or digits", marketMagicData, code)
		}
		delete(out, code)
	}
	return out, nil
}

// dropEndings answers the ends of a drop's name a title may give alone ("A Lot
// To Learn", "Friendship Is Magic"), of two words or more. An opening is not
// one: "Magic The Baseballing" opens as the game's name does. Nor is an end
// holding a language ("Electric Entourage Japanese"), which is the title's.
func (m *Magic) dropEndings(name string) []string {
	var out []string
	list := strings.Fields(name)
	for i := 1; i < len(list)-1; i++ {
		end := strings.Join(list[i:], " ")
		if !slices.ContainsFunc(m.languagePhrases, func(language string) bool { return hasPhrase(end, language) }) {
			out = append(out, end)
		}
	}
	return out
}

// magicKnownPhrases answers the phrases the Magic reading knows, spelled by
// words: the card names, the set namings, the vocabulary's words, Secret
// Lair drops and their endings, the game's names, label letters and the
// aliases' wordings.
func magicKnownPhrases(m *Magic) []string {
	known := map[string]bool{}
	add := func(list ...string) {
		for _, phrase := range list {
			if phrase != "" {
				known[phrase] = true
			}
		}
	}
	add(slices.Collect(maps.Keys(m.byName))...)
	for _, named := range m.dropNames {
		add(named...)
		for _, name := range named {
			add(m.dropEndings(name)...)
		}
	}
	for _, named := range m.setPhrases {
		add(named...)
	}
	for _, treatment := range m.treatments {
		add(treatment.phrase)
	}
	add(m.printingPhrases...)
	add(m.rarityPhrases...)
	add(m.typePhrases...)
	add(m.languagePhrases...)
	add(m.gamePhrases...)
	add(m.promoWords...)
	add(m.harmless...)
	add(m.arts...)
	add(slices.Collect(maps.Keys(m.labelRarities))...)
	add(slices.Collect(maps.Keys(m.labelColors))...)
	for _, rewrite := range m.aliases {
		add(rewrite.From, rewrite.To)
	}
	return slices.Sorted(maps.Keys(known))
}

// reSellerTag is a seller's tag: words in square brackets ("[Shop Name]"), or
// a word set between hyphens standing alone ("-shopname-").
var reSellerTag = regexp.MustCompile(`\[([^\[\]]{1,40})\]|(?:^|\s)-([A-Za-z]{3,20})-(?:\s|$)`)

// untagged answers a title without the sellers' tags that hold nothing the
// reading knows: no phrase of the catalog or the vocabulary, no grader and no
// digit. A tag holding one ("[Alpha Edition]", "[R]", "[PSA 10]") stays.
func (m *MagicMarket) untagged(title string) string {
	return reSellerTag.ReplaceAllStringFunc(title, func(tag string) string {
		found := reSellerTag.FindStringSubmatch(tag)
		inside := words(found[1] + found[2])
		if inside == "" || strings.ContainsAny(inside, "0123456789") || m.holdsKnown(inside) {
			return tag
		}
		return " "
	})
}

// holdsKnown reports whether a text spelled by words holds a phrase the
// reading knows, or a grader's name.
func (m *MagicMarket) holdsKnown(text string) bool {
	fields := strings.Fields(text)
	for i := range fields {
		if reIsGrader.MatchString(fields[i]) {
			return true
		}
		for j := i + 1; j <= len(fields) && j-i <= m.knownWords; j++ {
			if m.known[strings.Join(fields[i:j], " ")] {
				return true
			}
		}
	}
	return false
}

// Match finds the card and printing a seller's title names. The seller's tags
// and sales words go first; then the house gates, the slab and the language,
// as run reads them.
func (m *MagicMarket) Match(row Row) Verdict {
	call := magicMarketCall{MagicMarket: m, marketTitle: m.words.titleOf(row.Title, row.Title, m.prepared(row.Title))}
	row.Title = call.title
	return m.labelKept(run(&call, row))
}

// reQuadGrade is a BGS grade written with the "Q" of a slab whose four
// subgrades are given ("9.5Q", "8.5Q++"): the grade is the digits.
var reQuadGrade = regexp.MustCompile(`(?i)\b(10|[1-9](?:\.[05])?)q\+*`)

// prepared answers a title without its sellers' tags, respelled and a
// grade's "Q" taken off, for its sales words to be cut (titleOf).
func (m *MagicMarket) prepared(title string) string {
	return reQuadGrade.ReplaceAllString(m.untagged(m.words.respelled(title)), "$1")
}

// magicMarketCall reads one Magic title.
type magicMarketCall struct {
	*MagicMarket
	marketTitle
}

// magicMarketScreen is what the reading carries from its screening: the slab
// the title states, and in the screened title (title) what is no collector
// number, its years and its first year (0 for none).
type magicMarketScreen struct {
	slab       sellerSlab
	title      string
	notNumbers [][]int
	years      [][]int
	year       int
	ungraded   bool
}

// magicMarketScreenOf answers what screen carried.
func magicMarketScreenOf(s screening) magicMarketScreen {
	carried, ok := s.extra.(magicMarketScreen)
	if !ok {
		return magicMarketScreen{}
	}
	return carried
}

// screen is the Magic matcher's screen with the slab a seller's title states
// (slabReader) in place of the house's reading of its last grader, and the
// language words sellers write besides the house's.
func (c *magicMarketCall) screen(row Row) screening {
	s := c.magic.screen(row)
	slab := c.slabIn(c.words, s.title)
	parsed := slab.parsed(s.title, c.magic.grades.parse(joinGraderWords(s.title, c.magic.graderWords)))
	s.parsed = &parsed
	if s.language == "" {
		s.language = cmp.Or(spokenIn(c.languages, c.notLanguages, row.Title), c.flag)
	}
	notNumbers, years, year := c.readOut(s.title, slab.spans())
	s.extra = magicMarketScreen{slab: slab, title: s.title, notNumbers: notNumbers, years: years, year: year,
		ungraded: c.ungraded}
	return s
}

// readOut answers, outside a title's slabs, what is no collector number, where
// it writes a year (from magicFirstYear to the catalog's last year), and the
// first year (marketYears).
func (m *MagicMarket) readOut(title string, slabs [][]int) ([][]int, [][]int, int) {
	return marketYears(title, slabs, m.notNumbers, m.words.slab.numbered, magicFirstYear, m.lastYear)
}

// refused refuses a lot (Lots), a raw card (Raw), what the Magic matcher
// refuses but a language, which waits for the slab, then two slabs stated
// (grade_mismatch). A cert's number is no card listed.
func (c *magicMarketCall) refused(row Row, s screening) string {
	carried := magicMarketScreenOf(s)
	reason := c.listedRefusal(cutSpans(row.Title, carried.notNumbers, " "), carried.ungraded)
	if reason != "" {
		return reason
	}
	s.language = ""
	s.title = cutSpans(s.title, carried.notNumbers, " ")
	return slabRefusal(c.magic.refused(row, s), carried.slab)
}

// readTitle spells the body from the parts outside the slab, years and
// what is no collector number, a gap between each, and reads the last
// "#number" among them, a starred one in its place; a year anywhere dates it.
func (c *magicMarketCall) readTitle(reading *titleReading) {
	carried := magicMarketScreenOf(reading.screening)
	taken := slices.Concat(carried.slab.spans(), carried.notNumbers, carried.years)
	parts := partsBetween(reading.title, taken)
	for i, part := range parts {
		parts[i] = c.coded(part)
	}
	if c.sheetCodes != nil && c.namesSheetSet(parts) {
		for i, part := range parts {
			parts[i] = c.sheetCodes.ReplaceAllString(part, " ")
		}
	}
	number := lastHashNumber(parts)
	if number == "" {
		number = padded(parts)
	}
	reading.body = spelledBody(parts, c.magic.readBody) + " " + tailMark
	if reading.serial {
		reading.body += " " + c.magic.serialWord
	}
	reading.titled = cmp.Or(c.magic.starredNumber(cutSpans(reading.title, taken, " ")), collectorNumber(number))
	reading.stated = ""
	if carried.year != 0 {
		reading.years = yearSpan{carried.year, carried.year}
	}
}

// rePadded is a collector number written without "#" as the card prints
// it, padded with zeros ("0471"), after the rarity letter printed before it
// where one is written ("R 0471", "M0210").
var rePadded = regexp.MustCompile(`\b(?:[CURMLS] ?)?(0[0-9]{2,3})\b`)

// padded answers and takes out the one number the parts write padded with
// zeros (rePadded), with its rarity letter; "" for none or several. Digits
// joined by a comma, point, slash or hyphen ("1,000", "001/350") are none.
func padded(parts []string) string {
	number := ""
	var spans [][][]int
	for _, part := range parts {
		var kept [][]int
		for _, at := range rePadded.FindAllStringSubmatchIndex(part, -1) {
			if joined(part, at[2], at[3]) {
				continue
			}
			found := part[at[2]:at[3]]
			if number != "" && numberOf(found) != numberOf(number) {
				return ""
			}
			number, kept = found, append(kept, at[:2])
		}
		spans = append(spans, kept)
	}
	if number != "" {
		for i, part := range parts {
			parts[i] = cutSpans(part, spans[i], " ")
		}
	}
	return number
}

// joined reports whether the digits at text[start:end] are joined to more
// by a comma, a point, a slash or a hyphen.
func joined(text string, start, end int) bool {
	const joiners = ",./-"
	return (start > 0 && strings.ContainsRune(joiners, rune(text[start-1]))) ||
		(end < len(text) && strings.ContainsRune(joiners, rune(text[end])))
}

// namesSheetSet reports whether the parts of a title name a set whose titles
// carry print-sheet codes (marketMagicFile.SheetSets).
func (c *magicMarketCall) namesSheetSet(parts []string) bool {
	whole := magicWordsOf(strings.Join(parts, " "))
	return slices.ContainsFunc(c.sheetSets, func(set string) bool { return c.magic.setPhrases.named(whole, set) != "" })
}

// coded answers a part of a title with each set code written in upper case
// ("LEB") spelled as its set's name, or taken out where the part names the
// set otherwise ("Beta LEB").
func (c *magicMarketCall) coded(part string) string {
	return reMagicSetCode.ReplaceAllStringFunc(part, func(code string) string {
		name, found := c.codes[code]
		switch {
		case !found:
			return code
		case c.magic.setPhrases.named(magicWordsOf(part), code) != "":
			return " "
		}
		return " " + name + " "
	})
}

// pickNumber looks the title's "#number" up where it writes one, else reads
// the card by its name and set.
func (c *magicMarketCall) pickNumber(reading *titleReading) numberPick {
	return c.magic.pickNumber(reading)
}

// resolveNumber reads the card as the Magic matcher does, with nothing a
// house's label says.
func (c *magicMarketCall) resolveNumber(number string, _ bool, reading *titleReading) Verdict {
	verdict := c.magic.resolve(reading.slab, magicNumber{number, false}, reading.body, reading.years,
		reading.language, onLabel{})
	if verdict.Status != Rejected || verdict.Reason != ReasonNoSetOverlap || number == "" {
		return verdict
	}
	// A title naming no set names one by the card's name and number where
	// every product of that name and number is of one set, of the title's
	// year where it writes one; its other words still have to fit the card.
	set := c.onlySet(number, reading.body, reading.years)
	if set == "" {
		return verdict
	}
	body := c.magic.setPhrases[set][0] + " " + gap + " " + reading.body
	return c.magic.resolve(reading.slab, magicNumber{number, false}, body, reading.years, reading.language,
		onLabel{})
}

// onlySet answers the one set of the products a body names that the number
// names, "" for none, several, or one more than a year from the title's (a
// promo set's own year); a promo set or a box needs the year written.
func (c *magicMarketCall) onlySet(number, body string, years yearSpan) string {
	var only *magicProduct
	for _, unit := range c.magic.named(body) {
		if !unit.namedByNumber(number) {
			continue
		}
		if only != nil && unit.set != only.set {
			return ""
		}
		only = unit
	}
	switch {
	case only == nil:
		return ""
	case years.from == 0 && (only.openEnded || only.promoSet):
		return ""
	case years.from != 0 && !years.near(only.setYear, magicYearsApart):
		return ""
	}
	return only.set
}

func (c *magicMarketCall) final(verdict Verdict, reading *titleReading) Verdict {
	return c.magic.final(verdict, reading)
}

// MagicMarketProduct is the reading of a marketplace's own records of Magic
// cards. None is stored yet, so none is read: every record is Unmatched
// no_card, and a listing stands on its own title.
type MagicMarketProduct struct{}

// NewMagicMarketProduct makes the reading of Magic product records from the
// marketplace reading of titles.
func NewMagicMarketProduct(*MagicMarket) *MagicMarketProduct {
	return &MagicMarketProduct{}
}

// Match answers every record Unmatched no_card, by methodProductRecord, with
// no slab.
func (*MagicMarketProduct) Match(ProductRow) Verdict {
	return Verdict{Status: Unmatched, Reason: ReasonNoCard, Method: methodProductRecord}
}
