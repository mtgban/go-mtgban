package crystalcommerce

import (
	"errors"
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
		{"Pakaa Cub - 135/298 - Promo - Foil", "Riftbound Origins", "Pakaa Cub|OPP|135|foil"},
		{"Tryndamere - Barbarian - 034/298 - Promo - Foil", "Riftbound Singles: Promotional Cards", "Tryndamere, Barbarian|OPP|34|foil"},
		{"Kai'Sa - Daughter of the Void - 247/298 - Promo - Foil", "Riftbound Singles: Promotional Cards", "Kai'Sa, Daughter of the Void|OPP|247|foil"},
		{"Calm Rune - R02b - Promo - Foil", "Riftbound: Unleashed", "Calm Rune|UNL|R2b|foil"},
		{"Bandle Tree - 278a/298 - Promo - Foil", "Riftbound Promos", "Bandle Tree|RWB|278a|foil"},
		// Names the shops spell in ways of their own, found by their number
		{"Seraphine Starry Eyed Songstress (Overnumbered) - 174/167 - Showcase - Foil", "Riftbound: Radiance", "Starry-Eyed Songstress|RAD|174|foil"},
		{"Bushwack - 004/221 - Common - Foil", "SFD Spiritforged", "Bushwhack|SFD|4|foil"},
		{"Lux Lady of Luminosity Starter - 021/024 - Rare", "Origins", "Lady of Luminosity|OGS|21|nonfoil"},
		{"Ambessa, The Wolf (T1 Worlds Champion Signature Edition Bundle) - T1S 001/005 - Showcase - Foil", "Riftbound Singles: T1 2025 Worlds Champion Bundles", "Ambessa, The Wolf|T12025|T1S001|foil"},
		// A champion's title with nothing before it
		{"Ahri Confident - SP1/005 - Showcase - Foil", "Riftbound: Radiance", "Ahri|RAD|SP1|foil"},
		{"Evelynn Agonys Embrace (Overnumbered) - 175/167 - Showcase - Foil", "Riftbound: Radiance", "Agony's Embrace|RAD|175|foil"},
		{"Akali - Rogue Assassin - 004*/005 - Showcase - Foil", "Riftbound x K/DA: Couture Collection", "Akali, Rogue Assassin|RXK-DA|DA-4*|foil"},
		{"Annie Fiery - 001/024 - Epic", "Riftbound Origins", "Annie|OGS|1|nonfoil"},
		{"Annie - Fiery - 001/024 - Promo - Foil", "OGS Origins: Proving Grounds Promos", "Annie, Fiery|OPP|1|foil"},
	})
}

func TestLorcana(t *testing.T) {
	testListings(t, matcher.GameLorcana, []listed{
		{"Brutus - Fearsome Crocodile - 125/204 - Common", "Reign of Jafar (Set 8)", "Brutus - Fearsome Crocodile|8|125|nonfoil"},
		// Its foil has a number of its own
		{"Brutus - Fearsome Crocodile - 125/204 - Common - Cold Foil", "Reign of Jafar (Set 8)", "Brutus - Fearsome Crocodile|8|125★|coldfoil"},
		{"Circle of Life - 225/204 - Enchanted - Holofoil", "Fabled (Set 9)", "Circle of Life|9|225|holofoil"},
		// No number, in a set with one card of the name and rarity
		{"Skippy - Energetic Rabbit - Common", "Into the Inklands (Set 3)", "Skippy - Energetic Rabbit|3|87|nonfoil"},
		{"Ursula - Sea Witch Queen (Store Championship) - Holofoil", "Disney Lorcana Promos", "Ursula - Sea Witch Queen|DLPC|38|holofoil"},
		{"Donald Duck - Flustered Sorcerer -- 209/204 - Enchanted - Holofoil", "Disney Lorcana: Archazia's Island", "Donald Duck - Flustered Sorcerer|7|209|holofoil"},
		{"Dalmatian Puppy - Tail Wagger - a - 4a/204 - Common", "DLC03 Into the Inklands", "Dalmatian Puppy - Tail Wagger|3|4a|nonfoil"},
		// The rarity is ahead of the number
		{"Anna - True-Hearted - Enchanted - 217/204 - Holo Foil", "Disney Lorcana: Ursula's Return", "Anna - True-Hearted|4|217|holofoil"},
		{"Beast - Relentless - Enchanted - Holofoil (Alternate Art) - 210/204", "Disney Lorcana: Rise of the Floodborn", "Beast - Relentless|2|210|holofoil"},
		// The rest of the name is behind the number, which Ice Maker has too
		{"Elsa - 6/P3 - The Fifth Spirit", "Disney Lorcana Promo Cards", "Elsa - The Fifth Spirit|DLPC|6|holofoil"},
	})
}

