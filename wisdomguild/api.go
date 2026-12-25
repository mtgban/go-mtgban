package wisdomguild

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const (
	siteURL  = "https://wonder.wisdom-guild.net/"
	priceURL = siteURL + "price/"

	banRetailURL = "https://mtgban.com/api/v2/retail.json"
)

// Row is one shop's in-stock offer on a card's price page.
type Row struct {
	Shop string

	// Price is in yen, tax included.
	Price int

	// Set is the site's set code, empty where the shop names none. Most
	// are the catalog's own; a few box sets are spelled "_BD".
	Set string

	// Language is a three-letter code, "ENG", "JPN", or empty.
	Language string

	Stock int

	// Grade is the shop's own, "NM", "EX+", "VG", or empty where it names
	// none.
	Grade string

	Foil bool
	// Special marks a frame or art other than the set's plain printing,
	// without saying which.
	Special bool
	Promo   bool
}

// Page is one page of a card's in-stock offers, cheapest first.
type Page struct {
	// Name is the English name the page is for, as its title gives it:
	// the front face of a double-faced card, "Fire+Ice" for a split one.
	Name     string
	Rows     []Row
	LastPage int
	// Unread holds why each row left out of Rows did not parse.
	Unread []error
}

// ErrNotCarried is the site answering that it has no card by that name.
var ErrNotCarried = errors.New("card not carried")

// GetPage returns one page of the in-stock offers on English copies of
// name, kept to the sets listed, or every set when none is.
func GetPage(ctx context.Context, client *http.Client, name string, sets []string, page int) (*Page, error) {
	link := PriceURL(name, sets...)
	if page > 1 {
		link += "&page=" + strconv.Itoa(page)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, http.NoBody)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%s page %d: %w", name, page, ErrNotCarried)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s page %d: %s", name, page, resp.Status)
	}
	return parsePage(resp.Body)
}

// PriceURL is the page of in-stock offers on English copies of name, in
// the sets listed, or every set when none is.
func PriceURL(name string, sets ...string) string {
	v := url.Values{}
	v.Set("stock_gt", "1")
	v.Set("lang[]", "ENG")
	for _, set := range sets {
		v.Add("set[]", set)
	}
	return priceURL + url.QueryEscape(name) + "/?" + v.Encode()
}

func parsePage(r io.Reader) (*Page, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, err
	}

	// "稲妻/Lightning Bolt：シングル価格 - Wisdom Guild", or the English
	// name alone for a card never printed in Japanese. Either name may hold
	// a colon of its own, "召喚：バハムート/Summon: Bahamut".
	title := doc.Find("title").Text()
	cut := strings.LastIndex(title, "：")
	if cut < 0 {
		return nil, errors.New("page title names no card")
	}
	title = title[:cut]
	english := title[strings.LastIndex(title, "/")+1:]
	out := Page{Name: strings.TrimSpace(english), LastPage: 1}

	doc.Find("div.wg-wonder-price-table table.table-main tbody tr").Each(func(_ int, tr *goquery.Selection) {
		row, err := parseRow(tr.Find("td"))
		if err != nil {
			out.Unread = append(out.Unread, err)
			return
		}
		out.Rows = append(out.Rows, row)
	})

	doc.Find("div.owl-pager li a").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		u, err := url.Parse(href)
		if err != nil {
			return
		}
		page, err := strconv.Atoi(u.Query().Get("page"))
		if err == nil && page > out.LastPage {
			out.LastPage = page
		}
	})
	return &out, nil
}

// parseRow reads a row's cells: shop, price, set, language, stock, icons,
// grade, the shop link, and two dates.
func parseRow(tds *goquery.Selection) (Row, error) {
	if tds.Length() < 7 {
		return Row{}, fmt.Errorf("row of %d cells", tds.Length())
	}
	cell := func(i int) string {
		return strings.TrimSpace(tds.Eq(i).Text())
	}
	row := Row{
		Shop:     cell(0),
		Set:      cell(2),
		Language: cell(3),
		Grade:    cell(6),
	}

	// "<strong>7,500</strong> 円"
	amount := tds.Eq(1).Find("strong").Text()
	price, err := strconv.Atoi(strings.ReplaceAll(amount, ",", ""))
	if err != nil {
		return Row{}, fmt.Errorf("price %q: %w", cell(1), err)
	}
	row.Price = price

	// "3 枚"; a shop listing no count shows "なし", which the in-stock
	// filter leaves out.
	stock, _, _ := strings.Cut(cell(4), " ")
	row.Stock, _ = strconv.Atoi(strings.ReplaceAll(stock, ",", ""))

	tds.Eq(5).Find("img").Each(func(_ int, img *goquery.Selection) {
		switch img.AttrOr("title", "") {
		case "FOIL":
			row.Foil = true
		case "限定仕様":
			row.Special = true
		case "プロモーションカード":
			row.Promo = true
		}
	})
	return row, nil
}

// GetSets returns the codes of every set the site prices, read off its
// front page's search form.
func GetSets(ctx context.Context, client *http.Client) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, siteURL, http.NoBody)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("front page: %s", resp.Status)
	}
	return parseSets(resp.Body)
}

func parseSets(r io.Reader) ([]string, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, err
	}
	var sets []string
	doc.Find(`select[name="set[]"] option`).Each(func(_ int, opt *goquery.Selection) {
		code := opt.AttrOr("value", "")
		if code != "" {
			sets = append(sets, code)
		}
	})
	if len(sets) == 0 {
		return nil, errors.New("front page lists no sets")
	}
	return sets, nil
}

// banEntry is one condition of a store's price in the BAN API's version 2.
type banEntry struct {
	Price float64 `json:"price"`
}

// getTCGLow returns the highest TCGplayer Low price of every printing, over
// its finishes and conditions, from the BAN API signed with sig.
func getTCGLow(ctx context.Context, client *http.Client, sig string) (map[string]float64, error) {
	// The signature is kept escaped already, as sealedev sends it.
	link := banRetailURL + "?vendor=TCGLow&sig=" + sig
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, http.NoBody)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		// The error quotes the URL, which carries the signature.
		return nil, errors.New(strings.ReplaceAll(err.Error(), "sig="+sig, "sig=REDACTED"))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("BAN API returned HTTP %d", resp.StatusCode)
	}

	var raw struct {
		Error  string                                      `json:"error"`
		Retail map[string]map[string]map[string][]banEntry `json:"retail"`
	}
	err = json.NewDecoder(resp.Body).Decode(&raw)
	if err != nil {
		return nil, err
	}
	if raw.Error != "" {
		return nil, errors.New(raw.Error)
	}

	prices := map[string]float64{}
	for uuid, finishes := range raw.Retail {
		for _, stores := range finishes {
			for _, entry := range stores["TCGLow"] {
				prices[uuid] = max(prices[uuid], entry.Price)
			}
		}
	}
	return prices, nil
}
