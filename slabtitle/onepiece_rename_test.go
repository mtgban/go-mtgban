package slabtitle

import (
	"slices"
	"testing"
)

// A release event's set is named by the catalog's spelling and by the
// houses', whichever of the two the catalog writes: "X Release Event Cards
// (Y)" or the former "X: Y Cards", and "X Release Event Cards" or the
// former "X Pre-Release Cards".
func TestOnePieceSetNamesReadBothSpellingsOfAReleaseEvent(t *testing.T) {
	for _, tt := range []struct {
		catalog string
		want    []string
	}{
		{"Emperors in the New World Release Event Cards (2nd Anniversary Tournament)", []string{
			"emperors in the new world release event cards 2nd anniversary tournament",
			"emperors in the new world 2nd anniversary tournament cards",
			"2nd anniversary tournament",
		}},
		{"Emperors in the New World: 2nd Anniversary Tournament Cards", []string{
			"emperors in the new world release event cards 2nd anniversary tournament",
			"emperors in the new world 2nd anniversary tournament cards",
			"2nd anniversary tournament",
		}},
		{"Two Legends Release Event Cards", []string{
			"two legends release event cards",
			"two legends pre release cards",
		}},
		{"Two Legends Pre-Release Cards", []string{
			"two legends release event cards",
			"two legends pre release cards",
		}},
		{"ST-01: Starter Deck 1 Straw Hat Crew", []string{"starter deck 1 straw hat crew"}},
		{"Extra Booster: Memorial Collection", []string{"extra booster memorial collection"}},
	} {
		got := setNames(tt.catalog)
		if !slices.Equal(got, tt.want) {
			t.Errorf("setNames(%q) = %q, want %q", tt.catalog, got, tt.want)
		}
	}
}

// Titles keep the houses' names of a release event's set on either
// catalog: "2nd Anniversary Tournament" with or without its set's name, and
// "Pre-Release" or "Release Event".
func TestOnePieceTitlesNameAReleaseEventEitherWay(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2024 One Piece Emperors In the New World 2nd Anniversary Tournament Nico Robin #OP09-071 PSA 10", Matched, 600738, "Normal", ""},
		{"2025 One Piece 3rd Anniversary Tournament 3 Brothers Pack Sabo #OP09-027 PSA 10", Matched, 661880, "Normal", ""},
		{"2024 One Piece Two Legends Pre-Release Chess #OP08-005 PSA 10", Matched, 575917, "Normal", ""},
		{"2024 One Piece Two Legends Release Event Chess #OP08-005 PSA 10", Matched, 575917, "Normal", ""},
	})
}

// An anniversary tournament the title names is the set it reads: a card
// sold only in another anniversary's set does not match through it.
func TestOnePieceTitlesDoNotMatchThroughAnotherAnniversary(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2025 One Piece 2nd Anniversary Tournament 3 Brothers Pack Sabo #OP09-027 PSA 10", Ambiguous, 0, "", "variant"},
		{"2024 One Piece 3rd Anniversary Tournament Nico Robin #OP09-071 PSA 10", Rejected, 0, "", "no_set_overlap"},
	})
}
