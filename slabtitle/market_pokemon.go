package slabtitle

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// PokemonMarketVersion is the version of the marketplace reading of Pokemon
// titles: ebay-pokemon-15 answers a title left open on one product with what
// it states that the product is not (stated), and refuses more language and
// several-card wordings (data/market_pokemon.json).
const PokemonMarketVersion = "ebay-pokemon-15"

// marketData is the marketplace readings' own word list (marketFile).
const marketData = "data/market.json"

// marketFile is data/market.json: what sellers of every game write in a title
// that the houses do not. A game's own file adds its words to it (with).
type marketFile struct {
	// SalesWords carry no card information ("new cert", "grail") and are taken
	// out of a title, as whole words, before anything is read. A grade word
	// beside the grade ("PSA 10 GEM MINT") is the slab's, and a word inside a
	// phrase the reading knows ("Rare Candy", "WoTC Promo") the card's: both
	// stay.
	SalesWords []string `json:"sales_words"`
	// GradeLabels are the grade words that are a grade's label wherever a
	// seller writes them ("Mint" is a 9's), so that one naming a grade well
	// off the title's contradicts it ("PSA 7 Mint"). The grade words sellers
	// write for the card itself are none: "NM" and "Near Mint" stand beside
	// every grade, and "Good", "Excellent", "Perfect", "Pristine" describe
	// ("Good Subgrades", "Pristine Condition"); "EX" is an era's too. Each must
	// be a grade word.
	GradeLabels []string `json:"grade_labels"`
	// GraderLabels are, by grade label key, the graders whose slabs print
	// that label, as the houses list them (a Black Label is BGS's, a Pristine
	// BGS's, CGC's or SGC's, a Perfect CGC's). A label word counts for no other
	// grader ("Black Label PSA 10" gives PSA no label): beside its grade it
	// is an ordinary word. A key with no entry ("gemMint") is every grader's;
	// a key the grade data does not know, or a grader no title names, is an
	// error.
	GraderLabels map[string][]string `json:"grader_labels"`
	// SubgradeWords begin the words naming a subgrade after its grade ("10
	// Surface", "10 Subgrade").
	SubgradeWords []string `json:"subgrade_words"`
	// SalesPatterns are regular expressions, read without regard to case, for
	// the sales marks taken out as the words are: a population count, emoji,
	// runs of "*", "!" or "~".
	SalesPatterns []string `json:"sales_patterns"`
	// NotNumbers are regular expressions, read without regard to case, for
	// what a title writes with digits that is no collector number: a cert or
	// serial number, a population count, a run of seven or more digits.
	NotNumbers []string `json:"not_numbers"`
	// Lots are regular expressions, read without regard to case, for a listing
	// of several cards (ReasonSeveralCards), read outside the phrases the
	// reading knows ("Iron Bundle" is a card).
	Lots []string `json:"lots"`
	// NotLots are phrases holding a lot's words that list no several cards
	// ("Both Sides" of a photo), kept whole as the known phrases are.
	NotLots []string `json:"not_lots"`
	// Raw are regular expressions, read without regard to case, for a listing
	// of a card no grader has slabbed, whatever grade it hopes for ("Raw",
	// "PSA 10 Candidate"), read outside the phrases the reading knows.
	Raw []string `json:"raw"`
	// GraderWordsInNames are phrases holding a grader's name that name no
	// grader ("ACE SPEC"); the catalog's names holding one are read so too.
	GraderWordsInNames []string `json:"grader_words_in_names"`
	// Symbols maps a symbol a seller writes in a card's name to the catalog's
	// words for it ("♀" is the "F" of "Nidoran F"), written in before the
	// sales marks are taken out.
	Symbols map[string]string `json:"symbols"`
	// Spellings map a word as sellers write it to the word the readings know,
	// written in first: a grader's name spelled out ("Beckett" is BGS), an
	// abbreviation ("Illus." is "Illustration").
	Spellings map[string]string `json:"spellings"`
	// from names the files the words were read from, for their errors.
	from string
}

// with answers the file with a game's own words added: its lists after the
// file's, its entries over the file's.
func (f marketFile) with(own marketFile) marketFile {
	f.from = f.from + " + " + own.from
	f.SalesWords = slices.Concat(f.SalesWords, own.SalesWords)
	f.GradeLabels = slices.Concat(f.GradeLabels, own.GradeLabels)
	f.SubgradeWords = slices.Concat(f.SubgradeWords, own.SubgradeWords)
	f.SalesPatterns = slices.Concat(f.SalesPatterns, own.SalesPatterns)
	f.NotNumbers = slices.Concat(f.NotNumbers, own.NotNumbers)
	f.Lots = slices.Concat(f.Lots, own.Lots)
	f.NotLots = slices.Concat(f.NotLots, own.NotLots)
	f.Raw = slices.Concat(f.Raw, own.Raw)
	f.GraderWordsInNames = slices.Concat(f.GraderWordsInNames, own.GraderWordsInNames)
	f.GraderLabels = withEntries(f.GraderLabels, own.GraderLabels)
	f.Symbols = withEntries(f.Symbols, own.Symbols)
	f.Spellings = withEntries(f.Spellings, own.Spellings)
	return f
}

// withEntries answers base's entries with own's over them.
func withEntries[V any](base, own map[string]V) map[string]V {
	out := map[string]V{}
	maps.Copy(out, base)
	maps.Copy(out, own)
	return out
}

// marketWords is a game's market words (marketFile.with) compiled against its
// reading.
type marketWords struct {
	// cuts are the sales words, longest first, then the sales patterns.
	cuts []*regexp.Regexp
	// slab finds the graders, their grades and grade words (slabReader).
	slab slabReader
	// known finds the phrases the reading knows that hold a sales word, a
	// lot's words or a raw card's; nil for none.
	known *regexp.Regexp
	lots  []*regexp.Regexp
	raw   []*regexp.Regexp
	// spelled finds the words sellers write their own way (Spellings), by
	// their words in spellings; nil for none.
	spelled   *regexp.Regexp
	spellings map[string]string
}

