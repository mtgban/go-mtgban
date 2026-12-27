package facetofacegames

import (
	"regexp"

	"github.com/mtgban/go-mtgban/matcher"
)

// pokemonProducts are the Pokemon titles whose id the export leaves out, or
// gives as another card's or a sibling product's, by the TCGplayer product
// each is, or the datastore's id where TCGplayer lists none. A Battle Academy
// title holds a no-break space after its name, as does Tangela's.
var pokemonProducts = map[string]string{
	"Ultimate Zone - DP55 - Promo [dpp-DP55]":                                                                    "dpp-dp55_holofoil",
	"Beginning Door - DP54 - Promo [dpp-DP54]":                                                                   "dpp-dp54_holofoil",
	"Machamp - 8/102 - Rare - Unlimited [base1U-8]":                                                              "base1-8_holofoil",
	"Loudred - 35/106 - Promo [Regional Championships 2006] [EX9MSP-35]":                                         "35-106_mkm449698",
	"Magikarp - 22/83 - Promo [20th Anniversary Stamp] [XY95MSP-22]":                                             "22-83_mkm722694_holofoil",
	"Tangela\u00a0 - 8/83 - Promo [20th Anniversary Stamp] [XY95MSP-8]":                                          "8-83_mkm722692_holofoil",
	"Pikachu - 78 - Promotional - Pokemon Day 2010 Stamped Promo":                                                "78-123_mkm573477",
	"Polteageist - 083/189 - Promo [Trick or Trade BOOster] [swsh3msp-083]":                                      "283839",
	"Miraidon - 148 - Promo [svp-148] [Holo]":                                                                    "svp-148",
	"Grass Energy - 104/109 - Promotional - Professor Program 2004-2005":                                         "176627",
	"Fighting Energy - 105/109 - Promotional - Professor Program 2004-2005":                                      "176625",
	"Acro Bike - 20/30 - [XY Trainer Kit (Latios)]":                                                              "98375",
	"Acro Bike - 29/30 - [XY Trainer Kit (Latias)]":                                                              "98345",
	"Alolan Vulpix - 21/145 - Build-a-Bear Promo":                                                                "191901",
	"Ampharos - Cosmo Holo - 40/124 - Rare Holo [bw6-40]":                                                        "216886",
	"Articuno - 27/99 - Promo [Blister Pack] [BW4MSP-27]":                                                        "147237",
	"Audino - 18/30 - [BW Trainer Kit (Excadrill)]":                                                              "98688",
	"Blend Energy GFPD - 117/124 - Crosshatch Holo 2012 Player Rewards":                                          "188354",
	"Boss's Orders - 132/172 - Promo [Trainer's Toolkit 2022] [swsh9-132]":                                       "279155",
	"Bug Catcher\u00a0- 189/236 - Uncommon - Charizard Stamp [BA01-34]":                                          "219056",
	"Chandelure - 033/192 - Promo [Trick or Trade BOOster] [swsh2msp-033]":                                       "283790",
	"Chandelure - 43/119 - Promo [Blister Pack] [XY4MSP-43]":                                                     "253847",
	"Charizard - 100/97 - Promo [National Championships 2004] [EX3MSP-100]":                                      "489929",
	"Charizard - Cracked Ice Holo - 1/99 - Rare Holo [pl4-1]":                                                    "153234",
	"Chespin - 2/12 - Promo [mcd13-2]":                                                                           "110407",
	"Cynthia's Guidance - 136/147 Crosshatch Holo Player Rewards Program 2009":                                   "123193",
	"Cynthia\u00a0- 119/156 - Uncommon - Pikachu Stamp [BA01-24]":                                                "219120",
	"Darkness Energy - 2013 Holo Promo":                                                                          "135029",
	"Darkness Energy - Common [SWSH1]":                                                                           "208031",
	"Darkrai - 105/189 - Promo [Trick or Trade BOOster] [swsh3msp-105]":                                          "283788",
	"Darmanitan - 25/114 - Promotional - BW Staff Stamp Prerelease Promo":                                        "228485",
	"Delcatty - Non-Holo - 8/108 - Rare Holo [ex16-8]":                                                           "177121",
	"Drilbur - 25/30 - [BW Trainer Kit (Excadrill)]":                                                             "98690",
	"Dusknoir - 062/172 - Promo [Trick or Trade BOOster] [swsh9msp-062]":                                         "283787",
	"Electivire - 3/130 - Regional Championship Promo":                                                           "209564",
	"Electivire - 3/130 - Staff Regional Championship Promo":                                                     "532633",
	"Energy Search - 8/12 - Common":                                                                              "85242",
	"Entei GX 10a/73 Wave Holo Promo - Legends of Johto GX Collection":                                           "164234",
	"Fairy Energy - Common [SWSH1]":                                                                              "209565",
	"Feraligatr - Holo Rare - 20/123 - Rare [hgss1-20]":                                                          "125040",
	"Fighting Energy - 2006 League Promo":                                                                        "125660",
	"Fighting Energy - 2009 Unnumbered - Promotional - Crosshatch Holo Pokemon Organized Play":                   "153247",
	"Fighting Energy - 2010 Crosshatch Holo Play! Pokemon Promo":                                                 "153270",
	"Fighting Energy - Common [SWSH1]":                                                                           "208032",
	"Fighting Energy - Promotional - 2011 Crosshatch League Promo":                                               "168542",
	"Fire Energy - 2006 League Promo":                                                                            "125655",
	"Fire Energy - 2010 Crosshatch Holo Play! Pokemon Promo":                                                     "153271",
	"Fire Energy - 2011 Crosshatch Play! Pokemon Promo":                                                          "136755",
	"Fire Energy - Common [SWSH1]":                                                                               "208033",
	"Fletchling - 11/12 - Promo [mcd13-11]":                                                                      "110416",
	"Froakie - 4/12 - Promo [mcd13-4]":                                                                           "110409",
	"Furfrou - 12/12 - Promo [mcd13-12]":                                                                         "110417",
	"Garchomp - 91/124 - Promo [Blister Pack] [BW6MSP-91]":                                                       "164208",
	"Geodude - 43/83 - Promo [20th Anniversary Stamp] [XY95MSP-43]":                                              "600060",
	"Glaceon - 20/100 - Promo [Theme Deck Exclusive] [DP5MSP-20]":                                                "93312",
	"Gourgeist - 077/203 - Promo [Trick or Trade BOOster] [swsh7msp-077]":                                        "283795",
	"Grass Energy - 2006 League Promo":                                                                           "125656",
	"Grass Energy - 2010 Crosshatch Holo Play! Pokemon Promo":                                                    "145862",
	"Grass Energy - 2011 Crosshatch Holo Play! Pokemon Promo":                                                    "136750",
	"Grass Energy - 2011 Unnumbered":                                                                             "149393",
	"Grass Energy - Common [SWSH1]":                                                                              "208034",
	"Gyarados - 19/100 - Promo [Theme Deck Exclusive] [DP7MSP-19]":                                               "123196",
	"Hatterene - 073/189 - Promo [Trick or Trade BOOster] [swsh6msp-073]":                                        "283801",
	"Hau\u00a0- 120/149 - Uncommon - Charizard Stamp [BA01-28]":                                                  "219076",
	"Heatran - Holo Rare - 30/146 - Rare [dp6-30]":                                                               "125067",
	"Honedge - 7/12 - Promo [mcd13-7]":                                                                           "110412",
	"Inkay - 6/12 - Promo [mcd13-6]":                                                                             "110411",
	"Latios δ - 22/110 - Promo [Theme Deck Exclusive] [EX13MSP-22]":                                              "97088",
	"Leafeon - 24/100 - Promo [Theme Deck Exclusive] [DP5MSP-24]":                                                "93313",
	"Lightning Energy - 2006-2007 League Promo":                                                                  "125657",
	"Lightning Energy - 2011 Play! Promo":                                                                        "136752",
	"Lightning Energy - 2011 Unnumbered Promo":                                                                   "149394",
	"Lightning Energy - Common [SWSH1]":                                                                          "208035",
	"Lightning Energy - Promotional - 2010 Crosshatch Holo Play! Pokemon Promo":                                  "153272",
	"Lightning Energy - Promotional - Crosshatch Pokemon League Promo":                                           "136747",
	"Lillipup - 27/30 - [BW Trainer Kit (Excadrill)]":                                                            "98702",
	"Lucario - 71/147 - Promo [Theme Deck Exclusive] [SM3MSP-71]":                                                "169759",
	"Lucian's Assignment - 92 - Promotional - Crosshatch Holo Player Rewards Program 2009":                       "123189",
	"Luxray - Alternate Holo  - 46/99 - Rare Holo [bw4-46]":                                                      "220184",
	"Machamp - 8/102 - Rare - 1st Edition - With Shadow [base1-8]":                                               "42425",
	"Machamp - 8/102 - Rare - Shadowless [base1S-8]":                                                             "107004",
	"Marnie - 169/202 -[ToolKit]  [swsh1-169]":                                                                   "208812",
	"Metal Energy - 2010 Crosshatch Holo Play! Pokemon Promo":                                                    "153273",
	"Metal Energy - 2011 Crosshatch Holo Play! Pokemon Promo":                                                    "136754",
	"Metal Energy - Common [SWSH1]":                                                                              "208036",
	"Mewtwo - 056/172 - Promo [Trick or Trade BOOster] [swsh9msp-056]":                                           "283785",
	"Mimikyu - 081/189 - Promo [Trick or Trade BOOster] [swsh3msp-081]":                                          "283798",
	"Minccino - 19/30 - [BW Trainer Kit (Zoroark)]":                                                              "98707",
	"Mismagius - 059/189 - Promo [Trick or Trade BOOster] [swsh10msp-059]":                                       "283786",
	"Moomoo Milk - 26/30 - [XY Trainer Kit (Raichu)]":                                                            "87578",
	"Mudsdale - 76/145 - Rare - Prerelease Kit Exclusive":                                                        "164115",
	"N's Reshiram - 167/159 - Illustration Rare [sv09-167] [Ultra]":                                              "624677",
	"Noctowl - Theme Deck - 8/123 - Rare Holo [hgss1-8]":                                                         "125037",
	"Patrat - 29/30 - [BW Trainer Kit (Zoroark)]":                                                                "98709",
	"Pidove - 21/30 - [BW Trainer Kit (Zoroark)]":                                                                "98713",
	"Pikachu - PW - World Collection - Holo Promo - French":                                                      "215159",
	"Pikachu - PW - World Collection - Holo Promo - German":                                                      "215158",
	"Pikachu - PW - World Collection - Holo Promo - Italian":                                                     "215154",
	"Pikachu - PW - World Collection - Holo Promo - Korean":                                                      "215155",
	"Pikachu - PW - World Collection - Holo Promo - Polish":                                                      "215160",
	"Pikachu - PW - World Collection - Holo Promo - Portuguese":                                                  "215161",
	"Pikachu - PW - World Collection - Holo Promo - Spanish":                                                     "215156",
	"Pikachu Libre - 30/30 - [XY Trainer Kit: Pikachu Libre & Suicune (Pikachu Libre)]":                          "118820",
	"Pokmon Communication - 22/30 - [XY Trainer Kit (Gyarados)]":                                                 "88221",
	"Pokmon Communication - 27/30 - [XY Trainer Kit (Gyarados)]":                                                 "88222",
	"Pokémon Collector - 27/30 - [XY Trainer Kit (Raichu)]":                                                      "88219",
	"Porygon2 - 49/106 - Promotional - Holo Prerelease Promo":                                                    "232870",
	"Potion - 10/12 - Common":                                                                                    "88340",
	"Potion - 23/30 - [BW Trainer Kit (Excadrill)]":                                                              "98730",
	"Potion\u00a0- 127/149 - Uncommon - Pikachu Stamp [BA01-20]":                                                 "219160",
	"Psychic Energy - 2006 League Promo":                                                                         "125658",
	"Psychic Energy - 2010 Crosshatch Holo Play! Pokemon Promo":                                                  "167129",
	"Psychic Energy - 2011 Crosshatch Holo Play! Pokemon Promo":                                                  "136751",
	"Psychic Energy - Common [SWSH1]":                                                                            "208037",
	"Pumpkaboo - 18/30 - [XY Trainer Kit (Noivern)]":                                                             "98013",
	"Rhyhorn - 23/30 - [XY Trainer Kit (Latios)]":                                                                "98372",
	"Sceptile - Theme Deck - 10/100 - Rare Holo [dp7-10]":                                                        "123628",
	"Scizor - 94/149 - Promo [Blister Pack] [BW7MSP-94]":                                                         "227093",
	"Scraggy - 67/108 - Promotional - Mirror Reverse Holo Black & White Variety BListers Exclusive":              "739639",
	"Shinx - 98/130 - Promo [City Championships] [DP1MSP-98]":                                                    "213022",
	"Skarmory [FB] - 83 - Promotional - Crosshatch Holo Pokemon League Thorton Season 2010":                      "178010",
	"Snubbull - 90/149 - Promo [Build-A-Bear Workshop] [SM1MSP-90]":                                              "230942",
	"Solrock - 26/30 - [XY Trainer Kit (Latios)]":                                                                "98366",
	"Suicune - 30/122 - Promo [Blister Pack] [XY10MSP-30]":                                                       "173107",
	"Super Scoop Up - 83 - Promotional - Crosshatch Holo Spring 2011 Player Rewards":                             "261732",
	"Swirlix - 9/12 - Promo [mcd13-9]":                                                                           "110414",
	"Sylveon - 30/30 - [XY Trainer Kit (Foil)]":                                                                  "97995",
	"Team Galactic's Invention G-109 SP-Radar - 96 - Promotional - Crosshatch Holo Players Rewards Program 2011": "260886",
	"Tierno - 29/30 - [XY Trainer Kit: Pikachu Libre & Suicune (Suicune)]":                                       "118857",
	"Timburr - 29/30 - [BW Trainer Kit (Excadrill)]":                                                             "98686",
	"Treecko - 24/30 - [XY Trainer Kit (Latias)]":                                                                "98341",
	"Trevenant - 015/192 - Promo [Trick or Trade BOOster] [swsh2msp-015]":                                        "283793",
	"Typhlosion - Holo Rare - 32/123 - Rare [hgss1-32]":                                                          "125038",
	"Tyranitar - 30/100 - Promo [Theme Deck Exclusive] [DP7MSP-30]":                                              "125079",
	"Upper Energy - 102 - Promotional - Crosshatch Holo Player Rewards Program 2009":                             "489693",
	"Volkner's Philosophy - 98/111 - Pokemon League Promo - Player Rewards Program 2009":                         "246417",
	"Water Energy - 2006 League Promo":                                                                           "125659",
	"Water Energy - 2009 Pokemon Organized Play Promo":                                                           "153253",
	"Water Energy - 2011 Crosshatch Holo Play! Pokemon Promo":                                                    "136757",
	"Water Energy - Common [SWSH1]":                                                                              "208038",
	"Water Energy - Promotional - 2010 Crosshatch Holo Play! Pokemon Promo":                                      "153274",
	"Weedle - 1/12 - Promo [mcd13-1]":                                                                            "110406",
	"Zoroark - 73/146 - Promo [Blister Pack] [XY1MSP-73]":                                                        "153310",
}

