package cardmarket

import (
	"context"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	cm "github.com/mtgban/go-cardmarket"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func TestNewScraperMarketUnsupportedGame(t *testing.T) {
	_, err := NewScraperMarket(&matcher.Backend{Game: "NotAGame"}, "token", "secret")
	if err == nil {
		t.Fatal("expected an error for an unsupported game")
	}
}

func TestNewScraperMarketWiresTheResolver(t *testing.T) {
	mkm, err := NewScraperMarket(&matcher.Backend{Game: "magic"}, "token", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if mkm.gameID != cm.GameMagic {
		t.Errorf("gameID = %d, want %d - the resolver embedding should have picked this up", mkm.gameID, cm.GameMagic)
	}
	if mkm.resolver.printf == nil {
		t.Fatal("resolver.printf was not wired, so every id-resolution log line is a silent no-op")
	}
}

func TestMarketLanguage(t *testing.T) {
	tests := []struct {
		language string
		// The raw numbers rather than the cm.Language constants: the
		// library pins those against its own documentation, and this
		// wants to notice if a bump ever moves one underneath us.
		want cm.Language
	}{
		// Every language the datastore carries that Cardmarket also
		// does. Nine of these reach cm.LanguageFromName rather than
		// the table, so a rename on the library's side has to fail
		// here instead of quietly pricing the card in English.
		{"English", 1},
		{"French", 2},
		{"German", 3},
		{"Spanish", 4},
		{"Italian", 5},
		{"Japanese", 7},
		{"Portuguese", 8},
		{"Russian", 9},
		{"Korean", 10},
		// The two the table exists for: same languages, other word order.
		{"Chinese Simplified", 6},
		{"Chinese Traditional", 11},
		// No clean match is English: a missing field, mtgban's fictional
		// languages, and the ones Cardmarket's table does not carry.
		{"", 1},
		{"Phyrexian", 1},
		{"Quenya", 1},
		{"Polish", 1},
		{"Klingon", 1},
	}
	for _, tt := range tests {
		t.Run(tt.language, func(t *testing.T) {
			if got := marketLanguage(tt.language); got != tt.want {
				t.Errorf("marketLanguage(%q) = %d, want %d", tt.language, got, tt.want)
			}
		})
	}
}

func TestMkmConditionMapping(t *testing.T) {
	// Every one of Cardmarket's seven grades must map onto one of mtgban's
	// five, and the three this scraper actually chases - NM, SP, MP - must
	// each own a distinct row rather than folding into one another: that
	// is the whole reason the early-stop rule can tell them apart.
	want := map[cm.Condition]mtgban.Condition{
		"MT": mtgban.NM, "NM": mtgban.NM,
		"EX": mtgban.SP,
		"GD": mtgban.MP,
		"LP": mtgban.HP, "PL": mtgban.HP,
		"PO": mtgban.PO,
	}
	if len(mkmCondition) != len(want) {
		t.Fatalf("mkmCondition has %d rows, want %d", len(mkmCondition), len(want))
	}
	for grade, mtgbanGrade := range want {
		if got := mkmCondition[grade]; got != mtgbanGrade {
			t.Errorf("mkmCondition[%q] = %q, want %q", grade, got, mtgbanGrade)
		}
	}
}

func TestAcceptArticle(t *testing.T) {
	ukSeller := cm.Article{Price: 5, Condition: "NM"}
	ukSeller.Seller.Address.Country = "GB"
	swissSeller := cm.Article{Price: 5, Condition: "NM"}
	swissSeller.Seller.Address.Country = "CH"

	tests := []struct {
		name     string
		flags    map[string]bool
		article  cm.Article
		wantOK   bool
		wantCond mtgban.Condition
	}{
		{
			name:     "an ordinary NM listing is accepted",
			article:  cm.Article{Price: 5, Condition: "NM"},
			wantOK:   true,
			wantCond: mtgban.NM,
		},
		{
			name:    "a zero price is not a real listing",
			article: cm.Article{Price: 0, Condition: "NM"},
			wantOK:  false,
		},
		{
			name:    "a seller in an excluded country is dropped",
			article: swissSeller,
			wantOK:  false,
		},
		{
			name:     "a UK seller is accepted, for the bucket of its own",
			article:  ukSeller,
			wantOK:   true,
			wantCond: mtgban.NM,
		},
		{
			name:    "a seller on vacation is dropped",
			article: cm.Article{Price: 5, Condition: "NM", Seller: cm.ArticleSeller{OnVacation: true}},
			wantOK:  false,
		},
		{
			name:    "an unrecognised condition string is dropped rather than guessed at",
			article: cm.Article{Price: 5, Condition: "XX"},
			wantOK:  false,
		},
		{
			name:    "a listing whose own flag disagrees with what was asked for is rejected",
			flags:   map[string]bool{"isFoil": true},
			article: cm.Article{Price: 5, Condition: "NM", IsFoil: false},
			wantOK:  false,
		},
		{
			name:     "a listing whose own flag agrees is accepted",
			flags:    map[string]bool{"isFoil": true},
			article:  cm.Article{Price: 5, Condition: "NM", IsFoil: true},
			wantOK:   true,
			wantCond: mtgban.NM,
		},
		{
			name:     "no flags to verify accepts regardless of the article's own - the filter fails open on a game or value it does not apply to, so nothing here can be trusted to narrow it either way",
			article:  cm.Article{Price: 5, Condition: "NM", IsFoil: false},
			wantOK:   true,
			wantCond: mtgban.NM,
		},
		{
			name:     "Pokemon's two flags are both verified independently",
			flags:    map[string]bool{"isFirstEd": true, "isReverseHolo": false},
			article:  cm.Article{Price: 5, Condition: "NM", IsFirstEd: true, IsReverseHolo: false},
			wantOK:   true,
			wantCond: mtgban.NM,
		},
		{
			name:    "Pokemon rejects a listing that agrees on one axis but not the other",
			flags:   map[string]bool{"isFirstEd": true, "isReverseHolo": false},
			article: cm.Article{Price: 5, Condition: "NM", IsFirstEd: true, IsReverseHolo: true},
			wantOK:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cond, ok := acceptArticle(tt.flags, tt.article)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if ok && cond != tt.wantCond {
				t.Errorf("cond = %q, want %q", cond, tt.wantCond)
			}
		})
	}
}

// TestInkComments pins which comments say a card was inked.
func TestInkComments(t *testing.T) {
	for _, tt := range []struct {
		comments string
		want     bool
	}{
		{"Ink", true},
		{"edges inked, see scan", true},
		{"re-inked border", true},
		{"INK on the back", true},
		{"black inking/whitening", true},
		{"small inkspots", true},
		{"inkstain front", true},
		{"inkt op de achterkant", true},
		{"klein inktvlekje", true},
		{"", false},
		{"inkl. Toploader", false},
		{"Preis inklusive Versand", false},
		{"Kratzer links oben", false},
		{"pink sleeve, still in shrink", false},
		{"in Kartenhülle", false},
	} {
		_, ok := acceptArticle(nil, cm.Article{Price: 5, Condition: "NM", Comments: tt.comments})
		if ok == tt.want {
			t.Errorf("acceptArticle with comments %q = %v, want %v", tt.comments, ok, !tt.want)
		}
	}
}

// TestIsCheaper pins the held-price comparison each bucket (main,
// Powerseller) applies against its own held map, apart from acceptArticle -
// see TestPowersellerBucketIsIndependentOfMain for why that independence is
// the whole point.
func TestIsCheaper(t *testing.T) {
	tests := []struct {
		name  string
		held  map[mtgban.Condition]float64
		cond  mtgban.Condition
		price float64
		want  bool
	}{
		{"nothing held yet is always cheaper", map[mtgban.Condition]float64{}, mtgban.NM, 5, true},
		{"strictly cheaper than what is held", map[mtgban.Condition]float64{mtgban.NM: 5}, mtgban.NM, 3, true},
		{"equal to what is held is not cheaper - no reason to replace it", map[mtgban.Condition]float64{mtgban.NM: 5}, mtgban.NM, 5, false},
		{"more expensive than what is held is not cheaper", map[mtgban.Condition]float64{mtgban.NM: 5}, mtgban.NM, 9, false},
		{"a different condition being held does not block this one", map[mtgban.Condition]float64{mtgban.SP: 1}, mtgban.NM, 100, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isCheaper(tt.held, tt.cond, tt.price); got != tt.want {
				t.Errorf("isCheaper(%v, %q, %v) = %v, want %v", tt.held, tt.cond, tt.price, got, tt.want)
			}
		})
	}
}

