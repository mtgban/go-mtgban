package tcgplayer

import (
	"errors"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
	"github.com/mtgban/go-tcgplayer"
)

// productOverrides answers, by the catalog's own product id, the printing a
// listing the wording cannot place on its own belongs to: an edition the
// wording never names (the League and Player Rewards token cycles, the
// 30th Anniversary promos each sharing a name with several editions) or a
// catalog Number field that counts a position within a promo wave rather
// than spelling the real collector number (the League tokens that reuse a
// generic set code, the two Mythic Edition Construct tokens, the WPN &
// Gateway and Unique and Miscellaneous Promos one-offs). An empty Number
// leaves whatever the wording and the rest of Preprocess already settled
// on.
var productOverrides = map[int]struct{ Edition, Number string }{
	// Serra Angel
	284951: {"P30A", ""},
	284923: {"P30H", ""},
	284921: {"P30H", ""},
	// Shivan Dragon
	515925: {"P30T", ""},
	284937: {"P30H", ""},
	284939: {"P30H", ""},

	// Magic Player Rewards / League token cycles
	78614:  {"MPR", ""},
	78617:  {"MPR", ""},
	78618:  {"MPR", ""},
	78621:  {"MPR", ""},
	78632:  {"MPR", ""},
	78622:  {"PR2", ""},
	78631:  {"PR2", ""},
	78636:  {"PR2", ""},
	78615:  {"P03", ""},
	78623:  {"P03", ""},
	78630:  {"P03", ""},
	78613:  {"P04", ""},
	78633:  {"P04", ""},
	78417:  {"L12", ""},
	78444:  {"L13", "1"},
	78526:  {"L13", ""},
	82612:  {"L13", "4"},
	108434: {"L14", ""},
	108436: {"L13", ""},
	108437: {"L14", ""},

	// A catch-all promo shelf's own Number counts a position on that
	// shelf, not the printing's collector number
	589737: {"PURL", "2"},       // Counterspell
	638515: {"PMEI", "2025-26"}, // Zidane, Tantalus Thief
	693062: {"PW26", "16"},      // Wood Elves
	693063: {"PURL", "2026-1"},  // Tom, Bert, and William
	695512: {"PMEI", "2026-12"}, // Turtle Lair
	177063: {"MED", "G3"},       // Construct token, Defender
	184417: {"MED", "R1"},       // Construct token, +1/+1 per artifact

	// Sold from the Oversize shelf, which two sets answer for - the
	// wording names the ordinary edition the card first shipped in, not
	// either oversized sheet, and nothing about it favors the right one
	// of the two over the other
	232237: {"P11", "96"}, // Glissa, the Traitor

	// Unique and Miscellaneous Promos names none of these on its own; each
	// was a lone card-name rule pinning the one bundle promo the shelf
	// sells under that name, same shape as the shelf's other one-offs.
	// Gala Greeters is the exception with more than one: the shelf sells
	// it in eleven languages, one id per language, and the collector
	// number is what tells them apart once the set is known
	207058: {"THB", "352"}, // Arasta of the Endless Web
	236058: {"STX", "377"}, // Archmage Emeritus
	239423: {"MH2", "492"}, // Yusri, Fortune's Flame
	252865: {"VOW", "404"}, // Sigarda's Summons
	268367: {"SNC", "450"}, // Gala Greeters (English)
	268368: {"SNC", "460"}, // Gala Greeters (Spanish)
	268369: {"SNC", "459"}, // Gala Greeters (Russian)
	268370: {"SNC", "458"}, // Gala Greeters (Portuguese)
	268371: {"SNC", "457"}, // Gala Greeters (Korean)
	268373: {"SNC", "455"}, // Gala Greeters (Italian)
	268374: {"SNC", "456"}, // Gala Greeters (Japanese)
	268375: {"SNC", "453"}, // Gala Greeters (German)
	268376: {"SNC", "454"}, // Gala Greeters (French)
	268377: {"SNC", "452"}, // Gala Greeters (Chinese Traditional)
	268378: {"SNC", "451"}, // Gala Greeters (Chinese Simplified)
}

