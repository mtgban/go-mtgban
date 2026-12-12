package slabtitle

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// OnePieceMarketVersion is the version of the marketplace reading of One
// Piece titles: the slab read anywhere in the title, sellers' words taken out
// (data/market.json, data/market_onepiece.json) and the card read as the house
// reads it, any language other than English refused.
const OnePieceMarketVersion = "ebay-onepiece-8"

// marketOnePieceData is the One Piece marketplace reading's own word list.
const marketOnePieceData = "data/market_onepiece.json"

// onePieceEarliestYear is the year the manga began: four digits from it to the
// catalog's last year are a year, the old Carddass games' included, so that
// the house's year gate refuses them.
const onePieceEarliestYear = 1997

// marketOnePieceFile is data/market_onepiece.json.
type marketOnePieceFile struct {
	// marketFile holds the words One Piece sellers write that the shared file
	// does not ("Bandai", "CCG"), which it adds to (marketFile.with).
	marketFile
	// Languages are the words sellers write for a language other than English
	// that the house does not ("JPN", "CN", "Asia"), spelled by words.
	Languages []string `json:"languages"`
	// LanguagePatterns are regular expressions for a title priced in yen, read
	// as written; another script is the shared file's (marketFile.Scripts).
	LanguagePatterns []string `json:"language_patterns"`
	// JapaneseOnly name products sold in Japan only ("Premium Bandai", "V
	// Jump"): a title naming one names a Japanese card.
	JapaneseOnly []string `json:"japanese_only"`
	// NotLanguages are phrases holding a language word that name no language,
	// read before the language words; the catalog's names holding one too.
	NotLanguages []string `json:"not_languages"`
	// Rejects name a listing that is no single card of the catalog: another
	// game, a proxy, a custom card, a sleeve (ReasonNonSetProduct); read outside
	// the catalog's names holding one. RejectPatterns are regular expressions
	// for the same, read as written ("DON!!").
	Rejects        []string `json:"rejects"`
	RejectPatterns []string `json:"reject_patterns"`
	// EnglishPatterns are regular expressions, read without regard to case,
	// for a title saying its card is English ("EN", "English Version"), read
	// as written before the sales words cut them.
	EnglishPatterns []string `json:"english_patterns"`
	// SilentCopies are tags of a promotion's copy of a set's card that a title
	// naming the set alone does not rule out (a Gift Collection's): beside one,
	// the set's card is named only by a title spelling neither's label.
	SilentCopies []string `json:"silent_copies"`
	// EventSets end the codes of the sets holding a release event's stamped
	// copy of a set's card ("-RE"): beside one, the set's card is named only
	// by a label line, which prints the event on the copy's label.
	EventSets []string `json:"event_sets"`
}

// OnePieceMarket matches the titles sellers give graded One Piece cards on a
// marketplace, through the One Piece matcher's index, vocabulary and gates.
type OnePieceMarket struct {
	onePiece *OnePiece
	// settings are the matcher's defaults with keepsSlab and refusesLanguage
	// set: a refusal after the slab keeps it, and a language is refused once
	// the slab is read.
	settings titleDefaults
	words    marketWords
	// notNumbers find what is no collector number; lastYear is the catalog's
	// last year; numbered finds the known phrases holding a digit.
	notNumbers []*regexp.Regexp
	lastYear   int
	numbered   *regexp.Regexp
	// languages finds the words sellers write for a language the house does
	// not read, notLanguages the phrases holding one that name none, yen a
	// title priced in yen, and japanese a product sold in Japan only.
	languages, notLanguages, japanese *regexp.Regexp
	yen                               []*regexp.Regexp
	// rejects are marketOnePieceFile.Rejects, spelled by words, rejectNames
	// the known phrases holding one, longest first, and rejectPatterns the
	// RejectPatterns.
	rejects, rejectNames []string
	rejectPatterns       []*regexp.Regexp
	// names finds the known phrases of two words or more, inside which no
	// raw card's mark is read (the set "500 Years in the Future" before a grade).
	names *regexp.Regexp
	// english finds a title's English mark (EnglishPatterns), read outside
	// englishNames, the catalog's names holding one ("Swallow Bond en Avant");
	// foreignLabels are the labels, their tags sorted and joined, the catalog
	// sells in another language; silentCopies are SilentCopies.
	english       []*regexp.Regexp
	englishNames  *regexp.Regexp
	foreignLabels map[string]bool
	silentCopies  []string
	eventSets     []string
	// byProduct finds a catalog product's card by its TCGplayer product.
	byProduct map[int64]*onePieceCard
}

