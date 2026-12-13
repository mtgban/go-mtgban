package tcgplayer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/mtgban/go-mtgban/mtgban"
)

const tcgAdd2CartURL = "https://mpgateway.tcgplayer.com/v1/cart/%s/item/add"

// TCGAutoClient adds products to a cart on the user's behalf.
type TCGAutoClient struct {
	client *http.Client
	cartID string
}

// NewTCGAutoClient returns a cart client for the cart key given.
func NewTCGAutoClient(cartID string) *TCGAutoClient {
	tcg := TCGAutoClient{}
	tcg.client = mtgban.NewHTTPClient(mtgban.WithHTTPWritesOnce())
	tcg.cartID = cartID
	return &tcg
}

// TCGAutocartRequest is one add-to-cart call.
type TCGAutocartRequest struct {
	SKU               int    `json:"sku"`
	SellerKey         string `json:"sellerKey"`
	ChannelID         int    `json:"channelId"`
	RequestedQuantity int    `json:"requestedQuantity"`
	Price             int    `json:"price"`
	IsDirect          bool   `json:"isDirect"`
}

// TCGAutocartResponse is what the cart endpoint answers with.
type TCGAutocartResponse struct {
	Errors []struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
	Results []struct {
		IsDirect                bool    `json:"isDirect"`
		SellerQuantityAvailable int     `json:"sellerQuantityAvailable"`
		ItemQuantityInCart      int     `json:"itemQuantityInCart"`
		CurrentPrice            float64 `json:"currentPrice"`
		Status                  int     `json:"status"`
	}
}

// AddProductToCart puts a quantity of one seller's sku into the cart.
func (tcg *TCGAutoClient) AddProductToCart(ctx context.Context, sellerKey string, skuID, qty int, isDirect bool) (*TCGAutocartResponse, error) {
	var params TCGAutocartRequest
	params.SKU = skuID
	params.SellerKey = sellerKey
	params.RequestedQuantity = qty
	params.IsDirect = isDirect

	payload, err := json.Marshal(&params)
	if err != nil {
		return nil, err
	}

	link := fmt.Sprintf(tcgAdd2CartURL, tcg.cartID)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, link, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := tcg.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var response TCGAutocartResponse
	err = json.NewDecoder(resp.Body).Decode(&response)
	if err != nil {
		return nil, fmt.Errorf("add to cart status %d: unmarshal error: %w", resp.StatusCode, err)
	}
	if len(response.Errors) > 0 {
		return nil, fmt.Errorf("%s: %s", response.Errors[0].Code, response.Errors[0].Message)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("add to cart status %d", resp.StatusCode)
	}

	return &response, nil
}
