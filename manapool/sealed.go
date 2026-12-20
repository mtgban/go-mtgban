package manapool

import (
	"context"
	"net/url"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// Sealed prices Mana Pool's sealed product.
type Sealed struct {
	logCallback mtgban.LogCallbackFunc
	partner     string

	backend *matcher.Backend

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord
}

// NewScraperSealed returns a sealed scraper matching against b.
func NewScraperSealed(b *matcher.Backend) *Sealed {
	mp := Sealed{backend: b}
	mp.inventory = mtgban.InventoryRecord{}
	return &mp
}

func (mp *Sealed) printf(format string, a ...any) {
	if mp.logCallback != nil {
		mp.logCallback("[MPSealed] "+format, a...)
	}
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (mp *Sealed) Load(ctx context.Context) error {
	pricelist, err := GetSealedList(ctx)
	if err != nil {
		return err
	}

	mp.printf("Found %d prices", len(pricelist))

	var foundProduct int

	productMap := mp.backend.BuildSealedProductMap("tcgplayerProductId")
	for _, sealed := range pricelist {
		uuids := productMap[sealed.TcgplayerProductID]
		if len(uuids) == 0 {
			uuids = mp.byName(sealed)
		}
		if len(uuids) == 0 {
			mp.printf("no product for %q (%s, id %d)", sealed.Name, sealed.SetCode, sealed.TcgplayerProductID)
			continue
		}

		foundProduct++

		// Build URL
		u, err := url.Parse(sealed.URL)
		if err != nil {
			mp.printf("%v", err)
			continue
		}
		v := url.Values{}
		if mp.partner != "" {
			v.Set("ref", mp.partner)
		}
		u.RawQuery = v.Encode()

		out := &mtgban.InventoryEntry{
			Price:     float64(sealed.LowPrice) / 100.0,
			Available: sealed.AvailableQuantity,
			URL:       u.String(),
		}
		// A foil drop sharing the plain one's id comes after it
		err = mp.inventory.AddUnique(uuids[0], out)
		if err != nil {
			mp.printf("%v", err)
		}
	}

	perc := float64(foundProduct) * 100 / float64(len(pricelist))
	mp.printf("Found %d products over %d items (%.02f%%)", foundProduct, len(pricelist), perc)

	mp.inventoryDate = time.Now()

	return nil
}

// byName answers the one product of the row's set named as the row is, for a
// row whose id finds no product. Two products answering is no answer.
func (mp *Sealed) byName(sealed Product) []string {
	var found []string
	for _, uuid := range mp.backend.GetSealedUUIDsInSet(sealed.SetCode) {
		co, err := mp.backend.GetUUID(uuid)
		if err == nil && matcher.Equals(co.Name, sealed.Name) {
			found = append(found, uuid)
		}
	}
	if len(found) != 1 {
		return nil
	}
	return found
}

// Inventory returns what Load collected. See mtgban.Seller.
func (mp *Sealed) Inventory() mtgban.InventoryRecord {
	return mp.inventory
}

// Info describes this scraper. See mtgban.Scraper.
func (mp *Sealed) Info() (info mtgban.ScraperInfo) {
	info.Name = "Mana Pool"
	info.Shorthand = "MPSealed"
	info.Family = family
	info.InventoryTimestamp = &mp.inventoryDate
	info.SealedMode = true
	info.NoQuantityInventory = true
	info.Game = mp.backend.Game
	return
}
