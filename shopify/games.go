package shopify

import (
	"cmp"
	"errors"
	"fmt"
	"html"
	"iter"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/mtgban/go-mtgban/matcher"
)

// gameNumbers find a collector number in a title or a SKU, for the games
// whose numbers are recognizable anywhere.
var gameNumbers = map[matcher.Game]*regexp.Regexp{
	matcher.GameOnePiece:      regexp.MustCompile(`\b(?:(?:OP|ST|EB|PRB)\d\d|P)-\d{3}`),
	matcher.GameGundam:        regexp.MustCompile(`\b(?:(?:GD|ST|EB)\d\d|T|R|EXB|EXR|EXBP|EXRP|RP)-\d{3}`),
	matcher.GameYuGiOh:        regexp.MustCompile(`\b[A-Z0-9]{2,5}-(?:25-)?(?:[A-Z]{0,4}\d{1,4}|ENTKN)`),
	matcher.GameFleshAndBlood: regexp.MustCompile(`\b[A-Z0-9]{2,3}\d{3}`),
}

var (
	// "85/204", "SV087/SV122", "305*/298" and "T5", alone or with the set's
	// code ahead, "UNL-059A"
	setNumberRE = regexp.MustCompile(`^(?:[A-Z]{3}-)?([A-Z]{0,4}\d+[A-Za-z]?\*?)(?:/{1,2}[A-Z]{0,4}\d+)?$`)

	// "(Full Art)" and "[Fabled]"
	anyGroupRE = regexp.MustCompile(`\(([^()]*)\)|\[([^\[\]]*)\]`)

	// The rarities Total Cards words on every card, which tell printings
	// apart in Yu-Gi-Oh! alone
	plainRarityRE = regexp.MustCompile(`^(?:Common|Uncommon|Rare|Super Rare|Ultra Rare|Secret Rare|Legendary|Epic|Majestic|Fabled|Token|Leader|Promo|Normal)(?: - |$)`)

	// Gundam's parallels are a rarity of their own, "LR+"
	plusRarities = strings.NewReplacer("Legendary Rare", "LR", "Legend Rare", "LR", "Uncommon", "U", "Common", "C", "Rare", "R", " +", "+")

	// What comes in a pack and is no card
	insertRE = regexp.MustCompile(`^(?:DON!!|Puzzle Card|Rules Card|Transcript|.*(?:Lore Card|Case File Card))`)

	// "Basic Fighting Energy 006"
	energyRE = regexp.MustCompile(`^(.* Energy) (\d{3})$`)

	foreignRE = regexp.MustCompile(`\b(?:Japanese|Korean|Chinese|German|French|Italian|Spanish|Portuguese|JP)\b`)
)

// finishWords are the finishes the shops name, longest first, and what
// TCGplayer calls them. A bare foil is any the card is sold in.
var finishWords = []struct{ said, finish string }{
	{"1st Edition Rainbow Foil", "1st Edition Rainbow Foil"},
	{"1st Edition Cold Foil", "1st Edition Cold Foil"},
	{"1st Edition Holofoil", "1st Edition Holofoil"},
	{"1st Edition Normal", "1st Edition Normal"},
	{"Unlimited Edition Rainbow Foil", "Unlimited Edition Rainbow Foil"},
	{"Unlimited Edition Normal", "Unlimited Edition Normal"},
	{"Unlimited Rainbow Foil", "Unlimited Edition Rainbow Foil"},
	{"Unlimited Holofoil", "Unlimited Holofoil"},
	{"Unlimited Normal", "Unlimited Edition Normal"},
	{"Reverse Holofoil", "Reverse Holofoil"},
	{"Reverse Holo", "Reverse Holofoil"},
	{"Rainbow Foil", "Rainbow Foil"},
	{"Cold Foil", "Cold Foil"},
	{"First Edition", "1st Edition"},
	{"1st Edition", "1st Edition"},
	{"Unlimited", "Unlimited"},
	{"Limited", "Limited"},
	{"Non-Foil", "Normal"},
	{"Holofoil", "Holofoil"},
	{"Normal", "Normal"},
	{"Foil", "Foil"},
}

// cutFinish takes the finish a wording closes with off it.
func cutFinish(s string) (string, string) {
	for _, word := range finishWords {
		rest, found := strings.CutSuffix(s, word.said)
		if found && (rest == "" || strings.HasSuffix(rest, " ")) {
			return strings.TrimSuffix(strings.TrimSpace(rest), " -"), word.finish
		}
	}
	return s, ""
}

// gameNumber is the number a wording states, "" where it is none.
func gameNumber(game matcher.Game, s string) string {
	re := gameNumbers[game]
	if re != nil {
		found := re.FindAllString(strings.ToUpper(s), -1)
		if len(found) == 0 {
			return ""
		}
		// The 25th anniversary's "MRD-25-EN127" is MRD-EN127 again
		return strings.Replace(found[len(found)-1], "-25-", "-", 1)
	}
	m := setNumberRE.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return ""
	}
	if game == matcher.GamePokemon {
		// The set's size tells apart sets that share a name
		return strings.TrimSpace(strings.Replace(s, "//", "/", 1))
	}
	return m[1]
}

