package storepass

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/mtgban/go-mtgban/mtgban"
)

// A bound far past the deepest feed a store serves today, purely so a feed
// that never answers empty keeps the crawl finite.
const maxPages = 5000

// Crawler walks every product of one mode of a feed, reaching past the
// platform's result window.
type Crawler struct {
	Client         *Client
	MaxConcurrency int
	// Strict makes a crawl that lost a page, or was cancelled, an error
	// rather than a short answer, and ends it after the round that lost it.
	Strict bool
	// Counted ends the crawl once it has as many products as the feed says it
	// holds, for a store whose count can be trusted. With Strict, one ending
	// well short of the count is an error.
	Counted bool
	// Logf reports what the crawl decided and the pages that would not
	// load. A nil one stays quiet.
	Logf func(format string, a ...any)
}

func (cr *Crawler) printf(format string, a ...any) {
	if cr.Logf != nil {
		cr.Logf(format, a...)
	}
}

// crawlState is what one mode's passes accumulate together: the products any
// pass already processed, and the rarity and finish vocabularies harvested
// from the rows themselves, so a narrower slice never has to be known ahead
// of time.
type crawlState struct {
	seen     map[string]bool
	rarities map[string]bool
	finishes map[string]bool
	process  func(Product)

	// total is how many products to stop at, zero to look for more.
	total int

	// missed counts the pages that would not load.
	missed int

	// lost is the first page that would not load, written by the workers.
	mu   sync.Mutex
	lost error
}

func (s *crawlState) lose(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lost == nil {
		s.lost = err
	}
}

// complete reports whether the crawl holds all the feed said it has.
func (s *crawlState) complete() bool {
	return s.total > 0 && len(s.seen) >= s.total
}

// Crawl hands process every product of one mode, once each, the first time
// any pass reaches it, and reports how many it handed over. process is
// called from one goroutine at a time.
//
// One ordering cannot see past the feed's result window, so coverage widens
// as far as each slice proves it needs: the alphabet forward, then backward
// only when the forward pass was cut off, and a slice whose own two windows
// both ran out split along the next axis - rarity, then finish, then set,
// each vocabulary read from the crawl itself or the store's own filters.
// Every decision reads what the crawl observed rather than where the window
// sat last measured, so the store resizing it resizes the crawl.
func (cr *Crawler) Crawl(ctx context.Context, mode string, process func(Product)) (int, error) {
	state := &crawlState{
		seen:     map[string]bool{},
		rarities: map[string]bool{},
		finishes: map[string]bool{},
		process:  process,
	}
	err := cr.widen(ctx, mode, map[string]string{}, cr.axes(), state)
	if state.missed > 0 {
		cr.printf("Lost %d pages of %s", state.missed, mode)
	}
	if err == nil && cr.Strict {
		err = cr.stopped(ctx, state)
	}
	if err == nil && len(state.seen) < state.total {
		cr.printf("Reached %d of %d products of %s", len(state.seen), state.total, mode)
		// A few leave the feed while it is read
		if cr.Strict && state.total-len(state.seen) > max(state.total/50, 1) {
			err = fmt.Errorf("reached %d of %d products", len(state.seen), state.total)
		}
	}
	return len(state.seen), err
}

// stopped is why a crawl should ask for nothing more: its context is done,
// or it is Strict and a page is already lost.
func (cr *Crawler) stopped(ctx context.Context, state *crawlState) error {
	if !cr.Strict {
		return ctx.Err()
	}
	return cmp.Or(ctx.Err(), state.lost)
}

// sliceAxis is one way a slice too deep for the crawl windows can be split
// further: the query parameter that narrows it, and where its values come
// from once the wider passes have run.
type sliceAxis struct {
	param  string
	values func(ctx context.Context, state *crawlState) ([]string, error)
}

func (cr *Crawler) axes() []sliceAxis {
	fromState := func(pick func(*crawlState) map[string]bool) func(context.Context, *crawlState) ([]string, error) {
		return func(_ context.Context, state *crawlState) ([]string, error) {
			return slices.Sorted(maps.Keys(pick(state))), nil
		}
	}
	return []sliceAxis{
		{"rarity", fromState(func(s *crawlState) map[string]bool { return s.rarities })},
		{"finish", fromState(func(s *crawlState) map[string]bool { return s.finishes })},
		// The set list comes from the store rather than the harvest: it is
		// the one vocabulary wide enough that a slice of it can hold
		// products every wider pass ran out of window before reaching.
		{"set_name", func(ctx context.Context, _ *crawlState) ([]string, error) {
			return cr.Client.sets(ctx)
		}},
	}
}

