package slabtitle

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/lorcana"
)

// lorcana builds the matcher from the Lorcana datastore, skipping the test
// where the run carries none.
func lorcana(t *testing.T) *Lorcana {
	t.Helper()
	l, err := NewLorcana(gametest.Backend(t, matcher.GameLorcana))
	if err != nil {
		t.Fatalf("NewLorcana: %v", err)
	}
	return l
}

// lorcanaCase is a row and the verdict it must end with: the product and
// printing when matched, the reason otherwise. number and year are the
// house's stated card number and year, "" and 0 for none. A title naming no
// grader is read as Alt's, whose slab is a PSA 10 in its own columns.
type lorcanaCase struct {
	title    string
	number   string
	year     int
	status   Status
	product  int64
	printing string
	reason   string
}

// checkLorcana matches each case's row and fails each whose verdict is not
// the one given. An ambiguous case with a product wants it as the one
// candidate.
func checkLorcana(t *testing.T, l *Lorcana, cases []lorcanaCase) {
	t.Helper()
	for _, tt := range cases {
		stated := row(tt.title)
		stated.Number, stated.Year = tt.number, tt.year
		if parseTitle(t, tt.title).Grader == "" {
			// Alt states the slab in columns of its own.
			stated.Grader, stated.Grade = "PSA", 10
		}
		got := l.Match(stated)
		product := got.ProductID
		if tt.status == Ambiguous && tt.product != 0 && len(got.Candidates) == 1 {
			product = got.Candidates[0]
		}
		if got.Status != tt.status || product != tt.product || got.Printing != tt.printing || got.Reason != tt.reason {
			t.Errorf("%q (stated %q %d):\n got %s %d %q %q (candidates %v)\nwant %s %d %q %q", tt.title, tt.number,
				tt.year, got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.status, tt.product,
				tt.printing, tt.reason)
		}
	}
}

// checkLorcanaCandidates matches a title and fails where the verdict's
// candidates are not those given.
func checkLorcanaCandidates(t *testing.T, l *Lorcana, title string, want []int64) {
	t.Helper()
	if got := l.Match(row(title)); !slices.Equal(got.Candidates, want) {
		t.Errorf("%q: candidates %v, want %v (%s %s)", title, got.Candidates, want, got.Status, got.Reason)
	}
}

func TestLorcanaMatchesAProductAndItsPrinting(t *testing.T) {
	l := lorcana(t)
	got := l.Match(row("2023 Disney Lorcana Rise Of The Floodborn Cold Foil Tiana Celebrating Princess #196 CGC 10 GEM"))
	if got.Status != Matched || got.ProductID != 516398 || got.Printing != "Cold Foil" {
		t.Fatalf("got %s %d %q (%s), want matched 516398 Cold Foil", got.Status, got.ProductID, got.Printing, got.Reason)
	}
	at := slices.IndexFunc(l.byDigits["196"], func(c *lorcanaCard) bool { return c.product == 516398 })
	if at < 0 || got.CardID != l.byDigits["196"][at].card.FoilUUIDs["coldfoil"] {
		t.Errorf("CardID = %q, want the product's cold foil printing", got.CardID)
	}
	if got.Grader != "CGC" || got.Grade != 10 || got.GradeLabel != LabelGemMint || got.Method != methodNumberNameSet ||
		got.Score != 1 {
		t.Errorf("slab and method = %s %v %s %s %v", got.Grader, got.Grade, got.GradeLabel, got.Method, got.Score)
	}
}

// The houses write a card's character and version in either order, with or
// without the dash, or the character alone where the number and set leave
// one card; a version written in part ("High Sultan" of "High Sultan of
// Lorcana") is the version only by its opening words.
func TestLorcanaReadsANameInEitherOrder(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2023 Disney Lorcana the First Chapter Carefree Surfer Enchanted Stitch #206", "206", 0, Matched, 510152, "Holofoil", ""},
		{"2023 Disney Lorcana The First Chapter Enchanted Stitch Carefree Surfer #206 PSA 10", "", 0, Matched, 510152, "Holofoil", ""},
		{"2023 Disney Lorcana the First Chapter Mickey Mouse - Steamboat Pilot #89 CGC 10", "", 0, Ambiguous, 492709,
			"", ReasonPrinting},
		{"2023 Disney Lorcana the First Chapter Rapunzel #18 PSA 10", "", 0, Ambiguous, 506836, "", ReasonPrinting},
		{"2025 Disney Lorcana Promo Set Championship Top 8 Jafar High Sultan #33 CGC 9 MINT", "33", 0, Matched, 634261, "Holofoil", ""},
		// "Sultan" alone is not the version's opening words.
		{"2025 Disney Lorcana Promo Set Championship Top 8 Jafar Sultan #33 CGC 9 MINT", "33", 0, Ambiguous, 0, "", ReasonUnexplained},
		// Nor is one opening word of a longer version.
		{"2025 Disney Lorcana Promo Set Championship Top 8 Jafar High #33 CGC 9 MINT", "33", 0, Ambiguous, 0, "", ReasonUnexplained},
		// A version's opening words that are its set's name do not hide the
		// set: "Treasure Mountain - Azurite Sea Island".
		{"2024 Disney Lorcana Azurite Sea Enchanted Treasure Mountain #222 PSA 10 GEM MINT", "222", 0, Matched, 593162, "Holofoil", ""},
		// A misspelt version is words the card does not account for.
		{"2025 Disney Lorcana Promo Set Championship Top 8 Hiro Hamada Armor Desinger #24B CGC 9 MINT", "24B", 0, Ambiguous, 0, "", ReasonUnexplained},
		{"2026 Disney Lorcana Attack of the Vine Iconic Lilo/Stitch #244", "244", 0, Matched, 702666, "Holofoil", ""},
	})
}

// An expansion's card sold plain and in foil, under a title naming no
// finish, is either, whatever the grader. "Foil" names the card's one foil
// printing, and a finish the card is not sold in refuses. The chase finish words ("Rainbow", "Holo", "Glimmer") are a
// chase print's or a promotion's only.
func TestLorcanaReadsTheFinishOfAnExpansionsCard(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2023 Disney Lorcana The First Chapter Elsa Spirit Of Winter #42 PSA 10", "", 0, Ambiguous, 507512, "",
			ReasonPrinting},
		{"2023 Disney Lorcana The First Chapter Cruella De Vil Miserable As Usual #72 CGC 9.5 MINT+", "72", 0,
			Ambiguous, 492703, "", ReasonPrinting},
		{"2023 Disney Lorcana The First Chapter Cruella De Vil Miserable As Usual #72 BGS 9.5", "72", 0, Ambiguous, 0, "", ReasonPrinting},
		{"2023 Disney Lorcana The First Chapter Cruella De Vil Miserable As Usual #72 SGC 10", "72", 0, Ambiguous, 0, "", ReasonPrinting},
		{"2023 Disney Lorcana The First Chapter Cold Foil Cruella De Vil Miserable As Usual #72 BGS 9.5", "72", 0, Matched, 492703, "Cold Foil", ""},
		{"2023 Disney Lorcana The First Chapter Foil Elsa Spirit Of Winter #42 PSA 10", "", 0, Matched, 507512, "Cold Foil", ""},
		{"2023 Disney Lorcana The First Chapter Cold Foil Elsa Spirit Of Winter #42 PSA 10", "", 0, Matched, 507512, "Cold Foil", ""},
		{"2023 Disney Lorcana The First Chapter Holo Elsa Spirit Of Winter #42 PSA 10", "", 0, Ambiguous, 0, "", ReasonUnexplained},
		{"2023 Disney Lorcana The First Chapter Cold Foil Elsa Spirit Of Winter #207 PSA 10", "", 0, Ambiguous, 0, "", ReasonPrinting},
		{"2024 Disney Lorcana Illumineer's Quest Deep Trouble Foil Minnie Mouse #12 PSA 10", "", 0, Ambiguous, 0, "", ReasonPrinting},
		// Simba is sold plain, in cold foil and in a rainbow holofoil:
		// "Foil" names two of them.
		{"2025 Disney Lorcana Whispers In The Well Foil Simba King in the Making #20 PSA 10", "", 0, Ambiguous, 0, "", ReasonPrinting},
		{"2025 Disney Lorcana Whispers In The Well Simba King in the Making #20 PSA 10", "", 0, Ambiguous, 657894, "",
			ReasonPrinting},
		{"2025 Disney Lorcana Whispers In The Well Holofoil Simba King in the Making #20 PSA 10", "", 0, Matched, 657894, "Holofoil", ""},
		{"2025 Disney Lorcana Whispers In The Well Rainbow Foil Simba King in the Making #20 PSA 10", "", 0, Ambiguous, 0, "", ReasonUnexplained},
		{"2025 Disney Lorcana Fabled Glimmer Foil Ariel Singing Mermaid #15 CGC 10", "", 0, Ambiguous, 0, "", ReasonUnexplained},
		{"2025 Disney Lorcana Whispers In The Well Cold Foil Simba King in the Making #20 PSA 10", "", 0, Matched, 657894, "Cold Foil", ""},
		{"2023 Disney Lorcana The First Chapter Rainbow Foil Elsa #207 CGC 10 PRISTINE", "", 0, Matched, 510153, "Holofoil", ""},
		// Flynn Rider's one foil is TCGplayer's freeform Holofoil, which the
		// houses call "Cold Foil".
		{"2025 Disney Lorcana Whispers In The Well Cold Foil Flynn Rider #81 CGC 10 GEM MINT", "81", 0, Matched, 659452, "Holofoil", ""},
		{"2025 Disney Lorcana Whispers In The Well Foil Flynn Rider #81 CGC 10 GEM MINT", "81", 0, Matched, 659452, "Holofoil", ""},
		// A promotion sold in Holofoil alone is not a "Cold Foil".
		{"2026 Disney Lorcana Promo Wilds Unknown OP Kit Cold Foil Will O' The Wisp #51 CGC 10 PRISTINE", "51", 0, Ambiguous, 0, "", ReasonPrinting},
	})
}

