package slabtitle

import (
	"bufio"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/mtgban/go-mtgban/internal/datastore"
	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/magic"
)

// magicPathVariable names the Magic datastore (MTGJSON's AllPrintings), as
// every Magic suite of the repository reads it; internal/gametest knows
// only the games the datastore generator builds.
const magicPathVariable = "ALLPRINTINGS5_PATH"

// magicOnce reads the Magic datastore and builds the matcher once per test
// binary: the file is large and slow to read. magicBuilt and magicErr are
// what it built.
var (
	magicOnce  sync.Once
	magicBuilt *Magic
	magicErr   error
)

// magic builds the matcher from the Magic datastore, skipping the test
// where the run carries none.
func magic(t *testing.T) *Magic {
	t.Helper()
	path := os.Getenv(magicPathVariable)
	if path == "" {
		t.Skipf("Need %s set to run this test", magicPathVariable)
	}
	magicOnce.Do(func() {
		var b *matcher.Backend
		b, magicErr = datastore.Read(matcher.GameMagic, path)
		if magicErr == nil {
			magicBuilt, magicErr = NewMagic(b)
		}
	})
	if magicErr != nil {
		t.Fatal(magicErr)
	}
	return magicBuilt
}

// magicCase is a row and the verdict it must end with: the product and
// printing when matched, the reason otherwise.
type magicCase struct {
	row      Row
	status   Status
	product  int64
	printing string
	reason   string
}

// titled is a sale row with the title given and nothing stated beside it.
func titled(title string) Row {
	return Row{Kind: "sale", Source: "fanatics", ID: "x", Game: "Magic", Title: title}
}

// checkMagic matches each case's row and fails each whose verdict is not the
// one given.
func checkMagic(t *testing.T, m *Magic, cases []magicCase) {
	t.Helper()
	for _, tt := range cases {
		got := m.Match(tt.row)
		if got.Status != tt.status || got.ProductID != tt.product || got.Printing != tt.printing || got.Reason != tt.reason {
			t.Errorf("%q (number %q):\n got %s %d %q %q (candidates %v)\nwant %s %d %q %q", tt.row.Title, tt.row.Number,
				got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.status, tt.product, tt.printing, tt.reason)
		}
	}
}

func TestMagicMatchesAProductAndItsPrinting(t *testing.T) {
	m := magic(t)
	got := m.Match(titled("1993 Magic The Gathering MTG Beta Black Lotus BGS 9 MINT"))
	if got.Status != Matched || got.ProductID != 8687 || got.Printing != "Normal" {
		t.Fatalf("got %s %d %q (%s), want matched 8687 Normal", got.Status, got.ProductID, got.Printing, got.Reason)
	}
	want, err := m.backend.Match(&matcher.InputCard{ID: "8687", Finish: "Normal"})
	if err != nil || got.CardID != want {
		t.Errorf("CardID = %q, want the site's own resolution %q (%v)", got.CardID, want, err)
	}
	if got.Grader != "BGS" || got.Grade != 9 || got.Method != methodNameSet || got.Score != 1 {
		t.Errorf("slab and method = %s %v %s %v", got.Grader, got.Grade, got.Method, got.Score)
	}
}

