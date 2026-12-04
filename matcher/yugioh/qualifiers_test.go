package yugioh

import (
	"errors"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// qualifierFixture sells one number twice, once plain and once under a
// qualifier the catalog wrote into the product name, that one in two print
// runs; the second file sells the same uuids with no qualifier at all.
const qualifierFixture = `{"data": {
	"game": "yugioh",
	"sets": {"RA04": {"name": "Quarter Century Bonanza", "releaseDate": "2025-11-21"}},
	"cards": [
		{"id": "ra04-en106_1_unlimited", "name": "Dark Magician", "number": "RA04-EN106", "setCode": "RA04", "rarity": "Ultra Rare", "finish": "Unlimited", "image": "x", "externalLinks": {"tcgPlayerId": 1}},
		{"id": "ra04-en106_2_unlimited", "name": "Dark Magician", "number": "RA04-EN106", "setCode": "RA04", "rarity": "Ultra Rare", "finish": "Unlimited", "promoTypes": ["Arkana"], "variant": "Arkana", "image": "x", "externalLinks": {"tcgPlayerId": 2}},
		{"id": "ra04-en106_2_1stedition", "name": "Dark Magician", "number": "RA04-EN106", "setCode": "RA04", "rarity": "Ultra Rare", "finish": "1st Edition", "promoTypes": ["Arkana"], "variant": "Arkana", "image": "x", "externalLinks": {"tcgPlayerId": 2}}
	]
}}`

// TestVariantIsTheBackendsOwnFile pins that a card's Variant comes from the
// file its backend loaded, on every print run of the product: a second
// backend loaded from a file selling the same uuids without the qualifier
// carries none, and cannot tell the two printings apart.
func TestVariantIsTheBackendsOwnFile(t *testing.T) {
	qualified, err := Load(strings.NewReader(qualifierFixture))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := Load(strings.NewReader(strings.ReplaceAll(qualifierFixture, `"promoTypes": ["Arkana"], "variant": "Arkana", `, "")))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		b    *matcher.Backend
		want string
	}{
		{"qualified", qualified, "Arkana"},
		{"plain", plain, ""},
	} {
		for _, uuid := range []string{"ra04-en106_2_unlimited", "ra04-en106_2_1stedition"} {
			card, err := test.b.GetUUID(uuid)
			if err != nil {
				t.Fatalf("%s backend: %s: %v", test.name, uuid, err)
			}
			if card.Variant != test.want {
				t.Errorf("%s backend: %s has Variant %q, want %q", test.name, uuid, card.Variant, test.want)
			}
		}
	}
	in := matcher.InputCard{Name: "Dark Magician", Edition: "Quarter Century Bonanza", Variation: "RA04-EN106 Arkana"}
	got, err := qualified.Match(&in)
	if err != nil || got != "ra04-en106_2_unlimited" {
		t.Errorf("the qualified backend answered %q, %v; want the Arkana printing", got, err)
	}
	in = matcher.InputCard{Name: "Dark Magician", Edition: "Quarter Century Bonanza", Variation: "RA04-EN106"}
	got, err = qualified.Match(&in)
	if err != nil || got != "ra04-en106_1_unlimited" {
		t.Errorf("the qualified backend answered the bare wording %q, %v; want the plain printing", got, err)
	}
	var alias *matcher.AliasingError
	_, err = plain.Match(&in)
	if !errors.As(err, &alias) {
		t.Errorf("the backend loaded without qualifiers answered %v, want two printings it cannot tell apart", err)
	}
}
