package slabtitle

import (
	"bufio"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/pokemon"
)

func pokemon(t *testing.T) *Pokemon {
	t.Helper()
	p, err := NewPokemon(gametest.Backend(t, matcher.GamePokemon))
	if err != nil {
		t.Fatalf("NewPokemon: %v", err)
	}
	return p
}

func row(title string) Row {
	return Row{Kind: "sale", Source: "fanatics", ID: "x", Game: "pokemon", Title: title}
}

func TestPokemonMatchesACardAndItsPrinting(t *testing.T) {
	p := pokemon(t)
	got := p.Match(row("2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5 GEM MINT"))
	if got.Status != Matched {
		t.Fatalf("Status = %s (%s), want matched", got.Status, got.Reason)
	}
	if got.ProductID != 89324 || got.Printing != "Reverse Holofoil" {
		t.Errorf("got product %d %q, want 89324 Reverse Holofoil", got.ProductID, got.Printing)
	}
	if got.CardID != "093-110_89324_reverseholofoil" {
		t.Errorf("CardID = %q", got.CardID)
	}
	if got.Grader != "CGC" || got.Grade != 9.5 || got.GradeLabel != LabelGemMint {
		t.Errorf("slab = %s %v %q, want CGC 9.5 gemMint", got.Grader, got.Grade, got.GradeLabel)
	}
	if got.Score != 1 {
		t.Errorf("Score = %v, want 1", got.Score)
	}
}

func TestPokemonWithoutAFinishWordTakesThePlainPrinting(t *testing.T) {
	got := pokemon(t).Match(row("2002 Pokemon Legendary Collection Slowpoke #93 PSA 9 MINT"))
	if got.Status != Matched || got.ProductID != 89324 || got.Printing != "Normal" {
		t.Errorf("got %s %d %q (%s), want matched 89324 Normal", got.Status, got.ProductID, got.Printing, got.Reason)
	}
	if got.GradeLabel != "" {
		t.Errorf("GradeLabel = %q, want none for MINT", got.GradeLabel)
	}
}

func TestPokemonReadsANumberThatIsNotANumber(t *testing.T) {
	got := pokemon(t).Match(row("2019 Pokemon Sun & Moon Hidden Fates Vault Shiny Rare Lucario #SV22 CGC 10 GEM MINT"))
	if got.Status != Matched || got.ProductID != 197779 || got.Printing != "Holofoil" {
		t.Errorf("got %s %d %q (%s), want matched 197779 Holofoil", got.Status, got.ProductID, got.Printing, got.Reason)
	}
}

func TestPokemonRejectsAnotherLanguageBeforeLookingForACard(t *testing.T) {
	p := pokemon(t)
	for _, title := range []string{
		// Charizard #6 also exists in English (Expedition 006/165).
		"1997 Pokemon Japanese Bandai Carddass Vending Charizard #6 PSA 9 MINT",
		"2020 Pokemon Japanese Sword & Shield Shiny Star V Holo Gengar #71 CGC AUTH",
		"2022 Pokemon Korean Playing Cards Paper Safari Zapdos #10 CGC 10 PRISTINE",
	} {
		got := p.Match(row(title))
		if got.Status != Rejected || got.Reason != ReasonLanguage {
			t.Errorf("%q: got %s %s, want rejected language", title, got.Status, got.Reason)
		}
		if got.ProductID != 0 {
			t.Errorf("%q: a rejected row carries product %d", title, got.ProductID)
		}
	}
}

func TestPokemonRejectsAProductThatIsNotASetCard(t *testing.T) {
	p := pokemon(t)
	for _, title := range []string{
		"2025 Pokemon Mega Evolution Factory-Sealed Mega Charizard ex Ultra Premium Collection (18 Packs)",
		"1999 Pokemon Base Set Jumbo Charizard #4 PSA 8 NM-MT",
		"2021 Pokemon Celebrations Lot of 5 Charizard #4 PSA 10 GEM MINT",
	} {
		got := p.Match(row(title))
		if got.Status != Rejected || got.Reason != ReasonNonSetProduct {
			t.Errorf("%q: got %s %s, want rejected non_set_product", title, got.Status, got.Reason)
		}
	}
	// A box named in a single graded card's title is where the card came
	// from. The metal Charizard is a copy the catalog files under no set the
	// title names.
	got := p.Match(row("2021 Pokemon SWSH Celebrations Ultra Premium Collection Gold Metal Charizard #4 CGC 10 GEM MINT"))
	if got.Status != Rejected || got.Reason != ReasonNoSetOverlap {
		t.Errorf("metal Charizard: got %s %s %d, want rejected no_set_overlap", got.Status, got.Reason, got.ProductID)
	}
}

