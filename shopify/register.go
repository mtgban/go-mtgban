package shopify

import (
	"maps"
	"slices"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func init() {
	for _, s := range stores {
		if len(s.games) > 0 {
			mtgban.Register(s.key, slices.Sorted(maps.Keys(s.games)),
				func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
					scraper, err := newScraper(b, s)
					if err != nil {
						return nil, err
					}
					scraper.logCallback = opts.LogCallback
					if s.buylistURL != "" {
						return newBuyer(scraper)
					}
					return scraper, nil
				})
		}
		if len(s.sealed) > 0 {
			mtgban.Register(s.key+"_sealed", slices.Sorted(maps.Keys(s.sealed)),
				func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
					scraper, err := newSealedScraper(b, s)
					if err != nil {
						return nil, err
					}
					scraper.logCallback = opts.LogCallback
					return scraper, nil
				})
		}
	}
}