// A promotion sold plain and in foil ("Cinderella - Stouthearted", 3/C1) is
// a participation copy or a prize, and the titles do not show which a
// silent one is: only a finish word, a placing (the prize) or
// "Participation" settles it.
func TestLorcanaLeavesAPromotionsPrintingToItsWords(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2024 Disney Lorcana Promo Challenge Cinderella Stouthearted #3 PSA 10", "", 0, Ambiguous, 0, "", ReasonPrinting},
		{"2024 Disney Lorcana Challenge Promo Top Prize Cinderella Stouthearted #3 PSA 10", "", 0, Matched, 544502, "Holofoil", ""},
		{"2024 Disney Lorcana Challenge Promo Participation Cinderella Stouthearted #3 PSA 10", "", 0, Matched, 544502, "Normal", ""},
		{"2024 Disney Lorcana Promo Challenge Holo Cinderella Stouthearted #3 PSA 10", "", 0, Matched, 544502, "Holofoil", ""},
		{"2024 Disney Lorcana Promo Challenge Non Foil Cinderella Stouthearted #3 PSA 10", "", 0, Matched, 544502, "Normal", ""},
	})
}

// A title that names no finish leaves a card sold plain and foil undecided,
// whatever the grader; a finish word, or a card sold one way, decides.
func TestLorcanaLeavesASilentTitleAmbiguous(t *testing.T) {
	maleficent := "2023 Disney Lorcana The First Chapter %sMaleficent Monstrous Dragon #113 %s"
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{fmt.Sprintf(maleficent, "", "PSA 10 GEM MINT"), "", 0, Ambiguous, 492706, "", ReasonPrinting},
		{fmt.Sprintf(maleficent, "", "CGC 9.5"), "", 0, Ambiguous, 492706, "", ReasonPrinting},
		{fmt.Sprintf(maleficent, "", "BGS 10"), "", 0, Ambiguous, 492706, "", ReasonPrinting},
		{fmt.Sprintf(maleficent, "Cold Foil ", "PSA 10"), "", 0, Matched, 492706, "Cold Foil", ""},
		{fmt.Sprintf(maleficent, "Foil ", "PSA 10"), "", 0, Matched, 492706, "Cold Foil", ""},
		{fmt.Sprintf(maleficent, "Non Foil ", "PSA 10"), "", 0, Matched, 492706, "Normal", ""},
		// Enchanted cards are sold as a Holofoil only.
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #207 PSA 10", "", 0, Matched, 510153, "Holofoil",
			""},
	})
}

// A serial-numbered copy is never matched: named by a word or by its serial,
// it is left ambiguous for its variant.
func TestLorcanaDoesNotMatchASerialNumberedCopy(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2024 Disney Lorcana Promo Serialized Mickey Mouse Brave Little Tailor #5 PSA 10", "", 0, Ambiguous, 554628,
			"", ReasonVariant},
		{"2024 Disney Lorcana Promo Mickey Mouse Brave Little Tailor #5 /99 PSA 10", "", 0, Ambiguous, 554628, "",
			ReasonVariant},
		// Every copy of the D23 run carries "/900": a print run, no serial.
		{"2022 Disney Lorcana D23 Expo Mickey Mouse #1 /900 PSA 10", "", 0, Matched, 454233, "Normal", ""},
	})
}

// A stated number that disagrees with the title's is a number_mismatch,
// unless both numbers end the same other way: a word neither card explains.
func TestLorcanaAnswersANumberMismatchThroughDisagreement(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #42 PSA 10", "207", 0, Ambiguous, 0, "",
			ReasonNumberMismatch},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter Bogus #42 PSA 10", "207", 0, Ambiguous, 0, "",
			ReasonUnexplained},
	})
}

// TCGplayer sells some cards' foil as a product of its own (the twin): one
// card in two finishes. A foil word names the foil's product, "Non Foil" the
// plain one, and silence neither, whatever the grader.
func TestLorcanaReadsATwinsFinish(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2025 Disney Lorcana Reign of Jafar Foil Louie One Cool Duck #1 PSA 10", "", 0, Matched, 633427, "Cold Foil", ""},
		{"2025 Disney Lorcana Reign of Jafar Non Foil Louie One Cool Duck #1 PSA 10", "", 0, Matched, 631349, "Normal",
			""},
		{"2025 Disney Lorcana Reign of Jafar Louie One Cool Duck #1 PSA 10", "", 0, Ambiguous, 0, "", ReasonPrinting},
		{"2025 Disney Lorcana Reign of Jafar Louie One Cool Duck #1 BGS 10", "", 0, Ambiguous, 0, "", ReasonPrinting},
		{"2026 Disney Lorcana Wilds Unknown Cold Foil Snow White Merry As The Morning #37 CGC 9.5", "37", 0, Matched, 692015, "Cold Foil", ""},
		{"2026 Disney Lorcana Wilds Unknown Non Foil Fauna Good-Natured Fairy #140 BGS 8", "", 0, Matched, 692060, "Normal", ""},
		{"2026 Disney Lorcana Wilds Unknown Cold Foil Non Foil Fauna Good-Natured Fairy #140 CGC 8", "", 0, Ambiguous, 0, "", ReasonPrinting},
	})
}

// A rarity word must be the product's own.
func TestLorcanaReadsTheRarityAsTheProducts(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2023 Disney Lorcana The First Chapter Enchanted Elsa Spirit Of Winter #42 PSA 10", "", 0, Ambiguous, 0, "", ReasonUnexplained},
		{"2023 Disney Lorcana The First Chapter Legendary Elsa Spirit Of Winter #207 PSA 10", "", 0, Ambiguous, 0, "", ReasonUnexplained},
		{"2023 Disney Lorcana The First Chapter Legendary Elsa Spirit Of Winter #42 PSA 10", "", 0, Ambiguous, 507512,
			"", ReasonPrinting},
		{"2023 Disney Lorcana The First Chapter SR Mickey Mouse Wayward Sorcerer #51 CGC 9 MINT", "51", 0, Ambiguous,
			492369, "", ReasonPrinting},
		{"2023 Disney Lorcana The First Chapter Epic Mickey Mouse Wayward Sorcerer #51 CGC 9 MINT", "51", 0, Ambiguous, 0, "", ReasonUnexplained},
	})
}

// A label the title names that no product of its number and name carries
// is a copy the catalog does not sell.
func TestLorcanaRefusesAVariantNoProductCarries(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2023 Disney Lorcana The First Chapter Oversized Elsa Spirit Of Winter #42 PSA 10", "", 0, Rejected, 0, "", ReasonVariant},
		{"2025 Disney Lorcana Promo Winner Hiro Hamada Armor Designer #24B CGC 10", "", 0, Rejected, 0, "", ReasonVariant},
		{"2026 Disney Lorcana Promo Set Championship Participation Tinker Bell Snowflake Collector #34 CGC 10", "", 0, Rejected, 0, "", ReasonVariant},
		// The catalog keeps no league tag on Anna - Ice Breaker.
		{"2025 Disney Lorcana Promo LGS Cold Foil Anna Ice Breaker #19 CGC 8.5 NM-MT+", "19", 0, Rejected, 0, "", ReasonVariant},
	})
}

// A product carrying a tag a title must name (serial-numbered, oversized,
// errata, extended art) is never the card a title names by its name, unless
// every product of its set carries it; and a label the title names must not
// be one the product never carries.
func TestLorcanaNeverTakesATaggedCopyTheTitleDoesNotName(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2024 Disney Lorcana Promo Mickey Mouse Brave Little Tailor #5 PSA 10", "", 0, Ambiguous, 0, "", ReasonVariant},
		{"2024 Disney Lorcana Promo Serialized Mickey Mouse Brave Little Tailor #5 PSA 10", "", 0, Ambiguous, 554628,
			"", ReasonVariant},
		{"2023 Disney Lorcana The First Chapter Hades King of Olympus #5 PSA 10", "", 0, Ambiguous, 485364, "",
			ReasonPrinting},
		{"2023 Disney Lorcana The First Chapter Oversized Hades King of Olympus #5 PSA 10", "", 0, Matched, 516775, "Cold Foil", ""},
		{"2023 Disney Lorcana Rise of the Floodborn Elsa Gloves Off #39 PSA 10", "", 0, Ambiguous, 516333, "",
			ReasonPrinting},
		{"2023 Disney Lorcana Rise of the Floodborn Errata Elsa Gloves Off #39 PSA 10", "", 0, Ambiguous, 618771, "",
			ReasonPrinting},
		// Every Disney100 card is an alternate art: the set's name says so.
		{"2023 Disney Lorcana Disney100 Promo Foil Elsa Gloves Off #19 CGC 10 PRISTINE", "19", 0, Matched, 516452, "Holofoil", ""},
		// 33/P3 is the participation copy, never a top 8's.
		{"2026 Disney Lorcana Promo Set Championship Top 8 Tinker Bell Snowflake Collector #33 CGC 10", "", 0, Ambiguous, 0, "", ReasonVariant},
		{"2026 Disney Lorcana Promo Set Championship Participation Woody Jungle Guide #53 CGC 9 MINT", "53", 0, Matched, 692485, "Normal", ""},
		{"2026 Disney Lorcana Promo Set Championship Top 8 Woody Jungle Guide #54 CGC 10 GEM MINT", "54", 0, Matched, 692486, "Holofoil", ""},
	})
}

