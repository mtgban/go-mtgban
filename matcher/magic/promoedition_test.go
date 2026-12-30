package magic

import (
	"github.com/mtgban/go-mtgban/matcher"
	"testing"
)

func TestPromoEditionDescriptions(t *testing.T) {
	realDatastore(t)
	for _, tt := range []struct {
		name, edition, variation, set, number string
		foil                                  bool
	}{
		{"Fauna Shaman", "Secret Lair Promo", "Secret Lair", "SLP", "41", false},
		{"Swords to Plowshares", "Promo", "MagicCon 2025", "PF25", "12", true},
		{"Ugin, the Spirit Dragon", "Promo", "MagicCon Retro Frame", "PF25", "6", true},
		{"Arcane Signet", "Promo", "Commandfest 2025", "PF25", "10", false},
		{"Dark Ritual", "Teenage Mutant Ninja Turtles Eternal", "Borderless Pizza Bundle Promo 131", "TMC", "131", true},
		{"Mutavault", "Star Trek Commander", "Extended Art 392", "TRC", "392", false},
		{"Mutavault", "Promo", "Extended Art", "PCMP", "12", true},
		{"Mutavault", "Champs and States", "Extended Art", "PCMP", "12", true},
		{"Mutavault", "Magic 2014", "Extended Art", "PCMP", "12", true},
		{"Flusterstorm", "Promo: Buy-A-Box", "Modern Horizons 1 Buy-a-Box", "MH1", "255", false},
		{"Flusterstorm", "Promo: Buy-A-Box", "Modern Horizons 3 Buy-a-Box", "MH3", "496", true},
		{"Glissa, the Traitor", "Promo", "Oversized Player Rewards Promo", "P11", "96", false},
		{"Wurmcoil Engine", "Promo", "Oversized Player Rewards Promo", "P10", "223", false},
		{"Gandalf the White", "Pro Tour Promos", "", "LTR", "299", false},
		{"Gandalf the White", "The Lord of the Rings: Tales of Middle-earth", "", "LTR", "19", false},
		{"Sauron, the Dark Lord", "Pro Tour Promos", "", "LTR", "301", true},
		{"Sleight of Hand", "Unique and Miscellaneous Promos", "Pro Tour Promo", "SLP", "25", false},
		{"Liliana of the Veil", "Pro Tour Promos", "", "PPRO", "2015", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := matcher.InputCard{Name: tt.name, Edition: tt.edition, Variation: tt.variation, Foil: tt.foil}
			id, err := testBackend.Match(&in)
			if err != nil {
				t.Fatal(err)
			}
			co, err := testBackend.GetUUID(id)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != tt.set || co.Number != tt.number || co.Foil != tt.foil {
				t.Fatalf("got %s, want %s #%s foil=%t", co, tt.set, tt.number, tt.foil)
			}
		})
	}
}
