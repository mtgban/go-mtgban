package slabtitle

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// The Gundam Card Game catalog sells one card number as several products:
// the set's own card, its alternate arts (told apart by the rarity alone:
// "Rare" beside "R+", "Legend Rare" beside "LR+" and "LR++"), the Edition
// Beta print, a copy in a later set ("SP", "Link Rare") and promos handed
// out under labels ("Store Tournament Winner Pack 01", "Newtype Challenge
// 2025 Mission 2"). The number finds the card; the set the title names, its
// rarity, its alternate-art words and the label it spells pick the product,
// and every word of the title must be the product's, its set's, its label's
// or a harmless description.

const (
	// A set a title names came out within this many years of the title's.
	gundamYearsApart = 1
	// The word a "+" is spelled as: "LR++" is "lr plus plus".
	gundamPlus = "plus"
)

var (
	// A catalog number: the set code it opens with and the card's digits
	// ("GD01-024", "ST10-006", "EXR-010", "R-002").
	reGundamNumber = regexp.MustCompile(`^([A-Za-z]+[0-9]*)-([0-9]+)$`)
	// The pilot a unit's name opens with, possessive and all: "McGillis' "
	// of "McGillis' Schwalbe Graze", "Char's " of "Char's Zaku II".
	reGundamOwner = regexp.MustCompile(`^[A-Za-z][A-Za-z .-]*?(?:'s|s')\s+`)
	// A set code a title can write as a word: letters and digits ("GD01").
	reGundamSetCode = regexp.MustCompile(`^[A-Z]+[0-9]+$`)
	// A year a catalog label carries ("Newtype Challenge 2025 Mission 2").
	reGundamYear = regexp.MustCompile(`^(?:19|20)[0-9]{2}$`)
	// A mission written without its space ("Mission1" of "Newtype Challenge
	// 2025 Mission1"), which reads as "Mission 1".
	reGundamMission = regexp.MustCompile(`^(mission)([0-9]+)$`)
	// A roman numeral, which numbers a card's name ("Tallgeese III").
	reGundamRoman = regexp.MustCompile(`^[ivxl]+$`)
)

// gundamWords is data/gundam_words.json.
type gundamWords struct {
	// GameOpenings are the words a title opens its body with to name the
	// game ("Gundam Card Game"), taken off its start only: the game's name
	// is also a card's ("Gundam").
	GameOpenings []string `json:"game_openings"`
	// SetWords are words a title names a set by that its name does not
	// give, by set code ("Beta" of Edition Beta).
	SetWords map[string][]string `json:"set_words"`
	// PromoWords name the sets that hand their cards out (the catalog's
	// promotional sets): a promo's title says "Promo" where a set card's
	// names its set.
	PromoWords []string `json:"promo_words"`
	// OptionalVariantWords are words of a catalog label a title may leave
	// out ("Store" of "Store Tournament Winner Pack 01").
	OptionalVariantWords []string `json:"optional_variant_words"`
	// WinnerWords are the houses' words for a promotion's prize copy, by the
	// catalog's promo type ("Winner Prize" of a Newtype Challenge card); they
	// explain a word only on the product soleWinner reads.
	WinnerWords  map[string][]string `json:"winner_words"`
	WinnerRarity string              `json:"winner_rarity"`
	// WinnerLabels are, by promo type, the words of its label a title
	// naming the prize copy soleWinner reads with a winner word must spell
	// ("Newtype Challenge"): its other words but a year (the mission) it may
	// leave out. Every product of the type has them in its label.
	WinnerLabels map[string]string `json:"winner_labels"`
	// GamePhrases name the game wherever they stand in a title ("Gundam
	// Card Game"): never a card's name.
	GamePhrases []string `json:"game_phrases"`
	// AltArtWords are the houses' words for an alternate art, which the
	// catalog sells under a rarity of AltArtRarities.
	AltArtWords []string `json:"alt_art_words"`
	// AltArtRarities are the catalog's rarities of an alternate art.
	AltArtRarities []string `json:"alt_art_rarities"`
	// Rarities maps a house's rarity word, its "+" spelled "plus", to the
	// catalog's rarity: it explains a title's word only on a card of that
	// rarity.
	Rarities map[string]string `json:"rarities"`
	// Languages maps a language word to the language it names.
	Languages map[string]string `json:"languages"`
	// Printings maps a finish word to the TCGplayer printing it names.
	Printings map[string]string `json:"printings"`
	// HarmlessWords describe any card and make it no other product.
	HarmlessWords []string `json:"harmless_words"`
	// NotThePlainCard are words for a copy the catalog never sells as a
	// product of its own: a signature, an error, an oversized card.
	NotThePlainCard []string `json:"not_the_plain_card"`
	// SerialPatterns are regular expressions for a serial number, which a
	// title is read as saying SerialWord for.
	SerialPatterns []string `json:"serial_patterns"`
	SerialWord     string   `json:"serial_word"`
	// SerialTags are the promo types of a serial-numbered product.
	SerialTags []string `json:"serial_tags"`
	// LanguagePatterns are regular expressions for text of another
	// language, by the language: any CJK character is no English title.
	LanguagePatterns map[string]string `json:"language_patterns"`
	// WeakNameWords are words of a card's name that alone do not name it:
	// the game's own name ("Gundam").
	WeakNameWords []string `json:"weak_name_words"`
	// SubjectTypes are the card types whose names are what a generic card's
	// art may depict (units and pilots).
	SubjectTypes []string `json:"subject_types"`
	// GenericNames are the card names a promo's title may follow with the
	// subject its art depicts ("Resource Duo Maxwell"), read only where its
	// number holds one product.
	GenericNames []string `json:"generic_names"`
	// SubjectVariantWords are colour, finish and form words never a generic
	// card's subject alone, though a unit's name may be made of them ("Red
	// Gundam", "Gundam NT-1 Full Armor").
	SubjectVariantWords []string `json:"subject_variant_words"`
	// KnownSubjects are, by card number, the units and pilots a generic
	// card's art depicts where the catalog does not say and the houses'
	// titles agree on it: another subject refuses. Each entry's "evidence"
	// in the file says where the fact came from; nothing reads it.
	KnownSubjects []struct {
		Number   string   `json:"number"`
		Subjects []string `json:"subjects"`
	} `json:"known_subjects"`
	// PlacementWords say which copy of a promotion a card is ("Winner",
	// "Participant"); a title's word of them is never its art's subject.
	PlacementWords []string `json:"placement_words"`
	// DoublePlusUnwritten is where a title's rarity does not tell a card's
	// "+" copy from its "++" one (doublePlusUnwritten); nil for nowhere.
	DoublePlusUnwritten *doublePlusUnwritten `json:"double_plus_unwritten"`
}