// readGroups sorts the brackets of a title into its number, its edition and
// the wording left, and answers what stands ahead of them and behind.
func (l *listing) readGameGroups(game matcher.Game, title string) (string, string) {
	var words []string
	first, last := len(title), 0
	for _, at := range anyGroupRE.FindAllStringSubmatchIndex(title, -1) {
		first, last = min(first, at[0]), at[1]
		square := at[4] >= 0
		var text string
		if square {
			text = title[at[4]:at[5]]
		} else {
			text = title[at[2]:at[3]]
		}
		number := gameNumber(game, text)
		switch {
		case number != "" && (square || len(text) <= len(number)+7):
			l.number = number
		case square:
			l.edition = text
		default:
			words = append(words, text)
		}
	}
	l.groups = words
	l.variation = strings.Join(words, " ")
	return strings.TrimSpace(title[:first]), strings.TrimSpace(title[max(first, last):])
}

// readName takes the number some titles repeat off a name, "Perona -
// OP14-111" and "Misty - 102/132".
func (l *listing) readName(game matcher.Game, name string) {
	at := strings.LastIndex(name, " - ")
	if at > 0 {
		number := gameNumber(game, name[at+3:])
		if number != "" {
			l.number = cmp.Or(l.number, number)
			name = name[:at]
		}
	}
	m := energyRE.FindStringSubmatch(name)
	if m != nil && l.number == "" {
		name, l.number = m[1], m[2]
	}
	l.name = name
}

// bracketGame reads the shops whose titles are BinderPOS's: "Pearl (Alternate
// Art) [Adventure on Kami's Island]", "Dark Illusion [SDMA-EN036] Common" and
// "Runic Reaping (Red) [DYN185] (Dynasty)  Rainbow Foil".
func bracketGame(game matcher.Game, p product, v variant) (listing, bool) {
	var l listing
	name, tail := l.readGameGroups(game, p.Title)
	if name == "" || tail == p.Title {
		return l, false
	}
	l.readName(game, name)
	grade, finish := cutFinish(v.Title)
	tail, tailFinish := cutFinish(strings.TrimSpace(strings.TrimPrefix(tail, "-")))
	l.grade, l.finish = grade, cmp.Or(finish, tailFinish, "Normal")
	if finish == "" && tailFinish == "" && game == matcher.GameYuGiOh {
		l.finish = ""
	}
	number := gameNumber(game, tail)
	switch {
	case number != "":
		l.number = number
	case tail != "":
		l.variation = strings.TrimSpace(l.variation + " " + tail)
	}
	if game == matcher.GameFleshAndBlood {
		// The edition is in parentheses here, behind a pitch
		at := strings.LastIndex(p.Title, "(")
		if at > strings.Index(p.Title, "[") {
			l.edition = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(p.Title[at+1:]), ")"))
			l.edition, _, _ = strings.Cut(l.edition, ")")
			l.variation = strings.TrimSpace(strings.TrimSuffix(l.variation, l.edition))
		}
	}
	if l.number == "" || gameNumbers[game] != nil && !strings.Contains(l.number, "-") {
		sku := gameNumber(game, v.SKU)
		m := binderSKURE.FindStringSubmatch(v.SKU)
		if sku == "" && gameNumbers[game] == nil && m != nil {
			sku = gameNumber(game, m[2])
		}
		l.number = cmp.Or(sku, l.number)
	}
	l.foreign = foreignRE.MatchString(p.Title)
	return l, true
}

// ccGameSKURE opens with the set, which can hold a space or a dash, ahead of
// the name's letters.
var ccGameSKURE = regexp.MustCompile(`^cc-([a-z]+-\d+|[^-]+)-`)

// companionGame reads the shops Card Companion lists for: "Buggy (OP16-048) -
// Alternative Art".
func companionGame(game matcher.Game, p product, v variant) (listing, bool) {
	var l listing
	name, tail := l.readGameGroups(game, strings.ReplaceAll(p.Title, `\"`, `"`))
	sku := ccGameSKURE.FindStringSubmatch(v.SKU)
	values := strings.Split(v.Title, " / ")
	if name == "" || sku == nil || len(values) < 2 {
		return l, false
	}
	l.readName(game, name)
	l.setCode = strings.ToUpper(sku[1])
	tail = strings.Replace(strings.TrimPrefix(tail, "- "), "Alternative Art", "Alternate Art", 1)
	if tail != "" {
		l.variation = strings.TrimSpace(l.variation + " " + tail)
		l.groups = append(l.groups, tail)
	}
	_, l.finish = cutFinish(values[0])
	if l.finish == "" {
		// "Enchanted / Near Mint"
		l.finish = "Foil"
		l.variation = strings.TrimSpace(l.variation + " " + values[0])
	}
	l.grade = values[1]
	l.foreign = len(values) > 2 && values[2] != "English"
	return l, true
}