// One name sits in sets that look alike: the set the title names decides,
// and a title naming none is refused.
func TestMagicTheSetDecidesAmongSameNamePrintings(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("1993 Magic The Gathering MTG Alpha Black Lotus BGS 9 MINT"), Matched, 1042, "Normal", ""},
		{titled("1993 Magic: The Gathering Limited Edition Alpha Black Lotus - BGS NM-MT 8"), Matched, 1042, "Normal", ""},
		{titled("1993 Magic The Gathering MTG Beta Black Lotus BGS 9 MINT"), Matched, 8687, "Normal", ""},
		{titled("1993 Magic The Gathering MTG Unlimited Black Lotus BGS 9 MINT"), Matched, 8989, "Normal", ""},
		{titled("1993 Magic: The Gathering Unlimited Edition Black Lotus - PSA VG 3"), Matched, 8989, "Normal", ""},
		{titled("1993 Magic: The Gathering Collectors' Edition Black Lotus - CGC MINT+ 9.5"), Matched, 97413, "Normal", ""},
		{titled("1993 Magic: The Gathering International Collectors' Edition Black Lotus - CGC MINT+ 9.5"), Matched, 97111, "Normal", ""},
		{titled("1993 Magic: The Gathering Intl. Collectors' Edition Black Lotus - CGC MINT+ 9.5"), Matched, 97111, "Normal", ""},
		{titled("2022 Magic The Gathering 30th Anniversary #228 Black Lotus - BGS MINT 9"), Matched, 449115, "Normal", ""},
		{titled("1993 Magic The Gathering MTG Black Lotus BGS 9 MINT"), Rejected, 0, "", ReasonNoSetOverlap},
		// Revised holds no Black Lotus; the title is not filed as another set's.
		{titled("1994 Magic The Gathering MTG Revised Black Lotus BGS 9 MINT"), Rejected, 0, "", ReasonNoSetOverlap},
		// Alternate Fourth Edition, which TCGplayer does not sell, does not
		// fall to Fourth Edition.
		{titled("1995 Magic The Gathering MTG Alternate Fourth Edition Lightning Bolt BGS 9 MINT"), Unmatched, 0, "", ReasonNoCard},
		{titled("1995 Magic The Gathering MTG Fourth Edition Lightning Bolt BGS 9 MINT"), Matched, 1825, "Normal", ""},
	})
}

// The title's year must be near the set's, which tells Strixhaven's two
// Mystical Archives apart.
func TestMagicTheYearTellsSetsOfOneNameApart(t *testing.T) {
	m := magic(t)
	checkMagic(t, m, []magicCase{
		{titled("2026 Magic The Gathering MTG Japanese Strixhaven Mystical Archive Living End #95 CGC 9 MINT"), Matched, 688877, "Normal", ""},
		{titled("2021 Magic The Gathering MTG Japanese Strixhaven Mystical Archive Living End #95 CGC 9 MINT"), Ambiguous, 0, "", ReasonYear},
		{titled("2023 Magic The Gathering MTG Alpha Black Lotus BGS 9 MINT"), Ambiguous, 0, "", ReasonYear},
		{Row{Title: "1993 Magic The Gathering MTG Alpha Black Lotus BGS 9 MINT", Year: 2023}, Ambiguous, 0, "", ReasonYear},
	})
}

