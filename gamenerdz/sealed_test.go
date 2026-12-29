package gamenerdz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"golang.org/x/time/rate"

	"github.com/mtgban/go-mtgban/internal/storepass"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// sealedBackend is a game of one set holding the named products, each under
// its name as uuid; ids gives some of them a storefront id.
func sealedBackend(t *testing.T, game matcher.Game, ids map[string]string, names ...string) *matcher.Backend {
	t.Helper()
	b := &matcher.Backend{
		Game:           game,
		UUIDs:          map[string]*matcher.CardObject{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets:           map[string]*matcher.Set{"SET": {Name: "Some Set", Code: "SET"}},
	}
	for _, name := range names {
		var identifiers map[string]string
		if ids[name] != "" {
			identifiers = map[string]string{sealedIDName: ids[name]}
		}
		b.AddSealed(name, name, "SET", "", identifiers)
	}
	b.SortSealed()
	b.IndexSets()
	return b
}

func TestSealedMatchProduct(t *testing.T) {
	for _, game := range []struct {
		name  matcher.Game
		ids   map[string]string
		names []string
		tests []struct {
			listed, want string
			via          mtgban.SealedVia
			reason       string
		}
	}{
		{
			matcher.GameMagic,
			map[string]string{"Aetherdrift Play Booster Box": "1"},
			[]string{
				"Aetherdrift Play Booster Box", "Bloomburrow Bundle", "Bloomburrow Commander Deck Peace Offering",
				"Bloomburrow Commander Deck (Set of 4)",
			},
			[]struct {
				listed, want string
				via          mtgban.SealedVia
				reason       string
			}{
				{"Anything the id names", "Aetherdrift Play Booster Box", mtgban.SealedByID, ""},
				{"Magic: The Gathering - Bloomburrow - Bundle", "Bloomburrow Bundle", mtgban.SealedByName, ""},
				{"Magic: The Gathering - Bloomburrow - Peace Offering - Commander Deck", "Bloomburrow Commander Deck Peace Offering", mtgban.SealedByName, ""},
				{"Magic: The Gathering - Bloomburrow - Bundle (Set of 2)", "", mtgban.SealedSkipped, sealedNoBundle},
				{"Magic: The Gathering: Aetherdrift - Play Booster Box", "", mtgban.SealedRefused, sealedHoldsOwnID},
				{"Magic: The Gathering Deep Cuts Unpainted Miniatures: Nahiri", "", mtgban.SealedSkipped, sealedOffShelf},
				{"Magic: The Gathering - Fblthp ARTY Deck Box", "", mtgban.SealedSkipped, sealedOffShelf},
			},
		},
		{
			matcher.GameLorcana,
			map[string]string{"Disney Lorcana: Fabled Booster Box": "99"},
			[]string{"Disney Lorcana: Azurite Sea Booster Box", "Disney Lorcana: Fabled Booster Box"},
			[]struct {
				listed, want string
				via          mtgban.SealedVia
				reason       string
			}{
				{"Disney Lorcana TCG: Azurite Sea - Booster Box (24)", "Disney Lorcana: Azurite Sea Booster Box", mtgban.SealedByName, ""},
				{"Disney Lorcana TCG: Fabled - Booster Box", "", mtgban.SealedRefused, sealedHoldsOwnID},
				{"Disney Lorcana TCG: Azurite Sea - Scar - Deck Box", "", mtgban.SealedSkipped, sealedOffShelf},
				{"Disney Lorcana TCG: Azurite Sea - Scar - Matte Card Sleeves (65)", "", mtgban.SealedSkipped, sealedOffShelf},
				{"Ultimate Guard: Azurite Sea Booster Box", "", mtgban.SealedSkipped, sealedOffShelf},
			},
		},
		{
			matcher.GameOnePiece, nil,
			[]string{"Two Legends Booster Box", "Starter Deck 25: BLUE Buggy", "Starter Deck 21: EX Gear 5"},
			[]struct {
				listed, want string
				via          mtgban.SealedVia
				reason       string
			}{
				{"One Piece TCG: Two Legends - Booster Box OP-08", "Two Legends Booster Box", mtgban.SealedByName, ""},
				{"One Piece TCG: (Blue) Buggy - Starter Deck ST-25", "Starter Deck 25: BLUE Buggy", mtgban.SealedByName, ""},
				{"One Piece TCG: EX Gear 5 - Starter Deck ST-21", "Starter Deck 21: EX Gear 5", mtgban.SealedByName, ""},
			},
		},
		{
			matcher.GamePokemon, nil,
			[]string{
				"Surging Sparks Booster Box", "Scarlet & Violet Booster Box", "Greninja ex Box",
				"Pokemon Trading Card Game Classic", "Darkness Ablaze Theme Deck",
				"Temporal Forces Elite Trainer Box [Set of 2]", "Temporal Forces Elite Trainer Box [Walking Wake]",
				"Black Bolt Tech Sticker Collection", "Holiday Calendar 2025",
			},
			[]struct {
				listed, want string
				via          mtgban.SealedVia
				reason       string
			}{
				{"Pokemon: Scarlet & Violet - Surging Sparks - Booster Box", "Surging Sparks Booster Box", mtgban.SealedByName, ""},
				{"Pokemon: Scarlet & Violet - Booster Box", "Scarlet & Violet Booster Box", mtgban.SealedByName, ""},
				{"Pokemon: 30th Celebration - Sylveon ex / Greninja ex Box", "", mtgban.SealedRefused, sealedTwoProducts},
				{"Pokemon: Pocket Comics - Classic", "", mtgban.SealedSkipped, sealedOffShelf},
				{"Pokemon: Black Bolt - Tech Sticker Collection", "Black Bolt Tech Sticker Collection", mtgban.SealedByName, ""},
				{"Pokemon: The Official Sticker Book of the Kanto Region", "", mtgban.SealedSkipped, sealedOffShelf},
				{"Pokemon: Gengar - Ceramic Ramen Bowl w/Chopsticks (20oz)", "", mtgban.SealedSkipped, sealedOffShelf},
				{"Pokemon: 2027 Mini Wall Calendar", "", mtgban.SealedSkipped, sealedOffShelf},
				{"Pokemon: Holiday Calendar 2025", "Holiday Calendar 2025", mtgban.SealedByName, ""},
				{"Pokemon: Scarlet & Violet - Volume 5", "", mtgban.SealedSkipped, sealedOffShelf},
				{"Pokemon: Anything Else - Classic", "", mtgban.SealedRefused, matcher.ErrCardDoesNotExist.Error()},
				{"Pokemon: Sword & Shield - Darkness Ablaze Theme Deck (Set of 2)", "", mtgban.SealedSkipped, sealedNoBundle},
				{"Pokemon: Scarlet & Violet - Temporal Forces - Elite Trainer Box (Set of 2)", "Temporal Forces Elite Trainer Box [Set of 2]", mtgban.SealedByName, ""},
			},
		},
	} {
		s, err := NewScraperSealed(sealedBackend(t, game.name, game.ids, game.names...))
		if err != nil {
			t.Fatal(err)
		}
		for i, test := range game.tests {
			id := int64(1000 + i)
			if test.via == mtgban.SealedByID {
				id = 1
			}
			got := s.matchProduct(GNProduct{ProductID: id, DisplayName: test.listed})
			if got.UUID != test.want || got.Via != test.via || got.Reason != test.reason {
				t.Errorf("%s %q = %+v, want %q %s %q", game.name, test.listed, got, test.want, test.via, test.reason)
			}
		}
	}
}

func TestSealedNotSealedByID(t *testing.T) {
	s, err := NewScraperSealed(sealedBackend(t, matcher.GamePokemon, nil))
	if err != nil {
		t.Fatal(err)
	}
	got := s.matchProduct(GNProduct{ProductID: 57367, DisplayName: "Pokemon: Trainer Mission"})
	if got.UUID != "" || got.Via != mtgban.SealedSkipped || got.Reason != sealedOffShelf {
		t.Errorf("a listed non-product = %+v, want an off-shelf skip", got)
	}
}

// sealedFeed serves one page of rows and the product pages held by id, failing
// the half named by broken and recording the words each request searched for.
type sealedFeed struct {
	rows   []GNProduct
	pages  map[string]string
	broken string
	words  map[string]bool
}

func (f *sealedFeed) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if r.URL.Path == "/products.php" {
		page := f.pages[q.Get("productId")]
		switch {
		case f.broken == modeRetail:
			http.Error(w, "lost", http.StatusBadRequest)
		case page == "":
			http.NotFound(w, r)
		default:
			_, _ = w.Write([]byte(page))
		}
		return
	}
	f.words[q.Get("product_line")+"/"+q.Get("q")] = true
	var response storepass.Response
	switch q.Get("page") {
	case "":
		response.Pages = 1
	case "1":
		if f.broken == modeBuylist {
			http.Error(w, "lost", http.StatusBadRequest)
			return
		}
		response.Products = f.rows
	}
	_ = json.NewEncoder(w).Encode(response)
}