func TestPalworld(t *testing.T) {
	testListings(t, matcher.GamePalworld, []listed{
		{"Rayhound - Soaring Flash - EBP02-005 - Foil", "Legends Awaken", "Rayhound - Soaring Flash|BP02|EBP02-005|foil"},
		{"Rayhound - Soaring Flash - EBP02-005SR - Foil", "Legends Awaken", "Rayhound - Soaring Flash|BP02|EBP02-005SR|foil"},
	})
}

func TestGundamBrackets(t *testing.T) {
	b := gametest.Backend(t, matcher.GameGundam)
	for _, tc := range []struct{ name, category, product string }{
		{"GQuuuuuuX (Omega Psycommu) - GD03-034 - LR+", "GD03: Steel Requiem", "675690"},
		{"Turn X (Top) - GD06-021 - R+ - Holofoil", "GD06 - Stardust Trails", "727914"},
		{"Demi Barding (Link Rare) - GD05-025 - U+ - Holo", "GD05 - Freedom Ascension", "707561"},
		{"Demi Barding - GD05-025 - Uncommon", "GD05 - Freedom Ascension", "705561"},
	} {
		cardID, err := match(b, readListing(b.Game, product{name: tc.name, category: tc.category}))
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		if co.Identifiers["tcgplayerProductId"] != tc.product {
			t.Errorf("%s: got %s %s", tc.name, co, co.Rarity)
		}
	}
}

func TestOnePiece(t *testing.T) {
	testListings(t, matcher.GameOnePiece, []listed{
		{"Smoker (Zoro Deck) - OP10-030 - SR", "Learn Together Deck Set", "Smoker|LT01|OP10-030|nonfoil"},
		{"Mr.1(Daz.Bonez) - OP16-054 - R - Foil", "The Time of Battle", "Mr.1 (Daz.Bonez)|OP16|OP16-054|foil"},
		// Each of these numbers has a printing in the card's own set too
		{"Yamato (Dash Pack 2025) - ST13-016 - C - Foil", "One Piece Promos", "Yamato|OP-PR|ST13-016|foil"},
		{"Gamma Knife - OP05-077 - C (1st Anniversary Tournament Cards)", "One Piece Promo Cards", "Gamma Knife|OP05-ANN|OP05-077|nonfoil"},
		{"Usopp - ST01-002 - C - (Super Pre-Release Stamp)", "One Piece Promo Cards", "Usopp|ST-01-PRE|ST01-002|nonfoil"},
		{"Marineford - OP16-078 - UC", "One Piece Starter And Promo", ""},
		// One shelf for the events of every set, told by the number
		{"Alvida - OP12-042 - C", "One Piece TCG Prerelease Promos", "Alvida|OP12-RE|OP12-042|nonfoil"},
		{"Brook - Deck 01 - ST01-011 - C", "One Piece Singles: Starter Decks", "Brook|ST-01|ST01-011|nonfoil"},
		{"DON!! Card (Luffy) (Gold) - Foil", "PRB01 : Premium Booster", "[PRB01] DON!! Card|foil"},
		{"DON!! Card (Ace) - Foil", "Premium Booster -The Best-", "[PRB01] DON!! Card|foil"},
		// A card, not a language
		{"Russian - EB05-038 - C", "EB05 - Heroine's Edition Vol. 2", "Russian|EB05|EB05-038|nonfoil"},
		{"Vinsmoke Yonji - OP06-066 - C - (Wings of the Captain Pre-release Promo)", "One Piece Prerelease Promos", "Vinsmoke Yonji|OP06-PRE|OP06-066|nonfoil"},
	})
}

// TestGundamParallel keeps a parallel from the plain card of its number.
func TestGundamParallel(t *testing.T) {
	b := gametest.Backend(t, matcher.GameGundam)
	for name, rarity := range map[string]string{
		"Char's Zaku II - ST03-006 - Legend Rare - Holo":       "legendrare",
		"Char's Zaku II (LR+) - ST03-006 - Legend Rare - Holo": "lr+",
		"Dra-C (Sleeves) - ST03-005 - Common":                  "common",
	} {
		cardID, err := match(b, readListing(b.Game, product{name: name, category: "Starter Deck 03: Zeon's Rush"}))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil || co.Rarity != rarity {
			t.Errorf("%s: got %s of rarity %s, want %s", name, co, co.Rarity, rarity)
		}
	}
}

