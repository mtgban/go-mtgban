package cardrush

import (
	"errors"
	"testing"

	"github.com/mtgban/go-mtgban/mtgban"
)

// The buylist buys NM-, EX+ and an ungraded row as NM, like the store sells
// them, and refuses a grade it does not know.
func TestCrCondition(t *testing.T) {
	for _, test := range []struct {
		grade string
		want  mtgban.Condition
	}{
		{"", mtgban.NM},
		{"〔NM〕", mtgban.NM},
		{"〔NM-〕", mtgban.NM},
		{"〔EX+〕", mtgban.NM},
		{"〔EX〕", mtgban.SP},
		{"〔PLD〕", mtgban.MP},
		{"〔HP〕", mtgban.HP},
		{"〔PR〕", mtgban.PO},
	} {
		got, err := crCondition(test.grade)
		if err != nil || got != test.want {
			t.Errorf("crCondition(%q) = %q, %v; want %q", test.grade, got, err, test.want)
		}
	}

	_, err := crCondition("〔A〕")
	if !errors.Is(err, mtgban.ErrInvalidCondition) {
		t.Errorf("crCondition(%q) error = %v, want ErrInvalidCondition", "〔A〕", err)
	}
}
