package manapool

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mtgban/go-mtgban/internal/datastore"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"

	_ "github.com/mtgban/go-mtgban/matcher/magic"
)

// TestMain loads the datastore when one is configured; the unit test below
// reads no cards, so a checkout without it still runs that.
var (
	datastoreOnce sync.Once
	datastoreErr  error
	datastoreB    *matcher.Backend
)

// withMagic loads the Magic datastore the first time a test asks for it, and
// skips where the run carries none.
func withMagic(t *testing.T) *matcher.Backend {
	t.Helper()
	datastoreOnce.Do(func() {
		path := os.Getenv("ALLPRINTINGS5_PATH")
		if path == "" {
			return
		}
		datastoreB, datastoreErr = datastore.Read("magic", path)
	})
	if datastoreErr != nil {
		t.Fatal(datastoreErr)
	}
	if datastoreB == nil {
		t.Skip("Need ALLPRINTINGS5_PATH set to run this test")
	}
	return datastoreB
}

// TestAddCheapestKeepsTheLowerPrice pins that a printing the store files under
// more than one product is priced once per grade, at the lower of the prices
// it arrives with, whichever product arrives first, holding every product's
// copies.
func TestAddCheapestKeepsTheLowerPrice(t *testing.T) {
	mp := NewScraper(&matcher.Backend{})
	mp.addCheapest("card", &mtgban.InventoryEntry{Conditions: mtgban.NM, Price: 25, Available: 3, URL: "first", InstanceID: "p1"})
	mp.addCheapest("card", &mtgban.InventoryEntry{Conditions: mtgban.NM, Price: 15, Available: 1, URL: "cheaper", InstanceID: "p2"})
	mp.addCheapest("card", &mtgban.InventoryEntry{Conditions: mtgban.NM, Price: 40, Available: 2, URL: "dearer", InstanceID: "p3"})
	mp.addCheapest("card", &mtgban.InventoryEntry{Conditions: mtgban.SP, Price: 9, URL: "other-grade"})

	got := map[mtgban.Condition]mtgban.InventoryEntry{}
	for _, e := range mp.Inventory()["card"] {
		got[e.Conditions] = e
	}
	if len(got) != 2 {
		t.Fatalf("published %d grades, want NM and SP: %+v", len(got), got)
	}
	if got[mtgban.NM].Price != 15 || got[mtgban.NM].URL != "cheaper" || got[mtgban.NM].InstanceID != "p2" {
		t.Errorf("NM is %.0f from %q (%s), want 15 from the cheaper product, p2", got[mtgban.NM].Price, got[mtgban.NM].URL, got[mtgban.NM].InstanceID)
	}
	if got[mtgban.NM].Available != 6 || got[mtgban.NM].Quantity != 1 {
		t.Errorf("NM has %d available and quantity %d, want the 6 of all three products and one", got[mtgban.NM].Available, got[mtgban.NM].Quantity)
	}
	if got[mtgban.SP].Price != 9 {
		t.Errorf("SP is %.0f, want 9", got[mtgban.SP].Price)
	}
}

// TestPriceResolvesTokenPairing pins a row whose own scryfall_id names one
// face of a sheet, the Squirrel of Squirrel // Starscape Cleric, landing on
// the pairing matcher/magic derives for it.
func TestPriceResolvesTokenPairing(t *testing.T) {
	b := withMagic(t)

	card := Product{
		URL:       "https://manapool.com/card/tblb/15-23/squirrel-starscape-cleric",
		ProductID: "000c21ee-d464-4e49-a8f0-a31280e8c453", SetCode: "TBLB", Number: "15-23",
		Name:       "Squirrel // Starscape Cleric",
		ScryfallID: "5a6ec62e-0e9b-4312-bfe8-cc85d76fd9e0", TcgplayerProductID: 561444,
		LanguageID: "EN", ConditionID: "NM", FinishID: "NF", LowPrice: 35, AvailableQuantity: 1,
	}
	mp := NewScraper(b)
	mp.price([]Product{card})

	found := false
	for id, entries := range mp.Inventory() {
		if len(entries) == 0 || entries[0].URL != "https://manapool.com/card/tblb/15-23/squirrel-starscape-cleric?conditions=NM&finish=nonfoil" {
			continue
		}
		found = true
		co, err := b.GetUUID(id)
		if err != nil {
			t.Fatalf("GetUUID(%s) = %v", id, err)
		}
		if co.Identifiers["derivedTokenPair"] != "true" {
			t.Errorf("resolved to %q, want a derived token pairing", co.Name)
		}
	}
	if !found {
		t.Fatal("listing produced no inventory entry, want the combined pairing to resolve")
	}
}

