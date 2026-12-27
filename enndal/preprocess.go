package enndal

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
	"github.com/mtgban/go-mtgban/matcher/sealed"
)

// code is a store code split into its parts: "ECL-MW-0004-EN-NM-normal" is
// set ECL, a white mythic, number 0004, an English copy at NM, nonfoil. The
// grade is missing from newer sets' codes and the language from some store
// rows'. Between set and number most codes carry the rarity and colour;
// others say what the card is instead: "MH2-token-001",
// "Promo-Judge-1-001", "TRK-playpromo-RR-0005". A variant after the number
// says where the copy came from: an alternate art is the number's "★", a
// booster's origin is the plain SKU's printing. A serialized foil ends
// "-foil-serial".
type code struct {
	Set, Qualifier, Number, Variant, Language, Grade, Finish string
}

var (
	reCode = regexp.MustCompile(`^([A-Za-z0-9_]+)(?:-(.+?))?-([0-9]+[a-z]?|[A-Z]+[0-9]+)(?:-(alternate_art|collector_booster|draft_set_booster))?(?:-([A-Za-z]{2}))?(?:-([A-Za-z]{2}))?-([A-Za-z_]+)$`)

	// rePromoNumber is a promo code that glues its set and number,
	// "promo-PLG21_003".
	rePromoNumber = regexp.MustCompile(`^(?i:promo)-([A-Za-z0-9]+)_([0-9]+)-`)

	codeNoise = strings.NewReplacer("+", "", " ", "")
)

// draftSetBooster is the origin of a foil sold apart from the plain SKU's,
// which is the same printing: "STA-MB-090-draft_set_booster-JP-NM-foil".
const draftSetBooster = "draft_set_booster"

func parseCode(s string) (code, bool) {
	s = rePromoNumber.ReplaceAllString(codeNoise.Replace(s), "Promo-$1-$2-")
	// A serialized foil's finish is two words, read as one.
	s = strings.Replace(s, "-foil-serial", "-foil_serial", 1)
	m := reCode.FindStringSubmatch(s)
	if m == nil {
		return code{}, false
	}
	c := code{Set: m[1], Qualifier: m[2], Number: m[3], Variant: m[4], Language: strings.ToUpper(m[5]), Grade: strings.ToUpper(m[6]), Finish: strings.ToLower(m[7])}
	// A lone two-letter segment is the grade where it is one.
	_, err := enndalCondition(c.Language)
	if c.Grade == "" && err == nil {
		c.Language, c.Grade = "", c.Language
	}
	if c.Variant == "alternate_art" {
		c.Number += "★"
	}
	return c, true
}

var reRarityColour = regexp.MustCompile(`^[A-Z]{1,3}$`)

// plain reports whether a code's qualifier is only the rarity and colour, so
// its number is the set's own.
func (c code) plain() bool {
	return reRarityColour.MatchString(c.Qualifier)
}

// token reports whether the code is a token's or a sticker's, neither of which
// the store numbers the catalog's way.
func (c code) token() bool {
	return strings.EqualFold(c.Set, "token") || strings.EqualFold(c.Qualifier, "token") || strings.EqualFold(c.Qualifier, "sticker")
}

// title is a listing's name split into its parts:
// "【Foil】(10E-RW)Angelic Chorus/天使の合唱【英語】".
type title struct {
	Tags []string

	// Trailing are the tags after the name, "Vorpal Sword【Ampersand Foil】".
	Trailing []string

	// Group is the parenthesised code, "10E-RW", "Promo-Buy_a_Box".
	Group string
	Set   string
	Name  string

	// Year tells a promo's printings apart, "Wasteland/不毛の大地 (2010年度版)".
	Year string
}

var (
	reTitle = regexp.MustCompile(`^((?:【[^】]*】|★[^★]*★)*)\(+([^)]+)\)(.+)$`)

	// reTag is a tag in either bracket, "【英語】" or "（日本語）".
	reTag       = regexp.MustCompile(`【([^】]*)】|（([^）]*)）`)
	reTrailing  = regexp.MustCompile(`\s*(?:【[^】]*】|（[^）]*）|\([^)]*\)|\[[^\]]*\])\s*$`)
	reSetPrefix = regexp.MustCompile(`^[A-Za-z0-9]+`)
	reGroup     = regexp.MustCompile(`^\([A-Z0-9]+-[A-Z]{1,3}\)`)
	reQuoted    = regexp.MustCompile(`^『[^』]*』\s*`)
	reYear      = regexp.MustCompile(`\(((?:19|20)[0-9]{2})(?:年度版)?\)`)

	// reFlavorFace is the other face's flavor name a Godzilla card carries,
	// "Spacegodzilla, Death Corona[Spacegodzilla, Void Invader]".
	reFlavorFace = regexp.MustCompile(`\[[^\]]*\]$`)
)

func parseTitle(s string) (title, bool) {
	m := reTitle.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return title{}, false
	}
	var tags []string
	for _, tag := range reTag.FindAllStringSubmatch(m[1], -1) {
		tags = append(tags, cmp.Or(tag[1], tag[2]))
	}
	// A few titles give two groups: "(MID-Promo)(MID-CU)Consider".
	name := reGroup.ReplaceAllString(m[3], "")
	// A source-material card names its piece first: "『ドナテロの六尺棒』Shadowspear".
	name = reQuoted.ReplaceAllString(name, "")
	var trailing []string
	for {
		trimmed := reTrailing.ReplaceAllString(name, "")
		if trimmed == name {
			break
		}
		for _, tag := range reTag.FindAllStringSubmatch(name[len(trimmed):], -1) {
			trailing = append(trailing, cmp.Or(tag[1], tag[2]))
		}
		name = trimmed
	}
	// A flavor name can stand before the tags and the card's own name after:
	// "Unstable Harmonics【No.478】【英語】Rhystic Study".
	flavor, _, _ := strings.Cut(name, "【")
	if flavor != "" {
		for _, tag := range reTag.FindAllStringSubmatch(name[len(flavor):], -1) {
			trailing = append(trailing, cmp.Or(tag[1], tag[2]))
		}
		name = flavor
	}
	var year string
	y := reYear.FindStringSubmatch(m[3])
	if y != nil {
		year = y[1]
	}
	// A set code with an underscore, "Summer_Magic", is read whole.
	set := reSetPrefix.FindString(m[2])
	head, _, _ := strings.Cut(m[2], "-")
	_, found := setAliases[head]
	if found {
		set = head
	}
	return title{
		Tags:     tags,
		Trailing: trailing,
		Group:    m[2],
		Set:      set,
		Name:     cardName(name),
		Year:     year,
	}, true
}

