package slabtitle

import (
	"bufio"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/gundam"
)

// gundam builds the matcher from the Gundam datastore, skipping the test
// where the run carries none.
func gundam(t *testing.T) *Gundam {
	t.Helper()
	g, err := NewGundam(gametest.Backend(t, matcher.GameGundam))
	if err != nil {
		t.Fatalf("NewGundam: %v", err)
	}
	return g
}

// gundamCase is a row and the verdict it must end with: the product and
// printing when matched, the reason otherwise.
type gundamCase struct {
	title    string
	status   Status
	product  int64
	printing string
	reason   string
	// number is the collector number the house states, "" for none.
	number string
}

// checkGundam matches each case's row and fails each whose verdict is not
// the one given.
func checkGundam(t *testing.T, g *Gundam, cases []gundamCase) {
	t.Helper()
	for _, tt := range cases {
		input := row(tt.title)
		input.Number = tt.number
		got := g.Match(input)
		if got.Status != tt.status || got.ProductID != tt.product || got.Printing != tt.printing || got.Reason != tt.reason {
			t.Errorf("%q (stated %q):\n got %s %d %q %q (candidates %v)\nwant %s %d %q %q", tt.title, tt.number,
				got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.status, tt.product, tt.printing, tt.reason)
		}
	}
}

// A title naming a product's set, number, name and rarity matches that
// product and its one printing, resolved through the site's own call, with
// the slab as read.
func TestGundamMatchesAProductAndItsPrinting(t *testing.T) {
	g := gundam(t)
	got := g.Match(row("2025 Gundam Card Game Newtype Rising LR+ Gundam Deathscythe #GD01-025 CGC 10 PRISTINE"))
	if got.Status != Matched || got.ProductID != 645367 || got.Printing != "Holofoil" {
		t.Fatalf("got %s %d %q (%s), want matched 645367 Holofoil", got.Status, got.ProductID, got.Printing, got.Reason)
	}
	if got.CardID != "gd01-025_645367_holofoil" {
		t.Errorf("CardID = %q, want the product's holofoil printing", got.CardID)
	}
	if got.Grader != "CGC" || got.Grade != 10 || got.GradeLabel != LabelPristine || got.Method != methodNumberNameSet || got.Score != 1 {
		t.Errorf("slab and method = %s %v %s %s %v", got.Grader, got.Grade, got.GradeLabel, got.Method, got.Score)
	}
}

// The catalog sells a card's alternate arts under its number by rarity
// alone: an alternate art's rarity the title names, "+" and all, picks the
// product, and an alternate-art word names the one alternate art of the
// set, or none where the set sells two. A plain rarity names the plain card
// only where the set sells no alternate art of the number.
func TestGundamReadsTheRarityAnAlternateArtIsSoldBy(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Card Game Newtype Rising Rare Gundam Aerial #GD01-070 CGC 10 PRISTINE", Matched, 643219, "Holofoil", "", ""},
		{"2025 Gundam Newtype Rising Gundam LR+ #GD01-001 BGS 10 PRISTINE", Matched, 645356, "Holofoil", "", ""},
		{"2025 Gundam Newtype Rising Legend Rare + Gundam #GD01-001 BGS 10", Matched, 645356, "Holofoil", "", ""},
		{"2025 Gundam Newtype Rising Legend Rare++ Gundam #GD01-001 BGS 10", Matched, 645375, "Holofoil", "", ""},
		{"2025 Gundam Newtype Rising Legend Rare ++ Gundam #GD01-001 BGS 10", Matched, 645375, "Holofoil", "", ""},
		{"2026 Gundam Card Game Steel Requiem Alt Art Bertigo #GD03-037 CGC 10 GEM MINT", Matched, 675683, "Holofoil", "", ""},
		{"2025 Gundam Newtype Rising Alt Art Gundam #GD01-001 BGS 10", Ambiguous, 0, "", ReasonSeveralCards, ""},
	})
}

// A rarity or alternate-art word the title carries must be the product's:
// a title naming a rarity no product of the card has, or an alternate art
// beside the plain card's rarity, names nothing.
func TestGundamARarityWordMustBeTheProducts(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Card Game Newtype Rising LR++ Wing Gundam Zero #GD01-024 CGC 10", Ambiguous, 0, "", ReasonVariant, ""},
		{"2026 Gundam Card Game Phantom Aria R Alt Art Rey's Blaze Zaku Phantom #GD04-053 CGC 10 GEM MINT", Ambiguous, 0, "", ReasonVariant, ""},
		{"2025 Gundam Card Game Dual Impact LR Alt Art Gundam X #GD02-053 BGS 9.5", Ambiguous, 0, "", ReasonVariant, ""},
		{"2025 Gundam Card Game Newtype Rising R+ Gundam Aerial #GD01-070 CGC 8 NM-MT", Ambiguous, 0, "", ReasonVariant, ""},
	})
}

// A title that names no rarity and no alternate art names the plain card
// only where its set sells no alternate art beside it: the houses leave the
// "+" out often enough. It never names a copy the catalog prices apart.
func TestGundamSilenceNamesNoAlternateArt(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Card Game Newtype Rising Gundam Aerial #GD01-070 CGC 10 PRISTINE", Matched, 643219, "Holofoil", "", ""},
		{"2026 Gundam Card Game Steel Requiem Zaku II FZ #GD03-020 CGC 10 PRISTINE", Ambiguous, 0, "", ReasonVariant, ""},
		{"2025 Gundam Card Game Dual Impact Tallgeese #GD02-005 CGC 10 PRISTINE", Ambiguous, 0, "", ReasonVariant, ""},
		{"2026 Gundam Card Game Freedom Ascension Ex Resource #EXR010 CGC 10", Ambiguous, 0, "", ReasonVariant, ""},
		// The alternate art alone of its rarity is not named either.
		{"2024 Gundam Edition Beta Gundam Aerial #GD01-070 BGS 10", Ambiguous, 0, "", ReasonVariant, ""},
		// Nor is the plain card beside a labelled alternate art.
		{"2026 Gundam Card Game Freedom Ascension Waldfeld's Murasame #GD05-003 CGC 10", Ambiguous, 0, "", ReasonVariant, ""},
	})
}

