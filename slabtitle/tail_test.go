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
			[]string{FinishReverseHolo}},
		{"2002 Pokemon Legendary Collection Slowpoke #93", "", nil},
	} {
		got := Parse(tt.title)
		if got.Tail != tt.tail || !slices.Equal(got.Finishes, tt.finishes) {
			t.Errorf("Parse(%q): tail %q finishes %v, want %q %v", tt.title, got.Tail, got.Finishes, tt.tail, tt.finishes)
		}
	}
}

// A tail read for its words keeps none of the grade's: the grade itself,
// the grade words beside it that fit it ("GEM MINT" a 10, "PR" a 1), the
// population and the grader's add-ons. A grade word out of its place or
// beside another grade, a parenthesised count and any other number stay.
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
		parsed := Parse("2022 Pokemon Base Set Pikachu #58 PSA " + tail)
		grade := parsed.Score
		if grade == 0 {
			// The title states none: the house's column does ("CGC PRI",
			// "BGS BL", "GEM MT 10, MBA ..." whose "10," is no score).
			grade = houseGrades[tail]
		}
		if got := grades.tailWords(parsed.Tail, grade); got != want {
			t.Errorf("tailWords(%q) = %q, want %q", tail, got, want)
		}
	}
}
