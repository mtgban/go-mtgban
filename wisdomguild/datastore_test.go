package wisdomguild

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"

	_ "github.com/mtgban/go-mtgban/matcher/magic"
)

// TestCheapest runs a page's rows through match, as Load does, and checks
// the offer priced per printing and grade.
func TestCheapest(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	wg := NewScraper(b, "")

	type want struct {
		set, number string
		foil        bool
		grade       mtgban.Condition
		price       int
	}
	for _, tc := range []struct {
		file, name, query string
		want              []want
	}{
		// The rows naming no grade, LEA's only one among them, are skipped.
		{"testdata/bolt_alpha_beta.html", "Lightning Bolt", "Lightning Bolt", []want{
			{"LEB", "162", false, mtgban.NM, 70000},
			{"LEB", "162", false, mtgban.SP, 49000},
			{"LEB", "162", false, mtgban.MP, 39999},
			{"LEB", "162", false, mtgban.HP, 69800},
			{"LEB", "162", false, mtgban.PO, 49800},
			{"2ED", "162", false, mtgban.SP, 3499},
			{"2ED", "162", false, mtgban.MP, 2499},
		}},
		// Every row names no set or a frame it does not say which of.
		{"testdata/sheoldred.html", "Sheoldred, the Apocalypse", "Sheoldred, the Apocalypse", nil},
		// Foil and nonfoil rows of the plain printing; the special frames
		// are skipped.
		{"testdata/sheoldred_dmu.html", "Sheoldred, the Apocalypse", "Sheoldred, the Apocalypse", []want{
			{"DMU", "107", false, mtgban.NM, 13000},
			{"DMU", "107", false, mtgban.SP, 13500},
			{"DMU", "107", true, mtgban.NM, 16000},
			{"DMU", "107", true, mtgban.SP, 15840},
		}},
		// The page is filed under Godzilla's name, which IKO's 275 carries.
		{"testdata/zilortha.html", "Zilortha, Strength Incarnate", "Zilortha, Strength Incarnate", []want{
			{"CMM", "366", false, mtgban.NM, 80},
			{"CMM", "366", true, mtgban.NM, 100},
			{"IKO", "275", false, mtgban.NM, 3000},
		}},
	} {
		page := readPage(t, tc.file)
		tg := target{name: tc.name, query: tc.query}
		offers := map[string][]offer{}
		for _, row := range page.Rows {
			wg.collect(offers, tg, row)
		}
		cheapest := priced(offers)

		got := map[want]bool{}
		for key, o := range cheapest {
			co, err := b.GetUUID(key.cardID)
			if err != nil {
				t.Fatal(err)
			}
			got[want{co.SetCode, co.Number, co.Foil, key.grade, o.price}] = true
			if strings.Contains(o.link, "quality%5B%5D=foil") != co.Foil {
				t.Errorf("%s links to %s", co, o.link)
			}
		}
		for _, w := range tc.want {
			if !got[w] {
				t.Errorf("%s: no %+v", tc.name, w)
			}
		}
		if len(got) != len(tc.want) {
			t.Errorf("%s: kept %d offers, want %d: %v", tc.name, len(got), len(tc.want), got)
		}
	}
}

// TestTargets checks the name each card is asked for: a card of two faces
// by its front, a split card whole.
func TestTargets(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	wg := NewScraper(b, "")

	want := map[string]string{
		"Emeritus of Conflict // Lightning Bolt":             "Emeritus of Conflict",
		"Delver of Secrets // Insectile Aberration":          "Delver of Secrets",
		"Bonecrusher Giant // Stomp":                         "Bonecrusher Giant",
		"Mishra, Claimed by Gix // Mishra, Lost to Phyrexia": "Mishra, Claimed by Gix",
		"Fire // Ice":      "Fire // Ice",
		"Commit // Memory": "Commit // Memory",
		"Lightning Bolt":   "Lightning Bolt",
	}
	prices := map[string]float64{}
	sets := map[string]bool{}
	for name := range want {
		uuids, err := b.SearchEquals(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, uuid := range uuids {
			co, err := b.GetUUID(uuid)
			if err != nil {
				t.Fatal(err)
			}
			prices[uuid] = 5
			sets[co.SetCode] = true
		}
	}
	got := map[string]string{}
	for _, tg := range wg.targets(slices.Collect(maps.Keys(sets)), prices) {
		got[tg.name] = tg.query
	}
	for name, query := range want {
		if got[name] != query {
			t.Errorf("%s asked for as %q, want %q", name, got[name], query)
		}
	}
}

func TestFlavorNamed(t *testing.T) {
	wg := NewScraper(gametest.Backend(t, matcher.GameMagic), "")
	if !wg.flavorNamed("Godzilla, King of the Monsters", "Zilortha, Strength Incarnate") {
		t.Error("Zilortha's page not taken for its flavor name")
	}
	if wg.flavorNamed("Lightning Bolt", "Emeritus of Conflict // Lightning Bolt") {
		t.Error("a back face taken for a flavor name")
	}
	// French Badlands is flavor-named for another card.
	if wg.flavorNamed("Desolation", "Badlands") {
		t.Error("a translated flavor name taken")
	}
}

// TestMatch checks the printing a row lands on, or that it finds none: an
// English row in a set printed only in another language, and one marked as a
// special frame where the set holds several, or an etched copy beside it.
func TestMatch(t *testing.T) {
	wg := NewScraper(gametest.Backend(t, matcher.GameMagic), "")
	for _, tc := range []struct {
		name          string
		set           string
		special, foil bool
		number        string
	}{
		{"Badlands", "FBB", false, false, ""},
		{"Lightning Bolt", "4BB", false, false, ""},
		{"Malleable Impostor", "WOC", false, false, "10"},
		{"Malleable Impostor", "WOC", true, false, "46"},
		{"Sheoldred, the Apocalypse", "DMU", true, false, ""},
		{"Bell Borca, Spectral Sergeant", "CMR", true, true, ""},
	} {
		id, err := wg.match(tc.name, Row{Set: tc.set, Language: "ENG", Grade: "NM", Special: tc.special, Foil: tc.foil})
		if tc.number == "" {
			if !errors.Is(err, matcher.ErrUnsupported) {
				t.Errorf("%s in %s: %v, want ErrUnsupported", tc.name, tc.set, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s in %s: %v", tc.name, tc.set, err)
			continue
		}
		co, err := wg.backend.GetUUID(id)
		if err != nil {
			t.Fatal(err)
		}
		if co.SetCode != tc.set || co.Number != tc.number || co.Foil != tc.foil {
			t.Errorf("%s in %s landed on %s", tc.name, tc.set, co)
		}
	}
}
