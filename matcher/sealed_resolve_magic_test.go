package matcher_test

import "testing"

// A storefront's plain "Booster Box" for a set the datastore holds only Draft
// and Collector boxes for must not reach another set's plain box: Legends,
// the one set whose whole name is sealed filler, or a set whose name the
// storefront's says all of, as Theros is to Theros Beyond Death, or says all
// the candidate's name says of its set, as Ravnica is to Ravnica: Clue Edition.
func TestResolveSealedStaysOnTheSetNamed(t *testing.T) {
	realDatastore(t)
	b := testBackend

	tests := []struct {
		name    string
		setCode string
		want    string
	}{
		{name: "Throne of Eldraine Booster Box"},
		{name: "Eldraine Booster Box"},
		{name: "Commander Legends Booster Box"},
		{name: "Theros Beyond Death Booster Pack"},
		{name: "Commander Legends: Battle for Baldur's Gate - Commander Deck Display"},
		{name: "Ravnica: Clue Edition Booster Box"},
		{name: "Ravnica Remastered Booster Box"},
		{name: "Magic 2015 (M15) - Deck Builder's Toolkit"},
		{name: "Legends Booster Box", setCode: "LEG", want: "Legends Booster Box"},
		{name: "Legends Italian Booster Pack", setCode: "LEG", want: "Legends Italian Booster Pack"},
		{name: "Commander Legends Draft Booster Box", setCode: "CMR", want: "Commander Legends Draft Booster Box"},
		{name: "Theros Booster Box", setCode: "THS", want: "Theros Booster Box"},
		{name: "Ravnica Booster Box", setCode: "RAV", want: "Ravnica Booster Box"},
		{name: "Magic Deck Builder's Toolkit", setCode: "M10", want: "Magic Deck Builder's Toolkit"},
	}
	for _, tt := range tests {
		uuid, err := b.ResolveSealed(tt.name)
		if tt.want == "" {
			if err == nil {
				t.Errorf("ResolveSealed(%q) = %s, want no match", tt.name, b.UUIDs[uuid].Name)
			}
			continue
		}
		if err != nil {
			t.Errorf("ResolveSealed(%q) = %v, want %s", tt.name, err, tt.want)
			continue
		}
		co := b.UUIDs[uuid]
		if co.Name != tt.want || co.SetCode != tt.setCode {
			t.Errorf("ResolveSealed(%q) = %s [%s], want %s [%s]", tt.name, co.Name, co.SetCode, tt.want, tt.setCode)
		}
	}
}
