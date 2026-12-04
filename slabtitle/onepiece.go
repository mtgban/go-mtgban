package slabtitle

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/onepiece"
)

// The One Piece Card Game catalog sells one card number as many products:
// the set's own card, its parallel (the houses' "Alternate Art"), a manga
// or SP copy in a later set, a reprint in a premium booster, and promos
// handed out under labels ("Gift Collection 2023", "Pre-Release Winner").
// The number finds the card; the set the title names, its variant words and
// the labels it spells pick the product, and every word of the title must
// be the product's, its set's, its label's, or a harmless description.

const (
	// A set a title names came out within this many years of the title's.
	onePieceYearsApart = 1
	// The date a promotion ran is stamped as a tag in the backend: the bare
	// year for a date on the first of January, else the month and year.
	firstOfJanuary = "01-01"
)

var (
	// A set code a title can write: "OP01", "ST-01", "PRB-01", "EB01",
	// "OP14-EB04". Codes of the sets that hold copies of others' cards
	// ("OP02-PRE", "OP-PR") are not written by the houses.
	reOnePieceCode = regexp.MustCompile(`^([A-Z]+)-?([0-9]+)(?:-([A-Z]+)([0-9]+))?$`)
	// A set name's leading code: "ST-01: Starter Deck 1 Straw Hat Crew".
	reOnePieceSetCode = regexp.MustCompile(`^[A-Z]+-?[0-9]+:\s+`)
	// A release event's set name: "Two Legends Release Event Cards",
	// "Emperors in the New World Release Event Cards (2nd Anniversary
	// Tournament)".
	reReleaseEvent = regexp.MustCompile(`^(.+) Release Event Cards(?: \((.+)\))?$`)
	// An anniversary tournament's set named "X: Y Cards", rewritten as the
	// release event's "X Release Event Cards (Y)": "Emperors in the New
	// World: 2nd Anniversary Tournament Cards".
	reAnniversaryCards = regexp.MustCompile(`^(.+): ([0-9]+(?:st|nd|rd|th) Anniversary Tournament) Cards$`)
	// The card's own digits at the end of its number: the "016" of
	// "OP01-016", the "025" of "P-025".
	reCardDigits = regexp.MustCompile(`-([0-9]+)$`)
	// The years a title opens with, one or a span: "2022", "2022-23".
	reYearSpan = regexp.MustCompile(`^\s*((?:19|20)[0-9]{2})(?:-((?:19|20)?[0-9]{2}))?\b`)
)

// onePieceWords is data/onepiece_words.json.
type onePieceWords struct {
	// OptionalSetPhrases are parts of a set's name a title may leave out:
	// the "Extra Booster" of "Extra Booster: Memorial Collection".
	OptionalSetPhrases []string `json:"optional_set_phrases"`
	// DeckWords open the names of the sets that number their decks
	// ("Starter Deck 29 Egghead"): the houses leave the number out.
	DeckWords []string `json:"deck_words"`
	// SetWords are words a title names a set by that its name does not
	// give, by set code: a promo's title says "Promo" where a set card's
	// names its set.
	SetWords map[string][]string `json:"set_words"`
	// Variants are the houses' words for the catalog's variant tags.
	Variants []struct {
		// Phrases are the words a title names the variant by.
		Phrases []string `json:"phrases"`
		// Tags are the catalog's tags for it: a product the phrase names
		// carries one of them.
		Tags []string `json:"tags"`
		// Covers are tags the phrase also accounts for on a product that
		// carries one of Tags: the catalog's "Parallel Manga Alternate Art"
		// is a manga copy, and the houses' "Manga" says all of it.
		Covers []string `json:"covers"`
		// SetTags are tags the phrase names in one set only, by set code:
		// Carrying On His Will's "Super Alternate Art" is the houses'
		// "Manga" there and nowhere else.
		SetTags map[string][]string `json:"set_tags"`
	} `json:"variants"`
	// PromoArtPhrases are variant phrases a house writes on a promo whose
	// label it names, of the promo's own art ("Illustration Box Vol. 1 Alt
	// Art"): they name no copy where no copy of the promotion set carries
	// their tags.
	PromoArtPhrases []string `json:"promo_art_phrases"`
	// PartLabel is what a label named in part may leave unsaid.
	PartLabel struct {
		// SpecialPatterns are regular expressions for a tag that says who got
		// the card or what makes the copy special (a winner, a placing, a
		// stamp, gold), matched against the whole tag: such a tag is never
		// left unsaid, and a sibling whose label is another's with such tags
		// more is a copy the title is silent on.
		SpecialPatterns []string `json:"special_patterns"`
		// SpecialCopies are a promotion's special copies the catalog slices
		// otherwise than with a special tag more: the copy carrying Copy
		// beside the one carrying Of, the rest of their labels alike unless
		// AnyRest.
		SpecialCopies []struct {
			Of   []string `json:"of"`
			Copy []string `json:"copy"`
			// AnyRest: the rest of the two labels need not match, as the
			// catalog spells them apart (the CS Top Player Pack's seasons).
			AnyRest bool `json:"any_rest"`
		} `json:"special_copies"`
		// Excusable are the descriptive tags a title may leave unsaid, each
		// only where the title names the tags With beside it.
		Excusable []struct {
			Tags []string `json:"tags"`
			With []string `json:"with"`
		} `json:"excusable"`
	} `json:"part_label"`
	// Rarities maps a house's rarity word to the catalog's rarity: it
	// explains a title's word only on a card of that rarity.
	Rarities map[string]string `json:"rarities"`
	// Languages maps a language word to the language the catalog states.
	Languages map[string]string `json:"languages"`
	// Printings maps a finish word to the TCGplayer printing it names.
	Printings map[string]string `json:"printings"`
	// HarmlessWords describe any card and make it no other product.
	HarmlessWords []string `json:"harmless_words"`
	// PostErrata are the words that say a copy is not the pre-errata
	// printing ("Errata"), and the tag that printing carries.
	PostErrata struct {
		Words []string `json:"words"`
		Tag   string   `json:"tag"`
	} `json:"post_errata"`
	// NotThePlainCard are words for a copy the catalog never sells as a
	// product of its own: a prize stamp, a signature, an error.
	NotThePlainCard []string `json:"not_the_plain_card"`
	// SerialPatterns are regular expressions for a serial number ("670/1000",
	// "(#0983/1065)", "/2700"), which a title is read as saying SerialWord
	// for: a variant phrase, so only a serial-numbered product is named.
	SerialPatterns []string `json:"serial_patterns"`
	SerialWord     string   `json:"serial_word"`
	// GraderWordsInNames are words of a promo's label that hold a grader's
	// name: the "PSA" of "PSA Magazine Exclusive" is no slab. The catalog's
	// card names that hold one ("Portgas.D.Ace") are added to them.
	GraderWordsInNames []string `json:"grader_words_in_names"`
}