// TestPowersellerBucketIsIndependentOfMain pins that each bucket compares
// against its own held price, not the main bucket's. Comparing every listing
// against the *main* held map would keep a Powerseller listing more expensive
// than an already-held cheap listing from an unrelated seller (a cheap French
// private seller, say) out of the Powerseller bucket entirely - that bucket
// would only fill when its own listing is also the single global cheapest,
// not "cheapest among Powersellers", which is what it claims to be.
//
// Replays the same two-bucket decision queryOnePrinting's loop makes,
// article by article, using the same three functions it calls
// (acceptArticle, isPowerseller, isCheaper) - not the loop itself, which
// needs a live client to reach at all - so a regression in how those
// three compose would fail here the same way it would in production.
func TestPowersellerBucketIsIndependentOfMain(t *testing.T) {
	cheapFrenchPrivate := cm.Article{Price: 1, Condition: "NM"}
	cheapFrenchPrivate.Seller.Address.Country = "FR"

	pricierGermanPowerseller := cm.Article{Price: 5, Condition: "NM"}
	pricierGermanPowerseller.Seller.Address.Country = "D"
	pricierGermanPowerseller.Seller.IsCommercial = 2

	held := map[mtgban.Condition]float64{}
	heldPS := map[mtgban.Condition]float64{}

	for _, article := range []cm.Article{cheapFrenchPrivate, pricierGermanPowerseller} {
		cond, ok := acceptArticle(nil, article)
		if !ok {
			t.Fatalf("acceptArticle rejected a listing that should have been accepted: %+v", article)
		}
		if isCheaper(held, cond, article.Price) {
			held[cond] = article.Price
		}
		if isPowerseller(article) && isCheaper(heldPS, cond, article.Price) {
			heldPS[cond] = article.Price
		}
	}

	if held[mtgban.NM] != 1 {
		t.Errorf("main bucket NM = %v, want 1 (the cheap French private listing)", held[mtgban.NM])
	}
	if heldPS[mtgban.NM] != 5 {
		t.Errorf("Powerseller bucket NM = %v, want 5 (the German Powerseller listing) - "+
			"got the bug back if this is 0: the Powerseller bucket only fills when its own "+
			"listing also happens to be the single global cheapest", heldPS[mtgban.NM])
	}
}