func sealedScraper(t *testing.T, feed *sealedFeed) *Sealed {
	t.Helper()
	s, err := NewScraperSealed(sealedBackend(t, matcher.GameLorcana,
		map[string]string{
			"Disney Lorcana: Fabled Booster Box": "10", "Disney Lorcana: Ursula's Return Booster Box": "12",
			"Disney Lorcana: Into the Inklands Booster Box": "13", "Disney Lorcana: Archazia's Island Booster Box": "14",
		},
		"Disney Lorcana: Fabled Booster Box", "Disney Lorcana: Azurite Sea Booster Box",
		"Disney Lorcana: Ursula's Return Booster Box", "Disney Lorcana: Into the Inklands Booster Box",
		"Disney Lorcana: Archazia's Island Booster Box"))
	if err != nil {
		t.Fatal(err)
	}
	feed.words = map[string]bool{}
	server := httptest.NewServer(feed)
	t.Cleanup(server.Close)
	s.client = storepass.NewClient(server.URL, storeID, lineSealed)
	s.shop.host = server.URL
	s.shop.limiter = rate.NewLimiter(rate.Inf, 1)
	s.maxConcurrency = 1
	return s
}

func sealedRows() []GNProduct {
	fabled := GNProduct{ID: "a", ProductID: 10, DisplayName: "Disney Lorcana TCG: Fabled - Booster Box", Price: 100}
	azurite := GNProduct{ID: "b", ProductID: 11, DisplayName: "Disney Lorcana TCG: Azurite Sea - Booster Box (24)", Price: 200}
	fabled.BuyVariants = []GNBuyVariant{{ID: 7, OfferPrice: 50}}
	azurite.BuyVariants = []GNBuyVariant{{ID: 8, OfferPrice: 60, OfferHidden: true}}
	return []GNProduct{fabled, azurite}
}

