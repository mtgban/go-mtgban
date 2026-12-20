package mtgseattle

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/hashicorp/go-retryablehttp"

	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	baseURL = "https://www.mtgseattle.com"
	apiURL  = baseURL + "/api/v1/storefront"

	// The most products the site puts on a page.
	pageSize = 100

	// The site refuses an address for a minute after too many requests in one:
	// 68 in a minute went through, two at a time did not.
	pace = time.Second
)

// Product is one card in one finish, on sale or wanted.
type Product struct {
	ProductID int    `json:"product_id"`
	CardName  string `json:"card_name"`
	CardSlug  string `json:"card_slug"`
	SetName   string `json:"set_name"`
	SetSlug   string `json:"set_slug"`
	SetCode   string `json:"set_code"`
	Number    string `json:"collector_number"`
	// Finish is "nonfoil", "foil" or "etched".
	Finish string `json:"finish"`
	// TCGProductID is 0 on the cards TCGplayer does not sell and on the
	// copies the store lists one by one.
	TCGProductID int64 `json:"tcg_product_id"`
	// Image's path names the Scryfall id of the printing it shows.
	Image      string      `json:"image_uri_small"`
	Conditions []Condition `json:"conditions"`

	// CustomGraded is set on a slab, a listing of its own.
	CustomGraded *Graded `json:"custom_graded"`

	// The copies the store wants, and those already on their way to it.
	BuylistDesired int `json:"buylist_desired_qty"`
	BuylistActive  int `json:"active_buylist_qty"`
}

// Graded is the slab a copy is sealed in.
type Graded struct {
	Grader string `json:"grading_code"`
	Grade  string `json:"grade"`
}

// Condition is a product's price in one grade: what the store asks on the
// retail side, what it pays on the buylist.
type Condition struct {
	Code              string `json:"condition_code"`
	Available         int    `json:"qty_available"`
	PriceCents        int    `json:"price_cents"`
	BuylistPriceCents int    `json:"buylist_price_cents"`
}

// ProductPage is one page of a product listing.
type ProductPage struct {
	Items []Product `json:"items"`
	Total int       `json:"total"`
	Page  int       `json:"page"`
	Pages int       `json:"pages"`
}

// Set is one of the sets the catalog is filed under.
type Set struct {
	ID   int    `json:"product_set_id"`
	Name string `json:"set_name"`
}

// Client reads the store's catalog, one request every pace.
type Client struct {
	client *http.Client
	tick   *time.Ticker
}

// NewClient returns a client for the store's catalog, going out through proxy
// unless it is nil.
func NewClient(proxy *url.URL) *Client {
	opts := []mtgban.HTTPOption{mtgban.WithHTTPProxy(proxy)}
	if proxy != nil {
		opts = append(opts, mtgban.WithHTTPCheckRetry(retryForbidden))
	}
	return &Client{
		client: mtgban.NewHTTPClient(opts...),
		tick:   time.NewTicker(pace),
	}
}

// retryForbidden adds a 403 to what the default policy retries: the site
// refuses some addresses outright, and the next attempt has another.
func retryForbidden(ctx context.Context, resp *http.Response, err error) (bool, error) {
	if err == nil && resp.StatusCode == http.StatusForbidden {
		return true, nil
	}
	return retryablehttp.DefaultRetryPolicy(ctx, resp, err)
}

// Sets returns every set in the catalog.
func (c *Client) Sets(ctx context.Context) ([]Set, error) {
	var sets []Set
	err := c.get(ctx, "/sets", nil, &sets)
	return sets, err
}

// Retail returns a page, counted from 1, of the singles in stock.
func (c *Client) Retail(ctx context.Context, page int) (*ProductPage, error) {
	return c.products(ctx, "/products", url.Values{}, page)
}

// Buylist returns a page, counted from 1, of the singles of a set the store
// has a price for, which leaves out those it takes only as bulk. Asked for
// every set at once, the site times out past the first pages.
func (c *Client) Buylist(ctx context.Context, setID, page int) (*ProductPage, error) {
	query := url.Values{}
	query.Set("product_set_id", strconv.Itoa(setID))
	query.Set("min_price", "1")
	return c.products(ctx, "/buylist/products", query, page)
}

func (c *Client) products(ctx context.Context, path string, query url.Values, page int) (*ProductPage, error) {
	// On the buylist this reads as "currently buying".
	query.Set("in_stock_only", "true")
	query.Set("sort_by", "name_asc")
	query.Set("page", strconv.Itoa(page))
	query.Set("page_size", strconv.Itoa(pageSize))

	var products ProductPage
	err := c.get(ctx, path, query, &products)
	if err != nil {
		return nil, err
	}
	return &products, nil
}

func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.tick.C:
	}

	link := apiURL + path
	if len(query) > 0 {
		link += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, http.NoBody)
	if err != nil {
		return err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: unexpected status %s", link, resp.Status)
	}
	err = json.NewDecoder(resp.Body).Decode(out)
	if err != nil {
		return fmt.Errorf("%s: %w", link, err)
	}
	return nil
}
