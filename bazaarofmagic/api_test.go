package bazaarofmagic

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"testing"

	"github.com/PuerkitoBio/goquery"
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

	want := []Listing{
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
		rows, err := GetStock(context.Background(), &http.Client{Transport: test.shop}, "1")
		if len(rows) != test.want || (err == nil) != (test.want > 0) {
			t.Errorf("%+v: read %d rows, %v, want %d", test.shop, len(rows), err, test.want)
		}
	}
}
