package slabtitle

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/mtgban/go-mtgban/matcher"
)

// The Magic catalog (MTGJSON's AllPrintings) holds one entry per printing,
// and old sets print no collector number: a title names its card by name
// and set, the number agreeing where one is given. One name sits in sets
// that look alike (Alpha, Beta, Unlimited, the Collectors' Editions) and,
// in a modern set, in many printings told apart by their treatment
// (borderless, showcase, surge foil, serialized). TCGplayer sells a
// printing's foil and nonfoil under one product, and its etched or
// alternative foil under a product of its own. So the set the title names
// and its treatment words pick the product, the foil word the printing, and
// every word of the title must be the product's, its set's, its
// treatment's, its finish's or a harmless description. A title's silence is
// no word for the plain copy: where another printing of the name in the set
// is sold in the title's printing, only a word or a number that names one
// printing apart settles which it is.

const (
	// A set a title names came out within this many years of the title's.
	magicYearsApart = 1
	// methodNameSet is the method of a Magic match: the card's name and set,
	// the number agreeing where the title or the house gives one.
	methodNameSet = "name_set"
	// languageMixed is the language of a product whose entries are in more
	// than one: no title names it.
	languageMixed = "mixed"
	// finishFoilName is TCGplayer's name for every foil printing of Magic,
	// etched and alternative foils included.
	finishFoilName = "Foil"
	// tailMark stands between a title's body and the words after its grade;
	// nameMark stands where the card's name was taken out of it.
	tailMark = "^"
	nameMark = "~"
	// The identifiers a card carries its etched foil's and its alternative
	// foil's TCGplayer products under.
	idTCGplayerEtchedProduct      = "tcgplayerEtchedProductId"
	idTCGplayerAlternativeProduct = "tcgplayerAlternativeFoilProductId"
)

// magicWords is data/magic_words.json.
type magicWords struct {
	// GamePhrases are the game's names a title opens with ("Magic The
	// Gathering", "MTG"), taken off the front of its body.
	GamePhrases []string `json:"game_phrases"`
	// SetWords are words a title names a set by that its name does not
	// give, by set code ("Alpha" for Limited Edition Alpha).
	SetWords map[string][]string `json:"set_words"`
	// OptionalLeadingWords are words a set's name may open with that a title
	// leaves out ("The" of "The Dark").
	OptionalLeadingWords []string `json:"optional_leading_words"`
	// OpenEndedSetTypes are the set types whose cards come out over years
	// (Secret Lair, promos): a title's year must only not be before the set.
	OpenEndedSetTypes []string `json:"open_ended_set_types"`
	// NumbersPrintedFrom is the date from which cards print their collector
	// number: a house's stated number for an earlier set follows a numbering
	// of its own and is not compared.
	NumbersPrintedFrom string `json:"numbers_printed_from"`
	// StarredNumber is the pattern of a number with a star ("97★"), which
	// the title's "#" parse drops: the star is part of the number.
	StarredNumber string `json:"starred_number"`
	// Treatments are the houses' words for the catalog's treatment tags.
	Treatments []struct {
		// Phrases are the words a title names the treatment by.
		Phrases []string `json:"phrases"`
		// Tags are the catalog's tags for it: a product the phrase names
		// carries one of them, and the phrase accounts for each it carries.
		Tags []string `json:"tags"`
		// Printing is the TCGplayer printing the treatment is sold in,
		// "" where it says none ("Surge Foil" is a foil).
		Printing string `json:"printing"`
	} `json:"treatments"`
	// PlainTags are catalog tags that make no printing another product: a
	// title never names them (a legendary frame, a booster fun mark).
	PlainTags []string `json:"plain_tags"`
	// NeverImplied are tags a title must name whatever else it says: a
	// serial-numbered copy is never the one a title is silent about.
	NeverImplied []string `json:"never_implied"`
	// BorderTags map a border colour to the tag it gives a product.
	BorderTags map[string]string `json:"border_tags"`
	// OversizedTag is the tag an oversized card carries.
	OversizedTag string `json:"oversized_tag"`
	// LanguageVariantTag is the tag a product of its own in another
	// language than English carries (the Japanese Mystical Archive): only a
	// word for the variant or its number names it, never the language alone.
	LanguageVariantTag string `json:"language_variant_tag"`
	// Rarities map a rarity word to the catalog's rarities it fits.
	Rarities map[string][]string `json:"rarities"`
	// LabelRarities and LabelColors are the letters a grading label prints
	// right after an old card's name ("Frozen Shade C K": common, black),
	// mapped to the rarities and the colour or colourless type they stand
	// for.
	LabelRarities map[string][]string   `json:"label_rarities"`
	LabelColors   map[string]labelColor `json:"label_colors"`
	// TypeWords map a description to the card type it fits ("Dual Land").
	TypeWords map[string]string `json:"type_words"`
	// ArtDescriptions are a grader's words for which art of a basic land a
	// slab holds ("Blue Sky"); the catalog does not carry them. They are
	// read on a card of BasicSupertype only.
	ArtDescriptions []string `json:"art_descriptions"`
	BasicSupertype  string   `json:"basic_supertype"`
	// PromoWords describe a card of a promotional set.
	PromoWords []string `json:"promo_words"`
	// Languages map a language word to the language the catalog states.
	Languages map[string]string `json:"languages"`
	// Printings map a finish word to the TCGplayer printing it names.
	Printings map[string]string `json:"printings"`
	// HarmlessWords describe any card and make it no other product.
	HarmlessWords []string `json:"harmless_words"`
	// NotThePlainCard are words for a copy the catalog never sells as a
	// product of its own: a signature, an artist proof, an error.
	NotThePlainCard []string `json:"not_the_plain_card"`
	// SerialPatterns are regular expressions for a serial number ("/500",
	// "(#090/100)"), which a title is read as saying SerialWord for.
	SerialPatterns []string `json:"serial_patterns"`
	SerialWord     string   `json:"serial_word"`
	// GradeWords are grade words the houses write for Magic slabs beside the
	// shared ones (data/grade_words.json), with the grades each fits: CGC's
	// "EX/NM" 6, Goldin's "MT 9". They are read for Magic titles only.
	GradeWords map[string][]float64 `json:"grade_words"`
}

// labelColor is what a label's colour letter stands for: a colour, or a
// colourless card of a type ("A", a colourless artifact).
type labelColor struct {
	Color string `json:"color"`
	Type  string `json:"type"`
}

// magicRejects is data/magic_rejects.json, read as onePieceRejects is.
type magicRejects struct {
	// Phrases are words for a product that is no single card of the game:
	// sealed product, a lot, a painting, a print, another game.
	Phrases []string `json:"phrases"`
	// Patterns are regular expressions, read without regard to case, for a
	// lot of several cards or an item with dimensions.
	Patterns []string `json:"patterns"`
	// NotCardNumbersAfter are words after which a "#" number is no card's.
	NotCardNumbersAfter []string `json:"not_card_numbers_after"`
}