// NewOnePieceMarket builds the marketplace reading of One Piece titles around
// a One Piece matcher (NewOnePiece), reading through a copy of it that holds
// nothing only the house reading reads (withoutHouseReading).
func NewOnePieceMarket(o *OnePiece) (*OnePieceMarket, error) {
	o = o.withoutHouseReading()
	var shared marketFile
	err := readStrictData(marketData, &shared)
	if err != nil {
		return nil, err
	}
	var own marketOnePieceFile
	err = readStrictData(marketOnePieceData, &own)
	if err != nil {
		return nil, err
	}
	shared.from, own.from = marketData, marketOnePieceData
	file := shared.with(own.marketFile)
	known := onePieceKnownPhrases(o)
	notGraders := phrases(file.GraderWordsInNames)
	var numbered []string
	for _, phrase := range known {
		if holdsGrader(phrase) {
			notGraders = append(notGraders, phrase)
		}
		if strings.ContainsAny(phrase, "0123456789") {
			numbered = append(numbered, phrase)
		}
	}
	slab, err := newSlabReader(o.grades, notGraders, numbered).withCardWords(known).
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
	settings := o.titleDefaults
	settings.keepsSlab, settings.refusesLanguage = true, true
	notNumbers, err := compileAll(file.from, file.NotNumbers)
	if err != nil {
		return nil, err
	}
	yen, err := compileAll(own.from, own.LanguagePatterns)
	if err != nil {
		return nil, err
	}
	rejectPatterns, err := compileAll(own.from, own.RejectPatterns)
	if err != nil {
		return nil, err
	}
	english, err := compileAll(own.from, own.EnglishPatterns)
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
	out := &OnePieceMarket{onePiece: o, settings: settings, words: sold, notNumbers: notNumbers,
		lastYear: onePieceEarliestYear, numbered: phrasesPattern(numbered), languages: languages,
		notLanguages: phrasesPattern(notLanguages), japanese: phrasesPattern(phrases(own.JapaneseOnly)),
		yen: yen, rejects: phrases(own.Rejects), rejectPatterns: rejectPatterns, english: english,
		foreignLabels: map[string]bool{}, silentCopies: own.SilentCopies, eventSets: own.EventSets, byProduct: map[int64]*onePieceCard{}}
	carried := map[string]bool{}
	for _, cards := range o.byNumber {
		for _, candidate := range cards {
			if candidate.product != 0 {
				out.byProduct[candidate.product] = candidate
			}
			if candidate.card.Language != languageEnglish {
				out.foreignLabels[labelKey(candidate.card.PromoTypes)] = true
			}
			for _, tag := range candidate.card.PromoTypes {
				carried[tag] = true
			}
		}
	}
	for _, tag := range out.silentCopies {
		if !carried[tag] {
			return nil, fmt.Errorf("%s: no product carries the silent copy's tag %q", own.from, tag)
		}
	}
	for _, suffix := range out.eventSets {
		if !slices.ContainsFunc(slices.Collect(maps.Keys(o.setPhrases)), func(set string) bool {
			return strings.HasSuffix(set, suffix)
		}) {
			return nil, fmt.Errorf("%s: no set's code ends with the event sets' %q", own.from, suffix)
		}
	}
	err = out.checkNames(o, phrases(own.JapaneseOnly))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", own.from, err)
	}
	for _, phrase := range known {
		if slices.ContainsFunc(out.rejects, func(reject string) bool { return hasPhrase(phrase, reject) }) {
			out.rejectNames = append(out.rejectNames, phrase)
		}
	}
	out.rejectNames = longestFirst(out.rejectNames)
	out.names = phrasesPattern(slices.DeleteFunc(slices.Clone(known), func(phrase string) bool {
		return !strings.Contains(phrase, " ")
	}))
	for _, year := range o.setYears {
		out.lastYear = max(out.lastYear, year)
	}
	return out, nil
}

