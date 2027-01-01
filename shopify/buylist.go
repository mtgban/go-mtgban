package shopify

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/internal/storepass"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

const buylistConcurrency = 4

// storepassLines are the names StorePass gives the games.
var storepassLines = map[matcher.Game]string{
	matcher.GameMagic:         "Magic: the Gathering",
	matcher.GameFleshAndBlood: "Flesh And Blood",
	matcher.GameGundam:        "Gundam",
	matcher.GameLorcana:       "Lorcana",
	matcher.GameOnePiece:      "One Piece",
	matcher.GamePokemon:       "Pokemon",
	matcher.GameRiftbound:     "Riftbound",
	matcher.GameYuGiOh:        "YuGiOh",
}

// credits is what store credit pays over cash. The rate varies by offer, and
// this is the average by value; the other games' is 1.25.
var credits = map[matcher.Game]float64{
	matcher.GameMagic:    1.15,
	matcher.GameOnePiece: 1.15,
	matcher.GamePokemon:  1.2,
}

// buyer is a shop whose buylist is read beside its singles. StorePass serves
// it, with the products as the shop itself lists them.
type buyer struct {
	*Shopify

	disableRetail, disableBuylist bool

	line      string
	storepass *storepass.Client

	buylistDate time.Time
	buylist     mtgban.BuylistRecord
}

func newBuyer(s *Shopify) (*buyer, error) {
	line := storepassLines[s.backend.Game]
	if line == "" {
		return nil, fmt.Errorf("unsupported game %q", s.backend.Game)
	}
	return &buyer{
		Shopify:   s,
		line:      line,
		storepass: storepass.NewClient(s.store.buylistURL, s.store.storepassID, line).Paced(),
		buylist:   mtgban.BuylistRecord{},
	}, nil
}

// SetConfig picks the halves to run. See mtgban.ScraperConfig.
func (b *buyer) SetConfig(opt mtgban.ScraperOptions) {
	b.disableRetail = opt.DisableRetail
	b.disableBuylist = opt.DisableBuylist
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (b *buyer) Load(ctx context.Context) error {
	rates, err := mtgban.GetExchangeRates(ctx)
	if err != nil {
		return err
	}
	b.rates = rates

	var errs []error
	if !b.disableRetail {
		errs = append(errs, b.loadInventory(ctx))
	}
	if !b.disableBuylist {
		err := b.loadBuylist(ctx)
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrBuylistLoad, err))
		}
	}
	return errors.Join(errs...)
}

func (b *buyer) loadBuylist(ctx context.Context) error {
	b.refused, b.unread = 0, 0

	crawler := storepass.Crawler{
		Client:         b.storepass,
		MaxConcurrency: buylistConcurrency,
		Strict:         true,
		Counted:        true,
		Logf:           b.printf,
	}
	seen, err := crawler.Crawl(ctx, storepass.ModeBuylist, b.processOffers)
	if err != nil {
		return err
	}
	if len(b.buylist) == 0 {
		return fmt.Errorf("no offer over %d products", seen)
	}
	b.printf("buylist: %d products, %d refused, %d unread", seen, b.refused, b.unread)
	b.buylistDate = time.Now()
	return nil
}

