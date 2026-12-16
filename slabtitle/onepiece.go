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
	// DeckTags name the deck of a deck set a card came in ("luffydeck"): a
	// title naming the card's set may leave one unsaid, as the set's number
	// names the card; a number the set sells in two decks names two products.
	DeckTags []string `json:"deck_tags"`
	// DenyingWords say a copy is not one carrying Denies ("Participant": no
	// winner's copy), read on a product carrying every tag of On and none of
	// Denies.
	DenyingWords []struct {
		Words  []string `json:"words"`
		On     []string `json:"on"`
		Denies []string `json:"denies"`
	} `json:"denying_words"`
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
		// "Manga" there and nowhere else. Starter Decks 29 and 30 sell a card
		// plain and Full Art or plain and parallel, never both, and their Full
		// Art is the houses' "Alt Art" and "Borderless", not "Parallel".
		SetTags map[string][]string `json:"set_tags"`
	} `json:"variants"`
	// PromoArtPhrases are variant phrases a house writes of a labelled promo's
	// own art ("Illustration Box Vol. 1 Alt Art"): no copy where none of the
	// promotion set carries their tags.
	PromoArtPhrases []string `json:"promo_art_phrases"`
	// PartLabel is what a label named in part may leave unsaid.
	PartLabel struct {
		// SpecialPatterns match a whole tag saying who got the card or what makes
		// it special (a winner, a stamp, gold): never left unsaid, and a sibling
		// with such tags more is a copy the title is silent on. A tag is a slug
		// without word breaks, so a word is read only where it starts or ends
		// one, and "top" only before digits: "topplayerpack" and "boxtopper" are
		// products, not placings.
		SpecialPatterns []string `json:"special_patterns"`
		// SpecialCopies are special copies sliced without a special tag: the one
		// carrying Copy beside the one carrying Of, other labels alike unless AnyRest.
		SpecialCopies []struct {
			Of   []string `json:"of"`
			Copy []string `json:"copy"`
			// AnyRest: the rest of the two labels need not match, as the
			// catalog spells them apart (the CS Top Player Pack's seasons); a
			// copy of another season is then one the title is silent on too.
			AnyRest bool `json:"any_rest"`
		} `json:"special_copies"`
		// Excusable are the descriptive tags a title may leave unsaid, each
		// only where the title names the tags With beside it: the one campaign
		// pack's "campaignpack", an Illustration Box's "texturedfoil" (its
		// volume, a tag of its own, must be named).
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
	// HouseRejects name no card of the catalog in a house's title only: the
	// houses' "CCG" is the Carddass game's, while sellers write it of this one.
	HouseRejects []string `json:"house_rejects"`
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

// productID answers the TCGplayer product the card is sold under (sold).
func (c *onePieceCard) productID() int64 { return c.product }

// setCode answers the code of the set the card is of (ofSet).
func (c *onePieceCard) setCode() string { return c.set }

// OnePiece matches graded-card titles to the One Piece Card Game catalog.
type OnePiece struct {
	// titleDefaults holds the rejects, lots, oddities, serial patterns and
	// grade words the run reads.
	titleDefaults
	// backend is the catalog, and the site's own resolution of a match.
	backend *matcher.Backend
	// problems are the tags of the data no product carries (CatalogProblems).
	problems []string
	// byNumber indexes the cards by their number spelled by letters and
	// digits ("op01016"), byDigits by their own digits ("16").
	byNumber, byDigits map[string][]*onePieceCard
	// setPhrases are the ways a title names each set, by code.
	setPhrases setWords
	// setYears are the years the sets came out, by code spelled by letters
	// and digits ("st10" of "ST-10"): the set a card number opens with.
	setYears map[string]int
	// aliases rewrite a house's wording into the catalog's. The 3rd
	// anniversary's silver and gold are written with their "sp", so they name
	// no other silver or gold copy. Only the Premium Card Collection is sold as
	// "Best Selection" volumes and as the Bandai Card Games Fest's 23-24
	// edition; "Premium Best Vol." and a bare "Film Red" are other products'
	// words too, and are not rewritten.
	aliases []alias
	// variants are the variant phrases, longest first.
	variants []onePieceVariant
	// governed are the tags the variant phrases speak for; every other tag
	// is named by its own words.
	governed map[string]bool
	// rarities, languages and printings map a house's word, spelled by
	// words, to the catalog's rarity, language and TCGplayer printing.
	rarities, languages, printings map[string]string
	// languageWords and printingWords are their phrases sorted, and
	// rarityPhrases and languagePhrases longest first (longestKeys).
	languageWords, printingWords   []string
	rarityPhrases, languagePhrases []string
	// harmless are words that describe any card.
	harmless []string
	// deckNumber finds a deck's number in a set's name (DeckWords).
	deckNumber *regexp.Regexp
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
	// deckTags are the DeckTags, and denying the DenyingWords spelled by words.
	deckTags map[string]bool
	denying  []denyingWords
	// onePieceHouseOnly is what only the house reading reads.
	onePieceHouseOnly
}

// onePieceHouseOnly is what only the house reading of a One Piece title reads.
// The marketplace reads through a copy whose onePieceHouseOnly is the zero
// value (withoutHouseReading), so a field added here is cleared with the rest.
type onePieceHouseOnly struct {
	// houseRejects are HouseRejects, spelled by words.
	houseRejects []string
}

// withoutHouseReading answers a copy of the matcher holding nothing only the
// house reading reads (onePieceHouseOnly the zero value), sharing the catalog's
// index and every other word: the marketplace's (NewOnePieceMarket).
func (o *OnePiece) withoutHouseReading() *OnePiece {
	plain := *o
	plain.onePieceHouseOnly = onePieceHouseOnly{}
	return &plain
}

// denyingWords are words saying a copy is not one carrying denies, read on a
// product carrying every tag of on and none of denies (DenyingWords).
type denyingWords struct {
	words, on, denies []string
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
		setPhrases: setWords{},
		setYears:   map[string]int{},
		governed:   map[string]bool{},
		rarities:   map[string]string{},
		languages:  map[string]string{},
		printings:  map[string]string{},
	}
	o.cardKey = keyedBy(numberWords)
	err := readData("data/onepiece_aliases.json", &o.aliases)
	if err != nil {
		return nil, err
	}
	for i := range o.aliases {
		o.aliases[i].From, o.aliases[i].To = words(o.aliases[i].From), words(o.aliases[i].To)
	}
	var vocabulary onePieceWords
	err = readData("data/onepiece_words.json", &vocabulary)
	if err != nil {
		return nil, err
	}
	err = o.loadGates(matcher.GameOnePiece, vocabulary.SerialPatterns, phrases)
	if err != nil {
		return nil, err
	}
	o.serialWord = words(vocabulary.SerialWord)
	var decks []string
	for _, deck := range phrases(vocabulary.DeckWords) {
		decks = append(decks, regexp.QuoteMeta(deck))
	}
	o.deckNumber = regexp.MustCompile(`^((?:` + strings.Join(decks, "|") + `)) [0-9]+ `)
	for _, variant := range vocabulary.Variants {
		for _, phrase := range variant.Phrases {
			o.variants = append(o.variants,
				onePieceVariant{words(phrase), variant.Tags, variant.Covers, variant.SetTags})
			if slices.Contains(variant.Phrases, vocabulary.SerialWord) {
				o.serialPhrases = append(o.serialPhrases, words(phrase))
			}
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
	o.serialPhrases = longestFirst(o.serialPhrases)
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
	o.deckTags = map[string]bool{}
	for _, tag := range vocabulary.DeckTags {
		o.deckTags[tag] = true
	}
	for _, entry := range vocabulary.DenyingWords {
		o.denying = append(o.denying, denyingWords{phrases(entry.Words), entry.On, entry.Denies})
	}
	o.oddities = phrases(vocabulary.NotThePlainCard)
	o.houseRejects = phrases(vocabulary.HouseRejects)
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
	o.languageWords, o.printingWords = slices.Sorted(maps.Keys(o.languages)), slices.Sorted(maps.Keys(o.printings))
	o.rarityPhrases, o.languagePhrases = longestKeys(o.rarities), longestKeys(o.languages)
	o.problems, err = o.checkCatalogTags(vocabulary)
	if err != nil {
		return nil, err
	}
	return o, nil
}

// checkCatalogTags answers a problem (CatalogProblems) where the data names a
// tag no product carries, which then names no product: a variant's set tag no
// product of its set carries (or a set the catalog does not hold), a deck tag,
// or a denying entry's tag. A denying entry lacking its words or tags is an
// error.
func (o *OnePiece) checkCatalogTags(vocabulary onePieceWords) ([]string, error) {
	carried := map[string]map[string]bool{"": {}}
	for _, cards := range o.byNumber {
		for _, candidate := range cards {
			if carried[candidate.set] == nil {
				carried[candidate.set] = map[string]bool{}
			}
			for _, tag := range candidate.card.PromoTypes {
				carried[candidate.set][tag], carried[""][tag] = true, true
			}
		}
	}
	var problems []string
	for _, variant := range vocabulary.Variants {
		for _, set := range slices.Sorted(maps.Keys(variant.SetTags)) {
			for _, tag := range variant.SetTags[set] {
				if !carried[set][tag] {
					problems = append(problems, fmt.Sprintf("data/onepiece_words.json: no product of set %s "+
						"carries %q", set, tag))
				}
			}
		}
	}
	tags := slices.Clone(vocabulary.DeckTags)
	for _, entry := range vocabulary.DenyingWords {
		if len(entry.Words) == 0 || len(entry.On) == 0 || len(entry.Denies) == 0 {
			return nil, errors.New("data/onepiece_words.json: a denying_words entry lacks its words or tags")
		}
		tags = slices.Concat(tags, entry.On, entry.Denies)
	}
	for _, tag := range tags {
		if !carried[""][tag] {
			problems = append(problems, fmt.Sprintf("data/onepiece_words.json: no product carries %q", tag))
		}
	}
	return problems, nil
}

// CatalogProblems answers the tags of the data no product carries; none if
// all is well.
func (o *OnePiece) CatalogProblems() []string {
	return o.problems
}

// holdsGrader reports whether a name, spelled by words, holds a word that
// is a grader's: the "Ace" of "Portgas.D.Ace" or of "Starter Deck 22 Ace &
// Newgate" is no ACE slab.
func holdsGrader(name string) bool {
	return slices.ContainsFunc(strings.Fields(name), reIsGrader.MatchString)
}

// addSet lists the ways a title names a set: its names (setNames) with and
// without each optional phrase and a deck's number, its code as the houses
// write it ("OP-01", "OP14" of "OP14-EB04"), and SetWords.
func (o *OnePiece) addSet(set *matcher.Set, optional, setWords []string) {
	var named []string
	for _, name := range setNames(set.Name) {
		named = append(named, name)
		// Each optional phrase is left out in turn, the longest first, and
		// every name on the way is one a title may spell.
		short := name
		for _, phrase := range optional {
			short = strings.Join(slices.DeleteFunc(strings.Fields(without(short, phrase)),
				func(w string) bool { return w == gap }), " ")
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
	code := reOnePieceCode.FindStringSubmatch(set.Code)
	if code != nil {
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
	o.setPhrases.add(set.Code, named)
}

// setNames answers a set's names without its code, in the catalog's both
// spellings (ReleaseEventName) and, for "X Release Event Cards (Y)", the
// houses' "X Pre-Release Cards", "X Y Cards" and "Y".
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

// addSetYear records a set's year under its code and each part of a two-part
// one ("OP14-EB04"), as numbers open with either; a shared part keeps the
// earlier year.
func (o *OnePiece) addSetYear(code string, year int) {
	keys := []string{numberWords(code)}
	parts := reOnePieceCode.FindStringSubmatch(code)
	if parts != nil && parts[3] != "" {
		keys = append(keys, numberWords(parts[1]+parts[2]), numberWords(parts[3]+parts[4]))
	}
	for _, key := range keys {
		known, seen := o.setYears[key]
		if !seen || (year != 0 && (known == 0 || year < known)) {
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
	digits := reCardDigits.FindStringSubmatch(card.Number)
	if digits != nil {
		indexed.digits = strings.TrimLeft(digits[1], "0")
	}
	indexed.dateTag, indexed.dateYear = dateTagOf(card.OriginalReleaseDate)
	o.byNumber[number] = append(o.byNumber[number], indexed)
	if indexed.digits != "" {
		o.byDigits[indexed.digits] = append(o.byDigits[indexed.digits], indexed)
	}
}

// dateTagOf answers the tag the backend makes of the date a promotion ran
// (matcher/onepiece's PromoDate), and its year: "march2026" for 2026-03-01.
func dateTagOf(date string) (string, int) {
	when := onepiece.PromoDate(date)
	if when == "" {
		return "", 0
	}
	year, err := strconv.Atoi(date[:len("2006")])
	if err != nil {
		return "", 0
	}
	return matcher.PromoTypeSlug(when), year
}

// numberWords spells a card number by its letters and digits, lower case:
// "OP01-016" and "OP01016" are both "op01016".
func numberWords(number string) string {
	return matcher.PromoTypeSlug(number)
}

// Match finds the product and printing a row's title names. A title naming a
// language other than English is refused for it, whatever else refuses it,
// unless the catalog sells the product in that language (inLanguage).
func (o *OnePiece) Match(row Row) Verdict {
	return run(o, row)
}

// screen reads a title's serial numbers out (cutSerials) and spells it by
// words.
func (o *OnePiece) screen(row Row) screening {
	title, serial := o.cutSerials(row.Title, nil)
	whole := words(title)
	return screening{title: title, serial: serial, whole: whole, screened: whole, language: o.languageOf(whole)}
}

// refused refuses a house-only reject phrase in the screened words as a
// non-set product, then what every game refuses.
func (o *OnePiece) refused(row Row, s screening) string {
	if slices.ContainsFunc(o.houseRejects, func(phrase string) bool { return hasPhrase(s.screened, phrase) }) {
		return ReasonNonSetProduct
	}
	return o.titleDefaults.refused(row, s)
}

// readTitle spells the body and the words after the grade (readBody), and a
// serial number as the serial word; the title's number is its last card's
// (titledNumber).
func (o *OnePiece) readTitle(reading *titleReading) {
	parsed := reading.parsed
	reading.body = o.readBody(parsed.Body + " " + o.grades.tailWords(parsed.Tail, parsed.Score, reading.slab.Grade))
	if reading.serial {
		reading.body += " " + o.serialWord
	}
	reading.titled, reading.stated = o.titledNumber(parsed.Body), readNumber(reading.row.Number)
}

// titledNumber answers the last "#" number of a title's body that is a card's:
// one after a word of NotCardNumbersAfter is a place ("Luffy Deck #16"), as
// listsCards reads it, and "" where no other is written.
func (o *OnePiece) titledNumber(body string) string {
	number := ""
	for _, found := range reNumber.FindAllStringSubmatchIndex(body, -1) {
		if !o.notCardNumber(body, found[0]) {
			number = strings.TrimRight(body[found[2]:found[3]], ".-_/")
		}
	}
	return number
}

// pickNumber reads the house's number where the title carries none, or one
// that names no card at all ("#OP13", a set's code cut short). A title
// number that names another card than the stated one disagrees with it.
func (o *OnePiece) pickNumber(reading *titleReading) numberPick {
	titled, stated := reading.titled, reading.stated
	switch {
	case titled == "" || (stated != "" && len(o.pool(titled)) == 0):
		return pickStated(reading)
	case stated != "" && !sameCardNumber(titled, stated):
		return disagreeing(titled, true)
	}
	return pickTitled(reading)
}

func (o *OnePiece) resolveNumber(number string, _ bool, reading *titleReading) Verdict {
	return o.resolve(reading.slab, number, reading.body, reading.years, reading.language)
}

// languageOf answers the language other than English a title names, the
// phrases tried in order, "" for none.
func (o *OnePiece) languageOf(whole string) string {
	return languageAmong(whole, o.languageWords, o.languages)
}

// readBody spells a title's body the way the gates read it: by words, its
// "#number" taken out and the aliases applied, in their order.
func (o *OnePiece) readBody(raw string) string {
	return aliased(words(reNumber.ReplaceAllString(raw, " ")), o.aliases)
}

// named answers the products of the number whose name the body spells, the
// longer name first ("O-Nami" over "Nami"); digits alone ("#016") are a
// card's under any set's letters.
func (o *OnePiece) named(number, body string) []*onePieceCard {
	var named []*onePieceCard
	for _, candidate := range o.pool(number) {
		if hasPhrase(body, candidate.name) {
			named = append(named, candidate)
		}
	}
	return outnamed(named, func(candidate *onePieceCard) string { return candidate.name })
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

// inNamedSet answers the products whose set the title names, with the phrase
// ("" for a label): a promotion also by its label spelled whole ("Gift
// Collection 2023"); a set inside another's name loses to it.
func (o *OnePiece) inNamedSet(named []*onePieceCard, body string, sibling []string) map[*onePieceCard]string {
	spelled := map[*onePieceCard]string{}
	for _, candidate := range named {
		phrase := o.setPhrases.named(body, candidate.set)
		if phrase != "" {
			spelled[candidate] = phrase
		} else if candidate.promoSet && o.labelled(candidate, sibling) {
			spelled[candidate] = ""
		}
	}
	out := map[*onePieceCard]string{}
	for candidate, phrase := range spelled {
		if !insideOther(spelled, candidate) {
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
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	named := o.named(number, body)
	if len(named) == 0 {
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	sibling := o.siblingTags(named, body)
	promoArt := o.artOfPromo(named, sibling)
	if o.uncarried(named, body, sibling, promoArt) {
		plain, serial := o.unserialled(body)
		if !serial {
			return answer(verdict, Rejected, ReasonVariant)
		}
		// A serial on a product sold with none names that product's serial copy.
		return serialCopy(o.resolve(verdict, number, plain, years, language), true)
	}
	inSet := o.inNamedSet(named, body, sibling)
	if len(inSet) == 0 {
		return answer(verdict, Rejected, ReasonNoSetOverlap)
	}
	verdict.Method, verdict.Score = methodNumberNameSet, 1
	ofYear := map[*onePieceCard]string{}
	for candidate, phrase := range inSet {
		if o.ofYear(candidate, years) {
			ofYear[candidate] = phrase
		}
	}
	if len(ofYear) == 0 {
		return ambiguous(verdict, ReasonYear, productsOf(slices.Collect(maps.Keys(inSet))))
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
	if digitsOnly(numberWords(number)) {
		// Digits alone name a card only where one card of the set has them
		// and the name: PRB-02 holds Luffy as ST16-005 and as PRB02-005. A
		// title naming a label reads them among the products carrying it.
		reached := slices.Collect(maps.Keys(inSet))
		if slices.ContainsFunc(kept, func(candidate *onePieceCard) bool { return len(o.labelOf(candidate)) > 0 }) {
			reached = kept
		}
		for _, inOneSet := range bySet(reached) {
			if len(numbersOf(inOneSet)) > 1 {
				return ambiguous(verdict, ReasonSeveralCards, productsOf(inOneSet))
			}
		}
	}
	switch {
	case len(kept) == 0:
		return ambiguous(verdict, ReasonVariant, productsOf(slices.Collect(maps.Keys(ofYear))))
	case len(kept) > 1:
		return ambiguous(verdict, ReasonSeveralCards, productsOf(kept))
	}
	chosen := kept[0]
	if chosen.product == 0 {
		// The title names a printing TCGplayer does not sell: there is no
		// product to file it under, and its siblings are other products.
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	denied, denying := o.denied(chosen, body)
	left, printing := o.unexplained(chosen, withoutEach(o.rest(chosen, body, sibling), denying))
	if len(left) > 0 {
		return ambiguous(verdict, ReasonUnexplained, []int64{chosen.product})
	}
	var said []string
	if inPart {
		// The tags the title named: its label words and the variant tags the
		// chosen copy carries, which titled held the title to name.
		said = slices.Concat(sibling,
			slices.DeleteFunc(o.labelOf(chosen), func(tag string) bool { return !o.governed[tag] }))
	}
	refused := o.unsettled(chosen, named, o.saysPostErrata(body), said, denied)
	if refused != nil {
		return ambiguous(verdict, ReasonVariant, productsOf(refused))
	}
	return printedAs(o.backend, verdict, chosen.product, chosen.card, printing)
}

// unsettled answers the products an unsettled match is refused with (nil: settled):
// a serial copy; a silent title beside other copies of its number in its set; a
// label beside a copy with a tag more (moreBySpecial, Errata, artCopyOf) or said in
// part. A copy carrying a tag the title denies (denied) is none it is silent on.
func (o *OnePiece) unsettled(chosen *onePieceCard, named []*onePieceCard, postErrata bool,
	said, denied []string) []*onePieceCard {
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
		deniedCopy := slices.ContainsFunc(denied, func(tag string) bool { return slices.Contains(more, tag) })
		if other == chosen || (postErrata && slices.Contains(more, o.preErrataTag)) || deniedCopy {
			continue
		}
		superset := carriesTags(more, label) && !carriesTags(label, more)
		if superset || o.moreBySpecial(label, more) || (chosen.promoSet && o.artCopyOf(label, more)) ||
			(len(said) > 0 && carriesTags(more, said)) {
			refused = append(refused, other)
		}
	}
	if len(refused) == 1 {
		return nil
	}
	return refused
}

// denied answers the tags a title's denying words deny on a product, and the
// words, where the product carries every tag of the entry's on and none of its
// denies (DenyingWords): "Participant" on an anniversary card that is no
// winner's copy. Elsewhere the words are left over.
func (o *OnePiece) denied(candidate *onePieceCard, body string) ([]string, []string) {
	var tags, said []string
	for _, entry := range o.denying {
		words := slices.DeleteFunc(slices.Clone(entry.words), func(word string) bool { return !hasPhrase(body, word) })
		label := candidate.card.PromoTypes
		if len(words) == 0 || !carriesTags(label, entry.on) ||
			slices.ContainsFunc(entry.denies, func(tag string) bool { return slices.Contains(label, tag) }) {
			continue
		}
		tags, said = slices.Concat(tags, entry.denies), slices.Concat(said, words)
	}
	return tags, said
}

// moreBySpecial reports whether a label is a special copy of another the
// catalog slices otherwise (SpecialCopies: "winnerpack vol5" of
// "tournamentpack vol5"), tags in any order.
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
	return slices.DeleteFunc(slices.Clone(candidate.card.PromoTypes),
		func(tag string) bool { return tag == candidate.dateTag })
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

// ofYear reports whether a product's set fits a row's years: an expansion
// within onePieceYearsApart, a promo no older than the set its number opens
// with; a promotion's own date only where its label is dated (titled).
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
		number := numberWords(candidate.card.Number)
		if !slices.Contains(out, number) {
			out = append(out, number)
		}
	}
	return out
}

// rest answers a body without the card's name, the sibling tags' words and
// every phrase naming its set, the label first ("Promo Round 1 Promo" holds
// the set's word inside the label's).
func (o *OnePiece) rest(candidate *onePieceCard, body string, sibling []string) string {
	rest := unlabelled(without(body, candidate.name), sibling)
	rest = withoutEach(rest, o.setPhrases[candidate.set])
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

// uncarried reports whether the title names a variant no product of its
// number and name carries (unsold copy, serial prize, gold stamp), a sibling
// tag's words and, with promoArt, a promo's own art (artOfPromo) aside.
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
			return slices.ContainsFunc(variant.tagsFor(candidate.set),
				func(tag string) bool { return slices.Contains(candidate.card.PromoTypes, tag) })
		})
		if !carried && !(promoArt && slices.Contains(o.promoArt, variant.phrase)) {
			return true
		}
	}
	return false
}

// artOfPromo reports whether a promo-art phrase is a named promo's own art:
// a promotion card carries a label tag the title spells, and none of its
// number and name carries the phrases' tags.
func (o *OnePiece) artOfPromo(named []*onePieceCard, sibling []string) bool {
	siblingTag := func(tag string) bool { return slices.Contains(sibling, tag) }
	labelled := false
	for _, candidate := range named {
		if !candidate.promoSet {
			continue
		}
		for _, variant := range o.variants {
			if slices.Contains(o.promoArt, variant.phrase) &&
				slices.ContainsFunc(variant.tagsFor(candidate.set),
					func(tag string) bool { return slices.Contains(candidate.card.PromoTypes, tag) }) {
				return false
			}
		}
		labelled = labelled || slices.ContainsFunc(candidate.card.PromoTypes, siblingTag)
	}
	return labelled
}

// siblingTags answers the tags of the number and name's products the title
// spells by their own words ("Winner"), read longest first before the variant
// phrases; a product must carry every one.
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

// titled reports whether rest names a product exactly: its variant phrases and
// sibling tags the product's, every tag of it named, covered, spelled or dated
// (inPart: a label named in part), and its language named; promoArt as uncarried.
func (o *OnePiece) titled(candidate *onePieceCard, rest string, sibling []string, years yearSpan, language string,
	inPart, promoArt bool) bool {
	tags := candidate.card.PromoTypes
	if candidate.card.Language != languageEnglish && !spellsLanguage(rest, o.languages, candidate.card.Language) {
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
		rest = withoutAll(rest, variant.phrase)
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
	// A label named in part ("Illustration Box Vol. 1" of its "Textured Foil"
	// one) leaves unsaid only excused tags; a sibling it fits as well leaves
	// two products (resolve) or is refused beside it (unsettled).
	for _, tag := range tags {
		switch {
		case covered[tag] || slices.Contains(sibling, tag):
		case inPart && o.excused(tag, sibling):
		case o.deckTags[tag]:
			// The deck of a deck set the title names (inNamedSet): the set's
			// number names the card, and a deck the title names is a sibling tag.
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
// slug ("gift collection" of "giftcollection", matcher.SlugRuns), leaving a
// gap. A run holds only words spelled as slugs, so it reaches across no gap.
func slugRun(text, slug string) (string, bool) {
	fields := strings.Fields(text)
	runs := matcher.SlugRuns(fields, slug)
	for _, first := range slices.Sorted(maps.Keys(runs)) {
		last := runs[first]
		unslugged := slices.ContainsFunc(fields[first:last+1], func(word string) bool {
			return matcher.PromoTypeSlug(word) != word
		})
		if !unslugged {
			return strings.Join(slices.Concat(fields[:first], []string{gap}, fields[last+1:]), " "), true
		}
	}
	return text, false
}

// unexplained answers the words of rest the product leaves (not its variant
// phrases, tags, date, rarity, language, a printing word or harmless words)
// and the printing a word names, "" for none.
func (o *OnePiece) unexplained(candidate *onePieceCard, rest string) ([]string, string) {
	for _, variant := range o.variants {
		rest = withoutAll(rest, variant.phrase)
	}
	if !slices.Contains(candidate.card.PromoTypes, o.preErrataTag) {
		// "Errata" says what the copy is: not the pre-errata printing.
		rest = withoutEach(rest, o.postErrata)
	}
	if candidate.dateTag != "" {
		rest = unlabelled(rest, []string{candidate.dateTag})
		rest = without(rest, shortYear(candidate.dateYear))
	}
	printing := ""
	for _, phrase := range o.printingWords {
		if hasPhrase(rest, phrase) {
			printing = o.printings[phrase]
			rest = without(rest, phrase)
		}
	}
	rest = withoutWordsOf(rest, o.rarityPhrases, o.rarities, candidate.card.Rarity)
	rest = withoutWordsOf(rest, o.languagePhrases, o.languages, candidate.card.Language)
	rest = withoutEach(rest, o.harmless)
	return slices.DeleteFunc(strings.Fields(rest), func(word string) bool { return word == gap }), printing
}