// newMarketWords compiles the file's words with the slab reader and, of the
// phrases the reading knows (spelled by words), those holding a sales word, a
// lot's words or a raw card's, which are kept whole.
func newMarketWords(file marketFile, known []string, slab slabReader) (marketWords, error) {
	out := marketWords{slab: slab, spellings: map[string]string{}}
	for written, known := range file.Spellings {
		out.spellings[words(written)] = known
	}
	out.spelled = phrasesPattern(slices.Collect(maps.Keys(out.spellings)))
	sales := slices.DeleteFunc(phrases(file.SalesWords), func(phrase string) bool { return phrase == "" })
	for _, phrase := range sales {
		out.cuts = append(out.cuts, regexp.MustCompile(`(?i)\b`+phrasePattern(phrase, `[\s-]+`)+`\b`))
	}
	patterns, err := compileAll(file.from, file.SalesPatterns)
	if err != nil {
		return out, err
	}
	out.cuts = append(out.cuts, patterns...)
	out.lots, err = compileAll(file.from, file.Lots)
	if err != nil {
		return out, err
	}
	out.raw, err = compileAll(file.from, file.Raw)
	if err != nil {
		return out, err
	}

	// A known phrase that is itself a sales word ("ultra rare") sells.
	holds := func(phrase string) bool {
		if slices.Contains(sales, phrase) {
			return false
		}
		return slices.ContainsFunc(sales, func(word string) bool { return hasPhrase(phrase, word) }) ||
			slices.ContainsFunc(slices.Concat(patterns, out.lots, out.raw), func(pattern *regexp.Regexp) bool {
				return pattern.MatchString(phrase)
			})
	}
	out.known = phrasesPattern(slices.DeleteFunc(slices.Clone(known), func(phrase string) bool {
		return !holds(phrase)
	}))
	return out, nil
}

// phrasePattern answers a pattern finding a phrase spelled by words in a title
// as written: its words with the marks between given, an apostrophe anywhere
// in a word, "&" for "and", "é" for "e".
func phrasePattern(phrase, between string) string {
	var spelled []string
	for _, word := range strings.Fields(phrase) {
		if word == "and" {
			spelled = append(spelled, `(?:and|&)`)
			continue
		}
		letters := make([]string, 0, len(word))
		for _, letter := range word {
			// An "e" is written with its accent too ("Pokémon").
			if letter == 'e' {
				letters = append(letters, `[eé]`)
				continue
			}
			letters = append(letters, regexp.QuoteMeta(string(letter)))
		}
		spelled = append(spelled, strings.Join(letters, `['’]?`))
	}
	return strings.Join(spelled, between)
}

// keptSpans answers where in a title the slab read from it and the known
// phrases stand.
func (w marketWords) keptSpans(title string, slab sellerSlab) [][]int {
	kept := slab.spans()
	if w.known != nil {
		kept = append(kept, w.known.FindAllStringIndex(title, -1)...)
	}
	return kept
}

// overlaps reports whether a span overlaps any of the spans given.
func overlaps(span []int, spans [][]int) bool {
	return slices.ContainsFunc(spans, func(other []int) bool { return span[0] < other[1] && other[0] < span[1] })
}

// respelled answers a title with the words sellers write their own way
// written as the readings know them ("Beckett 9.5" is "BGS 9.5").
func (w marketWords) respelled(title string) string {
	if w.spelled == nil {
		return title
	}
	return w.spelled.ReplaceAllStringFunc(title, func(written string) string { return w.spellings[words(written)] })
}

