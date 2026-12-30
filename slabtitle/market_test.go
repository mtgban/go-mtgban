package slabtitle

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// fakeMarketMatcher answers one verdict for every row and every product.
type fakeMarketMatcher struct{ verdict Verdict }

func (f fakeMarketMatcher) Match(Row) Verdict { return f.verdict }

type fakeProductMatcher struct{ verdict Verdict }

func (f fakeProductMatcher) Match(ProductRow) Verdict { return f.verdict }

// registerMarketplace gives a game a marketplace reading of the version for
// the length of the test, its matchers answering verdict; the registry is
// restored after.
func registerMarketplace(t *testing.T, game matcher.Game, version string, verdict Verdict) {
	t.Helper()
	old, had := marketMatchers[game]
	marketMatchers[game] = marketMatcher{
		gameMatcher: gameMatcher{version, func(*matcher.Backend) (Matcher, error) {
			return fakeMarketMatcher{verdict}, nil
		}},
		product: func(Matcher) (ProductMatcher, bool) { return fakeProductMatcher{verdict}, true },
	}
	t.Cleanup(func() {
		if had {
			marketMatchers[game] = old
		} else {
			delete(marketMatchers, game)
		}
	})
}

// marketVersionProblems answers, for every marketplace game, what is wrong
// with its version: it must be ebay-<game>-<n>, a family of its own beside the
// game's house family.
func marketVersionProblems() []string {
	var problems []string
	for _, game := range MarketplaceGames() {
		version := MarketplaceVersion(game)
		family, _, err := SplitVersion(version)
		switch {
		case err != nil:
			problems = append(problems, err.Error())
		case family == VersionFamily(game):
			problems = append(problems, fmt.Sprintf("%s: %s shares the house family %s", game, version, family))
		case family != "ebay-"+string(game):
			problems = append(problems, fmt.Sprintf("%s: %s is not ebay-%s-<n>", game, version, game))
		}
	}
	return problems
}

func TestMarketplaceVersionsHaveTheirOwnFamily(t *testing.T) {
	problems := marketVersionProblems()
	if len(problems) > 0 {
		t.Errorf("the registry: %q", problems)
	}

	registerMarketplace(t, matcher.GamePokemon, "ebay-pokemon-1", Verdict{})
	problems = marketVersionProblems()
	if len(problems) > 0 {
		t.Errorf("with ebay-pokemon-1: %q", problems)
	}
	for _, bad := range []string{"pokemon-1", "ebay-onepiece-1", "ebay-pokemon", "pokemon-ebay-1"} {
		registerMarketplace(t, matcher.GamePokemon, bad, Verdict{})
		problems := marketVersionProblems()
		if len(problems) != 1 {
			t.Errorf("with %s: problems = %q, want one", bad, problems)
		}
	}
}

