package magicstronghold

import (
	"errors"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/games"
)

func TestNames(t *testing.T) {
	co := &matcher.CardObject{Card: matcher.Card{Name: "Immard, the Stormcleaver", FlavorName: "Guile, Sonic Soldier"}}
	for title, want := range map[string]bool{
		"Immard, the Stormcleaver - Foil": true,
		"Guile, Sonic Soldier":            true,
		"Another Card":                    false,
		"?! (Promo)":                      false,
		"":                                false,
	} {
		l := readListing(&product{Name: title})
		if l.names(co) != want {
			t.Errorf("%q: want %v", title, want)
		}
	}
}

func TestMatch(t *testing.T) {
	for _, tc := range []struct {
		game                               matcher.Game
		category, name, finish, img, wants string
	}{
		{matcher.GameMagic, "Reality Fracture", "Ajani Resolute - Foil Promo", "Foil", "magic_singles/pfra/46074aa4-89bb-4f97-bc39-738d8a723130_1792900437.jpg", "Ajani Resolute|PFRA|195p|foil"},
		{matcher.GameMagic, "Marvel Super Heroes Commander", "Foreboding Ruins - Foil Extended Art", "Foil", "magic_singles/msc/8fd4bbaa-8e5a-4a12-9a7b-6dbc8bfefb3f_1783903121.jpg", ""},
		{matcher.GameMagic, "Marvel Super Heroes", "Wall // Alien - Token", "Regular", "magic_singles/tmsh/82d35a61-3c87-405d-b857-cf43067cb1c4_eca87cbb-5958-4775-93ce-b1d4c7ef3a99_1782723059_1782723051.jpg", "Wall // Alien|TMSH|1//11|nonfoil"},
		{matcher.GameMagic, "Secrets of Strixhaven: Mystical Archive - Japanese", "Abrade (JA) - Silver Scroll Foil Extended Art", "Foil", "magic_singles/soa/75120201-e3bb-496f-84e2-5cab08f0b79e_1783903878.jpg", "Abrade|SOA|167|foil"},
		{matcher.GameMagic, "Avatar: The Last Airbender", "Aang, at the Crossroads // Aang, Destined Savior - Foil Prerelease Promo", "Foil", "magic_singles/ptla/44d42fdd-752a-45a8-a5f4-73470511fa78_1783904718_1783904718.jpg", "Aang, at the Crossroads // Aang, Destined Savior|PTLA|203s|foil"},
		{matcher.GameMagic, "Edge of Eternities", "Robot // Lander (#10&6) - Token", "Regular", "magic_singles/teoe/c46f9a07-005c-44b7-8057-b2f00b274dd6_49164e15-252a-46e2-8c5a-66e41e071072_1752946498_1752946482.jpg", ""},
		{matcher.GameMagic, "Final Fantasy", "Hero // Treasure (#4&23) - Foil Token", "Foil", "magic_singles/tfin/a257329e-28b9-4ab6-ae05-f6ce0070cb35_ab0cda01-10b5-4a1b-b2bb-ad8bb296590f_1748704038_1748704105.jpg", "Hero // Treasure|TFIN|4//23|foil"},
		{matcher.GameMagic, "Assassin's Creed", "Abstergo Entertainment - Foil Etched", "Foil", "magic_singles/acr/6e9f47d4-44fc-4278-8cc8-8914e9a9e565_1783910901.jpg", "Abstergo Entertainment|ACR|265|etched"},
		{matcher.GameMagic, "Duskmourn: House of Horrors - Japanese Showcase", "Enduring Tenacity (JA) - Foil Showcase", "Foil", "magic_singles/dsk/e74a0fbc-7150-4c44-983f-ac31e74644fd_7_1783909388.jpg", "skipped"},
		{matcher.GameMagic, "Strixhaven: Mystical Archive", "Counterspell - Foil Etched Extended Art", "Foil", "magic_singles/sta/ffdf9d2a-c163-43df-9a2f-20b8749c86ae-etched_1616723809.jpg", "Counterspell|STA|15|etched"},
		{matcher.GameMagic, "Strixhaven: Mystical Archive - Japanese", "Weather the Storm (JA, #121★) - Foil Etched Extended Art", "Foil", "magic_singles/sta/9f7b9f50-2b6c-4ef5-8b72-0bf7e160909e-etched_1616959917.jpg", "Weather the Storm|STA|121|etched"},
		{matcher.GameMagic, "Secret Lair Promos", "Living End - Foil Extended Art Promo", "Foil", "https://magicstronghold-images.s3.amazonaws.com/inventory/f48ba294-73f6-47e7-a726-c84052d76b7a.webp", "Living End|SLP|30|foil"},
		{matcher.GameMagic, "Foundations", "Sol Ring - Foil Etched Buy-a-Box Promo", "Foil", "magic_singles/pfdn/120e2b4b-afc7-4bf0-a09f-568e08f6bd8f_1783908554.jpg", "Sol Ring|PFDN|1|foil"},
		{matcher.GameMagic, "Secret Lair", "Blanka, Ferocious Friend", "Regular", "magic_singles/sld/26fecfd4-40c1-4ed3-bf58-22c7b98699a9_1783924007.jpg", "The Howling Abomination|SLD|431|nonfoil"},
		{matcher.GameMagic, "Secret Lair", "Doric, Nature's Warden // Doric, Owlbear Avenger - Foil", "Foil", "magic_singles/sld/fb348aec-ab4e-4940-9235-43f2ef581195_1783917474_1783917474.jpg", "Casal, Lurkwood Pathfinder // Casal, Pathbreaker Owlbear|SLD|1241|foil"},
		{matcher.GameMagic, "Secret Lair", "Command Tower (#7064) - Rainbow Foil Extended Art", "Foil", "https://magicstronghold-images.s3.amazonaws.com/inventory/3323b17a-eb81-435c-84dc-9f46d902ce32.webp", "Command Tower|SLD|7064★|foil"},

		{matcher.GamePokemon, "Black and White Promos", "Arcanine (Prerelease, #12/99) - Holofoil", "Holofoil", "pokemon_singles/4790/230421.jpg", "Arcanine|PR-1407|12|holofoil"},
		{matcher.GamePokemon, "OS - Gym Challenge", "Blaine's Quiz #3 (#112/132) - 1st Edition", "Regular", "", "Blaine's Quiz #3|G2|112|1stedition"},
		// The picture is of another number
		{matcher.GamePokemon, "Black and White Promos", "Arcanine (#13/99) - Holofoil", "Holofoil", "pokemon_singles/4790/230421.jpg", ""},
		{matcher.GamePokemon, "ME - Ascended Heroes", "Vikavolt (Quick Ball, #066/217) - Reverse Holofoil", "Reverse Holofoil", "", "Vikavolt|ASC|066|reverseholofoil"},
		{matcher.GamePokemon, "XY - Promos", "Charizard EX (JP Pokemon Card Game Art Collection, #276/XY-P) - Holofoil", "Holofoil", "pokemon_singles/4742/237531.jpg", "skipped"},
		{matcher.GamePokemon, "SV - 151", "Venusaur ex (#198/165) - Holofoil - SV 151 - PSA 9", "Holofoil", "", "skipped"},

		{matcher.GameFleshAndBlood, "Everfest", "Genis Wotchuneed - 1st Edition", "Regular", "flesh_and_blood_singles/11546/261435.jpg", "Genis Wotchuneed|EVR|EVR085|1steditionnormal"},
		{matcher.GameFleshAndBlood, "Tales of Aria", "Break Ground (Blue) - Unlimited Edition Rainbow Foil", "Rainbow Foil", "flesh_and_blood_singles/11458/248506.jpg", "Break Ground (Blue)|ELE|ELE133|unlimitededitionrainbowfoil"},
		{matcher.GameFleshAndBlood, "Bright Lights", "Evo Charging Rods", "Regular", "", "Evo Charging Rods|EVO|EVO049|nonfoil"},

		{matcher.GameLorcana, "01 - The First Chapter", "Aladdin - Heroic Outlaw (Enchanted) - Holofoil", "Holofoil", "lorcana_singles/13239/510157.jpg", "Aladdin - Heroic Outlaw|1|211|holofoil"},
		{matcher.GameLorcana, "Disney Lorcana Promo Cards", "Cinderella - Stouthearted", "Regular", "", "Cinderella - Stouthearted|DLPC|3|nonfoil"},
		{matcher.GameLorcana, "08 - Reign of Jafar", "Alice - Courageous Keyholder", "Regular", "https://magicstronghold-images.s3.amazonaws.com/inventory/3d11ae5e-39da-458b-8930-9a83025535b3.webp", "Alice - Courageous Keyholder|8|127|nonfoil"},

		{matcher.GameOnePiece, "EB01 - Memorial Collection", "Tony Tony.Chopper (Alternate Art) (Manga) - Foil", "Foil", "one_piece_card_game_singles/13305/544532.jpg", "Tony Tony.Chopper|EB01|EB01-006|foil"},
		{matcher.GameRiftbound, "Radiance", "Aphelios, Exalted (Heartsteel Signature) - Foil", "Foil", "", "Aphelios|RAD|179*|foil"},
		{matcher.GameRiftbound, "Radiance", "Evelynn, Agony's Embrace (Signature) - Foil", "Foil", "", "Agony's Embrace|RAD|175*|foil"},
		{matcher.GameRiftbound, "Play Promos", "Ahri, Nine-Tailed Fox - Foil", "Foil", "", "Ahri, Nine-Tailed Fox|OPP|255|foil"},
		{matcher.GameRiftbound, "Vendetta", "Body Rune (R04b) - Foil", "Foil", "", "Body Rune|VEN|R4b|foil"},
		// Another card under this one's picture
		{matcher.GameRiftbound, "Unleashed", "A Card of Another Name - Foil", "Foil", "riftbound_singles/14654/685026.jpg", ""},
	} {
		t.Run(string(tc.game)+"/"+tc.name, func(t *testing.T) {
			b := gametest.Backend(t, tc.game)
			p := &product{Name: tc.name, Category: tc.category, Image: tc.img}
			p.Fields.Finish = tc.finish
			cardID, err := match(b, readListing(p))
			got := ""
			if errors.Is(err, matcher.ErrUnsupported) {
				got = "skipped"
			}
			if err == nil {
				co, _ := b.GetUUID(cardID)
				got = co.String()
			}
			if got != tc.wants {
				t.Errorf("got %q, want %q (%v)", got, tc.wants, err)
			}
		})
	}
}