// onePieceRejects is data/onepiece_rejects.json, read as pokemonRejects is.
type onePieceRejects struct {
	// Phrases are words for a product that is no single card of the game:
	// sealed product, a lot, a comic, another game.
	Phrases []string `json:"phrases"`
	// Patterns are regular expressions, read without regard to case, for a
	// lot of several cards ("(24 Packs)", "Collection (10").
	Patterns []string `json:"patterns"`
	// NotCardNumbersAfter are words after which a "#" number is no card's
	// ("Legacy #1458", "Pop #3").
	NotCardNumbersAfter []string `json:"not_card_numbers_after"`
}

// onePieceVariant is one variant phrase, spelled by words.
type onePieceVariant struct {
	// phrase is the house's words, spelled by words.
	phrase string
	// tags are the catalog tags the phrase names, one of which a product it
	// names carries; covers are tags it also accounts for; setTags are tags
	// it names in one set only (Variants).
	tags, covers []string
	setTags      map[string][]string
}

// tagsFor answers the tags a variant phrase names on a product of a set.
func (variant onePieceVariant) tagsFor(set string) []string {
	return slices.Concat(variant.tags, variant.setTags[set])
}

// onePieceCard is one catalog product, indexed for title matching.
type onePieceCard struct {
	card *matcher.Card
	// name is the card's name as words.
	name string
	// set is the set's code, and setYear the year it came out.
	set     string
	setYear int
	// promoSet is whether the set hands its cards out (One Piece Promotion
	// Cards, the pre-release sets) rather than sells them in packs.
	promoSet bool
	// product is the TCGplayer product, 0 for a printing TCGplayer does not
	// sell: such a product can be named but never matched.
	product int64
	// digits are the card's own digits, without their padding zeros.
	digits string
	// dateTag is the tag the date a promotion ran makes, and dateYear its
	// year; "" and 0 for a card with no such date.
	dateTag  string
	dateYear int
}

// OnePiece matches graded-card titles to the One Piece Card Game catalog.
type OnePiece struct {
	// backend is the catalog, and the site's own resolution of a match.
	backend *matcher.Backend
	// byNumber indexes the cards by their number spelled by letters and
	// digits ("op01016"), byDigits by their own digits ("16").
	byNumber, byDigits map[string][]*onePieceCard
	// setPhrases are the ways a title names each set, by code.
	setPhrases map[string][]string
	// setYears are the years the sets came out, by code spelled by letters
	// and digits ("st10" of "ST-10"): the set a card number opens with.
	setYears map[string]int
	// aliases rewrite a house's wording into the catalog's.
	aliases []alias
	// variants are the variant phrases, longest first.
	variants []onePieceVariant
	// governed are the tags the variant phrases speak for; every other tag
	// is named by its own words.
	governed map[string]bool
	// rarities, languages and printings map a house's word, spelled by
	// words, to the catalog's rarity, language and TCGplayer printing.
	rarities, languages, printings map[string]string
	// harmless are words that describe any card; oddities name a copy the
	// catalog never sells (NotThePlainCard); rejects name no single card.
	harmless, oddities, rejects []string
	// lots are the reject patterns, serials the serial number patterns,
	// and serialWord the word a serial number is read as.
	lots, serials []*regexp.Regexp
	serialWord    string
	// notNumbered are the words after which a "#" number is no card's.
	notNumbered []string
	// graderWords are the card and set names and label words that hold a
	// grader's name, as patterns.
	graderWords []*regexp.Regexp
	// deckNumber finds a deck's number in a set's name (DeckWords).
	deckNumber *regexp.Regexp
	// grades are the grade words a title's tail is read without.
	grades gradeWords
	// postErrata are the words that say a copy is not the pre-errata
	// printing, which carries preErrataTag.
	postErrata   []string
	preErrataTag string
	// promoArt are the PromoArtPhrases, spelled by words.
	promoArt []string
	// specialTags, specialCopies and excusable are PartLabel's.
	specialTags   []*regexp.Regexp
	specialCopies []specialCopy
	excusable     []partLabelTags
}

// specialCopy is a promotion's special copy sliced otherwise: the copy
// carrying copy beside the one carrying of (SpecialCopies).
type specialCopy struct {
	of, copy []string
	anyRest  bool
}

// partLabelTags are tags a label named in part may leave unsaid, where the
// title names the tags with them.
type partLabelTags struct {
	tags, with []string
}

// NewOnePiece indexes the backend's cards by number, those TCGplayer does
// not sell included, and loads the aliases, reject phrases and word lists.
func NewOnePiece(b *matcher.Backend) (*OnePiece, error) {
	o := &OnePiece{
		backend:    b,
		byNumber:   map[string][]*onePieceCard{},
		byDigits:   map[string][]*onePieceCard{},
		setPhrases: map[string][]string{},
		setYears:   map[string]int{},
		governed:   map[string]bool{},
		rarities:   map[string]string{},
		languages:  map[string]string{},
		printings:  map[string]string{},
	}
	err := readData("data/onepiece_aliases.json", &o.aliases)
	if err != nil {
		return nil, err
	}
	for i := range o.aliases {
		o.aliases[i].From, o.aliases[i].To = words(o.aliases[i].From), words(o.aliases[i].To)
	}
	var rejects onePieceRejects
	err = readData("data/onepiece_rejects.json", &rejects)
	if err != nil {
		return nil, err
	}
	o.rejects = phrases(rejects.Phrases)
	o.notNumbered = phrases(rejects.NotCardNumbersAfter)
	o.lots, err = compileAll("data/onepiece_rejects.json", rejects.Patterns)
	if err != nil {
		return nil, err
	}
	var vocabulary onePieceWords
	err = readData("data/onepiece_words.json", &vocabulary)
	if err != nil {
		return nil, err
	}
	o.serials, err = compileAll("data/onepiece_words.json", vocabulary.SerialPatterns)
	if err != nil {
		return nil, err
	}
	o.serialWord = words(vocabulary.SerialWord)
	o.grades, err = readGradeWords()
	if err != nil {
		return nil, err
	}
	var decks []string
	for _, deck := range phrases(vocabulary.DeckWords) {
		decks = append(decks, regexp.QuoteMeta(deck))
	}
	o.deckNumber = regexp.MustCompile(`^((?:` + strings.Join(decks, "|") + `)) [0-9]+ `)
	for _, variant := range vocabulary.Variants {
		for _, phrase := range variant.Phrases {
			o.variants = append(o.variants, onePieceVariant{words(phrase), variant.Tags, variant.Covers, variant.SetTags})
		}
		for _, tag := range slices.Concat(variant.Tags, variant.Covers) {
			o.governed[tag] = true
		}
		for _, tags := range variant.SetTags {
			for _, tag := range tags {
				o.governed[tag] = true
			}
		}
	}
	slices.SortStableFunc(o.variants, func(a, b onePieceVariant) int { return len(b.phrase) - len(a.phrase) })
	for phrase, rarity := range vocabulary.Rarities {
		o.rarities[words(phrase)] = matcher.RarityName(rarity)
	}
	for phrase, language := range vocabulary.Languages {
		o.languages[words(phrase)] = language
	}
	for phrase, printing := range vocabulary.Printings {
		o.printings[words(phrase)] = printing
	}
	o.harmless = phrases(vocabulary.HarmlessWords)
	o.promoArt = phrases(vocabulary.PromoArtPhrases)
	for _, pattern := range vocabulary.PartLabel.SpecialPatterns {
		compiled, err := regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("data/onepiece_words.json: special_patterns: %w", err)
		}
		o.specialTags = append(o.specialTags, compiled)
	}
	if len(o.specialTags) == 0 {
		return nil, errors.New("data/onepiece_words.json: no special_patterns")
	}
	for _, entry := range vocabulary.PartLabel.SpecialCopies {
		o.specialCopies = append(o.specialCopies, specialCopy{entry.Of, entry.Copy, entry.AnyRest})
	}
	for _, entry := range vocabulary.PartLabel.Excusable {
		o.excusable = append(o.excusable, partLabelTags{entry.Tags, entry.With})
	}
	o.postErrata, o.preErrataTag = phrases(vocabulary.PostErrata.Words), vocabulary.PostErrata.Tag
	o.oddities = phrases(vocabulary.NotThePlainCard)
	graderWords := map[string]bool{}
	for _, kind := range vocabulary.GraderWordsInNames {
		graderWords[words(kind)] = true
	}
	optional := phrases(vocabulary.OptionalSetPhrases)

	for _, code := range b.GetAllSets() {
		set, err := b.GetSet(code)
		if err != nil {
			return nil, fmt.Errorf("set %s: %w", code, err)
		}
		o.addSet(set, optional, phrases(vocabulary.SetWords[code]))
		setYear := 0
		if len(set.ReleaseDate) >= 4 {
			setYear, _ = strconv.Atoi(set.ReleaseDate[:4])
		}
		o.addSetYear(code, setYear)
		for _, phrase := range o.setPhrases[code] {
			if holdsGrader(phrase) {
				graderWords[phrase] = true
			}
		}
		for i := range set.Cards {
			o.addCard(&set.Cards[i], code, setYear, set.Type == setTypePromo)
			if holdsGrader(words(set.Cards[i].Name)) {
				graderWords[words(set.Cards[i].Name)] = true
			}
		}
	}
	for _, phrase := range slices.Sorted(maps.Keys(graderWords)) {
		// The words may be written with any marks between: "Portgas D. Ace"
		// and "Portgas.D.Ace" are one name, and "Ace & Newgate" is "ace and
		// newgate" by words.
		var spelled []string
		for _, word := range strings.Fields(phrase) {
			if word == "and" {
				word = "(?:and|&)"
			}
			spelled = append(spelled, word)
		}
		pattern := `(?i)\b` + strings.Join(spelled, `\W+`) + `\b`
		o.graderWords = append(o.graderWords, regexp.MustCompile(pattern))
	}
	return o, nil
}

