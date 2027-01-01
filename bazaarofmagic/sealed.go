package bazaarofmagic

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// sealedIDName is the identifier a datastore carries the store's product id
// under.
const sealedIDName = "bazaarofmagicId"

// sealedCategories holds the store's category for each game it sells sealed
// product of.
var sealedCategories = map[matcher.Game]string{
	matcher.GameMagic:         "1000382",
	matcher.GamePokemon:       "1000399",
	matcher.GameLorcana:       "1000585",
	matcher.GameOnePiece:      "1000538",
	matcher.GameFleshAndBlood: "1000412",
	matcher.GameRiftbound:     "1000852",
	matcher.GameGundam:        "1000790",
}

// Sealed prices Bazaar of Magic's sealed product of one game. The store sells
// no outside identifier, so a product is found by the store's own id where
// the datastore carries it, and by its name otherwise.
type Sealed struct {
	logCallback mtgban.LogCallbackFunc

	backend *matcher.Backend
	rate    float64
	client  *http.Client

	// productMap holds the datastore's products by the store's id.
	productMap map[string]string
	index      *sealedIndex

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord
}

// NewScraperSealed returns a sealed scraper for the datastore's game.
func NewScraperSealed(b *matcher.Backend) (*Sealed, error) {
	if sealedCategories[b.Game] == "" {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	bom := &Sealed{
		backend:    b,
		productMap: map[string]string{},
		index:      newSealedIndex(b),
		inventory:  mtgban.InventoryRecord{},
	}
	bom.client = newClient(nil, bom.printf)
	for _, uuid := range b.GetSealedUUIDs() {
		co, err := b.GetUUID(uuid)
		if err != nil || co.Identifiers[sealedIDName] == "" {
			continue
		}
		bom.productMap[co.Identifiers[sealedIDName]] = uuid
	}
	return bom, nil
}

func (bom *Sealed) printf(format string, a ...any) {
	if bom.logCallback != nil {
		bom.logCallback("[BMSealed] "+format, a...)
	}
}

// sealedPrefixRe matches the brand the newer listings open with.
var sealedPrefixRe = regexp.MustCompile(`^magic:? the gathering\s*-?\s*`)

// sealedCountRe matches a parenthesised count, which says what a box holds
// rather than which box it is: "(36 boosters)", "(incl. 3 play boosters)".
var sealedCountRe = regexp.MustCompile(`\((\d+ (boosters?|cards?|packs?)|incl\.?)[^)]*\)`)

// sealedLanguageRe matches the languages a count can name.
var sealedLanguageRe = regexp.MustCompile(`(?i)\b(?:chinese|french|german|italian|japanese|korean|portuguese|russian|spanish)\b`)

var sealedWordRe = regexp.MustCompile(`[a-z0-9]+`)

// sealedNoise are words one side writes and the other leaves out.
var sealedNoise = map[string]bool{
	"the": true, "of": true, "and": true, "a": true, "an": true,
	"magic": true, "gathering": true, "mtg": true, "x": true,
	"deck": true, "decks": true, "pack": true, "packs": true,
	"series": true, "drop": true, "rainbow": true,
	"universes": true, "beyond": true,
}

// boosterKinds are the words that say which booster a pack is; a listing
// naming none means the set's draft booster.
var boosterKinds = map[string]bool{
	"draft": true, "collector": true, "set": true, "play": true,
	"theme": true, "jumpstart": true, "prerelease": true,
	"commander": true, "planeswalker": true, "intro": true, "event": true,
	"challenger": true, "brawl": true, "welcome": true, "starter": true,
	"scene": true, "beginner": true, "bundle": true, "fat": true,
}

// sealedWords reduces a product name to the words that carry it, in order.
// A count keeps its language, since "(12 boosters - Japanese)" names a
// different product.
func sealedWords(name string) []string {
	name = strings.ToLower(name)
	name = sealedPrefixRe.ReplaceAllString(name, "")
	name = sealedCountRe.ReplaceAllStringFunc(name, func(s string) string {
		return " " + strings.Join(sealedLanguageRe.FindAllString(s, -1), " ") + " "
	})
	name = strings.ReplaceAll(name, "'", "")

	var out []string
	var prev string
	for _, w := range sealedWordRe.FindAllString(name, -1) {
		skip := sealedNoise[w] ||
			((w == "kit" || w == "kits") && prev == "prerelease") ||
			(w == "edition" && prev == "gift")
		prev = w
		if skip {
			continue
		}
		switch w {
		case "boosterbox":
			out = append(out, "booster", "box")
		case "boosters":
			out = append(out, "booster")
		default:
			out = append(out, w)
		}
	}
	return out
}

func sorted(words []string) []string {
	out := slices.Clone(words)
	slices.Sort(out)
	return out
}

func distinct(words []string) []string {
	return slices.Compact(sorted(words))
}

// sealedIndex finds a sealed product by the words of its name.
type sealedIndex struct {
	ordered  map[string][]string
	words    map[string][]string
	distinct map[string][]string
}

func newSealedIndex(b *matcher.Backend) *sealedIndex {
	index := &sealedIndex{
		ordered:  map[string][]string{},
		words:    map[string][]string{},
		distinct: map[string][]string{},
	}
	for _, uuid := range b.GetSealedUUIDs() {
		co, err := b.GetUUID(uuid)
		if err != nil {
			continue
		}
		words := sealedWords(co.Name)
		key := strings.Join(words, " ")
		index.ordered[key] = append(index.ordered[key], uuid)
		key = strings.Join(sorted(words), " ")
		index.words[key] = append(index.words[key], uuid)
		key = strings.Join(distinct(words), " ")
		index.distinct[key] = append(index.distinct[key], uuid)
	}
	return index
}

// find returns the one product saying the same words as name in the same
// order, then in any order, then counted once, or the draft booster where
// name names a booster of no kind.
func (index *sealedIndex) find(name string) (string, bool) {
	words := sealedWords(name)
	uuids := index.ordered[strings.Join(words, " ")]
	if len(uuids) == 0 {
		uuids = index.words[strings.Join(sorted(words), " ")]
	}
	if len(uuids) == 0 {
		uuids = index.distinct[strings.Join(distinct(words), " ")]
	}
	if len(uuids) == 0 && slices.Contains(words, "booster") && !slices.ContainsFunc(words, func(w string) bool { return boosterKinds[w] }) {
		draft := sorted(append(slices.Clone(words), "draft"))
		uuids = index.words[strings.Join(draft, " ")]
	}
	if len(uuids) != 1 {
		return "", false
	}
	return uuids[0], true
}

var (
	// sealedBrandRe matches the game's name opening a title.
	sealedBrandRe = regexp.MustCompile(`(?i)^(?:pok[eé]mon(?: tcg)?|disney lorcana|one piece|flesh and blood|riftbound tcg - league of legends|gundam card game)\s*[-:]?\s*`)
	// sealedContentsRe matches a note on what a product holds.
	sealedContentsRe = regexp.MustCompile(`(?i)\s*\((?:\d+ (?:boosters?|cards?|packs?)|including)\b[^)]*\)`)
	// sealedSeriesRe matches the Pokemon series a set belongs to, which the
	// catalog leaves out of most names.
	sealedSeriesRe = regexp.MustCompile(`(?i)^(?:scarlet & violet|sword & shield|mega evolution)\s*[-:]?\s+`)
	// sealedDeckRes match the three ways a starter deck's number sits beside
	// its name; the catalog writes "Starter Deck 05: Iron Bloom".
	sealedDeckRes = []*regexp.Regexp{
		regexp.MustCompile(`Starter Deck ST-(?P<number>\d+): (?P<name>.+)$`),
		regexp.MustCompile(`^Starter Deck: (?P<name>.+) ST-(?P<number>\d+)$`),
		regexp.MustCompile(`^(?P<name>.+) Starter Deck ST-(?P<number>\d+)$`),
	}
	// sealedSetCodeRe matches a booster set's code.
	sealedSetCodeRe = regexp.MustCompile(`\s+(?:OP|EB|GD)-\d+\b`)
	// sealedSetOfRe matches a bundle of several of one product.
	sealedSetOfRe = regexp.MustCompile(`(?i)\bset of \d+\b`)
	// sealedExtraRe matches what the store shelves beside sealed product:
	// opened singles sold as a set, and merchandise.
	sealedExtraRe = regexp.MustCompile(`(?i)\b(?:complete set|basic land pack|mini portfolio|notebook|stickers|collector's guide)\b`)
	// sealedDeckSetRe matches every deck of a release sold together, which is
	// a product where a complete set of cards is not.
	sealedDeckSetRe = regexp.MustCompile(`(?i)\bcomplete set\b.*\bdecks\b`)
)

// sealedNames rewrites a title toward the catalog's wording, most telling
// first.
func sealedNames(title string) []string {
	name := sealedContentsRe.ReplaceAllString(sealedBrandRe.ReplaceAllString(title, ""), "")
	name = strings.NewReplacer("Boosterbox", "Booster Box", "é", "e").Replace(name)
	name = sealedSetCodeRe.ReplaceAllString(name, "")
	for _, re := range sealedDeckRes {
		if deck := re.FindStringSubmatchIndex(name); deck != nil {
			name = string(re.ExpandString(nil, "Starter Deck $number: $name", name, deck))
			break
		}
	}
	if set := sealedSeriesRe.ReplaceAllString(name, ""); set != name {
		return []string{set, name}
	}
	return []string{name}
}

// Why a product is left out.
const (
	sealedNoMatch    = "no product of that name"
	sealedNotSealed  = "not a sealed product"
	sealedLanguage   = "language variant"
	sealedHoldsOwnID = "product holds its own id"
)

// matchProduct decides which datastore product a listing is.
func (bom *Sealed) matchProduct(row storeRow) mtgban.SealedMatch {
	match := mtgban.SealedMatch{StoreID: row.ID, Name: row.Title}
	if uuid, found := bom.productMap[row.ID]; found {
		match.UUID = uuid
		match.Via = mtgban.SealedByID
		return match
	}
	if bom.backend.IgnoresSealedID(sealedIDName, row.ID) {
		match.Via = mtgban.SealedSkipped
		match.Reason = mtgban.SealedIgnored
		return match
	}

	uuid, reason := bom.findByName(row.Title)
	if reason == "" {
		co, err := bom.backend.GetUUID(uuid)
		if err == nil && co.Identifiers[sealedIDName] != "" {
			reason = sealedHoldsOwnID
		}
	}
	if reason != "" {
		match.Via = mtgban.SealedRefused
		match.Reason = reason
		return match
	}
	match.UUID = uuid
	match.Via = mtgban.SealedByName
	return match
}

// findByName returns the product title names, or why there is none. Magic's
// older titles order their words freely, so it goes by the words alone, and
// so does a set of several in any game: the resolver would forgive the words
// that tell one such set from another. Magic's words are read first, since
// its datastore holds land packs and other languages under those very words.
func (bom *Sealed) findByName(title string) (uuid, reason string) {
	isMagic := bom.backend.Game == matcher.GameMagic
	if isMagic {
		uuid, found := bom.index.find(title)
		if found {
			return uuid, ""
		}
	}
	if sealedExtraRe.MatchString(title) && !sealedDeckSetRe.MatchString(title) {
		return "", sealedNotSealed
	}
	if matcher.SealedIsLanguageVariant(title) {
		return "", sealedLanguage
	}
	if isMagic {
		return "", sealedNoMatch
	}
	for _, name := range sealedNames(title) {
		if sealedSetOfRe.MatchString(name) {
			uuid, found := bom.index.find(name)
			if found {
				return uuid, ""
			}
			continue
		}
		uuid, err := bom.backend.ResolveSealed(name)
		if err == nil {
			return uuid, ""
		}
	}
	return "", sealedNoMatch
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (bom *Sealed) Load(ctx context.Context) error {
	bom.printf("Loaded %d sealed products", len(bom.productMap))

	rate, err := mtgban.GetExchangeRate(ctx, "EUR")
	if err != nil {
		return err
	}
	bom.rate = rate
	rows, err := getStock(ctx, bom.client, sealedCategories[bom.backend.Game])
	if err != nil {
		return fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err)
	}

	priced := map[string]mtgban.SealedVia{}
	dropped := map[string]int{}
	for _, row := range rows {
		if row.Price <= 0 {
			continue
		}
		match := bom.matchProduct(row)
		if match.UUID == "" {
			// What is no sealed product, or an ignored one, is not ours; a
			// language mark can still sit in a real product's name, so that
			// stays counted.
			if match.Reason != sealedNotSealed && match.Reason != mtgban.SealedIgnored {
				dropped[match.Reason]++
			}
			continue
		}
		err := bom.inventory.AddUnique(match.UUID, &mtgban.InventoryEntry{
			Conditions: mtgban.NM,
			Price:      row.Price * rate,
			URL:        row.URL,
			OriginalID: row.ID,
		})
		if err != nil {
			bom.printf("%s %q: %v", row.ID, row.Title, err)
			continue
		}
		priced[row.ID] = match.Via
	}
	for _, reason := range slices.Sorted(maps.Keys(dropped)) {
		bom.printf("Dropped %d of %d products: %s", dropped[reason], len(rows), reason)
	}
	byID, bridged, named := mtgban.CountSealedVia(priced)
	bom.printf("Priced %d products by id, %d through a bridge, %d by name", byID, bridged, named)

	bom.inventoryDate = time.Now()
	return nil
}

// Inventory returns what Load collected. See mtgban.Seller.
func (bom *Sealed) Inventory() mtgban.InventoryRecord {
	return bom.inventory
}

// Info describes this scraper. See mtgban.Scraper.
func (bom *Sealed) Info() (info mtgban.ScraperInfo) {
	info.Name = "Bazaar of Magic"
	info.Shorthand = "BMSealed"
	info.Family = "BM"
	info.CountryFlag = "EU"
	info.Currency, info.CurrencyRate = "EUR", bom.rate
	info.DomesticOnly = true
	info.InventoryTimestamp = &bom.inventoryDate
	info.SealedMode = true
	info.NoQuantityInventory = true
	info.Game = bom.backend.Game
	return
}
