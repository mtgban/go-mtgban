package enndal

import (
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func init() {
	mtgban.Register("enndal", []matcher.Game{matcher.GameMagic},
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			scraper := NewScraper(b)
			scraper.logCallback = opts.LogCallback
			proxy, err := opts.ProxyPool()
			if err != nil {
				return nil, err
			}
			scraper.buylistProxy = proxy
			return scraper, nil
		})
}
