package gamenerdz

import (
	"github.com/mtgban/go-mtgban/internal/storepass"
)

const (
	// The buylist subdomain fronts the StorePass platform, which also renders
	// the retail storefront's card pages.
	host    = "https://buylist.gamenerdz.com"
	storeID = "OvpVz0pNlL"

	modeRetail  = storepass.ModeRetail
	modeBuylist = storepass.ModeBuylist
)

// GNResponse is what the storefront's search endpoint answers with.
type GNResponse = storepass.Response

// GNProduct is one catalog entry.
type GNProduct = storepass.Product

// GNProductData is the body of a product.
type GNProductData = storepass.ProductData

// GNBuyVariant is one buylist offer on a product. The credit price arrives
// beside the cash one, already carrying the store's 25% bump.
type GNBuyVariant = storepass.BuyVariant

// GNRetailVariant is the BigCommerce variant behind a product.
type GNRetailVariant = storepass.RetailVariant

// GNClient reads the Game Nerdz storefront, one product line at a time.
type GNClient = storepass.Client

// NewGNClient returns a client for one product line, in the storefront's own
// spelling - what gnGames translates an matcher.Game into, and what
// NewScraper hands down.
func NewGNClient(productLine string) *GNClient {
	return storepass.NewClient(host, storeID, productLine)
}
