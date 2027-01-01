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
	"regexp"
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

	// buylistPageSize is pageSize for a buylist, whose search is slow whatever
	// it returns: 40 seconds at Cape Fear Games, which answers 2,500 products
	// with an error.
	buylistPageSize = 1000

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
	// pickupOnly marks what the shop hands over in store and never ships.
	pickupOnly bool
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

// half is the side of a shop a walk reads.
type half int

const (
	retail half = iota
	buylist
)

// pageURL is a page of what the categories and those below them have in stock,
// or of what the shop buys of them.
func (c *client) pageURL(side half, categories []int, page int) string {
	ids := make([]string, len(categories))
	for i, category := range categories {
		ids[i] = strconv.Itoa(category)
	}
	query := url.Values{
		"search[category_ids_with_descendants][]": ids,
		"search[sort]":      {"name"},
		"search[direction]": {"ascend"},
		"layout":            {"false"},
		"per_page":          {strconv.Itoa(pageSize)},
		"page":              {strconv.Itoa(page)},
	}
	if side == buylist {
		query.Set("per_page", strconv.Itoa(buylistPageSize))
		return c.url + "/buylist/advanced_search?" + query.Encode()
	}
	query.Set("search[in_stock]", "1")
	return c.url + "/advanced_search?" + query.Encode()
}

func (c *client) page(ctx context.Context, side half, categories []int, page int) ([]product, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.pageURL(side, categories, page), http.NoBody)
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
	return parsePage(resp.Body, side)
}

