package slabtitle

import (
	"maps"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// A finish word never chooses between products. Goldin's "Foil" is written on alternate arts and SP copies as much
// as on plain cards: where the set the title names holds more than one product under the number, a title whose only
// distinguishing word is a finish word is refused with them all; where it holds one, that one is the match.
func TestOnePieceAFinishWordChoosesNoProduct(t *testing.T) {
	o := onePiece(t)
	for title, want := range map[string][]int64{
		"2024 One Piece Wings of the Captain Foil #OP06093 Perona - BGS PRISTINE 10 Black Label": {541059, 541060},
		"2024 One Piece Wings of the Captain Foil #OP06119 Sanji - BGS PRISTINE 10 Black Label":  {541662, 541663},
	} {
		got := o.Match(row(title))
		if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, want) {
			t.Errorf("%q: got %s %s %d %v, want ambiguous variant %v", title, got.Status, got.Reason, got.ProductID, got.Candidates, want)
		}
	}
	checkOnePiece(t, o, []onePieceCase{
		// Starter Deck 2 holds Kid's ST02-013 as one product.
		{"2022 One Piece Starter Deck Worst Generation Foil SR Eustass \"Captain\" Kid #ST02-013 CGC 10 GEM MINT", Matched, 288261, "Foil", ""},
		// A variant word names the product; the finish word is its printing.
		{"2024 One Piece Wings of the Captain Alternate Art Foil #OP06093 Perona - BGS PRISTINE 10", Matched, 541060, "Foil", ""},
	})
}

// The words after the grade are the title's: a language, a variant word or
// a lot word there is read as it would be before the grader.
func TestOnePieceReadsTheWordsAfterTheGrade(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2022 One Piece Romance Dawn Alternate Art Nami #OP01-016 PSA 10 Japanese", Rejected, 0, "", ReasonLanguage},
		{"2022 One Piece Romance Dawn Alternate Art Nami #OP01-016 PSA 10 (Japanese)", Rejected, 0, "", ReasonLanguage},
		{"2022 One Piece Romance Dawn #OP01-120 Shanks - PSA GEM MT 10 - Manga Alternate Art", Matched, 454666, "Foil", ""},
		// Read before the grader too: "Alt Art" is no copy beside the manga one.
		{"2022 One Piece Romance Dawn Shanks #OP01-120 PSA 10 GEM MINT Alt Art", Ambiguous, 0, "", ReasonVariant},
		{"2023 One Piece Promo Pre Release Smoker #P-025 PSA 10 Winner", Matched, 482216, "Foil", ""},
		{"2025 One Piece Carrying On His Will Monkey D. Luffy #OP13-118 PSA 10 Red Super Alternate Art", Matched, 657401, "Foil", ""},
		{"2022 One Piece Romance Dawn Alternate Art Nami #OP01-016 PSA 10 Pair", Rejected, 0, "", ReasonNonSetProduct},
		{"2022 One Piece Romance Dawn Alternate Art Nami #OP01-016 PSA 10 - Two Cards", Rejected, 0, "", ReasonNonSetProduct},
		{"2022 One Piece Romance Dawn Alternate Art Nami #OP01-016 PSA 10 Prototype", Ambiguous, 0, "", ReasonUnexplained},
		{"2023 One Piece Pillars of Strength Alternate Art Nami #OP03-040 BGS PRISTINE 10 Black Label - Pop 5", Matched, 498254, "Foil", ""},
	})
}

// A title naming a language matches only a product of that language,
// wherever the word stands.
func TestOnePieceALanguageWordMatchesOnlyItsLanguage(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2024 One Piece Promo 1st Anniversary Set Japanese Nami #OP01-016 PSA 10", Rejected, 0, "", ReasonLanguage},
		{"2024 One Piece Promo 1st Anniversary Set Nami #OP01-016 PSA 10 Japanese", Rejected, 0, "", ReasonLanguage},
		{"2025 One Piece 3rd Anniversary Set Nami #OP11-054 PSA 9 Japanese", Matched, 680492, "Foil", ""},
		// Two stored Fanatics titles name a Japan-only anniversary product
		// without "Japanese": they stay refused.
		{"2024 One Piece 2nd Anniversary Set SR Sabo #OP04-083 CGC 10 PRISTINE", Ambiguous, 0, "", ReasonVariant},
	})
}

