package shopify

import (
	"errors"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"

	_ "github.com/mtgban/go-mtgban/matcher/games"
)

// gameCase is a real listing of a shop. An empty want is one left out.
type gameCase struct {
	read                gameFormat
	title, variant, sku string
	want                string
}

func testGame(t *testing.T, b *matcher.Backend, cases []gameCase) {
	for _, tc := range cases {
		l, ok := tc.read(b.Game, product{Title: tc.title}, variant{Title: tc.variant, SKU: tc.sku})
		if !ok {
			t.Errorf("%s: unread", tc.title)
			continue
		}
		got := ""
		cardID, err := matchGame(b, l)
		if err == nil {
			co, err := b.GetUUID(cardID)
			if err != nil {
				t.Fatal(err)
			}
			got = co.String()
		}
		if got != tc.want {
			t.Errorf("%s | %s: got %q (%v), want %q", tc.title, tc.variant, got, err, tc.want)
		}
	}
}

// TestTrailingWording keeps two cards of one number apart by what Card
// Companion words behind it.
func TestTrailingWording(t *testing.T) {
	for _, tc := range []struct {
		game                        matcher.Game
		plain, worded, variant, sku string
	}{
		{matcher.GameOnePiece, "Yasopp (OP17-031)", "Yasopp (OP17-031) - Alternative Art", "Foil / Near Mint", "cc-op17-yasopp-031-nm-f"},
		{matcher.GamePokemon, "Riolu (10)", "Riolu - Pokemon Center Exclusive (10)", "Holofoil / Near Mint", "cc-megp-riolu-10-nm-f"},
		{matcher.GamePokemon, "Tatsugiri (118)", "Tatsugiri - Prerelease | Staff (118)", "Holofoil / Near Mint", "cc-svp-tatsugiri-118-nm-f"},
	} {
		t.Run(tc.worded, func(t *testing.T) {
			b := gametest.Backend(t, tc.game)
			var found []string
			for _, title := range []string{tc.plain, tc.worded} {
				l, _ := companionGame(b.Game, product{Title: title}, variant{Title: tc.variant, SKU: tc.sku})
				cardID, err := matchGame(b, l)
				if err != nil {
					t.Fatalf("%s: %v", title, err)
				}
				found = append(found, cardID)
			}
			if found[0] == found[1] {
				t.Errorf("%s and its plain card are both %s", tc.worded, found[0])
			}
		})
	}
}

func TestFleshAndBlood(t *testing.T) {
	testGame(t, gametest.Backend(t, matcher.GameFleshAndBlood), []gameCase{
		{bracketGame, "Life for a Life (Blue) [ARC166] Unlimited Edition Normal", "Near Mint Unlimited Normal", "", "Life for a Life (Blue)|ARC|ARC166|unlimitededitionnormal"},
		{dashGame, "Flesh & Blood - Welcome to Rathe - Alpha Rampage (Majestic) - WTR006 (Rainbow Foil)", "Default Title", "FABWTRSC-006F", "Alpha Rampage|WTR|WTR006|unlimitededitionrainbowfoil"},
		// A two-sided token is filed under its first face
		{vendorGame, "Ash // Aether Ashwing [UPR043/UPR042] (Uprising)  Cold Foil", "Near Mint Cold Foil", "UPR043/UPR042-EN-CF-1", "Ash // Aether Ashwing|UPR|UPR043|coldfoil"},
		// Sold in two print runs, neither named
		{dashGame, "Flesh & Blood - Monarch - Arc Light Sentinel (Majestic) MON005", "Default Title", "FABMONSC-005", ""},
		// A token named by one face, where one product has it and where several do
		{dashGame, "Flesh & Blood - Heavy Hitters - Kayo - HVY002", "Default Title", "FABSC-HVY002", "Kayo // Rhinar|HVY|HVY002//HVY004|nonfoil"},
		{dashGame, "Flesh & Blood - Heavy Hitters - Mandible Claw - HVY005", "Default Title", "FABSC-HVY005", ""},
		{dashGame, "Flesh & Blood - Monarch - Phantasmify (Foil Promo) - LGS054", "Default Title", "FABSC-LGS054-P", "Phantasmify (Red)|PR|LGS054|rainbowfoil"},
	})
}

