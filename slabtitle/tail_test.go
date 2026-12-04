package slabtitle

import (
	"slices"
	"testing"
)

// The words after a title's grader are its tail: the grade, the grade's
// words and what a house writes after them.
func TestParseKeepsTheWordsAfterTheGrader(t *testing.T) {
	for _, tt := range []struct {
		title, tail string
		finishes    []string
	}{
		{"2022 One Piece Romance Dawn Alternate Art Nami #OP01-016 PSA 10 Japanese", "10 Japanese", nil},
		{"2002 Pokemon Legendary Collection Slowpoke #93 CGC 9.5 GEM MINT - Reverse Holo", "9.5 GEM MINT - Reverse Holo",
			[]string{finishReverseHolo}},
		{"2002 Pokemon Legendary Collection Slowpoke #93", "", nil},
	} {
		got := parseTitle(t, tt.title)
		finishes := parseFinishes(got.Body + " " + got.Tail)
		if got.Tail != tt.tail || !slices.Equal(finishes, tt.finishes) {
			t.Errorf("Parse(%q): tail %q finishes %v, want %q %v", tt.title, got.Tail, finishes, tt.tail, tt.finishes)
		}
	}
}

// A tail read for its words keeps none of the grade's: the grade itself, the grade words beside it that fit it
// ("GEM MINT" a 10, "PR" a 1), the population and the grader's add-ons. A grade word out of its place or beside
// another grade, a parenthesised count and any other number stay.
func TestTheTailKeepsOnlyTheWordsThatAreNotTheGrades(t *testing.T) {
	houseGrades := map[string]float64{"PRI": 10, "BL": 10, "GEM MT 10, MBA Gold Diamond Pristine Certified": 10}
	grades, err := readGradeWords()
	if err != nil {
		t.Fatal(err)
	}
	for tail, want := range map[string]string{
		"10 GEM MINT - Pop 5":                            "",
		"PRISTINE/Black Label 10 - True Gem+":            "",
		"10 GEM MT MBA Gold Diamond Certified":           "",
		"GEM MT 10, MBA Gold Diamond Pristine Certified": "",
		"10 PRISTINE - Pop 60, with 7 Higher":            "",
		"PRISTINE 10 - Pop 1, None Higher":               "",
		"10 - Pop 1 of 1":                                "",
		"9.5 Gold Label":                                 "",
		"10 PRISTINE, BLACK LABEL":                       "",
		"NM-MT+ 8.5":                                     "",
		"1 PR":                                           "",
		"PR 1":                                           "",
		"AUTH":                                           "",
		"PRSITINE 10 - Pop 2":                            "",
		"PRI":                                            "",
		"GEM MINT 10 - Pop 2; Rank 1":                    "",
		"GEM MT 10 - MBA 10+ PRISTINE Gold Diamond Certified": "",
		"BL":                                     "",
		"10 PR":                                  "pr",
		"10 A":                                   "a",
		"9 GEM MINT":                             "gem mint",
		"10 GEM MINT Japanese Mint":              "japanese mint",
		"9.5 GEM MINT (9.5, 9.5, 10, 9.5)":       "9.5 9.5 10 9.5",
		"9 MINT (2)":                             "2",
		"10 3":                                   "3",
		"10 Japanese":                            "japanese",
		"GEM MT 10 - Manga Alternate Art":        "manga alternate art",
		"10 GEM MINT Alt Art":                    "alt art",
		"10 Pair":                                "pair",
		"10 GEM MINT Red Super Alternate Art":    "red super alternate art",
		"9 MINT, Signed by Toshio Furukawa":      "signed by toshio furukawa",
		"10 GEM MINT Gold":                       "gold",
		"10 Altered":                             "altered",
		"10 Prototype":                           "prototype",
		"10 GEM MINT - Possible Monkey D. Luffy": "possible monkey d luffy",
	} {
		parsed := parseTitle(t, "2022 Pokemon Base Set Pikachu #58 PSA "+tail)
		grade := parsed.Score
		if grade == 0 {
			// The title states none: the house's column does ("CGC PRI",
			// "BGS BL", "GEM MT 10, MBA ..." whose "10," is no score).
			grade = houseGrades[tail]
		}
		got := grades.tailWords(parsed.Tail, grade)
		if got != want {
			t.Errorf("tailWords(%q) = %q, want %q", tail, got, want)
		}
	}
}

