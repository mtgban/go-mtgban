package facetofacegames

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"

	_ "github.com/mtgban/go-mtgban/matcher/games"
)

func TestAffiliateLink(t *testing.T) {
	const page = "https://facetofacegames.com/products/supper-for-spiders-86-the-hobbit-foil"
	for _, tt := range []struct {
		url, partner, want string
	}{
		{page, "3825885", page + "?dt_id=3825885"},
		{page + "/", "3825885", page + "?dt_id=3825885"},
		{page, "", page},
		{"", "3825885", ""},
	} {
		got := affiliateLink(tt.url, tt.partner)
		if got != tt.want {
			t.Errorf("affiliateLink(%q, %q) = %q, want %q", tt.url, tt.partner, got, tt.want)
		}
	}
}

func TestSiteLink(t *testing.T) {
	const page = "https://facetofacegames.com/products/supper-for-spiders-86-the-hobbit-foil"
	for _, tt := range []struct {
		link, site, want string
	}{
		{page + "?dt_id=3825885", "buy", page + "?dt_id=3825885&site=buy"},
		{page + "?dt_id=3825885", "sell", page + "?dt_id=3825885&site=sell"},
		{page, "sell", page + "?site=sell"},
		{"", "sell", ""},
	} {
		got := siteLink(tt.link, tt.site)
		if got != tt.want {
			t.Errorf("siteLink(%q, %q) = %q, want %q", tt.link, tt.site, got, tt.want)
		}
	}
}

func TestF2FConditions(t *testing.T) {
	for _, tt := range []struct {
		condition string
		foil      bool
		want      []mtgban.Condition
	}{
		{"Near Mint", false, []mtgban.Condition{mtgban.NM}},
		{"Played", false, []mtgban.Condition{mtgban.SP, mtgban.MP}},
		{"Played", true, []mtgban.Condition{mtgban.MP}},
		{"Heavily Played", true, []mtgban.Condition{mtgban.HP}},
	} {
		got, err := f2fConditions(tt.condition, tt.foil)
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("f2fConditions(%q, %v) = %v, %v, want %v", tt.condition, tt.foil, got, err, tt.want)
		}
	}
}

func TestMagicLanguage(t *testing.T) {
	for title, want := range map[string]string{
		"Fellwar Stone - Korean [319] [Fourth Edition Black Border: Korean] [Non-Foil] / PL":       "Korean",
		"Burrowing - Spanish - (Strip Mine Misprint) [180] [Fourth Edition Black Border: Spanish]": "Spanish",
		"Mana Crypt - Portugese [5] [HarperPrism Book Promos] [Non-Foil] / NM":                     "Portuguese",
		"Meteorfall - Star of Extinction [1862] [Borderless] [FINAL FANTASY: Game Over]":           "",
		"Pick Your Poison - No Symbol [97] [Mystery Booster Playtest Cards 2021]":                  "",
	} {
		got := magicLanguage(title)
		if got != want {
			t.Errorf("magicLanguage(%q) = %q, want %q", title, got, want)
		}
	}
}

// A plain row stays off a foil-only printing where the export prices that
// foil under the same product too.
func TestResolveKeepsARowOffAFinishTheExportQuotes(t *testing.T) {
	b := gametest.Backend(t, matcher.GameLorcana)
	rows := []Row{
		{DisplayTitle: "Pegasus - Gift for Hercules - 1/C2 [Disney Lorcana Promo Cards] [Holofoil]", Finish: "Holofoil", TCGplayerID: "655961"},
		{DisplayTitle: "Pegasus - Gift for Hercules - 1/C2 [Disney Lorcana Promo Cards] [Non-Foil]", Finish: "Non-Foil", TCGplayerID: "655961"},
	}
	cardID, err := resolve(b, rows[1], quotedFinishes(b.Game, rows))
	if !errors.Is(err, matcher.ErrCardWrongFinish) {
		t.Errorf("resolve = %s, %v, want %v", cardID, err, matcher.ErrCardWrongFinish)
	}
}

