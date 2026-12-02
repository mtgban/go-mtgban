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
	// TwinSetsShared is how many cards, by number and name, two sets must
	// share to be twins: a print and its reprint ("Retro Pack" and its "2020
	// Date Reprint"), which a title must tell apart.
	TwinSetsShared int `json:"twin_sets_shared"`
	// UntrustedReleaseDates are the sets whose catalog release date is not
	// the print's (the worldwide reprints dated with the North American
	// sets, the date reprints dated before or long after they came out): a
	// year near their date settles nothing.
	UntrustedReleaseDates []string `json:"untrusted_release_dates"`
	// ReprintFloors are the words of a reprint set's name that say the
	// earliest year its print can be from, with that year: a "2020 Date
	// Reprint" is from 2020 on, a "25th Anniversary Edition" from 2023.
	ReprintFloors map[string]int `json:"reprint_floors"`
	// PlaceholderColours is how many coloured products a number must hold
	// beside a colourless one with no tag for the colourless one to be the
	// catalog's listing of the card before its colours, not a print.
	PlaceholderColours int `json:"placeholder_colours"`
	// ProductLanguageRegions are the region letters that make a product of
	// the catalog a print of that language although the catalog states none:
	// WJMP-JP018 is the Japanese print.
	ProductLanguageRegions []string `json:"product_language_regions"`
	// DroppedRegions are the region letters a title may leave out of a
	// number ("FOTB18" for FOTB-EN018): a number written without region
	// letters reaches only a print of these, never a European or Japanese
	// one ("MRL104" is not MRL-E104).
	DroppedRegions []string `json:"dropped_regions"`
	// SetWords are words a title names a set by that its name does not give,
	// by set code.
	SetWords map[string][]string `json:"set_words"`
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
	// PromoWords say a card was handed out ("Promo"): they explain only a
	// promotion product - of a set the catalog types as a promotion, of a
	// PromoSets set, or with a tag spelling one of them ("samplepromo") - and
	// a title saying one names such a product where its number has one.
	PromoWords []string `json:"promo_words"`
	// PromoSets are the sets whose cards are handed out by nature though the
	// catalog types them as ordinary sets: the tournament packs, the cards
	// that came with a video game, a guide book or a binder, the prize
	// cards. Each names the set by its code and its catalog name, which must
	// agree with the catalog's.
	PromoSets []struct {
		Code string `json:"code"`
		Name string `json:"name"`
	} `json:"promo_sets"`
	// NotThePlainCard are words for a copy the catalog does not sell as a
	// product of its own: an error, a signature, a crimp.
	NotThePlainCard []string `json:"not_the_plain_card"`
	// SerialPatterns are regular expressions for a serial number ("/100",
	// "23/50"); a serial-numbered copy is no catalog product.
	SerialPatterns []string `json:"serial_patterns"`
}

