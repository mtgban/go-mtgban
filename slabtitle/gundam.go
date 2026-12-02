package slabtitle

import (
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
	// catalog's promo type ("Winner Prize" of a Newtype Challenge card). They
	// explain a title's word only on a product of that promo type that is the
	// only one of it under its number and is of WinnerRarity.
	// promo type: they explain a title's word only on a product of it.
	WinnerWords  map[string][]string `json:"winner_words"`
	WinnerRarity string              `json:"winner_rarity"`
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
	// SubjectVariantWords are colour, finish and form words that are never
	// a generic card's subject alone, though a unit's whole name may be
	// made of them, weak words aside ("Red Gundam", "Gundam NT-1 Full
	// Armor").
	SubjectVariantWords []string `json:"subject_variant_words"`
	// KnownSubjects are, by card number, the units and pilots a generic
	// card's art depicts where the catalog does not say and the houses'
	// titles agree on it, with the evidence: another subject refuses.
	KnownSubjects []struct {
		Number   string   `json:"number"`
		Subjects []string `json:"subjects"`
		Evidence string   `json:"evidence"`
	} `json:"known_subjects"`
	// PlacementWords say which copy of a promotion a card is ("Winner",
	// "Participant"); a title's word of them is never its art's subject.
	PlacementWords []string `json:"placement_words"`
}

