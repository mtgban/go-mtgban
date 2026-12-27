package mintcard

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
)

func setCodeExists(b *matcher.Backend, code string) bool {
	_, err := b.GetSet(code)
	return err == nil
}

func nameExists(b *matcher.Backend, name string) bool {
	uuids, err := b.SearchEquals(name)
	return err == nil && len(uuids) > 0
}

var nameTable = map[string]string{
	"Godzilla, King of Monsters":             "Godzilla, King of the Monsters",
	"Tavern Ruffian // Tavern Champion":      "Tavern Ruffian // Tavern Smasher",
	"Faithbound Judge // Sinner's Judgement": "Faithbound Judge // Sinner's Judgment",
	"Mothra's Giant Cocoon":                  "Mothra's Great Cocoon",
	"rathi Berserker":                        "Aerathi Berserker",
	"Lim-Dul's Vault":                        "Lim-Dûl's Vault",
}

// name2edition maps a card on one of the promo shelves that name no set to
// the set the datastore files it in, keyed by shelf code and then by name:
// the same name on another shelf is another printing. A key may also be the
// name with its wording, "Serra Angel (25th Anniversary Convention)", or the
// promo the wording opens with, "PWFM". See shelfEdition.
var name2edition = map[string]map[string]string{
	"PMSC": {
		"Serra Angel":       "PWOS",
		"Fiendish Duo":      "PKHM",
		"Lightning Bolt":    "PW26",
		"Orb of Dragonkind": "PLG21",
		"PWCS":              "PWCS",
		"PWFM":              "PWCS",
		"PWS":               "PWCS",
		"Wood Elves":        "PW26",
		"Serra Angel (25th Anniversary Convention)": "PDOM",
	},
	"PWPN": {
		"Saheeli, the Sun's Brilliance": "PWCS",
	},
	"P30": {
		"Destroy Evil": "P30T",
		"Shivan Dragon (30th Anniversary Celebration Tokyo)": "P30T",
	},
	"PSSP": {
		"Carnage, Crimson Chaos": "PW25",
	},
}

// shelfEdition looks a promo shelf's listing up in name2edition: by its name
// and wording, by the promo the wording opens with, then by its name alone.
func shelfEdition(setCode, cardName, variant string) (string, bool) {
	promo, _, _ := strings.Cut(variant, " ")
	for _, key := range []string{cardName + " (" + variant + ")", promo, cardName} {
		edition, found := name2edition[setCode][key]
		if found {
			return edition, true
		}
	}
	return "", false
}

// codeTable maps the set codes the storefront invents onto the datastore's.
// The first four duel decks are shelved under the codes the datastore gives
// their Anthology reprints, which the storefront does not stock, and carry the
// reprints' skus, so a shelf listed here is matched by name and not by sku.
var codeTable = map[string]string{
	"DVD": "DDC",
	"EVG": "DD1",
	"GVL": "DDD",
	"JVC": "DD2",
	"PVC": "DDE",
}

// wrongSKUs are the listings that carry the sku of the listing beside them,
// keyed by listing id, so they are matched by name and not by sku.
var wrongSKUs = map[string]bool{
	"831753": true, // Relentless Rohirrim (Showcase) (Silver Foil), Rohirrim Lancer's
	"934180": true, // Mountain (295) (Full Art) foil, 290's
	"975540": true, // Storied Veteran (Showcase) (Klingon Script) (439), 429's
}

