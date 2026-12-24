package gamenerdz

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/internal/storepass"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// lineSealed is the one product line the storefront files every game's
// sealed product under, beside accessories, board games and books.
const lineSealed = "Sealed"

// sealedIDName is the identifier a datastore carries the storefront's
// product id under.
const sealedIDName = "gamenerdzId"

// sealedConcurrency is lower than the singles crawl's: the storefront
// answers 429 to a long crawl of this line.
const sealedConcurrency = 3

// sealedShelf is how one game's sealed product is found on lineSealed.
type sealedShelf struct {
	// prefix opens the name of every product of the game.
	prefix string
	// searches are the words to ask the line for; together they reach every
	// sealed product of the game.
	searches []string
}

// sealedShelves names the games NewScraperSealed covers. "Pokemon" alone
// matches tens of thousands of singles, so it is asked for one kind of
// product at a time.
var sealedShelves = map[matcher.Game]sealedShelf{
	matcher.GameMagic:    {"Magic: The Gathering", []string{"Magic: The Gathering"}},
	matcher.GameLorcana:  {"Disney Lorcana TCG:", []string{"Disney Lorcana TCG"}},
	matcher.GameOnePiece: {"One Piece TCG:", []string{"One Piece TCG"}},
	matcher.GamePokemon: {"Pokemon:", []string{
		"Pokemon booster", "Pokemon box", "Pokemon bundle", "Pokemon chest",
		"Pokemon collection", "Pokemon deck", "Pokemon tin", "Pokemon toolkit",
	}},
}

// Sealed prices Game Nerdz's sealed product of one game, retail and buylist.
type Sealed struct {
	logCallback    mtgban.LogCallbackFunc
	maxConcurrency int
	disableRetail  bool
	disableBuylist bool

	client  *GNClient
	backend *matcher.Backend
	shelf   sealedShelf

	// productMap holds the datastore's products by the storefront's id.
	productMap map[string]string

	inventoryDate time.Time
	buylistDate   time.Time
	inventory     mtgban.InventoryRecord
	buylist       mtgban.BuylistRecord
}

// NewScraperSealed returns a sealed scraper for the datastore's game.
func NewScraperSealed(b *matcher.Backend) (*Sealed, error) {
	shelf, found := sealedShelves[b.Game]
	if !found {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	s := &Sealed{
		maxConcurrency: sealedConcurrency,
		client:         NewGNClient(lineSealed),
		backend:        b,
		shelf:          shelf,
		productMap:     map[string]string{},
		inventory:      mtgban.InventoryRecord{},
		buylist:        mtgban.BuylistRecord{},
	}
	for _, uuid := range b.GetSealedUUIDs() {
		co, err := b.GetUUID(uuid)
		if err != nil || co.Identifiers[sealedIDName] == "" {
			continue
		}
		s.productMap[co.Identifiers[sealedIDName]] = uuid
	}
	return s, nil
}

// SetConfig applies options after the scraper was built. See
// mtgban.ScraperConfig.
func (s *Sealed) SetConfig(opt mtgban.ScraperOptions) {
	s.disableRetail = opt.DisableRetail
	s.disableBuylist = opt.DisableBuylist
}

func (s *Sealed) printf(format string, a ...any) {
	if s.logCallback != nil {
		s.logCallback("[GNSealed] "+format, a...)
	}
}

// crawl reads the game's slice of the line in one mode, each product once,
// sorted by id. A lost page or an empty answer is an error: either would
// replace a full record with part of one.
func (s *Sealed) crawl(ctx context.Context, mode string) ([]GNProduct, error) {
	products := map[int64]GNProduct{}
	for _, words := range s.shelf.searches {
		crawler := storepass.Crawler{
			Client:         s.client.Search(words),
			MaxConcurrency: s.maxConcurrency,
			Logf:           s.printf,
			Strict:         true,
		}
		_, err := crawler.Crawl(ctx, mode, func(product GNProduct) {
			if product.ProductID != 0 {
				products[product.ProductID] = product
			}
		})
		if err != nil {
			return nil, fmt.Errorf("%s %q: %w", mode, words, err)
		}
	}
	if len(products) == 0 {
		return nil, fmt.Errorf("%s: no products", mode)
	}
	return slices.SortedFunc(maps.Values(products), func(a, b GNProduct) int {
		return cmp.Compare(a.ProductID, b.ProductID)
	}), nil
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (s *Sealed) Load(ctx context.Context) error {
	s.printf("Loaded %d sealed products", len(s.productMap))

	var errs []error
	priced := map[int64]mtgban.SealedVia{}
	if !s.disableRetail {
		products, err := s.crawl(ctx, modeRetail)
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err))
		} else {
			s.price(modeRetail, products, s.addRetail, priced)
			s.inventoryDate = time.Now()
		}
	}
	if !s.disableBuylist {
		products, err := s.crawl(ctx, modeBuylist)
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrBuylistLoad, err))
		} else {
			s.price(modeBuylist, products, s.addBuylist, priced)
			s.buylistDate = time.Now()
		}
	}
	byID, bridged, named := mtgban.CountSealedVia(priced)
	s.printf("Priced %d products by id, %d through a bridge, %d by name", byID, bridged, named)
	return errors.Join(errs...)
}

