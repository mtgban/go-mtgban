package abugames

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// TestSealedPricesTheProductsFiledUnderAnID loads a page holding a product
// sold and bought, one neither, one only sold and one the datastore does not
// file: the cash and the credit offer go to their own vendors.
func TestSealedPricesTheProductsFiledUnderAnID(t *testing.T) {
	page, err := os.ReadFile("testdata/sealed_page.json")
	if err != nil {
		t.Fatal(err)
	}
	b := matcher.NewBackend()
	b.Sets["10E"] = &matcher.Set{Code: "10E", Name: "Tenth Edition"}
	b.AddSealed("box", "Tenth Edition Booster Box", "10E", "", map[string]string{"abuId": "1107726"})
	b.AddSealed("pack", "Tenth Edition Booster Pack", "10E", "", map[string]string{"abuId": "1100051"})
	b.AddSealed("fat", "Tenth Edition Fat Pack", "10E", "", map[string]string{"abuId": "1100042"})

	abu := NewScraperSealed(b)
	abu.client = &ABUClient{client: &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(page)), Header: make(http.Header)}, nil
	})}}
	err = abu.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if len(abu.inventory) != 3 {
		t.Errorf("inventory holds %v, want the box, the fat pack and the fresh pack", abu.inventory)
	}
	pack := abu.inventory["pack"]
	if len(pack) != 1 || pack[0].Price != 34.99 || pack[0].Quantity != 3 || pack[0].OriginalID != "1100052" {
		t.Errorf("pack the loose twin neither sells nor buys sold as %+v, want the fresh English pack", pack)
	}
	box := abu.inventory["box"]
	if len(box) != 1 || box[0].Price != 899.99 || box[0].Quantity != 2 || box[0].OriginalID != "1107726" ||
		!strings.HasPrefix(box[0].URL, "https://abugames.com/magic-the-gathering/packs?") {
		t.Errorf("box sold as %+v", box)
	}
	fat := abu.inventory["fat"]
	if len(fat) != 1 || fat[0].Price != 59.99 || fat[0].Quantity != 4 {
		t.Errorf("fat pack sold as %+v", fat)
	}

	if len(abu.buylist) != 1 {
		t.Errorf("buylist holds %v, want the box alone", abu.buylist)
	}
	offers := map[string]float64{}
	for _, entry := range abu.buylist["box"] {
		offers[entry.VendorName] = entry.BuyPrice
		if entry.Quantity != 2 || !strings.HasPrefix(entry.URL, "https://abugames.com/buylist/packs?") {
			t.Errorf("box bought as %+v", entry)
		}
	}
	if len(offers) != 2 || offers["ABU Games"] != 491.4 || offers["ABU Games (credit)"] != 810 {
		t.Errorf("box offers = %v, want 491.4 cash and 810 credit", offers)
	}
}
