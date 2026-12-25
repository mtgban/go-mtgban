// Package atomicempire scrapes atomicempire.com, Magic singles and buylist, and
// sealed product.
package atomicempire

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
	storeURL = "https://www.atomicempire.com"

	// pageSize is the most cards the shop puts on a page.
	pageSize = 100

	// pagePause is how long a walk waits between two pages.
	pagePause = time.Second
)

// product is one printing in one finish, in every grade.
type product struct {
	// id is the shop's, of its page too.
	id string
	// name has the finish before it and the version after it, "[FOIL] Abrade
	// (Promo Pack)".
	name string
	set  string

	offers []offer
	// buyPrice is what the shop pays in cash, 0 where it wants none.
	buyPrice float64
	// buyLimit is how many copies it takes at a time.
	buyLimit int
}

// offer is the copies for sale in one grade.
type offer struct {
	id       string
	grade    string
	price    float64
	quantity int
}

func (p *product) url() string {
	return storeURL + "/Card/" + p.id
}

// wanted reports a product that is for sale, or that the shop buys.
func (p *product) wanted() bool {
	return len(p.offers) > 0 || p.buyPrice > 0
}

type client struct {
	http  *http.Client
	url   string
	pause time.Duration
}

func newClient(logCallback mtgban.LogCallbackFunc) *client {
	return &client{
		http:  mtgban.NewHTTPClient(mtgban.WithHTTPLogCallback(logCallback)),
		url:   storeURL,
		pause: pagePause,
	}
}

// pageURL is a page of the buylist or of what is in stock, from page 0.
func (c *client) pageURL(buylist bool, page int) string {
	q := url.Values{
		"incfoil": {"1"},
		"sz":      {strconv.Itoa(pageSize)},
		"pg":      {strconv.Itoa(page)},
	}
	if buylist {
		q.Set("buylist", "1")
	} else {
		q.Set("instock", "1")
	}
	return c.url + "/Card/List?" + q.Encode()
}

func (c *client) get(ctx context.Context, link string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, http.NoBody)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}
	return resp.Body, nil
}

func (c *client) page(ctx context.Context, link string) ([]product, int, error) {
	body, err := c.get(ctx, link)
	if err != nil {
		return nil, 0, err
	}
	defer body.Close()
	return parsePage(body)
}

// artist reads who drew a product off its own page, after the pause.
func (c *client) artist(ctx context.Context, id string) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(c.pause):
	}
	body, err := c.get(ctx, c.url+"/Card/"+id)
	if err != nil {
		return "", err
	}
	defer body.Close()
	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return "", err
	}
	artist := strings.TrimSpace(doc.Find(`a[href*="?artist="]`).First().Text())
	if artist == "" {
		return "", errNoArtist
	}
	return artist, nil
}

// products hands fn every card of the list. What sells meanwhile shifts the
// pages after it; a card served twice is handed over once.
func (c *client) products(ctx context.Context, buylist bool, fn func(*product)) error {
	seen := map[string]bool{}
	for page := 0; ; page++ {
		products, total, err := c.page(ctx, c.pageURL(buylist, page))
		if err != nil {
			return fmt.Errorf("page %d: %w", page, err)
		}
		for i := range products {
			if !seen[products[i].id] {
				seen[products[i].id] = true
				fn(&products[i])
			}
		}
		if len(products) == 0 && page*pageSize < total {
			return fmt.Errorf("page %d: empty, of %d cards", page, total)
		}
		if (page+1)*pageSize >= total {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.pause):
		}
	}
}

var (
	errNoResults = errors.New("not a page of results")
	errNoArtist  = errors.New("the page names no artist")

	// totalRE finds how many cards a list has: "1-100 of 43419 results".
	totalRE = regexp.MustCompile(`\d+\s*-\s*\d+\s+of\s+([\d,]+)\s+results`)

	buyRE = regexp.MustCompile(`\$([\d,.]+) Cash`)
)

// readTotal reads how many results a list has in all.
func readTotal(doc *goquery.Document) (int, error) {
	m := totalRE.FindStringSubmatch(doc.Text())
	if m == nil {
		return 0, errNoResults
	}
	return strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
}

// parsePage reads a page of results and how many cards there are in all.
func parsePage(r io.Reader) ([]product, int, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, 0, err
	}
	total, err := readTotal(doc)
	if err != nil {
		return nil, 0, err
	}
	var products []product
	doc.Find("div.item-list > div.item-row").Each(func(_ int, s *goquery.Selection) {
		link := s.Find("h5 a[href]").First()
		path, _ := link.Attr("href")
		p := product{
			id:   strings.TrimPrefix(path, "/Card/"),
			name: strings.TrimSpace(link.Text()),
			set:  strings.TrimSpace(s.Find(`a[href*="?set="]`).First().Text()),
		}
		// The list of quantities goes up to what the shop has, or wants
		last, _ := s.Find("select.qty option").Last().Attr("value")
		quantity, _ := strconv.Atoi(last)
		buy := buyRE.FindStringSubmatch(s.Find("div.price").Text())
		if buy != nil {
			p.buyPrice, _ = matcher.ParsePrice(buy[1])
			p.buyLimit = quantity
		}
		p.offers = parseOffers(s, quantity)
		products = append(products, p)
	})
	return products, total, nil
}

// parseOffers reads the grades of a card: a list of them with the quantity of
// each, or the one there is, "SP/NM - $0.25".
func parseOffers(s *goquery.Selection, quantity int) []offer {
	var offers []offer
	add := func(id, text string, quantity int) {
		grade, price, found := strings.Cut(strings.TrimSpace(text), " - $")
		if !found {
			return
		}
		amount, err := matcher.ParsePrice(price)
		if err != nil || amount <= 0 {
			return
		}
		offers = append(offers, offer{id: id, grade: grade, price: amount, quantity: quantity})
	}
	s.Find("select.itemid option").Each(func(_ int, option *goquery.Selection) {
		id, _ := option.Attr("value")
		qty, _ := option.Attr("qty")
		n, _ := strconv.Atoi(qty)
		add(id, option.Text(), n)
	})
	item := s.Find("input.itemid").First()
	if len(offers) > 0 || item.Length() == 0 {
		return offers
	}
	id, _ := item.Attr("value")
	s.Find("strong").Each(func(_ int, strong *goquery.Selection) {
		one, found := strings.CutPrefix(strings.TrimSpace(strong.Text()), "Qty: ")
		if found {
			quantity, _ = strconv.Atoi(one)
		}
	})
	add(id, item.Parent().Find("strong").Text(), quantity)
	return offers
}
