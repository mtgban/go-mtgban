package bigcommerce

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"

	_ "github.com/mtgban/go-mtgban/matcher/games"
)

// listed is a real listing of a shop. An empty want is one left out.
type listed struct {
	name, sku string
	fields    map[string]string
	want      string
}

func (tc listed) product(t *testing.T) product {
	type node map[string]any
	var fields []node
	for name, value := range tc.fields {
		fields = append(fields, node{"node": node{"name": name, "value": value}})
	}
	data, err := json.Marshal(node{"name": tc.name, "sku": tc.sku, "customFields": node{"edges": fields}})
	if err != nil {
		t.Fatal(err)
	}
	var p product
	err = json.Unmarshal(data, &p)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func testListings(t *testing.T, game matcher.Game, cases []listed) {
	b := gametest.Backend(t, game)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ""
			l, err := readListing(game, tc.product(t))
			if err == nil {
				got, err = match(b, l)
			}
			if err == nil {
				co, err := b.GetUUID(got)
				if err != nil {
					t.Fatal(err)
				}
				got = fmt.Sprintf("%s|%s|%s|%s", co.Name, co.SetCode, co.Number, co.Finish)
			}
			if got != tc.want {
				t.Errorf("got %q (%v), want %q", got, err, tc.want)
			}
		})
	}
}