// checkNames sets englishNames and makes sure that no catalog name, a card's
// or a set's, is read as an English mark or holds a product sold in Japan only.
func (m *OnePieceMarket) checkNames(o *OnePiece, japaneseOnly []string) error {
	var names []string
	for _, cards := range o.byNumber {
		for _, candidate := range cards {
			names = append(names, candidate.name)
		}
	}
	for _, named := range o.setPhrases {
		names = append(names, named...)
	}
	m.englishNames = phrasesPattern(slices.DeleteFunc(slices.Clone(names), func(name string) bool {
		return !slices.ContainsFunc(m.english, func(pattern *regexp.Regexp) bool { return pattern.MatchString(name) })
	}))
	for _, name := range names {
		if m.saysEnglish(name) {
			return fmt.Errorf("the catalog's name %q reads as an English mark", name)
		}
		for _, phrase := range japaneseOnly {
			if hasPhrase(name, phrase) {
				return fmt.Errorf("the catalog's name %q holds %q, a product sold in Japan only", name, phrase)
			}
		}
	}
	return nil
}

// saysEnglish reports whether a title as written carries an English mark
// outside the catalog's names holding one.
func (m *OnePieceMarket) saysEnglish(title string) bool {
	title = cutSpans(title, spansOf(m.englishNames, title), " ")
	return slices.ContainsFunc(m.english, func(pattern *regexp.Regexp) bool { return pattern.MatchString(title) })
}

// onePieceKnownPhrases answers the phrases the One Piece reading knows,
// spelled by words: the card names, the set namings, the variant, rarity,
// language, printing and harmless words, and the aliases' both sides.
func onePieceKnownPhrases(o *OnePiece) []string {
	known := map[string]bool{}
	add := func(list ...string) {
		for _, phrase := range list {
			if phrase != "" {
				known[phrase] = true
			}
		}
	}
	for _, products := range o.byNumber {
		for _, product := range products {
			add(product.name)
		}
	}
	for _, named := range o.setPhrases {
		add(named...)
	}
	for _, variant := range o.variants {
		add(variant.phrase)
	}
	for _, rewrite := range o.aliases {
		add(rewrite.From, rewrite.To)
	}
	add(o.rarityPhrases...)
	add(o.languagePhrases...)
	add(o.printingWords...)
	add(o.harmless...)
	add(o.postErrata...)
	// A name of digits alone is read as the grade or year it spells: the slab
	// and the years come before the card.
	return slices.DeleteFunc(slices.Sorted(maps.Keys(known)), func(phrase string) bool {
		return digitsOnly(strings.ReplaceAll(phrase, " ", ""))
	})
}

// CatalogProblems answers the entries of the One Piece data the catalog does
// not bear out (OnePiece.CatalogProblems); none when all is well.
func (m *OnePieceMarket) CatalogProblems() []string {
	return m.onePiece.CatalogProblems()
}

// Match finds the product and printing a seller's title names. The sales
// words go first; then the house gates, the slab and the language, as run
// reads them.
func (m *OnePieceMarket) Match(row Row) Verdict {
	row.Title = foldWidth(row.Title)
	call := onePieceMarketCall{OnePieceMarket: m}
	call.ungraded, call.flag = m.words.ungraded(cutSpans(row.Title, spansOf(m.names, row.Title), " "+gap+" ")),
		m.words.marked(row.Title)
	call.written, call.rejected = m.writtenLanguage(row.Title), m.rejectedAsWritten(row.Title)
	call.saysEnglish = m.saysEnglish(row.Title)
	title := m.words.respelled(row.Title)
	row.Title, call.slab, call.read = m.words.cutRead(title)
	call.labelLine = labelLine(title, call.slab.spans())
	call.title = row.Title
	verdict := run(&call, row)
	if !m.words.slab.ownsLabel(verdict.GradeLabel, verdict.Grader) {
		// The house reads a label word after any grade; it is the label only
		// of a grader that prints it (GraderLabels).
		verdict.GradeLabel = ""
	}
	return verdict
}

