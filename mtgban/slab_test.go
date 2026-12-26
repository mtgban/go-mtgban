package mtgban

import (
	"errors"
	"slices"
	"strconv"
	"testing"
)

// Every row of the grade table folds to its condition, read the way a
// scraper fills a Slab: a number as the score, a word as the label. A half
// point reads as the whole point below it.
func TestFoldReadsTheGradeTable(t *testing.T) {
	for grader, scores := range slabGrades {
		for key, want := range scores {
			slabs := []Slab{{Grader: grader, Label: key}}
			score, err := strconv.ParseFloat(key, 64)
			if err == nil {
				slabs = []Slab{{Grader: grader, Score: score}}
				if score < 10 {
					slabs = append(slabs, Slab{Grader: grader, Score: score + 0.5})
				}
			}
			for _, slab := range slabs {
				got, found := slab.Fold()
				if !found || got != want {
					t.Errorf("%+v: got %q, %v; want %q", slab, got, found, want)
				}
			}
		}
	}
}

func TestFold(t *testing.T) {
	for _, tt := range []struct {
		slab  Slab
		want  Condition
		found bool
	}{
		{Slab{Grader: "BGS", Score: 9.5}, NM, true},
		{Slab{Grader: "BGS", Score: 8.5}, SP, true},
		{Slab{Grader: "AiGrading", Score: 6}, SP, true},
		{Slab{Grader: "GRAAD", Score: 4.5}, MP, true},
		{Slab{Grader: "GRAAD", Score: 2}, HP, true},
		{Slab{Grader: "TAG", Score: 6}, "", false},
		{Slab{Grader: "CGC", Score: 10, Label: "Pristine"}, NM, true},
		{Slab{Grader: "CGC", Label: "Authentic Altered"}, PO, true},
		{Slab{Grader: "PSA", Label: "Authentic"}, "", false},
		// SGC is a grader with no grades here, as TAG is: its scraper
		// publishes a scored one as NM.
		{Slab{Grader: "SGC", Score: 10}, "", false},
		{Slab{}, "", false},
	} {
		got, found := tt.slab.Fold()
		if got != tt.want || found != tt.found {
			t.Errorf("%+v: got %q, %v; want %q, %v", tt.slab, got, found, tt.want, tt.found)
		}
	}
}

// A slab is scored without a fold table only when a grader whose scale has
// no table gave it a score; a grader with a table, or one outside the list,
// is not.
func TestScoredWithoutFoldTable(t *testing.T) {
	for _, tt := range []struct {
		slab Slab
		want bool
	}{
		{Slab{Grader: "TAG", Score: 9.5}, true},
		{Slab{Grader: "SGC", Score: 10}, true},
		{Slab{Grader: "SGC", Score: 1, Label: "Pristine"}, true},
		{Slab{Grader: "TAG", Label: "TAG"}, false},
		{Slab{Grader: "SGC"}, false},
		{Slab{Grader: "PSA", Score: 10}, false},
		{Slab{Grader: "BGS", Score: 9.5}, false},
		{Slab{Grader: "CGC", Score: 8}, false},
		{Slab{Grader: "ARS", Score: 10}, false},
		{Slab{Score: 10}, false},
	} {
		got := tt.slab.ScoredWithoutFoldTable()
		if got != tt.want {
			t.Errorf("%+v: got %v, want %v", tt.slab, got, tt.want)
		}
		_, folds := tt.slab.Fold()
		if got && folds {
			t.Errorf("%+v: scored without a fold table, yet Fold reads it", tt.slab)
		}
	}
}

// A slab's grader is one without a fold table whatever its score: the
// question asks of the grader alone.
func TestGraderWithoutFoldTable(t *testing.T) {
	for _, tt := range []struct {
		slab Slab
		want bool
	}{
		{Slab{Grader: "TAG", Score: 9.5}, true},
		{Slab{Grader: "TAG", Label: "TAG"}, true},
		{Slab{Grader: "SGC"}, true},
		{Slab{Grader: "SGC", Score: 10}, true},
		{Slab{Grader: "PSA", Score: 10}, false},
		{Slab{Grader: "PSA"}, false},
		{Slab{Grader: "BGS", Score: 9.5}, false},
		{Slab{Grader: "CGC", Label: "Pristine"}, false},
		{Slab{Grader: "ARS", Score: 10}, false},
		{Slab{Score: 10}, false},
		{Slab{}, false},
	} {
		got := tt.slab.GraderWithoutFoldTable()
		if got != tt.want {
			t.Errorf("%+v: got %v, want %v", tt.slab, got, tt.want)
		}
		if tt.slab.ScoredWithoutFoldTable() != (got && tt.slab.Score > 0) {
			t.Errorf("%+v: ScoredWithoutFoldTable disagrees with its grader and score", tt.slab)
		}
	}
}

// Every tableless grader is a grader a Slab may name, and has no column in
// the fold table.
func TestTablelessGradersHaveNoTable(t *testing.T) {
	for _, grader := range tablelessGraders {
		if !slices.Contains(graders, grader) {
			t.Errorf("%s is not in graders", grader)
		}
		if _, found := slabGrades[grader]; found {
			t.Errorf("%s has a fold table", grader)
		}
	}
}

