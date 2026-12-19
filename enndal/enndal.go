// Package enndal scrapes ENNDAL GAMES' store and buylist.
package enndal

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// Enndal prices what ENNDAL GAMES sells and buys.
type Enndal struct {
	logCallback mtgban.LogCallbackFunc

	disableRetail  bool
	disableBuylist bool

	backend *matcher.Backend

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord

	buylistDate time.Time
	buylist     mtgban.BuylistRecord

	storeClient   *http.Client
	buylistClient *http.Client

	// buylistProxy is what the buylist's requests go out through.
	buylistProxy *url.URL

	// foilSKUs are the buylist's SKUs listed in a finish other than nonfoil,
	// without that finish.
	foilSKUs map[string]bool

	// foilTitles holds each foil product's SKU and title without its foil tag.
	foilTitles map[string]bool
}

// NewScraper returns a scraper matching against b.
func NewScraper(b *matcher.Backend) *Enndal {
	en := Enndal{backend: b}
	en.inventory = mtgban.InventoryRecord{}
	en.buylist = mtgban.BuylistRecord{}
	en.storeClient = mtgban.NewHTTPClient()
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

	// One request at a time, since the store's firewall blocks a burst. Each
	// edition's first page says how many listings it has in stock.
	pace := pacer{name: "store", floor: storePause, pause: storePause, wait: waitPace, logf: en.printf}
	var listings []Listing
	var lost int
	for _, edition := range ids {
		pages := 1
		for page := 1; page <= pages; page++ {
			var items []Listing
			var count int
			err := pace.do(ctx, func() error {
				var err error
				items, count, err = GetStorePage(ctx, en.storeClient, edition, page)
				if errors.Is(err, errForbidden) {
					return &throttle{retryAfter: storeBlock}
				}
				return err
			})
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				en.printf("%v", err)
				lost++
				break
			}
			if page == 1 {
				pages = int(math.Ceil(float64(count) / storePageSize))
			}
			listings = append(listings, items...)
		}
	}
	if lost > 0 {
		en.printf("Lost %d of %d editions", lost, len(ids))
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

func (en *Enndal) loadBuylist(ctx context.Context, rate float64) error {
	if en.buylistClient == nil {
		client, err := newBuylistClient(en.buylistProxy)
		if err != nil {
			return err
		}
		en.buylistClient = client
	}
	if en.buylistProxy != nil {
		en.printf("Buylist goes out through %s", en.buylistProxy.Hostname())
	}
	pace := pacer{name: "buylist", floor: buylistPause, pause: buylistPause, budget: buylistBudget, wait: waitPace, logf: en.printf}

	var collections []Collection
	for page := 1; ; page++ {
		var items []Collection
		err := pace.do(ctx, func() error {
			var err error
			items, err = GetCollections(ctx, en.buylistClient, page)
			// A request that got no whole answer goes again.
			if errors.Is(err, errNotSent) || errors.Is(err, errCutShort) {
				en.printf("%v", err)
				return &throttle{retryAfter: buylistPause}
			}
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

	// One client walks the pages serially, with the same pacer across every
	// collection so a throttle slows the rest of the walk too.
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
			err := pace.do(ctx, func() error {
				var err error
				items, err = GetCollectionProducts(ctx, en.buylistClient, collection.Handle, page)
				if errors.Is(err, errNotSent) || errors.Is(err, errCutShort) {
					en.printf("%v", err)
					return &throttle{retryAfter: buylistPause}
				}
				return err
			})
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				return fmt.Errorf("collection %q page %d: %w", collection.Handle, page, err)
			}
			if len(items) == 0 {
				break
			}
			products = append(products, items...)
		}
	}
	en.printf("Found %d buylist products", len(products))

	en.foilSKUs = map[string]bool{}
	en.foilTitles = map[string]bool{}
	for _, product := range products {
		plain, foil := cutFoilTag(product.Title)
		for _, variant := range product.Variants {
			if foil {
				en.foilTitles[variant.SKU+plain] = true
			}
			base, finish := cutFinish(variant.SKU)
			if finish != "normal" {
				en.foilSKUs[base] = true
			}
		}
	}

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
		// Match rewrites the card's language: "Chinese Simplified" to "Chinese".
		language := theCard.Language
		var cardID string
		cardID, err = en.backend.Match(theCard)
		if err == nil {
			co, coErr := en.backend.GetUUID(cardID)
			if coErr != nil || co.Language != language {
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

// cutFinish splits the finish off a SKU, "ECL-MW-0004-EN-NM" and "normal".
func cutFinish(sku string) (string, string) {
	i := strings.LastIndex(sku, "-")
	if i < 0 {
		return sku, ""
	}
	return sku[:i], strings.ToLower(strings.Trim(sku[i+1:], "_"))
}

var reFoilTag = regexp.MustCompile(`^(?i)【foil】`)

// cutFoilTag takes the foil tag off a title and reports whether it had one.
func cutFoilTag(title string) (string, bool) {
	plain := reFoilTag.ReplaceAllString(title, "")
	return plain, plain != title
}

// readSKU answers the SKU a variant stands for. The store gives a few
// nonfoils their foil's SKU, which only the foil product's title tells apart.
func (en *Enndal) readSKU(title, sku string) string {
	if !en.foilTitles[sku+title] {
		return sku
	}
	base, _ := cutFinish(sku)
	return base + "-normal"
}

func (en *Enndal) addBuylist(product BuylistProduct, variant BuylistVariant, rate float64) {
	sku := en.readSKU(product.Title, variant.SKU)
	c, _ := parseCode(sku)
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

	base, _ := cutFinish(sku)
	theCard, err := buylistCard(en.backend, product.Title, sku, en.foilSKUs[base])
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
	info.Family = "ENN"
	info.CountryFlag = "JP"
	info.InventoryTimestamp = &en.inventoryDate
	info.BuylistTimestamp = &en.buylistDate
	info.CreditMultiplier = 1.2
	info.Game = en.backend.Game
	return
}
