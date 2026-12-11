package slabtitle

import (
	"slices"
	"strings"
	"testing"
)

// gundamHouseCase is a title from a house and the verdict it must end with:
// the product when matched, the reason and candidates otherwise.
type gundamHouseCase struct {
	source, title string
	status        Status
	product       int64
	reason        string
	candidates    []int64
}

// checkGundamHouses matches each case's row from its house and fails each
// whose verdict is not the one given.
func checkGundamHouses(t *testing.T, cases []gundamHouseCase) {
	t.Helper()
	g := gundam(t)
	for _, tt := range cases {
		input := row(tt.title)
		input.Source = tt.source
		got := g.Match(input)
		if got.Status != tt.status || got.ProductID != tt.product || got.Reason != tt.reason ||
			!slices.Equal(got.Candidates, tt.candidates) {
			t.Errorf("%s %q:\n got %s %d %q %v\nwant %s %d %q %v", tt.source, tt.title,
				got.Status, got.ProductID, got.Reason, got.Candidates, tt.status, tt.product, tt.reason, tt.candidates)
		}
	}
}

// Fanatics never writes "++": its "LR+" does not tell a card's LR+ copy from
// its LR++ one (a Fanatics "LR+ Zeong" slab's label reads "Legendary
// Rare++"), so where the card has both the title stays open between them,
// whatever its spelling of "LR+". Alt writes "LR++", so its "LR+" is the LR+.
func TestGundamReadsAFanaticsLRPlusAsEitherPlusCopy(t *testing.T) {
	zeong := "2026 Gundam Card Game Phantom Aria LR+ Zeong #GD04-017 CGC 10 PRISTINE"
	checkGundamHouses(t, []gundamHouseCase{
		{"fanatics", zeong, Ambiguous, 0, ReasonVariant, []int64{691957, 691971}},
		{"alt", zeong, Matched, 691957, "", nil},
		{"alt", "2026 Gundam Card Game Phantom Aria LR++ Zeong #GD04-017 CGC 10 PRISTINE", Matched, 691971, "", nil},
		{"fanatics", "2026 Gundam Phantom Aria Legend Rare Plus Zeong #GD04-017 PSA 10", Ambiguous, 0, ReasonVariant,
			[]int64{691957, 691971}},
		{"fanatics", "2026 Gundam Phantom Aria Legendary Rare+ Zeong #GD04-017 PSA 10", Ambiguous, 0, ReasonVariant,
			[]int64{691957, 691971}},
		{"fanatics", "2026 Gundam Card Game Freedom Ascension LR+ Sazabi #GD05-049 PSA 10 GEM MINT", Ambiguous, 0,
			ReasonVariant, []int64{707547, 707603}},
	})
}

// A Fanatics "LR+" of a card with no LR++ copy names its LR+ as before, and a
// title from it that does write "LR++" reads as any house's.
func TestGundamReadsAFanaticsLRPlusAsTheLRPlusWhereNoLRPlusPlusIsSold(t *testing.T) {
	checkGundamHouses(t, []gundamHouseCase{
		{"fanatics", "2026 Gundam Card Game Freedom Ascension LR+ Gaia Gundam #GD05-034 CGC 10 PRISTINE",
			Matched, 707546, "", nil},
		{"fanatics", "2026 Gundam Card Game Phantom Aria LR+ Victory Gundam #GD04-003 CGC 9 MINT",
			Matched, 691947, "", nil},
		{"fanatics", "2026 Gundam Card Game Phantom Aria LR++ Zeong #GD04-017 CGC 10 PRISTINE",
			Matched, 691971, "", nil},
	})
}

// ST10-006's LR+ is sold in its starter deck and its LR++ in Eternal Nexus:
// the LR++ copy is found by the card's number and name, whatever its set.
func TestGundamReadsAFanaticsLRPlusAsEitherPlusCopyAcrossSets(t *testing.T) {
	phoenix := "2026 Gundam Card Game Generation Pulse LR+ Phoenix Gundam (Power Unleashed) (EX) #ST10-006 CGC 10 GEM MINT"
	checkGundamHouses(t, []gundamHouseCase{
		{"fanatics", phoenix, Ambiguous, 0, ReasonVariant, []int64{702815, 702837}},
		{"alt", phoenix, Matched, 702837, "", nil},
	})
}

// A plain "LR" or "Legend Rare" names no copy beside an LR+ or LR++, from
// any house: the houses write it for the plus copies.
func TestGundamLeavesAPlainLegendRareOpenBesideItsPlusCopies(t *testing.T) {
	checkGundamHouses(t, []gundamHouseCase{
		{"fanatics", "2026 Gundam Card Game Phantom Aria LR Zeong #GD04-017 CGC 10 GEM MINT", Ambiguous, 0,
			ReasonVariant, []int64{684548, 691957, 691971}},
		{"fanatics", "2026 Gundam Card Game Phantom Aria LR Victory Gundam #GD04-003 CGC 10 GEM MINT", Ambiguous, 0,
			ReasonVariant, []int64{689647, 691947}},
		{"alt", "2025 Gundam Newtype Rising Legend Rare Gundam #GD01-001 BGS 10", Ambiguous, 0,
			ReasonVariant, []int64{643150, 645356, 645375}},
	})
}

// A double_plus_unwritten block naming no house, a house the rows do not
// name (unknown, upper case or empty), no rarity, or a rarity the catalog
// does not hold fails the constructor.
func TestGundamDoublePlusUnwrittenIsChecked(t *testing.T) {
	var vocabulary gundamWords
	err := readData("data/gundam_words.json", &vocabulary)
	if err != nil {
		t.Fatal(err)
	}
	block := vocabulary.DoublePlusUnwritten
	if block == nil || !slices.Equal(block.Sources, []string{"fanatics"}) || block.Rarities["LR+"] != "LR++" {
		t.Fatalf("double_plus_unwritten = %+v, want fanatics reading LR+ as LR++ too", block)
	}
	catalog := gundam(t).backend.Rarities
	err = checkDoublePlusUnwritten(block, catalog)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		sources  []string
		rarities map[string]string
		want     string
	}{
		{[]string{"fanatic"}, block.Rarities, `"fanatic"`},
		{[]string{"Fanatics"}, block.Rarities, `"Fanatics"`},
		{[]string{""}, block.Rarities, `""`},
		{nil, block.Rarities, "no house"},
		{block.Sources, nil, "no rarity"},
		{block.Sources, map[string]string{"LR+": "LR+++"}, `"LR+++"`},
		{block.Sources, map[string]string{"LR": "LR++"}, `"LR"`},
	} {
		changed := &doublePlusUnwritten{Sources: tt.sources, Rarities: tt.rarities}
		err = checkDoublePlusUnwritten(changed, catalog)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("sources %q, rarities %v: got %v, want an error naming %s", tt.sources, tt.rarities, err, tt.want)
		}
	}
	if checkDoublePlusUnwritten(nil, catalog) != nil {
		t.Error("no double_plus_unwritten: got an error, want none")
	}
}
