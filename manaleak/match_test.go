package manaleak

import (
	"errors"
	"strconv"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"

	_ "github.com/mtgban/go-mtgban/matcher/magic"
)

func TestMatchAmbiguousID(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	ml := NewScraper(b)

	tests := []struct {
		name    string
		product MLProduct
		set     string
		number  string
		finish  string
	}{
		{
			name:    "double-faced card by its front face",
			product: MLProduct{Name: "Bruna, The Fading Light", TCGProductID: "119686", AmbiguousID: true},
			set:     "EMN", number: "15", finish: "nonfoil",
		},
		{
			name:    "double-faced card, foil",
			product: MLProduct{Name: "Bruna, The Fading Light - Foil", TCGProductID: "119686", AmbiguousID: true},
			set:     "EMN", number: "15", finish: "foil",
		},
		{
			name:    "finish joined to the name",
			product: MLProduct{Name: "Angelic Exaltation Foil", TCGProductID: "531022"},
			set:     "RVR", number: "2", finish: "foil",
		},
		{
			name:    "etched foil",
			product: MLProduct{Name: "Aeromoeba (Retro Frame) (Foil Etched) - Foil", TCGProductID: "239953"},
			set:     "MH2", number: "389", finish: "etched",
		},
		{
			name:    "promo pack card under the set card's picture",
			product: MLProduct{Name: "Portal to Phyrexia - Promo Pack", TCGProductID: "451962", AmbiguousID: true},
			set:     "PBRO", number: "240p", finish: "nonfoil",
		},
		{
			name:    "misspelled name",
			product: MLProduct{Name: "Dread Sanctuary", TCGProductID: "121810", AmbiguousID: true},
			set:     "CN2", number: "217", finish: "nonfoil",
		},
		{
			name:    "emblem",
			product: MLProduct{Name: "Emblem - Liliana, The Last Hope", TCGProductID: "120445", AmbiguousID: true},
			set:     "TEMN", number: "9", finish: "nonfoil",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id, err := ml.match(tc.product)
			if err != nil {
				t.Fatal(err)
			}
			co, err := b.GetUUID(id)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != tc.set || co.Number != tc.number || co.Finish != tc.finish {
				t.Errorf("landed on %s %s %s, want %s %s %s",
					co.SetCode, co.Number, co.Finish, tc.set, tc.number, tc.finish)
			}
		})
	}
}

// TestMatchSheetByOneFace pins that a two-sided token sheet whose image names
// one face alone is priced on the pairing the name spells out, while a sheet
// printing one token on both sides stays on that token.
func TestMatchSheetByOneFace(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	ml := NewScraper(b)

	tests := []struct {
		name    string
		product MLProduct
		set     string
		number  string
	}{
		{
			name:    "pairing under one face's image",
			product: MLProduct{Name: "Pest // Spirit Token", SetName: "Strixhaven: School of Mages", TCGProductID: "236521"},
			set:     "TSTX", number: "5//6",
		},
		{
			name:    "pairing under one face's image, foil",
			product: MLProduct{Name: "Pest // Elemental Token - Foil", SetName: "Strixhaven: School of Mages", TCGProductID: "236521"},
			set:     "TSTX", number: "2//5",
		},
		{
			name:    "one token on both sides",
			product: MLProduct{Name: "Beast // Beast Double-sided Token", SetName: "Starter Commander Decks", TCGProductID: "450779"},
			set:     "TSCD", number: "19",
		},
		{
			name:    "separator inside a parenthetical",
			product: MLProduct{Name: "Punch Card (001a // 001b)", SetName: "Edge of Eternities", TCGProductID: "642820"},
			set:     "TEOE", number: "12",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id, err := ml.match(tc.product)
			if err != nil {
				t.Fatal(err)
			}
			co, err := b.GetUUID(id)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != tc.set || co.Number != tc.number {
				t.Errorf("landed on %s %s %s, want %s %s", co.Name, co.SetCode, co.Number, tc.set, tc.number)
			}
		})
	}
}

// TestMatchRefusesSheetInAnotherFinish pins that a foil sheet whose pairing
// was never sold foil is left unpriced rather than put on the foil face its
// image names: Treasure // Thopter pairs nonfoil only with TAFR 15 Treasure.
func TestMatchRefusesSheetInAnotherFinish(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	ml := NewScraper(b)

	product := MLProduct{Name: "Treasure // Thopter Token - Foil", SetName: "Adventures in the Forgotten Realms", TCGProductID: "244139"}
	id, err := ml.match(product)
	if !errors.Is(err, matcher.ErrUnsupported) {
		co, _ := b.GetUUID(id)
		t.Fatalf("got %v on %+v, want the row refused", err, co)
	}
}

// TestMatchRefusesSheetOfAnotherFace pins that a sheet whose image names a
// token on neither of its sides is left unpriced: 236521 is Pest, which
// pairs with the Spirit this listing names behind another token.
func TestMatchRefusesSheetOfAnotherFace(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	ml := NewScraper(b)

	product := MLProduct{Name: "Inkling // Spirit Token", SetName: "Strixhaven: School of Mages", TCGProductID: "236521"}
	id, err := ml.match(product)
	if !errors.Is(err, matcher.ErrUnsupported) {
		co, _ := b.GetUUID(id)
		t.Fatalf("got %v on %+v, want the row refused", err, co)
	}
}