// cutRead answers a title without its sales words and marks, its spaces made
// single (a title with none is answered as written), with the slab read from
// the title as written and whether that is the title answered (nothing was
// cut), so that the slab is not read from it again.
func (w marketWords) cutRead(title string) (string, sellerSlab, bool) {
	slab := w.slab.read(title)
	kept := w.keptSpans(title, slab)
	removed := make([]bool, len(title))
	cutAny := false
	for _, pattern := range w.cuts {
		for _, found := range pattern.FindAllStringIndex(title, -1) {
			if overlaps(found, kept) {
				continue
			}
			cutAny = true
			for at := found[0]; at < found[1]; at++ {
				removed[at] = true
			}
		}
	}
	if !cutAny {
		return title, slab, true
	}
	var out strings.Builder
	for at := range len(title) {
		switch {
		case !removed[at]:
			out.WriteByte(title[at])
		case at == 0 || !removed[at-1]:
			out.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(out.String()), " "), slab, false
}

// severalCards reports whether a title, outside the phrases the reading
// knows, lists several cards (Lots).
func (w marketWords) severalCards(title string) bool {
	if w.known != nil {
		title = w.known.ReplaceAllString(title, " "+gap+" ")
	}
	return slices.ContainsFunc(w.lots, func(lot *regexp.Regexp) bool { return lot.MatchString(title) })
}

// ungraded reports whether a title, outside the phrases the reading knows,
// lists a card no grader has slabbed (Raw).
func (w marketWords) ungraded(title string) bool {
	if w.known != nil {
		title = w.known.ReplaceAllString(title, " "+gap+" ")
	}
	return slices.ContainsFunc(w.raw, func(raw *regexp.Regexp) bool { return raw.MatchString(title) })
}

// PokemonMarket matches the titles sellers give graded Pokemon cards on a
// marketplace. It reads through the Pokemon matcher's catalog index, its
// vocabulary and its gates, which it shares, with rules of its own.
type PokemonMarket struct {
	pokemon *Pokemon
	// settings are the Pokemon matcher's defaults with keepsSlab and
	// refusesLanguage set: a refusal after the slab keeps it, and a language
	// is refused once the slab is read, so the refusal carries it.
	settings titleDefaults
	words    marketWords
	// symbols are the symbols sellers put in names and the catalog's words
	// for them (symbolsWritten).
	symbols map[string]string
	// numbers finds a title's collector numbers and what is none.
	numbers titleNumbers
	// aliases rewrite a seller's set and era wordings and the "FA" of a full
	// art into the catalog's words, after the house's
	// (data/market_pokemon.json).
	aliases []alias
	// promoEras are the years each Black Star promo set was printed.
	promoEras map[string]promoEra
	// setCodes are the codes a grader's label writes for a set ("DRI", the
	// "SV10" of "SV10: Destined Rivals"), lower case, by set as titles spell
	// it; codeSets are the sets by code.
	setCodes map[string][]string
	codeSets map[string][]string
	// labelled finds the set codes that are words too ("Gen", "Evo", "Pal";
	// marketPokemonFile.WordCodes) written the way a grader's label writes a
	// code, right before a language ("PAL EN"); nil for none. Elsewhere such a code
	// is no set evidence (wordCodes).
	labelled  *regexp.Regexp
	wordCodes map[string]bool
	// errorPrints are the words naming each error copy the catalog sells
	// apart from its card (marketPokemonFile.ErrorPrints), by product.
	errorPrints map[int64][]string
	// languages finds the words sellers write for a language the house does
	// not read (marketPokemonFile.Languages); nil for none.
	languages *regexp.Regexp
	// notLanguages finds the known phrases and NotLanguages holding such a
	// word, which name no language; nil for none.
	notLanguages *regexp.Regexp
	// exNames are the names of the cards another card's name is with "ex"
	// after it ("blastoise" of "blastoise ex").
	exNames map[string]bool
}

// wordEx is the word of an ex card's name and of the EX era.
const wordEx = "ex"

// newExNames answers the names another card's name is with "ex" after it.
func newExNames(p *Pokemon) map[string]bool {
	names := map[string]bool{}
	for _, cards := range p.byNumber {
		for _, candidate := range cards {
			names[candidate.name] = true
		}
	}
	out := map[string]bool{}
	for name := range names {
		if plain, ok := strings.CutSuffix(name, " "+wordEx); ok && names[plain] {
			out[plain] = true
		}
	}
	return out
}

// NewPokemonMarket builds the marketplace reading of Pokemon titles around a
// Pokemon matcher (NewPokemon), whose index it reads through. The product
// reading is made from it (NewPokemonMarketProduct), so that the two share
// that index. It reads through a copy of the matcher holding nothing only
// the house reading reads (withoutHouseReading): a seller's title, read the
// house's way where it carries no collector number (houseReading), is never
// read by a house's wording, word or rule.
func NewPokemonMarket(p *Pokemon) (*PokemonMarket, error) {
	p = p.withoutHouseReading()
	var shared marketFile
	err := readStrictData(marketData, &shared)
	if err != nil {
		return nil, err
	}
	var own marketPokemonFile
	err = readStrictData(marketPokemonData, &own)
	if err != nil {
		return nil, err
	}
	shared.from, own.from = marketData, marketPokemonData
	file := shared.with(own.marketFile)
	known := pokemonKnownPhrases(p)
	notGraders := phrases(file.GraderWordsInNames)
	for _, phrase := range known {
		if slices.ContainsFunc(strings.Fields(phrase), reIsGrader.MatchString) {
			notGraders = append(notGraders, phrase)
		}
	}
	slab, err := newSlabReader(p.grades, notGraders, p.numbered).withCardWords(known).
		withLabels(phrases(file.GradeLabels))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file.from, err)
	}
	slab, err = slab.withGraderLabels(file.GraderLabels)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file.from, err)
	}
	slab.subgrades = file.SubgradeWords
	// The grader's words in names and the wordings the aliases rewrite are
	// kept whole, so that no sales word is cut from one ("Rare ACE",
	// "Pokemon Game Base 2"); one that is a sales word itself ("ACE SPEC") is
	// cut whole (newMarketWords).
	keep := slices.Concat(phrases(file.GraderWordsInNames), phrases(file.NotLots))
	for _, rewrite := range own.Aliases {
		keep = append(keep, words(rewrite.From))
	}
	sold, err := newMarketWords(file, slices.Concat(known, keep), slab)
	if err != nil {
		return nil, err
	}
	settings := p.titleDefaults
	settings.keepsSlab, settings.refusesLanguage = true, true
	others, err := compileAll(file.from, file.NotNumbers)
	if err != nil {
		return nil, err
	}
	numbers, err := newTitleNumbers(p, own.PromoCodes, others)
	if err != nil {
		return nil, err
	}
	eras, err := newPromoEras(p, own.PromoEras)
	if err != nil {
		return nil, err
	}
	setCodes, codeSets := newSetCodes(p, known)
	labelled, wordCodes, err := newWordCodes(own.WordCodes, codeSets)
	if err != nil {
		return nil, err
	}
	errorPrints, err := newErrorPrints(p, own.ErrorPrints)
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
	aliases := make([]alias, 0, len(own.Aliases))
	for _, rewrite := range own.Aliases {
		aliases = append(aliases, alias{From: words(rewrite.From), To: words(rewrite.To)})
	}
	return &PokemonMarket{pokemon: p, settings: settings, words: sold, symbols: file.Symbols,
		numbers: numbers, aliases: aliases, promoEras: eras, setCodes: setCodes, codeSets: codeSets,
		labelled: labelled, wordCodes: wordCodes, errorPrints: errorPrints, exNames: newExNames(p),
		languages: languages, notLanguages: phrasesPattern(notLanguages)}, nil
}