// holdsGrader reports whether a name, spelled by words, holds a word that
// is a grader's: the "Ace" of "Portgas.D.Ace" or of "Starter Deck 22 Ace &
// Newgate" is no ACE slab.
func holdsGrader(name string) bool {
	return slices.ContainsFunc(strings.Fields(name), reIsGrader.MatchString)
}

// compileAll compiles a data file's patterns, read without regard to case.
func compileAll(file string, patterns []string) ([]*regexp.Regexp, error) {
	var out []*regexp.Regexp
	for _, pattern := range patterns {
		compiled, err := regexp.Compile("(?i)" + pattern)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		out = append(out, compiled)
	}
	return out, nil
}

// addSet lists the ways a title names a set: each of its names (setNames),
// with and without the optional phrases (left out one at a time) and a
// deck's number (DeckWords), the code as the houses write it ("OP01",
// "OP-01", "OP14" of "OP14-EB04"), and the set's words from the data
// (SetWords).
func (o *OnePiece) addSet(set *matcher.Set, optional, setWords []string) {
	var named []string
	for _, name := range setNames(set.Name) {
		named = append(named, name)
		// Each optional phrase is left out in turn, the longest first, and
		// every name on the way is one a title may spell.
		short := name
		for _, phrase := range optional {
			short = strings.Join(slices.DeleteFunc(strings.Fields(without(short, phrase)), func(w string) bool { return w == gap }), " ")
			if short != "" {
				named = append(named, short)
			}
		}
	}
	for _, spelled := range slices.Clone(named) {
		if o.deckNumber.MatchString(spelled) {
			named = append(named, o.deckNumber.ReplaceAllString(spelled, "$1 "))
		}
	}
	if code := reOnePieceCode.FindStringSubmatch(set.Code); code != nil {
		letters, digits := strings.ToLower(code[1]), code[2]
		written := []string{letters + digits, letters + " " + digits}
		if code[3] != "" {
			// "OP14-EB04" is written whole or by its first code alone.
			second := strings.ToLower(code[3]) + code[4]
			written = append(written, letters+digits+" "+second)
		}
		named = append(named, written...)
	}
	named = append(named, setWords...)
	slices.SortStableFunc(named, func(a, b string) int { return len(b) - len(a) })
	o.setPhrases[set.Code] = slices.Compact(named)
}

// setNames answers a set's names by words, without the leading code: the
// catalog's, with "X Pre-Release Cards" and "X: Y Cards" read as "X Release
// Event Cards" and "X Release Event Cards (Y)" (matcher/onepiece's
// ReleaseEventName, reAnniversaryCards), and for a release event's set the
// names the houses write, "X Pre-Release Cards" for "X Release Event Cards",
// and "X Y Cards" and "Y" for "X Release Event Cards (Y)".
func setNames(catalog string) []string {
	name := onepiece.ReleaseEventName(reOnePieceSetCode.ReplaceAllString(catalog, ""))
	name = reAnniversaryCards.ReplaceAllString(name, "$1 Release Event Cards ($2)")
	names := []string{name}
	event := reReleaseEvent.FindStringSubmatch(name)
	if event == nil {
		return []string{words(name)}
	}
	if event[2] == "" {
		names = append(names, event[1]+" Pre-Release Cards")
	} else {
		names = append(names, event[1]+" "+event[2]+" Cards", event[2])
	}
	for i := range names {
		names[i] = words(names[i])
	}
	return names
}

// addSetYear records the year a set came out under its code spelled by
// letters and digits, and for a two-part code ("OP14-EB04") under each part
// too, as the card numbers open with one of them ("OP14-119", "EB04-061");
// a part two sets share keeps the earlier year.
func (o *OnePiece) addSetYear(code string, year int) {
	keys := []string{numberWords(code)}
	if parts := reOnePieceCode.FindStringSubmatch(code); parts != nil && parts[3] != "" {
		keys = append(keys, numberWords(parts[1]+parts[2]), numberWords(parts[3]+parts[4]))
	}
	for _, key := range keys {
		if known, seen := o.setYears[key]; !seen || (year != 0 && (known == 0 || year < known)) {
			o.setYears[key] = year
		}
	}
}

