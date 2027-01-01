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

	"github.com/mtgban/go-mtgban/internal/storefront"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	defaultConcurrency = 8
	// The buylist answers 429 past about a hundred pages a minute.
	buylistConcurrency = 2
)

// The keys 401 Games' buylist files each game under. Japanese Pokemon is a
// game of its own there, sold under TCGplayer ids the datastore does not
// load, so it is not read.
const (
	GameMagic     = "magic"
	GamePokemon   = "pokemon"
	GameYuGiOh    = "yugioh"
	GameOnePiece  = "one-piece"
	GameLorcana   = "lorcana"
	GameGundam    = "gundam"
	GameRiftbound = "riftbound"
)

// games401 names the buylist key a game is sold under, the storefront
// product type of its singles, and a search narrowing the storefront to the
// singles that game's datastore holds.
var games401 = map[matcher.Game]struct{ key, singles, narrow string }{
	matcher.GameMagic:     {GameMagic, "Magic: The Gathering Singles", ""},
	matcher.GamePokemon:   {GamePokemon, "Pokemon Singles", `NOT tag:"Language_Japanese"`},
	matcher.GameYuGiOh:    {GameYuGiOh, "Yugioh Singles", ""},
	matcher.GameOnePiece:  {GameOnePiece, "One Piece Singles", ""},
	matcher.GameLorcana:   {GameLorcana, "Disney Lorcana Singles", ""},
	matcher.GameGundam:    {GameGundam, "Gundam Card Game Singles", ""},
	matcher.GameRiftbound: {GameRiftbound, "Riftbound: League of Legends Singles", ""},
}

// The two crawls a run makes.
const (
	modeRetail  = "retail"
	modeBuylist = "buylist"
)

// product is one storefront product, with the offers the buylist makes on
// it.
type product struct {
	ID          int64
	DisplayName string
	ProductType string
	Handle      string
	Tags        []string
	// Finish is the storefront's Finish_ tag: "Foil", "Reverse Holo",
	// "1st Edition".
	Finish   string
	Variants []variant
	Offers   []offer
}

// variant is one condition of a product on the storefront.
type variant struct {
	Title     string
	SKU       string
	Price     float64
	Available bool
}

// offer is the buylist's cash price for one condition of a product.
type offer struct {
	Title string
	Price float64
}

// fromStorefront reads a storefront product.
func fromStorefront(sp storefront.Product) (product, error) {
	id, err := shopifyID(sp.ID)
	if err != nil {
		return product{}, err
	}
	p := product{
		ID:          id,
		DisplayName: sp.Title,
		ProductType: sp.ProductType,
		Handle:      sp.Handle,
		Tags:        sp.Tags,
	}
	for _, tag := range sp.Tags {
		finish, found := strings.CutPrefix(tag, "Finish_")
		if !found {
			continue
		}
		// A Poke Ball or Energy Symbol pattern is a reverse holo too.
		if strings.HasPrefix(finish, "Reverse Holo") {
			finish = "Reverse Holofoil"
		}
		p.Finish = finish
	}
	for _, v := range sp.Variants.Nodes {
		p.Variants = append(p.Variants, variant{
			Title:     v.Title,
			SKU:       v.SKU,
			Price:     v.Price.Amount,
			Available: v.AvailableForSale,
		})
	}
	// Yu-Gi-Oh is tagged no finish, but its skus name the print run:
	// YGO-N-1ST-099-BP03-EN006, YGO-N-UNL-013-DB1-EN128.
	if p.Finish == "" && len(p.Variants) > 0 {
		fields := strings.Split(p.Variants[0].SKU, "-")
		if len(fields) > 2 && fields[0] == "YGO" {
			p.Finish = skuRuns[fields[2]]
		}
	}
	return p, nil
}

var skuRuns = map[string]string{
	"1ST": matcher.Run1stEdition,
	"UNL": matcher.RunUnlimited,
}

// games401Condition reads a variant's grade. Yu-Gi-Oh grades a played copy
// PLD, which the store's own configuration spells out as Played. A one-off
// copy's "NM-" or "HP+" is read as the grade it leans on.
func games401Condition(title string) (mtgban.Condition, error) {
	if strings.EqualFold(title, "PLD") {
		title = "Played"
	}
	return mtgban.ParseCondition(strings.TrimRight(title, "+-"))
}

