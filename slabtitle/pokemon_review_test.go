package slabtitle

import (
	"slices"
	"testing"
)

// verdictAs is one title and the verdict it must end with.
type verdictAs struct {
	title      string
	status     Status
	reason     string
	product    int64
	printing   string
	candidates []int64
}

// expectVerdicts checks each title's status, reason, product, printing and,
// where given, candidates.
func expectVerdicts(t *testing.T, p *Pokemon, cases []verdictAs) {
	t.Helper()
	for _, tt := range cases {
		got := p.Match(row(tt.title))
		if got.Status != tt.status || got.Reason != tt.reason || got.ProductID != tt.product || got.Printing != tt.printing ||
			(tt.candidates != nil && !slices.Equal(got.Candidates, tt.candidates)) {
			t.Errorf("%q: got %s %q %d %q %v, want %s %q %d %q %v", tt.title,
				got.Status, got.Reason, got.ProductID, got.Printing, got.Candidates,
				tt.status, tt.reason, tt.product, tt.printing, tt.candidates)
		}
	}
}

// The titles below are the review's probes of the pokemon-3 rules.

func TestPokemonLeavesAVariantTheTitleOnlyHintsAt(t *testing.T) {
	// A word that hints at a copy sold apart (Pokemon Center, cosmos) without
	// the phrase that names it leaves the copies undecided: never the plain.
	charmander, riolu, dondozo := []int64{512035, 512036}, []int64{656260, 656262}, []int64{491187, 653800}
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2023 Pokemon SV Promo Obsidian Flames Pokemon Center Elite Trainer Box Charmander #44 PSA 10", Ambiguous, ReasonSeveralCards, 0, "", charmander},
		{"2023 Pokemon SV Promo Obsidian Flames Center Stamp Charmander #44 PSA 10", Rejected, ReasonVariant, 0, "", nil},
		{"2023 Pokemon SV Promo Obsidian Flames Center Elite Trainer Box Charmander #44 PSA 10", Ambiguous, ReasonSeveralCards, 0, "", charmander},
		{"2023 Pokemon Scarlet & Violet Black Star Promo #044 Charmander Pokemon Center - PSA GEM MT 10", Ambiguous, ReasonSeveralCards, 0, "", charmander},
		{"2025 Pokemon Mega Evolution Promo Center Elite Trainer Box Riolu #10 PSA 10", Ambiguous, ReasonSeveralCards, 0, "", riolu},
		{"2023 Pokemon SV Promo 3-Pack Blister Cosmos Dondozo #12 PSA 10", Ambiguous, ReasonSeveralCards, 0, "", dondozo},
		{"2023 Pokemon SV Promo Cosmos Foil Dondozo #12 PSA 10", Ambiguous, ReasonSeveralCards, 0, "", dondozo},
		// The full phrase still names the copy, and no hint leaves the plain.
		{"2023 Pokemon SV Promo Cosmos Holo Dondozo #12 PSA 10", Matched, "", 653800, "Holofoil", nil},
		{"2023 Pokemon SV Promo Dondozo #12 PSA 10", Matched, "", 491187, "Holofoil", nil},
		{"2003 Pokemon Best of Game Promos Reverse Holo #1 Electabuzz Winners - PSA GEM MT 10", Matched, "", 167078, "Reverse Holofoil", nil},
	})
}

func TestPokemonReadsAPromoNumberInTheSetItsLettersBelongTo(t *testing.T) {
	// SM01, BW01 and SWSH001 are also First Partner Pack numbers; the letters
	// are SM Promos', Black and White Promos' and SWSH Promos'.
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2017 Pokemon Sun & Moon Black Star Promo #SM01 Rowlet - PSA GEM MT 10", Matched, "", 126031, "Holofoil", nil},
		{"2011 Pokemon Black & White Black Star Promo #BW01 Snivy - PSA GEM MT 10", Matched, "", 89377, "Holofoil", nil},
		{"2020 Pokemon Sword & Shield Black Star Promo #SWSH001 Grookey - PSA GEM MT 10", Matched, "", 200300, "Holofoil", nil},
		{"2017 Pokemon Sun & Moon Black Star Promo Holo Rowlet #1 PSA 10", Matched, "", 126031, "Holofoil", nil},
	})
}

