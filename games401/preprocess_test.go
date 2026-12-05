package games401

import (
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mtgban/go-mtgban/internal/datastore"
	"github.com/mtgban/go-mtgban/internal/storepass"
	"github.com/mtgban/go-mtgban/matcher"

	_ "github.com/mtgban/go-mtgban/matcher/magic"
)

var (
	datastoreOnce    sync.Once
	datastoreErr     error
	datastoreBackend *matcher.Backend
)

// realDatastore reads the Magic datastore the first time a test asks for it,
// and skips where the run carries none.
func realDatastore(t *testing.T) *matcher.Backend {
	t.Helper()
	datastoreOnce.Do(func() {
		path := os.Getenv("ALLPRINTINGS5_PATH")
		if path == "" {
			return
		}
		datastoreBackend, datastoreErr = datastore.Read("magic", path)
	})
	if datastoreErr != nil {
		t.Fatal(datastoreErr)
	}
	if datastoreBackend == nil {
		t.Skip("Need ALLPRINTINGS5_PATH set to run this test")
	}
	return datastoreBackend
}

// row is a product as the feed sends it, reduced to what resolution reads.
func row(display, finish, sku string, tags ...string) storepass.Product {
	return storepass.Product{
		DisplayName:    display,
		SelectedFinish: finish,
		Tags:           tags,
		ProductType:    "Magic: The Gathering Singles",
		RetailVariants: []storepass.RetailVariant{{Title: "NM", SKU: sku}},
	}
}

func TestMagicPrinting(t *testing.T) {
	for _, tt := range []struct {
		display, variantSKU string
		code, sku, number   string
	}{
		{"Abstruse Appropriation (Foil) (MH3)", "MTGF-FNR_009-MH3-177", "MH3", "MH3", "177"},
		{"Black Lotus (LEA)", "MTGN-CS_001-LEA-232SP", "LEA", "LEA", "232"},
		{"Abolish - PCY Reprint (PLST)", "MTGN-SEA_000-PLST-PCY-1", "PLST", "PLST", "PCY-1"},
		// The sku spells a prerelease set its own way; the title does not.
		{"Aang's Iceberg - Prerelease Promo (Foil) (PTLA)", "MTGF-F109-PRETLA-005", "PTLA", "PRETLA", "005"},
		{"Untagged Title", "MTGN-000-SLD-2618", "SLD", "SLD", "2618"},
	} {
		code, sku, number := magicPrinting(row(tt.display, "", tt.variantSKU))
		if code != tt.code || sku != tt.sku || number != tt.number {
			t.Errorf("%q %q: got %s %s %s, want %s %s %s", tt.display, tt.variantSKU, code, sku, number, tt.code, tt.sku, tt.number)
		}
	}
}

func TestMagicFinish(t *testing.T) {
	for _, tt := range []struct {
		display, selected, want string
	}{
		{"Accursed Marauder - Retro Frame (Foil) (MH3)", "foil", matcher.FinishFoil},
		{"Aether Spike - Retro Frame (MH3)", "nonfoil", matcher.FinishNonfoil},
		// The feed calls an etched card foil; the title does not.
		{"Arna Kennerud, Skycaptain (Etched) (MH3)", "foil", matcher.FinishEtched},
		// A rainbow foil the feed calls nonfoil.
		{"Aerith's Curaga Magic // Heroic Intervention - Secret Lair x FINAL FANTASY: Grimoire (Rainbow Foil) (SLD)", "nonfoil", matcher.FinishFoil},
		{"Some Card (Non-Foil) (SLD)", "foil", matcher.FinishNonfoil},
		{"Some Card (SLD)", "etched", matcher.FinishEtched},
	} {
		got := magicFinish(row(tt.display, tt.selected, ""))
		if got != tt.want {
			t.Errorf("%q: got %s, want %s", tt.display, got, tt.want)
		}
	}
}

