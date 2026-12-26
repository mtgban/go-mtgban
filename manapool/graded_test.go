package manapool

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// TestGradedPricesSlabs pins what each row of testdata/unique.json is
// published as. The Swamp in it is signed and raw, and Mana Clash has no page:
// neither is priced. The grades of Blessing, 9.7, and Aether Vial, 0, are made up,
// and so is every cert.
func TestGradedPricesSlabs(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	raw, err := os.ReadFile("testdata/unique.json")
	if err != nil {
		t.Fatal(err)
	}
	var list struct {
		Data []Product `json:"data"`
	}
	err = json.Unmarshal(raw, &list)
	if err != nil {
		t.Fatal(err)
	}

	var logged []string
	mp := NewScraperGraded(b)
	mp.partner = "ban"
	mp.logCallback = func(format string, a ...any) { logged = append(logged, fmt.Sprintf(format, a...)) }
	mp.price(list.Data)

	type offer struct {
		card  string
		grade mtgban.Condition
		slab  mtgban.Slab
		price float64
	}
	// By product id, which keeps the two Fears apart
	want := map[string]offer{
		"98338318-7b72-4aaa-8b6f-81d0fda3f49a": {"Sword of Truth and Justice|SLD|1867★|foil", mtgban.NM, mtgban.Slab{Grader: "TAG", Score: 10}, 123.998},
		"abaa7bad-2cd2-4fd4-9c5c-2122672719e9": {"Blessing|3ED|6|nonfoil", mtgban.NM, mtgban.Slab{Grader: "CGC", Score: 9.5, Cert: "0000000001"}, 78.15},
		"527091fd-e5af-4feb-9fc8-b0008773d2c2": {"Demonic Hordes|3ED|104|nonfoil", mtgban.SP, mtgban.Slab{Grader: "PSA", Score: 6, Cert: "00000002"}, 62.52},
		"7953bc12-5f5a-430a-bb65-6d051c0a0290": {"Fear|4ED|137|nonfoil", mtgban.NM, mtgban.Slab{Grader: "CGC", Score: 10, Cert: "0000000003"}, 40.638},
		"771cc101-7236-4d4d-9eca-90392a73693e": {"Fear|4ED|137|nonfoil", mtgban.NM, mtgban.Slab{Grader: "CGC", Score: 10, Cert: "0000000004"}, 40.638},
		"e2890746-a903-46a2-8cc8-3cc02aba5db9": {"Aether Vial|DST|91|foil", mtgban.NM, mtgban.Slab{Grader: "PSA", Label: "PSA 0", Cert: "00000005"}, 83.36},
	}
	pages := map[string]string{}
	for _, card := range list.Data {
		pages[card.ProductID] = card.Unique.URL + "?ref=ban"
	}

	for id, entries := range mp.Inventory() {
		co, err := b.GetUUID(id)
		if err != nil {
			t.Fatalf("GetUUID(%s) = %v", id, err)
		}
		for _, e := range entries {
			w, found := want[e.InstanceID]
			if !found {
				t.Errorf("priced %s, want it left out", co)
				continue
			}
			delete(want, e.InstanceID)
			if e.Slab == nil {
				t.Errorf("%s has no slab", co)
				continue
			}
			if co.String() != w.card || e.Conditions != w.grade || *e.Slab != w.slab || math.Abs(e.Price-w.price) > 0.0001 {
				t.Errorf("got %s %s %+v at %v, want %+v", co, e.Conditions, *e.Slab, e.Price, w)
			}
			if e.URL != pages[e.InstanceID] || e.Quantity != 1 {
				t.Errorf("%s: %d copies at %s, want 1 at %s", co, e.Quantity, e.URL, pages[e.InstanceID])
			}
		}
	}
	for id, w := range want {
		t.Errorf("%s (%s) was not priced", w.card, id)
	}

	wantLogged := []string{
		`[MPGraded] unsupported slab "PSA 0", published as NM`,
		"[MPGraded] no page for Mana Clash [4ED] fdf73204-d31d-47ec-ab89-2c64022a0772",
	}
	if !slices.Equal(logged, wantLogged) {
		t.Errorf("logged %q, want %q", logged, wantLogged)
	}

	info := mp.Info()
	if !info.GradedMode || info.Name != "Mana Pool" || info.Shorthand != "MPGraded" || info.Family != "MP" {
		t.Errorf("Info() = %+v", info)
	}
}
