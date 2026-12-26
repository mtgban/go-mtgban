package bazaarofmagic

import (
	"errors"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/lorcana"
)

func TestPreprocessLorcana(t *testing.T) {
	b := gametest.Backend(t, matcher.GameLorcana)
	for _, test := range []struct {
		set, title, finish string
		want               string // set#number, foil marked with *, or "" if refused
	}{
		{"The First Chapter", "Aladdin, Street Rat", "0", "1#105"},
		{"Reign of Jafar", "Pinocchio, Strings Attached (#61) (foil)", "1", "8#61*"},
		// The borderless art, and the foil of the plain card beside it.
		{"Winterspell", "Angel, Experiment 624 (foil) (borderless)", "1", "11#238*"},
		{"Winterspell", "Angel, Experiment 624 (foil)", "1", "11#191*"},
		// The one foil sold is the starred printing.
		{"Wilds Unknown", "Doc, Taking Notes (foil)", "1", "12#40★*"},
		{"Into the Inklands", "Dalmatian Puppy, Tail Wagger (b)", "0", "3#4b"},
		// A challenge promo shares the set with the card.
		{"Hyperia City", "Honey Lemon, Testing the Limits", "0", "14#93"},
		{"Rise of the Floodborn", "Bucky, Squirrel Squeak Tutor (errata version) (foil)", "1", "2#73*"},
		{"Archazia’s Island", "Roger Radcliff, Dog Lover", "0", "7#5"},
		// An Illumineer's Quest reprint, filed beside the original.
		{"Shimmering Skies", "Half Hexwell Crown (#223) (foil)", "1", "Q1#223*"},
		{"Promo Set 1", "Hidden Inkcaster (foil)", "1", "DLPC#36*"},
		// The promo pools number their cards alike.
		{"Promo Set 2", "Mickey Mouse, Pirate Captain (foil)", "1", "DLPC#18*"},
		// A foil alone, and no borderless art.
		{"Promo Set 2", "Jafar, High Sultan of Lorcana (#33) (borderless)", "0", ""},
		{"The First Chapter", "Aladdin, Street Rat (foil) (borderless)", "1", ""},
	} {
		l, err := preprocessLorcana(b, storeSet{Name: test.set}, test.title, test.finish)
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
		var got string
		if acceptsLorcana(b, storeSet{}, l, co) {
			got = co.SetCode + "#" + co.Number
			if co.Foil {
				got += "*"
			}
		}
		if got != test.want {
			t.Errorf("%s: got %q, want %q", test.title, got, test.want)
		}
	}
}

// A card sold in two foils answers with the one the title names.
func TestPreprocessLorcanaRainbow(t *testing.T) {
	b := gametest.Backend(t, matcher.GameLorcana)
	for title, want := range map[string]string{
		"Jack-Jack Parr, Incredible Potential (foil)":                "coldfoil",
		"Jack-Jack Parr, Incredible Potential (double rainbow foil)": "holofoil",
	} {
		l, err := preprocessLorcana(b, storeSet{Name: "Wilds Unknown"}, title, "1")
		if err != nil {
			t.Fatal(err)
		}
		cardID, err := b.Match(l.card)
		if err != nil {
			t.Errorf("%s: %v", title, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		if co.Finish != want {
			t.Errorf("%s: landed on %s, want %s", title, co, want)
		}
	}
}

func TestPreprocessLorcanaSkips(t *testing.T) {
	b := gametest.Backend(t, matcher.GameLorcana)
	for set, title := range map[string]string{
		"Hyperia City":                     "Ink Drop token (2)",
		"Illumineer's Quest: Palace Heist": "The Reforged Crown (oversized)",
	} {
		_, err := preprocessLorcana(b, storeSet{Name: set}, title, "0")
		if !errors.Is(err, errSkip) {
			t.Errorf("%s: got %v, want errSkip", title, err)
		}
	}
}