// doublePlusUnwritten names the houses that never write "++" in a title, as
// the rows name them (lower case), and maps the rarity such a title is read
// as ("LR+") to the card's other copy it may be ("LR++"): where the card has
// that copy too, the title names neither. SPECIFICATIONS.md says what was
// measured.
type doublePlusUnwritten struct {
	Sources  []string          `json:"sources"`
	Rarities map[string]string `json:"rarities"`
}

// checkDoublePlusUnwritten answers an error for a block that names no house
// or no rarity, a house the rows do not name as written (houses), or a rarity
// the catalog (its rarities, as matcher.RarityName spells them) does not hold:
// such a block could never apply. A nil block is none.
func checkDoublePlusUnwritten(block *doublePlusUnwritten, catalog []string) error {
	if block == nil {
		return nil
	}
	if len(block.Sources) == 0 {
		return errors.New("data/gundam_words.json: double_plus_unwritten names no house")
	}
	if len(block.Rarities) == 0 {
		return errors.New("data/gundam_words.json: double_plus_unwritten names no rarity")
	}
	for _, source := range block.Sources {
		if !slices.Contains(houses, source) {
			return fmt.Errorf("data/gundam_words.json: double_plus_unwritten names %q, no house as the rows name it",
				source)
		}
	}
	for _, read := range slices.Sorted(maps.Keys(block.Rarities)) {
		for _, rarity := range []string{read, block.Rarities[read]} {
			if !slices.Contains(catalog, matcher.RarityName(rarity)) {
				return fmt.Errorf("data/gundam_words.json: double_plus_unwritten names %q, no rarity of the catalog",
					rarity)
			}
		}
	}
	return nil
}

// gundamCard is one catalog product, indexed for title matching.
type gundamCard struct {
	card *matcher.Card
	// name is the card's name, spelled as titles are (Gundam.spell).
	name string
	// set is the set's code, and setYear the year it came out.
	set     string
	setYear int
	// promoSet is whether the set hands its cards out rather than sells
	// them in packs.
	promoSet bool
	// product is the TCGplayer product, 0 for a printing TCGplayer does not
	// sell: such a product can be named but never matched.
	product int64
	// prefix is the set code the card's number opens with, spelled ("gd01"
	// of "GD01-024"), and key the number's key (numberKey).
	prefix, key string
	// variant are the words of the catalog's label for the product, spelled,
	// without the set names it carries; variantSets are the codes of those
	// sets ("GD03" of "GD03 Release Event"). Both empty for no label.
	variant     []string
	variantSets []string
	// tagged is whether the product carries a label or a promo type: such a
	// product is never the plain card a title naming none means.
	tagged bool
}

// productID answers the TCGplayer product the card is sold under (sold).
func (c *gundamCard) productID() int64 { return c.product }

// Gundam matches graded-card titles to the Gundam Card Game catalog. Its
// refusals keep the slab read, and it refuses a title naming another
// language once the slab is read.
type Gundam struct {
	// titleDefaults holds the rejects, lots, oddities, serial patterns and
	// grade words the run reads.
	titleDefaults
	// backend is the catalog, and the site's own resolution of a match.
	backend *matcher.Backend
	// problems are the winner labels the catalog does not bear out, each not
	// read (CatalogProblems).
	problems []string
	// byKey indexes the cards by their number's key ("gd01-24", see
	// numberKey), byDigits by their own digits ("24").
	byKey, byDigits map[string][]*gundamCard
	// prefixes are the set codes the catalog's numbers open with, spelled,
	// longest first.
	prefixes []string
	// setPhrases are the ways a title names each set, by code, longest
	// first; setYears are the years the sets came out, by code spelled
	// ("gd01"): the set a card number opens with.
	setPhrases setWords
	setYears   map[string]int
	// openings, promoWords and altArt are the data's phrases, spelled,
	// longest first.
	openings, promoWords, altArt []string
	// optional are the label words a title may leave out.
	optional map[string]bool
	// winnerWords are the houses' words for a promotion's prize copy, by
	// promo type, and winnerRarity the rarity its product must have.
	winnerWords  map[string][]string
	winnerRarity string
	// winnerLabels are the WinnerLabels' words, spelled, by promo type.
	winnerLabels map[string][]string
	// gamePhrases name the game wherever they stand, spelled.
	gamePhrases []string
	// subjects are the names of the game's units and pilots, spelled, and
	// those of a pilot's unit also without the pilot: what a generic card's
	// art may depict.
	subjects []string
	// byName indexes the cards by their name, spelled, and names are its
	// names, sorted.
	byName map[string][]*gundamCard
	names  []string
	// altArtRarities are the catalog rarities of an alternate art.
	altArtRarities map[string]bool
	// rarities, languages and printings map a house's word, spelled, to the
	// catalog's rarity, the language and the TCGplayer printing.
	rarities, languages, printings map[string]string
	// rarityPhrases, languagePhrases and printingPhrases are their phrases,
	// longest first (longestKeys).
	rarityPhrases, languagePhrases, printingPhrases []string
	// harmless describe any card.
	harmless []string
	// rejectNames are the card names that hold a reject, oddity or language
	// phrase ("Master Asia"): taken out of a title before those are read.
	rejectNames []string
	// serialTags are the promo types of a serial-numbered product.
	serialTags []string
	// aliases rewrite a house's wording into the catalog's.
	aliases []alias
	// languagePatterns find text of another language, by the language.
	languagePatterns map[string]*regexp.Regexp
	// patternLanguages are languagePatterns' languages, sorted.
	patternLanguages []string
	// weakNames are the name words that alone name no card, and generic the
	// card names a title may follow with their art's subject, spelled.
	weakNames, generic map[string]bool
	// placement are the placement words, spelled.
	placement map[string]bool
	// subjectVariants are the SubjectVariantWords, spelled, longest first;
	// knownSubjects the KnownSubjects' names, spelled, by number key.
	subjectVariants []string
	knownSubjects   map[string][]string
	// plusSources are the houses that never write "++" (DoublePlusUnwritten),
	// and doublePlus maps the rarity their title is read as to the copy it may
	// be as well, both as matcher.RarityName spells them.
	plusSources []string
	doublePlus  map[string]string
}