// widen crawls one slice of the feed both ways, and when both windows ran
// out with products still unserved, splits the slice along the next axis and
// widens each piece the same way. A slice no axis is left to split reports
// its unreachable middle instead of guessing at one.
//
// A last page can be flush by chance - a feed holding an exact multiple of
// the page size ends looking cut - so looking cut is never enough on its
// own: only a backward pass that reached products the forward one could not
// proves something sat past the window. A backward pass that found nothing
// new proves the opposite, whatever the page edges looked like, and the
// slice is done.
func (cr *Crawler) widen(ctx context.Context, mode string, filters map[string]string, axes []sliceAxis, state *crawlState) error {
	err := cr.stopped(ctx, state)
	if err != nil {
		return err
	}
	if state.complete() {
		return nil
	}
	hint, count, err := cr.Client.size(ctx, mode, filters)
	if err != nil {
		return err
	}
	if cr.Counted && len(filters) == 0 {
		state.total = count
	}

	if !cr.crawl(ctx, mode, SortForward, filters, hint, state) || state.complete() {
		return nil
	}
	before := len(state.seen)
	if !cr.crawl(ctx, mode, SortBackward, filters, hint, state) || state.complete() {
		return nil
	}
	if len(state.seen) == before {
		return nil
	}
	if len(axes) == 0 {
		cr.printf("%s slice %v exceeds both crawl windows, its middle is unreachable", mode, filters)
		return nil
	}

	cr.printf("%s slice %v cut both ways, splitting by %s", mode, filters, axes[0].param)
	values, err := axes[0].values(ctx, state)
	if err != nil {
		return err
	}
	for _, value := range values {
		sub := maps.Clone(filters)
		sub[axes[0].param] = value
		err := cr.widen(ctx, mode, sub, axes[1:], state)
		if err != nil {
			return err
		}
	}
	return nil
}

// crawl fetches every page of one ordering, optionally narrowed to a slice,
// processing what it has not seen yet and noting the rarities and finishes
// it passes. It reports whether the feed was cut off rather than finished: a
// catalog that really ends leaves a ragged last page, so ending flush on a
// full one means the result window ran out with products still unserved.
// That reads the cut wherever the window happens to sit, at the cost of a
// false positive when a catalog is an exact multiple of the page size, which
// only spends a redundant pass.
//
// How full a full page is comes from the pages this crawl was served rather
// than from a number written here: every page but the last carries the same
// count, so the widest one seen is the size the feed is serving - and a
// store can serve differently sized pages per mode.
//
// The page count the feed reports is only a fan-out hint: Game Nerdz
// understates both modes, by as much as half, so the walk keeps fanning out
// rounds of pages until one of them comes back empty, which is the only way
// this feed ends. The bound is not a page the crawl expects to reach; it
// only keeps a misbehaving feed finite.
//
// A page that will not load does not stop the walk unless the crawl is
// Strict: the pool logs it and carries on, and the walk still ends at the
// first empty page behind it. A Strict crawl, and any whose context is done,
// asks for no round after the one it stopped in.
func (cr *Crawler) crawl(ctx context.Context, mode, sortDir string, filters map[string]string, hint int, state *crawlState) bool {
	if hint < 1 {
		hint = 1
	}

	lastPage := 0
	lastPageLen := 0
	fullPageLen := 0
	pages := 0
	sawEmpty := false
	consume := func(result pageResult) {
		if len(result.products) == 0 {
			sawEmpty = true
			return
		}
		pages++
		if len(result.products) > fullPageLen {
			fullPageLen = len(result.products)
		}
		if result.page > lastPage {
			lastPage = result.page
			lastPageLen = len(result.products)
		}
		for _, product := range result.products {
			if state.seen[product.ID] {
				continue
			}
			state.seen[product.ID] = true
			if product.ProductData.Rarity != "" {
				state.rarities[product.ProductData.Rarity] = true
			}
			if product.SelectedFinish != "" {
				state.finishes[product.SelectedFinish] = true
			}
			state.process(product)
		}
	}

	// A round asks for no more pages than a few per worker, since a feed
	// can report ten times the pages its window serves.
	round := min(hint, 4*max(cr.MaxConcurrency, 1))
	for start := 1; !sawEmpty && !state.complete() && start <= maxPages && cr.stopped(ctx, state) == nil; start += round {
		pageNums := make([]int, 0, round)
		for page := start; page < start+round && page <= maxPages; page++ {
			pageNums = append(pageNums, page)
		}

		state.missed += mtgban.WorkerPool(ctx, cr.MaxConcurrency, pageNums,
			func(ctx context.Context, page int, results chan<- pageResult) error {
				products, err := cr.Client.page(ctx, mode, page, sortDir, filters)
				if err != nil {
					err = fmt.Errorf("page %d: %w", page, err)
					state.lose(err)
					return err
				}
				results <- pageResult{page: page, products: products}
				return nil
			},
			consume,
			cr.printf,
		)
	}

	// One page of its own says nothing: it is both the widest and the last,
	// and a result window running out inside a single page is not what the
	// feed does.
	return pages > 1 && lastPageLen == fullPageLen
}

type pageResult struct {
	page     int
	products []Product
}
