package abugames

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/mtgban/go-mtgban/mtgban"
)

// ABUCard is one card as ABU's catalog describes it.
type ABUCard struct {
	ID        string `json:"id"`
	ProductID string `json:"product_id"`
	// ParentIDs names the plain product a picture card is a copy of.
	ParentIDs    []int64 `json:"parent_id"`
	DisplayTitle string  `json:"display_title"`
	SimpleTitle  string  `json:"simple_title"`

	CompleteDescription string `json:"complete_description"`

	Edition   string `json:"magic_edition_sort"`
	Condition string `json:"condition"`
	Layout    string `json:"layout"`

	Rarity   string   `json:"rarity"`
	Language []string `json:"language"`
	Title    string   `json:"title"`
	Number   string   `json:"card_number"`

	ScryfallIDs   []string `json:"scryfall_id"`
	TCGplayerIDs  []int64  `json:"tcgplayer_id"`
	MultiverseIDs []int64  `json:"multiverseid"`

	Features []string `json:"magic_features"`

	SellPrice       float64 `json:"price"`
	SellQuantity    int     `json:"quantity"`
	SubSellQuantity int     `json:"sub_qty"`
	BuyQuantity     int     `json:"buy_list_quantity"`
	BuyPrice        float64 `json:"buy_price"`
	TradePrice      float64 `json:"trade_price"`
}

// ABUProduct is one listing: a card in a condition, with the price ABU asks
// and the price they pay.
type ABUProduct struct {
	Grouped struct {
		ProductID struct {
			Count  int        `json:"ngroups"`
			Groups []ABUGroup `json:"groups"`
		} `json:"product_id"`
	} `json:"grouped"`
}

// ABUGroup is one product's listings, one for each condition.
type ABUGroup struct {
	GroupValue string `json:"groupValue"`
	Doclist    struct {
		Docs []ABUCard `json:"docs"`
	} `json:"doclist"`
}

// ABUResponse is what the catalog endpoint answers with.
type ABUResponse struct {
	Response struct {
		NumFound      int       `json:"numFound"`
		Start         int       `json:"start"`
		NumFoundExact bool      `json:"numFoundExact"`
		Docs          []ABUCard `json:"docs"`
	} `json:"response"`
}

const (
	maxEntryPerRequest = 1000

	// abuFieldList restricts Solr responses to the fields ABUCard decodes.
	// Without it each doc returns all ~56 stored fields (oracle text, ebay
	// metadata, images, ...), inflating the page payload ~9x.
	abuFieldList = "id,product_id,parent_id,display_title,simple_title,complete_description," +
		"magic_edition_sort,condition,layout,rarity,language,title," +
		"card_number,price,quantity,sub_qty,buy_list_quantity," +
		"buy_price,trade_price,scryfall_id,tcgplayer_id,multiverseid," +
		"magic_features"

	// abuBaseURL keeps every singles walk inside the singles catalog, whatever
	// filter it is given. Solr indents by default, deeper on every group, so
	// an indented page of 1000 groups is 87 MB where the compact one is 2 MB.
	abuBaseURL = `https://data.abugames.com/solr/nodes/select?q=*:*&group=true&group.field=product_id&group.limit=10&start=0&rows=0&wt=json&indent=false&fq=%2Bcategory%3A%22Magic%20the%20Gathering%20Singles%22`

	// id breaks ties between sealed listings sharing a title.
	abuBaseSealedURL = `https://data.abugames.com/solr/nodes/select?q=*:*&fq=%2Bcategory%3A%22Magic%20the%20Gathering%20Sealed%20Product%22%20-offline_item%3Atrue%20OR%20-title%3A%22STORE%22%20OR%20-title%3A%22AUCTION%22%20OR%20-title%3A%22OVERSTOCK%22%20%2Blanguage_magic_sealed_product%3A(%22English%22)&sort=display_title%20asc%2C%20id%20asc&wt=json&indent=false&start=0&rows=0`
)

// ABUClient reads ABU's own catalog API.
type ABUClient struct {
	client        *http.Client
	authorization string
}

// NewABUClient returns a client for the public catalog.
func NewABUClient() *ABUClient {
	abu := ABUClient{}
	abu.client = mtgban.NewHTTPClient(mtgban.WithHTTPWritesOnce())
	return &abu
}

// NewABUClientWithBearer returns a client authenticated as a user, for the
// cart operations the public catalog does not expose.
func NewABUClientWithBearer(token string) *ABUClient {
	abu := NewABUClient()
	abu.authorization = token
	return abu
}

// Get performs a GET carrying whatever credentials the client holds.
func (abu *ABUClient) Get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, err
	}

	if abu.authorization != "" {
		req.Header.Set("Authorization", "Bearer "+abu.authorization)
	}

	return abu.client.Do(req)
}

// Post performs a POST carrying whatever credentials the client holds.
func (abu *ABUClient) Post(ctx context.Context, url, contentType string, reader io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, reader)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", contentType)
	if abu.authorization != "" {
		req.Header.Set("Authorization", "Bearer "+abu.authorization)
	}

	return abu.client.Do(req)
}

func (abu *ABUClient) sendRequest(ctx context.Context, url string) (*ABUProduct, error) {
	resp, err := abu.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var product ABUProduct
	err = json.NewDecoder(resp.Body).Decode(&product)
	if err != nil {
		return nil, err
	}

	return &product, nil
}