// nonFoil reports whether the title says the card is not foil.
func (t title) nonFoil() bool {
	return slices.ContainsFunc(slices.Concat(t.Tags, t.Trailing), nonFoilTag)
}

// titleFinishes are the special foils a title's tag names, which the code
// only calls a foil.
var titleFinishes = map[string]string{
	"Surge Foil":     magic.PromoTypeSurgeFoil,
	"サージ":            magic.PromoTypeSurgeFoil,
	"Ampersand Foil": magic.PromoTypeEmbossed,
	"ステップ・アンド・コンプリート": magic.PromoTypeStepAndCompleat,
}

// nonFoilTag reports whether a tag says the card is not foil.
func nonFoilTag(tag string) bool {
	lower := strings.ToLower(tag)
	return strings.Contains(lower, "non-foil") || strings.Contains(lower, "nonfoil")
}

// foilTag reports whether a tag says the card is foil, not that it is not.
func foilTag(tag string) bool {
	lower := strings.ToLower(tag)
	if nonFoilTag(tag) {
		return false
	}
	return strings.Contains(lower, "foil") || strings.Contains(tag, "フォイル") || strings.Contains(tag, "ネオンインク")
}

// apply reads the finish a title's tags state over the code's: an etched
// card's code often says foil, and a foil's code sometimes says normal.
func (t title) apply(f finish) finish {
	tags := slices.Concat(t.Tags, t.Trailing)
	if slices.ContainsFunc(tags, func(tag string) bool { return strings.Contains(tag, "エッチング仕様") }) {
		return finish{Etched: true}
	}
	if slices.ContainsFunc(tags, foilTag) && !f.Foil && !f.Etched {
		f.Foil = true
	}
	if t.nonFoil() {
		f.Foil = false
	}
	if len(f.Promos) > 0 || !f.Foil {
		return f
	}
	for _, tag := range tags {
		for word, promo := range titleFinishes {
			if strings.Contains(tag, word) {
				f.Promos = []string{promo}
			}
		}
	}
	return f
}

// cardNames are the names the store spells or translates its own way.
var cardNames = map[string]string{
	"Battra, the Dark Destruction Beast":      "Dirge Bat",
	"Mothra's Giant Cocoon":                   "Mysterious Egg",
	"Plans":                                   "Plains",
	"Ultimate Fighting Weapon, Mechagodzilla": "Crystalline Giant",
	"Wernog, Rider's Chaptain":                "Wernog, Rider's Chaplain",
	"真髄の針":                                    "Pithing Needle",
	"秘本に縛られし者、プロスパー":                          "Prosper, Tome-Bound",
}

func cardName(s string) string {
	name := englishName(s)
	return cmp.Or(cardNames[name], name)
}

// englishName reads the English name off "English/日本語", where a split card
// is "Assure/確証 + Assemble/確立" and an adventure "A // B/日本語".
func englishName(s string) string {
	var halves []string
	for half := range strings.SplitSeq(s, " + ") {
		half = reFlavorFace.ReplaceAllString(beforeSlash(half), "")
		halves = append(halves, strings.TrimSpace(half))
	}
	return strings.Join(halves, " // ")
}

// beforeSlash cuts at the first slash that is not part of " // ".
func beforeSlash(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] != '/' {
			continue
		}
		if i+1 < len(s) && s[i+1] == '/' {
			i++
			continue
		}
		return s[:i]
	}
	return s
}

// setAliases maps the store's set codes that MTGJSON spells differently.
var setAliases = map[string]string{
	"PLIST":   "PLST",
	"A30":     "30A",
	"PO2":     "P02",
	"PC1":     "HOP",
	"MPS2":    "MP2",
	"MPS_AKH": "MP2",
	"MPS_HOU": "MP2",
	// Vendor spellings of catalog sets.
	"V08":          "DRB",
	"ANN":          "E01",
	"FRF_UGIN":     "UGIN",
	"EVG":          "DD1",
	"DD3_EVG":      "EVG",
	"DD3_GVL":      "GVL",
	"DD3_DVD":      "DVD",
	"DD3_JVC":      "JVC",
	"Summer_Magic": "SUM",
	// Promo kinds the store names, filed in a catalog set of their own.
	"GURULand":               "PGRU",
	"30th":                   "P30A",
	"MCQ":                    "PPRO",
	"PSPL2026":               "PSPL",
	"Champs":                 "PCMP",
	"Standard_Showdown_2017": "PSS2",
	"GP":                     "PGPX",
	"JSS":                    "PSUS",
	"APACLand":               "PALP",
	"EUROLand":               "PELP",
	"PWFM":                   "PWCS",
	"PWFM2023spring":         "PWCS",
	"PWS":                    "PWCS",
	"PWCS2025summer":         "PWCS",
}

// finish is how a code's finish reads: foil, etched or neither, and the promo
// types of a special foil, one of which the printing has to carry.
type finish struct {
	Foil, Etched bool
	Promos       []string

	// BlackBorder is a foreign black-bordered copy of a white-bordered set.
	BlackBorder bool

	// FoilOnly lets a nonfoil row take the foil of a printing made in foil
	// alone.
	FoilOnly bool

	// Offer is a buylist SKU, whose template offers printings in finishes they
	// were never made in.
	Offer bool
}

func special(promos ...string) finish {
	return finish{Foil: true, Promos: promos}
}

