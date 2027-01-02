package cardmarket

import (
	"errors"
	"strings"
	"testing"

	cm "github.com/mtgban/go-cardmarket"

	"github.com/mtgban/go-mtgban/matcher"

	_ "github.com/mtgban/go-mtgban/matcher/pokemon"
)

// pokemonDatastore is the published Pokemon datastore cut down to the
// printings these tests turn on, every row copied verbatim from it: Marowak
// of Jungle, the set Japan's "Pokémon Jungle" would trim down to, and the
// XY95 Pikachu of XY Promos, the set whose own name is the Japanese XY promo
// expansion's. Three rows rather than the whole file keeps the answers below
// facts about data the test states.
const pokemonDatastore = `{"data": {
 "game": "pokemon",
 "sets": {"JU": {"abbreviation": "JU", "name": "Jungle", "releaseDate": "1999-06-16"}, "PR-1451": {"abbreviation": "PR", "name": "XY Promos", "releaseDate": "2013-12-16", "type": "promo"}},
 "cards": [
  {"externalLinks": {"tcgPlayerId": 45142}, "finish": "1st Edition", "id": "39-64_45142_1stedition", "name": "Marowak", "number": "39", "rarity": "Uncommon", "setCode": "JU", "total": "64"},
  {"externalLinks": {"tcgPlayerId": 45142}, "finish": "Unlimited", "id": "39-64_45142_unlimited", "name": "Marowak", "number": "39", "rarity": "Uncommon", "setCode": "JU", "total": "64"},
  {"externalLinks": {"tcgPlayerId": 114004}, "finish": "Holofoil", "id": "xy95_114004_holofoil", "name": "Pikachu", "number": "XY95", "rarity": "Promo", "setCode": "PR-1451"},
  {"externalLinks": {"tcgPlayerId": 268261}, "finish": "Normal", "id": "98-xy-p_268261", "name": "Mega Tokyo's Pikachu", "number": "98", "rarity": "Promo", "setCode": "PR-1451", "total": "XY-P"}
 ]
}}`

// TestMatchProductForeignExpansion pins that the name fallback refuses the
// Cardmarket expansions that are non-English catalogs wearing an English
// set's name. Both shapes of the trap have to hold: "Pokémon Jungle" is
// Japan's Jungle and only the game-name trim stands between it and the
// English set, while "XY Promos" is the datastore's own name for the English
// promos - the set gate cannot tell it apart at all. An expansion naming the
// set the English way stays open. And the XY Promos refusal holds only for a
// product naming no collector number: the datastore's set itself carries
// twelve Japanese promos under their ##/XY-P numbers, and a numbered product
// is asking for one of them.
func TestMatchProductForeignExpansion(t *testing.T) {
	b := datastoreBackend(t, "pokemon", pokemonDatastore)

	mkm, err := NewScraperIndex(b)
	if err != nil {
		t.Fatalf("NewScraperIndex(b) = %v", err)
	}
	for _, tt := range []struct {
		expansion, name, number, want string
	}{
		{"Jungle", "Marowak", "39", "39-64_45142_unlimited"},
		{"Pokémon Jungle", "Marowak", "39", ""},
		{"Magma Gang VS Aqua Gang: Double Crisis", "Marowak", "39", ""},
		{"XY Promos", "Pikachu", "", ""},
		{"XY Promos", "Mega Tokyo's Pikachu", "98", "98-xy-p_268261"},
	} {
		product := cm.Product{
			Name:          tt.name,
			Number:        tt.number,
			ExpansionName: tt.expansion,
		}
		got, _ := mkm.matchPokemon(&product)
		if got != tt.want {
			t.Errorf("matchPokemon(%q, %q) = %q, want %q", tt.expansion, tt.name, got, tt.want)
		}
	}
}

