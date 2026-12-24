package shopify

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// sealedBackend is a game holding the named products, each under its name as
// uuid. A product is listed as "CODE|Set|Product".
func sealedBackend(game matcher.Game, ids map[string]string, products ...string) *matcher.Backend {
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
		b.AddSealed(part[2], part[2], part[0], "", shopID(ids[part[2]]))
	}
	b.SortSealed()
	b.IndexSets()
	return b
}

func shopID(id string) map[string]string {
	if id == "" {
		return nil
	}
	return map[string]string{"shopId": id}
}

func listed(id, title, price string) product {
	p := product{ID: "gid://shopify/Product/" + id, Title: title, Handle: "h" + id}
	var v variant
	v.ID, v.AvailableForSale = "gid://shopify/ProductVariant/1"+id, true
	v.Price.Amount, _ = strconv.ParseFloat(price, 64)
	v.Price.CurrencyCode = "CAD"
	p.Variants.Nodes = []variant{v}
	return p
}

func TestFindSealed(t *testing.T) {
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
			{"Double Masters Collector Booster Pack", "", sealedNoMatch},
			{"Zendikar Rising Booster Pack", "", sealedNoMatch},
			{"Khans of Tarkir Draft Booster Pack", "Khans of Tarkir Booster Pack", ""},
			{"Guilds of Ravnica Prerelease Kit", "", sealedNoMatch},
			{"Marvel Super Heroes Commander Deck - Doom Prevails (UBR)", "Marvel Super Heroes Commander Deck Doom Prevails", ""},
			{"Marvel Super Heroes Collector Commander Deck - Doom Prevails", "Marvel Super Heroes Commander Deck Doom Prevails Collector's Edition", ""},
			{"Duel Decks (Jace vs. Vraska)", "Duel Decks: Jace vs. Vraska", ""},
			{"Commander Deck (Political Puppets)", "Commander 2011 Commander Deck Political Puppets", ""},
			{"Commander Deck (Heavenly Inferno)", "", sealedNoMatch},
			{"Secret Lair Drop Series: Secret Lair x Stardew Valley: Life in Pelican Town (NONFOIL)", "Secret Lair Drop Stardew Valley Life in Pelican Town", ""},
			{"Secret Lair x Stardew Valley: Life in Pelican Town (Traditional Foil Edition)", "Secret Lair Drop Stardew Valley Life in Pelican Town Foil", ""},
			{"Secret Lair - Arcade Racers (Foil)", "", sealedNoMatch},
			{"The Hobbit Play Booster Box (Slight Box Wear)", "", sealedWorn},
			{"The Hobbit 4 Prerelease Packs", "", sealedSeveral},
			{"The Hobbit Play Booster Box (Japanese)", "", sealedForeign},
			{"The Hobbit Play Booster Box (FR)", "", sealedForeign},
			{"MTG Secrets of Strixhaven Theme Deck Bundle (EN)", "", sealedNoMatch},
			// Words of accessories that a product's own name has
			{"Born of the Gods Event Deck", "Born of the Gods Event Deck", ""},
			{"Starter Commander Deck - Token Triumph", "Starter Commander Deck Token Triumph", ""},
			{"The Hobbit Playmat", "", sealedOther},
			{"The Hobbit Play Booster Box (Empty)", "", sealedOther},
			{"The Hobbit Bundle Deck Box", "", sealedOther},
			{"Pokemon The Hobbit Play Booster Box", "", sealedOther},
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
			{"Pokemon ME06 Delta Reign Build & Battle Display Box Display (EN)", "", sealedNoMatch},
			{"Pokemon TCG: Trainer's Toolkit (2025)", "Pokemon TCG: Trainer's Toolkit (2025)", ""},
			{"Pokemon - Chaos Rising Tin (Random Tin)", "", sealedSeveral},
		}},
		{matcher.GameOnePiece, []string{
			"OP18|The Dominance of God|The Dominance of God Booster Box",
			"OP17|The World's Strongest Warriors|The World's Strongest Warriors Booster Box",
			"ST-33|Starter Deck 33 BLUE Kuzan|Starter Deck 33: BLUE Kuzan",
			"ST-33|Starter Deck 33 BLUE Kuzan|Starter Deck 33: BLUE Kuzan Display",
		}, []listing{
			{"One Piece CG OP-18 Booster Display Box (EN)", "The Dominance of God Booster Box", ""},
			{"One Piece CG ST-33 Blue Kuzan Starter Deck (EN)", "Starter Deck 33: BLUE Kuzan", ""},
			{"One Piece CG OP-19 Booster Box", "", sealedNoMatch},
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
		finder := newSealedFinder(sealedBackend(test.game, nil, test.products...))
		for _, l := range test.listings {
			uuid, reason := finder.find(listed("1", l.title, "10"), 0)
			if uuid != l.want || reason != l.reason {
				t.Errorf("%s: got %q (%s), want %q (%s)", l.title, uuid, reason, l.want, l.reason)
			}
		}
	}
}

