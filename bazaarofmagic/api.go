// Package bazaarofmagic prices Bazaar of Magic, a Dutch store selling in euro,
// from its public product listings.
package bazaarofmagic

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"

	"github.com/PuerkitoBio/goquery"
	"github.com/hashicorp/go-retryablehttp"
)

const (
	baseURL = "https://www.bazaarofmagic.eu/en-WW"

	// singlesURL lists the singles of the set named by sets[], and the
	// buylist takes the same filter under the Magic category.
	singlesURL = baseURL + "/query"
	buylistURL = baseURL + "/buylist/singles"
	searchURL  = baseURL + "/search"

	// pageSize is the most rows the site puts on a page, and maxPages the
	// last page it serves: past it, it answers 404 whatever the total.
	pageSize   = 144
	maxPages   = 20
	maxResults = maxPages * pageSize

	// The site rate limits a bare client within a few dozen requests, so
	// every request wears a browser's User-Agent.
	staticUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:135.0) Gecko/20100101 Firefox/135.0"
)

// rarities split a set into slices that add back up to its total, which
// keeps each slice under maxResults.
var rarities = []string{"basic", "common", "uncommon", "rare", "mythic", "token", "special"}

// singlesCategories holds the store's category for each game it sells singles
// of. It buys Magic alone.
var singlesCategories = map[matcher.Game]string{
	matcher.GameMagic:   "1000382",
	matcher.GameLorcana: "1000647",
}

// storeSet is one of the store's sets, by its own code and name. Magic's codes
// are letters; another game's set has only its category's number.
type storeSet struct {
	Code string
	Name string
}

// storeRow is one row of a listing.
type storeRow struct {
	ID    string
	Title string
	URL   string
	// Finish is the store's finish code: 0 nonfoil, 1 foil, others a
	// special foil the title names. A sealed product has none.
	Finish string
	// Price is in euro; zero where the row says Bulk or nothing.
	Price float64
}

// newClient waits out the site's 429s, which it sends without a
// Retry-After, rather than giving up within seconds, logging each retry
// through logf. With a proxy it goes out through it and retries a 403 too:
// the site refuses some addresses outright, and the next attempt leaves from
// another.
func newClient(proxy *url.URL, logf mtgban.LogCallbackFunc) *http.Client {
	opts := []mtgban.HTTPOption{
		mtgban.WithHTTPBackoff(retryablehttp.RateLimitLinearJitterBackoff),
		mtgban.WithHTTPRetryWait(5*time.Second, 30*time.Second),
		mtgban.WithHTTPRetries(10),
		mtgban.WithHTTPLogCallback(logf),
	}
	if proxy != nil {
		opts = append(opts, mtgban.WithHTTPProxy(proxy), mtgban.WithHTTPCheckRetry(retryForbidden))
	}
	return mtgban.NewHTTPClient(opts...)
}

