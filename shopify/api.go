// Package shopify scrapes the card shops selling on Shopify, one table row each.
package shopify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	// Every storefront answers the Storefront API without a token: anything
	// but stock counts.
	graphQLPath = "/api/2025-01/graphql.json"

	// The most products a storefront serves one query.
	searchWindow = 25000

	// pagePause is how long a walk waits between two pages.
	pagePause = time.Second

	// A storefront refuses a query in an answer of status 200, which the
	// HTTP retries take for a good one: "Throttled".
	refusalTries = 5
	refusalPause = 5 * time.Second
)

// pageSize is the products asked for at once, the most Shopify allows.
const pageSize = 250

// product is one product as the Storefront API answers it.
type product struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Handle      string   `json:"handle"`
	Vendor      string   `json:"vendor"`
	ProductType string   `json:"productType"`
	CreatedAt   string   `json:"createdAt"`
	Tags        []string `json:"tags"`
	Image       struct {
		URL string `json:"url"`
	} `json:"featuredImage"`
	Variants struct {
		Nodes []variant `json:"nodes"`
	} `json:"variants"`
}

// variant is one grade and finish of a product.
type variant struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	SKU              string `json:"sku"`
	AvailableForSale bool   `json:"availableForSale"`
	Price            struct {
		Amount       float64 `json:"amount,string"`
		CurrencyCode string  `json:"currencyCode"`
	} `json:"price"`
}

const productsQuery = `query($query: String!, $first: Int!, $after: String) {
products(first: $first, after: $after, sortKey: CREATED_AT, query: $query) {
pageInfo { hasNextPage endCursor }
nodes { id title handle vendor productType createdAt tags featuredImage { url }
variants(first: 50) { nodes { id title sku availableForSale price { amount currencyCode } } } } } }`

// client reads one storefront.
type client struct {
	http *http.Client
	url  string

	// refusalPause grows by itself with each refusal.
	refusalPause time.Duration
}

func newClient(baseURL string) *client {
	return &client{
		http: mtgban.NewHTTPClient(
			mtgban.WithHTTPHeaderTimeout(30*time.Second),
			mtgban.WithHTTPTimeout(time.Minute),
		),
		url:          baseURL + graphQLPath,
		refusalPause: refusalPause,
	}
}

// errRefused marks a query the storefront answered with an error.
var errRefused = errors.New("query refused")

// graphQL runs a query, again after a pause where the storefront refuses it.
func (c *client) graphQL(ctx context.Context, query string, variables map[string]any, out any) error {
	for try := 1; ; try++ {
		err := c.ask(ctx, query, variables, out)
		if !errors.Is(err, errRefused) || try == refusalTries {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(try) * c.refusalPause):
		}
	}
}

func (c *client) ask(ctx context.Context, query string, variables map[string]any, out any) error {
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %s", resp.Status)
	}
	var response struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	err = json.NewDecoder(resp.Body).Decode(&response)
	if err != nil {
		return err
	}
	if len(response.Errors) > 0 {
		message, _, _ := strings.Cut(response.Errors[0].Message, "\n")
		return fmt.Errorf("%w: %s", errRefused, message)
	}
	return json.Unmarshal(response.Data, out)
}

type productPage struct {
	Products struct {
		PageInfo struct {
			HasNextPage bool   `json:"hasNextPage"`
			EndCursor   string `json:"endCursor"`
		} `json:"pageInfo"`
		Nodes []product `json:"nodes"`
	} `json:"products"`
}

// products hands fn every product the search matches, oldest first. A query
// serves searchWindow products at most, so the walk starts a new one from
// the creation time it reached; products sharing that time are served twice
// and handed over once.
func (c *client) products(ctx context.Context, search string, fn func(product)) error {
	seen := map[string]bool{}
	since := ""
	for {
		query := search
		if since != "" {
			query += fmt.Sprintf(" AND created_at:>='%s'", since)
		}
		from := since
		var after any
		for served := 0; served+pageSize <= searchWindow; {
			var page productPage
			err := c.graphQL(ctx, productsQuery, map[string]any{"query": query, "first": pageSize, "after": after}, &page)
			if err != nil {
				return fmt.Errorf("after %d products: %w", len(seen), err)
			}
			for _, p := range page.Products.Nodes {
				if !seen[p.ID] {
					seen[p.ID] = true
					fn(p)
				}
				since = p.CreatedAt
			}
			if !page.Products.PageInfo.HasNextPage {
				return nil
			}
			served += len(page.Products.Nodes)
			after = page.Products.PageInfo.EndCursor

			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(pagePause):
			}
		}
		if since == from {
			return fmt.Errorf("more than %d products created at %s", searchWindow, since)
		}
	}
}