// price matches every product and hands the placed ones to add, which says
// whether it recorded a price.
func (s *Sealed) price(mode string, products []GNProduct, add func(string, GNProduct) bool, priced map[int64]mtgban.SealedVia) {
	var count int
	dropped := map[string]int{}
	for _, product := range products {
		match := s.matchProduct(product)
		if match.UUID == "" {
			if match.Reason == sealedOffShelf || match.Reason == sealedLanguage || match.Reason == mtgban.SealedIgnored {
				continue
			}
			dropped[match.Reason]++
			if match.Via == mtgban.SealedRefused {
				s.printf("%s %q: %s", match.StoreID, match.Name, match.Reason)
			}
			continue
		}
		if add(match.UUID, product) {
			count++
			priced[product.ProductID] = match.Via
		}
	}
	s.printf("%s priced %d of %d products", mode, count, len(products))
	for _, reason := range slices.Sorted(maps.Keys(dropped)) {
		s.printf("%s dropped %d products: %s", mode, dropped[reason], reason)
	}
}

func (s *Sealed) addRetail(uuid string, product GNProduct) bool {
	var added bool
	for _, variant := range product.RetailVariants {
		if variant.Price == 0 || variant.InventoryLevel < 1 || variant.PurchasingDisabled {
			continue
		}
		err := s.inventory.AddUnique(uuid, &mtgban.InventoryEntry{
			Price:      variant.Price,
			Quantity:   variant.InventoryLevel,
			URL:        product.URL,
			OriginalID: strconv.FormatInt(product.ProductID, 10),
			InstanceID: variant.SKU,
		})
		if err != nil {
			s.printf("%d: %v", product.ProductID, err)
			continue
		}
		added = true
	}
	return added
}

func (s *Sealed) addBuylist(uuid string, product GNProduct) bool {
	var added bool
	for _, variant := range product.BuyVariants {
		if variant.OfferPrice == 0 || variant.OfferHidden {
			continue
		}
		var priceRatio float64
		if product.Price > 0 {
			priceRatio = variant.OfferPrice / product.Price * 100
		}
		err := s.buylist.AddUnique(uuid, &mtgban.BuylistEntry{
			BuyPrice:   variant.OfferPrice,
			PriceRatio: priceRatio,
			URL:        buylistURL(lineSealed, product.DisplayName),
			OriginalID: strconv.FormatInt(product.ProductID, 10),
			InstanceID: strconv.FormatInt(variant.ID, 10),
		})
		if err != nil {
			s.printf("%d: %v", product.ProductID, err)
			continue
		}
		added = true
	}
	return added
}

// Why a product is left out, or refused, for a reason the resolver does not
// word itself.
const (
	sealedOffShelf = "not the game's sealed product"
	sealedLanguage = "language variant"
	sealedNoBundle = "a set the catalog does not sell"
	// The store lists either of two products as one, and the resolver would
	// answer with one of them.
	sealedTwoProducts = "names two products"
	sealedHoldsOwnID  = "product holds its own id"
)

