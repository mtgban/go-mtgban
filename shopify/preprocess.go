package shopify

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
	"github.com/mtgban/go-mtgban/mtgban"
)

// listing is what a shop's own spelling says about one variant.
type listing struct {
	name string

	// edition and variation are the wording of the title, for a printing the
	// codes do not name.
	edition   string
	variation string

	// groups are the brackets variation joins, one of which can be a part of
	// the name.
	groups []string

	// nameGroup is the one read so.
	nameGroup string

	// setCode and number are the codes, empty where the shop gives none.
	setCode string
	number  string

	// exact are the numbers to look up as they are, where the shop numbers
	// its cards the way the datastore does.
	exact []string

	// tcgID is TCGplayer's product id, where the shop keeps it.
	tcgID string

	// image is the address of the product's picture, which some shops name by
	// the card's id.
	image string

	// origin is the set a Mystery Booster or List card reprints.
	origin string

	// shelf marks a card on a shelf of promos from any set.
	shelf bool

	// twoSided marks a token with another on its back, numbered back where
	// the shop says.
	twoSided bool
	back     string

	foil   bool
	etched bool

	// finish is TCGplayer's name of it, in the games other than Magic.
	finish string

	grade   string
	foreign bool

	// skip marks a product to leave out: no single card, or one the title can
	// never tell from another.
	skip bool

	// signed marks a copy that is signed, altered or graded.
	signed bool

	// pictured marks a shop naming every picture by the card's id.
	pictured bool

	// checked marks a shop whose title can be another card's, and its picture
	// not.
	checked bool

	// japanese marks a foreign copy in that language, the one some arts were
	// printed in alone.
	japanese bool
}

// format reads a variant the way one family of shops spells it, reporting
// false for one it cannot.
type format func(product, variant) (listing, bool)

var (
	// "Scalding Tarn (Extended Art) [Modern Horizons 2]", which some shops
	// close with the finish or a language
	bracketTitleRE = regexp.MustCompile(`^(.+?)((?: \([^()]*\))*) \[(.+?)\]( Etched)?( Foil)?(?: \(([A-Z][A-Za-z ]+)\))?$`)

	// "MH2-478-EN-NF-1": set, number or wording, language, finish and grade
	binderSKURE = regexp.MustCompile(`^([A-Z0-9]+)-(.+)-([A-Z]{2})-([A-Z]{2})-\d+$`)

	// "MTG-ZEN-021-TTMUCGPMWP-1": set, number, a hash and the grade
	hashSKURE = regexp.MustCompile(`^MTG-([A-Z0-9]+)-(?:([^-]+)-)?(?:E?F-)?[A-Z0-9]{10}-\d+$`)

	// "MTG-LIST-ELD-77-P7GXSN49EZ-1" carries the origin too
	hashListRE = regexp.MustCompile(`^MTG-LIST-([A-Z0-9]{3,4})-([^-]+)-(?:E?F-)?[A-Z0-9]{10}-\d+$`)

	// "cc-pip-forest-325-nm-nf" opens with the set
	ccSKURE = regexp.MustCompile(`^cc-([a-z0-9]+)-`)

	// and closes with the number, a hash on some, the grade and the finish
	ccNumberRE = regexp.MustCompile(`-([^-]*\d[^-]*)-(?:(?:[0-9a-f]{3}|[0-9a-f]{32})-)?[a-z]+-[a-z]+$`)

	// "Forest (325) - PIP" and "Counterspell (78)"
	numberTitleRE = regexp.MustCompile(`^(.+?(?: \((?:Big Furry Monster|Bevy of Beebles)\))?) ?\(([^()]+)\)`)

	// "Wasteland (White Border) (115) (MB2)", or no number in old sets
	codeTitleRE = regexp.MustCompile(`^(.+?)((?: \([^()]*\))*?)(?: \((\d[^()]*|[A-Z]+-?\d+)\))? \(([A-Z0-9]{3,5})\)$`)

	// "021" and "U05" are 21 and U5
	paddingRE = regexp.MustCompile(`^([A-Z]*)0+(\d)`)

	numberRE = regexp.MustCompile(`^[A-Z]*\d+[a-z]*[★†]?$`)
)

// splitTitle reads the wording of a "Name (Variation) [Edition]" title.
func splitTitle(title string) (listing, bool) {
	m := bracketTitleRE.FindStringSubmatch(title)
	if m == nil {
		return listing{}, false
	}
	variation := strings.NewReplacer(") (", " ", "(", "", ")", "").Replace(strings.TrimSpace(m[2]))
	// Fusion opens a title with "(Thick Stock Display Commander) "
	name, thick := strings.CutPrefix(m[1], "(Thick Stock Display Commander) ")
	if thick {
		m[1], variation = name, strings.TrimSpace(variation+" Display Commander")
	}
	return listing{
		name: m[1], variation: variation, edition: m[3],
		etched: m[4] != "", foil: m[5] != "",
		// "Counterspell (Korean) [Fourth Edition Foreign Black Border]", a set
		// that is Japanese here
		foreign: m[6] != "" || strings.HasSuffix(m[3], "Foreign Black Border") && copyLanguageRE.MatchString(m[2]) &&
			!strings.Contains(m[2], "(Japanese)"),
	}, true
}

// readGrade takes the finish and language words off a "Near Mint Foil" title.
func (l *listing) readGrade(title string) {
	grade, foreign := strings.CutSuffix(title, " Non English")
	grade, foil := strings.CutSuffix(grade, " Foil")
	l.grade = strings.TrimSuffix(grade, " -")
	l.foil = l.foil || foil
	l.foreign = l.foreign || foreign
}

// cleanNumber writes a number the way the datastore does: "103/249" and
// "159//159" are 103 and 159, "021" is 21 and "74D" is 74d.
func cleanNumber(number string) string {
	number, _, _ = strings.Cut(number, "/")
	number = strings.TrimSpace(number)
	number = paddingRE.ReplaceAllString(number, "$1$2")
	if number != "" && number[0] >= '0' && number[0] <= '9' {
		number = strings.ToLower(number)
	}
	if !numberRE.MatchString(number) {
		return ""
	}
	return number
}

// binderPOS reads the shops whose stock BinderPOS keeps.
func binderPOS(p product, v variant) (listing, bool) {
	l, ok := splitTitle(p.Title)
	if !ok {
		return l, false
	}
	l.readGrade(v.Title)
	l.etched = l.etched || strings.Contains(l.variation, "Etched")

	m := binderSKURE.FindStringSubmatch(v.SKU)
	if m == nil {
		// Fusion Gaming's codes have no numbers, and its tokens' titles do
		front := faceNumberRE.FindString(l.name)
		l.readBack(backNumber(l.name))
		if l.twoSided {
			l.number = cleanNumber(strings.Trim(front, " ()"))
		}
		return l, true
	}
	l.foreign = l.foreign || m[3] != "EN"
	set, rest := m[1], m[2]
	// Some rows name the game ahead of the set
	if set == "MTG" {
		set, rest, _ = strings.Cut(rest, "-")
	}
	if set == "LIST" || set == "MB1" {
		// "LIST-ALA-103/249" is numbered by its origin, "MB1-A25-1087" by
		// a set the datastore files with the List
		origin, number, _ := strings.Cut(rest, "-")
		l.setCode, l.origin = "PLST", origin
		number = cleanNumber(number)
		if set == "LIST" && number != "" {
			l.number = origin + "-" + number
		}
		return l, true
	}
	// A treatment may follow the number, "426-RETRO"
	number, _, _ := strings.Cut(rest, "-")
	l.setCode, l.number = set, cleanNumber(number)
	// "Bird (003) // Golem (018) Double-Sided Token" is "3//18"
	l.readBack(number)
	return l, true
}

var (
	twoSidedRE   = regexp.MustCompile(`(?i) doubled?[- ]sided? token$`)
	faceNumberRE = regexp.MustCompile(` \(\d+\)`)
)

// readBack takes the other face's number off a two-sided token's "3//18".
func (l *listing) readBack(number string) {
	if !twoSidedRE.MatchString(l.name) {
		return
	}
	l.twoSided = true
	_, back, _ := strings.Cut(number, "//")
	l.back = cleanNumber(strings.TrimSpace(back))
	l.name = faceNumberRE.ReplaceAllString(twoSidedRE.ReplaceAllString(l.name, ""), "")
}

var (
	// "Quietus Spike [101/500] (Schematic) (Serial Numbered) [...]" tells
	// which copy of the run it is
	serialRE = regexp.MustCompile(` \[\d+/\d+\]`)

	// "Timetwister (LP #2) [Unlimited Edition] [PICS]" is a photographed copy,
	// graded in its title
	photoRE = regexp.MustCompile(`^(.+) \(([^()#]+?)(?: #\d+)?\)( \[[^\]]+\]) \[PICS\]$`)
)

// hashSKU reads Spanky's, whose titles are BinderPOS's and SKUs their own.
func hashSKU(p product, v variant) (listing, bool) {
	title := strings.Replace(serialRE.ReplaceAllString(p.Title, ""), "(Serial Numbered)", "(Serialized)", 1)
	photo := photoRE.FindStringSubmatch(title)
	if photo != nil {
		title = photo[1] + photo[3]
	}
	l, ok := splitTitle(title)
	if !ok {
		return l, false
	}
	l.readGrade(v.Title)
	if photo != nil {
		l.grade = photo[2]
	}
	l.etched = l.etched || strings.Contains(l.variation, "Etched")
	l.readHashSKU(v.SKU)
	// "Tezzeret the Seeker (1111) (Borderless) JP [Secret Lair Drop]"
	l.foreign = l.foreign || strings.Contains(p.Title, " JP [")
	return l, true
}

