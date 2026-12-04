package slabtitle

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	pokemonrules "github.com/mtgban/go-mtgban/matcher/pokemon"
)

const (
	finishHolofoil = "Holofoil"
	// An ex card's name ends with it ("Deoxys ex"), spelled by words.
	exSuffix            = " ex"
	slugReverseHolofoil = "reverseholofoil"
	// A title's year is the card's print year; a set that came out more
	// than this many years from it is not the set.
	maxYearsApart = 2
	// The first year a word in a title can be a print year: the game's
	// cards are from 1996 on, so 1995 leaves a year's margin.
	firstPrintYear = 1995
	// The catalog names a gold star card after its Pokemon with starSuffix
	// ("Rayquaza Star"); the houses write goldStar anywhere in the title
	// ("Gold Star Holo #107 Rayquaza"). A Prism Star card is not one.
	starSuffix = " star"
	goldStar   = "gold star"
	prismStar  = " prism star"
)

// The words that call a card a promo: a title with one may name a promo set
// by the card's number alone (promoSetOf).
var promoWords = []string{"promo", "promos", "black star"}

var (
	// A set name's leading code: "SWSH05: Battle Styles", "SM - Ultra Prism",
	// "SV: Black Bolt". The words after it are what a title spells out.
	reSetCode = regexp.MustCompile(`^[A-Z]{2,5}[0-9]{0,2}[a-z]?\s*[:-]\s+`)
	// The letters of a set name's leading code: "SV" of "SV10: Destined
	// Rivals", "ME" of "ME: Ascended Heroes".
	reSetCodeLetters = regexp.MustCompile(`^([A-Z]{2,5})[0-9]{0,2}[a-z]?\s*[:-]\s+`)
	// A total after a number, with the letters a subset prints before it
	// too: the "/102" of "4/102", the "/RC25" of "RC7/RC25".
	reTotal = regexp.MustCompile(`/[a-z]{0,3}[0-9]+$`)
	// The letters a promo or subset number opens with: "xy" of "xy174".
	reNumberPrefix = regexp.MustCompile(`^[a-z]+`)
	// A slash between two words joins two Pokemon's names ("Latias/Latios"),
	// which the catalog joins with "&".
	reNameSlash = regexp.MustCompile(`([A-Za-z])/([A-Za-z])`)
	// A number with a letter after its digits, "55a": an alternate art
	// promo the catalog keeps apart from the card numbered 55.
	reLettered = regexp.MustCompile(`^[0-9]+[a-z]$`)
	// An ordinal ("1st", "25th") is a word, not a collector number.
	reOrdinal = regexp.MustCompile(`(?i)^[0-9]+(?:st|nd|rd|th)$`)
	// A number written with its set's total ("4/102", "RC7/RC25"), the total
	// to drop, read as reTotal reads one.
	reTotalWithin = regexp.MustCompile(`\b([0-9A-Za-z]+)/[A-Za-z]{0,3}[0-9]+\b`)
	// A store's wording with a digit, letters after it ("2-pack", "3pack"):
	// no collector number unless the catalog has it.
	reStoreWording = regexp.MustCompile(`^[0-9]+-?[a-z]+$`)
)

// pokemonWords is data/pokemon_words.json.
type pokemonWords struct {
	// OptionalSetPhrases are parts of a set's name a title may leave out:
	// the "Trainer Gallery" of a card the title numbers TG13.
	OptionalSetPhrases []string `json:"optional_set_phrases"`
	// EraPhrases are what the houses open a title with: the era a set
	// belongs to. Several are also the name of the era's first set.
	EraPhrases []string `json:"era_phrases"`
	// EraSets maps an era phrase to its first set where the catalog names
	// that set otherwise ("xy" to "xy base set"): a title that spells the
	// era and no other set of the card's names it.
	EraSets map[string]string `json:"era_sets"`
	// HarmlessWords describe the card a title already names (its rarity,
	// its art) and do not make it another product.
	HarmlessWords []string `json:"harmless_words"`
	// VariantWords maps a catalog promo type to the words a title names it
	// by besides its label (matcher/pokemon's PromoTypeLabel).
	VariantWords map[string][]string `json:"variant_words_besides_label"`
	// UnwordedVariants only ride along with another ("organizedplay" with
	// "winner"): known, so on their own they leave no card undecided
	// (namedVariant), and never named.
	UnwordedVariants []string `json:"unworded_variants"`
	// VariantHints maps a variant promo type to words that hint at it
	// without naming it ("center" of a Pokemon Center copy, "cosmos" of a
	// cosmos holo): a title with a hint and not the variant's full words has
	// not said which copy it is.
	VariantHints map[string][]string `json:"variant_hints"`
	// Patterns are the variant promo types that are a pattern on the card
	// (Poke Ball, Master Ball): the houses call those reverse holos and the
	// catalog calls them holofoils.
	Patterns []string `json:"patterns"`
	// BlackStarPromoSets maps the promo sets a title that says only "Black
	// Star Promo" can mean to the era phrases such a title may also carry
	// ("ex" for Nintendo's).
	BlackStarPromoSets map[string][]string `json:"black_star_promo_sets"`
	// TraitWords maps a catalog promo type that is the card itself, not a
	// copy sold apart ("deltaspecies"), to the words a title describes it by
	// besides its label. They explain a word only for a card of that type.
	TraitWords map[string][]string `json:"trait_words_besides_label"`
	// NotThePlainCard are words for a copy that shares a card's name and
	// number and is priced as something else: signed, stamped, misprinted.
	NotThePlainCard []string `json:"not_the_plain_card"`
	// SerialPatterns are regular expressions for a serial number ("/500");
	// only a run with no number before it is read as one (readsSerial).
	SerialPatterns []string `json:"serial_patterns"`
	// SerialNames are the words naming a serial copy ("Serialized"): the
	// catalog sells none, so the title names the copy as a serial would.
	SerialNames []string `json:"serial_names"`
	// PrintRuns are the print runs a product's every copy carries ("/5250"
	// of the Kids WB Pikachu): such a fraction is no serial, and names it.
	PrintRuns []struct {
		// Set and Number are the set code and collector number printed so.
		Set    string `json:"set"`
		Number string `json:"number"`
		// Run is the print run written after the slash.
		Run string `json:"run"`
	} `json:"print_runs"`
	// EraPromoSets maps the promo sets whose numbers carry no letters to the
	// era phrases that name them ("scarlet and violet" for Scarlet &
	// Violet's): a title with the era and a promo word or a promo box names
	// its promo set by the card's number and name (promoSetOf).
	EraPromoSets map[string][]string `json:"era_promo_sets"`
	// EraPromoExpansionCodes maps a promo set in EraPromoSets to the letters
	// of the set codes the catalog opens its era's expansions' names with
	// ("SV" of "SV10: Destined Rivals"). Such a set is an ordinary expansion
	// of the era unless it is a promo set or holds a reprint (a Classic
	// Collection); a catch-all, deck, league, McDonald's or exclusives set
	// carries no such code. Only an expansion's name, beside a promo box,
	// is excused in a promo's title (unboxedWords).
	EraPromoExpansionCodes map[string][]string `json:"era_promo_expansion_codes"`
	// PromoBoxes are the boxes a promo is sold in ("elite trainer box",
	// "ultra premium collection"). A title naming one calls the card a promo
	// of its era's promo set (eraPromos). In a title that carries what a
	// single graded card does, a collector number and a grader, the reject
	// phrases are read with the boxes taken out: the box is where the card
	// came from, and the Black Bolt Tech Sticker Collection holds a promo,
	// not a sticker. A box explains no word of a set card's title, where it
	// may mean a copy sold apart.
	PromoBoxes []string `json:"promo_boxes"`
	// PromoPackaging are the words a house writes for what a promo was
	// packed in ("tin", "3 pack blister", "battle deck", "ultra premium"),
	// and PromoBoxNames the names such a package is sold under ("battle
	// heart", "red and blue", "first partner illustration"). They explain a
	// word only in a promo card's title, never a set card's. A packaging word
	// is explained anywhere in the title of a card of any promo set, so none
	// may be a word that tells a copy sold apart from the promo (a Battle
	// Academy deck's, a General Mills box's, a Prize Pack Series', a World
	// Championship Deck's): TestPokemonPromoWordsNameNoCopySoldApart checks
	// them against every promo card the catalog sells a copy of. A box's name is explained only
	// right before its packaging (packagingOut). Unlike PromoBoxes they
	// neither hide a reject phrase nor choose a promo set.
	PromoPackaging []string `json:"promo_packaging"`
	PromoBoxNames  []string `json:"promo_box_names"`
	// PromoSetWordings maps a promo set, named as a title spells the
	// catalog's name, to the words the houses describe its cards by, how they
	// were handed out ("mewtwo strikes back" of a Wizards movie promo, "van
	// gogh" of the Van Gogh Museum's Pikachu). They explain a word only in
	// the title of a card of that set. A key that names no promo set of the
	// catalog is an error (checkSetWordings).
	PromoSetWordings map[string][]string `json:"promo_set_wordings"`
	// PromoDescriptions are words that describe how any promo is printed
	// or named ("cosmos holo", the "game" of PSA's "Pokemon Game"): they
	// explain a word only in a promo card's title, and not where another
	// product under the card's number and name is a copy the phrase names
	// (copyWords).
	PromoDescriptions []string `json:"promo_descriptions"`
	// NameSuffixes are the kinds of card that end a card's name ("ex", "gx",
	// "vmax"). Right after the name of the card a title is read for, such a
	// word is no box's name: "Tapu Koko GX Box" may name the card Tapu Koko
	// GX, not the Tapu Koko of a GX box.
	NameSuffixes []string `json:"name_suffixes"`
	// GraderWordsInNames are words of a card's kind that hold a grader's
	// name: the "Tag" of "Tag Team" is no TAG slab.
	GraderWordsInNames []string `json:"grader_words_in_names"`
	// KitHalfDeck is how a title names one half of a trainer kit ("XY
	// Trainer Kit Half Deck Suicune"), and KitName the words a kit's set
	// name holds before its two halves' names ("XY Trainer Kit: Pikachu
	// Libre & Suicune").
	KitHalfDeck string `json:"kit_half_deck"`
	KitName     string `json:"kit_name"`
	// ExEra is the span of set years whose ex cards the catalog may sell
	// both as Normal and as Holofoil (exUndecided).
	ExEra struct {
		From int `json:"from"`
		To   int `json:"to"`
	} `json:"ex_era"`
	// ReprintRarities are the rarities the catalog gives a reprint of another
	// set's card under its number and total ("Classic Collection").
	ReprintRarities []string `json:"reprint_rarities"`
	// LabelOpenings maps a word a grading label puts right after the game's
	// name to the set it names there, and only there: PSA calls Base Set
	// "Pokemon Game", while "Trading Card Game Classic" is another set.
	LabelOpenings map[string]string `json:"label_openings"`
}

