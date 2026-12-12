package slabtitle

import (
	"flag"
	"fmt"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// onePieceMarket answers the marketplace reading around the shared One Piece
// matcher, skipping the test where the run carries no One Piece datastore.
func onePieceMarket(t *testing.T) *OnePieceMarket {
	t.Helper()
	market, err := NewOnePieceMarket(onePiece(t))
	if err != nil {
		t.Fatalf("build the One Piece marketplace reading: %v", err)
	}
	return market
}

// listedOnePiece is a marketplace listing of a One Piece card with the title
// given and nothing stated beside it.
func listedOnePiece(title string) Row {
	return Row{Kind: "listing", Source: "ebay", ID: "x", Game: string(matcher.GameOnePiece), Title: title}
}

func TestOnePieceMarketGolden(t *testing.T) {
	runMarketGolden(t, matcher.GameOnePiece, onePieceMarket(t).Match)
}

func TestOnePieceHasAMarketplaceReading(t *testing.T) {
	version := MarketplaceVersion(matcher.GameOnePiece)
	if version != OnePieceMarketVersion {
		t.Errorf("MarketplaceVersion(onepiece) = %q, want %q", version, OnePieceMarketVersion)
	}
	if flag.Lookup("update-ebay-onepiece") == nil {
		t.Error("no -update-ebay-onepiece flag: the reading was registered after the flags were made")
	}
	if MarketplaceProductDecides(OnePieceMarketVersion) {
		t.Error("a One Piece product verdict supplies a listing's match: one eBay product names two copies")
	}
	got := NewOnePieceMarketProduct(onePieceMarket(t)).Match(ProductRow{ID: "1", Number: "OP01-120", Name: "Shanks"})
	if got.Status != Unmatched || got.Reason != ReasonNoCard || got.Method != methodProductRecord {
		t.Errorf("a product record: %s %s %s, want unmatched no_card by %s", got.Status, got.Reason, got.Method,
			methodProductRecord)
	}
}

func TestOnePieceMarketHoldsNothingOnlyTheHouseReads(t *testing.T) {
	// The marketplace reads through a copy of the matcher whose
	// onePieceHouseOnly is the zero value: every field of it, one added later
	// included, as the printed form of each field is compared.
	o := onePiece(t)
	market := onePieceMarket(t)
	got, zero := fmt.Sprintf("%#v", market.onePiece.onePieceHouseOnly), fmt.Sprintf("%#v", onePieceHouseOnly{})
	if got != zero {
		t.Errorf("the marketplace's matcher holds house-only state: %.300s", got)
	}
	if len(o.houseRejects) == 0 {
		t.Error("the house matcher misses some of what only the house reading reads")
	}
}

func TestOnePieceMarketReadsTheCardGameSellersCallCCG(t *testing.T) {
	// The houses' "CCG" is a Carddass game's, refused; a seller writes it of
	// the One Piece Card Game too, and the marketplace reads the card. Written
	// for the test.
	title := "1x #OP11-022 · english · iconic · ccg · shirahoshi · grail · alt art · invest · leader · stackable · a fist of divine speed · iconic · tag 9"
	house := onePiece(t).Match(Row{Kind: "sale", Source: "fanatics", ID: "x", Game: "One-Piece", Title: title})
	if house.Status != Rejected || house.Reason != ReasonNonSetProduct {
		t.Fatalf("the house reads %q %s %s, want it refused as a non-set product", title, house.Status, house.Reason)
	}
	got := onePieceMarket(t).Match(listedOnePiece(title))
	if got.Status != Matched || got.ProductID != 632383 {
		t.Errorf("%q: %s %d %s, want matched 632383", title, got.Status, got.ProductID, got.Reason)
	}
}

func TestOnePieceMarketRefusesWhatIsNoEnglishSlabbedCard(t *testing.T) {
	// A language word, another script, a flag other than an English-speaking
	// country's, a product sold in Japan only, a grade asked about, a raw
	// card, several cards, another game, a proxy and a DON!! card are each
	// refused, the slab kept where one is read. Written for the test.
	market := onePieceMarket(t)
	for _, tc := range []struct{ title, reason string }{
		{"1x #OP02-012 · stackable · blenheim · paramount war · japanese · sgc 9", ReasonLanguage},
		{"1x #OP02-012 · grail · blenheim · paramount war · JPN · psa 8", ReasonLanguage},
		{"1x #OP02-012 · iconic · blenheim · paramount war · CN simplified · cgc 9", ReasonLanguage},
		{"1x #OP02-012 · slab guard · ブレンハイム · paramount war · bgs 8.5", ReasonLanguage},
		{"1x #OP02-012 · low pop · blenheim · paramount war · Asia · psa 7", ReasonLanguage},
		{"1x #OP02-012 · stackable · 🇯🇵 blenheim · paramount war · tag 8", ReasonLanguage},
		{"1x #OP02-012 · original owner · blenheim · v jump promo · psa 9", ReasonLanguage},
		{"1x #OP02-012 · invest · blenheim · paramount war · ¥ · psa 9", ReasonLanguage},
		{"1x #OP02-012 · iconic · blenheim · paramount war · psa 10?", ReasonNotGraded},
		{"1x #OP02-012 · invest · blenheim · paramount war · raw near mint", ReasonNotGraded},
		{"1x #OP02-012 · stackable · sequential blenheim · paramount war · bgs 9", ReasonSeveralCards},
		{"1x #OP02-012 · slab guard · weiss schwarz blenheim · cgc 9", ReasonNonSetProduct},
		{"1x #OP02-012 · grail · custom proxy blenheim · paramount war · cgc 10", ReasonNonSetProduct},
		{"1x #OP02-012 · stackable · gold DON!! blenheim · paramount war · cgc 9", ReasonNonSetProduct},
		{"1x #OP02-012 · none higher · blenheim · paramount war · psa 9 · bgs 8.5", ReasonGradeMismatch},
	} {
		got := market.Match(listedOnePiece(tc.title))
		if got.Status != Rejected || got.Reason != tc.reason {
			t.Errorf("%q: %s %s, want rejected %s", tc.title, got.Status, got.Reason, tc.reason)
		}
	}
}

func TestOnePieceMarketReadsNoRawMarkInsideAName(t *testing.T) {
	// "Future" before a grader is a raw card's mark ("future PSA 10"), but
	// not where it ends the set's name. Written for the test.
	title := "1x #OP07-001 · english · none higher · monkey.d.dragon · grail · parallel · iconic · leader · invest · 500 years in the future · stackable · cgc 9"
	got := onePieceMarket(t).Match(listedOnePiece(title))
	if got.Status != Matched || got.ProductID != 545779 {
		t.Errorf("%q: %s %d %s, want matched 545779", title, got.Status, got.ProductID, got.Reason)
	}
}

func TestOnePieceMarketReadsTitlesInSellersShapes(t *testing.T) {
	// Titles in the shapes sellers and graders' labels use: a label line, a
	// grade glued to its grader, " - " and parentheses, lower case, fullwidth
	// marks. Written for the test; no card, grade and wording is a listing's.
	market := onePieceMarket(t)
	for _, tc := range []struct {
		title   string
		product int64
	}{
		{"2024 ONE PIECE TWO LEGENDS #092 PAGE ONE PSA 6 - free shipping, original owner", 558129},
		{"Sengoku #103 - Paramount War (Rare) - English - PSA10", 486482},
		{"blueno #047 anime 25th collection extra booster english bgs 8.5", 629147},
		{"Loguetown #030 Memorial Collection （English） （PSA 9）", 544561},
	} {
		got := market.Match(listedOnePiece(tc.title))
		if got.Status != Matched || got.ProductID != tc.product {
			t.Errorf("%q: %s %d %s, want matched %d", tc.title, got.Status, got.ProductID, got.Reason, tc.product)
		}
	}
	for _, title := range []string{
		"Baby 5 #036 Heroines Edition ＪＰＮ CGC 9",
		"Pasia #003 Heroines Edition Vol. 2 ｊａｐａｎｅｓｅ TAG 9",
		"Kaido #P-005 Promo Card Gym PSA 9",
		"Kaido #P-005 Standard Battle Promo PSA 9",
		"Kaido #P-005 Saikyou Jump PSA 9",
		"Kaido #P-005 Meet the One Piece Promo PSA 9",
		"Kaido #P-005 Great Pirates Promo PSA 9",
	} {
		got := market.Match(listedOnePiece(title))
		if got.Status != Rejected || got.Reason != ReasonLanguage {
			t.Errorf("%q: %s %s, want rejected language", title, got.Status, got.Reason)
		}
	}
}

func TestOnePieceMarketReadsNoEnglishMarkInACardsName(t *testing.T) {
	// "Swallow Bond en Avant" is a card's name: its "en" is no English mark,
	// while an "EN" beside it is. Written for the test.
	market := onePieceMarket(t)
	if market.saysEnglish("Swallow Bond en Avant PSA 9") {
		t.Error("a card's name read as an English mark")
	}
	if !market.saysEnglish("Swallow Bond en Avant EN PSA 9") {
		t.Error("an English mark beside a card's name not read")
	}
}

func TestOnePieceMarketNamesALabelSoldInTwoLanguagesOnlyInEnglish(t *testing.T) {
	// The catalog sells the 2nd Anniversary Set in English and in Japanese: a
	// title naming the set names the English copy only with an English mark.
	// Written for the test.
	market := onePieceMarket(t)
	named := market.Match(listedOnePiece("1x #OP09-081 · grail · leader · iconic · marshall d. teach · invest · english version · stackable · 2nd anniversary set · grail · tag 8.5"))
	if named.Status != Matched || named.ProductID != 635472 {
		t.Errorf("with English: %s %d %s, want matched 635472", named.Status, named.ProductID, named.Reason)
	}
	silent := market.Match(listedOnePiece("1x #OP09-081 · slab guard · leader · iconic · marshall.d.teach · invest · 2nd anniversary set · grail · tag 8.5"))
	if silent.Status != Ambiguous || silent.Reason != ReasonVariant || !slices.Equal(silent.Candidates, []int64{635472}) {
		t.Errorf("silent: %s %s %v, want ambiguous variant [635472]", silent.Status, silent.Reason, silent.Candidates)
	}
}

func TestOnePieceMarketLeavesASetCardBesideAGiftCollectionCopy(t *testing.T) {
	// A Gift Collection sells a set's card at its number and name: a title
	// naming the set alone does not rule it out, one naming the collection
	// names it. Written for the test.
	market := onePieceMarket(t)
	set := market.Match(listedOnePiece("1x #ST09-012 · grail · yamato · invest · starter deck yamato · iconic · cgc 9.5"))
	if set.Status != Ambiguous || set.Reason != ReasonVariant || !slices.Equal(set.Candidates, []int64{504461, 523763}) {
		t.Errorf("the set named: %s %s %v, want ambiguous variant [504461 523763]", set.Status, set.Reason,
			set.Candidates)
	}
	gift := market.Match(listedOnePiece("1x #ST09-012 · english · invest · yamato · grail · gift collection 2023 · iconic · cgc 9.5"))
	if gift.Status != Matched || gift.ProductID != 523763 {
		t.Errorf("the collection named: %s %d %s, want matched 523763", gift.Status, gift.ProductID, gift.Reason)
	}
}

func TestOnePieceMarketReadsACardCodeWithoutAHash(t *testing.T) {
	// Sellers write the card's code bare, spaced or hyphenated; the code read
	// is the card's only where the name agrees, and two codes that disagree,
	// or a code in a set's combined code, name none. Written for the test.
	market := onePieceMarket(t)
	for _, title := range []string{
		"1x OP03-040 · english · iconic · nami · stackable · alt art · grail · pillars of strength · invest · sgc 9.5",
		"1x op03 040 · english · grail · nami · invest · alt art · iconic · pillars of strength · stackable · sgc 9.5",
		"1x OP-03 040 · english · stackable · nami · grail · pillars of strength · iconic · alt art · invest · sgc 9.5",
		"1x OP03040 · english · invest · pillars of strength · grail · alt art · stackable · nami · iconic · sgc 9.5",
		"1x #040 · english · OP03-040 · grail · nami · iconic · alt art · invest · pillars of strength · stackable · sgc 9.5",
	} {
		got := market.Match(listedOnePiece(title))
		if got.Status != Matched || got.ProductID != 498254 {
			t.Errorf("%q: %s %d %s, want matched 498254", title, got.Status, got.ProductID, got.Reason)
		}
	}
	// The same in the shapes sellers write: spaced, in parentheses, lower case.
	for _, tc := range []struct {
		title   string
		product int64
	}{
		{"Page One OP08 092 Two Legends rare, english, CGC 7.5", 558129},
		{"Sengoku (OP02-103) Paramount War, rare, ENG, SGC 8", 486482},
		{"op08-092 page one two legends en psa 7", 558129},
	} {
		got := market.Match(listedOnePiece(tc.title))
		if got.Status != Matched || got.ProductID != tc.product {
			t.Errorf("%q: %s %d %s, want matched %d", tc.title, got.Status, got.ProductID, got.Reason, tc.product)
		}
	}
	// A code inside a set's name is no card's: "OP07-500 Years in the Future".
	title := "1x OP07-500 years in the future · grail · monkey.d.dragon · parallel · iconic · leader · #001 · english · cgc 9"
	got := market.Match(listedOnePiece(title))
	if got.Status != Matched || got.ProductID != 545779 {
		t.Errorf("%q: %s %d %s, want matched 545779", title, got.Status, got.ProductID, got.Reason)
	}
	for _, title := range []string{
		"1x OP03-040 · iconic · zoro · grail · alt art · invest · pillars of strength · stackable · sgc 9.5",
		"1x OP03-040 · OP03-041 · grail · nami · iconic · alt art · invest · pillars of strength · sgc 9.5",
		"1x #041 · OP03-040 · invest · nami · grail · alt art · iconic · pillars of strength · sgc 9.5",
		"1x OP14-EB04-040 · stackable · nami · grail · alt art · invest · sgc 9.5",
	} {
		got := market.Match(listedOnePiece(title))
		if got.Status == Matched {
			t.Errorf("%q: matched %d, want no match", title, got.ProductID)
		}
	}
}

func TestOnePieceMarketReadsTheSetACodeAloneNames(t *testing.T) {
	// Where every product at a number and name stands in one set, the code
	// names that set: the copy words then decide inside it. A copy of the
	// number in another set, a promotion's included, leaves the set unsaid.
	// Written for the test.
	market := onePieceMarket(t)
	title := "1x OP13-054 · english · grail · yamato · stackable · alt art · invest · cgc 9"
	got := market.Match(listedOnePiece(title))
	if got.Status != Matched || got.ProductID != 657315 {
		t.Errorf("%q: %s %d %s, want matched 657315", title, got.Status, got.ProductID, got.Reason)
	}
	for _, tc := range []struct {
		title   string
		product int64
	}{
		{"Kaido OP17-042 (R) English PSA10", 712613},
		{"Page One - OP08-092 - English - CGC 8.5", 558129},
	} {
		got := market.Match(listedOnePiece(tc.title))
		if got.Status != Matched || got.ProductID != tc.product {
			t.Errorf("%q: %s %d %s, want matched %d", tc.title, got.Status, got.ProductID, got.Reason, tc.product)
		}
	}
	title = "1x OP13-054 · grail · yamato · invest · cgc 9"
	got = market.Match(listedOnePiece(title))
	if got.Status != Ambiguous || got.Reason != ReasonVariant {
		t.Errorf("%q: %s %s, want ambiguous variant", title, got.Status, got.Reason)
	}
	for _, title := range []string{
		"1x OP01-078 · stackable · boa hancock · alt art · iconic · psa 9",
		"1x OP14-060 · stackable · donquixote doflamingo · alt art · iconic · psa 9",
	} {
		got := market.Match(listedOnePiece(title))
		if got.Status == Matched {
			t.Errorf("%q: matched %d, want no match", title, got.ProductID)
		}
	}
}

func TestOnePieceMarketReadsSellersWordsForTheCopyAndTheSale(t *testing.T) {
	// "AA" is the sellers' "Alt Art"; "Holo", "Namco" and "Pre-Owned" are
	// sales words, naming no copy. Written for the test.
	market := onePieceMarket(t)
	for _, title := range []string{
		"pre-owned · english · OP13-054 · grail · yamato · AA · stackable · psa 10",
		"namco · english · OP13-054 · yamato · invest · alt art · holo · iconic · cgc 9.5",
	} {
		got := market.Match(listedOnePiece(title))
		if got.Status != Matched || got.ProductID != 657315 {
			t.Errorf("%q: %s %d %s, want matched 657315", title, got.Status, got.ProductID, got.Reason)
		}
	}
	got := market.Match(listedOnePiece("Kyros OP04-082 AA - English - SGC 9.5"))
	if got.Status != Matched || got.ProductID != 514437 {
		t.Errorf("AA: %s %d %s, want matched 514437", got.Status, got.ProductID, got.Reason)
	}
	got = market.Match(listedOnePiece("kyros op04 082 holo rare tag 8"))
	if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, []int64{514436, 514437}) {
		t.Errorf("holo: %s %s %v, want ambiguous variant [514436 514437]", got.Status, got.Reason, got.Candidates)
	}
	title := "holo · OP13-054 · grail · yamato · stackable · psa 10"
	got = market.Match(listedOnePiece(title))
	if got.Status != Ambiguous || got.Reason != ReasonVariant {
		t.Errorf("%q: %s %s, want ambiguous variant", title, got.Status, got.Reason)
	}
}

