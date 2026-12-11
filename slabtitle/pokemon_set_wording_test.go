package slabtitle

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// The houses name some sets in words the catalog does not: "Sword & Shield GO"
// for Pokemon GO, "Fire Red Leaf Green" for EX FireRed & LeafGreen,
// "Celebrations Classic (Coll.)" for Celebrations: Classic Collection, "30th
// Celebration Classic" for ME: 30th Celebration Classic Collection, "Birthday
// Pikachu" for the card the catalog names "______'s Pikachu", and the era
// alone ("Sun & Moon", "Scarlet & Violet") for the era's first set. These are
// house wordings (house_aliases, house_era_sets): the house reading reads them,
// the marketplace never. Every title below is a real Alt, Fanatics Collect or
// Goldin title of 2026 with the number and year the house stated beside it,
// unless its comment says it is written for the test.

func TestPokemonReadsTheHousesWordingsOfASet(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct {
		title, number string
		year          int
		product       int64
		printing      string
	}{
		{"2022 Pokemon Sword & Shield GO Holo Radiant Charizard #11 PSA 10 GEM MINT", "011", 0, 274467, finishHolofoil},
		{"2022 Pokemon Sword & Shield GO Reverse Holo Pikachu #27 CGC 9 MINT", "027", 0, 276946, "Reverse Holofoil"},
		{"2004 Pokemon Ex Fire Red Leaf Green Reverse Holo Nidoking #8 PSA 7", "8", 2004, 87696, "Reverse Holofoil"},
		{"2004 Pokemon EX Fire Red Leaf Green #105 Charizard ex Holo - PSA NM-MT 8", "", 0, 84199, finishHolofoil},
		{"2021 Pokemon Sword & Shield Celebrations Classic Holo Rocket's Zapdos #15 CGC 10 GEM MINT", "15", 2021,
			250324, finishHolofoil},
		// The original set named beside "Celebrations Classic" is the set the
		// Classic Collection reprints: the reprint is the card.
		{"2021 Pokemon SWSH Celebrations Classic Team Rocket Holo Dark Gyarados #8 CGC 10 GEM MINT", "8", 0,
			250294, finishHolofoil},
		{"2021 Pokemon SWSH Celebrations Classic Supreme Victors Holo Garchomp C LV.X CGC 10 PRISTINE", "145", 2021,
			250335, finishHolofoil},
		// "SWSH Promo Celebrations Classic" is the Classic Collection, which
		// the houses file with the era's promos.
		{"2021 Pokemon SWSH Promo Celebrations Classic Holo Birthday Pikachu #24 PSA 10 GEM MINT", "24", 0,
			250325, finishHolofoil},
		// The WotC promo of 1999, its set named or by "Black Star Promo" and a
		// year two at most after it.
		{"2001 Pokemon Wizards of the Coast Black Star Promo Holo Birthday Pikachu #24 PSA 10", "24", 2001,
			90784, finishHolofoil},
		{"2000 Pokemon Black Star Promo Holo Birthday Pikachu #24 PSA 7 NRMT", "24", 0, 90784, finishHolofoil},
		{"2026 Pokemon 30th Celebration Classic Holo Darkrai & Cresselia LEGEND #99 CGC 10 PRISTINE", "99", 0,
			716199, finishHolofoil},
		// "SWSH GO" rewrites a set's wording, not the card's name: the promo
		// set runs for years, and SWSH223 of 2022 is the card the title states.
		{"2022 Pokemon SWSH GO Black Star Promo Mewtwo V #SWSH223 PSA 10", "SWSH223", 2022, 270718, finishHolofoil},
		{"2017 Pokemon Sun and Moon Secret Rare Umbreon Gx #154 PSA 10", "154", 2017, 127193, finishHolofoil},
		{"2023 Pokemon Scarlet & Violet IR Drowzee #210 PSA 9 MINT", "210", 2023, 490070, finishHolofoil},
	} {
		got := p.Match(stated(tt.title, tt.number, tt.year))
		if got.Status != Matched || got.ProductID != tt.product || got.Printing != tt.printing {
			t.Errorf("%q #%s: got %s %d %q (%s %v), want matched %d %q", tt.title, tt.number,
				got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.product, tt.printing)
		}
	}
}

