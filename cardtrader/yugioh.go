package cardtrader

import (
	"fmt"
	"regexp"

	"github.com/mtgban/go-mtgban/matcher"
)

// ygoNames spells the Yu-Gi-Oh names Card Trader misspells. Most lost a run
// of letters somewhere in the feed - "Plant" is "ant", "Recklessly" is
// "Recklely", "Amazoness" is "Amazone" - and one is a card renamed by the
// catalog.
var ygoNames = map[string]string{
	"Cyber Repair ant":            "Cyber Repair Plant",
	"Fusion Recycling ant":        "Fusion Recycling Plant",
	"Rush Recklely":               "Rush Recklessly",
	"Mask of Weakne":              "Mask of Weakness",
	"Amazone Archers":             "Amazoness Archers",
	"Amazone Chain Master":        "Amazoness Chain Master",
	"Amazone Heirloom":            "Amazoness Heirloom",
	"Amazone Sage":                "Amazoness Sage",
	"Amazone Village":             "Amazoness Village",
	"Amazone Swords Woman":        "Amazoness Swords Woman",
	"Timelord Progenitor Vulgate": "Timelord Progenitor Vorpgate",
	"Neymar Jr":                   "Token: NEYMAR JR",
}

// ygoBlueprintNames are the Yu-Gi-Oh names a blueprint's own Name field
// cannot spell, keyed by the blueprint since the printed name differs from
// the one Card Trader gives it: the McDonald's promo prints "Frog The Jam"
// where the blueprint says "Slime Toad", Konami's own rename of the same
// Normal Monster (both share konamiId 68638985), and the two Speed Duel:
// Scars of Battle skill cards print "(Skill Card)" after their name.
var ygoBlueprintNames = map[int]string{
	81560: "Frog The Jam",
	80276: "Double Evolution Pill (Skill Card)",
	80277: "Heavy Metal Raiders (Skill Card)",
}

// ygoInserts are products Card Trader sells as Yu-Gi-Oh singles that are not
// cards.
var ygoInserts = map[string]bool{
	"Rainbow Front Filler Card": true,
}

// ygoForeignShelves are Card Trader Yu-Gi-Oh shelves that sell only German
// or Italian product, even where a seller marks a copy "en": the datastore
// names those rows after TCGplayer's German titles, or has none, so the plain
// name reaches another set's printing.
var ygoForeignShelves = map[string]bool{
	"Advent Calendar 2011":                   true,
	"Advent Calendar 2014":                   true,
	"GX Card Almanac":                        true,
	"Yu-Gi-Oh! The Official Magazine Promos": true,
}

// ygoBlueprintNumbers are the collector numbers Card Trader writes as an
// index of its own where the card wears another set's code, keyed by the
// blueprint since the index names another card of the shelf: the Raging
// Battle tin promos are RGBT-ENPP1 through RGBT-ENPP6 and filed under the
// booster as 001 through 006, the Force of the Breaker special edition's
// Volcanic Rocket is FOTB-ENSP1 filed as 001, the Reshef of Destruction
// promo of Sage's Stone is ROD-EN003 filed as 001sec, and the Stardust
// Accelerator promos are filed under each other's numbers.
var ygoBlueprintNumbers = map[int]string{
	70127: "RGBT-ENPP1",
	70129: "RGBT-ENPP2",
	70122: "RGBT-ENPP3",
	70128: "RGBT-ENPP4",
	70125: "RGBT-ENPP6",
	81236: "FOTB-ENSP1",
	75159: "ROD-EN003",
	85478: "WC09-EN002",
	85476: "WC09-EN003",
	// The duelist packs' Assault Mode Activate is DP09-EN022 filed as 002
	// and Captain Tenacious DP05-EN002 filed as 011; each pack holds the
	// card once.
	79602: "DP09-EN022",
	82918: "DP05-EN002",
	// Three Sneak Preview Series 3 promos filed under Card Trader's own
	// running index (001) on the booster each previewed - Gladiator's
	// Assault, Strike of Neos and Tactical Evolution - instead of their
	// own SP1 number.
	77618: "GLAS-ENSP1",
	82012: "STON-ENSP1",
	83641: "TAEV-ENSP1",
	// Video game promos filed under the shelf's own running count: Knight's
	// Title's two rarities both wear ROD-EN002, Blue-Eyes White Dragon's
	// Power of Chaos and Dark Duel Stories promos, and Duel Monsters GX Tag
	// Force's Red-Eyes Wyvern.
	75158: "ROD-EN002",
	75161: "ROD-EN002",
	73798: "PCK-001",
	81032: "DDS-001",
	78246: "GX06-EN002",
	// The R manga's own promo, Gorz.
	70002: "YR01-EN003",
	// Sengenjin's World Championship Series promo.
	78176: "WCS-EN403",
	// The McDonald's promo (a Normal Monster, not a skill card) and the two
	// Speed Duel: Scars of Battle skill cards.
	81560: "MP1-004",
	80276: "SBSC-ENS05",
	80277: "SBSC-ENS01",
	// The Swedish Shonen Jump copies of Blue-Eyes White Dragon and Red-Eyes
	// B. Dragon, which the English JMP-001 and JMP-002 are not.
	208973: "JMP-EN001",
	208974: "JMP-EN002",
	// The 2026 prize Solemn Judgment, filed as 003.
	415386: "26YC-EN003",
}

