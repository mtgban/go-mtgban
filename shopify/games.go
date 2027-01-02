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
	"strconv"
	"strings"
	"unicode"

	"github.com/mtgban/go-mtgban/internal/sealedname"
	"github.com/mtgban/go-mtgban/matcher"
)

// gameNumbers find a collector number in a title or a SKU, for the games
// whose numbers are recognizable anywhere.
var gameNumbers = map[matcher.Game]*regexp.Regexp{
	matcher.GameOnePiece:      regexp.MustCompile(`\b(?:(?:OP|ST|EB|PRB)\d\d|P)-\d{3}`),
	matcher.GameGundam:        regexp.MustCompile(`\b(?:(?:GD|ST|EB)\d\d|T|R|EXB|EXR|EXBP|EXRP|RP)-\d{3}`),
	matcher.GameYuGiOh:        regexp.MustCompile(`\b[A-Z0-9]{2,5}-(?:25-)?(?:[A-Z]{0,4}\d{1,4}K?|ENTKN)`),
	matcher.GameFleshAndBlood: regexp.MustCompile(`\b[A-Z0-9]{2,3}\d{3}`),
}

var (
	// "85/204", "SV087/SV122", "305*/298" and "T5", alone or with the set's
	// code ahead, "UNL-059A"
	setNumberRE = regexp.MustCompile(`^(?:[A-Z]{3}-)?([A-Z]{0,4}\d+[A-Za-z]?\*?)(?:/{1,2}[A-Z]{0,4}\d+)?$`)

	// "SVP 208"
	promoCodeRE = regexp.MustCompile(`^(?:SVP|MEP) ?`)

	// The grade and print run closing a SKU, "DUDE-MAI-FC-EN-UL-3"
	skuTailRE = regexp.MustCompile(`^(?:UL|LI|1E|EN)-\d$`)

	// "(Full Art)" and "[Fabled]"
	anyGroupRE = regexp.MustCompile(`\(([^()]*)\)|\[([^\[\]]*)\]`)

	// The rarities Total Cards words on every card, which tell printings
	// apart in Yu-Gi-Oh! alone
	plainRarityRE = regexp.MustCompile(`^(?:Common|Uncommon|Rare|Super Rare|Ultra Rare|Secret Rare|Legendary|Epic|Majestic|Fabled|Token|Leader|Promo|P|Normal)(?: - |$)`)

	// Gundam's parallels are a rarity of their own, "LR+", and a Link Rare is
	// a parallel named ahead of its rarity, "Link Uncommon +" and "LKRare +"
	plusRarities = strings.NewReplacer("Link ", "Link Rare ", "LK", "Link Rare ", "Legendary Rare", "LR", "Legend Rare", "LR", "Uncommon", "U", "Common", "C", "Rare", "R", " +", "+")

	// What comes in a pack and is no card
	insertRE = regexp.MustCompile(`^(?:Puzzle Card|Rules Card|Transcript|.*(?:Lore Card|Case File Card))`)

	// "Basic Fighting Energy 006"
	energyRE = regexp.MustCompile(`^(.* Energy) (\d{3})$`)

	foreignRE = regexp.MustCompile(`\b(?:Japanese|Korean|Chinese|German|French|Italian|Spanish|Portuguese|Russian|Dutch|JP)\b`)

	// The Japanese and Chinese Pokemon sets Total Cards files without naming
	// a language, the promos numbered "123/M-P" and the Chinese sets headed by
	// their code, "CSV9: Stellar Crystal"
	asianSetRE = regexp.MustCompile(`Aura Seeker|Abyss Eye|Nihil Zero|Shiny Treasure ex|Super Electric Breaker|Ruler of the Black Flame|` +
		`VMAX Rising|VMAX Climax|Rebellion Crash|Silver Lance|Collection Sun|Islands Await You|Facing a New Trial|` +
		`Darkness that Consumes Light|To Have Seen the Battle Rainbow|PokéKyun Collection|Expansion Pack 20th Anniversary|` +
		`MEGA Start Deck 100|30th Celebration Premium Deck Set|Terastal Grand Gathering|Brilliant Illusions|Blade Awakened|` +
		`Collect 151|- Gem (?:Pack|\d)|- CS[MV]?\d|/(?:[A-Z]{1,2}|30th)-P\b`)
)

// finishWords are the finishes the shops name, longest first, and what
// TCGplayer calls them. A bare foil is any the card is sold in.
var finishWords = []struct{ said, finish string }{
	{"1st Edition Extended Art Rainbow Foil", "1st Edition Rainbow Foil"},
	{"1st Edition Rainbow Foil", "1st Edition Rainbow Foil"},
	{"1st Edition Cold Foil", "1st Edition Cold Foil"},
	{"1st Edition Holofoil", "1st Edition Holofoil"},
	{"1st Edition Normal", "1st Edition Normal"},
	{"Unlimited Edition Rainbow Foil", "Unlimited Edition Rainbow Foil"},
	{"Unlimited Edition Normal", "Unlimited Edition Normal"},
	{"Unlimited Rainbow Foil", "Unlimited Edition Rainbow Foil"},
	{"Unlimited Holofoil", "Unlimited Holofoil"},
	{"Unlimited Normal", "Unlimited Edition Normal"},
	// The first run of Welcome to Rathe, by its own name
	{"Alpha Print Rainbow Foil", "1st Edition Rainbow Foil"},
	{"Alpha Print Cold Foil", "1st Edition Cold Foil"},
	{"Alpha Print Normal", "1st Edition Normal"},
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
		if game == matcher.GameFleshAndBlood {
			// A two-sided token is filed under its first face's number
			return found[0]
		}
		number := found[len(found)-1]
		if skuTailRE.MatchString(number) {
			return ""
		}
		// The 25th anniversary's "MRD-25-EN127" is MRD-EN127 again, and Hidden
		// Summoners has the code of the Japanese set at Total Cards
		return strings.Replace(strings.Replace(number, "-25-", "-", 1), "DBHS-", "HISU-", 1)
	}
	if game == matcher.GamePokemon {
		s = promoCodeRE.ReplaceAllString(s, "")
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
		if game == matcher.GamePokemon && last > 0 {
			// "Crobat (Delta Species) - 2/113 [EX Delta Species]"
			l.number = cmp.Or(gameNumber(game, strings.Trim(title[last:at[0]], " -")), l.number)
		}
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
			// The last square bracket is the edition, one ahead of it a word
			if l.edition != "" {
				words = append(words, l.edition)
			}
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
	if l.number != "" {
		name = strings.TrimSuffix(name, " "+l.number)
	}
	m := energyRE.FindStringSubmatch(name)
	if m != nil && l.number == "" {
		name, l.number = m[1], m[2]
	}
	l.name = name
}

