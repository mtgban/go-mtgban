package magicstronghold

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// creditMultiplier is what the buylist pays in store credit, 25% over cash.
const creditMultiplier = 1.25

// gradePayouts are the shares of the NM price the buylist pays for each grade,
// off its policies page.
var gradePayouts = map[mtgban.Condition]float64{
	mtgban.NM: 1,
	mtgban.SP: 0.8,
	mtgban.MP: 0.6,
	mtgban.HP: 0.4,
	mtgban.PO: 0.1,
}

// games are the shop's ids of the singles of the games it sells.
var games = map[matcher.Game]int{
	matcher.GameMagic:         1,
	matcher.GamePokemon:       22,
	matcher.GameFleshAndBlood: 30,
	matcher.GameLorcana:       32,
	matcher.GameOnePiece:      34,
	matcher.GameRiftbound:     38,
}

var errNothing = errors.New("no card priced")

// MagicStronghold prices the singles of one game the shop sells and buys.
type MagicStronghold struct {
	logCallback    mtgban.LogCallbackFunc
	disableRetail  bool
	disableBuylist bool

	backend *matcher.Backend
	game    int
	client  *client
	// rate converts Canadian dollars to US ones.
	rate float64

	inventoryDate time.Time
	buylistDate   time.Time
	inventory     mtgban.InventoryRecord
	buylist       mtgban.BuylistRecord
}

// NewScraper returns a scraper for the backend's game.
func NewScraper(b *matcher.Backend) (*MagicStronghold, error) {
	game, found := games[b.Game]
	if !found {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	ms := &MagicStronghold{
		backend:   b,
		game:      game,
		inventory: mtgban.InventoryRecord{},
		buylist:   mtgban.BuylistRecord{},
	}
	ms.client = newClient(ms.printf)
	return ms, nil
}

func (ms *MagicStronghold) printf(format string, a ...any) {
	if ms.logCallback != nil {
		ms.logCallback("[MSTRONG] "+format, a...)
	}
}

// resolve finds the printing of a product, and logs why where it cannot.
func (ms *MagicStronghold) resolve(p *product) (string, bool) {
	cardID, err := match(ms.backend, readListing(p))
	if err == nil {
		return cardID, true
	}
	if errors.Is(err, matcher.ErrUnsupported) {
		return "", false
	}
	ms.printf("%v", err)
	ms.printf("%q | %s | %s | %s", p.Name, p.Category, p.Fields.Finish, p.url())
	var alias *matcher.AliasingError
	if errors.As(err, &alias) {
		for _, probe := range alias.Probe() {
			co, _ := ms.backend.GetUUID(probe)
			ms.printf("- %s", co)
		}
	}
	return "", false
}

func (ms *MagicStronghold) process(p *product) {
	sells := !ms.disableRetail && p.sells()
	buys := !ms.disableBuylist && p.buys()
	if !sells && !buys {
		return
	}
	cardID, found := ms.resolve(p)
	if !found {
		return
	}
	if sells {
		ms.addRetail(cardID, p)
	}
	if buys {
		ms.addBuylist(cardID, p)
	}
}

func (ms *MagicStronghold) addRetail(cardID string, p *product) {
	for _, v := range p.Variants {
		if v.Quantity <= 0 || v.Price <= 0 {
			continue
		}
		grade, found := conditions[v.Grade]
		if !found {
			ms.printf("unknown grade %q of %q", v.Grade, p.Name)
			continue
		}
		err := ms.inventory.Add(cardID, &mtgban.InventoryEntry{
			Conditions: grade,
			Price:      v.Price * ms.rate,
			Quantity:   v.Quantity,
			URL:        p.url(),
			OriginalID: strconv.Itoa(p.ID),
			InstanceID: strconv.Itoa(v.ID),
		})
		if err != nil {
			ms.printf("%s", err.Error())
		}
	}
}

func (ms *MagicStronghold) addBuylist(cardID string, p *product) {
	var ratio float64
	for _, v := range p.Variants {
		if conditions[v.Grade] == mtgban.NM && v.Price > 0 {
			ratio = p.BuyPrice / v.Price * 100
		}
	}
	for _, grade := range mtgban.FullGradeTags {
		price := math.Round(p.BuyPrice*gradePayouts[grade]*100) / 100
		if price <= 0 {
			continue
		}
		err := ms.buylist.Add(cardID, &mtgban.BuylistEntry{
			Conditions: grade,
			BuyPrice:   price * ms.rate,
			PriceRatio: ratio,
			Quantity:   p.BuyLimit,
			URL:        p.url(),
			OriginalID: strconv.Itoa(p.ID),
		})
		if err != nil {
			ms.printf("%s", err.Error())
		}
	}
}

// SetConfig picks the halves Load fetches. See mtgban.Scraper.
func (ms *MagicStronghold) SetConfig(opt mtgban.ScraperOptions) {
	ms.disableRetail = opt.DisableRetail
	ms.disableBuylist = opt.DisableBuylist
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (ms *MagicStronghold) Load(ctx context.Context) error {
	if ms.disableRetail && ms.disableBuylist {
		return nil
	}
	err := ms.load(ctx)
	var errs []error
	if !ms.disableRetail {
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err))
		case len(ms.inventory) == 0:
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, errNothing))
		default:
			ms.inventoryDate = time.Now()
		}
	}
	if !ms.disableBuylist {
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrBuylistLoad, err))
		case len(ms.buylist) == 0:
			// The shop buys next to no Flesh and Blood, and may buy none
			ms.printf("nothing on the buylist")
			ms.buylistDate = time.Now()
		default:
			ms.buylistDate = time.Now()
		}
	}
	return errors.Join(errs...)
}

// load reads both halves, which the shop lists together.
func (ms *MagicStronghold) load(ctx context.Context) error {
	rate, err := mtgban.GetExchangeRate(ctx, "CAD")
	if err != nil {
		return err
	}
	ms.rate = rate
	return ms.client.products(ctx, ms.game, ms.process)
}

// Inventory returns what Load collected. See mtgban.Seller.
func (ms *MagicStronghold) Inventory() mtgban.InventoryRecord {
	return ms.inventory
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (ms *MagicStronghold) Buylist() mtgban.BuylistRecord {
	return ms.buylist
}

// Info describes this scraper. See mtgban.Scraper.
func (ms *MagicStronghold) Info() (info mtgban.ScraperInfo) {
	info.Name = "Magic Stronghold"
	info.Shorthand = "MSTRONG"
	info.Family = "MSTRONG"
	info.CountryFlag = "CA"
	info.Currency, info.CurrencyRate = "CAD", ms.rate
	info.Game = ms.backend.Game
	info.InventoryTimestamp = &ms.inventoryDate
	info.BuylistTimestamp = &ms.buylistDate
	info.CreditMultiplier = creditMultiplier
	return
}