// magicTreatment is one treatment phrase, spelled by words.
type magicTreatment struct {
	// phrase is the house's words; tags the catalog tags it names, one of
	// which a product it names carries; printing the printing it implies.
	phrase   string
	tags     []string
	printing string
}

// magicProduct is one TCGplayer product of a set, indexed for title
// matching: the catalog entries sold under it (a double-faced card's two
// faces, a star-numbered foil twin) and what they say.
type magicProduct struct {
	// cards are the catalog entries sold under the product, and finishUUIDs
	// the uuid each finish of each resolves to, as the backend stores it.
	cards       []*matcher.Card
	finishUUIDs []map[string]string
	// set is the set's code, setYear the year it came out; openEnded is
	// whether its cards come out over years, promoSet whether it is a set
	// of promotional cards, and unprinted whether its cards print no
	// collector number.
	set       string
	setYear   int
	openEnded bool
	promoSet  bool
	unprinted bool
	// product is the TCGplayer product, 0 for a printing TCGplayer does not
	// sell: such a product can be named but never matched.
	product int64
	// etched is whether the product is an etched foil sold apart from its
	// card's own product; splitFoil whether its card's foil is sold as a
	// product of its own (a surge foil), so it is sold foil too.
	etched    bool
	splitFoil bool
	// names are the card's names as words: its name, each face's and the
	// names printed in place of it.
	names []string
	// numbers are its collector numbers as printed, as numberOf spells them,
	// and plainNumbers the same without the marks and letters that name a
	// printing ("97" of "97★").
	numbers, plainNumbers []string
	// tags are its treatment tags, the plain ones aside.
	tags []string
	// language is the language of its entries, languageMixed for several;
	// ownLanguage is whether it is a product of its own in a language other
	// than English (no entry in another language shares it).
	language    string
	ownLanguage bool
}

// unitKey names a product while the index is built: its set, its product
// and whether it is the etched one; a printing with no product is keyed by
// its entry's uuid.
type unitKey struct {
	set, id string
	etched  bool
}

// Magic matches graded-card titles to the Magic: The Gathering catalog.
type Magic struct {
	// backend is the catalog, and the site's own resolution of a match.
	backend *matcher.Backend
	// byName indexes the products by each of their names; longestName is
	// the most words a name has.
	byName      map[string][]*magicProduct
	longestName int
	// bySet lists each set's products, by code; setWide the tags every
	// product of a set carries, by code.
	bySet   map[string][]*magicProduct
	setWide map[string]map[string]bool
	// starred reads a starred number (StarredNumber).
	starred *regexp.Regexp
	// setPhrases are the ways a title names each set, by code, longest
	// first; setTotals the sets by the totals a card can print beside its
	// number ("653/1067").
	setPhrases map[string][]string
	setTotals  map[int][]string
	// gamePhrases are the game's names, longest first; leading the words a
	// set's name may open with that a title leaves out.
	gamePhrases, leading []string
	// aliases rewrite a house's wording into the catalog's.
	aliases []alias
	// treatments are the treatment phrases, longest first; neverImplied the
	// tags a title must name.
	treatments   []magicTreatment
	neverImplied []string
	// borderTags, oversizedTag, variantTag and basic are the catalog's
	// words the index reads (BorderTags, OversizedTag, LanguageVariantTag,
	// BasicSupertype).
	borderTags               map[string]string
	oversizedTag, variantTag string
	basic                    string
	// rarities, labelRarities and labelColors map a word or a label's letter
	// to what it fits; typeWords map a description to a card type;
	// languages and printings map a word to a language and a printing, and
	// languageWords are the language words, sorted.
	rarities, labelRarities map[string][]string
	labelColors             map[string]labelColor
	typeWords               map[string]string
	languages, printings    map[string]string
	languageWords           []string
	// arts are the grader's art descriptions of a basic land; promoWords
	// describe a promotional card; harmless describe any card; oddities name
	// a copy the catalog never sells; rejects name no single card.
	arts, promoWords, harmless, oddities, rejects []string
	// lots are the reject patterns, serials the serial number patterns, and
	// serialWord the word a serial number is read as.
	lots, serials []*regexp.Regexp
	serialWord    string
	// notNumbered are the words after which a "#" number is no card's.
	notNumbered []string
	// graderWords are the card and set names that hold a grader's name, as
	// patterns.
	graderWords []*regexp.Regexp
	// grades are the grade words a title's tail is read without.
	grades gradeWords
}

// NewMagic indexes the backend's cards by name, those TCGplayer does not
// sell included, one product per set, product id and etched foil, and
// loads the aliases, reject phrases and word lists.
func NewMagic(b *matcher.Backend) (*Magic, error) {
	m := &Magic{
		backend:       b,
		byName:        map[string][]*magicProduct{},
		bySet:         map[string][]*magicProduct{},
		setWide:       map[string]map[string]bool{},
		setPhrases:    map[string][]string{},
		setTotals:     map[int][]string{},
		rarities:      map[string][]string{},
		labelRarities: map[string][]string{},
		labelColors:   map[string]labelColor{},
		typeWords:     map[string]string{},
		languages:     map[string]string{},
		printings:     map[string]string{},
	}
	err := readData("data/magic_aliases.json", &m.aliases)
	if err != nil {
		return nil, err
	}
	for i := range m.aliases {
		m.aliases[i].From, m.aliases[i].To = words(m.aliases[i].From), words(m.aliases[i].To)
	}
	var rejects magicRejects
	err = readData("data/magic_rejects.json", &rejects)
	if err != nil {
		return nil, err
	}
	m.rejects = phrases(rejects.Phrases)
	m.notNumbered = phrases(rejects.NotCardNumbersAfter)
	m.lots, err = compileAll("data/magic_rejects.json", rejects.Patterns)
	if err != nil {
		return nil, err
	}
	var vocabulary magicWords
	err = readData("data/magic_words.json", &vocabulary)
	if err != nil {
		return nil, err
	}
	m.serials, err = compileAll("data/magic_words.json", vocabulary.SerialPatterns)
	if err != nil {
		return nil, err
	}
	m.serialWord = words(vocabulary.SerialWord)
	m.starred, err = regexp.Compile(vocabulary.StarredNumber)
	if err != nil {
		return nil, fmt.Errorf("data/magic_words.json: %w", err)
	}
	m.grades, err = readGradeWords()
	if err != nil {
		return nil, err
	}
	for _, phrase := range slices.Sorted(maps.Keys(vocabulary.GradeWords)) {
		m.grades.beside = append(m.grades.beside, gradePhrase{words(phrase), vocabulary.GradeWords[phrase]})
	}
	slices.SortStableFunc(m.grades.beside, func(a, b gradePhrase) int { return len(b.phrase) - len(a.phrase) })
	m.loadWords(&vocabulary)

	plain := map[string]bool{}
	for _, tag := range vocabulary.PlainTags {
		plain[tag] = true
	}
	openEnded := map[string]bool{}
	for _, kind := range vocabulary.OpenEndedSetTypes {
		openEnded[kind] = true
	}
	units := map[unitKey]*magicProduct{}
	var order []unitKey
	languagesOf := map[int64]map[string]bool{}
	graderWords := map[string]bool{}
	for _, code := range b.GetAllSets() {
		set, err := b.GetSet(code)
		if err != nil {
			return nil, fmt.Errorf("set %s: %w", code, err)
		}
		m.addSet(set, phrases(vocabulary.SetWords[code]))
		for _, phrase := range m.setPhrases[code] {
			if holdsGrader(phrase) {
				graderWords[phrase] = true
			}
		}
		setYear := 0
		if len(set.ReleaseDate) >= 4 {
			setYear, _ = strconv.Atoi(set.ReleaseDate[:4])
		}
		unprinted := set.ReleaseDate != "" && set.ReleaseDate < vocabulary.NumbersPrintedFrom
		for i := range set.Cards {
			card := &set.Cards[i]
			for _, key := range productKeys(card) {
				unit, seen := units[key]
				if !seen {
					unit = &magicProduct{set: code, setYear: setYear, openEnded: openEnded[set.Type],
						promoSet: set.Type == setTypePromo, unprinted: unprinted, etched: key.etched}
					unit.product, _ = strconv.ParseInt(key.id, 10, 64)
					units[key] = unit
					order = append(order, key)
				}
				unit.cards = append(unit.cards, card)
				unit.finishUUIDs = append(unit.finishUUIDs, storedFinishes(b, card))
				if unit.product != 0 {
					if languagesOf[unit.product] == nil {
						languagesOf[unit.product] = map[string]bool{}
					}
					languagesOf[unit.product][card.Language] = true
				}
			}
			for _, name := range nameWordsOf(card) {
				if holdsGrader(name) {
					graderWords[name] = true
				}
			}
		}
	}
	for _, key := range order {
		unit := units[key]
		m.bySet[unit.set] = append(m.bySet[unit.set], unit)
		m.describe(unit, plain, languagesOf[unit.product])
		for _, name := range unit.names {
			m.byName[name] = append(m.byName[name], unit)
			m.longestName = max(m.longestName, len(strings.Fields(name)))
		}
	}
	for code, inSet := range m.bySet {
		m.setWide[code] = setWideTags(inSet)
	}
	m.graderWords = graderPatterns(graderWords)
	return m, nil
}