// The houses' "SP", "Special" and "SP Ver." name the catalog's SP copy, and
// "LK" and "LK Version" its Link Rare: a variant the title names must be
// the product's, and a product's variant must be named.
func TestGundamReadsTheVariantWords(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2026 Gundam Card Game Steel Requiem SP C+ Mikazuki Augus #ST05-010 CGC 10 PRISTINE", Matched, 675731, "Holofoil", "", ""},
		{"2026 Gundam Card Game Steel Requiem Special Alt Art Mikazuki Augus #ST05-010 CGC 10", Matched, 675731, "Holofoil", "", ""},
		{"2026 Gundam Card Game Steel Requiem SP Ver. Fatal Strike #ST05-014 CGC 9 MINT", Matched, 675685, "Holofoil", "", ""},
		{"2026 Gundam Card Game Freedom Ascension LK R+ Waldfeld's Murasame #GD05-003 CGC 10", Matched, 707559, "Holofoil", "", ""},
		{"2026 Gundam Card Game Freedom Ascension LK Version Alt Art Waldfeld's Murasame #GD05-003 CGC 10", Matched, 707559, "Holofoil", "", ""},
		// A variant the product does not carry.
		{"2025 Gundam Card Game Iron Bloom SP Alt Art Mikazuki Augus #ST05-010 CGC 10 PRISTINE", Ambiguous, 0, "", ReasonUnexplained, ""},
		{"2025 Gundam Card Game Newtype Rising SP LR+ Gundam #GD01-001 CGC 10", Ambiguous, 0, "", ReasonUnexplained, ""},
		// A variant the product carries and the title does not name.
		{"2026 Gundam Card Game Freedom Ascension R+ Waldfeld's Murasame #GD05-003 CGC 10", Ambiguous, 0, "", ReasonVariant, ""},
	})
}

// A promo is named by its label: every word of it but "Store", "Gundam" and
// a year the title is dated to, in any order, with "Promo" or without. A
// label names one pack and one place, and a promo with no label named is
// none of them.
func TestGundamNamesAPromoByItsLabel(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Promo Store Tournament Winner Pack 1 R+ Sayla Mass #GD01-087 BGS 9.5", Matched, 646544, "Holofoil", "", ""},
		{"2025 Gundam Promo Store Tournament Participant Pack 1 Sayla Mass #GD01-087 BGS 9.5", Matched, 646542, "Holofoil", "", ""},
		{"2025 Gundam Card Game Tournament Promo Participant Pack 01 Gundam Aerial #GD01-070 CGC 10", Matched, 646540, "Holofoil", "", ""},
		{"2025 Gundam Store Tournament Pack 02 Winner Shuji Ito #ST06-010 PSA 10", Matched, 659392, "Holofoil", "", ""},
		{"2026 Gundam Promo Newtype Challenge Mission 1 Prize Freedom Gundam #GD01065 PSA 10", Matched, 675727, "Holofoil", "", ""},
		// A set the label names ("GD03 Release Event") is the label's word.
		{"2026 Gundam Promo Steel Requiem Release Event Zaku II FZ #GD03-020 PSA 10", Matched, 675653, "Holofoil", "", ""},
		// A set the label names ("ST09 Release Event") is the label's word.
		{"2025 Gundam Card Game Tournament Promo ST09 Release Event Resource #RP-044 CGC 10", Matched, 684621, "Holofoil", "", ""},
		{"2025 Gundam Promo Sayla Mass #GD01-087 BGS 9.5", Ambiguous, 0, "", ReasonVariant, ""},
		{"2025 Gundam Promo Store Tournament Winner Pack 2 R+ Sayla Mass #GD01-087 BGS 9.5", Ambiguous, 0, "", ReasonVariant, ""},
		// The label's year is 2026: a 2025 title does not spell it.
		{"2025 Gundam Promo Newtype Challenge Mission 1 Winner Prize Freedom Gundam #GD01065 PSA 10", Ambiguous, 0, "", ReasonVariant, ""},
		// A word a promotion's houses write that the label does not explain.
		{"2026 Gundam Promos Newtype Challenge Mission 4 Top 8 Prize Banagher Links #GD01-088 PSA 10", Ambiguous, 0, "", ReasonUnexplained, ""},
	})
}

// A promotional product with no label beside labelled ones of its number is
// refused: a title naming no label cannot be told from a label the catalog
// lost.
func TestGundamAnUnlabelledPromoMatchesOnlyAlone(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Promo Haman Karn #GD02-091 PSA 10", Ambiguous, 0, "", ReasonVariant, ""},
	})
}

// A serial-numbered product is never the match (the catalog states no print
// run), and a product TCGplayer does not sell is never one, nor does the
// title fall to its sibling.
func TestGundamNeverFilesASerialOrUnsoldProduct(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2026 Gundam Promo 1st Anniversary Event Serialized EX Base #EXBP-028 PSA 10", Ambiguous, 0, "", ReasonVariant, ""},
		{"2026 Gundam Promo Premium Card Collection 02 Darkness Finger #GD05-110 PSA 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2025 Gundam Promo Serial Numbered Card Challenge Upper Ranks Prize A Show of Resolve #GD01-100 PSA 10",
			Unmatched, 0, "", ReasonNoCard, ""},
	})
}

// A serial number in the title is read as the serial word: only a
// serial-numbered product could explain it.
func TestGundamReadsASerialNumber(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Newtype Rising Legend Rare+ Gundam #GD01-001 23/50 BGS 10", Ambiguous, 0, "", ReasonUnexplained, ""},
		{"2025 Gundam Newtype Rising Legend Rare+ Gundam #GD01-001 BGS 10 /100", Ambiguous, 0, "", ReasonUnexplained, ""},
	})
}

