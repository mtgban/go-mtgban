package abugames

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// Sealed prices ABU Games' sealed product.
type Sealed struct {
	logCallback mtgban.LogCallbackFunc

	inventoryDate  time.Time
	buylistDate    time.Time
	maxConcurrency int

	productMap map[string]string
	client     *ABUClient
	backend    *matcher.Backend

	inventory mtgban.InventoryRecord
	buylist   mtgban.BuylistRecord
}

// sealedResult is what one sealed document yields.
type sealedResult struct {
	cardID     string
	invEntry   *mtgban.InventoryEntry
	buyEntry   *mtgban.BuylistEntry
	tradeEntry *mtgban.BuylistEntry

	// twin names the document a fresh pack pairs with, set only for a document
	// no product is filed under; the others carry the key they are known by
	twin string
	key  string

	err error
}

// sealedKey names a document by its edition and its own title, which says
// the language and print run that the display title leaves out.
func sealedKey(doc ABUCard, title string) string {
	return doc.SimpleTitle + "\x00" + title
}

// NewScraperSealed returns a sealed scraper.
func NewScraperSealed(b *matcher.Backend) *Sealed {
	abu := Sealed{}
	abu.inventory = mtgban.InventoryRecord{}
	abu.buylist = mtgban.BuylistRecord{}
	abu.maxConcurrency = defaultConcurrency
	abu.client = NewABUClient()
	abu.backend = b

	abu.productMap = map[string]string{}
	for _, uuid := range b.GetSealedUUIDs() {
		co, err := b.GetUUID(uuid)
		if err != nil {
			continue
		}
		id, found := co.Identifiers["abuId"]
		if !found {
			continue
		}
		abu.productMap[id] = co.UUID
	}
	return &abu
}

func (abu *Sealed) printf(format string, a ...any) {
	if abu.logCallback != nil {
		abu.logCallback("[ABUSealed] "+format, a...)
	}
}

func (abu *Sealed) processEntry(ctx context.Context, channel chan<- sealedResult, page int) error {
	response, err := abu.client.GetSealedProduct(ctx, page)
	if err != nil {
		return err
	}

	for _, doc := range response.Response.Docs {
		productID, found := abu.productMap[doc.ID]
		if !found {
			// MTGJSON files a booster pack under its loose document only,
			// so the fresh pack is priced on its loose twin's product
			if doc.SellQuantity > 0 && doc.SellPrice > 0 {
				channel <- sealedResult{
					twin: sealedKey(doc, doc.Title+" (Loose)"),
					invEntry: &mtgban.InventoryEntry{
						Price:      doc.SellPrice,
						Quantity:   doc.SellQuantity,
						URL:        sealedURL("/magic-the-gathering/packs", doc.DisplayTitle),
						OriginalID: doc.ID,
					},
				}
			}
			continue
		}

		var invEntry *mtgban.InventoryEntry
		var buyEntry *mtgban.BuylistEntry
		var tradeEntry *mtgban.BuylistEntry

		if doc.SellQuantity > 0 && doc.SellPrice > 0 {
			invEntry = &mtgban.InventoryEntry{
				Price:      doc.SellPrice,
				Quantity:   doc.SellQuantity,
				URL:        sealedURL("/magic-the-gathering/packs", doc.DisplayTitle),
				OriginalID: doc.ID,
			}
		}

		if doc.BuyQuantity > 0 && doc.BuyPrice > 0 {
			var priceRatio float64
			if doc.SellPrice > 0 {
				priceRatio = doc.BuyPrice / doc.SellPrice * 100
			}

			buyURL := sealedURL("/buylist/packs", doc.DisplayTitle)

			buyEntry = &mtgban.BuylistEntry{
				BuyPrice:   doc.BuyPrice,
				Quantity:   doc.BuyQuantity,
				PriceRatio: priceRatio,
				URL:        buyURL,
				OriginalID: doc.ID,
				VendorName: availableTraderNames[0],
			}

			if doc.SellPrice > 0 {
				priceRatio = doc.TradePrice / doc.SellPrice * 100
			}
			tradeEntry = &mtgban.BuylistEntry{
				BuyPrice:   doc.TradePrice,
				Quantity:   doc.BuyQuantity,
				PriceRatio: priceRatio,
				URL:        buyURL,
				OriginalID: doc.ID,
				VendorName: availableTraderNames[1],
			}
		}

		channel <- sealedResult{
			cardID:     productID,
			key:        sealedKey(doc, doc.Title),
			invEntry:   invEntry,
			buyEntry:   buyEntry,
			tradeEntry: tradeEntry,
		}
	}

	return nil
}

