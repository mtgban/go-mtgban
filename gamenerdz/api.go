package gamenerdz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"golang.org/x/time/rate"

	"github.com/mtgban/go-mtgban/internal/storepass"
	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	// The buylist subdomain fronts the StorePass platform, which also renders
	// the retail storefront's card pages.
	host    = "https://buylist.gamenerdz.com"
	storeID = "OvpVz0pNlL"

	// shopHost is the store itself, a BigCommerce one.
	shopHost = "https://www.gamenerdz.com"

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

// errNoPage is a product the store has no page of.
var errNoPage = errors.New("no such product")

// The two parts of a product's page the scraper reads: its address, and what
// the page's own script knows of its price and stock.
var (
	pageURLRE  = regexp.MustCompile(`<link rel='canonical' href='([^']+)'`)
	pageDataRE = regexp.MustCompile(`var BCData = (\{.*\});`)
)

// shopProduct is what a product's page says of it.
type shopProduct struct {
	URL   string
	SKU   string `json:"sku"`
	Price struct {
		WithoutTax struct {
			Value float64 `json:"value"`
		} `json:"without_tax"`
	} `json:"price"`
	InStock     bool `json:"instock"`
	Available   int  `json:"available_to_sell"`
	Purchasable bool `json:"purchasable"`
}

// shopClient reads the pages of the store, ten seconds apart: the delay its
// robots.txt asks of the crawlers it names.
type shopClient struct {
	client  *http.Client
	limiter *rate.Limiter
	host    string
}

func newShopClient() *shopClient {
	return &shopClient{
		client:  mtgban.NewHTTPClient(),
		limiter: rate.NewLimiter(rate.Every(10*time.Second), 1),
		host:    shopHost,
	}
}

// product reads a product's page by its id.
func (c *shopClient) product(ctx context.Context, id string) (*shopProduct, error) {
	err := c.limiter.Wait(ctx)
	if err != nil {
		return nil, err
	}
	pageURL := c.host + "/products.php?productId=" + url.QueryEscape(id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, http.NoBody)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, errNoPage
	default:
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	address, data := pageURLRE.FindSubmatch(body), pageDataRE.FindSubmatch(body)
	if address == nil || data == nil {
		return nil, errors.New("not a product page")
	}
	var page struct {
		Product *shopProduct `json:"product_attributes"`
	}
	err = json.Unmarshal(data[1], &page)
	if err != nil {
		return nil, err
	}
	if page.Product == nil {
		return nil, errors.New("page without a price")
	}
	page.Product.URL = string(address[1])
	return page.Product, nil
}