// The catalog sells English cards only: a title naming another language,
// wherever the word stands, is refused for it.
func TestGundamRefusesAnotherLanguage(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Card Game Japanese Newtype Rising LR Gundam #GD01-001 CGC 10 PRISTINE", Rejected, 0, "", ReasonLanguage, ""},
		{"2024 Gundam Beta Simplified Chinese Alternate Art Legend Rare + Wing Gundam #ST02-001 BGS 9.5", Rejected, 0, "", ReasonLanguage, ""},
		{"2025 Gundam Card Game Newtype Rising LR Gundam #GD01-001 CGC 10 Japanese", Rejected, 0, "", ReasonLanguage, ""},
		{"2025 Gundam 日本語 Newtype Rising LR+ Gundam #GD01-001 CGC 10", Rejected, 0, "", ReasonLanguage, ""},
		{"2025 Gundam JPN Newtype Rising LR+ Gundam #GD01-001 CGC 10", Rejected, 0, "", ReasonLanguage, ""},
		{"2025 Gundam Jap Newtype Rising LR+ Gundam #GD01-001 CGC 10", Rejected, 0, "", ReasonLanguage, ""},
		{"2025 Gundam CN Newtype Rising LR+ Gundam #GD01-001 CGC 10", Rejected, 0, "", ReasonLanguage, ""},
		{"2025 Gundam Asia Newtype Rising LR+ Gundam #GD01-001 CGC 10", Rejected, 0, "", ReasonLanguage, ""},
		// A language word inside the card's own name names no language.
		{"2026 Gundam Card Game Freedom Ascension LR+ Master Asia #GD05-089 CGC 10 PRISTINE", Matched, 707552, "Holofoil", "", ""},
		{"2026 Gundam Card Game Freedom Ascension LR+ Master Asia #GD05-089 CGC 10 Japanese", Rejected, 0, "", ReasonLanguage, ""},
		{"2025 Gundam Arsenal Base Japanese Promo Wing Gundam Zero EW #PR-386 BGS 9.5 GEM MINT", Rejected, 0, "", ReasonLanguage, ""},
	})
}

// A number written without its set letters is completed from the set the
// title names, and names a card only where one number of that set has the
// digits and the name.
func TestGundamReadsADigitsOnlyNumber(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Newtype Rising Legend Rare++ Gundam Aerial Rebuild #067 BGS 10", Matched, 645376, "Holofoil", "", ""},
		{"2026 Gundam Card Game Steel Requiem LR+ Gundam NT-1 #1 PSA 10 GEM MINT", Matched, 675699, "Holofoil", "", ""},
		{"2026 Gundam Promo World Championship Regionals 26-27 Season 2 Char Aznable #011 PSA 10", Ambiguous, 0, "", ReasonSeveralCards, ""},
		{"2025 Gundam Legend Rare++ Gundam Aerial Rebuild #067 BGS 10", Rejected, 0, "", ReasonNoSetOverlap, ""},
	})
}

// The house's stated number supplies one the title lacks or replaces one
// that names no card; a stated number naming another card than the title's
// is a disagreement, and one naming the same card in other words is not.
func TestGundamReadsTheStatedNumber(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Card Game Promo Championship Winner LR Wing Gundam Zero #GD01-024 PSA 10", Matched, 654139, "Holofoil", "", "024"},
		{"2025 Gundam Card Game Newtype Rising LR+ Wing Gundam Zero CGC 10 PRISTINE", Matched, 645344, "Holofoil", "", "GD01-024"},
		{"2025 Gundam Card Game Newtype Rising LR+ Wing Gundam Zero #GD05 CGC 10 PRISTINE", Matched, 645344, "Holofoil", "", "GD01-024"},
		{"2025 Gundam Card Game Newtype Rising LR++ Gundam #G001-001 PSA 10", Matched, 645375, "Holofoil", "", "001"},
		// A title number naming no card, whose digits are not the stated
		// number's, disagrees with it.
		{"2025 Gundam Card Game Newtype Rising LR+ Gundam #GD09-013 CGC 10", Ambiguous, 0, "", ReasonNumberMismatch, "001"},
		{"2026 Gundam Card Game Phantom Aria Gundam #XX-999 CGC 10", Ambiguous, 0, "", ReasonNumberMismatch, "008"},
		{"2024 Gundam Card Game Edition Beta R+ Alt Art Gundam Aerial #GD07-070 PSA 10", Matched, 616650, "Holofoil", "", "070"},
		{"2025 Gundam Card Game Newtype Rising LR Wing Gundam Zero #GD01-024 CGC 10", Ambiguous, 0, "", ReasonNumberMismatch, "GD01-025"},
		{"2025 Gundam Card Game Newtype Rising LR Wing Gundam Zero #GD01-024 CGC 10", Ambiguous, 0, "", ReasonNumberMismatch, "025"},
	})
}

// The words after the grade go through the same gates as those before it:
// a rarity there ("+" and all) picks the product, a language there refuses,
// and the grade's own words and "+" ("NM-MT+") are excused.
func TestGundamReadsTheWordsAfterTheGrade(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Card Game Newtype Rising Gundam #GD01-001 PSA 10 LR++", Matched, 645375, "Holofoil", "", ""},
		{"2025 Gundam Card Game Newtype Rising C+ Resource #R-002 CGC 8.5 NM-MT+", Matched, 645345, "Holofoil", "", ""},
		{"2025 Gundam Card Game Newtype Rising LR+ Gundam #GD01-001 PSA 10 Winner", Ambiguous, 0, "", ReasonUnexplained, ""},
		{"2025 Gundam Card Game Newtype Rising Gundam Aerial #GD01-070 PSA 10 Rare", Matched, 643219, "Holofoil", "", ""},
		{"2025 Gundam Card Game Newtype Rising Gundam Aerial #GD01-070 PSA 10 R+", Ambiguous, 0, "", ReasonVariant, ""},
	})
}

