package slabtitle

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// The houses name the box a promo came in by its title ("Arcanine Evolution
// Box", "Paldea Adventure Chest"). In the house reading a box title of
// house_promo_box_titles explains its words on a promo the catalog sells as
// the one product of its set and number, with no other numbered product of
// its name and number in any set. The box the key names is not held to the
// promo: the card is fixed by its set, name and number. Every title below is
// a real Fanatics Collect or Alt title, unless its comment says it is written
// for the test.

func TestPokemonReadsTheBoxAPromoCameIn(t *testing.T) {
	expectMatches(t, pokemon(t), []matchedAs{
		{"2017 Pokemon XY Black Star Promo Arcanine Evolution Box Holo Mandibuzz BREAK #XY182 CGC 9 MINT", 126561,
			finishHolofoil},
		{"2017 Pokemon XY Black Star Promo Arcanine BREAK Evolution Box Alt Art Crobat BREAK #XY181 CGC 9", 126560,
			finishHolofoil},
		{"2015 Pokemon XY Promo Hoopa EX Legendary Collection Full Art White Kyurem #XY81 CGC 6 EXMT", 108611,
			finishHolofoil},
		{"2024 Pokemon Scarlet & Violet Promo Paldea Adventure Chest Pikachu #88 PSA 10 GEM MINT", 542481, finishHolofoil},
		{"2026 Pokemon Mega Evolution Black Star Promo Mega Charizard Tin Mega Charizard Y Ex #030 CGC 9", 680640,
			finishHolofoil},
		{"2025 Pokemon SV Promo Prismatic Evolution Super Premium Collection Eevee Ex #174 CGC 9 MINT", 632083,
			finishHolofoil},
		{"2024 Pokemon Sword and Shield Black Star Promo Holo Premium Collection Sea and Sky Rayquaza #029 PSA 10", 214240,
			finishHolofoil},
		{"2021 Pokemon Sword and Shield Black Star Venusaur Vs. Blastoise V Battle Deck Promo Blastoise V #SWSH101 PSA 9",
			232724, finishHolofoil},
		{"2023 Pokemon Sword & Shield Black Star Promo Trainer's Toolkit Arceus VSTAR #307 PSA 9 MINT", 499984,
			finishHolofoil},
		// Written for the test: the title names no card but inside the box's
		// title ("Blastoise V"); the card is fixed by its set and number alone,
		// as the name agrees with it.
		{"2021 Pokemon Sword and Shield Black Star Venusaur Vs. Blastoise V Battle Deck Promo #SWSH101 PSA 9", 232724,
			finishHolofoil},
		// Written for the test: the box title is explained on a sole promo the
		// box never held (the Terapagos box held no Pikachu #88). The card is
		// still the one its set, name and number fix, the only copy of it.
		{"2024 Pokemon Scarlet & Violet Promo Terapagos Ex Premium Collection Pikachu #88 PSA 10", 542481, finishHolofoil},
	})
}

func TestPokemonKeepsABoxTitleOffAPromoNoBoxHeld(t *testing.T) {
	// No box held a promo given out only at an event (house_box_event_types:
	// a prerelease, staff or league promo, a winner's): a box title stays a
	// word left over on it. Written for the test.
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2022 Pokemon Sword and Shield Black Star Promo Deoxys VMAX And VSTAR Battle Box Deoxys #170 PSA 10", Ambiguous,
			ReasonUnexplained, 0, "", []int64{253406}},
	})
}

func TestPokemonKeepsABoxTitleOffTheCardsName(t *testing.T) {
	// "Shiny M Gyarados" and "Shiny Mega Gyarados" are no box titles: each
	// ends in the start of "Gyarados EX", whose name it would take part of, so
	// the Magikarp the box held is no longer read through them either.
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2016 Pokemon XY Black Star Promo Shiny M Gyarados EX #XY106 PSA 10", Ambiguous, ReasonUnexplained, 0, "",
			[]int64{117701}},
		{"2016 Pokemon XY Black Star Promo Shiny Mega Gyarados Holo Magikarp #XY143 PSA 10", Ambiguous,
			ReasonUnexplained, 0, "", []int64{116779}},
		{"2016 Pokemon XY Black Star Promo Shiny M Gyarados Holo Magikarp #XY143 PSA 9 MINT", Ambiguous,
			ReasonUnexplained, 0, "", []int64{116779}},
	})
}