func TestMagic(t *testing.T) {
	kind := func(kind string) map[string]string { return map[string]string{"Single Cards": kind} }
	testListings(t, matcher.GameMagic, []listed{
		// A foil has 500 added to its number, and letters for the hundreds
		{"Island (#235) (Extended Art) (foil) | Zendikar", "ME-ZEN-735C", nil, "Island|ZEN|235|foil"},
		{"Minthara, Merciless Soul (Etched foil) | Commander Legends: Battle for Baldur's Gate", "ME-CLB-F43U", nil, "Minthara, Merciless Soul|CLB|543|etched"},
		{"Lumbering Falls (Poster Stellar Sights Galaxy Foil) | Edge of Eternities Stellar Sights", "ME-EOS-B59R", nil, "Lumbering Falls|EOS|159|foil"},
		// "Non-Foil" is not a foil, however it is spelled
		{"Reflecting Pool (Borderless Stellar Sights) | Edge of Eternities Stellar Sights", "ME-EOS-036M", kind("Variants - Non-Foil (English)"), "Reflecting Pool|EOS|36|nonfoil"},
		// The misprint is of the same number
		{"Game of Chaos | 5th Edition", "ME-5ED-233R", nil, "Game of Chaos|5ED|232|nonfoil"},
		// The number of an old set is the shop's own
		{"Inheritance | Alliances", "ME-ALL-006U", nil, "Inheritance|ALL|4|nonfoil"},
		{"Veteran's Voice (Window) | Alliances", "ME-ALL-124C", nil, "Veteran's Voice|ALL|84a|nonfoil"},
		{"Swamp (#238a) (Regular Art) | Zendikar", "ME-ZEN-338C", nil, "Swamp|ZEN|238a|nonfoil"},
		{"Brink of Madness (The List Reprint) | Urza's Legacy", "MX-ULG-050R", nil, "Brink of Madness|PLST|ULG-50|nonfoil"},
		{"Ravnica Remastered - Elf Knight Token | Ravnica Remastered", "ME-RVR-T015", kind("Tokens"), "Elf Knight|TRVR|15|nonfoil"},
		// The foil of a token has a letter for its tens, and its number is the
		// card's own
		{"Aetherdrift Commander - Angel of Sanctions Token (Foil) | Aetherdrift Commander", "ME-DRC-TA1", kind("Tokens (Foil)"), "Angel of Sanctions Token|TDRC|1|foil"},
		{"Star Trek - Treasure (#39) Token (Surge Foil) | Star Trek", "ME-TRK-TA39", kind("Tokens (Foil)"), "Treasure|TTRK|39|foil"},
		{"Disa the Restless (Etched Foil Display Commander) | Modern Horizons 3 Commander", "ME-M3C-144M", nil, "Disa the Restless|M3C|144|etched"},
		{"Teetering Peaks (FNM foil) | Promotional Cards", "ME-011-TEE", nil, "Teetering Peaks|F11|9|foil"},
		{"Revenant (Stronghold Prerelease) | Promotional Cards", "ME-STH-001P", nil, "Revenant|PSTH|68|nonfoil"},
		// The foil of the set has the same number
		{"Acererak the Archlich (Ampersand promo foil) | Adventures in the Forgotten Realms", "ME-AFR-587AM", nil, "Acererak the Archlich|PAFR|87a|foil"},
		// The cards of Mystery Booster are filed in The List
		{"Abzan Guide | Mystery Booster", "ME-MB1-F60C", nil, "Abzan Guide|PLST|KTK-162|nonfoil"},
		// A token's name has its set or its number in it, and seldom the word
		{"Zendikar Rising Drake Token | Zendikar Rising", "ME-ZNR-405T", kind("Tokens"), "Drake|TZNR|5|nonfoil"},
		{"Zombie Army Token #9 | War of the Spark", "ME-WAR-409T", kind("Tokens"), "Zombie Army|TWAR|9|nonfoil"},
		{"Zombie Token (#7) | Innistrad", "ME-ISD-407T", kind("Tokens"), "Zombie|TISD|7|nonfoil"},
		{"Zendikar Rising Double-Faced Token #7 | Zendikar Rising", "ME-ZNR-419T", kind("Tokens"), ""},
		{"Walker Token (#149) (Secret Lair - The Walking Dead) (Secret Lair - The Walking Dead) | Secret Lair Drops", "ME-SLD-A0149T", kind("Tokens (Foil)"), "Walker|SLD|149|foil"},
		{"Magic 2014 Garruk Emblem | Magic 2014 Core Set", "ME-M14-413T", kind("Tokens"), "Garruk, Caller of Beasts Emblem|TM14|13|nonfoil"},
		{"Modern Horizons Elemental (#8) // Elephant Token | Modern Horizons", "ME-MH1-439T", kind("Tokens"), "Elemental // Elephant|TMH1|8//12|nonfoil"},
		{"The Brothers' War - Soldier #9 / Powerstone Token (foil) | The Brothers' War", "ME-BRO-TA08", kind("Tokens (Foil)"), "Powerstone // Soldier|TBRO|7//9|foil"},
		// Two tokens have the name
		{"Warrior // Food Token | Universes Beyond: Doctor Who", "ME-WHO-T017", kind("Tokens"), ""},
		{"Island (#27) Azorius Guild Kit - Island | Ravnica Allegiance Guild Kits", "ME-GK2-027C", nil, "Island|GK2|27|nonfoil"},
		// The letter of an attraction or a neon ink is part of the number
		{"Centrifuge (3/6) | Unfinity", "ME-UNF-203RA", nil, "Centrifuge|UNF|203a|nonfoil"},
		{"Cavern of Souls (Blue Neon Ink) | Lost Caverns of Ixalan", "ME-LCI-410CM", nil, "Cavern of Souls|LCI|410c|foil"},
		// Oversized cards are filed in sets of their own, or in the deck's
		{"Plane - The Dark Barony | Planechase", "ME-HOP-832P", nil, "The Dark Barony|OHOP|6|nonfoil"},
		{"Plane - Esper | March of the Machine Commander", "ME-MOC-049P", nil, "Esper|MOC|49|nonfoil"},
		{"Numot, the Devastator (Oversized Foil) | Commander", "ME-CMD-915O", nil, "Numot, the Devastator|OCMD|215|foil"},
		// The set has the card once, whatever its number says
		{"Horned Turtle | Portal", "ME-POR-058C", nil, "Horned Turtle|POR|57|nonfoil"},
		{"Goblin Warchief (FNM foil) | Promotional Cards", "ME-016-GOB", nil, "Goblin Warchief|F16|5|foil"},
		// Mystery Booster cannot have a later set's card
		{"Colossal Dreadmaw | Mystery Booster", "ME-MB1-D05C", nil, "Colossal Dreadmaw|PLST|XLN-180|nonfoil"},
		{"Plains (#290) (foil) - Condition: Mint / Near Mint | Ravnica: City of Guilds", "ME-RAV-790C", nil, "Plains|RAV|290|foil"},
		{"Strip Mine (Even Terraces) | Antiquities", "ME-ATQ-086R", nil, "Strip Mine|ATQ|82b|nonfoil"},
		// Not a card
		{"Blink (Front Summary Card) | Jumpstart 2022", "ME-J22-T01", nil, ""},
		{"Reality Fracture Play Booster Box | Reality Fracture", "WTCD59200001B", nil, ""},
	})
}

