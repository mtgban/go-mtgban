package facetofacegames

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// sealedGames names the game a sealed row files its product under. Flesh
// and Blood's and Palworld's rows carry no TCGplayer id to match by.
var sealedGames = map[matcher.Game]string{
	matcher.GameMagic:     "Magic: The Gathering",
	matcher.GamePokemon:   "Pokemon",
	matcher.GameYuGiOh:    "Yu-Gi-Oh!",
	matcher.GameLorcana:   "Lorcana",
	matcher.GameOnePiece:  "One Piece",
	matcher.GameRiftbound: "Riftbound",
}

// Sealed prices one game's sealed product.
type Sealed struct {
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

// NewScraperSealed returns a scraper pricing the sealed product of b's game,
// reading the export with the partner key.
func NewScraperSealed(b *matcher.Backend, key string) (*Sealed, error) {
	game, found := sealedGames[b.Game]
	if !found {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	return &Sealed{
		backend:   b,
		client:    NewClient(key),
		game:      game,
		inventory: mtgban.InventoryRecord{},
		buylist:   mtgban.BuylistRecord{},
	}, nil
}

// SetConfig applies options after the scraper was built. See
// mtgban.ScraperConfig.
func (s *Sealed) SetConfig(opt mtgban.ScraperOptions) {
	s.disableRetail = opt.DisableRetail
	s.disableBuylist = opt.DisableBuylist
}

func (s *Sealed) printf(format string, a ...any) {
	if s.logCallback != nil {
		s.logCallback("[F2FSealed] "+format, a...)
	}
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (s *Sealed) Load(ctx context.Context) error {
	rate, err := mtgban.GetExchangeRate(ctx, "CAD")
	if err != nil {
		return err
	}
	rows, err := s.client.Prices(ctx, GameSealed)
	if err != nil {
		return err
	}
	s.price(rows, rate)
	if !s.disableRetail {
		s.inventoryDate = time.Now()
	}
	if !s.disableBuylist {
		s.buylistDate = time.Now()
	}
	return nil
}

// price records the rows of this scraper's game, at rate to USD. Only a
// product the datastore files alone under the row's TCGplayer id is priced.
func (s *Sealed) price(rows []Row, rate float64) {
	byTCG := s.backend.BuildSealedProductMap("tcgplayerProductId")
	var total, found int
	skipped := map[string]int{}
	for _, row := range rows {
		if row.Game != s.game {
			continue
		}
		total++
		if (s.disableRetail || row.Sell == 0 || row.Qty == 0) && (s.disableBuylist || row.Buy == 0) {
			skipped["with nothing to price"]++
			continue
		}
		uuid, originalID, reason := s.match(row, byTCG)
		if uuid == "" {
			if reason != "" {
				skipped[reason]++
			}
			continue
		}
		found++
		link := siteLink(affiliateLink(row.ShopifyURL, s.partner), "buy")

		if !s.disableRetail && row.Sell > 0 && row.Qty > 0 {
			err := s.inventory.AddUnique(uuid, &mtgban.InventoryEntry{
				Quantity:   row.Qty,
				Price:      row.Sell * rate,
				URL:        link,
				OriginalID: originalID,
			})
			if err != nil {
				s.printf("%v", err)
			}
		}
		if !s.disableBuylist && row.Buy > 0 {
			var ratio float64
			if row.Sell > 0 {
				ratio = row.Buy / row.Sell * 100
			}
			err := s.buylist.AddUnique(uuid, &mtgban.BuylistEntry{
				BuyPrice:   row.Buy * rate,
				PriceRatio: ratio,
				URL:        siteLink(affiliateLink(row.ShopifyURL, s.partner), "sell"),
				OriginalID: originalID,
			})
			if err != nil {
				s.printf("%v", err)
			}
		}
	}
	s.printf("Found %d products over %d rows", found, total)
	if len(skipped) > 0 {
		s.printf("Skipped rows: %s", skipCounts(skipped))
	}
}

// match answers the product a row prices and the id of the store's it was
// reached by, or why it prices none: an empty reason is a row that is not
// ours, which is skipped without a count.
func (s *Sealed) match(row Row, byTCG map[int][]string) (uuid, originalID, reason string) {
	// A miniature of a deck carries the id of the deck itself.
	if strings.HasPrefix(row.Name, "World's Smallest") {
		return "", "", ""
	}
	reason = "without an id"
	if row.TCGplayerID != "" {
		id := row.TCGplayerID
		fixed, found := pokemonCenterBoxes[id]
		if found && !strings.Contains(row.Name, "Center") {
			id = fixed
		}
		tcgID, err := strconv.Atoi(id)
		if err == nil && len(byTCG[tcgID]) == 1 {
			if id != row.TCGplayerID {
				return byTCG[tcgID][0], "", ""
			}
			return byTCG[tcgID][0], id, ""
		}
		reason = "of an id naming no one product"
	}
	if s.lacksLanguageProduct(row.Name) {
		return "", "", ""
	}
	return "", "", reason
}

// lacksLanguageProduct reports whether a name states a language and no
// product the datastore holds in a language says every other word of it: the
// copy is a foreign product the datastore does not carry.
func (s *Sealed) lacksLanguageProduct(name string) bool {
	if !matcher.SealedIsLanguageVariant(name) {
		return false
	}
	words := nameWords(name)
	for _, uuid := range s.backend.GetSealedUUIDs() {
		co, err := s.backend.GetUUID(uuid)
		if err != nil || !matcher.SealedIsLanguageVariant(co.Name) {
			continue
		}
		have := nameWords(co.Name)
		if slices.ContainsFunc(words, func(w string) bool { return !slices.Contains(have, w) }) {
			continue
		}
		return false
	}
	return true
}

// nameWords are the words of a name other than the ones that state a
// language.
func nameWords(name string) []string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	return slices.DeleteFunc(words, matcher.SealedIsLanguageVariant)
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
	info.Name = "Face to Face Games"
	info.Shorthand = "F2FSealed"
	info.Family = family
	info.CountryFlag = "CA"
	info.InventoryTimestamp = &s.inventoryDate
	info.BuylistTimestamp = &s.buylistDate
	// Store credit is 30% more than the cash offer.
	info.CreditMultiplier = 1.3
	info.SealedMode = true
	info.Game = s.backend.Game
	return
}