// finishes reads a code's finish, with the store's typos and any trailing
// underscore taken off first.
var finishes = map[string]finish{
	"normal":           {},
	"foil":             {Foil: true},
	"etched":           {Etched: true},
	"promo":            {},
	"fbb":              {BlackBorder: true},
	"promo_foil":       {Foil: true},
	"foil_serial":      special(magic.PromoTypeSerialized),
	"surgefoil":        special(magic.PromoTypeSurgeFoil),
	"fracturefoil":     special(magic.PromoTypeFractureFoil),
	"fractured_foil":   special(magic.PromoTypeFractureFoil),
	"facetfoil":        special(magic.PromoTypeFacetFoil),
	"confetti_foil":    special(magic.PromoTypeConfettiFoil),
	"halo_foil":        special(magic.PromoTypeHaloFoil),
	"dragonscale_foil": special(magic.PromoTypeDragonScaleFoil),
	// A silver foil is the one foil at its number; the catalog does not tag it.
	"silverfoil":        {Foil: true},
	"gilded":            special(magic.PromoTypeGilded),
	"doublerainbowfoil": special(magic.PromoTypeDoubleRainbow, magic.PromoTypeRainbowFoil),
	// A double rainbow foil is "rainbowfoil" in some sets.
	"double_rainbow_foil": special(magic.PromoTypeDoubleRainbow, magic.PromoTypeRainbowFoil),
	"raised_foil":         special(magic.PromoTypeRaisedFoil),
	"silver_scroll_foil":  special(magic.PromoTypeSilverScroll),
	// The matte Invention is the glossy SKU's printing, as sameNotes says of the store.
	"mat": {Foil: true},
	// Modern Horizons 3's textured foil, filed as etched where the printing is.
	"other": {Foil: true},
	// A foreign white-bordered copy.
	"euro": {},
}

var finishTypos = map[string]string{
	"nomal":         "normal",
	"nromal":        "normal",
	"fractured_foi": "fractured_foil",
	"norma":         "normal",
	"noraml":        "normal",
}

func readFinish(s string) (finish, bool) {
	s = strings.TrimRight(s, "_")
	s = cmp.Or(finishTypos[s], s)
	f, found := finishes[s]
	return f, found
}

// codeLanguages reads a buylist SKU's language.
var codeLanguages = map[string]string{
	"EN": "English",
	"JP": "Japanese",
	"IT": "Italian",
	"DE": "German",
	"FR": "French",
	"PH": "Phyrexian",
}

// tagLanguages reads the language a title's tag names.
var tagLanguages = map[string]string{
	"英語":       "English",
	"日本語":      "Japanese",
	"イタリア語":    "Italian",
	"ドイツ語":     "German",
	"フランス語":    "French",
	"スペイン語":    "Spanish",
	"ポルトガル語":   "Portuguese (Brazil)",
	"中国語簡体字":   "Chinese Simplified",
	"ファイレクシア語": "Phyrexian",
	"ドワーフ語":    "Dwarvish",
}

// language is the language a title's tags state, or "".
func (t title) language() string {
	for _, tag := range slices.Concat(t.Tags, t.Trailing) {
		for word, language := range tagLanguages {
			if strings.Contains(tag, word) {
				return language
			}
		}
	}
	return ""
}

// rowLanguages reads the language opening a store row's label.
var rowLanguages = map[string]string{
	"English":            "English",
	"Japanese":           "Japanese",
	"Italian":            "Italian",
	"French":             "French",
	"German":             "German",
	"Spanish":            "Spanish",
	"Portuguese":         "Portuguese (Brazil)",
	"Korean":             "Korean",
	"Russian":            "Russian",
	"Chinese Simplified": "Chinese Simplified",
	"Phyrexian":          "Phyrexian",
}