// A treatment the title names must be the product's; a treatment the
// product carries must be named, unless every product of the set that
// carries what the title names carries it too.
func TestMagicReadsTreatments(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		// Named and the product's.
		{titled("2023 MTG Commander Masters Foil Borderless Arcane Signet #0653 CGC 10"), Matched, 503407, "Foil", ""},
		// The textured Jeweled Lotus is borderless too: "Borderless" names neither.
		{titled("2023 MTG Commander Masters Foil Borderless Jeweled Lotus CGC 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2023 MTG Commander Masters Textured Foil Borderless Jeweled Lotus CGC 10"), Matched, 496067, "Foil", ""},
		// Named and not the product's.
		{titled("2023 MTG Commander Masters Foil Showcase Arcane Signet #0653 CGC 10"), Ambiguous, 0, "", ReasonVariant},
		{titled("2023 MTG Commander Masters Foil Borderless Bribery #0077 CGC 10"), Ambiguous, 0, "", ReasonVariant},
		// The product's and not named: a title with no number names no printing
		// beside another, and a number that names the product with its name
		// excuses it.
		{titled("2023 MTG Commander Masters Foil Arcane Signet CGC 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2023 MTG Commander Masters Foil Arcane Signet #0653 CGC 10"), Matched, 503407, "Foil", ""},
		{titled("2021 Magic The Gathering MTG Modern Horizons 2 Foil Cabal Coffers PSA 9 MINT"), Ambiguous, 0, "", ReasonSeveralCards},
		{Row{Title: "2021 Magic The Gathering MTG Modern Horizons 2 Foil Cabal Coffers PSA 9 MINT", Number: "325"}, Matched, 239397, "Foil", ""},
		{titled("2022 Magic The Gathering 30th Anniversary Black Lotus - BGS MINT 9"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2022 Magic The Gathering 30th Anniversary #525 Black Lotus - BGS MINT 9"), Matched, 449429, "Normal", ""},
		{titled("2022 Magic The Gathering 30th Anniversary Retro Frame #525 Black Lotus - BGS MINT 9"), Matched, 449429, "Normal", ""},
		// A surge foil of Final Fantasy is not always borderless, and a borderless
		// foil may be the surge foil: only the words one printing carries name it.
		{titled("2025 Magic The Gathering MTG Final Fantasy Surge Foil Aerith Gainsborough CGC 10"), Matched, 630867, "Foil", ""},
		{titled("2025 Magic The Gathering MTG Final Fantasy Surge Foil Aerith Gainsborough #0519 CGC 10"), Matched, 630867, "Foil", ""},
		{titled("2025 Magic The Gathering MTG Final Fantasy Surge Foil Borderless Aerith Gainsborough #0519 CGC 10"), Matched, 630867, "Foil", ""},
		{titled("2025 Magic The Gathering MTG Final Fantasy Foil Borderless Aerith Gainsborough CGC 10"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("2025 Magic The Gathering MTG Final Fantasy Foil Borderless Aerith Gainsborough #0374 CGC 10"), Matched, 630866, "Foil", ""},
		// Every English card of the 2026 Mystical Archive is a borderless
		// showcase: the set's own look.
		{titled("2026 Magic The Gathering MTG Strixhaven Mystical Archive Foil Deduce #0016 CGC 10"), Matched, 686635, "Foil", ""},
		// The houses' own words for a tag ("Bundle") name it.
		{titled("2025 Magic The Gathering MTG Marvel's Spider-Man Bundle Radioactive Spider #0285 PSA 9 MINT"), Matched, 651862, "Foil", ""},
		{titled("2025 Magic The Gathering MTG Marvel's Spider-Man Radioactive Spider PSA 9 MINT"), Ambiguous, 0, "", ReasonSeveralCards},
	})
}

// Etched foils and alternative foils are products of their own whose
// printing is Foil, resolved to that product's card.
func TestMagicFilesEtchedAndSurgeFoilsUnderTheirOwnProducts(t *testing.T) {
	m := magic(t)
	checkMagic(t, m, []magicCase{
		{titled("2021 MTG Modern Horizons 2 Foil-Etched Retro Yavimaya Cradle Of Growth #441 CGC 10"), Matched, 240232, "Foil", ""},
		{titled("2021 MTG Modern Horizons 2 Retro Foil Yavimaya Cradle Of Growth #441 CGC 10"), Matched, 240231, "Foil", ""},
		{titled("2025 Magic The Gathering MTG Commander Final Fantasy Surge Foil Cloud's Limit Break CGC 9 MINT"), Matched, 636798, "Foil", ""},
		// "Foil" alone may be the surge foil, sold foil under a product of its own.
		{titled("2025 Magic The Gathering MTG Commander Final Fantasy Foil Cloud's Limit Break CGC 9 MINT"), Ambiguous, 0, "", ReasonSeveralCards},
	})
	etched := m.Match(titled("2021 MTG Modern Horizons 2 Foil-Etched Retro Yavimaya Cradle Of Growth #441 CGC 10"))
	if !strings.HasSuffix(etched.CardID, "_e") {
		t.Errorf("etched CardID = %q, want the etched printing", etched.CardID)
	}
}

// Foil is a printing of the product. A title without "Foil" does not say
// nonfoil: the houses leave the word out of some foils' titles.
func TestMagicReadsTheFoilWord(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2023 Magic The Gathering MTG Commander Masters Bribery #0077 CGC 10 GEM MINT"), Ambiguous, 0, "", ReasonPrinting},
		{titled("2023 Magic The Gathering MTG Commander Masters Foil Bribery #0077 CGC 10 GEM MINT"), Matched, 504562, "Foil", ""},
		{titled("2023 Magic The Gathering MTG Commander Masters Non-Foil Bribery #0077 CGC 10 GEM MINT"), Matched, 504562, "Normal", ""},
		{titled("1993 Magic The Gathering MTG Alpha Foil Black Lotus BGS 9 MINT"), Ambiguous, 0, "", ReasonPrinting},
		// A product sold only foil is foil whatever the title says.
		{titled("2023 Magic The Gathering Japanese Promo 30Th Anniversary Celebration Tokyo #0002 Shivan Dragon - PSA NM 7"), Matched, 515925, "Foil", ""},
		// A Secret Lair foil sold apart from its nonfoil is found by the word.
		{titled("2025 Magic The Gathering MTG Secret Lair Foil Borderless Damnation #2000 PSA 9 MINT"), Matched, 653169, "Foil", ""},
		{titled("2025 Magic The Gathering MTG Secret Lair Borderless Damnation #2000 PSA 9 MINT"), Ambiguous, 0, "", ReasonSeveralCards},
	})
}

