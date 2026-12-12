package slabtitle

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// The Yu-Gi-Oh! catalog is TCGplayer's. A card's number carries its set and
// its region ("LOB-120" the 2002 North American print, "LOB-EN120" the
// worldwide reprint, "MRL-E104" a European one), and each rarity of a card in
// a set is a product of its own: "FOTB-EN018" is a Rare and an Ultimate Rare.
// A product is sold in up to three print runs, the catalog's finishes "1st
// Edition", "Unlimited" and "Limited", which TCGplayer prices apart. So the
// number and the name find the card, the set the title names says which
// set's copy, the rarity it names picks the product and the edition it names
// the printing; every word of the title must be the product's, its set's,
// its rarity's, its edition's, or a harmless description.

const (
	// methodNumberNameSetRarity names the Yu-Gi-Oh! rule that decides.
	methodNumberNameSetRarity = "number_name_set_rarity"
	// editionSeveral is what unexplained answers for a title naming two
	// different editions: no printing is both.
	editionSeveral = "several"
	// tagEuropean is the catalog's tag of a European print.
	tagEuropean = "european"
	// twinYearsApart is how near a title's year must be to a set's release
	// to tell its print from a twin's.
	twinYearsApart = 1
)

var (
	// A catalog number's parts: the set's letters, the region's and the card's
	// own digits ("FOTB", "EN", "018" of "FOTB-EN018"; "LOB", "", "120" of
	// "LOB-120"). A number with no digits at its end ("YGLD-ENTKN") has none.
	reYugiohNumber = regexp.MustCompile(`^(?:(.*)-)?([A-Za-z]*)([0-9]+)$`)
	// A set's name that opens with its year ("2022 Tin of the Pharaoh's
	// Gods"): a title's year is read apart from its body.
	reSetYear = regexp.MustCompile(`^(?:19|20)[0-9]{2} (.+)$`)
	// A trailing parenthesis of a set's name that is a code, not words:
	// "(JMP)" of "Shonen Jump Magazine Promos (JMP)".
	reCodeInName = regexp.MustCompile(`\s*\([A-Z0-9-]+\)\s*$`)
)

// yugiohWords is data/yugioh_words.json.
type yugiohWords struct {
	// OptionalSetPhrases are parts of a set's name a title may leave out:
	// the "The" of "The Duelist Genesis".
	OptionalSetPhrases []string `json:"optional_set_phrases"`
	// NameSpellings are the other ways a title spells a card's name, by the
	// catalog's name: "Red-Eyes Black Dragon" for the "Red-Eyes B. Dragon"
	// the card was printed as and the catalog keeps.
	NameSpellings map[string][]string `json:"name_spellings"`
	// NameOpenings are the ways a title spells a name's opening word: none
	// for "The" ("Winged Dragon of Ra"), "No." for "Number".
	NameOpenings []alias `json:"name_openings"`
	// JoiningWords are words a title may write as a mark instead, in a name
	// read whole (MarkedNames): "&" for "and".
	JoiningWords map[string]string `json:"joining_words"`
	// BareNumber is the regular expression a word of a title must match to be
	// read as a collector number written with no "#" ("002").
	BareNumber string `json:"bare_number"`
	// TwinSetsShared is how many cards, by number and name, two sets must share
	// to be twins (a print and its reprint). Twins share 5 or more cards and
	// other pairs at most 1; the test holds the gap.
	TwinSetsShared int `json:"twin_sets_shared"`
	// UntrustedReleaseDates are the sets whose catalog date is not the print's
	// (worldwide and date reprints): a year near it settles nothing.
	UntrustedReleaseDates []string `json:"untrusted_release_dates"`
	// ReprintFloors are the words of a reprint set's name that say the
	// earliest year its print can be from, with that year: a "2020 Date
	// Reprint" is from 2020 on, a "25th Anniversary Edition" from 2023.
	ReprintFloors map[string]int `json:"reprint_floors"`
	// ReprintWords say a card is a reprint: they name and explain the print
	// of a reprint set (reprinted), and no other.
	ReprintWords []string `json:"reprint_words"`
	// PlaceholderColours is how many coloured products a number must hold
	// beside a colourless one with no tag for the colourless one to be the
	// catalog's listing of the card before its colours, not a print.
	PlaceholderColours int `json:"placeholder_colours"`
	// ProductLanguageRegions are the region letters that make a product of
	// the catalog a print of that language although the catalog states none:
	// WJMP-JP018 is the Japanese print.
	ProductLanguageRegions []string `json:"product_language_regions"`
	// DroppedRegions are the region letters a title may leave out ("FOTB18"
	// for FOTB-EN018): such a number reaches only these prints ("MRL104" is
	// not MRL-E104).
	DroppedRegions []string `json:"dropped_regions"`
	// SetWords are words a title names a set by that its name does not give,
	// by set code.
	SetWords map[string][]string `json:"set_words"`
	// SetFamilies are words a title names any set of a family by: every set
	// whose catalog name holds one of a family's names ("Collector Tins" for
	// each "Collectors Tin"), the number saying which.
	SetFamilies []yugiohSetFamily `json:"set_families"`
	// CodeWords are words a title names the set of a number by, by the
	// number's set letters: "Dark Duel Stories" for the DDS cards the catalog
	// files among its video game promotional cards.
	CodeWords map[string][]string `json:"code_words"`
	// Rarities maps a house's rarity wording to the catalog's rarities it
	// may mean ("Collector's Rare" is the Rarity Collections' "Prismatic
	// Collector's Rare" too); every rarity named must be one the catalog has.
	Rarities map[string][]string `json:"rarities"`
	// Editions maps a house's edition wording to the catalog's finish, the
	// TCGplayer printing: "1st Edition", "Unlimited", "Limited".
	Editions map[string]string `json:"editions"`
	// Languages maps a language word to the language the catalog states.
	Languages map[string]string `json:"languages"`
	// LanguageRegions maps the region letters of a number to the language a
	// print of them is in ("JP" Japanese, "P" Portuguese).
	LanguageRegions map[string]string `json:"language_regions"`
	// SuffixRegions are the region letters a number may write straight after
	// its set's letters, with no dash or digit between ("LOCHJP002"); other
	// region letters there are the set's own ("SHSP" of "SHSP052").
	SuffixRegions []string `json:"suffix_regions"`
	// TagPhrases are the houses' words for a catalog tag that its own slug
	// does not spell ("Europe" for "european").
	TagPhrases map[string][]string `json:"tag_phrases"`
	// NorthAmericanWords say a print is the North American one: they explain
	// a product that is not the European print.
	NorthAmericanWords []string `json:"north_american_words"`
	// HarmlessWords describe any card and make it no other product.
	HarmlessWords []string `json:"harmless_words"`
	// FoilWords say a card is foil: they explain a product of a rarity that
	// is foil, any but PlainRarities.
	FoilWords []string `json:"foil_words"`
	// PlainRarities are the rarities printed without foil: Common and Rare.
	PlainRarities []string `json:"plain_rarities"`
	// PromoWords say a card was handed out ("Promo"): they explain words only
	// on a promotion product (promo set, PromoSets, a tag like "samplepromo"),
	// and name it where its number has one.
	PromoWords []string `json:"promo_words"`
	// PromoSets are the sets handed out by nature the catalog types as ordinary
	// (tournament packs, video game, book and binder cards, prizes), each by
	// code and catalog name, which must agree with the catalog.
	PromoSets []struct {
		Code string `json:"code"`
		Name string `json:"name"`
	} `json:"promo_sets"`
	// NotThePlainCard are words for a copy the catalog does not sell as a
	// product of its own: an error, a signature, a crimp.
	NotThePlainCard []string `json:"not_the_plain_card"`
	// SerialPatterns are regular expressions for a serial number ("/100",
	// "23/50"): a serial-numbered copy is priced apart from the product.
	SerialPatterns []string `json:"serial_patterns"`
	// SerialNames are the words naming a serial copy ("Serialized"), read as
	// a serial number is.
	SerialNames []string `json:"serial_names"`
}

// yugiohSetFamily is a family of sets a title may name by its words alone.
type yugiohSetFamily struct {
	// Names are the phrases of the family's catalog set names ("collectors
	// tin", "collectors tins"); Words the houses' words for any of them.
	Names []string `json:"names"`
	Words []string `json:"words"`
}