// TestOnePieceArts keeps two arts of one number apart.
func TestOnePieceArts(t *testing.T) {
	b := gametest.Backend(t, matcher.GameOnePiece)
	for _, tc := range []struct{ name, category, product string }{
		{"Koala - EB03-042 - SR - Foil", "Extra Booster: One Piece Heroines Edition", "672791"},
		{"Koala (SP) - EB03-042 - SR - Foil", "Extra Booster: One Piece Heroines Edition", "672825"},
		// The set's own print, where another has one by the name
		{"Roronoa Zoro - OP01-001 - L - Alternate Art - Foil", "OP-01 Romance Dawn", "454513"},
		{"Portgas. D. Ace - OP02-013 - SR - Alternate Art - Foil", "OP-02 Paramount War", "486333"},
		{"Portgas. D. Ace - OP02-013 - SR - Manga Art - Foil", "OP-02 Paramount War", "485862"},
		{"Buggy (Paralle) - OP09-051 - R - Foil", "Emperors in the New World", "596984"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cardID, err := match(b, readListing(b.Game, product{name: tc.name, category: tc.category}))
			if err != nil {
				t.Fatal(err)
			}
			co, err := b.GetUUID(cardID)
			if err != nil {
				t.Fatal(err)
			}
			if co.Identifiers["tcgplayerProductId"] != tc.product {
				t.Errorf("got %s of %s, want %s", co.Identifiers["tcgplayerProductId"], co, tc.product)
			}
		})
	}
}

func TestYuGiOh(t *testing.T) {
	testListings(t, matcher.GameYuGiOh, []listed{
		{"Airknight Parshath - LOD-062 - Ultra Rare - 1ere edition // Legacy of Darkness - LOD", "Legacy of Darkness - LOD", "Airknight Parshath|LOD|LOD-062|1stedition"},
		{"Airknight Parshath - LOD-062 - Ultra Rare - edition Illimitee // Legacy of Darkness - LOD", "Legacy of Darkness - LOD", "Airknight Parshath|LOD|LOD-062|unlimited"},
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
		{"Goblin Fan - TFK-003 - Secret Rare - Unlimited Edition", "Video Game Promos", "Goblin Fan|TFK|TFK-003|limited"},
		{"Relinquished - SRL-EN029 - Ultra Rare - Unlimited Edition", "Spell Ruler", "Relinquished|SRL-EN|SRL-EN029|unlimited"},
		// An English card under its French name
		{"Grande Pretresse de la Prophetie - REDU-EN020 - Secret Rare - 1ere edition // Return of the Duelist - REDU", "Return of the Duelist - REDU", "High Priestess of Prophecy|REDU|REDU-EN020|1stedition"},
		{"Grande Pretresse de la Prophetie - REDU-FR020 - Secret Rare - 1ere edition // Return of the Duelist - REDU", "Return of the Duelist - REDU", ""},
		{"Gatling Dragon - FET-EN035 -- Ultimate Rare - 1st Edition", "Flaming Eternity Singles", "Gatling Dragon|FET|FET-EN035|1stedition"},
		{"Ten Thousand Dragon - BLAR-EN10K - 10000 Secret Rare - 1st Edition", "Battles of Legend: Armageddon", "Ten Thousand Dragon|BLAR|BLAR-EN10K|1stedition"},
		// A misprint the datastore holds, and one it does not
		{"Infinite Impermanence - SDWD-EN031 - Common - Unlimited Edition (Misprint)", "Structure Deck: Blue-Eyes White Destiny", "Infinite Impermanence|SDWD|SDWD-EN031|unlimited"},
		{"Hane-Hane - LOB-EN110 - Rare - Unlimited Edition (Misprint)", "Legend of Blue Eyes White Dragon", ""},
		// Collector's Cache has no dash ahead of some numbers
		{"Goyo Guardian Secret Rare CT05-ENS03", "Collectible Tins", "Goyo Guardian|CT05|CT05-ENS03|limited"},
		{"Gear Gigant X CT10-EN017", "Collectible Tins", "Gear Gigant X|CT10|CT10-EN017|limited"},
		// Sold in two arts the listing does not tell
		{"Crush Card Virus - LCKC-EN046 - Ultra Rare - 1st Edition", "Legendary Collection: Kaiba", ""},
	})
}