func TestOnePieceMarketReadsASilentTitleAsEnglishOnlyOnALabelLine(t *testing.T) {
	// A title is read as English where it carries an English mark or copies a
	// grader's label line, which prints a Japanese card's language; any other
	// match is left open on its language. Written for the test.
	market := onePieceMarket(t)
	for _, tc := range []struct {
		title   string
		product int64
	}{
		{"Page One OP08-092 Two Legends, english, sgc 7", 558129},
		{"Kaido - OP17-042 Rare - EN - bgs 7 - original owner", 712613},
		{"2024 ONE PIECE TWO LEGENDS #092 PAGE ONE PSA 6 - free shipping, original owner", 558129},
		{"PSA 7 2024 ONE PIECE TWO LEGENDS #092 PAGE ONE (SLAB GUARD)", 558129},
	} {
		got := market.Match(listedOnePiece(tc.title))
		if got.Status != Matched || got.ProductID != tc.product {
			t.Errorf("%q: %s %d %s, want matched %d", tc.title, got.Status, got.ProductID, got.Reason, tc.product)
		}
	}
	for _, tc := range []struct {
		title   string
		product int64
	}{
		{"Kaido OP17 042 R PSA10 one piece card, stackable, low pop", 712613},
		{"2024 One Piece Two Legends #092 Page One PSA 6 - free shipping, original owner", 558129},
		{"Swallow Bond en Avant (rare) OP15-096 tag 7 fast shipping", 685450},
	} {
		got := market.Match(listedOnePiece(tc.title))
		if got.Status != Ambiguous || got.Reason != ReasonLanguage || !slices.Equal(got.Candidates, []int64{tc.product}) ||
			got.Grader == "" {
			t.Errorf("%q: %s %s %v %s, want ambiguous language [%d] with its slab", tc.title, got.Status, got.Reason,
				got.Candidates, got.Grader, tc.product)
		}
	}
}