// pokemonKnownPhrases answers the phrases, spelled by words, that the Pokemon
// reading knows as a card's: the catalog's card and set names and the
// vocabulary's descriptions, packaging and variant words.
func pokemonKnownPhrases(p *Pokemon) []string {
	known := map[string]bool{}
	add := func(list ...string) {
		for _, phrase := range list {
			known[phrase] = true
		}
	}
	for _, cards := range p.byNumber {
		for _, card := range cards {
			add(card.name, card.set)
		}
	}
	add(p.harmless...)
	add(p.eras...)
	add(p.descriptions...)
	add(p.packaging...)
	add(p.boxNames...)
	for _, list := range []map[string][]string{p.variants, p.traits, p.setWordings} {
		for _, named := range list {
			add(named...)
		}
	}
	return slices.Sorted(maps.Keys(known))
}

// reSpacedFraction is a collector number written with spaces about its slash
// ("58 / 102", "58 /102"), which the serial patterns would read as a run.
var reSpacedFraction = regexp.MustCompile(`\b([A-Za-z]{0,3}[0-9]+)\s*/\s*([A-Za-z]{0,3}[0-9]+)\b`)

// CatalogProblems answers the rules of the data the catalog does not bear out
// that the marketplace reading reads (Pokemon.CatalogProblems: a promo set
// series, whose wordings it then does not know), each switched off; the house
// reading's own are not its. None when all is well.
func (m *PokemonMarket) CatalogProblems() []string {
	return m.pokemon.CatalogProblems()
}

// Match finds the card and printing a seller's title names. The symbols of
// names are written as words and a number's slash closed up; sales words go
// next; then the house gates, the slab and the language, as run reads them.
func (m *PokemonMarket) Match(row Row) Verdict {
	var call marketCall
	call.labelled = m.labelledCodes(row.Title)
	call.ungraded = m.words.ungraded(row.Title)
	row.Title, call.slab, call.read = m.prepareRead(row.Title)
	call.PokemonMarket, call.title = m, row.Title
	verdict := run(&call, row)
	if !m.words.slab.ownsLabel(verdict.GradeLabel, verdict.Grader) {
		// The house reads a label word after any grade; it is the label only
		// of a grader that prints it (GraderLabels).
		verdict.GradeLabel = ""
	}
	return verdict
}

// marketCall is the marketplace reading of one title: the slab prepare read
// from the title it answered (read), which screen takes rather than read it
// again, and the word codes the title as written writes as a label does
// (labelledCodes), which the sales cut may not leave readable ("EN"), and
// whether it lists a raw card (Raw), which the cut may not leave readable
// either ("Not Graded").
type marketCall struct {
	*PokemonMarket
	title    string
	slab     sellerSlab
	read     bool
	labelled []string
	ungraded bool
}

// screen is the reading's screen, with the slab prepare read where the house
// left the title as prepare answered it.
func (c *marketCall) screen(row Row) screening {
	var s screening
	if c.read {
		s = c.screenWith(row, func(title string) sellerSlab {
			if title == c.title {
				return c.slab
			}
			return c.words.slab.read(title)
		})
	} else {
		s = c.PokemonMarket.screen(row)
	}
	if s.language == "" {
		s.language = spokenIn(c.languages, c.notLanguages, row.Title)
	}
	carried := marketScreenOf(s)
	carried.labelled, carried.ungraded = c.labelled, c.ungraded
	s.extra = carried
	return s
}

// spokenIn answers the language word a title writes that languages finds
// outside the phrases notLanguages finds, "" for none.
func spokenIn(languages, notLanguages *regexp.Regexp, title string) string {
	if languages == nil {
		return ""
	}
	if notLanguages != nil {
		title = notLanguages.ReplaceAllString(title, " "+gap+" ")
	}
	return languages.FindString(title)
}

// prepare answers a title with its symbols written as words, its numbers'
// slashes closed up and its sales words taken out.
func (m *PokemonMarket) prepare(title string) string {
	out, _, _ := m.prepareRead(title)
	return out
}

// prepareRead is prepare, with the slab read from the title answered when
// nothing was cut from it (read), so that it is read once.
func (m *PokemonMarket) prepareRead(title string) (string, sellerSlab, bool) {
	title = m.symbolsWritten(m.words.respelled(title))
	return m.words.cutRead(reSpacedFraction.ReplaceAllString(title, "$1/$2"))
}

// symbolsNear is how many words on either side of a symbol may already spell
// its words ("★ Gold Star").
const symbolsNear = 2

// symbolsWritten answers a title with its symbols written as the catalog's
// words, but where the words within symbolsNear of the symbol already spell
// them, as the title then writes them twice; there the symbol is a gap.
func (m *PokemonMarket) symbolsWritten(title string) string {
	var spaced strings.Builder
	for _, r := range title {
		if _, ok := m.symbols[string(r)]; ok {
			spaced.WriteString(" " + string(r) + " ")
			continue
		}
		spaced.WriteRune(r)
	}
	fields := strings.Fields(spaced.String())
	out := make([]string, 0, len(fields))
	for at, field := range fields {
		said, ok := m.symbols[field]
		if !ok {
			out = append(out, field)
			continue
		}
		near := words(strings.Join(fields[max(0, at-symbolsNear):min(len(fields), at+symbolsNear+1)], " "))
		if !hasPhrase(near, words(said)) {
			out = append(out, said)
		}
	}
	return strings.Join(out, " ")
}

func (m *PokemonMarket) defaults() *titleDefaults {
	return &m.settings
}

// screen is Pokemon's screen with the slab a seller's title states
// (slabReader) in place of the house's reading of its last grader.
func (m *PokemonMarket) screen(row Row) screening {
	return m.screenWith(row, m.words.slab.read)
}

// screenWith is screen, reading the slab with the function given. What is no
// collector number in the screened title is found here too, once.
func (m *PokemonMarket) screenWith(row Row, read func(string) sellerSlab) screening {
	s := m.pokemon.screen(row)
	slab := read(s.title)
	parsed := slab.parsed(s.title, *s.parsed)
	s.parsed = &parsed
	notNumbers, year := m.numbers.notNumbers(s.title)
	s.extra = marketScreen{slab: slab, title: s.title, notNumbers: notNumbers, year: year}
	return s
}