func TestGundam(t *testing.T) {
	testGame(t, gametest.Backend(t, matcher.GameGundam), []gameCase{
		{pairGame, "Gundam Exia (ST07-002) (C+) [ST07 - ST07-002]", "Near Mint / English / Holofoil", "", "Gundam Exia|ST07|ST07-002|holofoil"},
		{dashGame, "Gundam Card Game - Stardust Trails - GM Custom (LKUncommon +) - GD06-009_p1", "Default Title", "GDSC-GD06-009_p1", "GM Custom|GD06|GD06-009|holofoil"},
		{dashGame, "Gundam Card Game - Freedom Ascension - Haow Gundam (Link Rare +) - GD05-036_p1", "Default Title", "", "Haow Gundam|GD05|GD05-036|holofoil"},
		{dashGame, "Gundam Card Game - GD-04: Phantom Aria - Zeong (Head) (C) - T-023", "Default Title", "GDSC-GD04-T-023-C", "Zeong Token (Head)|GD04|T-023|nonfoil"},
	})
}

func TestLorcana(t *testing.T) {
	testGame(t, gametest.Backend(t, matcher.GameLorcana), []gameCase{
		{companionGame, "Ingenious Device (201)", "Foil / Near Mint", "cc-10-ingeniousdevice-201-nm-f", "Ingenious Device|10|201|coldfoil"},
		// A foil with art of its own, and a quest's card numbered on behind the set
		{companionGame, "Dewey - Lovable Showoff (2f)", "Foil / Near Mint", "cc-8-dewey-2f-nm-f", "Dewey - Lovable Showoff|8|2★|coldfoil"},
		{companionGame, "Elsa - Ice Maker (224)", "Foil / Near Mint", "cc-7-elsa-224-nm-f", "Elsa - Ice Maker|Q2|224|coldfoil"},
		{parenGame, "Goofy, Extreme Athlete (0139) - Cold Foil", "NM - Near Mint", "LOR-08-CF-178", "Goofy - Extreme Athlete|7|139|coldfoil"},
		{pairGame, "Banzai - Gluttonous Predator [5 - 80/204]", "Near Mint / English / Normal", "", "Banzai - Gluttonous Predator|5|80|nonfoil"},
		{dashGame, "Lorcana - The First Chapter - Cinderella - Gentle and Kind (Uncommon) - 03/204", "Default Title", "LORSC-TFC-003", "Cinderella - Gentle and Kind|1|3|nonfoil"},
	})
}

func TestOnePiece(t *testing.T) {
	b := gametest.Backend(t, matcher.GameOnePiece)
	testGame(t, b, []gameCase{
		{bracketGame, "Thousand Sunny (Pirate Foil) [Premium Booster -The Best- Vol. 2]", "NM Saint John Foil", "PRB-02-ST14-017-PIRATE-EN-FO-3", "Thousand Sunny|PRB02|ST14-017|foil"},
		{companionGame, "Yasopp (OP17-031) - Alternative Art", "Foil / Near Mint", "cc-op17-yasoppalternateart-031-nm-f", "Yasopp|OP17|OP17-031|foil"},
		{codeGame, "Gyats (OP04-080) (OP04 PRE)", "Near Mint", "7433348", "Gyats|OP04-PRE|OP04-080|nonfoil"},
		{codeGame, "Jewelry Bonney (ST02-007) (OPRP)", "Near Mint", "8389737", "Jewelry Bonney|OP-RP|ST02-007|nonfoil"},
		{codeGame, "Trafalgar Law (ST02-009) (OPRP)", "Near Mint", "8389762", "Trafalgar Law|OP-RP|ST02-009|nonfoil"},
		{dashGame, "One Piece - Premium Booster - Otama (Uncommon) - PRB-01-OP01-006a", "Default Title", "OPSC-PRB-01-OP01-006a", "Otama|PRB01|OP01-006|foil"},
		// The second volume's reprint, and its foil
		{dashGame, "One Piece - Premium Booster 02 - Curly.Dadan (Uncommon) - OP02-005", "Default Title", "OPSC-PRB02-OP02-005", "Curly.Dadan|PRB02|OP02-005|nonfoil"},
		{dashGame, "One Piece - Premium Booster 02 - Curly.Dadan (Uncommon) - OP02-005a", "Default Title", "OPSC-PRB02-OP02-005a", "Curly.Dadan|PRB02|OP02-005|foil"},
		{dashGame, "One Piece - Premium Booster - Air Door (Uncommon) - PRB-01-OP03-094", "Default Title", "OPSC-PRB-01-OP03-094", "Air Door|PRB01|OP03-094|nonfoil"},
		{bracketGame, "DON!! Card (Boa Hancock) [Extra Booster: One Piece Heroines Edition]", "Near Mint Foil", "EB03-BOA-EN-FO-1", "[EB03] DON!! Card|foil"},
		// The one record is not the errata's
		{bracketGame, "Monkey.D.Luffy (Errata) (P-001) [One Piece Promotion Cards]", "Near Mint Foil", "", ""},
	})
	// The volume's own cards have an alternate art instead
	var own []string
	for _, number := range []string{"PRB02-003", "PRB02-003a"} {
		l, _ := dashGame(b.Game, product{Title: "One Piece - Premium Booster 02 - Lucky.Roux (Rare) - " + number}, variant{Title: "Default Title"})
		cardID, err := matchGame(b, l)
		if err != nil {
			t.Fatalf("%s: %v", number, err)
		}
		own = append(own, cardID)
	}
	if own[0] == own[1] {
		t.Errorf("PRB02-003a and its plain card are both %s", own[0])
	}
	// A DON!! card told by neither a number nor its wording is a card all the same
	l, _ := bracketGame(b.Game, product{Title: "DON!! Card (Gold) [Royal Blood]"}, variant{Title: "Near Mint"})
	_, err := matchGame(b, l)
	if err == nil || errors.Is(err, matcher.ErrUnsupported) {
		t.Errorf("a DON!! card: got %v, want an error to log", err)
	}
}

