package slabtitle

import (
	"bufio"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/riftbound"
)

// riftbound builds the matcher from the Riftbound datastore, skipping the
// test where the run carries none.
func riftbound(t *testing.T) *Riftbound {
	t.Helper()
	r, err := NewRiftbound(gametest.Backend(t, matcher.GameRiftbound))
	if err != nil {
		t.Fatalf("NewRiftbound: %v", err)
	}
	return r
}

// riftboundCase is a row and the verdict it must end with: the product and
// printing when matched, the reason otherwise. number is the house's stated
// number, "" for none.
type riftboundCase struct {
	title, number string
	status        Status
	product       int64
	printing      string
	reason        string
}

// checkRiftbound matches each case's row and fails each whose verdict is
// not the one given.
func checkRiftbound(t *testing.T, r *Riftbound, cases []riftboundCase) {
	t.Helper()
	for _, tt := range cases {
		input := row(tt.title)
		input.Number = tt.number
		got := r.Match(input)
		if got.Status != tt.status || got.ProductID != tt.product || got.Printing != tt.printing || got.Reason != tt.reason {
			t.Errorf("%q (stated %q):\n got %s %d %q %q (candidates %v)\nwant %s %d %q %q", tt.title, tt.number,
				got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.status, tt.product, tt.printing, tt.reason)
		}
	}
}

func TestRiftboundMatchesAProductAndItsPrinting(t *testing.T) {
	r := riftbound(t)
	got := r.Match(row("2025 Riftbound League Of Legends LoL Origins Showcase Teemo #197a CGC 10 PRISTINE"))
	if got.Status != Matched || got.ProductID != 652988 || got.Printing != "Foil" {
		t.Fatalf("got %s %d %q (%s), want matched 652988 Foil", got.Status, got.ProductID, got.Printing, got.Reason)
	}
	card := r.byKey["197a"]
	at := slices.IndexFunc(card, func(c *riftboundCard) bool { return c.product == 652988 })
	if at < 0 || got.CardID != card[at].card.FoilUUIDs[matcher.FinishFoil] {
		t.Errorf("CardID = %q, want the product's foil printing", got.CardID)
	}
	if got.Grader != "CGC" || got.Grade != 10 || got.GradeLabel != LabelPristine || got.Method != methodNumberNameSet || got.Score != 1 {
		t.Errorf("slab and method = %s %v %s %s %v", got.Grader, got.Grade, got.GradeLabel, got.Method, got.Score)
	}
}

// The catalog numbers a card within its set alone, so the set the title
// names completes the number: #197 is Teemo in Origins and Azir's or
// Diana's promos elsewhere.
func TestRiftboundCompletesTheNumberFromTheNamedSet(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2025 Riftbound League Of Legends LoL Origins Teemo #197 CGC 9 MINT", "197", Matched, 652987, "Foil", ""},
		{"2026 Riftbound League Of Legends LoL Unleashed Diana #197 CGC 10 GEM MINT", "197", Matched, 684103, "Foil", ""},
		// No set at all: the number names cards in every set.
		{"2025 Riftbound League of Legends Alternate Art Miss Fortune #162a PSA 10", "162a", Rejected, 0, "", ReasonNoSetOverlap},
		// The set named holds another card under the number.
		{"2026 Riftbound League Of Legends LoL Unleashed Epic Kha'Zix #202 CGC 10 PRISTINE", "202", Unmatched, 0, "", ReasonNoCard},
		// "Origins" inside "Origins Proving Grounds" is that set's name.
		{"2025 Riftbound League Of Legends LoL Origins Proving Grounds Lux #6 CGC 10 GEM MINT", "006", Matched, 653141, "Normal", ""},
	})
}

