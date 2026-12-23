// Package manapool scrapes Mana Pool, for singles and sealed product.
package manapool

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
	"github.com/mtgban/go-mtgban/mtgban"
)

// family is the store every scraper in this package belongs to.
const family = "MP"

// buyerFee is what a buyer pays for a single over its listed price: Mana Pool
// adds 4.2% to every single card at checkout, slabs included.
const buyerFee = 1.042

// Manapool prices Mana Pool's catalog.
type Manapool struct {
	logCallback mtgban.LogCallbackFunc
	partner     string

	backend *matcher.Backend

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord
}

// NewScraper returns a scraper pricing Mana Pool's singles, both what they
// sell and what they buy, matching against b.
func NewScraper(b *matcher.Backend) *Manapool {
	mp := Manapool{backend: b}
	mp.inventory = mtgban.InventoryRecord{}
	return &mp
}

func (mp *Manapool) printf(format string, a ...any) {
	if mp.logCallback != nil {
		mp.logCallback("[MP] "+format, a...)
	}
}

// isUnindexed reports whether the backend was never meant to know this card,
// so that failing to match its id is expected and not worth reporting. Whole
// editions are dropped when the datastore is built - oversize, minigames,
// front cards, playtest - and a sheet of tokens the datastore carries no set
// for is dropped the same way, which is what the edition answers for.
func isUnindexed(b *matcher.Backend, card Product) bool {
	_, err := b.GetSet(card.SetCode)
	return err != nil
}

// isTokenSheet reports whether the printing a listing landed on sits in a set
// of tokens, the only place a two-sided listing is a pairing of two faces.
func isTokenSheet(b *matcher.Backend, co *matcher.CardObject) bool {
	set, err := b.GetSet(co.SetCode)
	return err == nil && set.Type == "token"
}

// matchSheet resolves a two-sided token sheet by both faces' scryfall ids to
// the pairing they were printed in, or "" when the datastore pairs them in no
// product or not in this finish.
func matchSheet(b *matcher.Backend, card Product, foil bool) string {
	if len(card.ScryfallIDs) != 2 {
		return ""
	}
	uuidA := b.ConvertID(matcher.IDSpaceScryfall, card.ScryfallIDs[0])
	uuidB := b.ConvertID(matcher.IDSpaceScryfall, card.ScryfallIDs[1])
	return magic.MatchTokenPairingByUUIDs(b, uuidA, uuidB, foil)
}

// wholeSheet answers the printing to price a row landed on cardID on. A row
// with a scryfall_id of its own, unlike a sheet matched by its faces, can name
// two faces and land on one: that is the pairing, or empty when there is none.
func wholeSheet(b *matcher.Backend, card Product, cardID string, foil, etched bool) string {
	co, err := b.GetUUID(cardID)
	if err != nil {
		return ""
	}
	if !strings.Contains(card.Name, " // ") || strings.Contains(co.Name, " // ") || !isTokenSheet(b, co) {
		return cardID
	}
	// The pairing is a derived uuid or a TCGplayer product id, and MatchID
	// reads both
	id := magic.MatchTokenPairing(b, card.ScryfallID, card.Name, foil)
	if id == "" {
		return ""
	}
	cardID, _ = b.MatchID(id, foil, etched)
	return cardID
}

// treatedTwice reports whether a sheet's faces pair in a product whose foil
// is printed in two treatments, which a foil row does not tell apart.
func treatedTwice(b *matcher.Backend, card Product) bool {
	id, err := b.MatchID(matchSheet(b, card, false))
	if err != nil {
		return false
	}
	co, err := b.GetUUID(id)
	return err == nil && strings.Contains(co.Identifiers["tokenPairFoilTreatments"], ",")
}

