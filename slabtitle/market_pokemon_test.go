package slabtitle

import (
	"flag"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// pokemonMarket answers the marketplace reading around the shared Pokemon
// matcher, skipping the test where the run carries no Pokemon datastore.
func pokemonMarket(t *testing.T) *PokemonMarket {
	t.Helper()
	market, err := NewPokemonMarket(pokemon(t))
	if err != nil {
		t.Fatalf("build the Pokemon marketplace reading: %v", err)
	}
	return market
}

func TestPokemonMarketGolden(t *testing.T) {
	runMarketGolden(t, matcher.GamePokemon, pokemonMarket(t).Match)
}

func TestPokemonHasAMarketplaceReading(t *testing.T) {
	if got := MarketplaceVersion(matcher.GamePokemon); got != PokemonMarketVersion {
		t.Errorf("MarketplaceVersion(pokemon) = %q, want %q", got, PokemonMarketVersion)
	}
	if flag.Lookup("update-ebay-pokemon") == nil {
		t.Error("no -update-ebay-pokemon flag: the reading was registered after the flags were made")
	}
	for game, known := range marketMatchers {
		if known.product == nil {
			t.Errorf("%s has no product reading registered", game)
		}
	}
}

func TestAnUnmatchedListingKeepsItsSlab(t *testing.T) {
	market := pokemonMarket(t)
	for _, tc := range []struct {
		title  string
		status Status
		reason string
	}{
		{"Pikachu 4/102 Base Set Holo PSA 10 GEM MINT Vintage", Unmatched, ReasonNoCard},
		{"Japanese Charizard 006/087 CP6 1st Edition PSA 10 GEM MINT", Rejected, ReasonLanguage},
		{"Charizard 4/102 Base Set Holo Altered PSA 10 Gem Mint", Rejected, ReasonVariant},
	} {
		got := market.Match(Row{Kind: "listing", Source: "ebay", ID: "x", Game: string(matcher.GamePokemon),
			Title: tc.title})
		if got.Status != tc.status || got.Reason != tc.reason {
			t.Errorf("%q: %s %q, want %s %q", tc.title, got.Status, got.Reason, tc.status, tc.reason)
		}
		if got.Grader != "PSA" || got.Grade != 10 || got.GradeLabel != mtgban.GradeLabelGemMint {
			t.Errorf("%q: slab %q, want PSA 10 gemMint", tc.title, slabOf(got))
		}
	}
}

// TestSalesWordsKeepCardWords reads sales words out of titles with the
// catalog's names and the reading's phrases known: a sales word inside one,
// or a grade word beside the grade, stays.
func TestSalesWordsKeepCardWords(t *testing.T) {
	market := pokemonMarket(t)
	for _, tc := range []struct{ title, want string }{
		// A card's name holding a sales word.
		{"Rare Candy 100/111 Neo Genesis PSA 10 GEM MINT Iconic", "Rare Candy 100/111 Neo Genesis PSA 10 GEM MINT"},
		{"Rare Fossil 23/62 Fossil Rare PSA 9", "Rare Fossil 23/62 Fossil PSA 9"},
		// A set's name holding one.
		{"Mewtwo WoTC Promo 3 PSA 9 WOTC", "Mewtwo WoTC Promo 3 PSA 9"},
		// A rarity the reading knows, holding one.
		{"Gengar 94/165 151 Special Illustration Rare Ultra Rare PSA 10",
			"Gengar 94/165 151 Special Illustration Rare PSA 10"},
		// The grade words beside the grade are the slab's; elsewhere they sell.
		{"Gem Mint Charizard 4/102 PSA 10 GEM MINT", "Charizard 4/102 PSA 10 GEM MINT"},
		{"Blastoise 2/102 PSA 9 MINT Pop 3 Mint", "Blastoise 2/102 PSA 9 MINT"},
		{"Venusaur 15/102 PSA 7 NM Pack Fresh NM", "Venusaur 15/102 PSA 7 NM Pack Fresh"},
	} {
		if got := market.words.cut(tc.title); got != tc.want {
			t.Errorf("cut(%q) = %q, want %q", tc.title, got, tc.want)
		}
	}
}

// TestSalesWordsAreWholeWords reads sales words out with data/market.json and
// a known name of our own: only whole words go, and a known name holding a
// sales word ("Mint Berry", a name made up for the test) stays.
func TestSalesWordsAreWholeWords(t *testing.T) {
	grades, err := readGradeWords()
	if err != nil {
		t.Fatal(err)
	}
	var file marketFile
	err = readStrictData(marketData, &file)
	if err != nil {
		t.Fatal(err)
	}
	file.from = marketData
	words, err := newMarketWords(file, []string{"mint berry"}, newSlabReader(grades, nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ title, want string }{
		{"Hothead Minty Rarest Popplio 3 Investor Shotgun", "Hothead Minty Rarest Popplio 3 Investor Shotgun"},
		{"Mint Berry 7/64 Mint Hot Rare PSA 9", "Mint Berry 7/64 PSA 9"},
		{"🔥🔥 Pikachu PSA 10🔥 *** LOW POP 2!!! ~~", "Pikachu PSA 10"},
		{"Charizard NEW-CERT Fresh Grade low pop free shipping PSA 8", "Charizard PSA 8"},
		{"Charizard 4/102 Holo CGC 9.5 Mint+ grail", "Charizard 4/102 Holo CGC 9.5 Mint+"},
	} {
		if got := words.cut(tc.title); got != tc.want {
			t.Errorf("cut(%q) = %q, want %q", tc.title, got, tc.want)
		}
	}
}

// TestSymbolsNameCards writes the symbols sellers put in names as the
// catalog's words, so neither is taken out with the emoji.
func TestSymbolsNameCards(t *testing.T) {
	market := pokemonMarket(t)
	for _, tc := range []struct{ title, want string }{
		{"Nidoran♀ 57/64 Jungle PSA 9", "Nidoran F 57/64 Jungle PSA 9"},
		{"Nidoran ♂ 55/102 Base Set PSA 8 🔥", "Nidoran M 55/102 Base Set PSA 8"},
		{"Rayquaza ★ 107/107 EX Deoxys PSA 9", "Rayquaza Star 107/107 EX Deoxys PSA 9"},
		{"Celebi◇ 19/214 Lost Thunder PSA 10", "Celebi Prism Star 19/214 Lost Thunder PSA 10"},
	} {
		if got := market.prepare(tc.title); got != tc.want {
			t.Errorf("prepare(%q) = %q, want %q", tc.title, got, tc.want)
		}
	}
}

// TestASellerStatesOneSlab reads the slab a seller's title states with no
// catalog: the grade beside its grader on either side, one slab written twice,
// and two slabs, which are several.
func TestASellerStatesOneSlab(t *testing.T) {
	grades, err := readGradeWords()
	if err != nil {
		t.Fatal(err)
	}
	reader := newSlabReader(grades, []string{"ace spec"}, []string{"base set 2"})
	for _, tc := range []struct {
		title   string
		grader  string
		score   float64
		several bool
	}{
		{"Pikachu PSA 10 GEM MINT", "PSA", 10, false},
		{"Pikachu PSA Gem Mint 10", "PSA", 10, false},
		{"GEM MINT 10 PSA Pikachu", "PSA", 10, false},
		{"Pikachu psa10", "PSA", 10, false},
		{"Pikachu psa9.0", "PSA", 9, false},
		{"Pikachu CGC 9.5/10", "CGC", 9.5, false},
		{"PSA Authentic Pikachu 9", "PSA", 0, false},
		{"Charizard Base Set 2 PSA", "PSA", 0, false},
		{"Prime Catcher ACE SPEC PSA 10", "PSA", 10, false},
		{"PSA 10 Pikachu PSA 10 GEM MINT", "PSA", 10, false},
		{"PSA 10 Pikachu PSA/DNA", "PSA", 10, false},
		{"PSA 9 Pikachu not PSA 10", "", 0, true},
		{"PSA 10 Pikachu not BGS", "", 0, true},
		{"PSA Authentic Pikachu PSA 9", "", 0, true},
		{"Pikachu Holo", "", 0, false},
	} {
		got := reader.read(tc.title)
		grader, score := "", 0.0
		if got.read != nil {
			grader, score = got.read.grader, got.read.score
		}
		if grader != tc.grader || score != tc.score || got.several != tc.several {
			t.Errorf("read(%q) = %q %v several %v, want %q %v several %v",
				tc.title, grader, score, got.several, tc.grader, tc.score, tc.several)
		}
	}
}

// TestAMarketVerdictNamesItsRuleAndCandidates checks what the golden table
// does not pin: a match's method, and the products an ambiguous title leaves.
func TestAMarketVerdictNamesItsRuleAndCandidates(t *testing.T) {
	market := pokemonMarket(t)
	match := func(title string) Verdict {
		return market.Match(Row{Kind: "listing", Source: "ebay", ID: "x", Game: string(matcher.GamePokemon),
			Title: title})
	}
	if got := match("Umbreon VMAX 215/203 Evolving Skies PSA 10"); got.Status != Matched ||
		got.Method != methodNumberNameSet {
		t.Errorf("a match: %s by %q, want matched by %q", got.Status, got.Method, methodNumberNameSet)
	}
	// Two numbers naming two cards are a listing of several cards.
	lot := match("Umbreon VMAX 215/203 Rayquaza VMAX 218/203 Evolving Skies PSA 10")
	if lot.Status != Rejected || lot.Reason != ReasonSeveralCards || len(lot.Candidates) > 0 {
		t.Errorf("two cards: %s %q %v, want rejected %q", lot.Status, lot.Reason, lot.Candidates, ReasonSeveralCards)
	}
	for _, tc := range []struct {
		title  string
		reason string
		want   []int64
	}{
		// Two numbers naming one card's reprints list both.
		{"Charizard 4/102 4/130 Base Set Holo PSA 9", ReasonSeveralCards,
			[]int64{42382, 42479, 106999, 179079, 250320, 252517, 657516, 714372}},
		// A number in several sets with no set named lists each set's product.
		{"Raichu #14 Holo PSA 9", ReasonNoSetOverlap, []int64{42354, 44423, 107009}},
		// A stray "N/M" keeps the product it would have matched.
		{"Umbreon VMAX 215/203 Evolving Skies PSA 10 10/10", ReasonUnexplained, []int64{246723}},
		// A number several sets print, kept open where widening finds no card.
		{"Mew ex 151/165 Holo PSA 10", ReasonNoSetOverlap, []int64{516566, 565479, 637592, 637593}},
		// One product whose printing the title leaves open.
		{"Gengar 094/165 Scarlet & Violet 151 PSA 10", ReasonPrinting, []int64{516663}},
		// A card and the copy sold apart for it, the title not telling which.
		{"Ceruledge 040/091 Paldean Fates Promo Holo PSA 10", ReasonVariant, []int64{534186, 542095}},
		// An error copy titled: the card and the copy both stay.
		{"BGS 6 Charizard 4/102 Base Set Holo Black Dot", ReasonSeveralCards, []int64{42382, 657516}},
		// A year that settles nothing keeps what it was read among: the card,
		// or the Black Star promo sets printing the number.
		{"Mewtwo 10/102 Base Set Holo 2016 PSA 9", ReasonYear, []int64{42347}},
		{"2023 Pokemon Black Star Promos #027 Pikachu PSA 10", ReasonYear,
			[]int64{88069, 161747, 500263, 500264}},
	} {
		got := match(tc.title)
		if got.Status != Ambiguous || got.Reason != tc.reason || !slices.Equal(got.Candidates, tc.want) ||
			got.ProductID != 0 {
			t.Errorf("%q: %s %q %v (product %d), want ambiguous %q %v", tc.title, got.Status, got.Reason,
				got.Candidates, got.ProductID, tc.reason, tc.want)
		}
	}
}

// TestATitleOpenOnOneCardAnswersWhatItStates checks what the golden table
// does not pin of stated: the candidate a printing refusal keeps, and that
// a carried printing leaves the verdict open on its one candidate.
func TestATitleOpenOnOneCardAnswersWhatItStates(t *testing.T) {
	market := pokemonMarket(t)
	for _, tc := range []struct {
		title    string
		status   Status
		reason   string
		printing string
		want     []int64
	}{
		// A printing the card has, the title's other words left open.
		{"Gengar 60/162 XY Breakthrough Holo Breakthrough PSA 8", Ambiguous, ReasonUnexplained, "Holofoil",
			[]int64{107179}},
		// An edition the card is printed in, in its own product.
		{"Dark Rapidash 44/82 Team Rocket 1st Edition Rare TCG First PSA 8", Ambiguous, ReasonUnexplained,
			"1st Edition", []int64{84648}},
		// 1st Edition is only the copy's, sold apart: refused, the card kept.
		{"Super Energy Removal 79/102 Base Set First Edition PSA 10", Rejected, ReasonPrinting, "",
			[]int64{42424}},
	} {
		got := market.Match(Row{Kind: "listing", Source: "ebay", ID: "x", Game: string(matcher.GamePokemon),
			Title: tc.title})
		if got.Status != tc.status || got.Reason != tc.reason || got.Printing != tc.printing ||
			!slices.Equal(got.Candidates, tc.want) || got.ProductID != 0 {
			t.Errorf("%q: %s %q %q %v (product %d), want %s %q %q %v", tc.title, got.Status, got.Reason,
				got.Printing, got.Candidates, got.ProductID, tc.status, tc.reason, tc.printing, tc.want)
		}
	}
}

// TestANegatedFinishStatesNothing checks that a finish a title negates is no
// printing it states, while "Non-Holo" states the non-holo finish.
func TestANegatedFinishStatesNothing(t *testing.T) {
	market := pokemonMarket(t)
	for _, tc := range []struct {
		title    string
		status   Status
		reason   string
		printing string
		want     []int64
	}{
		{"Super Energy Removal 79/102 Base Set Not 1st Edition PSA 10", Ambiguous, ReasonPrinting, "", []int64{42424}},
		{"Super Energy Removal 79/102 Base Set Non 1st Edition PSA 10", Ambiguous, ReasonPrinting, "", []int64{42424}},
		{"Super Energy Removal 79/102 Base Set Non-1st Edition PSA 10", Ambiguous, ReasonPrinting, "",
			[]int64{42424}},
		{"Super Energy Removal 79/102 Base Set No 1st Edition PSA 10", Ambiguous, ReasonPrinting, "", []int64{42424}},
		{"Super Energy Removal 79/102 Base Set not a 1st edition PSA 10", Ambiguous, ReasonPrinting, "",
			[]int64{42424}},
		{"Dark Rapidash 44/82 Team Rocket Not 1st Edition PSA 8", Ambiguous, ReasonUnexplained, "", []int64{84648}},
		{"Dark Rapidash 44/82 Team Rocket Non 1st Edition PSA 8", Ambiguous, ReasonUnexplained, "", []int64{84648}},
		{"Spearow 021/165 Scarlet Violet 151 (Not Reverse Holo) PSA 9", Ambiguous, ReasonUnexplained, "",
			[]int64{502587}},
		// "Non-Holo" is the non-holo finish stated, not a holo negated.
		{"Spearow 021/165 Scarlet Violet 151 Non-Holo Zebra PSA 9", Ambiguous, ReasonUnexplained, "Normal",
			[]int64{502587}},
		{"Spearow 021/165 Scarlet Violet 151 Non Holo Zebra PSA 9", Ambiguous, ReasonUnexplained, "Normal",
			[]int64{502587}},
	} {
		got := market.Match(Row{Kind: "listing", Source: "ebay", ID: "x", Game: string(matcher.GamePokemon),
			Title: tc.title})
		if got.Status != tc.status || got.Reason != tc.reason || got.Printing != tc.printing ||
			!slices.Equal(got.Candidates, tc.want) {
			t.Errorf("%q: %s %q %q %v, want %s %q %q %v", tc.title, got.Status, got.Reason, got.Printing,
				got.Candidates, tc.status, tc.reason, tc.printing, tc.want)
		}
	}
}

// TestPhotoWordsAndCatalogNamesAreNoRefusal checks that "both" of a photo
// lists no several cards, and that the catalog's names holding "JP" name no
// language: each title reads as it did before those words were refused.
func TestPhotoWordsAndCatalogNamesAreNoRefusal(t *testing.T) {
	market := pokemonMarket(t)
	for _, tc := range []struct {
		title  string
		status Status
		reason string
	}{
		{"Pikachu 58/102 Base Set PSA 9 Both Sides Shown", Ambiguous, ReasonUnexplained},
		{"Pikachu 58/102 Base Set PSA 9 Both Side Photos", Ambiguous, ReasonUnexplained},
		{"Pikachu 58/102 Base Set PSA 9 both pictured", Ambiguous, ReasonUnexplained},
		{"Pikachu 58/102 Base Set PSA 9 Front and Back Both Shown", Ambiguous, ReasonUnexplained},
		{"Pikachu 58/102 Base Set PSA 9 You Get Both", Rejected, ReasonSeveralCards},
		{"Gardevoir 408/SM-P JP Illustration Grand Prix Winner 2019 PSA 10", Unmatched, ReasonNoCard},
		{"Pikachu Ash vs Team Rocket Deck Kit (JP Exclusive) PSA 10", Unmatched, ReasonNoCard},
		{"Pikachu 025/165 151 JP Reverse Holo CGC 10", Rejected, ReasonLanguage},
	} {
		got := market.Match(Row{Kind: "listing", Source: "ebay", ID: "x", Game: string(matcher.GamePokemon),
			Title: tc.title})
		if got.Status != tc.status || got.Reason != tc.reason {
			t.Errorf("%q: %s %q, want %s %q", tc.title, got.Status, got.Reason, tc.status, tc.reason)
		}
	}
}

func TestPokemonMarketReadsAFlagAsALanguage(t *testing.T) {
	// A flag names the card's language, refused once the slab is read; an
	// English-speaking country's names none. Written for the test.
	market := pokemonMarket(t)
	for _, tc := range []struct {
		flag   string
		status Status
		reason string
	}{
		{"🇯🇵", Rejected, ReasonLanguage}, {"🇫🇷", Rejected, ReasonLanguage}, {"🇰🇷", Rejected, ReasonLanguage},
		{"🇩🇪", Rejected, ReasonLanguage}, {"🇨🇳", Rejected, ReasonLanguage}, {"🇺🇸🇯🇵", Rejected, ReasonLanguage},
		{"🇺🇸", Matched, ""}, {"🇬🇧", Matched, ""}, {"🇨🇦", Matched, ""}, {"🇦🇺", Matched, ""}, {"", Matched, ""},
	} {
		got := market.Match(Row{Kind: "listing", Source: "ebay", ID: "x", Game: string(matcher.GamePokemon),
			Title: "Fresh Grade PSA 8 ~ Holo Hitmonchan ~ Base Set ~ " + tc.flag + " 7/102 Original Owner Stackable Iconic"})
		if got.Status != tc.status || got.Reason != tc.reason || got.Grader != "PSA" || got.Grade != 8 {
			t.Errorf("flag %q: got %s %s %s %g, want %s %s with the slab", tc.flag, got.Status, got.Reason,
				got.Grader, got.Grade, tc.status, tc.reason)
		}
	}
}

// pokemonMarketProduct answers the product reading around the shared Pokemon
// matcher, skipping the test where the run carries no Pokemon datastore.
func pokemonMarketProduct(t *testing.T) *PokemonMarketProduct {
	t.Helper()
	return NewPokemonMarketProduct(pokemonMarket(t))
}

// productCase is a product record we write in eBay's shape and the verdict it
// must get.
type productCase struct {
	name       string
	row        ProductRow
	status     Status
	product    int64
	printing   string
	reason     string
	candidates []int64
}

// runProductCases matches each record and checks its verdict: status, product,
// printing, reason, candidates, the product reading's method and no slab.
func runProductCases(t *testing.T, cases []productCase) {
	t.Helper()
	products := pokemonMarketProduct(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := products.Match(tc.row)
			if got.Status != tc.status || got.ProductID != tc.product || got.Printing != tc.printing ||
				got.Reason != tc.reason || !slices.Equal(got.Candidates, tc.candidates) {
				t.Errorf("%+v: got %s %d %q %q %v, want %s %d %q %q %v", tc.row, got.Status, got.ProductID,
					got.Printing, got.Reason, got.Candidates, tc.status, tc.product, tc.printing, tc.reason, tc.candidates)
			}
			if got.Method != methodProductRecord {
				t.Errorf("%+v: method %q, want %q", tc.row, got.Method, methodProductRecord)
			}
			if got.Grader != "" || got.Grade != 0 || got.GradeLabel != "" {
				t.Errorf("%+v: slab %q, want none", tc.row, slabOf(got))
			}
		})
	}
}

