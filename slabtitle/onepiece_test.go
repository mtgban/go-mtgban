package slabtitle

import (
	"fmt"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/onepiece"
)

// onePiece answers the One Piece matcher every test shares (sharedMatcher),
// skipping the test where the run carries no datastore of the game.
func onePiece(t *testing.T) *OnePiece {
	t.Helper()
	return sharedMatcher(t, matcher.GameOnePiece, NewOnePiece)
}

// onePieceCase is a title and the verdict it must end with: the product and
// printing when matched, the reason otherwise.
type onePieceCase struct {
	title    string
	status   Status
	product  int64
	printing string
	reason   string
}

// checkOnePiece matches each case's title and fails each whose verdict is
// not the one given.
func checkOnePiece(t *testing.T, o *OnePiece, cases []onePieceCase) {
	t.Helper()
	for _, tt := range cases {
		got := o.Match(row(tt.title))
		if got.Status != tt.status || got.ProductID != tt.product || got.Printing != tt.printing || got.Reason != tt.reason {
			t.Errorf("%q:\n got %s %d %q %q (candidates %v)\nwant %s %d %q %q", tt.title,
				got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.status, tt.product, tt.printing, tt.reason)
		}
	}
}

func TestOnePieceMatchesAProductAndItsPrinting(t *testing.T) {
	o := onePiece(t)
	got := o.Match(row("2023 One Piece Pillars of Strength Alternate Art Nami #OP03-040 BGS 10"))
	if got.Status != Matched || got.ProductID != 498254 || got.Printing != "Foil" {
		t.Fatalf("got %s %d %q (%s), want matched 498254 Foil", got.Status, got.ProductID, got.Printing, got.Reason)
	}
	card := o.byNumber["op03040"]
	at := slices.IndexFunc(card, func(c *onePieceCard) bool { return c.product == 498254 })
	if at < 0 || got.CardID != card[at].card.FoilUUIDs[matcher.FinishFoil] {
		t.Errorf("CardID = %q, want the product's foil printing", got.CardID)
	}
	if got.Grader != "BGS" || got.Grade != 10 || got.Method != methodNumberNameSet || got.Score != 1 {
		t.Errorf("slab and method = %s %v %s %v", got.Grader, got.Grade, got.Method, got.Score)
	}
}

// The houses call the catalog's "Parallel" and its "Alternate Art" alike
// "Alternate Art", and its manga copies "Manga": the set the title names
// says which the catalog means. "Alternate Art" names no copy beside a
// manga copy that is an alternate art too: the houses write it on manga
// copies (Fanatics' "SR Alt Art" Ace #OP02-013 at $990 and $1,170 BGS 9.5).
func TestOnePieceReadsTheHousesVariantWords(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2022 One Piece Romance Dawn Alternate Art Shanks #OP01-120 PSA 10", Ambiguous, 0, "", ReasonVariant},
		{"2022 One Piece Romance Dawn Manga Alternate Art Shanks #OP01-120 PSA 10", Matched, 454666, "Foil", ""},
		// A title naming no variant is no copy in particular.
		{"2022 One Piece Romance Dawn SCR #OP01120 Shanks - BGS PRISTINE/Black Label 10", Ambiguous, 0, "", ReasonVariant},
		{"2023 One Piece Awakening of the New Era Manga Alternate Art Monkey D. Luffy #OP05119 PSA 10", Matched, 527026, "Foil", ""},
		{"2023 One Piece Awakening Of The New Era Alternate Art #OP05-119 Monkey D. Luffy - PSA GEM MT 10", Ambiguous, 0, "", ReasonVariant},
		{"2023 One Piece Awakening of the New Era Special Alternate Art Kaido #OP04-044 PSA 10", Matched, 527041, "Foil", ""},
		{"2022 One Piece Romance Dawn L PAR #OP01-060 Donquixote Doflamingo - BGS PRISTINE/Black Label 10", Matched, 454586, "Foil", ""},
		{"2024 One Piece the Best Premium Booster Manga Alternate Art Nami #OP01-016 BGS 10", Matched, 587966, "Foil", ""},
		{"2025 One Piece Royal Blood Treasure Rare Portgas D. Ace #OP08-052 PSA 10", Matched, 620135, "Foil", ""},
		{"2025 One Piece Carrying On His Will Wanted Alternate Art Sabo #OP13-120 BGS 10", Matched, 657414, "Foil", ""},
	})
}