// cardKey names the scryfall ids a row is matched by, for the log: a sheet's
// faces where it has none of its own.
func cardKey(card Product) string {
	return cmp.Or(card.ScryfallID, strings.Join(card.ScryfallIDs, "+"))
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (mp *Manapool) Load(ctx context.Context) error {
	pricelist, err := GetPriceList(ctx)
	if err != nil {
		return err
	}

	mp.printf("Found %d prices", len(pricelist))
	mp.price(pricelist)
	mp.inventoryDate = time.Now()
	return nil
}

// resolve answers the printing a row is priced on, or an empty id for a row
// that is skipped: one the datastore was never meant to know, a sheet it does
// not pair, or a language it holds no copy in.
func resolve(b *matcher.Backend, card Product) (string, error) {
	foil := card.FinishID == "FO"
	etched := card.FinishID == "EF"

	inputID := cmp.Or(card.ScryfallID, matchSheet(b, card, foil))
	if inputID == "" && foil && treatedTwice(b, card) {
		return "", nil
	}
	cardID, err := b.MatchID(inputID, foil, etched)
	if err != nil {
		if isUnindexed(b, card) {
			return "", nil
		}
		return "", fmt.Errorf("%w %s for %s [%s]", err, cardKey(card), card.Name, card.SetCode)
	}
	cardID = wholeSheet(b, card, cardID, foil, etched)
	co, err := b.GetUUID(cardID)
	if err != nil {
		return "", nil
	}

	// The table names English by the empty tag, and Portuguese without the
	// "(Brazil)" the datastore adds, so the printing's language holds it.
	lang, found := matcher.LanguageCode2LanguageTag[strings.ToLower(card.LanguageID)]
	if !found {
		return "", nil
	}
	if strings.Contains(co.Language, cmp.Or(lang, "English")) {
		return cardID, nil
	}
	// A foreign listing is keyed by the English printing's scryfall id, so
	// the datastore's copy in that language, when it loads one, is priced.
	copyID, err := b.MatchIDLanguage(cardID, lang)
	if err != nil {
		return "", nil
	}
	copied, err := b.GetUUID(copyID)
	if err != nil || copied.Foil != co.Foil || copied.Etched != co.Etched {
		return "", nil
	}
	return copyID, nil
}

// price records every row of the list the store answers with.
func (mp *Manapool) price(pricelist []Product) {
	for _, card := range pricelist {
		cardID, err := resolve(mp.backend, card)
		if err != nil {
			mp.printf("%v", err)
			continue
		}
		if cardID == "" {
			continue
		}
		mp.record(card, cardID)
	}
}

// record prices one row on the printing it was resolved to.
func (mp *Manapool) record(card Product, cardID string) {
	// Build URL
	u, err := url.Parse(card.URL)
	if err != nil {
		mp.printf("%v", err)
		return
	}
	v := url.Values{}
	if mp.partner != "" {
		v.Set("ref", mp.partner)
	}
	v.Set("conditions", card.ConditionID)
	switch card.FinishID {
	case "EF":
		v.Set("finish", "etched")
	case "FO":
		v.Set("finish", "foil")
	case "NF":
		v.Set("finish", "nonfoil")
	}
	u.RawQuery = v.Encode()
	link := u.String()

	// Match conditions
	grade, err := mtgban.ParseCondition(card.ConditionID)
	if err != nil {
		mp.printf("unsupported %s condition", card.ConditionID)
		return
	}

	price := float64(card.LowPrice) / 100.0 * buyerFee

	// Got there! The product id is what Mana Pool's cart optimizer takes
	out := &mtgban.InventoryEntry{
		Conditions: grade,
		Price:      price,
		Available:  card.AvailableQuantity,
		URL:        link,
		InstanceID: card.ProductID,
	}
	// The list has a row per product, and a printing filed under several, such
	// as one token of several decks, is sold at the lowest of their prices.
	err = mp.inventory.AddCheapest(cardID, out)
	if err != nil {
		mp.printf("%v", err)
	}
}

// Inventory returns what Load collected. See mtgban.Seller.
func (mp *Manapool) Inventory() mtgban.InventoryRecord {
	return mp.inventory
}

// Info describes this scraper. See mtgban.Scraper.
func (mp *Manapool) Info() (info mtgban.ScraperInfo) {
	info.Name = "Mana Pool"
	info.Shorthand = "MP"
	info.Family = family
	info.InventoryTimestamp = &mp.inventoryDate
	info.NoQuantityInventory = true
	info.Game = mp.backend.Game
	return
}
