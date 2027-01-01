package cardmarket

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"time"

	cm "github.com/mtgban/go-cardmarket"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// Market prices singles from Cardmarket's own listings, live, rather than
// from the price guide's low and trend columns: for each printing it holds
// the cheapest price per condition from a seller inside the European Union
// (see excludedCountries). This is a real market price at the cost of one
// signed call per product instead of one bulk download per game - the API
// tolerates almost no in-flight parallelism per app token, so Load walks
// the catalog strictly sequentially rather than pooling workers the way
// Sealed does.
//
// It also holds a second, independent cheapest-per-condition view for
// German and Dutch Powerseller listings alone, under its own MarketNames
// bucket - see marketPowersellerName - and a third for the sellers in the
// United Kingdom the first two drop - see marketUKName.
type Market struct {
	resolver

	logCallback mtgban.LogCallbackFunc
	affiliate   string

	// banPriceKey authenticates the mtgban price snapshot Load reads to
	// restrict the games marketFilterParams covers to the cards worth a
	// live call. Without one Load refuses the games in marketFilterRequired,
	// which do not fit a nightly budget unfiltered, and runs the others
	// unfiltered, which costs calls and no correctness.
	banPriceKey string

	inventoryDate time.Time
	exchangeRate  float64
	inventory     mtgban.InventoryRecord

	// gbpRate converts the pounds marketUKName is priced in to dollars.
	gbpRate float64
	// ukListings counts the UK listings read, and ukNoGBP those quoting no
	// pounds, by the currency they do quote.
	ukListings int
	ukNoGBP    map[string]int

	client *cm.Client

	// bounced counts requests since the last one that came back a usable
	// answer - a price, or a clean empty result. Load runs strictly
	// sequentially, so this needs no lock: exactly one goroutine ever
	// touches it.
	bounced int
}

func (mkm *Market) printf(format string, a ...any) {
	if mkm.logCallback != nil {
		mkm.logCallback("[MKMMarket] "+format, a...)
	}
}

// maxBounced is how many requests in a row may fail before Load gives up on
// the run rather than grinding through the rest of the catalog. Retry-After
// and the client's own backoff already absorb an ordinary 429 inside one
// call; a request that still errors after that policy is exhausted is
// Cardmarket rejecting this token outright, not a blip one more product
// would clear.
const maxBounced = 20

// errTooManyBounces marks a run stopped by the failsafe above.
var errTooManyBounces = errors.New("too many consecutive failed requests")

// bounce counts one failed request and reports whether the run should stop.
func (mkm *Market) bounce() bool {
	mkm.bounced++
	return mkm.bounced >= maxBounced
}

// NewScraperMarket returns a live-listing scraper matching against b,
// authenticated with an app token and secret.
func NewScraperMarket(b *matcher.Backend, appToken, appSecret string) (*Market, error) {
	game := b.Game
	id, found := mkmGames[game]
	if !found {
		return nil, fmt.Errorf("unsupported game %q", game)
	}
	mkm := Market{}
	mkm.inventory = mtgban.InventoryRecord{}
	mkm.client = cm.NewClient(appToken, appSecret)
	mkm.resolver.backend = b
	mkm.resolver.gameID = id
	mkm.resolver.printf = mkm.printf
	return &mkm, nil
}

// excludedCountries are the sellers Market keeps out of the main bucket for
// being based outside of the European Union and having too high shipping
// costs, as the alpha-2 code Cardmarket answers
// article.Seller.Address.Country with. sellerCountry
// cannot ask the API to exclude them server-side - confirmed exhaustively
// unable to carry more than one bare id, let alone a negation - so this is
// applied to every listing read back instead.
var excludedCountries = map[string]bool{
	"GB": true, // United Kingdom
	"CH": true, // Switzerland
	"NO": true, // Norway
	"IS": true, // Iceland
}

// mkmPowersellerCountries names the two countries whose Powerseller
// listings (isCommercial == 2 - confirmed directly against two real
// accounts: 1 reads "Professional", 2 reads "Powerseller" on Cardmarket's
// own seller pages) are also held under their own MarketNames bucket - see
// marketPowersellerName and queryOnePrinting. Keyed by the code an article
// answers its seller's country with, valued by the id a storefront link
// narrows to it by, so the bucket and its links cannot name different
// countries.
var mkmPowersellerCountries = map[string]cm.Country{
	"D":  cm.CountryGermany,
	"NL": cm.CountryNetherlands,
}

// isPowerseller reports whether an article qualifies for the
// marketPowersellerName bucket - already past acceptArticle's own gate
// (price, finish, condition, excludedCountries), so this only adds the
// Powerseller-and-country check on top.
func isPowerseller(article cm.Article) bool {
	_, found := mkmPowersellerCountries[article.Seller.Address.Country]
	return article.Seller.IsCommercial == 2 && found
}

