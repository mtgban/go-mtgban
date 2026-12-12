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

// The Disney Lorcana catalog numbers each expansion's cards from 1, its
// Enchanted, Epic and Iconic prints of a card under numbers of their own past
// the set's run, and its promos in a few promotion sets (Disney Lorcana Promo
// Cards, D23, Disney100) whose runs ("P1", "C2", "D23") each count from 1
// again: "33/P3" and "33/P2" are two cards. A card's name is a character and
// a version ("Stitch - Carefree Surfer"), which the houses write in either
// order or leave the version out of. The number, the set the title names and
// the name find the card; the label words, the rarity, the finish and the
// language must all be the product's, and every word of the title must be
// the product's, its set's, its label's, or a harmless description.

const (
	// A set a title names came out within this many years of the title's.
	lorcanaYearsApart = 1
	// The separator between a card's character and its version.
	lorcanaVersionMark = " - "
	// The fewest words of weight (not FillerWords) the opening of a version
	// a title writes for it must hold.
	lorcanaVersionOpening = 2
)

var (
	// reLorcanaQualifier finds the parenthesised words a catalog name carries
	// beside the card's own: "(Oversized)", "(JP Exclusive)".
	reLorcanaQualifier = regexp.MustCompile(`\s*\(([^()]*)\)`)
	// reLorcanaSetLabel is the label a set's name opens with before its own
	// name: the "Illumineer's Quest: " of "Illumineer's Quest: Deep Trouble".
	reLorcanaSetLabel = regexp.MustCompile(`^[^:]+:\s+`)
	// reLeadingDigits reads the digits a card number opens with.
	reLeadingDigits = regexp.MustCompile(`^[0-9]+`)
)

// lorcanaParticipationCopy is one ParticipationCopies entry.
type lorcanaParticipationCopy struct {
	// Product is the TCGplayer product.
	Product int64 `json:"product"`
	// Source is where the publisher says so.
	Source string `json:"source"`
}

// lorcanaPromoSource is one PromoSourceTags entry.
type lorcanaPromoSource struct {
	// Tag is a label's tag; Source the catalog's words it is read from.
	Tag    string `json:"tag"`
	Source string `json:"source"`
	// Products are the TCGplayer products of that source.
	Products []int64 `json:"products"`
}

// lorcanaDistribution is one Distributions entry: what bears it out is the
// catalog's promotion source of each product (CatalogSource), or a source
// outside the catalog (Source) for a product the catalog sells as the only
// promotion of its name; an entry stating neither is held only to the
// catalog selling its products.
type lorcanaDistribution struct {
	// Phrases are the house's words for the distribution.
	Phrases []string `json:"phrases"`
	// Products are the TCGplayer products handed out so.
	Products []int64 `json:"products"`
	// CatalogSource are words each product's promotion source holds
	// ("Collection Starter Set"); Source where an outside source says so.
	CatalogSource string `json:"catalog_source,omitempty"`
	Source        string `json:"source,omitempty"`
}

// lorcanaWords is data/lorcana_words.json.
type lorcanaWords struct {
	// GamePhrases are the game's words a set's name may open with ("Disney
	// Lorcana Promo Cards"), which a title leaves out.
	GamePhrases []string `json:"game_phrases"`
	// DroppedWords are words the houses leave out of names and set names
	// and put into them at will ("Attack of Vine", "Belle & Beast"): they
	// are dropped from every phrase compared.
	DroppedWords []string `json:"dropped_words"`
	// FillerWords carry no weight in the opening words of a version: "Lord
	// Of" is not the opening of "Lord of the Underworld".
	FillerWords []string `json:"filler_words"`
	// SetWords are words a title names a set by that its name does not
	// give, by set code.
	SetWords map[string][]string `json:"set_words"`
	// PromoDescriptions are words any promotion's title may carry
	// ("Tournament Promo"): they explain a word only of a product of a
	// promotion set.
	PromoDescriptions []string `json:"promo_descriptions"`
	// PrizeWords name a prize ("Set Championship Prize", the foil top-8 copy):
	// alone they never name a participation copy or a promotion sold in no
	// foil, and settle no printing of one sold plain and in foil.
	PrizeWords []string `json:"prize_words"`
	// Distributions are the ways a promotion was handed out ("Box Topper",
	// "Ticket Purchase"), which the catalog keeps no tag for: each names, and
	// explains a word of, only the products listed for it.
	Distributions []lorcanaDistribution `json:"distributions"`
	// ParticipantTag is the tag of a participation copy: the matcher adds it
	// to a plain promotion whose prize copy is another product of its own
	// run, and to the copies ParticipationCopies lists.
	ParticipantTag string `json:"participant_tag"`
	// ParticipationCopies are the promotions the publisher states were
	// handed to every participant, which the catalog cannot tell from a
	// prize.
	ParticipationCopies []lorcanaParticipationCopy `json:"participation_copies"`
	// PromoSourceTags give a tag to the promotions the catalog's promotion
	// source says were handed out so ("'Attack of the Vine!' Prerelease
	// Pack") where their promo types leave it out. Each product's source must
	// be the one given, and the expansion it names is the one a title may
	// name beside the tag.
	PromoSourceTags []lorcanaPromoSource `json:"promo_source_tags"`
	// Labels are the houses' words for the catalog's promotion tags.
	Labels []struct {
		// Phrases are the words a title names the label by.
		Phrases []string `json:"phrases"`
		// Tags are the catalog's tags for it: a product the phrase names
		// carries one of them.
		Tags []string `json:"tags"`
		// Not are tags a product the phrase names never carries: "Top 8"
		// is never the participation copy.
		Not []string `json:"not"`
		// Runs are runs ("D23/d23": set and run) every product of which the
		// phrase names though the catalog tags only some.
		Runs []string `json:"runs"`
		// Language is the language of the products the label names, "" for
		// a label of no language.
		Language string `json:"language"`
	} `json:"labels"`
	// Treatments are tags for the look of a foil (Lava, Satin), which no
	// title names and no product needs named.
	Treatments []string `json:"treatments"`
	// NeverImplied are tags a product carries that a title must name for
	// the product to be named: a serial-numbered, oversized, errata or
	// language-exclusive copy is never the card a title names by its name.
	NeverImplied []string `json:"never_implied"`
	// ImpliedByRun are the NeverImplied tags a number written with its run
	// names ("#01D23" is the extended-art Mickey Mouse).
	ImpliedByRun []string `json:"implied_by_run"`
	// Rarities maps a house's rarity word to the catalog's rarity: it
	// explains a title's word only on a card of that rarity.
	Rarities map[string]string `json:"rarities"`
	// Languages maps a language word to the language the catalog states.
	Languages map[string]string `json:"languages"`
	// LanguagePrefixes maps the language code a grading label opens its set
	// with ("De 1-", "Fr P3-Promo") to its language; LanguagePrefixPattern
	// finds such a prefix, the code its first group.
	LanguagePrefixes      map[string]string `json:"language_prefixes"`
	LanguagePrefixPattern string            `json:"language_prefix_pattern"`
	// Printings maps a finish word to the TCGplayer printing it names.
	Printings map[string]string `json:"printings"`
	// ChasePrintings are finish words the titles write only for chase prints
	// (ChaseRarities) and promotions, mapped to the printing they name there;
	// elsewhere they explain nothing.
	ChasePrintings map[string]string `json:"chase_printings"`
	ChaseRarities  []string          `json:"chase_rarities"`
	// FoilWords name a foil printing, whichever the product is sold in.
	FoilWords []string `json:"foil_words"`
	// OneFoilPrinting is the printing the houses name the one foil of an
	// expansion's card by, whatever TCGplayer calls it: they write "Cold
	// Foil" for Whispers in the Well's freeform Holofoil.
	OneFoilPrinting string `json:"one_foil_printing"`
	// TwinMark is the mark the backend adds to the number of a foil
	// TCGplayer sells as a product of its own ("37★").
	TwinMark string `json:"twin_mark"`
	// StarMarks are the star glyphs a title or a house writes after a
	// number for that foil ("#37★"): a starred number names the twin.
	StarMarks []string `json:"star_marks"`
	// HarmlessWords describe any card and make it no other product.
	HarmlessWords []string `json:"harmless_words"`
	// NotThePlainCard are words for a copy the catalog never sells as a
	// product of its own: a signature, an error.
	NotThePlainCard []string `json:"not_the_plain_card"`
	// SerialPatterns are regular expressions for a serial number ("/900"),
	// the number and the run as their groups.
	SerialPatterns []string `json:"serial_patterns"`
	// SerialWord is the word a title carrying a serial number is read as
	// saying: a label phrase, so only a serial-numbered product is named.
	SerialWord string `json:"serial_word"`
	// SerialTags are the tags of a serial-numbered product.
	SerialTags []string `json:"serial_tags"`
	// PrintRuns are the print runs a run's every copy carries ("/900" of the
	// 2022 D23 set): such a fraction is no serial, and names that run.
	PrintRuns []struct {
		// Set and Total are the set and run printed so.
		Set   string `json:"set"`
		Total string `json:"total"`
		// Run is the print run written after the slash.
		Run string `json:"run"`
	} `json:"print_runs"`
	// GraderWordsInNames are words of a label that hold a grader's name. The
	// catalog's card names that hold one are added to them.
	GraderWordsInNames []string `json:"grader_words_in_names"`
	// PromoRuns are the years each promotion set's run ("P1" of Disney
	// Lorcana Promo Cards) was handed out in.
	PromoRuns []struct {
		// Set is the set's code.
		Set string `json:"set"`
		// Total is the run as the cards print it.
		Total string `json:"total"`
		// From and To are the first and last year it was handed out in.
		From int `json:"from"`
		To   int `json:"to"`
	} `json:"promo_runs"`
}

