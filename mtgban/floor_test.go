package mtgban

import (
	"slices"
	"testing"
)

// TestFloorGrades pins which offer each grade is filed at, vendor by vendor,
// with and without raise, and that a filled grade carries its offer's
// quantity and ids.
func TestFloorGrades(t *testing.T) {
	const cash, credit = "ABU Games", "ABU Games (credit)"
	type offer struct {
		vendor string
		cond   Condition
		price  float64
		id     string
	}
	for _, tt := range []struct {
		name   string
		raise  bool
		listed []offer
		want   []offer
	}{
		{
			// The Secret Lair Swamp 1480 foil at ABU on 2026-11-02, bought at
			// PLD, MP for a foil, and HP.
			"each vendor is floored alone", true,
			[]offer{{cash, MP, 1.33, "mp"}, {cash, HP, 1.2, "hp"}, {credit, MP, 1.66, "mp"}},
			[]offer{
				{credit, NM, 1.66, "mp"}, {cash, NM, 1.33, "mp"},
				{credit, SP, 1.66, "mp"}, {cash, SP, 1.33, "mp"},
				{credit, MP, 1.66, "mp"}, {cash, MP, 1.33, "mp"},
				{cash, HP, 1.2, "hp"},
			},
		},
		{
			"a gap takes the nearest offer below", true,
			[]offer{{cash, NM, 10, "nm"}, {cash, SP, 8, "sp"}, {cash, HP, 5, "hp"}},
			[]offer{{cash, NM, 10, "nm"}, {cash, SP, 8, "sp"}, {cash, MP, 5, "hp"}, {cash, HP, 5, "hp"}},
		},
		{
			"a worse grade than any offered stays empty", true,
			[]offer{{"", NM, 10, "nm"}, {"", MP, 6, "mp"}},
			[]offer{{"", NM, 10, "nm"}, {"", SP, 6, "mp"}, {"", MP, 6, "mp"}},
		},
		{
			// The Chain Veil, Commander Masters 943, at ABU on 2026-11-02:
			// every played grade paid more than NM.
			"raise replaces a better grade paid less", true,
			[]offer{{cash, NM, 3.86, "nm"}, {cash, SP, 5.9, "sp"}, {cash, HP, 5.25, "hp"}},
			[]offer{{cash, NM, 5.9, "sp"}, {cash, SP, 5.9, "sp"}, {cash, MP, 5.25, "hp"}, {cash, HP, 5.25, "hp"}},
		},
		{
			"raise keeps a grade paid the same", true,
			[]offer{{"", NM, 5, "nm"}, {"", SP, 5, "sp"}},
			[]offer{{"", NM, 5, "nm"}, {"", SP, 5, "sp"}},
		},
		{
			// Dark Raichu, Legendary Collection 1st Edition, at Strike Zone.
			"without raise an empty grade is filled", false,
			[]offer{{"", SP, 30, "sp"}},
			[]offer{{"", NM, 30, "sp"}, {"", SP, 30, "sp"}},
		},
		{
			"without raise a better grade paid less is kept", false,
			[]offer{{"", NM, 420, "nm"}, {"", MP, 3500, "mp"}},
			[]offer{{"", NM, 420, "nm"}, {"", SP, 3500, "mp"}, {"", MP, 3500, "mp"}},
		},
		{
			"a second offer at one grade goes when the card changes", true,
			[]offer{{"", NM, 10, "nm"}, {"", NM, 7, "other"}, {"", MP, 6, "mp"}},
			[]offer{{"", NM, 10, "nm"}, {"", SP, 6, "mp"}, {"", MP, 6, "mp"}},
		},
		{
			"a second offer at one grade stays when nothing changes", true,
			[]offer{{"", NM, 10, "nm"}, {"", NM, 7, "other"}},
			[]offer{{"", NM, 10, "nm"}, {"", NM, 7, "other"}},
		},
		{
			"every grade listed in order", true,
			[]offer{{"", NM, 10, "nm"}, {"", SP, 8, "sp"}, {"", MP, 6, "mp"}, {"", HP, 4, "hp"}},
			[]offer{{"", NM, 10, "nm"}, {"", SP, 8, "sp"}, {"", MP, 6, "mp"}, {"", HP, 4, "hp"}},
		},
	} {
		bl := BuylistRecord{}
		for _, o := range tt.listed {
			err := bl.AddRelaxed("card", &BuylistEntry{VendorName: o.vendor, Conditions: o.cond, BuyPrice: o.price, Quantity: 2, InstanceID: o.id})
			if err != nil {
				t.Fatal(err)
			}
		}

		bl.FloorGrades(tt.raise)

		var got []offer
		for _, entry := range bl["card"] {
			got = append(got, offer{entry.VendorName, entry.Conditions, entry.BuyPrice, entry.InstanceID})
			if entry.Quantity != 2 {
				t.Errorf("%s: %s at %s wants %d copies; want 2", tt.name, entry.VendorName, entry.Conditions, entry.Quantity)
			}
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v; want %v", tt.name, got, tt.want)
		}
	}
}
