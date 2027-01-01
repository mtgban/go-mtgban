package bigcommerce

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/internal/sealedname"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// Sealed prices the sealed product of one game a shop sells, converted to
// dollars at the day's rate.
type Sealed struct {
	logCallback mtgban.LogCallbackFunc

	backend *matcher.Backend
	store   store
	client  *client
	placer  *sealedname.Placer
	rate    float64

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord
}

func newSealedScraper(b *matcher.Backend, s store) *Sealed {
	scraper := &Sealed{
		backend:   b,
		store:     s,
		client:    newClient(s.url, s.currency),
		rate:      1,
		inventory: mtgban.InventoryRecord{},
	}
	scraper.placer = sealedname.NewPlacer(b, s.key+"Id", scraper.printf)
	return scraper
}

func (s *Sealed) printf(format string, a ...any) {
	if s.logCallback != nil {
		s.logCallback("["+s.store.shorthand+"Sealed] "+format, a...)
	}
}

// english says whether a product is in English, which one that does not say is.
func english(p product) bool {
	language := p.field("Language")
	return language == "" || language == "English"
}

// sealedTitle is a product's name without the set the shop repeats behind it.
// The shop says when a booster is a box, so one that is not said to be is a
// pack at any price.
func sealedTitle(name string) string {
	title, _, _ := strings.Cut(name, " | ")
	if strings.HasSuffix(title, " Booster") {
		title += " Pack"
	}
	return title
}

// price records what each matched product sells for.
func (s *Sealed) price(products []product) {
	listings := make([]sealedname.Listing, len(products))
	for i, p := range products {
		listings[i] = sealedname.Listing{ID: strconv.Itoa(p.ID), Title: sealedTitle(p.Name)}
		for _, edge := range p.Variants.Edges {
			if edge.Node.stock() > 0 {
				listings[i].Dearest = max(listings[i].Dearest, edge.Node.price()*s.rate)
			}
		}
	}
	s.placer.Price(listings, func(uuid string, i int) bool { return s.add(uuid, products[i]) })
}

// add records a product's first copy in stock, and says whether it had one.
func (s *Sealed) add(uuid string, p product) bool {
	for _, edge := range p.Variants.Edges {
		v := edge.Node
		if v.price() <= 0 || v.stock() <= 0 {
			continue
		}
		err := s.inventory.AddUnique(uuid, &mtgban.InventoryEntry{
			Conditions: mtgban.NM,
			Price:      v.price() * s.rate,
			Quantity:   v.stock(),
			URL:        s.store.url + p.Path,
			OriginalID: strconv.Itoa(p.ID),
			InstanceID: strconv.Itoa(v.ID),
		})
		if err != nil {
			s.printf("%d %q: %v", p.ID, p.Name, err)
			return false
		}
		return true
	}
	return false
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (s *Sealed) Load(ctx context.Context) error {
	if s.store.currency != "USD" {
		rate, err := mtgban.GetExchangeRate(ctx, s.store.currency)
		if err != nil {
			return err
		}
		s.rate = rate
	}

	var products []product
	// A product can be filed in two categories
	seen := map[int]bool{}
	for _, category := range s.store.sealed[s.backend.Game] {
		err := s.client.products(ctx, category, func(p product) {
			if english(p) && !seen[p.ID] {
				seen[p.ID] = true
				products = append(products, p)
			}
		})
		if err != nil {
			return fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err)
		}
	}
	s.price(products)
	if len(s.inventory) == 0 {
		return fmt.Errorf("%w: nothing priced over %d products", mtgban.ErrInventoryLoad, len(products))
	}
	s.inventoryDate = time.Now()
	return nil
}

// Inventory returns what Load collected. See mtgban.Seller.
func (s *Sealed) Inventory() mtgban.InventoryRecord {
	return s.inventory
}

// Info describes this scraper. See mtgban.Scraper.
func (s *Sealed) Info() (info mtgban.ScraperInfo) {
	info.Name = s.store.name
	info.Shorthand = s.store.shorthand + "Sealed"
	info.Family = s.store.shorthand
	info.Game = s.backend.Game
	info.CountryFlag = s.store.country
	if s.store.currency != "USD" {
		info.Currency, info.CurrencyRate = s.store.currency, s.rate
	}
	info.SealedMode = true
	info.InventoryTimestamp = &s.inventoryDate
	return
}
