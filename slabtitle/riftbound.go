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
	gallery "github.com/mtgban/go-mtgban/matcher/riftbound"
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
	// ProgramWords name an organized-play program ("Nexus Night") whose
	// promos are filed in a set of their own as well as in the
	// organized-play set: explained on any promo, they name no set.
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

// riftboundRejects is data/riftbound_rejects.json, read as onePieceRejects
// is.
type riftboundRejects struct {
	// Phrases are words for a product that is no single card of the game.
	Phrases []string `json:"phrases"`
	// Patterns are regular expressions, read without regard to case, for a
	// lot of several cards.
	Patterns []string `json:"patterns"`
	// NotCardNumbersAfter are words after which a "#" number is no card's.
	NotCardNumbersAfter []string `json:"not_card_numbers_after"`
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
	// name is the card's name as words; champions are the champion names a
	// title may name it by, and epithets the epithets it may add: its
	// name's own, a legend's name, the gallery subtitle (addSubtitle), and
	// each spelled without its articles.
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
	// overnumberedCopy is whether the catalog tags the product an
	// overnumbered copy, by the overnumbered tag or one a variant phrase
	// covers it with: the copies a house signs. A number past the run the
	// catalog tags otherwise (an Ultimate rare, an oversized starter
	// battlefield) is not one.
	overnumberedCopy bool
}

// Riftbound matches graded-card titles to the Riftbound catalog.
type Riftbound struct {
	// backend is the catalog, and the site's own resolution of a match.
	backend *matcher.Backend
	// byKey indexes the products by number (riftboundKey); byTrailing indexes
	// those numbered with letters before their digits ("T1A001") by the
	// digits they end with, which is all a title may write of them.
	byKey, byTrailing map[string][]*riftboundCard
	// setPhrases are the ways a title names each set, by code, longest
	// first; seasonPhrases are those of the sets that are not promotional,
	// which a promo's title may name as the season it came out in.
	setPhrases    map[string][]string
	seasonPhrases []string
	// promoSets are the codes of the promotional sets; promoWords name them
	// all; programWords are explained on any promo (ProgramWords).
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
	// harmless are words that describe any card; oddities name a copy the
	// catalog never sells; rejects name no single card.
	harmless, oddities, rejects []string
	// namesWithRejects are the card names, spelled by words, that hold a
	// reject or oddity word: taken out of a title before those are read.
	namesWithRejects []string
	// lots are the reject patterns, serials the serial number patterns,
	// and serialWord the word a serial number is read as.
	lots, serials []*regexp.Regexp
	serialWord    string
	// notNumbered are the words after which a "#" number is no card's.
	notNumbered []string
	// grades are the grade words a title's tail is read without.
	grades gradeWords
	// starGlyphs are read as the star; articles are dropped from an
	// epithet's second spelling.
	starGlyphs, articles []string
	// aliases are the number aliases by set code, spelled by riftboundKey.
	aliases map[string]map[string]string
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
		setPhrases:  map[string][]string{},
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
	var rejects riftboundRejects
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
	if err := r.addSubtitles(b, championNames); err != nil {
		return nil, err
	}
	r.markUnique()
	r.namesWithRejects = r.rejectNames()
	slices.SortStableFunc(r.seasonPhrases, func(a, b string) int { return len(b) - len(a) })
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
		}
	}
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
		r.numberedWords = append(r.numberedWords, riftboundNumberedWords{entry.Set, entry.Letters, phrases(entry.Phrases)})
	}
}