// addCard indexes one product under its number and its own digits.
func (o *OnePiece) addCard(card *matcher.Card, code string, setYear int, promoSet bool) {
	number := numberWords(card.Number)
	if number == "" {
		return
	}
	product, _ := strconv.ParseInt(card.Identifiers[idTCGplayerProduct], 10, 64)
	indexed := &onePieceCard{
		card:     card,
		name:     words(card.Name),
		set:      code,
		setYear:  setYear,
		promoSet: promoSet,
		product:  product,
	}
	if digits := reCardDigits.FindStringSubmatch(card.Number); digits != nil {
		indexed.digits = strings.TrimLeft(digits[1], "0")
	}
	indexed.dateTag, indexed.dateYear = dateTagOf(card.OriginalReleaseDate)
	o.byNumber[number] = append(o.byNumber[number], indexed)
	if indexed.digits != "" {
		o.byDigits[indexed.digits] = append(o.byDigits[indexed.digits], indexed)
	}
}

// dateTagOf answers the tag the backend makes of the date a promotion ran,
// and its year: "2023" for 2023-01-01, "march2026" for 2026-03-01.
func dateTagOf(date string) (string, int) {
	if len(date) != len("2006-01-02") {
		return "", 0
	}
	year, err := strconv.Atoi(date[:4])
	if err != nil {
		return "", 0
	}
	if date[5:] == firstOfJanuary {
		return date[:4], year
	}
	month, err := strconv.Atoi(date[5:7])
	if err != nil || month < 1 || month > 12 {
		return "", 0
	}
	return matcher.PromoTypeSlug(time.Month(month).String() + date[:4]), year
}

// numberWords spells a card number by its letters and digits, lower case:
// "OP01-016" and "OP01016" are both "op01016".
func numberWords(number string) string {
	return matcher.PromoTypeSlug(number)
}

// Match finds the product and printing a row's title names. A title that
// names another language than English is refused for it whatever else
// refuses it, unless the catalog sells the product it names in that
// language (inLanguage).
func (o *OnePiece) Match(row Row) Verdict {
	title, serial := o.unserialed(row.Title)
	whole := words(title)
	language := o.languageOf(whole)
	refuse := func(reason string) Verdict {
		if language != "" {
			reason = ReasonLanguage
		}
		return Verdict{Status: Rejected, Reason: reason}
	}
	if o.notACard(title, whole) {
		return refuse(ReasonNonSetProduct)
	}
	for _, phrase := range o.oddities {
		if hasPhrase(whole, phrase) {
			return refuse(ReasonVariant)
		}
	}
	parsed := o.parse(title)
	verdict, reason := readSlab(row, parsed)
	if reason != "" {
		return refuse(reason)
	}
	if o.grades.alters(whole) {
		// An altered card is not the card, whatever its grade.
		return refuse(ReasonVariant)
	}

	// The words after the grade are the title's as much as those before.
	body := o.readBody(parsed.Body + " " + o.grades.tailWords(parsed.Tail, parsed.Score, verdict.Grade))
	if serial {
		body += " " + o.serialWord
	}
	years := yearsOf(row.Year, title)
	titled, stated := parsed.Number, readNumber(row.Number)
	number := titled
	switch {
	case titled == "" || (stated != "" && len(o.pool(titled)) == 0):
		// The title carries no number, or one that names no card at all
		// ("#OP13", a set's code cut short): the house's stated number is
		// the one read. A title number that names another card than the
		// stated one is a disagreement, below.
		number = stated
	case stated != "" && !sameCardNumber(titled, stated):
		verdict.Status, verdict.Reason = Ambiguous, ReasonNumberMismatch
		verdict.Candidates = candidatesOf(o.resolveRef(verdict, titled, body, years, language),
			o.resolveRef(verdict, stated, body, years, language))
		return o.inLanguage(verdict, language)
	}
	return o.inLanguage(o.resolve(verdict, number, body, years, language), language)
}

// notACard reports whether a title, as written and spelled by words, is
// for something other than one card: sealed product, a lot of several
// cards, a comic, another game.
func (o *OnePiece) notACard(title, whole string) bool {
	for _, phrase := range o.rejects {
		if hasPhrase(whole, phrase) {
			return true
		}
	}
	spaced := reSpaces.ReplaceAllString(title, " ")
	for _, lot := range o.lots {
		if lot.MatchString(spaced) {
			return true
		}
	}
	return o.listsCards(title)
}

// inLanguage answers a verdict for a title that names another language than
// English: a product the catalog sells in that language is the match, and
// anything else is the language's refusal.
func (o *OnePiece) inLanguage(verdict Verdict, language string) Verdict {
	if language == "" || verdict.Status == Matched {
		return verdict
	}
	return Verdict{Status: Rejected, Reason: ReasonLanguage, Grader: verdict.Grader, Grade: verdict.Grade, GradeLabel: verdict.GradeLabel}
}

// resolveRef is resolve, answered by reference for candidatesOf.
func (o *OnePiece) resolveRef(verdict Verdict, number, body string, years yearSpan, language string) *Verdict {
	resolved := o.resolve(verdict, number, body, years, language)
	return &resolved
}

// yearSpan is the years a row is dated to, from and to; zero when it is
// dated to none.
type yearSpan struct{ from, to int }

// yearsOf answers the years a row is dated to: the year the house states
// where it is one a title could open with, else the year or span the title
// opens with ("2022-23" is 2022 to 2023).
func yearsOf(stated int, title string) yearSpan {
	if stated >= minYear && stated <= maxYear {
		return yearSpan{stated, stated}
	}
	found := reYearSpan.FindStringSubmatch(title)
	if found == nil {
		return yearSpan{}
	}
	from, _ := strconv.Atoi(found[1])
	to := from
	if found[2] != "" {
		end := found[2]
		if len(end) == 2 {
			end = found[1][:2] + end
		}
		to, _ = strconv.Atoi(end)
	}
	if to < from {
		to = from
	}
	return yearSpan{from, to}
}

// near reports whether a year is within some years of the span; a span of
// no years is near every year.
func (span yearSpan) near(year, apart int) bool {
	return span.from == 0 || (year >= span.from-apart && year <= span.to+apart)
}

// sameCardNumber reports whether two numbers a row carries are one: equal
// spelled by letters and digits, the same digits however padded ("5" and
// "005"), or one of them only the other's own digits ("016" of
// "OP01-016").
func sameCardNumber(a, b string) bool {
	a, b = numberWords(a), numberWords(b)
	if a == b {
		return true
	}
	if digitsOnly(a) && digitsOnly(b) {
		return strings.TrimLeft(a, "0") == strings.TrimLeft(b, "0")
	}
	if digitsOnly(a) == digitsOnly(b) {
		return false
	}
	if digitsOnly(b) {
		a, b = b, a
	}
	return strings.TrimLeft(a, "0") == strings.TrimLeft(trailingDigits(b), "0")
}

// trailingDigits answers the digits a number spelled by letters and digits
// ends with, after its set's: the "016" of "op01016".
func trailingDigits(number string) string {
	at := strings.LastIndexFunc(number, func(r rune) bool { return r < '0' || r > '9' })
	run := number[at+1:]
	if len(run) > 3 {
		return run[len(run)-3:]
	}
	return run
}

