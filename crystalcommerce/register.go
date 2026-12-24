package crystalcommerce

import (
	"maps"
	"slices"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func init() {
	for _, s := range stores {
		if len(s.games) > 0 {
			registerSingles(s)
		}
		if len(s.sealed) > 0 {
			registerSealed(s)
		}
	}
}

func registerSingles(s store) {
	mtgban.Register(s.key, slices.Sorted(maps.Keys(s.games)),
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			scraper := newScraper(b, s)
			scraper.logCallback = opts.LogCallback
			if slices.Contains(s.buys, b.Game) {
				return newBuyer(scraper), nil
			}
			return scraper, nil
		})
}

func registerSealed(s store) {
	mtgban.Register(s.key+"_sealed", slices.Sorted(maps.Keys(s.sealed)),
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			scraper := newSealedScraper(b, s)
			scraper.logCallback = opts.LogCallback
			return scraper, nil
		})
}
