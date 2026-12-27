package pokemon

import (
	"sync"

	"github.com/mtgban/go-mtgban/matcher"
)

// editionAliases maps the set names storefronts write onto the set the
// catalog files those printings under. Every entry names a set the datastore
// does not carry under that spelling, so an edition already naming a set is
// never rewritten - AdjustEdition asks the backend first. Each entry was
// replayed against the printings in that expansion that resolve through
// their TCGplayer id, which name the set outright; spellings whose replay
// put even one product on a printing the id route contradicts stayed out.
var editionAliases = map[string]string{
	// The prize pack series all print into the one set the catalog
	// collects them in, and the series lives in the collector number
	// ("BRS 077"), so the edition only has to reach the shared set.
	// Series Five through Nine are absent on purpose: their replay lands
	// 4-34 of the comparable products on printings the id route
	// contradicts.
	"Play! Pokémon Prize Pack Series One":   "Prize Pack Series Cards",
	"Play! Pokémon Prize Pack Series Two":   "Prize Pack Series Cards",
	"Play! Pokémon Prize Pack Series Three": "Prize Pack Series Cards",
	"Play! Pokémon Prize Pack Series Four":  "Prize Pack Series Cards",

	// The Wizards-era promos, which the catalog files under the publisher.
	"Wizards Black Star Promos": "WoTC Promo",
	"WOTC Black Star Promos":    "WoTC Promo",
	`"W" Promos`:                "WoTC Promo",

	// The era-prefixed promo spellings the catalog writes with the era's
	// long title. SV, MEP, SM and XY are absent on purpose: their replay
	// puts products on Jumbo, e-League and McDonald's printings the id
	// route contradicts.
	//
	// Nintendo is here because its replay moves the other way: over the
	// whole Cool Stuff Inc Pokemon buylist it gains 7 and moves 4, and
	// three of those four move OFF the Jumbo printings rather than onto
	// them - a listing filed under "Nintendo Black Star Promos" is not a
	// jumbo. The fourth is Pikachu 035, which without it answers with the
	// Evolutions card at a fortieth of the price. Nothing is lost, and 23
	// of the 40 listings on that shelf reach the set without the alias.
	"SWSH Black Star Promos":     "SWSH: Sword & Shield Promo Cards",
	"BW Black Star Promos":       "Black and White Promos",
	"DP Black Star Promos":       "Diamond and Pearl Promos",
	"HGSS Black Star Promos":     "HGSS Promos",
	"Nintendo Black Star Promos": "Nintendo Promos",

	// The same promo runs written with the era behind the word rather than
	// in front of it. Neither of the general readings reaches these: the
	// tail reading asks what the wording and a set name end alike, and
	// "Sword and Shield" ends no set's name, while "SM Promos" and "Sun and
	// Moon" share no tail at all; the trailing-"Promos" reading only looks
	// at the end of the wording, and these spell it at the front.
	"Promos Sword and Shield": "SWSH: Sword & Shield Promo Cards",
	"Promos Sun and Moon":     "SM Promos",

	// The 1999 set under the print run a storefront heads it with. The run
	// itself rides in the row's own details, so naming the set here does not
	// spend it: an unlimited listing still reaches the unlimited printing.
	"Base Set Unlimited": "Base Set",

	// Mega Evolution's base set, which is not the 1999 one. Left alone it
	// reaches "Base Set" by tail and prices a 2025 card as a 1999 one, which
	// is a wrong answer rather than a refusal, so this entry is the only
	// thing standing between the two.
	"Mega Evolution Base Set": "ME01: Mega Evolution",

	// The McDonald's campaigns, which the storefronts and tcgdex name and
	// the catalog files by year.
	"McDonald's Collection 25th Anniversary": "McDonald's 25th Anniversary Promos",
	"McDonald's Match Battle 2022":           "McDonald's Promos 2022",
	"McDonald's Match Battle 2023":           "McDonald's Promos 2023",
	"McDonald's Dragon Discovery":            "McDonald's Promos 2024",
	"McDonald's Collection 2011":             "McDonald's Promos 2011",
	"McDonald's Collection 2012":             "McDonald's Promos 2012",
	"McDonald's Collection 2014":             "McDonald's Promos 2014",
	"McDonald's Collection 2015":             "McDonald's Promos 2015",
	"McDonald's Collection 2016":             "McDonald's Promos 2016",
	"McDonald's Collection 2017":             "McDonald's Promos 2017",
	"McDonald's Collection 2018":             "McDonald's Promos 2018",
	"McDonald's Collection 2019":             "McDonald's Promos 2019",
	"McDonald's Collection 2021":             "McDonald's 25th Anniversary Promos",
	"McDonald's Collection 2022":             "McDonald's Promos 2022",
	"McDonald's Collection 2023":             "McDonald's Promos 2023",
	"McDonald's Collection 2024":             "McDonald's Promos 2024",
	"McDonald's Collection 2026":             "McDonald's Promos 2026",

	// The giveaways tcgdex and pokemontcg.io name for themselves.
	"Best of Game":            "Best of Promos",
	"Poké Card Creator Pack":  "Kids WB Promos",
	"Pokémon Futsal 2020":     "Miscellaneous Cards & Products",
	"Yellow A Alternate":      "Alternate Art Promos",
	"30th Classic Collection": "ME: 30th Celebration Classic Collection",

	// The wordplay the storefronts drop.
	"Trick or Trade":      "Trick or Trade BOOster Bundle",
	"Trick or Trade 2023": "Trick or Trade BOOster Bundle 2023",
	"Trick or Trade 2024": "Trick or Trade BOOster Bundle 2024",

	// The decks the catalog collects in one set.
	"Pokémon Trading Card Game Classic: Venusaur & Lugia ex Deck":    "Trading Card Game Classic",
	"Pokémon Trading Card Game Classic: Charizard & Ho-Oh ex Deck":   "Trading Card Game Classic",
	"Pokémon Trading Card Game Classic: Blastoise & Suicune ex Deck": "Trading Card Game Classic",

	// The subtitle or year the two sides spell differently.
	"Battle Academy 2020":              "Battle Academy",
	"Pikachu World Collection":         "Pikachu World Collection Promos",
	"EX Trainer Kit":                   "EX Trainer Kit 1: Latias & Latios",
	"EX Trainer Kit 2":                 "EX Trainer Kit 2: Plusle & Minun",
	"DP Trainer Kit":                   "DP Trainer Kit: Manaphy & Lucario",
	"HS Trainer Kit":                   "HGSS Trainer Kit: Gyarados & Raichu",
	"BW Trainer Kit":                   "BW Trainer Kit: Excadrill & Zoroark",
	"Burger King DP Promos 2008":       "Burger King Promos",
	"Burger King Platinum Promos 2009": "Burger King Promos",
	// Card Trader's league shelf, which the catalog files with the
	// championship cards.
	"League Promos": "League & Championship Cards",

	// Five Cool Stuff Inc card shelves that name an era but not the set
	// within it, each replayed against the printings that resolve through
	// their TCGplayer id, which do name the set: MEW, SVI, SM01, SSH and
	// PR-1407.
	"SV 151":             "SV: Scarlet & Violet 151",
	"Scarlet and Violet": "SV01: Scarlet & Violet Base Set",
	"Sun & Moon":         "SM Base Set",
	"Sword and Shield":   "SWSH01: Sword & Shield Base Set",
	"BW Promos":          "Black and White Promos",
}

