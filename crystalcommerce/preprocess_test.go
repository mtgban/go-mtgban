package crystalcommerce

import (
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"

	_ "github.com/mtgban/go-mtgban/matcher/games"
)

// listed is a real listing of a shop. An empty want is one left out.
type listed struct {
	name, category string
	want           string
}

func testListings(t *testing.T, game matcher.Game, cases []listed) {
	b := gametest.Backend(t, game)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ""
			cardID, err := match(b, readListing(game, product{name: tc.name, category: tc.category}))
			if err == nil {
				co, err := b.GetUUID(cardID)
				if err != nil {
					t.Fatal(err)
				}
				got = co.String()
			}
			if got != tc.want {
				t.Errorf("got %q (%v), want %q", got, err, tc.want)
			}
		})
	}
}

func TestRiftbound(t *testing.T) {
	testListings(t, matcher.GameRiftbound, []listed{
		{"Adaptatron - 056/298 - Uncommon", "Riftbound: Origins", "Adaptatron|OGN|56|nonfoil"},
		// The datastore leaves the champion out of the name
		{"Mel - Soul's Reflection (Overnumbered) - 195/166 - Showcase - Foil", "Riftbound: Vendetta", "Soul's Reflection|VEN|195|foil"},
		{"Zed - Master of Shadows (Signature Overnumbered) - 191*/166 - Showcase - Foil", "Riftbound: Vendetta", "Master of Shadows|VEN|191*|foil"},
		{"Bandle Tree - 278a/298 - Promo - Foil", "Riftbound Promos", "Bandle Tree|RWB|278a|foil"},
	})
}

func TestLorcana(t *testing.T) {
	testListings(t, matcher.GameLorcana, []listed{
		{"Brutus - Fearsome Crocodile - 125/204 - Common", "Reign of Jafar (Set 8)", "Brutus - Fearsome Crocodile|8|125|nonfoil"},
		// Its foil has a number of its own
		{"Brutus - Fearsome Crocodile - 125/204 - Common - Cold Foil", "Reign of Jafar (Set 8)", "Brutus - Fearsome Crocodile|8|125★|coldfoil"},
		{"Circle of Life - 225/204 - Enchanted - Holofoil", "Fabled (Set 9)", "Circle of Life|9|225|holofoil"},
		{"Skippy - Energetic Rabbit - Common", "Into the Inklands (Set 3)", ""},
	})
}

func TestOnePiece(t *testing.T) {
	testListings(t, matcher.GameOnePiece, []listed{
		{"Smoker (Zoro Deck) - OP10-030 - SR", "Learn Together Deck Set", "Smoker|LT01|OP10-030|nonfoil"},
		{"Mr.1(Daz.Bonez) - OP16-054 - R - Foil", "The Time of Battle", "Mr.1 (Daz.Bonez)|OP16|OP16-054|foil"},
		// Each of these numbers has a printing in the card's own set too
		{"Yamato (Dash Pack 2025) - ST13-016 - C - Foil", "One Piece Promos", "Yamato|OP-PR|ST13-016|foil"},
		{"Vinsmoke Yonji - OP06-066 - C - (Wings of the Captain Pre-release Promo)", "One Piece Prerelease Promos", "Vinsmoke Yonji|OP06-PRE|OP06-066|nonfoil"},
	})
}

// TestOnePieceArts keeps two arts of one number apart.
func TestOnePieceArts(t *testing.T) {
	b := gametest.Backend(t, matcher.GameOnePiece)
	var found []string
	for _, name := range []string{"Koala - EB03-042 - SR - Foil", "Koala (SP) - EB03-042 - SR - Foil"} {
		cardID, err := match(b, readListing(b.Game, product{name: name, category: "Extra Booster: One Piece Heroines Edition"}))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		found = append(found, cardID)
	}
	if found[0] == found[1] {
		t.Errorf("both are %s", found[0])
	}
}

func TestYuGiOh(t *testing.T) {
	testListings(t, matcher.GameYuGiOh, []listed{
		{"Gagaga Cowboy - BP03-EN123 - Shatterfoil - 1st Edition", "Battle Pack 3: Monster League", "Gagaga Cowboy|BP03|BP03-EN123|1stedition"},
		// The number names the set, the shop the box it came with
		{"Solar Recharge - ANPR-ENSE1 - Super Rare - Limited Edition", "Ancient Prophecy", "Solar Recharge|ANPR-ENSE|ANPR-ENSE1|limited"},
		// Not the anniversary reprint of the same number
		{"Hane-Hane - LOB-EN110 - Rare - Unlimited Edition", "Legend of Blue Eyes White Dragon", "Hane-Hane|LOB-EN|LOB-EN110|unlimited"},
		// The matcher finds the later run too
		{"Dark Magician - YGLD-ENB02 - Ultra Rare - Unlimited Edition", "Yugi's Legendary Decks", "Dark Magician|YGLD|YGLD-ENB02|unlimited"},
		// A promo of one run, and a card of two that are not the one said
		{"Blue-Eyes White Dragon - JMP-001 - Ultra Rare - Limited Edition", "Shonen Jump Magazine Promos", "Blue-Eyes White Dragon|JMP|JMP-001|unlimited"},
		{"7 Colored Fish - MRD-098 - Common - Limited Edition", "Metal Raiders", ""},
		// Sold in the other run alone, and numbered for another region
		{"Goblin Fan - TFK-003 - Secret Rare - Unlimited Edition", "Video Game Promos", ""},
		{"Relinquished - SRL-EN029 - Ultra Rare - Unlimited Edition", "Spell Ruler", ""},
		// Sold in two arts the listing does not tell
		{"Crush Card Virus - LCKC-EN046 - Ultra Rare - 1st Edition", "Legendary Collection: Kaiba", ""},
	})
}

