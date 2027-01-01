package slabtitle

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/mtgban/go-mtgban/matcher"
	magicrules "github.com/mtgban/go-mtgban/matcher/magic"
)

// A Magic title names its card by name and set (old sets print no number),
// the number agreeing where one is given. TCGplayer sells a printing's foil
// and nonfoil as one product and its etched or other foil apart, so the set
// and treatment words pick the product and the foil word its printing.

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
	// LabelRarities and LabelColors map the letters a label prints after an
	// old card's name ("Frozen Shade C K": common, black) to rarities, colours.
	LabelRarities map[string][]string   `json:"label_rarities"`
	LabelColors   map[string]labelColor `json:"label_colors"`
	// TypeWords map a description to the card type it fits ("Dual Land").
	TypeWords map[string]string `json:"type_words"`
	// ArtDescriptions are a grader's words for which art of a basic land a
	// slab holds ("Blue Sky"); the catalog does not carry them. They are
	// read on a card of BasicSupertype only.
	ArtDescriptions []string `json:"art_descriptions"`
	BasicSupertype  string   `json:"basic_supertype"`
	// PromoWords describe a card of a promotional set, or one carrying a
	// promo type of PromoTags (a bundle's card).
	PromoWords []string `json:"promo_words"`
	PromoTags  []string `json:"promo_tags"`
	// DropPrinting is the printing a title must state for the name of the
	// Secret Lair drop the catalog files a card under to count as said: the
	// drops' cards are sold foil and nonfoil. A title stating no finish that
	// FinishOnLabel reads as the regular card says the name too.
	DropPrinting string `json:"drop_printing"`
	// DropProducts are the words the name of a drop's sealed product opens
	// with, the drop's own name after them ("Secret Lair Drop Creepshow
	// Foil"), DropPartner what may stand between ("Secret Lair x"), and
	// DropFinishes the finishes it may end with. A bundle of drops opens with
	// none of them, so it names no drop.
	DropProducts []string `json:"drop_products"`
	DropPartner  string   `json:"drop_partner"`
	DropFinishes []string `json:"drop_finishes"`
	// DropAliases map a wording of the products' names to the one the drop, and
	// so its titles, may have ("40000" to "40,000"). Each names the drop too.
	DropAliases []alias `json:"drop_aliases"`
	// Languages map a language word to the language the catalog states.
	Languages map[string]string `json:"languages"`
	// Printings map a finish word to the TCGplayer printing it names.
	Printings map[string]string `json:"printings"`
	// HarmlessWords describe any card and make it no other product.
	HarmlessWords []string `json:"harmless_words"`
	// NotThePlainCard are words for a copy a title cannot name the product
	// of: a signature, an artist proof or an error, which the catalog never
	// sells apart, and a World Championship deck's gold-bordered copy, which
	// it sells under the deck's set but a title names by year and player.
	NotThePlainCard []string `json:"not_the_plain_card"`
	// SerialPatterns are regular expressions for a serial number ("/500",
	// "(#090/100)"), which a title is read as saying SerialWord for.
	SerialPatterns []string `json:"serial_patterns"`
	SerialWord     string   `json:"serial_word"`
	// SerialTags are the tags of a serial-numbered product.
	SerialTags []string `json:"serial_tags"`
	// GradeWords are grade words the houses write for Magic slabs beside the
	// shared ones (data/grade_words.json), with the grades each fits: CGC's
	// "EX/NM" 6, Goldin's "MT 9". They are read for Magic titles only.
	GradeWords map[string][]float64 `json:"grade_words"`
	// FinishOnLabel is where a title stating no finish names the regular
	// card (finishOnLabel); nil for nowhere.
	FinishOnLabel *finishOnLabel `json:"finish_on_label"`
}

// finishOnLabel is where a numbered card's title stating no finish names the
// regular card: the graders whose labels were read naming a foil's finish and
// no finish on a silent title's slab, as a slab is read (upper case), the
// houses whose titles those were, as the rows name them (lower case), and the
// words that state a finish or treatment wherever they stand ("Galaxy",
// "Surge"), read or not. SPECIFICATIONS.md says what was measured.
type finishOnLabel struct {
	Graders     []string `json:"graders"`
	Sources     []string `json:"sources"`
	FinishWords []string `json:"finish_words"`
}

// labelColor is what a label's colour letter stands for: a colour, or a
// colourless card of a type ("A", a colourless artifact).
type labelColor struct {
	Color string `json:"color"`
	Type  string `json:"type"`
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
	// set is the set's code and setYear its year; openEnded, promoSet and
	// unprinted say its cards come out over years, are promotional, or print
	// no collector number.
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
	// drops are the names of the Secret Lair drops its entries are sold in,
	// as words, each also cut in two at every word (dropParts).
	drops []string
	// language is the language of its entries, languageMixed for several;
	// ownLanguage is whether it is a product of its own in a language other
	// than English (no entry in another language shares it).
	language    string
	ownLanguage bool
	// siblings are the products of its set and name, itself among them, one
	// slice shared by the group; a product with no names has none.
	siblings []*magicProduct
}