// A finish word must be the product's own printing, and never chooses
// between products: "Foil" is written on a promo and on a plain card alike.
// A product sold in two printings needs the title's finish word.
func TestGundamAFinishWordMustBeTheProducts(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Card Game Newtype Rising Foil Guncannon #GD01-004 CGC 10", Matched, 643153, "Holofoil", "", ""},
		{"2025 Gundam Card Game Dual Impact Foil Sisterly Care #GD02-113 CGC 10", Ambiguous, 0, "", ReasonPrinting, ""},
		{"2025 Gundam Card Game Promo Foil Mikazuki Augus #ST05-010 BGS 9.5", Ambiguous, 0, "", ReasonVariant, ""},
		{"2025 Gundam Card Game Clan Unity Foil Shuji Ito #ST06-010 CGC 10", Ambiguous, 0, "", ReasonVariant, ""},
		{"2025 Gundam Promo Edition Beta Bandai TCG+ Store Trial Event Resource #RP-001 PSA 10", Ambiguous, 0, "", ReasonPrinting, ""},
		{"2025 Gundam Promo Edition Beta Bandai TCG+ Store Trial Event Foil Resource #RP-001 PSA 10", Matched, 641564, "Holofoil", "", ""},
		{"2025 Gundam Promo Edition Beta Bandai TCG+ Store Trial Event Non Foil Resource #RP-001 PSA 10", Matched, 641564, "Normal", "", ""},
	})
}

// A card reprinted in several sets is told apart by the set the title
// names; a title naming none of them names no product.
func TestGundamAReprintIsToldByItsSet(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Heroic Beginnings Gundam LR+ #ST01-001 BGS 10 PRISTINE", Matched, 641452, "Holofoil", "", ""},
		{"2024 Gundam Beta Alternate Art Gundam #ST01-001 BGS 10", Matched, 616531, "Holofoil", "", ""},
		{"2026 Gundam Deck Build Box Freedom Ascension Legend Rare Gundam #ST01-001 BGS 10", Matched, 705699, "Normal", "", ""},
		{"2025 Gundam Legend Rare Gundam #ST01-001 BGS 10", Rejected, 0, "", ReasonNoSetOverlap, ""},
	})
}

// The game's name opens the title and is taken off its start only: a card
// named "Gundam" must be named again.
func TestGundamReadsTheGamesNameOnlyAtTheStart(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Newtype Rising Legend Rare #GD01-001 BGS 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2025 Gundam Card Game Newtype Rising Legend Rare #GD01-001 BGS 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2025 Gundam Card Game Newtype Rising Legend Rare+ Gundam #GD01-001 BGS 10", Matched, 645356, "Holofoil", "", ""},
		// A title not opening with the game's name keeps the card's.
		{"2025 Newtype Rising Legend Rare+ Gundam #GD01-001 BGS 10", Matched, 645356, "Holofoil", "", ""},
		// Harmless words before the game's name are its opening too: no name
		// is left for a card named "Gundam".
		{"2025 Bandai Gundam Card Game Newtype Rising #GD01-013 CGC 10 PRISTINE", Unmatched, 0, "", ReasonNoCard, ""},
		{"2025 Bandai Gundam Newtype Rising LR+ #GD01-001 BGS 10", Unmatched, 0, "", ReasonNoCard, ""},
		// "Gundam Card Game" is the game wherever it stands, and a doubled
		// game name names no card.
		{"2025 Newtype Rising LR+ Gundam Card Game #GD01-001 BGS 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2025 Gundam Card Game Gundam Card Game Newtype Rising LR+ #GD01-001 BGS 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2025 Gundam Card Game Gundam Newtype Rising LR+ #GD01-001 BGS 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2025 Gundam Gundam Newtype Rising LR+ #GD01-001 BGS 10", Unmatched, 0, "", ReasonNoCard, ""},
	})
}

// A plain rarity word says no more than silence does: the houses write the
// plain rarity of an alternate art (Alt describes its "Legend Rare Gundam
// #GD01-001" as the LR++ parallel; a Fanatics "LR Gundam #GD01-001" slab
// reads "Legendary Rare+"). Beside an alternate art of the set and number
// it names nothing, whether one "+" tier exists or two.
func TestGundamAPlainRarityWordSaysNoMoreThanSilence(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Newtype Rising Legend Rare Gundam #GD01-001 PSA 10", Ambiguous, 0, "", ReasonVariant, ""},
		{"2025 Gundam Card Game Newtype Rising LR Gundam #GD01-001 CGC 10 PRISTINE", Ambiguous, 0, "", ReasonVariant, ""},
		{"2026 Gundam Card Game Steel Requiem R Zaku II FZ #GD03-020 CGC 10 PRISTINE", Ambiguous, 0, "", ReasonVariant, ""},
		{"2026 Gundam Card Game Steel Requiem Rare Zaku II FZ #GD03-020 CGC 10 PRISTINE", Ambiguous, 0, "", ReasonVariant, ""},
		{"2026 Gundam Card Game Phantom Aria R Encounter #GD04-105 CGC 10 PRISTINE", Ambiguous, 0, "", ReasonVariant, ""},
		{"2026 Gundam Card Game Phantom Aria C Resource #R-037 CGC 9 MINT", Ambiguous, 0, "", ReasonVariant, ""},
		{"2026 Gundam Card Game Phantom Aria U Reformationist #GD04-114 CGC 10", Ambiguous, 0, "", ReasonVariant, ""},
		{"2026 Gundam Card Game Phantom Aria UC Reformationist #GD04-114 CGC 10", Ambiguous, 0, "", ReasonVariant, ""},
		{"2026 Gundam Phantom Aria Legend Rare Destiny Gundam #GD04-050 PSA 10", Ambiguous, 0, "", ReasonVariant, ""},
		{"2026 Gundam Card Game Freedom Ascension Rare Waldfeld's Murasame #GD05-003 CGC 10", Ambiguous, 0, "", ReasonVariant, ""},
		// Where the set sells no alternate art of the number, the plain
		// rarity names the plain card.
		{"2026 Gundam Deck Build Box Freedom Ascension Legend Rare Gundam #ST01-001 BGS 10", Matched, 705699, "Normal", "", ""},
	})
}

