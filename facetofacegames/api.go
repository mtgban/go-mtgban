package facetofacegames

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/mtgban/go-mtgban/mtgban"
)

// pricesURL is the export endpoint, documented at
// https://cards.f2f-tools.com/api-docs.
const pricesURL = "https://velox-api.f2f-tools.com/prices"

// The keys the export files each game under. Sealed product of every game
// is one export of its own.
const (
	GameMagic     = "mtg"
	GamePokemon   = "pokemon"
	GameLorcana   = "lorcana"
	GameRiftbound = "riftbound"
	GameYuGiOh    = "yugioh"
	GameSealed    = "sealed"
)

// Row is one card, in one finish and condition, or one sealed product. Prices
// are in Canadian dollars, and 0 is a price the store does not quote.
type Row struct {
	DisplayTitle string  `json:"display_title"`
	CardName     string  `json:"card_name"`
	Finish       string  `json:"finish"`
	Condition    string  `json:"condition"`
	Buy          float64 `json:"f2f_buy"`
	Sell         float64 `json:"f2f_sell"`
	Qty          int     `json:"qty"`
	ShopifyURL   string  `json:"shopify_url"`
	TCGplayerID  string  `json:"tcg_player_id"`
	ScryfallID   string  `json:"scryfall_id"`
	CardmarketID string  `json:"mkm_id"`
	SetName      string  `json:"set_name"`
	SetCode      string  `json:"set_code"`
	Number       string  `json:"collector_number"`

	// Name and Game are a sealed product's, in place of the card fields.
	Name string `json:"name"`
	Game string `json:"game"`
}

// Client reads the price export with one partner key.
type Client struct {
	key    string
	client *http.Client
}

// NewClient returns a client authenticating with key.
func NewClient(key string) *Client {
	return &Client{key: key, client: mtgban.NewHTTPClient()}
}

// Prices downloads the whole export of one game, one of the Game* keys.
func (c *Client) Prices(ctx context.Context, game string) ([]Row, error) {
	q := url.Values{}
	q.Set("game", game)
	q.Set("format", "ndjson")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pricesURL+"?"+q.Encode(), http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s export: %s", game, resp.Status)
	}

	// A transfer cut short is a dropped connection, never a short export
	// to keep.
	var rows []Row
	dec := json.NewDecoder(resp.Body)
	for {
		var row Row
		err := dec.Decode(&row)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s export: %w", game, err)
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%s export is empty", game)
	}
	return rows, nil
}