// lorcanaLabel is one label phrase, spelled for comparison.
type lorcanaLabel struct {
	// phrase is the house's words.
	phrase string
	// tags are the catalog tags one of which a product the phrase names
	// carries; not are tags it never carries; runs are runs whose every
	// product it names.
	tags, not, runs []string
	// language is the language of the products it names, "" for none.
	language string
}

// lorcanaCard is one catalog product, indexed for title matching.
type lorcanaCard struct {
	// card is the backend's card, which the site resolves.
	card *matcher.Card
	// name is the card's name spelled for comparison, its parenthesised
	// qualifier left out; character and version are its two parts, version
	// "" for a card with none (a song, an item).
	name, character, version string
	// set is the set's code, and setYear the year it came out.
	set     string
	setYear int
	// promoSet is whether the set hands its cards out rather than sells
	// them in boosters (Disney Lorcana Promo Cards, D23, Disney100).
	promoSet bool
	// product is the TCGplayer product, 0 for a printing TCGplayer does not
	// sell: such a product can be named but never matched.
	product int64
	// form is the card's number and run as they compare ("33p3"), digits
	// the number's digits without their padding zeros ("33").
	form, digits string
	// plain is the card's number without the twin mark, and twin whether it
	// carried one: the foil of a card TCGplayer sells as its own product.
	plain string
	twin  bool
	// run is the set and run as compared ("DLPC/p3").
	run string
	// runFrom and runTo are the years the card's promotion run was handed
	// out in, 0 for a card of no known run.
	runFrom, runTo int
	// tags are the card's tags, the participant tag added to a participation
	// copy the catalog does not tag.
	tags []string
	// sourceSet is the expansion the promotion source of a PromoSourceTags
	// product names ("Hyperia City"): the one expansion a title may name.
	sourceSet string
	// splitPrize is a promotion sold plain and in foil: its plain printing
	// is the participation copy, its foil the prize. plainPromo is a
	// promotion sold in no foil: no placing's prize.
	splitPrize, plainPromo bool
}

// productID answers the TCGplayer product the card is sold under (sold).
func (c *lorcanaCard) productID() int64 { return c.product }

// setCode answers the code of the set the card is of (ofSet).
func (c *lorcanaCard) setCode() string { return c.set }

// lorcanaReading is what a row's title says beyond its number, as the gates
// read it.
type lorcanaReading struct {
	// body is the title's words, spelled for comparison.
	body string
	// years are the years the row is dated to.
	years yearSpan
	// language is the language other than English the title names.
	language string
	// printRun is a print run the title carries ("900"), "" for none.
	printRun string
	// prefixed is the language a grading label's prefix names ("Ja P3-"),
	// "" for none.
	prefixed string
	// starred is whether the title's or the house's number carries a star:
	// it names the twin, the foil sold as a product of its own.
	starred bool
}

// lorcanaLeft is what the words of a title left after its name and set say.
type lorcanaLeft struct {
	// words are those no gate explains.
	words []string
	// printing is the printing the finish words name: "" for none,
	// matcher.FinishFoil for any foil; settled is false where they name two.
	printing string
	settled  bool
	// placed is whether a label names a placing ("Top 8"), which is never
	// the participation copy; participation whether one names that copy.
	placed, participation bool
}

// Lorcana matches graded-card titles to the Disney Lorcana catalog.
type Lorcana struct {
	// titleDefaults holds the rejects, lots, oddities, serial patterns and
	// grade words the run reads.
	titleDefaults
	// backend is the catalog, and the site's own resolution of a match.
	backend *matcher.Backend
	// problems are the entries of the word list the catalog does not bear
	// out, each not read (CatalogProblems).
	problems []string
	// cards are the indexed products.
	cards []*lorcanaCard
	// byForm indexes the cards by their number with and without their run
	// ("33p3", "33"), byDigits by the number's digits alone ("33").
	byForm, byDigits map[string][]*lorcanaCard
	// setPhrases are the ways a title names each set, by code, longest
	// first, setCodes its codes, sorted; setYears the years the sets came out.
	setPhrases setWords
	setCodes   []string
	setYears   map[string]int
	// totals are the numeric runs a number is printed over ("204"), so a
	// fraction over one is no serial; runs the letter runs of a promotion
	// ("p3"), longest first.
	totals map[string]bool
	runs   []string
	// dropped are the words left out of every phrase compared; fillers the
	// words of no weight in a version's opening.
	dropped, fillers map[string]bool
	// games are the game's words a set's name may open with, longest first.
	games []string
	// labels are the label phrases, longest first.
	labels []lorcanaLabel
	// participantTag is the tag of a participation copy.
	participantTag string
	// serialTags are the tags of a serial-numbered product.
	serialTags []string
	// treatments, neverImplied and impliedByRun are the tag kinds
	// (lorcanaWords); setWide are the tags every product of a set carries,
	// by set code: those say only what the set's name says.
	treatments, neverImplied, impliedByRun map[string]bool
	setWide                                map[string]map[string]bool
	// rarities, languages, printings and chasePrintings map a house's word to
	// the catalog's rarity, language and printing; chasePrintings apply only
	// to chaseRarities.
	rarities, languages, printings, chasePrintings map[string]string
	chaseRarities                                  map[string]bool
	// rarityPhrases and languagePhrases are their phrases, longest first
	// (longestKeys); plainFinishes and chaseFinishes are the finish words a
	// plain and a chase or promo card's title is read by.
	rarityPhrases, languagePhrases []string
	plainFinishes, chaseFinishes   finishWords
	// prefixes map a grading label's language code to its language, and
	// prefix finds one.
	prefixes map[string]string
	prefix   *regexp.Regexp
	// twinMark is the mark of a twin's number; oneFoil the printing a title
	// names the one foil of an expansion's card by (OneFoilPrinting).
	twinMark, oneFoil string
	// stars are the star glyphs, and starredNumber finds a title's starred
	// "#" number.
	stars         []string
	starredNumber *regexp.Regexp
	// participation are the products ParticipationCopies lists, and
	// sourceTags the tags PromoSourceTags gives each product.
	participation map[int64]bool
	sourceTags    map[int64][]string
	// foils name any foil printing; harmless describe any card; promoWords
	// describe any promotion.
	foils, harmless, promoWords []string
	// prizes are the PrizeWords, spelled.
	prizes []string
	// distributions are the distribution phrases of each product, longest
	// first.
	distributions map[int64][]string
	// printRuns are the print runs, by run ("D23/p1").
	printRuns map[string][]string
	// guarded are the catalog names that hold a reject or oddity word: a
	// title naming one is not refused for it.
	guarded []string
}

// NewLorcana indexes the backend's cards by number, those TCGplayer does not
// sell included, and loads the reject phrases and word lists. A
// distribution, promotion source or participation copy the catalog does not
// bear out is not read, and is reported (CatalogProblems).
func NewLorcana(b *matcher.Backend) (*Lorcana, error) {
	var vocabulary lorcanaWords
	err := readData("data/lorcana_words.json", &vocabulary)
	if err != nil {
		return nil, err
	}
	l, err := newLorcana(b, vocabulary)
	if err != nil {
		return nil, err
	}
	kept, problems, err := l.listed(vocabulary)
	if err != nil {
		return nil, err
	}
	if len(problems) > 0 {
		l, err = newLorcana(b, kept)
		if err != nil {
			return nil, err
		}
	}
	l.addSourceSets(kept)
	l.problems = problems
	return l, nil
}

