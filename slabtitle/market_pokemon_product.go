package slabtitle

import (
	"slices"
	"strings"
)

// methodProductRecord names the rule of every verdict on a marketplace's own
// product record.
const methodProductRecord = "product_record"

// holoFinishes are the finishes a marketplace's Finish field speaks to; the
// edition and Shadowless are no field of its record, so its title tells them.
var holoFinishes = []string{finishReverseHolo, finishNonHolo, finishHolo}

// PokemonMarketProduct matches a marketplace's own record of a Pokemon card
// (ProductRow): its stated number, name, set and finish read as the
// marketplace reading reads a seller's title (byNumbers), with no graded gate
// and no slab, as a product is a card, not a copy.
type PokemonMarketProduct struct {
	market *PokemonMarket
}

// NewPokemonMarketProduct makes the reading of Pokemon product records from
// the marketplace reading of titles, through whose index it reads.
func NewPokemonMarketProduct(market *PokemonMarket) *PokemonMarketProduct {
	return &PokemonMarketProduct{market: market}
}

// Match finds the card and printing a product record names. A record in a
// language other than English, or stating none, is refused; one whose number
// names no card of its name is Unmatched; one the rules cannot settle to one
// product and printing is Ambiguous. Every verdict names methodProductRecord
// and carries no slab.
func (m *PokemonMarketProduct) Match(row ProductRow) Verdict {
	verdict := Verdict{Status: Rejected, Reason: ReasonLanguage}
	if strings.EqualFold(strings.TrimSpace(row.Language), languageEnglish) {
		read := m.read(row)
		reading := &titleReading{}
		verdict = Verdict{Status: Unmatched, Reason: ReasonNoCard}
		if m.namesACard(read.numbers, row.Name, row.Set) {
			verdict = m.unsettled(eitherPass(m.market.byNumbers(reading, read, false), func() Verdict {
				return m.market.byNumbers(reading, read, true)
			}), read)
			verdict = m.exLeft(verdict, row.Title, read)
		}
	}
	verdict.Method = methodProductRecord
	verdict.Grader, verdict.Grade, verdict.GradeLabel = "", 0, ""
	return verdict
}

// unsettled answers a match with what a record leaves open where the house
// would settle it: a record names no edition and no Shadowless, so a card
// sold as Base Set and Base Set Shadowless products whose title says neither
// Shadowless nor Unlimited is ambiguous between them (ReasonNoSetOverlap),
// and a product sold as 1st Edition and Unlimited whose title names neither
// is ambiguous between its printings (ReasonPrinting).
func (m *PokemonMarketProduct) unsettled(verdict Verdict, read marketReading) Verdict {
	if verdict.Status != Matched {
		return verdict
	}
	stated := parseFinishes(strings.Join(read.parts, " "))
	if slices.Contains(stated, finishFirstEdition) || slices.Contains(stated, finishUnlimited) {
		return verdict
	}
	card := m.matchedCard(verdict, read)
	if card == nil {
		return verdict
	}
	matched := verdict.ProductID
	open := func(reason string, candidates []int64) Verdict {
		verdict.ProductID, verdict.Printing, verdict.CardID = 0, "", ""
		return ambiguous(verdict, reason, candidates)
	}
	if !slices.Contains(stated, finishShadowless) {
		for _, other := range m.market.pokemon.byNumber[card.number] {
			if other.name == card.name && other.set == card.set+" "+finishShadowless {
				return open(ReasonNoSetOverlap, slices.Sorted(slices.Values([]int64{matched, other.product})))
			}
		}
	}
	var first, unlimited bool
	for _, printing := range printingsOf(card.card) {
		first = first || strings.HasPrefix(printing.TCGplayer, printingFirstEdition)
		unlimited = unlimited || strings.HasPrefix(printing.TCGplayer, printingUnlimited)
	}
	if first && unlimited {
		return open(ReasonPrinting, []int64{matched})
	}
	return verdict
}

// matchedCard answers the card of the record's numbers a match is sold
// under, nil for none.
func (m *PokemonMarketProduct) matchedCard(verdict Verdict, read marketReading) *pokemonCard {
	var card *pokemonCard
	for _, number := range read.numbers {
		for _, candidate := range m.market.pokemon.byNumber[number.number] {
			if candidate.product == verdict.ProductID {
				card = candidate
			}
		}
	}
	return card
}