// A parenthesised count is a quantity wherever it stands, and an altered
// card is not the card. "Promo" reads alike before and after the grade.
func TestPokemonRefusesACountAndAnAlteredCardAfterTheGrade(t *testing.T) {
	p := pokemon(t)
	for _, title := range []string{
		"2004 Pokemon EX Hidden Legends Reverse Holo #67 Minun - PSA MINT 9 (2)",
		"2004 Pokemon EX Hidden Legends Reverse Holo #67 Minun (2) - PSA MINT 9",
	} {
		got := p.Match(row(title))
		if got.Status != Rejected || got.Reason != ReasonNonSetProduct {
			t.Errorf("%q: got %s %s %d, want rejected non_set_product", title, got.Status, got.Reason, got.ProductID)
		}
	}
	altered := p.Match(row("2002 Pokemon Legendary Collection Slowpoke #93 PSA 9 MINT Altered"))
	if altered.Status == Matched {
		t.Errorf("an altered card: got matched %d", altered.ProductID)
	}
	before := p.Match(row("2002 Pokemon Legendary Collection Promo Slowpoke #93 PSA 9 MINT"))
	after := p.Match(row("2002 Pokemon Legendary Collection Slowpoke #93 PSA 9 MINT Promo"))
	if before.Status != after.Status || before.ProductID != after.ProductID || before.Reason != after.Reason {
		t.Errorf("Promo before the grade: %s %d %s; after it: %s %d %s", before.Status, before.ProductID, before.Reason,
			after.Status, after.ProductID, after.Reason)
	}
	for _, title := range []string{
		"2002 Pokemon Legendary Collection Non-Holo Slowpoke #93 PSA 9 MINT - Pop 1, None Higher",
		"2002 Pokemon Legendary Collection Non-Holo Slowpoke #93 PSA 9 MINT - Pop 1 of 1",
		"2002 Pokemon Legendary Collection Non-Holo Slowpoke #93 BGS 9.5 Gold Label",
		"2002 Pokemon Legendary Collection Non-Holo Slowpoke #93 PSA 1 PR",
	} {
		got := p.Match(row(title))
		if got.Status != Matched || got.ProductID != 89324 {
			t.Errorf("%q: got %s %s %d, want matched 89324", title, got.Status, got.Reason, got.ProductID)
		}
	}
}

// Pokemon reads the tail through the same gates as the words before the
// grade: a word there that nothing explains keeps the row from a match.
func TestPokemonReadsTheWordsAfterTheGrade(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct {
		title   string
		status  Status
		product int64
	}{
		{"2002 Pokemon Legendary Collection Non-Holo Slowpoke #93 PSA 9 MINT - Pop 4", Matched, 89324},
		{"2002 Pokemon Legendary Collection Slowpoke #93 PSA 9 MINT Prototype", Ambiguous, 0},
		{"2002 Pokemon Legendary Collection Slowpoke #93 CGC 9.5 GEM MINT - Reverse Holo", Matched, 89324},
	} {
		got := p.Match(row(tt.title))
		if got.Status != tt.status || got.ProductID != tt.product {
			t.Errorf("%q: got %s %d %s, want %s %d", tt.title, got.Status, got.ProductID, got.Reason, tt.status, tt.product)
		}
	}
	got := p.Match(row("2002 Pokemon Legendary Collection Slowpoke #93 CGC 9.5 GEM MINT - Reverse Holo"))
	if got.Printing != "Reverse Holofoil" {
		t.Errorf("a finish word in the tail: printing %q, want Reverse Holofoil", got.Printing)
	}
}
