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

	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	buylistHost = "https://buylist.401games.ca"
	storefront  = "https://store.401games.ca"
	// The storefront's Storefront API, read without a token: it answers
	// everything but stock counts.
	storefrontGraphQL = storefront + "/api/2025-01/graphql.json"

	staticUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:135.0) Gecko/20100101 Firefox/135.0"

	// The deepest page the buylist serves; past it the last one repeats.
	buylistMaxPage = 1000
	// The most products the storefront serves one query, and the most one
	// request may name.
	storefrontWindow = 25000
	storefrontPage   = 250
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

// shopifyProduct is a storefront product as the Storefront API answers it.
type shopifyProduct struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Handle      string   `json:"handle"`
	ProductType string   `json:"productType"`
	CreatedAt   string   `json:"createdAt"`
	Tags        []string `json:"tags"`
	Variants    struct {
		Nodes []struct {
			ID               string `json:"id"`
			Title            string `json:"title"`
			SKU              string `json:"sku"`
			AvailableForSale bool   `json:"availableForSale"`
			Price            struct {
				Amount float64 `json:"amount,string"`
			} `json:"price"`
		} `json:"nodes"`
	} `json:"variants"`
}

// A single has five conditions at most.
const productFields = `id title handle productType createdAt tags
variants(first: 10) { nodes { id title sku availableForSale price { amount } } }`

const productsQuery = `query($query: String!, $after: String) {
products(first: 250, after: $after, sortKey: CREATED_AT, query: $query) {
pageInfo { hasNextPage endCursor } nodes { ` + productFields + ` } } }`

const nodesQuery = `query($ids: [ID!]!) { nodes(ids: $ids) { ... on Product { ` + productFields + ` } } }`

const productGID = "gid://shopify/Product/"

// client reads 401 Games' buylist site and its Shopify storefront.
type client struct {
	http          *http.Client
	buylistURL    string
	storefrontURL string
}

func newClient() *client {
	return &client{
		// The buylist answers 429 with a Retry-After past a burst, which
		// the retries wait out.
		http:          mtgban.NewHTTPClient(mtgban.WithHTTPRetries(10)),
		buylistURL:    buylistHost,
		storefrontURL: storefrontGraphQL,
	}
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

func (c *client) graphQL(ctx context.Context, query string, variables map[string]any, out any) error {
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.storefrontURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	data, err := c.do(req, true)
	if err != nil {
		return err
	}
	var response struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	err = json.Unmarshal(data, &response)
	if err != nil {
		return err
	}
	if len(response.Errors) > 0 {
		return fmt.Errorf("storefront: %s", response.Errors[0].Message)
	}
	return json.Unmarshal(response.Data, out)
}

// storefrontProducts hands fn every storefront product the search query
// matches, oldest first. One query serves 25,000 products at most, so
// the walk starts a new one from the creation time it reached; the products
// sharing that time are served twice and handed over once.
func (c *client) storefrontProducts(ctx context.Context, query string, fn func(shopifyProduct)) error {
	seen := map[string]bool{}
	since := ""
	for {
		q := query
		if since != "" {
			q += fmt.Sprintf(" AND created_at:>='%s'", since)
		}
		from := since
		served := 0
		var after any
		for {
			var response struct {
				Products struct {
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []shopifyProduct `json:"nodes"`
				} `json:"products"`
			}
			err := c.graphQL(ctx, productsQuery, map[string]any{"query": q, "after": after}, &response)
			if err != nil {
				return err
			}
			products := response.Products
			for _, product := range products.Nodes {
				if !seen[product.ID] {
					seen[product.ID] = true
					fn(product)
				}
				since = product.CreatedAt
			}
			served += len(products.Nodes)
			if !products.PageInfo.HasNextPage {
				return nil
			}
			if served+storefrontPage > storefrontWindow {
				break
			}
			after = products.PageInfo.EndCursor
		}
		if since == from {
			return fmt.Errorf("more than %d products created at %s", storefrontWindow, since)
		}
	}
}

// storefrontByID answers the storefront products of the ids given, at most
// 250 of them, keyed by id. A product the storefront does not publish is
// left out.
func (c *client) storefrontByID(ctx context.Context, ids []int64) (map[int64]shopifyProduct, error) {
	gids := make([]string, 0, len(ids))
	for _, id := range ids {
		gids = append(gids, productGID+strconv.FormatInt(id, 10))
	}
	var response struct {
		Nodes []*shopifyProduct `json:"nodes"`
	}
	err := c.graphQL(ctx, nodesQuery, map[string]any{"ids": gids}, &response)
	if err != nil {
		return nil, err
	}
	products := map[int64]shopifyProduct{}
	for _, product := range response.Nodes {
		if product == nil {
			continue
		}
		id, err := shopifyID(product.ID)
		if err != nil {
			return nil, err
		}
		products[id] = *product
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
