package sealedname

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// bracketRe matches the card a product is pictured with.
var bracketRe = regexp.MustCompile(`\[(.+?)\]`)

// backend is a game holding the named products, each under its name as
// uuid. A product is listed as "CODE|Set|Product".
func backend(game matcher.Game, products ...string) *matcher.Backend {
	b := &matcher.Backend{
		Game:           game,
		UUIDs:          map[string]*matcher.CardObject{},
		CanonicalNames: map[string]string{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets:           map[string]*matcher.Set{},
	}
	for _, line := range products {
		part := strings.Split(line, "|")
		b.Sets[part[0]] = &matcher.Set{Name: part[1], Code: part[0]}
		b.AddSealed(part[2], part[2], part[0], "", nil)
		for _, card := range bracketRe.FindAllStringSubmatch(part[2], -1) {
			b.CanonicalNames[matcher.Normalize(card[1])] = card[1]
		}
	}
	b.SortSealed()
	b.IndexSets()
	return b
}

func TestFind(t *testing.T) {
	type listing struct{ title, want, reason string }
	for _, test := range []struct {
		game     matcher.Game
		products []string
		listings []listing
	}{
		{matcher.GameMagic, []string{
			"HOB|The Hobbit|The Hobbit Play Booster Pack",
			"HOB|The Hobbit|The Hobbit Play Pack",
			"HOB|The Hobbit|The Hobbit Play Booster Box",
			"HOB|The Hobbit|The Hobbit Play Booster Box Case",
			"DSK|Duskmourn: House of Horror|Duskmourn: House of Horror Bundle",
			"DSC|Duskmourn: House of Horror Commander|Duskmourn: House of Horror Commander Deck Death Toll",
			"2XM|Double Masters|Double Masters Draft Booster Pack",
			"2X2|Double Masters 2022|Double Masters 2022 Collector Booster Pack",
			"ZNR|Zendikar Rising|Zendikar Rising Draft Booster Pack",
			"ZNR|Zendikar Rising|Zendikar Rising Set Booster Pack",
			"KTK|Khans of Tarkir|Khans of Tarkir Booster Pack",
			"KTK|Khans of Tarkir|Khans of Tarkir Booster Box",
			"RAV|Ravnica|Ravnica Booster Pack",
			"MSC|Marvel Super Heroes Commander|Marvel Super Heroes Commander Deck Doom Prevails",
			"MSC|Marvel Super Heroes Commander|Marvel Super Heroes Commander Deck Doom Prevails Collector's Edition",
			"MSC|Marvel Super Heroes Commander|Marvel Super Heroes Commander Decks Set of 4",
			"MSC|Marvel Super Heroes Commander|Marvel Super Heroes Commander Decks Collector's Edition Set of 4",
			"BRC|The Brothers' War Commander|The Brothers' War Commander Deck Display",
			"WAR|War of the Spark|War of the Spark Booster Box",
			"WAR|War of the Spark|War of the Spark Japanese Booster Box",
			"DDM|Duel Decks: Jace vs. Vraska|Duel Decks: Jace vs. Vraska",
			"DDM|Duel Decks: Jace vs. Vraska|Duel Decks: Jace vs. Vraska Jace Deck",
			"CMD|Commander 2011|Commander 2011 Commander Deck Heavenly Inferno",
			"CMD|Commander 2011|Commander 2011 Commander Deck Political Puppets",
			"CMA|Commander Anthology|Commander Anthology Commander Deck Heavenly Inferno",
			"SLD|Secret Lair Drop|Secret Lair Drop Stardew Valley Life in Pelican Town",
			"SLD|Secret Lair Drop|Secret Lair Drop Stardew Valley Life in Pelican Town Foil",
			"SLD|Secret Lair Drop|Secret Lair Drop Arcade Racers",
			"SLD|Secret Lair Drop|Secret Lair Drop Arcade Racers Rainbow Foil",
			"SOS|Secrets of Strixhaven|Secrets of Strixhaven Bundle",
			"SOS|Secrets of Strixhaven|Secrets of Strixhaven 60-Card Theme Deck Eerie",
			"SOS|Secrets of Strixhaven|Secrets of Strixhaven Theme Decks Set of 2",
			"TD0|Magic Online Theme Decks|Magic Online Theme Deck Set",
			"BNG|Born of the Gods|Born of the Gods Event Deck",
			"SCD|Starter Commander Decks|Starter Commander Deck Token Triumph",
			"DDS|Duel Decks: Mind vs. Might|Duel Decks: Mind vs. Might",
			"DDS|Duel Decks: Mind vs. Might|Duel Decks: Mind vs. Might Display",
			"S99|Starter 1999|Starter 1999 Starter Game",
			"S99|Starter 1999|Starter 1999 Starter Game Display",
			"POR|Portal|Portal Booster Pack",
			"PTK|Portal Three Kingdoms|Portal Three Kingdoms Booster Pack",
			"MSH|Marvel Super Heroes|Marvel Super Heroes Scene Box Heroes United",
			"DMU|Dominaria United|Dominaria United Bundle",
			"SPM|Marvel's Spider-Man|Marvel's Spider-Man Play Booster Box",
			"SLD|Secret Lair Drop|Secret Lair Drop Culture Shocks Grixis",
			"LTR|The Lord of the Rings: Tales of Middle-earth|Tales of Middle-earth Scene Box Set of 4",
			"MSH|Marvel Super Heroes|Marvel Super Heroes Scene Box Villains Unleashed",
		}, []listing{
			{"MTG The Hobbit Play Booster Pack (EN)", "The Hobbit Play Booster Pack", ""},
			{"The Hobbit - Play Booster Display [LIMIT 1 PER ORDER]", "The Hobbit Play Booster Box", ""},
			{"MTG The Hobbit Play Booster Display Case (6) (EN)", "The Hobbit Play Booster Box Case", ""},
			{"MTG DUSKMOURN BUNDLE", "Duskmourn: House of Horror Bundle", ""},
			{"MTG Duskmourn Commander - Death Toll", "Duskmourn: House of Horror Commander Deck Death Toll", ""},
			{"Double Masters Booster Pack", "Double Masters Draft Booster Pack", ""},
			// The set named in full is not the longer one
			{"Double Masters Collector Booster Pack", "", NoMatch},
			{"Zendikar Rising Booster Pack", "", NoMatch},
			{"Khans of Tarkir Draft Booster Pack", "Khans of Tarkir Booster Pack", ""},
			{"Guilds of Ravnica Prerelease Kit", "", NoMatch},
			{"Marvel Super Heroes Commander Deck - Doom Prevails (UBR)", "Marvel Super Heroes Commander Deck Doom Prevails", ""},
			{"Marvel Super Heroes Collector Commander Deck - Doom Prevails", "Marvel Super Heroes Commander Deck Doom Prevails Collector's Edition", ""},
			{"Duel Decks (Jace vs. Vraska)", "Duel Decks: Jace vs. Vraska", ""},
			// A display is a box of several decks
			{"Duel Decks: Mind vs. Might - Box Set", "Duel Decks: Mind vs. Might", ""},
			{"MTG Duel Decks: Mind vs Might box", "Duel Decks: Mind vs. Might", ""},
			{"Duel Decks: Mind vs. Might Display", "Duel Decks: Mind vs. Might Display", ""},
			{"Marvel's Spiderman Play Booster Box", "Marvel's Spider-Man Play Booster Box", ""},
			{"Secret Lair Series: Culture Shocks Grixis", "Secret Lair Drop Culture Shocks Grixis", ""},
			{"Tales of Middle-earth Scene Boxes (Set-of-4)", "Tales of Middle-earth Scene Box Set of 4", ""},
			{"MTG Starter 1999 Starter Game 2-Player Box Set", "Starter 1999 Starter Game", ""},
			{"Portal 3 Kingdoms (English) Booster Pack", "Portal Three Kingdoms Booster Pack", ""},
			{"Marvel Super Heroes Scene Box - Villains Unleashed", "Marvel Super Heroes Scene Box Villains Unleashed", ""},
			{"Marvel Super Heroes Scene Box - Heroes United & Villains Unleashed", "", Several},
			{"**Exclusive Sale** The Hobbit Play Booster Pack", "The Hobbit Play Booster Pack", ""},
			{"Commander Deck (Political Puppets)", "Commander 2011 Commander Deck Political Puppets", ""},
			{"Commander Deck (Heavenly Inferno)", "Commander 2011 Commander Deck Heavenly Inferno", ""},
			{"Secret Lair Drop Series: Secret Lair x Stardew Valley: Life in Pelican Town (NONFOIL)", "Secret Lair Drop Stardew Valley Life in Pelican Town", ""},
			{"Secret Lair x Stardew Valley: Life in Pelican Town (Traditional Foil Edition)", "Secret Lair Drop Stardew Valley Life in Pelican Town Foil", ""},
			{"Secret Lair - Arcade Racers (Foil)", "Secret Lair Drop Arcade Racers Rainbow Foil", ""},
			{"The Hobbit Play Booster Box (Slight Box Wear)", "", Worn},
			{"The Hobbit 4 Prerelease Packs", "", Several},
			{"The Hobbit Play Booster Box (Japanese)", "", Foreign},
			{"The Hobbit Play Booster Box (FR)", "", Foreign},
			{"The Hobbit Play Booster Box (JAP)", "", Foreign},
			// The datastore has some products in another language
			{"War of the Spark booster box (JAP)", "War of the Spark Japanese Booster Box", ""},
			// A label in two languages is an English product's
			{"Khans of Tarkir (Boite / Box)", "Khans of Tarkir Booster Box", ""},
			{"Khans of Tarkir (Boite / Box) (Japanese)", "", Foreign},
			// "Deck Case" is an accessory, and a case of the set's decks
			{"The Brothers' War Commander Deck Case", "The Brothers' War Commander Deck Display", ""},
			{"Marvel Super Heroes Commander Deck Case", "Marvel Super Heroes Commander Decks Set of 4", ""},
			{"Marvel Super Heroes Commander Deck Case (Collector's Edition)", "Marvel Super Heroes Commander Decks Collector's Edition Set of 4", ""},
			{"Marvel Super Heroes Commander Deck Bundle of 4 (Collector's Edition)", "", NoMatch},
			{"The Hobbit Deck Case", "", Other},
			{"MTG Secrets of Strixhaven Theme Deck Bundle (EN)", "Secrets of Strixhaven Theme Decks Set of 2", ""},
			// Words of accessories that a product's own name has
			{"Born of the Gods Event Deck", "Born of the Gods Event Deck", ""},
			{"Starter Commander Deck - Token Triumph", "Starter Commander Deck Token Triumph", ""},
			{"The Hobbit Playmat", "", Other},
			{"The Hobbit Play Booster Box (Empty)", "", Other},
			{"The Hobbit Bundle Deck Box", "", Other},
			{"Pokemon The Hobbit Play Booster Box", "", Other},
		}},
		{matcher.GamePokemon, []string{
			"SM01|SM Base Set|Sun & Moon Booster Pack",
			"SM02|SM - Guardians Rising|Guardians Rising Booster Pack",
			"CRI|ME04: Chaos Rising|Chaos Rising Build & Battle Box",
			"CRI|ME04: Chaos Rising|Chaos Rising Build & Battle Display",
			"CRI|ME04: Chaos Rising|Chaos Rising Booster Box Case",
			"DLR|ME06: Delta Reign|Delta Reign Build & Battle Box",
			"SVI|SV01: Scarlet & Violet Base Set|Scarlet & Violet Booster Bundle",
			"SSP|SV08: Surging Sparks|Surging Sparks Booster Bundle (LGS)",
			"SSP|SV08: Surging Sparks|Surging Sparks Booster Bundle (Retail)",
			"ASC|ME: Ascended Heroes|Ascended Heroes Booster Bundle",
			"ASC|ME: Ascended Heroes|Ascended Heroes Booster Bundle Display",
			"CRI|ME04: Chaos Rising|Chaos Rising Single Pack Blister [Toxel]",
			"CRI|ME04: Chaos Rising|Chaos Rising Single Pack Blister [Zacian/Mimikyu]",
			"CRI|ME04: Chaos Rising|Chaos Rising Premium Checklane Blister [Flygon Line]",
			"PBL|ME05: Pitch Black|Pitch Black Single Pack Blister [Slowpoke]",
			"PAF|SV: Paldean Fates|Paldean Fates Booster Bundle",
			"BLK|SV: Black Bolt|Unova Poster Collection",
			"WHT|SV: White Flare|White Flare Booster Pack",
			"SWSH05|SWSH05: Battle Styles|Battle Styles Booster Pack",
			"MCAP|Miscellaneous Cards & Products|Blastoise VMAX Battle Box",
			"SM02|SM - Guardians Rising|Guardians Rising 3 Pack Blister [Turtonator]",
			"CRZ|Crown Zenith|Morpeko V-UNION Playmat Premium Collection",
			"PBL|ME05: Pitch Black|Pitch Black Premium Checklane Blister [Gengar Line]",
			"MCAP|Miscellaneous Cards & Products|Pokemon TCG: Trainer's Toolkit (2024)",
			"MCAP|Miscellaneous Cards & Products|Pokemon TCG: Trainer's Toolkit (2025)",
			"CEL|Celebrations|Celebrations Collector Chest Case",
			"SIT|SWSH12: Silver Tempest|Fall 2022 Collector Chest Case",
			"WCD2025|2025 World Championship Decks|2025 World Championship Deck: Yuyu Okita (JP Raging Bolt)",
		}, []listing{
			{"Sun & Moon: Guardians Rising - Booster Pack", "Guardians Rising Booster Pack", ""},
			{"Pokémon TCG: Sun & Moon - Booster Pack", "Sun & Moon Booster Pack", ""},
			{"Pokemon ME04 Chaos Rising Build & Battle (EN)", "Chaos Rising Build & Battle Box", ""},
			{"Pokemon ME04 Chaos Rising Build & Battle Display Box Display (EN)", "Chaos Rising Build & Battle Display", ""},
			{"Pokemon TCG Chaos Rising Booster Box Display Case (EN)", "Chaos Rising Booster Box Case", ""},
			{"Pokemon ME06 Delta Reign Build & Battle Display Box Display (EN)", "", NoMatch},
			{"Pokemon TCG: Trainer's Toolkit (2025)", "Pokemon TCG: Trainer's Toolkit (2025)", ""},
			{"Pokemon - Chaos Rising Tin (Random Tin)", "", Several},
			{"SV10.5 - Black Bolt & White Flare Unova Poster Collection", "Unova Poster Collection", ""},
			{"Blastoise VMAX Battle Box (Battle Styles)", "Blastoise VMAX Battle Box", ""},
			{"Guardians Rising 3-Booster Blister Pack - Turtonator", "Guardians Rising 3 Pack Blister [Turtonator]", ""},
			{"Crown Zenith Premium Playmat Collection - Morpeko V-UNION", "Morpeko V-UNION Playmat Premium Collection", ""},
			{"Crown Zenith Premium Playmat Collection - Morpeko V-UNION Playmat", "", Other},
			{"Crown Zenith Premium Playmat Collection - Morpeko V-UNION Playmat (EN)", "", Other},
			{"Scarlet & Violet - Booster Bundle", "Scarlet & Violet Booster Bundle", ""},
			{"Surging Sparks - Scarlet & Violet - Booster Bundle", "", NoMatch},
			{"Scarlet & Violet: Surging Sparks Booster Bundle", "", NoMatch},
			{"Pokemon ME02.5 Ascended Heroes Booster Bundle Box", "Ascended Heroes Booster Bundle", ""},
			{"Ascended Heroes Booster Bundle Metal Coin", "", Other},
			{"Pokemon ME04 Chaos Rising Checklane Blister - Toxel", "Chaos Rising Single Pack Blister [Toxel]", ""},
			// A set has a blister of each of several cards
			{"Pokemon TCG ME04 Chaos Rising Checklane Blister (EN)", "", NoMatch},
			{"Pokemon ME05 Pitch Black Checklane Blister", "", NoMatch},
			{"Pitch Black Checklane Blister Pack", "", NoMatch},
			{"Chaos Rising Checklane Blister Pack [Toxel]", "Chaos Rising Single Pack Blister [Toxel]", ""},
			{"Paldean Fates 24 Pack Bundle", "", NoMatch},
			{"Paldean Fates 24 Pack Booster Bundle", "", NoMatch},
			{"Paldean Fates 6-Pack Booster Bundle", "Paldean Fates Booster Bundle", ""},
			{"Pokemon - Chaos Rising - Build and Battle Kit", "Chaos Rising Build & Battle Box", ""},
			{"Chaos Rising Build & Battle Kit", "Chaos Rising Build & Battle Box", ""},
			{"Guardians Rising 3-Pack Blister Booster [Turtonator]", "Guardians Rising 3 Pack Blister [Turtonator]", ""},
			{"White Flare Booster Packs (Black Bolt & White Flare)", "White Flare Booster Pack", ""},
			// A respelling keeps the season, the language and the wear
			{"Fall 2022 Collector Chest Tin Case (Dialga/Palkia)", "Fall 2022 Collector Chest Case", ""},
			{"Collector Chest Tin Case - Fall 2024", "", NoMatch},
			{"Fall 2022 Collector Chest Tin Case (Dialga/Palkia) [JAP]", "", Foreign},
			{"Fall 2022 Collector Chest Tin Case (Dialga/Palkia) (Box Damage)", "", Worn},
			{"2025 World Championship JP Raging Bolt Deck", "2025 World Championship Deck: Yuyu Okita (JP Raging Bolt)", ""},
			{"2025 World Championship JP Raging Bolt Deck (Damaged)", "", Worn},
		}},
		{matcher.GameOnePiece, []string{
			"OP18|The Dominance of God|The Dominance of God Booster Box",
			"OP17|The World's Strongest Warriors|The World's Strongest Warriors Booster Box",
			"PRB01|Premium Booster -The Best-|Premium Booster - Booster Box",
			"PRB02|Premium Booster -The Best- Vol. 2|Premium Booster Vol. 2 - Booster Box",
			"OP-PR|One Piece Promotion Cards|One Piece Tin Pack Set Vol. 1 -Monkey.D.Luffy-",
			"ST-33|Starter Deck 33 BLUE Kuzan|Starter Deck 33: BLUE Kuzan",
			"ST-33|Starter Deck 33 BLUE Kuzan|Starter Deck 33: BLUE Kuzan Display",
		}, []listing{
			{"One Piece CG OP-18 Booster Display Box (EN)", "The Dominance of God Booster Box", ""},
			{"One Piece CG ST-33 Blue Kuzan Starter Deck (EN)", "Starter Deck 33: BLUE Kuzan", ""},
			{"One Piece PRB-02 Premium Booster Box - English", "Premium Booster Vol. 2 - Booster Box", ""},
			{"One Piece CG OP-19 Booster Box", "", NoMatch},
			{"One Piece [TS-01] Tin Pack Set Vol. 01 -Monkey.D.Luffy-", "One Piece Tin Pack Set Vol. 1 -Monkey.D.Luffy-", ""},
			{"One Piece [TS-03] Tin Pack Set Vol. 3 -Monkey.D.Luffy 1-", "", NoMatch},
		}},
		{matcher.GameRiftbound, []string{
			"RAD|Radiance|Radiance - Vault Bundle",
			"RAD|Radiance|Radiance - Booster Display",
			"VEN|Vendetta|Vendetta - Showdown Decks: Zed vs Shen",
			"OGS|Proving Grounds|Origins - Proving Grounds Box Set",
		}, []listing{
			{"Riftbound League of Legends Proving Grounds", "Origins - Proving Grounds Box Set", ""},
			{"Riftbound Radiance Vault", "Radiance - Vault Bundle", ""},
			{"Riftbound Radiance Booster Box", "Radiance - Booster Display", ""},
			{"Riftbound TCG Vendetta - Champion Deck: Zed VS Shen", "Vendetta - Showdown Decks: Zed vs Shen", ""},
		}},
		{matcher.GamePalworld, []string{
			"PB01|Dawn of Palpagos|Dawn of Palpagos Booster Box",
			"PB01|Dawn of Palpagos|Dawn of Palpagos Booster Box (2nd Edition)",
		}, []listing{
			{"Dawn of Palpagos - Booster Box (Palworld OCG) (1st Edition)", "Dawn of Palpagos Booster Box", ""},
			{"Dawn of Palpagos - Booster Box (Palworld OCG) (2nd Edition)", "Dawn of Palpagos Booster Box (2nd Edition)", ""},
		}},
		{matcher.GameLorcana, []string{
			"12|Wilds Unknown|Disney Lorcana: Wilds Unknown 2-Player Starter Set",
			"12|Wilds Unknown|Disney Lorcana: Wilds Unknown 2-Player Starter Set Display",
		}, []listing{
			{"Disney Lorcana Two-Player Starter Deck - Elastigirl / Buzz Lightyear", "Disney Lorcana: Wilds Unknown 2-Player Starter Set", ""},
			{"Disney Lorcana Two-Player Starter Deck Display - Elastigirl / Buzz Lightyear", "Disney Lorcana: Wilds Unknown 2-Player Starter Set Display", ""},
			{"Disney Lorcana Buzz Lightyear & Elastigirl Playmat", "", Other},
		}},
		{matcher.GameGundam, []string{
			"SC01|Deck Build Box Freedom Ascension|Freedom Ascension Deck Build Box",
			"GCG-PR|Gundam Promotional Cards|Premium Card Collection GUNDAM ASSEMBLE - Mobile Suit Gundam: GQuuuuuuX- [PC02A]",
			"GCG-PR|Gundam Promotional Cards|Premium Card Collection GUNDAM ASSEMBLE Display - Mobile Suit Gundam: GQuuuuuuX- [PC02A]",
		}, []listing{
			{"Gundam TCG: Freedom Ascension Deck Build Box (SC-01)", "Freedom Ascension Deck Build Box", ""},
			{"Gundam Card Game - Gundam Assemble Set - PC-02A - Mobile Suit Gundam GQuuuuuuX", "Premium Card Collection GUNDAM ASSEMBLE - Mobile Suit Gundam: GQuuuuuuX- [PC02A]", ""},
			{"Gundam Card Game - Gundam Assemble Set - PC-02A - Mobile Suit Gundam GQuuuuuuX Display", "Premium Card Collection GUNDAM ASSEMBLE Display - Mobile Suit Gundam: GQuuuuuuX- [PC02A]", ""},
			{"Gundam Assemble: Mobile Suit Gundam GQuuuuuuX Unit Set", "", Other},
		}},
		{matcher.GameYuGiOh, []string{
			"MAMO|Magnificent Monsters|Magnificent Monsters Box",
			"MAMO|Magnificent Monsters|Magnificent Monsters Display",
		}, []listing{
			{"YuGiOh! Magnificent Monsters (MAMO) Box", "Magnificent Monsters Box", ""},
			{"Yu-Gi-Oh! Magnificent Monsters 10-Box Display", "Magnificent Monsters Display", ""},
		}},
		{matcher.GameFleshAndBlood, []string{
			"SA1|Silver Age Chapter 1|Silver Age Chapter 1 Deck - Bravo, Flattering Showman (Guardian)",
			"MON|Monarch|Monarch Booster Box [1st Edition]",
			"MON|Monarch|Monarch Booster Box [Unlimited Edition]",
		}, []listing{
			{"Flesh & Blood - Silver Age Deck - Chapter 1 - Bravo", "Silver Age Chapter 1 Deck - Bravo, Flattering Showman (Guardian)", ""},
			{"Monarch - Booster Box (First Edition)", "Monarch Booster Box [1st Edition]", ""},
		}},
	} {
		finder := New(backend(test.game, test.products...))
		for _, l := range test.listings {
			uuid, reason := finder.Find(l.title, "", 10)
			if uuid != l.want || reason != l.reason {
				t.Errorf("%s: got %q (%s), want %q (%s)", l.title, uuid, reason, l.want, l.reason)
			}
		}
	}
}

// TestFindRefuses keeps the resolver from passing over what tells a title from
// the product it finds.
func TestFindRefuses(t *testing.T) {
	yugioh := New(backend(matcher.GameYuGiOh,
		"YAP1|Anniversary Pack|Anniversary Pack",
		"PSV|Pharaoh's Servant|Pharaoh's Servant - Booster Pack [1st Edition]",
		"RATE|Raging Tempest|Raging Tempest Booster Pack",
		"HA06|Hidden Arsenal 6: Omega Xyz|Hidden Arsenal 6: Omega Xyz - Booster Pack [1st Edition]",
		"YS17|Starter Deck: Link Strike|Link Strike Starter Deck",
		"LOB|Legend of Blue Eyes|Legend of Blue Eyes Booster Box [1st Edition]",
		"LOB|Legend of Blue Eyes|Legend of Blue Eyes Booster Box [Unlimited Edition]",
		"IGAS|Ignition Assault|Ignition Assault Booster Box [Unlimited Edition]"))
	for title, want := range map[string]string{
		"Raging Tempest 1st Edition Booster Pack":                "Raging Tempest Booster Pack",
		"Raging Tempest Booster Pack (10 Packs)":                 "",
		"Raging Tempest Booster Pack (1 Pack)":                   "Raging Tempest Booster Pack",
		"Raging Tempest Booster Pack (2 Packs)":                  "",
		"Hidden Arsenal 6: Omega Xyz First Edition Booster Pack": "Hidden Arsenal 6: Omega Xyz - Booster Pack [1st Edition]",
		"Legend of Blue Eyes First Edition Booster Box":          "Legend of Blue Eyes Booster Box [1st Edition]",
		"Legend of Blue Eyes Unlimited Edition Booster Box":      "Legend of Blue Eyes Booster Box [Unlimited Edition]",
		"Ignition Assault First Edition Booster Box":             "",
		"Raging Tempest: Special Edition Pack":                   "",
		"25th Anniversary: Pharaoh's Servant Booster Pack":       "",
		"Hidden Arsenal #6 Omega XYZ Unlimited Booster Pack":     "",
		"Hidden Arsenal 6: Omega Xyz 1st Edition Booster Pack":   "Hidden Arsenal 6: Omega Xyz - Booster Pack [1st Edition]",
		"Starter Deck: Link Strike":                              "Link Strike Starter Deck",
		"Starter Deck: Link Strike Display Box 1st Edition":      "",
	} {
		uuid, _ := yugioh.Find(title, "", 10)
		if uuid != want {
			t.Errorf("%s: got %q, want %q", title, uuid, want)
		}
	}

	pokemon := New(backend(matcher.GamePokemon,
		"SM01|SM Base Set|Sun & Moon Booster Pack", "SM10|SM - Unbroken Bonds|Unbroken Bonds Booster Pack",
		"SVI|SV01: Scarlet & Violet Base Set|Scarlet & Violet Booster Pack",
		"MCAP|Miscellaneous Cards & Products|Pokemon Day 2026 Collection",
		"MCAP|Miscellaneous Cards & Products|Pokemon Day 2026 Collection Case",
		"MCAP|Miscellaneous Cards & Products|Shining Mini Tin Display"))
	for title, want := range map[string]string{
		"Unbroken Bonds -Sun & Moon - Booster Pack":  "Unbroken Bonds Booster Pack",
		"Unbroken Bonds Booster Pack -- Dedenne Art": "Unbroken Bonds Booster Pack",
		"Unbroken Bonds Booster Pack - Set of 4":     "",
		"2026 Pokemon Day Collection - Pokemon":      "Pokemon Day 2026 Collection",
		"2026 Pokemon Day Collection CASE (6 Boxes)": "Pokemon Day 2026 Collection Case",
		"2026 Pokemon Day Collection Playmat":        "",
		// What a respelling throws away is still in the title
		"Shining Mini Tins Display Box - ALL 8 Mini Tins":      "Shining Mini Tin Display",
		"Shining Mini Tins Display Box - ALL 8 Mini Tins Case": "",
	} {
		uuid, _ := pokemon.Find(title, "", 10)
		if uuid != want {
			t.Errorf("%s: got %q, want %q", title, uuid, want)
		}
	}

	onepiece := New(backend(matcher.GameOnePiece, "OP17|Strongest|The World's Strongest Warriors Booster Box"))
	for _, test := range []struct {
		shelf  string
		price  float64
		reason string
	}{
		{"One Piece Booster Packs", 11.51, Several},
		{"One Piece Booster Packs", 251.99, ""},
		{"One Piece Booster Boxes & Packs", 11.51, ""},
	} {
		_, reason := onepiece.Find("The World's Strongest Warriors Booster Box", test.shelf, test.price)
		if reason != test.reason {
			t.Errorf("a box on %q at %v: got %q, want %q", test.shelf, test.price, reason, test.reason)
		}
	}

	magic := New(backend(matcher.GameMagic, "DIS|Dissension|Dissension Theme Deck Azorius Ascendant"))
	if uuid, _ := magic.Find("Dissension - Azorius Ascendant", "Theme Decks", 10); uuid == "" {
		t.Error("a deck on the theme decks' shelf was not found")
	}
}

// TestDearBlister takes a blister of several boosters at the price of a box.
func TestDearBlister(t *testing.T) {
	const blister = "Surging Sparks 3 Pack Blisters [Zapdos]"
	finder := New(backend(matcher.GamePokemon, "SSP|SV08: Surging Sparks|"+blister))
	got, reason := finder.Find("Scarlet & Violet: Surging Sparks - 3 Booster Blister [Zapdos]", "", 45)
	if got != blister {
		t.Errorf("got %q (%s)", got, reason)
	}
}

// TestDearBooster reads a "Play Booster" at a box's price as neither.
func TestDearBoosterOfAnotherGame(t *testing.T) {
	const pack = "Glorious Victors Booster Pack [1st Edition]"
	finder := New(backend(matcher.GameYuGiOh, "GLVI|Glorious Victors|"+pack))
	for dearest, want := range map[float64]string{6: pack, 63: ""} {
		if got, reason := finder.Find("Yu-Gi-Oh! Glorious Victors Booster", "", dearest); got != want {
			t.Errorf("at %v: got %q (%s), want %q", dearest, got, reason, want)
		}
	}
}

func TestDearBooster(t *testing.T) {
	finder := New(backend(matcher.GameMagic,
		"HOB|The Hobbit|The Hobbit Play Booster Pack", "HOB|The Hobbit|The Hobbit Collector Booster Pack"))
	for _, test := range []struct {
		title  string
		price  float64
		reason string
	}{
		{"The Hobbit Play Booster", 7, ""},
		{"The Hobbit Play Booster", 90, Several},
		{"The Hobbit Collector Booster", 90, ""},
		{"The Hobbit Collector Booster", 255, Several},
	} {
		_, reason := finder.Find(test.title, "", test.price)
		if reason != test.reason {
			t.Errorf("%s at %v: got %q, want %q", test.title, test.price, reason, test.reason)
		}
	}
}

// TestFindShops reads the wordings of the shops with a scraper of their own:
// Magic Madhouse, Magic Stronghold and Atomic Empire. An empty want is
// a title that is left out.
func TestFindShops(t *testing.T) {
	for game, listings := range map[matcher.Game][][3]string{
		matcher.GameMagic: {
			{"Strixhaven Collector Booster Pack", "Strixhaven: School of Mages Collector Booster Pack", "STX|Strixhaven: School of Mages"},
			{"Universes Beyond: Assassin's Creed® Collector Booster Pack", "Assassin's Creed Collector Booster Pack", "ACR|Assassin's Creed"},
			{"Double Masters VIP Booster Pack", "Double Masters VIP Edition Booster Pack", "2XM|Double Masters"},
			{"Ikoria Commander: Timeless Wisdom (URW)", "Commander 2020 Commander Deck Timeless Wisdom", "C20|Commander 2020"},
			{"Magic: The Gathering — FINAL FANTASY Commander Deck - Limit Break (FFVII)", "Final Fantasy Commander Deck Limit Break", "FIC|Final Fantasy Commander"},
			{"Universes Beyond: Warhammer 40k Commander Deck Collector Edition - Tyranid Swarm", "Warhammer 40,000 Commander Deck Tyranid Swarm Collector's Edition", "40K|Warhammer 40,000 Commander"},
			{"Secret Lair x Marvel's Wolverine Foil Edition", "Secret Lair Drop Secret Lair x Marvel's Wolverine Rainbow Foil", "SLD|Secret Lair Drop"},
			{"Secret Lair x Marvel's Storm Traditional Foil Edition", "", "SLD|Secret Lair Drop"},
			{"Secret Lair x Marvel's Storm Rainbow Foil Edition", "Secret Lair Drop Secret Lair x Marvel's Storm Rainbow Foil", "SLD|Secret Lair Drop"},
			{"Secret Lair x Dungeons & Dragons®: Strahd's Descent Foil Edition", "Secret Lair Drop Dungeons & Dragons Strahd's Descent Foil", "SLD|Secret Lair Drop"},
			{"Secret Lair Special Guest: Yoji Shinkawa Foil Edition [English]", "Secret Lair Drop Special Guest Yoji Shinkawa English Foil", "SLD|Secret Lair Drop"},
			{"Secret Lair x Sonic: Turbo Gear", "Secret Lair Drop Secret Lair x Sonic the Hedgehog Turbo Gear", "SLD|Secret Lair Drop"},
			{"Secret Lair Drop: The Last of Us Part One (Nonfoil) - Magic: The Gathering", "Secret Lair Drop The Last of Us Part I", "SLD|Secret Lair Drop"},
			{"M10 Magic 2010 Booster Pack", "2010 Core Set Booster Pack", "M10|Magic 2010"},
			{"Marvel Super Heroes Collector's Commander Deck - Doom Prevails", "Marvel Super Heroes Commander Deck Doom Prevails Collector's Edition", "MSC|Marvel Super Heroes Commander"},
			{"FINAL FANTASY Prelease Pack", "Final Fantasy Prerelease Pack", "FIN|Final Fantasy"},
			{"FINAL FANTASY Holiday Scene Box - Camp Comrades", "Final Fantasy Scene Box Camp Comrades", "FIN|Final Fantasy"},
			{"Planechase 2012 Game Pack - Chaos Reigns", "Planechase 2012 Deck Chaos Reigns", "PC2|Planechase 2012"},
			{"Fate Reforged Intro Pack - Surprise Attack (Temur)", "Fate Reforged Intro Pack Surprise Attack", "FRF|Fate Reforged"},
			{"Duels of the Planeswalkers - Jace Beleren Thoughts of the Wind", "Duels of the Planeswalkers Thoughts of the Wind Jace Beleren Deck", "DPA|Duels of the Planeswalkers"},
			{"Oath of the Gatewatch Fat Pack (Light Packaging Damage)", "", "OGW|Oath of the Gatewatch"},
		},
		matcher.GamePokemon: {
			{"Pokémon Mega Evolution Delta Reign 3pk Blister", "Delta Reign 3 Pack Blister [Seel]", "DLR|ME06: Delta Reign"},
			{"SWSH Silver Tempest Prerelease kit - Build & Battle Box", "Silver Tempest Build & Battle Box", "SIT|SWSH12: Silver Tempest"},
			{"SM Crimson Invasion 1 Pack Blister Dhelmise", "Crimson Invasion Single Pack Blister [Dhelmise]", "SM04|SM - Crimson Invasion"},
			{"Perfect Order 1 Pack Blister", "", "POR|ME03: Perfect Order"},
			{"ME Pitch Black Premium Checklane Blister Gengar", "Pitch Black Premium Checklane Blister [Gengar Line]", "PBL|ME05: Pitch Black"},
			{"Scarlet and Violet Paradox Rift Elite Trainer Box Roaring Moon (Blue & Yellow)", "Paradox Rift Elite Trainer Box [Roaring Moon]", "PAR|SV04: Paradox Rift"},
			{"Prize Pack Series Four Booster Pack", "Play! Pokemon Prize Pack Series Four", "PRIZE|Prize Pack Series Cards"},
			{"Hisuian Collectors Chest (Autumn 2022)", "Fall 2022 Collector Chest", "SIT|SWSH12: Silver Tempest"},
			{"World Championship Deck 2024 Junior Champion Sakuya Ota - Ancient Toolbox", "2024 World Championship Deck: Sakuya Ota (Ancient Toolbox)", "WCD2024|World Championship Decks 2024"},
		},
		matcher.GameOnePiece: {
			{"One Piece [DP-03] Double Pack Vol. 3 [OP-06]", "Double Pack Set Volume 3", "OP06|Wings of the Captain"},
			{"One Piece Heroines Special Set", "One Piece Heroines Special Set (Sealed Promotional Bundle)", "OP-CS|One Piece Collection Sets"},
			{"One Piece Card Game: Illustration Box (IB-05)", "One Piece Card Game Illustration Box Vol. 5", "OP-PR|One Piece Promotion Cards"},
			{"One Piece Card Game: Double Pack Set (DP-10)", "Double Pack Set Vol. 10", "OP15|Adventure on Kami's Island"},
			{"One Piece Card Game: Set Sail Deck Set (SD-01)", "Set Sail Deck Set", "SD01|Set Sail Deck Set"},
		},
		matcher.GameYuGiOh: {
			{"Yu-Gi-Oh! Egyptian Gods Structure Deck: Obelisk the Tormentor (Unlimited)", "Egyptian God Deck: Obelisk the Tormentor [Unlimited Edition]", "EGO1|Egyptian God Deck: Obelisk the Tormentor"},
			{"Quarter Century Bonanza Tuckbox", "Quarter Century Bonanza Tuck Box (Retail Exclusive)", "RA03|Quarter Century Bonanza"},
		},
		matcher.GameLorcana: {
			{"Lorcana Disney 100 Collector's Set", "Disney Lorcana: Disney100 Collector's Edition", "2|Rise of the Floodborn"},
			{"Azurite Sea Starter Deck: Go Go and Gadget (Emerald / Sapphire) - Disney Lorcana TCG", "Disney Lorcana: Azurite Sea Starter Deck (Emerald & Sapphire)", "6|Azurite Sea"},
			{"Iago and Jafar (Amethyst / Steel) Archazia's Island Starter Deck - Disney Lorcana TCG", "Disney Lorcana: Archazia's Island Starter Deck (Amethyst & Steel)", "7|Archazia's Island"},
			{"Reign of Jafar Amber/Amethyst Starter Deck (Tiana & Bruno) - Disney Lorcana TCG", "Disney Lorcana: Reign of Jafar Starter Deck (Amber & Amethyst)", "8|Reign of Jafar"},
			{"Reign of Jafar Gift Set: Illumineer's Quest - Palace Heist - Disney Lorcana TCG", "Disney Lorcana: Illumineer's Quest: Palace Heist", "Q2|Illumineer's Quest: Palace Heist"},
			{"Disney Lorcana: Ursula's Return Starter Deck - Amber & Amethyst (Mirabel & Bruno)", "Disney Lorcana: Ursula's Return Starter Deck (Amber & Amethyst)", "4|Ursula's Return"},
		},
		matcher.GameGundam: {
			{"Gundam CG [ST09]: Destiny Ignition Ultimate Deck", "Starter Deck 09: Destiny Ignition", "ST09|Starter Deck 09: Destiny Ignition"},
			{"Gundam Card Game: Premium Collection Gundam Assemble Set - Iron Blooded Orphans (PC01A)", "Premium Card Collection GUNDAM ASSEMBLE - Mobile Suit Gundam: Iron-Blooded Orphans - [PC01A]", "GCG-PR|Gundam Promotional Cards"},
			{"Gundam Card Game: Premium Accessory Set - Iron-Blooded Orphans (PB02)", "[PB02] Gundam Card Game Premium Accessory Set - Mobile Suit Gundam: Iron-Blooded Orphans", "GCG-PR|Gundam Promotional Cards"},
		},
	} {
		// What the refused ones could be taken for
		products := []string{"OGW|Oath of the Gatewatch|Oath of the Gatewatch Fat Pack", "POR|ME03: Perfect Order|Perfect Order Single Pack Blister [Makuhita]"}
		if game != matcher.GameMagic && game != matcher.GamePokemon {
			products = nil
		}
		for _, l := range listings {
			if l[1] != "" {
				products = append(products, l[2]+"|"+l[1])
			}
		}
		finder := New(backend(game, products...))
		for _, l := range listings {
			got, reason := finder.Find(l[0], "", 0)
			if got != l[1] {
				t.Errorf("%s: got %q (%s), want %q", l[0], got, reason, l[1])
			}
		}
	}
}

// TestFindJumbo refuses the oversized cards for what they are, whether or not
// their title comes near the packs of the same name.
func TestFindJumbo(t *testing.T) {
	finder := New(backend(matcher.GamePokemon, "FPP|First Partner Pack|First Partner Pack (Kanto)"))
	for title, want := range map[string]string{
		"Celebrations First Partners Jumbo Cards Gen 1 Kanto": Other,
		"First Partner Pack Jumbo Cards (Kanto)":              Other,
		"First Partner Pack (Kanto)":                          "",
	} {
		if _, reason := finder.Find(title, "", 0); reason != want {
			t.Errorf("%s: got %q, want %q", title, reason, want)
		}
	}
}

// TestFindNumbered keeps the products of a numbered series apart.
func TestFindNumbered(t *testing.T) {
	const plain = "HA04|Hidden Arsenal 4|Hidden Arsenal: Special Edition"
	const fifth = "Hidden Arsenal 5: Steelswarm Invasion - Special Edition"
	first := "HA01|Hidden Arsenal|Hidden Arsenal - Booster Pack [Unlimited Edition]"
	finder := New(backend(matcher.GameYuGiOh, first, plain))
	if got, _ := finder.Find("Hidden Arsenal 5 Special Edition", "", 0); got != "" {
		t.Errorf("got %q for the fifth", got)
	}
	finder = New(backend(matcher.GameYuGiOh, first, plain, "HA05|Hidden Arsenal 5: Steelswarm Invasion|"+fifth,
		"LED9|Legendary Duelists: Duels From the Deep|Legendary Duelists: Duels From the Deep Booster Pack [1st Edition]"))
	for title, want := range map[string]string{
		"Hidden Arsenal 5 Special Edition":                                   fifth,
		"Legendary Duelists 9: Duels from the Deep 1st Edition Booster Pack": "Legendary Duelists: Duels From the Deep Booster Pack [1st Edition]",
	} {
		if got, reason := finder.Find(title, "", 0); got != want {
			t.Errorf("%s: got %q (%s), want %q", title, got, reason, want)
		}
	}
}

// TestPackInSetName reads "Mastery Pack" at a box's price as neither.
func TestPackInSetName(t *testing.T) {
	finder := New(backend(matcher.GameFleshAndBlood,
		"MPG|Mastery Pack Guardian|Mastery Pack Guardian Booster Pack", "MPG|Mastery Pack Guardian|Mastery Pack Guardian Booster Box"))
	for price, want := range map[float64]string{4: "", 80: Several} {
		_, reason := finder.Find("Flesh and Blood: Mastery Pack - Guardian", "", price)
		if reason != want {
			t.Errorf("at %v: got %q, want %q", price, reason, want)
		}
	}
}

// TestMiscellaneousShelf keeps a title naming a set off the shelf's product of
// that sort where the set sells its own.
func TestMiscellaneousShelf(t *testing.T) {
	const shelf = "MCAP|Miscellaneous Cards & Products|ex Battle Deck [Set of 2]"
	const own = "30C|ME: 30th Celebration|30th Celebration Battle Deck: Umbreon ex/Espeon ex [Set of two]"
	const title = "Pokémon: 30th Celebration - ex Battle Deck [Set of 2]"
	uuid, _ := New(backend(matcher.GamePokemon, shelf, own)).Find(title, "", 47)
	if uuid == "ex Battle Deck [Set of 2]" {
		t.Errorf("%s: got %q", title, uuid)
	}
	uuid, _ = New(backend(matcher.GamePokemon, shelf)).Find("ex Battle Deck [Set of 2]", "", 47)
	if uuid == "" {
		t.Error("the shelf's own product was not found")
	}
}
