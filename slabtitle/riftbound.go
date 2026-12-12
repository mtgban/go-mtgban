package slabtitle

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/mtgban/go-mtgban/matcher"
)

// The Riftbound catalog numbers a card within its set alone ("66", "66a",
// "299*", "SP1", "R5b"), and the houses write that number after a "#",
// without the set's code: the set the title names completes it. One number
// holds several products: a set's card, its alternate art under a lettered
// number, its signed overnumbered copy under the starred one, and the
// organized-play promos (Release Event, Nexus Night, the Metal Best Of and
// Prize Wall copies) that reprint the card under its own number in the
// promotional set. The number, the set the title names, the card's name and
// the variant words pick the product; every word must be the product's,
// its set's, its variant's, its rarity's, its finish's or a harmless
// description.

const (
	// A set a title names came out within this many years of the title's.
	riftboundYearsApart = 1
	// The type a legend card carries: it is named by its epithet, and its
	// champion is one of its tags.
	riftboundLegend = "legend"
	// The star that marks a signed copy's number ("299*").
	riftboundStar = "*"
	// What parts a "Champion, Epithet" name.
	epithetSeparator = ", "
)

var (
	// A title's card number after its "#": the shared reNumber with the star
	// a signed copy's number ends with.
	reRiftboundNumber = regexp.MustCompile(`#\s?([0-9A-Za-z][0-9A-Za-z/_.-]*\*?)(?:/[0-9]+)?`)
	// A number the house states beside its title, star included.
	reRiftboundStated = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z/_.-]*\*?$`)
	// A number's letters before its digits, its first run of digits and what
	// follows: "t", "1", "a001" of "t1a001"; "", "66", "a" of "66a".
	reRiftboundKey = regexp.MustCompile(`^([a-z]*)([0-9]*)(.*)$`)
	// The digits a number ends with, and its star: the "001" of "t1a001".
	reTrailingDigits = regexp.MustCompile(`([0-9]+)(\*?)$`)
	// A star written apart from the number it follows ("#227 *",
	// "#227 (*)"), joined to it.
	reApartStar = regexp.MustCompile(`(#\s?[0-9A-Za-z][0-9A-Za-z_.-]*?)\s*(?:\(\s*\*\s*\)|\*)`)
	// The publisher's own code for a printing, "SFD-227*" of
	// "SFD-227*/221": the set's code and the number (the run after the
	// slash is cut first).
	rePublisherCode = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9]*(?:-[A-Za-z]+)?)-([0-9A-Za-z]+\s*\*?)$`)
	// A stated number with its star apart ("227 *", "227 (*)") or before it
	// ("*227").
	reStatedStarAfter  = regexp.MustCompile(`^(.*?[0-9A-Za-z])\s*(?:\(\s*\*\s*\)|\*)$`)
	reStatedStarBefore = regexp.MustCompile(`^\*\s*([0-9A-Za-z].*)$`)
)

// riftboundWords is data/riftbound_words.json.
type riftboundWords struct {
	// SetWords are words a title names a set by that its name does not
	// give, by set code: "Release Event" and "Nexus Night" name the
	// organized-play set, "Arcane Box Set" the promotional one.
	SetWords map[string][]string `json:"set_words"`
	// PromoWords name every promotional set ("Promo", "Tournament Promo"),
	// and are explained only on a promo.
	PromoWords []string `json:"promo_words"`
	// ProgramWords name an organized-play program ("Release Event", "Nexus
	// Night"). The catalog tags no copy by its program, so they explain no
	// product, though a set's words may hold them to name the set.
	ProgramWords []string `json:"program_words"`
	// ImpliedTags are tags every card of a set carries, by set code, which
	// a title naming the set need not spell: Secret Garden's cards are all
	// alternate arts.
	ImpliedTags map[string][]string `json:"implied_tags"`
	// StarGlyphs are the other ways a house writes the star of a signed
	// copy's number ("★", "＊"), read as "*".
	StarGlyphs []string `json:"star_glyphs"`
	// Articles are the words an epithet is also compared without: a house
	// writes "Daughter Of Void" for "Daughter of the Void".
	Articles []string `json:"articles"`
	// NumberAliases are, by set code, numbers a house writes for a product
	// the catalog files under another: the Arcane Box Set's Jinx is PR #202,
	// and the houses number it #202b with the box's other lettered cards.
	NumberAliases map[string]map[string]string `json:"number_aliases"`
	// NumberedWords are words a set's cards explain only where the title's
	// number carries the letters given: Vendetta's SP cards are the
	// "Crystal Rose" alternate arts, which the catalog does not tag.
	NumberedWords []struct {
		Set     string   `json:"set"`
		Letters string   `json:"letters"`
		Phrases []string `json:"phrases"`
	} `json:"numbered_words"`
	// NeverImplied are tags a title must name, whatever its number says.
	NeverImplied []string `json:"never_implied"`
	// IndependentStated are the houses whose stated number is their own,
	// not a copy of the title's, each with the reason: only theirs is
	// evidence that a copy is unsigned, or (with its star) signed.
	IndependentStated []struct {
		Source string `json:"source"`
		Reason string `json:"reason"`
	} `json:"independent_stated"`
	// OvernumberedTag is the tag a card numbered past its set's run carries,
	// and SignatureTag the one a starred number stands for.
	OvernumberedTag string `json:"overnumbered_tag"`
	SignatureTag    string `json:"signature_tag"`
	// Variants are the houses' words for the catalog's tags.
	Variants []struct {
		// Phrases are the words a title names the variant by.
		Phrases []string `json:"phrases"`
		// Tags are the catalog's tags for it: a product the phrase names
		// carries one of them.
		Tags []string `json:"tags"`
		// Covers are tags the phrase also accounts for on such a product:
		// every Prize Wall copy is a Metal one.
		Covers []string `json:"covers"`
	} `json:"variants"`
	// TagWords are words harmless on a product carrying a tag, by tag: the
	// event a Metal copy was a prize at.
	TagWords map[string][]string `json:"tag_words"`
	// SetHarmless are words harmless on a product of a set, by set code:
	// the cities the Worlds bundle's battlefields are named for.
	SetHarmless map[string][]string `json:"set_harmless"`
	// Rarities maps a house's rarity word to the catalog's rarity: it
	// explains a title's word only on a card of that rarity.
	Rarities map[string]string `json:"rarities"`
	// Languages maps a language word to the language the catalog states.
	Languages map[string]string `json:"languages"`
	// Printings maps a finish word to the TCGplayer printing it names.
	Printings map[string]string `json:"printings"`
	// HarmlessWords describe any card and make it no other product.
	HarmlessWords []string `json:"harmless_words"`
	// NotThePlainCard are words for a copy the catalog never sells as a
	// product of its own: a trial deck's sample, a signed card, an error.
	NotThePlainCard []string `json:"not_the_plain_card"`
	// SerialPatterns are regular expressions for a serial number ("/2025",
	// "943/2025"), which a title is read as saying SerialWord for.
	SerialPatterns []string `json:"serial_patterns"`
	SerialWord     string   `json:"serial_word"`
}

// riftboundVariant is one variant phrase, spelled by words.
type riftboundVariant struct {
	// phrase is the house's words, spelled by words.
	phrase string
	// tags are the catalog tags the phrase names, one of which a product it
	// names carries; covers are tags it also accounts for (Variants).
	tags, covers []string
}

// riftboundCard is one catalog product, indexed for title matching.
type riftboundCard struct {
	card *matcher.Card
	// set is the set's code, and setYear the year it came out.
	set     string
	setYear int
	// promo is whether the product is a promo: of a promotional set, or of
	// the catalog's promo rarity.
	promo bool
	// product is the TCGplayer product, 0 for a printing TCGplayer does not
	// sell: such a product can be named but never matched.
	product int64
	// key is the number as riftboundKey spells it ("66a", "299*", "t1a1").
	key string
	// name is the card's name as words; champions the champion names a title
	// may name it by, and epithets those it may add (its name's, a legend's,
	// the subtitle: addSubtitles), with and without articles.
	name                string
	champions, epithets []string
	// tags are the product's tags: the catalog's, those its set implies,
	// and the overnumbered tag for a number past the set's run.
	tags []string
	// impliedTags are the tags a title need not name: those its set
	// implies.
	impliedTags []string
	// pastRun is whether the number is past the set's run; unique whether
	// no other product of the set has the same number and name.
	pastRun, unique bool
	// overnumberedCopy is whether the catalog tags the product overnumbered,
	// by that tag or one a variant phrase covers (the copies a house signs),
	// not a number past the run tagged otherwise (an Ultimate rare).
	overnumberedCopy bool
}

// productID answers the TCGplayer product the card is sold under (sold).
func (c *riftboundCard) productID() int64 { return c.product }

// setCode answers the code of the set the card is of (ofSet).
func (c *riftboundCard) setCode() string { return c.set }

// Riftbound matches graded-card titles to the Riftbound catalog. No
// Riftbound name holds a grader's word ("Ace", "Tag"), so a title is split
// at its grader as it stands.
type Riftbound struct {
	// titleDefaults holds the rejects, lots, oddities, serial patterns and
	// grade words the run reads.
	titleDefaults
	// backend is the catalog, and the site's own resolution of a match.
	backend *matcher.Backend
	// problems are the reject phrases a set's name holds, each not read
	// (CatalogProblems).
	problems []string
	// byKey indexes the products by number (riftboundKey); byTrailing indexes
	// those numbered with letters before their digits ("T1A001") by the
	// digits they end with, which is all a title may write of them.
	byKey, byTrailing map[string][]*riftboundCard
	// setPhrases are the ways a title names each set, by code, longest first;
	// setExplains those that are no program word, and seasonPhrases the
	// non-promotional sets' a promo's title may name as its season.
	setPhrases, setExplains setWords
	seasonPhrases           []string
	// promoSets are the codes of the promotional sets; promoWords name them
	// all; programWords explain no product (ProgramWords).
	promoSets                []string
	promoWords, programWords []string
	// variants are the variant phrases, longest first.
	variants []riftboundVariant
	// neverImplied are the tags a title must name; overnumbered and
	// signature are the tags a number past its set's run and a star stand
	// for.
	neverImplied            []string
	overnumbered, signature string
	// tagWords and setHarmless are words harmless on a product carrying a
	// tag, or of a set.
	tagWords, setHarmless map[string][]string
	// rarities, languages and printings map a house's word, spelled by
	// words, to the catalog's rarity, language and TCGplayer printing.
	rarities, languages, printings map[string]string
	// rarityPhrases, languagePhrases and printingPhrases are their phrases,
	// longest first (longestKeys).
	rarityPhrases, languagePhrases, printingPhrases []string
	// harmless are words that describe any card.
	harmless []string
	// namesWithRejects are the card names, spelled by words, that hold a
	// reject or oddity word: taken out of a title before those are read.
	namesWithRejects []string
	// starGlyphs are read as the star; articles are dropped from an
	// epithet's second spelling.
	starGlyphs, articles []string
	// aliases are the number aliases by set code, spelled by riftboundKey,
	// and aliasSets their set codes, sorted.
	aliases   map[string]map[string]string
	aliasSets []string
	// numberedWords are the words explained by a set and a number's letters
	// (NumberedWords), spelled by words.
	numberedWords []riftboundNumberedWords
	// runs are the sizes the sets state for their runs, by set code: a
	// fraction over the run of a set the title names is a card number
	// written with its set's total ("#197/298"), not a serial.
	runs map[string]int
	// independent are the houses whose stated number is their own
	// (IndependentStated).
	independent map[string]bool
	// setOf is each product's set code.
	setOf map[int64]string
}

// riftboundNumberedWords is one NumberedWords entry, spelled by words.
type riftboundNumberedWords struct {
	set, letters string
	phrases      []string
}

// NewRiftbound indexes the backend's cards by number, those TCGplayer does
// not sell included, and loads the reject phrases and word lists.
func NewRiftbound(b *matcher.Backend) (*Riftbound, error) {
	r := &Riftbound{
		backend:     b,
		byKey:       map[string][]*riftboundCard{},
		byTrailing:  map[string][]*riftboundCard{},
		setPhrases:  setWords{},
		setExplains: setWords{},
		tagWords:    map[string][]string{},
		setHarmless: map[string][]string{},
		rarities:    map[string]string{},
		languages:   map[string]string{},
		printings:   map[string]string{},
		aliases:     map[string]map[string]string{},
		runs:        map[string]int{},
		independent: map[string]bool{},
		setOf:       map[int64]string{},
	}
	r.numberPattern = reRiftboundNumber
	r.cardKey = r.listKey
	var rejects rejectsFile
	err := readData("data/riftbound_rejects.json", &rejects)
	if err != nil {
		return nil, err
	}
	r.rejects = phrases(rejects.Phrases)
	r.notNumbered = phrases(rejects.NotCardNumbersAfter)
	r.lots, err = compileAll("data/riftbound_rejects.json", rejects.Patterns)
	if err != nil {
		return nil, err
	}
	var vocabulary riftboundWords
	err = readData("data/riftbound_words.json", &vocabulary)
	if err != nil {
		return nil, err
	}
	r.serials, err = compileAll("data/riftbound_words.json", vocabulary.SerialPatterns)
	if err != nil {
		return nil, err
	}
	r.serialWord = words(vocabulary.SerialWord)
	r.grades, err = readGradeWords()
	if err != nil {
		return nil, err
	}
	r.loadWords(vocabulary)

	championNames := r.championNames(b)
	for _, code := range b.GetAllSets() {
		set, err := b.GetSet(code)
		if err != nil {
			return nil, fmt.Errorf("set %s: %w", code, err)
		}
		r.addSet(set, phrases(vocabulary.SetWords[code]))
		if set.BaseSetSize > 0 {
			r.runs[set.Code] = set.BaseSetSize
		}
		setYear := 0
		if len(set.ReleaseDate) >= 4 {
			setYear, _ = strconv.Atoi(set.ReleaseDate[:4])
		}
		for i := range set.Cards {
			card := &set.Cards[i]
			r.addCard(card, set, setYear, vocabulary.ImpliedTags[code], championNames)
		}
	}
	r.addSubtitles()
	r.markUnique()
	r.rejects, r.problems, err = r.setRejects()
	if err != nil {
		return nil, err
	}
	r.namesWithRejects = r.rejectNames()
	slices.SortStableFunc(r.seasonPhrases, func(a, b string) int { return len(b) - len(a) })
	r.rarityPhrases, r.languagePhrases = longestKeys(r.rarities), longestKeys(r.languages)
	r.printingPhrases = longestKeys(r.printings)
	r.aliasSets = slices.Sorted(maps.Keys(r.aliases))
	return r, nil
}

// loadWords reads the word lists of data/riftbound_words.json into the
// matcher, spelled by words.
func (r *Riftbound) loadWords(vocabulary riftboundWords) {
	r.promoWords = phrases(vocabulary.PromoWords)
	r.programWords = phrases(vocabulary.ProgramWords)
	r.neverImplied = vocabulary.NeverImplied
	r.overnumbered, r.signature = vocabulary.OvernumberedTag, vocabulary.SignatureTag
	for _, variant := range vocabulary.Variants {
		for _, phrase := range variant.Phrases {
			r.variants = append(r.variants, riftboundVariant{words(phrase), variant.Tags, variant.Covers})
			if slices.Contains(variant.Phrases, vocabulary.SerialWord) {
				r.serialPhrases = append(r.serialPhrases, words(phrase))
			}
		}
	}
	r.serialPhrases = longestFirst(r.serialPhrases)
	slices.SortStableFunc(r.variants, func(a, b riftboundVariant) int { return len(b.phrase) - len(a.phrase) })
	for tag, list := range vocabulary.TagWords {
		r.tagWords[tag] = phrases(list)
	}
	for code, list := range vocabulary.SetHarmless {
		r.setHarmless[code] = phrases(list)
	}
	for phrase, rarity := range vocabulary.Rarities {
		r.rarities[words(phrase)] = matcher.RarityName(rarity)
	}
	for phrase, language := range vocabulary.Languages {
		r.languages[words(phrase)] = language
	}
	for phrase, printing := range vocabulary.Printings {
		r.printings[words(phrase)] = printing
	}
	r.harmless = phrases(vocabulary.HarmlessWords)
	r.oddities = phrases(vocabulary.NotThePlainCard)
	r.starGlyphs = vocabulary.StarGlyphs
	r.articles = phrases(vocabulary.Articles)
	for code, aliases := range vocabulary.NumberAliases {
		r.aliases[code] = map[string]string{}
		for from, to := range aliases {
			r.aliases[code][riftboundKey(from)] = riftboundKey(to)
		}
	}
	for _, house := range vocabulary.IndependentStated {
		r.independent[house.Source] = true
	}
	for _, entry := range vocabulary.NumberedWords {
		r.numberedWords = append(r.numberedWords,
			riftboundNumberedWords{entry.Set, entry.Letters, phrases(entry.Phrases)})
	}
}

// addSubtitles adds each card's gallery subtitle (its Variant: "Prodigy" of
// Ezreal #149) to its epithets, every epithet also without articles; a signed
// copy with none takes its unsigned twin's (Kayn #182*).
func (r *Riftbound) addSubtitles() {
	for _, cards := range r.byKey {
		for _, indexed := range cards {
			subtitle := indexed.card.Variant
			if subtitle == "" && strings.HasSuffix(indexed.key, riftboundStar) {
				for _, twin := range r.byKey[strings.TrimSuffix(indexed.key, riftboundStar)] {
					if twin.set == indexed.set && twin.name == indexed.name {
						subtitle = twin.card.Variant
					}
				}
			}
			if subtitle != "" && !slices.Contains(indexed.epithets, words(subtitle)) {
				indexed.epithets = append(indexed.epithets, words(subtitle))
			}
			for _, epithet := range slices.Clone(indexed.epithets) {
				short := strings.Join(slices.DeleteFunc(strings.Fields(epithet), func(word string) bool {
					return slices.Contains(r.articles, word)
				}), " ")
				if short != "" && !slices.Contains(indexed.epithets, short) {
					indexed.epithets = append(indexed.epithets, short)
				}
			}
			// A longer epithet is taken out before one inside it.
			slices.SortStableFunc(indexed.epithets, func(a, b string) int { return len(b) - len(a) })
		}
	}
}

// championNames answers the names, spelled by words, that are a champion's:
// the part of a "Champion, Epithet" name before its comma, and the name of
// a card its own tags name ("Jinx", tagged "Jinx").
func (r *Riftbound) championNames(b *matcher.Backend) map[string]bool {
	out := map[string]bool{}
	for _, code := range b.GetAllSets() {
		set, err := b.GetSet(code)
		if err != nil {
			continue
		}
		for _, card := range set.Cards {
			champion, _, cut := strings.Cut(card.Name, epithetSeparator)
			if cut {
				out[words(champion)] = true
			} else if slices.ContainsFunc(card.Subtypes,
				func(tag string) bool { return words(tag) == words(card.Name) }) {
				out[words(card.Name)] = true
			}
		}
	}
	return out
}

// plainDigits answers the digits of a number that opens with them, without
// their padding zeros: "202" of "202a" and of "202*", "" of "T1A001".
func plainDigits(number string) string {
	parts := reRiftboundKey.FindStringSubmatch(riftboundKey(number))
	if parts == nil || parts[1] != "" {
		return ""
	}
	return parts[2]
}

// riftboundKey spells a card number the way it is compared: lower case, only
// its letters, digits and star, and its first run of digits without padding
// zeros ("066a" is "66a", "R05b" is "r5b", "DA-1*" is "da1*").
func riftboundKey(number string) string {
	var spelled strings.Builder
	for _, r := range strings.ToLower(number) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '*' {
			spelled.WriteRune(r)
		}
	}
	parts := reRiftboundKey.FindStringSubmatch(spelled.String())
	if parts == nil || parts[2] == "" {
		return spelled.String()
	}
	digits := strings.TrimLeft(parts[2], "0")
	if digits == "" {
		digits = "0"
	}
	return parts[1] + digits + parts[3]
}

// addSet lists the ways a title names a set: its name and its words from
// the data (SetWords), longest first. A set that is not promotional is also
// a season a promo's title may name.
func (r *Riftbound) addSet(set *matcher.Set, setWords []string) {
	named := append([]string{words(set.Name)}, setWords...)
	r.setPhrases.add(set.Code, named)
	r.setExplains.add(set.Code, slices.DeleteFunc(slices.Clone(r.setPhrases[set.Code]), func(phrase string) bool {
		return slices.Contains(r.programWords, phrase)
	}))
	if set.Type == setTypePromo {
		r.promoSets = append(r.promoSets, set.Code)
		return
	}
	r.seasonPhrases = append(r.seasonPhrases, named...)
}

// addCard indexes one product under its number, and a number with letters
// before its digits also under the digits it ends with.
func (r *Riftbound) addCard(card *matcher.Card, set *matcher.Set, setYear int, implied []string,
	championNames map[string]bool) {
	key := riftboundKey(card.Number)
	if key == "" {
		return
	}
	product, _ := strconv.ParseInt(card.Identifiers[idTCGplayerProduct], 10, 64)
	indexed := &riftboundCard{
		card:        card,
		set:         set.Code,
		setYear:     setYear,
		promo:       set.Type == setTypePromo || card.Rarity == matcher.RarityName(setTypePromo),
		product:     product,
		key:         key,
		name:        words(card.Name),
		impliedTags: implied,
	}
	indexed.tags = slices.Clone(card.PromoTypes)
	for _, tag := range implied {
		if !slices.Contains(indexed.tags, tag) {
			indexed.tags = append(indexed.tags, tag)
		}
	}
	indexed.pastRun = pastRun(card.Number, set)
	indexed.overnumberedCopy = slices.ContainsFunc(card.PromoTypes, r.namesOvernumbered)
	if indexed.pastRun && !slices.Contains(indexed.tags, r.overnumbered) {
		indexed.tags = append(indexed.tags, r.overnumbered)
	}
	champion, epithet, cut := strings.Cut(card.Name, epithetSeparator)
	switch {
	case cut:
		indexed.champions = []string{words(champion)}
		indexed.epithets = []string{words(epithet)}
	case slices.Contains(card.Types, riftboundLegend):
		for _, tag := range card.Subtypes {
			if championNames[words(tag)] {
				indexed.champions = append(indexed.champions, words(tag))
			}
		}
		indexed.epithets = []string{indexed.name}
	}
	r.byKey[key] = append(r.byKey[key], indexed)
	if product != 0 {
		r.setOf[product] = set.Code
	}
	parts := reRiftboundKey.FindStringSubmatch(key)
	if parts != nil && parts[1] != "" {
		trailing := reTrailingDigits.FindStringSubmatch(key)
		if trailing != nil {
			digits := strings.TrimLeft(trailing[1], "0")
			r.byTrailing[digits+trailing[2]] = append(r.byTrailing[digits+trailing[2]], indexed)
		}
	}
}

// namesOvernumbered reports whether a catalog tag is the overnumbered one or
// one a variant phrase covers it with ("heartsteelovernumbered").
func (r *Riftbound) namesOvernumbered(tag string) bool {
	return tag == r.overnumbered || slices.ContainsFunc(r.variants, func(variant riftboundVariant) bool {
		return slices.Contains(variant.tags, tag) && slices.Contains(variant.covers, r.overnumbered)
	})
}

// pastRun reports whether a card of a set that states the size of its run
// is numbered past it: Origins runs to 298, and its #299 is overnumbered.
func pastRun(number string, set *matcher.Set) bool {
	digits := plainDigits(number)
	if set.BaseSetSize <= 0 || digits == "" {
		return false
	}
	n, err := strconv.Atoi(digits)
	return err == nil && n > set.BaseSetSize
}

// markUnique marks the products no other product of their set shares the
// number and the name with: such a product's number names it outright.
func (r *Riftbound) markUnique() {
	for _, cards := range r.byKey {
		for _, card := range cards {
			card.unique = !slices.ContainsFunc(cards, func(other *riftboundCard) bool {
				return other != card && other.set == card.set && other.name == card.name
			})
		}
	}
}

// setRejects answers the reject phrases with those a set's name holds left
// out, since a title naming the set would be refused as no single card, and a
// problem for each (CatalogProblems).
func (r *Riftbound) setRejects() ([]string, []string, error) {
	names := map[string]string{}
	for _, code := range r.backend.GetAllSets() {
		set, err := r.backend.GetSet(code)
		if err != nil {
			return nil, nil, fmt.Errorf("set %s: %w", code, err)
		}
		names[code] = words(set.Name)
	}
	var problems []string
	kept := slices.DeleteFunc(slices.Clone(r.rejects), func(phrase string) bool {
		for _, code := range slices.Sorted(maps.Keys(names)) {
			if hasPhrase(names[code], phrase) {
				problems = append(problems, fmt.Sprintf("data/riftbound_rejects.json: set %s's name holds "+
					"the reject %q: not read", code, phrase))
				return true
			}
		}
		return false
	})
	return kept, problems, nil
}

// CatalogProblems answers the reject phrases a set's name holds, each not
// read; none if all is well.
func (r *Riftbound) CatalogProblems() []string {
	return r.problems
}

// rejectNames answers the card names, spelled by words, that hold a reject
// or oddity word.
func (r *Riftbound) rejectNames() []string {
	var out []string
	for _, cards := range r.byKey {
		for _, card := range cards {
			if slices.Contains(out, card.name) {
				continue
			}
			for _, phrase := range slices.Concat(r.rejects, r.oddities) {
				if hasPhrase(card.name, phrase) {
					out = append(out, card.name)
					break
				}
			}
		}
	}
	slices.Sort(out)
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

// Match finds the product and printing a row's title names. A title that
// names another language than English is refused for it whatever else
// refuses it: the catalog sells no card in another language.
func (r *Riftbound) Match(row Row) Verdict {
	return run(r, row)
}

// screen spells every star of a title as "*" (joinStars), reads its serial
// numbers out (cutSerials, readsSerial and overOtherTotal), and screens out
// the card names holding a reject or oddity word (namesWithRejects).
func (r *Riftbound) screen(row Row) screening {
	title := r.joinStars(row.Title)
	starred := words(title)
	title, serial := r.cutSerials(title, r.readsSerial(starred))
	if r.overOtherTotal(title, starred) {
		serial = true
	}
	whole := words(title)
	unnamed := whole
	for _, name := range r.namesWithRejects {
		unnamed = without(unnamed, name)
	}
	language := languageAmong(whole, r.languagePhrases, r.languages)
	return screening{title: title, serial: serial, whole: whole, screened: unnamed, language: language}
}

// readsSerial reads the fractions of a title whose words are whole: one
// over the run of a set the title names is the card's number and its total
// (isRunTotal), and a serial after the title's "#number" leaves the number.
func (r *Riftbound) readsSerial(whole string) serialVeto {
	return func(fraction, _, run string, serial bool) serialRead {
		switch {
		case !serial || r.isRunTotal(fraction, run, whole):
			return fractionStays
		case strings.Contains(fraction, "#"):
			// The title's own number over a total that is no named set's
			// run: the number stays, the total is a serial's.
			return serialAfterNumber
		}
		return serialCut
	}
}

// listKey counts a "#" number with a digit by riftboundKey, the set's count
// after a slash dropped (cleanNumber).
func (r *Riftbound) listKey(found string) (string, bool) {
	number := cleanNumber(found)
	if !strings.ContainsAny(number, "0123456789") {
		return "", false
	}
	return riftboundKey(number), true
}

// riftboundCodes are the sets the publisher's codes of a title's number and
// the house's name ("" for none, splitCode).
type riftboundCodes struct {
	titled, stated string
}

// readTitle spells the body and the words after the grade (readBody), a
// serial number as the serial word, and reads the title's number and the
// house's, star kept, without their codes, which it carries in the reading.
func (r *Riftbound) readTitle(reading *titleReading) {
	parsed := reading.parsed
	reading.body = r.readBody(parsed.Body + " " + r.grades.tailWords(parsed.Tail, parsed.Score, reading.slab.Grade))
	if reading.serial {
		reading.body += " " + r.serialWord
	}
	var codes riftboundCodes
	codes.titled, reading.titled = r.splitCode(riftboundNumber(parsed.Body))
	codes.stated, reading.stated = r.splitCode(r.readStated(reading.row.Number))
	reading.extra = codes
}

// codesOf answers the codes readTitle carried.
func codesOf(reading *titleReading) riftboundCodes {
	codes, ok := reading.extra.(riftboundCodes)
	if !ok {
		return riftboundCodes{}
	}
	return codes
}

// pickNumber leaves a stray star or a symbol beside the number ambiguous (it
// may be the signed copy) and two sets' codes a mismatch; the house's number
// is read where the title's names no card or lacks its star (sameNumber).
func (r *Riftbound) pickNumber(reading *titleReading) numberPick {
	title, written := reading.title, reading.row.Number
	titled, stated := reading.titled, reading.stated
	if r.strayStar(title, written, stated) || r.symbolBeside(title, written) {
		return settledAs(answer(reading.slab, Ambiguous, ReasonVariant))
	}
	codes := codesOf(reading)
	if codes.titled != "" && codes.stated != "" && codes.titled != codes.stated {
		return settledAs(answer(reading.slab, Ambiguous, ReasonNumberMismatch))
	}
	starLost := strings.HasSuffix(titled, riftboundStar) && !strings.HasSuffix(stated, riftboundStar)
	switch {
	case titled == "" || (stated != "" && len(r.pool(titled)) == 0 && !starLost):
		return pickStated(reading)
	case stated != "" && !r.sameNumber(titled, stated, reading.body, r.independent[reading.row.Source]):
		return disagreeing(titled, true)
	case strings.HasSuffix(stated, riftboundStar):
		return pickStated(reading)
	}
	return pickTitled(reading)
}

func (r *Riftbound) resolveNumber(number string, _ bool, reading *titleReading) Verdict {
	independent := r.independent[reading.row.Source]
	return r.resolve(reading.slab, number, reading.stated, independent, reading.body, reading.years, reading.language)
}

// final leaves a match ambiguous where the publisher's code names another
// set than the product's, then answers for the title's language
// (inLanguage).
func (r *Riftbound) final(verdict Verdict, reading *titleReading) Verdict {
	codes := codesOf(reading)
	codeSet := cmp.Or(codes.titled, codes.stated)
	if codeSet != "" && verdict.Status == Matched && r.setOf[verdict.ProductID] != codeSet {
		verdict = ambiguous(reading.slab, ReasonNumberMismatch, []int64{verdict.ProductID})
	}
	return inLanguage(verdict, reading.language)
}

// splitCode reads a number written as the publisher's code ("SFD-227*")
// into the set's code and the number; a number not so written, or whose
// prefix is no set's code ("FND-042"), is answered whole with no set.
func (r *Riftbound) splitCode(number string) (string, string) {
	code := rePublisherCode.FindStringSubmatch(number)
	if code == nil {
		return "", number
	}
	for set := range r.setPhrases {
		if strings.EqualFold(set, code[1]) {
			return set, strings.ReplaceAll(code[2], " ", "")
		}
	}
	return "", number
}

// symbolBeside reports whether a symbol that is no star form stands beside
// a title's "#" number, or anywhere in the stated number: "#227☆" read as
// "#227" would name the unsigned copy.
func (r *Riftbound) symbolBeside(title, stated string) bool {
	for _, glyph := range r.starGlyphs {
		stated = strings.ReplaceAll(stated, glyph, riftboundStar)
	}
	if strings.ContainsFunc(stated, unicode.IsSymbol) {
		return true
	}
	for _, found := range reRiftboundNumber.FindAllStringIndex(title, -1) {
		after := strings.TrimLeft(title[found[1]:], " ")
		for _, next := range after {
			if unicode.IsSymbol(next) {
				return true
			}
			break
		}
	}
	return false
}

// joinStars spells every star of a title as "*" (StarGlyphs) and joins one
// written apart from its number to it: "#227 *", "#227★" and "#227 (*)"
// are all "#227*".
func (r *Riftbound) joinStars(title string) string {
	for _, glyph := range r.starGlyphs {
		title = strings.ReplaceAll(title, glyph, riftboundStar)
	}
	return reApartStar.ReplaceAllString(title, "${1}"+riftboundStar)
}

// readStated reads a stated number as readNumber does, keeping the star
// however written ("*227", "227★") and the code ("SFD-227*/221" is
// "SFD-227*", for splitCode).
func (r *Riftbound) readStated(stated string) string {
	stated = strings.TrimSpace(stated)
	for _, glyph := range r.starGlyphs {
		stated = strings.ReplaceAll(stated, glyph, riftboundStar)
	}
	stated, _, _ = strings.Cut(stated, "/")
	apart := reStatedStarAfter.FindStringSubmatch(stated)
	before := reStatedStarBefore.FindStringSubmatch(stated)
	switch {
	case apart != nil:
		stated = apart[1] + riftboundStar
	case before != nil:
		stated = before[1] + riftboundStar
	}
	return readStatedNumber(stated)
}

// strayStar reports whether a star is left in a title, or in the house's
// stated number, outside the number read from it.
func (r *Riftbound) strayStar(title, rawStated, stated string) bool {
	if strings.Contains(reRiftboundNumber.ReplaceAllString(title, " "), riftboundStar) {
		return true
	}
	for _, glyph := range r.starGlyphs {
		rawStated = strings.ReplaceAll(rawStated, glyph, riftboundStar)
	}
	return strings.Contains(rawStated, riftboundStar) && !strings.HasSuffix(stated, riftboundStar)
}

// riftboundNumber answers the card number a title's body carries after its
// last "#", star kept, "" for none.
func riftboundNumber(body string) string {
	found := reRiftboundNumber.FindAllStringSubmatch(body, -1)
	if len(found) == 0 {
		return ""
	}
	return cleanNumber(found[len(found)-1][1])
}

// cleanNumber drops what a house writes after a card number: a trailing
// mark, and the set's count after a slash ("SP3/006").
func cleanNumber(number string) string {
	number, _, _ = strings.Cut(number, "/")
	return strings.TrimRight(number, ".-_")
}

// readStatedNumber reads a collector number a house states as readNumber
// does, keeping the star a signed copy's number ends with.
func readStatedNumber(stated string) string {
	number := strings.TrimRight(strings.TrimPrefix(strings.TrimSpace(stated), "#"), ".-_/")
	if !reRiftboundStated.MatchString(number) || !strings.ContainsAny(number, "0123456789") {
		return ""
	}
	return cleanNumber(number)
}

// sameNumber reports whether the title's and the stated number are one by
// riftboundKey, or but for a star where the title says signed or the star is
// an independent stated number's.
func (r *Riftbound) sameNumber(titled, stated, body string, independent bool) bool {
	a, b := riftboundKey(titled), riftboundKey(stated)
	if a == b {
		return true
	}
	if strings.TrimSuffix(a, riftboundStar) != strings.TrimSuffix(b, riftboundStar) {
		return false
	}
	return r.namesSignature(body) || (independent && strings.HasSuffix(b, riftboundStar))
}

// namesSignature reports whether a body carries a variant phrase naming the
// signature tag.
func (r *Riftbound) namesSignature(body string) bool {
	return slices.ContainsFunc(r.variants, func(variant riftboundVariant) bool {
		return slices.Contains(variant.tags, r.signature) && hasPhrase(body, variant.phrase)
	})
}

// overOtherTotal reports whether the title's digit "#" number carries a total
// no named set runs to ("#197/24" in an Origins title), a serial's; a
// lettered count ("#SP3/006") is not read.
func (r *Riftbound) overOtherTotal(title, whole string) bool {
	for _, found := range reRiftboundNumber.FindAllStringSubmatch(title, -1) {
		before, total, cut := strings.Cut(strings.TrimSpace(strings.TrimPrefix(found[0], "#")), "/")
		if !cut || plainDigits(before) == "" {
			continue
		}
		_, err := strconv.Atoi(total)
		if err == nil && !r.isRunTotal(found[0], total, whole) {
			return true
		}
	}
	return false
}

// isRunTotal reports whether a fraction is the title's "#" number over its
// set's run, as the card prints it ("#197/298"): the run of a set the title
// names. Any other fraction is a serial ("#197 12/24", "1/221").
func (r *Riftbound) isRunTotal(found, run, whole string) bool {
	total, err := strconv.Atoi(run)
	if err != nil || !strings.Contains(found, "#") {
		return false
	}
	for set, size := range r.runs {
		if size == total && r.setPhrases.named(whole, set) != "" {
			return true
		}
	}
	return false
}

// readBody spells a title's body the way the gates read it: by words, its
// "#number" taken out.
func (r *Riftbound) readBody(raw string) string {
	return words(reRiftboundNumber.ReplaceAllString(raw, " "))
}

// pool answers the products a number may name: with it, with it and a star
// (for a title saying signed), and for digits alone those with letters
// before ("#001" of "T1A001").
func (r *Riftbound) pool(number string) []*riftboundCard {
	key := riftboundKey(number)
	if key == "" {
		return nil
	}
	out := slices.Clone(r.byKey[key])
	if !strings.HasSuffix(key, riftboundStar) {
		out = append(out, r.byKey[key+riftboundStar]...)
	}
	if digitsOnly(strings.TrimSuffix(key, riftboundStar)) {
		out = append(out, r.byTrailing[key]...)
	}
	for _, set := range r.aliasSets {
		if to, found := r.aliases[set][key]; found {
			for _, aliased := range r.byKey[to] {
				if aliased.set == set {
					out = append(out, aliased)
				}
			}
		}
	}
	return out
}

// named answers the products a number and a title's body name: those the
// number may name whose name, or whose champion, the body spells.
func (r *Riftbound) named(number, body string) []*riftboundCard {
	var out []*riftboundCard
	for _, candidate := range r.pool(number) {
		if hasPhrase(body, candidate.name) || slices.ContainsFunc(candidate.champions, func(champion string) bool {
			return hasPhrase(body, champion)
		}) {
			out = append(out, candidate)
		}
	}
	return out
}

// inNamedSet keeps the products whose set the title names by a phrase (a set
// inside another's name losing), and a promotional set's by the promo words
// or every tag it carries.
func (r *Riftbound) inNamedSet(named []*riftboundCard, body string) []*riftboundCard {
	spelled := map[*riftboundCard]string{}
	for _, candidate := range named {
		phrase := r.setPhrases.named(body, candidate.set)
		if phrase != "" {
			spelled[candidate] = phrase
		} else if slices.Contains(r.promoSets, candidate.set) && (r.saysPromo(body) || r.labelled(candidate, body)) {
			spelled[candidate] = ""
		}
	}
	var out []*riftboundCard
	for _, candidate := range named {
		_, found := spelled[candidate]
		if found && !insideOther(spelled, candidate) {
			out = append(out, candidate)
		}
	}
	return out
}

// saysPromo reports whether a body carries one of the promo words.
func (r *Riftbound) saysPromo(body string) bool {
	return slices.ContainsFunc(r.promoWords, func(phrase string) bool { return hasPhrase(body, phrase) })
}

// labelled reports whether a body names every tag a product carries, and
// it carries one.
func (r *Riftbound) labelled(candidate *riftboundCard, body string) bool {
	if len(candidate.card.PromoTypes) == 0 {
		return false
	}
	named := r.namedTags(body)
	for _, tag := range candidate.card.PromoTypes {
		if !named[tag] {
			return false
		}
	}
	return true
}

// namedTags answers the tags the variant phrases of a body name or cover.
func (r *Riftbound) namedTags(body string) map[string]bool {
	out := map[string]bool{}
	for _, variant := range r.variants {
		if !hasPhrase(body, variant.phrase) {
			continue
		}
		body = without(body, variant.phrase)
		for _, tag := range slices.Concat(variant.tags, variant.covers) {
			out[tag] = true
		}
	}
	return out
}

// uncarried reports whether the title names a variant no product of its
// number and name carries, names and set phrases read first ("Champion" of
// "T1 Worlds Champion" is the set's).
func (r *Riftbound) uncarried(named []*riftboundCard, body, key string) bool {
	rest := body
	for _, candidate := range named {
		rest = r.numbered(candidate, r.unnamed(candidate, rest), key)
	}
	for _, candidate := range named {
		for _, phrase := range r.setPhrases[candidate.set] {
			rest = without(rest, phrase)
		}
	}
	for _, variant := range r.variants {
		if !hasPhrase(rest, variant.phrase) {
			continue
		}
		rest = without(rest, variant.phrase)
		carried := slices.ContainsFunc(named, func(candidate *riftboundCard) bool {
			return slices.ContainsFunc(variant.tags,
				func(tag string) bool { return slices.Contains(candidate.tags, tag) })
		})
		if !carried {
			return true
		}
	}
	return false
}

// resolve finds the product and printing a number and body name through the
// name, variant, set, digits, year, tag and leftover-words gates; stated and
// language are "" for none, independent as sameNumber reads it.
func (r *Riftbound) resolve(verdict Verdict, number, stated string, independent bool, body string, years yearSpan,
	language string) Verdict {
	named := r.named(number, body)
	if number == "" || len(named) == 0 {
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	key := riftboundKey(number)
	if r.uncarried(named, body, key) {
		plain, serial := r.unserialled(body)
		if !serial {
			return answer(verdict, Rejected, ReasonVariant)
		}
		// A serial on a product sold with none names that product's serial copy.
		return serialCopy(r.resolve(verdict, number, stated, independent, plain, years, language), true)
	}
	inSet := r.inNamedSet(named, body)
	if len(inSet) == 0 {
		return answer(verdict, Rejected, ReasonNoSetOverlap)
	}
	verdict.Method, verdict.Score = methodNumberNameSet, 1
	var ofYear []*riftboundCard
	for _, candidate := range inSet {
		if candidate.setYear == 0 || years.near(candidate.setYear, riftboundYearsApart) {
			ofYear = append(ofYear, candidate)
		}
	}
	if len(ofYear) == 0 {
		return ambiguous(verdict, ReasonYear, productsOf(inSet))
	}
	var tagged, kept []*riftboundCard
	for _, candidate := range ofYear {
		rest := r.rest(candidate, body, key)
		if !r.titled(candidate, rest, key, language) || r.plainAmongLabelled(candidate, body) {
			continue
		}
		tagged = append(tagged, candidate)
		left, _ := r.unexplained(candidate, rest)
		if len(left) == 0 {
			kept = append(kept, candidate)
		}
	}
	if digitsOnly(strings.TrimSuffix(key, riftboundStar)) {
		// Digits alone name a card only where one card of the set has them
		// and the name: the T1 bundles hold Ambessa as T1A001 and T1S001. A
		// title naming a tag ("Player Bundle") reads them among its products.
		reached := inSet
		if slices.ContainsFunc(tagged, func(candidate *riftboundCard) bool {
			return slices.ContainsFunc(candidate.tags, func(tag string) bool { return !r.implied(candidate, tag, key) })
		}) {
			reached = tagged
		}
		for _, inOneSet := range r.bySet(reached) {
			if len(keysOf(inOneSet)) > 1 {
				return ambiguous(verdict, ReasonSeveralCards, productsOf(inOneSet))
			}
		}
	}
	switch {
	case len(tagged) == 0:
		return ambiguous(verdict, ReasonVariant, productsOf(ofYear))
	case len(kept) == 0:
		return ambiguous(verdict, ReasonUnexplained, productsOf(tagged))
	case len(kept) > 1:
		return ambiguous(verdict, ReasonSeveralCards, productsOf(kept))
	}
	chosen := kept[0]
	if chosen.product == 0 {
		// The title names a printing TCGplayer does not sell: there is no
		// product to file it under, and its siblings are other products.
		return answer(verdict, Unmatched, ReasonNoCard)
	}
	if slices.ContainsFunc(chosen.tags, func(tag string) bool { return slices.Contains(r.neverImplied, tag) }) {
		// A serial-numbered copy: the catalog states one product for every
		// serial of the run, and a low serial is priced apart.
		return ambiguous(verdict, ReasonVariant, []int64{chosen.product})
	}
	if chosen.overnumberedCopy && !strings.HasSuffix(chosen.key, riftboundStar) &&
		!r.statesUnsigned(chosen, stated, independent) {
		// An overnumbered copy is unsigned only by an independent stated number
		// without the star: Fanatics' "Ahri #303" and Alt's "Yone #233" were the
		// signed ones, and a missing or renumbered signed twin proves nothing.
		return ambiguous(verdict, ReasonVariant, productsOf(append(r.signedTwins(chosen), chosen)))
	}
	_, printing := r.unexplained(chosen, r.rest(chosen, body, key))
	return printedAs(r.backend, verdict, chosen.product, chosen.card, printing)
}

// signedTwins answers the signed copies the catalog lists of a product
// numbered without the star: those of its set and name numbered with it.
func (r *Riftbound) signedTwins(chosen *riftboundCard) []*riftboundCard {
	var out []*riftboundCard
	for _, twin := range r.byKey[chosen.key+riftboundStar] {
		if twin.set == chosen.set && twin.name == chosen.name {
			out = append(out, twin)
		}
	}
	return out
}

// statesUnsigned reports whether a house whose stated number is its own
// states the product's number without a star: Fanatics states "301*" for a
// signed copy whatever its title says; Alt states its title's number.
func (r *Riftbound) statesUnsigned(chosen *riftboundCard, stated string, independent bool) bool {
	return independent && stated != "" && riftboundKey(stated) == chosen.key
}

// bySet groups the products given by set, sets in code order.
func (r *Riftbound) bySet(cards []*riftboundCard) [][]*riftboundCard {
	groups := map[string][]*riftboundCard{}
	for _, candidate := range cards {
		groups[candidate.set] = append(groups[candidate.set], candidate)
	}
	var out [][]*riftboundCard
	for _, set := range slices.Sorted(maps.Keys(groups)) {
		out = append(out, groups[set])
	}
	return out
}

// keysOf answers the distinct numbers of the products given, a starred
// number one with its plain one: the signature word tells those apart.
func keysOf(cards []*riftboundCard) []string {
	var out []string
	for _, candidate := range cards {
		key := strings.TrimSuffix(candidate.key, riftboundStar)
		if !slices.Contains(out, key) {
			out = append(out, key)
		}
	}
	return out
}

// unnamed takes a product's name out of a text: its whole name, its
// champion and its epithets, wherever they stand.
func (r *Riftbound) unnamed(candidate *riftboundCard, text string) string {
	text = without(text, candidate.name)
	for _, name := range slices.Concat(candidate.champions, candidate.epithets) {
		text = without(text, name)
	}
	return text
}

// numbered takes out of a text the words a product's set explains for the
// number read (NumberedWords): only where the number read is the product's
// own and carries the letters ("#SP2", not "#2").
func (r *Riftbound) numbered(candidate *riftboundCard, text, key string) string {
	for _, entry := range r.numberedWords {
		if entry.set != candidate.set || key != candidate.key || !strings.HasPrefix(key, entry.letters) {
			continue
		}
		text = withoutEach(text, entry.phrases)
	}
	return text
}

// rest answers a body without the product's name, its number's words and
// its set's phrases but a program word; for a promo, also without promo words
// and a season's set.
func (r *Riftbound) rest(candidate *riftboundCard, body, key string) string {
	rest := r.numbered(candidate, r.unnamed(candidate, body), key)
	rest = withoutEach(rest, r.setExplains[candidate.set])
	if !candidate.promo {
		return rest
	}
	return withoutEach(rest, slices.Concat(r.promoWords, r.seasonPhrases))
}

// titled reports whether the title names a product exactly: its variant
// phrases the product's tags, every tag named, covered or implied (key: the
// number read), and the product of the title's language.
func (r *Riftbound) titled(candidate *riftboundCard, rest, key, language string) bool {
	if language == "" {
		language = languageEnglish
	}
	if candidate.card.Language != language {
		// A title naming a language, wherever the word stands, names only a
		// product of that language, and one naming none an English one.
		return false
	}
	covered := map[string]bool{}
	for _, variant := range r.variants {
		if !hasPhrase(rest, variant.phrase) {
			continue
		}
		rest = withoutAll(rest, variant.phrase)
		if !slices.ContainsFunc(variant.tags, func(tag string) bool { return slices.Contains(candidate.tags, tag) }) {
			return false
		}
		for _, tag := range slices.Concat(variant.tags, variant.covers) {
			covered[tag] = true
		}
	}
	for _, tag := range candidate.tags {
		if !covered[tag] && !r.implied(candidate, tag, key) {
			return false
		}
	}
	return true
}

// plainAmongLabelled reports whether an untagged promo shares set, number and
// name with tagged ones and the title names its set only by promo words
// ("Promo Ahri #255" names no copy of the program's Ahri).
func (r *Riftbound) plainAmongLabelled(candidate *riftboundCard, body string) bool {
	if !slices.Contains(r.promoSets, candidate.set) || len(candidate.card.PromoTypes) > 0 ||
		r.setPhrases.named(body, candidate.set) != "" {
		return false
	}
	return slices.ContainsFunc(r.byKey[candidate.key], func(other *riftboundCard) bool {
		return other.set == candidate.set && other.name == candidate.name && len(other.card.PromoTypes) > 0
	})
}

// implied reports whether a tag needs no word: set-implied, overnumbered past
// the run, or any tag of a product whose whole number (star, letter) is read
// and its own in set and name; a serial is refused anyway (resolve).
func (r *Riftbound) implied(candidate *riftboundCard, tag, key string) bool {
	switch {
	case slices.Contains(candidate.impliedTags, tag):
		return true
	case tag == r.overnumbered && candidate.pastRun:
		return true
	}
	return key == candidate.key && candidate.unique && !digitsOnly(key)
}

// unexplained answers the words of rest the product leaves (not its variant
// phrases, rarity, language, a printing word or harmless words) and the
// printing a word names, "" for none.
func (r *Riftbound) unexplained(candidate *riftboundCard, rest string) ([]string, string) {
	for _, variant := range r.variants {
		rest = withoutAll(rest, variant.phrase)
	}
	printing := ""
	for _, phrase := range r.printingPhrases {
		if hasPhrase(rest, phrase) {
			printing = r.printings[phrase]
			rest = without(rest, phrase)
		}
	}
	rest = withoutWordsOf(rest, r.rarityPhrases, r.rarities, candidate.card.Rarity)
	rest = withoutWordsOf(rest, r.languagePhrases, r.languages, candidate.card.Language)
	explained := slices.Clone(r.setHarmless[candidate.set])
	for _, tag := range candidate.tags {
		explained = append(explained, r.tagWords[tag]...)
	}
	rest = withoutEach(rest, slices.Concat(explained, r.harmless))
	return slices.DeleteFunc(strings.Fields(rest), func(word string) bool { return word == gap }), printing
}
