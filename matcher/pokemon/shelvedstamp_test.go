package pokemon

import (
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// TestShelvedStamp pins the stamped copies a storefront files under the set
// whose number they carry, and that the set's own card keeps answering where
// the wording names no such copy.
func TestShelvedStamp(t *testing.T) {
	b := gametest.Backend(t, matcher.GamePokemon)
	for _, tt := range []struct {
		name, edition, variation, finish string
		want                             string
	}{
		{"Oricorio", "SM - Guardians Rising", "46/145 League Promo", "Reverse Holofoil", "Oricorio|PR-1539|046|reverseholofoil"},
		{"Oricorio", "SM - Guardians Rising", "46/145", "Reverse Holofoil", "Oricorio|SM02|46|reverseholofoil"},
		{"Quaquaval", "SV01: Scarlet & Violet Base Set", "054/198 Theme Deck Exclusive", "", "Quaquaval|PR-1840|054|nonfoil"},
		{"Sandaconda", "SWSH05: Battle Styles", "082/163 EB Games Exclusive", "Holofoil", "Sandaconda|MCAP|082|holofoil"},
		{"Klara", "SWSH06: Chilling Reign", "145/198 Cosmos Foil", "Holofoil", "Klara|MCAP|145|holofoil"},
		{"Alolan Vulpix", "SM - Guardians Rising", "21/145 Toys R Us Promo", "Holofoil", "Alolan Vulpix|MCAP|021|holofoil"},
		{"Mimikyu", "SWSH03: Darkness Ablaze", "081/189 Can be Regular or Cosmos Holo", "", "Mimikyu|DAA|081|nonfoil"},
		// No shelf has a copy so stamped
		{"Rare Candy", "SM - Celestial Storm", "142/168 League Promo", "Reverse Holofoil", "Rare Candy|CES|142|reverseholofoil"},
	} {
		t.Run(tt.name+" "+tt.variation, func(t *testing.T) {
			cardID, err := b.Match(&matcher.InputCard{
				Name: tt.name, Edition: tt.edition, Variation: tt.variation,
				Finish: tt.finish, Foil: tt.finish != "",
			})
			if err != nil {
				t.Fatal(err)
			}
			co, err := b.GetUUID(cardID)
			if err != nil {
				t.Fatal(err)
			}
			if co.String() != tt.want {
				t.Errorf("got %s, want %s", co, tt.want)
			}
		})
	}
}
