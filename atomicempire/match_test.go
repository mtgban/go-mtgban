package atomicempire

import (
	"errors"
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
		"Memory Test (2,6 lit)":   {name: "Memory Test", words: "2,6 lit"},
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
		{"Emblem - Chandra, Awakened Inferno", "Core Set 2020", "TM20", "11", "nonfoil"},

		// The matcher does not know the versions, and answers with the ordinary card
		{"Aurelia, the Law Above (Dossier)", "Murders at Karlov Manor", "MKM", "357", "nonfoil"},
		{"[FOIL] Vein Ripper (Dossier)", "Murders at Karlov Manor", "MKM", "346", "foil"},
		{"[FOIL] Hazoret, Godseeker (First Place)", "Aetherdrift", "DFT", "462", "foil"},
		{"[FOIL] Hazoret, Godseeker (Borderless First Place)", "Aetherdrift", "DFT", "546", "foil"},
		{"Fomori Vault (Vault Frame)", "The Big Score", "BIG", "59", "nonfoil"},
		{"Geralf, the Fleshwright (Wanted)", "Outlaws of Thunder Junction", "OTJ", "287", "nonfoil"},
		{"Luminous Broodmoth (Mothra, Supersonic Queen)", "Ikoria: Lair of Behemoths", "IKO", "371", "nonfoil"},
		{"Mother of Runes (Guay)", "Secret Lair Drop", "SLD", "297", "nonfoil"},
		{"Pack Rat (Retro)", "Ravnica Remastered", "RVR", "455", "nonfoil"},
		// The set has a borderless one too
		{"Cyclonic Rift (Retro)", "Ravnica Remastered", "RVR", "313", "nonfoil"},
		{"Force of Will (Retro)", "Dominaria Remastered", "DMR", "284", "nonfoil"},
		{"Titania, Nature's Force (Modern Frame)", "The Brothers' War Commander", "BRC", "25", "nonfoil"},
		{"[FOIL] Jace, Unraveler of Secrets (SDCC 2016)", "Media Inserts Promo", "PS16", "69", "foil"},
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
		// It has no such copy on The List, and answers with the one of the kit
		{"Belfry Spirit (Ravnica Allegiance: Guild Kits)", listSet, "", "", ""},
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

func TestPlace(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	placed := NewScraper(b).place([]product{
		{id: "1", name: "Fomori Vault", set: "The Big Score"},
		{id: "2", name: "Fomori Vault (Vault Frame)", set: "The Big Score"},
		// The buylist repeats what is in stock
		{id: "1", name: "Fomori Vault", set: "The Big Score"},
		// Two cards of one title
		{id: "3", name: "Death's Shadow", set: "Secret Lair Drop"},
		{id: "4", name: "Death's Shadow", set: "Secret Lair Drop"},
	})
	if len(placed) != 2 || placed["1"] == "" || placed["2"] == "" {
		t.Errorf("placed %v, want 1 and 2 alone", placed)
	}
}