func TestPokemonRejectsARowWithNoGrader(t *testing.T) {
	got := pokemon(t).Match(row("2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93"))
	if got.Status != Rejected || got.Reason != ReasonNotGraded {
		t.Errorf("got %s %s, want rejected not_graded", got.Status, got.Reason)
	}
}

func TestPokemonNeverGuessesBetweenTwoProducts(t *testing.T) {
	// The catalog has two Base Set Charizards it does not tell apart.
	got := pokemon(t).Match(row("1999 Pokemon Base Set Holo Charizard #4 PSA 8 NM-MT"))
	if got.Status != Ambiguous || got.Reason != ReasonSeveralCards {
		t.Fatalf("got %s %s, want ambiguous several_cards", got.Status, got.Reason)
	}
	slices.Sort(got.Candidates)
	if !slices.Equal(got.Candidates, []int64{42382, 657516}) {
		t.Errorf("Candidates = %v, want [42382 657516]", got.Candidates)
	}
	if got.ProductID != 0 || got.Printing != "" {
		t.Errorf("an ambiguous verdict names a match: %d %q", got.ProductID, got.Printing)
	}
}

func TestPokemonPrefersTheSetNamedInFull(t *testing.T) {
	// "Base Set" is inside "Base Set 2": the longer name wins, it is not a tie.
	got := pokemon(t).Match(row("2000 Pokemon Base Set 2 Holo Charizard #4 PSA 9 MINT"))
	if got.Status != Matched || got.ProductID != 42479 {
		t.Errorf("got %s %d (%s), want matched 42479", got.Status, got.ProductID, got.Reason)
	}
}

func TestPokemonReadsASetThroughItsAlias(t *testing.T) {
	got := pokemon(t).Match(row("2000 Pokemon Game Base 2 Holo Charizard #4 PSA 9 MINT"))
	if got.Status != Matched || got.ProductID != 42479 {
		t.Errorf("got %s %d (%s), want matched 42479 through the alias", got.Status, got.ProductID, got.Reason)
	}
}

func TestPokemonRejectsTheNearestCardWhenTheSetIsNotNamed(t *testing.T) {
	// Slowpoke #93 exists; nothing in the title says Legendary Collection.
	got := pokemon(t).Match(row("2002 Pokemon Some Other Thing Slowpoke #93 PSA 9 MINT"))
	if got.Status != Rejected || got.Reason != ReasonNoSetOverlap {
		t.Errorf("got %s %s, want rejected no_set_overlap", got.Status, got.Reason)
	}
}

func TestPokemonAnswersUnmatchedWhenNoCardHasTheNumber(t *testing.T) {
	got := pokemon(t).Match(row("2002 Pokemon Legendary Collection Slowpoke #999 PSA 9 MINT"))
	if got.Status != Unmatched || got.Reason != ReasonNoCard {
		t.Errorf("got %s %s, want unmatched no_card", got.Status, got.Reason)
	}
}

func TestPokemonTakesTheHousesGraderAndTheTitlesGrade(t *testing.T) {
	// Fanatics states the grader and leaves the grade to the title.
	r := row("2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5 GEM MINT")
	r.Grader = "CGC"
	got := pokemon(t).Match(r)
	if got.Grader != "CGC" || got.Grade != 9.5 || got.Reason != "" {
		t.Errorf("got %s %v %q, want CGC 9.5 and no reason", got.Grader, got.Grade, got.Reason)
	}
}