// TestArticleFlagValue pins which article field each of the three
// Cardmarket finish parameters reads.
func TestArticleFlagValue(t *testing.T) {
	magic := cm.Article{IsFoil: true}
	firstEd := cm.Article{IsFirstEd: true}
	reverseHolo := cm.Article{IsReverseHolo: true}

	if !articleFlagValue("isFoil", &magic) {
		t.Error("isFoil should read IsFoil")
	}
	if !articleFlagValue("isFirstEd", &firstEd) {
		t.Error("isFirstEd should read IsFirstEd")
	}
	if !articleFlagValue("isReverseHolo", &reverseHolo) {
		t.Error("isReverseHolo should read IsReverseHolo")
	}
	if articleFlagValue("noSuchParam", &magic) {
		t.Error("an unknown parameter should never report a flag")
	}
}

// TestMarketFinishParamCoverage pins which games have a verified,
// single-axis finish signal - see marketFinishParam's own comment on how
// Lorcana and Riftbound's was confirmed (article.IsFoil, live-sampled, not
// just the request-side filter's documentation) and on why Pokemon is not
// here at all (queryPokemonPrintings, pokemonFinishPlan).
func TestMarketFinishParamCoverage(t *testing.T) {
	want := map[cm.Game]string{
		cm.GameMagic:     "isFoil",
		cm.GameYuGiOh:    "isFirstEd",
		cm.GameLorcana:   "isFoil",
		cm.GameRiftbound: "isFoil",
	}
	if len(marketFinishParam) != len(want) {
		t.Fatalf("marketFinishParam has %d games, want %d", len(marketFinishParam), len(want))
	}
	for gameID, param := range want {
		if got := marketFinishParam[gameID]; got != param {
			t.Errorf("marketFinishParam[%d] = %q, want %q", gameID, got, param)
		}
	}
}