// pokemonStampedDatastore holds EX Deoxys' Manectric and the prerelease
// stamped copy of it that Nintendo Promos files apart, rows copied verbatim.
const pokemonStampedDatastore = `{"data": {
 "game": "pokemon",
 "sets": {"DX": {"abbreviation": "DX", "baseSetSize": 107, "name": "EX Deoxys", "releaseDate": "2005-02-14"}, "PR-1423": {"abbreviation": "PR", "name": "Nintendo Promos", "releaseDate": "2003-10-01", "type": "promo"}},
 "cards": [
  {"externalLinks": {"tcgPlayerId": 87155}, "finish": "Normal", "id": "38-107_87155", "name": "Manectric", "number": "38", "rarity": "Uncommon", "setCode": "DX", "total": "107"},
  {"externalLinks": {"tcgPlayerId": 87155}, "finish": "Reverse Holofoil", "id": "38-107_87155_reverseholofoil", "name": "Manectric", "number": "38", "rarity": "Uncommon", "setCode": "DX", "total": "107"},
  {"externalLinks": {"tcgPlayerId": 153078}, "finish": "Normal", "id": "38-107_153078", "name": "Manectric", "number": "38", "promoTypes": ["prerelease"], "rarity": "Promo", "setCode": "PR-1423", "total": "107", "variant": "Prerelease"}
 ]
}}`

// TestMatchPokemonStamped pins that a product Cardmarket rates "Promo" on a
// set's own shelf is the stamped printing of the card, where the plain
// product of the same name and number is the set's own.
func TestMatchPokemonStamped(t *testing.T) {
	b := datastoreBackend(t, "pokemon", pokemonStampedDatastore)

	mkm, err := NewScraperIndex(b)
	if err != nil {
		t.Fatalf("NewScraperIndex(b) = %v", err)
	}
	for _, tt := range []struct {
		rarity, want string
	}{
		{"Uncommon", "38-107_87155"},
		{"Promo", "38-107_153078"},
	} {
		product := cm.Product{Name: "Manectric ", Number: "38", Rarity: tt.rarity, ExpansionName: "EX Deoxys"}
		got, err := mkm.matchPokemon(&product)
		if err != nil || got != tt.want {
			t.Errorf("matchPokemon(%q product) = (%q, %v), want %q", tt.rarity, got, err, tt.want)
		}
	}
}

// pokemonOversizedDatastore holds Snorlax VMAX of the base set and its jumbo
// printing, rows copied verbatim.
const pokemonOversizedDatastore = `{"data": {
 "game": "pokemon",
 "sets": {"PR-1528": {"abbreviation": "PR", "name": "Jumbo Cards", "releaseDate": "2015-04-01"}, "SWSH01": {"abbreviation": "SWSH01", "baseSetSize": 202, "name": "SWSH01: Sword & Shield Base Set", "releaseDate": "2020-02-07"}},
 "cards": [
  {"externalLinks": {"tcgPlayerId": 206057}, "finish": "Holofoil", "id": "142-202_206057_holofoil", "name": "Snorlax VMAX", "number": "142", "rarity": "Ultra Rare", "setCode": "SWSH01", "total": "202"},
  {"externalLinks": {"tcgPlayerId": 253399}, "finish": "Holofoil", "id": "142-202_253399_holofoil", "name": "Snorlax VMAX", "number": "142", "rarity": "Ultra Rare", "setCode": "PR-1528", "total": "202"}
 ]
}}`

// TestMatchPokemonOversized pins that an Oversized product is the jumbo
// printing of its card, not the set's own, unless the bridge already gives
// that jumbo to another product.
func TestMatchPokemonOversized(t *testing.T) {
	b := datastoreBackend(t, "pokemon", pokemonOversizedDatastore)

	for _, tt := range []struct {
		desc, rarity string
		bridge       map[int]int
		want         string
	}{
		{"the set's own", "Ultra Rare", nil, "142-202_206057_holofoil"},
		{"the jumbo", "Oversized", nil, "142-202_253399_holofoil"},
		{"a jumbo another product holds", "Oversized", map[int]int{1: 253399}, "142-202_206057_holofoil"},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			mkm, err := NewScraperIndex(b)
			if err != nil {
				t.Fatalf("NewScraperIndex(b) = %v", err)
			}
			mkm.tcgBridge = tt.bridge
			product := cm.Product{IDProduct: 2, Name: "Snorlax VMAX", Number: "142", Rarity: tt.rarity, ExpansionName: "Sword & Shield"}
			got, err := mkm.matchPokemon(&product)
			if err != nil || got != tt.want {
				t.Errorf("matchPokemon(%q product) = (%q, %v), want %q", tt.rarity, got, err, tt.want)
			}
		})
	}
}

