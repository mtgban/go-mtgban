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
const MagicMarketVersion = "ebay-magic-7"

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
	magic *Magic
	// settings are the Magic matcher's defaults with keepsSlab and
	// refusesLanguage set: a refusal after the slab keeps it, and a language
	// is refused once the slab is read, so the refusal carries it.
	settings titleDefaults
	words    marketWords
	// notNumbers find what is no collector number (marketFile.NotNumbers);
	// lastYear is the catalog's last year; numbered finds the known phrases
	// holding a digit ("Core Set 2021"), whose number is no year.
	notNumbers []*regexp.Regexp
	lastYear   int
	numbered   *regexp.Regexp
	// known are the phrases the reading knows, spelled by words, and
	// knownWords the most words one has: a seller's tag holding none of them
	// is taken out (untagged).
	known      map[string]bool
	knownWords int
	// languages finds the words sellers write for a language the house does
	// not read (marketMagicFile.Languages); notLanguages the phrases holding
	// such a word that name none. Nil for none.
	languages, notLanguages *regexp.Regexp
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
	var shared marketFile
	err := readStrictData(marketData, &shared)
	if err != nil {
		return nil, err
	}
	var own marketMagicFile
	err = readStrictData(marketMagicData, &own)
	if err != nil {
		return nil, err
	}
	shared.from, own.from = marketData, marketMagicData
	file := shared.with(own.marketFile)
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
	notGraders := phrases(file.GraderWordsInNames)
	var numbered []string
	for _, phrase := range known {
		if slices.ContainsFunc(strings.Fields(phrase), reIsGrader.MatchString) {
			notGraders = append(notGraders, phrase)
		}
		if strings.ContainsAny(phrase, "0123456789") {
			numbered = append(numbered, phrase)
		}
	}
	slab, err := newSlabReader(m.grades, notGraders, numbered).withCardWords(known).
		withLabels(phrases(file.GradeLabels))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file.from, err)
	}
	slab, err = slab.withGraderLabels(file.GraderLabels)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file.from, err)
	}
	slab.subgrades, slab.noGraders = file.SubgradeWords, file.NoGraderWords
	keep := slices.Concat(phrases(file.GraderWordsInNames), phrases(file.NotLots))
	sold, err := newMarketWords(file, slices.Concat(known, keep), slab)
	if err != nil {
		return nil, err
	}
	settings := m.titleDefaults
	settings.keepsSlab, settings.refusesLanguage = true, true
	notNumbers, err := compileAll(file.from, file.NotNumbers)
	if err != nil {
		return nil, err
	}
	languages := phrasesPattern(own.Languages)
	notLanguages := phrases(own.NotLanguages)
	if languages != nil {
		notLanguages = append(notLanguages, slices.DeleteFunc(slices.Clone(known), func(phrase string) bool {
			return !languages.MatchString(phrase)
		})...)
	}
	out := &MagicMarket{magic: m, settings: settings, words: sold, notNumbers: notNumbers, lastYear: magicFirstYear,
		known: map[string]bool{}, numbered: phrasesPattern(numbered), languages: languages, codes: codes,
		sheetSets: own.SheetSets, sheetCodes: sheetCodes, notLanguages: phrasesPattern(notLanguages)}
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

// magicKnownPhrases answers the phrases the Magic reading knows, spelled by
// words: the card names, the set namings, the vocabulary's words, Secret
// Lair drops, the game's names, label letters and the aliases' wordings.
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
	for _, units := range m.bySet {
		for _, unit := range units {
			add(unit.drops...)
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
	call := magicMarketCall{MagicMarket: m}
	call.ungraded, call.flag = m.words.ungraded(row.Title), m.words.marked(row.Title)
	row.Title, call.slab, call.read = m.prepareRead(row.Title)
	call.title = row.Title
	verdict := run(&call, row)
	if !m.words.slab.ownsLabel(verdict.GradeLabel, verdict.Grader) {
		// The house reads a label word after any grade; it is the label only
		// of a grader that prints it (GraderLabels).
		verdict.GradeLabel = ""
	}
	return verdict
}

// reQuadGrade is a BGS grade written with the "Q" of a slab whose four
// subgrades are given ("9.5Q", "8.5Q++"): the grade is the digits.
var reQuadGrade = regexp.MustCompile(`(?i)\b(10|[1-9](?:\.[05])?)q\+*`)

// prepareRead answers a title without its sellers' tags and sales words, a
// grade's "Q" taken off, with the slab read from the title answered when
// nothing was cut from it (read).
func (m *MagicMarket) prepareRead(title string) (string, sellerSlab, bool) {
	title = reQuadGrade.ReplaceAllString(m.untagged(m.words.respelled(title)), "$1")
	return m.words.cutRead(title)
}

// magicMarketCall reads one Magic title: the slab prepareRead read (read: of
// the title screen is given), and, read before the sales cut, whether the
// title lists a raw card (Raw) and the flag or script naming its language
// (marked).
type magicMarketCall struct {
	*MagicMarket
	title    string
	slab     sellerSlab
	read     bool
	ungraded bool
	flag     string
}

func (c *magicMarketCall) defaults() *titleDefaults {
	return &c.settings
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
	slab := c.slab
	if !c.read || s.title != c.title {
		slab = c.words.slab.read(s.title)
	}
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
	return marketYears(title, slabs, m.notNumbers, m.numbered, magicFirstYear, m.lastYear)
}

// refused refuses a lot (Lots), a raw card (Raw), what the Magic matcher
// refuses but a language, which waits for the slab, then two slabs stated
// (grade_mismatch). A cert's number is no card listed.
func (c *magicMarketCall) refused(row Row, s screening) string {
	carried := magicMarketScreenOf(s)
	if c.words.severalCards(cutSpans(row.Title, carried.notNumbers, " ")) {
		return ReasonSeveralCards
	}
	if carried.ungraded {
		return ReasonNotGraded
	}
	s.language = ""
	s.title = cutSpans(s.title, carried.notNumbers, " ")
	reason := c.magic.refused(row, s)
	if reason == "" && carried.slab.several {
		// Two slabs stated: neither is taken, and no slab is kept.
		return ReasonGradeMismatch
	}
	return reason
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
	var spelled []string
	number := ""
	for _, part := range parts {
		found := reNumber.FindAllStringSubmatch(part, -1)
		if len(found) > 0 {
			number = strings.TrimRight(found[len(found)-1][1], ".-_/")
		}
	}
	if number == "" {
		number = padded(parts)
	}
	for _, part := range parts {
		body := c.magic.readBody(part)
		if body != "" {
			spelled = append(spelled, body)
		}
	}
	reading.body = strings.Join(spelled, " "+gap+" ") + " " + tailMark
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
