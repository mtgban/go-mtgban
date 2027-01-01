package mtgban

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func testScraperInfo() ScraperInfo {
	ts := time.Date(2026, 9, 5, 12, 0, 0, 0, time.UTC)
	return ScraperInfo{
		Name:               "Test Store",
		Shorthand:          "TS",
		CountryFlag:        "EU",
		Currency:           "EUR",
		CurrencyRate:       1.1734,
		InventoryTimestamp: &ts,
		BuylistTimestamp:   &ts,
	}
}

func testInventory(t *testing.T) InventoryRecord {
	t.Helper()
	inv := InventoryRecord{}
	add := func(cardID string, entry *InventoryEntry) {
		err := inv.Add(cardID, entry)
		if err != nil {
			t.Fatalf("add %s: %v", cardID, err)
		}
	}
	add("uuid-a", &InventoryEntry{Conditions: NM, Price: 10.5, Quantity: 2, URL: "u1"})
	add("uuid-a", &InventoryEntry{Conditions: SP, Price: 8, Quantity: 1, URL: "u2"})
	add("uuid-b", &InventoryEntry{Conditions: NM, Price: 3.25, Quantity: 7, URL: "u3"})
	return inv
}

func testBuylist(t *testing.T) BuylistRecord {
	t.Helper()
	bl := BuylistRecord{}
	add := func(cardID string, entry *BuylistEntry) {
		err := bl.Add(cardID, entry)
		if err != nil {
			t.Fatalf("add %s: %v", cardID, err)
		}
	}
	add("uuid-a", &BuylistEntry{Conditions: NM, BuyPrice: 5, Quantity: 4, URL: "b1"})
	add("uuid-c", &BuylistEntry{Conditions: NM, BuyPrice: 1.75, Quantity: 9, URL: "b2"})
	return bl
}

// A dump written by either writer has to come back through the reader
// exactly as it went in, one card at a time being an implementation
// detail of the decode and nothing the caller should see.
func TestReadSellerFromJSONRoundTrip(t *testing.T) {
	want := testInventory(t)
	var buf bytes.Buffer
	err := WriteSellerToJSON(NewSellerFromInventory(want, testScraperInfo()), &buf)
	if err != nil {
		t.Fatalf("write: %v", err)
	}

	seller, err := ReadSellerFromJSON(&buf)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	got := seller.Inventory()
	if !sameInventory(got, want) {
		t.Errorf("inventory did not round-trip:\n got %v\nwant %v", got, want)
	}
	info := seller.Info()
	if info.Shorthand != "TS" || info.Currency != "EUR" || info.CurrencyRate != 1.1734 {
		t.Errorf("info did not round-trip: %+v", info)
	}
}

// Every price a store quotes comes back from its USD conversion unchanged.
func TestLocalPrice(t *testing.T) {
	for _, tt := range []struct {
		currency string
		rate     float64
		units    float64
	}{
		{"CAD", 0.7312894, 100},
		{"EUR", 1.1734091, 100},
		{"GBP", 1.3478213, 100},
		{"JPY", 0.0063871, 1},
	} {
		info := ScraperInfo{Currency: tt.currency, CurrencyRate: tt.rate}
		for i := range 100000 {
			want := float64(i) / tt.units
			got, ok := info.LocalPrice(want * tt.rate)
			if !ok || got != want {
				t.Fatalf("%s: LocalPrice(%v * rate) = %v, %v", tt.currency, want, got, ok)
			}
		}
	}

	for _, info := range []ScraperInfo{{}, {Currency: "CAD"}} {
		got, ok := info.LocalPrice(10)
		if ok {
			t.Errorf("LocalPrice on %q at %v = %v, want none", info.Currency, info.CurrencyRate, got)
		}
	}
}

// A graded seller comes back with its flag, and each slab with its label;
// a raw copy beside them comes back with none.
func TestReadSellerFromJSONRoundTripsSlabs(t *testing.T) {
	want := InventoryRecord{}
	for _, entry := range []*InventoryEntry{
		{Conditions: NM, Price: 400, InstanceID: "1", Slab: &Slab{Grader: "BGS", Score: 9.5, Label: "Black Label"}},
		{Conditions: NM, Price: 90, InstanceID: "2", Slab: &Slab{}},
		{Conditions: SP, Price: 4, InstanceID: "3"},
	} {
		err := want.Add("uuid-a", entry)
		if err != nil {
			t.Fatalf("add: %v", err)
		}
	}
	info := testScraperInfo()
	info.GradedMode = true

	var buf bytes.Buffer
	err := WriteSellerToJSON(NewSellerFromInventory(want, info), &buf)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	seller, err := ReadSellerFromJSON(&buf)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	got := seller.Inventory()
	if !sameInventory(got, want) {
		t.Errorf("inventory did not round-trip:\n got %v\nwant %v", got, want)
	}
	if !seller.Info().GradedMode {
		t.Errorf("GradedMode did not round-trip: %+v", seller.Info())
	}
}

