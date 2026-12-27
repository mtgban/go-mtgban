package bazaarofmagic

import (
	"errors"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func TestPreprocessMatch(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	tests := []struct {
		set    storeSet
		title  string
		finish string
		want   string // SET#number, foil marked with *
		cond   mtgban.Condition
	}{
		{storeSet{"4ed", "4th Edition"}, "Strip Mine (EX)", "0", "4ED#363", mtgban.SP},
		{storeSet{"4ed", "4th Edition"}, "Lightning Bolt (BB) (Chinese)", "0", "4BBZHT#208", mtgban.NM},
		{storeSet{"4ed", "4th Edition"}, "Library of Leng (BB) (Japanese)", "0", "4BB#333", mtgban.NM},
		{storeSet{"10e", "10th Edition"}, "Forest (3) (foil)", "1", "10E#382*", mtgban.NM},
		{storeSet{"10e", "10th Edition"}, "Goblin token (1/1)", "0", "T10E#4", mtgban.NM},
		{storeSet{"ctrk", "Star Trek Variants"}, "A Good Day to Die (#438) (Klingon) (foil) (showcase)", "1", "TRK#438*", mtgban.NM},
		{storeSet{"ctrk", "Star Trek Variants"}, "Forest (#486) (surge foil) (full art)", "6", "TRK#486*", mtgban.NM},
		{storeSet{"sds", "Star Trek Stardates Cards"}, "Sheoldred, the Apocalypse (borderless)", "0", "SDS#11", mtgban.NM},
		// The nth art in collector number order, accents folded.
		{storeSet{"all", "Alliances"}, "Agent of Stromgald (2)", "0", "ALL#64b", mtgban.NM},
		{storeSet{"all", "Alliances"}, "Lim-Dul's High Guard (2)", "0", "ALL#55b", mtgban.NM},
		{storeSet{"avr", "Avacyn Restored"}, "Spirit token (2) (1/1)", "0", "TAVR#4", mtgban.NM},
		{storeSet{"dd3_jvc", "Anthology: Jace vs. Chandra"}, "Island (2)", "0", "JVC#31", mtgban.NM},
		// The full-art land is the plain number, its sibling the "a".
		{storeSet{"bfz", "Battle for Zendikar"}, "Forest (#272b) (full art)", "0", "BFZ#272", mtgban.NM},
		// Full-art lands are counted before the others.
		{storeSet{"zen", "Zendikar"}, "Forest (2) (foil) (full art)", "1", "ZEN#247*", mtgban.NM},
		{storeSet{"zen", "Zendikar"}, "Forest (6)", "0", "ZEN#247a", mtgban.NM},
		{storeSet{"cvow", "Innistrad: Crimson Vow Variants"}, "Runo Stromkirk (2) (showcase)", "0", "VOW#327", mtgban.NM},
		{storeSet{"sta", "Strixhaven: School of Mages Mystical Archive"}, "Doom Blade (2) (showcase) (Japanese)", "0", "STA#91", mtgban.NM},
		// A showcase is whatever frame the set's variants have.
		{storeSet{"cinr", "Innistrad Remastered Variants"}, "Village Rites (showcase)", "0", "INR#392", mtgban.NM},
		{storeSet{"cinr", "Innistrad Remastered Variants"}, "Edgar Markov (#328) (showcase)", "0", "INR#328", mtgban.NM},
		{storeSet{"cbrr", "The Brothers' War Retro Artifacts Variants"}, "Ivory Tower (showcase)", "0", "BRR#86", mtgban.NM},
		{storeSet{"cbot", "The Brothers' War Transformers Variants"}, "Optimus Prime, Hero (showcase)", "0", "BOT#27", mtgban.NM},
		{storeSet{"cmh2", "Modern Horizons 2 Variants"}, "Garth One-Eye (retro frame) (showcase)", "0", "MH2#420", mtgban.NM},
		{storeSet{"cmh2", "Modern Horizons 2 Variants"}, "Garth One-Eye (sketch) (showcase)", "0", "MH2#365", mtgban.NM},
		{storeSet{"giko", "Ikoria: Lair of Behemoths Godzilla series"}, "Illuna, Apex of Wishes (borderless)", "0", "IKO#379", mtgban.NM},
		{storeSet{"dvow", "Innistrad: Crimson Vow Dracula series"}, "Sorin the Mirthless (borderless)", "0", "VOW#337", mtgban.NM},
		// The datastore gives these codes to the reprint.
		{storeSet{"evg", "Elves vs. Goblins"}, "Wirewood Symbiote", "0", "DD1#17", mtgban.NM},
		{storeSet{"dd3_evg", "Anthology: Elves vs. Goblins"}, "Wirewood Symbiote", "0", "EVG#17", mtgban.NM},
		{storeSet{"mb1", "Mystery Booster"}, "Slivdrazi Monstrosity", "0", "CMB1#102", mtgban.NM},
		{storeSet{"cmb1", "Mystery Booster Playtest Cards 2019 without Planeswalker Symbol"}, "Slivdrazi Monstrosity", "0", "CMB2#102", mtgban.NM},
		{storeSet{"m3c", "Modern Horizons 3 Commander"}, "Omo, Queen of Vesuva (foil)", "1", "M3C#2*", mtgban.NM},
		{storeSet{"m3c", "Modern Horizons 3 Commander"}, "Barrowgoyf", "0", "M3C#102", mtgban.NM},
		{storeSet{"sld", "Secret Lair Drop Series"}, "Sol Ring (Deadpool) (confetti foil)", "11", "SLD#IFIYW-10*", mtgban.NM},
		{storeSet{"pov", "Overige promo's"}, "Path of Ancestry (#914) (foil) (borderless)", "1", "SLD#914*", mtgban.NM},
		{storeSet{"pov", "Overige promo's"}, "Liliana of the Dark Realms (Comic-Con 2013) (foil)", "1", "PSDC#102★*", mtgban.NM},
		{storeSet{"pov", "Overige promo's"}, "Sliver token (1/1)", "0", "P03#3", mtgban.NM},
		{storeSet{"fnm", "Friday Night Magic"}, "Infernal Grasp (foil)", "1", "MID#389*", mtgban.NM},
		{storeSet{"usg", "Urza's Saga"}, "Karn, Silver Golem (P)", "0", "USG#298", mtgban.PO},
		// The inserts the datastore holds beside a set's tokens.
		{storeSet{"neo", "Kamigawa: Neon Dynasty"}, "Substitute card (3)", "0", "SNEO#3", mtgban.NM},
		{storeSet{"eld", "Throne of Eldraine"}, "On an Adventure card", "0", "TELD#20", mtgban.NM},
		{storeSet{"iko", "Ikoria: Lair of Behemoths"}, "Companion card", "0", "TIKO#13", mtgban.NM},
		// A land program's colors are its arts.
		{storeSet{"apa", "Apac Lands"}, "Forest (clear)", "0", "PALP#11", mtgban.NM},
		{storeSet{"eur", "Euro Lands"}, "Swamp (purple)", "0", "PELP#15", mtgban.NM},
		{storeSet{"sld", "Secret Lair Drop Series"}, "Command Tower (#806) (Hatsune Miku) (foil) (full art) (Japanese)", "1", "SLD#806★jpn*", mtgban.NM},
		// The number after the slash is the copy's serial number.
		{storeSet{"cwho", "Doctor Who Variants"}, "The First Doctor (#398/501) (double rainbow foil) (showcase)", "10", "WHO#552z*", mtgban.NM},
		// The Chinese alternate arts are not counted for an English listing.
		{storeSet{"por", "Portal"}, "Forest (2)", "0", "POR#213", mtgban.NM},
		{storeSet{"por", "Portal"}, "Forest (4)", "0", "POR#215", mtgban.NM},
		{storeSet{"plist", "The List"}, "Plains (#394) (LCI)", "0", "PLST#LCI-394", mtgban.NM},
	}
	for _, test := range tests {
		l, err := preprocess(b, test.set, test.title, test.finish)
		if err != nil {
			t.Errorf("%s: %v", test.title, err)
			continue
		}
		cardID, err := b.Match(l.card)
		if err != nil {
			t.Errorf("%s: %v", test.title, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		if !accepts(b, test.set, l, co) {
			t.Errorf("%s: refused on %s", test.title, co)
		}
		got := co.SetCode + "#" + co.Number
		if co.Foil {
			got += "*"
		}
		if got != test.want || l.cond != test.cond {
			t.Errorf("%s: got %s %s, want %s %s", test.title, got, l.cond, test.want, test.cond)
		}
	}
}

// TestMatchRows reads rows through the whole of the scraper's matching, where
// the store's own id and the promo shelves settle what a title leaves open.
func TestMatchRows(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	bom := &BazaarOfMagic{backend: b}
	for _, test := range []struct {
		set  storeSet
		row  storeRow
		want string // SET#number, foil marked with *, empty where it must not land
	}{
		// The id names the Game Day List printing the title misnumbers.
		{storeSet{"plist", "The List"}, storeRow{ID: "9050721", Title: "Abrade (Game Day) (full art)", Finish: "0"}, "PLST#HOU-83"},
		// Made nonfoil alone, whatever the store calls it.
		{storeSet{"sld", "Secret Lair Drop Series"}, storeRow{ID: "9128243", Title: "Swords to Plowshares (#713) (foil) (borderless)", Finish: "1"}, "SLD#713"},
		// A serialized printing, which its bare number does not reach.
		{storeSet{"cltr", "Lord of the Rings: Tales of Middle-earth Variants"}, storeRow{ID: "9091968", Title: "The One Ring (Dark Speech) (foil) (borderless)", Finish: "1"}, "LTR#0*"},
		// The one promo of the name the store's promo set can hold.
		{storeSet{"fnm", "Friday Night Magic"}, storeRow{ID: "9063041", Title: "Expressive Iteration (foil)", Finish: "1"}, "STX#379*"},
		// Two promos of the name, which the title does not tell apart.
		{storeSet{"pmh2", "Modern Horizons 2 Promos"}, storeRow{ID: "x", Title: "Swamp", Finish: "0"}, ""},
	} {
		cardID, _, ok := bom.match(test.set, test.row)
		got := ""
		if ok {
			co, err := b.GetUUID(cardID)
			if err != nil {
				t.Fatal(err)
			}
			got = co.SetCode + "#" + co.Number
			if co.Foil {
				got += "*"
			}
		}
		if got != test.want {
			t.Errorf("%s: got %q, want %q", test.row.Title, got, test.want)
		}
	}
}

func TestPreprocessSkips(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, test := range []struct {
		set   storeSet
		title string
	}{
		{storeSet{"4ed", "4th Edition"}, "Zombie Master (signed)"},
		{storeSet{"3ed", "Revised"}, "Badlands (altered)"},
		{storeSet{"2ed", "Unlimited"}, "Timetwister (BGS 8.5)"},
		// One of two promos the title does not tell apart.
		{storeSet{"pov", "Overige promo's"}, "Serra Angel (2) (foil)"},
		{storeSet{"pov", "Overige promo's"}, "Forest (12) (foil)"},
		// Cards The List never printed.
		{storeSet{"plist", "The List"}, "Plains (#393) (LCI)"},
		{storeSet{"plist", "The List"}, "Tetsuko Umezawa, Fugitive (MOC)"},
	} {
		_, err := preprocess(b, test.set, test.title, "0")
		if !errors.Is(err, errSkip) {
			t.Errorf("%s: got %v, want errSkip", test.title, err)
		}
	}
}

// Match settles on a printing the listing cannot be.
func TestAcceptsRefuses(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, test := range []struct {
		set    storeSet
		title  string
		finish string
	}{
		// Printed in the other finish alone.
		{storeSet{"sld", "Secret Lair Drop Series"}, "Shivan Dragon (#716) (foil) (borderless)", "1"},
		// A prerelease promo, which has a set of its own.
		{storeSet{"pspm", "Marvel's Spider-Man Promo's"}, "Gwenom, Remorseless (foil)", "1"},
		{storeSet{"pov", "Overige promo's"}, "Arcane Signet (retro frame) (foil)", "1"},
		// No promo at all.
		{storeSet{"pov", "Overige promo's"}, "Gandalf the White", "0"},
		// A 30th Anniversary promo, which lands on an older one.
		{storeSet{"pov", "Overige promo's"}, "Eternal Witness (foil)", "1"},
		{storeSet{"pov", "Overige promo's"}, "Path of Ancestry (foil)", "1"},
		// Player Rewards and Arena League have sets of their own.
		{storeSet{"pov", "Overige promo's"}, "Pyroclasm", "0"},
		{storeSet{"pov", "Overige promo's"}, "Diabolic Edict (foil)", "1"},
		// No etched finish.
		{storeSet{"pov", "Overige promo's"}, "Arcane Signet (foil-etched)", "2"},
		// The List holds the showcase card alone.
		{storeSet{"plist", "The List"}, "Canyon Jerboa (#7)", "0"},
		// A promo pack card, which lands on a later promo.
		{storeSet{"fnm", "Friday Night Magic"}, "Expressive Iteration", "0"},
	} {
		l, err := preprocess(b, test.set, test.title, test.finish)
		if err != nil {
			t.Fatal(err)
		}
		cardID, err := b.Match(l.card)
		if err != nil {
			t.Errorf("%s: %v", test.title, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		if accepts(b, test.set, l, co) {
			t.Errorf("%s: accepted on %s", test.title, co)
		}
	}
}
