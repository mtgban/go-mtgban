package shopify

import (
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"

	_ "github.com/mtgban/go-mtgban/matcher/magic"
)

// TestMatch reads real listings from every shop's catalog. An empty want is a
// listing left out.
func TestMatch(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	for _, tc := range []struct {
		read                format
		title, variant, sku string
		want                string
	}{
		{binderPOS, "Defiant Strike [Khans of Tarkir]", "Moderately Played Foil", "KTK-7-EN-FO-3", "Defiant Strike|KTK|7|foil"},
		{binderPOS, "Defiant Strike (Foil Etched) [Strixhaven: Mystical Archive]", "Near Mint Foil", "STA-3-ETCH-EN-FO-1", "Defiant Strike|STA|3|etched"},
		// One number, told apart by the datastore's letters
		{binderPOS, "Utter End (Game Day) (Full Art) [Khans of Tarkir Promos]", "NM-Mint Foil", "PKTK-210-FULLART-EN-FO-1", "Utter End|PKTK|210|foil"},
		{binderPOS, "Utter End (Promo Pack) [Khans of Tarkir Promos]", "NM-Mint", "PKTK-210-PROMO-PACK-EN-NF-1", "Utter End|PKTK|210p|nonfoil"},
		{binderPOS, "Utter End [Khans of Tarkir Prerelease Promos]", "NM-Mint Foil", "PKTK-210-EN-FO-1", "Utter End|PKTK|210s|foil"},
		{binderPOS, "Deathbringer Regent (Launch) [Dragons of Tarkir Prerelease Promos]", "NM-Mint Foil", "PDTK-96-LAUNCH-EN-FO-1", "Deathbringer Regent|PDTK|96|foil"},
		// A code of the shop's own that is another set's in the datastore
		{binderPOS, "Spectacular Spider-Man (Borderless) [Marvel's Spider-Man Prerelease Promos]", "Near Mint Foil", "PSPL-14-EN-FO-1", "Spectacular Spider-Man|PSPM|14s|foil"},
		{binderPOS, "Plains (251) (Full Art) [Battle for Zendikar]", "NM-Mint", "BFZ-251-FULLART-EN-NF-1", "Plains|BFZ|251|nonfoil"},
		{binderPOS, "Plains (251) [Battle for Zendikar]", "NM-Mint", "BFZ-251-EN-NF-1", "Plains|BFZ|251a|nonfoil"},
		{binderPOS, "Island (308) (Surge Foil) [Warhammer 40,000]", "NM-Mint Foil", "40K-308-SURGE-EN-FO-1", "Island|40K|308★|foil"},
		// Reprints numbered by their origin, or by a set not in the datastore
		{binderPOS, "Uncaged Fury [Mystery Booster]", "NM Saint John", "MB1-A25-1087-EN-NF-3", "Uncaged Fury|PLST|A25-155|nonfoil"},
		{binderPOS, "Trokin High Guard [The List]", "NM-Mint", "LIST-P02-TROKIN-HIGH-GUARD-EN-NF-1", "Trokin High Guard|PLST|P02-26|nonfoil"},
		{binderPOS, "Sphinx's Revelation (Retro) (Serialized) [Ravnica Remastered]", "LP+ Moncton Foil", "RVR-383-RETRO-SERIALIZED-EN-FO-1", "Sphinx's Revelation|RVR|383z|foil"},
		{binderPOS, "Noble Hierarch (Toppers) [Double Masters]", "Near Mint", "Z0MTGDouble1-0Noble Hierarch", "Noble Hierarch|2XM|352|nonfoil"},
		// The double exposure, not the textured foil nor the regular card
		{binderPOS, "Tyvar, the Pummeler (Showcase) [Duskmourn: House of Horror]", "Near Mint", "Z0MTGDuskMrn-0Tyvar, the Pummeler", "Tyvar, the Pummeler|DSK|353|nonfoil"},
		{binderPOS, "Kaito, Bane of Nightmares (Showcase) [Duskmourn: House of Horror]", "Near Mint Foil", "Z0MTGDuskMrn-F5Kaito, Bane of Nightmares", "Kaito, Bane of Nightmares|DSK|354|foil"},
		{binderPOS, "Kaito, Bane of Nightmares (Showcase) (Textured) [Duskmourn: House of Horror]", "Near Mint Foil", "Z0MTGDuskMrn-F5Kaito, Bane of Nightmares", "Kaito, Bane of Nightmares|DSK|409|foil"},
		{binderPOS, "Kaito, Bane of Nightmares (Borderless) [Duskmourn: House of Horror]", "Near Mint", "Z0MTGDuskMrn-0Kaito, Bane of Nightmares", "Kaito, Bane of Nightmares|DSK|328|nonfoil"},
		{binderPOS, "Marina Vendrell (Showcase) [Duskmourn: House of Horror]", "Near Mint Foil", "Z0MTGDuskMrn-F5Marina Vendrell", "Marina Vendrell|DSK|360|foil"},
		// A treated foil under the number of the card's other foil
		{binderPOS, "Vesuva (Halo Foil) [Secret Lair Countdown Kit]", "Near Mint Foil", "SLC-22-HF-EN-FO-1", "Vesuva|SLC|49|foil"},
		{binderPOS, "Morska, Undersea Sleuth (Display Commander) [Murders at Karlov Manor Commander]", "LP+ Fredericton Foil", "MKC-51-EN-FO-4", "Morska, Undersea Sleuth|MKC|51|etched"},
		// No number at all
		{binderPOS, "Dauthi Embrace [Tempest]", "NM-Mint", "TMP-DAUTHI-EMBRACE-EN-NF-1", "Dauthi Embrace|TMP|120|nonfoil"},
		{binderPOS, "Royal Herbalist (Male) [Alliances]", "NM-Mint", "ALL-HERBALIST-MALE-EN-NF-1", "Royal Herbalist|ALL|15a|nonfoil"},
		// The wording tells the art the codes do not, or contradict
		{binderPOS, "Target Minotaur (Vine Art) [Unstable]", "NM-Mint", "UST-98-VINE-ART-EN-NF-1", "Target Minotaur|UST|98d|nonfoil"},
		{binderPOS, "Torch the Witness (Green) [Murders at Karlov Manor]", "NM-Mint", "MKM-146-GREEN-EN-NF-1", "Torch the Witness|MKM|146†|nonfoil"},
		{binderPOS, "Anaba Bodyguard (Halina Flavor Text) [Homelands]", "Heavily Played", "HML-66A-EN-NF-4", "Anaba Bodyguard|HML|66b|nonfoil"},
		{binderPOS, "Angel's Tomb (Retro Frame) [Innistrad Remastered]", "NM-Mint", "INR-253-RETRO-EN-NF-1", ""},
		{binderPOS, "Barroom Brawl [Commander Legends: Battle for Baldur's Gate Prerelease Promos]", "NM-Mint Foil", "PCLB-217-EN-FO-1", "Barroom Brawl|PCLB|217s|foil"},
		{binderPOS, "Feral Hydra (Oversized) [Oversize Cards]", "Near Mint", "ALA-131-EN-NF-1", ""},

		{hashSKU, "Sevinne, the Chronoclasm [Commander 2019] Foil", "Near Mint Foil", "MTG-C19-049-F-LZZBQKFSTU-1", "Sevinne, the Chronoclasm|C19|49|foil"},
		{hashSKU, "Ajani, the Greathearted (JP Alternate Art) [War of the Spark]", "Near Mint", "MTG-WAR-184-V1AGYDCHXU-1", "Ajani, the Greathearted|WAR|184★|nonfoil"},
		{hashSKU, "Ajani, the Greathearted [War of the Spark]", "Near Mint", "MTG-WAR-184-XGCO8URQU5-1", "Ajani, the Greathearted|WAR|184|nonfoil"},
		{hashSKU, "Angelic Curator (Retro Frame) (Etched) [Modern Horizons 2]", "Near Mint", "MTG-MH2-262-ABCDEFGHIJ-1", "Angelic Curator|MH2|262|etched"},
		// The copy's place in its run, and a photographed copy's grade
		{hashSKU, "Rakdos, Lord of Riots (Retro Frame) [493/500] (Serial Numbered) [Ravnica Remastered] Foil", "Near Mint Foil", "", "Rakdos, Lord of Riots|RVR|379z|foil"},
		{hashSKU, "Mox Pearl (Damaged) [Limited Edition Alpha] [PICS]", "Damaged", "", "Mox Pearl|LEA|263|nonfoil"},
		// Never made in foil
		{hashSKU, "Coral Eel [9th Edition]", "Near Mint Foil", "MTG-9ED-0S3-ZLTM0XQJGQ-4", ""},
		{hashSKU, "Beast (010) // Fish Double-Sided Token [Commander 2021 Tokens]", "Near Mint", "TC21-10//3-EN-NF-1", ""},
		{pairTitle, "Tyranid (017) // Tyranid (018) Double-Sided Token [40K - 17 // 18]", "Near Mint / English / Normal", "1", "Tyranid // Tyranid|T40K|17//18|nonfoil"},
		// The datastore holds one face alone
		{binderPOS, "Thopter // Thopter Double-Sided Token [Unstable Tokens]", "NM-Mint Foil", "TUST-6-EN-FO-1", ""},
		{hashSKU, "Barrow Witches [The List]", "Near Mint", "MTG-LIST-ELD-77-P7GXSN49EZ-1", "Barrow Witches|PLST|ELD-77|nonfoil"},
		{hashSKU, "Dwarven Grunt [The List]", "Near Mint", "MTG-LIST-185/350-G4OYRABM8B-1", "Dwarven Grunt|PLST|ODY-185|nonfoil"},
		{hashSKU, "Kheru Lich Lord [Khans of Tarkir Promos] Foil", "Near Mint Foil", "MTG-PRE-182-F-6ZOLI0K2GO-1", "Kheru Lich Lord|PKTK|182s|foil"},

		{cardCompanion, "Forest (325) - PIP", "Non-Foil / Near Mint", "cc-pip-forest-325-nm-nf", "Forest|PIP|325|nonfoil"},
		{cardCompanion, "Ajani, the Greathearted (184★) - WAR", "Foil / Near Mint", "cc-war-ajanithegreathearted-184★-nm-f", "Ajani, the Greathearted|WAR|184★|foil"},
		{cardCompanion, "Counterspell (78) - STA", "Foil / Near Mint", "cc-sta-counterspell-78-nm-f", "Counterspell|STA|78|foil"},
		{cardCompanion, "Triskelion (M11-218) - PLST", "Foil / Near Mint", "cc-plst-triskelion-11--nm-f", "Triskelion|PLST|M11-218|foil"},
		{cardCompanion, `Kongming, \"Sleeping Dragon\" (20) - A25`, "Non-Foil / Excellent", "cc-a25-kongmingsleepingdragon-20-e-nf", `Kongming, "Sleeping Dragon"|A25|20|nonfoil`},
		// A token under its set's code, beside the card of its name
		{cardCompanion, "Temmet, Vizier of Naktamun (12)", "Non-Foil / Near Mint", "cc-akh-temmetvizierofnaktamun-12-nm-nf", "Temmet, Vizier of Naktamun Token|TAKH|12|nonfoil"},
		{cardCompanion, "Rona, Sheoldred's Faithful (188z) - Serialized", "Foil / Near Mint", "cc-mul-ronasheoldredsfaithful-188z-nm-f", "Rona, Sheoldred's Faithful|MUL|188z|foil"},
		{cardCompanion, "Rona, Sheoldred's Faithful (188)", "Foil / Near Mint", "cc-mul-ronasheoldredsfaithful-188-nm-f", "Rona, Sheoldred's Faithful|MUL|188|foil"},
		// The full art land and the plain one
		{cardCompanion, "Plains (230)", "Non-Foil / Near Mint", "cc-zen-plains-230-nm-nf", "Plains|ZEN|230|nonfoil"},
		{cardCompanion, "Plains (230a)", "Non-Foil / Near Mint", "cc-zen-plains-230a-nm-nf", "Plains|ZEN|230a|nonfoil"},
		// The SKU has the number the title misses or gets wrong
		{cardCompanion, "Mind Stone (1)", "Foil / Near Mint", "cc-pw21-mindstone-5-nm-f", "Mind Stone|PW21|5|foil"},
		{cardCompanion, "Palladium Myr (3)", "Non-Foil / Near Mint", "cc-pw25-palladium-myr-6-ce4-nm-nf", "Palladium Myr|PW25|6|nonfoil"},
		{cardCompanion, "Sunscorch Regent (255) - Surge-Foil", "Foil / Near Mint", "cc-fics-sunscorchregent-255-nm-f", "Sunscorch Regent|FIC|255★|foil"},
		// MTGJSON renumbers playtest cards
		{cardCompanion, "Indicate (265)", "Non-Foil / Near Mint", "cc-mb2-indicate-265-nm-nf", "Indicate|MB2|501|nonfoil"},
		// The List's number cut at its dash
		{cardCompanion, "Graveborn Muse (10) - PLST", "Non-Foil / Near Mint", "cc-plst-gravebornmuse-10--nm-nf", "Graveborn Muse|PLST|10E-145|nonfoil"},
		{cardCompanion, "B.F.M. (Big Furry Monster) (28)", "Non-Foil / Near Mint", "cc-ugl-bfmbigfurrymonster-28-nm-nf", "B.F.M. (Big Furry Monster)|UGL|28|nonfoil"},

		{codeTitle, "Sanctifier en-Vec (27) (MH2)", "Near Mint - Foil", "1", "Sanctifier en-Vec|MH2|27|foil"},
		{codeTitle, "Bontu the Glorified (82) (PRE)", "Near Mint - Foil", "1", "Bontu the Glorified|PAKH|82s|foil"},

		{dashTitle, "Magic the Gathering - Jace vs Vraska - Aether Figment - 5/88", "Default Title", "MTGSCDJV5", "Aether Figment|DDM|5|nonfoil"},
		{dashTitle, "Magic The Gathering - The List - Aven Riftwatcher - 8/348", "Default Title", "MTGSC-PLIST-015", "Aven Riftwatcher|PLST|PLC-1|nonfoil"},
		{dashTitle, "Magic The Gathering - Mystery - Adanto Vanguard - 10/1694", "Default Title", "MTG-MB1-010", "Adanto Vanguard|PLST|XLN-1|nonfoil"},
		{dashTitle, "Magic the Gathering - Jace vs Vraska - Island - 39/88", "Default Title", "MTGSCDJV39", "Island|DDM|39|nonfoil"},
		{dashTitle, "Magic The Gathering - Unfinity - Goblin Coward Parade - Sticker 17/48", "Default Title", "MTGSC-SUNF-017", "Goblin Coward Parade|SUNF|17|nonfoil"},
		{dashTitle, "Magic The Gathering - Guilds of Ravnica - Elf Knight TOKEN 6/8", "Default Title", "MTGSCGRN279", "Elf Knight|TGRN|6|nonfoil"},
		{dashTitle, "Magic The Gathering - Double Masters - Germ - 10/031 - Token", "Default Title", "MTG-T2XM-010", "Germ|T2XM|10|nonfoil"},
		// The SKU has the number the title leaves out
		{dashTitle, "Magic The Gathering - The List - Floodhound", "Default Title", "MTGSC-PLIST-438", "Floodhound|PLST|MH2-42|nonfoil"},
		{dashTitle, "Magic The Gathering - The Brothers War - Commander - Disciple of Caelus Nin (Foil)", "Default Title", "MTGSC-BRCF-021", "Disciple of Caelus Nin|BRC|21|foil"},
		// A box topper is not the set's own card, and is made in foil alone
		{dashTitle, "Magic The Gathering - Ultimate Masters - Maelstrom Pulse - 24/40 (Box Topper Promo)", "Default Title", "MTGUMAPRO24", ""},
		{dashTitle, "Magic The Gathering - Unfinity - Black Hole (Galaxy Foil) - 353/244", "Default Title", "MTGSC-UNF-353", "Black Hole|UNF|353|foil"},

		{parenTitle, "Plains (0262) (EOE) - Foil", "NM - Near Mint", "MTG-095-F0-0058-1", "Plains|EOE|262|foil"},
		{parenTitle, "Elvish Warrior (PLST)", "NM - Near Mint", "MTG-567-AA-1389-1", "Elvish Warrior|PLST|DD1-5|nonfoil"},
		{parenTitle, "Karn, the Great Creator (001) (Japanese) (Alternate Art) (WAR)", "NM - Near Mint", "MTG-213-AA-0014-1", "Karn, the Great Creator|WAR|1★|nonfoil"},
		{parenTitle, "Abdel Adrian, Gorion's Ward (375) Showcase (CLB)", "NM - Near Mint", "1", "Abdel Adrian, Gorion's Ward|CLB|375|nonfoil"},
		// Two printings and no number
		{parenTitle, "Diplomatic Relations (EOE)", "NM - Near Mint", "MTG-094-AA-0050-1", ""},

		{pairTitle, "Admiral Beckett Brass [LIST - 217/279]", "Near Mint / English / Normal", "5528328", "Admiral Beckett Brass|PLST|XLN-217|nonfoil"},
		{pairTitle, "Coiling Oracle (Retro Frame) [RVR - 361]", "Near Mint / English / Normal", "7630330", "Coiling Oracle|RVR|361|nonfoil"},
		// A promo shelf numbered from 1, under the set's code or the shop's own
		{parenTitle, "Pillage (198) (Arena League 2000) (PAL00) - Foil", "NM - Near Mint", "MTG-800-F0-13903", "Pillage|PAL00|5|foil"},
		{hashSKU, "Rampant Growth (Foil Etched) [Wizards Play Network 2023] Foil", "Near Mint Foil", "MTG-WPN-001-F-QCC5LPABCD-1", "Rampant Growth|PW23|9|etched"},
		{binderPOS, "Arni Brokenbrow (Showcase) [Kaldheim]", "Near Mint", "PKHM-310-EN-NF-1", "Arni Brokenbrow|KHM|310|nonfoil"},
		// A Japanese copy is the art printed in Japanese alone, or no card
		{binderPOS, "Krosan Grip (Japanese) [Strixhaven: Mystical Archive]", "Near Mint", "STA-116-JA-NF-1", "Krosan Grip|STA|116|nonfoil"},
		{pairTitle, "Shock (JP Alternate Art) [STA - 107]", "Near Mint / Japanese / Foil", "1", "Shock|STA|107|foil"},
		{binderPOS, "Defiant Strike [Khans of Tarkir]", "Near Mint", "KTK-7-JA-NF-1", ""},
		// No card of the game, unlike an extended art card
		{parenTitle, "Violent Echoes (20/54) Art Card (FRA)", "NM - Near Mint", "", ""},
		{binderPOS, "Winchester Draft (Magic Minigame) [Wilds of Eldraine Minigame]", "Near Mint", "MWOE-1-EN-NF-1", ""},
		{dashTitle, "Magic The Gathering - The Brothers War - Autonomous Assembler (Extended Art Card) - 309/287 (Foil)", "Default Title", "MTGSC-BRO-309", "Autonomous Assembler|BRO|309|foil"},
		// The promo pack named by the edition alone
		{binderPOS, "Hop to It [Bloomburrow Promo Pack]", "Near Mint Foil", "Z0MTGPromoPack-F5Hop to It", "Hop to It|BLB|381|foil"},
		{binderPOS, "Mountain (4) [Core Set 2020 Promo Pack]", "Near Mint", "PPP1-4-EN-NF-1", "Mountain|PPP1|4|nonfoil"},
		// A code or an edition spelled the shop's own way
		{pairTitle, "Maelstrom Pulse [UMA:BT - U24]", "Near Mint / English / Foil", "1", "Maelstrom Pulse|PUMA|U24|foil"},
		{binderPOS, "Robe of Stars (Showcase) [Edge of Eternities Special Guests]", "Near Mint", "EOSG-121-EN-NF-1", "Robe of Stars|SPG|121|nonfoil"},
		{binderPOS, "Krosan Grip [Strixhaven: School of Mages Mystical Archive]", "Near Mint", "Z0MTGStrixMa-0Krosan Grip", "Krosan Grip|STA|53|nonfoil"},
		{binderPOS, "Hall of Storm Giants (Dungeon Module) [Dungeons & Dragons: Adventures in the Forgotten Realms]", "Near Mint", "Z0MTGAdvFR-0Hall of Storm Giants", "Hall of Storm Giants|AFR|354|nonfoil"},
		{binderPOS, "Brainstorm (Japanese) [Strixhaven: School of Mages Mystical Archive]", "Near Mint Foil", "Z0MTGStrixMa-F5Brainstorm", "Brainstorm|STA|76|foil"},

		{binderPOS, "Lost Jitte [Outlaws of Thunder Junction: The Big Score]", "Near Mint", "Z0MTGOutlaTJTB-0Lost Jitte", "Lost Jitte|BIG|23|nonfoil"},
		{binderPOS, "Heedless One [Duel Decks: Elves vs. Goblins]", "Near Mint", "EVG-7-EN-NF-1", "Heedless One|DD1|7|nonfoil"},
		// The retro frames of another set, on the shelf of the card they reprint
		{binderPOS, "Endurance (Retro) [Modern Horizons 2]", "Near Mint", "MH3-14-RETRO-EN-NF-1", "Endurance|H2R|14|nonfoil"},
		{binderPOS, "Defile (Retro Foil Etched) [Modern Horizons]", "Near Mint Foil", "Z0MTGModHo1-F5Defile (Retro Foil Etched) [Modern Horizons]", "Defile|H1R|13|etched"},
		// The lights of an attraction
		{binderPOS, "Costume Shop (4-5-6) [Unfinity]", "NM-Mint Foil", "UNF-206-4-5-6-EN-FO-1", "Costume Shop|UNF|206f|foil"},
		// Two showcases, and the borderless one goes as borderless
		{binderPOS, "Craterhoof Behemoth (Showcase) [Tarkir: Dragonstorm]", "Near Mint Foil", "Z0MTGTarkirDS-F5Craterhoof Behemoth", "Craterhoof Behemoth|TDM|404|foil"},
		// A shelf of several sets, and one that is not where its card is filed
		{binderPOS, "Disdainful Stroke [Standard Showdown Promos]", "Near Mint Foil", "Z0MTGPromo1mtg-F5Disdainful Stroke", "Disdainful Stroke|PCBB|2|foil"},
		{binderPOS, "Steel Hellkite [Scars of Mirrodin Prerelease Promos]", "Near Mint Foil", "Z0MTGPromoDated-F7Steel Hellkite", "Steel Hellkite|PSOM|205★|foil"},
		{binderPOS, "Turtle Lair (Costco Bundle) [Media Promos]", "Near Mint Foil", "Z0MTGPromo1mtg-F5Turtle Lair", "Turtle Lair|PMEI|2026-12|foil"},
		// A set's bundle or promo pack copy or its prerelease, and nothing tells which
		{binderPOS, "Prairie Stream [Battle for Zendikar Promos]", "Near Mint Foil", "Z0MTGPromo1mtg-F5Prairie Stream", ""},
		{binderPOS, "Axebane Ferox [Murders at Karlov Manor Promos]", "Near Mint Foil", "Z0MTGPromo1mtg-F5Axebane Ferox", ""},
		{binderPOS, "Liliana Vess (M12) Sample Deck [Unique and Miscellaneous Promos]", "Near Mint", "", ""},
		// Of its namesakes there, the one of the number or the year it words
		{gradeTitle, "Counterspell (0002) - Media Promos - Near Mint Foil", "Default Title", "8294040", "Counterspell|PURL|2|foil"},
		{binderPOS, "Chandra, Pyromaster (SDCC 2013 Exclusive) [Media Promos]", "Near Mint Foil", "", "Chandra, Pyromaster|PSDC|132★|foil"},
		{binderPOS, "Doctor Doom, King of Latveria (Borderless) (0003) [Unique and Miscellaneous Promos]", "Near Mint Foil", "", ""},
		{binderPOS, "Surgeon General Commander (Unfinity Foil Edition) [The List]", "NM-Mint Foil", "LIST-UND-072/096-EN-FO-1", "Surgeon General Commander|ULST|42|foil"},
		{binderPOS, "Island (B02) [Ravnica Allegiance Guild Kit]", "NM Saint John Foil", "GK2-B02-EN-FO-3", "Island|PRW2|B02|foil"},
		{cardCompanion, "Get Lost (2025-1) - PWCS", "Foil / Near Mint", "cc-pwcs-getlost-2025--nm-f", "Get Lost|PWCS|2025-1|foil"},
	} {
		scraper := Shopify{backend: b, store: store{read: tc.read}}
		l, ok := scraper.read(product{Title: tc.title}, variant{Title: tc.variant, SKU: tc.sku})
		if !ok {
			t.Errorf("%s %s: unread", tc.title, tc.sku)
			continue
		}
		got := ""
		cardID, err := scraper.match(l)
		if err == nil {
			co, err := b.GetUUID(cardID)
			if err != nil {
				t.Fatal(err)
			}
			got = co.String()
		}
		if got != tc.want {
			t.Errorf("%s %s: got %q (%v), want %q", tc.title, tc.sku, got, err, tc.want)
		}
	}
}