func TestPokemonStamped(t *testing.T) {
	b := &matcher.Backend{Sets: map[string]*matcher.Set{"SV1": {Name: "Scarlet & Violet"}}}
	for _, tc := range []struct {
		words, marks string
		want         bool
	}{
		{"Cosmo Holo", "cosmosholo", true},
		{"Holo", "cosmosholo", false},
		{"Holo", "crackediceholo", false},
		{"Collector's Chest", "stamped", false},
		{"McDonald's Promo", "staff", false},
		{"Pikachu Stamp", "stamped", true},
		{"League Promo STAFF", "pokemonleague staff", true},
		{"League Promo", "pokemonleague staff", false},
		{"Reverse Holo Master Ball", "masterballpattern", true},
		{"Reverse Holo Poké Ball", "pokeballpattern", true},
		{"Reverse Holo Poké Ball", "masterballpattern", false},
		{"Eevee Symbol", "energysymbolpattern", false},
		{"A Card", "metalcard", false},
	} {
		co := &matcher.CardObject{Card: matcher.Card{Name: "Pikachu", SetCode: "SV1", PromoTypes: strings.Fields(tc.marks)}}
		if (listing{words: []string{tc.words}}).stamped(b, co) != tc.want {
			t.Errorf("%q on %q: want %v", tc.words, tc.marks, tc.want)
		}
	}
}

func TestTokenNumbers(t *testing.T) {
	for sku, want := range map[string][]string{
		"ME-ZEN-408T": {"8", "408"},
		"ME-ZEN-903T": {"3", "103", "403", "503", "903"},
		"ME-HOU-001T": {"1"},
		"ME-HOU-399T": {"399"},
	} {
		l, err := readMagic(product{Name: "Elemental Token | Zendikar", SKU: sku})
		if err != nil || !slices.Equal(l.numbers, want) {
			t.Errorf("%s: got %q, %v", sku, l.numbers, err)
		}
	}
}

