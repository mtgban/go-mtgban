package slabtitle

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The Pokemon marketplace reading's set evidence beyond a set's name: the
// codes a grader's label writes for a set, the years each Black Star promo set
// was printed, and the error copies the catalog sells apart from their card,
// with data/market_pokemon.json, which lists them.

// reLabelCode is the code before a set's name in the catalog ("SV10:"), one
// with digits, which an era's code alone ("SV:") is not.
var reLabelCode = regexp.MustCompile(`^([A-Za-z]{2,5}[0-9]{1,2}[a-z]?)\s*:`)

// minSetCode is the fewest letters a set code is read by: two-letter codes
// are words ("EX", "MT" of "NM-MT", "SV" an era).
const minSetCode = 3

// newSetCodes answers the codes of each set (setCodes) and the sets of each
// code: the catalog's code of the set and the one before its name, but a code
// shorter than minSetCode or one the reading knows as a card's or a set's
// words (known: "MEW" is a name).
func newSetCodes(p *Pokemon, known []string) (map[string][]string, map[string][]string) {
	setCodes, codeSets := map[string][]string{}, map[string][]string{}
	knownWords := map[string]bool{}
	for _, phrase := range known {
		knownWords[phrase] = true
	}
	add := func(set, code string) {
		code = strings.ToLower(code)
		if len(code) < minSetCode || knownWords[code] || slices.Contains(setCodes[set], code) {
			return
		}
		setCodes[set] = append(setCodes[set], code)
		codeSets[code] = append(codeSets[code], set)
	}
	named := map[string]string{}
	for _, cards := range p.byNumber {
		for _, candidate := range cards {
			code := candidate.card.SetCode
			add(candidate.set, code)
			if _, seen := named[code]; !seen {
				named[code] = ""
				if set, err := p.backend.GetSet(code); err == nil {
					named[code] = set.Name
				}
			}
			if letters := reLabelCode.FindStringSubmatch(named[code]); letters != nil {
				add(candidate.set, letters[1])
			}
		}
	}
	for code := range codeSets {
		slices.Sort(codeSets[code])
	}
	return setCodes, codeSets
}

// codedSets answers the sets the set codes a title's words write name; a code
// that is a word too names its set only where the title writes it as a label
// does (labelled, lower case).
func (m *PokemonMarket) codedSets(body string, labelled []string) []string {
	var sets []string
	for _, word := range strings.Fields(body) {
		if m.wordCodes[word] && !slices.Contains(labelled, word) {
			continue
		}
		for _, set := range m.codeSets[word] {
			if !slices.Contains(sets, set) {
				sets = append(sets, set)
			}
		}
	}
	return sets
}

// withoutCodes answers a title's words without the set's codes: a grader's
// label writes them for the set ("DRI EN Destined Rivals").
func (m *PokemonMarket) withoutCodes(text, set string) string {
	for _, code := range m.setCodes[set] {
		text = without(text, code)
	}
	return text
}

// marketPokemonData is the Pokemon marketplace reading's own word list.
const marketPokemonData = "data/market_pokemon.json"

// marketPokemonFile is data/market_pokemon.json.
type marketPokemonFile struct {
	// marketFile holds the words Pokemon sellers write that the shared file
	// does not ("WoTC", "ACE SPEC", "♀"), which it adds to (marketFile.with).
	marketFile
	// Aliases rewrite how sellers name a set ("151") or an era ("S&V") into
	// the catalog's name, and "FA" into "full art", spelled by words; the
	// house's aliases apply first.
	Aliases []alias `json:"aliases"`
	// PromoCodes map the letters sellers write before a promo set's number
	// ("SVP 045") to the set, where the catalog numbers its cards without
	// them; a code naming no promo set is an error.
	PromoCodes map[string]string `json:"promo_codes"`
	// PromoEras are the Black Star promo sets in the order they were printed,
	// each printed from its first year to the next one's; a set naming no
	// promo set is an error.
	PromoEras []string `json:"promo_eras"`
	// WordCodes are the set codes that are English or sellers' words too
	// ("Gen", "Pop", "Pre" of "Pre Release"): set evidence only written as a
	// grader's label writes them, right before a language ("PAL EN", "Pal
	// EN-", "PRE-EN"). A code naming no set is an error.
	WordCodes []string `json:"word_codes"`
	// ErrorPrints are the copies the catalog sells apart from a card of the
	// same set, number and name for a printing error its records do not tell
	// (Base Set's Black Dot Error Charizard), by product id, each with the
	// words a seller names the error by; a title naming none is the card. A
	// product of no such card is an error.
	ErrorPrints map[string][]string `json:"error_prints"`
	// Languages are the words sellers write for a language other than
	// English that the house does not ("JPN"), spelled by words.
	Languages []string `json:"languages"`
	// NotLanguages are the catalog's names holding a language word that name
	// no language ("JP Exclusive" of a set), read before the language words.
	NotLanguages []string `json:"not_languages"`
}

