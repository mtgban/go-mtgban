package slabtitle

import (
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// The houses do not write "Cosmos" on a promo the catalog sells only as its
// Cosmos Holo copy: the Scarlet & Violet Promo Squirtle #048 (517273), Eevee
// #200 (637077) and Flareon #167 (611826), the Mega Evolution Promo Charmeleon
// #079 (694693), Alolan Exeggutor #094 (713262, also 30th Celebration) and
// Drifloon #005 (656255), one Holofoil printing each. Each is the one product
// of its set and number, sold only in a foil printing, and no other numbered
// product of any set has its name and number, so there is no other copy the
// title could mean. Every title below is a real Fanatics Collect or Alt title
// with the number and year the house stated, unless its comment says it is
// written for the test.

func TestPokemonReadsASoleFinishVariantTheTitleDoesNotName(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct {
		title, number string
		year          int
		product       int64
	}{
		{"2023 Pokemon Scarlet & Violet Promo 151 Poster Collection Holo Squirtle #48 CGC 9 MINT", "048", 2023, 517273},
		{"2025 Pokemon Scarlet & Violet Promo Destined Rivals 1 Pack Blister Eevee #200 CGC 9 MINT", "200", 2025, 637077},
		{"2026 Pokemon Mega Evolution Promo Chaos Rising 3-Pack Blister Charmeleon #79 CGC 10 GEM MINT", "079", 2026,
			694693},
		{"2026 Pokemon 30th Celebration Promo Tech Sticker Alolan Exeggutor #94 CGC 10 PRISTINE", "094", 2026, 713262},
		{"2025 Pokemon Mega Evolution Black Star Promo 1 Pack Blister Drifloon #5 CGC 9 MINT", "005", 2025, 656255},
		// The grade written for the test.
		{"2025 Pokemon Scarlet and Violet Black Star Promo Prismatic Evolutions Poster Collection Flareon #167 PSA 10",
			"167", 2025, 611826},
	} {
		got := p.Match(stated(tt.title, tt.number, tt.year))
		if got.Status != Matched || got.ProductID != tt.product || got.Printing != finishHolofoil {
			t.Errorf("%q: got %s %d %q (%s %v), want matched %d Holofoil", tt.title, got.Status, got.ProductID,
				got.Printing, got.Reason, got.Candidates, tt.product)
		}
	}
	// Eevee SM184 of the SM Promos is sold only as its Cosmos Holo copy.
	expectVerdicts(t, p, []verdictAs{
		{"2019 Pokemon Sun & Moon Unbroken Bonds Single-Pack Blister Black Star Promo Holo #SM184 Eevee - PSA GEM MT 10",
			Matched, "", 609698, finishHolofoil, nil},
	})
}

func TestPokemonReadsTheFinishATitleNamesOnASoleFinishVariant(t *testing.T) {
	// A title naming the Cosmos Holo finish in a house's spelling fares as
	// the title naming none. Written for the test.
	p := pokemon(t)
	const poster = "2023 Pokemon Scarlet & Violet Promo 151 Poster Collection "
	for _, words := range []string{"", "Holo", "Cosmos Holo", "Cosmos", "Cosmo Holo", "Cosmos Holofoil"} {
		title := strings.Join(strings.Fields(poster+words+" Squirtle #48 CGC 9 MINT"), " ")
		got := p.Match(stated(title, "048", 2023))
		if got.Status != Matched || got.ProductID != 517273 || got.Printing != finishHolofoil {
			t.Errorf("%q: got %s %d %q (%s %v), want matched 517273 Holofoil", title, got.Status, got.ProductID,
				got.Printing, got.Reason, got.Candidates)
		}
	}
}

func TestPokemonKeepsAFinishVariantOffASeriesTheTitleNamesUnmatched(t *testing.T) {
	// A title naming a promo set series (PromoSetSeries), by its bare wording
	// or with its series number, is no card's outside the series' numbers:
	// the First Partner Illustration cards are #037 to #063 (Chikorita #046),
	// so the Cosmos Holo #069, #079 and #094 are not the title's. Written for
	// the test.
	p := pokemon(t)
	for _, tt := range []struct {
		title, number string
		year          int
		product       int64
	}{
		{"2025 Pokemon Mega Evolution Promo First Partner Illustration Collection Chikorita #69 PSA 10", "069", 2025,
			686342},
		{"2025 Pokemon Mega Evolution Promo First Partner Illustration Charmeleon #79 PSA 10", "079", 2025, 694693},
		{"2025 Pokemon Mega Evolution Promo First Partner Illustration S2 Charmeleon #79 PSA 10", "079", 2025, 694693},
		{"2026 Pokemon 30th Celebration Promo First Partner Illustration Alolan Exeggutor #94 PSA 10", "094", 2026,
			713262},
	} {
		got := p.Match(stated(tt.title, tt.number, tt.year))
		if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, []int64{tt.product}) {
			t.Errorf("%q: got %s %s %d %v, want ambiguous variant [%d]", tt.title, got.Status, got.Reason,
				got.ProductID, got.Candidates, tt.product)
		}
	}
}

