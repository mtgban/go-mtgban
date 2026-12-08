package matcher_test

import "testing"

// A storefront's plain "Booster Box" for a set the datastore holds only Draft
// and Collector boxes for must not reach Legends, the one set whose whole name
// is sealed filler.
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
		{name: "Legends Booster Box", setCode: "LEG", want: "Legends Booster Box"},
		{name: "Legends Italian Booster Pack", setCode: "LEG", want: "Legends Italian Booster Pack"},
		{name: "Commander Legends Draft Booster Box", setCode: "CMR", want: "Commander Legends Draft Booster Box"},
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