// yugiohCard is one catalog product, indexed for title matching.
type yugiohCard struct {
	// card is the catalog's product.
	card *matcher.Card
	// name is the card's name as words, and names every way a title spells
	// it (nameSpellings), longest first.
	name  string
	names []string
	// set is the set's code.
	set string
	// product is the TCGplayer product, 0 for a product TCGplayer does not
	// sell: such a product can be named but never matched.
	product int64
	// number is the card's number spelled by letters and digits, its own
	// digits without padding zeros ("fotben18" of "FOTB-EN018").
	number string
	// tags are the product's promo types, watermark and variant ("Arkana"): a
	// title must name each that tells it from another of its number (telling).
	tags []string
	// region is the region letters of the number ("en" of "FOTB-EN018", ""
	// of "LOB-120"), and language the language the print is in: the
	// catalog's, or its region's (ProductLanguageRegions).
	region, language string
	// variant is the variant TCGplayer names the product by, spelled by
	// words ("teal original art"): its words explain the product.
	variant string
	// promo is whether the product is handed out: its set's type, its set
	// being one of PromoSets, or a tag spelling a promo word.
	promo bool
	// code is the set's letters of the number, as a title writes them for
	// the set ("tdgs" of "TDGS-EN040"), "" for a number with none.
	code string
}

// productID answers the TCGplayer product the card is sold under (sold).
func (c *yugiohCard) productID() int64 { return c.product }

// YuGiOh matches graded-card titles to the Yu-Gi-Oh! catalog.
type YuGiOh struct {
	// titleDefaults holds the rejects, lots, oddities, serial patterns and
	// grade words the run reads.
	titleDefaults
	// backend is the catalog, and the site's own resolution of a match.
	backend *matcher.Backend
	// problems are the entries of the word list the catalog does not bear
	// out, each not read (CatalogProblems).
	problems []string
	// byNumber indexes the products by number ("fotben18"), byNoRegion without
	// its region ("fotb18"), byNoSet by region and digits ("en18", "0").
	byNumber, byNoRegion, byNoSet map[string][]*yugiohCard
	// setPhrases are the ways a title names each set, by code, longest first.
	setPhrases setWords
	// yugiohHouseOnly is what only the house reading reads.
	yugiohHouseOnly
	// codePhrases are the ways a title names the set of a number by its set
	// letters (CodeWords), by the letters spelled by numberWords.
	codePhrases map[string][]string
	// spellings are the other ways a title spells a card's name, by the
	// name spelled by words (NameSpellings).
	spellings map[string][]string
	// rarities map a house's rarity wording, spelled by words, to the
	// catalog's rarities it may mean.
	rarities map[string][]string
	// editions, languages and regions map a house's word, spelled by words,
	// to the catalog's finish and language, and a number's region letters to
	// a language.
	editions, languages, regions map[string]string
	// rarityPhrases, editionPhrases and languagePhrases are the phrases of
	// rarities, editions and languages, longest first (longestKeys).
	rarityPhrases, editionPhrases, languagePhrases []string
	// suffixRegions are SuffixRegions, lower case.
	suffixRegions []string
	// knownRegions are the region letters a number can carry: the catalog's
	// and the language regions.
	knownRegions map[string]bool
	// productRegions are ProductLanguageRegions, lower case.
	productRegions []string
	// droppedRegions are DroppedRegions, lower case.
	droppedRegions []string
	// openings are NameOpenings, spelled by words.
	openings []alias
	// joining are JoiningWords.
	joining map[string]string
	// bareNumber is BareNumber compiled.
	bareNumber *regexp.Regexp
	// twins are the sets sharing TwinSetsShared cards with a set, by code;
	// setYears the years the sets came out; untrusted the sets whose date is
	// not their print's.
	twins     map[string][]string
	setYears  map[string]int
	untrusted map[string]bool
	// floors are the earliest years a reprint set's print can be from, by
	// set code, read from its name (ReprintFloors); a set with none has no
	// floor.
	floors map[string]int
	// reprintFloors are ReprintFloors, spelled by words.
	reprintFloors map[string]int
	// families are SetFamilies, spelled by words; familyPhrases each set's
	// phrases that name more sets than it: its family words and its name
	// without the year it opens with ("collectors tin").
	families      []yugiohSetFamily
	familyPhrases map[string][]string
	// placeholderColours is PlaceholderColours.
	placeholderColours int
	// codes are the set letters the catalog's numbers open with, spelled by
	// numberWords ("sp13", "yskr", "lob"): a number's region letters are
	// read only after one of them.
	codes map[string]bool
	// promoSets are the codes of PromoSets.
	promoSets map[string]bool
	// rejectNames are the card names, spelled by words, that hold a reject
	// or oddity word ("Pair Cycroid", "Shipping Error"): the word is the
	// name's there.
	rejectNames []string
	// tagPhrases are the words for each tag beyond its slug, and tags its
	// tags, sorted.
	tagPhrases map[string][]string
	tags       []string
	// plain are the rarities that are not foil.
	plain map[string]bool
	// promo are the words that explain a promo product (PromoWords).
	promo []string
	// explaining are the words that explain a product, longest first, by
	// explainedBy's three flags (explainingWords).
	explaining [8][]string
	// marked are the card names that hold a grader's name or a "#", as
	// patterns, with what each is read as.
	marked []markedName
}

// yugiohHouseOnly is what only the house reading of a Yu-Gi-Oh! title reads.
// The marketplace reads through a copy whose yugiohHouseOnly is the zero
// value (withoutHouseReading), so a field added here is cleared with the rest.
type yugiohHouseOnly struct {
	// reprintWords are ReprintWords, longest first.
	reprintWords []string
}

// withoutHouseReading answers a copy of the matcher holding nothing only the
// house reading reads (yugiohHouseOnly the zero value), sharing the catalog's
// index and every other word: the marketplace's (NewYuGiOhMarket).
func (y *YuGiOh) withoutHouseReading() *YuGiOh {
	plain := *y
	plain.yugiohHouseOnly = yugiohHouseOnly{}
	return &plain
}

// markedName is a card name a title is read with written another way: one
// that holds a grader's name ("Sky Striker Ace") or a "#" ("Flying Kamakiri
// #1"), so neither is read out of it.
type markedName struct {
	// pattern finds the name, its words with any marks between.
	pattern *regexp.Regexp
	// written is what it is read as: its words joined by dashes.
	written string
}