func (abu *ABUClient) sendSealedRequest(ctx context.Context, url string) (*ABUResponse, error) {
	resp, err := abu.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var response ABUResponse
	err = json.NewDecoder(resp.Body).Decode(&response)
	if err != nil {
		return nil, err
	}

	return &response, nil
}

// GetTotalItems fetches the number of product groups filter selects.
// group.ngroups (the total group count) is expensive for Solr to compute - a
// full enumeration of all ~213k groups - so it is requested only here, not
// baked into the base URL used for page fetches.
func (abu *ABUClient) GetTotalItems(ctx context.Context, filter string) (int, error) {
	u, err := url.Parse(abuBaseURL)
	if err != nil {
		return 0, err
	}
	q := u.Query()
	q.Add("fq", filter)
	q.Set("group.ngroups", "true")
	u.RawQuery = q.Encode()

	product, err := abu.sendRequest(ctx, u.String())
	if err != nil {
		return 0, err
	}
	return product.Grouped.ProductID.Count, nil
}

// GetTotalSealedItems returns how many sealed items the catalog holds, which
// is what the page walk is sized against.
func (abu *ABUClient) GetTotalSealedItems(ctx context.Context) (int, error) {
	response, err := abu.sendSealedRequest(ctx, abuBaseSealedURL)
	if err != nil {
		return 0, err
	}
	return response.Response.NumFound, nil
}

// GetProduct returns one page of the singles catalog filter selects, the
// products after the product id after, or from the first when it is empty.
func (abu *ABUClient) GetProduct(ctx context.Context, filter, after string) (*ABUProduct, error) {
	u, err := url.Parse(abuBaseURL)
	if err != nil {
		return nil, err
	}

	q := u.Query()
	q.Add("fq", filter)
	if after != "" {
		q.Add("fq", fmt.Sprintf(`product_id:{"%s" TO *]`, after))
	}
	// The walk resumes after a page's last product id, so pages follow that order.
	q.Set("sort", "product_id asc")
	q.Set("rows", fmt.Sprintf("%d", maxEntryPerRequest))
	// fl trims each doc to the fields ABUCard decodes (~9x smaller payload).
	// group.ngroups is deliberately absent from the base URL - only the count
	// path (GetTotalItems) requests it, since per page it would make Solr
	// enumerate all ~213k groups for nothing.
	q.Set("fl", abuFieldList)
	u.RawQuery = q.Encode()

	return abu.sendRequest(ctx, u.String())
}

// GetSealedProduct returns one page of the sealed catalog.
func (abu *ABUClient) GetSealedProduct(ctx context.Context, pageStart int) (*ABUResponse, error) {
	u, err := url.Parse(abuBaseSealedURL)
	if err != nil {
		return nil, err
	}

	q := u.Query()
	q.Set("rows", fmt.Sprintf("%d", maxEntryPerRequest))
	q.Set("start", fmt.Sprintf("%d", pageStart))
	u.RawQuery = q.Encode()

	return abu.sendSealedRequest(ctx, u.String())
}

// CartRequest is one add-to-cart call.
type CartRequest struct {
	ItemID   string `json:"item_id"`
	Quantity int    `json:"quantity"`
	// Ignored on buylist
	Call string `json:"call,omitempty"`
}

// CartResponse is what the cart endpoints answer with.
type CartResponse struct {
	BuyList string `json:"buyList"`
	NqData  struct {
		Maxqty int `json:"maxqty"`
	} `json:"nqData"`
	ConditionRowID int `json:"condition_row_id"`
	Resp           struct {
		Exception any   `json:"exception"`
		Headers   []any `json:"headers"`
		Original  any   `json:"original"`
	} `json:"resp"`

	Message    string `json:"message"`
	Code       string `json:"code"`
	StatusCode int    `json:"status_code"`
}

const (
	abuInventoryAddURL = "https://api.abugames.com/cart/item"
	abuBuylistAddURL   = "https://api.abugames.com/buy-list-cart/item"
)

// SetCartInventory sets how many of a card to buy from ABU.
func (abu *ABUClient) SetCartInventory(ctx context.Context, abuID string, qty int) (*CartResponse, error) {
	return abu.setCart(ctx, abuInventoryAddURL, abuID, qty)
}

// SetCartBuylist sets how many of a card to sell to ABU.
func (abu *ABUClient) SetCartBuylist(ctx context.Context, abuID string, qty int) (*CartResponse, error) {
	return abu.setCart(ctx, abuBuylistAddURL, abuID, qty)
}

func (abu *ABUClient) setCart(ctx context.Context, link, abuID string, qty int) (*CartResponse, error) {
	payload := CartRequest{
		ItemID:   abuID,
		Quantity: qty,
		Call:     "add",
	}

	reqBody, err := json.Marshal(&payload)
	if err != nil {
		return nil, err
	}

	resp, err := abu.Post(ctx, link, "application/json", bytes.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var response CartResponse
	err = json.NewDecoder(resp.Body).Decode(&response)
	if err != nil {
		return nil, err
	}

	if len(response.Message) > 0 {
		return nil, errors.New(response.Message)
	}

	return &response, nil
}
