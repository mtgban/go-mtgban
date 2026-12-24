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

func (cc *CrystalCommerce) processProduct(p product) {
	if !supported(cc.backend.Game, p) {
		return
	}
	l := readListing(cc.backend.Game, p)
	if l.foreign || l.signed {
		return
	}
	cardID, err := match(cc.backend, l)
	if errors.Is(err, matcher.ErrUnsupported) {
		return
	}
	if err != nil {
		cc.refused++
		cc.logError(err, p)
		return
	}

	for _, v := range p.variants {
		if v.price <= 0 || v.quantity <= 0 {
			continue
		}
		cond, english, err := readVariant(graded(cc.backend.Game, p, v))
		if errors.Is(err, matcher.ErrUnsupported) {
			continue
		}
		if err != nil {
			cc.printf("%v on %q", err, p.name)
			continue
		}
		if !english {
			continue
		}
		err = cc.inventory.Add(cardID, &mtgban.InventoryEntry{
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

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (cc *CrystalCommerce) Load(ctx context.Context) error {
	if cc.store.currency != "USD" {
		rate, err := mtgban.GetExchangeRate(ctx, cc.store.currency)
		if err != nil {
			return err
		}
		cc.rate = rate
	}

	products := 0
	err := cc.client.products(ctx, []int{cc.store.games[cc.backend.Game]}, func(p product) {
		products++
		if products%5000 == 0 {
			cc.printf("read %d products", products)
		}
		cc.processProduct(p)
	})
	if err != nil {
		return fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err)
	}
	if len(cc.inventory) == 0 {
		return fmt.Errorf("%w: no card priced over %d products", mtgban.ErrInventoryLoad, products)
	}
	cc.printf("%d products, %d refused", products, cc.refused)
	cc.inventoryDate = time.Now()
	return nil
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
	info.InventoryTimestamp = &cc.inventoryDate
	return
}