// A title with no variant word means the set's own card. Where the set the
// title names holds the number only as a copy priced apart, nothing is
// taken.
func TestOnePieceTakesThePlainCardOnlyForAPlainTitle(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		// Romance Dawn holds Nami plain and parallel: a title naming neither
		// is either (the photographed slab was the parallel).
		{"2022 One Piece Romance Dawn #OP01-016 Nami - BGS GEM MT 9.5", Ambiguous, 0, "", ReasonVariant},
		// Starter Deck 2 holds Kid's ST02-013 as one product.
		{"2022 One Piece Starter Deck Worst Generation SR Eustass \"Captain\" Kid #ST02-013 CGC 10 GEM MINT", Matched, 288261, "Foil", ""},
		// Emperors in the New World holds OP08-106 only as an SP.
		{"2024 One Piece Emperors in the New World #OP08-106 Nami - BGS PRISTINE 10", Ambiguous, 0, "", ReasonVariant},
		// Premium Booster -The Best- holds Shanks as an alternate art, a manga
		// copy and a reprint, and the title names none of them.
		{"2024 One Piece the Best Premium Booster Shanks #OP01-120 PSA 10", Ambiguous, 0, "", ReasonVariant},
		// The promotion set holds Nami under five labels and no plain card.
		{"2023 One Piece Promo Nami #OP01-016 PSA 10", Ambiguous, 0, "", ReasonVariant},
	})
}

// A number written by its digits alone is the card's own digits: the set
// the title names supplies its letters.
func TestOnePieceReadsANumberWithoutItsSetLetters(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2023 One Piece OP03 Alternate Art #040 Nami - PSA GEM MT 10", Matched, 498254, "Foil", ""},
		{"2023 One Piece Awakening of the New Era OP05 Special Alternate Art #121 Yamato - PSA GEM MT 10", Matched, 527036, "Foil", ""},
		{"2022 One Piece Alternate Art #016 Nami - PSA GEM MT 10", Rejected, 0, "", ReasonNoSetOverlap},
	})
}

// A promo is named by the promo words and its label, or by its label alone;
// a label the catalog dates by the year it ran is one the title's year must
// agree with.
func TestOnePieceNamesAPromoByItsLabel(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2023 One Piece Promo Gift Collection Nami #OP01-016 PSA 10", Matched, 523775, "Foil", ""},
		{"2023 One Piece Gift Collection Sanji #OP01013 PSA 10", Matched, 523811, "Foil", ""},
		{"2022-23 One Piece Gift Collection Promo #OP01016 Nami - BGS PRISTINE 10 Black Label", Matched, 523775, "Foil", ""},
		{"2023 One Piece Promo Gift Collection '23 Tony Tony Chopper #ST01-006 PSA 10", Matched, 523819, "Foil", ""},
		{"2025 One Piece Promo Gift Collection Nami #OP01-016 PSA 10", Ambiguous, 0, "", ReasonVariant},
		{"2024 One Piece Promo 1st Anniversary Set Nami #OP01016 CGC 10", Matched, 557286, "Foil", ""},
		{"2022 One Piece Super Pre-Release Winner #001 Monkey D. Luffy - PSA GEM MT 10", Matched, 450301, "Foil", ""},
	})
}

// A label word a sibling carries is one the product must carry: a title
// naming "Winner" is the winner's copy, one silent on it either copy, and
// an expansion's name is no word of a promo's.
func TestOnePieceTellsAPromoFromItsWinnersCopy(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		// A title silent on "Winner" is either copy.
		{"2023 One Piece Promo Pre Release Smoker #P-025 PSA 10", Ambiguous, 0, "", ReasonVariant},
		{"2023 One Piece Promo Pre Release Winner Smoker #P-025 PSA 10", Matched, 482216, "Foil", ""},
		{"2023 One Piece Paramount War Promo Pre Release Winner Smoker #P-025 BGS 10", Ambiguous, 0, "", ReasonUnexplained},
	})
}