// Of products the title's number, set and name leave together, a tag some
// carry and others do not must be named or ruled out: silence chooses none
// of them. The catalog holds no such pair today, so the matcher is built by
// hand.
func TestLorcanaSilenceCannotChooseBetweenCopies(t *testing.T) {
	plain := &lorcanaCard{card: &matcher.Card{Language: languageEnglish}, set: "DLPC", tags: []string{"organizedplay"}}
	prize := &lorcanaCard{card: &matcher.Card{Language: languageEnglish}, set: "DLPC", tags: []string{"organizedplay", "top8"}}
	l := &Lorcana{
		labels:       []lorcanaLabel{{phrase: "top 8", tags: []string{"top8"}}, {phrase: "league", not: []string{"top8"}}},
		treatments:   map[string]bool{},
		neverImplied: map[string]bool{},
		setWide:      map[string]map[string]bool{},
	}
	group := []*lorcanaCard{plain, prize}
	if l.titled(plain, "promo", group, lorcanaReading{}, "") || l.titled(prize, "promo", group, lorcanaReading{}, "") {
		t.Error("a title naming neither copy took one")
	}
	if l.titled(plain, "promo top 8", group, lorcanaReading{}, "") || !l.titled(prize, "promo top 8", group, lorcanaReading{}, "") {
		t.Error("\"Top 8\" did not take the top 8's copy alone")
	}
	if !l.titled(plain, "promo league", group, lorcanaReading{}, "") || l.titled(prize, "promo league", group, lorcanaReading{}, "") {
		t.Error("a word ruling the top 8 out did not take the other copy alone")
	}
	if !l.titled(prize, "promo", []*lorcanaCard{prize}, lorcanaReading{}, "") {
		t.Error("a product alone under its number was refused for a tag its number names")
	}
	// Copies told apart only by a treatment are not told apart at all.
	lava := &lorcanaCard{card: &matcher.Card{Language: languageEnglish}, set: "DLPC", tags: []string{"organizedplay", "lava"}}
	l.treatments["lava"] = true
	if !l.titled(plain, "promo", []*lorcanaCard{plain, lava}, lorcanaReading{}, "") ||
		!l.titled(lava, "promo", []*lorcanaCard{plain, lava}, lorcanaReading{}, "") {
		t.Error("a treatment set two copies apart")
	}
}

// Where each copy under a number carries a tag of its own, a title naming
// one copy's own tag and none of another's names that copy; "Challenge"
// inside a longer label is that label's word, and "Challenge" alone, which
// both prizes are, names neither. A serial-numbered prize still needs its
// serial named, and is then left ambiguous for its serial.
func TestLorcanaNamesTheCopyWhoseOwnTagTheTitleNames(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2025 Disney Lorcana Promo Serialized Challenge Top 8 Hades Dark Usurper #28 PSA 10", "", 0, Ambiguous, 729853,
			"", ReasonVariant},
		{"2025 Disney Lorcana Promo Serialized Challenge Winner Hades Dark Usurper #28 PSA 10", "", 0, Ambiguous,
			729854, "", ReasonVariant},
		{"2025 Disney Lorcana Promo Serialized Challenge Hades Dark Usurper #28 PSA 10", "", 0, Ambiguous, 0, "", ReasonVariant},
		{"2025 Disney Lorcana Promo Challenge Top 8 Hades Dark Usurper #28 PSA 10", "", 0, Ambiguous, 0, "", ReasonVariant},
		{"2025 Disney Lorcana Promo Challenge World Championship Top 8 Hades Dark Usurper #29 /8 PSA 10", "", 0,
			Ambiguous, 729855, "", ReasonVariant},
	})
}

// A placing ("Top 32", "Top Prize", "Winner") is never the participation
// copy of its promotion, whether the catalog tags that copy so or it is the
// plain copy of a number whose prize is another product; "Participation"
// names that plain copy.
func TestLorcanaNeverTakesAParticipationCopyForAPlacing(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2025 Disney Lorcana Promo Challenge Top 32 Elsa Ice Maker #6 CGC 10", "", 0, Ambiguous, 0, "", ReasonVariant},
		{"2025 Disney Lorcana Promo Challenge Top Prize Elsa Ice Maker #6 CGC 10", "", 0, Ambiguous, 0, "", ReasonVariant},
		{"2025 Disney Lorcana Promo Challenge Winner Elsa Ice Maker #6 CGC 10", "", 0, Rejected, 0, "", ReasonVariant},
		{"2025 Disney Lorcana Promo Challenge Participation Elsa Ice Maker #6 CGC 10", "", 0, Matched, 655962, "Normal", ""},
		{"2025 Disney Lorcana Promo Challenge Elsa Ice Maker #6 CGC 10", "", 0, Matched, 655962, "Normal", ""},
		{"2025 Disney Lorcana Promo Challenge Top 32 Elsa Ice Maker #2 CGC 10", "", 0, Matched, 672472, "Holofoil", ""},
		{"2025 Disney Lorcana Promo Challenge Participation Elsa Ice Maker #2 CGC 10", "", 0, Rejected, 0, "", ReasonVariant},
		// The 2022 D23 Mickey Mouse is no participation copy of the 2024
		// one: they are runs of another kind.
		{"2022 Disney Lorcana D23 Expo Participation Mickey Mouse #1 PSA 10", "", 0, Rejected, 0, "", ReasonVariant},
		// The publisher handed the extended-art 1/C1 Dragon Fire to every
		// participant: a placing never names it, "Participation" does.
		{"2024 Disney Lorcana Challenge Promo Participation Dragon Fire #1 PSA 10", "", 0, Matched, 544498, "Holofoil", ""},
		{"2024 Disney Lorcana Challenge Promo Top Prize Dragon Fire #1 PSA 10", "", 0, Ambiguous, 0, "", ReasonVariant},
		// A promotion sold in no foil is no placing's prize, though the
		// catalog does not say whose participation copy 9/C2 is.
		{"2025 Disney Lorcana Promo Challenge Top 64 Dragon Fire #9 CGC 10", "", 0, Ambiguous, 0, "", ReasonVariant},
		{"2025 Disney Lorcana Promo Challenge Participation Dragon Fire #9 CGC 10", "", 0, Rejected, 0, "", ReasonVariant},
	})
}

// A number written by its digits alone is completed from the set the title
// names, and names a card only where the set, the digits and the name leave
// one card: D23 holds Mickey Mouse as 1/P1 and as 1/D23, Disney Lorcana
// Promo Cards Hiro Hamada as 24A/P2 and 24B/P2. A number written with its
// run, or over its set's size, is the card's.
func TestLorcanaReadsANumberWithoutItsRun(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"Disney Lorcana D23 Mickey Mouse #1 PSA 10", "", 0, Ambiguous, 0, "", ReasonSeveralCards},
		{"2025 Disney Lorcana Promo Top 8 Hiro Hamada Armor Designer #24 CGC 10", "", 0, Ambiguous, 0, "", ReasonSeveralCards},
		{"2025 Disney Lorcana Promo Set Championship Top 8 Hiro Hamada #24B CGC 9 MINT", "24B", 0, Matched, 620276, "Holofoil", ""},
		{"2026 Disney Lorcana Promo Championship Participation Tinker Bell Snowflake Collector #33 CGC 10", "33", 0, Matched, 673334, "Normal", ""},
		{"2025 Disney Lorcana TCG Promos Mickey Mouse #13P3", "13P3", 0, Matched, 650208, "Holofoil", ""},
		{"2025 Disney Lorcana Store Championship Rainbow Foil Maleficent Monstrous Dragon #5/P3 CGC 10", "5", 0, Matched, 650187, "Holofoil", ""},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #42/204 PSA 10", "", 0, Ambiguous, 507512, "",
			ReasonPrinting},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #12/204 PSA 10", "", 0, Unmatched, 0, "", ReasonNoCard},
	})
}

// The house's stated number supplies a number the title lacks and replaces
// one that names no card; where it is another card's number than the
// title's, the row is a disagreement.
func TestLorcanaComparesTheStatedNumber(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #207 PSA 10", "42", 0, Ambiguous, 0, "", ReasonNumberMismatch},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #42 PSA 10", "042", 0, Ambiguous, 507512, "",
			ReasonPrinting},
		{"2025 Disney Lorcana Tournament Promo Top 8 Hiro Hamada Armor Designer #24B/P2 CGC 10 GEM MINT", "24B", 0, Matched, 620276, "Holofoil", ""},
		{"2025 Disney Lorcana Tournament Promo Top 8 Hiro Hamada Armor Designer #24B/P2 CGC 10 GEM MINT", "24A", 0, Ambiguous, 0, "", ReasonNumberMismatch},
		{"2024 Disney Lorcana Ursula's Return Cold Foil Tick-Tock Ever-Present Pursuer CGC 10 PRISTINE", "56", 0, Matched, 547782, "Cold Foil", ""},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #999 PSA 10", "42", 0, Ambiguous, 507512, "",
			ReasonPrinting},
	})
}

// A title naming another language is refused for it, wherever the word
// stands, unless the catalog sells that very print in that language; a
// product of another language is named only by a title that says so.
func TestLorcanaMatchesOnlyAProductOfTheTitlesLanguage(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2025 Disney Lorcana Chinese The First Chapter Maleficent #113 CGC 10 GEM MINT", "113", 0, Rejected, 0, "", ReasonLanguage},
		{"2025 Disney Lorcana Japanese The First Chapter Enchanted Stitch #206 CGC 10 PRISTINE", "206", 0, Rejected, 0, "", ReasonLanguage},
		{"Disney Lorcana French Promo League Cold Foil Mickey Mouse Leader Of The Band #34 CGC 8 NM-MT", "", 0, Rejected, 0, "", ReasonLanguage},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #207 PSA 10 Japanese", "", 0, Rejected, 0, "", ReasonLanguage},
		{"2024 Disney Lorcana Japanese Promo Mickey Mouse True Friend #25 PSA 10", "", 0, Matched, 588124, "Cold Foil", ""},
		{"2024 Disney Lorcana Promo Mickey Mouse True Friend #25 PSA 10 Japanese", "", 0, Matched, 588124, "Cold Foil", ""},
		{"2024 Disney Lorcana Simplified Chinese Promo Mickey Mouse True Friend #25 PSA 10", "", 0, Matched, 588123, "Cold Foil", ""},
		{"2024 Disney Lorcana Chinese Promo Mickey Mouse True Friend #25 PSA 10", "", 0, Rejected, 0, "", ReasonLanguage},
		{"2024 Disney Lorcana Promo Mickey Mouse True Friend #25 PSA 10", "", 0, Ambiguous, 0, "", ReasonVariant},
	})
}

