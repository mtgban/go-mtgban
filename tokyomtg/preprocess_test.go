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

	at := place(b, shelf, listings)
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
	_, err := match(b, shelf, alone, false, place(b, shelf, []tmListing{alone}))
	if !errors.Is(err, errUnplaced) {
		t.Errorf("Flooded Strand alone: got %v, want errUnplaced", err)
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
		{"Jumpstart 2025", listing("1", "Scythecat Cub", picture, false), "J25", "24"},
		{"Modern Horizons 2 Variants Etched", listing("1", "Sword of Hearth and Home", picture, true), "MH2", "433"},
		{"Buy A Box", listing("1", "Nexus of Fate", picture, true), "M19", "306"},
		{"Asia Pacific Lands", listing("1", "Swamp", "//magiccards.info/scans/en/apac/5.jpg", false), "PALP", "5"},
	} {
		cardID, err := match(b, tc.shelf, tc.listing, tc.listing.Offers[0].Foil, nil)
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