// foldWidth writes a title's fullwidth forms (U+FF01 to U+FF5E: "ＪＰＮ") as
// their ASCII forms and an ideographic space as a space, so that a language
// word written wide is read.
func foldWidth(title string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 0xFF01 && r <= 0xFF5E:
			return r - 0xFEE0
		case r == 0x3000:
			return ' '
		}
		return r
	}, title)
}

// writtenLanguage answers what in a title as written names a language other
// than English: yen, or a product sold in Japan only; "" for none.
func (m *OnePieceMarket) writtenLanguage(title string) string {
	for _, pattern := range m.yen {
		found := pattern.FindString(title)
		if found != "" {
			return found
		}
	}
	if m.japanese != nil {
		return m.japanese.FindString(title)
	}
	return ""
}

// rejectedAsWritten reports whether a title as written matches a reject
// pattern ("DON!!", before its marks are cut).
func (m *OnePieceMarket) rejectedAsWritten(title string) bool {
	return slices.ContainsFunc(m.rejectPatterns, func(pattern *regexp.Regexp) bool { return pattern.MatchString(title) })
}

// onePieceMarketCall reads one One Piece title: the slab read before the
// sales words are cut (read: whether one was), whether it lists a raw card or
// a non-card as written, says it is English, copies a grader's label line
// (labelLine), and what names its language.
type onePieceMarketCall struct {
	*OnePieceMarket
	title         string
	slab          sellerSlab
	read          bool
	ungraded      bool
	rejected      bool
	saysEnglish   bool
	labelLine     bool
	flag, written string
}

// reLabelOpening opens a grader's label line as a title copies it: a year and
// "ONE PIECE"; reLabelNumber is the "#" and the card's number or code after
// it. labelCapitals is the least share of the line's letters in capitals.
var (
	reLabelOpening = regexp.MustCompile(`(?i)^\s*(?:19|20)[0-9]{2}\s+ONE\s+PIECE\b`)
	reLabelNumber  = regexp.MustCompile(`(?i)#\s?(?:[A-Z]{1,3}[0-9]{0,2}-?)?[0-9]{2,3}\b`)
)

const labelCapitals = 0.9

// labelLine reports whether a title copies a grader's label line: after the
// slab or nothing, a year and "ONE PIECE", then a "#" number, then the slab
// where none came first, the line's letters in capitals (labelCapitals).
func labelLine(title string, slabs [][]int) bool {
	start, end := 0, -1
	for _, span := range slabs {
		if strings.TrimSpace(title[:span[0]]) == "" {
			start = max(start, span[1])
		}
	}
	opening := reLabelOpening.FindStringIndex(title[start:])
	if opening == nil {
		return false
	}
	line := start + opening[0]
	number := reLabelNumber.FindStringIndex(title[start+opening[1]:])
	if number == nil {
		return false
	}
	if start > 0 {
		end = len(title)
	}
	for _, span := range slabs {
		if start == 0 && span[0] >= start+opening[1]+number[1] && (end < 0 || span[0] < end) {
			end = span[0]
		}
	}
	if end < 0 {
		return false
	}
	letters, capitals := 0, 0
	for _, r := range title[line:end] {
		if unicode.IsLetter(r) {
			letters++
			if unicode.IsUpper(r) {
				capitals++
			}
		}
	}
	return letters > 0 && float64(capitals) >= labelCapitals*float64(letters)
}

func (c *onePieceMarketCall) defaults() *titleDefaults {
	return &c.settings
}

// onePieceMarketScreen is what the reading carries from its screening: the
// slab the title states, and in the screened title what is no collector
// number, where its dating year stands and the years it spans (none: 0).
type onePieceMarketScreen struct {
	slab       sellerSlab
	notNumbers [][]int
	years      [][]int
	span       yearSpan
}

