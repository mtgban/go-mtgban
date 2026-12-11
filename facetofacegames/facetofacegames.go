// Package facetofacegames prices Face to Face Games, singles and sealed
// product, from the export its partner API publishes once a day.
package facetofacegames

import (
	"context"
	"errors"
	"fmt"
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
	rows, err := f.client.Prices(ctx, f.game)
	if err != nil {
		return err
	}
	f.printf("Found %d rows", len(rows))
	f.price(rows, rate)
	f.floorGrades()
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
	quoted := quotedFinishes(f.backend.Game, rows)
	for _, row := range rows {
		if (f.disableRetail || row.Sell == 0 || row.Qty == 0) && (f.disableBuylist || row.Buy == 0) {
			continue
		}

		cardID, err := resolve(f.backend, row, quoted)
		if errors.Is(err, errNoID) || errors.Is(err, errNotHeld) || errors.Is(err, matcher.ErrCardUnknownID) {
			continue
		}
		if err != nil {
			f.printf("%v: %s", err, row.DisplayTitle)
			continue
		}
		co, err := f.backend.GetUUID(cardID)
		if err != nil {
			continue
		}
		grades, err := f2fConditions(row.Condition, co.Foil || co.Etched)
		if err != nil {
			f.printf("unsupported %s condition", row.Condition)
			continue
		}
		link := affiliateLink(row.ShopifyURL, f.partner)
		sellLink := buylistLink(row.ShopifyURL, f.partner)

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

// floorGrades files every buylist grade at the best offer at it or below it,
// as abugames does: an offer on a grade also buys every better one, so a
// foil's SP, which its Played skips, takes that offer. A grade worse than
// the worst one offered stays empty.
func (f *FaceToFace) floorGrades() {
	floored := map[string][]mtgban.BuylistEntry{}
	for cardID, entries := range f.buylist {
		var out []mtgban.BuylistEntry
		var offer *mtgban.BuylistEntry
		var changed bool
		for _, grade := range slices.Backward(mtgban.FullGradeTags) {
			i := slices.IndexFunc(entries, func(e mtgban.BuylistEntry) bool {
				return e.Conditions == grade
			})
			if i >= 0 && (offer == nil || entries[i].BuyPrice >= offer.BuyPrice) {
				offer = &entries[i]
				out = append(out, *offer)
				continue
			}
			if offer == nil {
				continue
			}
			entry := *offer
			entry.Conditions = grade
			out = append(out, entry)
			changed = true
		}
		if changed {
			floored[cardID] = out
		}
	}
	for cardID, out := range floored {
		delete(f.buylist, cardID)
		for i := range out {
			err := f.buylist.AddRelaxed(cardID, &out[i])
			if err != nil {
				f.printf("%v", err)
			}
		}
	}
}

// affiliateLink appends the partner's referral path to a product page:
// https://facetofacegames.com/products/<handle>/MTGBAN?dt_id=<id>, the
// partner being "MTGBAN?dt_id=<id>".
func affiliateLink(shopifyURL, partner string) string {
	if shopifyURL == "" || partner == "" {
		return shopifyURL
	}
	return strings.TrimSuffix(shopifyURL, "/") + "/" + strings.TrimPrefix(partner, "/")
}

// buylistLink is a retail link that opens the product in the store's sell
// mode, which a plain link opens only if the visitor was last in it.
func buylistLink(shopifyURL, partner string) string {
	link := affiliateLink(shopifyURL, partner)
	if link == "" {
		return ""
	}
	if strings.Contains(link, "?") {
		return link + "&site=sell"
	}
	return link + "?site=sell"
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
	info.InventoryTimestamp = &f.inventoryDate
	info.BuylistTimestamp = &f.buylistDate
	// Store credit is 30% more than the cash offer.
	info.CreditMultiplier = 1.3
	info.Game = f.backend.Game
	return
}
