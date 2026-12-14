package starcitygames

import (
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// The catalog spells two-part languages with a dash mtgjson does not use, and
// English - which an absent language also means - is the empty tag, the one
// that claims nothing about which printing is being sold.
func TestCatalogLanguageTag(t *testing.T) {
	tests := []struct {
		catalog, want string
	}{
		{"English", ""},
		{"", ""},
		{"Japanese", "Japanese"},
		{"Italian", "Italian"},
		{"German", "German"},
		{"Korean", "Korean"},
		{"Chinese - Traditional", "Chinese Traditional"},
		{"Chinese - Simplified", "Chinese Simplified"},
		{"Portuguese", "Portuguese"},
	}
	for _, test := range tests {
		if got := catalogLanguageTag(test.catalog); got != test.want {
			t.Errorf("catalogLanguageTag(%q) = %q, want %q", test.catalog, got, test.want)
		}
	}
}

// SCG sells the inherently foreign sets in several languages, and each
// resolves to its own language's printing; a language the set was never
// printed in has nothing to land on.
func TestResolveForeignLanguages(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	gametest.Backend(t, matcher.GameMagic)
	tests := []struct {
		desc    string
		product CatalogProduct
		wantOK  bool
	}{
		{
			desc: "4BB is Japanese, so the Japanese product resolves",
			product: CatalogProduct{
				Name: "Yotian Soldier", Set: "4th Edition - Black Border",
				Language: "Japanese", CollectorNumber: "360",
				SKU: "SGL-MTG-4BB-360-JAN", FinishGroup: "Non-foil",
			},
			wantOK: true,
		},
		{
			desc: "the Chinese one lands on 4BB's Chinese set",
			product: CatalogProduct{
				Name: "Yotian Soldier", Set: "4th Edition - Black Border",
				Language: "Chinese - Traditional", CollectorNumber: "360",
				SKU: "SGL-MTG-4BB-360-ZTN", FinishGroup: "Non-foil",
			},
			wantOK: true,
		},
		{
			desc: "German lands on FBB's German set",
			product: CatalogProduct{
				Name: "Weakness", Set: "3rd Edition - Black Border",
				Language: "German", CollectorNumber: "136",
				SKU: "SGL-MTG-3BB-136-DEN", FinishGroup: "Non-foil",
			},
			wantOK: true,
		},
		{
			desc: "FBB was never printed in Russian, so that is dropped",
			product: CatalogProduct{
				Name: "Weakness", Set: "3rd Edition - Black Border",
				Language: "Russian", CollectorNumber: "136",
				SKU: "SGL-MTG-3BB-136-RUN", FinishGroup: "Non-foil",
			},
			wantOK: false,
		},
	}

	for _, test := range tests {
		t.Run(test.desc, func(t *testing.T) {
			id, err := resolveProduct(b, GameMagic, test.product)
			if test.wantOK && err != nil {
				t.Fatalf("resolveProduct: %v", err)
			}
			if !test.wantOK {
				if err == nil {
					co, _ := b.GetUUID(id)
					t.Fatalf("resolved to %s (%s), expected it to be skipped", id, co)
				}
				return
			}
			co, err := b.GetUUID(id)
			if err != nil {
				t.Fatal(err)
			}
			if claimed := catalogLanguageTag(test.product.Language); claimed != "" &&
				!strings.Contains(co.Language, claimed) {
				t.Errorf("resolved to a %s printing for a %s product", co.Language, test.product.Language)
			}
		})
	}
}

// A printing that was only ever made in one language other than English is
// still what the shop is selling: the sku carries "-EN" because that is what
// the grammar emits, and the collector number beside it has already said which
// printing is meant. Dropping these lost the Dwarvish cards in The Hobbit, the
// Phyrexian Secret Lairs and the promos printed as a gimmick in a single tongue.
func TestResolveEnglishTagOnForeignPrinting(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	for _, test := range []struct {
		product          CatalogProduct
		wantSet, wantNum string
		wantCardLanguage string
	}{
		{
			CatalogProduct{
				Name: "Mox Amber", Set: "The Hobbit Eternal", Language: "English",
				CollectorNumber: "096", SKU: "SGL-MTG-HOC-096-ENN",
				Finish: "Non-foil", FinishGroup: "Non-foil",
			}, "HOC", "96", "Dwarvish",
		},
		{
			CatalogProduct{
				Name: "Jin-Gitaxias, Progress Tyrant", Set: "Kamigawa: Neon Dynasty",
				Language: "English", CollectorNumber: "307", SKU: "SGL-MTG-NEO2-307-ENN",
				Finish: "Non-foil", FinishGroup: "Non-foil",
			}, "NEO", "307", "Phyrexian",
		},
		{
			CatalogProduct{
				Name: "Sheoldred, Whispering One", Set: "Secret Lair Drop",
				Language: "English", CollectorNumber: "211",
				SKU:    "SGL-MTG-PRM-SECRET_SLD_211-ENN",
				Finish: "Non-foil", FinishGroup: "Non-foil",
			}, "SLD", "211", "Phyrexian",
		},
	} {
		t.Run(test.product.SKU, func(t *testing.T) {
			id, err := resolveProduct(b, GameMagic, test.product)
			if err != nil {
				t.Fatalf("resolveProduct: %v", err)
			}
			co, err := b.GetUUID(id)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != test.wantSet || co.Number != test.wantNum ||
				co.Language != test.wantCardLanguage {
				t.Errorf("got %s #%s (%s), want %s #%s (%s)", co.SetCode, co.Number,
					co.Language, test.wantSet, test.wantNum, test.wantCardLanguage)
			}
		})
	}
}

// A Secret Lair sold in Japanese is the Japanese copy kept beside the English
// printing, not the English printing itself.
func TestResolveJapaneseSecretLairCopy(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	for _, product := range []CatalogProduct{
		{
			Name: "Phyrexian Metamorph", Set: "Secret Lair Drop", Language: "Japanese",
			CollectorNumber: "1110", SKU: "SGL-MTG-PRM-SECRET_SLD_1110-JAN",
			Finish: "Non-foil", FinishGroup: "Non-foil",
		},
		{
			Name: "Azusa, Lost but Seeking", Set: "Secret Lair Drop", Language: "Japanese",
			CollectorNumber: "1597", SKU: "SGL-MTG-PRM-SECRET_SLD_1597-JAF",
			Finish: "Foil", FinishGroup: "Foil",
		},
	} {
		t.Run(product.SKU, func(t *testing.T) {
			id, err := resolveProduct(b, GameMagic, product)
			if err != nil {
				t.Fatalf("resolveProduct: %v", err)
			}
			co, err := b.GetUUID(id)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != "SLD" || !strings.HasSuffix(co.Number, "jpn") || co.Language != "Japanese" {
				t.Errorf("got %s #%s (%s), want an SLD Japanese copy", co.SetCode, co.Number, co.Language)
			}
		})
	}
}