func TestPokemon(t *testing.T) {
	b := gametest.Backend(t, matcher.GamePokemon)
	testGame(t, b, []gameCase{
		{bracketGame, "Weavile (134/193) [Scarlet & Violet: Paldea Evolved]", "Near Mint Reverse Holofoil", "", "Weavile|PAL|134|reverseholofoil"},
		// A gallery the datastore files apart
		{bracketGame, "Bibarel (GG25/GG70) [Sword & Shield: Crown Zenith]", "NM Saint John Holofoil", "CRZ-GG25-EN-HF-3", "Bibarel|CRZ-GG|GG25|holofoil"},
		{pairGame, "Melony [ASR:TG - TG26/TG30]", "Near Mint / English / Holofoil", "", "Melony|ASR-TG|TG26|holofoil"},
		{pairGame, "Dark Ariados [RR - 30/109]", "Near Mint / English / Reverse Holofoil", "", "Dark Ariados|RR-1428|30|reverseholofoil"},
		{pairGame, "Rapid Strike Urshifu V [BST - 152/163]", "Near Mint / English / Holofoil", "", "Rapid Strike Urshifu V|BST-2765|152|holofoil"},
		{codeGame, "Mew (011/025) (CLB)", "Near Mint - Holofoil", "5236111", "Mew|CEL|011|holofoil"},
		{codeGame, "Rapid Strike Urshifu V (Full Art) (152/163) (SWSH05)", "Near Mint - Holofoil", "4816694", "Rapid Strike Urshifu V|BST-2765|152|holofoil"},
		{companionGame, "Dudunsparce - Poke Ball Pattern (80)", "Holofoil / Near Mint", "cc-sv8pt5-dudunsparce-80-pokeballpattern-nm-f", "Dudunsparce|PRE|080|holofoil"},
		// Stamped cards are printings of their own at the set card's number
		{bracketGame, "Sandaconda (082/163) (EB Games Exclusive) [Sword & Shield: Battle Styles]", "Near Mint Holofoil", "SWSH5-082/163-EB-EN-HF-1", "Sandaconda|MCAP|082|holofoil"},
		{bracketGame, "Oricorio (46/145) (League Promo) [Sun & Moon: Guardians Rising]", "Lightly Played Reverse Holofoil", "", "Oricorio|PR-1539|046|reverseholofoil"},
		{bracketGame, "Dedenne (078/189) (Thank You Promo) [Sword & Shield: Darkness Ablaze]", "Lightly Played Reverse Holofoil", "", "Dedenne|PR-1539|078|reverseholofoil"},
		{bracketGame, "Rare Candy (142/168) (League Promo) [Sun & Moon: Celestial Storm]", "Near Mint Reverse Holofoil", "", "Rare Candy|PR-1539|142|reverseholofoil"},
		{dashGame, "Pokemon - Scarlet & Violet - Paldea Evolved - Mankey - 106/193 - (Cosmic Holo)", "NM", "PKMSCSV2-106-COSMIC-NM", "Mankey|MCAP|106|holofoil"},
		{bracketGame, "Hau (120/149) (Pikachu Stamp #42) [Battle Academy 2020]", "LP+ Fredericton", "BAC20-120/149-PIKA42-EN-NH-4", "Hau|BTA|120|nonfoil"},
		// A bracket ahead of the name
		{dashGame, "Pokemon - Sun & Moon - Guardians Rising - (Reverse Holo) - Gligar - 67/145", "Default Title", "PKMSCGR-067R", "Gligar|SM02|67|reverseholofoil"},
		{dashGame, "Pokemon - Black & White - Boundaries Crossed (Reverse Holo) - Rocky Helmet 133/149", "Default Title", "BCR133", "Rocky Helmet|BCR|133|reverseholofoil"},
		{dashGame, "Pokemon - Trick or Trade (2023) - Duskull - 069/185", "Default Title", "PKMSC-TOT23-005", "Duskull|TTBB23|069|nonfoil"},
		// A mega evolution of the XY sets, spelled as the later ones are
		{dashGame, "Pokemon - XY - Flashfire - Mega Charizard EX - 13/106", "PL", "PKMXYFF13-PL", "M Charizard EX|FLF|13|holofoil"},
		// A reprint keeping the number of the card it celebrates
		{companionGame, "Garchomp C Lv.X (145)", "Holofoil / Near Mint", "cc-cel25c-garchompclvx-145-nm-f", "Garchomp C LV.X|CCC|145|holofoil"},
		// A code nobody knows is no reason to price another set's card
		{companionGame, "Garchomp C Lv.X (145)", "Holofoil / Near Mint", "cc-zz9-garchompclvx-145-nm-f", ""},
		// A pattern is sold in one finish, which the shop calls a reverse holo
		{dashGame, "Pokemon - Scarlet & Violet - Prismatic Evolutions - Exeggcute - 001/131 - (Reverse Holo Poke Ball)", "NM", "", "Exeggcute|PRE|001|holofoil"},
		// The set's own card, beside a stamped copy numbered "002"
		{bracketGame, "Basic Fire Energy - 002 [Mega Evolution Energies]", "LP+ Fredericton", "MEE-2-EN-NH-4", "Basic Fire Energy|MEE|2|nonfoil"},
		// Wild Force was printed in Japanese alone
		{dashGame, "Pokemon - Wild Force - Cottonee - 007/071", "Default Title", "POKJPSC-23651", ""},
		// The set's logo is on every reverse holo of the later EX sets
		{bracketGame, "Kingdra (10/110) (Delta Species) (Stamped) [EX: Holon Phantoms]", "Near Mint Reverse Holofoil", "", "Kingdra|HP|10|reverseholofoil"},
		// A number between the brackets, and none
		{bracketGame, "Unown [I] - 37/123 [DP Mysterious Treasures]", "Lightly Played Reverse Holofoil", "", "Unown [I]|MT|37|reverseholofoil"},
		{bracketGame, "Snorlax [Trading Card Game Classic]", "Near Mint Holofoil", "", "Snorlax|CL-23323|016|holofoil"},
		// A bracket ahead of the edition words the card: the staff's copy is the holo
		{bracketGame, "Lunatone - 4 [Staff] [ME: Mega Evolution Promo] - Holofoil", "Near Mint Holofoil", "PKM-MMEP-004-H-DHFPIACNYA-1", "Lunatone|MEP|004|holofoil"},
		{bracketGame, "Grass Energy (2019 Unnumbered) [Sun & Moon: Team Up]", "Near Mint Reverse Holofoil", "", "[SM9] Grass Energy|reverseholofoil"},
		// The set's Fire Energy has a number
		{bracketGame, "Fire Energy (2005 Unnumbered) [EX: Ruby & Sapphire]", "Damaged", "", ""},
		// pokemontcg.io's codes
		{companionGame, "Charizard Ex (11)", "Holofoil / Good", "cc-g1-charizardex-11-g-f", "Charizard EX|GEN|11|holofoil"},
		{companionGame, "Venusaur (15)", "Holofoil / Poor", "cc-base1-venusaur-15-po-f", "Venusaur|BS|015|holofoil"},
		// The secret cards counted in the set's size
		{dashGame, "Pokemon - Mega Evolution - Phantasmal Flames - Krookodile - 066/132", "Default Title", "POKSC-ME2-066", "Krookodile|PFL|066|nonfoil"},
	})
	// Japanese and Chinese sets Total Cards names in English
	for _, title := range []string{
		"Pokemon - Mega Evolution - Abyss Eye - Manectric - 023/081",
		"Pokemon - CSV9: Stellar Crystal - Koraidon - 112/208",
		"Pokemon - M-P Promos - Scorbunny - 123/M-P",
	} {
		l, _ := dashGame(b.Game, product{Title: title}, variant{Title: "Default Title"})
		if !l.foreign {
			t.Errorf("%s: read as English", title)
		}
	}
}