// withPowersellers narrows a link to the sellers marketPowersellerName
// holds, so the link beside one of its prices opens on them rather than on
// a cheaper seller the bucket turned away.
func withPowersellers(opt cm.URLOption) cm.URLOption {
	opt.SellerTypes = []cm.UserType{cm.UserTypePowerseller}
	opt.SellerCountries = slices.Collect(maps.Values(mkmPowersellerCountries))
	return opt
}

// isUKSeller reports whether an article belongs in the marketUKName bucket,
// and so never in the main one.
func isUKSeller(article cm.Article) bool {
	return article.Seller.Address.Country == "GB"
}

// ukPrice is a UK listing's price in dollars, from the pounds Cardmarket
// quotes it in, or from its euros where it quotes none.
func (mkm *Market) ukPrice(article cm.Article) float64 {
	mkm.ukListings++
	for _, price := range article.Prices {
		if price.CurrencyCode == "GBP" && price.Price > 0 {
			return price.Price * mkm.gbpRate
		}
	}
	if mkm.ukNoGBP == nil {
		mkm.ukNoGBP = map[string]int{}
	}
	mkm.ukNoGBP[article.CurrencyCode]++
	return article.Price * mkm.exchangeRate
}

// withUKSellers narrows a link to the sellers marketUKName holds.
func withUKSellers(opt cm.URLOption) cm.URLOption {
	opt.SellerCountries = []cm.Country{cm.CountryUnitedKingdom}
	return opt
}

// mkmCondition maps Cardmarket's seven-grade condition scale onto mtgban's
// five (MT/NM > NM, EX > SP, GD > MP, LP/PL > HP, PO > PO): five buckets
// cannot hold seven without folding somewhere, and folding at the ends
// leaves the three grades this scraper actually chases - NM, SP, MP -
// each with a row of their own. In practice the article filter's own
// minCondition floor (see queryOnePrinting) already excludes LP, PL and PO
// server-side, so the last two rows rarely see a listing at all.
var mkmCondition = map[cm.Condition]mtgban.Condition{
	cm.ConditionMint:        mtgban.NM,
	cm.ConditionNearMint:    mtgban.NM,
	cm.ConditionExcellent:   mtgban.SP,
	cm.ConditionGood:        mtgban.MP,
	cm.ConditionLightPlayed: mtgban.HP,
	cm.ConditionPlayed:      mtgban.HP,
	cm.ConditionPoor:        mtgban.PO,
}

// marketFinishParam names the server-side filter parameter and its
// article-level flag for the games whose second price column is a real
// second printing, single-axis - one param fully describes the alternate
// printing. Not present for a game's gameID: either the resolver never hands
// Market a distinct cardIDFoil for it (One Piece and Flesh and Blood sell
// each treatment as its own product, so the two ids are always the same
// one - see queryPrintings), or the game crosses more than one axis and is
// handled on its own (Pokemon - see queryPokemonPrintings and
// pokemonFinishPlan; Cardmarket exposes isFirstEd and isReverseHolo as
// independent flags, and a single param cannot name a query that needs
// both).
//
// isFoil's own documentation names only Magic and Pokemon (deprecated), but
// that is about the request-side filter, a separate question from whether
// the response's own article.IsFoil is populated for other games. It is,
// confirmed directly for Lorcana and Riftbound: a spread sample of thirty
// products (fifteen each) showed products selling nothing but foil copies
// at a clear premium (e.g. a Riftbound rare at $15-$1000, a Lorcana one at
// $35-$1174, versus $0.02-$0.03 commons), and products mixing a handful of
// foil listings into a mostly-plain one with the foil listings priced
// distinctly above the plain floor - exactly the shape cardID/cardIDFoil
// being the nonfoil/foil match of the same product predicts, not noise. The
// request-side isFoil param may or may not narrow the result set for these
// two (not separately verified, and not load-bearing either way - see
// queryOnePrinting on why a filter is never trusted without the client-side
// check below).
var marketFinishParam = map[cm.Game]string{
	cm.GameMagic:     "isFoil",
	cm.GameYuGiOh:    "isFirstEd",
	cm.GameLorcana:   "isFoil",
	cm.GameRiftbound: "isFoil",
}

// articleFlagValue reads one article's own boolean for a Cardmarket finish
// parameter - a fixed, game-agnostic name (there are only three: isFoil,
// isFirstEd, isReverseHolo), unlike marketFinishParam's per-game single
// choice of which one applies at all.
func articleFlagValue(param string, article *cm.Article) bool {
	switch param {
	case "isFoil":
		return article.IsFoil
	case "isFirstEd":
		return article.IsFirstEd
	case "isReverseHolo":
		return article.IsReverseHolo
	}
	return false
}

// marketLanguages holds the two languages the datastore and the marketplace
// do not spell the same way. They agree on the other nine, so those are
// cm.LanguageFromName's business rather than a table's; these two differ
// only in word order, which no case-insensitive lookup will bridge.
var marketLanguages = map[string]cm.Language{
	"Chinese Simplified":  cm.LanguageSimplifiedChinese,
	"Chinese Traditional": cm.LanguageTraditionalChinese,
}