func TestProductRecordMatches(t *testing.T) {
	runProductCases(t, []productCase{
		{name: "holo", row: ProductRow{ID: "1", Title: "Blastoise 2/130 Base Set 2 Holo", Number: "2/130",
			Set: "Base Set 2", Name: "Blastoise", Finish: "Holo", Language: "English"},
			status: Matched, product: 42464, printing: "Holofoil"},
		{name: "non-holo", row: ProductRow{ID: "2", Title: "Pikachu 87/130 Base Set 2", Number: "87/130",
			Set: "Base Set 2", Name: "Pikachu", Finish: "Non-Holo", Language: "English"},
			status: Matched, product: 42538, printing: "Normal"},
		{name: "reverse holo", row: ProductRow{ID: "3", Title: "Phantump 6/145 Guardians Rising Reverse Holo",
			Number: "6/145", Set: "Guardians Rising", Name: "Phantump", Finish: "Reverse Holo", Language: "English"},
			status: Matched, product: 130691, printing: "Reverse Holofoil"},
		// A record's number alone, or after "#", is its number where the
		// set is named.
		{name: "bare number", row: ProductRow{ID: "4", Number: "6", Set: "Guardians Rising", Name: "Phantump",
			Finish: "Reverse Holo", Language: "English"},
			status: Matched, product: 130691, printing: "Reverse Holofoil"},
		{name: "hash number", row: ProductRow{ID: "5", Number: "#006", Set: "Guardians Rising", Name: "Phantump",
			Finish: "Non-Holo", Language: "English"},
			status: Matched, product: 130691, printing: "Normal"},
		{name: "promo code", row: ProductRow{ID: "6", Number: "SWSH020", Set: "Sword & Shield Promo Cards",
			Name: "Pikachu", Finish: "Holo", Language: "English"},
			status: Matched, product: 214241, printing: "Holofoil"},
		// The language is read without regard to case or spaces.
		{name: "language spelled loosely", row: ProductRow{ID: "7", Number: "87/130", Set: "Base Set 2",
			Name: "Pikachu", Language: " english "},
			status: Matched, product: 42538, printing: "Normal"},
		// A finish eBay words in a way the house has no word for tells
		// nothing: the card's one printing stands, and the word is no word
		// left over.
		{name: "unknown finish, one printing", row: ProductRow{ID: "8", Number: "87/130", Set: "Base Set 2",
			Name: "Pikachu", Finish: "Regular", Language: "English"},
			status: Matched, product: 42538, printing: "Normal"},
		// The edition is no record field: the title tells it.
		{name: "edition from the title", row: ProductRow{ID: "9", Title: "Charizard 4/102 Base Set 1st Edition Holo",
			Number: "4/102", Set: "Base Set", Name: "Charizard", Finish: "Holo", Language: "English"},
			status: Matched, product: 106999, printing: "1st Edition Holofoil"},
	})
}

