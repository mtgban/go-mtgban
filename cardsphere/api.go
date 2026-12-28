package cardsphere

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"time"

	"github.com/mtgban/go-mtgban/mtgban"

	"github.com/hashicorp/go-retryablehttp"
)

// rememberCookie is the site's long-lived login. The server answers it with a
// fresh short-lived session cookie, which the client's jar then carries.
const rememberCookie = "cardsphere-remember-5"

// ErrNotAuthenticated is what a request answers when the site sends it to the
// login page: the remember cookie is expired, revoked or missing.
var ErrNotAuthenticated = errors.New("not authenticated: the " + rememberCookie + " cookie is expired or missing")

// Client reads the Cardsphere API.
type Client struct {
	client *http.Client
}

// NewClient returns a client logged in with the value of the site's
// cardsphere-remember-5 cookie.
func NewClient(remember string) *Client {
	cs := Client{}
	// The api is very sensitive to multiple concurrent requests,
	// This backoff strategy lets the system chill out a bit before retrying
	cs.client = mtgban.NewHTTPClient(
		mtgban.WithHTTPBackoff(retryablehttp.LinearJitterBackoff),
		mtgban.WithHTTPRetryWait(2*time.Second, 10*time.Second),
		mtgban.WithHTTPRetries(20),
		// A refused login is a redirect to an HTML page
		mtgban.WithHTTPCheckRedirect(func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}),
	)

	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(csURL)
	jar.SetCookies(u, []*http.Cookie{{
		Name:   rememberCookie,
		Value:  remember,
		Path:   "/",
		Secure: true,
	}})

	cs.client.Jar = jar
	return &cs
}

// OfferList is one page of standing offers.
type OfferList struct {
	WantID      int     `json:"wantId"`
	MinOffer    int     `json:"minOffer"`
	MaxOffer    int     `json:"maxOffer"`
	MinIndex    int     `json:"minIndex"`
	MaxIndex    int     `json:"maxIndex"`
	MinEff      int     `json:"minEff"`
	MaxEff      int     `json:"maxEff"`
	MinRelEff   float64 `json:"minRelEff"`
	MaxRelEff   float64 `json:"maxRelEff"`
	MasterID    int     `json:"masterId"`
	Image       string  `json:"image"`
	UserID      int     `json:"userId"`
	UserDisplay string  `json:"userDisplay"`
	Country     string  `json:"country"`
	CountryName string  `json:"countryName"`
	Balance     int     `json:"balance"`
	CardName    string  `json:"cardName"`
	Kind        string  `json:"kind"`
	Sets        []struct {
		Code   string `json:"code"`
		Name   string `json:"name"`
		Rarity string `json:"rarity"`
	} `json:"sets"`
	Languages  []string `json:"languages"`
	Conditions []int    `json:"conditions"`
	Finishes   []string `json:"finishes"`
	Quantity   int      `json:"quantity"`
}

const csURL = "https://www.cardsphere.com/rest/v1/offers?offset=0&order=minrel&absge=50&country=USMIL,UM,US,CA&kind=S&language=EN"

// GetOfferList returns one page of offers, starting at the given offset.
func (cs *Client) GetOfferList(ctx context.Context, offset int) ([]OfferList, error) {
	u, err := url.Parse(csURL)
	if err != nil {
		return nil, err
	}
	v := u.Query()
	v.Set("offset", fmt.Sprint(offset))
	u.RawQuery = v.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), http.NoBody)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "curl/8.6.0")

	resp, err := cs.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, ErrNotAuthenticated
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}

	var pricelist []OfferList
	err = json.NewDecoder(resp.Body).Decode(&pricelist)
	if err != nil {
		return nil, err
	}

	return pricelist, nil
}