// yugiohRejects is data/yugioh_rejects.json, read as onePieceRejects is.
type yugiohRejects struct {
	// Phrases are words for a product that is no single card: sealed
	// product, a lot, another game.
	Phrases []string `json:"phrases"`
	// Patterns are regular expressions, read without regard to case, for a
	// lot of several cards ("(24 Packs)").
	Patterns []string `json:"patterns"`
	// NotCardNumbersAfter are words after which a "#" number is no card's.
	NotCardNumbersAfter []string `json:"not_card_numbers_after"`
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
	// tags are the catalog's tags of the product (its promo types, its
	// watermark and the variant TCGplayer names it by, "Arkana" of "Dark
	// Magician (Arkana)"): the title must name each that tells it from
	// another product of its number (telling).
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

// YuGiOh matches graded-card titles to the Yu-Gi-Oh! catalog.
type YuGiOh struct {
	// backend is the catalog, and the site's own resolution of a match.
	backend *matcher.Backend
	// byNumber indexes the products by their number spelled by letters and
	// digits ("fotben18"); byNoRegion by it without the region's letters
	// ("fotb18"); byNoSet by the region's letters and digits alone ("en18",
	// "0" of "MFC-000").
	byNumber, byNoRegion, byNoSet map[string][]*yugiohCard
	// setPhrases are the ways a title names each set, by code, longest first.
	setPhrases map[string][]string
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
	// qualifiers are the variant TCGplayer names a printing by, by uuid,
	// read from the backend's names ("dark magician (arkana)").
	qualifiers map[string]string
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
	// tagPhrases are the words for each tag beyond its slug.
	tagPhrases map[string][]string
	// plain are the rarities that are not foil.
	plain map[string]bool
	// harmless, northAmerican, foil and promo are the words that explain a
	// product (HarmlessWords, NorthAmericanWords, FoilWords, PromoWords);
	// oddities name a copy the catalog does not sell; rejects name no
	// single card.
	harmless, northAmerican, foil, promo, oddities, rejects []string
	// lots are the reject patterns and serials the serial number patterns.
	lots, serials []*regexp.Regexp
	// notNumbered are the words after which a "#" number is no card's.
	notNumbered []string
	// marked are the card names that hold a grader's name or a "#", as
	// patterns, with what each is read as.
	marked []markedName
	// grades are the grade words a title's tail is read without.
	grades gradeWords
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
		setPhrases:    map[string][]string{},
		codePhrases:   map[string][]string{},
		rarities:      map[string][]string{},
		editions:      map[string]string{},
		languages:     map[string]string{},
		regions:       map[string]string{},
		tagPhrases:    map[string][]string{},
		spellings:     map[string][]string{},
		plain:         map[string]bool{},
		knownRegions:  map[string]bool{},
		qualifiers:    map[string]string{},
		twins:         map[string][]string{},
		setYears:      map[string]int{},
		untrusted:     map[string]bool{},
		floors:        map[string]int{},
		reprintFloors: map[string]int{},
		codes:         map[string]bool{},
		promoSets:     map[string]bool{},
	}
	var rejects yugiohRejects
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
			return nil, fmt.Errorf("data/yugioh_words.json: promo set %s %q is not the catalog's", set.Code, set.Name)
		}
		y.promoSets[set.Code] = true
	}
	y.readQualifiers()
	optional := phrases(vocabulary.OptionalSetPhrases)
	marked, rejectNames := map[string]bool{}, map[string]bool{}
	for _, code := range b.GetAllSets() {
		set, err := b.GetSet(code)
		if err != nil {
			return nil, fmt.Errorf("set %s: %w", code, err)
		}
		y.addSet(set, optional, phrases(vocabulary.SetWords[code]))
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
				if slices.ContainsFunc(slices.Concat(y.rejects, y.oddities), func(phrase string) bool { return hasPhrase(spelled, phrase) }) {
					rejectNames[spelled] = true
				}
			}
		}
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
	y.findTwins(vocabulary.TwinSetsShared)
	return y, nil
}

// readQualifiers reads the variant TCGplayer names each printing by off the
// backend's names: the loader files "Dark Magician (Arkana)" for the
// printings of RA04-EN106 sold under it, and the matcher's Card has no field
// for it.
func (y *YuGiOh) readQualifiers() {
	for _, name := range y.backend.AllLowerNames {
		if !strings.HasSuffix(name, ")") || !strings.Contains(name, " (") {
			continue
		}
		for _, uuid := range y.backend.Hashes[matcher.Normalize(name)] {
			y.qualifiers[uuid] = name
		}
	}
}

// variantOf answers the variant TCGplayer names a product by, "" for none:
// what its name in the backend carries in parentheses after the card's.
func (y *YuGiOh) variantOf(card *matcher.Card) string {
	for _, uuid := range slices.Sorted(maps.Values(card.FoilUUIDs)) {
		qualified, found := strings.CutPrefix(y.qualifiers[uuid], strings.ToLower(card.Name)+" (")
		if found {
			return strings.TrimSuffix(qualified, ")")
		}
	}
	return ""
}

// findTwins pairs the sets that share at least the cards given, by number
// and name: a print and its reprint.
func (y *YuGiOh) findTwins(shared int) {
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
	for pair, count := range pairs {
		if count >= shared {
			y.twins[pair[0]] = append(y.twins[pair[0]], pair[1])
			y.twins[pair[1]] = append(y.twins[pair[1]], pair[0])
		}
	}
}