func TestFleshAndBlood(t *testing.T) {
	testListings(t, matcher.GameFleshAndBlood, []listed{
		{"Yinti Yanti (Blue) - Rainbow Foil - Unlimited Edition", "Monarch", "Yinti Yanti (Blue)|MON|MON292|unlimitededitionrainbowfoil"},
		{"Emeritus Scolding (Yellow) - 1st Edition", "Everfest", "Emeritus Scolding (Yellow)|EVR|EVR126|1steditionnormal"},
		{"Censor", "Dusk Till Dawn", "Censor|DTD|DTD226|nonfoil"},
		{"Aether Quickening (Red) - OSC011", "Flesh & Blood Promos", "Aether Quickening (Red)|OSC|OSC011|nonfoil"},
		{"Halo of Lumina Light - Rainbow Foil", "Flesh and Blood Promos", "Halo of Lumina Light|GEM-24446|GEM080|rainbowfoil"},
		// Of a promo and of a set, which the shelf tells
		{"Angelic Wrath (Red) - Rainbow Foil", "Flesh & Blood Promos", "Angelic Wrath (Red)|PR|LGS161|rainbowfoil"},
		{"Leave No Witnesses (Marvel) - Cold Foil", "Mastery Pack Assassin", "Leave No Witnesses (Marvel)|MPA|MPA156|coldfoil"},
		{"Cintari Saber (CRU079)- Unlimited Edition", "Crucible of War", "Cintari Saber|CRU|CRU079|unlimitededitionnormal"},
		{"Bittering Thorns (Yellow)", "Round the Table", "Bittering Thorns (Yellow)|TCC|TCC092|nonfoil"},
		// A promo of its name has no number either
		{"Fault Line", "Mastery Pack Guardian", "Fault Line|G24330|MPG032|nonfoil"},
	})
}

// TestYuGiOhPrints keeps apart the prints that share a number, which their
// names do not show.
func TestYuGiOhPrints(t *testing.T) {
	b := gametest.Backend(t, matcher.GameYuGiOh)
	const limited = "2026 World Championship Limited Pack"
	for _, tc := range []struct {
		name, category string
		product        string
	}{
		{"YummySnatchy (Emblazoned Alternate Art) - 26LP-EN005 - Secret Rare - 1st Edition", limited, "713332"},
		{"Ally of Justice Catastor - HAC1-EN090 - Common - 1st Edition (Duel Terminal)", "Hidden Arsenal: Chapter 1", "265607"},
		{"Right Arm of the Forbidden One - RP01-EN019 - Rare - Unlimited Edition (2020 Date Reprint)", "Retro Pack", "564166"},
		// A reprint the datastore names for another year than it came out in
		{"Dark Magician - LDK2-ENY10 - Common - Unlimited Edition (2024 Reprint)", "Legendary Decks II", "543138"},
	} {
		cardID, err := match(b, readListing(b.Game, product{name: tc.name, category: tc.category}))
		got := ""
		if err == nil {
			co, err := b.GetUUID(cardID)
			if err != nil {
				t.Fatal(err)
			}
			got = co.Identifiers["tcgplayerProductId"]
		}
		if got != tc.product {
			t.Errorf("%s: got product %q (%v), want %q", tc.name, got, err, tc.product)
		}
	}
}

