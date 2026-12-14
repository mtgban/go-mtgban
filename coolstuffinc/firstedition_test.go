package coolstuffinc

import (
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/games"
)

// TestConditionRunReachesTheRun pins the print run this storefront names
// where a condition goes. The catalog files a run as a finish - 945 rows
// carry a first-edition one - so the wording reaches the printing rather
// than being refused.
//
// The spelling has to be exact, which is what matchRun is for: asking for
// the plain run of a card printed in holo answers with the holo of the
// other run, so an answer not carrying the run is refused instead of being
// published as the ordinary printing at a fraction of the price.
//
// Both rows name a set that carries its runs as finishes of itself. Base
// Set does not - its runs are filed as "Base Set (Shadowless)" - so the
// Alakazam row names that shelf, where the run is priced; "Base Set" answers
// only where the catalog hangs the run's skus on the unlimited product too.
func TestConditionRunReachesTheRun(t *testing.T) {
	b := gametest.Backend(t, matcher.GamePokemon)

	for _, tt := range []struct {
		name, edition string
		wantID        string
	}{
		{"Alakazam - 1/102", "Base Set (Shadowless)", "001-102_106996_1steditionholofoil"},
		{"Lapras - 10/62", "Fossil", "10-62_44419_1steditionholofoil"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			finishes := conditionRun("1st Edition  1st Edition ")
			if finishes == nil {
				t.Fatal("the wording named no run")
			}
			card := pokemonListing(b, tt.name, tt.edition, "", false)
			if card == nil {
				t.Fatal("the listing preprocessed to nothing")
			}
			id, err := matchRun(b, card, finishes)
			if err != nil {
				t.Fatalf("matchRun(%q) = %v", tt.name, err)
			}
			if id != tt.wantID {
				t.Errorf("matchRun(%q) = %q, want %q", tt.name, id, tt.wantID)
			}
		})
	}
}

// TestMatchRunRefusesTheOtherRun pins the refusal: a run the card was not
// printed in must not answer with the run it was.
func TestMatchRunRefusesTheOtherRun(t *testing.T) {
	b := gametest.Backend(t, matcher.GamePokemon)

	// Base Set holds only the unlimited run, which answers the listing asked
	// plainly, so the run names nothing the catalog can answer with.
	card := pokemonListing(b, "Charizard - 4/102", "Base Set", "", false)
	if card == nil {
		t.Fatal("the listing preprocessed to nothing")
	}
	plain := *card
	_, err := b.Match(&plain)
	if err != nil {
		t.Fatalf("Match = %v, want the unlimited printing", err)
	}
	id, err := matchRun(b, card, conditionRun("1st Edition"))
	if err == nil {
		co, _ := b.GetUUID(id)
		t.Errorf("matchRun = %q (finish %q), want a refusal", id, co.Finish)
	}
}