// A copy the catalog does not sell as a product of its own is refused, not
// filed as the nearest product.
func TestOnePieceRefusesACopyTheCatalogDoesNotSell(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2023 One Piece Promo Serialized Top Prize Shanks #OP01-120 670/1000 PSA 10", Rejected, 0, "", ReasonVariant},
		{"2025 One Piece Promo Treasure Cup November Top 8 Prize Sanji #OP10-005 BGS 10", Rejected, 0, "", ReasonVariant},
		{"2024 One Piece OP07 500 Years In The Future Rare #OP07-053 Portgas D. Ace, Signed by Toshio Furukawa - CGC MINT 9", Rejected, 0, "", ReasonVariant},
		{"2022 One Piece OP01 Alternate Art Wave 1 Holo Color Wheel Error #OP01-025 Roronoa Zoro - PSA GEM MT 10", Rejected, 0, "", ReasonVariant},
		// The catalog's Roger manga is no gold copy.
		{"2024 One Piece OP09 Gold Manga Alternate Art #OP09-118 Gol.D.Roger - PSA GEM MT 10", Rejected, 0, "", ReasonVariant},
		// A serial number the catalog sells is named by the serial alone, and
		// the rest of the title must still be the product's.
		{"2023 One Piece Championship Serialized Promo #ST01-001 Monkey D. Luffy (#502/700) - BGS PRISTINE 10", Ambiguous, 0, "", ReasonUnexplained},
		{"2023 One Piece Promo Serialized Top Prize Shanks #OP01-120 PSA 10", Rejected, 0, "", ReasonVariant},
	})
}

// A printing TCGplayer does not sell has no product to file a row under,
// and the title that names it does not fall to the sibling it names.
func TestOnePieceDoesNotFileAPrintingTCGplayerDoesNotSell(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2022 One Piece OP01 English Alternate Art Pre-Errata #OP01-003 Monkey.D.Luffy - PSA GEM MT 10", Unmatched, 0, "", ReasonNoCard},
		// Silent on the pre-errata, the parallel is either printing, and the
		// pre-errata one has no product: refused.
		{"2022 One Piece OP01 Alternate Art #OP01-003 Monkey.D.Luffy - PSA GEM MT 10", Ambiguous, 0, "", ReasonVariant},
	})
}

// Every word must be the product's, its set's or a harmless description;
// two products the title cannot tell apart are both refused.
func TestOnePieceRefusesWhatItCannotSettle(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		// "Errata" is not read: a stored title writes it for a copy the
		// catalog calls "Pre-Errata Demo Deck".
		{"2022 One Piece Romance Dawn Alternate Art Errata Kaido #OP01-061 PSA 10", Ambiguous, 0, "", ReasonUnexplained},
		{"2025 One Piece Card Game Carrying On His Will Alternate Art St. Jaygarcia Saturn #OP13083 PSA 10", Ambiguous, 0, "", ReasonSeveralCards},
		{"2026 One Piece Pillars of Strength Alternate Art Nami #OP03-040 PSA 10", Ambiguous, 0, "", ReasonYear},
		// Starter Deck 4 holds Kaido's ST04-003 as one product sold Normal
		// and Foil: a title naming no printing is either; "Foil" names one.
		{"2022 One Piece Starter Deck Animal Kingdom Pirates Kaido #ST04-003 PSA 10", Ambiguous, 0, "", ReasonPrinting},
		{"2022 One Piece Starter Deck Animal Kingdom Pirates Foil Kaido #ST04-003 PSA 10", Matched, 288274, "Foil", ""},
		{"2023 One Piece Paramount War #OP02041 Monkey D. Luffy - BGS PRISTINE 10 Black Label", Ambiguous, 0, "", ReasonVariant},
		// A finish word chooses no product: the plain leader is Normal, its
		// alternate art Foil, and "Foil" is all the title says.
		{"2024 One Piece Wings of the Captain Foil #OP06080 Gecko Moria - BGS PRISTINE 10 Black Label", Ambiguous, 0, "", ReasonVariant},
		{"2024 One Piece Wings of the Captain Foil #OP06093 Perona - BGS PRISTINE 10 Black Label", Ambiguous, 0, "", ReasonVariant},
		{"2023 One Piece Paramount War Alternate Art Luffey #OP02-041 PSA 10", Unmatched, 0, "", ReasonNoCard},
	})
}

