package riftbound

import (
	"runtime"
	"strings"
	"testing"
	"time"
	"weak"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// TestSubtitlesAreKeptAside pins the gallery subtitle a champion unit
// prints under its name: Subtitle answers it, and the card's name stays the
// gallery's own.
func TestSubtitlesAreKeptAside(t *testing.T) {
	b := gametest.Backend(t, matcher.GameRiftbound)
	set, err := b.GetSet("OGN")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for i := range set.Cards {
		card := &set.Cards[i]
		if card.Number == "202" || card.Number == "255" {
			found[card.Number] = card.Name + "|" + Subtitle(b, card)
		}
	}
	// Jinx #202 is a champion unit, subtitled; the legend #255 is named by
	// its epithet and has none.
	if found["202"] != "Jinx|Rebel" || found["255"] != "Nine-Tailed Fox|" {
		t.Errorf("OGN #202 and #255 read %q and %q", found["202"], found["255"])
	}
	if strings.Contains(found["202"], ",") {
		t.Errorf("the subtitle reached the name: %q", found["202"])
	}
	if got := Subtitle(matcher.NewBackend(matcher.IDSpaceTCGplayer), &set.Cards[0]); got != "" {
		t.Errorf("a backend Load did not build answers %q", got)
	}
}

// subtitleFixture is one champion unit the gallery subtitles.
const subtitleFixture = `{"data": {
	"pageProps": {"page": {"blades": [{
		"type": "riftboundCardGallery",
		"sets": {"items": [{"id": "OGN", "name": "Origins", "baseSetSize": 298, "releaseDate": "2025-10-31"}]},
		"cards": {"items": [{
			"id": "ogn-202",
			"name": "Jinx",
			"subtitle": "Rebel",
			"number": "202",
			"setCode": "OGN",
			"rarity": {"value": {"id": "epic"}},
			"printings": [{"finish": "Foil", "id": "ogn-202_foil"}]
		}]}
	}]}}
}}`

// TestSubtitlesGoWithTheirBackend pins that the subtitles keep no backend
// alive: once a backend is collected its entry is deleted. The collector
// runs cleanups on its own goroutine, so the test collects until the entry
// is gone or a deadline passes.
func TestSubtitlesGoWithTheirBackend(t *testing.T) {
	key := func() weak.Pointer[matcher.Backend] {
		b, err := Load(strings.NewReader(subtitleFixture))
		if err != nil {
			t.Fatal(err)
		}
		set, _ := b.GetSet("OGN")
		if got := Subtitle(b, &set.Cards[0]); got != "Rebel" {
			t.Fatalf("Subtitle = %q, want Rebel", got)
		}
		return weak.Make(b)
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		runtime.GC()
		if _, held := subtitles.Load(key); !held {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("a collected backend's subtitles are still held")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestForgetSubtitlesDeletesTheEntry pins the cleanup itself.
func TestForgetSubtitlesDeletesTheEntry(t *testing.T) {
	b := matcher.NewBackend(matcher.IDSpaceTCGplayer)
	key := weak.Make(b)
	subtitles.Store(key, map[string]string{"u": "Rebel"})
	forgetSubtitles(key)
	if _, held := subtitles.Load(key); held {
		t.Error("forgetSubtitles left the entry")
	}
	runtime.KeepAlive(b)
}