// gundamRejects is data/gundam_rejects.json.
type gundamRejects struct {
	// Phrases are words for a product that is no single card of this game:
	// sealed product, a lot, another Gundam card line.
	Phrases []string `json:"phrases"`
	// Patterns are regular expressions, read without regard to case, for a
	// lot of several cards.
	Patterns []string `json:"patterns"`
	// NotCardNumbersAfter are words after which a "#" number is no card's.
	NotCardNumbersAfter []string `json:"not_card_numbers_after"`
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

// Gundam matches graded-card titles to the Gundam Card Game catalog.
type Gundam struct {
	// backend is the catalog, and the site's own resolution of a match.
	backend *matcher.Backend
	// byKey indexes the cards by their number's key ("gd01-24", see
	// numberKey), byDigits by their own digits ("24").
	byKey, byDigits map[string][]*gundamCard
	// prefixes are the set codes the catalog's numbers open with, spelled,
	// longest first.
	prefixes []string
	// setPhrases are the ways a title names each set, by code, longest
	// first; setYears are the years the sets came out, by code spelled
	// ("gd01"): the set a card number opens with.
	setPhrases map[string][]string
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
	// gamePhrases name the game wherever they stand, spelled.
	gamePhrases []string
	// subjects are the names of the game's units and pilots, spelled, and
	// those of a pilot's unit also without the pilot: what a generic card's
	// art may depict.
	subjects []string
	// byName indexes the cards by their name, spelled.
	byName map[string][]*gundamCard
	// altArtRarities are the catalog rarities of an alternate art.
	altArtRarities map[string]bool
	// rarities, languages and printings map a house's word, spelled, to the
	// catalog's rarity, the language and the TCGplayer printing.
	rarities, languages, printings map[string]string
	// harmless describe any card, oddities name a copy the catalog never
	// sells, rejects name no single card of the game.
	harmless, oddities, rejects []string
	// rejectNames are the card names that hold a reject, oddity or language
	// phrase ("Master Asia"): taken out of a title before those are read.
	rejectNames []string
	// lots are the reject patterns, serials the serial number patterns,
	// serialWord the word a serial number is read as and serialTags the
	// promo types of a serial-numbered product.
	lots, serials []*regexp.Regexp
	serialWord    string
	serialTags    []string
	// notNumbered are the words after which a "#" number is no card's.
	notNumbered []string
	// aliases rewrite a house's wording into the catalog's.
	aliases []alias
	// grades are the grade words a title's tail is read without.
	grades gradeWords
	// languagePatterns find text of another language, by the language.
	languagePatterns map[string]*regexp.Regexp
	// weakNames are the name words that alone name no card, and generic the
	// card names a title may follow with their art's subject, spelled.
	weakNames, generic map[string]bool
	// placement are the placement words, spelled.
	placement map[string]bool
	// subjectVariants are the SubjectVariantWords, spelled, longest first;
	// knownSubjects the KnownSubjects' names, spelled, by number key.
	subjectVariants []string
	knownSubjects   map[string][]string
}

// NewGundam indexes the backend's cards by number, those TCGplayer does not
// sell included, and loads the aliases, reject phrases and word lists. A
// rarity the data names that the catalog does not hold is an error.
func NewGundam(b *matcher.Backend) (*Gundam, error) {
	g := &Gundam{
		backend:          b,
		byKey:            map[string][]*gundamCard{},
		byDigits:         map[string][]*gundamCard{},
		setPhrases:       map[string][]string{},
		setYears:         map[string]int{},
		optional:         map[string]bool{},
		winnerWords:      map[string][]string{},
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
	}
	err := readData("data/gundam_aliases.json", &g.aliases)
	if err != nil {
		return nil, err
	}
	for i := range g.aliases {
		g.aliases[i].From, g.aliases[i].To = gundamSpell(g.aliases[i].From), gundamSpell(g.aliases[i].To)
	}
	var rejects gundamRejects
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
	g.serialWord, g.serialTags = g.spell(vocabulary.SerialWord), vocabulary.SerialTags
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
	qualifiers := g.readQualifiers()
	names := map[string]bool{}
	for _, code := range b.GetAllSets() {
		set, _ := b.GetSet(code)
		for i := range set.Cards {
			g.addCard(&set.Cards[i], code, qualifiers)
			names[g.spell(set.Cards[i].Name)] = true
			if slices.ContainsFunc(set.Cards[i].Types, func(kind string) bool { return slices.Contains(vocabulary.SubjectTypes, kind) }) {
				g.subjects = append(g.subjects, g.spell(set.Cards[i].Name))
				if owned := reGundamOwner.ReplaceAllString(set.Cards[i].Name, ""); owned != set.Cards[i].Name {
					// A pilot's unit is named without its pilot too:
					// "Schwalbe Graze" of "McGillis' Schwalbe Graze".
					g.subjects = append(g.subjects, g.spell(owned))
				}
			}
		}
	}
	g.addWeakWords()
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
	return g, nil
}

// addWeakWords adds to the weak name words (WeakNameWords) every word that
// says something other than the card: a placement, a set's, a rarity's,
// an alternate art's, a promo's or the game's word. (A label's word weakens
// nothing: one that is no card's name word never stands in a name, and one
// that is, "Wing" of "Wing Gundam", names that card too.)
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
// plus plus"), and a number without its padding zeros ("01" is "1").
func gundamSpell(s string) string {
	fields := strings.Fields(words(strings.ReplaceAll(s, "+", " "+gundamPlus+" ")))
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

// addSet lists the ways a title names a set: its name, each side of a
// colon in it ("Starter Deck 01" and "Heroic Beginnings"), its code where
// the code is a word ("GD01"), and the set's words from the data
// (SetWords). It records the year the set came out under its code.
func (g *Gundam) addSet(set *matcher.Set, setWords []string) {
	named := []string{g.spell(set.Name)}
	if before, after, found := strings.Cut(set.Name, ":"); found {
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
	slices.SortStableFunc(named, func(a, b string) int { return len(b) - len(a) })
	g.setPhrases[set.Code] = slices.Compact(named)
}

// readQualifiers reads the label TCGplayer names each printing by off the
// backend's names: the loader files "Gundam Aerial (Store Tournament Winner
// Pack 01)" for that product's printings, and the matcher's Card has no
// field for it. It answers every such name of each printing's uuid.
func (g *Gundam) readQualifiers() map[string][]string {
	out := map[string][]string{}
	for _, name := range g.backend.AllLowerNames {
		if !strings.HasSuffix(name, ")") || !strings.Contains(name, " (") {
			continue
		}
		for _, uuid := range g.backend.Hashes[matcher.Normalize(name)] {
			if !slices.Contains(out[uuid], name) {
				out[uuid] = append(out[uuid], name)
			}
		}
	}
	return out
}

// variantOf answers the label TCGplayer names a product by, "" for none:
// what one of its names carries in parentheses after the card's own name
// (which may hold parentheses of its own: "Gaia Gundam (MA Mode)").
func variantOf(card *matcher.Card, qualifiers map[string][]string) string {
	opening := strings.ToLower(card.Name) + " ("
	for _, uuid := range slices.Sorted(maps.Values(card.FoilUUIDs)) {
		for _, name := range qualifiers[uuid] {
			if variant, found := strings.CutPrefix(name, opening); found {
				return strings.TrimSuffix(variant, ")")
			}
		}
	}
	return ""
}

// addCard indexes one product under its number's key and its own digits,
// with its label read into words and the sets the label names.
func (g *Gundam) addCard(card *matcher.Card, code string, qualifiers map[string][]string) {
	product, _ := strconv.ParseInt(card.Identifiers[idTCGplayerProduct], 10, 64)
	set, _ := g.backend.GetSet(code)
	indexed := &gundamCard{
		card:     card,
		name:     g.spell(card.Name),
		set:      code,
		setYear:  setYearOf(set),
		promoSet: card.IsPromo,
		product:  product,
	}
	variant := variantOf(card, qualifiers)
	indexed.tagged = variant != "" || len(card.PromoTypes) > 0
	label := g.spell(variant)
	for _, other := range slices.Sorted(maps.Keys(g.setPhrases)) {
		for _, phrase := range g.setPhrases[other] {
			if hasPhrase(label, phrase) {
				if !slices.Contains(indexed.variantSets, other) {
					indexed.variantSets = append(indexed.variantSets, other)
				}
				for hasPhrase(label, phrase) {
					label = without(label, phrase)
				}
			}
		}
	}
	indexed.variant = slices.DeleteFunc(strings.Fields(label), func(word string) bool { return word == gap })
	key, digits := "", ""
	if parts := reGundamNumber.FindStringSubmatch(card.Number); parts != nil {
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

// numberKey reads a written number into the key the cards are indexed by:
// the set code the catalog's numbers open with and the card's digits
// without their padding ("GD01-024", "GD01024" and "gd01-24" are all
// "gd01-24"); a number of digits alone answers its digits and true. A
// number whose letters open no catalog number answers itself spelled by
// letters and digits, which names no card.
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
	title, serial := g.unserialed(row.Title)
	whole := g.spell(title)
	screened := g.screened(whole)
	language := g.languageOf(title, screened)
	refuse := func(reason string, slab Verdict) Verdict {
		if language != "" {
			reason = ReasonLanguage
		}
		return Verdict{Status: Rejected, Reason: reason, Grader: slab.Grader, Grade: slab.Grade, GradeLabel: slab.GradeLabel}
	}
	if g.notACard(title, screened) {
		return refuse(ReasonNonSetProduct, Verdict{})
	}
	for _, phrase := range g.oddities {
		if hasPhrase(screened, phrase) {
			return refuse(ReasonVariant, Verdict{})
		}
	}
	parsed := Parse(title)
	verdict, reason := readSlab(row, parsed)
	if reason != "" {
		return refuse(reason, verdict)
	}
	if g.grades.alters(whole) {
		// An altered card is not the card, whatever its grade.
		return refuse(ReasonVariant, verdict)
	}
	if language != "" {
		return refuse(ReasonLanguage, verdict)
	}

	// The words after the grade are the title's as much as those before.
	body := g.readBody(parsed.Body) + " " + g.readTail(parsed, verdict.Grade)
	if serial {
		body += " " + g.serialWord
	}
	body = strings.TrimSpace(body)
	years := yearsOf(row.Year, title)
	titled, stated := parsed.Number, readNumber(row.Number)
	number := titled
	switch {
	case titled == "" || !g.carriesDigits(titled):
		// The title carries no number, or a set's code cut short ("#GD05"):
		// the house's stated number is the one read.
		number = stated
	case stated != "" && len(g.pool(titled)) == 0 && g.sameDigits(titled, stated):
		// The title's number names no card ("#GD07-070") and carries the
		// stated number's digits: the stated number is the one read.
		number = stated
	case stated != "" && !g.sameGundamNumber(titled, stated):
		byTitle := g.resolve(verdict, titled, body, years)
		return disagreement(verdict, byTitle, &byTitle, g.resolve(verdict, stated, body, years))
	}
	return g.resolve(verdict, number, body, years)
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
		if _, own, found := strings.Cut(key, "-"); found && !bare {
			return own
		}
		return strings.TrimLeft(trailingDigits(numberWords(number)), "0")
	}
	return digits(a) != "" && digits(a) == digits(b)
}

// readBody spells a title's body the way the gates read it: its "#number"
// taken out, spelled (spell), the game's phrases taken out wherever they
// stand (GamePhrases), and the game's name taken off its start as often as
// it is written there, with the harmless words before it ("Bandai Gundam
// Card Game"): a doubled game name names no card.
func (g *Gundam) readBody(raw string) string {
	body := g.spell(reNumber.ReplaceAllString(raw, " "))
	for _, phrase := range g.gamePhrases {
		for hasPhrase(body, phrase) {
			body = strings.Join(slices.DeleteFunc(strings.Fields(without(body, phrase)), func(word string) bool { return word == gap }), " ")
		}
	}
	body += " "
	for stripped := true; stripped; {
		stripped = false
		for _, phrase := range slices.Concat(g.harmless, g.openings) {
			if rest, found := strings.CutPrefix(body, phrase+" "); found {
				body, stripped = rest, true
			}
		}
	}
	return strings.TrimSpace(body)
}

// readTail spells the words of a title's tail that are not the grade's
// (gradeWords.tailWords), its "+" kept as "plus" so an "LR++" there is read
// as before the grader. A "plus" the tail opens with is the grade words'
// own ("NM-MT+", "MINT+"), which tailWords leaves where it stops.
func (g *Gundam) readTail(parsed Parsed, grade float64) string {
	tail := g.grades.tailWords(strings.ReplaceAll(parsed.Tail, "+", " "+gundamPlus+" "), parsed.Score, grade)
	tail = strings.TrimSpace(strings.TrimPrefix(tail+" ", gundamPlus+" "))
	return g.spell(tail)
}

// screened answers a title, spelled, without the card names that hold a
// reject, oddity or language phrase (rejectNames): such a word inside a
// card's own name does not refuse it.
func (g *Gundam) screened(whole string) string {
	for _, name := range g.rejectNames {
		for hasPhrase(whole, name) {
			whole = without(whole, name)
		}
	}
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

// notACard reports whether a title, as written and spelled with the card
// names that hold a reject phrase taken out, is for something other than
// one card of this game: sealed product, a lot, another Gundam card line.
func (g *Gundam) notACard(title, screened string) bool {
	for _, phrase := range g.rejects {
		if hasPhrase(screened, phrase) {
			return true
		}
	}
	spaced := reSpaces.ReplaceAllString(title, " ")
	for _, lot := range g.lots {
		if lot.MatchString(spaced) {
			return true
		}
	}
	return g.listsCards(title)
}

// listsCards reports whether a title carries two or more different numbers
// marked with "#": a lot of several cards. A number after a word in
// NotCardNumbersAfter is no card's.
func (g *Gundam) listsCards(title string) bool {
	numbers := map[string]bool{}
	for _, found := range reNumber.FindAllStringSubmatchIndex(title, -1) {
		number := strings.TrimRight(title[found[2]:found[3]], ".-_/")
		if !strings.ContainsAny(number, "0123456789") {
			continue
		}
		before := strings.Fields(words(title[:found[0]]))
		if len(before) > 0 && slices.Contains(g.notNumbered, before[len(before)-1]) {
			continue
		}
		key, _ := g.numberKey(number)
		numbers[key] = true
	}
	return len(numbers) > 1
}

// unserialed takes a serial number out of a title ("23/50", "/100") and
// reports whether it carried one, as the One Piece matcher reads them
// (isSerial).
func (g *Gundam) unserialed(title string) (string, bool) {
	graded := len(title)
	if graders := reGrader.FindAllStringIndex(title, -1); len(graders) > 0 {
		graded = graders[len(graders)-1][0]
	}
	serial := false
	for _, pattern := range g.serials {
		for _, found := range slices.Backward(pattern.FindAllStringSubmatchIndex(title, -1)) {
			number, run := "", title[found[4]:found[5]]
			if found[2] >= 0 {
				number = title[found[2]:found[3]]
			}
			if !isSerial(number, run, found[0] >= graded) {
				continue
			}
			serial = true
			title = title[:found[0]] + " " + title[found[1]:]
		}
	}
	return title, serial
}

// languageOf answers the language other than English a title names, ""
// for none: by a word of it, spelled (whole), or by its text as written
// (LanguagePatterns), which spelling drops.
func (g *Gundam) languageOf(title, whole string) string {
	for _, phrase := range sortedLongestFirst(g.languages) {
		if g.languages[phrase] != languageEnglish && hasPhrase(whole, phrase) {
			return g.languages[phrase]
		}
	}
	for _, language := range slices.Sorted(maps.Keys(g.languagePatterns)) {
		if g.languagePatterns[language].MatchString(title) {
			return language
		}
	}
	return ""
}

// named answers the products a number and a title's body name: those with
// the number whose name the body spells, a longer name winning over one
// inside it ("Gundam Aerial" over "Gundam"). Where the body spells no name
// whole, a full number (set letters and digits) holding one card's name
// names it by part of its name ("Duel Gundam" of "Duel Gundam (Assault
// Shroud)"): a word of it other than the game's name must be in the body,
// and partly reports that the name is read so (rest takes out its words).
func (g *Gundam) named(number, body string) (named []*gundamCard, partly bool) {
	pool := g.pool(number)
	for _, candidate := range pool {
		if hasPhrase(body, candidate.name) {
			named = append(named, candidate)
		}
	}
	named = slices.DeleteFunc(slices.Clone(named), func(candidate *gundamCard) bool {
		return slices.ContainsFunc(named, func(other *gundamCard) bool {
			return other.name != candidate.name && hasPhrase(other.name, candidate.name)
		})
	})
	if _, bare := g.numberKey(number); len(named) > 0 || bare || len(pool) == 0 {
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

// siblings answers the products of other cards whose whole name the title
// spells ("Unicorn Gundam (Destroy Mode)" in a title naming "Unicorn
// Gundam 02 Banshee (Destroy Mode)" by part of its name) and that fit the
// title as wholly: its set, year, label, rarity, finish and every word,
// silence taken as fitting (the title fits a plain card beside an
// alternate art as well as its own). A name whose words are not all the
// card's leaves a word the card does not explain, so such a title never
// reaches here. nil for none.
func (g *Gundam) siblings(chosen *gundamCard, body string, years yearSpan) []*gundamCard {
	var out []*gundamCard
	for _, name := range slices.Sorted(maps.Keys(g.byName)) {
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

// inNamedSet keeps the products whose set the title names by one of its
// phrases. A promotional product is also named by a promo word
// (PromoWords) or by its own label spelled whole (labelled). A set named
// only inside another's name ("Freedom Ascension" of "Deck Build Box
// Freedom Ascension") is kept: the label and leftover-words gates read
// both.
func (g *Gundam) inNamedSet(named []*gundamCard, body string, years yearSpan) []*gundamCard {
	promo := slices.ContainsFunc(g.promoWords, func(phrase string) bool { return hasPhrase(body, phrase) })
	var out []*gundamCard
	for _, candidate := range named {
		spelled := slices.ContainsFunc(g.setPhrases[candidate.set], func(phrase string) bool { return hasPhrase(body, phrase) })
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

// spellsLabel takes the words of a product's label out of a title's words,
// leaving a gap for each, and answers what is left, how many it took out,
// and whether the title spells the label whole: every word of it but those
// a title may leave out (OptionalVariantWords) and a year the row is dated
// to.
func (g *Gundam) spellsLabel(candidate *gundamCard, fields []string, years yearSpan) ([]string, int, bool) {
	spelled := 0
	for _, word := range candidate.variant {
		at := slices.Index(fields, word)
		switch {
		case at >= 0:
			fields[at] = gap
			spelled++
		case g.optional[word] || datedTo(word, years):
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
// the site's own resolution.
func (g *Gundam) resolve(verdict Verdict, number, body string, years yearSpan) Verdict {
	if number == "" {
		verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
		return verdict
	}
	named, partly := g.named(number, body)
	if len(named) == 0 {
		verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
		return verdict
	}
	inSet := g.inNamedSet(named, body, years)
	if len(inSet) == 0 {
		verdict.Status, verdict.Reason = Rejected, ReasonNoSetOverlap
		return verdict
	}
	verdict.Method, verdict.Score = methodNumberNameSet, 1
	if _, bare := g.numberKey(number); bare {
		// Digits alone name a card only where one card number of the set
		// has them and the name.
		for _, inOneSet := range gundamBySet(inSet) {
			if len(gundamNumbersOf(inOneSet)) > 1 {
				return refused(verdict, ReasonSeveralCards, inOneSet)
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
		return refused(verdict, ReasonYear, inSet)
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
		return refused(verdict, ReasonVariant, ofYear)
	case len(explained) > 1:
		return refused(verdict, ReasonSeveralCards, explained)
	case len(explained) == 0:
		return refused(verdict, ReasonUnexplained, titled)
	}
	chosen := explained[0]
	if chosen.product == 0 {
		// The title names a printing TCGplayer does not sell: there is no
		// product to file it under, and its siblings are other products.
		verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
		return verdict
	}
	if unsettled := g.unsettled(chosen, named); unsettled != nil {
		return refused(verdict, ReasonVariant, unsettled)
	}
	if partly {
		if fitting := g.siblings(chosen, body, years); fitting != nil {
			return refused(verdict, ReasonSeveralCards, append(fitting, chosen))
		}
	}
	if rival := g.rivals(chosen, ofYear, body, years); rival != nil {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonVariant, gundamProducts(append(rival, chosen))
		return verdict
	}
	return g.printed(verdict, chosen, printings[chosen])
}

// refused answers the verdict for a row the products given leave
// unsettled: Ambiguous for the reason, listing them, or Unmatched no_card
// where none of them is a product TCGplayer sells, as there is then no
// product to list.
func refused(verdict Verdict, reason string, cards []*gundamCard) Verdict {
	candidates := gundamProducts(cards)
	if len(candidates) == 0 {
		verdict.Status, verdict.Reason, verdict.Candidates = Unmatched, ReasonNoCard, nil
		return verdict
	}
	verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, reason, candidates
	return verdict
}

// depicts reports whether a title's leftover words may be the subject a
// product's art depicts: a card of a generic name (GenericNames: "Resource",
// "EX Base") whose number holds that one product, so the words choose
// nothing, and the words together one unit's or pilot's whole name, weak
// words aside (names: "Duo Maxwell", "Deathscythe" of "Gundam
// Deathscythe"), that is not made of colour, finish or form words alone
// (SubjectVariantWords: "Red" of "Red Gundam"). Where the houses' titles
// settle the subject of the number's art (KnownSubjects), the words must
// name it. Anything else ("Duo Maxwell Gold", "Duo", "Gold", "Proxy")
// refuses as it would on any card.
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
// name that the title would name too if the card's name lent them its
// words: "1st Anniversary Event Striker Pack" spells the "1st Anniversary
// Event Pack" label with the card's own "Pack", so it cannot tell that
// product from the "1st Anniversary Event" one. nil for none.
func (g *Gundam) rivals(chosen *gundamCard, ofYear []*gundamCard, body string, years yearSpan) []*gundamCard {
	var out []*gundamCard
	for _, other := range ofYear {
		if other == chosen || other.set != chosen.set || !other.tagged {
			continue
		}
		if _, _, fits := g.read(other, g.restOfSets(other, body), years); fits {
			out = append(out, other)
		}
	}
	return out
}

// unsettled answers the products a match the title does not settle is
// refused with, nil for a settled one:
//   - a serial-numbered product: the catalog states no print run, so the
//     title's cannot be told from another run's;
//   - a promotional product with no label beside labelled products of its
//     set, number and name: a promo with no label may be a label the
//     catalog lost.
func (g *Gundam) unsettled(chosen *gundamCard, named []*gundamCard) []*gundamCard {
	if slices.ContainsFunc(chosen.card.PromoTypes, func(tag string) bool { return slices.Contains(g.serialTags, tag) }) {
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

// rest answers a title's body without the card's name, or the words of it
// the body spells where it names the card by part of its name (partly),
// and without every phrase that names its set or a set its label names
// (restOfSets).
func (g *Gundam) rest(candidate *gundamCard, body string, partly bool) string {
	if !partly {
		return g.restOfSets(candidate, without(body, candidate.name))
	}
	fields := strings.Fields(body)
	for _, word := range strings.Fields(candidate.name) {
		if at := slices.Index(fields, word); at >= 0 {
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
	for _, phrase := range explained {
		for hasPhrase(rest, phrase) {
			rest = without(rest, phrase)
		}
	}
	return rest
}

// read reads what is left of a title's body for a product (rest): it fits
// when the title spells the product's label (labelled), every rarity word
// it carries is the product's rarity, an alternate-art word is said only of
// an alternate art's rarity, and a product of an alternate art's rarity
// with no label is named by a rarity or alternate-art word (silence names
// only the plain card). It answers the words the product, its label, its
// prize copy's words (WinnerWords), a printing word, its language and the
// harmless descriptions do not account for (and for a promotional product
// the promo words), and the printing a word names, "" for none.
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
	for _, phrase := range said {
		for hasPhrase(text, phrase) {
			text = without(text, phrase)
		}
	}
	rarityNamed := false
	for _, phrase := range sortedLongestFirst(g.rarities) {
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
		// A title that names no alternate art's rarity and no alternate art
		// names neither the alternate art nor, beside one, the plain card.
		// The houses leave the alternate art's "+" out often enough (a
		// "Steel Requiem Zaku II FZ" sold at the R+ copy's price), and write
		// the plain rarity of an alternate art: Alt describes its "Legend
		// Rare Gundam #GD01-001" as the LR++ parallel, and a Fanatics "LR
		// Gundam #GD01-001" slab reads "Legendary Rare+". So "LR", "Rare" or
		// "Common" says no more than silence does.
		return nil, "", false
	}
	printing := ""
	for _, phrase := range sortedLongestFirst(g.printings) {
		for hasPhrase(text, phrase) {
			printing = g.printings[phrase]
			text = without(text, phrase)
		}
	}
	for _, phrase := range sortedLongestFirst(g.languages) {
		for g.languages[phrase] == candidate.card.Language && hasPhrase(text, phrase) {
			text = without(text, phrase)
		}
	}
	for _, phrase := range g.harmless {
		for hasPhrase(text, phrase) {
			text = without(text, phrase)
		}
	}
	return slices.DeleteFunc(strings.Fields(text), func(word string) bool { return word == gap }), printing, true
}

// soleWinner reports whether a product is the prize copy a promotion's
// winner words name (WinnerWords): of that promo type, the only one of it
// under its number, and of WinnerRarity. This rests on the catalog holding
// one Newtype Challenge product per number, that mission's Legend Rare, and
// on the stored prices: the "Winner Prize" titles sold for $979-7,500
// against $8-344 for the set's copies. GD01-088's Newtype Challenge copy
// is an Uncommon the stored titles call the "Top 8 Prize", and stays
// unnamed by "Winner".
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

// printed answers the verdict for the product chosen: its one printing, or
// the one the title's printing word names, resolved through the site's own
// call.
func (g *Gundam) printed(verdict Verdict, chosen *gundamCard, printing string) Verdict {
	var options []matcher.Finish
	for _, finish := range printingsOf(chosen.card) {
		if printing == "" || finish.TCGplayer == printing {
			options = append(options, finish)
		}
	}
	if len(options) != 1 {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonPrinting, []int64{chosen.product}
		return verdict
	}
	finish := options[0]
	// The site resolves a stored match with this very call; a printing it
	// cannot resolve, or resolves to another printing, must not be stored.
	cardID, err := g.backend.Match(&matcher.InputCard{
		ID:     strconv.FormatInt(chosen.product, 10),
		Finish: finish.TCGplayer,
		Foil:   finish.TCGplayer != finishNormal,
	})
	if err != nil || cardID == "" || cardID != chosen.card.FoilUUIDs[finish.Slug] {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonPrinting, []int64{chosen.product}
		return verdict
	}
	verdict.Status = Matched
	verdict.ProductID, verdict.Printing, verdict.CardID = chosen.product, finish.TCGplayer, cardID
	return verdict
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
		if number := numberWords(candidate.card.Number); !slices.Contains(out, number) {
			out = append(out, number)
		}
	}
	return out
}

// gundamProducts answers the distinct TCGplayer products of the cards
// given, sorted; a printing TCGplayer does not sell has none to list.
func gundamProducts(cards []*gundamCard) []int64 {
	var out []int64
	for _, candidate := range cards {
		if candidate.product != 0 && !slices.Contains(out, candidate.product) {
			out = append(out, candidate.product)
		}
	}
	slices.Sort(out)
	return out
}
