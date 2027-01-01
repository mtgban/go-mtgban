package bazaarofmagic

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
	"github.com/mtgban/go-mtgban/mtgban"
)

// A direct crawl at two takes minutes and draws no 429; through the proxy
// pool, as production runs it, the same crawl takes hours.
const defaultConcurrency = 2

// creditMultiplier is what store credit pays over cash, by the store's own
// example of 5.00 euro or 6.50 in credit. The buylist lists the credit price:
// divided by this, its prices come out in whole cents, the highest whole euro.
const creditMultiplier = 1.3

// buyGrades is the store's published buy-in schedule: what each grade below
// NM pays as a share of the NM price.
var buyGrades = []struct {
	cond   mtgban.Condition
	factor float64
}{
	{mtgban.NM, 1},
	{mtgban.SP, 0.8},
	{mtgban.MP, 0.6},
	{mtgban.HP, 0.4},
}

// BazaarOfMagic prices Bazaar of Magic's singles, both what it sells and
// what it buys.
type BazaarOfMagic struct {
	logCallback    mtgban.LogCallbackFunc
	maxConcurrency int

	backend *matcher.Backend
	client  *http.Client
	rate    float64

	disableRetail  bool
	disableBuylist bool

	inventoryDate time.Time
	buylistDate   time.Time
	inventory     mtgban.InventoryRecord
	buylist       mtgban.BuylistRecord
}

