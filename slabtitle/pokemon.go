package slabtitle

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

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
	// A house series number as the houses and the grader's label write it, of
	// one or two digits ("#6", "#06", "#28" of "Pikachu Rare #28"); "#028",
	// three digits as a collector number is written, is a card's.
	reSeriesNumber = regexp.MustCompile(`^(?:0?[1-9]|[1-9][0-9])$`)
	// A range of two numbers, several cards and not one: "#1-30", a dash with
	// no space around it, or "#1 to 30" (listsARange reads the rest);
	// "#25/128" is a card and its set's total.
	reNumberRange = regexp.MustCompile(`(?i)#\s*([0-9]+)(?:[-–—]|\s+to\s+#?)([0-9]+)`)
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
	// HouseHarmlessWords ("english"), HouseRarityWords (a rarity's: "fur") and
	// HouseTraitWords (a promo type's: "collectors window tin") are house
	// words, the last two read only on a card sold as one product
	// (houseWordsOf), which a name in a HouseCopySets set is not (loneProduct).
	HouseHarmlessWords []string            `json:"house_harmless_words"`
	HouseRarityWords   map[string][]string `json:"house_rarity_words"`
	HouseTraitWords    map[string][]string `json:"house_trait_words"`
	HouseCopySets      []string            `json:"house_copy_sets"`
	// HouseSeriesNumbers are series the houses number a card in besides its
	// collector number ("Pikachu Rare #28"), and HouseBoxWordings the shorter
	// words they name a promo box by ("tech sticker"): house words too.
	HouseSeriesNumbers []houseSeriesEntry  `json:"house_series_numbers"`
	HouseBoxWordings   map[string][]string `json:"house_box_wordings"`
	// HousePromoBoxTitles map a box, a sealed product's name, to the houses'
	// titles of it ("paldea adventure chest"), read on a promo soleNamedPromo
	// reads; HouseBoxEventTypes are promo types no box held (prerelease, staff).
	HousePromoBoxTitles map[string][]string `json:"house_promo_box_titles"`
	HouseBoxEventTypes  []string            `json:"house_box_event_types"`
	// HouseFinishVariants maps a variant promo type that is only a finish
	// ("cosmosholo") to the houses' own words for it ("cosmos"), on a card
	// soleFinishCopy reads as the title's: house words too.
	HouseFinishVariants map[string][]string `json:"house_finish_variants"`
	// HouseVariantWords maps a variant promo type to the words the houses name
	// it by besides variant_words_besides_label ("pokemon center elite trainer
	// box"): read as those are, in the house reading only.
	HouseVariantWords map[string][]string `json:"house_variant_words"`
	// VariantWords maps a catalog promo type to the words a title names it
	// by besides its label (matcher/pokemon's PromoTypeLabel).
	VariantWords map[string][]string `json:"variant_words_besides_label"`
	// UnwordedVariants only ride along with another ("organizedplay" with
	// "winner"): known, so on their own they leave no card undecided
	// (namedVariant), and never named.
	UnwordedVariants []string `json:"unworded_variants"`
	// VariantHints maps a variant promo type to words hinting at it ("center",
	// "cosmos"): a title with a hint and not the variant's words has not said
	// which copy it is.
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
	// StampedCopies names the reissues stamped with a set's name: their promo
	// type (carried alone, watermark the set), the NotThePlainCard words a title
	// says a stamp with (stampedCopy) and the words denying one ("No Stamp").
	StampedCopies struct {
		PromoType string   `json:"promo_type"`
		Words     []string `json:"words"`
		Negations []string `json:"negations"`
	} `json:"stamped_copies"`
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
	// EraPromoSets maps the promo sets numbered without letters to their era
	// phrases ("scarlet and violet"): the era and a promo word or box name the
	// set by the card's number and name (promoSetOf).
	EraPromoSets map[string][]string `json:"era_promo_sets"`
	// EraPromoExpansionCodes maps a promo set to the code letters its era's
	// expansions' names open with ("SV" of "SV10: Destined Rivals"); only such
	// an expansion's name, beside a box, is excused in a promo (unboxedWords).
	EraPromoExpansionCodes map[string][]string `json:"era_promo_expansion_codes"`
	// PromoBoxes are the boxes a promo is sold in ("elite trainer box"): one
	// calls the card its era's promo (eraPromos) and hides a reject phrase in a
	// single card's title, but explains no word of a set card's.
	PromoBoxes []string `json:"promo_boxes"`
	// PromoPackaging ("tin", "battle deck") and PromoBoxNames ("battle heart")
	// explain words only in a promo's title, a name only before its packaging;
	// none may name a copy sold apart (TestPokemonPromoWordsNameNoCopySoldApart).
	PromoPackaging []string `json:"promo_packaging"`
	PromoBoxNames  []string `json:"promo_box_names"`
	// PromoSetWordings maps a promo set to the words the houses describe its
	// cards by ("mewtwo strikes back", "van gogh"), explaining them only there;
	// a key naming no promo set is an error (checkSetWordings).
	PromoSetWordings map[string][]string `json:"promo_set_wordings"`
	// PromoSetSeries are the series a promo set's cards are sold in: a run of
	// numbers From to To, each a card of the set, and its wordings ("first
	// partner illustration s1"), the set's too, their digits no collector number.
	PromoSetSeries []struct {
		Set      string   `json:"set"`
		From     string   `json:"from"`
		To       string   `json:"to"`
		Wordings []string `json:"wordings"`
	} `json:"promo_set_series"`
	// PromoDescriptions describe how any promo is printed or named ("cosmos
	// holo", PSA's "Pokemon Game"), explaining words only in a promo's title
	// and not where they name a copy (copyWords).
	PromoDescriptions []string `json:"promo_descriptions"`
	// NameSuffixes are the kinds of card that end a name ("ex", "gx"): right
	// after the card's name one is no box's name ("Tapu Koko GX Box").
	NameSuffixes []string `json:"name_suffixes"`
	// GraderWordsInNames are words of a card's kind that hold a grader's
	// name: the "Tag" of "Tag Team" is no TAG slab.
	GraderWordsInNames []string `json:"grader_words_in_names"`
	// KitHalfDeck is how a title names half a trainer kit ("Half Deck
	// Suicune"), and KitName the words before the halves' names in a kit's set.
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

