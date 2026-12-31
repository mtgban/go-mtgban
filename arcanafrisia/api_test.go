package arcanafrisia

import (
	"os"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

const testHeader = `"card_name","set_code","collector_number","unit_price_eur","buy_limit","quantity_limits_json"` + "\n"

func TestParseBuylistCutFeed(t *testing.T) {
	rows := `"Rule of Law","mrd","19","0.75","2","[{""key"":""a"",""maxBuy"":2}]"` + "\n" +
		`"Arcane Signet","eld","331","0.46","6","[{""key"":""b"",""maxBuy"":6}]"` + "\n"
	cut := `"Sol Ring","c21","263","1.10","4","[{""key"":""c"",""ma`

	cards, wasCut, err := parseBuylist([]byte(testHeader + rows))
	if err != nil || len(cards) != 2 || wasCut {
		t.Fatalf("clean feed: got %d cards, cut %v, err %v", len(cards), wasCut, err)
	}

	cards, wasCut, err = parseBuylist([]byte(testHeader + rows + cut))
	if err != nil || len(cards) != 2 || !wasCut {
		t.Fatalf("cut feed: got %d cards, cut %v, err %v", len(cards), wasCut, err)
	}
}

// TestParseSetPage reads a set page holding a foil, a price over a thousand, a
// card bought only below NM and two the store takes no copy of.
func TestParseSetPage(t *testing.T) {
	file, err := os.Open("testdata/set.html")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	doc, err := goquery.NewDocumentFromReader(file)
	if err != nil {
		t.Fatal(err)
	}

	cards, listed, total, err := parseSetPage(doc)
	if err != nil || listed != 5 || total != 5 || len(cards) != 3 {
		t.Fatalf("got %d offers of %d listed out of %d, err %v", len(cards), listed, total, err)
	}
	want := []Card{
		{ScryfallID: "362e20d5-5e7f-4367-86d0-ac5fc556682d", Condition: "NM", Finish: "foil", PriceEUR: 3.75, BuyLimit: 2},
		{ScryfallID: "25b0b816-0583-44aa-9dc5-f3ff48993a51", Condition: "NM", Finish: "normal", PriceEUR: 1151.40, BuyLimit: 4},
		{ScryfallID: "bc9cc9f7-f434-4f6d-9777-e7908bb6832c", Condition: "EX", Finish: "normal", PriceEUR: 0.37, BuyLimit: 6},
	}
	for i, card := range cards {
		got := Card{ScryfallID: card.ScryfallID, Condition: card.Condition, Finish: card.Finish, PriceEUR: card.PriceEUR, BuyLimit: card.BuyLimit}
		if got != want[i] {
			t.Errorf("offer %d: got %+v, want %+v", i, got, want[i])
		}
	}

	// The feed only fills in what the pages do not show
	feed := []Card{
		{ScryfallID: want[0].ScryfallID, Finish: "foil", Condition: "NM", PriceEUR: 9},
		{ScryfallID: want[0].ScryfallID, Finish: "foil", Condition: "EX"},
		{ScryfallID: want[0].ScryfallID, Finish: "normal", Condition: "NM"},
	}
	merged := withFeed(cards, feed)
	if len(merged) != 5 || merged[0].PriceEUR != 3.75 {
		t.Errorf("merged %d offers, first at %v", len(merged), merged[0].PriceEUR)
	}
}