// codeGame reads Smoke and Mirrors: "Morgrem (SV084/SV122) (SHFSV)".
func codeGame(game matcher.Game, p product, v variant) (listing, bool) {
	open := strings.LastIndex(p.Title, " (")
	if open < 0 || !strings.HasSuffix(p.Title, ")") {
		return listing{}, false
	}
	code := strings.TrimSuffix(p.Title[open+2:], ")")
	p.Title = p.Title[:open]
	l, ok := bracketGame(game, p, v)
	l.setCode = code
	return l, ok
}

// pairGameRE is "Peter Pan - Never Land Prankster [6 - 85/204]".
var pairGameRE = regexp.MustCompile(`^(.+) \[([^\]]+?)(?: - ([^\]]+))?\]$`)

// pairGame reads Kingdom of the Titans.
func pairGame(game matcher.Game, p product, v variant) (listing, bool) {
	m := pairGameRE.FindStringSubmatch(p.Title)
	if m == nil {
		return listing{}, false
	}
	var l listing
	name, _ := l.readGameGroups(game, m[1])
	l.readName(game, name)
	l.setCode, l.edition = m[2], p.Vendor
	l.number = cmp.Or(gameNumber(game, m[3]), l.number)
	id := handleIDRE.FindStringSubmatch(p.Handle)
	if id != nil && !strings.Contains(p.Title, id[1]) {
		l.tcgID = id[1]
	}
	values := strings.Split(v.Title, " / ")
	l.grade = values[0]
	if len(values) == 3 {
		l.foreign = values[1] != "English"
		_, l.finish = cutFinish(values[2])
	}
	return l, true
}

// parenGame reads Wizard's Tower: "Yax, Concert Goer (008) - Cold Foil".
func parenGame(game matcher.Game, p product, v variant) (listing, bool) {
	var l listing
	name, tail := l.readGameGroups(game, p.Title)
	if name == "" || l.number == "" {
		return l, false
	}
	l.name = name
	_, l.edition, _ = strings.Cut(p.ProductType, " > ")
	_, finish := cutFinish(tail)
	l.finish = cmp.Or(finish, "Normal")
	_, l.grade, _ = strings.Cut(v.Title, " - ")
	return l, true
}

// dashGameNumberRE is the number Total Cards closes a title with, behind a
// dash or not, and the finish behind it.
var dashGameNumberRE = regexp.MustCompile(`^(.+?)(?: -)? (\S*\d\S*)((?:(?: -)? \([^()]*\))*)$`)

// dashGame reads Total Cards: "Lorcana - Fabled - Louie - Chill Nephew
// (Common) - 140/204". The set and the name can both hold a dash, so the
// name is only its last part here and matchGame finds the rest.
func dashGame(game matcher.Game, p product, v variant) (listing, bool) {
	var l listing
	m := dashGameNumberRE.FindStringSubmatch(strings.NewReplacer("–", "-", `\'`, "'").Replace(html.UnescapeString(p.Title)))
	if m == nil {
		return l, false
	}
	_, path, found := strings.Cut(m[1], " - ")
	at := strings.LastIndex(path, " - ")
	// A dash can stand inside the closing group, "(Secret Rare - Alternate Art)"
	open := strings.LastIndex(path, " (")
	if open > 0 && at > open {
		at = strings.LastIndex(path[:open], " - ")
	}
	if !found || at < 0 {
		return l, false
	}
	name, _ := l.readGameGroups(game, path[at+3:])
	l.name, l.edition = name, path[:at]
	parallel := game == matcher.GameGundam && strings.Contains(l.variation, "+")
	switch {
	case parallel:
		l.variation = plusRarities.Replace(l.variation)
	case game != matcher.GameYuGiOh:
		l.variation = plainRarityRE.ReplaceAllString(l.variation, "")
	}
	l.number = gameNumber(game, m[2])
	if l.number == "" && gameNumbers[game] != nil {
		// "Primal Origin - Gazer Shark - 6/99" numbers within the set
		l.number, _, _ = strings.Cut(m[2], "/")
	}
	tail := m[3]
	_, suffix, _ := strings.Cut(m[2], l.number)
	switch {
	case suffix == "-RF":
		tail = " (Rainbow Foil)"
	case suffix == "-CF":
		tail = " (Cold Foil)"
	case game == matcher.GameOnePiece && suffix == "a" && l.variation == "":
		l.variation = "Alternate Art"
	case game == matcher.GameGundam && suffix != "" && !parallel:
		return l, false
	}
	for _, group := range groupRE.FindAllStringSubmatch(tail, -1) {
		_, finish := cutFinish(group[1])
		if finish == "" {
			l.variation = strings.TrimSpace(l.variation + " " + group[1])
		}
		l.finish = cmp.Or(finish, l.finish)
	}
	for _, word := range []string{"Rainbow Foil", "Cold Foil", "Reverse Holo"} {
		if l.finish == "" && strings.Contains(l.variation, word) {
			_, l.finish = cutFinish(word)
			l.variation = strings.TrimSpace(strings.Replace(l.variation, word, "", 1))
		}
	}
	l.foreign = foreignRE.MatchString(p.Title+" "+v.Title) || strings.HasPrefix(v.SKU, "POKJPSC")
	// "First Edition / NM", "English / NM", "NM" or "First Edition"
	l.grade = "NM"
	for value := range strings.SplitSeq(v.Title, " / ") {
		_, finish := cutFinish(value)
		grade, known := cardmarketGrades[value]
		switch {
		case finish != "":
			l.finish = finish
		case known:
			l.grade = grade
		case value != "English":
			l.grade = value
		}
	}
	return l, true
}