// Without a finish in the title, the sku's letter outranks the feed's
// finish, which disagrees with it on some rows.
func TestMagicFinishFromSKU(t *testing.T) {
	got := magicFinish(row("Aether Refinery - Extended Art (M3C)", "foil", "MTGN-CM_032-M3C-054"))
	if got != matcher.FinishNonfoil {
		t.Errorf("got %s, want the sku's nonfoil", got)
	}
	got = magicFinish(row("Abaddon the Despoiler (40K)", "nonfoil", "MTGE-ENR_009-40K-319"))
	if got != matcher.FinishEtched {
		t.Errorf("got %s, want the sku's etched", got)
	}
}

func TestNumbersAgree(t *testing.T) {
	for _, tt := range []struct {
		catalog, store string
		want           bool
	}{
		{"341", "0341", true},
		{"115★", "115", true},
		{"267†", "267", true},
		{"148//153", "0153", true},
		{"681Φ", "0681", true},
		{"SNC-51", "SNC-51", true},
		{"SNC-51", "51", false},
		{"DD1-33", "EVG-33", false},
		{"164s", "164", false},
		{"0", "000", true},
	} {
		got := numbersAgree(tt.catalog, tt.store)
		if got != tt.want {
			t.Errorf("numbersAgree(%q, %q) = %v, want %v", tt.catalog, tt.store, got, tt.want)
		}
	}
}

func TestMagicLanguage(t *testing.T) {
	for _, tt := range []struct {
		display, sku, want string
	}{
		{"Abundant Harvest - Japanese (STA)", "MTGN-SEB_001-STA-111", "Japanese"},
		{"Lotus Field - Japan Showcase - Japanese Language (Fracture Foil) (EOE)", "MTGF-F000-EOE-300", "Japanese"},
		{"Skullclamp - Special Guest: Yoji Shinkawa Secret Lair (Japanese) (SLD)", "MTGN-000-SLD-1112_JP", "Japanese"},
		{"Phyrexian Walker - VIS Reprint Italian (PLST)", "MTGN-SEA_000-PLST-VIS-152_ITALIAN", "Italian"},
		// Any word past the name, where the sku carries no suffix.
		{"Vorstclaw - M20 Reprint Spanish (PLST)", "MTGN-SEA_000-PLST-M20-201", "Spanish"},
		{"Gala Greeters (451) - Borderless Box Topper - Simplified Chinese (Foil) (SNC)", "MTGF-F093-SNC-451", "Chinese"},
		{"Arcane Signet - Dwarvish Language (HOC)", "MTGN-CM_043-HOC-095", "Dwarvish"},
		{"Ajani, Sleeper Agent - Phyrexian (DMU)", "MTGN-000-DMU-268", "Phyrexian"},
		// Phyrexian names a drop or a frame, and the card's own name is
		// not read.
		{"Batterskull - Phyrexian Faves (SLD)", "MTGN-000-SLD-1206", ""},
		{"Forest - Phyrexianized Full Art (271) (ONE)", "MTGN-000-ONE-271", ""},
		{"Phyrexian Arena - CN2 Reprint (PLST)", "MTGN-SEA_000-PLST-CN2-109", ""},
		// The batch's underscore and a resale stamp name no language.
		{"Black Lotus (LEA)", "MTGN-CS_001-LEA-232", ""},
		{"Calamity Bearer - Resale Promo (Foil) (KLD)", "MTGF-F086-PKHM-125_RESALE", ""},
		// A set code is not read as a language code.
		{"Some Card (PT)", "MTGN-000-PT-1", ""},
	} {
		got := magicLanguage(row(tt.display, "", tt.sku))
		if got != tt.want {
			t.Errorf("%q %q: got %q, want %q", tt.display, tt.sku, got, tt.want)
		}
	}
}

