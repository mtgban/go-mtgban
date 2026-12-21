package sealedtitle

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// TestHeld pins held's rules on the words alone, with no catalogue: for each
// place a count or a plural may stand in, the wording that is contents beside
// its nearest neighbour that counts units. units says the gate refuses the
// title for several units; packs are the counts the title says the product
// holds.
func TestHeld(t *testing.T) {
	for _, tt := range []struct {
		title string
		units bool
		packs []int
	}{
		// A count the title opens with.
		{"36 Packs Booster Box Set One", false, []int{36}},
		{"36 Booster Packs Set One Booster Box", false, []int{36}},
		{"36 Play Booster Packs Set One Play Booster Box", false, []int{36}},
		{"36 Booster Packs from Set One Booster Box", true, nil},
		{"36 Booster Packs out of a Set One Booster Box", true, nil},
		{"36 Packs of Set One Booster Box", true, nil},
		{"36 Booster Packs + Set One Booster Box", true, nil},
		{"36 Booster Packs Two Set One Booster Box", true, nil},
		{"36 Set One Booster Box", true, nil},
		{"3 Booster Packs Set One Booster Box", true, nil},
		{"Two Set One Booster Box", true, nil},
		{"151 Booster Bundle", false, nil},
		{"1 Set One Booster Box", false, nil},

		// A count said with its unit.
		{"Set One Booster Box 36 Packs", false, []int{36}},
		{"Set One Booster Box 36ct", false, []int{36}},
		{"Set One Booster Box Pack of 36", false, []int{36}},
		{"Set One 12 Packs Collector Booster Box", false, []int{12}},
		{"Set One Booster Box 3 Packs", true, nil},
		{"Set One Booster Box 2ct", true, nil},
		{"Set One Booster Pack 10 ct", true, nil},
		{"Set One Booster Pack Pack of 10", true, nil},
		{"Set One Booster Pack 1 pack", false, nil},
		{"Set One Booster Pack 10 cards", false, nil},

		// Small holders hold any count said in packs, not in pieces.
		{"Set One Mini Tin 2 Packs", false, []int{2}},
		{"Set One Mini Tin 2ct", true, nil},
		{"Set One 3 Pack Blister", false, []int{3}},
		{"Set One Mini Booster Box 4 Packs", false, []int{4}},
		{"Set One Special Edition Box 3 Packs", false, []int{3}},
		{"Set One Special Edition Box 3 Count", true, nil},
		{"Set One 1st Edition Booster Box 4 Packs", true, nil},
		{"Starmie ex Box 4 Booster Packs", false, []int{4}},
		{"Starmie ex Box 4 Pack", false, []int{4}},
		{"Starmie ex Box 2-Pack", true, nil},
		{"Starmie ex Box 2 Booster Packs", false, []int{2}},
		{"Set One Figure Collection Lapras Box 5 Packs", false, []int{5}},
		{"Set One Collection Booster Box 5 Packs", true, nil},

		// A number of three digits is a set's number or a year, but for a
		// count said with its unit after its holder.
		{"Set One Booster Bundle Display 120 Packs", false, []int{120}},
		{"Scarlet 151 Booster Pack", false, nil},
		{"Set One Booster Box 2026", false, nil},

		// A number word with no unit after a product noun.
		{"Set One Booster Box Two", true, nil},
		{"Set One Booster Box Double", true, nil},

		// A number in brackets.
		{"Set One Booster Box (36)", false, []int{36}},
		{"Set One Booster Box (2)", true, nil},
		{"Set One Booster Box [2]", true, nil},
		{"Set One Booster Box (36 Packs) (2)", true, []int{36}},
		{"Set One Mini Tin (6)", true, nil},
		{"Set One Mini Tin Starmie (2)", true, nil},
		{"Lantern Collection II (2) Booster Box", false, nil},
		{"Set One Toolkit (21)", false, nil},
		{"Set One Display (8)", false, nil},
		{"Set One Booster Display (2)", true, nil},
		{"Set One Booster Bundle Display (3)", true, nil},
		{"Set One (3) Booster Box", true, nil},
		{"Set One (6) Booster Box", false, nil},
		{"Set One Vol (3) Booster Box", false, nil},
		{"Set One Series (4) Booster Box", false, nil},
		{"Set One Booster Pack (1)", false, nil},

		// A count said with an "x".
		{"Set One Booster Box 36 x Booster Packs", false, []int{36}},
		{"Set One Booster Box 2 x 36 Packs", true, []int{36}},
		{"Set One Play Booster Box 36 x Play Boosters", false, []int{36}},
		{"Set One Play Booster Box 2 x Play Boosters", true, nil},
		{"Set One Booster Box x2 Play Boosters", true, nil},
		{"Set One Booster Box x2", true, nil},
		{"Set One Booster Box x 2", true, nil},
		{"2x Set One Booster Box", true, nil},
		{"Set One Booster Pack x1", false, nil},

		// A plural with no count.
		{"Set One Booster Box Booster Packs", false, nil},
		{"Set One Booster Packs Booster Box", false, nil},
		{"Set One Booster Packs From Booster Box", true, nil},
		{"Booster Packs Set One Booster Box", true, nil},
		{"Set One Booster Packs", true, nil},
		{"Set One Booster Bundle Display 10 Bundles", false, nil},
		{"Set One Booster Bundle 2 Bundles", true, nil},
		{"Set One Tin Display 12 Tins", false, nil},
		{"Set One Booster Boxes", true, nil},

		// A decimal and a weight are no count in any place; a count beside
		// one still is.
		{"Set One SO4.5 Booster Pack", false, nil},
		{"251 SO3.5 Booster Pack", false, nil},
		{"3.5 Set One Booster Pack", false, nil},
		{"Set One Booster Box SO4.5 Packs", false, nil},
		{"Set One SO4.5 5 Booster Packs", true, nil},
		{"Set One SO4 5 Booster Pack", true, nil},
		{"21.35g Set One Booster Pack", false, nil},
		{"21 g Set One Booster Pack", false, nil},
		{"Set One Booster Pack 21 grams", false, nil},
		{"Set One Booster Pack 21.35 g", false, nil},
		{"21 Set One Booster Pack", true, nil},
		{"Set One Booster Pack 21.35g x3", true, nil},
		{"Set One Booster Box 36 Packs 21g each", false, []int{36}},

		// A number right after "series", "vol" or "volume" is a name's.
		{"Club Series 5 Booster Pack", false, nil},
		{"Club Vol 3 Pack", false, nil},
		{"Club Series 5 3 Booster Packs", true, nil},
		{"Club Series 5 Booster Pack x2", true, nil},
		{"Club 5 Booster Pack", true, nil},

		// What a title says after "with".
		{"Set One Elite Trainer Box with 8 Booster Packs", false, []int{8}},
		{"Set One Booster Box with 3 Packs", true, nil},
		{"Set One Booster Box with 1 Pack", true, nil},
		{"Set One Booster Box with Elite Trainer Box", true, nil},
		{"Set One Booster Box with ETB 9 Packs", true, []int{9}},
	} {
		units := slices.ContainsFunc(gate(tt.title), func(f finding) bool { return f.reason == ReasonSeveralUnits })
		packs := statedContents(tt.title)
		if units != tt.units || !slices.Equal(packs, tt.packs) {
			t.Errorf("%q: units %v, packs %v; want units %v, packs %v", tt.title, units, packs, tt.units, tt.packs)
		}
	}
}

