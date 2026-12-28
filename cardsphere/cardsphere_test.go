package cardsphere

import (
	"maps"
	"math"
	"testing"

	"github.com/mtgban/go-mtgban/mtgban"
)

func TestGradePrices(t *testing.T) {
	tests := []struct {
		name  string
		offer OfferList
		want  map[mtgban.Condition]float64
	}{
		{
			"each grade follows the index",
			OfferList{MinOffer: 750, MaxOffer: 1000, MinIndex: 1500, MaxIndex: 2000, Conditions: []int{40, 30, 20}},
			map[mtgban.Condition]float64{mtgban.NM: 1000, mtgban.SP: 900, mtgban.MP: 750},
		},
		{
			"a best grade below Near Mint is already discounted",
			OfferList{MinOffer: 900, MaxOffer: 900, MinIndex: 1800, MaxIndex: 1800, Conditions: []int{30}},
			map[mtgban.Condition]float64{mtgban.SP: 900},
		},
		{
			"a printing the site has no price for takes no offer",
			OfferList{MinOffer: 3100, MaxOffer: 3100, MinIndex: 1, MaxIndex: 1, Conditions: []int{40, 30, 20, 10}},
			nil,
		},
		{
			"a capped offer pays every grade the same",
			OfferList{MinOffer: 500, MaxOffer: 500, MinIndex: 1200, MaxIndex: 2000, Conditions: []int{40, 10}},
			map[mtgban.Condition]float64{mtgban.NM: 500, mtgban.HP: 500},
		},
		{
			"several printings leave the price open",
			OfferList{MinOffer: 178, MaxOffer: 350, MinIndex: 1, MaxIndex: 284, Conditions: []int{40}},
			nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := gradePrices(&tt.offer)
			same := maps.EqualFunc(got, tt.want, func(a, b float64) bool {
				return math.Abs(a-b) < 0.01
			})
			if !same {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
