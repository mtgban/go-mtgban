package bazaarofmagic

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/PuerkitoBio/goquery"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func TestParseListing(t *testing.T) {
	f, err := os.Open("testdata/listing.html")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	doc, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		t.Fatal(err)
	}

	total := parseTotal(doc)
	if total != 4174 {
		t.Errorf("total: got %d, want 4174", total)
	}

	want := []storeRow{
		{ID: "9174849", Title: "A Good Day to Die (#438) (Klingon) (foil) (showcase)", Finish: "1", Price: 10},
		{ID: "9169717", Title: "Forest (#325)", Finish: "0", Price: 0},
		{ID: "4000001", Title: "Black Lotus", Finish: "0", Price: 40001},
		{ID: "9145362", Title: "Magic: The Gathering - Secret Lair Drop Series: Secret Lair x Sonic: Turbo Gear (foil)", Price: 71.96},
		// The product page's order, sale first.
		{ID: "9145927", Title: "Magic: The Gathering - Teenage Mutant Ninja Turtles Collector Booster Box (12 boosters)", Price: 299.70},
		{ID: "9166852", Title: "Magic: The Gathering - Star Trek Bundle", Price: 49.95},
	}
	got := parseRows(doc)
	for i := range got {
		got[i].URL = ""
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows:\n got %+v\nwant %+v", got, want)
	}
}

// shop serves a category of total products, pageSize a page, losing the rows
// of the page named by lost.
type shop struct{ total, lost int }

func (s shop) RoundTrip(req *http.Request) (*http.Response, error) {
	var page int
	if _, err := fmt.Sscan(req.URL.Query().Get("page"), &page); err != nil {
		return nil, err
	}
	var body bytes.Buffer
	fmt.Fprintf(&body, `<div class="pagination">1 - 144 of %d</div><table><tbody>`, s.total)
	for id := (page - 1) * pageSize; id < min(page*pageSize, s.total) && page != s.lost; id++ {
		fmt.Fprintf(&body, `<tr><td><a class="image-hover" href="/p/x/%d">x</a></td><td class="text-right"><span>1,00</span></td></tr>`, id)
	}
	fmt.Fprint(&body, `</tbody></table>`)
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(&body), Request: req}, nil
}

// aisle serves a category of four cards, the set each one's own page names,
// and the listing of either set. The first set's leaves out card 4.
type aisle struct{ pages map[string]int }

func (a aisle) RoundTrip(req *http.Request) (*http.Response, error) {
	a.pages[req.URL.Path]++
	listings := map[string][]int{"/1": {1, 2, 3, 4}, "/10": {1, 3}, "/20": {2}}
	sets := map[string]int{"/p/x/1": 10, "/p/x/2": 20, "/p/x/4": 10}
	var body bytes.Buffer
	name := strings.TrimPrefix(req.URL.Path, "/en-WW/c/stock")
	if ids, found := listings[name]; found {
		fmt.Fprintf(&body, `<div class="pagination">1 - %d of %d</div><table><tbody>`, len(ids), len(ids))
		for _, id := range ids {
			fmt.Fprintf(&body, `<tr><td><a class="image-hover" href="https://shop/p/x/%d">x</a></td></tr>`, id)
		}
		fmt.Fprint(&body, `</tbody></table>`)
	} else {
		fmt.Fprintf(&body, `<table class="productinfo"><tr><td>Product group</td><td><a href="https://shop/c/set/%d">Set %[1]d</a></td></tr></table>`, sets[name])
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(&body), Request: req}, nil
}

func TestGetGroups(t *testing.T) {
	shop := aisle{pages: map[string]int{}}
	groups, total, err := getGroups(context.Background(), &http.Client{Transport: shop}, "1")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, group := range groups {
		for _, row := range group.Listings {
			got = append(got, group.Code+" "+group.Name+" "+row.ID)
		}
	}
	want := []string{"10 Set 10 1", "10 Set 10 3", "10 Set 10 4", "20 Set 20 2"}
	if !slices.Equal(got, want) || total != 4 {
		t.Errorf("got %q of %d, want %q", got, total, want)
	}
	if shop.pages["/p/x/3"] != 0 {
		t.Error("read the page of a card its set's listing holds")
	}
}