// matchProduct decides which sealed product a storefront product is, by the
// id the datastore records. A product whose id the datastore lacks is
// resolved by name, and never lands on a product holding an id of its own.
func (s *Sealed) matchProduct(product GNProduct) mtgban.SealedMatch {
	id := strconv.FormatInt(product.ProductID, 10)
	match := mtgban.SealedMatch{StoreID: id, Name: product.DisplayName}
	uuid, found := s.productMap[id]
	if found {
		match.UUID = uuid
		match.Via = mtgban.SealedByID
		return match
	}
	if s.backend.IgnoresSealedID(sealedIDName, id) {
		match.Via = mtgban.SealedSkipped
		match.Reason = mtgban.SealedIgnored
		return match
	}

	match.Via = mtgban.SealedSkipped
	if notSealed[product.ProductID] {
		match.Reason = sealedOffShelf
		return match
	}
	name := sealedName(s.backend.Game, product.DisplayName)
	if name == "" {
		match.Reason = sealedOffShelf
		return match
	}
	if matcher.SealedIsLanguageVariant(name) {
		match.Reason = sealedLanguage
		return match
	}

	if strings.Contains(name, " / ") {
		match.Via = mtgban.SealedRefused
		match.Reason = sealedTwoProducts
		return match
	}

	uuid, err := s.backend.ResolveSealed(name)
	if err != nil && s.backend.Game == matcher.GamePokemon {
		// The catalog names most sets without the series they belong to.
		set := sealedPokemonSeries.ReplaceAllString(name, "")
		retried, rerr := s.backend.ResolveSealed(set)
		if rerr == nil {
			uuid, err = retried, nil
		}
	}
	var co *matcher.CardObject
	if err == nil {
		co, err = s.backend.GetUUID(uuid)
	}
	// A set of two is never priced onto the one product it holds two of.
	set := sealedSetOf.FindString(name)
	if set != "" && (err != nil || !strings.EqualFold(sealedSetOf.FindString(co.Name), set)) {
		match.Reason = sealedNoBundle
		return match
	}
	if err != nil {
		match.Via = mtgban.SealedRefused
		match.Reason = err.Error()
		return match
	}
	if co.Identifiers[sealedIDName] != "" {
		match.Via = mtgban.SealedRefused
		match.Reason = sealedHoldsOwnID
		return match
	}
	match.UUID = uuid
	match.Via = mtgban.SealedByName
	return match
}

// notSealed are the products the name filters below do not reach and the
// game does not sell sealed: Magic's miniature starter sets, a Lolth figure
// and a toy mystery box; Pokemon's sleeves, deck boxes and dividers, an empty
// box, online codes, books, a phonics set and an energy pack taken out of an
// Elite Trainer Box, and the random "(Assorted)" listings that name no one
// product. Keyed by id: a word such as "Starter Set" names real products too.
var notSealed = map[int64]bool{
	49931: true, 49932: true, 49933: true, 331514: true,
	31416: true, 41439: true, 41443: true, 41820: true, 57367: true,
	88879: true, 88880: true, 88882: true, 316988: true, 364304: true,
	369622: true, 376401: true, 353302: true, 360026: true, 371670: true,
}