// resolve finds the printing a code stands for, by the set and number when
// they name exactly one printing of the card in that language and finish.
// Where they name none, a plain code falls back to name and set, and the
// matcher refuses what it cannot tell apart; a code that says more than the
// rarity and colour ("M19-ch-001") is refused.
func resolve(b *matcher.Backend, t title, c code, language string, f finish) (*matcher.InputCard, error) {
	set := setCode(t.Set)
	number := strings.TrimLeft(c.Number, "0")
	land, found := landNumbers[set][number]
	if found && magic.IsBasicLand(t.Name) {
		number = land
	}
	// The matcher files a black-bordered copy by its language.
	if f.BlackBorder || strings.HasPrefix(c.Qualifier, "FBB") {
		black, found := blackBorders[set]
		if !found {
			return nil, fmt.Errorf("no black-bordered %s for %s", set, t.Name)
		}
		return &matcher.InputCard{Name: t.Name, Edition: black, Variation: number, Language: language}, nil
	}
	_, err := b.GetSet(set)
	if err != nil {
		return nil, fmt.Errorf("unknown edition %s for %s", set, t.Name)
	}
	topper, found := boxToppers[set]
	if found && strings.Contains(c.Qualifier, "Box_Topper") {
		set, number = topper.set, topper.prefix+number
	}
	n, err := strconv.Atoi(number)
	// 30th Anniversary Edition's cards are numbered one short from 136 to the
	// lands.
	if err == nil && set == "30A" && len(atNumber(b, t.Name, set, number)) == 0 && len(atNumber(b, t.Name, set, strconv.Itoa(n+1))) > 0 {
		number = strconv.Itoa(n + 1)
	}
	// BFZ's and ZEN's regular-art lands are the store's "b", the catalog's "a".
	if (set == "BFZ" || set == "ZEN") && strings.HasSuffix(number, "b") {
		number = strings.TrimSuffix(number, "b") + "a"
	}

	if set == "MB1" || set == "PLST" {
		var err error
		set, number, err = listPrinting(b, t, c, set, number, f)
		if err != nil {
			return nil, err
		}
	}
	// PLS's alternate arts are the store's "b", the catalog's "★".
	base, found := strings.CutSuffix(number, "b")
	if found && len(atNumber(b, t.Name, set, number)) == 0 && len(atNumber(b, t.Name, set, base+"★")) > 0 {
		number = base + "★"
	}

	// A meld card's front is the store's "163a", the catalog's "163".
	base, found = strings.CutSuffix(number, "a")
	if found && slices.ContainsFunc(atNumber(b, t.Name, set, base), func(card matcher.Card) bool { return card.Layout == "meld" }) {
		number = base
	}

	// Commander's Arsenal shares the Anthology's code, and is all foil.
	if set == "CMA" && f.Foil && len(atNumber(b, t.Name, "CM1", number)) > 0 {
		set = "CM1"
	}

	printed := atNumber(b, t.Name, set, number)
	// A code copied from another card, under a title numbered right.
	if len(printed) == 0 {
		for _, tag := range t.Trailing {
			no, found := strings.CutPrefix(tag, "No.")
			if found && len(atNumber(b, t.Name, set, strings.TrimLeft(no, "0"))) > 0 {
				number = strings.TrimLeft(no, "0")
				printed = atNumber(b, t.Name, set, number)
			}
		}
	}
	// The set the code names wins over the title's, which is a parent's for
	// "BRR" and "BOT" under "BRO", or another set's (ALA 250 under an SNC title).
	codeSet := setCode(c.Set)
	if codeSet != set && len(atNumber(b, t.Name, codeSet, number)) > 0 {
		set = codeSet
		printed = atNumber(b, t.Name, set, number)
	}
	inLang := inLanguage(b, printed, language)
	// A copy the set files under a child set of its own, Legends Italian's
	// LEGITA. The black-bordered copy is reached by an FBB code alone.
	if len(inLang) == 0 {
		for _, child := range b.AllSets {
			if b.Sets[child].ParentCode == set && child != blackBorders[set] {
				inLang = inLanguage(b, atNumber(b, t.Name, child, number), language)
			}
			if len(inLang) > 0 {
				break
			}
		}
	}
	// A printing made in one language alone, Phyrexian or Klingon, is that
	// language's whatever the store calls it.
	if len(inLang) == 0 && language == "English" && len(printed) > 0 {
		inLang = printed
		for _, card := range printed {
			if card.Language != printed[0].Language {
				inLang = nil
			}
		}
		if len(inLang) > 0 {
			language = printed[0].Language
		}
	}
	// A copy in a language the printing was not made in is not priced.
	if len(printed) > 0 && len(inLang) == 0 {
		return nil, matcher.ErrUnsupported
	}
	cards := inFinish(inLang, f)
	if len(cards) == 0 && (f.Foil || f.Etched) {
		var err error
		cards, err = marked(b, t, set, number, language, f)
		if err != nil {
			return nil, err
		}
	}
	if len(cards) == 0 && f.FoilOnly && !f.Foil && !f.Etched {
		cards = slices.DeleteFunc(inLang, func(card matcher.Card) bool {
			return !card.HasFinish(matcher.FinishFoil) || card.HasFinish(matcher.FinishNonfoil) || card.HasFinish(matcher.FinishEtched)
		})
		if len(cards) > 0 {
			f = finish{Foil: true}
		}
	}
	// A foil SKU of a printing made in etched alone is the etched one.
	if len(cards) == 0 && f.Foil && len(f.Promos) == 0 {
		cards = slices.DeleteFunc(inFinish(inLang, finish{Etched: true}), func(card matcher.Card) bool {
			return card.HasFinish(matcher.FinishFoil) || card.HasFinish(matcher.FinishNonfoil)
		})
		if len(cards) > 0 {
			f = finish{Etched: true}
		}
	}
	if len(cards) == 1 {
		// The matcher admits a token only by a name that says so.
		if cards[0].Layout == "token" {
			return &matcher.InputCard{Name: t.Name, Edition: set, Variation: cards[0].Number, Foil: f.Foil, Language: language}, nil
		}
		id, err := b.MatchIDFinish(cards[0].UUID, finishName(f))
		if err != nil {
			return nil, err
		}
		return &matcher.InputCard{ID: id, Foil: f.Foil, Finish: finishName(f), Language: language}, nil
	}
	if len(cards) > 1 {
		alias := matcher.NewAliasingError()
		for _, card := range cards {
			alias.Dupes = append(alias.Dupes, card.UUID)
		}
		return nil, alias
	}
	for word, variation := range promoWords {
		if strings.Contains(c.Qualifier, word) && len(printed) == 0 {
			return &matcher.InputCard{Name: t.Name, Edition: set, Variation: variation, Foil: f.Foil, Language: language}, nil
		}
	}
	if f.Offer && !f.Etched && len(f.Promos) == 0 && len(printed) > 0 && !slices.ContainsFunc(printed, func(card matcher.Card) bool { return card.HasFinish(finishName(f)) }) {
		return nil, matcher.ErrUnsupported
	}
	// The name alone would land on the set's plain printing, so a number with a
	// letter ("402b") or an etched copy, which name another, is refused.
	if len(f.Promos) > 0 || !c.plain() || len(printed) > 0 ||
		f.Etched || strings.ContainsFunc(number, unicode.IsLetter) {
		return nil, fmt.Errorf("no printing of %s at %s %s in %s", t.Name, set, c.Number, describe(f))
	}
	return &matcher.InputCard{Name: t.Name, Edition: set, Foil: f.Foil, Language: language}, nil
}

var reSymbolTag = regexp.MustCompile(`^([A-Za-z0-9]+)シンボル$`)

// listPrinting reads a Mystery Booster or The List card as the PLST printing
// it is: MB1's own booster names one per card, and a The List card names its
// origin set by a title tag or by its code's qualifier. A card with several
// PLST printings and no origin, only the store's own index, is unsupported.
func listPrinting(b *matcher.Backend, t title, c code, set, number string, f finish) (string, string, error) {
	if set == "MB1" {
		plst := sealed.MB1PLSTNumber(b, t.Name, f.Foil)
		if plst == "" {
			return set, number, nil
		}
		return "PLST", plst, nil
	}
	// The number is PLST's own where recoded gave one.
	if len(atNumber(b, t.Name, set, number)) > 0 {
		return set, number, nil
	}
	origin := ""
	for _, tag := range slices.Concat(t.Tags, t.Trailing) {
		m := reSymbolTag.FindStringSubmatch(tag)
		if m != nil {
			origin = setCode(m[1])
		}
	}
	for part := range strings.SplitSeq(c.Qualifier, "-") {
		_, err := b.GetSet(setCode(part))
		if origin == "" && err == nil {
			origin = setCode(part)
		}
	}
	// A dagger marks a twin of a printing, which the plain one wins.
	cards := slices.DeleteFunc(inFinish(b.MatchInSet(t.Name, set), f), func(card matcher.Card) bool {
		return strings.HasSuffix(card.Number, "†")
	})
	if origin != "" {
		cards = slices.DeleteFunc(cards, func(card matcher.Card) bool {
			return !strings.HasPrefix(card.Number, origin+"-")
		})
	}
	if len(cards) > 1 && origin == "" {
		return set, number, matcher.ErrUnsupported
	}
	if len(cards) == 1 {
		return set, cards[0].Number, nil
	}
	return set, number, nil
}