// The words after the grade go through the same gates as those before it.
func TestLorcanaReadsTheWordsAfterTheGrade(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #207 PSA 10 Enchanted", "", 0, Matched, 510153, "Holofoil", ""},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #42 PSA 10 Enchanted", "", 0, Ambiguous, 0, "", ReasonUnexplained},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #42 PSA 10 Foil", "", 0, Matched, 507512, "Cold Foil", ""},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #42 PSA 10 Error", "", 0, Rejected, 0, "", ReasonVariant},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #42 PSA 10 - Pop 3", "", 0, Ambiguous, 507512, "",
			ReasonPrinting},
	})
}

// A printing the site's own call resolves to another printing, or to none,
// is not stored.
func TestLorcanaStoresOnlyWhatTheSiteResolves(t *testing.T) {
	l := lorcana(t)
	at := slices.IndexFunc(l.byDigits["196"], func(c *lorcanaCard) bool { return c.product == 516398 })
	if at < 0 {
		t.Fatal("Tiana - Celebrating Princess is not indexed")
	}
	chosen := *l.byDigits["196"][at]
	if got := l.printed(Verdict{}, &chosen, lorcanaLeft{printing: "Cold Foil", settled: true}); got.Status != Matched {
		t.Fatalf("the plain product did not match: %s %s", got.Status, got.Reason)
	}
	card := *chosen.card
	card.FoilUUIDs = maps.Clone(card.FoilUUIDs)
	card.FoilUUIDs["coldfoil"] = "another printing"
	chosen.card = &card
	got := l.printed(Verdict{}, &chosen, lorcanaLeft{printing: "Cold Foil", settled: true})
	if got.Status != Ambiguous || got.Reason != ReasonPrinting {
		t.Errorf("got %s %s %d, want ambiguous printing", got.Status, got.Reason, got.ProductID)
	}
}

// An expansion's card is of a title dated within a year of the set; a
// promotion of a title dated to the years its run was handed out.
func TestLorcanaDatesAProductByItsSetOrRun(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2029 Disney Lorcana The First Chapter Elsa Spirit of Winter #42 PSA 10", "", 0, Ambiguous, 0, "", ReasonYear},
		{"2022 Disney Lorcana Promo D23 Expo Mickey Mouse #1 PSA 10 GEM MINT", "1", 0, Matched, 454233, "Normal", ""},
		{"2024 Disney Lorcana Promo D23 Collection Mickey Mouse #1 PSA 9 MINT", "01", 0, Ambiguous, 0, "", ReasonVariant},
		{"2024 Disney Lorcana D23 Rainbow Foil Extended Art Mickey Mouse Brave Little Tailor #01 CGC 10", "01", 0, Matched, 559532, "Holofoil", ""},
		// A lot's stated year is the one read.
		{"Disney Lorcana D23 Extended Art Mickey Mouse #1 PSA 10", "", 2022, Ambiguous, 0, "", ReasonVariant},
		{"2023 Disney Lorcana Promo League Cold Foil Mickey Mouse Leader Of The Band #34 CGC 9 MINT", "34", 0, Matched, 551695, "Cold Foil", ""},
		{"2026 Disney Lorcana Promo League Cold Foil Mickey Mouse Leader Of The Band #34 CGC 9 MINT", "34", 0, Ambiguous, 0, "", ReasonYear},
		// A promotion of no known run fits any year.
		{"2026 Disney Lorcana Japanese Promo Buzz Lightyear Space Ranger #63 PSA 10", "", 0, Matched, 714954, "Holofoil", ""},
	})
}

// A signed, misprinted, serial-numbered or altered copy, and a slab with no
// numeric grade, are not the plain card.
func TestLorcanaRefusesWhatIsNotThePlainCard(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2024 Disney Lorcana Into the Inklands Simone Buonfantino Signing On 6/1/24 Captain Hook #105", "105", 0, Rejected, 0, "", ReasonVariant},
		{"2024 Disney Lorcana Into The Inklands Jafar AUTO #41 CGC 9 MINT", "41", 0, Rejected, 0, "", ReasonVariant},
		{"2024 Disney Lorcana Into The Inklands Enchanted Text Error Peter Pan #215 PSA 10 GEM MINT", "215", 0, Rejected, 0, "", ReasonVariant},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit Of Winter #42 /99 PSA 10", "", 0, Ambiguous, 0, "",
			ReasonVariant},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #42 PSA 10 Altered", "", 0, Rejected, 0, "", ReasonVariant},
		{"2026 Disney Lorcana Wilds Unknown Dale #22 CGC AUTH", "22", 0, Rejected, 0, "", ReasonNoGrade},
		{"2022 Disney Lorcana Promo D23 Expo Set Cruella De Vil Miserable As Usual #4 PSA 9(OC) MINT", "4", 0, Rejected, 0, "", ReasonQualifiedGrade},
	})
}

// Sealed product, filler cards, lots of several cards and a card with no
// grader are not a graded card.
func TestLorcanaRefusesWhatIsNotOneCard(t *testing.T) {
	l := lorcana(t)
	if got := l.Match(row("2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #42")); got.Status != Rejected ||
		got.Reason != ReasonNotGraded {
		t.Errorf("a card with no grader: got %s %s, want rejected not_graded", got.Status, got.Reason)
	}
	checkLorcana(t, l, []lorcanaCase{
		{"2023 Disney Lorcana The First Chapter Booster Box PSA 10", "", 0, Rejected, 0, "", ReasonNonSetProduct},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit of Winter #42 #207 PSA 10", "", 0, Rejected, 0, "", ReasonNonSetProduct},
		{"2023 Disney Lorcana Filler Card Black Background Enchanted Discard Card PSA 9 MINT", "", 0, Rejected, 0, "", ReasonNonSetProduct},
	})
}

// A reject or oddity word inside the card's own name does not refuse it.
func TestLorcanaKeepsARejectWordInsideACardsName(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2026 Disney Lorcana Attack of the Vine Rapunzel & Flynn Rider Unlikely Pair #100 PSA 10", "", 0, Ambiguous,
			702656, "", ReasonPrinting},
		{"2026 Disney Lorcana Attack of the Vine Unlikely Pair Rapunzel & Flynn Rider #100 PSA 10", "", 0, Ambiguous,
			702656, "", ReasonPrinting},
		{"2024 Disney Lorcana Ursula's Return Signed Contract #99 PSA 10", "", 0, Ambiguous, 547679, "",
			ReasonPrinting},
		{"2024 Disney Lorcana Ursula's Return Signed Ariel Determined Mermaid #174 PSA 10", "", 0, Rejected, 0, "", ReasonVariant},
	})
}

// A product TCGplayer does not sell is never a match, and no sibling takes
// its place.
func TestLorcanaRefusesAProductTCGplayerDoesNotSell(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2026 Disney Lorcana Hyperia City Honey Lemon Testing the Limits #6 PSA 10", "", 0, Unmatched, 0, "", ReasonNoCard},
	})
}

// A title must name the card's set; a reprint and its original are told
// apart by the set the title names.
func TestLorcanaNeedsTheSetNamed(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2026 Disney Lorcana Enchanted Touch the Sky #240", "240", 0, Rejected, 0, "", ReasonNoSetOverlap},
		{"2025 Disney Lorcana Rise Of The Floodborn Enchanted Cinderella Dream Come True #236 PSA 10 GEM", "236", 0, Rejected, 0, "", ReasonNoSetOverlap},
		{"2024 Disney Lorcana Ursula's Return Sisu Daring Visitor #123 PSA 10", "", 0, Ambiguous, 550600, "",
			ReasonPrinting},
		{"2025 Disney Lorcana Fabled Sisu Daring Visitor #119 PSA 10", "", 0, Ambiguous, 650055, "", ReasonPrinting},
		{"2025 Disney Lorcana Fabled Sisu Daring Visitor #123 PSA 10", "", 0, Rejected, 0, "", ReasonNoSetOverlap},
		{"2023 Disney Lorcana Floodborn Enchanted Sisu Divine Water Dragon #214 CGC 10 PRISTINE", "214", 0, Matched, 528112, "Holofoil", ""},
	})
}

// A promotion is named by its set, by a label it carries ("Store
// Championship") or by how it was handed out ("Box Topper"); the name of an
// expansion is a promotion's only where the expansion came out while its run
// was handed out.
func TestLorcanaNamesAPromotionByItsLabels(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2025 Disney Lorcana Store Championship Rainbow Foil Maleficent Monstrous Dragon CGC 10", "5", 0, Matched, 650187, "Holofoil", ""},
		{"2025 Disney Lorcana Box Topper Reign Of Jafar Minnie Mouse Daring Defender #35 CGC 10 PRISTINE", "35", 0, Matched, 644838, "Cold Foil", ""},
		{"2025 Disney Lorcana Box Topper The First Chapter Minnie Mouse Daring Defender #35 CGC 10 PRISTINE", "35", 0, Ambiguous, 0, "", ReasonUnexplained},
		{"2026 Disney Lorcana Promo Gift Box Scrooge McDuck S.H.U.S.H. Agent #36 CGC 10 GEM MINT", "36", 0, Matched, 683650, "Holofoil", ""},
		{"2024 Disney Lorcana Promo Stitch Collector's Gift Set Foil Stitch #8 CGC 10 GEM", "8", 0, Matched, 578236, "Holofoil", ""},
		// The catalog keeps no league tag on Kristoff - Reindeer Keeper, and
		// "League" names no set.
		{"2024 Disney Lorcana League Cold Foil Kristoff Reindeer Keeper #2 CGC 9", "2", 0, Rejected, 0, "", ReasonVariant},
		{"2026 Disney Lorcana Winterspell Lore Star Iconic Moana #242", "242", 0, Matched, 673300, "Holofoil", ""},
	})
}

