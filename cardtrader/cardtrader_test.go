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

func TestSaysOpened(t *testing.T) {
	tests := []struct {
		description string
		want        bool
	}{
		{"Opened", true},
		{"box opened, boosters sealed", true},
		{"re-opened", true},
		{"reopened box", true},
		{"half-opened wrap", true},
		{"opened but never played", true},
		{"not sealed, opened", true},
		{"unopened", false},
		{"Factory sealed, un-opened", false},
		{"never opened", false},
		{"never used or opened", false},
		{"never been re-opened", false},
		{"never used, opened to check", true},
		{"Not opened!", false},
		{"has never been opened", false},
		{"hasn't been opened", false},
		{"", false},
	}
	for _, tt := range tests {
		got := saysOpened(tt.description)
		if got != tt.want {
			t.Errorf("saysOpened(%q) = %t, want %t", tt.description, got, tt.want)
		}
	}
}
