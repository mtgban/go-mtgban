package cardtrader

import (
	"regexp"
	"strings"
)

// pkmHoloVersion matches a Pokemon version naming a holo treatment: "Holo
// Rare", "Holo Promo", "Cosmos Holo", "Sheen Holo". pkmNotHoloVersion matches
// the ones that name a different treatment with the same word.
var (
	pkmHoloVersion    = regexp.MustCompile(`(?i)\bholo\b`)
	pkmNotHoloVersion = regexp.MustCompile(`(?i)\bnon[- ]?holo\b|\breverse\b`)
)

// pkmShelfEditions are the Pokemon promo shelves Card Trader heads by a name
// of its own, by the name the catalog gives the set. The matcher's own alias
// table leaves out the black star promos because other storefronts file
// jumbos under the same words; Card Trader says "Jumbo" in the version, and a
// jumbo keeps the shelf's own name.
var pkmShelfEditions = map[string]string{
	"SV Black Star Promos":      "SV: Scarlet & Violet Promo Cards",
	pkmProfessorProgramShelf:    "Professor Program Promos",
	"Southeast Asia Gym Promos": pkmSoutheastAsiaSet,
}

// pkmSoutheastAsiaSet is the catalog's set of the promos given out in
// Southeast Asia. Card Trader also files some on the era's black star promos,
// told apart only by a version opening with pkmAsiaStamp, which no row of the
// set carries as a promo type.
const (
	pkmSoutheastAsiaSet = "Southeast Asia Exclusives"
	pkmAsiaStamp        = "Asia Promo Stamp"
)

// pkmProfessorProgramShelf is the shelf Card Trader heads by the promo
// program's own name, where the catalog spells the set "Professor Program
// Promos". Every version on the shelf also leads with "Professor Program
// Stamp", which no catalog row carries as a promo type; pkmShelfVersion
// strips it before the wording reaches the matcher.
const pkmProfessorProgramShelf = "Professor Program"

// pkmHolidayCalendarShelf is the shelf whose version names the stamp Card
// Trader itself prints on these cards ("Holiday Snowflake Stamp") where the
// catalog's own promo label is "Holiday Calendar".
const pkmHolidayCalendarShelf = "Holiday Calendar"

// pkmShelfVersion spells a Pokemon blueprint's version the way the catalog
// does, where Card Trader's own wording never matches a row.
func pkmShelfVersion(bp *Blueprint) string {
	version := strings.TrimPrefix(bp.Version, pkmAsiaStamp+" | ")
	switch bp.Expansion.Name {
	case pkmProfessorProgramShelf:
		if rest, found := strings.CutPrefix(version, "Professor Program Stamp"); found {
			version = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), "|"))
		}
	case pkmHolidayCalendarShelf:
		version = strings.Replace(version, "Holiday Snowflake Stamp", "Holiday Calendar", 1)
	}
	return version
}

// pkmBlueprintNumbers are the Pokemon blueprints whose number Card Trader
// writes bare where the catalog wears the shelf's own SWSH prefix.
var pkmBlueprintNumbers = map[int]string{
	127065: "SWSH002",
	127087: "SWSH020",
}

// pkmBlueprintVersions are the Pokemon blueprints whose version carries a
// set total that does not match the printed card - Card Trader wrote a
// different set's total instead of this card's own.
var pkmBlueprintVersions = map[int]string{
	357920: "Destined Rivals Stamp | 031/182",
	357923: "Destined Rivals Stamp | 208/182",
	357913: "Destined Rivals Stamp | 229/182",
	354633: "Cosmos Holo 026/094",
	364952: "Cosmos Holo | 079/086",
	280947: "148/172",
}

// pkmNames spells the Pokemon names Card Trader misspells.
var pkmNames = map[string]string{
	"Psichic Energy": "Psychic Energy",
}

// pkmUnrowedShelves are Card Trader Pokemon shelves the English catalog has
// no row for: Japanese sets, even where a seller marks a copy "en", and
// misprints, which TCGplayer does not sell.
var pkmUnrowedShelves = map[string]bool{
	"Ruler of the Black Flame":                    true,
	"Night Wanderer":                              true,
	"Shiny Treasure ex":                           true,
	"Battle Partners":                             true,
	"Red Collection":                              true,
	"White Collection":                            true,
	"Towering Perfection":                         true,
	"Battle Strength Decks":                       true,
	"Scarlet & Violet Promos":                     true,
	"Lost Link":                                   true,
	"M Audino EX Mega Battle Deck":                true,
	"Mythical & Legendary Dream Shine Collection": true,
	"Shaymin LV. X COLLECTION PACK":               true,
	"Space-Time Creation":                         true,
	"Stellar Miracle":                             true,
	"Stellar Miracle Deck Build Box":              true,
	"Pokémon Misprints":                           true,
}

// pkmInserts are the products Card Trader sells as Pokemon singles that are
// not cards.
var pkmInserts = map[string]bool{
	"VSTAR Marker":      true,
	"Blank Filler Card": true,
}

// pkmLeagueShelf is the shelf whose number field carries the card's year
// or its online code rather than a collector number: the league energies
// are unnumbered, and "2006" or "KUF-7XB-05C" names nothing the catalog
// numbers. The version says the year and the treatment, which is what
// the catalog labels them by.
const pkmLeagueShelf = "League Promos"

// pkmCollectorNumberRe matches a Pokemon collector number, with or without
// its set total, as opposed to a year or an online code.
var pkmCollectorNumberRe = regexp.MustCompile(`^[A-Za-z]{0,4}[0-9]{1,3}[a-z]?(?:/[0-9]{1,3})?[a-z]?$`)
