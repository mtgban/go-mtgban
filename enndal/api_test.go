package enndal

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestParseCollections(t *testing.T) {
	body, err := os.ReadFile("testdata/collections.json")
	if err != nil {
		t.Fatal(err)
	}
	collections, err := parseCollections(body)
	if err != nil {
		t.Fatal(err)
	}
	want := []Collection{
		{"30th-anniversary-edition", "30th Anniversary Edition", 0},
		{"all", "All", 83449},
		{"book-promo", "Book Promo", 24},
	}
	if !slices.Equal(collections, want) {
		t.Errorf("got %+v, want %+v", collections, want)
	}
}

func TestParseProducts(t *testing.T) {
	body, err := os.ReadFile("testdata/products.json")
	if err != nil {
		t.Fatal(err)
	}
	products, err := parseProducts(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 3 {
		t.Fatalf("got %d products, want 3", len(products))
	}
	p := products[1]
	want := BuylistVariant{ID: 50837349794077, SKU: "ECL-MW-0004-EN-NM-normal", Price: "250", Available: true}
	if p.Handle != "00002-2-ecl-mw-0004-en-nm-normal" || len(p.Variants) != 1 || p.Variants[0] != want {
		t.Errorf("second product read as %+v", p)
	}

	_, err = parseProducts([]byte("<html></html>"))
	if err == nil {
		t.Error("a page that is not JSON parsed")
	}
}

func TestParseCode(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want code
	}{
		{"ECL-MW-0004-EN-NM-normal", code{"ECL", "MW", "0004", "", "EN", "NM", "normal"}},
		{"TRK-MW-0007-JP-normal", code{"TRK", "MW", "0007", "", "JP", "", "normal"}},
		{"FEM-CW-007b-EN-NM-normal", code{"FEM", "CW", "007b", "", "EN", "NM", "normal"}},
		{"MPS_AKH-MM-0001-EN-NM-foil", code{"MPS_AKH", "MM", "0001", "", "EN", "NM", "foil"}},
		{"Promo-Judge-1-001-EN-NM-foil", code{"Promo", "Judge-1", "001", "", "EN", "NM", "foil"}},
		{"TRK-PLAYPROMO-RR-0005-EN-NM-normal", code{"TRK", "PLAYPROMO-RR", "0005", "", "EN", "NM", "normal"}},
		{"MED-MM-GR1-EN-NM-foil", code{"MED", "MM", "GR1", "", "EN", "NM", "foil"}},
		{"POR-CL-196s-CS-NM-normal", code{"POR", "CL", "196s", "", "CS", "NM", "normal"}},
		{"WAR-RC-002-alternate_art+-NM-foil", code{"WAR", "RC", "002★", "alternate_art", "", "NM", "foil"}},
		{"NEO-MW-303-collector_booster-JP-NM-foil", code{"NEO", "MW", "303", "collector_booster", "JP", "NM", "foil"}},
		{"ONS-RL-321-en-NM-foil", code{"ONS", "RL", "321", "", "EN", "NM", "foil"}},
		{"SLC-RW-0056-normal", code{"SLC", "RW", "0056", "", "", "", "normal"}},
		{"promo-PLG21_003-EN-NM-foil", code{"Promo", "PLG21", "003", "", "EN", "NM", "foil"}},
	} {
		got, ok := parseCode(tc.in)
		if !ok || got != tc.want {
			t.Errorf("parseCode(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}
	_, ok := parseCode("IND-10336991")
	if ok {
		t.Error("a one-off listing's code parsed")
	}
}

func TestParseTitle(t *testing.T) {
	for _, tc := range []struct {
		in, set, name string
		tags          []string
	}{
		{"(ECL-MW)Ajani, Outland Chaperone/辺境地の御目付役、アジャニ【英語】", "ECL", "Ajani, Outland Chaperone", nil},
		{"(10E-RW)Angelic Chorus/天使の合唱", "10E", "Angelic Chorus", nil},
		{"【Foil】(OGW-Promo-Launch)Endbringer/終末を招くもの", "OGW", "Endbringer", []string{"Foil"}},
		{"(GRN-RS)Assure/確証 + Assemble/確立", "GRN", "Assure // Assemble", nil},
		{"(HOB-UR)Gloin the Mighty // Easy Pickings/力強き者、グローイン", "HOB", "Gloin the Mighty // Easy Pickings", nil},
		{"(ARN-UW)Shahrazad", "ARN", "Shahrazad", nil},
		{"(LEA-CL)Forest/森(A)", "LEA", "Forest", nil},
		{"(SLD-RM)Lightning Bolt/稲妻【No.003】", "SLD", "Lightning Bolt", nil},
	} {
		got, ok := parseTitle(tc.in)
		if !ok || got.Set != tc.set || got.Name != tc.name || !slices.Equal(got.Tags, tc.tags) {
			t.Errorf("parseTitle(%q) = %+v, want %s %q %q", tc.in, got, tc.set, tc.name, tc.tags)
		}
	}
}

func TestParseEditions(t *testing.T) {
	f, err := os.Open("testdata/product_list.html")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	editions, err := parseEditions(f)
	if err != nil {
		t.Fatal(err)
	}
	want := []Edition{
		{"3006", "★2026★ MTGお楽しみ開封セット"},
		{"2961", "マジック・ザ・ギャザリング | スター・トレック"},
		{"698", "Featured Products"},
	}
	if !slices.Equal(editions, want) {
		t.Errorf("got %q, want %q", editions, want)
	}
}

func TestParseStorePage(t *testing.T) {
	body, err := os.ReadFile("testdata/product_list.html")
	if err != nil {
		t.Fatal(err)
	}
	listings, count, err := parseStorePage(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if count != 1431 || len(listings) != 2 {
		t.Fatalf("got %d listings of %d, want 2 of 1431", len(listings), count)
	}
	l := listings[1]
	if l.ID != "35979" || l.Code != "ARN-UL-076-EN-NM-normal" || l.Title != "(ARN-UL)Library of Alexandria" || len(l.Rows) != 3 {
		t.Fatalf("second listing read as %+v", l)
	}
	if l.Rows[1] != (Row{"English PR", 199999, 1}) || l.Rows[2] != (Row{"Italian NM", 0, 2}) {
		t.Errorf("rows read as %+v", l.Rows)
	}

	moved := bytes.ReplaceAll(body, []byte(`class="attention"`), []byte(`class="count"`))
	_, _, err = parseStorePage(bytes.NewReader(moved))
	if err == nil {
		t.Error("a page listing products with no count parsed")
	}
}

func TestParseRow(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want row
	}{
		{"English NM", row{"", "English", "NM", ""}},
		{"Chinese Simplified EX", row{"", "Chinese Simplified", "EX", ""}},
		{"English NM (Partially Matte)", row{"", "English", "NM", "Partially Matte"}},
		{"プロモパック版(Japanese) NM", row{"プロモパック版", "Japanese", "NM", ""}},
	} {
		got, ok := parseRow(tc.in)
		if !ok || got != tc.want {
			t.Errorf("parseRow(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}
	_, ok := parseRow("Japanese版")
	if ok {
		t.Error("a sealed product's row parsed")
	}
}

func TestParseProxy(t *testing.T) {
	for raw, want := range map[string]string{
		" user-u:p@dc.example ":    "http://user-u:p@dc.example:8000",
		"socks5://dc.example:1080": "socks5://dc.example:1080",
	} {
		proxy, err := parseProxy(raw)
		if err != nil || proxy.String() != want {
			t.Errorf("%q gave %v, %v; want %s", raw, proxy, err, want)
		}
	}
	proxy, err := parseProxy("")
	if err != nil || proxy != nil {
		t.Errorf("no proxy gave %v, %v", proxy, err)
	}
	for _, raw := range []string{"ftp://u:secret@dc.example", "http://u:secret@", "http://u:secret@dc.example:80%zz"} {
		_, err := parseProxy(raw)
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%q gave %v, want a refusal without the password", raw, err)
		}
	}
}