func TestGradeLabel(t *testing.T) {
	for _, tt := range []struct {
		grader, label string
		score         float64
		want          string
	}{
		{"PSA", "GEM MINT", 10, LabelGemMint},
		{"PSA", "GEM MT", 10, LabelGemMint},
		{"CGC", "PRISTINE", 10, LabelPristine},
		{"CGC", "PERFECT", 10, LabelPerfect},
		{"BGS", "BLACK LABEL", 10, LabelBlackLabel},
		{"BGS", "PRISTINE", 10, LabelPristine},
		{"PSA", "MINT", 9, ""},
		{"CGC", "NM-MT+", 8.5, ""},
		{"CGC", "AUTH", 0, ""},
		{"CGC", "", 8.5, ""},
	} {
		got := gradeLabel(tt.label)
		if got != tt.want {
			t.Errorf("gradeLabel(%s %v %q) = %q, want %q", tt.grader, tt.score, tt.label, got, tt.want)
		}
	}
}

// TestPokemonGolden runs every row of testdata/pokemon_golden.tsv:
// title, status, product id, printing, reason, and for a row whose house
// states them, its grader, grade, collector number and year (0 for a sale,
// whose year is never stored). The file's header says how each expectation
// was checked.
func TestPokemonGolden(t *testing.T) {
	p := pokemon(t)
	file, err := os.Open("testdata/pokemon_golden.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	rows := 0
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 5 && len(fields) != 9 {
			t.Fatalf("golden row has %d fields, want 5 or 9: %q", len(fields), line)
		}
		rows++
		title, status, printing, reason := fields[0], Status(fields[1]), fields[3], fields[4]
		product, _ := strconv.ParseInt(fields[2], 10, 64)
		golden := row(title)
		if len(fields) == 9 {
			golden.Grader, golden.Number = fields[5], fields[7]
			golden.Grade, _ = strconv.ParseFloat(fields[6], 64)
			golden.Year, _ = strconv.Atoi(fields[8])
		}
		t.Run(title, func(t *testing.T) {
			got := p.Match(golden)
			if got.Status != status || got.ProductID != product || got.Printing != printing || got.Reason != reason {
				t.Errorf("got %s %d %q %q, want %s %d %q %q",
					got.Status, got.ProductID, got.Printing, got.Reason, status, product, printing, reason)
			}
		})
	}
	if rows == 0 {
		t.Fatal("the golden table is empty")
	}
}

func TestPokemonDoesNotReadTheCardNumberAsPartOfTheSetName(t *testing.T) {
	// "#2" must not make "Base Set 2" out of a Shadowless Base Set card.
	got := pokemon(t).Match(row("1999 Pokemon Base Set Shadowless 1st Edition Holo Blastoise #2 PSA 1 PR"))
	if got.Status != Matched || got.ProductID != 106997 || got.Printing != "1st Edition Holofoil" {
		t.Errorf("got %s %d %q (%s %v), want matched 106997 1st Edition Holofoil", got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates)
	}
}

func TestPokemonDoesNotCallAnUnlimitedCardFirstEdition(t *testing.T) {
	got := pokemon(t).Match(row("1999 Pokemon Base Set Shadowless Holo Blastoise #2 PSA 5 EX"))
	if got.Status != Matched || got.ProductID != 106997 || got.Printing != "Unlimited Holofoil" {
		t.Errorf("got %s %d %q (%s), want matched 106997 Unlimited Holofoil", got.Status, got.ProductID, got.Printing, got.Reason)
	}
}

func TestPokemonPicksThePatternTheTitleNames(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct {
		title   string
		product int64
	}{
		{"2025 Pokemon Scarlet & Violet Prismatic Evolutions Master Ball Holo Leafeon #5 CGC 9 MINT", 610641},
		{"2025 Pokemon Scarlet & Violet Prismatic Evolutions Poke Ball Reverse Holo Leafeon #5 CGC 9 MINT", 610540},
		{"2025 Pokemon Scarlet & Violet Prismatic Evolutions Holo Leafeon #5 CGC 9 MINT", 610360},
		// The metal card shares the gold card's name and number; no "metal" in the title means the card.
		{"2023 Pokemon Scarlet & Violet 151 Gold Rare Mew EX #205 PSA 10 GEM MINT", 517051},
	} {
		got := p.Match(row(tt.title))
		if got.Status != Matched || got.ProductID != tt.product {
			t.Errorf("%q: got %s %d %q (%s %v), want matched %d", tt.title, got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.product)
		}
	}
}