// EditionAlias answers the set editionAliases maps an edition onto, the
// edition spelled exactly as the table spells it, and whether it holds one.
func EditionAlias(edition string) (string, bool) {
	set, found := editionAliases[edition]
	return set, found
}

// normalizedEditionAliases indexes the table the way an edition arrives, so
// the punctuation and casing a storefront writes never decide. It is built
// once: the table is a constant.
var normalizedEditionAliases = sync.OnceValue(func() map[string]string {
	aliases := make(map[string]string, len(editionAliases))
	for name, set := range editionAliases {
		aliases[matcher.Normalize(name)] = set
	}
	return aliases
})

// nameRespellings pair a name the catalog spells one way with the name the
// datastore carries. The datastore corrects four names TCGplayer misspells
// - each one contradicted by the catalog's own spelling elsewhere, 59
// products saying "Exeggutor" against one saying "Exeggcutor" - and a
// storefront copying the catalog goes on writing the misspelling, so the
// pair is what lets it still reach the card.
//
// Impostor Professor Oak is deliberately absent. Wizards printed the Base
// Set card "Impostor" and the Base Set 2 and Celebrations reprints
// "Imposter", so both spellings name real cards and a pair rewriting one
// into the other would send those reprints to the wrong printing.
//
// Read in one direction only. The corrected name resolves on its own, and
// pairing it back would offer the matcher a name no entry carries.
var nameRespellings = map[string]string{
	"Dark Exeggcutor": "Dark Exeggutor",
	"Drowsee":         "Drowzee",
	"Team Galactic's Invention G-107 Technical Mach. G": "Team Galactic's Invention G-107 Technical Machine G",

	// The one jumbo card the catalog names its shelf on.
	"Mabosstiff ex - Jumbo Card": "Mabosstiff ex",

	// SM Lost Thunder 174-177 letter the Fairy Charm tools by the type they
	// guard against, and TCGplayer's own letter for Dragon is "O" - not the
	// "N" Cool Stuff Inc writes, or the word tcgdex and Game Nerdz spell it
	// out as. The other four are the same tool named the ordinary way.
	"Fairy Charm N":         "Fairy Charm O",
	"Fairy Charm Dragon":    "Fairy Charm O",
	"Fairy Charm Grass":     "Fairy Charm G",
	"Fairy Charm Psychic":   "Fairy Charm P",
	"Fairy Charm Fighting":  "Fairy Charm F",
	"Fairy Charm Lightning": "Fairy Charm L",

	// TCGplayer letters ME04's Bubbly and Nitro energies by the type they
	// provide, where it spells ME03's Growing Grass Energy out, and
	// storefronts spell all three out.
	"Bubbly Water Energy": "Bubbly W Energy",
	"Nitro Fire Energy":   "Nitro R Energy",

	// The special energies the other way round, and the names one storefront
	// platform spells out whole.
	"Magnetic M Energy":                        "Magnetic Metal Energy",
	"Horror Psychic Energy":                    "Horror P Energy",
	"Aromatic Energy":                          "Aromatic Grass Energy",
	"Coating Energy":                           "Coating Metal Energy",
	"Wash Energy":                              "Wash Water Energy",
	"Blend Energy WaterLightningFightingMetal": "Blend Energy WLFM",
	"Blend Energy GrassFirePsychicDarkness":    "Blend Energy GFPD",
	"Target Whistle Team Flare Gear":           "Target Whistle",
}