// A subset the form lists beside its parent shares the parent's code.
func TestGetSets(t *testing.T) {
	page := `<select name="sets[]"><option value="">All</option><option value="war">War of the Spark</option>` +
		`<option value="war">War of the Spark Japanese Alternate-Art Planeswalkers</option><option value="usg">Urza's Saga</option></select>`
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(page)), Request: req}, nil
	})}
	sets, err := getSets(context.Background(), client)
	if err != nil {
		t.Fatal(err)
	}
	want := []storeSet{{"war", "War of the Spark"}, {"usg", "Urza's Saga"}}
	if !slices.Equal(sets, want) {
		t.Errorf("got %v, want %v", sets, want)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// A listing short of its total comes back with what was read and an error.
func TestGetListingsShort(t *testing.T) {
	for _, test := range []struct {
		shop  shop
		want  int
		short bool
	}{
		{shop{}, 0, false},
		{shop{total: 20}, 20, false},
		{shop{total: 300}, 300, false},
		{shop{total: 300, lost: 2}, pageSize, true},
	} {
		rows, err := getListings(context.Background(), &http.Client{Transport: test.shop}, singlesURL, singlesQuery("usg"))
		if len(rows) != test.want || (err != nil) != test.short {
			t.Errorf("%+v: read %d rows, %v, want %d, short %v", test.shop, len(rows), err, test.want, test.short)
		}
	}
}

func TestGetStock(t *testing.T) {
	for _, test := range []struct {
		shop shop
		want int // 0 for an error
	}{
		{shop{total: 20}, 20},
		{shop{total: 300}, 300},
		{shop{total: 300, lost: 2}, 0},
		{shop{total: pageSize*maxPages + 1}, 0},
		{shop{}, 0},
	} {
		rows, err := getStock(context.Background(), &http.Client{Transport: test.shop}, "1")
		if len(rows) != test.want || (err == nil) != (test.want > 0) {
			t.Errorf("%+v: read %d rows, %v, want %d", test.shop, len(rows), err, test.want)
		}
	}
}

// counter serves a buylist of one card.
type counter struct{}

func (counter) RoundTrip(req *http.Request) (*http.Response, error) {
	body := `<div class="pagination">1 - 1 of 1</div><table><tbody><tr>
		<td><a class="image-hover" href="/p/x/1" data-foil="0">Yawgmoth's Will</a></td>
		<td class="text-right"><span>€ 111,15</span></td></tr></tbody></table>`
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

// The buylist lists what it pays in credit, and the record holds cash.
func TestScrapeBuylistCash(t *testing.T) {
	bom, err := NewScraper(gametest.Backend(t, matcher.GameMagic))
	if err != nil {
		t.Fatal(err)
	}
	bom.client = &http.Client{Transport: counter{}}
	bom.rate = 1
	bom.scrapeBuylist(context.Background(), []storeSet{{Code: "usg", Name: "Urza's Saga"}})

	want := map[mtgban.Condition]string{mtgban.NM: "85.50", mtgban.SP: "68.40", mtgban.MP: "51.30", mtgban.HP: "34.20"}
	if len(bom.Buylist()) != 1 {
		t.Fatalf("got %d cards, want 1", len(bom.Buylist()))
	}
	for _, entries := range bom.Buylist() {
		got := map[mtgban.Condition]string{}
		for _, entry := range entries {
			got[entry.Conditions] = fmt.Sprintf("%.2f", entry.BuyPrice)
			if entry.Conditions == mtgban.NM && entry.BuyPrice != 85.5 {
				t.Errorf("NM pays %v, want 85.5", entry.BuyPrice)
			}
		}
		if !maps.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	}
}

// The site refuses some of the pool's addresses, and the next try leaves from
// another, logged as a retry.
func TestClientMovesPastRefusedExit(t *testing.T) {
	var requests atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer proxy.Close()
	link, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	var logged []string
	logf := func(format string, a ...any) { logged = append(logged, fmt.Sprintf(format, a...)) }
	resp, err := newClient(link, logf).Get("http://bazaarofmagic.example/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	served := requests.Load()
	if resp.StatusCode != http.StatusOK || served != 2 {
		t.Errorf("got %s after %d requests, want an answer on the second", resp.Status, served)
	}
	if len(logged) != 1 || !strings.Contains(logged[0], "retry 1 of") {
		t.Errorf("logged %q, want the one retry", logged)
	}
}