// A legend is named by its epithet, and the houses name it by its champion,
// which the catalog states as a tag; a champion unit's epithet is the
// gallery's subtitle.
func TestRiftboundReadsChampionsAndEpithets(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2025 Riftbound League Of Legends LoL Origins Ahri #255 CGC 10 GEM MINT", "255", Matched, 653053, "Foil", ""},
		{"2025 Riftbound League Of Legends LoL Origins Ahri Nine-Tailed Fox #255 CGC 9 MINT", "255", Matched, 653053, "Foil", ""},
		{"2026 Riftbound League Of Legends LoL Spiritforged Azir Emperor Of The Sands #197 CGC 10 GEM", "197", Matched, 663440, "Foil", ""},
		// Origins' Jinx #202 is subtitled "Rebel".
		{"2025 Riftbound League of Legends Origins Jinx Rebel #202 PSA 10", "", Matched, 652993, "Foil", ""},
		// An epithet the catalog never gives the card is no word of it.
		{"2025 Riftbound League of Legends Origins Jinx Demolitionist #202 PSA 10", "", Ambiguous, 0, "", ReasonUnexplained},
		// A unit's own epithet is the gallery's subtitle, compared also
		// without its articles; another card's epithet is no word of it.
		{"2025 Riftbound League of Legends Origins Brawler Sett #164 PSA 10", "164", Matched, 652951, "Foil", ""},
		{"2025 Riftbound League Of Legends LoL Origins Kai'sa Daughter Of Void #299 BGS 10 BLACK LABEL", "299", Matched, 653093, "Foil", ""},
		{"2025 Riftbound League of Legends Origins Prodigy Sett #164 PSA 10", "164", Ambiguous, 0, "", ReasonUnexplained},
		// A unit's tags are not names: Tibbers is Annie's, but no Annie.
		{"2025 Riftbound League Of Legends LoL Origins Proving Grounds Annie #18 CGC 10 GEM MINT", "", Unmatched, 0, "", ReasonNoCard},
	})
}

// The star is part of the number: #309 is the overnumbered copy and #309*
// its signed one. A title calling the copy signed names the starred number
// whether or not it writes the star, and a house that states the star the
// title left off agrees with it only then.
func TestRiftboundReadsTheStar(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2025 Riftbound League of Legends Origins Overnumber Miss Fortune #309 PSA 10", "309", Matched, 653113, "Foil", ""},
		{"2025 Riftbound League of Legends Origins Signature Overnumber Miss Fortune #309* PSA 10", "309*", Matched, 653114, "Foil", ""},
		{"2025 Riftbound League Of Legends Origins Lee Sin #304* PSA 10 GEM MINT", "304*", Matched, 653104, "Foil", ""},
		{"2025 Riftbound League of Legends Origins Signature Overnumber Teemo #307 PSA 10", "307", Matched, 653110, "Foil", ""},
		{"2025 Riftbound League Of Legends LoL Origins Signature Overnumber Jinx #301 PSA 10 GEM MINT", "301*", Matched, 653098, "Foil", ""},
		// The overnumbered copy's number is past the set's run: the title need
		// not say so.
		{"2025 Riftbound League Of Legends LoL Origins Kai'Sa #299 CGC 10 PRISTINE", "299", Matched, 653093, "Foil", ""},
		// A star Fanatics states beside a title that does not call the copy
		// signed: its stated number is its own, so the star is evidence.
		{"2025 Riftbound League Of Legends LoL Origins Overnumbered Jinx #301 CGC 10 GEM MINT", "301*", Matched, 653098, "Foil", ""},
		// "Signature" of a number that has no signed copy.
		{"2025 Riftbound League Of Legends LoL Origins Signature Teemo #197 CGC 9 MINT", "197", Rejected, 0, "", ReasonVariant},
	})
}

