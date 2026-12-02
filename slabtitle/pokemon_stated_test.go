package slabtitle

import (
	"slices"
	"strconv"
	"testing"
)

// stated is a row whose house states a collector number and a print year
// beside its title, as a live lot does.
func stated(title, number string, year int) Row {
	r := row(title)
	r.Kind, r.Number, r.Year = "lot", number, year
	return r
}

// Cards of the Pokemon datastore the rows below name:
//   - Legendary Collection Reverse Holo Slowpoke #93 is 89324; the set came out in 2002.
//   - Astral Radiance Starmie V is 272230 at #30 and 272418 at #166 (its full art).
//   - XY Promos Pikachu EX is 123454 at XY174 and 108614 at XY84.
//   - Sword & Shield Promos Mewtwo V is 270718 at SWSH223, and Charizard V is 223754 at SWSH050.
//   - Scarlet & Violet 151 Charizard ex is 517045 at #199, and its Bulbasaur 502552 at #1; Mega
//     Evolution's Bulbasaur is 654340 at #1.
const (
	slowpoke      = "2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5 GEM MINT"
	noNumber      = "2002 Pokemon Legendary Collection Reverse Holo Slowpoke CGC 9.5 GEM MINT"
	noYear        = "Pokemon Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5 GEM MINT"
	starmie30     = "2022 Pokemon Sword & Shield Astral Radiance Starmie V #30 PSA 9 MINT"
	starmieBare30 = "2022 Pokemon Sword & Shield Astral Radiance Starmie V 30 PSA 9 MINT"
	pikachu174    = "2016 Pokemon XY Black Star Promo Battle Heart Tins Pikachu EX #XY174 PSA 10 GEM MINT"
	pikachuBare   = "2016 Pokemon XY Black Star Promo Battle Heart Tins Pikachu EX XY174 PSA 10 GEM MINT"
	mewtwo223     = "2022 Pokemon Sword & Shield Promo GO Battle Deck Mewtwo V #SWSH223 CGC 10 PRISTINE"
)