// NewGundam indexes the backend's cards by number, those TCGplayer does not
// sell included, and loads the aliases, reject phrases and word lists. A
// rarity the data names that the catalog does not hold is an error.
func NewGundam(b *matcher.Backend) (*Gundam, error) {
	g := &Gundam{
		backend:          b,
		byKey:            map[string][]*gundamCard{},
		byDigits:         map[string][]*gundamCard{},
		setPhrases:       setWords{},
		setYears:         map[string]int{},
		optional:         map[string]bool{},
		winnerWords:      map[string][]string{},
		winnerLabels:     map[string][]string{},
		byName:           map[string][]*gundamCard{},
		altArtRarities:   map[string]bool{},
		rarities:         map[string]string{},
		languages:        map[string]string{},
		printings:        map[string]string{},
		weakNames:        map[string]bool{},
		generic:          map[string]bool{},
		placement:        map[string]bool{},
		knownSubjects:    map[string][]string{},
		languagePatterns: map[string]*regexp.Regexp{},
		doublePlus:       map[string]string{},
	}
	g.keepsSlab, g.refusesLanguage = true, true
	g.cardKey = keyedBy(func(number string) string {
		key, _ := g.numberKey(number)
		return key
	})
	err := readData("data/gundam_aliases.json", &g.aliases)
	if err != nil {
		return nil, err
	}
	for i := range g.aliases {
		g.aliases[i].From, g.aliases[i].To = gundamSpell(g.aliases[i].From), gundamSpell(g.aliases[i].To)
	}
	var rejects rejectsFile
	err = readData("data/gundam_rejects.json", &rejects)
	if err != nil {
		return nil, err
	}
	g.rejects = g.spellAll(rejects.Phrases)
	g.notNumbered = phrases(rejects.NotCardNumbersAfter)
	g.lots, err = compileAll("data/gundam_rejects.json", rejects.Patterns)
	if err != nil {
		return nil, err
	}
	var vocabulary gundamWords
	err = readData("data/gundam_words.json", &vocabulary)
	if err != nil {
		return nil, err
	}
	g.serials, err = compileAll("data/gundam_words.json", vocabulary.SerialPatterns)
	if err != nil {
		return nil, err
	}
	err = checkDoublePlusUnwritten(vocabulary.DoublePlusUnwritten, b.Rarities)
	if err != nil {
		return nil, err
	}
	if vocabulary.DoublePlusUnwritten != nil {
		g.plusSources = vocabulary.DoublePlusUnwritten.Sources
		for read, doubled := range vocabulary.DoublePlusUnwritten.Rarities {
			g.doublePlus[matcher.RarityName(read)] = matcher.RarityName(doubled)
		}
	}
	g.serialWord, g.serialTags = g.spell(vocabulary.SerialWord), vocabulary.SerialTags
	g.serialPhrases = []string{g.serialWord}
	g.grades, err = readGradeWords()
	if err != nil {
		return nil, err
	}
	g.openings = g.spellAll(vocabulary.GameOpenings)
	g.promoWords = g.spellAll(vocabulary.PromoWords)
	g.altArt = g.spellAll(vocabulary.AltArtWords)
	g.harmless = g.spellAll(vocabulary.HarmlessWords)
	g.oddities = g.spellAll(vocabulary.NotThePlainCard)
	for _, word := range vocabulary.OptionalVariantWords {
		g.optional[g.spell(word)] = true
	}
	for tag, list := range vocabulary.WinnerWords {
		g.winnerWords[tag] = g.spellAll(list)
	}
	g.winnerRarity = matcher.RarityName(vocabulary.WinnerRarity)
	if !slices.Contains(b.Rarities, g.winnerRarity) {
		return nil, fmt.Errorf("data/gundam_words.json: winner rarity %q is not the catalog's", vocabulary.WinnerRarity)
	}
	g.gamePhrases = g.spellAll(vocabulary.GamePhrases)
	for _, rarity := range vocabulary.AltArtRarities {
		name := matcher.RarityName(rarity)
		if !slices.Contains(b.Rarities, name) {
			return nil, fmt.Errorf("data/gundam_words.json: alternate-art rarity %q is not the catalog's", rarity)
		}
		g.altArtRarities[name] = true
	}
	for phrase, rarity := range vocabulary.Rarities {
		name := matcher.RarityName(rarity)
		if !slices.Contains(b.Rarities, name) {
			return nil, fmt.Errorf("data/gundam_words.json: rarity %q is not the catalog's", rarity)
		}
		g.rarities[g.spell(phrase)] = name
	}
	for phrase, language := range vocabulary.Languages {
		g.languages[g.spell(phrase)] = language
	}
	for phrase, printing := range vocabulary.Printings {
		g.printings[g.spell(phrase)] = printing
	}
	for language, pattern := range vocabulary.LanguagePatterns {
		g.languagePatterns[language], err = regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("data/gundam_words.json: %w", err)
		}
	}
	for _, word := range vocabulary.WeakNameWords {
		g.weakNames[g.spell(word)] = true
	}
	for _, name := range vocabulary.GenericNames {
		g.generic[g.spell(name)] = true
	}
	for _, word := range vocabulary.PlacementWords {
		g.placement[g.spell(word)] = true
	}
	g.subjectVariants = g.spellAll(vocabulary.SubjectVariantWords)

	for _, code := range b.GetAllSets() {
		set, err := b.GetSet(code)
		if err != nil {
			return nil, fmt.Errorf("set %s: %w", code, err)
		}
		g.addSet(set, g.spellAll(vocabulary.SetWords[code]))
	}
	names := map[string]bool{}
	for _, code := range b.GetAllSets() {
		set, err := b.GetSet(code)
		if err != nil {
			return nil, fmt.Errorf("set %s: %w", code, err)
		}
		for i := range set.Cards {
			g.addCard(&set.Cards[i], code, set)
			names[g.spell(set.Cards[i].Name)] = true
			if slices.ContainsFunc(set.Cards[i].Types,
				func(kind string) bool { return slices.Contains(vocabulary.SubjectTypes, kind) }) {
				g.subjects = append(g.subjects, g.spell(set.Cards[i].Name))
				owned := reGundamOwner.ReplaceAllString(set.Cards[i].Name, "")
				if owned != set.Cards[i].Name {
					// A pilot's unit is named without its pilot too:
					// "Schwalbe Graze" of "McGillis' Schwalbe Graze".
					g.subjects = append(g.subjects, g.spell(owned))
				}
			}
		}
	}
	g.addWeakWords()
	g.problems, err = g.readWinnerLabels(vocabulary.WinnerLabels)
	if err != nil {
		return nil, err
	}
	for _, known := range vocabulary.KnownSubjects {
		key, _ := g.numberKey(known.Number)
		if len(g.byKey[key]) == 0 {
			return nil, fmt.Errorf("data/gundam_words.json: known subjects of %s, which numbers no card", known.Number)
		}
		g.knownSubjects[key] = g.spellAll(known.Subjects)
	}
	g.rejectNames = namesHolding(slices.Sorted(maps.Keys(names)),
		slices.Concat(g.rejects, g.oddities, slices.Collect(maps.Keys(g.languages))))
	slices.SortStableFunc(g.prefixes, func(a, b string) int { return len(b) - len(a) })
	g.rarityPhrases, g.languagePhrases = longestKeys(g.rarities), longestKeys(g.languages)
	g.printingPhrases = longestKeys(g.printings)
	g.patternLanguages = slices.Sorted(maps.Keys(g.languagePatterns))
	g.names = slices.Sorted(maps.Keys(g.byName))
	return g, nil
}