// loadWords reads the word lists of data/magic_words.json into the matcher.
func (m *Magic) loadWords(vocabulary *magicWords) {
	m.gamePhrases = phrases(vocabulary.GamePhrases)
	m.leading = phrases(vocabulary.OptionalLeadingWords)
	for _, treatment := range vocabulary.Treatments {
		for _, phrase := range treatment.Phrases {
			m.treatments = append(m.treatments, magicTreatment{words(phrase), treatment.Tags, treatment.Printing})
		}
	}
	slices.SortStableFunc(m.treatments, func(a, b magicTreatment) int { return len(b.phrase) - len(a.phrase) })
	m.neverImplied = vocabulary.NeverImplied
	m.borderTags = vocabulary.BorderTags
	m.oversizedTag, m.variantTag = vocabulary.OversizedTag, vocabulary.LanguageVariantTag
	m.basic = vocabulary.BasicSupertype
	for phrase, rarities := range vocabulary.Rarities {
		m.rarities[words(phrase)] = rarities
	}
	for letter, rarities := range vocabulary.LabelRarities {
		m.labelRarities[words(letter)] = rarities
	}
	for letter, color := range vocabulary.LabelColors {
		m.labelColors[words(letter)] = color
	}
	for phrase, kind := range vocabulary.TypeWords {
		m.typeWords[words(phrase)] = kind
	}
	for phrase, language := range vocabulary.Languages {
		m.languages[words(phrase)] = language
	}
	m.languageWords = slices.Sorted(maps.Keys(m.languages))
	for phrase, printing := range vocabulary.Printings {
		m.printings[words(phrase)] = printing
	}
	m.arts = phrases(vocabulary.ArtDescriptions)
	m.promoWords = phrases(vocabulary.PromoWords)
	m.harmless = phrases(vocabulary.HarmlessWords)
	m.oddities = phrases(vocabulary.NotThePlainCard)
}

// graderPatterns spells the names that hold a grader's name as patterns
// whose words may be written with any marks between.
func graderPatterns(names map[string]bool) []*regexp.Regexp {
	var out []*regexp.Regexp
	for _, phrase := range slices.Sorted(maps.Keys(names)) {
		var spelled []string
		for _, word := range strings.Fields(phrase) {
			if word == "and" {
				word = "(?:and|&)"
			}
			spelled = append(spelled, regexp.QuoteMeta(word))
		}
		out = append(out, regexp.MustCompile(`(?i)\b`+strings.Join(spelled, `\W+`)+`\b`))
	}
	return out
}

// productKeys answers the products a catalog entry is sold under: its
// card's product for a nonfoil or foil printing, and its etched product for
// an etched one. An entry sold only etched under its card's product id has
// that product as its etched one.
func productKeys(card *matcher.Card) []unitKey {
	plain := card.HasFinish(matcher.FinishNonfoil) || card.HasFinish(matcher.FinishFoil)
	product := card.Identifiers[idTCGplayerProduct]
	var keys []unitKey
	if plain {
		id := product
		if id == "" {
			id = card.UUID
		}
		keys = append(keys, unitKey{card.SetCode, id, false})
	}
	if card.HasFinish(matcher.FinishEtched) {
		id := card.Identifiers[idTCGplayerEtchedProduct]
		if id == "" && !plain {
			id = product
		}
		if id == "" {
			id = card.UUID + "_etched"
		}
		keys = append(keys, unitKey{card.SetCode, id, true})
	}
	return keys
}

// describe fills a product's names, numbers, tags and language from its
// entries. plain are the tags that make no other product, and languages the
// languages every entry sold under the product id is in.
func (m *Magic) describe(unit *magicProduct, plain map[string]bool, languages map[string]bool) {
	tags := map[string]bool{}
	for _, card := range unit.cards {
		for _, name := range nameWordsOf(card) {
			if !slices.Contains(unit.names, name) {
				unit.names = append(unit.names, name)
			}
		}
		if spelled := numberOf(card.Number); spelled != "" && !slices.Contains(unit.numbers, spelled) {
			unit.numbers = append(unit.numbers, spelled)
		}
		if spelled := numberOf(card.PlainNumber); spelled != "" && !slices.Contains(unit.plainNumbers, spelled) {
			unit.plainNumbers = append(unit.plainNumbers, spelled)
		}
		for _, tag := range slices.Concat(card.FrameEffects, card.PromoTypes) {
			tags[tag] = true
		}
		if tag := m.borderTags[card.BorderColor]; tag != "" {
			tags[tag] = true
		}
		if card.IsOversized {
			tags[m.oversizedTag] = true
		}
		alternative := card.Identifiers[idTCGplayerAlternativeProduct]
		if alternative != "" && alternative != card.Identifiers[idTCGplayerProduct] {
			unit.splitFoil = true
		}
		switch {
		case unit.language == "":
			unit.language = card.Language
		case unit.language != card.Language:
			unit.language = languageMixed
		}
	}
	// The etched finish is the product's, not the frame's: an entry sold
	// both plain and etched is etched only under its etched product.
	delete(tags, matcher.FinishEtched)
	if unit.etched {
		tags[matcher.FinishEtched] = true
	}
	unit.ownLanguage = unit.language != languageEnglish && unit.language != languageMixed &&
		len(languages) == 1 && languages[unit.language]
	if unit.ownLanguage {
		tags[m.variantTag] = true
	}
	for tag := range tags {
		if !plain[tag] {
			unit.tags = append(unit.tags, tag)
		}
	}
	slices.Sort(unit.tags)
}