// TestSealedDearBooster reads a "Play Booster" at a box's price as neither, by
// what the variants for sale cost in dollars.
func TestSealedDearBooster(t *testing.T) {
	b := sealedBackend(matcher.GameMagic, nil,
		"HOB|The Hobbit|The Hobbit Play Booster Pack", "HOB|The Hobbit|The Hobbit Collector Booster Pack")
	s, err := newSealedScraper(b, store{key: "shop", sealed: map[matcher.Game]string{matcher.GameMagic: "tag:'sealed'"}})
	if err != nil {
		t.Fatal(err)
	}
	s.rates = map[string]float64{"cad": 1.35}
	for _, test := range []struct{ title, price, soldOut, reason string }{
		{"The Hobbit Play Booster", "7", "", ""},
		{"The Hobbit Play Booster", "7", "166", ""},
		{"The Hobbit Play Booster", "90", "", sealedSeveral},
		{"The Hobbit Collector Booster", "90", "", ""},
		{"The Hobbit Collector Booster", "255", "", sealedSeveral},
	} {
		p := listed("1", test.title, test.price)
		if test.soldOut != "" {
			gone := listed("1", test.title, test.soldOut).Variants.Nodes[0]
			gone.AvailableForSale = false
			p.Variants.Nodes = append(p.Variants.Nodes, gone)
		}
		if got := s.matchProduct(p); got.Reason != test.reason {
			t.Errorf("%s at %s: got %q, want %q", test.title, test.price, got.Reason, test.reason)
		}
	}
}

func TestSealedPrice(t *testing.T) {
	const box, bundle = "The Hobbit Play Booster Box", "The Hobbit Bundle"
	b := sealedBackend(matcher.GameMagic, map[string]string{box: "7"},
		"HOB|The Hobbit|"+box, "HOB|The Hobbit|"+bundle)
	s, err := newSealedScraper(b, store{key: "shop", shorthand: "SHOP", url: "https://shop.test",
		sealed: map[matcher.Game]string{matcher.GameMagic: "tag:'sealed'"}})
	if err != nil {
		t.Fatal(err)
	}
	s.rates = map[string]float64{"cad": 0.5}
	var log []string
	s.logCallback = func(format string, a ...any) { log = append(log, fmt.Sprintf(format, a...)) }

	opened := listed("9", "The Hobbit Bundle", "60")
	opened.Variants.Nodes = append([]variant{opened.Variants.Nodes[0]}, opened.Variants.Nodes...)
	opened.Variants.Nodes[0].Title = "Damaged"
	opened.Variants.Nodes[0].Price.Amount = 20
	s.price([]product{
		listed("7", "Anything the id names", "200"),
		// Holds the shop's id of the listing above
		listed("8", "The Hobbit Play Booster Box", "150"),
		opened,
	})

	for uuid, want := range map[string]float64{box: 100, bundle: 30} {
		got := s.inventory[uuid]
		if len(got) != 1 || got[0].Price != want || got[0].Conditions != mtgban.NM {
			t.Errorf("%s: got %+v, want one at %v", uuid, got, want)
		}
	}
	if got := s.inventory[box][0]; got.OriginalID != "7" || got.URL != "https://shop.test/products/h7?variant=17" {
		t.Errorf("got id %q at %q", got.OriginalID, got.URL)
	}
	joined := strings.Join(log, "\n")
	if !strings.Contains(joined, sealedHeld) || !strings.Contains(joined, "Priced 1 products by id, 0 through a bridge, 1 by name") {
		t.Errorf("log: %s", joined)
	}
}

func TestTypes(t *testing.T) {
	got := types("Collector's Sets", "Packs")
	if got != `(product_type:'Collector\'s Sets' OR product_type:'Packs')` {
		t.Error(got)
	}
}
