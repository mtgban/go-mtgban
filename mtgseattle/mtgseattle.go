// Package mtgseattle scrapes MTGSeattle.
package mtgseattle

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// MTGSeattle prices MTGSeattle's singles, both what they sell and what they
// buy.
type MTGSeattle struct {
	logCallback mtgban.LogCallbackFunc

	backend *matcher.Backend
	client  *Client

	inventoryDate time.Time
	buylistDate   time.Time

	inventory mtgban.InventoryRecord
	buylist   mtgban.BuylistRecord

	disableRetail  bool
	disableBuylist bool
}

// NewScraper returns a scraper matching against b.
func NewScraper(b *matcher.Backend) *MTGSeattle {
	return &MTGSeattle{
		backend:   b,
		client:    NewClient(nil),
		inventory: mtgban.InventoryRecord{},
		buylist:   mtgban.BuylistRecord{},
	}
}

func (ms *MTGSeattle) printf(format string, a ...any) {
	if ms.logCallback != nil {
		ms.logCallback("[MS] "+format, a...)
	}
}

// walk hands over every page fetch answers. A page lost after the first is
// logged and skipped.
func (ms *MTGSeattle) walk(ctx context.Context, fetch func(page int) (*ProductPage, error), handle func([]Product)) error {
	first, err := fetch(1)
	if err != nil {
		return err
	}
	handle(first.Items)
	var lost int
	for page := 2; page <= first.Pages; page++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		next, err := fetch(page)
		if err != nil {
			ms.printf("%v", err)
			lost++
			continue
		}
		handle(next.Items)
	}
	if lost > 0 {
		ms.printf("Lost %d of %d pages", lost, first.Pages)
	}
	return nil
}

func (ms *MTGSeattle) loadRetail(ctx context.Context) error {
	fetch := func(page int) (*ProductPage, error) {
		return ms.client.Retail(ctx, page)
	}
	err := ms.walk(ctx, fetch, ms.addRetail)
	if err != nil {
		return err
	}
	if len(ms.inventory) == 0 {
		return errors.New("no singles found in stock")
	}
	ms.inventoryDate = time.Now()
	return nil
}

func (ms *MTGSeattle) loadBuylist(ctx context.Context) error {
	sets, err := ms.client.Sets(ctx)
	if err != nil {
		return err
	}
	ms.printf("Found %d sets", len(sets))

	var lost int
	for _, set := range sets {
		fetch := func(page int) (*ProductPage, error) {
			return ms.client.Buylist(ctx, set.ID, page)
		}
		err := ms.walk(ctx, fetch, ms.addBuylist)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			ms.printf("%s: %v", set.Name, err)
			lost++
		}
	}
	if lost > 0 {
		ms.printf("Lost %d of %d sets", lost, len(sets))
	}
	if len(ms.buylist) == 0 {
		return errors.New("no singles found on the buylist")
	}
	ms.buylistDate = time.Now()
	return nil
}

// match answers the uuid of a product, or "" where it has none, logging why
// unless the datastore just does not carry it.
func (ms *MTGSeattle) match(product Product) string {
	cardID, err := resolve(ms.backend, product)
	if errors.Is(err, matcher.ErrUnsupported) || errors.Is(err, matcher.ErrCardUnknownID) {
		return ""
	}
	if err != nil {
		ms.printf("%v", err)
		ms.printf("%s ~ %s ~ %s ~ %s ~ %d", product.CardName, product.SetName, product.Number, product.Finish, product.TCGProductID)

		var alias *matcher.AliasingError
		if errors.As(err, &alias) {
			for _, probe := range alias.Probe() {
				card, _ := ms.backend.GetUUID(probe)
				ms.printf("- %s", card)
			}
		}
		return ""
	}
	return cardID
}

// link returns a product's page, which both sells it and buys it.
func link(product Product) string {
	return baseURL + "/cards/" + product.SetSlug + "/" + product.CardSlug
}

func (ms *MTGSeattle) addRetail(products []Product) {
	for _, product := range products {
		cardID := ms.match(product)
		if cardID == "" {
			continue
		}
		for _, condition := range product.Conditions {
			if condition.Available == 0 || condition.PriceCents == 0 {
				continue
			}
			grade, err := mtgban.ParseCondition(condition.Code)
			if err != nil {
				ms.printf("unsupported %s condition", condition.Code)
				continue
			}
			err = ms.inventory.Add(cardID, &mtgban.InventoryEntry{
				Conditions: grade,
				Price:      float64(condition.PriceCents) / 100,
				Quantity:   condition.Available,
				URL:        link(product),
				OriginalID: strconv.Itoa(product.ProductID),
			})
			if err != nil {
				ms.printf("%v", err)
			}
		}
	}
}

func (ms *MTGSeattle) addBuylist(products []Product) {
	for _, product := range products {
		// A quantity of 0 would read as unlimited.
		quantity := product.BuylistDesired - product.BuylistActive
		if quantity <= 0 {
			continue
		}
		cardID := ms.match(product)
		if cardID == "" {
			continue
		}
		var sellPrice float64
		if len(ms.inventory[cardID]) > 0 {
			sellPrice = ms.inventory[cardID][0].Price
		}
		for _, condition := range product.Conditions {
			if condition.BuylistPriceCents == 0 {
				continue
			}
			grade, err := mtgban.ParseCondition(condition.Code)
			if err != nil {
				ms.printf("unsupported %s condition", condition.Code)
				continue
			}
			price := float64(condition.BuylistPriceCents) / 100
			var priceRatio float64
			if sellPrice > 0 {
				priceRatio = price / sellPrice * 100
			}
			err = ms.buylist.Add(cardID, &mtgban.BuylistEntry{
				Conditions: grade,
				BuyPrice:   price,
				PriceRatio: priceRatio,
				Quantity:   quantity,
				URL:        link(product),
				OriginalID: strconv.Itoa(product.ProductID),
			})
			if err != nil {
				ms.printf("%v", err)
			}
		}
	}
}

// SetConfig applies options after the scraper was built. See
// mtgban.ScraperConfig.
func (ms *MTGSeattle) SetConfig(opt mtgban.ScraperOptions) {
	ms.disableRetail = opt.DisableRetail
	ms.disableBuylist = opt.DisableBuylist
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (ms *MTGSeattle) Load(ctx context.Context) error {
	var errs []error

	if !ms.disableRetail {
		err := ms.loadRetail(ctx)
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err))
		}
	}

	if !ms.disableBuylist {
		err := ms.loadBuylist(ctx)
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrBuylistLoad, err))
		}
	}

	return errors.Join(errs...)
}

// Inventory returns what Load collected. See mtgban.Seller.
func (ms *MTGSeattle) Inventory() mtgban.InventoryRecord {
	return ms.inventory
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (ms *MTGSeattle) Buylist() mtgban.BuylistRecord {
	return ms.buylist
}

// Info describes this scraper. See mtgban.Scraper.
func (ms *MTGSeattle) Info() (info mtgban.ScraperInfo) {
	info.Name = "MTGSeattle"
	info.Shorthand = "MS"
	info.Family = "MS"
	info.InventoryTimestamp = &ms.inventoryDate
	info.BuylistTimestamp = &ms.buylistDate
	// Store credit pays 20% more than cash.
	info.CreditMultiplier = 1.2
	info.Game = ms.backend.Game
	return
}