func TestPokemonReadsTheHousesStatedNumberAndYear(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct {
		name       string
		row        Row
		status     Status
		product    int64
		reason     string
		candidates []int64
	}{
		// A stated number that agrees with the title's once both are spelled alike.
		{"agrees with leading zeros", stated(slowpoke, "093", 0), Matched, 89324, "", nil},
		{"agrees with a total", stated(slowpoke, "093/110", 0), Matched, 89324, "", nil},
		{"agrees written with a hash", stated(slowpoke, "#93", 0), Matched, 89324, "", nil},
		{"agrees without the promo prefix", stated(pikachu174, "174", 0), Matched, 123454, "", nil},
		{"agrees with the promo prefix", stated(mewtwo223, "SWSH223", 0), Matched, 270718, "", nil},
		// Two of the house's own fields disagreeing, each naming a card: neither is taken.
		{"contradicts: a regular V and its full art", stated(starmie30, "166", 0),
			Ambiguous, 0, ReasonNumberMismatch, []int64{272230, 272418}},
		{"contradicts: two promos of one Pokemon", stated(pikachu174, "XY84", 0),
			Ambiguous, 0, ReasonNumberMismatch, []int64{108614, 123454}},
		// The title's #93 names Slowpoke and the stated 999 names nothing: a
		// title number that names a card is never set aside, so the two disagree.
		{"contradicts and fits no card", stated(slowpoke, "999", 0),
			Ambiguous, 0, ReasonNumberMismatch, []int64{89324}},
		// The title's #39 names no card, so the stated number is read alone.
		{"title's number names no card", stated(
			"2002 Pokemon Legendary Collection Reverse Holo Slowpoke #39 CGC 9.5 GEM MINT", "093", 0),
			Matched, 89324, "", nil},
		// A title with no number takes the stated one, and every gate still applies.
		{"supplies a missing number", stated(noNumber, "093", 0), Matched, 89324, "", nil},
		{"no number, none stated", stated(noNumber, "", 0), Unmatched, 0, ReasonNoCard, nil},
		{"supplied, but no set named", stated(
			"2002 Pokemon Some Other Thing Slowpoke PSA 9 MINT", "93", 0), Rejected, 0, ReasonNoSetOverlap, nil},
		{"supplied, but words left over", stated(
			"2002 Pokemon Legendary Collection Reverse Holo Slowpoke Winner PSA 9 MINT", "93", 0),
			Ambiguous, 0, ReasonUnexplained, []int64{89324}},
		// A number in a set's name is not a card number the title carries.
		{"supplied beside a set named by a number", stated(
			"2023 Pokemon Scarlet & Violet 151 Gold Rare Mew EX PSA 10 GEM MINT", "205", 0), Matched, 517051, "", nil},
		// The bare number is a word the card does not explain, whichever number
		// is read, a promo's as a set card's: the numbers are not what stands
		// between the row and a match, so the leftover words are the reason
		// given.
		{"bare promo number disagrees", stated(pikachuBare, "XY84", 0),
			Ambiguous, 0, ReasonUnexplained, []int64{108614, 123454}},
		{"bare promo number agrees", stated(pikachuBare, "XY174", 0), Ambiguous, 0, ReasonUnexplained, []int64{123454}},
		{"bare set number disagrees", stated(starmieBare30, "166", 0),
			Ambiguous, 0, ReasonUnexplained, []int64{272230, 272418}},
		{"bare set number agrees", stated(starmieBare30, "30", 0),
			Ambiguous, 0, ReasonUnexplained, []int64{272230}},
		{"disagrees, words left over either way", stated(
			"2022 Pokemon Sword & Shield Astral Radiance Starmie V Winner #30 PSA 9 MINT", "166", 0),
			Ambiguous, 0, ReasonUnexplained, []int64{272230, 272418}},
		// Words with a digit in them that are not a collector number: no
		// disagreement, though a year or a number written apart is still a word
		// the card does not explain.
		{"a year that does not open the title", stated(
			"Pokemon 2016 XY Black Star Promo Pikachu EX PSA 10 GEM MINT", "XY174", 0),
			Ambiguous, 0, ReasonUnexplained, []int64{123454}},
		{"a year that is the stated one", stated(
			"2016 Pokemon XY Black Star Promo Pikachu EX 2016 PSA 10 GEM MINT", "XY174", 2016),
			Ambiguous, 0, ReasonUnexplained, []int64{123454}},
		{"a year beside another opening year", stated(
			"2016 Pokemon XY Black Star Promo Pikachu EX 2019 PSA 10 GEM MINT", "XY174", 0),
			Ambiguous, 0, ReasonNumberMismatch, []int64{123454}},
		// A bare "151" names no set, Scarlet & Violet 151 included: it is a number
		// the stated 199 disagrees with, and the row is not matched.
		{"a bare 151 beside a stated number", stated(
			"Pokemon 151 Charizard ex PSA 10 GEM MINT", "199", 0), Ambiguous, 0, ReasonNumberMismatch, nil},
		{"a promo number written with a space", stated(
			"2020 Pokemon SWSH Black Star Promo Charizard V SWSH 050 PSA 10 GEM MINT", "SWSH050", 0),
			Ambiguous, 0, ReasonUnexplained, []int64{223754}},
		{"a store's pack wording", stated(
			"2016 Pokemon XY Black Star Promo 2-Pack Blister Pikachu EX PSA 10 GEM MINT", "XY174", 0),
			Matched, 123454, "", nil},
		{"a genuinely different bare number", stated(
			"2016 Pokemon XY Black Star Promo Pikachu EX 84 PSA 10 GEM MINT", "XY174", 0),
			Ambiguous, 0, ReasonUnexplained, []int64{108614, 123454}},
		// A stated number the matcher cannot read is ignored, never a reason to refuse.
		{"unreadable: N/A", stated(slowpoke, "N/A", 0), Matched, 89324, "", nil},
		{"unreadable: words", stated(slowpoke, "No. 93", 0), Matched, 89324, "", nil},
		{"unreadable: a dash", stated(slowpoke, "-", 0), Matched, 89324, "", nil},
		{"unreadable: blank", stated(slowpoke, "  ", 0), Matched, 89324, "", nil},
		// A stated year decides the near-year rule, both ways.
		{"year stated, none titled, near", stated(noYear, "", 2001), Matched, 89324, "", nil},
		{"year stated, none titled, far", stated(noYear, "", 2020), Ambiguous, 0, ReasonYear, []int64{89324}},
		{"stated year over a far title year", stated(
			"2020 Pokemon Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5 GEM MINT", "", 2002),
			Matched, 89324, "", nil},
		{"stated year over a near title year", stated(slowpoke, "", 2020), Ambiguous, 0, ReasonYear, []int64{89324}},
		{"unreadable year is ignored", stated(slowpoke, "", 20), Matched, 89324, "", nil},
		// Neither field loosens a gate the title already fails.
		{"language", stated(
			"2002 Pokemon Japanese Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5", "93", 2002),
			Rejected, 0, ReasonLanguage, nil},
		{"two products", stated("1999 Pokemon Base Set Holo Charizard #4 PSA 8 NM-MT", "004", 1999),
			Ambiguous, 0, ReasonSeveralCards, []int64{42382, 657516}},
		{"not graded", stated("2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93", "93", 2002),
			Rejected, 0, ReasonNotGraded, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := p.Match(tt.row)
			candidates := slices.Clone(got.Candidates)
			slices.Sort(candidates)
			if got.Status != tt.status || got.Reason != tt.reason || got.ProductID != tt.product ||
				!slices.Equal(candidates, tt.candidates) {
				t.Errorf("got %s %d %q %v, want %s %d %q %v",
					got.Status, got.ProductID, got.Reason, candidates, tt.status, tt.product, tt.reason, tt.candidates)
			}
		})
	}
}