// productID answers the product its entries are sold under (sold).
func (unit *magicProduct) productID() int64 { return unit.product }

// setCode answers the code of the set the product is of (ofSet).
func (unit *magicProduct) setCode() string { return unit.set }

// unitKey names a product while the index is built: its set, its product
// and whether it is the etched one; a printing with no product is keyed by
// its entry's uuid.
type unitKey struct {
	set, id string
	etched  bool
}

// Magic matches graded-card titles to the Magic: The Gathering catalog.
type Magic struct {
	// titleDefaults holds the rejects, lots, oddities, serial patterns and
	// grade words the run reads.
	titleDefaults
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
	setPhrases setWords
	setTotals  map[int][]string
	// gamePhrases are the game's names, longest first; leading the words a
	// set's name may open with that a title leaves out.
	gamePhrases, leading []string
	// aliases rewrite a house's wording into the catalog's.
	aliases []alias
	// treatments are the treatment phrases, longest first; neverImplied the
	// tags a title must name, and serialTags a serial-numbered product's.
	treatments               []magicTreatment
	neverImplied, serialTags []string
	// borderTags, oversizedTag, variantTag and basic are the catalog's
	// words the index reads (BorderTags, OversizedTag, LanguageVariantTag,
	// BasicSupertype).
	borderTags               map[string]string
	oversizedTag, variantTag string
	basic                    string
	// The word maps read a word (or a label's letter) as a rarity, colour,
	// card type, language or printing; languageWords are sorted, and the
	// phrase lists are their maps' keys, longest first.
	rarities, labelRarities          map[string][]string
	labelColors                      map[string]labelColor
	typeWords                        map[string]string
	languages, printings             map[string]string
	languageWords                    []string
	rarityPhrases, typePhrases       []string
	languagePhrases, printingPhrases []string
	// arts are the grader's art descriptions of a basic land; promoWords
	// describe a promotional card, or one with a promo type of promoTags;
	// harmless describe any card.
	arts, promoWords, harmless []string
	promoTags                  []string
	// dropPrinting is the printing a title states for a drop name to be said.
	dropPrinting string
	// dropNames are the whole names of each drop, as words, by the uuid of
	// the sealed product selling it (dropNamings).
	dropNames map[string][]string
	// magicHouseOnly is what only the house reading reads.
	magicHouseOnly
	// rejectNames are the card and set names, spelled by words, whose reject,
	// oddity or language word is the name's own (namesHoldingRejects).
	rejectNames []string
}

// magicHouseOnly is what only the house reading of a Magic title reads. The
// marketplace reads through a copy whose magicHouseOnly is the zero value
// (withoutHouseReading), so a field added here is cleared with the rest.
type magicHouseOnly struct {
	// labelGraders, labelSources and finishWords are FinishOnLabel's: a
	// house's silent title on a grader's label (regularOnLabel).
	labelGraders, labelSources, finishWords []string
}