// NewYuGiOh indexes the backend's products by number, those TCGplayer does
// not sell included, and loads the reject phrases and word lists.
func NewYuGiOh(b *matcher.Backend) (*YuGiOh, error) {
	y := &YuGiOh{
		backend:       b,
		byNumber:      map[string][]*yugiohCard{},
		byNoRegion:    map[string][]*yugiohCard{},
		byNoSet:       map[string][]*yugiohCard{},
		setPhrases:    setWords{},
		codePhrases:   map[string][]string{},
		rarities:      map[string][]string{},
		editions:      map[string]string{},
		languages:     map[string]string{},
		regions:       map[string]string{},
		tagPhrases:    map[string][]string{},
		spellings:     map[string][]string{},
		plain:         map[string]bool{},
		knownRegions:  map[string]bool{},
		setYears:      map[string]int{},
		familyPhrases: map[string][]string{},
		untrusted:     map[string]bool{},
		floors:        map[string]int{},
		reprintFloors: map[string]int{},
		codes:         map[string]bool{},
		promoSets:     map[string]bool{},
	}
	y.cardKey = keyedBy(yugiohNumberWords)
	var rejects rejectsFile
	err := readData("data/yugioh_rejects.json", &rejects)
	if err != nil {
		return nil, err
	}
	y.rejects = phrases(rejects.Phrases)
	y.notNumbered = phrases(rejects.NotCardNumbersAfter)
	y.lots, err = compileAll("data/yugioh_rejects.json", rejects.Patterns)
	if err != nil {
		return nil, err
	}
	var vocabulary yugiohWords
	err = readData("data/yugioh_words.json", &vocabulary)
	if err != nil {
		return nil, err
	}
	y.serials, err = compileAll("data/yugioh_words.json", vocabulary.SerialPatterns)
	if err != nil {
		return nil, err
	}
	y.serialNames = serialNamesPattern(vocabulary.SerialNames)
	y.grades, err = readGradeWords()
	if err != nil {
		return nil, err
	}
	err = y.readVocabulary(&vocabulary)
	if err != nil {
		return nil, err
	}
	for _, set := range vocabulary.PromoSets {
		known, err := b.GetSet(set.Code)
		if err != nil || known.Name != set.Name {
			y.problems = append(y.problems, fmt.Sprintf("data/yugioh_words.json: promo set %s %q is not "+
				"the catalog's: not read", set.Code, set.Name))
			continue
		}
		y.promoSets[set.Code] = true
	}
	optional := phrases(vocabulary.OptionalSetPhrases)
	marked, rejectNames := map[string]bool{}, map[string]bool{}
	for _, code := range b.GetAllSets() {
		set, err := b.GetSet(code)
		if err != nil {
			return nil, fmt.Errorf("set %s: %w", code, err)
		}
		family := y.familyWords(set.Name)
		y.addSet(set, optional, slices.Concat(phrases(vocabulary.SetWords[code]), family))
		y.familyPhrases[code] = append(y.familyPhrases[code], family...)
		if len(set.ReleaseDate) >= 4 {
			y.setYears[code], _ = strconv.Atoi(set.ReleaseDate[:4])
		}
		for phrase, floor := range y.reprintFloors {
			if hasPhrase(words(set.Name), phrase) && (y.floors[code] == 0 || floor < y.floors[code]) {
				y.floors[code] = floor
			}
		}
		for i := range set.Cards {
			y.addCard(&set.Cards[i], code, set.Type == setTypePromo || y.promoSets[code])
			name := words(set.Cards[i].Name)
			if holdsGrader(name) || strings.Contains(set.Cards[i].Name, "#") {
				marked[name] = true
			}
			// Every spelling the name gate takes: "Dark Hex-Sealed Fusion" is
			// "The Dark - Hex-Sealed Fusion" too.
			for _, spelled := range y.nameSpellings(set.Cards[i].Name) {
				if slices.ContainsFunc(slices.Concat(y.rejects, y.oddities),
					func(phrase string) bool { return hasPhrase(spelled, phrase) }) {
					rejectNames[spelled] = true
				}
			}
		}
	}
	unread, problems := y.setWordingProblems(vocabulary)
	y.problems = append(y.problems, problems...)
	for _, letters := range unread {
		delete(y.codePhrases, numberWords(letters))
	}
	y.rejectNames = longestFirst(slices.Collect(maps.Keys(rejectNames)))
	for _, name := range slices.Sorted(maps.Keys(marked)) {
		var spelled []string
		for _, word := range strings.Fields(name) {
			if mark, joins := y.joining[word]; joins {
				word = "(?:" + regexp.QuoteMeta(word) + "|" + regexp.QuoteMeta(mark) + ")"
			}
			spelled = append(spelled, word)
		}
		pattern := regexp.MustCompile(`(?i)\b` + strings.Join(spelled, `\W+`) + `\b`)
		y.marked = append(y.marked, markedName{pattern, strings.Join(strings.Fields(name), "-")})
	}
	y.twins = y.twinsSharing(vocabulary.TwinSetsShared)
	y.rarityPhrases, y.editionPhrases = longestKeys(y.rarities), longestKeys(y.editions)
	y.languagePhrases = longestKeys(y.languages)
	y.tags = slices.Sorted(maps.Keys(y.tagPhrases))
	return y, nil
}

// twinsSharing pairs the sets that share at least the cards given, by number
// and name: a print and its reprint. It answers each set's twins, sorted.
func (y *YuGiOh) twinsSharing(shared int) map[string][]string {
	cards := map[[2]string][]string{}
	for _, products := range y.byNumber {
		for _, product := range products {
			key := [2]string{product.number, product.name}
			if !slices.Contains(cards[key], product.set) {
				cards[key] = append(cards[key], product.set)
			}
		}
	}
	pairs := map[[2]string]int{}
	for _, sets := range cards {
		for _, a := range sets {
			for _, b := range sets {
				if a < b {
					pairs[[2]string{a, b}]++
				}
			}
		}
	}
	twins := map[string][]string{}
	for pair, count := range pairs {
		if count >= shared {
			twins[pair[0]] = append(twins[pair[0]], pair[1])
			twins[pair[1]] = append(twins[pair[1]], pair[0])
		}
	}
	for _, sets := range twins {
		slices.Sort(sets)
	}
	return twins
}

// readVocabulary loads the word lists of data/yugioh_words.json, refusing a
// rarity or an edition the catalog does not have: a house's abbreviation is
// read only as a rarity that exists.
func (y *YuGiOh) readVocabulary(vocabulary *yugiohWords) error {
	for phrase, rarities := range vocabulary.Rarities {
		for _, rarity := range rarities {
			name := matcher.RarityName(rarity)
			if !slices.Contains(y.backend.Rarities, name) {
				return fmt.Errorf("data/yugioh_words.json: %q names the rarity %q, which the catalog does not have",
					phrase, rarity)
			}
			y.rarities[words(phrase)] = append(y.rarities[words(phrase)], name)
		}
	}
	for phrase, edition := range vocabulary.Editions {
		finish, known := matcher.FinishOf(matcher.FinishSlug(edition))
		if !known || finish.Run == "" {
			return fmt.Errorf("data/yugioh_words.json: %q names the edition %q, which is no print run", phrase, edition)
		}
		y.editions[words(phrase)] = finish.TCGplayer
	}
	for phrase, language := range vocabulary.Languages {
		y.languages[words(phrase)] = language
	}
	for letters, language := range vocabulary.LanguageRegions {
		y.regions[strings.ToLower(letters)] = language
	}
	for _, letters := range vocabulary.SuffixRegions {
		if y.regions[strings.ToLower(letters)] == "" {
			return fmt.Errorf("data/yugioh_words.json: suffix region %q names no language", letters)
		}
		y.suffixRegions = append(y.suffixRegions, strings.ToLower(letters))
	}
	for _, opening := range vocabulary.NameOpenings {
		y.openings = append(y.openings, alias{words(opening.From), words(opening.To)})
	}
	y.joining = vocabulary.JoiningWords
	var err error
	y.bareNumber, err = regexp.Compile(vocabulary.BareNumber)
	if err != nil || vocabulary.BareNumber == "" {
		return fmt.Errorf("data/yugioh_words.json: bare_number %q: %v", vocabulary.BareNumber, err)
	}
	if vocabulary.TwinSetsShared < 2 {
		return fmt.Errorf("data/yugioh_words.json: twin_sets_shared %d: two sets share at least two cards to be twins",
			vocabulary.TwinSetsShared)
	}
	for _, code := range vocabulary.UntrustedReleaseDates {
		y.untrusted[code] = true
	}
	for phrase, floor := range vocabulary.ReprintFloors {
		y.reprintFloors[words(phrase)] = floor
	}
	y.reprintWords = phrases(vocabulary.ReprintWords)
	for _, family := range vocabulary.SetFamilies {
		y.families = append(y.families, yugiohSetFamily{phrases(family.Names), phrases(family.Words)})
	}
	if vocabulary.PlaceholderColours < 2 {
		return fmt.Errorf(
			"data/yugioh_words.json: placeholder_colours %d: a listing stands beside at least two colours",
			vocabulary.PlaceholderColours)
	}
	y.placeholderColours = vocabulary.PlaceholderColours
	for region := range y.regions {
		y.knownRegions[region] = true
	}
	for _, letters := range vocabulary.DroppedRegions {
		y.droppedRegions = append(y.droppedRegions, strings.ToLower(letters))
	}
	for _, letters := range vocabulary.ProductLanguageRegions {
		if y.regions[strings.ToLower(letters)] == "" {
			return fmt.Errorf("data/yugioh_words.json: product language region %q names no language", letters)
		}
		y.productRegions = append(y.productRegions, strings.ToLower(letters))
	}
	for name, list := range vocabulary.NameSpellings {
		y.spellings[words(name)] = phrases(list)
	}
	for code, list := range vocabulary.CodeWords {
		y.codePhrases[numberWords(code)] = phrases(list)
	}
	for tag, list := range vocabulary.TagPhrases {
		y.tagPhrases[tag] = phrases(list)
	}
	for _, rarity := range vocabulary.PlainRarities {
		y.plain[matcher.RarityName(rarity)] = true
	}
	y.promo = phrases(vocabulary.PromoWords)
	y.explaining = explainingWords(vocabulary, y.promo)
	y.oddities = phrases(vocabulary.NotThePlainCard)
	return nil
}

// addSet lists a set's names: without a trailing "(JMP)", with and without
// its opening year and optional phrases, and its words; never the catalog's
// own code ("LCKC"), as titles write a number's letters (setNamed).
func (y *YuGiOh) addSet(set *matcher.Set, optional, setWords []string) {
	name := words(reCodeInName.ReplaceAllString(set.Name, ""))
	named := []string{name}
	dated := reSetYear.FindStringSubmatch(name)
	if dated != nil {
		named = append(named, dated[1])
		y.familyPhrases[set.Code] = append(y.familyPhrases[set.Code], dated[1])
	}
	for _, phrase := range optional {
		for _, spelled := range slices.Clone(named) {
			named = append(named, leftOut(spelled, phrase)...)
		}
	}
	named = slices.DeleteFunc(named, func(spelled string) bool { return spelled == "" })
	named = append(named, setWords...)
	y.setPhrases.add(set.Code, named)
}