func TestPokemonTellsTwoProductsApartByTheirFinish(t *testing.T) {
	p := pokemon(t)
	// The Non-Holo and the Holo Ho-Oh ex are two products; a title that names
	// no finish has not said which (exUndecided).
	plain := p.Match(row("2006 Pokemon POP Series 3 Ho-Oh Ex #17 CGC 5 EX"))
	if plain.Status != Ambiguous || plain.Reason != ReasonPrinting {
		t.Errorf("no finish word: got %s %s %d, want ambiguous printing", plain.Status, plain.Reason, plain.ProductID)
	}
	holo := p.Match(row("2006 Pokemon POP Series 3 Holo Ho-Oh Ex #17 CGC 5 EX"))
	if holo.Status != Matched || holo.ProductID != 97809 || holo.Printing != "Holofoil" {
		t.Errorf("holo: got %s %d %q, want matched 97809 Holofoil", holo.Status, holo.ProductID, holo.Printing)
	}
}

func TestPokemonDoesNotInventAReverseHolo(t *testing.T) {
	// Base Set Blastoise has no reverse holo printing.
	got := pokemon(t).Match(row("1999 Pokemon Base Set Shadowless Reverse Holo Blastoise #2 PSA 5 EX"))
	if got.Status == Matched {
		t.Errorf("matched %d %q for a printing that does not exist", got.ProductID, got.Printing)
	}
}

func TestPokemonReadsSetsTheHousesSpellDifferently(t *testing.T) {
	p := pokemon(t)
	for _, title := range []string{
		"2004 Pokemon EX Fire Red & Leaf Green Reverse Holo Lickitung #37 CGC 8.5 NM-MT+",
		"2022 Pokemon Sword & Shield Astral Radiance CHR Starmie V #TG13 PSA 9 MINT",
		"2023 Pokemon Sword & Shield Crown Zenith Gold Rare Giratina VSTAR #GG69 CGC 10 PRISTINE",
		"2007 Pokemon POP Series 5 Espeon Gold Star #16 BGS 9 MINT",
		"2022 Pokemon Sword & Shield Promo GO Battle Deck Mewtwo V #SWSH223 CGC 10 PRISTINE",
		"2016 Pokemon XY Black Star Promo Battle Heart Tins Pikachu EX #XY174 PSA 10 GEM MINT",
	} {
		got := p.Match(row(title))
		if got.Status != Matched {
			t.Errorf("%q: got %s %s %v, want matched", title, got.Status, got.Reason, got.Candidates)
		}
	}
}

func TestPokemonRejectsACopyThatIsNotThePlainCard(t *testing.T) {
	// A signed, stamped or misprinted copy has the card's name and number and
	// another price; it must not be filed under the card.
	p := pokemon(t)
	for _, title := range []string{
		"2016 Pokemon XY Promo Ash-Greninja EX Sarah Natochenny AUTO DNA 10 #XY133 PSA AUTH",
		"2001 Pokemon Neo Revelation 1st Edition Double Holo Error Houndoom #8 PSA 8 NM-MT",
		"2025 Pokemon Scarlet & Violet Stellar Crown Holiday Calendar IR Crabominable #149 CGC 7.5 NRMT+",
		"2025 Pokemon Scarlet & Violet 151 Sam's Club Mini Tin Dragonite #149 CGC 9 MINT",
		"2011 Pokemon HGSS Call Of Legends Play! Crosshatch Holo Psychic Energy #92 PSA 10 GEM MINT",
		"1999 Pokemon Base Set Shadowless 1st Edition Gray Stamp Tangela #66 CGC 8.5",
	} {
		got := p.Match(row(title))
		if got.Status != Rejected || got.Reason != ReasonVariant {
			t.Errorf("%q: got %s %s %d, want rejected variant", title, got.Status, got.Reason, got.ProductID)
		}
	}
}

func TestPokemonFilesAFirstEditionBaseSetCardUnderShadowless(t *testing.T) {
	// Every 1st Edition Base Set card is shadowless, and the catalog files
	// them there; the houses do not always say so.
	got := pokemon(t).Match(row("1999 Pokemon Base Set 1st Edition Holo Gyarados #6 CGC 7 NRMT"))
	if got.Status != Matched || got.Printing != "1st Edition Holofoil" {
		t.Errorf("got %s %d %q (%s), want matched 1st Edition Holofoil", got.Status, got.ProductID, got.Printing, got.Reason)
	}
}