// sealedURL links to a search for title; this works differently than the
// singles search.
func sealedURL(path, title string) string {
	v := url.Values{}
	v.Set("search", title)
	u := url.URL{Scheme: "https", Host: "abugames.com", Path: path, RawQuery: v.Encode()}
	return u.String()
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (abu *Sealed) Load(ctx context.Context) error {
	count, err := abu.client.GetTotalSealedItems(ctx)
	if err != nil {
		return err
	}
	abu.printf("Parsing %d entries", count)

	pageNums := make([]int, 0, count/maxEntryPerRequest+1)
	for i := 0; i < count; i += maxEntryPerRequest {
		pageNums = append(pageNums, i)
	}

	var failed int
	known := map[string]string{}
	var fresh []sealedResult
	mtgban.WorkerPool(ctx, abu.maxConcurrency, pageNums,
		func(ctx context.Context, page int, results chan<- sealedResult) error {
			err := abu.processEntry(ctx, results, page)
			if err != nil {
				results <- sealedResult{err: err}
			}
			return nil
		},
		func(result sealedResult) {
			if result.err != nil {
				abu.printf("%v", result.err)
				failed++
				return
			}
			if result.twin != "" {
				fresh = append(fresh, result)
				return
			}
			known[result.key] = result.cardID
			if result.invEntry != nil {
				err := abu.inventory.AddRelaxed(result.cardID, result.invEntry)
				if err != nil {
					abu.printf("%s", err.Error())
				}
			}
			if result.buyEntry != nil {
				err := abu.buylist.AddRelaxed(result.cardID, result.buyEntry)
				if err != nil {
					abu.printf("%s", err.Error())
				}
			}
			if result.tradeEntry != nil {
				err := abu.buylist.AddRelaxed(result.cardID, result.tradeEntry)
				if err != nil {
					abu.printf("%s", err.Error())
				}
			}
		},
		abu.printf,
	)

	// A fresh pack fills a product only when nothing else priced it
	for _, result := range fresh {
		productID, found := known[result.twin]
		if !found || len(abu.inventory[productID]) > 0 {
			continue
		}
		err := abu.inventory.AddRelaxed(productID, result.invEntry)
		if err != nil {
			abu.printf("%s", err.Error())
		}
	}

	// A walk missing pages would publish part of the catalog as all of it
	err = ctx.Err()
	if err != nil {
		return err
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d pages failed, so the catalog is incomplete", failed, len(pageNums))
	}

	abu.inventoryDate = time.Now()
	abu.buylistDate = time.Now()

	return nil
}

// Inventory returns what Load collected. See mtgban.Seller.
func (abu *Sealed) Inventory() mtgban.InventoryRecord {
	return abu.inventory
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (abu *Sealed) Buylist() mtgban.BuylistRecord {
	return abu.buylist
}

// TraderNames names the sub-vendors this trader splits into. See
// mtgban.Trader.
func (abu *Sealed) TraderNames() []string {
	return availableTraderNames
}

var name2shorthandSealed = map[string]string{
	"ABU Games":          "ABUGamesSealed",
	"ABU Games (credit)": "ABUCreditSealed",
}

// InfoForScraper describes one of the sub-scrapers named above.
func (abu *Sealed) InfoForScraper(name string) mtgban.ScraperInfo {
	info := abu.Info()
	info.Name = name
	info.Shorthand = name2shorthandSealed[name]
	if info.Shorthand == "ABUCreditSealed" {
		info.CreditMultiplier = 1
	}
	return info
}

// Info describes this scraper. See mtgban.Scraper.
func (abu *Sealed) Info() (info mtgban.ScraperInfo) {
	info.Name = "ABU Games"
	info.Shorthand = "ABUSealed"
	info.Family = family
	info.InventoryTimestamp = &abu.inventoryDate
	info.BuylistTimestamp = &abu.buylistDate
	info.SealedMode = true
	info.Game = abu.backend.Game
	return
}