// zombieKnight is a two-sided token sheet as the lists carry one: a scryfall
// id for each face and none of the sheet's own.
var zombieKnight = Product{
	URL:       "https://manapool.com/card/t2x2/5-12/zombie-knight",
	ProductID: "4d452ab1-a477-4f98-b4ff-54b7a694a21c", SetCode: "T2X2", Number: "5-12",
	Name: "Zombie // Knight", TcgplayerProductID: 278900,
	ScryfallIDs: []string{"31603503-fd3a-4c57-90ad-4175bb2c8150", "b73ee667-09a1-40b9-85e8-902d9c06adcf"},
	LanguageID:  "EN", ConditionID: "NM", FinishID: "NF", LowPrice: 15, AvailableQuantity: 246,
	PriceMarket: 20, PriceMarketFoil: 31,
}

// sheetFinishes answers the finishes inventory prices on the pairing of the
// two faces zombieKnight names, failing on any other printing.
func sheetFinishes(t *testing.T, b *matcher.Backend, inventory mtgban.InventoryRecord) map[bool]float64 {
	t.Helper()
	got := map[bool]float64{}
	for id, entries := range inventory {
		co, err := b.GetUUID(id)
		if err != nil {
			t.Fatalf("GetUUID(%s) = %v", id, err)
		}
		var faces []string
		for _, part := range []string{"tokenPairPartA", "tokenPairPartB"} {
			face, err := b.GetUUID(co.Identifiers[part])
			if err == nil {
				faces = append(faces, face.Identifiers["scryfallId"])
			}
		}
		slices.Sort(faces)
		if co.Identifiers["derivedTokenPair"] != "true" || !slices.Equal(faces, zombieKnight.ScryfallIDs) {
			t.Fatalf("landed on %s %s %s, want the pairing of both faces", co.Name, co.SetCode, co.Number)
		}
		got[co.Foil] = entries[0].Price
	}
	return got
}

// TestPriceResolvesSheetByBothFaces pins that a sheet is priced on the
// pairing of the two faces it names, in each finish it is listed in.
func TestPriceResolvesSheetByBothFaces(t *testing.T) {
	b := withMagic(t)

	foil := zombieKnight
	foil.FinishID = "FO"
	foil.LowPrice = 30
	mp := NewScraper(b)
	mp.price([]Product{zombieKnight, foil})

	got := sheetFinishes(t, b, mp.Inventory())
	if len(got) != 2 {
		t.Errorf("priced finishes %v, want nonfoil and foil", got)
	}
}

// TestIndexResolvesSheetByBothFaces pins the same for the market valuation.
func TestIndexResolvesSheetByBothFaces(t *testing.T) {
	b := withMagic(t)

	mp := NewScraperIndex(b)
	mp.price([]Product{zombieKnight})

	got := sheetFinishes(t, b, mp.Inventory())
	if got[false] != 0.20 || got[true] != 0.31 {
		t.Errorf("priced %v, want 0.20 nonfoil and 0.31 foil", got)
	}
}