// withoutHouseReading answers a copy of the matcher holding nothing only the
// house reading reads (magicHouseOnly the zero value), sharing the catalog's
// index and every other word: the marketplace's (NewMagicMarket).
func (m *Magic) withoutHouseReading() *Magic {
	plain := *m
	plain.magicHouseOnly = magicHouseOnly{}
	return &plain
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
		setPhrases:    setWords{},
		setTotals:     map[int][]string{},
		rarities:      map[string][]string{},
		labelRarities: map[string][]string{},
		labelColors:   map[string]labelColor{},
		typeWords:     map[string]string{},
		languages:     map[string]string{},
		printings:     map[string]string{},
		dropNames:     map[string][]string{},
	}
	m.cardKey = keyedBy(func(number string) string { return numberOf(collectorNumber(number)) })
	var aliasFile magicAliases
	err := readData("data/magic_aliases.json", &aliasFile)
	if err != nil {
		return nil, err
	}
	m.aliases, err = resolveMagicAliases(aliasFile)
	if err != nil {
		return nil, err
	}
	var vocabulary magicWords
	err = readData("data/magic_words.json", &vocabulary)
	if err != nil {
		return nil, err
	}
	err = checkTags(&vocabulary)
	if err != nil {
		return nil, err
	}
	err = checkFinishOnLabel(&vocabulary)
	if err != nil {
		return nil, err
	}
	err = m.loadGates(matcher.GameMagic, vocabulary.SerialPatterns, phrases)
	if err != nil {
		return nil, err
	}
	m.serialWord, m.serialTags = words(vocabulary.SerialWord), vocabulary.SerialTags
	m.starred, err = regexp.Compile(vocabulary.StarredNumber)
	if err != nil {
		return nil, fmt.Errorf("data/magic_words.json: %w", err)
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
	graderWords, cardNames, setNames := map[string]bool{}, map[string]bool{}, map[string]bool{}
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
			setNames[phrase] = true
		}
		for _, sealed := range set.SealedProduct {
			named := vocabulary.dropNamings(sealed.Name)
			if len(named) > 0 {
				m.dropNames[sealed.UUID] = named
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
			for _, name := range m.nameWordsOf(card) {
				if holdsGrader(name) {
					graderWords[name] = true
				}
				cardNames[name] = true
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
		shareSiblings(inSet)
	}
	m.graderWords = graderPatterns(graderWords)
	m.rejectNames = m.namesHoldingRejects(cardNames, setNames)
	return m, nil
}

// magicAliases is data/magic_aliases.json: the editions of matcher/magic's
// EditionTable a title writes, then the house's own aliases.
type magicAliases struct {
	EditionTable []string `json:"edition_table"`
	Aliases      []alias  `json:"aliases"`
}

// resolveMagicAliases answers the file's aliases spelled by words, each
// EditionTable edition rewritten to the set the table names; an edition it
// lacks is an error.
func resolveMagicAliases(file magicAliases) ([]alias, error) {
	var out []alias
	for _, edition := range file.EditionTable {
		set, found := magicrules.EditionTable[edition]
		if !found {
			return nil, fmt.Errorf("data/magic_aliases.json: matcher/magic's EditionTable holds no %q", edition)
		}
		out = append(out, alias{From: words(edition), To: words(set)})
	}
	for _, rewrite := range file.Aliases {
		out = append(out, alias{From: words(rewrite.From), To: words(rewrite.To)})
	}
	return out, nil
}

// checkTags answers an error for a tag data/magic_words.json names that is
// no promo type or frame effect of matcher/magic, nor its own oversized or
// language variant tag.
func checkTags(vocabulary *magicWords) error {
	known := slices.Concat(magicrules.PromoTypes(), magicrules.FrameEffects(),
		[]string{vocabulary.OversizedTag, vocabulary.LanguageVariantTag})
	borders := slices.Collect(maps.Values(vocabulary.BorderTags))
	named := slices.Concat(vocabulary.PlainTags, vocabulary.NeverImplied, borders, vocabulary.PromoTags)
	for _, treatment := range vocabulary.Treatments {
		named = append(named, treatment.Tags...)
	}
	for _, tag := range named {
		if !slices.Contains(known, tag) {
			return fmt.Errorf("data/magic_words.json: %q is no promo type or frame effect of matcher/magic", tag)
		}
	}
	if !slices.Contains(slices.Collect(maps.Values(vocabulary.Printings)), vocabulary.DropPrinting) {
		return fmt.Errorf("data/magic_words.json: drop_printing %q is no printing of printings", vocabulary.DropPrinting)
	}
	return nil
}

// checkFinishOnLabel answers an error for a finish_on_label that names no
// grader or no house, a grader that is no grader the titles name or is not
// in the upper case a slab is read in, or a house not in the lower case the
// rows name it in: such a block could never apply.
func checkFinishOnLabel(vocabulary *magicWords) error {
	label := vocabulary.FinishOnLabel
	if label == nil {
		return nil
	}
	if len(label.Graders) == 0 {
		return errors.New("data/magic_words.json: finish_on_label names no grader")
	}
	if len(label.Sources) == 0 {
		return errors.New("data/magic_words.json: finish_on_label names no house")
	}
	for _, grader := range label.Graders {
		if !reIsGrader.MatchString(grader) || grader != strings.ToUpper(grader) {
			return fmt.Errorf("data/magic_words.json: finish_on_label names %q, no grader as a slab is read", grader)
		}
	}
	for _, source := range label.Sources {
		if source == "" || source != strings.ToLower(strings.TrimSpace(source)) {
			return fmt.Errorf("data/magic_words.json: finish_on_label names %q, no house as the rows name it", source)
		}
	}
	return nil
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
	m.rarityPhrases, m.typePhrases = longestKeys(m.rarities), longestKeys(m.typeWords)
	m.languagePhrases, m.printingPhrases = longestKeys(m.languages), longestKeys(m.printings)
	m.arts = phrases(vocabulary.ArtDescriptions)
	m.promoWords = phrases(vocabulary.PromoWords)
	m.promoTags, m.dropPrinting = vocabulary.PromoTags, vocabulary.DropPrinting
	if vocabulary.FinishOnLabel != nil {
		m.labelGraders, m.labelSources = vocabulary.FinishOnLabel.Graders, vocabulary.FinishOnLabel.Sources
		m.finishWords = phrases(vocabulary.FinishOnLabel.FinishWords)
	}
	m.harmless = phrases(vocabulary.HarmlessWords)
	m.oddities = phrases(vocabulary.NotThePlainCard)
}

// namesHoldingRejects answers the card names that hold a reject, oddity or
// language phrase and the set names that hold a reject or oddity phrase,
// longest first, a name that is the phrase alone ("Error") left out. A set's
// language word is its cards' language ("Legends Italian").
func (m *Magic) namesHoldingRejects(cardNames, setNames map[string]bool) []string {
	refusing := slices.Concat(m.rejects, m.oddities)
	list := slices.Concat(refusing, m.languageWords)
	held := slices.Concat(namesHolding(slices.Sorted(maps.Keys(cardNames)), list),
		namesHolding(slices.Sorted(maps.Keys(setNames)), refusing))
	held = slices.DeleteFunc(held, func(name string) bool { return slices.Contains(list, name) })
	slices.Sort(held)
	return longestFirst(slices.Compact(held))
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

// productKeys answers the products an entry is sold under: its card's for a
// nonfoil or foil printing, its etched product for an etched one (the card's
// own where it is sold only etched).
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
		for _, name := range m.nameWordsOf(card) {
			if !slices.Contains(unit.names, name) {
				unit.names = append(unit.names, name)
			}
		}
		number := numberOf(card.Number)
		if number != "" && !slices.Contains(unit.numbers, number) {
			unit.numbers = append(unit.numbers, number)
		}
		plainNumber := numberOf(card.PlainNumber)
		if plainNumber != "" && !slices.Contains(unit.plainNumbers, plainNumber) {
			unit.plainNumbers = append(unit.plainNumbers, plainNumber)
		}
		for _, tag := range slices.Concat(card.FrameEffects, card.PromoTypes) {
			tags[tag] = true
		}
		for _, sources := range card.SourceProducts {
			for _, source := range sources {
				for _, name := range m.dropNames[source] {
					unit.drops = append(unit.drops, dropParts(name)...)
				}
			}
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
	unit.drops = longestFirst(slices.Compact(slices.Sorted(slices.Values(unit.drops))))
}

// dropName answers the name of the Secret Lair drop a sealed product sells,
// as words, "" for a product that is no one drop: "Secret Lair Drop Secret
// Lair x Creepshow Foil" is "creepshow".
func (vocabulary *magicWords) dropName(product string) string {
	product = magicWordsOf(product)
	for _, opening := range phrases(vocabulary.DropProducts) {
		name, found := strings.CutPrefix(product, opening+" ")
		if !found {
			continue
		}
		name = strings.TrimPrefix(name, words(vocabulary.DropPartner)+" ")
		for _, finish := range phrases(vocabulary.DropFinishes) {
			plain, cut := strings.CutSuffix(name, " "+finish)
			if cut {
				return plain
			}
		}
		return name
	}
	return ""
}

// dropNamings answers the names of the drop a sealed product sells: its own
// (dropName), then that name in each other wording of DropAliases.
func (vocabulary *magicWords) dropNamings(product string) []string {
	name := vocabulary.dropName(product)
	if name == "" {
		return nil
	}
	out := []string{name}
	for _, rewrite := range vocabulary.DropAliases {
		for _, name := range out {
			worded := replacePhrase(name, words(rewrite.From), words(rewrite.To))
			if worded != name {
				out = append(out, worded)
			}
		}
	}
	return out
}

// dropParts answers a drop's name and what each of its words cuts it into
// from either end: a product's name does not mark where a franchise ends, so
// "stardew valley life in pelican town" is also "stardew valley" and "life
// in pelican town", and "stardew" and "town" as well.
func dropParts(name string) []string {
	out := []string{name}
	list := strings.Fields(name)
	for i := 1; i < len(list); i++ {
		out = append(out, strings.Join(list[:i], " "), strings.Join(list[i:], " "))
	}
	return out
}

// setWideTags answers the tags every product of a set carries: the set's
// own look, which a title naming the set need not name.
func setWideTags(inSet []*magicProduct) map[string]bool {
	out := map[string]bool{}
	for _, tag := range inSet[0].tags {
		out[tag] = !slices.ContainsFunc(inSet,
			func(unit *magicProduct) bool { return !slices.Contains(unit.tags, tag) })
	}
	maps.DeleteFunc(out, func(_ string, wide bool) bool { return !wide })
	return out
}

// nameWordsOf answers a catalog entry's names as words: its name ("Fire //
// Ice" is "fire ice"), each of its faces' and the names printed in place of
// it, each also without a word it opens with that a title leaves out ("The"
// of "The One Ring").
func (m *Magic) nameWordsOf(card *matcher.Card) []string {
	var out []string
	names := append(strings.Split(card.Name, " // "), card.Name, card.FaceName, card.FlavorName, card.FaceFlavorName)
	for _, name := range names {
		spelled := magicWordsOf(name)
		forms := []string{spelled}
		for _, word := range m.leading {
			short, cut := strings.CutPrefix(spelled, word+" ")
			if cut {
				forms = append(forms, short)
			}
		}
		for _, form := range forms {
			if form != "" && !slices.Contains(out, form) {
				out = append(out, form)
			}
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
		short, cut := strings.CutPrefix(name, word+" ")
		if cut {
			named = append(named, short)
		}
	}
	named = append(named, setWords...)
	m.setPhrases.add(set.Code, named)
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

// Match finds the product and printing a row's title names. A title naming a
// language other than English is refused for it, unless the catalog sells
// the card in it as a product of its own; then the row keeps its reason.
func (m *Magic) Match(row Row) Verdict {
	return run(m, row)
}

// screen reads a title's serial numbers out (readsSerial) and spells it by
// words (magicWordsOf); the refusals and the language read it without the
// names holding a reject word (rejectNames), which are the names' own.
func (m *Magic) screen(row Row) screening {
	title, serial := m.cutSerials(row.Title, m.readsSerial(magicWordsOf(row.Title)))
	whole := magicWordsOf(title)
	screened := withoutEach(whole, m.rejectNames)
	return screening{title: title, serial: serial, whole: whole, screened: screened, language: m.languageOf(screened)}
}

// refused reads the rejects with the words for a copy priced apart taken
// out, so a "Test Print" is no print, and the oddities after the lots.
func (m *Magic) refused(_ Row, s screening) string {
	unodd := s.screened
	unodd = withoutEach(unodd, m.oddities)
	if m.rejected(unodd) || m.inLot(s.title) || m.listsCards(s.title) {
		return ReasonNonSetProduct
	}
	if m.odd(s.screened) {
		return ReasonVariant
	}
	return ""
}

// readTitle spells the body and, behind a mark, the words after the grade:
// no phrase reaches across it, and no number after it is the card's (a
// subgrade, a count). A starred number is read in place of either number.
func (m *Magic) readTitle(reading *titleReading) {
	parsed := reading.parsed
	tail := m.grades.tailWords(parsed.Tail, parsed.Score, reading.slab.Grade)
	reading.body = m.readBody(parsed.Body) + " " + tailMark + " " + m.readBody(tail)
	if reading.serial {
		reading.body += " " + m.serialWord
	}
	reading.titled = cmp.Or(m.starredNumber(reading.row.Title), collectorNumber(parsed.Number))
	reading.stated = cmp.Or(m.starredNumber(reading.row.Number), collectorNumber(readNumber(reading.row.Number)))
}

// pickNumber reads the house's number where the title carries none, or one
// that names no card of its name.
func (m *Magic) pickNumber(reading *titleReading) numberPick {
	titled, stated := reading.titled, reading.stated
	switch {
	case titled == "" || (stated != "" && !m.namesACard(titled, reading.body)):
		return pickStated(reading)
	case stated != "" && !sameCardNumber(titled, stated):
		return disagreeing(titled, true)
	}
	return pickTitled(reading)
}

func (m *Magic) resolveNumber(number string, fromHouse bool, reading *titleReading) Verdict {
	return m.resolve(reading.slab, magicNumber{number, fromHouse}, reading.body, reading.years, reading.language,
		m.labelOf(reading))
}

// onLabel is what a title says of its slab's label: whether the slab's
// grader and the row's house are ones FinishOnLabel names, and the title's
// words (whole).
type onLabel struct {
	finish bool
	whole  string
}

// labelOf reads a title's label (onLabel).
func (m *Magic) labelOf(reading *titleReading) onLabel {
	finish := slices.Contains(m.labelGraders, reading.slab.Grader) && slices.Contains(m.labelSources, reading.row.Source)
	return onLabel{finish: finish, whole: reading.whole}
}

// regularOnLabel reports whether a title names the product's regular card by
// stating no finish (FinishOnLabel): its grader and house are named there,
// the row states a collector number, the title's or the house's, that names
// the product (a special foil is numbered apart from the regular card), its
// words name no printing (read) and hold no finish word outside the card's
// name, and the product, neither an etched nor an alternative foil's, sells
// a nonfoil printing.
func (m *Magic) regularOnLabel(unit *magicProduct, read reading, label onLabel, number magicNumber) bool {
	if !label.finish || number.value == "" || !unit.namedByNumber(number.value) {
		return false
	}
	if read.printing != "" || unit.etched || unit.splitFoil {
		return false
	}
	words := without(label.whole, unit.nameIn(label.whole))
	if slices.ContainsFunc(m.finishWords, func(phrase string) bool { return hasPhrase(words, phrase) }) {
		return false
	}
	return len(unit.printingsFor(finishNormal)) > 0
}

func (m *Magic) final(verdict Verdict, reading *titleReading) Verdict {
	return m.inLanguage(verdict, reading.language, reading.body)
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
	return refusal(verdict, ReasonLanguage)
}

// languageOf answers the language other than English a title names, "" for
// none. A treatment phrase is read first: the "Japan" of "Japan Showcase"
// names a treatment, not a language.
func (m *Magic) languageOf(whole string) string {
	for _, treatment := range m.treatments {
		whole = withoutAll(whole, treatment.phrase)
	}
	return languageAmong(whole, m.languageWords, m.languages)
}

// readsSerial reads a serial fraction over the total of a set the title
// (whole, spelled by words) names ("#653/1067" of Commander Masters) as the
// card's collector number, which stays as "#653".
func (m *Magic) readsSerial(whole string) serialVeto {
	return func(_, number, run string, serial bool) serialRead {
		switch {
		case !serial:
			return fractionStays
		case number != "" && m.namesSetOfTotal(whole, run):
			return numberStays
		}
		return serialCut
	}
}

// namesSetOfTotal reports whether a title, spelled by words, names a set
// whose cards print the total given beside their number.
func (m *Magic) namesSetOfTotal(whole, run string) bool {
	total, err := strconv.Atoi(run)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(m.setTotals[total], func(code string) bool {
		return m.setPhrases.named(whole, code) != ""
	})
}

// readBody spells a title's body the way the gates read it: by words, its
// "#number" and the game's name before it taken out, and the aliases
// applied in their order.
func (m *Magic) readBody(raw string) string {
	body := magicWordsOf(reNumber.ReplaceAllString(raw, " "))
	for trimmed := true; trimmed; {
		trimmed = false
		for _, phrase := range m.gamePhrases {
			rest, cut := strings.CutPrefix(body+" ", phrase+" ")
			if cut {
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

// namedByNumber reports whether a number names the product: as printed, or
// for an English one without its marks ("205" names "205★"); "97" is not the
// Japanese "97★".
func (unit *magicProduct) namedByNumber(number string) bool {
	spelled := numberOf(number)
	return slices.Contains(unit.numbers, spelled) ||
		(unit.language == languageEnglish && slices.Contains(unit.plainNumbers, spelled))
}

// rest answers a title's body with the product's name marked (nameMark) and
// every phrase that names its set taken out.
func (m *Magic) rest(unit *magicProduct, body string) string {
	rest := body
	name := unit.nameIn(body)
	if name != "" {
		rest = strings.TrimSpace(strings.Replace(" "+body+" ", " "+name+" ", " "+nameMark+" ", 1))
	}
	rest = withoutEach(rest, m.setPhrases[unit.set])
	return rest
}

// inNamedSet keeps the products whose set the title names beside the name; a
// set inside another's name ("Final Fantasy") and a name inside another the
// body spells ("Island" in "Volcanic Island") lose to the longer.
func (m *Magic) inNamedSet(named []*magicProduct, body string) []*magicProduct {
	spelled := map[*magicProduct]string{}
	for _, unit := range named {
		phrase := m.setPhrases.named(without(body, unit.nameIn(body)), unit.set)
		if phrase != "" {
			spelled[unit] = phrase
		}
	}
	var out []*magicProduct
	for _, unit := range named {
		_, found := spelled[unit]
		if !found {
			continue
		}
		lost := insideOther(spelled, unit)
		// A name inside a longer name the body spells is that name's, whether
		// or not the title names the longer one's set: "Darksteel Juggernaut"
		// is no Juggernaut of the set Darksteel.
		for _, other := range named {
			name, otherName := unit.nameIn(body), other.nameIn(body)
			if name != otherName && hasPhrase(otherName, name) {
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

// resolve finds the product and printing a number and body name through the
// name, number, set, year, language, tag, leftover-words and printing gates;
// language is the title's, "" for none, and label what it says of its label.
func (m *Magic) resolve(verdict Verdict, number magicNumber, body string, years yearSpan, language string,
	label onLabel) Verdict {
	named := m.named(body)
	if number.value != "" {
		// A house's number for a set whose cards print none follows a
		// numbering of its own: name and set decide there.
		named = slices.DeleteFunc(named, func(unit *magicProduct) bool {
			return !unit.hasNumber(number.value) && !(number.stated && unit.unprinted)
		})
	}
	if len(named) == 0 {
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	inSet := m.inNamedSet(named, body)
	if len(inSet) == 0 {
		return answer(verdict, Rejected, ReasonNoSetOverlap)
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
				return slices.Contains(bare, unit) &&
					slices.ContainsFunc(bareNumbers(m.rest(unit, body)), unit.namedByNumber)
			}
		}
	}
	ofYear := slices.DeleteFunc(slices.Clone(inSet), func(unit *magicProduct) bool { return !unit.ofYear(years) })
	if len(ofYear) == 0 {
		return ambiguous(verdict, ReasonYear, productsOf(inSet))
	}
	readings := map[*magicProduct]reading{}
	var fit []*magicProduct
	for _, unit := range ofYear {
		named := language
		if language == "" && unit.ownLanguage && m.starredNumber(number.value) != "" &&
			slices.Contains(unit.numbers, numberOf(number.value)) {
			// A starred number is the language variant's own: it names it
			// without the language.
			named = unit.language
		}
		read, ok := m.phrased(unit, m.rest(unit, body), named)
		if ok {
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
		return ambiguous(verdict, reason, productsOf(ofYear))
	}
	// The card is the one every word of the title fits: a word already
	// read as a finish or a tag names no second card ("Foil" is a card).
	explained := slices.DeleteFunc(slices.Clone(kept), func(unit *magicProduct) bool {
		dropSaid := readings[unit].printing == m.dropPrinting
		return len(m.unexplained(unit, m.rest(unit, body), number.value != "", dropSaid)) > 0
	})
	if len(explained) == 0 && len(kept) == 1 && m.regularOnLabel(kept[0], readings[kept[0]], label, number) &&
		len(m.unexplained(kept[0], m.rest(kept[0], body), true, true)) == 0 {
		// Silence explains a drop's name only on the one product left: it
		// chooses between none.
		explained = kept
	}
	if len(explained) == 0 {
		return ambiguous(verdict, ReasonUnexplained, productsOf(kept))
	}
	sold := slices.DeleteFunc(slices.Clone(explained), func(unit *magicProduct) bool {
		return len(unit.printingsFor(readings[unit].printing)) == 0
	})
	if len(sold) == 0 {
		return ambiguous(verdict, ReasonPrinting, productsOf(explained))
	}
	if len(sold) > 1 {
		return ambiguous(verdict, ReasonSeveralCards, productsOf(sold))
	}
	chosen := sold[0]
	if chosen.product == 0 {
		// The title names a printing TCGplayer does not sell: there is no
		// product to file it under, and its siblings are other products.
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	if slices.ContainsFunc(chosen.tags, func(tag string) bool { return slices.Contains(m.serialTags, tag) }) {
		// A serial-numbered copy is priced by its serial, which the catalog
		// does not state.
		return ambiguous(verdict, ReasonVariant, []int64{chosen.product})
	}
	printing := readings[chosen].printing
	if m.regularOnLabel(chosen, readings[chosen], label, number) {
		printing = finishNormal
	}
	return m.printed(verdict, chosen, printing)
}

// phrased reads rest (the body, name marked, set out) against a product and
// answers what it says, false unless the language, every treatment phrase
// and the printing words fit it.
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
		// The variant's own words name it ("Silver Scroll", "Godzilla"), as
		// "Alternate Art" does; a word its siblings in the set share ("Etched"
		// of Time Warp) does not.
		read.covered[m.variantTag] = true
	}
	if read.covered[m.variantTag] && !m.setWide[unit.set][m.variantTag] {
		read.names = true
	}
	for _, phrase := range m.printingPhrases {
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

// tagsNamed reports whether a product's tags are accounted for, NeverImplied
// always by words. With no number (byNumber) an unsaid tag rules nothing out;
// with one, words, the set, pinned, uniquelyNamed or a lone printing account.
func (m *Magic) tagsNamed(unit *magicProduct, read reading, pinned, byNumber bool) bool {
	for _, tag := range unit.tags {
		switch {
		case read.covered[tag]:
		case slices.Contains(m.neverImplied, tag):
			return false
		case !byNumber && tag != m.variantTag, m.setWide[unit.set][tag], pinned, m.uniquelyNamed(unit, read),
			len(unit.siblings) == 1:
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

// printingsFor answers the printings the words allow ("" for any), each with
// its uuid (etched, or Normal and Foil); one two entries hold apart is left
// out, as the title cannot tell which.
func (unit *magicProduct) printingsFor(printing string) map[string]string {
	out := map[string]string{}
	add := func(name, uuid string) {
		if printing != "" && printing != name {
			return
		}
		known, seen := out[name]
		if seen && known != uuid {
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

// unexplained answers the words of rest the product leaves: not its tags, a
// printing word, its bare number (numbered aside), rarity, label letters,
// type, a basic's art, language, promo word, its drop's name where the title
// says it (dropSaid: beside DropPrinting, or as the regular card on a label
// that prints the finish) or the harmless words.
func (m *Magic) unexplained(unit *magicProduct, rest string, numbered, dropSaid bool) []string {
	for _, treatment := range m.treatments {
		rest = withoutAll(rest, treatment.phrase)
	}
	if dropSaid {
		rest = withoutEach(rest, unit.drops)
	}
	rest = unlabelled(rest, unit.tags)
	rest = withoutEach(rest, m.printingPhrases)
	if !numbered {
		for _, bare := range bareNumbers(rest) {
			if unit.hasNumber(bare) {
				rest = without(rest, bare)
			}
		}
	}
	for _, phrase := range m.rarityPhrases {
		if unit.all(func(card *matcher.Card) bool { return slices.Contains(m.rarities[phrase], card.Rarity) }) {
			rest = withoutAll(rest, phrase)
		}
	}
	for _, phrase := range m.typePhrases {
		if unit.all(func(card *matcher.Card) bool { return slices.Contains(card.Types, m.typeWords[phrase]) }) {
			rest = withoutAll(rest, phrase)
		}
	}
	if unit.all(func(card *matcher.Card) bool { return slices.Contains(card.Supertypes, m.basic) }) {
		rest = withoutEach(rest, m.arts)
	}
	rest = withoutWordsOf(rest, m.languagePhrases, m.languages, unit.language)
	promoTagged := func(card *matcher.Card) bool {
		return slices.ContainsFunc(card.PromoTypes, func(tag string) bool { return slices.Contains(m.promoTags, tag) })
	}
	if unit.promoSet || unit.all(func(card *matcher.Card) bool { return card.IsPromo || promoTagged(card) }) {
		rest = withoutEach(rest, m.promoWords)
	}
	rest = withoutEach(rest, m.harmless)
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
	rarities, known := m.labelRarities[word]
	if known && unit.all(func(card *matcher.Card) bool { return slices.Contains(rarities, card.Rarity) }) {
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

// printed answers the chosen product in its one printing or the one the words
// name; silence on a product sold foil and nonfoil is refused, as the houses
// leave "Foil" out of some foils' titles, unless its label names the regular
// card (regularOnLabel), which resolve passes as the printing named.
func (m *Magic) printed(verdict Verdict, chosen *magicProduct, printing string) Verdict {
	options := chosen.printingsFor(printing)
	if len(options) != 1 || (printing == "" && chosen.splitFoil) {
		return ambiguous(verdict, ReasonPrinting, []int64{chosen.product})
	}
	name := slices.Collect(maps.Keys(options))[0]
	return settle(m.backend, verdict, chosen.product, name, options[name])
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
		return len(other.names) > 0 && other.names[0] == unit.names[0] && !slices.Contains(other.tags, m.variantTag) &&
			slices.Contains(other.tags, tag)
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

// shareSiblings gives the products of one set (inSet) that share a name one
// siblings slice, in the set's order.
func shareSiblings(inSet []*magicProduct) {
	byName := map[string][]*magicProduct{}
	for _, unit := range inSet {
		if len(unit.names) > 0 {
			byName[unit.names[0]] = append(byName[unit.names[0]], unit)
		}
	}
	for _, unit := range inSet {
		if len(unit.names) > 0 {
			unit.siblings = byName[unit.names[0]]
		}
	}
}

// uniquelyNamed reports whether the words name a tag of the product that no
// other printing of its name in the set carries, in any language: the title
// then names that product, and its other tags come with it.
func (m *Magic) uniquelyNamed(unit *magicProduct, read reading) bool {
	return slices.ContainsFunc(unit.tags, func(tag string) bool {
		return read.covered[tag] && !slices.ContainsFunc(unit.siblings, func(other *magicProduct) bool {
			return other != unit && slices.Contains(other.tags, tag)
		})
	})
}

// silentChoice keeps, for a title naming no treatment or number, the lone
// printing of its name and set in the printing named, etched and serial copies
// aside: houses leave "Borderless" out but always name those two.
func (m *Magic) silentChoice(kept []*magicProduct, printing string) []*magicProduct {
	return slices.DeleteFunc(slices.Clone(kept), func(unit *magicProduct) bool {
		return slices.ContainsFunc(unit.siblings, func(other *magicProduct) bool {
			return other != unit && len(other.printingsFor(printing)) > 0 &&
				!slices.ContainsFunc(other.tags, func(tag string) bool { return slices.Contains(m.neverImplied, tag) })
		})
	})
}
