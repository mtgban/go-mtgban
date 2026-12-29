package coolstuffinc

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

const catalogRow = `<article class="magic-gallery-card">
<a class="magic-gallery-art" href="https://example.org/unf061.jpg"></a>
<div class="magic-gallery-info"><strong><a href="/?catalog=product&amp;game=mtg&amp;item=22506&amp;variant=705518">_____ _____ _____ Trespasser</a></strong>
<span class="printing-edition"> Unfinity</span>
<span class="printing-detail"><span class="printing-classification"><b>Uncommon</b></span><span>#61</span></span></div>
<table class="magic-offer-table"><tbody>
<tr><td class="offer-label">Nonfoil · Near Mint</td><td class="offer-stock">20+ in stock</td><td class="offer-price">$0.29</td></tr>
<tr><td class="offer-label">Foil · Played</td><td class="offer-stock">2 in stock</td><td class="offer-price">$1,200.50</td></tr>
<tr><td class="offer-label">Foil · Near Mint</td><td class="offer-stock">Out of stock</td><td class="offer-price"></td></tr>
</tbody></table></article>`

func catalogFixture(page string, total int) string {
	return fmt.Sprintf(`<p class="pager-range">%s–%s of %d products</p>`, page, page, total) + strings.ReplaceAll(strings.ReplaceAll(catalogRow, "20+ in stock", "Out of stock"), "2 in stock", "Out of stock")
}

func TestCatalogOffers(t *testing.T) {
	for _, tc := range []struct {
		game          matcher.Game
		label, rarity string
		foil          bool
	}{
		{matcher.GameMagic, "Nonfoil · Near Mint", "Uncommon", false},
		{matcher.GameYuGiOh, "Secret Rare · Near Mint", "Secret Rare", false},
		{matcher.GamePokemon, "Reverse · Near Mint", "Uncommon", true},
	} {
		html := strings.NewReplacer("game=mtg", "game="+catalogGames[tc.game], "Nonfoil · Near Mint", tc.label, "Uncommon", tc.rarity).Replace(catalogRow)
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
		if err != nil {
			t.Fatal(err)
		}
		c := Coolstuffinc{backend: &matcher.Backend{Game: tc.game}, partner: "a&b"}
		offers, err := c.catalogCard(doc.Find("article"))
		if err != nil || len(offers) != 2 {
			t.Fatalf("%s: %v %v", tc.game, offers, err)
		}
		first, second := offers[0], offers[1]
		if first.listing.foil != tc.foil || first.listing.pid != "" || first.listing.edition != "Unfinity" || !strings.HasPrefix(first.listing.notes, "61") || first.entry.Price != 0.29 || first.entry.Quantity != 20 || first.entry.OriginalID != "22506" || !strings.Contains(first.entry.URL, "utm_referrer=a%26b") || !strings.Contains(first.entry.URL, "variant=705518") {
			t.Errorf("first: %+v", first)
		}
		if !second.listing.foil || second.entry.Price != 1200.5 || second.entry.Quantity != 2 || second.entry.Conditions != mtgban.MP {
			t.Errorf("second: %+v", second)
		}
	}
}

func TestCatalogRejectsPartialResults(t *testing.T) {
	for _, body := range []string{"verify that you're not a robot", catalogFixture("1", 3), catalogFixture("2", 4), strings.Replace(catalogFixture("2", 3), "magic-gallery-card", "other", 1)} {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		_, err = readCatalogPage(doc, 2, 1, 3)
		if err == nil {
			t.Error("accepted incomplete page")
		}
	}
}

func TestCatalogPaused(t *testing.T) {
	s := &Sealed{}
	err := s.Load(t.Context())
	if !errors.Is(err, errSealedPaused) {
		t.Fatal(err)
	}
	c := &Coolstuffinc{disableRetail: true}
	err = c.Load(t.Context())
	if !errors.Is(err, mtgban.ErrBuylistLoad) {
		t.Fatal(err)
	}
}

func TestCatalogMagic(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	c, err := NewScraper(b)
	if err != nil {
		t.Fatal(err)
	}
	c.logCallback = t.Logf
	failed := false
	c.client = &http.Client{Transport: storeTransport(func(req *http.Request) (int, string) {
		q := req.URL.Query()
		if req.Method != "GET" || q.Get("game") != "mtg" || q.Get("scope") != "singles" || q.Get("stock") != "in" || q.Get("per_page") != "50" {
			t.Errorf("unexpected request %v", req.URL)
		}
		if q.Get("page") == "2" {
			if failed {
				return 200, "JavaScript is disabled"
			}
			return 200, catalogFixture("2", 2)
		}
		return 200, `<p class="pager-range">1–1 of 2 products</p>` + catalogRow
	})}
	err = c.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(c.inventory) != 2 || c.inventoryDate.IsZero() {
		t.Fatalf("inventory: %v", c.inventory)
	}
	for id, entries := range c.inventory {
		card, err := b.GetUUID(id)
		if err != nil || card.SetCode != "UNF" || card.Number != "61" || card.Foil != (entries[0].Conditions == mtgban.MP) {
			t.Errorf("wrong printing %s %v", id, err)
		}
	}
	before := c.inventoryDate
	failed = true
	err = c.Load(t.Context())
	if !errors.Is(err, mtgban.ErrInventoryLoad) || !c.inventoryDate.Equal(before) || len(c.inventory) != 2 {
		t.Fatalf("failed refresh changed the inventory: %v", err)
	}
}

func TestCatalogGames(t *testing.T) {
	for _, tc := range []struct {
		game                                         matcher.Game
		name, set, rarity, number, label, want, code string
	}{
		{matcher.GameOnePiece, "...I Want to Live!!", "EB01: Extra Booster Memorial Collection", "Common", "EB01-050", "Nonfoil", "EB01-050", "EB01"},
		{matcher.GameYuGiOh, `"A Case for K9"`, "Limited Pack World Championship 2026", "Secret Rare", "26LP-EN011", "Secret Rare", "26LP-EN011", "26LP"},
		{matcher.GamePokemon, "_____'s Pikachu", "Celebrations Classic Collection", "Classic Collection", "CC008", "Foil", "24", "CCC"},
		{matcher.GameRiftbound, "Abandon", "Unleashed", "Uncommon", "131", "Nonfoil", "131", "UNL"},
	} {
		t.Run(string(tc.game), func(t *testing.T) {
			b := gametest.Backend(t, tc.game)
			c, err := NewScraper(b)
			if err != nil {
				t.Fatal(err)
			}
			html := strings.NewReplacer("game=mtg", "game="+catalogGames[tc.game], "_____ _____ _____ Trespasser", tc.name, "Unfinity", tc.set, "Uncommon", tc.rarity, "#61", "#"+tc.number, "Nonfoil · Near Mint", tc.label+" · Near Mint", "2 in stock", "Out of stock").Replace(catalogRow)
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
			if err != nil {
				t.Fatal(err)
			}
			c.logCallback = t.Logf
			var id string
			err = c.catalogRows(catalogPage{cards: doc.Find("article")}, func(r responseChan) { id = r.cardID })
			if err != nil || id == "" {
				t.Fatalf("no match: %v", err)
			}
			card, err := b.GetUUID(id)
			if err != nil || card.Number != tc.want || card.SetCode != tc.code {
				t.Fatalf("got %s %v %v", id, card, err)
			}
			if tc.game == matcher.GameYuGiOh && card.Rarity != "secretrare" {
				t.Errorf("matched %s instead of Secret Rare", card.Rarity)
			}
		})
	}
}
