package slabtitle

import (
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// Where a number has a signed twin, the unsigned copy is matched only when
// the house states the number without the star: Fanatics titled the signed
// #303* "Overnumbered Ahri #303" and stated no number (WEEKLY6718745, the
// slab labelled "SIGNATURE" in the house's photo).
func TestRiftboundNeedsTheStatedNumberBesideASignedTwin(t *testing.T) {
	r := riftbound(t)
	const fanatics = "2025 Riftbound League Of Legends LoL Origins Overnumbered Ahri #303 BGS 9.5 GEM MINT"
	checkRiftbound(t, r, []riftboundCase{
		{fanatics, "", Ambiguous, 0, "", ReasonVariant},
		{fanatics, "303", Matched, 653101, "Foil", ""},
		{"2025 Riftbound League Of Legends LoL Origins Signature Overnumbered Ahri #303 BGS 9.5 GEM MINT", "", Matched, 653102, "Foil", ""},
		{"2025 Riftbound League Of Legends LoL Origins Overnumbered Ahri #303* BGS 9.5 GEM MINT", "", Matched, 653102, "Foil", ""},
		// A number with no signed twin needs no stated number.
		{"2025 Riftbound League Of Legends LoL Origins Teemo #197 CGC 9 MINT", "", Matched, 652987, "Foil", ""},
	})
	got := r.Match(row(fanatics))
	if !slices.Equal(got.Candidates, []int64{653101, 653102}) {
		t.Errorf("candidates %v, want both copies", got.Candidates)
	}
	// A stated number that is another card's is no evidence for this one:
	// the title's number still leaves both copies.
	other := row(fanatics)
	other.Number = "301"
	got = r.Match(other)
	if got.Status != Ambiguous || got.Reason != ReasonNumberMismatch || !slices.Equal(got.Candidates, []int64{653101, 653102}) {
		t.Errorf("stated 301: got %s %s %v, want number_mismatch with both copies of #303", got.Status, got.Reason, got.Candidates)
	}
}

// A star is read however a house writes it, in the title or the stated
// number, and the publisher's own code is a number. A star left outside the
// number read refuses, and a stated number without the star never replaces
// a title's starred one.
func TestRiftboundReadsEveryStar(t *testing.T) {
	signed := func(number string) string {
		return "2026 Riftbound League of Legends Spiritforged Signature Overnumber Ahri " + number + " PSA 10"
	}
	plain := func(number string) string {
		return "2026 Riftbound League of Legends Spiritforged Overnumber Ahri " + number + " PSA 10"
	}
	var cases []riftboundCase
	for _, number := range []string{"#227*", "#227 *", "#227★", "#227＊", "#227 (*)"} {
		cases = append(cases, riftboundCase{plain(number), "", Matched, 664913, "Foil", ""})
	}
	for _, stated := range []string{"SFD-227*/221", "227 *", "*227", "227★"} {
		cases = append(cases,
			riftboundCase{signed("#227"), stated, Matched, 664913, "Foil", ""},
			riftboundCase{plain("#227"), stated, Matched, 664913, "Foil", ""})
	}
	cases = append(cases,
		riftboundCase{plain("#227"), "SFD-227/221", Matched, 664881, "Foil", ""},
		riftboundCase{plain("#277*"), "227", Ambiguous, 0, "", ReasonNumberMismatch},
		riftboundCase{plain("#227 Pop 1*"), "227", Ambiguous, 0, "", ReasonVariant},
		riftboundCase{"2025 Riftbound League Of Legends LoL Origins Teemo #197 CGC 9 MINT", "197 * 2", Ambiguous, 0, "", ReasonVariant},
	)
	checkRiftbound(t, riftbound(t), cases)
}

// The product's language must be the row's. The catalog is English only,
// so a product is made Chinese here.
func TestRiftboundMatchesOnlyAProductOfTheRowsLanguage(t *testing.T) {
	r := ownMatcher(t, matcher.GameRiftbound, NewRiftbound)
	cards := r.byKey["197"]
	at := slices.IndexFunc(cards, func(c *riftboundCard) bool { return c.product == 652987 })
	if at < 0 {
		t.Fatal("no OGN #197 in the catalog")
	}
	doctored := *cards[at]
	card := *doctored.card
	card.Language = "Chinese"
	doctored.card = &card
	r.byKey["197"] = slices.Replace(slices.Clone(cards), at, at+1, &doctored)
	checkRiftbound(t, r, []riftboundCase{
		{"2025 Riftbound League Of Legends LoL Origins Teemo #197 CGC 9 MINT", "197", Ambiguous, 0, "", ReasonVariant},
		{"2025 Riftbound League Of Legends LoL Chinese Origins Teemo #197 CGC 9 MINT", "197", Matched, 652987, "Foil", ""},
	})
}

// Words a matcher reads only of some products: a number that is not the
// product's own implies none of its tags; the promo, program and season
// words are a promo's; a metal copy's event words are a metal copy's.
func TestRiftboundReadsWordsOnlyOfTheirProducts(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		// The K/DA set numbers Ahri DA-1*: "#DA-001" is not her number.
		{"2026 Riftbound League of Legends K/DA Couture Collection Ahri #DA-001 PSA 10", "", Ambiguous, 0, "", ReasonVariant},
		{"2025 Riftbound League of Legends Promo Origins Ahri #255 PSA 10", "255", Ambiguous, 0, "", ReasonUnexplained},
		{"2025 Riftbound League of Legends Origins Release Event Regional Qualifier Ahri #255 PSA 10", "255", Ambiguous, 0, "", ReasonUnexplained},
		// The catalog tags no copy by its organized-play program, so a
		// program's words are left over, as is a program the data does not
		// list; a program word inside a variant phrase names that tag.
		{"2025 Riftbound League of Legends Origins Summoner Skirmish Ahri #255 PSA 10", "255", Ambiguous, 0, "",
			ReasonUnexplained},
		{"2025 Riftbound League of Legends Origins Release Event Ahri #255 PSA 10", "255", Ambiguous, 0, "",
			ReasonUnexplained},
		{"2025 Riftbound League of Legends Origins Nexus Night Ahri #255 PSA 10", "255", Ambiguous, 0, "",
			ReasonUnexplained},
		{"2025 Riftbound League of Legends Origins Showdown Ahri #255 PSA 10", "255", Ambiguous, 0, "", ReasonUnexplained},
		{"2026 Riftbound League of Legends Unleashed Promo Summoner Skirmish Champion Rengar #120 PSA 10", "120",
			Matched, 696824, "Foil", ""},
		// "Promo" alone names a promo where no tagged sibling shares its
		// number and name: the Release Event Viktor is OPP's only #246, and
		// PR's Teemo, Scout is the promo sets' only Teemo #197.
		{"2025 Riftbound League of Legends Promo Viktor #246 PSA 10", "246", Matched, 662881, "Foil", ""},
		{"2025 Riftbound League of Legends Promo Teemo #197 PSA 10", "197", Matched, 659766, "Normal", ""},
	})
}

