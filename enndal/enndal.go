// Package enndal scrapes ENNDAL GAMES' store and buylist.
package enndal

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/hashicorp/go-retryablehttp"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

const defaultConcurrency = 2

// Enndal prices what ENNDAL GAMES sells and buys.
type Enndal struct {
	logCallback    mtgban.LogCallbackFunc
	maxConcurrency int

	disableRetail  bool
	disableBuylist bool

	backend *matcher.Backend

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord

	buylistDate time.Time
	buylist     mtgban.BuylistRecord

	storeClient   *http.Client
	buylistClient *http.Client
}

// NewScraper returns a scraper matching against b.
func NewScraper(b *matcher.Backend) *Enndal {
	en := Enndal{backend: b}
	en.inventory = mtgban.InventoryRecord{}
	en.buylist = mtgban.BuylistRecord{}
	en.storeClient = mtgban.NewHTTPClient()
	// The buylist's 429s come back to paced, which waits far longer than the
	// client's own retries would.
	en.buylistClient = mtgban.NewHTTPClient(
		mtgban.WithHTTPRetries(0),
		mtgban.WithHTTPErrorHandler(retryablehttp.PassthroughErrorHandler),
		mtgban.WithHTTPTransport(func(rt http.RoundTripper) http.RoundTripper {
			return userAgentTransport{base: rt}
		}))
	en.maxConcurrency = defaultConcurrency
	return &en
}

func (en *Enndal) printf(format string, a ...any) {
	if en.logCallback != nil {
		en.logCallback("[ENN] "+format, a...)
	}
}

// enndalCondition reads the store's grades. MT, near perfect, is NM.
func enndalCondition(s string) (mtgban.Condition, error) {
	switch s {
	case "MT", "NM":
		return mtgban.NM, nil
	case "EX":
		return mtgban.SP, nil
	case "VG":
		return mtgban.MP, nil
	case "PR":
		return mtgban.HP, nil
	}
	return "", fmt.Errorf("%w: %q", mtgban.ErrInvalidCondition, s)
}

// SetConfig applies options after the scraper was built. See
// mtgban.ScraperConfig.
func (en *Enndal) SetConfig(opt mtgban.ScraperOptions) {
	en.disableRetail = opt.DisableRetail
	en.disableBuylist = opt.DisableBuylist
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (en *Enndal) Load(ctx context.Context) error {
	rate, err := mtgban.GetExchangeRate(ctx, "JPY")
	if err != nil {
		return err
	}

	var errs []error
	if !en.disableRetail {
		err := en.loadStore(ctx, rate)
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err))
		}
	}
	if !en.disableBuylist {
		err := en.loadBuylist(ctx, rate)
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrBuylistLoad, err))
		}
	}
	return errors.Join(errs...)
}

// skippedEditions hold no singles: supplies, sealed product, books, event
// registrations, complete sets, Flesh and Blood, and a featured corner that
// repeats other editions' products.
var skippedEditions = map[string]bool{
	"9": true, "648": true, "694": true, "698": true, "717": true,
	"751": true, "836": true, "1964": true,
}

func (en *Enndal) loadStore(ctx context.Context, rate float64) error {
	editions, err := GetEditions(ctx, en.storeClient)
	if err != nil {
		return err
	}
	var ids []string
	for _, edition := range editions {
		if !skippedEditions[edition.ID] {
			ids = append(ids, edition.ID)
		}
	}
	en.printf("Found %d store editions", len(ids))

	// Each edition's first page says how many listings it has in stock.
	var listings []Listing
	mtgban.WorkerPool(ctx, en.maxConcurrency, ids,
		func(ctx context.Context, edition string, results chan<- []Listing) error {
			items, count, err := GetStorePage(ctx, en.storeClient, edition, 1)
			if err != nil {
				return err
			}
			results <- items
			pages := int(math.Ceil(float64(count) / storePageSize))
			for page := 2; page <= pages; page++ {
				items, _, err := GetStorePage(ctx, en.storeClient, edition, page)
				if err != nil {
					return err
				}
				results <- items
			}
			return nil
		},
		func(items []Listing) {
			listings = append(listings, items...)
		},
		en.printf)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	en.printf("Found %d store listings", len(listings))

	// A listing shows in every edition holding it, and moves a page when a
	// product before it sells out mid-walk.
	seen := map[string]bool{}
	for _, listing := range listings {
		if seen[listing.ID] {
			continue
		}
		seen[listing.ID] = true
		en.addListing(listing, rate)
	}
	en.inventoryDate = time.Now()
	return nil
}

func (en *Enndal) addListing(listing Listing, rate float64) {
	for _, r := range listing.Rows {
		if r.Stock <= 0 || r.Price <= 0 {
			continue
		}
		theCard, err := storeCard(en.backend, listing, r.Label)
		cardID, found := en.match(theCard, err, listing.Title+" "+r.Label)
		if !found {
			continue
		}
		parsed, _ := parseRow(r.Label)
		grade, err := enndalCondition(parsed.Grade)
		if err != nil {
			en.printf("unsupported %s condition", parsed.Grade)
			continue
		}
		err = en.inventory.Add(cardID, &mtgban.InventoryEntry{
			Conditions: grade,
			Price:      float64(r.Price) * rate,
			Quantity:   r.Stock,
			URL:        storeURL + "/products/detail.php?product_id=" + listing.ID,
			OriginalID: listing.ID,
			InstanceID: listing.ID + " " + r.Label,
		})
		if err != nil {
			en.printf("%v", err)
		}
	}
}