// A number written by its digits alone names a card only where one card of
// the set the title names has those digits and that name, whatever letters
// its number opens with; a title naming a label, among the products carrying
// it: OP09 holds Luffy as OP09-119 and as OP05-119, and only OP09-119 is a
// Manga.
func TestOnePieceDigitsAloneMustNameOneCardOfTheSet(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2025 One Piece PRB02 #005 Monkey D. Luffy - PSA GEM MT 10", Ambiguous, 0, "", ReasonSeveralCards},
		{"2025 One Piece PRB02 #002 Trafalgar Law - PSA GEM MT 10", Ambiguous, 0, "", ReasonSeveralCards},
		{"2022 One Piece Promo #006 Monkey D. Luffy - PSA GEM MT 10", Ambiguous, 0, "", ReasonSeveralCards},
		{"2023 One Piece Promo #013 Eustass \"Captain\" Kid - PSA GEM MT 10", Ambiguous, 0, "", ReasonSeveralCards},
		{"2026 One Piece Promo #119 Monkey D. Luffy - PSA GEM MT 10", Ambiguous, 0, "", ReasonSeveralCards},
		{"2023 One Piece OP03 Alternate Art #040 Nami - PSA GEM MT 10", Matched, 498254, "Foil", ""},
		{"2024 One Piece Emperors in the New World Manga Alternate Art #119 Monkey D. Luffy - PSA GEM MT 10",
			Matched, 597068, "Foil", ""},
		{"2024 One Piece Emperors in the New World #119 Monkey D. Luffy - PSA GEM MT 10", Ambiguous, 0, "",
			ReasonSeveralCards},
	})
}

// A rarity word is excused only where it is the product's rarity.
func TestOnePieceARarityWordMustBeTheCardsRarity(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		// Starter Deck 2 holds Kid's ST02-013, a Super Rare, as one product.
		{"2022 One Piece Starter Deck Worst Generation SEC Eustass \"Captain\" Kid #ST02-013 CGC 10", Ambiguous, 0, "", ReasonUnexplained},
		{"2022 One Piece Starter Deck Worst Generation SR Eustass \"Captain\" Kid #ST02-013 CGC 10", Matched, 288261, "Foil", ""},
	})
}

// A printing the site's own call resolves to another printing, or to none,
// is not stored.
func TestOnePieceStoresOnlyWhatTheSiteResolves(t *testing.T) {
	o := onePiece(t)
	at := slices.IndexFunc(o.byNumber["op03040"], func(c *onePieceCard) bool { return c.product == 498254 })
	if at < 0 {
		t.Fatal("OP03-040's alternate art is not indexed")
	}
	chosen := *o.byNumber["op03040"][at]
	card := *chosen.card
	card.FoilUUIDs = maps.Clone(card.FoilUUIDs)
	card.FoilUUIDs[matcher.FinishFoil] = "another printing"
	chosen.card = &card
	got := printedAs(o.backend, Verdict{}, chosen.product, chosen.card, "")
	if got.Status != Ambiguous || got.Reason != ReasonPrinting {
		t.Errorf("got %s %s %d, want ambiguous printing", got.Status, got.Reason, got.ProductID)
	}
}

