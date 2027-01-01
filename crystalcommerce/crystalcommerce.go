package crystalcommerce

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// CrystalCommerce prices the singles of one game a shop has in stock.
type CrystalCommerce struct {
	logCallback mtgban.LogCallbackFunc

	backend *matcher.Backend
	store   store
	client  *client

	// rate converts the shop's currency to dollars.
	rate float64

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord

	refused int
}

func newScraper(b *matcher.Backend, s store) *CrystalCommerce {
	cc := &CrystalCommerce{
		backend:   b,
		store:     s,
		rate:      1,
		inventory: mtgban.InventoryRecord{},
	}
	cc.client = newClient(s.url, cc.printf)
	return cc
}

func (cc *CrystalCommerce) printf(format string, a ...any) {
	if cc.logCallback != nil {
		cc.logCallback("["+cc.store.shorthand+"] "+format, a...)
	}
}

func (cc *CrystalCommerce) logError(err error, p product) {
	cc.printf("%v", err)
	cc.printf("%q | %s | %s", p.name, p.category, cc.store.url+p.path)
	var alias *matcher.AliasingError
	if errors.As(err, &alias) {
		for _, probe := range alias.Probe() {
			co, _ := cc.backend.GetUUID(probe)
			cc.printf("- %s", co)
		}
	}
}

// supported reports whether a product has a variant that is a card for sale:
// the shops file sealed products beside the singles.
func supported(game matcher.Game, p product) bool {
	return slices.ContainsFunc(p.variants, func(v variant) bool {
		_, _, err := readVariant(graded(game, p, v))
		return !errors.Is(err, matcher.ErrUnsupported)
	})
}

// gundamRE matches the name of a Gundam card, "0 Gundam - GD03-063 - Common".
var gundamRE = regexp.MustCompile(` - [A-Z]{1,4}\d\d-\d{3}\b`)

// graded is the condition of a variant. Dolly's sells a set of Gundam singles
// as "Brand New", which is a sealed product anywhere else.
func graded(game matcher.Game, p product, v variant) string {
	if game == matcher.GameGundam && v.description == "Brand New" && gundamRE.MatchString(p.name) {
		return "New"
	}
	return v.description
}

// resolve matches a product, and logs one it refuses. What is not a card in
// English is passed over.
func (cc *CrystalCommerce) resolve(p product) (string, bool) {
	if !supported(cc.backend.Game, p) {
		return "", false
	}
	l := readListing(cc.backend.Game, p)
	if l.foreign || l.signed {
		return "", false
	}
	cardID, err := match(cc.backend, l)
	if errors.Is(err, matcher.ErrUnsupported) {
		return "", false
	}
	if err != nil {
		cc.refused++
		cc.logError(err, p)
		return "", false
	}
	return cardID, true
}

// grade reads a variant's condition, or says it is not one to price.
func (cc *CrystalCommerce) grade(p product, v variant) (mtgban.Condition, bool) {
	if v.price <= 0 {
		return "", false
	}
	cond, english, err := readVariant(graded(cc.backend.Game, p, v))
	if errors.Is(err, matcher.ErrUnsupported) {
		return "", false
	}
	if err != nil {
		cc.printf("%v on %q", err, p.name)
		return "", false
	}
	return cond, english
}

func (cc *CrystalCommerce) processProduct(p product) {
	cardID, found := cc.resolve(p)
	if !found {
		return
	}

	for _, v := range p.variants {
		if v.quantity <= 0 {
			continue
		}
		cond, found := cc.grade(p, v)
		if !found {
			continue
		}
		err := cc.inventory.Add(cardID, &mtgban.InventoryEntry{
			Conditions: cond,
			Price:      v.price * cc.rate,
			Quantity:   v.quantity,
			URL:        cc.store.url + p.path,
			OriginalID: p.id,
			InstanceID: v.id,
		})
		if err != nil {
			cc.printf("%s", err.Error())
		}
	}
}

func (cc *CrystalCommerce) loadRate(ctx context.Context) error {
	if cc.store.currency == "USD" {
		return nil
	}
	rate, err := mtgban.GetExchangeRate(ctx, cc.store.currency)
	if err != nil {
		return err
	}
	cc.rate = rate
	return nil
}

// walk hands fn the singles of one half, and says how many there were.
func (cc *CrystalCommerce) walk(ctx context.Context, side half, fn func(product)) (int, error) {
	products := 0
	cc.refused = 0
	err := cc.client.products(ctx, side, []int{cc.store.games[cc.backend.Game]}, func(p product) {
		products++
		if products%5000 == 0 {
			cc.printf("read %d products", products)
		}
		fn(p)
	})
	if err != nil {
		return products, err
	}
	cc.printf("%d products, %d refused", products, cc.refused)
	return products, nil
}

func (cc *CrystalCommerce) loadRetail(ctx context.Context) error {
	products, err := cc.walk(ctx, retail, cc.processProduct)
	if err != nil {
		return fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err)
	}
	if len(cc.inventory) == 0 {
		return fmt.Errorf("%w: no card priced over %d products", mtgban.ErrInventoryLoad, products)
	}
	cc.inventoryDate = time.Now()
	return nil
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (cc *CrystalCommerce) Load(ctx context.Context) error {
	err := cc.loadRate(ctx)
	if err != nil {
		return err
	}
	return cc.loadRetail(ctx)
}

// Inventory returns what Load collected. See mtgban.Seller.
func (cc *CrystalCommerce) Inventory() mtgban.InventoryRecord {
	return cc.inventory
}

// Info describes this scraper. See mtgban.Scraper.
func (cc *CrystalCommerce) Info() (info mtgban.ScraperInfo) {
	info.Name = cc.store.name
	info.Shorthand = cc.store.shorthand
	info.Family = cc.store.shorthand
	info.Game = cc.backend.Game
	info.CountryFlag = cc.store.country
	if cc.store.currency != "USD" {
		info.Currency, info.CurrencyRate = cc.store.currency, cc.rate
	}
	info.DomesticOnly = cc.store.domesticOnly
	info.InventoryTimestamp = &cc.inventoryDate
	return
}