func TestPokemonKeepsRefusingWhatTheHousesSetWordingsLeaveOpen(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct {
		name, title, number string
		year                int
		status              Status
		reason              string
		candidates          []int64
	}{
		// The GO tins' Pikachu #27 is sold as a Cosmos Holo copy too; "Tin" is
		// left over on the plain card.
		{"tin", "2023 Pokemon Sword & Shield GO Tin Pikachu #27 CGC 9 MINT", "027", 0,
			Ambiguous, ReasonUnexplained, []int64{276946}},
		// No finish where the card is sold Normal and Reverse Holofoil.
		{"no finish", "2022 Pokemon Sword & Shield GO Pikachu #27 CGC 9 MINT", "027", 2022,
			Ambiguous, ReasonPrinting, []int64{276946}},
		{"no finish", "2004 Pokemon Ex Fire Red Leaf Green Gastly #63 PSA 10", "63", 2004,
			Ambiguous, ReasonPrinting, []int64{85650}},
		{"no finish", "2017 Pokemon Sun & Moon Torkoal #23 CGC 10 GEM MINT", "23", 2017,
			Ambiguous, ReasonPrinting, []int64{126894}},
		// "Birthday Pikachu" is also the Pikachu World Collection promo, whose
		// set the title does not spell.
		{"world collection", "2000 Pokemon World Collection Birthday Pikachu #24 PSA 10 GEM MINT", "24", 2000,
			Rejected, ReasonNoSetOverlap, nil},
		// Written for the test: "Black Star Promo" with a year far from 1999
		// is no WotC promo the house wording may take.
		{"promo year", "2021 Pokemon Black Star Promo Holo Birthday Pikachu #24 PSA 9", "24", 2021,
			Ambiguous, ReasonYear, []int64{90784}},
		// Written for the test: the original set and its year beside
		// "Celebrations Classic" are never the original card.
		{"original year", "1999 Pokemon Celebrations Classic Base Set Holo Charizard #4 PSA 9", "4", 1999,
			Ambiguous, ReasonYear, []int64{250320}},
		// "30th Celebration" without "Classic" is not the Classic Collection.
		{"no classic", "2026 Pokemon 30th Celebration Holo Darkrai & Cresselia LEGEND #99 CGC 10 PRISTINE", "99", 0,
			Rejected, ReasonNoSetOverlap, nil},
		// Another expansion of the era holds a card of the name and number:
		// Unbroken Bonds' Arcanine #22.
		{"era twin", "2017 Pokemon Sun & Moon Holo Arcanine #22 CGC 9 MINT", "22", 0,
			Ambiguous, ReasonSeveralCards, []int64{126893, 189063}},
		// A box, a promo word or another set's name beside the era names
		// another set than the era's first.
		{"other set", "2017 Pokemon Sun and Moon Cosmos Mini Pack Blister Holo Dragonite #96 CGC 9 MINT", "96", 2017,
			Rejected, ReasonNoSetOverlap, nil},
		{"other set", "2023 Pokemon Scarlet & Violet Ampharos ex Battle Deck Miraidon #80 CGC 8.5 NM-MT+", "080", 2023,
			Rejected, ReasonNoSetOverlap, nil},
		// Written for the test: Burning Shadows #80 is no Umbreon GX; SM Base
		// Set #80 is, and the title names Burning Shadows.
		{"other set", "2017 Pokemon Sun & Moon Burning Shadows Holo Umbreon GX #80 PSA 10", "80", 2017,
			Rejected, ReasonNoSetOverlap, nil},
	} {
		got := p.Match(stated(tt.title, tt.number, tt.year))
		if got.Status != tt.status || got.Reason != tt.reason || !slices.Equal(got.Candidates, tt.candidates) {
			t.Errorf("%s: %q got %s %s %d %v, want %s %s %v", tt.name, tt.title,
				got.Status, got.Reason, got.ProductID, got.Candidates, tt.status, tt.reason, tt.candidates)
		}
	}
}

