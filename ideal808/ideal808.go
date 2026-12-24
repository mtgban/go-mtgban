package ideal808

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// creditMultiplier is what the buylist pays in store credit, 20% over cash.
const creditMultiplier = 1.2

// gradeFee is taken off what the buylist pays for a copy below NM.
const gradeFee = 0.25

// gradePayouts are the shares of the NM price the buylist pays for the other
// grades, off its FAQ page.
var gradePayouts = map[mtgban.Condition]float64{
	mtgban.SP: 0.5,
	mtgban.MP: 0.25,
	mtgban.HP: 0.1,
	mtgban.PO: 0.01,
}

// games are the shop's ids of the games it sells.
var games = map[matcher.Game]int{
	matcher.GameMagic:         1,
	matcher.GameYuGiOh:        2,
	matcher.GamePokemon:       3,
	matcher.GameFleshAndBlood: 62,
	matcher.GameOnePiece:      68,
	matcher.GameLorcana:       71,
	matcher.GameGundam:        86,
	matcher.GameRiftbound:     89,
}

var errNothing = errors.New("no card priced")

// Ideal808 prices the singles of one game the shop sells and buys.
type Ideal808 struct {
	logCallback    mtgban.LogCallbackFunc
	disableRetail  bool
	disableBuylist bool

	backend *matcher.Backend
	game    int
	client  *client

	inventoryDate time.Time
	buylistDate   time.Time
	inventory     mtgban.InventoryRecord
	buylist       mtgban.BuylistRecord

	// held are the listings of the list being read that may say Limited
	// for Unlimited, or the reverse, each with why it was refused.
	held []heldListing
}

type heldListing struct {
	listing
	err error
}

