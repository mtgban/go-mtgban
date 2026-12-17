package mtgseattle

import (
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func init() {
	mtgban.Register("mtgseattle", []matcher.Game{matcher.GameMagic},
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			scraper := NewScraper(b)
			scraper.logCallback = opts.LogCallback
			proxy, err := opts.ProxyPool()
			if err != nil {
				return nil, err
			}
			if proxy != nil {
				scraper.client = NewClient(proxy)
				scraper.printf("Requests go out through %s", proxy.Hostname())
			}
			return scraper, nil
		})
}