// readHashSKU takes the set and number off an "MTG-ZEN-021-TTMUCGPMWP-1" SKU.
func (l *listing) readHashSKU(sku string) {
	list := hashListRE.FindStringSubmatch(sku)
	if list != nil {
		l.setCode, l.origin, l.number = "PLST", list[1], list[1]+"-"+cleanNumber(list[2])
		return
	}
	number := ""
	m := hashSKURE.FindStringSubmatch(sku)
	if m != nil {
		number = m[2]
		l.setCode, l.number = m[1], cleanNumber(number)
		l.readPromo()
	}
	// A two-sided token is one whatever its SKU, or it would go to one face
	l.readBack(number)
}

// readPromo words the shelves TCGplayer keeps promos on, which some shops
// give for a set: "PRE" has every prerelease, "PPM20" the promo packs of M20.
func (l *listing) readPromo() {
	base, found := strings.CutPrefix(l.setCode, "PP")
	switch {
	case l.setCode == "PRE":
		l.setCode, l.shelf = "", true
		l.variation = strings.TrimSpace(l.variation + " Prerelease")
	case found && len(base) == 3:
		l.setCode = "P" + base
		l.variation = strings.TrimSpace(l.variation + " Promo Pack")
	case l.setCode == "LIST":
		l.setCode = "PLST"
	}
}

// vendorTitle reads Stomping Grounds, whose older titles and SKUs are
// BinderPOS's. The newer close with the set, the vendor too, and the finish:
// "Brilliant Wings (Borderless) (FIC-454) - Commander: FINAL FANTASY Foil".
func vendorTitle(p product, v variant) (listing, bool) {
	name, finish, wording, ok := cutVendor(p)
	var l listing
	copied := v.Title
	v.Title = strings.NewReplacer(" (Japanese)", "", " Japanese", "", "Japanese - ", "").Replace(v.Title)
	if ok {
		l.edition = p.Vendor
		// "Secret Lair Drop / Shield of War and Peace (Borderless)" has the
		// flavor name behind the set
		if strings.HasPrefix(wording, "/ ") {
			_, groups, _ := strings.Cut(wording, "(")
			wording = strings.TrimSuffix("("+groups, "(")
		}
		l.name, l.variation = splitGroups(codeGroupRE.ReplaceAllString(name, "") + " " + wording)
		l.etched = finish == "Etched Foil" || strings.Contains(l.variation, "Etched")
		l.foil = finish != "" || strings.HasSuffix(l.variation, "Surge Foil")
		l.readGrade(v.Title)
		l.readHashSKU(v.SKU)
	} else {
		l, ok = binderPOS(p, v)
	}
	l.readCopy(copied)
	l.pictured = true
	l.foreign = l.foreign || strings.Contains(v.SKU, "-JA-") || strings.Contains(l.variation, "Japanese")
	return l, ok
}

// codeGroupRE is the set and number closing a name, "(FIC-454)".
var codeGroupRE = regexp.MustCompile(` \([A-Z0-9]+-[^()]+\)$`)

// cutVendor parts a title naming its vendor into what stands ahead of it, the
// finish on either side, "- Holofoil ME03 Perfect Order - Ultra Rare", and the
// wording behind. The two can differ by a colon or an apostrophe.
func cutVendor(p product) (name, finish, wording string, ok bool) {
	words := notWordRE.Split(p.Vendor, -1)
	re, err := regexp.Compile(`^(.+?)(?: {2}(?:- )?| - )((?:\w+ )*?)` + strings.Join(words, `\W*`) + `[:!]?( .*)?$`)
	if err != nil {
		return "", "", "", false
	}
	m := re.FindStringSubmatch(p.Title)
	if m == nil {
		return "", "", "", false
	}
	rest, _, _ := strings.Cut(m[3], " - ")
	for _, word := range []string{" Etched Foil", " Rainbow Foil", " Cold Foil", " Holofoil", " Foil"} {
		cut, found := strings.CutSuffix(rest, word)
		if found {
			return m[1], strings.TrimSpace(word), strings.TrimSpace(cut), true
		}
	}
	return m[1], strings.TrimSpace(m[2]), strings.TrimSpace(rest), true
}

var notWordRE = regexp.MustCompile(`\W+`)

// readCopy marks the variants that are no plain English copy: "Graded - PSA
// 10" and "Near Mint Foil Japanese".
func (l *listing) readCopy(title string) {
	l.signed = l.signed || specialCopyRE.MatchString(title)
	l.foreign = l.foreign || foreignCopyRE.MatchString(title)
}

// foreignCopyRE is foreignRE in any case, "LP SPANISH".
var foreignCopyRE = regexp.MustCompile(`(?i)` + foreignRE.String())

var specialCopyRE = regexp.MustCompile(`(?i)\b(?:graded|psa|cgc|bgs|gma|signed|signature|autographed|altered|alteration|stamped)\b`)

// cardCompanion reads the shops Card Companion lists for, whose variants are
// titled "Foil / Near Mint".
func cardCompanion(p product, v variant) (listing, bool) {
	// Some titles escape their quotes
	title := strings.ReplaceAll(p.Title, `\"`, `"`)
	m := numberTitleRE.FindStringSubmatch(title)
	sku := ccSKURE.FindStringSubmatch(v.SKU)
	if sku == nil {
		// A variant can lack the SKU the others have
		for _, other := range p.Variants.Nodes {
			sku = ccSKURE.FindStringSubmatch(other.SKU)
			if sku != nil {
				break
			}
		}
	}
	if m == nil || sku == nil {
		return listing{}, false
	}
	l := listing{name: m[1], setCode: strings.ToUpper(sku[1])}
	if l.setCode == "FICS" {
		// Final Fantasy Commander's surge foils
		l.setCode = "FIC"
	}
	// The List's are numbered by their origin, "M11-218"
	origin, number, found := strings.Cut(m[2], "-")
	switch {
	case found && l.setCode == "PWCS":
		// Numbered within the year, "2025-3"
		l.number = m[2]
	case found && l.setCode == "PLST":
		l.origin, l.number = origin, origin+"-"+cleanNumber(number)
	case found:
		// "Female - 88a"
		l.number = cleanNumber(strings.TrimSpace(number))
	default:
		l.number = cleanNumber(m[2])
	}
	_, art, found := strings.Cut(m[2], " - ")
	l.exact = []string{m[2]}
	if found {
		l.exact[0] = art
	}
	// The title can have the wrong number, or none. "Construct (Ripple Foil) //
	// Myr (24/25)" has a back the name was cut short of
	last := ccNumberRE.FindStringSubmatch(v.SKU)
	if last != nil && !strings.Contains(title[len(m[0]):], " // ") {
		l.exact = append(l.exact, last[1])
		l.number = cmp.Or(l.number, cleanNumber(last[1]))
	}
	// "Angel // Goblin (2/10) - MH1" is a two-sided token
	_, back, numbered := strings.Cut(m[2], "/")
	if numbered && strings.Contains(l.name, " // ") {
		l.twoSided, l.back = true, cleanNumber(back)
	}
	values := strings.Split(v.Title, " / ")
	if len(values) < 2 {
		return l, false
	}
	switch values[0] {
	case "Non-Foil":
	case "Foil":
		l.foil = true
	case "Etched":
		l.foil, l.etched = true, true
		if l.setCode == "STA" {
			// Lettered for the finish, "92e"
			l.number = strings.TrimSuffix(l.number, "e")
			l.exact = []string{l.number}
		}
	case "Signed":
		l.signed = true
	default:
		return l, false
	}
	l.grade = values[1]
	l.foreign = len(values) > 2 && values[2] != "English"
	return l, true
}

// codeTitle reads Smoke and Mirrors, which closes a title with the number and
// the set code.
func codeTitle(p product, v variant) (listing, bool) {
	m := codeTitleRE.FindStringSubmatch(p.Title)
	if m == nil {
		return listing{}, false
	}
	l := listing{name: m[1], setCode: m[4], number: cleanNumber(m[3])}
	l.variation = strings.NewReplacer(") (", " ", "(", "", ")", "").Replace(strings.TrimSpace(m[2]))
	l.edition = m[4]
	l.etched = strings.Contains(l.variation, "Etched")
	l.readGrade(v.Title)
	l.readBack(m[3])
	l.readPromo()
	return l, true
}

var (
	// "Star Trek - Common Goal - 0190 (Foil)", past the name of the game. A dash
	// can stand in a group, "Hulk, Always Angry (Scene - Heroes United) - 0502"
	dashTitleRE = regexp.MustCompile(`(?i)^Magic the Gathering - (.+) - ([^()](?:[^()]|\([^()]*\))*?)(?: -|- ) ?([^\s()]*\d[^\s()]*)(?:(?: -)? \(([^()]+)\))?$`)

	// The number in an SKU, of a title with none: "MTGSC-BRC-024-EX",
	// "MTGSC-PLIST-438" and "MTGSC-PLST/LGN-0066"
	dashSKUNumberRE = regexp.MustCompile(`^MTG(?:SC)?-(?:BRCF?|PLI?ST(?:/[A-Z0-9]+)?)-(\d+)(?:-[A-Z]{2})?$`)

	// "MTGSC-TRK-0190-917769", "MTG-KHM-322", "MTSCG-STXF-251", "MTGSCGRN130",
	// "MTG-RNA244" and "MTGSCM19-262"
	dashSKURE = regexp.MustCompile(`^MT(?:SCG|GSC|G)(?:-([A-Z0-9]{3,6})-|-?([A-Z0-9]{3})-?)\d`)

	// "Counterspell (010) (MP2) - Foil", with a word past the number on one
	parenTitleRE = regexp.MustCompile(`^(.+?)(?: \[[^\]]+\])?((?: \([^()]*\)(?: Showcase)?)*) \(([A-Z0-9]{2,5})\)(?: - (.+))?$`)

	// "Counterspell (Borderless) [MH2 - 267]", or no number in old sets
	pairTitleRE = regexp.MustCompile(`^(.+?)((?: \([^()]*\))*) \[([A-Z0-9:_-]+)(?: - ([^\]]+))?\]$`)

	groupRE = regexp.MustCompile(`\(([^()]*)\)`)

	// "counterspell-modern-horizons-2-240298" closes with TCGplayer's id
	handleIDRE = regexp.MustCompile(`-(\d{4,6})$`)

	// Inserts sold among the singles, few of which the datastore holds
	themeCardRE = regexp.MustCompile(` Theme Card$|^(?:Punch|Helper|Checklist) Card\b`)

	// "41/81" and "9/54" of an art series
	artSeriesRE = regexp.MustCompile(`^\d+/(?:81|54)$`)
)