// onePieceMarketScreenOf answers what screen carried.
func onePieceMarketScreenOf(s screening) onePieceMarketScreen {
	carried, ok := s.extra.(onePieceMarketScreen)
	if !ok {
		return onePieceMarketScreen{}
	}
	return carried
}

// screen is the One Piece matcher's screen with the slab a seller's title
// states in place of the house's reading of its last grader, and the language
// words, scripts and flags sellers write besides the house's.
func (c *onePieceMarketCall) screen(row Row) screening {
	s := c.onePiece.screen(row)
	slab := c.slab
	if !c.read || s.title != c.title {
		slab = c.words.slab.read(s.title)
	}
	parsed := slab.parsed(s.title, c.onePiece.grades.parse(joinGraderWords(s.title, c.onePiece.graderWords)))
	s.parsed = &parsed
	if s.language == "" {
		s.language = cmp.Or(spokenIn(c.languages, c.notLanguages, row.Title), c.written, c.flag)
	}
	notNumbers, years, span := c.readOut(s.title, slab.spans())
	s.extra = onePieceMarketScreen{slab: slab, notNumbers: notNumbers, years: years, span: span}
	return s
}

// readOut answers, outside a title's slabs, what is no collector number,
// where it writes the year dating it (the first four digits from
// onePieceEarliestYear to the catalog's last year, not after "#" nor inside a
// known phrase, with a span's end: "2022-23") and that year span. A later
// year stays in the body, where a promotion's label may spell it.
func (m *OnePieceMarket) readOut(title string, slabs [][]int) ([][]int, [][]int, yearSpan) {
	var notNumbers [][]int
	for _, pattern := range m.notNumbers {
		notNumbers = append(notNumbers, pattern.FindAllStringIndex(title, -1)...)
	}
	named := spansOf(m.numbered, title)
	for _, found := range reOnePieceYear.FindAllStringSubmatchIndex(title, -1) {
		if found[0] > 0 && title[found[0]-1] == '#' || overlaps(found[:2], slabs) || overlaps(found[:2], notNumbers) ||
			overlaps(found[:2], named) {
			continue
		}
		year, _ := strconv.Atoi(title[found[2]:found[3]])
		if year < onePieceEarliestYear || year > m.lastYear {
			continue
		}
		span := yearSpan{year, year}
		if found[4] >= 0 {
			end, _ := strconv.Atoi(title[found[4]:found[5]])
			if end < 100 {
				end += year / 100 * 100
			}
			span.to = max(year, end)
		}
		return notNumbers, [][]int{found[:2]}, span
	}
	return notNumbers, nil, yearSpan{}
}

// reOnePieceYear is a year a title writes, with a span's end ("2022-23",
// "2022-2023").
var reOnePieceYear = regexp.MustCompile(`\b((?:19|20)[0-9]{2})(?:-((?:19|20)?[0-9]{2}))?\b`)

// refused refuses a lot, a raw card, a listing of no single card of the
// catalog (Rejects), what the One Piece matcher refuses but a language, which
// waits for the slab, then two slabs stated (grade_mismatch).
func (c *onePieceMarketCall) refused(row Row, s screening) string {
	carried := onePieceMarketScreenOf(s)
	if c.words.severalCards(cutSpans(row.Title, carried.notNumbers, " ")) {
		return ReasonSeveralCards
	}
	if c.ungraded {
		return ReasonNotGraded
	}
	plain := withoutEach(s.whole, c.rejectNames)
	if c.rejected || slices.ContainsFunc(c.rejects, func(phrase string) bool { return hasPhrase(plain, phrase) }) {
		return ReasonNonSetProduct
	}
	s.language = ""
	s.title = cutSpans(s.title, carried.notNumbers, " ")
	reason := c.onePiece.refused(row, s)
	if reason == "" && carried.slab.several {
		// Two slabs stated: neither is taken, and no slab is kept.
		return ReasonGradeMismatch
	}
	return reason
}