// japanesePromoSheet answers the sheet of Japanese promo tokens a listing
// belongs to, and an empty string for anything that is not one of them. The
// wording names the set when the token is shelved beside every other set's
// promos, and the edition names it when the token is sold under the set it
// came with. A sheet the datastore does not carry answers for nothing.
func japanesePromoSheet(b *matcher.Backend, wording, edition string) string {
	if !strings.Contains(wording, "JP") || !strings.Contains(wording, "Exclusive") {
		return ""
	}
	for _, field := range strings.Fields(wording) {
		if field == "JP" || field == "Exclusive" {
			continue
		}
		if set, err := b.GetSet("W" + field); err == nil && set.Type == "token" {
			return set.Code
		}
	}
	parent, err := b.GetSetByName(edition)
	if err != nil {
		return ""
	}
	if set, err := b.GetSet("W" + parent.Code); err == nil && set.Type == "token" {
		return set.Code
	}
	return ""
}

// Preprocess turns a catalog product into the card description the matcher
// takes, splitting TCGplayer's name into a name and its qualifiers and
// resolving the group id through editions. It reports an error for the
// products that are not cards.
func Preprocess(b *matcher.Backend, product *tcgplayer.Product, editions map[int]string) (*matcher.InputCard, error) {
	cardName, variant := GetProductNameAndVariant(product)

	number := GetProductNumber(product)
	edition := editions[product.GroupID]

	// The catalog sells several kinds of insert the datastore never carries:
	// the helper cards a double-faced card ships with, the letter cards of a
	// countdown kit, the theme cards naming a Jumpstart deck, the biography
	// and blank cards filling out a World Championship deck. A row for one of
	// them has nothing to match rather than a name to fix.
	switch {
	case strings.HasPrefix(product.Name, "Helper Card"),
		strings.HasPrefix(product.Name, "Letter Card"),
		strings.HasSuffix(cardName, "Advertisement Card"),
		strings.HasSuffix(cardName, "Alignment Card"),
		strings.HasSuffix(cardName, "Biography Card"),
		strings.HasSuffix(cardName, "Blank Card"),
		strings.HasSuffix(cardName, "Game Code Card"),
		strings.HasSuffix(cardName, "Helper Card"),
		strings.HasSuffix(cardName, "Insert Card"),
		strings.HasSuffix(cardName, "Reminder Card"),
		strings.HasSuffix(cardName, "Rules Card"),
		strings.HasSuffix(cardName, "Theme Card"):
		return nil, errors.New("unsupported")
	}

	// Unsupported cards depending on their variant
	switch cardName {
	case "Elvish Vanguard":
		if strings.Contains(variant, "Spanish") ||
			strings.Contains(variant, "French") ||
			strings.Contains(variant, "Italian") {
			return nil, errors.New("non english")
		}
	case "Tamiyo's Journal":
		if edition == "Shadows over Innistrad" {
			_, found := magic.VariantsTable[edition][cardName][strings.ToLower(variant)]
			if !found {
				return nil, errors.New("non english")
			}
		}
	case "Tarmogoyf":
		if variant == "JP Exclusive" {
			variant = ""
		}
	case "Scrounging Deathclaw":
		cardName = "Tarmogoyf"
	case "Emblem":
		// The catalog names an emblem for the planeswalker that makes it,
		// "Emblem - Sorin, Lord of Innistrad", and the datastore the other
		// way round. Say it the datastore's way before the token handling
		// below replaces the variant with the collector number, and only
		// when the datastore answers to it: a few emblems are filed under
		// the bare name the catalog puts after the dash.
		if variant != "" {
			named := variant + " Emblem"
			if _, err := b.Printings4Card(named); err == nil {
				cardName, variant = named, ""
			} else if _, err := b.Printings4Card(variant); err == nil {
				cardName, variant = variant, ""
			}
		}
	default:
		if strings.Contains(variant, "JP Amazon Exclusive") ||
			strings.Contains(variant, "SEA Exclusive") ||
			strings.Contains(variant, "JP WonderGOO Exclusive") ||
			strings.Contains(variant, "JP Hareruya Exclusive") {
			return nil, errors.New("unofficial")
		} else if isToken(product) && strings.Contains(product.CleanName, "Double") {
			// A two-sided token sheet's product is named "A // B Double-
			// Sided Token" - a real pairing, not a data error, but neither
			// half's own name is unique in its set, so the product id is
			// the whole identity here. Resolve by it (matcher mints a
			// combined entity keyed to it when the pairing survives its
			// own exclusion checks, matcher/magic/tokenpairs.go) and
			// refuse only what the datastore does not carry.
			id := strconv.Itoa(product.ProductID)
			if b.ConvertID(matcher.IDSpaceTCGplayer, id) == "" {
				return nil, errors.New("no derived pairing for this id")
			}
			return &matcher.InputCard{ID: id}, nil
		} else if strings.Contains(edition, "Tales of Middle-earth") && strings.HasSuffix(cardName, "Scene") {
			return nil, errors.New("unsupported")
		}
	}

	ogVariant := variant
	switch edition {
	case "Portal":
		switch cardName {
		case "Blaze":
			switch variant {
			case "CS Alternate Art":
				variant = "118†s"
			case "Starter Deck CS Alternate Art":
				variant = "118s"
			case "Flavor Text":
				variant = "118"
			default:
				variant = "118†"
			}
		case "Warrior's Charge",
			"Raging Goblin",
			"Anaconda",
			"Elite Cat Warrior",
			"Monstrous Growth":
			if variant == "Flavor Text" {
				variant = ""
			} else if variant == "" {
				variant = "Reminder Text"
			}
		case "Hand of Death":
			// Variants are fine as is
		case "Armored Pegasus",
			"Bull Hippo",
			"Cloud Pirates",
			"Feral Shadow",
			"Snapping Drake",
			"Storm Crow":
			if variant == "Reminder Text" {
				edition = "Portal Demo Game"
			}
		}
	case "Alliances",
		"Portal Second Age":
		if variant == "" {
			variant = number
			// Missing everything
			if cardName == "Awesome Presence" {
				variant = "arms spread"
			}
		}
	case "Fallen Empires":
		if variant == "" {
			fixup, found := map[string]string{
				"Armor Thrull":           "33a",
				"Basal Thrull":           "34a",
				"Elven Fortress":         "65a",
				"Elvish Hunter":          "67a",
				"Elvish Scout":           "68a",
				"Farrel's Zealot":        "3a",
				"Goblin Chirurgeon":      "54a",
				"High Tide":              "18a",
				"Homarid":                "19a",
				"Icatian Infantry":       "7a",
				"Icatian Moneychanger":   "10a",
				"Merseine":               "23a",
				"Orcish Veteran":         "62a",
				"Order of Leitbur":       "16c",
				"Order of the Ebon Hand": "42a",
				"Spore Cloud":            "72a",
				"Thorn Thallid":          "80a",
				"Tidal Flats":            "27a",
				"Vodalian Mage":          "30a",
			}[cardName]
			if found {
				variant = fixup
			}
		}
	case "Homelands":
		num := number
		fixup, found := map[string]string{
			"Abbey Matron":    "2",
			"Aliban's Tower":  "61",
			"Ambush Party":    "63",
			"Anaba Bodyguard": "66",
			"Anaba Shaman":    "67",
			"Carapace":        "84",
			"Cemetery Gate":   "44",
			"Reef Pirates":    "",
		}[cardName]
		if found {
			num = fixup
		}
		if variant == "" {
			variant = num + "a"
		} else if variant == "Version 2" {
			variant = num + "b"
		}
	case "Media Promos":
		switch cardName {
		case "Nalathni Dragon":
			if variant == "Redemption Program" {
				edition = variant
			}
		case "Duress":
			if variant == "IDW Comics 2014" {
				edition = "PIDW"
			}
		case "Stocking Tiger":
			variant = "misprint"
		case "Sword of Dungeons & Dragons":
			edition = "H17"
		case "Llanowar Elves":
			edition = "PDMU"
		case "Sleight of Hand", "Lay Down Arms", "Cut Down":
			edition = "PLG24"
		case "Anti-Venom, Horrifying Healer", "Spectacular Spider-Man",
			"Colonel John Jameson", "Iron Spider, Stark Upgrade":
			edition = "LMAR"
		case "Sokka, Bold Boomeranger":
			edition = "PF25"
		default:
			if strings.Contains(variant, "SDCC") {
				edition = "SDCC"
			}
		}
	case "Play Promos":
		switch cardName {
		case "Spider-Ham, Peter Porker", "Carnage, Crimson Chaos", "Mary Jane Watson":
			edition = "PW25"
		case "Spectacular Spider-Man":
			edition = "PSPL"
		}
	case "Prerelease Cards":
		switch cardName {
		case "Lu Bu, Master-at-Arms":
			if variant == "Japan 4/29/99" {
				variant = "April"
			} else if variant == "Singapore 7/4/99" {
				variant = "July"
			}
		case "Beast of Burden":
			if variant == "No Date" {
				variant = "misprint"
			}
		}
	case "Junior Series Promos":
		if variant == "Japan Junior Tournament" {
			edition = "PJJT"
		} else {
			switch cardName {
			case "Sakura-Tribe Elder":
				switch variant {
				case "Super Series":
					edition = "PSUS"
				case "Junior Super Series":
					edition = "PJSE"
					// Left in, the variant is read as PSUS's own name
					variant = ""
				}
			case "Royal Assassin":
			default:
				if len(b.MatchInSet(cardName, "PSUS")) == 1 {
					edition = "PSUS"
				}
			}
		}
	case "Judge Promos":
		switch cardName {
		case "Demonic Tutor":
			if variant == "" {
				variant = "2008"
			} else if variant == "J20" {
				variant = "2020"
			}
		case "Vampiric Tutor":
			if variant == "" {
				variant = "2000"
			} else if variant == "J18" {
				variant = "2018"
			}
		case "Wasteland":
			if variant == "" {
				variant = "2010"
			}
		}
	case "Unique and Miscellaneous Promos":
		for _, ext := range product.ExtendedData {
			if ext.Name == "OracleText" && strings.Contains(ext.Value, "Heroes of the Realm") {
				edition = "Heroes of the Realm"
				break
			}
		}

		switch cardName {
		case "Fiendish Duo":
			edition = "PKHM"
		case "Serra Angel":
			if variant == "" {
				edition = "PWOS"
			} else if variant == "25th Anniversary Exposition" {
				edition = "PDOM"
			}
		case "Moraug, Fury of Akoum", "Ox of Agonas", "Angrath, the Flame-Chained", "Tahngarth, First Mate":
			if strings.Contains(variant, "JP Exclusive") {
				return nil, errors.New("non-english")
			}
		case "Yuriko, the Tiger's Shadow":
			if variant == "" {
				edition = "PL22"
			}
		case "Relentless Rats":
			if strings.Contains(variant, "Italian") {
				return nil, errors.New("non-english")
			}
		case "Lotus Petal":
			edition = "P30M"
		case "Tishana's Tidebinder", "Brotherhood's End":
			if variant == "JP Exclusive" {
				edition = "pjsc"
				variant = ""
			}
		case "Ultimecia, Temporal Threat", "Lightning, Security Sergeant",
			"Cloud, Planet's Champion", "Sephiroth, Planet's Heir", "Kaalia of the Vast":
			if variant == "Costco Bundle" {
				edition = "PMEI"
			}
		case "Peter Parker":
			edition = "PMEI"
		case "J. Jonah Jameson":
			edition = "PF25"
		case "Iroh, Grand Lotus":
			edition = "PMEI"
		case "Lightning Bolt":
			edition = "PW26"
		default:
			if variant == "JP Exclusive Summer Vacation" && len(b.MatchInSet(cardName, "PL21")) == 0 {
				edition = "PSVC"
			} else if isToken(product) && strings.Contains(variant, "JP") && strings.Contains(variant, "Exclusive") {
				// Six sets print a sheet of Japanese promo tokens, each
				// filed under a W before the set's own code, and every
				// one is sold from this same group, so the qualifier is
				// what tells them apart - "JP WOE Exclusive". Dominaria
				// United printed the first and names no set at all, so it
				// answers for the bare form; a code naming no sheet is
				// refused rather than guessed at, because a wrong id here
				// overwrites a right one upstream.
				named := false
				edition = ""
				for _, field := range strings.Fields(variant) {
					if field == "JP" || field == "Exclusive" {
						continue
					}
					named = true
					set, err := b.GetSet("W" + field)
					if err == nil && set.Type == "token" {
						edition = set.Code
						break
					}
				}
				if edition == "" {
					if named {
						return nil, errors.New("unknown token sheet")
					}
					edition = "WDMU"
				}
			}
		}
	case "Pro Tour Promos":
		switch cardName {
		case "Char":
			edition = "P15A"
		case "Gideon, Ally of Zendikar", "Selfless Spirit", "Thraben Inspector":
			edition = "PRCQ"
		case "Thing in the Ice":
			edition = "PR23"
		case "Snapcaster Mage":
			if variant == "Regional Championship Qualifiers 2023" {
				edition = variant
			}
		case "Sauron, the Dark Lord":
			edition = "LTR"
			variant = "301"
		case "Gandalf the White":
			edition = "LTR"
			variant = "299"
		default:
			for _, code := range []string{"PR23", "SLP"} {
				cards := b.MatchInSet(cardName, code)
				if len(cards) > 0 {
					edition = cards[0].SetCode
					variant = cards[0].Number
					break
				}
			}
		}
	case "Battle for Zendikar",
		"Oath of the Gatewatch":
		if magic.IsBasicLand(cardName) {
			if cardName == "Wastes" && variant == "" {
				variant = "183a"
			} else if !strings.HasSuffix(product.CleanName, "Full Art") {
				variant += "a"
			}
		}
	case "Standard Showdown Promos":
		switch variant {
		case "Rebecca Guay":
			edition = "PSS2"
		case "Alayna Danner", "Alayna Danner 2018":
			edition = "PSS3"
		case "Samuele Bandini", "Piotr Dura", "Alayna Danner 2024", "Lucas Graciano", "Alexander Forssberg":
			edition = "PSS4"
		case "Year of the Dragon 2024":
			edition = "PL24"
		case "Year of the Snake 2025":
			edition = "PL25"
		default:
			edition = "PSS1"

			// The shelf sells one set per year and the older ones stay on
			// it, so each new promo set has to be named here. A card the
			// shelf's own set carries is already right.
			for _, tag := range []string{
				"PCBB", "PSS5", "PW26", "PSPL", "PPRO",
			} {
				if len(b.MatchInSet(cardName, tag)) > 0 {
					edition = tag
				}
			}
		}
	case "World Championship Decks":
		// Typo
		variant = strings.Replace(variant, "SD", "SB", 1)

		// These do not exist
		if (cardName == "Red Elemental Blast" && variant == "1996 George Baxter 4ED") ||
			(cardName == "Island" && variant == "2002 Raphael Levy 7ED 337") {
			return nil, errors.New("does not exist")
		}
		// Try parsing the rightmost portion of the data, by looking up
		// any recurring tag available in the VariantsTable
		for _, code := range []string{"FEM", "4ED", "TMP"} {
			if strings.Contains(variant, code) {
				fields := matcher.Cut(variant, code)
				// Clean up by removing the set code and the option sideboard tag
				vars := strings.TrimPrefix(fields[1], code)
				vars = strings.TrimSpace(vars)
				vars = strings.TrimPrefix(vars, "SB")
				vars = strings.TrimSpace(vars)
				vars = strings.ToLower(vars)

				if vars != "" {
					set, _ := b.GetSet(code)

					tag := magic.VariantsTable[set.Name][cardName][vars]
					if tag != "" {
						variant += " " + tag
					}
				}
				break
			}
		}
	case "Launch Party & Release Event Promos":
		if magic.IsBasicLand(cardName) {
			edition = "Ravnica Weekend"
		}
		switch cardName {
		case "Shivan Dragon":
			if variant == "Moscow 2005" {
				edition = "P9ED"
			}
		}
	case "Renaissance":
		if strings.Contains(variant, "French") || strings.Contains(variant, "German") {
			return nil, errors.New("non english")
		}
		if strings.HasSuffix(variant, "Italian") {
			edition = "Rinascimento"
			variant = strings.TrimSuffix(variant, " Italian")
			variants := strings.Split(variant, "\" ")
			if len(variants) > 1 {
				variant = variants[1]
			}
		}
	case "WMCQ Promo Cards":
		switch cardName {
		case "Arcbound Ravager":
			edition = "PPRO"
		}
	case "Kaladesh":
		if variant == "17/264" || variant == "Reprint" {
			variant = "Intro Pack"
		}
	case "Secret Lair Drop Series":
		variant = number
		switch cardName {
		case "Plains // Battlefield Forge":
			cardName = "Battlefield Forge"
			variant = "669"
		case "Hadoken":
			cardName = "Lightning Bolt"
			variant = "675"
		case "Zndrsplt, Eye of Wisdom", "Okaun, Eye of Chaos":
			variant = ogVariant
		case "Counterspell":
			if ogVariant == "SL PLAYTEST" {
				variant = "SCTLR"
			} else if ogVariant == "0002" {
				edition = "PURL"
				variant = "9"
			}
		default:
			// Preserve all etched/galaxy/rainbow foil properties
			if strings.Contains(ogVariant, "Foil") {
				variant += " " + ogVariant
			}
		}
	case "AFR Ampersand Promos":
		variant = number + "a"
	case "WPN & Gateway Promos":
		switch cardName {
		case "Mind Stone":
			edition = "DCI"
			if variant == "2021" {
				edition = "PW21"
			}
		case "Orb of Dragonkind":
			variant = "J" + number
		}
	case "Game Day & Store Championship Promos":
		// Using Contains since reskinned cards might have the original card name there
		if strings.Contains(variant, "Winner") || strings.Contains(variant, "Top 8") {
			return nil, errors.New("untracked")
		}
	case "Special Occasion":
		if len(b.MatchInSet(cardName, "PCEL")) == 1 {
			edition = "PCEL"
		} else if len(b.MatchInSet(cardName, "HHO")) == 1 {
			edition = "HHO"
		} else {
			return nil, errors.New("untracked")
		}
	case "Unfinity":
		// Skip attractions, number is incorrect
		if !strings.Contains(variant, "-") {
			variant = number
		}
	case "Murders at Karlov Manor":
		num := number

		if num != "" && variant != "a" && variant != "b" {
			variant = num
		}
	case "The List Reprints":
		// A number with a dash is garbled ("7-Jun"), and the qualifier
		// names those printings on its own
		if !strings.Contains(number, "-") {
			variant = number + " " + variant
		}
		if variant == "50 Full Art" {
			variant = "Game Day"
		}
	case "Kaldheim":
		if cardName == "Harald, King of Skemfar" && variant == "JP Exclusive" {
			edition = "PMEI"
			variant = ""
		}
	case "MagicFest Cards":
		switch cardName {
		case "Lightning Bolt":
			edition = "PF19"
			if variant == "Future Sight" {
				edition = "PF25"
			}
		case "Arcane Signet":
			vars, found := magic.VariantsTable["30th Anniversary Misc Promos"]["Arcane Signet"][strings.ToLower(variant)]
			if found {
				variant = vars
				edition = "P30M"
			}
		case "Counterspell":
			edition = "PF24"
			if variant == "Retro Frame" {
				edition = "PF26"
			}
		case "The First Sliver", "Serra the Benevolent", "Ponder",
			"Ugin, the Spirit Dragon", "Sliver Hive",
			"The Ur-Dragon", "Scourge of Valkas":
			cards := b.MatchInSet(cardName, "PF25")
			if len(cards) > 0 && (number == "3" || number == "2" || number == "1") {
				edition = "PF25"
				variant = cards[0].Number
			}
		}
	case "Fourth Edition",
		"Revised Edition",
		"Mirage",
		"Tempest",
		"Planechase 2012",
		"Anthologies",
		"Deckmasters Garfield vs Finkel",
		"Duel Decks: Anthology",
		"International Edition",
		"Collector's Edition",
		"Duel Decks: Jace vs. Chandra",
		"Revised Edition (Foreign Black Border)",
		"Revised Edition (Foreign White Border)",
		"Fourth Edition (Foreign Black Border)",
		"Unstable",
		"Shadows over Innistrad",
		"War of the Spark",
		"Modern Horizons",
		"30th Anniversary Promos",
		"Universes Beyond: Warhammer 40,000",
		"The Brothers' War: Retro Frame Artifacts",
		"Mystery Booster Cards",
		"Planeshift",
		"": // cosmetic
		// Variants are fine as is
	case "Oversize Cards":
		// The catalog shelves every oversized card together and names the
		// set it came from in the wording - "Interplanar Tunnel (Planechase
		// Anthology)" - which is the only thing telling one shelf-mate from
		// another, the number being the same in both. Keep it, and fall
		// back to the number for the ones sold without any wording.
		if variant == "" {
			variant = number
		}
	default:
		num := number

		if num != "" && matcher.ExtractYear(variant) == "" {
			variant = num
		}
	}

	if isToken(product) && edition != "Unfinity" {
		// Strip pw/tou numbers that could be misinterpreted as numbers
		if strings.Contains(variant, "/") {
			variant = ""
		}
		// If number is available, use it as it's usually accurate
		num := number
		if num != "" {
			variant = num
		}
		// Six sets print a sheet of Japanese promo tokens, each filed under
		// a W before the set's own code. A sheet sold among the promos of
		// every set at once names its set in the wording - "JP WOE
		// Exclusive" - and one sold under the set it came with names
		// nothing, leaving the edition to say which sheet is meant.
		if sheet := japanesePromoSheet(b, ogVariant, edition); sheet != "" {
			edition = sheet
		}

		// A two-sided token sheet prints two collector numbers, one per
		// face, so this product's own is spelled "A // B" - a real pairing,
		// not a data error, but the wording alone cannot say which pairing:
		// the same name pairs with several different partners across a
		// sheet, and neither face's own name is unique in its set. The
		// product id is the whole identity here; matcher mints a
		// combined entity keyed to it when the pairing survives its own
		// exclusion checks (matcher/magic/tokenpairs.go), so resolve by
		// id and refuse only what the datastore does not carry.
		rawNum := RawProductNumber(product)
		if strings.Contains(rawNum, "//") {
			id := strconv.Itoa(product.ProductID)
			if b.ConvertID(matcher.IDSpaceTCGplayer, id) == "" {
				return nil, errors.New("no derived pairing for this id")
			}
			return &matcher.InputCard{ID: id}, nil
		}
	}

	// Special tags and finishes
	for _, tag := range []string{"misprint", "serial", "etched", "retro frame"} {
		if strings.Contains(strings.ToLower(ogVariant), tag) && !strings.Contains(strings.ToLower(variant), tag) {
			if variant != "" {
				variant += " "
			}
			variant += tag
		}
	}
	// Need to erase any previously added numbers number that may confuse the assignment
	if strings.Contains(strings.ToLower(ogVariant), "display commander") {
		variant = ogVariant
	}

	isFoil := strings.Contains(ogVariant, "Foil")

	// Give the id the last word over both fields, after every other pass
	// has had its say, so nothing downstream rewrites it back. An empty
	// Number leaves whatever the rest of Preprocess already settled on.
	if o, found := productOverrides[product.ProductID]; found {
		edition = o.Edition
		if o.Number != "" {
			variant = o.Number
		}
	}

	card := matcher.InputCard{
		Name:      cardName,
		Edition:   edition,
		Variation: variant,
		Foil:      isFoil,
	}

	return &card, nil
}
