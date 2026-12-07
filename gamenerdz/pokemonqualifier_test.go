package gamenerdz

import (
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"

	_ "github.com/mtgban/go-mtgban/matcher/pokemon"
)

// snorlaxDatastore is the published Pokemon datastore cut down to the two
// printings this test turns on, both rows copied verbatim from it: the same
// name, set, number and finish, told apart by nothing but the wording the
// storefront brackets. Two rows rather than the whole file keeps the answer
// below a fact about data the test states.
const snorlaxDatastore = `{"data": {
 "game": "pokemon",
 "sets": {"SVP": {"abbreviation": "SVP", "name": "SV: Scarlet & Violet Promo Cards", "releaseDate": "2023-03-31", "type": "promo"}},
 "cards": [
  {"externalLinks": {"tcgPlayerId": 517175}, "finish": "Holofoil", "id": "051_517175_holofoil", "name": "Snorlax", "number": "051", "rarity": "Promo", "setCode": "SVP", "type": "Colorless"},
  {"externalLinks": {"tcgPlayerId": 517270}, "finish": "Holofoil", "id": "051_517270_holofoil", "name": "Snorlax", "number": "051", "promoTypes": ["pokemon center exclusive"], "rarity": "Promo", "setCode": "SVP", "type": "Colorless", "variant": "Pokemon Center Exclusive"}
 ]
}}`

// TestPreprocessPokemonQualifier pins that the wording behind the number
// reaches the printing it names, and that the retail id names it where the
// wording does not. The storefront sells these two at $15.31 and $251.59,
// and the number they share cannot tell them apart.
func TestPreprocessPokemonQualifier(t *testing.T) {
	b, err := matcher.Open("pokemon", strings.NewReader(snorlaxDatastore))
	if err != nil {
		t.Fatal(err)
	}
	gn, err := NewScraper(b)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		displayName string
		tcgID       int64
		uuid        string
	}{
		{"Snorlax - 051 (Pokemon Center Exclusive)  - SV Scarlet  Violet Promo Cards Holofoil", 0, "051_517270_holofoil"},
		{"Snorlax - 051  - SV Scarlet  Violet Promo Cards Holofoil", 0, "051_517175_holofoil"},
		{"Snorlax - 051  - SV Scarlet  Violet Promo Cards Holofoil", 517270, "051_517270_holofoil"},
		// Wording the catalog cannot place falls back on the number it was
		// read from, so it costs the listing nothing.
		{"Snorlax - 051 (Sealed In A Jar)  - SV Scarlet  Violet Promo Cards Holofoil", 0, "051_517175_holofoil"},
	}
	for _, tt := range tests {
		product := GNProduct{
			DisplayName:    tt.displayName,
			SelectedFinish: "Holofoil",
			ProductData:    GNProductData{SetName: "SV: Scarlet & Violet Promo Cards"},
		}
		uuid, err := resolvePokemon(gn, modeRetail, product, tt.tcgID)
		if err != nil || uuid != tt.uuid {
			t.Errorf("%q (%d): got %q (%v); want %q", tt.displayName, tt.tcgID, uuid, err, tt.uuid)
		}
	}
}

// aquapolisDatastore holds the two Aquapolis printings of one name that the
// catalog tells apart by a letter after the number, rows copied verbatim.
const aquapolisDatastore = `{"data": {
 "game": "pokemon",
 "sets": {"AQ": {"abbreviation": "AQ", "name": "Aquapolis", "releaseDate": "2003-01-15"}},
 "cards": [
  {"externalLinks": {"tcgPlayerId": 84971}, "finish": "Normal", "id": "074a-147_84971", "name": "Drowzee", "number": "074a", "rarity": "Common", "setCode": "AQ", "total": "147", "type": "Psychic"},
  {"externalLinks": {"tcgPlayerId": 84972}, "finish": "Normal", "id": "074b-147_84972", "name": "Drowzee", "number": "074b", "rarity": "Common", "setCode": "AQ", "total": "147", "type": "Psychic"}
 ]
}}`

// TestPreprocessPokemonBracketedNumber pins that a lettered number written
// in a bracket is read as the number, that any other bracket stays wording
// on a name with no number to read, and that such a name is still asked for.
func TestPreprocessPokemonBracketedNumber(t *testing.T) {
	b, err := matcher.Open("pokemon", strings.NewReader(aquapolisDatastore))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		displayName string
		name        string
		variation   string
	}{
		{"Drowzee (74a) - Aquapolis", "Drowzee", "74a"},
		{"Darkness Energy (2019 Unnumbered)  - SM  Team Up Reverse Holofoil", "Darkness Energy", "2019 Unnumbered"},
		{"Ancient Mew - Miscellaneous Cards  Products Holofoil", "Ancient Mew", ""},
	}
	for _, tt := range tests {
		product := GNProduct{DisplayName: tt.displayName, ProductData: GNProductData{SetName: "Aquapolis"}}
		card, err := preprocess(b, product, matcher.GamePokemon)
		if err != nil {
			t.Errorf("%q: unexpected error %v", tt.displayName, err)
			continue
		}
		if card.Name != tt.name || card.Variation != tt.variation {
			t.Errorf("%q: got %q %q; want %q %q", tt.displayName, card.Name, card.Variation, tt.name, tt.variation)
		}
	}

	product := GNProduct{DisplayName: tests[0].displayName, ProductData: GNProductData{SetName: "Aquapolis"}}
	card, _ := preprocess(b, product, matcher.GamePokemon)
	uuid, err := b.Match(card)
	if err != nil || uuid != "074a-147_84971" {
		t.Errorf("%q: got %q (%v); want 074a-147_84971", product.DisplayName, uuid, err)
	}
}