func TestRiftbound(t *testing.T) {
	testGame(t, gametest.Backend(t, matcher.GameRiftbound), []gameCase{
		{bracketGame, "Yasuo - Windrider (Alternate Art) (205a/298) [Origins] Foil", "Near Mint", "RIF-O-205a/298-F-XJPP5CAEEU-1", "Yasuo|OGN|205a|foil"},
		{companionGame, "Needlessly Large Yordle (55)", "Foil / Near Mint", "cc-spf-needlesslylargeyordle-55-nm-f", "Needlessly Large Yordle|SFD|55|foil"},
		{dashGame, "Riftbound: League of Legends TCG - Spiritforged - Against the Odds - 001/221", "Default Title", "RIFT-SFD-001-866723", "Against the Odds|SFD|1|nonfoil"},
		// The one promo of its name, and one of several
		{bracketGame, "Final Spark [Organized Play Promos]", "Near Mint Foil", "", "Final Spark|OPP|22|foil"},
		{bracketGame, "Annie - Stubborn [Organized Play Promos]", "Near Mint Foil", "", "Annie, Stubborn|OPP|10|foil"},
		// A promo rune filed in the set it is of
		{bracketGame, "Order Rune (214b/298) [Riftbound Organized Play Promotional Cards] Foil", "Near Mint", "RIF-ROPPC-214b/298-F-AG1GF5HKHG-1", "Order Rune|OGN|214b|foil"},
		{bracketGame, "Calm Rune [Organized Play Promos]", "Near Mint Foil", "", ""},
	})
}