// NewScraper returns a singles scraper for the datastore's game.
func NewScraper(b *matcher.Backend) (*BazaarOfMagic, error) {
	if singlesCategories[b.Game] == "" {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	bom := BazaarOfMagic{backend: b}
	bom.inventory = mtgban.InventoryRecord{}
	bom.buylist = mtgban.BuylistRecord{}
	bom.maxConcurrency = defaultConcurrency
	bom.client = newClient(nil, bom.printf)
	return &bom, nil
}

func (bom *BazaarOfMagic) printf(format string, a ...any) {
	if bom.logCallback != nil {
		bom.logCallback("[BM] "+format, a...)
	}
}

type entry struct {
	cardID string
	inv    *mtgban.InventoryEntry
	buy    *mtgban.BuylistEntry
	nmBuy  float64
}

// match reads one row and resolves it, logging what it cannot resolve.
func (bom *BazaarOfMagic) match(set storeSet, row storeRow) (string, *listing, bool) {
	read, fits := preprocess, accepts
	if bom.backend.Game == matcher.GameLorcana {
		read, fits = preprocessLorcana, acceptsLorcana
		set.Name = cmp.Or(lorcanaRefiled[row.ID], set.Name)
	}
	if bom.backend.Game == matcher.GameMagic {
		printing, found := printings[row.ID]
		if found {
			code, number, _ := strings.Cut(printing, " ")
			cardID, l, ok := bom.matchPrinting(row, code, number)
			if !ok {
				bom.printf("%s (%s) does not land at %s", row.Title, row.ID, printing)
			}
			return cardID, l, ok
		}
	}
	l, err := read(bom.backend, set, row.Title, row.Finish)
	if err != nil {
		return "", nil, false
	}
	cardID, err := bom.backend.Match(l.card)
	if bom.backend.Game == matcher.GameMagic && l.card.Language == "" {
		co, lookupErr := bom.backend.GetUUID(cardID)
		if err != nil || lookupErr != nil || !fits(bom.backend, set, l, co) {
			code, number := solePromo(bom.backend, set, l)
			if number != "" {
				promoID, promo, ok := bom.matchPrinting(row, code, number)
				if ok {
					return promoID, promo, true
				}
			}
		}
	}
	if errors.Is(err, matcher.ErrUnsupported) {
		return "", nil, false
	}
	if err != nil {
		// A foreign copy is priced only where the datastore holds that
		// language's printing.
		if l.card.Language != "" {
			return "", nil, false
		}
		bom.printf("%v", err)
		bom.printf("%q", l.card)
		bom.printf("%s ~ %s (%s)", row.Title, set.Name, set.Code)
		var alias *matcher.AliasingError
		if errors.As(err, &alias) {
			for _, probe := range alias.Probe() {
				co, _ := bom.backend.GetUUID(probe)
				bom.printf("- %s", co)
			}
		}
		return "", nil, false
	}
	co, err := bom.backend.GetUUID(cardID)
	if err != nil || !fits(bom.backend, set, l, co) {
		return "", nil, false
	}
	return cardID, l, true
}

// matchPrinting resolves a row to the printing it is known to be.
func (bom *BazaarOfMagic) matchPrinting(row storeRow, code, number string) (string, *listing, bool) {
	l, err := preprocess(bom.backend, storeSet{Code: code}, row.Title, row.Finish)
	if err != nil {
		return "", nil, false
	}
	set, err := bom.backend.GetSet(code)
	if err != nil {
		return "", nil, false
	}
	i := slices.IndexFunc(set.Cards, func(card matcher.Card) bool { return card.Number == number })
	if i < 0 {
		return "", nil, false
	}
	// The store calls the serialized Secret Lair cards foil, which they are not.
	if !set.Cards[i].HasFinish(matcher.FinishFoil) && !set.Cards[i].HasFinish(matcher.FinishEtched) {
		l.card.Foil = false
	}
	// A bare number answers another printing; the word reaches a serialized one.
	variation := number
	if set.Cards[i].HasPromoType(magic.PromoTypeSerialized) {
		variation += " Serialized"
	}
	l.card = &matcher.InputCard{
		Name: set.Cards[i].Name, Edition: set.Name, Variation: variation,
		Language: set.Cards[i].Language, Foil: l.card.Foil,
	}
	cardID, err := bom.backend.Match(l.card)
	if err != nil {
		return "", nil, false
	}
	co, err := bom.backend.GetUUID(cardID)
	if err != nil || co.SetCode != code || co.Number != number || l.card.Foil != (co.Foil || co.Etched) {
		return "", nil, false
	}
	return cardID, l, true
}

// priceRetail reads one row for sale.
func (bom *BazaarOfMagic) priceRetail(set storeSet, row storeRow) (entry, bool) {
	if row.Price <= 0 {
		return entry{}, false
	}
	cardID, l, ok := bom.match(set, row)
	if !ok {
		return entry{}, false
	}
	return entry{cardID: cardID, inv: &mtgban.InventoryEntry{
		Conditions: l.cond,
		Price:      row.Price * bom.rate,
		URL:        row.URL,
		OriginalID: row.ID,
	}}, true
}

func (bom *BazaarOfMagic) addRetail(e entry) {
	err := bom.inventory.Add(e.cardID, e.inv)
	if err != nil {
		bom.printf("%v", err)
	}
}

// scrapeCategory prices a game sold from one category, which is every one
// but Magic.
func (bom *BazaarOfMagic) scrapeCategory(ctx context.Context) error {
	groups, total, err := getGroups(ctx, bom.client, singlesCategories[bom.backend.Game])
	if err != nil {
		return fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err)
	}
	var read int
	for _, group := range groups {
		read += len(group.Listings)
		for _, row := range group.Listings {
			e, ok := bom.priceRetail(group.storeSet, row)
			if ok {
				bom.addRetail(e)
			}
		}
	}
	bom.printf("Read %d of %d listings in %d sets", read, total, len(groups))
	bom.inventoryDate = time.Now()
	return nil
}

func (bom *BazaarOfMagic) scrapeRetail(ctx context.Context, sets []storeSet) {
	lost := mtgban.WorkerPool(ctx, bom.maxConcurrency, sets,
		func(ctx context.Context, set storeSet, results chan<- entry) error {
			rows, err := getListings(ctx, bom.client, singlesURL, singlesQuery(set.Code))
			for _, row := range rows {
				e, ok := bom.priceRetail(set, row)
				if ok {
					results <- e
				}
			}
			return err
		},
		bom.addRetail,
		bom.printf,
	)
	if lost > 0 {
		bom.printf("Lost %d of %d retail sets", lost, len(sets))
	}
	bom.inventoryDate = time.Now()
}