// A variant word the title carries must be the product's own, and a tag the
// product carries must be one the title names or its number implies.
func TestRiftboundReadsVariants(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		// Named but absent: no product of #197 is an alternate art.
		{"2025 Riftbound League Of Legends LoL Origins Alt Art Teemo #197 PSA 10 GEM MINT", "197", Rejected, 0, "", ReasonVariant},
		// On the product but not named: Radiance's #180 is the Heartsteel
		// copy, which a plain number does not say.
		{"2026 Riftbound League of Legends Radiance Ezreal #180 PSA 10", "180", Ambiguous, 0, "", ReasonVariant},
		{"2026 Riftbound League of Legends Radiance Heartsteel Overnumbered Ezreal #180 PSA 10", "180", Matched, 721352, "Foil", ""},
		// A lettered number no other product of the set shares names its
		// product, tags and all: OPP #197b is the GG EZ Teemo.
		{"2025 Riftbound League Of Legends LoL Origins Nexus Night Pack Teemo #197b PSA 9 MINT", "197b", Matched, 662898, "Foil", ""},
		// The organized-play set holds a card three times under one number:
		// the Release Event copy and the Metal Best Of and Prize Wall ones.
		{"2025 Riftbound League Of Legends LoL Origins Release Event Prize Pack Ahri #255 PSA 10 GEM MINT", "255", Matched, 662891, "Foil", ""},
		{"2025 Riftbound League of Legends Promo Radiant Dawn Metal Regional Qualifier Best of Prize Leona #261 PSA 10", "261", Matched, 669258, "Foil", ""},
		{"2026 Riftbound League of Legends Promo Grandmaster At Arms Prizewall Jax #193 PSA 10", "193", Matched, 689188, "Normal", ""},
		{"2025 Riftbound League of Legends Promo Metal Ahri #255 PSA 10", "255", Ambiguous, 0, "", ReasonVariant},
		// The houses name every one of them by its program: "Promo" alone
		// names none.
		{"2025 Riftbound League of Legends Promo Ahri #255 PSA 10", "255", Ambiguous, 0, "", ReasonVariant},
		{"2026 Riftbound League of Legends Promo Best of Prize Diana #197 PSA 10", "197", Rejected, 0, "", ReasonVariant},
		// Secret Garden's cards are all alternate arts.
		{"2026 Riftbound League of Legends Secret Garden Bundle Ultrasoft Poro #003 PSA 10", "003", Matched, 710873, "Foil", ""},
		{"2026 Riftbound League Of Legends Promo Secret Garden Alt Art Lillia #1 BGS 10 PRISTINE", "", Matched, 710874, "Foil", ""},
	})
}

// A promo is named by its set's words, the promo words or every tag it
// carries, and its title may name the set it came out with as its season.
func TestRiftboundReadsPromoSets(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2025 Riftbound League Of Legends LoL Origins Release Event Prize Pack Viktor Leader #246 PSA 10", "246", Matched, 662881, "Foil", ""},
		{"2025 Riftbound League of Legends Origins Leader Arcane Box Set Viktor #246b PSA 10", "246b", Matched, 678054, "Foil", ""},
		{"2025 Riftbound League of Legends Origins Judge Tournament Promo Heimerdinger #111 CGC 10", "111", Matched, 668439, "Foil", ""},
		{"2025 Riftbound League of Legends Origins Metal Champion Legends Loose Cannon Prizewall Jinx #251 PSA 10", "251", Matched, 689168, "Normal", ""},
		{"2026 Riftbound LoL Tournament Promo Spiritforged Nexus Night Chaos Rune #R05b CGC 9", "R05b", Matched, 680392, "Foil", ""},
		{"2025 Riftbound League Of Legends LoL Worlds Bundle Beijing Aspirant's Climb #276a CGC 10 GEM", "276a", Matched, 672088, "Foil", ""},
		// The Release Event and the Arcane Box Set both hand out "Jinx,
		// Rebel" #202: "Promo" fits both.
		{"2025 Riftbound League of Legends Promo Jinx Rebel #202 PSA 10", "202", Ambiguous, 0, "", ReasonSeveralCards},
		// Without a promo's words the set's own card is the one named.
		{"2025 Riftbound League Of Legends LoL Origins Launch Exclusive Ahri #66 PSA 10 GEM MINT", "066", Matched, 659765, "Foil", ""},
		{"2025 Riftbound League Of Legends LoL Origins Ahri #66 CGC 9.5 MINT+", "066", Matched, 652842, "Foil", ""},
	})
}

