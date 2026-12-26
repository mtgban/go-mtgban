package storepass

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// fakeFeed serves products the way the platform does: a result window of a
// few pages per ordering, a page size per mode, a page count that
// understates the feed or, with overstate set, reports that many times the
// pages it holds, the three slicing filters, and one page that fails. It
// counts the page requests each ordering of each slice receives.
type fakeFeed struct {
	products  []Product
	window    int
	pageSize  map[string]int
	overstate int

	mu       sync.Mutex
	requests map[string]int
}

func (f *fakeFeed) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Has("page") {
		slice := maps.Clone(q)
		delete(slice, "page")
		f.mu.Lock()
		f.requests[slice.Encode()]++
		f.mu.Unlock()
	}
	if strings.HasSuffix(r.URL.Path, "/filters/sets") {
		var resp struct {
			Sets []map[string]string `json:"sets"`
		}
		for _, name := range []string{"Set A", "Set B", "Set C"} {
			resp.Sets = append(resp.Sets, map[string]string{"name": name})
		}
		_ = json.NewEncoder(w).Encode(resp)
		return
	}

	mode := ModeBuylist
	if q.Get(ModeRetail) == "true" {
		mode = ModeRetail
	}
	var rows []Product
	for _, product := range f.products {
		if q.Has("rarity") && product.ProductData.Rarity != q.Get("rarity") {
			continue
		}
		if q.Has("finish") && product.SelectedFinish != q.Get("finish") {
			continue
		}
		if q.Has("set_name") && product.ProductData.SetName != q.Get("set_name") {
			continue
		}
		rows = append(rows, product)
	}
	if q.Get("sort") == SortBackward {
		slices.Reverse(rows)
	}

	size := f.pageSize[mode]
	pages := (len(rows) + size - 1) / size
	if q.Get("with_count") == "true" {
		reported := max(pages/2, 1)
		if f.overstate > 0 {
			reported = pages * f.overstate
		}
		_ = json.NewEncoder(w).Encode(Response{Count: len(rows), Pages: reported})
		return
	}

	page, _ := strconv.Atoi(q.Get("page"))
	if mode == ModeBuylist && page == 2 && q.Get("sort") == SortBackward && !q.Has("rarity") {
		http.Error(w, "boom", http.StatusBadRequest)
		return
	}
	var served []Product
	if page >= 1 && page <= f.window {
		start := (page - 1) * size
		served = rows[min(start, len(rows)):min(start+size, len(rows))]
	}
	_ = json.NewEncoder(w).Encode(Response{Products: served})
}

// feedFixture is sorted by name, as the feed serves it forward. Commons
// outnumber the rest so that one rarity and finish still overflows both
// windows and the crawl has to split it by set too.
func feedFixture() []Product {
	var products []Product
	for i := range 360 {
		rarity := "common"
		if i%4 == 0 {
			rarity = []string{"uncommon", "rare", "mythic"}[i%3]
		}
		products = append(products, Product{
			ID:             fmt.Sprintf("p%04d", i),
			DisplayName:    fmt.Sprintf("Card %04d", i),
			SelectedFinish: []string{"nonfoil", "foil"}[i%2],
			ProductData: ProductData{
				Rarity:  rarity,
				SetName: []string{"Set A", "Set B", "Set C"}[i%3],
			},
		})
	}
	return products
}

// Crawl reaches past the result window by paging both ways and splitting by
// rarity, finish and set, survives a failing page, and hands every product
// over exactly once.
func TestCrawlReachesEveryProduct(t *testing.T) {
	products := feedFixture()
	server := httptest.NewServer(&fakeFeed{
		products: products,
		window:   4,
		pageSize: map[string]int{ModeRetail: 10, ModeBuylist: 12},
		requests: map[string]int{},
	})
	defer server.Close()

	for _, mode := range []string{ModeRetail, ModeBuylist} {
		var mu sync.Mutex
		var logs []string
		crawler := Crawler{
			Client:         NewClient(server.URL, "store", "line"),
			MaxConcurrency: 4,
			Logf: func(format string, a ...any) {
				mu.Lock()
				logs = append(logs, fmt.Sprintf(format, a...))
				mu.Unlock()
			},
		}
		handed := map[string]int{}
		seen, err := crawler.Crawl(context.Background(), mode, func(product Product) {
			handed[product.ID]++
		})
		if err != nil {
			t.Fatal(err)
		}
		if seen != len(products) {
			t.Errorf("%s: Crawl reported %d products, want %d", mode, seen, len(products))
		}
		for _, product := range products {
			if handed[product.ID] != 1 {
				t.Errorf("%s: %s handed over %d times, want once", mode, product.ID, handed[product.ID])
			}
		}

		joined := strings.Join(logs, "\n")
		for _, axis := range []string{"rarity", "finish", "set_name"} {
			if !strings.Contains(joined, "splitting by "+axis) {
				t.Errorf("%s: the fixture never split by %s", mode, axis)
			}
		}
		if mode == ModeBuylist && !strings.Contains(joined, "page 2") {
			t.Errorf("%s: the failing page was never reported", mode)
		}
	}
}