// Games401 prices 401 Games's stock of one game.
type Games401 struct {
	logCallback    mtgban.LogCallbackFunc
	maxConcurrency int

	disableRetail  bool
	disableBuylist bool

	client  *client
	backend *matcher.Backend
	key     string
	singles string
	narrow  string
	// rate converts the store's Canadian dollars to US dollars.
	rate float64

	// buys holds the conditions the buylist page takes.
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
	g.client = newClient()
	g.backend = b
	g.key = game.key
	g.singles = game.singles
	g.narrow = game.narrow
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

func (g *Games401) processProduct(mode string, product product) {
	// The storefront files sealed Secret Lairs as Magic singles, and the
	// buylist a lot sent in unsorted, an "Easy-Buy Buylist Submission".
	if product.ProductType != g.singles || slices.Contains(product.Tags, "Sealed Product") ||
		slices.Contains(product.Tags, "Easy-Buy Submissions") {
		g.skip("products of another type")
		return
	}
	cardID, err := g.resolve(product)
	if err != nil {
		if errors.Is(err, matcher.ErrUnsupported) {
			g.skip("unsupported products")
			return
		}
		g.printf("%d %q: %v", product.ID, product.DisplayName, err)
		var alias *matcher.AliasingError
		if errors.As(err, &alias) {
			for _, probe := range alias.Probe() {
				co, _ := g.backend.GetUUID(probe)
				g.printf("- %s", co)
			}
		}
		return
	}

	if mode == modeBuylist {
		if g.addOffers(cardID, product) == 0 {
			g.skip("products with nothing to price")
		}
		return
	}

	priced := 0
	grade, oneOff := g.oneOffGrade(product)
	link := storeURL + "/products/" + product.Handle
	for _, variant := range product.Variants {
		if variant.Price <= 0 {
			g.skip("variants at no price")
			continue
		}
		if !variant.Available {
			g.skip("variants out of stock")
			continue
		}
		title := variant.Title
		if oneOff {
			title = grade
		}
		cond, err := games401Condition(title)
		if err != nil {
			g.printf("unsupported %s condition", title)
			continue
		}
		// The storefront says whether a variant is in stock, not how many.
		err = g.inventory.Add(cardID, &mtgban.InventoryEntry{
			Conditions: cond,
			Price:      variant.Price * g.rate,
			Quantity:   1,
			URL:        link,
			OriginalID: strconv.FormatInt(product.ID, 10),
			InstanceID: variant.SKU,
		})
		if err != nil {
			g.printf("%d: %s", product.ID, err.Error())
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
func (g *Games401) addOffers(cardID string, product product) int {
	u, _ := url.Parse(buylistHost + "/" + g.key)
	q := u.Query()
	q.Set("q", product.DisplayName)
	u.RawQuery = q.Encode()
	link := u.String()

	filed := 0
	sells := map[string]float64{}
	skus := map[string]string{}
	for _, variant := range product.Variants {
		sells[variant.Title] = variant.Price
		skus[variant.Title] = variant.SKU
	}

	for _, offer := range product.Offers {
		if offer.Price <= 0 {
			g.skip("offers at no price")
			continue
		}
		if !g.buys[offer.Title] {
			g.skip("offers in a condition not bought")
			continue
		}
		cond, err := games401Condition(offer.Title)
		if err != nil {
			g.printf("unsupported %s condition", offer.Title)
			continue
		}
		var priceRatio float64
		sell := sells[offer.Title]
		if sell > 0 {
			priceRatio = offer.Price / sell * 100
		}
		err = g.buylist.Add(cardID, &mtgban.BuylistEntry{
			Conditions: cond,
			BuyPrice:   offer.Price * g.rate,
			PriceRatio: priceRatio,
			URL:        link,
			OriginalID: strconv.FormatInt(product.ID, 10),
			InstanceID: skus[offer.Title],
		})
		if err != nil {
			g.printf("%d: %s", product.ID, err.Error())
			continue
		}
		filed++
	}
	return filed
}

func (g *Games401) loadInventory(ctx context.Context) error {
	g.skipped = nil
	query := fmt.Sprintf(`product_type:%q AND available_for_sale:true`, g.singles)
	if g.narrow != "" {
		query += " AND " + g.narrow
	}
	seen := 0
	var errs []error
	err := g.client.store.Products(ctx, query, func(sp storefront.Product) {
		p, err := fromStorefront(sp)
		if err != nil {
			errs = append(errs, err)
			return
		}
		seen++
		g.processProduct(modeRetail, p)
	})
	if err != nil {
		return err
	}
	err = errors.Join(errs...)
	if err != nil {
		return err
	}
	g.printf("%s processed %d products", modeRetail, seen)
	g.logSkips(modeRetail)
	return nil
}

func (g *Games401) loadBuylist(ctx context.Context) error {
	games, err := g.client.siteData(ctx)
	if err != nil {
		return err
	}
	g.buys = nil
	for _, game := range games {
		if game.GameKey != g.key {
			continue
		}
		g.buys = map[string]bool{}
		for _, cond := range game.Conditions {
			g.buys[cond] = true
		}
	}
	if g.buys == nil {
		return fmt.Errorf("buylist names no %q game", g.key)
	}

	sets, err := g.client.buylistSets(ctx, g.key)
	if err != nil {
		return err
	}
	// A set or a batch that will not load is logged, and the run keeps
	// the rest.
	cards := map[int64]buylistCard{}
	lost := mtgban.WorkerPool(ctx, buylistConcurrency, sets,
		func(ctx context.Context, set string, results chan<- []buylistCard) error {
			found, err := g.client.buylistSet(ctx, g.key, set)
			results <- found
			if err != nil {
				return fmt.Errorf("set %q: %w", set, err)
			}
			return nil
		},
		func(found []buylistCard) {
			for _, card := range found {
				cards[card.ProductID] = card
			}
		},
		g.printf,
	)
	if lost > 0 {
		g.printf("Lost %d of %d buylist sets", lost, len(sets))
	}
	if len(cards) == 0 {
		return errors.New("buylist offers on no card")
	}

	// The buylist names a product by its storefront id alone, which is
	// where its tags, its skus and its sell prices are.
	ids := slices.Sorted(maps.Keys(cards))
	records := map[int64]storefront.Product{}
	unread := map[int64]bool{}
	batches := slices.Collect(slices.Chunk(ids, storefront.PageSize))
	lost = mtgban.WorkerPool(ctx, g.maxConcurrency, batches,
		func(ctx context.Context, batch []int64, results chan<- map[int64]storefront.Product) error {
			found, err := g.client.storefrontByID(ctx, batch)
			if err != nil {
				found = map[int64]storefront.Product{}
				for _, id := range batch {
					found[id] = storefront.Product{}
				}
			}
			results <- found
			return err
		},
		func(found map[int64]storefront.Product) {
			for id, sp := range found {
				if sp.ID == "" {
					unread[id] = true
					continue
				}
				records[id] = sp
			}
		},
		g.printf,
	)
	if lost > 0 {
		g.printf("Lost %d of %d storefront batches", lost, len(batches))
	}
	err = ctx.Err()
	if err != nil {
		return err
	}

	g.skipped = nil
	for _, id := range ids {
		if unread[id] {
			g.skip("products whose storefront record did not load")
			continue
		}
		// What the storefront does not publish carries no tags to place it
		// by: Pro Tour decks, sealed Secret Lairs.
		sp, found := records[id]
		if !found {
			g.skip("products the storefront does not publish")
			continue
		}
		p, err := fromStorefront(sp)
		if err != nil {
			return err
		}
		for _, cond := range cards[id].Conditions {
			p.Offers = append(p.Offers, offer{Title: cond.Code, Price: cond.Cash})
		}
		g.processProduct(modeBuylist, p)
	}
	g.printf("%s processed %d products", modeBuylist, len(ids))
	g.logSkips(modeBuylist)
	return nil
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
		err := g.loadInventory(ctx)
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
	info.Currency, info.CurrencyRate = "CAD", g.rate
	info.InventoryTimestamp = &g.inventoryDate
	info.BuylistTimestamp = &g.buylistDate
	// Store credit is 130% of the cash offer on every offer of a dollar or
	// more; smaller ones differ only by rounding.
	info.CreditMultiplier = 1.3
	info.NoQuantityInventory = true
	info.Game = g.backend.Game
	return
}