// A name inside another name loses to it: "O-Nami" is not also "Nami".
func TestOnePieceTheLongerNameWins(t *testing.T) {
	nami := &onePieceCard{card: &matcher.Card{Name: "Nami"}, name: "nami"}
	oNami := &onePieceCard{card: &matcher.Card{Name: "O-Nami"}, name: "o nami"}
	o := &OnePiece{byNumber: map[string][]*onePieceCard{"op06101": {nami, oNami}}}
	got := o.named("OP06-101", "wings of the captain alternate art o nami")
	if len(got) != 1 || got[0] != oNami {
		t.Errorf("named %v, want O-Nami alone", namesOf(got))
	}
	got = o.named("OP06-101", "nami")
	if len(got) != 1 || got[0] != nami {
		t.Errorf("named %v, want Nami alone", namesOf(got))
	}
}

// A set code with two parts is named by its first ("OP14" for OP14-EB04),
// and a set name that holds a grader's word ("Ace") is no grader.
func TestOnePieceReadsASetsCodeAndNameAsWritten(t *testing.T) {
	o := onePiece(t)
	checkOnePiece(t, o, []onePieceCase{
		{"2026 One Piece OP14 Alternate Art #001 Trafalgar Law PSA 10", Matched, 666519, "Foil", ""},
	})
	// The catalog numbers Izo ST22-002 (ST22-004 is Elmy); the deck holds
	// Izo plain and parallel, so the title names the parallel.
	got := o.Match(Row{Grader: "PSA", Grade: 10, Title: "2025 One Piece Starter Deck Ace & Newgate Parallel Izo #ST22-002"})
	if got.Status != Matched || got.ProductID != 647686 || got.Grader != "PSA" {
		t.Errorf("got %s %s %d %s, want matched 647686 graded PSA", got.Status, got.Reason, got.ProductID, got.Grader)
	}
}

// The house's stated number stands in for a title number that names no
// card at all ("#OP13", a code cut short); one that names another card is a
// disagreement.
func TestOnePieceATitleNumberNamingAnotherCardDisagrees(t *testing.T) {
	o := onePiece(t)
	cut := o.Match(Row{Grader: "CGC", Grade: 10, Number: "OP13-119",
		Title: "2025 One Piece Carrying On His Will SEC Alt Art Portgas D. Ace #OP13 CGC 10 PRISTINE"})
	if cut.Status != Matched || cut.ProductID != 657408 {
		t.Errorf("cut number: got %s %s %d, want matched 657408", cut.Status, cut.Reason, cut.ProductID)
	}
	other := o.Match(Row{Grader: "PSA", Grade: 10, Number: "OP01-016",
		Title: "2022 One Piece Romance Dawn Alternate Art Nami #OP01-017 PSA 10"})
	if other.Status != Ambiguous || other.Reason != ReasonNumberMismatch {
		t.Errorf("another card's number: got %s %s %d, want ambiguous number_mismatch", other.Status, other.Reason, other.ProductID)
	}
}

// A serial number is a print run over a slash, of any length and before or after the grade: a whole number no
// larger than the run, or the run alone. A grade ("9.5/10") is no whole number over a run, and a season ("23/24":
// two years one apart) is no serial where a season stands, before the grader.
func TestOnePieceReadsASerialNumberOnly(t *testing.T) {
	o := onePiece(t)
	for title, serial := range map[string]bool{
		"Shanks #OP01-120 670/1000 PSA 10":           true,
		"Shanks (#0983/1065) - BGS PRISTINE 10":      true,
		"Roronoa Zoro #OP12-020 /2700":               true,
		"Monkey D. Luffy (#001/077) - PSA 10":        true,
		"Nami #OP01-016 PSA 10 23/50":                true,
		"Nami #OP01-016 PSA 10 1/1":                  true,
		"Nami #OP01-016 23/50 PSA 10":                true,
		"Nami #OP01-016 PSA 10 23/24":                true,
		"Shanks #OP01-120 BGS 9.5/10":                false,
		"Championship 23/24 Shanks #OP01-120 PSA 10": false,
		"Shanks #OP01-120 50/23 PSA 10":              false,
	} {
		_, got := o.cutSerials(title, nil)
		if got != serial {
			t.Errorf("cutSerials(%q) = %v, want %v", title, got, serial)
		}
	}
}