func TestPokemonMatchesTheSameCardWithOrWithoutTheStatedFields(t *testing.T) {
	p := pokemon(t)
	plain, withStated := p.Match(row(slowpoke)), p.Match(stated(slowpoke, "093", 2002))
	if plain.Status != Matched || withStated.Status != Matched ||
		plain.ProductID != withStated.ProductID || plain.Printing != withStated.Printing || plain.CardID != withStated.CardID {
		t.Errorf("title only: %s %d %q; with the stated fields: %s %d %q",
			plain.Status, plain.ProductID, plain.Printing, withStated.Status, withStated.ProductID, withStated.Printing)
	}
}

func TestReadNumber(t *testing.T) {
	for stated, want := range map[string]string{
		"093": "093", "93/110": "93/110", "#93": "93", "SWSH223": "SWSH223", " TG12 ": "TG12",
		"N/A": "", "No. 93": "", "-": "", "  ": "", "": "",
	} {
		got := readNumber(stated)
		if got != want {
			t.Errorf("readNumber(%q) = %q, want %q", stated, got, want)
		}
	}
}

func TestSameNumber(t *testing.T) {
	for _, tt := range []struct {
		stated, titled string
		want           bool
	}{
		{"093", "93", true},
		{"93/110", "93", true},
		{"174", "XY174", true},
		{"0174", "XY174", true},
		// Letters the title lacks make another number: TG12 is not the set's 12.
		{"XY174", "174", false},
		{"SWSH001", "SWSH001", true},
		{"39", "93", false},
		{"TG12", "GG12", false},
		{"TG12", "12", false},
		{"", "93", false},
	} {
		got := sameNumber(tt.stated, tt.titled)
		if got != tt.want {
			t.Errorf("sameNumber(%q, %q) = %v, want %v", tt.stated, tt.titled, got, tt.want)
		}
	}
}

func TestStatedYear(t *testing.T) {
	for _, tt := range []struct{ stated, titled, want int }{
		{0, 2002, 2002}, {2001, 0, 2001}, {2002, 2020, 2002}, {20, 2002, 2002}, {3001, 2002, 2002}, {1899, 0, 0},
	} {
		got := statedYear(tt.stated, tt.titled)
		if got != tt.want {
			t.Errorf("statedYear(%d, %d) = %d, want %d", tt.stated, tt.titled, got, tt.want)
		}
	}
}

func TestTheMatcherVersionNamesWhatChangedTheMatches(t *testing.T) {
	// pokemon-2 read the stated number and year; pokemon-3 reads the titles
	// the houses wrote that pokemon-2 missed; pokemon-4 reads Alt's. Each
	// changes what a row matches to, so stored verdicts must be matched
	// again. pokemon-5 reads the words after the grade, pokemon-6 only the
	// numbers and grade words a grader writes there, and pokemon-7 reads a
	// promo's title through the unexplained-word gate; pokemon-8 takes the
	// title's grade over a house grade that differs.
	if PokemonVersion != "pokemon-9" {
		t.Errorf("PokemonVersion = %q, want pokemon-9", PokemonVersion)
	}
}