// TestBesideUnits pins the small numbers read right before a holder, which
// count units unless the product reached is named with them.
func TestBesideUnits(t *testing.T) {
	for _, tt := range []struct {
		title string
		want  []int
	}{
		{"Set One 2 Booster Box", []int{2}},
		{"Set One Booster Box 2 Box", []int{2}},
		{"Set One 3 Elite Trainer Box", []int{3}},
		{"Set One 4 Pokemon Center Elite Trainer Box", []int{4}},
		{"Set One 2 Play Booster Box", []int{2}},
		{"Set One 2 Collector Booster Display", []int{2}},
		{"Set One 2 Twilight Booster Box", nil},
		{"Set One 2 Play Booster Pack", nil},
		{"Set One 3 ETB", []int{3}},
		{"Set One 5 Sealed Tin", []int{5}},
		{"Base Set 2 Booster Box", []int{2}},
		// Six or more, a pack or a blister, a roman numeral or a volume
		// before it, an extra after it, a bracket: none is read here.
		{"Set One 6 Booster Box", nil},
		{"Set One 36 Booster Box", nil},
		{"Set One 2 Booster Pack Blister", nil},
		{"Set One 3 Booster Blister", nil},
		{"Lantern Collection II 2 Booster Box", nil},
		{"Set One Vol 2 Booster Box", nil},
		{"Set One Volume 3 Display", nil},
		{"Set One Booster Box 12 Packs + 2 Box Toppers", nil},
		{"Set One Booster Box 12 Packs + 2 Box Topper", nil},
		{"Set One 3 Booster Box Promo Card", []int{3}},
		{"Set One 2 Elite Trainer Box Promo", []int{2}},
		// The digits after a decimal point are a set's code.
		{"Set One SO4.5 Elite Trainer Box", nil},
		{"Set One 3.5 Elite Trainer Box", nil},
		{"Set One SO6.5 Booster Bundle", nil},
		{"Set One SO4 5 Elite Trainer Box", []int{5}},
		{"Set One. 5 Elite Trainer Box", []int{5}},
		{"Lantern Collection II (2) Booster Box", nil},
		{"Set One Booster Box", nil},
		// A number that ends the title right after a holder, with "sealed"
		// or "new" alone around it.
		{"Set One Booster Box 2", []int{2}},
		{"Set One Elite Trainer Box - 3", []int{3}},
		{"Set One Booster Box Sealed 2", []int{2}},
		{"Set One Booster Bundle 4 New Sealed", []int{4}},
		{"Set One Booster Pack 3", []int{3}},
		{"Set One Booster Box 1", nil},
		{"Set One Booster Box 6", nil},
		{"Set One Booster Box 2026", nil},
		{"Set One Booster Box 2 Fast Shipping", nil},
		{"Set One Booster Box Charizard 2", nil},
		{"Set One Booster Box 2.5", nil},
	} {
		got := besideUnits(tt.title)
		if !slices.Equal(got, tt.want) {
			t.Errorf("besideUnits(%q) = %v, want %v", tt.title, got, tt.want)
		}
		// The gate never reports one: only the product reached can tell.
		if slices.ContainsFunc(gate(tt.title), func(f finding) bool { return f.reason == ReasonSeveralUnits }) {
			t.Errorf("gate(%q) reports several units, want none", tt.title)
		}
	}
}