// tokenSets are the sets of Yu-Gi-Oh!'s tokens with no number, by the kind
// their names open with.
var tokenSets = map[string]string{
	"Art Token":          "Legendary Duelists: Season 1",
	"Field Center Token": "Yu-Gi-Oh! Tokens",
}

// bracketGame reads the shops whose titles are BinderPOS's: "Pearl (Alternate
// Art) [Adventure on Kami's Island]", "Dark Illusion [SDMA-EN036] Common" and
// "Runic Reaping (Red) [DYN185] (Dynasty)  Rainbow Foil".
func bracketGame(game matcher.Game, p product, v variant) (listing, bool) {
	var l listing
	if game == matcher.GameYuGiOh {
		p.Title = strings.NewReplacer("- ENSP", "-ENSP", "Field Center Card:", "Field Center Token:").Replace(p.Title)
		kind, _, _ := strings.Cut(p.Title, ":")
		if tokenSets[kind] != "" {
			// These have no number, and their set goes unsaid
			p.Title = strings.TrimSuffix(p.Title, " Promo") + " [" + tokenSets[kind] + "]"
		}
	}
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
	if strings.Contains(v.Title, "Extended Art") {
		l.variation = strings.TrimSpace(l.variation + " Extended Art")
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
	// The place of a Battle Academy stamp is no number: "BAC20-PIK27"
	placed := game == matcher.GamePokemon && deckStampRE.MatchString(l.variation)
	if l.number == "" && !placed || gameNumbers[game] != nil && game != matcher.GameFleshAndBlood && !strings.Contains(l.number, "-") {
		sku := gameNumber(game, v.SKU)
		m := binderSKURE.FindStringSubmatch(v.SKU)
		if sku == "" && gameNumbers[game] == nil && m != nil {
			sku = gameNumber(game, m[2])
		}
		l.number = cmp.Or(sku, l.number)
	}
	if game == matcher.GameYuGiOh && (strings.Contains(v.SKU, "-REPRINT") || strings.HasPrefix(v.SKU, "SDLI-2020-")) {
		// Where the title of a reprint is the first print's
		l.variation = strings.TrimSpace(l.variation + " Reprint")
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
	if game == matcher.GameYuGiOh {
		p.Title = strings.Replace(p.Title, " (CR) (", " (Collector's Rare) (", 1)
	}
	name, tail := l.readGameGroups(game, strings.ReplaceAll(p.Title, `\"`, `"`))
	sku := ccGameSKURE.FindStringSubmatch(v.SKU)
	values := strings.Split(v.Title, " / ")
	if name == "" || sku == nil || len(values) < 2 {
		return l, false
	}
	l.readName(game, name)
	l.setCode = strings.ToUpper(sku[1])
	if game == matcher.GamePokemon && l.setCode == "G1" {
		// pokemontcg.io's code for Generations, the datastore's for Gym Heroes
		l.setCode = "GEN"
	}
	if game == matcher.GameLorcana {
		at := strings.TrimRight(l.number, "fp")
		n, err := strconv.Atoi(at)
		if err == nil {
			l.number = at
			quest := map[string]string{"4": "Q1", "7": "Q2", "8": "Q2"}[l.setCode]
			if n > 222 && quest != "" {
				// The quests' own cards are numbered on behind the set's
				l.setCode = quest
			}
		}
	}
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
	pictured, _ := pictureID(p.Image.URL)
	l.tcgID = cmp.Or(pictured, l.tcgID)
	values := strings.Split(v.Title, " / ")
	l.grade = values[0]
	if len(values) == 3 {
		l.foreign = values[1] != "English"
		_, l.finish = cutFinish(values[2])
	}
	return l, true
}

// vendorGame reads Stomping Grounds, whose older titles are BinderPOS's and
// whose newer name the set as the vendor: "Salazzle ex 101/088  - Holofoil ME03
// Perfect Order - Ultra Rare".
func vendorGame(game matcher.Game, p product, v variant) (listing, bool) {
	name, finish, wording, ok := cutVendor(p)
	l, read := listing{}, true
	if ok {
		at := endNumberRE.FindStringIndex(name)
		if at != nil {
			name = name[:at[0]] + " (" + strings.TrimSpace(name[at[0]:]) + ")"
		}
		l.name, _ = l.readGameGroups(game, name)
		l.variation = strings.TrimSpace(l.variation + " " + wording)
		l.edition = p.Vendor
		l.grade, l.finish = cutFinish(v.Title)
		_, titled := cutFinish(finish)
		l.finish = cmp.Or(l.finish, titled, "Normal")
	} else {
		l, read = bracketGame(game, p, v)
	}
	// One Piece's "Japanese Version" sets are products of the English catalog
	l.foreign = foreignRE.MatchString(strings.Replace(p.Title, "Japanese Version", "", 1))
	l.readCopy(v.Title)
	l.tcgID, _ = pictureID(p.Image.URL)
	l.pictured = l.tcgID != ""
	return l, read
}

// endNumberRE is the number a name closes with, "101/088".
var endNumberRE = regexp.MustCompile(` [A-Z]*\d+(?:/[A-Z]*\d+)?$`)

// foilHandleRE is the finish closing an address, "inflame-uprising-rainbow-foil"
// but not "heat-wave-uprising-cold-foil-pre-order", which is no foil.
var foilHandleRE = regexp.MustCompile(`-((?:rainbow|cold)-foil|(?:reverse-)?holofoil)(?:-\d+)?$`)

// skuGame reads Hobbiesville, whose SKUs hold TCGplayer's id: "Net Ball
// (Secret) (234/214) - Holofoil - Secret Rare", "Carina (Parallel) (OP07-005) -
// 500 Years in the Future Foil" and "Green Ninja - PHHY-EN098 - 1st Edition -
// Super Rare - Photon Hypernova".
func skuGame(game matcher.Game, p product, v variant) (listing, bool) {
	var l listing
	if game == matcher.GameYuGiOh {
		p.Title = strings.NewReplacer("(PCR)", "(Prismatic Collector's Rare)", "(PUR)", "(Prismatic Ultimate Rare)").Replace(p.Title)
	}
	front, back, faced := strings.Cut(p.Title, " // ")
	if game == matcher.GameFleshAndBlood && faced {
		// "Ash (Marvel) // Aether Ashwing (Marvel)" words both faces
		front, _, _ = strings.Cut(front, " (")
		p.Title = front + " // " + back
	}
	name, tail := l.readGameGroups(game, p.Title)
	// The number can stand between dashes, "Final Cross - BLMR-EN041 Ultra Rare
	// 1st Edition"
	number := gameNumber(game, p.Title)
	_, rest, dashed := strings.Cut(p.Title, " - "+number+" ")
	if l.number == "" && number != "" && dashed {
		l.number, tail = number, rest
		name, _, _ = strings.Cut(name, " - "+number)
	}
	if l.number == "" && number != "" {
		// Or bare, "Narikabura Arrow ST09-014 C Starter Deck 9"
		name, _, _ = strings.Cut(name, " "+number)
		l.number = number
	}
	if l.number == "" && game == matcher.GameFleshAndBlood {
		// Or in the SKU alone, "FAB-ARC039/076"
		l.number = gameNumber(game, v.SKU)
	}
	if game == matcher.GamePokemon && l.number == "" && number == "" && tail == "" {
		// "Pidgeotto - 1st Edition - Rare"
		name, tail, _ = strings.Cut(name, " - ")
	}
	if strings.HasPrefix(name, "DON!! Card - ") {
		name = "DON!! Card"
	}
	l.readName(game, name)
	l.edition, l.grade = p.Vendor, v.Title
	if game == matcher.GameGundam && strings.HasPrefix(l.number, "T-") {
		l.name = strings.TrimSuffix(l.name, " Token") + " Token"
	}
	for part := range strings.SplitSeq(tail, " - ") {
		_, finish := cutFinish(part)
		l.finish = cmp.Or(l.finish, finish)
	}
	if game == matcher.GameFleshAndBlood {
		// The title leaves the print run's name to the tag. The other games'
		// tags contradict their titles, which are right.
		for _, tag := range p.Tags {
			finish, found := strings.CutPrefix(tag, "Finish_")
			if found {
				l.finish = finish
			}
		}
	}
	if (game == matcher.GameFleshAndBlood && l.finish == "Normal") || (game == matcher.GamePokemon && l.finish == "") {
		// Some foils are named one by their address alone
		foil := foilHandleRE.FindStringSubmatch(p.Handle)
		if foil != nil {
			l.finish = strings.ReplaceAll(foil[1], "-", " ")
		}
	}
	id := skuIDRE.FindStringSubmatch(v.SKU)
	if id != nil {
		l.tcgID = id[1]
	}
	// The picture and the SKU name one product
	pictured, _ := pictureID(p.Image.URL)
	l.pictured = pictured != "" && pictured == l.tcgID
	l.foreign = foreignRE.MatchString(p.Title) || strings.HasPrefix(v.SKU, "PKMJP-")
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

// megaRE is a mega evolution of the XY sets, "Mega Charizard EX" and
// "MegaLatios-EX", where the later ones are "ex".
var megaRE = regexp.MustCompile(`^Mega ?(.+?)[ -]EX$`)

// dashPromoRE is the number of a promo Flesh and Blood files in no set,
// "LGS054-P" and "HER038".
var dashPromoRE = regexp.MustCompile(`^(?:LGS|HER)\d{3}`)

// dashForeignSKURE finds a copy in another language: "POKJPSC-23651",
// "POKSC-M6A-GRA-907931-JPN-NM" and the Chinese "POKSC-30THC-DAR-908350-NM".
var dashForeignSKURE = regexp.MustCompile(`^POKJPSC|-(?:JPN|KOR|30THC)(?:-|$)`)

// colorTailRE is the colour a Yu-Gi-Oh! number closes with, "LDS1-EN023-Blue".
var colorTailRE = regexp.MustCompile(`(\d) ?- ?(Green|Blue|Purple|Gold|Red|Bronze|Silver)$`)

// dashEditions are the sets Total Cards names otherwise. The 2025 print of
// Retro Pack 2 is TCGplayer's "2020 Date Reprint".
var dashEditions = strings.NewReplacer(
	"Retro Pack 2 (2025)", "Retro Pack 2 (2020 Date Reprint)",
	"Trick or Trade (2023)", "Trick or Trade BOOster Bundle 2023",
	" - Monarch Case Promo", "",
)

// dashNames are the names it misspells.
var dashNames = strings.NewReplacer(
	"Dragon's Of Legend", "Dragons of Legend Invocation Placeholder Card",
	"Hood of the Red Sand", "Hood of Red Sand",
	"Merfiful Retribution", "Merciful Retribution",
	"Pour the Mould", "Pour the Mold",
	"Smash with a Big Tree", "Smash with Big Tree",
	"Stony Wootenhog", "Stony Woottonhog",
	"Unworldy Bellow", "Unworldly Bellow",
)

// dashReprinted are the decks reprinted later under the same numbers, which
// its titles do not tell apart.
var dashReprinted = []string{
	"Realm of Light Structure Deck", "Saga of Blue-Eyes White Dragon Structure Deck", "Yugi's Legendary Decks",
}

// dashNoCardRE finds what it sells among the singles that is no single card.
var dashNoCardRE = regexp.MustCompile(`(?i) - (?:Art Card|Gateway Art Card|Sticker|Card Token|Art Promo|Double Faced Helper)\b(?: - \w+)?$| - Concept Art \(|` +
	`\bField Cent(?:er|re)\b|\b\d+ Energy(?: Card Bundle)?\b(?: - |$)|Oversize Booster Exclusive| - (?:PSA|Beckett) \d`)

// dashGame reads Total Cards: "Lorcana - Fabled - Louie - Chill Nephew
// (Common) - 140/204". The set and the name can both hold a dash, so the
// name is only its last part here and matchGame finds the rest.
func dashGame(game matcher.Game, p product, v variant) (listing, bool) {
	var l listing
	if game == matcher.GameYuGiOh {
		p.Title = colorTailRE.ReplaceAllString(p.Title, "$1 ($2)")
	}
	l.skip = dashNoCardRE.MatchString(p.Title)
	l.foreign = foreignRE.MatchString(p.Title+" "+v.Title) || dashForeignSKURE.MatchString(v.SKU) ||
		game == matcher.GamePokemon && asianSetRE.MatchString(p.Title)
	if l.skip || l.foreign {
		return l, true
	}
	m := dashGameNumberRE.FindStringSubmatch(strings.NewReplacer("–", "-", `\'`, "'", "‘", "'", "â€™", "'").Replace(html.UnescapeString(p.Title)))
	if m == nil {
		return l, false
	}
	_, path, found := strings.Cut(m[1], " - ")
	path = dashNames.Replace(dashEditions.Replace(path))
	promo := game == matcher.GameFleshAndBlood && dashPromoRE.MatchString(m[2])
	if promo && !strings.Contains(path, " - ") {
		path = "Promos - " + path
	}
	at := strings.LastIndex(path, " - ")
	// A dash can stand inside the closing group, "(Secret Rare - Alternate Art)"
	open := strings.LastIndex(path, " (")
	if open > 0 && at > open && !strings.Contains(path[open:at], ")") {
		at = strings.LastIndex(path[:open], " - ")
	}
	if !found || at < 0 {
		return l, false
	}
	name, _ := l.readGameGroups(game, path[at+3:])
	l.name, l.edition = name, path[:at]
	if promo {
		// Filed under the set it came out beside
		l.edition = "Promos"
	}
	if slices.Contains(dashReprinted, l.edition) {
		l.skip = true
		return l, true
	}
	if l.edition == "Battle Pack 3" {
		// The pack prints each card in its own rarity and in shatterfoil
		l.edition, l.variation = "Battle Pack 3: Monster League", "Common or Rare"
		if strings.Contains(m[3], "(Foil)") {
			l.variation, m[3] = "Shatterfoil Rare", ""
		}
	}
	if game == matcher.GamePokemon {
		edition, reversed := strings.CutSuffix(l.edition, " (Reverse Holo)")
		name, led := strings.CutPrefix(l.name, "(Reverse Holo) ")
		if reversed || led {
			l.name, l.edition, l.finish = name, strings.TrimSuffix(edition, " -"), "Reverse Holofoil"
		}
		l.name = strings.TrimSuffix(strings.TrimSuffix(l.name, " SVP"), " MEP")
		l.name = megaRE.ReplaceAllString(l.name, "M $1 EX")
	}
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
	if game == matcher.GameGundam && strings.HasPrefix(l.number, "T-") && !strings.HasSuffix(l.name, " Token") {
		// "Zeong (Head)" is the "Zeong Token (Head)"
		l.name += " Token"
	}
	if game == matcher.GameOnePiece && strings.HasPrefix(l.number, "P-") && !strings.HasPrefix(l.edition, "Premium Booster") {
		// The shelf is the set a promo came out beside
		l.edition = "One Piece Promotion Cards"
	}
	tail := m[3]
	_, suffix, _ := strings.Cut(m[2], l.number)
	// The first volume reprints a card plain and in two foils
	first := game == matcher.GameOnePiece && l.edition == "Premium Booster" && l.variation == ""
	// The second volume reprints a card of another set plain and in a foil
	// of its own; its own numbers are a set's like any other
	reprinted := l.edition == "Premium Booster 02" && !strings.HasPrefix(l.number, "PRB02-") && l.variation == ""
	switch {
	case suffix == "-RF":
		tail = " (Rainbow Foil)"
	case suffix == "-CF":
		tail = " (Cold Foil)"
	case first && suffix == "":
		l.variation = "Reprint"
	case first && suffix == "a":
		l.variation = "Jolly Roger Foil"
	case first && suffix == "b":
		l.variation = "Textured Foil"
	case reprinted && suffix == "a":
		l.variation = "Pirate Foil"
	case reprinted && suffix == "":
		l.variation = "Reprint"
	case game == matcher.GameOnePiece && suffix == "a" && l.variation == "":
		l.variation = "Alternate Art"
	case game == matcher.GameGundam && suffix != "" && !parallel:
		return l, false
	}
	for _, group := range groupRE.FindAllStringSubmatch(tail, -1) {
		_, finish := cutFinish(group[1])
		if finish == "" {
			l.variation = strings.TrimSpace(l.variation + " " + group[1])
			l.groups = append(l.groups, group[1])
		}
		l.finish = cmp.Or(finish, l.finish)
	}
	for _, word := range []string{"Rainbow Foil", "Cold Foil", "Reverse Holo"} {
		if l.finish == "" && strings.Contains(l.variation, word) {
			_, l.finish = cutFinish(word)
			l.variation = strings.TrimSpace(strings.Replace(l.variation, word, "", 1))
		}
	}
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

// gameEditions are the names they give one.
var gameEditions = map[matcher.Game]map[string]string{
	matcher.GameOnePiece:  {"Premium Booster": "PRB01", "Premium Booster 02": "PRB02"},
	matcher.GamePokemon:   {"Theme Deck Exclusive": "PR-1840", "Sun & Moon: Base Set": "SM01", "Expedition: E-Card Base Set": "EX"},
	matcher.GameRiftbound: {"Organized Play Promos": "OPP"},
}

// matchGame finds the printing of a listing of any game but Magic. The
// game's own matcher does the finding; the title only has to be spelled in
// the ways it can be read, and the answer checked against it.
func matchGame(b *matcher.Backend, l listing) (string, error) {
	co, named, numbered := idCard(b, l, l.tcgID)
	if numbered && (named || l.pictured && l.number != "") {
		cardID, err := inGameFinish(b, co, l)
		if err == nil || errors.Is(err, matcher.ErrUnsupported) {
			return cardID, err
		}
		// A finish can be a product of its own, which the title tells, but for
		// an art it does not word
		titled, titledErr := matchGameTitle(b, l)
		own, ownErr := b.GetUUID(titled)
		if titledErr != nil || ownErr != nil || printedStamp(b, own) != "" {
			return "", err
		}
		return titled, nil
	}
	cardID, err := matchGameTitle(b, l)
	if err == nil {
		return cardID, nil
	}
	if named {
		// The id and the name outrank a misprinted number
		return inGameFinish(b, co, l)
	}
	// A picture tells what the title could not, a mistyped number too where the
	// shop names every picture by the id
	tcgID, _ := pictureID(l.image)
	co, named, numbered = idCard(b, l, tcgID)
	if !named || !numbered && !l.pictured {
		return "", err
	}
	pictured, picErr := inGameFinish(b, co, l)
	if picErr != nil {
		return "", err
	}
	return pictured, nil
}

// matchGameTitle finds a listing by its wording and number.
func matchGameTitle(b *matcher.Backend, l listing) (string, error) {
	if insertRE.MatchString(l.name) {
		return "", matcher.ErrUnsupported
	}
	set := gameSet(b, l)
	stamped := slices.Index(l.groups, "Stamped")
	if b.Game == matcher.GamePokemon && l.finish == "Reverse Holofoil" && set != nil && strings.HasPrefix(set.Name, "EX ") && stamped >= 0 {
		// The set's logo, which every reverse holo of these sets carries
		l.groups = slices.Delete(slices.Clone(l.groups), stamped, stamped+1)
		l.variation = strings.Join(strings.Fields(strings.Replace(l.variation, "Stamped", "", 1)), " ")
	}
	// Pokemon has cards with no number, which its matcher tells by their words,
	// and a promo of Riftbound can be the one card of its name in its set
	if l.number == "" && b.Game != matcher.GamePokemon && b.Game != matcher.GameRiftbound && l.name != "DON!! Card" && !strings.Contains(l.name, " Token: ") {
		return "", fmt.Errorf("no number in the title of %q", l.name)
	}
	if l.number == "" {
		for _, try := range nameTries(b.Game, l, set != nil) {
			co := soleInSet(b, try, set)
			if co != nil {
				return inGameFinish(b, co, try)
			}
		}
	}
	var failed error
	for _, try := range nameTries(b.Game, l, set != nil) {
		if b.Game == matcher.GameYuGiOh && try.nameGroup != "" && slices.ContainsFunc(b.Rarities, func(rarity string) bool {
			return b.RarityLabel(rarity) == try.nameGroup
		}) {
			// A rarity is no part of a name
			continue
		}
		co, err := matchName(b, try, set)
		if err == nil {
			return inGameFinish(b, co, try)
		}
		if isAliasing(err) {
			failed = err
			break
		}
		failed = cmp.Or(failed, err)
	}
	if b.Game == matcher.GamePokemon {
		co := cmp.Or(stampedCopy(b, l), professor(b, l, set))
		if co != nil {
			return inGameFinish(b, co, l)
		}
	}
	if b.Game == matcher.GameFleshAndBlood && set != nil {
		co, paired := facedToken(b, l, set)
		if co != nil {
			return inGameFinish(b, co, l)
		}
		if paired {
			return "", matcher.ErrUnsupported
		}
	}
	if l.number == "" {
		return "", fmt.Errorf("no number in the title of %q", l.name)
	}
	return "", failed
}

// facedToken is the one two-sided card of a set that has the name and number
// of a listing on either face, and whether any has: a token printed with
// several backs is told by none of them. A marvel says so in its title.
func facedToken(b *matcher.Backend, l listing, set *matcher.Set) (co *matcher.CardObject, paired bool) {
	var held []*matcher.CardObject
	for _, card := range set.Cards {
		front, back, faced := strings.Cut(card.Name, " // ")
		if !faced || card.Rarity == "marvel" || !matcher.Equals(front, l.name) && !matcher.Equals(back, l.name) ||
			!slices.ContainsFunc(strings.FieldsFunc(card.Number, func(r rune) bool { return r == '/' }), func(number string) bool {
				return sameGameNumber(number, l.number)
			}) {
			continue
		}
		one, err := b.GetUUID(card.UUID)
		if err == nil {
			held = append(held, one)
		}
	}
	if len(held) == 0 || slices.ContainsFunc(held, func(one *matcher.CardObject) bool {
		return matcher.PrintingKey(one.Card) != matcher.PrintingKey(held[0].Card)
	}) {
		return nil, len(held) > 0
	}
	return held[0], true
}

// soleInSet is the one printing the set of a listing holds under its name,
// for a title leaving out the number the card has: "Snorlax [Trading Card
// Game Classic]". It is nil where the set holds several, or the title words
// what the printing is not.
func soleInSet(b *matcher.Backend, l listing, set *matcher.Set) *matcher.CardObject {
	if set == nil {
		return nil
	}
	var held []*matcher.CardObject
	for _, card := range b.MatchInSet(l.name, set.Code) {
		co, err := b.GetUUID(card.UUID)
		if err == nil {
			held = append(held, co)
		}
	}
	stamp := deckStampRE.FindStringSubmatch(l.variation)
	if stamp != nil {
		// Battle Academy's energies have no number but the stamp's
		held = slices.DeleteFunc(held, func(co *matcher.CardObject) bool {
			return !strings.EqualFold(co.Watermark, stamp[2]+" "+stamp[1])
		})
		l.variation = strings.TrimSpace(strings.Replace(l.variation, stamp[0], "", 1))
	}
	if len(held) == 0 || slices.ContainsFunc(held, func(co *matcher.CardObject) bool {
		return matcher.PrintingKey(co.Card) != matcher.PrintingKey(held[0].Card)
	}) {
		return nil
	}
	if !wordingHeld(b, l, held[0]) {
		return nil
	}
	return held[0]
}

// wordingHeld reports whether a printing has every word of a listing's
// wording among its labels.
func wordingHeld(b *matcher.Backend, l listing, co *matcher.CardObject) bool {
	has := editionWords(printedStamp(b, co))
	return !slices.ContainsFunc(editionWords(l.variation), func(word string) bool { return !slices.Contains(has, word) })
}

// idCard is the card of TCGplayer's id, and whether a listing's name and number
// are its own.
func idCard(b *matcher.Backend, l listing, tcgID string) (co *matcher.CardObject, named, numbered bool) {
	co, err := b.GetUUID(b.ConvertID(matcher.IDSpaceTCGplayer, tcgID))
	if err != nil {
		return nil, false, false
	}
	return co, namesCard(l, co), l.number == "" || sameGameNumber(co.Number, l.number)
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
		unsized := again
		apart, apartErr := answer(b, &again, l, nil)
		if apartErr == nil {
			return apart, nil
		}
		// Total Cards counts a set's secret cards in its size, "052/132"
		number, _, sized := strings.Cut(l.number, "/")
		if sized {
			unsized.Edition = set.Name
			unsized.Variation = strings.TrimSpace(number + " " + l.variation)
			inSet, inSetErr := answer(b, &unsized, l, set)
			if inSetErr == nil {
				return inSet, nil
			}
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

// runeRE is the number of a promo rune, "166b" and "R05b".
var runeRE = regexp.MustCompile(`^(?:R\d+|\d+)b$`)

// agrees reports whether a printing is what a listing says of its number,
// set, rarity and stamp.
func agrees(b *matcher.Backend, l listing, set *matcher.Set, co *matcher.CardObject) bool {
	// One Piece's anniversary sets are sold in English under this name
	japanese := co.Language == "Japanese" && strings.Contains(l.variation, "Japanese Version")
	if !sameGameNumber(co.Number, l.number) || co.Language != "" && co.Language != "English" && !japanese ||
		!strings.Contains(matcher.Normalize(co.Name), matcher.Normalize(l.nameGroup)) ||
		!rarityAgrees(b, l, co) || !reprintAgrees(b, l, co) ||
		// TCGplayer files no errata copy apart from the first
		b.Game == matcher.GameOnePiece && strings.HasPrefix(l.variation, "Errata") ||
		// A DON!! card has its wording alone to be told by
		b.Game == matcher.GameOnePiece && l.number == "" && !wordingHeld(b, l, co) ||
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
	case set != nil && set.Code == "OPP" && b.Game == matcher.GameRiftbound && runeRE.MatchString(co.Number):
		// The promo runes, which the datastore files in the set they are of
		return true
	case set != nil && b.Game == matcher.GameYuGiOh && l.number != "" && strings.HasPrefix(co.SetCode, strings.SplitN(l.number, "-", 2)[0]):
		// The number carries the set's code, which a tin's shelf shares with
		// the packs inside it
		return true
	case l.edition == "Theme Deck & Blisters Exclusives" && slices.Contains([]string{"MCAP", "BLE", "PR-1840"}, co.SetCode):
		return true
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
var stampRE = regexp.MustCompile(`(?i)\b(?:League|Cosm(?:os?|ic)|Exclusives?|Stamp(?:ed)?|Staff|Pre-?release|Promo|GameStop|EB Games|Cracked Ice|Water Web|Sparkle Holo|Line Holo|Championships?|Holiday Calendar|Play!? Pokemon|Non[- ]Holo|Metal Card|Jumbo|Oversized|Place|Contest|Prize Pack)\b`)

// deckStampRE is the place a Battle Academy stamp gives a card in its deck,
// "Pikachu Stamp #17".
var deckStampRE = regexp.MustCompile(`(\w+) Stamp #(\d+)`)

// stampFillers are the words a stamp is spelled with or without.
var stampFillers = []string{"promo", "pokemon", "exclusive", "holo", "holofoil", "foil", "card", "theme", "serie", "game", "edition"}

// stampWords are the words that tell a stamp.
func stampWords(s string) []string {
	// The set a card is stamped for is not among its labels
	if strings.HasSuffix(s, " Stamped") && !strings.HasPrefix(s, "Pok") || s == "Prismatic Evolutions Stamp" || s == "Stellar Crown Stamp" {
		return []string{"stamp"}
	}
	s = strings.NewReplacer("Cosmo ", "Cosmos ", "Cosmic ", "Cosmos ", "Stamped", "Stamp", "Oversized", "Jumbo", "Pre-release", "Prerelease", "'", "", "é", "e").Replace(s)
	return slices.DeleteFunc(editionWords(s), func(word string) bool {
		return slices.Contains(stampFillers, word)
	})
}

// printedStamp is what the datastore says of a printing beside its name: a
// Pokemon card's promo types, spelled back out, and the mark telling its copies
// apart, "17 pikachu".
func printedStamp(b *matcher.Backend, co *matcher.CardObject) string {
	labels := make([]string, 0, len(co.PromoTypes))
	for _, promoType := range co.PromoTypes {
		// A family the datastore files stamps under, printed on none
		if promoType == "organizedplay" {
			continue
		}
		labels = append(labels, b.PromoTypeLabel(promoType))
	}
	return strings.TrimSpace(strings.Join(labels, " ") + " " + co.Watermark)
}

// stampedCopy is the one printing of a listing's name and number carrying the
// stamp it words, wherever the datastore files it.
func stampedCopy(b *matcher.Backend, l listing) *matcher.CardObject {
	stamped := false
	for _, group := range l.groups {
		stamped = stamped || stampRE.MatchString(group)
	}
	if !stamped {
		return nil
	}
	var held []*matcher.CardObject
	for code := range b.Sets {
		for _, card := range b.MatchInSet(l.name, code) {
			co, err := b.GetUUID(card.UUID)
			if err != nil || !sameGameNumber(co.Number, l.number) || co.Identifiers["tcgplayerProductId"] == "" || co.Language != "" && co.Language != "English" {
				continue
			}
			if l.number == "" && co.Number != "" {
				continue
			}
			stamp, agreed := stampAgrees(b, l, co)
			staff := slices.Contains(co.PromoTypes, "staff") && !strings.Contains(strings.ToLower(l.variation), "staff")
			if stamp && agreed && !staff {
				held = append(held, co)
			}
		}
	}
	if len(held) == 0 || slices.ContainsFunc(held, func(co *matcher.CardObject) bool {
		return matcher.PrintingKey(co.Card) != matcher.PrintingKey(held[0].Card)
	}) {
		return nil
	}
	return held[0]
}

// professor is the one supporter of a set under its number that the title
// names without the character it shows, "Professor's Research".
func professor(b *matcher.Backend, l listing, set *matcher.Set) *matcher.CardObject {
	if set == nil || l.number == "" || l.variation != "" || l.name != "Professor's Research" && l.name != "Boss's Orders" {
		return nil
	}
	var held *matcher.CardObject
	for _, card := range set.Cards {
		if !strings.HasPrefix(card.Name, l.name+" (") || !sameGameNumber(card.Number, l.number) {
			continue
		}
		co, err := b.GetUUID(card.UUID)
		if err != nil || co.Identifiers["tcgplayerProductId"] == "" {
			continue
		}
		if held != nil && matcher.PrintingKey(held.Card) != matcher.PrintingKey(co.Card) {
			return nil
		}
		held = co
	}
	return held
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
	if set.Code == "FPP" {
		// Every card of the First Partner Pack is oversized
		has = append(has, "jumbo")
	}
	// The set a stamp is for is the listing's, and the year of an event goes
	// without saying in the datastore
	named := append(editionWords(l.edition), editionWords(set.Name)...)
	years := slices.ContainsFunc(has, func(word string) bool { return yearRE.MatchString(word) })
	said = slices.DeleteFunc(said, func(word string) bool {
		return !slices.Contains(has, word) && (slices.Contains(named, word) || !years && yearRE.MatchString(word) || word == "wizard" || word == "coast" || word == "unnumbered")
	})
	if len(said) == 0 {
		return true, false
	}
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
			return strings.Contains(set.Name, "25th Anniversary") || strings.Contains(set.Name, "Reprint")
		}
	}
	// A title saying neither is the first print's
	return !strings.HasSuffix(set.Name, "25th Anniversary Edition)") && !strings.HasSuffix(set.Name, "Reprint)")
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
		set, err := b.GetSet(cmp.Or(sealedname.SetCodes[b.Game][try], try))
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
		for i, group := range l.groups {
			stamp := deckStampRE.FindStringSubmatch(group)
			if game == matcher.GamePokemon && stamp != nil {
				// Battle Academy 2024 has the stamp in the name, "Wattrel - Pikachu 17"
				placed := l
				placed.groups = slices.Delete(slices.Clone(l.groups), i, i+1)
				placed.variation = strings.TrimSpace(strings.Replace(l.variation, group, "", 1))
				add(l.name+" - "+stamp[1]+" "+stamp[2], placed)
			}
			worded := l
			worded.variation = strings.TrimSpace(strings.Replace(l.variation, group, "", 1))
			worded.nameGroup = group
			add(l.name+" ("+group+")", worded)
			if game == matcher.GamePokemon && (group == "Male" || group == "Female") {
				// "Nidoran (Male)" is Nidoran M
				worded.nameGroup = ""
				add(l.name+" "+group[:1], worded)
			}
		}
		add(l.name, l)
		if game == matcher.GameYuGiOh {
			// "Yummy★Snatchy", which TCGplayer writes with no star
			add(strings.NewReplacer("★", "", "☆", "").Replace(l.name), l)
		}
		if game == matcher.GameLorcana {
			add(strings.TrimSuffix(l.name, " - Enchanted"), l)
		}
		add(strings.Replace(l.name, ", ", " - ", 1), l)
		add(strings.Replace(l.name, " - ", ", ", 1), l)
		front, back, faced := strings.Cut(l.name, " // ")
		if game == matcher.GameFleshAndBlood && faced {
			add(back+" // "+front, l)
		}
		if game == matcher.GameFleshAndBlood {
			// The number alone tells a card's pitch where the title does not
			pitches := []string{"Red", "Yellow", "Blue"}
			said := slices.ContainsFunc(l.groups, func(group string) bool { return slices.Contains(pitches, group) })
			for _, pitch := range pitches {
				if !said {
					add(l.name+" ("+pitch+")", l)
				}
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
		// Riftbound's legends go by their title, "Exemplar of Demacia"
		return matcher.Equals(try.name, co.Name) || strings.HasSuffix(try.name, ", "+co.Name)
	})
}

// rarityAgrees reports whether a printing is of the rarity a listing words,
// where the number holds several.
func rarityAgrees(b *matcher.Backend, l listing, co *matcher.CardObject) bool {
	said := ""
	words := l.variation
	if b.Game == matcher.GameGundam {
		// A parallel is named with a word that is a rarity too, "Link Rare R+"
		words = strings.Replace(words, co.Variant, "", 1)
	}
	for _, card := range b.MatchInSet(co.Name, co.SetCode) {
		label := b.RarityLabel(card.Rarity)
		if card.Number == co.Number && len(label) > len(said) && strings.Contains(words, label) {
			said = label
		}
	}
	if b.Game == matcher.GameYuGiOh && l.tcgID != "" && b.ConvertID(matcher.IDSpaceTCGplayer, l.tcgID) == "" {
		// A product the datastore lacks can be of a rarity the number lacks
		for _, rarity := range b.Rarities {
			label := b.RarityLabel(rarity)
			if len(label) > len(said) && strings.Contains(words, label) {
				said = label
			}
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
	// Two names of a finish can lead to one uuid
	sold := slices.Compact(slices.Sorted(maps.Values(uuids)))
	if l.finish != "" && l.finish != "Foil" {
		cardID, err := b.MatchIDFinish(co.UUID, l.finish)
		if err != nil && b.Game == matcher.GamePokemon {
			// TCGplayer calls a first edition with no holo that alone
			cardID, err = b.MatchIDFinish(co.UUID, strings.TrimSuffix(l.finish, " Normal"))
		}
		if err == nil {
			return cardID, nil
		}
		if b.Game == matcher.GamePokemon && uuids[slug+"holofoil"] != "" {
			// "Unlimited" on a card with no plain copy
			return uuids[slug+"holofoil"], nil
		}
		// A Poke Ball pattern is a card of its own, a reverse holo sold as a
		// holo alone
		if strings.Contains(strings.ToLower(l.variation), "ball") && len(sold) == 1 {
			return co.UUID, nil
		}
		twin, twinErr := plainTwin(b, co, l)
		if twin != "" || twinErr != nil {
			return twin, twinErr
		}
		if b.Game == matcher.GameYuGiOh && len(sold) == 1 && l.finish != "1st Edition" && uuids["1stedition"] == "" {
			// A card printed in one run, Limited or Unlimited, under the other's name
			return sold[0], nil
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
		len(plain) == 0 && (l.finish == "" || len(sold) == 1) {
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

// plainTwin is the uuid of a Pokemon set's own card in the finish a listing
// names, where the matcher answered a stamped copy the listing does not
// word: a stamped "002" stands beside the set's "2". It is "" where the set
// holds no such card, and an error where it holds several.
func plainTwin(b *matcher.Backend, co *matcher.CardObject, l listing) (string, error) {
	if b.Game != matcher.GamePokemon || l.variation != "" || printedStamp(b, co) == "" {
		return "", nil
	}
	var twins []string
	for _, card := range b.MatchInSet(co.Name, co.SetCode) {
		twin, err := b.GetUUID(card.UUID)
		if err != nil || !sameGameNumber(twin.Number, co.Number) || printedStamp(b, twin) != "" {
			continue
		}
		cardID, err := b.MatchIDFinish(twin.UUID, l.finish)
		if err == nil {
			twins = appendNew(twins, cardID)
		}
	}
	switch len(twins) {
	case 0:
		return "", nil
	case 1:
		return twins[0], nil
	}
	return "", fmt.Errorf("%w: %s in %q", errAmbiguous, co, l.finish)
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
	// Lorcana stars a foil with art of its own, and TCGplayer closes one common
	// of Welcome to Rathe with its rarity, "WTR042-C"
	number = strings.TrimSuffix(strings.TrimSuffix(number, "★"), "-C")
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
