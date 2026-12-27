package manaleak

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
	"github.com/hashicorp/go-retryablehttp"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	// The retail singles all file under the Wizards of the Coast brand, read
	// through the storefront's own filter, which can hold a listing to a
	// price and to stock; the buylist mirrors the category tree, where 416
	// is the singles.
	inventoryURL = "https://www.manaleak.com/index.php?route=module/journal2_super_filter/products&module_id=54&oc_route=product/manufacturer/info&manufacturer_id=1"
	buylistURL   = "https://www.manaleak.com/index.php?route=buylist/category&path=416"

	// A product page, which the storefront serves without a redirect.
	productURL = "https://www.manaleak.com/index.php?route=product/product&product_id="

	// The lowest listing price, in pounds, a retail row is read at. Only a
	// product page names the grades in stock, and the storefront answers too
	// slowly to open one for each of its 50,000 rows in stock.
	minRetailPrice = 1

	// The filter reads a price range by both ends; this one is past any card.
	maxRetailPrice = 10_000_000

	// A page width the storefront serves. The sort is pinned so the pages
	// keep their order while the crawl fans out over them.
	pageLimit = 1000

	// The store has blocked a crawl asking about 9 times a second.
	pace = time.Second / 3

	// How many more times a page whose body was cut short is asked for; the
	// client's own retries end at the headers.
	bodyRetries = 2

	// The server answers 406 to a bare client, so every request wears a
	// browser's User-Agent and Accept.
	staticUA     = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:135.0) Gecko/20100101 Firefox/135.0"
	staticAccept = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
)

// listing is one listing row: a product in one finish, priced in pounds.
type listing struct {
	Name       string
	SetName    string
	URL        string
	Price      float64
	OutOfStock bool

	// The storefront's own id, which both of its carts take
	ProductID string

	// The card behind the row, read from its image file: the newer sets
	// name theirs by TCGplayer product id, the older by multiverse id, and
	// the file name says which era it is.
	TCGProductID string
	MultiverseID string

	// AmbiguousID marks a TCGProductID read off a filename that carries
	// neither era's own marker, so match() confirms the name agrees before
	// trusting it.
	AmbiguousID bool

	// CodeID is the bare number of a product code, in whichever of the two
	// id spaces the storefront took it from; match() confirms the name
	// agrees in each.
	CodeID string

	// Shelf is the letters a product code opens with, which name the
	// storefront's own shelf of promos.
	Shelf string

	// Number is the index the product code ends in. Where the storefront
	// took it from the collector number, it picks the printing on a shelf
	// that holds many sets' promos.
	Number string

	// Foil is the finish the product code states, which a name does not
	// always repeat.
	Foil bool

	// FromPage marks a row whose image names no card and whose product
	// page names one, by a "mtg" product code.
	FromPage bool

	// Grades are the conditions the product page holds in stock. The
	// listing's price is always the top grade's, and it calls a row in
	// stock when any grade is.
	Grades []grade
}

// grade is one condition a product page holds in stock, priced in pounds.
type grade struct {
	Name     string
	Price    float64
	Quantity int
}

// cardImage matches a card image path: "<folder>/<id>_200w-..." (TCGplayer
// id), "<folder>/<id>.full-..." (multiverse id), or the bare
// "<folder>/<id>-WxH..." form, which names neither era (see AmbiguousID).
// <folder> is "mtg/<set>/" or "mtg<set>/" glued into one path segment.
var cardImage = regexp.MustCompile(`/mtg[^/]*/(?:[^/]+/)?(\d+)(_200w|\.full|-\d+x\d+\.\w+)`)

// codeTCG and codeBare read a product page's code, "mtg" removed: a set code
// followed by a TCGplayer product id, or the bare number of an id. A trailing
// "-f" or "-jp-f" states the finish. Other shapes (a set code and a collector
// number, or the storefront's own "FNMP_145" index) carry no id and fall to the
// set under Categories.
var (
	codeTCG  = regexp.MustCompile(`^[A-Za-z0-9]*?[A-Za-z](\d{5,})(?:-.*)?$`)
	codeBare = regexp.MustCompile(`^(\d{4,})(?:-.*)?$`)
	codeIdx  = regexp.MustCompile(`^[A-Za-z0-9]*?[A-Za-z_](\d{1,4})[a-z]?(?:-.*)?$`)

	codeShelf = regexp.MustCompile(`^[A-Za-z]+`)
)

// maxTCGDigits is the width of a TCGplayer product id. A set code ending in a
// digit ("CMB1") leaves that digit in front of the id.
const maxTCGDigits = 6

// showingTotal is the listing's own count of everything it paginates.
var showingTotal = regexp.MustCompile(`Showing \d+ to \d+ of (\d+)`)