func TestSellerJSONAuctionMode(t *testing.T) {
	write := func(info ScraperInfo) string {
		var buf bytes.Buffer
		err := WriteSellerToJSON(NewSellerFromInventory(InventoryRecord{}, info), &buf)
		if err != nil {
			t.Fatalf("write: %v", err)
		}
		return buf.String()
	}

	info := testScraperInfo()
	info.AuctionMode = true
	dump := write(info)
	if !strings.Contains(dump, `"auction":true`) {
		t.Errorf("auction key missing from %s", dump)
	}
	seller, err := ReadSellerFromJSON(strings.NewReader(dump))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !seller.Info().AuctionMode {
		t.Errorf("AuctionMode did not round-trip: %+v", seller.Info())
	}

	dump = write(testScraperInfo())
	if strings.Contains(dump, `"auction"`) {
		t.Errorf("auction key written for a store: %s", dump)
	}
	seller, err = ReadSellerFromJSON(strings.NewReader(dump))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if seller.Info().AuctionMode {
		t.Errorf("a dump without the key read as an auction: %+v", seller.Info())
	}

	// A dump as an older writer produced it, by hand: no auction key at all.
	old := `{"info":{"name":"Old Store","shorthand":"OS","graded":true,"game":"magic"},` +
		`"inventory":{}}`
	seller, err = ReadSellerFromJSON(strings.NewReader(old))
	if err != nil {
		t.Fatalf("read old dump: %v", err)
	}
	if seller.Info().AuctionMode || !seller.Info().GradedMode || seller.Info().Name != "Old Store" {
		t.Errorf("old-format dump misread: %+v", seller.Info())
	}
}

func TestReadVendorFromJSONRoundTrip(t *testing.T) {
	want := testBuylist(t)
	var buf bytes.Buffer
	err := WriteVendorToJSON(NewVendorFromBuylist(want, testScraperInfo()), &buf)
	if err != nil {
		t.Fatalf("write: %v", err)
	}

	vendor, err := ReadVendorFromJSON(&buf)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	got := vendor.Buylist()
	if !sameBuylist(got, want) {
		t.Errorf("buylist did not round-trip:\n got %v\nwant %v", got, want)
	}
}

