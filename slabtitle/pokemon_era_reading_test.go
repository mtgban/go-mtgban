package slabtitle

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// TestPokemonAHouseEraReadsAsItsFirstSetsName holds the house era rule
// (house_era_sets) to what it promises for every card of each era's first set:
// a title naming the era alone ("Sun & Moon Dragonite #96") reads exactly as
// the same title naming the set ("SM Base Set Dragonite #96"), with or without
// the era's year and with each of the card's printings written or none, except
// that a card of the same name and number in another expansion of the era
// (Unbroken Bonds' Arcanine #22 beside SM Base Set's) leaves the title
// ambiguous among them. A copy sold in a set that is no expansion (a Prize
// Pack, a deck's or a blister's copy) is decided as it is for the set's name.
func TestPokemonAHouseEraReadsAsItsFirstSetsName(t *testing.T) {
	p := pokemon(t)
	if len(p.houseEras) == 0 {
		t.Fatal("the house matcher holds no house era")
	}
	for _, era := range p.houseEras {
		var cards []*pokemonCard
		for _, indexed := range p.byNumber {
			for _, card := range indexed {
				if card.set == era.Set && !slices.Contains(cards, card) {
					cards = append(cards, card)
				}
			}
		}
		if len(cards) < 100 {
			t.Fatalf("%q holds %d cards; the test reads too few", era.Set, len(cards))
		}
		titles, exceptions, failures := 0, 0, 0
		for _, card := range cards {
			twins := eraExpansionTwins(p, era, card)
			if len(twins) > 0 {
				exceptions++
			}
			// Each printing's wording, and none.
			wordings := []string{""}
			for _, finish := range printingsOf(card.card) {
				wordings = append(wordings, finishWording(finish))
			}
			slices.Sort(wordings)
			// The year the card's set came out, and none.
			for _, year := range []int{card.setYear, 0} {
				for _, finish := range slices.Compact(wordings) {
					opening := ""
					if year != 0 {
						opening = fmt.Sprintf("%d ", year)
					}
					title := func(set string) string {
						return strings.Join(strings.Fields(fmt.Sprintf("%sPokemon %s %s %s #%s PSA 10",
							opening, set, finish, card.card.Name, card.number)), " ")
					}
					bare, named := title(era.Era), title(era.Set)
					got, want := p.Match(row(bare)), p.Match(row(named))
					titles++
					if len(twins) > 0 {
						both := slices.Concat([]int64{card.product}, productsOf(twins))
						if got.Status != Ambiguous || got.Reason != ReasonSeveralCards ||
							slices.ContainsFunc(both, func(product int64) bool { return !slices.Contains(got.Candidates, product) }) {
							failures++
							t.Errorf("%q: got %s %s %d %v, want ambiguous several_cards holding %v",
								bare, got.Status, got.Reason, got.ProductID, got.Candidates, both)
						}
						continue
					}
					if got.Status != want.Status || got.Reason != want.Reason || got.ProductID != want.ProductID ||
						got.Printing != want.Printing || !slices.Equal(got.Candidates, want.Candidates) {
						failures++
						t.Errorf("%q: got %s %s %d %q %v; %q gets %s %s %d %q %v", bare,
							got.Status, got.Reason, got.ProductID, got.Printing, got.Candidates, named,
							want.Status, want.Reason, want.ProductID, want.Printing, want.Candidates)
					}
				}
			}
		}
		t.Logf("%s: %d cards, %d titles, %d cards with a twin in another expansion of the era, %d failures",
			era.Set, len(cards), titles, exceptions, failures)
	}
}

// eraExpansionTwins answers the cards of the same name and number as a card
// of an era's first set in another expansion of the era (expansionNames, out
// within the era's years), which the era alone does not tell from it.
func eraExpansionTwins(p *Pokemon, era houseEra, card *pokemonCard) []*pokemonCard {
	var twins []*pokemonCard
	for _, other := range p.byNumber[card.number] {
		dated := copyYear(other, card)
		if other.set != card.set && other.name == card.name && slices.Contains(p.expansionNames, other.set) &&
			dated >= era.From && dated <= era.To && !copyOf(other, card) && !other.card.IsOversized &&
			!slices.Contains(twins, other) {
			twins = append(twins, other)
		}
	}
	return twins
}

// finishWording answers the words a house writes a printing with ("" for a
// Normal card, which it writes no word for).
func finishWording(finish matcher.Finish) string {
	switch finish.TCGplayer {
	case finishHolofoil:
		return "Holo"
	case "Reverse Holofoil":
		return "Reverse Holo"
	}
	return ""
}

func TestPokemonHouseEraSetsRefuseWhatTheyCannotRead(t *testing.T) {
	// Each fault in house_era_sets is named for what it is.
	p := ownMatcher(t, matcher.GamePokemon, NewPokemon)
	for _, tt := range []struct {
		era  houseEra
		want string
	}{
		{houseEra{Era: "xy", Set: "xy base set", From: 2014, To: 2016}, "already maps"},
		{houseEra{Era: "sun and moon", Set: "sun and moon base set", From: 2017, To: 2019}, "names no set"},
		{houseEra{Era: "sun and moon", Set: "sm base set", From: 2019, To: 2017}, "no span of years"},
		{houseEra{Era: "sun and moon", Set: "sm base set", From: 0, To: 2019}, "no span of years"},
	} {
		p.houseEras = []houseEra{tt.era}
		_, err := p.withHouseEras()
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%+v: got %v, want an error saying %q", tt.era, err, tt.want)
		}
	}
}

// Alt writes "Hs" for a HeartGold & SoulSilver-era set (house_aliases), read
// in the house reading only. Every title below is a real Alt title, unless
// its comment says it is written for the test.

func TestPokemonReadsAltsHsForTheHeartGoldSoulSilverEra(t *testing.T) {
	expectMatches(t, pokemon(t), []matchedAs{
		{"2010 Pokemon Hs Triumphant Holo Altaria #2 PSA 9", 83518, finishHolofoil},
		{"2010 Pokemon Hs Triumphant Reverse Holo Lickilicky #38 PSA 9", 86714, "Reverse Holofoil"},
	})
}

func TestPokemonReadsHsOnlyOnACardOfItsEra(t *testing.T) {
	// "Hs" names the HeartGold & SoulSilver era only on a card of a set that
	// came out in the era's years (2010 to 2011): elsewhere it is a word left
	// over, as before it was read. Written for the test.
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2023 Pokemon Scarlet & Violet 151 Hs Holo Charizard Ex #199 PSA 10", Ambiguous, ReasonUnexplained, 0, "",
			[]int64{517045}},
		{"2009 Pokemon Platinum Hs Arceus #AR1 PSA 10", Ambiguous, ReasonUnexplained, 0, "", []int64{83592}},
		{"2023 Pokemon SV Hs Promo Pikachu #27 PSA 10", Ambiguous, ReasonUnexplained, 0, "", []int64{500263}},
	})
}