func TestPokemon(t *testing.T) {
	set := func(name string) map[string]string { return map[string]string{"Pokémon Set": name} }
	testListings(t, matcher.GamePokemon, []listed{
		{"XY Base Set 22/146 Pansear", "PE-XY01-022", set("XY (Base Set)"), "Pansear|XY|22|nonfoil"},
		{"SM Ultra Prism 1/156 Exeggcute (Reverse  Holo)", "PE-SM05-501", set("SM Ultra Prism"), "Exeggcute|SM05|1|reverseholofoil"},
		{"XY Base Set 26/146 Delphox (Holo)", "PE-XY01-026", set("XY (Base Set)"), "Delphox|XY|26|holofoil"},
		{"XY Base Set 26/146 Delphox (Non-Holo)", "PE-XY01-026NH", set("XY (Base Set)"), "Delphox|PR-1840|026|nonfoil"},
		{"SM Burning Shadows 112a/147 Acerola (League Promo 2nd Place)", "PE-SM03-112LP-2", set("League Promo"), "Acerola|PR-1539|112a|reverseholofoil"},
		{"XY Steam Siege 43/114 Nidoran (Male)", "PE-XY11-043", set("XY Steam Siege"), "Nidoran M|STS|43|nonfoil"},
		{"30th Celebration 023/128 Pikachu 01/30 (Holo)", "PE-30C1-023", set("30th Celebration"), "Pikachu|30C|023|holofoil"},
		{"Scarlet & Violet Promo SVP001 Sprigatito", "PE-SVPR-001", set("Scarlet & Violet Promo"), "Sprigatito|SVP|001|holofoil"},
		// The one print of its number, which the shop does not call cosmos
		{"Scarlet & Violet Promo SVP026 Varoom", "PE-SVPR-026", set("Scarlet & Violet Promo"), "Varoom|SVP|026|holofoil"},
		{"SM Crimson Invasion SV73/SV94 Kartana GX (Hidden Fates Shiny Vault Full Art)", "PE-SM04-SV73", set("SM Crimson Invasion"), "Kartana GX|HIF-SV|SV73|holofoil"},
		// The nearest set by name is the first one, of 1999
		{"Black & White 106/114 Fire Energy", "PE-BW01-106", set("Black & White (Base Set)"), "Fire Energy|BLW|106|nonfoil"},
		{"Sun and Moon (Base Set) 135/149 Ultra Ball (League Promo - Europe)", "PE-SM01-135EU", set("League Promo"), "Ultra Ball|PR-1539|135|reverseholofoil"},
		{"Sun and Moon (Base Set) 135/149 Ultra Ball (League Promo - Oceania STAFF)", "PE-SM01-135OC-S", set("League Promo"), ""},
		// A prize pack is not a league's promo, whatever the shop calls it
		{"SV Obsidian Flames 125/197 Charizard ex (Prize Pack League Promo)", "PE-OBF1-125PPLP", set("SV Obsidian Flames"), "Charizard ex|G22880|125|holofoil"},
		{"Scarlet & Violet (Base Set) 181/198 Nest Ball (Prize Pack League Promo Non-Holo)", "PE-SV01-181PPNH", set("Scarlet & Violet (Base Set)"), "Nest Ball|G22880|181|nonfoil"},
		{"Scarlet & Violet (Base Set) 181/198 Nest Ball (Prize Pack League Promo Cosmo Holo)", "PE-SV01-181PPCH", set("Scarlet & Violet (Base Set)"), "Nest Ball|G22880|181|holofoil"},
		// The shop files the energies of Mega Evolution in the series before
		{"Mega Evolution MEE 16 Basic Metal Energy (Holo)", "PE-MEE1-EN16", set("Scarlet & Violet Basic Energy"), "Basic Metal Energy|MEE|016|holofoil"},
		{"Mega Evolution MEE 08 Basic Metal Energy (Non-Holo)", "PE-MEE1-EN08NH", set("Scarlet & Violet Basic Energy"), "Basic Metal Energy|MEE|8|nonfoil"},
		{"SM Forbidden Light 108/131 Judge (League Promo Professor Program)", "PE-SM06-108LP", set("SM Forbidden Light"), "Judge|PPP|108|reverseholofoil"},
		{"XY Flashfire 37/106 Heliolisk (Shatter Holo)", "PE-XY02-037SH", set("XY Flashfire"), "Heliolisk|PR-1840|037|holofoil"},
		{"SM Crimson Invasion 075/111 Jangmo-o (Toys R Us Logo)", "PE-SM04-075TRU", set("SM Crimson Invasion"), "Jangmo-o|MCAP|075|holofoil"},
		// Prints of their own the datastore does not have
		{"Sun and Moon (Base Set) 119/149 Great Ball (Mewtwo Symbol)", "PE-SM01-119M", set("Sun & Moon (Base Set)"), ""},
	})
}

func TestYuGiOh(t *testing.T) {
	rarity := func(rarity string) map[string]string { return map[string]string{"Rarity": rarity} }
	testListings(t, matcher.GameYuGiOh, []listed{
		{"RA01-EN001 Lava Golem (Ultimate Rare)", "YE-RA01-ENB01", rarity("Ultimate Rare"), "Lava Golem|RA01|RA01-EN001|1stedition"},
		{"JUSH-EN016 Cupsy☆Yummy (Collector's Rare)", "YE-JUSH-EN016B", rarity("Collector's Rare"), "CupsyYummy|JUSH|JUSH-EN016|1stedition"},
		{"Eria the Water Charmer (Secret Rare)", "YE-CH02-EN001B", rarity("Secret Rare"), "Eria the Water Charmer|CH02|CH02-EN001|1stedition"},
		// The title has the rarity right, and the field does not
		{"CORI-EN022 Phara the Primordial Goddess (Extended Art) (Starlight Rare)", "YE-CORI-EN022C", rarity("Ultra Rare"), "Phara the Primordial Goddess|CORI|CORI-EN022|1stedition"},
		{"HAC1-EN008 Lava Golem", "YE-HAC1-EN008", map[string]string{"Rarity": "Duel Terminal Ultra Parallel Rare", "Yugioh Set": "Hidden Arsenal: Chapter 1"}, "Lava Golem|HAC1|HAC1-EN008|1stedition"},
		// The datastore has neither the silver nor the gold print
		{"BLC1-EN012 Judgment Dragon (Silver Ultra Rare)", "YE-BLC1-EN012B", rarity("Ultra Rare"), ""},
		{"MAMO-EN008 Starjunk Synchron (Extended Art) (Ultra Rare)", "YE-MAMO-ENA08B", rarity("Ultra Rare"), ""},
	})
}

