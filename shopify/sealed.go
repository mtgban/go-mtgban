package shopify

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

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
	finder  *sealedFinder

	// productMap holds the datastore's products by the shop's id.
	productMap map[string]string

	// rates converts each currency to dollars, keyed in lower case.
	rates map[string]float64

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord
}

func newSealedScraper(b *matcher.Backend, s store) (*Sealed, error) {
	if s.sealed[b.Game] == "" {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	scraper := &Sealed{
		backend:    b,
		store:      s,
		client:     newClient(s.url),
		finder:     newSealedFinder(b),
		productMap: map[string]string{},
		inventory:  mtgban.InventoryRecord{},
	}
	for _, uuid := range b.GetSealedUUIDs() {
		co, err := b.GetUUID(uuid)
		if err != nil || co.Identifiers[s.sealedID()] == "" {
			continue
		}
		scraper.productMap[co.Identifiers[s.sealedID()]] = uuid
	}
	return scraper, nil
}

// sealedID is the identifier a datastore carries the shop's product id under.
func (s store) sealedID() string {
	return s.key + "Id"
}

func (s *Sealed) printf(format string, a ...any) {
	if s.logCallback != nil {
		s.logCallback("["+s.store.shorthand+"Sealed] "+format, a...)
	}
}

// matchProduct decides which datastore product a listing is: by the shop's id
// where the datastore has it, by name otherwise. A product holding an id of
// the shop's is another listing's.
func (s *Sealed) matchProduct(p product) mtgban.SealedMatch {
	id := lastPart(p.ID)
	match := mtgban.SealedMatch{StoreID: id, Name: p.Title}
	uuid, found := s.productMap[id]
	if found {
		match.UUID = uuid
		match.Via = mtgban.SealedByID
		return match
	}

	uuid, reason := s.finder.find(p, s.dearest(p))
	if reason == sealedOther || reason == sealedForeign {
		match.Via = mtgban.SealedSkipped
		match.Reason = reason
		return match
	}
	if reason == "" {
		co, err := s.backend.GetUUID(uuid)
		if err == nil && co.Identifiers[s.store.sealedID()] != "" {
			reason = sealedHeld
		}
	}
	if reason != "" {
		match.Via = mtgban.SealedRefused
		match.Reason = reason
		return match
	}
	match.UUID = uuid
	match.Via = mtgban.SealedByName
	return match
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
	matches := map[int]mtgban.SealedMatch{}
	names := map[int]string{}
	placed := map[int][]string{}
	named := map[string][]int{}
	dropped := map[string]int{}
	for _, p := range products {
		match := s.matchProduct(p)
		if match.UUID == "" {
			if match.Via == mtgban.SealedRefused {
				dropped[match.Reason]++
				s.printf("%s %q: %s", match.StoreID, match.Name, match.Reason)
			}
			continue
		}
		id, err := strconv.Atoi(match.StoreID)
		if err != nil {
			s.printf("%q: %v", p.Title, err)
			continue
		}
		matches[id] = match
		names[id] = p.Title
		placed[id] = []string{match.UUID}
		if match.Via == mtgban.SealedByName {
			named[match.UUID] = append(named[match.UUID], id)
		}
	}
	mtgban.DropSealedExtras(s.backend, names, placed, named, s.printf)

	priced := map[int]mtgban.SealedVia{}
	for _, p := range products {
		id, err := strconv.Atoi(lastPart(p.ID))
		if err != nil || len(placed[id]) == 0 {
			continue
		}
		if s.add(matches[id].UUID, p) {
			priced[id] = matches[id].Via
		}
	}
	for _, reason := range slices.Sorted(maps.Keys(dropped)) {
		s.printf("Dropped %d of %d products: %s", dropped[reason], len(products), reason)
	}
	byID, bridged, byName := mtgban.CountSealedVia(priced)
	s.printf("Priced %d products by id, %d through a bridge, %d by name", byID, bridged, byName)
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
	s.printf("Loaded %d sealed products", len(s.productMap))

	rates, err := mtgban.GetExchangeRates(ctx)
	if err != nil {
		return err
	}
	s.rates = rates

	var products []product
	err = s.client.products(ctx, "available_for_sale:true AND "+s.store.sealed[s.backend.Game], func(p product) {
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