// TestPriceRefusesSheetWithNoPairing pins that a sheet goes unpriced, rather
// than onto one face, when its pairing was never sold in the row's finish or
// the datastore pairs its faces in no product. Thopter // Treasure pairs a
// nonfoil-only Commander token (TAFC 12) with TAFR 15, so it prices nonfoil
// alone; the Secret Lair Cat sheet pairs in no product.
func TestPriceRefusesSheetWithNoPairing(t *testing.T) {
	b := withMagic(t)

	thopterTreasure := Product{URL: "https://manapool.com/card/tafc/12-tafr-15/thopter-treasure",
		ProductID: "a571bcd3-1cf1-4b74-8354-4931fb9c6f8a", SetCode: "TAFC", Number: "12-TAFR-15",
		Name: "Thopter // Treasure", TcgplayerProductID: 244291,
		ScryfallIDs: []string{"0b7388df-6f76-4e96-9a28-62c8c0e6c9d4", "a3a684b7-27e0-4d9e-a064-9e03c6e50c89"},
		LanguageID:  "EN", ConditionID: "NM", FinishID: "NF", LowPrice: 24, AvailableQuantity: 36}
	foil := thopterTreasure
	foil.FinishID = "FO"
	cat := Product{URL: "https://manapool.com/card/sld/27-28/cat",
		ProductID: "ad3d8f46-d5c9-4fbc-be01-34c2caf9ac87", SetCode: "SLD", Number: "27-28",
		Name: "Cat", TcgplayerProductID: 205262,
		ScryfallIDs: []string{"255dcc91-7b3d-4b58-85f3-b21be805966e", "340fb06f-4bb0-4d23-b08c-8b1da4a8c2ad"},
		LanguageID:  "EN", ConditionID: "NM", FinishID: "NF", LowPrice: 584, AvailableQuantity: 5}

	for _, tc := range []struct {
		row  Product
		want int
	}{
		{thopterTreasure, 1},
		{foil, 0},
		{cat, 0},
	} {
		mp := NewScraper(b)
		mp.price([]Product{tc.row})
		if len(mp.Inventory()) != tc.want {
			t.Errorf("%s %s %s priced %d printings, want %d", tc.row.Name, tc.row.SetCode, tc.row.FinishID, len(mp.Inventory()), tc.want)
		}
	}
}

// TestSheetTreatedTwiceIsSkipped pins that a foil Eldrazi // Spirit sheet,
// whose foil is printed in two ripple treatments, goes unpriced and unlogged.
func TestSheetTreatedTwiceIsSkipped(t *testing.T) {
	b := withMagic(t)

	row := Product{URL: "https://manapool.com/card/tm3c/1-5/eldrazi-spirit",
		ProductID: "90fd2150-b825-4b0b-80e2-d277ebaabc3a", SetCode: "TM3C", Number: "1-5",
		Name: "Eldrazi // Spirit", TcgplayerProductID: 554384,
		ScryfallIDs: []string{"209a3cfb-2c5a-4a9f-87f8-f9f6e290a88b", "3df8b9f6-f500-4bd5-b53e-c457c6cf0052"},
		LanguageID:  "EN", ConditionID: "NM", FinishID: "FO", LowPrice: 200, AvailableQuantity: 3,
		PriceMarketFoil: 250}

	var logged []string
	logf := func(format string, a ...any) { logged = append(logged, fmt.Sprintf(format, a...)) }
	mp := NewScraper(b)
	mp.logCallback = logf
	mp.price([]Product{row})
	index := NewScraperIndex(b)
	index.logCallback = logf
	index.price([]Product{row})
	if len(mp.Inventory()) != 0 || len(index.Inventory()) != 0 || len(logged) != 0 {
		t.Errorf("priced %d and %d printings, logged %q; want none", len(mp.Inventory()), len(index.Inventory()), logged)
	}
}

