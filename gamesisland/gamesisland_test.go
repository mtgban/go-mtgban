package gamesisland

import (
	"errors"
	"io"
	"net/url"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func TestListings(t *testing.T) {
	b := matcher.NewBackend()
	b.Game = matcher.GameMagic
	b.Sets["EOE"] = &matcher.Set{Name: "Edge of Eternities", Code: "EOE"}
	b.AddSealed("box", "Edge of Eternities Play Booster Box", "EOE", "", nil)
	b.AddSealed("pack", "Edge of Eternities Play Booster Pack", "EOE", "", nil)
	g := NewScraperSealed(b)
	base, _ := url.Parse(category + "Magic-The-Gathering/MtG-Booster-Displays-englisch")
	row := `<div class="p-c" id="result-wrapper_buy_form_1213327"><a class="title" href="/MTG-Edge">MTG - Edge of Eternities Play Booster Display - Englisch</a>
 <meta itemprop="price" content="219.99"><div class="delivery-status"><div class="signal_image status-2 small">Sofort verfügbar</div></div></div>`
	html := `<div id="p-l">` + row + strings.Replace(row, "status-2", "status-0", 1) + strings.Replace(row, "status-2", "attr-preorder", 1) + `</div><a rel="next" href="?page=2"></a>`
	inv := mtgban.InventoryRecord{}
	priced := map[string]mtgban.SealedVia{}
	next, err := g.parse(strings.NewReader(html), base, inv, priced, 1.1)
	if err != nil || next != base.String()+"?page=2" {
		t.Fatalf("next=%q err=%v", next, err)
	}
	entries := inv["box"]
	if priced["1213327"] != mtgban.SealedByName || len(entries) != 1 || entries[0].OriginalID != "1213327" {
		t.Fatalf("priced=%v inventory=%v", priced, inv)
	}
	if len(inv) != 1 || len(entries) != 1 || entries[0].Quantity != 1 || entries[0].URL != "https://games-island.eu/MTG-Edge" || entries[0].Price < 241.98 || entries[0].Price > 241.99 {
		t.Fatalf("inventory: %+v", inv)
	}
	_, err = g.parse(strings.NewReader("Validating"), base, inv, priced, 1)
	if !errors.Is(err, errValidation) {
		t.Fatalf("expected validation error, got %v", err)
	}
}

func TestProductName(t *testing.T) {
	for title, want := range map[string]string{
		"Final Fantasy Commander Deck - Englisch - Set (alle 4 Decks)":                  "Final Fantasy Commander Decks Set of 4",
		"MTG - Edge of Eternities Commander Deck - Englisch - Display (jedes Deck 2x)":  "",
		"MtG - 2016 Commander Deck - Englisch - Stalwart Unity (Verpackung beschädigt)": "",
		"MTG - Foundations Bundle - Deutsch":                                            "",
	} {
		got := productName(matcher.GameMagic, title)
		if got != want {
			t.Errorf("%q: got %q, want %q", title, got, want)
		}
	}
}

func TestCatalogs(t *testing.T) {
	for _, tc := range []struct {
		game        matcher.Game
		title, want string
	}{
		{matcher.GameLorcana, "Disney Lorcana TCG - The First Chapter Booster Display - Englisch", "The First Chapter Booster Box"},
		{matcher.GamePokemon, "Pokemon TCG - Mega Evolution 04: Chaos Rising Booster Display - Englisch", "Chaos Rising Booster Box"},
		{matcher.GamePokemon, "Pokemon TCG - Mega Evolution 04: Chaos Rising Half Booster Display - Englisch", ""},
		{matcher.GameOnePiece, "One Piece Card Game - Two Legends Booster Display (OP08) - Englisch", "Two Legends Booster Box"},
		{matcher.GameOnePiece, "One Piece Card Game - Two Legends Booster Display (OP08) - Japanisch", ""},
		{matcher.GameOnePiece, "One Piece Card Game - Legacy of the Master Booster Box (OP12) - Englisch - Sealed Case - Asia Edition", ""},
		{matcher.GameGundam, "Gundam Card Game - Newtype Rising Booster Display (GD01) - Englisch", "Newtype Rising Booster Box"},
		{matcher.GameFleshAndBlood, "Flesh & Blood TCG - Heavy Hitters Booster Display - Englisch", "Heavy Hitters Booster Box"},
		{matcher.GameYuGiOh, "YuGiOh! - Lord of the Tachyon Galaxy Booster Display - Englisch", "Lord of the Tachyon Galaxy Booster Box"},
		{matcher.GameRiftbound, "Riftbound: League of Legends - Unleashed Booster Display - Englisch", "Unleashed Booster Display"},
	} {
		got := productName(tc.game, tc.title)
		if got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.title, got, tc.want)
		}
	}
}

func TestSealedIDs(t *testing.T) {
	const title = "MTG - Edge of Eternities Play Booster Display - Englisch"
	const pack = "MTG - Edge of Eternities Play Booster Pack - Englisch"
	b, err := matcher.Open("gamesislandtest", strings.NewReader(""), matcher.WithIgnoredSealedIDs(matcher.IgnoredSealedIDs{sealedIDName: {"42": "known", "43": "ignored"}}))
	if err != nil {
		t.Fatal(err)
	}
	b.Game = matcher.GameMagic
	g := NewScraperSealed(b)
	for _, tc := range []struct {
		id, title, uuid string
		via             mtgban.SealedVia
	}{
		{"42", pack, "box", mtgban.SealedByID},
		{"43", pack, "", mtgban.SealedSkipped},
		{"44", title, "", mtgban.SealedRefused},
		{"44", pack, "pack", mtgban.SealedByName},
		{"", pack, "pack", mtgban.SealedByName},
	} {
		got := g.matchProduct(tc.id, tc.title)
		if got.UUID != tc.uuid || got.Via != tc.via {
			t.Errorf("%+v got %+v", tc, got)
		}
	}
}

func init() {
	matcher.RegisterGame("gamesislandtest", func(io.Reader) (*matcher.Backend, error) {
		b := matcher.NewBackend()
		b.Sets["EOE"] = &matcher.Set{Name: "Edge of Eternities", Code: "EOE"}
		b.AddSealed("box", "Edge of Eternities Play Booster Box", "EOE", "", map[string]string{sealedIDName: "42"})
		b.AddSealed("pack", "Edge of Eternities Play Booster Pack", "EOE", "", nil)
		return b, nil
	})
}
