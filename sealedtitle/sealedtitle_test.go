package sealedtitle

import (
	"bufio"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// testProduct is one sealed product of a test catalogue.
type testProduct struct {
	uuid, name, set string
	// packs is the count of packs the catalogue says the product holds, as
	// Magic's does; 0 when it says none.
	packs int
}

// testCatalogues are small catalogues of invented products, one per game,
// each shaped to put a rule of the package to the test.
var testCatalogues = map[matcher.Game]struct {
	sets     map[string]string
	products []testProduct
}{
	matcher.GamePokemon: {
		sets: map[string]string{
			"SO": "Scarlet & Violet: Set One",
			// Two sets with a product called nothing but Booster Box: a
			// title saying no set reaches both.
			"KH":  "Kodai no Hikari",
			"MK":  "Mirai no Kagayaki",
			"DET": "Sleuth Squad",
			"PIN": "Collector Pins",
			// An era's first set is named after the era, which sellers put
			// before a later set's name.
			"SV1": "Scarlet & Violet",
			"TG":  "Scarlet & Violet: Twilight Grove",
			"CEL": "30th Celebration",
			// The earlier anniversary's set, named with the plural sellers
			// give the later one.
			"C25": "Celebrations",
			// A set named with "Booster": the resolver forgives the word in
			// any title, as it does in the real catalogue.
			"BPR": "Booster Promos",
			// A set of promo cards: its words are forgiven too, as "promo"
			// and "cards" are in the real catalogue.
			"LPC": "League Promo Cards",
			// Sets named with a number: a count of three digits, and a
			// small one a title must not read as units.
			"N251": "Scarlet & Violet: 251",
			"BS2":  "Base Set 2",
			// Pokemon's twin sets, sold together on one collection.
			"TB": "Scarlet & Violet: Black Bolt",
			"TW": "Scarlet & Violet: White Flare",
			// A set named with a series number.
			"CS5": "Club Series 5",
			// A set named for its bundle, whose name counts its packs.
			"HB": "Haunted Booster Bundle 2031",
		},
		products: []testProduct{
			{"so-box", "Set One - Booster Box", "SO", 0},
			{"so-pack", "Set One - Booster Pack", "SO", 0},
			{"so-sleeved", "Set One Sleeved Booster Pack", "SO", 0},
			{"so-etb", "Set One Elite Trainer Box", "SO", 0},
			{"so-half", "Set One Half Booster Box", "SO", 0},
			{"so-bundle-display", "Set One Booster Bundle Display", "SO", 0},
			{"so-pc-etb", "Set One Pokemon Center Elite Trainer Box (Exclusive)", "SO", 0},
			{"so-bundle", "Set One Booster Bundle", "SO", 0},
			{"hb-bundle", "Haunted Booster Bundle 2031 (35 mini packs)", "HB", 0},
			// Packs sold together for their art, named with "Art".
			{"so-art-bundle", "Set One Booster Pack Art Bundle [Set of 3]", "SO", 0},
			{"so-blister", "Set One 3 Pack Blister", "SO", 0},
			{"so-tins", "Set One Mini Tins [Set of 3]", "SO", 0},
			{"so-club", "Set One Elite Trainer Box & 4 Bonus Cards (Warehouse Club)", "SO", 0},
			{"so-case", "Set One Booster Box Case", "SO", 0},
			{"kh-box", "Booster Box", "KH", 0},
			{"mk-box", "Booster Box", "MK", 0},
			{"det-case", "Sleuth Squad Crack the Case Poster Collection", "DET", 0},
			{"pin-starmie", "2 Booster Packs & Starmie Collector's Pin", "PIN", 0},
			{"so-bnb", "Set One Build & Battle Box", "SO", 0},
			{"so-lapras", "Lapras ex Special Collection", "SO", 0},
			{"so-starmie-box", "Starmie ex Box", "SO", 0},
			{"tb-unova", "Unova Poster Collection", "TB", 0},
			{"tb-bundle", "Black Bolt Booster Bundle", "TB", 0},
			{"cel-day", "30th Celebration Ultra-Premium Collection [Day]", "CEL", 0},
			{"cel-night", "30th Celebration Ultra-Premium Collection [Night]", "CEL", 0},
			{"tg-tin", "Twilight Grove Tin [Psyduck]", "TG", 0},
			// A product whose name says nothing of its set.
			{"so-trove", "Collector Trove", "SO", 0},
			// Collections told apart by a series number.
			{"so-series-1", "Set One Illustration Collection (Series 1)", "SO", 0},
			{"so-series-2", "Set One Illustration Collection (Series 2)", "SO", 0},
			{"sv1-box", "Scarlet & Violet Booster Box", "SV1", 0},
			{"tg-box", "Twilight Grove Booster Box", "TG", 0},
			{"cel-bundle", "30th Celebration Booster Bundle", "CEL", 0},
			{"c25-bundle", "Celebrations Booster Bundle", "C25", 0},
			// A product whose own name joins a second with "with".
			{"so-chest", "Set One Treasure Chest with Two Mini Tins", "SO", 0},
			// A pencil case packed with a product: no case of products.
			{"so-pencil", "Set One Explorer Chest Plus Pencil Case", "SO", 0},
			// A small holder, and a blister sold in a set of its own.
			{"so-tin", "Set One Mini Tin [Starmie]", "SO", 0},
			{"tg-blisters", "Twilight Grove 3 Pack Blister [Set of 2]", "TG", 0},
			// A name holding two kinds of product.
			{"tg-pair", "Twilight Grove Elite Trainer Box and Tin (Warehouse Club)", "TG", 0},
			{"n251-bundle", "251 Booster Bundle", "N251", 0},
			{"bs2-pack", "Base Set 2 Booster Pack", "BS2", 0},
			{"bs2-box", "Base Set 2 Booster Box", "BS2", 0},
			{"bs2-etb", "Base Set 2 Elite Trainer Box", "BS2", 0},
			// A name saying a word sellers use for a weighed pack.
			{"cs5-pack", "Club Series 5 Booster Pack", "CS5", 0},
			{"so-heavy", "Set One Heavy Hitters Premium Collection", "SO", 0},
		},
	},
	matcher.GameMagic: {
		sets: map[string]string{
			"AEV": "Aetherveil",
			"LTM": "Lantern Masters",
			"MB9": "Mystery Booster",
			"SLX": "Secret Lair Drop Series",
			"STL": "Starlit Commander",
			"ANA": "Ancient Archive",
			// A set named in full inside another's title, and two sets one
			// of which carries the other's name and more.
			"CLU": "Harbor: Clue Edition",
			"CR":  "Commander Realms",
			"CRG": "Commander Realms: Siege of Ashen Gate",
			"RNG": "Ranger's Road",
			"TMT": "Teenage Mutant Ninja Turtles",
		},
		products: []testProduct{
			{"aev-play-box", "Aetherveil Play Booster Box", "AEV", 0},
			{"aev-play-pack", "Aetherveil Play Booster Pack", "AEV", 0},
			{"aev-play-case", "Aetherveil Play Booster Box Case", "AEV", 0},
			{"aev-collector-box", "Aetherveil Collector Booster Box", "AEV", 12},
			// A collector box the catalogue says holds four packs.
			{"ltm-collector-box", "Lantern Masters Collector Booster Box", "LTM", 4},
			{"aev-topper", "Aetherveil Box Topper Pack", "AEV", 0},
			{"aev-bundle", "Aetherveil Bundle", "AEV", 0},
			{"aev-decks", "Aetherveil Commander Decks Set of 2", "AEV", 0},
			{"mb-box", "Mystery Booster Booster Box", "MB9", 0},
			{"sl-lot", "Secret Lair Drop A Lot to Learn", "SLX", 0},
			{"stl-deck", "Starlit Commander Deck Limit Break", "STL", 0},
			{"ana-box", "Ancient Archive Booster Box", "ANA", 0},
			{"ana-jp-box", "Ancient Archive Japanese Booster Box", "ANA", 0},
			{"clu-box", "Harbor: Clue Edition Booster Box", "CLU", 0},
			{"cr-collector", "Commander Realms Collector Booster Box", "CR", 0},
			{"crg-collector", "Commander Realms: Siege of Ashen Gate Collector Booster Box", "CRG", 0},
			{"rng-play-box", "Ranger's Road Play Booster Box", "RNG", 0},
			{"tmt-bundle", "Teenage Mutant Ninja Turtles Bundle", "TMT", 0},
			// A language word inside a product's own name.
			{"aev-kor", "Aetherveil Intro Pack Kor Outriders", "AEV", 0},
			// A pack of promos: its own name says the word.
			{"aev-promo", "Aetherveil Promo Pack", "AEV", 0},
		},
	},
	matcher.GameOnePiece: {
		sets: map[string]string{
			"OP20":  "Tides of Fate",
			"OP21":  "Two Captains",
			"TS-04": "Harbor Tins",
			"OP-AN": "Anniversary Sets",
			"GC":    "Treasure Promotions",
			"OP19":  "Morning Tide",
		},
		products: []testProduct{
			{"op20-box", "Tides of Fate Booster Box", "OP20", 0},
			{"op20-pack", "Tides of Fate Booster Pack", "OP20", 0},
			{"op21-box", "Two Captains Booster Box", "OP21", 0},
			{"ts04-set", "Harbor Mini Case Set Vol. 4", "TS-04", 0},
			{"an-jp", "One Piece Japanese Version 9th Anniversary Set", "OP-AN", 0},
			// Only the display of a gift collection is catalogued.
			{"gc-display", "Treasure Gift Collection 2031 Display", "GC", 0},
			// Boxes told apart by their wave alone.
			{"op19-blue", "Morning Tide - Booster Box (Wave 1 - Blue)", "OP19", 0},
			{"op19-white", "Morning Tide - Booster Box (Wave 2 - White)", "OP19", 0},
			{"op19-blue-case", "Morning Tide - Booster Box Case (Wave 1 - Blue)", "OP19", 0},
		},
	},
	matcher.GameYuGiOh: {
		sets: map[string]string{
			"SHVA": "Shadow Vault",
			"OLCR": "Old Crypt",
			"COMI": "Code of the Mirror",
			"LOHA": "Lost Harbor",
			"DPLA": "Duelist Pack: Lantern",
			"GRGA": "Grave Gate",
			"MYVA": "Mystery Vault",
			"ECPA": "Echoes From the Past",
			"LAC2": "Lantern Collection II",
			"DRLE": "Dragon Legacy",
		},
		products: []testProduct{
			{"shva-box-1e", "Shadow Vault - Booster Box [1st Edition]", "SHVA", 0},
			{"shva-box-unl", "Shadow Vault - Booster Box [Unlimited Edition]", "SHVA", 0},
			{"shva-pack-1e", "Shadow Vault - Booster Pack [1st Edition]", "SHVA", 0},
			{"olcr-box-24", "Old Crypt - Booster Box (24 packs)", "OLCR", 0},
			{"olcr-box-36", "Old Crypt - Booster Box (36 packs)", "OLCR", 0},
			{"comi-box", "Code of the Mirror Booster Box", "COMI", 0},
			// A set whose packs alone are catalogued.
			{"loha-pack", "Lost Harbor Booster Pack [1st Edition]", "LOHA", 0},
			// A box whose name says pack before it.
			{"dpla-box", "Duelist Pack: Lantern Booster Box [1st Edition]", "DPLA", 0},
			// Two boxes of one set told apart by a bracket, one of them
			// saying a gate's word: a title tying the two is refused unless
			// both say it. "Mystery Vault" is a set, so its words are
			// forgiven in any title.
			{"grga-box-myst", "Grave Gate Booster Box [Mystery]", "GRGA", 0},
			{"grga-box-unl", "Grave Gate Booster Box [Vault]", "GRGA", 0},
			// A small box, which holds a few packs.
			{"comi-se", "Code of the Mirror: Special Edition Box", "COMI", 0},
			// A set named with a word that elsewhere says packs were
			// taken out of a product.
			{"ecpa-box", "Echoes From the Past Booster Box [1st Edition]", "ECPA", 0},
			// A set numbered with a roman numeral, which sellers say again
			// in digits.
			{"lac2-box", "Lantern Collection II Booster Box", "LAC2", 0},
			// The same box in a named run and with none named, told apart
			// by its count of packs.
			{"drle-box-24", "Dragon Legacy Booster Box (24 count)", "DRLE", 0},
			{"drle-box-unl", "Dragon Legacy Booster Box [Unlimited Edition]", "DRLE", 0},
		},
	},
}

// testBackend builds a game's test catalogue the way a loader files sealed
// products, each with a TCGplayer id of its own.
func testBackend(t *testing.T, game matcher.Game) (*matcher.Backend, map[string]string) {
	t.Helper()
	catalogue, found := testCatalogues[game]
	if !found {
		t.Fatalf("no test catalogue for %s", game)
	}
	b := matcher.NewBackend()
	b.Game = game
	for code, name := range catalogue.sets {
		b.Sets[code] = &matcher.Set{Name: name, Code: code}
	}
	byName := map[string]string{}
	for i, product := range catalogue.products {
		ids := map[string]string{"tcgplayerProductId": strconv.Itoa(1000 + i)}
		b.AddSealed(product.uuid, product.name, product.set, "", ids)
		byName[product.name] = product.uuid
		if product.packs > 0 {
			set := b.Sets[product.set]
			last := &set.SealedProduct[len(set.SealedProduct)-1]
			last.Contents = map[string][]matcher.SealedContent{"pack": {{Count: product.packs}}}
		}
	}
	// The Pokemon a title may name a product's art by.
	if game == matcher.GamePokemon {
		for _, name := range []string{"Pikachu", "Psyduck", "Starmie", "Umbreon"} {
			b.UUIDs[name] = &matcher.CardObject{Card: matcher.Card{Name: name, SetCode: "SO", Colors: []string{"water"}}}
			b.AllUUIDs = append(b.AllUUIDs, name)
		}
	}
	b.SortSealed()
	return b, byName
}

// segmentGames reads the game part of a segment as the crawl stores it.
var segmentGames = map[string]matcher.Game{
	"Magic":    matcher.GameMagic,
	"Pokemon":  matcher.GamePokemon,
	"OnePiece": matcher.GameOnePiece,
	"YuGiOh":   matcher.GameYuGiOh,
}

// TestCases runs every row of testdata/cases.tsv, and of testdata/counts.tsv
// (the counts and plurals a title says: contents or units), against its
// game's test catalogue.
func TestCases(t *testing.T) {
	for _, name := range []string{"cases.tsv", "counts.tsv"} {
		t.Run(name, func(t *testing.T) { runCases(t, "testdata/"+name) })
	}
}

// builtMatcher is a game's matcher over its test catalogue.
type builtMatcher struct {
	m      *Matcher
	b      *matcher.Backend
	byName map[string]string
}

// runCases runs the rows of one table.
func runCases(t *testing.T, path string) {
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	type built = builtMatcher
	matchers := map[matcher.Game]built{}
	scanner := bufio.NewScanner(file)
	var line int
	for scanner.Scan() {
		line++
		text := scanner.Text()
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		cols := strings.Split(text, "\t")
		if len(cols) < 3 || len(cols) > 5 {
			t.Fatalf("line %d: %d columns, want 3 to 5: %q", line, len(cols), text)
		}
		for len(cols) < 5 {
			cols = append(cols, "")
		}
		segment, title, status, reason, product := cols[0], cols[1], cols[2], cols[3], cols[4]
		gameName, _, _ := strings.Cut(segment, "/")
		game, found := segmentGames[gameName]
		if !found {
			t.Fatalf("line %d: no game for segment %q", line, segment)
		}
		got, found := matchers[game]
		if !found {
			b, byName := testBackend(t, game)
			m, err := New(game, b)
			if err != nil {
				t.Fatal(err)
			}
			got = built{m, b, byName}
			matchers[game] = got
		}
		t.Run(strconv.Itoa(line)+" "+title, func(t *testing.T) {
			v := got.m.Match(Row{ID: strconv.Itoa(line), Title: title, Segment: segment})
			if string(v.Status) != status || v.Reason != reason {
				t.Fatalf("Match(%q, %s) = %s %q (product %q), want %s %q", title, segment, v.Status, v.Reason, v.CardID, status, reason)
			}
			switch v.Status {
			case slabtitle.Matched:
				uuid := got.byName[product]
				if uuid == "" {
					t.Fatalf("line %d names %q, which the test catalogue lacks", line, product)
				}
				if v.CardID != uuid || v.Method != MethodSealedName || v.ProductID == 0 {
					t.Errorf("Match(%q) = %q (id %d, method %q), want %q by %s", title, v.CardID, v.ProductID, v.Method, uuid, MethodSealedName)
				}
				want, _ := strconv.ParseInt(got.b.UUIDs[uuid].Identifiers["tcgplayerProductId"], 10, 64)
				if v.ProductID != want {
					t.Errorf("Match(%q) product id = %d, want %d", title, v.ProductID, want)
				}
			case slabtitle.Ambiguous:
				if len(v.Candidates) < 2 || !slices.IsSorted(v.Candidates) {
					t.Errorf("Match(%q) candidates = %v, want two or more, sorted", title, v.Candidates)
				}
			default:
				if v.CardID != "" || v.ProductID != 0 || len(v.Candidates) > 0 {
					t.Errorf("Match(%q) = %s with product %q (%d) and candidates %v, want none", title, v.Status, v.CardID, v.ProductID, v.Candidates)
				}
			}
		})
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
}

// TestVersion pins each game's version and that a game outside the sealed
// pass has none.
func TestVersion(t *testing.T) {
	for _, tt := range []struct {
		game matcher.Game
		want string
	}{
		{matcher.GameMagic, "ebay-sealed-magic-8"},
		{matcher.GamePokemon, "ebay-sealed-pokemon-8"},
		{matcher.GameOnePiece, "ebay-sealed-onepiece-8"},
		{matcher.GameYuGiOh, "ebay-sealed-yugioh-8"},
		{matcher.GameLorcana, ""},
	} {
		if got := Version(tt.game); got != tt.want {
			t.Errorf("Version(%s) = %q, want %q", tt.game, got, tt.want)
		}
	}
}

// TestGames pins the games of the sealed pass, each with a version.
func TestGames(t *testing.T) {
	want := []matcher.Game{matcher.GameMagic, matcher.GamePokemon, matcher.GameOnePiece, matcher.GameYuGiOh}
	if got := Games(); !slices.Equal(got, want) {
		t.Errorf("Games() = %v, want %v", got, want)
	}
	for _, game := range Games() {
		if Version(game) == "" {
			t.Errorf("Version(%s) is empty", game)
		}
	}
}

// TestNew pins that a matcher is built only for a game of the sealed pass,
// and only from a catalogue.
func TestNew(t *testing.T) {
	b, _ := testBackend(t, matcher.GamePokemon)
	if _, err := New(matcher.GameLorcana, b); err == nil {
		t.Error("New(lorcana) = nil error, want one: Lorcana is no game of the sealed pass")
	}
	if _, err := New(matcher.GamePokemon, nil); err == nil {
		t.Error("New(pokemon, nil) = nil error, want one")
	}
	if _, err := New(matcher.GamePokemon, b); err != nil {
		t.Errorf("New(pokemon) = %v, want nil", err)
	}
}
