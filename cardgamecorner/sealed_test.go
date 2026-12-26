package cardgamecorner

import (
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// sealedBackend is a game of one set holding the named products, each under
// its name as uuid, with the identifiers ids gives some of them.
func sealedBackend(game matcher.Game, ids map[string]map[string]string, names ...string) *matcher.Backend {
	b := &matcher.Backend{
		Game:           game,
		UUIDs:          map[string]*matcher.CardObject{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets:           map[string]*matcher.Set{"SET": {Name: "Some Set", Code: "SET"}},
	}
	for _, name := range names {
		b.AddSealed(name, name, "SET", "", ids[name])
	}
	b.SortSealed()
	b.IndexSets()
	return b
}

func TestSealedName(t *testing.T) {
	for _, tt := range []struct {
		title, want string
		english     bool
	}{
		{"MTG - Star Trek Play Booster Box English", "Star Trek Play Booster Box", true},
		{"Avatar: The Last Airbender - Play Booster - MTG English", "Avatar: The Last Airbender - Play Booster", true},
		{"Riftbound: League of Legends TCG – Vendetta Booster Display (24 packs) – EN English", "Vendetta Booster Display", true},
		{"Riftbound Legacy Vault Bundle ENG English", "Legacy Vault Bundle", true},
		{"Pitch Black Booster Box - Booster Boxes English", "Pitch Black Booster Box", true},
		{"Scarlet and Violet: Surging Sparks - Booster Box English", "Surging Sparks - Booster Box", true},
		// Italian printings the language field calls English.
		{"Tin da Collezione Megaforze - Mega Zeraora EX – ITA English", "", false},
		{"Pokemon Toolkit 2026 (IT) English", "", false},
		{"Star Trek: Prerelease Pack Italiano", "", false},
		{"Magic Booster Boxes - Shadows over Innistrad (36 Boosters) Japanese", "", false},
	} {
		got, english := sealedName(sealedProduct{Name: tt.title})
		if got != tt.want || english != tt.english {
			t.Errorf("sealedName(%q) = %q, %v, want %q, %v", tt.title, got, english, tt.want, tt.english)
		}
	}
}

func TestSealedMatchProduct(t *testing.T) {
	type listing struct {
		product sealedProduct
		want    string
		via     mtgban.SealedVia
		reason  string
	}
	for game, test := range map[matcher.Game]struct {
		ids      map[string]map[string]string
		names    []string
		listings []listing
	}{
		matcher.GameMagic: {
			map[string]map[string]string{
				"Theros Booster Box":    {sealedIDName: "7"},
				"Star Trek Draft Night": {"mcmId": "897536"},
			},
			[]string{"Theros Booster Box", "Star Trek Draft Night", "Star Trek Bundle", "Marvel Super Heroes Bundle"},
			[]listing{
				{sealedProduct{ID: "7", Name: "Anything the id names", Language: "IT"}, "Theros Booster Box", mtgban.SealedByID, ""},
				// The store leaves the name and language of a product empty
				// now and then: its id still names it, and nothing else does.
				{sealedProduct{ID: "7"}, "Theros Booster Box", mtgban.SealedByID, ""},
				{sealedProduct{ID: "13", Language: "EN", Image: "/prodotti/897536.png"}, "", mtgban.SealedRefused, sealedNoMatch},
				// The image's Cardmarket id settles a name the resolver
				// could not read.
				{sealedProduct{ID: "8", Name: "MTG Frattura della Realtà Draft Night English", Language: "EN", Image: "/prodotti/897536.png"}, "Star Trek Draft Night", mtgban.SealedByBridge, ""},
				{sealedProduct{ID: "9", Name: "MTG - Star Trek Fat Pack Bundle English", Language: "EN", Image: "/prodotti/Immagine.jpg"}, "Star Trek Bundle", mtgban.SealedByName, ""},
				{sealedProduct{ID: "10", Name: "MTG - Star Trek Fat Pack Bundle Italiano", Language: "IT"}, "", mtgban.SealedRefused, sealedLanguage},
				{sealedProduct{ID: "11", Name: "Theros Booster Box English", Language: "EN"}, "", mtgban.SealedRefused, sealedHoldsOwnID},
				// A set of scene boxes is not the bundle.
				{sealedProduct{ID: "12", Name: "Bundle Scene Box Set Marvel Super Heroes English", Language: "EN"}, "", mtgban.SealedRefused, sealedNoMatch},
			},
		},
		matcher.GamePokemon: {
			nil,
			[]string{"Perfect Order 3 Pack Blister [Chikorita]", "V Battle Deck [Corviknight V]"},
			[]listing{
				{sealedProduct{ID: "1", Name: "Pokémon V Battle Deck - Corviknight V English", Language: "EN"}, "V Battle Deck [Corviknight V]", mtgban.SealedByName, ""},
				// Each blister comes in two versions, and the listing does
				// not say which.
				{sealedProduct{ID: "2", Name: "Perfect Order - 3 Pack Blister English", Language: "EN"}, "", mtgban.SealedRefused, sealedNoMatch},
				{sealedProduct{ID: "3", Name: "Pokemon Toolkit 2026 (IT) English", Language: "EN"}, "", mtgban.SealedRefused, sealedLanguage},
			},
		},
		matcher.GameYuGiOh: {
			nil,
			[]string{"25th Anniversary Rarity Collection Booster Box", "Duelist Nexus Booster Box [1st Edition]"},
			[]listing{
				{sealedProduct{ID: "1", Name: "Duelist Nexus Booster Box English", Language: "EN"}, "Duelist Nexus Booster Box [1st Edition]", mtgban.SealedByName, ""},
				{sealedProduct{ID: "2", Name: "Rarity Collection 2 25th Anniversary Booster Box English", Language: "EN"}, "", mtgban.SealedRefused, sealedNoMatch},
			},
		},
	} {
		cgc, err := NewScraperSealed(sealedBackend(game, test.ids, test.names...))
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range test.listings {
			got := cgc.matchProduct(row.product)
			want := mtgban.SealedMatch{StoreID: row.product.ID, Name: row.product.Name, UUID: row.want, Via: row.via, Reason: row.reason}
			if got != want {
				t.Errorf("%s: got %+v, want %+v", game, got, want)
			}
		}
	}
}