// A rarity word must be the product's rarity.
func TestRiftboundReadsTheRarity(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2025 Riftbound League Of Legends LoL Origins Epic Jinx #202 CGC 10 PRISTINE", "202", Matched, 652993, "Foil", ""},
		{"2025 Riftbound League Of Legends LoL Origins Epic Teemo #197 CGC 10 PRISTINE", "197", Ambiguous, 0, "", ReasonUnexplained},
		{"2025 Riftbound League Of Legends LoL Origins Showcase Teemo #197 CGC 10 PRISTINE", "197", Ambiguous, 0, "", ReasonUnexplained},
	})
}

// Commons and uncommons are sold plain and foil: a title naming no finish
// does not say which, and a finish word the product is not sold in refuses.
func TestRiftboundReadsTheFinish(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2026 Riftbound League Of Legends LoL Unleashed Foil Concentrate #091 CGC 10 PRISTINE", "091", Matched, 685200, "Foil", ""},
		{"2026 Riftbound League Of Legends LoL Unleashed Concentrate #091 CGC 10 PRISTINE", "091", Ambiguous, 0, "", ReasonPrinting},
		{"2025 Riftbound League Of Legends LoL Origins Charm #043 CGC 8 NM-MT", "043", Ambiguous, 0, "", ReasonPrinting},
		{"2025 Riftbound League Of Legends LoL Origins Proving Grounds Foil Lux #6 CGC 10 GEM MINT", "006", Ambiguous, 0, "", ReasonPrinting},
	})
}

// The catalog is English: a title naming another language, wherever the
// word stands, is refused for it.
func TestRiftboundRefusesOtherLanguages(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2025 Riftbound League Of Legends LoL Chinese Origins Epic Jinx #202 CGC 10 GEM MINT", "202", Rejected, 0, "", ReasonLanguage},
		{"2025 Riftbound League of Legends Origins Simplified Chinese Signature Jinx #301*", "301*", Rejected, 0, "", ReasonLanguage},
		{"2025 Riftbound League Of Legends LoL Origins Epic Jinx #202 CGC 10 GEM MINT Japanese", "202", Rejected, 0, "", ReasonLanguage},
		{"2026 Riftbound League Of Legends LoL Korean Promo MSI Fan Festa Seoul Yasuo #76b CGC AUTH", "076b", Rejected, 0, "", ReasonLanguage},
		// English is the catalog's language: the word explains its products.
		{"2025 Riftbound League Of Legends LoL English Origins Epic Jinx #202 CGC 10 GEM MINT", "202", Matched, 652993, "Foil", ""},
	})
}

// A number of digits alone names a card only where the named set holds one
// card with them and the name: the T1 bundles number Ambessa T1A001 and
// T1S001, and the houses write "#001".
func TestRiftboundReadsDigitsAlone(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2026 Riftbound League of Legends World Champion Player Bundle Galio #003 PSA 10", "003", Ambiguous, 0, "", ReasonSeveralCards},
		// Digits a set holds only under letters name its card only with the
		// tags the letters stood for.
		{"2026 Riftbound League of Legends Radiance Ahri #1 PSA 10", "", Ambiguous, 0, "", ReasonVariant},
	})
}

