package cardsphere

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

type siteFunc func(*http.Request) *http.Response

func (f siteFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	resp := f(req)
	resp.Request = req
	return resp, nil
}

// site logs in the "good" remember cookie and hands out a session for it, as
// the site does, and sends anything else to the login page.
func site(req *http.Request) *http.Response {
	resp := &http.Response{
		StatusCode: http.StatusFound,
		Header:     http.Header{"Location": {"/login"}},
		Body:       io.NopCloser(strings.NewReader("<!doctype html>")),
	}
	remember, err := req.Cookie(rememberCookie)
	if err != nil || remember.Value != "good" {
		return resp
	}
	resp.StatusCode = http.StatusOK
	resp.Header = http.Header{"Set-Cookie": {"cardsphere-session-5=fresh; Path=/; Secure; HttpOnly"}}
	session, err := req.Cookie("cardsphere-session-5")
	body := "[]"
	if err == nil && session.Value == "fresh" {
		body = `[{"masterId":1}]`
	}
	resp.Body = io.NopCloser(strings.NewReader(body))
	return resp
}

func TestRememberCookieLogsIn(t *testing.T) {
	client := NewClient("good")
	client.client.Transport = siteFunc(site)

	_, err := client.GetOfferList(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	offers, err := client.GetOfferList(t.Context(), 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(offers) != 1 {
		t.Errorf("the second page did not carry the session: got %d offers", len(offers))
	}
}

func TestExpiredCookieEndsTheRun(t *testing.T) {
	cs := NewScraper(&matcher.Backend{}, "stale")
	cs.client.client.Transport = siteFunc(site)

	err := cs.Load(t.Context())
	if !errors.Is(err, ErrNotAuthenticated) {
		t.Errorf("got %v, want %v", err, ErrNotAuthenticated)
	}
}

func TestGetBulkPrintings(t *testing.T) {
	client := NewClient("")
	client.client.Transport = siteFunc(func(req *http.Request) *http.Response {
		body := `{"url":"https://files.example.com/pricing.jsonl"}`
		if req.URL.Host == "files.example.com" {
			body = "{\"cardsphere_id\":1,\"finish\":\"F\"}\n{\"cardsphere_id\":2,\"finish\":\"N\"}\n"
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader(body)),
		}
	})

	printings, err := client.GetBulkPrintings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(printings) != 2 || printings[1].CardsphereID != 2 || printings[1].Finish != "N" {
		t.Errorf("got %v", printings)
	}
}