func TestNamesTwoFaces(t *testing.T) {
	for name, want := range map[string]bool{
		"Pest":                                   false,
		"Pest // Zombie Token":                   true,
		"Treasure Token // Clue Token":           true,
		"Beast Token // Beast Token":             false,
		"Beast // Beast Double-sided Token":      false,
		"Beast // Beast Double-Faced Token":      false,
		"Beast // Beast Double-Sided Token Foil": false,
		"Punch Card (001a // 001b)":              false,
	} {
		if namesTwoFaces(name) != want {
			t.Errorf("%s: got %v, want %v", name, !want, want)
		}
	}
}

// TestMatchRefusesSheetWithoutPairing pins that a sheet of two different
// tokens the datastore pairs nowhere is left unpriced rather than put on the
// one face its image or its wording names.
func TestMatchRefusesSheetWithoutPairing(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	ml := NewScraper(b)

	for _, product := range []MLProduct{
		{Name: "Pest // Zombie Token", SetName: "Strixhaven: School of Mages", TCGProductID: "236521"},
		{Name: "Construct (22) // Treasure Double-sided Token", SetName: "Commander 2021", TCGProductID: "237026"},
		{Name: "Treasure (0026) (Non-Foil) // Officer (0032) (Surge Foil) Double-Sided Token -", SetName: "Star Trek", TCGProductID: "730112"},
		{Name: "Treasure (0039) (Surge Foil) // Officer (0009) (Non-Foil) Double-Sided Token -", SetName: "Star Trek", TCGProductID: "730115"},
		{Name: "Angel (SLD) // Soldier (CMR) Double-sided Token", SetName: "Secret Lair", TCGProductID: "514981", AmbiguousID: true},
	} {
		id, err := ml.match(product)
		if !errors.Is(err, matcher.ErrUnsupported) {
			co, _ := b.GetUUID(id)
			t.Errorf("%s: got %v on %+v, want the row refused", product.Name, err, co)
		}
	}
}

// TestMatchProductPage pins rows whose listing image names no card, read off
// their product page: an id behind a set code, a bare id in either id space,
// the Promos shelf, where only a collector number picks the printing, and a
// set's own promo shelf, where the promo printing is the one that counts.
func TestMatchProductPage(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	ml := NewScraper(b)

	tests := []struct {
		name     string
		category string
		code     string
		product  MLProduct
		set      string
		number   string
		finish   string
	}{
		{
			name: "TCGplayer id behind a set code", category: "The List",
			code: "mtgTLP269131", product: MLProduct{Name: "Elspeth, Undaunted Hero"},
			set: "PLST", number: "THB-270", finish: "nonfoil",
		},
		{
			name: "bare multiverse id", category: "Battle for Zendikar",
			code: "mtg401991", product: MLProduct{Name: "Plains (252) - Full Art"},
			set: "BFZ", number: "252", finish: "nonfoil",
		},
		{
			name: "collector number on the Promos shelf", category: "Promos",
			code: "mtgGRC_12-f", product: MLProduct{Name: "Dauntless Dourbark - Foil"},
			set: "DCI", number: "12", finish: "foil",
		},
		{
			name: "intro pack promo of a set", category: "Khans of Tarkir",
			code: "mtgMBP_93-f", product: MLProduct{Name: "Ankle Shanker - Intro Pack Foil"},
			set: "PKTK", number: "164", finish: "foil",
		},
		{
			name: "box promo spelling", category: "Zendikar",
			code: "mtgMBP_22-f", product: MLProduct{Name: "Day Of Judgment - Box Promo Foil"},
			set: "PZEN", number: "9★", finish: "foil",
		},
		{
			name: "Promos shelf of one set", category: "Promos",
			code: "mtgEURO_11", product: MLProduct{Name: "Forest"},
			set: "PELP", number: "11", finish: "nonfoil",
		},
		{
			name: "Promos shelf of one set, APAC", category: "Promos",
			code: "mtgAPAC_14", product: MLProduct{Name: "Plains"},
			set: "PALP", number: "14", finish: "nonfoil",
		},
		{
			name: "Promos shelf of one set, foil", category: "Promos",
			code: "mtgCP_2-f", product: MLProduct{Name: "Niv-Mizzet, The Firemind - Foil"},
			set: "PCMP", number: "2", finish: "foil",
		},
		{
			name: "storefront index on the Promos shelf", category: "Promos",
			code: "mtgFNMP_122-f", product: MLProduct{Name: "Anathemancer - Foil"},
			set: "F10", number: "7", finish: "foil",
		},
		{
			name: "storefront index among a card's several promos", category: "Promos",
			code: "mtgFNMP_72-f", product: MLProduct{Name: "Goblin Warchief - Foil"},
			set: "F06", number: "5", finish: "foil",
		},
		{
			name: "player rewards index, nonfoil", category: "Promos",
			code: "mtgMPRP_39", product: MLProduct{Name: "Terminate"},
			set: "P09", number: "9", finish: "nonfoil",
		},
		{
			name: "generic promo name on the prerelease shelf", category: "Zendikar",
			code: "mtgPTC_42-f", product: MLProduct{Name: "Rampaging Baloths - Promo Foil"},
			set: "PZEN", number: "178★", finish: "foil",
		},
		{
			name: "duels promo filed under its set's core category", category: "Magic 2014 Core Set",
			code: "mtgMBP_68-f", product: MLProduct{Name: "Bonescythe Sliver - Promo Foil"},
			set: "PDP14", number: "1", finish: "foil",
		},
		{
			name: "card with a single promo printing on the Promos shelf", category: "Promos",
			code: "mtgMBP_7", product: MLProduct{Name: "Windseeker Centaur"},
			set: "PHPR", number: "3", finish: "nonfoil",
		},
		{
			name: "release shelf row named prerelease", category: "Magic 2011",
			code: "mtgMLP_11-f", product: MLProduct{Name: "Ancient Hellkite - Prerelease Promo Foil"},
			set: "PM11", number: "122★", finish: "foil",
		},
		{
			name: "promo shelf id naming the promo", category: "Aether Revolt",
			code: "mtgMBP125841-f", product: MLProduct{Name: "Scrap Trawler - Buy a Box Promo Foil"},
			set: "PAER", number: "175", finish: "foil",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.product.readPage(tc.category, tc.code)
			id, err := ml.match(tc.product)
			if err != nil {
				t.Fatal(err)
			}
			co, err := b.GetUUID(id)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != tc.set || co.Number != tc.number || co.Finish != tc.finish {
				t.Errorf("landed on %s %s %s, want %s %s %s",
					co.SetCode, co.Number, co.Finish, tc.set, tc.number, tc.finish)
			}
		})
	}

	// A row no printing is provable for stays unpriced: a shelf whose index
	// is not the collector number.
	product := MLProduct{Name: "Soltari Priest - Foil"}
	product.readPage("Promos", "mtgSUS_23-f")
	_, err := ml.match(product)
	if !errors.Is(err, matcher.ErrUnsupported) {
		t.Errorf("%s: an unprovable promo row answered %v, want ErrUnsupported", product.Name, err)
	}
}