func TestYuGiOh(t *testing.T) {
	b := gametest.Backend(t, matcher.GameYuGiOh)
	testGame(t, b, []gameCase{
		{bracketGame, "Dissolverock (25th Anniversary) [LOB-EN031] Common", "LP+ Fredericton Unlimited", "LOB-EN031-25TH-EN-UL-4", "Dissolverock|LOB-EN-23050|LOB-EN031|unlimited"},
		{dashGame, "Yu-Gi-Oh! - Legendary Collection: 25th Anniversary Edition - Obelisk the Tormentor (Ultra Rare) LC01-25-EN001", "NM", "YGOSC-LC01-25-EN001-NM", "Obelisk the Tormentor|LC01-22895|LC01-EN001|limited"},
		// Other sets share more words with these editions, but not the number
		{dashGame, "Yu-Gi-Oh! - Yu-Gi-Oh! ARC-V Volume 1 promotional card - Odd-Eyes Phantom Dragon (Ultra Rare) YA01-EN001", "Default Title", "YGOSC-YA01-EN001-UR", "Odd-Eyes Phantom Dragon|YA01|YA01-EN001|limited"},
		{dashGame, "Yu-Gi-Oh! - 2014 Mega-Tins - Brotherhood of the Fire Fist - Tiger King (Platinum Secret Rare) CT11-EN001", "NM", "YGOSC-CT11-EN001-PS-NM", "Brotherhood of the Fire Fist - Tiger King|CT11|CT11-EN001|limited"},
		// Sold in two print runs, neither named
		{dashGame, "Yu-Gi-Oh! - Primal Origin - Gazer Shark - 6/99", "Default Title", "YGOPO6", ""},
		// The pack words its shatterfoils alone
		{dashGame, "Yu-Gi-Oh! - Battle Pack 3 - Lord Poison - 9/237", "Default Title", "YGOSC3BP9", "Lord Poison|BP03|BP03-EN009|1stedition"},
		{dashGame, "Yu-Gi-Oh! - Retro Pack 2 (2025) - Gravity Bind (Common) RP02-EN018", "Default Title", "", "Gravity Bind|RP02-24352|RP02-EN018|unlimited"},
		// A reprint has the first print's numbers, and is told by the title or the SKU
		{bracketGame, "Cross Porter [LODT-EN002] Common", "Lightly Played Unlimited", "LODT-EN002-1ST-EN-UL-3", "Cross Porter|LODT|LODT-EN002|unlimited"},
		{bracketGame, "Cross Porter (25th Anniversary) [LODT-EN002] Common", "Lightly Played Unlimited", "LODT-EN002-REPRINT-EN-UL-3", "Cross Porter|LODT-23579|LODT-EN002|unlimited"},
		{bracketGame, "Alligator's Sword [LDK2-ENJ08] Common", "LP+ Fredericton Unlimited", "LDK2-ENJ08-REPRINT-EN-UL-4", "Alligator's Sword|LDK2-23469|LDK2-ENJ08|unlimited"},
		{companionGame, "Chaos Space (CR) (TOCH-EN009)", "1st Edition / Near Mint", "cc-toch-chaosspacecr-009-nm-1st", "Chaos Space|TOCH|TOCH-EN009|1stedition"},
		// A colour closes the number, and is no part of a name
		{dashGame, "Yu-Gi-Oh! - Legendary Duelists: Season 2 - Blue-Eyes Spirit Dragon (Ultra Rare) LDS2-EN020-Blue", "Default Title", "YGOSCLDS2-EN020-Blue", "Blue-Eyes Spirit Dragon|LDS2|LDS2-EN020|1stedition"},
		{dashGame, "Yu-Gi-Oh! - Justice Hunters - Lollipo☆Yummy (Ultra Rare) JUSH-EN018", "Default Title", "YGOSC-JUSH-EN018", "LollipoYummy|JUSH|JUSH-EN018|1stedition"},
		{dashGame, "Yu-Gi-Oh! - Hidden Summoners - Rebirth of Nephthys (Super Rare) DBHS-009", "Default Title", "YGOSCDBHS-009", "Rebirth of Nephthys|HISU|HISU-EN009|1stedition"},
		// A token with no number, in a set the title leaves out
		{bracketGame, "Field Center Token: Number F0: Utopic Future Zexal (Duelist's Advance) Promo", "Near Mint 1st Edition", "DUAD-UNDEFINED-EN-1E-1", "[TKN] Field Center Token: Number F0: Utopic Future Zexal|1stedition"},
		// Printed in one run, which the shop calls by the other's name
		{dashGame, "Yu-Gi-Oh! - Collectible Tins 2009 Wave 1 - Power Tool Dragon (Secret Rare) CT06-EN001", "Unlimited / EX", "", "Power Tool Dragon|CT06|CT06-EN001|limited"},
		// and never a first edition
		{dashGame, "Yu-Gi-Oh! - Hidden Arsenal - Flamvell Dragnov (Super Rare) HA01-EN007", "First Edition / LP", "", ""},
	})

	// Kingdom of the Titans closes a handle with TCGplayer's id, which tells
	// an abbreviated rarity
	storm := product{Title: "Storm Shooter (UTR) [CDIP - CDIP-EN032]", Handle: "storm-shooter-utr-cdip-cdip-en032-58585"}
	l, _ := pairGame(b.Game, storm, variant{Title: "Lightly Played / English / 1st Edition"})
	cardID, err := matchGame(b, l)
	co, _ := b.GetUUID(cardID)
	if err != nil || b.RarityLabel(co.Rarity) != "Ultimate Rare" {
		t.Errorf("%s: got %v (%v)", storm.Title, co, err)
	}

	// One number in several rarities
	seen := map[string]string{}
	for _, title := range []string{
		"Solemn Strike (Quarter Century Secret Rare) [RA02-EN079] Quarter Century Secret Rare",
		"Solemn Strike (UR) [RA02-EN079] Ultra Rare",
	} {
		l, _ := bracketGame(b.Game, product{Title: title}, variant{Title: "Near Mint 1st Edition"})
		cardID, err := matchGame(b, l)
		if err != nil || seen[cardID] != "" {
			t.Errorf("%s: got %q (%v), already %q", title, cardID, err, seen[cardID])
		}
		seen[cardID] = title
	}
}