// A feed reporting far more pages than its window serves is still read
// whole, and no ordering asks for many more pages than the window plus one
// round.
func TestCrawlRoundsAreCapped(t *testing.T) {
	products := feedFixture()
	fake := &fakeFeed{
		products:  products,
		window:    4,
		pageSize:  map[string]int{ModeRetail: 10, ModeBuylist: 12},
		overstate: 10,
		requests:  map[string]int{},
	}
	server := httptest.NewServer(fake)
	defer server.Close()

	crawler := Crawler{Client: NewClient(server.URL, "store", "line"), MaxConcurrency: 4}
	handed := map[string]int{}
	seen, err := crawler.Crawl(context.Background(), ModeRetail, func(product Product) {
		handed[product.ID]++
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen != len(products) || len(handed) != len(products) {
		t.Errorf("handed over %d of %d products", len(handed), len(products))
	}
	bound := fake.window + 4*crawler.MaxConcurrency
	for slice, n := range fake.requests {
		if n > bound {
			t.Errorf("%s: %d page requests, want at most %d", slice, n, bound)
		}
	}
}

// A Strict crawl hands over what it reached and reports the page it lost.
func TestCrawlStrictReportsALostPage(t *testing.T) {
	server := httptest.NewServer(&fakeFeed{
		products: feedFixture(),
		window:   4,
		pageSize: map[string]int{ModeRetail: 10, ModeBuylist: 12},
		requests: map[string]int{},
	})
	defer server.Close()

	for mode, lost := range map[string]bool{ModeRetail: false, ModeBuylist: true} {
		crawler := Crawler{Client: NewClient(server.URL, "store", "line"), MaxConcurrency: 4, Strict: true}
		seen, err := crawler.Crawl(context.Background(), mode, func(Product) {})
		if (err != nil) != lost {
			t.Errorf("%s: err = %v, want one: %v", mode, err, lost)
		}
		if seen == 0 {
			t.Errorf("%s: handed over nothing", mode)
		}
	}
}

// A Strict crawl whose pages stop loading asks for no page past the round it
// lost one in, and one that loses a page of a wide pass does not split it.
func TestCrawlStrictStopsAtALostPage(t *testing.T) {
	var requests atomic.Int64
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("with_count") == "true" {
			_ = json.NewEncoder(w).Encode(Response{Pages: 100})
			return
		}
		requests.Add(1)
		http.Error(w, "boom", http.StatusBadRequest)
	}))
	defer dead.Close()

	crawler := Crawler{Client: NewClient(dead.URL, "store", "line"), MaxConcurrency: 4, Strict: true}
	_, err := crawler.Crawl(context.Background(), ModeRetail, func(Product) {})
	if err == nil {
		t.Error("a feed serving no page is no error")
	}
	if requests.Load() > 16 {
		t.Errorf("%d page requests, want one round of 16", requests.Load())
	}

	fake := &fakeFeed{
		products: feedFixture(),
		window:   4,
		pageSize: map[string]int{ModeRetail: 10, ModeBuylist: 12},
		requests: map[string]int{},
	}
	server := httptest.NewServer(fake)
	defer server.Close()

	crawler.Client = NewClient(server.URL, "store", "line")
	_, err = crawler.Crawl(context.Background(), ModeBuylist, func(Product) {})
	if err == nil {
		t.Error("a lost page is no error")
	}
	for slice := range fake.requests {
		if strings.Contains(slice, "rarity") {
			t.Errorf("asked for %s after a lost page", slice)
		}
	}
}

// A crawl whose context is done counts as lost only what the round it was
// in left unread.
func TestCrawlStopsWhenCancelled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Response{Pages: 100, Products: []Product{{ID: r.URL.Query().Get("page")}}})
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	lost := 0
	crawler := Crawler{Client: NewClient(server.URL, "store", "line"), MaxConcurrency: 4}
	crawler.Logf = func(format string, a ...any) {
		_, _ = fmt.Sscanf(fmt.Sprintf(format, a...), "Lost %d pages", &lost)
	}
	_, _ = crawler.Crawl(ctx, ModeRetail, func(Product) { cancel() })
	if lost > 16 {
		t.Errorf("lost %d pages, want at most one round of 16", lost)
	}
}

// A Counted crawl stops once it holds what the feed counts, and still reaches
// every product.
func TestCrawlCountedStops(t *testing.T) {
	requests := map[bool]int{}
	for _, counted := range []bool{false, true} {
		feed := &fakeFeed{
			products: feedFixture(),
			window:   20,
			pageSize: map[string]int{ModeRetail: 10, ModeBuylist: 12},
			requests: map[string]int{},
		}
		server := httptest.NewServer(feed)
		crawler := Crawler{Client: NewClient(server.URL, "store", "line"), MaxConcurrency: 2, Counted: counted}
		seen, err := crawler.Crawl(context.Background(), ModeRetail, func(Product) {})
		server.Close()
		if err != nil || seen != len(feed.products) {
			t.Errorf("counted %t: reached %d of %d products, %v", counted, seen, len(feed.products), err)
		}
		for _, n := range feed.requests {
			requests[counted] += n
		}
	}
	if requests[true] > 40 || requests[true] >= requests[false] {
		t.Errorf("%d requests counted, %d not", requests[true], requests[false])
	}
}

// A Strict and Counted crawl that an empty page ended short is an error, but
// for the few products that leave a feed while it is read.
func TestCrawlCountedShort(t *testing.T) {
	products := feedFixture()
	for _, tc := range []struct {
		served int
		short  bool
	}{{len(products), false}, {len(products) - 7, false}, {len(products) / 2, true}} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var response Response
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			switch {
			case r.URL.Query().Get("with_count") == "true":
				response = Response{Count: len(products), Pages: 1}
			case r.URL.Query().Get("sort") == SortForward:
				start := min((page-1)*100, tc.served)
				response.Products = products[start:min(start+100, tc.served)]
			}
			_ = json.NewEncoder(w).Encode(response)
		}))
		crawler := Crawler{Client: NewClient(server.URL, "store", "line"), MaxConcurrency: 1, Strict: true, Counted: true}
		seen, err := crawler.Crawl(context.Background(), ModeBuylist, func(Product) {})
		server.Close()
		if seen != tc.served || (err != nil) != tc.short {
			t.Errorf("serving %d: reached %d, %v", tc.served, seen, err)
		}
	}
}
