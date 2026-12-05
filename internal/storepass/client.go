// Package storepass reads the StorePass platform, which runs the buylist of
// several stores and renders their retail card pages too: one search
// endpoint serves both sides, told apart by a mode flag.
package storepass

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"sort"
	"strconv"

	"github.com/mtgban/go-mtgban/internal/jsonflex"
	"github.com/mtgban/go-mtgban/mtgban"
)

// The two modes the search endpoint answers in.
const (
	ModeRetail  = "retail_products"
	ModeBuylist = "buylist_products"
)

const staticUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:135.0) Gecko/20100101 Firefox/135.0"

// The two stable orderings one crawl pass runs under. Relevance reshuffles
// while the pages are being fetched, which loses whatever moves between two
// of them, so the crawl only ever asks for the alphabet.
const (
	SortForward  = "Alphabetical: A-Z"
	SortBackward = "Alphabetical: Z-A"
)

// Response is what the search endpoint answers with.
type Response struct {
	Count    int       `json:"count"`
	Pages    int       `json:"pages"`
	Products []Product `json:"products"`
}

// Product is one catalog entry.
type Product struct {
	ID             string          `json:"id"`
	ProductID      int64           `json:"product_id"`
	DisplayName    string          `json:"display_name"`
	Price          float64         `json:"price"`
	SelectedFinish string          `json:"selectedFinish"`
	ProductData    ProductData     `json:"product_data"`
	BuyVariants    []BuyVariant    `json:"store_pass_variant_info"`
	RetailVariants []RetailVariant `json:"variant_info"`
	// The storefront's own record, where the store runs on Shopify: its
	// tags, its product page and the product type it files the row under.
	Tags        []string `json:"tags"`
	Handle      string   `json:"handle"`
	ProductType string   `json:"productType"`
}

// ProductData is the body of a product, apart from the envelope it arrives
// in.
type ProductData struct {
	Set jsonflex.String `json:"set"`
	// The two names a product body carries are not the same name. The
	// camel-cased one is the shelf the store files the product on - "Promo
	// Pack: Theros Beyond Death", "Prerelease Cards" - while the snake-cased
	// one is the set the catalog knows it by. They part on a quarter of Game
	// Nerdz's feed, and only the second one names a set.
	SetName    string `json:"setName"`
	CatalogSet string `json:"set_name"`
	Rarity     string `json:"rarity"`
	// The retail feed carries the catalog's own record of the card: its
	// TCGplayer product id and the name TCGplayer sells it under, beside
	// the collector number as printed. The buylist feed carries none of
	// them, only the number with its letters and padding stripped.
	TCGProductID int64           `json:"tcgplayer_productId"`
	CatalogName  string          `json:"name"`
	Number       jsonflex.String `json:"collector_number"`
	NumberDigits jsonflex.String `json:"collector_number_normalized"`
	Lang         string          `json:"lang"`
}

// BuyVariant is one buylist offer on a product.
type BuyVariant struct {
	ID               int64   `json:"id"`
	Title            string  `json:"title"`
	OfferPrice       float64 `json:"offer_price"`
	OfferPriceCredit float64 `json:"offer_price_credit"`
	SelectedFinish   string  `json:"selected_finish"`
	// An offer the store keeps off its own buylist page.
	OfferHidden bool `json:"offer_hidden"`
}

// RetailVariant is the storefront variant behind a product, which is where
// the live stock lives: the buylist-mode feed prices retail too but reports
// no inventory, so only the retail mode can say what is actually on sale.
type RetailVariant struct {
	ID                 int64   `json:"id"`
	SKU                string  `json:"sku"`
	Price              float64 `json:"price"`
	InventoryLevel     int     `json:"inventory_level"`
	PurchasingDisabled bool    `json:"purchasing_disabled"`
	// A Shopify variant names its condition and counts its stock here.
	Title             string `json:"title"`
	InventoryQuantity int    `json:"inventory_quantity"`
}

// Client reads one store's StorePass feed, one product line at a time.
type Client struct {
	client      *http.Client
	productLine string
	storeID     string
	// The endpoints, held rather than built per call so a test can point
	// the client at a server it controls.
	searchURL    string
	setsURL      string
	storeInfoURL string
}

