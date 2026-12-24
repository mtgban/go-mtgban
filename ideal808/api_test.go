package ideal808

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// card is a listing as the shop's pages have it.
func card(id, name, number, price, cart string) string {
	return fmt.Sprintf(`<div class="col productCard"><div class="card h-100 productCard" id="card_%[1]s">
<a href="/Products/%[1]s/1/2/x"><div><strong>Image<br />Not<br />Available</strong></div>
<img class="productImage img-fluid" src="https://product-images.tcgplayer.com/fit-in/600x600/7%[1]s.jpg" /></a>
<div class="small mb-3"><em><a href="/Products/0/1/2/x">Origins</a></em></div>
<div><span class="small">Rare</span> <span> - </span> <span class="small">%[3]s</span></div>
<a class="small" href="/Products/%[1]s/1/2/x"><strong>%[2]s</strong></a>
<div class="price">%[4]s</div>
<div id="divAddToCart_%[1]s">%[5]s</div></div></div>`, id, name, number, price, cart)
}

func amount(dollars, cents string) string {
	return "<div><div>$</div></div> <div><div>" + dollars + "</div></div> <div><div>" + cents + "</div></div>"
}

func results(total int, cards ...string) string {
	return fmt.Sprintf(`<div>Showing 1 to %d of %d item(s)</div>`, len(cards), total) + strings.Join(cards, "")
}

func TestParsePage(t *testing.T) {
	const options = `<select><option>1</option><option>2</option></select>`
	products, total, err := parsePage(strings.NewReader(results(1234,
		card("1", "Ahri &amp; Co", "039a/298", amount("1,019", "81"), `<div class="small">English - Near Mint - Foil</div>`+options),
		card("2", "Jinx", "40", amount("20", "00")+"<div>/</div>"+amount("24", "00"), `<div class="small">English - Foil</div>`+options),
		card("3", "Vi", "41", amount("5", "00"), `<div class="small">English - Near Mint - Foil</div><div>Available in-Store Only</div>`),
	)))
	if err != nil {
		t.Fatal(err)
	}
	if total != 1234 {
		t.Errorf("got %d in all", total)
	}
	want := []product{
		{"1", "Ahri & Co", "Origins", "039a/298", "/Products/1/1/2/x", "71", "English - Near Mint - Foil", 1019.81, 2},
		{"2", "Jinx", "Origins", "40", "/Products/2/1/2/x", "72", "English - Foil", 20, 2},
		{"3", "Vi", "Origins", "41", "/Products/3/1/2/x", "73", "English - Near Mint - Foil", 5, 0},
	}
	if !slices.Equal(products, want) {
		t.Errorf("got  %+v\nwant %+v", products, want)
	}
}

func TestParsePageRefusesErrorPages(t *testing.T) {
	_, _, err := parsePage(strings.NewReader("<html><body>Something went wrong</body></html>"))
	if err == nil {
		t.Error("an error page read as an empty one")
	}
}

func TestProducts(t *testing.T) {
	pages := map[string]string{
		"1": results(pageSize+1, card("1", "A", "1", "", ""), card("2", "B", "2", "", "")),
		"2": results(pageSize+1, card("2", "B", "2", "", ""), card("3", "C", "3", "", "")),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, pages[r.URL.Query().Get("p")])
	}))
	defer srv.Close()

	c := &client{http: srv.Client()}
	var ids []string
	add := func(p product) { ids = append(ids, p.id) }
	err := c.products(context.Background(), srv.URL, 1, singlesType, add)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ids, []string{"1", "2", "3"}) {
		t.Errorf("got %v", ids)
	}

	pages["2"] = results(pageSize + 1)
	err = c.products(context.Background(), srv.URL, 1, singlesType, add)
	if err == nil {
		t.Error("a list cut short read as a whole one")
	}
}

func TestPageURL(t *testing.T) {
	if !strings.Contains(pageURL(retailURL, 1, singlesType, 1), "stockStatus=1") {
		t.Error("retail is not limited to what is in stock")
	}
	if strings.Contains(pageURL(buylistURL, 1, singlesType, 1), "stockStatus") {
		t.Error("the buylist is limited to what is in stock")
	}
}

func TestReadListing(t *testing.T) {
	for _, tc := range []struct {
		description string
		condition   mtgban.Condition
		finish      string
		skipped     bool
		err         bool
	}{
		{"English - Near Mint - 1st Edition", mtgban.NM, "1st Edition", false, false},
		{"English - Lightly Played - 1st Edition Cold Foil", mtgban.SP, "1st Edition Cold Foil", false, false},
		{"English - Holofoil", "", "Holofoil", false, false},
		{"Japanese - Near Mint - Foil", "", "", true, true},
		{"English - Unopened - Normal", "", "", true, true},
		{"English - Shiny - Normal", "", "", false, true},
		{"", "", "", false, true},
	} {
		l, err := readListing(product{description: tc.description})
		if (err != nil) != tc.err {
			t.Errorf("%q: %v", tc.description, err)
			continue
		}
		if errors.Is(err, matcher.ErrUnsupported) != tc.skipped {
			t.Errorf("%q: got %v", tc.description, err)
		}
		if err == nil && (l.condition != tc.condition || l.finish != tc.finish) {
			t.Errorf("%q: got %q %q", tc.description, l.condition, l.finish)
		}
	}
}

// The datastores have cards with no number, and the shop has listings with
// neither a number nor a name.
func TestAgrees(t *testing.T) {
	for _, tc := range []struct {
		name, number, cardName, cardNumber string
		want                               bool
	}{
		{"Psychic Energy", "", "Psychic Energy", "", true},
		{"Uta (SP)", "OP01-120", "Another Name", "OP02-120", true},
		{"Fire Energy", "", "Psychic Energy", "", false},
		{"Fire Energy", "0", "Psychic Energy", "", false},
		{"", "", "Psychic Energy", "1", false},
		{"?! (Promo)", "", "Psychic Energy", "1", false},
	} {
		co := &matcher.CardObject{Card: matcher.Card{Name: tc.cardName, Number: tc.cardNumber}}
		l := listing{product: product{name: tc.name, number: tc.number}}
		if agrees(l, co) != tc.want {
			t.Errorf("%q %q on %s: want %v", tc.name, tc.number, co.Name, tc.want)
		}
	}
}

func TestSameRun(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"1st Edition", "1stedition", true},
		{"1st Edition", "unlimited", false},
		{"Limited", "1stedition", false},
		{"Holofoil", "unlimitedholofoil", true},
		{"Foil", "etched", true},
	} {
		if sameRun(tc.a, tc.b) != tc.want {
			t.Errorf("%q and %q: want %v", tc.a, tc.b, tc.want)
		}
	}
}

func TestNewScraperRefusesOtherGames(t *testing.T) {
	_, err := NewScraper(&matcher.Backend{Game: matcher.GamePalworld})
	if err == nil {
		t.Error("a game the shop does not sell was taken")
	}
}