// newLorcana builds the matcher over a word list.
func newLorcana(b *matcher.Backend, vocabulary lorcanaWords) (*Lorcana, error) {
	l := &Lorcana{
		backend:        b,
		byForm:         map[string][]*lorcanaCard{},
		byDigits:       map[string][]*lorcanaCard{},
		setPhrases:     setWords{},
		setYears:       map[string]int{},
		totals:         map[string]bool{},
		dropped:        map[string]bool{},
		fillers:        map[string]bool{},
		treatments:     map[string]bool{},
		neverImplied:   map[string]bool{},
		impliedByRun:   map[string]bool{},
		setWide:        map[string]map[string]bool{},
		rarities:       map[string]string{},
		languages:      map[string]string{},
		printings:      map[string]string{},
		chasePrintings: map[string]string{},
		chaseRarities:  map[string]bool{},
		prefixes:       map[string]string{},
		distributions:  map[int64][]string{},
		printRuns:      map[string][]string{},
		participation:  map[int64]bool{},
		sourceTags:     map[int64][]string{},
	}
	l.cardKey = keyedBy(l.number)
	for _, word := range vocabulary.DroppedWords {
		l.dropped[words(word)] = true
	}
	for _, word := range vocabulary.FillerWords {
		l.fillers[words(word)] = true
	}
	var rejects rejectsFile
	err := readData("data/lorcana_rejects.json", &rejects)
	if err != nil {
		return nil, err
	}
	l.rejects = l.phrases(rejects.Phrases)
	l.notNumbered = l.phrases(rejects.NotCardNumbersAfter)
	l.lots, err = compileAll("data/lorcana_rejects.json", rejects.Patterns)
	if err != nil {
		return nil, err
	}
	l.serials, err = compileAll("data/lorcana_words.json", vocabulary.SerialPatterns)
	if err != nil {
		return nil, err
	}
	prefix, err := compileAll("data/lorcana_words.json", []string{vocabulary.LanguagePrefixPattern})
	if err != nil {
		return nil, err
	}
	l.prefix = prefix[0]
	for code, language := range vocabulary.LanguagePrefixes {
		l.prefixes[code] = language
	}
	l.serialWord, l.serialTags = l.spell(vocabulary.SerialWord), vocabulary.SerialTags
	l.grades, err = readGradeWords()
	if err != nil {
		return nil, err
	}
	l.games = l.phrases(vocabulary.GamePhrases)
	l.participantTag = vocabulary.ParticipantTag
	l.twinMark, l.oneFoil = vocabulary.TwinMark, vocabulary.OneFoilPrinting
	l.stars = vocabulary.StarMarks
	var marks []string
	for _, star := range l.stars {
		marks = append(marks, regexp.QuoteMeta(star))
	}
	l.starredNumber = regexp.MustCompile(`#[0-9A-Za-z][0-9A-Za-z/_.-]*(?:` + strings.Join(marks, "|") + `)`)
	for _, copied := range vocabulary.ParticipationCopies {
		l.participation[copied.Product] = true
	}
	for _, source := range vocabulary.PromoSourceTags {
		for _, product := range source.Products {
			l.sourceTags[product] = append(l.sourceTags[product], source.Tag)
		}
	}
	for _, label := range vocabulary.Labels {
		for _, phrase := range label.Phrases {
			l.labels = append(l.labels,
				lorcanaLabel{l.spell(phrase), label.Tags, label.Not, label.Runs, label.Language})
			if slices.Contains(label.Phrases, vocabulary.SerialWord) {
				l.serialPhrases = append(l.serialPhrases, l.spell(phrase))
			}
		}
	}
	l.serialPhrases = longestFirst(l.serialPhrases)
	slices.SortStableFunc(l.labels, func(a, b lorcanaLabel) int { return len(b.phrase) - len(a.phrase) })
	for _, tag := range vocabulary.Treatments {
		l.treatments[tag] = true
	}
	for _, tag := range vocabulary.NeverImplied {
		l.neverImplied[tag] = true
	}
	for _, tag := range vocabulary.ImpliedByRun {
		l.impliedByRun[tag] = true
	}
	for phrase, rarity := range vocabulary.Rarities {
		l.rarities[l.spell(phrase)] = matcher.RarityName(rarity)
	}
	for phrase, language := range vocabulary.Languages {
		l.languages[l.spell(phrase)] = language
	}
	for phrase, printing := range vocabulary.Printings {
		l.printings[l.spell(phrase)] = printing
	}
	for phrase, printing := range vocabulary.ChasePrintings {
		l.chasePrintings[l.spell(phrase)] = printing
	}
	for _, rarity := range vocabulary.ChaseRarities {
		l.chaseRarities[matcher.RarityName(rarity)] = true
	}
	for _, distribution := range vocabulary.Distributions {
		for _, product := range distribution.Products {
			l.distributions[product] = l.phrases(slices.Concat(l.distributions[product], distribution.Phrases))
		}
	}
	for _, run := range vocabulary.PrintRuns {
		key := run.Set + "/" + strings.ToLower(run.Total)
		l.printRuns[key] = append(l.printRuns[key], run.Run)
	}
	l.foils = l.phrases(vocabulary.FoilWords)
	l.harmless = l.phrases(vocabulary.HarmlessWords)
	l.promoWords = l.phrases(vocabulary.PromoDescriptions)
	l.prizes = l.phrases(vocabulary.PrizeWords)
	l.oddities = l.phrases(vocabulary.NotThePlainCard)
	runs := map[string][2]int{}
	for _, run := range vocabulary.PromoRuns {
		runs[run.Set+"/"+strings.ToLower(run.Total)] = [2]int{run.From, run.To}
	}
	graderWords := map[string]bool{}
	for _, kind := range vocabulary.GraderWordsInNames {
		graderWords[words(kind)] = true
	}
	guarded := map[string]bool{}
	for _, code := range b.GetAllSets() {
		set, err := b.GetSet(code)
		if err != nil {
			return nil, fmt.Errorf("set %s: %w", code, err)
		}
		setYear := 0
		if len(set.ReleaseDate) >= 4 {
			setYear, _ = strconv.Atoi(set.ReleaseDate[:4])
		}
		l.setYears[code] = setYear
		l.addSet(set, l.phrases(vocabulary.SetWords[code]))
		for i := range set.Cards {
			indexed := l.addCard(&set.Cards[i], code, setYear, set.Type == setTypePromo, runs)
			if indexed == nil {
				continue
			}
			if holdsGrader(words(set.Cards[i].Name)) {
				graderWords[words(set.Cards[i].Name)] = true
			}
			for _, name := range []string{indexed.name, indexed.character, indexed.version} {
				if slices.ContainsFunc(slices.Concat(l.rejects, l.oddities), func(phrase string) bool {
					return hasPhrase(name, phrase)
				}) {
					guarded[name] = true
				}
			}
		}
		l.addSetWide(code, set.Cards)
	}
	l.addParticipation()
	l.setCodes = slices.Sorted(maps.Keys(l.setPhrases))
	l.guarded = slices.Sorted(maps.Keys(guarded))
	slices.SortStableFunc(l.guarded, func(a, b string) int { return len(b) - len(a) })
	for _, phrase := range slices.Sorted(maps.Keys(graderWords)) {
		pattern := `(?i)\b` + strings.Join(strings.Fields(phrase), `\W+`) + `\b`
		l.graderWords = append(l.graderWords, regexp.MustCompile(pattern))
	}
	l.rarityPhrases, l.languagePhrases = longestKeys(l.rarities), longestKeys(l.languages)
	chase := maps.Clone(l.printings)
	maps.Copy(chase, l.chasePrintings)
	l.plainFinishes = finishWords{l.printings, longestKeys(l.printings)}
	l.chaseFinishes = finishWords{chase, longestKeys(chase)}
	return l, nil
}

// finishWords map a house's finish word, spelled, to the TCGplayer printing,
// with the words longest first.
type finishWords struct {
	printings map[string]string
	longest   []string
}

// spell spells s the way the matcher compares it: by words, the dropped
// words left out.
func (l *Lorcana) spell(s string) string {
	return strings.Join(slices.DeleteFunc(strings.Fields(words(s)),
		func(word string) bool { return l.dropped[word] }), " ")
}