func TestPokemonKeepsABoxTitleOffACardItCannotExplain(t *testing.T) {
	// A box title explains nothing on a promo with another product of its name
	// and number (Arcanine BREAK XY180, Charizard & Braixen GX SM230), and a
	// word beside it that names another copy stays left over.
	p := pokemon(t)
	for _, title := range []string{
		"2017 Pokemon XY Black Star Promo Arcanine Evolution Box Holo Arcanine BREAK #XY180 CGC 8.5 NM-MT+",
		"2019 Pokemon SM Promo Tag Team Generations Premium Full Art Charizard & Braixen GX #SM230 CGC 9 MINT",
		// Written for the test.
		"2017 Pokemon XY Black Star Promo Arcanine Evolution Box Pokemon Center Holo Mandibuzz BREAK #XY182 CGC 9",
		"2017 Pokemon XY Black Star Promo Arcanine Evolution Box Staff Holo Mandibuzz BREAK #XY182 CGC 9",
		"2024 Pokemon Scarlet & Violet Promo Paldea Adventure Chest Costco Pikachu #88 PSA 10 GEM MINT",
	} {
		got := p.Match(row(title))
		if got.Status == Matched {
			t.Errorf("%q: matched %d %q", title, got.ProductID, got.Printing)
		}
	}
	// A set card is no promo: the box title stays left over. Written for the test.
	got := p.Match(row("2002 Pokemon Legendary Collection Paldea Adventure Chest Reverse Holo Slowpoke #93 PSA 9"))
	if got.Status != Ambiguous || got.Reason != ReasonUnexplained {
		t.Errorf("a set card: got %s %s %d, want ambiguous %s", got.Status, got.Reason, got.ProductID, ReasonUnexplained)
	}
}

func TestPokemonBoxTitlesNameSealedProductsAndNoCard(t *testing.T) {
	// Each box of house_promo_box_titles is a sealed product of the catalog,
	// and no title of one is a card's or a set's name, so that a title read as
	// a box never hides a second card. Nor does a title end in the start of
	// the name of a card it may be read on (soleNamedPromo), or open with the
	// end of one: read first, it would take part of that name ("Shiny M
	// Gyarados" of "Shiny M Gyarados EX", leaving "EX" an era word). A name
	// standing whole inside a title ("Blastoise V") is not taken part of.
	p := pokemon(t)
	if len(p.houseBoxTitles) == 0 {
		t.Fatal("the house matcher holds no box titles")
	}
	for _, card := range p.cardsOnce() {
		for _, title := range p.houseBoxTitles {
			if card.name == title || card.set == title {
				t.Errorf("box title %q is the name of %s #%s of %s", title, card.name, card.number, card.set)
			}
			overlap := partOfName(title, card.name)
			if overlap != "" && p.soleNamedPromo(card) {
				t.Errorf("box title %q takes %q of %q (%s #%s)", title, overlap, card.name, card.set, card.number)
			}
		}
	}
	if partOfName("shiny m gyarados", "gyarados ex") != "gyarados" || partOfName("v battle deck", "pikachu v") != "v" ||
		partOfName("venusaur vs blastoise v battle deck", "blastoise v") != "" {
		t.Error("partOfName misreads a box title against a card's name")
	}
	// The pinned catalog holds every box the data names, as a sealed product.
	var vocabulary pokemonWords
	err := readData("data/pokemon_words.json", &vocabulary)
	if err != nil {
		t.Fatal(err)
	}
	_, problems, err := p.readBoxTitles(vocabulary.HousePromoBoxTitles, vocabulary.HouseBoxEventTypes)
	if err != nil || len(problems) != 0 {
		t.Errorf("the pinned catalog: error %v, problems %q", err, problems)
	}
	read, problems, err := p.readBoxTitles(map[string][]string{"No Such Box Collection": {"no such box"},
		"Paldea Adventure Chest": {"paldea adventure chest"}}, nil)
	if err != nil || len(problems) != 1 || !strings.Contains(problems[0], "No Such Box Collection") ||
		!slices.Equal(read, []string{"paldea adventure chest"}) {
		t.Errorf("a box the catalog lacks: titles %q, problems %q, error %v, want it reported and dropped", read,
			problems, err)
	}
	_, _, err = p.readBoxTitles(map[string][]string{"Paldea Adventure Chest": nil}, nil)
	if err == nil {
		t.Error("a box with no title: no error")
	}
}

// pokemonWithSealedRenamed builds a Pokemon matcher over a copy of the pinned
// catalog whose sealed product named from is named to.
func pokemonWithSealedRenamed(t *testing.T, from, to string) *Pokemon {
	t.Helper()
	b := gametest.Backend(t, matcher.GamePokemon)
	copied := *b
	copied.UUIDs = maps.Clone(b.UUIDs)
	renamed := 0
	for _, uuid := range b.GetSealedUUIDs() {
		product := b.UUIDs[uuid]
		if product != nil && product.Name == from {
			changed := *product
			changed.Name = to
			copied.UUIDs[uuid] = &changed
			renamed++
		}
	}
	if renamed == 0 {
		t.Fatalf("the pinned catalog holds no sealed product %q", from)
	}
	p, err := NewPokemon(&copied)
	if err != nil {
		t.Fatalf("a catalog with %q renamed: %v", from, err)
	}
	return p
}