// "Promo" explains only a promotional product: a set card's title saying it
// is not the set card.
func TestGundamReadsPromoOnlyOfAPromo(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Promo Newtype Rising Gundam Aerial #GD01-070 PSA 10", Ambiguous, 0, "", ReasonUnexplained, ""},
		{"2025 Gundam Promo Newtype Rising LR Gundam #GD01-001 PSA 10", Ambiguous, 0, "", ReasonVariant, ""},
	})
}

// A placement word ("Winner", "Top 8") must be the product's own label's,
// but for a promotion's prize copy: "Winner", "Winner Prize" and "Prize"
// name a Newtype Challenge product that is the only one of its number and
// a Legend Rare. GD01-088's Newtype Challenge copy is an Uncommon (the "Top
// 8 Prize" of the stored titles) and stays unnamed by "Winner".
func TestGundamAPlacementWordMustBeTheLabels(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2026 Gundam Promo Newtype Challenge Mission 4 Winner Banagher Links #GD01-088 PSA 10", Ambiguous, 0, "", ReasonUnexplained, ""},
		{"2026 Gundam Promos Newtype Challenge Mission 4 Top 8 Prize Banagher Links #GD01-088 PSA 10", Ambiguous, 0, "", ReasonUnexplained, ""},
		{"2025 Gundam Promos Newtype Challenge Mission 2 Winner Prize Legend Rare Zeta Gundam #GD02-069 PSA 10", Matched, 661893, "Holofoil", "", ""},
		{"2025 Gundam Promos Newtype Challenge Mission 2 Prize Legend Rare Zeta Gundam #GD02-069 PSA 10", Matched, 661893, "Holofoil", "", ""},
		{"2026 Gundam Promo Newtype Challenge Mission 1 Winner Prize Freedom Gundam #GD01065 PSA 10", Matched, 675727, "Holofoil", "", ""},
		{"2026 Gundam Promo Newtype Challenge Mission 2 Winner Gundam Dynames #ST07005 PSA 10", Matched, 681967, "Holofoil", "", ""},
		{"2026 Gundam Promo Newtype Challenge Mission 2 Champion Gundam Dynames #ST07005 PSA 10", Ambiguous, 0, "", ReasonUnexplained, ""},
	})
}

// Part of a name whose words spell another card's whole name defers to
// that card: where any product of it fits the title (silence taken as
// fitting), the row names both; where none does, the number's card stands.
func TestGundamPartOfANameDefersToACardItWholeNames(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2025 Gundam Card Game Newtype Rising LR+ Unicorn Gundam (Destroy Mode) #GD01-003 PSA 10", Ambiguous, 0, "", ReasonSeveralCards, ""},
		{"2025 Gundam Card Game Newtype Rising Jegan #GD01-017 PSA 10", Ambiguous, 0, "", ReasonSeveralCards, ""},
		{"2026 Gundam Card Game Steel Requiem Hizack #GD03-014 PSA 10", Ambiguous, 0, "", ReasonSeveralCards, ""},
		{"2026 Gundam Card Game Freedom Ascension Jegan #GD05-028 PSA 10", Ambiguous, 0, "", ReasonSeveralCards, ""},
		{"2025 Gundam Card Game Newtype Rising Zaku II #GD01-026 PSA 10", Ambiguous, 0, "", ReasonSeveralCards, ""},
		{"2026 Gundam Card Game Phantom Aria Victory Gundam #GD04-007 PSA 10", Ambiguous, 0, "", ReasonSeveralCards, ""},
		{"2025 Gundam Card Game Dual Impact Genoace #GD02-026 PSA 10", Ambiguous, 0, "", ReasonSeveralCards, ""},
		{"2025 Gundam Card Game Dual Impact Rick Dias #GD02-075 PSA 10", Ambiguous, 0, "", ReasonSeveralCards, ""},
		{"2025 Gundam Card Game Dual Impact Daughtress #GD02-043 PSA 10", Ambiguous, 0, "", ReasonSeveralCards, ""},
		// The other card fits as well silent beside its alternate art.
		{"2024 Gundam Edition Beta Guncannon #T-002 PSA 10", Ambiguous, 0, "", ReasonSeveralCards, ""},
		// A word the other card does not explain ("Bit") leaves the number's.
		{"2024 Gundam Edition Beta Gundam Aerial Bit #ST01-007 PSA 10", Matched, 616601, "Normal", "", ""},
		// No distinctive word of the number's card: "Freedom" and "Strike"
		// are set words.
		{"2026 Gundam Card Game Steel Requiem Freedom Gundam #GD03-076 PSA 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2025 Gundam Card Game Newtype Rising Strike Gundam #GD01-068 PSA 10", Unmatched, 0, "", ReasonNoCard, ""},
		// The stored rows of this shape: the other card fits no product.
		{"2026 Gundam Card Game Phantom Aria Alt Art Graham's Union Flag Custom #GD04-071 CGC 10 PRISTINE", Matched, 691969, "Holofoil", "", ""},
		{"2026 Gundam Card Game Freedom Ascension LK Gundam Heavyarms Custom #GD05-079 CGC 10 GEM", Matched, 707564, "Holofoil", "", ""},
		{"2026 Gundam Card Game Freedom Ascension LK Gundam Sandrock Custom #GD05-071 CGC 10", Matched, 707563, "Holofoil", "", ""},
		{"2026 Gundam Card Game Freedom Ascension R+ Tallgeese Ⅲ #GD05-070 CGC 10 PRISTINE", Matched, 707583, "Holofoil", "", ""},
		{"2025 Gundam Card Game Newtype Rising LR+ Duel Gundam #GD01-045 CGC 10 GEM MINT", Matched, 645359, "Holofoil", "", ""},
		{"2025 Gundam Card Game Tournament Promo Participant Pack 01 Wing Gundam #ST02-002 CGC 10", Matched, 646530, "Holofoil", "", ""},
	})
}