// products hands fn everything one half has of the categories. The walk ends at the
// first page adding nothing, so a shop serving fewer products a page than asked
// for is still read whole. What sells or arrives meanwhile shifts the pages
// after it; a product served twice is handed over once. What a shop sells only in
// store is passed over.
func (c *client) products(ctx context.Context, side half, categories []int, fn func(product)) error {
	seen := map[string]bool{}
	for page := 1; ; page++ {
		products, err := c.page(ctx, side, categories, page)
		if err != nil {
			return fmt.Errorf("page %d: %w", page, err)
		}
		added := false
		for _, p := range products {
			if !seen[p.id] {
				seen[p.id] = true
				added = true
				if side == retail && p.pickupOnly {
					continue
				}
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

// parsePage reads a search page, whose products carry every variant in stock,
// or bought, in their detailed layout.
func parsePage(r io.Reader, side half) ([]product, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, err
	}
	// An error served as a page would otherwise read as the end of the list
	if doc.Find("ul.products, ul.product-results, p.no-product").Length() == 0 {
		return nil, errNoSearchPage
	}
	link, read := `a[itemprop="url"][href^="/catalog/"]`, parseVariants
	if side == buylist {
		link, read = `a[itemprop="url"][href^="/buylist/"]`, parseBuying
	}
	var products []product
	doc.Find("ul.products li.product").Each(func(_ int, s *goquery.Selection) {
		var p product
		p.path, _ = s.Find(link).First().Attr("href")
		p.id = p.path[strings.LastIndex(p.path, "/")+1:]
		p.name = strings.TrimSpace(s.Find("h4.name").First().Text())
		p.category = strings.TrimSpace(s.Find("span.category").First().Text())
		p.variants = read(s.Find("div.variants div.variant-row"))
		if side == buylist && len(p.variants) == 0 {
			// A shop without that layout has the best of them in another
			p.variants = read(s.Find("div.list-variants.list div.variant-row"))
		}
		p.pickupOnly = isPickupOnly(s)
		products = append(products, p)
	})
	doc.Find("ul.product-results li.product").Each(func(_ int, s *goquery.Selection) {
		products = append(products, parseResult(s, link, read))
	})
	return products, nil
}

// parseResult reads a product of the platform's other theme, which has the
// category either in the name's element or in one of its own.
func parseResult(s *goquery.Selection, link string, read func(*goquery.Selection) []variant) product {
	var p product
	p.path, _ = s.Find(link).First().Attr("href")
	p.id = p.path[strings.LastIndex(p.path, "/")+1:]
	name := s.Find(`h4.title span[itemprop="name"]`).First()
	if name.Length() == 0 {
		name = s.Find("h4.title a").First()
	}
	p.category = strings.TrimSpace(s.Find(`h4.title span[itemprop="name"] span, span.cat-name`).First().Text())
	p.name = strings.TrimSpace(name.Contents().First().Text())
	p.variants = read(s.Find("div.variants-container.list div.variant-row"))
	p.pickupOnly = isPickupOnly(s)
	return p
}

// isPickupOnly reads the badge both themes put on a product, over all of its
// variants.
func isPickupOnly(s *goquery.Selection) bool {
	return s.Find("span.store-pickup").Length() > 0
}

// boughtRe is how many copies a shop takes: "Limit 17", "Buylist Limit 5" and
// "Buy qty 20".
var boughtRe = regexp.MustCompile(`(?i)\b(?:limit|buy qty):?\s+(\d[\d,]*)`)

// parseBuying reads the rows of the variants a shop buys. The cash price is the
// first of a row, before the store credit. A row with no form, or a limit of 0,
// is not bought; one that says no limit has a quantity of 0.
func parseBuying(rows *goquery.Selection) []variant {
	var variants []variant
	rows.Each(func(_ int, row *goquery.Selection) {
		form := row.Find("form.add-to-cart-form")
		if form.Length() == 0 {
			return
		}
		var v variant
		v.id, _ = form.Attr("data-vid")
		info := row.Find("span.variant-short-info").First()
		v.description = strings.TrimSuffix(strings.TrimSpace(info.Contents().First().Text()), ",")
		m := boughtRe.FindStringSubmatch(row.Text())
		if m != nil {
			v.quantity, _ = strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
			if v.quantity == 0 {
				return
			}
		}
		cash, _, _ := strings.Cut(strings.TrimSpace(form.Find("span.price").First().Text()), "/")
		v.price = parsePrice(cash)
		variants = append(variants, v)
	})
	return variants
}

// parseVariants reads the rows of a product's variants. Some shops describe
// one in its form; the rest have the quantity in the condition's element:
// "Lightly Played, English, <em>20 available</em>".
func parseVariants(rows *goquery.Selection) []variant {
	var variants []variant
	rows.Each(func(_ int, row *goquery.Selection) {
		var v variant
		form := row.Find("form.add-to-cart-form")
		v.id, _ = form.Attr("data-vid")
		description, found := form.Attr("data-variant")
		if found {
			v.description = description
			price, _ := form.Attr("data-price")
			v.price = parsePrice(price)
			v.quantity = parseStock(row.Find("span.variant-qty").Text())
			variants = append(variants, v)
			return
		}
		info := row.Find("span.variant-short-info").First()
		v.quantity = parseStock(info.Find("em").Text())
		v.description = strings.TrimSuffix(strings.TrimSpace(info.Contents().First().Text()), ",")
		// A discounted card has its old price beside what it costs. Any other
		// pair is not told apart, and the variant left without a price.
		price := row.Find("div.product-price-qty span.price").Not(".msrp")
		if price.Length() == 1 {
			v.price = parsePrice(price.Text())
		}
		variants = append(variants, v)
	})
	return variants
}

// parsePrice reads "$1.50" and "CAD$ 1.50", or nothing for any other text. The
// currency is the shop's.
func parsePrice(text string) float64 {
	_, amount, _ := strings.Cut(text, "$")
	price, err := matcher.ParsePrice(amount)
	if err != nil {
		return 0
	}
	return price
}

// parseStock reads the number that opens "12 In Stock".
func parseStock(text string) int {
	number, _, _ := strings.Cut(strings.TrimSpace(text), " ")
	stock, err := strconv.Atoi(number)
	if err != nil {
		return 0
	}
	return stock
}