// gameSets are the codes the shops give a set the datastore calls otherwise.
var gameSets = map[matcher.Game]map[string]string{
	matcher.GameRiftbound: {"SPF": "SFD", "OGS:PG": "OGS"},
	matcher.GameLorcana:   {"C1": "DLPC", "C2": "DLPC", "P1": "DLPC", "P2": "DLPC", "P3": "DLPC", "PD1": "DLPC"},
	matcher.GameOnePiece:  {"OP": "OP-PR", "OPRP": "OP-RP", "OP14": "OP14-EB04", "OP15": "OP15-EB04"},
	// The codes of pokemontcg.io and of the printed cards
	matcher.GamePokemon: {
		"BASE2": "JU", "BASE3": "FO", "BASE4": "BS2", "BASE5": "TR", "BASE6": "LC",
		"BASEP": "PR-1418", "GYM1": "G1", "GYM2": "G2", "NEO1": "N1", "NEO2": "N2", "NEO3": "N3",
		"NEO4": "N4", "SI1": "SI",
		"ECARD1": "EX", "ECARD2": "AQ", "ECARD3": "SK", "NP": "PR-1423",
		"EX1": "RS", "EX2": "SS", "EX3": "DR", "EX4": "MA", "EX5": "HL", "EX6": "RG",
		"EX7": "RR-1428", "EX8": "DX", "EX9": "EM", "EX10": "UF", "EX11": "DS", "EX12": "LM",
		"EX13": "HP", "EX14": "CG", "EX15": "DF", "EX16": "PK",
		"DP1": "DP", "DP2": "MT", "DP3": "SW", "DP4": "GE", "DP5": "MD", "DP6": "LA",
		"DP7": "SF", "DPP": "PR-1421", "PL1": "PL", "PL2": "RR", "PL3": "SV", "PL4": "AR",
		"HGSS1": "HS", "HGSS2": "UL", "HGSS3": "UD", "HGSS4": "TM", "HSP": "PR-1453",
		"COL1": "CL",
		"BWP":  "PR-1407", "BW1": "BLW", "BW2": "EPO", "BW3": "NVI", "BW4": "NXD", "BW5": "DEX",
		"BW6": "DRX", "BW7": "BCR", "BW8": "PLS", "BW9": "PLF", "BW10": "PLB", "BW11": "LTR",
		"BW11RC": "LTR-1465", "DV1": "DRV",
		"XYP": "PR-1451", "XY0": "KSS", "XY1": "XY", "XY2": "FLF", "XY3": "FFI", "XY4": "PHF",
		"XY5": "PRC", "XY6": "ROS", "XY7": "AOR", "XY8": "BKT", "XY9": "BKP", "XY10": "FCO",
		"XY11": "STS", "XY12": "EVO", "DC1": "DCR", "G1RC": "GEN-1729",
		"SM1": "SM01", "SM2": "SM02", "SM3": "SM03", "SM35": "SHL", "SM4": "SM04", "SM5": "SM05",
		"SM6": "SM06", "SM7": "CES", "SM75": "DRM", "SM08": "SM8", "SM09": "SM9", "SM115": "HIF",
		"SMA": "HIF-SV", "DET1": "DEP",
		"SWSHP": "SWSD", "SWSH35": "CPA", "SWSH45": "SHF", "SWSH45SV": "SHFSV",
		"SWSH12PT5": "CRZ", "SWSH12PT5GG": "CRZ-GG", "CEL25": "CEL", "CEL25C": "CCC",
		"CHP": "CPA", "CLB": "CEL",
		"SWSH1": "SSH", "SWSH2": "RCL", "SWSH3": "DAA", "SWSH4": "VIV", "SWSH5": "BST-2765",
		"SWSH6": "CRE", "SWSH7": "EVS", "SWSH8": "FST", "SWSH9": "BRS",
		"SWSH01": "SSH", "SWSH02": "RCL", "SWSH03": "DAA", "SWSH04": "VIV", "SWSH05": "BST-2765",
		"SWSH06": "CRE", "SWSH07": "EVS", "SWSH08": "FST", "SWSH09": "BRS", "SWSH10": "ASR",
		"SWSH11": "LOR", "SWSH12": "SIT",
		"SWSH9TG": "BRS-TG", "SWSH10TG": "ASR-TG", "SWSH11TG": "LOR-TG", "SWSH12TG": "SIT-TG",
		"SWSH09TG": "BRS-TG",
		// The datastore gives this code to EX Battle Stadium
		"BST": "BST-2765",
		"SV1": "SVI", "SV2": "PAL", "SV3": "OBF", "SV3PT5": "MEW", "SV4": "PAR", "SV4PT5": "PAF",
		"SV5": "TEF", "SV6": "TWM", "SV6PT5": "SFA", "SV7": "SCR", "SV8": "SSP", "SV8PT5": "PRE",
		"SV9": "JTG", "SV10": "DRI", "ZSV10PT5": "BLK", "RSV10PT5": "WHT",
		"ME01": "MEG", "ME02": "PFL", "ME03": "POR", "ME04": "CRI", "ME05": "PBL", "ME06": "DLR",
		"ME07": "FLO", "MEGP": "MEP", "MEG2PF": "PFL", "MEPO": "POR", "MECR": "CRI",
		"MEPB": "PBL", "MEDR": "DLR", "MEGAH": "ASC", "ME30C": "30C", "ME30CC": "30C-24837",
		"TCGC": "CL-23323", "MCP": "MCAP", "LCC": "PR-1539", "PPS": "G22880", "AAP": "PR-1938",
		"DE": "PR-1840", "BE": "BLE", "TK5": "BLW-1538", "BA20": "BTA", "TOT24": "TTBB24",
		"MCD11": "M11", "MCD12": "M12", "MCD14": "M14", "MCD15": "M15", "MCD16": "M16",
		"MCD17": "M17", "MCD18": "M18", "MCD19": "M19", "MCD21": "M21", "MCD22": "M22",
		"MCD23": "M23", "MCD24": "M24",
	},
}