func TestPokemonReadsAnEraAloneAsTheTitleNamingItsFirstSet(t *testing.T) {
	// A title naming the era alone reads as the same title naming the era's
	// first set (SM Base Set, Scarlet & Violet Base Set): a copy of the card
	// in a Prize Pack, a deck's or a blister's set is no second card of the
	// era, and the rules deciding it for the set's name decide it here, the
	// title's year or none. Titles are written for the test unless their
	// comment says otherwise.
	p := pokemon(t)
	for _, tt := range []struct {
		title, number string
		year          int
		status        Status
		reason        string
		product       int64
		printing      string
		candidates    []int64
	}{
		// The Prize Pack copy 513781 is the card's copy: the plain card is
		// the card (stampedCopy reads no stamp), as for "Scarlet & Violet Base Set".
		{"2023 Pokemon Scarlet & Violet Great Tusk ex #123 PSA 10", "", 0, Matched, "", 488012, finishHolofoil, nil},
		{"2025 Pokemon Scarlet & Violet Great Tusk ex #123 PSA 10", "", 0, Matched, "", 488012, finishHolofoil, nil},
		{"Pokemon Scarlet & Violet Great Tusk ex #123 PSA 10", "", 0, Matched, "", 488012, finishHolofoil, nil},
		// The Prize Pack 515583 and Deck Exclusives 494957 copies likewise; the
		// card is sold Holofoil and Reverse Holofoil, and the title names neither.
		{"Pokemon Scarlet & Violet Professor's Research #190 PSA 10", "", 0, Ambiguous, ReasonPrinting, 0, "",
			[]int64{475424}},
		// The Deck Exclusives copy 498187 likewise.
		{"2023 Pokemon Scarlet & Violet Holo Miraidon #80 PSA 10", "", 0, Matched, "", 487942, finishHolofoil, nil},
		// Alt's title, with the grade stated apart from its "CGC PRI": the
		// Prize Pack copy 517268 likewise.
		{"2023 Pokemon Scarlet and Violet Spidops Ex #19 CGC PRI", "19", 2023, Matched, "", 487856, finishHolofoil, nil},
		// A real title: the Deck Exclusives copy 131301 likewise.
		{"2017 Pokemon Sun & Moon Holo Kangaskhan #99 CGC 8.5 NM-MT+", "99", 2017, Matched, "", 126971,
			finishHolofoil, nil},
		{"2017 Pokemon Sun & Moon Holo Kangaskhan #99 CGC 8.5 NM-MT+", "99", 0, Matched, "", 126971,
			finishHolofoil, nil},
		// The Blister Exclusives copy 173106 is a Cosmos Holo the title does
		// not name (namedVariant keeps the plain card), which is sold Normal
		// and Reverse Holofoil: the title names neither.
		{"2017 Pokemon Sun & Moon Alolan Dugtrio #87 PSA 10", "", 0, Ambiguous, ReasonPrinting, 0, "",
			[]int64{126959}},
		// The Miscellaneous Cards & Products copy 235896 is the Cosmos Holo
		// (namedVariant): "Holo" alone is the plain card, "Cosmos Holo" the copy.
		{"2017 Pokemon Sun & Moon Holo Dragonite #96 PSA 10", "", 0, Matched, "", 126968, finishHolofoil, nil},
		{"2017 Pokemon Sun & Moon Cosmos Holo Dragonite #96 PSA 10", "", 0, Matched, "", 235896, finishHolofoil, nil},
	} {
		r := stated(tt.title, tt.number, tt.year)
		if strings.HasSuffix(tt.title, "CGC PRI") {
			r.Grader, r.Grade = "CGC", 10
		}
		got := p.Match(r)
		if got.Status != tt.status || got.Reason != tt.reason || got.ProductID != tt.product ||
			got.Printing != tt.printing || !slices.Equal(got.Candidates, tt.candidates) {
			t.Errorf("%q #%s %d: got %s %s %d %q %v, want %s %s %d %q %v", tt.title, tt.number, tt.year,
				got.Status, got.Reason, got.ProductID, got.Printing, got.Candidates,
				tt.status, tt.reason, tt.product, tt.printing, tt.candidates)
		}
	}
}

