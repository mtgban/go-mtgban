package mtgban

import (
	"context"
	"testing"
	"time"
)

// bothSides is a scraper that sells and buys, with either record allowed to
// be empty - the shape of a store that stocks a category it does not buy.
type bothSides struct {
	inventory InventoryRecord
	buylist   BuylistRecord
}

func (s *bothSides) Load(context.Context) error { return nil }
func (s *bothSides) Inventory() InventoryRecord { return s.inventory }
func (s *bothSides) Buylist() BuylistRecord     { return s.buylist }

func (s *bothSides) Info() ScraperInfo {
	now := time.Now()
	// Stamped either way, the way every scraper in the tree stamps them.
	return ScraperInfo{
		Name:               "Fixture",
		Shorthand:          "FIX",
		InventoryTimestamp: &now,
		BuylistTimestamp:   &now,
	}
}

func entry() *InventoryEntry  { return &InventoryEntry{Conditions: NM, Price: 1, Quantity: 1} }
func bidEntry() *BuylistEntry { return &BuylistEntry{Conditions: NM, BuyPrice: 1} }

// TestUnfoldReadsTheRecords pins that a side holding nothing is not unfolded.
// What a scraper implements says what it is able to do, not what the store
// does today, and reading the interface alone made vendors of the games Cool
// Stuff Inc sells sealed for and buys none in - which the caller then refused
// for holding no data, failing the run over a store not buying something.
func TestUnfoldReadsTheRecords(t *testing.T) {
	for _, tt := range []struct {
		desc                     string
		inventory, buylist       bool
		wantSellers, wantVendors int
	}{
		{"a scraper with both records is both", true, true, 1, 1},
		{"one that sells what it does not buy is a seller alone", true, false, 1, 0},
		{"one that buys what it does not sell is a vendor alone", false, true, 0, 1},
		{"and one holding nothing is neither", false, false, 0, 0},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			s := &bothSides{inventory: InventoryRecord{}, buylist: BuylistRecord{}}
			if tt.inventory {
				if err := s.inventory.Add("uuid", entry()); err != nil {
					t.Fatal(err)
				}
			}
			if tt.buylist {
				if err := s.buylist.Add("uuid", bidEntry()); err != nil {
					t.Fatal(err)
				}
			}

			sellers, vendors := UnfoldScrapers([]Scraper{s})
			if len(sellers) != tt.wantSellers {
				t.Errorf("unfolded %d sellers, want %d", len(sellers), tt.wantSellers)
			}
			if len(vendors) != tt.wantVendors {
				t.Errorf("unfolded %d vendors, want %d", len(vendors), tt.wantVendors)
			}
		})
	}
}

// market sells for several sellers at once, each named on its entries.
type market struct {
	bothSides
	sellers []string
}

func (m *market) MarketNames() []string { return m.sellers }

func (m *market) InfoForScraper(name string) ScraperInfo {
	info := m.Info()
	info.Name = name
	return info
}

// marketTrader also buys for several vendors at once.
type marketTrader struct {
	market
	vendors []string
}

func (m *marketTrader) TraderNames() []string { return m.vendors }

// newMarketTrader holds two sellers and one vendor with entries, and names a
// seller and a vendor holding none.
func newMarketTrader(t *testing.T) *marketTrader {
	t.Helper()
	m := &marketTrader{
		market:  market{bothSides: bothSides{inventory: InventoryRecord{}, buylist: BuylistRecord{}}, sellers: []string{"A", "B", "C"}},
		vendors: []string{"X", "Y"},
	}
	for _, sale := range []struct {
		uuid, seller string
		price        float64
	}{{"u1", "A", 1}, {"u1", "B", 2}, {"u2", "A", 3}} {
		err := m.inventory.Add(sale.uuid, &InventoryEntry{Conditions: NM, Price: sale.price, Quantity: 1, SellerName: sale.seller})
		if err != nil {
			t.Fatal(err)
		}
	}
	err := m.buylist.Add("u1", &BuylistEntry{Conditions: NM, BuyPrice: 1, VendorName: "X"})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestUnfoldSplitsAMarket pins that a Market or Trader unfolds into one part
// per name holding entries, each with only its own entries and named for
// itself, and is not unfolded a second time as a single Seller or Vendor.
func TestUnfoldSplitsAMarket(t *testing.T) {
	sellers, vendors := UnfoldScrapers([]Scraper{newMarketTrader(t)})

	wantSellers := map[string]map[string]int{"A": {"u1": 1, "u2": 1}, "B": {"u1": 1}}
	if len(sellers) != len(wantSellers) {
		t.Fatalf("unfolded %d sellers, want %d", len(sellers), len(wantSellers))
	}
	for _, seller := range sellers {
		name := seller.Info().Name
		want, found := wantSellers[name]
		if !found {
			t.Errorf("unfolded seller %q, want only A and B", name)
			continue
		}
		inventory := seller.Inventory()
		if len(inventory) != len(want) {
			t.Errorf("seller %s holds %d uuids, want %d", name, len(inventory), len(want))
		}
		for uuid, entries := range inventory {
			if len(entries) != want[uuid] {
				t.Errorf("seller %s holds %d entries for %s, want %d", name, len(entries), uuid, want[uuid])
			}
			for _, entry := range entries {
				if entry.SellerName != name {
					t.Errorf("seller %s holds %s's entry for %s", name, entry.SellerName, uuid)
				}
			}
		}
	}

	if len(vendors) != 1 {
		t.Fatalf("unfolded %d vendors, want only X", len(vendors))
	}
	name := vendors[0].Info().Name
	if name != "X" {
		t.Errorf("unfolded vendor %q, want X", name)
	}
	buylist := vendors[0].Buylist()
	if len(buylist["u1"]) != 1 || len(buylist) != 1 {
		t.Errorf("vendor X holds %v, want its one entry for u1", buylist)
	}
}

// TestUnfoldMarketBesideASingleVendor pins that a Market whose buylist is the
// store's own unfolds that buylist as one Vendor under the store's info.
func TestUnfoldMarketBesideASingleVendor(t *testing.T) {
	m := &newMarketTrader(t).market
	sellers, vendors := UnfoldScrapers([]Scraper{m})
	if len(sellers) != 2 {
		t.Errorf("unfolded %d sellers, want A and B", len(sellers))
	}
	if len(vendors) != 1 {
		t.Fatalf("unfolded %d vendors, want the store's own", len(vendors))
	}
	name := vendors[0].Info().Name
	if name != "Fixture" {
		t.Errorf("unfolded vendor %q, want the store's own Fixture", name)
	}
}

// TestCountScrapers pins that the count, taken before Load, is every name a
// Market or Trader gives plus one for each single side, holding entries or not.
func TestCountScrapers(t *testing.T) {
	both := newMarketTrader(t)
	for _, tt := range []struct {
		desc                     string
		scrapers                 []Scraper
		wantSellers, wantVendors int
	}{
		{"a single store", []Scraper{&bothSides{}}, 1, 1},
		{"a market and trader", []Scraper{both}, 3, 2},
		{"a market beside its own buylist", []Scraper{&both.market}, 3, 1},
		{"all of them", []Scraper{&bothSides{}, both, &both.market}, 7, 4},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			sellers, vendors := CountScrapers(tt.scrapers)
			if sellers != tt.wantSellers || vendors != tt.wantVendors {
				t.Errorf("counted %d sellers and %d vendors, want %d and %d", sellers, vendors, tt.wantSellers, tt.wantVendors)
			}
		})
	}
}
