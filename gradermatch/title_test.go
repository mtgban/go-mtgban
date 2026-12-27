package gradermatch

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/mtgban/go-mtgban/auctionmatch"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// A card the graders list is written as a house writes a slab's title, its
// empty parts left out.
func TestTitle(t *testing.T) {
	for _, tt := range []struct {
		name string
		card Card
		want string
	}{
		{
			// CGC's Alpha record, as its population service sends it.
			name: "cgc alpha",
			card: Card{Grader: "cgc", Ref: "628", Game: "Magic", SetName: "Limited Edition (Alpha)",
				Name: "Air Elemental", Year: 1993, Description: "Uncommon", Language: "English"},
			want: "1993 Magic The Gathering MTG Limited Edition (Alpha) Air Elemental CGC 10",
		},
		{
			// PSA's brand opens with the game's own words, taken off.
			name: "psa brand",
			card: Card{Grader: "psa", Ref: "1", Game: "Magic", SetName: "MAGIC THE GATHERING FINAL FANTASY COMMANDER",
				Name: "SNAPCASTER MAGE", Variant: "CHOCOBO BUNDLE", Number: "0469", Year: 2025},
			want: "2025 Magic The Gathering MTG FINAL FANTASY COMMANDER CHOCOBO BUNDLE SNAPCASTER MAGE #0469 PSA 10",
		},
		{
			// A language other than English is written as the houses write it.
			name: "japanese",
			card: Card{Grader: "cgc", Ref: "2", Game: "Pokemon", SetName: "Base Set", Name: "Pikachu",
				Number: "25", Year: 1996, Language: "japanese"},
			want: "1996 Pokemon Japanese Base Set Pikachu #25 CGC 10",
		},
		{
			// CGC's set names keep their own words, the game's among them.
			name: "cgc keeps its words",
			card: Card{Grader: "cgc", Ref: "4", Game: "Magic", SetName: "Magic 2010", Name: "Lightning Bolt",
				Number: "146", Year: 2009},
			want: "2009 Magic The Gathering MTG Magic 2010 Lightning Bolt #146 CGC 10",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := Title(tt.card)
			if got != tt.want {
				t.Errorf("Title = %q\nwant    %q", got, tt.want)
			}
		})
	}
}

// A card with no set wording left, no set name or a PSA brand that is only
// the game's words, is not matched: it is unmatched for no_set, and the title
// matcher is never asked.
func TestACardWithNoSetIsNotMatched(t *testing.T) {
	for _, card := range []Card{
		{Grader: "psa", Ref: "3", Game: "Pokemon", SetName: "POKEMON", Name: "PIKACHU", Number: "1"},
		{Grader: "psa", Ref: "4", Game: "Magic", SetName: " MAGIC THE GATHERING ", Name: "BLACK LOTUS"},
		{Grader: "cgc", Ref: "5", Game: "Magic", SetName: "", Name: "Black Lotus", Year: 1993},
	} {
		asked := false
		match := func(slabtitle.Row) slabtitle.Verdict {
			asked = true
			return slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 1}
		}
		got := verdictOf(match, card)
		want := slabtitle.Verdict{Status: slabtitle.Unmatched, Reason: ReasonNoSet}
		if asked || got.Status != want.Status || got.Reason != want.Reason || got.ProductID != 0 {
			t.Errorf("%+v: verdict %+v, matcher asked %v; want %+v, not asked", card, got, asked, want)
		}
	}
}

// composeRevision stays between 1 and 99, so the graders' count in Version
// never reaches into the title matcher's count.
func TestComposeRevisionStaysBelowAHundred(t *testing.T) {
	if composeRevision < 1 || composeRevision > 99 {
		t.Errorf("composeRevision %d is not between 1 and 99", composeRevision)
	}
}

// pinnedAliases is the hash of the alias file's mappings (aliasesHash) at
// composeRevision pinnedRevision. A change to the file moves what cards are
// matched to, so it must raise composeRevision.
const (
	pinnedRevision = 1
	pinnedAliases  = "44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
)

// aliasesHash hashes the alias file's mappings, not its bytes, so its line
// ends and spacing do not count.
func aliasesHash(t *testing.T) string {
	t.Helper()
	read, err := readSetNames()
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(read)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// The alias file is pinned beside composeRevision: changing either alone
// fails. The guard ties composeRevision to the alias file's hash only: a
// change to how Title writes a card in code (its tables and regular
// expressions) is caught by the golden tables, which run only under the
// games' datastores.
func TestComposeRevisionPinsTheAliasFile(t *testing.T) {
	got := aliasesHash(t)
	if got != pinnedAliases || composeRevision != pinnedRevision {
		t.Errorf("data/set_names.json hashes to %s at composeRevision %d; pinned %s at %d. A change to the alias "+
			"file moves verdicts: raise composeRevision, then set pinnedRevision to it and pinnedAliases to %s, "+
			"together", got, composeRevision, pinnedAliases, pinnedRevision, got)
	}
}

// The alias file maps a grader's set name to the one the title matcher reads.
func TestTitleReadsTheSetNameAliases(t *testing.T) {
	saved := setNames
	t.Cleanup(func() { setNames = saved })
	setNames = aliases{"cgc": {"Magic": {"Their Name": "Our Name"}}}
	got := Title(Card{Grader: "cgc", Game: "Magic", SetName: "Their Name", Name: "Card", Number: "1"})
	if want := "Magic The Gathering MTG Our Name Card #1 CGC 10"; got != want {
		t.Errorf("Title = %q, want %q", got, want)
	}
	got = Title(Card{Grader: "psa", Game: "Magic", SetName: "Their Name", Name: "Card", Number: "1"})
	if want := "Magic The Gathering MTG Their Name Card #1 PSA 10"; got != want {
		t.Errorf("another grader's name: Title = %q, want %q", got, want)
	}
}

// The alias file as shipped reads, and names only graders and games known.
func TestTheAliasFileReads(t *testing.T) {
	read, err := readSetNames()
	if err != nil {
		t.Fatal(err)
	}
	for grader, games := range read {
		if grader != "cgc" && grader != "psa" {
			t.Errorf("alias file names grader %q", grader)
		}
		for game := range games {
			if _, known := gameWords[game]; !known {
				t.Errorf("alias file names game %q", game)
			}
		}
	}
}

// Every game with a title matcher has its words, and a version of the
// graders' family over the game's title matcher count.
func TestEveryGameHasWordsAndAVersion(t *testing.T) {
	for _, game := range slabtitle.Games() {
		stored, ok := storedName(game)
		if !ok {
			t.Errorf("%s has no stored name", game)
			continue
		}
		if gameWords[stored].title == "" {
			t.Errorf("%s has no title words", stored)
		}
		family, count, err := slabtitle.SplitVersion(Version(game))
		if err != nil {
			t.Fatal(err)
		}
		_, titleCount, err := slabtitle.SplitVersion(slabtitle.Version(game))
		if err != nil {
			t.Fatal(err)
		}
		if family != "graders-"+string(game) || family != auctionmatch.GraderFamily(game) ||
			count != titleCount*100+composeRevision {
			t.Errorf("Version(%s) = %q", game, Version(game))
		}
	}
	if Version(matcher.GamePalworld) != "" {
		t.Errorf("a game with no title matcher has version %q", Version(matcher.GamePalworld))
	}
}