// A title naming another language is refused, unless the catalog sells that
// very printing in that language as a product of its own; such a product is
// named only by a title naming its language.
func TestMagicReadsTheLanguage(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2026 MTG Japanese Strixhaven Mystical Archive Prismatic Ending #72 CGC 10 GEM MINT"), Matched, 688911, "Normal", ""},
		{titled("2026 MTG Japanese Strixhaven Mystical Archive Silver Scroll Foil Crackle With Power CGC 10"), Matched, 688879, "Foil", ""},
		{titled("2026 MTG Strixhaven Mystical Archive Prismatic Ending #72 CGC 10 GEM MINT"), Ambiguous, 0, "", ReasonVariant},
		{titled("2019 Magic The Gathering War of the Spark Japanese Alternate Art Foil #97 Liliana, Dreadhorde General - PSA MINT 9"), Matched, 189007, "Foil", ""},
		{titled("2019 Magic The Gathering War of the Spark Alternate Art Foil #97 Liliana, Dreadhorde General - PSA MINT 9"), Ambiguous, 0, "", ReasonVariant},
		// "Japanese" alone does not name the Japanese planeswalker, nor "97" its
		// "97★"; the catalog sells the card in Japanese, so the reason stays.
		{titled("2019 Magic The Gathering War of the Spark Japanese Foil #97 Liliana, Dreadhorde General - PSA MINT 9"), Ambiguous, 0, "", ReasonVariant},
		{titled("2019 Magic The Gathering War of the Spark Japanese Foil Liliana, Dreadhorde General - PSA MINT 9"), Ambiguous, 0, "", ReasonVariant},
		{titled("2025 Magic The Gathering MTG Japanese Final Fantasy Surge Foil Tifa Lockhart #0536 CGC 10"), Rejected, 0, "", ReasonLanguage},
		{titled("1995 Magic The Gathering MTG French Fourth Edition Disintegrate CGC 9"), Rejected, 0, "", ReasonLanguage},
		{titled("1994 Magic The Gathering MTG Italian Legends Mana Drain CGC 9"), Rejected, 0, "", ReasonLanguage},
		// The Italian Legends copy is sold under the English product: it is no
		// product of its own in Italian.
		{titled("1994 Magic The Gathering MTG Legends Italian Mana Drain CGC 9"), Rejected, 0, "", ReasonLanguage},
		{titled("1994 Magic The Gathering MTG Foreign Black Border Lightning Bolt CGC 9"), Rejected, 0, "", ReasonLanguage},
		{titled("1994 Magic The Gathering MTG FBB Lightning Bolt CGC 9"), Rejected, 0, "", ReasonLanguage},
		{titled("1994 Magic The Gathering MTG Revised Lightning Bolt CGC 9 German"), Rejected, 0, "", ReasonLanguage},
		{titled("1994 Magic The Gathering MTG Revised Lightning Bolt CGC 9"), Matched, 1479, "Normal", ""},
	})
}

