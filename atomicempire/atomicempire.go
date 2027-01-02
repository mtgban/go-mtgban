package atomicempire

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// creditMultiplier is what the buylist pays in store credit, 30% over cash.
const creditMultiplier = 1.3

var errNothing = errors.New("no card priced")

// AtomicEmpire prices the Magic singles the shop sells and buys.
type AtomicEmpire struct {
	logCallback    mtgban.LogCallbackFunc
	disableRetail  bool
	disableBuylist bool

	backend *matcher.Backend
	client  *client

	inventoryDate time.Time
	buylistDate   time.Time
	inventory     mtgban.InventoryRecord
	buylist       mtgban.BuylistRecord
}

// NewScraper returns a scraper for the shop's singles.
func NewScraper(b *matcher.Backend) *AtomicEmpire {
	ae := &AtomicEmpire{
		backend:   b,
		inventory: mtgban.InventoryRecord{},
		buylist:   mtgban.BuylistRecord{},
	}
	ae.client = newClient(ae.printf)
	return ae
}

func (ae *AtomicEmpire) printf(format string, a ...any) {
	if ae.logCallback != nil {
		ae.logCallback("[AE] "+format, a...)
	}
}

// place finds the printing of every product, by the product's id. The products
// whose titles leave a choice, and those that claim one card, are told apart by
// their artist. One printing that two still claim is left out.
func (ae *AtomicEmpire) place(ctx context.Context, products []product) (map[string]string, error) {
	var distinct []*product
	seen := map[string]bool{}
	placed := map[string]string{}
	refused := map[string]error{}
	for i := range products {
		p := &products[i]
		if seen[p.id] {
			continue
		}
		seen[p.id] = true
		distinct = append(distinct, p)
		cardID, err := match(ae.backend, readListing(p))
		if err != nil {
			refused[p.id] = err
			continue
		}
		placed[p.id] = cardID
	}

	contested := ae.contested(distinct, placed)
	for _, p := range distinct {
		if !contested[p.id] && !(p.wanted() && drawable(refused[p.id])) {
			continue
		}
		delete(placed, p.id)
		cardID, err := ae.matchDrawn(ctx, p)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		refused[p.id] = err
		if err == nil {
			placed[p.id] = cardID
		}
	}

	claims := map[string][]*product{}
	for _, p := range distinct {
		cardID, found := placed[p.id]
		if found {
			claims[cardID] = append(claims[cardID], p)
		} else if p.wanted() {
			// The buylist has thousands of cards nobody sells or buys
			ae.logRefusal(p, refused[p.id])
		}
	}
	for cardID, claimants := range claims {
		if len(claimants) == 1 {
			continue
		}
		co, _ := ae.backend.GetUUID(cardID)
		ae.printf("%d products on %s", len(claimants), co)
		for _, p := range claimants {
			ae.printf("- %q | %s | %s", p.name, p.set, p.url())
			delete(placed, p.id)
		}
	}
	return placed, nil
}

// contested returns the products on a card that two of them claim in one
// finish. The other finish is as much in doubt, with a single product or not. A
// card that none of them sells or buys is not worth a look.
func (ae *AtomicEmpire) contested(products []*product, placed map[string]string) map[string]bool {
	claims := map[string]int{}
	doubted := map[string]bool{}
	wanted := map[string]bool{}
	numbers := map[string]string{}
	for _, p := range products {
		cardID, found := placed[p.id]
		if !found {
			continue
		}
		co, _ := ae.backend.GetUUID(cardID)
		// The foil of a card of Secret Lair can have a number with a star
		numbers[p.id] = co.SetCode + " " + strings.TrimSuffix(co.Number, "★")
		claims[cardID]++
		if claims[cardID] > 1 {
			doubted[numbers[p.id]] = true
		}
		if p.wanted() {
			wanted[numbers[p.id]] = true
		}
	}
	contested := map[string]bool{}
	for id, number := range numbers {
		contested[id] = doubted[number] && wanted[number]
	}
	return contested
}

// matchDrawn matches a product with the artist its page names.
func (ae *AtomicEmpire) matchDrawn(ctx context.Context, p *product) (string, error) {
	artist, err := ae.client.artist(ctx, p.id)
	if err != nil {
		return "", err
	}
	l := readListing(p)
	l.artist = artist
	return match(ae.backend, l)
}

