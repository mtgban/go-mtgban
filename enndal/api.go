package enndal

import (
	"bytes"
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
)

var (
	errTooManyRequests = errors.New("429 Too Many Requests")
	errForbidden       = errors.New("403 Forbidden")
)

const (
	buylistURL = "https://enndalbuy.com"

	storeURL      = "https://www.enndalgames.com"
	storePageSize = 100
)

// storeEdition is a top-level edition of the store, as its category tree names
// it.
type storeEdition struct {
	ID   string
	Name string
}

// storeListing is one product on a store page: a printing, with a row per language
// and grade it is sold in.
type storeListing struct {
	ID    string
	Title string

	// Code is the store's code for the printing, from its link:
	// "TRK-MW-0007-JP-NM-normal".
	Code string

	Rows []storeRow
}

// storeRow is one language and grade of a listing.
type storeRow struct {
	// Label is the language and grade, "English NM", with any variant
	// after: "English NM (Fully Foiled)", "プロモパック版(Japanese) NM".
	Label string

	// Price is in yen; Stock is the copies in stock.
	Price, Stock int
}

// getEditions returns the store's top-level editions.
func getEditions(ctx context.Context, client *http.Client) ([]storeEdition, error) {
	body, err := get(ctx, client, storeURL+"/")
	if err != nil {
		return nil, err
	}
	return parseEditions(bytes.NewReader(body))
}

// getStorePage returns one page of an edition's in-stock listings and the
// number of in-stock listings in the edition.
func getStorePage(ctx context.Context, client *http.Client, edition string, page int) ([]storeListing, int, error) {
	v := url.Values{}
	v.Set("category_id", edition)
	v.Set("disp_number", strconv.Itoa(storePageSize))
	// The store lists sold-out products unless asked not to.
	v.Set("oos", "0")
	v.Set("pageno", strconv.Itoa(page))
	body, err := get(ctx, client, storeURL+"/products/list.php?"+v.Encode())
	if err != nil {
		return nil, 0, err
	}
	return parseStorePage(bytes.NewReader(body))
}

func get(ctx context.Context, client *http.Client, link string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, http.NoBody)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("%s: %w", link, &throttle{retryAfter: parseRetryAfter(resp.Header.Get("Retry-After"), time.Now())})
	}
	if resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("%s: %w", link, errForbidden)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", link, resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", link, err)
	}
	return body, nil
}

func parseEditions(r io.Reader) ([]storeEdition, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, err
	}
	var editions []storeEdition
	doc.Find("#categorytree p.level1 a").Each(func(_ int, s *goquery.Selection) {
		link, err := url.Parse(s.AttrOr("href", ""))
		if err != nil {
			return
		}
		id := link.Query().Get("category_id")
		if id == "" {
			return
		}
		name := strings.TrimSpace(s.Clone().Children().Remove().End().Text())
		editions = append(editions, storeEdition{ID: id, Name: name})
	})
	if len(editions) == 0 {
		return nil, errors.New("store page lists no editions")
	}
	return editions, nil
}

var (
	reCount    = regexp.MustCompile(`([\d,]+)件`)
	reYen      = regexp.MustCompile(`[\d,]+`)
	reQuantity = regexp.MustCompile(`\((\d+)\)`)
)

func parseStorePage(r io.Reader) ([]storeListing, int, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, 0, err
	}
	title := doc.Find("title").Text()
	if strings.Contains(title, "エラー") {
		return nil, 0, errors.New("store answered with its error page")
	}

	// An edition with nothing in stock shows no count at all.
	count := 0
	m := reCount.FindStringSubmatch(doc.Find(".pagenavi .attention").First().Text())
	if m != nil {
		count, _ = strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
	}

	var listings []storeListing
	doc.Find("#products_list .list_area").Each(func(_ int, s *goquery.Selection) {
		anchor, _ := s.Find("a[name^=product]").Attr("name")
		name := s.Find(".product_name")
		link, _ := name.Attr("href")
		listing := storeListing{
			ID:    strings.TrimPrefix(anchor, "product"),
			Title: strings.TrimSpace(name.Text()),
		}
		_, code, found := strings.Cut(link, "/product/")
		if found {
			listing.Code = strings.Trim(code, "/")
		}
		s.Find("table.item_stock_table tr").Each(func(_ int, tr *goquery.Selection) {
			row := storeRow{Label: strings.TrimSpace(tr.Find("th").Text())}
			price := reYen.FindString(tr.Find(".price").Text())
			row.Price, _ = strconv.Atoi(strings.ReplaceAll(price, ",", ""))
			quantity := reQuantity.FindStringSubmatch(tr.Find(".quantity").Text())
			if quantity != nil {
				row.Stock, _ = strconv.Atoi(quantity[1])
			}
			listing.Rows = append(listing.Rows, row)
		})
		listings = append(listings, listing)
	})
	if len(listings) > 0 && count == 0 {
		return nil, 0, errors.New("store page lists products but no count")
	}
	return listings, count, nil
}