// NewClient returns a client for one product line of the store StorePass
// knows as storeID, served from host ("https://buylist.gamenerdz.com").
func NewClient(host, storeID, productLine string) *Client {
	c := Client{}
	c.client = mtgban.NewHTTPClient()
	c.productLine = productLine
	c.storeID = storeID
	c.searchURL = host + "/saas/search"
	c.setsURL = host + "/saas/filters/sets"
	c.storeInfoURL = host + "/retailer/store-info"
	return &c
}

func (c *Client) buildURL(mode string, params map[string]string) string {
	u, _ := url.Parse(c.searchURL)
	q := u.Query()

	q.Set("store_id", c.storeID)
	q.Set("product_line", c.productLine)
	q.Set("mongo", "true")
	q.Set(mode, "true")
	q.Set("ignore_is_hot_order", "true")
	q.Set("sort", SortForward)

	// Retail pages arrive with the whole storefront record per product,
	// near a megabyte a page over a feed that is mostly out of stock, and
	// the server takes seconds to render each. Only what is on sale is
	// worth those seconds; the buylist reads everything, because an offer
	// stands whether or not the store also retails the card.
	if mode == ModeRetail {
		q.Set("in_stock", "true")
	}

	for k, v := range params {
		q.Set(k, v)
	}

	u.RawQuery = q.Encode()
	return u.String()
}

func (c *Client) get(ctx context.Context, reqURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", staticUA)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (c *Client) query(ctx context.Context, reqURL string) (*Response, error) {
	data, err := c.get(ctx, reqURL)
	if err != nil {
		return nil, err
	}

	var response Response
	err = json.Unmarshal(data, &response)
	if err != nil {
		return nil, err
	}

	return &response, nil
}

// pages is the page count the feed reports for one slice of a mode.
func (c *Client) pages(ctx context.Context, mode string, filters map[string]string) (int, error) {
	params := map[string]string{
		"with_count": "true",
		"no_track":   "true",
	}
	maps.Copy(params, filters)
	response, err := c.query(ctx, c.buildURL(mode, params))
	if err != nil {
		return 0, err
	}
	return response.Pages, nil
}

func (c *Client) page(ctx context.Context, mode string, page int, sort string, filters map[string]string) ([]Product, error) {
	params := map[string]string{
		"page": strconv.Itoa(page),
		"sort": sort,
	}
	maps.Copy(params, filters)
	response, err := c.query(ctx, c.buildURL(mode, params))
	if err != nil {
		return nil, err
	}
	return response.Products, nil
}

// sets lists the sets the store files a product line under, from the same
// filter endpoint its own set dropdown reads.
func (c *Client) sets(ctx context.Context) ([]string, error) {
	u, _ := url.Parse(c.setsURL)
	q := u.Query()
	q.Set("store_id", c.storeID)
	q.Set("product_line", c.productLine)
	u.RawQuery = q.Encode()

	data, err := c.get(ctx, u.String())
	if err != nil {
		return nil, err
	}

	var response struct {
		Sets []struct {
			Name string `json:"name"`
		} `json:"sets"`
	}
	err = json.Unmarshal(data, &response)
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(response.Sets))
	for _, set := range response.Sets {
		names = append(names, set.Name)
	}
	sort.Strings(names)
	return names, nil
}

// Conditions lists the conditions the store's buylist page takes for the
// client's product line, as its own configuration names them ("NM", "SP").
// The feed can carry offers in others, which the page never shows.
func (c *Client) Conditions(ctx context.Context) ([]string, error) {
	u, _ := url.Parse(c.storeInfoURL)
	q := u.Query()
	q.Set("store_id", c.storeID)
	u.RawQuery = q.Encode()

	data, err := c.get(ctx, u.String())
	if err != nil {
		return nil, err
	}

	var response struct {
		Store struct {
			BuylistSettings struct {
				ProductLines []struct {
					Name               string `json:"name"`
					PossibleConditions []struct {
						Label string `json:"label"`
					} `json:"possible_conditions"`
				} `json:"product_lines"`
			} `json:"buylist_settings"`
		} `json:"store"`
	}
	err = json.Unmarshal(data, &response)
	if err != nil {
		return nil, err
	}

	for _, line := range response.Store.BuylistSettings.ProductLines {
		if line.Name != c.productLine {
			continue
		}
		labels := make([]string, 0, len(line.PossibleConditions))
		for _, cond := range line.PossibleConditions {
			labels = append(labels, cond.Label)
		}
		return labels, nil
	}
	return nil, fmt.Errorf("store configuration names no %q product line", c.productLine)
}
