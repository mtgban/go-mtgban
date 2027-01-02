package abugames

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/mtgban"
)

type catalogTransport func(*http.Request) (*http.Response, error)

func (f catalogTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGetProductReadsIdentifiers(t *testing.T) {
	client := &ABUClient{client: &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
		filters := r.URL.Query()["fq"]
		if !slices.Equal(filters, []string{`+category:"Magic the Gathering Singles"`, singlesFilter()}) {
			t.Errorf("catalog request filters on %q", filters)
		}
		if r.URL.Query().Get("sort") != "product_id asc" {
			t.Errorf("catalog request sorts on %q", r.URL.Query().Get("sort"))
		}
		fields := strings.Split(r.URL.Query().Get("fl"), ",")
		for _, key := range []string{"scryfall_id", "tcgplayer_id", "multiverseid"} {
			if !slices.Contains(fields, key) {
				t.Errorf("catalog request omits %s", key)
			}
		}
		// Actual Solr field shapes: strings for Scryfall, integers for TCGplayer,
		// each wrapped in an array. Older products can omit either field.
		body := `{"grouped":{"product_id":{"groups":[{"groupValue":"8118507","doclist":{"docs":[{"id":"2655495","display_title":"Counterspell (NYCC 2024) - FOIL","scryfall_id":["f2a7042f-a6f0-4e77-86a2-5eb0d2587363"],"tcgplayer_id":[589737],"multiverseid":[74476]},{"id":"missing"}]}}]}}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}
	product, err := client.GetProduct(context.Background(), singlesFilter(), "")
	if err != nil {
		t.Fatal(err)
	}
	docs := product.Grouped.ProductID.Groups[0].Doclist.Docs
	if !slices.Equal(docs[0].ScryfallIDs, []string{"f2a7042f-a6f0-4e77-86a2-5eb0d2587363"}) || !slices.Equal(docs[0].TCGplayerIDs, []int64{589737}) || !slices.Equal(docs[0].MultiverseIDs, []int64{74476}) {
		t.Fatalf("identifiers not decoded: %+v", docs[0])
	}
	if len(docs[1].ScryfallIDs) != 0 || len(docs[1].TCGplayerIDs) != 0 || len(docs[1].MultiverseIDs) != 0 {
		t.Fatal("missing fields should decode empty")
	}
}

// catalogPage answers a page of n groups numbered from first, each a scheme,
// which is refused before any datastore is read.
func catalogPage(first, n int) *http.Response {
	groups := make([]string, n)
	for i := range groups {
		groups[i] = fmt.Sprintf(`{"groupValue":"%d","doclist":{"docs":[{"layout":"Scheme"}]}}`, first+i)
	}
	body := fmt.Sprintf(`{"grouped":{"product_id":{"ngroups":1500,"groups":[%s]}}}`, strings.Join(groups, ","))
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func TestLoadWalksAfterTheLastProduct(t *testing.T) {
	var cursors []string
	abu := NewScraper(nil)
	abu.client = &ABUClient{client: &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if q.Get("group.ngroups") == "true" {
			return catalogPage(0, 0), nil
		}
		if q.Get("start") != "0" {
			t.Errorf("page requested from offset %q", q.Get("start"))
		}
		filters := q["fq"]
		cursor := filters[len(filters)-1]
		cursors = append(cursors, cursor)
		if cursor == `product_id:{"1000" TO *]` {
			return catalogPage(1001, 500), nil
		}
		return catalogPage(1, 1000), nil
	})}}
	err := abu.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{singlesFilter(), `product_id:{"1000" TO *]`}
	if !slices.Equal(cursors, want) {
		t.Fatalf("walk asked for %q, want %q", cursors, want)
	}
}

func TestLoadRefusesAWalkMissingAPage(t *testing.T) {
	abu := NewScraper(nil)
	abu.client = &ABUClient{client: &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
		filters := r.URL.Query()["fq"]
		if strings.HasPrefix(filters[len(filters)-1], "product_id:") {
			return nil, errors.New("giving up after 5 attempt(s)")
		}
		return catalogPage(1, 1000), nil
	})}}
	err := abu.Load(context.Background())
	if err == nil || !strings.Contains(err.Error(), "page 1, the catalog is incomplete") {
		t.Fatalf("Load answered %v", err)
	}
}

func TestSealedLoadRefusesAMissingPage(t *testing.T) {
	abu := &Sealed{maxConcurrency: defaultConcurrency, productMap: map[string]string{},
		inventory: mtgban.InventoryRecord{}, buylist: mtgban.BuylistRecord{}}
	abu.client = &ABUClient{client: &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("start") == "1000" {
			return nil, errors.New("giving up after 5 attempt(s)")
		}
		body := `{"response":{"numFound":1500,"docs":[]}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}
	err := abu.Load(context.Background())
	if err == nil || !strings.Contains(err.Error(), "1 of 2 pages failed") {
		t.Fatalf("Load answered %v", err)
	}
}