// A number written over its set's run, as the card prints it, is the card
// number; a number over another total is a serial.
func TestRiftboundReadsANumberOverItsRun(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2025 Riftbound League Of Legends LoL Origins Teemo #197/298 CGC 9 MINT", "", Matched, 652987, "Foil", ""},
		{"2026 Riftbound League Of Legends LoL Vendetta Showcase Ahri #SP3/006 CGC 10 PRISTINE", "SP3", Matched, 705996, "Foil", ""},
		{"2025 Riftbound League Of Legends LoL Origins Teemo #197 12/500 CGC 9 MINT", "", Ambiguous, 0, "",
			ReasonVariant},
	})
}

// A language is named by its abbreviations too, and by a region after the
// number.
func TestRiftboundReadsLanguageAbbreviations(t *testing.T) {
	var cases []riftboundCase
	for _, word := range []string{"CN", "JP", "KR", "ZH", "Simplified"} {
		cases = append(cases, riftboundCase{"2025 Riftbound League Of Legends LoL " + word + " Origins Teemo #197 CGC 9 MINT", "197",
			Rejected, 0, "", ReasonLanguage})
	}
	cases = append(cases, riftboundCase{"2025 Riftbound League Of Legends LoL Origins Teemo #197-CN CGC 9 MINT", "", Rejected, 0, "", ReasonLanguage})
	checkRiftbound(t, riftbound(t), cases)
}

// Secret Garden: the catalog's three cards are the English Secret Garden
// Box's (TCGplayer files the box beside them, under ids of 2026); the
// group's 2025-07-30 date is the Chinese gift box's, which the houses title
// "Simplified Chinese Secret Garden Gift Box" and price apart (a PSA 10
// Ivern $31 against $80 for the English). A title naming no language is
// the English card; "Gift Box" without the language is the Chinese box's
// wording, and is not explained.
func TestRiftboundReadsTheSecretGarden(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2026 Riftbound League of Legends Secret Garden Ivern #2 PSA 10", "2", Matched, 710875, "Foil", ""},
		{"2026 Riftbound League of Legends Secret Garden Gift Box Ivern #2 PSA 10", "2", Ambiguous, 0, "", ReasonUnexplained},
		{"2026 Riftbound League of Legends Simplified Chinese Secret Garden Gift Box Ivern #2 PSA 10", "2", Rejected, 0, "", ReasonLanguage},
	})
}

// The houses number the Arcane Box Set's Jinx #202b with the box's other
// lettered cards (036a, 068a, 111a, 159a, 246b); the catalog files it as
// PR #202, and no other product is numbered 202b. The alias reaches PR
// alone.
func TestRiftboundReadsANumberAlias(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2025 Riftbound League Of Legends LoL Promo Arcane Box Set Jinx #202b CGC 10 PRISTINE", "202b", Matched, 678052, "Foil", ""},
		{"2025 Riftbound League of Legends Origins Rebel Arcane Box Set Jinx #202b PSA 10", "202b", Matched, 678052, "Foil", ""},
		{"2025 Riftbound League of Legends Origins Release Event Jinx #202b PSA 10", "202b", Rejected, 0, "", ReasonNoSetOverlap},
	})
}

// Vendetta's SP cards are the "Crystal Rose" alternate arts, which the
// catalog does not tag: the words are explained only where the title's
// number is the SP card's.
func TestRiftboundReadsTheCrystalRose(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2026 Riftbound League of Legends Vendetta Crystal Rose Alternate Art Sona #SP2 PSA 10", "SP2", Matched, 706110, "Foil", ""},
		{"2026 Riftbound League of Legends Vendetta Crystal Rose Sona #2 PSA 10", "", Ambiguous, 0, "", ReasonUnexplained},
		{"2026 Riftbound League of Legends Vendetta Crystal Rose Mel #69a PSA 10", "069a", Ambiguous, 0, "", ReasonUnexplained},
	})
}