// drawable reports a refusal that an artist can settle.
func drawable(err error) bool {
	var alias *matcher.AliasingError
	return errors.Is(err, errArtist) || errors.Is(err, errAmbiguous) || errors.As(err, &alias)
}

func (ae *AtomicEmpire) logRefusal(p *product, err error) {
	if errors.Is(err, matcher.ErrUnsupported) {
		return
	}
	ae.printf("%v", err)
	ae.printf("%q | %s | %s", p.name, p.set, p.url())
	var alias *matcher.AliasingError
	if errors.As(err, &alias) {
		for _, probe := range alias.Probe() {
			co, _ := ae.backend.GetUUID(probe)
			ae.printf("- %s", co)
		}
	}
}

func (ae *AtomicEmpire) addRetail(cardID string, p *product) {
	for _, o := range p.offers {
		grade, found := conditions[o.grade]
		if !found {
			ae.printf("unknown grade %q of %q", o.grade, p.name)
			continue
		}
		err := ae.inventory.Add(cardID, &mtgban.InventoryEntry{
			Conditions: grade,
			Price:      o.price,
			Quantity:   o.quantity,
			URL:        p.url(),
			OriginalID: p.id,
			InstanceID: o.id,
		})
		if err != nil {
			ae.printf("%s", err.Error())
		}
	}
}

func (ae *AtomicEmpire) addBuylist(cardID string, p *product) {
	err := ae.buylist.Add(cardID, &mtgban.BuylistEntry{
		Conditions: mtgban.NM,
		BuyPrice:   p.buyPrice,
		Quantity:   p.buyLimit,
		// A card's page shows what the shop pays only when asked
		URL:        p.url() + "?buylist=1",
		OriginalID: p.id,
	})
	if err != nil {
		ae.printf("%s", err.Error())
	}
}

// fetch lists a half of the catalog.
func (ae *AtomicEmpire) fetch(ctx context.Context, buylist bool) ([]product, error) {
	var products []product
	err := ae.client.products(ctx, buylist, func(p *product) { products = append(products, *p) })
	if err != nil {
		return nil, err
	}
	return products, nil
}

// SetConfig picks the halves Load fetches. See mtgban.Scraper.
func (ae *AtomicEmpire) SetConfig(opt mtgban.ScraperOptions) {
	ae.disableRetail = opt.DisableRetail
	ae.disableBuylist = opt.DisableBuylist
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (ae *AtomicEmpire) Load(ctx context.Context) error {
	var errs []error
	var selling, buying []product
	var err error
	if !ae.disableRetail {
		selling, err = ae.fetch(ctx, false)
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err))
		}
	}
	if !ae.disableBuylist {
		buying, err = ae.fetch(ctx, true)
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrBuylistLoad, err))
		}
	}

	// The buylist has the cards that are out of stock too, and those not
	// wanted, which tells more of the products sharing a printing
	placed, err := ae.place(ctx, slices.Concat(selling, buying))
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for i := range selling {
		cardID, found := placed[selling[i].id]
		if found {
			ae.addRetail(cardID, &selling[i])
		}
	}
	for i := range buying {
		cardID, found := placed[buying[i].id]
		if found && buying[i].buyPrice > 0 {
			ae.addBuylist(cardID, &buying[i])
		}
	}
	if len(ae.inventory) > 0 {
		ae.inventoryDate = time.Now()
	} else if len(selling) > 0 {
		errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, errNothing))
	}
	if len(ae.buylist) > 0 {
		ae.buylistDate = time.Now()
	} else if len(buying) > 0 {
		errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrBuylistLoad, errNothing))
	}
	return errors.Join(errs...)
}

// Inventory returns what Load collected. See mtgban.Seller.
func (ae *AtomicEmpire) Inventory() mtgban.InventoryRecord {
	return ae.inventory
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (ae *AtomicEmpire) Buylist() mtgban.BuylistRecord {
	return ae.buylist
}

// Info describes this scraper. See mtgban.Scraper.
func (ae *AtomicEmpire) Info() (info mtgban.ScraperInfo) {
	info.Name = "Atomic Empire"
	info.Shorthand = "AE"
	info.Family = "AE"
	info.Game = ae.backend.Game
	info.InventoryTimestamp = &ae.inventoryDate
	info.BuylistTimestamp = &ae.buylistDate
	info.CreditMultiplier = creditMultiplier
	return
}