func TestProductRecordInAnotherLanguageIsRejected(t *testing.T) {
	runProductCases(t, []productCase{
		{name: "japanese", row: ProductRow{ID: "1", Number: "58/102", Set: "Base Set", Name: "Pikachu",
			Finish: "Non-Holo", Language: "Japanese"}, status: Rejected, reason: ReasonLanguage},
		{name: "english beside another", row: ProductRow{ID: "2", Number: "58/102", Set: "Base Set",
			Name: "Pikachu", Language: "English/Japanese"}, status: Rejected, reason: ReasonLanguage},
	})
}

func TestProductRecordWithNoLanguageIsRejected(t *testing.T) {
	runProductCases(t, []productCase{
		{name: "empty", row: ProductRow{ID: "1", Number: "58/102", Set: "Base Set", Name: "Pikachu"},
			status: Rejected, reason: ReasonLanguage},
		{name: "spaces", row: ProductRow{ID: "2", Number: "58/102", Set: "Base Set", Name: "Pikachu",
			Language: "  "}, status: Rejected, reason: ReasonLanguage},
	})
}

func TestProductRecordWithTwoPrintingsLeftIsAmbiguous(t *testing.T) {
	runProductCases(t, []productCase{
		{name: "no finish", row: ProductRow{ID: "1", Title: "Phantump 6/145 Guardians Rising", Number: "6/145",
			Set: "Guardians Rising", Name: "Phantump", Language: "English"},
			status: Ambiguous, reason: ReasonPrinting, candidates: []int64{130691}},
		{name: "unknown finish", row: ProductRow{ID: "2", Number: "6/145", Set: "Guardians Rising",
			Name: "Phantump", Finish: "Regular", Language: "English"},
			status: Ambiguous, reason: ReasonPrinting, candidates: []int64{130691}},
		// The catalog sells Base Set's Charizard as two products, one the
		// Black Dot Error copy a title naming no error is not; a record names
		// no Shadowless, so the card stays open beside its Shadowless product.
		{name: "two products", row: ProductRow{ID: "3", Title: "Charizard Holo 4/102 Base Set", Number: "4/102",
			Set: "Base Set", Name: "Charizard", Finish: "Holo", Language: "English"},
			status: Ambiguous, reason: ReasonNoSetOverlap, candidates: []int64{42382, 106999}},
		{name: "the error copy titled", row: ProductRow{ID: "5", Title: "Charizard Holo 4/102 Base Set Black Dot",
			Number: "4/102", Set: "Base Set", Name: "Charizard", Finish: "Holo", Language: "English"},
			status: Ambiguous, reason: ReasonSeveralCards, candidates: []int64{42382, 657516}},
		// A number in several sets with no set stated or titled.
		{name: "no set", row: ProductRow{ID: "4", Number: "2/102", Name: "Blastoise", Finish: "Holo",
			Language: "English"},
			status: Ambiguous, reason: ReasonNoSetOverlap, candidates: []int64{42360, 106997, 250319}},
		// A name holding its set's name: the set stated, or only the name.
		{name: "name holds the set", row: ProductRow{ID: "6", Number: "15/82", Set: "Team Rocket",
			Name: "Here Comes Team Rocket!", Language: "English"},
			status: Ambiguous, reason: ReasonPrinting, candidates: []int64{86073}},
		{name: "only the name holds the set", row: ProductRow{ID: "7", Number: "15/82",
			Name: "Here Comes Team Rocket!", Language: "English"},
			status: Ambiguous, reason: ReasonNoSetOverlap, candidates: []int64{86073, 250323}},
	})
}