// A promotion and an expansion's card of one name and number, both named,
// are told apart by the words only one of them explains: "Promo" is the
// promotion's.
func TestLorcanaTakesTheProductTheWordsExplain(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2025 Disney Lorcana Promo Fabled Stitch Rock Star #3 PSA 10", "", 0, Matched, 668575, "Holofoil", ""},
		{"2025 Disney Lorcana Fabled Stitch Rock Star #3 PSA 10", "", 0, Ambiguous, 649952, "", ReasonPrinting},
	})
}

// Two finish words name one printing only where they agree.
func TestLorcanaReadsTwoFinishWordsAsOne(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2023 Disney Lorcana The First Chapter Enchanted Holo Foil Elsa Spirit Of Winter #207 PSA 10", "", 0, Matched, 510153, "Holofoil", ""},
		{"2023 Disney Lorcana The First Chapter Enchanted Cold Foil Rainbow Foil Elsa Spirit Of Winter #207 PSA 10", "", 0, Ambiguous, 0, "", ReasonPrinting},
	})
}

// A version the title spells wins over the same character's other
// versions under the number. The catalog holds no such pair in one set, so
// the matcher is built by hand.
func TestLorcanaTheVersionSpelledWins(t *testing.T) {
	dragon := &lorcanaCard{card: &matcher.Card{}, character: "maleficent", version: "monstrous dragon"}
	uninvited := &lorcanaCard{card: &matcher.Card{}, character: "maleficent", version: "uninvited"}
	l := &Lorcana{byDigits: map[string][]*lorcanaCard{"5": {dragon, uninvited}}}
	if got := l.named("5", "promo maleficent monstrous dragon"); len(got) != 1 || got[0] != dragon {
		t.Errorf("named %v, want Monstrous Dragon alone", got)
	}
	if got := l.named("5", "promo maleficent"); len(got) != 2 {
		t.Errorf("named %v, want both versions of a character written alone", got)
	}
}

// A set named inside another set's name loses to it. No two sets of the
// catalog nest so today, so the matcher is built by hand.
func TestLorcanaASetNamedInsideAnotherLoses(t *testing.T) {
	short := &lorcanaCard{card: &matcher.Card{}, character: "elsa", set: "A"}
	long := &lorcanaCard{card: &matcher.Card{}, character: "elsa", set: "B"}
	l := &Lorcana{setPhrases: map[string][]string{"A": {"winter"}, "B": {"winter ball"}}}
	got := l.inNamedSet([]*lorcanaCard{short, long}, "winter ball elsa")
	if len(got) != 1 || got[long] != "winter ball" {
		t.Errorf("sets named %v, want the longer name's alone", got)
	}
}

// Two products both explained by every word are several cards, and so are
// two products neither of which explains every word: the 2022 D23 card and
// the 2025 store prize are both "Promo Expo Maleficent Monstrous Dragon #5".
func TestLorcanaTakesOnlyTheOneProductTheWordsExplain(t *testing.T) {
	l := lorcana(t)
	for _, title := range []string{
		"Disney Lorcana Promo Expo Maleficent Monstrous Dragon #5 PSA 10",
		"Disney Lorcana Promo Expo Maleficent Monstrous Dragon Zzz #5 PSA 10",
		"Disney Lorcana Promo Maleficent Monstrous Dragon #5 PSA 10",
	} {
		checkLorcanaCandidates(t, l, title, []int64{454232, 650187})
	}
	checkLorcana(t, l, []lorcanaCase{
		{"Disney Lorcana Promo Expo Maleficent Monstrous Dragon #5 PSA 10", "", 0, Ambiguous, 0, "", ReasonSeveralCards},
		{"Disney Lorcana Promo Expo Maleficent Monstrous Dragon Zzz #5 PSA 10", "", 0, Ambiguous, 0, "", ReasonSeveralCards},
		// A title dated to no year names either run's copy of a number two
		// runs share.
		{"Disney Lorcana Promo Maleficent Monstrous Dragon #5 PSA 10", "", 0, Ambiguous, 0, "", ReasonSeveralCards},
		{"2025 Disney Lorcana Promo Maleficent Monstrous Dragon #5 PSA 10", "", 0, Matched, 650187, "Holofoil", ""},
	})
}

// A language word of the product's own language explains itself.
func TestLorcanaReadsTheProductsOwnLanguageWord(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2023 Disney Lorcana English The First Chapter Elsa Spirit Of Winter #42 PSA 10", "", 0, Ambiguous, 507512, "",
			ReasonPrinting},
	})
}

// An "Exclusive" promotion is named by its own label, in its product's
// language; a grading label's language prefix ("De 1-", "Fr P3-Promo") and
// the words "JPN" and "Deutsch" name a language, as prefixes only: the "De"
// of "Cruella De Vil" and the "It" of "Let It Go" are no language.
func TestLorcanaReadsALanguageByItsLabelAndPrefix(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2024 Disney Lorcana Promo CS Exclusive Mickey Mouse True Friend #25 PSA 10", "", 0, Matched, 588123, "Cold Foil", ""},
		{"2024 Disney Lorcana Promo JP Exclusive Mickey Mouse True Friend #25 PSA 10", "", 0, Matched, 588124, "Cold Foil", ""},
		{"2024 Disney Lorcana Promo CS Exclusive Mickey Mouse True Friend #15 PSA 10", "", 0, Rejected, 0, "", ReasonLanguage},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit Of Winter #42 JPN CGC 10", "", 0, Rejected, 0, "", ReasonLanguage},
		{"2023 Disney Lorcana Deutsch The First Chapter Elsa Spirit Of Winter #42 CGC 10", "", 0, Rejected, 0, "", ReasonLanguage},
		{"2023 Disney Lorcana De 1-The First Chapter Elsa Spirit Of Winter #42 PSA 10", "", 0, Rejected, 0, "", ReasonLanguage},
		{"2023 Disney Lorcana Fr 1-The First Chapter Elsa Spirit Of Winter #42 PSA 10", "", 0, Rejected, 0, "", ReasonLanguage},
		{"2023 Disney Lorcana It 1-The First Chapter Elsa Spirit Of Winter #42 PSA 10", "", 0, Rejected, 0, "", ReasonLanguage},
		{"2023 Disney Lorcana Zh 1-The First Chapter Elsa Spirit Of Winter #42 PSA 10", "", 0, Rejected, 0, "", ReasonLanguage},
		{"2023 Disney Lorcana Fr P3-Promo League Mickey Mouse Leader Of The Band #34 PSA 10", "", 0, Rejected, 0, "", ReasonLanguage},
		{"2023 Disney Lorcana En 1-the First Chapter Ariel #2 PSA 9 MINT", "2", 0, Ambiguous, 504451, "",
			ReasonPrinting},
		{"2022 Disney Lorcana Promo D23 Expo Cruella De Vil Miserable As Usual #4 PSA 10", "", 0, Matched, 454229, "Holofoil", ""},
		{"2023 Disney Lorcana The First Chapter Let It Go #163 PSA 10", "", 0, Ambiguous, 492997, "", ReasonPrinting},
		{"2026 Disney Lorcana Japanese Ja P3-Promo Toy Friends Stamp Rally Buzz Lightyear #63 PSA 10", "63", 0, Matched, 714954, "Holofoil", ""},
	})
}

// A product of another language is named only by a title naming that
// language, and a title naming a language names only a product of it. The
// catalog's language products all carry a tag naming their language too, so
// the cards are built by hand.
func TestLorcanaTitledReadsTheLanguage(t *testing.T) {
	l := &Lorcana{
		languages:       map[string]string{"japanese": "Japanese"},
		languagePhrases: []string{"japanese"},
		treatments:      map[string]bool{},
		neverImplied:    map[string]bool{},
		setWide:         map[string]map[string]bool{},
	}
	japanese := &lorcanaCard{card: &matcher.Card{Language: "Japanese"}, set: "DLPC"}
	english := &lorcanaCard{card: &matcher.Card{Language: languageEnglish}, set: "DLPC"}
	if l.titled(japanese, "promo", []*lorcanaCard{japanese}, lorcanaReading{}, "") {
		t.Error("a Japanese product was named by a title naming no language")
	}
	if !l.titled(japanese, "promo japanese", []*lorcanaCard{japanese}, lorcanaReading{language: "Japanese"}, "") {
		t.Error("a Japanese product was refused by a title naming Japanese")
	}
	if l.titled(english, "promo", []*lorcanaCard{english}, lorcanaReading{language: "Japanese"}, "") {
		t.Error("an English product was named by a title naming Japanese")
	}
	if left := l.unexplained(english, "promo japanese", lorcanaReading{}); !slices.Contains(left.words, "japanese") {
		t.Errorf("an English product explained \"Japanese\": left %v", left.words)
	}
	if left := l.unexplained(japanese, "promo japanese", lorcanaReading{}); slices.Contains(left.words, "japanese") {
		t.Errorf("a Japanese product left \"Japanese\" unexplained: left %v", left.words)
	}
}

// A tag a number written with its run names (ImpliedByRun) is named only by
// that very number with its run, never by its digits nor by another
// number. The catalog's one such product is reached by its run alone, so
// the card is built by hand.
func TestLorcanaANumbersRunNamesItsTag(t *testing.T) {
	l := &Lorcana{
		impliedByRun: map[string]bool{"extendedart": true},
		neverImplied: map[string]bool{"extendedart": true},
		treatments:   map[string]bool{},
		setWide:      map[string]map[string]bool{},
	}
	card := &lorcanaCard{card: &matcher.Card{Language: languageEnglish}, set: "D23", form: "1d23", tags: []string{"extendedart"}}
	group := []*lorcanaCard{card}
	if !l.titled(card, "d23", group, lorcanaReading{}, "1d23") {
		t.Error("the number with its run did not name the tag")
	}
	if l.titled(card, "d23", group, lorcanaReading{}, "1") || l.titled(card, "d23", group, lorcanaReading{}, "1b") {
		t.Error("a number without the product's run named its tag")
	}
}