func TestPokemonMarketDoesNotReadTheHousesSetWordings(t *testing.T) {
	// The marketplace's matcher holds no house era and no copy reading them;
	// a seller's numberless title, read the house's way, keeps the verdict a
	// matcher with no house wording gives it.
	p := pokemon(t)
	if len(p.houseEras) == 0 || p.housed == nil {
		t.Fatal("the house matcher holds no house era")
	}
	market, err := NewPokemonMarket(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(market.pokemon.houseEras) != 0 || market.pokemon.housed != nil || len(market.pokemon.cardRenames) != 0 {
		t.Errorf("the marketplace's matcher holds house eras %v", market.pokemon.houseEras)
	}
	bare := *p
	bare.houseAliases, bare.houseEras, bare.housed = nil, nil, nil
	unaliased, err := NewPokemonMarket(&bare)
	if err != nil {
		t.Fatal(err)
	}
	// Seller-style titles, written for the test, with no collector number.
	for _, title := range []string{
		"Pokemon Sword & Shield GO Radiant Charizard Holo PSA 10",
		"Pokemon Sun & Moon Umbreon GX Secret Rare PSA 10",
		"Pokemon Scarlet & Violet Drowzee Illustration Rare PSA 10",
		"Pokemon Celebrations Classic Birthday Pikachu PSA 10",
		"Pokemon EX Fire Red Leaf Green Charizard ex Holo PSA 8",
	} {
		r := Row{Kind: "listing", Source: "ebay", ID: "x", Game: "pokemon", Title: title}
		got, want := market.Match(r), unaliased.Match(r)
		if got.Status != want.Status || got.Reason != want.Reason || got.ProductID != want.ProductID ||
			!slices.Equal(got.Candidates, want.Candidates) {
			t.Errorf("%q: got %s %s %d %v, without the house wordings %s %s %d %v", title,
				got.Status, got.Reason, got.ProductID, got.Candidates, want.Status, want.Reason, want.ProductID, want.Candidates)
		}
	}
}

func TestPokemonHouseErasNameTheirFirstSetsInTheHouseReadingOnly(t *testing.T) {
	p := pokemon(t)
	for _, era := range p.houseEras {
		if _, ok := p.eraSets[era.Era]; ok {
			t.Errorf("%q names %q in every reading", era.Era, era.Set)
		}
		if p.housed.eraSets[era.Era] != era.Set {
			t.Errorf("the house reading reads %q as %q, want %q", era.Era, p.housed.eraSets[era.Era], era.Set)
		}
	}
}

func TestPokemonBlankNamedPikachuIsThreeCards(t *testing.T) {
	// "Birthday Pikachu" reads as the catalog's "______'s Pikachu": the WotC
	// promo #24 (1999), the Pikachu World Collection promo #24 (2000) and the
	// Celebrations Classic Collection reprint #24 (2021). The title's set words
	// and year tell them apart; a fourth card of that name would need them to
	// tell it apart too.
	p := pokemon(t)
	var found []string
	for number, cards := range p.byNumber {
		for _, card := range cards {
			if card.name == words("______'s Pikachu") && card.number == number {
				found = append(found, fmt.Sprintf("%s #%s %d", card.card.SetCode, number, card.product))
			}
		}
	}
	slices.Sort(found)
	want := []string{"CCC #24 250325", "PR-1418 #24 90784", "PWCP #24 159115"}
	if !slices.Equal(found, want) {
		t.Errorf("the catalog's \"______'s Pikachu\" cards are %v, want %v. Re-check the \"birthday pikachu\" "+
			"house_aliases in data/pokemon_aliases.json: a title may now read as a card its words do not tell apart.",
			found, want)
	}
}

func TestPokemonOnlyAHouseAliasRenamingACardHoldsAPromoToTheYear(t *testing.T) {
	// housedPromoYear is for a house alias rewriting a card's name: the data
	// marks it (renames_card), and no set's wording is marked.
	p := pokemon(t)
	if want := []string{"birthday pikachu"}; !slices.Equal(p.cardRenames, want) {
		t.Errorf("house aliases renaming a card: %v, want %v", p.cardRenames, want)
	}
}

// The houses write "Celebrations" alone beside the set a Celebrations:
// Classic Collection card reprints (house_aliases), read in the house reading
// beside the plain reading of Celebrations.

func TestPokemonReadsCelebrationsBesideTheSetItReprints(t *testing.T) {
	// A 2021 title naming Celebrations, with or without the set a Classic
	// Collection card reprints, is the reprint where Celebrations holds no card
	// of its name and number; with the original's year it stays refused.
	p := pokemon(t)
	expectMatches(t, p, []matchedAs{
		{"2021 Pokemon Sword & Shield Celebrations Next Destinies Holo Mewtwo EX #54 PSA 10 GEM MINT", 250339,
			finishHolofoil},
		{"2021 Pokemon Sword & Shield Celebrations Ex Legend Maker Holo Mew EX #88 CGC 10 GEM MINT", 250330,
			finishHolofoil},
		{"2021 Pokemon Sword & Shield Celebrations Holo Blastoise #2 CGC 10 GEM MINT", 250319, finishHolofoil},
	})
	// Written for the test.
	got := p.Match(row("2012 Pokemon Black & White Celebrations Next Destinies Holo Mewtwo EX #54 PSA 10"))
	if got.Status == Matched {
		t.Errorf("the original's year: matched %d %q", got.ProductID, got.Printing)
	}
}

func TestPokemonReadsCelebrationsOnlyAsItsClassicCollection(t *testing.T) {
	// Written for the test, but the Team Magma's Groudon and the two Sylveons.
	expectVerdicts(t, pokemon(t), []verdictAs{
		// No Classic Collection card is a Pikachu #25 or #24, nor a Gold
		// Charizard: "Celebrations" names no other card for them.
		{"2021 Pokemon McDonald's 25th Anniversary Celebrations Pikachu #25 PSA 10", Rejected, ReasonNoSetOverlap, 0, "",
			nil},
		{"2021 Pokemon Celebrations Holo Pikachu #24 PSA 10", Rejected, ReasonNoSetOverlap, 0, "", nil},
		{"2021 Pokemon Celebrations Gold Charizard #4 PSA 10", Ambiguous, ReasonUnexplained, 0, "", []int64{250320}},
		// 2026 is too far from the reprint's 2021.
		{"2026 Pokemon 30th Celebrations Holo Charizard #4 PSA 10", Ambiguous, ReasonYear, 0, "", []int64{250320}},
		// Documented, not endorsed: 2023 is within a year or two of 2021, as
		// for any set (maxYearsApart), so the reprint stands.
		{"2023 Pokemon Celebrations Holo Charizard #4 PSA 10", Matched, "", 250320, finishHolofoil, nil},
		// The Classic Collection names its card "Team Magma's Groudon", as the
		// houses' titles do: a "Groudon #9" names no card.
		{"2021 Pokemon Sword & Shield Celebrations Holo Team Magma's Groudon #9 CGC 9 MINT", Matched, "", 250328,
			finishHolofoil, nil},
		{"2021 Pokemon Celebrations Groudon #9 PSA 10", Unmatched, ReasonNoCard, 0, "", nil},
		// "Metal" names the metal copy of the Classic Collection's Charizard,
		// filed in Miscellaneous Cards & Products, as "Celebrations Classic
		// Collection Metal Charizard #4" already did.
		{"2021 Pokemon Celebrations Metal Charizard #4 PSA 10", Matched, "", 252517, finishHolofoil, nil},
		// A Sword & Shield promo the Classic Collection does not hold: the
		// plain reading's card stays among the candidates.
		{"2021 Pokemon Sword and Shield Black Star Promo Celebrations Collecion Dark Sylveon V #134 PSA 8", Ambiguous,
			ReasonUnexplained, 0, "", []int64{251090}},
		{"2021 Pokemon Sword and Shield Black Star Promo Celebrations Collecion Dark Sylveon V #SWSH134 PSA 10",
			Ambiguous, ReasonUnexplained, 0, "", []int64{251090}},
	})
}

func TestPokemonNoCelebrationsCardIsAClassicCollectionCard(t *testing.T) {
	// The house reads "Celebrations" as Celebrations: Classic Collection too,
	// so a card of both, of one name and number, would read two ways at once.
	p := pokemon(t)
	// By name: the catalog has renamed the Celebrations set's code before.
	var celebration, classic string
	for code, set := range gametest.Backend(t, matcher.GamePokemon).Sets {
		switch set.Name {
		case "Celebrations":
			celebration = code
		case "Celebrations: Classic Collection":
			classic = code
		}
	}
	if celebration == "" || classic == "" {
		t.Fatalf("the catalog names no Celebrations set (%q) or no Classic Collection (%q)", celebration, classic)
	}
	var celebrations, classics int
	var shared []string
	for number, cards := range p.byNumber {
		for _, card := range cards {
			if card.card.SetCode != celebration || card.number != number {
				continue
			}
			celebrations++
			for _, other := range cards {
				if other.card.SetCode == classic && other.name == card.name {
					shared = append(shared, card.name+" #"+number)
				}
			}
		}
		for _, card := range cards {
			if card.card.SetCode == classic && card.number == number {
				classics++
			}
		}
	}
	if celebrations == 0 || classics == 0 {
		t.Fatalf("the catalog holds %d Celebrations cards and %d Classic Collection ones: a set code moved",
			celebrations, classics)
	}
	if len(shared) > 0 {
		t.Errorf("Celebrations and its Classic Collection share %v", shared)
	}
}
