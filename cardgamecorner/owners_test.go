package cardgamecorner

import (
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

func TestOwnersBySKU(t *testing.T) {
	editions := []storeEdition{
		{ID: 1091, Name: "DCI Promo"},
		{ID: 3105, Name: "Adventures in the Forgotten Realms"},
		{ID: promoEditionID, Name: "Promo"},
	}
	listed := []listing{
		// The catch-all edition loses to the shelf the card belongs on
		{editions[2], storeCard{ID: 1, SKU: "p2024DCISLP023", Name: "Goblin Guide", OrigName: "Guida dei Goblin", Extra: "/goblin-guide.jpg"}},
		{editions[0], storeCard{ID: 2, SKU: "p2024DCISLP023", Name: "Goblin Guide", OrigName: "Guida dei Goblin", Extra: "/goblin-guide.jpg"}},

		// A repeat with the Italian name in the English field loses
		{editions[1], storeCard{ID: 3, SKU: "AFR0205", Name: "Spoglie della Caccia", OrigName: "Spoglie della Caccia", Extra: "/spoils.jpg"}},
		{editions[1], storeCard{ID: 4, SKU: "AFR0205", Name: "Spoils of the Hunt", OrigName: "Spoglie della Caccia", Extra: "/spoils.jpg"}},

		// So does one without an image, whatever its id
		{editions[1], storeCard{ID: 5, SKU: "DSC0033", Name: "Experimental Lab", OrigName: "Laboratorio", Extra: "/noimage.png"}},
		{editions[1], storeCard{ID: 6, SKU: "DSC0033", Name: "Experimental Lab", OrigName: "Laboratorio", Extra: "/lab.jpg"}},

		// Between equals, the lower id
		{editions[1], storeCard{ID: 8, SKU: "DFT0212", Name: "Loot", OrigName: "Loot", Extra: "/loot.jpg"}},
		{editions[1], storeCard{ID: 7, SKU: "DFT0212", Name: "Loot", OrigName: "Loot", Extra: "/loot.jpg"}},
	}

	owners := ownersBySKU(listed, editions)
	for sku, want := range map[string]int{
		"p2024DCISLP023": 2,
		"AFR0205":        4,
		"DSC0033":        6,
		"DFT0212":        7,
	} {
		got := owners[sku].card.ID
		if got != want {
			t.Errorf("%s: got listing %d, want %d", sku, got, want)
		}
	}
	if len(owners) != 4 {
		t.Errorf("got %d owners, want 4", len(owners))
	}
}

func TestWantedLanguage(t *testing.T) {
	tests := []struct {
		game     matcher.Game
		language string
		edition  string
		want     bool
	}{
		{matcher.GameMagic, "EN", "Zendikar Rising", true},
		{matcher.GameMagic, "DE", "Zendikar Rising", false},
		{matcher.GameYuGiOh, "EN", "Legend of Blue Eyes White Dragon", true},
		{matcher.GameYuGiOh, "US", "Legend of Blue Eyes White Dragon", true},
		{matcher.GameYuGiOh, "IT", "Legend of Blue Eyes White Dragon", false},
		{matcher.GameMagic, "US", "Zendikar Rising", false},
		{matcher.GameMagic, "IT", "Revised EU FBB", true},
		{matcher.GameMagic, "FR", "Revised EU FBB", true},
		{matcher.GameMagic, "IT", "Revised EU FWB", true},
		{matcher.GameMagic, "DE", "Revised EU FWB", true},
		{matcher.GameMagic, "PT", "Revised EU FBB", false},
		{matcher.GameMagic, "IT", "Zendikar Rising", false},
		{matcher.GameMagic, "JP", "War of the Spark: Japanese Alternate-Art Planeswalkers", true},
		{matcher.GameMagic, "JP", "War of the Spark", false},
	}
	for _, test := range tests {
		got := wantedLanguage(test.game, test.language, test.edition)
		if got != test.want {
			t.Errorf("wantedLanguage(%s, %s, %q) = %t, want %t", test.game, test.language, test.edition, got, test.want)
		}
	}
}
