package facetofacegames

import (
	"errors"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/mtgban/go-mtgban/internal/datastore"
	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"

	_ "github.com/mtgban/go-mtgban/matcher/games"
)

var (
	magicOnce    sync.Once
	magicErr     error
	magicBackend *matcher.Backend
)

// testBackend reads a game's datastore the first time a test asks for it,
// and skips where the run carries none.
func testBackend(t *testing.T, game matcher.Game) *matcher.Backend {
	t.Helper()
	if game != matcher.GameMagic {
		return gametest.Backend(t, game)
	}
	magicOnce.Do(func() {
		path := os.Getenv("ALLPRINTINGS5_PATH")
		if path == "" {
			return
		}
		magicBackend, magicErr = datastore.Read(matcher.GameMagic, path)
	})
	if magicErr != nil {
		t.Fatal(magicErr)
	}
	if magicBackend == nil {
		t.Skip("Need ALLPRINTINGS5_PATH set to run this test")
	}
	return magicBackend
}

func TestAffiliateLink(t *testing.T) {
	const page = "https://facetofacegames.com/products/supper-for-spiders-86-the-hobbit-foil"
	for _, tt := range []struct {
		url, partner, want string
	}{
		{page, "MTGBAN?dt_id=3825885", page + "/MTGBAN?dt_id=3825885"},
		{page + "/", "/MTGBAN?dt_id=3825885", page + "/MTGBAN?dt_id=3825885"},
		{page, "", page},
		{"", "MTGBAN?dt_id=3825885", ""},
	} {
		got := affiliateLink(tt.url, tt.partner)
		if got != tt.want {
			t.Errorf("affiliateLink(%q, %q) = %q, want %q", tt.url, tt.partner, got, tt.want)
		}
	}
}

