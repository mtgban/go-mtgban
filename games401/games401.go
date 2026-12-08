// Package games401 scrapes 401 Games.
package games401

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/internal/storepass"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	defaultConcurrency = 8

	// The buylist subdomain fronts StorePass, which also reads the Shopify
	// storefront's stock.
	host       = "https://buylist.401games.ca"
	storeID    = "USYSFNJ9bg"
	storefront = "https://store.401games.ca"
)

// The product lines 401 Games sells each game under, as its buylist's own
// configuration names them. Flesh and Blood is a line it holds nothing in,
// and Japanese Pokemon is sold under TCGplayer ids the datastore does not
// load, so neither is read.
const (
	GameMagic     = "Magic: the Gathering"
	GamePokemon   = "Pokemon"
	GameYuGiOh    = "YuGiOh"
	GameOnePiece  = "One Piece"
	GameLorcana   = "Lorcana"
	GameGundam    = "Gundam"
	GameRiftbound = "Riftbound"
)

// games401 names the product line a game is sold under, and the product type
// its singles are filed as: an unknown line answers with rows of other games
// rather than an error, so each row's own type is checked too.
var games401 = map[matcher.Game]struct{ line, singles string }{
	matcher.GameMagic:     {GameMagic, "Magic: The Gathering Singles"},
	matcher.GamePokemon:   {GamePokemon, "Pokemon Singles"},
	matcher.GameYuGiOh:    {GameYuGiOh, "Yugioh Singles"},
	matcher.GameOnePiece:  {GameOnePiece, "One Piece Singles"},
	matcher.GameLorcana:   {GameLorcana, "Disney Lorcana Singles"},
	matcher.GameGundam:    {GameGundam, "Gundam Card Game Singles"},
	matcher.GameRiftbound: {GameRiftbound, "Riftbound: League of Legends Singles"},
}

// games401Condition reads a variant's grade. Yu-Gi-Oh grades a played copy
// PLD, which the store's own configuration spells out as Played.
func games401Condition(title string) (mtgban.Condition, error) {
	if strings.EqualFold(title, "PLD") {
		title = "Played"
	}
	return mtgban.ParseCondition(title)
}

// Games401 prices 401 Games's stock of one game.
type Games401 struct {
	logCallback    mtgban.LogCallbackFunc
	maxConcurrency int

	disableRetail  bool
	disableBuylist bool

	client  *storepass.Client
	backend *matcher.Backend
	line    string
	singles string
	// rate converts the store's Canadian dollars to US dollars.
	rate float64

	// languages holds the language code each product's retail row carries,
	// for its buylist row, which carries none.
	languages map[string]string
	// buys holds the conditions the buylist page takes; the feed also
	// prices others (HP, DMG) that the store does not buy.
	buys map[string]bool

	inventoryDate time.Time
	buylistDate   time.Time
	inventory     mtgban.InventoryRecord
	buylist       mtgban.BuylistRecord

	// skipped counts, by reason, what the crawl of one mode passed over
	// without a log line of its own.
	skipped map[string]int
}

