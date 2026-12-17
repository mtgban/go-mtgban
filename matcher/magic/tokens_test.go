package magic

import (
	"slices"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
)

// TestIsToken pins the half of the answer the datastore's own token list
// cannot give: the sets dropped when it is built, and the storefront
// spellings that decorate a carried token. It also pins the names a looser
// heuristic would claim wrongly - real cards whose spelling brushes past a
// token word, and sealed products naming a card count - which belong to
// nobody.
func TestIsToken(t *testing.T) {
	realDatastore(t)
	for _, tt := range []struct {
		name string
		want bool
	}{
		// Only the dropped sets know these
		{"Rules Tip Card", true},
		{"Tip: Something", true},
		{"Build a Deck: Something", true},
		{"Blank", true},
		{"On An Adventure", true},
		{"Magic Minigame: Cats vs Dogs", true},
		{"Arena Code Card", true},
		{"Decklist Card", true},
		{"Innistrad Checklist Card", true},
		// The face of a token the datastore only files whole
		{"Bounty: The Outsider", true},
		{"The Initiative", true},
		// Storefront spellings of a carried token
		{"Angel Token", true},
		{"Angel Token Token", true},
		{"Ajani Steadfast Emblem Token", true},
		// Real cards whose spelling brushes past a token word
		{"Copy Artifact", false},
		{"Copy Enchantment", false},
		{"Copycrook", false},
		{"Pirated Copy", false},
		{"Bounty Agent", false},
		{"Bounty of Might", false},
		{"Bounty Board", false},
		{"Earth's Mightiest Emblem", false},
		{"Tremblement de terre", false},
		{"Stella Lee, Wild Card", false},
		{"Deadpool, Trading Card", false},
		{"Sidequest: Card Collection", false},
		{"Emblem of the Warmind", false},
		{"Leering Emblem", false},
		{"Kavu Monarch", false},
		{"Our Market Research", false},
		{"Lightning Bolt", false},
		// Sealed products naming a card count
		{"Zendikar Six Card Booster Pack", false},
		{"Prophecy Theme Deck Slither", false},
		{"Mirrodin Theme Deck Little Bashers", false},
		{"Secrets of Strixhaven 60-Card Theme Deck Eerie", false},
	} {
		if got := (Rules{}).IsToken(nil, tt.name); got != tt.want {
			t.Errorf("IsToken(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
	// And the same answers through the loaded backend, which is how Match
	// asks: the hook is only reached once the rules are attached.
	if !testBackend.IsToken("Rules Tip Card") {
		t.Error("the backend does not reach the game's own token names")
	}
	if testBackend.IsToken("Lightning Bolt") {
		t.Error("a real card reads as a token")
	}
	var _ matcher.GameRules = Rules{}
}

// TestIsTokenDatastoreAnswersTheRest pins the names the heuristic leaves to
// the datastore: it carries them itself, so the backend reads them as tokens
// without the heuristic claiming them.
func TestIsTokenDatastoreAnswersTheRest(t *testing.T) {
	realDatastore(t)
	for _, name := range []string{
		"Copy",
		"The Monarch",
		"Dungeon of the Mad Mage",
		"Giant Teddy Bear",
		"Ajani Steadfast Emblem",
		"Teferi, Temporal Archmage Emblem",
		"Elspeth, Sun's Champion Emblem",
		"Wrenn and Six Emblem",
	} {
		if (Rules{}).IsToken(nil, name) {
			t.Errorf("IsToken(%q) still answers from the heuristic", name)
		}
		if !testBackend.IsToken(name) {
			t.Errorf("the datastore does not carry %q as a token", name)
		}
	}
}

// TestNarrowedIsTokenReachesRealCards pins the cards the wide heuristic threw
// away before they could be looked up: a face name and a Secret Lair flavor
// name, each of which merely spelled a token word. The matcher only asks
// IsToken once a name misses the canonical index, which is exactly where
// these land, so claiming them meant answering ErrUnsupported instead of
// resolving them.
func TestNarrowedIsTokenReachesRealCards(t *testing.T) {
	realDatastore(t)
	for _, tt := range []struct {
		name, edition, want string
	}{
		// Arcane Signet's Marvel flavor name, tripped Contains("Emblem")
		{"Earth's Mightiest Emblem", "Secret Lair Drop", "b097a7b6-0700-5073-8fca-9572cddac774"},
		// The front face of a Final Fantasy card, tripped Contains("Card ")
		{"Sidequest: Card Collection", "Final Fantasy", "26f46851-383f-5188-949c-9b4fd8c5d05d"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := matcher.InputCard{Name: tt.name, Edition: tt.edition}
			id, err := testBackend.Match(&in)
			if err != nil {
				t.Fatalf("Match(%v) = %v", in, err)
			}
			if id != tt.want {
				co, _ := testBackend.GetUUID(id)
				t.Errorf("Match(%v) = %s (%v), want %s", in, id, co, tt.want)
			}
		})
	}
}

// TestParseCommanderEditionKeepsTokenSets pins the guard that stops a
// carried token set's own name being parsed down to the commander set it
// stems from, which would lose the tokens filed under it.
func TestParseCommanderEditionKeepsTokenSets(t *testing.T) {
	realDatastore(t)
	for _, edition := range []string{
		"Commander 2019 Tokens",
		"March of the Machine Commander Tokens",
	} {
		if got := parseCommanderEdition(testBackend, edition, ""); got != "" {
			t.Errorf("parseCommanderEdition(%q) = %q, want it left alone", edition, got)
		}
	}
}

// TestColorlessTokenListing pins a token listing that names only colorless:
// it answers with the colorless token rather than aliasing it with a colored
// one of the same name.
func TestColorlessTokenListing(t *testing.T) {
	realDatastore(t)

	in := matcher.InputCard{Name: "Spirit", Edition: "Double Masters 2022 Tokens", Variation: "Colorless"}
	id, err := testBackend.Match(&in)
	if err != nil {
		t.Fatal(err)
	}
	co, err := testBackend.GetUUID(id)
	if err != nil {
		t.Fatal(err)
	}
	if co.Number != "2" || len(co.Colors) != 0 {
		t.Errorf("Match(%v) = #%s %v, want the colorless #2", in, co.Number, co.Colors)
	}
}

// TestEmblemNamedFirst pins that an emblem spelled with the word first is
// matched as the datastore names it, and the card opening on the word is not.
func TestEmblemNamedFirst(t *testing.T) {
	realDatastore(t)
	for _, tt := range []struct {
		name, edition, setCode, want string
	}{
		{"Emblem Domri Rade", "Gatecrash", "TGTC", "Domri Rade Emblem"},
		{"Emblem Will Kenrith Token", "BBD", "TBBD", "Will Kenrith Emblem"},
		{"Emblem of the Warmind", "Future Sight", "FUT", "Emblem of the Warmind"},
	} {
		in := matcher.InputCard{Name: tt.name, Edition: tt.edition}
		id, err := testBackend.Match(&in)
		if err != nil {
			t.Errorf("Match(%q) = %v", tt.name, err)
			continue
		}
		co, err := testBackend.GetUUID(id)
		if err != nil || co.SetCode != tt.setCode || co.Name != tt.want {
			t.Errorf("Match(%q) = %v, want %s %s", tt.name, co, tt.setCode, tt.want)
		}
	}
}

// TestTokenPrintingsNewestFirst pins a token's printings in the order every
// card's are in, however the sets were read.
func TestTokenPrintingsNewestFirst(t *testing.T) {
	sets := map[string]*Set{}
	for i, code := range []string{"TAAA", "TBBB", "TCCC", "TDDD"} {
		sets[code] = &Set{
			Code:            code,
			Name:            code,
			ReleaseDateTime: time.Date(2020+i, 1, 1, 0, 0, 0, 0, time.UTC),
			Tokens:          []Card{{Name: "Goblin", Types: []string{"Token"}, Identifiers: map[string]string{}}},
		}
	}
	adjustTokens(sets)

	want := []string{"TDDD", "TCCC", "TBBB", "TAAA"}
	got := sets["TAAA"].Tokens[0].Printings
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
