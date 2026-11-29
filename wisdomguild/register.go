package wisdomguild

import (
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// SecretBanKey is the env var holding the BAN price API's signature, the
// one sealedev reads too.
const SecretBanKey = "BAN_API_KEY"

func init() {
	mtgban.Register("wisdomguild", []matcher.Game{matcher.GameMagic},
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			sig, err := opts.Secret(SecretBanKey)
			if err != nil {
				return nil, err
			}
			scraper := NewScraper(b, sig)
			scraper.logCallback = opts.LogCallback
			return scraper, nil
		})
}