// readVocabulary loads the word lists of data/yugioh_words.json, refusing a
// rarity or an edition the catalog does not have: a house's abbreviation is
// read only as a rarity that exists.
func (y *YuGiOh) readVocabulary(vocabulary *yugiohWords) error {
	for phrase, rarities := range vocabulary.Rarities {
		for _, rarity := range rarities {
			name := matcher.RarityName(rarity)
			if !slices.Contains(y.backend.Rarities, name) {
				return fmt.Errorf("data/yugioh_words.json: %q names the rarity %q, which the catalog does not have", phrase, rarity)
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
		return fmt.Errorf("data/yugioh_words.json: twin_sets_shared %d: two sets share at least two cards to be twins", vocabulary.TwinSetsShared)
	}
	for _, code := range vocabulary.UntrustedReleaseDates {
		y.untrusted[code] = true
	}
	for phrase, floor := range vocabulary.ReprintFloors {
		y.reprintFloors[words(phrase)] = floor
	}
	if vocabulary.PlaceholderColours < 2 {
		return fmt.Errorf("data/yugioh_words.json: placeholder_colours %d: a listing stands beside at least two colours", vocabulary.PlaceholderColours)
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
	y.harmless = phrases(vocabulary.HarmlessWords)
	y.northAmerican = phrases(vocabulary.NorthAmericanWords)
	y.foil = phrases(vocabulary.FoilWords)
	y.promo = phrases(vocabulary.PromoWords)
	y.oddities = phrases(vocabulary.NotThePlainCard)
	return nil
}

// addSet lists the ways a title names a set: its name, without a trailing
// code in parentheses ("Shonen Jump Magazine Promos (JMP)"), with and
// without the year it opens with ("2022 Tin of the Pharaoh's Gods") and the
// optional phrases (leftOut), and the set's words from the data. A set's
// code is not among them: the catalog's codes are its own ("LCKC" is the
// 2020 reprint of Legendary Collection Kaiba, "LC06" the first print), and a
// title writes a number's set letters instead (setNamed).
func (y *YuGiOh) addSet(set *matcher.Set, optional, setWords []string) {
	name := words(reCodeInName.ReplaceAllString(set.Name, ""))
	named := []string{name}
	if dated := reSetYear.FindStringSubmatch(name); dated != nil {
		named = append(named, dated[1])
	}
	for _, phrase := range optional {
		for _, spelled := range slices.Clone(named) {
			named = append(named, leftOut(spelled, phrase)...)
		}
	}
	named = slices.DeleteFunc(named, func(spelled string) bool { return spelled == "" })
	named = append(named, setWords...)
	slices.SortStableFunc(named, func(a, b string) int { return len(b) - len(a) })
	y.setPhrases[set.Code] = slices.Compact(named)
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
	indexed.variant = words(y.variantOf(card))
	if variant := matcher.PromoTypeSlug(y.variantOf(card)); variant != "" && len(card.PromoTypes) == 0 && !slices.Contains(indexed.tags, variant) {
		// A variant with no promo types is a tag of its own: the product is
		// not the plain card of its number.
		indexed.tags = append(indexed.tags, variant)
	}
	indexed.promo = promoSet || slices.ContainsFunc(indexed.tags, func(tag string) bool {
		return slices.ContainsFunc(y.promo, func(word string) bool { return strings.Contains(tag, matcher.PromoTypeSlug(word)) })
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

// nameSpellings answers the ways a title spells a card's name, by words,
// longest first: the name; with its opening word spelled another way
// (NameOpenings: no "The", "No." for "Number"); and the spellings of
// NameSpellings ("Red-Eyes Black Dragon" for "Red-Eyes B. Dragon", which the
// card was renamed to).
func (y *YuGiOh) nameSpellings(name string) []string {
	spelled := words(name)
	out := []string{spelled}
	for _, opening := range y.openings {
		if rest, found := strings.CutPrefix(spelled, opening.From+" "); found {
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

// yugiohNumberWords spells a card number by its letters and digits, lower
// case, its last run of digits without padding zeros: "FOTB-EN018",
// "FOTBEN18" and "fotb-en-018" are all "fotben18". "" for a number with no
// letter or digit.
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

// Match finds the product and printing a row's title names. A title that
// names another language than English, or a number in another language's
// region the catalog does not hold, is refused for it whatever else refuses
// it, unless it matches a product the catalog sells in that language.
func (y *YuGiOh) Match(row Row) Verdict {
	title := y.unmarked(row.Title)
	whole := words(title)
	titled, stated := Parse(title).Number, readNumber(row.Number)
	// The language a row names: by its words, or by the region letters of
	// either number it carries (regionLanguage; the catalog's World Championship
	// "JPP" prints are English, and "JPP" names no language).
	language := y.languageOf(whole)
	for _, number := range []string{titled, stated} {
		if language == "" {
			language = y.regionLanguage(number)
		}
	}
	refuse := func(reason string) Verdict {
		if language != "" {
			reason = ReasonLanguage
		}
		return Verdict{Status: Rejected, Reason: reason}
	}
	// A reject word inside a card's name is the name's ("Pair Cycroid").
	screened := whole
	for _, name := range y.rejectNames {
		for hasPhrase(screened, name) {
			screened = without(screened, name)
		}
	}
	if y.notACard(title, screened) {
		return refuse(ReasonNonSetProduct)
	}
	for _, phrase := range y.oddities {
		if hasPhrase(screened, phrase) {
			return refuse(ReasonVariant)
		}
	}
	if y.serialed(title) {
		// The catalog sells no serial-numbered copy as a product of its own.
		return refuse(ReasonVariant)
	}
	parsed := Parse(title)
	verdict, reason := readSlab(row, parsed)
	if reason != "" {
		return refuse(reason)
	}
	if y.grades.alters(whole) {
		return refuse(ReasonVariant)
	}
	if titled == "" && stated == "" {
		titled, parsed.Body = y.bareNumberOf(parsed.Body)
	}
	// The words after the grade are the title's as much as those before.
	body := y.readBody(parsed.Body + " " + y.grades.tailWords(parsed.Tail, parsed.Score, verdict.Grade))
	years := yearsOf(row.Year, title)
	number := titled
	switch {
	case titled == "" || (stated != "" && len(y.pool(titled)) == 0 && !y.carriesRegion(titled)):
		// The title carries no number, or one that names no card at all and no
		// region: the house's stated number is the one read. A title number
		// with region letters ("DAMA-JP100") is never replaced by one without.
		number = stated
	case stated != "" && y.sameYugiohNumber(titled, stated) && y.fuller(stated, titled):
		// The house states the number with letters the title's lacks ("#001"
		// and "SDK-001"): the fuller one is read, so the set it names counts.
		number = stated
	case stated != "" && !y.sameYugiohNumber(titled, stated):
		verdict.Status, verdict.Reason = Ambiguous, ReasonNumberMismatch
		titledVerdict, statedVerdict := y.resolve(verdict, titled, body, language, years), y.resolve(verdict, stated, body, language, years)
		verdict.Candidates = candidatesOf(&titledVerdict, &statedVerdict)
		return y.inLanguage(verdict, language)
	}
	return y.inLanguage(y.resolve(verdict, number, body, language, years), language)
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

// notACard reports whether a title, as written and spelled by words, is for
// something other than one card: sealed product, a lot, another game.
func (y *YuGiOh) notACard(title, whole string) bool {
	for _, phrase := range y.rejects {
		if hasPhrase(whole, phrase) {
			return true
		}
	}
	spaced := reSpaces.ReplaceAllString(title, " ")
	for _, lot := range y.lots {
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
		if len(before) > 0 && slices.Contains(y.notNumbered, before[len(before)-1]) {
			continue
		}
		numbers[yugiohNumberWords(number)] = true
	}
	return len(numbers) > 1
}

// serialed reports whether a title carries a serial number ("/100", "23/50"),
// read as isSerial reads one.
func (y *YuGiOh) serialed(title string) bool {
	graded := len(title)
	if graders := reGrader.FindAllStringIndex(title, -1); len(graders) > 0 {
		graded = graders[len(graders)-1][0]
	}
	for _, pattern := range y.serials {
		for _, found := range pattern.FindAllStringSubmatchIndex(title, -1) {
			number, run := "", title[found[4]:found[5]]
			if found[2] >= 0 {
				number = title[found[2]:found[3]]
			}
			if isSerial(number, run, found[0] >= graded) {
				return true
			}
		}
	}
	return false
}

// languageOf answers the language other than English a title names, "" for
// none.
func (y *YuGiOh) languageOf(whole string) string {
	for _, phrase := range sortedLongestFirst(y.languages) {
		if y.languages[phrase] != languageEnglish && hasPhrase(whole, phrase) {
			return y.languages[phrase]
		}
	}
	return ""
}

// regionLanguage answers the language the region letters of a number name
// ("JP" of "LOCH-JP001", "P" of "LDB-P001", regionOf), "" for English. A
// number the catalog holds as written is in its products' language: there
// "SP" and "SE" are no language, and WJMP-JP018 is Japanese.
func (y *YuGiOh) regionLanguage(number string) string {
	if number == "" {
		return ""
	}
	if held := y.byNumber[yugiohNumberWords(number)]; len(held) > 0 {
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

// regionOf answers the region letters a number carries, and whether it says
// which: those after its dash ("G" of "LOB-G052", "" of "LOB-052"). With no
// dash, the letters after the longest set code the catalog knows that opens
// the number ("JP" of "DAMAJP100", "EN" of "SODEN08"), never letters inside
// the code ("SP13001" is Star Pack 2013, "YSKR001" Kaiba Reloaded); with no
// known code, letters that are a region alone ("EN" of "EN016", "P" of
// "P001"), or a run of letters closing with a region a number may glue to an
// unknown code (SuffixRegions: "JP" of "LOCHJP002"). A number of digits
// alone, or a known code with no region letters after it ("DAMA100"), does
// not say.
func (y *YuGiOh) regionOf(number string) (string, bool) {
	number = strings.TrimSpace(number)
	if at := strings.LastIndex(number, "-"); at >= 0 {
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

// inLanguage answers a verdict for a row in another language than English.
// A match is a product of that language already (resolve's last gate); any
// other verdict is the language's refusal, as the catalog holds no print of
// that language for the row to be. A row's language is what stops it: the
// World Championship "JPP" numbers, which the catalog holds as English
// prints, name no language (LanguageRegions), so a stated "JPP01" leaves the
// row to its own reason.
func (y *YuGiOh) inLanguage(verdict Verdict, language string) Verdict {
	if language == "" || verdict.Status == Matched {
		return verdict
	}
	return Verdict{Status: Rejected, Reason: ReasonLanguage, Grader: verdict.Grader, Grade: verdict.Grade, GradeLabel: verdict.GradeLabel}
}

// sameYugiohNumber reports whether two numbers a row carries are one card's:
// the same digits, the same region letters where both say which (regionOf:
// "LOB-001" and "LOB-G001" are two prints), and set and region letters one of
// which opens or ends the other ("LOB-007" and "007", "FOTB-EN016" and
// "EN016", "GLAS-EN036" and "GLAS36").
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

// splitDigits splits a number as written into its letters and digits before
// its card's own digits, spelled by numberWords, and those digits without
// their padding zeros: "TP4-003" is "tp4" and "3". A number with no dash
// opening with a set code the catalog knows keeps the code's digits with its
// letters: "SP13001" is "sp13" and "1".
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

// pool answers the products a number reaches: those with the number as
// written; else, for a number written without its region's letters
// ("FOTB18"), those of a DroppedRegions region whose number without them is
// it; else, for one written
// without its set's letters ("EN039", "000"), those whose region's letters
// and digits are it. The last two name a card only where the set the title
// names holds one with those digits and the name (resolve).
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

// resolve finds the product and printing a number and a title's body name:
// the name, variant, set, number, tag, rarity, twin, leftover-words and
// printing gates, then the site's own resolution. language is the row's (""
// for English) and years the years it is dated to.
func (y *YuGiOh) resolve(verdict Verdict, number, body, language string, years yearSpan) Verdict {
	pool := y.pool(number)
	named := y.named(pool, body)
	if len(named) == 0 {
		verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
		return verdict
	}
	if longer := shadowing(pool, named, body); len(longer) > 0 {
		// The number holds a card whose name holds the one the title spells,
		// and the title does not spell it: "Luster Dragon" of LOD-050, which
		// is "Luster Dragon #2" as well.
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonSeveralCards, productsOfYugioh(slices.Concat(named, longer))
		return verdict
	}
	inSet := y.inNamedSet(named, body)
	if len(inSet) == 0 {
		verdict.Status, verdict.Reason = Rejected, ReasonNoSetOverlap
		return verdict
	}
	verdict.Method, verdict.Score = methodNumberNameSetRarity, 1
	if numbers := numbersOfYugioh(inSet); len(numbers) > 1 {
		// A number written without its set's or its region's letters names a
		// card only where one card of the named set has those digits and the
		// name.
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonSeveralCards, productsOfYugioh(inSet)
		return verdict
	}
	if y.uncarried(inSet, body) {
		verdict.Status, verdict.Reason = Rejected, ReasonVariant
		return verdict
	}
	var tagged []*yugiohCard
	for _, candidate := range inSet {
		if y.titled(candidate, inSet, body) {
			tagged = append(tagged, candidate)
		}
	}
	if len(tagged) == 0 {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonVariant, productsOfYugioh(inSet)
		if ofRarity, named := y.ofRarity(inSet, body); named && len(ofRarity) > 0 {
			// The products of the rarity named: the untagged one and its tagged
			// copies (MAMO-EN001's Ultra Rare and Extended Art Ultra Rare).
			verdict.Candidates = productsOfYugioh(ofRarity)
		}
		if variants, _ := y.ofRarity(y.ofEdition(inSet, body), body); len(variants) > 1 &&
			!slices.ContainsFunc(variants, func(candidate *yugiohCard) bool { return !y.wearsTelling(candidate) }) {
			// Every product the rarity and edition leave wears a variant, and
			// the title names none of them: RA04-EN106's Arkana and 6th to 9th
			// Arts.
			verdict.Reason, verdict.Candidates = ReasonSeveralCards, productsOfYugioh(variants)
		}
		return verdict
	}
	tagged = y.ofEdition(tagged, body)
	if len(tagged) == 0 {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonPrinting, productsOfYugioh(inSet)
		return verdict
	}
	kept, rarityNamed := y.ofRarity(tagged, body)
	switch {
	case len(kept) == 0:
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonVariant, productsOfYugioh(tagged)
		if ofRarity, _ := y.ofRarity(inSet, body); len(ofRarity) > 0 {
			// The products of the rarity named, which the tags left none of:
			// the untagged one and its tagged copies.
			verdict.Candidates = productsOfYugioh(ofRarity)
		}
		return verdict
	case len(kept) > 1 && y.allTwins(kept):
		// A print and its reprint, both named (the number's set letters name
		// both): the year must tell them apart.
		dated := y.datedPrint(kept, years)
		if dated == nil {
			verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonYear, productsOfYugioh(kept)
			return verdict
		}
		kept = []*yugiohCard{dated}
	case len(kept) > 1:
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonSeveralCards, productsOfYugioh(kept)
		return verdict
	}
	chosen := kept[0]
	if !rarityNamed && len(raritiesOfYugioh(inSet)) > 1 {
		// A title naming no rarity names a product only where its number
		// holds the card in one rarity in the set.
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonSeveralCards, productsOfYugioh(inSet)
		return verdict
	}
	if chosen.product == 0 {
		// The title names a product TCGplayer does not sell: there is nothing
		// to file it under, and its siblings are other products.
		verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
		return verdict
	}
	prints := []*yugiohCard{chosen}
	if twins := y.unsettledTwins(chosen, body, years); len(twins) > 0 {
		// The title names a card its set shares with a twin set, and its words
		// do not say which print: the year decides, whichever of the two set
		// names the title spelled, as both name the one set.
		prints = append(twins, chosen)
		dated := y.datedPrint(prints, years)
		if dated == nil || dated.product == 0 {
			verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonYear, productsOfYugioh(prints)
			return verdict
		}
		chosen = dated
	}
	if chosen.language != cmp.Or(language, languageEnglish) {
		// No match is of another language than the row's, whichever number or
		// word says it: a stated "DAMA-JP100" beside a title's "#DAMA100" is
		// no English Stardust Dragon.
		verdict.Status, verdict.Reason, verdict.Candidates = Rejected, ReasonLanguage, nil
		return verdict
	}
	left, edition := y.unexplained(chosen, y.restOf(chosen, prints, body))
	if len(left) > 0 {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonUnexplained, []int64{chosen.product}
		return verdict
	}
	return y.printed(verdict, chosen, edition)
}

// wearsTelling reports whether a product wears a tag another product of its
// number lacks.
func (y *YuGiOh) wearsTelling(candidate *yugiohCard) bool {
	return slices.ContainsFunc(candidate.tags, func(tag string) bool { return y.telling(candidate, tag) })
}

// unsettledTwins answers the products of a twin set (a reprint, or the print
// it reprints) the title may mean as much as the one chosen: the same
// number, name, rarity and language, sold in the edition the title names.
// The title settles a twin by words the chosen product's set or tags have
// and the twin's do not ("25th Anniversary Edition", "2020 Date Reprint",
// "Legendary Collection 1"), or by its year (yearSettles).
func (y *YuGiOh) unsettledTwins(chosen *yugiohCard, body string, years yearSpan) []*yugiohCard {
	_, edition := y.editionIn(y.rest(chosen, body))
	var out []*yugiohCard
	for _, twin := range y.byNumber[chosen.number] {
		if !slices.Contains(y.twins[chosen.set], twin.set) || twin.card.Rarity != chosen.card.Rarity ||
			twin.language != chosen.language || twin.spelledIn(body) == "" {
			continue
		}
		if edition != "" && edition != editionSeveral && !slices.ContainsFunc(printingsOf(twin.card), func(finish matcher.Finish) bool {
			return finish.TCGplayer == edition
		}) {
			continue
		}
		if y.wordsSettle(chosen, twin, body) || y.yearSettles(chosen, twin, years) {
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
			if a.number != b.number || a.name != b.name || a.card.Rarity != b.card.Rarity || !slices.Contains(y.twins[a.set], b.set) {
				return false
			}
		}
	}
	return true
}

// wordsSettle reports whether a title names a product apart from its twin:
// by a phrase naming the product's set that holds a word, not a number, no
// phrase naming the twin's set holds ("Worldwide English", "25th
// Anniversary Edition", "2020 Date Reprint"; not the "1" of "Legendary
// Collection 1" or "Retro Pack 1", which name the one set of both prints),
// or by a tag of the product the twin lacks.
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

// yearSettles reports whether the years a row is dated to name a product's
// print over its twin's: within a year of the product's set and not of the
// twin's, both sets dated by their print; or, for the earlier of the two,
// more than a year before the twin's print can be from (its trusted date,
// or the year its name says it is from at the earliest, whichever is
// earlier: a 2018 slab is no 2020 Date Reprint). The second holds even where
// the earlier set's own date is wrong, as it rests only on the later print
// not existing yet: a slab older than the later print can only be the
// earlier one.
func (y *YuGiOh) yearSettles(chosen, twin *yugiohCard, years yearSpan) bool {
	if years.from == 0 {
		return false
	}
	mine, theirs := y.setYears[chosen.set], y.setYears[twin.set]
	if mine == 0 || theirs == 0 {
		return false
	}
	if !y.untrusted[chosen.set] && !y.untrusted[twin.set] && years.near(mine, twinYearsApart) && !years.near(theirs, twinYearsApart) {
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
	return slices.DeleteFunc(slices.Clone(named), func(candidate *yugiohCard) bool {
		return slices.ContainsFunc(named, func(other *yugiohCard) bool {
			longer, shorter := other.spelledIn(body), candidate.spelledIn(body)
			return longer != shorter && hasPhrase(longer, shorter)
		})
	})
}

// shadowing answers the products of a pool with a number of one of the
// products named whose name holds that product's name and is not spelled by
// the body: a title spelling the shorter name may mean either.
func shadowing(pool, named []*yugiohCard, body string) []*yugiohCard {
	var out []*yugiohCard
	for _, other := range pool {
		shadows := slices.ContainsFunc(named, func(candidate *yugiohCard) bool {
			return other.number == candidate.number && other.name != candidate.name && hasPhrase(other.name, candidate.spelledIn(body))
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

// namingSet answers the phrases that name a product's set, longest first:
// the set's (addSet), its number's set letters ("TDGS") and the words for
// them (CodeWords). The letters name every set that holds the number:
// "LCKC" names both Legendary Collection Kaiba and its 2020 reprint, which
// the edition, the rarity and the tags must then tell apart.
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
		if phrase := y.setNamed(body, candidate); phrase != "" {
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

// productsOfYugioh answers the distinct TCGplayer products of the cards
// given, sorted; a product TCGplayer does not sell has none to list.
func productsOfYugioh(cards []*yugiohCard) []int64 {
	var out []int64
	for _, candidate := range cards {
		if candidate.product != 0 && !slices.Contains(out, candidate.product) {
			out = append(out, candidate.product)
		}
	}
	slices.Sort(out)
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
	for _, phrase := range y.tagPhrases[tag] {
		for hasPhrase(text, phrase) {
			text = without(text, phrase)
		}
	}
	return unlabelled(text, []string{tag})
}

// uncarried reports whether the title, without the products' names and
// sets, names a tag (by its TagPhrases) that none of the products given
// carries: a European print, an alternate art the catalog does not sell
// under the number.
func (y *YuGiOh) uncarried(candidates []*yugiohCard, body string) bool {
	for _, tag := range slices.Sorted(maps.Keys(y.tagPhrases)) {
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

// titled reports whether the title names a product's tags exactly: every
// tag of the product that tells it from another product of its number is
// named somewhere in the title outside the card's name (a set's name may
// say it: "25th Anniversary Edition"), and every tag of another product of
// the same number that the title names outside the set's name and the
// card's is the product's own. A colourless listing beside coloured prints,
// and a pack card where the title says "Promo" and the number has a
// promotion copy, are not named. The row's language is resolve's last gate.
func (y *YuGiOh) titled(candidate *yugiohCard, siblings []*yugiohCard, body string) bool {
	coloured := slices.DeleteFunc(slices.Clone(y.byNumber[candidate.number]), func(other *yugiohCard) bool {
		return other.card.Watermark == "" || !carriesAll(other, candidate.tags)
	})
	if candidate.card.Watermark == "" && len(coloured) >= y.placeholderColours {
		// A colourless product beside two or more coloured ones of its number
		// carrying all its tags is the catalog's listing of the card before
		// its colours: the Legendary Duelists and Dragons of Legend cards are
		// printed in colours alone (LDS3-EN087 Blue and Red, DLCS-EN006's
		// Alternate Art Blue, Green and Purple). One colour beside a plain
		// product (BLC1's Silver), or colours not carrying the product's tag
		// (MGED-EN141's Teal Original Art), are prints named by their words.
		return false
	}
	if slices.ContainsFunc(y.byNumber[candidate.number], func(other *yugiohCard) bool {
		return other != candidate && other.set == candidate.set && other.card.Rarity == candidate.card.Rarity &&
			carriesAll(other, candidate.tags) && !carriesAll(candidate, other.tags)
	}) {
		// The houses leave the variant out of their titles: a title naming
		// none is no more this product than another of its set, number and
		// rarity carrying its tags and one more (MAGO-EN010's plain and
		// Alternate Art Premium Gold Rares, BLC1-EN021's Alternate Art and
		// Alternate Art Silver), those TCGplayer does not sell counted. A
		// title naming the extra tag is that product's, by the siblings below.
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
		if !slices.ContainsFunc(wordings, func(phrase string) bool { return !slices.Contains(y.rarities[phrase], candidate.card.Rarity) }) {
			kept = append(kept, candidate)
		}
	}
	return kept, named
}

// telling reports whether a product's tag tells it from another product of
// its number, which lacks the tag: only then must a title name it. A tag
// every product of the number carries ("european" of "MRL-E104", the
// "duelterminal" of a number only Duel Terminal printed) the number itself
// says.
func (y *YuGiOh) telling(candidate *yugiohCard, tag string) bool {
	return slices.ContainsFunc(y.byNumber[candidate.number], func(other *yugiohCard) bool {
		return !slices.Contains(other.tags, tag)
	})
}

// ofEdition keeps the products sold in the edition the title names outside
// the set's name and the card's: a slab of a 1st Edition copy is no product
// TCGplayer sells only as Unlimited. A title naming no edition, or two,
// keeps them all.
func (y *YuGiOh) ofEdition(candidates []*yugiohCard, body string) []*yugiohCard {
	var kept []*yugiohCard
	for _, candidate := range candidates {
		_, edition := y.editionIn(y.rest(candidate, body))
		if edition == "" || edition == editionSeveral || slices.ContainsFunc(printingsOf(candidate.card), func(finish matcher.Finish) bool {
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
	for _, phrase := range sortedLongestFirst(y.editions) {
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
	for _, phrase := range longestFirst(slices.Collect(maps.Keys(y.rarities))) {
		for hasPhrase(text, phrase) {
			text = without(text, phrase)
			if !slices.Contains(out, phrase) {
				out = append(out, phrase)
			}
		}
	}
	return out
}

// longestFirst sorts phrases longest first, phrases of one length in order.
func longestFirst(list []string) []string {
	slices.Sort(list)
	slices.SortStableFunc(list, func(a, b string) int { return len(b) - len(a) })
	return list
}

// unexplained answers the words of a title's body, without the product's
// set and name, that the product does not account for: its variant's words,
// its tags, its rarity, an edition, its language, and the harmless
// descriptions. It also
// answers the edition named, "" for none, or "several" for two different.
func (y *YuGiOh) unexplained(candidate *yugiohCard, rest string) ([]string, string) {
	if candidate.variant != "" {
		rest = without(rest, candidate.variant)
	}
	for _, tag := range candidate.tags {
		rest = y.untagged(rest, tag)
	}
	for _, phrase := range longestFirst(slices.Collect(maps.Keys(y.rarities))) {
		if slices.Contains(y.rarities[phrase], candidate.card.Rarity) {
			for hasPhrase(rest, phrase) {
				rest = without(rest, phrase)
			}
		}
	}
	rest, edition := y.editionIn(rest)
	for _, phrase := range sortedLongestFirst(y.languages) {
		if y.languages[phrase] == candidate.language {
			for hasPhrase(rest, phrase) {
				rest = without(rest, phrase)
			}
		}
	}
	explaining := slices.Clone(y.harmless)
	if candidate.promo {
		explaining = append(explaining, y.promo...)
	}
	if !slices.Contains(candidate.tags, tagEuropean) {
		explaining = append(explaining, y.northAmerican...)
	}
	if !y.plain[candidate.card.Rarity] {
		explaining = append(explaining, y.foil...)
	}
	slices.SortStableFunc(explaining, func(a, b string) int { return len(b) - len(a) })
	for _, phrase := range explaining {
		for hasPhrase(rest, phrase) {
			rest = without(rest, phrase)
		}
	}
	return slices.DeleteFunc(strings.Fields(rest), func(word string) bool { return word == gap }), edition
}

// printed answers the verdict for the product chosen: the printing its
// edition names, or its one printing where the title names none, resolved
// through the site's own call.
func (y *YuGiOh) printed(verdict Verdict, chosen *yugiohCard, edition string) Verdict {
	var options []matcher.Finish
	for _, finish := range printingsOf(chosen.card) {
		if edition == "" || finish.TCGplayer == edition {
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
	cardID, err := y.backend.Match(&matcher.InputCard{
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