// The catalog states no print run, so a serial-numbered product is never
// the match: its title cannot be told from another run's.
func TestOnePieceNeverFilesASerialNumberedProduct(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2026 One Piece Promo Serialized Roronoa Zoro #OP12-020 /2700 PSA 10", Ambiguous, 0, "", ReasonVariant},
		{"2023 One Piece Promo Serialized Monkey D. Luffy #ST01-001 PSA 10", Ambiguous, 0, "", ReasonVariant},
	})
}

// Four promotion cards carry no label in the catalog. One of them beside
// labelled promos of its number may be a label the catalog lost, so a title
// naming no label is refused; one alone under its number is the promo.
func TestOnePieceAnUnlabelledPromoMatchesOnlyAlone(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2024 One Piece Promo Monkey D. Luffy #ST10-006 PSA 10", Ambiguous, 0, "", ReasonVariant},
		{"2024 One Piece Promo Eustass \"Captain\" Kid #ST10-013 PSA 10", Ambiguous, 0, "", ReasonVariant},
		{"2024 One Piece Promo Trafalgar Law #ST10-010 PSA 10", Matched, 539207, "Foil", ""},
		{"2026 One Piece Promo Monkey D. Luffy #OP15-119 PSA 10", Matched, 710742, "Foil", ""},
	})
}

// A promo is no older than its card: a title dated before the set its
// number opens with came out is not the promo. (The date of a promotion
// itself is read only where the catalog dates its label.)
func TestOnePieceAPromoIsNoOlderThanItsCard(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2025 One Piece Promo Illustration Box Volume 3 Monkey D. Luffy #OP07-109 PSA 10", Matched, 650706, "Foil", ""},
		{"2023 One Piece Promo Illustration Box Volume 3 Monkey D. Luffy #OP07-109 PSA 10", Ambiguous, 0, "", ReasonYear},
	})
}

// What the tail may excuse, and the promo year of a card numbered under a
// two-part set code.
func TestOnePieceReadsTheGradeWordingInItsPlace(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2022 One Piece Romance Dawn Alternate Art Nami #OP01-016 PSA 10 (2)", Rejected, 0, "", ReasonNonSetProduct},
		{"2022 One Piece Romance Dawn Alternate Art Nami #OP01-016 PSA 10 23/50", Ambiguous, 0, "", ReasonVariant},
		{"2022 One Piece Romance Dawn Alternate Art Nami #OP01-016 PSA 10 1/1", Ambiguous, 0, "", ReasonVariant},
		{"2022 One Piece Romance Dawn Nami #OP01-016 PSA 10 PR", Ambiguous, 0, "", ReasonUnexplained},
		{"2022 One Piece Romance Dawn Nami #OP01-016 PSA 10 3", Ambiguous, 0, "", ReasonUnexplained},
		{"2022 One Piece Romance Dawn Nami #OP01-016 PSA 10 Altered", Rejected, 0, "", ReasonVariant},
		{"2023 One Piece Pillars of Strength Alternate Art Nami #OP03-040 BGS 9.5 Gold Label", Matched, 498254, "Foil", ""},
		{"2023 One Piece Pillars of Strength Alternate Art Nami #OP03-040 PSA 10 - Pop 1, None Higher", Matched, 498254, "Foil", ""},
		{"2023 One Piece Pillars of Strength Alternate Art Nami #OP03-040 PSA 10 - Pop 1 of 1", Matched, 498254, "Foil", ""},
		{"2023 One Piece Pillars of Strength Alternate Art Nami #OP03-040 PSA 1 PR", Matched, 498254, "Foil", ""},
		{"2022 One Piece Promo Monkey D. Luffy #OP15-119 PSA 10", Ambiguous, 0, "", ReasonYear},
		{"2026 One Piece Promo Monkey D. Luffy #OP15-119 PSA 10", Matched, 710742, "Foil", ""},
	})
}
