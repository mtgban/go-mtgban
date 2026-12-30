package magic

import (
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

func TestCurrentID(t *testing.T) {
	b := &matcher.Backend{UUIDs: map[string]*matcher.CardObject{}}
	for id, finish := range map[string]string{
		"both":       matcher.FinishNonfoil,
		"both_f":     matcher.FinishFoil,
		"foilonly":   matcher.FinishFoil,
		"etchedonly": matcher.FinishEtched,
		"copy_alt":   matcher.FinishNonfoil,

		"new_nf":    matcher.FinishNonfoil,
		"new_f":     matcher.FinishFoil,
		"newfoil_f": matcher.FinishFoil,
		"newetch_e": matcher.FinishEtched,
	} {
		b.UUIDs[id] = &matcher.CardObject{Card: matcher.Card{Finish: finish}}
	}

	for id, want := range map[string]string{
		"both":         "both",
		"both_nf":      "both",
		"both_f":       "both_f",
		"foilonly_f":   "foilonly",
		"etchedonly_e": "etchedonly",
		"copy_alt_nf":  "copy_alt",
		"new":          "new_nf",
		"newfoil":      "newfoil_f",
		"newetch":      "newetch_e",
		"unknown":      "unknown",
		"":             "",

		// A finish the card is not listed in is not its other one
		"both_e":      "both_e",
		"foilonly_nf": "foilonly_nf",
		"copy_alt_f":  "copy_alt_f",
		"new_e":       "new_e",
	} {
		got := CurrentID(b, id)
		if got != want {
			t.Errorf("CurrentID(%q) = %q, want %q", id, got, want)
		}
	}
}
