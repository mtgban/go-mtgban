package slabtitle

import (
	"slices"
	"testing"
)

// "Release Event" and "Nexus Night" name an organized-play event, and the
// catalog ties no copy to either: a title naming one is not matched, whether
// its set holds one product of the number and name or the expansion and a
// second promotion sell one too.
func TestRiftboundReadsNoCopyByItsEvent(t *testing.T) {
	r := riftbound(t)
	for _, tt := range []struct{ title, number string }{
		{"2025 Riftbound League of Legends Origins Promo Ascetic Release Event Prize Pack Lee Sin #078 PSA 10", "078"},
		{"2025 Riftbound League of Legends Origins Leader Release Event Prize Pack Viktor #246 PSA 10", "246"},
		{"2025 Riftbound League of Legends Origins Promo Release Event Pack Lee Sin #078 PSA 9", "078"},
		{"2025 Riftbound League of Legends Origins Release Event Prize Pack Pouty Poro #013 PSA 10", "013"},
		{"2025 Riftbound League of Legends Origins Release Event Annie Fiery #001 PSA 10", "001"},
		{"2025 Riftbound League of Legends Origins Release Event Lux Illuminated #006 PSA 10", "006"},
		{"2026 Riftbound League of Legends Radiance Release Event Hush #041 PSA 10", "041"},
		{"2026 Riftbound League of Legends Spiritforged Release Event Prize Pack Viktor #246 PSA 10", "246"},
		{"2026 Riftbound League Of Legends LoL Tournament Promo Release Event Riven #041 CGC 9 MINT", "041"},
		{"2025 Riftbound League Of Legends LoL Origins Release Event Prize Pack Jinx Rebel #202 PSA 10", "202"},
		{"2025 Riftbound League of Legends Origins Release Event Prize Pack Teemo #263 PSA 10", "263"},
		{"2025 Riftbound League of Legends Origins Nexus Night Pack Teemo Scout #197b PSA 10", "197b"},
		{"2026 Riftbound League of Legends Origins Proving Grounds Spiritforged Nexus Night Pack Lux #014 PSA 10", "014"},
	} {
		input := row(tt.title)
		input.Number = tt.number
		got := r.Match(input)
		if got.Status == Matched {
			t.Errorf("%q (stated %q): matched %d %q, want no match", tt.title, tt.number, got.ProductID, got.Printing)
		}
	}
}

// A 2024 trial deck's sample card is no product the catalog sells: the title
// is refused as a product of no set, and "trial deck" is in no card's or
// set's name.
func TestRiftboundRefusesATrialDeckSample(t *testing.T) {
	r := riftbound(t)
	checkRiftbound(t, r, []riftboundCase{
		{"2024 Riftbound League of Legends Volibear Trial Deck Miss Fortune #162 PSA 10", "162",
			Rejected, 0, "", ReasonNonSetProduct},
		{"2024 Riftbound League of Legends Trial Deck Sample Yasuo #259 PSA 10", "259",
			Rejected, 0, "", ReasonNonSetProduct},
	})
	for _, cards := range r.byKey {
		for _, card := range cards {
			if hasPhrase(card.name, "trial deck") {
				t.Errorf("the card name %q holds \"trial deck\"", card.name)
			}
		}
	}
	kept, problems, err := r.setRejects()
	if err != nil || len(problems) != 0 || len(kept) != len(r.rejects) {
		t.Fatalf("the pinned catalog: problems %q, error %v", problems, err)
	}
	held := r.rejects
	r.rejects = append(slices.Clone(r.rejects), "origins")
	kept, problems, err = r.setRejects()
	r.rejects = held
	if err != nil || len(problems) != 1 || slices.Contains(kept, "origins") {
		t.Errorf("a reject phrase a set's name holds: problems %q, error %v", problems, err)
	}
}

// The pinned datastore names no set with a reject phrase: one that does
// fails here, before a run reads its titles without the phrase.
func TestThePinnedCatalogBearsOutEveryRiftboundReject(t *testing.T) {
	problems := riftbound(t).CatalogProblems()
	if len(problems) != 0 {
		t.Errorf("catalog problems: %q", problems)
	}
}