// gameEditions are the names they give one.
var gameEditions = map[matcher.Game]map[string]string{
	matcher.GameOnePiece: {"Premium Booster": "PRB01", "Premium Booster 02": "PRB02"},
	matcher.GamePokemon:  {"Theme Deck Exclusive": "PR-1840"},
}

// matchGame finds the printing of a listing of any game but Magic. The
// game's own matcher does the finding; the title only has to be spelled in
// the ways it can be read, and the answer checked against it.
func matchGame(b *matcher.Backend, l listing) (string, error) {
	if l.tcgID != "" {
		co, err := b.GetUUID(b.ConvertID(matcher.IDSpaceTCGplayer, l.tcgID))
		if err == nil && namesCard(l, co) && (l.number == "" || sameGameNumber(co.Number, l.number)) {
			return inGameFinish(b, co, l)
		}
	}
	if insertRE.MatchString(l.name) {
		return "", matcher.ErrUnsupported
	}
	if l.number == "" {
		return "", fmt.Errorf("no number in the title of %q", l.name)
	}
	set := gameSet(b, l)
	var failed error
	for _, try := range nameTries(b.Game, l, set != nil) {
		co, err := matchName(b, try, set)
		if err == nil {
			return inGameFinish(b, co, try)
		}
		if isAliasing(err) {
			return "", err
		}
		failed = cmp.Or(failed, err)
	}
	return "", failed
}

// matchName finds the printing of a listing under one spelling of its name.
func matchName(b *matcher.Backend, l listing, set *matcher.Set) (*matcher.CardObject, error) {
	in := matcher.InputCard{
		Name:      l.name,
		Edition:   l.edition,
		Variation: strings.TrimSpace(l.number + " " + l.variation),
		Foil:      l.finish != "" && matcher.IsFoilFinish(matcher.FinishSlug(l.finish)),
	}
	if set == nil && l.edition != "" {
		set = closestSet(maps.Values(b.Sets), l)
	}
	if set != nil {
		in.Edition = set.Name
	}
	if l.finish != "Foil" {
		in.Finish = l.finish
	}
	again := in
	co, err := answer(b, &in, l, set)
	if err != nil && set != nil && b.Game == matcher.GamePokemon {
		// The set can be named for a gallery the datastore files apart
		again.Edition = ""
		apart, apartErr := answer(b, &again, l, nil)
		if apartErr == nil {
			return apart, nil
		}
	}
	return co, err
}

// answer is what the matcher finds, where it is what the listing says.
func answer(b *matcher.Backend, in *matcher.InputCard, l listing, set *matcher.Set) (*matcher.CardObject, error) {
	cardID, err := b.Match(in)
	var alias *matcher.AliasingError
	if errors.As(err, &alias) {
		co := settle(b, l, set, alias.Probe())
		if co != nil {
			return co, nil
		}
	}
	if err != nil {
		return nil, err
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		return nil, err
	}
	if !agrees(b, l, set, co) {
		return nil, fmt.Errorf("%w: %q %s %q on %s", errElsewhere, cmp.Or(l.setCode, l.edition), l.number, l.variation, co)
	}
	return co, nil
}