// marketScreen is what the marketplace reading carries from its screening:
// the slab the title states, in the screened title (title) what is no
// collector number and its first year (titleNumbers.notNumbers), the word
// codes the title writes as a label does and whether it lists a raw card
// (marketCall).
type marketScreen struct {
	slab       sellerSlab
	title      string
	notNumbers [][]int
	year       int
	labelled   []string
	ungraded   bool
}

// marketScreenOf answers what screen carried.
func marketScreenOf(s screening) marketScreen {
	carried, ok := s.extra.(marketScreen)
	if !ok {
		return marketScreen{}
	}
	return carried
}

// refused refuses a listing of several cards (Lots, or several "#" numbers),
// then of a card no grader has slabbed (Raw), then what the Pokemon matcher
// refuses but a language, which waits for the slab (refusesLanguage), then a
// title stating two slabs (grade_mismatch). A "#" number that is none (a
// cert's, a year) is no card listed either.
func (m *PokemonMarket) refused(row Row, s screening) string {
	carried := marketScreenOf(s)
	if row.Title == carried.title {
		row.Title = cutSpans(row.Title, carried.notNumbers, " ")
	} else {
		row.Title = m.numbers.withoutNotNumbers(row.Title)
	}
	if m.words.severalCards(row.Title) || m.pokemon.listsCards(row.Title) {
		return ReasonSeveralCards
	}
	if carried.ungraded {
		return ReasonNotGraded
	}
	slab := carried.slab
	s.language = ""
	reason := m.pokemon.refused(row, s)
	if reason == "" && slab.several {
		// Two slabs stated: neither is taken, and no slab is kept.
		return ReasonGradeMismatch
	}
	return reason
}

// readTitle reads the title's collector numbers, its year and, from what is
// neither nor the slab, its words (marketReading).
func (m *PokemonMarket) readTitle(reading *titleReading) {
	carried := marketScreenOf(reading.screening)
	slabs := carried.slab.spans()
	notNumbers := carried.notNumbers
	numbers, parts, year := m.numbers.readWith(reading.title, slabs, notNumbers, carried.year)
	read := marketReading{numbers: numbers, parts: parts, year: year, slabs: slabs, labelled: carried.labelled}
	if len(numbers) == 0 {
		read.taken = slices.Concat(slabs, notNumbers, spansOf(m.words.slab.numbered, reading.title))
		read.bare = standingNumbers(reading.title, read.taken)
	}
	reading.extra = read
}

// marketReading is what readTitle carries to the lookups: the collector
// numbers, the title's parts between what was read out of it, its year (0 for
// none) and where its slab stands; for a title with no number, its bare
// numbers ("Paldea Evolved 231 Meowscarada ex") and what was taken out of it
// besides (taken), which labelNumber reads; and the word codes it writes as a
// label does (labelled). record marks a product record's reading, whose
// numbers naming different cards are the record disagreeing with itself,
// not a listing of several cards.
type marketReading struct {
	numbers  []titleNumber
	parts    []string
	year     int
	slabs    [][]int
	bare     [][]int
	taken    [][]int
	labelled []string
	record   bool
}

// reBareNumber is a number of one to three digits standing alone.
var reBareNumber = regexp.MustCompile(`\b[0-9]{1,3}\b`)

// standingNumbers answers where a title writes a number standing alone outside
// what was taken out of it: not part of a grade ("9.5"), a decimal or a
// fraction.
func standingNumbers(title string, taken [][]int) [][]int {
	var out [][]int
	for _, found := range reBareNumber.FindAllStringIndex(title, -1) {
		before, after := byte(' '), byte(' ')
		if found[0] > 0 {
			before = title[found[0]-1]
		}
		if found[1] < len(title) {
			after = title[found[1]]
		}
		if strings.ContainsRune("./,#", rune(before)) || strings.ContainsRune("./,", rune(after)) || overlaps(found, taken) {
			continue
		}
		out = append(out, found)
	}
	return out
}

// labelNumber reads a title with no collector number the way a grader's label
// writes one, bare ("PALDEA EVOLVED 231 MEOWSCARADA EX"): one bare number
// that is a card's of a set the title spells, whose name the title spells,
// written right after the set's name or right before or after the card's
// name. A number inside the set's name ("151"), or more than one such, is
// none; ok is false then.
func (m *PokemonMarket) labelNumber(reading *titleReading, read marketReading) (marketReading, bool) {
	p := m.pokemon
	plain, _ := p.readPieces(read.parts, false)
	plain = aliased(plain, m.aliases)
	// Side by side within one part: nothing read out of the title (a slab, a
	// year) stands between.
	parts := aliased(p.respell(apart(read.parts), false), m.aliases)
	var chosen []int
	for _, span := range read.bare {
		written := reading.title[span[0]:span[1]]
		beside := slices.ContainsFunc(p.inNamedSet(p.named(written, plain, false), plain), func(card *pokemonCard) bool {
			if hasPhrase(card.set, written) || hasPhrase(card.name, written) {
				return false
			}
			return hasPhrase(parts, card.set+" "+written) || hasPhrase(parts, written+" "+card.name) ||
				hasPhrase(parts, card.name+" "+written)
		})
		if !beside {
			continue
		}
		if chosen != nil {
			return read, false
		}
		chosen = span
	}
	if chosen == nil {
		return read, false
	}
	read.numbers = []titleNumber{{number: numberKey(reading.title[chosen[0]:chosen[1]])}}
	read.parts = partsBetween(reading.title, append(slices.Clone(read.taken), chosen))
	return read, true
}

// marketReadingOf answers what readTitle carried.
func marketReadingOf(reading *titleReading) marketReading {
	carried, ok := reading.extra.(marketReading)
	if !ok {
		return marketReading{}
	}
	return carried
}

