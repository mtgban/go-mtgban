package magic

import (
	"strings"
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

		"new_n":     matcher.FinishNonfoil,
		"new_f":     matcher.FinishFoil,
		"newfoil_f": matcher.FinishFoil,
		"newetch_e": matcher.FinishEtched,
		"newcopy_a": matcher.FinishNonfoil,
	} {
		b.UUIDs[id] = &matcher.CardObject{Card: matcher.Card{Finish: finish}}
	}

	for id, want := range map[string]string{
		"both":         "both",
		"both_n":       "both",
		"both_f":       "both_f",
		"foilonly_f":   "foilonly",
		"etchedonly_e": "etchedonly",
		"copy_a":       "copy_alt",
		"newcopy_alt":  "newcopy_a",
		"other_alt":    "other_alt",
		"new":          "new_n",
		"newfoil":      "newfoil_f",
		"newetch":      "newetch_e",
		"unknown":      "unknown",
		"":             "",

		// A finish the card is not listed in is not its other one
		"both_e":     "both_e",
		"foilonly_n": "foilonly_n",
		"copy_alt_f": "copy_alt_f",
		"new_e":      "new_e",
	} {
		got := CurrentID(b, id)
		if got != want {
			t.Errorf("CurrentID(%q) = %q, want %q", id, got, want)
		}
	}
}

// A printing's ids stay put when mtgjson adds or drops one of its finishes.
func TestFinishChangeKeepsIDs(t *testing.T) {
	const uuid = "12345678-1234-1234-1234-123456789abc"
	ids := map[string]string{
		matcher.FinishNonfoil: uuid + "_n",
		matcher.FinishFoil:    uuid + "_f",
		matcher.FinishEtched:  uuid + "_e",
	}
	for _, finishes := range [][]string{
		{matcher.FinishNonfoil}, {matcher.FinishFoil}, {matcher.FinishEtched},
		{matcher.FinishNonfoil, matcher.FinishFoil}, {matcher.FinishFoil, matcher.FinishEtched},
		{matcher.FinishNonfoil, matcher.FinishFoil, matcher.FinishEtched},
	} {
		b, err := Load(strings.NewReader(`{"meta":{"version":"5.2.2"},"data":{"TST":{"code":"TST","name":"Test Set",` +
			`"type":"expansion","releaseDate":"2020-01-01","cards":[{"uuid":"` + uuid + `","identifiers":{},"setCode":"TST",` +
			`"name":"Test Bolt","number":"1","rarity":"common","finishes":["` + strings.Join(finishes, `","`) + `"],` +
			`"types":["Instant"],"printings":["TST"],"borderColor":"black","language":"English"}]}}}`))
		if err != nil {
			t.Fatal(err)
		}
		if len(b.GetUUIDs()) != len(finishes) {
			t.Errorf("%v: ids = %v, want one per finish", finishes, b.GetUUIDs())
		}
		for _, finish := range finishes {
			co, err := b.GetUUID(ids[finish])
			if err != nil || co.Finish != finish {
				t.Errorf("%v: %s = %v, %v, want the %s card", finishes, ids[finish], co, err, finish)
			}
		}
	}
}
