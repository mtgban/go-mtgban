// Package ideal808 scrapes ideal808.com, singles, buylist and sealed product.
package ideal808

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	retailURL  = "https://www.ideal808.com"
	buylistURL = "https://buylist.ideal808.com"

	// pageSize is the most products the shop puts on a page.
	pageSize = 144

	// pagePause is how long a walk waits between two pages.
	pagePause = time.Second
)

// product is one listing: a printing in one language, finish and, for
// retail, grade.
type product struct {
	id   string
	name string
	set  string
	// number is blank where the shop has none.
	number string
	path   string
	// tcgID is TCGplayer's product id, off the picture.
	tcgID string
	// description is the language, the grade for retail, and the finish,
	// "English - Near Mint - 1st Edition".
	description string
	// price is the cash one for the buylist.
	price    float64
	quantity int
}

type client struct {
	http  *http.Client
	pause time.Duration
}

func newClient(logCallback mtgban.LogCallbackFunc) *client {
	return &client{
		http:  mtgban.NewHTTPClient(mtgban.WithHTTPLogCallback(logCallback)),
		pause: pagePause,
	}
}

// The kinds of product the shop files.
const (
	singlesType = 0
	sealedType  = 1
)

// pageURL is a page of one kind of a game's products, those in stock for retail.
func pageURL(baseURL string, game, kind, page int) string {
	id := strconv.Itoa(game)
	q := url.Values{
		"games":            {id},
		"mastercategoryid": {id},
		"producttypes":     {strconv.Itoa(kind)},
		"history":          {"False"},
		"l":                {strconv.Itoa(pageSize)},
		"p":                {strconv.Itoa(page)},
	}
	if baseURL == retailURL {
		q.Set("stockStatus", "1")
	}
	return baseURL + "/Products/GetProducts?" + q.Encode()
}

func (c *client) page(ctx context.Context, link string) ([]product, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, http.NoBody)
	if err != nil {
		return nil, 0, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("unexpected status %s", resp.Status)
	}
	return parsePage(resp.Body)
}

// products hands fn every listing of one kind of a game. What sells meanwhile shifts the
// pages after it; a listing served twice is handed over once.
func (c *client) products(ctx context.Context, baseURL string, game, kind int, fn func(product)) error {
	seen := map[string]bool{}
	for page := 1; ; page++ {
		products, total, err := c.page(ctx, pageURL(baseURL, game, kind, page))
		if err != nil {
			return fmt.Errorf("page %d: %w", page, err)
		}
		for _, p := range products {
			if !seen[p.id] {
				seen[p.id] = true
				fn(p)
			}
		}
		if len(products) == 0 && (page-1)*pageSize < total {
			return fmt.Errorf("page %d: empty, of %d listings", page, total)
		}
		if page*pageSize >= total {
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

	totalRE = regexp.MustCompile(`Showing [\d,]+ to [\d,]+ of ([\d,]+) item`)
)

// parsePage reads a page of results and how many listings there are in all.
func parsePage(r io.Reader) ([]product, int, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, 0, err
	}
	m := totalRE.FindStringSubmatch(doc.Text())
	if m == nil {
		return nil, 0, errNoResults
	}
	total, err := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
	if err != nil {
		return nil, 0, err
	}

	var products []product
	doc.Find("div.card.productCard").Each(func(_ int, s *goquery.Selection) {
		var p product
		id, _ := s.Attr("id")
		p.id = strings.TrimPrefix(id, "card_")
		link := s.Find("a.small[href]").First()
		p.path, _ = link.Attr("href")
		p.name = strings.TrimSpace(link.Text())
		p.set = strings.TrimSpace(s.Find("em").First().Text())
		// The rarity, and past a dash the number
		s.Find("span.small + span + span.small").Each(func(_ int, number *goquery.Selection) {
			p.number = strings.TrimSpace(number.Text())
		})
		picture, _ := s.Find("img.productImage").Attr("src")
		if strings.Contains(picture, "tcgplayer.com/") {
			p.tcgID = strings.TrimSuffix(path.Base(picture), path.Ext(picture))
		}
		p.price = readPrice(s.Find("div.price").First())
		cart := s.Find(`div[id^="divAddToCart_"]`)
		p.description = strings.TrimSpace(cart.Find("div.small").First().Text())
		p.quantity, _ = strconv.Atoi(strings.TrimSpace(cart.Find("select option").Last().Text()))
		products = append(products, p)
	})
	return products, total, nil
}

// readPrice reads the first price of a listing, whose cents are in a box of
// their own: "$", "1,019", "81". The buylist has the credit price past a "/".
func readPrice(s *goquery.Selection) float64 {
	text := strings.Join(strings.Fields(s.Text()), " ")
	text, _, _ = strings.Cut(text, "/")
	text = strings.TrimSpace(strings.TrimPrefix(text, "$"))
	price, _ := matcher.ParsePrice(strings.Replace(strings.TrimSpace(text), " ", ".", 1))
	return price
}
