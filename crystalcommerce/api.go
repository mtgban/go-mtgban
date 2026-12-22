// Package crystalcommerce scrapes the card shops selling on CrystalCommerce,
// one table row each.
package crystalcommerce

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	// pageSize is the products asked for at once. The shops show 25 unless
	// told otherwise, and take as long over 250 as over a few pages of 25.
	pageSize = 250

	// pagePause is how long a walk waits between two pages. Every shop is
	// served by the same machines, which refuse a client in a hurry.
	pagePause = 2 * time.Second
)

// product is one product of a search page.
type product struct {
	// id is the shop's own. The platform's catalog id is blank on what a
	// shop lists by itself.
	id       string
	name     string
	category string
	path     string
	variants []variant
}

// variant is one condition of a product.
type variant struct {
	id string
	// description is the condition and at some shops the language,
	// "NM-Mint, English".
	description string
	price       float64
	quantity    int
}

// client reads one shop.
type client struct {
	http  *http.Client
	url   string
	pause time.Duration
}

func newClient(baseURL string, logCallback mtgban.LogCallbackFunc) *client {
	return &client{
		// A page can take the better part of a minute
		http: mtgban.NewHTTPClient(
			mtgban.WithHTTPHeaderTimeout(3*time.Minute),
			mtgban.WithHTTPTimeout(4*time.Minute),
			// Busy, the shops answer 503 and 504 for as long as twenty
			// minutes: these wait out some 45 before giving up
			mtgban.WithHTTPRetries(13),
			mtgban.WithHTTPRetryWait(15*time.Second, 5*time.Minute),
			mtgban.WithHTTPLogCallback(logCallback),
		),
		url:   baseURL,
		pause: pagePause,
	}
}

// pageURL is a page of what a category and those below it have in stock.
func (c *client) pageURL(category, page int) string {
	return c.url + "/advanced_search?" + url.Values{
		"search[in_stock]":                        {"1"},
		"search[category_ids_with_descendants][]": {strconv.Itoa(category)},
		"search[sort]":                            {"name"},
		"search[direction]":                       {"ascend"},
		"layout":                                  {"false"},
		"per_page":                                {strconv.Itoa(pageSize)},
		"page":                                    {strconv.Itoa(page)},
	}.Encode()
}

func (c *client) page(ctx context.Context, category, page int) ([]product, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.pageURL(category, page), http.NoBody)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}
	return parsePage(resp.Body)
}

// products hands fn everything a category has in stock. The walk ends at the
// first page adding nothing, so a shop serving fewer than pageSize products a
// page is still read whole. What sells or arrives meanwhile shifts the pages
// after it; a product served twice is handed over once.
func (c *client) products(ctx context.Context, category int, fn func(product)) error {
	seen := map[string]bool{}
	for page := 1; ; page++ {
		products, err := c.page(ctx, category, page)
		if err != nil {
			return fmt.Errorf("page %d: %w", page, err)
		}
		added := false
		for _, p := range products {
			if !seen[p.id] {
				seen[p.id] = true
				added = true
				fn(p)
			}
		}
		if !added {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.pause):
		}
	}
}

var errNoSearchPage = errors.New("not a search page")

// parsePage reads a search page, whose products carry every variant in stock
// in their detailed layout.
func parsePage(r io.Reader) ([]product, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, err
	}
	// An error served as a page would otherwise read as the end of the list
	if doc.Find("ul.products, p.no-product").Length() == 0 {
		return nil, errNoSearchPage
	}
	var products []product
	doc.Find("ul.products li.product").Each(func(_ int, s *goquery.Selection) {
		var p product
		link := s.Find(`a[itemprop="url"]`).First()
		p.path, _ = link.Attr("href")
		p.id = p.path[strings.LastIndex(p.path, "/")+1:]
		p.name = strings.TrimSpace(s.Find("h4.name").First().Text())
		p.category = strings.TrimSpace(s.Find("span.category").First().Text())
		s.Find("div.variants div.variant-row").Each(func(_ int, row *goquery.Selection) {
			form := row.Find("form.add-to-cart-form")
			var v variant
			v.id, _ = form.Attr("data-vid")
			v.description, _ = form.Attr("data-variant")
			price, _ := form.Attr("data-price")
			v.price, _ = matcher.ParsePrice(price)
			stock, _, _ := strings.Cut(strings.TrimSpace(row.Find("span.variant-qty").Text()), " ")
			v.quantity, _ = strconv.Atoi(stock)
			p.variants = append(p.variants, v)
		})
		products = append(products, p)
	})
	return products, nil
}