// yugiohProducts are the Yu-Gi-Oh! titles the export sends without an id.
var yugiohProducts = map[string]string{
	"Cyber Dragon - MF03-EN010 - Normal Parallel Rare": "158248",
	"Cynet Codec - LOD2-EN003 - Unknown Rarity":        "197571",
	"Skull Flame - WB01-EN002 - Super Rare":            "81816",
}

// riftboundProducts are the Radiance promo runes, which the export sends
// without an id: each is the product of the set's own rune of the same number.
var riftboundProducts = map[string]string{
	"Fury Rune (Radiance) - R01b [Riftbound Organized Play Promotional Cards] [Foil]":  "732648",
	"Calm Rune (Radiance) - R02b [Riftbound Organized Play Promotional Cards] [Foil]":  "732647",
	"Mind Rune (Radiance) - R03b [Riftbound Organized Play Promotional Cards] [Foil]":  "732646",
	"Body Rune (Radiance) - R04b [Riftbound Organized Play Promotional Cards] [Foil]":  "732643",
	"Chaos Rune (Radiance) - R05b [Riftbound Organized Play Promotional Cards] [Foil]": "732644",
	"Order Rune (Radiance) - R06b [Riftbound Organized Play Promotional Cards] [Foil]": "732645",
}

// pinProducts sets the product the tables name on the rows they list, before
// the finishes each product is quoted in are read.
func pinProducts(game matcher.Game, rows []Row) {
	var pins map[string]string
	switch game {
	case matcher.GamePokemon:
		pins = pokemonProducts
	case matcher.GameYuGiOh:
		pins = yugiohProducts
	case matcher.GameRiftbound:
		pins = riftboundProducts
	}
	for i := range rows {
		id, found := pins[rows[i].DisplayTitle]
		if found {
			rows[i].TCGplayerID = id
		}
	}
}

