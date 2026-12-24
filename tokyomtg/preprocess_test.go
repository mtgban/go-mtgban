package tokyomtg

import (
	"errors"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"

	_ "github.com/mtgban/go-mtgban/matcher/magic"
)

func row(id int, numbers ...int) placed {
	p := placed{id: id}
	for _, number := range numbers {
		p.candidates = append(p.candidates, candidate{number: number})
	}
	return p
}

func TestSettle(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows []placed
		at   int
		want int // zero stays open
	}{
		{"two apart", []placed{row(1002, 1), row(1004, 2), row(1006, 3, 53), row(1008, 4)}, 2, 3},
		{"one apart", []placed{row(1001, 1), row(1002, 2), row(1003, 3, 53), row(1004, 4)}, 2, 3},
		{"other half", []placed{row(1100, 50), row(1102, 51), row(1104, 2, 52)}, 2, 52},
		{"one neighbor", []placed{row(1002, 1), row(1006, 3, 53)}, 1, 0},
		{"both fit", []placed{
			row(1002, 1), row(1004, 2), row(1006, 3, 53), row(1008, 54), row(1010, 55),
		}, 2, 0},
		{"number held by another id", []placed{
			row(1002, 1), row(1004, 2), row(1008, 4), row(1010, 5), row(1506, 3, 53),
		}, 4, 0},
	} {
		for settle(tc.rows) {
		}
		got := 0
		if len(tc.rows[tc.at].candidates) == 1 {
			got = tc.rows[tc.at].candidates[0].number
		}
		if got != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, got, tc.want)
		}
	}
}

func listing(id, name, image string, foil bool) tmListing {
	return tmListing{ID: id, Name: name, Language: english, Image: image, Offers: []tmOffer{{Foil: foil}}}
}

// unread is a listing's own page that could not be opened.
func unread(string) (tmDetails, bool) { return tmDetails{}, false }

