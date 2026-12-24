package crystalcommerce

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mtgban/go-mtgban/mtgban"
)

// Buyer prices the singles of one game at a shop that also buys them.
type Buyer struct {
	*CrystalCommerce

	disableRetail  bool
	disableBuylist bool

	buylistDate time.Time
	buylist     mtgban.BuylistRecord
}

func newBuyer(cc *CrystalCommerce) *Buyer {
	return &Buyer{CrystalCommerce: cc, buylist: mtgban.BuylistRecord{}}
}

// SetConfig picks the halves Load fetches. See mtgban.Scraper.
func (b *Buyer) SetConfig(opt mtgban.ScraperOptions) {
	b.disableRetail = opt.DisableRetail
	b.disableBuylist = opt.DisableBuylist
}

func (b *Buyer) processBuying(p product) {
	cardID, found := b.resolve(p)
	if !found {
		return
	}
	var sellPrice float64
	for _, entry := range b.inventory[cardID] {
		if entry.Conditions == mtgban.NM {
			sellPrice = entry.Price
			break
		}
	}
	var offered []mtgban.Condition
	for _, v := range p.variants {
		cond, found := b.grade(p, v)
		// Each branch of a shop makes the same offer
		if !found || slices.Contains(offered, cond) {
			continue
		}
		offered = append(offered, cond)
		price := v.price * b.rate
		var ratio float64
		if sellPrice > 0 {
			ratio = price / sellPrice * 100
		}
		err := b.buylist.Add(cardID, &mtgban.BuylistEntry{
			Conditions: cond,
			BuyPrice:   price,
			PriceRatio: ratio,
			Quantity:   v.quantity,
			URL:        b.store.url + p.path,
			OriginalID: p.id,
			InstanceID: v.id,
		})
		if err != nil {
			b.printf("%s", err.Error())
		}
	}
}

func (b *Buyer) loadBuylist(ctx context.Context) error {
	products, err := b.walk(ctx, buylist, b.processBuying)
	if err != nil {
		return fmt.Errorf("%w: %w", mtgban.ErrBuylistLoad, err)
	}
	if len(b.buylist) == 0 {
		return fmt.Errorf("%w: no card priced over %d products", mtgban.ErrBuylistLoad, products)
	}
	b.buylistDate = time.Now()
	return nil
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (b *Buyer) Load(ctx context.Context) error {
	err := b.loadRate(ctx)
	if err != nil {
		return err
	}
	var errs []error
	if !b.disableRetail {
		errs = append(errs, b.loadRetail(ctx))
	}
	if !b.disableBuylist {
		errs = append(errs, b.loadBuylist(ctx))
	}
	return errors.Join(errs...)
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (b *Buyer) Buylist() mtgban.BuylistRecord {
	return b.buylist
}

// Info describes this scraper. See mtgban.Scraper.
func (b *Buyer) Info() mtgban.ScraperInfo {
	info := b.CrystalCommerce.Info()
	info.Family = b.store.shorthand
	info.BuylistTimestamp = &b.buylistDate
	info.CreditMultiplier = b.store.credit
	return info
}