// pickNumber settles the row: a title with no collector number is the house's
// reading, one with numbers is looked up by them, plainly and widened.
func (m *PokemonMarket) pickNumber(reading *titleReading) numberPick {
	read := marketReadingOf(reading)
	if len(read.numbers) == 0 {
		labeled, ok := m.labelNumber(reading, read)
		if !ok {
			return settledAs(m.houseReading(reading, read))
		}
		read = labeled
	}
	plain := m.byNumbers(reading, read, false)
	widen := func() Verdict { return m.byNumbers(reading, read, true) }
	if !refusesStated(plain) {
		return settledAs(eitherPass(plain, widen))
	}
	// What the plain reading found the title to state stands, unless the
	// widened reading matches.
	widened := widen()
	if widened.Status == Matched {
		return settledAs(widened)
	}
	return settledAs(plain)
}

// refusesStated reports whether a verdict is stated's refusal of a title
// stating what its one product is not.
func refusesStated(verdict Verdict) bool {
	return verdict.Status == Rejected && (verdict.Reason == ReasonPrinting || verdict.Reason == ReasonVariant)
}

// resolveNumber is never reached: pickNumber settles every title.
func (m *PokemonMarket) resolveNumber(_ string, _ bool, reading *titleReading) Verdict {
	return answer(reading.slab, Unmatched, ReasonNoCard)
}

// houseReading answers a title with no collector number as the house reads
// it, with the slab this reading read: the title is given without its slab
// and with the grader and grade written after it, as a house writes them, and
// with nothing stated beside it.
func (m *PokemonMarket) houseReading(reading *titleReading, read marketReading) Verdict {
	title := cutSpans(reading.title, read.slabs, " ")
	slab := reading.slab
	title += " " + slab.Grader + " " + strconv.FormatFloat(slab.Grade, 'f', -1, 64)
	row := reading.row
	verdict := m.pokemon.Match(Row{Kind: row.Kind, Source: row.Source, ID: row.ID, Game: row.Game, Title: title})
	verdict.Grader, verdict.Grade, verdict.GradeLabel = slab.Grader, slab.Grade, slab.GradeLabel
	return verdict
}

// byNumbers looks the title's collector numbers up, the plain or widened way:
// each finds the cards of its number (and total) whose name the title spells,
// longest name first. In a title, numbers naming cards of different names are
// several cards, refused; numbers naming one card's reprints ("4/102 4/130"),
// or a record's numbers disagreeing, leave it ambiguous among them. A number
// naming none ("N/M", or "#N" restating no other's number or total)
// beside one naming a card leaves a would-be match a word unexplained; a
// promo's letters naming none are a set's code ("SWSH11"). The set is the one
// the title names, else the one the
// cards found are all of where a number carried more than its digits, else
// the promo set the house reads from the number;
// the printing and the leftover words are the house's (chooseAmong).
func (m *PokemonMarket) byNumbers(reading *titleReading, read marketReading, widened bool) Verdict {
	p := m.pokemon
	slab := reading.slab
	plain, seamed := p.readPieces(read.parts, widened)
	plain, seamed = aliased(plain, m.aliases), aliased(seamed, m.aliases)
	for _, number := range read.numbers {
		if number.set != "" && !hasPhrase(plain, number.set) {
			plain, seamed = plain+" "+number.set, seamed+" "+seam+" "+number.set
		}
	}

	var cards []*pokemonCard
	var naming *titleNumber
	stray, qualified, reprints := false, false, false
	for i, number := range read.numbers {
		found := m.numberCards(number, plain, read.parts, widened)
		if len(found) > 0 {
			qualified = qualified || number.qualified()
		}
		switch {
		case len(found) == 0:
			stray = stray || number.fraction || (number.hashed && !restates(number, read.numbers))
			continue
		case naming == nil:
			cards, naming = found, &read.numbers[i]
			continue
		}
		shared := slices.DeleteFunc(slices.Clone(cards), func(candidate *pokemonCard) bool {
			return !slices.Contains(productsOf(found), candidate.product)
		})
		switch {
		case len(shared) == 0 && !read.record && !sharesName(cards, found):
			return refusal(slab, ReasonSeveralCards)
		case len(shared) == 0 && read.record:
			return ambiguous(slab, ReasonSeveralCards, productsOf(slices.Concat(cards, found)))
		case len(shared) == 0:
			// One card's reprints: a number after them may still name another card.
			reprints, cards = true, slices.Concat(cards, found)
		case !reprints:
			cards = shared
		}
	}
	if naming == nil {
		return answer(slab, Unmatched, ReasonNoCard)
	}
	if reprints {
		return ambiguous(slab, ReasonSeveralCards, productsOf(cards))
	}

	inSet := p.inNamedSet(cards, plain)
	// A set code the title writes is the set where none is spelled.
	if coded := m.codedSets(plain, read.labelled); len(inSet) == 0 && len(coded) == 1 {
		inSet = slices.DeleteFunc(slices.Clone(cards), func(candidate *pokemonCard) bool {
			return candidate.set != coded[0]
		})
	}
	// A bare "#218" with no set named may be a card of a set the catalog
	// does not hold yet: the cards' one set is taken only for a number
	// written with a total or a promo's or subset's letters.
	if len(inSet) == 0 && len(setsOf(cards)) == 1 && qualified {
		inSet = cards
	}
	if len(inSet) == 0 {
		promos := p.promoSetOf(cards, naming.number, plain, seamed, read.year)
		if len(setsOf(promos)) == 1 {
			inSet = promos
		}
	}
	if len(inSet) == 0 {
		return ambiguousAmong(slab, ReasonNoSetOverlap, productsOf(cards))
	}
	if !naming.qualified() && m.outOfEra(inSet, read.year) {
		promos := slices.DeleteFunc(slices.Clone(cards), func(candidate *pokemonCard) bool { return !candidate.promoSet })
		return ambiguousAmong(slab, ReasonYear, productsOf(promos))
	}
	if sets := setsOf(inSet); len(sets) == 1 {
		// The set's codes are its words; another set's are left over.
		plain, seamed = m.withoutCodes(plain, sets[0]), m.withoutCodes(seamed, sets[0])
		written := apart(read.parts)
		plain, seamed = exShared(plain, written, inSet), exShared(seamed, written, inSet)
	}
	inSet = m.withoutErrorPrints(inSet, plain)
	verdict := p.chooseAmong(slab, inSet, plain, seamed, read.year)
	if verdict.Status != Matched {
		if read.record {
			return verdict
		}
		return m.stated(verdict, inSet, plain, seamed)
	}
	product := verdict.ProductID
	copies := m.promoCopies(inSet, product, plain)
	if stray || len(copies) > 0 {
		verdict.ProductID, verdict.Printing, verdict.CardID = 0, "", ""
	}
	switch {
	case len(copies) > 0:
		return ambiguous(verdict, ReasonVariant, productsOf(slices.Concat(copies, cardsOf(inSet, product))))
	case stray:
		return ambiguous(verdict, ReasonUnexplained, []int64{product})
	}
	return verdict
}

