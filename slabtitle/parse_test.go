package slabtitle

import (
	"slices"
	"testing"
)

// parseTitle parses a title with Parse, failing the test where Parse fails.
func parseTitle(t *testing.T, title string) Parsed {
	t.Helper()
	parsed, err := Parse(title)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestParse(t *testing.T) {
	tests := []struct {
		title    string
		year     int
		number   string
		grader   string
		score    float64
		label    string
		finishes []string
		body     string
	}{
		{
			title: "2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5 GEM MINT",
			year:  2002, number: "93", grader: "CGC", score: 9.5, label: "GEM MINT",
			finishes: []string{"reverse holo"},
			body:     "Legendary Collection Reverse Holo Slowpoke #93",
		},
		{
			title: "2020 Pokemon Japanese Sword & Shield Shiny Star V Holo Gengar #71 CGC AUTH",
			year:  2020, number: "71", grader: "CGC", score: 0, label: "AUTH",
			finishes: []string{"holo"},
			body:     "Japanese Sword & Shield Shiny Star V Holo Gengar #71",
		},
		{
			// Goldin: a dash before the grader and the label before the score.
			title: "1999 Pokemon Base Set #30 Ivysaur – PSA EX-MT 6",
			year:  1999, number: "30", grader: "PSA", score: 6, label: "EX-MT",
			body: "Base Set #30 Ivysaur",
		},
		{
			// "Pop 4" is a population count, and the year is not a card number.
			title: "2015 Pokemon Art Academy Competition Xime Pikachu - PSA GEM MT 10 - Pop 4",
			year:  2015, number: "", grader: "PSA", score: 10, label: "GEM MT",
			body: "Art Academy Competition Xime Pikachu",
		},
		{
			title: "1999 Pokemon Base Set Shadowless 1st Edition Gray Stamp Tangela #66 CGC 8.5",
			year:  1999, number: "66", grader: "CGC", score: 8.5, label: "",
			finishes: []string{"1st edition", "shadowless"},
			body:     "Base Set Shadowless 1st Edition Gray Stamp Tangela #66",
		},
		{
			title: "2019 Pokemon Sun & Moon Hidden Fates Vault Shiny Rare Lucario #SV22 CGC 10 GEM MINT",
			year:  2019, number: "SV22", grader: "CGC", score: 10, label: "GEM MINT",
			body: "Sun & Moon Hidden Fates Vault Shiny Rare Lucario #SV22",
		},
		{
			title: "2022 Pokemon Korean Playing Cards Paper Safari Zapdos #10 CGC 10 PRISTINE",
			year:  2022, number: "10", grader: "CGC", score: 10, label: "PRISTINE",
			body: "Korean Playing Cards Paper Safari Zapdos #10",
		},
		{
			title: "2002 Pokemon Japanese Promo Trainers Magazine Vol. 14 Jolteon #3/T PSA 7 NRMT",
			year:  2002, number: "3/T", grader: "PSA", score: 7, label: "NRMT",
			body: "Japanese Promo Trainers Magazine Vol. 14 Jolteon #3/T",
		},
		{
			// No grader at all: the whole title after the year is the body.
			title: "1999 Pokemon Jungle Holo Snorlax #11",
			year:  1999, number: "11", finishes: []string{"holo"},
			body: "Jungle Holo Snorlax #11",
		},
		{
			// A grader's name inside the body does not end it: the last one does.
			title: "2021 Pokemon CGC Promo Pikachu #1 PSA 10 GEM MINT",
			year:  2021, number: "1", grader: "PSA", score: 10, label: "GEM MINT",
			body: "CGC Promo Pikachu #1",
		},
		{
			title: "2016 Pokemon Japanese XY PokeKyun 1st Edition Full Art Gardevoir EX #19 BGS 10 PRISTINE",
			year:  2016, number: "19", grader: "BGS", score: 10, label: "PRISTINE",
			finishes: []string{"1st edition"},
			body:     "Japanese XY PokeKyun 1st Edition Full Art Gardevoir EX #19",
		},
		{
			title: "  Pokémon   Jungle Holo Snorlax #11  SGC 9 MINT ",
			year:  0, number: "11", grader: "SGC", score: 9, label: "MINT", finishes: []string{"holo"},
			body: "Jungle Holo Snorlax #11",
		},
		{
			// A span of years: the first is the print year.
			title: "1999-2000 Pokemon Base Set Holo Mewtwo #10 CGC 3 VG",
			year:  1999, number: "10", grader: "CGC", score: 3, label: "VG", finishes: []string{"holo"},
			body: "Base Set Holo Mewtwo #10",
		},
		{title: "", body: ""},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			got := parseTitle(t, tt.title)
			if got.Year != tt.year {
				t.Errorf("Year = %d, want %d", got.Year, tt.year)
			}
			if got.Number != tt.number {
				t.Errorf("Number = %q, want %q", got.Number, tt.number)
			}
			if got.Grader != tt.grader {
				t.Errorf("Grader = %q, want %q", got.Grader, tt.grader)
			}
			if got.Score != tt.score {
				t.Errorf("Score = %v, want %v", got.Score, tt.score)
			}
			if got.Label != tt.label {
				t.Errorf("Label = %q, want %q", got.Label, tt.label)
			}
			finishes := parseFinishes(got.Body)
			if !slices.Equal(finishes, tt.finishes) {
				t.Errorf("parseFinishes(Body) = %v, want %v", finishes, tt.finishes)
			}
			if got.Body != tt.body {
				t.Errorf("Body = %q, want %q", got.Body, tt.body)
			}
		})
	}
}