// The catalog is the English game. A product it sells in another language
// is named only by a title that names the language; any other title that
// names one is refused for it.
func TestOnePieceRefusesAnotherLanguageUnlessTheCatalogSellsIt(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2022 One Piece Japanese OP01 Alternate Art #016 Nami - PSA GEM MT 10", Rejected, 0, "", ReasonLanguage},
		{"2024 One Piece Japan OP09 Manga Alternate Art #119 Monkey D. Luffy - PSA GEM MT 10", Rejected, 0, "", ReasonLanguage},
		{"2025 One Piece OP11 JP A Fist of Divine Speed Alternate Art #119 Sanji - PSA GEM MT 10", Rejected, 0, "", ReasonLanguage},
		{"2025 One Piece Promo Korean Official Event Top Prize Shanks #OP01-120 PSA 10", Rejected, 0, "", ReasonLanguage},
		{"2024-25 One Piece Japanese Factory-Sealed Promo Pack Vol. 6, 8 Collection (22 Packs)", Rejected, 0, "", ReasonLanguage},
		{"2025 One Piece 3rd Anniversary Set Japanese Nami #OP11-054 PSA 9", Matched, 680492, "Foil", ""},
		// The Japanese set's Nami with no language named is not filed as it.
		{"2025 One Piece Promo 3rd Anniversary Set Nami #OP11-054 PSA 9", Ambiguous, 0, "", ReasonVariant},
		// English is a description of every product.
		{"2024 One Piece OP07 English #073 Monkey D. Luffy - PSA GEM MT 10", Matched, 545867, "Foil", ""},
	})
}

