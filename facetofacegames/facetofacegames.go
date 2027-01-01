// Package facetofacegames prices Face to Face Games, singles and sealed
// product, from the export its partner API publishes once a day.
package facetofacegames

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// family is the store every scraper in this package belongs to.
const family = "F2F"

// f2fGames names the export each game's singles are filed under.
var f2fGames = map[matcher.Game]string{
	matcher.GameMagic:     GameMagic,
	matcher.GamePokemon:   GamePokemon,
	matcher.GameLorcana:   GameLorcana,
	matcher.GameRiftbound: GameRiftbound,
	matcher.GameYuGiOh:    GameYuGiOh,
}

// FaceToFace prices the singles of one game.
type FaceToFace struct {
	logCallback    mtgban.LogCallbackFunc
	partner        string
	disableRetail  bool
	disableBuylist bool

	backend *matcher.Backend
	rate    float64
	client  *Client
	game    string

	inventoryDate time.Time
	buylistDate   time.Time
	inventory     mtgban.InventoryRecord
	buylist       mtgban.BuylistRecord
}

// NewScraper returns a scraper pricing the singles of b's game, reading the
// export with the partner key.
func NewScraper(b *matcher.Backend, key string) (*FaceToFace, error) {
	game, found := f2fGames[b.Game]
	if !found {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	return &FaceToFace{
		backend:   b,
		client:    NewClient(key),
		game:      game,
		inventory: mtgban.InventoryRecord{},
		buylist:   mtgban.BuylistRecord{},
	}, nil
}

// SetConfig applies options after the scraper was built. See
// mtgban.ScraperConfig.
func (f *FaceToFace) SetConfig(opt mtgban.ScraperOptions) {
	f.disableRetail = opt.DisableRetail
	f.disableBuylist = opt.DisableBuylist
}

func (f *FaceToFace) printf(format string, a ...any) {
	if f.logCallback != nil {
		f.logCallback("[F2F] "+format, a...)
	}
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (f *FaceToFace) Load(ctx context.Context) error {
	rate, err := mtgban.GetExchangeRate(ctx, "CAD")
	if err != nil {
		return err
	}
	f.rate = rate
	rows, err := f.client.Prices(ctx, f.game)
	if err != nil {
		return err
	}
	f.printf("Found %d rows", len(rows))
	f.price(rows, rate)
	// A foil's Played skips SP, and a better grade may be paid less.
	f.buylist.FloorGrades(true)
	if !f.disableRetail {
		f.inventoryDate = time.Now()
	}
	if !f.disableBuylist {
		f.buylistDate = time.Now()
	}
	return nil
}

// price records every row of the export, at rate to USD.
func (f *FaceToFace) price(rows []Row, rate float64) {
	pinProducts(f.backend.Game, rows)
	quoted := quotedFinishes(f.backend.Game, rows)
	skipped := map[string]int{}
	for _, row := range rows {
		if (f.disableRetail || row.Sell == 0 || row.Qty == 0) && (f.disableBuylist || row.Buy == 0) {
			skipped["with nothing to price"]++
			continue
		}

		cardID, err := resolve(f.backend, row, quoted)
		switch {
		case errors.Is(err, matcher.ErrUnsupported):
			continue
		case errors.Is(err, errNoID):
			skipped["without an id"]++
			continue
		case errors.Is(err, errNotHeld):
			skipped["of a printing the datastore lacks"]++
			continue
		case errors.Is(err, matcher.ErrCardUnknownID):
			skipped["of an id the datastore lacks"]++
			continue
		case err != nil:
			f.printf("%v: %s", err, row.DisplayTitle)
			continue
		}
		co, err := f.backend.GetUUID(cardID)
		if err != nil {
			continue
		}
		if f.backend.Game == matcher.GamePokemon && !titleWritesNumber(row.DisplayTitle, co.Number) {
			f.printf("id %s is %s %s, another number: %s", row.TCGplayerID, co.SetCode, co.Number, row.DisplayTitle)
			continue
		}
		grades, err := f2fConditions(row.Condition, co.Foil || co.Etched)
		if err != nil {
			f.printf("unsupported %s condition", row.Condition)
			continue
		}
		link := siteLink(affiliateLink(row.ShopifyURL, f.partner), "buy")
		sellLink := siteLink(affiliateLink(row.ShopifyURL, f.partner), "sell")

		// A copy on sale is listed once, at the best grade its row spans.
		if !f.disableRetail && row.Sell > 0 && row.Qty > 0 {
			err := f.inventory.AddUnique(cardID, &mtgban.InventoryEntry{
				Conditions: grades[0],
				Quantity:   row.Qty,
				Price:      row.Sell * rate,
				URL:        link,
				OriginalID: row.TCGplayerID,
			})
			if err != nil {
				f.printf("%v", err)
			}
		}
		for _, grade := range grades {
			if !f.disableBuylist && row.Buy > 0 {
				var ratio float64
				if row.Sell > 0 {
					ratio = row.Buy / row.Sell * 100
				}
				err := f.buylist.AddUnique(cardID, &mtgban.BuylistEntry{
					Conditions: grade,
					BuyPrice:   row.Buy * rate,
					PriceRatio: ratio,
					URL:        sellLink,
					OriginalID: row.TCGplayerID,
				})
				if err != nil {
					f.printf("%v", err)
				}
			}
		}
	}
	if len(skipped) > 0 {
		f.printf("Skipped rows: %s", skipCounts(skipped))
	}
}

// skipCounts words how many rows were passed over without a line of their
// own, by reason.
func skipCounts(skipped map[string]int) string {
	var counts []string
	for _, reason := range slices.Sorted(maps.Keys(skipped)) {
		counts = append(counts, fmt.Sprintf("%d %s", skipped[reason], reason))
	}
	return strings.Join(counts, ", ")
}

// f2fConditions reads the store's grade, best first. Its Played spans SP
// and MP, except on a foil, which is graded more strictly.
func f2fConditions(condition string, foil bool) ([]mtgban.Condition, error) {
	if condition == "Played" {
		if foil {
			return []mtgban.Condition{mtgban.MP}, nil
		}
		return []mtgban.Condition{mtgban.SP, mtgban.MP}, nil
	}
	grade, err := mtgban.ParseCondition(condition)
	if err != nil {
		return nil, err
	}
	return []mtgban.Condition{grade}, nil
}

// affiliateLink credits a product page's visit to the partner id:
// https://facetofacegames.com/products/<handle>?dt_id=<partner>.
func affiliateLink(shopifyURL, partner string) string {
	if shopifyURL == "" || partner == "" {
		return shopifyURL
	}
	return strings.TrimSuffix(shopifyURL, "/") + "?dt_id=" + partner
}

// siteLink asks the store to open a product page in its "buy" or "sell" mode;
// without the parameter it opens in the mode the visitor was last in. The
// store's pages act on "sell" alone.
func siteLink(link, site string) string {
	if link == "" {
		return ""
	}
	if strings.Contains(link, "?") {
		return link + "&site=" + site
	}
	return link + "?site=" + site
}

// Inventory returns what Load collected. See mtgban.Seller.
func (f *FaceToFace) Inventory() mtgban.InventoryRecord {
	return f.inventory
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (f *FaceToFace) Buylist() mtgban.BuylistRecord {
	return f.buylist
}

// Info describes this scraper. See mtgban.Scraper.
func (f *FaceToFace) Info() (info mtgban.ScraperInfo) {
	info.Name = "Face to Face Games"
	info.Shorthand = "F2F"
	info.Family = family
	info.CountryFlag = "CA"
	info.Currency, info.CurrencyRate = "CAD", f.rate
	info.InventoryTimestamp = &f.inventoryDate
	info.BuylistTimestamp = &f.buylistDate
	// Store credit is 30% more than the cash offer.
	info.CreditMultiplier = 1.3
	info.Game = f.backend.Game
	return
}