// marked finds a special finish filed at its own number, "130★", "681Φ" or
// "748z". A plain foil never takes a surge foil's number, as it was not made.
func marked(b *matcher.Backend, t title, set, number, language string, f finish) ([]matcher.Card, error) {
	marks := []string{"★"}
	if slices.Contains(f.Promos, magic.PromoTypeStepAndCompleat) {
		// The store's "633p" is the catalog's "633Φ".
		marks, number = append(marks, "Φ"), strings.TrimSuffix(number, "p")
	}
	if slices.Contains(f.Promos, magic.PromoTypeDoubleRainbow) || slices.Contains(f.Promos, magic.PromoTypeSerialized) {
		marks = append(marks, "z")
	}
	for _, mark := range marks {
		cards := inFinish(inLanguage(b, atNumber(b, t.Name, set, number+mark), language), f)
		if len(cards) == 0 {
			continue
		}
		if len(f.Promos) == 0 && !slices.ContainsFunc(cards, func(card matcher.Card) bool { return !card.HasPromoType(magic.PromoTypeSurgeFoil) }) {
			return nil, matcher.ErrUnsupported
		}
		return cards, nil
	}
	return nil, nil
}

// landNumbers are the catalog's numbers of the basic lands the store numbers
// in another order, read off the art of both. It reads before the black-border
// branch, so a black-bordered land goes through its white-bordered set's row.
var landNumbers = map[string]map[string]string{
	"2ED": {
		"289": "288", "294": "295",
	},
	"3ED": {
		"292": "293", "293": "292", "295": "296", "296": "295", "298": "299", "299": "298",
		"301": "302", "302": "301", "304": "305", "305": "304",
	},
	"4ED": {
		"365": "366", "366": "365", "367": "369", "368": "367", "369": "368", "370": "371",
		"371": "372", "372": "370", "373": "375", "375": "373", "377": "378", "378": "377",
	},
	"5ED": {
		"431": "432", "432": "433", "433": "431", "435": "437", "437": "435", "438": "440",
		"440": "441", "441": "438", "443": "445", "445": "443", "447": "448", "448": "447",
	},
	"BRB": {
		"101": "124", "102": "125", "103": "126", "104": "127", "105": "128", "106": "129",
		"107": "130", "108": "131", "109": "132", "115": "133", "116": "134", "117": "135",
		"118": "136", "119": "115", "120": "116", "121": "117", "122": "118", "123": "119",
		"124": "120", "125": "121", "126": "122", "127": "123", "128": "101", "129": "102",
		"130": "103", "131": "104", "132": "105", "133": "106", "134": "107", "135": "108",
		"136": "109",
	},
	"ICE": {
		"367": "368", "368": "369", "369": "370", "370": "373", "371": "374", "372": "375",
		"373": "376", "374": "377", "375": "378", "376": "380", "377": "381", "378": "382",
	},
	"LEA": {
		"288": "286", "289": "287", "291": "288", "292": "289", "294": "291", "295": "290",
		"297": "293", "298": "292", "300": "295", "301": "294",
	},
	"LEB": {
		"294": "295", "295": "294", "297": "298", "298": "297", "300": "301", "301": "300",
	},
	"P02": {
		"151": "153", "153": "151", "154": "156", "155": "154", "156": "155", "157": "158",
		"158": "159", "159": "157", "160": "162", "162": "160", "163": "165", "165": "163",
	},
	"POR": {
		"197": "198", "198": "197", "205": "207", "206": "205", "207": "206", "210": "211",
		"211": "210", "213": "215", "214": "213", "215": "214",
	},
}

// blackBorders are the black-bordered printings of white-bordered sets.
var blackBorders = map[string]string{
	"3ED": "FBB",
	"4ED": "4BB",
	"CHR": "BCHR",
}

// boxToppers are the sets whose box toppers the catalog files apart:
// Ultimate Masters' 40 are PUMA U1 to U40.
var boxToppers = map[string]struct{ set, prefix string }{
	"UMA": {"PUMA", "U"},
}

// promoWords are the promos a code names beside its set, "SNC-Promo-Promo_Pack".
var promoWords = map[string]string{
	"Promo_Pack": "Promo Pack",
	"Buy_a_Box":  "Buy a Box",
	"Prerelease": "Prerelease",
}

func setCode(s string) string {
	alias, found := setAliases[s]
	if found {
		return alias
	}
	return s
}

func finishName(f finish) string {
	switch {
	case f.Etched:
		return matcher.FinishEtched
	case f.Foil:
		return matcher.FinishFoil
	}
	return matcher.FinishNonfoil
}

func describe(f finish) string {
	if len(f.Promos) > 0 {
		return strings.Join(f.Promos, " or ")
	}
	return finishName(f)
}

// atNumber returns the printings of the card at the number, by its front
// face where the catalog files one face alone.
func atNumber(b *matcher.Backend, name, set, number string) []matcher.Card {
	cards := b.MatchWithNumber(name, set, number)
	if len(cards) == 0 {
		front, _, twoFaced := strings.Cut(name, " // ")
		if twoFaced {
			cards = b.MatchInSetNumber(front, set, number)
		}
	}
	// The store names a token "Food Token" where the catalog says "Food".
	if len(cards) == 0 {
		token, found := strings.CutSuffix(name, " Token")
		if found {
			cards = b.MatchInSetNumber(token, set, number)
		}
	}
	// A card sold under its flavor name, "Babygodzilla, Ruin Reborn", or under
	// both, "Dracula's Tomb Phyrexian Tower".
	if len(cards) == 0 {
		for _, card := range b.MatchWithNumber("", set, number) {
			if card.FlavorName == name || card.FaceFlavorName == name || card.FlavorName+" "+card.Name == name {
				cards = append(cards, card)
			}
		}
	}
	return cards
}