// TestOtherScript pins the language finding of a title written partly in
// another script, which no product's name answers for, and that accented
// Latin letters raise none.
func TestOtherScript(t *testing.T) {
	for _, tt := range []struct {
		title string
		want  bool
	}{
		{"\u30dd\u30b1\u30e2\u30f3 Set One Booster Box", true},
		{"Set One Booster Box \u62e1\u5f35", true},
		{"\ud3ec\ucf13\ubaac Set One Booster Box", true},
		{"Set One Booster Box \u0e01\u0e32\u0e23\u0e4c\u0e14", true},
		{"Set One Booster Box \uff8e\uff9f\uff79", true},
		{"\u041f\u043e\u043a\u0435\u043c\u043e\u043d Set One Booster Box", true},
		{"Set One Booster Box \u03ba\u03ac\u03c1\u03c4\u03b5\u03c2", true},
		{"Pok\u00e9mon Set One Booster Box", false},
		{"Set One Booster Box \u2705 \u00d7 \u2013 \u201csealed\u201d", false},
		{"Set One Booster Box", false},
	} {
		got := slices.ContainsFunc(gate(tt.title), func(f finding) bool {
			return f.reason == ReasonLanguage && f.excuse == ""
		})
		if got != tt.want {
			t.Errorf("gate(%q) language finding = %v, want %v", tt.title, got, tt.want)
		}
	}
}

// TestCleanDamage pins what the cleaning drops of a damaged or weighed
// product, and the words it leaves for the resolver.
func TestCleanDamage(t *testing.T) {
	b, _ := testBackend(t, matcher.GamePokemon)
	m, err := New(matcher.GamePokemon, b)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		title, want string
	}{
		{"Set One Booster Box minor box damage", "set one booster box"},
		{"Set One Booster Box box wear", "set one booster box"},
		{"Set One Booster Box wear", "set one booster box"},
		{"Set One Booster damaged box", "set one booster box"},
		{"Damaged Box Set One Elite Trainer Box", "set one elite trainer box"},
		// A pack named before the damaged box, or "packs" or "from" right
		// before it: the box is where the pack came from.
		{"Set One Booster Pack box damage", "set one booster pack"},
		{"Set One Booster Pack sealed minor box damage", "set one booster pack"},
		{"Set One Booster Pack from a damaged box", "set one booster pack"},
		{"Set One Booster from the dented box", "set one booster"},
		{"Set One Booster Packs box wear", "set one booster packs"},
		{"Set One 36 Booster Packs Booster box wear", "set one booster box"},
		{"Set One Booster Box small defects / tears", "set one booster box"},
		{"Set One Booster Box dented corner", "set one booster box"},
		{"Set One Booster Box (small hole in seal)", "set one booster box"},
		{"Set One Booster Box damaged packaging", "set one booster box"},
		{"Set One Booster Pack Heavy 21.35g", "set one booster pack"},
		{"Set One Booster Pack 21 grams", "set one booster pack"},
		// A name saying the word keeps it, and a bracketed tag stays.
		{"Set One Heavy Hitters Premium Collection", "set one heavy hitters premium collection"},
		{"Set One Booster Box [B grade]", "set one booster box b grade"},
		{"Set One Booster Box 21 Gyarados", "set one booster box 21 gyarados"},
	} {
		got := m.clean(tt.title).bare
		if got != tt.want {
			t.Errorf("clean(%q) = %q, want %q", tt.title, got, tt.want)
		}
	}
}

