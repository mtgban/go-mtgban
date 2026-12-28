// Package cardsphere scrapes Cardsphere, whose prices come from standing
// offers rather than listings.
package cardsphere

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	baseURL     = "https://www.cardsphere.com/cards/"
	csPageSize  = 100
	csMaxOffset = 10000
	csPageDelay = 3 * time.Second
)

// grades maps the site's conditions to ours, with the share of the Near Mint
// index the site values each at.
var grades = map[int]struct {
	condition mtgban.Condition
	factor    float64
}{
	40: {mtgban.NM, 1},
	30: {mtgban.SP, 0.9},
	20: {mtgban.MP, 0.75},
	10: {mtgban.HP, 0.6},
}

// Cardsphere prices what Cardsphere's members offer to pay, which is a set of
// standing offers rather than a storefront's buylist.
type Cardsphere struct {
	logCallback mtgban.LogCallbackFunc
	buylistDate time.Time

	backend *matcher.Backend

	client  *Client
	buylist mtgban.BuylistRecord

	// printings maps a site id, which names a printing in one finish, to ours
	printings map[printingKey]string
}

type printingKey struct {
	id     string
	etched bool
}

// indexPrintings maps every site id the datastore holds. A set's copies, in
// another language or not, share their original's ids: the first English
// printing keeps each.
func indexPrintings(b *matcher.Backend) map[printingKey]string {
	printings := map[printingKey]string{}
	english := map[string]bool{}
	for _, uuid := range b.GetUUIDs() {
		co, err := b.GetUUID(uuid)
		if err != nil {
			continue
		}
		tag := "cardsphereId"
		if co.Foil || co.Etched {
			tag = "cardsphereFoilId"
		}
		key := printingKey{co.Identifiers[tag], co.Etched}
		if key.id == "" {
			continue
		}
		held, found := printings[key]
		if found && (english[held] || co.Language != "English") {
			continue
		}
		printings[key] = uuid
		english[uuid] = co.Language == "English"
	}
	return printings
}

// NewScraper returns a scraper matching against b, authenticated with the
// value of the site's cardsphere-remember-5 cookie.
func NewScraper(b *matcher.Backend, remember string) *Cardsphere {
	cs := Cardsphere{backend: b}
	cs.buylist = mtgban.BuylistRecord{}
	cs.client = NewClient(remember)
	return &cs
}

func (cs *Cardsphere) printf(format string, a ...any) {
	if cs.logCallback != nil {
		cs.logCallback("[CS] "+format, a...)
	}
}

// addBulkPrintings maps the site ids the datastore lacks, through the Scryfall
// id the site's own pricing file gives each.
func (cs *Cardsphere) addBulkPrintings(bulk []BulkPrinting) {
	for i := range bulk {
		id := strconv.Itoa(bulk[i].CardsphereID)
		_, plain := cs.printings[printingKey{id, false}]
		_, etched := cs.printings[printingKey{id, true}]
		if plain || etched || bulk[i].ScryfallID == "" {
			continue
		}
		cardID := cs.matchBulk(&bulk[i])
		if cardID != "" {
			cs.printings[printingKey{id, false}] = cardID
		}
	}
}

// matchBulk returns the printing a row names, or nothing when the datastore
// does not have it in that finish.
func (cs *Cardsphere) matchBulk(row *BulkPrinting) string {
	if row.Finish != "F" && row.Finish != "N" {
		return ""
	}
	foil := row.Finish == "F"
	cardID, err := cs.backend.MatchID(row.ScryfallID, foil, foil && strings.Contains(row.SetName, "Etched"))
	if err != nil {
		return ""
	}
	co, err := cs.backend.GetUUID(cardID)
	if err != nil || (co.Foil || co.Etched) != foil {
		return ""
	}
	return cardID
}