var (
	// sealedAccessory is a name ending in something that is not a sealed
	// product, whatever game it is decorated with.
	sealedAccessory = regexp.MustCompile(`(?i)\b(?:deck box|playmat|portfolio|binder|notebook|card sleeves|puzzle|sticker book)(?: \([^)]*\))*$`)
	// sealedMerchandise is what the searches reach beside it. A bare
	// "calendar" is not in it: Pokemon's Holiday Calendar is sealed product.
	sealedMerchandise = regexp.MustCompile(`(?i)\b(?:model kit|mug|tumbler|wall art|stickers|sticker book|epic sticker|comics|pocket guide|sushi|dice|trainer guess|miniatures|statue|sculpture|plush|figures|figurines|command zone tray|postcard set|token set|ramen bowl|water bottle|wall calendar|day-to-day calendar|tabbed journal|handbook|activity book|how to draw|scratch and sketch|sketch challenge|origami|pocket puzzles|seek and find|visual guide|collector's guide)\b`)
	// sealedManga is a volume of the comics named after a Pokemon series, which
	// a One Piece double pack's volume is not.
	sealedManga = regexp.MustCompile(`^\s*(?:Sun & Moon|Sword & Shield|Scarlet & Violet|Diamond and Pearl Adventure!) - Volume \d+$`)
	// sealedSetOf is how a bundle of several of one product is named, by the
	// storefront and by the catalog.
	sealedSetOf = regexp.MustCompile(`(?i)\bset of \d+\b`)
	// sealedDecoration is the trailing note a catalog name does not carry:
	// an availability, or how many packs a box holds.
	sealedDecoration = regexp.MustCompile(`(?i)\s*\((?:preorder|\d+)\)$`)
	// sealedPokemonSeries is the series opening a set's name.
	sealedPokemonSeries = regexp.MustCompile(`^(?:Black & White|XY|Sun & Moon|Sword & Shield|Scarlet & Violet|Mega Evolution) - `)
	// sealedOnePieceDeck is a starter deck's number, which the catalog writes
	// before the name rather than after it.
	sealedOnePieceDeck = regexp.MustCompile(`^(?:\((\w+)\) )?(.+?) - Starter Deck ST-(\d+)$`)
	// sealedOnePieceCode is the set code ending every other One Piece name.
	sealedOnePieceCode = regexp.MustCompile(`\s+\(?[A-Z]{2,3}-\d+\)?$`)
)

// sealedName rewrites a storefront name toward the catalog's, and answers an
// empty one for a product that is not the game's sealed product.
func sealedName(game matcher.Game, listed string) string {
	name, found := strings.CutPrefix(listed, sealedShelves[game].prefix)
	if !found || sealedAccessory.MatchString(name) || sealedMerchandise.MatchString(name) || sealedManga.MatchString(name) {
		return ""
	}
	name = strings.TrimSpace(sealedDecoration.ReplaceAllString(name, ""))
	if game != matcher.GameOnePiece {
		return name
	}
	deck := sealedOnePieceDeck.FindStringSubmatch(name)
	if deck != nil {
		return strings.TrimSpace("Starter Deck " + deck[3] + ": " + strings.ToUpper(deck[1]) + " " + deck[2])
	}
	return sealedOnePieceCode.ReplaceAllString(name, "")
}

// MatchSealedCatalog reads the store's sealed catalog of b's game, retail and
// buylist, and answers what the scraper's matching decides for each product,
// by id. It prices nothing. Neither list holds the whole catalog: the retail
// one is what is in stock, the buylist one what the store has an offer on. A
// page that fails in either is an error rather than a short answer.
func MatchSealedCatalog(ctx context.Context, b *matcher.Backend) ([]mtgban.SealedMatch, error) {
	s, err := NewScraperSealed(b)
	if err != nil {
		return nil, err
	}
	return s.matchSealedCatalog(ctx)
}

// matchSealedCatalog is the export's fetch and match, over s's client.
func (s *Sealed) matchSealedCatalog(ctx context.Context) ([]mtgban.SealedMatch, error) {
	catalog := map[int64]GNProduct{}
	for _, mode := range []string{modeBuylist, modeRetail} {
		products, err := s.crawl(ctx, mode)
		if err != nil {
			return nil, err
		}
		for _, product := range products {
			catalog[product.ProductID] = product
		}
	}
	matches := make([]mtgban.SealedMatch, 0, len(catalog))
	for _, id := range slices.Sorted(maps.Keys(catalog)) {
		matches = append(matches, s.matchProduct(catalog[id]))
	}
	return matches, nil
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
	info.Name = "Game Nerdz"
	info.Shorthand = "GNSealed"
	info.Family = "GN"
	info.InventoryTimestamp = &s.inventoryDate
	info.BuylistTimestamp = &s.buylistDate
	// Store credit pays 25% over cash, as for singles.
	info.CreditMultiplier = 1.25
	info.SealedMode = true
	info.Game = s.backend.Game
	return
}