// Sealed product, lots, comics and other games are no card.
func TestOnePieceRejectsWhatIsNotACard(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2022 One Piece Romance Dawn Factory-Sealed Booster Box (24 Packs) - Possible Manga Alternative Art Shanks", Rejected, 0, "", ReasonNonSetProduct},
		{"2023-24 One Piece Manga Alternate Art PSA GEM MT 10 Collection (10 Different) - Featuring Monkey D. Luffy, Nami, Roronoa Zoro Examples", Rejected, 0, "", ReasonNonSetProduct},
		{"One Piece #2 (1998 Shueisha) - Beckett 9.2 - 1st Printing", Rejected, 0, "", ReasonNonSetProduct},
		{"2005 Shonen Jump's One Piece CCG The Quest Begins Foil #CH005 Red-Haired Shanks - PSA MINT 9", Rejected, 0, "", ReasonNonSetProduct},
		{"2022 Bandai One Piece Romance Dawn Unopened Foil Pack (12 Cards) - PSA GEM MT 10 - Possible Monkey D. Luffy Cards", Rejected, 0, "", ReasonNonSetProduct},
		{"2022 One Piece Romance Dawn Alternate Art Nami #OP01-016 #OP01-017", Rejected, 0, "", ReasonNonSetProduct},
		{"2022 One Piece Romance Dawn Alternate Art Nami #OP01-016", Rejected, 0, "", ReasonNotGraded},
		// Playing cards, UNO, hanafuda, stickers, a shikishi: other products
		// of the license, which the catalog does not sell.
		{"2011 One Piece UNO Mattel Red Nico Robin #7 CGC 10 GEM MINT", Rejected, 0, "", ReasonNonSetProduct},
		{"2016 One Piece Toei Playing Cards Film Gold Deck Nico Robin #7 CGC 6 EXMT", Rejected, 0, "", ReasonNonSetProduct},
		{"2024 One Piece 3rd Log Deck Ensky Monkey D. Luffy #J CGC 10 PRISTINE", Rejected, 0, "", ReasonNonSetProduct},
		{"2024 Playing Cards One Piece Golden Deck Tony Tony Chopper #6 CGC 9 MINT", Rejected, 0, "", ReasonNonSetProduct},
		{"2012 One Piece Wanted Deck Mr. 2 Bon Kurei #4 CGC 10 GEM MINT", Rejected, 0, "", ReasonNonSetProduct},
		{"2009 One Piece Strong World Deck Toei Thousand Sunny CGC 9 MINT", Rejected, 0, "", ReasonNonSetProduct},
		{"2018 Shonen Jump Hanafuda November One Piece Sanji CGC 8.5 NM-MT+", Rejected, 0, "", ReasonNonSetProduct},
		{"2003 One Piece Bandai Gummy Cards Pt.5 Lenticular Smoker #105 CGC 5.5 EX+", Rejected, 0, "", ReasonNonSetProduct},
		{"2024 One Piece Bandai Wafer Cards Itajaga Log.3 Nami #OP3-16 CGC 10 GEM MINT", Rejected, 0, "", ReasonNonSetProduct},
		{"2024 One Piece 25th Anniversary Panini Franky #30 CGC 8 NM-MT", Rejected, 0, "", ReasonNonSetProduct},
		{"2026 One Piece Holo Stickers S2 Surreal Entertainment Chopper CGC 9.5 MINT+", Rejected, 0, "", ReasonNonSetProduct},
		{"2025 One Piece Baskin Robbins Sunset Surfing Sanji CGC 10 GEM MINT", Rejected, 0, "", ReasonNonSetProduct},
		{"2011 One Piece Hyakunin Isshu Showa Note Jewelry Bonney CGC 8.5 NM-MT+", Rejected, 0, "", ReasonNonSetProduct},
		{"2000 Weekly Jump Illustration Collection Jump Festa '01 One Piece #5 CGC 9 MINT", Rejected, 0, "", ReasonNonSetProduct},
		{"Rofta Sketched, Signed One Piece Nami Shikishi - 9.5 x 10.75 - Marker on Washi Paper Art Board - PSA/DNA LOA",
			Rejected, 0, "", ReasonNonSetProduct},
	})
}

// No card or set of the catalog is named by a reject phrase, so a phrase
// refuses no title of a card the catalog sells by its name.
func TestOnePieceNoCatalogNameHoldsARejectPhrase(t *testing.T) {
	o := onePiece(t)
	for _, code := range o.backend.GetAllSets() {
		set, err := o.backend.GetSet(code)
		if err != nil {
			t.Fatal(err)
		}
		if o.rejected(words(set.Name)) {
			t.Errorf("set %s %q holds a reject phrase", code, set.Name)
		}
		for i := range set.Cards {
			if o.rejected(words(set.Cards[i].Name)) {
				t.Errorf("card %s %q of %s holds a reject phrase", set.Cards[i].Number, set.Cards[i].Name, code)
			}
		}
	}
}

// A "#" number after "Deck" is the card's place in a deck the house lists
// ("Learn Together Luffy Deck #11"), not a second card: the title is read
// (TestOnePieceADeckSetsCardIsNamedBySetAndNumber); a second card number
// elsewhere is still a second card.
func TestOnePieceADecksPlaceIsNoSecondCard(t *testing.T) {
	o := onePiece(t)
	for _, title := range []string{
		"2025 One Piece Learn Together Luffy Deck #11 Nico Robin #ST21-010 CGC 10 GEM MINT",
		"2025 One Piece Learn Together Deck Luffy Deck #17 Nami #OP10-013 CGC 9 MINT",
	} {
		got := o.Match(row(title))
		if got.Reason == ReasonNonSetProduct {
			t.Errorf("%q: refused as several cards", title)
		}
	}
	got := o.Match(row("2025 One Piece Learn Together Nico Robin #11 Nami #OP10-013 CGC 9 MINT"))
	if got.Reason != ReasonNonSetProduct {
		t.Errorf("two card numbers: got %s %s, want rejected non_set_product", got.Status, got.Reason)
	}
}