// setWideTags answers the tags every product of a set carries: the set's
// own look, which a title naming the set need not name.
func setWideTags(inSet []*magicProduct) map[string]bool {
	out := map[string]bool{}
	for _, tag := range inSet[0].tags {
		out[tag] = !slices.ContainsFunc(inSet, func(unit *magicProduct) bool { return !slices.Contains(unit.tags, tag) })
	}
	maps.DeleteFunc(out, func(_ string, wide bool) bool { return !wide })
	return out
}

// nameWordsOf answers a catalog entry's names as words: its name ("Fire //
// Ice" is "fire ice"), each of its faces' and the names printed in place of
// it.
func nameWordsOf(card *matcher.Card) []string {
	var out []string
	names := append(strings.Split(card.Name, " // "), card.Name, card.FaceName, card.FlavorName, card.FaceFlavorName)
	for _, name := range names {
		if spelled := magicWordsOf(name); spelled != "" && !slices.Contains(out, spelled) {
			out = append(out, spelled)
		}
	}
	return out
}

// magicWordsOf spells s by words with its accents dropped: the catalog
// writes "Lim-Dûl", the houses "Lim-Dul".
func magicWordsOf(s string) string {
	var plain strings.Builder
	for _, r := range norm.NFD.String(s) {
		if !unicode.Is(unicode.Mn, r) {
			plain.WriteRune(r)
		}
	}
	return words(plain.String())
}

// numberOf spells a collector number for comparison: lower case, its
// padding zeros dropped ("0653" is "653").
func numberOf(number string) string {
	number = strings.ToLower(strings.TrimSpace(number))
	if number == "" {
		return ""
	}
	trimmed := strings.TrimLeft(number, "0")
	if trimmed == "" || !strings.ContainsAny(trimmed[:1], "0123456789abcdefghijklmnopqrstuvwxyz") {
		return "0" + trimmed
	}
	return trimmed
}

// collectorNumber answers a number a title or a house writes over its set's
// total ("653/1067") as the number alone.
func collectorNumber(number string) string {
	number, _, _ = strings.Cut(number, "/")
	return number
}

// addSet lists the ways a title names a set: its name, without the words
// it may open with (OptionalLeadingWords), and the set's words from the
// data (SetWords); and files the set under the totals its cards can print.
func (m *Magic) addSet(set *matcher.Set, setWords []string) {
	name := magicWordsOf(set.Name)
	named := []string{name}
	for _, word := range m.leading {
		if short, cut := strings.CutPrefix(name, word+" "); cut {
			named = append(named, short)
		}
	}
	named = append(named, setWords...)
	slices.SortStableFunc(named, func(a, b string) int { return len(b) - len(a) })
	m.setPhrases[set.Code] = slices.Compact(named)
	for _, total := range []int{set.BaseSetSize, len(set.Cards)} {
		if total > 1 && !slices.Contains(m.setTotals[total], set.Code) {
			m.setTotals[total] = append(m.setTotals[total], set.Code)
		}
	}
}

// magicNumber is the collector number a row is read by: its value, and
// whether the house states it beside the title.
type magicNumber struct {
	value  string
	stated bool
}

// Match finds the product and printing a row's title names. A title that
// names another language than English is refused for it, unless the
// catalog sells the card in that language as a product of its own; then the
// row keeps the reason that stopped it.
func (m *Magic) Match(row Row) Verdict {
	title, serial := m.unserialed(row.Title)
	whole := magicWordsOf(title)
	language := m.languageOf(whole)
	refuse := func(reason string) Verdict {
		if language != "" {
			reason = ReasonLanguage
		}
		return Verdict{Status: Rejected, Reason: reason}
	}
	if m.notACard(title, whole) {
		return refuse(ReasonNonSetProduct)
	}
	for _, phrase := range m.oddities {
		if hasPhrase(whole, phrase) {
			return refuse(ReasonVariant)
		}
	}
	parsed := Parse(m.joinGraderWords(title))
	verdict, reason := readSlab(row, parsed)
	if reason != "" {
		return refuse(reason)
	}
	if m.grades.alters(whole) {
		return refuse(ReasonVariant)
	}

	// The words after the grade are the title's as much as those before,
	// behind a mark: no phrase reaches across it, and no number after it is
	// the card's (a subgrade, a count).
	body := m.readBody(parsed.Body) + " " + tailMark + " " + m.readBody(m.grades.tailWords(parsed.Tail, parsed.Score, verdict.Grade))
	if serial {
		body += " " + m.serialWord
	}
	years := yearsOf(row.Year, title)
	titled, stated := collectorNumber(parsed.Number), collectorNumber(readNumber(row.Number))
	if starred := m.starredNumber(row.Title); starred != "" {
		titled = starred
	}
	if starred := m.starredNumber(row.Number); starred != "" {
		stated = starred
	}
	number := magicNumber{titled, false}
	switch {
	case titled == "" || (stated != "" && !m.namesACard(titled, body)):
		// The title carries no number, or one that names no card of its
		// name: the house's is the one read.
		number = magicNumber{stated, stated != ""}
	case stated != "" && !sameCardNumber(titled, stated):
		fromTitle := m.resolve(verdict, number, body, years, language)
		fromHouse := m.resolve(verdict, magicNumber{stated, true}, body, years, language)
		return m.inLanguage(disagreement(verdict, fromTitle, &fromTitle, fromHouse), language, body)
	}
	return m.inLanguage(m.resolve(verdict, number, body, years, language), language, body)
}

// namesACard reports whether a number names a card the body names.
func (m *Magic) namesACard(number, body string) bool {
	return slices.ContainsFunc(m.named(body), func(unit *magicProduct) bool { return unit.hasNumber(number) })
}

// inLanguage answers a verdict for a title that names another language than
// English: where the catalog holds no product of the card in that language
// the row is the language's refusal, else it keeps its own verdict.
func (m *Magic) inLanguage(verdict Verdict, language, body string) Verdict {
	if language == "" || verdict.Status == Matched {
		return verdict
	}
	held := slices.ContainsFunc(m.named(body), func(unit *magicProduct) bool {
		return unit.language == language && unit.ownLanguage
	})
	if held {
		return verdict
	}
	return Verdict{Status: Rejected, Reason: ReasonLanguage, Grader: verdict.Grader, Grade: verdict.Grade, GradeLabel: verdict.GradeLabel}
}

