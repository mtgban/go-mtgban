package yugioh

import (
	"errors"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// TestNamedReprint pins the reprint sets that carry the first print's
// numbers, told from it by the wording alone.
func TestNamedReprint(t *testing.T) {
	b := gametest.Backend(t, matcher.GameYuGiOh)
	for _, tt := range []struct {
		name, edition, variation, wantSet string
	}{
		{"Dissolverock", "", "LOB-EN031 25th Anniversary Common", "LOB-EN-23050"},
		{"Manga Ryu-Ran", "", "RP01-EN062 Reprint Common", "RP01-23592"},
		{"Batteryman Charger", "Light of Destruction (2024 Reprint)", "LODT-EN030 Common", "LODT-23579"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cardID, err := b.Match(&matcher.InputCard{Name: tt.name, Edition: tt.edition, Variation: tt.variation, Finish: "Unlimited"})
			if err != nil {
				t.Fatal(err)
			}
			co, err := b.GetUUID(cardID)
			if err != nil || co.SetCode != tt.wantSet {
				t.Errorf("got %v (%v), want set %s", co, err, tt.wantSet)
			}
		})
	}
	// A listing naming no reprint does not say which print it is
	_, err := b.Match(&matcher.InputCard{Name: "Dissolverock", Variation: "LOB-EN031 Common", Finish: "Unlimited"})
	var alias *matcher.AliasingError
	if !errors.As(err, &alias) {
		t.Errorf("a bare listing: got %v, want an aliasing error", err)
	}
}