// A card name that holds a grader's ("Portgas.D.Ace") is no grader: the
// house's grader is the slab's.
func TestOnePieceReadsNoGraderOutOfACardName(t *testing.T) {
	got := onePiece(t).Match(Row{Kind: "sale", Source: "alt", ID: "x", Grader: "PSA", Grade: 10,
		Title: "2025 One Piece Royal Blood Treasure Rare Portgas D. Ace #OP08-052"})
	if got.Status != Matched || got.ProductID != 620135 || got.Grader != "PSA" {
		t.Errorf("got %s %d %s (%s), want matched 620135 graded PSA", got.Status, got.ProductID, got.Grader, got.Reason)
	}
}

// The house's stated number supplies one the title lacks and must agree
// with one it carries.
func TestOnePieceReadsTheStatedNumber(t *testing.T) {
	o := onePiece(t)
	supplied := o.Match(Row{Grader: "PSA", Grade: 10, Number: "OP03-040",
		Title: "2023 One Piece Pillars of Strength Alternate Art Nami"})
	if supplied.Status != Matched || supplied.ProductID != 498254 {
		t.Errorf("stated number: got %s %d (%s), want matched 498254", supplied.Status, supplied.ProductID, supplied.Reason)
	}
	bare := o.Match(Row{Grader: "PSA", Grade: 10, Number: "040",
		Title: "2023 One Piece Pillars of Strength Alternate Art Nami #OP03-040"})
	if bare.Status != Matched || bare.ProductID != 498254 {
		t.Errorf("stated digits: got %s %d (%s), want matched 498254", bare.Status, bare.ProductID, bare.Reason)
	}
	other := o.Match(Row{Grader: "PSA", Grade: 10, Number: "OP03-041",
		Title: "2023 One Piece Pillars of Strength Alternate Art Nami #OP03-040"})
	if other.Status != Ambiguous || other.Reason != ReasonNumberMismatch {
		t.Errorf("disagreeing numbers: got %s %s, want ambiguous number_mismatch", other.Status, other.Reason)
	}
	dated := o.Match(Row{Grader: "PSA", Grade: 10, Year: 2026,
		Title: "2023 One Piece Pillars of Strength Alternate Art Nami #OP03-040"})
	if dated.Status != Ambiguous || dated.Reason != ReasonYear {
		t.Errorf("stated year: got %s %s, want ambiguous year", dated.Status, dated.Reason)
	}
}

func TestOnePieceYearsOfASpan(t *testing.T) {
	for _, tt := range []struct {
		stated int
		title  string
		want   yearSpan
	}{
		{0, "2022-23 One Piece Gift Collection", yearSpan{2022, 2023}},
		{0, "2022-2024 One Piece", yearSpan{2022, 2024}},
		{0, "2025 One Piece", yearSpan{2025, 2025}},
		{0, "One Piece #1", yearSpan{}},
		{2026, "2025 One Piece", yearSpan{2026, 2026}},
	} {
		got := yearsOf(tt.stated, tt.title)
		if got != tt.want {
			t.Errorf("yearsOf(%d, %q) = %v, want %v", tt.stated, tt.title, got, tt.want)
		}
	}
}

func TestOnePieceGolden(t *testing.T) {
	runGolden(t, matcher.GameOnePiece, onePiece(t).Match)
}

// slugRun takes out the first run of whole words that spells the slug, and
// no run that reaches across a gap or holds a word not spelled as a slug.
func TestSlugRunTakesTheFirstWholeRun(t *testing.T) {
	for _, test := range []struct {
		text, slug, want string
		found            bool
	}{
		{"parallel gift collection gift collection", "giftcollection", "parallel | gift collection", true},
		{"gift | collection 2023", "giftcollection", "gift | collection 2023", false},
		{"Gift collection", "giftcollection", "Gift collection", false},
		{"gift collection", "", "gift collection", false},
	} {
		got, found := slugRun(test.text, test.slug)
		if got != test.want || found != test.found {
			t.Errorf("slugRun(%q, %q) = %q, %v, want %q, %v", test.text, test.slug, got, found, test.want, test.found)
		}
	}
}

