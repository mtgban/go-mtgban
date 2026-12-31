package magic

import (
	"encoding/json"
	"testing"
)

// A card entry of a sealed product counts toward the one finish its flags
// name, which is how MTGJSON buckets it into sourceProducts. The entries
// are spelled the way MTGJSON publishes them: an etched one carries no foil
// flag, as with the Etched bonus card of a Secret Lair drop.
func TestContentsContainCardFinish(t *testing.T) {
	const uuid = "fb7fcf6c-e9b4-5ac2-be9f-4e55b126f4f5_n"
	for _, tc := range []struct {
		entry string
		want  string
	}{
		{`{"finishes":["nonfoil"],"uuid":"` + uuid + `"}`, "nonfoil"},
		{`{"finishes":["foil"],"foil":true,"uuid":"` + uuid + `"}`, "foil"},
		{`{"etched":true,"finishes":["etched"],"uuid":"` + uuid + `"}`, "etched"},
	} {
		var contents map[string][]SealedContent
		err := json.Unmarshal([]byte(`{"card":[`+tc.entry+`]}`), &contents)
		if err != nil {
			t.Fatal(err)
		}
		for _, finish := range []string{"nonfoil", "foil", "etched"} {
			got := contentsContainCard(nil, contents, uuid, finish)
			if got != (finish == tc.want) {
				t.Errorf("%s as %s: got %v", tc.entry, finish, got)
			}
		}
	}
}

// Countdown foil sources must come from the corresponding kit even when
// collector numbers are not presented in order.
func TestCountdownFoilSources(t *testing.T) {
	cards := []Card{
		{Number: "85", Finishes: []string{"foil"}},
		{Number: "28", Finishes: []string{"foil"}},
		{Number: "84", Finishes: []string{"foil"}, SourceProducts: map[string][]string{"foil": {"marvel"}}},
		{Number: "1", Finishes: []string{"nonfoil", "foil"}, SourceProducts: map[string][]string{"nonfoil": {"encyclopedia"}}},
		{Number: "54", Finishes: []string{"nonfoil", "foil"}, SourceProducts: map[string][]string{"nonfoil": {"marvel"}}},
		{Number: "1993", Finishes: []string{"nonfoil", "foil"}, SourceProducts: map[string][]string{"nonfoil": {"anniversary"}}},
		{Number: "86", Finishes: []string{"foil"}, SourceProducts: map[string][]string{"foil": {"explicit"}}},
		{Number: "114", Finishes: []string{"foil"}},
	}

	fillCountdownFoilSources(cards)

	want := []string{"marvel", "encyclopedia", "marvel", "encyclopedia", "marvel", "anniversary", "explicit", ""}
	for i, card := range cards {
		got := card.SourceProducts["foil"]
		if want[i] == "" {
			if len(got) != 0 {
				t.Errorf("#%s: unexpected foil sources %v", card.Number, got)
			}
		} else if len(got) != 1 || got[0] != want[i] {
			t.Errorf("#%s: foil sources %v, want %s", card.Number, got, want[i])
		}
	}
}