// sealedPages holds a product in stock, one sold out and one in stock with no
// copy to sell; the store has no page of id 13.
func sealedPages(t *testing.T) map[string]string {
	t.Helper()
	page, err := os.ReadFile("testdata/product.html")
	if err != nil {
		t.Fatal(err)
	}
	soldOut := strings.Replace(string(page), `"instock":true`, `"instock":false`, 1)
	noCopy := strings.Replace(string(page), `"available_to_sell":23`, `"available_to_sell":0`, 1)
	return map[string]string{"10": string(page), "12": soldOut, "14": noCopy}
}

func TestSealedLoad(t *testing.T) {
	feed := &sealedFeed{rows: sealedRows(), pages: sealedPages(t)}
	s := sealedScraper(t, feed)
	err := s.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !feed.words["Sealed/Disney Lorcana TCG"] || len(feed.words) != 1 {
		t.Errorf("searched for %v", feed.words)
	}

	const uuid = "Disney Lorcana: Fabled Booster Box"
	retail := s.Inventory()[uuid]
	if len(s.Inventory()) != 1 || len(retail) != 1 {
		t.Fatalf("inventory = %v", s.Inventory())
	}
	if retail[0].Price != 179.97 || retail[0].Quantity != 23 || retail[0].OriginalID != "10" || retail[0].InstanceID != "WOCD3628" ||
		retail[0].URL != "https://www.gamenerdz.com/magic-the-gathering-foundations-play-booster-box" {
		t.Errorf("retail = %+v", retail[0])
	}
	offers := s.Buylist()[uuid]
	if len(s.Buylist()) != 1 || len(offers) != 1 {
		t.Fatalf("buylist = %v", s.Buylist())
	}
	if offers[0].BuyPrice != 50 || offers[0].PriceRatio != 50 || !strings.Contains(offers[0].URL, "product_line=Sealed") {
		t.Errorf("offer = %+v", offers[0])
	}
}

// A lost page keeps that half's record and timestamp untouched, and the other
// half still loads.
func TestSealedLoadLostPage(t *testing.T) {
	s := sealedScraper(t, &sealedFeed{rows: sealedRows(), broken: modeRetail})
	err := s.Load(context.Background())
	if !errors.Is(err, mtgban.ErrInventoryLoad) || errors.Is(err, mtgban.ErrBuylistLoad) {
		t.Fatalf("Load = %v, want the inventory's error alone", err)
	}
	if len(s.Inventory()) != 0 || !s.inventoryDate.IsZero() {
		t.Error("a lost page still dated or filled the inventory")
	}
	if len(s.Buylist()) != 1 || s.buylistDate.IsZero() {
		t.Error("the buylist did not load")
	}
}

func TestMatchSealedCatalog(t *testing.T) {
	rows := append(sealedRows(), GNProduct{ID: "c", ProductID: 9, DisplayName: "Disney Lorcana TCG: Scar - Playmat"})
	matches, err := sealedScraper(t, &sealedFeed{rows: rows}).matchSealedCatalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, match := range matches {
		got = append(got, fmt.Sprintf("%s %s", match.StoreID, match.Via))
	}
	if want := "9 skipped, 10 by id, 11 by name"; strings.Join(got, ", ") != want {
		t.Errorf("matches = %v, want %s", got, want)
	}

	_, err = sealedScraper(t, &sealedFeed{rows: sealedRows(), broken: modeBuylist}).matchSealedCatalog(context.Background())
	if err == nil {
		t.Error("a lost page was not an error")
	}
}