// settle is the one printing agreeing with a listing of those the matcher
// could not tell apart, of the set closest to its edition where several do,
// and nil where that leaves more than one.
func settle(b *matcher.Backend, l listing, set *matcher.Set, cardIDs []string) *matcher.CardObject {
	var held []*matcher.CardObject
	for _, cardID := range cardIDs {
		co, err := b.GetUUID(cardID)
		if err == nil && agrees(b, l, set, co) {
			held = append(held, co)
		}
	}
	sets := map[string]*matcher.Set{}
	for _, co := range held {
		sets[co.SetCode] = b.Sets[co.SetCode]
	}
	closest := closestSet(maps.Values(sets), l)
	if closest != nil {
		held = slices.DeleteFunc(held, func(co *matcher.CardObject) bool { return co.SetCode != closest.Code })
	}
	if len(held) == 0 || slices.ContainsFunc(held, func(co *matcher.CardObject) bool {
		return matcher.PrintingKey(co.Card) != matcher.PrintingKey(held[0].Card)
	}) {
		return nil
	}
	return held[0]
}

// agrees reports whether a printing is what a listing says of its number,
// set, rarity and stamp.
func agrees(b *matcher.Backend, l listing, set *matcher.Set, co *matcher.CardObject) bool {
	if !sameGameNumber(co.Number, l.number) || co.Language != "" && co.Language != "English" ||
		!strings.Contains(matcher.Normalize(co.Name), matcher.Normalize(l.nameGroup)) ||
		!rarityAgrees(b, l, co) || !reprintAgrees(b, l, co) ||
		// The marvels and the backs of tokens are in the name here
		b.Game == matcher.GameFleshAndBlood && !matcher.Equals(co.Name, l.name) {
		return false
	}
	if b.Game == matcher.GamePokemon {
		// The datastore holds some sets twice, "McDonald's Promos 2017" and
		// "McDonald's Collection 2017", and TCGplayer sells one of them
		if co.Identifiers["tcgplayerProductId"] == "" {
			return false
		}
		stamp, agreed := stampAgrees(b, l, co)
		if stamp || !agreed {
			// The matcher finds a stamped copy where the datastore files it
			return agreed
		}
	}
	switch {
	case set != nil:
		return co.SetCode == set.Code || strings.HasPrefix(co.SetCode, set.Code+"-") && set.Code != "PR"
	case l.setCode != "":
		// Sets can share a code, as "PR" and "PR-1451" do. No other set's
		// card will do for a code nobody knows.
		return strings.HasPrefix(co.SetCode, strings.ToUpper(l.setCode)+"-") ||
			gameSet(b, l) != nil && editionAgrees(b, l, co)
	}
	return editionAgrees(b, l, co)
}

// stampRE finds the brackets that make a Pokemon card a printing of its own,
// sold under the number of the set's card.
var stampRE = regexp.MustCompile(`(?i)\b(?:League|Cosmos?|Exclusives?|Stamp(?:ed)?|Staff|Pre-?release|Promo|GameStop|EB Games|Cracked Ice|Water Web|Sparkle Holo|Line Holo|Championships?|Holiday Calendar|Play!? Pokemon|Non-Holo|Metal Card|Jumbo|Place|Contest|Prize Pack)\b`)

// stampFillers are the words a stamp is spelled with or without.
var stampFillers = []string{"promo", "pokemon", "exclusive", "holo", "holofoil", "foil", "card", "theme", "serie", "game", "edition"}

// stampWords are the words that tell a stamp.
func stampWords(s string) []string {
	// The set a card is stamped for is not among its labels
	if strings.HasSuffix(s, " Stamped") && !strings.HasPrefix(s, "Pok") {
		return []string{"stamp"}
	}
	s = strings.NewReplacer("Cosmo ", "Cosmos ", "Stamped", "Stamp", "Pre-release", "Prerelease", "'", "", "é", "e").Replace(s)
	return slices.DeleteFunc(editionWords(s), func(word string) bool {
		return slices.Contains(stampFillers, word)
	})
}

// printedStamp is what the datastore says of a printing beside its name: a
// Pokemon card's promo types, spelled back out.
func printedStamp(b *matcher.Backend, co *matcher.CardObject) string {
	labels := make([]string, 0, len(co.PromoTypes))
	for _, promoType := range co.PromoTypes {
		// A family the datastore files stamps under, printed on none
		if promoType == "organizedplay" {
			continue
		}
		labels = append(labels, b.PromoTypeLabel(promoType))
	}
	return strings.Join(labels, " ")
}

// stampAgrees reports whether a listing words a stamp, and whether a
// printing carries all it words.
func stampAgrees(b *matcher.Backend, l listing, co *matcher.CardObject) (stamp, agreed bool) {
	var said []string
	for _, group := range l.groups {
		if stampRE.MatchString(group) {
			said = append(said, stampWords(group)...)
		}
	}
	if len(said) == 0 {
		return false, true
	}
	set, err := b.GetSet(co.SetCode)
	if err != nil {
		return true, false
	}
	has := append(stampWords(printedStamp(b, co)), stampWords(set.Name)...)
	if strings.Contains(set.Name, "Promo") {
		// Staff copies are told apart from the players', which are not
		has = append(has, "prerelease")
	}
	return true, !slices.ContainsFunc(said, func(word string) bool { return !slices.Contains(has, word) })
}

