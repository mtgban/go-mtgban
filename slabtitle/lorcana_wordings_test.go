package slabtitle

import (
	"slices"
	"testing"
)

// The houses' words for how a promotion was handed out name the listed
// promotion and explain a word of it only: "Purchase" beside "Zootopia 2",
// "Movie Gift" for the Moana 2 release card, "Starter Set" for the starter
// set's Rapunzel. On another promotion they stay unexplained, and a title
// naming the expansion's card is not moved to the promotion.
func TestLorcanaReadsTheHousesDistributionWords(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2025 Disney Lorcana Promo Zootopia 2 Purchase Foil Putting It All Together #27 CGC 10 GEM MINT", "27", 0,
			Matched, 662256, "Holofoil", ""},
		{"2024 Disney Lorcana Promo Movie Gift Foil Moana Adventurer Of Land And Sea #26 CGC 10 GEM MINT", "26", 0,
			Matched, 601112, "Cold Foil", ""},
		{"2026 Disney Lorcana Promo Starter Set Glimmer Foil Rapunzel Ethereal Protector #2 CGC 8 NM-MT", "2", 0,
			Matched, 711443, "Holofoil", ""},
		{"2026 Disney Lorcana Starter Set Glimmer Foil Rapunzel Ethereal Protector #2 CGC 10 PRISTINE", "2", 0,
			Matched, 711443, "Holofoil", ""},
		{"2025 Disney Lorcana Promo Movie Gift Foil Putting It All Together #27 CGC 10 GEM MINT", "27", 0,
			Ambiguous, 662256, "", ReasonUnexplained},
		{"2026 Disney Lorcana Promo Purchase Foil Rapunzel Ethereal Protector #2 CGC 10", "2", 0,
			Ambiguous, 711443, "", ReasonUnexplained},
		{"2026 Disney Lorcana Winterspell Movie Gift Rapunzel Ethereal Protector #171 CGC 10", "171", 0,
			Ambiguous, 0, "", ReasonUnexplained},
	})
	for _, tt := range []lorcanaCase{
		{title: "2026 Disney Lorcana Promo Starter Set Pocahontas Guiding The Tribe #3 CGC 10", number: "3"},
		{title: "2026 Disney Lorcana Promo Starter Set Foil Nick Wilde Inquisitive Harbormaster #9 CGC 10", number: "9"},
	} {
		got := lorcana(t).Match(Row{Kind: "sale", Source: "alt", Title: tt.title, Number: tt.number})
		if got.Status == Matched {
			t.Errorf("%q: matched %d, want no match", tt.title, got.ProductID)
		}
	}
}

// "Prerelease" names the promotions the catalog's promotion source gives as
// a prerelease pack's (PromoSourceTags), though their promo types do not
// say so; the expansion's card of the name stays out, and a title naming
// another promotion of the number is still refused. A title naming beside it
// an expansion other than the pack's is not read as that pack's card.
func TestLorcanaReadsPrereleaseFromThePromotionSource(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2026 Disney Lorcana Promo AOTV Prerelease Pocahontas Guiding The Tribe #3 CGC 9 MINT", "3", 0,
			Matched, 705068, "Holofoil", ""},
		{"2026 Disney Lorcana Promo Attack Of The Vine Prerelease Vixey Expert Fisher #4 CGC 10 GEM MINT", "4", 0,
			Matched, 705072, "Holofoil", ""},
		{"2026 Disney Lorcana Promo Hyperia City Prerelease Berlioz Tiny Rascal #14 CGC 10 PRISTINE", "14", 0,
			Matched, 722996, "Holofoil", ""},
		{"2026 Disney Lorcana Promo Prerelease Foil Cinderella Resourceful Traveler #47/P3 CGC 9 MINT", "47", 0,
			Matched, 692479, "Holofoil", ""},
		{"2026 Disney Lorcana Attack Of The Vine Prerelease Pocahontas Guiding The Tribe #12 CGC 9 MINT", "12", 0,
			Rejected, 0, "", ReasonVariant},
		{"2026 Disney Lorcana Promo Prerelease Rapunzel Ethereal Protector #2 CGC 9 MINT", "2", 0,
			Rejected, 0, "", ReasonVariant},
		{"2026 Disney Lorcana Promo Hyperia City Prerelease Nick Wilde Inquisitive Harbormaster #9 CGC 10", "9", 0,
			Matched, 722990, "Holofoil", ""},
		{"2026 Disney Lorcana Promo Attack Of The Vine Prerelease Pocahontas Guiding The Tribe #3 CGC 9", "3", 0,
			Matched, 705068, "Holofoil", ""},
		{"2026 Disney Lorcana Promo Wilds Unknown Prerelease Ariel Curious Traveler #43 CGC 10", "43", 0,
			Matched, 692413, "Holofoil", ""},
	})
	for _, tt := range []lorcanaCase{
		{title: "2026 Disney Lorcana Promo Attack Of The Vine Prerelease Nick Wilde Inquisitive Harbormaster #9 CGC 10",
			number: "9"},
		{title: "2026 Disney Lorcana Promo Hyperia City Prerelease Pocahontas Guiding The Tribe #3 CGC 9", number: "3"},
		{title: "2026 Disney Lorcana Promo Hyperia City Prerelease Ariel Curious Traveler #43 CGC 10", number: "43"},
	} {
		got := lorcana(t).Match(Row{Kind: "sale", Source: "alt", Title: tt.title, Number: tt.number})
		if got.Status == Matched {
			t.Errorf("%q: matched %d, want no match", tt.title, got.ProductID)
		}
	}
}

