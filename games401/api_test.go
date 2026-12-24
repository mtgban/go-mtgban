package games401

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// A set is walked until a page comes back short.
func TestBuylistSetStopsAtAShortPage(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		var response buylistPage
		response.Page = page
		response.PerPage = 24
		for i := (page - 1) * 24; i < min(page*24, 50); i++ {
			response.Cards = append(response.Cards, buylistCard{ProductID: int64(i + 1)})
		}
		w.Header().Set("Content-Type", "application/json")
		err := json.NewEncoder(w).Encode(response)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	c := newClient()
	c.buylistURL = server.URL
	cards, err := c.buylistSet(t.Context(), "magic", "Alpha")
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 50 || requests != 3 {
		t.Errorf("read %d cards in %d requests, want 50 in 3", len(cards), requests)
	}
}

// A retired endpoint redirecting to the site's page is named as such.
func TestRedirectToAPageIsNotJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<!doctype html>")
	}))
	defer server.Close()

	c := newClient()
	c.buylistURL = server.URL
	_, err := c.buylistSets(t.Context(), "magic")
	if err == nil || !strings.Contains(err.Error(), "not JSON") {
		t.Errorf("got %v, want a refusal naming the page", err)
	}
}
