package atomicempire

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/magic"
)

func TestReadListing(t *testing.T) {
	tests := map[string]listing{
		"Abrade":                  {name: "Abrade"},
		"[FOIL] Abrade":           {name: "Abrade", foil: true},
		"[ETCHED] Aeromoeba":      {name: "Aeromoeba", etched: true},
		"Emblem - Basri Ket":      {name: "Basri Ket Emblem"},
		"Forest (Full Art)(290)":  {name: "Forest", words: "Full Art 290", number: "290"},
		"Forest (Full Art - 281)": {name: "Forest", words: "Full Art - 281", number: "281"},
		"Island (234 - Full Art)": {name: "Island", words: "234 - Full Art", number: "234"},
		"Island (2006) (DCI)":     {name: "Island", words: "2006 DCI"},
		"Memory Test (2,6 lit)":   {name: "Memory Test", words: "2/6"},
		"Island (336-Bailey)":     {name: "Island", words: "336", number: "336"},
		"Arcbond (Prerelease Promo) (17-18 January 2015)": {name: "Arcbond", words: "Prerelease Promo 17-18 January 2015"},
	}
	for title, want := range tests {
		want.title = title
		got := readListing(&product{name: title})
		if got != want {
			t.Errorf("got  %+v\nwant %+v", got, want)
		}
	}
}

func TestMatch(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	tests := []struct {
		title, set           string
		code, number, finish string
	}{
		{"Animate Dead", "4th Edition (1995)", "4ED", "118", "nonfoil"},
		{"[FOIL] Ambush Commander", "Elves vs. Goblins", "DD1", "1", "foil"},
		{"Clickslither", "Anthology: Elves vs. Goblins (2014)", "EVG", "34", "nonfoil"},
		{"Kessig", "Planechase 2012 Planes and Phenoms", "OPC2", "21", "nonfoil"},
		{"[ETCHED] Backdraft Hellkite", "Double Masters 2022", "2X2", "449", "etched"},
		{"[ETCHED] Blue Sun's Zenith", "Strixhaven Mystical Archive", "STA", "12", "etched"},
		{"[FOIL] Forest (Full Art)(290)", "March of the Machine", "MOM", "290", "foil"},
		{"Into the Roil (Promo Pack)", "Zendikar Rising", "ZNR", "387", "nonfoil"},
		{"[FOIL] Lingering Souls", "Friday Night Magic Promo", "F12", "9", "foil"},
		{"Aether Vial (DST)", listSet, "PLST", "DST-91", "nonfoil"},
		{"Belfry Spirit (Ravnica Allegiance: Guild Kits)", listSet, "PLST", "GK2-29", "nonfoil"},
		{"[FOIL] Killbot (Enraged)", "Unstable", "UST", "145d", "foil"},
		{"Isochron Scepter", secretLair, "SLC", "9", "nonfoil"},
		{"Scavenger Regent // Exude Toxin // Scavenger Regent (Borderless)", "Tarkir: Dragonstorm", "TDM", "379", "nonfoil"},
		{"Emblem - Chandra, Awakened Inferno", "Core Set 2020", "TM20", "11", "nonfoil"},

		// The matcher does not know the versions, and answers with the ordinary card
		{"Aurelia, the Law Above (Dossier)", "Murders at Karlov Manor", "MKM", "357", "nonfoil"},
		{"[FOIL] Vein Ripper (Dossier)", "Murders at Karlov Manor", "MKM", "346", "foil"},
		{"[FOIL] Hazoret, Godseeker (First Place)", "Aetherdrift", "DFT", "462", "foil"},
		{"[FOIL] Hazoret, Godseeker (Borderless First Place)", "Aetherdrift", "DFT", "546", "foil"},
		{"Fomori Vault (Vault Frame)", "The Big Score", "BIG", "59", "nonfoil"},
		{"Geralf, the Fleshwright (Wanted)", "Outlaws of Thunder Junction", "OTJ", "287", "nonfoil"},
		{"Luminous Broodmoth (Mothra, Supersonic Queen)", "Ikoria: Lair of Behemoths", "IKO", "371", "nonfoil"},
		{"Thranduil, the Elvenking (Book Cover)", "The Hobbit", "HOB", "246", "nonfoil"},
		{"[FOIL] The Lord of the Eagles (Book Cover)", "The Hobbit", "HOB", "240", "foil"},
		{"Mother of Runes (Guay)", "Secret Lair Drop", "SLD", "297", "nonfoil"},
		{"Pack Rat (Retro)", "Ravnica Remastered", "RVR", "455", "nonfoil"},
		// The set has a borderless one too
		{"Cyclonic Rift (Retro)", "Ravnica Remastered", "RVR", "313", "nonfoil"},
		{"Force of Will (Retro)", "Dominaria Remastered", "DMR", "284", "nonfoil"},
		{"Titania, Nature's Force (Modern Frame)", "The Brothers' War Commander", "BRC", "25", "nonfoil"},
		{"[FOIL] Jace, Unraveler of Secrets (SDCC 2016)", "Media Inserts Promo", "PS16", "69", "foil"},
		{"Sheoldred, the Apocalypse (Concept) (DMU)", "Unique", "DMU", "435", "nonfoil"},
		{"[FOIL] Lightning Strike (Standard Showdown)", "WPN & Gateway Promo", "PCBB", "4", "foil"},
		{"[FOIL] Royal Assassin (#J05)", "Junior Series Promos", "PSUS", "11", "foil"},
		{"[FOIL] Royal Assassin (#E05 Euro JSS)", "Junior Series Promos", "PJSE", "2E05", "foil"},

		{"[FOIL] Glorious Anthem (European)", "Junior Series Promos", "PJSE", "1E08", "foil"},
		{"[ETCHED] Aeromoeba", "Modern Horizons 2", "MH2", "", "etched"},

		// The set has no old frame of it, but a showcase
		{"Urza's Saga (Retro)", "Modern Horizons 2", "", "", ""},
		// It says no year, and lands on the prerelease card
		{"[FOIL] Gideon of the Trials (SDCC)", "Media Inserts Promo", "", "", ""},
		// The showcase and the borderless are both of the scene
		{"Captain Kathryn Janeway (Unimatrix Zero Scene)", "Star Trek", "", "", ""},
		// The datastore has no Island of that number
		{"Island (428) (1997 - Janosch Kuhn) (5ED)", "World Championship Decks", "", "", ""},
		// It has no foil of it
		{"[FOIL] Death Tyrant", "Forgotten Realms Commander", "", "", ""},
		{"Cid, Timeless Artificer", "Final Fantasy", "", "", ""},
	}
	for _, tc := range tests {
		id, err := match(b, readListing(&product{name: tc.title, set: tc.set}))
		if tc.finish == "" {
			var alias *matcher.AliasingError
			if err == nil || !errors.Is(err, errElsewhere) && !errors.Is(err, errAmbiguous) && !errors.As(err, &alias) {
				t.Errorf("%s of %s: got %q, %v, want a refusal", tc.title, tc.set, id, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s of %s: %v", tc.title, tc.set, err)
			continue
		}
		co, err := b.GetUUID(id)
		if err != nil {
			t.Fatal(err)
		}
		if co.SetCode != tc.code || tc.number != "" && co.Number != tc.number || co.Finish != tc.finish {
			t.Errorf("%s of %s: got %s", tc.title, tc.set, co)
		}
	}
}

func TestMisprintsAreSkipped(t *testing.T) {
	for _, title := range []string{"Sol Ring (Miscut)", "[FOIL] Rhox (Pack Crimped)", "[FOIL] Agadeem Occultist (DO NOT USE)"} {
		_, err := match(nil, readListing(&product{name: title}))
		if !errors.Is(err, matcher.ErrUnsupported) {
			t.Errorf("%s: %v", title, err)
		}
	}
}

// drawing serves the page of a card with its artist, and counts the readings.
func drawing(t *testing.T, artists map[string]string) (*client, map[string]int) {
	t.Helper()
	read := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/Card/")
		read[id]++
		_, _ = fmt.Fprintf(w, `<p>Artist: <a href="/Card/List?artist=x">%s</a></p>`, artists[id])
	}))
	t.Cleanup(server.Close)
	return &client{http: server.Client(), url: server.URL}, read
}

