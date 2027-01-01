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
// and Blood's rows carry no TCGplayer id to match by.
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
	rate    float64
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
	s.rate = rate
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

// price records the rows of this scraper's game, at rate to USD. A product is
// priced by the TCGplayer id its row carries, and by another id or its name
// where the row has none.
func (s *Sealed) price(rows []Row, rate float64) {
	byTCG := s.backend.BuildSealedProductMap("tcgplayerProductId")
	byMkm := s.backend.BuildSealedProductMap("mcmId")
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
		uuid, originalID, reason := s.match(row, byTCG, byMkm)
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
func (s *Sealed) match(row Row, byTCG, byMkm map[int][]string) (uuid, originalID, reason string) {
	// A miniature of a deck carries the id of the deck itself.
	if strings.HasPrefix(row.Name, "World's Smallest") {
		return "", "", ""
	}
	tcg := row.TCGplayerID
	named, pinned := namedIDs[row.Name]
	if pinned {
		tcg = named
	}
	reason = "without an id"
	if tcg != "" {
		id := tcg
		fixed, found := siblingIDs[id]
		if found && !strings.Contains(row.Name, fixed.sibling) {
			id = fixed.product
		}
		tcgID, err := strconv.Atoi(id)
		if err == nil && len(byTCG[tcgID]) == 1 {
			if id != row.TCGplayerID {
				return byTCG[tcgID][0], "", ""
			}
			return byTCG[tcgID][0], id, ""
		}
		reason = "of an id naming no one product"
	} else {
		uuid = s.unidentified(row, byMkm)
		if uuid != "" {
			return uuid, "", ""
		}
	}
	if notCarriedRe.MatchString(row.Name) || s.lacksLanguageProduct(row.Name) {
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
	want := nameWords(name)
	for _, uuid := range s.backend.GetSealedUUIDs() {
		co, err := s.backend.GetUUID(uuid)
		if err != nil || !matcher.SealedIsLanguageVariant(co.Name) {
			continue
		}
		have := nameWords(co.Name)
		if slices.ContainsFunc(want, func(w string) bool { return !slices.Contains(have, w) }) {
			continue
		}
		return false
	}
	return true
}

// words splits a name into lowercase words.
func words(name string) []string {
	return strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// nameWords are the words of a name other than the ones that state a
// language.
func nameWords(name string) []string {
	return slices.DeleteFunc(words(name), matcher.SealedIsLanguageVariant)
}

// languageWords are the words of a name that state a language, none for a name
// that marks no foreign printing: "(JP Exclusive)" names an English product.
func languageWords(name string) []string {
	if !matcher.SealedIsLanguageVariant(name) {
		return nil
	}
	return slices.DeleteFunc(words(name), func(w string) bool { return !matcher.SealedIsLanguageVariant(w) })
}

// sealedKinds are the words that say what a product is made of, by the one
// each is counted as.
var sealedKinds = map[string]string{
	"box": "box", "boxes": "box", "pack": "pack", "packs": "pack",
	"case": "case", "cases": "case", "display": "display",
	"bundle": "bundle", "bundles": "bundle",
}

// statesDifferently reports whether a row's name states a kind of product
// ("Pack" against "Box"), a count ("Set of 2") or an edition ("1st Edition"
// against "Unlimited") that the product's name does not.
func statesDifferently(row, product string) bool {
	kinds := kindsOf(row)
	if len(kinds) > 0 && !slices.Equal(kinds, kindsOf(product)) {
		return true
	}
	return slices.Contains(words(row), "1st") != slices.Contains(words(product), "1st") ||
		countOf(row) != countOf(product)
}

// kindsOf answers the sorted kinds of product a name mentions.
func kindsOf(name string) []string {
	var kinds []string
	for _, w := range words(name) {
		kind, found := sealedKinds[w]
		if found && !slices.Contains(kinds, kind) {
			kinds = append(kinds, kind)
		}
	}
	slices.Sort(kinds)
	return kinds
}

// countOf answers the number a name gives in "Set of N", or none.
func countOf(name string) string {
	w := words(name)
	for i := 0; i+2 < len(w); i++ {
		if w[i] == "set" && w[i+1] == "of" {
			return w[i+2]
		}
	}
	return ""
}

// unidentified answers the product a row with no TCGplayer id prices: the
// one its Cardmarket id names, of the finish its name states where two share
// it, unless its name says another or says more than the product does, or,
// for Magic, the one its name resolves to. Either is refused where the row
// states a language or a foil the product does not, and the id's product
// where the row says another kind, count or edition.
func (s *Sealed) unidentified(row Row, byMkm map[int][]string) string {
	name := sealedName(row.Name)
	named, err := s.backend.ResolveSealed(name)
	candidate := ""
	mkmID, mkmErr := strconv.Atoi(row.CardmarketID)
	var linked []string
	if mkmErr == nil {
		linked = s.sameFoil(name, byMkm[mkmID])
	}
	switch {
	case len(linked) == 1:
		if err != nil || named == linked[0] {
			candidate = linked[0]
		}
	case s.backend.Game == matcher.GameMagic && err == nil:
		candidate = named
	}
	co, err := s.backend.GetUUID(candidate)
	if err != nil || matcher.SealedIsLanguageVariant(name) != matcher.SealedIsLanguageVariant(co.Name) ||
		!slices.Equal(languageWords(name), languageWords(co.Name)) {
		return ""
	}
	// A name that resolved to the product has said what it is already.
	if candidate != named && statesDifferently(name, co.Name) {
		return ""
	}
	if saysFoil(name) != saysFoil(co.Name) {
		return ""
	}
	set, err := s.backend.GetSet(co.SetCode)
	if err == nil && s.backend.SealedNameSubsumed(name, []string{co.Name}, s.shelf(name, set.Name)) {
		return ""
	}
	return candidate
}

// sameFoil narrows the products sharing one Cardmarket id, a drop's plain and
// foil copies, to those of the finish the name states.
func (s *Sealed) sameFoil(name string, uuids []string) []string {
	if len(uuids) < 2 {
		return uuids
	}
	var out []string
	for _, uuid := range uuids {
		co, err := s.backend.GetUUID(uuid)
		if err == nil && saysFoil(co.Name) == saysFoil(name) {
			out = append(out, uuid)
		}
	}
	return out
}

// saysFoil reports whether a name states a foil product.
func saysFoil(name string) bool {
	return strings.Contains(strings.ToLower(name), "foil")
}

// shelf is what a product of a set goes without saying: the set's name and,
// for Pokemon, the series the title opens with.
func (s *Sealed) shelf(name, setName string) string {
	if s.backend.Game != matcher.GamePokemon {
		return setName
	}
	title := strings.TrimPrefix(name, "Pokémon TCG: ")
	for _, series := range pokemonSeries {
		if strings.HasPrefix(title, series+" - ") {
			return setName + " " + series
		}
	}
	return setName
}

// sealedName spells a title the way the datastore does: the titles sealedNames
// lists, and a Secret Lair drop's wording.
func sealedName(name string) string {
	spelled, found := sealedNames[name]
	if found {
		return spelled
	}
	name = strings.Replace(name, "Secret Lair Drop Series - ", "Secret Lair Drop ", 1)
	name = strings.Replace(name, "Secret Lair Drop Secret Lair x ", "Secret Lair Drop ", 1)
	name = strings.ReplaceAll(name, "™", "")
	head, found := strings.CutSuffix(name, " - Foil Edition")
	if found {
		return head + " Foil"
	}
	return name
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
	info.Currency, info.CurrencyRate = "CAD", s.rate
	info.InventoryTimestamp = &s.inventoryDate
	info.BuylistTimestamp = &s.buylistDate
	// Store credit is 30% more than the cash offer.
	info.CreditMultiplier = 1.3
	info.SealedMode = true
	info.Game = s.backend.Game
	return
}
