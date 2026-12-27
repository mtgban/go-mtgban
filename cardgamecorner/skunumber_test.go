package cardgamecorner

import (
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"

	_ "github.com/mtgban/go-mtgban/matcher/magic"
	_ "github.com/mtgban/go-mtgban/matcher/yugioh"
)

func TestSKUDigits(t *testing.T) {
	for sku, want := range map[string]string{
		"DB20128":     "128",
		"RA02V3007":   "007",
		"RA03V1051V2": "051",
		"Y-MF01-001":  "001",
		"TKN":         "",
	} {
		got := skuDigits(sku)
		if got != want {
			t.Errorf("skuDigits(%q) = %q, want %q", sku, got, want)
		}
	}
}

// A listing whose number field the store got wrong is placed by the number
// its SKU ends in, and only where the printing carries it.
func TestMatchBySKUNumber(t *testing.T) {
	b := gametest.Backend(t, matcher.GameYuGiOh)

	tests := []struct {
		desc  string
		card  storeCard
		print string
		want  string
	}{
		{
			"the SKU names the card",
			storeCard{Name: "Winged Minion", Edition: "Dark Beginning 2", Number: "085", Rarity: "Common", SKU: "DB20128"},
			"Unl.", "db2-en128_24260_unlimited",
		},
		{
			"a version appended to the SKU",
			storeCard{Name: "Deep Sea Diva (V.6 - Collectors Rare)", Edition: "Quarter Century Bonanza", Number: "007", Rarity: "Collectors Rare", SKU: "RA03V6004"},
			"First Edition", "ra03-en004_592188_1stedition",
		},
		{
			"the number field agrees",
			storeCard{Name: "Winged Minion", Edition: "Dark Beginning 2", Number: "128", Rarity: "Common", SKU: "DB20128"},
			"Unl.", "",
		},
		{
			"the SKU is wrong too",
			storeCard{Name: "Graff, Malebranche of the Burning Abyss (V.5 - Quarter Century Secret Rare)", Edition: "Quarter Century Stampede", Number: "235", Rarity: "Quarter Century Secret Rare", SKU: "RA04V5235"},
			"First Edition", "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			tt.card.Variants = []storeVariant{{Print: tt.print, Foil: "Non Foil", Language: "EN"}}
			id, found := matchBySKUNumber(b, &tt.card, 0)
			if found != (tt.want != "") || id != tt.want {
				t.Errorf("matchBySKUNumber() = %q, %v, want %q", id, found, tt.want)
			}
		})
	}
}

// A listing on a shelf naming no set is placed by the code its SKU opens
// with, and the printing must carry the very number the SKU ends in.
func TestMatchByShelfCode(t *testing.T) {
	b := gametest.Backend(t, matcher.GameYuGiOh)
	cgc, err := NewScraper(b)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		desc  string
		card  storeCard
		print string
		want  string
	}{
		{
			"the shelf names no set",
			storeCard{Name: "Blue-Eyes White Dragon", Edition: "Power of Chaos: Kaiba the Revenge", Number: "001", Rarity: "Special", SKU: "PCK0001"},
			"Unl.", "pck-001_91481_unlimited",
		},
		{
			"a SKU carrying a version",
			storeCard{Name: "Blue-Eyes White Dragon", Edition: "Power of Chaos: Kaiba the Revenge", Number: "001", Rarity: "Special", SKU: "PCK0001V2"},
			"Unl.", "pck-001_91481_unlimited",
		},
		{
			"another print run",
			storeCard{Name: "Blue-Eyes White Dragon", Edition: "Power of Chaos: Kaiba the Revenge", Number: "001", Rarity: "Special", SKU: "PCK0001"},
			"First Edition", "",
		},
		{
			"the match answers another number",
			storeCard{Name: "Celtic Guardian", Edition: "Power of Chaos: Kaiba the Revenge", Number: "005", Rarity: "Special", SKU: "LOB0005"},
			"Unl.", "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			tt.card.Variants = []storeVariant{{Print: tt.print, Foil: "Non Foil", Language: "EN"}}
			input, err := preprocess(b, &tt.card, 0)
			if err != nil {
				t.Fatal(err)
			}
			id, found := matchByShelfCode(b, &tt.card, 0, *input)
			if found != (tt.want != "") || (found && id != tt.want) {
				t.Errorf("matchByShelfCode() = %q, %v, want %q", id, found, tt.want)
			}
		})
	}

	card := tests[0].card
	card.Variants = []storeVariant{{Print: "Unl.", Foil: "Non Foil", Language: "EN"}}
	input, err := preprocess(b, &card, 0)
	if err != nil {
		t.Fatal(err)
	}
	id, err := matchYuGiOh(cgc, &card, 0, input)
	if err != nil || id != "pck-001_91481_unlimited" {
		t.Errorf("matchYuGiOh() = %q, %v, want pck-001_91481_unlimited", id, err)
	}
}

// A SKU the table places on an etched printing sells it as its foil, next to
// the plain card's non-foil.
func TestEtchedSKU(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for finish, want := range map[string]string{"Foil": "etched", "Non Foil": "nonfoil"} {
		card := storeCard{Name: "Gruul Signet", Number: "288", SKU: "SLDAN0288", Variants: []storeVariant{{Foil: finish, Language: "EN"}}}
		input, err := preprocess(b, &card, 0)
		if err != nil {
			t.Fatal(err)
		}
		id, err := b.Match(input)
		if err != nil {
			t.Errorf("%s: %v", finish, err)
			continue
		}
		co, err := b.GetUUID(id)
		if err != nil || co.SetCode != "SLD" || co.Number != "288" || co.Finish != want {
			t.Errorf("%s landed on %v, want SLD 288 %s", finish, co, want)
		}
	}
}