// reprintAgrees reports whether a printing is of the reprint a Yu-Gi-Oh!
// title words, which has the first print's numbers in a set of its own.
func reprintAgrees(b *matcher.Backend, l listing, co *matcher.CardObject) bool {
	set, err := b.GetSet(co.SetCode)
	if err != nil || b.Game != matcher.GameYuGiOh {
		return err == nil
	}
	for _, word := range []string{"25th Anniversary", "Reprint"} {
		if strings.Contains(l.name+l.variation+l.edition, word) {
			return strings.Contains(set.Name, word)
		}
	}
	return true
}

// gameSet is the set a listing's edition or code names, nil where the
// datastore knows neither.
func gameSet(b *matcher.Backend, l listing) *matcher.Set {
	named := gameEditions[b.Game][l.edition]
	if named != "" {
		l.setCode, l.edition = named, ""
	}
	if l.edition != "" {
		set, err := b.GetSetByName(l.edition)
		if err == nil {
			return set
		}
	}
	// "OP04 PRE", "SWSH11: TG", "GD01_b" and "EB-01"
	code := strings.ToUpper(l.setCode)
	dashed := strings.NewReplacer(": ", "-", ":", "-", " ", "-", "_", "-").Replace(code)
	for _, try := range []string{code, dashed, strings.ReplaceAll(dashed, "-", "")} {
		set, err := b.GetSet(cmp.Or(gameSets[b.Game][try], try))
		if try != "" && err == nil {
			return set
		}
	}
	return nil
}

// editionWords are the words of an edition or a set's name, but the plain
// ones.
func editionWords(name string) []string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i, word := range words {
		words[i] = strings.TrimSuffix(word, "s")
	}
	return slices.DeleteFunc(words, func(word string) bool {
		return slices.Contains([]string{"the", "of", "and", "set", "card", ""}, word)
	})
}

// closestSet is the one set holding the number of a listing that shares the
// most words with its edition, two at the least, and nil where two sets tie.
func closestSet(sets iter.Seq[*matcher.Set], l listing) *matcher.Set {
	said := editionWords(l.edition)
	var best *matcher.Set
	most := 1
	for set := range sets {
		shared := 0
		for _, word := range editionWords(set.Name) {
			if slices.Contains(said, word) {
				shared++
			}
		}
		if shared < most || shared == most && best == nil {
			continue
		}
		if !slices.ContainsFunc(set.Cards, func(card matcher.Card) bool { return sameGameNumber(card.Number, l.number) }) {
			continue
		}
		switch {
		case shared > most:
			best, most = set, shared
		case shared == most:
			best = nil
		}
	}
	return best
}

// nameTries are the ways a listing can spell a name, the most telling first:
// with a bracket that is a part of it, "Geara Zulu (Guards Type)", with
// another mark between its halves, and behind words the set's took, "Fabled -
// Louie" and "Chill Nephew". Where the set is known a half alone does, for
// Riftbound files a champion under either: "Bashful Bloom", "Blitzcrank".
func nameTries(game matcher.Game, l listing, inSet bool) []listing {
	var tries []listing
	add := func(name string, l listing) {
		if name != "" {
			l.name = name
			tries = append(tries, l)
		}
	}
	for {
		whole := l.name
		head, tail, dashed := strings.Cut(l.name, " - ")
		if game == matcher.GamePokemon && dashed {
			// "Metal Energy - Secret": no Pokemon has a dash like it
			l.name = head
			l.variation = strings.TrimSpace(l.variation + " " + tail)
			l.groups = append(slices.Clone(l.groups), tail)
		}
		for _, group := range l.groups {
			worded := l
			worded.variation = strings.TrimSpace(strings.Replace(l.variation, group, "", 1))
			worded.nameGroup = group
			add(l.name+" ("+group+")", worded)
		}
		add(l.name, l)
		add(strings.Replace(l.name, ", ", " - ", 1), l)
		add(strings.Replace(l.name, " - ", ", ", 1), l)
		if game == matcher.GameFleshAndBlood {
			// The number alone tells a card's pitch where the title does not
			for _, pitch := range []string{"Red", "Yellow", "Blue"} {
				add(l.name+" ("+pitch+")", l)
			}
		}
		if game == matcher.GameRiftbound && inSet {
			words := strings.Fields(strings.NewReplacer(" - ", " ", ", ", " ").Replace(l.name))
			for i := 1; i < len(words); i++ {
				add(strings.Join(words[i:], " "), l)
				add(strings.Join(words[:i], " "), l)
			}
		}
		at := strings.LastIndex(l.edition, " - ")
		if at < 0 || l.setCode != "" {
			return tries
		}
		l.name, l.edition = l.edition[at+3:]+" - "+whole, l.edition[:at]
	}
}