// TestYuGiOhPrintRuns leaves out a card of several print runs, which the shop
// does not tell apart.
func TestYuGiOhPrintRuns(t *testing.T) {
	b := gametest.Backend(t, matcher.GameYuGiOh)
	tc := listed{name: "ABPF-EN002 Bicular", sku: "YE-ABPF-EN002", fields: map[string]string{"Rarity": "Common"}}
	l, err := readListing(b.Game, tc.product(t))
	if err != nil {
		t.Fatal(err)
	}
	_, err = match(b, l)
	if !errors.Is(err, matcher.ErrUnsupported) {
		t.Errorf("got %v, want %v", err, matcher.ErrUnsupported)
	}
}

func TestYuGiOhColors(t *testing.T) {
	b := gametest.Backend(t, matcher.GameYuGiOh)
	for title, want := range map[string]string{
		"LDS3-EN004 Gernia (Gold)": "",
		"LDS3-EN004 Gernia (Blue)": "Blue",
	} {
		tc := listed{name: title, sku: "YE-LDS3-EN004", fields: map[string]string{"Rarity": "Ultra Rare"}}
		l, err := readListing(b.Game, tc.product(t))
		if err != nil {
			t.Fatal(err)
		}
		cardID, err := match(b, l)
		if err != nil {
			t.Fatalf("%s: %v", title, err)
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		if co.Variant != want {
			t.Errorf("%s: got %q, want %q", title, co.Variant, want)
		}
	}
}

func TestLorcana(t *testing.T) {
	testListings(t, matcher.GameLorcana, []listed{
		{"Beast - Thick-Skinned (Foil) | Ursula's Return", "LE-USR-B76C", nil, "Beast - Thick-Skinned|4|176|coldfoil"},
		{"Airfoil (Foil) | Into the Inklands", "LE-ITI-A97C", nil, "Airfoil|3|97|coldfoil"},
		{"Mad Hatter,Sinister Host (Deep Trouble) | Shimmering Skies", "LE-USR-Q10", nil, "Mad Hatter - Sinister Host|Q1|10|nonfoil"},
		{"Revive | Shimmering Skies | Shimmering Skies", "LE-SHI-027R", nil, "Revive|5|27|nonfoil"},
		{"Disney Lorcana: Fabled Card Sleeves - Goof Troop", "RVN98625", nil, ""},
	})
}

func TestCondition(t *testing.T) {
	for _, grade := range []string{"Mint / Near Mint", "Mint/Near Mint"} {
		cond, err := condition(grade)
		if err != nil || cond != mtgban.NM {
			t.Errorf("%q: got %q, %v", grade, cond, err)
		}
	}
	_, err := condition("Graded")
	if !errors.Is(err, mtgban.ErrInvalidCondition) {
		t.Errorf("got %v, want %v", err, mtgban.ErrInvalidCondition)
	}
}

func TestOtherLanguages(t *testing.T) {
	tc := listed{name: "XY Base Set 22/146 Pansear", sku: "PE-XY01-022", fields: map[string]string{"Language": "German"}}
	_, err := readListing(matcher.GamePokemon, tc.product(t))
	if !errors.Is(err, matcher.ErrUnsupported) {
		t.Errorf("got %v, want %v", err, matcher.ErrUnsupported)
	}
}