// readWinnerLabels reads WinnerLabels, and answers an error for a promo type
// with no winner words. A promo type no product carries, or one whose product
// has a label without the words, is not read and answers a problem
// (CatalogProblems).
func (g *Gundam) readWinnerLabels(labels map[string]string) ([]string, error) {
	var problems []string
	for _, tag := range slices.Sorted(maps.Keys(labels)) {
		spelled := strings.Fields(g.spell(labels[tag]))
		if len(g.winnerWords[tag]) == 0 {
			return nil, fmt.Errorf("data/gundam_words.json: winner label of %q, which has no winner words", tag)
		}
		problem := g.winnerLabelProblem(tag, labels[tag], spelled)
		if problem != "" {
			problems = append(problems, "data/gundam_words.json: winner label of "+problem+": not read")
			continue
		}
		g.winnerLabels[tag] = spelled
	}
	return problems, nil
}

// winnerLabelProblem answers what in the catalog does not bear out a winner
// label: no product carrying its promo type, or one whose label lacks the
// words; "" for none.
func (g *Gundam) winnerLabelProblem(tag, label string, spelled []string) string {
	carriers := 0
	for _, cards := range g.byKey {
		for _, candidate := range cards {
			if !slices.Contains(candidate.card.PromoTypes, tag) {
				continue
			}
			carriers++
			if slices.ContainsFunc(spelled, func(word string) bool { return !slices.Contains(candidate.variant, word) }) {
				return fmt.Sprintf("%q: product %d has no %q in its label", tag, candidate.product, label)
			}
		}
	}
	if carriers == 0 {
		return fmt.Sprintf("%q, which no product carries", tag)
	}
	return ""
}

// CatalogProblems answers the winner labels the catalog does not bear out,
// each not read; none if all is well.
func (g *Gundam) CatalogProblems() []string {
	return g.problems
}

// winnerNamed answers the words of a product's label a title must spell where
// it names the prize copy soleWinner reads by its WinnerLabels and a winner
// word; nil where it does not.
func (g *Gundam) winnerNamed(candidate *gundamCard, fields []string) []string {
	text := strings.Join(fields, " ")
	for _, tag := range candidate.card.PromoTypes {
		label := g.winnerLabels[tag]
		if len(label) == 0 || !g.soleWinner(candidate, tag) || !hasPhrase(text, strings.Join(label, " ")) {
			continue
		}
		if slices.ContainsFunc(g.winnerWords[tag], func(phrase string) bool { return hasPhrase(text, phrase) }) {
			return label
		}
	}
	return nil
}

// addWeakWords adds to WeakNameWords every placement, set, rarity, alternate
// art, promo and game word; a label's word weakens nothing, as one that is a
// name word ("Wing" of "Wing Gundam") names that card too.
func (g *Gundam) addWeakWords() {
	var lists [][]string
	for _, list := range g.setPhrases {
		lists = append(lists, list)
	}
	lists = append(lists, slices.Collect(maps.Keys(g.placement)), slices.Collect(maps.Keys(g.rarities)), g.altArt,
		g.promoWords, g.openings, g.gamePhrases)
	for _, list := range lists {
		for _, phrase := range list {
			for _, word := range strings.Fields(phrase) {
				g.weakNames[word] = true
			}
		}
	}
}

// weakWord reports whether a name word alone names no card: a weak word
// (addWeakWords), digits, a roman numeral, or one or two letters.
func (g *Gundam) weakWord(word string) bool {
	return g.weakNames[word] || digitsOnly(word) || len(word) <= 2 || reGundamRoman.MatchString(word)
}

// gundamSpell spells s the way titles and catalog names are compared: by
// words (lower case, marks as spaces), a "+" spelled "plus" ("LR++" is "lr
// plus plus"), a mission apart from its number ("Mission1" is "mission 1")
// and a number without its padding zeros ("01" is "1").
func gundamSpell(s string) string {
	var fields []string
	for _, word := range strings.Fields(words(strings.ReplaceAll(s, "+", " "+gundamPlus+" "))) {
		fields = append(fields, strings.Fields(reGundamMission.ReplaceAllString(word, "$1 $2"))...)
	}
	for i, word := range fields {
		if digitsOnly(word) {
			fields[i] = strings.TrimLeft(word, "0")
			if fields[i] == "" {
				fields[i] = "0"
			}
		}
	}
	return strings.Join(fields, " ")
}

// spell spells s as gundamSpell does, with the aliases applied in their
// order: a title, a card's name, a set's and a label are all read so.
func (g *Gundam) spell(s string) string {
	spelled := gundamSpell(s)
	for _, rewrite := range g.aliases {
		for hasPhrase(spelled, rewrite.From) {
			spelled = strings.TrimSpace(strings.Replace(" "+spelled+" ", " "+rewrite.From+" ", " "+rewrite.To+" ", 1))
		}
	}
	return spelled
}