// addSubtitles adds each card's gallery subtitle to the epithets it may be
// named with, and every epithet's spelling without the articles: the
// subtitle is the card's own epithet ("Prodigy" of Spiritforged's Ezreal
// #149), which the catalog does not put in its name. A signed copy the
// gallery gives no subtitle takes its unsigned twin's (Radiance #182* is
// #182's Kayn). A catalog with champion units and no subtitle at all was
// not loaded by matcher/riftbound, and is refused rather than read without
// epithets.
func (r *Riftbound) addSubtitles(b *matcher.Backend, championNames map[string]bool) error {
	units, subtitled := 0, 0
	for _, cards := range r.byKey {
		for _, indexed := range cards {
			if indexed.unit(championNames) {
				units++
			}
			subtitle := gallery.Subtitle(b, indexed.card)
			if subtitle == "" && strings.HasSuffix(indexed.key, riftboundStar) {
				for _, twin := range r.byKey[strings.TrimSuffix(indexed.key, riftboundStar)] {
					if twin.set == indexed.set && twin.name == indexed.name {
						subtitle = gallery.Subtitle(b, twin.card)
					}
				}
			}
			if subtitle != "" {
				subtitled++
				if !slices.Contains(indexed.epithets, words(subtitle)) {
					indexed.epithets = append(indexed.epithets, words(subtitle))
				}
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
	if units > 0 && subtitled == 0 {
		return fmt.Errorf("riftbound: %d champion units and no subtitle: the catalog was not loaded by matcher/riftbound", units)
	}
	return nil
}

// unit reports whether a product is a champion unit: named by its champion
// alone, a name its own tags carry ("Jinx", tagged "Jinx").
func (candidate *riftboundCard) unit(championNames map[string]bool) bool {
	return !slices.Contains(candidate.card.Types, riftboundLegend) && !strings.Contains(candidate.card.Name, epithetSeparator) &&
		championNames[candidate.name] && slices.ContainsFunc(candidate.card.Subtypes, func(tag string) bool { return words(tag) == candidate.name })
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
			if champion, _, cut := strings.Cut(card.Name, epithetSeparator); cut {
				out[words(champion)] = true
			} else if slices.ContainsFunc(card.Subtypes, func(tag string) bool { return words(tag) == words(card.Name) }) {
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
	slices.SortStableFunc(named, func(a, b string) int { return len(b) - len(a) })
	r.setPhrases[set.Code] = slices.Compact(named)
	if set.Type == setTypePromo {
		r.promoSets = append(r.promoSets, set.Code)
		return
	}
	r.seasonPhrases = append(r.seasonPhrases, named...)
}

// addCard indexes one product under its number, and a number with letters
// before its digits also under the digits it ends with.
func (r *Riftbound) addCard(card *matcher.Card, set *matcher.Set, setYear int, implied []string, championNames map[string]bool) {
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
	if parts := reRiftboundKey.FindStringSubmatch(key); parts != nil && parts[1] != "" {
		if trailing := reTrailingDigits.FindStringSubmatch(key); trailing != nil {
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
	title, serial := r.unserialed(r.joinStars(row.Title))
	independent := r.independent[row.Source]
	whole := words(title)
	language := r.languageOf(whole)
	refuse := func(reason string) Verdict {
		if language != "" {
			reason = ReasonLanguage
		}
		return Verdict{Status: Rejected, Reason: reason}
	}
	unnamed := whole
	for _, name := range r.namesWithRejects {
		unnamed = without(unnamed, name)
	}
	if r.notACard(title, unnamed) {
		return refuse(ReasonNonSetProduct)
	}
	for _, phrase := range r.oddities {
		if hasPhrase(unnamed, phrase) {
			return refuse(ReasonVariant)
		}
	}
	// No Riftbound name holds a grader's word ("Ace", "Tag"), so the title
	// is split at its grader as it stands.
	parsed := Parse(title)
	verdict, reason := readSlab(row, parsed)
	if reason != "" {
		return refuse(reason)
	}
	if r.grades.alters(whole) {
		// An altered card is not the card, whatever its grade.
		return refuse(ReasonVariant)
	}

	// The words after the grade are the title's as much as those before.
	body := r.readBody(parsed.Body + " " + r.grades.tailWords(parsed.Tail, parsed.Score, verdict.Grade))
	if serial {
		body += " " + r.serialWord
	}
	years := yearsOf(row.Year, title)
	titledSet, titled := r.splitCode(riftboundNumber(parsed.Body))
	statedSet, stated := r.splitCode(r.readStated(row.Number))
	if r.strayStar(title, row.Number, stated) || r.symbolBeside(title, row.Number) {
		// A star the number read does not carry, or a symbol beside the
		// number that is no known star: the copy may be the signed one, and
		// nothing says which number it is.
		verdict.Status, verdict.Reason = Ambiguous, ReasonVariant
		return r.inLanguage(verdict, language)
	}
	number := titled
	starLost := strings.HasSuffix(titled, riftboundStar) && !strings.HasSuffix(stated, riftboundStar)
	switch {
	case titledSet != "" && statedSet != "" && titledSet != statedSet:
		verdict.Status, verdict.Reason = Ambiguous, ReasonNumberMismatch
		return r.inLanguage(verdict, language)
	case titled == "" || (stated != "" && len(r.pool(titled)) == 0 && !starLost):
		// The title carries no number, or one that names no card at all:
		// the house's stated number is the one read, unless it would drop
		// the title's star.
		number = stated
	case stated != "" && !r.sameNumber(titled, stated, body, independent):
		titledVerdict := r.resolve(verdict, titled, stated, independent, body, years, language)
		statedVerdict := r.resolve(verdict, stated, stated, independent, body, years, language)
		return r.inLanguage(disagreement(verdict, titledVerdict, &titledVerdict, statedVerdict), language)
	case strings.HasSuffix(stated, riftboundStar):
		// The same number, the house's with the star the title left off:
		// the fuller one is read.
		number = stated
	}
	resolved := r.resolve(verdict, number, stated, independent, body, years, language)
	if codeSet := cmp.Or(titledSet, statedSet); codeSet != "" && resolved.Status == Matched && r.setOf[resolved.ProductID] != codeSet {
		// The publisher's code names another set than the product's.
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonNumberMismatch, []int64{resolved.ProductID}
		return r.inLanguage(verdict, language)
	}
	return r.inLanguage(resolved, language)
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

// readStated reads a collector number a house states as readNumber does,
// keeping the star however it is written ("227*", "227 *", "*227",
// "227★"), and the publisher's code with it ("SFD-227*/221" is "SFD-227*",
// which splitCode reads).
func (r *Riftbound) readStated(stated string) string {
	stated = strings.TrimSpace(stated)
	for _, glyph := range r.starGlyphs {
		stated = strings.ReplaceAll(stated, glyph, riftboundStar)
	}
	stated, _, _ = strings.Cut(stated, "/")
	if apart := reStatedStarAfter.FindStringSubmatch(stated); apart != nil {
		stated = apart[1] + riftboundStar
	} else if before := reStatedStarBefore.FindStringSubmatch(stated); before != nil {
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

// notACard reports whether a title, as written and spelled by words, is for
// something other than one card: sealed product, a lot, another game.
func (r *Riftbound) notACard(title, whole string) bool {
	for _, phrase := range r.rejects {
		if hasPhrase(whole, phrase) {
			return true
		}
	}
	spaced := reSpaces.ReplaceAllString(title, " ")
	for _, lot := range r.lots {
		if lot.MatchString(spaced) {
			return true
		}
	}
	return r.listsCards(title)
}

// listsCards reports whether a title carries two or more different numbers
// marked with "#": a lot of several cards. A number after a word in
// NotCardNumbersAfter is no card's.
func (r *Riftbound) listsCards(title string) bool {
	numbers := map[string]bool{}
	for _, found := range reRiftboundNumber.FindAllStringSubmatchIndex(title, -1) {
		number := cleanNumber(title[found[2]:found[3]])
		if !strings.ContainsAny(number, "0123456789") {
			continue
		}
		before := strings.Fields(words(title[:found[0]]))
		if len(before) > 0 && slices.Contains(r.notNumbered, before[len(before)-1]) {
			continue
		}
		numbers[riftboundKey(number)] = true
	}
	return len(numbers) > 1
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

// sameNumber reports whether a title's number and the stated one are one:
// the same spelled by riftboundKey, or the same but for a star one of them
// left off where the title says the copy is signed, or where the star is
// the stated number's and the house's stated number is its own.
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

// inLanguage answers a verdict for a title that names another language than
// English: the catalog sells none, so anything but a match of that
// language's product is the language's refusal.
func (r *Riftbound) inLanguage(verdict Verdict, language string) Verdict {
	if language == "" || verdict.Status == Matched {
		return verdict
	}
	return Verdict{Status: Rejected, Reason: ReasonLanguage, Grader: verdict.Grader, Grade: verdict.Grade, GradeLabel: verdict.GradeLabel}
}

// unserialed takes a serial number out of a title ("943/2025", "/2025") and
// reports whether it carried one.
func (r *Riftbound) unserialed(title string) (string, bool) {
	graded := len(title)
	if graders := reGrader.FindAllStringIndex(title, -1); len(graders) > 0 {
		graded = graders[len(graders)-1][0]
	}
	serial, whole := false, words(title)
	for _, pattern := range r.serials {
		for _, found := range slices.Backward(pattern.FindAllStringSubmatchIndex(title, -1)) {
			number, run := "", title[found[4]:found[5]]
			if found[2] >= 0 {
				number = title[found[2]:found[3]]
			}
			if !isSerial(number, run, found[0] >= graded) || r.isRunTotal(title[found[0]:found[1]], run, whole) {
				continue
			}
			serial = true
			if strings.Contains(title[found[0]:found[1]], "#") {
				// The title's own number over a total that is no named
				// set's run: the number stays, the total is a serial's.
				title = title[:found[0]] + " #" + number + " " + title[found[1]:]
				continue
			}
			title = title[:found[0]] + " " + title[found[1]:]
		}
	}
	if r.overOtherTotal(title, whole) {
		serial = true
	}
	return title, serial
}

// overOtherTotal reports whether the title's "#" number, written from its
// digits, carries a total that is no named set's run ("#197/24" in an
// Origins title): a serial's run, as the serial patterns read a fraction
// whose number is no larger than its run. A lettered number's count
// ("#SP3/006") is not read.
func (r *Riftbound) overOtherTotal(title, whole string) bool {
	for _, found := range reRiftboundNumber.FindAllStringSubmatch(title, -1) {
		before, total, cut := strings.Cut(strings.TrimSpace(strings.TrimPrefix(found[0], "#")), "/")
		if !cut || plainDigits(before) == "" {
			continue
		}
		if _, err := strconv.Atoi(total); err == nil && !r.isRunTotal(found[0], total, whole) {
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
		if size == total && r.setNamed(whole, set) != "" {
			return true
		}
	}
	return false
}

// languageOf answers the language other than English a title names, "" for
// none.
func (r *Riftbound) languageOf(whole string) string {
	for _, phrase := range sortedLongestFirst(r.languages) {
		if r.languages[phrase] != languageEnglish && hasPhrase(whole, phrase) {
			return r.languages[phrase]
		}
	}
	return ""
}

// readBody spells a title's body the way the gates read it: by words, its
// "#number" taken out.
func (r *Riftbound) readBody(raw string) string {
	return words(reRiftboundNumber.ReplaceAllString(raw, " "))
}

// pool answers the products a number may name, whatever their name: those
// with the number; with it and a star, which only a title calling the copy
// signed names; and for a number of digits alone, those numbered with
// letters before the digits it ends with ("#001" of "T1A001").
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
	for _, set := range slices.Sorted(maps.Keys(r.aliases)) {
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

// inNamedSet keeps the products whose set the title names: by a phrase of
// the set, a set named inside another's name losing to it ("Origins" to
// "Origins Proving Grounds"); by the promo words, for a promotional set;
// or, for a promotional set's product, by spelling every tag it carries.
func (r *Riftbound) inNamedSet(named []*riftboundCard, body string) []*riftboundCard {
	spelled := map[*riftboundCard]string{}
	for _, candidate := range named {
		if phrase := r.setNamed(body, candidate.set); phrase != "" {
			spelled[candidate] = phrase
		} else if slices.Contains(r.promoSets, candidate.set) && (r.saysPromo(body) || r.labelled(candidate, body)) {
			spelled[candidate] = ""
		}
	}
	var out []*riftboundCard
	for _, candidate := range named {
		phrase, found := spelled[candidate]
		if !found {
			continue
		}
		inside := false
		for other, longer := range spelled {
			if other.set != candidate.set && phrase != "" && longer != phrase && hasPhrase(longer, phrase) {
				inside = true
			}
		}
		if !inside {
			out = append(out, candidate)
		}
	}
	return out
}

// setNamed answers the phrase by which a body names a set, the longest it
// spells, "" when it names it by none.
func (r *Riftbound) setNamed(body, set string) string {
	for _, phrase := range r.setPhrases[set] {
		if hasPhrase(body, phrase) {
			return phrase
		}
	}
	return ""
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

// uncarried reports whether the title names a variant that no product with
// its number and name carries: a copy the catalog does not sell as a
// product of its own. The names and the set phrases are read first: the
// "Champion" of "T1 Worlds Champion" is the set's.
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
			return slices.ContainsFunc(variant.tags, func(tag string) bool { return slices.Contains(candidate.tags, tag) })
		})
		if !carried {
			return true
		}
	}
	return false
}

// resolve finds the product and printing a number and a title's body name:
// the name, variant, set, digits, year, tag and leftover-words gates, then
// the site's own resolution. stated is the house's number as read, "" for
// none, and independent whether the house's stated number is its own;
// language is the one the title names, "" for none.
func (r *Riftbound) resolve(verdict Verdict, number, stated string, independent bool, body string, years yearSpan, language string) Verdict {
	named := r.named(number, body)
	if number == "" || len(named) == 0 {
		verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
		return verdict
	}
	key := riftboundKey(number)
	if r.uncarried(named, body, key) {
		verdict.Status, verdict.Reason = Rejected, ReasonVariant
		return verdict
	}
	inSet := r.inNamedSet(named, body)
	if len(inSet) == 0 {
		verdict.Status, verdict.Reason = Rejected, ReasonNoSetOverlap
		return verdict
	}
	verdict.Method, verdict.Score = methodNumberNameSet, 1
	if digitsOnly(strings.TrimSuffix(riftboundKey(number), riftboundStar)) {
		// Digits alone name a card only where one card of the set has them
		// and the name: the T1 bundles hold Ambessa as T1A001 and T1S001.
		for _, inOneSet := range r.bySet(inSet) {
			if len(keysOf(inOneSet)) > 1 {
				verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonSeveralCards, r.productsOf(inOneSet)
				return verdict
			}
		}
	}
	var ofYear []*riftboundCard
	for _, candidate := range inSet {
		if candidate.setYear == 0 || years.near(candidate.setYear, riftboundYearsApart) {
			ofYear = append(ofYear, candidate)
		}
	}
	if len(ofYear) == 0 {
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonYear, r.productsOf(inSet)
		return verdict
	}
	var tagged, kept []*riftboundCard
	for _, candidate := range ofYear {
		rest := r.rest(candidate, body, key)
		if !r.titled(candidate, rest, key, language) || r.plainAmongLabelled(candidate, body) {
			continue
		}
		tagged = append(tagged, candidate)
		if left, _ := r.unexplained(candidate, rest); len(left) == 0 {
			kept = append(kept, candidate)
		}
	}
	switch {
	case len(tagged) == 0:
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonVariant, r.productsOf(ofYear)
		return verdict
	case len(kept) == 0:
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonUnexplained, r.productsOf(tagged)
		return verdict
	case len(kept) > 1:
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonSeveralCards, r.productsOf(kept)
		return verdict
	}
	chosen := kept[0]
	if chosen.product == 0 {
		// The title names a printing TCGplayer does not sell: there is no
		// product to file it under, and its siblings are other products.
		verdict.Status, verdict.Reason = Unmatched, ReasonNoCard
		return verdict
	}
	if slices.ContainsFunc(chosen.tags, func(tag string) bool { return slices.Contains(r.neverImplied, tag) }) {
		// A serial-numbered copy: the catalog states one product for every
		// serial of the run, and a low serial is priced apart.
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonVariant, []int64{chosen.product}
		return verdict
	}
	if chosen.overnumberedCopy && !strings.HasSuffix(chosen.key, riftboundStar) && !r.statesUnsigned(chosen, stated, independent) {
		// Fanatics' "Overnumbered Ahri #303", with no star stated, and Alt's
		// "Overnumber Yone #233", stated "233", were photographed as the
		// signed copies: a title that does not call the copy signed does not
		// say it is not. Only a stated number without the star does, from a
		// house whose stated number is its own. That holds of every
		// overnumbered copy, whether or not the title says "Overnumbered"
		// and whether or not the catalog lists a signed twin: a catalog that
		// lists none (Radiance's Ekko #177), or lists it under another
		// number (Jarvan IV's at #179*), is no evidence the slab is unsigned.
		verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, ReasonVariant, r.productsOf(append(r.signedTwins(chosen), chosen))
		return verdict
	}
	_, printing := r.unexplained(chosen, r.rest(chosen, body, key))
	return r.printed(verdict, chosen, printing)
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
		if key := strings.TrimSuffix(candidate.key, riftboundStar); !slices.Contains(out, key) {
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
		for _, phrase := range entry.phrases {
			for hasPhrase(text, phrase) {
				text = without(text, phrase)
			}
		}
	}
	return text
}

// rest answers a title's body without the product's name, the words its
// number explains and every phrase that names its set; for a promo, also
// without the promo words and the phrases of the sets that are not
// promotional, the season it came out in. A promo's title naming one
// organized-play program ("Summoner Skirmish") takes the copy the catalog
// files for another ("Release Event") where the catalog holds no copy of
// the program named: an accepted risk while the catalog holds most
// programs' copies; a program word the data does not list is unexplained.
func (r *Riftbound) rest(candidate *riftboundCard, body, key string) string {
	rest := r.numbered(candidate, r.unnamed(candidate, body), key)
	for _, phrase := range r.setPhrases[candidate.set] {
		for hasPhrase(rest, phrase) {
			rest = without(rest, phrase)
		}
	}
	if !candidate.promo {
		return rest
	}
	for _, phrase := range slices.Concat(r.promoWords, r.programWords, r.seasonPhrases) {
		for hasPhrase(rest, phrase) {
			rest = without(rest, phrase)
		}
	}
	return rest
}

// titled reports whether the title names a product exactly: every variant
// phrase it carries names one of the product's tags, every tag of the
// product is one the title names or covers or its number implies, and the
// product is of the language the title names. key is the number read.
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
		for hasPhrase(rest, variant.phrase) {
			rest = without(rest, variant.phrase)
		}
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

// plainAmongLabelled reports whether a promo carrying no tag shares its set,
// number and name with promos that carry one, and the title names its set
// only by the promo words: the organized-play set holds Ahri #255 as the
// Release Event copy and as the Metal Best Of and Prize Wall ones, and the
// houses name every one by its program. "Promo Ahri #255" names none of
// them.
func (r *Riftbound) plainAmongLabelled(candidate *riftboundCard, body string) bool {
	if !slices.Contains(r.promoSets, candidate.set) || len(candidate.card.PromoTypes) > 0 || r.setNamed(body, candidate.set) != "" {
		return false
	}
	return slices.ContainsFunc(r.byKey[candidate.key], func(other *riftboundCard) bool {
		return other.set == candidate.set && other.name == candidate.name && len(other.card.PromoTypes) > 0
	})
}

// implied reports whether a product's tag needs no word of the title: a tag
// its set implies; the overnumbered tag of a number past the set's run; and
// any tag of a product whose number, letters or star and all, is the one
// read and is shared by no other product of its set and name (the star of
// a signed copy, the "b" of the GG EZ Teemo). A serial-numbered product is
// refused whatever names it (resolve).
func (r *Riftbound) implied(candidate *riftboundCard, tag, key string) bool {
	switch {
	case slices.Contains(candidate.impliedTags, tag):
		return true
	case tag == r.overnumbered && candidate.pastRun:
		return true
	}
	return key == candidate.key && candidate.unique && !digitsOnly(key)
}

// unexplained answers the words of a title's body, without the product's
// name and set, that the product does not account for: its variant
// phrases, its rarity, its language, a printing word, the words harmless on
// its tags and set, and the harmless descriptions. It also answers the
// printing a word names, "" for none.
func (r *Riftbound) unexplained(candidate *riftboundCard, rest string) ([]string, string) {
	for _, variant := range r.variants {
		for hasPhrase(rest, variant.phrase) {
			rest = without(rest, variant.phrase)
		}
	}
	printing := ""
	for _, phrase := range sortedLongestFirst(r.printings) {
		if hasPhrase(rest, phrase) {
			printing = r.printings[phrase]
			rest = without(rest, phrase)
		}
	}
	for _, phrase := range sortedLongestFirst(r.rarities) {
		if r.rarities[phrase] == candidate.card.Rarity {
			for hasPhrase(rest, phrase) {
				rest = without(rest, phrase)
			}
		}
	}
	for _, phrase := range sortedLongestFirst(r.languages) {
		if r.languages[phrase] == candidate.card.Language {
			for hasPhrase(rest, phrase) {
				rest = without(rest, phrase)
			}
		}
	}
	explained := slices.Clone(r.setHarmless[candidate.set])
	for _, tag := range candidate.tags {
		explained = append(explained, r.tagWords[tag]...)
	}
	for _, phrase := range slices.Concat(explained, r.harmless) {
		for hasPhrase(rest, phrase) {
			rest = without(rest, phrase)
		}
	}
	return slices.DeleteFunc(strings.Fields(rest), func(word string) bool { return word == gap }), printing
}

// printed answers the verdict for the product chosen: its one printing, or
// the one the title's printing word names, resolved through the site's own
// call.
func (r *Riftbound) printed(verdict Verdict, chosen *riftboundCard, printing string) Verdict {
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
	cardID, err := r.backend.Match(&matcher.InputCard{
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
func (r *Riftbound) productsOf(cards []*riftboundCard) []int64 {
	var out []int64
	for _, candidate := range cards {
		if candidate.product != 0 && !slices.Contains(out, candidate.product) {
			out = append(out, candidate.product)
		}
	}
	slices.Sort(out)
	return out
}