// The house's stated number supplies one the title lacks or one that names
// no card, and a stated number naming another card disagrees.
func TestRiftboundReadsTheStatedNumber(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2025 Riftbound League Of Legends LoL Origins Release Event Prize Pack Lee Sin Ascetic PSA 10", "078", Matched, 662884, "Foil", ""},
		{"2026 Riftbound League Of Legends LoL Spiritforged Fiora #110a CGC 10 GEM MINT", "110", Ambiguous, 0, "", ReasonNumberMismatch},
		{"2025 Riftbound League Of Legends LoL Origins Teemo #197 CGC 9 MINT", "198", Ambiguous, 0, "", ReasonNumberMismatch},
		{"2025 Riftbound League Of Legends LoL Origins Teemo #1970 CGC 9 MINT", "197", Matched, 652987, "Foil", ""},
	})
}

// The words after the grade go through the same gates as those before it.
func TestRiftboundReadsTheWordsAfterTheGrade(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2025 Riftbound League Of Legends LoL Origins Teemo #197 PSA 10 GEM MINT Alternate Art", "197", Rejected, 0, "", ReasonVariant},
		{"2025 Riftbound League Of Legends LoL Origins Teemo #197 PSA 10 Epic", "197", Ambiguous, 0, "", ReasonUnexplained},
		{"2025 Riftbound League Of Legends LoL Origins Teemo #197 PSA 10 GEM MINT - Pop 4", "197", Matched, 652987, "Foil", ""},
	})
}

// Copies the catalog does not sell as products of their own, slabs with no
// grade, sealed product and lots are refused.
func TestRiftboundRefusesWhatIsNotThePlainCard(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2025 Riftbound League of Legends Origins Trial Deck Jinx #202 PSA 8", "202", Rejected, 0, "", ReasonVariant},
		{"2025 Riftbound League of Legends Trial Deck Sample Jinx #30 PSA 8", "30", Rejected, 0, "", ReasonVariant},
		{"2025 Riftbound League Of Legends LoL Origins Epic Seal Of Rage #040 CGC AUTH", "040", Rejected, 0, "", ReasonNoGrade},
		{"2025 Riftbound League of Legends Origins Booster Box PSA 10", "", Rejected, 0, "", ReasonNonSetProduct},
		{"2025 Riftbound League of Legends Origins Teemo #197 Jinx #202 PSA 10", "", Rejected, 0, "", ReasonNonSetProduct},
		{"2025 Riftbound League of Legends Origins Teemo #197", "197", Rejected, 0, "", ReasonNotGraded},
		{"2025 Riftbound League of Legends Origins Altered Teemo #197 PSA 10", "197", Rejected, 0, "", ReasonVariant},
		// A serial-numbered copy: the catalog states one product for the run.
		{"2026 Riftbound League of Legends Promo T1 Worlds Champion Signature Edition Bundle Serial Galio #T1S003 943/2025 PSA 10", "", Ambiguous, 0, "", ReasonVariant},
		// A serial number names the serial-numbered copy without the word.
		{"2026 Riftbound League of Legends Promo T1 Worlds Champion Signature Edition Bundle Galio #T1S003 943/2025 PSA 10", "", Ambiguous, 0, "", ReasonVariant},
		{"2026 Riftbound League of Legends Promo T1 Worlds Champion Signature Edition Bundle Galio #T1S003 PSA 10", "", Matched, 716021, "Foil", ""},
	})
}

// A product TCGplayer does not sell is named but never matched, and no
// sibling is matched in its place.
func TestRiftboundNeverMatchesAProductWithoutAnID(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2026 Riftbound League of Legends Unleashed Foil Gold #T5 PSA 10", "", Unmatched, 0, "", ReasonNoCard},
	})
}

// A set a title names came out within a year of the title's.
func TestRiftboundReadsTheYear(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2023 Riftbound League Of Legends LoL Origins Teemo #197 CGC 9 MINT", "197", Ambiguous, 0, "", ReasonYear},
		{"2026 Riftbound League Of Legends LoL Origins Teemo #197 CGC 9 MINT", "197", Matched, 652987, "Foil", ""},
	})
}