func TestPokemonRefusesACardOffTheSeriesFamilyATitleNames(t *testing.T) {
	// A title naming the First Partner Illustration family, with or without
	// a series number, names one of #037 to #063: a card outside them that
	// the Cosmos Holo the title names would otherwise match is a second
	// number (number_mismatch). Written for the test.
	p := pokemon(t)
	for _, title := range []string{
		"2025 Pokemon Mega Evolution Promo First Partner Illustration Cosmos Holo Charmeleon #79 PSA 10",
		"2025 Pokemon Mega Evolution Promo First Partner Illustration S2 Cosmos Holo Charmeleon #79 PSA 10",
	} {
		got := p.Match(stated(title, "079", 2025))
		if got.Status != Ambiguous || got.Reason != ReasonNumberMismatch || !slices.Equal(got.Candidates, []int64{694693}) {
			t.Errorf("%q: got %s %s %d %v, want ambiguous number_mismatch [694693]", title, got.Status, got.Reason,
				got.ProductID, got.Candidates)
		}
	}
	// Nor is a card of another set the family's: Psyduck #7 is no First
	// Partner Illustration card.
	got := p.Match(row("2025 Pokemon Mega Evolution Promo First Partner Illustration Psyduck #7 PSA 10"))
	if got.Status != Ambiguous || got.Reason != ReasonNumberMismatch || !slices.Equal(got.Candidates, []int64{656257}) {
		t.Errorf("Psyduck #7: got %s %s %d %v, want ambiguous number_mismatch [656257]", got.Status, got.Reason,
			got.ProductID, got.Candidates)
	}
	// The card the family numbers keeps its match.
	got = p.Match(row("2026 Pokemon Mega Evolution Promo First Partner Illustration Bulbasaur #37 PSA 10"))
	if got.Status != Matched || got.ProductID != 684461 {
		t.Errorf("Bulbasaur #37: got %s %s %d, want matched 684461", got.Status, got.Reason, got.ProductID)
	}
}

func TestPokemonKeepsAFinishVariantSoldNonFoilUnmatched(t *testing.T) {
	// Porygon2 #138 of the Scarlet & Violet Promos carries Cosmos Holo but is
	// sold only as Normal: a title naming no finish is not read as that copy.
	// Written for the test.
	p := pokemon(t)
	for _, tt := range []struct {
		title  string
		reason string
	}{
		{"2023 Pokemon Scarlet & Violet Promo Porygon2 #138 PSA 10", ReasonVariant},
		{"2023 Pokemon Scarlet & Violet Promo Holo Porygon2 #138 PSA 10", ReasonPrinting},
	} {
		got := p.Match(stated(tt.title, "138", 2023))
		if got.Status != Ambiguous || got.Reason != tt.reason || !slices.Equal(got.Candidates, []int64{585577}) {
			t.Errorf("%q: got %s %s %d %v, want ambiguous %s [585577]", tt.title, got.Status, got.Reason,
				got.ProductID, got.Candidates, tt.reason)
		}
	}
}

