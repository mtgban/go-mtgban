package cardtrader

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// buildProductMap links each sealed blueprint to the datastore product it
// prices, as placeBlueprints settles it.
func (ct *Sealed) buildProductMap(blueprints map[int]*Blueprint) map[int][]string {
	return ct.placeBlueprints(blueprints).productMap
}

// TestBuildProductMap pins the sealed product-map fallbacks blueprint by
// blueprint: the datastore's cardtraderId index answers first, the
// TCGplayer id bridges a blueprint that index does not answer even when
// it answers others, and the name pass stays off for Magic while staying
// on for every other game. The fixtures are drawn from the datastore so
// the test holds across its releases.
func TestBuildProductMap(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	ctMap := b.BuildSealedProductMap("cardtraderId")
	tcgMap := b.BuildSealedProductMap("tcgplayerProductId")
	if len(ctMap) == 0 || len(tcgMap) == 0 {
		t.Fatal("datastore carries no sealed identifiers")
	}

	// A cardtraderId-indexed product, and a TCGplayer-indexed product
	// that names a different one, so the two answers are tellable apart.
	var ctID, tcgID int
	var ctUUIDs, tcgUUIDs []string
	for id, uuids := range ctMap {
		ctID, ctUUIDs = id, uuids
		break
	}
	for id, uuids := range tcgMap {
		if !slices.Equal(uuids, ctUUIDs) {
			tcgID, tcgUUIDs = id, uuids
			break
		}
	}
	if tcgID == 0 {
		t.Fatal("no distinct tcg-indexed product found")
	}

	// A name the resolver answers, to probe the name pass gate with: one of
	// a product with no cardtraderId, since a name never lands on a product
	// that holds one.
	held := map[string]bool{}
	for _, uuids := range ctMap {
		for _, uuid := range uuids {
			held[uuid] = true
		}
	}
	var resolvableName string
	var resolvedUUID string
	for _, sealedUUID := range b.GetSealedUUIDs() {
		if held[sealedUUID] {
			continue
		}
		co, err := b.GetUUID(sealedUUID)
		if err != nil {
			continue
		}
		// A language variant would be dropped before the resolver runs,
		// failing the assertion for the wrong reason.
		if matcher.SealedIsLanguageVariant(co.Name) {
			continue
		}
		uuid, err := b.ResolveSealed(co.Name)
		if err == nil && !held[uuid] {
			resolvableName = co.Name
			resolvedUUID = uuid
			break
		}
	}
	if resolvableName == "" {
		t.Fatal("no name-resolvable sealed product found")
	}

	// An id the cardtraderId index does not answer.
	orphanID := 1 << 30
	for _, found := ctMap[orphanID]; found; _, found = ctMap[orphanID] {
		orphanID++
	}

	blueprints := map[int]*Blueprint{
		// Already answered: the conflicting TCGplayer id must not win.
		ctID: {ID: ctID, TCGplayerID: tcgID},
		// Unanswered with a usable TCGplayer id: the bridge must fire
		// even though the cardtraderId index answers other blueprints.
		orphanID: {ID: orphanID, TCGplayerID: tcgID},
		// Unanswered, no id, a resolvable name: the name pass decides.
		orphanID + 1: {ID: orphanID + 1, Name: resolvableName},
	}

	ct, err := NewScraperSealed(b, "")
	if err != nil {
		t.Fatal(err)
	}
	productMap := ct.buildProductMap(blueprints)
	if !slices.Equal(productMap[ctID], ctUUIDs) {
		t.Errorf("answered blueprint overridden: got %v, want %v", productMap[ctID], ctUUIDs)
	}
	if !slices.Equal(productMap[orphanID], tcgUUIDs) {
		t.Errorf("bridge did not fire: got %v, want %v", productMap[orphanID], tcgUUIDs)
	}
	if uuids, found := productMap[orphanID+1]; found {
		t.Errorf("magic name pass fired: got %v", uuids)
	}

	// The gameID gate is asked about, not the card data: a second backend
	// over the same rows, declared Pokemon instead of Magic, turns the
	// name pass on without needing a Pokemon datastore of its own.
	pokemon := *b
	pokemon.Game = "pokemon"
	ct, err = NewScraperSealed(&pokemon, "")
	if err != nil {
		t.Fatal(err)
	}
	productMap = ct.buildProductMap(blueprints)
	if !slices.Equal(productMap[orphanID+1], []string{resolvedUUID}) {
		t.Errorf("name pass did not fire: got %v, want %v", productMap[orphanID+1], []string{resolvedUUID})
	}
}