// retryForbidden adds a 403 to what the default policy retries.
func retryForbidden(ctx context.Context, resp *http.Response, err error) (bool, error) {
	if err == nil && resp.StatusCode == http.StatusForbidden {
		return true, nil
	}
	return retryablehttp.DefaultRetryPolicy(ctx, resp, err)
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

// categoryURL links a category by its number, the name before it being free.
func categoryURL(category string) string {
	return baseURL + "/c/stock/" + category
}

func stockQuery() url.Values {
	v := url.Values{}
	v.Set("display", "stock")
	return v
}

// getStock returns every product in stock under the category. A listing that
// is empty, longer than the site serves, or short of the total it reports is
// an error, since it would replace a full record with part of one.
func getStock(ctx context.Context, client *http.Client, category string) ([]storeRow, error) {
	link := categoryURL(category)
	q := stockQuery()
	q.Set("view", "table")
	q.Set("items", strconv.Itoa(pageSize))

	var out []storeRow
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

// getSets returns every Magic set the advanced search offers.
func getSets(ctx context.Context, client *http.Client) ([]storeSet, error) {
	doc, err := get(ctx, client, searchURL)
	if err != nil {
		return nil, err
	}
	var sets []storeSet
	seen := map[string]bool{}
	doc.Find(`select[name="sets[]"] option`).Each(func(_ int, s *goquery.Selection) {
		code, _ := s.Attr("value")
		// A subset shares its parent's code, whose listing holds both.
		if code == "" || seen[code] {
			return
		}
		seen[code] = true
		sets = append(sets, storeSet{Code: code, Name: strings.TrimSpace(s.Text())})
	})
	if len(sets) == 0 {
		return nil, errors.New("no sets found in the search form")
	}
	return sets, nil
}

// singlesQuery lists the in-stock singles of one set.
func singlesQuery(code string) url.Values {
	v := url.Values{}
	v.Set("tab", "singles")
	v.Set("display", "stock")
	v.Set("sets[]", code)
	return v
}

// buylistQuery lists what the store buys of one set.
func buylistQuery(code string) url.Values {
	v := url.Values{}
	v.Set("expansion", singlesCategories[matcher.GameMagic])
	v.Set("sets[]", code)
	return v
}

// getListings returns every row of the listing at link with query v,
// slicing it by rarity, and then walking it by name from both ends, where
// one listing would run past maxResults. A listing that comes back short of
// its total is returned as far as it reaches, with an error saying so.
func getListings(ctx context.Context, client *http.Client, link string, v url.Values) ([]storeRow, error) {
	rows, total, err := walk(ctx, client, link, v, "")
	if err != nil {
		return nil, err
	}
	if total <= maxResults {
		if len(rows) < total {
			return rows, fmt.Errorf("%s?%s: read %d of %d rows", link, v.Encode(), len(rows), total)
		}
		return rows, nil
	}

	seen := map[string]bool{}
	var out []storeRow
	var short []string
	for _, rarity := range rarities {
		q := clone(v)
		q.Set(rarity, "1")
		rows, n, err := walkByName(ctx, client, link, q)
		if err != nil {
			return nil, err
		}
		var found int
		for _, row := range rows {
			if seen[row.ID] {
				continue
			}
			seen[row.ID] = true
			out = append(out, row)
			found++
		}
		if found < n {
			short = append(short, rarity)
		}
	}
	if len(out) < total {
		return out, fmt.Errorf("%s?%s: read %d of %d rows (over the cap: %s)", link, v.Encode(), len(out), total, strings.Join(short, ", "))
	}
	return out, nil
}

// storeGroup is a set with its listings.
type storeGroup struct {
	storeSet
	Listings []storeRow
}

// getGroups returns the in-stock singles under category by the set the store
// files them in, and the total the category reports. No page lists the sets,
// but each card's own page links its set, whose listing holds the others of
// it: one card's page is read for each set.
func getGroups(ctx context.Context, client *http.Client, category string) ([]storeGroup, int, error) {
	rows, total, err := walkByName(ctx, client, categoryURL(category), stockQuery())
	if err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 {
		return nil, 0, fmt.Errorf("%s: no listings", categoryURL(category))
	}

	var groups []storeGroup
	byCode := map[string]int{}
	seen := map[string]bool{}
	for _, row := range rows {
		if seen[row.ID] {
			continue
		}
		seen[row.ID] = true
		set, err := getProductSet(ctx, client, row.URL)
		if err != nil {
			return nil, 0, err
		}
		i, found := byCode[set.Code]
		if found {
			// Its set's listing moved by a row while being read.
			groups[i].Listings = append(groups[i].Listings, row)
			continue
		}
		byCode[set.Code] = len(groups)
		group := storeGroup{storeSet: set, Listings: []storeRow{row}}
		listed, _, err := walkByName(ctx, client, categoryURL(set.Code), stockQuery())
		if err != nil {
			return nil, 0, err
		}
		for _, other := range listed {
			if seen[other.ID] {
				continue
			}
			seen[other.ID] = true
			group.Listings = append(group.Listings, other)
		}
		groups = append(groups, group)
	}
	return groups, total, nil
}

// getProductSet reads the set a product's own page files it in.
func getProductSet(ctx context.Context, client *http.Client, link string) (storeSet, error) {
	doc, err := get(ctx, client, link)
	if err != nil {
		return storeSet{}, err
	}
	a := doc.Find(`table.productinfo a[href*="/c/"]`).First()
	href, found := a.Attr("href")
	if !found {
		return storeSet{}, fmt.Errorf("%s: no product group", link)
	}
	return storeSet{Code: path.Base(href), Name: strings.TrimSpace(a.Text())}, nil
}

func clone(v url.Values) url.Values {
	out := url.Values{}
	for k, vals := range v {
		out[k] = append([]string(nil), vals...)
	}
	return out
}

// walkByName reads a listing by name, from both ends where it runs past
// maxResults, so a row can come back twice.
func walkByName(ctx context.Context, client *http.Client, link string, v url.Values) ([]storeRow, int, error) {
	rows, total, err := walk(ctx, client, link, v, "name")
	if err != nil || total <= maxResults {
		return rows, total, err
	}
	tail, _, err := walk(ctx, client, link, v, "name-desc")
	if err != nil {
		return nil, 0, err
	}
	return append(rows, tail...), total, nil
}

// walk reads every page of one listing up to maxResults, returning the rows
// and the total the listing reports. An unsorted listing over maxResults
// returns no rows after its first page.
func walk(ctx context.Context, client *http.Client, link string, v url.Values, order string) ([]storeRow, int, error) {
	q := clone(v)
	q.Set("view", "table")
	q.Set("items", strconv.Itoa(pageSize))
	switch order {
	case "name":
		q.Set("sort", "name")
	case "name-desc":
		q.Set("sort", "name")
		q.Set("arrange", "d")
	}

	var out []storeRow
	var total int
	for page := 1; page <= maxPages; page++ {
		q.Set("page", strconv.Itoa(page))
		doc, err := get(ctx, client, link+"?"+q.Encode())
		if err != nil {
			return nil, 0, err
		}
		if page == 1 {
			total = parseTotal(doc)
			// An unsorted listing over the cap is read again by rarity.
			if order == "" && total > maxResults {
				return nil, total, nil
			}
		}
		rows := parseRows(doc)
		out = append(out, rows...)
		if len(rows) < pageSize || page*pageSize >= total {
			break
		}
	}
	return out, total, nil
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
func parseRows(doc *goquery.Document) []storeRow {
	var out []storeRow
	doc.Find(`table tbody tr`).Each(func(_ int, tr *goquery.Selection) {
		a := tr.Find(`a.image-hover`).First()
		href, ok := a.Attr("href")
		if !ok {
			return
		}
		finish, _ := a.Attr("data-foil")
		out = append(out, storeRow{
			ID:     path.Base(href),
			Title:  strings.TrimSpace(a.Text()),
			URL:    href,
			Finish: finish,
			Price:  parsePrice(tr.Find(`td.text-right`).First()),
		})
	})
	return out
}

// parsePrice reads a price cell. A discounted product carries its sale
// price beside the struck-through one, in either order; a buylist row says
// "Bulk" where the store takes the card only by the box.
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
