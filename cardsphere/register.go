package cardsphere

import (
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// SecretAuth names the environment variable holding the value of the site's
// cardsphere-remember-5 cookie.
const SecretAuth = "CARDSPHERE_AUTH"

func init() {
	mtgban.Register("cardsphere", []matcher.Game{matcher.GameMagic},
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			remember, err := opts.Secret(SecretAuth)
			if err != nil {
				return nil, err
			}
			scraper := NewScraper(b, remember)
			scraper.logCallback = opts.LogCallback
			return scraper, nil
		})
}