// readTitle spells the body from the parts outside the slab, years, card
// codes and what is no collector number, a gap between each; the number is
// the code written (cardCodes), else the last "#number" that is a card's.
func (c *onePieceMarketCall) readTitle(reading *titleReading) {
	carried := onePieceMarketScreenOf(reading.screening)
	taken := slices.Concat(carried.slab.spans(), carried.notNumbers, carried.years)
	codes, code, codesClear := cardCodes(reading.title, taken, spansOf(c.numbered, reading.title))
	parts := partsBetween(reading.title, slices.Concat(taken, codes))
	number := ""
	var spelled []string
	for _, part := range parts {
		number = cmp.Or(c.onePiece.titledNumber(part), number)
		body := c.onePiece.readBody(part)
		if body != "" {
			spelled = append(spelled, body)
		}
	}
	if !codesClear || (code != "" && number != "" && !sameCardNumber(code, number)) {
		// Codes naming two cards, or a code and a "#" number that do, name none.
		number = ""
	} else if code != "" {
		number = code
	}
	body := strings.Join(spelled, " "+gap+" ")
	if reading.serial {
		body += " " + c.onePiece.serialWord
	}
	reading.body, reading.titled, reading.stated = body, number, ""
	reading.years = carried.span
}

// reSellerCode is a card's code as sellers write it, bare, spaced or
// hyphenated ("OP01-120", "op01 120", "OP-01 120"), or a promotion's ("P-001");
// reJoinedSets is two sets' codes joined ("OP14-EB04"), no card's.
var (
	reSellerCode = regexp.MustCompile(`(?i)\b(?:(OP|ST|EB|PRB)\s?-?\s?([0-9]{2})\s?[-_]?\s?([0-9]{3})|(P)\s?-\s?([0-9]{3}))\b`)
	reJoinedSets = regexp.MustCompile(`(?i)\b(?:OP|ST|EB|PRB)-?[0-9]{2}\s?[-_/]\s?(?:OP|ST|EB|PRB)-?[0-9]{2}\b`)
)

// cardCodes answers where a title writes card codes outside the spans taken
// and the names reaching past them ("OP07-500 Years in the Future"), the code
// they spell, and false where they name two cards or join two sets' codes.
func cardCodes(title string, taken, names [][]int) ([][]int, string, bool) {
	joined := reJoinedSets.FindAllStringIndex(title, -1)
	var spans [][]int
	code := ""
	for _, found := range reSellerCode.FindAllStringSubmatchIndex(title, -1) {
		past := slices.ContainsFunc(names, func(name []int) bool {
			return name[0] < found[1] && found[0] < name[1] && (name[0] < found[0] || name[1] > found[1])
		})
		if past || overlaps(found[:2], taken) {
			continue
		}
		if overlaps(found[:2], joined) {
			return nil, "", false
		}
		var spelled string
		if found[2] >= 0 {
			spelled = strings.ToUpper(title[found[2]:found[3]]+title[found[4]:found[5]]) + "-" + title[found[6]:found[7]]
		} else {
			spelled = "P-" + title[found[10]:found[11]]
		}
		if code != "" && code != spelled {
			return nil, "", false
		}
		spans, code = append(spans, found[:2]), spelled
	}
	return spans, code, true
}

// pickNumber looks the title's number up: a listing states none beside it.
func (c *onePieceMarketCall) pickNumber(reading *titleReading) numberPick {
	return pickTitled(reading)
}

// resolveNumber reads the card as the One Piece matcher does, a title naming
// no set read in the one set its code and name allow (onlySet); a match stays
// open where a copy the title does not rule out stands beside it (unsaid).
func (c *onePieceMarketCall) resolveNumber(number string, _ bool, reading *titleReading) Verdict {
	verdict := c.onePiece.resolve(reading.slab, number, reading.body, reading.years, reading.language)
	if verdict.Status == Rejected && verdict.Reason == ReasonNoSetOverlap {
		phrase := c.onlySet(number, reading.body)
		if phrase != "" {
			verdict = c.onePiece.resolve(reading.slab, number, reading.body+" "+gap+" "+phrase, reading.years,
				reading.language)
		}
	}
	if verdict.Status != Matched {
		return verdict
	}
	beside := c.unsaid(c.byProduct[verdict.ProductID], reading.body)
	if len(beside) > 0 {
		product := verdict.ProductID
		verdict.ProductID, verdict.Printing, verdict.CardID = 0, "", ""
		return ambiguous(verdict, ReasonVariant, slices.Compact(slices.Sorted(slices.Values(append(beside, product)))))
	}
	return verdict
}