func TestPokemon(t *testing.T) {
	testListings(t, matcher.GamePokemon, []listed{
		// Prints of their own the datastore does not hold
		{"Professor Oak - 88/102 - Uncommon - 1999-2000 Wizards Base Set Copyright Edition", "Base Set", ""},
		{"Jolteon - 4/64 - Holo Rare - 1999-2000 Wizards Base Set Copyright Edition", "Jungle", ""},
		{"Charizard - 4/100 - Holo Rare EX Crystal Guardians Sneak Preview", "EX Crystal Guardians", ""},
		{"Holon Transceiver - 98/113 - EX Delta Species Promo", "EX Delta Species", ""},
		{"Blastoise EX - XY30 - EX Trio Promo - Holo", "XY Promo Cards", "Blastoise EX|PR-1451|XY30|holofoil"},
		{"Blaziken - 3/109 - Rare - Theme Deck Exclusive", "EX Ruby and Sapphire", ""},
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
		// Shelves named for the era, the code or the print run
		{"Ilima - 146/149 - Full Art Ultra Rare", "Sun & Moon Base Set", "Ilima|SM01|146|holofoil"},
		{"Helioptile - 143/132 - Illustration Rare", "MEG Mega Evolution Base Set", "Helioptile|MEG|143|holofoil"},
		{"Gust of Wind - 93/102 - Common - Unlimited Edition", "Base Set - Unlimited Edition", "Gust of Wind|BS|093|nonfoil"},
		{"Inkay - SV17/SV94 - Shiny Holo Rare", "Sun & Moon Hidden Fates", "Inkay|HIF-SV|SV17|holofoil"},
		{"Rocket's Admin - 86/109 - Holo Rare", "Celebrations", "Rocket's Admin.|CCC|86|holofoil"},
		{"Aegislash EX (Alt Art) - 65a/119 - Premium Trainer's XY Collection", "Phantom Forces", "Aegislash EX|PR-1938|065a|holofoil"},
		{"Professor Oak (CLV) - 024/034 - Classic Collection - Holo", "TCG Classic Collection", "Professor Oak|CL-23323|024|holofoil"},
		{"Letter of Encuragement - 189/197 - Uncommon", "Obsidian Flames", "Letter of Encouragement|OBF|189|nonfoil"},
		{"Alakazam - MEP 009 - MEP Black Star Promos", "Mega Evolution MEP Black Star Promos", "Alakazam|MEP|009|holofoil"},
		{"Pikachu - 002/015 - Promo - Holo", "McDonald's Promo 2024", "Pikachu|M24|002|holofoil"},
		// A number the shop does not part from the name
		{"Supereffective Glasses 152/189 - Uncommon - Reverse Holo", "Astral Radiance", "Supereffective Glasses|ASR|152|reverseholofoil"},
		{"Sprigatito - 001/015 - McDonald's Promos 2023", "Pokemon Promos", "Sprigatito|M23|001|holofoil"},
		{"Krokorok - 64/114 - Pokemon League Promo", "Miscellaneous Promos", "Krokorok|PR-1539|064|reverseholofoil"},
		// Promos named by their product, their place in a deck or their year
		{"Mew (Delta Species) - 3 - Rare - Cosmos Holo", "POP Series Promos 5", "Mew|POP-1439|003|holofoil"},
		{"Mew - 47 - Pokemon League (June 2002)", "Wizards Black Star Promos", "Mew|PR-1418|47|nonfoil"},
		{"Electropower - 34 - Uncommon - Battle Academy: Pikachu Deck", "Battle Academy Sets", "Electropower|BTA|172|nonfoil"},
		{"Eevee - Jimmy Ballard - WCS 2006", "World Championship", "Eevee|WCD2006|69|nonfoil"},
		{"Basic Fire Energy - 010 - Futuristic Rare - Holo", "ME - 30th Celebration", "Basic Fire Energy|MEE|010|holofoil"},
		{"Litten - SM02 - First Partner Pack Promo", "First Partner Pack (Oversized)", "Litten|FPP|SM02|nonfoil"},
		{"Mimikyu ex - SVP004 - SVP Black Star Promos - Oversized Promo", "SVP Black Star Promos", "Mimikyu ex|PR-1528|004|holofoil"},
		{"Aegislash - 85/146 - Regional Stamped Promo", "XY", "Aegislash|PR-1539|085|reverseholofoil"},
		{"Aegislash 86/146 Sheen Holo Promo - XY Prerelease", "Pokemon English Promos", "Aegislash|PR-1451|86|holofoil"},
		{"Alcremie V - 022/073 - Ultra Rare - Prize Pack Series", "Champion's Path", "Alcremie V|G22880|022|holofoil"},
		{"Charizard - 20/149 Cosmos Holo Promo - XY Blister Exclusive", "Pokemon English Promos", "Charizard|BLE|020|holofoil"},
		{"Serperior - 5/114 - Cracked Ice Holo Green Tornado Theme Deck Exclusive", "Deck Exclusives", "Serperior|PR-1840|005|holofoil"},
		// The later Platinum sets, shelved with the first
		{"Alakazam [4] - 38/111 - Uncommon - Reverse Holo", "Platinum", "Alakazam E4|RR|38|reverseholofoil"},
		// The one foil it is sold in
		{"Fire Energy - 89/95 - Common - Reverse Holo", "Call of Legends", "Fire Energy|CL|89|holofoil"},
		{"Dark Raichu - 83/82 - Secret Rare - 1st Edition", "Team Rocket", "Dark Raichu|TR|83|1steditionholofoil"},
		// Cards of another maker, and of sets sold in Japan alone
		{"Gengar - 94", "Pokemon Topps Series 2", ""},
		// Promos the datastore has only as the cards they reprint
		{"Abra - 43/102 - Common - 1st Edition", "Pokemon Promos", ""},
		{"Absol - 097/189 - Holo Rare", "Pokemon Promos", ""},
		// A promo of a pattern unsaid, not the card it reprints
		{"Groudon - 81/168 - Holo Rare - Legendary Pokemon", "Miscellaneous Promos", ""},
		// The kit's name has both of its decks
		{"Tierno - 20/30 - XY Trainer Kit: Pikachu Libre & Suicune (Suicune)", "XY Trainer Kit: Pikachu Libre & Suicune", ""},
		// Prints the datastore does not tell from the usual one
		{"Gastly - 50/102 - Common - Uk 4th Print 1999-2000", "Base Set", ""},
		{"Snorlax - 80/106 - Build-A-Bear Promo", "XY - Flashfire", ""},
		{"Butterfree 9/18 - Southern Island Promo", "Southern Islands", "Butterfree|SI|09|nonfoil"},
		{"Dusclops - 061/172 - Promo", "Trick or Trade", "Dusclops|TTBB|061|nonfoil"},
		{"League Staff - 153/185 - Reverse Holo Professor Program Promo", "SWSH04: Vivid Voltage", "League Staff|PPP|153|reverseholofoil"},
		{"Blastoise - 14/100 - 2007 Nationals Rare", "EX Crystal Guardians", "Blastoise|PR-1539|014|nonfoil"},
		{"Jangmo-o - SM40 (Sequin Holo Promo) - SM Black Star Promo", "SM Promos", ""},
		// No number, and the set's one card of the name is another print
		{"Lightning Energy - 2022 Unnumbered - Common - Reverse Holo", "Brilliant Stars", "[BRS] Lightning Energy|reverseholofoil"},
		{"Darkness Energy - 2022 Unnumbered - Non-Textured Reverse Holo", "Crown Zenith", ""},
		{"Pikachu - Holo", "Pokemon Promos", ""},
		// The print of its year is sold in another foil, and a name of several
		{"Lightning Energy - 2017 Unnumbered - Holo", "Deck Exclusives", ""},
		{"Grass Energy - Holo", "League & Championship Cards", ""},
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

// TestGraded reads "Brand New" as a condition on a Gundam card alone.
func TestGraded(t *testing.T) {
	for _, tc := range []struct {
		game matcher.Game
		name string
		want string
	}{
		{matcher.GameGundam, "0 Gundam - GD03-063 - Common", "New"},
		{matcher.GameGundam, "Steel Requiem Booster Box", "Brand New"},
		{matcher.GameOnePiece, "Brook - ST01-011 - C", "Brand New"},
	} {
		got := graded(tc.game, product{name: tc.name}, variant{description: "Brand New"})
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestReadVariantInStore(t *testing.T) {
	for _, description := range []string{"In Store Pickup Only (Limit 4), English", "Heavy Play- In Store Pickup Only, English", "In Store: Heavy Played", "NM-Mint, English, In-Store", "Brand New", "Graded", "Moderately Played - Signed, English", "NM-Mint, English, Stamped", "Sealed"} {
		_, _, err := readVariant(description)
		if !errors.Is(err, matcher.ErrUnsupported) {
			t.Errorf("%s: got %v, want it unsupported", description, err)
		}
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
		{"M/NM, English", mtgban.NM, true},
		{"Light Play: Tucson, English", mtgban.SP, true},
		{"Light Play: Casa Grande", mtgban.SP, true},
		{"English, Gilbert", mtgban.SP, true},
		{"LP - Boars Hat Direct, English", mtgban.SP, true},
		{"MP St-Georges", mtgban.MP, true},
		{"NM-Mint, English, ------", mtgban.NM, true},
		{"NM-Mint, Français", mtgban.NM, false},
	} {
		cond, english, err := readVariant(tc.description)
		if err != nil || cond != tc.cond || english != tc.english {
			t.Errorf("%s: got %s, %v, %v", tc.description, cond, english, err)
		}
	}
}
