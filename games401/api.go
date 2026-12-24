package games401

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/internal/storefront"
	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	buylistHost = "https://buylist.401games.ca"
	storeURL    = "https://store.401games.ca"

	staticUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:135.0) Gecko/20100101 Firefox/135.0"

	// The deepest page the buylist serves; past it the last one repeats.
	buylistMaxPage = 1000
)

// siteGame is one game of the buylist site's own configuration.
type siteGame struct {
	GameKey     string   `json:"game_key"`
	Conditions  []string `json:"conditions"`
	ProductType string   `json:"product_type"`
}

// buylistCard is one product the buylist makes offers on, an offer per
// condition it buys.
type buylistCard struct {
	ProductID  int64 `json:"product_id"`
	Conditions []struct {
		Code string  `json:"code"`
		Cash float64 `json:"cash"`
	} `json:"conditions"`
}

type buylistPage struct {
	Cards []buylistCard `json:"cards"`
	// Count stops at 1001, which the site shows as "1,000+".
	Count   int `json:"count"`
	Page    int `json:"page"`
	PerPage int `json:"per_page"`
}

const productGID = "gid://shopify/Product/"

// client reads 401 Games' buylist site and its Shopify storefront.
type client struct {
	http       *http.Client
	buylistURL string
	store      *storefront.Client
}

func newClient() *client {
	// The buylist answers 429 with a Retry-After past a burst, which the
	// retries wait out.
	httpClient := mtgban.NewHTTPClient(mtgban.WithHTTPRetries(10))
	store := storefront.New(httpClient, storeURL)
	store.PagePause = 0
	return &client{http: httpClient, buylistURL: buylistHost, store: store}
}

func (c *client) do(req *http.Request, wantJSON bool) ([]byte, error) {
	req.Header.Set("User-Agent", staticUA)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}
	// A retired endpoint redirects to the site's page, which would
	// otherwise fail as a JSON syntax error.
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if wantJSON && mediaType != "application/json" {
		return nil, fmt.Errorf("%s answered %s, not JSON", resp.Request.URL, mediaType)
	}
	return io.ReadAll(resp.Body)
}

func (c *client) getJSON(ctx context.Context, path string, query url.Values, out any) error {
	reqURL := c.buylistURL + path
	if len(query) > 0 {
		reqURL += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, http.NoBody)
	if err != nil {
		return err
	}
	data, err := c.do(req, true)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

// siteData is the configuration the buylist's page embeds: the games it
// buys, and the conditions it buys each in.
func (c *client) siteData(ctx context.Context) ([]siteGame, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.buylistURL+"/", http.NoBody)
	if err != nil {
		return nil, err
	}
	page, err := c.do(req, false)
	if err != nil {
		return nil, err
	}
	const open = `<script id="site-data" type="application/json">`
	_, data, found := bytes.Cut(page, []byte(open))
	if found {
		data, _, found = bytes.Cut(data, []byte("</script>"))
	}
	if !found {
		return nil, errors.New("buylist page embeds no site-data")
	}
	var site struct {
		Games []siteGame `json:"games"`
	}
	err = json.Unmarshal(data, &site)
	if err != nil {
		return nil, fmt.Errorf("site-data: %w", err)
	}
	return site.Games, nil
}

// buylistSets lists the sets the buylist files a game's cards under.
func (c *client) buylistSets(ctx context.Context, gameKey string) ([]string, error) {
	var filters struct {
		Sets []string `json:"sets"`
	}
	err := c.getJSON(ctx, "/api/filters", url.Values{"game": {gameKey}}, &filters)
	return filters.Sets, err
}

// buylistSet lists every card the buylist offers on in one set of a game,
// walking its pages until one comes back short.
func (c *client) buylistSet(ctx context.Context, gameKey, set string) ([]buylistCard, error) {
	var cards []buylistCard
	for page := 1; page <= buylistMaxPage; page++ {
		var response buylistPage
		err := c.getJSON(ctx, "/api/cards", url.Values{
			"game": {gameKey},
			"set":  {set},
			"sort": {"name_asc"},
			"page": {strconv.Itoa(page)},
		}, &response)
		if err != nil {
			return cards, fmt.Errorf("page %d: %w", page, err)
		}
		cards = append(cards, response.Cards...)
		if len(response.Cards) < response.PerPage || response.PerPage == 0 {
			return cards, nil
		}
	}
	return cards, fmt.Errorf("set %q runs past page %d", set, buylistMaxPage)
}

// storefrontByID answers the storefront products of the ids given, at most
// 250 of them, keyed by id. A product the storefront does not publish is
// left out.
func (c *client) storefrontByID(ctx context.Context, ids []int64) (map[int64]storefront.Product, error) {
	gids := make([]string, 0, len(ids))
	for _, id := range ids {
		gids = append(gids, productGID+strconv.FormatInt(id, 10))
	}
	found, err := c.store.ByID(ctx, gids)
	if err != nil {
		return nil, err
	}
	products := map[int64]storefront.Product{}
	for _, product := range found {
		id, err := shopifyID(product.ID)
		if err != nil {
			return nil, err
		}
		products[id] = product
	}
	return products, nil
}

// shopifyID reads the number closing a product's global id.
func shopifyID(gid string) (int64, error) {
	id, found := strings.CutPrefix(gid, productGID)
	if !found {
		return 0, fmt.Errorf("%q is not a product id", gid)
	}
	return strconv.ParseInt(id, 10, 64)
}
