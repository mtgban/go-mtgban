package strikezone

import (
	"errors"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// TestProTourAndMediaShelf pins which set the Pro Tour and Media promo
// shelves land a name on when it sits in more than one. Keeping whichever
// set matched last would price every Regional PTQ retail listing of
// Snapcaster Mage at its unrelated Regional Championship Qualifiers 2023
// printing, and let a media-insert reprint override the wording's own San
// Diego Comic-Con set on a Media listing.
func TestProTourAndMediaShelf(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	for _, tt := range []struct {
		desc, name, edition string
		wantSet, wantNumber string
	}{
		{
			desc: "a plain Pro Tour listing keeps PPRO",
			name: "Snapcaster Mage (2016 Regional PTQ)", edition: "Promos: Pro Tour",
			wantSet: "PPRO", wantNumber: "2016",
		},
		{
			desc: "wording naming the RCQ series takes PR23 instead",
			name: "Snapcaster Mage (Regional Championship Qualifiers 2023)", edition: "Promos: Pro Tour",
			wantSet: "PR23", wantNumber: "2",
		},
		{
			desc: "a name the Lord of the Rings set prints twice takes the tournament promo",
			name: "Sauron, the Dark Lord", edition: "Promos: Pro Tour",
			wantSet: "LTR", wantNumber: "301",
		},
		{
			desc: "SDCC wording is left for the core SDCC rule, not PMEI",
			name: "Jace, Memory Adept (SDCC 2013 Exclusive)", edition: "Promos: Media",
			wantSet: "PSDC", wantNumber: "60★",
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			card, err := preprocess(b, tt.name, tt.edition, "Foil")
			if err != nil {
				t.Fatalf("preprocess(%q) = %v", tt.name, err)
			}
			id, err := b.Match(card)
			if err != nil {
				t.Fatalf("Match(%q) = %v", tt.name, err)
			}
			co, err := b.GetUUID(id)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != tt.wantSet || co.Number != tt.wantNumber {
				t.Errorf("%q got %s #%s, want %s #%s", tt.name, co.SetCode, co.Number, tt.wantSet, tt.wantNumber)
			}
		})
	}
}

// TestAutographedRefusal pins that a signed Secret Lair copy is refused
// rather than priced as the plain printing it shares a name with. The check
// happens before preprocess ever reads the backend, so a nil one does.
func TestAutographedRefusal(t *testing.T) {
	name := "Ajani Goldmane (745) (Autographed)"
	_, err := preprocess(nil, name, "Secret Lair", "Foil")
	if !errors.Is(err, matcher.ErrUnsupported) {
		t.Errorf("preprocess(%q) = %v, want ErrUnsupported", name, err)
	}
}

// TestSignedHeadliner pins that a card listed "(Signed)" is its headliner
// printing, and is refused where it has none.
func TestSignedHeadliner(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	tests := []struct {
		name, edition, want string
	}{
		{"Captain Jean-Luc Picard (Borderless) (Signed)", "Star Trek", "1701D"},
		{"Lieutenant Commander Data (Borderless) (Signed)", "Star Trek", "1703"},
		{"Mr. Spock, Science Officer (Borderless) (Signed)", "Star Trek", "1702"},
		{"Lightning Bolt (Signed)", "Magic 2010", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			card, err := preprocess(b, tt.name, tt.edition, "Near Mint Foil English")
			if tt.want == "" {
				if !errors.Is(err, matcher.ErrUnsupported) {
					t.Fatalf("got %v, %v, want ErrUnsupported", card, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			card.Foil = true
			cardID, err := b.Match(card)
			if err != nil {
				t.Fatal(err)
			}
			co, err := b.GetUUID(cardID)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != "TRK" || co.Number != tt.want {
				t.Errorf("got %s #%s, want TRK #%s", co.SetCode, co.Number, tt.want)
			}
		})
	}
}
