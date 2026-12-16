// Package sealedstores activates every store with a registered sealed catalog
// through their init functions, for mtgban.SealedCatalogs and
// mtgban.MatchSealedCatalog. Blank-import it to reach them all:
//
//	import _ "github.com/mtgban/go-mtgban/sealedstores"
package sealedstores

import (
	// Each blank import runs a store's init, which registers its scrapers
	// and its sealed catalog.
	_ "github.com/mtgban/go-mtgban/cardmarket"
	_ "github.com/mtgban/go-mtgban/cardtrader"
	_ "github.com/mtgban/go-mtgban/coolstuffinc"
	_ "github.com/mtgban/go-mtgban/gamenerdz"
	_ "github.com/mtgban/go-mtgban/miniaturemarket"
	_ "github.com/mtgban/go-mtgban/starcitygames"
)