func TestProductRecordWhoseNameDisagreesIsUnmatched(t *testing.T) {
	runProductCases(t, []productCase{
		{name: "another name", row: ProductRow{ID: "1", Title: "Charizard 4/102 Holo Base Set", Number: "4/102",
			Set: "Base Set", Name: "Blastoise", Finish: "Holo", Language: "English"},
			status: Unmatched, reason: ReasonNoCard},
		{name: "no number anywhere", row: ProductRow{ID: "2", Title: "Pikachu Base Set", Set: "Base Set",
			Name: "Pikachu", Language: "English"},
			status: Unmatched, reason: ReasonNoCard},
		// The stated name is a card's whole name: no word of it is the
		// set's, as the "ex" of an EX-era set's name.
		{name: "name's ex beside a set of no era", row: ProductRow{ID: "3", Number: "4/165", Set: "Expedition",
			Name: "Blastoise ex", Finish: "Holo", Language: "English"},
			status: Unmatched, reason: ReasonNoCard},
		{name: "name's ex beside an EX-era set", row: ProductRow{ID: "4", Number: "2/100",
			Set: "Crystal Guardians", Name: "Blastoise ex", Finish: "Holo", Language: "English"},
			status: Unmatched, reason: ReasonNoCard},
		{name: "name's ex beside the era's set name", row: ProductRow{ID: "5", Number: "4/100",
			Set: "EX Crystal Guardians", Name: "Charizard ex", Finish: "Reverse Holo", Language: "English"},
			status: Unmatched, reason: ReasonNoCard},
		// An unreadable number with none in the title names no card.
		{name: "unreadable number, none titled", row: ProductRow{ID: "6", Title: "Pikachu Base Set 2",
			Number: "N/A", Set: "Base Set 2", Name: "Pikachu", Language: "English"},
			status: Unmatched, reason: ReasonNoCard},
	})
}

