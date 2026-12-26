package tokyomtg

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/RomainMichau/CycleTLS/cycletls"
	"github.com/RomainMichau/cloudscraper_go/cloudscraper"
)

const (
	baseURL = "https://tokyomtg.com"

	// perPage is how many cards the storefront lists on a page, with no way
	// to ask for more.
	perPage = 20

	// searchLimit is where the storefront stops listing a search's results.
	searchLimit = 2000

	english = "English Version"
)

// errNotDollars is a page quoting another currency, which the storefront
// serves once it has forgotten the session that asked for dollars.
var errNotDollars = errors.New("price is not in dollars")

// tmSet is one of the storefront's shelves.
type tmSet struct {
	ID   string
	Name string
}

// tmListing is one card of a shelf, in one language.
type tmListing struct {
	ID       string
	Name     string
	SetName  string
	Language string
	Image    string

	// Foiling is what the storefront calls the listing's foil: "Foil", or a
	// treatment such as "Surge" or "Etched". It is empty for a card not sold
	// in foil.
	Foiling string
	Offers  []tmOffer
}

// tmOffer is a listing in stock in one finish and grade.
type tmOffer struct {
	ID       string
	Foil     bool
	Played   bool
	Price    float64
	Quantity int
}

// highEndID is the page of every copy sold by its photo, in any language. The
// search does not offer it, nor every shelf the copies on it are filed under.
const highEndID = "312"

// tmClient reads the storefront, which keeps the currency and language it
// quotes in the session.
type tmClient struct {
	send func(string, cycletls.Options, string) (cycletls.Response, error)
	jar  http.CookieJar
	base string
}

func newClient() (*tmClient, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	client, err := cloudscraper.Init(false, false)
	if err != nil {
		return nil, err
	}
	return &tmClient{send: client.Do, jar: jar, base: baseURL}, nil
}

func (tc *tmClient) do(ctx context.Context, link string) (cycletls.Response, error) {
	err := ctx.Err()
	if err != nil {
		return cycletls.Response{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, http.NoBody)
	if err != nil {
		return cycletls.Response{}, err
	}
	for _, cookie := range tc.jar.Cookies(req.URL) {
		req.AddCookie(cookie)
	}
	headers := map[string]string{}
	cookieHeader := req.Header.Get("Cookie")
	if cookieHeader != "" {
		headers["Cookie"] = cookieHeader
	}
	// Keep the cookies set by each redirect before making the next choice.
	resp, err := tc.send(link, cycletls.Options{
		Headers:         headers,
		DisableRedirect: true,
		Timeout:         120,
	}, http.MethodGet)
	if err != nil {
		return resp, err
	}
	err = ctx.Err()
	if err != nil {
		return resp, err
	}
	if resp.Status == 0 || strings.HasPrefix(resp.Body, "Request returned a Syscall Error") {
		return resp, errors.New(resp.Body)
	}
	tc.jar.SetCookies(req.URL, resp.Cookies)
	return resp, nil
}

func (tc *tmClient) get(ctx context.Context, link string) (*goquery.Document, error) {
	resp, err := tc.do(ctx, link)
	if err != nil {
		return nil, err
	}

	if resp.Status != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.Status)
	}
	return goquery.NewDocumentFromReader(strings.NewReader(resp.Body))
}

// start opens a session quoting dollars, in English. The storefront answers
// either choice with a redirect.
func (tc *tmClient) start(ctx context.Context) error {
	for _, choice := range []string{"l=e", "cx=usd"} {
		resp, err := tc.do(ctx, tc.base+"/index.html?"+choice)
		if err != nil {
			return err
		}

		if resp.Status != http.StatusOK && resp.Status != http.StatusFound {
			return fmt.Errorf("%s: unexpected status %d", choice, resp.Status)
		}
	}
	return nil
}

// sets returns every shelf the advanced search offers.
func (tc *tmClient) sets(ctx context.Context) ([]tmSet, error) {
	doc, err := tc.get(ctx, tc.base+"/search.html")
	if err != nil {
		return nil, err
	}
	sets := parseSets(doc)
	if len(sets) == 0 {
		return nil, errors.New("the search page lists no set")
	}
	return sets, nil
}