// spellAll spells a data list (spell), longest first.
func (g *Gundam) spellAll(list []string) []string {
	out := make([]string, 0, len(list))
	for _, phrase := range list {
		out = append(out, g.spell(phrase))
	}
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

// addSet lists the ways a title names a set (its name, each side of a colon,
// its code where that is a word, SetWords) and records its year by code.
func (g *Gundam) addSet(set *matcher.Set, setWords []string) {
	named := []string{g.spell(set.Name)}
	before, after, found := strings.Cut(set.Name, ":")
	if found {
		named = append(named, g.spell(before), g.spell(after))
	}
	if reGundamSetCode.MatchString(set.Code) {
		code := strings.ToLower(set.Code)
		named = append(named, code)
		if len(set.ReleaseDate) >= 4 {
			g.setYears[code], _ = strconv.Atoi(set.ReleaseDate[:4])
		}
	}
	named = append(named, setWords...)
	named = slices.DeleteFunc(named, func(phrase string) bool { return phrase == "" })
	g.setPhrases.add(set.Code, named)
}

// addCard indexes one product under its number's key and its own digits,
// with its label read into words and the sets the label names.
func (g *Gundam) addCard(card *matcher.Card, code string, set *matcher.Set) {
	product, _ := strconv.ParseInt(card.Identifiers[idTCGplayerProduct], 10, 64)
	indexed := &gundamCard{
		card:     card,
		name:     g.spell(card.Name),
		set:      code,
		setYear:  setYearOf(set),
		promoSet: card.IsPromo,
		product:  product,
	}
	indexed.tagged = card.Variant != "" || len(card.PromoTypes) > 0
	label := g.spell(card.Variant)
	for _, other := range slices.Sorted(maps.Keys(g.setPhrases)) {
		for _, phrase := range g.setPhrases[other] {
			if hasPhrase(label, phrase) {
				if !slices.Contains(indexed.variantSets, other) {
					indexed.variantSets = append(indexed.variantSets, other)
				}
				label = withoutAll(label, phrase)
			}
		}
	}
	indexed.variant = slices.DeleteFunc(strings.Fields(label), func(word string) bool { return word == gap })
	key, digits := "", ""
	parts := reGundamNumber.FindStringSubmatch(card.Number)
	if parts != nil {
		indexed.prefix = strings.ToLower(parts[1])
		digits = strings.TrimLeft(parts[2], "0")
		key = indexed.prefix + "-" + digits
		if !slices.Contains(g.prefixes, indexed.prefix) {
			g.prefixes = append(g.prefixes, indexed.prefix)
		}
	} else {
		key = numberWords(card.Number)
	}
	if key == "" {
		return
	}
	indexed.key = key
	g.byKey[key] = append(g.byKey[key], indexed)
	g.byName[indexed.name] = append(g.byName[indexed.name], indexed)
	if digits != "" {
		g.byDigits[digits] = append(g.byDigits[digits], indexed)
	}
}

// setYearOf answers the year a set came out, 0 when it states none.
func setYearOf(set *matcher.Set) int {
	if set == nil || len(set.ReleaseDate) < 4 {
		return 0
	}
	year, _ := strconv.Atoi(set.ReleaseDate[:4])
	return year
}

// numberKey reads a written number into the index key ("GD01024" is
// "gd01-24"); digits alone answer their digits and true, and letters that
// open no catalog number answer a key that names no card.
func (g *Gundam) numberKey(written string) (string, bool) {
	spelled := numberWords(written)
	if digitsOnly(spelled) {
		return strings.TrimLeft(spelled, "0"), true
	}
	for _, prefix := range g.prefixes {
		rest, found := strings.CutPrefix(spelled, prefix)
		if found && digitsOnly(rest) {
			return prefix + "-" + strings.TrimLeft(rest, "0"), false
		}
	}
	return spelled, false
}

// pool answers the products with a number, whatever their name: under its
// key, or under its own digits for a number of digits alone.
func (g *Gundam) pool(number string) []*gundamCard {
	key, bare := g.numberKey(number)
	if bare {
		return g.byDigits[key]
	}
	return g.byKey[key]
}

// sameGundamNumber reports whether two numbers a row carries are one: the
// same key, or one of them digits alone that are the other's own digits.
func (g *Gundam) sameGundamNumber(a, b string) bool {
	keyA, bareA := g.numberKey(a)
	keyB, bareB := g.numberKey(b)
	switch {
	case keyA == keyB:
		return true
	case bareA == bareB:
		return false
	case bareB:
		keyA, keyB = keyB, keyA
	}
	_, digits, found := strings.Cut(keyB, "-")
	return found && digits == keyA
}

// Match finds the product and printing a row's title names. The catalog
// sells every card in English only, so a title naming another language is
// refused for it whatever else refuses it.
func (g *Gundam) Match(row Row) Verdict {
	return run(g, row)
}

// screen reads a title's serial numbers out (cutSerials), spells it
// (spell), screens out the card names holding a reject, oddity or language
// phrase (screened), and reads the language it names (languageOf).
func (g *Gundam) screen(row Row) screening {
	title, serial := g.cutSerials(row.Title, nil)
	whole := g.spell(title)
	screened := g.screened(whole)
	language := g.languageOf(title, screened)
	return screening{title: title, serial: serial, whole: whole, screened: screened, language: language}
}

// readTitle spells the body (readBody), the words after the grade
// (readTail) and a serial number as the serial word.
func (g *Gundam) readTitle(reading *titleReading) {
	parsed := reading.parsed
	body := g.readBody(parsed.Body) + " " + g.readTail(parsed, reading.slab.Grade)
	if reading.serial {
		body += " " + g.serialWord
	}
	reading.body = strings.TrimSpace(body)
	reading.titled, reading.stated = parsed.Number, readNumber(reading.row.Number)
}

// pickNumber reads the house's number where the title's carries none, or no
// card's digits ("#GD05", a set's code cut short), or names no card
// ("#GD07-070") and carries the stated number's digits.
func (g *Gundam) pickNumber(reading *titleReading) numberPick {
	titled, stated := reading.titled, reading.stated
	switch {
	case titled == "" || !g.carriesDigits(titled):
		return pickStated(reading)
	case stated != "" && len(g.pool(titled)) == 0 && g.sameDigits(titled, stated):
		return pickStated(reading)
	case stated != "" && !g.sameGundamNumber(titled, stated):
		return disagreeing(titled, true)
	}
	return pickTitled(reading)
}

func (g *Gundam) resolveNumber(number string, _ bool, reading *titleReading) Verdict {
	unwritten := slices.Contains(g.plusSources, reading.row.Source)
	return g.resolve(reading.slab, number, reading.body, reading.years, unwritten)
}

// carriesDigits reports whether a title's number carries a card's digits:
// a set's code alone ("GD05", "RP") carries none.
func (g *Gundam) carriesDigits(number string) bool {
	spelled := numberWords(number)
	return strings.ContainsAny(spelled, "0123456789") && !slices.Contains(g.prefixes, spelled)
}

// sameDigits reports whether two numbers end in the same card digits,
// whatever their set letters: "#GD07-070" and a stated "070", "#G001-001"
// and "001".
func (g *Gundam) sameDigits(a, b string) bool {
	digits := func(number string) string {
		key, bare := g.numberKey(number)
		_, own, found := strings.Cut(key, "-")
		if found && !bare {
			return own
		}
		return strings.TrimLeft(trailingDigits(numberWords(number)), "0")
	}
	return digits(a) != "" && digits(a) == digits(b)
}

// readBody spells a title's body for the gates: without its "#number", the
// game's phrases (GamePhrases) and every game name at its start, with the
// harmless words before it ("Bandai Gundam Card Game").
func (g *Gundam) readBody(raw string) string {
	body := g.spell(reNumber.ReplaceAllString(raw, " "))
	for _, phrase := range g.gamePhrases {
		for hasPhrase(body, phrase) {
			body = strings.Join(slices.DeleteFunc(strings.Fields(without(body, phrase)),
				func(word string) bool { return word == gap }), " ")
		}
	}
	body += " "
	for stripped := true; stripped; {
		stripped = false
		for _, phrase := range slices.Concat(g.harmless, g.openings) {
			rest, found := strings.CutPrefix(body, phrase+" ")
			if found {
				body, stripped = rest, true
			}
		}
	}
	return strings.TrimSpace(body)
}

// readTail spells the tail's words that are not the grade's, a "+" kept as
// "plus" so "LR++" reads as before the grader; a "plus" it opens with is the
// grade words' own ("NM-MT+").
func (g *Gundam) readTail(parsed Parsed, grade float64) string {
	tail := g.grades.tailWords(strings.ReplaceAll(parsed.Tail, "+", " "+gundamPlus+" "), parsed.Score, grade)
	tail = strings.TrimSpace(strings.TrimPrefix(tail+" ", gundamPlus+" "))
	return g.spell(tail)
}

// screened answers a title, spelled, without the card names that hold a
// reject, oddity or language phrase (rejectNames): such a word inside a
// card's own name does not refuse it.
func (g *Gundam) screened(whole string) string {
	whole = withoutEach(whole, g.rejectNames)
	return whole
}

// namesHolding answers the names, spelled, that hold one of the phrases.
func namesHolding(names, list []string) []string {
	var out []string
	for _, name := range names {
		if slices.ContainsFunc(list, func(phrase string) bool { return hasPhrase(name, phrase) }) {
			out = append(out, name)
		}
	}
	return out
}

// languageOf answers the language other than English a title names, ""
// for none: by a word of it, spelled (whole), or by its text as written
// (LanguagePatterns), which spelling drops.
func (g *Gundam) languageOf(title, whole string) string {
	named := languageAmong(whole, g.languagePhrases, g.languages)
	if named != "" {
		return named
	}
	for _, language := range g.patternLanguages {
		if g.languagePatterns[language].MatchString(title) {
			return language
		}
	}
	return ""
}

// named answers the products of the number whose name the body spells, the
// longer name first; failing that, a full number holding one name is named by
// a distinctive part of it, reported as partly ("Duel Gundam (Assault Shroud)").
func (g *Gundam) named(number, body string) (named []*gundamCard, partly bool) {
	pool := g.pool(number)
	for _, candidate := range pool {
		if hasPhrase(body, candidate.name) {
			named = append(named, candidate)
		}
	}
	named = outnamed(named, func(candidate *gundamCard) string { return candidate.name })
	_, bare := g.numberKey(number)
	if len(named) > 0 || bare || len(pool) == 0 {
		return named, false
	}
	name := pool[0].name
	if slices.ContainsFunc(pool, func(other *gundamCard) bool { return other.name != name }) {
		return nil, false
	}
	fields := strings.Fields(body)
	for _, word := range strings.Fields(name) {
		if !g.weakWord(word) && slices.Contains(fields, word) {
			return pool, true
		}
	}
	return nil, false
}

// siblings answers the other cards whose whole name the title spells and that
// fit it as wholly (set, year, label, rarity, finish, every word, silence
// fitting), as "Unicorn Gundam (Destroy Mode)" inside Banshee's; nil for none.
func (g *Gundam) siblings(chosen *gundamCard, body string, years yearSpan) []*gundamCard {
	var out []*gundamCard
	for _, name := range g.names {
		if name == chosen.name || !hasPhrase(body, name) {
			continue
		}
		for _, other := range g.inNamedSet(g.byName[name], body, years) {
			if !g.ofYear(other, years) {
				continue
			}
			left, printing, fits := g.readAs(other, g.rest(other, body, false), years, false)
			if fits && len(left) == 0 && slices.ContainsFunc(printingsOf(other.card), func(finish matcher.Finish) bool {
				return printing == "" || finish.TCGplayer == printing
			}) {
				out = append(out, other)
			}
		}
	}
	return out
}

// inNamedSet keeps the products whose set the title names, a promotional
// one also by a promo word or its label spelled whole; a set named inside
// another's name is kept for the label and leftover-words gates to read.
func (g *Gundam) inNamedSet(named []*gundamCard, body string, years yearSpan) []*gundamCard {
	promo := slices.ContainsFunc(g.promoWords, func(phrase string) bool { return hasPhrase(body, phrase) })
	var out []*gundamCard
	for _, candidate := range named {
		spelled := g.setPhrases.named(body, candidate.set) != ""
		if spelled || (candidate.promoSet && (promo || g.labelled(candidate, body, years))) {
			out = append(out, candidate)
		}
	}
	return out
}

// labelled reports whether a title's body spells a product's label whole
// (spellsLabel), by one word at least.
func (g *Gundam) labelled(candidate *gundamCard, body string, years yearSpan) bool {
	_, spelled, whole := g.spellsLabel(candidate, strings.Fields(body), years)
	return whole && spelled > 0
}

// spellsLabel takes a product's label words out of a title's, a gap for each,
// and answers what is left, how many went, and whether the label is spelled
// whole but for OptionalVariantWords, the row's year and, for a prize copy a
// winner word names (winnerNamed), the words beside its WinnerLabels.
func (g *Gundam) spellsLabel(candidate *gundamCard, fields []string, years yearSpan) ([]string, int, bool) {
	spelled := 0
	winner := g.winnerNamed(candidate, fields)
	for _, word := range candidate.variant {
		at := slices.Index(fields, word)
		switch {
		case at >= 0:
			fields[at] = gap
			spelled++
		case g.optional[word] || datedTo(word, years):
		case winner != nil && !slices.Contains(winner, word) && !reGundamYear.MatchString(word):
		default:
			return nil, spelled, false
		}
	}
	return fields, spelled, true
}

// datedTo reports whether a label's word is a year the row is dated to.
func datedTo(word string, years yearSpan) bool {
	if !reGundamYear.MatchString(word) || years.from == 0 {
		return false
	}
	year, _ := strconv.Atoi(word)
	return year >= years.from && year <= years.to
}

// ofYear reports whether a product's set fits the years a row is dated to:
// an expansion within gundamYearsApart of them; a promo not before the set
// its card number opens with came out (a promo is no older than its card).
func (g *Gundam) ofYear(candidate *gundamCard, years yearSpan) bool {
	if !candidate.promoSet {
		return candidate.setYear == 0 || years.near(candidate.setYear, gundamYearsApart)
	}
	own := g.setYears[candidate.prefix]
	return own == 0 || years.from == 0 || years.to >= own
}

// resolve finds the product and printing a number and a title's body name:
// the name, set, digits, year, label, rarity and leftover-words gates, then
// the site's own resolution. unwritten is whether the row's house never
// writes "++" (DoublePlusUnwritten).
func (g *Gundam) resolve(verdict Verdict, number, body string, years yearSpan, unwritten bool) Verdict {
	if number == "" {
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	named, partly := g.named(number, body)
	if len(named) == 0 {
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	if !slices.ContainsFunc(named, g.serialNumbered) {
		plain, serial := g.unserialled(body)
		if serial {
			// A serial on a product sold with none names that product's serial copy.
			return serialCopy(g.resolve(verdict, number, plain, years, unwritten), true)
		}
	}
	inSet := g.inNamedSet(named, body, years)
	if len(inSet) == 0 {
		return answer(verdict, Rejected, ReasonNoSetOverlap)
	}
	verdict.Method, verdict.Score = methodNumberNameSet, 1
	_, bare := g.numberKey(number)
	if bare {
		// Digits alone name a card only where one card number of the set
		// has them and the name.
		for _, inOneSet := range gundamBySet(inSet) {
			if len(gundamNumbersOf(inOneSet)) > 1 {
				return ambiguousAmong(verdict, ReasonSeveralCards, productsOf(inOneSet))
			}
		}
	}
	var ofYear []*gundamCard
	for _, candidate := range inSet {
		if g.ofYear(candidate, years) {
			ofYear = append(ofYear, candidate)
		}
	}
	if len(ofYear) == 0 {
		return ambiguousAmong(verdict, ReasonYear, productsOf(inSet))
	}
	var titled, explained []*gundamCard
	printings := map[*gundamCard]string{}
	for _, candidate := range ofYear {
		left, printing, fits := g.read(candidate, g.rest(candidate, body, partly), years)
		if !fits {
			continue
		}
		titled = append(titled, candidate)
		if len(left) == 0 || g.depicts(candidate, number, left) {
			explained = append(explained, candidate)
			printings[candidate] = printing
		}
	}
	switch {
	case len(titled) == 0:
		return ambiguousAmong(verdict, ReasonVariant, productsOf(ofYear))
	case len(explained) > 1:
		return ambiguousAmong(verdict, ReasonSeveralCards, productsOf(explained))
	case len(explained) == 0:
		return ambiguousAmong(verdict, ReasonUnexplained, productsOf(titled))
	}
	chosen := explained[0]
	if chosen.product == 0 {
		// The title names a printing TCGplayer does not sell: there is no
		// product to file it under, and its siblings are other products.
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	unsettled := g.unsettled(chosen, named)
	if unsettled != nil {
		return ambiguousAmong(verdict, ReasonVariant, productsOf(unsettled))
	}
	if partly {
		fitting := g.siblings(chosen, body, years)
		if fitting != nil {
			return ambiguousAmong(verdict, ReasonSeveralCards, productsOf(append(fitting, chosen)))
		}
	}
	rival := g.rivals(chosen, ofYear, body, years)
	if rival != nil {
		return ambiguous(verdict, ReasonVariant, productsOf(append(rival, chosen)))
	}
	if unwritten {
		doubled := g.doubledCopies(chosen, g.rest(chosen, body, partly))
		if doubled != nil {
			return ambiguous(verdict, ReasonVariant, productsOf(append(doubled, chosen)))
		}
	}
	return printedAs(g.backend, verdict, chosen.product, chosen.card, printings[chosen])
}

// depicts reports whether leftover words are the art's subject on the lone
// product of a generic name (GenericNames): one unit's or pilot's whole name,
// not SubjectVariantWords alone, and KnownSubjects' where the houses settle it.
func (g *Gundam) depicts(candidate *gundamCard, number string, left []string) bool {
	key, bare := g.numberKey(number)
	if bare || !g.generic[candidate.name] || len(g.byKey[key]) != 1 {
		return false
	}
	subject := strings.Join(left, " ")
	strong := g.strongWords(subject)
	unvaried := " " + strong + " "
	for _, phrase := range g.subjectVariants {
		unvaried = strings.ReplaceAll(unvaried, " "+phrase+" ", " ")
	}
	if strings.TrimSpace(unvaried) == "" {
		return false
	}
	names := g.subjects
	if known, found := g.knownSubjects[key]; found {
		names = known
	}
	return slices.ContainsFunc(names, func(name string) bool {
		return hasPhrase(name, subject) && g.strongWords(name) == strong
	})
}

// strongWords answers a spelled text's words that are not weak (weakWord),
// in order.
func (g *Gundam) strongWords(text string) string {
	return strings.Join(slices.DeleteFunc(strings.Fields(text), g.weakWord), " ")
}

// rivals answers the labelled products of the chosen one's set, number and
// name the title names too once the card's name lends its words ("Striker
// Pack" and the "1st Anniversary Event Pack" label); nil for none.
func (g *Gundam) rivals(chosen *gundamCard, ofYear []*gundamCard, body string, years yearSpan) []*gundamCard {
	var out []*gundamCard
	for _, other := range ofYear {
		if other == chosen || other.set != chosen.set || !other.tagged {
			continue
		}
		_, _, fits := g.read(other, g.restOfSets(other, body), years)
		if fits {
			out = append(out, other)
		}
	}
	return out
}

// doubledCopies answers the copies a title from a house that never writes "++"
// may name beside the chosen product, whose rarity its rarity word reads
// ("LR+" of the LR+): the products of the card's number and name, in any set
// (ST10-006's LR++ is sold in Eternal Nexus), of the rarity DoublePlusUnwritten
// maps the chosen one's to; nil for none, or where no rarity word was read
// (rest is the body without the card's name and set).
func (g *Gundam) doubledCopies(chosen *gundamCard, rest string) []*gundamCard {
	doubled, found := g.doublePlus[chosen.card.Rarity]
	if !found || !slices.ContainsFunc(g.rarityPhrases, func(phrase string) bool { return hasPhrase(rest, phrase) }) {
		return nil
	}
	var out []*gundamCard
	for _, other := range g.byKey[chosen.key] {
		if other.name == chosen.name && other.card.Rarity == doubled && other.product != 0 {
			out = append(out, other)
		}
	}
	return out
}

// unsettled answers the products an unsettled match is refused with, nil when
// settled: a serial-numbered product (no print run stated), and an unlabelled
// promo beside labelled ones of its set, number and name (a lost label).
func (g *Gundam) unsettled(chosen *gundamCard, named []*gundamCard) []*gundamCard {
	if g.serialNumbered(chosen) {
		return []*gundamCard{chosen}
	}
	if chosen.tagged || !chosen.promoSet {
		return nil
	}
	ofSet := slices.DeleteFunc(slices.Clone(named), func(other *gundamCard) bool { return other.set != chosen.set })
	if !slices.ContainsFunc(ofSet, func(other *gundamCard) bool { return other.tagged }) {
		return nil
	}
	return ofSet
}

// serialNumbered reports whether a product is a serial-numbered one.
func (g *Gundam) serialNumbered(candidate *gundamCard) bool {
	return slices.ContainsFunc(candidate.card.PromoTypes, func(tag string) bool { return slices.Contains(g.serialTags, tag) })
}

// rest answers a title's body without the card's name (or the part of it
// spelled, partly) and the phrases naming its set or its label's (restOfSets).
func (g *Gundam) rest(candidate *gundamCard, body string, partly bool) string {
	if !partly {
		return g.restOfSets(candidate, without(body, candidate.name))
	}
	fields := strings.Fields(body)
	for _, word := range strings.Fields(candidate.name) {
		at := slices.Index(fields, word)
		if at >= 0 {
			fields[at] = gap
		}
	}
	return g.restOfSets(candidate, strings.Join(fields, " "))
}

// restOfSets answers a title's body without every phrase that names a
// product's set or a set its label names ("ST09" of "ST09 Release Event").
func (g *Gundam) restOfSets(candidate *gundamCard, rest string) string {
	sets := slices.Concat([]string{candidate.set}, candidate.variantSets)
	var explained []string
	for _, set := range sets {
		explained = append(explained, g.setPhrases[set]...)
	}
	slices.SortStableFunc(explained, func(a, b string) int { return len(b) - len(a) })
	rest = withoutEach(rest, explained)
	return rest
}

// read answers the words of rest the product leaves unexplained, the printing
// a word names, and whether it fits: its label spelled, its rarity and
// alternate-art words its own, and silence naming only the plain card.
func (g *Gundam) read(candidate *gundamCard, rest string, years yearSpan) ([]string, string, bool) {
	return g.readAs(candidate, rest, years, true)
}

// readAs is read; silent reports whether a title naming no alternate art
// beside one refuses the product (read's silence rule), which a sibling
// card is read without (siblings).
func (g *Gundam) readAs(candidate *gundamCard, rest string, years yearSpan, silent bool) ([]string, string, bool) {
	fields, _, whole := g.spellsLabel(candidate, strings.Fields(rest), years)
	if !whole {
		return nil, "", false
	}
	text := strings.Join(fields, " ")
	var said []string
	if candidate.promoSet {
		// Read after the label, so a label's word is its own: the
		// "Tournament" of "Tournament Promo Participant Pack 01".
		said = slices.Clone(g.promoWords)
	}
	for _, tag := range candidate.card.PromoTypes {
		if g.soleWinner(candidate, tag) {
			said = append(said, g.winnerWords[tag]...)
		}
	}
	slices.SortStableFunc(said, func(a, b string) int { return len(b) - len(a) })
	text = withoutEach(text, said)
	rarityNamed := false
	for _, phrase := range g.rarityPhrases {
		for hasPhrase(text, phrase) {
			if g.rarities[phrase] != candidate.card.Rarity {
				return nil, "", false
			}
			// Only an alternate art's rarity names more than silence does.
			rarityNamed = g.altArtRarities[candidate.card.Rarity]
			text = without(text, phrase)
		}
	}
	altArt := false
	for _, phrase := range g.altArt {
		for hasPhrase(text, phrase) {
			altArt = true
			text = without(text, phrase)
		}
	}
	plus := g.altArtRarities[candidate.card.Rarity]
	if altArt && !plus {
		return nil, "", false
	}
	if silent && !candidate.tagged && !rarityNamed && !altArt && (plus || g.hasAltArt(candidate)) {
		// A title naming no alternate art names neither it nor, beside one, the
		// plain card: houses drop the "+" (Alt's "Legend Rare Gundam #GD01-001"
		// is the LR++), so "LR", "Rare" or "Common" says no more than silence.
		return nil, "", false
	}
	printing := ""
	for _, phrase := range g.printingPhrases {
		for hasPhrase(text, phrase) {
			printing = g.printings[phrase]
			text = without(text, phrase)
		}
	}
	text = withoutWordsOf(text, g.languagePhrases, g.languages, candidate.card.Language)
	text = withoutEach(text, g.harmless)
	return slices.DeleteFunc(strings.Fields(text), func(word string) bool { return word == gap }), printing, true
}

// soleWinner reports whether a product is the prize copy WinnerWords name: the lone one of its promo type under its
// number, of WinnerRarity. It rests on the catalog holding one Newtype Challenge product per number ("Winner Prize"
// sold for $979-7,500 against $8-344; GD01-088's Uncommon is no winner).
func (g *Gundam) soleWinner(candidate *gundamCard, tag string) bool {
	if len(g.winnerWords[tag]) == 0 || candidate.card.Rarity != g.winnerRarity {
		return false
	}
	count := 0
	for _, other := range g.byKey[candidate.key] {
		if slices.Contains(other.card.PromoTypes, tag) {
			count++
		}
	}
	return count == 1
}

// hasAltArt reports whether a product's set sells an alternate art of its
// number and name beside it (a product of AltArtRarities).
func (g *Gundam) hasAltArt(candidate *gundamCard) bool {
	return slices.ContainsFunc(g.byKey[candidate.key], func(other *gundamCard) bool {
		return other != candidate && other.set == candidate.set && other.name == candidate.name &&
			g.altArtRarities[other.card.Rarity]
	})
}

// gundamBySet groups the products given by set, sets in code order.
func gundamBySet(cards []*gundamCard) [][]*gundamCard {
	groups := map[string][]*gundamCard{}
	for _, candidate := range cards {
		groups[candidate.set] = append(groups[candidate.set], candidate)
	}
	var out [][]*gundamCard
	for _, set := range slices.Sorted(maps.Keys(groups)) {
		out = append(out, groups[set])
	}
	return out
}

// gundamNumbersOf answers the distinct card numbers of the products given.
func gundamNumbersOf(cards []*gundamCard) []string {
	var out []string
	for _, candidate := range cards {
		number := numberWords(candidate.card.Number)
		if !slices.Contains(out, number) {
			out = append(out, number)
		}
	}
	return out
}
