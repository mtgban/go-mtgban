package manaleak

import (
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func init() {
	mtgban.Register("manaleak", []matcher.Game{matcher.GameMagic},
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			proxy, err := opts.ProxyPool()
			if err != nil {
				return nil, err
			}
			scraper := newScraper(b, proxy)
			scraper.logCallback = opts.LogCallback
			if proxy != nil {
				scraper.printf("Requests go out through %s", proxy.Hostname())
			}
			if opts.MaxConcurrency != 0 {
				scraper.maxConcurrency = opts.MaxConcurrency
			}
			return scraper, nil
		})
}