func TestProductRecordOfAnEraSetMatches(t *testing.T) {
	runProductCases(t, []productCase{
		{name: "set with its era", row: ProductRow{ID: "1", Number: "2/100", Set: "EX Crystal Guardians",
			Name: "Blastoise", Finish: "Holo", Language: "English"},
			status: Matched, product: 83899, printing: "Holofoil"},
		// The title's "ex" after the name is the set's only beside the set's
		// name; elsewhere it is a word the plain card leaves.
		{name: "title's ex after the name", row: ProductRow{ID: "2", Title: "Charizard ex 4/100",
			Number: "4/100", Set: "EX Crystal Guardians", Name: "Charizard", Finish: "Reverse Holo", Language: "English"},
			status: Ambiguous, reason: ReasonUnexplained, candidates: []int64{84195}},
		{name: "title's EX of the set", row: ProductRow{ID: "3", Title: "Charizard EX Crystal Guardians 4/100",
			Number: "4/100", Set: "EX Crystal Guardians", Name: "Charizard", Finish: "Reverse Holo", Language: "English"},
			status: Matched, product: 84195, printing: "Reverse Holofoil"},
	})
}

// TestProductRecordNeverDefaultsTheEditionOrShadowless: a record names no
// edition, so where the card sells as 1st Edition and Unlimited, or as Base
// Set and Base Set Shadowless products, only its title may choose.
func TestProductRecordNeverDefaultsTheEditionOrShadowless(t *testing.T) {
	runProductCases(t, []productCase{
		{name: "edition", row: ProductRow{ID: "1", Number: "4/82", Set: "Team Rocket", Name: "Dark Charizard",
			Finish: "Holo", Language: "English"},
			status: Ambiguous, reason: ReasonPrinting, candidates: []int64{84572}},
		{name: "1st edition titled", row: ProductRow{ID: "2", Title: "Dark Charizard 4/82 Team Rocket 1st Edition",
			Number: "4/82", Set: "Team Rocket", Name: "Dark Charizard", Finish: "Holo", Language: "English"},
			status: Matched, product: 84572, printing: "1st Edition Holofoil"},
		{name: "unlimited titled", row: ProductRow{ID: "3", Title: "Dark Charizard 4/82 Team Rocket Unlimited",
			Number: "4/82", Set: "Team Rocket", Name: "Dark Charizard", Finish: "Holo", Language: "English"},
			status: Matched, product: 84572, printing: "Unlimited Holofoil"},
		{name: "shadowless", row: ProductRow{ID: "4", Number: "2/102", Set: "Base Set", Name: "Blastoise",
			Finish: "Holo", Language: "English"},
			status: Ambiguous, reason: ReasonNoSetOverlap, candidates: []int64{42360, 106997}},
		{name: "shadowless titled", row: ProductRow{ID: "5", Title: "Blastoise 2/102 Base Set Shadowless",
			Number: "2/102", Set: "Base Set", Name: "Blastoise", Finish: "Holo", Language: "English"},
			status: Ambiguous, reason: ReasonPrinting, candidates: []int64{106997}},
		{name: "unlimited base set titled", row: ProductRow{ID: "6", Title: "Blastoise 2/102 Base Set Unlimited",
			Number: "2/102", Set: "Base Set", Name: "Blastoise", Finish: "Holo", Language: "English"},
			status: Matched, product: 42360, printing: "Holofoil"},
	})
}