// magicSets are the set codes the store writes that the datastore files under
// others: Revised's foreign copies, which sit in sets of their own, and the
// Fourth Edition and Foreign Black Border copies of each language.
var magicSets = map[string][]string{
	"3ED":  {"FWBDE", "FWBFR", "FWB"},
	"4BBc": {"4BBZHT"},
	"4BBj": {"4BB"},
	"4BBk": {"4BBKO"},
	"4BBp": {"4BBPT"},
	"4BBs": {"4BBES"},
	"FBBf": {"FBBFR"},
	"FBBg": {"FBBDE"},
	"FBBi": {"FBB"},
}

// magicNumbers are the collector numbers the store writes without the suffix
// the datastore files them under, or with a zero it leaves out, by set code
// and number.
var magicNumbers = map[string]string{
	"SCH 23":       "23e",
	"PMEI 2026-09": "2026-9",
}

// siblingIDs are the TCGplayer ids the store files a product under that name
// a sibling of it: the product each is, applied while the name lacks the word
// naming the sibling. The row's own Cardmarket id names the product.
var siblingIDs = map[string]struct{ product, sibling string }{
	"245376": {"242434", "Center"}, // Evolving Skies trainer box, not the Pokemon Center one
	"245352": {"242443", "Center"},
	"678690": {"679041", "Event"}, // Spiritforged Pre-Rift Kit, not the Event Kit
	"91361":  {"235095", "Box"},   // Lord of the Tachyon Galaxy pack, not the box
}