// A reject or oddity word inside a card's own name does not refuse the
// title. No Riftbound name holds one today, so a word is made one here.
func TestRiftboundReadsNoRejectOutOfACardName(t *testing.T) {
	r := riftbound(t)
	r.oddities = append(slices.Clone(r.oddities), "ultrasoft")
	r.namesWithRejects = r.rejectNames()
	checkRiftbound(t, r, []riftboundCase{
		{"2026 Riftbound League of Legends Secret Garden Bundle Ultrasoft Poro #003 PSA 10", "003", Matched, 710873, "Foil", ""},
		{"2026 Riftbound League of Legends Secret Garden Bundle Ultrasoft Lillia #001 PSA 10", "001", Rejected, 0, "", ReasonVariant},
	})
}

// The site resolves a stored match with its own call; a product whose
// printing that call does not resolve to the catalog's is never matched.
func TestRiftboundAnswersOnlyWhatTheSiteResolves(t *testing.T) {
	r := riftbound(t)
	cards := r.byKey["197a"]
	at := slices.IndexFunc(cards, func(c *riftboundCard) bool { return c.product == 652988 })
	if at < 0 {
		t.Fatal("no OGN #197a in the catalog")
	}
	doctored := *cards[at]
	card := *doctored.card
	card.FoilUUIDs = maps.Clone(card.FoilUUIDs)
	card.FoilUUIDs[matcher.FinishFoil] = "not-the-site's"
	doctored.card = &card
	got := r.printed(Verdict{}, &doctored, "")
	if got.Status != Ambiguous || got.Reason != ReasonPrinting {
		t.Errorf("got %s %q, want ambiguous printing", got.Status, got.Reason)
	}
}

// Every tag the catalog carries is one a variant phrase names, one a set
// implies or a letter its number repeats: a tag no title can name would
// leave its products to the number alone.
func TestRiftboundNamesEveryCatalogTag(t *testing.T) {
	r := riftbound(t)
	named := map[string]bool{}
	for _, variant := range r.variants {
		for _, tag := range slices.Concat(variant.tags, variant.covers) {
			named[tag] = true
		}
	}
	for _, cards := range r.byKey {
		for _, candidate := range cards {
			for _, tag := range candidate.tags {
				if !named[tag] && !slices.Contains(candidate.impliedTags, tag) && !strings.HasSuffix(candidate.key, tag) {
					t.Errorf("%s #%s carries %q, which no variant phrase names", candidate.set, candidate.card.Number, tag)
				}
			}
		}
	}
}

func TestRiftboundGolden(t *testing.T) {
	r := riftbound(t)
	file, err := os.Open("testdata/riftbound_golden.tsv")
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
		if len(fields) != 10 {
			t.Fatalf("golden row has %d fields, want 10: %q", len(fields), line)
		}
		rows++
		title, status, printing, reason := fields[0], Status(fields[1]), fields[3], fields[4]
		product, _ := strconv.ParseInt(fields[2], 10, 64)
		golden := row(title)
		golden.Source = fields[9]
		golden.Grader, golden.Number = fields[5], fields[7]
		golden.Grade, _ = strconv.ParseFloat(fields[6], 64)
		golden.Year, _ = strconv.Atoi(fields[8])
		t.Run(title, func(t *testing.T) {
			got := r.Match(golden)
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

// A set named inside another's name loses to it: "Origins" opens "Origins
// Proving Grounds". No number holds one name in both sets, so the products
// are made here.
func TestRiftboundReadsNoSetOutOfALongerSetName(t *testing.T) {
	r := riftbound(t)
	origins := &riftboundCard{card: &matcher.Card{}, set: "OGN", name: "lux"}
	grounds := &riftboundCard{card: &matcher.Card{}, set: "OGS", name: "lux"}
	got := r.inNamedSet([]*riftboundCard{origins, grounds}, "origins proving grounds lux")
	if len(got) != 1 || got[0] != grounds {
		t.Errorf("sets named: %d products, want Proving Grounds' alone", len(got))
	}
}
