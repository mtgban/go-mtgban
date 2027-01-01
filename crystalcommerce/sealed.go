package crystalcommerce

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/internal/sealedname"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// Sealed prices the sealed product of one game a shop has in stock.
type Sealed struct {
	logCallback mtgban.LogCallbackFunc

	backend *matcher.Backend
	store   store
	client  *client
	placer  *sealedname.Placer

	// rate converts the shop's currency to dollars.
	rate float64

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord
}

func newSealedScraper(b *matcher.Backend, s store) *Sealed {
	scraper := &Sealed{
		backend:   b,
		store:     s,
		rate:      1,
		inventory: mtgban.InventoryRecord{},
	}
	scraper.client = newClient(s.url, scraper.printf)
	scraper.placer = sealedname.NewPlacer(b, s.key+"Id", scraper.printf)
	return scraper
}

func (s *Sealed) printf(format string, a ...any) {
	if s.logCallback != nil {
		s.logCallback("["+s.store.shorthand+"Sealed] "+format, a...)
	}
}

// sealedGrades are what the shops call a new copy, or the branch holding one
// where that is all they say.
var sealedGrades = []string{
	"", "New", "Brand New", "Factory Sealed", "New and Sealed", "Sealed",
	"New (Website Direct)", "New (Webstore Direct)",
	"Casa Grande", "Chandler", "Gilbert", "Glendale", "Tucson",
	"Beauport", "St-Georges", "St-Romuald", "Thetford", "Thetford Mines",
}

// isNew reports whether a variant is a sealed copy in English that the shop
// ships, and whether it is called one. Many describe it by the grade of a card.
func isNew(description string) (sealed, called bool) {
	if inStoreRe.MatchString(description) {
		return false, false
	}
	grade, language, _ := strings.Cut(description, ", ")
	if grade == "English" {
		grade, language = language, grade
	}
	if language != "" && !strings.HasPrefix(language, "English") {
		return false, false
	}
	if slices.Contains(sealedGrades, grade) {
		return true, true
	}
	if grade == "New - Unsealed" {
		return false, false
	}
	cond, _, err := readVariant(description)
	return err == nil && cond == mtgban.NM, false
}

// price records what each matched product sells for.
func (s *Sealed) price(products []product) {
	listings := make([]sealedname.Listing, len(products))
	for i, p := range products {
		dearest := 0.0
		for _, v := range p.variants {
			if v.quantity > 0 {
				dearest = max(dearest, v.price*s.rate)
			}
		}
		listings[i] = sealedname.Listing{ID: p.id, Title: p.name, Shelf: p.category, Dearest: dearest}
	}
	s.placer.Price(listings, func(uuid string, i int) bool { return s.add(uuid, products[i]) })
}

// add records each new copy of a product, as every branch has its own, and says
// whether it had one. Beside a copy called sealed, one graded as a card is not.
func (s *Sealed) add(uuid string, p product) bool {
	if len(s.inventory[uuid]) > 0 {
		s.printf("%s %q: already priced from %s", p.id, p.name, s.inventory[uuid][0].URL)
		return false
	}
	anyCalled := slices.ContainsFunc(p.variants, func(v variant) bool {
		_, called := isNew(v.description)
		return called
	})
	for _, v := range p.variants {
		sealed, called := isNew(v.description)
		if v.price <= 0 || v.quantity <= 0 || !sealed || called != anyCalled {
			continue
		}
		err := s.inventory.Add(uuid, &mtgban.InventoryEntry{
			Conditions: mtgban.NM,
			Price:      v.price * s.rate,
			Quantity:   v.quantity,
			URL:        s.store.url + p.path,
			OriginalID: p.id,
			InstanceID: v.id,
		})
		if err != nil {
			s.printf("%s %q: %v", p.id, p.name, err)
		}
	}
	return len(s.inventory[uuid]) > 0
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
	err := s.client.products(ctx, retail, s.store.sealed[s.backend.Game], func(p product) { products = append(products, p) })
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
	if s.store.currency != "USD" {
		info.Currency, info.CurrencyRate = s.store.currency, s.rate
	}
	info.DomesticOnly = s.store.domesticOnly || s.store.sealedDomesticOnly
	info.SealedMode = true
	info.InventoryTimestamp = &s.inventoryDate
	return
}