// familyWords answers the words naming the family of a set's name: those of
// every family one of whose names the set's name holds.
func (y *YuGiOh) familyWords(name string) []string {
	var out []string
	for _, family := range y.families {
		if slices.ContainsFunc(family.Names, func(phrase string) bool { return hasPhrase(words(name), phrase) }) {
			out = append(out, family.Words...)
		}
	}
	return out
}

// setWordingProblems answers a problem (CatalogProblems) for the set words of
// a set the catalog lacks and a family name no set name holds, which name no
// set, and for the code words of letters no catalog number opens with, which
// it answers apart (unread) so that they are not read.
func (y *YuGiOh) setWordingProblems(vocabulary yugiohWords) (unread, problems []string) {
	for _, code := range slices.Sorted(maps.Keys(vocabulary.SetWords)) {
		_, err := y.backend.GetSet(code)
		if err != nil {
			problems = append(problems, fmt.Sprintf("data/yugioh_words.json: set words of %s, which the "+
				"catalog does not hold", code))
		}
	}
	for _, family := range vocabulary.SetFamilies {
		for _, name := range family.Names {
			held := slices.ContainsFunc(y.backend.GetAllSets(), func(code string) bool {
				set, err := y.backend.GetSet(code)
				return err == nil && hasPhrase(words(set.Name), words(name))
			})
			if !held {
				problems = append(problems, fmt.Sprintf("data/yugioh_words.json: no set's name holds the "+
					"family %q", name))
			}
		}
	}
	for _, letters := range slices.Sorted(maps.Keys(vocabulary.CodeWords)) {
		if !y.codes[numberWords(letters)] {
			unread = append(unread, letters)
			problems = append(problems, fmt.Sprintf("data/yugioh_words.json: code words of %s, which no "+
				"catalog number opens with: not read", letters))
		}
	}
	return unread, problems
}

// CatalogProblems answers the promo sets and set wordings of the word list
// the catalog does not bear out, each not read; none if all is well.
func (y *YuGiOh) CatalogProblems() []string {
	return y.problems
}

// leftOut answers a name spelled by words with a phrase left out: each
// occurrence alone, and every one ("ghosts from past the 2nd haunting",
// "ghosts from the past 2nd haunting", "ghosts from past 2nd haunting").
func leftOut(name, phrase string) []string {
	fields, spelled := strings.Fields(name), strings.Fields(phrase)
	var at []int
	for i := 0; i+len(spelled) <= len(fields); i++ {
		if slices.Equal(fields[i:i+len(spelled)], spelled) {
			at = append(at, i)
		}
	}
	cut := func(starts ...int) string {
		var kept []string
		for i := 0; i < len(fields); i++ {
			if slices.Contains(starts, i) {
				i += len(spelled) - 1
				continue
			}
			kept = append(kept, fields[i])
		}
		return strings.Join(kept, " ")
	}
	var out []string
	for _, start := range at {
		out = append(out, cut(start))
	}
	if len(at) > 1 {
		out = append(out, cut(at...))
	}
	return out
}

// addCard indexes one product under its number, its number without the
// region's letters and its region's letters and digits alone.
func (y *YuGiOh) addCard(card *matcher.Card, code string, promoSet bool) {
	parts := reYugiohNumber.FindStringSubmatch(card.Number)
	number := yugiohNumberWords(card.Number)
	if number == "" {
		return
	}
	product, _ := strconv.ParseInt(card.Identifiers[idTCGplayerProduct], 10, 64)
	indexed := &yugiohCard{
		card:    card,
		name:    words(card.Name),
		names:   y.nameSpellings(card.Name),
		set:     code,
		product: product,
		number:  number,
		tags:    slices.Clone(card.PromoTypes),
	}
	if card.Watermark != "" {
		indexed.tags = append(indexed.tags, matcher.PromoTypeSlug(card.Watermark))
	}
	label := card.Variant
	indexed.variant = words(label)
	variant := matcher.PromoTypeSlug(label)
	if variant != "" && len(card.PromoTypes) == 0 && !slices.Contains(indexed.tags, variant) {
		// A variant with no promo types is a tag of its own: the product is
		// not the plain card of its number.
		indexed.tags = append(indexed.tags, variant)
	}
	indexed.promo = promoSet || slices.ContainsFunc(indexed.tags, func(tag string) bool {
		return slices.ContainsFunc(y.promo,
			func(word string) bool { return strings.Contains(tag, matcher.PromoTypeSlug(word)) })
	})
	indexed.language = card.Language
	if parts != nil {
		indexed.region = strings.ToLower(parts[2])
		y.knownRegions[indexed.region] = true
		if indexed.language == languageEnglish && slices.Contains(y.productRegions, indexed.region) {
			indexed.language = y.regions[indexed.region]
		}
	}
	y.byNumber[number] = append(y.byNumber[number], indexed)
	if parts == nil {
		return
	}
	indexed.code = numberWords(parts[1])
	if indexed.code != "" {
		y.codes[indexed.code] = true
	}
	digits := strings.TrimLeft(parts[3], "0")
	if digits == "" {
		digits = "0"
	}
	prefix, region := numberWords(parts[1]), strings.ToLower(parts[2])
	if prefix != "" && slices.Contains(y.droppedRegions, region) {
		y.byNoRegion[prefix+digits] = append(y.byNoRegion[prefix+digits], indexed)
	}
	if prefix != "" {
		y.byNoSet[region+digits] = append(y.byNoSet[region+digits], indexed)
	}
}

// nameSpellings answers a card name's spellings, longest first: the name,
// its opening respelled (NameOpenings) and NameSpellings ("Red-Eyes Black
// Dragon").
func (y *YuGiOh) nameSpellings(name string) []string {
	spelled := words(name)
	out := []string{spelled}
	for _, opening := range y.openings {
		rest, found := strings.CutPrefix(spelled, opening.From+" ")
		if found {
			out = append(out, strings.TrimSpace(opening.To+" "+rest))
		}
	}
	out = append(out, y.spellings[spelled]...)
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return slices.Compact(out)
}

// spelledIn answers the spelling of a product's name a text carries, the
// longest, "" for none.
func (c *yugiohCard) spelledIn(text string) string {
	for _, name := range c.names {
		if hasPhrase(text, name) {
			return name
		}
	}
	return ""
}

// yugiohNumberWords spells a number by letters and digits, its last digits
// unpadded ("FOTB-EN018" is "fotben18"); "" for none.
func yugiohNumberWords(number string) string {
	spelled := numberWords(number)
	at := strings.LastIndexFunc(spelled, func(r rune) bool { return r < '0' || r > '9' })
	digits := spelled[at+1:]
	if digits == "" {
		return spelled
	}
	trimmed := strings.TrimLeft(digits, "0")
	if trimmed == "" {
		trimmed = "0"
	}
	return spelled[:at+1] + trimmed
}

// Match finds the product and printing a row's title names. A title naming a
// language other than English, or a number of another language's region the
// catalog does not hold, is refused for it whatever else refuses it, unless
// it matches a product sold in that language ("JPP" numbers are English).
func (y *YuGiOh) Match(row Row) Verdict {
	return run(y, row)
}

// screen keeps card names holding a grader or "#" as written (unmarked),
// cuts the serials, and reads the language of the words or a number's region
// (regionLanguage); a reject word inside a card's name is the name's.
func (y *YuGiOh) screen(row Row) screening {
	title, serial := y.cutSerials(y.unmarked(row.Title), nil)
	title, named := y.cutSerialNames(title)
	serial = serial || named
	whole := words(title)
	language := languageAmong(whole, y.languagePhrases, y.languages)
	for _, number := range []string{y.grades.parse(title).Number, readNumber(row.Number)} {
		if language == "" {
			language = y.regionLanguage(number)
		}
	}
	screened := whole
	screened = withoutEach(screened, y.rejectNames)
	return screening{title: title, serial: serial, whole: whole, screened: screened, language: language}
}