// NewScraper returns a scraper for the datastore's game.
func NewScraper(b *matcher.Backend) (*Games401, error) {
	game, ok := games401[b.Game]
	if !ok {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	g := Games401{}
	g.inventory = mtgban.InventoryRecord{}
	g.buylist = mtgban.BuylistRecord{}
	g.client = storepass.NewClient(host, storeID, game.line)
	g.backend = b
	g.line = game.line
	g.singles = game.singles
	g.maxConcurrency = defaultConcurrency
	return &g, nil
}

// SetConfig applies options after the scraper was built. See
// mtgban.ScraperConfig.
func (g *Games401) SetConfig(opt mtgban.ScraperOptions) {
	g.disableRetail = opt.DisableRetail
	g.disableBuylist = opt.DisableBuylist
}

func (g *Games401) printf(format string, a ...any) {
	if g.logCallback != nil {
		g.logCallback("[401] "+format, a...)
	}
}

func (g *Games401) skip(reason string) {
	if g.skipped == nil {
		g.skipped = map[string]int{}
	}
	g.skipped[reason]++
}

// logSkips reports what one mode's crawl skipped, a line for all of it, and
// starts the count over.
func (g *Games401) logSkips(mode string) {
	if len(g.skipped) == 0 {
		return
	}
	var counts []string
	for _, reason := range slices.Sorted(maps.Keys(g.skipped)) {
		counts = append(counts, fmt.Sprintf("%d %s", g.skipped[reason], reason))
	}
	g.printf("%s skipped %s", mode, strings.Join(counts, ", "))
	g.skipped = nil
}

func (g *Games401) processProduct(mode string, product storepass.Product) {
	if product.ProductType != g.singles {
		g.skip("products of another type")
		return
	}
	// Load crawls retail first, so a buylist row can read the language the
	// same product's retail row codes.
	if mode == storepass.ModeRetail && product.ProductData.Lang != "" {
		if g.languages == nil {
			g.languages = map[string]string{}
		}
		g.languages[product.ID] = product.ProductData.Lang
	}
	if mode == storepass.ModeBuylist && product.ProductData.Lang == "" {
		product.ProductData.Lang = g.languages[product.ID]
	}
	cardID, err := g.resolve(product)
	if err != nil {
		if errors.Is(err, matcher.ErrUnsupported) {
			g.skip("unsupported products")
			return
		}
		g.printf("%s %q: %v", product.ID, product.DisplayName, err)
		var alias *matcher.AliasingError
		if errors.As(err, &alias) {
			for _, probe := range alias.Probe() {
				co, _ := g.backend.GetUUID(probe)
				g.printf("- %s", co)
			}
		}
		return
	}

	if mode == storepass.ModeBuylist {
		if g.addOffers(cardID, product) == 0 {
			g.skip("products with nothing to price")
		}
		return
	}

	priced := 0
	link := storefront + "/products/" + product.Handle
	for _, variant := range product.RetailVariants {
		if variant.Price <= 0 {
			g.skip("variants at no price")
			continue
		}
		if variant.InventoryQuantity < 1 {
			g.skip("variants out of stock")
			continue
		}
		cond, err := games401Condition(variant.Title)
		if err != nil {
			g.printf("unsupported %s condition", variant.Title)
			continue
		}
		err = g.inventory.Add(cardID, &mtgban.InventoryEntry{
			Conditions: cond,
			Price:      variant.Price * g.rate,
			Quantity:   variant.InventoryQuantity,
			URL:        link,
			OriginalID: strconv.FormatInt(product.ProductID, 10),
			InstanceID: variant.SKU,
		})
		if err != nil {
			g.printf("%s: %s", product.ID, err.Error())
			continue
		}
		priced++
	}
	if priced == 0 {
		g.skip("products with nothing to price")
	}
}

// addOffers files a product's buylist offers, one per condition, each
// measured against the store's own price for that condition, and reports how
// many it filed.
func (g *Games401) addOffers(cardID string, product storepass.Product) int {
	u, _ := url.Parse(host + "/retailer/buylist")
	q := u.Query()
	q.Set("product_line", g.line)
	q.Set("q", product.DisplayName)
	u.RawQuery = q.Encode()
	link := u.String()

	filed := 0
	sells := map[string]float64{}
	for _, variant := range product.RetailVariants {
		sells[variant.Title] = variant.Price
	}

	for _, variant := range product.BuyVariants {
		if variant.OfferPrice <= 0 {
			g.skip("offers at no price")
			continue
		}
		if variant.OfferHidden {
			g.skip("hidden offers")
			continue
		}
		if !g.buys[variant.Title] {
			g.skip("offers in a condition not bought")
			continue
		}
		cond, err := games401Condition(variant.Title)
		if err != nil {
			g.printf("unsupported %s condition", variant.Title)
			continue
		}
		var priceRatio float64
		sell := sells[variant.Title]
		if sell > 0 {
			priceRatio = variant.OfferPrice / sell * 100
		}
		err = g.buylist.Add(cardID, &mtgban.BuylistEntry{
			Conditions: cond,
			BuyPrice:   variant.OfferPrice * g.rate,
			PriceRatio: priceRatio,
			URL:        link,
			OriginalID: strconv.FormatInt(product.ProductID, 10),
			InstanceID: strconv.FormatInt(variant.ID, 10),
		})
		if err != nil {
			g.printf("%s: %s", product.ID, err.Error())
			continue
		}
		filed++
	}
	return filed
}

func (g *Games401) scrape(ctx context.Context, mode string) error {
	g.skipped = nil
	crawler := storepass.Crawler{
		Client:         g.client,
		MaxConcurrency: g.maxConcurrency,
		Logf:           g.printf,
	}
	seen, err := crawler.Crawl(ctx, mode, func(product storepass.Product) {
		g.processProduct(mode, product)
	})
	if err != nil {
		return err
	}
	g.printf("%s processed %d products", mode, seen)
	g.logSkips(mode)
	return nil
}

func (g *Games401) loadBuylist(ctx context.Context) error {
	labels, err := g.client.Conditions(ctx)
	if err != nil {
		return err
	}
	g.buys = map[string]bool{}
	for _, label := range labels {
		g.buys[label] = true
	}
	return g.scrape(ctx, storepass.ModeBuylist)
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (g *Games401) Load(ctx context.Context) error {
	rate, err := mtgban.GetExchangeRate(ctx, "CAD")
	if err != nil {
		return err
	}
	g.rate = rate

	var errs []error
	if !g.disableRetail {
		err := g.scrape(ctx, storepass.ModeRetail)
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err))
		} else {
			g.inventoryDate = time.Now()
		}
	}
	if !g.disableBuylist {
		err := g.loadBuylist(ctx)
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrBuylistLoad, err))
		} else {
			g.buylistDate = time.Now()
		}
	}
	return errors.Join(errs...)
}

// Inventory returns what Load collected. See mtgban.Seller.
func (g *Games401) Inventory() mtgban.InventoryRecord {
	return g.inventory
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (g *Games401) Buylist() mtgban.BuylistRecord {
	return g.buylist
}

// Info describes this scraper. See mtgban.Scraper.
func (g *Games401) Info() (info mtgban.ScraperInfo) {
	info.Name = "401 Games"
	info.Shorthand = "401"
	info.Family = "401"
	info.CountryFlag = "CA"
	info.InventoryTimestamp = &g.inventoryDate
	info.BuylistTimestamp = &g.buylistDate
	// Store credit is 130% of the cash offer on every offer of a dollar or
	// more; smaller ones differ only by rounding.
	info.CreditMultiplier = 1.3
	info.Game = g.backend.Game
	return
}