// TestPriceRefusesUnresolvedTokenPairing pins the reverse: a Human // Food
// row whose own scryfall_id names the Human alone, with no pairing in the
// datastore, is not priced as a plain Human.
func TestPriceRefusesUnresolvedTokenPairing(t *testing.T) {
	b := withMagic(t)

	card := Product{
		URL:       "https://manapool.com/card/teld/2-18/human-food",
		ProductID: "0013c2f9-2009-4bba-84f2-b3ce8e684e26", SetCode: "TELD", Number: "2-18",
		Name:       "Human // Food",
		ScryfallID: "94057dc6-e589-4a29-9bda-90f5bece96c4", TcgplayerProductID: 200310,
		LanguageID: "EN", ConditionID: "LP", FinishID: "NF", LowPrice: 15, AvailableQuantity: 1,
	}

	// Confirm the risk is real: the plain, unguarded resolution this test
	// exists to prevent really does succeed, silently, on the Human face
	// alone.
	single, err := b.MatchID(card.ScryfallID, false, false)
	if err != nil {
		t.Fatal("Human TELD #2 not present in this datastore")
	}
	if co, _ := b.GetUUID(single); co == nil || co.Name != "Human" {
		t.Fatal("scryfall_id 94057dc6... does not name a bare Human face in this datastore")
	}

	mp := NewScraper(b)
	mp.price([]Product{card})

	for _, entries := range mp.Inventory() {
		for _, e := range entries {
			if strings.HasPrefix(e.URL, card.URL) {
				t.Fatalf("listing produced an inventory entry (%s), want none: no combined entity is on file for Human // Food", e.URL)
			}
		}
	}
}

// TestPriceResolvesNativeCombinedPrinting pins that a two-sided token
// listing mtgjson already models as one native entity of its own - not a
// derived pairing at all - is never routed through the token-pairing
// override: Bounty: The Outsider // Wanted! (Tales of Middle-earth
// Commander) is filed as a single card whose own Name already reads
// "X // Y", and Mana Pool's own scryfall_id for it is that entity's own
// real id, not a lone face's.
func TestPriceResolvesNativeCombinedPrinting(t *testing.T) {
	b := withMagic(t)

	card := Product{
		URL:       "https://manapool.com/card/totc/36/bounty-the-outsider-wanted",
		ProductID: "007fa033-cbe1-4772-a11f-5f7c282b0d01", SetCode: "TOTC", Number: "36",
		Name:       "Bounty: The Outsider // Wanted!",
		ScryfallID: "92d36a9a-c39c-41e6-9f31-4fcb5e820bd9", TcgplayerProductID: 0,
		LanguageID: "EN", ConditionID: "NM", FinishID: "NF", LowPrice: 25, AvailableQuantity: 2,
	}
	mp := NewScraper(b)
	mp.price([]Product{card})

	found := false
	for id, entries := range mp.Inventory() {
		if len(entries) == 0 || !strings.HasPrefix(entries[0].URL, card.URL) {
			continue
		}
		found = true
		co, err := b.GetUUID(id)
		if err != nil {
			t.Fatalf("GetUUID(%s) = %v", id, err)
		}
		if co.Name != "Bounty: The Outsider // Wanted!" {
			t.Errorf("resolved to %q, want the native combined printing", co.Name)
		}
		if co.Identifiers["derivedTokenPair"] == "true" {
			t.Error("resolved to a derived pairing entity, want mtgjson's own native one")
		}
	}
	if !found {
		t.Fatal("Bounty: The Outsider // Wanted! TOTC #36 not present in this datastore")
	}
}

// TestReplayCapturedVariants runs a captured price list through the same
// path Load takes, and pins that no row is refused as a duplicate. It needs
// the datastore and a capture of https://manapool.com/api/v1/prices/variants
// named by MANAPOOL_VARIANTS_PATH; it reports how many grades were repriced
// to a lower product, which is the change this buys.
func TestReplayCapturedVariants(t *testing.T) {
	path := os.Getenv("MANAPOOL_VARIANTS_PATH")
	if path == "" {
		t.Skip("MANAPOOL_VARIANTS_PATH not set")
	}
	b := withMagic(t)
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var doc struct {
		Data []Product `json:"data"`
	}
	if err := json.NewDecoder(f).Decode(&doc); err != nil {
		t.Fatal(err)
	}

	var logged []string
	mp := NewScraper(b)
	mp.logCallback = func(format string, a ...any) { logged = append(logged, fmt.Sprintf(format, a...)) }
	mp.price(doc.Data)

	var dupes int
	for _, l := range logged {
		if strings.Contains(l, "duplicate") {
			dupes++
		}
	}
	if dupes != 0 {
		t.Errorf("%d rows still refused as duplicates; first: %s", dupes, logged[0])
	}
	var rows int
	for _, entries := range mp.Inventory() {
		rows += len(entries)
	}
	t.Logf("%d list rows -> %d inventory rows, %d log lines, %d duplicate refusals", len(doc.Data), rows, len(logged), dupes)
	for _, l := range logged {
		t.Logf("log: %s", l)
	}
}