// cardmarketGrades are the steps of Cardmarket's scale that read otherwise
// here: its light played is below good.
var cardmarketGrades = map[string]string{
	"Default Title": "NM", "MT": "NM", "EX": "SP", "GD": "MP", "LP": "HP", "PL": "HP",
}

// dashForms are the other ways Total Cards closes a title, and the usual one.
var dashForms = []struct {
	re *regexp.Regexp
	as string
}{
	{regexp.MustCompile(`Token Creature - ([^-]+) (\d+/\d+)$`), "$1 Token - $2"},
	{regexp.MustCompile(` TOKEN (\d+/\d+)$`), " Token - $1"},
	{regexp.MustCompile(` - (\d+/\d+) - Token$`), " Token - $1"},
	{regexp.MustCompile(` - Sticker (\d+/\d+)$`), " - $1"},
}

// dashTitle reads Total Cards, which lists most cards in one grade it does
// not name, and only stocks near mint there.
func dashTitle(p product, v variant) (listing, bool) {
	if dashNoCardRE.MatchString(p.Title) {
		return listing{skip: true}, true
	}
	title := strings.NewReplacer("–", "-", `\\'`, "'", `\'`, "'", "Conspracy", "Conspiracy").Replace(p.Title)
	for _, form := range dashForms {
		title = form.re.ReplaceAllString(title, form.as)
	}
	m := dashTitleRE.FindStringSubmatch(title)
	number := dashSKUNumberRE.FindStringSubmatch(v.SKU)
	if m == nil && number != nil {
		bare, foil := strings.CutSuffix(title, " (Foil)")
		title = bare + " - " + number[1]
		if foil {
			title += " (Foil)"
		}
		m = dashTitleRE.FindStringSubmatch(title)
	}
	if m == nil {
		return listing{}, false
	}
	name, variation := splitGroups(m[2])
	l := listing{name: strings.TrimSuffix(name, " -"), variation: variation, edition: m[1], number: cleanNumber(m[3])}
	// The finish closes the title or stands among the name's groups
	l.foil = strings.Contains(strings.ToLower(m[4]+" "+variation), "foil")
	l.etched = strings.Contains(m[4]+" "+variation, "Etched")
	l.signed = strings.EqualFold(m[4], "Signed")
	if !l.foil {
		l.variation = strings.TrimSpace(l.variation + " " + m[4])
	}
	sku := dashSKURE.FindStringSubmatch(v.SKU)
	if sku != nil {
		l.setCode = sku[1] + sku[2]
		// The foils' code closes with the finish
		if l.foil && len(l.setCode) > 3 {
			l.setCode = strings.TrimRight(l.setCode[3:], "EFG")
			l.setCode = sku[1][:3] + l.setCode
		}
	}
	switch {
	case artSeriesRE.MatchString(m[3]) && len(l.setCode) == 4 && (l.setCode[0] == 'A' || l.setCode[3] == 'A'):
		l.variation = "Art Series"
	case l.setCode == "MB1" || l.setCode == "MB1F":
		l.readMystery()
	case l.edition == "The List":
		l.setCode, l.number = "", ""
	}
	l.grade = v.Title
	grade, found := cardmarketGrades[v.Title]
	if found {
		l.grade = grade
	}
	return l, true
}

// readMystery drops the number of a Mystery Booster card, which counts in an
// order of the product's own.
func (l *listing) readMystery() {
	l.edition, l.setCode, l.number = "Mystery Booster", "", ""
}

// parenTitle reads Wizard's Tower, which numbers only the cards a set prints
// more than once.
func parenTitle(p product, v variant) (listing, bool) {
	m := parenTitleRE.FindStringSubmatch(p.Title)
	if m == nil {
		return listing{}, false
	}
	l := listing{name: m[1], setCode: m[3]}
	_, l.edition, _ = strings.Cut(p.ProductType, " > ")
	l.foreign = strings.Contains(l.edition, "[Japanese]")
	l.readGroups(m[2])
	if strings.Contains(l.edition, "Japanese Mystical Archive") || strings.Contains(l.edition, "Japanese Alternate") {
		l.variation = strings.TrimSpace(l.variation + " Japanese")
	}
	l.foil = strings.Contains(m[4], "Foil")
	l.etched = strings.Contains(m[4], "Etched")
	if m[4] != "Foil" {
		l.variation = strings.TrimSpace(l.variation + " " + m[4])
	}
	_, l.grade, _ = strings.Cut(v.Title, " - ")
	l.readBack(backNumber(m[1] + m[2]))
	l.readPromo()
	return l, true
}