func TestAGameWithoutAMarketplaceReadingIsAnError(t *testing.T) {
	var without []matcher.Game
	for _, game := range Games() {
		if !slices.Contains(MarketplaceGames(), game) {
			without = append(without, game)
		}
	}
	if len(without) == 0 {
		t.Fatal("every game has a marketplace reading: pick another game for this test")
	}
	game := without[0]
	version := MarketplaceVersion(game)
	if version != "" {
		t.Errorf("MarketplaceVersion(%s) = %q, want \"\"", game, version)
	}
	_, err := NewMarketplace(game, nil)
	if err == nil {
		t.Errorf("NewMarketplace(%s) built a matcher", game)
	}
	_, err = NewMarketplaceProduct(game, nil)
	if err == nil {
		t.Errorf("NewMarketplaceProduct(%s) built a matcher", game)
	}

	want := Verdict{Status: Rejected, Reason: "x"}
	registerMarketplace(t, game, "ebay-"+string(game)+"-1", want)
	if !slices.Contains(MarketplaceGames(), game) || MarketplaceVersion(game) != "ebay-"+string(game)+"-1" {
		t.Fatalf("the registered %s is not answered: %v %q", game, MarketplaceGames(), MarketplaceVersion(game))
	}
	listings, err := NewMarketplace(game, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := listings.Match(Row{})
	if got.Status != want.Status || got.Reason != want.Reason {
		t.Errorf("the listing matcher answered %+v, want the registered one's", got)
	}
	products, err := NewMarketplaceProduct(game, listings)
	if err != nil {
		t.Fatal(err)
	}
	got = products.Match(ProductRow{})
	if got.Status != want.Status || got.Reason != want.Reason {
		t.Errorf("the product matcher answered %+v, want the registered one's", got)
	}
}

// marketGamesWithoutTitleMatcher answers the marketplace games with no
// house title matcher.
func marketGamesWithoutTitleMatcher() []matcher.Game {
	var lonely []matcher.Game
	for _, game := range MarketplaceGames() {
		if Version(game) == "" {
			lonely = append(lonely, game)
		}
	}
	return lonely
}

func TestEveryMarketplaceGameHasATitleMatcherToo(t *testing.T) {
	lonely := marketGamesWithoutTitleMatcher()
	if len(lonely) > 0 {
		t.Errorf("marketplace games without a title matcher: %v", lonely)
	}

	registerMarketplace(t, matcher.GameFleshAndBlood, "ebay-fleshandblood-1", Verdict{})
	lonely = marketGamesWithoutTitleMatcher()
	if !slices.Equal(lonely, []matcher.Game{matcher.GameFleshAndBlood}) {
		t.Errorf("with a Flesh and Blood reading: %v, want it alone", lonely)
	}
}

func TestMarketplaceGamesAreSorted(t *testing.T) {
	registerMarketplace(t, matcher.GamePokemon, "ebay-pokemon-1", Verdict{})
	registerMarketplace(t, matcher.GameGundam, "ebay-gundam-1", Verdict{})
	got := MarketplaceGames()
	if !slices.IsSorted(got) || !slices.Contains(got, matcher.GamePokemon) || !slices.Contains(got, matcher.GameGundam) {
		t.Errorf("MarketplaceGames() = %v, want both registered games, sorted", got)
	}
}

func TestALabelCountsOnlyForItsGraders(t *testing.T) {
	grades := gradeWords{owners: map[string][]string{"pristine": {"BGS", "CGC"}}}
	for _, c := range []struct {
		key, grader string
		want        bool
	}{
		{"pristine", "CGC", true},
		{"pristine", "PSA", false},
		{"pristine", "PSA/DNA", false},
		{"gemMint", "PSA", true},
		{"", "TAG", true},
	} {
		got := grades.ownsLabel(c.key, c.grader)
		if got != c.want {
			t.Errorf("ownsLabel(%q, %q) = %v, want %v", c.key, c.grader, got, c.want)
		}
	}
}

func TestADataFileKeyNothingReadsIsAnError(t *testing.T) {
	var file struct {
		Phrases []string `json:"phrases"`
	}
	err := readData("data/pokemon_rejects.json", &file)
	if err == nil || !strings.Contains(err.Error(), "data/pokemon_rejects.json") {
		t.Errorf("readData = %v, want an error naming the file", err)
	}
}

func TestAGameKeepsTheSalesWordsItReadsAsItsOwn(t *testing.T) {
	// A game's own file lists the shared sales words its reading reads as the
	// card's ("ultra rare" names a Yu-Gi-Oh! product): they are no longer cut,
	// and every other shared and own sales word still is.
	shared := marketFile{from: "shared", SalesWords: []string{"grail", "ultra rare", "rare"}}
	own := marketFile{from: "own", SalesWords: []string{"konami"}, KeptWords: []string{"ultra rare"}}
	got := shared.with(own).SalesWords
	if want := []string{"grail", "rare", "konami"}; !slices.Equal(got, want) {
		t.Errorf("sales words %q, want %q", got, want)
	}
	got = shared.with(marketFile{from: "none"}).SalesWords
	if !slices.Equal(got, shared.SalesWords) {
		t.Errorf("a game keeping none cuts %q, want %q", got, shared.SalesWords)
	}
}