// marketLanguage maps a card's own Language field onto Cardmarket's
// idLanguage, defaulting to English for anything without a clean match -
// mtgban's fictional languages (Phyrexian, Quenya), the handful it carries
// that Cardmarket's table does not (Polish), or a plain missing field. This
// is safe to trust directly: the catalog being queried is already listing-
// shaped, one card at a time by its own resolved uuid, so there is no
// print-vs-listing mismatch to guard against the way there would be if a
// language were being read off a Cardmarket response instead.
//
// TestMarketLanguage pins every language the delegation covers, so a rename
// on the library's side fails a test rather than quietly pricing in English.
func marketLanguage(language string) cm.Language {
	if id, found := marketLanguages[language]; found {
		return id
	}
	if id := cm.LanguageFromName(language); id != 0 {
		return id
	}
	return cm.LanguageEnglish
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (mkm *Market) Load(ctx context.Context) error {
	err := mkm.checkCatalog()
	if err != nil {
		return err
	}

	rates, err := mtgban.GetExchangeRates(ctx)
	if err != nil {
		return err
	}
	if rates["eur"] == 0 || rates["gbp"] == 0 {
		return errors.New("no EUR or GBP exchange rate in response")
	}
	mkm.exchangeRate, mkm.gbpRate = rates["eur"], rates["gbp"]

	var candidates map[string]bool
	if _, filtered := marketFilterParams[mkm.gameID]; filtered {
		switch {
		case mkm.banPriceKey != "":
			snap, err := loadBanSnapshot(ctx, mkm.backend, mkm.banPriceKey)
			if err != nil {
				return fmt.Errorf("loading the price snapshot to pre-filter this catalog: %w", err)
			}
			candidates = marketCandidates(mkm.backend, mkm.gameID, snap)
			mkm.printf("Restricting to %d of this game's uuids, from the price snapshot", len(candidates))
		case marketFilterRequired[mkm.gameID]:
			return fmt.Errorf("%s needs a pre-filtered candidate set to fit its scrape budget, and %s is not set", mkm.backend.Game, SecretBanKey)
		default:
			mkm.printf("%s not set - running %s unfiltered rather than pre-filtered", SecretBanKey, mkm.backend.Game)
		}
	}

	return mkm.walkCatalog(ctx, candidates)
}

// walkCatalog prices every product of the id map, and of the product list
// beside it, expansion by expansion, resolving each as Index does (see
// resolver.priceExpansion). What differs is what happens once a product
// resolves: Index reads its price off the published guide, this asks the
// product's own live listings.
func (mkm *Market) walkCatalog(ctx context.Context, candidates map[string]bool) error {
	list, err := cm.DownloadProductListSingles(ctx, mkm.gameID)
	if err != nil {
		return err
	}
	products := mergeList(mkm.gameID, mkm.catalog, list, mkm.printf)
	items, byExpansion := mkm.expansions(products)
	mkm.printf("Parsing %d expansion ids from the id map", len(items))

	// A cancellable copy of ctx: the worker below cancels it the moment the
	// failsafe trips, which is what actually stops the walk from dispatching
	// further expansions - returning an error from one worker call would
	// otherwise just be logged, not treated as a reason to stop.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var stopped error

	total := len(items)
	var processed int
	walked, refused, noSet := mkm.collectPrices(ctx, items, func(ctx context.Context, exp cm.Expansion, channel chan<- responseChan) error {
		processed++
		err := mkm.walkExpansion(ctx, exp, byExpansion[exp.IDExpansion], products, candidates, channel, processed, total)
		if errors.Is(err, errTooManyBounces) {
			stopped = err
			cancel()
		}
		return err
	})
	if stopped != nil {
		return stopped
	}

	mkm.printf("Walked %d products, %d of which named no printing of ours", walked, refused)
	if noSet > 0 {
		mkm.printf("%d of those sat on a shelf naming no set of ours", noSet)
	}
	mkm.printf("Total number of requests: %d", mkm.client.RequestNo())
	mkm.printf("Total number of prices found: %d", len(mkm.inventory))
	mkm.printf("Read %d UK listings, those with no GBP price by the currency they quote: %v", mkm.ukListings, mkm.ukNoGBP)
	mkm.inventoryDate = time.Now()
	return nil
}

// collectPrices runs worker over every expansion and adds what it produces
// straight to the inventory - unlike Index's own collectPrices, nothing is
// held back to arbitrate between an id-resolved price and a named one,
// because nothing here competes for one printing's one price the way the
// price guide's columns do: every listing this scraper adds is one
// seller's own, so two products both naming a printing ordinarily means two
// sellers' worth of prices for it. AddStrict keeps both only while they
// actually disagree on seller, condition or price; when two products'
// cheapest listing for a condition lands on the very same seller at the
// very same price - plausible when Cardmarket's own catalog has split one
// physical product across two ids - it drops the second (ErrDuplicateEntry,
// silently ignored below). Twin products are still caught before ever
// reaching this, at the resolution step in walkExpansion, so as not to
// query the same live listings twice.
//
// Sequential by construction (concurrency 1, not a configurable field):
// the API tolerates almost no in-flight parallelism per token, so pooling
// workers the way Sealed does would only manufacture 429s here.
func (mkm *Market) collectPrices(ctx context.Context, items []cm.Expansion, worker func(context.Context, cm.Expansion, chan<- responseChan) error) (walked, refused, noSet int) {
	fedBy := map[string]int{}
	shared := map[string]bool{}
	mtgban.WorkerPool(ctx, 1, items, worker, func(result responseChan) {
		if result.tally {
			walked += result.walked
			refused += result.refused
			noSet += result.noSet
			return
		}
		id, seen := fedBy[result.cardID]
		if !seen {
			fedBy[result.cardID] = result.ogID
		} else if id != result.ogID {
			shared[result.cardID] = true
		}
		err := mkm.inventory.AddStrict(result.cardID, &result.entry)
		if err != nil && !errors.Is(err, mtgban.ErrDuplicateEntry) {
			mkm.printf("%d - %s", result.ogID, err.Error())
		}
	}, mkm.printf)

	// Each product counts only its own copies, so a card two products price
	// has no full count
	for cardID := range shared {
		for i := range mkm.inventory[cardID] {
			mkm.inventory[cardID][i].Available = 0
		}
	}
	return walked, refused, noSet
}

// walkExpansion prices every product of one expansion through
// queryPrintings' live calls, skipping a product the offline pre-filter
// (candidates) leaves out.
func (mkm *Market) walkExpansion(ctx context.Context, exp cm.Expansion, ids []int, products map[int]cm.CatalogProduct, candidates map[string]bool, channel chan<- responseChan, index, total int) error {
	mkm.printf("Processing %s (%d) [%d/%d]", exp.Name, exp.IDExpansion, index, total)

	var skipped, priced int
	tally, err := mkm.priceExpansion(exp, ids, products, func(r *resolved) error {
		if !mkm.marketCandidateHit(candidates, r.cardID, r.cardIDFoil) {
			skipped++
			return nil
		}
		err := mkm.queryPrintings(ctx, channel, r.product, r.cardID, r.cardIDFoil, r.byName)
		if err != nil {
			return err
		}
		priced++
		// The product is priced already; a copy failing is its own error
		err = mkm.queryLanguageCopies(ctx, channel, r.product, r.cardID, r.cardIDFoil, r.byName)
		if errors.Is(err, errTooManyBounces) {
			return err
		}
		if err != nil {
			mkm.printf("product id %d language copy returned %s", r.product.IDProduct, err)
		}
		return nil
	})
	if err != nil {
		return err
	}

	if skipped > 0 {
		mkm.printf("%s: %d of %d products skipped, outside the pre-filter's candidates", exp.Name, skipped, len(ids))
	}
	// Unconditional, unlike the lines above: those only appear when there is
	// something to explain, so an edition with nothing skipped or refused
	// would otherwise end its walk in silence - indistinguishable in the
	// log from one that priced nothing at all. This is the one line every
	// edition gets, so "Processing X" is always followed by what happened
	// to it.
	mkm.printf("%s: priced %d/%d products", exp.Name, priced, len(ids))
	channel <- tally
	return nil
}

// marketMaxPages caps how many pages of a product's listings queryOnePrinting
// reads chasing NM, SP and MP: Content-Range says the true total up front,
// so this only ever matters for a product with far more listings than any
// real one carries.
const marketMaxPages = 20

// marketPowersellerExtraPages is how many pages past the point the main
// bucket's NM/SP/MP are all held queryOnePrinting keeps going, chasing at
// least one Powerseller listing before giving up on this product entirely -
// see shouldStopPaging. Bounded rather than open-ended: gating the stop on
// full Powerseller completeness would mean every product with no
// qualifying seller (most of them) pages all the way to Content-Range
// coverage instead of stopping early, which is exactly the budget this
// scraper is built around not spending. A few extra pages is a fixed,
// small cost paid once per product; unbounded completeness-chasing is not.
const marketPowersellerExtraPages = 4

// shouldStopPaging decides whether queryOnePrinting's page loop can stop
// once the main bucket's own NM/SP/MP are all held. mainSatisfiedAt is the
// page index that first became true on, or -1 if it has not yet. Stops
// immediately once a Powerseller listing has been found (nothing more to
// chase), or once marketPowersellerExtraPages have been spent looking
// without finding one - whichever comes first; the two other stopping
// conditions in queryOnePrinting (an empty page, Content-Range coverage)
// apply independently of this one and are not this function's concern.
func shouldStopPaging(mainDone bool, mainSatisfiedAt, page int, foundPowerseller bool) bool {
	if !mainDone {
		return false
	}
	return foundPowerseller || page-mainSatisfiedAt >= marketPowersellerExtraPages
}

// marketLoneFlag reports the value of param the first query asks for: false
// when a product's two ids name two printings, and otherwise the one
// printing's own - a foil sold in a foil alone, a Yu-Gi-Oh card made only
// in 1st Edition.
//
// A printing with both finishes answers the two ids apart, and its plain
// listings are the ones the first query wants. One sold foil alone answers
// both ids with itself, and the query below returns right after the first
// one for exactly that reason - so asking that product for its non-foil
// listings is the only question it is ever asked, and acceptArticle holds
// every article to the flags being queried, so every listing it has is
// thrown away and the printing prices at nothing. Lorcana's Enchanted cards
// are the largest group of these, some EUR 67k of Cardmarket's own catalog.
//
// Etched counts as foil here: the datastore keeps it as a finish of its own
// with Foil false, and Cardmarket has no etched at all - it files those
// listings under isFoil like any other foil, confirmed against the live
// Articles of four etched-only products.
//
// A 1st Edition printing asks for its flag too, rather than any listing:
// the unflagged copies of an older set are the Unlimited run the datastore
// does not carry, and are priced below it - see the README.
func marketLoneFlag(b *matcher.Backend, param, cardID, cardIDFoil string) bool {
	if cardIDFoil != "" && cardIDFoil != cardID {
		return false
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		return false
	}
	switch param {
	case "isFoil":
		return co.Foil || co.Etched
	case "isFirstEd":
		return co.Finish == matcher.FinishSlug(matcher.Run1stEdition)
	}
	return false
}

// queryPrintings prices the printing(s) one product resolved to, from the
// product's own live listings: cardID alone for a game that sells each
// treatment as its own product, or when the resolver found no separate
// printing to split cardIDFoil from it; both, queried separately, for the
// games whose second column is a genuine second printing and whose
// distinguishing signal this scraper actually knows - see marketFinishParam.
// A game not in marketFinishParam at all would leave cardIDFoil unpriced
// here rather than guessed at from an unfiltered, unverified mix of
// listings; every game the resolver ever hands a distinct cardIDFoil for
// (Magic, YuGiOh, Lorcana, Riftbound) currently has one. Pokemon crosses
// two axes rather than one and is handled entirely on its own - see
// queryPokemonPrintings.
func (mkm *Market) queryPrintings(ctx context.Context, channel chan<- responseChan, product *cm.Product, cardID, cardIDFoil string, byName bool) error {
	if mkm.gameID == cm.GamePokemon {
		return mkm.queryPokemonPrintings(ctx, channel, product, cardID, byName)
	}

	finish, verified := marketFinishParam[mkm.gameID]
	var baseFlags map[string]bool
	if verified {
		baseFlags = map[string]bool{finish: marketLoneFlag(mkm.backend, finish, cardID, cardIDFoil)}
	}
	err := mkm.queryOnePrinting(ctx, channel, product, cardID, byName, baseFlags)
	if err != nil {
		return err
	}
	if cardIDFoil == "" || cardIDFoil == cardID {
		return nil
	}
	if !verified {
		mkm.printf("id %d: %s has a second printing (%s) this scraper does not price yet", product.IDProduct, cardID, cardIDFoil)
		return nil
	}
	return mkm.queryOnePrinting(ctx, channel, product, cardIDFoil, byName, map[string]bool{finish: true})
}

// queryLanguageCopies prices the printings in another language a product
// also names, from its listings in that language: a Secret Lair Japanese
// copy shares its original's product, and Cardmarket sells both under it.
func (mkm *Market) queryLanguageCopies(ctx context.Context, channel chan<- responseChan, product *cm.Product, cardID, cardIDFoil string, byName bool) error {
	for _, pair := range languageCopies(mkm.backend, product.IDProduct, cardID, cardIDFoil) {
		err := mkm.queryPrintings(ctx, channel, product, pair[0], pair[1], byName)
		if err != nil {
			return err
		}
	}
	return nil
}

// languageCopies answers the printings in another language that carry
// productID at the same set and number, as the uuids of the finishes cardID
// and cardIDFoil resolved to. A language offering two uuids for one finish
// is left out, as is a printing at another number: an id upstream gave to
// more than one card names neither. So is a language the listings filter
// cannot name.
func languageCopies(b *matcher.Backend, productID int, cardID, cardIDFoil string) [][2]string {
	co, err := b.GetUUID(cardID)
	if err != nil {
		return nil
	}
	foilFinish := co.Finish
	if cardIDFoil != "" {
		foil, err := b.GetUUID(cardIDFoil)
		if err == nil {
			foilFinish = foil.Finish
		}
	}
	ids, err := b.SearchEquals(co.Name)
	if err != nil {
		return nil
	}

	pid := strconv.Itoa(productID)
	finishes := []string{co.Finish, foilFinish}
	byLanguage := map[string][2]map[string]bool{}
	for _, id := range ids {
		cp, err := b.GetUUID(id)
		if err != nil || cp.SetCode != co.SetCode || cp.Language == co.Language || cp.PlainNumber != co.PlainNumber {
			continue
		}
		if cp.Identifiers["mcmId"] != pid && cp.Identifiers["mcmEtchedId"] != pid {
			continue
		}
		// A language the listings filter cannot name would be priced in English.
		if cp.Language != "English" && marketLanguage(cp.Language) == cm.LanguageEnglish {
			continue
		}
		sets, found := byLanguage[cp.Language]
		if !found {
			sets = [2]map[string]bool{{}, {}}
			byLanguage[cp.Language] = sets
		}
		for i, finish := range finishes {
			uuid := cp.FoilUUIDs[finish]
			if uuid != "" {
				sets[i][uuid] = true
			}
		}
	}

	var copies [][2]string
	for _, sets := range byLanguage {
		var pair [2]string
		ambiguous := false
		for i := range sets {
			if len(sets[i]) > 1 {
				ambiguous = true
			}
			for uuid := range sets[i] {
				pair[i] = uuid
			}
		}
		if pair[0] == "" {
			pair[0] = pair[1]
		}
		if !ambiguous && pair[0] != "" {
			copies = append(copies, pair)
		}
	}
	sort.Slice(copies, func(i, j int) bool { return copies[i][0] < copies[j][0] })
	return copies
}

// queryPokemonPrintings prices every printing pokemonFinishPlan resolved for
// cardID, one live query per occupied Cardmarket cell - see pokemonFinishPlan
// on why this cannot be the plain cardID/cardIDFoil pair every other game
// uses.
func (mkm *Market) queryPokemonPrintings(ctx context.Context, channel chan<- responseChan, product *cm.Product, cardID string, byName bool) error {
	for _, target := range pokemonFinishPlan(mkm.backend, cardID) {
		flags := map[string]bool{"isFirstEd": target.isFirstEd, "isReverseHolo": target.isReverseHolo}
		if err := mkm.queryOnePrinting(ctx, channel, product, target.cardID, byName, flags); err != nil {
			return err
		}
	}
	return nil
}

// marketCandidateHit reports whether any of a product's priceable uuids
// clears the pre-filter. Every other game resolves to at most the plain
// cardID/cardIDFoil pair, but Pokemon can resolve to more (see
// pokemonFinishPlan), so its own full finish plan is asked rather than just
// the two - a candidate hiding behind a third or fourth uuid must not read
// as skipped.
func (mkm *Market) marketCandidateHit(candidates map[string]bool, cardID, cardIDFoil string) bool {
	if candidates == nil {
		return true
	}
	if candidates[cardID] || candidates[cardIDFoil] {
		return true
	}
	if mkm.gameID == cm.GamePokemon {
		for _, target := range pokemonFinishPlan(mkm.backend, cardID) {
			if candidates[target.cardID] {
				return true
			}
		}
	}
	return false
}

// inkRe finds the whole words saying a card was inked, in English and Dutch.
// Read inside words, "ink" is also German "inkl.", "links" and "pink".
var inkRe = regexp.MustCompile(`(?i)(?:^|\PL)(?:ink|inks|inked|inky|inking|reinked|ink(?:spot|stain|mark|dot)s?|inkstained|inkt|inktvlek(?:je|jes|ken)?)(?:\PL|$)`)

// acceptArticle reports whether one listing is valid to price at all -
// priced, from a seller who is not on vacation, matching every finish flag
// actually being queried, and a recognised condition - and which of
// mtgban's five conditions it counts as. A seller in excludedCountries is
// refused, except the United Kingdom's, which have a bucket of their own
// (see isUKSeller). It does not compare against any
// held price: that happens separately, once per bucket that holds its own
// cheapest-so-far (see isCheaper), so a listing that is not the single
// global cheapest can still be the cheapest one that also qualifies for a
// narrower bucket like marketPowersellerName - sharing one held map across
// both would silently starve the narrower one of every listing that is not
// also the overall cheapest.
//
// flags names, for each Cardmarket parameter this query cares about, the
// value every accepted article's own flag must equal - a game with no
// finish signal to verify (or a request with none, like Pokemon's own
// (false, false) cell) passes an empty or nil map, which accepts regardless
// of finish rather than trusting a filter that is documented to fail open
// on a game or value it does not apply to.
func acceptArticle(flags map[string]bool, article cm.Article) (mtgban.Condition, bool) {
	if article.Price == 0 {
		return "", false
	}
	if article.Seller.OnVacation {
		return "", false
	}
	if excludedCountries[article.Seller.Address.Country] && !isUKSeller(article) {
		return "", false
	}
	if inkRe.MatchString(article.Comments) {
		return "", false
	}
	for param, want := range flags {
		if articleFlagValue(param, &article) != want {
			return "", false
		}
	}
	cond, known := mkmCondition[article.Condition]
	if !known {
		return "", false
	}
	return cond, true
}

// isCheaper reports whether price is a new cheapest for cond in held -
// either nothing is held there yet, or price genuinely beats what is.
// held is one bucket's own record of the cheapest price accepted so far
// per condition, across every product and page scanned; queryOnePrinting
// keeps a separate held map per bucket precisely so this comparison never
// crosses between them.
//
// Listings come back in a rough price order, not a strictly monotonic
// one: replayed against a real page of results (see
// market_replay_test.go), a heavily bulk-priced product carried runs like
// 0.02, 0.02, 0.03, 0.03, 0.02, ... - the same handful of cent-level
// prices repeating out of order rather than climbing. Comparing against
// the held price instead of trusting the first acceptable listing catches
// that without costing an extra request: the page is scanned in full
// either way.
func isCheaper(held map[mtgban.Condition]float64, cond mtgban.Condition, price float64) bool {
	current, found := held[cond]
	return !found || price < current
}

// queryOnePrinting prices one printing from one product's live listings,
// holding the cheapest price per condition from a seller outside
// excludedCountries (see acceptArticle on why "cheapest", not "first", is
// the one actually held), and stopping once NM, SP and MP are all held: it
// is fine to miss HP and PO chasing them deeper, and the article filter's
// own minCondition floor already excludes both server-side in the common
// case. Nothing is sent to channel until the scan itself is done, so a
// cheaper listing for a condition found on an earlier page can still
// replace it before anything is reported.
//
// flags, for each Cardmarket parameter set true, is also sent to the
// server as a request-side filter - but never trusted alone: Cardmarket's
// filters fail open on a value or a game they do not apply to, silently
// answering the unfiltered list rather than an error, so every listing is
// also checked against the printing actually being priced through its own
// article-level flags before being accepted (see acceptArticle). A flag set
// false is never sent - Cardmarket's own behavior for an explicit false was
// never tested, only omitting the parameter - and is still verified
// accept-side.
func (mkm *Market) queryOnePrinting(ctx context.Context, channel chan<- responseChan, product *cm.Product, cardID string, byName bool, flags map[string]bool) error {
	co, err := mkm.backend.GetUUID(cardID)
	if err != nil {
		return err
	}

	// Read once and used twice on purpose: the listings are filtered to
	// the language this printing is in, so the link beside the price has
	// to prefer the same one. Bound here, the two cannot drift.
	language := marketLanguage(co.Language)
	query := defaultArticleFilter
	query.Language = language
	for param, want := range flags {
		if !want {
			continue
		}
		switch param {
		case "isFoil":
			query.Foil = cm.Only
		case "isFirstEd":
			query.FirstEd = cm.Only
		case "isReverseHolo":
			query.ReverseHolo = cm.Only
		}
	}

	held := map[mtgban.Condition]float64{}
	entries := map[mtgban.Condition]responseChan{}
	heldPS := map[mtgban.Condition]float64{}
	entriesPS := map[mtgban.Condition]responseChan{}
	available := map[mtgban.Condition]int{}
	availablePS := map[mtgban.Condition]int{}
	heldUK := map[mtgban.Condition]float64{}
	entriesUK := map[mtgban.Condition]responseChan{}
	availableUK := map[mtgban.Condition]int{}
	complete := false
	mainSatisfiedAt := -1
	for page := 0; page < marketMaxPages; page++ {
		articles, total, capped, err := mkm.client.Articles(ctx, product.IDProduct, query, page, cm.MaxEntities)
		if err != nil {
			if mkm.bounce() {
				return fmt.Errorf("%w (%d in a row, last: %v)", errTooManyBounces, mkm.bounced, err)
			}
			return err
		}
		mkm.bounced = 0

		for _, article := range articles {
			cond, ok := acceptArticle(flags, article)
			if !ok {
				continue
			}
			isUK := isUKSeller(article)
			var priceUK float64
			if isUK {
				priceUK = mkm.ukPrice(article)
				availableUK[cond] += article.Count
			} else {
				available[cond] += article.Count
			}
			if isPowerseller(article) {
				availablePS[cond] += article.Count
			}

			opt := cm.URLOption{
				Foil:        onlyIf(article.IsFoil),
				FirstEd:     onlyIf(article.IsFirstEd),
				ReverseHolo: onlyIf(article.IsReverseHolo),
				Signed:      cm.None,
				Altered:     cm.None,
				Language:    language,
				Affiliate:   mkm.affiliate,
			}
			link := cm.BuildURL(mkm.gameID, article.IDProduct, opt)
			customFields := map[string]string{
				"SubSellerName": article.Seller.Username,
				"SubSellerGeo":  article.Seller.Address.Country,
			}

			if !isUK && isCheaper(held, cond, article.Price) {
				held[cond] = article.Price
				entries[cond] = responseChan{
					ogID:    product.IDProduct,
					product: product,
					cardID:  cardID,
					byName:  byName,
					entry: mtgban.InventoryEntry{
						Conditions:   cond,
						Price:        article.Price * mkm.exchangeRate,
						Quantity:     article.Count,
						SellerName:   marketMainName,
						URL:          link,
						OriginalID:   fmt.Sprint(article.IDProduct),
						InstanceID:   fmt.Sprint(article.IDArticle),
						CustomFields: customFields,
					},
				}
			}

			if isPowerseller(article) && isCheaper(heldPS, cond, article.Price) {
				heldPS[cond] = article.Price
				entriesPS[cond] = responseChan{
					ogID:    product.IDProduct,
					product: product,
					cardID:  cardID,
					byName:  byName,
					entry: mtgban.InventoryEntry{
						Conditions:   cond,
						Price:        article.Price * mkm.exchangeRate,
						Quantity:     article.Count,
						SellerName:   marketPowersellerName,
						URL:          cm.BuildURL(mkm.gameID, article.IDProduct, withPowersellers(opt)),
						OriginalID:   fmt.Sprint(article.IDProduct),
						InstanceID:   fmt.Sprint(article.IDArticle),
						CustomFields: customFields,
					},
				}
			}

			// Filled from the pages the other buckets read, never asking for more
			if isUK && isCheaper(heldUK, cond, priceUK) {
				heldUK[cond] = priceUK
				entriesUK[cond] = responseChan{
					ogID:    product.IDProduct,
					product: product,
					cardID:  cardID,
					byName:  byName,
					entry: mtgban.InventoryEntry{
						Conditions:   cond,
						Price:        priceUK,
						Quantity:     article.Count,
						SellerName:   marketUKName,
						URL:          cm.BuildURL(mkm.gameID, article.IDProduct, withUKSellers(opt)),
						OriginalID:   fmt.Sprint(article.IDProduct),
						InstanceID:   fmt.Sprint(article.IDArticle),
						CustomFields: customFields,
					},
				}
			}
		}

		mainDone := held[mtgban.NM] != 0 && held[mtgban.SP] != 0 && held[mtgban.MP] != 0
		if mainDone && mainSatisfiedAt == -1 {
			mainSatisfiedAt = page
		}
		// A capped range ends at Cardmarket's 1000, not at the last listing
		if len(articles) == 0 || contentRangeCovered(page+1, cm.MaxEntities, total) {
			complete = !capped
			break
		}
		if shouldStopPaging(mainDone, mainSatisfiedAt, page, len(heldPS) > 0) {
			break
		}
	}

	// Copies are only counted in full when every listing was read
	for cond, out := range entries {
		if complete {
			out.entry.Available = available[cond]
		}
		channel <- out
	}
	for cond, out := range entriesPS {
		if complete {
			out.entry.Available = availablePS[cond]
		}
		channel <- out
	}
	for cond, out := range entriesUK {
		if complete {
			out.entry.Available = availableUK[cond]
		}
		channel <- out
	}
	return nil
}

// Inventory returns what Load collected. See mtgban.Seller.
func (mkm *Market) Inventory() mtgban.InventoryRecord {
	return mkm.inventory
}

// Info describes this scraper. See mtgban.Scraper.
func (mkm *Market) Info() (info mtgban.ScraperInfo) {
	info.Name = "Cardmarket"
	info.Shorthand = "MKM"
	info.Family = family
	info.CountryFlag = "EU"
	info.Currency, info.CurrencyRate = "EUR", mkm.exchangeRate
	info.InventoryTimestamp = &mkm.inventoryDate
	info.Game = mkm.backend.Game
	return
}

// marketMainName, marketPowersellerName and marketUKName are the sub-sellers
// Market splits its inventory into - see MarketNames. Every entry gets one of
// these as its SellerName, the same way cardtrader.Market's three
// storefronts do; the article's own username moves to
// CustomFields["SubSellerName"] instead.
const (
	marketMainName        = "Cardmarket"
	marketPowersellerName = "Cardmarket Powersellers"
	marketUKName          = "Cardmarket UK"
)

var marketName2Shorthand = map[string]string{
	marketMainName:        "MKM",
	marketPowersellerName: "MKMPS",
	marketUKName:          "MKMUK",
}

// MarketNames names the sub-sellers this market splits into. See
// mtgban.Market. Every product query holds a second, independent
// cheapest-per-condition view for marketPowersellerName alongside the main
// one - see queryOnePrinting and shouldStopPaging. Once the main view's
// NM/SP/MP are all held, the page loop spends up to
// marketPowersellerExtraPages more pages specifically chasing at least one
// Powerseller listing before giving up on this product - a bounded, paid-
// once cost, not a guarantee that a printing with genuinely no qualifying
// seller anywhere in its listings will ever be found; that product simply
// contributes nothing to this bucket, same as cardtrader.Market's
// Zero/1DR splits do for a product neither storefront carries.
//
// marketUKName holds the cheapest per condition among the United Kingdom
// sellers met on the pages read for the other two. No page is ever read for
// it, so a pricier UK listing further down goes unseen.
func (mkm *Market) MarketNames() []string {
	return []string{marketMainName, marketPowersellerName, marketUKName}
}

// InfoForScraper describes one of the sub-scrapers named above.
func (mkm *Market) InfoForScraper(name string) mtgban.ScraperInfo {
	info := mkm.Info()
	info.Name = name
	info.Shorthand = marketName2Shorthand[name]
	if name == marketUKName {
		info.CountryFlag = "GB"
		info.Currency, info.CurrencyRate = "GBP", mkm.gbpRate
	}
	return info
}
