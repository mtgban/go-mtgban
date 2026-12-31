// Package arcanafrisia scrapes Arcana Frisia.
package arcanafrisia

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// The set walk is some 1,200 small pages, read two at a time.
const defaultConcurrency = 2

// Arcanafrisia prices what Arcana Frisia buys; they publish no sale prices.
type Arcanafrisia struct {
	logCallback    mtgban.LogCallbackFunc
	maxConcurrency int
	client         *http.Client

	backend *matcher.Backend

	buylistDate time.Time
	buylist     mtgban.BuylistRecord
}

// NewScraper returns a buylist scraper matching against b.
func NewScraper(b *matcher.Backend) *Arcanafrisia {
	af := Arcanafrisia{backend: b}
	af.buylist = mtgban.BuylistRecord{}
	af.client = mtgban.NewHTTPClient()
	af.maxConcurrency = defaultConcurrency
	return &af
}

func (af *Arcanafrisia) printf(format string, a ...any) {
	if af.logCallback != nil {
		af.logCallback("[AF] "+format, a...)
	}
}

// afCondition maps the store's grades onto our own; it grades on
// Cardmarket's four steps, NM, EX, GD and PL, with PL below GD read as HP,
// so it keeps its own table.
func afCondition(s string) (mtgban.Condition, error) {
	switch s {
	case "NM":
		return mtgban.NM, nil
	case "EX":
		return mtgban.SP, nil
	case "GD":
		return mtgban.MP, nil
	case "PL":
		return mtgban.HP, nil
	default:
		return "", fmt.Errorf("unknown condition %q", s)
	}
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (af *Arcanafrisia) Load(ctx context.Context) error {
	rate, err := mtgban.GetExchangeRate(ctx, "EUR")
	if err != nil {
		return err
	}

	feed, cut, err := GetBuylist(ctx, af.client)
	if err != nil {
		return err
	}
	af.printf("Found %d buylist entries in the feed", len(feed))
	if cut {
		af.printf("buylist feed was cut short after %d complete entries", len(feed))
	}

	cards, err := af.walkSets(ctx)
	if err != nil {
		return err
	}
	af.printf("Found %d offers in the set pages", len(cards))

	af.price(withFeed(cards, feed), rate)

	af.buylistDate = time.Now()

	return nil
}

// walkSets reads the offers of every set, failing unless all of them are read,
// as a partial list would be published as the whole buylist.
func (af *Arcanafrisia) walkSets(ctx context.Context) ([]Card, error) {
	sets, err := getSets(ctx, af.client)
	if err != nil {
		return nil, err
	}

	var cards []Card
	lost := mtgban.WorkerPool(ctx, af.maxConcurrency, sets,
		func(ctx context.Context, path string, results chan<- []Card) error {
			offers, err := getSet(ctx, af.client, path)
			if err != nil {
				return err
			}
			results <- offers
			return nil
		},
		func(offers []Card) {
			cards = append(cards, offers...)
		},
		af.printf,
	)
	if lost > 0 {
		return nil, fmt.Errorf("%d of %d sets could not be read", lost, len(sets))
	}
	// Nothing bought anywhere means the pages changed, not the store's mind
	if len(cards) == 0 {
		return nil, fmt.Errorf("no offer found in %d sets", len(sets))
	}
	return cards, nil
}

// withFeed adds to the set pages' offers the ones only the feed has: the lower
// grades, and the second finish of a card bought in both.
func withFeed(cards, feed []Card) []Card {
	type offer struct{ id, finish, condition string }
	held := map[offer]bool{}
	for _, card := range cards {
		held[offer{card.ScryfallID, card.Finish, card.Condition}] = true
	}
	for _, card := range feed {
		if !held[offer{card.ScryfallID, card.Finish, card.Condition}] {
			cards = append(cards, card)
		}
	}
	return cards
}

// price records the cards at rate to USD, each by its Scryfall id.
func (af *Arcanafrisia) price(cards []Card, rate float64) {
	for _, card := range cards {
		cardID, err := af.backend.MatchID(card.ScryfallID, card.Finish == "foil")
		if err != nil {
			if !af.backend.IsToken(card.Name) {
				af.printf("%v: %s %s (%s)", err, card.ScryfallID, card.Name, card.SetCode)
			}
			continue
		}

		cond, err := afCondition(card.Condition)
		if err != nil {
			af.printf("unsupported %s condition", card.Condition)
			continue
		}

		out := &mtgban.BuylistEntry{
			Conditions: cond,
			BuyPrice:   card.PriceEUR * rate,
			Quantity:   card.BuyLimit,
			URL:        card.URL,
		}
		err = af.buylist.AddRelaxed(cardID, out)
		if err != nil {
			af.printf("%v", err)
		}
	}
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (af *Arcanafrisia) Buylist() mtgban.BuylistRecord {
	return af.buylist
}

// Info describes this scraper. See mtgban.Scraper.
func (af *Arcanafrisia) Info() (info mtgban.ScraperInfo) {
	info.Name = "Arcana Frisia"
	info.Shorthand = "AF"
	info.Family = "AF"
	info.CountryFlag = "EU"
	info.BuylistTimestamp = &af.buylistDate
	info.Game = af.backend.Game
	return
}