// A number, the title's or the house's, must be the product's.
func TestMagicReadsTheNumber(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		// 232 is Alpha's Black Lotus, 999 no Black Lotus's.
		{titled("1993 Magic The Gathering MTG Unlimited Black Lotus #232 BGS 9 MINT"), Rejected, 0, "", ReasonNoSetOverlap},
		// A house's number for a set that prints none is not compared.
		{Row{Title: "1993 Magic The Gathering MTG Unlimited Black Lotus BGS 9 MINT", Number: "232"}, Matched, 8989, "Normal", ""},
		{titled("1993 Magic The Gathering MTG Unlimited Black Lotus #999 BGS 9 MINT"), Unmatched, 0, "", ReasonNoCard},
		{Row{Title: "1993 Magic The Gathering MTG Unlimited Black Lotus BGS 9 MINT", Number: "233"}, Matched, 8989, "Normal", ""},
		{Row{Title: "2023 MTG Commander Masters Foil Bribery #0077 CGC 10", Number: "0078"}, Ambiguous, 0, "", ReasonNumberMismatch},
		// A number written without a "#" is the card's where it fits, and a
		// word like any other where it does not.
		{titled("2019 Magic The Gathering Modern Horizons Foil 26 Serra The Benevolent - PSA NM-MT 8"), Matched, 185803, "Foil", ""},
		{titled("2019 Magic The Gathering Modern Horizons Foil 27 Serra The Benevolent - PSA NM-MT 8"), Ambiguous, 0, "", ReasonUnexplained},
		// After the grade a number is no card's.
		{titled("2019 Magic The Gathering Modern Horizons Foil Serra The Benevolent - PSA NM-MT 8 26"), Ambiguous, 0, "", ReasonUnexplained},
	})
}

// A basic land with several arts in the set is refused unless the number
// settles it; the grader's art description is excused only on a basic land.
func TestMagicRefusesABasicLandOfSeveralArts(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("1993 Magic The Gathering MTG Alpha Blue Sky Island CGC 7.5 NRMT+"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("1993 Magic The Gathering MTG Alpha Island CGC 7.5 NRMT+"), Ambiguous, 0, "", ReasonSeveralCards},
		{titled("1993 Magic The Gathering MTG Alpha Island #288 CGC 7.5 NRMT+"), Matched, 91381, "Normal", ""},
		{titled("1993 Magic The Gathering MTG Alpha Trees Shivan Dragon CGC 7.5 NRMT+"), Ambiguous, 0, "", ReasonUnexplained},
	})
}

// The words a label prints beside an old card's name are its rarity's and
// colour's letters, read against the card; rarity words are read so too.
func TestMagicReadsTheLabelsLetters(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("1993 Magic The Gathering MTG Unlimited Frozen Shade C K PSA 10 GEM MINT"), Matched, 9067, "Normal", ""},
		{titled("1993 Magic The Gathering MTG Unlimited Frozen Shade C W PSA 10 GEM MINT"), Ambiguous, 0, "", ReasonUnexplained},
		{titled("1993 Magic The Gathering MTG Unlimited Frozen Shade R K PSA 10 GEM MINT"), Ambiguous, 0, "", ReasonUnexplained},
		{titled("1993 Magic The Gathering MTG Collector's Edition Mox Pearl R A BGS 9.5 GEM MINT"), Matched, 97560, "Normal", ""},
		{titled("1993 Magic The Gathering Alpha Rare Mox Sapphire - BGS NEAR MINT+ 7.5"), Matched, 1200, "Normal", ""},
		{titled("1993 Magic The Gathering Alpha Common Mox Sapphire - BGS NEAR MINT+ 7.5"), Ambiguous, 0, "", ReasonUnexplained},
		{titled("1993 Magic The Gathering MTG Alpha Dual Land Tundra BGS 8.5 NM-MT+"), Matched, 91380, "Normal", ""},
		{titled("1993 Magic The Gathering MTG Alpha Dual Land Mox Sapphire BGS 8.5 NM-MT+"), Ambiguous, 0, "", ReasonUnexplained},
		{titled("1993 Magic The Gathering MTG Alpha Promo Mox Sapphire BGS 8.5 NM-MT+"), Ambiguous, 0, "", ReasonUnexplained},
	})
}