// The part of a name a title writes must hold a distinctive word: digits,
// a roman numeral, one or two letters, a form word ("Mode", "Custom",
// "Destroy") or a placement, set, label, rarity or game word names no card.
func TestGundamAPartOfANameNeedsADistinctiveWord(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2026 Gundam Card Game Phantom Aria R+ II #GD04-071 PSA 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2026 Gundam Card Game Phantom Aria R+ GN #GD04-071 PSA 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2026 Gundam Card Game Phantom Aria R+ Custom #GD04-071 PSA 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2026 Gundam Card Game Phantom Aria R+ Flag #GD04-071 PSA 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2025 Gundam Card Game Newtype Rising LR+ Mode #GD01-003 PSA 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2025 Gundam Card Game Newtype Rising LR+ 02 #GD01-003 PSA 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2025 Gundam Card Game Newtype Rising LR+ Destroy #GD01-003 PSA 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2026 Gundam Card Game Steel Requiem R+ FZ #GD03-020 PSA 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2026 Gundam Card Game GD06 R+ Top #GD06-021 CGC 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2026 Gundam Card Game Freedom Ascension Winner #GD05-100 CGC 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2026 Gundam Card Game Freedom Ascension Quatre #GD05-100 CGC 10", Matched, 705636, "Normal", "", ""},
		{"2026 Gundam Card Game Phantom Aria R+ 108 #GD04-009 PSA 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2026 Gundam Card Game Freedom Ascension R+ III #GD05-070 PSA 10", Unmatched, 0, "", ReasonNoCard, ""},
	})
}

// Winner words name a Newtype Challenge product only where it is the only
// one of its number: two would leave the prize copy unsaid.
func TestGundamWinnerWordsNameOnlyASolePrizeCopy(t *testing.T) {
	tags := []string{"newtypechallenge"}
	sole := &gundamCard{card: &matcher.Card{Rarity: "legendrare", PromoTypes: tags}, key: "gd1-1"}
	g := &Gundam{byKey: map[string][]*gundamCard{"gd1-1": {sole}}, winnerRarity: "legendrare",
		winnerWords: map[string][]string{"newtypechallenge": {"winner"}}}
	if !g.soleWinner(sole, "newtypechallenge") {
		t.Error("the only Newtype Challenge Legend Rare of its number is not the prize copy")
	}
	g.byKey["gd1-1"] = append(g.byKey["gd1-1"], &gundamCard{card: &matcher.Card{Rarity: "legendrare", PromoTypes: tags}, key: "gd1-1"})
	if g.soleWinner(sole, "newtypechallenge") {
		t.Error("one of two Newtype Challenge products of a number is taken for the prize copy")
	}
}

// A generic resource's subject is accepted only as one unit's or pilot's
// whole name, weak words aside ("Deathscythe" of "Gundam Deathscythe"),
// and never as colour, finish or form words alone, though "Red Gundam" and
// "Gundam NT-1 Full Armor" are units: any other word refuses as on any card.
// Where the stored titles show which subject a number's art depicts
// (data/gundam_words.json, known_subjects), another subject refuses.
func TestGundamASubjectIsAUnitOrPilotsName(t *testing.T) {
	const base = "2026 Gundam Card Game Promo Premium Accessory Set W Resource %s#RP-0%d CGC 10"
	resource := func(subject string, number int) string { return fmt.Sprintf(base, subject, number) }
	cases := []gundamCase{{resource("Duo Maxwell ", 26), Matched, 681972, "Holofoil", "", ""},
		{resource("", 26), Matched, 681972, "Holofoil", "", ""},
		{resource("Gundam Deathscythe ", 27), Matched, 681973, "Holofoil", "", ""},
		{resource("Deathscythe ", 27), Matched, 681973, "Holofoil", "", ""},
		{resource("Quatre Raberba Winner ", 30), Matched, 681977, "Holofoil", "", ""},
		{resource("Sandrock ", 31), Matched, 681978, "Holofoil", "", ""},
		{resource("Chang Wufei ", 32), Matched, 681979, "Holofoil", "", ""},
		{resource("Shenlong ", 33), Matched, 681980, "Holofoil", "", ""},
		{resource("Shenlong Gundam ", 33), Matched, 681980, "Holofoil", "", ""},
		{resource("Wing Gundam ", 25), Matched, 681971, "Holofoil", "", ""},
		{resource("Trowa Barton ", 28), Matched, 681975, "Holofoil", "", ""},
		{resource("Gundam Heavyarms ", 29), Matched, 681976, "Holofoil", "", ""},
		{resource("Heavyarms ", 29), Matched, 681976, "Holofoil", "", ""},
		// A number no stored title settles takes any unit's or pilot's name.
		{resource("Heero Yuy ", 24), Matched, 681970, "Holofoil", "", ""},
		{resource("Wing Gundam ", 24), Matched, 681970, "Holofoil", "", ""},
		// Another subject than the number's own.
		{resource("Heero Yuy ", 26), Ambiguous, 0, "", ReasonUnexplained, ""},
		{resource("Deathscythe ", 26), Ambiguous, 0, "", ReasonUnexplained, ""},
		{resource("Duo Maxwell ", 33), Ambiguous, 0, "", ReasonUnexplained, ""},
		{resource("Heero Yuy ", 25), Ambiguous, 0, "", ReasonUnexplained, ""},
		{resource("Trowa Barton ", 29), Ambiguous, 0, "", ReasonUnexplained, ""},
		{resource("Gundam Heavyarms ", 28), Ambiguous, 0, "", ReasonUnexplained, ""},
		// A weak word alone is no subject, though units' names hold it.
		{resource("Gundam ", 26), Ambiguous, 0, "", ReasonUnexplained, ""}}
	// A colour, finish or form word alone is no subject, and part of a name
	// is none.
	for _, word := range []string{"Gold", "Silver", "Red", "Prototype", "Full Armor", "Rebuild", "Awakened", "Duo", "Maxwell",
		"Lot", "Set of 9", "Complete", "Proxy", "Sample", "Hong Kong", "Taiwan", "Duo Maxwell Gold", "Stamped",
		"Prerelease", "Full Art", "Textured", "Off Center", "Reprint", "Second Edition", "Sleeve", "Playmat",
		"Mobile Suit Gundam SEED", "& Heero", "Gundam"} {
		for _, number := range []int{24, 26} {
			input := resource(word+" ", number)
			got := gundam(t).Match(row(input))
			if got.Status == Matched {
				t.Errorf("%q matched %d: %q is no subject", input, got.ProductID, word)
			}
		}
	}
	checkGundam(t, gundam(t), cases)
}