// A bare "151" is no set name. Read as Scarlet & Violet 151, it would leave
// Mega Evolution, a set named only by an era phrase, to lose to it, and the
// title below would land on Scarlet & Violet 151's Bulbasaur (502552).
func TestPokemonDoesNotReadABare151AsASet(t *testing.T) {
	got := pokemon(t).Match(row("2025 Pokemon Mega Evolution 151 Bulbasaur #001 PSA 10"))
	if got.Status == Matched {
		t.Errorf("got matched %d, want a bare 151 to leave the row unmatched", got.ProductID)
	}
}

// The upper bound of a plausible print year comes from the catalog, its
// latest set's year plus one, never from the clock: a verdict changes only
// with the datastore or the matcher.
func TestThePrintYearBoundIsTheCatalogs(t *testing.T) {
	p := pokemon(t)
	latest := 0
	for _, code := range p.backend.GetAllSets() {
		set, err := p.backend.GetSet(code)
		if err != nil {
			t.Fatal(err)
		}
		if len(set.ReleaseDate) >= 4 {
			year, _ := strconv.Atoi(set.ReleaseDate[:4])
			latest = max(latest, year)
		}
	}
	for year, want := range map[int]string{latest + 1: "", latest + 2: strconv.Itoa(latest + 2)} {
		body := "XY Black Star Promo Pikachu EX " + strconv.Itoa(year)
		got := p.strayNumber(body, "XY174", 0, 0)
		if got != want {
			t.Errorf("year %d, latest set %d: strayNumber = %q, want %q", year, latest, got, want)
		}
	}
}

func TestStrayNumber(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct {
		body, stated          string
		titleYear, statedYear int
		want                  string
	}{
		{"Base Set 1st Edition Holo Charizard", "4", 0, 0, ""},
		{"Base Set Holo Charizard 4/102", "4", 0, 0, ""},
		{"Base Set Holo Charizard 4/102", "5", 0, 0, "4"},
		{"Base Set 2 Holo Charizard", "4", 0, 0, ""},
		{"Scarlet & Violet 151 Gold Rare Mew EX", "205", 0, 0, ""},
		{"XY Black Star Promo Pikachu EX XY174", "XY84", 0, 0, "xy174"},
		// The house left off the letters the title carries: the same number.
		{"XY Black Star Promo Pikachu EX XY174", "174", 0, 0, ""},
		{"XY Black Star Promo Pikachu EX XY174", "XY174", 0, 0, ""},
		{"Sword & Shield Astral Radiance Starmie V 30", "166", 0, 0, "30"},
		// A plausible year, where the title opened with none or it is the stated one.
		{"2016 XY Black Star Promo Pikachu EX", "XY174", 0, 0, ""},
		{"XY Black Star Promo Pikachu EX 2016", "XY174", 2016, 2016, ""},
		{"XY Black Star Promo Pikachu EX 2019", "XY174", 2016, 0, "2019"},
		{"XY Black Star Promo Pikachu EX 2019", "XY174", 2016, 2016, "2019"},
		{"1994 XY Black Star Promo Pikachu EX", "XY174", 0, 0, "1994"},
		// A bare 151 is a number, whatever card the stated number names.
		{"151 Charizard ex", "199", 0, 0, "151"},
		// A promo number the title writes with a space, read either way round.
		{"SWSH Black Star Promo Charizard V SWSH 050", "SWSH050", 0, 0, ""},
		{"SWSH Black Star Promo Charizard V SWSH 051", "SWSH050", 0, 0, "051"},
		// Letters that are no promo prefix make another number: TG12 is not the set's 12.
		{"Lost Origin Trainer Gallery Giratina V 12", "TG12", 0, 0, "12"},
		// A store's wording with a digit in it.
		{"XY Black Star Promo 2-Pack Blister Pikachu EX", "XY174", 0, 0, ""},
		{"XY Black Star Promo 3pack Pikachu EX", "XY174", 0, 0, ""},
	} {
		got := p.strayNumber(tt.body, tt.stated, tt.titleYear, tt.statedYear)
		if got != tt.want {
			t.Errorf("strayNumber(%q, %q, %d, %d) = %q, want %q",
				tt.body, tt.stated, tt.titleYear, tt.statedYear, got, tt.want)
		}
	}
}