// TestProductRecordNumbersAgree: a title's number naming another card than
// the stated number is two cards.
func TestProductRecordNumbersAgree(t *testing.T) {
	runProductCases(t, []productCase{
		{name: "title number names another card", row: ProductRow{ID: "1", Title: "Venusaur 18/130 Base Set 2",
			Number: "2/130", Set: "Base Set 2", Name: "Blastoise", Finish: "Holo", Language: "English"},
			status: Ambiguous, reason: ReasonSeveralCards, candidates: []int64{42462, 42464}},
		{name: "title number the stated one", row: ProductRow{ID: "2", Title: "Blastoise 2/130 Base Set 2",
			Number: "2/130", Set: "Base Set 2", Name: "Blastoise", Finish: "Holo", Language: "English"},
			status: Matched, product: 42464, printing: "Holofoil"},
	})
}

// TestPokemonMarketProductSharesTheIndex: the product reading the registry
// makes from a listing reading reads through that reading's index, and a
// listing matcher of another sort makes none.
func TestPokemonMarketProductSharesTheIndex(t *testing.T) {
	listings, err := NewMarketplace(matcher.GamePokemon, pokemon(t).backend)
	if err != nil {
		t.Fatal(err)
	}
	products, err := NewMarketplaceProduct(matcher.GamePokemon, listings)
	if err != nil {
		t.Fatal(err)
	}
	madeFrom, isProduct := products.(*PokemonMarketProduct)
	market, isMarket := listings.(*PokemonMarket)
	if !isProduct || !isMarket || madeFrom.market != market {
		t.Error("the product reading does not read through the listing reading it was made from")
	}
	for _, other := range []Matcher{pokemon(t), fakeMarketMatcher{}, nil} {
		if made, err := NewMarketplaceProduct(matcher.GamePokemon, other); err == nil {
			t.Errorf("a %T made a product reading: %T", other, made)
		}
	}
}

