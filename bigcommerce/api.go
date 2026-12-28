// Package bigcommerce scrapes the card shops selling on BigCommerce, one table
// row each.
package bigcommerce

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	graphQLPath = "/graphql"

	// pageSize is the products asked for at once, the most BigCommerce
	// allows.
	pageSize = 50

	// pagePause is how long a walk waits between two pages.
	pagePause = time.Second

	// A storefront refuses a query in an answer of status 200, which the
	// HTTP retries take for a good one.
	refusalTries = 5
	refusalPause = 5 * time.Second
)

// product is one product as the storefront answers it.
type product struct {
	ID           int    `json:"entityId"`
	Name         string `json:"name"`
	SKU          string `json:"sku"`
	Path         string `json:"path"`
	CustomFields struct {
		Edges []struct {
			Node struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"node"`
		} `json:"edges"`
	} `json:"customFields"`
	Variants struct {
		Edges []struct {
			Node variant `json:"node"`
		} `json:"edges"`
	} `json:"variants"`
}

// variant is one grade of a product.
type variant struct {
	ID     int `json:"entityId"`
	Prices *struct {
		Price struct {
			Value float64 `json:"value"`
		} `json:"price"`
	} `json:"prices"`
	Inventory *struct {
		IsInStock  bool `json:"isInStock"`
		Aggregated *struct {
			AvailableToSell int `json:"availableToSell"`
		} `json:"aggregated"`
	} `json:"inventory"`
	Options struct {
		Edges []struct {
			Node struct {
				Values struct {
					Edges []struct {
						Node struct {
							Label string `json:"label"`
						} `json:"node"`
					} `json:"edges"`
				} `json:"values"`
			} `json:"node"`
		} `json:"edges"`
	} `json:"options"`
}

// field reads one of the fields a shop describes a product with.
func (p product) field(name string) string {
	for _, edge := range p.CustomFields.Edges {
		if edge.Node.Name == name {
			return edge.Node.Value
		}
	}
	return ""
}

// price is what a variant sells for, zero where the shop does not say.
func (v variant) price() float64 {
	if v.Prices == nil {
		return 0
	}
	return v.Prices.Price.Value
}

// stock is how many copies of a variant are for sale.
func (v variant) stock() int {
	if v.Inventory == nil || !v.Inventory.IsInStock || v.Inventory.Aggregated == nil {
		return 0
	}
	return v.Inventory.Aggregated.AvailableToSell
}

// grade is the option a variant is told by.
func (v variant) grade() string {
	for _, option := range v.Options.Edges {
		for _, value := range option.Node.Values.Edges {
			return value.Node.Label
		}
	}
	return ""
}

const productsQuery = `query($id: Int!, $first: Int!, $after: String, $currency: currencyCode!) {
site { category(entityId: $id) { products(first: $first, after: $after, hideOutOfStock: true) {
pageInfo { hasNextPage endCursor }
edges { node { entityId name sku path
customFields(first: 20) { edges { node { name value } } }
variants(first: 25) { edges { node { entityId
prices(currencyCode: $currency, includeTax: true) { price { value } }
inventory { isInStock aggregated { availableToSell } }
options(first: 1) { edges { node { values(first: 1) { edges { node { label } } } } } } } } } } } } } } }`

// tokenRE finds the token a storefront hands every visitor to query it with.
var tokenRE = regexp.MustCompile(`eyJ[\w-]+\.eyJ[\w-]+\.[\w-]+`)

var (
	errToken   = errors.New("token not taken")
	errRefused = errors.New("query refused")
	// errCutShort is an answer whose connection dropped before its end.
	errCutShort = errors.New("answer cut short")
)

// client reads one storefront.
type client struct {
	http     *http.Client
	url      string
	currency string
	pause    time.Duration
	// refusal is the wait after a first refused or cut short query; each next
	// is longer.
	refusal time.Duration

	token string
}

func newClient(baseURL, currency string) *client {
	return &client{
		http: mtgban.NewHTTPClient(
			mtgban.WithHTTPHeaderTimeout(30*time.Second),
			mtgban.WithHTTPTimeout(time.Minute),
		),
		url:      baseURL,
		currency: currency,
		pause:    pagePause,
		refusal:  refusalPause,
	}
}

// login reads the storefront's token off its home page.
func (c *client) login(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+"/", http.NoBody)
	if err != nil {
		return err
	}
	body, err := c.do(req)
	if err != nil {
		return err
	}
	c.token = string(tokenRE.Find(body))
	if c.token == "" {
		return errors.New("no storefront token on the home page")
	}
	return nil
}

func (c *client) do(req *http.Request) ([]byte, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errCutShort, err)
	}
	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("unexpected status %s", resp.Status)
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			err = fmt.Errorf("%w: %w", errToken, err)
		}
		return nil, err
	}
	return body, nil
}

// productPage is one page of a category.
type productPage struct {
	PageInfo struct {
		HasNextPage bool   `json:"hasNextPage"`
		EndCursor   string `json:"endCursor"`
	} `json:"pageInfo"`
	Edges []struct {
		Node product `json:"node"`
	} `json:"edges"`
}

// page asks for the products of a category after a cursor, the first ones
// where it is empty.
func (c *client) page(ctx context.Context, category int, after string) (*productPage, error) {
	variables := map[string]any{"id": category, "first": pageSize, "currency": c.currency}
	if after != "" {
		variables["after"] = after
	}
	payload, err := json.Marshal(map[string]any{"query": productsQuery, "variables": variables})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+graphQLPath, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	body, err := c.do(req)
	if err != nil {
		return nil, err
	}

	var response struct {
		Data struct {
			Site struct {
				Category *struct {
					Products productPage `json:"products"`
				} `json:"category"`
			} `json:"site"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	err = json.Unmarshal(body, &response)
	if err != nil {
		return nil, err
	}
	if len(response.Errors) > 0 {
		return nil, fmt.Errorf("%w: %s", errRefused, response.Errors[0].Message)
	}
	if response.Data.Site.Category == nil {
		return nil, fmt.Errorf("no category %d", category)
	}
	return &response.Data.Site.Category.Products, nil
}

// steadyPage is page, asked again where the token has run out on the way, for
// one off the home page anew, or where the storefront refuses the query or its
// answer is cut short.
func (c *client) steadyPage(ctx context.Context, category int, after string) (*productPage, error) {
	renewed := false
	for try := 1; ; try++ {
		page, err := c.page(ctx, category, after)
		again := errors.Is(err, errRefused) || errors.Is(err, errCutShort)
		switch {
		case errors.Is(err, errToken) && !renewed:
			renewed = true
			err = c.login(ctx)
			if err != nil {
				return nil, err
			}
		case again && try < refusalTries:
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(c.refusal * time.Duration(try)):
			}
		default:
			return page, err
		}
	}
}

// products calls fn on every product a category and those below it have in
// stock.
func (c *client) products(ctx context.Context, category int, fn func(product)) error {
	err := c.login(ctx)
	if err != nil {
		return err
	}
	after := ""
	for {
		page, err := c.steadyPage(ctx, category, after)
		if err != nil {
			return err
		}
		for _, edge := range page.Edges {
			fn(edge.Node)
		}
		if !page.PageInfo.HasNextPage {
			return nil
		}
		if page.PageInfo.EndCursor == "" || page.PageInfo.EndCursor == after {
			return fmt.Errorf("category %d does not move past %q", category, after)
		}
		after = page.PageInfo.EndCursor
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.pause):
		}
	}
}
