package bazaarofmagic

import (
	"maps"
	"slices"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func init() {
	mtgban.Register("bazaarofmagic", slices.Sorted(maps.Keys(singlesCategories)),
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			scraper, err := NewScraper(b)
			if err != nil {
				return nil, err
			}
			scraper.logCallback = opts.LogCallback
			proxy, err := opts.ProxyPool()
			if err != nil {
				return nil, err
			}
			if proxy != nil {
				scraper.client = newClient(proxy, scraper.printf)
				scraper.printf("Requests go out through %s", proxy.Hostname())
			}
			// The site rate limits, so a caller may only lower the
			// concurrency, never raise it.
			if opts.MaxConcurrency != 0 && opts.MaxConcurrency < scraper.maxConcurrency {
				scraper.maxConcurrency = opts.MaxConcurrency
			}
			return scraper, nil
		})
	mtgban.Register("bazaarofmagic_sealed", slices.Sorted(maps.Keys(sealedCategories)),
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			scraper, err := NewScraperSealed(b)
			if err != nil {
				return nil, err
			}
			scraper.logCallback = opts.LogCallback
			proxy, err := opts.ProxyPool()
			if err != nil {
				return nil, err
			}
			if proxy != nil {
				scraper.client = newClient(proxy, scraper.printf)
				scraper.printf("Requests go out through %s", proxy.Hostname())
			}
			return scraper, nil
		})
}