// unserialed takes a serial number out of a title ("670/1000",
// "(#0983/1065)", "/2700") and reports whether it carried one.
func (o *OnePiece) unserialed(title string) (string, bool) {
	graded := len(title)
	if graders := reGrader.FindAllStringIndex(o.joinGraderWords(title), -1); len(graders) > 0 {
		graded = graders[len(graders)-1][0]
	}
	serial := false
	for _, pattern := range o.serials {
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

// isSerial reports whether a fraction a serial pattern found is a serial
// number: a run alone ("/2700"), or a whole number no larger than its run
// ("23/50", "1/1"). Before the grader a season stands there, two two-digit
// years one apart ("23/24"), and is no serial; after it, it is one.
func isSerial(number, run string, afterGrader bool) bool {
	if number == "" {
		return true
	}
	n, err := strconv.Atoi(number)
	r, runErr := strconv.Atoi(run)
	if err != nil || runErr != nil || n > r {
		return false
	}
	season := len(number) == 2 && len(run) == 2 && r == n+1
	return !season || afterGrader
}

// parse reads a title as Parse does, with the card names and label words
// that hold a grader's name joined so the grader is not read out of them.
func (o *OnePiece) parse(title string) Parsed {
	return Parse(o.joinGraderWords(title))
}

// joinGraderWords joins the words of the names and labels that hold a
// grader's name (graderWords), so no grader is read out of them.
func (o *OnePiece) joinGraderWords(title string) string {
	for _, kind := range o.graderWords {
		title = kind.ReplaceAllStringFunc(title, func(found string) string {
			return strings.Join(strings.Fields(found), "-")
		})
	}
	return title
}

// languageOf answers the language other than English a title names, "" for
// none.
func (o *OnePiece) languageOf(whole string) string {
	for _, phrase := range slices.Sorted(maps.Keys(o.languages)) {
		if o.languages[phrase] != languageEnglish && hasPhrase(whole, phrase) {
			return o.languages[phrase]
		}
	}
	return ""
}

// listsCards reports whether a title carries two or more different numbers
// marked with "#": a lot of several cards. A number after a word in
// NotCardNumbersAfter is no card's.
func (o *OnePiece) listsCards(title string) bool {
	numbers := map[string]bool{}
	for _, found := range reNumber.FindAllStringSubmatchIndex(title, -1) {
		number := strings.TrimRight(title[found[2]:found[3]], ".-_/")
		if !strings.ContainsAny(number, "0123456789") {
			continue
		}
		before := strings.Fields(words(title[:found[0]]))
		if len(before) > 0 && slices.Contains(o.notNumbered, before[len(before)-1]) {
			continue
		}
		numbers[numberWords(number)] = true
	}
	return len(numbers) > 1
}

// readBody spells a title's body the way the gates read it: by words, its
// "#number" taken out and the aliases applied, in their order.
func (o *OnePiece) readBody(raw string) string {
	body := words(reNumber.ReplaceAllString(raw, " "))
	for _, rewrite := range o.aliases {
		// An alias that writes more than it reads is not applied to a body
		// that already spells what it writes, as Pokemon's are not.
		written := hasPhrase(body, rewrite.To) && !hasPhrase(rewrite.From, rewrite.To)
		if hasPhrase(body, rewrite.From) && !written {
			body = strings.TrimSpace(strings.Replace(" "+body+" ", " "+rewrite.From+" ", " "+rewrite.To+" ", 1))
		}
	}
	return body
}

// named answers the products a number and a title's body name: those with
// the number whose name the body spells, a longer name winning over one
// inside it ("O-Nami" over "Nami"). A number of digits alone ("#016") is
// the card's own digits under any set's letters.
func (o *OnePiece) named(number, body string) []*onePieceCard {
	var named []*onePieceCard
	for _, candidate := range o.pool(number) {
		if hasPhrase(body, candidate.name) {
			named = append(named, candidate)
		}
	}
	return slices.DeleteFunc(slices.Clone(named), func(candidate *onePieceCard) bool {
		return slices.ContainsFunc(named, func(other *onePieceCard) bool {
			return other.name != candidate.name && hasPhrase(other.name, candidate.name)
		})
	})
}

// pool answers the products with a number, whatever their name: under its
// letters and digits, or under its own digits for a number of digits alone.
func (o *OnePiece) pool(number string) []*onePieceCard {
	key := numberWords(number)
	if digitsOnly(key) {
		return o.byDigits[strings.TrimLeft(key, "0")]
	}
	return o.byNumber[key]
}

// digitsOnly reports whether a number spelled by letters and digits has no
// letters: "016", not "op01016".
func digitsOnly(number string) bool {
	return number != "" && strings.Trim(number, "0123456789") == ""
}

// setNamed answers the phrase by which a title's body names a card's set,
// the longest it spells, "" when it names it by none.
func (o *OnePiece) setNamed(body string, candidate *onePieceCard) string {
	for _, phrase := range o.setPhrases[candidate.set] {
		if hasPhrase(body, phrase) {
			return phrase
		}
	}
	return ""
}

// inNamedSet keeps the products whose set the title names, a set named
// inside another's name losing to it ("Premium Booster The Best" to its
// "Vol. 2"). A promotion card is also named by its own label: a title that
// spells every tag of it the variant phrases do not speak for (sibling),
// and has one to spell, names "Gift Collection 2023" without saying
// "Promo". It answers the phrase naming each, "" for a label.
func (o *OnePiece) inNamedSet(named []*onePieceCard, body string, sibling []string) map[*onePieceCard]string {
	spelled := map[*onePieceCard]string{}
	for _, candidate := range named {
		if phrase := o.setNamed(body, candidate); phrase != "" {
			spelled[candidate] = phrase
		} else if candidate.promoSet && o.labelled(candidate, sibling) {
			spelled[candidate] = ""
		}
	}
	out := map[*onePieceCard]string{}
	for candidate, phrase := range spelled {
		inside := false
		for other, longer := range spelled {
			if other.set != candidate.set && phrase != "" && longer != phrase && hasPhrase(longer, phrase) {
				inside = true
			}
		}
		if !inside {
			out[candidate] = phrase
		}
	}
	return out
}

// resolve finds the product and printing a number and a title's body name:
// the name, set, year, variant, leftover-words and printing gates, then the
// site's own resolution. language is the one the title names, "" for none.
func (o *OnePiece) resolve(verdict Verdict, number, body string, years yearSpan, language string) Verdict {
	if number == "" {
		verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
		return verdict
	}
	named := o.named(number, body)
	if len(named) == 0 {
		verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
		return verdict
	}
	sibling := o.siblingTags(named, body)
	promoArt := o.artOfPromo(named, sibling)
	if o.uncarried(named, body, sibling, promoArt) {
		verdict.Status, verdict.Reason = Rejected, ReasonVariant
		return verdict
	}
	inSet := o.inNamedSet(named, body, sibling)
	if len(inSet) == 0 {
		verdict.Status, verdict.Reason = Rejected, ReasonNoSetOverlap
		return verdict
	}
	verdict.Method, verdict.Score = methodNumberNameSet, 1
	if digitsOnly(numberWords(number)) {
		// Digits alone name a card only where one card of the set has them
		// and the name: PRB-02 holds Luffy as ST16-005 and as PRB02-005.
		for _, inOneSet := range bySet(slices.Collect(maps.Keys(inSet))) {
			if len(numbersOf(inOneSet)) > 1 {
				verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonSeveralCards, o.productsOf(inOneSet)
				return verdict
			}
		}
	}
	ofYear := map[*onePieceCard]string{}
	for candidate, phrase := range inSet {
		if o.ofYear(candidate, years) {
			ofYear[candidate] = phrase
		}
	}
	if len(ofYear) == 0 {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonYear, o.productsOf(slices.Collect(maps.Keys(inSet)))
		return verdict
	}
	// A label named in full is read first; one named in part only where
	// no product's label is named in full (titled).
	var kept []*onePieceCard
	inPart := false
	for _, part := range []bool{false, true} {
		inPart = part
		for candidate := range ofYear {
			if o.titled(candidate, o.rest(candidate, body, sibling), sibling, years, language, inPart, promoArt) {
				kept = append(kept, candidate)
			}
		}
		if len(kept) > 0 {
			break
		}
	}
	switch {
	case len(kept) == 0:
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonVariant, o.productsOf(slices.Collect(maps.Keys(ofYear)))
		return verdict
	case len(kept) > 1:
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonSeveralCards, o.productsOf(kept)
		return verdict
	}
	chosen := kept[0]
	if chosen.product == 0 {
		// The title names a printing TCGplayer does not sell: there is no
		// product to file it under, and its siblings are other products.
		verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
		return verdict
	}
	left, printing := o.unexplained(chosen, o.rest(chosen, body, sibling))
	if len(left) > 0 {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonUnexplained, []int64{chosen.product}
		return verdict
	}
	var said []string
	if inPart {
		// The tags the title named: its label words and the variant tags the
		// chosen copy carries, which titled held the title to name.
		said = slices.Concat(sibling, slices.DeleteFunc(o.labelOf(chosen), func(tag string) bool { return !o.governed[tag] }))
	}
	if refused := o.unsettled(chosen, named, o.saysPostErrata(body), said); refused != nil {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonVariant, o.productsOf(refused)
		return verdict
	}
	return o.printed(verdict, chosen, printing)
}

// unsettled answers the products a match the title does not settle is
// refused with, nil for a settled one:
//   - a serial-numbered product: the catalog states no print run, so the
//     title's cannot be told from another run's;
//   - a product with no label chosen beside other copies of its number in
//     its set (a parallel, a manga or SP copy, a pre-errata printing, those
//     TCGplayer does not sell included). A title that names no variant says
//     nothing of which copy it is: slab photos show such titles on the
//     parallel ("Romance Dawn #OP01-016 Nami" on a label reading "NAMI R
//     PAR"), and no rarity word, finish word ("Foil") or promo word tells
//     the copies apart. It is the plain card only where its set holds no
//     other copy of the number;
//   - a labelled product beside a copy of its number in its set that carries
//     its label and a tag more ("Finalist Ver.", "Winner", a pre-errata
//     printing, the manga copy beside an "Alternate Art"), which the title is
//     silent on: the houses leave those words off as they leave a variant
//     off;
//   - a label named in part (said holds the tags the title named) beside
//     another copy carrying every tag it named: the excused tags left unsaid
//     tell the two apart no more than the title does.
//
// A title that says the copy is not the pre-errata printing ("Errata")
// settles a sibling whose label word more is that printing's.
//
// A sibling counts as that copy also where the catalog slices its label
// otherwise: "Heroines Battle Winner Pack" is "Heroines Battle Pack" with a
// special tag more (moreBySpecial). And a promotion card's alternate art and
// its plain copy name neither, whatever the title says of the art: the
// houses write "Alt Art" on promos of their own art, so neither the words
// nor their absence is evidence (artCopyOf).
func (o *OnePiece) unsettled(chosen *onePieceCard, named []*onePieceCard, postErrata bool, said []string) []*onePieceCard {
	if slices.Contains(chosen.card.PromoTypes, o.serialTag()) {
		return []*onePieceCard{chosen}
	}
	label := o.labelOf(chosen)
	ofSet := slices.DeleteFunc(slices.Clone(named), func(other *onePieceCard) bool { return other.set != chosen.set })
	if len(label) == 0 {
		if len(ofSet) < 2 {
			return nil
		}
		return ofSet
	}
	refused := []*onePieceCard{chosen}
	for _, other := range ofSet {
		more := o.labelOf(other)
		if other == chosen || (postErrata && slices.Contains(more, o.preErrataTag)) {
			continue
		}
		superset := carriesTags(more, label) && !carriesTags(label, more)
		if superset || o.moreBySpecial(label, more) || (chosen.promoSet && o.artCopyOf(label, more)) || (len(said) > 0 && carriesTags(more, said)) {
			refused = append(refused, other)
		}
	}
	if len(refused) == 1 {
		return nil
	}
	return refused
}

// moreBySpecial reports whether another label is a special copy of a label
// the catalog slices otherwise (SpecialCopies: "tournamentpack vol5" and
// "winnerpack vol5"), tags compared in any order. A label with tags more
// ("cs eventpack finalist") is unsettled's superset.
func (o *OnePiece) moreBySpecial(label, more []string) bool {
	if sameTags(label, more) {
		return false
	}
	return slices.ContainsFunc(o.specialCopies, func(entry specialCopy) bool {
		if !carriesTags(label, entry.of) || !carriesTags(more, entry.copy) {
			return false
		}
		if entry.anyRest {
			// The rest of the labels are spelled apart (the seasons "2526"
			// and "25261"): any such copy beside a plain one refuses it.
			return !slices.ContainsFunc(label, o.special)
		}
		return sameTags(withoutTags(label, entry.of), withoutTags(more, entry.copy))
	})
}

// sameTags reports whether two labels hold the same tags, in any order.
func sameTags(a, b []string) bool {
	return carriesTags(a, b) && carriesTags(b, a)
}

// carriesTags reports whether a label holds every tag given.
func carriesTags(label, tags []string) bool {
	return !slices.ContainsFunc(tags, func(tag string) bool { return !slices.Contains(label, tag) })
}

// withoutTags answers a label without the tags given.
func withoutTags(label, tags []string) []string {
	return slices.DeleteFunc(slices.Clone(label), func(tag string) bool { return slices.Contains(tags, tag) })
}

// artCopyOf reports whether a label is another's with the promo-art
// phrases' tags more, or the other way round: a promotion card's plain copy
// and its alternate art ("Binder Set" and "Binder Set Alternate Art").
func (o *OnePiece) artCopyOf(label, other []string) bool {
	art := map[string]bool{}
	for _, variant := range o.variants {
		if slices.Contains(o.promoArt, variant.phrase) {
			for _, tag := range variant.tags {
				art[tag] = true
			}
		}
	}
	strip := func(tags []string) []string {
		return slices.DeleteFunc(slices.Clone(tags), func(tag string) bool { return art[tag] })
	}
	a, b := strip(label), strip(other)
	labelArt, otherArt := len(a) != len(label), len(b) != len(other)
	return labelArt != otherArt && slices.Equal(a, b)
}

// saysPostErrata reports whether a title's body says its copy is not the
// pre-errata printing (PostErrata); the words that spell that printing's
// own tag ("Pre-Errata") are not read for it.
func (o *OnePiece) saysPostErrata(body string) bool {
	body = unlabelled(body, []string{o.preErrataTag})
	return slices.ContainsFunc(o.postErrata, func(word string) bool { return hasPhrase(body, word) })
}

// labelOf answers a product's tags other than the date its promotion ran.
func (o *OnePiece) labelOf(candidate *onePieceCard) []string {
	return slices.DeleteFunc(slices.Clone(candidate.card.PromoTypes), func(tag string) bool { return tag == candidate.dateTag })
}

// serialTag answers the tag the serial word names (Variants).
func (o *OnePiece) serialTag() string {
	for _, variant := range o.variants {
		if variant.phrase == o.serialWord && len(variant.tags) > 0 {
			return variant.tags[0]
		}
	}
	return ""
}

// ofYear reports whether a product's set fits the years a row is dated to:
// an expansion within onePieceYearsApart of them; a promo not before the
// set its card number opens with came out (a promo is no older than its
// card). The date a promotion itself ran is read only where the catalog
// dates its label (titled).
func (o *OnePiece) ofYear(candidate *onePieceCard, years yearSpan) bool {
	if !candidate.promoSet {
		return candidate.setYear == 0 || years.near(candidate.setYear, onePieceYearsApart)
	}
	prefix, _, cut := strings.Cut(candidate.card.Number, "-")
	own := o.setYears[numberWords(prefix)]
	return !cut || own == 0 || years.from == 0 || years.to >= own
}

// bySet groups the products given by set, sets in code order.
func bySet(cards []*onePieceCard) [][]*onePieceCard {
	groups := map[string][]*onePieceCard{}
	for _, candidate := range cards {
		groups[candidate.set] = append(groups[candidate.set], candidate)
	}
	var out [][]*onePieceCard
	for _, set := range slices.Sorted(maps.Keys(groups)) {
		out = append(out, groups[set])
	}
	return out
}

// numbersOf answers the distinct card numbers of the products given.
func numbersOf(cards []*onePieceCard) []string {
	var out []string
	for _, candidate := range cards {
		if number := numberWords(candidate.card.Number); !slices.Contains(out, number) {
			out = append(out, number)
		}
	}
	return out
}

// rest answers a title's body without the card's name, the words that
// spell the sibling tags and every phrase that names its set ("OP05
// Awakening of the New Era" names it twice). The label goes before the set:
// "Promo Round 1 Promo" holds the promotion set's word inside the label's.
func (o *OnePiece) rest(candidate *onePieceCard, body string, sibling []string) string {
	rest := unlabelled(without(body, candidate.name), sibling)
	for _, phrase := range o.setPhrases[candidate.set] {
		for hasPhrase(rest, phrase) {
			rest = without(rest, phrase)
		}
	}
	return rest
}

// unlabelled takes out of a text the words that spell the tags given.
func unlabelled(text string, tags []string) string {
	for _, tag := range tags {
		for found := true; found; {
			text, found = slugRun(text, tag)
		}
	}
	return text
}

// labelled reports whether a title spells every tag of a product's label
// that the variant phrases do not speak for, and it has one.
func (o *OnePiece) labelled(candidate *onePieceCard, sibling []string) bool {
	own := 0
	for _, tag := range candidate.card.PromoTypes {
		if o.governed[tag] || tag == candidate.dateTag {
			continue
		}
		if !slices.Contains(sibling, tag) {
			return false
		}
		own++
	}
	return own > 0
}

// uncarried reports whether the title names a variant (Variants) that no
// product with its number and name carries: a copy the catalog does not
// sell as a product of its own, a serial-numbered prize or a gold stamp.
// The words that spell a sibling tag are not read for one: the "Gold" of
// "Gold-Stamped Signature" is that label's.
//
// With promoArt, a promo-art phrase on a promo whose label the title names
// is no variant (artOfPromo).
func (o *OnePiece) uncarried(named []*onePieceCard, body string, sibling []string, promoArt bool) bool {
	rest := body
	for _, name := range namesOf(named) {
		rest = without(rest, name)
	}
	rest = unlabelled(rest, sibling)
	for _, variant := range o.variants {
		if !hasPhrase(rest, variant.phrase) {
			continue
		}
		rest = without(rest, variant.phrase)
		carried := slices.ContainsFunc(named, func(candidate *onePieceCard) bool {
			return slices.ContainsFunc(variant.tagsFor(candidate.set), func(tag string) bool { return slices.Contains(candidate.card.PromoTypes, tag) })
		})
		if !carried && !(promoArt && slices.Contains(o.promoArt, variant.phrase)) {
			return true
		}
	}
	return false
}

// artOfPromo reports whether a promo-art phrase in the title is of a named
// promo's own art: a promotion card carries a label tag the title spells,
// and no promotion card with the title's number and name carries the
// phrases' tags (an "Alternate Art" promo of its own).
func (o *OnePiece) artOfPromo(named []*onePieceCard, sibling []string) bool {
	labelled := false
	for _, candidate := range named {
		if !candidate.promoSet {
			continue
		}
		for _, variant := range o.variants {
			if slices.Contains(o.promoArt, variant.phrase) &&
				slices.ContainsFunc(variant.tagsFor(candidate.set), func(tag string) bool { return slices.Contains(candidate.card.PromoTypes, tag) }) {
				return false
			}
		}
		labelled = labelled || slices.ContainsFunc(candidate.card.PromoTypes, func(tag string) bool { return slices.Contains(sibling, tag) })
	}
	return labelled
}

// siblingTags answers the tags of the products with the title's number and
// name that the title spells by their own words (a "Winner", a "Gift
// Collection"), the tags the variant phrases speak for and the dates aside:
// a product must carry every one of them. They are read before the variant
// phrases, the longest first, so a label's words are its own.
func (o *OnePiece) siblingTags(named []*onePieceCard, body string) []string {
	rest := body
	for _, name := range namesOf(named) {
		rest = without(rest, name)
	}
	var tags []string
	for _, candidate := range named {
		for _, tag := range candidate.card.PromoTypes {
			if !o.governed[tag] && tag != candidate.dateTag && !slices.Contains(tags, tag) {
				tags = append(tags, tag)
			}
		}
	}
	slices.Sort(tags)
	slices.SortStableFunc(tags, func(a, b string) int { return len(b) - len(a) })
	var out []string
	for _, tag := range tags {
		next, found := slugRun(rest, tag)
		if found {
			rest = next
			out = append(out, tag)
		}
	}
	slices.Sort(out)
	return out
}

// namesOf answers the distinct names of the products given.
func namesOf(cards []*onePieceCard) []string {
	var out []string
	for _, candidate := range cards {
		if !slices.Contains(out, candidate.name) {
			out = append(out, candidate.name)
		}
	}
	return out
}

// titled reports whether the title names a product exactly: every variant
// phrase it carries is one of the product's tags, every tag of a sibling it
// spells is the product's, every tag of the product is one the title names,
// covers, spells or (for the date a promotion ran) dates by its year, or,
// read inPart, a label tag of a label the title names in part, and a
// product in another language than English is one the title names the
// language of. A title naming no variant keeps only the products that carry
// none, and unsettled refuses those beside another copy of the number. The
// text is the title's body without the card's name, its set and the sibling
// tags' words.
//
// With promoArt, a promo-art phrase on a promotion card that carries a label
// tag the title spells is of its own art and names no tag (artOfPromo).
func (o *OnePiece) titled(candidate *onePieceCard, rest string, sibling []string, years yearSpan, language string, inPart, promoArt bool) bool {
	tags := candidate.card.PromoTypes
	if candidate.card.Language != languageEnglish && !o.namesLanguage(rest, candidate.card.Language) {
		// A product the catalog sells in another language is named only by a
		// title that says so.
		return false
	}
	if language != "" && candidate.card.Language != language {
		// A title naming a language, wherever the word stands, names only a
		// product of that language.
		return false
	}
	covered := map[string]bool{}
	for _, variant := range o.variants {
		if !hasPhrase(rest, variant.phrase) {
			continue
		}
		for hasPhrase(rest, variant.phrase) {
			rest = without(rest, variant.phrase)
		}
		named := variant.tagsFor(candidate.set)
		if !slices.ContainsFunc(named, func(tag string) bool { return slices.Contains(tags, tag) }) {
			ownArt := promoArt && candidate.promoSet && slices.Contains(o.promoArt, variant.phrase) &&
				slices.ContainsFunc(tags, func(tag string) bool { return slices.Contains(sibling, tag) })
			if !ownArt {
				return false
			}
			continue
		}
		for _, tag := range slices.Concat(named, variant.covers) {
			covered[tag] = true
		}
	}
	for _, tag := range sibling {
		if !slices.Contains(tags, tag) {
			return false
		}
	}
	// A label named in part ("Illustration Box Vol. 1" of the catalog's
	// "Illustration Box Vol. 1 Textured Foil") may leave unsaid only the
	// descriptive tags the data allows beside the tags it names (excused); a
	// sibling it would fit as well leaves two products (resolve) or is
	// refused beside it (unsettled).
	for _, tag := range tags {
		switch {
		case covered[tag] || slices.Contains(sibling, tag):
		case inPart && o.excused(tag, sibling):
		case tag == candidate.dateTag && (years.from != 0 && years.near(candidate.dateYear, 0) || hasSlug(rest, tag) ||
			hasPhrase(rest, shortYear(candidate.dateYear))):
		default:
			return false
		}
	}
	return true
}

// excused reports whether a label named in part may leave a tag unsaid: a
// descriptive tag the data allows (PartLabel) beside tags the title names,
// never one that says who got the card or what makes the copy special.
func (o *OnePiece) excused(tag string, sibling []string) bool {
	if o.special(tag) {
		return false
	}
	return slices.ContainsFunc(o.excusable, func(entry partLabelTags) bool {
		return slices.Contains(entry.tags, tag) &&
			!slices.ContainsFunc(entry.with, func(with string) bool { return !slices.Contains(sibling, with) })
	})
}

// special reports whether a tag says who got the card or what makes the
// copy special (PartLabel.SpecialPatterns): "winnerpack", "trophycard",
// "2ndplace", "top16", never "topplayerpack".
func (o *OnePiece) special(tag string) bool {
	return slices.ContainsFunc(o.specialTags, func(pattern *regexp.Regexp) bool { return pattern.MatchString(tag) })
}

// namesLanguage reports whether a text names a language by one of its words.
func (o *OnePiece) namesLanguage(text, language string) bool {
	for phrase, named := range o.languages {
		if named == language && hasPhrase(text, phrase) {
			return true
		}
	}
	return false
}

// shortYear spells a year by its last two digits, the way a title writes
// "'23".
func shortYear(year int) string {
	return fmt.Sprintf("%02d", year%100)
}

// hasSlug reports whether a text spells a slug by a run of its words.
func hasSlug(text, slug string) bool {
	_, found := slugRun(text, slug)
	return found
}

// slugRun takes out of a text the first run of whole words that spells a
// slug ("gift collection" of "giftcollection"), leaving a gap. A run does
// not reach across a gap.
func slugRun(text, slug string) (string, bool) {
	fields := strings.Fields(text)
	for i := range fields {
		spelled := ""
		for j := i; j < len(fields) && fields[j] != gap; j++ {
			spelled += fields[j]
			if !strings.HasPrefix(slug, spelled) {
				break
			}
			if spelled == slug {
				out := slices.Concat(fields[:i], []string{gap}, fields[j+1:])
				return strings.Join(out, " "), true
			}
		}
	}
	return text, false
}

// unexplained answers the words of a title's body, without the card's name
// and set, that the product does not account for: its variant phrases, its
// tags spelled out, its date, its rarity, its language, a printing word
// and the harmless descriptions. It also answers the printing a word names,
// "" for none.
func (o *OnePiece) unexplained(candidate *onePieceCard, rest string) ([]string, string) {
	for _, variant := range o.variants {
		for hasPhrase(rest, variant.phrase) {
			rest = without(rest, variant.phrase)
		}
	}
	if !slices.Contains(candidate.card.PromoTypes, o.preErrataTag) {
		// "Errata" says what the copy is: not the pre-errata printing.
		for _, word := range o.postErrata {
			for hasPhrase(rest, word) {
				rest = without(rest, word)
			}
		}
	}
	if candidate.dateTag != "" {
		rest = unlabelled(rest, []string{candidate.dateTag})
		rest = without(rest, shortYear(candidate.dateYear))
	}
	printing := ""
	for _, phrase := range slices.Sorted(maps.Keys(o.printings)) {
		if hasPhrase(rest, phrase) {
			printing = o.printings[phrase]
			rest = without(rest, phrase)
		}
	}
	for _, phrase := range sortedLongestFirst(o.rarities) {
		if o.rarities[phrase] == candidate.card.Rarity {
			for hasPhrase(rest, phrase) {
				rest = without(rest, phrase)
			}
		}
	}
	language := candidate.card.Language
	for _, phrase := range sortedLongestFirst(o.languages) {
		if o.languages[phrase] == language {
			for hasPhrase(rest, phrase) {
				rest = without(rest, phrase)
			}
		}
	}
	for _, phrase := range o.harmless {
		for hasPhrase(rest, phrase) {
			rest = without(rest, phrase)
		}
	}
	return slices.DeleteFunc(strings.Fields(rest), func(word string) bool { return word == gap }), printing
}

// sortedLongestFirst answers a word map's phrases, longest first.
func sortedLongestFirst(list map[string]string) []string {
	out := slices.Sorted(maps.Keys(list))
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

// printed answers the verdict for the product chosen: its one printing, or
// the one the title's printing word names, resolved through the site's own
// call.
func (o *OnePiece) printed(verdict Verdict, chosen *onePieceCard, printing string) Verdict {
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
	cardID, err := o.backend.Match(&matcher.InputCard{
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

// productsOf answers the distinct TCGplayer products of the cards given,
// sorted; a printing TCGplayer does not sell has none to list.
func (o *OnePiece) productsOf(cards []*onePieceCard) []int64 {
	var out []int64
	for _, candidate := range cards {
		if candidate.product != 0 && !slices.Contains(out, candidate.product) {
			out = append(out, candidate.product)
		}
	}
	slices.Sort(out)
	return out
}