// gradeOption reads a condition option in stock: "Light Play (£1.24) - Qty:1".
// One out of stock ends in "- Out of Stock" instead.
var gradeOption = regexp.MustCompile(`^(.+?)\s*\(£([\d,.]+)\)\s*-\s*Qty:(\d+)$`)

// readImage classifies src against cardImage and fills the id field it
// names.
func (p *listing) readImage(src string) {
	m := cardImage.FindStringSubmatch(src)
	if m == nil {
		return
	}
	switch m[2] {
	case "_200w":
		p.TCGProductID = m[1]
	case ".full":
		p.MultiverseID = m[1]
	default:
		p.TCGProductID = m[1]
		p.AmbiguousID = true
	}
}

// readPage fills in a row whose image named no card from its product page:
// the set under Categories becomes the row's set, and the product code its id
// when it carries one. Sealed product and repacks wear no "mtg" code.
func (p *listing) readPage(category, code string) {
	code, ok := strings.CutPrefix(code, "mtg")
	if !ok {
		return
	}
	p.SetName = category
	p.FromPage = true
	p.Foil = strings.HasSuffix(code, "-f")
	p.Shelf = codeShelf.FindString(code)
	m := codeTCG.FindStringSubmatch(code)
	if m != nil {
		// A 5-digit id behind such a digit reads as 6; the name check refuses it.
		p.TCGProductID = m[1][max(0, len(m[1])-maxTCGDigits):]
		p.AmbiguousID = true
		return
	}
	m = codeBare.FindStringSubmatch(code)
	if m != nil {
		p.CodeID = m[1]
		return
	}
	m = codeIdx.FindStringSubmatch(code)
	if m != nil {
		p.Number = strings.TrimLeft(m[1], "0")
	}
}

// idGuess is one id the row may name a card by, and whether match() must
// see the name agree before trusting it.
type idGuess struct {
	space   matcher.IDSpace
	id      string
	confirm bool
}

// idGuesses lists the ids the row names a card by, most trusted first. A
// bare product code is tried in both id spaces.
func (p listing) idGuesses() []idGuess {
	switch {
	case p.TCGProductID != "":
		return []idGuess{{matcher.IDSpaceTCGplayer, p.TCGProductID, p.AmbiguousID}}
	case p.MultiverseID != "":
		return []idGuess{{matcher.IDSpaceMultiverse, p.MultiverseID, false}}
	case p.CodeID != "":
		return []idGuess{
			{matcher.IDSpaceTCGplayer, p.CodeID, true},
			{matcher.IDSpaceMultiverse, p.CodeID, true},
		}
	}
	return nil
}

// errNotFound is a page the storefront no longer serves.
var errNotFound = errors.New("not found")

// errBlocked is a refusal after any retries through the pool.
var errBlocked = errors.New("the storefront answered 403, it is blocking the crawl")

// client reads the Manaleak storefront, one request every pace.
type client struct {
	client *http.Client
	tick   *time.Ticker
}

// newClient returns a client for the storefront, which reports its retries
// through logCallback.
func newClient(proxy *url.URL, logCallback mtgban.LogCallbackFunc) *client {
	ml := client{tick: time.NewTicker(pace)}
	opts := []mtgban.HTTPOption{mtgban.WithHTTPLogCallback(logCallback)}
	if proxy != nil {
		// Keep the last 403 so get can stop the crawl with errBlocked.
		opts = append(opts, mtgban.WithHTTPProxy(proxy),
			mtgban.WithHTTPCheckRetry(retryForbidden),
			mtgban.WithHTTPErrorHandler(retryablehttp.PassthroughErrorHandler))
	}
	ml.client = mtgban.NewHTTPClient(opts...)
	return &ml
}

// retryForbidden gives the next pool address a chance on a refusal.
func retryForbidden(ctx context.Context, resp *http.Response, err error) (bool, error) {
	if err == nil && resp.StatusCode == http.StatusForbidden {
		return true, nil
	}
	return retryablehttp.DefaultRetryPolicy(ctx, resp, err)
}

// pageURL is the address of one listing page. The filter takes its paging in
// the same parameter as its conditions.
func pageURL(mode string, page int) string {
	if mode == modeRetail {
		filters := fmt.Sprintf("availability=1/sort=pd.name/order=ASC/limit=%d/minPrice=%d/maxPrice=%d/page=%d",
			pageLimit, minRetailPrice, maxRetailPrice, page)
		return inventoryURL + "&filters=" + url.QueryEscape(filters)
	}
	u, _ := url.Parse(buylistURL)
	q := u.Query()
	q.Set("limit", strconv.Itoa(pageLimit))
	q.Set("page", strconv.Itoa(page))
	q.Set("sort", "pd.name")
	q.Set("order", "ASC")
	u.RawQuery = q.Encode()
	return u.String()
}