// sealedRunsBackend is a set carrying one product in both of its print runs,
// which is how a catalog names a Flesh and Blood or a YuGiOh set. CardTrader
// names both blueprints the same and shelves them apart.
func sealedRunsBackend() *matcher.Backend {
	backend := &matcher.Backend{
		Game:           "fleshandblood",
		UUIDs:          map[string]*matcher.CardObject{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets: map[string]*matcher.Set{
			"CRU": {Name: "Crucible of War", Code: "CRU"},
		},
	}
	backend.AddSealed("cru-1e", "Crucible of War Booster Box [1st Edition]", "CRU", "", nil)
	backend.AddSealed("cru-unl", "Crucible of War Booster Box [Unlimited Edition]", "CRU", "", nil)
	backend.SortSealed()
	backend.IndexSets()
	return backend
}

// TestBuildProductMapReadsExpansion pins that the expansion a blueprint is
// filed under reaches the resolver. It is the only thing CardTrader publishes
// that says which print run a blueprint is - both runs carry the same product
// name and no TCGplayer id - so throwing it away leaves the two of them
// answering to one name and neither of them priced.
func TestBuildProductMapReadsExpansion(t *testing.T) {
	blueprint := &Blueprint{ID: 1, Name: "Crucible of War Booster Box"}
	blueprints := map[int]*Blueprint{1: blueprint}
	ct, err := NewScraperSealed(sealedRunsBackend(), "")
	if err != nil {
		t.Fatal(err)
	}

	if uuids, found := ct.buildProductMap(blueprints)[1]; found {
		t.Errorf("a blueprint naming no run resolved to %v", uuids)
	}

	blueprint.Expansion.Name = "Crucible of War - Unlimited"
	got := ct.buildProductMap(blueprints)[1]
	if !slices.Equal(got, []string{"cru-unl"}) {
		t.Errorf("shelved under the unlimited run: got %v, want [cru-unl]", got)
	}

	blueprint.Expansion.Name = "Crucible of War - First"
	got = ct.buildProductMap(blueprints)[1]
	if !slices.Equal(got, []string{"cru-1e"}) {
		t.Errorf("shelved under the first run: got %v, want [cru-1e]", got)
	}
}

// TestBuildProductMapSkipsSilently pins that a blueprint that is not ours - a
// foreign printing, by its name or by the languages it is sold in, or empty
// packaging - is neither priced nor logged, while a name the resolver turns
// down still is. A blueprint naming no language says nothing about one.
func TestBuildProductMapSkipsSilently(t *testing.T) {
	var logged []string
	ct, err := NewScraperSealed(sealedRunsBackend(), "")
	if err != nil {
		t.Fatal(err)
	}
	ct.logCallback = func(format string, a ...any) {
		logged = append(logged, fmt.Sprintf(format, a...))
	}
	abroad := BlueprintLanguages{"fr", "de"}
	productMap := ct.buildProductMap(map[int]*Blueprint{
		1: {ID: 1, Name: "Crucible of War Japanese Booster Box"},
		2: {ID: 2, Name: "Crucible of War Booster Box", Languages: abroad},
		3: {ID: 3, Name: "Crucible of War Empty Box"},
		4: {ID: 4, Name: "Nothing The Resolver Knows"},
	})
	for _, id := range []int{1, 2, 3} {
		_, found := productMap[id]
		if found {
			t.Errorf("blueprint %d was priced", id)
		}
	}
	for _, line := range logged {
		for _, name := range []string{"Japanese", "Crucible of War Booster Box", "Empty", "language variant"} {
			if strings.Contains(line, name) {
				t.Errorf("a skipped blueprint was logged: %q", line)
			}
		}
	}
	if !slices.ContainsFunc(logged, func(line string) bool { return strings.Contains(line, "Nothing The Resolver Knows") }) {
		t.Errorf("the refused blueprint was not logged: %v", logged)
	}
}

// TestBuildProductMapDropsAccessories pins the accessories out of the sealed
// map. Every product a set holds shares its wording, so a deck box named for
// the collection it was packed in resolves to that collection and prices a
// ten-euro box at the collection's fifty. A blueprint CardTrader files as an
// accessory and names as one is the case there is no doubt about - and the
// category alone is not enough, because CardTrader files real sealed product
// under its accessory categories often enough to matter.
func TestBuildProductMapDropsAccessories(t *testing.T) {
	ct, err := NewScraperSealed(sealedAccessoryBackend(), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		desc     string
		category int
		name     string
		want     bool
	}{
		{
			"a sleeve named as one is the accessory, not the box it names",
			CategoryFleshAndBloodSleeves, "Crucible of War Booster Box Sleeves", false,
		},
		{
			"a blueprint miscategorised as an accessory still names its product",
			CategoryFleshAndBloodSleeves, "Crucible of War Booster Box", true,
		},
		{
			"a category skipped whole drops a blueprint whatever its name",
			CategoryFleshAndBloodDice, "Crucible of War Booster Box", false,
		},
		{
			"a category that sells sealed product is left alone",
			CategoryFleshAndBloodBoosterBoxes, "Crucible of War Booster Box Sleeves", true,
		},
	} {
		blueprints := map[int]*Blueprint{
			1: {ID: 1, Name: tt.name, CategoryID: tt.category},
		}
		_, found := ct.buildProductMap(blueprints)[1]
		if found != tt.want {
			t.Errorf("%s: %q resolved=%v, want %v", tt.desc, tt.name, found, tt.want)
		}
	}
}

// sealedAccessoryBackend is one product on a shelf, beside a set whose name
// donates "sleeves" to the pooled vocabulary - which is what makes the word
// free against every product of the game, and so what lets a sleeve's name
// reach the box it was printed for.
func sealedAccessoryBackend() *matcher.Backend {
	backend := &matcher.Backend{
		Game:           "fleshandblood",
		UUIDs:          map[string]*matcher.CardObject{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets: map[string]*matcher.Set{
			"CRU": {Name: "Crucible of War", Code: "CRU"},
			"SLV": {Name: "Sleeves Promos", Code: "SLV"},
		},
	}
	backend.AddSealed("cru-box", "Crucible of War Booster Box", "CRU", "", nil)
	backend.SortSealed()
	backend.IndexSets()
	return backend
}

// TestBuildProductMapDropsSubsumed pins that two blueprints do not price one
// product. The resolver is asked about one name at a time, so a catalog that
// lists both the box and the bundle of boxes gets the box's uuid twice, and
// the bundle's price then lands on a single box. The longer name is the one
// that loses: its extra word is the thing it sells.
func TestBuildProductMapDropsSubsumed(t *testing.T) {
	ct, err := NewScraperSealed(sealedSubsumedBackend(), "")
	if err != nil {
		t.Fatal(err)
	}
	// The bundle alone is nothing but a spelling of the product, and
	// dropping it there would cost the product its only price.
	alone := ct.buildProductMap(map[int]*Blueprint{
		2: {ID: 2, Name: "Crucible of War Booster Box Bundle"},
	})
	got := alone[2]
	if !slices.Equal(got, []string{"cru-box"}) {
		t.Fatalf("the only name reaching the product was dropped: got %v", got)
	}

	productMap := ct.buildProductMap(map[int]*Blueprint{
		1: {ID: 1, Name: "Crucible of War Booster Box"},
		2: {ID: 2, Name: "Crucible of War Booster Box Bundle"},
	})
	got = productMap[1]
	if !slices.Equal(got, []string{"cru-box"}) {
		t.Errorf("the name that says the product lost it: got %v, want [cru-box]", got)
	}
	if uuids, found := productMap[2]; found {
		t.Errorf("the bundle kept the box's uuid: %v", uuids)
	}

	// Two spellings of the same words are one product said twice, and
	// neither of them is the one built on the other.
	spellings := ct.buildProductMap(map[int]*Blueprint{
		1: {ID: 1, Name: "Crucible of War Booster Box"},
		3: {ID: 3, Name: "Crucible of War Booster Booster Box"},
	})
	if len(spellings) != 2 {
		t.Errorf("one of two spellings of a product was dropped: %v", spellings)
	}

	// The set a storefront files a product under is a word it prepends
	// freely, so a name that adds nothing else is the same name again.
	shelved := ct.buildProductMap(map[int]*Blueprint{
		1: {ID: 1, Name: "Crucible of War Booster Box"},
		4: {ID: 4, Name: "Booster Box"},
	})
	if len(shelved) != 2 {
		t.Errorf("a product filed under its own set was dropped: %v", shelved)
	}
}

// sealedSubsumedBackend is one product on a shelf, beside a set whose name
// donates "bundle" to the pooled vocabulary - which is what lets a vendor say
// it about any product of the game, and so what lets the bundle's name reach
// the box at all.
func sealedSubsumedBackend() *matcher.Backend {
	backend := &matcher.Backend{
		Game:           "fleshandblood",
		UUIDs:          map[string]*matcher.CardObject{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets: map[string]*matcher.Set{
			"CRU": {Name: "Crucible of War", Code: "CRU"},
			"BND": {Name: "Bundle Promos", Code: "BND"},
		},
	}
	backend.AddSealed("cru-box", "Booster Box", "CRU", "", nil)
	backend.SortSealed()
	backend.IndexSets()
	return backend
}

// sealedShelfCodeBackend is two sets a storefront files under a Bandai set
// code, one of them named for the number that code carries.
func sealedShelfCodeBackend() *matcher.Backend {
	backend := &matcher.Backend{
		Game:           "gundam",
		UUIDs:          map[string]*matcher.CardObject{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets: map[string]*matcher.Set{
			"GD05": {Name: "Freedom Ascension", Code: "GD05"},
			"ST10": {Name: "Starter Deck 10: Generation Pulse", Code: "ST10"},
		},
	}
	backend.AddSealed("gd05-case", "Freedom Ascension Booster Box Case", "GD05", "", nil)
	backend.AddSealed("st10-deck", "Starter Deck 10: Generation Pulse", "ST10", "", nil)
	backend.SortSealed()
	backend.IndexSets()
	return backend
}

// TestBuildProductMapTrimsShelfCode pins the set code a storefront opens a
// sealed name with. The resolver's vocabulary is built from set names and
// never sees a code, so the letters read as the vendor naming a different
// product and the only candidate is dropped. The trim is guarded on the
// shelf's own code, and keeps the number the catalog spells into the name.
func TestBuildProductMapTrimsShelfCode(t *testing.T) {
	ct, err := NewScraperSealed(sealedShelfCodeBackend(), "")
	if err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		name  string
		shelf string
		want  []string
	}{
		{"GD-05: Freedom Ascension Booster Box Case", "GD-05: Freedom Ascension", []string{"gd05-case"}},
		// CardTrader lowercases the code on some of its own shelves.
		{"GD-05: Freedom Ascension Booster Box Case", "Gd-05: Freedom Ascension", []string{"gd05-case"}},
		// The number is the one word telling the starter decks apart.
		{"ST-10: Generation Pulse Starter Deck", "ST-10: Generation Pulse", []string{"st10-deck"}},
		// A shelf naming no code cannot vouch for a head that merely
		// looks like one, and a code that is not its own vouches for
		// nothing.
		{"EX-01: Freedom Ascension Booster Box Case", "Gundam Promos", nil},
		{"XX-05: Freedom Ascension Booster Box Case", "GD-05: Freedom Ascension", nil},
		{"GD-06: Freedom Ascension Booster Box Case", "GD-05: Freedom Ascension", nil},
	} {
		blueprint := &Blueprint{ID: 1, Name: tt.name}
		blueprint.Expansion.Name = tt.shelf
		got := ct.buildProductMap(map[int]*Blueprint{1: blueprint})[1]
		if !slices.Equal(got, tt.want) {
			t.Errorf("%q on %q: got %v, want %v", tt.name, tt.shelf, got, tt.want)
		}
	}
}

// TestBuildProductMapKeepsAnIDsProduct pins that the TCGplayer id and the name
// never land on a product with a cardtraderId: both are refused, counted and
// logged, while a product with none is still found both ways.
func TestBuildProductMapKeepsAnIDsProduct(t *testing.T) {
	backend := &matcher.Backend{
		Game:           "gundam",
		UUIDs:          map[string]*matcher.CardObject{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets: map[string]*matcher.Set{
			"GD05": {Name: "Freedom Ascension", Code: "GD05"},
		},
	}
	backend.AddSealed("gd05-box", "Freedom Ascension Booster Box", "GD05", "",
		map[string]string{"cardtraderId": "501", "tcgplayerProductId": "10"})
	backend.AddSealed("gd05-pack", "Freedom Ascension Booster Pack", "GD05", "",
		map[string]string{"tcgplayerProductId": "5"})
	backend.AddSealed("gd05-deck", "Freedom Ascension Starter Deck", "GD05", "", nil)
	backend.SortSealed()
	backend.IndexSets()

	ct, err := NewScraperSealed(backend, "")
	if err != nil {
		t.Fatal(err)
	}
	var logs []string
	ct.logCallback = func(format string, a ...any) { logs = append(logs, fmt.Sprintf(format, a...)) }
	productMap := ct.buildProductMap(map[int]*Blueprint{
		501: {ID: 501, Name: "Mystery Assortment"},
		// Its name would reach the pack: a refused link is not retried by name
		600: {ID: 600, Name: "Freedom Ascension Booster Pack", TCGplayerID: 10},
		601: {ID: 601, Name: "Freedom Ascension Booster Box"},
		602: {ID: 602, Name: "Mystery Assortment", TCGplayerID: 5},
		603: {ID: 603, Name: "Freedom Ascension Starter Deck"},
	})

	want := map[int]string{501: "gd05-box", 602: "gd05-pack", 603: "gd05-deck"}
	if len(productMap) != len(want) {
		t.Errorf("placed %v, want %v", productMap, want)
	}
	for id, uuid := range want {
		if !slices.Equal(productMap[id], []string{uuid}) {
			t.Errorf("blueprint %d: got %v, want [%s]", id, productMap[id], uuid)
		}
	}
	for _, line := range []string{
		`[CTSealed] "Freedom Ascension Booster Pack" (600): ` + sealedHoldsOwnID,
		`[CTSealed] "Freedom Ascension Booster Box" (601): ` + sealedHoldsOwnID,
		"[CTSealed] Dropped 2 blueprints: " + sealedHoldsOwnID,
	} {
		if !slices.Contains(logs, line) {
			t.Errorf("logged %q, want %q among them", logs, line)
		}
	}
}

// TestBuildProductMapUnusableIDHoldsNothing pins that a cardtraderId no id
// map can index leaves its product to the name, rather than hiding it.
func TestBuildProductMapUnusableIDHoldsNothing(t *testing.T) {
	for _, id := range []string{"abc", " 1 ", " "} {
		backend := &matcher.Backend{
			Game:           "gundam",
			UUIDs:          map[string]*matcher.CardObject{},
			Hashes:         map[string][]string{},
			SetSealedUUIDs: map[string][]string{},
			Sets: map[string]*matcher.Set{
				"GD05": {Name: "Freedom Ascension", Code: "GD05"},
			},
		}
		backend.AddSealed("gd05-box", "Freedom Ascension Booster Box", "GD05", "",
			map[string]string{"cardtraderId": id})
		backend.SortSealed()
		backend.IndexSets()

		ct, err := NewScraperSealed(backend, "")
		if err != nil {
			t.Fatal(err)
		}
		productMap := ct.buildProductMap(map[int]*Blueprint{
			601: {ID: 601, Name: "Freedom Ascension Booster Box"},
		})
		if !slices.Equal(productMap[601], []string{"gd05-box"}) {
			t.Errorf("cardtraderId %q: placed %v, want gd05-box by name", id, productMap)
		}
	}
}

// TestBuildProductMapRoutesPrintRuns pins that a Yu-Gi-Oh or Pokemon blueprint
// sold in both print runs prices each on its own product, by the flag a listing
// carries, while a blueprint of a run the datastore has no twin for keeps it.
func TestBuildProductMapRoutesPrintRuns(t *testing.T) {
	b := &matcher.Backend{
		Game:           matcher.GameYuGiOh,
		UUIDs:          map[string]*matcher.CardObject{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets: map[string]*matcher.Set{
			"POTE": {Name: "Power of the Elements", Code: "POTE"},
			"PTDN": {Name: "Phantom Darkness", Code: "PTDN"},
		},
	}
	b.AddSealed("pote-1", "Power of the Elements - Booster Pack [1st Edition]", "POTE", "", nil)
	b.AddSealed("pote-u", "Power of the Elements - Booster Pack [Unlimited Edition]", "POTE", "", map[string]string{"cardtraderId": "1"})
	b.AddSealed("ptdn-1", "Phantom Darkness - Booster Pack [1st Edition]", "PTDN", "", map[string]string{"cardtraderId": "2"})
	b.SortSealed()
	b.IndexSets()

	ct, err := NewScraperSealed(b, "")
	if err != nil {
		t.Fatal(err)
	}
	productMap := ct.buildProductMap(map[int]*Blueprint{
		1: {ID: 1, Name: "Power of the Elements Booster"},
		2: {ID: 2, Name: "Phantom Darkness Booster"},
	})
	if want := []string{"pote-u", "pote-1"}; !slices.Equal(productMap[1], want) {
		t.Errorf("blueprint 1 prices %v, want %v", productMap[1], want)
	}
	if want := []string{"ptdn-1"}; !slices.Equal(productMap[2], want) {
		t.Errorf("blueprint 2 prices %v, want %v", productMap[2], want)
	}

	var first Product
	first.Properties.FirstEdition = true
	if !ct.namesSecondUUID(first) || ct.namesSecondUUID(Product{}) {
		t.Error("a Yu-Gi-Oh listing names the 1st Edition run by its edition flag")
	}

	b.Game = matcher.GamePokemon
	ct, err = NewScraperSealed(b, "")
	if err != nil {
		t.Fatal(err)
	}
	productMap = ct.buildProductMap(map[int]*Blueprint{1: {ID: 1, Name: "Power of the Elements Booster"}})
	if want := []string{"pote-u", "pote-1"}; !slices.Equal(productMap[1], want) || !ct.namesSecondUUID(first) {
		t.Errorf("a Pokemon blueprint prices %v, want %v by the edition flag", productMap[1], want)
	}
}
