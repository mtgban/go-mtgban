package bigcommerce

import (
	"maps"
	"slices"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func init() {
	for _, s := range stores {
		mtgban.Register(s.key, slices.Sorted(maps.Keys(s.games)),
			func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
				scraper := newScraper(b, s)
				scraper.logCallback = opts.LogCallback
				return scraper, nil
			})
		mtgban.Register(s.key+"_sealed", slices.Sorted(maps.Keys(s.sealed)),
			func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
				scraper := newSealedScraper(b, s)
				scraper.logCallback = opts.LogCallback
				return scraper, nil
			})
	}
}