// get fetches a page, asking again for one whose body was cut short.
func (ml *client) get(ctx context.Context, u string) (*goquery.Document, error) {
	for attempt := 0; ; attempt++ {
		doc, err := ml.fetch(ctx, u)
		if attempt == bodyRetries || !errors.Is(err, io.ErrUnexpectedEOF) {
			return doc, err
		}
	}
}

func (ml *client) fetch(ctx context.Context, u string) (*goquery.Document, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-ml.tick.C:
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", staticUA)
	req.Header.Set("Accept", staticAccept)

	resp, err := ml.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, errNotFound
	}
	if resp.StatusCode == http.StatusForbidden {
		return nil, errBlocked
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	return goquery.NewDocumentFromReader(resp.Body)
}

// getPage fetches one listing page and answers its rows and the listing's
// own total, off which the caller sizes the fan-out.
func (ml *client) getPage(ctx context.Context, mode string, page int) ([]listing, int, error) {
	doc, err := ml.get(ctx, pageURL(mode, page))
	if err != nil {
		return nil, 0, err
	}

	total := 0
	if m := showingTotal.FindStringSubmatch(doc.Text()); m != nil {
		total, _ = strconv.Atoi(m[1])
	}

	return parseListing(doc), total, nil
}

// getProduct fetches a row's product page and fills in the grades it holds
// in stock, the finish its code states and, for a row whose image names no
// card, the set and code it carries.
func (ml *client) getProduct(ctx context.Context, product listing) (listing, error) {
	doc, err := ml.get(ctx, productURL+url.QueryEscape(product.ProductID))
	if err != nil {
		return product, err
	}
	category, code := parseProduct(doc)
	if len(product.idGuesses()) == 0 {
		product.readPage(category, code)
	}
	// The code states a finish the name may leave out
	product.Foil = strings.HasSuffix(code, "-f")
	product.Grades = parseGrades(doc)
	return product, nil
}

// parseGrades reads the conditions a product page holds in stock, each with
// its own price and quantity.
func parseGrades(doc *goquery.Document) []grade {
	var grades []grade
	doc.Find(".product-options .option-select").Each(func(_ int, opt *goquery.Selection) {
		if !strings.HasPrefix(opt.Find("b").First().Text(), "Card Condition") {
			return
		}
		opt.Find("option").Each(func(_ int, o *goquery.Selection) {
			m := gradeOption.FindStringSubmatch(strings.Join(strings.Fields(o.Text()), " "))
			if m == nil {
				return
			}
			price, err := strconv.ParseFloat(strings.ReplaceAll(m[2], ",", ""), 64)
			if err != nil {
				return
			}
			qty, err := strconv.Atoi(m[3])
			if err != nil || qty == 0 {
				return
			}
			grades = append(grades, grade{Name: m[1], Price: price, Quantity: qty})
		})
	})
	return grades
}

// parseProduct reads a product page's first category and its product code.
// The brand link beside the categories is the one wearing an itemprop.
func parseProduct(doc *goquery.Document) (category, code string) {
	desc := doc.Find(".product-options .description")
	category = strings.TrimSpace(desc.Find("a:not([itemprop])").First().Text())
	code = strings.TrimSpace(desc.Find(`[itemprop="model"]`).First().Text())
	return category, code
}

func parseListing(doc *goquery.Document) []listing {
	var products []listing
	doc.Find("div.product-list-item").Each(func(_ int, row *goquery.Selection) {
		var product listing

		name := row.Find(".caption .name a").First()
		product.Name = strings.TrimSpace(name.Text())
		product.URL, _ = name.Attr("href")
		u, err := url.Parse(product.URL)
		if err == nil {
			product.ProductID = u.Query().Get("product_id")
		}

		// The set rides in the row's description as a link on the retail
		// side; the buylist fills the description with rules text instead,
		// and its rows lean on the image id alone.
		product.SetName = strings.TrimSpace(row.Find(".caption .description a").First().Text())

		price := strings.TrimSpace(row.Find(".caption .price").First().Text())
		price = strings.TrimPrefix(price, "£")
		product.Price, _ = strconv.ParseFloat(strings.ReplaceAll(price, ",", ""), 64)

		product.OutOfStock = row.HasClass("outofstock")

		// The filter's rows load their image at once, the others lazily
		img := row.Find(".image img").First()
		product.readImage(img.AttrOr("data-src", img.AttrOr("src", "")))

		products = append(products, product)
	})
	return products
}