// listings returns a page of the English cards in stock on a shelf, from
// offset, and the offset of the shelf's last page.
func (tc *tmClient) listings(ctx context.Context, setID string, offset int) ([]tmListing, int, error) {
	v := url.Values{}
	if setID == highEndID {
		v.Set("p", "s")
		v.Set("s", setID)
	} else {
		v.Set("p", "a")
		v.Set("query", "")
		v.Set("ass", setID)
		v.Set("ale", "on")
	}
	if offset > 0 {
		v.Set("b", strconv.Itoa(offset))
	}
	doc, err := tc.get(ctx, tc.base+"/cardpage.html?"+v.Encode())
	if err != nil {
		return nil, 0, err
	}
	return parseListings(doc)
}

// tmDetails is what a listing's own page tells of its printing.
type tmDetails struct {
	Artist string
	Flavor string
}

// details reads the page of one listing.
func (tc *tmClient) details(ctx context.Context, id string) (tmDetails, error) {
	doc, err := tc.get(ctx, tc.base+"/carddetails.html?sc="+url.QueryEscape(id))
	if err != nil {
		return tmDetails{}, err
	}
	return parseDetails(doc), nil
}

func parseDetails(doc *goquery.Document) tmDetails {
	artist := doc.Find(`p a[href*="asa="]`).First()
	return tmDetails{
		Artist: strings.TrimSpace(artist.Text()),
		Flavor: strings.TrimSpace(artist.Closest("p").Find("i").First().Text()),
	}
}

func parseSets(doc *goquery.Document) []tmSet {
	var sets []tmSet
	doc.Find(`select[name="ass"] option`).Each(func(_ int, opt *goquery.Selection) {
		id, _ := opt.Attr("value")
		if id == "" || id == "0" {
			return
		}
		sets = append(sets, tmSet{ID: id, Name: strings.TrimSpace(opt.Text())})
	})
	return sets
}

var (
	stockRE = regexp.MustCompile(`Stock: (\d+)`)
	priceRE = regexp.MustCompile(`^\$([\d,]+\.\d\d)`)
)

// panes maps the tab a price sits under, the front of its element's id, to
// the finish and grade it quotes.
var panes = map[string]struct{ foil, played bool }{
	"reg":     {},
	"pld":     {played: true},
	"regfoil": {foil: true},
	"pldfoil": {foil: true, played: true},
}

func parseListings(doc *goquery.Document) ([]tmListing, int, error) {
	last := 0
	doc.Find(".store-pagination a").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		u, err := url.Parse(href)
		if err != nil {
			return
		}
		offset, err := strconv.Atoi(u.Query().Get("b"))
		if err == nil {
			last = max(last, offset)
		}
	})

	var listings []tmListing
	var errs []error
	doc.Find("div.pwrapper").Each(func(_ int, row *goquery.Selection) {
		var listing tmListing
		card := row.Find(`a[href*="carddetails.html"]`)
		href, _ := card.Attr("href")
		u, err := url.Parse(href)
		if err == nil {
			listing.ID = u.Query().Get("sc")
		}
		listing.Name = strings.TrimSpace(card.Find("h3").First().Text())
		listing.SetName = strings.TrimSpace(row.Find(`a[href*="cardpage.html"] b`).First().Text())
		listing.Language = strings.TrimSpace(row.Find(".lang-badge").First().Text())
		listing.Image, _ = row.Find("img").First().Attr("src")

		listing.Foiling = strings.TrimSpace(row.Find(`a[href^="#regfoil_"]`).First().Text())

		row.Find(".tab-pane").Each(func(_ int, pane *goquery.Selection) {
			id, _ := pane.Attr("id")
			kind, _, _ := strings.Cut(id, "_")
			tab, found := panes[kind]
			quote := pane.Find("h3.price-text").First()
			if !found || quote.Length() == 0 {
				return
			}
			text := strings.TrimSpace(quote.Text())
			m := priceRE.FindStringSubmatch(text)
			if m == nil {
				errs = append(errs, fmt.Errorf("listing %s: %w: %q", listing.ID, errNotDollars, text))
				return
			}
			price, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
			if err != nil {
				errs = append(errs, fmt.Errorf("listing %s: %w", listing.ID, err))
				return
			}
			offer := tmOffer{Foil: tab.foil, Played: tab.played, Price: price, Quantity: 1}
			offer.ID, _ = quote.Attr("id")
			offer.ID = strings.TrimPrefix(offer.ID, "bpr_")
			m = stockRE.FindStringSubmatch(text)
			if m != nil {
				offer.Quantity, _ = strconv.Atoi(m[1])
			}
			listing.Offers = append(listing.Offers, offer)
		})
		listings = append(listings, listing)
	})
	return listings, last, errors.Join(errs...)
}
