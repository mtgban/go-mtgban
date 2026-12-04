package slabtitle

import (
	"testing"

	"github.com/mtgban/go-mtgban/mtgban"
)

// The first nine titles are real Fanatics Collect titles a review found
// matched to the plain set card. Each is a stamped, league, prize-pack or
// store copy the catalog files as another product; none may be matched to
// the plain card.
func TestPokemonLeavesACopyWithWordsItCannotExplain(t *testing.T) {
	p := pokemon(t)
	for title, plain := range map[string]int64{
		"2017 Pokemon Sun & Moon Shining Legends Let's Play Raikou #32 CGC 9.5 MINT+":                     146688,
		"2026 Pokemon Mega Evolution Phantasmal Flames Play Prize Pack #9 Holo Charmander #11 CGC 10 GEM": 662143,
		"2013 Pokemon Black & White Plasma Freeze City Championships Cross Holo Glaceon #23 PSA 7 NRMT":   85749,
		"2019 Pokemon Sun & Moon Team Up Costco Exclusive Holo Charizard #14 CGC 10 GEM MINT":             183785,
		"2008 Pokemon Diamond & Pearl League Legends Awakened Azelf #19 CGC 9 MINT":                       83675,
		"2025 Pokemon Scarlet & Violet White Flare Unova Heavy Hitters Premium Zoroark #62 CGC 8.5":       642174,
		"2024 Pokemon SV Shrouded Fable Kingdra Ex Illustration Collection Seadra #11 CGC 9 MINT":         560321,
		"2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 W Stamp PSA 9 MINT":                  89324,
		"2002 Pokemon Legendary Collection Reverse Holo Slowpoke Winner #93 PSA 9 MINT":                   89324,
	} {
		got := p.Match(row(title))
		if got.Status == Matched {
			t.Errorf("%q: matched %d %q; the plain card is %d and this is not it", title, got.ProductID, got.Printing, plain)
		}
	}
	got := p.Match(row("2002 Pokemon Legendary Collection Reverse Holo Slowpoke Winner #93 PSA 9 MINT"))
	if got.Status != Ambiguous || got.Reason != ReasonUnexplained {
		t.Errorf("got %s %s, want ambiguous unexplained_words", got.Status, got.Reason)
	}
}

func TestPokemonReadsTheSetNamedAfterTheEra(t *testing.T) {
	// The houses open with the era ("Diamond & Pearl", "Black & White"), which
	// is also a set of its own; the set named after it is the card's.
	p := pokemon(t)
	for title, product := range map[string]int64{
		"2008 Pokemon Diamond & Pearl Majestic Dawn Holo Palkia #11 PSA 9 MINT": 87908,
		"2007 Pokemon Diamond & Pearl Secret Wonders Weavile #40 PSA 9 MINT":    90532,
		"2013 Pokemon Black & White Plasma Storm Maractus #11 PSA 10 GEM MINT":  87191,
	} {
		got := p.Match(row(title))
		if namedProduct(got) != product {
			t.Errorf("%q: got %s %d (%s %v), want %d", title, got.Status, got.ProductID, got.Reason, got.Candidates,
				product)
		}
	}
	base := p.Match(row("2007 Pokemon Diamond & Pearl Gengar #27 CGC 4.5 VGEX+"))
	if namedProduct(base) != 85675 {
		t.Errorf("the era's own set: got %s %d (%s %v), want 85675", base.Status, base.ProductID, base.Reason,
			base.Candidates)
	}
}

func TestPokemonDoesNotAnswerAPlainPrintingToATitleThatSaysHolo(t *testing.T) {
	got := pokemon(t).Match(row("2013 Pokemon Black & White Plasma Freeze Holo Glaceon #23 PSA 7 NRMT"))
	if got.Status == Matched {
		t.Errorf("matched %d %q for a title that says Holo", got.ProductID, got.Printing)
	}
}

func TestPokemonKeepsReverseHoloStrictForACardThatIsNotAPattern(t *testing.T) {
	// Lugia EX has promo types (teamplasma, fullart) that are not patterns.
	got := pokemon(t).Match(row("2012 Pokemon Black & White Plasma Storm Reverse Holo Full Art Lugia EX #134 PSA 7 NRMT"))
	if got.Status == Matched {
		t.Errorf("matched %d %q for a reverse holo that does not exist", got.ProductID, got.Printing)
	}
}

func TestPokemonScreensTheWholeTitleNotOnlyWhatPrecedesTheGrader(t *testing.T) {
	p := pokemon(t)
	for title, reason := range map[string]string{
		"2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 PSA 9 MINT Japanese":   ReasonLanguage,
		"2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 PSA 9 MINT - Lot of 2": ReasonNonSetProduct,
		"2004 Pokemon EX Team Rocket Returns Holo Snorlax Ex #104 PSA AUTH AUTO 10":         ReasonVariant,
		"2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 PSA 8 NM-MT (OC)":      ReasonQualifiedGrade,
		"2000 Pokemon Team Rocket Sleep! #79 CGC AUTH":                                      ReasonNoGrade,
		"2019 Pokemon Sun & Moon Hidden Fates Shiny Rare Quagsire #SV10 CGC ALTERED AUTH":   ReasonNoGrade,
	} {
		got := p.Match(row(title))
		if got.Status != Rejected || got.Reason != reason {
			t.Errorf("%q: got %s %s, want rejected %s", title, got.Status, got.Reason, reason)
		}
	}
}

