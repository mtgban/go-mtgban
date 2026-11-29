package enndal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const (
	buylistURL = "https://enndalbuy.com"

	// buylistPageSize is the most products a Shopify JSON page returns.
	buylistPageSize = 250
)

var errTooManyRequests = errors.New("429 Too Many Requests")

const enndalUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15"

// userAgentTransport stamps the agent on every request that does not name
// one of its own, retries included.
type userAgentTransport struct {
	base http.RoundTripper
}

func (t userAgentTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Header.Get("User-Agent") == "" {
		req = req.Clone(req.Context())
		req.Header.Set("User-Agent", enndalUserAgent)
	}
	return t.base.RoundTrip(req)
}

// Collection is one of the buylist's collections, a set or a promo kind.
type Collection struct {
	Handle        string `json:"handle"`
	Title         string `json:"title"`
	ProductsCount int    `json:"products_count"`
}

// BuylistProduct is one product the buylist buys: one copy in one language.
type BuylistProduct struct {
	ID     int64  `json:"id"`
	Handle string `json:"handle"`

	// Title names the card the store's way:
	// "(ECL-MW)Ajani, Outland Chaperone/辺境地の御目付役、アジャニ【英語】".
	Title string `json:"title"`

	// Vendor is the set's English name, "Lorwyn Eclipsed".
	Vendor string `json:"vendor"`

	Variants []BuylistVariant `json:"variants"`
}

// BuylistVariant is the priced variant of a buylist product.
type BuylistVariant struct {
	ID int64 `json:"id"`

	// SKU is the store's code for the copy: set, rarity and colour, number,
	// language, grade and finish, "ECL-MW-0004-EN-NM-normal".
	SKU string `json:"sku"`

	// Price is the buy price in yen, "250".
	Price string `json:"price"`

	// Available is whether the buylist is taking the copy.
	Available bool `json:"available"`
}

// GetCollections returns one page of the buylist's collections.
func GetCollections(ctx context.Context, client *http.Client, page int) ([]Collection, error) {
	v := url.Values{}
	v.Set("limit", strconv.Itoa(buylistPageSize))
	v.Set("page", strconv.Itoa(page))
	body, err := get(ctx, client, buylistURL+"/collections.json?"+v.Encode())
	if err != nil {
		return nil, err
	}
	return parseCollections(body)
}

func parseCollections(body []byte) ([]Collection, error) {
	var data struct {
		Collections []Collection `json:"collections"`
	}
	err := json.Unmarshal(body, &data)
	if err != nil {
		return nil, err
	}
	return data.Collections, nil
}

// GetCollectionProducts returns one page of a collection's products.
func GetCollectionProducts(ctx context.Context, client *http.Client, handle string, page int) ([]BuylistProduct, error) {
	v := url.Values{}
	v.Set("limit", strconv.Itoa(buylistPageSize))
	v.Set("page", strconv.Itoa(page))
	link := buylistURL + "/collections/" + url.PathEscape(handle) + "/products.json?" + v.Encode()
	body, err := get(ctx, client, link)
	if err != nil {
		return nil, err
	}
	return parseProducts(body)
}

func parseProducts(body []byte) ([]BuylistProduct, error) {
	var data struct {
		Products []BuylistProduct `json:"products"`
	}
	err := json.Unmarshal(body, &data)
	if err != nil {
		return nil, err
	}
	return data.Products, nil
}

const (
	storeURL      = "https://www.enndalgames.com"
	storePageSize = 100
)

// Edition is a top-level edition of the store, as its category tree names it.
type Edition struct {
	ID   string
	Name string
}

// Listing is one product on a store page: a printing, with a row per language
// and grade it is sold in.
type Listing struct {
	ID    string
	Title string

	// Code is the store's code for the printing, from its link:
	// "TRK-MW-0007-JP-NM-normal".
	Code string

	Rows []Row
}

// Row is one language and grade of a listing.
type Row struct {
	// Label is the language and grade, "English NM", with any variant
	// after: "English NM (Fully Foiled)", "プロモパック版(Japanese) NM".
	Label string

	// Price is in yen; Stock is the copies in stock.
	Price, Stock int
}

// GetEditions returns the store's top-level editions.
func GetEditions(ctx context.Context, client *http.Client) ([]Edition, error) {
	body, err := get(ctx, client, storeURL+"/")
	if err != nil {
		return nil, err
	}
	return parseEditions(bytes.NewReader(body))
}

// GetStorePage returns one page of an edition's in-stock listings and the
// number of in-stock listings in the edition.
func GetStorePage(ctx context.Context, client *http.Client, edition string, page int) ([]Listing, int, error) {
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
		return nil, fmt.Errorf("%s: %w", link, errTooManyRequests)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", link, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func parseEditions(r io.Reader) ([]Edition, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, err
	}
	var editions []Edition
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
		editions = append(editions, Edition{ID: id, Name: name})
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

func parseStorePage(r io.Reader) ([]Listing, int, error) {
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

	var listings []Listing
	doc.Find("#products_list .list_area").Each(func(_ int, s *goquery.Selection) {
		anchor, _ := s.Find("a[name^=product]").Attr("name")
		name := s.Find(".product_name")
		link, _ := name.Attr("href")
		listing := Listing{
			ID:    strings.TrimPrefix(anchor, "product"),
			Title: strings.TrimSpace(name.Text()),
		}
		_, code, found := strings.Cut(link, "/product/")
		if found {
			listing.Code = strings.Trim(code, "/")
		}
		s.Find("table.item_stock_table tr").Each(func(_ int, tr *goquery.Selection) {
			row := Row{Label: strings.TrimSpace(tr.Find("th").Text())}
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
