// Package magicstronghold scrapes magicstronghold.com, singles and sealed
// product, and what it pays for both.
package magicstronghold

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	storeHost = "www.magicstronghold.com"
	storeURL  = "https://" + storeHost
	apiURL    = "https://api.conductcommerce.com/v1/"

	// categoryPause is how long a walk waits between two categories.
	categoryPause = time.Second

	// reloads is how many more times a refused category is asked for.
	reloads = 3
)

// skippedRE matches the categories of slabs, of single copies sold by their
// scan, of cards in other languages, and of art cards.
var skippedRE = regexp.MustCompile(`Graded|\bScan|Non English|\bArt Series\b`)

var errRefused = errors.New("refused by the store")

// category is a set, as the shop files them.
type category struct {
	Name string `json:"uniqueDisplayName"`
}

// product is one printing in one finish, in every grade.
type product struct {
	ID       int       `json:"inventoryID"`
	Category string    `json:"categoryUniqueDisplayName"`
	Name     string    `json:"inventoryName"`
	Image    string    `json:"image"`
	Variants []variant `json:"variants"`

	InStorePickupOnly int `json:"inStorePickupOnly"`

	// BuyPrice is the cash one for an NM copy, or for a thousand with BuyCPM.
	BuyPrice float64 `json:"buyPrice"`
	// BuyLimit is how many copies the shop still wants, 0 where it says none.
	BuyLimit int `json:"buyTargetRemaining"`
	// IsBulk is a card bought at the flat rate of its rarity.
	IsBulk int `json:"isBulk"`
	BuyCPM int `json:"buyCPM"`

	Fields struct {
		Finish   string `json:"Finish"`
		Language string `json:"Language"`
	} `json:"filterFields"`
}

type variant struct {
	ID       int     `json:"id"`
	Grade    string  `json:"name"`
	Price    float64 `json:"price"`
	Quantity int     `json:"quantity"`
}

// sells reports whether a copy can be bought online.
func (p *product) sells() bool {
	if p.InStorePickupOnly != 0 {
		return false
	}
	for _, v := range p.Variants {
		if v.Quantity > 0 {
			return true
		}
	}
	return false
}

// buys reports whether the shop has a price of its own for the card. Bulk has
// the flat rate of its rarity, and no store credit bonus.
func (p *product) buys() bool {
	return p.BuyPrice > 0 && p.IsBulk == 0 && p.BuyCPM == 0
}

func (p *product) url() string {
	return storeURL + "/store/item/" + strconv.Itoa(p.ID)
}

type client struct {
	http  *http.Client
	url   string
	pause time.Duration
}

func newClient(logCallback mtgban.LogCallbackFunc) *client {
	return &client{
		http:  mtgban.NewHTTPClient(mtgban.WithHTTPLogCallback(logCallback)),
		url:   apiURL,
		pause: categoryPause,
	}
}

func (c *client) sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// call asks the store's API for something, and reads the answer into result.
func (c *client) call(ctx context.Context, name string, query map[string]string, result any) error {
	body := map[string]string{"host": storeHost}
	for key, value := range query {
		body[key] = value
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+name, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "text/plain")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %s", resp.Status)
	}
	answer := struct {
		Success bool            `json:"success"`
		Errors  json.RawMessage `json:"errors"`
		Result  json.RawMessage `json:"result"`
	}{}
	err = json.NewDecoder(resp.Body).Decode(&answer)
	if err != nil {
		return err
	}
	if !answer.Success || len(answer.Result) == 0 || string(answer.Result) == "null" {
		return fmt.Errorf("%w: %s", errRefused, answer.Errors)
	}
	return json.Unmarshal(answer.Result, result)
}

// categories lists the sets of one game.
func (c *client) categories(ctx context.Context, game int) ([]category, error) {
	var settings struct {
		Games []struct {
			ID         int        `json:"id"`
			Categories []category `json:"categories"`
		} `json:"categories"`
	}
	err := c.call(ctx, "getStoreSettings", nil, &settings)
	if err != nil {
		return nil, err
	}
	for _, g := range settings.Games {
		if g.ID == game && len(g.Categories) > 0 {
			return g.Categories, nil
		}
	}
	return nil, fmt.Errorf("no categories for game %d", game)
}

func (c *client) listings(ctx context.Context, game int, name string) ([]product, error) {
	var result struct {
		Listings *[]product `json:"listings"`
	}
	query := map[string]string{"category": name, "productTypeID": strconv.Itoa(game)}
	var err error
	for attempt := 0; attempt <= reloads; attempt++ {
		if attempt > 0 {
			sleepErr := c.sleep(ctx, c.pause*time.Duration(5*attempt))
			if sleepErr != nil {
				return nil, sleepErr
			}
		}
		err = c.call(ctx, "getProductListings", query, &result)
		if err == nil && result.Listings == nil {
			err = errors.New("no list of products")
		}
		if err == nil {
			return *result.Listings, nil
		}
		if ctx.Err() != nil {
			return nil, err
		}
	}
	return nil, err
}

// products hands fn every listing of a game. A listing filed in two sets is
// handed over once.
func (c *client) products(ctx context.Context, game int, fn func(*product)) error {
	categories, err := c.categories(ctx, game)
	if err != nil {
		return err
	}
	seen := map[int]bool{}
	for _, category := range categories {
		if skippedRE.MatchString(category.Name) {
			continue
		}
		err := c.sleep(ctx, c.pause)
		if err != nil {
			return err
		}
		products, err := c.listings(ctx, game, category.Name)
		if err != nil {
			return fmt.Errorf("%s: %w", category.Name, err)
		}
		for i := range products {
			if !seen[products[i].ID] {
				seen[products[i].ID] = true
				fn(&products[i])
			}
		}
	}
	return nil
}