func TestTCGIDs(t *testing.T) {
	product := row("x", "", "", "Rarity_Rare", "TCG_632127")
	product.ProductData.TCGProductID = 632126
	got := tcgIDs(product)
	if !slices.Equal(got, []string{"632127", "632126"}) {
		t.Errorf("got %v, want the tag first, then the record", got)
	}
	product.ProductData.TCGProductID = 632127
	got = tcgIDs(product)
	if !slices.Equal(got, []string{"632127"}) {
		t.Errorf("got %v, want the shared id once", got)
	}
}

func withRecord(product storepass.Product, tcgID int64) storepass.Product {
	product.ProductData.TCGProductID = tcgID
	return product
}

// Rows read off the live feed, each landing where its title and sku say.
func TestResolveMagic(t *testing.T) {
	b := realDatastore(t)
	g, err := NewScraper(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		desc    string
		product storepass.Product
		set     string
		number  string
		finish  string
	}{
		{
			"a plain foil",
			row("Abstruse Appropriation (Foil) (MH3)", "foil", "MTGF-FNR_009-MH3-177", "TCG_552854"),
			"MH3", "177", matcher.FinishFoil,
		},
		{
			"an etched card the feed calls foil",
			row("Arna Kennerud, Skycaptain (Etched) (MH3)", "foil", "MTGE-ENR_009-MH3-485", "TCG_553799"),
			"MH3", "485", matcher.FinishEtched,
		},
		{
			"a List reprint",
			row("Abolish - PCY Reprint (PLST)", "nonfoil", "MTGN-SEA_000-PLST-PCY-1", "TCG_581237"),
			"PLST", "PCY-1", matcher.FinishNonfoil,
		},
		{
			"a prerelease promo",
			row("Aang's Iceberg - Prerelease Promo (Foil) (PTLA)", "foil", "MTGF-F109-PRETLA-005", "TCG_663090"),
			"PTLA", "5s", matcher.FinishFoil,
		},
		{
			// The set also holds the intro pack printing at the sku's 164.
			"a prerelease promo beside a plain one at its number",
			row("Ankle Shanker - Prerelease Promo (Foil) (PKTK)", "foil", "MTGF-F065-PREKTK-164", "TCG_93362"),
			"PKTK", "164s", matcher.FinishFoil,
		},
		{
			// The card record names the plain card, 632126.
			"a rainbow foil the feed calls nonfoil",
			withRecord(row("Aerith's Curaga Magic // Heroic Intervention - Secret Lair x FINAL FANTASY: Grimoire (Rainbow Foil) (SLD)",
				"nonfoil", "MTGF-F000-SLD-1872", "TCG_632127"), 632126),
			"SLD", "1872★", matcher.FinishFoil,
		},
		{
			// The title files the promo under its set; the id is right.
			"a promo the title files under its set",
			row("Drogskol Cavalry - Intro Pack (Foil) (SOI)", "foil", "MTGF-F070-PSOI-015", "TCG_115403"),
			"PSOI", "15", matcher.FinishFoil,
		},
		{
			"a Game Day promo the title files under its expansion",
			row("Memnite - Game Day Promo (SOM)", "nonfoil", "MTGN-053-PSOM-174", "TCG_48126"),
			"DCI", "61", matcher.FinishNonfoil,
		},
		{
			"a Game Day promo the title files under the store's promo code",
			row("Dungrove Elder - Game Day Promo (Foil) (PM12)", "foil", "MTGF-FCS_014-PM12-171", "TCG_48133"),
			"DCI", "80", matcher.FinishFoil,
		},
		{
			"a Secret Lair card the title calls by its printed name",
			row("Hawkins National Laboratory // The Upside Down - Stranger Things (SLD)", "nonfoil", "MTGN-000-SLD-0609", "TCG_252008"),
			"SLD", "609", matcher.FinishNonfoil,
		},
		{
			"a double-faced card the title calls by its printed names",
			row("Doric, Nature's Warden // Doric, Owlbear Avenger - D&D: Honor Among Thieves (SLD)", "nonfoil", "MTGN-000-SLD-1241", "TCG_490223"),
			"SLD", "1241", matcher.FinishNonfoil,
		},
		{
			"one face of a double-faced token",
			row("Treasure Token - The Walking Dead (Foil) (SLD)", "foil", "MTGF-F000-SLD-0153", "TCG_224146"),
			"SLD", "148//153", matcher.FinishFoil,
		},
		{
			"both faces of a double-faced token",
			row("Dog Token // Cat Token (Foil) (SLD)", "foil", "MTGF-F000-SLD-1516", "TCG_533867"),
			"SLD", "1516//1517", matcher.FinishFoil,
		},
		{
			"a Step-and-Compleat foil the sku numbers without its mark",
			row("Shadowborn Apostle - (Step-and-compleat Foil) (SLD)", "foil", "MTGF-F000-SLD-0681_COMPLEAT", "TCG_493751"),
			"SLD", "681Φ", matcher.FinishFoil,
		},
		{
			// The title writes KLD; the sku and the id agree on PKHM.
			"a promo whose sku names the set the title does not",
			row("Calamity Bearer - Resale Promo (Foil) (KLD)", "foil", "MTGF-F086-PKHM-125_RESALE", "TCG_492562"),
			"PKHM", "125★", matcher.FinishFoil,
		},
	} {
		cardID, err := g.resolve(tt.product)
		if err != nil {
			t.Errorf("%s: %v", tt.desc, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		if co.SetCode != tt.set || co.Number != tt.number || co.Finish != tt.finish {
			t.Errorf("%s: landed %s %s %s, want %s %s %s", tt.desc, co.SetCode, co.Number, co.Finish, tt.set, tt.number, tt.finish)
		}
	}
}

// A tag naming another printing than the sku is refused rather than read by
// wording, and a language copy lands on the copy, not the English card.
func TestResolveMagicRefusalsAndLanguage(t *testing.T) {
	b := realDatastore(t)
	g, err := NewScraper(b)
	if err != nil {
		t.Fatal(err)
	}
	// The tag names The List's A25-33 reprint; the sku its DMR-24 one.
	_, err = g.resolve(row("Savannah Lions - DMR Reprint (PLST)", "nonfoil", "MTGN-SEA_000-PLST-DMR-24", "TCG_203299"))
	if err == nil || !strings.Contains(err.Error(), "not the sku's number DMR-24") {
		t.Errorf("a tag naming another List reprint than the sku: %v", err)
	}

	// A plain listing tagged with a Game Day promo's id.
	_, err = g.resolve(row("Memnite (SOM)", "nonfoil", "MTGN-053-PSOM-174", "TCG_48126"))
	if err == nil {
		t.Error("a plain listing landed on the Game Day promo its tag names")
	}

	// The store swaps the two promo packs' tags.
	_, err = g.resolve(row("Darklight Phoenix - Promo Pack (Foil) (PFRA)", "foil", "MTGF-F115-PFRA-053", "TCG_719580"))
	if err == nil {
		t.Error("a tag naming another card than the title was kept")
	}

	// A prerelease listing tagged with the plain card's id.
	_, err = g.resolve(row("Aclazotz, Deepest Betrayal // Temple of the Dead - Prerelease Promo (Foil) (PLCI)", "foil", "MTGF-F099-PRELCI-088", "TCG_524352"))
	if err == nil || !strings.Contains(err.Error(), "not the title's set PLCI") {
		t.Errorf("a prerelease listing tagged with the plain card's id: %v", err)
	}

	cardID, err := g.resolve(row("Abundant Harvest - Japanese (STA)", "nonfoil", "MTGN-SEB_001-STA-111", "TCG_235174"))
	if err != nil {
		t.Fatal(err)
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		t.Fatal(err)
	}
	if co.Language != "Japanese" || co.SetCode != "STA" {
		t.Errorf("landed %s %s in %s, want the Japanese STA copy", co.SetCode, co.Number, co.Language)
	}

	// No id: the wording lands Legends Italian, a set of its own under LEG.
	cardID, err = g.resolve(row("Chain Lightning (Fulmini a Catena) - Italian (LEG)", "", "MTGN-003-LEG_ITALIAN-137"))
	if err != nil {
		t.Fatal(err)
	}
	co, err = b.GetUUID(cardID)
	if err != nil {
		t.Fatal(err)
	}
	if co.SetCode != "LEGITA" || co.Number != "137" {
		t.Errorf("landed %s %s in %s, want LEGITA 137", co.SetCode, co.Number, co.Language)
	}

	_, err = g.resolve(row("2000 Jon Finkel Decklist Card (WC00)", "nonfoil", "MTGN-000-WC00-jf0b", "TCG_163895"))
	if !errors.Is(err, matcher.ErrUnsupported) {
		t.Errorf("a decklist card was not unsupported: %v", err)
	}
}

// The buylist carries no language code of its own, so a copy has to land
// where the retail row's code puts it from its title and sku alone.
func TestResolveMagicLanguageBothModes(t *testing.T) {
	b := realDatastore(t)
	g, err := NewScraper(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		display, finish, sku, tag, lang string
		set, number, language           string
	}{
		{
			"Vorstclaw - M20 Reprint Spanish (PLST)", "nonfoil", "MTGN-SEA_000-PLST-M20-201", "TCG_583319", "es",
			"PLST", "M20-201", "Spanish",
		},
		{
			"Chord of Calling - 30th Anniversary Promo - Portuguese (Foil) (P30A)", "foil", "MTGF-F000-P30A-013", "TCG_453555", "pt",
			"P30A", "13", "Portuguese (Brazil)",
		},
		{
			"Grizzled Leotau - ARB Reprint (Only in Portuguese) (PLST)", "nonfoil", "MTGN-SEA_000-PLST-ARB-69", "TCG_582940", "pt",
			"PLST", "ARB-69", "Portuguese (Brazil)",
		},
	} {
		buylist := row(tt.display, tt.finish, tt.sku, tt.tag)
		retail := row(tt.display, tt.finish, tt.sku, tt.tag)
		retail.ProductData.Lang = tt.lang
		for mode, product := range map[string]storepass.Product{"buylist": buylist, "retail": retail} {
			cardID, err := g.resolve(product)
			if err != nil {
				t.Errorf("%s %s: %v", mode, tt.display, err)
				continue
			}
			co, err := b.GetUUID(cardID)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != tt.set || co.Number != tt.number || co.Language != tt.language {
				t.Errorf("%s %s: landed %s %s in %s, want %s %s in %s", mode, tt.display,
					co.SetCode, co.Number, co.Language, tt.set, tt.number, tt.language)
			}
		}
	}
}

// Only the retail row codes this List reprint Japanese, and the datastore
// files the copy as M19-185j, which the English card's id does not lead to.
func TestProcessProductRetailLanguage(t *testing.T) {
	b := realDatastore(t)
	g, err := NewScraper(b)
	if err != nil {
		t.Fatal(err)
	}
	product := row("Gigantosaurus - M19 Reprint (PLST)", "nonfoil", "MTGN-SEA_000-PLST-M19-185", "TCG_222411")
	product.ID = "BuztcaRyeg"
	product.RetailVariants[0].Price = 4
	product.RetailVariants[0].InventoryQuantity = 2
	product.BuyVariants = []storepass.BuyVariant{{ID: 1, Title: "NM", OfferPrice: 2}}
	g.buys = map[string]bool{"NM": true}
	retail := product
	retail.ProductData.Lang = "ja"
	g.processProduct(storepass.ModeRetail, retail)
	g.processProduct(storepass.ModeBuylist, product)

	for mode, ids := range map[string][]string{
		"retail":  slices.Collect(maps.Keys(g.inventory)),
		"buylist": slices.Collect(maps.Keys(g.buylist)),
	} {
		if len(ids) != 1 {
			t.Errorf("%s priced %d cards, want 1", mode, len(ids))
			continue
		}
		co, err := b.GetUUID(ids[0])
		if err != nil {
			t.Fatal(err)
		}
		if co.SetCode != "PLST" || co.Number != "M19-185j" || co.Language != "Japanese" {
			t.Errorf("%s landed %s %s in %s, want PLST M19-185j in Japanese", mode, co.SetCode, co.Number, co.Language)
		}
	}
}

// processProduct keeps only the game's singles, prices retail variants in
// stock and offers the store shows in a condition it buys, in dollars, and
// measures each offer against the retail price of its own condition.
func TestProcessProduct(t *testing.T) {
	g, err := NewScraper(realDatastore(t))
	if err != nil {
		t.Fatal(err)
	}
	g.rate = 0.5
	g.buys = map[string]bool{"NM": true, "SP": true, "MP": true}

	product := row("Abstruse Appropriation (Foil) (MH3)", "foil", "MTGF-FNR_009-MH3-177", "TCG_552854")
	product.ProductID = 7950617739451
	product.Handle = "abstruse-appropriation-foil-mh3"
	product.RetailVariants = []storepass.RetailVariant{
		{Title: "NM", SKU: "MTGF-FNR_009-MH3-177", Price: 20, InventoryQuantity: 2},
		{Title: "SP", SKU: "MTGF-FNR_009-MH3-177SP", Price: 18},
	}
	product.BuyVariants = []storepass.BuyVariant{
		{ID: 1, Title: "NM", OfferPrice: 10},
		{ID: 2, Title: "SP", OfferPrice: 8, OfferHidden: true},
		{ID: 3, Title: "MP", OfferPrice: 0},
		{ID: 4, Title: "HP", OfferPrice: 4},
	}
	other := product
	other.ProductType = "Pokemon Singles"
	other.ProductID = 1

	// Fed alone, since the copy would otherwise merge into the real row.
	for _, mode := range []string{storepass.ModeRetail, storepass.ModeBuylist} {
		g.processProduct(mode, other)
	}
	if len(g.inventory) != 0 || len(g.buylist) != 0 {
		t.Fatalf("another game's row priced %d retail and %d buylist cards", len(g.inventory), len(g.buylist))
	}
	for _, mode := range []string{storepass.ModeRetail, storepass.ModeBuylist} {
		g.processProduct(mode, product)
	}

	if len(g.inventory) != 1 || len(g.buylist) != 1 {
		t.Fatalf("priced %d retail and %d buylist cards, want one of each", len(g.inventory), len(g.buylist))
	}
	for _, entries := range g.inventory {
		if len(entries) != 1 {
			t.Fatalf("retail entries %v, want the NM variant in stock alone", entries)
		}
		e := entries[0]
		if e.Conditions != "NM" || e.Price != 10 || e.Quantity != 2 || e.OriginalID != "7950617739451" ||
			e.URL != "https://store.401games.ca/products/abstruse-appropriation-foil-mh3" {
			t.Errorf("retail entry %+v", e)
		}
	}
	for _, entries := range g.buylist {
		if len(entries) != 1 {
			t.Fatalf("buylist entries %v, want the shown NM offer alone", entries)
		}
		e := entries[0]
		if e.Conditions != "NM" || e.BuyPrice != 5 || e.PriceRatio != 50 || e.InstanceID != "1" {
			t.Errorf("buylist entry %+v", e)
		}
	}

	want := map[string]int{
		"products of another type":         2,
		"variants out of stock":            1,
		"hidden offers":                    1,
		"offers at no price":               1,
		"offers in a condition not bought": 1,
	}
	if !maps.Equal(g.skipped, want) {
		t.Errorf("skipped %v, want %v", g.skipped, want)
	}
}