// Serial-numbered copies, signed, altered and proof copies, slabs with no
// numeric grade, sealed product, lots and paintings are refused; a
// serial-numbered product the catalog holds is matched only when the title
// says it is one.
func TestMagicRefusesWhatIsNotThePlainCard(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2024 Magic The Gathering Ravnica Remastered Retro Frame-Foil-Serialized #319 Spark Double (#122/500) - PSA MINT 9"), Matched, 531360, "Foil", ""},
		{titled("2024 Magic The Gathering Ravnica Remastered Retro Frame Foil #319 Spark Double (#122/500) - PSA MINT 9"), Matched, 531360, "Foil", ""},
		{titled("2024 Magic The Gathering Ravnica Remastered Retro Frame Foil #319 Spark Double - PSA MINT 9"), Matched, 530869, "Foil", ""},
		// Retro Artifacts holds the Charbelcher, The Brothers' War does not.
		{titled("2022 Magic The Gathering MTG BRO Retro Double Rainbow Goblin Charbelcher /500 #81 CGC 9"), Rejected, 0, "", ReasonNoSetOverlap},
		{titled("1993 Magic: The Gathering Unlimited Black Lotus Signed by Christopher Rush - PSA VG 3"), Rejected, 0, "", ReasonVariant},
		{titled("1993 Magic The Gathering MTG Alpha Keldon Warlord AUTO BGS 8"), Rejected, 0, "", ReasonVariant},
		{titled("1993 Magic: The Gathering Limited Edition Beta Artist Proof Rare Black Lotus - CGC NM-MINT + 8.5"), Rejected, 0, "", ReasonVariant},
		{titled("1993 Magic The Gathering MTG Beta Black Lotus BGS 9 Altered"), Rejected, 0, "", ReasonVariant},
		{titled("2022 Magic The Gathering MTG BRO Retro Goblin Charbelcher #81 CGC AUTH"), Rejected, 0, "", ReasonNoGrade},
		{titled("1993 Magic The Gathering MTG Beta Black Lotus"), Rejected, 0, "", ReasonNotGraded},
		{titled("1994 Magic The Gathering Revised Edition Factory-Sealed Booster Box (36 Packs)"), Rejected, 0, "", ReasonNonSetProduct},
		{titled("1994 Magic The Gathering Collection (11) - Featuring Plains, Ice Storm, Kird Ape"), Rejected, 0, "", ReasonNonSetProduct},
		{titled("Magic: The Gathering Odyssey Ghastly Demise Original Gary Ruddell Framed 16 x 18 Oil Painting"), Rejected, 0, "", ReasonNonSetProduct},
		{titled("1993 Magic The Gathering MTG Beta #233 Black Lotus #8 Mox Pearl BGS 9"), Rejected, 0, "", ReasonNonSetProduct},
	})
}

// A double-faced card is one product, named by either face or both.
func TestMagicNamesADoubleFacedCardByEitherFace(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("2025 Magic The Gathering MTG Final Fantasy Foil Terra Magical Adept #0245 CGC 10"), Matched, 631013, "Foil", ""},
		{titled("2025 Magic The Gathering MTG Final Fantasy Foil Esper Terra #0245 CGC 10"), Matched, 631013, "Foil", ""},
		{titled("2025 Magic The Gathering MTG Final Fantasy Foil Terra Magical Adept Esper Terra #0245 CGC 10"), Matched, 631013, "Foil", ""},
	})
}

// The site's own resolution decides: a printing it resolves to another
// card than the one meant is not stored.
func TestMagicStoresOnlyWhatTheSiteResolves(t *testing.T) {
	m := magic(t)
	var lotus *magicProduct
	for _, unit := range m.byName["black lotus"] {
		if unit.product == 8687 {
			lotus = unit
		}
	}
	if lotus == nil {
		t.Fatal("no Beta Black Lotus in the index")
	}
	if got := m.printed(Verdict{}, lotus, "Normal"); got.Status != Matched {
		t.Fatalf("printed = %s %s, want matched", got.Status, got.Reason)
	}
	doctored := *lotus
	doctored.finishUUIDs = []map[string]string{maps.Clone(lotus.finishUUIDs[0])}
	doctored.finishUUIDs[0][matcher.FinishNonfoil] = "not-the-card"
	if got := m.printed(Verdict{}, &doctored, "Normal"); got.Status != Ambiguous || got.Reason != ReasonPrinting {
		t.Errorf("doctored printing: got %s %s, want ambiguous printing", got.Status, got.Reason)
	}
}

