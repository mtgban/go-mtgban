package abugames

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// TestPictureCardGradedByPlainProduct checks that an NM picture card of
// Revised Goblin King reads as SP while its plain product has a MINT copy on
// sale, whichever of the two the walk meets first, and as NM otherwise.
func TestPictureCardGradedByPlainProduct(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	card := `"display_title":"Goblin King","simple_title":"Goblin King","magic_edition_sort":"Revised","layout":"Normal","rarity":"Rare","language":["English"],"title":"English","card_number":"155","scryfall_id":["e3094187-d666-414b-a1fd-ae0ef55c3fcb"]`
	mint := `{"groupValue":"200","doclist":{"docs":[{"id":"1","product_id":"200","condition":"MINT","price":12,"sub_qty":1,` + card + `}]}}`
	soldOut := strings.Replace(mint, `"sub_qty":1`, `"sub_qty":0`, 1)
	picture := `{"groupValue":"PID","doclist":{"docs":[{"id":"2","product_id":"PID","parent_id":[200],"condition":"NM","price":9,"quantity":1,"magic_features":["Actual Picture Card"],"complete_description":"picture of the actual card",` + card + `}]}}`
	before := strings.ReplaceAll(picture, "PID", "100")
	after := strings.ReplaceAll(picture, "PID", "300")

	tests := []struct {
		name   string
		groups []string
		want   mtgban.Condition
	}{
		{"picture first", []string{before, mint}, mtgban.SP},
		{"picture last", []string{mint, after}, mtgban.SP},
		{"no MINT on sale", []string{soldOut, after}, mtgban.NM},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page := `{"grouped":{"product_id":{"groups":[` + strings.Join(tt.groups, ",") + `]}}}`
			abu := NewScraper(b)
			abu.client.client = &http.Client{Transport: catalogTransport(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(page)), Header: make(http.Header)}, nil
			})}
			err := abu.Load(context.Background())
			if err != nil {
				t.Fatal(err)
			}

			var got []mtgban.Condition
			for _, entries := range abu.Inventory() {
				for _, entry := range entries {
					got = append(got, entry.Conditions)
				}
			}
			if len(got) != 1 || got[0] != tt.want {
				t.Errorf("picture card graded %q, want one %s", got, tt.want)
			}
		})
	}
}