// namedIDs are the TCGplayer ids of the sealed titles the export files under
// no id, or under another product's.
var namedIDs = map[string]string{
	// The store gives each of these two drops the other's id.
	"Secret Lair Drop Series - Artist Series: Sam Burley":                "480474",
	"Secret Lair Drop Series - Artist Series: Sam Burley - Foil Edition": "480473",

	"Disney Lorcana: Hyperia City - Gift Box - Beast": "719729",
	"Disney Lorcana: Hyperia City - Prerelease Pack":  "706245", // its page calls it the prerelease box

	"Pokémon TCG: League Battle Deck - Mega Greninja EX":                                                 "718643",
	"Pokémon TCG: Mega Evolution - Delta Reign - Blister Pack - Checklane Blister - Spritzee Promo Card": "712108",
	"Pokémon TCG: Mega Evolution - Delta Reign - Blister Pack - Three Boosters - Seel Promo Card":        "712093",
	"Pokémon TCG: Mega Evolution - Delta Reign - Booster Pack":                                           "712099",
	"Pokémon TCG: Scarlet & Violet - Black Bolt & White Flare - Heavy Hitters Premium Collection":        "668632",

	"Riftbound: League of Legends TCG: Radiance - Showdown Deck - Evelynn VS Seraphine": "711368",
}