// TestDenmarkIsNotExcluded pins excludedCountries to EU membership, not
// Nordic-ness: Sweden and Finland are EU members and are not excluded,
// same as Denmark; Norway and Iceland are EEA/EFTA, not EU, and stay
// excluded alongside the UK and Switzerland.
func TestDenmarkIsNotExcluded(t *testing.T) {
	for _, cc := range []string{"DK", "SE", "FI"} {
		if excludedCountries[cc] {
			t.Errorf("%s is an EU member and should not be excluded", cc)
		}
	}
	for _, cc := range []string{"GB", "CH", "NO", "IS"} {
		if !excludedCountries[cc] {
			t.Errorf("%s should still be excluded", cc)
		}
	}
}

// TestIsPowerseller pins isCommercial's documented values against the two
// real accounts this was confirmed against directly: 1 reads
// "Professional" on Cardmarket's own seller page, 2 reads "Powerseller" -
// and pins the two countries this scraper actually holds a Powerseller
// bucket for.
func TestIsPowerseller(t *testing.T) {
	tests := []struct {
		name         string
		isCommercial int
		country      string
		want         bool
	}{
		{"a private seller in Germany is not a Powerseller", 0, "D", false},
		{"a Professional seller in Germany is not a Powerseller", 1, "D", false},
		{"a Powerseller in Germany counts", 2, "D", true},
		{"a Powerseller in the Netherlands counts", 2, "NL", true},
		{"a Powerseller elsewhere does not count", 2, "FR", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			article := cm.Article{}
			article.Seller.IsCommercial = tt.isCommercial
			article.Seller.Address.Country = tt.country
			if got := isPowerseller(article); got != tt.want {
				t.Errorf("isPowerseller() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPowersellerLink pins the link beside a Powerseller price to the
// sellers that bucket holds, where the main bucket's link names no seller.
// The countries expected are read off mkmPowersellerCountries, the table
// isPowerseller checks, so the link has to follow any change to it.
// Compared whole: a parsed query reads back a spelling the storefront
// ignores as happily as one it reads.
func TestPowersellerLink(t *testing.T) {
	opt := cm.URLOption{Foil: cm.Only, Signed: cm.None, Altered: cm.None, Language: cm.LanguageEnglish}
	const page = "https://www.cardmarket.com/en/Magic/Products" +
		"?idProduct=250689&isAltered=N&isFoil=Y&isSigned=N&language=1"

	main := cm.BuildURL(cm.GameMagic, 250689, opt)
	if main != page {
		t.Errorf("main link = %s\nwant %s", main, page)
	}

	var ids []string
	for _, country := range slices.Sorted(maps.Values(mkmPowersellerCountries)) {
		ids = append(ids, strconv.Itoa(int(country)))
	}
	powerseller := cm.BuildURL(cm.GameMagic, 250689, withPowersellers(opt))
	want := page + "&sellerCountry=" + url.QueryEscape(strings.Join(ids, ",")) + "&sellerType=2"
	if powerseller != want {
		t.Errorf("powerseller link = %s\nwant %s", powerseller, want)
	}
}

// TestIsUKSeller pins which sellers the UK bucket takes off the main one.
func TestIsUKSeller(t *testing.T) {
	for country, want := range map[string]bool{"GB": true, "CH": false, "D": false, "": false} {
		article := cm.Article{}
		article.Seller.Address.Country = country
		if got := isUKSeller(article); got != want {
			t.Errorf("isUKSeller(%q) = %v, want %v", country, got, want)
		}
	}
}

// TestUKPrice prices a UK listing from its pounds, and from its euros only
// where it has none.
func TestUKPrice(t *testing.T) {
	mkm := &Market{exchangeRate: 2, gbpRate: 3}
	eur := cm.ArticlePrice{Price: 10, CurrencyCode: "EUR"}
	for _, tt := range []struct {
		name   string
		prices []cm.ArticlePrice
		want   float64
	}{
		{"pounds", []cm.ArticlePrice{eur, {Price: 8, CurrencyCode: "GBP"}}, 24},
		{"no pounds", []cm.ArticlePrice{eur}, 20},
		{"pounds at zero", []cm.ArticlePrice{eur, {CurrencyCode: "GBP"}}, 20},
		{"no prices", nil, 20},
	} {
		got := mkm.ukPrice(cm.Article{Price: 10, CurrencyCode: "EUR", Prices: tt.prices})
		if got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
	if mkm.ukListings != 4 || mkm.ukNoGBP["EUR"] != 3 {
		t.Errorf("counted %d listings, %v without pounds", mkm.ukListings, mkm.ukNoGBP)
	}
}

// TestUKLink pins the link beside a UK price to the United Kingdom's sellers.
func TestUKLink(t *testing.T) {
	opt := cm.URLOption{Signed: cm.None, Altered: cm.None, Language: cm.LanguageEnglish}
	got := cm.BuildURL(cm.GameMagic, 250689, withUKSellers(opt))
	want := cm.BuildURL(cm.GameMagic, 250689, opt) + "&sellerCountry=13"
	if got != want {
		t.Errorf("UK link = %s\nwant %s", got, want)
	}
}

// TestMarketNames pins the sub-sellers Market splits its inventory
// into, the same shape cardtrader.Market's three storefronts use.
func TestMarketNames(t *testing.T) {
	mkm, err := NewScraperMarket(&matcher.Backend{Game: "magic"}, "token", "secret")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Cardmarket", "Cardmarket Powersellers", "Cardmarket UK"}
	got := mkm.MarketNames()
	if len(got) != len(want) {
		t.Fatalf("MarketNames() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("MarketNames()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// TestInfoForScraper pins each sub-seller's own Name/Shorthand, and that
// everything else (Game, InventoryTimestamp) still comes through from the
// base Info(), the flag and currency included for all but the UK's.
func TestInfoForScraper(t *testing.T) {
	mkm, err := NewScraperMarket(&matcher.Backend{Game: "magic"}, "token", "secret")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name          string
		wantShorthand string
		wantFlag      string
		wantCurrency  string
		wantRate      float64
	}{
		{"Cardmarket", "MKM", "EU", "EUR", 2},
		{"Cardmarket Powersellers", "MKMPS", "EU", "EUR", 2},
		{"Cardmarket UK", "MKMUK", "GB", "GBP", 3},
	}
	mkm.exchangeRate, mkm.gbpRate = 2, 3
	for _, tt := range tests {
		info := mkm.InfoForScraper(tt.name)
		if info.Name != tt.name {
			t.Errorf("InfoForScraper(%q).Name = %q, want %q", tt.name, info.Name, tt.name)
		}
		if info.Shorthand != tt.wantShorthand {
			t.Errorf("InfoForScraper(%q).Shorthand = %q, want %q", tt.name, info.Shorthand, tt.wantShorthand)
		}
		if info.CountryFlag != tt.wantFlag {
			t.Errorf("InfoForScraper(%q).CountryFlag = %q, want %q", tt.name, info.CountryFlag, tt.wantFlag)
		}
		if info.Currency != tt.wantCurrency || info.CurrencyRate != tt.wantRate {
			t.Errorf("InfoForScraper(%q) is in %q at %v, want %q at %v", tt.name, info.Currency, info.CurrencyRate, tt.wantCurrency, tt.wantRate)
		}
		if info.Game != matcher.GameMagic {
			t.Errorf("InfoForScraper(%q).Game = %q, want %q", tt.name, info.Game, matcher.GameMagic)
		}
	}
}

// TestShouldStopPaging pins the Powerseller fail-safe: once the main
// bucket is satisfied, keep paging up to marketPowersellerExtraPages more
// pages chasing a Powerseller listing, stopping the instant one is found
// or the extra budget runs out, whichever comes first - and never before
// the main bucket itself is satisfied at all.
func TestShouldStopPaging(t *testing.T) {
	tests := []struct {
		name             string
		mainDone         bool
		mainSatisfiedAt  int
		page             int
		foundPowerseller bool
		want             bool
	}{
		{"main not yet satisfied never stops, Powerseller or not", false, -1, 0, false, false},
		{"main not yet satisfied never stops even with one already found", false, -1, 5, true, false},
		{"main just satisfied, no Powerseller yet, keeps going", true, 3, 3, false, false},
		{"a Powerseller found the same page main is satisfied stops immediately", true, 3, 3, true, true},
		{"still within the extra budget, none found yet, keeps going", true, 3, 6, false, false},
		{"extra budget exactly spent with none found stops", true, 3, 7, false, true},
		{"a Powerseller found partway through the extra budget stops early", true, 3, 5, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shouldStopPaging(tt.mainDone, tt.mainSatisfiedAt, tt.page, tt.foundPowerseller)
			if got != tt.want {
				t.Errorf("shouldStopPaging(%v, %d, %d, %v) = %v, want %v",
					tt.mainDone, tt.mainSatisfiedAt, tt.page, tt.foundPowerseller, got, tt.want)
			}
		})
	}
}

// Kenrith ELD #303 is sold as 400369 (Buy a Box Promos) and 400374 (Throne
// of Eldraine: Extras); each product counts only its own copies.
func TestMarketAvailableUnknownAcrossProducts(t *testing.T) {
	mkm, err := NewScraperMarket(&matcher.Backend{Game: "magic"}, "token", "secret")
	if err != nil {
		t.Fatal(err)
	}
	results := []responseChan{
		{ogID: 400369, cardID: "kenrith", entry: mtgban.InventoryEntry{Conditions: mtgban.NM, Price: 1, SellerName: marketMainName, Available: 5}},
		{ogID: 400374, cardID: "kenrith", entry: mtgban.InventoryEntry{Conditions: mtgban.NM, Price: 2, SellerName: marketMainName}},
		{ogID: 1, cardID: "alone", entry: mtgban.InventoryEntry{Conditions: mtgban.NM, Price: 1, SellerName: marketMainName, Available: 7}},
		{ogID: 1, cardID: "alone", entry: mtgban.InventoryEntry{Conditions: mtgban.SP, Price: 1, SellerName: marketMainName, Available: 7}},
	}
	mkm.collectPrices(context.Background(), []cm.Expansion{{}},
		func(_ context.Context, _ cm.Expansion, channel chan<- responseChan) error {
			for _, result := range results {
				channel <- result
			}
			return nil
		})

	for cardID, want := range map[string]int{"kenrith": 0, "alone": 7} {
		if len(mkm.inventory[cardID]) != 2 {
			t.Fatalf("%s has %d entries, want 2", cardID, len(mkm.inventory[cardID]))
		}
		for _, entry := range mkm.inventory[cardID] {
			if entry.Available != want {
				t.Errorf("%s at %v: Available = %d, want %d", cardID, entry.Price, entry.Available, want)
			}
		}
	}
}