// Rows read off the live export, each landing where its ids and wording
// agree, or refused where the datastore holds no such printing.
func TestResolve(t *testing.T) {
	for _, tt := range []struct {
		desc   string
		game   matcher.Game
		row    Row
		set    string
		number string
		rarity string
	}{
		{
			"a scryfall id naming another card, overruled by the TCGplayer id",
			matcher.GameMagic,
			Row{DisplayTitle: "Germ Token [10] [Double Masters Tokens] [Non-Foil] / NM", CardName: "Germ Token", Finish: "Non-Foil",
				TCGplayerID: "220051", ScryfallID: "0d4032a7-600c-4b30-a012-fe3cde1be9c9"},
			"T2XM", "10", "",
		},
		{
			"a token sheet whose scryfall id names one face",
			matcher.GameMagic,
			Row{DisplayTitle: "Zombie Token (11) // Zombie Token (12) [Innistrad Remastered: Tokens] [Non-Foil] / NM",
				CardName: "Zombie Token (11) // Zombie Token (12)", Finish: "Non-Foil",
				TCGplayerID: "610963", ScryfallID: "94a58666-209d-429d-a693-8ca2423a2ad0"},
			"TINR", "11//12", "",
		},
		{
			"a foreign copy the scryfall id names",
			matcher.GameMagic,
			Row{DisplayTitle: "Akron Legionnaire - Italian [1] [Legends: Italian] [Non-Foil] / HP", CardName: "Akron Legionnaire", Finish: "Non-Foil",
				TCGplayerID: "3789", ScryfallID: "da59b61e-e5be-4a47-ba5a-3b9fdcc7a133"},
			"LEGITA", "1", "",
		},
		{
			"a reversible card naming one face twice",
			matcher.GameMagic,
			Row{DisplayTitle: "Hallowed Fountain // Hallowed Fountain [347] [Borderless] [Reversible Shock Lands] [Lorwyn Eclipsed] [Non-Foil] / PL",
				CardName: "Hallowed Fountain // Hallowed Fountain", Finish: "Non-Foil",
				TCGplayerID: "656705", ScryfallID: "19cba6be-7291-4788-9241-87dad3b68363"},
			"ECL", "347", "",
		},
		{
			"a foreign copy reached from the TCGplayer id alone",
			matcher.GameMagic,
			Row{DisplayTitle: "Fellwar Stone - Korean [319] [Fourth Edition Black Border: Korean] [Non-Foil] / PL", CardName: "Fellwar Stone", Finish: "Non-Foil",
				TCGplayerID: "109522"},
			"4BBKO", "319", "",
		},
		{
			"a stamped foil prize the datastore does not carry",
			matcher.GameMagic,
			Row{DisplayTitle: "Dark Confidant - Store Stamp [3] [Textless] [Store Championships] [Foil] / NM", CardName: "Dark Confidant", Finish: "Foil",
				TCGplayerID: "279088", ScryfallID: "dd3b4ad5-6687-400e-b5c1-a04f577a2415"},
			"", "", "",
		},
		{
			"an English row carrying a foreign copy's scryfall id",
			matcher.GameMagic,
			Row{DisplayTitle: "Gigantosaurus [M19-185] [The List] [Non-Foil] / NM", CardName: "Gigantosaurus", Finish: "Non-Foil",
				TCGplayerID: "222411", ScryfallID: "c3289fae-6cdd-4e8d-999f-a17d5c6d08c0"},
			"PLST", "M19-185", "",
		},
		{
			"a Revised foreign dual the ids do not reach",
			matcher.GameMagic,
			Row{DisplayTitle: "Underground Sea - German [290] [Revised Edition] [Non-Foil] / HP", CardName: "Underground Sea", Finish: "Non-Foil",
				SetCode: "3ED", Number: "290", TCGplayerID: "110105"},
			"FWBDE", "290", "",
		},
		{
			"a Fourth Edition Black Border copy with no ids, its language named in part",
			matcher.GameMagic,
			Row{DisplayTitle: "Alabaster Potion - Chinese [1] [Fourth Edition Black Border: Chinese] [Non-Foil] / NM", CardName: "Alabaster Potion", Finish: "Non-Foil",
				SetCode: "4BBc", Number: "1"},
			"4BBZHT", "1", "",
		},
		{
			"a Foreign Black Border copy with no ids",
			matcher.GameMagic,
			Row{DisplayTitle: "Animate Wall - German [1] [Foreign Black Border: German] [Non-Foil] / NM", CardName: "Animate Wall", Finish: "Non-Foil",
				SetCode: "FBBg", Number: "1"},
			"FBBDE", "1", "",
		},
		{
			"an oversized card under the regular one's ids",
			matcher.GameMagic,
			Row{DisplayTitle: "Two-Headed Dragon - OVERSIZED [Eighth Edition]/PL/NF", CardName: "Two-Headed Dragon", Finish: "Non-Foil",
				TCGplayerID: "11189", ScryfallID: "7fe7c1b5-6077-4b6c-a26b-8201f49dad10"},
			"", "", "",
		},
		{
			"a foil of a printing sold only nonfoil",
			matcher.GameMagic,
			Row{DisplayTitle: "Bilbo, Unexpected Adventurer [98] [Extended Art] [Battle of Five Armies Co-Op Kit] [The Hobbit: Commander] [Foil] / PL",
				CardName: "Bilbo, Unexpected Adventurer", Finish: "Foil",
				TCGplayerID: "708880", ScryfallID: "c3540c92-60f3-4f32-89f2-4568d9c0fd4c"},
			"", "", "",
		},
		{
			"an Extended Art foil carrying the plain card's product",
			matcher.GameLorcana,
			Row{DisplayTitle: "Iduna - Alarmed Queen  (Extended Art) - 113/204 [Winterspell] [Cold Foil]", Finish: "Cold Foil",
				TCGplayerID: "675499", CardmarketID: "879285"},
			"11", "113★", "",
		},
		{
			"an unlimited Base Set holo, a product sold plain",
			matcher.GamePokemon,
			Row{DisplayTitle: "Alakazam - 1/102 - Rare - Unlimited [base1U-1]", Finish: "Holo", TCGplayerID: "42346"},
			"BS", "001", "",
		},
		{
			"a first edition plain printing",
			matcher.GamePokemon,
			Row{DisplayTitle: "Abra - 43/102 - Common - 1st Edition [base1-43]", Finish: "Non-Holo", TCGplayerID: "107040"},
			"BSS", "043", "",
		},
		{
			"a ball pattern reverse holo, sold as a holo product",
			matcher.GamePokemon,
			Row{DisplayTitle: "Pinsir - Master Ball Pattern - 003/131 - Common [sv085-003]", Finish: "Reverse Holo", TCGplayerID: "610639"},
			"PRE", "003", "",
		},
		{
			"a holo-only promo the store calls Non-Holo",
			matcher.GamePokemon,
			Row{DisplayTitle: "Alph Lithograph - ONE - Rare Holo [hgss1-ONE]", Finish: "Non-Holo", TCGplayerID: "83509"},
			"HS", "ONE", "",
		},
		{
			"a reverse-holo-only promo the store calls Holo",
			matcher.GamePokemon,
			Row{DisplayTitle: "Accelgor - 12/101 - Championships 2011 Promo", Finish: "Holo", TCGplayerID: "213060"},
			"PR-1539", "012", "",
		},
		{
			"a holo of a product TCGplayer sells plain alone",
			matcher.GamePokemon,
			Row{DisplayTitle: "Espeon Star - 16/17 - Rare [pop5-16]", Finish: "Ultra", TCGplayerID: "85329"},
			"POP-1439", "016", "",
		},
		{
			"a holo of a product sold plain and as a reverse holo",
			matcher.GamePokemon,
			Row{DisplayTitle: "Riolu - 16/17 - Common [pop8-16]", Finish: "Holo", TCGplayerID: "88755"},
			"POP-1450", "016", "",
		},
		{
			"a Duel Terminal card, sold as Limited",
			matcher.GameYuGiOh,
			Row{DisplayTitle: "Adhesion Trap Hole - DT01-EN098 - Duel Terminal Normal Parallel Rare", Finish: "Duel Terminal", TCGplayerID: "81000"},
			"DT01", "DT01-EN098", "",
		},
		{
			"a rarity the id's product shares with another of the number",
			matcher.GameYuGiOh,
			Row{DisplayTitle: "Elemental HERO Heat - PP02-EN007 - Secret Rare", Finish: "Unlimited", TCGplayerID: "27497"},
			"PP02", "PP02-EN007", "Secret Rare",
		},
		{
			"a limited printing beside a Secret Rare's print run",
			matcher.GameYuGiOh,
			Row{DisplayTitle: "Slifer the Sky Dragon - GBI-001 - Ultra Rare", Finish: "Unlimited", TCGplayerID: "25371"},
			"GBI", "GBI-001", "Ultra Rare",
		},
		{
			"a row without an id, by its stated number and rarity",
			matcher.GameYuGiOh,
			Row{DisplayTitle: "Blue-Eyes White Dragon - DDS-001 - Prismatic Secret Rare", CardName: "Blue-Eyes White Dragon",
				SetName: "Yu-Gi-Oh! Dark Duel Stories promotional cards", Finish: "Limited"},
			"VDP", "DDS-001", "Prismatic Secret Rare",
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			b := gametest.Backend(t, tt.game)
			cardID, err := resolve(b, tt.row, nil)
			if tt.set == "" {
				if !errors.Is(err, errNotHeld) {
					co, _ := b.GetUUID(cardID)
					t.Fatalf("resolve = %v, %v, want %v", co, err, errNotHeld)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			co, err := b.GetUUID(cardID)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != tt.set || co.Number != tt.number {
				t.Errorf("landed on %s %s #%s, want %s #%s", co.Name, co.SetCode, co.Number, tt.set, tt.number)
			}
			rarity := b.RarityLabel(co.Rarity)
			if tt.rarity != "" && rarity != tt.rarity {
				t.Errorf("landed on %s, want %s", rarity, tt.rarity)
			}
		})
	}
}

// A copy in a language the datastore holds none in is skipped with
// matcher.ErrUnsupported, which price leaves out of every tally.
func TestResolveSkipsForeignCopies(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, row := range []Row{
		{DisplayTitle: "Borrowing 100,000 Arrows - Chinese [35] [Chinese Portal Three Kingdoms] [Non-Foil] / NM",
			CardName: "Borrowing 100,000 Arrows (Chinese)", Finish: "Non-Foil",
			TCGplayerID: "430", ScryfallID: "3f641b39-664c-4a61-931a-3a1ec0bccf52"},
	} {
		cardID, err := resolve(b, row, nil)
		if !errors.Is(err, matcher.ErrUnsupported) {
			t.Errorf("resolve(%q) = %s, %v, want %v", row.DisplayTitle, cardID, err, matcher.ErrUnsupported)
		}
	}
}

// The store files some Pokemon promos under the TCGplayer id of another
// printing of the same card, which the number in the title gives away.
func TestPriceReadsThePokemonNumber(t *testing.T) {
	b := gametest.Backend(t, matcher.GamePokemon)
	for _, tt := range []struct {
		desc   string
		row    Row
		priced bool
	}{
		{"another printing's id", Row{DisplayTitle: "Blaziken - 17/108 - Promo [Blister Pack] [BW5MSP-17]", Finish: "Cosmos Holo", TCGplayerID: "664139"}, false},
		{"two numbers, the second the card's", Row{DisplayTitle: "Pikachu - 01/30 - 023/128 - Pikachu Rare [30c-023] [Holo]", Finish: "Holo", TCGplayerID: "712934"}, true},
		{"no number", Row{DisplayTitle: "Alph Lithograph - ONE - Rare Holo [hgss1-ONE]", Finish: "Non-Holo", TCGplayerID: "83509"}, true},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			f, err := NewScraper(b, "")
			if err != nil {
				t.Fatal(err)
			}
			tt.row.Condition = "Near Mint"
			tt.row.Buy = 1
			f.price([]Row{tt.row}, 1)
			if (len(f.buylist) == 1) != tt.priced {
				t.Errorf("buylist holds %v, want it priced: %v", f.buylist, tt.priced)
			}
		})
	}
}

func TestPriceCountsSkippedRows(t *testing.T) {
	f, err := NewScraper(gametest.Backend(t, matcher.GamePokemon), "")
	if err != nil {
		t.Fatal(err)
	}
	var last string
	f.logCallback = func(format string, a ...any) { last = fmt.Sprintf(format, a...) }
	f.price([]Row{
		{Condition: "Near Mint", TCGplayerID: "83509", Sell: 1},
		{Condition: "Near Mint", Buy: 1},
		{Condition: "Played", Buy: 1},
		{Condition: "Near Mint", Buy: 1, TCGplayerID: "1"},
	}, 1)
	want := "[F2F] Skipped rows: 1 of an id the datastore lacks, 1 with nothing to price, 2 without an id"
	if last != want {
		t.Errorf("closed on %q, want %q", last, want)
	}
}
