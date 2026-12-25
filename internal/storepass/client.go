// Package storepass reads the StorePass platform, which serves Game Nerdz's
// retail and buylist pages: one search endpoint answers both sides, told
// apart by a mode flag. Its card-name helpers (names.go) read no StorePass
// data, and games401 uses them too.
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

	"golang.org/x/time/rate"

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
	ID          string  `json:"id"`
	ProductID   int64   `json:"product_id"`
	DisplayName string  `json:"display_name"`
	Price       float64 `json:"price"`
	// The product's own storefront page, which only the retail mode names.
	URL            string          `json:"url"`
	SelectedFinish string          `json:"selectedFinish"`
	Vendor         string          `json:"vendor"`
	ProductType    string          `json:"productType"`
	Tags           []string        `json:"tags"`
	ImageURL       string          `json:"image_url"`
	ProductData    ProductData     `json:"product_data"`
	BuyVariants    []BuyVariant    `json:"store_pass_variant_info"`
	RetailVariants []RetailVariant `json:"variant_info"`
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
	// NativeBuylist is how the store's rules priced the offer.
	NativeBuylist struct {
		Schedule struct {
			Currency string `json:"currency"`
		} `json:"schedule"`
	} `json:"nativeBuylist"`
	// An offer the store keeps off its own buylist page.
	OfferHidden bool `json:"offer_hidden"`
}

// UnmarshalJSON reads the numbers a store's feed can quote, and a hidden flag
// it can give as 0 or 1.
func (v *BuyVariant) UnmarshalJSON(data []byte) error {
	type plain BuyVariant
	raw := struct {
		*plain
		ID               json.Number     `json:"id"`
		OfferPrice       json.Number     `json:"offer_price"`
		OfferPriceCredit json.Number     `json:"offer_price_credit"`
		OfferHidden      json.RawMessage `json:"offer_hidden"`
	}{plain: (*plain)(v)}
	err := json.Unmarshal(data, &raw)
	if err != nil {
		return err
	}
	v.ID, _ = raw.ID.Int64()
	v.OfferPrice, _ = raw.OfferPrice.Float64()
	v.OfferPriceCredit, _ = raw.OfferPriceCredit.Float64()
	switch string(raw.OfferHidden) {
	case "", "null", "false", "0":
	default:
		v.OfferHidden = true
	}
	return nil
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
}

// UnmarshalJSON reads the numbers a store's feed can quote.
func (v *RetailVariant) UnmarshalJSON(data []byte) error {
	type plain RetailVariant
	raw := struct {
		*plain
		ID    json.Number `json:"id"`
		Price json.Number `json:"price"`
	}{plain: (*plain)(v)}
	err := json.Unmarshal(data, &raw)
	if err != nil {
		return err
	}
	v.ID, _ = raw.ID.Int64()
	v.Price, _ = raw.Price.Float64()
	return nil
}

// Client reads one store's StorePass feed, one product line at a time.
type Client struct {
	client      *http.Client
	limiter     *rate.Limiter
	productLine string
	storeID     string
	words       string
	// The endpoints, held rather than built per call so a test can point
	// the client at a server it controls.
	searchURL string
	setsURL   string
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
	return &c
}

// Paced returns a client sending a request a second at most. StorePass allows
// 300 points a minute, a page costs five, and past them it answers 429.
func (c *Client) Paced() *Client {
	paced := *c
	paced.limiter = rate.NewLimiter(1, 1)
	return &paced
}

// Search returns a client for the products of the same line whose record
// carries every one of words, in any order. A line the store files several
// games under, or accessories beside products, is read a slice at a time.
func (c *Client) Search(words string) *Client {
	narrowed := *c
	narrowed.words = words
	return &narrowed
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
	if c.words != "" {
		q.Set("q", c.words)
	}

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
	if c.limiter != nil {
		err := c.limiter.Wait(ctx)
		if err != nil {
			return nil, err
		}
	}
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

// size is the page and product counts the feed reports for one slice of a mode.
func (c *Client) size(ctx context.Context, mode string, filters map[string]string) (pages, products int, err error) {
	params := map[string]string{
		"with_count": "true",
		"no_track":   "true",
	}
	maps.Copy(params, filters)
	response, err := c.query(ctx, c.buildURL(mode, params))
	if err != nil {
		return 0, 0, err
	}
	return response.Pages, response.Count, nil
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