// gradePrices returns what an offer pays at each condition it accepts, in
// cents, or nothing when it does not say. MaxOffer is the price of the best
// condition and MinOffer that of the worst. Those between follow the index,
// unless the member capped the price, and never pay less than MinOffer.
//
// An offer may cover several printings of a card. Its two ends then belong to
// different printings, unless they all share one index.
func gradePrices(offer *OfferList) map[mtgban.Condition]float64 {
	var best, worst float64
	for _, cond := range offer.Conditions {
		factor := grades[cond].factor
		best = max(best, factor)
		if worst == 0 || factor < worst {
			worst = factor
		}
	}
	if worst == 0 {
		return nil
	}
	// The site lists a printing it has no price for at a cent, and takes no
	// offer on it: the card's own page shows none
	if offer.MaxIndex <= 1 {
		return nil
	}
	// The site rounds each index down to a cent
	if math.Abs(float64(offer.MinIndex)-float64(offer.MaxIndex)*worst/best) > 1.01 {
		return nil
	}

	prices := map[mtgban.Condition]float64{}
	for _, cond := range offer.Conditions {
		grade := grades[cond]
		price := float64(offer.MaxOffer) * grade.factor / best
		prices[grade.condition] = max(price, float64(offer.MinOffer))
	}
	return prices
}

// addOffers files the offers of one page, keeping the best one per condition.
func (cs *Cardsphere) addOffers(offers []OfferList) {
	for i := range offers {
		offer := &offers[i]

		// A card sold both foil and etched can hold one id for the two, told
		// apart by the set. Elsewhere the id alone names the printing.
		id := strconv.Itoa(offer.MasterID)
		etched := len(offer.Sets) > 0 && strings.Contains(offer.Sets[0].Name, "Etched")
		cardID, found := cs.printings[printingKey{id, etched}]
		if !found {
			cardID, found = cs.printings[printingKey{id, !etched}]
		}
		if !found {
			continue
		}

		var priceRatio float64
		if offer.MaxIndex > 0 {
			priceRatio = float64(offer.MaxOffer) / float64(offer.MaxIndex) * 100
		}

		offer.Conditions = slices.DeleteFunc(offer.Conditions, func(cond int) bool {
			_, found := grades[cond]
			if !found {
				cs.printf("unsupported %d condition", cond)
			}
			return !found
		})
		for condition, cents := range gradePrices(offer) {
			if int(cents) > offer.Balance {
				continue
			}
			// Account for processing fees and cash out fee
			price := cents / 100 * 0.87

			beaten := slices.ContainsFunc(cs.buylist[cardID], func(entry mtgban.BuylistEntry) bool {
				return entry.Conditions == condition && entry.BuyPrice >= price
			})
			if beaten {
				continue
			}
			cs.buylist[cardID] = slices.DeleteFunc(cs.buylist[cardID], func(entry mtgban.BuylistEntry) bool {
				return entry.Conditions == condition
			})

			err := cs.buylist.AddRelaxed(cardID, &mtgban.BuylistEntry{
				BuyPrice:   price,
				Conditions: condition,
				Quantity:   offer.Quantity,
				PriceRatio: priceRatio,
				URL:        fmt.Sprintf("%s%d", baseURL, offer.MasterID),
				VendorName: offer.UserDisplay,
			})
			if err != nil {
				cs.printf("%v", err)
			}
		}
	}
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (cs *Cardsphere) Load(ctx context.Context) error {
	cs.printings = indexPrintings(cs.backend)
	bulk, err := cs.client.GetBulkPrintings(ctx)
	if err != nil {
		cs.printf("bulk file: %v", err)
	}
	cs.addBulkPrintings(bulk)

	var lost int
	for offset := 0; offset < csMaxOffset; offset += csPageSize {
		offers, err := cs.client.GetOfferList(ctx, offset)
		// Every later page would be refused too
		if errors.Is(err, ErrNotAuthenticated) {
			return fmt.Errorf("%w: %w", mtgban.ErrBuylistLoad, err)
		}
		if err != nil {
			cs.printf("offset %d: %v", offset, err)
			lost++
		} else if len(offers) == 0 {
			break
		}
		cs.addOffers(offers)

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(csPageDelay):
		}
	}
	if lost > 0 {
		cs.printf("Lost %d pages", lost)
	}
	if len(cs.buylist) == 0 {
		return fmt.Errorf("%w: no offers found", mtgban.ErrBuylistLoad)
	}

	cs.buylistDate = time.Now()

	return nil
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (cs *Cardsphere) Buylist() mtgban.BuylistRecord {
	return cs.buylist
}

// Info describes this scraper. See mtgban.Scraper.
func (cs *Cardsphere) Info() (info mtgban.ScraperInfo) {
	info.Name = "Cardsphere"
	info.Shorthand = "CS"
	info.Family = "CS"
	// Rebuild the cash out fee
	info.CreditMultiplier = 1.1
	info.BuylistTimestamp = &cs.buylistDate
	info.Game = cs.backend.Game
	return
}