func preprocess(b *matcher.Backend, cardName, number, finish, langauge, edition, setCode string) (*matcher.InputCard, error) {
	// The double-faced helper cards a booster carries are the datastore's
	// substitute cards, filed in a set of their own beside the one they
	// came in and numbered from one: "Helper Card (9/9)" of Kaldheim is
	// card 9 of SKHM. A helper card of a set the datastore files none for
	// stays an insert below.
	if index, found := strings.CutPrefix(cardName, "Helper Card ("); found && setCodeExists(b, "S"+setCode) {
		number, _, _ = strings.Cut(strings.TrimSuffix(index, ")"), "/")
		cardName = "Double-Faced Substitute Card"
		setCode = "S" + setCode
	}
	// A sheet's own name can open on its emblem face, which the refusal
	// of emblems below must not reach
	if namesTokenSheet(cardName) {
		out, err := preprocessTokenPair(b, cardName, finish, setCode)
		if err == nil || strings.Count(cardName, "Token") > 1 || magic.NamesTwoFaces(sheetName(cardName)) {
			return out, err
		}
	}
	// The inserts a booster carries beside its cards, and the emblems the
	// datastore files with the tokens, have no printing of their own here.
	// A name the datastore carries whole is a card whatever it says:
	// Signature Slam and Emblem of the Warmind are cards, and so is any
	// Signature Spellbook - a real set, not an insert - despite carrying
	// the same word.
	if !nameExists(b, cardName) && (strings.Contains(cardName, "Theme Card") ||
		strings.Contains(cardName, "Helper Card") ||
		strings.HasPrefix(cardName, "Emblem ") ||
		(strings.Contains(cardName, "Signature") && !strings.Contains(cardName, "Signature Spellbook"))) {
		return nil, matcher.ErrUnsupported
	}
	if fixup, found := codeTable[setCode]; found {
		setCode = fixup
	}
	// 4BB was printed in Traditional Chinese alone, which the feed files
	// under its one Chinese key
	if setCode == "4BB" && langauge == "S.Chinese" {
		langauge = "Chinese Traditional"
	}
	if strings.Contains(cardName, "Complete") && strings.Contains(cardName, "Set") {
		return nil, matcher.ErrUnsupported
	}
	if strings.Contains(cardName, "Signed") {
		return nil, matcher.ErrUnsupported
	}
	if strings.Contains(cardName, "Graded") {
		return nil, matcher.ErrUnsupported
	}

	cardName = strings.Replace(cardName, ")(", ") (", -1)
	s := matcher.SplitVariants(cardName)
	cardName = s[0]
	variant := ""
	if len(s) > 1 {
		variant = strings.Join(s[1:], " ")
	}
	// Phyrexian printings are filed as English, the language named only
	// in the card's own name: "Plains (267) (Phyrexian)"
	if langauge == "English" && slices.Contains(s[1:], "Phyrexian") {
		langauge = "Phyrexian"
	}
	variant = strings.Replace(variant, "HP", "", -1)
	variant = strings.Replace(variant, "MP", "", -1)
	variant = strings.Replace(variant, "DMG", "", -1)
	variant = strings.Replace(variant, "Damaged", "", -1)
	variant = strings.TrimSpace(variant)

	fixup, found := nameTable[cardName]
	if found {
		cardName = fixup
	}
	// A promo printed under a flavor name is listed by that name with the
	// card's own in the first parenthetical: "Fatalism (Arcane Denial)".
	// A token's own parenthetical instead names the set it comes from
	// ("Goblin Soldier Token (Apocalypse)"), and that set can itself be a
	// card name - the swap is not this listing's card, so leave it alone.
	if len(s) > 1 && !strings.HasSuffix(cardName, "Token") && !nameExists(b, cardName) && nameExists(b, s[1]) {
		cardName = s[1]
		variant = strings.TrimSpace(strings.Join(s[2:], " "))
	}

	switch setCode {
	case "PMSC", "PWPN", "P30", "PSSP":
		fixup, found := shelfEdition(setCode, cardName, variant)
		if found {
			edition = fixup
			// The shelf leaves the J out of the Japanese Orbs' numbers
			if cardName == "Orb of Dragonkind" {
				variant = "J" + strings.TrimLeft(variant, "0")
			}
			// The set is the printing; a variant saying "Promo" would
			// have Match drop it and search every edition
			variant = strings.TrimSpace(strings.ReplaceAll(variant, "Play Promo", ""))
		}
	case "PMF":
		if magic.IsBasicLand(cardName) {
			edition = "PF19"
		}
	case "STA":
		if strings.Contains(variant, "Collector Booster") {
			variant += " Etched"
		}
	case "MYS":
		if variant == "Commander" {
			variant = "Commander 2011"
		}
		// Speed vs. Cunning holds no Jhoira: the List reprints the Mind
		// vs. Might one
		if cardName == "Jhoira of the Ghitu" && variant == "Duel Decks: Speed vs. Cunning" {
			variant = "Duel Decks: Mind vs. Might"
		}
	case "SLD":
		// The variant repeats the reskin names of both faces, which no
		// edition spells, so the match stops at an unknown edition.
		if cardName == "Hawkins National Laboratory" {
			variant = ""
		}
		// The Spanish flavor-name drops are English printings, and Match
		// would read the word as a language. A Spanish printing is named
		// by the feed's own language column, not by this tag.
		variant = strings.TrimSpace(strings.ReplaceAll(variant, "Spanish", ""))
		// The shelf holds the drops, the convention promos and the
		// commander decks alike, and only the card says which
		edition = setCode
		// The title's own number is the one the set holds for the name,
		// where the number field can repeat another drop's
		for _, v := range s[1:] {
			v = strings.TrimLeft(v, "0")
			_, err := strconv.Atoi(v)
			if err == nil && len(b.MatchInSetNumber(cardName, setCode, v)) == 1 {
				number = v
			}
		}
		if len(b.MatchInSet(cardName, "SLD")) == 0 && len(b.MatchInSet(cardName, "SLP")) > 0 {
			edition = "SLP"
		}
		if len(b.MatchInSet(cardName, "SLC")) == 1 {
			edition = "SLC"
			if len(b.MatchInSet(cardName, "SLD")) > 0 && matcher.ExtractYear(variant) == "" {
				edition = "SLD"
			}
		}
	default:
		if setCodeExists(b, setCode) {
			edition = setCode
		}
	}

	foil := strings.Contains(finish, "Foil") || strings.Contains(variant, "Foil")

	if strings.Contains(finish, "Prerelease") {
		variant += " Prerelease"
	}

	number = strings.TrimLeft(number, "0")
	if number != "" && len(b.MatchInSetNumber(cardName, setCode, number)) == 1 {
		variant += " " + number
	}

	// The feed tags every English-shelf listing "English", including a
	// few prints that are not - a Phyrexian one is already caught above
	// by its own parenthetical, but an Arabic or Sanskrit prerelease
	// names the language only in its variant text ("Odyssey Prerelease
	// Arabic"), and JMP's Swamp 58 does not name it at all. Passing ""
	// leaves the rest of Match's own candidate narrowing - by variant
	// text, number, or (once only one survives) English-only - to do the
	// same job an explicit "English" would, so a listing that already
	// lands keeps landing on the same printing.
	if langauge == "English" {
		langauge = ""
	}

	return &matcher.InputCard{
		Name:      cardName,
		Edition:   edition,
		Variation: variant,
		Foil:      foil,
		Language:  langauge,
	}, nil
}

