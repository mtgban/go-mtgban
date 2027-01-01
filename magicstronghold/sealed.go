package magicstronghold

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/mtgban/go-mtgban/internal/sealedname"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// sealedType is the shop's id of all that is not a single.
const sealedType = 24

// sealedGrade is the one of an unopened product with nothing wrong with it.
const sealedGrade = "New"

// sealedCategories are where the shop files the sealed product of each game.
// Riftbound's has only been for pickup in the store.
var sealedCategories = map[matcher.Game][]string{
	matcher.GameMagic: {
		"MTG Booster Boxes",
		"MTG Booster Packs",
		"MTG Boxed Sets",
		"MTG Bundles",
		"MTG Pre-Release & Promo Packs",
		"MTG Preconstructed Decks",
		"Secret Lair Drops",
	},
	matcher.GamePokemon:       {"Pokémon TCG"},
	matcher.GameYuGiOh:        {"Yu-Gi-Oh!"},
	matcher.GameFleshAndBlood: {"Flesh and Blood TCG"},
	matcher.GameLorcana:       {"Disney Lorcana"},
	matcher.GameOnePiece:      {"One Piece CG"},
	matcher.GameGundam:        {"Gundam CG"},
}

// Sealed prices the sealed product of one game the shop sells and buys.
type Sealed struct {
	logCallback    mtgban.LogCallbackFunc
	disableRetail  bool
	disableBuylist bool

	backend *matcher.Backend
	client  *client
	placer  *sealedname.Placer
	// rate converts Canadian dollars to US ones.
	rate float64

	inventoryDate time.Time
	buylistDate   time.Time
	inventory     mtgban.InventoryRecord
	buylist       mtgban.BuylistRecord
}

func newSealedScraper(b *matcher.Backend) *Sealed {
	s := &Sealed{
		backend:   b,
		inventory: mtgban.InventoryRecord{},
		buylist:   mtgban.BuylistRecord{},
	}
	s.client = newClient(s.printf)
	s.placer = sealedname.NewPlacer(b, "magicstrongholdId", s.printf)
	return s
}

func (s *Sealed) printf(format string, a ...any) {
	if s.logCallback != nil {
		s.logCallback("[MSTRONGSealed] "+format, a...)
	}
}

// unopened is the variant of a product that is new, nil where it has none.
func (p *product) unopened() *variant {
	for i := range p.Variants {
		if p.Variants[i].Grade == sealedGrade {
			return &p.Variants[i]
		}
	}
	return nil
}

// price records what each matched product sells for, and what the shop pays.
func (s *Sealed) price(products []product) {
	var wanted []product
	var listings []sealedname.Listing
	for i := range products {
		p := products[i]
		v := p.unopened()
		if v == nil {
			continue
		}
		sells := !s.disableRetail && p.InStorePickupOnly == 0 && v.Quantity > 0 && v.Price > 0
		buys := !s.disableBuylist && p.buys()
		if !sells && !buys {
			continue
		}
		wanted = append(wanted, p)
		listings = append(listings, sealedname.Listing{ID: strconv.Itoa(p.ID), Title: p.Name, Dearest: v.Price * s.rate})
	}
	s.placer.Price(listings, func(uuid string, i int) bool { return s.add(uuid, &wanted[i]) })
}

// add records both halves of a product, and says whether it had one.
func (s *Sealed) add(uuid string, p *product) bool {
	v := p.unopened()
	var added bool
	if !s.disableRetail && p.InStorePickupOnly == 0 && v.Quantity > 0 && v.Price > 0 {
		err := s.inventory.AddUnique(uuid, &mtgban.InventoryEntry{
			Conditions: mtgban.NM,
			Price:      v.Price * s.rate,
			Quantity:   v.Quantity,
			URL:        p.url(),
			OriginalID: strconv.Itoa(p.ID),
			InstanceID: strconv.Itoa(v.ID),
		})
		if err != nil {
			s.printf("%d %q: %v", p.ID, p.Name, err)
		} else {
			added = true
		}
	}
	if !s.disableBuylist && p.buys() {
		var ratio float64
		if v.Price > 0 {
			ratio = p.BuyPrice / v.Price * 100
		}
		err := s.buylist.AddUnique(uuid, &mtgban.BuylistEntry{
			Conditions: mtgban.NM,
			BuyPrice:   p.BuyPrice * s.rate,
			PriceRatio: ratio,
			Quantity:   p.BuyLimit,
			URL:        p.url(),
			OriginalID: strconv.Itoa(p.ID),
		})
		if err != nil {
			s.printf("%d %q: %v", p.ID, p.Name, err)
		} else {
			added = true
		}
	}
	return added
}

// SetConfig picks the halves Load fetches. See mtgban.Scraper.
func (s *Sealed) SetConfig(opt mtgban.ScraperOptions) {
	s.disableRetail = opt.DisableRetail
	s.disableBuylist = opt.DisableBuylist
}

// load reads both halves, which the shop lists together.
func (s *Sealed) load(ctx context.Context) error {
	rate, err := mtgban.GetExchangeRate(ctx, "CAD")
	if err != nil {
		return err
	}
	s.rate = rate
	var products []product
	// The shop files some products in two categories
	seen := map[int]bool{}
	for i, category := range sealedCategories[s.backend.Game] {
		if i > 0 {
			err := s.client.sleep(ctx, s.client.pause)
			if err != nil {
				return err
			}
		}
		listings, err := s.client.listings(ctx, sealedType, category)
		if err != nil {
			return fmt.Errorf("%s: %w", category, err)
		}
		for _, p := range listings {
			if !seen[p.ID] {
				seen[p.ID] = true
				products = append(products, p)
			}
		}
	}
	s.price(products)
	return nil
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (s *Sealed) Load(ctx context.Context) error {
	if s.disableRetail && s.disableBuylist {
		return nil
	}
	err := s.load(ctx)
	var errs []error
	if !s.disableRetail {
		if err == nil && len(s.inventory) == 0 {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, errNothing))
		} else if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err))
		} else {
			s.inventoryDate = time.Now()
		}
	}
	if !s.disableBuylist {
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrBuylistLoad, err))
		} else {
			// The shop buys a few products of Magic's alone, and may buy none
			s.printf("%d products on the buylist", len(s.buylist))
			s.buylistDate = time.Now()
		}
	}
	return errors.Join(errs...)
}

// Inventory returns what Load collected. See mtgban.Seller.
func (s *Sealed) Inventory() mtgban.InventoryRecord {
	return s.inventory
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (s *Sealed) Buylist() mtgban.BuylistRecord {
	return s.buylist
}

// Info describes this scraper. See mtgban.Scraper.
func (s *Sealed) Info() (info mtgban.ScraperInfo) {
	info.Name = "Magic Stronghold"
	info.Shorthand = "MSTRONGSealed"
	info.Family = "MSTRONG"
	info.CountryFlag = "CA"
	info.Currency, info.CurrencyRate = "CAD", s.rate
	info.Game = s.backend.Game
	info.SealedMode = true
	info.InventoryTimestamp = &s.inventoryDate
	info.BuylistTimestamp = &s.buylistDate
	info.CreditMultiplier = creditMultiplier
	return
}