// A distribution word names, and explains a word of, only a promotion the
// data lists it for; an expansion's name only one that came out during the
// promotion's run and not after the title's year, and only one such name.
func TestLorcanaReadsDistributionsAndExpansionsOnlyWhereTheyFit(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2026 Disney Lorcana Promo Box Topper Tinker Bell Snowflake Collector #34 CGC 10", "", 0, Ambiguous, 0, "", ReasonUnexplained},
		{"2026 Disney Lorcana Promo Ticket Purchase Woody Jungle Guide #54 CGC 10", "", 0, Ambiguous, 0, "", ReasonUnexplained},
		{"2025 Disney Lorcana Promo Fabled Box Topper Alice Accidentally Adrift #2 CGC 10", "", 0, Matched, 648450, "Cold Foil", ""},
		{"2025 Disney Lorcana Promo Hyperia City Box Topper Alice Accidentally Adrift #2 CGC 10", "", 0, Ambiguous, 0, "", ReasonUnexplained},
		{"2025 Disney Lorcana Promo Fabled Whispers In The Well Box Topper Alice Accidentally Adrift #2 CGC 10", "", 0, Ambiguous, 0, "", ReasonUnexplained},
		{"2026 Disney Lorcana Promo EPCOT Festival Of The Arts Donald Duck Pie Slinger #2/DIS CGC 9 MINT", "2", 0, Matched, 668573, "Holofoil", ""},
		{"2025 Disney Lorcana En P3-Promo Collector Set Bundle The Queen #12 PSA 10 GEM MINT", "12", 0, Matched, 662005, "Holofoil", ""},
		// Every PD1 promotion is from 2026.
		{"2026 Disney Lorcana Attack Of The Vine! Pre-Release Buzz Lightyear Providing Cover #5 PSA 10", "", 0, Matched, 705073, "Holofoil", ""},
		{"2025 Disney Lorcana Promo Pre-Release Buzz Lightyear Providing Cover #5 PSA 10", "", 0, Ambiguous, 0, "", ReasonYear},
	})
}

// The odd numbers: a title number whose run the stated digits drop is the
// title's ("#33P5", stated 33); a fraction with no "#" is no number; one over
// a total no set prints names no card.
func TestLorcanaReadsTheOddNumbers(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2026 Disney Lorcana Promo Set Championship Tinker Bell Snowflake Collector #33P5 CGC 10", "33", 0, Unmatched, 0, "", ReasonNoCard},
		{"2026 Disney Lorcana Promo Set Championship Tinker Bell Snowflake Collector #33P2 CGC 10", "33", 0, Unmatched, 0, "", ReasonNoCard},
		{"2026 Disney Lorcana Promo Set Championship Tinker Bell Snowflake Collector #33P3 CGC 10", "33", 0, Matched, 673334, "Normal", ""},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit Of Winter 42/204 CGC 10", "", 0, Unmatched, 0, "", ReasonNoCard},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit Of Winter #42/216 CGC 10", "", 0, Unmatched, 0, "", ReasonNoCard},
	})
}

// A card named after its set is named, and its set too, by the one word.
// A version's opening words count only with two words of weight in them.
func TestLorcanaReadsNamesThatAreSetsAndOpenings(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2026 Disney Lorcana Winterspell #199 CGC 10", "", 0, Ambiguous, 673357, "", ReasonPrinting},
		{"2026 Disney Lorcana Attack Of The Vine! #202 CGC 10", "", 0, Ambiguous, 704694, "", ReasonPrinting},
		{"2024 Disney Lorcana Azurite Sea Hades Lord Of #36 CGC 10", "", 0, Ambiguous, 0, "", ReasonUnexplained},
	})
}

// The recoverable refusals: Alt's "/900" on the 2022 D23 set is that set's
// print run (every Alt row for it carries it, and the catalog holds no
// serial copy), and names no other set's card; "Extended Art" names every
// 2024 D23 card, though the catalog tags only Mickey Mouse; and "#01D23"
// names the extended-art Mickey Mouse by its run. "#1" with no "Extended
// Art" rests on the year alone and stays refused.
func TestLorcanaRecoversTheD23Titles(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2022 Disney Lorcana D23 Expo Mickey Mouse #1 /900", "1", 0, Matched, 454233, "Normal", ""},
		{"2022 Disney Lorcana Promo D23 Expo Collector's Set Stitch #2 /900", "2", 0, Matched, 454245, "Holofoil", ""},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit Of Winter #42 /900 PSA 10", "", 0, Ambiguous, 0, "", ReasonVariant},
		{"2024 Disney Lorcana D23 Rainbow Foil Extended Art Bruno Madrigal Undetected Uncle #04 CGC 8.5", "04", 0, Matched, 559535, "Holofoil", ""},
		{"2024 Disney Lorcana D23 Rainbow Foil Extended Art Oswald The Lucky Rabbit #06 CGC 10 GEM", "06", 0, Matched, 559538, "Holofoil", ""},
		{"2022 Disney Lorcana D23 Expo Extended Art Robin Hood #6 PSA 10", "", 0, Rejected, 0, "", ReasonVariant},
		{"2024 Disney Lorcana D23 Expo Promo Mickey Mouse #01D23 PSA 10", "01D23", 0, Matched, 559532, "Holofoil", ""},
		{"2024 Disney Lorcana Promo D23 Collection Mickey Mouse #1 PSA 9 MINT", "01", 0, Ambiguous, 0, "", ReasonVariant},
	})
}

// catalogProduct answers the product of the card the catalog holds in a set
// (and run, "" for any), by character, version and the digits of its number.
// A card both the 2026-11-28 datastore and the refreshed one hold is a
// failure to find; one only the refreshed one holds (freshOnly) skips.
func catalogProduct(t *testing.T, l *Lorcana, freshOnly bool, set, run, character, version, digits string) int64 {
	t.Helper()
	at := slices.IndexFunc(l.cards, func(c *lorcanaCard) bool {
		return c.set == set && (run == "" || c.run == run) && c.character == character && c.version == version &&
			c.digits == digits && c.product != 0
	})
	switch {
	case at >= 0:
		return l.cards[at].product
	case freshOnly:
		t.Skipf("the catalog holds no %s %s - %s #%s", set, character, version, digits)
	default:
		t.Fatalf("the catalog holds no %s %s - %s #%s", set, character, version, digits)
	}
	return 0
}

// versionsOf answers the versions of the cards of the products given.
func versionsOf(l *Lorcana, products []int64) []string {
	var versions []string
	for _, product := range products {
		if at := slices.IndexFunc(l.cards, func(c *lorcanaCard) bool { return c.product == product }); at >= 0 {
			versions = append(versions, l.cards[at].version)
		}
	}
	return versions
}

// "Promo" names the promotion set of the catalog, and also any promotion.
// A title that names a set of its own beside it is of that set: a promotion
// of the catalog's own, added to the catalog with a number and a character
// the D23 cards share, is no candidate for it, and the title stays as
// undecided as it was (the extended-art copy of 2024 and the plain copy of
// 2022 are both "#1").
func TestLorcanaNamesAPromotionSetBeyondThePromoWord(t *testing.T) {
	l := lorcana(t)
	for _, title := range []string{
		"2024 Disney Lorcana Promo D23 Collection Mickey Mouse #1 PSA 9 MINT",
		"2024 Disney Lorcana Promo D23 Collection Mickey Mouse Brave Little Tailor #1 CGC 10 PRISTINE",
		"2024 Disney Lorcana Promo D23 Expo Mickey Mouse #1 PSA 9 MINT",
	} {
		stated := row(title)
		stated.Number = "01"
		got := l.Match(stated)
		if got.Status != Ambiguous || got.Reason != ReasonVariant {
			t.Errorf("%q: got %s %q %v, want ambiguous %q", title, got.Status, got.Reason, got.Candidates, ReasonVariant)
		}
		for _, product := range got.Candidates {
			at := slices.IndexFunc(l.cards, func(c *lorcanaCard) bool { return c.product == product })
			if at < 0 || l.cards[at].set != "D23" {
				t.Errorf("%q: candidate %d is not a D23 product", title, product)
			}
		}
	}
	mickey22 := catalogProduct(t, l, false, "D23", "D23/p1", "mickey mouse", "brave little tailor", "1")
	mickey24 := catalogProduct(t, l, false, "D23", "D23/d23", "mickey mouse", "brave little tailor", "1")
	bruno := catalogProduct(t, l, false, "D23", "D23/d23", "bruno madrigal", "undetected uncle", "4")
	ursula := catalogProduct(t, l, false, "D23", "D23/d23", "ursula", "deceiver", "3")
	checkLorcana(t, l, []lorcanaCase{
		// The D23 copies named by their wording stay matched.
		{"2022 Disney Lorcana Promo D23 Expo Mickey Mouse Brave Little Tailor #1 PSA 10 GEM MINT", "1", 0, Matched, mickey22, "Normal", ""},
		{"2024 Disney Lorcana D23 Rainbow Foil Extended Art Mickey Mouse Brave Little Tailor #1 CGC 10 PRISTINE", "01", 0, Matched, mickey24, "Holofoil", ""},
		{"2024 Disney Lorcana D23 Collection Rainbow Foil Extended Art Bruno Madrigal #4 CGC 10 GEM MINT", "04", 0, Matched, bruno, "Holofoil", ""},
		{"2024 Disney Lorcana Expo Promo D23 Collection Ursula #03D23", "03D23", 0, Matched, ursula, "Holofoil", ""},
		// A plain copy of the same card is not the D23 one.
		{"2024 Disney Lorcana Mickey Mouse Brave Little Tailor #1 PSA 10", "01", 0, Rejected, 0, "", ReasonNoSetOverlap},
	})
}