// WriteScraperToJSON emits both sides for a Market, and each reader has
// to pick out its own without tripping over the other.
func TestReadFromJSONBothSidesPresent(t *testing.T) {
	inv, bl := testInventory(t), testBuylist(t)
	encoded, err := json.Marshal(scraperJSON{
		Info:      testScraperInfo(),
		Inventory: inv,
		Buylist:   bl,
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	raw := string(encoded)

	seller, err := ReadSellerFromJSON(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("read seller: %v", err)
	}
	if !sameInventory(seller.Inventory(), inv) {
		t.Error("seller side did not round-trip from a both-sided dump")
	}

	vendor, err := ReadVendorFromJSON(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("read vendor: %v", err)
	}
	if !sameBuylist(vendor.Buylist(), bl) {
		t.Error("vendor side did not round-trip from a both-sided dump")
	}
}

// A side the writer left out stays absent rather than becoming empty,
// and a key a later writer adds is read past rather than failing.
func TestReadFromJSONSkipsWhatItDoesNotKnow(t *testing.T) {
	raw := `{"info":{"shorthand":"TS"},"future_field":{"a":[1,2,3]},` +
		`"inventory":{"uuid-a":[{"conditions":"NM","price":1.5,"quantity":1}]},` +
		`"another":"ignored"}`

	seller, err := ReadSellerFromJSON(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(seller.Inventory()) != 1 {
		t.Errorf("inventory = %v, want one card", seller.Inventory())
	}

	vendor, err := ReadVendorFromJSON(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if vendor.Buylist() != nil {
		t.Errorf("buylist = %v, want nil for a dump that carries none", vendor.Buylist())
	}
}

func TestReadFromJSONRejectsMalformed(t *testing.T) {
	for _, raw := range []string{``, `{`, `{"inventory":`, `{"inventory":{"a":[}}`, `not json`} {
		_, err := ReadSellerFromJSON(strings.NewReader(raw))
		if err == nil {
			t.Errorf("%q: want an error, got none", raw)
		}
	}
}

// A side written as null is a side with nothing in it: that is how a nil
// map marshals, and the reader has to take it back the way a whole-file
// Decode does.
func TestReadFromJSONAcceptsANullSide(t *testing.T) {
	raw := `{"info":{"shorthand":"TS"},"inventory":null,"buylist":null}`
	seller, err := ReadSellerFromJSON(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(seller.Inventory()) != 0 {
		t.Errorf("inventory = %v, want nothing", seller.Inventory())
	}
}

// WriteScraperToJSON writes whichever sides the scraper has, so a store that
// both sells and buys lands in one file the readers each take their half of.
func TestWriteScraperToJSONWritesBothSides(t *testing.T) {
	scraper := &bothSides{inventory: testInventory(t), buylist: testBuylist(t)}

	var buf bytes.Buffer
	err := WriteScraperToJSON(scraper, &buf)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	raw := buf.String()

	seller, err := ReadSellerFromJSON(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("read seller: %v", err)
	}
	if !sameInventory(seller.Inventory(), scraper.inventory) {
		t.Error("the inventory side did not round-trip")
	}

	vendor, err := ReadVendorFromJSON(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("read vendor: %v", err)
	}
	if !sameBuylist(vendor.Buylist(), scraper.buylist) {
		t.Error("the buylist side did not round-trip")
	}
}

// A scraper stamps both timestamps whatever it collected, so the stamp of a
// side that came back empty is dropped on the way out: that is what lets a
// reader tell a side nobody collected from one collected and found empty.
func TestWriteScraperToJSONDropsTheTimestampOfAnEmptySide(t *testing.T) {
	for _, tc := range []struct {
		name         string
		scraper      *bothSides
		wantSellerTS bool
		wantVendorTS bool
	}{
		{"sells and buys", &bothSides{inventory: testInventory(t), buylist: testBuylist(t)}, true, true},
		{"sells only", &bothSides{inventory: testInventory(t)}, true, false},
		{"buys only", &bothSides{buylist: testBuylist(t)}, false, true},
		{"collected nothing", &bothSides{}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			err := WriteScraperToJSON(tc.scraper, &buf)
			if err != nil {
				t.Fatalf("write: %v", err)
			}

			var got scraperJSON
			err = json.Unmarshal(buf.Bytes(), &got)
			if err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if (got.Info.InventoryTimestamp != nil) != tc.wantSellerTS {
				t.Errorf("inventory timestamp present = %v, want %v", got.Info.InventoryTimestamp != nil, tc.wantSellerTS)
			}
			if (got.Info.BuylistTimestamp != nil) != tc.wantVendorTS {
				t.Errorf("buylist timestamp present = %v, want %v", got.Info.BuylistTimestamp != nil, tc.wantVendorTS)
			}
		})
	}
}

// A scraper that only sells is written without a buylist key at all, and the
// timestamp of the side it does not have goes with it.
func TestWriteScraperToJSONWritesOnlyTheSidesTheScraperHas(t *testing.T) {
	var buf bytes.Buffer
	err := WriteScraperToJSON(NewSellerFromInventory(testInventory(t), testScraperInfo()), &buf)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if strings.Contains(buf.String(), `"buylist"`) {
		t.Errorf("a seller was written with a buylist key:\n%s", buf.String())
	}
	if strings.Contains(buf.String(), `"buylist_ts"`) {
		t.Errorf("a seller was written with a buylist timestamp:\n%s", buf.String())
	}

	buf.Reset()
	err = WriteScraperToJSON(NewVendorFromBuylist(testBuylist(t), testScraperInfo()), &buf)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if strings.Contains(buf.String(), `"inventory"`) {
		t.Errorf("a vendor was written with an inventory key:\n%s", buf.String())
	}
	if strings.Contains(buf.String(), `"inventory_ts"`) {
		t.Errorf("a vendor was written with an inventory timestamp:\n%s", buf.String())
	}
}

// The decode walks the dump token by token rather than handing it all to
// Decode, so a shape that is valid JSON but not a dump has to be refused
// where the walk reaches it instead of read as far as it parses, and named
// for what it is rather than read past an unchecked opening to fail on the
// next token, or on a bare EOF, with nothing said about the file.
func TestReadFromJSONRejectsWhatIsNotADump(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{`[1,2]`, "dump holds ["},
		{`"dump"`, "dump holds dump"},
		{`{"inventory":[1,2]}`, "record holds ["},
		{`{"buylist":[1,2]}`, "record holds ["},
		{`{"inventory":5}`, "record holds 5"},
		{`{"buylist":"none"}`, "record holds none"},
	} {
		_, err := ReadSellerFromJSON(strings.NewReader(tc.raw))
		if err == nil {
			t.Errorf("%q: want an error, got none", tc.raw)
			continue
		}
		if errors.Is(err, io.EOF) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: error %q does not say %q", tc.raw, err, tc.want)
		}
	}
}

func TestReadVendorFromJSONRejectsMalformed(t *testing.T) {
	for _, raw := range []string{``, `{`, `{"buylist":`, `{"buylist":{"a":[}}`, `not json`} {
		_, err := ReadVendorFromJSON(strings.NewReader(raw))
		if err == nil {
			t.Errorf("%q: want an error, got none", raw)
		}
	}
}

// A dump that stops mid-token is a download that did not finish, and the walk
// has to report it where it runs out rather than keep what it read.
func TestReadFromJSONRejectsATruncatedDump(t *testing.T) {
	for _, raw := range []string{
		`{"info`,
		`{"inventory":{"uuid`,
		`{"buylist":{"uuid`,
	} {
		_, err := ReadSellerFromJSON(strings.NewReader(raw))
		if err == nil {
			t.Errorf("%q: want an error, got none", raw)
		}
	}
}