// NewScraper returns a scraper for the backend's game.
func NewScraper(b *matcher.Backend) (*Ideal808, error) {
	game, found := games[b.Game]
	if !found {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	i := &Ideal808{
		backend:   b,
		game:      game,
		inventory: mtgban.InventoryRecord{},
		buylist:   mtgban.BuylistRecord{},
	}
	i.client = newClient(i.printf)
	return i, nil
}

func (i *Ideal808) printf(format string, a ...any) {
	if i.logCallback != nil {
		i.logCallback("[IDEAL808] "+format, a...)
	}
}

// resolve finds the printing of a listing, and logs why where it cannot. A
// listing that may say the other word waits for the end of its list.
func (i *Ideal808) resolve(p product, baseURL string) (string, listing, bool) {
	l, err := readListing(p)
	var cardID string
	if err == nil {
		cardID, err = match(i.backend, l)
	}
	if errors.Is(err, matcher.ErrUnsupported) {
		return "", l, false
	}
	_, paired := otherWord[l.finish]
	if paired && errors.Is(err, matcher.ErrCardWrongFinish) {
		i.held = append(i.held, heldListing{l, err})
		return "", l, false
	}
	if err != nil {
		i.refuse(p, err, baseURL)
		return "", l, false
	}
	return cardID, l, true
}

func (i *Ideal808) refuse(p product, err error, baseURL string) {
	i.printf("%v", err)
	i.printf("%q | %s | %s | %s | %s", p.name, p.set, p.number, p.description, baseURL+p.path)
	var alias *matcher.AliasingError
	if errors.As(err, &alias) {
		for _, probe := range alias.Probe() {
			co, _ := i.backend.GetUUID(probe)
			i.printf("- %s", co)
		}
	}
}

// resolveHeld finds the printings of the held listings under the other word,
// once their list is read. One whose printing the shop also listed under its
// own word is a second price for it, and stays refused.
func (i *Ideal808) resolveHeld(baseURL string, priced func(cardID string) bool, add func(cardID string, l listing)) {
	// Retail holds a listing per grade: all are read before one is added
	cardIDs := make([]string, len(i.held))
	for n, h := range i.held {
		cardID, err := matchOther(i.backend, h.listing)
		if err != nil || priced(cardID) {
			i.refuse(h.product, h.err, baseURL)
			continue
		}
		cardIDs[n] = cardID
	}
	for n, h := range i.held {
		if cardIDs[n] != "" {
			add(cardIDs[n], h.listing)
		}
	}
	i.held = nil
}

func (i *Ideal808) processRetail(p product) {
	if p.price <= 0 || p.quantity <= 0 {
		return
	}
	cardID, l, found := i.resolve(p, retailURL)
	if !found {
		return
	}
	i.sell(cardID, l)
}

func (i *Ideal808) sell(cardID string, l listing) {
	p := l.product
	err := i.inventory.Add(cardID, &mtgban.InventoryEntry{
		Conditions: l.condition,
		Price:      p.price,
		Quantity:   p.quantity,
		URL:        retailURL + p.path,
		OriginalID: p.tcgID,
		InstanceID: p.id,
	})
	if err != nil {
		i.printf("%s", err.Error())
	}
}

func (i *Ideal808) processBuylist(p product) {
	if p.price <= 0 {
		return
	}
	cardID, l, found := i.resolve(p, buylistURL)
	if !found {
		return
	}
	i.buy(cardID, l)
}

func (i *Ideal808) buy(cardID string, l listing) {
	p := l.product
	var ratio, sellPrice float64
	for _, entry := range i.inventory[cardID] {
		if entry.Conditions == mtgban.NM {
			sellPrice = entry.Price
			break
		}
	}
	if sellPrice > 0 {
		ratio = p.price / sellPrice * 100
	}
	for _, grade := range mtgban.FullGradeTags {
		price := p.price
		if grade != mtgban.NM {
			price = math.Round((price*gradePayouts[grade]-gradeFee)*100) / 100
		}
		if price <= 0 {
			continue
		}
		err := i.buylist.Add(cardID, &mtgban.BuylistEntry{
			Conditions: grade,
			BuyPrice:   price,
			PriceRatio: ratio,
			Quantity:   p.quantity,
			URL:        buylistURL + p.path,
			OriginalID: p.tcgID,
			InstanceID: p.id,
		})
		if err != nil {
			i.printf("%s", err.Error())
		}
	}
}

func (i *Ideal808) sold(cardID string) bool {
	return len(i.inventory[cardID]) > 0
}

func (i *Ideal808) bought(cardID string) bool {
	return len(i.buylist[cardID]) > 0
}

// SetConfig picks the halves Load fetches. See mtgban.Scraper.
func (i *Ideal808) SetConfig(opt mtgban.ScraperOptions) {
	i.disableRetail = opt.DisableRetail
	i.disableBuylist = opt.DisableBuylist
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (i *Ideal808) Load(ctx context.Context) error {
	var errs []error
	if !i.disableRetail {
		err := i.client.products(ctx, retailURL, i.game, singlesType, i.processRetail)
		// A list cut short may lack a held listing's product under its own word
		if err == nil {
			i.resolveHeld(retailURL, i.sold, i.sell)
		} else {
			i.held = nil
		}
		if err == nil && len(i.inventory) == 0 {
			err = errNothing
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err))
		} else {
			i.inventoryDate = time.Now()
		}
	}
	if !i.disableBuylist {
		err := i.client.products(ctx, buylistURL, i.game, singlesType, i.processBuylist)
		if err == nil {
			i.resolveHeld(buylistURL, i.bought, i.buy)
		} else {
			i.held = nil
		}
		if err == nil && len(i.buylist) == 0 {
			err = errNothing
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrBuylistLoad, err))
		} else {
			i.buylistDate = time.Now()
		}
	}
	return errors.Join(errs...)
}

// Inventory returns what Load collected. See mtgban.Seller.
func (i *Ideal808) Inventory() mtgban.InventoryRecord {
	return i.inventory
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (i *Ideal808) Buylist() mtgban.BuylistRecord {
	return i.buylist
}

// Info describes this scraper. See mtgban.Scraper.
func (i *Ideal808) Info() (info mtgban.ScraperInfo) {
	info.Name = "Ideal808"
	info.Shorthand = "IDEAL808"
	info.Family = "IDEAL808"
	info.Game = i.backend.Game
	info.InventoryTimestamp = &i.inventoryDate
	info.BuylistTimestamp = &i.buylistDate
	info.CreditMultiplier = creditMultiplier
	return
}
