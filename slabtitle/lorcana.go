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
	// PrizeWords are promotion descriptions that name a prize: without a
	// participation label beside them they never name a participation copy
	// or a promotion sold in no foil. Fanatics' "Set Championship Prize" is
	// the foil top-8 copy. They settle no printing of a promotion sold plain
	// and in foil, whose plain participation copy was a prize too.
	PrizeWords []string `json:"prize_words"`
	// Distributions are the ways a promotion was handed out ("Box Topper",
	// "Ticket Purchase"), which the catalog keeps no tag for: each names, and
	// explains a word of, only the products listed for it.
	Distributions []struct {
		// Phrases are the house's words for the distribution.
		Phrases []string `json:"phrases"`
		// Products are the TCGplayer products handed out so.
		Products []int64 `json:"products"`
	} `json:"distributions"`
	// ParticipantTag is the tag of a participation copy: the matcher adds it
	// to a plain promotion whose prize copy is another product of its own
	// run, and to the copies ParticipationCopies lists.
	ParticipantTag string `json:"participant_tag"`
	// ParticipationCopies are the promotions the publisher states were
	// handed to every participant, which the catalog cannot tell from a
	// prize.
	ParticipationCopies []struct {
		// Product is the TCGplayer product.
		Product int64 `json:"product"`
		// Source is where the publisher says so.
		Source string `json:"source"`
	} `json:"participation_copies"`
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
	// SilentPlainGraders are the graders whose label states a foil, so that
	// a title naming no finish is the plain printing (evidence beside it).
	SilentPlainGraders []string `json:"silent_plain_graders"`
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
	// splitPrize is a promotion sold plain and in foil: its plain printing
	// is the participation copy, its foil the prize. plainPromo is a
	// promotion sold in no foil: no placing's prize.
	splitPrize, plainPromo bool
}

// lorcanaReading is what a row's title says beyond its number, as the gates
// read it.
type lorcanaReading struct {
	// body is the title's words, spelled for comparison.
	body string
	// years are the years the row is dated to.
	years yearSpan
	// language is the language other than English the title names.
	language string
	// grader is the slab's grader.
	grader string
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
	// backend is the catalog, and the site's own resolution of a match.
	backend *matcher.Backend
	// cards are the indexed products.
	cards []*lorcanaCard
	// byForm indexes the cards by their number with and without their run
	// ("33p3", "33"), byDigits by the number's digits alone ("33").
	byForm, byDigits map[string][]*lorcanaCard
	// setPhrases are the ways a title names each set, by code, longest
	// first; setYears the years the sets came out.
	setPhrases map[string][]string
	setYears   map[string]int
	// totals are the numeric runs a card prints its number over ("204"): a
	// fraction over one is a card number, never a serial. runs are the runs
	// of letters a promotion prints its number over, as compared ("p3"),
	// longest first.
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
	// treatments, neverImplied and impliedByRun are the tag kinds
	// (lorcanaWords); setWide are the tags every product of a set carries,
	// by set code: those say only what the set's name says.
	treatments, neverImplied, impliedByRun map[string]bool
	setWide                                map[string]map[string]bool
	// rarities, languages, printings and chasePrintings map a house's word,
	// spelled for comparison, to the catalog's rarity, language and
	// TCGplayer printing; chaseRarities are the rarities chasePrintings
	// apply to.
	rarities, languages, printings, chasePrintings map[string]string
	chaseRarities                                  map[string]bool
	// prefixes map a grading label's language code to its language, and
	// prefix finds one.
	prefixes map[string]string
	prefix   *regexp.Regexp
	// silentPlain are the graders whose silence is the plain printing.
	silentPlain map[string]bool
	// twinMark is the mark of a twin's number; oneFoil the printing a title
	// names the one foil of an expansion's card by (OneFoilPrinting).
	twinMark, oneFoil string
	// stars are the star glyphs, and starredNumber finds a title's starred
	// "#" number.
	stars         []string
	starredNumber *regexp.Regexp
	// participation are the products ParticipationCopies lists.
	participation map[int64]bool
	// foils name any foil printing; harmless describe any card; promoWords
	// describe any promotion; oddities name a copy the catalog never sells;
	// rejects name no single card.
	foils, harmless, promoWords, oddities, rejects []string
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
	// lots are the reject patterns, serials the serial number patterns,
	// and serialWord the word a serial number is read as.
	lots, serials []*regexp.Regexp
	serialWord    string
	// notNumbered are the words after which a "#" number is no card's.
	notNumbered []string
	// graderWords are the card names and label words that hold a grader's
	// name, as patterns.
	graderWords []*regexp.Regexp
	// grades are the grade words a title's tail is read without.
	grades gradeWords
}