// notACard reports whether a title, as written and spelled by words, is for
// something other than one card: sealed product, a lot, a painting, a print,
// another game, or two cards numbered with "#". The words for a copy priced
// apart are read first, so a "Test Print" is no print.
func (m *Magic) notACard(title, whole string) bool {
	for _, phrase := range m.oddities {
		whole = withoutAll(whole, phrase)
	}
	for _, phrase := range m.rejects {
		if hasPhrase(whole, phrase) {
			return true
		}
	}
	spaced := reSpaces.ReplaceAllString(title, " ")
	for _, lot := range m.lots {
		if lot.MatchString(spaced) {
			return true
		}
	}
	numbers := map[string]bool{}
	for _, found := range reNumber.FindAllStringSubmatchIndex(title, -1) {
		number := strings.TrimRight(title[found[2]:found[3]], ".-_/")
		if !strings.ContainsAny(number, "0123456789") {
			continue
		}
		before := strings.Fields(words(title[:found[0]]))
		if len(before) > 0 && slices.Contains(m.notNumbered, before[len(before)-1]) {
			continue
		}
		numbers[numberOf(collectorNumber(number))] = true
	}
	return len(numbers) > 1
}

// languageOf answers the language other than English a title names, "" for
// none. A treatment phrase is read first: the "Japan" of "Japan Showcase"
// names a treatment, not a language.
func (m *Magic) languageOf(whole string) string {
	for _, treatment := range m.treatments {
		whole = withoutAll(whole, treatment.phrase)
	}
	for _, phrase := range m.languageWords {
		if m.languages[phrase] != languageEnglish && hasPhrase(whole, phrase) {
			return m.languages[phrase]
		}
	}
	return ""
}

// unserialed takes a serial number out of a title ("/500", "(#090/100)")
// and reports whether it carried one, as OnePiece.unserialed does. A number
// over the total of a set the title names ("#653/1067" of Commander
// Masters) is the card's collector number and stays, as "#653".
func (m *Magic) unserialed(title string) (string, bool) {
	graded := len(title)
	if graders := reGrader.FindAllStringIndex(m.joinGraderWords(title), -1); len(graders) > 0 {
		graded = graders[len(graders)-1][0]
	}
	whole := magicWordsOf(title)
	serial := false
	for _, pattern := range m.serials {
		for _, found := range slices.Backward(pattern.FindAllStringSubmatchIndex(title, -1)) {
			number, run := "", title[found[4]:found[5]]
			if found[2] >= 0 {
				number = title[found[2]:found[3]]
			}
			if !isSerial(number, run, found[0] >= graded) {
				continue
			}
			if number != "" && m.namesSetOfTotal(whole, run) {
				title = title[:found[0]] + " #" + number + " " + title[found[1]:]
				continue
			}
			serial = true
			title = title[:found[0]] + " " + title[found[1]:]
		}
	}
	return title, serial
}

// namesSetOfTotal reports whether a title, spelled by words, names a set
// whose cards print the total given beside their number.
func (m *Magic) namesSetOfTotal(whole, run string) bool {
	total, err := strconv.Atoi(run)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(m.setTotals[total], func(code string) bool {
		return slices.ContainsFunc(m.setPhrases[code], func(phrase string) bool { return hasPhrase(whole, phrase) })
	})
}

// joinGraderWords joins the words of the card and set names that hold a
// grader's name, so no grader is read out of them.
func (m *Magic) joinGraderWords(title string) string {
	for _, kind := range m.graderWords {
		title = kind.ReplaceAllStringFunc(title, func(found string) string {
			return strings.Join(strings.Fields(found), "-")
		})
	}
	return title
}

// readBody spells a title's body the way the gates read it: by words, its
// "#number" and the game's name before it taken out, and the aliases
// applied in their order.
func (m *Magic) readBody(raw string) string {
	body := magicWordsOf(reNumber.ReplaceAllString(raw, " "))
	for trimmed := true; trimmed; {
		trimmed = false
		for _, phrase := range m.gamePhrases {
			if rest, cut := strings.CutPrefix(body+" ", phrase+" "); cut {
				body, trimmed = strings.TrimSpace(rest), true
			}
		}
	}
	for _, rewrite := range m.aliases {
		if hasPhrase(body, rewrite.From) && !hasPhrase(body, rewrite.To) {
			body = strings.TrimSpace(strings.Replace(" "+body+" ", " "+rewrite.From+" ", " "+rewrite.To+" ", 1))
		}
	}
	return body
}

// named answers the products whose name the body spells.
func (m *Magic) named(body string) []*magicProduct {
	fields := strings.Fields(body)
	var out []*magicProduct
	for i := range fields {
		for j := i + 1; j <= len(fields) && j-i <= m.longestName; j++ {
			for _, unit := range m.byName[strings.Join(fields[i:j], " ")] {
				if !slices.Contains(out, unit) {
					out = append(out, unit)
				}
			}
		}
	}
	return out
}

// nameIn answers the longest of a product's names the body spells, "" for
// none.
func (unit *magicProduct) nameIn(body string) string {
	found := ""
	for _, name := range unit.names {
		if hasPhrase(body, name) && len(name) > len(found) {
			found = name
		}
	}
	return found
}

// hasNumber reports whether a product carries a collector number, as
// printed or without the marks and letters that name a printing ("97" of
// "97★").
func (unit *magicProduct) hasNumber(number string) bool {
	spelled := numberOf(number)
	return slices.Contains(unit.numbers, spelled) || slices.Contains(unit.plainNumbers, spelled)
}

// namedByNumber reports whether a collector number names the product: as
// printed, or, for a product in English, without its marks ("205" names the
// English surge foil "205★"). A product of its own in another language is
// named only by its number as printed: "97" is not the Japanese "97★".
func (unit *magicProduct) namedByNumber(number string) bool {
	spelled := numberOf(number)
	return slices.Contains(unit.numbers, spelled) ||
		(unit.language == languageEnglish && slices.Contains(unit.plainNumbers, spelled))
}

// setNamed answers the phrase by which a text names a product's set, the
// longest it spells, "" when it names it by none.
func (m *Magic) setNamed(text string, unit *magicProduct) string {
	for _, phrase := range m.setPhrases[unit.set] {
		if hasPhrase(text, phrase) {
			return phrase
		}
	}
	return ""
}

// rest answers a title's body with the product's name marked (nameMark) and
// every phrase that names its set taken out.
func (m *Magic) rest(unit *magicProduct, body string) string {
	rest := body
	if name := unit.nameIn(body); name != "" {
		rest = strings.TrimSpace(strings.Replace(" "+body+" ", " "+name+" ", " "+nameMark+" ", 1))
	}
	for _, phrase := range m.setPhrases[unit.set] {
		rest = withoutAll(rest, phrase)
	}
	return rest
}