// TestErrorPrintsAreCopiesOfACard: an error print must be a product whose card
// another product shares; anything else is a mistake in the data file.
func TestErrorPrintsAreCopiesOfACard(t *testing.T) {
	p := pokemon(t)
	if _, err := newErrorPrints(p, map[string][]string{"657516": {"Black Dot"}}); err != nil {
		t.Errorf("the Black Dot Error Charizard: %v", err)
	}
	for _, id := range []string{"86004", "not a number"} {
		if _, err := newErrorPrints(p, map[string][]string{id: {"error"}}); err == nil {
			t.Errorf("%q: no error, want one", id)
		}
	}
}

// cut answers a title without its sales words and marks (cutRead).
func (w marketWords) cut(title string) string {
	out, _, _ := w.cutRead(title)
	return out
}

func TestProductRecordFallsBackToItsTitle(t *testing.T) {
	runProductCases(t, []productCase{
		{name: "number", row: ProductRow{ID: "1", Title: "Pikachu 87/130 Base Set 2", Set: "Base Set 2",
			Name: "Pikachu", Finish: "Non-Holo", Language: "English"},
			status: Matched, product: 42538, printing: "Normal"},
		{name: "unreadable number", row: ProductRow{ID: "2", Title: "Pikachu 87/130 Base Set 2", Number: "N/A",
			Set: "Base Set 2", Name: "Pikachu", Language: "English"},
			status: Matched, product: 42538, printing: "Normal"},
		{name: "name", row: ProductRow{ID: "3", Title: "Phantump 6/145 Guardians Rising", Number: "6/145",
			Set: "Guardians Rising", Finish: "Reverse Holo", Language: "English"},
			status: Matched, product: 130691, printing: "Reverse Holofoil"},
		{name: "set", row: ProductRow{ID: "4", Title: "Phantump 6/145 Guardians Rising", Number: "6/145",
			Name: "Phantump", Finish: "Reverse Holo", Language: "English"},
			status: Matched, product: 130691, printing: "Reverse Holofoil"},
		{name: "finish", row: ProductRow{ID: "5", Title: "Phantump 6/145 Guardians Rising Reverse Holo",
			Number: "6/145", Set: "Guardians Rising", Name: "Phantump", Language: "English"},
			status: Matched, product: 130691, printing: "Reverse Holofoil"},
		{name: "unknown finish", row: ProductRow{ID: "6", Title: "Phantump 6/145 Guardians Rising Reverse Holo",
			Number: "6/145", Set: "Guardians Rising", Name: "Phantump", Finish: "Regular", Language: "English"},
			status: Matched, product: 130691, printing: "Reverse Holofoil"},
		{name: "everything", row: ProductRow{ID: "7", Title: "Pikachu 87/130 Base Set 2", Language: "English"},
			status: Matched, product: 42538, printing: "Normal"},
		// A stated finish stands over the title's.
		{name: "stated finish over the title's", row: ProductRow{ID: "8",
			Title: "Phantump 6/145 Guardians Rising Reverse Holo", Number: "6/145", Finish: "Non-Holo",
			Language: "English"},
			status: Matched, product: 130691, printing: "Normal"},
		// The title's name must still be the stated name's.
		{name: "title names another card", row: ProductRow{ID: "9", Title: "Charizard Holo Base Set 4/102",
			Name: "Blastoise", Set: "Base Set", Finish: "Holo", Language: "English"},
			status: Unmatched, reason: ReasonNoCard},
		// A word the title leaves unexplained is never matched, whether the
		// title stands in for a field or every field is stated.
		{name: "title word left over", row: ProductRow{ID: "10", Title: "Pikachu 58/102 Base Set Stamped",
			Number: "58/102", Name: "Pikachu", Language: "English"},
			status: Ambiguous, reason: ReasonUnexplained, candidates: []int64{42402}},
		{name: "title word beside every field", row: ProductRow{ID: "11", Title: "Pikachu 58/102 Base Set Stamped",
			Number: "58/102", Set: "Base Set", Name: "Pikachu", Finish: "Non-Holo", Language: "English"},
			status: Ambiguous, reason: ReasonUnexplained, candidates: []int64{42402}},
		// A stated finish's own words beside the house's are words too.
		{name: "finish word left over", row: ProductRow{ID: "12", Number: "2/130", Set: "Base Set 2",
			Name: "Blastoise", Finish: "Cosmos Holo", Language: "English"},
			status: Ambiguous, reason: ReasonUnexplained, candidates: []int64{42464}},
	})
}