// TestPlace runs a stretch of a shelf where most names were printed in
// several frames, as the storefront listed it.
func TestPlace(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	const shelf = "Modern Horizons 3 Variants"
	want := map[string]string{}
	var listings []tmListing
	for _, tc := range []struct{ id, name, number string }{
		{"217389", "Flare of Fortitude", "321"},
		{"217391", "Ocelot Pride", "322"},
		{"217393", "Orim's Chant", "323"},
		{"217395", "White Orchid Phantom", "324"},
		{"217397", "Wrath of the Skies", "325"},
		{"217399", "Flare of Denial", "326"},
		{"217401", "Strix Serenade", "327"},
		{"217403", "Ugin's Binding", "328"},
		{"217409", "Flare of Malice", "331"},
		{"217417", "Powerbalance", "335"},
		{"217421", "Birthing Ritual", "337"},
		{"217429", "Springheart Nantuko", "341"},
		{"217435", "Psychic Frog", "344"},
		{"217439", "Jet Medallion", "346"},
		{"217443", "Ruby Medallion", "348"},
		{"217445", "Sapphire Medallion", "349"},
		{"217447", "Archway of Innovation", "350"},
		{"217451", "Bloodstained Mire", "352"},
		{"217453", "Flooded Strand", "353"},
	} {
		listings = append(listings, listing(tc.id, tc.name, "//media.wizards.com/x.png", false))
		want[tc.id] = tc.number
	}

	at := place(b, shelf, true, listings, unread)
	for _, l := range listings {
		cardID, err := match(b, shelf, l, false, at)
		if err != nil {
			t.Errorf("%s: %v", l.Name, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		if co.SetCode != "MH3" || co.Number != want[l.ID] || co.Foil {
			t.Errorf("%s: landed on %s, want MH3 %s", l.Name, co, want[l.ID])
		}
	}

	// On its own nothing tells which frame it is
	alone := listing("217453", "Flooded Strand", "//media.wizards.com/x.png", false)
	_, err := match(b, shelf, alone, false, place(b, shelf, true, []tmListing{alone}, unread))
	if !errors.Is(err, errUnplaced) {
		t.Errorf("Flooded Strand alone: got %v, want errUnplaced", err)
	}
}

// TestPlaceLeavesOpen covers the listings that say less than their printing.
func TestPlaceLeavesOpen(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	const picture = "//media.wizards.com/x.png"
	for _, tc := range []struct {
		desc, shelf string
		split       bool
		listings    []tmListing
	}{
		{"arts sharing a number", "Fallen Empires", false, []tmListing{
			listing("20038", "Homarid", picture, false),
			listing("20039", "Homarid", picture, false),
			listing("20040", "Homarid", picture, false),
			listing("20041", "Homarid", picture, false),
		}},
		{"a misprint sharing a number", "Portal", false, []tmListing{
			listing("1", "Blaze", picture, false),
		}},
		{"a set with no variants shelf", "The Brothers' War Retro Artifacts", false, []tmListing{
			listing("174201", "Altar of Dementia", picture, false),
		}},
		{"a name twice on a regular shelf", "Duskmourn: House of Horror", true, []tmListing{
			listing("224398", "Norin, Swift Survivalist", picture, false),
			listing("224702", "Norin, Swift Survivalist", picture, false),
		}},
	} {
		at := place(b, tc.shelf, tc.split, tc.listings, unread)
		for _, l := range tc.listings {
			cardID, err := match(b, tc.shelf, l, false, at)
			if !errors.Is(err, errUnplaced) {
				t.Errorf("%s: %s %s: got %q, %v, want errUnplaced", tc.desc, l.ID, l.Name, cardID, err)
			}
		}
	}
}

// TestPlaceByPage tells apart the arts sharing a number by what their own pages
// say.
func TestPlaceByPage(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	const picture = "//media.wizards.com/x.png"
	pages := map[string]tmDetails{
		"20038": {Artist: "Quinton Hoover"},
		"20039": {Artist: "Heather Hudson"},
		"72289": {
			Artist: "Anson Maddocks",
			Flavor: `"Only a necromancer would create such a foul form of divination."` +
				"—Gerda Äagesdotter, Archmage of the Unseen",
		},
		// Nobody the datastore knows
		"20040": {Artist: "Somebody Else"},
	}
	read := func(id string) (tmDetails, bool) {
		page, found := pages[id]
		return page, found
	}
	for _, tc := range []struct{ shelf, id, name, artist, number string }{
		{"Fallen Empires", "20038", "Homarid", "Quinton Hoover", ""},
		{"Fallen Empires", "20039", "Homarid", "Heather Hudson", ""},
		{"Alliances", "72289", "Casting of Bones", "Anson Maddocks", "44b"},
		{"Fallen Empires", "20040", "Homarid", "", ""},
	} {
		l := listing(tc.id, tc.name, picture, false)
		cardID, err := match(b, tc.shelf, l, false, place(b, tc.shelf, false, []tmListing{l}, read))
		if tc.artist == "" {
			if !errors.Is(err, errUnplaced) {
				t.Errorf("%s %s: got %q, %v, want errUnplaced", tc.id, tc.name, cardID, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s %s: %v", tc.id, tc.name, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		if co.Artist != tc.artist || tc.number != "" && co.Number != tc.number {
			t.Errorf("%s %s: landed on %s by %s", tc.id, tc.name, co, co.Artist)
		}
	}
}

// TestPlaceByFoiling reads the printing off what the storefront calls its foil,
// its flavor name and the kind of shelf it is on.
func TestPlaceByFoiling(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	const (
		holiday  = "The Lord of the Rings: Tales of Middle-earth (Holiday)"
		variants = "The Lord of the Rings: Tales of Middle-earth Commander Variants"
		bridge   = "Bridge of Khazad-dûm (Ensnaring Bridge)"
	)
	for _, tc := range []struct {
		shelf, name, foiling string
		foil                 bool
		set, number          string
	}{
		{variants, bridge, plainFoil, true, "LTC", "350"},
		{variants, bridge, "Surge", true, "LTC", "380"},
		{variants, bridge, serializedFoil, true, "LTC", "380z"},
		{holiday, "Took Reaper", "Silver", true, "LTR", "486"},
		{holiday, "Took Reaper", "", false, "LTR", "486"},
		{"Secret Lair Drop Series", "Gaia's Dark Hammer (Colossus Hammer)", "", false, "SLD", "1866"},
		// Numbered past the set's base size on both shelves
		{"Modern Horizons 3 Commander", "Polygoyf", "", false, "M3C", "117"},
		{"Modern Horizons 3 Commander Variants", "Polygoyf", "", false, "M3C", "65"},
		{"Star Trek Commander", "World at War", "", false, "TRC", "456"},
		{"Star Trek Commander Variants", "World at War", "", false, "TRC", "296"},
	} {
		l := listing("1", tc.name, "//media.wizards.com/x.png", tc.foil)
		l.Foiling = tc.foiling
		cardID, err := match(b, tc.shelf, l, tc.foil, place(b, tc.shelf, true, []tmListing{l}, unread))
		if err != nil {
			t.Errorf("%s %q: %v", tc.name, tc.foiling, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		if co.SetCode != tc.set || co.Number != tc.number || co.Foil != tc.foil {
			t.Errorf("%s %q: landed on %s, want %s %s", tc.name, tc.foiling, co, tc.set, tc.number)
		}
	}
}

// TestSerialized keeps a numbered copy's price apart from its printing's, even
// where the picture is the numbered copy's.
func TestSerialized(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	const shelf = "Ravnica Remastered Variants"
	set, _, _ := readShelfName(b, shelf)
	if set == nil {
		t.Fatalf("%s names no set", shelf)
	}
	for _, card := range set.Cards {
		if !isSerialized(card) {
			continue
		}
		l := listing("1", card.Name, "//cards.scryfall.io/normal/front/x/y/"+card.Identifiers["scryfallId"]+".jpg", true)
		for _, foiling := range []string{plainFoil, serializedFoil} {
			l.Foiling = foiling
			cardID, err := match(b, shelf, l, true, place(b, shelf, true, []tmListing{l}, unread))
			if err != nil {
				if foiling == serializedFoil {
					t.Errorf("%s: %v", card, err)
				}
				continue
			}
			co, err := b.GetUUID(cardID)
			if err != nil {
				t.Fatal(err)
			}
			if isSerialized(co.Card) != (foiling == serializedFoil) {
				t.Errorf("%s called %s: landed on %s", card.Name, foiling, co)
			}
		}
	}
}

// TestReopenShared takes a guess back from a listing whose printing another
// one can only be.
func TestReopenShared(t *testing.T) {
	plain := candidate{matcher.Card{UUID: "plain"}, 1}
	frame := candidate{matcher.Card{UUID: "frame"}, 2}
	rows := []placed{
		{listing: listing("1", "Card", "", true), candidates: []candidate{plain}, all: []candidate{plain}},
		{listing: listing("2", "Card", "", true), candidates: []candidate{plain}, all: []candidate{plain, frame}},
		{listing: listing("3", "Card", "", false), candidates: []candidate{plain}, all: []candidate{plain, frame}},
	}
	reopenShared(rows)
	for i, want := range []int{1, 2, 1} {
		if len(rows[i].candidates) != want {
			t.Errorf("listing %s: %d printings left, want %d", rows[i].listing.ID, len(rows[i].candidates), want)
		}
	}
}

// TestSplitShelves reads which sets keep their variants apart.
func TestSplitShelves(t *testing.T) {
	split := splitShelves([]tmSet{
		{Name: "Modern Horizons 2"}, {Name: "Modern Horizons 2 Variants Etched"},
		{Name: "Bloomburrow"}, {Name: "Bloomburrow Variants"}, {Name: "Homelands"},
	})
	if len(split) != 2 || !split["Modern Horizons 2"] || !split["Bloomburrow"] {
		t.Errorf("got %v", split)
	}
}

func TestMatch(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	const picture = "//media.wizards.com/x.png"
	for _, tc := range []struct {
		shelf       string
		listing     tmListing
		set, number string
	}{
		{"Modern Horizons 3", listing("1", "Flare of Fortitude", picture, true), "MH3", "26"},
		{"Breaking News Bonus Sheet", listing("1", "Archive Trap", picture, false), "OTP", "7"},
		{"Stardates Cards", listing("1", "Decree of Pain", picture, false), "SDS", "9"},
		{"Summer / Edgar", listing("1", "Counterspell", picture, false), "SUM", "54"},
		{"Jumpstart 2025", listing("1", "Scythecat Cub", picture, false), "J25", "24"},
		{"Modern Horizons 2 Variants Etched", listing("1", "Sword of Hearth and Home", picture, true), "MH2", "433"},
		{"Buy A Box", listing("1", "Nexus of Fate", picture, true), "M19", "306"},
		{"Asia Pacific Lands", listing("1", "Swamp", "//magiccards.info/scans/en/apac/5.jpg", false), "PALP", "5"},
		// The variant is filed under the front name alone
		{"Tarkir: Dragonstorm Variants", listing("1", "Marang River Regent // Coil and Catch", picture, true), "TDM", "378"},
		// Told by the listing's id, its shelf being The List
		{"The List", listing("166988", "Rafiq of the Many", picture, false), "ALA", "250"},
	} {
		at := place(b, tc.shelf, true, []tmListing{tc.listing}, unread)
		cardID, err := match(b, tc.shelf, tc.listing, tc.listing.Offers[0].Foil, at)
		if err != nil {
			t.Errorf("%s: %v", tc.listing.Name, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		if co.SetCode != tc.set || co.Number != tc.number || (co.Foil || co.Etched) != tc.listing.Offers[0].Foil {
			t.Errorf("%s: landed on %s, want %s %s", tc.listing.Name, co, tc.set, tc.number)
		}
	}

	// Time Warp came in foil and etched, and the shelf says which
	for shelf, etched := range map[string]bool{"Mystical Archive": false, "Mystical Archive Etched": true} {
		cardID, err := match(b, shelf, listing("1", "Time Warp", picture, true), true, nil)
		if err != nil {
			t.Errorf("%s: %v", shelf, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		if co.SetCode != "STA" || co.Etched != etched || co.Foil == etched {
			t.Errorf("%s: landed on %s", shelf, co)
		}
	}

	// A shelf the matcher cannot read never prices a regular printing
	cardID, err := match(b, "Some Bonus Sheet", listing("1", "Archive Trap", picture, false), false, nil)
	if err == nil {
		t.Errorf("Archive Trap on an unknown shelf: matched %s", cardID)
	}
}

func TestUnsupported(t *testing.T) {
	for _, tc := range []struct {
		listing tmListing
		want    bool
	}{
		{tmListing{Name: "Opt", Language: english}, false},
		{tmListing{Name: "Opt", Language: "Italian Version"}, true},
		{tmListing{ID: "180366", Name: "Phyrexian Arena", Language: "Phyrexian Version"}, false},
		{tmListing{Name: "Opt by Someone"}, true},
		{tmListing{Name: "Opt (Signed)", Language: english}, true},
		{tmListing{Name: "Mox Jet (12345)", Language: english, Image: "//tokyomtg.com" + highEnd + "1.jpg"}, false},
		{tmListing{Name: "Mox Jet (12345)", Language: "Italian Version", Image: "//tokyomtg.com" + highEnd + "1.jpg"}, true},
	} {
		got := unsupported(tc.listing)
		if got != tc.want {
			t.Errorf("%+v: got %t", tc.listing, got)
		}
	}
}