// inNamedSet keeps the products whose set the title names, the card's
// name aside, a set named inside another's name losing to it ("Final
// Fantasy" to "Final Fantasy Commander"), and a product whose name is
// inside another the body spells ("Island" in "Volcanic Island") losing to it.
func (m *Magic) inNamedSet(named []*magicProduct, body string) []*magicProduct {
	spelled := map[*magicProduct]string{}
	for _, unit := range named {
		if phrase := m.setNamed(without(body, unit.nameIn(body)), unit); phrase != "" {
			spelled[unit] = phrase
		}
	}
	var out []*magicProduct
	for _, unit := range named {
		phrase, found := spelled[unit]
		if !found {
			continue
		}
		lost := false
		for other, longer := range spelled {
			if other.set != unit.set && longer != phrase && hasPhrase(longer, phrase) {
				lost = true
			}
		}
		// A name inside a longer name the body spells is that name's, whether
		// or not the title names the longer one's set: "Darksteel Juggernaut"
		// is no Juggernaut of the set Darksteel.
		for _, other := range named {
			if name, otherName := unit.nameIn(body), other.nameIn(body); name != otherName && hasPhrase(otherName, name) {
				lost = true
			}
		}
		if !lost {
			out = append(out, unit)
		}
	}
	return out
}

// ofYear reports whether a product's set fits the years a row is dated to:
// within magicYearsApart of them, or, for a set whose cards come out over
// years, not before it.
func (unit *magicProduct) ofYear(years yearSpan) bool {
	if unit.setYear == 0 || years.from == 0 {
		return true
	}
	if unit.openEnded {
		return years.to >= unit.setYear-magicYearsApart
	}
	return years.near(unit.setYear, magicYearsApart)
}

// inLanguage reports whether a product is one a title naming the language
// given ("" for none) can name: an English product for a title naming
// none, a product of its own in the title's language otherwise.
func (unit *magicProduct) inLanguage(language string) bool {
	if language == "" {
		return unit.language == languageEnglish
	}
	return unit.language == language && unit.ownLanguage
}

// bareNumbers answers the words of a text, before the grade, that are a
// number written without a "#" ("Foil 241 Elvish Champion").
func bareNumbers(text string) []string {
	var out []string
	text, _, _ = strings.Cut(text, tailMark)
	for _, word := range strings.Fields(text) {
		if digitsOnly(word) {
			out = append(out, word)
		}
	}
	return out
}

// reading is what a title's words say of one product: the printing they
// name ("" for none), the product's tags they account for, and whether
// they name the product by one of its tags the set does not carry whole.
type reading struct {
	printing string
	covered  map[string]bool
	names    bool
}

// resolve finds the product and printing a number and a title's body name:
// the name, number, set, year, language and treatment, tag, leftover-words
// and printing gates, then the site's own resolution. language is the one
// the title names, "" for none.
func (m *Magic) resolve(verdict Verdict, number magicNumber, body string, years yearSpan, language string) Verdict {
	named := m.named(body)
	if number.value != "" {
		// A house's number for a set whose cards print none follows a
		// numbering of its own: name and set decide there.
		named = slices.DeleteFunc(named, func(unit *magicProduct) bool {
			return !unit.hasNumber(number.value) && !(number.stated && unit.unprinted)
		})
	}
	if len(named) == 0 {
		verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
		return verdict
	}
	inSet := m.inNamedSet(named, body)
	if len(inSet) == 0 {
		verdict.Status, verdict.Reason = Rejected, ReasonNoSetOverlap
		return verdict
	}
	verdict.Method, verdict.Score = methodNameSet, 1
	numbered := func(unit *magicProduct) bool { return number.value != "" && unit.namedByNumber(number.value) }
	byNumber := number.value != ""
	if number.value == "" {
		// A number written without a "#" is the card's, where one of the
		// products carries it; otherwise it is a word like any other.
		bare := slices.DeleteFunc(slices.Clone(inSet), func(unit *magicProduct) bool {
			return !slices.ContainsFunc(bareNumbers(m.rest(unit, body)), unit.hasNumber)
		})
		if len(bare) > 0 {
			inSet, byNumber = bare, true
			numbered = func(unit *magicProduct) bool {
				return slices.Contains(bare, unit) && slices.ContainsFunc(bareNumbers(m.rest(unit, body)), unit.namedByNumber)
			}
		}
	}
	ofYear := slices.DeleteFunc(slices.Clone(inSet), func(unit *magicProduct) bool { return !unit.ofYear(years) })
	if len(ofYear) == 0 {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonYear, magicProductsOf(inSet)
		return verdict
	}
	readings := map[*magicProduct]reading{}
	var fit []*magicProduct
	for _, unit := range ofYear {
		named := language
		if language == "" && unit.ownLanguage && m.starredNumber(number.value) != "" && slices.Contains(unit.numbers, numberOf(number.value)) {
			// A starred number is the language variant's own: it names it
			// without the language.
			named = unit.language
		}
		if read, ok := m.phrased(unit, m.rest(unit, body), named); ok {
			fit, readings[unit] = append(fit, unit), read
		}
	}
	var kept []*magicProduct
	namesSome := false
	for _, unit := range fit {
		// A number names the product where no other product of its set the
		// words fit carries it; a product with a tag the title must name and
		// does not (its etched foil, its serial-numbered copy) is none.
		pinned := numbered(unit) && !slices.ContainsFunc(fit, func(other *magicProduct) bool {
			return other != unit && other.set == unit.set && numbered(other) && !m.unsaid(other, readings[other])
		})
		namesSome = namesSome || readings[unit].names || pinned
		if m.tagsNamed(unit, readings[unit], pinned, byNumber) {
			kept = append(kept, unit)
		}
	}
	if !namesSome && number.value == "" {
		// The title names no treatment and no number: its silence names a
		// printing only where it is the only one of its name and set sold in
		// the title's printing (silentChoice).
		printing := ""
		if len(fit) > 0 {
			printing = readings[fit[0]].printing
		}
		kept = m.silentChoice(kept, printing)
	}
	if len(kept) == 0 {
		reason := ReasonVariant
		if !namesSome && len(fit) > 1 {
			// The title names nothing that tells the set's printings of the
			// name apart, and none is the one its silence may choose.
			reason = ReasonSeveralCards
		}
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, reason, magicProductsOf(ofYear)
		return verdict
	}
	// The card is the one every word of the title fits: a word already
	// read as a finish or a tag names no second card ("Foil" is a card).
	explained := slices.DeleteFunc(slices.Clone(kept), func(unit *magicProduct) bool {
		return len(m.unexplained(unit, m.rest(unit, body), number.value != "")) > 0
	})
	if len(explained) == 0 {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonUnexplained, magicProductsOf(kept)
		return verdict
	}
	sold := slices.DeleteFunc(slices.Clone(explained), func(unit *magicProduct) bool {
		return len(unit.printingsFor(readings[unit].printing)) == 0
	})
	if len(sold) == 0 {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonPrinting, magicProductsOf(explained)
		return verdict
	}
	if len(sold) > 1 {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonSeveralCards, magicProductsOf(sold)
		return verdict
	}
	chosen := sold[0]
	if chosen.product == 0 {
		// The title names a printing TCGplayer does not sell: there is no
		// product to file it under, and its siblings are other products.
		verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
		return verdict
	}
	return m.printed(verdict, chosen, readings[chosen].printing)
}

