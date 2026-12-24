package magicstronghold

import (
	"maps"
	"slices"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func init() {
	mtgban.Register("magicstronghold", slices.Sorted(maps.Keys(games)),
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			scraper, err := NewScraper(b)
			if err != nil {
				return nil, err
			}
			scraper.logCallback = opts.LogCallback
			return scraper, nil
		})
	mtgban.Register("magicstronghold_sealed", slices.Sorted(maps.Keys(sealedCategories)),
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			scraper := newSealedScraper(b)
			scraper.logCallback = opts.LogCallback
			return scraper, nil
		})
}