func TestSaysDamaged(t *testing.T) {
	for _, tt := range []struct {
		title, name string
		want        bool
	}{
		{"Set One Booster Box DENTED", "Set One - Booster Box", true},
		{"Set One Elite Trainer Box - small tear", "Set One Elite Trainer Box", true},
		{"Set One Booster Box (tiny hole in the wrap)", "Set One - Booster Box", true},
		{"Set One Elite Trainer Box (Tear - No damage)", "Set One Elite Trainer Box", true},
		{"Set One Elite Trainer Box No Tears!", "Set One Elite Trainer Box", false},
		{"Set One Booster Box no rips or dents", "Set One - Booster Box", false},
		{"Set One Booster Box damage free", "Set One - Booster Box", false},
		// A word of the product's own name is no damage.
		{"Coin and Damage Counter Box", "Coin and Damage Counter Box", false},
		{"Coin and Damage Counter Box dented", "Coin and Damage Counter Box", true},
		// A pack keeps no damage said of the box it came out of.
		{"Set One Booster Pack from a damaged box", "Set One - Booster Pack", false},
		{"Set One Booster Pack box wear", "Set One - Booster Pack", false},
		{"Set One Booster Pack torn wrapper", "Set One - Booster Pack", true},
		{"Set One Booster Box sealed", "Set One - Booster Box", false},
	} {
		got := saysDamaged(tt.title, tt.name)
		if got != tt.want {
			t.Errorf("saysDamaged(%q, %q) = %t, want %t", tt.title, tt.name, got, tt.want)
		}
	}
}

// TestHeldAlone pins that held is the one function deciding whether a count
// is what a product holds: the floor, the small holders and the piece units
// are read nowhere else. A rule that needs one of them asks held.
func TestHeldAlone(t *testing.T) {
	// owners are the only functions that may name each identifier.
	owners := map[string]string{
		"minContents":   "held",
		"smallHolders":  "held",
		"smallBox":      "held",
		"pieceWords":    "held",
		"reSetNumbered": "held",
		"reVolume":      "held",
		"smallBoxes":    "smallBox",
		"cardBoxes":     "smallBox",
	}
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, isFunc := decl.(*ast.FuncDecl)
			if !isFunc || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				ident, isIdent := n.(*ast.Ident)
				if !isIdent {
					return true
				}
				owner, guarded := owners[ident.Name]
				if guarded && owner != fn.Name.Name {
					t.Errorf("%s: %s reads %s, which only %s may: ask held whether a count is contents",
						fset.Position(ident.Pos()), fn.Name.Name, ident.Name, owner)
				}
				return true
			})
		}
	}
}

// TestContentsOf pins the count of packs a product holds, by its name.
func TestContentsOf(t *testing.T) {
	b, byName := testBackend(t, matcher.GamePokemon)
	m, err := New(matcher.GamePokemon, b)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		want []int
	}{
		{"Set One - Booster Box", []int{36}},
		{"Set One Half Booster Box", []int{18}},
		{"Set One Booster Bundle", []int{6}},
		{"Set One Booster Bundle Display", []int{60}},
		{"Set One Elite Trainer Box", []int{8, 9, 10, 11}},
		// A case, and a name ending in another product, have no count.
		{"Set One Booster Box Case", nil},
		{"Twilight Grove Elite Trainer Box and Tin (Warehouse Club)", nil},
		{"Set One - Booster Pack", nil},
	} {
		uuid := byName[tt.name]
		if uuid == "" {
			t.Fatalf("the test catalogue lacks %q", tt.name)
		}
		got := m.contentsOf(uuid)
		if !slices.Equal(got, tt.want) {
			t.Errorf("contentsOf(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}