// pokemonCard is one catalog card, indexed for title matching.
type pokemonCard struct {
	card *matcher.Card
	// name is the card's name as words, the way titles are compared.
	name string
	// set is the set's name as a title must spell it: without its leading
	// code and without the optional phrases.
	set     string
	setYear int
	// setSize is the set's base run (BaseSetSize), 0 where unknown.
	setSize  int
	promoSet bool
	product  int64
	// number is the collector number the card is indexed under (numberKey).
	number string
}

// productID answers the TCGplayer product the card is sold under (sold).
func (c *pokemonCard) productID() int64 { return c.product }

// option is one printing of one card a title could mean.
type option struct {
	card   *pokemonCard
	finish matcher.Finish
}

// Pokemon matches graded-card titles to the Pokemon catalog.
type Pokemon struct {
	// titleDefaults holds the rejects, lots, oddities and grade words the
	// run reads; notNumbered is NotCardNumbersAfter spelled by words, and
	// graderWords GraderWordsInNames as patterns.
	titleDefaults
	backend  *matcher.Backend
	byNumber map[string][]*pokemonCard
	aliases  []alias
	eras     []string
	// eraSets is EraSets spelled by words, and eraSetNames its sets.
	eraSets     map[string]string
	eraSetNames []string
	harmless    []string
	variants    map[string][]string
	hints       map[string][]string
	patterns    []string
	// blackStarSets is BlackStarPromoSets spelled by words.
	blackStarSets map[string][]string
	traits        map[string][]string
	// openings is LabelOpenings spelled by words.
	openings map[string]string
	// eraPromoSets is EraPromoSets spelled by words.
	eraPromoSets map[string][]string
	// halfDecks maps a title's way of naming a trainer kit's half deck
	// ("xy trainer kit half deck suicune") to the kit's set name and that
	// half's name, and kitHalves a kit's set name to its halves' names.
	halfDecks map[string]string
	kitHalves map[string][]string
	// halfDeckNames are halfDecks' phrases, sorted.
	halfDeckNames []string
	// exEra is ExEra.
	exEra struct{ From, To int }
	// expansions maps a promo set in EraPromoExpansionCodes to the names
	// of its era's expansions, as a title spells them, longest first.
	expansions map[string][]string
	// reprintRarities is ReprintRarities as the backend names rarities.
	reprintRarities []string
	// boxes is PromoBoxes spelled by words, longest first.
	boxes []string
	// packaging is PromoPackaging and PromoBoxes spelled by words, and
	// boxNames PromoBoxNames and the expansions' names; each longest first
	// (packagingOut).
	packaging []string
	boxNames  []string
	// expansionNames are the names, as a title spells them, of the sets
	// that are an expansion: no promo set, a base run the catalog knows
	// (BaseSetSize) and no reprint. A World Championship Deck, a Prize Pack
	// or a McDonald's Collection is none. Longest first.
	expansionNames []string
	// descriptions is PromoDescriptions spelled by words, longest first.
	descriptions []string
	// nameSuffixes is NameSuffixes spelled by words.
	nameSuffixes []string
	// setWordings is PromoSetWordings spelled by words, longest first.
	setWordings map[string][]string
	// numbered are the set and card names, aliases and listed phrases that
	// hold a digit ("scarlet and violet 151", "base set 2", "porygon2"),
	// spelled by words, longest first: a title spelling one in full has not
	// written a collector number there.
	numbered []string
	// promoPrefixes are the letters promo cards' numbers open with ("swsh",
	// "xy"), from the catalog, sorted; prefixOwner is the promo set that
	// numbers most of its cards with each ("sm" is SM Promos', though First
	// Partner Pack numbers a Rowlet SM01 too).
	promoPrefixes []string
	prefixOwner   map[string]string
	// lastPrintYear is the latest year a word in a title can be a print
	// year: the catalog's latest set year plus one. It is the catalog's, not
	// the clock's, so a verdict changes only with the datastore or matcher.
	lastPrintYear int
	// printRuns maps a product to the print run its every copy carries
	// (PrintRuns), and printRunNames holds every run listed.
	printRuns     map[int64]string
	printRunNames map[string]bool
}