func TestOnePieceMarketLeavesASetCardBesideAReleaseEventCopy(t *testing.T) {
	// A release event's copy of a set's card is stamped, and its label line
	// says so: a label line naming no event names the set's card, any other
	// title naming no event leaves both open. Written for the test.
	market := onePieceMarket(t)
	title := "2026 ONE PIECE OP14 #068 TREBOL UC BGS 8 - slab guard, original owner"
	got := market.Match(listedOnePiece(title))
	if got.Status != Matched || got.ProductID != 671404 {
		t.Errorf("%q: %s %d %s, want matched 671404", title, got.Status, got.ProductID, got.Reason)
	}
	title = "trebol (op14-068) azure sea's seven uncommon english tag 8.5"
	got = market.Match(listedOnePiece(title))
	if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, []int64{671404, 671868}) {
		t.Errorf("%q: %s %s %v, want ambiguous variant [671404 671868]", title, got.Status, got.Reason, got.Candidates)
	}
	title = "trebol (op14-068) azure sea's seven release event uncommon english tag 8.5"
	got = market.Match(listedOnePiece(title))
	if got.Status != Matched || got.ProductID != 671868 {
		t.Errorf("%q: %s %d %s, want matched 671868", title, got.Status, got.ProductID, got.Reason)
	}
}