// NewLorcana indexes the backend's cards by number, those TCGplayer does not
// sell included, and loads the reject phrases and word lists.
func NewLorcana(b *matcher.Backend) (*Lorcana, error) {
	l := &Lorcana{
		backend:        b,
		byForm:         map[string][]*lorcanaCard{},
		byDigits:       map[string][]*lorcanaCard{},
		setPhrases:     map[string][]string{},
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
		silentPlain:    map[string]bool{},
		distributions:  map[int64][]string{},
		printRuns:      map[string][]string{},
		participation:  map[int64]bool{},
	}
	var vocabulary lorcanaWords
	err := readData("data/lorcana_words.json", &vocabulary)
	if err != nil {
		return nil, err
	}
	for _, word := range vocabulary.DroppedWords {
		l.dropped[words(word)] = true
	}
	for _, word := range vocabulary.FillerWords {
		l.fillers[words(word)] = true
	}
	var rejects onePieceRejects
	err = readData("data/lorcana_rejects.json", &rejects)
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
	l.serialWord = l.spell(vocabulary.SerialWord)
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
	for _, label := range vocabulary.Labels {
		for _, phrase := range label.Phrases {
			l.labels = append(l.labels, lorcanaLabel{l.spell(phrase), label.Tags, label.Not, label.Runs, label.Language})
		}
	}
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
	for _, grader := range vocabulary.SilentPlainGraders {
		l.silentPlain[grader] = true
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
	l.guarded = slices.Sorted(maps.Keys(guarded))
	slices.SortStableFunc(l.guarded, func(a, b string) int { return len(b) - len(a) })
	for _, phrase := range slices.Sorted(maps.Keys(graderWords)) {
		pattern := `(?i)\b` + strings.Join(strings.Fields(phrase), `\W+`) + `\b`
		l.graderWords = append(l.graderWords, regexp.MustCompile(pattern))
	}
	return l, nil
}

// spell spells s the way the matcher compares it: by words, the dropped
// words left out.
func (l *Lorcana) spell(s string) string {
	return strings.Join(slices.DeleteFunc(strings.Fields(words(s)), func(word string) bool { return l.dropped[word] }), " ")
}

// phrases spells a data list for comparison, longest first.
func (l *Lorcana) phrases(list []string) []string {
	out := make([]string, 0, len(list))
	for _, phrase := range list {
		if spelled := l.spell(phrase); spelled != "" {
			out = append(out, spelled)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return slices.Compact(out)
}

// addSet lists the ways a title names a set: its name, its name without the
// label it opens with ("Deep Trouble" of "Illumineer's Quest: Deep
// Trouble"), its name without the game's words ("Promo Cards" of "Disney
// Lorcana Promo Cards"), and the set's words from the data (SetWords).
func (l *Lorcana) addSet(set *matcher.Set, setWords []string) {
	named := []string{l.spell(set.Name)}
	if own := reLorcanaSetLabel.ReplaceAllString(set.Name, ""); own != set.Name {
		named = append(named, l.spell(own))
	}
	for _, game := range l.games {
		if short := strings.TrimSpace(strings.TrimPrefix(named[0], game+" ")); short != named[0] && short != "" {
			named = append(named, short)
			break
		}
	}
	named = append(named, setWords...)
	slices.SortStableFunc(named, func(a, b string) int { return len(b) - len(a) })
	l.setPhrases[set.Code] = slices.Compact(named)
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
func (l *Lorcana) addCard(card *matcher.Card, code string, setYear int, promoSet bool, runs map[string][2]int) *lorcanaCard {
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

// addParticipation adds the participant tag to the copies the publisher
// states were every participant's (ParticipationCopies: 1/C1 Dragon Fire),
// and to the plain promotions whose prize is a foil product of the same name
// in the same run (6/C2 Elsa - Ice Maker beside 2/C2): participation copies
// the catalog tags only by their challenge. Copies of two runs are not read
// as one's prize and the other's participation: the catalog cannot say
// which is which.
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
			return prize.product != plain.product && prize.name == plain.name && prize.run == plain.run &&
				!participant(prize) && slices.ContainsFunc(printingsOf(prize.card), func(f matcher.Finish) bool { return f.Foil })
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
	if cut, size, found := strings.Cut(number, "/"); found && l.totals[size] {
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
		if cut, found := strings.CutSuffix(number, run); found && cut != "" && digitsOnly(cut[:1]) {
			return cut
		}
	}
	return number
}

// Match finds the product and printing a row's title names. A title that
// names another language than English is refused for it whatever else
// refuses it, unless the catalog sells the product it names in that
// language.
func (l *Lorcana) Match(row Row) Verdict {
	title, prefixed := l.unprefixed(row.Title)
	title, serial, printRun := l.unserialed(title)
	whole := l.spell(title)
	language := l.languageOf(whole)
	if language == "" && prefixed != languageEnglish {
		language = prefixed
	}
	refuse := func(reason string) Verdict {
		if language != "" {
			reason = ReasonLanguage
		}
		return Verdict{Status: Rejected, Reason: reason}
	}
	unguarded := whole
	for _, name := range l.guarded {
		for hasPhrase(unguarded, name) {
			unguarded = without(unguarded, name)
		}
	}
	if l.notACard(title, unguarded) {
		return refuse(ReasonNonSetProduct)
	}
	for _, phrase := range l.oddities {
		if hasPhrase(unguarded, phrase) {
			return refuse(ReasonVariant)
		}
	}
	parsed := l.parse(title)
	verdict, reason := readSlab(row, parsed)
	if reason != "" {
		return refuse(reason)
	}
	if l.grades.alters(unguarded) {
		// An altered card is not the card, whatever its grade.
		return refuse(ReasonVariant)
	}

	// The words after the grade are the title's as much as those before.
	reading := lorcanaReading{
		body:     l.readBody(parsed.Body, l.grades.tailWords(parsed.Tail, parsed.Score, verdict.Grade)),
		years:    yearsOf(row.Year, title),
		language: language,
		grader:   verdict.Grader,
		printRun: printRun,
	}
	if serial {
		reading.body += " " + l.serialWord
	}
	reading.prefixed = prefixed
	reading.starred = l.starredNumber.MatchString(title) || strings.ContainsAny(row.Number, strings.Join(l.stars, ""))
	titled, stated := parsed.Number, readNumber(l.unstarred(row.Number))
	number := titled
	switch {
	case titled == "":
		number = stated
	case stated != "" && len(l.pool(titled)) == 0 && !l.narrower(titled, stated):
		// The title carries a number that names no card at all: the
		// house's stated number is the one read, unless it only drops the
		// run the title's writes ("33" of "#33P5").
		number = stated
	case stated != "" && !l.sameNumber(titled, stated):
		verdict.Status, verdict.Reason = Ambiguous, ReasonNumberMismatch
		titledVerdict := l.resolve(verdict, titled, reading)
		statedVerdict := l.resolve(verdict, stated, reading)
		verdict.Candidates = candidatesOf(&titledVerdict, &statedVerdict)
		return l.inLanguage(verdict, language)
	}
	return l.inLanguage(l.resolve(verdict, number, reading), language)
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

// notACard reports whether a title, as written and spelled for comparison,
// is for something other than one card: sealed product, a lot of several
// cards, a filler card.
func (l *Lorcana) notACard(title, whole string) bool {
	for _, phrase := range l.rejects {
		if hasPhrase(whole, phrase) {
			return true
		}
	}
	spaced := reSpaces.ReplaceAllString(title, " ")
	for _, lot := range l.lots {
		if lot.MatchString(spaced) {
			return true
		}
	}
	return l.listsCards(title)
}

// listsCards reports whether a title carries two or more different numbers
// marked with "#": a lot of several cards. A number after a word in
// NotCardNumbersAfter is no card's.
func (l *Lorcana) listsCards(title string) bool {
	numbers := map[string]bool{}
	for _, found := range reNumber.FindAllStringSubmatchIndex(title, -1) {
		number := strings.TrimRight(title[found[2]:found[3]], ".-_/")
		if !strings.ContainsAny(number, "0123456789") {
			continue
		}
		before := strings.Fields(words(title[:found[0]]))
		if len(before) > 0 && slices.Contains(l.notNumbered, before[len(before)-1]) {
			continue
		}
		numbers[l.number(number)] = true
	}
	return len(numbers) > 1
}

// inLanguage answers a verdict for a title that names another language than
// English: a product the catalog sells in that language is the match, and
// anything else is the language's refusal.
func (l *Lorcana) inLanguage(verdict Verdict, language string) Verdict {
	if language == "" || verdict.Status == Matched {
		return verdict
	}
	return Verdict{Status: Rejected, Reason: ReasonLanguage, Grader: verdict.Grader, Grade: verdict.Grade, GradeLabel: verdict.GradeLabel}
}

// languageOf answers the language other than English a title names, by a
// language word or by a label of a language ("CS Exclusive"), "" for none.
func (l *Lorcana) languageOf(whole string) string {
	for _, label := range l.labels {
		if label.language != "" && hasPhrase(whole, label.phrase) {
			return label.language
		}
	}
	for _, phrase := range sortedLongestFirst(l.languages) {
		if l.languages[phrase] != languageEnglish && hasPhrase(whole, phrase) {
			return l.languages[phrase]
		}
	}
	return ""
}

// unserialed takes a serial number out of a title ("/900", "(#12/99)") and
// reports whether it carried one. A fraction over a run a set prints its
// numbers over ("12/204") is the card's number, not a serial; one over a
// print run (PrintRuns) is that run, answered apart.
func (l *Lorcana) unserialed(title string) (string, bool, string) {
	graded := len(title)
	if graders := reGrader.FindAllStringIndex(l.joinGraderWords(title), -1); len(graders) > 0 {
		graded = graders[len(graders)-1][0]
	}
	serial, printRun := false, ""
	for _, pattern := range l.serials {
		for _, found := range slices.Backward(pattern.FindAllStringSubmatchIndex(title, -1)) {
			number, run := "", title[found[4]:found[5]]
			if found[2] >= 0 {
				number = title[found[2]:found[3]]
			}
			switch {
			case l.totals[run]:
				continue
			case number == "" && l.isPrintRun(run):
				printRun = run
			case isSerial(number, run, found[0] >= graded):
				serial = true
			default:
				continue
			}
			title = title[:found[0]] + " " + title[found[1]:]
		}
	}
	return title, serial, printRun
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

// parse reads a title as Parse does, with the names and label words that
// hold a grader's name joined so the grader is not read out of them.
func (l *Lorcana) parse(title string) Parsed {
	return Parse(l.joinGraderWords(title))
}

// joinGraderWords joins the words of the names and labels that hold a
// grader's name (graderWords), so no grader is read out of them.
func (l *Lorcana) joinGraderWords(title string) string {
	for _, kind := range l.graderWords {
		title = kind.ReplaceAllStringFunc(title, func(found string) string {
			return strings.Join(strings.Fields(found), "-")
		})
	}
	return title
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

// versionIn answers the words of a version a text spells: the whole
// version, or its opening words where they hold at least
// lorcanaVersionOpening words of weight and are not the whole ("High
// Sultan" of "High Sultan of Lorcana", not "Lord Of" of "Lord of the
// Underworld"); "" for none.
func (l *Lorcana) versionIn(text, version string) string {
	if version == "" {
		return ""
	}
	fields := strings.Fields(version)
	for length := len(fields); length > 0; length-- {
		weighty := len(slices.DeleteFunc(slices.Clone(fields[:length]), func(word string) bool { return l.fillers[word] }))
		if length < len(fields) && weighty < lorcanaVersionOpening {
			continue
		}
		if opening := strings.Join(fields[:length], " "); hasPhrase(text, opening) {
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

// ruledOut reports whether a label rules a product out: it carries one of
// the label's "not" tags, or the label is a placing ("not" the participant)
// and the product a promotion sold in no foil, which no placing's prize is
// (the prizes are the foils: 24B/P2 beside 24A/P2, 2/C2 beside 6/C2).
func (l *Lorcana) ruledOut(candidate *lorcanaCard, label lorcanaLabel) bool {
	return carriesAny(candidate, label.not) || candidate.plainPromo && slices.Contains(label.not, l.participantTag)
}

// inNamedSet keeps the products whose set the title names, a set named
// inside another's name losing to it. A product of a promotion set is also
// named by a label it carries ("Store Championship") or by how it was
// handed out (Distributions), and a card named after its set
// ("Winterspell") by its name. It answers the phrase naming each, "" for a
// label.
func (l *Lorcana) inNamedSet(named []*lorcanaCard, body string) map[*lorcanaCard]string {
	spelled := map[*lorcanaCard]string{}
	for _, candidate := range named {
		// Only a version written whole is taken out first: its opening
		// words may be a set's name ("Treasure Mountain - Azurite Sea
		// Island" in Azurite Sea).
		rest := without(without(body, candidate.character), candidate.version)
		switch {
		case l.setNamed(rest, candidate.set) != "":
			spelled[candidate] = l.setNamed(rest, candidate.set)
		case candidate.promoSet && (l.labelled(rest, candidate) || l.distributed(rest, candidate)):
			spelled[candidate] = ""
		case l.setNamed(candidate.name, candidate.set) == candidate.name:
			spelled[candidate] = candidate.name
		}
	}
	// "Promo" names the catalog's promotion set, and any promotion: a title
	// that names another promotion set by a phrase of that set's own is of
	// that set. (An expansion's name beside "Promo" is a promotion's own
	// wording: "Promo Fabled Stitch", see unpromoted.)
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

// promoWord reports whether a set phrase is one of the words a promotion's
// title carries beside its set (PromoDescriptions): "Promo", "Expo", "Set".
func (l *Lorcana) promoWord(phrase string) bool {
	return phrase != "" && slices.Contains(l.promoWords, phrase)
}

// setNamed answers the phrase by which a text names a set, the longest it
// spells, "" when it names it by none.
func (l *Lorcana) setNamed(text, set string) string {
	for _, phrase := range l.setPhrases[set] {
		if hasPhrase(text, phrase) {
			return phrase
		}
	}
	return ""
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
	return slices.ContainsFunc(l.distributions[candidate.product], func(phrase string) bool { return hasPhrase(text, phrase) })
}

// ofYear reports whether a product fits the years a row is dated to: an
// expansion's within lorcanaYearsApart of them, a promotion's within the
// years its run was handed out in. A row dated to no year fits any, and so
// does a promotion of no known run: a promotion set's own date is only its
// first promotion's.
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
		verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
		return verdict
	}
	named := l.named(number, reading.body)
	if len(named) == 0 {
		verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
		return verdict
	}
	if l.uncarried(named, reading.body) {
		verdict.Status, verdict.Reason = Rejected, ReasonVariant
		return verdict
	}
	inSet := l.inNamedSet(named, reading.body)
	if len(inSet) == 0 {
		verdict.Status, verdict.Reason = Rejected, ReasonNoSetOverlap
		return verdict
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
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonYear, l.productsOf(slices.Collect(maps.Keys(inSet)))
		return verdict
	}
	if reading.starred {
		// A starred number names the twin, never the plain card.
		group = slices.DeleteFunc(group, func(candidate *lorcanaCard) bool { return !candidate.twin })
		if len(group) == 0 {
			verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
			return verdict
		}
	}
	key := l.number(number)
	if digitsOnly(key) && l.severalNumbers(group) {
		// Digits alone name a card only where one card of the set has them
		// and the name: D23 holds Mickey Mouse as 1/P1 and as 1/D23.
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonSeveralCards, l.productsOf(group)
		return verdict
	}
	var kept, clean []*lorcanaCard
	for _, candidate := range group {
		rest := l.rest(candidate, reading.body)
		if !l.titled(candidate, rest, group, reading, key) {
			continue
		}
		kept = append(kept, candidate)
		if left := l.unexplained(candidate, rest, reading); len(left.words) == 0 {
			clean = append(clean, candidate)
		}
	}
	if others := l.otherRuns(clean, named, reading, key); len(others) > 0 {
		// A number shared by two runs, on a title dated to no year, is
		// either run's.
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonSeveralCards, l.productsOf(slices.Concat(clean, others))
		return verdict
	}
	if len(clean) == 2 && l.twins(clean[0], clean[1]) {
		if rivals := l.versionRivals(clean[0], named, inSet, reading); len(rivals) > 0 {
			// A card and its twin are one version: another version of the
			// name is a rival to both.
			verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonSeveralCards, l.productsOf(slices.Concat(clean, rivals))
			return verdict
		}
		return l.twinPrinted(verdict, clean, reading)
	}
	switch {
	case len(kept) == 0:
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonVariant, l.productsOf(group)
		return verdict
	case len(clean) > 1:
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonSeveralCards, l.productsOf(clean)
		return verdict
	case len(clean) == 0 && len(kept) > 1:
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonSeveralCards, l.productsOf(kept)
		return verdict
	case len(clean) == 0:
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonUnexplained, l.productsOf(kept)
		return verdict
	}
	chosen := clean[0]
	if chosen.product == 0 {
		// The title names a printing TCGplayer does not sell: there is no
		// product to file it under, and its siblings are other products.
		verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
		return verdict
	}
	if rivals := l.versionRivals(chosen, named, inSet, reading); len(rivals) > 0 {
		// The title leaves the version silent, and another version of the
		// name fits its number and year: silence does not choose.
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonSeveralCards, l.productsOf(slices.Concat([]*lorcanaCard{chosen}, rivals))
		return verdict
	}
	left := l.unexplained(chosen, l.rest(chosen, reading.body), reading)
	if !left.settled {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonPrinting, []int64{chosen.product}
		return verdict
	}
	return l.printed(verdict, chosen, left, reading.grader)
}

// versionRivals answers the products of the chosen one's name, with the
// number the title reads, of another version that the title does not rule
// out, when the title does not name the chosen version: nil where it spells
// the version whole, or by an opening none of them has. A rival fits the
// title's years and is of a promotion set (any, or only those the title
// names by a phrase of their own) or of a set the title names; the copies the
// title would only fail to reach for want of naming their promotion count.
// A label the title spells that a rival does not carry rules it out.
//
// A rival counts even where the title could not have reached it: one that
// needs "Extended Art", a serial number, a print run or a language the title
// does not name. That is meant. A title silent on the version is refused
// while any other version of the name and number exists among the
// promotions, whatever else that rival would need named, because the reader
// of the title cannot tell which card the house holds: "2024 Promo Mickey
// Mouse #1" is refused although only the Prince fits a plain reading, as the
// D23 extended-art Tailor is also a 2024 promotion numbered 1.
//
// The year test is read from catalog titles (TestLorcanaSilenceDoesNotChooseAVersion);
// the language, set, label and opening tests, and the twin pair, from products
// made up in TestLorcanaVersionRivalsOfMadeUpProducts and
// TestLorcanaTwinsWithAnotherVersionAreRefused, as no catalog card reaches
// them: no promotion of a name and a number's run holds two versions, and no
// version has an opening that only it has among several.
func (l *Lorcana) versionRivals(chosen *lorcanaCard, named []*lorcanaCard, inSet map[*lorcanaCard]string, reading lorcanaReading) []*lorcanaCard {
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
		!slices.ContainsFunc(rivals, func(other *lorcanaCard) bool { return l.versionIn(reading.body, other.version) != "" }) {
		return nil
	}
	return rivals
}

// otherRuns answers, for a title dated to no year whose number is digits
// alone, the promotions of another run than a clean product's that the
// number and name also name ("Promo Maleficent Monstrous Dragon #5": 5/P1 of
// D23 and 5/P3 of the store championships); nil otherwise.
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
			if other.promoSet && other.name == chosen.name && other.run != chosen.run && !slices.Contains(clean, other) &&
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
// own: a foil word names the foil's product, a plain word, or the silence
// of a grader whose label states a foil, the plain one.
func (l *Lorcana) twinPrinted(verdict Verdict, pair []*lorcanaCard, reading lorcanaReading) Verdict {
	plain, foil := pair[0], pair[1]
	if plain.twin {
		plain, foil = foil, plain
	}
	left := l.unexplained(plain, l.rest(plain, reading.body), reading)
	switch {
	case !left.settled:
	case left.printing == finishNormal || left.printing == "" && l.silentPlain[reading.grader]:
		return l.printed(verdict, plain, left, reading.grader)
	case left.printing != "":
		return l.printed(verdict, foil, left, reading.grader)
	}
	verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonPrinting, l.productsOf(pair)
	return verdict
}

// severalNumbers reports whether the products given hold, in one set, more
// than one card number; a card and its twin are one number.
func (l *Lorcana) severalNumbers(cards []*lorcanaCard) bool {
	seen := map[string]string{}
	for _, candidate := range cards {
		number := candidate.plain + "/" + candidate.card.SetTotal
		if other, found := seen[candidate.set]; found && other != number {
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
	for hasPhrase(rest, candidate.character) {
		rest = without(rest, candidate.character)
	}
	for _, phrase := range l.setPhrases[candidate.set] {
		for hasPhrase(rest, phrase) {
			rest = without(rest, phrase)
		}
	}
	return rest
}

// titled reports whether the title names a product exactly: every label
// phrase it carries names the product and none of its tags is one the
// label rules out; every tag of the product a title must name
// (NeverImplied) is named, or named by a number written with its run
// (ImpliedByRun); the tags that set the product apart from the others of its
// set the title's number, set and name leave (group) are named or ruled out,
// or the title names one of the product's own and none of another's; a
// product in another language than English is one the title names the
// language of, by a word or a grading label's prefix; and a title carrying a print run names only a product of a
// run printed so. Treatments and the tags every product of its set carries
// need no naming. key is the title's number as compared.
func (l *Lorcana) titled(candidate *lorcanaCard, rest string, group []*lorcanaCard, reading lorcanaReading, key string) bool {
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
		for hasPhrase(rest, label.phrase) {
			rest = without(rest, label.phrase)
		}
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
	ownNamed := slices.ContainsFunc(apart, func(tag string) bool { return covered[tag] && slices.Contains(candidate.tags, tag) })
	otherNamed := slices.ContainsFunc(apart, func(tag string) bool { return covered[tag] && !slices.Contains(candidate.tags, tag) })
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

// setApart answers the tags some of the products given carry and others do
// not, treatments, set-wide tags and those a title must name aside (a
// product carrying one of those is already refused unless the title names
// it).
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
	for phrase, named := range l.languages {
		if named == language && hasPhrase(text, phrase) {
			return true
		}
	}
	return slices.ContainsFunc(l.labels, func(label lorcanaLabel) bool {
		return label.language == language && hasPhrase(text, label.phrase)
	})
}

// unexplained answers what the words of a title's body, without the card's
// name and set, say of the product and which of them it does not account
// for: its labels, its rarity, its language, a finish word (the chase
// finish words on a chase print or a promotion only), the harmless
// descriptions and, on a product of a promotion set, the promotion's
// descriptions and distributions and the name of one expansion that came out
// while its run was handed out.
func (l *Lorcana) unexplained(candidate *lorcanaCard, rest string, reading lorcanaReading) lorcanaLeft {
	var left lorcanaLeft
	if candidate.promoSet {
		// A distribution's words are its own before a label's: the "EPCOT" of
		// "EPCOT Festival of the Arts".
		for _, phrase := range l.distributions[candidate.product] {
			for hasPhrase(rest, phrase) {
				rest = without(rest, phrase)
			}
		}
	}
	for _, label := range l.labels {
		if !hasPhrase(rest, label.phrase) {
			continue
		}
		for hasPhrase(rest, label.phrase) {
			rest = without(rest, label.phrase)
		}
		left.placed = left.placed || slices.Contains(label.not, l.participantTag)
		left.participation = left.participation || slices.Contains(label.tags, l.participantTag)
	}
	finishes := maps.Clone(l.printings)
	if l.chaseRarities[candidate.card.Rarity] || candidate.promoSet {
		maps.Copy(finishes, l.chasePrintings)
	}
	var named []string
	for _, phrase := range sortedLongestFirst(finishes) {
		for hasPhrase(rest, phrase) {
			named = append(named, finishes[phrase])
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
	for _, phrase := range sortedLongestFirst(l.rarities) {
		if l.rarities[phrase] == candidate.card.Rarity {
			for hasPhrase(rest, phrase) {
				rest = without(rest, phrase)
			}
		}
	}
	for _, phrase := range sortedLongestFirst(l.languages) {
		if l.languages[phrase] == candidate.card.Language {
			for hasPhrase(rest, phrase) {
				rest = without(rest, phrase)
			}
		}
	}
	if candidate.promoSet {
		rest = l.unpromoted(candidate, rest, reading.years)
	}
	for _, phrase := range l.harmless {
		for hasPhrase(rest, phrase) {
			rest = without(rest, phrase)
		}
	}
	left.words = slices.DeleteFunc(strings.Fields(rest), func(word string) bool { return word == gap })
	return left
}

// unpromoted takes out of a text the words a promotion's title may carry
// beyond its set, labels and distributions: the promotion descriptions, and
// the name of one expansion that came out in the
// years the product's run was handed out and not after the row's years (the
// "Fabled" of a Fabled box topper).
func (l *Lorcana) unpromoted(candidate *lorcanaCard, rest string, years yearSpan) string {
	for _, phrase := range l.promoWords {
		for hasPhrase(rest, phrase) {
			rest = without(rest, phrase)
		}
	}
	if candidate.runFrom == 0 {
		return rest
	}
	for _, code := range slices.Sorted(maps.Keys(l.setPhrases)) {
		year := l.setYears[code]
		if year < candidate.runFrom || year > candidate.runTo || years.from != 0 && year > years.to {
			continue
		}
		phrase := l.setNamed(rest, code)
		if phrase == "" {
			continue
		}
		for hasPhrase(rest, phrase) {
			rest = without(rest, phrase)
		}
		// Only one expansion's name is the promotion's.
		break
	}
	return rest
}

// printed answers the verdict for the product chosen: the printing the
// title's finish words name; for a title that names none, the product's one
// printing, an expansion card's plain printing where the slab's grader
// states a foil (SilentPlainGraders), or a promotion's prize or
// participation printing as a label names it; resolved through the site's
// own call.
func (l *Lorcana) printed(verdict Verdict, chosen *lorcanaCard, left lorcanaLeft, grader string) Verdict {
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
			printing == "" && !chosen.promoSet && l.silentPlain[grader] && !finish.Foil,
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
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonPrinting, []int64{chosen.product}
		return verdict
	}
	finish := options[0]
	// The site resolves a stored match with this very call; a printing it
	// cannot resolve, or resolves to another printing, must not be stored.
	cardID, err := l.backend.Match(&matcher.InputCard{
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
func (l *Lorcana) productsOf(cards []*lorcanaCard) []int64 {
	var out []int64
	for _, candidate := range cards {
		if candidate.product != 0 && !slices.Contains(out, candidate.product) {
			out = append(out, candidate.product)
		}
	}
	slices.Sort(out)
	return out
}