// TestVendorGame reads Stomping Grounds, whose pictures are named by TCGplayer
// id.
func TestVendorGame(t *testing.T) {
	for _, tc := range []struct {
		game                               matcher.Game
		title, vendor, variant, sku, image string
		want                               string
	}{
		{matcher.GameFleshAndBlood, "Mask of Momentum [WTR079-L] (Welcome to Rathe)  Alpha Print Cold Foil", "Flesh And Blood", "Near Mint Alpha Print Cold Foil", "WTR079-L-EN-APCF-1", "225110", "Mask of Momentum|WTR|WTR079|1steditioncoldfoil"},
		{matcher.GameFleshAndBlood, "Proclaim Vengeance - GEM018 (GEM018) - GEM Pack 1", "GEM Pack 1", "Near Mint", "FAB-GEM018-N-VR2UDVVMZI-1", "614971", "Proclaim Vengeance|GEM|GEM018|nonfoil"},
		// A mistyped number
		{matcher.GameFleshAndBlood, "Ghost Protocol: Mainframe [PEN046] (Compendium of Rathe)", "Flesh And Blood", "Near Mint", "PEN046-GPM-EN-REG-1", "675365", "Ghost Protocol: Mainframe|PEN|PEN063|nonfoil"},
		{matcher.GameLorcana, "Stitch - Carefree Snowboarder (Epic) (2077/204) [Winterspell]", "Disney", "Near Mint Holofoil", "WINT-2077/204-EN-HF-1", "675380", "Stitch - Carefree Snowboarder|11|207|holofoil"},
		{matcher.GameOnePiece, "Kaido [Awakening of the New Era]", "Bandai", "Near Mint Foil", "OP05-OP01-118-EN-FO-1", "527045", "Kaido|OP05|OP05-118|foil"},
		{matcher.GamePokemon, "Nidoran (57/64) (Female) [Jungle Unlimited]", "Pokémon", "Near Mint", "BASE2-57/64-UNL-EN-NH-1", "45160", "Nidoran F|JU|57|unlimited"},
		{matcher.GameRiftbound, "Lillia - Protector of Dreams (Alternate Art) (058a/219) - Unleashed Foil", "Unleashed", "Near Mint", "RIF-U-058a/219-F-XNRSSQNYY5-1", "", "Lillia|UNL|58a|foil"},
	} {
		t.Run(string(tc.game)+"/"+tc.title, func(t *testing.T) {
			b := gametest.Backend(t, tc.game)
			p := product{Title: tc.title, Vendor: tc.vendor}
			p.Image.URL = "https://cdn.shopify.com/s/files/1/0592/files/" + tc.image + ".jpg?v=1"
			s := &Shopify{backend: b, store: store{readGame: vendorGame}}
			l, ok := s.read(p, variant{Title: tc.variant, SKU: tc.sku})
			if !ok {
				t.Fatal("unread")
			}
			cardID, err := s.match(l)
			if err != nil {
				t.Fatal(err)
			}
			co, err := b.GetUUID(cardID)
			if err != nil || co.String() != tc.want {
				t.Errorf("got %s, want %s", co, tc.want)
			}
		})
	}
	for _, title := range []string{"Chinese Miss Fortune - Bounty Hunter (Signature) (309*/298) - Origins Foil", "(Japanese) Pikachu (197) [Scarlet & Violet: Black Star Promos]"} {
		l, ok := vendorGame(matcher.GameRiftbound, product{Title: title, Vendor: "Origins"}, variant{Title: "Near Mint"})
		if ok && !l.foreign {
			t.Errorf("%s: read as English", title)
		}
	}
}

