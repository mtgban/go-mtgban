package facetofacegames

import (
	"maps"
	"slices"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// SecretAPIKey is the environment variable name bantool reads the partner
// key from.
const SecretAPIKey = "F2F_KEY"

func init() {
	mtgban.Register("facetofacegames", slices.Sorted(maps.Keys(f2fGames)),
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			key, err := opts.Secret(SecretAPIKey)
			if err != nil {
				return nil, err
			}
			scraper, err := NewScraper(b, key)
			if err != nil {
				return nil, err
			}
			scraper.logCallback = opts.LogCallback
			scraper.partner = opts.Affiliate
			return scraper, nil
		})
	mtgban.Register("facetofacegames_sealed", slices.Sorted(maps.Keys(sealedGames)),
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			key, err := opts.Secret(SecretAPIKey)
			if err != nil {
				return nil, err
			}
			scraper, err := NewScraperSealed(b, key)
			if err != nil {
				return nil, err
			}
			scraper.logCallback = opts.LogCallback
			scraper.partner = opts.Affiliate
			return scraper, nil
		})
}