// pokemonPrizePackDatastore holds the Ogerpon ex two prize pack series both
// printed, and the Scarlet & Violet and Mega Evolution energies of one number,
// rows copied verbatim.
const pokemonPrizePackDatastore = `{"data": {
 "game": "pokemon",
 "sets": {"G22880": {"name": "Prize Pack Series Cards", "releaseDate": "2022-11-30"}},
 "cards": [
  {"externalLinks": {"tcgPlayerId": 619166}, "finish": "Holofoil", "id": "025-167_619166_holofoil", "name": "Teal Mask Ogerpon ex", "number": "025", "promoTypes": ["prizepackseries"], "rarity": "Double Rare", "setCode": "G22880", "total": "167", "variant": "Prize Pack Series 6", "watermark": "series 6"},
  {"externalLinks": {"tcgPlayerId": 684109}, "finish": "Holofoil", "id": "025-167_684109_holofoil", "name": "Teal Mask Ogerpon ex", "number": "025", "promoTypes": ["prizepackseries"], "rarity": "Double Rare", "setCode": "G22880", "total": "167", "variant": "Prize Pack Series 7", "watermark": "series 7"},
  {"finish": "Normal", "id": "001_515640", "identifiers": {"tcgplayerProductId": "515640"}, "image": "https://tcgplayer-cdn.tcgplayer.com/product/515640_400w.jpg", "name": "Basic Grass Energy", "number": "001", "rarity": "Common", "setCode": "G22880", "type": "Basic Energy"},
  {"finish": "Normal", "id": "001_677422", "identifiers": {"tcgplayerProductId": "677422"}, "image": "https://tcgplayer-cdn.tcgplayer.com/product/677422_400w.jpg", "name": "Basic Grass Energy - MEE 001", "number": "001", "rarity": "Common", "setCode": "G22880"}
 ]
}}`

// TestMatchPokemonPrizePackSeries pins what tells the printings of one card
// apart on a prize pack shelf: the series the shelf names, and for the basic
// energies the set code in the number.
func TestMatchPokemonPrizePackSeries(t *testing.T) {
	b := datastoreBackend(t, "pokemon", pokemonPrizePackDatastore)

	mkm, err := NewScraperIndex(b)
	if err != nil {
		t.Fatalf("NewScraperIndex(b) = %v", err)
	}
	for _, tt := range []struct{ shelf, name, number, want string }{
		{"Play! Pokémon Prize Pack Series Six", "Teal Mask Ogerpon ex ", "TWM 025", "025-167_619166_holofoil"},
		{"Play! Pokémon Prize Pack Series Seven", "Teal Mask Ogerpon ex ", "TWM 025", "025-167_684109_holofoil"},
		{"Play! Pokémon Prize Pack Series Five", "Basic Grass Energy", "SVE 001", "001_515640"},
		{"Play! Pokémon Prize Pack Series Nine", "Basic Grass Energy", "MEE 001", "001_677422"},
	} {
		product := cm.Product{Name: tt.name, Number: tt.number, ExpansionName: tt.shelf}
		got, err := mkm.matchPokemon(&product)
		if err != nil || got != tt.want {
			t.Errorf("matchPokemon(%q, %q) = (%q, %v), want %q", tt.shelf, tt.number, got, err, tt.want)
		}
	}
}

