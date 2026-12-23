package atomicempire

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
)

func readPage(t *testing.T, name string) []product {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	products, total, err := parsePage(f)
	if err != nil {
		t.Fatal(err)
	}
	if total == 0 {
		t.Error("no total")
	}
	return products
}

func TestParseRetail(t *testing.T) {
	want := []product{
		{id: "22515", name: "_____ (Blank Name)", set: "Unhinged", offers: []offer{
			{id: "10777", grade: "SP/NM", price: 0.39, quantity: 1},
			{id: "183903", grade: "MP", price: 0.25, quantity: 1},
		}},
		{id: "99455", name: "_____ _____ _____ Trespasser", set: "Unfinity", offers: []offer{
			{id: "128711", grade: "SP/NM", price: 0.25, quantity: 1},
		}},
		{id: "45000", name: "Aeon Chronicler", set: "Commander 2016", offers: []offer{
			{id: "53412", grade: "SP/NM", price: 0.35, quantity: 7},
		}},
	}
	got := readPage(t, "retail.html")
	if !slices.EqualFunc(got, want, same) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestParseBuylist(t *testing.T) {
	want := []product{
		{id: "129235", name: "[FOIL] A Mysterious Creature Token", set: "Assassin's Creed", buyPrice: 0.25, buyLimit: 7},
		{id: "166157", name: "[FOIL] A Good Day to Die (Klingon Language Showcase)", set: "Star Trek"},
	}
	got := readPage(t, "buylist.html")
	if !slices.EqualFunc(got, want, same) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func same(a, b product) bool {
	return a.id == b.id && a.name == b.name && a.set == b.set && slices.Equal(a.offers, b.offers) &&
		a.buyPrice == b.buyPrice && a.buyLimit == b.buyLimit
}

// store serves pages of so many cards each, out of a total.
func store(t *testing.T, total int, pages ...[]int) *client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var page int
		_, _ = fmt.Sscan(r.URL.Query().Get("pg"), &page)
		_, _ = fmt.Fprintf(w, "<small>1-100\nof %d results</small><div class=item-list>", total)
		if page < len(pages) {
			for _, id := range pages[page] {
				_, _ = fmt.Fprintf(w, `<div class=item-row><h5><a href="/Card/%d">Card</a></h5></div>`, id)
			}
		}
		_, _ = io.WriteString(w, "</div>")
	}))
	t.Cleanup(server.Close)
	return &client{http: server.Client(), url: server.URL}
}

func TestProducts(t *testing.T) {
	var got []string
	err := store(t, 201, []int{1, 2}, []int{2, 3}, []int{4}).products(context.Background(), false,
		func(p *product) { got = append(got, p.id) })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"1", "2", "3", "4"}) {
		t.Errorf("got %v", got)
	}
}

func TestProductsFailsOnAListCutShort(t *testing.T) {
	err := store(t, 201, []int{1, 2}).products(context.Background(), true, func(*product) {})
	if err == nil {
		t.Error("an empty page passed for the end of the list")
	}
}

func TestParsePageRefusesAnotherPage(t *testing.T) {
	_, _, err := parsePage(strings.NewReader("<h1>Down for maintenance</h1>"))
	if err == nil {
		t.Error("a page without results passed for an empty one")
	}
}