// phrases spells a data list for comparison, longest first.
func (l *Lorcana) phrases(list []string) []string {
	out := make([]string, 0, len(list))
	for _, phrase := range list {
		spelled := l.spell(phrase)
		if spelled != "" {
			out = append(out, spelled)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return slices.Compact(out)
}

// addSet lists the ways a title names a set: its name, without its opening
// label ("Deep Trouble") or the game's words ("Promo Cards"), and SetWords.
func (l *Lorcana) addSet(set *matcher.Set, setWords []string) {
	named := []string{l.spell(set.Name)}
	own := reLorcanaSetLabel.ReplaceAllString(set.Name, "")
	if own != set.Name {
		named = append(named, l.spell(own))
	}
	for _, game := range l.games {
		short := strings.TrimSpace(strings.TrimPrefix(named[0], game+" "))
		if short != named[0] && short != "" {
			named = append(named, short)
			break
		}
	}
	named = append(named, setWords...)
	l.setPhrases.add(set.Code, named)
	for i := range set.Cards {
		total := set.Cards[i].SetTotal
		switch {
		case total != "" && strings.Trim(total, "0123456789") == "":
			l.totals[total] = true
		case total != "" && !slices.Contains(l.runs, strings.ToLower(total)):
			l.runs = append(l.runs, strings.ToLower(total))
			slices.SortStableFunc(l.runs, func(a, b string) int { return len(b) - len(a) })
		}
	}
}

// addSetWide records the tags every card of a set carries.
func (l *Lorcana) addSetWide(code string, cards []matcher.Card) {
	if len(cards) == 0 {
		return
	}
	wide := map[string]bool{}
	for _, tag := range cards[0].PromoTypes {
		wide[tag] = true
	}
	for i := range cards[1:] {
		for tag := range wide {
			if !slices.Contains(cards[i+1].PromoTypes, tag) {
				delete(wide, tag)
			}
		}
	}
	l.setWide[code] = wide
}

// addCard indexes one product under its number with and without its run,
// and under its digits; it answers nil for a card with no number.
func (l *Lorcana) addCard(card *matcher.Card, code string, setYear int, promoSet bool,
	runs map[string][2]int) *lorcanaCard {
	plain, twin := strings.CutSuffix(card.Number, l.twinMark)
	number := lorcanaNumber(plain)
	if number == "" {
		return nil
	}
	product, _ := strconv.ParseInt(card.Identifiers[idTCGplayerProduct], 10, 64)
	name := reLorcanaQualifier.ReplaceAllString(card.Name, "")
	character, version, _ := strings.Cut(name, lorcanaVersionMark)
	total := strings.ToLower(card.SetTotal)
	indexed := &lorcanaCard{
		card:      card,
		name:      l.spell(name),
		character: l.spell(character),
		version:   l.spell(version),
		set:       code,
		setYear:   setYear,
		promoSet:  promoSet,
		product:   product,
		form:      number + total,
		digits:    reLeadingDigits.FindString(number),
		plain:     plain,
		twin:      twin,
		run:       code + "/" + total,
		tags:      slices.Clone(card.PromoTypes),
	}
	if promoSet {
		for _, tag := range l.sourceTags[product] {
			if !slices.Contains(indexed.tags, tag) {
				indexed.tags = append(indexed.tags, tag)
			}
		}
	}
	if promoSet {
		printings := printingsOf(card)
		indexed.splitPrize = slices.ContainsFunc(printings, func(f matcher.Finish) bool { return f.Foil }) &&
			slices.ContainsFunc(printings, func(f matcher.Finish) bool { return !f.Foil })
		indexed.plainPromo = !slices.ContainsFunc(printings, func(f matcher.Finish) bool { return f.Foil })
	}
	if run, known := runs[indexed.run]; known {
		indexed.runFrom, indexed.runTo = run[0], run[1]
	}
	l.cards = append(l.cards, indexed)
	l.byForm[indexed.form] = append(l.byForm[indexed.form], indexed)
	if indexed.form != number {
		l.byForm[number] = append(l.byForm[number], indexed)
	}
	if indexed.digits != "" {
		l.byDigits[indexed.digits] = append(l.byDigits[indexed.digits], indexed)
	}
	return indexed
}

// listed answers the word list with each Distributions, PromoSourceTags and
// ParticipationCopies entry the catalog does not bear out left out, and a
// problem for each: a product that is no promotion the catalog sells, a
// promotion source's product of another source or a source naming no one
// expansion, and a distribution its catalog source or outside source does not
// bear out (bearsOut). A PromoSourceTags tag no label names, or a
// distribution stating two sources, is an error of the list itself.
func (l *Lorcana) listed(vocabulary lorcanaWords) (lorcanaWords, []string, error) {
	sold := map[int64]*lorcanaCard{}
	for _, indexed := range l.cards {
		if indexed.promoSet && indexed.product != 0 {
			sold[indexed.product] = indexed
		}
	}
	unsold := func(products []int64) int64 {
		for _, product := range products {
			if sold[product] == nil {
				return product
			}
		}
		return 0
	}
	var problems []string
	kept := vocabulary
	kept.ParticipationCopies = slices.DeleteFunc(slices.Clone(vocabulary.ParticipationCopies),
		func(copied lorcanaParticipationCopy) bool {
			if sold[copied.Product] != nil {
				return false
			}
			problems = append(problems, fmt.Sprintf("data/lorcana_words.json: participation copy %d is no "+
				"promotion of the catalog: not read", copied.Product))
			return true
		})
	for _, source := range vocabulary.PromoSourceTags {
		named := slices.ContainsFunc(l.labels,
			func(label lorcanaLabel) bool { return slices.Contains(label.tags, source.Tag) })
		if !named {
			return kept, nil, fmt.Errorf("data/lorcana_words.json: no label names the promo source tag %q", source.Tag)
		}
	}
	kept.PromoSourceTags = slices.DeleteFunc(slices.Clone(vocabulary.PromoSourceTags),
		func(source lorcanaPromoSource) bool {
			problem := l.sourceProblem(source, sold, unsold(source.Products))
			if problem == "" {
				return false
			}
			problems = append(problems, fmt.Sprintf("data/lorcana_words.json: promo source %q: %s: not read",
				source.Source, problem))
			return true
		})
	for _, distribution := range vocabulary.Distributions {
		if distribution.CatalogSource != "" && distribution.Source != "" {
			return kept, nil, fmt.Errorf("data/lorcana_words.json: distribution %q states both a catalog "+
				"source and an outside one", distribution.Phrases)
		}
	}
	kept.Distributions = slices.DeleteFunc(slices.Clone(vocabulary.Distributions),
		func(distribution lorcanaDistribution) bool {
			problem := ""
			product := unsold(distribution.Products)
			if product != 0 {
				problem = fmt.Sprintf("product %d is no promotion of the catalog", product)
			} else {
				problem = l.bearsOut(distribution, sold)
			}
			if problem == "" {
				return false
			}
			problems = append(problems, fmt.Sprintf("data/lorcana_words.json: distribution %q: %s: not read",
				distribution.Phrases, problem))
			return true
		})
	return kept, problems, nil
}

// sourceProblem answers what in the catalog does not bear out a
// PromoSourceTags entry, unsold being its first product the catalog does not
// sell (0 for none): such a product, one of another promotion source, or a
// source naming no one expansion; "" for none.
func (l *Lorcana) sourceProblem(source lorcanaPromoSource, sold map[int64]*lorcanaCard, unsold int64) string {
	if unsold != 0 {
		return fmt.Sprintf("product %d is no promotion of the catalog", unsold)
	}
	for _, product := range source.Products {
		if sold[product].card.PromoSource != source.Source {
			return fmt.Sprintf("product %d's promotion source is %q", product, sold[product].card.PromoSource)
		}
	}
	named := l.sourceExpansions(source.Source)
	if len(named) != 1 {
		return fmt.Sprintf("it names the expansions %q", named)
	}
	return ""
}

// bearsOut answers what does not bear out a distribution whose products the
// catalog sells: a product whose promotion source does not hold its
// CatalogSource, or, where it states an outside Source, a product that is not
// the catalog's one promotion of its name; "" for none.
func (l *Lorcana) bearsOut(distribution lorcanaDistribution, sold map[int64]*lorcanaCard) string {
	for _, product := range distribution.Products {
		listed := sold[product]
		switch {
		case distribution.CatalogSource != "":
			if !hasPhrase(l.spell(listed.card.PromoSource), l.spell(distribution.CatalogSource)) {
				return fmt.Sprintf("product %d's promotion source %q does not hold %q",
					product, listed.card.PromoSource, distribution.CatalogSource)
			}
		case distribution.Source != "":
			for other, indexed := range sold {
				if other != product && indexed.card.Name == listed.card.Name {
					return fmt.Sprintf("product %d is not the only promotion of its name: %d is %q too",
						product, other, listed.card.Name)
				}
			}
		}
	}
	return ""
}

// sourceExpansions answers the codes of the expansions a promotion source
// names.
func (l *Lorcana) sourceExpansions(source string) []string {
	var named []string
	for _, code := range l.setCodes {
		if l.setPhrases.named(l.spell(source), code) != "" {
			named = append(named, code)
		}
	}
	return named
}

// addSourceSets gives each PromoSourceTags product the expansion its source
// names, of the sources naming one (listed leaves out the others).
func (l *Lorcana) addSourceSets(vocabulary lorcanaWords) {
	expansions := map[int64]string{}
	for _, source := range vocabulary.PromoSourceTags {
		named := l.sourceExpansions(source.Source)
		if len(named) != 1 {
			continue
		}
		for _, product := range source.Products {
			expansions[product] = named[0]
		}
	}
	for _, indexed := range l.cards {
		if indexed.promoSet {
			indexed.sourceSet = expansions[indexed.product]
		}
	}
}

// CatalogProblems answers the entries of the word list the catalog does not
// bear out (listed), each not read; none if all is well.
func (l *Lorcana) CatalogProblems() []string {
	return l.problems
}

// addParticipation tags as participant the copies of ParticipationCopies and
// the plain promotions whose prize is a foil of the same name in the same run
// (6/C2 Elsa beside 2/C2); copies of two runs are never paired.
func (l *Lorcana) addParticipation() {
	participant := func(c *lorcanaCard) bool { return slices.Contains(c.tags, l.participantTag) }
	for _, listed := range l.cards {
		if l.participation[listed.product] && !participant(listed) {
			listed.tags = append(listed.tags, l.participantTag)
		}
	}
	for _, plain := range l.cards {
		if !plain.promoSet || plain.card.SetTotal == "" || participant(plain) ||
			slices.ContainsFunc(printingsOf(plain.card), func(f matcher.Finish) bool { return f.Foil }) {
			continue
		}
		prized := slices.ContainsFunc(l.cards, func(prize *lorcanaCard) bool {
			same := prize.product != plain.product && prize.name == plain.name && prize.run == plain.run
			return same && !participant(prize) &&
				slices.ContainsFunc(printingsOf(prize.card), func(f matcher.Finish) bool { return f.Foil })
		})
		if prized {
			plain.tags = append(plain.tags, l.participantTag)
		}
	}
}

// lorcanaNumber spells a card number as the matcher compares it: lower
// case, letters and digits only, its padding zeros dropped ("01D23" is
// "1d23", "5/P3" is "5p3", "000" is "0").
func lorcanaNumber(number string) string {
	spelled := matcher.PromoTypeSlug(number)
	trimmed := strings.TrimLeft(spelled, "0")
	if spelled != "" && (trimmed == "" || trimmed[0] < '0' || trimmed[0] > '9') {
		trimmed = "0" + trimmed
	}
	return trimmed
}

// number spells a number a row carries as the matcher compares it
// (lorcanaNumber), a set's size it is written over left off ("42" of
// "42/204").
func (l *Lorcana) number(number string) string {
	cut, size, found := strings.Cut(number, "/")
	if found && l.totals[size] {
		number = cut
	}
	return lorcanaNumber(number)
}

// sameNumber reports whether two numbers a row carries are one: equal as
// compared, equal once a run is taken off either ("24B" of "24B/P2"), or
// one of them the other's digits alone ("5" of "5/P3", "24" of "24B").
func (l *Lorcana) sameNumber(a, b string) bool {
	a, b = l.number(a), l.number(b)
	if a == b || l.withoutRun(a) == l.withoutRun(b) {
		return true
	}
	if !digitsOnly(a) && !digitsOnly(b) {
		return false
	}
	return reLeadingDigits.FindString(a) == reLeadingDigits.FindString(b)
}

// withoutRun answers a number as compared without the run a promotion set
// prints it over ("24b" of "24bp2"), the number itself where it ends with
// none.
func (l *Lorcana) withoutRun(number string) string {
	for _, run := range l.runs {
		cut, found := strings.CutSuffix(number, run)
		if found && cut != "" && digitsOnly(cut[:1]) {
			return cut
		}
	}
	return number
}

// Match finds the product and printing a row's title names. A title naming a
// language other than English is refused for it, whatever else refuses it,
// unless the catalog sells the product in that language.
func (l *Lorcana) Match(row Row) Verdict {
	return run(l, row)
}

// screen takes the label's language prefix (unprefixed) and the serial
// numbers (readsSerial) out, reads the language from a word or the prefix,
// and leaves a catalog name holding a reject or oddity word (guarded) out.
func (l *Lorcana) screen(row Row) screening {
	title, prefixed := l.unprefixed(row.Title)
	printRun := ""
	title, serial := l.cutSerials(title, l.readsSerial(&printRun))
	whole := l.spell(title)
	language := l.languageOf(whole)
	if language == "" && prefixed != languageEnglish {
		language = prefixed
	}
	unguarded := whole
	unguarded = withoutEach(unguarded, l.guarded)
	return screening{title: title, serial: serial, whole: unguarded, screened: unguarded, language: language,
		extra: lorcanaReading{printRun: printRun, prefixed: prefixed}}
}

// readTitle spells the body and the words after the grade, a serial number
// as the serial word, and carries the reading resolve reads, a star on
// either number included.
func (l *Lorcana) readTitle(reading *titleReading) {
	parsed := reading.parsed
	read := lorcanaReadingOf(reading)
	read.body = l.readBody(parsed.Body, l.grades.tailWords(parsed.Tail, parsed.Score, reading.slab.Grade))
	if reading.serial {
		read.body += " " + l.serialWord
	}
	read.years, read.language = reading.years, reading.language
	read.starred = l.starredNumber.MatchString(reading.title) ||
		strings.ContainsAny(reading.row.Number, strings.Join(l.stars, ""))
	reading.body, reading.extra = read.body, read
	reading.titled, reading.stated = parsed.Number, readNumber(l.unstarred(reading.row.Number))
}

// serialNumbered reports whether a product carries a serial-numbered tag.
func (l *Lorcana) serialNumbered(candidate *lorcanaCard) bool {
	return slices.ContainsFunc(candidate.card.PromoTypes, func(tag string) bool {
		return slices.Contains(l.serialTags, tag)
	})
}

// lorcanaReadingOf answers the reading screen and readTitle carried.
func lorcanaReadingOf(reading *titleReading) lorcanaReading {
	read, ok := reading.extra.(lorcanaReading)
	if !ok {
		return lorcanaReading{}
	}
	return read
}

// pickNumber reads the house's number where the title's is missing or names
// no card, unless the house's only drops the title's run ("33" of "#33P5");
// a title number of another card disagrees with the stated one.
func (l *Lorcana) pickNumber(reading *titleReading) numberPick {
	titled, stated := reading.titled, reading.stated
	switch {
	case titled == "":
		return pickStated(reading)
	case stated != "" && len(l.pool(titled)) == 0 && !l.narrower(titled, stated):
		return pickStated(reading)
	case stated != "" && !l.sameNumber(titled, stated):
		return disagreeing(titled, true)
	}
	return pickTitled(reading)
}

func (l *Lorcana) resolveNumber(number string, _ bool, reading *titleReading) Verdict {
	return l.resolve(reading.slab, number, lorcanaReadingOf(reading))
}

// unstarred takes the star glyphs out of a number a house states ("37★").
func (l *Lorcana) unstarred(number string) string {
	for _, star := range l.stars {
		number = strings.ReplaceAll(number, star, "")
	}
	return number
}

// narrower reports whether the title's number carries letters beyond the
// stated number's digits ("33P5" of "33"): the stated one is the title's
// cut short, never another reading of it.
func (l *Lorcana) narrower(titled, stated string) bool {
	titled, stated = l.number(titled), l.number(stated)
	return !digitsOnly(titled) && digitsOnly(stated) && reLeadingDigits.FindString(titled) == stated
}

// unprefixed takes a grading label's language prefix out of a title ("De
// 1-The First Chapter", "Fr P3-Promo") and answers the language it names,
// "" for none.
func (l *Lorcana) unprefixed(title string) (string, string) {
	found := l.prefix.FindStringSubmatchIndex(title)
	if found == nil {
		return title, ""
	}
	return title[:found[0]] + " " + title[found[1]:], l.prefixes[strings.ToLower(title[found[2]:found[3]])]
}

// languageOf answers the language other than English a title names, by a
// language word or by a label of a language ("CS Exclusive"), "" for none.
func (l *Lorcana) languageOf(whole string) string {
	for _, label := range l.labels {
		if label.language != "" && hasPhrase(whole, label.phrase) {
			return label.language
		}
	}
	return languageAmong(whole, l.languagePhrases, l.languages)
}

// readsSerial reads a fraction over a run a set prints its numbers over
// ("12/204") as the card's number, not a serial, and one over a print run
// (PrintRuns) as that run: cut out and kept in printRun, never a serial.
func (l *Lorcana) readsSerial(printRun *string) serialVeto {
	return func(_, number, run string, serial bool) serialRead {
		switch {
		case l.totals[run]:
			return fractionStays
		case number == "" && l.isPrintRun(run):
			*printRun = run
			return fractionCut
		case serial:
			return serialCut
		}
		return fractionStays
	}
}

// isPrintRun reports whether a run is a print run of a run (PrintRuns).
func (l *Lorcana) isPrintRun(run string) bool {
	for _, printed := range l.printRuns {
		if slices.Contains(printed, run) {
			return true
		}
	}
	return false
}

// readBody spells a title's body and the words of its tail for comparison,
// its "#number" taken out.
func (l *Lorcana) readBody(body, tail string) string {
	return strings.TrimSpace(l.spell(reNumber.ReplaceAllString(body, " ")) + " " + l.spell(tail))
}

// pool answers the products with a number, whatever their name: under its
// number with or without its run, or under its digits for a number of
// digits alone.
func (l *Lorcana) pool(number string) []*lorcanaCard {
	key := l.number(number)
	if digitsOnly(key) {
		return l.byDigits[key]
	}
	return l.byForm[key]
}

// names reports whether a title's body names a product by its character,
// and whether it also spells its version (versionIn).
func (l *Lorcana) names(body string, candidate *lorcanaCard) (named, whole bool) {
	if !hasPhrase(body, candidate.character) {
		return false, false
	}
	return true, l.versionIn(body, candidate.version) != ""
}

// versionIn answers the version a text spells, whole or by an opening of at
// least lorcanaVersionOpening words of weight ("High Sultan" of "High Sultan
// of Lorcana", not "Lord Of"); "" for none.
func (l *Lorcana) versionIn(text, version string) string {
	if version == "" {
		return ""
	}
	fields := strings.Fields(version)
	for length := len(fields); length > 0; length-- {
		weighty := len(slices.DeleteFunc(slices.Clone(fields[:length]),
			func(word string) bool { return l.fillers[word] }))
		if length < len(fields) && weighty < lorcanaVersionOpening {
			continue
		}
		opening := strings.Join(fields[:length], " ")
		if hasPhrase(text, opening) {
			return opening
		}
	}
	return ""
}

// named answers the products a number and a title's body name: those with
// the number whose character the body spells, the products whose version it
// also spells winning over those whose it does not.
func (l *Lorcana) named(number, body string) []*lorcanaCard {
	var spelled, wholly []*lorcanaCard
	for _, candidate := range l.pool(number) {
		named, whole := l.names(body, candidate)
		if !named {
			continue
		}
		spelled = append(spelled, candidate)
		if whole {
			wholly = append(wholly, candidate)
		}
	}
	if len(wholly) > 0 {
		return wholly
	}
	return spelled
}

// uncarried reports whether the title names a label that no product with
// its number and name carries: a copy the catalog does not sell as a product
// of its own, a serial-numbered prize, an oversized card.
func (l *Lorcana) uncarried(named []*lorcanaCard, body string) bool {
	rest := body
	for _, candidate := range named {
		rest = without(rest, candidate.name)
		rest = without(without(rest, candidate.character), l.versionIn(rest, candidate.version))
	}
	for _, label := range l.labels {
		if !hasPhrase(rest, label.phrase) || len(label.tags) == 0 {
			continue
		}
		rest = without(rest, label.phrase)
		carried := slices.ContainsFunc(named, func(candidate *lorcanaCard) bool { return l.carries(candidate, label) })
		if !carried {
			return true
		}
	}
	return false
}

// carriesAny reports whether a product carries one of the tags given.
func carriesAny(candidate *lorcanaCard, tags []string) bool {
	return slices.ContainsFunc(tags, func(tag string) bool { return slices.Contains(candidate.tags, tag) })
}

// carries reports whether a product is one a label names: it carries one of
// the label's tags, is of one of its runs, or is a promotion sold plain and
// in foil, whose plain printing a participation label names.
func (l *Lorcana) carries(candidate *lorcanaCard, label lorcanaLabel) bool {
	return carriesAny(candidate, label.tags) || slices.Contains(label.runs, candidate.run) ||
		candidate.splitPrize && slices.Contains(label.tags, l.participantTag)
}

// ruledOut reports whether a label rules a product out: it carries a "not"
// tag of the label, or the label is a placing and the product a promotion
// sold in no foil, as every prize is a foil (24B/P2, 2/C2).
func (l *Lorcana) ruledOut(candidate *lorcanaCard, label lorcanaLabel) bool {
	return carriesAny(candidate, label.not) || candidate.plainPromo && slices.Contains(label.not, l.participantTag)
}

// inNamedSet answers the products whose set the title names, with the phrase
// ("" for a label): a promotion also by its label or Distributions, a card
// named after its set by its name; a set inside another's name loses to it.
func (l *Lorcana) inNamedSet(named []*lorcanaCard, body string) map[*lorcanaCard]string {
	spelled := map[*lorcanaCard]string{}
	for _, candidate := range named {
		// Only a version written whole is taken out first: its opening
		// words may be a set's name ("Treasure Mountain - Azurite Sea
		// Island" in Azurite Sea).
		rest := without(without(body, candidate.character), candidate.version)
		phrase := l.setPhrases.named(rest, candidate.set)
		switch {
		case phrase != "":
			spelled[candidate] = phrase
		case candidate.promoSet && (l.labelled(rest, candidate) || l.distributed(rest, candidate)):
			spelled[candidate] = ""
		case l.setPhrases.named(candidate.name, candidate.set) == candidate.name:
			spelled[candidate] = candidate.name
		}
	}
	// "Promo" names the catalog's promotion set and any promotion: a title
	// naming another promotion set by its own phrase is of that set (an
	// expansion's name beside "Promo" is the promotion's wording: unpromoted).
	for candidate, phrase := range spelled {
		if !l.promoWord(phrase) || l.labelled(body, candidate) || l.distributed(body, candidate) {
			continue
		}
		for other, longer := range spelled {
			if other.set != candidate.set && other.promoSet && !l.promoWord(longer) && longer != "" {
				delete(spelled, candidate)
				break
			}
		}
	}
	out := map[*lorcanaCard]string{}
	for candidate, phrase := range spelled {
		if !insideOther(spelled, candidate) {
			out[candidate] = phrase
		}
	}
	return out
}

// promoWord reports whether a set phrase is one of the words a promotion's
// title carries beside its set (PromoDescriptions): "Promo", "Expo", "Set".
func (l *Lorcana) promoWord(phrase string) bool {
	return phrase != "" && slices.Contains(l.promoWords, phrase)
}

// labelled reports whether a text spells a label the product carries.
func (l *Lorcana) labelled(text string, candidate *lorcanaCard) bool {
	return slices.ContainsFunc(l.labels, func(label lorcanaLabel) bool {
		return len(label.tags) > 0 && hasPhrase(text, label.phrase) && l.carries(candidate, label) &&
			!l.ruledOut(candidate, label)
	})
}

// distributed reports whether a text spells a way the product was handed
// out (Distributions).
func (l *Lorcana) distributed(text string, candidate *lorcanaCard) bool {
	return slices.ContainsFunc(l.distributions[candidate.product],
		func(phrase string) bool { return hasPhrase(text, phrase) })
}

// ofYear reports whether a product fits a row's years: an expansion within
// lorcanaYearsApart, a promotion within its run's years; an undated row and
// a promotion of no known run fit any.
func (l *Lorcana) ofYear(candidate *lorcanaCard, years yearSpan) bool {
	switch {
	case candidate.runFrom != 0:
		return years.from == 0 || (years.to >= candidate.runFrom && years.from <= candidate.runTo)
	case candidate.promoSet:
		return true
	}
	return candidate.setYear == 0 || years.near(candidate.setYear, lorcanaYearsApart)
}

// resolve finds the product and printing a number and a title's reading
// name: the name, label, set, year, tag, leftover-words and printing gates,
// then the site's own resolution.
func (l *Lorcana) resolve(verdict Verdict, number string, reading lorcanaReading) Verdict {
	if number == "" {
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	named := l.named(number, reading.body)
	if len(named) == 0 {
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	if l.uncarried(named, reading.body) {
		plain, serial := l.unserialled(reading.body)
		if !serial {
			return answer(verdict, Rejected, ReasonVariant)
		}
		// A serial on a product sold with none names that product's serial copy.
		reading.body = plain
		return serialCopy(l.resolve(verdict, number, reading), true)
	}
	inSet := l.inNamedSet(named, reading.body)
	if len(inSet) == 0 {
		return answer(verdict, Rejected, ReasonNoSetOverlap)
	}
	verdict.Method, verdict.Score = methodNumberNameSet, 1
	var group []*lorcanaCard
	for candidate := range inSet {
		if l.ofYear(candidate, reading.years) {
			group = append(group, candidate)
		}
	}
	slices.SortFunc(group, func(a, b *lorcanaCard) int { return strings.Compare(a.card.UUID, b.card.UUID) })
	if len(group) == 0 {
		return ambiguous(verdict, ReasonYear, productsOf(slices.Collect(maps.Keys(inSet))))
	}
	if reading.starred {
		// A starred number names the twin, never the plain card.
		group = slices.DeleteFunc(group, func(candidate *lorcanaCard) bool { return !candidate.twin })
		if len(group) == 0 {
			return answer(verdict, Unmatched, ReasonNoCard)
		}
	}
	key := l.number(number)
	if digitsOnly(key) && l.severalNumbers(group) {
		// Digits alone name a card only where one card of the set has them
		// and the name: D23 holds Mickey Mouse as 1/P1 and as 1/D23.
		return ambiguous(verdict, ReasonSeveralCards, productsOf(group))
	}
	var kept, clean []*lorcanaCard
	for _, candidate := range group {
		rest := l.rest(candidate, reading.body)
		if !l.titled(candidate, rest, group, reading, key) {
			continue
		}
		kept = append(kept, candidate)
		left := l.unexplained(candidate, rest, reading)
		if len(left.words) == 0 {
			clean = append(clean, candidate)
		}
	}
	others := l.otherRuns(clean, named, reading, key)
	if len(others) > 0 {
		// A number shared by two runs, on a title dated to no year, is
		// either run's.
		return ambiguous(verdict, ReasonSeveralCards, productsOf(slices.Concat(clean, others)))
	}
	if len(clean) == 2 && l.twins(clean[0], clean[1]) {
		rivals := l.versionRivals(clean[0], named, inSet, reading)
		if len(rivals) > 0 {
			// A card and its twin are one version: another version of the
			// name is a rival to both.
			return ambiguous(verdict, ReasonSeveralCards, productsOf(slices.Concat(clean, rivals)))
		}
		return l.twinPrinted(verdict, clean, reading)
	}
	switch {
	case len(kept) == 0:
		return ambiguous(verdict, ReasonVariant, productsOf(group))
	case len(clean) > 1:
		return ambiguous(verdict, ReasonSeveralCards, productsOf(clean))
	case len(clean) == 0 && len(kept) > 1:
		return ambiguous(verdict, ReasonSeveralCards, productsOf(kept))
	case len(clean) == 0:
		return ambiguous(verdict, ReasonUnexplained, productsOf(kept))
	}
	chosen := clean[0]
	if chosen.product == 0 {
		// The title names a printing TCGplayer does not sell: there is no
		// product to file it under, and its siblings are other products.
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	if l.serialNumbered(chosen) {
		// A serial-numbered copy is priced by its serial, which the catalog
		// does not state.
		return ambiguous(verdict, ReasonVariant, []int64{chosen.product})
	}
	rivals := l.versionRivals(chosen, named, inSet, reading)
	if len(rivals) > 0 {
		// The title leaves the version silent, and another version of the
		// name fits its number and year: silence does not choose.
		return ambiguous(verdict, ReasonSeveralCards, productsOf(slices.Concat([]*lorcanaCard{chosen}, rivals)))
	}
	left := l.unexplained(chosen, l.rest(chosen, reading.body), reading)
	if !left.settled {
		return ambiguous(verdict, ReasonPrinting, []int64{chosen.product})
	}
	return l.printed(verdict, chosen, left)
}

// versionRivals answers, for a title not naming the chosen version, the other
// versions of its name and number it does not rule out: any one refuses it,
// reachable or not ("2024 Promo Mickey Mouse #1" has the D23 Tailor).
func (l *Lorcana) versionRivals(chosen *lorcanaCard, named []*lorcanaCard, inSet map[*lorcanaCard]string,
	reading lorcanaReading) []*lorcanaCard {
	if chosen.version == "" || hasPhrase(reading.body, chosen.version) {
		return nil
	}
	namedSets, specific := map[string]bool{}, false
	for candidate, phrase := range inSet {
		namedSets[candidate.set] = true
		specific = specific || phrase != "" && !l.promoWord(phrase)
	}
	var rivals []*lorcanaCard
	for _, other := range named {
		if other.version == chosen.version || other.card.Language != chosen.card.Language ||
			!l.ofYear(other, reading.years) || !(namedSets[other.set] || other.promoSet && !specific) {
			continue
		}
		ruledOut := slices.ContainsFunc(l.labels, func(label lorcanaLabel) bool {
			return hasPhrase(reading.body, label.phrase) &&
				(len(label.tags) > 0 && !l.carries(other, label) || l.ruledOut(other, label))
		})
		if !ruledOut {
			rivals = append(rivals, other)
		}
	}
	slices.SortFunc(rivals, func(a, b *lorcanaCard) int { return strings.Compare(a.card.UUID, b.card.UUID) })
	if l.versionIn(reading.body, chosen.version) != "" &&
		!slices.ContainsFunc(rivals,
			func(other *lorcanaCard) bool { return l.versionIn(reading.body, other.version) != "" }) {
		return nil
	}
	return rivals
}

// otherRuns answers, for an undated title numbered by digits alone, the
// promotions of another run the number and name also name (5/P1 of D23 and
// 5/P3 of a Maleficent #5); nil otherwise.
func (l *Lorcana) otherRuns(clean, named []*lorcanaCard, reading lorcanaReading, key string) []*lorcanaCard {
	if reading.years.from != 0 || !digitsOnly(key) {
		return nil
	}
	var others []*lorcanaCard
	for _, chosen := range clean {
		if !chosen.promoSet {
			continue
		}
		for _, other := range named {
			if other.promoSet && other.name == chosen.name && other.run != chosen.run &&
				!slices.Contains(clean, other) &&
				!slices.Contains(others, other) {
				others = append(others, other)
			}
		}
	}
	return others
}

// twins reports whether two products are one card's plain and foil, the
// foil sold by TCGplayer as a product of its own.
func (l *Lorcana) twins(a, b *lorcanaCard) bool {
	return a.set == b.set && a.plain == b.plain && a.name == b.name && a.twin != b.twin
}

// twinPrinted answers the verdict for a card whose foil is a product of its
// own: a foil word names the foil's product, a plain word the plain one, and
// silence neither.
func (l *Lorcana) twinPrinted(verdict Verdict, pair []*lorcanaCard, reading lorcanaReading) Verdict {
	plain, foil := pair[0], pair[1]
	if plain.twin {
		plain, foil = foil, plain
	}
	left := l.unexplained(plain, l.rest(plain, reading.body), reading)
	switch {
	case !left.settled:
	case left.printing == finishNormal:
		return l.printed(verdict, plain, left)
	case left.printing != "":
		return l.printed(verdict, foil, left)
	}
	return ambiguous(verdict, ReasonPrinting, productsOf(pair))
}

// severalNumbers reports whether the products given hold, in one set, more
// than one card number; a card and its twin are one number.
func (l *Lorcana) severalNumbers(cards []*lorcanaCard) bool {
	seen := map[string]string{}
	for _, candidate := range cards {
		number := candidate.plain + "/" + candidate.card.SetTotal
		other, found := seen[candidate.set]
		if found && other != number {
			return true
		}
		seen[candidate.set] = number
	}
	return false
}

// rest answers a title's body without the card's name, its character
// written again ("Stitch Collector's Gift Set Foil Stitch") and every phrase
// that names its set.
func (l *Lorcana) rest(candidate *lorcanaCard, body string) string {
	rest := without(body, candidate.name)
	if rest == body {
		rest = without(without(rest, candidate.character), l.versionIn(rest, candidate.version))
	}
	rest = withoutAll(rest, candidate.character)
	rest = withoutEach(rest, l.setPhrases[candidate.set])
	return rest
}

// titled reports whether the title names a product exactly: its labels, its
// NeverImplied tags (or ImpliedByRun), the tags setting it apart in group, its
// language and print run all named, treatments and set-wide tags aside.
func (l *Lorcana) titled(candidate *lorcanaCard, rest string, group []*lorcanaCard, reading lorcanaReading,
	key string) bool {
	if candidate.card.Language != languageEnglish && !l.namesLanguage(rest, candidate.card.Language) &&
		reading.prefixed != candidate.card.Language {
		// A product the catalog sells in another language is named only by a
		// title that says so.
		return false
	}
	if reading.language != "" && candidate.card.Language != reading.language {
		// A title naming a language, wherever the word stands, names only a
		// product of that language.
		return false
	}
	if reading.printRun != "" && !slices.Contains(l.printRuns[candidate.run], reading.printRun) {
		return false
	}
	covered, ruledOut := map[string]bool{}, map[string]bool{}
	for _, label := range l.labels {
		if label.language != "" && label.language == reading.prefixed && l.carries(candidate, label) {
			// A grading label's prefix names the language as its word does.
			for _, tag := range label.tags {
				covered[tag] = true
			}
		}
		if !hasPhrase(rest, label.phrase) {
			continue
		}
		rest = withoutAll(rest, label.phrase)
		if len(label.tags) > 0 && !l.carries(candidate, label) || l.ruledOut(candidate, label) {
			return false
		}
		for _, tag := range label.tags {
			covered[tag] = true
		}
		for _, tag := range label.not {
			ruledOut[tag] = true
		}
	}
	if l.namesPrize(rest) && !covered[l.participantTag] &&
		(slices.Contains(candidate.tags, l.participantTag) || candidate.plainPromo) {
		// A prize the title names beside no participation label is a
		// placing's: never the participation copy, nor a promotion sold in
		// no foil, which no placing's prize is.
		return false
	}
	for _, tag := range candidate.tags {
		byRun := l.impliedByRun[tag] && key == candidate.form && !digitsOnly(key)
		if l.neverImplied[tag] && !covered[tag] && !l.implied(candidate.set, tag) && !byRun {
			return false
		}
	}
	ofSet := slices.DeleteFunc(slices.Clone(group), func(other *lorcanaCard) bool { return other.set != candidate.set })
	apart := l.setApart(ofSet)
	addressed := !slices.ContainsFunc(apart, func(tag string) bool { return !covered[tag] && !ruledOut[tag] })
	ownNamed := slices.ContainsFunc(apart,
		func(tag string) bool { return covered[tag] && slices.Contains(candidate.tags, tag) })
	otherNamed := slices.ContainsFunc(apart,
		func(tag string) bool { return covered[tag] && !slices.Contains(candidate.tags, tag) })
	// Silence cannot choose between the copies a tag sets apart; a title
	// naming one copy's own tag and none of another's names that copy.
	return addressed || ownNamed && !otherNamed
}

// namesPrize reports whether a text, its labels taken out, carries a prize
// word (PrizeWords).
func (l *Lorcana) namesPrize(text string) bool {
	return slices.ContainsFunc(l.prizes, func(phrase string) bool { return hasPhrase(text, phrase) })
}

// implied reports whether a tag needs no naming on a product of a set: a
// treatment, or a tag every product of the set carries.
func (l *Lorcana) implied(set, tag string) bool {
	return l.treatments[tag] || l.setWide[set][tag]
}

// setApart answers the tags some of the products carry and others do not,
// treatments, set-wide tags and NeverImplied aside.
func (l *Lorcana) setApart(group []*lorcanaCard) []string {
	if len(group) < 2 {
		return nil
	}
	count := map[string]int{}
	for _, candidate := range group {
		for _, tag := range slices.Compact(slices.Sorted(slices.Values(candidate.tags))) {
			if !l.implied(candidate.set, tag) && !l.neverImplied[tag] {
				count[tag]++
			}
		}
	}
	var out []string
	for _, tag := range slices.Sorted(maps.Keys(count)) {
		if count[tag] < len(group) {
			out = append(out, tag)
		}
	}
	return out
}

// namesLanguage reports whether a text names a language by one of its words
// or by a label of that language.
func (l *Lorcana) namesLanguage(text, language string) bool {
	return spellsLanguage(text, l.languages, language) || slices.ContainsFunc(l.labels, func(label lorcanaLabel) bool {
		return label.language == language && hasPhrase(text, label.phrase)
	})
}

// unexplained answers what a body without the card's name and set says of the
// product and the words it leaves: labels, rarity, language, finish, harmless
// words, and on a promotion its descriptions, distributions and one expansion.
func (l *Lorcana) unexplained(candidate *lorcanaCard, rest string, reading lorcanaReading) lorcanaLeft {
	var left lorcanaLeft
	if candidate.promoSet {
		// A distribution's words are its own before a label's: the "EPCOT" of
		// "EPCOT Festival of the Arts".
		rest = withoutEach(rest, l.distributions[candidate.product])
	}
	for _, label := range l.labels {
		if !hasPhrase(rest, label.phrase) {
			continue
		}
		rest = withoutAll(rest, label.phrase)
		left.placed = left.placed || slices.Contains(label.not, l.participantTag)
		left.participation = left.participation || slices.Contains(label.tags, l.participantTag)
	}
	finishes := l.plainFinishes
	if l.chaseRarities[candidate.card.Rarity] || candidate.promoSet {
		finishes = l.chaseFinishes
	}
	var named []string
	for _, phrase := range finishes.longest {
		for hasPhrase(rest, phrase) {
			named = append(named, finishes.printings[phrase])
			rest = without(rest, phrase)
		}
	}
	for _, phrase := range l.foils {
		for hasPhrase(rest, phrase) {
			named = append(named, matcher.FinishFoil)
			rest = without(rest, phrase)
		}
	}
	slices.Sort(named)
	named = slices.Compact(named)
	left.settled = true
	switch {
	case len(named) == 1:
		left.printing = named[0]
	case len(named) == 2 && slices.Contains(named, matcher.FinishFoil) && named[0] != finishNormal:
		// "Rainbow Foil" and "Foil" in one title name the one foil.
		left.printing = slices.DeleteFunc(named, func(name string) bool { return name == matcher.FinishFoil })[0]
	case len(named) > 1:
		left.settled = false
	}
	rest = withoutWordsOf(rest, l.rarityPhrases, l.rarities, candidate.card.Rarity)
	rest = withoutWordsOf(rest, l.languagePhrases, l.languages, candidate.card.Language)
	if candidate.promoSet {
		rest = l.unpromoted(candidate, rest, reading.years)
	}
	rest = withoutEach(rest, l.harmless)
	left.words = slices.DeleteFunc(strings.Fields(rest), func(word string) bool { return word == gap })
	return left
}

// unpromoted takes out the promotion descriptions and the name of one
// expansion of the run's years, none after the row's ("Fabled" of a Fabled
// box topper); of a product of a promotion source, only the expansion that
// source names.
func (l *Lorcana) unpromoted(candidate *lorcanaCard, rest string, years yearSpan) string {
	rest = withoutEach(rest, l.promoWords)
	if candidate.runFrom == 0 {
		return rest
	}
	for _, code := range l.setCodes {
		year := l.setYears[code]
		if year < candidate.runFrom || year > candidate.runTo || years.from != 0 && year > years.to ||
			candidate.sourceSet != "" && code != candidate.sourceSet {
			continue
		}
		phrase := l.setPhrases.named(rest, code)
		if phrase == "" {
			continue
		}
		rest = withoutAll(rest, phrase)
		// Only one expansion's name is the promotion's.
		break
	}
	return rest
}

// printed answers the chosen product in the printing its finish words name,
// or its one printing, or the prize or participation printing a label names.
func (l *Lorcana) printed(verdict Verdict, chosen *lorcanaCard, left lorcanaLeft) Verdict {
	var options, foils []matcher.Finish
	all := printingsOf(chosen.card)
	plain := false
	for _, finish := range all {
		if finish.Foil {
			foils = append(foils, finish)
		} else {
			plain = true
		}
		printing := left.printing
		switch {
		case printing == matcher.FinishFoil && finish.Foil,
			printing != "" && finish.TCGplayer == printing,
			printing == "" && len(all) == 1,
			printing == "" && chosen.splitPrize && left.placed && !left.participation && finish.Foil,
			printing == "" && chosen.splitPrize && left.participation && !left.placed && !finish.Foil:
			options = append(options, finish)
		}
	}
	if len(options) == 0 && left.printing == l.oneFoil && !chosen.promoSet && plain && len(foils) == 1 {
		options = foils
	}
	if len(options) != 1 || chosen.splitPrize && left.printing != "" &&
		(left.placed && !options[0].Foil || left.participation && options[0].Foil) {
		// A placing beside the participation printing, or "Participation"
		// beside the prize's, says two things.
		return ambiguous(verdict, ReasonPrinting, []int64{chosen.product})
	}
	finish := options[0]
	return settle(l.backend, verdict, chosen.product, finish.TCGplayer, chosen.card.FoilUUIDs[finish.Slug])
}
