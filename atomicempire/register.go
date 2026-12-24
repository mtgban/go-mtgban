package atomicempire

import (
	"maps"
	"slices"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func init() {
	mtgban.Register("atomicempire", []matcher.Game{matcher.GameMagic},
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			scraper := NewScraper(b)
			scraper.logCallback = opts.LogCallback
			return scraper, nil
		})
	mtgban.Register("atomicempire_sealed", slices.Sorted(maps.Keys(makers)),
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			scraper := newSealedScraper(b)
			scraper.logCallback = opts.LogCallback
			return scraper, nil
		})
}