// TestIndexFoilMarketNeedsAFoilFinish pins that a foil market is recorded on
// the etched copy of a printing sold nonfoil and etched, and not at all on one
// sold nonfoil only, rather than as a second price beside the nonfoil one. A
// printing sold etched only keeps its foil market on its own etched copy, not
// beside the foil one of the number it shares a name with.
func TestIndexFoilMarketNeedsAFoilFinish(t *testing.T) {
	b := withMagic(t)

	rows := []Product{
		{Name: "Carrion Feeder", SetCode: "SLD", Number: "1114", ScryfallID: "c0e175cb-ffea-473f-8422-53273f263016",
			PriceMarket: 4488, PriceMarketFoil: 2546, URL: "https://manapool.com/card/sld/1114/carrion-feeder"},
		{Name: "Arcane Signet", SetCode: "FDC", Number: "245", ScryfallID: "ee7710cf-e73d-479f-bc8d-0e78a0e324d9",
			PriceMarket: 38, PriceMarketFoil: 58, URL: "https://manapool.com/card/fdc/245/arcane-signet"},
		{Name: "Demonlord Belzenlok", SetCode: "SLD", Number: "159", ScryfallID: "27197660-8489-419b-9ad6-29a8713e4673",
			PriceMarket: 155, PriceMarketFoil: 193, URL: "https://manapool.com/card/sld/159/demonlord-belzenlok"},
		{Name: "Demonlord Belzenlok", SetCode: "SLD", Number: "159★", ScryfallID: "5d58cb4d-2091-40c8-b97c-09bf9c022a8b",
			PriceMarketFoil: 241, URL: "https://manapool.com/card/sld/159%E2%98%85/demonlord-belzenlok"},
	}
	mp := NewScraperIndex(b)
	mp.price(rows)

	prices := map[string][]float64{}
	for id, entries := range mp.Inventory() {
		co, err := b.GetUUID(id)
		if err != nil {
			t.Fatalf("GetUUID(%s) = %v", id, err)
		}
		for _, e := range entries {
			key := co.SetCode + " " + co.Number
			if co.Foil {
				key += " foil"
			}
			if co.Etched {
				key += " etched"
			}
			prices[key] = append(prices[key], e.Price)
		}
	}
	if got := prices["SLD 1114"]; len(got) != 1 || got[0] != 44.88 {
		t.Errorf("nonfoil Carrion Feeder is %v, want its market alone", got)
	}
	if got := prices["SLD 1114 etched"]; len(got) != 1 || got[0] != 25.46 {
		t.Errorf("etched Carrion Feeder is %v, want the foil market", got)
	}
	if got := prices["FDC 245"]; len(got) != 1 || got[0] != 0.38 {
		t.Errorf("Arcane Signet is %v, want its nonfoil market alone", got)
	}
	if got := prices["SLD 159"]; len(got) != 1 || got[0] != 1.55 {
		t.Errorf("nonfoil Demonlord Belzenlok is %v, want its market alone", got)
	}
	if got := prices["SLD 159 foil"]; len(got) != 1 || got[0] != 1.93 {
		t.Errorf("foil Demonlord Belzenlok 159 is %v, want its own foil market alone", got)
	}
	if got := prices["SLD 159★ etched"]; len(got) != 1 || got[0] != 2.41 {
		t.Errorf("etched-only Demonlord Belzenlok 159★ is %v, want its foil market", got)
	}
}