func TestPokemonDoesNotMatchASetYearsFromTheTitle(t *testing.T) {
	p := pokemon(t)
	got := p.Match(row("2020 Pokemon Legendary Collection Reverse Holo Slowpoke #93 PSA 9 MINT"))
	if got.Status != Ambiguous || got.Reason != ReasonYear {
		t.Errorf("got %s %s, want ambiguous year: Legendary Collection is 2002", got.Status, got.Reason)
	}
	near := p.Match(row("2001 Pokemon Legendary Collection Reverse Holo Slowpoke #93 PSA 9 MINT"))
	if near.Status != Matched {
		t.Errorf("a year either side is still the set: got %s %s", near.Status, near.Reason)
	}
}

func TestPokemonDoesNotBorrowAnotherGradersScore(t *testing.T) {
	r := row("2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 ACE 10")
	r.Grader = "PSA"
	got := pokemon(t).Match(r)
	if got.Status != Rejected || got.Reason != ReasonGradeMismatch {
		t.Errorf("got %s %s grade %v, want rejected grade_mismatch", got.Status, got.Reason, got.Grade)
	}
}

func TestPokemonMatchesTheMetalCardWhenTheTitleNamesIt(t *testing.T) {
	got := pokemon(t).Match(row("2023 Pokemon Scarlet & Violet 151 Metal Mew EX #205 PSA 10 GEM MINT"))
	if got.Status != Matched || got.ProductID != 519481 {
		t.Errorf("got %s %d (%s), want matched 519481, the metal card", got.Status, got.ProductID, got.Reason)
	}
}

func TestPokemonDoesNotShortenASetNameToOneWord(t *testing.T) {
	// "Dragon Vault" must not be read out of "EX Dragon Frontiers".
	got := pokemon(t).Match(row("2003 Pokemon EX Dragon Frontiers Holo Rayquaza #11 PSA 9 MINT"))
	if got.Status == Matched && got.ProductID == 88631 {
		t.Error("matched Dragon Vault from a title that names Dragon Frontiers")
	}
}

func TestNumberKey(t *testing.T) {
	for number, want := range map[string]string{
		"004": "4", "93": "93", "SV22": "sv22", "004/102": "4", "3/T": "3/t", "0": "0", "TG13/TG30": "tg13", "RC7/RC25": "rc7", " 12 ": "12",
	} {
		got := numberKey(number)
		if got != want {
			t.Errorf("numberKey(%q) = %q, want %q", number, got, want)
		}
	}
}

func TestPokemonTriesTheLongerNameFirst(t *testing.T) {
	p := pokemon(t)
	got := p.Match(row("2000 Pokemon Team Rocket Holo Dark Charizard #4 PSA 9 MINT"))
	if got.Status != Matched {
		t.Fatalf("got %s %s %v, want the Team Rocket Dark Charizard", got.Status, got.Reason, got.Candidates)
	}
	co, err := p.backend.GetUUID(got.CardID)
	if err != nil || co.Name != "Dark Charizard" {
		t.Errorf("matched %q, want Dark Charizard", got.CardID)
	}
}

func TestPokemonTakesTheTitlesGradeWhereTheHousesDiffers(t *testing.T) {
	// Fanatics writes an old-scale CGC 9.5 slab as 10 in its grade field; the
	// label, and so the title, says 9.5 (owner, 2026-12-01).
	const title = "1999 Pokemon Base Set Holo Clefairy #5 CGC 9.5 GEM MINT"
	for _, tc := range []struct {
		name       string
		grade      float64
		wantReason string
	}{
		{"house says 10", 10, ReasonGradeMismatch},
		{"house agrees", 9.5, ""},
		{"house states none", 0, ""},
	} {
		r := row(title)
		r.Grader, r.Grade = "CGC", tc.grade
		got := pokemon(t).Match(r)
		if got.Status != Matched {
			t.Fatalf("%s: Status = %s %s", tc.name, got.Status, got.Reason)
		}
		if got.Grader != "CGC" || got.Grade != 9.5 || got.Reason != tc.wantReason ||
			got.GradeLabel != mtgban.GradeLabelGemMint {
			t.Errorf("%s: got %s %v %q label %q, want CGC 9.5 %q %q",
				tc.name, got.Grader, got.Grade, got.Reason, got.GradeLabel, tc.wantReason, mtgban.GradeLabelGemMint)
		}
	}
}

func TestPokemonUsesTheHousesGradeWhereTheTitleHasNone(t *testing.T) {
	r := row("1999 Pokemon Base Set Holo Clefairy #5 CGC")
	r.Grader, r.Grade = "CGC", 10
	got := pokemon(t).Match(r)
	if got.Grade != 10 || got.Reason == ReasonGradeMismatch {
		t.Errorf("got status %s grade %v reason %q, want grade 10 and no mismatch", got.Status, got.Grade, got.Reason)
	}
}
