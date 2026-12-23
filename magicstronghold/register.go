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
}
