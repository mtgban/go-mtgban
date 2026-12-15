package mtgban

import (
	"maps"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// TestDropSealedExtras pins that two store products do not price one
// datastore product. The resolver answers one name at a time, so a "Booster
// Box Bundle" and the plain box both reach the plain box, and the bundle's
// price then lands on it. The name that says the product in the fewest words
// keeps it.
func TestDropSealedExtras(t *testing.T) {
	b := matcher.NewBackend()
	b.Sets["OGN"] = &matcher.Set{Name: "Origins", Code: "OGN"}
	b.AddSealed("ogn-box", "Booster Box", "OGN", "", nil)
	b.SortSealed()
	b.IndexSets()

	for _, tt := range []struct {
		desc  string
		names map[int]string
		byID  []int
		want  []int
	}{
		{
			desc:  "the longer of two names reaching one product loses it",
			names: map[int]string{1: "Booster Box", 2: "Booster Box Bundle"},
			want:  []int{1},
		},
		{
			desc:  "a name alone is the product's only spelling and keeps it",
			names: map[int]string{2: "Booster Box Bundle"},
			want:  []int{2},
		},
		{
			desc:  "two spellings of the same words are one product said twice",
			names: map[int]string{1: "Booster Box", 3: "Booster Booster Box"},
			want:  []int{1, 3},
		},
		{
			desc:  "the set's own name is the shelf, not a word of its own",
			names: map[int]string{1: "Booster Box", 4: "Origins Booster Box"},
			want:  []int{1, 4},
		},
		{
			desc:  "an id placed the longer name, and no name overrules it",
			names: map[int]string{1: "Booster Box", 2: "Booster Box Bundle"},
			byID:  []int{2},
			want:  []int{1, 2},
		},
	} {
		productMap := map[int][]string{}
		named := map[string][]int{}
		for id := range tt.names {
			productMap[id] = []string{"ogn-box"}
			if !slices.Contains(tt.byID, id) {
				named["ogn-box"] = append(named["ogn-box"], id)
			}
		}
		pruned := DropSealedExtras(b, tt.names, productMap, named, t.Logf)
		got := slices.Sorted(maps.Keys(productMap))
		if !slices.Equal(got, tt.want) || pruned != len(tt.names)-len(tt.want) {
			t.Errorf("%s: kept %v and counted %d dropped, want %v", tt.desc, got, pruned, tt.want)
		}
	}
}
