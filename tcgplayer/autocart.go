package tcgplayer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	tcgAdd2CartURL    = "https://mpgateway.tcgplayer.com/v1/cart/%s/item/add"
	tcgCartItemsURL   = "https://mpgateway.tcgplayer.com/v1/cart/%s/validatecart?validateForCheckout=false&countryCode=US"
	tcgCartItemURL    = "https://mpgateway.tcgplayer.com/v1/cart/%s/item/%d"
	tcgUpdateCartItem = tcgCartItemURL + "/update"
)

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

// TCGAutocartResponse is what the cart endpoint answers with. CurrentPrice is
// the price of one copy, and ItemQuantityInCart counts the copies the cart held
// before the call too.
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

// TCGCartItem is one line of a cart: the copies of a sku from one seller.
type TCGCartItem struct {
	ID           int     `json:"cartItemId"`
	SKU          int     `json:"sku"`
	SellerKey    string  `json:"sellerKey"`
	Quantity     int     `json:"quantity"`
	CurrentPrice float64 `json:"currentPrice"`
	IsDirect     bool    `json:"isDirect"`
}

// CartItems lists what the cart holds.
func (tcg *TCGAutoClient) CartItems(ctx context.Context) ([]TCGCartItem, error) {
	resp, err := tcg.do(ctx, http.MethodPost, fmt.Sprintf(tcgCartItemsURL, tcg.cartID), nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var response struct {
		Results []struct {
			CartItems []TCGCartItem `json:"cartItems"`
		} `json:"results"`
	}
	err = json.NewDecoder(resp.Body).Decode(&response)
	if err != nil {
		return nil, fmt.Errorf("cart items: unmarshal error: %w", err)
	}
	if len(response.Results) == 0 {
		return nil, errors.New("cart items: empty results")
	}
	return response.Results[0].CartItems, nil
}

// SetItemQuantity sets how many copies a cart line holds, by the ID CartItems
// lists it under. Zero removes the line.
func (tcg *TCGAutoClient) SetItemQuantity(ctx context.Context, itemID, qty int) error {
	method, link := http.MethodDelete, fmt.Sprintf(tcgCartItemURL, tcg.cartID, itemID)
	var payload []byte
	if qty > 0 {
		method, link = http.MethodPost, fmt.Sprintf(tcgUpdateCartItem, tcg.cartID, itemID)
		var err error
		payload, err = json.Marshal(map[string]int{"requestedQuantity": qty, "channelId": 0})
		if err != nil {
			return err
		}
	}

	resp, err := tcg.do(ctx, method, link, payload)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// do sends a cart request and refuses an answer outside the 2xx range.
func (tcg *TCGAutoClient) do(ctx context.Context, method, link string, payload []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, link, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := tcg.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		resp.Body.Close()
		return nil, fmt.Errorf("cart status %d", resp.StatusCode)
	}
	return resp, nil
}
