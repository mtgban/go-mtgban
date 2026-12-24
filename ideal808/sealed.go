package ideal808

import (
	"context"
	"fmt"
	"time"

	"github.com/mtgban/go-mtgban/internal/sealedname"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// sealedGames are the games the shop has sealed product of. It files Flesh and
// Blood's too, all of it sold out.
var sealedGames = []matcher.Game{
	matcher.GameMagic,
	matcher.GameYuGiOh,
	matcher.GamePokemon,
	matcher.GameOnePiece,
	matcher.GameLorcana,
	matcher.GameGundam,
	matcher.GameRiftbound,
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
	s.placer = sealedname.NewPlacer(b, "tcgplayerProductId", s.printf)
	return s
}

func (s *Sealed) printf(format string, a ...any) {
	if s.logCallback != nil {
		s.logCallback("[IDEAL808Sealed] "+format, a...)
	}
}

// price records what each matched product sells for.
func (s *Sealed) price(products []product) {
	listings := make([]sealedname.Listing, len(products))
	for i, p := range products {
		listings[i] = sealedname.Listing{ID: p.tcgID, Title: p.name, Shelf: p.set, Dearest: p.price}
	}
	s.placer.Price(listings, func(uuid string, i int) bool { return s.add(uuid, products[i]) })
}

func (s *Sealed) add(uuid string, p product) bool {
	err := s.inventory.AddUnique(uuid, &mtgban.InventoryEntry{
		Conditions: mtgban.NM,
		Price:      p.price,
		Quantity:   p.quantity,
		URL:        retailURL + p.path,
		OriginalID: p.tcgID,
		InstanceID: p.id,
	})
	if err != nil {
		s.printf("%s %q: %v", p.id, p.name, err)
		return false
	}
	return true
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (s *Sealed) Load(ctx context.Context) error {
	var products []product
	err := s.client.products(ctx, retailURL, games[s.backend.Game], sealedType, func(p product) {
		if p.price > 0 && p.quantity > 0 {
			products = append(products, p)
		}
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
	info.Name = "Ideal808"
	info.Shorthand = "IDEAL808Sealed"
	info.Family = "IDEAL808"
	info.Game = s.backend.Game
	info.SealedMode = true
	info.InventoryTimestamp = &s.inventoryDate
	return
}
