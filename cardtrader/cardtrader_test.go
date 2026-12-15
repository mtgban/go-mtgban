package cardtrader

import (
	"testing"
)

func TestPoorWords(t *testing.T) {
	tests := []struct {
		description string
		want        bool
	}{
		{"Signed by the artist", true},
		{"Stamped | Pokemon Center", true},
		{"slightly poor, water damage", true},
		{"sbustate possono avere line di stampa", false},
		{"DarkslickShores,DarkwaterCatacombs,SunkenHollow", false},
		{"Stampede Rider | Theros Beyond Death", false},
		{"unsigned", false},
		{"", false},
	}
	for _, tt := range tests {
		got := describes(tt.description, poorWords)
		if got != tt.want {
			t.Errorf("describes(%q, poorWords) = %t, want %t", tt.description, got, tt.want)
		}
	}
}

func TestNotTheListedCopy(t *testing.T) {
	tests := []struct {
		description string
		want        bool
	}{
		{"New Professional Store in Italy", false},
		{"Visita nuestra tienda física en Madrid", false},
		{"with epg it arrives in 2-3 working days", false},
		{"Dienstags und Freitags", false},
		{"more foil from IXALAN", false},
		{"Warning: Mixed Languages", true},
		{"TSP ITA", true},
		{"buste italiane", true},
		{"MIX3", true},
		{"bymix", false},
		{"", false},
	}
	for _, tt := range tests {
		got := notTheListedCopy(tt.description)
		if got != tt.want {
			t.Errorf("notTheListedCopy(%q) = %t, want %t", tt.description, got, tt.want)
		}
	}
}