// A promotion of the catalog's own promotion set is named by "Promo" and its
// own character and version, where no other set is named. The cases that
// need the refreshed catalog's Mickey Mouse - Brave Little Prince skip, each
// alone.
func TestLorcanaMatchesAPromotionByItsVersion(t *testing.T) {
	l := lorcana(t)
	t.Run("by its version", func(t *testing.T) {
		prince := catalogProduct(t, l, true, "DLPC", "", "mickey mouse", "brave little prince", "1")
		checkLorcana(t, l, []lorcanaCase{
			{"2026 Disney Lorcana Promo Mickey Mouse Brave Little Prince #1 PSA 10", "1", 0, Matched, prince, "Normal", ""},
		})
	})
	t.Run("another version of the name, spelled in full, is not this one", func(t *testing.T) {
		catalogProduct(t, l, true, "DLPC", "", "mickey mouse", "brave little prince", "1")
		checkLorcana(t, l, []lorcanaCase{
			{"2024 Disney Lorcana Promo Mickey Mouse Brave Little Tailor #1 PSA 10", "01", 0, Ambiguous, 0, "", ReasonUnexplained},
		})
	})
}

// A title that names no version of a card matches a product only where no
// other version of the name fits its number and year among the promotions:
// silence does not settle which copy it is. A title that names the version
// still matches. The cases that need the refreshed catalog's Mickey Mouse -
// Brave Little Prince skip, each alone; the rest always run.
func TestLorcanaSilenceDoesNotChooseAVersion(t *testing.T) {
	l := lorcana(t)
	t.Run("silent titles are ambiguous", func(t *testing.T) {
		catalogProduct(t, l, true, "DLPC", "", "mickey mouse", "brave little prince", "1")
		for _, title := range []string{
			"2025 Disney Lorcana Promo Mickey Mouse #1 PSA 10",
			"2025 Disney Lorcana Promo Mickey Mouse Brave Little #1 PSA 10",
		} {
			got := l.Match(row(title))
			if got.Status != Ambiguous || got.Reason != ReasonSeveralCards {
				t.Errorf("%q: got %s %q %v, want ambiguous %q", title, got.Status, got.Reason, got.Candidates, ReasonSeveralCards)
			}
			versions := versionsOf(l, got.Candidates)
			if !slices.Contains(versions, "brave little prince") || !slices.Contains(versions, "brave little tailor") {
				t.Errorf("%q: candidates %v hold versions %v, want the Prince and a Tailor copy", title, got.Candidates, versions)
			}
		}
	})
	t.Run("the version named whole matches", func(t *testing.T) {
		prince := catalogProduct(t, l, true, "DLPC", "", "mickey mouse", "brave little prince", "1")
		checkLorcana(t, l, []lorcanaCase{
			{"2025 Disney Lorcana Promo Mickey Mouse Brave Little Prince #1 PSA 10", "1", 0, Matched, prince, "Normal", ""},
		})
	})
	t.Run("a version spelled out that is another card's is no silence", func(t *testing.T) {
		catalogProduct(t, l, true, "DLPC", "", "mickey mouse", "brave little prince", "1")
		checkLorcana(t, l, []lorcanaCase{
			{"2025 Disney Lorcana Promo Mickey Mouse Brave Little Tailor #1 PSA 10", "01", 0, Ambiguous, 0, "", ReasonUnexplained},
		})
	})
	// A rival of another year is none: Disney 100's Friendly Face is the
	// 2023 promotion numbered 18, and a title naming that set names it.
	pirate := catalogProduct(t, l, false, "DLPC", "DLPC/p2", "mickey mouse", "pirate captain", "18")
	friendly := catalogProduct(t, l, false, "D100", "", "mickey mouse", "friendly face", "18")
	// Naming the promotion set names its copies, whatever it leaves silent.
	mickey22 := catalogProduct(t, l, false, "D23", "D23/p1", "mickey mouse", "brave little tailor", "1")
	stitch := catalogProduct(t, l, false, "1", "", "stitch", "carefree surfer", "21")
	dog := catalogProduct(t, l, false, "1", "", "stitch", "new dog", "22")
	elsa := catalogProduct(t, l, false, "1", "", "elsa", "ice surfer", "109")
	checkLorcana(t, l, []lorcanaCase{
		{"2024 Disney Lorcana Promo Mickey Mouse #18 PSA 10", "", 0, Matched, pirate, "Holofoil", ""},
		{"2023 Disney 100 Promo Mickey Mouse #18 PSA 10", "", 0, Matched, friendly, "Holofoil", ""},
		{"2022 Disney Lorcana Promo D23 Expo Mickey Mouse #1 PSA 10 GEM MINT", "1", 0, Matched, mickey22, "Normal", ""},
		// An expansion's cards of one name with different numbers: the number
		// alone chooses, with no version named.
		{"2023 Disney Lorcana the First Chapter Foil Stitch #21", "21", 0, Matched, stitch, "Cold Foil", ""},
		{"2023 Disney Lorcana the First Chapter Foil Stitch #22", "22", 0, Matched, dog, "Cold Foil", ""},
		{"2023 Disney Lorcana the First Chapter Foil Elsa #109", "109", 0, Matched, elsa, "Cold Foil", ""},
		// Two versions of a name whose numbers differ in the run they are
		// printed over are refused for the numbers (several_cards), before any
		// version is weighed: the label the title spells is not read.
		{"2025 Disney Lorcana Promo Set Championship Maleficent #4 PSA 10", "", 0, Ambiguous, 0, "", ReasonSeveralCards},
		{"2025 Disney Lorcana Promo Set Championship Participation Maleficent #4 PSA 10", "", 0, Ambiguous, 0, "", ReasonSeveralCards},
	})
}

// versionRivals reads a card's other versions of one name. The catalog holds
// no promotions of one name and one number's run in two versions but the
// Mickey Mouse #1 ones, nor a version opening only one of several has, so the
// branches those would reach (the title's language, the set it names, the
// label it spells, a version named by an opening) are read from products
// made up here.
func TestLorcanaVersionRivalsOfMadeUpProducts(t *testing.T) {
	l := &Lorcana{
		fillers:    map[string]bool{"of": true},
		promoWords: []string{"promo", "set"},
		labels: []lorcanaLabel{
			{phrase: "championship", tags: []string{"championship"}},
			{phrase: "top 8", not: []string{"participant"}},
		},
	}
	card := func(product int64, set, version, language string, tags ...string) *lorcanaCard {
		return &lorcanaCard{
			card: &matcher.Card{Language: language}, name: "hero " + version, character: "hero", version: version,
			set: set, promoSet: set != "Q", product: product, form: "5", digits: "5", plain: "5", tags: tags,
		}
	}
	chosen := card(1, "P", "alpha", languageEnglish)
	opening := card(1, "P", "high sultan of lorcana", languageEnglish)
	in := func(phrase string, cards ...*lorcanaCard) map[*lorcanaCard]string {
		out := map[*lorcanaCard]string{}
		for _, c := range cards {
			out[c] = phrase
		}
		return out
	}
	older := &lorcanaCard{card: &matcher.Card{Language: languageEnglish}, character: "hero", version: "beta", set: "P",
		promoSet: true, product: 2, runFrom: 2023, runTo: 2023}
	tests := []struct {
		name   string
		chosen *lorcanaCard
		others []*lorcanaCard
		inSet  map[*lorcanaCard]string
		body   string
		years  yearSpan
		want   []int64
	}{
		{"a version of another language is no rival", chosen, []*lorcanaCard{card(2, "P", "beta", "Japanese")},
			in("promo", chosen), "hero", yearSpan{}, nil},
		{"a version of the language is one", chosen, []*lorcanaCard{card(2, "P", "beta", languageEnglish)},
			in("promo", chosen), "hero", yearSpan{}, []int64{2}},
		{"a promotion set the title names has its rivals", chosen, []*lorcanaCard{card(2, "P", "beta", languageEnglish)},
			in("pset", chosen), "hero pset", yearSpan{}, []int64{2}},
		{"another promotion set is none where a set is named by a phrase of its own", chosen,
			[]*lorcanaCard{card(2, "X", "beta", languageEnglish)}, in("pset", chosen), "hero pset", yearSpan{}, nil},
		{"an expansion the title names has its rivals", chosen, []*lorcanaCard{card(2, "Q", "beta", languageEnglish)},
			in("pset", chosen, card(3, "Q", "gamma", languageEnglish)), "hero pset", yearSpan{}, []int64{2}},
		{"an expansion the title does not name has none", chosen, []*lorcanaCard{card(2, "Q", "beta", languageEnglish)},
			in("pset", chosen), "hero pset", yearSpan{}, nil},
		{"a promotion of another year is none", chosen, []*lorcanaCard{older}, in("promo", chosen), "hero", yearSpan{from: 2024, to: 2024}, nil},
		{"a promotion of the year is one", chosen, []*lorcanaCard{older}, in("promo", chosen), "hero", yearSpan{from: 2023, to: 2023}, []int64{2}},
		{"a promotion the title's label does not name is none", chosen, []*lorcanaCard{card(2, "P", "beta", languageEnglish)},
			in("pset", chosen), "hero championship", yearSpan{}, nil},
		{"a promotion the title's label names is one", chosen, []*lorcanaCard{card(2, "P", "beta", languageEnglish, "championship")},
			in("pset", chosen), "hero championship", yearSpan{}, []int64{2}},
		{"a promotion a label rules out is none", chosen, []*lorcanaCard{card(2, "P", "beta", languageEnglish, "participant")},
			in("pset", chosen), "hero top 8", yearSpan{}, nil},
		{"a version spelled whole needs no rival's", chosen, []*lorcanaCard{card(2, "P", "beta", languageEnglish)},
			in("pset", chosen), "hero alpha", yearSpan{}, nil},
		{"an opening only the chosen has names it", opening, []*lorcanaCard{card(2, "P", "beta", languageEnglish)},
			in("pset", opening), "hero high sultan", yearSpan{}, nil},
		{"an opening a rival has too names neither", opening, []*lorcanaCard{card(2, "P", "high sultan of agrabah", languageEnglish)},
			in("pset", opening), "hero high sultan", yearSpan{}, []int64{2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			named := append([]*lorcanaCard{tt.chosen}, tt.others...)
			got := l.versionRivals(tt.chosen, named, tt.inSet, lorcanaReading{body: tt.body, years: tt.years})
			products := []int64{}
			for _, c := range got {
				products = append(products, c.product)
			}
			if !slices.Equal(products, append([]int64{}, tt.want...)) {
				t.Errorf("rivals %v, want %v", products, tt.want)
			}
		})
	}
}

