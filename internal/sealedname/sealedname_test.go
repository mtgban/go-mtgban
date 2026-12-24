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
			"RAV|Ravnica|Ravnica Booster Pack",
			"MSC|Marvel Super Heroes Commander|Marvel Super Heroes Commander Deck Doom Prevails",
			"MSC|Marvel Super Heroes Commander|Marvel Super Heroes Commander Deck Doom Prevails Collector's Edition",
			"DDM|Duel Decks: Jace vs. Vraska|Duel Decks: Jace vs. Vraska",
			"DDM|Duel Decks: Jace vs. Vraska|Duel Decks: Jace vs. Vraska Jace Deck",
			"CMD|Commander 2011|Commander 2011 Commander Deck Heavenly Inferno",
			"CMD|Commander 2011|Commander 2011 Commander Deck Political Puppets",
			"CMA|Commander Anthology|Commander Anthology Commander Deck Heavenly Inferno",
			"SLD|Secret Lair Drop|Secret Lair Drop Stardew Valley Life in Pelican Town",
			"SLD|Secret Lair Drop|Secret Lair Drop Stardew Valley Life in Pelican Town Foil",
			"SLD|Secret Lair Drop|Secret Lair Drop Arcade Racers",
			"SOS|Secrets of Strixhaven|Secrets of Strixhaven Bundle",
			"SOS|Secrets of Strixhaven|Secrets of Strixhaven 60-Card Theme Deck Eerie",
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
			{"Commander Deck (Heavenly Inferno)", "", NoMatch},
			{"Secret Lair Drop Series: Secret Lair x Stardew Valley: Life in Pelican Town (NONFOIL)", "Secret Lair Drop Stardew Valley Life in Pelican Town", ""},
			{"Secret Lair x Stardew Valley: Life in Pelican Town (Traditional Foil Edition)", "Secret Lair Drop Stardew Valley Life in Pelican Town Foil", ""},
			{"Secret Lair - Arcade Racers (Foil)", "", NoMatch},
			{"The Hobbit Play Booster Box (Slight Box Wear)", "", Worn},
			{"The Hobbit 4 Prerelease Packs", "", Several},
			{"The Hobbit Play Booster Box (Japanese)", "", Foreign},
			{"The Hobbit Play Booster Box (FR)", "", Foreign},
			{"MTG Secrets of Strixhaven Theme Deck Bundle (EN)", "", NoMatch},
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
			"BLK|SV: Black Bolt|Unova Poster Collection",
			"WHT|SV: White Flare|White Flare Booster Pack",
			"SWSH05|SWSH05: Battle Styles|Battle Styles Booster Pack",
			"MCAP|Miscellaneous Cards & Products|Blastoise VMAX Battle Box",
			"SM02|SM - Guardians Rising|Guardians Rising 3 Pack Blister [Turtonator]",
			"CRZ|Crown Zenith|Morpeko V-UNION Playmat Premium Collection",
			"PBL|ME05: Pitch Black|Pitch Black Premium Checklane Blister [Gengar Line]",
			"MCAP|Miscellaneous Cards & Products|Pokemon TCG: Trainer's Toolkit (2024)",
			"MCAP|Miscellaneous Cards & Products|Pokemon TCG: Trainer's Toolkit (2025)",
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
			{"Pokemon ME02.5 Ascended Heroes Booster Bundle Box", "", NoMatch},
			{"Pokemon ME04 Chaos Rising Checklane Blister - Toxel", "Chaos Rising Single Pack Blister [Toxel]", ""},
			// A set has a blister of each of several cards
			{"Pokemon TCG ME04 Chaos Rising Checklane Blister (EN)", "", NoMatch},
			{"Pokemon ME05 Pitch Black Checklane Blister", "", NoMatch},
			{"Pitch Black Checklane Blister Pack", "", NoMatch},
			{"Chaos Rising Checklane Blister Pack [Toxel]", "Chaos Rising Single Pack Blister [Toxel]", ""},
			{"Chaos Rising Build & Battle Kit", "Chaos Rising Build & Battle Box", ""},
			{"Guardians Rising 3-Pack Blister Booster [Turtonator]", "Guardians Rising 3 Pack Blister [Turtonator]", ""},
			{"White Flare Booster Packs (Black Bolt & White Flare)", "White Flare Booster Pack", ""},
		}},
		{matcher.GameOnePiece, []string{
			"OP18|The Dominance of God|The Dominance of God Booster Box",
			"OP17|The World's Strongest Warriors|The World's Strongest Warriors Booster Box",
			"ST-33|Starter Deck 33 BLUE Kuzan|Starter Deck 33: BLUE Kuzan",
			"ST-33|Starter Deck 33 BLUE Kuzan|Starter Deck 33: BLUE Kuzan Display",
		}, []listing{
			{"One Piece CG OP-18 Booster Display Box (EN)", "The Dominance of God Booster Box", ""},
			{"One Piece CG ST-33 Blue Kuzan Starter Deck (EN)", "Starter Deck 33: BLUE Kuzan", ""},
			{"One Piece CG OP-19 Booster Box", "", NoMatch},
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
		{matcher.GameGundam, []string{
			"SC01|Deck Build Box Freedom Ascension|Freedom Ascension Deck Build Box",
		}, []listing{
			{"Gundam TCG: Freedom Ascension Deck Build Box (SC-01)", "Freedom Ascension Deck Build Box", ""},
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
		"SVI|SV01: Scarlet & Violet Base Set|Scarlet & Violet Booster Pack"))
	for title, want := range map[string]string{
		"Unbroken Bonds -Sun & Moon - Booster Pack":  "Unbroken Bonds Booster Pack",
		"Unbroken Bonds Booster Pack -- Dedenne Art": "Unbroken Bonds Booster Pack",
		"Unbroken Bonds Booster Pack - Set of 4":     "",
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

// TestDearBooster reads a "Play Booster" at a box's price as neither.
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
