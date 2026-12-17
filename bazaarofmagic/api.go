// Package bazaarofmagic prices Bazaar of Magic, a Dutch store selling in euro,
// from its public product listings.
package bazaarofmagic

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/mtgban"

	"github.com/PuerkitoBio/goquery"
	"github.com/hashicorp/go-retryablehttp"
)

const (
	baseURL = "https://www.bazaarofmagic.eu/en-WW"

	// pageSize is the most rows the site puts on a page, and maxPages the
	// last page it serves: past it, it answers 404 whatever the total.
	pageSize = 144
	maxPages = 20

	// The site rate limits a bare client within a few dozen requests, so
	// every request wears a browser's User-Agent.
	staticUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:135.0) Gecko/20100101 Firefox/135.0"
)

// Listing is one row of a listing.
type Listing struct {
	ID    string
	Title string
	URL   string
	// Price is in euro; zero where the row gives none.
	Price float64
}

// newClient waits out the site's 429s, which it sends without a
// Retry-After, rather than giving up within seconds.
func newClient() *http.Client {
	return mtgban.NewHTTPClient(
		mtgban.WithHTTPBackoff(retryablehttp.RateLimitLinearJitterBackoff),
		mtgban.WithHTTPRetryWait(5*time.Second, 30*time.Second),
		mtgban.WithHTTPRetries(10),
	)
}

var totalRe = regexp.MustCompile(`[0-9.]+ - [0-9.]+ of ([0-9.]+)`)

func get(ctx context.Context, client *http.Client, link string) (*goquery.Document, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", staticUA)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", link, resp.Status)
	}
	return goquery.NewDocumentFromReader(resp.Body)
}

// GetStock returns every product in stock under the category. A listing that
// is empty, longer than the site serves, or short of the total it reports is
// an error, since it would replace a full record with part of one.
func GetStock(ctx context.Context, client *http.Client, category string) ([]Listing, error) {
	link := baseURL + "/c/stock/" + category
	q := url.Values{}
	q.Set("display", "stock")
	q.Set("view", "table")
	q.Set("items", strconv.Itoa(pageSize))

	var out []Listing
	var total int
	for page := 1; page <= maxPages; page++ {
		q.Set("page", strconv.Itoa(page))
		doc, err := get(ctx, client, link+"?"+q.Encode())
		if err != nil {
			return nil, err
		}
		// Read anew on every page: a product can sell out between two.
		total = parseTotal(doc)
		rows := parseRows(doc)
		out = append(out, rows...)
		if len(rows) == 0 || len(out) >= total {
			break
		}
	}
	if len(out) == 0 || total == 0 || len(out) < total {
		return nil, fmt.Errorf("%s: read %d of %d products", link, len(out), total)
	}
	return out, nil
}

func parseTotal(doc *goquery.Document) int {
	m := totalRe.FindStringSubmatch(doc.Find(`div.pagination`).First().Text())
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.ReplaceAll(m[1], ".", ""))
	return n
}

// parseRows reads the rows of the table view.
func parseRows(doc *goquery.Document) []Listing {
	var out []Listing
	doc.Find(`table tbody tr`).Each(func(_ int, tr *goquery.Selection) {
		a := tr.Find(`a.image-hover`).First()
		href, ok := a.Attr("href")
		if !ok {
			return
		}
		out = append(out, Listing{
			ID:    path.Base(href),
			Title: strings.TrimSpace(a.Text()),
			URL:   href,
			Price: parsePrice(tr.Find(`td.text-right`).First()),
		})
	})
	return out
}

// parsePrice reads a price cell. A discounted product carries its sale
// price beside the struck-through one, in either order.
func parsePrice(cell *goquery.Selection) float64 {
	spans := cell.Find("span")
	sale := spans.Filter(".sale")
	if sale.Length() == 0 {
		sale = spans.Not(".nonsale")
	}
	text := strings.TrimSpace(strings.ReplaceAll(sale.First().Text(), "€", ""))
	text = strings.ReplaceAll(text, ".", "")
	text = strings.Replace(text, ",", ".", 1)
	price, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0
	}
	return price
}