// namesCard reports whether a listing can be spelling a printing's name.
func namesCard(l listing, co *matcher.CardObject) bool {
	return slices.ContainsFunc(nameTries("", l, false), func(try listing) bool {
		return matcher.Equals(try.name, co.Name)
	})
}

// rarityAgrees reports whether a printing is of the rarity a listing words,
// where the number holds several.
func rarityAgrees(b *matcher.Backend, l listing, co *matcher.CardObject) bool {
	said := ""
	for _, card := range b.MatchInSet(co.Name, co.SetCode) {
		label := b.RarityLabel(card.Rarity)
		if card.Number == co.Number && len(label) > len(said) && strings.Contains(l.variation, label) {
			said = label
		}
	}
	return said == "" || said == b.RarityLabel(co.Rarity)
}

// editionAgrees reports whether a printing's set shares a telling word with
// the edition a listing names.
func editionAgrees(b *matcher.Backend, l listing, co *matcher.CardObject) bool {
	set, err := b.GetSet(co.SetCode)
	if err != nil || l.edition == "" {
		return err == nil
	}
	said := editionWords(l.edition)
	return slices.ContainsFunc(editionWords(set.Name), func(word string) bool {
		return len(word) > 3 && slices.Contains(said, word)
	})
}

// inGameFinish is the uuid of a printing in the finish a listing names. A
// listing naming none is the plain copy, or the one finish it is sold in.
func inGameFinish(b *matcher.Backend, co *matcher.CardObject, l listing) (string, error) {
	uuids := map[string]string{co.Finish: co.UUID}
	for finish, uuid := range co.FoilUUIDs {
		uuids[finish] = uuid
	}
	slug := matcher.FinishSlug(l.finish)
	if l.finish != "" && uuids[slug] != "" {
		return uuids[slug], nil
	}
	if l.finish != "" && l.finish != "Foil" {
		cardID, err := b.MatchIDFinish(co.UUID, l.finish)
		if err != nil && b.Game == matcher.GamePokemon {
			// TCGplayer calls a first edition with no holo that alone
			cardID, err = b.MatchIDFinish(co.UUID, strings.TrimSuffix(l.finish, " Normal"))
		}
		if err == nil {
			return cardID, nil
		}
		// A Poke Ball pattern is a card of its own, a reverse holo sold as a
		// holo alone
		if strings.Contains(l.variation, "Ball") && len(uuids) == 1 {
			return co.UUID, nil
		}
		if l.finish != "Normal" && b.Game != matcher.GameLorcana {
			return "", fmt.Errorf("%w: %s in %s", err, co, l.finish)
		}
	}
	// Left are a listing naming no finish, a bare foil, and a finish the card
	// is not sold in: Lorcana's shops call one foil by the other's name, and a
	// card sold in one finish goes without saying
	var plain, foils []string
	for finish, uuid := range uuids {
		switch {
		case finish == "reverseholofoil":
		case matcher.IsFoilFinish(finish):
			foils = appendNew(foils, uuid)
		default:
			plain = appendNew(plain, uuid)
		}
	}
	fits := plain
	if l.finish != "" && matcher.IsFoilFinish(slug) ||
		len(plain) == 0 && (l.finish == "" || len(uuids) == 1) {
		fits = foils
	}
	if len(fits) > 1 && l.finish == "" {
		// A print run the shop does not name
		return "", matcher.ErrUnsupported
	}
	if len(fits) != 1 {
		return "", fmt.Errorf("%w: %s in %q", errAmbiguous, co, l.finish)
	}
	return fits[0], nil
}

// appendNew adds an uuid once: two names of a finish can lead to one.
func appendNew(uuids []string, uuid string) []string {
	if slices.Contains(uuids, uuid) {
		return uuids
	}
	return append(uuids, uuid)
}

// gameNumberRE parts a number from its set and the zeros ahead of it.
var gameNumberRE = regexp.MustCompile(`^(.*?)0*(\d+)([A-Za-z]?\*?)$`)

// sameGameNumber compares two numbers past their padding, and past the set
// where only one of them names it.
func sameGameNumber(number, listed string) bool {
	number, _, _ = strings.Cut(number, "/")
	listed, _, _ = strings.Cut(listed, "/")
	// Lorcana stars a foil with art of its own
	number = strings.TrimSuffix(number, "★")
	a, z := gameNumberRE.FindStringSubmatch(number), gameNumberRE.FindStringSubmatch(listed)
	if a == nil || z == nil {
		return strings.EqualFold(number, listed)
	}
	if !strings.EqualFold(a[2]+a[3], z[2]+z[3]) {
		return false
	}
	// Older Yu-Gi-Oh! titles leave the language out, "SOFU-053"
	have, want := strings.TrimSuffix(a[1], "EN"), strings.TrimSuffix(z[1], "EN")
	return have == "" || want == "" || strings.EqualFold(have, want)
}
