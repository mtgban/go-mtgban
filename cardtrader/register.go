package cardtrader

import (
	"context"
	"slices"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// SecretToken is the environment variable bantool reads the API token from.
const SecretToken = "CARDTRADER_TOKEN_BEARER"

// sealedGames are the games ctGames answers for that bantool schedules a
// Card Trader sealed run under.
var sealedGames = []matcher.Game{
	matcher.GameMagic, matcher.GameLorcana, matcher.GameRiftbound,
	matcher.GameOnePiece, matcher.GamePokemon, matcher.GameYuGiOh,
	matcher.GameFleshAndBlood, matcher.GameGundam,
}

// registeredGames are the games of a singles run: Palworld as well, whose
// sealed product NewScraperSealed refuses.
var registeredGames = append(slices.Clone(sealedGames), matcher.GamePalworld)

func init() {
	mtgban.Register("cardtrader", registeredGames,
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			token, err := opts.Secret(SecretToken)
			if err != nil {
				return nil, err
			}
			scraper, err := NewScraperMarket(b, token)
			if err != nil {
				return nil, err
			}
			scraper.logCallback = opts.LogCallback
			scraper.targetEdition = opts.TargetEdition
			scraper.shareCode = opts.Affiliate
			if opts.MaxConcurrency != 0 {
				scraper.maxConcurrency = opts.MaxConcurrency
			}
			return scraper, nil
		})

	mtgban.Register("cardtrader_sealed", sealedGames,
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			token, err := opts.Secret(SecretToken)
			if err != nil {
				return nil, err
			}
			scraper, err := NewScraperSealed(b, token)
			if err != nil {
				return nil, err
			}
			scraper.logCallback = opts.LogCallback
			scraper.targetEdition = opts.TargetEdition
			scraper.shareCode = opts.Affiliate
			if opts.MaxConcurrency != 0 {
				scraper.maxConcurrency = opts.MaxConcurrency
			}
			return scraper, nil
		})
	mtgban.RegisterSealedCatalog("cardtrader_sealed",
		mtgban.SealedCatalog{IDName: "cardtraderId", Numeric: true, Complete: true},
		func(ctx context.Context, b *matcher.Backend, opts mtgban.Options) ([]mtgban.SealedMatch, error) {
			token, err := opts.Secret(SecretToken)
			if err != nil {
				return nil, err
			}
			return MatchSealedCatalog(ctx, b, token)
		})
}