// phrased reads a title's words against a product: the product must be in
// the title's language, every treatment phrase the title carries must be one
// of its tags, and the printing words must agree. It answers what the words
// say of the product (reading), and false where they do not fit it. The
// text is the title's body with the card's name marked and its set taken
// out.
func (m *Magic) phrased(unit *magicProduct, rest, language string) (reading, bool) {
	read := reading{covered: map[string]bool{}}
	if !unit.inLanguage(language) {
		return read, false
	}
	var said []string
	for _, treatment := range m.treatments {
		if !hasPhrase(rest, treatment.phrase) {
			continue
		}
		rest = withoutAll(rest, treatment.phrase)
		if !slices.ContainsFunc(treatment.tags, func(tag string) bool { return slices.Contains(unit.tags, tag) }) {
			return read, false
		}
		for _, tag := range treatment.tags {
			read.covered[tag] = true
		}
		if treatment.printing != "" {
			said = append(said, treatment.printing)
		}
	}
	for _, tag := range unit.tags {
		if !read.covered[tag] && hasSlug(rest, tag) {
			read.covered[tag] = true
		}
	}
	for _, tag := range unit.tags {
		if read.covered[tag] && !m.setWide[unit.set][tag] && tag != m.variantTag {
			read.names = true
		}
	}
	if slices.ContainsFunc(unit.tags, func(tag string) bool { return read.covered[tag] && m.variantOwn(unit, tag) }) {
		// The variant's own words name it ("Silver Scroll" of the Japanese
		// Mystical Archive, "Godzilla" of the Japanese Mysterious Egg), as
		// "Alternate Art" does; a word its siblings in the set share
		// ("Etched" of Time Warp) does not.
		read.covered[m.variantTag] = true
	}
	if read.covered[m.variantTag] && !m.setWide[unit.set][m.variantTag] {
		read.names = true
	}
	for _, phrase := range sortedLongestFirst(m.printings) {
		if hasPhrase(rest, phrase) {
			said = append(said, m.printings[phrase])
			rest = withoutAll(rest, phrase)
		}
	}
	said = slices.Compact(slices.Sorted(slices.Values(said)))
	switch len(said) {
	case 0:
	case 1:
		read.printing = said[0]
	default:
		// "Foil" beside "Non-Foil": the title says both.
		return read, false
	}
	return read, true
}

// tagsNamed reports whether a product's tags are all accounted for, those
// never implied always by the words. Where no number is read (byNumber: a
// "#", stated or bare one), a tag the words leave unsaid, but for a language
// variant's, rules no product out: the houses leave "Borderless" and its
// like out of titles, so a printing the words fit stands beside the one
// that carries only the tags they name. Where a number
// is read, a tag is accounted for by the words, by the set carrying it
// whole, by the number naming the product (pinned), by the words naming a
// tag no other printing of its name in the set carries (uniquelyNamed), or by
// the product being the set's only printing of the name. A product of its own
// in another language must also be named by a word or the number.
func (m *Magic) tagsNamed(unit *magicProduct, read reading, pinned, byNumber bool) bool {
	for _, tag := range unit.tags {
		switch {
		case read.covered[tag]:
		case slices.Contains(m.neverImplied, tag):
			return false
		case !byNumber && tag != m.variantTag, m.setWide[unit.set][tag], pinned, m.uniquelyNamed(unit, read),
			len(m.siblings(unit)) == 1:
		default:
			return false
		}
	}
	variant := slices.Contains(unit.tags, m.variantTag) && !m.setWide[unit.set][m.variantTag]
	if variant {
		return read.names || pinned
	}
	return true
}

// printingsFor answers the printings of a product the printing a title's
// words name allows ("" for none), each with the uuid it resolves to: its
// etched foil for an etched product, else its nonfoil as Normal and its
// foil as Foil. A printing two entries of the product hold apart is left
// out: the title cannot tell which.
func (unit *magicProduct) printingsFor(printing string) map[string]string {
	out := map[string]string{}
	add := func(name, uuid string) {
		if printing != "" && printing != name {
			return
		}
		if known, seen := out[name]; seen && known != uuid {
			out[name] = ""
			return
		}
		out[name] = uuid
	}
	for i, card := range unit.cards {
		finishes := unit.finishUUIDs[i]
		switch {
		case unit.etched:
			if uuid := finishes[matcher.FinishEtched]; uuid != "" && card.HasFinish(matcher.FinishEtched) {
				add(finishFoilName, uuid)
			}
		default:
			if uuid := finishes[matcher.FinishNonfoil]; uuid != "" && card.HasFinish(matcher.FinishNonfoil) {
				add(finishNormal, uuid)
			}
			if uuid := finishes[matcher.FinishFoil]; uuid != "" && card.HasFinish(matcher.FinishFoil) {
				add(finishFoilName, uuid)
			}
		}
	}
	maps.DeleteFunc(out, func(_, uuid string) bool { return uuid == "" })
	return out
}

// unexplained answers the words of a title's body, without the card's name
// and set, that the product does not account for: its treatment phrases
// and the tags it spells, a printing word, its number written without a
// "#" (where the row carries no other), its rarity, its label's letters
// right after its name, its type, a basic land's art, its language, a
// promotional set's promo word and the harmless descriptions.
func (m *Magic) unexplained(unit *magicProduct, rest string, numbered bool) []string {
	for _, treatment := range m.treatments {
		rest = withoutAll(rest, treatment.phrase)
	}
	rest = unlabelled(rest, unit.tags)
	for _, phrase := range sortedLongestFirst(m.printings) {
		rest = withoutAll(rest, phrase)
	}
	if !numbered {
		for _, bare := range bareNumbers(rest) {
			if unit.hasNumber(bare) {
				rest = without(rest, bare)
			}
		}
	}
	for _, phrase := range longestKeys(m.rarities) {
		if unit.all(func(card *matcher.Card) bool { return slices.Contains(m.rarities[phrase], card.Rarity) }) {
			rest = withoutAll(rest, phrase)
		}
	}
	for _, phrase := range sortedLongestFirst(m.typeWords) {
		if unit.all(func(card *matcher.Card) bool { return slices.Contains(card.Types, m.typeWords[phrase]) }) {
			rest = withoutAll(rest, phrase)
		}
	}
	if unit.all(func(card *matcher.Card) bool { return slices.Contains(card.Supertypes, m.basic) }) {
		for _, phrase := range m.arts {
			rest = withoutAll(rest, phrase)
		}
	}
	for _, phrase := range sortedLongestFirst(m.languages) {
		if m.languages[phrase] == unit.language {
			rest = withoutAll(rest, phrase)
		}
	}
	if unit.promoSet || unit.all(func(card *matcher.Card) bool { return card.IsPromo }) {
		for _, phrase := range m.promoWords {
			rest = withoutAll(rest, phrase)
		}
	}
	for _, phrase := range m.harmless {
		rest = withoutAll(rest, phrase)
	}
	var left []string
	afterName := false
	for _, word := range strings.Fields(rest) {
		switch {
		case word == nameMark:
			afterName = true
			continue
		case afterName && m.labelLetter(unit, word):
			// A label prints its letters right after the card's name.
			continue
		}
		afterName = false
		if word != gap && word != tailMark {
			left = append(left, word)
		}
	}
	return left
}