// newErrorPrints answers the error copies of ErrorPrints by product, their
// words spelled; a product no card of the catalog shares a set, number and
// name with is an error.
func newErrorPrints(p *Pokemon, prints map[string][]string) (map[int64][]string, error) {
	out := make(map[int64][]string, len(prints))
	for id, phrases := range prints {
		product, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("error print %q: %w", id, err)
		}
		if !p.hasTwin(product) {
			return nil, fmt.Errorf("error print %d is no copy of another product's card", product)
		}
		for _, phrase := range phrases {
			out[product] = append(out[product], words(phrase))
		}
	}
	return out, nil
}

// hasTwin reports whether a product's card shares its set, number and name
// with another product's.
func (p *Pokemon) hasTwin(product int64) bool {
	for _, cards := range p.byNumber {
		for _, card := range cards {
			if card.product == product && slices.ContainsFunc(cards, func(other *pokemonCard) bool {
				return other.product != product && other.set == card.set && other.name == card.name
			}) {
				return true
			}
		}
	}
	return false
}

// withoutErrorPrints drops the error copies (errorPrints) a title names by
// none of their words, where their card is among the cards too.
func (m *PokemonMarket) withoutErrorPrints(cards []*pokemonCard, body string) []*pokemonCard {
	return slices.DeleteFunc(slices.Clone(cards), func(candidate *pokemonCard) bool {
		phrases, isError := m.errorPrints[candidate.product]
		if !isError || slices.ContainsFunc(phrases, func(phrase string) bool { return hasPhrase(body, phrase) }) {
			return false
		}
		return slices.ContainsFunc(cards, func(other *pokemonCard) bool {
			_, otherError := m.errorPrints[other.product]
			return !otherError && other.set == candidate.set && other.name == candidate.name &&
				other.number == candidate.number
		})
	})
}

// newWordCodes answers the pattern finding the word codes written as a label
// writes them, and the codes; a code naming no set is an error.
func newWordCodes(codes []string, codeSets map[string][]string) (*regexp.Regexp, map[string]bool, error) {
	words := map[string]bool{}
	quoted := make([]string, 0, len(codes))
	for _, code := range codes {
		code = strings.ToLower(code)
		if len(codeSets[code]) == 0 {
			return nil, nil, fmt.Errorf("%s: word code %q names no set", marketPokemonData, code)
		}
		words[code] = true
		quoted = append(quoted, regexp.QuoteMeta(code))
	}
	if len(quoted) == 0 {
		return nil, words, nil
	}
	return regexp.MustCompile(`(?i)\b(` + strings.Join(quoted, "|") + `)[\s-]*en\b`), words, nil
}

// labelledCodes answers, lower case, the word codes a title writes as a label
// writes them ("PAL EN-Paldea Evolved").
func (m *PokemonMarket) labelledCodes(title string) []string {
	if m.labelled == nil {
		return nil
	}
	var out []string
	for _, found := range m.labelled.FindAllStringSubmatch(title, -1) {
		out = append(out, strings.ToLower(found[1]))
	}
	return out
}

// promoEra is the years a Black Star promo set was printed: from its first
// year to the next set's first (0 for the last).
type promoEra struct {
	first, last int
}

// newPromoEras answers the years each of the promo sets was printed, in order.
func newPromoEras(p *Pokemon, sets []string) (map[string]promoEra, error) {
	firstYears := map[string]int{}
	for _, cards := range p.byNumber {
		for _, candidate := range cards {
			if candidate.promoSet {
				firstYears[candidate.set] = candidate.setYear
			}
		}
	}
	out := map[string]promoEra{}
	for i, set := range sets {
		spelled := words(set)
		first, ok := firstYears[spelled]
		if !ok {
			return nil, fmt.Errorf("%s: promo era %q is no promo set", marketPokemonData, set)
		}
		era := promoEra{first: first}
		if i+1 < len(sets) {
			era.last = firstYears[words(sets[i+1])]
		}
		out[spelled] = era
	}
	return out, nil
}

// outOfEra reports whether a year a title states falls outside the years the
// promo sets of every card were printed: a "2023 Black Star Promo" is no
// card of the 1999 set. A card of a set with no era, or no year, is in it;
// byNumbers asks it only of a number with no letters naming its set, as
// "SM241" names its own.
func (m *PokemonMarket) outOfEra(inSet []*pokemonCard, year int) bool {
	if year == 0 {
		return false
	}
	return !slices.ContainsFunc(inSet, func(candidate *pokemonCard) bool {
		era, listed := m.promoEras[candidate.set]
		return !listed || (year >= era.first && (era.last == 0 || year <= era.last))
	})
}