func TestPokemonLeavesAPromoNumberTwoPromoSetsHold(t *testing.T) {
	// SM Promos and First Partner Pack both number a Rowlet SM01; Diamond and
	// Pearl Promos and Countdown Calendar Promos both number a Pikachu DP16.
	// A title that names neither set in the catalog's words has not said
	// which, whichever set owns the letters.
	rowlet, pikachu := []int64{126031, 231465}, []int64{88089, 153100}
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2008 Pokemon Countdown Calendar Promo Holo #DP16 Pikachu - PSA GEM MT 10", Ambiguous, ReasonSeveralCards, 0, "", pikachu},
		{"2008 Pokemon Diamond & Pearl Countdown Calendar Black Star Promo Holo Pikachu #DP16 PSA 10 GEM MINT", Ambiguous, ReasonSeveralCards, 0, "", pikachu},
		{"2021 Pokemon Celebrations First Partner Promo #SM01 Rowlet - PSA GEM MT 10", Ambiguous, ReasonSeveralCards, 0, "", rowlet},
		{"2017 Pokemon Sun & Moon Premium Box Black Star Promo #SM01 Rowlet - PSA GEM MT 10", Ambiguous, ReasonSeveralCards, 0, "", rowlet},
		// A number only the owner holds is still read by its letters.
		{"2017 Pokemon Sun & Moon Charizard GX Premium Collection Black Star Promo Holo #SM60 Charizard GX - PSA GEM MT 10", Matched, "", 148151, "Holofoil", nil},
	})
}

func TestPokemonRejectsAStampedPromoCopy(t *testing.T) {
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2023 Pokemon SV Promo Obsidian Flames ETB Stamp Charmander #44 PSA 10", Rejected, ReasonVariant, 0, "", nil},
		{"2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 W Stamp PSA 9 MINT", Rejected, ReasonVariant, 0, "", nil},
		// Stamp in the name of the card the number names is the card.
		{"2024 Pokemon Scarlet & Violet Twilight Masquerade Unfair Stamp #165 PSA 10 GEM MINT", Matched, "", 550209, "Holofoil", nil},
	})
}

func TestPokemonLeavesAVariantTheTitleSpellsAnotherWay(t *testing.T) {
	charmander := []int64{512035, 512036}
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2023 Pokemon SV Promo Obsidian Flames PC ETB Charmander #44 PSA 10", Ambiguous, ReasonSeveralCards, 0, "", charmander},
		{"2023 Pokemon SV Promo Obsidian Flames PokemonCenter ETB Charmander #44 PSA 10", Ambiguous, ReasonSeveralCards, 0, "", charmander},
		{"2023 Pokemon SV Promo Obsidian Flames Pokemon Centre Elite Trainer Box Charmander #44 PSA 10", Ambiguous, ReasonSeveralCards, 0, "", charmander},
		{"2023 Pokemon SV Promo Cosmo Holo Dondozo #12 PSA 10", Ambiguous, ReasonSeveralCards, 0, "", []int64{491187, 653800}},
	})
}

func TestPokemonReadsAnEralessBlackStarPromoOnlyAsWizardsOrNintendo(t *testing.T) {
	// e-Reader Sample Cards #016 is a Pikachu begun before 2008; it is not
	// what a bare "Black Star Promo" means.
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2008 Pokemon Black Star Promo Pikachu #16 PSA 10", Rejected, ReasonNoSetOverlap, 0, "", nil},
		{"2006 Pokemon EX Black Star Promo Collector's Tin Holo Groudon EX #38 CGC 10 GEM MINT", Matched, "", 85931, "Holofoil", nil},
	})
}

