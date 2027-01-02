// Package shopify scrapes the card shops selling on Shopify, one table row each.
package shopify

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/internal/storefront"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// product and variant are what the readers read a listing from.
type (
	product = storefront.Product
	variant = storefront.Variant
)

func newClient(s store) *storefront.Client {
	client := storefront.New(mtgban.NewHTTPClient(
		mtgban.WithHTTPHeaderTimeout(30*time.Second),
		mtgban.WithHTTPTimeout(time.Minute),
	), s.url)
	client.Country = s.country
	return client
}

// Shopify prices the singles of one game a shop sells, converted to dollars at
// the day's rate.
type Shopify struct {
	logCallback mtgban.LogCallbackFunc

	backend *matcher.Backend
	store   store
	client  *storefront.Client

	// rates converts each currency to dollars, keyed in lower case.
	rates  map[string]float64
	quoted quoted

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord

	unread, refused int
}

func newScraper(b *matcher.Backend, s store) (*Shopify, error) {
	if s.games[b.Game] == "" {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	return &Shopify{
		backend:   b,
		store:     s,
		client:    newClient(s),
		inventory: mtgban.InventoryRecord{},
	}, nil
}

// read reads a listing and match finds its printing: Magic's have more to
// tell apart, and matchers of their own.
func (s *Shopify) read(p product, v variant) (listing, bool) {
	read := s.store.read
	if s.backend.Game != matcher.GameMagic {
		read = func(p product, v variant) (listing, bool) { return s.store.readGame(s.backend.Game, p, v) }
	}
	l, ok := read(p, v)
	l.image = p.Image.URL
	l.japanese = l.foreign && s.backend.Game == matcher.GameMagic && japaneseRE.MatchString(p.Title+" "+v.Title+" "+v.SKU)
	return l, ok
}

// "Krosan Grip (Japanese)", "Near Mint / Japanese" and "STA-116-JA-NF-3"
var japaneseRE = regexp.MustCompile(`\b(?:Japanese|JP|JA)\b`)

func (s *Shopify) match(l listing) (string, error) {
	if s.backend.Game == matcher.GameMagic {
		cardID, err := match(s.backend, l)
		if !l.foreign {
			return cardID, err
		}
		// A foreign copy is priced as the art printed in its language alone
		co, coErr := s.backend.GetUUID(cardID)
		if err != nil || coErr != nil || co.Language != "Japanese" {
			return "", matcher.ErrUnsupported
		}
		return cardID, nil
	}
	return matchGame(s.backend, l)
}

func (s *Shopify) printf(format string, a ...any) {
	if s.logCallback != nil {
		s.logCallback("["+s.store.shorthand+"] "+format, a...)
	}
}

func (s *Shopify) logError(err error, p product, v variant) {
	s.printf("%v", err)
	s.printf("%q | %s | %s", p.Title, v.Title, v.SKU)
	var alias *matcher.AliasingError
	if errors.As(err, &alias) {
		for _, probe := range alias.Probe() {
			co, _ := s.backend.GetUUID(probe)
			s.printf("- %s", co)
		}
	}
}

func (s *Shopify) processProduct(p product) {
	for _, v := range p.Variants.Nodes {
		if !v.AvailableForSale || v.Price.Amount <= 0 {
			continue
		}
		l, ok := s.read(p, v)
		if !ok {
			s.unread++
			s.printf("unread listing %q | %s | %s", p.Title, v.Title, v.SKU)
			continue
		}
		if l.skip || l.foreign && !l.japanese || l.signed {
			continue
		}
		cond, err := condition(l.grade)
		if err != nil {
			s.printf("unsupported %s condition", l.grade)
			continue
		}
		rate, found := s.rates[strings.ToLower(v.Price.CurrencyCode)]
		if !found {
			s.printf("no rate for %q", v.Price.CurrencyCode)
			continue
		}

		cardID, err := s.match(l)
		if errors.Is(err, matcher.ErrUnsupported) {
			continue
		}
		if err != nil {
			s.refused++
			s.logError(err, p, v)
			continue
		}

		id := lastPart(v.ID)
		err = s.inventory.Add(cardID, &mtgban.InventoryEntry{
			Conditions: cond,
			Price:      v.Price.Amount * rate,
			Quantity:   1,
			URL:        s.store.url + "/products/" + p.Handle + "?variant=" + id,
			OriginalID: lastPart(p.ID),
			InstanceID: id,
		})
		if err != nil {
			s.printf("%v", err)
			continue
		}
		s.quoted.add(v.Price.CurrencyCode)
	}
}

// quoted is the currencies a run's prices were quoted in.
type quoted map[string]bool

func (q *quoted) add(currency string) {
	if *q == nil {
		*q = quoted{}
	}
	(*q)[strings.ToUpper(currency)] = true
}

// describe names the currency on info where every price was quoted in the one.
func (q quoted) describe(info *mtgban.ScraperInfo, rates map[string]float64) {
	if len(q) != 1 || q["USD"] {
		return
	}
	for currency := range q {
		info.Currency, info.CurrencyRate = currency, rates[strings.ToLower(currency)]
	}
}

// lastPart reads the number closing a global id.
func lastPart(gid string) string {
	return gid[strings.LastIndex(gid, "/")+1:]
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (s *Shopify) Load(ctx context.Context) error {
	rates, err := mtgban.GetExchangeRates(ctx)
	if err != nil {
		return err
	}
	s.rates = rates
	return s.loadInventory(ctx)
}

func (s *Shopify) loadInventory(ctx context.Context) error {
	products := 0
	err := s.client.Products(ctx, "available_for_sale:true AND "+s.store.games[s.backend.Game], func(p product) {
		products++
		if p.Variants.PageInfo.HasNextPage {
			s.printf("%q has more than the %d variants read", p.Title, len(p.Variants.Nodes))
		}
		s.processProduct(p)
	})
	if err != nil {
		return fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err)
	}
	if len(s.inventory) == 0 {
		return fmt.Errorf("%w: no card priced over %d products", mtgban.ErrInventoryLoad, products)
	}
	s.printf("%d products, %d offers refused, %d unread", products, s.refused, s.unread)
	s.inventoryDate = time.Now()
	return nil
}

// Inventory returns what Load collected. See mtgban.Seller.
func (s *Shopify) Inventory() mtgban.InventoryRecord {
	return s.inventory
}

// Info describes this scraper. See mtgban.Scraper.
func (s *Shopify) Info() (info mtgban.ScraperInfo) {
	info.Name = s.store.name
	info.Shorthand = s.store.shorthand
	info.Family = s.store.shorthand
	info.Game = s.backend.Game
	info.CountryFlag = s.store.country
	info.DomesticOnly = s.store.domesticOnly
	info.NoQuantityInventory = true
	info.InventoryTimestamp = &s.inventoryDate
	s.quoted.describe(&info, s.rates)
	return
}