// normalizedRespellings indexes that table the way a name arrives, so the
// punctuation and casing a storefront writes never decide.
var normalizedRespellings = sync.OnceValue(func() map[string]string {
	spellings := make(map[string]string, len(nameRespellings))
	for written, carried := range nameRespellings {
		spellings[matcher.Normalize(written)] = carried
	}
	return spellings
})

// pooledEditions maps the storefront names spanning two of the catalog's
// sets onto the pair: "Theme Deck & Blisters Exclusives" files what the
// catalog splits into Blister Exclusives and Deck Exclusives, and a listing
// does not say which half it means. The name is left unrewritten - a
// single-valued edition cannot carry the pair - and FilterCards restricts
// the candidates to the pool, so the collector number picks within it and
// nothing falls through to a global guess.
var pooledEditions = map[string][]string{
	// The cosmos holos of the ex boxes and the set-stamped promos of the
	// prerelease kits are filed with the miscellaneous cards, so the
	// shelf pools those too; the wording names the cosmos or the stamp,
	// and the retailer exclusives beside them wear a label the wording
	// never spells.
	"Theme Deck & Blisters Exclusives": {"Blister Exclusives", "Deck Exclusives", "Miscellaneous Cards & Products"},

	// The prize pack series written without the series word. The numbered
	// spellings alias outright, because the series is in the wording and
	// the set follows from it; the bare one cannot, for the reason the
	// alias table records - the set files a holo sibling per series at one
	// collector number, and an edition that resolves to a set picks one of
	// them. A pool restricts without resolving: the siblings stay side by
	// side and refuse, and the printings that merely share a number with
	// some other set stop being reachable at all.
	"Play! Pokémon Prize Pack Series": {"Prize Pack Series Cards"},
}

// normalizedPooledEditions indexes the pooled names the same way.
var normalizedPooledEditions = sync.OnceValue(func() map[string][]string {
	pools := make(map[string][]string, len(pooledEditions))
	for name, sets := range pooledEditions {
		pools[matcher.Normalize(name)] = sets
	}
	return pools
})

// energyYearSets maps the copyright year a basic energy's wording carries
// onto the set the catalog actually filed that year's unnumbered printing
// under. Hidden Fates and Champion's Path each pack one energy and TCGplayer
// never listed either as its own product: the 2019 ones are the "SM - Team
// Up" energies and the 2020 ones the "Sword & Shield Base Set" energies,
// named by the year alone because the shelf they were really packed in
// carries no product of its own.
var energyYearSets = map[string]string{
	"2019": "SM - Team Up",
	"2020": "SWSH01: Sword & Shield Base Set",
}
