package gamenerdz

import (
	"context"
	"maps"
	"slices"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func init() {
	mtgban.Register("gamenerdz",
		[]matcher.Game{
			matcher.GameMagic, matcher.GameLorcana, matcher.GameOnePiece,
			matcher.GamePokemon,
		},
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			scraper, err := NewScraper(b)
			if err != nil {
				return nil, err
			}
			scraper.logCallback = opts.LogCallback
			if opts.MaxConcurrency != 0 {
				scraper.maxConcurrency = opts.MaxConcurrency
			}
			return scraper, nil
		})
	mtgban.Register("gamenerdz_sealed", slices.Sorted(maps.Keys(sealedShelves)),
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			scraper, err := NewScraperSealed(b)
			if err != nil {
				return nil, err
			}
			scraper.logCallback = opts.LogCallback
			if opts.MaxConcurrency != 0 {
				scraper.maxConcurrency = min(opts.MaxConcurrency, sealedConcurrency)
			}
			return scraper, nil
		})
	mtgban.RegisterSealedCatalog("gamenerdz_sealed",
		mtgban.SealedCatalog{IDName: sealedIDName, Numeric: true},
		func(ctx context.Context, b *matcher.Backend, _ mtgban.Options) ([]mtgban.SealedMatch, error) {
			return MatchSealedCatalog(ctx, b)
		})
}