// exLeft answers a match whose record's title calls its card by its name and
// "ex" ("Blastoise ex 2/100") where the card is no ex card: the "ex" is its
// EX-era set's only right before the set's name ("Blastoise EX Crystal
// Guardians"), and elsewhere a word the card leaves (ReasonUnexplained).
func (m *PokemonMarketProduct) exLeft(verdict Verdict, title string, read marketReading) Verdict {
	if verdict.Status != Matched {
		return verdict
	}
	card := m.matchedCard(verdict, read)
	spelled := words(m.market.prepare(title))
	if card == nil || !hasPhrase(spelled, card.name+" "+wordEx) || hasPhrase(spelled, card.name+" "+card.set) {
		return verdict
	}
	product := verdict.ProductID
	verdict.ProductID, verdict.Printing, verdict.CardID = 0, "", ""
	return ambiguous(verdict, ReasonUnexplained, []int64{product})
}

// The words TCGplayer's printings of an edition begin with.
const (
	printingFirstEdition = "1st Edition"
	printingUnlimited    = "Unlimited"
)

// read answers a record as the marketplace reading's lookups take a title
// (marketReading): the stated number, else the title's numbers; the stated
// name, set and finish as parts of their own; and the title's other words,
// less the stated name's and set's, so that the title names what no field
// states (the name, the set, the edition, Shadowless) and a word in it no
// rule explains leaves the record unmatched. A stated finish the house has no
// word for ("Regular") tells nothing, as an empty one does, and the title's
// finish words count; a stated one it has a word for stands over the title's.
func (m *PokemonMarketProduct) read(row ProductRow) marketReading {
	market := m.market
	title := market.prepare(row.Title)
	titleNumbers, titleParts, _ := market.numbers.read(title, nil)
	// The title's numbers go after the stated one, so that one naming
	// another card is two cards.
	numbers := m.recordNumbers(row.Number)
	for _, number := range titleNumbers {
		if !slices.ContainsFunc(numbers, func(stated titleNumber) bool { return stated.number == number.number }) {
			numbers = append(numbers, number)
		}
	}

	name, set, finish := market.prepare(row.Name), market.prepare(row.Set), market.prepare(row.Finish)
	finishTold := slices.ContainsFunc(parseFinishes(finish), func(read string) bool {
		return slices.Contains(holoFinishes, read)
	})
	if !finishTold {
		finish = ""
	}
	var fromTitle []string
	for _, part := range titleParts {
		if finishTold {
			part = withoutFinishes(part, holoFinishes, false)
		}
		spelled := words(part)
		for _, stated := range []string{words(name), words(set)} {
			if stated != "" {
				spelled = withoutAll(spelled, stated)
			}
		}
		fromTitle = append(fromTitle, strings.Split(spelled, gap)...)
	}
	// The title's words go between the set and the finish, so a set and its
	// Shadowless read as one name ("Base Set Shadowless").
	parts := slices.Concat([]string{name, set}, fromTitle, []string{finish})
	return marketReading{numbers: numbers, parts: parts, record: true}
}

// namesACard reports whether one of the numbers names a card of the stated
// name, read plainly or widened as byNumbers reads it, with the stated set (a
// promo's number without its letters names its card only beside its set); a
// record stating no name leaves that to its title. The title's words never
// stand in for a stated name: a record whose number and name disagree names
// no card. The stated name is the card's whole name, read alone: no word of
// it is the set's (the "ex" of "Blastoise ex" beside EX Crystal Guardians).
func (m *PokemonMarketProduct) namesACard(numbers []titleNumber, name, set string) bool {
	if strings.TrimSpace(name) == "" {
		return true
	}
	prepared := m.market.prepare(name)
	parts := []string{prepared, m.market.prepare(set)}
	return slices.ContainsFunc([]bool{false, true}, func(widened bool) bool {
		body, _ := m.market.pokemon.readPieces(parts, widened)
		alone, _ := m.market.pokemon.readPieces([]string{prepared}, widened)
		whole := []string{words(prepared), strings.Join(strings.Fields(unseamed(alone)), " ")}
		return slices.ContainsFunc(numbers, func(number titleNumber) bool {
			return slices.ContainsFunc(m.market.numberCards(number, body, parts, widened), func(card *pokemonCard) bool {
				return slices.Contains(whole, card.name)
			})
		})
	})
}

// recordNumbers answers the collector numbers a record's number field states:
// it is read as a title's "#" number, so a bare number ("4", "004") is one, as
// are "4/102" and a promo's code; a field naming none answers none.
func (m *PokemonMarketProduct) recordNumbers(stated string) []titleNumber {
	stated = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(stated), "#"))
	if stated == "" {
		return nil
	}
	numbers, _, _ := m.market.numbers.read("#"+stated, nil)
	return numbers
}