// labelLetter reports whether a word is a grading label's letter that fits
// the product: its rarity's or its colour's ("C K" of a black common; "A"
// of a colourless artifact).
func (m *Magic) labelLetter(unit *magicProduct, word string) bool {
	if rarities, known := m.labelRarities[word]; known &&
		unit.all(func(card *matcher.Card) bool { return slices.Contains(rarities, card.Rarity) }) {
		return true
	}
	color, known := m.labelColors[word]
	if !known {
		return false
	}
	return unit.all(func(card *matcher.Card) bool {
		if color.Type != "" {
			return len(card.Colors) == 0 && slices.Contains(card.Types, color.Type)
		}
		return slices.Contains(card.Colors, color.Color)
	})
}

// all reports whether every entry of the product holds.
func (unit *magicProduct) all(holds func(*matcher.Card) bool) bool {
	return !slices.ContainsFunc(unit.cards, func(card *matcher.Card) bool { return !holds(card) })
}

// withoutAll takes every occurrence of a phrase out of a text.
func withoutAll(text, phrase string) string {
	for hasPhrase(text, phrase) {
		text = without(text, phrase)
	}
	return text
}

// printed answers the verdict for the product chosen: its one printing, or
// the one the title's words name, resolved through the site's own call. A
// title naming no printing of a product sold both foil and nonfoil, or of
// one whose foil is sold as a product of its own, is refused: the houses
// leave "Foil" out of some foils' titles (a Japanese 30th Anniversary promo,
// a bundle promo), so the word's absence says nothing.
func (m *Magic) printed(verdict Verdict, chosen *magicProduct, printing string) Verdict {
	options := chosen.printingsFor(printing)
	if len(options) != 1 || (printing == "" && chosen.splitFoil) {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonPrinting, []int64{chosen.product}
		return verdict
	}
	name := slices.Collect(maps.Keys(options))[0]
	want := options[name]
	// The site resolves a stored match with this very call; a printing it
	// cannot resolve, or resolves to another printing, must not be stored.
	cardID, err := m.backend.Match(&matcher.InputCard{
		ID:     strconv.FormatInt(chosen.product, 10),
		Finish: name,
		Foil:   name != finishNormal,
	})
	if err != nil || cardID == "" || cardID != want {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonPrinting, []int64{chosen.product}
		return verdict
	}
	verdict.Status = Matched
	verdict.ProductID, verdict.Printing, verdict.CardID = chosen.product, name, cardID
	return verdict
}

// magicProductsOf answers the distinct TCGplayer products given, sorted; a
// printing TCGplayer does not sell has none to list.
func magicProductsOf(units []*magicProduct) []int64 {
	var out []int64
	for _, unit := range units {
		if unit.product != 0 && !slices.Contains(out, unit.product) {
			out = append(out, unit.product)
		}
	}
	slices.Sort(out)
	return out
}

// storedFinishes answers the uuid each finish of a catalog entry resolves
// to, as the backend stores it on the entry's own uuid; none for an entry
// it does not store.
func storedFinishes(b *matcher.Backend, card *matcher.Card) map[string]string {
	stored, found := b.UUIDs[card.UUID]
	if !found {
		return nil
	}
	return stored.FoilUUIDs
}

// longestKeys answers a word map's phrases, longest first, the order
// settled.
func longestKeys[V any](list map[string]V) []string {
	out := slices.Sorted(maps.Keys(list))
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

// unsaid reports whether a product carries a tag a title must name
// (NeverImplied) that its words do not.
func (m *Magic) unsaid(unit *magicProduct, read reading) bool {
	return slices.ContainsFunc(unit.tags, func(tag string) bool {
		return slices.Contains(m.neverImplied, tag) && !read.covered[tag]
	})
}

// variantOwn reports whether a tag of a product of its own in another
// language is the variant's own: no product of its set and name that is not
// such a variant carries it.
func (m *Magic) variantOwn(unit *magicProduct, tag string) bool {
	return tag != m.variantTag && !slices.ContainsFunc(m.bySet[unit.set], func(other *magicProduct) bool {
		return len(other.names) > 0 && other.names[0] == unit.names[0] && !slices.Contains(other.tags, m.variantTag) && slices.Contains(other.tags, tag)
	})
}

// starredNumber answers a starred number a text carries ("#97★" of a title,
// "97★" stated), digits and star, "" for none.
func (m *Magic) starredNumber(text string) string {
	found := m.starred.FindStringSubmatch(text)
	if found == nil {
		return ""
	}
	return found[1] + found[2]
}

// siblings answers the products of a product's set and name.
func (m *Magic) siblings(unit *magicProduct) []*magicProduct {
	return slices.DeleteFunc(slices.Clone(m.bySet[unit.set]), func(other *magicProduct) bool {
		return len(other.names) == 0 || other.names[0] != unit.names[0]
	})
}

// uniquelyNamed reports whether the words name a tag of the product that no
// other printing of its name in the set carries, in any language: the title
// then names that product, and its other tags come with it.
func (m *Magic) uniquelyNamed(unit *magicProduct, read reading) bool {
	siblings := m.siblings(unit)
	return slices.ContainsFunc(unit.tags, func(tag string) bool {
		return read.covered[tag] && !slices.ContainsFunc(siblings, func(other *magicProduct) bool {
			return other != unit && slices.Contains(other.tags, tag)
		})
	})
}

// silentChoice narrows the products a title that names no treatment and no
// number keeps to those that are the only printing of their name and set,
// in any language, sold in the printing the title's words name, a printing
// with a tag never implied (an etched or serial-numbered copy) aside. Silence
// is no word for the plain copy: the houses leave "Borderless" out of a
// borderless copy's title, so a base printing beside another is no choice.
// They do name the etched and serial-numbered copies (every stored slab
// title of one does), so silence takes the plain foil beside such a copy in
// every set type, Secret Lair included.
func (m *Magic) silentChoice(kept []*magicProduct, printing string) []*magicProduct {
	return slices.DeleteFunc(slices.Clone(kept), func(unit *magicProduct) bool {
		return slices.ContainsFunc(m.siblings(unit), func(other *magicProduct) bool {
			return other != unit && len(other.printingsFor(printing)) > 0 &&
				!slices.ContainsFunc(other.tags, func(tag string) bool { return slices.Contains(m.neverImplied, tag) })
		})
	})
}