// readTitle reads a bare number (bareNumberOf) where neither the title nor
// the house carries one, and spells the body and the words after the grade.
func (y *YuGiOh) readTitle(reading *titleReading) {
	parsed := reading.parsed
	reading.titled, reading.stated = parsed.Number, readNumber(reading.row.Number)
	if reading.titled == "" && reading.stated == "" {
		reading.titled, parsed.Body = y.bareNumberOf(parsed.Body)
	}
	reading.body = y.readBody(parsed.Body + " " + y.grades.tailWords(parsed.Tail, parsed.Score, reading.slab.Grade))
}

// pickNumber reads the house's number where the title's is missing, names
// no card and no region, or is the same number with fewer letters (fuller);
// a title number of another card disagrees with the stated one.
func (y *YuGiOh) pickNumber(reading *titleReading) numberPick {
	titled, stated := reading.titled, reading.stated
	switch {
	case titled == "" || (stated != "" && len(y.pool(titled)) == 0 && !y.carriesRegion(titled)):
		return pickStated(reading)
	case stated != "" && y.sameYugiohNumber(titled, stated) && y.fuller(stated, titled):
		return pickStated(reading)
	case stated != "" && !y.sameYugiohNumber(titled, stated):
		return disagreeing(titled, true)
	}
	return pickTitled(reading)
}

func (y *YuGiOh) resolveNumber(number string, _ bool, reading *titleReading) Verdict {
	return y.resolve(reading.slab, number, reading.body, reading.language, reading.years)
}

// fuller reports whether a number carries more set and region letters than
// another of the same card and names a card itself.
func (y *YuGiOh) fuller(number, than string) bool {
	letters, _ := y.splitDigits(number)
	other, _ := y.splitDigits(than)
	return len(letters) > len(other) && len(y.pool(number)) > 0
}

// bareNumberOf answers the collector number a title's body carries with no
// "#" before it (BareNumber), and the body without it; "" and the body as
// it is where it carries none or several.
func (y *YuGiOh) bareNumberOf(body string) (string, string) {
	fields := strings.Fields(body)
	at := slices.IndexFunc(fields, y.bareNumber.MatchString)
	if at < 0 || slices.ContainsFunc(fields[at+1:], y.bareNumber.MatchString) {
		return "", body
	}
	number := fields[at]
	return number, strings.Join(slices.Delete(fields, at, at+1), " ")
}

// unmarked rewrites the card names that hold a grader's name or a "#" as
// their words joined by dashes, so neither is read out of them.
func (y *YuGiOh) unmarked(title string) string {
	for _, name := range y.marked {
		title = name.pattern.ReplaceAllString(title, name.written)
	}
	return title
}

// regionLanguage answers the language a number's region names ("JP",
// regionOf), "" for English; a number the catalog holds is its products'
// language ("SP" is none).
func (y *YuGiOh) regionLanguage(number string) string {
	if number == "" {
		return ""
	}
	held := y.byNumber[yugiohNumberWords(number)]
	if len(held) > 0 {
		if held[0].language != languageEnglish {
			return held[0].language
		}
		return ""
	}
	region, known := y.regionOf(number)
	if !known {
		return ""
	}
	return y.regions[region]
}

// regionOf answers a number's region and whether it says one: after its dash, else after the longest known code
// ("DAMAJP100"), never letters inside one ("SP13001"), else a region alone or SuffixRegions ("LOCHJP002");
// digits or a bare known code say none.
func (y *YuGiOh) regionOf(number string) (string, bool) {
	number = strings.TrimSpace(number)
	at := strings.LastIndex(number, "-")
	if at >= 0 {
		parts := reYugiohNumber.FindStringSubmatch(number[at+1:])
		if parts == nil {
			return "", false
		}
		return strings.ToLower(parts[2]), true
	}
	spelled := numberWords(number)
	code := ""
	for known := range y.codes {
		if len(known) > len(code) && len(spelled) > len(known) && strings.HasPrefix(spelled, known) {
			code = known
		}
	}
	parts := reYugiohNumber.FindStringSubmatch(spelled[len(code):])
	if parts == nil || parts[2] == "" {
		return "", false
	}
	letters := parts[2]
	if y.knownRegions[letters] {
		return letters, true
	}
	for _, region := range y.suffixRegions {
		if len(letters) > len(region) && strings.HasSuffix(letters, region) {
			return region, true
		}
	}
	return "", false
}

// carriesRegion reports whether a number carries region letters: after its
// dash, as a region alone, or naming a language ("LOCHJP002").
func (y *YuGiOh) carriesRegion(number string) bool {
	region, known := y.regionOf(number)
	return (known && region != "") || y.regionLanguage(number) != ""
}

// sameYugiohNumber reports whether two numbers are one card's: same digits,
// same region where both say one ("LOB-G001" is no "LOB-001"), and letters
// one of which opens or ends the other ("EN016", "GLAS36").
func (y *YuGiOh) sameYugiohNumber(a, b string) bool {
	if yugiohNumberWords(a) == yugiohNumberWords(b) {
		return true
	}
	regionA, knownA := y.regionOf(a)
	regionB, knownB := y.regionOf(b)
	if knownA && knownB && regionA != regionB {
		return false
	}
	lettersA, digitsA := y.splitDigits(a)
	lettersB, digitsB := y.splitDigits(b)
	if digitsA != digitsB {
		return false
	}
	return strings.HasPrefix(lettersA, lettersB) || strings.HasPrefix(lettersB, lettersA) ||
		strings.HasSuffix(lettersA, lettersB) || strings.HasSuffix(lettersB, lettersA)
}

// splitDigits splits a number into what precedes its card digits and those
// digits unpadded ("TP4-003" is "tp4", "3"; "SP13001" keeps the known code:
// "sp13", "1").
func (y *YuGiOh) splitDigits(number string) (string, string) {
	number = strings.TrimSpace(number)
	if !strings.Contains(number, "-") {
		spelled, code := numberWords(number), ""
		for known := range y.codes {
			if len(known) > len(code) && len(spelled) > len(known) && strings.HasPrefix(spelled, known) {
				code = known
			}
		}
		letters, digits := splitTail(spelled[len(code):])
		return code + letters, digits
	}
	return splitTail(number)
}

// splitTail splits a number into what comes before its last run of digits,
// spelled by numberWords, and that run without its padding zeros.
func splitTail(number string) (string, string) {
	at := strings.LastIndexFunc(number, func(r rune) bool { return r < '0' || r > '9' })
	digits := strings.TrimLeft(number[at+1:], "0")
	if digits == "" && at+1 < len(number) {
		digits = "0"
	}
	return numberWords(number[:at+1]), digits
}

// readBody spells a title's body the way the gates read it: by words, its
// "#number" taken out. The houses' other wordings for a set or a name are
// read where the set and the name are (SetWords, CodeWords, NameSpellings).
func (y *YuGiOh) readBody(raw string) string {
	return words(reNumber.ReplaceAllString(raw, " "))
}

// pool answers the products a number reaches: as written, else without its
// region (DroppedRegions, "FOTB18"), else without its set ("EN039"); the last
// two only where the named set holds the card (resolve).
func (y *YuGiOh) pool(number string) []*yugiohCard {
	key := yugiohNumberWords(number)
	if key == "" {
		return nil
	}
	if found := y.byNumber[key]; len(found) > 0 {
		return found
	}
	if found := y.byNoRegion[key]; len(found) > 0 {
		return found
	}
	return y.byNoSet[key]
}

// resolve finds the product and printing a number and body name through the
// name, variant, set, number, tag, rarity, twin, leftover-words and printing
// gates; language is "" for English.
func (y *YuGiOh) resolve(verdict Verdict, number, body, language string, years yearSpan) Verdict {
	return y.resolveIn(verdict, y.pool(number), body, language, years)
}

