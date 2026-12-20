package sealed_test

import (
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/sealed"
)

// boosterBackend holds one set, AAA, with one booster type drawing count
// cards from sheet in its one layout, published as weighing total, and a card
// for every id in colors, of those colors.
func boosterBackend(sheet matcher.Sheet, count, total int, colors map[string][]string) *matcher.Backend {
	b := &matcher.Backend{
		UUIDs: map[string]*matcher.CardObject{},
		Sets:  map[string]*matcher.Set{},
	}
	for id, identity := range colors {
		b.UUIDs[id] = &matcher.CardObject{Card: matcher.Card{UUID: id, ColorIdentity: identity}}
	}
	booster := matcher.Booster{
		Sheets:              map[string]matcher.Sheet{"common": sheet},
		BoostersTotalWeight: total,
	}
	booster.Boosters = append(booster.Boosters, struct {
		Contents map[string]int `json:"contents"`
		Weight   int            `json:"weight"`
	}{Contents: map[string]int{"common": count}, Weight: 1})
	b.Sets["AAA"] = &matcher.Set{Code: "AAA", Booster: map[string]matcher.Booster{"draft": booster}}
	return b
}

// A draw goes by the weights themselves: a card weighing nothing never comes
// up, and published totals that disagree with them change nothing.
func TestBoosterPicksDrawsByTheWeights(t *testing.T) {
	b := boosterBackend(matcher.Sheet{
		AllowDuplicates: true,
		Cards:           map[string]int{"a": 1, "b": 0, "c": -2},
		TotalWeight:     100,
	}, 3, 7, map[string][]string{"a": nil, "b": nil, "c": nil})

	for range 50 {
		picks, err := sealed.BoosterPicks(b, "AAA", "draft")
		if err != nil {
			t.Fatal(err)
		}
		for _, pick := range picks {
			if pick != "a" {
				t.Fatalf("drew %q from a sheet where only a has weight", pick)
			}
		}
	}
}

// The counts read the same weights the draws do, so a card that is never
// drawn counts for nothing and a wrong published total changes nothing.
func TestSheetCountsGoByTheWeights(t *testing.T) {
	b := boosterBackend(matcher.Sheet{
		Cards:       map[string]int{"a": 1, "b": 0, "c": -2},
		TotalWeight: 100,
	}, 1, 7, map[string][]string{"a": nil, "b": nil, "c": nil})

	counts, err := sealed.BoosterCounts(b, "AAA", "draft")
	if err != nil {
		t.Fatal(err)
	}
	if len(counts) != 1 || counts[0].UUID != "a" || counts[0].ExpectedCount != 1 {
		t.Errorf("counted %+v, want a alone, once", counts)
	}
}

// A color whose cards all weigh nothing cannot fill its balanced slot, which
// is an error to report rather than a draw to attempt.
func TestBoosterPicksRefusesAColorWithNoWeight(t *testing.T) {
	b := boosterBackend(matcher.Sheet{
		AllowDuplicates: true,
		BalanceColors:   true,
		Cards:           map[string]int{"w": 0, "u": 1},
		TotalWeight:     1,
	}, 2, 1, map[string][]string{"w": {"white"}, "u": {"blue"}})

	_, err := sealed.BoosterPicks(b, "AAA", "draft")
	if err == nil {
		t.Fatal("opened a balanced booster whose white cards weigh nothing")
	}
}

// A sheet that allows no duplicates can be drawn to exhaustion: every card
// comes out exactly once, however the weights fall, and asking for one more
// is an error.
func TestBoosterPicksDrawsASheetToExhaustion(t *testing.T) {
	cards := map[string]int{"a": 1, "b": 2, "c": 3, "d": 4, "e": 5, "f": 6, "g": 7, "h": 8}
	colors := map[string][]string{}
	for id := range cards {
		colors[id] = nil
	}
	b := boosterBackend(matcher.Sheet{Cards: cards}, len(cards), 1, colors)

	for range 2000 {
		picks, err := sealed.BoosterPicks(b, "AAA", "draft")
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, pick := range picks {
			seen[pick] = true
		}
		if len(picks) != len(cards) || len(seen) != len(cards) {
			t.Fatalf("drew %v, want each of %d cards once", picks, len(cards))
		}
	}

	b = boosterBackend(matcher.Sheet{Cards: cards}, len(cards)+1, 1, colors)
	_, err := sealed.BoosterPicks(b, "AAA", "draft")
	if err == nil {
		t.Fatal("drew more cards than the sheet holds")
	}
}

// A color-balanced sheet that allows no duplicates draws each card once,
// whether its balanced slots or its free ones drew it, and a multicolor card
// fills one color's slot only.
func TestBoosterPicksBalancedNeverRepeats(t *testing.T) {
	cards := map[string]int{"w": 1, "u": 1, "wu": 100, "x": 1, "y": 1}
	colors := map[string][]string{"w": {"W"}, "u": {"U"}, "wu": {"W", "U"}, "x": nil, "y": nil}
	b := boosterBackend(matcher.Sheet{BalanceColors: true, Cards: cards}, len(cards), 1, colors)

	for range 2000 {
		picks, err := sealed.BoosterPicks(b, "AAA", "draft")
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, pick := range picks {
			seen[pick] = true
		}
		if len(picks) != len(cards) || len(seen) != len(cards) {
			t.Fatalf("drew %v, want each of %d cards once", picks, len(cards))
		}
	}
}