func TestPokemonExcusesAVariantWordOnlyInTheNumberedCardsName(t *testing.T) {
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2019 Pokemon Sun & Moon Promo League Staff Holo Pikachu #SM162 PSA 10", Rejected, ReasonVariant, 0, "", nil},
		{"2025 Pokemon Mega Evolution Promo League Staff Lunatone #4 PSA 10", Rejected, ReasonVariant, 0, "", nil},
		{"2000 Pokemon Black Star Promo Computer Error Holo Pikachu #1 PSA 9 MINT", Rejected, ReasonVariant, 0, "", nil},
		{"2000 Pokemon Wizards of the Coast Black Star Promo #16 Computer Error PSA 9 MINT", Matched, "", 84414, "Normal", nil},
		{"2020 Pokemon Sword & Shield Vivid Voltage League Staff #153 PSA 10 GEM MINT", Ambiguous, ReasonPrinting, 0,
			"", []int64{226507}},
		{"2019 Pokemon Sun & Moon Unified Minds Reset Stamp Reverse Holo #206 PSA 10 GEM MINT", Matched, "", 195263, "Reverse Holofoil", nil},
	})
}

func TestPokemonDoesNotGiveASoleVariantCopyToATitleThatDoesNotNameIt(t *testing.T) {
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2003 Pokemon Best Of Game Promo Reverse Holo Rocket's Mewtwo #8 PSA 9 MINT", Ambiguous, ReasonVariant, 0, "", []int64{167080}},
		{"2019 Pokemon Sun & Moon Unbroken Bonds Single-Pack Blister Black Star Promo Holo #SM184 Eevee - PSA GEM MT 10", Ambiguous, ReasonVariant, 0, "", []int64{609698}},
		{"2003 Pokemon Best Of Game Promo Winner Reverse Holo Rocket's Mewtwo #8 PSA 9 MINT", Matched, "", 167080, "Reverse Holofoil", nil},
	})
}

func TestPokemonTakesAReverseHoloForAHolofoilOnlyInABallPattern(t *testing.T) {
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2025 Pokemon Mega Evolution Promo Reverse Holo Ceruledge #14 PSA 10", Ambiguous, ReasonSeveralCards, 0, "", []int64{663187, 663188}},
		{"2023 Pokemon SV Promo Obsidian Flames Center ETB Reverse Holo Charmander #44 PSA 10", Ambiguous, ReasonPrinting, 0, "", []int64{512036}},
		{"2025 Pokemon Scarlet & Violet Prismatic Evolutions Poke Ball Reverse Holo Leafeon #5 CGC 9 MINT", Matched, "", 610540, "Holofoil", nil},
	})
}

func TestPokemonDoesNotCallASingleTrophyCardANonSetProduct(t *testing.T) {
	expectVerdicts(t, pokemon(t), []verdictAs{
		{"2016 Pokemon World Championships No. 1 Trainer Trophy Pikachu - PSA MINT 9", Unmatched, ReasonNoCard, 0, "", nil},
		{"2004-05 Pokemon TCG National Championships 3rd Place Light-Up Trophy - 12\" - Featuring Charizard - Includes AAA Batteries", Rejected, ReasonNonSetProduct, 0, "", nil},
	})
}

func TestReadBodyAppliesAnAliasThatWritesMoreOnlyWhereItIsNotWritten(t *testing.T) {
	p := pokemon(t)
	for raw, want := range map[string]string{
		"Rocket 1st Edition Holo Dark Charizard":      "team rocket 1st edition holo dark charizard",
		"Team Rocket 1st Edition Holo Dark Charizard": "team rocket 1st edition holo dark charizard",
		"EX Team Rocket Returns Holo Mudkip":          "ex team rocket returns holo mudkip",
		"EX Team Rocket Reverse Holo Dark Tyranitar":  "ex team rocket returns reverse holo dark tyranitar",
		"Expedition Base Set Reverse Holo Haunter":    "expedition reverse holo haunter",
		"Sword & Shield Promo Cards Holo Pikachu":     "sword and shield promo cards holo pikachu",
	} {
		got, seamed := p.readBody(raw, "", false)
		if got != want || seamed != want {
			t.Errorf("readBody(%q) = %q, %q, want %q", raw, got, seamed, want)
		}
	}
}
