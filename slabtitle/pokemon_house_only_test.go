package slabtitle

import (
	"fmt"
	"testing"
)

func TestPokemonMarketHoldsNothingOnlyTheHouseReads(t *testing.T) {
	// The marketplace reads through a copy of the matcher whose houseOnly is
	// the zero value: every field of it, one added later included, as the
	// printed form of each field is compared, nil against nil.
	p := pokemon(t)
	market := pokemonMarket(t)
	got, zero := fmt.Sprintf("%#v", market.pokemon.houseOnly), fmt.Sprintf("%#v", houseOnly{})
	if got != zero {
		t.Errorf("the marketplace's matcher holds house-only state: %.300s", got)
	}
	if !p.readsStamps || !p.refusesRanges || p.housed == nil || len(p.houseAliases) == 0 ||
		len(p.houseSeries) == 0 || len(p.houseBoxes) == 0 || len(p.houseRarities) == 0 || len(p.finishVariants) == 0 ||
		len(p.nameNumbers) == 0 || len(p.houseBoxTitles) == 0 || len(p.finishWords) == 0 || len(p.seriesFamilies) == 0 ||
		len(p.houseVariantWords) == 0 {
		t.Error("the house matcher misses some of what only the house reading reads")
	}
}

func TestPokemonMarketReadsNoStamp(t *testing.T) {
	// The marketplace never read a stamped copy: a seller's title saying
	// "Stamped", numbered or not, is refused as a variant, as it was before
	// readsStamps was kept with the rest of houseOnly. Seller-style titles,
	// written for the test; Great Tusk ex SVP 072 and Mega Evolution
	// Bulbasaur #133 each have a stamped copy in the catalog. The stamp words
	// are the house matcher's only, with readsStamps.
	p := pokemon(t)
	if p.stampType == "" || len(p.stampWords) == 0 || len(p.stampNegations) == 0 {
		t.Error("the house matcher holds no stamp words")
	}
	market := pokemonMarket(t)
	for _, title := range []string{
		"Great Tusk ex 072 Paldean Fates Stamped Promo PSA 10",
		"Great Tusk ex SVP072 Paldean Fates Stamp PSA 10",
		"Bulbasaur 133/132 Mega Evolution Stamped PSA 10",
		"Mega Evolution Stamped Bulbasaur #133 PSA 9",
		"Great Tusk ex Paldean Fates Stamped Promo PSA 10",
	} {
		got := market.Match(Row{Kind: "listing", Source: "ebay", ID: "x", Game: "pokemon", Title: title})
		if got.Status != Rejected || got.Reason != ReasonVariant {
			t.Errorf("%q: got %s %s %d %v, want rejected variant", title, got.Status, got.Reason, got.ProductID,
				got.Candidates)
		}
	}
}
