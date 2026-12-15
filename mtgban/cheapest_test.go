package mtgban

import (
	"maps"
	"math"
	"testing"
)

// TestAddCheapestPerSeller pins that each seller keeps its cheapest offer per
// condition, holding the copies of every offer of its own.
func TestAddCheapestPerSeller(t *testing.T) {
	inventory := InventoryRecord{}
	for _, entry := range []InventoryEntry{
		{Conditions: NM, Price: 10, Available: 2, SellerName: "Market"},
		{Conditions: NM, Price: 11, Available: 3, SellerName: "Market"},
		{Conditions: NM, Price: 13, Available: 4, SellerName: "Zero", Bundle: true},
		{Conditions: NM, Price: 15, Available: 1, SellerName: "1DR", Bundle: true},
		{Conditions: NM, Price: 12, Available: 2, SellerName: "Zero", Bundle: true},
		{Conditions: SP, Price: 9, Available: 1, SellerName: "Market"},
	} {
		err := inventory.AddCheapest("uuid", &entry)
		if err != nil {
			t.Error(err)
		}
	}

	type key struct {
		seller string
		cond   Condition
	}
	type kept struct {
		price     float64
		available int
	}
	got := map[key]kept{}
	for _, entry := range inventory["uuid"] {
		got[key{entry.SellerName, entry.Conditions}] = kept{entry.Price, entry.Available}
	}
	want := map[key]kept{
		{"Market", NM}: {10, 5},
		{"Market", SP}: {9, 1},
		{"Zero", NM}:   {12, 6},
		{"1DR", NM}:    {15, 1},
	}
	if len(inventory["uuid"]) != len(want) || !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", inventory["uuid"], want)
	}
}

// TestAddCheapestInAnyOrder pins that the cheapest offer is kept with its own
// link and ids whichever arrives first, that the lower OriginalID breaks a
// tie, and that the entries stay sorted cheapest first.
func TestAddCheapestInAnyOrder(t *testing.T) {
	offers := []InventoryEntry{
		{Price: 9, Quantity: 1, Available: 1, SellerName: "Zero", OriginalID: "1", InstanceID: "10", URL: "z"},
		{Price: 12, Quantity: 2, Available: 2, SellerName: "Market", OriginalID: "75164", InstanceID: "100", URL: "a"},
		{Price: 13, Quantity: 1, Available: 1, SellerName: "Market", OriginalID: "75164", InstanceID: "101", URL: "a"},
		{Price: 8, Quantity: 3, Available: 3, SellerName: "Market", OriginalID: "69769", InstanceID: "200", URL: "b"},
		{Price: 8, Quantity: 4, Available: 4, SellerName: "Market", OriginalID: "75164", InstanceID: "102", URL: "a"},
	}
	for _, order := range [][]int{{0, 1, 2, 3, 4}, {0, 3, 4, 1, 2}, {4, 3, 2, 1, 0}} {
		inventory := InventoryRecord{}
		for _, i := range order {
			entry := offers[i]
			err := inventory.AddCheapest("uuid", &entry)
			if err != nil {
				t.Error(err)
			}
		}
		entries := inventory["uuid"]
		if len(entries) != 2 {
			t.Fatalf("order %v: got %d entries, want 2", order, len(entries))
		}
		got := entries[0]
		if got.SellerName != "Market" || got.Price != 8 || got.InstanceID != "200" ||
			got.OriginalID != "69769" || got.URL != "b" || got.Quantity != 3 || got.Available != 10 {
			t.Errorf("order %v: first entry %+v, want 69769's offer at 8 holding 10", order, got)
		}
		if entries[1].Price != 9 {
			t.Errorf("order %v: second entry %+v, want the Zero offer at 9", order, entries[1])
		}
	}
}

// TestAddCheapestKeepsEverySlab pins that a slab neither replaces nor is
// replaced by another offer, a raw copy's included.
func TestAddCheapestKeepsEverySlab(t *testing.T) {
	inventory := InventoryRecord{}
	for _, entry := range []InventoryEntry{
		{Conditions: NM, Price: 90, Available: 1, InstanceID: "1", Slab: &Slab{Grader: "PSA", Score: 10}},
		{Conditions: NM, Price: 80, Available: 1, InstanceID: "2", Slab: &Slab{Grader: "PSA", Score: 10}},
		{Conditions: NM, Price: 5, Available: 1, InstanceID: "3"},
	} {
		err := inventory.AddCheapest("uuid", &entry)
		if err != nil {
			t.Error(err)
		}
	}
	if len(inventory["uuid"]) != 3 {
		t.Errorf("got %+v, want all three", inventory["uuid"])
	}
}

// TestAddCheapestRefusesBeforeReplacing pins that an offer Add refuses leaves
// the one already kept as it was.
func TestAddCheapestRefusesBeforeReplacing(t *testing.T) {
	inventory := InventoryRecord{}
	err := inventory.AddCheapest("uuid", &InventoryEntry{Price: 5, Available: 2, InstanceID: "1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []InventoryEntry{
		{Price: -1, Available: 1, InstanceID: "2"},
		{Price: math.NaN(), Available: 1, InstanceID: "3"},
		{Price: 4, Quantity: -1, InstanceID: "4"},
	} {
		err := inventory.AddCheapest("uuid", &bad)
		if err == nil {
			t.Errorf("%+v: not refused", bad)
		}
	}
	entries := inventory["uuid"]
	if len(entries) != 1 || entries[0].InstanceID != "1" || entries[0].Available != 2 {
		t.Errorf("got %+v, want the first offer alone holding 2", entries)
	}
}
