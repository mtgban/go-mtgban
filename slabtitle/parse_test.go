package slabtitle

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		title    string
		year     int
		number   string
		grader   string
		score    float64
		label    string
		language string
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
			year:  2020, number: "71", grader: "CGC", score: 0, label: "AUTH", language: "Japanese",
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
			year:  2022, number: "10", grader: "CGC", score: 10, label: "PRISTINE", language: "Korean",
			body: "Korean Playing Cards Paper Safari Zapdos #10",
		},
		{
			title: "2002 Pokemon Japanese Promo Trainers Magazine Vol. 14 Jolteon #3/T PSA 7 NRMT",
			year:  2002, number: "3/T", grader: "PSA", score: 7, label: "NRMT", language: "Japanese",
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
			year:  2016, number: "19", grader: "BGS", score: 10, label: "PRISTINE", language: "Japanese",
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
			got := Parse(tt.title)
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
			if got.Language != tt.language {
				t.Errorf("Language = %q, want %q", got.Language, tt.language)
			}
			if !slices.Equal(got.Finishes, tt.finishes) {
				t.Errorf("Finishes = %v, want %v", got.Finishes, tt.finishes)
			}
			if got.Body != tt.body {
				t.Errorf("Body = %q, want %q", got.Body, tt.body)
			}
		})
	}
}

func TestParseHoloIsNotReadOutOfReverseHolo(t *testing.T) {
	got := Parse("2003 Pokemon Aquapolis Reverse Holo Arcanine #2 CGC 6.5 EXMT+")
	if slices.Contains(got.Finishes, "holo") {
		t.Errorf("Finishes = %v: a reverse holo is not also a holo", got.Finishes)
	}
	if got.Label != "EXMT+" {
		t.Errorf("Label = %q, want EXMT+", got.Label)
	}
}