// A label the title spells only with the card's own name's words ("Pack"
// of "Striker Pack" for "1st Anniversary Event Pack") cannot be told from a
// shorter label, and a card whose products TCGplayer does not sell has no
// product to name.
func TestGundamRefusesWhatOnlyAnUnsoldProductCouldBe(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2026 Gundam Promo 1st Anniversary Event Striker Pack #ST04-012 PSA 10", Ambiguous, 0, "", ReasonVariant, ""},
		{"2025 Gundam Promo Resource #RP-068 PSA 10", Unmatched, 0, "", ReasonNoCard, ""},
		{"2025 Gundam Promo Darkness Finger #GD05-110 PSA 10", Unmatched, 0, "", ReasonNoCard, ""},
	})
}

// The houses' misspellings and word orders are read through the aliases,
// a full number holding one card's name accepts part of that name, and a
// generic resource or base names the subject of its art where its number
// holds one product.
func TestGundamReadsTheHousesFormsOfANameOrLabel(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2026 Gudam Phantom Aria Rare + Suletta Mercury #GD04-085 PSA 10", Matched, 691939, "Holofoil", "", ""},
		{"2026 Gundam Card Game Freedom Ascension LK U+ Version Gaia Gundam MA Mode #GD05-041 CGC 10 GEM", Matched, 707566, "Holofoil", "", ""},
		{"2025 Gundam Card Game Newtype Rising LR+ Duel Gundam #GD01-045 CGC 10 GEM MINT", Matched, 645359, "Holofoil", "", ""},
		{"2026 Gundam Card Game Freedom Ascension R+ Tallgeese Ⅲ #GD05-070 CGC 10 PRISTINE", Matched, 707583, "Holofoil", "", ""},
		{"2026 Gundam Card Game Steel Requiem SP Iron & Blood #ST05-013 CGC 10", Matched, 675732, "Holofoil", "", ""},
		{"2025 Gundam Wings Of Advance C+ Zechs Marquise #ST02-011 PSA 10", Matched, 641494, "Holofoil", "", ""},
		{"2026 Gundam Card Game Promo Premium Accessory Set W Resource Duo Maxwell #RP-026 CGC 10 GEM", Matched, 681972, "Holofoil", "", ""},
		{"2026 Gundam Card Game Premium Accessory Set IBO Mikazuki Augus #ST05-010 CGC 10 GEM MINT", Matched, 698146, "Holofoil", "", ""},
		// Part of a name with digits alone, or only the game's name, names
		// nothing.
		{"2025 Gundam Card Game Newtype Rising LR+ Duel Gundam #045 CGC 10 GEM MINT", Unmatched, 0, "", ReasonNoCard, ""},
		{"2025 Gundam Card Game Newtype Rising LR+ Gundam #GD01-045 CGC 10 GEM MINT", Unmatched, 0, "", ReasonNoCard, ""},
		// The subject is read only where the number holds one product.
		{"2025 Gundam Card Game Newtype Rising C+ Resource Amuro Ray #R-002 CGC 10", Ambiguous, 0, "", ReasonUnexplained, ""},
		// Nor is a placement word a subject.
		{"2025 Gundam Promo Char Zaku II First Combat Participation Card Ex Base #EXBP-004 BGS 10", Ambiguous, 0, "", ReasonUnexplained, ""},
	})
}

// A set dates its cards: a title dated years from the set, or a promo dated
// before its card's set came out, is refused.
func TestGundamReadsTheYear(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2022 Gundam Card Game Steel Requiem LR The-O #GD03-002 CGC 9 MINT", Ambiguous, 0, "", ReasonYear, ""},
		{"2024 Gundam Promo Store Tournament Winner Pack 1 R+ Sayla Mass #GD01-087 BGS 9.5", Ambiguous, 0, "", ReasonYear, ""},
	})
}

// What is not one card of this game, and a copy the catalog does not sell,
// is refused.
func TestGundamRejectsWhatIsNotTheCard(t *testing.T) {
	checkGundam(t, gundam(t), []gundamCase{
		{"2026 Gundam Arsenal Base Promo 4th Anniversary Set XI Gundam #PR-471 CGC 10 PRISTINE", Rejected, 0, "", ReasonNonSetProduct, ""},
		{"2024 Wafer Cards Niformation Gundam Vol. 2 Super Rare Devil Gundam #MG2-14 CGC 10", Rejected, 0, "", ReasonNonSetProduct, ""},
		{"2025 Gundam Newtype Rising LR Gundam #GD01-001 & #GD01-024 PSA 10", Rejected, 0, "", ReasonNonSetProduct, ""},
		{"2025 Gundam Newtype Rising Booster Box Factory Sealed", Rejected, 0, "", ReasonNonSetProduct, ""},
		{"2025 Gundam Newtype Rising LR Gundam #GD01-001 (2 Cards) PSA 10", Rejected, 0, "", ReasonNonSetProduct, ""},
		{"2025 Gundam Newtype Rising LR Gundam #GD01-001 Signed PSA 10", Rejected, 0, "", ReasonVariant, ""},
		{"2025 Gundam Newtype Rising LR Gundam #GD01-001 Error PSA 10", Rejected, 0, "", ReasonVariant, ""},
		{"2025 Gundam Newtype Rising LR Gundam #GD01-001 PSA 9 Altered", Rejected, 0, "", ReasonVariant, ""},
		{"2025 Gundam Card Game Newtype Rising LR+ Alt Art Gundam Aerial Rebuild #GD01-067 CGC AUTH", Rejected, 0, "", ReasonNoGrade, ""},
		{"2025 Gundam Newtype Rising LR Gundam #GD01-001", Rejected, 0, "", ReasonNotGraded, ""},
	})
}