// TestPriceKeepsTheListedLanguage pins that a row is priced when its code
// names the language of the printing its scryfall id resolves to, Phyrexian
// included, or one the datastore holds a copy in, and dropped otherwise.
func TestPriceKeepsTheListedLanguage(t *testing.T) {
	b := withMagic(t)

	rows := []Product{
		{Name: "Elesh Norn, Mother of Machines", SetCode: "ONE", Number: "414",
			ScryfallID: "09705595-47c6-4f7c-9351-4004bfa39218", LanguageID: "PH",
			ConditionID: "NM", FinishID: "NF", LowPrice: 2725, AvailableQuantity: 4,
			URL: "https://manapool.com/card/one/414/elesh-norn-mother-of-machines"},
		{Name: "Marang River Regent // Coil and Catch", SetCode: "TDM", Number: "378",
			ScryfallID: "484b5580-b179-4dce-8bdf-d714eb4635e5", LanguageID: "JA",
			ConditionID: "NM", FinishID: "NF", LowPrice: 111, AvailableQuantity: 74,
			URL: "https://manapool.com/card/tdm/378/marang-river-regent-coil-and-catch"},
		{Name: "Angus Mackenzie", SetCode: "LEG", Number: "217",
			ScryfallID: "57264bd9-94f6-4d4d-baff-2b2900585635", LanguageID: "IT",
			ConditionID: "NM", FinishID: "NF", LowPrice: 100, AvailableQuantity: 1,
			URL: "https://manapool.com/card/leg/217/angus-mackenzie"},
		{Name: "Sword of Truth and Justice", SetCode: "SLD", Number: "1867",
			ScryfallID: "f5208aff-a33e-48d9-94eb-98a517099741", LanguageID: "JA",
			ConditionID: "NM", FinishID: "FO", LowPrice: 1400, AvailableQuantity: 1,
			URL: "https://manapool.com/card/sld/1867/sword-of-truth-and-justice"},
	}
	mp := NewScraper(b)
	mp.price(rows)

	got := map[string]bool{}
	for id := range mp.Inventory() {
		co, err := b.GetUUID(id)
		if err != nil {
			t.Fatalf("GetUUID(%s) = %v", id, err)
		}
		got[co.Language] = true
		if co.Language == "Japanese" && !co.Foil {
			t.Error("priced a nonfoil Japanese copy for a foil row")
		}
	}
	for _, lang := range []string{"Phyrexian", "Italian", "Japanese"} {
		if !got[lang] {
			t.Errorf("no %s printing priced", lang)
		}
	}
	if len(mp.Inventory()) != 3 {
		t.Errorf("priced %d printings, want 3: the TDM Japanese row has no copy", len(mp.Inventory()))
	}
}

// TestPriceResolvesReversibleCardInTokenLookalikeSet pins that a listing named
// "X // Y" in a set of real cards is not taken for a pairing of two tokens
// because the set's code starts with a T: Marang River Regent // Coil and
// Catch (Tarkir: Dragonstorm) is a card the datastore files under its front
// face.
func TestPriceResolvesReversibleCardInTokenLookalikeSet(t *testing.T) {
	b := withMagic(t)

	card := Product{
		URL:       "https://manapool.com/card/tdm/378/marang-river-regent-coil-and-catch",
		ProductID: "71fddb8b-7d80-4a59-b10a-fa4cabb9aaef", SetCode: "TDM", Number: "378",
		Name:       "Marang River Regent // Coil and Catch",
		ScryfallID: "484b5580-b179-4dce-8bdf-d714eb4635e5", TcgplayerProductID: 623988,
		LanguageID: "EN", ConditionID: "NM", FinishID: "NF", LowPrice: 111, AvailableQuantity: 74,
	}
	mp := NewScraper(b)
	mp.price([]Product{card})

	for id := range mp.Inventory() {
		co, err := b.GetUUID(id)
		if err != nil {
			t.Fatalf("GetUUID(%s) = %v", id, err)
		}
		if co.SetCode != "TDM" || co.Number != "378" {
			t.Errorf("landed on %s %s, want TDM 378", co.SetCode, co.Number)
		}
		return
	}
	t.Fatal("listing produced no inventory entry")
}
