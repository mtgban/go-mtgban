package riftbound

import (
	"strings"
	"testing"
)

// subtitleFixture is one champion unit the gallery subtitles, sold in two
// finishes.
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
			"printings": [{"finish": "Normal", "id": "ogn-202_normal"}, {"finish": "Foil", "id": "ogn-202_foil"}]
		}]}
	}]}}
}}`

// TestSubtitleIsTheCardsVariant pins that the gallery subtitle a champion
// unit prints under its name is the card's Variant, on the set's card and on
// the printing of every finish, and stays out of its name.
func TestSubtitleIsTheCardsVariant(t *testing.T) {
	b, err := Load(strings.NewReader(subtitleFixture))
	if err != nil {
		t.Fatal(err)
	}
	set, err := b.GetSet("OGN")
	if err != nil {
		t.Fatal(err)
	}
	card := set.Cards[0]
	if card.Name != "Jinx" || card.Variant != "Rebel" {
		t.Errorf("the set's card reads %q, variant %q; want Jinx, Rebel", card.Name, card.Variant)
	}
	for _, uuid := range []string{"ogn-202_normal", "ogn-202_foil"} {
		printing, found := b.UUIDs[uuid]
		if !found {
			t.Fatalf("no printing %s", uuid)
		}
		if printing.Name != "Jinx" || printing.Variant != "Rebel" {
			t.Errorf("%s reads %q, variant %q; want Jinx, Rebel", uuid, printing.Name, printing.Variant)
		}
	}
}