// stated answers a verdict left open on one product with what its title
// states: a copy sold apart is refused variant, a printing only such a copy
// has is rejected printing, a printing the card has is carried.
func (m *PokemonMarket) stated(verdict Verdict, inSet []*pokemonCard, body, seamed string) Verdict {
	if verdict.Status != Ambiguous || len(verdict.Candidates) != 1 {
		return verdict
	}
	cards := cardsOf(inSet, verdict.Candidates[0])
	if len(cards) == 0 {
		return verdict
	}
	if slices.ContainsFunc(cards, func(card *pokemonCard) bool { return m.namesCopy(card, body) }) {
		return refusal(verdict, ReasonVariant)
	}
	finishes := parseFinishes(withoutNegatedFinishes(seamed))
	if len(finishes) == 0 {
		return verdict
	}
	options := m.statedOptions(cards, finishes)
	switch {
	case len(options) == 1:
		verdict.Printing = options[0].finish.TCGplayer
	case len(options) == 0 && len(m.statedOptions(m.copiesOf(cards), finishes)) > 0:
		verdict.Status, verdict.Reason = Rejected, ReasonPrinting
	}
	return verdict
}

// reNegatedFinish finds a finish wording a title negates ("Not 1st Edition",
// "Non 1st Edition", "No Reverse Holo", "not a 1st edition"), which states no
// finish; "Non-Holo" states the non-holo finish and is kept (negatedFinish).
var reNegatedFinish = regexp.MustCompile(`(?i)\b(?:not|non|no)(?:[\s-]+an?)?[\s-]*(?:` + strings.Join([]string{
	strings.TrimPrefix(reReverseHolo.String(), "(?i)"), strings.TrimPrefix(reFirstEdition.String(), "(?i)"),
	strings.TrimPrefix(reShadowless.String(), "(?i)"), strings.TrimPrefix(reUnlimited.String(), "(?i)"),
	strings.TrimPrefix(reHolo.String(), "(?i)"),
}, "|") + `)`)

// withoutNegatedFinishes cuts the finish wordings a text negates out of it,
// each leaving a gap; a "Non-Holo" stays.
func withoutNegatedFinishes(text string) string {
	return reNegatedFinish.ReplaceAllStringFunc(text, func(negated string) string {
		if reNonHolo.FindString(negated) == negated {
			return negated
		}
		return " " + gap + " "
	})
}

// statedOptions answers the printings of the cards the finish words a title
// states leave (options), where it states no edition either edition's: the
// reading's Unlimited for a title naming none is a default, not a statement.
func (m *PokemonMarket) statedOptions(cards []*pokemonCard, finishes []string) []option {
	options := m.pokemon.options(cards, finishes)
	if slices.Contains(finishes, finishFirstEdition) || slices.Contains(finishes, finishUnlimited) {
		return options
	}
	return append(options, m.pokemon.options(cards, append(slices.Clone(finishes), finishFirstEdition))...)
}

// copiesOf answers the copies of the cards (copyOf) the catalog sells apart.
func (m *PokemonMarket) copiesOf(cards []*pokemonCard) []*pokemonCard {
	var out []*pokemonCard
	for _, card := range cards {
		for _, other := range m.pokemon.byNumber[card.number] {
			if copyOf(other, card) && !slices.Contains(out, other) {
				out = append(out, other)
			}
		}
	}
	return out
}

// namesCopy reports whether a title names a copy of the card that the
// catalog sells apart (copyOf), by the words of a promo type the copy has and
// the card has not.
func (m *PokemonMarket) namesCopy(card *pokemonCard, body string) bool {
	p := m.pokemon
	for _, other := range m.copiesOf([]*pokemonCard{card}) {
		for _, promoType := range other.card.PromoTypes {
			if slices.Contains(card.card.PromoTypes, promoType) {
				continue
			}
			if p.spellsVariant(body, promoType) || p.hintsVariant(body, promoType) {
				return true
			}
		}
	}
	return false
}

// sharesName reports whether a card of one group has the name of a card of
// the other.
func sharesName(cards, others []*pokemonCard) bool {
	return slices.ContainsFunc(cards, func(card *pokemonCard) bool {
		return slices.ContainsFunc(others, func(other *pokemonCard) bool { return other.name == card.name })
	})
}

// exShared answers a title's words with an EX-era set's "ex" written in where
// the title spells the set without it and its only "ex" is an ex card's
// name's ("Exploud ex 92/100 Crystal Guardians" is the ex card of EX Crystal
// Guardians): there one word serves the name and the set. The title as
// written (written, apart) must give the name's "ex" itself (writesEx). A
// plain card's title gets nothing: its "ex" is the set's only beside the set
// (calledEx).
func exShared(text, written string, cards []*pokemonCard) string {
	for _, card := range cards {
		rest, era := strings.CutPrefix(card.set, wordEx+" ")
		if !era || !strings.HasSuffix(card.name, " "+wordEx) || !writesEx(card, written) {
			continue
		}
		left := without(text, card.name)
		if hasPhrase(left, card.set) || !hasPhrase(left, rest) {
			continue
		}
		padded := " " + text + " "
		if at := strings.Index(padded, " "+rest+" "); at >= 0 {
			return strings.TrimSpace(padded[:at] + " " + wordEx + padded[at:])
		}
	}
	return text
}