// TestPokemonStampedPlainRow pins that a stamped printing sold in a reverse
// holo too answers with its plain row, whichever the index lists last.
func TestPokemonStampedPlainRow(t *testing.T) {
	b := datastoreBackend(t, "pokemon", strings.Replace(pokemonStampedDatastore, `"variant": "Prerelease"}`,
		`"variant": "Prerelease"},
  {"externalLinks": {"tcgPlayerId": 153078}, "finish": "Reverse Holofoil", "id": "38-107_153078_reverseholofoil", "name": "Manectric", "number": "38", "promoTypes": ["prerelease"], "rarity": "Promo", "setCode": "PR-1423", "total": "107", "variant": "Prerelease"}`, 1))
	plain, err := b.GetUUID("38-107_87155")
	if err != nil {
		t.Fatal(err)
	}
	r := resolver{backend: b, gameID: cm.GamePokemon}
	got := r.pokemonStamped(plain)
	if got != "38-107_153078" {
		t.Errorf("pokemonStamped = %q, want the plain stamped row", got)
	}
}

// TestPokemonBasicEnergy pins which names go quiet. The whole name is read,
// not a substring of it: a shelf sells the special energies on their own
// account, and one Trainer merely has the word in its title.
func TestPokemonBasicEnergy(t *testing.T) {
	for _, tt := range []struct {
		name string
		want bool
	}{
		// The nine kinds, both ways the catalog writes them.
		{"Grass Energy", true},
		{"Fire Energy", true},
		{"Water Energy", true},
		{"Lightning Energy", true},
		{"Psychic Energy", true},
		{"Fighting Energy", true},
		{"Darkness Energy", true},
		{"Metal Energy", true},
		{"Fairy Energy", true},
		{"Basic Grass Energy", true},
		{"Basic Lightning Energy", true},
		// Cardmarket pads some of its names with a trailing space.
		{"Water Energy ", true},
		{"basic water energy", true},
		// Special energies are cards a shelf sells for themselves, and a
		// run that cannot place one has something to say about it.
		{"Rainbow Energy", false},
		{"Jet Energy", false},
		{"Luminous Energy", false},
		{"Double Colorless Energy", false},
		{"Herbal Energy", false},
		// Not an energy at all - a Trainer with the word in its name,
		// which a substring test would have swallowed.
		{"Superior Energy Retrieval", false},
		{"Energy Retrieval", false},
		{"Energy Search", false},
		// Nor is a Pokemon whose name merely opens the same way.
		{"Grass", false},
		{"", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := pokemonBasicEnergy(tt.name); got != tt.want {
				t.Errorf("pokemonBasicEnergy(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

// TestNoPrintingSkipsBasicEnergy pins that the skip is the Pokemon index's
// alone, and that a game sharing the route still refuses out loud.
func TestNoPrintingSkipsBasicEnergy(t *testing.T) {
	for _, tt := range []struct {
		desc string
		game matcher.Game
		name string
		want error
	}{
		{"a Pokemon basic energy goes quiet", matcher.GamePokemon, "Water Energy", nil},
		{"its bracketed spelling too", matcher.GamePokemon, "Grass Energy [Basic]", nil},
		{"a Pokemon special energy still refuses", matcher.GamePokemon, "Rainbow Energy", errNoPrinting},
		{"an ordinary Pokemon card still refuses", matcher.GamePokemon, "Pikachu", errNoPrinting},
		{"another game's energy still refuses", matcher.GameYuGiOh, "Water Energy", errNoPrinting},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			mkm, err := NewScraperIndex(&matcher.Backend{Game: tt.game})
			if err != nil {
				t.Fatalf("NewScraperIndex(%v) = %v", tt.game, err)
			}
			if got := mkm.noPrinting(&cm.Product{Name: tt.name}); !errors.Is(got, tt.want) {
				t.Errorf("noPrinting(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

// letteredDatastore is the published datastore cut down to the two promo
// programmes whose numbers carry a letter, every row copied verbatim from
// it. Field Blower 125a was handed out at league play and Camerupt is an
// alternate art, and Cardmarket shelves each under the set it reprints -
// "Guardians Rising", "XY Black Star Promos" - rather than the programme
// that gave it out.
const letteredDatastore = `{"data": {
 "game": "pokemon",
 "sets": {
  "SM02": {"abbreviation": "SM02", "baseSetSize": 145, "name": "SM - Guardians Rising", "releaseDate": "2017-05-05"},
  "PR-1451": {"abbreviation": "PR", "name": "XY Promos", "releaseDate": "2013-12-16", "type": "promo"},
  "PR-1539": {"abbreviation": "PR", "name": "League & Championship Cards", "releaseDate": "2016-06-01"},
  "PR-1938": {"abbreviation": "PR", "name": "Alternate Art Promos", "releaseDate": "2014-08-13", "type": "promo"}
 },
 "cards": [
  {"externalLinks": {"tcgPlayerId": 185137}, "finish": "Reverse Holofoil", "id": "125a-145_185137_reverseholofoil", "name": "Field Blower", "number": "125a", "originalName": "Field Blower - 125a/145 (Pokemon League)", "promoTypes": ["pokemon league"], "rarity": "Promo", "setCode": "PR-1539", "total": "145", "type": "Item", "variant": "Pokemon League"},
  {"externalLinks": {"tcgPlayerId": 148345}, "finish": "Holofoil", "id": "xy198a_148345_holofoil", "name": "M Camerupt EX", "number": "XY198a", "originalName": "M Camerupt EX - XY198a", "rarity": "Promo", "setCode": "PR-1938", "type": "Fire"}
 ]
}}`

// TestMatchPokemonLettered pins that a number with a letter hung off it
// reaches both programmes that number their cards that way, and that the
// prefixed spelling reaches them too. Trying Alternate Art Promos alone would
// refuse every League & Championship product.
func TestMatchPokemonLettered(t *testing.T) {
	b := datastoreBackend(t, "pokemon", letteredDatastore)
	mkm, err := NewScraperIndex(b)
	if err != nil {
		t.Fatalf("NewScraperIndex(b) = %v", err)
	}

	for _, tt := range []struct {
		desc      string
		product   cm.Product
		wantID    string
		wantError error
	}{
		{
			// The shelf is the set it reprints, and the row is the
			// league programme's.
			desc:    "a league promo reaches League & Championship Cards",
			product: cm.Product{Name: "Field Blower", Number: "125a", ExpansionName: "SM - Guardians Rising"},
			wantID:  "125a-145_185137_reverseholofoil",
		},
		{
			// The promo shelf writes its programme's prefix onto the
			// number, so the letter test has to see past it.
			desc:    "a prefixed number still reads as lettered",
			product: cm.Product{Name: "M Camerupt EX", Number: "198a", ExpansionName: "XY Black Star Promos"},
			wantID:  "xy198a_148345_holofoil",
		},
		{
			// A plain number names no lettered promo, and the shelf
			// carries no row for it.
			desc:      "a plain number reaches neither programme",
			product:   cm.Product{Name: "Field Blower", Number: "125", ExpansionName: "SM - Guardians Rising"},
			wantError: errNoPrinting,
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			product := tt.product
			id, err := mkm.matchPokemon(&product)
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("matchPokemon = (%q, %v), want error %v", id, err, tt.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("matchPokemon returned %v", err)
			}
			if id != tt.wantID {
				t.Errorf("matchPokemon = %q, want %q", id, tt.wantID)
			}
		})
	}
}

// TestPokemonCodeCard pins what a Pokemon shelf sells that is not a card.
func TestPokemonCodeCard(t *testing.T) {
	for _, tt := range []struct {
		name string
		want bool
	}{
		{"Code Card - Sword & Shield", true},
		{"Online Code Card", true},
		// A counter the booster box ships with, printed on card stock and
		// shelved beside the singles; no catalog has a row for one.
		{"VSTAR Marker", true},
		// The Pokemon themselves are cards, and their names open the
		// same way.
		{"Arceus VSTAR", false},
		{"Charizard VSTAR", false},
		{"Pikachu", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := pokemonCodeCard(tt.name); got != tt.want {
				t.Errorf("pokemonCodeCard(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}
