package tcgplayer

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type cartTransport struct {
	status   int
	answer   string
	requests []string
}

func (c *cartTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	c.requests = append(c.requests, req.Method+" "+req.URL.Path+" "+string(body))
	return &http.Response{StatusCode: c.status, Body: io.NopCloser(strings.NewReader(c.answer)), Header: http.Header{}, Request: req}, nil
}

func TestCartItems(t *testing.T) {
	transport := &cartTransport{status: http.StatusOK, answer: `{"errors":[],"results":[{"cartItems":[{"status":"CAPI-0","cartItemId":88,"sku":15955,"quantity":3,"resultingQuantity":3,"sellerQuantityAvailable":4,"savedPrice":0.88,"currentPrice":0.88,"sellerId":1,"sellerKey":"abc","isDirect":true}]}]}`}
	cart := &TCGAutoClient{client: &http.Client{Transport: transport}, cartID: "key"}

	items, err := cart.CartItems(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := TCGCartItem{ID: 88, SKU: 15955, SellerKey: "abc", Quantity: 3, CurrentPrice: 0.88, IsDirect: true}
	if len(items) != 1 || items[0] != want {
		t.Errorf("got %+v, want %+v", items, want)
	}

	transport.answer = `{"results":[]}`
	_, err = cart.CartItems(t.Context())
	if err == nil {
		t.Error("an answer with no cart was read as an empty one")
	}
}

func TestSetItemQuantity(t *testing.T) {
	for _, tt := range []struct {
		qty  int
		want string
	}{
		{1, `POST /v1/cart/key/item/88/update {"channelId":0,"requestedQuantity":1}`},
		{0, `DELETE /v1/cart/key/item/88 `},
	} {
		transport := &cartTransport{status: http.StatusOK}
		cart := &TCGAutoClient{client: &http.Client{Transport: transport}, cartID: "key"}
		err := cart.SetItemQuantity(t.Context(), 88, tt.qty)
		if err != nil {
			t.Error(err)
		}
		if len(transport.requests) != 1 || transport.requests[0] != tt.want {
			t.Errorf("quantity %d sent %q, want %q", tt.qty, transport.requests, tt.want)
		}

		transport.status = http.StatusUnprocessableEntity
		err = cart.SetItemQuantity(t.Context(), 88, tt.qty)
		if err == nil {
			t.Errorf("quantity %d: a refused change passed", tt.qty)
		}
	}
}
