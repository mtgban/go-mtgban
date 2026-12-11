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

// houseOnly is what only the house reading of a title reads. The marketplace
// reads through a copy whose houseOnly is the zero value (withoutHouseReading),
// so a field added here is cleared with the rest.
type houseOnly struct {
	// houseAliases are HouseAliases spelled by words, a second reading beside the
	// plain one (Match); cardRenames are the From phrases of those renaming a card
	// (RenamesCard), and eraAliases those held to an era's years (Years).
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
	// houseSeries are the HouseSeriesNumbers the catalog bears out and houseBoxes
	// HouseBoxWordings; refusesRanges refuses a "#1-30" range (listsARange), and
	// readsStamps reads a stamped copy a title names (stampedCopy, stampNamed).
	houseSeries []houseSeries
	houseBoxes  []houseBox
	// houseBoxTitles are HousePromoBoxTitles' titles spelled by words, longest
	// first (readBoxTitles), and boxEventTypes HouseBoxEventTypes.
	houseBoxTitles []string
	boxEventTypes  []string
	refusesRanges  bool
	readsStamps    bool
	// finishVariants are the HouseFinishVariants some card carries and finishWords
	// their words, for soleFinishCopy; nameNumbers counts the numbered products of
	// each name and number (nameNumberKey), for it and soleNamedPromo.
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

// eitherReading settles a title read with the house aliases and without: the
// one match or both's same printing, else Ambiguous (ReasonSeveralCards, or
// ReasonPrinting on one product). Where neither matched, the aliased reading
// answers, unless only the plain one is open among cards: its candidates stand.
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

// housedPromoYear refuses (ReasonYear) a match a card-renaming house alias
// made of a promo of a set the title does not spell, out more than
// maxYearsApart from the title's year ("Birthday Pikachu" of 2021).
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

// houseRejected reports whether a text holds a house reject phrase.
func (p *Pokemon) houseRejected(text string) bool {
	return slices.ContainsFunc(p.houseRejects, func(phrase string) bool { return hasPhrase(text, phrase) })
}

// loneProduct reports whether the catalog sells a card as one product: no
// other product of its name and number, none of its name in a set of copies
// (houseCopySets), no stamped copy of its name (stampType), in any set.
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

// houseWordsOf answers the house words a card's title may carry (house reading
// only), longest first, each where its gate admits the card.
func (p *Pokemon) houseWordsOf(card *pokemonCard) []string {
	// Three gates, as each word risks another copy: a box title says nothing
	// of the card, so no other numbered copy may exist (soleNamedPromo); a
	// rarity word, a twin in its set (soleInSet); a box or tin word, any
	// stamped, jumbo or other copy of the name (loneProduct).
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

// checkHouseWords switches off and reports (CatalogProblems) a house rarity or
// promo type no card is of, a finish variant no card carries, and every trait
// word where a house copy set names no set (loneProduct could not be trusted).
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
// unnamed is still the title's (house reading only): each a finish variant,
// sold only in foil, its name and number's one numbered product, off no series
// family the title names, and with no other variant named or hinted at.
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

// soleNamedPromo reports whether a box title may be read on a card (house
// reading only): a promo that is the one numbered product of its name and
// number (soleNamedCopy), not given out only at an event (boxEventTypes).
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

// houseSeriesEntry is a HouseSeriesNumbers entry: the wording the houses write
// a series number after ("Pikachu Rare #28"), its set and run From to To and,
// where each names a card, FirstCard (From's) and Rarity (the run's cards').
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

// newHouseSeries reads a HouseSeriesNumbers entry, an error where it is no
// wording, set or run. A run naming cards the catalog's cards of its rarity do
// not bear out answers a problem (CatalogProblems) and is not read.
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