// A name inside another name loses to it: "Gundam Aerial" is not also
// "Gundam".
func TestGundamTheLongerNameWins(t *testing.T) {
	plain := &gundamCard{card: &matcher.Card{Name: "Gundam"}, name: "gundam", key: "st1-1"}
	aerial := &gundamCard{card: &matcher.Card{Name: "Gundam Aerial"}, name: "gundam aerial", key: "st1-1"}
	g := &Gundam{byKey: map[string][]*gundamCard{"st1-1": {plain, aerial}}, prefixes: []string{"st1"}}
	got, _ := g.named("ST1-001", "heroic beginnings gundam aerial")
	if len(got) != 1 || got[0] != aerial {
		t.Errorf("named %v, want Gundam Aerial alone", namesOfGundam(got))
	}
	if got, _ := g.named("ST1-001", "heroic beginnings gundam"); len(got) != 1 || got[0] != plain {
		t.Errorf("named %v, want Gundam alone", namesOfGundam(got))
	}
}

// Part of a name is read only where the number holds one card's name:
// where it held two, a word both share would name either.
func TestGundamPartOfANameNeedsOneNameUnderTheNumber(t *testing.T) {
	alone := &gundamCard{card: &matcher.Card{Name: "Duel Gundam (Assault Shroud)"}, name: "duel gundam assault shroud", key: "gd1-45"}
	g := &Gundam{byKey: map[string][]*gundamCard{"gd1-45": {alone}}, prefixes: []string{"gd1"}, weakNames: map[string]bool{"gundam": true}}
	if got, partly := g.named("GD1-045", "newtype rising lr plus duel gundam"); len(got) != 1 || !partly {
		t.Errorf("named %v (partly %v), want Duel Gundam (Assault Shroud) by part of its name", namesOfGundam(got), partly)
	}
	g.byDigits = map[string][]*gundamCard{"45": {alone}}
	if got, _ := g.named("045", "newtype rising lr plus duel gundam"); len(got) != 0 {
		t.Errorf("named %v, want none: digits alone never name a card by part of its name", namesOfGundam(got))
	}
	other := &gundamCard{card: &matcher.Card{Name: "Duel Gundam (Other)"}, name: "duel gundam other", key: "gd1-45"}
	g.byKey["gd1-45"] = append(g.byKey["gd1-45"], other)
	if got, _ := g.named("GD1-045", "newtype rising lr plus duel gundam"); len(got) != 0 {
		t.Errorf("named %v, want none: the number holds two names", namesOfGundam(got))
	}
}

// namesOfGundam answers the names of the products given, for a message.
func namesOfGundam(cards []*gundamCard) []string {
	var out []string
	for _, card := range cards {
		out = append(out, card.name)
	}
	return out
}

// A reject or oddity phrase inside a card's own name does not reject: the
// names that hold one are taken out of the title before they are read.
func TestGundamAWordInACardsNameDoesNotReject(t *testing.T) {
	names := []string{"that one looks a lot stronger", "core booster", "god of war ghingnham"}
	held := namesHolding(names, []string{"lot", "error"})
	if !slices.Equal(held, []string{"that one looks a lot stronger"}) {
		t.Fatalf("names holding a reject phrase = %v", held)
	}
	g := &Gundam{rejects: []string{"lot"}, rejectNames: held}
	if title := "steel requiem that one looks a lot stronger"; g.notACard(title, g.screened(title)) {
		t.Error("a reject word inside the card's name rejected the title")
	}
	if title := "steel requiem lot"; !g.notACard(title, g.screened(title)) {
		t.Error("a reject word outside every name did not reject")
	}
}

// A rarity the data names is the catalog's.
func TestGundamRaritiesAreTheCatalogs(t *testing.T) {
	g := gundam(t)
	for _, rarity := range slices.Concat(slices.Collect(maps.Values(g.rarities)), slices.Collect(maps.Keys(g.altArtRarities))) {
		if !slices.Contains(g.backend.Rarities, rarity) {
			t.Errorf("rarity %q is not the catalog's", rarity)
		}
	}
}

// A printing the site's own call resolves to another printing, or to none,
// is not stored.
func TestGundamStoresOnlyWhatTheSiteResolves(t *testing.T) {
	g := gundam(t)
	at := slices.IndexFunc(g.byKey["gd01-25"], func(c *gundamCard) bool { return c.product == 645367 })
	if at < 0 {
		t.Fatal("GD01-025's LR+ is not indexed")
	}
	chosen := *g.byKey["gd01-25"][at]
	if got := g.printed(Verdict{}, &chosen, ""); got.Status != Matched {
		t.Fatalf("the product itself ends %s %s", got.Status, got.Reason)
	}
	card := *chosen.card
	card.FoilUUIDs = maps.Clone(card.FoilUUIDs)
	for slug := range card.FoilUUIDs {
		card.FoilUUIDs[slug] = "another printing"
	}
	chosen.card = &card
	got := g.printed(Verdict{}, &chosen, "")
	if got.Status != Ambiguous || got.Reason != ReasonPrinting {
		t.Errorf("got %s %s %d, want ambiguous printing", got.Status, got.Reason, got.ProductID)
	}
}

// Every distinct stored title ends as the golden table says: the matched
// ones each checked against the catalog entry, and the refusals.
func TestGundamGolden(t *testing.T) {
	g := gundam(t)
	file, err := os.Open("testdata/gundam_golden.tsv")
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
		golden := row(title)
		golden.Grader, golden.Number = fields[5], fields[7]
		golden.Grade, _ = strconv.ParseFloat(fields[6], 64)
		golden.Year, _ = strconv.Atoi(fields[8])
		t.Run(title, func(t *testing.T) {
			got := g.Match(golden)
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