// Arabian Nights printed some commons with a dark and a light mana symbol
// under one number.
func TestManaSymbol(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for title, want := range map[string]string{
		"Piety (Dark Mana Symbol) (ARN)":  "8",
		"Piety (Light Mana Symbol) (ARN)": "8†",
	} {
		l, ok := parenTitle(product{Title: title, ProductType: "Magic the Gathering Singles > Arabian Nights"}, variant{Title: "NM - Near Mint"})
		if !ok {
			t.Fatalf("%s: unread", title)
		}
		cardID, err := match(b, l)
		if err != nil {
			t.Errorf("%s: %v", title, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		if co.Number != want {
			t.Errorf("%s: got %s, want %s", title, co.Number, want)
		}
	}
}

// TestTokenPair keeps tokens sharing a front apart by their backs.
func TestTokenPair(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tc := range []struct {
		read             format
		title, sku, want string
	}{
		{hashSKU, "Hero (0008) // Frog Double-Sided Token [FINAL FANTASY]", "MTG-FIN-8 // 18-94BXG4NGKD-1", "8//18"},
		{hashSKU, "Servo // Energy Reserve Double-Sided Token [Modern Horizons 3 Tokens]", "MTG-MH3-33 // 36-94BXG4NGKD-1", "33//36"},
		{binderPOS, "Energy Reserve // Servo Double-Sided Token [Modern Horizons 3 Tokens]", "TMH3-36//33-EN-NF-1", "33//36"},
		{binderPOS, "Servo // Energy Reserve Double-Sided Token [Modern Horizons 3 Tokens]", "TMH3-33//36-EN-NF-1", "33//36"},
		{binderPOS, "Ally (0004) // Clue (0015) Double-Sided Token [Avatar: The Last Airbender Tokens]", "0MTGAvatar-0Ally", "4//15"},
	} {
		l, _ := tc.read(product{Title: tc.title}, variant{Title: "Near Mint", SKU: tc.sku})
		cardID, err := match(b, l)
		if err != nil {
			t.Errorf("%s: %v", tc.title, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil || co.Number != tc.want {
			t.Errorf("%s: got %s, want %s", tc.title, co, tc.want)
		}
	}
}

// TestImage reads the picture where the title fits two printings, and leaves
// one of another card or in another finish alone.
func TestImage(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	id := func(code, name, number, kind string) string {
		for _, card := range b.MatchInSet(name, code) {
			if card.Number == number {
				return card.Identifiers[kind]
			}
		}
		t.Fatalf("no %s numbered %s", name, number)
		return ""
	}
	goat, other := id("ECC", "Oft-Nabbed Goat", "11", "scryfallId"), id("ECC", "Abundant Countryside", "22", "scryfallId")
	for _, tc := range []struct{ title, image, want string }{
		{"Oft-Nabbed Goat (ECC)", "files/" + goat + "_a.png", "Oft-Nabbed Goat|ECC|11|nonfoil"},
		{"Oft-Nabbed Goat (ECC)", "products/" + id("ECC", "Oft-Nabbed Goat", "11", "tcgplayerProductId") + "_0a1b.jpg", "Oft-Nabbed Goat|ECC|11|nonfoil"},
		{"Oft-Nabbed Goat (ECC)", "files/" + other + "_a.png", ""},
		// The shops mistype numbers
		{"Oft-Nabbed Goat (0012) (ECC)", "files/" + goat + "_a.png", "Oft-Nabbed Goat|ECC|11|nonfoil"},
		// A promo shelf counts its cards, and the picture tells which it is
		{"Bone Shredder (001) (Media) (PMEI) - Foil", "files/" + id("PMEI", "Bone Shredder", "2021-2", "scryfallId") + ".png", "Bone Shredder|PMEI|2021-2|foil"},
	} {
		l, _ := parenTitle(product{Title: tc.title}, variant{Title: "NM - Near Mint", SKU: "MTG-800-F0-0001"})
		l.image = "https://cdn.shopify.com/s/files/1/0669/" + tc.image + "?v=1"
		got := ""
		cardID, err := match(b, l)
		if err == nil {
			co, _ := b.GetUUID(cardID)
			got = co.String()
		}
		if got != tc.want {
			t.Errorf("%s by %s: got %q (%v), want %q", tc.title, tc.image, got, err, tc.want)
		}
	}
}

func TestForeign(t *testing.T) {
	for _, tc := range []struct {
		read                format
		title, variant, sku string
	}{
		{binderPOS, "Evolving Wilds [Dark Ascension] (Japanese)", "Near Mint", ""},
		{binderPOS, "Bounty Hunter [Tempest] (Traditional Chinese)", "Lightly Played", "TMP-110-EN-NF-2"},
		{binderPOS, "Defiant Strike [Khans of Tarkir]", "Near Mint", "KTK-7-JP-NF-1"},
		{hashSKU, "Tezzeret the Seeker (1111) (Borderless) JP [Secret Lair Drop]", "Near Mint", "MTG-SLD-1111-ABCDEFGHIJ-1"},
		{hashSKU, "Counterspell (Korean) [Fourth Edition Foreign Black Border]", "Near Mint", ""},
	} {
		l, ok := tc.read(product{Title: tc.title}, variant{Title: tc.variant, SKU: tc.sku})
		if !ok || !l.foreign {
			t.Errorf("%s: read %v, foreign %v", tc.title, ok, l.foreign)
		}
	}
}

func TestCondition(t *testing.T) {
	for grade, want := range map[string]mtgban.Condition{
		"NM-Mint": mtgban.NM, "Near Mint": mtgban.NM, "NM Saint John": mtgban.NM,
		"LP+ Moncton": mtgban.SP, "NM/LP": mtgban.SP, "Lightly Played": mtgban.SP, "Excellent": mtgban.SP,
		"Good": mtgban.MP, "Light Played": mtgban.MP, "Moderately Played": mtgban.MP,
		"Played": mtgban.HP, "Heavily Played": mtgban.HP, "MP/PL": mtgban.HP, "Damaged": mtgban.PO,
	} {
		got, err := condition(grade)
		if err != nil || got != want {
			t.Errorf("%s: got %s (%v), want %s", grade, got, err, want)
		}
	}
	for _, grade := range []string{"Default Title", ""} {
		_, err := condition(grade)
		if err == nil {
			t.Errorf("%q read as a grade", grade)
		}
	}
}

// TestVendorTitle reads Stomping Grounds, whose pictures are named by id.
func TestVendorTitle(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	const magicVendor = "Magic: The Gathering"
	for _, tc := range []struct {
		title, vendor, variant, sku, image string
		want                               string
	}{
		{"Brilliant Wings (Borderless) (FIC-454) - Commander: FINAL FANTASY Foil", "Commander: FINAL FANTASY", "Lightly Played", "MTG-FIC-454-F-TINZ5OLQJE-2", "656771", "Brilliant Wings|FIC|454|foil"},
		{"Spider-Man, To the Rescue (MSH-228) - Marvel Super Heroes", "Marvel Super Heroes", "Near Mint", "MTG-MSH-228-ARDDHDLSSL-1", "696886", "Spider-Man, To the Rescue|MSH|228|nonfoil"},
		{"Endbringer (Prerelease) [Oath of the Gatewatch Promos]", magicVendor, "Lightly Played Foil", "POGW-3-EN-FO-2", "103cee09-5938-4a5b-bfd6-78f0e57826c8", "Endbringer|POGW|3s|foil"},
		// A set code of the shop's own
		{"Braids, Arisen Nightmare (JP Exclusive) (PEP-002) - Planeswalker Championship Promos Foil", "Planeswalker Championship Promos", "Lightly Played", "MTG-PEP-002-F-BERQGDKO4J-2", "d7741b03-c16a-426c-8847-622b5fc1236f", "Braids, Arisen Nightmare|PWCS|2023-4|foil"},
		// The number is the regular card's
		{"Tamiyo's Journal (Entry 711) [Shadows over Innistrad]", magicVendor, "Lightly Played", "SOI-265-E711-EN-NF-2", "761f4323-525f-440f-b7bd-3363f2180971", "Tamiyo's Journal|SOI|265†c|nonfoil"},
		// Japanese art, and a Japanese copy of an English card
		{"Saheeli, Sublime Artificer (Japanese Alternate Art) [War of the Spark]", magicVendor, "Lightly Played Foil", "WAR-234★-JA-FO-2", "ac555b4e-c682-46d2-a99e-1bd1656155d7", "Saheeli, Sublime Artificer|WAR|234★|foil"},
		{"Temur Sabertooth [Year of the Tiger 2022]", magicVendor, "Near Mint Foil", "PL22-1-JA-FO-1", "bfe0e97c-9924-4e70-ad0b-344fadebd2d1", ""},
		{"Library of Leng [Foreign Black Border]", magicVendor, "Japanese - Moderately Played", "", "8ad8555d-fd00-4b5b-925c-98230f4fdff4", ""},
		// The picture is of another card
		{"Endbringer [Oath of the Gatewatch]", magicVendor, "Near Mint", "OGW-3-EN-NF-1", "ac555b4e-c682-46d2-a99e-1bd1656155d7", "Endbringer|OGW|3|nonfoil"},
	} {
		p := product{Title: tc.title, Vendor: tc.vendor}
		p.Image.URL = "https://cdn.shopify.com/s/files/1/0592/files/" + tc.image + ".png?v=1"
		s := &Shopify{backend: b, store: store{read: vendorTitle}}
		l, ok := s.read(p, variant{Title: tc.variant, SKU: tc.sku})
		if !ok {
			t.Errorf("%s: unread", tc.title)
			continue
		}
		got := ""
		cardID, err := s.match(l)
		if err == nil {
			co, _ := b.GetUUID(cardID)
			got = co.String()
		}
		if got != tc.want {
			t.Errorf("%s %s: got %q (%v), want %q", tc.title, tc.sku, got, err, tc.want)
		}
	}
	for _, variantTitle := range []string{"Stamped - Lightly Played", "Graded - PSA 10"} {
		l, _ := vendorTitle(product{Title: "Frenzied Baloth [Edge of Eternities]", Vendor: magicVendor}, variant{Title: variantTitle})
		if !l.signed {
			t.Errorf("%s: read as a plain copy", variantTitle)
		}
	}
}

// TestGradeTitle reads Card Monster Games, whose pictures are named by
// TCGplayer's id and are sometimes another printing's.
func TestGradeTitle(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tc := range []struct {
		title, image, want string
	}{
		{"Orzhov Signet (Foil Etched) - Secret Lair Drop Series - Near Mint Foil", "242394", "Orzhov Signet|SLD|294|etched"},
		{"Fabricate (332) - Secret Lair Drop Series - Near Mint Foil", "259208", "Fabricate|SLD|332|foil"},
		{"Fabricate - Magic 2010 (M10) - Near Mint", "32609", "Fabricate|M10|52|nonfoil"},
		{`Urza\s Saga - Modern Horizons 2 - Near Mint`, "238619", "Urza's Saga|MH2|259|nonfoil"},
		// The picture tells the printing the title does not
		{"Command Tower - Media Promos - Near Mint Foil", "697890", "Command Tower|PMEI|2026-13|foil"},
		{"Galaxy Sword - Sword of Forge and Frontier - Secret Lair Drop Series - Near Mint", "707418", "Sword of Forge and Frontier|SLD|2817|nonfoil"},
		// The picture is another set's
		{"Dryad Arbor - Future Sight - Near Mint Foil", "677189", "Dryad Arbor|FUT|174|foil"},
		{"Galaxy Sword - Sword of Forge and Frontier - Secret Lair Drop Series - Near Mint", "478553", "Sword of Forge and Frontier|SLD|2817|nonfoil"},
		{"Crop Rotation - Secret Lair Countdown Kit - Near Mint", "457142", "Crop Rotation|SLC|3|nonfoil"},
		// A treated foil beside the plain one, and a year that is no number
		{"Toxin Sliver (Extended Art) (Step-and-Compleat Foil) - Secret Lair Drop Series - Near Mint Foil", "", "Toxin Sliver|SLD|635Φ|foil"},
		{"Island (2004) - Arena Promos - Near Mint", "", "Island|PAL04|2|nonfoil"},
	} {
		p := product{Title: tc.title}
		p.Image.URL = "https://cdn.shopify.com/s/files/1/0270/files/" + tc.image + "_in_400x400_a.jpg?v=1"
		s := &Shopify{backend: b, store: store{read: gradeTitle}}
		l, ok := s.read(p, variant{Title: "Default Title"})
		if !ok {
			t.Errorf("%s: unread", tc.title)
			continue
		}
		got := ""
		cardID, err := s.match(l)
		if err == nil {
			co, _ := b.GetUUID(cardID)
			got = co.String()
		}
		if got != tc.want {
			t.Errorf("%s: got %q (%v), want %q", tc.title, got, err, tc.want)
		}
	}
	_, ok := gradeTitle(product{Title: "Magic The Gathering: Lasagna Food Token"}, variant{})
	if ok {
		t.Error("a title naming no set was read")
	}
}

// TestSkuTitle reads Hobbiesville, whose SKUs hold TCGplayer's id.
func TestSkuTitle(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tc := range []struct {
		title, sku, vendor, want string
	}{
		{"Air Elemental (2ED)", "MTG-2ED-8972-1", "Unlimited Edition", "Air Elemental|2ED|47|nonfoil"},
		{"Monster Manual (Extended Art) (CLB-591): (Extended Art) Foil", "MTG-CLB-591-F-272650-1", "Commander Legends: Battle for Baldur's Gate", "Monster Manual // Zoological Study|CLB|591|foil"},
		{"Roon of the Hidden Realm (Foil Etched) (2X2-535) Foil", "MTG-2X2-535-F-276607-1", "Double Masters 2022", "Roon of the Hidden Realm|2X2|535|etched"},
		{"Pact of Negation (LIST-A25-68)", "MTG-LIST-A25-68-222479-1", "The List", "Pact of Negation|PLST|A25-68|nonfoil"},
		{"Rakdos, Patron of Chaos (LIST-224)", "MTG-LIST-224-726609-1", "The List Reprints", "Rakdos, Patron of Chaos|PLST|MKM-224|nonfoil"},
		// An id and a number of a printing the datastore lacks
		{"Arcane Denial (DRC-071)", "MTG-DRC-071-9999999-1", "Commander: Aetherdrift", ""},
		// A copy in another language, and a printing in one
		{"Arcane Denial (Japanese) (DRC-070)", "MTG-DRC-070-615186-1", "Commander: Aetherdrift", ""},
		{"Leonardo da Vinci (Italian) (Serial Numbered) (ACR-118) (Borderless) Foil", "MTG-ACR-118-F-557379-1", "Universes Beyond: Assassin's Creed", "Leonardo da Vinci|ACR|118z|foil"},
		// Both faces' numbers, in either order
		{"Soldier // Insect Double-Sided Token (MSH-4 // 12) Foil", "MTG-MSH-4 // 12-F-703221-1", "Marvel Super Heroes", "Soldier // Insect|TMSH|4//12|foil"},
		{"Elf Warrior // Cat (001) Doubled-Sided Token (FDN-19 // 1) Foil", "MTG-FDN-19 // 1-F-593429-1", "Foundations", "Cat // Elf Warrior|TFDN|1//19|foil"},
	} {
		s := &Shopify{backend: b, store: store{read: skuTitle}}
		l, ok := s.read(product{Title: tc.title, Vendor: tc.vendor}, variant{Title: "Near Mint", SKU: tc.sku})
		if !ok {
			t.Errorf("%s: unread", tc.title)
			continue
		}
		got := ""
		cardID, err := s.match(l)
		if err == nil {
			co, _ := b.GetUUID(cardID)
			got = co.String()
		}
		if got != tc.want {
			t.Errorf("%s: got %q (%v), want %q", tc.title, got, err, tc.want)
		}
	}
	// A List card is read by the set and number it reprints
	l, _ := skuTitle(product{Title: "Pact of Negation (LIST-A25-68)", Vendor: "The List"}, variant{})
	if l.setCode != "PLST" || l.origin != "A25" || l.number != "A25-68" {
		t.Errorf("read as %q %q %q", l.setCode, l.origin, l.number)
	}
}