// writesEx reports whether a title's words as written (apart: before any
// alias) give an ex card's "ex" right after its Pokemon's name, across what
// was read out between them ("Rayquaza XY69 EX"), so that the title spells
// the card's full name itself: an "ex" an alias writes in ("Unseen Forces"
// read as "EX Unseen Forces") never completes a name, and "Lugia 105/115
// Unseen Forces" is no Lugia ex. A card whose name ends in no "ex" is not
// asked.
func writesEx(card *pokemonCard, written string) bool {
	plain, isEx := strings.CutSuffix(card.name, " "+wordEx)
	fields := strings.Fields(plain)
	if !isEx || len(fields) == 0 {
		return true
	}
	joined := strings.Join(slices.DeleteFunc(strings.Fields(written), func(word string) bool { return word == gap }), " ")
	return hasPhrase(joined, fields[len(fields)-1]+" "+wordEx)
}

// restates reports whether a "#" number is another number's digits or total
// written again ("102/108 #108").
func restates(number titleNumber, numbers []titleNumber) bool {
	return slices.ContainsFunc(numbers, func(other titleNumber) bool {
		return other != number && (other.number == number.number || numberKey(other.total) == number.number)
	})
}

// cardsOf answers the cards given sold under the product.
func cardsOf(cards []*pokemonCard, product int64) []*pokemonCard {
	return slices.DeleteFunc(slices.Clone(cards), func(candidate *pokemonCard) bool { return candidate.product != product })
}

// promoCopies answers, for a title calling its card a promo that matched a
// set's card, the catalog's promo copies of that card (copyOf: a Pokemon Day
// stamp, a cosmos holo), which the title may mean; none for a promo set's card
// or a title with no promo word.
func (m *PokemonMarket) promoCopies(inSet []*pokemonCard, product int64, body string) []*pokemonCard {
	if !slices.ContainsFunc(promoWords, func(phrase string) bool { return hasPhrase(body, phrase) }) {
		return nil
	}
	var copies []*pokemonCard
	for _, card := range cardsOf(inSet, product) {
		if card.promoSet {
			return nil
		}
		for _, other := range m.pokemon.byNumber[card.number] {
			if copyOf(other, card) && (other.promoSet || len(other.card.PromoTypes) > 0) {
				copies = append(copies, other)
			}
		}
	}
	return copies
}

// calledEx reports whether a title's parts call a card by another card's
// name, its name and "ex" ("Blastoise ex" for the 2/100 Blastoise), where the
// "ex" is not the era's: an upper-case "EX" right before the card's set in
// one part (eraApart: "Blastoise EX Crystal Guardians 2/100"; not "Blastoise
// ex Crystal Guardians 2/100", whose lower-case "ex" is the name's, nor
// "Blastoise EX 2/100 Crystal Guardians").
func (m *PokemonMarket) calledEx(card *pokemonCard, parts []string) bool {
	return m.exNames[card.name] && hasPhrase(apart(parts), card.name+" "+wordEx) &&
		!hasPhrase(eraApart(parts), card.name+" "+card.set)
}

// reNameEx is an "ex" written other than upper case ("ex", "Ex"): a card's
// name's, never an EX-era set's.
var reNameEx = regexp.MustCompile(`\b(?:ex|Ex|eX)\b`)

// nameEx stands in eraApart for an "ex" that is a name's.
const nameEx = "exname"

// eraApart is apart with every "ex" not written upper case (reNameEx) read
// as no set's word, so that only an upper-case "EX" spells an EX-era set.
func eraApart(parts []string) string {
	written := make([]string, 0, len(parts))
	for _, part := range parts {
		written = append(written, reNameEx.ReplaceAllString(part, nameEx))
	}
	return apart(written)
}

// apart answers a title's parts spelled by words, a gap between each.
func apart(parts []string) string {
	spelled := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = words(part); part != "" {
			spelled = append(spelled, part)
		}
	}
	return strings.Join(spelled, " "+gap+" ")
}

// numberCards answers the cards of a number whose name the title spells (named),
// of its total where the title writes one, and of the set its promo code names
// ("MEP 125"); a "#" number without a promo set's letters may be a promo's of
// the set the title spells (namedWithoutPrefix). An ex card's name is spelled
// only where the title's parts as written give its "ex" (writesEx).
func (m *PokemonMarket) numberCards(number titleNumber, body string, parts []string, widened bool) []*pokemonCard {
	p := m.pokemon
	found := p.named(number.number, body, widened)
	if len(found) == 0 && !number.fraction {
		found = p.inNamedSet(p.namedWithoutPrefix(number.number, body, widened), body)
	}
	found = slices.DeleteFunc(found, func(candidate *pokemonCard) bool {
		return number.set != "" && candidate.set != number.set ||
			m.calledEx(candidate, parts) || !writesEx(candidate, apart(parts))
	})
	if number.total == "" {
		return found
	}
	return slices.DeleteFunc(found, func(candidate *pokemonCard) bool {
		total := numberKey(candidate.card.SetTotal)
		if total == "" && candidate.setSize != 0 {
			total = strconv.Itoa(candidate.setSize)
		}
		return total != numberKey(number.total)
	})
}

// final refuses a serial copy (a serial number, or "Serialized") that did
// not match, keeping its slab: the catalog sells none.
func (m *PokemonMarket) final(verdict Verdict, reading *titleReading) Verdict {
	if reading.serial && verdict.Status != Matched {
		return refusal(verdict, ReasonVariant)
	}
	return verdict
}