func TestPlace(t *testing.T) {
	const sld, tmt = "Secret Lair Drop", "Teenage Mutant Ninja Turtles"
	b := gametest.Backend(t, matcher.GameMagic)
	tests := []struct {
		id, title, set, artist string
		// want is the number of the card, empty for a product left out
		want string
	}{
		{"1", "Fomori Vault", "The Big Score", "", "29"},
		{"2", "Fomori Vault (Vault Frame)", "The Big Score", "", "59"},

		{"85762", "[FOIL] Generous Gift", sld, "Ayako Ishiguro", "369"},
		{"94096", "[FOIL] Blasphemous Act", sld, "Martin Ansin", "322"},
		{"134209", "Buried Alive (Borderless)", sld, "Filipe Pagliuso", "1673"},
		// The foil claims a card alone, but two others claim its nonfoil
		{"114830", "Dragonlord Silumgar", sld, "WolfSkullJack", "9"},
		{"114831", "[FOIL] Dragonlord Silumgar", sld, "WolfSkullJack", "9"},
		{"3", "Dragonlord Silumgar", sld, "Alison Johnstun", "1974"},
		// The same card in another language
		{"4", "Elvish Mystic", sld, "Ekaterina Burmak", "805"},
		{"5", "K'rrik, Son of Yawgmoth (Phyrexian)", sld, "Chase Stone", "1204"},
		{"8", "Deathrite Shaman", sld, "Mark Riddick", "2012"},
		// The matcher answers with the one of another set
		{"111298", "Themberchaud", sld, "Yang Luo", "728"},
		{"151300", "[FOIL] Casey Jones, Vigilante", tmt, "Koji Nishino", "286"},
		{"150977", "[FOIL] April O'Neil, Hacktivist", tmt, "Ryo Kamei", "282"},
		{"166290", "[FOIL] Kirk, Commanding Officer (Borderless Tribble)", "Star Trek", "Vlad Petruchik", "330"},
		{"166291", "[FOIL] Nyota Uhura, Communications (Borderless Tribble)", "Star Trek", "Darius Zablockis", "327"},
	}
	artists := map[string]string{}
	var products []product
	for _, tc := range tests {
		artists[tc.id] = tc.artist
		products = append(products, product{id: tc.id, name: tc.title, set: tc.set, buyPrice: 1})
	}
	// The buylist repeats what is in stock, and has cards nobody sells or buys
	products = append(products, products[0],
		product{id: "6", name: "Sun Titan", set: sld}, product{id: "7", name: "Sun Titan", set: sld})
	ae := NewScraper(b)
	var read map[string]int
	ae.client, read = drawing(t, artists)
	placed, err := ae.place(context.Background(), products)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range tests {
		var got string
		co, err := b.GetUUID(placed[tc.id])
		if err == nil {
			got = co.Number
		}
		if got != tc.want {
			t.Errorf("%s of %s: got %q, want %q", tc.title, tc.set, got, tc.want)
		}
	}
	if read["1"] != 0 || read["2"] != 0 || read["6"] != 0 || read["7"] != 0 || read["85762"] != 1 {
		t.Errorf("read the pages %v", read)
	}
}