// inFinish keeps the printings sold in the finish.
func inFinish(cards []matcher.Card, f finish) []matcher.Card {
	var kept []matcher.Card
	for _, card := range cards {
		if !card.HasFinish(finishName(f)) {
			continue
		}
		if len(f.Promos) > 0 && !slices.ContainsFunc(f.Promos, card.HasPromoType) {
			continue
		}
		kept = append(kept, card)
	}
	return kept
}

// inLanguage keeps the printings in the language, taking the copy minted
// beside an English printing ("422jpn") for a Japanese one.
func inLanguage(b *matcher.Backend, cards []matcher.Card, language string) []matcher.Card {
	var kept []matcher.Card
	for _, card := range cards {
		if card.Language == language {
			kept = append(kept, card)
			continue
		}
		if language == "Japanese" {
			kept = append(kept, b.MatchWithNumber(card.Name, card.SetCode, card.Number+"jpn")...)
		}
	}
	return kept
}

// promoCard reads a store promo, "Promo-Judge-1-001", whose number is the
// store's own: the card is matched by name among the promos its code names,
// or its title's group where the code does not open with "Promo".
func promoCard(t title, c code, language string, f finish) *matcher.InputCard {
	source := c.Qualifier
	if c.Set != "Promo" {
		source = strings.TrimPrefix(t.Group, "Promo-")
	}
	var words []string
	for part := range strings.SplitSeq(source, "-") {
		// A series counter, "Judge-1"; a year, "SDCC-2013", is kept.
		if len(part) < 4 && strings.IndexFunc(part, func(r rune) bool { return !unicode.IsDigit(r) }) < 0 {
			continue
		}
		// The rarity and colour after the promo's name, "FIN-RU".
		if len(words) > 0 && reRarityColour.MatchString(part) {
			continue
		}
		words = append(words, strings.ReplaceAll(part, "_", " "))
	}
	return &matcher.InputCard{
		Name:          t.Name,
		Variation:     strings.Join(words, " "),
		Foil:          f.Foil,
		Language:      language,
		PromoWildcard: true,
	}
}

var errNotACard = errors.New("not a card")

// steelTokens names a boxed set of stainless steel tokens, which is no card.
const steelTokens = "ステンレストークン"

// printing is a product's title and code read together: the store and the
// buylist name their products the same way, and both read them here.
type printing struct {
	title  title
	code   code
	finish finish
}

// readPrinting reads a product's title and code, "(ECL-MW)Ajani, Outland
// Chaperone/…" and "ECL-MW-0004-EN-NM-normal". A token or sticker is not
// priced, nor anything whose title or code does not read as a card's.
func readPrinting(name, sku string) (printing, error) {
	t, ok := parseTitle(name)
	if !ok {
		return printing{}, fmt.Errorf("%w: %q", errNotACard, name)
	}
	c, ok := parseCode(sku)
	if !ok {
		return printing{}, fmt.Errorf("%w: %q", errNotACard, sku)
	}
	if c.token() || strings.Contains(name, steelTokens) {
		return printing{}, matcher.ErrUnsupported
	}
	f, found := readFinish(c.Finish)
	if !found {
		return printing{}, fmt.Errorf("unknown finish %q for %s", c.Finish, name)
	}
	return printing{title: t, code: c, finish: t.apply(f)}, nil
}

// promo reports whether the printing is a store promo, named by its code.
func (p printing) promo() bool {
	return p.title.Set == "Promo" || p.code.Set == "Promo"
}