// TestProductVerdictCarriesNoSlab: a product is a card, not a copy, so no
// verdict of the product reading carries a grader, grade or label, and each
// names the product reading's method. A grade in a product's title is read as
// no slab: it is a word no rule explains.
func TestProductVerdictCarriesNoSlab(t *testing.T) {
	runProductCases(t, []productCase{
		{name: "matched", row: ProductRow{ID: "1", Title: "Pikachu 87/130 Base Set 2", Number: "87/130",
			Set: "Base Set 2", Name: "Pikachu", Language: "English"},
			status: Matched, product: 42538, printing: "Normal"},
		{name: "ambiguous", row: ProductRow{ID: "2", Title: "Pikachu 58/102 Base Set PSA 10 GEM MINT",
			Number: "58/102", Set: "Base Set", Name: "Pikachu", Language: "English"},
			status: Ambiguous, reason: ReasonUnexplained, candidates: []int64{42402}},
		{name: "unmatched", row: ProductRow{ID: "3", Title: "Blastoise 4/102 Base Set PSA 9", Number: "4/102",
			Set: "Base Set", Name: "Blastoise", Language: "English"},
			status: Unmatched, reason: ReasonNoCard},
		{name: "rejected", row: ProductRow{ID: "4", Title: "Pikachu 58/102 Base Set PSA 10", Number: "58/102",
			Set: "Base Set", Name: "Pikachu", Language: "Japanese"},
			status: Rejected, reason: ReasonLanguage},
	})
}

// TestPokemonHasAMarketplaceProductReading builds Pokemon's product reading
// through the registry.
func TestPokemonHasAMarketplaceProductReading(t *testing.T) {
	products, err := NewMarketplaceProduct(matcher.GamePokemon, pokemonMarket(t))
	if err != nil {
		t.Fatal(err)
	}
	row := ProductRow{ID: "1", Number: "87/130", Set: "Base Set 2", Name: "Pikachu", Language: "English"}
	if got := products.Match(row); got.Status != Matched || got.ProductID != 42538 || got.Printing != "Normal" {
		t.Errorf("%+v: got %s %d %q (%s), want matched 42538 Normal", row, got.Status, got.ProductID,
			got.Printing, got.Reason)
	}
}