func (bom *BazaarOfMagic) scrapeBuylist(ctx context.Context, sets []storeSet) {
	lost := mtgban.WorkerPool(ctx, bom.maxConcurrency, sets,
		func(ctx context.Context, set storeSet, results chan<- entry) error {
			rows, err := getListings(ctx, bom.client, buylistURL, buylistQuery(set.Code))
			for _, row := range rows {
				if row.Price <= 0 {
					continue
				}
				cardID, l, ok := bom.match(set, row)
				if !ok || l.cond != mtgban.NM {
					continue
				}
				// The store sets its cash prices in whole cents.
				cash := math.Round(row.Price/creditMultiplier*100) / 100
				for _, grade := range buyGrades {
					results <- entry{cardID: cardID, nmBuy: cash * bom.rate, buy: &mtgban.BuylistEntry{
						Conditions: grade.cond,
						BuyPrice:   cash * grade.factor * bom.rate,
						URL:        row.URL,
						OriginalID: row.ID,
					}}
				}
			}
			return err
		},
		func(e entry) {
			var sellPrice float64
			for _, inv := range bom.inventory[e.cardID] {
				if inv.Conditions == mtgban.NM {
					sellPrice = inv.Price
					break
				}
			}
			// Every grade carries the NM ratio, as the schedule is fixed.
			if sellPrice > 0 {
				e.buy.PriceRatio = e.nmBuy / sellPrice * 100
			}
			err := bom.buylist.Add(e.cardID, e.buy)
			if err != nil {
				bom.printf("%v", err)
			}
		},
		bom.printf,
	)
	if lost > 0 {
		bom.printf("Lost %d of %d buylist sets", lost, len(sets))
	}
	bom.buylistDate = time.Now()
}

// SetConfig applies options after the scraper was built. See
// mtgban.ScraperConfig.
func (bom *BazaarOfMagic) SetConfig(opt mtgban.ScraperOptions) {
	bom.disableRetail = opt.DisableRetail
	bom.disableBuylist = opt.DisableBuylist
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (bom *BazaarOfMagic) Load(ctx context.Context) error {
	rate, err := mtgban.GetExchangeRate(ctx, "EUR")
	if err != nil {
		return err
	}
	bom.rate = rate

	if bom.backend.Game != matcher.GameMagic {
		if bom.disableRetail {
			return nil
		}
		return bom.scrapeCategory(ctx)
	}

	sets, err := getSets(ctx, bom.client)
	if err != nil {
		return err
	}
	bom.printf("Found %d sets", len(sets))

	if !bom.disableRetail {
		bom.scrapeRetail(ctx, sets)
	}
	if !bom.disableBuylist {
		bom.scrapeBuylist(ctx, sets)
	}
	return ctx.Err()
}

// Inventory returns what Load collected. See mtgban.Seller.
func (bom *BazaarOfMagic) Inventory() mtgban.InventoryRecord {
	return bom.inventory
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (bom *BazaarOfMagic) Buylist() mtgban.BuylistRecord {
	return bom.buylist
}

// Info describes this scraper. See mtgban.Scraper.
func (bom *BazaarOfMagic) Info() (info mtgban.ScraperInfo) {
	info.Name = "Bazaar of Magic"
	info.Shorthand = "BM"
	info.Family = "BM"
	info.CountryFlag = "EU"
	info.Currency, info.CurrencyRate = "EUR", bom.rate
	info.DomesticOnly = true
	info.InventoryTimestamp = &bom.inventoryDate
	info.BuylistTimestamp = &bom.buylistDate
	info.CreditMultiplier = creditMultiplier
	// The listings show a price but no stock count.
	info.NoQuantityInventory = true
	info.Game = bom.backend.Game
	return
}