func TestBuylistLink(t *testing.T) {
	const page = "https://facetofacegames.com/products/supper-for-spiders-86-the-hobbit-foil"
	for _, tt := range []struct {
		url, partner, want string
	}{
		{page, "MTGBAN?dt_id=3825885", page + "/MTGBAN?dt_id=3825885&site=sell"},
		{page, "", page + "?site=sell"},
		{"", "MTGBAN?dt_id=3825885", ""},
	} {
		got := buylistLink(tt.url, tt.partner)
		if got != tt.want {
			t.Errorf("buylistLink(%q, %q) = %q, want %q", tt.url, tt.partner, got, tt.want)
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

func TestFloorGrades(t *testing.T) {
	type offer struct {
		cond  mtgban.Condition
		price float64
	}
	for _, tt := range []struct {
		name         string
		listed, want []offer
	}{
		{
			"a foil's Played fills its SP",
			[]offer{{mtgban.NM, 10}, {mtgban.MP, 6}, {mtgban.HP, 4}},
			[]offer{{mtgban.NM, 10}, {mtgban.SP, 6}, {mtgban.MP, 6}, {mtgban.HP, 4}},
		},
		{
			"nothing below the worst grade offered",
			[]offer{{mtgban.NM, 10}, {mtgban.SP, 6}, {mtgban.MP, 6}},
			[]offer{{mtgban.NM, 10}, {mtgban.SP, 6}, {mtgban.MP, 6}},
		},
		{
			"a better grade paid less takes the worse grade's offer",
			[]offer{{mtgban.NM, 3}, {mtgban.MP, 5}},
			[]offer{{mtgban.NM, 5}, {mtgban.SP, 5}, {mtgban.MP, 5}},
		},
	} {
		f := &FaceToFace{buylist: mtgban.BuylistRecord{}}
		for _, o := range tt.listed {
			err := f.buylist.AddUnique("card", &mtgban.BuylistEntry{Conditions: o.cond, BuyPrice: o.price})
			if err != nil {
				t.Fatal(err)
			}
		}
		f.floorGrades()
		got := f.buylist["card"]
		if len(got) != len(tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
			continue
		}
		for _, want := range tt.want {
			found := slices.ContainsFunc(got, func(e mtgban.BuylistEntry) bool {
				return e.Conditions == want.cond && e.BuyPrice == want.price
			})
			if !found {
				t.Errorf("%s: no %s offer at %v in %v", tt.name, want.cond, want.price, got)
			}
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

// A holo row stays off a printing sold plain alone: TCGplayer sells some holo
// promos so, but the id can as well name a plain card of the holo's.
func TestResolveKeepsAHoloOffAPlainPrinting(t *testing.T) {
	b := testBackend(t, matcher.GamePokemon)
	row := Row{DisplayTitle: "Bastiodon - 14/16 - Promo [ru1-14]", Finish: "Holo", TCGplayerID: "83737"}
	cardID, err := resolve(b, row, nil)
	if !errors.Is(err, matcher.ErrCardWrongFinish) {
		t.Errorf("resolve = %s, %v, want %v", cardID, err, matcher.ErrCardWrongFinish)
	}
}

// A plain row stays off a foil-only printing where the export prices that
// foil under the same product too.
func TestResolveKeepsARowOffAFinishTheExportQuotes(t *testing.T) {
	b := testBackend(t, matcher.GameLorcana)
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
	}{
		{
			"a scryfall id naming another card, overruled by the TCGplayer id",
			matcher.GameMagic,
			Row{DisplayTitle: "Germ Token [10] [Double Masters Tokens] [Non-Foil] / NM", CardName: "Germ Token", Finish: "Non-Foil",
				TCGplayerID: "220051", ScryfallID: "0d4032a7-600c-4b30-a012-fe3cde1be9c9"},
			"T2XM", "10",
		},
		{
			"a token sheet whose scryfall id names one face",
			matcher.GameMagic,
			Row{DisplayTitle: "Zombie Token (11) // Zombie Token (12) [Innistrad Remastered: Tokens] [Non-Foil] / NM",
				CardName: "Zombie Token (11) // Zombie Token (12)", Finish: "Non-Foil",
				TCGplayerID: "610963", ScryfallID: "94a58666-209d-429d-a693-8ca2423a2ad0"},
			"TINR", "11//12",
		},
		{
			"a foreign copy the scryfall id names",
			matcher.GameMagic,
			Row{DisplayTitle: "Akron Legionnaire - Italian [1] [Legends: Italian] [Non-Foil] / HP", CardName: "Akron Legionnaire", Finish: "Non-Foil",
				TCGplayerID: "3789", ScryfallID: "da59b61e-e5be-4a47-ba5a-3b9fdcc7a133"},
			"LEGITA", "1",
		},
		{
			"a reversible card naming one face twice",
			matcher.GameMagic,
			Row{DisplayTitle: "Hallowed Fountain // Hallowed Fountain [347] [Borderless] [Reversible Shock Lands] [Lorwyn Eclipsed] [Non-Foil] / PL",
				CardName: "Hallowed Fountain // Hallowed Fountain", Finish: "Non-Foil",
				TCGplayerID: "656705", ScryfallID: "19cba6be-7291-4788-9241-87dad3b68363"},
			"ECL", "347",
		},
		{
			"a foreign copy reached from the TCGplayer id alone",
			matcher.GameMagic,
			Row{DisplayTitle: "Fellwar Stone - Korean [319] [Fourth Edition Black Border: Korean] [Non-Foil] / PL", CardName: "Fellwar Stone", Finish: "Non-Foil",
				TCGplayerID: "109522"},
			"4BBKO", "319",
		},
		{
			"a language the datastore holds no copy in",
			matcher.GameMagic,
			Row{DisplayTitle: "Borrowing 100,000 Arrows - Chinese [35] [Chinese Portal Three Kingdoms] [Non-Foil] / NM",
				CardName: "Borrowing 100,000 Arrows (Chinese)", Finish: "Non-Foil",
				TCGplayerID: "430", ScryfallID: "3f641b39-664c-4a61-931a-3a1ec0bccf52"},
			"", "",
		},
		{
			"an oversized card under the regular one's ids",
			matcher.GameMagic,
			Row{DisplayTitle: "Two-Headed Dragon - OVERSIZED [Eighth Edition]/PL/NF", CardName: "Two-Headed Dragon", Finish: "Non-Foil",
				TCGplayerID: "11189", ScryfallID: "7fe7c1b5-6077-4b6c-a26b-8201f49dad10"},
			"", "",
		},
		{
			"a foil of a printing sold only nonfoil",
			matcher.GameMagic,
			Row{DisplayTitle: "Bilbo, Unexpected Adventurer [98] [Extended Art] [Battle of Five Armies Co-Op Kit] [The Hobbit: Commander] [Foil] / PL",
				CardName: "Bilbo, Unexpected Adventurer", Finish: "Foil",
				TCGplayerID: "708880", ScryfallID: "c3540c92-60f3-4f32-89f2-4568d9c0fd4c"},
			"", "",
		},
		{
			"an unlimited Base Set holo, a product sold plain",
			matcher.GamePokemon,
			Row{DisplayTitle: "Alakazam - 1/102 - Rare - Unlimited [base1U-1]", Finish: "Holo", TCGplayerID: "42346"},
			"BS", "001",
		},
		{
			"a first edition plain printing",
			matcher.GamePokemon,
			Row{DisplayTitle: "Abra - 43/102 - Common - 1st Edition [base1-43]", Finish: "Non-Holo", TCGplayerID: "107040"},
			"BSS", "043",
		},
		{
			"a ball pattern reverse holo, sold as a holo product",
			matcher.GamePokemon,
			Row{DisplayTitle: "Pinsir - Master Ball Pattern - 003/131 - Common [sv085-003]", Finish: "Reverse Holo", TCGplayerID: "610639"},
			"PRE", "003",
		},
		{
			"a holo-only promo the store calls Non-Holo",
			matcher.GamePokemon,
			Row{DisplayTitle: "Alph Lithograph - ONE - Rare Holo [hgss1-ONE]", Finish: "Non-Holo", TCGplayerID: "83509"},
			"HS", "ONE",
		},
		{
			"a reverse-holo-only promo the store calls Holo",
			matcher.GamePokemon,
			Row{DisplayTitle: "Accelgor - 12/101 - Championships 2011 Promo", Finish: "Holo", TCGplayerID: "213060"},
			"PR-1539", "012",
		},
		{
			"a Duel Terminal card, sold as Limited",
			matcher.GameYuGiOh,
			Row{DisplayTitle: "Adhesion Trap Hole - DT01-EN098 - Duel Terminal Normal Parallel Rare", Finish: "Duel Terminal", TCGplayerID: "81000"},
			"DT01", "DT01-EN098",
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			b := testBackend(t, tt.game)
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
		})
	}
}
