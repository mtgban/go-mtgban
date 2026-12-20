package magic

import (
	"slices"
	"testing"
)

func TestPackLikeRoutesLanguageProducts(t *testing.T) {
	product := func(uuid, name, language string) SealedProduct {
		return SealedProduct{
			UUID:     uuid,
			Name:     name,
			Language: language,
			Contents: map[string][]SealedContent{
				"pack": {{Set: "fbb", Code: "default"}},
			},
		}
	}
	base := &Set{
		Code: "FBB",
		Cards: []Card{
			{
				Number: "1", UUID: "italian-1",
				SourceProducts: map[string][]string{"nonfoil": {"generic", "french", "german"}},
			},
			{Number: "2", UUID: "italian-2"},
		},
		Booster: map[string]Booster{
			"default": {
				Sheets: map[string]Sheet{
					"common": {Cards: map[string]int{"italian-1": 2, "italian-2": 3}, TotalWeight: 5},
				},
			},
		},
		SealedProduct: []SealedProduct{
			product("generic", "Foreign Black Border Booster Pack", ""),
			product("french", "Foreign Black Border French Booster Pack", "French"),
			product("german", "Foreign Black Border German Booster Pack", "German"),
		},
	}
	french := &Set{Code: "FBBFR", Cards: []Card{{Number: "1", UUID: "french-1"}}}
	german := &Set{Code: "FBBDE", Cards: []Card{{Number: "1", UUID: "german-1"}, {Number: "2", UUID: "german-2"}}}
	sets := map[string]*Set{"FBB": base, "FBBFR": french, "FBBDE": german}

	packLike(sets, "FBBFR", "FBB", "French")
	packLike(sets, "FBBDE", "FBB", "German")

	for i, want := range []string{"fbb", "fbbfr", "fbbde"} {
		if got := base.SealedProduct[i].Contents["pack"][0].Set; got != want {
			t.Errorf("product %s points to %s, want %s", base.SealedProduct[i].UUID, got, want)
		}
	}
	for _, tt := range []struct {
		set     *Set
		product string
	}{
		{base, "generic"},
		{french, "french"},
		{german, "german"},
	} {
		if got := tt.set.Cards[0].SourceProducts["nonfoil"]; !slices.Equal(got, []string{tt.product}) {
			t.Errorf("%s sources = %v, want %s", tt.set.Code, got, tt.product)
		}
	}
	for _, tt := range []struct {
		set    *Set
		weight int
	}{
		{base, 5},
		{french, 2},
		{german, 5},
	} {
		sheet := tt.set.Booster["default"].Sheets["common"]
		if sheet.TotalWeight != tt.weight || sheet.Cards[tt.set.Cards[0].UUID] != 2 {
			t.Errorf("%s sheet = %+v, expected weight %d and its own UUID", tt.set.Code, sheet, tt.weight)
		}
	}
}