// TestSkuGame reads Hobbiesville, whose SKUs hold TCGplayer's id.
func TestSkuGame(t *testing.T) {
	for _, tc := range []struct {
		game                    matcher.Game
		title, vendor, sku, tag string
		want                    string
	}{
		{matcher.GamePokemon, "Silvally GX (Secret) (119/111) - Holofoil - Secret Rare", "SM - Crimson Invasion", "PKM-CIN-119-HF-SR-149141-1", "", "Silvally GX|SM04|119|holofoil"},
		{matcher.GameOnePiece, "Thousand Sunny (Pirate Foil) (ST14-017) - Premium Booster -The Best- Vol. 2 Foil", "Premium Booster -The Best- Vol. 2", "ONE-ST14-017-C-F-656251-1", "", "Thousand Sunny|PRB02|ST14-017|foil"},
		{matcher.GameOnePiece, "DON!! Card - Super Pre-Release Starter Deck 1: Straw Hat Crew", "Super Pre-Release Starter Deck 1: Straw Hat Crew", "ONE-DON!!-NF-434340-1", "", "[ST-01-PRE] DON!! Card|nonfoil"},
		{matcher.GameRiftbound, "Mel - Soul's Reflection (151/166) - Vendetta Foil", "Vendetta", "RIF-VEN-151-706112-1", "", "Soul's Reflection|VEN|151|foil"},
		{matcher.GameLorcana, "Tootles - Lost Boy (76/204) - Azurite Sea", "Azurite Sea", "LOR-AS-076-NF-588068-1", "", "Tootles - Lost Boy|6|76|nonfoil"},
		// The number stands in brackets, or between dashes
		{matcher.GameYuGiOh, "Cyber End Dragon (CRV-EN036) Ultra Rare  1st Edition", "Cybernetic Revolution", "YGO-CRV-EN036-UR-24510-1", "", "Cyber End Dragon|CRV|CRV-EN036|1stedition"},
		{matcher.GameYuGiOh, "Crimson Gaia - RA05-EN070 Super Rare 1st Edition", "Rarity Collection 5", "YGO-RA05-EN070-SR-687121-1", "", "Crimson Gaia|RA05|RA05-EN070|1stedition"},
		// The tag has the whole finish
		{matcher.GameFleshAndBlood, "Blazing Aether (ARC118) - Arcane Rising Unlimited Edition", "Arcane Rising", "FAB-ARC118-UEN-225806-1", "Finish_Unlimited Edition Normal", "Blazing Aether|ARC|ARC118|unlimitededitionnormal"},
		{matcher.GameFleshAndBlood, "Aether Ashwing // Ash (UPR042//UPR043) - Uprising", "Uprising", "FAB-UPR042//UPR043-N-275840-1", "Finish_Normal", "Aether Ashwing // Ash|UPR|UPR042//UPR043|nonfoil"},
		// A token the title does not call one
		{matcher.GameGundam, "Hy-Gogg (T-013) (T-013) -", "Steel Requiem", "GUN-SR-T-013-N-673532-1", "", "Hy-Gogg Token|GD03|T-013|nonfoil"},
	} {
		t.Run(string(tc.game)+"/"+tc.title, func(t *testing.T) {
			b := gametest.Backend(t, tc.game)
			s := &Shopify{backend: b, store: store{readGame: skuGame}}
			l, ok := s.read(product{Title: tc.title, Vendor: tc.vendor, Tags: []string{tc.tag}}, variant{Title: "Near Mint", SKU: tc.sku})
			if !ok {
				t.Fatal("unread")
			}
			cardID, err := s.match(l)
			if err != nil {
				t.Fatal(err)
			}
			co, err := b.GetUUID(cardID)
			if err != nil || co.String() != tc.want {
				t.Errorf("got %s, want %s", co, tc.want)
			}
		})
	}
	// The foil the tag calls "Normal", and a nonfoil with an old address
	for handle, want := range map[string]string{
		"inflame-uprising-rainbow-foil":           "rainbow foil",
		"hyper-driver-red-dynasty-cold-foil-1":    "cold foil",
		"heat-wave-uprising-cold-foil-pre-order":  "Normal",
		"aether-ashwing-ash-uprising":             "Normal",
		"scar-for-a-scar-red-welcome-to-rathe-12": "Normal",
	} {
		l, _ := skuGame(matcher.GameFleshAndBlood, product{Title: "Inflame (UPR097) - Uprising", Handle: handle, Tags: []string{"Finish_Normal"}}, variant{})
		if l.finish != want {
			t.Errorf("%s: got %q, want %q", handle, l.finish, want)
		}
	}
	silent, _ := skuGame(matcher.GamePokemon, product{Title: "Weedle (115/144) - Common", Handle: "weedle-115-144-common-reverse-holofoil"}, variant{})
	if silent.finish != "reverse holofoil" {
		t.Errorf("Weedle: got %q", silent.finish)
	}
	l, _ := skuGame(matcher.GamePokemon, product{Title: "Mew ex - 205/165 - SV2a Pokemon Card 151 Holofoil"}, variant{SKU: "PKMJP-SV2a-205-HF-577147-1"})
	if !l.foreign {
		t.Error("a Japanese card was read as English")
	}
}
