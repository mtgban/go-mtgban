package slabtitle

import (
	"flag"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// magicMarket answers the marketplace reading around the shared Magic
// matcher, skipping the test where the run carries no Magic datastore.
func magicMarket(t *testing.T) *MagicMarket {
	t.Helper()
	market, err := NewMagicMarket(magic(t))
	if err != nil {
		t.Fatalf("build the Magic marketplace reading: %v", err)
	}
	return market
}

// listed is a marketplace listing with the title given and nothing stated
// beside it.
func listed(title string) Row {
	return Row{Kind: "listing", Source: "ebay", ID: "x", Game: string(matcher.GameMagic), Title: title}
}

func TestMagicMarketGolden(t *testing.T) {
	runMarketGolden(t, matcher.GameMagic, magicMarket(t).Match)
}

func TestMagicHasAMarketplaceReading(t *testing.T) {
	got := MarketplaceVersion(matcher.GameMagic)
	if got != MagicMarketVersion {
		t.Errorf("MarketplaceVersion(magic) = %q, want %q", got, MagicMarketVersion)
	}
	if flag.Lookup("update-ebay-magic") == nil {
		t.Error("no -update-ebay-magic flag: the reading was registered after the flags were made")
	}
}

func TestMagicMarketHoldsNothingOnlyTheHouseReads(t *testing.T) {
	// The marketplace reads through a copy of the matcher whose
	// magicHouseOnly is the zero value: every field of it, one added later
	// included, as the printed form of each field is compared, nil against
	// nil.
	m := magic(t)
	market := magicMarket(t)
	got, zero := fmt.Sprintf("%#v", market.magic.magicHouseOnly), fmt.Sprintf("%#v", magicHouseOnly{})
	if got != zero {
		t.Errorf("the marketplace's matcher holds house-only state: %.300s", got)
	}
	if len(m.labelGraders) == 0 || len(m.labelSources) == 0 || len(m.finishWords) == 0 {
		t.Error("the house matcher misses some of what only the house reading reads")
	}
}

func TestMagicMarketReadsNoFinishFromAHouseLabel(t *testing.T) {
	// The house reads a CGC slab's title naming no finish as the regular card
	// where a house the rule names wrote it; a seller's title saying the same
	// is left open, whatever source the row names. Written for the test.
	title := "2023 MTG Commander Masters Alharu, Solemn Ritualist #0008 CGC 10 GEM MINT"
	house := magic(t).Match(Row{Kind: "sale", Source: "fanatics", ID: "x", Game: "Magic", Title: title})
	if house.Status != Matched || house.Printing != finishNormal {
		t.Fatalf("the house reads %s %s, want the regular card matched", house.Status, house.Printing)
	}
	market := magicMarket(t)
	for _, source := range []string{"ebay", "fanatics"} {
		row := listed(title)
		row.Source = source
		got := market.Match(row)
		if got.Status != Ambiguous || got.Reason != ReasonPrinting {
			t.Errorf("%s: got %s %s %s, want ambiguous printing", source, got.Status, got.Reason, got.Printing)
		}
	}
}

func TestMagicMarketCutsOnlyTagsHoldingNothingKnown(t *testing.T) {
	// A seller's tag in brackets or between hyphens is taken out where it
	// holds nothing the reading knows; one naming a set, a rarity letter, a
	// slab or a number stays. Written for the test.
	market := magicMarket(t)
	for _, tc := range []struct{ title, want string }{
		{"Brine Shaman ~ Ice Age CGC 9 Original Owner [Shoptag]", "Brine Shaman ~ Ice Age CGC 9 Original Owner"},
		{"Brine Shaman ~ Ice Age CGC 9 Original Owner -shoptag-", "Brine Shaman ~ Ice Age CGC 9 Original Owner"},
		{"Nettling Imp BGS 7 Fresh Grade [Limited Edition Alpha]", "Nettling Imp BGS 7 Fresh Grade [Limited Edition Alpha]"},
		{"Jandor's Ring Revised [R] Stackable PSA 6", "Jandor's Ring Revised [R] Stackable PSA 6"},
		{"Jandor's Ring Revised [PSA 6] Stackable", "Jandor's Ring Revised [PSA 6] Stackable"},
		{"Jandor's Ring Revised [1994] Stackable PSA 6", "Jandor's Ring Revised [1994] Stackable PSA 6"},
	} {
		got := market.untagged(tc.title)
		if words(got) != words(tc.want) {
			t.Errorf("untagged(%q) = %q, want %q", tc.title, got, tc.want)
		}
	}
}

func TestMagicMarketReadsNoYearInsideASetName(t *testing.T) {
	// "2021" of "Core Set 2021" is the set's, not a year of the card's; a
	// year standing alone dates the title. Written for the test.
	market := magicMarket(t)
	for _, tc := range []struct {
		title string
		year  int
	}{
		{"Heroic Intervention Core Set 2021 Foil #375 PSA 9", 0},
		{"2020 Heroic Intervention Core Set 2021 Foil #375 PSA 9", 2020},
		{"Necropotence Ice Age 1995 CGC 9 Cert #2021", 1995},
		{"Shivan Dragon Beta 1993 PSA 8 #175", 1993},
	} {
		_, _, year := market.readOut(tc.title, nil)
		if year != tc.year {
			t.Errorf("%q: year %d, want %d", tc.title, year, tc.year)
		}
	}
}

func TestMagicMarketReadsAFlagAsALanguage(t *testing.T) {
	// A flag names the card's language, refused once the slab is read; an
	// English-speaking country's names none. Written for the test.
	market := magicMarket(t)
	for _, tc := range []struct {
		flag   string
		status Status
		reason string
	}{
		{"🇩🇪", Rejected, ReasonLanguage}, {"🇯🇵", Rejected, ReasonLanguage}, {"🇰🇷", Rejected, ReasonLanguage},
		{"🇮🇹", Rejected, ReasonLanguage}, {"🇫🇷", Rejected, ReasonLanguage}, {"🇪🇸", Rejected, ReasonLanguage},
		{"🇨🇳", Rejected, ReasonLanguage}, {"🇧🇷", Rejected, ReasonLanguage}, {"🇷🇺", Rejected, ReasonLanguage},
		{"🇹🇼", Rejected, ReasonLanguage}, {"🇺🇸🇩🇪", Rejected, ReasonLanguage},
		{"🇺🇸", Matched, ""}, {"🇬🇧", Matched, ""}, {"🇨🇦", Matched, ""}, {"🇦🇺", Matched, ""}, {"", Matched, ""},
	} {
		got := market.Match(listed("PSA 8 Revised Edition " + tc.flag + " Aladdin's Ring Stackable"))
		if got.Status != tc.status || got.Reason != tc.reason || got.Grader != "PSA" || got.Grade != 8 {
			t.Errorf("flag %q: got %s %s %s %g, want %s %s with the slab", tc.flag, got.Status, got.Reason,
				got.Grader, got.Grade, tc.status, tc.reason)
		}
	}
}

func TestMagicMarketReadsNoGradeFollowedByAQuestionMark(t *testing.T) {
	// A grade a seller asks about ("PSA 10?") is no slab: the card is not
	// graded. Written for the test.
	market := magicMarket(t)
	for _, tc := range []struct {
		title  string
		status Status
		reason string
	}{
		{"Ice Age Balduvian Conjurer PSA 10? Stackable", Rejected, ReasonNotGraded},
		{"Ice Age Balduvian Conjurer PSA 10 ? Stackable", Rejected, ReasonNotGraded},
		{"Ice Age Balduvian Conjurer Beckett 9.5? Stackable", Rejected, ReasonNotGraded},
		{"Ice Age Balduvian Conjurer SGC 7? Stackable", Rejected, ReasonNotGraded},
		{"Ice Age Balduvian Conjurer PSA 10 Stackable", Matched, ""},
	} {
		got := market.Match(listed(tc.title))
		if got.Status != tc.status || got.Reason != tc.reason {
			t.Errorf("%q: got %s %s, want %s %s", tc.title, got.Status, got.Reason, tc.status, tc.reason)
		}
	}
}

func TestMagicMarketPinsTwoDeliberateReadings(t *testing.T) {
	// Kept as they are on purpose. Written for the test.
	market := magicMarket(t)
	// "Mint" beside a 10 is a grade word, not the 9's label: the slab is
	// the 10.
	got := market.Match(listed("Fresh Grade Ice Age Balduvian Conjurer PSA 10 Mint"))
	if got.Status != Matched || got.Grader != "PSA" || got.Grade != 10 {
		t.Errorf("PSA 10 Mint: got %s %s %s %g", got.Status, got.Reason, got.Grader, got.Grade)
	}
	// A Mystical Archive card printed in Japanese is a Japanese card, which
	// the reading does not read, though the catalog lists it beside the
	// English ones.
	got = market.Match(listed("Japanese Mystical Archive Strixhaven Foil Despark BGS 9.5 Grail"))
	if got.Status != Rejected || got.Reason != ReasonLanguage {
		t.Errorf("a Japanese Mystical Archive card: got %s %s", got.Status, got.Reason)
	}
}

func TestMarketWordsRefuseAnEnglishFlagThatIsNoFlag(t *testing.T) {
	_, err := newMarketWords(marketFile{EnglishFlags: []string{"US"}, from: "test"}, nil, slabReader{})
	if err == nil {
		t.Error("an English flag written in letters was read")
	}
}

func TestMagicMarketProductReadsNoRecord(t *testing.T) {
	products, err := NewMarketplaceProduct(matcher.GameMagic, magicMarket(t))
	if err != nil {
		t.Fatal(err)
	}
	got := products.Match(ProductRow{ID: "1", Name: "Shivan Dragon", Set: "Limited Edition Beta", Number: "175",
		Language: "English"})
	if got.Status != Unmatched || got.Reason != ReasonNoCard || got.Method != methodProductRecord || got.Grader != "" {
		t.Errorf("got %+v, want unmatched no_card by %s with no slab", got, methodProductRecord)
	}
}

func TestMagicMarketReadsASetCodeWrittenInUpperCase(t *testing.T) {
	// A set's code in capitals is the set; beside the set's name it is
	// nothing more; a code that is a word of a card's name ("ONE") or one the
	// house already reads ("SLD") is no code here; lower case is no code.
	// Written for the test.
	market := magicMarket(t)
	call := &magicMarketCall{MagicMarket: market}
	for _, tc := range []struct{ part, want string }{
		{"Throne of Bone LEB Original Owner PSA 8", "Throne of Bone limited edition beta Original Owner PSA 8"},
		{"Throne of Bone Beta LEB Original Owner PSA 8", "Throne of Bone Beta Original Owner PSA 8"},
		{"Mana Vault 5ED", "Mana Vault fifth edition"},
		{"Ring of Ma'ruf ONE", "Ring of Ma'ruf ONE"},
		{"Sol Ring SLD", "Sol Ring SLD"},
		{"Throne of Bone leb", "Throne of Bone leb"},
	} {
		got := call.coded(tc.part)
		if words(got) != words(tc.want) {
			t.Errorf("coded(%q) = %q, want %q", tc.part, got, tc.want)
		}
	}
	// A word on not_set_codes is never a code, a set's today ("MID", "MAT",
	// "FRA") or none ("GEM", "JPN").
	for _, code := range []string{"ONE", "WAR", "ALL", "ICE", "SLD", "PSA", "BGS", "CGC", "MID", "MAT", "FRA", "GEM",
		"JPN"} {
		if _, found := market.codes[code]; found {
			t.Errorf("%s is read as a set code", code)
		}
	}
	if _, found := market.codes["MOM"]; !found {
		t.Error("MOM, which sellers write for March of the Machine, is not read")
	}
}

func TestMagicMarketRefusesDataNamingNoSet(t *testing.T) {
	m := magic(t)
	_, err := marketMagicAliases(m, []alias{{From: "alpha ed", To: "limited edition alpha"}})
	if err != nil {
		t.Errorf("an alias naming Alpha: %v", err)
	}
	_, err = marketMagicAliases(m, []alias{{From: "alpha ed", To: "limited edition gamma"}})
	if err == nil {
		t.Error("an alias naming no set was read")
	}
	_, err = magicSetCodes(m, []string{"QQQ"})
	if err != nil {
		t.Errorf("a code naming no set is a guard: %v", err)
	}
	for _, code := range []string{"qqq", "QUAD", "Q-Q"} {
		_, err = magicSetCodes(m, []string{code})
		if err == nil {
			t.Errorf("%q, no word of three capitals or digits, was read", code)
		}
	}
}

func TestMagicMarketReadsANumberPaddedWithZeros(t *testing.T) {
	// A number written as the card prints it, padded with zeros, after its
	// rarity letter or not, is the card's number when it is the only one;
	// digits joined to others are none. Written for the test.
	for _, tc := range []struct {
		parts      []string
		want, left string
	}{
		{[]string{"Golbez, Crystal Collector R 0540 Original Owner Stackable Iconic"}, "0540",
			"Golbez, Crystal Collector Original Owner Stackable Iconic"},
		{[]string{"Jenova, Ancient Calamity M0346 Foil"}, "0346", "Jenova, Ancient Calamity Foil"},
		{[]string{"A Realm Reborn ", " 0566"}, "0566", "A Realm Reborn"},
		{[]string{"Borrowing 100,000 Arrows"}, "", "Borrowing 100,000 Arrows"},
		{[]string{"Fear 0123 0124"}, "", "Fear 0123 0124"},
		{[]string{"Shivan Dragon 175"}, "", "Shivan Dragon 175"},
	} {
		parts := slices.Clone(tc.parts)
		got := padded(parts)
		if got != tc.want || words(strings.Join(parts, " ")) != words(tc.left) {
			t.Errorf("padded(%q) = %q leaving %q, want %q leaving %q", tc.parts, got, parts, tc.want, tc.left)
		}
	}
}

func TestMagicMarketNamesASetByNameAndNumberOnlyWhereOneSetHasThem(t *testing.T) {
	// Written for the test.
	market := magicMarket(t)
	for _, tc := range []struct {
		title   string
		status  Status
		product int64
		reason  string
	}{
		{"Original Owner ✨ A Realm Reborn Chocobo Track 0566 Foil SGC 10 Fresh Grade Stackable", Matched, 656835, ""},
		// The product sells no nonfoil: the title names none of the catalog's
		// printings, and the card is not matched.
		{"Original Owner ✨ A Realm Reborn Non-Foil 0566 SGC 10 Fresh Grade Stackable", Ambiguous, 0, ReasonPrinting},
		// A promo set's year is its own: a 2026 card numbered 1 is no 2013
		// judge promo, and a promo set or a box needs the year written.
		{"2026 Swords to Plowshares #0001 CGC 9", Rejected, 0, ReasonNoSetOverlap},
		{"Swords to Plowshares #0001 CGC 9", Rejected, 0, ReasonNoSetOverlap},
		{"Archmage's Charm Store Championship Foil #002 PSA 9 2022 Stackable", Matched, 279090, ""},
		{"Underworld Breach Raised Foil #2045 PSA 10 Fresh Grade", Rejected, 0, ReasonNoSetOverlap},
		// The number names a card of several sets: none is chosen.
		{"Lightning Bolt #141 PSA 9", Rejected, 0, ReasonNoSetOverlap},
	} {
		got := market.Match(listed(tc.title))
		if got.Status != tc.status || got.ProductID != tc.product || got.Reason != tc.reason {
			t.Errorf("%q: got %s %d %s, want %s %d %s", tc.title, got.Status, got.ProductID, got.Reason, tc.status,
				tc.product, tc.reason)
		}
	}
}

func TestMagicMarketCutsPrintSheetCodesOnlyBesideTheirSets(t *testing.T) {
	// Written for the test.
	market := magicMarket(t)
	for _, tc := range []struct {
		title   string
		status  Status
		product int64
	}{
		{"Beta U G Ironroot Treefolk CGC 7.5 Old School 1993 Original Owner", Matched, 8797},
		{"Alpha Will-o'-the-Wisp BGS 8 C3 Stackable", Matched, 1321},
		{"Will-o'-the-Wisp Unlimited Edition BGS 8 C3 Stackable", Ambiguous, 0},
	} {
		got := market.Match(listed(tc.title))
		if got.Status != tc.status || got.ProductID != tc.product {
			t.Errorf("%q: got %s %d %s, want %s %d", tc.title, got.Status, got.ProductID, got.Reason, tc.status,
				tc.product)
		}
	}
	m := magic(t)
	_, err := magicSheetCodes(m, []string{"QQQ"}, nil)
	if err == nil {
		t.Error("a sheet set naming no set was read")
	}
	_, err = magicSheetCodes(m, []string{"LEA"}, []string{"("})
	if err == nil {
		t.Error("a sheet code that does not read was read")
	}
}