// NewPokemon indexes the backend's English cards by collector number and
// loads the aliases, reject phrases and word lists.
func NewPokemon(b *matcher.Backend) (*Pokemon, error) {
	p := &Pokemon{
		backend:       b,
		byNumber:      map[string][]*pokemonCard{},
		variants:      map[string][]string{},
		hints:         map[string][]string{},
		blackStarSets: map[string][]string{},
		traits:        map[string][]string{},
		printRuns:     map[int64]string{},
		printRunNames: map[string]bool{},
		openings:      map[string]string{},
		expansions:    map[string][]string{},
		halfDecks:     map[string]string{},
		kitHalves:     map[string][]string{},
		eraPromoSets:  map[string][]string{},
		eraSets:       map[string]string{},
		prefixOwner:   map[string]string{},
		setWordings:   map[string][]string{},
	}
	// prefixCounts counts, for each promo prefix, the cards of each promo
	// set whose numbers open with it.
	prefixCounts := map[string]map[string]int{}
	numbered := map[string]bool{}
	addNumbered := func(names ...string) {
		for _, name := range names {
			if strings.ContainsAny(name, "0123456789") {
				numbered[name] = true
			}
		}
	}
	var aliasFile pokemonAliases
	err := readData("data/pokemon_aliases.json", &aliasFile)
	if err != nil {
		return nil, err
	}
	p.aliases, err = resolvePokemonAliases(aliasFile)
	if err != nil {
		return nil, err
	}
	p.grades, err = readGradeWords()
	if err != nil {
		return nil, err
	}
	for i := range p.aliases {
		p.aliases[i].From = words(p.aliases[i].From)
		p.aliases[i].To = words(p.aliases[i].To)
	}
	var rejects rejectsFile
	err = readData("data/pokemon_rejects.json", &rejects)
	if err != nil {
		return nil, err
	}
	for _, pattern := range rejects.Patterns {
		lot, err := regexp.Compile("(?i)" + pattern)
		if err != nil {
			return nil, fmt.Errorf("data/pokemon_rejects.json: %w", err)
		}
		p.lots = append(p.lots, lot)
	}
	var vocabulary pokemonWords
	err = readData("data/pokemon_words.json", &vocabulary)
	if err != nil {
		return nil, err
	}
	p.rejects = phrases(rejects.Phrases)
	for _, word := range rejects.NotCardNumbersAfter {
		p.notNumbered = append(p.notNumbered, words(word))
	}
	p.oddities = phrases(vocabulary.NotThePlainCard)
	p.serials, err = compileAll("data/pokemon_words.json", vocabulary.SerialPatterns)
	if err != nil {
		return nil, err
	}
	p.serialNames = serialNamesPattern(vocabulary.SerialNames)
	printRunOf := map[string]string{}
	for _, run := range vocabulary.PrintRuns {
		printRunOf[run.Set+"/"+numberKey(run.Number)] = run.Run
		p.printRunNames[run.Run] = true
	}
	p.eras = phrases(vocabulary.EraPhrases)
	p.harmless = phrases(vocabulary.HarmlessWords)
	optional := phrases(vocabulary.OptionalSetPhrases)
	for slug, named := range vocabulary.VariantWords {
		p.variants[slug] = labelledAs(slug, named)
		addNumbered(p.variants[slug]...)
	}
	for _, slug := range vocabulary.UnwordedVariants {
		p.variants[slug] = []string{}
	}
	for era, set := range vocabulary.EraSets {
		p.eraSets[words(era)] = words(set)
	}
	p.eraSetNames = slices.Sorted(maps.Values(p.eraSets))
	for slug, hinted := range vocabulary.VariantHints {
		p.hints[slug] = phrases(hinted)
	}
	p.patterns = vocabulary.Patterns
	for set, eras := range vocabulary.BlackStarPromoSets {
		p.blackStarSets[words(set)] = phrases(eras)
	}
	for slug, named := range vocabulary.TraitWords {
		p.traits[slug] = labelledAs(slug, named)
	}
	for set, eras := range vocabulary.EraPromoSets {
		p.eraPromoSets[words(set)] = phrases(eras)
	}
	p.boxes = phrases(vocabulary.PromoBoxes)
	p.packaging = slices.Compact(longestFirst(slices.Concat(phrases(vocabulary.PromoPackaging), p.boxes)))
	for set, wordings := range vocabulary.PromoSetWordings {
		p.setWordings[words(set)] = longestFirst(phrases(wordings))
	}
	p.descriptions = longestFirst(phrases(vocabulary.PromoDescriptions))
	p.nameSuffixes = phrases(vocabulary.NameSuffixes)
	promoSets := map[string]bool{}
	boxNames := map[string]bool{}
	for _, name := range phrases(vocabulary.PromoBoxNames) {
		boxNames[name] = true
	}
	expansionNames := map[string]bool{}
	p.exEra.From, p.exEra.To = vocabulary.ExEra.From, vocabulary.ExEra.To
	for _, kind := range vocabulary.GraderWordsInNames {
		pattern := `(?i)\b` + strings.Join(strings.Fields(regexp.QuoteMeta(kind)), `\s+`) + `\b`
		p.graderWords = append(p.graderWords, regexp.MustCompile(pattern))
	}
	kitName, halfDeck := words(vocabulary.KitName), words(vocabulary.KitHalfDeck)
	for _, rarity := range vocabulary.ReprintRarities {
		p.reprintRarities = append(p.reprintRarities, matcher.RarityName(rarity))
	}
	for opening, set := range vocabulary.LabelOpenings {
		p.openings[words(opening)] = words(set)
	}
	for _, rewrite := range p.aliases {
		addNumbered(rewrite.From, rewrite.To)
	}
	addNumbered(p.eras...)
	addNumbered(p.harmless...)

	for _, code := range b.GetAllSets() {
		set, err := b.GetSet(code)
		if err != nil {
			return nil, fmt.Errorf("set %s: %w", code, err)
		}
		setName := words(reSetCode.ReplaceAllString(set.Name, ""))
		for _, phrase := range optional {
			setName = strings.Join(strings.Fields(strings.ReplaceAll(without(setName, phrase), gap, " ")), " ")
		}
		addNumbered(words(set.Name), setName)
		p.addKit(setName, kitName, halfDeck)
		expansionCode := ""
		if code := reSetCodeLetters.FindStringSubmatch(set.Name); code != nil && set.Type != setTypePromo {
			expansionCode = code[1]
		}
		setYear := 0
		if len(set.ReleaseDate) >= 4 {
			setYear, _ = strconv.Atoi(set.ReleaseDate[:4])
		}
		p.lastPrintYear = max(p.lastPrintYear, setYear+1)
		for i := range set.Cards {
			card := &set.Cards[i]
			if card.Language != "" && card.Language != languageEnglish {
				continue
			}
			number := numberKey(card.PlainNumber)
			if number == "" {
				number = numberKey(card.Number)
			}
			product, _ := strconv.ParseInt(card.Identifiers[idTCGplayerProduct], 10, 64)
			if number == "" || product == 0 {
				continue
			}
			addNumbered(words(card.Name))
			prefix := reNumberPrefix.FindString(number)
			if set.Type == setTypePromo && prefix != "" {
				if prefixCounts[prefix] == nil {
					prefixCounts[prefix] = map[string]int{}
				}
				prefixCounts[prefix][setName]++
			}
			indexed := &pokemonCard{
				card:     card,
				name:     words(card.Name),
				set:      setName,
				setYear:  setYear,
				setSize:  set.BaseSetSize,
				promoSet: set.Type == setTypePromo,
				product:  product,
				number:   number,
			}
			p.byNumber[number] = append(p.byNumber[number], indexed)
			if run, ok := printRunOf[card.SetCode+"/"+number]; ok {
				p.printRuns[product] = run
			}
			// A letter the plain number drops ("SM104a" of SM104) keeps a
			// product of its own apart: a title that writes it means that one.
			full := numberKey(card.Number)
			if full != "" && full != number {
				p.byNumber[full] = append(p.byNumber[full], indexed)
			}
		}
		p.addExpansion(set, setName, expansionCode, vocabulary.EraPromoExpansionCodes)
		if p.isExpansion(set) && setName != "" {
			boxNames[setName], expansionNames[setName] = true, true
		}
		if set.Type == setTypePromo {
			promoSets[setName] = true
		}
	}
	err = checkSetWordings(p.setWordings, promoSets)
	if err != nil {
		return nil, err
	}
	p.boxNames = longestFirst(slices.Collect(maps.Keys(boxNames)))
	p.expansionNames = longestFirst(slices.Collect(maps.Keys(expansionNames)))
	for name := range numbered {
		p.numbered = append(p.numbered, name)
	}
	for promoSet := range p.expansions {
		slices.SortStableFunc(p.expansions[promoSet], func(a, b string) int { return len(b) - len(a) })
	}
	p.promoPrefixes = slices.Sorted(maps.Keys(prefixCounts))
	for _, prefix := range p.promoPrefixes {
		best := 0
		for _, set := range slices.Sorted(maps.Keys(prefixCounts[prefix])) {
			if prefixCounts[prefix][set] > best {
				best, p.prefixOwner[prefix] = prefixCounts[prefix][set], set
			}
		}
	}
	slices.SortFunc(p.numbered, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	p.halfDeckNames = slices.Sorted(maps.Keys(p.halfDecks))
	return p, nil
}

// addExpansion lists a set among its era's expansions (EraPromoExpansionCodes)
// where its code's letters are the era's and it holds no reprint.
func (p *Pokemon) addExpansion(set *matcher.Set, setName, code string, eraCodes map[string][]string) {
	if code == "" {
		return
	}
	for i := range set.Cards {
		if slices.Contains(p.reprintRarities, set.Cards[i].Rarity) {
			return
		}
	}
	for promoSet, codes := range eraCodes {
		if slices.Contains(codes, code) {
			p.expansions[words(promoSet)] = append(p.expansions[words(promoSet)], setName)
		}
	}
}

// checkSetWordings answers an error for a PromoSetWordings key that names no
// promo set (promoSets, as a title spells their names): a misspelled key
// would otherwise explain nothing, silently.
func checkSetWordings(wordings map[string][]string, promoSets map[string]bool) error {
	for _, set := range slices.Sorted(maps.Keys(wordings)) {
		if !promoSets[set] {
			return fmt.Errorf("data/pokemon_words.json: promo_set_wordings names %q, which is no promo set", set)
		}
	}
	return nil
}

// isExpansion reports whether a set is an expansion (expansionNames).
func (p *Pokemon) isExpansion(set *matcher.Set) bool {
	if set.Type == setTypePromo || set.BaseSetSize == 0 {
		return false
	}
	return !slices.ContainsFunc(set.Cards, func(card matcher.Card) bool {
		return slices.Contains(p.reprintRarities, card.Rarity)
	})
}

// addKit reads a trainer kit's set name, "<kit name words> <A> and <B>"
// ("xy trainer kit pikachu libre and suicune"): each half deck is numbered
// from 1, so a title names a card of the kit by its half ("xy trainer kit
// half deck suicune") and the card's name, while the kit's name spells
// both halves' names.
func (p *Pokemon) addKit(setName, kitName, halfDeck string) {
	if kitName == "" || halfDeck == "" {
		return
	}
	at := strings.Index(" "+setName+" ", " "+kitName+" ")
	if at < 0 {
		return
	}
	head := strings.TrimSpace(setName[:at+len(kitName)])
	first, second, found := strings.Cut(strings.TrimSpace(setName[at+len(kitName):]), " and ")
	if !found || first == "" || second == "" {
		return
	}
	// A kit numbered in its name ("ex trainer kit 1 latias and latios")
	// keeps the number with the kit, not with the first half.
	if number, rest, cut := strings.Cut(first, " "); cut && strings.Trim(number, "0123456789") == "" {
		head, first = head+" "+number, rest
	}
	p.kitHalves[setName] = []string{first, second}
	for _, half := range []string{first, second} {
		p.halfDecks[head+" "+halfDeck+" "+half] = setName + " " + half
	}
}

// numberKey spells a collector number for comparison: lower case, without
// its "/total" (reTotal) and its padding zeros ("swsh092" is "swsh92"); "3/T"
// and "0" stay whole, as an index key must, so it is not foldNumber.
func numberKey(number string) string {
	number = reTotal.ReplaceAllString(strings.ToLower(strings.TrimSpace(number)), "")
	prefix := reNumberPrefix.FindString(number)
	trimmed := strings.TrimLeft(number[len(prefix):], "0")
	if trimmed == "" {
		return number
	}
	return prefix + trimmed
}

// labelledAs answers the words a title names a promo type by: its label
// (matcher/pokemon's PromoTypeLabel, the title-cased type for one the matcher
// has no label for, never an error) and the words given, longest first.
func labelledAs(promoType string, besides []string) []string {
	return phrases(slices.Concat([]string{pokemonrules.PromoTypeLabel(promoType)}, besides))
}

// pokemonAliases is data/pokemon_aliases.json: the editions of
// matcher/pokemon's edition aliases a title writes, then the house's own.
type pokemonAliases struct {
	EditionAliases []string `json:"edition_aliases"`
	Aliases        []alias  `json:"aliases"`
}

// resolvePokemonAliases answers the file's aliases, each edition alias
// rewritten to the set the matcher files it under; an edition the matcher
// holds no alias for is an error.
func resolvePokemonAliases(file pokemonAliases) ([]alias, error) {
	var out []alias
	for _, edition := range file.EditionAliases {
		set, found := pokemonrules.EditionAlias(edition)
		if !found {
			return nil, fmt.Errorf("data/pokemon_aliases.json: matcher/pokemon holds no edition alias %q", edition)
		}
		out = append(out, alias{From: words(edition), To: words(set)})
	}
	return append(out, file.Aliases...), nil
}

// Match finds the card and printing a row's title names. It reads the title
// the plain way first and, whenever that verdict is not Matched (ambiguous,
// rejected or unmatched alike), reads it again widened (readBody, named) and
// answers that second verdict: a label's opening word, a slash between
// names and a name read outside its own set's name are readings tried
// after the plain one, never in its place, so a card the plain reading
// matches is the verdict whatever the widened one would say, while a
// plain ambiguous verdict may be rescued by the widened reading. A plain
// verdict that found the card and left only its printing open stands unless
// the widened reading matches.
func (p *Pokemon) Match(row Row) Verdict {
	verdict := run(pokemonPass{p, false}, row)
	if verdict.Status == Matched {
		return verdict
	}
	widened := run(pokemonPass{p, true}, row)
	if widened.Status != Matched && verdict.Status == Ambiguous && verdict.Reason == ReasonPrinting {
		return verdict
	}
	return widened
}

// pokemonPass reads a title the plain or the widened way.
type pokemonPass struct {
	*Pokemon
	widened bool
}

// pokemonBody is what readTitle carries to resolve: the seamed body the
// finishes and leftover words are read from, the year the near-year rule
// reads (statedYear), and the print run screen cut out ("" for none).
type pokemonBody struct {
	seamed   string
	year     int
	printRun string
}

// screen reads a title's serial numbers (readsSerial) and the words naming
// a serial copy (cutSerialNames) out and parses the whole title: a house can
// write "Japanese" or "Lot of 2" after the grade as easily as before it.
func (p *Pokemon) screen(row Row) screening {
	numbered := p.grades.parse(joinGraderWords(row.Title, p.graderWords))
	printRun := ""
	title, serial := p.cutSerials(row.Title, p.readsSerial(numberKey(numbered.Number), &printRun))
	title, named := p.cutSerialNames(title)
	serial = serial || named
	whole := words(title)
	parsed := p.grades.parse(joinGraderWords(title, p.graderWords))
	return screening{title: title, serial: serial, whole: whole, screened: whole,
		language: reLanguage.FindString(row.Title), parsed: &parsed, extra: pokemonBody{printRun: printRun}}
}

// readsSerial reads only a run with no number before it as a serial number
// ("#5 /500"), not where it is the base run of a set holding the title's
// number ("#93 /110"), and one over a print run (PrintRuns) into printRun.
func (p *Pokemon) readsSerial(number string, printRun *string) serialVeto {
	return func(_, before, run string, serial bool) serialRead {
		size, _ := strconv.Atoi(run)
		ofSet := slices.ContainsFunc(p.byNumber[number], func(candidate *pokemonCard) bool {
			return candidate.setSize == size
		})
		switch {
		case !serial || before != "" || ofSet:
			return fractionStays
		case p.printRunNames[run]:
			*printRun = run
			return fractionCut
		}
		return serialCut
	}
}

// refused refuses a language word, then a reject phrase (a promo box's words
// kept out of a single card's), a lot, an oddity outside the name of a card
// the numbers name (marksACopy), and several cards listed, in that order.
func (p *Pokemon) refused(row Row, s screening) string {
	if s.language != "" {
		return ReasonLanguage
	}
	parsed := *s.parsed
	unboxed := s.whole
	if singleCard(row, parsed) {
		unboxed = withoutEach(unboxed, p.boxes)
	}
	if p.rejected(unboxed) || p.inLot(row.Title) {
		return ReasonNonSetProduct
	}
	for _, phrase := range p.oddities {
		if p.marksACopy(s.whole, phrase, parsed.Number, readNumber(row.Number)) {
			return ReasonVariant
		}
	}
	if p.listsCards(row.Title) {
		return ReasonNonSetProduct
	}
	return ""
}

// readTitle spells the body and the words after the grade the plain and the
// seamed way, and reads the year the house states or the title opens with;
// the house's number and year only choose the cards the gates look at.
func (p pokemonPass) readTitle(reading *titleReading) {
	parsed := reading.parsed
	tail := p.grades.tailWords(parsed.Tail, parsed.Score, reading.slab.Grade)
	body, seamed := p.readBody(parsed.Body, tail, p.widened)
	reading.body = body
	printRun := pokemonBodyOf(reading).printRun
	reading.extra = pokemonBody{seamed: seamed, year: statedYear(reading.row.Year, parsed.Year), printRun: printRun}
	reading.titled, reading.stated = parsed.Number, readNumber(reading.row.Number)
}

// final answers a title carrying a print run (PrintRuns) as a serial copy
// unless it matched the product that run is printed on.
func (p pokemonPass) final(verdict Verdict, reading *titleReading) Verdict {
	printRun := pokemonBodyOf(reading).printRun
	if printRun != "" && (verdict.Status != Matched || p.printRuns[verdict.ProductID] != printRun) {
		verdict = serialCopy(verdict, true)
	}
	return p.titleDefaults.final(verdict, reading)
}

// pokemonBodyOf answers what readTitle carried.
func pokemonBodyOf(reading *titleReading) pokemonBody {
	body, ok := reading.extra.(pokemonBody)
	if !ok {
		return pokemonBody{}
	}
	return body
}

// pickNumber reads the title's number where the house states none or the
// same; with no "#" number, a bare one (strayNumber) other than the stated
// disagrees. A title number naming no card gives way, else it disagrees.
func (p pokemonPass) pickNumber(reading *titleReading) numberPick {
	titled, stated := reading.titled, reading.stated
	switch {
	case stated == "" || sameNumber(stated, titled):
		return pickTitled(reading)
	case titled == "":
		stray := p.strayNumber(reading.parsed.Body, stated, reading.parsed.Year, reading.row.Year)
		if stray == "" {
			return pickStated(reading)
		}
		return disagreeing(stray, false)
	case len(p.named(titled, reading.body, p.widened)) == 0:
		return pickStated(reading)
	}
	return disagreeing(titled, true)
}

func (p pokemonPass) resolveNumber(number string, _ bool, reading *titleReading) Verdict {
	body := pokemonBodyOf(reading)
	return p.resolve(reading.slab, number, reading.body, body.seamed, body.year, p.widened)
}

// listsCards reports whether a title carries two or more different
// collector numbers marked with "#", whatever stands between them ("#SWSH260
// Charizard VMAX #SWSH261", "#261 / #262"): a lot of several cards. A
// number with its total is one number ("#RC7/RC25"), and a number after a
// word in NotCardNumbersAfter is no collector number.
func (p *Pokemon) listsCards(title string) bool {
	numbers := map[string]bool{}
	for _, found := range reNumber.FindAllStringSubmatchIndex(title, -1) {
		number := strings.TrimRight(title[found[2]:found[3]], ".-_/")
		if !strings.ContainsAny(number, "0123456789") {
			continue
		}
		before := strings.Fields(words(title[:found[0]]))
		if len(before) > 0 && strings.Trim(before[len(before)-1], "0123456789") == "" {
			before = before[:len(before)-1]
		}
		if len(before) > 0 && slices.Contains(p.notNumbered, before[len(before)-1]) {
			continue
		}
		numbers[numberKey(number)] = true
	}
	return len(numbers) > 1
}

// marksACopy reports whether a title, spelled by words, carries an oddity
// phrase outside the name of a card its numbers (the title's and the
// house's) name, where that name holds a word of the phrase: "Faded Town
// #73" is the card, while "League Staff" in a title numbered for a Pikachu
// marks a staff copy.
func (p *Pokemon) marksACopy(whole, phrase string, numbers ...string) bool {
	shares := func(name string) bool {
		return slices.ContainsFunc(strings.Fields(phrase), func(word string) bool { return hasPhrase(name, word) })
	}
	for _, number := range numbers {
		if number == "" {
			continue
		}
		for _, candidate := range p.byNumber[numberKey(number)] {
			for shares(candidate.name) && hasPhrase(whole, candidate.name) {
				whole = without(whole, candidate.name)
			}
		}
	}
	return hasPhrase(whole, phrase)
}

// readBody spells a title's body and the words after its grade (tail) the
// way the gates read them: by words, its "#number" taken out, a trainer
// kit's half deck read as the kit (addKit) and the aliases applied, in their
// order; read widened, also a slash between names read as "&" and the set a
// label's opening word names (LabelOpenings) written for it. An alias that
// writes more than it reads is not applied to a body that already spells
// what it writes: "Rocket" is Team Rocket, and "Team Rocket" is left as it
// is; one that writes less ("Expedition Base Set" to "Expedition") always
// is. The collector number is matched on its own: left in, the "2" of "#2"
// would spell "Base Set 2" out of a Base Set card.
//
// It answers two spellings. The plain one, which the name, set and variant
// gates read, runs the words on. The seamed one, which the finishes and the
// leftover words are read from, holds a seam where the number was, between
// body and tail and for a "+": a phrase reads across a seam, a finish
// wording does not ("Holo #3 Reverse" and "Holo + Reverse" are no reverse
// holo).
func (p *Pokemon) readBody(raw, tail string, widened bool) (plain, seamed string) {
	var pieces []string
	for _, number := range append(reNumber.Split(raw, -1), tail) {
		for _, piece := range strings.Split(number, "+") {
			if widened {
				piece = reNameSlash.ReplaceAllString(piece, "$1 & $2")
			}
			spelled := words(piece)
			if spelled != "" {
				pieces = append(pieces, spelled)
			}
		}
	}
	return p.respell(strings.Join(pieces, " "), widened), p.respell(strings.Join(pieces, " "+seam+" "), widened)
}

// respell applies to a body spelled by words what readBody writes for it:
// the set of a label's opening word, read widened, the kits and the aliases.
func (p *Pokemon) respell(body string, widened bool) string {
	opening, rest, _ := strings.Cut(body, " ")
	if set, labelled := p.openings[opening]; labelled && widened {
		body = strings.TrimSpace(set + " " + rest)
	}
	for _, halfDeck := range p.halfDeckNames {
		if hasPhrase(body, halfDeck) {
			body = replacePhrase(body, halfDeck, p.halfDecks[halfDeck])
		}
	}
	return aliased(body, p.aliases)
}

// resolve finds the card and printing a collector number and a title's body
// name, from the slab already read: the name, set, year, variant, printing
// (the finishes the seamed body reads) and leftover-words gates, then the
// site's own resolution.
func (p *Pokemon) resolve(verdict Verdict, number, body, seamed string, year int, widened bool) Verdict {
	finishes := parseFinishes(seamed)
	named := p.named(number, body, widened)
	unprefixed := p.namedWithoutPrefix(number, body, widened)
	if len(named) == 0 && len(unprefixed) == 0 {
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	inSet := p.inNamedSet(named, body)
	if len(inSet) == 0 {
		inSet = p.inNamedSet(unprefixed, body)
	}
	if len(inSet) == 0 {
		inSet = p.promoSetOf(named, number, body, seamed, year)
		// Promo sets the title names only by the number are never told apart
		// by a printing: two sets left are two cards.
		if len(setsOf(inSet)) > 1 {
			return ambiguous(verdict, ReasonSeveralCards, productsOf(inSet))
		}
	}
	if len(inSet) == 0 {
		return answer(verdict, Rejected, ReasonNoSetOverlap)
	}
	verdict.Method, verdict.Score = methodNumberNameSet, 1
	ofYear := nearYear(inSet, year)
	if len(ofYear) == 0 {
		return ambiguous(verdict, ReasonYear, productsOf(inSet))
	}
	cards := p.namedVariant(p.titledCopies(ofYear, body, year), body)
	if p.exUndecided(cards, finishes) {
		return ambiguous(verdict, ReasonPrinting, productsOf(cards))
	}

	options := p.options(cards, finishes)
	if len(options) != 1 {
		candidates, reason := productsOf(cards), ReasonPrinting
		switch {
		case len(candidates) > 1:
			reason = ReasonSeveralCards
		// One product sold in several printings: a copy it may be, or a word
		// left over, stands first between the title and a match.
		case len(options) > 1 && p.unnamedVariant(cards[0], body):
			reason = ReasonVariant
		case len(options) > 1 && len(p.unexplained(body, seamed, cards[0])) > 0:
			reason = ReasonUnexplained
		}
		return ambiguous(verdict, reason, candidates)
	}
	chosen := options[0]
	if p.finishChoseCopy(cards, chosen.card, body) {
		return ambiguous(verdict, ReasonVariant, productsOf(cards))
	}
	if p.unnamedVariant(chosen.card, body) {
		return ambiguous(verdict, ReasonVariant, []int64{chosen.card.product})
	}
	if len(p.unexplained(body, seamed, chosen.card)) > 0 {
		return ambiguous(verdict, ReasonUnexplained, []int64{chosen.card.product})
	}

	return settle(p.backend, verdict, chosen.card.product, chosen.finish.TCGplayer, chosen.card.card.FoilUUIDs[chosen.finish.Slug])
}

// named answers the cards with the title's number whose name the title
// spells, the longer name winning over a name inside it ("Dark Charizard"
// over "Charizard"). Read widened, a name the card's own set spells is read
// outside it: "XY Trainer Kit: Pikachu Libre & Suicune" numbers both a
// Pikachu Libre and a Suicune 14, and its name names neither. The plain
// reading keeps "Detective Pikachu #10", named only by its set's name.
func (p *Pokemon) named(number, body string, widened bool) []*pokemonCard {
	var named []*pokemonCard
	for _, candidate := range p.byNumber[numberKey(number)] {
		read := body
		if widened {
			read = without(body, candidate.set)
		}
		if spellsName(read, candidate.name) {
			named = append(named, candidate)
		}
	}
	return outnamed(named, func(candidate *pokemonCard) string { return candidate.name })
}

// spellsName reports whether a title's body spells a card's name: word for
// word, or for a gold star card its Pokemon and "gold star" apart.
func spellsName(body, name string) bool {
	if hasPhrase(body, name) {
		return true
	}
	pokemon, star := goldStarOf(name)
	return star && hasPhrase(body, goldStar) && hasPhrase(body, pokemon)
}

// goldStarOf answers the Pokemon a gold star card is named after ("rayquaza"
// of "rayquaza star"), and whether the name is a gold star card's.
func goldStarOf(name string) (string, bool) {
	if !strings.HasSuffix(name, starSuffix) || strings.HasSuffix(name, prismStar) {
		return "", false
	}
	return strings.TrimSuffix(name, starSuffix), true
}

// inNamedSet keeps the cards whose set the title spells out, word for word
// and side by side, or names by its era alone (eraSets). A set named inside
// another's name loses to it ("Base Set" to "Base Set 2"), a card a Classic
// Collection reprints loses to the reprint ("Celebrations Classic
// Collection Next Destinies Mewtwo EX" is the reprint), and a set that is
// only the era's name loses to a set named beside it ("Diamond and Pearl"
// to "Majestic Dawn").
func (p *Pokemon) inNamedSet(named []*pokemonCard, body string) []*pokemonCard {
	var spelled []*pokemonCard
	for _, candidate := range named {
		if hasPhrase(body, candidate.set) || p.namedByEra(body, candidate.set) {
			spelled = append(spelled, candidate)
		}
	}
	out := slices.DeleteFunc(slices.Clone(spelled), func(candidate *pokemonCard) bool {
		return slices.ContainsFunc(spelled, func(other *pokemonCard) bool {
			return other.set != candidate.set && hasPhrase(other.set, candidate.set) ||
				slices.Contains(p.originals(other), candidate)
		})
	})
	isEra := func(candidate *pokemonCard) bool {
		return slices.Contains(p.eras, candidate.set) || slices.Contains(p.eraSetNames, candidate.set)
	}
	notEra := slices.DeleteFunc(slices.Clone(out), isEra)
	if len(notEra) > 0 {
		return notEra
	}
	return out
}

// namedWithoutPrefix answers the promo cards a title names whose number is
// the title's with a promo set's letters before it: "#092" of a card the
// catalog numbers SWSH092. A number that has letters of its own answers
// none. These cards still need their set spelled out (inNamedSet), which is
// what tells SWSH092 from SM92.
func (p *Pokemon) namedWithoutPrefix(number, body string, widened bool) []*pokemonCard {
	key := numberKey(number)
	if key == "" || reNumberPrefix.MatchString(key) {
		return nil
	}
	var out []*pokemonCard
	for _, prefix := range p.promoPrefixes {
		for _, candidate := range p.named(prefix+key, body, widened) {
			if candidate.promoSet {
				out = append(out, candidate)
			}
		}
	}
	return out
}

// promoSetOf keeps the promo cards whose set a title names by the card's
// number and name alone, for a title that spells no set the cards are in:
//   - a number with a promo prefix ("SM60", "BW73") names the promo set that
//     owns the prefix (prefixOwner), whatever box the title names between
//     ("Sun & Moon Charizard GX Premium Collection Black Star Promo #SM60"),
//     where that set is the only promo set holding the card: SM01 Rowlet is
//     SM Promos' and First Partner Pack's, DP16 Pikachu Diamond and Pearl
//     Promos' and Countdown Calendar Promos', and a title that spells
//     neither set leaves both (several cards). The title must call the card
//     a promo (promoWords), unless every card under the number and name is
//     the owner's ("HGSS02" Lugia);
//   - a number with a letter after its digits ("55a"), under a promo word,
//     names the one promo set holding it, as the letter is how the catalog
//     keeps an alternate art promo apart from the set card it shares the
//     digits with; two sets holding it are several cards;
//   - a number without letters names the promo set of the era the title
//     names (eraPromos), where it calls the card a promo or names the box
//     it came in;
//   - failing that, a number without letters under "Black Star" ("Black
//     Star Promo #13") names one of the sets in BlackStarPromoSets
//     (Wizards' and Nintendo's) begun by the title's year, where the title
//     carries no era phrase but those the set allows ("EX" for Nintendo's).
//     Several sets left are several cards, never a guess.
func (p *Pokemon) promoSetOf(named []*pokemonCard, number, body, seamed string, year int) []*pokemonCard {
	called := slices.ContainsFunc(promoWords, func(phrase string) bool { return hasPhrase(body, phrase) })
	key := numberKey(number)
	prefix := reNumberPrefix.FindString(key)
	promos := slices.DeleteFunc(slices.Clone(named), func(candidate *pokemonCard) bool { return !candidate.promoSet })
	if prefix != "" {
		owner, owned := p.prefixOwner[prefix]
		onlyOwners := owned && len(promos) == len(named) && slices.Equal(setsOf(promos), []string{owner})
		if !called && !onlyOwners {
			return nil
		}
		if len(setsOf(promos)) > 1 {
			return promos
		}
		return slices.DeleteFunc(promos, func(candidate *pokemonCard) bool { return !owned || candidate.set != owner })
	}
	if called && reLettered.MatchString(key) {
		return promos
	}
	boxed := slices.ContainsFunc(p.boxes, func(box string) bool { return hasPhrase(body, box) })
	if called || boxed {
		ofEra := p.eraPromos(promos, seamed, year)
		if len(ofEra) > 0 {
			return ofEra
		}
	}
	if !called || year == 0 || !hasPhrase(body, "black star") {
		return nil
	}
	return slices.DeleteFunc(promos, func(candidate *pokemonCard) bool {
		allowed, listed := p.blackStarSets[candidate.set]
		if !listed || candidate.setYear == 0 || candidate.setYear > year {
			return true
		}
		rest := without(body, candidate.name)
		return slices.ContainsFunc(p.eras, func(era string) bool {
			return hasPhrase(rest, era) && !slices.Contains(allowed, era)
		})
	})
}

// eraPromos keeps the promo cards of a set in EraPromoSets whose era the
// title names outside the card's name ("Mega" of "Mega Lucario ex" is the
// card's), begun by the title's year where it has one: "Scarlet and Violet
// Paldean Fates Elite Trainer Box Mimikyu #075" is the Scarlet & Violet
// promo, as Paldean Fates holds no Mimikyu 75. Every other word of the
// title must be one unboxedWords explains: "Prize Pack Series 3",
// "Professor Program", "McDonald's Collection 2023" or a set's name with no
// box beside it names a copy sold apart, and keeps the title from the plain
// promo. It reads the seamed body.
func (p *Pokemon) eraPromos(promos []*pokemonCard, seamed string, year int) []*pokemonCard {
	finishes := parseFinishes(seamed)
	return slices.DeleteFunc(slices.Clone(promos), func(candidate *pokemonCard) bool {
		eras, listed := p.eraPromoSets[candidate.set]
		if !listed || (year != 0 && candidate.setYear > year) {
			return true
		}
		rest := without(seamed, candidate.name)
		if !slices.ContainsFunc(eras, func(era string) bool { return hasPhrase(rest, era) }) {
			return true
		}
		return len(p.unboxedWords(rest, p.expansions[candidate.set], finishes)) > 0
	})
}

// unboxedWords answers the words of a promo's title, its name taken out,
// that say nothing of where the promo came from: words that are not a
// promo box (PromoBoxes), a word calling the card a promo, the wording of a
// finish the title reads (finishes, withoutFinishes), an era or a harmless
// description, nor the name of one of the era's expansions (given)
// standing right before a box, promo words between allowed ("Paldean Fates
// Elite Trainer Box", "Ascended Heroes Black Star Promo Premium Poster
// Collection"): the expansion the box was sold for. An expansion's name
// with no box after it is no such word.
func (p *Pokemon) unboxedWords(rest string, expansions, finishes []string) []string {
	rest = withoutFinishes(p.withoutBox(rest, expansions), finishes, false)
	rest = withoutEach(rest, slices.Concat(p.harmless, p.eras))
	return slices.DeleteFunc(strings.Fields(rest), func(word string) bool { return word == gap || word == seam })
}

// withoutBox takes out of a promo's title what tells where the promo came
// from: the name of one of its era's expansions (given) right before a promo
// box, the boxes themselves and the words calling the card a promo.
func (p *Pokemon) withoutBox(rest string, expansions []string) string {
	for _, expansion := range expansions {
		if p.boxedAfter(rest, expansion) {
			rest = without(rest, expansion)
		}
	}
	rest = withoutEach(rest, slices.Concat(p.boxes, promoWords))
	return rest
}

// packagingOut takes out of a promo's title the package it came in: the
// packaging words (PromoPackaging, PromoBoxes) and, right before them, the
// name the package is sold under (PromoBoxNames, or a set's name: "Shining
// Fates Elite Trainer Box", "Battle Heart Tin", "Hidden Fates Pin
// Collection"), or before one of the card's own variant phrases given
// ("Obsidian Flames Center ETB"), which the card explains either way. The
// names given (an era promo set's expansions, which its boxes were sold for)
// count as PromoBoxNames do, and no phrase refused is read. A box's name
// with no packaging after it is left, as a set's name alone may name a copy
// sold apart.
func (p *Pokemon) packagingOut(rest string, variants, names []string, refused func(string) bool) string {
	packages := slices.DeleteFunc(longestFirst(slices.Concat(p.packaging, variants)), refused)
	for _, name := range longestFirst(slices.Concat(p.boxNames, names)) {
		if refused(name) {
			continue
		}
		for packedAfter(rest, name, packages) {
			rest = without(rest, name)
		}
	}
	rest = withoutEach(rest, packages)
	return rest
}

// boxedAfter reports whether a title's words carry the phrase right before
// a promo box, with only promo words between.
func (p *Pokemon) boxedAfter(text, phrase string) bool {
	return packedAfter(text, phrase, p.boxes)
}

// packedAfter reports whether a title's words carry the phrase right before
// one of the packages given, with only promo words between.
func packedAfter(text, phrase string, packages []string) bool {
	padded := " " + unseamed(text) + " "
	at := strings.Index(padded, " "+phrase+" ")
	if at < 0 {
		return false
	}
	after := padded[at+len(phrase)+1:]
	for trimmed := true; trimmed; {
		trimmed = false
		for _, word := range promoWords {
			if strings.HasPrefix(after, " "+word+" ") {
				after, trimmed = after[len(word)+1:], true
			}
		}
	}
	return slices.ContainsFunc(packages, func(box string) bool { return strings.HasPrefix(after, " "+box+" ") })
}

// namedByEra reports whether a title's body names a set by the era it opens
// ("HeartGold & SoulSilver" for HeartGold SoulSilver).
func (p *Pokemon) namedByEra(body, set string) bool {
	for era, first := range p.eraSets {
		if first == set && hasPhrase(body, era) {
			return true
		}
	}
	return false
}

// nearYear keeps the cards whose set came out within maxYearsApart of the
// title's year, and of those the ones within a year when some are. Promo
// sets run for years and are always kept; a title with no year keeps all.
func nearYear(cards []*pokemonCard, year int) []*pokemonCard {
	if year == 0 {
		return cards
	}
	within := func(years int) []*pokemonCard {
		return slices.DeleteFunc(slices.Clone(cards), func(candidate *pokemonCard) bool {
			if candidate.promoSet || candidate.setYear == 0 {
				return false
			}
			return candidate.setYear-year > years || year-candidate.setYear > years
		})
	}
	closest := within(1)
	if len(closest) > 0 {
		return closest
	}
	return within(maxYearsApart)
}

// namedVariant tells a card from the variants sold beside it under the same
// name and number: a Poke Ball or Master Ball pattern, a metal card. A
// variant is kept only when the title names it; when the title names none,
// the plain cards are kept. Cards whose variant the data has no words for,
// or whose variant the title only hints at ("Center" for a Pokemon Center
// copy, "Cosmos" for a cosmos holo), are left in, so the verdict stays
// ambiguous and nothing is guessed.
func (p *Pokemon) namedVariant(cards []*pokemonCard, body string) []*pokemonCard {
	if len(cards) < 2 {
		return cards
	}
	var named, plain []*pokemonCard
	for _, candidate := range cards {
		if len(candidate.card.PromoTypes) == 0 {
			plain = append(plain, candidate)
			continue
		}
		known := true
		titled := false
		for _, promoType := range candidate.card.PromoTypes {
			_, found := p.variants[promoType]
			known = known && found
			titled = titled || p.spellsVariant(body, promoType)
			if p.hintsVariant(body, promoType) {
				return cards
			}
		}
		if !known {
			return cards
		}
		if titled {
			named = append(named, candidate)
		}
	}
	if len(named) > 0 {
		return named
	}
	if len(plain) > 0 {
		return plain
	}
	return cards
}

// titledCopies answers, for the cards a title's set and year leave, the
// copies sold apart that the title names: cards filed elsewhere (under
// Miscellaneous Cards & Products, Prize Pack Series Cards) that print one
// of them again (reprints) and carry a variant the title spells ("Pokemon
// Day", "Cosmos Holo", "Toys R Us"), dated near the title's year
// (copyYear). "Temporal Forces Pokemon Day Collection Pikachu #051" is the
// Pokemon Day copy of Temporal Forces' 051/162, and no card of Temporal
// Forces. The cards are answered as they are where one of them carries a
// variant the title spells, or the title names no copy.
func (p *Pokemon) titledCopies(cards []*pokemonCard, body string, year int) []*pokemonCard {
	spelled := func(candidate *pokemonCard) bool { return p.spellsVariantOf(candidate, body) }
	if slices.ContainsFunc(cards, spelled) {
		return cards
	}
	var copies []*pokemonCard
	for _, candidate := range cards {
		for _, other := range p.reprints(candidate) {
			dated := copyYear(other, candidate)
			near := year == 0 || dated == 0 || (dated-year <= maxYearsApart && year-dated <= maxYearsApart)
			if spelled(other) && near && !slices.Contains(copies, other) {
				copies = append(copies, other)
			}
		}
	}
	if len(copies) == 0 {
		return cards
	}
	return copies
}

// spellsVariantOf reports whether a title's body names one of a card's
// variant promo types by its words.
func (p *Pokemon) spellsVariantOf(candidate *pokemonCard, body string) bool {
	return slices.ContainsFunc(candidate.card.PromoTypes, func(promoType string) bool {
		return p.spellsVariant(body, promoType)
	})
}

// spellsVariant reports whether a title's body names a variant promo type
// by its words.
func (p *Pokemon) spellsVariant(body, promoType string) bool {
	return slices.ContainsFunc(p.variants[promoType], func(phrase string) bool { return hasPhrase(body, phrase) })
}

// hintsVariant reports whether a title's body hints at a variant promo type
// (VariantHints) without naming it.
func (p *Pokemon) hintsVariant(body, promoType string) bool {
	hinted := slices.ContainsFunc(p.hints[promoType], func(phrase string) bool { return hasPhrase(body, phrase) })
	return hinted && !p.spellsVariant(body, promoType)
}

// unnamedVariant reports whether a card is a variant copy the title does not
// name: it carries a promo type the data has words for, and the title has
// none of them. A sole such card (the Winner Rocket's Mewtwo, the cosmos
// holo Eevee SM184) is no match for a title that does not say so: the
// houses write the variant when they mean it.
func (p *Pokemon) unnamedVariant(candidate *pokemonCard, body string) bool {
	return slices.ContainsFunc(candidate.card.PromoTypes, func(promoType string) bool {
		return len(p.variants[promoType]) > 0 && !p.spellsVariant(body, promoType)
	})
}

// finishChoseCopy reports whether the printing alone chose a variant copy
// of a card over another product of it: another product left lacks some of
// the chosen card's promo types, and the title names none of those types'
// variant or trait words. The plain Wizards Eevee #11 is sold Holofoil only
// and its JR East Stamp Rally copy Normal only: a title without "Holo"
// names neither, and the missing word must not pick the stamped copy. A
// word for a type both products carry tells nothing between them. The
// plain card is still chosen by its printing ("Holo Eevee #11"), as the
// houses write a variant when they mean it (unnamedVariant), and so are
// products that differ only by printing.
func (p *Pokemon) finishChoseCopy(cards []*pokemonCard, chosen *pokemonCard, body string) bool {
	named := func(promoType string) bool {
		words := slices.Concat(p.variants[promoType], p.traits[promoType])
		return slices.ContainsFunc(words, func(phrase string) bool { return hasPhrase(body, phrase) })
	}
	return slices.ContainsFunc(cards, func(other *pokemonCard) bool {
		if other.product == chosen.product {
			return false
		}
		lacking := slices.DeleteFunc(slices.Clone(chosen.card.PromoTypes), func(promoType string) bool {
			return slices.Contains(other.card.PromoTypes, promoType)
		})
		return len(lacking) > 0 && !slices.ContainsFunc(lacking, named)
	})
}

// copyYear answers the year a copy sold apart is dated: the release date
// the catalog gives the card itself, else its set's year where that is not
// before the card it copies came out, else 0. A copy is never older than
// what it prints, so an earlier set year (Miscellaneous Cards & Products
// is dated 1999) is a set's placeholder, not the copy's date.
func copyYear(copied, original *pokemonCard) int {
	if len(copied.card.OriginalReleaseDate) >= 4 {
		dated, err := strconv.Atoi(copied.card.OriginalReleaseDate[:4])
		if err == nil {
			return dated
		}
	}
	if copied.setYear < original.setYear {
		return 0
	}
	return copied.setYear
}

// isReprint reports whether a card is a Classic Collection reprint
// (ReprintRarities).
func (p *Pokemon) isReprint(candidate *pokemonCard) bool {
	return slices.Contains(p.reprintRarities, candidate.card.Rarity)
}

// reprints answers the cards of other sets a card prints again: the same
// name under the same number and the same printed total (SetTotal), which
// both must print. A promo prints no total, so no card filed elsewhere is
// a copy of a promo, nor a promo a copy of one.
func (p *Pokemon) reprints(candidate *pokemonCard) []*pokemonCard {
	total := strings.TrimLeft(candidate.card.SetTotal, "0")
	if total == "" {
		return nil
	}
	var out []*pokemonCard
	for _, other := range p.byNumber[candidate.number] {
		if other.set != candidate.set && other.name == candidate.name && strings.TrimLeft(other.card.SetTotal, "0") == total {
			out = append(out, other)
		}
	}
	return out
}

// originals answers the cards a Classic Collection reprint prints again:
// those reprints finds, and also a card of the same name and number in a
// set that is no promo set and prints no total in the catalog (Supreme
// Victors' Garchomp C LV.X). A missing total is safe here and nowhere
// else: originals only lets a reprint the title names beat a card whose
// set the title also spells, and explain that set's name, so it decides
// nothing for a title that does not name the Classic Collection.
func (p *Pokemon) originals(reprint *pokemonCard) []*pokemonCard {
	if !p.isReprint(reprint) {
		return nil
	}
	out := p.reprints(reprint)
	for _, other := range p.byNumber[reprint.number] {
		untotalled := other.card.SetTotal == "" && !other.promoSet
		if untotalled && other.set != reprint.set && other.name == reprint.name && !slices.Contains(out, other) {
			out = append(out, other)
		}
	}
	return out
}

// exUndecided reports whether the cards left are ex cards of the EX era
// (ExEra) that the catalog sells both as Normal and as Holofoil, as one
// product or two ("Deoxys ex" of POP Series 4, the Non-Holo and Holo
// "Ho-Oh ex" of POP Series 3), and the title names no finish. Nothing in
// such a title says which printing the slab holds, so none is taken; a
// title that says "Holo" takes Holofoil, and one that says "Non-Holo" Normal.
func (p *Pokemon) exUndecided(cards []*pokemonCard, finishWords []string) bool {
	said := func(finish string) bool { return slices.Contains(finishWords, finish) }
	if len(cards) == 0 || said(FinishHolo) || said(FinishReverseHolo) || said(FinishNonHolo) {
		return false
	}
	printed := map[string]bool{}
	for _, candidate := range cards {
		ofEra := candidate.setYear >= p.exEra.From && candidate.setYear <= p.exEra.To
		if !strings.HasSuffix(candidate.name, exSuffix) || !ofEra {
			return false
		}
		for _, finish := range printingsOf(candidate.card) {
			printed[finish.TCGplayer] = true
		}
	}
	return printed[finishNormal] && printed[finishHolofoil]
}

// isPattern reports whether the card is a pattern variant (Patterns): the
// houses call those reverse holos and the catalog calls them holofoils.
func (p *Pokemon) isPattern(candidate *pokemonCard) bool {
	return slices.ContainsFunc(candidate.card.PromoTypes, func(promoType string) bool {
		return slices.Contains(p.patterns, promoType)
	})
}

// setsOf answers the distinct sets of the cards given.
func setsOf(cards []*pokemonCard) []string {
	var out []string
	for _, candidate := range cards {
		if !slices.Contains(out, candidate.set) {
			out = append(out, candidate.set)
		}
	}
	return out
}

// options lists the printings of the cards the title's finish words leave.
// One option is a match; none or several is not.
//
// The run is strict both ways: a title that says "1st Edition" never matches
// an unlimited printing, and one that does not never matches a 1st Edition.
// "Reverse Holo" is strict, except for a pattern variant. "Holo" takes a foil
// printing other than a reverse holo. "Non-Holo" is strict: only a printing
// that is not foil, and none for a title that also says "Holo" or "Reverse
// Holo". A title that names no finish keeps every printing.
func (p *Pokemon) options(cards []*pokemonCard, finishWords []string) []option {
	var all []option
	for _, candidate := range cards {
		for _, finish := range printingsOf(candidate.card) {
			all = append(all, option{candidate, finish})
		}
	}
	wants := func(word string) bool { return slices.Contains(finishWords, word) }
	only := func(test func(option) bool) {
		all = slices.DeleteFunc(all, func(o option) bool { return !test(o) })
	}
	prefer := func(test func(option) bool) {
		if slices.ContainsFunc(all, test) {
			only(test)
		}
	}

	firstEdition := wants(FinishFirstEdition)
	only(func(o option) bool { return (o.finish.Run == matcher.Run1stEdition) == firstEdition })

	if wants(FinishNonHolo) {
		if wants(FinishHolo) || wants(FinishReverseHolo) {
			return nil
		}
		only(func(o option) bool { return !o.finish.Foil })
		return all
	}
	reverse := func(o option) bool { return o.finish.Treatment == slugReverseHolofoil }
	if wants(FinishReverseHolo) {
		only(func(o option) bool { return reverse(o) || p.isPattern(o.card) })
		prefer(reverse)
		return all
	}
	if wants(FinishHolo) {
		prefer(func(o option) bool { return !reverse(o) })
		only(func(o option) bool { return o.finish.Foil })
	}
	return all
}

// unexplained answers the words of a title that neither the card, its set
// (and for a reprint or a copy the title names, the set of the card it
// prints again; for a trainer kit's card, its halves' names), its variant
// or trait, the wordings of the finishes the body reads, which the printing
// is chosen by (withoutFinishes), the era nor a harmless description
// accounts for, nor for a promo what describes a promo (promoWordsOut). A
// word left over is how a stamped, league or store copy differs from the
// card it shares a name and number with, so a title with any is not
// matched, a promo's as a set card's. The words are read from the seamed
// body, the variants the title spells from the plain one (readBody).
func (p *Pokemon) unexplained(body, seamed string, card *pokemonCard) []string {
	rest := without(seamed, card.set)
	pokemon, star := goldStarOf(card.name)
	if star && !hasPhrase(rest, card.name) {
		rest = without(without(rest, goldStar), pokemon)
	} else {
		rest = without(rest, card.name)
	}
	// The card's own name goes first: "Here Comes Team Rocket!" holds the
	// name of the set it reprints.
	for _, half := range p.kitHalves[card.set] {
		// A kit's card is named by its half deck as well as its own name.
		rest = without(rest, half)
	}
	if p.isReprint(card) || p.spellsVariantOf(card, body) {
		// A reprint's or a named copy's title may name the set of the card
		// it prints again.
		copied := p.reprints(card)
		if p.isReprint(card) {
			copied = p.originals(card)
		}
		for _, original := range copied {
			rest = without(rest, original.set)
		}
	}
	if card.promoSet {
		rest = p.promoWordsOut(rest, body, card)
	}
	for _, promoType := range card.card.PromoTypes {
		for _, phrase := range slices.Concat(p.variants[promoType], p.traits[promoType]) {
			rest = without(rest, phrase)
		}
	}
	// The finish words the printing was chosen by are the printing's, and
	// shadowless a shadowless set's: there "Base Set" and "Shadowless" written
	// apart name the set as well. The harmless descriptions go before the
	// eras: "mega attack rare" holds the era "mega".
	finishes := parseFinishes(seamed)
	shadowless := hasPhrase(card.set, FinishShadowless)
	if shadowless && slices.Contains(finishes, FinishShadowless) {
		base := slices.DeleteFunc(strings.Fields(card.set), func(word string) bool { return word == FinishShadowless })
		rest = without(rest, strings.Join(base, " "))
	}
	rest = withoutFinishes(rest, finishes, shadowless)
	rest = withoutEach(rest, slices.Concat(p.harmless, p.eras))
	return slices.DeleteFunc(strings.Fields(rest), func(word string) bool { return word == gap || word == seam })
}

// promoWordsOut takes out of a promo's title (body), its set and name
// already taken out of rest, what describes a promo:
//   - the card's name again, as a box is often named after it ("Charizard
//     GX Premium Collection ... Charizard GX");
//   - its set's wordings (PromoSetWordings);
//   - for a card the catalog sells as one product under its number and name
//     (hasSibling), an expansion's name where the number carries its promo
//     set's letters (SWSH133: no expansion card is numbered so, and there is
//     no copy sold apart for the name to tell);
//   - PromoDescriptions;
//   - the package it came in (packagingOut), though not a kind
//     of card right after the card's name ("Tapu Koko GX Box").
//
// No phrase that tells a copy sold apart (copyOf) is taken out: one the
// copy's set name holds ("Battle Academy" of Battle Academy 2022's stamped
// Eevee V #SWSH065), or one that holds a word, hint or trait of a variant
// the copy is and the card is not ("cosmos holo" beside the cosmos
// holo Rowlet #SWSH220 sold under Miscellaneous Cards & Products, "new york
// center" beside the Pokemon Center NY Rapidash #51). The card's own set is
// no copy's set: its name is the card's.
func (p *Pokemon) promoWordsOut(rest, body string, card *pokemonCard) string {
	alone := !p.hasSibling(card)
	copySets, copyWords := p.copyWords(card)
	// A kind of card right after the card's name may be the card's own
	// ("Tapu Koko GX Box"), and is no box's name either.
	refused := func(phrase string) bool {
		return slices.ContainsFunc(copySets, func(set string) bool { return hasPhrase(set, phrase) }) ||
			slices.ContainsFunc(copyWords, func(word string) bool { return hasPhrase(phrase, word) }) ||
			(slices.Contains(p.nameSuffixes, phrase) && hasPhrase(body, card.name+" "+phrase))
	}
	// The card's own traits go first: the "Series Collector's Tin" of a
	// card that is the EX Series Collector's Tin promo holds packaging.
	var traits []string
	for _, promoType := range card.card.PromoTypes {
		traits = append(traits, p.traits[promoType]...)
	}
	lists := [][]string{{card.name}, longestFirst(traits), slices.DeleteFunc(slices.Clone(p.setWordings[card.set]), refused)}
	if alone && reNumberPrefix.MatchString(card.number) {
		lists = append(lists, p.expansionNames)
	}
	for _, list := range lists {
		rest = withoutEach(rest, list)
	}
	// A variant the card is ("Center ETB") is a package too: the box a
	// set's name stands before.
	var own []string
	for _, promoType := range card.card.PromoTypes {
		own = append(own, p.variants[promoType]...)
	}
	// The boxes are among the packaging, read past what tells a copy: the
	// Blister Exclusives' Gigalith #BW53 is no "Blister" promo.
	rest = p.packagingOut(rest, own, p.expansions[card.set], refused)
	rest = withoutEach(rest, promoWords)
	for _, phrase := range p.descriptions {
		for !refused(phrase) && hasPhrase(rest, phrase) {
			rest = without(rest, phrase)
		}
	}
	return rest
}

// copyWords answers, for the copies of a card sold apart (copyOf), the
// names of the sets other than the card's own that hold them, and the words,
// hints and traits (Variants, VariantHints, Traits) of the promo types a copy
// carries and the card does not: what a title names such a copy by
// (promoWordsOut).
func (p *Pokemon) copyWords(card *pokemonCard) ([]string, []string) {
	var sets, words []string
	for _, other := range p.byNumber[card.number] {
		if !copyOf(other, card) {
			continue
		}
		if other.set != card.set {
			sets = append(sets, other.set)
		}
		for _, promoType := range other.card.PromoTypes {
			if !slices.Contains(card.card.PromoTypes, promoType) {
				words = append(words, slices.Concat(p.variants[promoType], p.hints[promoType], p.traits[promoType])...)
			}
		}
	}
	return sets, words
}

// hasSibling reports whether the catalog sells a copy of a card apart, in
// any set (copyOf): a Battle Academy deck's stamped copy, a General Mills
// box's, a Prize Pack Series' or a World Championship Deck's.
func (p *Pokemon) hasSibling(card *pokemonCard) bool {
	return slices.ContainsFunc(p.byNumber[card.number], func(other *pokemonCard) bool { return copyOf(other, card) })
}

// copyOf reports whether a card is another product of the same card: the
// same name, the same number with the letters after its digits (the
// alternate art Zygarde EX #54a is no copy of Fates Collide's #54), and the
// same printed total. A promo prints no total, so a card that prints one is
// no copy of it: the cosmos holo Pikachu #27/111 under Miscellaneous Cards &
// Products copies a set card, not the Scarlet & Violet promo #27. An
// oversized card is no copy either, as a title naming one is rejected
// before the gates.
func copyOf(other, card *pokemonCard) bool {
	sameTotal := strings.TrimLeft(other.card.SetTotal, "0") == strings.TrimLeft(card.card.SetTotal, "0")
	sameDigits := numberKey(other.card.Number) == numberKey(card.card.Number)
	return other.product != card.product && other.name == card.name && sameDigits && sameTotal && !other.card.IsOversized
}

// strayNumber answers the first word of a title's body, as parsed, that
// carries without a "#" a number that is not the stated one, or "" when
// there is none. A "/total" is read off first. These are not numbers:
//   - a set or card name spelled in full ("Scarlet & Violet 151", "Base Set
//     2", "Porygon2"), and an ordinal ("1st Edition"); a bare "151" is a
//     number;
//   - a plausible print year (firstPrintYear to lastPrintYear), where the
//     title opened with no year or the word is the house's stated year;
//   - a store's wording, a digit with letters after it ("2-Pack"), that is
//     no catalog number.
//
// A promo number the title writes apart ("SWSH 050") agrees with the stated
// "SWSH050": the other way round from sameNumber, allowed only when the
// stated letters are a promo prefix, as TG of TG12 is not.
func (p *Pokemon) strayNumber(raw, stated string, titleYear, givenYear int) string {
	var kept []string
	for _, token := range strings.Fields(reTotalWithin.ReplaceAllString(raw, "$1")) {
		bare := strings.ToLower(strings.Trim(token, `.,;:!?()[]"'`))
		if reStoreWording.MatchString(bare) && !reOrdinal.MatchString(bare) && len(p.byNumber[numberKey(bare)]) == 0 {
			continue
		}
		kept = append(kept, token)
	}
	text := words(strings.Join(kept, " "))
	text = withoutEach(text, p.numbered)
	_, promo := p.prefixOwner[reNumberPrefix.FindString(numberKey(stated))]
	for _, word := range strings.Fields(text) {
		if !strings.ContainsAny(word, "0123456789") || reOrdinal.MatchString(word) {
			continue
		}
		year, err := strconv.Atoi(word)
		if err == nil && year >= firstPrintYear && year <= p.lastPrintYear && (titleYear == 0 || year == givenYear) {
			continue
		}
		if sameNumber(stated, word) || (promo && sameNumber(word, stated)) {
			continue
		}
		return word
	}
	return ""
}

// sameNumber reports whether a stated collector number is the title's: equal
// once both are spelled by numberKey, or the title's with only the letters
// it opens with left off ("174" for "XY174"), the same number spelled
// shorter. The other way round is not the same number: a stated "TG12" is
// not a title's "12", which is another card of the set.
func sameNumber(stated, titled string) bool {
	if stated == "" || titled == "" {
		return false
	}
	statedKey, titledKey := numberKey(stated), numberKey(titled)
	if statedKey == titledKey {
		return true
	}
	return !reNumberPrefix.MatchString(statedKey) && reNumberPrefix.MatchString(titledKey) &&
		strings.TrimLeft(reNumberPrefix.ReplaceAllString(titledKey, ""), "0") == statedKey
}