// namesTokenSheet reports whether a listing names both faces of a
// two-sided token sheet, "Dog Illusion Token (3/19) // Emblem Lolth, Spider
// Queen (17/19)" among them: an emblem is a face too.
func namesTokenSheet(cardName string) bool {
	return strings.Contains(cardName, " // ") &&
		(strings.Contains(cardName, "Token") || strings.Contains(cardName, "Emblem"))
}

// sheetFaceTable maps the storefront's misspelled face names onto the
// datastore's
var sheetFaceTable = map[string]string{
	"Pentavie Token":          "Pentavite Token",
	"Tibalt, Cosmic Imposter": "Tibalt, Cosmic Impostor",
}

// sheetName spells a two-sided listing's faces the way the token pair
// helpers read them.
func sheetName(cardName string) string {
	cardName = missingSpaceBeforeParen.ReplaceAllString(cardName, "$1 $2")
	for typo, fixup := range sheetFaceTable {
		cardName = strings.Replace(cardName, typo, fixup, 1)
	}
	return cardName
}

// missingSpaceBeforeParen matches some catalog rows (measured: Commander
// 2014/2015) writing the number's own parenthetical straight against
// "Token" with no space - "Spirit Token(22/24)" - which
// magic.StripFaceWrapping (shared with every other vendor's own token-pair
// anchor) only trims starting at " (", so it would otherwise leave the
// parenthetical attached and never reduce the face down to "Spirit".
var missingSpaceBeforeParen = regexp.MustCompile(`(\S)(\(\d+(?:/\d+)?\))`)

// preprocessTokenPair resolves a two-sided token listing - one whose own
// name names both faces, sku2uuid's own TCGplayer sku lookup having found
// nothing for it or only one face - to the combined entity matcher/magic
// derives for it, anchored by the catalog's own set code (setCode is
// already the datastore's own code here, unlike the wording other vendors
// give an edition) and each face's own number.
func preprocessTokenPair(b *matcher.Backend, cardName, finish, setCode string) (*matcher.InputCard, error) {
	foil := strings.Contains(finish, "Foil")
	cardName = sheetName(cardName)

	tokenSet := setCode
	if resolved := magic.SetTokenSetCode(b, setCode); resolved != "" {
		tokenSet = resolved
	}

	for _, number := range magic.ListedFaceNumbers(cardName) {
		if uuid := magic.MatchNativeTokenPair(b, tokenSet, number, cardName); uuid != "" {
			if id, err := b.MatchID(uuid, foil); err == nil {
				return &matcher.InputCard{ID: id, Foil: foil}, nil
			}
		}
		if tcgID := magic.MatchTokenPairingBySetNumber(b, tokenSet, number, cardName, foil); tcgID != "" {
			// The partner is found by name alone, so its number may differ
			id, err := b.MatchID(tcgID, foil)
			if err == nil && magic.TokenPairAgrees(b, id, cardName) {
				return &matcher.InputCard{ID: id, Foil: foil}, nil
			}
		}
	}

	return nil, matcher.ErrUnsupported
}
