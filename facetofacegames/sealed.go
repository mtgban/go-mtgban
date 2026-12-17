package facetofacegames

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// sealedGames names the game a sealed row files its product under. Flesh
// and Blood's and Palworld's rows carry no TCGplayer id to match by.
var sealedGames = map[matcher.Game]string{
	matcher.GameMagic:     "Magic: The Gathering",
	matcher.GamePokemon:   "Pokemon",
	matcher.GameYuGiOh:    "Yu-Gi-Oh!",
	matcher.GameLorcana:   "Lorcana",
	matcher.GameOnePiece:  "One Piece",
	matcher.GameRiftbound: "Riftbound",
}

// Sealed prices one game's sealed product.
type Sealed struct {
	logCallback    mtgban.LogCallbackFunc
	partner        string
	disableRetail  bool
	disableBuylist bool

	backend *matcher.Backend
	client  *Client
	game    string

	inventoryDate time.Time
	buylistDate   time.Time
	inventory     mtgban.InventoryRecord
	buylist       mtgban.BuylistRecord
}

// NewScraperSealed returns a scraper pricing the sealed product of b's game,
// reading the export with the partner key.
func NewScraperSealed(b *matcher.Backend, key string) (*Sealed, error) {
	game, found := sealedGames[b.Game]
	if !found {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	return &Sealed{
		backend:   b,
		client:    NewClient(key),
		game:      game,
		inventory: mtgban.InventoryRecord{},
		buylist:   mtgban.BuylistRecord{},
	}, nil
}

// SetConfig applies options after the scraper was built. See
// mtgban.ScraperConfig.
func (s *Sealed) SetConfig(opt mtgban.ScraperOptions) {
	s.disableRetail = opt.DisableRetail
	s.disableBuylist = opt.DisableBuylist
}

func (s *Sealed) printf(format string, a ...any) {
	if s.logCallback != nil {
		s.logCallback("[F2FSealed] "+format, a...)
	}
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (s *Sealed) Load(ctx context.Context) error {
	rate, err := mtgban.GetExchangeRate(ctx, "CAD")
	if err != nil {
		return err
	}
	rows, err := s.client.Prices(ctx, GameSealed)
	if err != nil {
		return err
	}
	s.price(rows, rate)
	if !s.disableRetail {
		s.inventoryDate = time.Now()
	}
	if !s.disableBuylist {
		s.buylistDate = time.Now()
	}
	return nil
}

// price records the rows of this scraper's game, at rate to USD. Only a
// product the datastore files alone under the row's TCGplayer id is priced.
func (s *Sealed) price(rows []Row, rate float64) {
	products := s.backend.BuildSealedProductMap("tcgplayerProductId")
	var total, found int
	skipped := map[string]int{}
	for _, row := range rows {
		if row.Game != s.game {
			continue
		}
		total++
		if (s.disableRetail || row.Sell == 0 || row.Qty == 0) && (s.disableBuylist || row.Buy == 0) {
			skipped["with nothing to price"]++
			continue
		}
		if row.TCGplayerID == "" {
			skipped["without an id"]++
			continue
		}
		// A miniature of a deck carries the id of the deck itself.
		if strings.HasPrefix(row.Name, "World's Smallest") {
			skipped["of a miniature"]++
			continue
		}
		tcgID, err := strconv.Atoi(row.TCGplayerID)
		if err != nil || len(products[tcgID]) != 1 {
			skipped["of an id naming no one product"]++
			continue
		}
		uuid := products[tcgID][0]
		found++
		link := siteLink(affiliateLink(row.ShopifyURL, s.partner), "buy")

		if !s.disableRetail && row.Sell > 0 && row.Qty > 0 {
			err := s.inventory.AddUnique(uuid, &mtgban.InventoryEntry{
				Quantity:   row.Qty,
				Price:      row.Sell * rate,
				URL:        link,
				OriginalID: row.TCGplayerID,
			})
			if err != nil {
				s.printf("%v", err)
			}
		}
		if !s.disableBuylist && row.Buy > 0 {
			var ratio float64
			if row.Sell > 0 {
				ratio = row.Buy / row.Sell * 100
			}
			err := s.buylist.AddUnique(uuid, &mtgban.BuylistEntry{
				BuyPrice:   row.Buy * rate,
				PriceRatio: ratio,
				URL:        siteLink(affiliateLink(row.ShopifyURL, s.partner), "sell"),
				OriginalID: row.TCGplayerID,
			})
			if err != nil {
				s.printf("%v", err)
			}
		}
	}
	s.printf("Found %d products over %d rows", found, total)
	if len(skipped) > 0 {
		s.printf("Skipped rows: %s", skipCounts(skipped))
	}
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
	info.Name = "Face to Face Games"
	info.Shorthand = "F2FSealed"
	info.Family = family
	info.CountryFlag = "CA"
	info.InventoryTimestamp = &s.inventoryDate
	info.BuylistTimestamp = &s.buylistDate
	// Store credit is 30% more than the cash offer.
	info.CreditMultiplier = 1.3
	info.SealedMode = true
	info.Game = s.backend.Game
	return
}