// "Attack Vine" and "AOTV" name Attack of the Vine!, as "Vine" does.
func TestLorcanaReadsTheHousesNamesOfAttackOfTheVine(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2026 Disney Lorcana Attack Vine Enchanted The Madrigal Family Every Generation CGC 10 PRISTINE", "230", 0,
			Matched, 704721, "Holofoil", ""},
		{"2026 Disney Lorcana AOTV Super Rare Peter Pan & Tinker Bell Fast Friends #60 CGC 10 PRISTINE", "60", 0,
			Ambiguous, 0, "", ReasonPrinting},
	})
}

// A distribution or promotion-source entry the catalog does not bear out is
// left out and reported; a source tag no label names is an error of the list.
func TestLorcanaListsOnlyTheCatalogsProducts(t *testing.T) {
	l := lorcana(t)
	var vocabulary lorcanaWords
	err := readData("data/lorcana_words.json", &vocabulary)
	if err != nil {
		t.Fatal(err)
	}
	_, problems, err := l.listed(vocabulary)
	if err != nil || len(problems) != 0 {
		t.Fatalf("the pinned catalog: problems %q, error %v", problems, err)
	}
	stale := vocabulary
	stale.Distributions = append(slices.Clone(vocabulary.Distributions), vocabulary.Distributions[0])
	stale.Distributions[len(stale.Distributions)-1].Products = []int64{1}
	kept, problems, err := l.listed(stale)
	if err != nil || len(problems) != 1 || len(kept.Distributions) != len(vocabulary.Distributions) {
		t.Errorf("a distribution of product 1: problems %q, error %v", problems, err)
	}
	stale = vocabulary
	stale.PromoSourceTags = append(slices.Clone(vocabulary.PromoSourceTags), vocabulary.PromoSourceTags[0])
	stale.PromoSourceTags[len(stale.PromoSourceTags)-1].Tag = "prerelaese"
	_, _, err = l.listed(stale)
	if err == nil {
		t.Error("listed took the tag \"prerelaese\" no label names")
	}
	stale = vocabulary
	stale.PromoSourceTags = append(slices.Clone(vocabulary.PromoSourceTags), vocabulary.PromoSourceTags[0])
	stale.PromoSourceTags[len(stale.PromoSourceTags)-1].Products = []int64{722990}
	kept, problems, err = l.listed(stale)
	if err != nil || len(problems) != 1 || len(kept.PromoSourceTags) != len(vocabulary.PromoSourceTags) {
		t.Errorf("a Hyperia City pack card as a Wilds Unknown one: problems %q, error %v", problems, err)
	}
}

// A distribution is borne out by each product's catalog promotion source, or
// by an outside source for a product that is the catalog's only promotion of
// its name and version; one stating a source the catalog does not hold, or
// an outside source for a name two promotions share, is left out and
// reported, and one stating both sources is an error of the list.
func TestLorcanaDistributionsAreBorneOut(t *testing.T) {
	l := lorcana(t)
	var vocabulary lorcanaWords
	err := readData("data/lorcana_words.json", &vocabulary)
	if err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]lorcanaDistribution{
		"a catalog source the product's lacks": {Phrases: []string{"starter set"}, Products: []int64{711443},
			CatalogSource: "collection starter set"},
		"an outside source for a shared name": {Phrases: []string{"starter set"}, Products: []int64{650204},
			Source: "a slab's label"},
	} {
		stale := vocabulary
		stale.Distributions = append(slices.Clone(vocabulary.Distributions), bad)
		kept, problems, err := l.listed(stale)
		if err != nil || len(problems) != 1 || len(kept.Distributions) != len(vocabulary.Distributions) {
			t.Errorf("%s: problems %q, error %v", name, problems, err)
		}
	}
	stale := vocabulary
	stale.Distributions = append(slices.Clone(vocabulary.Distributions), lorcanaDistribution{
		Phrases: []string{"starter set"}, Products: []int64{650204},
		CatalogSource: "collection starter set", Source: "a slab's label"})
	_, _, err = l.listed(stale)
	if err == nil {
		t.Error("listed took a distribution stating both sources")
	}
}

// The pinned datastore bears out every entry of the word list: one that no
// longer does fails here, before a run reads its titles without the entry.
func TestThePinnedCatalogBearsOutEveryLorcanaEntry(t *testing.T) {
	problems := lorcana(t).CatalogProblems()
	if len(problems) != 0 {
		t.Errorf("catalog problems: %q", problems)
	}
}