func TestUnreadSlab(t *testing.T) {
	got := UnreadSlab("PSA", "PSA Authentic")
	if *got != (Slab{Grader: "PSA", Label: "PSA Authentic"}) {
		t.Errorf("supported grader: got %+v", *got)
	}
	got = UnreadSlab("TAG", "TAG 10")
	if *got != (Slab{Grader: "TAG", Label: "TAG 10"}) {
		t.Errorf("grader with no fold table: got %+v", *got)
	}
	got = UnreadSlab("GRAAD", "GRAAD")
	if *got != (Slab{Grader: "GRAAD", Label: "GRAAD"}) {
		t.Errorf("grader with no fold table: got %+v", *got)
	}
	got = UnreadSlab("SGC", "SGC")
	if *got != (Slab{Grader: "SGC", Label: "SGC"}) {
		t.Errorf("grader with no fold table: got %+v", *got)
	}
	got = UnreadSlab("ARS", "ARS 10")
	if *got != (Slab{Label: "ARS 10"}) {
		t.Errorf("unsupported grader: got %+v", *got)
	}
}

// A slab carries the grade its scraper chose: one without is refused rather
// than defaulted to NM, and so is a grader or score outside the supported
// ones.
func TestAddRefusesASlabItCannotPublish(t *testing.T) {
	for _, entry := range []InventoryEntry{
		{Price: 100, Slab: &Slab{Grader: "PSA", Score: 10}},
		{Conditions: NM, Price: 100, Slab: &Slab{Grader: "ARS", Score: 10}},
		{Conditions: NM, Price: 100, Slab: &Slab{Grader: "PSA", Score: 9.3}},
		{Conditions: NM, Price: 100, Slab: &Slab{Grader: "PSA", Score: 11}},
		{Conditions: NM, Price: 100, Slab: &Slab{Grader: "PSA", Score: 0.5}},
	} {
		inv := InventoryRecord{}
		err := inv.Add("uuid", &entry)
		if !errors.Is(err, ErrInvalidCondition) {
			t.Errorf("%+v: got %v, want ErrInvalidCondition", *entry.Slab, err)
		}
		if len(inv) != 0 {
			t.Errorf("%+v: was added", *entry.Slab)
		}
	}

}

// SGC is a supported grader: a scored SGC slab, which its scraper publishes
// as NM, is added like any other.
func TestAddTakesAnSGCSlab(t *testing.T) {
	if !slices.Contains(Graders(), "SGC") {
		t.Fatalf("Graders() = %q, want SGC among them", Graders())
	}
	inv := InventoryRecord{}
	entry := InventoryEntry{Conditions: NM, Price: 100, Slab: &Slab{Grader: "SGC", Score: 9.5}}
	err := inv.Add("uuid", &entry)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if len(inv["uuid"]) != 1 || *inv["uuid"][0].Slab != (Slab{Grader: "SGC", Score: 9.5}) {
		t.Errorf("inventory = %+v, want the SGC 9.5", inv["uuid"])
	}
}

// Copies at one grade and price stay apart when their slabs differ, a raw
// copy among them, even with no id telling them apart; only the same slab
// twice merges.
func TestAddKeepsDifferentSlabsApart(t *testing.T) {
	slabs := []*Slab{
		{Grader: "PSA", Score: 10},
		{Grader: "BGS", Score: 9.5},
		{Grader: "CGC", Score: 10, Label: "Pristine"},
		{Label: "SGC 10"},
		{Grader: "PSA", Score: 10, Cert: "00000001"},
		{Grader: "PSA", Score: 10, Cert: "00000002"},
		{},
		nil,
	}
	inv := InventoryRecord{}
	for _, slab := range append(slices.Clone(slabs), &Slab{Grader: "PSA", Score: 10}) {
		entry := InventoryEntry{Conditions: NM, Price: 100, Slab: slab, URL: "u"}
		err := inv.AddRelaxed("uuid", &entry)
		if err != nil {
			t.Fatalf("%v: %v", slab, err)
		}
	}
	entries := inv["uuid"]
	if len(entries) != len(slabs) {
		t.Fatalf("got %d entries, want %d", len(entries), len(slabs))
	}
	for i, slab := range slabs {
		if !sameSlab(entries[i].Slab, slab) {
			t.Errorf("entry %d has slab %v, want %v", i, entries[i].Slab, slab)
		}
	}
	if entries[0].Quantity != 2 {
		t.Errorf("the two PSA 10s: got quantity %d, want 2", entries[0].Quantity)
	}

	unique := InventoryRecord{}
	for _, slab := range slabs {
		entry := InventoryEntry{Conditions: NM, Price: 100, Slab: slab}
		err := unique.AddUnique("uuid", &entry)
		if err != nil {
			t.Errorf("AddUnique %v: %v", slab, err)
		}
	}
}

// Every grade label key spells a Slab's Label, a Gem Mint and no key as none;
// a key outside them answers false.
func TestSlabLabelSpellsEveryKey(t *testing.T) {
	for _, tt := range []struct {
		key, want string
		found     bool
	}{
		{"", "", true},
		{GradeLabelGemMint, "", true},
		{GradeLabelPristine, "Pristine", true},
		{GradeLabelBlackLabel, "Black Label", true},
		{GradeLabelPerfect, "Perfect", true},
		{"Black Label", "", false},
		{"Pristine", "", false},
		{"blacklabel", "", false},
	} {
		got, found := SlabLabel(tt.key)
		if got != tt.want || found != tt.found {
			t.Errorf("SlabLabel(%q) = %q, %v; want %q, %v", tt.key, got, found, tt.want, tt.found)
		}
	}
	if len(slabLabels) != 5 {
		t.Errorf("slabLabels holds %d keys, the table above 5", len(slabLabels))
	}
}