// linkedDatastore holds the printings TestResolvePokemonLinkedToAnotherCard
// turns on, rows copied verbatim from the published Pokemon datastore.
const linkedDatastore = `{"data": {
 "game": "pokemon",
 "sets": {
  "MEW": {"abbreviation": "MEW", "baseSetSize": 165, "name": "SV: Scarlet & Violet 151", "releaseDate": "2023-09-22"},
  "SM12": {"abbreviation": "SM12", "baseSetSize": 236, "name": "SM - Cosmic Eclipse", "releaseDate": "2019-11-01"},
  "SM05": {"abbreviation": "SM05", "baseSetSize": 156, "name": "SM - Ultra Prism", "releaseDate": "2018-02-02"},
  "JU": {"abbreviation": "JU", "baseSetSize": 64, "name": "Jungle", "releaseDate": "1999-06-16"}
 },
 "cards": [
  {"finish": "Holofoil", "id": "190-165_517024_holofoil", "identifiers": {"tcgdexId": "sv03.5-190", "tcgplayerProductId": "517024"}, "name": "Kangaskhan ex", "number": "190", "rarity": "Ultra Rare", "setCode": "MEW", "total": "165", "type": "Colorless", "types": ["Colorless"]},
  {"finish": "Holofoil", "id": "233-236_201981_holofoil", "identifiers": {"tcgdexId": "sm12-233", "tcgplayerProductId": "201981"}, "name": "Professor Oak's Setup", "number": "233", "promoTypes": ["fullart"], "rarity": "Ultra Rare", "setCode": "SM12", "total": "236", "type": "Supporter", "variant": "Full Art"},
  {"finish": "Holofoil", "id": "120-156_157737_holofoil", "identifiers": {"tcgdexId": "sm5-120", "tcgplayerProductId": "157737"}, "name": "Cyrus Prism Star", "number": "120", "rarity": "Prism Rare", "setCode": "SM05", "total": "156", "type": "Supporter"},
  {"finish": "1st Edition", "id": "49-64_45152_1stedition", "identifiers": {"tcgdexId": "base2-49", "tcgplayerProductId": "45152"}, "name": "Bellsprout", "number": "49", "rarity": "Common", "setCode": "JU", "total": "64", "type": "Grass", "types": ["Grass"]}
 ]
}}`

// TestResolvePokemonLinkedToAnotherCard pins that a product whose id names
// another card than its display is dropped when the number in its sku is not
// that card's, in retail and in its buylist twin, that a respelled name whose
// sku number agrees still lands, and that a 1st Edition sku's edition segment
// is not read as part of the number.
func TestResolvePokemonLinkedToAnotherCard(t *testing.T) {
	b, err := matcher.Open("pokemon", strings.NewReader(linkedDatastore))
	if err != nil {
		t.Fatal(err)
	}
	gn, err := NewScraper(b)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		id      string
		display string
		set     string
		sku     string
		tcgID   int64
		landed  bool
	}{
		{"Wh7qi3lhDU", "Kangaskhan ex - 190/165 190 - SV Scarlet and Violet 151 Holofoil(LP)", "SV: Scarlet & Violet 151", "PKM-SSAV1-190-H(LP)", 201981, false},
		{"qTJ6fBoGYB", "Cyrus ◇ 120/156 - Ultra Prism Holofoil", "SM - Ultra Prism", "PKM-UP-120-H-9HCWX4V4RN", 157737, true},
	}
	for _, tt := range tests {
		product := GNProduct{
			ID:             tt.id,
			DisplayName:    tt.display,
			SelectedFinish: "Holofoil",
			ProductData:    GNProductData{SetName: tt.set, TCGProductID: tt.tcgID},
			RetailVariants: []GNRetailVariant{{SKU: tt.sku}},
		}
		for _, mode := range []string{modeRetail, modeBuylist} {
			got, err := gn.resolveProduct(mode, product)
			if err != nil {
				t.Errorf("%q %s: unexpected error %v", tt.display, mode, err)
				continue
			}
			if (got != "") != tt.landed {
				t.Errorf("%q %s: got %q; want landed %v", tt.display, mode, got, tt.landed)
			}
		}
	}

	first := GNProduct{RetailVariants: []GNRetailVariant{{SKU: "PKM-J-049-1E-FWGMUCZ1IW"}}}
	if gn.skuConflicts("49-64_45152_1stedition", skuSetNumber(first)) {
		t.Error("Bellsprout 1st Edition: its sku number conflicts with its own printing")
	}
}
