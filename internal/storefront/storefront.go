// Package storefront walks a Shopify shop's products through its Storefront API.
package storefront

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// Every storefront answers the Storefront API without a token: anything
	// but stock counts.
	graphQLPath = "/api/2025-01/graphql.json"

	// The most products a storefront serves one query.
	searchWindow = 25000

	// pagePause is how long a walk waits between two pages unless told
	// otherwise.
	pagePause = time.Second

	// A storefront refuses a query in an answer of status 200, which the
	// HTTP retries take for a good one: "Throttled".
	refusalTries = 5
	refusalPause = 5 * time.Second
)

// PageSize is the products asked for at once, the most Shopify allows.
const PageSize = 250

// Product is one product as the Storefront API answers it.
type Product struct {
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
		// PageInfo says whether the product has more variants than the query asks for.
		PageInfo struct {
			HasNextPage bool `json:"hasNextPage"`
		} `json:"pageInfo"`
		Nodes []Variant `json:"nodes"`
	} `json:"variants"`
}

// Variant is one of the copies a product is sold in, a grade and finish mostly.
type Variant struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	SKU              string `json:"sku"`
	AvailableForSale bool   `json:"availableForSale"`
	Price            struct {
		Amount       float64 `json:"amount,string"`
		CurrencyCode string  `json:"currencyCode"`
	} `json:"price"`
}

const productFields = `id title handle vendor productType createdAt tags featuredImage { url }
variants(first: 50) { pageInfo { hasNextPage } nodes { id title sku availableForSale price { amount currencyCode } } }`

// Both queries take the context at the verb, see Client.context.
const productsQuery = `query($query: String!, $first: Int!, $after: String)%s {
products(first: $first, after: $after, sortKey: CREATED_AT, query: $query) {
pageInfo { hasNextPage endCursor }
nodes { ` + productFields + ` } } }`

const nodesQuery = `query($ids: [ID!]!)%s { nodes(ids: $ids) { ... on Product { ` + productFields + ` } } }`

// Client reads one storefront.
type Client struct {
	http *http.Client
	url  string

	// PagePause is how long Products waits between two pages.
	PagePause time.Duration

	// Country is the code of the country to ask as a buyer from ("CA"). A shop
	// asked from none counts copies it does not sell online as available.
	Country string

	// refusalPause grows by itself with each refusal.
	refusalPause time.Duration
}

// New returns a client of the shop at baseURL going out through httpClient.
func New(httpClient *http.Client, baseURL string) *Client {
	return &Client{http: httpClient, url: baseURL + graphQLPath, PagePause: pagePause, refusalPause: refusalPause}
}

// context is the directive naming the buyer's country, if there is one.
func (c *Client) context() string {
	if c.Country == "" {
		return ""
	}
	return " @inContext(country: " + c.Country + ")"
}

// errRefused marks a query the storefront answered with an error.
var errRefused = errors.New("query refused")

// errCutShort is an answer whose connection dropped before its end.
var errCutShort = errors.New("answer cut short")

// graphQL runs a query, again after a pause where the storefront refuses it or
// its answer is cut short.
func (c *Client) graphQL(ctx context.Context, query string, variables map[string]any, out any) error {
	for try := 1; ; try++ {
		err := c.ask(ctx, query, variables, out)
		again := errors.Is(err, errRefused) || errors.Is(err, errCutShort)
		if !again || try == refusalTries {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(try) * c.refusalPause):
		}
	}
}

func (c *Client) ask(ctx context.Context, query string, variables map[string]any, out any) error {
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
	answer, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("%w: %w", errCutShort, err)
	}
	err = json.Unmarshal(answer, &response)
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
		Nodes []Product `json:"nodes"`
	} `json:"products"`
}

// Products hands fn every product the search matches, oldest first. A query
// serves searchWindow products at most, so the walk starts a new one from
// the creation time it reached; products sharing that time are served twice
// and handed over once.
func (c *Client) Products(ctx context.Context, search string, fn func(Product)) error {
	products := fmt.Sprintf(productsQuery, c.context())
	seen := map[string]bool{}
	since := ""
	for {
		query := search
		if since != "" {
			if query != "" {
				query += " AND "
			}
			query += fmt.Sprintf("created_at:>='%s'", since)
		}
		from := since
		var after any
		for served := 0; served+PageSize <= searchWindow; {
			var page productPage
			err := c.graphQL(ctx, products, map[string]any{"query": query, "first": PageSize, "after": after}, &page)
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
			case <-time.After(c.PagePause):
			}
		}
		if since == from {
			return fmt.Errorf("more than %d products created at %s", searchWindow, since)
		}
	}
}

// ByID returns the products of the global ids given, at most PageSize of them.
// One the shop does not publish is left out.
func (c *Client) ByID(ctx context.Context, ids []string) ([]Product, error) {
	var response struct {
		Nodes []*Product `json:"nodes"`
	}
	err := c.graphQL(ctx, fmt.Sprintf(nodesQuery, c.context()), map[string]any{"ids": ids}, &response)
	if err != nil {
		return nil, err
	}
	var products []Product
	for _, p := range response.Nodes {
		if p != nil {
			products = append(products, *p)
		}
	}
	return products, nil
}