// recoded are the codes whose number, and sometimes set, is not the catalog's,
// by codeKey. One applies only where the card is there.
var recoded = map[string]struct{ set, number string }{
	// Chronicles' Urza lands are numbered in the order of the arts the titles
	// name: clawed sphere, mouth, pulley, tower; bug, columns, rock in pot,
	// sphere; forest, mountains, plains, shore.
	"CHR-CL-114": {"CHR", "114b"},
	"CHR-CL-115": {"CHR", "114a"},
	"CHR-CL-116": {"CHR", "114c"},
	"CHR-CL-117": {"CHR", "114d"},
	"CHR-CL-118": {"CHR", "115c"},
	"CHR-CL-119": {"CHR", "115b"},
	"CHR-CL-120": {"CHR", "115a"},
	"CHR-CL-121": {"CHR", "115d"},
	"CHR-CL-122": {"CHR", "116a"},
	"CHR-CL-123": {"CHR", "116c"},
	"CHR-CL-124": {"CHR", "116b"},
	"CHR-CL-125": {"CHR", "116d"},

	// The Ice Age art, then the Beta one, both filed under 2001.
	"Promo-ArenaLand-2001-5": {"PAL01", "1"},
	"Promo-ArenaLand-2002-5": {"PAL01", "11"},

	"PFIN-RU-0001-1": {"RFIN", "J1"},
	"PFIN-RU-0001-2": {"RFIN", "J2"},
	"PFIN-RU-0001-3": {"RFIN", "J2"},

	"02265-2-Promo-Judge-1-0170": {"P23", "6"},
	"02266-2-Promo-Judge-1-0171": {"P23", "7"},
	"02267-2-Promo-Judge-1-0172": {"P23", "8"},
	"02268-2-Promo-Judge-1-0173": {"P23", "9"},
	"02269-2-Promo-Judge-1-0174": {"P23", "10"},
	"Promo-Judge-P23-001":        {"P23", "6"},
	"Promo-Judge-P23-002":        {"P23", "7"},
	"Promo-Judge-P23-003":        {"P23", "8"},
	"Promo-Judge-P23-004":        {"P23", "9"},
	"Promo-Judge-P23-005":        {"P23", "10"},

	"PLIST-CA-0278": {"PLST", "5DN-165"},
	"PLIST-CL-403":  {"PLST", "JMP-50"},
	"PLIST-CR-323":  {"PLST", "DDG-70"},
	"PLIST-CU-0044": {"PLST", "LRW-51"},
	"PLIST-CU-0065": {"PLST", "VIS-37"},
	"PLIST-MU-416":  {"PLST", "KHM-305"},
	"PLIST-MW-412":  {"PLST", "E01-21"},
	"PLIST-RB-0848": {"PLST", "NPH-73"},
	"PLIST-RB-0851": {"PLST", "MH2-402"},
	"PLIST-RB-594":  {"PLST", "DDD-48"},
	"PLIST-RL-0291": {"PLST", "TSP-275"},
	"PLIST-RR-0860": {"PLST", "EXO-93"},
	"PLIST-RR-684":  {"PLST", "CHK-175"},
	"PLIST-RU-0052": {"PLST", "LRW-56"},
	"PLIST-UA-0255": {"PLST", "C15-254"},
	"PLIST-UA-0270": {"PLST", "CMD-260"},
	"PLIST-UB-316":  {"PLST", "M21-298"},
	"PLIST-UG-0166": {"PLST", "5DN-86"},
	"PLIST-UG-702":  {"PLST", "C20-189"},
	"PLIST-UL-575":  {"PLST", "C14-303"},
	"PLIST-UM-437":  {"PLST", "INV-233"},
	"PLIST-UR-479":  {"PLST", "DD2-56"},
	"PLIST-UR-614":  {"PLST", "CMR-209"},
	"PLIST-UU-0075": {"PLST", "C19-92"},
	"PLIST-UU-589":  {"PLST", "CMR-60"},
	"PLST-RU-1030":  {"PLST", "ZEN-61"},

	"AFR-promo-003":          {"PLG21", "J3"},
	"BRC-MM-039":             {"BRC", "48"},
	"CN2-MM-075-foil":        {"CN2", "222"},
	"DMU-promo-history-004":  {"P30H", "4"},
	"DMU-promo-history-009":  {"P30H", "4"},
	"DMU-promo-history-014":  {"P30H", "4★"},
	"DMU-promo-history-015":  {"P30H", "5★"},
	"HML-CR-065a":            {"HML", "66a"},
	"HML-CR-066a":            {"HML", "67a"},
	"HML-CR-065b":            {"HML", "66b"},
	"HML-CR-066b":            {"HML", "67b"},
	"IKO-alternate-MM-304":   {"IKO", "306"},
	"IKO-alternate-MM-306":   {"IKO", "308"},
	"LTR-RG-402":             {"PLTR", "402s"},
	"LTR-RG-402b":            {"LTR", "402"},
	"PL26-RG-0001":           {"PF26", "2"},
	"Promo-30th-RW-0001":     {"P30T", "1"},
	"Promo-30th-RR-0002":     {"P30T", "2"},
	"Promo-Buy_a_Box-046":    {"PLG20", "2"},
	"Promo-GP-1-015":         {"PF19", "1"},
	"Promo-HHO-RU-007n":      {"HHO", "7†"},
	"Promo-HHO-RA-013n":      {"HHO", "13†"},
	"Promo-MPS-032":          {"PMPS07", "2"},
	"Promo-PLG22-RA-001":     {"PLG22", "1"},
	"Promo-PMDA-0001":        {"PMDA", "1"},
	"Promo-PORI-RR-157":      {"PORI", "157"},
	"Promo-PW24-0012":        {"PW24", "12"},
	"Promo-Prerelease-1-047": {"PAVR", "32★"},
	"Promo-Prerelease-1-087": {"PSHM", "222★"},
	"Promo-Prerelease-1-089": {"PMOR", "60★"},
	"SLD-RA-057":             {"SLD", "56"},
	"SLD-RA-1010":            {"SLD", "1011"},
	"SLU-RL-SQ4":             {"SLU", "504"},
	"THB-alternate-RW-295":   {"THB", "298"},
	"TRK-playpromo-RR-0005":  {"PF26", "18"},
	"promo_pack--0142":       {"PRNA", "245p"},
	"Promo-aniki-002":        {"PMEI", "2019-4"},

	// The Japanese WPN promo, and the Nationals code the buylist copied to it.
	"Promo-TheEternalWanderer-0001": {"PW26", "4"},
	"Promo-Nationals-2018-1":        {"PW26", "4"},

	"LTC-ML-748":   {"LTR", "748"},
	"RVR-MU-0312z": {"RVR", "313z"},
	"RVR-RG-0333z": {"RVR", "344z"},
	"RVR-RG-0349z": {"RVR", "350z"},
}

func codeKey(c code) string {
	return c.Set + "-" + c.Qualifier + "-" + c.Number
}

// renamed are the codes the store titles with another card's name, by codeKey.
var renamed = map[string]string{
	"SLD-RR-1615": "Goblin Chieftain",
}

// card finds the card a printing stands for in the language: a store promo by
// name among its kind unless its code names a set and number, anything else
// by set and number.
func (p printing) card(b *matcher.Backend, language string) (*matcher.InputCard, error) {
	p.title.Name = cmp.Or(renamed[codeKey(p.code)], p.title.Name)
	fix, found := recoded[codeKey(p.code)+"-"+p.code.Finish]
	if !found {
		fix, found = recoded[codeKey(p.code)]
	}
	if found && len(atNumber(b, p.title.Name, fix.set, fix.number)) > 0 {
		t, c := p.title, p.code
		t.Set, c.Set, c.Number = fix.set, fix.set, fix.number
		return resolve(b, t, c, language, p.finish)
	}
	if p.promo() {
		t, c, found := promoSet(b, p.title, p.code, language, p.finish)
		if !found {
			return promoCard(p.title, p.code, language, p.finish), nil
		}
		return resolve(b, t, c, language, p.finish)
	}
	return resolve(b, p.title, p.code, language, p.finish)
}