func TestParseHoloIsNotReadOutOfReverseHolo(t *testing.T) {
	got := parseTitle(t, "2003 Pokemon Aquapolis Reverse Holo Arcanine #2 CGC 6.5 EXMT+")
	finishes := parseFinishes(got.Body)
	if slices.Contains(finishes, "holo") {
		t.Errorf("parseFinishes(Body) = %v: a reverse holo is not also a holo", finishes)
	}
	if got.Label != "EXMT+" {
		t.Errorf("Label = %q, want EXMT+", got.Label)
	}
}

func TestParseReadsAFinishWrittenAnyWay(t *testing.T) {
	reverse, first, holo := []string{finishReverseHolo}, []string{finishFirstEdition}, []string{finishHolo}
	for body, want := range map[string][]string{
		"Reverse Holo":        reverse,
		"Reverse-Holo":        reverse,
		"ReverseHolo":         reverse,
		"Reverse Holofoil":    reverse,
		"Reverse-Foil":        reverse,
		"Rev Holo":            reverse,
		"Rev. Holo":           reverse,
		"Holo Reverse":        reverse,
		"Holo-Reverse":        reverse,
		"Foil Reverse":        reverse,
		"1st Edition":         first,
		"1st-Edition":         first,
		"1stEdition":          first,
		"1st Ed.":             first,
		"First-Edition":       first,
		"Holo":                holo,
		"Holofoil":            holo,
		"Holo Foil":           holo,
		"Holo-Foil":           holo,
		"Unlimited Edition":   {finishUnlimited},
		"Reverse":             nil,
		"Foil":                nil,
		"Edition":             nil,
		"1st Place":           nil,
		"Revolution":          nil,
		"Holon Transceiver":   nil,
		"1st-Edition Holo":    {finishFirstEdition, finishHolo},
		"Holo Reverse 1st Ed": {finishReverseHolo, finishFirstEdition},
	} {
		got := parseFinishes(parseTitle(t, "2002 Pokemon Legendary Collection Charizard "+body+" #3 PSA 9").Body)
		if !slices.Equal(got, want) {
			t.Errorf("%q: parseFinishes(Body) = %v, want %v", body, got, want)
		}
	}
}

func TestParseReadsNonHoloAndHoloReverseFoil(t *testing.T) {
	for body, want := range map[string][]string{
		"Non-Holo":          {finishNonHolo},
		"Non Holo":          {finishNonHolo},
		"NonHolo":           {finishNonHolo},
		"Non-Holo Holo":     {finishNonHolo, finishHolo},
		"Holo Reverse Foil": {finishReverseHolo},
		"Holo Reverse Holo": {finishReverseHolo},
	} {
		got := parseFinishes(words(body))
		if !slices.Equal(got, want) {
			t.Errorf("%q: parseFinishes = %v, want %v", body, got, want)
		}
	}
}

func TestWithoutFinishesLeavesOnlyUnreadWords(t *testing.T) {
	// Each text is read by parseFinishes, as Pokemon reads its body.
	for text, want := range map[string]string{
		"holo reverse charizard":          "| charizard",
		"1st edition holo dark charizard": "| | dark charizard",
		"1stedition unlimited":            "| unlimited",
		"unlimited edition holo":          "| |",
		"reverse foil":                    "|",
		"holo reverse foil":               "|",
		"non holo ho oh ex":               "| ho oh ex",
		"foil charizard reverse":          "foil charizard reverse",
		"holo | reverse":                  "| | reverse",
		"1st | edition":                   "1st | edition",
		"shadowless edition":              "shadowless edition",
	} {
		got := withoutFinishes(text, parseFinishes(text), false)
		if got != want {
			t.Errorf("withoutFinishes(%q) = %q, want %q", text, got, want)
		}
	}
	for text, want := range map[string]string{
		"shadowless holo":        "| |",
		"shadowless 1st edition": "| |",
	} {
		got := withoutFinishes(text, parseFinishes(text), true)
		if got != want {
			t.Errorf("withoutFinishes(%q) = %q, want %q", text, got, want)
		}
	}
	// A wording of a finish that was not read stays.
	got := withoutFinishes("reverse holo 1st edition holo", []string{finishHolo}, false)
	if want := "reverse | 1st edition |"; got != want {
		t.Errorf("withoutFinishes with holo only = %q, want %q", got, want)
	}
}

func TestAPhraseReadsAcrossASeam(t *testing.T) {
	for _, tt := range []struct{ text, phrase, without string }{
		{"legendary ~ collection charizard", "legendary collection", "| charizard"},
		{"dark ~ charizard holo", "dark charizard", "| holo"},
		{"charizard ~ holo", "holo", "charizard ~ |"},
		{"legendary | collection", "legendary collection", "legendary | collection"},
		{"base set charizard", "base set", "| charizard"},
	} {
		got := without(tt.text, tt.phrase)
		if got != tt.without {
			t.Errorf("without(%q, %q) = %q, want %q", tt.text, tt.phrase, got, tt.without)
		}
		found := tt.without != tt.text
		if hasPhrase(tt.text, tt.phrase) != found {
			t.Errorf("hasPhrase(%q, %q) = %v, want %v", tt.text, tt.phrase, !found, found)
		}
	}
	// A finish wording is not read across a seam.
	got := parseFinishes("holo ~ reverse")
	if !slices.Equal(got, []string{finishHolo}) {
		t.Errorf("parseFinishes across a seam = %v, want holo only", got)
	}
}