// A card and its twin are one version: another version of the name at their
// number is a rival to both, and the pair is refused for it rather than
// matched by silence. The catalog holds no such pair.
func TestLorcanaTwinsWithAnotherVersionAreRefused(t *testing.T) {
	l := &Lorcana{
		promoWords:   []string{"promo"},
		neverImplied: map[string]bool{"extendedart": true},
		setPhrases:   map[string][]string{"P": {"pset"}},
		byDigits:     map[string][]*lorcanaCard{}, byForm: map[string][]*lorcanaCard{},
	}
	card := func(product int64, version string, twin bool) *lorcanaCard {
		return &lorcanaCard{
			card: &matcher.Card{Language: languageEnglish, SetTotal: "204"}, name: "hero " + version, character: "hero", version: version,
			set: "P", promoSet: true, product: product, form: "5204", digits: "5", plain: "5", twin: twin,
		}
	}
	add := func(cards ...*lorcanaCard) {
		for _, c := range cards {
			l.cards = append(l.cards, c)
			l.byDigits[c.digits] = append(l.byDigits[c.digits], c)
		}
	}
	add(card(1, "alpha", false), card(2, "alpha", true))
	reading := lorcanaReading{body: "pset hero"}
	// The pair alone: its version is the only one, so silence names it, and
	// the printing is what is left open.
	got := l.resolve(Verdict{}, "5", reading)
	if got.Reason != ReasonPrinting {
		t.Fatalf("the pair alone: got %s %q %v, want the printing left open", got.Status, got.Reason, got.Candidates)
	}
	// The other version needs "Extended Art" the title does not name, so only
	// the pair is clean; it is a rival all the same.
	other := card(3, "beta", false)
	other.tags = []string{"extendedart"}
	add(other)
	got = l.resolve(Verdict{}, "5", reading)
	if got.Status != Ambiguous || got.Reason != ReasonSeveralCards || !slices.Equal(got.Candidates, []int64{1, 2, 3}) {
		t.Errorf("the pair with another version: got %s %q %v, want ambiguous several_cards [1 2 3]", got.Status, got.Reason, got.Candidates)
	}
}

// A plain promotion is a participation copy where a foil prize of its name
// sits in its run; a foil the publisher states was every participant's is
// no prize to make it one. The catalog holds no such pair in one run, so the
// cards are built by hand.
func TestLorcanaDerivesParticipationOnlyFromAPrize(t *testing.T) {
	newCard := func(product int64, finish string) *lorcanaCard {
		return &lorcanaCard{card: &matcher.Card{SetTotal: "C9", FoilUUIDs: map[string]string{finish: finish}}, name: "dragon fire",
			run: "DLPC/c9", promoSet: true, product: product}
	}
	for _, listed := range []bool{false, true} {
		prize, plain := newCard(1, "holofoil"), newCard(2, "nonfoil")
		l := &Lorcana{participantTag: "participant", participation: map[int64]bool{1: listed}, cards: []*lorcanaCard{prize, plain}}
		l.addParticipation()
		if got := slices.Contains(plain.tags, "participant"); got == listed {
			t.Errorf("foil listed as a participation copy %v: the plain copy is a participation copy %v", listed, got)
		}
		if got := slices.Contains(prize.tags, "participant"); got != listed {
			t.Errorf("foil listed %v: the foil is a participation copy %v", listed, got)
		}
	}
}

// A starred number, in the title or the house's field, names the twin (the
// foil TCGplayer sells as a product of its own) and its foil; it is never
// the plain card, and beside "Non Foil" it refuses.
func TestLorcanaReadsAStarredNumber(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2026 Disney Lorcana Wilds Unknown Snow White Merry As The Morning #37★ CGC 10", "", 0, Matched, 692015, "Cold Foil", ""},
		{"2026 Disney Lorcana Wilds Unknown Snow White Merry As The Morning #37☆ CGC 10", "", 0, Matched, 692015, "Cold Foil", ""},
		{"2026 Disney Lorcana Wilds Unknown Snow White Merry As The Morning CGC 10", "37★", 0, Matched, 692015, "Cold Foil", ""},
		{"2026 Disney Lorcana Wilds Unknown Non Foil Snow White Merry As The Morning #37★ CGC 10", "", 0, Ambiguous, 0, "", ReasonPrinting},
		{"2023 Disney Lorcana The First Chapter Elsa Spirit Of Winter #42★ PSA 10", "", 0, Unmatched, 0, "", ReasonNoCard},
	})
}

// On a promotion sold plain and in foil, a placing beside the plain
// printing, or "Participation" beside the foil, says two things.
func TestLorcanaPlacingAndFinishMustAgree(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2024 Disney Lorcana Challenge Promo Top 32 Non Foil Kuzco Temperamental Emperor #8 CGC 10", "", 0, Ambiguous, 0, "", ReasonPrinting},
		{"2024 Disney Lorcana Challenge Promo Participation Foil Kuzco Temperamental Emperor #8 CGC 10", "", 0, Ambiguous, 0, "", ReasonPrinting},
		{"2024 Disney Lorcana Challenge Promo Top 32 Foil Kuzco Temperamental Emperor #8 CGC 10", "", 0, Matched, 595438, "Holofoil", ""},
		{"2024 Disney Lorcana Challenge Promo Participation Non Foil Kuzco Temperamental Emperor #8 CGC 10", "", 0, Matched, 595438, "Normal", ""},
	})
}

// A grading label's language prefix names the product's language as the
// word does.
func TestLorcanaReadsAPrefixAsTheLanguage(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2026 Disney Lorcana Ja P3-Promo Toy Friends Stamp Rally Buzz Lightyear #63 PSA 10", "63", 0, Matched, 714954, "Holofoil", ""},
		{"2026 Disney Lorcana Promo Toy Friends Stamp Rally Buzz Lightyear #63 PSA 10", "63", 0, Ambiguous, 0, "", ReasonVariant},
	})
}

// TestLorcanaGolden runs every row of testdata/lorcana_golden.tsv.
func TestLorcanaGolden(t *testing.T) {
	runGolden(t, matcher.GameLorcana, lorcana(t).Match)
}

// "Prize" without "Participation" never names a participation copy or a
// promotion sold in no foil, which is no placing's prize. Fanatics' "Set Championship Prize" names the foil top-8 copy; a
// title saying both "Participation" and "Prize" names the participation
// copy.
func TestLorcanaReadsPrizeAsAPlacing(t *testing.T) {
	l := lorcana(t)
	for _, tt := range []struct {
		title string
		wrong int64
	}{
		{"2026 Disney Lorcana Promo Set Championship Prize Tinker Bell Snowflake Collector #33 CGC 10", 673334},
		{"Lorcana Challenge Simba Pride Protector #8 Prize", 655963},
		{"Challenge Prize Dragon Fire #9", 693401},
	} {
		stated := row(tt.title)
		if parseTitle(t, tt.title).Grader == "" {
			stated.Grader, stated.Grade = "PSA", 10
		}
		got := l.Match(stated)
		if got.Status == Matched {
			t.Errorf("%q matched %d %q: a prize is no participation copy", tt.title, got.ProductID, got.Printing)
		}
	}
	checkLorcana(t, l, []lorcanaCase{
		{"2026 Disney Lorcana Promo Set Championship Prize Tinker Bell Snowflake Collector #34 PSA 10 GEM", "", 0, Matched, 673333, "Holofoil", ""},
		{"2024 Disney Lorcana Promo Set Championship Prize Stitch Rock Star #30 PSA 10 GEM MINT", "", 0, Matched, 533447, "Holofoil", ""},
		{"2026 Disney Lorcana Promo Winterspell Championship Participation Prize Tinker Bell Snowflake Collector #33P3", "33P3", 0, Matched, 673334, "Normal", ""},
		{"2026 Disney Lorcana Promo Set Championship Participation Prize Tinker Bell Snowflake Collector #33 CGC 10", "", 0, Matched, 673334, "Normal", ""},
		// On a promotion sold plain and in foil both printings were handed
		// out as prizes: a bare "Prize" settles neither, and a finish the
		// title states still decides.
		{"2024 Disney Lorcana Challenge Prize Cinderella Stouthearted #3 PSA 10", "", 0, Ambiguous, 0, "", ReasonPrinting},
		{"2024 Disney Lorcana Challenge Promo Prize Non-Foil Kuzco Temperamental Emperor #8 PSA 10", "", 0, Matched, 595438, "Normal", ""},
	})
}

// The plain star is a star mark too.
func TestLorcanaReadsThePlainStar(t *testing.T) {
	checkLorcana(t, lorcana(t), []lorcanaCase{
		{"2026 Disney Lorcana Wilds Unknown Snow White Merry As The Morning #37* CGC 10", "", 0, Matched, 692015, "Cold Foil", ""},
		{"2026 Disney Lorcana Wilds Unknown Snow White Merry As The Morning CGC 10", "37*", 0, Matched, 692015, "Cold Foil", ""},
	})
}