// onlySet answers a phrase naming the one set that holds every product at a
// card's code and the name the body spells; "" for digits alone, a name in
// no set or several, or a promotions' set.
func (c *onePieceMarketCall) onlySet(number, body string) string {
	named := c.onePiece.named(number, body)
	if digitsOnly(numberWords(number)) || len(named) == 0 || named[0].promoSet {
		return ""
	}
	set := named[0].set
	for _, other := range c.onePiece.pool(number) {
		if other.set != set && slices.ContainsFunc(named, func(n *onePieceCard) bool { return n.name == other.name }) {
			return ""
		}
	}
	if phrases := c.onePiece.setPhrases[set]; len(phrases) > 0 {
		return phrases[0]
	}
	return ""
}

// unsaid answers the products a match leaves open: the chosen one where its
// label is one the catalog sells in another language too and the title has no
// English mark, and beside a set's card with no tags a silent copy at its
// number and name (SilentCopies) whose label the title does not spell, or a
// release event's copy with no tags where the title is no label line.
func (c *onePieceMarketCall) unsaid(chosen *onePieceCard, body string) []int64 {
	if len(chosen.card.PromoTypes) > 0 && c.foreignLabels[labelKey(chosen.card.PromoTypes)] && !c.saysEnglish {
		return []int64{chosen.product}
	}
	if len(chosen.card.PromoTypes) > 0 {
		// A copy with tags of its own is named by them, not by its set alone.
		return nil
	}
	var beside []int64
	for _, other := range c.onePiece.byNumber[numberWords(chosen.card.Number)] {
		silent := slices.ContainsFunc(other.card.PromoTypes, func(tag string) bool {
			return slices.Contains(c.silentCopies, tag) && !hasSlug(body, tag)
		})
		event := !c.labelLine && len(other.card.PromoTypes) == 0 &&
			slices.ContainsFunc(c.eventSets, func(suffix string) bool { return strings.HasSuffix(other.set, suffix) })
		if other != chosen && other.name == chosen.name && other.product != 0 && (silent || event) {
			beside = append(beside, other.product)
		}
	}
	return beside
}

// labelKey spells a label by its tags, sorted and joined.
func labelKey(tags []string) string {
	return strings.Join(slices.Sorted(slices.Values(tags)), ",")
}

// final leaves a match open on its language (ambiguous, the product its one
// candidate) where the title carries no English mark and copies no label line.
func (c *onePieceMarketCall) final(verdict Verdict, reading *titleReading) Verdict {
	verdict = c.onePiece.final(verdict, reading)
	if verdict.Status != Matched || c.saysEnglish || c.labelLine {
		return verdict
	}
	product := verdict.ProductID
	verdict.ProductID, verdict.Printing, verdict.CardID = 0, "", ""
	return ambiguous(verdict, ReasonLanguage, []int64{product})
}

// OnePieceMarketProduct is the reading of a marketplace's own records of One
// Piece cards. None is stored, so none is read: every record is Unmatched
// no_card, and a listing stands on its own title.
type OnePieceMarketProduct struct{}

// NewOnePieceMarketProduct makes the reading of One Piece product records from
// the marketplace reading of titles.
func NewOnePieceMarketProduct(*OnePieceMarket) *OnePieceMarketProduct {
	return &OnePieceMarketProduct{}
}

// Match answers every record Unmatched no_card, by methodProductRecord, with
// no slab.
func (*OnePieceMarketProduct) Match(ProductRow) Verdict {
	return Verdict{Status: Unmatched, Reason: ReasonNoCard, Method: methodProductRecord}
}
