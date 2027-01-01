package bigcommerce

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// BigCommerce prices the singles of one game a shop sells, converted to
// dollars at the day's rate.
type BigCommerce struct {
	logCallback mtgban.LogCallbackFunc

	backend *matcher.Backend
	store   store
	client  *client
	rate    float64

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord

	refused int
}

func newScraper(b *matcher.Backend, s store) *BigCommerce {
	return &BigCommerce{
		backend:   b,
		store:     s,
		client:    newClient(s.url, s.currency),
		rate:      1,
		inventory: mtgban.InventoryRecord{},
	}
}

func (bc *BigCommerce) printf(format string, a ...any) {
	if bc.logCallback != nil {
		bc.logCallback("["+bc.store.shorthand+"] "+format, a...)
	}
}

func (bc *BigCommerce) logError(err error, p product) {
	bc.printf("%v", err)
	bc.printf("%q | %s", p.Name, p.SKU)
	var alias *matcher.AliasingError
	if errors.As(err, &alias) {
		for _, probe := range alias.Probe() {
			co, _ := bc.backend.GetUUID(probe)
			bc.printf("- %s", co)
		}
	}
}

func (bc *BigCommerce) processProduct(p product) {
	l, err := readListing(bc.backend.Game, p)
	if errors.Is(err, matcher.ErrUnsupported) {
		return
	}
	cardID := ""
	if err == nil {
		cardID, err = match(bc.backend, l)
	}
	if errors.Is(err, matcher.ErrUnsupported) {
		return
	}
	if err != nil {
		bc.refused++
		bc.logError(err, p)
		return
	}

	for _, edge := range p.Variants.Edges {
		v := edge.Node
		if v.price() <= 0 || v.stock() <= 0 {
			continue
		}
		cond, err := condition(v.grade())
		if err != nil {
			bc.printf("%v on %q", err, p.Name)
			continue
		}
		err = bc.inventory.Add(cardID, &mtgban.InventoryEntry{
			Conditions: cond,
			Price:      v.price() * bc.rate,
			Quantity:   v.stock(),
			URL:        bc.store.url + p.Path,
			OriginalID: strconv.Itoa(p.ID),
			InstanceID: strconv.Itoa(v.ID),
		})
		if err != nil {
			bc.printf("%v", err)
		}
	}
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (bc *BigCommerce) Load(ctx context.Context) error {
	if bc.store.currency != "USD" {
		rate, err := mtgban.GetExchangeRate(ctx, bc.store.currency)
		if err != nil {
			return err
		}
		bc.rate = rate
	}

	products := 0
	err := bc.client.products(ctx, bc.store.games[bc.backend.Game], func(p product) {
		products++
		if products%5000 == 0 {
			bc.printf("read %d products", products)
		}
		bc.processProduct(p)
	})
	if err != nil {
		return fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err)
	}
	if len(bc.inventory) == 0 {
		return fmt.Errorf("%w: no card priced over %d products", mtgban.ErrInventoryLoad, products)
	}
	bc.printf("%d products, %d refused", products, bc.refused)
	bc.inventoryDate = time.Now()
	return nil
}

// Inventory returns what Load collected. See mtgban.Seller.
func (bc *BigCommerce) Inventory() mtgban.InventoryRecord {
	return bc.inventory
}

// Info describes this scraper. See mtgban.Scraper.
func (bc *BigCommerce) Info() (info mtgban.ScraperInfo) {
	info.Name = bc.store.name
	info.Shorthand = bc.store.shorthand
	info.Family = bc.store.shorthand
	info.Game = bc.backend.Game
	info.CountryFlag = bc.store.country
	if bc.store.currency != "USD" {
		info.Currency, info.CurrencyRate = bc.store.currency, bc.rate
	}
	info.InventoryTimestamp = &bc.inventoryDate
	return
}