// A product TCGplayer does not sell is named and never matched, and does
// not fall to a sibling.
func TestMagicDoesNotFileAPrintingTCGplayerDoesNotSell(t *testing.T) {
	m := magic(t)
	for _, unit := range m.byName["the one ring"] {
		if unit.set == "LTR" && unit.product == 0 && slices.Contains(unit.tags, "serialized") {
			return
		}
	}
	t.Error("LTR's serialized One Ring, which TCGplayer does not sell, is not indexed as a product of none")
}

func TestMagicGolden(t *testing.T) {
	m := magic(t)
	file, err := os.Open("testdata/magic_golden.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	rows := 0
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 9 {
			t.Fatalf("golden row has %d fields, want 9: %q", len(fields), line)
		}
		rows++
		title, status, printing, reason := fields[0], Status(fields[1]), fields[3], fields[4]
		product, _ := strconv.ParseInt(fields[2], 10, 64)
		golden := titled(title)
		golden.Grader, golden.Number = fields[5], fields[7]
		golden.Grade, _ = strconv.ParseFloat(fields[6], 64)
		golden.Year, _ = strconv.Atoi(fields[8])
		t.Run(title, func(t *testing.T) {
			got := m.Match(golden)
			if got.Status != status || got.ProductID != product || got.Printing != printing || got.Reason != reason {
				t.Errorf("got %s %d %q %q, want %s %d %q %q",
					got.Status, got.ProductID, got.Printing, got.Reason, status, product, printing, reason)
			}
		})
	}
	if rows == 0 {
		t.Fatal("the golden table is empty")
	}
}

// A card name that holds a grader's ("Fencing Ace") is no grader: the
// house's grader is the slab's.
func TestMagicReadsNoGraderOutOfACardName(t *testing.T) {
	got := magic(t).Match(Row{Kind: "sale", Source: "fanatics", ID: "x", Grader: "PSA", Grade: 10,
		Title: "2012 Magic The Gathering Return to Ravnica Foil Fencing Ace"})
	if got.Status != Matched || got.ProductID != 66381 || got.Printing != "Foil" || got.Grader != "PSA" {
		t.Errorf("got %s %d %q graded %s (%s), want matched 66381 Foil graded PSA", got.Status, got.ProductID, got.Printing, got.Grader, got.Reason)
	}
}

// A product in another language than English is one of its own only where
// no entry in another language is sold under it: the Japanese Mystical
// Archive is, the Italian Legends copy (sold under the English product) is
// not.
func TestMagicKnowsAProductOfItsOwnLanguage(t *testing.T) {
	m := magic(t)
	own := map[string]bool{}
	for _, name := range []string{"mana drain", "living end"} {
		for _, unit := range m.byName[name] {
			own[unit.set+" "+unit.language] = unit.ownLanguage
		}
	}
	if own["LEGITA Italian"] || !own["SOA Japanese"] {
		t.Errorf("own language: Italian Legends %v (want false), Japanese Mystical Archive %v (want true)",
			own["LEGITA Italian"], own["SOA Japanese"])
	}
}

// A name inside a longer one the title spells is not the card ("Island" of
// "Volcanic Island"); the grade words CGC writes ("EX/NM") and Goldin's "MT"
// are read as grade words.
func TestMagicReadsTheLongerNameAndTheHousesGradeWords(t *testing.T) {
	checkMagic(t, magic(t), []magicCase{
		{titled("1994 Magic: The Gathering Revised Volcanic Island - PSA MINT 9"), Matched, 1608, "Normal", ""},
		{titled("1993 Magic: The Gathering Limited Edition Beta Rare Underground Sea - CGC EX-NM+ 6.5"), Matched, 8938, "Normal", ""},
		{titled("1998 Magic The Gathering Unglued #70 Blacker Lotus - PSA MT 9"), Matched, 830, "Normal", ""},
		{titled("1998 Magic The Gathering Unglued #70 Blacker Lotus - PSA MT 10"), Ambiguous, 0, "", ReasonUnexplained},
	})
}