// promoSet reads a promo code that names a catalog set and its number,
// "promo-SLP-0020", as that set's printing where the card is at the number.
// Where the number is the store's own, "Promo-PF25-0001", the card's one
// printing in the set is taken, among those with the finish's promo type.
func promoSet(b *matcher.Backend, t title, c code, language string, f finish) (title, code, bool) {
	set, rest, _ := strings.Cut(c.Qualifier, "-")
	set = setCode(set)
	named := namedPromoSet(b, t, c)
	if named != "" {
		set = named
	}
	_, err := b.GetSet(set)
	if err != nil {
		return t, c, false
	}
	if len(atNumber(b, t.Name, set, strings.TrimLeft(c.Number, "0"))) == 0 {
		cards := inPromo(b.MatchInSet(strings.TrimSuffix(t.Name, " Token"), set), f)
		if named != "" {
			cards = inLanguage(b, cards, language)
		}
		// The APAC and Euro lands come in three series of five, numbered in
		// another order in each.
		if set == "PALP" || set == "PELP" {
			cards = slices.DeleteFunc(cards, func(card matcher.Card) bool { return landSeries(card.Number) != landSeries(c.Number) })
		}
		if len(cards) != 1 {
			return t, c, false
		}
		c.Number = cards[0].Number
	}
	t.Set, c.Qualifier = set, rest
	return t, c, true
}

// rewardSets are the Player Rewards years whose codes are not the catalog's.
var rewardSets = map[string]string{"P01": "MPR", "P02": "PR2", "PRW": "P04"}

// namedPromoSet answers the set of a promo whose code or title names it in
// words: a Judge or FNM card by its year, a Player Rewards token by its code,
// War of the Spark's Japanese prerelease planeswalkers by their art. It is ""
// for any other.
func namedPromoSet(b *matcher.Backend, t title, c code) string {
	var sets []string
	kind, _, _ := strings.Cut(c.Qualifier, "-")
	switch {
	case t.Group == "Promo-PLAYER_REWARDS":
		return rewardSets[kind]
	case c.Qualifier == "Prerelease-WAR" && c.Variant == "alternate_art":
		return "PWAR"
	case t.Year != "" && t.Group == "Promo-Judge":
		sets = []string{"G" + t.Year[2:], "J" + t.Year[2:]}
	case t.Year != "" && t.Group == "Promo-FNM":
		sets = []string{"F" + t.Year[2:]}
	}
	for _, set := range sets {
		if len(b.MatchInSet(t.Name, set)) > 0 {
			return set
		}
	}
	return ""
}

// landSeries answers which series of five an APAC or Euro land's number is in.
func landSeries(number string) int {
	n, _ := strconv.Atoi(number)
	return (n - 1) / 5
}

// inPromo keeps the printings carrying one of the finish's promo types, all
// of them where it names none.
func inPromo(cards []matcher.Card, f finish) []matcher.Card {
	if len(f.Promos) == 0 {
		return cards
	}
	return slices.DeleteFunc(slices.Clone(cards), func(card matcher.Card) bool {
		return !slices.ContainsFunc(f.Promos, card.HasPromoType)
	})
}

// buylistCard reads a buylist product's title and its variant's code into the
// card it buys, in the language the code names. Where the store lists no foil
// beside it, a nonfoil SKU of a foil-only printing is the foil.
func buylistCard(b *matcher.Backend, name, sku string, foilListed bool) (*matcher.InputCard, error) {
	p, err := readPrinting(name, sku)
	if err != nil {
		return nil, err
	}
	language, found := codeLanguages[p.code.Language]
	if !found {
		return nil, matcher.ErrUnsupported
	}
	p.finish.Offer = true
	p.finish.FoilOnly = !foilListed && !p.title.nonFoil()
	return p.card(b, cmp.Or(p.title.language(), language))
}

// row is a store row's label split into its parts: "English NM",
// "English NM (2021)", "プロモパック版(Japanese) NM".
type row struct {
	Printing, Language, Grade, Note string
}

var reRow = regexp.MustCompile(`^(?:(プロモパック版|プレリリース版)\(([A-Za-z ]+)\)|([A-Za-z][A-Za-z ]*?)) (MT|NM|EX|VG|PR)(?: \((.+)\))?$`)

func parseRow(label string) (row, bool) {
	m := reRow.FindStringSubmatch(label)
	if m == nil {
		return row{}, false
	}
	return row{Printing: m[1], Language: cmp.Or(m[2], m[3]), Grade: m[4], Note: m[5]}, true
}

// sameNotes name how a copy came to the store, which is still the one
// printing: a Kaladesh Invention's gloss, a booster's origin.
var sameNotes = []string{"", "Partially Matte", "Fully Foiled", "通常パック産", "2019"}

// storeCard reads one row of a store listing into the card it sells, in the
// language the row names. A row may name a promo-pack or prerelease printing
// of the listed card, or the 2021 reprint of a Mystery Booster playtest card.
func storeCard(b *matcher.Backend, l storeListing, label string) (*matcher.InputCard, error) {
	p, err := readPrinting(l.Title, l.Code)
	if err != nil {
		return nil, err
	}
	r, ok := parseRow(label)
	if !ok {
		return nil, fmt.Errorf("%w: %q", errNotACard, label)
	}
	language, found := rowLanguages[r.Language]
	if !found {
		return nil, fmt.Errorf("unknown language %q for %s", r.Language, l.Title)
	}

	t, f := p.title, p.finish
	// A store row of a foil-only printing is the foil, unless the title says it
	// is not; a promo's own finish is refused, but for one whose printing is
	// known by its code.
	_, known := recoded[codeKey(p.code)]
	if (!p.promo() || known) && !t.nonFoil() {
		p.finish.FoilOnly = true
	}
	switch {
	case r.Printing != "":
		variation := "Prerelease"
		if r.Printing == "プロモパック版" {
			variation = "Promo Pack"
		}
		return &matcher.InputCard{Name: t.Name, Edition: setCode(t.Set), Variation: variation, Foil: f.Foil, Language: language}, nil
	case r.Note == "2021":
		return &matcher.InputCard{Name: t.Name, Edition: "CMB2", Foil: f.Foil, Language: language}, nil
	case !slices.Contains(sameNotes, r.Note):
		return nil, fmt.Errorf("unknown note %q for %s", r.Note, l.Title)
	}
	return p.card(b, language)
}
