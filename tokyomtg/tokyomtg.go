// Package tokyomtg scrapes Tokyo MTG, a Japanese Magic store.
package tokyomtg

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	defaultConcurrency = 3

	// pagePause is how long a session waits between two pages.
	pagePause = 300 * time.Millisecond

	// pageTries is how many times a page is asked for before its shelf is
	// given up.
	pageTries = 3

	listingURL = baseURL + "/carddetails.html?sc="

	storeName = "Tokyo MTG"
	scansName = "Tokyo MTG Scans"
)

// availableMarketNames are the store's graded stock and the copies it sells
// one by one from a photo, whose price is not their printing's.
var availableMarketNames = []string{storeName, scansName}

var name2shorthand = map[string]string{
	storeName: "TM",
	scansName: "TMScans",
}

// TokyoMTG prices the English singles Tokyo MTG sells, in the dollars its
// storefront quotes.
type TokyoMTG struct {
	logCallback    mtgban.LogCallbackFunc
	maxConcurrency int

	backend *matcher.Backend

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord

	// split names the shelves whose variants have a shelf of their own.
	split map[string]bool

	priced, unplaced int
}

// NewScraper returns a scraper matching against b.
func NewScraper(b *matcher.Backend) *TokyoMTG {
	tm := TokyoMTG{backend: b}
	tm.inventory = mtgban.InventoryRecord{}
	tm.maxConcurrency = defaultConcurrency
	return &tm
}

func (tm *TokyoMTG) printf(format string, a ...any) {
	if tm.logCallback != nil {
		tm.logCallback("[TM] "+format, a...)
	}
}

// shelf is everything listed on one of the storefront's shelves.
type shelf struct {
	id, name string
	listings []tmListing

	// at holds the printings each listing may be.
	at map[string][]candidate
}

// readPage reads one page of a shelf, asking again when the read fails, and
// opening the session anew first when the storefront has forgotten the currency
// it was asked for.
func readPage(ctx context.Context, client *tmClient, setID string, offset int) ([]tmListing, int, error) {
	for try := 1; ; try++ {
		listings, last, err := client.listings(ctx, setID, offset)
		if err == nil || try == pageTries {
			return listings, last, err
		}
		if errors.Is(err, errNotDollars) {
			err = client.start(ctx)
			if err != nil {
				return nil, 0, err
			}
		}
		err = pause(ctx)
		if err != nil {
			return nil, 0, err
		}
	}
}

// readShelf reads every page of a shelf, a listing that moved between two of
// them counted once.
func (tm *TokyoMTG) readShelf(ctx context.Context, client *tmClient, set tmSet) (shelf, error) {
	out := shelf{id: set.ID, name: set.Name}
	seen := map[string]bool{}
	last := 0
	for offset := 0; offset <= last; offset += perPage {
		listings, lastOffset, err := readPage(ctx, client, set.ID, offset)
		if err != nil {
			return shelf{}, fmt.Errorf("%s from %d: %w", set.Name, offset, err)
		}
		last = max(last, lastOffset)
		for _, listing := range listings {
			if !seen[listing.ID] {
				seen[listing.ID] = true
				out.listings = append(out.listings, listing)
			}
		}
		err = pause(ctx)
		if err != nil {
			return shelf{}, err
		}
	}
	if last+perPage >= searchLimit {
		tm.printf("%s fills the %d results a search lists, and may hold more", set.Name, searchLimit)
	}
	return out, nil
}

