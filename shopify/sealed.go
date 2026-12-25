package shopify

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/internal/sealedname"
	"github.com/mtgban/go-mtgban/internal/storefront"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// Sealed prices the sealed product of one game a shop sells, converted to
// dollars at the day's rate.
type Sealed struct {
	logCallback mtgban.LogCallbackFunc

	backend *matcher.Backend
	store   store
	client  *storefront.Client
	placer  *sealedname.Placer

	// rates converts each currency to dollars, keyed in lower case.
	rates map[string]float64

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord
}

func newSealedScraper(b *matcher.Backend, s store) (*Sealed, error) {
	if s.sealed[b.Game] == "" {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	s.url = cmp.Or(s.sealedURL, s.url)
	scraper := &Sealed{
		backend:   b,
		store:     s,
		client:    newClient(s.url),
		inventory: mtgban.InventoryRecord{},
	}
	scraper.placer = sealedname.NewPlacer(b, s.key+"Id", scraper.printf)
	return scraper, nil
}

func (s *Sealed) printf(format string, a ...any) {
	if s.logCallback != nil {
		s.logCallback("["+s.store.shorthand+"Sealed] "+format, a...)
	}
}

// dearest is the most a product's variants for sale cost, in dollars.
func (s *Sealed) dearest(p product) float64 {
	most := 0.0
	for _, v := range p.Variants.Nodes {
		if v.AvailableForSale {
			most = max(most, v.Price.Amount*s.rates[strings.ToLower(v.Price.CurrencyCode)])
		}
	}
	return most
}

// openedRe matches the variants of a product that is not new.
var openedRe = regexp.MustCompile(`(?i)\b(?:damaged|used|opened)\b`)

// price records what each matched product sells for.
func (s *Sealed) price(products []product) {
	listings := make([]sealedname.Listing, len(products))
	for i, p := range products {
		listings[i] = sealedname.Listing{ID: lastPart(p.ID), Title: p.Title, Shelf: p.ProductType, Dearest: s.dearest(p)}
	}
	s.placer.Price(listings, func(uuid string, i int) bool { return s.add(uuid, products[i]) })
}

// add records a product's first new copy, and says whether it had one.
func (s *Sealed) add(uuid string, p product) bool {
	for _, v := range p.Variants.Nodes {
		if !v.AvailableForSale || v.Price.Amount <= 0 || openedRe.MatchString(v.Title) {
			continue
		}
		rate, found := s.rates[strings.ToLower(v.Price.CurrencyCode)]
		if !found {
			s.printf("no rate for %q", v.Price.CurrencyCode)
			continue
		}
		id := lastPart(v.ID)
		err := s.inventory.AddUnique(uuid, &mtgban.InventoryEntry{
			Conditions: mtgban.NM,
			Price:      v.Price.Amount * rate,
			URL:        s.store.url + "/products/" + p.Handle + "?variant=" + id,
			OriginalID: lastPart(p.ID),
			InstanceID: id,
		})
		if err != nil {
			s.printf("%s %q: %v", lastPart(p.ID), p.Title, err)
			return false
		}
		return true
	}
	return false
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (s *Sealed) Load(ctx context.Context) error {
	rates, err := mtgban.GetExchangeRates(ctx)
	if err != nil {
		return err
	}
	s.rates = rates

	var products []product
	err = s.client.Products(ctx, "available_for_sale:true AND "+s.store.sealed[s.backend.Game], func(p product) {
		products = append(products, p)
	})
	if err != nil {
		return fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err)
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
	info.SealedMode = true
	info.NoQuantityInventory = true
	info.InventoryTimestamp = &s.inventoryDate
	return
}
