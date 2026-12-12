package slabtitle

import (
	"flag"
	"fmt"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// yugiohMarket answers the marketplace reading around the shared Yu-Gi-Oh!
// matcher, skipping the test where the run carries no Yu-Gi-Oh! datastore.
func yugiohMarket(t *testing.T) *YuGiOhMarket {
	t.Helper()
	market, err := NewYuGiOhMarket(yuGiOh(t))
	if err != nil {
		t.Fatalf("build the Yu-Gi-Oh! marketplace reading: %v", err)
	}
	return market
}

// listedYugioh is a marketplace listing of a Yu-Gi-Oh! card with the title
// given and nothing stated beside it.
func listedYugioh(title string) Row {
	return Row{Kind: "listing", Source: "ebay", ID: "x", Game: string(matcher.GameYuGiOh), Title: title}
}

func TestYuGiOhMarketGolden(t *testing.T) {
	runMarketGolden(t, matcher.GameYuGiOh, yugiohMarket(t).Match)
}

func TestYuGiOhHasAMarketplaceReading(t *testing.T) {
	got := MarketplaceVersion(matcher.GameYuGiOh)
	if got != YuGiOhMarketVersion {
		t.Errorf("MarketplaceVersion(yugioh) = %q, want %q", got, YuGiOhMarketVersion)
	}
	if flag.Lookup("update-ebay-yugioh") == nil {
		t.Error("no -update-ebay-yugioh flag: the reading was registered after the flags were made")
	}
	if MarketplaceProductDecides(YuGiOhMarketVersion) {
		t.Error("a Yu-Gi-Oh! product verdict supplies a listing's match: no product record is read")
	}
}

func TestYuGiOhMarketHoldsNothingOnlyTheHouseReads(t *testing.T) {
	// The marketplace reads through a copy of the matcher whose
	// yugiohHouseOnly is the zero value: every field of it, one added later
	// included, as the printed form of each field is compared.
	y := yuGiOh(t)
	market := yugiohMarket(t)
	got, zero := fmt.Sprintf("%#v", market.yugioh.yugiohHouseOnly), fmt.Sprintf("%#v", yugiohHouseOnly{})
	if got != zero {
		t.Errorf("the marketplace's matcher holds house-only state: %.300s", got)
	}
	if len(y.reprintWords) == 0 {
		t.Error("the house matcher misses some of what only the house reading reads")
	}
}

func TestYuGiOhMarketReadsTheHousesSetWords(t *testing.T) {
	// The houses' words for a set ("Astral Pack One") name it in a seller's
	// title too. Written for the test.
	got := yugiohMarket(t).Match(listedYugioh("The Gates of Dark World #EN013 Astral Pack One CGC 8.5"))
	if got.Status != Matched || got.ProductID != 77999 {
		t.Errorf("%s %d %s, want matched 77999", got.Status, got.ProductID, got.Reason)
	}
}

func TestYuGiOhMarketReadsNoHouseWording(t *testing.T) {
	// The houses' "Reprint" names a reprint set's print in a house's title
	// only: a seller's title saying the same is not matched. Written for the
	// test.
	market := yugiohMarket(t)
	for _, title := range []string{
		"2024 Pharaoh's Servant Reprint #PSV-EN046 Kiseitai Common SGC 6.5",
	} {
		house := yuGiOh(t).Match(Row{Kind: "sale", Source: "fanatics", ID: "x", Game: "Yugioh", Title: title})
		if house.Status != Matched {
			t.Fatalf("the house reads %q %s %s, want it matched", title, house.Status, house.Reason)
		}
		got := market.Match(listedYugioh(title))
		if got.Status == Matched {
			t.Errorf("%q: matched %d, want no match", title, got.ProductID)
		}
	}
}

func TestYuGiOhMarketRefusesWhatIsNoEnglishSlabbedCard(t *testing.T) {
	// A language word or a flag other than an English-speaking country's, a
	// grade asked about, another game, a proxy and several cards are each
	// refused, the slab kept where one is read. Written for the test.
	market := yugiohMarket(t)
	for _, tc := range []struct{ title, reason string }{
		{"Time Seal #PSV-EN007 Japanese BGS 8", ReasonLanguage},
		{"Time Seal #PSV-EN007 KOR SGC 8", ReasonLanguage},
		{"Time Seal #PSV-EN007 Deutsch PSA 7", ReasonLanguage},
		{"CGC 6 Français Time Seal #PSV-EN007", ReasonLanguage},
		{"Time Seal #PSV-EN007 Italiano BGS 6", ReasonLanguage},
		{"Time Seal Espanol #PSV-EN007 PSA 5", ReasonLanguage},
		{"SGC 7 Time Seal #PSV-EN007 Português", ReasonLanguage},
		{"🇯🇵 Time Seal #PSV-EN007 CGC 8", ReasonLanguage},
		{"Burning Land #PSV-EN061 Pharaoh's Servant CGC 9.5?", ReasonNotGraded},
		{"PSA 8 Union Arena Sorcerer #112 Uncommon foil", ReasonNonSetProduct},
		{"Bio-Mage Orica Proxy BGS 9.5", ReasonNonSetProduct},
		{"Bio-Mage Playset SGC 6", ReasonSeveralCards},
	} {
		got := market.Match(listedYugioh(tc.title))
		if got.Status != Rejected || got.Reason != tc.reason {
			t.Errorf("%q: %s %s, want rejected %s", tc.title, got.Status, got.Reason, tc.reason)
		}
	}
}

func TestYuGiOhMarketKeepsCardNamesHoldingAReject(t *testing.T) {
	// A card whose name holds a word that refuses a listing ("Proxy") or is
	// a grade ("7") is read as the card. Written for the test.
	market := yugiohMarket(t)
	for _, tc := range []struct {
		title string
		grade float64
	}{
		{"2017 Mega Tins Limited Edition #CT14-EN003 Proxy Dragon BGS 9", 9},
		{"PSA 7 First Edition Ancient Sanctuary #AST-091 7", 7},
	} {
		got := market.Match(listedYugioh(tc.title))
		if got.Status != Matched || got.Grade != tc.grade {
			t.Errorf("%q: %s %s grade %g, want matched at %g", tc.title, got.Status, got.Reason, got.Grade, tc.grade)
		}
	}
}

func TestYuGiOhMarketReadsThePrintedCode(t *testing.T) {
	// The code printed on the card names its set and number however a seller
	// writes it: with or without its hyphen, its "EN" or "#", in lower case,
	// split by spaces. Written for the test.
	market := yugiohMarket(t)
	for _, tc := range []struct {
		title    string
		product  int64
		printing string
	}{
		{"Swordsman of Landstar LON-002 1st Edition BGS 6", 22475, "1st Edition"},
		{"BGS 6 Swordsman of Landstar lon002 1st Ed", 22475, "1st Edition"},
		{"1st Edition Swordsman of Landstar LON 002 CGC 6", 22475, "1st Edition"},
		{"Flamvell Firedog AP01-EN004 PSA 9", 77990, "Unlimited"},
		{"Flamvell Firedog AP01EN004 PSA 9", 77990, "Unlimited"},
		{"Flamvell Firedog AP01 EN004 CGC 9", 77990, "Unlimited"},
		{"Flamvell Firedog ap01-en 004 PSA 9", 77990, "Unlimited"},
		{"Flamvell Firedog #AP01-EN004 SGC 9", 77990, "Unlimited"},
	} {
		got := market.Match(listedYugioh(tc.title))
		if got.Status != Matched || got.ProductID != tc.product || got.Printing != tc.printing {
			t.Errorf("%q: %s %d %q %s, want matched %d %q", tc.title, got.Status, got.ProductID, got.Printing,
				got.Reason, tc.product, tc.printing)
		}
	}
}

func TestYuGiOhMarketCodeAndNameMustAgree(t *testing.T) {
	// A code naming another card than the name, a code of another language
	// and a European print the catalog sells under no product are no match.
	// Written for the test.
	market := yugiohMarket(t)
	for _, tc := range []struct{ title, reason string }{
		{"Bio-Mage LON-044 1st Edition CGC 5", ReasonNoCard},
		{"Mystical Sand AP01-KR019 BGS 8", ReasonLanguage},
		{"Mystical Sand AP01-JP019 SGC 9", ReasonLanguage},
		{"Scroll of Bewitchment LON-E048 1st Edition PSA 4", ReasonNoCard},
	} {
		got := market.Match(listedYugioh(tc.title))
		if got.Status == Matched || got.Reason != tc.reason {
			t.Errorf("%q: %s %d %s, want %s", tc.title, got.Status, got.ProductID, got.Reason, tc.reason)
		}
	}
}

func TestYuGiOhMarketRefusesTwoCodes(t *testing.T) {
	// Two codes of different cards name several cards, whichever name is
	// written. Written for the test.
	market := yugiohMarket(t)
	for _, title := range []string{
		"Swordsman of Landstar LON-002 Spirit of the Breeze LON-037 1st Edition BGS 6",
		"PSA 7 LON-002 LON-037 Swordsman of Landstar",
	} {
		got := market.Match(listedYugioh(title))
		if got.Status != Rejected || got.Reason != ReasonSeveralCards {
			t.Errorf("%q: %s %s, want rejected %s", title, got.Status, got.Reason, ReasonSeveralCards)
		}
	}
}

func TestYuGiOhMarketReadsSellersEditionWords(t *testing.T) {
	// "1st", "Unl", "LE" and "Limited" alone state the edition as the house's
	// wordings do; a negated or questioned edition ("Not 1st Edition", "1st
	// ed?") and silence state none, so a product sold in two stays open.
	market := yugiohMarket(t)
	for _, tc := range []struct {
		title    string
		status   Status
		printing string
	}{
		{"Spirit of the Breeze LON-037 1st PSA 5", Matched, "1st Edition"},
		{"Spirit of the Breeze LON-037 Unl PSA 5", Matched, "Unlimited"},
		{"X-Saber Axel HA01-EN010 LE BGS 7", Matched, "Limited"},
		{"X-Saber Axel HA01-EN010 Limited BGS 7", Matched, "Limited"},
		{"Spirit of the Breeze LON-037 Not 1st Edition PSA 5", Ambiguous, ""},
		{"Spirit of the Breeze LON-037 1st ed? PSA 5", Ambiguous, ""},
		{"BGS 7 Spirit of the Breeze LON-037 First Edition ?", Ambiguous, ""},
		{"Spirit of the Breeze LON-037 Unl? PSA 5", Ambiguous, ""},
		{"Spirit of the Breeze LON-037 PSA 5", Ambiguous, ""},
		{"PSA 5 LON-037 1st Unlimited Spirit of the Breeze", Ambiguous, ""},
	} {
		got := market.Match(listedYugioh(tc.title))
		if got.Status != tc.status || got.Printing != tc.printing {
			t.Errorf("%q: %s %q %s, want %s %q", tc.title, got.Status, got.Printing, got.Reason, tc.status, tc.printing)
		}
	}
}

func TestYuGiOhMarketReadsSellersRarityWords(t *testing.T) {
	// Sellers' shorter rarity words ("PSR", "QCR", "CR", "Platinum") pick a
	// rarity the code holds, as the house's do; a word meaning several the
	// code holds ("Prismatic") and silence pick none. Written for the test.
	market := yugiohMarket(t)
	for _, tc := range []struct {
		title   string
		status  Status
		product int64
	}{
		{"Summoning Curse RA03-EN057 PSR 1st Edition PSA 8", Matched, 592571},
		{"BGS 8.5 1st Ed Platinum Summoning Curse RA03-EN057", Matched, 592571},
		{"Summoning Curse QCR RA03-EN057 1st CGC 9", Matched, 592572},
		{"RA03-EN057 Summoning Curse 1st PCR SGC 7", Matched, 592570},
		{"Union Controller MZTM-EN022 CR 1st Edition PSA 9", Matched, 622024},
		{"SGC 8 Union Controller Collector Rare MZTM-EN022 1st", Matched, 622024},
		{"Noble Arms Museum 1st QCScR DUNE-EN057 CGC 6", Matched, 504874},
		{"Noble Arms Museum DUNE-EN057 U Rare 1st Edition BGS 6", Matched, 504873},
		{"Summoning Curse RA03-EN057 Prismatic 1st PSA 9", Ambiguous, 0},
		{"Union Controller MZTM-EN022 1st Edition PSA 9", Ambiguous, 0},
	} {
		got := market.Match(listedYugioh(tc.title))
		if got.Status != tc.status || got.ProductID != tc.product {
			t.Errorf("%q: %s %d %s, want %s %d", tc.title, got.Status, got.ProductID, got.Reason, tc.status, tc.product)
		}
	}
}

func TestYuGiOhMarketReadsANameInANamedSet(t *testing.T) {
	// With no code, a set named and a card of it name the product the set holds
	// at one number ("Premium Gold", not the rarity "Premium Gold Rare"); a card
	// the sets named hold at two numbers, or a name with no set, names none.
	market := yugiohMarket(t)
	for _, tc := range []struct {
		title   string
		status  Status
		product int64
	}{
		{"Ancient Sanctuary 1st Edition The Kick Man PSA 7", Matched, 23222},
		{"Mystical Sand Astral Pack 1 Common BGS 8", Matched, 78008},
		{"SGC 4 Dynatherium first edition Premium Gold", Matched, 81646},
		{"Premium Gold Rare Dynatherium SGC 4 first ed", Ambiguous, 0},
		{"CGC 5.5 Scroll of Bewitchment, Labyrinth of Nightmare, 1st", Ambiguous, 0},
		{"BGS 6.5 1st Ed Crass Clown, Metal Raiders", Ambiguous, 0},
		{"Soul Tiger 1st Ed Invasion of Chaos CGC 7", Ambiguous, 0},
		{"SGC 5.5 1st Ed Gogiga Gagagigo", Unmatched, 0},
	} {
		got := market.Match(listedYugioh(tc.title))
		if got.Status != tc.status || got.ProductID != tc.product {
			t.Errorf("%q: %s %d %s, want %s %d", tc.title, got.Status, got.ProductID, got.Reason, tc.status, tc.product)
		}
	}
}

func TestYuGiOhMarketHoldsANameToTheYear(t *testing.T) {
	// A spelling only one twin print has names it unless the title's year
	// names the other, as the house reads it. Written for the test.
	market := yugiohMarket(t)
	for _, tc := range []struct {
		title   string
		status  Status
		product int64
	}{
		{"SGC 3 1x tcg Konami mrd en018 Black Skull Dragon", Matched, 486257},
		{"1x Konami tcg SGC 3 2023 mrd en018 Black Skull Dragon", Matched, 486257},
		{"1x Konami tcg SGC 3 2002 mrd en018 Black Skull Dragon", Ambiguous, 0},
		{"1x Konami tcg SGC 3 2002 mrd en018 B. Skull Dragon", Matched, 476288},
	} {
		got := market.Match(listedYugioh(tc.title))
		if got.Status != tc.status || got.ProductID != tc.product {
			t.Errorf("%q: %s %d %s, want %s %d", tc.title, got.Status, got.ProductID, got.Reason, tc.status, tc.product)
		}
	}
}
