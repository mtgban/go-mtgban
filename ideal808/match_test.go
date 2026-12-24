package ideal808

import (
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/games"
	"github.com/mtgban/go-mtgban/mtgban"
)

func TestMatch(t *testing.T) {
	for _, tc := range []struct {
		game                                    matcher.Game
		name, set, number, tcgID, finish, wants string
	}{
		{matcher.GameMagic, "Ulamog, the Defiler (Borderless) (Serial Numbered)", "Modern Horizons 3", "383", "555059", "Foil", "Ulamog, the Defiler|MH3|383z|foil"},
		// TCGplayer calls an etched foil's one finish Foil
		{matcher.GameMagic, "Stangg, Echo Warrior (Foil Etched)", "Commander: Dominaria United", "64", "283109", "Foil", "Stangg, Echo Warrior|DMC|64|etched"},
		// A skin's title has both names, and a playtest card's lacks a word
		{matcher.GameMagic, "Academy on the Bay - Minamo, School at Water's Edge (Borderless)", "Star Trek: Stardates", "27", "725250", "Normal", "Minamo, School at Water's Edge|SDS|27|nonfoil"},
		{matcher.GameMagic, "Pick Your Poison (No PW Symbol)", "Mystery Booster: Convention Edition Exclusives", "", "247026", "Normal", "Pick Your Poison Playtest|CMB2|97|nonfoil"},
		// Another card under this one's id
		{matcher.GameMagic, "A Card of Another Name", "Star Trek: Stardates", "999", "725250", "Normal", ""},
		{matcher.GameMagic, "Cloudspire Skycycle Art Card", "Art Series: Aetherdrift", "44", "616221", "Normal", ""},
		{matcher.GameMagic, "No Picture", "Aetherdrift", "1", "", "Normal", ""},

		{matcher.GamePokemon, "Riolu - 010 (Pokemon Center Exclusive)", "ME: Mega Evolution Promo", "010", "656262", "Holofoil", "Riolu|MEP|010|holofoil"},
		{matcher.GamePokemon, "Muk (13)", "Fossil", "13", "44422", "Holofoil", "Muk|FO|13|unlimitedholofoil"},
		{matcher.GameYuGiOh, "Ojama Black Token", `Toys "R" Us Throwdown Promo`, "TKN2-EN003", "71278", "Unlimited", "Token: Ojama|TKN2|TKN2-EN003|unlimited"},
		{matcher.GameYuGiOh, "Pot of Greed", "The Pot Collection", "TBC1-EN001", "488161", "Unlimited", ""},
		{matcher.GameLorcana, "I2I (Enchanted)", "Fabled", "234/204", "651116", "Holofoil", "I2I|9|234|holofoil"},
		{matcher.GameOnePiece, "Uta (SP)", "Awakening of the New Era", "OP01-120", "527038", "Foil", "Uta|OP05|OP02-120|foil"},
		{matcher.GameRiftbound, "Kai'Sa - Survivor (Alternate Art)", "Riftbound Origins", "039a/298", "652813", "Foil", "Kai'Sa|OGN|39a|foil"},
		{matcher.GameFleshAndBlood, "Rok (Marvel)", "Dynasty", "DYN005", "453188", "Cold Foil", "Rok|DYN|DYN005|coldfoil"},
		{matcher.GameGundam, "GFreD (LR++)", "Steel Requiem", "GD03-035", "675689", "Holofoil", "GFreD|GD03|GD03-035|holofoil"},
	} {
		t.Run(string(tc.game)+"/"+tc.name, func(t *testing.T) {
			b := gametest.Backend(t, tc.game)
			cardID, err := match(b, listing{
				product: product{name: tc.name, set: tc.set, number: tc.number, tcgID: tc.tcgID},
				finish:  tc.finish,
			})
			got := ""
			if err == nil {
				co, _ := b.GetUUID(cardID)
				got = co.String()
			}
			if got != tc.wants {
				t.Errorf("got %q, want %q (%v)", got, tc.wants, err)
			}
		})
	}
}

func TestSkippedQuietly(t *testing.T) {
	i, err := NewScraper(&matcher.Backend{Game: matcher.GameMagic})
	if err != nil {
		t.Fatal(err)
	}
	i.logCallback = func(format string, a ...any) {
		t.Errorf("logged: "+format, a...)
	}
	for _, p := range []product{
		{name: "Cloudspire Skycycle Art Card", set: "Art Series: Aetherdrift", tcgID: "616221", description: "English - Near Mint - Normal"},
		{name: "Forest Art Card", set: "Art Series: Aetherdrift", description: "English - Near Mint - Normal"},
		{name: "Mount Doom Art Card (Gold-Stamped Signature)", set: "Promo Pack: The Hobbit", tcgID: "709649", description: "English - Normal"},
		{name: "Code Card - Some Booster Pack", set: "Some Set", tcgID: "1", description: "English - Near Mint - Normal"},
		{name: "Some Deck", set: "Some Set", tcgID: "1", description: "English - Unopened - Normal"},
	} {
		p.price, p.quantity = 1, 1
		i.processRetail(p)
	}
}

func TestBuylistGrades(t *testing.T) {
	b := gametest.Backend(t, matcher.GameRiftbound)
	i, err := NewScraper(b)
	if err != nil {
		t.Fatal(err)
	}
	p := product{
		id: "1", name: "Kai'Sa - Survivor", set: "Riftbound Origins", number: "039/298", tcgID: "652812",
		description: "English - Near Mint - Foil", price: 40, quantity: 2,
	}
	i.processRetail(p)
	p.description, p.price = "English - Foil", 10
	i.processBuylist(p)

	want := map[mtgban.Condition]float64{mtgban.NM: 10, mtgban.SP: 4.75, mtgban.MP: 2.25, mtgban.HP: 0.75}
	for _, entries := range i.buylist {
		if len(entries) != len(want) {
			t.Errorf("got %d grades: %+v", len(entries), entries)
		}
		for _, entry := range entries {
			if entry.BuyPrice != want[entry.Conditions] {
				t.Errorf("%s: got %v, want %v", entry.Conditions, entry.BuyPrice, want[entry.Conditions])
			}
			if entry.PriceRatio != 25 {
				t.Errorf("%s: got a ratio of %v", entry.Conditions, entry.PriceRatio)
			}
		}
	}
	if len(i.buylist) != 1 || len(i.inventory) != 1 {
		t.Errorf("got %d cards sold and %d bought", len(i.inventory), len(i.buylist))
	}
}
