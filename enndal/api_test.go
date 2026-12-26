package enndal

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"
)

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
		{"STA-MB-090-draft_set_booster-JP-NM-foil", code{"STA", "MB", "090", "draft_set_booster", "JP", "NM", "foil"}},
		{"BRR-RA-115-JP-NM-foil-serial", code{"BRR", "RA", "115", "", "JP", "NM", "foil_serial"}},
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
		{"(SLD-RU)Unstable Harmonics【No.478】【英語】Rhystic Study/リスティックの研究", "SLD", "Unstable Harmonics", nil},
		{"(BLC-MM)(BLC-MM)Hazel of the Rootbloom/根花のヘイゼル【No.0102】", "BLC", "Hazel of the Rootbloom", nil},
		{"(Promo-MOM-Platoken)【プラスチック製】Knight Token/騎士トークン【No.003】", "Promo", "【プラスチック製】Knight Token", nil},
	} {
		got, ok := parseTitle(tc.in)
		if !ok || got.Set != tc.set || got.Name != tc.name || !slices.Equal(got.Tags, tc.tags) {
			t.Errorf("parseTitle(%q) = %+v, want %s %q %q", tc.in, got, tc.set, tc.name, tc.tags)
		}
	}

	// A language in full-width brackets is read like a tag's.
	wanderer, _ := parseTitle("【Foil】(Promo-event)The Eternal Wanderer/永遠の放浪者（日本語）")
	if wanderer.Name != "The Eternal Wanderer" || wanderer.language() != "Japanese" {
		t.Errorf("read %q in %q, want The Eternal Wanderer in Japanese", wanderer.Name, wanderer.language())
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
	want := []storeEdition{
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
	if l.Rows[1] != (storeRow{"English PR", 199999, 1}) || l.Rows[2] != (storeRow{"Italian NM", 0, 2}) {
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

// A 429 holds for the exit IP, so the next try takes a new one without waiting
// out the Retry-After.
func TestBuylistClientMovesPastRefusedExit(t *testing.T) {
	seen := map[string]bool{}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen[r.RemoteAddr] = true
		if len(seen) == 1 {
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusTooManyRequests)
		}
	}))
	defer proxy.Close()
	link, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := newBuylistClient(link)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err = get(ctx, client, "http://buylist.example/")
	if err != nil || len(seen) != 2 {
		t.Errorf("got %v over %d connections, want an answer on the second", err, len(seen))
	}
}