// gradeTitle reads Card Monster Games, whose titles close with the set and the
// grade: "Orzhov Signet (Foil Etched) - Secret Lair Drop Series - Near Mint Foil".
func gradeTitle(p product, _ variant) (listing, bool) {
	// The shop's import left apostrophes as backslashes, "Urza\s Saga"
	m := gradeTitleRE.FindStringSubmatch(strings.ReplaceAll(p.Title, `\`, "'"))
	if m == nil {
		return listing{}, false
	}
	name, groups := splitGroups(m[1])
	l := listing{name: name, edition: strings.TrimSuffix(m[2], " Kit"), pictured: true}
	l.readGroups(m[1])
	if datedShelfRE.MatchString(l.edition) && yearRE.MatchString(l.number) {
		// "Forest (2004) - Arena Promos" is dated, not numbered
		l.variation, l.number = strings.TrimSpace(l.variation+" "+l.number), ""
	}
	l.readGrade(m[3])
	l.etched = strings.Contains(groups, "Etched")
	l.readBack(backNumber(m[1]))
	return l, true
}

var (
	datedShelfRE = regexp.MustCompile(`^(?:Arena Promos|FNM Promos|MagicFest Cards)$`)
	yearRE       = regexp.MustCompile(`^(?:19|20)\d\d$`)
)

// gradeTitleRE parts the card, which can hold a dash of its own, the set, which
// a core set closes with its code, "Magic 2012 (M12)", and the grade.
var gradeTitleRE = regexp.MustCompile(`^(.+) - ([^()]+?)(?: \(\w+\))? - (.+?)$`)

var (
	// "Summon: Bahamut (FIN-001): (enchantment)", "Damn (Borderless) (DSC-369)
	// (Borderless) Foil" and "Chaoslace (2ED)"
	skuTitleRE = regexp.MustCompile(`^(.+?)((?: \([^()]*\))*) \(([A-Z0-9:_]+)(?:-([^()]*))?\):?(?: ?\([^()]*\))*( Etched)?( Foil)?$`)

	// "MTG-FIC-454-F-630986-1" closes with TCGplayer's id and the grade
	skuIDRE = regexp.MustCompile(`-(\d{3,7})-\d$`)

	// "(Japanese)" is a copy's language, "(JP Alternate Art)" a printing
	copyLanguageRE = regexp.MustCompile(`\((?:Japanese|Korean|Chinese|German|French|Italian|Spanish|Portuguese|Russian)\)`)
)

// skuTitle reads Hobbiesville, whose SKUs hold TCGplayer's id.
func skuTitle(p product, v variant) (listing, bool) {
	m := skuTitleRE.FindStringSubmatch(p.Title)
	if m == nil {
		return listing{}, false
	}
	// "Wrath of God / Shrinking Storm" closes with the flavor name
	name, _, _ := strings.Cut(m[1], " / ")
	l := listing{name: name, setCode: m[3], number: cleanNumber(m[4]), edition: p.Vendor, grade: v.Title, checked: true}
	_, l.variation = splitGroups(m[2])
	// "(Italian) (Serial Numbered)" is a printing
	l.foreign = copyLanguageRE.MatchString(m[2]) && !strings.Contains(l.variation, "Serial")
	l.etched = m[5] != "" || strings.Contains(l.variation, "Etched")
	// A card made in foil alone can be titled without
	l.foil = m[6] != "" || slices.Contains(p.Tags, "Finish_foil")
	l.readPromo()
	origin, number, listed := strings.Cut(m[4], "-")
	if listed && l.setCode == "PLST" {
		l.origin, l.number = origin, origin+"-"+cleanNumber(number)
	}
	if l.setCode == "MB1" {
		l.readMystery()
	}
	id := skuIDRE.FindStringSubmatch(v.SKU)
	// "MTG-PLST-287-1" has the number alone
	if id != nil && id[1] != m[4] {
		l.tcgID = id[1]
	}
	l.readBack(m[4])
	return l, true
}

// backNumber is the second number of "Beast (006) // Elemental (008) Double-
// Sided Token", behind the first's place.
func backNumber(name string) string {
	_, back, found := strings.Cut(name, " // ")
	if !found {
		return ""
	}
	for _, group := range groupRE.FindAllStringSubmatch(back, -1) {
		if cleanNumber(group[1]) != "" {
			return "//" + group[1]
		}
	}
	return ""
}

// pairTitle reads Kingdom of the Titans, whose variants are titled "Near Mint
// / English / Foil".
func pairTitle(p product, v variant) (listing, bool) {
	m := pairTitleRE.FindStringSubmatch(p.Title)
	if m == nil {
		return listing{}, false
	}
	l := listing{name: m[1], setCode: m[3], edition: p.Vendor}
	l.name, l.variation = splitGroups(m[1] + m[2])
	l.number = cleanNumber(m[4])
	l.etched = strings.Contains(l.variation, "Etched")
	id := handleIDRE.FindStringSubmatch(p.Handle)
	// Some handles close with the number instead
	if id != nil && !strings.Contains(p.Title, id[1]) {
		l.tcgID = id[1]
	}
	// The picture is named by the same id, and is right where the two part
	pictured, _ := pictureID(p.Image.URL)
	l.tcgID = cmp.Or(pictured, l.tcgID)
	values := strings.Split(v.Title, " / ")
	l.grade = values[0]
	if len(values) == 3 {
		l.foreign = values[1] != "English"
		l.foil = values[2] == "Foil"
	}
	l.readBack(m[4])
	l.readPromo()
	return l, true
}

// splitGroups takes the parenthesized wording off a name.
func splitGroups(name string) (string, string) {
	var groups []string
	for _, group := range groupRE.FindAllStringSubmatch(name, -1) {
		groups = append(groups, group[1])
	}
	return strings.Join(strings.Fields(groupRE.ReplaceAllString(name, "")), " "), strings.Join(groups, " ")
}

// readGroups sorts the number from the wording of a title's groups.
func (l *listing) readGroups(groups string) {
	var words []string
	for _, group := range groupRE.FindAllStringSubmatch(groups, -1) {
		number := cleanNumber(group[1])
		if l.number == "" && number != "" && number[0] >= '0' && number[0] <= '9' {
			l.number = number
			continue
		}
		words = append(words, group[1])
	}
	l.variation = strings.Join(words, " ")
}

// condition reads a grade, past the shelf Gamezilla names after it: "LP+
// Moncton" is lightly played in Moncton.
func condition(grade string) (mtgban.Condition, error) {
	switch grade {
	// Card Companion's scale, which Troll Trader publishes
	case "Excellent":
		return mtgban.SP, nil
	case "Good", "Light Played":
		return mtgban.MP, nil
	case "Played":
		return mtgban.HP, nil
	// Spanky's lets either grade go under one
	case "NM/LP":
		return mtgban.SP, nil
	case "MP/PL":
		return mtgban.HP, nil
	}
	cond, err := mtgban.ParseCondition(grade)
	if err == nil {
		return cond, nil
	}
	word, _, found := strings.Cut(grade, " ")
	if !found {
		return "", err
	}
	short, shortErr := mtgban.ParseCondition(strings.TrimSuffix(word, "+"))
	if shortErr != nil {
		return "", err
	}
	return short, nil
}

var (
	errAmbiguous = errors.New("several printings fit")
	errElsewhere = errors.New("landed on another printing")
)

// match finds the printing a listing names, by its picture where nothing else
// tells which.
func match(b *matcher.Backend, l listing) (string, error) {
	// An art card, a minigame and a blank card are no card of the game, and
	// "(Extended Art Card)" is one
	if strings.HasSuffix(l.name, " Art Card") || strings.HasSuffix(l.name, " Blank Card") ||
		strings.Contains(l.variation, "Magic Minigame") {
		return "", matcher.ErrUnsupported
	}
	if l.pictured {
		cardID := matchPicture(b, l)
		if cardID != "" {
			return cardID, nil
		}
	}
	cardID, err := matchTitle(b, l)
	if err == nil && l.checked && !l.twoSided {
		landed, landedErr := b.GetUUID(cardID)
		// The surge foil is a product of its own, which the id is not
		sold, soldErr := b.GetUUID(b.ConvertID(matcher.IDSpaceTCGplayer, l.tcgID))
		if landedErr == nil && soldErr == nil && landed.HasPromoType(magic.PromoTypeSurgeFoil) &&
			!sold.HasPromoType(magic.PromoTypeSurgeFoil) && !strings.Contains(l.variation, "Surge") {
			return "", fmt.Errorf("%w: %s sold as %s", errElsewhere, landed, sold)
		}
		shown, shownErr := b.GetUUID(imageUUID(b, l))
		if landedErr == nil && shownErr == nil && landed.Name != shown.Name {
			return "", fmt.Errorf("%w: pictured as %s", errElsewhere, shown)
		}
	}
	if err == nil && promoShelves[l.edition] != nil {
		landed, landedErr := b.GetUUID(cardID)
		if landedErr == nil && (!shelfNumbers(b, l, landed.Card) || !slices.Contains(promoShelves[l.edition], landed.SetCode)) {
			// The shelf's card of that number or year leads, and a card with
			// none keeps its own: some are dated by their event, a year on
			pictured, _ := picturedCard(b, l)
			cardID = cmp.Or(pictured, matchShelf(b, l), cardID)
		}
	}
	if err == nil || errors.Is(err, matcher.ErrUnsupported) {
		return cardID, err
	}
	// The picture leads, for TCGplayer numbers its shelves' cards by itself
	pictured, _ := picturedCard(b, l)
	if pictured != "" {
		return pictured, nil
	}
	shelved := matchShelf(b, l)
	if shelved != "" {
		return shelved, nil
	}
	if themeCardRE.MatchString(l.name) {
		return "", matcher.ErrUnsupported
	}
	return "", err
}

// "files/212027.jpg" and "products/21667_<hash>.jpg" are named by TCGplayer's
// id, and Spanky's and Wizard's Tower's by Scryfall's
var pictureIDRE = regexp.MustCompile(`/(?:files|products)/(?:(\d{3,7})|([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}))[_.]`)

// pictureID reads the id a product's picture is named by, TCGplayer's or
// Scryfall's.
func pictureID(url string) (tcgID, scryfallID string) {
	m := pictureIDRE.FindStringSubmatch(url)
	if m == nil {
		return "", ""
	}
	return m[1], m[2]
}

// imageUUID is the card a picture is named by.
func imageUUID(b *matcher.Backend, l listing) string {
	tcgID, scryfallID := pictureID(l.image)
	if scryfallID != "" {
		return b.ConvertID(matcher.IDSpaceScryfall, scryfallID)
	}
	return b.ConvertID(matcher.IDSpaceTCGplayer, tcgID)
}

// matchPicture finds a listing of a shop naming its pictures by id where the
// picture tells more than the codes do: the shop gives a surge foil or a retro
// frame the number of the regular card. An unworded title has to give the
// picture's own number, for some pictures are another printing's.
func matchPicture(b *matcher.Backend, l listing) string {
	cardID, co := picturedCard(b, l)
	if cardID == "" || l.twoSided || co.Language == "Japanese" && !l.japanese {
		return ""
	}
	said := cleanNumber(l.variation)
	worded := l.variation != "" && said == ""
	if worded || l.number == "" || strings.EqualFold(co.Number, cmp.Or(said, l.number)) {
		return cardID
	}
	return ""
}

// picturedCard is the card on a listing's picture, in the finish sold, unless
// the title contradicts it.
func picturedCard(b *matcher.Backend, l listing) (string, *matcher.CardObject) {
	cardID, err := inFinish(b, imageUUID(b, l), l)
	if err != nil {
		return "", nil
	}
	co, err := b.GetUUID(cardID)
	if err != nil || l.japanese && co.Language != "Japanese" || !treatmentAgrees(b, l, co.Card) ||
		strings.Contains(l.variation, "Prerelease") && !co.HasPromoType(magic.PromoTypePrerelease) {
		return "", nil
	}
	if l.setCode == "" && !l.shelf {
		// Shops mix pictures up, so a set the title names has to be the card's
		set, err := b.GetSetByName(l.edition)
		if err == nil && set.Code != co.SetCode {
			return "", nil
		}
	}
	if co.Name != canonical(b, l.name) {
		// A misspelled name is taken where the set and number are the card's
		known, err := b.SearchEquals(l.name)
		if err == nil && len(known) > 0 || co.SetCode != l.setCode || !strings.EqualFold(co.Number, l.number) {
			return "", nil
		}
	}
	return cardID, co
}

// matchTitle finds a listing by its codes, or by its wording where the
// datastore holds none under them.
func matchTitle(b *matcher.Backend, l listing) (string, error) {
	if l.twoSided {
		return matchPair(b, l)
	}
	if l.tcgID != "" {
		cardID, err := lookupID(b, l)
		if err != nil || cardID != "" {
			return cardID, err
		}
	}
	cardID := lookupExact(b, l)
	if cardID != "" {
		return cardID, nil
	}
	l.setCode = trueSet(b, l)
	switch {
	case l.setCode == "PUMA" && l.number != "" && l.number[0] != 'U':
		l.number = "U" + l.number
	case l.setCode == "ULST":
		// The shops give them the origin's number, as the List's
		l.origin, l.number = "", ""
	}
	cardID, err := matchTabled(b, l)
	if err != nil || cardID != "" {
		return cardID, err
	}
	if l.setCode == "" && l.number != "" && !l.shelf {
		set, err := b.GetSetByName(l.edition)
		if err == nil {
			l.setCode = set.Code
		}
	}
	if l.number != "" && (l.setCode != "" || l.shelf) || l.origin != "" {
		cardID, err := lookup(b, l)
		if err != nil || cardID != "" {
			return cardID, err
		}
	}
	if l.number == "" && l.setCode != "" {
		cardID, err := lookupName(b, l)
		if err != nil || cardID != "" {
			return cardID, err
		}
	}
	cardID, err = matchPromo(b, l)
	if err != nil || cardID != "" {
		return cardID, err
	}
	cardID, err = matchArchive(b, l)
	if err != nil || cardID != "" {
		return cardID, err
	}
	cardID, err = matchWording(b, l)
	if l.setCode+l.number == "" && isAliasing(err) {
		// The set's regular printing is the one a title words nothing about
		set, setErr := b.GetSetByName(l.edition)
		if setErr == nil {
			l.setCode = set.Code
			named, nameErr := lookupName(b, l)
			if nameErr == nil && named != "" {
				return named, nil
			}
		}
	}
	return cardID, err
}

// lookupExact finds a listing under one of the numbers its shop takes from the
// datastore, or nothing. A set's tokens are filed under its own code, where
// "Llanowar Elves (12)" is the token.
func lookupExact(b *matcher.Backend, l listing) string {
	if len(l.exact) == 0 {
		return ""
	}
	names := []string{l.name, canonical(b, l.name), canonical(b, l.name+" Token")}
	for _, number := range l.exact {
		for _, code := range []string{l.setCode, magic.SetTokenSetCode(b, l.setCode)} {
			for _, name := range names {
				for _, card := range b.MatchInSet(name, code) {
					if !strings.EqualFold(card.Number, number) || !soldAs(card, l) ||
						card.Language != "" && card.Language != "English" {
						continue
					}
					cardID, err := inFinish(b, card.UUID, l)
					if err == nil {
						return cardID
					}
				}
			}
		}
	}
	return ""
}

// isAliasing reports whether several printings answered a wording.
func isAliasing(err error) bool {
	var alias *matcher.AliasingError
	return errors.As(err, &alias)
}

// lookupID finds a listing by TCGplayer's id, where the card it names is the
// title's and the title's own number does not lead to another printing.
func lookupID(b *matcher.Backend, l listing) (string, error) {
	cardID, err := inFinish(b, b.ConvertID(matcher.IDSpaceTCGplayer, l.tcgID), l)
	if err != nil {
		return "", nil
	}
	co, err := b.GetUUID(cardID)
	if err != nil || co.Name != canonical(b, l.name) {
		return "", nil
	}
	if l.number == "" || sameNumber(co.Number, l) {
		return cardID, nil
	}
	l.tcgID = ""
	other, err := matchTitle(b, l)
	if err == nil && other != cardID {
		return "", fmt.Errorf("%w: %s %s and id on %s", errAmbiguous, l.setCode, l.number, co)
	}
	return cardID, nil
}

// shopSets are the sets of the codes the shops spell their own way.
var shopSets = map[string]string{
	"EOSG": "SPG", "SDFT": "SPG", "DSKSPG": "SPG", "SBLB": "SPG", "MKMSPG": "SPG",
	"PHED": "PLST", "PLIST": "PLST", "FICS": "FIC", "PSLD": "SLD",
	"PWPN": "DCI", "PWP08": "DCI", "PWP09": "DCI", "PWP10": "DCI", "PWP11": "DCI", "PARC": "DCI",
	"UMA:BT": "PUMA", "FRF_UGIN": "UGIN", "30A-P": "P30A", "PI13": "PIDW", "PMOC": "MOC",
	"DJV": "DDM", "SVC": "DDN", "KOT": "KTK", "15M": "M15",
}

// shopEditions are the sets of the editions the datastore names otherwise,
// read where a listing's code is none of its sets.
var shopEditions = map[string]string{
	"Commander Legends: Battle for Baldur's Gate Prerelease Promos": "PCLB",
	"Dungeons & Dragons: Adventures in the Forgotten Realms":        "AFR",
	"Marvel Universe: Eternal-Legal":                                "MAR",
	"Modern Horizons 3 Prerelease Promos":                           "PMH3",
	"Secret Lair: Heads I Win, Tails You Lose":                      "PLST",
	"Strixhaven: School of Mages Mystical Archive":                  "STA",
	"Teenage Mutant Ninja Turtles Eternal-Legal":                    "PZA",
	"Wizards Play Network 2008":                                     "DCI",
	"Wizards Play Network 2009":                                     "DCI",
	"Wizards Play Network 2010":                                     "DCI",
}

// promoShelves are the sets TCGplayer pools under one promo shelf, whose name
// says nothing of which. A row holds every one of them, or a card of the sets
// left out would go as its namesake in the others: a set TCGplayer adds to a
// shelf needs adding here.
var promoShelves = map[string][]string{
	"MagicFest Cards": {"P30M", "PF19", "PF20", "PF23", "PF24", "PF25", "PF26", "PLG21"},
	"Standard Showdown Promos": {
		"PCBB", "PL24", "PL25", "PL26", "PPRO", "PSPL", "PSS1", "PSS2", "PSS3", "PSS4", "PSS5", "PW26",
	},
	// The bundle promos filed in their own sets are here too
	"Unique and Miscellaneous Promos": {
		"CP1", "CP2", "CP3", "LMAR", "P15A", "P30M", "PBFZ", "PDOM", "PDTK", "PEMN", "PEWK", "PF23", "PF25",
		"PFRF", "PH17", "PH18", "PH19", "PHTR", "PJSC", "PKHM", "PKTK", "PL21", "PL22", "PL23", "PLG20",
		"PLG21", "PLG22", "PLG24", "PLG25", "PLNY", "PLTC", "PM11", "PM20", "PMEI", "PNAT", "PNPH", "POGW",
		"PORI", "PSNC", "PSOI", "PSPL", "PSVC", "PURL", "PW23", "PW24", "PW25", "PW26", "PWOR", "PWOS", "Q06",
	},
	"Media Promos": {
		"H17", "HHO", "JP1", "LMAR", "PAKH", "PALA", "PARB", "PAVR", "PBFZ", "PDMU", "PDP10", "PDP12",
		"PDP13", "PDP14", "PDP15", "PDRC", "PDTP", "PELD", "PEMN", "PF25", "PGRN", "PGTC", "PHPR", "PIDW",
		"PIKO", "PKHM", "PKLD", "PLG24", "PLRW", "PM11", "PM13", "PM14", "PM15", "PM19", "PM20", "PM21",
		"PMEI", "PMID", "PNEO", "PRED", "PRIX", "PRNA", "PS14", "PS15", "PS16", "PS17", "PS18", "PS19",
		"PSDC", "PSNC", "PSOM", "PTHB", "PTSP", "PURL", "PVOW", "PWAR", "PWWK", "PXLN", "PZEN", "PZNR",
	},
	"Junior Series Promos": {"PJAS", "PJJT", "PJSE", "PSUS"},
	"Judge Promos": {
		"G00", "G01", "G02", "G03", "G04", "G05", "G06", "G07", "G08", "G09", "G10", "G11", "G99", "J12",
		"J13", "J14", "J15", "J16", "J17", "J18", "J19", "J20", "JGP", "P22", "P23", "PJ21",
	},
	"Pro Tour Promos": {"LTR", "P15A", "PPRO", "PR23", "PR24", "PR25", "PR26", "PRCQ", "SLP"},
}

// matchShelf finds the one card of a name on a promo shelf that is all its
// listing words, and none where the shelf has several.
func matchShelf(b *matcher.Backend, l listing) string {
	codes := promoShelves[l.edition]
	name := canonical(b, l.name)
	// "Liliana Vess (M12) Sample Deck" is no card, and canonical cuts it to one
	if strings.Contains(l.name, "(") && !strings.Contains(name, "(") {
		return ""
	}
	if l.edition == "Unique and Miscellaneous Promos" {
		printings, _ := b.Printings4Card(name)
		for _, code := range printings {
			if !slices.Contains(codes, code) && slices.ContainsFunc(b.MatchInSet(name, code), isBundle) {
				codes = append(slices.Clip(codes), code)
			}
		}
	}
	var fits []matcher.Card
	for _, code := range codes {
		for _, card := range b.MatchInSet(name, code) {
			if card.Language != "" && card.Language != "English" || !soldAs(card, l) || !issuedAlone(b, card) ||
				card.HasPromoType(magic.PromoTypePrerelease) || card.HasPromoType(magic.PromoTypePromoPack) || !shelfHolds(b, l, card) {
				continue
			}
			fits = append(fits, card)
		}
	}
	if len(fits) != 1 {
		return ""
	}
	cardID, err := inFinish(b, fits[0].UUID, l)
	if err != nil {
		return ""
	}
	return cardID
}

func isBundle(card matcher.Card) bool {
	return card.HasPromoType(magic.PromoTypeBundle)
}

// issuedAlone reports whether a printing is a promo and not a card of a booster
// set, which files some promos behind its own.
func issuedAlone(b *matcher.Backend, card matcher.Card) bool {
	switch b.Sets[card.SetCode].Type {
	case "core", "expansion", "draft_innovation":
		return isBundle(card) || card.HasPromoType(magic.PromoTypeBuyABox) || card.HasPromoType(magic.PromoTypePlayPromo) ||
			card.HasPromoType(magic.PromoTypeStoreChampionship) || card.HasPromoType(magic.PromoTypeTourney)
	}
	return true
}

// shelfNumbers reports whether every number a listing on a promo shelf gives
// is a printing's own or the year it came out.
func shelfNumbers(b *matcher.Backend, l listing, card matcher.Card) bool {
	number := card.Number
	// "2025-15" is numbered within the year
	_, last, found := strings.Cut(number, "-")
	if found {
		number = last
	}
	released, err := b.CardReleaseDate(card.UUID)
	for _, word := range append(strings.Fields(l.variation), digits(l.number)) {
		said := atoi(word)
		if said != 0 && said != atoi(digits(number)) && (err != nil || said != released.Year()) {
			return false
		}
	}
	return true
}

// shelfHolds reports whether a printing on a promo shelf has the numbers a
// listing gives and all it words, by its treatment, its artist or its set.
func shelfHolds(b *matcher.Backend, l listing, card matcher.Card) bool {
	if !shelfNumbers(b, l, card) || !treatmentAgrees(b, l, card) {
		return false
	}
	words := slices.DeleteFunc(strings.Fields(l.variation), func(word string) bool { return atoi(word) != 0 })
	// The basics are told by their artist or year
	if len(words) == 0 {
		return l.variation != "" || !slices.Contains(card.Supertypes, "Basic")
	}
	worded := strings.Join(words, " ")
	for word, has := range treatments {
		if !strings.Contains(worded, word) {
			continue
		}
		if !has(card) {
			return false
		}
		worded = strings.Replace(worded, word, "", 1)
	}
	held := strings.Fields(card.Artist + " " + b.Sets[card.SetCode].Name)
	return !slices.ContainsFunc(strings.Fields(worded), func(word string) bool { return !slices.Contains(held, word) })
}

// trueSet is the set of a code that some shops give two, or spell their own
// way: the first Elves vs. Goblins deck shares its reprint's, and the retro
// frames of Modern Horizons their set's, numbered from 1 again.
func trueSet(b *matcher.Backend, l listing) string {
	retro := strings.Contains(l.variation, "Retro Frame") && atoi(digits(l.number)) <= 50
	timeshifted := timeshiftedSet(b, l)
	switch {
	case timeshifted != "":
		return timeshifted
	case l.setCode == "EVG" && l.edition == "Duel Decks: Elves vs. Goblins":
		return "DD1"
	case l.setCode == "MH1" && l.number != "" && retro:
		return "H1R"
	case l.setCode == "MH2" && l.number != "" && retro:
		return "H2R"
	// The lands of a Ravnica Weekend, sold with the guild kits
	case l.setCode == "GK1" && strings.HasPrefix(l.number, "A"):
		return "PRWK"
	case l.setCode == "GK2" && strings.HasPrefix(l.number, "B"):
		return "PRW2"
	case l.setCode == "SPE" && l.edition == "Marvel Universe: Eternal-Legal":
		return "MAR"
	case l.edition == "Secret Lair: From Cute to Brute" && len(b.MatchInSet(canonical(b, l.name), "SLD")) == 0:
		// Its double-faced cards are the List's
		return "PLST"
	case l.edition == "FINAL FANTASY Promos" && strings.Contains(l.variation, "Costco"):
		return "PMEI"
	case l.edition == "Ultimate Masters" && strings.Contains(l.variation, "Box Topper"):
		return "PUMA"
	case l.edition == "Murders at Karlov Manor Prerelease Promos" && len(b.MatchInSet(canonical(b, l.name), "PMKM")) == 0:
		// Three of its prerelease cards are numbered in the set itself
		return "MKM"
	case strings.Contains(l.edition+l.variation, "Unfinity Foil Edition"):
		return "ULST"
	case strings.HasSuffix(l.edition, " Special Guests"):
		return "SPG"
	case shopSets[l.setCode] != "":
		return shopSets[l.setCode]
	case b.Sets[l.setCode] != nil:
		return l.setCode
	case shopEditions[l.edition] != "":
		return shopEditions[l.edition]
	case l.setCode == "":
		return ""
	}
	// A code of the shop's own, on a promo set named as the datastore does
	set, err := b.GetSetByName(l.edition)
	if err != nil || set.Type != "promo" {
		return l.setCode
	}
	return set.Code
}

// timeshiftedSet is the set of the retro frames a shop shelves under the
// Modern Horizons they came with or the one whose card they reprint, and none
// where the retro frame is the shelf's own.
func timeshiftedSet(b *matcher.Backend, l listing) string {
	var codes []string
	switch l.edition {
	case "Modern Horizons":
		codes = []string{"H1R", "H2R"}
	case "Modern Horizons 2":
		codes = []string{"H2R"}
	}
	if !strings.Contains(l.variation, "Retro") {
		return ""
	}
	for _, code := range codes {
		if len(b.MatchInSet(canonical(b, l.name), code)) > 0 {
			return code
		}
	}
	return ""
}

// lookupName finds a listing without a number in its set: the one printing of
// the name, or the regular one of several where the title words none.
func lookupName(b *matcher.Backend, l listing) (string, error) {
	set, found := b.Sets[l.setCode]
	// A Japanese art is filed in its own language, which the wording finds
	if !found || strings.Contains(l.variation, "Japanese") {
		return "", nil
	}
	var fits, regular []matcher.Card
	for _, card := range b.MatchInSet(canonical(b, l.name), l.setCode) {
		if card.Language != "" && card.Language != "English" || !soldAs(card, l) ||
			!promoAgrees(b, l, card) || !treatmentAgrees(b, l, card) ||
			// "Everythingamajig (A)" is lettered as its number is
			len(l.variation) == 1 && !strings.HasSuffix(card.Number, strings.ToLower(l.variation)) {
			continue
		}
		fits = append(fits, card)
		number := atoi(digits(card.Number))
		if number > 0 && number <= set.BaseSetSize {
			regular = append(regular, card)
		}
	}
	if len(fits) > 1 && (l.variation == "Borderless" || l.variation == "Showcase") {
		fits = plainTreatment(l, fits)
	}
	switch {
	case len(fits) == 1:
		return inFinish(b, fits[0].UUID, l)
	case l.variation == "" && len(regular) == 1:
		return inFinish(b, regular[0].UUID, l)
	case l.variation == "" && len(fits) > 1:
		return "", fmt.Errorf("%w: %s", errAmbiguous, l.setCode)
	}
	return "", nil
}

// matchPair finds a two-sided token, numbered by both of its faces.
func matchPair(b *matcher.Backend, l listing) (string, error) {
	if l.setCode == "" {
		set, err := b.GetSetByName(l.edition)
		if err != nil {
			return "", matcher.ErrUnsupported
		}
		l.setCode = set.Code
	}
	code := cmp.Or(magic.SetTokenSetCode(b, l.setCode), l.setCode)
	for _, number := range []string{l.number, l.back} {
		if number == "" {
			continue
		}
		id := magic.MatchNativeTokenPair(b, code, number, l.name)
		if id == "" {
			id = magic.MatchTokenPairingBySetNumber(b, code, number, l.name, l.foil)
		}
		if id == "" {
			continue
		}
		cardID, err := b.MatchID(id, l.foil)
		if err != nil {
			return "", err
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			return "", err
		}
		// The datastore can hold one face alone, another product
		if strings.Contains(co.Number, "/") || strings.Contains(co.Name, " // ") {
			return cardID, nil
		}
	}
	return "", matcher.ErrUnsupported
}

// lookup finds a listing's set and number in the datastore, answering neither
// a card nor an error where it holds nothing under them. The datastore tells
// by a letter some printings the shops give one number: "96s" is the
// prerelease of 96, "210p" its promo pack copy and "308★" its foil.
func lookup(b *matcher.Backend, l listing) (string, error) {
	name := canonical(b, l.name)
	japanese := japaneseArtRE.MatchString(l.variation)
	known := false
	var fits, abroad []matcher.Card
	for _, code := range setCodes(b, l) {
		for _, card := range b.MatchInSet(name, code) {
			if !sameNumber(card.Number, l) {
				continue
			}
			if card.Language != "" && card.Language != "English" {
				if japanese || strings.EqualFold(card.Number, l.number) {
					abroad = append(abroad, card)
				}
				continue
			}
			known = true
			// A dagger is a variant of the same number, told by wording
			if l.variation != "" && strings.HasSuffix(card.Number, "†") {
				return "", nil
			}
			if soldAs(card, l) && promoAgrees(b, l, card) && treatmentAgrees(b, l, card) {
				fits = append(fits, card)
			}
		}
	}
	// Some arts were printed in one other language alone, under a number of
	// their own or the English card's with a star
	if len(abroad) == 1 && (japanese || !known || abroad[0].Number == l.number && strings.HasSuffix(l.number, "★")) {
		return inFinish(b, abroad[0].UUID, l)
	}
	if !known {
		return onlyPrinting(b, l, name)
	}

	if strings.HasSuffix(l.number, "★") {
		fits = slices.DeleteFunc(fits, func(card matcher.Card) bool { return card.Number != l.number })
	}
	want := l.number
	// A set with full art lands numbers the plain ones "251a"
	plain := slices.ContainsFunc(fits, func(card matcher.Card) bool {
		return card.Number == l.number+"a" && slices.Contains(card.Supertypes, "Basic")
	})
	if plain && !strings.Contains(l.variation, "Full Art") {
		want += "a"
	}
	for _, card := range fits {
		if strings.EqualFold(card.Number, want) {
			if l.variation != "" && strings.HasSuffix(card.Number, "a") && !plain {
				// A shop can letter every art "a" and word which it is
				return matchArt(b, l, card)
			}
			return inFinish(b, card.UUID, l)
		}
	}
	switch len(fits) {
	case 0:
		// A shop can give a treated foil the number of the card's other foil
		treated := treatedFoil(b, l, name)
		if treated != "" {
			return inFinish(b, treated, l)
		}
		return "", fmt.Errorf("%w: %s %s", errElsewhere, l.setCode, l.number)
	case 1:
		return inFinish(b, fits[0].UUID, l)
	}
	return "", fmt.Errorf("%w: %s %s", errAmbiguous, l.setCode, l.number)
}

// treatedFoil is the one printing of a card in a listing's set that has the
// foil treatment it words, and none where several or no printing does.
func treatedFoil(b *matcher.Backend, l listing, name string) string {
	var fits []matcher.Card
	for _, code := range setCodes(b, l) {
		for _, card := range b.MatchInSet(name, code) {
			if card.Language != "" && card.Language != "English" || !wordedFoil(l, card) ||
				!soldAs(card, l) || !promoAgrees(b, l, card) || !treatmentAgrees(b, l, card) {
				continue
			}
			fits = append(fits, card)
		}
	}
	if len(fits) != 1 {
		return ""
	}
	return fits[0].UUID
}

// wordedFoil reports whether a printing has a foil treatment a listing words.
func wordedFoil(l listing, card matcher.Card) bool {
	for word, has := range treatments {
		if strings.HasSuffix(word, " Foil") && strings.Contains(l.variation, word) && has(card) {
			return true
		}
	}
	return false
}

// specialRE finds the promo types of the foils and inks that titles name
// beside a card's border or frame, "Endurance (Borderless) (Textured Foil)".
var specialRE = regexp.MustCompile(`foil$|ink|^(?:doubleexposure|textured|gilded|embossed|oilslick|japanshowcase)$`)

// plainTreatment is the printings a border or frame alone names: those of no
// special foil. A borderless card with a showcase frame goes as borderless
// where the set has both.
func plainTreatment(l listing, cards []matcher.Card) []matcher.Card {
	var plain, bordered []matcher.Card
	for _, card := range cards {
		if slices.ContainsFunc(card.PromoTypes, specialRE.MatchString) ||
			l.variation == "Showcase" && !card.HasFrameEffect("showcase") {
			continue
		}
		plain = append(plain, card)
		if card.BorderColor != "borderless" {
			bordered = append(bordered, card)
		}
	}
	if l.variation == "Showcase" && len(bordered) > 0 {
		return bordered
	}
	return plain
}

// matchTabled finds the art or text a listing words among the cards of one
// number, in the matcher's table of them, or by the lights of an attraction.
func matchTabled(b *matcher.Backend, l listing) (string, error) {
	set := b.Sets[l.setCode]
	if set == nil {
		set, _ = b.GetSetByName(l.edition)
	}
	if set == nil || l.variation == "" {
		return "", nil
	}
	name := canonical(b, l.name)
	worded := strings.Trim(strings.ToLower(l.variation), `"`)
	number := ""
	for _, word := range []string{worded, strings.TrimSuffix(worded, " art"), strings.TrimSuffix(worded, " creature")} {
		number = cmp.Or(number, magic.VariantsTable[set.Name][name][word])
	}
	for _, card := range b.MatchInSet(name, set.Code) {
		lights := magic.AttractionLights(&card)
		lit := lights != "" && lights == strings.ReplaceAll(l.variation, "-", "/")
		if (lit || number != "" && card.Number == number) && soldAs(card, l) && (l.number == "" || sameNumber(card.Number, l)) {
			return inFinish(b, card.UUID, l)
		}
	}
	return "", nil
}

// matchPromo is the one promo of a card that a promo shelf can mean, a launch
// or a prerelease alike: the shops file both under "Prerelease Promos". A
// promo pack copy is never on that shelf, but can be on a plain "Promos" one.
func matchPromo(b *matcher.Backend, l listing) (string, error) {
	if l.variation != "" && l.variation != "Launch" && l.variation != "Prerelease" {
		return "", nil
	}
	set, err := b.GetSetByName(strings.Replace(l.edition, " Prerelease Promos", " Promos", 1))
	if err != nil || set.Type != "promo" || !strings.HasSuffix(l.edition, " Promos") {
		return "", nil
	}
	name := canonical(b, l.name)
	inPack := func(card matcher.Card) bool { return card.HasPromoType(magic.PromoTypePromoPack) }
	// A shelf not worded "Prerelease" can mean the promo pack copy, or the
	// bundle, store and Spotlight promos, which are of other sets
	if l.number+l.variation == "" && !strings.Contains(l.edition, "Prerelease") {
		if slices.ContainsFunc(b.MatchInSet(name, set.Code), inPack) {
			return "", nil
		}
		for _, code := range []string{set.ParentCode, "PSPL"} {
			if slices.ContainsFunc(b.MatchInSet(name, code), func(card matcher.Card) bool { return issuedAlone(b, card) }) {
				return "", nil
			}
		}
	}
	fits := slices.DeleteFunc(b.MatchInSet(name, set.Code), inPack)
	if len(fits) != 1 || !soldAs(fits[0], l) || l.number != "" && digits(fits[0].Number) != digits(l.number) {
		return "", nil
	}
	return inFinish(b, fits[0].UUID, l)
}

// matchArchive is the Japanese art of a Mystical Archive card.
func matchArchive(b *matcher.Backend, l listing) (string, error) {
	if l.number != "" || !strings.HasSuffix(l.edition, "Mystical Archive") || !strings.HasPrefix(l.variation, "Japanese") {
		return "", nil
	}
	for _, card := range b.MatchInSet(canonical(b, l.name), "STA") {
		if card.Language == "Japanese" {
			return inFinish(b, card.UUID, l)
		}
	}
	return "", nil
}

// matchArt finds the art a listing's letter names, unless its wording names
// another.
func matchArt(b *matcher.Backend, l listing, card matcher.Card) (string, error) {
	lettered, err := inFinish(b, card.UUID, l)
	if err != nil {
		return "", err
	}
	worded, wordErr := matchWording(b, l)
	if wordErr == nil && worded != lettered {
		return "", fmt.Errorf("%w: %s %s", errAmbiguous, l.setCode, l.number)
	}
	return lettered, nil
}

// setCodes lists the codes the datastore may file a listing under: the shop's,
// its tokens', and its promos', which the shops also spell "PRMKM", "PPECL"
// or as the set's own.
func setCodes(b *matcher.Backend, l listing) []string {
	if l.shelf {
		codes, err := b.Printings4Card(canonical(b, l.name))
		if err != nil {
			return nil
		}
		return codes
	}
	codes := []string{l.setCode, magic.SetTokenSetCode(b, l.setCode)}
	if strings.Contains(l.edition, "Promo") {
		codes = append(codes, "P"+l.setCode, "P"+strings.TrimPrefix(l.setCode, "PR"), "P"+strings.TrimPrefix(l.setCode, "PP"))
	}
	// The thick commanders of some decks are a set of their own, "OC21"
	if strings.Contains(l.variation, "Display Commander") {
		codes = append(codes, "O"+l.setCode)
	}
	slices.Sort(codes)
	return slices.Compact(codes)
}

// sameNumber reports whether a printing's number is the listing's, letters
// aside, or for a reprint numbered by its origin, of that origin.
func sameNumber(number string, l listing) bool {
	if l.origin != "" && l.number == "" {
		return strings.HasPrefix(number, l.origin+"-")
	}
	if l.origin == "" && l.setCode == "PLST" {
		// Some shops leave the origin out
		_, number, _ = strings.Cut(number, "-")
	}
	return strings.EqualFold(digits(number), digits(l.number))
}

// onlyPrinting finds a name printed once in its set, whose number a shop can
// have from another source: old sets carried none, and a promo shelf counts
// its cards from 1. A number past the regular cards of any other set, or a
// TCGplayer id that is not the printing's, means one the datastore lacks.
func onlyPrinting(b *matcher.Backend, l listing, name string) (string, error) {
	set, found := b.Sets[l.setCode]
	if !found || set.Type == "box" || set.Type != "promo" && atoi(digits(l.number)) > set.BaseSetSize {
		return "", nil
	}
	cards := b.MatchInSet(name, l.setCode)
	if set.Type == "promo" {
		// A promo's code on another set's name is that set's card
		named, err := b.GetSetByName(l.edition)
		if err == nil && named.Code != l.setCode {
			return "", nil
		}
		// The one printing in the listing's finish
		cards = slices.DeleteFunc(cards, func(card matcher.Card) bool {
			return card.Language != "" && card.Language != "English" || !soldAs(card, l)
		})
		// A code the edition does not name can be the shop's own for another
		// set: the printing has to be all that the title words
		if err != nil && len(cards) == 1 && !wordsHold(l, cards[0]) {
			return "", nil
		}
	}
	// Of a shop numbering like the datastore, only The List's cards and playtest
	// ones differ: these keep the number they print
	if len(cards) == 1 && l.exact != nil && l.setCode != "PLST" && !cards[0].HasPromoType(magic.PromoTypePlaytest) {
		return "", nil
	}
	if len(cards) != 1 || !soldAs(cards[0], l) || !promoAgrees(b, l, cards[0]) || !treatmentAgrees(b, l, cards[0]) {
		return "", nil
	}
	theirs := cards[0].Identifiers["tcgplayerProductId"]
	if l.tcgID != "" && theirs != "" && theirs != l.tcgID {
		return "", nil
	}
	// A picture of the card's other printing in the set is the shop's copy
	other, err := b.GetUUID(imageUUID(b, l))
	if err == nil && other.SetCode == l.setCode && other.Name == cards[0].Name && other.UUID != cards[0].UUID {
		return "", nil
	}
	return inFinish(b, cards[0].UUID, l)
}

// wordsHold reports whether a printing is the prerelease promo a listing's
// edition names and has every treatment its title words.
func wordsHold(l listing, card matcher.Card) bool {
	if strings.Contains(l.edition, "Prerelease") && !card.HasPromoType(magic.PromoTypePrerelease) {
		return false
	}
	for word, has := range treatments {
		if strings.Contains(l.variation, word) && !has(card) {
			return false
		}
	}
	return true
}

// matchWording leaves a listing to the matcher, and refuses an answer its
// number or promo contradicts, or one the wording did not decide.
func matchWording(b *matcher.Backend, l listing) (string, error) {
	if l.edition == "" {
		return "", fmt.Errorf("no %q in %s numbered %s", l.name, l.setCode, l.number)
	}
	in := matcher.InputCard{Name: l.name, Edition: l.edition, Variation: l.variation, Foil: l.foil}
	// The box toppers of Double Masters are its borderless cards
	in.Variation = strings.Replace(in.Variation, "Toppers", "Borderless", 1)
	if strings.Contains(l.edition, "Promo Pack") && !strings.Contains(l.variation, "Promo Pack") {
		in.Variation = strings.TrimSpace(in.Variation + " Promo Pack")
	}
	if l.etched {
		in.Finish = matcher.FinishEtched
	}
	cardID, err := b.Match(&in)
	if err != nil {
		return "", err
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	if l.foil && !co.Foil && !co.Etched {
		return "", fmt.Errorf("%w: %s", matcher.ErrCardWrongFinish, co)
	}
	_, known := b.Sets[l.setCode]
	if known && l.number == "" && co.SetCode != l.setCode {
		return "", fmt.Errorf("%w: %s on %s", errElsewhere, l.setCode, co)
	}
	if l.number+l.origin != "" && !sameNumber(co.Number, l) || !promoAgrees(b, l, co.Card) || !treatmentAgrees(b, l, co.Card) {
		return "", fmt.Errorf("%w: %s %s on %s", errElsewhere, l.setCode, l.number, co)
	}
	arts := 0
	for _, card := range b.MatchInSet(co.Name, co.SetCode) {
		if digits(card.Number) == digits(co.Number) && soldAs(card, l) && promoAgrees(b, l, card) {
			arts++
		}
	}
	// The dark mana symbol is the one Arabian Nights cards have unless worded
	dark := strings.Contains(l.variation, "Dark Mana") && !strings.HasSuffix(co.Number, "†")
	// A rainbow foil is the starred copy of a Secret Lair card
	rainbow := strings.Contains(l.variation, "Rainbow Foil") && strings.HasSuffix(co.Number, "★")
	if arts > 1 && !dark && !rainbow && (l.variation != "" || !strings.EqualFold(digits(co.Number), co.Number)) {
		// The matcher can settle on the first of several arts whatever the
		// wording says
		blank := matcher.InputCard{Name: l.name, Edition: l.edition, Foil: l.foil, Finish: in.Finish}
		blankID, blankErr := b.Match(&blank)
		if l.variation == "" || blankErr == nil && blankID == cardID {
			return "", fmt.Errorf("%w: %s", errAmbiguous, co)
		}
	}
	return cardID, nil
}

// promoAgrees reports whether a printing is the promo a listing words, or
// none where it words none. A prerelease or promo pack copy shares its number
// with the other promos of the card, and an edition can be the promo packs'.
func promoAgrees(b *matcher.Backend, l listing, card matcher.Card) bool {
	promos := strings.Contains(l.edition, "Promo")
	// A launch or intro pack promo can sit on a "Prerelease Promos" shelf, so it
	// tells only where the title words nothing else, or a treatment alone, and
	// the set has a prerelease of the card
	_, treated := treatments[l.variation]
	shelved := strings.Contains(l.edition, "Prerelease")
	prerelease := strings.Contains(l.variation, "Prerelease") ||
		shelved && (l.variation == "" || treated) && slices.ContainsFunc(b.MatchInSet(card.Name, card.SetCode), func(other matcher.Card) bool {
			return other.HasPromoType(magic.PromoTypePrerelease)
		})
	pack := strings.Contains(l.variation, "Promo Pack")
	packs := strings.Contains(l.edition, "Promo Pack")
	for _, promo := range []struct {
		said, shelved bool
		kind          string
	}{{prerelease, shelved, magic.PromoTypePrerelease}, {pack, packs, magic.PromoTypePromoPack}} {
		has := card.HasPromoType(promo.kind)
		if promo.said && !has || has && !promo.said && !promo.shelved && promos {
			return false
		}
	}
	// A promo is not the set's regular printing
	set := b.Sets[card.SetCode]
	return !promos || set == nil || set.Type == "promo" || set.Type == "box" ||
		len(card.PromoTypes) > 0 || set.BaseSetSize > 0 && atoi(digits(card.Number)) > set.BaseSetSize
}

// "JP Alternate Art" and "Japanese Alternate Art"
var japaneseArtRE = regexp.MustCompile(`(?:JP|Japanese) Alternate`)

// treatments are the wordings a printing can be checked against.
var treatments = map[string]func(matcher.Card) bool{
	"Extended Art":   func(c matcher.Card) bool { return c.HasFrameEffect("extendedart") },
	"Borderless":     func(c matcher.Card) bool { return c.BorderColor == "borderless" },
	"Toppers":        func(c matcher.Card) bool { return c.BorderColor == "borderless" },
	"Retro Frame":    func(c matcher.Card) bool { return c.FrameVersion == "1997" },
	"Dungeon Module": func(c matcher.Card) bool { return c.HasFrameEffect("showcase") },
	"Halo Foil":      func(c matcher.Card) bool { return c.HasPromoType(magic.PromoTypeHaloFoil) },
	"Surge Foil":     func(c matcher.Card) bool { return c.HasPromoType(magic.PromoTypeSurgeFoil) },
	"Ripple Foil":    func(c matcher.Card) bool { return c.HasPromoType(magic.PromoTypeRippleFoil) },
	"Fracture Foil":  func(c matcher.Card) bool { return c.HasPromoType(magic.PromoTypeFractureFoil) },
	"Confetti Foil":  func(c matcher.Card) bool { return c.HasPromoType(magic.PromoTypeConfettiFoil) },

	"Step-and-Compleat Foil": func(c matcher.Card) bool { return c.HasPromoType(magic.PromoTypeStepAndCompleat) },

	"Foil Etched":    func(c matcher.Card) bool { return c.HasFinish(matcher.FinishEtched) },
	"Future Sight":   func(c matcher.Card) bool { return c.FrameVersion == "future" },
	"Costco Bundle":  func(c matcher.Card) bool { return c.HasPromoType(magic.PromoTypeResale) },
	"SDCC Exclusive": func(c matcher.Card) bool { return c.HasPromoType("convention") },
}

// treatmentAgrees reports whether a printing has the treatment a listing
// words, wherever another printing in the set does: the shops word some the
// datastore does not mark, and number others as the regular card.
func treatmentAgrees(b *matcher.Backend, l listing, card matcher.Card) bool {
	// Some serialized printings share the number of the card's other foil
	serialized := strings.Contains(l.variation, "Serialized")
	if strings.Contains(l.variation, "Oversized") && !card.IsOversized ||
		serialized && !card.HasPromoType(magic.PromoTypeSerialized) || !serialized && strings.HasSuffix(card.Number, "z") ||
		japaneseArtRE.MatchString(l.variation) && card.Language != "Japanese" ||
		strings.Contains(l.variation, "Display Commander") && !card.HasPromoType(magic.PromoTypeThickDisplay) {
		return false
	}
	for word, has := range treatments {
		if strings.Contains(l.variation, word) && !has(card) &&
			slices.ContainsFunc(b.MatchInSet(card.Name, card.SetCode), has) {
			return false
		}
	}
	return true
}

func soldAs(card matcher.Card, l listing) bool {
	switch {
	case l.etched:
		return card.HasFinish(matcher.FinishEtched)
	case l.foil:
		return card.HasFinish(matcher.FinishFoil) || card.HasFinish(matcher.FinishEtched)
	}
	return card.HasFinish(matcher.FinishNonfoil)
}

// inFinish returns a printing in the finish a listing sells, which calls an
// etched foil a foil where the printing has no other.
func inFinish(b *matcher.Backend, uuid string, l listing) (string, error) {
	co, err := b.GetUUID(uuid)
	if err != nil {
		return "", err
	}
	etched := l.etched || l.foil && !co.HasFinish(matcher.FinishFoil)
	cardID, err := b.MatchID(uuid, l.foil, etched)
	if err != nil {
		return "", err
	}
	landed, err := b.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	if (landed.Foil || landed.Etched) != (l.foil || l.etched) || l.etched && !landed.Etched {
		return "", fmt.Errorf("%w: %s", matcher.ErrCardWrongFinish, landed)
	}
	return cardID, nil
}

// canonical spells a name the way the datastore does: "Spirit Token" is
// Spirit, and either face names a double-faced card.
func canonical(b *matcher.Backend, name string) string {
	walker, found := strings.CutPrefix(name, "Emblem - ")
	if found {
		name = walker + " Emblem"
	}
	front, _, _ := strings.Cut(name, " // ")
	// A flavor name can come before or after the card's own
	before, after, _ := strings.Cut(name, " - ")
	for _, try := range []string{name, front, magic.CleanFaceName(name), before, after} {
		if try == "" {
			continue
		}
		ids, err := b.SearchEquals(try)
		if err != nil || len(ids) == 0 {
			continue
		}
		co, err := b.GetUUID(ids[0])
		if err == nil {
			return co.Name
		}
	}
	return name
}

var digitsRE = regexp.MustCompile(`\d+$`)

// digits reads a number without its letters: 210 for "210p", and "ALA-103"
// for a List reprint numbered by its origin.
func digits(number string) string {
	origin, last, found := strings.Cut(number, "-")
	if !found {
		origin, last = "", number
	}
	// "B03" of the guild kits' lands is what cleanNumber calls B3
	last = paddingRE.ReplaceAllString(strings.TrimRight(last, "abcdefghijklmnopqrstuvwxyz★†"), "$1$2")
	if !digitsRE.MatchString(last) {
		return number
	}
	return origin + last
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}
