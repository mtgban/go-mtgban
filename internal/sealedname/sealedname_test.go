package sealedname

import (
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// backend is a game holding the named products, each under its name as
// uuid. A product is listed as "CODE|Set|Product".
func backend(game matcher.Game, products ...string) *matcher.Backend {
	b := &matcher.Backend{
		Game:           game,
		UUIDs:          map[string]*matcher.CardObject{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets:           map[string]*matcher.Set{},
	}
	for _, line := range products {
		part := strings.Split(line, "|")
		b.Sets[part[0]] = &matcher.Set{Name: part[1], Code: part[0]}
		b.AddSealed(part[2], part[2], part[0], "", nil)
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
		}, []listing{
			{"Riftbound Radiance Vault", "Radiance - Vault Bundle", ""},
			{"Riftbound Radiance Booster Box", "Radiance - Booster Display", ""},
			{"Riftbound TCG Vendetta - Champion Deck: Zed VS Shen", "Vendetta - Showdown Decks: Zed vs Shen", ""},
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