// dateTagOf answers the tag matcher/onepiece makes of a promotion's date,
// and its year.
func TestDateTagOfIsTheBackendsTag(t *testing.T) {
	for date, want := range map[string]string{"2023-01-01": "2023 2023", "2026-03-01": "march2026 2026", "2026": " 0"} {
		tag, year := dateTagOf(date)
		got := fmt.Sprintf("%s %d", tag, year)
		if got != want {
			t.Errorf("dateTagOf(%q) = %q, want %q", date, got, want)
		}
	}
}

// A serial-numbered product is never matched, named by a word or by its
// serial: it is left ambiguous for its variant.
func TestOnePieceDoesNotMatchASerialNumberedCopy(t *testing.T) {
	o := onePiece(t)
	for _, title := range []string{
		"2024 One Piece Promo Serialized Portgas D Ace #OP07-119 PSA 10",
		"2024 One Piece Promo Portgas D Ace #OP07-119 /1000 PSA 10",
	} {
		got := o.Match(row(title))
		if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, []int64{630009}) {
			t.Errorf("%q: got %s %s %v, want ambiguous variant [630009]", title, got.Status, got.Reason, got.Candidates)
		}
	}
}

// A stated number that disagrees with the title's is answered through
// disagreement: where both numbers name no card, the row has none.
func TestOnePieceAnswersANumberMismatchThroughDisagreement(t *testing.T) {
	stated := row("2022 One Piece Romance Dawn Alt Art Leader Roronoa Zoro #OP01-016 PSA 10")
	stated.Number = "OP01-002"
	got := onePiece(t).Match(stated)
	if got.Status != Unmatched || got.Reason != ReasonNoCard {
		t.Errorf("got %s %s %v, want unmatched no_card", got.Status, got.Reason, got.Candidates)
	}
}

// A "#" number after the words of a not_card_numbers_after entry ("Luffy Deck
// #16", "Legacy #1458", "Pop #3") is no card's in the title's own number
// either, as in listsCards: a title holding no other number names its card by
// the house's stated number, or names none. A starter deck's "#" number is
// its card's.
func TestOnePieceAPlaceIsNoTitleNumber(t *testing.T) {
	o := onePiece(t)
	for body, want := range map[string]string{
		"Learn Together Luffy Deck #16 Roronoa Zoro":                     "",
		"Learn Together Luffy Deck #11 Nico Robin #ST21-010":             "ST21-010",
		"Nico Robin #ST21-010 Luffy Deck #11":                            "ST21-010",
		"Set Sail Deck Set Ace Deck #3 Portgas D. Ace":                   "",
		"Weekly Shonen Jump Legacy #1458":                                "",
		"Nami Pop #3":                                                    "",
		"Nami #OP01-016":                                                 "OP01-016",
		"Super Pre-Release Starter Deck #ST03-009 Donquixote Doflamingo": "ST03-009",
		"ST01 Super Pre-Release Starter Deck #001 Monkey D. Luffy":       "001",
	} {
		got := o.titledNumber(body)
		if got != want {
			t.Errorf("titledNumber(%q) = %q, want %q", body, got, want)
		}
	}
	// The place in a Learn Together deck is no card number: without the
	// house's number, the title names no card.
	for _, title := range []string{
		"2025 One Piece Learn Together Luffy Deck #16 Roronoa Zoro CGC 10 GEM MINT",
		"2025 One Piece Learn Together Luffy Deck #13 Nami CGC 10 GEM MINT",
		"2025 One Piece Learn Together Luffy Deck #8 Tony Tony Chopper CGC 10 GEM MINT",
		"2025 One Piece Learn Together Zoro Deck #20 Roronoa Zoro CGC 10 GEM MINT",
		"2025 One Piece Learn Together Zoro Deck #36 Roronoa Zoro CGC 10 GEM MINT",
		"2025 One Piece Learn Together Nami Deck #51 Sanji CGC 10 GEM MINT",
	} {
		got := o.Match(row(title))
		if got.Status == Matched {
			t.Errorf("%q: matched %d, though the title names no card number", title, got.ProductID)
		}
	}
}