// Inventory returns what Load collected. See mtgban.Seller.
func (en *Enndal) Inventory() mtgban.InventoryRecord {
	return en.inventory
}

const (
	// buylistPause is the wait before each buylist request.
	buylistPause = 2 * time.Second

	// buylistBackoff is the first wait after a 429; it doubles each retry.
	buylistBackoff = time.Minute
	buylistRetries = 3
)

// paced runs a buylist request after a pause, retrying it after a longer one
// each time the buylist answers 429.
func (en *Enndal) paced(ctx context.Context, request func() error) error {
	wait := buylistPause
	for attempt := 0; ; attempt++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		err := request()
		if !errors.Is(err, errTooManyRequests) || attempt == buylistRetries {
			return err
		}
		wait = buylistBackoff << attempt
	}
}

func (en *Enndal) loadBuylist(ctx context.Context, rate float64) error {
	var collections []Collection
	for page := 1; ; page++ {
		var items []Collection
		err := en.paced(ctx, func() error {
			var err error
			items, err = GetCollections(ctx, en.buylistClient, page)
			return err
		})
		if err != nil {
			return err
		}
		collections = append(collections, items...)
		if len(items) < buylistPageSize {
			break
		}
	}
	en.printf("Found %d buylist collections", len(collections))

	// The buylist answers 429 to two clients at once, so pages are read one at
	// a time, each after a pause, and a collection that fails is logged and
	// skipped rather than ending the walk.
	var products []BuylistProduct
	for _, collection := range collections {
		// Shopify's own "all" repeats every set's products, and stops
		// answering past its 25,000th.
		if collection.Handle == "all" {
			continue
		}
		pages := int(math.Ceil(float64(collection.ProductsCount) / buylistPageSize))
		for page := 1; page <= pages; page++ {
			var items []BuylistProduct
			err := en.paced(ctx, func() error {
				var err error
				items, err = GetCollectionProducts(ctx, en.buylistClient, collection.Handle, page)
				return err
			})
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				en.printf("%v", err)
				break
			}
			products = append(products, items...)
		}
	}
	en.printf("Found %d buylist products", len(products))

	// A card bought in several collections is listed in each.
	seen := map[int64]bool{}
	for _, product := range products {
		for _, variant := range product.Variants {
			if seen[variant.ID] {
				continue
			}
			seen[variant.ID] = true
			en.addBuylist(product, variant, rate)
		}
	}
	en.buylistDate = time.Now()
	return nil
}

// match finds the card an input stands for, logging what it cannot place.
func (en *Enndal) match(theCard *matcher.InputCard, err error, label string) (string, bool) {
	if errors.Is(err, matcher.ErrUnsupported) || errors.Is(err, errNotACard) {
		return "", false
	}
	if err == nil {
		var cardID string
		cardID, err = en.backend.Match(theCard)
		if err == nil {
			co, coErr := en.backend.GetUUID(cardID)
			if coErr != nil || co.Language != theCard.Language {
				return "", false
			}
			return cardID, true
		}
		if errors.Is(err, matcher.ErrUnsupported) {
			return "", false
		}
	}
	en.printf("%v", err)
	en.printf("%q", label)
	var alias *matcher.AliasingError
	if errors.As(err, &alias) {
		for _, probe := range alias.Probe() {
			co, _ := en.backend.GetUUID(probe)
			en.printf("- %s", co)
		}
	}
	return "", false
}

func (en *Enndal) addBuylist(product BuylistProduct, variant BuylistVariant, rate float64) {
	c, _ := parseCode(variant.SKU)
	// An MT price is above what an NM copy fetches, so it is not bought.
	if c.Grade == "MT" {
		return
	}

	if !variant.Available {
		return
	}
	price, err := strconv.ParseFloat(variant.Price, 64)
	if err != nil || price <= 0 {
		return
	}

	theCard, err := buylistCard(en.backend, product.Title, variant.SKU)
	cardID, found := en.match(theCard, err, product.Title)
	if !found {
		return
	}

	grade, err := enndalCondition(c.Grade)
	if err != nil {
		en.printf("unsupported %s condition", c.Grade)
		return
	}

	err = en.buylist.Add(cardID, &mtgban.BuylistEntry{
		Conditions: grade,
		BuyPrice:   price * rate,
		URL:        buylistURL + "/products/" + product.Handle,
		OriginalID: fmt.Sprint(variant.ID),
	})
	if err != nil {
		en.printf("%v", err)
	}
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (en *Enndal) Buylist() mtgban.BuylistRecord {
	return en.buylist
}

// Info describes this scraper. See mtgban.Scraper.
func (en *Enndal) Info() (info mtgban.ScraperInfo) {
	info.Name = "ENNDAL GAMES"
	info.Shorthand = "ENN"
	info.CountryFlag = "JP"
	info.InventoryTimestamp = &en.inventoryDate
	info.BuylistTimestamp = &en.buylistDate
	info.CreditMultiplier = 1.2
	info.Game = en.backend.Game
	return
}