func pause(ctx context.Context) error {
	timer := time.NewTimer(pagePause)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// placeShelf finds the printings of the graded stock on a shelf, opening the
// page of each listing the shelf leaves open.
func (tm *TokyoMTG) placeShelf(ctx context.Context, client *tmClient, s *shelf) error {
	var graded []tmListing
	for _, listing := range s.listings {
		// A copy in another language has no place in its set's run of ids
		if listing.Language == english && !unsupported(listing) && !isScan(listing) {
			graded = append(graded, listing)
		}
	}
	s.at = place(tm.backend, s.name, tm.split[s.name], graded, func(id string) (tmDetails, bool) {
		if ctx.Err() != nil {
			return tmDetails{}, false
		}
		page, err := client.details(ctx, id)
		if err != nil {
			tm.printf("%s: %v", listingURL+id, err)
			return tmDetails{}, false
		}
		return page, pause(ctx) == nil
	})
	return ctx.Err()
}

func (tm *TokyoMTG) processShelf(s shelf) {
	for _, listing := range s.listings {
		switch {
		case unsupported(listing):
		// A set's shelf repeats some of the copies the high-end page holds
		case isScan(listing) != (s.id == highEndID):
		case isScan(listing):
			tm.addScan(listing)
		default:
			for _, offer := range listing.Offers {
				tm.addOffer(s.name, listing, offer, s.at, storeName, tmCondition(offer.Played))
			}
		}
	}
}

// addScan files a copy sold by its photo, which has no place in its set's
// run of ids. The storefront quotes every one as a nonfoil, also where its
// printing only came in foil.
func (tm *TokyoMTG) addScan(listing tmListing) {
	named, grade, err := readScan(listing)
	if err != nil {
		tm.printf("%v", err)
		tm.printf("%q [%s] %s", listing.Name, listing.SetName, listingURL+listing.ID)
		return
	}
	for _, offer := range named.Offers {
		_, err := match(tm.backend, named.SetName, named, offer.Foil, nil)
		if errors.Is(err, matcher.ErrCardWrongFinish) {
			offer.Foil = true
		}
		tm.addOffer(named.SetName, named, offer, nil, scansName, grade)
	}
}

func (tm *TokyoMTG) addOffer(shelfName string, listing tmListing, offer tmOffer, at map[string][]candidate, seller string, grade mtgban.Condition) {
	link := listingURL + listing.ID
	cardID, err := match(tm.backend, shelfName, listing, offer.Foil, at)
	if errors.Is(err, matcher.ErrUnsupported) {
		return
	}
	if err != nil {
		if errors.Is(err, errUnplaced) {
			tm.unplaced++
		}
		tm.printf("%v", err)
		tm.printf("%q [%s] foil:%t %s", listing.Name, shelfName, offer.Foil, link)
		var alias *matcher.AliasingError
		if errors.As(err, &alias) {
			for _, probe := range alias.Probe() {
				co, _ := tm.backend.GetUUID(probe)
				tm.printf("- %s", co)
			}
		}
		return
	}

	err = tm.inventory.Add(cardID, &mtgban.InventoryEntry{
		Conditions: grade,
		Price:      offer.Price,
		Quantity:   offer.Quantity,
		URL:        link,
		OriginalID: listing.ID,
		InstanceID: offer.ID,
		SellerName: seller,
	})
	if err != nil {
		if !errors.Is(err, mtgban.ErrDuplicateEntry) {
			tm.printf("%v", err)
		}
		return
	}
	tm.priced++
}

// tmCondition reads the store's two grades. Regular allows slight whitening
// and scuffs; Played takes in every heavier wear still fit for sleeved play.
func tmCondition(played bool) mtgban.Condition {
	if played {
		return mtgban.MP
	}
	return mtgban.NM
}

func (tm *TokyoMTG) scrape(ctx context.Context) error {
	// A session is served one page at a time, so each worker holds its own
	workers := max(tm.maxConcurrency, 1)
	sessions := make(chan *tmClient, workers)
	var sets []tmSet
	for i := range workers {
		client, err := newClient()
		if err != nil {
			return err
		}
		err = client.start(ctx)
		if err != nil {
			return err
		}
		if i == 0 {
			sets, err = client.sets(ctx)
			if err != nil {
				return err
			}
		}
		sessions <- client
	}
	tm.printf("Found %d sets", len(sets))
	tm.split = splitShelves(sets)
	sets = append(sets, tmSet{ID: highEndID, Name: "High End"})

	failed := mtgban.WorkerPool(ctx, workers, sets,
		func(ctx context.Context, set tmSet, results chan<- shelf) error {
			client := <-sessions
			defer func() { sessions <- client }()
			s, err := tm.readShelf(ctx, client, set)
			if err != nil {
				return err
			}
			err = tm.placeShelf(ctx, client, &s)
			if err != nil {
				return err
			}
			results <- s
			return nil
		},
		tm.processShelf,
		tm.printf,
	)
	err := ctx.Err()
	if err != nil {
		return err
	}
	// A short walk would replace a full inventory with part of it
	if failed > 0 {
		return fmt.Errorf("%d of %d sets failed", failed, len(sets))
	}
	if tm.priced == 0 {
		return errors.New("no set holds a card in stock")
	}
	tm.printf("Priced %d offers, left out %d whose printing the listing does not tell", tm.priced, tm.unplaced)
	return nil
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (tm *TokyoMTG) Load(ctx context.Context) error {
	err := tm.scrape(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err)
	}
	tm.inventoryDate = time.Now()
	return nil
}

// Inventory returns what Load collected. See mtgban.Seller.
func (tm *TokyoMTG) Inventory() mtgban.InventoryRecord {
	return tm.inventory
}

// MarketNames names the sub-sellers this market splits into. See
// mtgban.Market.
func (tm *TokyoMTG) MarketNames() []string {
	return availableMarketNames
}

// InfoForScraper describes one of the sub-scrapers named above.
func (tm *TokyoMTG) InfoForScraper(name string) mtgban.ScraperInfo {
	info := tm.Info()
	info.Name = name
	info.Shorthand = name2shorthand[name]
	return info
}

// Info describes this scraper. See mtgban.Scraper.
func (tm *TokyoMTG) Info() (info mtgban.ScraperInfo) {
	info.Name = storeName
	info.Shorthand = name2shorthand[storeName]
	info.Family = "TM"
	info.CountryFlag = "JP"
	info.InventoryTimestamp = &tm.inventoryDate
	info.Game = tm.backend.Game
	return
}