// pokemonSeries is a series a promo set's cards are sold in (PromoSetSeries):
// the set as a title spells it, the collector numbers of its cards (numberKey)
// and the wordings naming the series, spelled by words.
type pokemonSeries struct {
	set      string
	numbers  []string
	wordings []string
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

// holdsSet reports whether the card's name holds its set's name and more
// ("Here Comes Team Rocket!" of Team Rocket, not "Detective Pikachu" of
// Detective Pikachu).
func (c *pokemonCard) holdsSet() bool {
	return c.name != c.set && hasPhrase(c.name, c.set)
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
	// houseOnly is what only the house reading reads; the marketplace's
	// copy holds none of it (withoutHouseReading).
	houseOnly
	// problems are the promo set series the catalog does not bear out, each
	// not read (CatalogProblems).
	problems []string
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
	// expansionNames are the names of the sets that are an expansion (no promo
	// set or reprint, a known base run; no Prize Pack), longest first.
	expansionNames []string
	// descriptions is PromoDescriptions spelled by words, longest first.
	descriptions []string
	// nameSuffixes is NameSuffixes spelled by words.
	nameSuffixes []string
	// setWordings is PromoSetWordings and the wordings of the PromoSetSeries
	// the catalog bears out (keepCatalogSeries) spelled by words, longest
	// first.
	setWordings map[string][]string
	// numbered are the names and phrases holding a digit ("base set 2",
	// "porygon2"), longest first: spelled in full, none is a collector number.
	numbered []string
	// series is the PromoSetSeries the catalog bears out spelled by words, and
	// seriesWordings their wordings, longest first: no stray number
	// (strayNumber), and a card outside the series one names is not the
	// title's (offSeries).
	series         []pokemonSeries
	seriesWordings []string
	// promoPrefixes are the letters promo numbers open with ("swsh"), sorted;
	// prefixOwner the promo set numbering most of its cards with each.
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
	// setNames are the sets' names as a title spells them, a stamped copy's
	// watermark among them (stampFamily).
	setNames map[string]bool
}

// houseOnly is what only the house reading of a title reads: the houses' own
// wordings, words and rules. The marketplace reads through a copy of the
// matcher whose houseOnly is the zero value (withoutHouseReading), so that a
// seller's title is never read by any of it; a field added here is cleared
// with the rest.
type houseOnly struct {
	// houseAliases are HouseAliases spelled by words, applied after aliases
	// to a title's body (readTitle) as a second reading beside the plain one
	// (Match). cardRenames are the From phrases of those that rewrite a card's
	// name (RenamesCard), not a set's wording, and eraAliases those held to an
	// era's years (Years).
	houseAliases []alias
	cardRenames  []string
	eraAliases   []eraAlias
	// houseEras are HouseEraSets spelled by words, and housed the copy of
	// the matcher the house reading reads through (Match): its eraSets hold
	// them too.
	houseEras []houseEra
	housed    *Pokemon
	// houseHarmless, houseRarities (keyed by matcher.RarityName),
	// houseTraits and houseRejects are HouseHarmlessWords, HouseRarityWords,
	// HouseTraitWords and pokemon_rejects.json's house_phrases spelled by
	// words, and houseCopySets HouseCopySets.
	houseHarmless []string
	houseRarities map[string][]string
	houseTraits   map[string][]string
	houseRejects  []string
	houseCopySets []string
	// stampType and stampWords are StampedCopies, and stampNegations deny a
	// stamp word right after them: read where readsStamps is set.
	stampType      string
	stampWords     []string
	stampNegations []string
	// houseSeries are the HouseSeriesNumbers the catalog bears out, and
	// houseBoxes HouseBoxWordings, read against the catalog; refusesRanges
	// refuses a "#" range of numbers ("#1-30") as several cards (listsARange),
	// and readsStamps reads a stamped copy a title names (stampedCopy,
	// stampNamed and final's check).
	houseSeries []houseSeries
	houseBoxes  []houseBox
	// houseBoxTitles are HousePromoBoxTitles' titles spelled by words, longest
	// first (readBoxTitles), and boxEventTypes HouseBoxEventTypes.
	houseBoxTitles []string
	boxEventTypes  []string
	refusesRanges  bool
	readsStamps    bool
	// finishVariants are the HouseFinishVariants some card carries, sorted,
	// finishWords their words spelled by words, longest first, and nameNumbers
	// counts the numbered products of each name and number, its letters and
	// padding dropped (nameNumberKey): all for soleFinishCopy, and nameNumbers
	// for soleNamedPromo too.
	finishVariants []string
	finishWords    map[string][]string
	nameNumbers    map[string]int
	// houseVariantWords are a variant promo type's words (variants) and
	// HouseVariantWords' spelled by words, longest first, for each type the
	// houses have words of their own for (variantWords).
	houseVariantWords map[string][]string
	// seriesFamilies are the promo set series read (series) by the wording
	// they open with, for soleFinishCopy and offSeries (seriesFamiliesOf).
	seriesFamilies []pokemonSeries
	// houseProblems are the house series and house words the catalog does
	// not bear out, each not read (CatalogProblems).
	houseProblems []string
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
		setNames:      map[string]bool{},
		houseOnly:     houseOnly{houseRarities: map[string][]string{}, houseTraits: map[string][]string{}},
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
	for _, rewrite := range aliasFile.HouseAliases {
		p.houseAliases = append(p.houseAliases, alias{From: words(rewrite.From), To: words(rewrite.To)})
		if rewrite.RenamesCard {
			p.cardRenames = append(p.cardRenames, words(rewrite.From))
		}
		if rewrite.Years == (aliasYears{}) {
			continue
		}
		if rewrite.Years.From <= 0 || rewrite.Years.From > rewrite.Years.To {
			return nil, fmt.Errorf("data/pokemon_aliases.json: house_aliases gives %q the years %d to %d, no span of "+
				"years", rewrite.From, rewrite.Years.From, rewrite.Years.To)
		}
		p.eraAliases = append(p.eraAliases, eraAlias{from: words(rewrite.From), years: rewrite.Years})
	}
	for _, era := range aliasFile.HouseEraSets {
		p.houseEras = append(p.houseEras, houseEra{Era: words(era.Era), Set: words(era.Set), From: era.From, To: era.To})
	}
	var rejects pokemonRejects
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
	p.houseRejects = phrases(rejects.HousePhrases)
	p.houseHarmless = phrases(vocabulary.HouseHarmlessWords)
	p.houseCopySets = phrases(vocabulary.HouseCopySets)
	for rarity, named := range vocabulary.HouseRarityWords {
		p.houseRarities[matcher.RarityName(rarity)] = phrases(named)
	}
	for promoType, named := range vocabulary.HouseTraitWords {
		p.houseTraits[promoType] = phrases(named)
	}
	for _, word := range rejects.NotCardNumbersAfter {
		p.notNumbered = append(p.notNumbered, words(word))
	}
	p.oddities = phrases(vocabulary.NotThePlainCard)
	p.stampType, p.stampWords = vocabulary.StampedCopies.PromoType, phrases(vocabulary.StampedCopies.Words)
	p.stampNegations = phrases(vocabulary.StampedCopies.Negations)
	for _, word := range p.stampWords {
		if !slices.Contains(p.oddities, word) {
			return nil, fmt.Errorf("data/pokemon_words.json: stamp word %q is not in not_the_plain_card", word)
		}
	}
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
		p.setWordings[words(set)] = phrases(wordings)
	}
	for _, listed := range vocabulary.PromoSetSeries {
		series, err := newPokemonSeries(listed.Set, listed.From, listed.To, listed.Wordings)
		if err != nil {
			return nil, err
		}
		p.series = append(p.series, series)
	}
	for set := range p.setWordings {
		p.setWordings[set] = longestFirst(p.setWordings[set])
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
		if setName != "" {
			p.setNames[setName] = true
		}
		p.addKit(setName, kitName, halfDeck)
		expansionCode := ""
		letters := reSetCodeLetters.FindStringSubmatch(set.Name)
		if letters != nil && set.Type != setTypePromo {
			expansionCode = letters[1]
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
	err = p.keepCatalogSeries(promoSets)
	if err != nil {
		return nil, err
	}
	p.finishVariants, p.finishWords, err = readFinishVariants(vocabulary.HouseFinishVariants, p.variants)
	if err != nil {
		return nil, err
	}
	p.houseVariantWords, err = readHouseVariantWords(vocabulary.HouseVariantWords, p.variants)
	if err != nil {
		return nil, err
	}
	p.houseProblems = p.checkHouseWords()
	var boxProblems []string
	p.houseBoxTitles, boxProblems, err = p.readBoxTitles(vocabulary.HousePromoBoxTitles, vocabulary.HouseBoxEventTypes)
	if err != nil {
		return nil, err
	}
	p.houseProblems = append(p.houseProblems, boxProblems...)
	p.boxEventTypes = vocabulary.HouseBoxEventTypes
	p.nameNumbers = p.countNameNumbers()
	p.seriesFamilies = seriesFamiliesOf(p.series)
	for _, entry := range vocabulary.HouseSeriesNumbers {
		series, problem, err := p.newHouseSeries(entry)
		if err != nil {
			return nil, err
		}
		if problem != "" {
			p.houseProblems = append(p.houseProblems, problem)
			continue
		}
		p.houseSeries = append(p.houseSeries, series)
	}
	p.refusesRanges, p.readsStamps = true, true
	p.houseBoxes, err = p.newHouseBoxes(vocabulary.HouseBoxWordings)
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
	p.housed, err = p.withHouseEras()
	if err != nil {
		return nil, err
	}
	return p, nil
}

// houseEra is a HouseEraSets entry: an era phrase a house writes alone for the
// era's first set ("Sun & Moon" for SM Base Set), as a title spells that set,
// and the first and last years From to To the era's expansions came out in,
// as released, not as the catalog dates a set of copies (eraTwins).
type houseEra struct {
	Era  string `json:"era"`
	Set  string `json:"set"`
	From int    `json:"from"`
	To   int    `json:"to"`
}

// withHouseEras answers the copy of the matcher the house reading reads
// through: its eraSets hold the house eras too. An era phrase the shared
// era_sets already map, a house era naming no set, and one giving no span of
// years are errors.
func (p *Pokemon) withHouseEras() (*Pokemon, error) {
	housed := *p
	housed.housed = nil
	housed.eraSets = maps.Clone(p.eraSets)
	for _, era := range p.houseEras {
		const file = "data/pokemon_aliases.json: house_era_sets"
		if shared, found := p.eraSets[era.Era]; found {
			return nil, fmt.Errorf("%s maps %q, which era_sets already maps to %q", file, era.Era, shared)
		}
		if !p.setNames[era.Set] {
			return nil, fmt.Errorf("%s maps %q to %q, which names no set", file, era.Era, era.Set)
		}
		if era.From <= 0 || era.From > era.To {
			return nil, fmt.Errorf("%s gives %q the years %d to %d, no span of years", file, era.Era, era.From, era.To)
		}
		housed.eraSets[era.Era] = era.Set
	}
	housed.eraSetNames = slices.Sorted(maps.Values(housed.eraSets))
	return &housed, nil
}

// houseEraOf answers the house era whose set a card is of ("" Set for none).
func (p *Pokemon) houseEraOf(candidate *pokemonCard) houseEra {
	for _, era := range p.houseEras {
		if era.Set == candidate.set {
			return era
		}
	}
	return houseEra{}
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

// newPokemonSeries reads a PromoSetSeries entry: its set and wordings spelled
// by words, and the numbers From to To, which must be plain numbers in order.
func newPokemonSeries(set, from, to string, wordings []string) (pokemonSeries, error) {
	first, errFrom := strconv.Atoi(numberKey(from))
	last, errTo := strconv.Atoi(numberKey(to))
	if errFrom != nil || errTo != nil || first > last || len(wordings) == 0 {
		return pokemonSeries{}, fmt.Errorf("data/pokemon_words.json: promo_set_series of %q from %q to %q "+
			"is no run of numbers with wordings", set, from, to)
	}
	series := pokemonSeries{set: words(set), wordings: phrases(wordings)}
	for number := first; number <= last; number++ {
		series.numbers = append(series.numbers, strconv.Itoa(number))
	}
	return series, nil
}

// keepCatalogSeries keeps the promo set series every number of which is a card
// of their set's, making their wordings the set's (setWordings,
// seriesWordings); a series naming no promo set is an error, and one the
// catalog does not bear out a problem (CatalogProblems), not read.
func (p *Pokemon) keepCatalogSeries(promoSets map[string]bool) error {
	var kept []pokemonSeries
	for _, series := range p.series {
		if !promoSets[series.set] {
			return fmt.Errorf("data/pokemon_words.json: promo_set_series names %q, which is no promo set", series.set)
		}
		missing := slices.IndexFunc(series.numbers, func(number string) bool {
			return !slices.ContainsFunc(p.byNumber[number], func(card *pokemonCard) bool { return card.set == series.set })
		})
		if missing >= 0 {
			p.problems = append(p.problems, fmt.Sprintf("data/pokemon_words.json: promo_set_series lists #%s, "+
				"which is no card of %q in the catalog: its wordings (%q) are not read", series.numbers[missing],
				series.set, series.wordings[0]))
			continue
		}
		kept = append(kept, series)
		p.setWordings[series.set] = longestFirst(slices.Concat(p.setWordings[series.set], series.wordings))
		p.seriesWordings = append(p.seriesWordings, series.wordings...)
	}
	p.series = kept
	p.seriesWordings = slices.Compact(longestFirst(p.seriesWordings))
	return nil
}

// CatalogProblems answers the rules of the data the catalog does not bear out
// card by card (a series run, a house word's rarity, promo type or copy set,
// a box title's product or event type), each switched off; none if all is well.
func (p *Pokemon) CatalogProblems() []string {
	return slices.Concat(p.problems, p.houseProblems)
}

// offSeries reports whether a title's body names a promo set series, or the
// family its wordings open with (seriesFamilies), the card is not of. Only the
// house reading asks it: the marketplace holds a card to its number.
func (p *Pokemon) offSeries(body string, card *pokemonCard) bool {
	for _, series := range slices.Concat(p.series, p.seriesFamilies) {
		named := slices.ContainsFunc(series.wordings, func(wording string) bool { return hasPhrase(body, wording) })
		if named && (card.set != series.set || !slices.Contains(series.numbers, card.number)) {
			return true
		}
	}
	return false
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

// addKit reads a trainer kit's set name, "<kit name words> <A> and <B>":
// each half is numbered from 1, so a title names a card by its half ("half
// deck suicune") and its name.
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
	number, rest, cut := strings.Cut(first, " ")
	if cut && strings.Trim(number, "0123456789") == "" {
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

// pokemonRejects is data/pokemon_rejects.json: the reject phrases every
// reading refuses, and HousePhrases, words for a product that is no card of
// the game ("flipz") that only the houses' titles are refused for: the
// marketplace's matcher holds none (withoutHouseReading).
type pokemonRejects struct {
	rejectsFile
	HousePhrases []string `json:"house_phrases"`
}

// pokemonAliases is data/pokemon_aliases.json: the edition aliases a title
// writes, then the houses' own, read in their titles only (Match): HouseAliases
// (renames_card ones held to the title's year by housedPromoYear; their digits
// only ordinals) and HouseEraSets, era phrases naming a first set (houseEra).
type pokemonAliases struct {
	EditionAliases []string     `json:"edition_aliases"`
	Aliases        []alias      `json:"aliases"`
	HouseAliases   []houseAlias `json:"house_aliases"`
	HouseEraSets   []houseEra   `json:"house_era_sets"`
}

// houseAlias is a HouseAliases entry: a house's wording From read as To,
// whether it rewrites a card's name rather than a set's wording, and the
// years an era wording is held to (Years, none for the zero value).
type houseAlias struct {
	From        string     `json:"from"`
	To          string     `json:"to"`
	RenamesCard bool       `json:"renames_card"`
	Years       aliasYears `json:"years"`
}

// aliasYears is the first and last years From to To the sets of an era came out
// in. A house alias naming an era ("hs") is read only on a card whose set came
// out within them (offEra).
type aliasYears struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// eraAlias is a house alias held to an era's years: its From spelled by words.
type eraAlias struct {
	from  string
	years aliasYears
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
// plainly and, unless that matched, widened (a label's opening word, a slash
// between names, a name outside its set's name: readBody, named), answering
// the widened verdict, except that a plain verdict open only on its printing,
// or open among cards where the widened one finds none, stands unless the
// widened one matches (eitherPass). A title a house alias rewrote is read
// again without them, and the two readings settled by eitherReading: a house's
// wording never turns a match the title makes without it into a refusal,
// though a match of its own beside it leaves the title ambiguous. A house
// era phrase (HouseEraSets) in the title counts as such a wording; the house
// reading reads through the copy holding them (housed).
func (p *Pokemon) Match(row Row) Verdict {
	rewrote, renamed := false, false
	housed := p
	if p.housed != nil {
		housed = p.housed
	}
	verdict := housed.matchReading(row, p.houseAliases, &rewrote, &renamed)
	if !rewrote {
		return verdict
	}
	return eitherReading(verdict, p.matchReading(row, nil, nil, nil))
}

// matchReading reads a row plainly and widened (eitherPass) with the house
// aliases given, setting rewrote and renamed, where not nil, as pokemonPass
// says.
func (p *Pokemon) matchReading(row Row, house []alias, rewrote, renamed *bool) Verdict {
	pass := func(widened bool) pokemonPass {
		return pokemonPass{Pokemon: p, widened: widened, house: house, rewrote: rewrote, renamed: renamed}
	}
	return eitherPass(run(pass(false), row), func() Verdict { return run(pass(true), row) })
}

// eitherReading settles a title read with the house aliases and without:
// the reading that matched, or the match both made of one product and
// printing; two matches of different products are Ambiguous with
// ReasonSeveralCards among both (TestPokemonNoMegaPromoCardIsA30thCelebrationCard
// guards the catalog against them), and of one product in two printings
// Ambiguous with ReasonPrinting. Where neither matched, the aliased reading
// answers, unless only the plain one is open among cards (openAmong): then
// the plain reading's candidates stand. Where both are open, the aliased one,
// which read the house's wording, answers.
func eitherReading(withAliases, plain Verdict) Verdict {
	switch {
	case plain.Status != Matched && withAliases.Status != Matched:
		if openAmong(plain) && !openAmong(withAliases) {
			return plain
		}
		return withAliases
	case plain.Status != Matched:
		return withAliases
	case withAliases.Status != Matched:
		return plain
	case withAliases.ProductID == plain.ProductID && withAliases.Printing == plain.Printing:
		return withAliases
	}
	reason := ReasonSeveralCards
	if withAliases.ProductID == plain.ProductID {
		reason = ReasonPrinting
	}
	candidates := candidatesOf(&withAliases, &plain)
	withAliases.ProductID, withAliases.Printing, withAliases.CardID = 0, "", ""
	return ambiguous(withAliases, reason, candidates)
}

// openAmong reports whether a verdict is Ambiguous among candidates it lists.
func openAmong(verdict Verdict) bool {
	return verdict.Status == Ambiguous && len(verdict.Candidates) > 0
}

// withoutHouseReading answers a copy of the matcher holding nothing only the
// house reading reads (houseOnly the zero value), sharing the catalog's index
// and every other word: the marketplace's (NewPokemonMarket), so that a
// seller's title is never read by a house's wording, word or rule.
func (p *Pokemon) withoutHouseReading() *Pokemon {
	plain := *p
	plain.houseOnly = houseOnly{}
	return &plain
}

// eitherPass answers a plain reading's verdict where it matched, else the
// widened one's (widen), except that a plain verdict open only on its printing,
// or open among cards where the widened one finds none, stands unless the
// widened one matches.
func eitherPass(verdict Verdict, widen func() Verdict) Verdict {
	if verdict.Status == Matched {
		return verdict
	}
	widened := widen()
	if widened.Status != Matched && verdict.Status == Ambiguous &&
		(verdict.Reason == ReasonPrinting || widened.Reason == ReasonNoCard) {
		return verdict
	}
	return widened
}

// pokemonPass reads a title the plain or the widened way, with the house
// aliases house (none for the plain reading). rewrote, where not nil, is set
// once one rewrote the body or it holds a house era phrase, so Match reads it
// plainly too; renamed only where one rewrote a card's name (housedPromoYear).
type pokemonPass struct {
	*Pokemon
	widened bool
	house   []alias
	rewrote *bool
	renamed *bool
}

// pokemonBody is what readTitle carries to resolve: the seamed body the
// finishes and leftover words are read from, the year the near-year rule
// reads (statedYear), the print run and the house series numbers screen
// cut out ("" and none for none), and the years of each era alias the house
// reading rewrote (eraAliases, offEra).
type pokemonBody struct {
	seamed   string
	year     int
	printRun string
	series   []seriesNumber
	eras     []aliasYears
}

// screen writes a house's shorter box wording as the box's name (boxesNamed),
// takes its series and serial numbers and serial copy words out
// (seriesNumbersOut, readsSerial, cutSerialNames) and parses the whole title.
func (p *Pokemon) screen(row Row) screening {
	// A house's shorter wording of a promo box reads as the box's name, and
	// its series numbers as their series' wordings (house words both).
	housed, series := p.seriesNumbersOut(p.boxesNamed(row.Title))
	numbered := p.grades.parse(joinGraderWords(housed, p.graderWords))
	printRun := ""
	title, serial := p.cutSerials(housed, p.readsSerial(numberKey(numbered.Number), &printRun))
	title, named := p.cutSerialNames(title)
	serial = serial || named
	whole := words(title)
	parsed := p.grades.parse(joinGraderWords(title, p.graderWords))
	return screening{title: title, serial: serial, whole: whole, screened: whole,
		language: reLanguage.FindString(row.Title), parsed: &parsed, extra: pokemonBody{printRun: printRun, series: series}}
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
// kept out of a single card's) or a house reject phrase (houseRejects), a
// lot, an oddity outside the name of a card the numbers name (marksACopy),
// and several cards listed, in that order.
func (p *Pokemon) refused(row Row, s screening) string {
	return p.refusedBut(row, s, nil)
}

// refused is Pokemon's refusal, except that, where the matcher reads stamps
// (readsStamps), a stamp word beside the set a stamped copy of the numbered
// card is stamped with (stampNamed) is left to the reading, and final refuses
// it unless the reading matched that copy.
func (p pokemonPass) refused(row Row, s screening) string {
	if !p.readsStamps {
		return p.refusedBut(row, s, nil)
	}
	return p.refusedBut(row, s, p.stampNamed)
}

// refusedBut refuses as refused does, but for an oddity phrase excused
// answers true for (nil for none).
func (p *Pokemon) refusedBut(row Row, s screening, excused func(whole, phrase string, numbers ...string) bool) string {
	if s.language != "" {
		return ReasonLanguage
	}
	parsed := *s.parsed
	unboxed := s.whole
	if singleCard(row, parsed) {
		unboxed = withoutEach(unboxed, p.boxes)
	}
	if p.rejected(unboxed) || p.houseRejected(unboxed) || p.inLot(row.Title) {
		return ReasonNonSetProduct
	}
	numbers := []string{parsed.Number, readNumber(row.Number)}
	for _, phrase := range p.oddities {
		if !p.marksACopy(s.whole, phrase, numbers...) {
			continue
		}
		if excused == nil || !excused(s.whole, phrase, numbers...) {
			return ReasonVariant
		}
	}
	// A house series number (seriesNumbersOut) is the series', not a card's.
	if listed, _ := p.seriesNumbersOut(row.Title); p.listsCards(listed) || p.listsARange(row.Title) {
		return ReasonNonSetProduct
	}
	return ""
}

// listsARange reports whether a house's title writes a range of two plain
// numbers, the second greater and ending it (reNumberRange, endsARange):
// "#1-30" lists thirty cards. The marketplace's matcher reads none.
func (p *Pokemon) listsARange(title string) bool {
	if !p.refusesRanges {
		return false
	}
	for _, at := range reNumberRange.FindAllStringSubmatchIndex(title, -1) {
		first, errFirst := strconv.Atoi(title[at[2]:at[3]])
		last, errLast := strconv.Atoi(title[at[4]:at[5]])
		if errFirst == nil && errLast == nil && last > first && endsARange(title[at[1]:]) {
			return true
		}
	}
	return false
}

// endsARange reports whether the text after a range's second number lets the
// range end there: no letter ("1st", "25th"), decimal or total follows the
// number, nor the word "of" ("1 of 1").
func endsARange(rest string) bool {
	next, _ := utf8.DecodeRuneInString(rest)
	switch {
	case rest == "":
		return true
	case unicode.IsLetter(next) || next == '/' || (next == '.' && len(rest) > 1 && unicode.IsDigit(rune(rest[1]))):
		return false
	}
	following := strings.Fields(rest)
	return len(following) == 0 || !strings.EqualFold(strings.Trim(following[0], `.,;:!?()[]"'`), "of")
}

// readTitle spells the body and the words after the grade the plain and the
// seamed way, the pass's house aliases applied, and reads the year the house
// states or the title opens with; the house's number and year only choose the
// cards the gates look at.
func (p pokemonPass) readTitle(reading *titleReading) {
	parsed := reading.parsed
	tail := p.grades.tailWords(parsed.Tail, parsed.Score, reading.slab.Grade)
	body, seamed := p.readBody(parsed.Body, tail, p.widened)
	var eras []aliasYears
	if housed := aliased(body, p.house); housed != body {
		renames := func(phrase string) bool { return hasPhrase(body, phrase) }
		if p.renamed != nil && slices.ContainsFunc(p.cardRenames, renames) {
			*p.renamed = true
		}
		for _, era := range p.eraAliases {
			if hasPhrase(body, era.from) {
				eras = append(eras, era.years)
			}
		}
		body, seamed = housed, aliased(seamed, p.house)
		if p.rewrote != nil {
			*p.rewrote = true
		}
	}
	if p.rewrote != nil && slices.ContainsFunc(p.houseEras, func(era houseEra) bool { return hasPhrase(body, era.Era) }) {
		*p.rewrote = true
	}
	reading.body = body
	screened := pokemonBodyOf(reading)
	reading.extra = pokemonBody{seamed: seamed, year: statedYear(reading.row.Year, parsed.Year),
		printRun: screened.printRun, series: screened.series, eras: eras}
	reading.titled, reading.stated = parsed.Number, readNumber(reading.row.Number)
}

// final answers a title carrying a print run (PrintRuns) as a serial copy
// unless it matched the product that run is printed on.
func (p pokemonPass) final(verdict Verdict, reading *titleReading) Verdict {
	// A stamp word the oddity gate let through (stampNamed) stays refused
	// unless the reading matched the title's own stamped copy (titlesStamp),
	// or left it undecided among copies that hold it.
	numbers := []string{reading.parsed.Number, readNumber(reading.row.Number)}
	saysStamp := slices.ContainsFunc(p.stampWords, func(phrase string) bool {
		return p.marksACopy(reading.whole, phrase, numbers...)
	})
	own := func(product int64) bool { return p.titlesStamp(product, reading.whole, numbers...) }
	kept := (verdict.Status == Matched && own(verdict.ProductID)) ||
		(verdict.Status == Ambiguous && verdict.Reason == ReasonVariant && slices.ContainsFunc(verdict.Candidates, own))
	if p.readsStamps && saysStamp && !kept {
		return p.titleDefaults.final(Verdict{Status: Rejected, Reason: ReasonVariant}, reading)
	}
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
	verdict := p.resolve(reading.slab, number, reading.body, body.seamed, body.year, p.widened)
	verdict = p.offHouseSeries(verdict, number, body.series)
	verdict = p.offEra(verdict, number, body.eras)
	if p.renamed == nil || !*p.renamed || verdict.Status != Matched {
		return verdict
	}
	return p.housedPromoYear(verdict, number, reading.body, body.year)
}

// offEra leaves a match an era alias made ("hs" read as "hgss") ambiguous
// among its card (ReasonUnexplained) where the card's set came out outside
// the era's years: the wording then names no era of the card, and is a word
// left over, as it is in the plain reading.
func (p *Pokemon) offEra(verdict Verdict, number string, eras []aliasYears) Verdict {
	if verdict.Status != Matched || len(eras) == 0 {
		return verdict
	}
	year := 0
	for _, key := range slices.Concat([]string{numberKey(number)}, p.prefixedKeys(number)) {
		for _, candidate := range p.byNumber[key] {
			if candidate.product == verdict.ProductID {
				year = candidate.setYear
			}
		}
	}
	for _, era := range eras {
		if year < era.From || year > era.To {
			product := verdict.ProductID
			verdict.ProductID, verdict.Printing, verdict.CardID = 0, "", ""
			return ambiguous(verdict, ReasonUnexplained, []int64{product})
		}
	}
	return verdict
}

// housedPromoYear refuses (ReasonYear) a match a house alias renaming the card
// (cardRenames) made of a promo whose set the title does not spell
// (promoSetOf) where the set came out more than maxYearsApart from the title's
// year: "Black Star Promo Birthday Pikachu" of 2021 is no WotC promo of 1999.
// A promo set runs for years, so a set's wording alone is not held to it.
func (p *Pokemon) housedPromoYear(verdict Verdict, number, body string, year int) Verdict {
	if year == 0 {
		return verdict
	}
	for _, key := range slices.Concat([]string{numberKey(number)}, p.prefixedKeys(number)) {
		for _, candidate := range p.byNumber[key] {
			if candidate.product != verdict.ProductID || !candidate.promoSet || hasPhrase(body, candidate.set) {
				continue
			}
			if candidate.setYear != 0 && (candidate.setYear-year > maxYearsApart || year-candidate.setYear > maxYearsApart) {
				verdict.ProductID, verdict.Printing, verdict.CardID = 0, "", ""
				return ambiguous(verdict, ReasonYear, []int64{candidate.product})
			}
		}
	}
	return verdict
}

// prefixedKeys answers the index keys of a number with no letters read with
// each promo set's ("swsh92" of "92"), as namedWithoutPrefix reads it.
func (p *Pokemon) prefixedKeys(number string) []string {
	key := numberKey(number)
	if key == "" || reNumberPrefix.MatchString(key) {
		return nil
	}
	var out []string
	for _, prefix := range p.promoPrefixes {
		out = append(out, prefix+key)
	}
	return out
}

// listsCards reports whether a title marks two different numbers with "#"
// ("#261 / #262"), a lot; "#RC7/RC25" is one number, and one after a word in
// NotCardNumbersAfter none.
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

// marksACopy reports whether an oddity phrase stands outside the name of a
// card the numbers name ("Faded Town #73" is the card; "League Staff" on a
// Pikachu marks a staff copy).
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

// readBody spells body and tail without the "#number", a kit's half read as the
// kit and aliases applied (widened, also "/" as "&" and LabelOpenings), plain for
// the name gates and seamed for finishes, a seam stopping a finish ("Holo + Reverse").
// The house aliases are readTitle's to apply.
func (p *Pokemon) readBody(raw, tail string, widened bool) (plain, seamed string) {
	return p.readPieces(append(reNumber.Split(raw, -1), tail), widened)
}

// readPieces spells the parts of a title kept apart (by a "#number", the grade)
// as readBody does, each part's "+" a seam too.
func (p *Pokemon) readPieces(parts []string, widened bool) (plain, seamed string) {
	var pieces []string
	for _, part := range parts {
		for _, piece := range strings.Split(part, "+") {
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
	set, labelled := p.openings[opening]
	if labelled && widened {
		body = strings.TrimSpace(set + " " + rest)
	}
	for _, halfDeck := range p.halfDeckNames {
		if hasPhrase(body, halfDeck) {
			body = replacePhrase(body, halfDeck, p.halfDecks[halfDeck])
		}
	}
	return aliased(body, p.aliases)
}

// resolve finds the card and printing a number and body name through the
// name, set, year, variant, printing (from seamed) and leftover-words gates;
// a match outside a series the body names (offSeries) is a number mismatch.
func (p *Pokemon) resolve(verdict Verdict, number, body, seamed string, year int, widened bool) Verdict {
	named := p.named(number, body, widened)
	unprefixed := p.namedWithoutPrefix(number, body, widened)
	if len(named) == 0 && len(unprefixed) == 0 {
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	inSet := p.inNamedSet(named, body)
	if len(inSet) == 0 {
		inSet = p.inNamedSet(unprefixed, body)
	}
	if twins := p.eraTwins(slices.Concat(named, unprefixed), inSet, body); len(twins) > 0 {
		return ambiguous(verdict, ReasonSeveralCards, productsOf(slices.Concat(inSet, twins)))
	}
	if len(inSet) == 0 {
		inSet = p.promoSetOf(named, number, body, seamed, year)
		// Promo sets the title names only by the number are never told apart
		// by a printing: two sets left are two cards.
		if len(setsOf(inSet)) > 1 {
			return ambiguous(verdict, ReasonSeveralCards, productsOf(inSet))
		}
	}
	// A house rarity word ("FUR", read on the one card of its name and number
	// in its set, soleInSet) leans on this refusal coming before the
	// leftover-word check (choose): TestPokemonHouseRarityWordsNeedTheSetGate.
	if len(inSet) == 0 {
		return answer(verdict, Rejected, ReasonNoSetOverlap)
	}
	chosen := p.choose(verdict, inSet, body, seamed, year, p.readsStamps)
	// A series the card is not of is a second number the title gives it.
	if chosen.Status == Matched && slices.ContainsFunc(inSet, func(card *pokemonCard) bool {
		return card.product == chosen.ProductID && p.offSeries(body, card)
	}) {
		return ambiguous(verdict, ReasonNumberMismatch, []int64{chosen.ProductID})
	}
	return chosen
}

// chooseAmong finds the card and printing among the cards of the sets a title
// names through the year, variant, printing (from seamed) and leftover-words
// gates.
func (p *Pokemon) chooseAmong(verdict Verdict, inSet []*pokemonCard, body, seamed string, year int) Verdict {
	return p.choose(verdict, inSet, body, seamed, year, false)
}

// choose is chooseAmong, reading a stamped copy the title names (stampedCopy)
// where stamps is set: resolve sets it where the matcher reads stamps
// (readsStamps), as only the house reading's does; chooseAmong never.
func (p *Pokemon) choose(verdict Verdict, inSet []*pokemonCard, body, seamed string, year int, stamps bool) Verdict {
	verdict.Method, verdict.Score = methodNumberNameSet, 1
	ofYear := nearYear(inSet, year)
	if len(ofYear) == 0 {
		return ambiguous(verdict, ReasonYear, productsOf(inSet))
	}
	var stamped *pokemonCard
	if stamps {
		var undecided []int64
		stamped, undecided = p.stampedCopy(ofYear, body)
		if len(undecided) > 0 {
			return ambiguous(verdict, ReasonVariant, undecided)
		}
	}
	var cards []*pokemonCard
	if stamped == nil {
		cards = p.namedVariant(p.titledCopies(ofYear, body, year), body)
	} else {
		// The stamp, its set, the plain card's set and the words calling it a
		// promo are the copy's.
		cards = []*pokemonCard{stamped}
		cut := slices.Concat([]string{ofYear[0].set, p.stampFamily(stamped)}, p.stampWords, promoWords)
		body, seamed = withoutEach(body, cut), withoutEach(seamed, cut)
	}
	finishes := parseFinishes(seamed)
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

	return settle(p.backend, verdict, chosen.card.product, chosen.finish.TCGplayer,
		chosen.card.card.FoilUUIDs[chosen.finish.Slug])
}

// named answers the cards of the number whose name the title spells, the
// longer first ("Dark Charizard"); only widened is a name read inside its own
// set's name (a kit's halves), so "Detective Pikachu #10" stays plain.
func (p *Pokemon) named(number, body string, widened bool) []*pokemonCard {
	key := numberKey(number)
	var named []*pokemonCard
	for _, candidate := range p.byNumber[key] {
		read := body
		if widened && !candidate.holdsSet() {
			read = without(body, candidate.set)
		}
		if spellsName(read, candidate.name) {
			named = append(named, candidate)
		}
	}
	// A number without the letter is the unlettered card where its set holds
	// one of the name: "#SM104" is Solgaleo GX SM104, never SM104a.
	all := slices.Clone(named)
	named = slices.DeleteFunc(named, func(candidate *pokemonCard) bool {
		return numberKey(candidate.card.Number) != key && slices.ContainsFunc(all, func(other *pokemonCard) bool {
			return other.set == candidate.set && other.name == candidate.name && numberKey(other.card.Number) == key
		})
	})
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

// inNamedSet keeps the cards whose set the title spells or names by era
// (eraSets); a set inside another's name, a card a Classic Collection
// reprints, and an era-named set beside another lose to the other.
func (p *Pokemon) inNamedSet(named []*pokemonCard, body string) []*pokemonCard {
	var spelled []*pokemonCard
	for _, candidate := range named {
		// A set named only inside the card's name is not named.
		read := body
		if candidate.holdsSet() {
			read = without(body, candidate.name)
		}
		if hasPhrase(read, candidate.set) || p.namedByEra(read, candidate) {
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

// namedWithoutPrefix answers the promo cards numbered as the title's digits
// with a promo set's letters ("#092" of SWSH092); their set must still be
// spelled (inNamedSet).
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

// promoSetOf keeps the promo cards a title spelling no set names by number: a prefix's owner alone holding the card
// (with a promo word unless every card is the owner's, "HGSS02"), a lettered number's one set, the era's set
// (eraPromos), else BlackStarPromoSets begun by the year, with no era phrase they bar; several, no guess.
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

// eraPromos keeps the promos of an EraPromoSets set whose era the seamed body
// names outside the card's name, begun by the title's year, where unboxedWords
// leaves no word ("Paldean Fates Elite Trainer Box Mimikyu #075").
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

// unboxedWords answers a promo title's words that are no box, promo word,
// finish read, era or harmless word, nor an era expansion's name right before
// a box ("Paldean Fates Elite Trainer Box"); a name with no box stays.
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

// packagingOut takes a promo's package out: its packaging words and the name
// right before them or a variant phrase ("Battle Heart Tin", "Obsidian Flames
// Center ETB"), names and boxes as given, no refused phrase; a bare name stays.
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

// namedByEra reports whether a title's body names a card's set by the era it
// opens ("HeartGold & SoulSilver" for HeartGold SoulSilver). A house era
// (HouseEraSets) names it only where the body, the card's name and the era out,
// names no other set (namesOtherSet).
func (p *Pokemon) namedByEra(body string, candidate *pokemonCard) bool {
	for era, first := range p.eraSets {
		if first != candidate.set || !hasPhrase(body, era) {
			continue
		}
		if p.houseEraOf(candidate).Set == "" {
			return true
		}
		return !p.namesOtherSet(without(without(body, candidate.name), era), candidate.set)
	}
	return false
}

// namesOtherSet reports whether a text spells the name of a set other than the
// one given ("Sun & Moon Burning Shadows"), an era (EraPhrases), a word calling
// the card a promo or a promo box: each names a set the era's first is not.
func (p *Pokemon) namesOtherSet(text, set string) bool {
	for name := range p.setNames {
		if name != set && hasPhrase(text, name) {
			return true
		}
	}
	return slices.ContainsFunc(slices.Concat(p.eras, promoWords, p.boxes), func(phrase string) bool {
		return hasPhrase(text, phrase)
	})
}

// eraTwins answers, for cards a house era alone names (namedByEra), the cards
// of the same name and number in another expansion of the era, out within its
// years (copyYear): any may be the title's. A copy in no expansion is no twin.
func (p *Pokemon) eraTwins(named, inSet []*pokemonCard, body string) []*pokemonCard {
	var twins []*pokemonCard
	for _, candidate := range inSet {
		era := p.houseEraOf(candidate)
		if era.Set == "" || hasPhrase(body, candidate.set) {
			continue
		}
		for _, other := range named {
			dated := copyYear(other, candidate)
			ofEra := dated >= era.From && dated <= era.To && slices.Contains(p.expansionNames, other.set)
			if other.set != candidate.set && other.name == candidate.name && ofEra && !copyOf(other, candidate) &&
				!other.card.IsOversized && !slices.Contains(twins, other) {
				twins = append(twins, other)
			}
		}
	}
	return twins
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

// namedVariant keeps the variant (a ball pattern, a metal card) the title
// names, else the plain cards; a variant with no words, or one only hinted
// at ("Cosmos"), stays in, so nothing is guessed.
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

// titledCopies answers the reprints filed elsewhere carrying a variant the
// title spells near its year ("Temporal Forces Pokemon Day Collection Pikachu
// #051"), the cards as given where one carries it or no copy is named.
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

// stampFamily answers the set a stamped copy (StampedCopies) is stamped with,
// as a title spells it: its watermark, where that is a set's name and the
// stamp its one promo type. A jumbo copy, a Battle Academy deck's mark
// ("eevee") and every other card answer "".
func (p *Pokemon) stampFamily(candidate *pokemonCard) string {
	if candidate.card.IsOversized || !slices.Equal(candidate.card.PromoTypes, []string{p.stampType}) {
		return ""
	}
	family := words(candidate.card.Watermark)
	if !p.setNames[family] {
		return ""
	}
	return family
}

// stampedCopy reads the stamped copies (stampFamily) of the one plain card
// left whose stamp family the title names outside its name. An undenied stamp
// word (saysStamp) picks the card's one copy sold apart, else is undecided, as
// a set card called a promo and a promo with no stamp are; else nil, nil.
func (p *Pokemon) stampedCopy(cards []*pokemonCard, body string) (*pokemonCard, []int64) {
	if len(productsOf(cards)) != 1 || len(cards[0].card.PromoTypes) > 0 {
		return nil, nil
	}
	plain := cards[0]
	rest := without(body, plain.name)
	var stamped, others []*pokemonCard
	for _, other := range p.byNumber[plain.number] {
		if !copyOf(other, plain) || slices.ContainsFunc(slices.Concat(stamped, others), func(seen *pokemonCard) bool {
			return seen.product == other.product
		}) {
			continue
		}
		hinted := slices.ContainsFunc(other.card.PromoTypes, func(promoType string) bool {
			return p.hintsVariant(body, promoType)
		})
		if hinted || p.spellsVariantOf(other, body) {
			return nil, nil
		}
		family := p.stampFamily(other)
		if family != "" && hasPhrase(rest, family) {
			stamped = append(stamped, other)
		} else {
			others = append(others, other)
		}
	}
	if len(stamped) == 0 {
		return nil, nil
	}
	stamp := p.saysStamp(rest)
	promo := !plain.promoSet && slices.ContainsFunc(promoWords, func(phrase string) bool { return hasPhrase(rest, phrase) })
	switch {
	case stamp && len(stamped) == 1 && len(others) == 0:
		return stamped[0], nil
	case stamp || promo:
		return nil, productsOf(slices.Concat([]*pokemonCard{plain}, stamped, others))
	case plain.promoSet:
		return nil, productsOf(slices.Concat([]*pokemonCard{plain}, stamped))
	}
	return nil, nil
}

// stampNamed reports whether a stamp word (StampedCopies) stands beside the
// set a stamped copy of a card the numbers name is stamped with: the reading
// decides whether the title is that copy (stampedCopy).
func (p *Pokemon) stampNamed(whole, phrase string, numbers ...string) bool {
	if !slices.Contains(p.stampWords, phrase) || !p.saysStamp(whole) {
		return false
	}
	return p.titlesStamp(0, whole, numbers...)
}

// saysStamp reports whether a text says a stamp word (StampedCopies) with no
// negation right before it ("No Stamp", "Non-Stamped").
func (p *Pokemon) saysStamp(text string) bool {
	padded := " " + unseamed(text) + " "
	for _, phrase := range p.stampWords {
		for at := strings.Index(padded, " "+phrase+" "); at >= 0; {
			before := strings.Fields(padded[:at])
			denied := len(before) > 0 && slices.Contains(p.stampNegations, before[len(before)-1])
			if !denied {
				return true
			}
			next := strings.Index(padded[at+1:], " "+phrase+" ")
			if next < 0 {
				break
			}
			at += 1 + next
		}
	}
	return false
}

// titlesStamp reports whether a stamped copy (stampFamily) of a plain card is
// the title's own: numbered by one of the numbers, its name spelled, and its
// stamp family named outside that name. Product 0 asks for any such copy,
// another product for that one.
func (p *Pokemon) titlesStamp(product int64, whole string, numbers ...string) bool {
	for _, number := range numbers {
		if number == "" {
			continue
		}
		for _, candidate := range p.byNumber[numberKey(number)] {
			if product != 0 && candidate.product != product {
				continue
			}
			family := p.stampFamily(candidate)
			if family == "" || !spellsName(whole, candidate.name) || !hasPhrase(without(whole, candidate.name), family) {
				continue
			}
			copies := slices.ContainsFunc(p.byNumber[candidate.number], func(other *pokemonCard) bool {
				return len(other.card.PromoTypes) == 0 && copyOf(other, candidate)
			})
			if copies {
				return true
			}
		}
	}
	return false
}

// spellsVariantOf reports whether a title's body names one of a card's
// variant promo types by its words.
func (p *Pokemon) spellsVariantOf(candidate *pokemonCard, body string) bool {
	return slices.ContainsFunc(candidate.card.PromoTypes, func(promoType string) bool {
		return p.spellsVariant(body, promoType)
	})
}

// variantWords answers the words a title names a variant promo type by: its
// variants, and in the house reading the houses' own too (houseVariantWords).
func (p *Pokemon) variantWords(promoType string) []string {
	if named, ok := p.houseVariantWords[promoType]; ok {
		return named
	}
	return p.variants[promoType]
}

// readHouseVariantWords answers, for each promo type HouseVariantWords names,
// its words (variants) and the houses', spelled by words, longest first; a
// type the data names no words for is an error.
func readHouseVariantWords(listed, variants map[string][]string) (map[string][]string, error) {
	named := map[string][]string{}
	for _, promoType := range slices.Sorted(maps.Keys(listed)) {
		if len(variants[promoType]) == 0 {
			return nil, fmt.Errorf("data/pokemon_words.json: house_variant_words names %q, which is no variant "+
				"with words", promoType)
		}
		named[promoType] = slices.Compact(longestFirst(slices.Concat(variants[promoType], phrases(listed[promoType]))))
	}
	return named, nil
}

// spellsVariant reports whether a title's body names a variant promo type
// by its words.
func (p *Pokemon) spellsVariant(body, promoType string) bool {
	return slices.ContainsFunc(p.variantWords(promoType), func(phrase string) bool { return hasPhrase(body, phrase) })
}

// hintsVariant reports whether a title's body hints at a variant promo type
// (VariantHints) without naming it.
func (p *Pokemon) hintsVariant(body, promoType string) bool {
	hinted := slices.ContainsFunc(p.hints[promoType], func(phrase string) bool { return hasPhrase(body, phrase) })
	return hinted && !p.spellsVariant(body, promoType)
}

// unnamedVariant reports whether a card carries a promo type with words the
// title lacks: even a sole one (Winner Rocket's Mewtwo) is no match, as the
// houses write such a variant when they mean it. The house reading excepts a
// finish the houses leave unnamed where soleFinishCopy reads the card as the
// title's.
func (p *Pokemon) unnamedVariant(candidate *pokemonCard, body string) bool {
	unnamed := slices.ContainsFunc(candidate.card.PromoTypes, func(promoType string) bool {
		return len(p.variantWords(promoType)) > 0 && !p.spellsVariant(body, promoType)
	})
	return unnamed && !p.soleFinishCopy(candidate, body)
}

// finishChoseCopy reports whether the printing alone chose a variant copy over
// a product lacking its unnamed promo types: Eevee #11's Normal JR East copy is
// not taken for want of "Holo", though "Holo Eevee #11" takes the plain card.
func (p *Pokemon) finishChoseCopy(cards []*pokemonCard, chosen *pokemonCard, body string) bool {
	named := func(promoType string) bool {
		words := slices.Concat(p.variantWords(promoType), p.traits[promoType])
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

// copyYear answers a copy's year: the card's own release date, else its set's
// year unless before the original's (a placeholder, as Miscellaneous Cards &
// Products' 1999), else 0.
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

// reprints answers the cards of other sets of the same name, number and
// printed total, which both must print, so a promo has none.
func (p *Pokemon) reprints(candidate *pokemonCard) []*pokemonCard {
	total := strings.TrimLeft(candidate.card.SetTotal, "0")
	if total == "" {
		return nil
	}
	var out []*pokemonCard
	for _, other := range p.byNumber[candidate.number] {
		if other.set != candidate.set && other.name == candidate.name &&
			strings.TrimLeft(other.card.SetTotal, "0") == total {
			out = append(out, other)
		}
	}
	return out
}

// originals answers what a Classic Collection reprint prints again: reprints,
// and a same-named card of a non-promo set with no total (Garchomp C LV.X),
// safe as it decides only for a title naming the Classic Collection.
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

// exUndecided reports whether the cards left are EX-era ex cards sold Normal
// and Holofoil, in one product or two ("Ho-Oh ex" of POP Series 3), and the
// title names no finish.
func (p *Pokemon) exUndecided(cards []*pokemonCard, finishWords []string) bool {
	said := func(finish string) bool { return slices.Contains(finishWords, finish) }
	if len(cards) == 0 || said(finishHolo) || said(finishReverseHolo) || said(finishNonHolo) {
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

// options lists the printings the finish words leave, strict both ways on
// 1st Edition, "Reverse Holo" (but for a pattern), "Holo" (foil, no reverse)
// and "Non-Holo"; silence on the finish keeps every printing.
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

	// A title that names no edition is the Unlimited printing where the
	// product also sells a 1st Edition one: only "1st Edition" names that.
	firstEdition := wants(finishFirstEdition)
	only(func(o option) bool { return (o.finish.Run == matcher.Run1stEdition) == firstEdition })

	if wants(finishNonHolo) {
		if wants(finishHolo) || wants(finishReverseHolo) {
			return nil
		}
		only(func(o option) bool { return !o.finish.Foil })
		return all
	}
	reverse := func(o option) bool { return o.finish.Treatment == slugReverseHolofoil }
	if wants(finishReverseHolo) {
		only(func(o option) bool { return reverse(o) || p.isPattern(o.card) })
		prefer(reverse)
		return all
	}
	if wants(finishHolo) {
		prefer(func(o option) bool { return !reverse(o) })
		only(func(o option) bool { return o.finish.Foil })
	}
	return all
}

// unexplained answers the seamed body's words the card, its (or its original's)
// set, variant, finishes, era, harmless words, the house words it may carry
// (houseWordsOf, houseHarmless) and promo words leave: any word left is how a
// stamped, league or store copy differs, so it is never matched.
func (p *Pokemon) unexplained(body, seamed string, card *pokemonCard) []string {
	// The house words a card may carry (houseWordsOf) go first: "Pikachu
	// Rare" holds the name of a Pikachu Rare, "Collector's Window Tin"
	// packaging, "Futuristic Rare" a harmless word.
	rest := withoutEach(seamed, p.houseWordsOf(card))
	// A name holding its set's name goes first: "Here Comes Team Rocket!" of
	// Team Rocket.
	nameFirst := card.holdsSet()
	if !nameFirst {
		rest = without(rest, card.set)
	}
	pokemon, star := goldStarOf(card.name)
	if star && !hasPhrase(rest, card.name) {
		rest = without(without(rest, goldStar), pokemon)
	} else {
		rest = without(rest, card.name)
	}
	if nameFirst {
		rest = without(rest, card.set)
	}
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
		for _, phrase := range slices.Concat(p.variantWords(promoType), p.traits[promoType]) {
			rest = without(rest, phrase)
		}
	}
	if p.soleFinishCopy(card, body) {
		// The houses' own words for the finish ("Cosmos") of a card
		// soleFinishCopy reads as the title's, and of no other.
		for _, promoType := range p.finishVariants {
			if slices.Contains(card.card.PromoTypes, promoType) {
				rest = withoutEach(rest, p.finishWords[promoType])
			}
		}
	}
	// The printing's finish words and a shadowless set's "Shadowless" (also
	// apart from "Base Set") are explained; harmless descriptions go before the
	// eras, as "mega attack rare" holds the era "mega".
	finishes := parseFinishes(seamed)
	shadowless := hasPhrase(card.set, finishShadowless)
	if shadowless && slices.Contains(finishes, finishShadowless) {
		base := slices.DeleteFunc(strings.Fields(card.set), func(word string) bool { return word == finishShadowless })
		rest = without(rest, strings.Join(base, " "))
	}
	rest = withoutFinishes(rest, finishes, shadowless)
	rest = withoutEach(rest, slices.Concat(p.harmless, p.houseHarmless, p.eras))
	return slices.DeleteFunc(strings.Fields(rest), func(word string) bool { return word == gap || word == seam })
}

// promoWordsOut takes from rest what describes a promo: its name again, set
// wordings, an expansion's name on a lone prefixed promo, PromoDescriptions and
// its package; never a phrase naming a copy sold apart (copyWords).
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
	lists := [][]string{{card.name}, longestFirst(traits),
		slices.DeleteFunc(slices.Clone(p.setWordings[card.set]), refused)}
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
		own = append(own, p.variantWords(promoType)...)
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

// copyWords answers what a title names a copy sold apart (copyOf) by: its
// sets other than the card's, and the words, hints and traits of the promo
// types it carries and the card does not.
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
				words = append(words, slices.Concat(p.variantWords(promoType), p.hints[promoType], p.traits[promoType])...)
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

// copyOf reports whether a card is another product of the same card: same
// name, number with its letters (#54a is no #54) and printed total, so none of
// a promo; an oversized card is no copy.
func copyOf(other, card *pokemonCard) bool {
	sameTotal := strings.TrimLeft(other.card.SetTotal, "0") == strings.TrimLeft(card.card.SetTotal, "0")
	sameDigits := numberKey(other.card.Number) == numberKey(card.card.Number)
	return other.product != card.product && other.name == card.name && sameDigits && sameTotal &&
		!other.card.IsOversized
}

// houseRejected reports whether a text holds a house reject phrase.
func (p *Pokemon) houseRejected(text string) bool {
	return slices.ContainsFunc(p.houseRejects, func(phrase string) bool { return hasPhrase(text, phrase) })
}

// loneProduct reports whether the catalog sells a card as one product: no
// other product of its name and number in any set, an oversized one
// included, none of its name in a set of copies (houseCopySets) and no
// stamped copy of its name (a card of the promo type stampType) in any set.
// A box, tin or pack a title names beside a card (houseTraits) may be
// explained only there: a premium box's or a tin's card is so often a
// stamped, jumbo or other copy that any such copy of the name leaves the word
// standing.
func (p *Pokemon) loneProduct(card *pokemonCard) bool {
	for _, cards := range p.byNumber {
		for _, other := range cards {
			if other.product == card.product || other.name != card.name {
				continue
			}
			if other.number == card.number || slices.Contains(other.card.PromoTypes, p.stampType) ||
				slices.ContainsFunc(p.houseCopySets, func(set string) bool { return hasPhrase(other.set, set) }) {
				return false
			}
		}
	}
	return true
}

// soleInSet reports whether a card is the one product of its name and number
// in its set.
func (p *Pokemon) soleInSet(card *pokemonCard) bool {
	return !slices.ContainsFunc(p.byNumber[card.number], func(other *pokemonCard) bool {
		return other.product != card.product && other.name == card.name && other.set == card.set
	})
}

// houseWordsOf answers the house words a card's title may carry (house
// reading only): its rarity's (houseRarities) where it is the one product
// of its name and number in its set, then its promo types' (houseTraits)
// where it is a lone product, and the box titles (houseBoxTitles) where
// soleNamedPromo reads it; longest first.
func (p *Pokemon) houseWordsOf(card *pokemonCard) []string {
	var out []string
	if p.soleNamedPromo(card) {
		out = append(out, p.houseBoxTitles...)
	}
	if named := p.houseRarities[matcher.RarityName(card.card.Rarity)]; len(named) > 0 && p.soleInSet(card) {
		out = append(out, named...)
	}
	var traits []string
	for _, promoType := range card.card.PromoTypes {
		traits = append(traits, p.houseTraits[promoType]...)
	}
	if len(traits) > 0 && p.loneProduct(card) {
		out = append(out, traits...)
	}
	return longestFirst(out)
}

// checkHouseWords switches off the house words the catalog no longer bears
// out, and answers a problem (CatalogProblems) for each: the words of a house
// rarity or promo type no card is of explain nothing, and where a house copy
// set names no set of the catalog no trait word explains anything, as
// loneProduct can no longer be trusted. It is the constructor's, before the
// matcher is shared.
func (p *Pokemon) checkHouseWords() []string {
	rarities, promoTypes, sets := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, cards := range p.byNumber {
		for _, card := range cards {
			sets[card.set] = true
			rarities[matcher.RarityName(card.card.Rarity)] = true
			for _, promoType := range card.card.PromoTypes {
				promoTypes[promoType] = true
			}
		}
	}
	const file = "data/pokemon_words.json"
	var problems []string
	for _, rarity := range slices.Sorted(maps.Keys(p.houseRarities)) {
		if !rarities[rarity] {
			problems = append(problems, fmt.Sprintf("%s: house_rarity_words: no card is of rarity %q: its words (%q) "+
				"are not read", file, rarity, p.houseRarities[rarity]))
			delete(p.houseRarities, rarity)
		}
	}
	for _, promoType := range slices.Sorted(maps.Keys(p.houseTraits)) {
		if !promoTypes[promoType] {
			problems = append(problems, fmt.Sprintf("%s: house_trait_words: no card is of promo type %q: its words "+
				"(%q) are not read", file, promoType, p.houseTraits[promoType]))
			delete(p.houseTraits, promoType)
		}
	}
	for _, copySet := range p.houseCopySets {
		if !slices.ContainsFunc(slices.Collect(maps.Keys(sets)), func(set string) bool { return hasPhrase(set, copySet) }) {
			problems = append(problems, fmt.Sprintf("%s: house_copy_sets: no set is named %q: no house_trait_words "+
				"are read", file, copySet))
			clear(p.houseTraits)
		}
	}
	for _, promoType := range p.finishVariants {
		if !promoTypes[promoType] {
			problems = append(problems, fmt.Sprintf("%s: house_finish_variants: no card is of promo type %q: a "+
				"title must name it", file, promoType))
		}
	}
	p.finishVariants = slices.DeleteFunc(p.finishVariants, func(promoType string) bool { return !promoTypes[promoType] })
	return problems
}

// readFinishVariants answers HouseFinishVariants' promo types, sorted, and
// their words spelled by words, longest first; one the data names no words
// for (variants) is an error, as the title could never name it.
func readFinishVariants(listed, variants map[string][]string) ([]string, map[string][]string, error) {
	named := map[string][]string{}
	for promoType, houseWords := range listed {
		if len(variants[promoType]) == 0 {
			return nil, nil, fmt.Errorf("data/pokemon_words.json: house_finish_variants names %q, which is no "+
				"variant with words", promoType)
		}
		named[promoType] = longestFirst(phrases(houseWords))
	}
	return slices.Sorted(maps.Keys(listed)), named, nil
}

// nameNumberKey spells a card's name and number for nameNumbers: the number
// without the letters it opens with and its padding ("swsh92" and "092" are
// "92"), as a title may write it either way.
func nameNumberKey(card *pokemonCard) string {
	digits := strings.TrimLeft(reNumberPrefix.ReplaceAllString(card.number, ""), "0")
	if digits == "" {
		digits = card.number
	}
	return card.name + "|" + digits
}

// countNameNumbers counts the numbered English products the reading indexes
// (byNumber) of each name and number (nameNumberKey) in every set, where a
// finish variant or a box title is read: a copy under another name, or with
// no number, is not counted.
func (p *Pokemon) countNameNumbers() map[string]int {
	if len(p.finishVariants) == 0 && len(p.houseBoxTitles) == 0 {
		return nil
	}
	products := map[string]map[int64]bool{}
	for _, cards := range p.byNumber {
		for _, card := range cards {
			key := nameNumberKey(card)
			if products[key] == nil {
				products[key] = map[int64]bool{}
			}
			products[key][card.product] = true
		}
	}
	counts := map[string]int{}
	for key, sold := range products {
		counts[key] = len(sold)
	}
	return counts
}

// seriesFamiliesOf answers the promo set series by the wording all of a
// series' wordings open with ("first partner illustration"), the series of
// one such wording and set as one, holding all their numbers.
func seriesFamiliesOf(series []pokemonSeries) []pokemonSeries {
	var families []pokemonSeries
	for _, one := range series {
		opening := strings.Fields(one.wordings[0])
		for _, wording := range one.wordings[1:] {
			fields := strings.Fields(wording)
			shared := 0
			for shared < len(opening) && shared < len(fields) && opening[shared] == fields[shared] {
				shared++
			}
			opening = opening[:shared]
		}
		wording := strings.Join(opening, " ")
		if wording == "" {
			wording = one.wordings[0]
		}
		at := slices.IndexFunc(families, func(family pokemonSeries) bool {
			return family.set == one.set && family.wordings[0] == wording
		})
		if at < 0 {
			families = append(families, pokemonSeries{set: one.set, wordings: []string{wording}})
			at = len(families) - 1
		}
		families[at].numbers = append(families[at].numbers, one.numbers...)
	}
	return families
}

// soleFinishCopy reports whether a card whose variants the title leaves
// unnamed is still the title's (house reading only): every one is a finish
// variant (finishVariants), every printing the product sells is a foil one,
// the card is the one product of its set and number, no other numbered
// product of its name and number is in any set (nameNumbers), the title names
// no promo set series the card is not of, by the wording its series open with
// (seriesFamilies), and the title names or hints at no variant the card does
// not carry.
func (p *Pokemon) soleFinishCopy(candidate *pokemonCard, body string) bool {
	if len(p.finishVariants) == 0 {
		return false
	}
	printings := printingsOf(candidate.card)
	if len(printings) == 0 || slices.ContainsFunc(printings, func(finish matcher.Finish) bool { return !finish.Foil }) {
		return false
	}
	offFamily := slices.ContainsFunc(p.seriesFamilies, func(family pokemonSeries) bool {
		ofIt := family.set == candidate.set && slices.Contains(family.numbers, candidate.number)
		return hasPhrase(body, family.wordings[0]) && !ofIt
	})
	if offFamily {
		return false
	}
	for _, promoType := range candidate.card.PromoTypes {
		unnamed := len(p.variantWords(promoType)) > 0 && !p.spellsVariant(body, promoType)
		if unnamed && !slices.Contains(p.finishVariants, promoType) {
			return false
		}
	}
	said := func(phrase string) bool { return hasPhrase(body, phrase) }
	for promoType := range p.variants {
		if slices.Contains(candidate.card.PromoTypes, promoType) {
			continue
		}
		named := p.variantWords(promoType)
		if slices.ContainsFunc(named, said) || slices.ContainsFunc(p.hints[promoType], said) {
			return false
		}
	}
	return p.soleNamedCopy(candidate)
}

// soleNamedCopy reports whether a card is the one product of its set and
// number, its letters kept or not, and no other numbered product of its name
// and number is in any set (nameNumbers).
func (p *Pokemon) soleNamedCopy(candidate *pokemonCard) bool {
	for _, key := range []string{candidate.number, numberKey(candidate.card.Number)} {
		if slices.ContainsFunc(p.byNumber[key], func(other *pokemonCard) bool {
			return other.product != candidate.product && other.set == candidate.set
		}) {
			return false
		}
	}
	return p.nameNumbers[nameNumberKey(candidate)] == 1
}

// soleNamedPromo reports whether a box title (houseBoxTitles) may be read on a
// card (house reading only): a card of a promo set that is the one product of
// its set and number, with no other numbered product of its name and number
// in any set (soleNamedCopy), so the title can mean no other copy of it, and
// not given out only at an event (every promo type a boxEventTypes one),
// which no box held.
func (p *Pokemon) soleNamedPromo(card *pokemonCard) bool {
	types := card.card.PromoTypes
	atEvent := len(types) > 0 && !slices.ContainsFunc(types, func(promoType string) bool {
		return !slices.Contains(p.boxEventTypes, promoType)
	})
	return len(p.houseBoxTitles) > 0 && card.promoSet && !atEvent && p.soleNamedCopy(card)
}

// readBoxTitles reads HousePromoBoxTitles: their titles spelled by words,
// longest first. A box given no title is an error; a box that is no sealed
// product drops its titles, and an event type no card is of drops them all,
// each a problem (CatalogProblems).
func (p *Pokemon) readBoxTitles(titles map[string][]string, eventTypes []string) ([]string, []string, error) {
	sealed := map[string]bool{}
	for _, uuid := range p.backend.GetSealedUUIDs() {
		product, err := p.backend.GetUUID(uuid)
		if err == nil {
			sealed[product.Name] = true
		}
	}
	carried := map[string]bool{}
	for _, cards := range p.byNumber {
		for _, card := range cards {
			for _, promoType := range card.card.PromoTypes {
				carried[promoType] = true
			}
		}
	}
	const file = "data/pokemon_words.json"
	var out, problems []string
	for _, box := range slices.Sorted(maps.Keys(titles)) {
		named := phrases(titles[box])
		if len(named) == 0 || slices.Contains(named, "") {
			return nil, nil, fmt.Errorf("%s: house_promo_box_titles gives %q no title", file, box)
		}
		if !sealed[box] {
			problems = append(problems, fmt.Sprintf("%s: house_promo_box_titles names %q, which is no sealed product "+
				"of the catalog: its titles (%q) are not read", file, box, named))
			continue
		}
		out = append(out, named...)
	}
	for _, promoType := range eventTypes {
		if !carried[promoType] {
			problems = append(problems, fmt.Sprintf("%s: house_box_event_types: no card is of promo type %q: no "+
				"house_promo_box_titles are read", file, promoType))
			out = nil
		}
	}
	return slices.Compact(longestFirst(out)), problems, nil
}

// houseSeriesEntry is a HouseSeriesNumbers entry: a series wording the houses
// write a series number right after ("Pikachu Rare #28"), the set its cards
// are of, the series numbers From to To and, where each names one card,
// FirstCard, the card series number From names, the next number naming the
// next card: the run must be exactly the set's cards of Rarity.
type houseSeriesEntry struct {
	Wording   string `json:"wording"`
	Set       string `json:"set"`
	From      int    `json:"from"`
	To        int    `json:"to"`
	Rarity    string `json:"rarity"`
	FirstCard string `json:"first_card"`
}

// houseSeries is a houseSeriesEntry read against the catalog: its wording and
// set spelled by words, and cards, the collector numbers (numberKey) series
// numbers From to To name in order, nil where a series number names no card.
type houseSeries struct {
	wording  string
	set      string
	from, to int
	cards    []string
}

// seriesNumber is a series number a title writes after a house series'
// wording.
type seriesNumber struct {
	series *houseSeries
	number int
}

// card answers the collector number a series number names, "" for none.
func (s seriesNumber) card() string {
	if s.series.cards == nil {
		return ""
	}
	return s.series.cards[s.number-s.series.from]
}

// newHouseSeries reads a HouseSeriesNumbers entry: a wording, a set the
// catalog holds and a run of series numbers, an error otherwise. A run naming
// cards must be every card of its rarity in the set, each its own number, in
// number order; where the catalog's cards are not, the series answers a
// problem (CatalogProblems) and is not read, so a series number stays a
// second card's (listsCards), as before series were read.
func (p *Pokemon) newHouseSeries(entry houseSeriesEntry) (houseSeries, string, error) {
	series := houseSeries{wording: words(entry.Wording), set: words(entry.Set), from: entry.From, to: entry.To}
	bad := func(why string) (houseSeries, string, error) {
		return houseSeries{}, "", fmt.Errorf("data/pokemon_words.json: house_series_numbers %q of %q: %s",
			entry.Wording, entry.Set, why)
	}
	switch {
	case series.wording == "":
		return bad("no wording")
	case !p.setNames[series.set]:
		return bad("no set of the catalog")
	case series.from < 1 || series.from > series.to:
		return bad("no run of series numbers")
	case entry.FirstCard == "" && entry.Rarity == "":
		return series, "", nil
	case entry.FirstCard == "" || entry.Rarity == "":
		return bad("a first card needs a rarity, and a rarity a first card")
	}
	first, err := strconv.Atoi(numberKey(entry.FirstCard))
	if err != nil {
		return bad("a first card that is no plain number")
	}
	rarity := matcher.RarityName(entry.Rarity)
	var ofRarity []int
	for _, cards := range p.byNumber {
		for _, card := range cards {
			number, err := strconv.Atoi(card.number)
			if err == nil && card.set == series.set && matcher.RarityName(card.card.Rarity) == rarity &&
				!slices.Contains(ofRarity, number) {
				ofRarity = append(ofRarity, number)
			}
		}
	}
	slices.Sort(ofRarity)
	for number := first; number <= first+series.to-series.from; number++ {
		series.cards = append(series.cards, strconv.Itoa(number))
	}
	if len(ofRarity) != len(series.cards) || ofRarity[0] != first || ofRarity[len(ofRarity)-1] != first+len(ofRarity)-1 {
		return houseSeries{}, fmt.Sprintf("data/pokemon_words.json: house_series_numbers %q of %q: the catalog's %s "+
			"cards are %v, not the run from #%s: a title writing a series number beside a card number is refused",
			entry.Wording, entry.Set, entry.Rarity, ofRarity, entry.FirstCard), nil
	}
	return series, "", nil
}

// houseBox is a HouseBoxWordings entry: a promo box spelled by words, and the
// pattern finding it or a shorter wording of it in a title.
type houseBox struct {
	box     string
	pattern *regexp.Regexp
}

// newHouseBoxes reads HouseBoxWordings; a box that is no promo box (boxes) is
// an error, so a wording is explained only where the box would be.
func (p *Pokemon) newHouseBoxes(wordings map[string][]string) ([]houseBox, error) {
	var out []houseBox
	for _, box := range slices.Sorted(maps.Keys(wordings)) {
		spelled := words(box)
		if !slices.Contains(p.boxes, spelled) {
			return nil, fmt.Errorf("data/pokemon_words.json: house_box_wordings names %q, which is no promo box", box)
		}
		var alternatives []string
		for _, wording := range longestFirst(slices.Concat([]string{spelled}, phrases(wordings[box]))) {
			alternatives = append(alternatives, strings.Join(strings.Fields(regexp.QuoteMeta(wording)), `\W+`))
		}
		pattern := regexp.MustCompile(`(?i)\b(?:` + strings.Join(alternatives, "|") + `)\b`)
		out = append(out, houseBox{box: spelled, pattern: pattern})
	}
	return out, nil
}

// boxesNamed writes a house box wording in a title as the box's name ("Tech
// Sticker" as "tech sticker collection"); the name in full stays as written.
// Unlike a house alias's, the title is read only as rewritten: no plain
// reading stands beside it (eitherReading).
func (p *Pokemon) boxesNamed(title string) string {
	for _, box := range p.houseBoxes {
		title = box.pattern.ReplaceAllStringFunc(title, func(found string) string {
			if words(found) == box.box {
				return found
			}
			return box.box
		})
	}
	return title
}

// seriesNumbersOut takes out of a title each "#" number written right after a
// house series' wording within its run ("Pikachu Rare #28"), and answers the
// series numbers taken. Another "#" number stays, as does one of three digits
// ("#028"), a card's (reSeriesNumber).
func (p *Pokemon) seriesNumbersOut(title string) (string, []seriesNumber) {
	if len(p.houseSeries) == 0 {
		return title, nil
	}
	var named []seriesNumber
	found := reNumber.FindAllStringSubmatchIndex(title, -1)
	for _, at := range slices.Backward(found) {
		written := strings.TrimRight(title[at[2]:at[3]], ".-_/")
		if !reSeriesNumber.MatchString(written) {
			continue
		}
		number, err := strconv.Atoi(written)
		if err != nil {
			continue
		}
		before := " " + words(title[:at[0]])
		for i := range p.houseSeries {
			series := &p.houseSeries[i]
			if strings.HasSuffix(before, " "+series.wording) && number >= series.from && number <= series.to {
				named = append(named, seriesNumber{series: series, number: number})
				title = title[:at[0]] + " " + title[at[1]:]
				break
			}
		}
	}
	return title, named
}

// offHouseSeries refuses (ReasonNumberMismatch) a match to a card outside a
// series the title numbers: of another set, or another card than the series
// number names. The card is one of the number's (numberKey, prefixedKeys).
func (p *Pokemon) offHouseSeries(verdict Verdict, number string, named []seriesNumber) Verdict {
	if verdict.Status != Matched || len(named) == 0 {
		return verdict
	}
	var matched *pokemonCard
	for _, key := range slices.Concat([]string{numberKey(number)}, p.prefixedKeys(number)) {
		for _, candidate := range p.byNumber[key] {
			if candidate.product == verdict.ProductID {
				matched = candidate
			}
		}
	}
	for _, series := range named {
		card := series.card()
		if matched == nil || matched.set != series.series.set || (card != "" && matched.number != card) {
			product := verdict.ProductID
			verdict.ProductID, verdict.Printing, verdict.CardID = 0, "", ""
			return ambiguous(verdict, ReasonNumberMismatch, []int64{product})
		}
	}
	return verdict
}

// strayNumber answers the body's first bare number other than the stated one
// ("" for none), not a name in full, a promo set series' wording ("First
// Partner Illustration S1"; another promo wording's digits are, "League Season
// 1"), an ordinal, a print year or "2-Pack" (package doc); "SWSH 050" agrees
// with a stated promo "SWSH050".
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
	text = withoutEach(withoutEach(text, p.numbered), p.seriesWordings)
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

// sameNumber reports whether a stated number is the title's: equal by
// numberKey, or the title's without its opening letters ("174" for "XY174"),
// never the other way ("TG12" is not "12").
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
