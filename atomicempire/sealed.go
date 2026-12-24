package atomicempire

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/mtgban/go-mtgban/internal/sealedname"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// sealedCategory is the shop's id of the sealed packs and boxes of every game.
const sealedCategory = 2914

// makers are who the shop says makes each game, which is all it says of the
// game of a Magic product. It sells other games' too, all of it sold out or
// for pickup in the store.
var makers = map[matcher.Game]string{
	matcher.GameMagic:   "Wizards of the Coast",
	matcher.GameLorcana: "Ravensburger",
}

// item is a product other than a single.
type item struct {
	id    string
	name  string
	maker string
	price float64
	// pickup is one that is only sold in the store.
	pickup bool
}

func (i *item) url() string {
	return storeURL + "/Item/" + i.id
}

// itemsURL is a page of the sealed product in stock, from page 0.
func (c *client) itemsURL(page int) string {
	q := url.Values{
		"cat":     {strconv.Itoa(sealedCategory)},
		"instock": {"1"},
		"sz":      {strconv.Itoa(pageSize)},
		"pg":      {strconv.Itoa(page)},
	}
	return c.url + "/Item/List?" + q.Encode()
}

// items returns the sealed product in stock, of every game.
func (c *client) items(ctx context.Context) ([]item, error) {
	var all []item
	seen := map[string]bool{}
	for page := 0; ; page++ {
		body, err := c.get(ctx, c.itemsURL(page))
		if err != nil {
			return nil, fmt.Errorf("page %d: %w", page, err)
		}
		items, total, err := parseItems(body)
		body.Close()
		if err != nil {
			return nil, fmt.Errorf("page %d: %w", page, err)
		}
		for _, i := range items {
			if !seen[i.id] {
				seen[i.id] = true
				all = append(all, i)
			}
		}
		if len(items) == 0 && page*pageSize < total {
			return nil, fmt.Errorf("page %d: empty, of %d products", page, total)
		}
		if (page+1)*pageSize >= total {
			return all, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(c.pause):
		}
	}
}

// parseItems reads a page of results and how many products there are in all.
func parseItems(r io.Reader) ([]item, int, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, 0, err
	}
	total, err := readTotal(doc)
	if err != nil {
		return nil, 0, err
	}
	var items []item
	doc.Find("div.item-row").Each(func(_ int, s *goquery.Selection) {
		link := s.Find("h5 a[href]").First()
		path, _ := link.Attr("href")
		i := item{
			id:     strings.TrimPrefix(path, "/Item/"),
			name:   strings.TrimSpace(link.Text()),
			maker:  strings.TrimSpace(s.Find(`h5 a[href*="dev="]`).Text()),
			pickup: s.Find(".pickup-only").Length() > 0,
		}
		i.price, _ = matcher.ParsePrice(strings.TrimSpace(s.Find("div.price strong").First().Text()))
		items = append(items, i)
	})
	return items, total, nil
}

// Sealed prices the sealed product of one game the shop sells.
type Sealed struct {
	logCallback mtgban.LogCallbackFunc

	backend *matcher.Backend
	client  *client
	placer  *sealedname.Placer

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord
}

func newSealedScraper(b *matcher.Backend) *Sealed {
	s := &Sealed{backend: b, inventory: mtgban.InventoryRecord{}}
	s.client = newClient(s.printf)
	s.placer = sealedname.NewPlacer(b, "atomicempireId", s.printf)
	return s
}

func (s *Sealed) printf(format string, a ...any) {
	if s.logCallback != nil {
		s.logCallback("[AESealed] "+format, a...)
	}
}

// price records what each matched product of the game sells for.
func (s *Sealed) price(items []item) {
	var sold []item
	var listings []sealedname.Listing
	for _, i := range items {
		if i.maker != makers[s.backend.Game] || i.pickup || i.price <= 0 {
			continue
		}
		sold = append(sold, i)
		listings = append(listings, sealedname.Listing{ID: i.id, Title: i.name, Dearest: i.price})
	}
	s.placer.Price(listings, func(uuid string, i int) bool { return s.add(uuid, &sold[i]) })
}

func (s *Sealed) add(uuid string, i *item) bool {
	err := s.inventory.AddUnique(uuid, &mtgban.InventoryEntry{
		Conditions: mtgban.NM,
		Price:      i.price,
		URL:        i.url(),
		OriginalID: i.id,
	})
	if err != nil {
		s.printf("%s %q: %v", i.id, i.name, err)
		return false
	}
	return true
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (s *Sealed) Load(ctx context.Context) error {
	items, err := s.client.items(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err)
	}
	s.price(items)
	if len(s.inventory) == 0 {
		return fmt.Errorf("%w: nothing priced over %d products", mtgban.ErrInventoryLoad, len(items))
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
	info.Name = "Atomic Empire"
	info.Shorthand = "AESealed"
	info.Family = "AE"
	info.Game = s.backend.Game
	info.SealedMode = true
	info.NoQuantityInventory = true
	info.InventoryTimestamp = &s.inventoryDate
	return
}