// processOffers files what the shop pays for each grade of one product.
func (b *buyer) processOffers(sp storepass.Product) {
	if sp.ProductType != "Single" || len(sp.RetailVariants) == 0 {
		return
	}
	// The offer states its finish, which some tags contradict
	p := product{Title: sp.DisplayName, Vendor: sp.Vendor}
	p.Image.URL = sp.ImageURL
	v := variant{SKU: sp.RetailVariants[0].SKU}
	l, ok := b.read(p, v)
	if !ok {
		b.unread++
		b.printf("unread offer %q | %s", p.Title, v.SKU)
		return
	}
	if l.foreign && !l.japanese || l.signed {
		return
	}
	if !b.takeFinish(&l, sp.SelectedFinish) {
		b.refused++
		b.printf("%q is priced as %q", p.Title, sp.SelectedFinish)
		return
	}
	cardID, err := b.match(l)
	if errors.Is(err, matcher.ErrUnsupported) {
		return
	}
	if err != nil {
		b.refused++
		b.logError(err, p, v)
		return
	}

	prices := map[int64]float64{}
	for _, variant := range sp.RetailVariants {
		prices[variant.ID] = variant.Price
	}
	link := b.offerURL(sp.DisplayName)
	for _, offer := range sp.BuyVariants {
		if offer.OfferPrice <= 0 || offer.OfferHidden {
			continue
		}
		cond, err := condition(offer.Title)
		if err != nil {
			b.printf("unsupported %s condition", offer.Title)
			continue
		}
		currency := offer.NativeBuylist.Schedule.Currency
		rate, found := b.rates[strings.ToLower(currency)]
		if !found {
			b.printf("no rate for %q", currency)
			continue
		}
		var ratio float64
		if prices[offer.ID] > 0 {
			ratio = offer.OfferPrice / prices[offer.ID] * 100
		}
		err = b.buylist.Add(cardID, &mtgban.BuylistEntry{
			Conditions: cond,
			BuyPrice:   offer.OfferPrice * rate,
			PriceRatio: ratio,
			URL:        link,
			OriginalID: strconv.FormatInt(sp.ProductID, 10),
			InstanceID: strconv.FormatInt(offer.ID, 10),
		})
		if err != nil {
			b.printf("%v", err)
			continue
		}
		b.quoted.add(currency)
	}
}

// takeFinish gives a listing the finish StorePass prices the offer for, which a
// title can leave out. It answers false where the title names one and the offer
// none, or another, unless no printing of the card was ever made in the title's.
func (b *buyer) takeFinish(l *listing, selected string) bool {
	paid := matcher.FinishSlug(selected)
	switch b.backend.Game {
	case matcher.GameMagic:
		if selected == "" || (l.foil || l.etched) && paid == matcher.FinishNonfoil {
			return false
		}
		l.foil = paid != matcher.FinishNonfoil
		l.etched = l.etched || paid == matcher.FinishEtched
	case matcher.GameFleshAndBlood:
		l.finish = selected
	default:
		if l.finish != "" && matcher.FinishSlug(l.finish) != paid {
			if selected == "" {
				return false
			}
			titled, _ := b.match(*l)
			finish := matcher.FinishSlug(l.finish)
			l.finish = selected
			sold, err := b.match(*l)
			return err == nil && (titled == sold || !b.madeIn(sold, finish))
		}
		l.finish = selected
	}
	return true
}

// madeIn reports whether any printing of a card under its number is made in a
// finish.
func (b *buyer) madeIn(cardID, finish string) bool {
	co, err := b.backend.GetUUID(cardID)
	if err != nil {
		return false
	}
	codes, _ := b.backend.Printings4Card(co.Name)
	return slices.ContainsFunc(codes, func(code string) bool {
		return slices.ContainsFunc(b.backend.MatchInSet(co.Name, code), func(card matcher.Card) bool {
			made, err := b.backend.GetUUID(card.UUID)
			return err == nil && made.Number == co.Number && (made.Finish == finish || made.FoilUUIDs[finish] != "")
		})
	})
}

// offerURL is the buylist page searching for a product's title, for an offer
// has no page of its own.
func (b *buyer) offerURL(title string) string {
	q := url.Values{"product_line": {b.line}, "q": {title}, "sort": {"Relevance"}}
	return b.store.buylistURL + "/retailer/buylist?" + q.Encode()
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (b *buyer) Buylist() mtgban.BuylistRecord {
	return b.buylist
}

// Info describes this scraper. See mtgban.Scraper.
func (b *buyer) Info() mtgban.ScraperInfo {
	info := b.Shopify.Info()
	info.Family = b.store.shorthand
	info.BuylistTimestamp = &b.buylistDate
	info.CreditMultiplier = cmp.Or(credits[b.backend.Game], 1.25)
	return info
}
