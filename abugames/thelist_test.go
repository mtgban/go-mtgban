package abugames

import (
	"errors"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// TestTheListNumber pins what a listing reaches when its wording names a
// reprint and its number names a card of the set it is filed under. The
// storefront carries both for one card, the reprint set holds it once, and
// nothing in either listing says which of them is the reprint.
func TestTheListNumber(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, test := range []struct {
		desc    string
		card    ABUCard
		wantSet string
		wantNum string
	}{
		{"the number echoing the reprint's own tail", ABUCard{
			DisplayTitle: "Savage Lands (The List)", Edition: "Commander Masters", Number: "228"}, "PLST", "ALA-228"},
		{"and another", ABUCard{
			DisplayTitle: "Armorcraft Judge (The List)", Edition: "Commander Masters", Number: "144"}, "PLST", "KLD-144"},
		{"a number the reprint set spells whole", ABUCard{
			DisplayTitle: "Lonis, Cryptozoologist (The List)", Edition: "Modern Horizons 2", Number: "MH2-204"}, "PLST", "MH2-204"},
	} {
		t.Run(test.desc, func(t *testing.T) {
			card := test.card
			in, err := preprocess(b, &card)
			if err != nil {
				t.Fatalf("preprocess(%q) = %v", card.DisplayTitle, err)
			}
			id, err := b.Match(in)
			if err != nil {
				t.Fatalf("Match(%q) = %v", in, err)
			}
			co, err := b.GetUUID(id)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != test.wantSet || co.Number != test.wantNum {
				t.Errorf("Match(%q) = %s|%s, want %s|%s", in, co.SetCode, co.Number, test.wantSet, test.wantNum)
			}
		})
	}
}

// TestTheListConflict pins the listings whose number names a card of their own
// set exactly, contradicting the reprint their wording names. Both cannot be
// true, so neither is priced.
func TestTheListConflict(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, test := range []struct {
		desc string
		card ABUCard
	}{
		{"a Commander Masters card wearing the reprint's words", ABUCard{
			DisplayTitle: "Savage Lands (The List)", Edition: "Commander Masters", Number: "1025"}},
		{"a Theros card whose reprint is filed under another set", ABUCard{
			DisplayTitle: "Heliod's Intervention (The List)", Edition: "Theros Beyond Death", Number: "19"}},
		{"and a Foundations one", ABUCard{
			DisplayTitle: "Adamant Will (The List)", Edition: "Foundations", Number: "488"}},
	} {
		t.Run(test.desc, func(t *testing.T) {
			card := test.card
			in, err := preprocess(b, &card)
			if !errors.Is(err, errConflictingNumber) {
				t.Errorf("preprocess(%q) = %v, %v, want %v", card.DisplayTitle, in, err, errConflictingNumber)
			}
		})
	}
}

// TestSecretLairDrop pins the two drops of one card a Secret Lair can hold.
// The storefront's number is the only thing telling them apart - its wording
// says "Secret Lair" and no more - and dropping that number to read a star
// would walk the listing over to the other drop entirely.
func TestSecretLairDrop(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, test := range []struct {
		desc    string
		card    ABUCard
		wantNum string
	}{
		{"the drop the number names", ABUCard{
			DisplayTitle: "Teferi's Ageless Insight (Secret Lair) - FOIL",
			Edition:      "Promo", Number: "1721"}, "1721★"},
		{"the other, which the storefront renames", ABUCard{
			DisplayTitle: "Mimir's Ancient Wisdom | Teferi's Ageless Insight (Secret Lair) - FOIL",
			Edition:      "Promo", Number: "2214"}, "2214"},
	} {
		t.Run(test.desc, func(t *testing.T) {
			card := test.card
			in, err := preprocess(b, &card)
			if err != nil {
				t.Fatalf("preprocess(%q) = %v", card.DisplayTitle, err)
			}
			id, err := b.Match(in)
			if err != nil {
				t.Fatalf("Match(%q) = %v", in, err)
			}
			co, err := b.GetUUID(id)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != "SLD" || co.Number != test.wantNum {
				t.Errorf("Match(%q) = %s|%s, want SLD|%s", in, co.SetCode, co.Number, test.wantNum)
			}
		})
	}
}

// TestMarkedNumber pins the drops a Secret Lair tells apart by a mark on the
// number alone. The storefront writes that mark in its own number field and
// no word for the printing anywhere, so the mark outranks the FOIL it leaves
// out - and the wording's plain copy of the number outranks nothing.
func TestMarkedNumber(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, test := range []struct {
		desc    string
		number  string
		wantNum string
	}{
		{"the drop the mark names", "1630★", "1630★"},
		{"and the one beside it", "1630", "1630"},
	} {
		t.Run(test.desc, func(t *testing.T) {
			card := ABUCard{DisplayTitle: "Alela, Artful Provocateur (Secret Lair 1630)",
				Edition: "Secret Lair Drop", Number: test.number}
			in, err := preprocess(b, &card)
			if err != nil {
				t.Fatalf("preprocess(%q) = %v", card.Number, err)
			}
			id, err := b.Match(in)
			if err != nil {
				t.Fatalf("Match(%q) = %v", in, err)
			}
			co, err := b.GetUUID(id)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != "SLD" || co.Number != test.wantNum {
				t.Errorf("Match(%q) = %s|%s, want SLD|%s", in, co.SetCode, co.Number, test.wantNum)
			}
		})
	}
}