func TestNameAgrees(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	ml := NewScraper(b)

	id := b.ConvertID(matcher.IDSpaceTCGplayer, "119686")
	cardID, err := b.MatchID(id, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !ml.nameAgrees(cardID, "Bruna, The Fading Light") {
		t.Error("a double-faced card's front face should agree")
	}
	if ml.nameAgrees(cardID, "Lightning Bolt") {
		t.Error("an unrelated name should not agree")
	}
	if ml.nameAgrees(cardID, "") {
		t.Error("an empty name should not agree")
	}
}

// TestBuylistRatioBelowNM pins the buylist's ratio for a card stocked only
// below NM: it still reads the listing's price, which is the NM one.
func TestBuylistRatioBelowNM(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	ml := NewScraper(b)
	ml.rate = 1

	card := MLProduct{Name: "Bruna, The Fading Light", TCGProductID: "119686", AmbiguousID: true, ProductID: "1"}
	retail := card
	retail.Price = 10
	retail.Grades = []MLGrade{{Name: "Light Play", Price: 9, Quantity: 1}}
	ml.processProduct(modeRetail, retail)

	buy := card
	buy.Price = 5
	ml.processProduct(modeBuylist, buy)

	for id, entries := range ml.inventory {
		if len(entries) != 1 || entries[0].Conditions != mtgban.SP || entries[0].Price != 9 {
			t.Errorf("inventory holds %+v", entries)
		}
		bl := ml.buylist[id]
		if len(bl) != 1 || bl[0].PriceRatio != 50 {
			t.Errorf("buylist holds %+v, want a ratio of 50", bl)
		}
	}
	if len(ml.inventory) != 1 {
		t.Errorf("inventory holds %d cards, want 1", len(ml.inventory))
	}
}

// TestListedNMKeepsTheCheapest pins the buylist's reference price to the
// cheapest listing of a card, whichever product page answered first.
func TestListedNMKeepsTheCheapest(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	ml := NewScraper(b)
	ml.rate = 1

	card := MLProduct{Name: "Bruna, The Fading Light", TCGProductID: "119686", AmbiguousID: true}
	for i, price := range []float64{12, 10, 11} {
		retail := card
		retail.ProductID = strconv.Itoa(i)
		retail.Price = price
		retail.Grades = []MLGrade{{Name: "Near Mint", Price: price, Quantity: 1}}
		ml.processProduct(modeRetail, retail)
	}
	if len(ml.listedNM) != 1 {
		t.Fatalf("listedNM holds %v, want one card", ml.listedNM)
	}
	for id, price := range ml.listedNM {
		if price != 10 {
			t.Errorf("listedNM[%s] = %v, want 10", id, price)
		}
	}
}
