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
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/internal/storefront"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// Enndal prices what ENNDAL GAMES sells and buys.
type Enndal struct {
	logCallback mtgban.LogCallbackFunc

	disableRetail  bool
	disableBuylist bool

	backend *matcher.Backend
	rate    float64

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord

	buylistDate time.Time
	buylist     mtgban.BuylistRecord

	storeClient *http.Client

	// buylistProxy is what the buylist's requests go out through.
	buylistProxy *url.URL

	// foilSKUs are the buylist's SKUs listed in a finish other than nonfoil,
	// without that finish.
	foilSKUs map[string]bool

	// foilTitles holds each foil product's SKU and title without its foil tag.
	foilTitles map[string]bool

	// boughtSKUs are the SKUs the buylist is taking.
	boughtSKUs map[string]bool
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
	en.rate = rate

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
	editions, err := getEditions(ctx, en.storeClient)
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
	var listings []storeListing
	var lost int
	for _, edition := range ids {
		pages := 1
		for page := 1; page <= pages; page++ {
			var items []storeListing
			var count int
			err := pace.do(ctx, func() error {
				var err error
				items, count, err = getStorePage(ctx, en.storeClient, edition, page)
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

func (en *Enndal) addListing(listing storeListing, rate float64) {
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
	if en.buylistProxy != nil {
		en.printf("Buylist goes out through %s", en.buylistProxy.Hostname())
	}
	client := storefront.New(newBuylistClient(en.buylistProxy), buylistURL)
	var products []storefront.Product
	err := client.Products(ctx, "", func(p storefront.Product) { products = append(products, p) })
	if err != nil {
		return err
	}
	if len(products) == 0 {
		return errors.New("the buylist answered with no products")
	}
	en.printf("Found %d buylist products", len(products))
	en.addProducts(products, rate)
	en.buylistDate = time.Now()
	return nil
}

func (en *Enndal) addProducts(products []storefront.Product, rate float64) {
	en.foilSKUs = map[string]bool{}
	en.foilTitles = map[string]bool{}
	en.boughtSKUs = map[string]bool{}
	for _, product := range products {
		plain, foil := cutFoilTag(product.Title)
		for _, variant := range product.Variants.Nodes {
			if variant.AvailableForSale {
				en.boughtSKUs[variant.SKU] = true
			}
			if foil {
				en.foilTitles[variant.SKU+plain] = true
			}
			base, finish := cutFinish(variant.SKU)
			if finish != "normal" {
				en.foilSKUs[base] = true
			}
		}
	}

	for _, product := range products {
		for _, variant := range product.Variants.Nodes {
			en.addBuylist(product, variant, rate)
		}
	}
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

func (en *Enndal) addBuylist(product storefront.Product, variant storefront.Variant, rate float64) {
	sku := en.readSKU(product.Title, variant.SKU)
	c, _ := parseCode(sku)
	// An MT price is above what an NM copy fetches, so it is not bought.
	if c.Grade == "MT" {
		return
	}

	if !variant.AvailableForSale || variant.Price.Amount <= 0 {
		return
	}
	// A draft or set booster's foil is the plain SKU's printing at a price of
	// its own, so it is bought only where the plain one is not.
	if c.Variant == draftSetBooster && en.boughtSKUs[strings.Replace(sku, "-"+draftSetBooster, "", 1)] {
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
		BuyPrice:   variant.Price.Amount * rate,
		URL:        buylistURL + "/products/" + product.Handle,
		OriginalID: variant.ID[strings.LastIndex(variant.ID, "/")+1:],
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
	info.Currency, info.CurrencyRate = "JPY", en.rate
	info.InventoryTimestamp = &en.inventoryDate
	info.BuylistTimestamp = &en.buylistDate
	info.CreditMultiplier = 1.2
	info.Game = en.backend.Game
	return
}
