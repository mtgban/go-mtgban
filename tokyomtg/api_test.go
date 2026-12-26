package tokyomtg

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/RomainMichau/CycleTLS/cycletls"
)

func readFixture(t *testing.T, name string) *goquery.Document {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	doc, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestParseListings(t *testing.T) {
	listings, last, err := parseListings(readFixture(t, "listings.html"))
	if err != nil {
		t.Fatal(err)
	}
	if last != 140 {
		t.Errorf("last page starts at %d, want 140", last)
	}
	if len(listings) != 2 {
		t.Fatalf("read %d listings, want 2", len(listings))
	}
	got := listings[0]
	if got.ID != "272076" || got.Name != "Bilbo Baggins, Burglar // Take a Glance" ||
		got.SetName != "The Hobbit" || got.Language != english || !strings.Contains(got.Image, "/en_0Kcd6Xyyyx.webp") {
		t.Errorf("read %+v", got)
	}
	if got.Foiling != plainFoil {
		t.Errorf("foiling %q, want %q", got.Foiling, plainFoil)
	}
	want := []tmOffer{
		{ID: "604942", Price: 0.32, Quantity: 6},
		{ID: "606836", Foil: true, Price: 0.32, Quantity: 1},
	}
	if !slices.Equal(got.Offers, want) {
		t.Errorf("offers %+v, want %+v", got.Offers, want)
	}
}

// TestParseDetails reads the page of a card printed with two flavor texts.
func TestParseDetails(t *testing.T) {
	got := parseDetails(readFixture(t, "details.html"))
	want := tmDetails{
		Artist: "Anson Maddocks",
		Flavor: `"Only a necromancer would create such a foul form of divination."` +
			"—Gerda Äagesdotter, Archmage of the Unseen",
	}
	if got != want {
		t.Errorf("read %+v, want %+v", got, want)
	}
}

// TestParseHighEnd checks a copy sold alone, whose price has a thousands
// separator and which states no stock.
func TestParseHighEnd(t *testing.T) {
	listings, _, err := parseListings(readFixture(t, "highend.html"))
	if err != nil {
		t.Fatal(err)
	}
	if len(listings) != 1 || len(listings[0].Offers) != 1 {
		t.Fatalf("read %+v", listings)
	}
	offer := listings[0].Offers[0]
	if offer.Price != 1402.51 || offer.Quantity != 1 {
		t.Errorf("read %+v", offer)
	}
}

// TestParseYen checks a page that lost the session's currency is refused
// rather than read as dollars.
func TestParseYen(t *testing.T) {
	_, _, err := parseListings(readFixture(t, "yen.html"))
	if !errors.Is(err, errNotDollars) {
		t.Errorf("got %v, want %v", err, errNotDollars)
	}
}

func TestParseSets(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(
		`<select name="ass"><option value="0">Choose a set...</option><option value="625">Star Trek</option></select>
<select name="ast"><option value="1">Artifact</option></select>`))
	if err != nil {
		t.Fatal(err)
	}
	got := parseSets(doc)
	if !slices.Equal(got, []tmSet{{ID: "625", Name: "Star Trek"}}) {
		t.Errorf("read %+v", got)
	}
}

// TestSessionKept checks the cookie a currency redirect sets is sent with
// the pages read after it.
func TestSessionKept(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.html" {
			http.SetCookie(w, &http.Cookie{Name: "PHPSESSID", Value: r.URL.RawQuery, Path: "/"})
			http.Redirect(w, r, "/index.html", http.StatusFound)
			return
		}
		cookie, err := r.Cookie("PHPSESSID")
		if err != nil || cookie.Value != "cx=usd" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		http.ServeFile(w, r, "testdata/listings.html")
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
	listings, _, err := client.listings(context.Background(), "617", 0)
	if err != nil || len(listings) != 2 {
		t.Errorf("read %d listings, %v", len(listings), err)
	}
}

func TestSessionChoices(t *testing.T) {
	client, err := newClient()
	if err != nil {
		t.Fatal(err)
	}
	client.send = func(link string, opts cycletls.Options, method string) (cycletls.Response, error) {
		if !opts.DisableRedirect || method != http.MethodGet {
			t.Fatal("expected a GET without redirects")
		}
		switch link {
		case baseURL + "/index.html?l=e":
			return cycletls.Response{Status: http.StatusFound, Cookies: []*http.Cookie{{Name: "PHPSESSID", Value: "first", Path: "/"}}}, nil
		case baseURL + "/index.html?cx=usd":
			if opts.Headers["Cookie"] != "PHPSESSID=first" {
				t.Fatal("currency request lost the language session")
			}
			return cycletls.Response{Status: http.StatusFound}, nil
		default:
			t.Fatalf("unexpected request %s", link)
			return cycletls.Response{}, nil
		}
	}
	err = client.start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
}

func TestTransportError(t *testing.T) {
	client, err := newClient()
	if err != nil {
		t.Fatal(err)
	}
	const message = "-> \nEOF"
	client.send = func(string, cycletls.Options, string) (cycletls.Response, error) {
		return cycletls.Response{Body: message}, nil
	}
	_, err = client.get(t.Context(), baseURL)
	if err == nil || err.Error() != message {
		t.Fatalf("got %v, want transport error %q", err, message)
	}
}