// ygoNoRow are the blueprints in ygoBlueprintNumbers whose printing the
// datastore does not carry yet: the matcher reads JMP-EN001 as the English
// JMP-001, so an answer is kept only when it wears the blueprint's own number.
var ygoNoRow = map[int]bool{
	208973: true,
	208974: true,
}

// ygoQualifier reports whether a blueprint's version says it is a World
// Championship Qualifier copy. The TCGplayer id sent names the YCS Stamp copy
// of the same number, so an answer is kept only when it is a qualifier row.
func ygoQualifier(bp *Blueprint) bool {
	return matcher.Contains(bp.Version, "World Championship Qualifier")
}

// ygoShelfNumberRe matches the numbers Card Trader writes on the shelves
// that pool several sets, with the set's own index ahead of the card's:
// "5-001" on the Duelist League shelf is DL5-EN001, "1-E002" is DL1-E002,
// and "1-001" on the R comic shelf is YR01-EN001.
var ygoShelfNumberRe = regexp.MustCompile(`^([0-9]+)-(E?)([0-9]{3})$`)

// ygoTokenShelfRe matches the token shelves, numbered by their sheet.
var ygoTokenShelfRe = regexp.MustCompile(`^Token Promos ([0-9]+)$`)

// ygoNumber spells a Yu-Gi-Oh blueprint's collector number the way the
// catalog does, where Card Trader wrote its own index instead.
func ygoNumber(bp *Blueprint, number string) string {
	if spelled, found := ygoBlueprintNumbers[bp.ID]; found {
		return spelled
	}
	if m := ygoTokenShelfRe.FindStringSubmatch(bp.Expansion.Name); m != nil && number != "" {
		return "TKN" + m[1] + "-EN" + number
	}
	m := ygoShelfNumberRe.FindStringSubmatch(number)
	if m == nil {
		return number
	}
	infix := "EN"
	if m[2] != "" {
		infix = m[2]
	}
	switch bp.Expansion.Name {
	case "Duelist League Promos Upperdeck":
		return "DL" + m[1] + "-" + infix + m[3]
	case "R Comic Book Promos":
		return fmt.Sprintf("YR%02s-%s%s", m[1], infix, m[3])
	}
	return number
}

// ygoVersionWording spells the printing a blueprint's copyright-line Version
// names, keyed literally since the line is the catalog's own words for it.
// "©1996" is the only wording Card Trader ever gives Harpie Lady MRD-008's
// original-artwork half; its new-art twin never comes up in the feed.
var ygoVersionWording = map[string]string{
	"©1996": "Original Artwork",
}

// ygoBlueprintEditions are the sets Card Trader shelves a promo under the
// booster it was released with, keyed by the blueprint: the Raging Battle
// tin promos RGBT-ENPP1 through RGBT-ENPP6 are filed under "Raging Battle",
// which holds Level Retuner at RGBT-EN069 alone, and the Force of the
// Breaker sneak preview promo under the booster.
var ygoBlueprintEditions = map[int]string{
	70127: "Duelist Pack Collection Tin",
	70129: "Duelist Pack Collection Tin",
	70122: "Duelist Pack Collection Tin",
	70128: "Duelist Pack Collection Tin",
	70125: "Duelist Pack Collection Tin",
	81236: "Sneak Preview Series 3",
	77618: "Sneak Preview Series 3",
	82012: "Sneak Preview Series 3",
	83641: "Sneak Preview Series 3",
	75158: "Yu-Gi-Oh! Video Game Promotional Cards",
	75161: "Yu-Gi-Oh! Video Game Promotional Cards",
	73798: "Yu-Gi-Oh! Video Game Promotional Cards",
	81032: "Yu-Gi-Oh! Video Game Promotional Cards",
	78246: "Yu-Gi-Oh! GX Tag Force Promotional Cards",
	70002: "Yu-Gi-Oh! R Manga Promo (YR01)",
	78176: "World Championship Series",
}
