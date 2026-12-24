package tokyomtg

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// TestReadShelf walks an eight-page shelf whose session forgets the currency on
// the second page, whose third page is cut short once and whose listings all
// repeat on every page.
func TestReadShelf(t *testing.T) {
	page, err := os.ReadFile("testdata/listings.html")
	if err != nil {
		t.Fatal(err)
	}
	yen, err := os.ReadFile("testdata/yen.html")
	if err != nil {
		t.Fatal(err)
	}

	starts, cut := 0, false
	var offsets []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.html" {
			if r.URL.Query().Get("cx") == "usd" {
				starts++
			}
			return
		}
		offset := r.URL.Query().Get("b")
		offsets = append(offsets, offset)
		body := page
		if offset == "20" && starts == 1 {
			body = yen
		}
		if offset == "40" && !cut {
			cut = true
			// Promising more than is sent fails the read of the body
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			body = body[:len(body)/2]
		}
		_, err := bytes.NewReader(body).WriteTo(w)
		if err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()

	client, err := newClient()
	if err != nil {
		t.Fatal(err)
	}
	client.base = srv.URL
	err = client.start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got, err := NewScraper(nil).readShelf(context.Background(), client, tmSet{ID: "617", Name: "Some Set"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.listings) != 2 || starts != 2 || len(offsets) != 10 {
		t.Errorf("read %d listings over offsets %v and %d sessions", len(got.listings), offsets, starts)
	}
}

// TestReadShelfSlidingPages walks a shelf whose pages each link only the next.
func TestReadShelfSlidingPages(t *testing.T) {
	var offsets []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		offset := r.URL.Query().Get("b")
		offsets = append(offsets, offset)
		next := map[string]string{"": "20", "20": "40", "40": "20"}[offset]
		_, err := fmt.Fprintf(w, `<ul class="store-pagination"><li><a href="?b=%s">next</a></li></ul>`, next)
		if err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()

	client, err := newClient()
	if err != nil {
		t.Fatal(err)
	}
	client.base = srv.URL
	_, err = NewScraper(nil).readShelf(context.Background(), client, tmSet{ID: "617", Name: "Some Set"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(offsets, []string{"", "20", "40"}) {
		t.Errorf("read offsets %q", offsets)
	}
}

// TestScansSeller files the copies sold by photo apart from the graded stock.
func TestScansSeller(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	photo := "//tokyomtg.com" + highEnd + "1a.jpg"
	copyOf := func(id, name, set string, price float64) tmListing {
		return tmListing{
			ID: id, Name: name, SetName: set, Language: english, Image: photo,
			Offers: []tmOffer{{ID: "row" + id, Price: price, Quantity: 1}},
		}
	}
	tm := NewScraper(b)
	tm.processShelf(shelf{id: highEndID, name: "High End", listings: []tmListing{
		copyOf("1", "Mox Jet (14735)", "Unlimited Edition", 3000),
		copyOf("2", "Mox Jet (14736)", "Unlimited Edition", 3000),
		copyOf("3", "Mox Jet (14737) (Inked)", "Unlimited Edition", 1000),
		copyOf("4", "Mox Jet (14738) (Chewed)", "Unlimited Edition", 10),
		copyOf("7", "Mox Jet (14739) (Signed)", "Unlimited Edition", 2000),
		copyOf("6", "Mox Diamond (62187)", "From the Vault: Relics", 1657),
	}})
	tm.processShelf(shelf{id: "5", name: "Unlimited Edition", listings: []tmListing{
		copyOf("1", "Mox Jet (14735)", "Unlimited Edition", 3000),
		{
			ID: "5", Name: "Lightning Bolt", Language: english,
			Offers: []tmOffer{{ID: "row5", Played: true, Price: 90, Quantity: 2}},
		},
	}})

	got := map[string][]string{}
	for cardID, entries := range tm.Inventory() {
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		if co.SetCode != "2ED" && (co.SetCode != "V10" || !co.Foil) {
			t.Errorf("landed on %s", co)
		}
		for _, entry := range entries {
			got[entry.SellerName] = append(got[entry.SellerName], entry.InstanceID+" "+string(entry.Conditions))
		}
	}
	for seller, want := range map[string][]string{
		storeName: {"row5 MP"},
		scansName: {"row1 NM", "row2 NM", "row3 PO", "row6 NM", "row7 HP"},
	} {
		slices.Sort(got[seller])
		if !slices.Equal(got[seller], want) {
			t.Errorf("%s: got %v, want %v", seller, got[seller], want)
		}
	}

	var market mtgban.Market = tm
	for _, name := range market.MarketNames() {
		info := market.InfoForScraper(name)
		if info.Name != name || info.Shorthand == "" || info.Family != "TM" {
			t.Errorf("%s: described as %+v", name, info)
		}
	}
}
