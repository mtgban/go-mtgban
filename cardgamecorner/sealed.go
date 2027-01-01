package cardgamecorner

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// sealedIDName is the identifier a datastore carries the store's product id
// under.
const sealedIDName = "cardgamecornerId"

// Sealed prices Card Game Corner's sealed product of one game. A product is
// found by the store's own id where the datastore carries it, then by the
// Cardmarket id its image is named after, then by its name.
type Sealed struct {
	logCallback mtgban.LogCallbackFunc

	backend *matcher.Backend
	rate    float64
	client  *client

	// productMap holds the datastore's products by the store's id, and
	// mkmMap by their Cardmarket id.
	productMap map[string]string
	mkmMap     map[int][]string

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord
}

// NewScraperSealed returns a sealed scraper for the datastore's game.
func NewScraperSealed(b *matcher.Backend) (*Sealed, error) {
	game, ok := cgcGames[b.Game]
	if !ok {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	cgc := &Sealed{
		backend:    b,
		client:     newClient(game),
		productMap: map[string]string{},
		mkmMap:     b.BuildSealedProductMap("mcmId"),
		inventory:  mtgban.InventoryRecord{},
	}
	for _, uuid := range b.GetSealedUUIDs() {
		co, err := b.GetUUID(uuid)
		if err != nil || co.Identifiers[sealedIDName] == "" {
			continue
		}
		cgc.productMap[co.Identifiers[sealedIDName]] = uuid
	}
	return cgc, nil
}

func (cgc *Sealed) printf(format string, a ...any) {
	if cgc.logCallback != nil {
		cgc.logCallback("[CGCSealed] "+format, a...)
	}
}

var (
	// sealedLanguageTagRe matches the language the store closes a name
	// with, which its language field repeats.
	sealedLanguageTagRe = regexp.MustCompile(`(?i)\s+(?:english|italiano|italian|german|french|spanish|japanese|korean|russian|chinese|portuguese)$`)
	// sealedItalianRe matches the marks of an Italian printing that the
	// language field, which can say English, misses.
	sealedItalianRe = regexp.MustCompile(`(?i)(?:\(it\)|[-–]\s*ita\b|\bita$|\bitaliano\b)`)
	// sealedEnglishRe matches the store's own mark of an English printing.
	sealedEnglishRe = regexp.MustCompile(`(?i)\s*[-–]?\s*\b(?:eng|en)\b\s*`)
	// sealedBrandRe matches the game's name opening a title, and Magic's
	// closing one.
	sealedBrandRe = regexp.MustCompile(`(?i)^(?:mtg|pok[eé]mon(?: tcg)?|yu-gi-oh!?|lorcana|disney lorcana|one piece card game|one piece|flesh and blood|riftbound(?:: league of legends(?: tcg)?)?)\s*[-–:]?\s+|\s+-\s+mtg$`)
	// sealedAsideRe matches what a name adds that names no product: a
	// count of what it holds, the shelf it sits on, and the Pokemon series
	// a set belongs to.
	sealedAsideRe = regexp.MustCompile(`(?i)\s*\(\d+ (?:packs?|boosters?|buste|bustine)\)|\s+-\s+booster boxes$|^(?:mega evolutions?|scarlet and violet|sword and shield):\s+`)
	// sealedSpellings rewrites the store's names for a Magic product into
	// the catalog's.
	sealedSpellings = strings.NewReplacer("Fat Pack Bundle", "Bundle", "Booster Display", "Booster Box")

	sealedWordRe = regexp.MustCompile(`[a-z0-9]+`)
	// sealedBracketRe matches the variant a catalog name sets in brackets.
	sealedBracketRe = regexp.MustCompile(`\[([^\]]*)\]`)
)

// sealedNoise are words either side writes or leaves out freely.
var sealedNoise = map[string]bool{
	"the": true, "of": true, "and": true, "a": true, "an": true, "vs": true,
	"pokemon": true, "yugioh": true, "tcg": true, "disney": true, "lorcana": true,
}

// sealedWords are the words of a name that carry it.
func sealedWords(name string) map[string]bool {
	words := map[string]bool{}
	name = strings.NewReplacer("é", "e", "'", "").Replace(strings.ToLower(name))
	for _, w := range sealedWordRe.FindAllString(name, -1) {
		if !sealedNoise[w] {
			words[w] = true
		}
	}
	return words
}

// sealedSaysAll reports whether a product's name accounts for every word of
// the listing's, and the listing names the variant the product sets in
// brackets. The resolver forgives words that tell products apart, such as
// a set's number, and takes the one variant it holds where the store does
// not say which. A Yu-Gi-Oh product's first edition is the one sold new.
func sealedSaysAll(listing, product string) bool {
	said := sealedWords(listing)
	for w := range said {
		if !sealedWords(product)[w] {
			return false
		}
	}
	for _, bracket := range sealedBracketRe.FindAllStringSubmatch(product, -1) {
		if strings.EqualFold(bracket[1], "1st Edition") {
			continue
		}
		for w := range sealedWords(bracket[1]) {
			if !said[w] {
				return false
			}
		}
	}
	return true
}

// sealedName is the product's name as the catalog would write it, or false
// where the name marks a printing in another language than English.
func sealedName(product sealedProduct) (string, bool) {
	name := strings.TrimSpace(product.Name)
	if tag := sealedLanguageTagRe.FindString(name); tag != "" && !strings.EqualFold(strings.TrimSpace(tag), "english") {
		return "", false
	}
	name = sealedLanguageTagRe.ReplaceAllString(name, "")
	if sealedItalianRe.MatchString(name) || matcher.SealedIsLanguageVariant(name) {
		return "", false
	}
	name = sealedBrandRe.ReplaceAllString(name, "")
	name = strings.TrimSpace(sealedEnglishRe.ReplaceAllString(name, " "))
	name = strings.TrimSpace(sealedAsideRe.ReplaceAllString(name, ""))
	return name, true
}

// Why a product is left out.
const (
	sealedNoMatch    = "no product of that name"
	sealedLanguage   = "language variant"
	sealedHoldsOwnID = "product holds its own id"
)

// matchProduct decides which datastore product a listing is.
func (cgc *Sealed) matchProduct(product sealedProduct) mtgban.SealedMatch {
	match := mtgban.SealedMatch{StoreID: product.ID, Name: product.Name}
	if uuid, found := cgc.productMap[product.ID]; found {
		match.UUID = uuid
		match.Via = mtgban.SealedByID
		return match
	}
	if cgc.backend.IgnoresSealedID(sealedIDName, product.ID) {
		match.Via = mtgban.SealedSkipped
		match.Reason = mtgban.SealedIgnored
		return match
	}

	// Without a name, nothing says the language of what the image shows
	if product.Name == "" {
		match.Via = mtgban.SealedRefused
		match.Reason = sealedNoMatch
		return match
	}

	name, english := sealedName(product)
	if product.Language != "EN" || !english {
		match.Via = mtgban.SealedRefused
		match.Reason = sealedLanguage
		return match
	}

	uuid, via := cgc.findByImage(product)
	if uuid == "" {
		uuid = cgc.findByName(name)
		if uuid == "" {
			match.Via = mtgban.SealedRefused
			match.Reason = sealedNoMatch
			return match
		}
		via = mtgban.SealedByName
	}
	co, err := cgc.backend.GetUUID(uuid)
	if err == nil && co.Identifiers[sealedIDName] != "" {
		match.Via = mtgban.SealedRefused
		match.Reason = sealedHoldsOwnID
		return match
	}
	match.UUID = uuid
	match.Via = via
	return match
}

// findByName returns the product name names, or "" where none or where it is
// unsure.
func (cgc *Sealed) findByName(name string) string {
	if cgc.backend.Game == matcher.GameMagic {
		name = sealedSpellings.Replace(name)
	}
	uuid, err := cgc.backend.ResolveSealed(name)
	if err != nil {
		return ""
	}
	co, err := cgc.backend.GetUUID(uuid)
	if err != nil || !sealedSaysAll(name, co.Name) {
		return ""
	}
	return uuid
}

// findByImage returns the one product whose Cardmarket id the listing's image
// is named after. The id says nothing of the language, which the caller has
// settled.
func (cgc *Sealed) findByImage(product sealedProduct) (string, mtgban.SealedVia) {
	image := mcmImageIDRe.FindStringSubmatch(product.Image)
	if image == nil {
		return "", 0
	}
	id, err := strconv.Atoi(image[1])
	if err != nil || len(cgc.mkmMap[id]) != 1 {
		return "", 0
	}
	return cgc.mkmMap[id][0], mtgban.SealedByBridge
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (cgc *Sealed) Load(ctx context.Context) error {
	cgc.printf("Loaded %d sealed products", len(cgc.productMap))

	rate, err := mtgban.GetExchangeRate(ctx, "EUR")
	if err != nil {
		return err
	}
	cgc.rate = rate
	products, err := cgc.client.getSealed(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err)
	}

	priced := map[string]mtgban.SealedVia{}
	dropped := map[string]int{}
	for _, product := range products {
		if product.Price <= 0 {
			continue
		}
		match := cgc.matchProduct(product)
		if match.UUID == "" {
			if match.Reason != mtgban.SealedIgnored {
				dropped[match.Reason]++
			}
			continue
		}
		err := cgc.inventory.AddUnique(match.UUID, &mtgban.InventoryEntry{
			Conditions: mtgban.NM,
			Price:      product.Price * rate,
			URL:        product.URL,
			OriginalID: product.ID,
		})
		if err != nil {
			cgc.printf("%s %q: %v", product.ID, product.Name, err)
			continue
		}
		priced[product.ID] = match.Via
	}
	for _, reason := range slices.Sorted(maps.Keys(dropped)) {
		cgc.printf("Dropped %d of %d products: %s", dropped[reason], len(products), reason)
	}
	byID, bridged, named := mtgban.CountSealedVia(priced)
	cgc.printf("Priced %d products by id, %d through a bridge, %d by name", byID, bridged, named)

	cgc.inventoryDate = time.Now()
	return nil
}

// Inventory returns what Load collected. See mtgban.Seller.
func (cgc *Sealed) Inventory() mtgban.InventoryRecord {
	return cgc.inventory
}

// Info describes this scraper. See mtgban.Scraper.
func (cgc *Sealed) Info() (info mtgban.ScraperInfo) {
	info.Name = "Card Game Corner"
	info.Shorthand = "CGCSealed"
	info.Family = "CGC"
	info.CountryFlag = "EU"
	info.Currency, info.CurrencyRate = "EUR", cgc.rate
	info.DomesticOnly = true
	info.InventoryTimestamp = &cgc.inventoryDate
	info.SealedMode = true
	info.NoQuantityInventory = true
	info.Game = cgc.backend.Game
	return
}