func TestPokemonBoxTitlesOfARenamedProductAreReportedAndNotRead(t *testing.T) {
	// A datastore that renames a box's sealed product does not stop the
	// matcher, nor the marketplace's: that box's titles explain nothing and
	// are reported, and every other box's are still read.
	p := pokemonWithSealedRenamed(t, "Paldea Adventure Chest", "Paldea Adventure Chest (Renamed)")
	problems := p.CatalogProblems()
	if len(problems) != 1 || !strings.Contains(problems[0], "Paldea Adventure Chest") {
		t.Errorf("problems %q, want one naming the Paldea Adventure Chest", problems)
	}
	expectVerdicts(t, p, []verdictAs{
		{"2024 Pokemon Scarlet & Violet Promo Paldea Adventure Chest Pikachu #88 PSA 10 GEM MINT", Ambiguous,
			ReasonUnexplained, 0, "", []int64{542481}},
	})
	expectMatches(t, p, []matchedAs{
		{"2015 Pokemon XY Promo Hoopa EX Legendary Collection Full Art White Kyurem #XY81 CGC 6 EXMT", 108611,
			finishHolofoil},
		{"2024 Pokemon Scarlet & Violet Promo Terapagos Ex Premium Collection Pikachu #88 PSA 10", 542481,
			finishHolofoil},
	})
	market, err := NewPokemonMarket(p)
	if err != nil {
		t.Fatalf("the marketplace's matcher: %v", err)
	}
	reported := market.CatalogProblems()
	if len(reported) != 0 {
		t.Errorf("the marketplace reports %q, box titles it does not read", reported)
	}
}

func TestPokemonBoxTitlesWithAnEventTypeNoCardIsOfAreReportedAndNotRead(t *testing.T) {
	// A box event type no card is of could no longer keep a box title off an
	// event's promo: every box title is switched off and reported.
	p := pokemonWithCards(t, func(_ *matcher.Set, cards []matcher.Card) []matcher.Card {
		for i := range cards {
			cards[i].PromoTypes = slices.DeleteFunc(slices.Clone(cards[i].PromoTypes), func(promoType string) bool {
				return promoType == "eleague"
			})
		}
		return cards
	})
	problems := p.CatalogProblems()
	if len(problems) != 1 || !strings.Contains(problems[0], "house_box_event_types") {
		t.Errorf("problems %q, want one naming house_box_event_types", problems)
	}
	if len(p.houseBoxTitles) != 0 {
		t.Errorf("box titles %q still read", p.houseBoxTitles)
	}
	expectVerdicts(t, p, []verdictAs{
		{"2015 Pokemon XY Promo Hoopa EX Legendary Collection Full Art White Kyurem #XY81 CGC 6 EXMT", Ambiguous,
			ReasonUnexplained, 0, "", []int64{108611}},
	})
}

func TestPokemonMarketDoesNotReadTheBoxTitles(t *testing.T) {
	// The marketplace's matcher holds no box title: a seller's title keeps
	// the verdict a matcher without them gives it. Seller-style titles,
	// written for the test.
	p := pokemon(t)
	market, err := NewPokemonMarket(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(market.pokemon.houseBoxTitles) != 0 {
		t.Errorf("the marketplace's matcher holds box titles %v", market.pokemon.houseBoxTitles)
	}
	bare := *p
	bare.houseBoxTitles = nil
	bare.housed = nil
	plain, err := NewPokemonMarket(&bare)
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{
		"Magikarp XY143 Shiny Mega Gyarados Promo PSA 10",
		"Pikachu 088 Paldea Adventure Chest Promo PSA 10",
	} {
		r := Row{Kind: "listing", Source: "ebay", ID: "x", Game: "pokemon", Title: title}
		got, want := market.Match(r), plain.Match(r)
		if got.Status != want.Status || got.Reason != want.Reason || got.ProductID != want.ProductID ||
			!slices.Equal(got.Candidates, want.Candidates) {
			t.Errorf("%q: got %s %s %d %v, without the box titles %s %s %d %v", title, got.Status, got.Reason,
				got.ProductID, got.Candidates, want.Status, want.Reason, want.ProductID, want.Candidates)
		}
	}
}

func TestPokemonBoxEventTypesAreCardsPromoTypes(t *testing.T) {
	// Each promo type of house_box_event_types is some card's, so that a
	// misspelt one does not leave a box title explained on an event promo.
	p := pokemon(t)
	if len(p.boxEventTypes) == 0 {
		t.Fatal("the house matcher holds no box event types")
	}
	carried := map[string]bool{}
	for _, card := range p.cardsOnce() {
		for _, promoType := range card.card.PromoTypes {
			carried[promoType] = true
		}
	}
	for _, promoType := range p.boxEventTypes {
		if !carried[promoType] {
			t.Errorf("house_box_event_types: no card is of promo type %q", promoType)
		}
	}
}

// partOfName answers the words a box title ends in that start a name, or
// opens with that end it, shorter than the name ("" for none).
func partOfName(title, name string) string {
	titleWords, nameWords := strings.Fields(title), strings.Fields(name)
	for k := min(len(titleWords), len(nameWords)-1); k > 0; k-- {
		if slices.Equal(titleWords[len(titleWords)-k:], nameWords[:k]) {
			return strings.Join(nameWords[:k], " ")
		}
		if slices.Equal(titleWords[:k], nameWords[len(nameWords)-k:]) {
			return strings.Join(nameWords[len(nameWords)-k:], " ")
		}
	}
	return ""
}