func TestPokemon(t *testing.T) {
	testListings(t, matcher.GamePokemon, []listed{
		{"Clefairy Doll - 70/102 - Rare - Unlimited Edition", "Base Set", "Clefairy Doll|BS|070|nonfoil"},
		{"Electabuzz - 20/102 - Rare - Shadowless Edition", "Base Set", "Electabuzz|BSS|020|unlimited"},
		{"Blastoise - 2/102 - Holo Rare - Shadowless Edition", "Base Set", "Blastoise|BSS|002|unlimitedholofoil"},
		{"Raichu - 14/102 - Holo Rare - 1st Edition", "Base Set", "Raichu|BSS|014|1steditionholofoil"},
		{"Azumarill - 2/111 - Holo Rare - Unlimited Edition", "Neo Genesis", "Azumarill|N1|002|unlimitedholofoil"},
		{"Darkrai - 87/147 - Reverse Holo Rare", "Burning Shadows", "Darkrai|SM03|87|reverseholofoil"},
		{"Dreepy (Poke Ball Pattern) - 071/131 - Common - Reverse Holo", "Prismatic Evolutions", "Dreepy|PRE|071|holofoil"},
		{"Mega-Manectric-EX - 24/119 - Rare Holo EX", "Phantom Forces", "M Manectric EX|PHF|24|holofoil"},
		{"Litten - SM02 (Cereal Box Promo) - SM Black Star Promo", "SM Promos", "Litten|MCAP|SM02|holofoil"},
		{"Rockruff - SM06 - General Mills Promo", "SM Promos", "Rockruff|MCAP|SM06|holofoil"},
		{"Zekrom - 46/70 - Holo Rare -Reverse Holo", "Dragon Majesty", "Zekrom|DRM|46|reverseholofoil"},
		// Filed under the set they came with
		{"Altaria - GG19/GG70 - Ultra Rare", "Crown Zenith", "Altaria|CRZ-GG|GG19|holofoil"},
		{"Basic Psychic Energy - 013", "Stellar Crown", "Basic Psychic Energy|SVE|013|nonfoil"},
		{"Basic Fire Energy - SVE002 - Common - Reverse Holo", "Shrouded Fable", "Basic Fire Energy|SFA|2|reverseholofoil"},
		{"Accelgor - 12/101 - Cracked Ice Holo Fast Daze Theme Deck Exclusive", "Deck Exclusives", "Accelgor|PR-1840|012|holofoil"},
		{"Crabominable - 149/142 (Holiday Calendar)", "Pokemon Promos", "Crabominable|MCAP|149|holofoil"},
		// Promos the datastore has only as the cards they reprint
		{"Abra - 43/102 - Common - 1st Edition", "Pokemon Promos", ""},
		{"Absol - 097/189 - Holo Rare", "Pokemon Promos", ""},
		// A promo of a pattern unsaid, not the card it reprints
		{"Groudon - 81/168 - Holo Rare - Legendary Pokemon", "Miscellaneous Promos", ""},
		// The kit's name has both of its decks
		{"Tierno - 20/30 - XY Trainer Kit: Pikachu Libre & Suicune (Suicune)", "XY Trainer Kit: Pikachu Libre & Suicune", ""},
		// Prints the datastore does not tell from the usual one
		{"Gastly - 50/102 - Common - Uk 4th Print 1999-2000", "Base Set", ""},
		{"Jangmo-o - SM40 (Sequin Holo Promo) - SM Black Star Promo", "SM Promos", ""},
		// The datastore holds this one only with a stamp the listing lacks
		{"Clavell - 177/193 - Common - Holo", "Prize Pack Series Cards", ""},
	})
}

// TestFirstEditionHolo keeps a first edition holo from the plain card.
func TestFirstEditionHolo(t *testing.T) {
	b := gametest.Backend(t, matcher.GamePokemon)
	cardID, err := match(b, readListing(b.Game, product{name: "Abra - 43/102 - Common - 1st Edition", category: "Base Set"}))
	if err != nil {
		t.Fatal(err)
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		t.Fatal(err)
	}
	holo := readListing(b.Game, product{name: "Abra - 43/102 - Holo Rare - 1st Edition", category: "Base Set"})
	if holo.agrees(b, co) {
		t.Errorf("a holo agrees with %s", co)
	}
}

func TestReadVariant(t *testing.T) {
	for _, tc := range []struct {
		description string
		cond        mtgban.Condition
		english     bool
	}{
		{"NM-Mint", mtgban.NM, true},
		{"Lightly Played, English", mtgban.SP, true},
		{"Moderately Played, Japanese", mtgban.MP, false},
		{"Heavily Played, English", mtgban.HP, true},
		{"Damaged, English", mtgban.PO, true},
	} {
		cond, english, err := readVariant(tc.description)
		if err != nil || cond != tc.cond || english != tc.english {
			t.Errorf("%s: got %s, %v, %v", tc.description, cond, english, err)
		}
	}
}