func TestPokemonKeepsAFinishVariantWithATwinUnmatched(t *testing.T) {
	// A Cosmos Holo promo with a product of its name and number in another set
	// may be the card the title means only by its set: Bulbasaur #046 of the
	// Scarlet & Violet Promos beside EX Crystal Guardians' #46, the SM Promos'
	// Regice #28, Regirock #53 and Registeel #68 beside Crimson Invasion's and
	// the League cards', and the Alternate Art Promos' Oshawott #027 beside Black
	// & White's #27 and a League card. The first is real; the others are written
	// for the test.
	p := pokemon(t)
	for _, tt := range []struct {
		title, number string
		year          int
		product       int64
	}{
		{"2023 Pokemon Scarlet & Violet Promo 151 Poster Collection Bulbasaur #46 CGC 9 MINT", "046", 2023, 517271},
		{"2018 Pokemon Sun & Moon Black Star Promo Regice #28 PSA 10", "28", 2018, 253402},
		{"2018 Pokemon SM Promos Regirock #53 PSA 10", "53", 2018, 253403},
		{"2018 Pokemon Sun & Moon Promo Registeel #68 PSA 10", "68", 2018, 253401},
		{"2014 Pokemon Alternate Art Promos Oshawott #27 PSA 10", "027", 2014, 211603},
	} {
		got := p.Match(stated(tt.title, tt.number, tt.year))
		if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, []int64{tt.product}) {
			t.Errorf("%q: got %s %s %d %v, want ambiguous variant [%d]", tt.title, got.Status, got.Reason,
				got.ProductID, got.Candidates, tt.product)
		}
	}
}

func TestPokemonKeepsAFinishVariantATitleContradictsUnmatched(t *testing.T) {
	// A title naming another finish, or another variant's words, is not the
	// sole Cosmos Holo copy. Written for the test.
	p := pokemon(t)
	const poster = "2023 Pokemon Scarlet & Violet Promo 151 Poster Collection "
	for _, tt := range []struct {
		words  string
		status Status
		reason string
	}{
		{"Reverse Holo", Ambiguous, ReasonPrinting},
		{"Non-Holo", Ambiguous, ReasonPrinting},
		{"Cracked Ice Holo", Ambiguous, ReasonVariant},
		{"Target", Ambiguous, ReasonVariant},
		{"Staff", Rejected, ReasonVariant},
	} {
		title := poster + tt.words + " Squirtle #48 CGC 9 MINT"
		got := p.Match(stated(title, "048", 2023))
		if got.Status != tt.status || got.Reason != tt.reason {
			t.Errorf("%q: got %s %s %d %v, want %s %s", title, got.Status, got.Reason, got.ProductID, got.Candidates,
				tt.status, tt.reason)
		}
	}
}

func TestPokemonFinishVariantsAreReadAgainstTheCatalog(t *testing.T) {
	// A finish variant must be a variant the data names words for; one no card
	// carries is reported and not read, and the sole copy is refused again.
	_, _, err := readFinishVariants(map[string][]string{"cosmosholo": nil, "nosuchvariant": nil},
		map[string][]string{"cosmosholo": {"cosmos holo"}})
	if err == nil || !strings.Contains(err.Error(), "nosuchvariant") {
		t.Errorf("a finish variant with no words: error %v, want one naming it", err)
	}
	p := pokemonWithCards(t, func(_ *matcher.Set, cards []matcher.Card) []matcher.Card {
		for i := range cards {
			cards[i].PromoTypes = slices.DeleteFunc(slices.Clone(cards[i].PromoTypes), func(promoType string) bool {
				return promoType == "cosmosholo"
			})
		}
		return cards
	})
	problems := p.CatalogProblems()
	if len(problems) != 1 || !strings.Contains(problems[0], "house_finish_variants") {
		t.Errorf("no Cosmos Holo card: problems %q, want one naming house_finish_variants", problems)
	}
	if len(p.finishVariants) != 0 {
		t.Errorf("no Cosmos Holo card: finish variants %v still read", p.finishVariants)
	}
}