// sealedNames spell the titles sealedName's rules do not reach the way the
// datastore does.
var sealedNames = map[string]string{
	"Secret Lair Drop Series - Look at the Kitties - Foil Edition":                    "Secret Lair Drop LOOK AT THE KITTIES",
	"Secret Lair Drop Series - Rise of the Polygons | Extra Life 2026 - Foil Edition": "Secret Lair Drop Rise of the Polygons Foil",
	"Secret Lair Drop Series - Secret Lair Countdown Kit: Marvel's History of Heroes": "Secret Lair Countdown Marvel's History of Heroes",
	"Secret Lair Drop Series - Secret Lair x Marvel: Hulk SMASH! - Foil Edition":      "Secret Lair Drop Marvel's Hulk SMASH! Foil",
	"Starter 2000 Two-Player Starter Set":                                             "Starter 2000 Two Player Starter Game",
}

// pokemonSeries are the series a sealed Pokemon title opens with, which the
// set's name leaves out.
var pokemonSeries = []string{"Mega Evolution", "Scarlet & Violet", "Sword & Shield", "Sun & Moon"}

// notCarriedRe matches the sealed titles no catalog lists: a prerelease kit of
// two guilds, the theme decks of Mirage block and a deck sold with a video.
var notCarriedRe = regexp.MustCompile(`^Dragon's Maze Prerelease Kit - \w+/\w+$|` +
	`^(Mirage|Visions|Weatherlight) Preconstructed Theme Deck - |Limited Edition Video and Deck - `)