// resolveIn is resolve over the products given: a number's, or the
// marketplace's products of the sets a title names.
func (y *YuGiOh) resolveIn(verdict Verdict, pool []*yugiohCard, body, language string, years yearSpan) Verdict {
	named := y.named(pool, body)
	if len(named) == 0 {
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	longer := shadowing(pool, named, body)
	if len(longer) > 0 {
		// The number holds a card whose name holds the one the title spells,
		// and the title does not spell it: "Luster Dragon" of LOD-050, which
		// is "Luster Dragon #2" as well.
		return ambiguous(verdict, ReasonSeveralCards, productsOf(slices.Concat(named, longer)))
	}
	inSet := y.inNamedSet(named, body)
	if len(inSet) == 0 {
		return answer(verdict, Rejected, ReasonNoSetOverlap)
	}
	verdict.Method, verdict.Score = methodNumberNameSetRarity, 1
	numbers := numbersOfYugioh(inSet)
	if len(numbers) > 1 {
		// A number written without its set's or its region's letters names a
		// card only where one card of the named set has those digits and the
		// name.
		return ambiguous(verdict, ReasonSeveralCards, productsOf(inSet))
	}
	if y.uncarried(inSet, body) {
		return answer(verdict, Rejected, ReasonVariant)
	}
	var tagged []*yugiohCard
	for _, candidate := range inSet {
		if y.titled(candidate, inSet, body) {
			tagged = append(tagged, candidate)
		}
	}
	if len(tagged) == 0 {
		reason, candidates := ReasonVariant, productsOf(inSet)
		ofRarity, rarityNamed := y.ofRarity(inSet, body)
		if rarityNamed && len(ofRarity) > 0 {
			// The products of the rarity named: the untagged one and its tagged
			// copies (MAMO-EN001's Ultra Rare and Extended Art Ultra Rare).
			candidates = productsOf(ofRarity)
		}
		variants, _ := y.ofRarity(y.ofEdition(inSet, body), body)
		if len(variants) > 1 &&
			!slices.ContainsFunc(variants, func(candidate *yugiohCard) bool { return !y.wearsTelling(candidate) }) {
			// Every product the rarity and edition leave wears a variant, and
			// the title names none of them: RA04-EN106's Arkana and 6th to 9th
			// Arts.
			reason, candidates = ReasonSeveralCards, productsOf(variants)
		}
		return ambiguous(verdict, reason, candidates)
	}
	tagged = y.ofEdition(tagged, body)
	if len(tagged) == 0 {
		return ambiguous(verdict, ReasonPrinting, productsOf(inSet))
	}
	kept, rarityNamed := y.ofRarity(tagged, body)
	switch {
	case len(kept) == 0:
		candidates := productsOf(tagged)
		ofRarity, _ := y.ofRarity(inSet, body)
		if len(ofRarity) > 0 {
			// The products of the rarity named, which the tags left none of:
			// the untagged one and its tagged copies.
			candidates = productsOf(ofRarity)
		}
		return ambiguous(verdict, ReasonVariant, candidates)
	case len(kept) > 1 && y.allTwins(kept):
		// A print and its reprint, both named (the number's set letters name
		// both): the year must tell them apart.
		dated := cmp.Or(y.datedPrint(kept, years), y.reprintNamed(kept, body, years))
		if dated == nil {
			return ambiguous(verdict, ReasonYear, productsOf(kept))
		}
		kept = []*yugiohCard{dated}
	case len(kept) > 1:
		return ambiguous(verdict, ReasonSeveralCards, productsOf(kept))
	}
	chosen := kept[0]
	if !rarityNamed && len(raritiesOfYugioh(inSet)) > 1 {
		// A title naming no rarity names a product only where its number
		// holds the card in one rarity in the set.
		return ambiguous(verdict, ReasonSeveralCards, productsOf(inSet))
	}
	if chosen.product == 0 {
		// The title names a product TCGplayer does not sell: there is nothing
		// to file it under, and its siblings are other products.
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	prints := []*yugiohCard{chosen}
	twins := y.unsettledTwins(chosen, body, years)
	if len(twins) > 0 {
		// The title names a card its set shares with a twin set, and its words
		// do not say which print: the year decides, whichever of the two set
		// names the title spelled, as both name the one set.
		prints = append(twins, chosen)
		dated := cmp.Or(y.datedPrint(prints, years), y.reprintNamed(prints, body, years))
		if dated == nil || dated.product == 0 {
			return ambiguous(verdict, ReasonYear, productsOf(prints))
		}
		chosen = dated
	}
	if y.familyNamed(chosen, body) && !y.fitsYear(chosen, years) {
		// The title names the set only by words naming its family ("Collector
		// Tins"), and its year is not the set's: it names another of them.
		return ambiguous(verdict, ReasonYear, []int64{chosen.product})
	}
	if chosen.language != cmp.Or(language, languageEnglish) {
		// No match is of another language than the row's, whichever number or
		// word says it: a stated "DAMA-JP100" beside a title's "#DAMA100" is
		// no English Stardust Dragon.
		verdict.Candidates = nil
		return answer(verdict, Rejected, ReasonLanguage)
	}
	rest := y.restOf(chosen, prints, body)
	if y.reprinted(chosen, years) {
		rest = withoutEach(rest, y.reprintWords)
	}
	left, edition := y.unexplained(chosen, rest)
	if len(left) > 0 {
		return ambiguous(verdict, ReasonUnexplained, []int64{chosen.product})
	}
	if dated := y.yearNamedTwins(chosen, body, years); len(dated) > 0 {
		// The title spells the card as only this print does, and its year names
		// a twin's ("2002" beside the 25th Anniversary Edition's spelling): the
		// name does not tell a print from its twin against the year.
		return ambiguous(verdict, ReasonYear, productsOf(append(dated, chosen)))
	}
	return printedAs(y.backend, verdict, chosen.product, chosen.card, edition)
}

// wearsTelling reports whether a product wears a tag another product of its
// number lacks.
func (y *YuGiOh) wearsTelling(candidate *yugiohCard) bool {
	return slices.ContainsFunc(candidate.tags, func(tag string) bool { return y.telling(candidate, tag) })
}

// unsettledTwins answers the twin prints of the chosen one (twinsOf) whose
// name the title spells too and that the year (yearSettles) does not tell
// apart.
func (y *YuGiOh) unsettledTwins(chosen *yugiohCard, body string, years yearSpan) []*yugiohCard {
	return slices.DeleteFunc(y.twinsOf(chosen, body), func(twin *yugiohCard) bool {
		return twin.spelledIn(body) == "" || y.yearSettles(chosen, twin, years)
	})
}

// yearNamedTwins answers the twin prints of the chosen one (twinsOf) whose
// name the title does not spell and that the row's years name over it
// (yearSettles): the chosen print's spelling is no answer to its year.
func (y *YuGiOh) yearNamedTwins(chosen *yugiohCard, body string, years yearSpan) []*yugiohCard {
	return slices.DeleteFunc(y.twinsOf(chosen, body), func(twin *yugiohCard) bool {
		return twin.spelledIn(body) != "" || !y.yearSettles(twin, chosen, years)
	})
}

// twinsOf answers the twin prints (a reprint and its original) of the chosen
// one's number, rarity, language and edition that no word of the title tells
// apart from it (wordsSettle), whichever name each spells.
func (y *YuGiOh) twinsOf(chosen *yugiohCard, body string) []*yugiohCard {
	_, edition := y.editionIn(y.rest(chosen, body))
	var out []*yugiohCard
	for _, twin := range y.byNumber[chosen.number] {
		if !slices.Contains(y.twins[chosen.set], twin.set) || twin.card.Rarity != chosen.card.Rarity ||
			twin.language != chosen.language {
			continue
		}
		if edition != "" && edition != editionSeveral &&
			!slices.ContainsFunc(printingsOf(twin.card), func(finish matcher.Finish) bool {
				return finish.TCGplayer == edition
			}) {
			continue
		}
		if y.wordsSettle(chosen, twin, body) {
			continue
		}
		out = append(out, twin)
	}
	return out
}

// datedPrint answers the one print of twin sets the row's years settle
// against every other (yearSettles), nil for none or several.
func (y *YuGiOh) datedPrint(prints []*yugiohCard, years yearSpan) *yugiohCard {
	dated := slices.DeleteFunc(slices.Clone(prints), func(candidate *yugiohCard) bool {
		return slices.ContainsFunc(prints, func(other *yugiohCard) bool {
			return other != candidate && !y.yearSettles(candidate, other, years)
		})
	})
	if len(dated) != 1 {
		return nil
	}
	return dated[0]
}

// reprinted reports whether a product is a reprint set's print (its name
// holds a ReprintFloors phrase) a row's years are all no earlier than: its
// floor and its set's release.
func (y *YuGiOh) reprinted(candidate *yugiohCard, years yearSpan) bool {
	floor := y.floors[candidate.set]
	return floor != 0 && years.from != 0 && years.from >= max(floor, y.setYears[candidate.set])
}

// reprintNamed answers the one print of twin sets a title's reprint word
// names (ReprintWords): the only one reprinted, where every other is of no
// reprint set; nil where the title says none, or another print could be one.
func (y *YuGiOh) reprintNamed(prints []*yugiohCard, body string, years yearSpan) *yugiohCard {
	var named *yugiohCard
	for _, print := range prints {
		if !slices.ContainsFunc(y.reprintWords, func(word string) bool { return hasPhrase(y.rest(print, body), word) }) {
			return nil
		}
		switch {
		case y.reprinted(print, years) && named == nil:
			named = print
		case y.floors[print.set] != 0:
			return nil
		}
	}
	return named
}

// restOf answers a title's body without the phrases naming the set of any
// of the prints given (a print and its twins name one set) and then the
// product's name.
func (y *YuGiOh) restOf(candidate *yugiohCard, prints []*yugiohCard, body string) string {
	rest := body
	for _, each := range prints {
		for _, phrase := range y.namingSet(each) {
			for hasPhrase(rest, phrase) && candidate.spelledIn(without(rest, phrase)) != "" {
				rest = without(rest, phrase)
			}
		}
	}
	return without(rest, candidate.spelledIn(rest))
}

// allTwins reports whether the products given are one card of twin sets:
// the same number, name and rarity, each set a twin of every other's.
func (y *YuGiOh) allTwins(cards []*yugiohCard) bool {
	for _, a := range cards {
		for _, b := range cards {
			if a == b {
				continue
			}
			if a.number != b.number || a.name != b.name || a.card.Rarity != b.card.Rarity ||
				!slices.Contains(y.twins[a.set], b.set) {
				return false
			}
		}
	}
	return true
}

// wordsSettle reports whether a title names a product apart from its twin by
// a word (no number) of its set's phrase the twin's lacks ("2020 Date
// Reprint", not the "1" of "Retro Pack 1"), or a tag the twin lacks.
func (y *YuGiOh) wordsSettle(chosen, twin *yugiohCard, body string) bool {
	theirs := strings.Fields(strings.Join(y.namingSet(twin), " "))
	for _, phrase := range y.namingSet(chosen) {
		if !hasPhrase(body, phrase) || chosen.spelledIn(without(body, phrase)) == "" {
			continue
		}
		if slices.ContainsFunc(strings.Fields(phrase), func(word string) bool {
			return !digitsOnly(word) && !slices.Contains(theirs, word)
		}) {
			return true
		}
	}
	named := without(body, chosen.spelledIn(body))
	return slices.ContainsFunc(chosen.tags, func(tag string) bool {
		return !slices.Contains(twin.tags, tag) && y.tagNamed(named, tag)
	})
}

// yearSettles reports whether a row's years name a print over its twin: near its trusted date and not the twin's,
// or, for the earlier, more than a year before the twin's earliest date, its trusted date or its name's year,
// whichever is earlier (a 2018 slab is no 2020 Date Reprint).
func (y *YuGiOh) yearSettles(chosen, twin *yugiohCard, years yearSpan) bool {
	if years.from == 0 {
		return false
	}
	mine, theirs := y.setYears[chosen.set], y.setYears[twin.set]
	if mine == 0 || theirs == 0 {
		return false
	}
	if !y.untrusted[chosen.set] && !y.untrusted[twin.set] && years.near(mine, twinYearsApart) &&
		!years.near(theirs, twinYearsApart) {
		return true
	}
	if !y.earlier(chosen, twin) {
		return false
	}
	later := y.floors[twin.set]
	if !y.untrusted[twin.set] && (later == 0 || theirs < later) {
		later = theirs
	}
	return later != 0 && years.to < later-twinYearsApart
}

// earlier reports whether a product's print came before its twin's: the twin
// is a reprint by its name (ReprintFloors) and the product's is not, or,
// neither or both being one, its set is dated earlier.
func (y *YuGiOh) earlier(chosen, twin *yugiohCard) bool {
	mine, theirs := y.floors[chosen.set] != 0, y.floors[twin.set] != 0
	if mine != theirs {
		return theirs
	}
	return y.setYears[chosen.set] < y.setYears[twin.set]
}

// named answers the products of a pool whose name the body spells, a longer
// name winning over one inside it ("Dark Magician Girl" over "Dark
// Magician").
func (y *YuGiOh) named(pool []*yugiohCard, body string) []*yugiohCard {
	var named []*yugiohCard
	for _, candidate := range pool {
		if candidate.spelledIn(body) != "" {
			named = append(named, candidate)
		}
	}
	return outnamed(named, func(candidate *yugiohCard) string { return candidate.spelledIn(body) })
}

// shadowing answers the products of a pool with a number of one of the
// products named whose name holds that product's name and is not spelled by
// the body: a title spelling the shorter name may mean either.
func shadowing(pool, named []*yugiohCard, body string) []*yugiohCard {
	var out []*yugiohCard
	for _, other := range pool {
		shadows := slices.ContainsFunc(named, func(candidate *yugiohCard) bool {
			return other.number == candidate.number && other.name != candidate.name &&
				hasPhrase(other.name, candidate.spelledIn(body))
		})
		if shadows && other.spelledIn(body) == "" {
			out = append(out, other)
		}
	}
	return out
}

// setNamed answers the phrase by which a title's body names a product's
// set, the longest it spells with the product's name still spelled outside
// it, "" when it names it by none.
func (y *YuGiOh) setNamed(body string, candidate *yugiohCard) string {
	for _, phrase := range y.namingSet(candidate) {
		if hasPhrase(body, phrase) && candidate.spelledIn(without(body, phrase)) != "" {
			return phrase
		}
	}
	return ""
}

// namingSet answers the phrases naming a product's set, longest first: the
// set's, its number's letters ("TDGS") and CodeWords, letters naming every
// set holding the number.
func (y *YuGiOh) namingSet(candidate *yugiohCard) []string {
	if candidate.code == "" || digitsOnly(candidate.code) {
		// A code of digits alone ("2018" of "2018-JPP01") reads as a year in a
		// title, not as a set.
		return y.setPhrases[candidate.set]
	}
	out := slices.Concat(y.setPhrases[candidate.set], []string{candidate.code}, y.codePhrases[candidate.code])
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

// inNamedSet keeps the products whose set the title names, a set named by a
// phrase inside another's ("Legend of Blue Eyes White Dragon" inside its
// "25th Anniversary Edition") losing to it.
func (y *YuGiOh) inNamedSet(named []*yugiohCard, body string) []*yugiohCard {
	spelled := map[*yugiohCard]string{}
	for _, candidate := range named {
		phrase := y.setNamed(body, candidate)
		if phrase != "" {
			spelled[candidate] = phrase
		}
	}
	var out []*yugiohCard
	for _, candidate := range named {
		phrase, found := spelled[candidate]
		if !found {
			continue
		}
		inside := slices.ContainsFunc(slices.Collect(maps.Values(spelled)), func(longer string) bool {
			return longer != phrase && hasPhrase(longer, phrase)
		})
		if !inside {
			out = append(out, candidate)
		}
	}
	return out
}

// familyNamed reports whether a title names a product's set only by phrases
// naming more sets than it (familyPhrases): no other phrase of its set, its
// number's letters or their words.
func (y *YuGiOh) familyNamed(candidate *yugiohCard, body string) bool {
	family := false
	for _, phrase := range y.namingSet(candidate) {
		if !hasPhrase(body, phrase) || candidate.spelledIn(without(body, phrase)) == "" {
			continue
		}
		if !slices.Contains(y.familyPhrases[candidate.set], phrase) {
			return false
		}
		family = true
	}
	return family
}

// fitsYear reports whether a row's years fit a product's set: no earlier
// than its release, as a reprint set's print is read (reprinted), and within
// twinYearsApart of it, as twins are told apart; a row of no year fits.
func (y *YuGiOh) fitsYear(candidate *yugiohCard, years yearSpan) bool {
	year := y.setYears[candidate.set]
	return years.from == 0 || (year != 0 && years.to >= year && years.near(year, twinYearsApart))
}

// numbersOfYugioh answers the distinct numbers of the products given.
func numbersOfYugioh(cards []*yugiohCard) []string {
	var out []string
	for _, candidate := range cards {
		if !slices.Contains(out, candidate.number) {
			out = append(out, candidate.number)
		}
	}
	return out
}

// raritiesOfYugioh answers the distinct rarities of the products given.
func raritiesOfYugioh(cards []*yugiohCard) []string {
	var out []string
	for _, candidate := range cards {
		if !slices.Contains(out, candidate.card.Rarity) {
			out = append(out, candidate.card.Rarity)
		}
	}
	return out
}

// rest answers a title's body without every phrase that names a product's
// set and then its name.
func (y *YuGiOh) rest(candidate *yugiohCard, body string) string {
	rest := body
	for _, phrase := range y.namingSet(candidate) {
		for hasPhrase(rest, phrase) && candidate.spelledIn(without(rest, phrase)) != "" {
			rest = without(rest, phrase)
		}
	}
	return without(rest, candidate.spelledIn(rest))
}

// tagNamed reports whether a text names a tag: by its slug's words, which
// slugRun reads, or by one of its TagPhrases.
func (y *YuGiOh) tagNamed(text, tag string) bool {
	if hasSlug(text, tag) {
		return true
	}
	return slices.ContainsFunc(y.tagPhrases[tag], func(phrase string) bool { return hasPhrase(text, phrase) })
}

// untagged takes out of a text the words that name a tag.
func (y *YuGiOh) untagged(text, tag string) string {
	text = withoutEach(text, y.tagPhrases[tag])
	return unlabelled(text, []string{tag})
}

// uncarried reports whether the title outside names and sets names a tag
// (TagPhrases) none of the products carries, as an unsold European print.
func (y *YuGiOh) uncarried(candidates []*yugiohCard, body string) bool {
	for _, tag := range y.tags {
		carried := slices.ContainsFunc(candidates, func(candidate *yugiohCard) bool {
			return slices.Contains(candidate.tags, tag)
		})
		if carried {
			continue
		}
		for _, candidate := range candidates {
			if y.tagNamed(y.rest(candidate, body), tag) {
				return true
			}
		}
	}
	return false
}

// titled reports whether the title names a product's tags exactly: each that
// tells it apart named outside the card's name, and each sibling tag named its
// own; a colourless listing or a pack card under "Promo" is not named.
func (y *YuGiOh) titled(candidate *yugiohCard, siblings []*yugiohCard, body string) bool {
	coloured := slices.DeleteFunc(slices.Clone(y.byNumber[candidate.number]), func(other *yugiohCard) bool {
		return other.card.Watermark == "" || !carriesAll(other, candidate.tags)
	})
	if candidate.card.Watermark == "" && len(coloured) >= y.placeholderColours {
		// A colourless product beside two or more coloured ones carrying its tags
		// is a placeholder listing (LDS3-EN087's Blue and Red); one colour beside
		// a plain product (BLC1's Silver) is a print named by its words.
		return false
	}
	if slices.ContainsFunc(y.byNumber[candidate.number], func(other *yugiohCard) bool {
		return other != candidate && other.set == candidate.set && other.card.Rarity == candidate.card.Rarity &&
			carriesAll(other, candidate.tags) && !carriesAll(candidate, other.tags) &&
			len(y.ofEdition([]*yugiohCard{other}, body)) > 0
	}) {
		// Houses leave the variant out: a title naming none is no more this
		// product than a sibling with its tags and one more (MAGO-EN010's plain
		// and Alternate Art), unsold ones counted; naming the extra tag picks it.
		// A sibling not printed in the edition named is not one (TAEV-EN006's
		// Unlimited-only misprint of a 1st Edition title).
		return false
	}
	rest := y.rest(candidate, body)
	if !candidate.promo && slices.ContainsFunc(y.promo, func(word string) bool { return hasPhrase(rest, word) }) &&
		slices.ContainsFunc(y.byNumber[candidate.number], func(other *yugiohCard) bool { return other.promo }) {
		// A title saying "Promo" of a number with a promotion copy names that
		// copy, never the pack card (SDY-004's Sample Promo).
		return false
	}
	named := without(body, candidate.spelledIn(body))
	for _, tag := range candidate.tags {
		if y.telling(candidate, tag) && !y.tagNamed(named, tag) {
			return false
		}
	}
	for _, sibling := range siblings {
		for _, tag := range sibling.tags {
			if !slices.Contains(candidate.tags, tag) && y.tagNamed(rest, tag) {
				return false
			}
		}
	}
	return true
}

// carriesAll reports whether a product carries every tag given.
func carriesAll(product *yugiohCard, tags []string) bool {
	return !slices.ContainsFunc(tags, func(tag string) bool { return !slices.Contains(product.tags, tag) })
}

// ofRarity keeps the products whose rarity every rarity wording the title
// carries outside the set's name and the card's may mean, and reports
// whether it carried one.
func (y *YuGiOh) ofRarity(candidates []*yugiohCard, body string) ([]*yugiohCard, bool) {
	var kept []*yugiohCard
	named := false
	for _, candidate := range candidates {
		wordings := y.raritiesIn(y.rest(candidate, body))
		if len(wordings) > 0 {
			named = true
		}
		if !slices.ContainsFunc(wordings,
			func(phrase string) bool { return !slices.Contains(y.rarities[phrase], candidate.card.Rarity) }) {
			kept = append(kept, candidate)
		}
	}
	return kept, named
}

// telling reports whether a product's tag tells it from another of its
// number, so a title must name it; one every product carries the number says.
func (y *YuGiOh) telling(candidate *yugiohCard, tag string) bool {
	return slices.ContainsFunc(y.byNumber[candidate.number], func(other *yugiohCard) bool {
		return !slices.Contains(other.tags, tag)
	})
}

// ofEdition keeps the products sold in the edition the title names outside
// the set's and card's names; no edition, or two, keeps them all.
func (y *YuGiOh) ofEdition(candidates []*yugiohCard, body string) []*yugiohCard {
	var kept []*yugiohCard
	for _, candidate := range candidates {
		_, edition := y.editionIn(y.rest(candidate, body))
		if edition == "" || edition == editionSeveral ||
			slices.ContainsFunc(printingsOf(candidate.card), func(finish matcher.Finish) bool {
				return finish.TCGplayer == edition
			}) {
			kept = append(kept, candidate)
		}
	}
	return kept
}

// editionIn takes the edition wordings out of a text and answers what is
// left and the edition named: "" for none, editionSeveral for two different.
func (y *YuGiOh) editionIn(text string) (string, string) {
	edition := ""
	for _, phrase := range y.editionPhrases {
		for hasPhrase(text, phrase) {
			text = without(text, phrase)
			if edition != "" && edition != y.editions[phrase] {
				edition = editionSeveral
			} else {
				edition = y.editions[phrase]
			}
		}
	}
	return text, edition
}

// raritiesIn answers the rarity wordings a text carries, longest first, each
// taken out once read.
func (y *YuGiOh) raritiesIn(text string) []string {
	var out []string
	for _, phrase := range y.rarityPhrases {
		for hasPhrase(text, phrase) {
			text = without(text, phrase)
			if !slices.Contains(out, phrase) {
				out = append(out, phrase)
			}
		}
	}
	return out
}

// explainedBy indexes YuGiOh.explaining: whether the product is a promo
// (PromoWords), is not European (NorthAmericanWords) and is foil (FoilWords).
func explainedBy(promo, northAmerican, foil bool) int {
	index := 0
	if promo {
		index |= 1
	}
	if northAmerican {
		index |= 2
	}
	if foil {
		index |= 4
	}
	return index
}

// explainingWords answers, for each explainedBy index, the harmless words and
// the promo (bit 0), North American (1) and foil (2) words, longest first.
func explainingWords(vocabulary *yugiohWords, promo []string) [8][]string {
	harmless := phrases(vocabulary.HarmlessWords)
	added := [3][]string{promo, phrases(vocabulary.NorthAmericanWords), phrases(vocabulary.FoilWords)}
	var out [8][]string
	for index := range out {
		list := slices.Clone(harmless)
		for bit, extra := range added {
			if index&(1<<bit) != 0 {
				list = append(list, extra...)
			}
		}
		slices.SortStableFunc(list, func(a, b string) int { return len(b) - len(a) })
		out[index] = list
	}
	return out
}

// unexplained answers the words of rest the product leaves (not its variant,
// tags, rarity, an edition, language or harmless words) and the edition named:
// "" for none, "several" for two.
func (y *YuGiOh) unexplained(candidate *yugiohCard, rest string) ([]string, string) {
	if candidate.variant != "" {
		rest = without(rest, candidate.variant)
	}
	for _, tag := range candidate.tags {
		rest = y.untagged(rest, tag)
	}
	for _, phrase := range y.rarityPhrases {
		if slices.Contains(y.rarities[phrase], candidate.card.Rarity) {
			rest = withoutAll(rest, phrase)
		}
	}
	rest, edition := y.editionIn(rest)
	rest = withoutWordsOf(rest, y.languagePhrases, y.languages, candidate.language)
	explaining := y.explaining[explainedBy(candidate.promo, !slices.Contains(candidate.tags, tagEuropean),
		!y.plain[candidate.card.Rarity])]
	rest = withoutEach(rest, explaining)
	return slices.DeleteFunc(strings.Fields(rest), func(word string) bool { return word == gap }), edition
}
