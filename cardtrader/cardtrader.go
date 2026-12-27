// Package cardtrader scrapes Card Trader, both the marketplace and sealed
// product, across every game they carry.
package cardtrader

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// family is the store every scraper in this package belongs to.
const family = "CT"

const (
	defaultConcurrency = 8
)

// Market prices singles from Card Trader, splitting the result into
// the storefronts they sell under: the marketplace itself, Zero, and 1DR, with
// the graded slabs of each in a seller of their own.
type Market struct {
	logCallback    mtgban.LogCallbackFunc
	inventoryDate  time.Time
	maxConcurrency int
	shareCode      string

	// Only retrieve data from a single edition
	targetEdition string

	exchangeRates map[string]float64
	client        *CTAuthClient
	backend       *matcher.Backend

	inventory mtgban.InventoryRecord

	blueprints map[int]*Blueprint

	// Flesh and Blood only: fabNumbers of backend and fabListedIDs of
	// blueprints.
	fabSiblings map[string][]*matcher.CardObject
	fabListed   map[string]bool

	gameID int
}

var availableMarketNames = []string{
	"Card Trader", "Card Trader Zero", "Card Trader 1DR",
}

var name2shorthand = map[string]string{
	"Card Trader":      "CT",
	"Card Trader Zero": "CT0",
	"Card Trader 1DR":  "CT1DR",

	"Card Trader Graded":      "CTGraded",
	"Card Trader Zero Graded": "CT0Graded",
	"Card Trader 1DR Graded":  "CT1DRGraded",
}

// minGradedPrice is the lowest price, in USD, a listing flagged graded is
// believed at.
const minGradedPrice = 10

// gradedMarketNames are the sellers of the slabs sold beside each of
// availableMarketNames, in the same order.
var gradedMarketNames = []string{
	"Card Trader Graded", "Card Trader Zero Graded", "Card Trader 1DR Graded",
}

// NewScraperMarket returns a market scraper for the datastore's game,
// authenticated with a full API token.
func NewScraperMarket(b *matcher.Backend, token string) (*Market, error) {
	game := b.Game
	id, found := ctGames[game]
	if !found {
		return nil, fmt.Errorf("unsupported game %q", game)
	}
	ct := Market{}
	ct.inventory = mtgban.InventoryRecord{}
	ct.maxConcurrency = defaultConcurrency
	ct.client = NewCTAuthClient(token)
	ct.backend = b
	ct.gameID = id
	if id == GameFleshAndBlood {
		ct.fabSiblings = fabNumbers(b)
	}
	return &ct, nil
}

func (ct *Market) printf(format string, a ...any) {
	if ct.logCallback != nil {
		ct.logCallback("[CT] "+format, a...)
	}
}

type resultChan struct {
	cardID   string
	invEntry *mtgban.InventoryEntry
}

// ctCondition maps Card Trader's condition to our grade. A listing naming
// none is taken as near mint, and "Played", Card Trader's grade between
// Moderately and Heavily Played, folds into HP.
func ctCondition(s string) (mtgban.Condition, error) {
	switch s {
	case "":
		return mtgban.NM, nil
	case "Played":
		return mtgban.HP, nil
	default:
		return mtgban.ParseCondition(s)
	}
}

const (
	slabGraderExpr = `(PSA|BGS|BEC?KETT?|CGC|SGC|CERTIFIED\s+GUARANTY\s+COMPANY|GRAAD|AI\s*GRAD(?:ING)?|TAG)`
	slabScoreExpr  = `(10(?:[.,’]\d+)?|[1-9](?:[.,’]\d+)?)`

	// The words that may stand between a description's opening and its slab.
	slabOpeningWords = `(?:(?:GRADED?|GRADAT[AO]|SLAB|GEM|MINT|NM|MT)[\s:;,()-]+)*`

	// A score ends short of any letter, digit or ordinal mark, past the quad and
	// basic subgrade marks of BGS: "9.5Q+", "9quad++".
	slabScoreEnd = `(?:QUAD|Q|B)?(?:[.,’](?:\D|$)|[^\pL\pN.,’°]|$)`
)

// reSlab reads a grader and its score off a listing's description, the only
// place Card Trader names them: "[PSA 10.0 Gem-Mint]", "bgs 8,5", "CGC grade 9".
var reSlab = regexp.MustCompile(`(?i)\b` + slabGraderExpr + `[\s:=()\[\]-]*` +
	`(?:(?:GEM|MINT|MT|NEAR|NM|EX|VG|GOOD|FAIR|FR|POOR|PR|PR[IE]STINE|BLACK|LABEL|BLACKLABEL|UNIVERSAL|GRADED|GRADE|GRADING|GRADAT[AO]|VOTO)[\s:+/-]+)*` +
	slabScoreExpr + slabScoreEnd)

// reSlabScoreFirst reads a score worded ahead of its grader: "Graded 9 by
// PSA". The number can count copies, "graded 2 PSA cards", so without the "by"
// no word follows the grader, and without a word for the grade the two end the
// description, "9.5 bgs", "MANGA 10 AIGRADING".
var reSlabScoreFirst = regexp.MustCompile(`(?i)(?:\b(?:GRADED?|GRADAT[AO])\s+` +
	slabScoreExpr + `\s+(?:(?:BY|DA)\s+` + slabGraderExpr + `\b|` + slabGraderExpr + `(?:\s*[^\s\pL\pN]|\s*$))` +
	`|(?:^|\s)` + slabScoreExpr + `\s+(?:GEM\s+)?(?:MINT\s+)?` + slabGraderExpr + `$)`)

// reSlabGrader is the first grader a description names, which may compare
// its slab to another's: "GRAAD 10, PSA 10 equivalent". TAG is a word of its
// own in lower case.
var reSlabGrader = regexp.MustCompile(`(?:^|[^\pL])((?i:PSA|BGS|BEC?KETT?|CGC|SGC|CERTIFIED\s+GUARANTY\s+COMPANY|GRAAD|AI\s*GRAD(?:ING)?)|TAG)(?:[^\pL]|$)`)

// slabLabels are the labels a grader sets apart from its plain 10, the higher
// first: a Black Label is worded as a Pristine too.
var slabLabels = map[string][]string{
	"BGS": {"Black Label", "Pristine"},
	"CGC": {"Pristine"},
}

// reSlabTag is the bracketed opening of a description, "[GRAAD 9.5]".
var reSlabTag = regexp.MustCompile(`^\[([^\]]+)\]`)

// reSlabOpening is a description that opens by naming the slab and its score,
// "BGS 8.5 (9 - 8 - 8.5 - 8.5)", "[PSA 10] graded": sellers who leave the
// graded flag off still word it so.
var reSlabOpening = regexp.MustCompile(`(?i)^[\s(\[]*` + slabOpeningWords + slabGraderExpr + `[\s:=()\[\]-]*` +
	slabOpeningWords + slabScoreExpr + slabScoreEnd)

// reSlabRaw reads the rest of a description past its opening score as calling
// the card raw: "PSA 10 candidate", "PSA 9-10 quality", "condition, not
// graded". A word set apart from the score can be a slab's, "PSA 9 // monday
// ready", and so can "raw", "GRAAD 7,5 RAW PRICE - NM CARD".
var reSlabRaw = regexp.MustCompile(`(?i)^[\s\d.,-]*(?:CANDIDATE|POTENTIAL|READY|WORTHY|QUALITY)\b|\b(?:NOT\s+GRADED|UNGRADED|RAW\s+CARD)\b`)

// listedAsSlab says a listing is a slab: the seller flagged it graded, or its
// description opens with a grader and a score and does not question it,
// "PSA 9?", or call the card raw. A slab named later in the text is not read,
// "Possible PSA 10".
func listedAsSlab(product Product) bool {
	if product.Graded {
		return true
	}
	loc := reSlabOpening.FindStringSubmatchIndex(product.Description)
	if loc == nil {
		return false
	}
	rest := product.Description[loc[5]:]
	if strings.Contains(rest, "?") || reSlabRaw.MatchString(rest) {
		return false
	}
	_, score := slabGrade(product.Description)
	return score != 0
}

// crackedOut says a graded listing is of a copy taken out of its slab,
// "Cracked PSA 8 with label", which is not the slab with a "cracked case".
func crackedOut(product Product) bool {
	description := strings.ToLower(strings.TrimSpace(product.Description))
	return product.Graded && strings.HasPrefix(description, "cracked ")
}

// ctSlab reads a graded listing's slab and its condition off its
// description. A score between two half steps, or past the 10, is the one
// below. A slab it cannot read is NM, an UnreadSlab, with its wording returned
// to log; that is "" for any other, and for a listing with no description.
func ctSlab(description string) (slab *mtgban.Slab, grade mtgban.Condition, unread string) {
	description = strings.Join(strings.Fields(description), " ")
	if description == "" {
		return mtgban.UnreadSlab("", "Graded"), mtgban.NM, ""
	}
	slab = &mtgban.Slab{}
	slab.Grader, slab.Score = slabGrade(description)
	if slab.Score == 10 {
		wording := strings.NewReplacer("-", " ", "prestine", "pristine", "blacklabel", "black label").Replace(strings.ToLower(description))
		for _, label := range slabLabels[slab.Grader] {
			if strings.Contains(wording, strings.ToLower(label)) {
				slab.Label = label
				break
			}
		}
	}

	// A slab scored by a grader with no fold table is NM under its score.
	grade, found := slab.Fold()
	if !found && slab.ScoredWithoutFoldTable() {
		return slab, mtgban.NM, ""
	}
	if !found {
		unread = description
		tag := reSlabTag.FindStringSubmatch(description)
		if tag != nil {
			unread = tag[1]
		}
		slab = mtgban.UnreadSlab(slab.Grader, unread)
		grade = mtgban.NM
	}
	return slab, grade, unread
}

// slabGrade reads the grader a description names and the score it gave, zero
// when there is none to read.
func slabGrade(description string) (grader string, score float64) {
	named := reSlabGrader.FindStringSubmatch(description)
	if named != nil {
		grader = slabGrader(named[1])
	}

	// Only the named grader's score counts: another one is the slab it
	// compares itself to, "GRAAD, PSA 10 equivalent". TAG is only TAG in
	// upper case, as reSlabGrader reads it: "price tag 5" is a word.
	var value string
	for _, match := range reSlab.FindAllStringSubmatch(description, -1) {
		scored := slabGrader(match[1])
		if grader != "" && scored != grader || scored == "TAG" && match[1] != "TAG" {
			continue
		}
		grader, value = scored, match[2]
		break
	}
	if value == "" {
		match := reSlabScoreFirst.FindStringSubmatch(description)
		if match == nil {
			return grader, 0
		}
		named := cmp.Or(match[2], match[3], match[5])
		scored := slabGrader(named)
		if grader != "" && scored != grader || scored == "TAG" && named != "TAG" {
			return grader, 0
		}
		grader, value = scored, cmp.Or(match[1], match[4])
	}

	score, err := strconv.ParseFloat(strings.NewReplacer(",", ".", "’", ".").Replace(value), 64)
	if err != nil {
		return grader, 0
	}
	return grader, min(math.Floor(score*2)/2, 10)
}

// slabGrader spells a grader as a Slab names it.
func slabGrader(name string) string {
	name = strings.ToUpper(name)
	switch {
	case name == "PSA", name == "BGS", name == "CGC", name == "SGC", name == "TAG", name == "GRAAD":
		return name
	case strings.HasPrefix(name, "AI"):
		return "AiGrading"
	case strings.HasPrefix(name, "CERTIFIED"):
		return "CGC"
	default:
		return "BGS"
	}
}

// langMap reads Card Trader's language codes: input is what Match is handed,
// printed the full name a printing carries in the datastore.
var langMap = map[string]struct{ input, printed string }{
	"en":    {"", "English"},
	"fr":    {"French", "French"},
	"de":    {"German", "German"},
	"es":    {"Spanish", "Spanish"},
	"it":    {"Italian", "Italian"},
	"jp":    {"Japanese", "Japanese"},
	"kr":    {"Korean", "Korean"},
	"pt":    {"Portuguese", "Portuguese (Brazil)"},
	"ru":    {"Russian", "Russian"},
	"zh-cn": {"Chinese", "Chinese Simplified"},
	"zh-tw": {"Chinese", "Chinese Traditional"},
}

// listingID resolves a listing on the printing id its blueprint names. A
// named finish reaches the sibling the foil flag cannot: the flag has one bit
// and lands on the product's foil default, where the name says which of its
// treatments the listing prices. A name the product is sold in no printing of
// falls back to the print run the listing states, then to the flag, which
// answers with the default rather than nothing.
func listingID(b *matcher.Backend, gameID int, id string, card *matcher.InputCard, product Product) string {
	var cardID string
	if card.Finish != "" {
		cardID, _ = b.MatchIDFinish(id, card.Finish)
		run := listingRunFinish(gameID, product)
		if cardID == "" && run != "" {
			cardID, _ = b.MatchIDFinish(id, run)
		}
	}
	if cardID == "" {
		cardID, _ = b.MatchID(id, card.Foil)
	}
	return cardID
}

// listingRunFinish names the holo printing in the print run a Pokemon listing
// states, for a product whose version never says holo: the flag fallback takes
// the first foil printing, which can sit in the other run.
func listingRunFinish(gameID int, product Product) string {
	if gameID != GamePokemon {
		return ""
	}
	if product.Properties.FirstEdition {
		return matcher.PrintingFinish(matcher.Run1stEdition, "Holofoil")
	}
	return matcher.PrintingFinish(matcher.RunUnlimited, "Holofoil")
}

// tcgIDOverrides corrects a blueprint's own TCGplayerID where it names a
// sibling card, or supplies one Card Trader sends none for at all.
var tcgIDOverrides = map[int]int{
	// Flesh and Blood: the id names the other half of a printed pair.
	334549: 633634, // Saltwater Swell (Yellow), Lost Treasure | Cold Foil
	334550: 633633, // Saltwater Swell (Blue), Lost Treasure | Cold Foil
	334431: 633285, // Saltwater Swell (Yellow), SEA142
	334432: 633284, // Saltwater Swell (Blue), SEA143
	391754: 695228, // Heaven's Claws (Yellow), OMN173, labeled Blue
	391755: 695227, // Heaven's Claws (Blue), OMN174, labeled Yellow
	295093: 557937, // Take Flight (Red), Armory Deck: Boltyn
	295089: 557943, // Engulfing Light (Red), Armory Deck: Boltyn
	// Flesh and Blood: the id names the hero's Rainbow Foil promo, HER137.
	331877: 638041, // Puffin, Hightail, SEA001
	// Flesh and Blood: the id is in no TCGplayer catalog.
	217064: 275749, // Aether Ashwing // Ash, Marvel
	// Pokemon: the id names a different Judge.
	357942: 685999, // Judge, Professor Program Stamp | 167/182
	// One Piece DON!! promos: no id sent at all.
	391163: 692132, // Bandai Fest | Elbaph
	374929: 711010, // 3rd Anniversary Set | English Version
	406330: 680489, // 3rd Anniversary Set Japan
	290971: 544805, // Pop Art (3D Text)
	406254: 715681, // Double Pack Set Vol. 12 Shanks, labeled Gol.D.Roger
	406255: 715682, // Double Pack Set Vol. 12 Rocks.D.Xebec
	294212: 600706, // Garp and Luffy, Saikyo Jump Promo, 2nd Anniversary Tournament
	358981: 710745, // EB-03, Heroines Special Set
	408729: 710245, // Shachi & Penguin, Championship 26-27 Celebration Pack, ST10-008
	358980: 710746, // EB-03, Heroines Special Set, Gold Foil
	419003: 727951, // Nami, Participation, Heroines Battle Vol.2
	426322: 739649, // Benn.Beckman, Store Treasure Cup 2026, OP17-027 numbered OP06-093s
	// One Piece: the id names another event's print of the card.
	326797: 712033, // O-Nami, Dash Pack 2025, sent the Illustration Box's 623070
	// Magic: the id names Commander: Reality Fracture's Fabled Passage.
	415464: 721435, // Fabled Passage, Secret Lair Odds and Ends, PLST BLB-252
	// Riftbound: the K/DA Couture Collection, no id sent at all.
	421572: 732651, // Ahri, Nine-Tailed Fox, 001
	421573: 732653, // Agony's Embrace, 002
	421574: 732652, // 003
	421575: 732654, // 004
	421576: 732655, // 005
	// Riftbound: a promo filed with no id that answers with the plain card.
	415895: 724468, // Heimerdinger, Prerelease Stamped, 132
	// One Piece: Championship 26-27 Event Pack and Event Pack Finalist are
	// named the wrong way round, and no id is sent.
	408746: 710254, // Buggy, P-098
	408732: 710212,
	408734: 710213,
	408735: 710214, // Shirahoshi, P-091
	408736: 710215,
	408737: 710216,
	408738: 710218,
	408739: 710219,
	408740: 710221,
	// One Piece: promos with no id that answer with the plain card.
	408525: 733596, // Saint Gunko, Manga Panel Alternate Art, OP18-065m
	423273: 733375, // Monkey.D.Luffy, 4th Anniversary, P-161
	// Pokemon: promos with no id that answer with the plain card, or none.
	413231: 717729, // Mewtwo, What's Your Favorite Pokemon, 063/128
	291073: 620552, // Skeledirge, Starlight Holo, 038/198
	421360: 728528, // Kyogre, Delta Reign
	421361: 728534, // Groudon
	421363: 728590, // Giratina
	422990: 729817, // Basic Fire Energy, 30th Celebration Reverse, MEE 002
	422991: 729816,
	422993: 729818,
	422994: 729815, // Basic Darkness Energy, MEE 007
	133447: 153249, // Grass Energy, Pokemon Organized Play
	396496: 714944, // Rayquaza, PXP Stamp, 153/217 numbered 053
	117211: 125138, // Gardevoir, Non-Holo Theme Deck, 7/109, also sold as 236984
	// Pokemon: Crown Zenith's reverse holo energies are the 2022 Unnumbered
	// ones, filed under Brilliant Stars.
	241352: 264247, // Grass
	241351: 264248, // Fire
	241353: 264249, // Water
	241354: 264250, // Lightning
	241355: 264251, // Psychic
	241356: 264252, // Fighting
	241357: 264253, // Darkness
	241358: 264254, // Metal
	// Yu-Gi-Oh: the id names another rarity at the same number.
	288189: 550971, // Purrely, RA02-EN018 Platinum Secret Rare
	288191: 550974, // Purrely, RA02-EN018 Prismatic Collector's Rare
	288192: 550973, // Purrely, RA02-EN018 Prismatic Ultimate Rare
	360351: 668954, // Hecahands Yadel, PHRE-EN002 Starlight Rare
	404796: 708270, // Performapal Skullcrobat Joker, LAVD-ENO03 Common
	404797: 708269, // Performapal Skullcrobat Joker, LAVD-ENO03 Secret Rare
	404835: 708349, // Speedroid Terrortop, LAVD-ENS03 Common
	404836: 708348, // Speedroid Terrortop, LAVD-ENS03 Ultra Rare
	404838: 708352, // Speedroid Taketomborg, LAVD-ENS05 Common
	404839: 708351, // Speedroid Taketomborg, LAVD-ENS05 Ultra Rare
	404849: 708363, // Speedroid Darumaknocker, LAVD-ENS15 Common
	404850: 708362, // Speedroid Darumaknocker, LAVD-ENS15 Ultra Rare
	404870: 708384, // Hi-Speedroid Glider #2, LAVD-ENS35 Common
	404871: 708383, // Hi-Speedroid Glider #2, LAVD-ENS35 Ultra Rare
	404872: 708386, // Hi-Speedroid Rubber Band Shooter, LAVD-ENS36 Common
	404873: 708385, // Hi-Speedroid Rubber Band Shooter, LAVD-ENS36 Ultra Rare
	64296:  58482,  // Flamvell Commando, ANPR-EN086 Ultimate Rare
	64297:  33209,  // Flamvell Commando, ANPR-EN086 Ultra Rare
	72252:  99880,  // Gem-Knight Tourmaline, SP15-EN001 Common
	72257:  99888,  // Lava Battleguard, SP15-EN003 Common
	72262:  99860,  // XX-Saber Boggart Knight, SP15-EN006 Common
	72265:  99798,  // Constellar Algiedi, SP15-EN007 Shatterfoil
	72268:  99808,  // Mobius the Mega Monarch, SP15-EN009 Common
	72270:  99804,  // Stargazer Magician, SP15-EN010 Common
	72280:  99816,  // Performapal Hip Hippo, SP15-EN015 Common
	72286:  99864,  // Aria the Melodious Diva, SP15-EN018 Common
	72288:  99810,  // Mozarta the Melodious Maestra, SP15-EN019 Shatterfoil
	72297:  99812,  // Performapal Fire Mufflerlion, SP15-EN024 Common
	72307:  99838,  // Raidraptor - Vanishing Lanius, SP15-EN029 Shatterfoil
	72312:  99876,  // Frightfur Bear, SP15-EN031 Common
	72313:  99840,  // Rune-Eyes Pendulum Dragon, SP15-EN032 Common
	72316:  99794,  // X-Saber Souza, SP15-EN033 Shatterfoil
	72320:  99790,  // Constellar Pleiades, SP15-EN035 Shatterfoil
	72324:  99792,  // Polymerization, SP15-EN038 Common
	72326:  99796,  // Gem-Knight Fusion, SP15-EN039 Common
	72329:  99882,  // Hippo Carnival, SP15-EN040 Shatterfoil
	72337:  99884,  // Illusion Balloons, SP15-EN044 Common
	72340:  99868,  // Command Performance, SP15-EN046 Common
	72347:  99856,  // Wall of Disruption, SP15-EN049 Common
	73238:  58392,  // Latinum, Exarch of Dark World, PHSW-EN085 Ultimate Rare
	79651:  163980, // Bitron, SP18-EN001 Starfoil Rare
	79655:  163984, // Cyberse Wizard, SP18-EN003 Starfoil Rare
	79667:  163996, // Linkslayer, SP18-EN009 Starfoil Rare
	79671:  164000, // Dotscaper, SP18-EN011 Starfoil Rare
	79677:  164005, // Cracking Dragon, SP18-EN014 Starfoil Rare
	79683:  164012, // Gouki Riscorpio, SP18-EN017 Starfoil Rare
	79687:  164016, // Gouki Twistcobra, SP18-EN019 Starfoil Rare
	79693:  163976, // Trickstar Lycoris, SP18-EN022 Starfoil Rare
	79699:  164020, // Gateway Dragon, SP18-EN025 Starfoil Rare
	79703:  164024, // Linkbelt Wall Dragon, SP18-EN027 Starfoil Rare
	79709:  164029, // Altergeist Silquitous, SP18-EN030 Starfoil Rare
	79712:  164058, // Link Bumper, SP18-EN032 Starfoil Rare
	79722:  164069, // Altergeist Primebanshee, SP18-EN037 Starfoil Rare
	79728:  164036, // Trickstar Light Stage, SP18-EN040 Starfoil Rare
	79738:  164045, // Three Strikes Barrier, SP18-EN045 Starfoil Rare
	79744:  164052, // Altergeist Protocol, SP18-EN048 Starfoil Rare
	82118:  58404,  // Blackwing - Kogarashi the Wanderer, EXVC-EN009 Ultimate Rare
	82155:  58407,  // T.G. Wonder Magician, EXVC-EN040 Ultimate Rare
	82206:  58412,  // Gladiator Beast Essedarii, EXVC-EN086 Ultimate Rare
	84644:  95491,  // Nekroz of Gungnir, SECE-EN044 Ultimate Rare
	86746:  194848, // Marincess Sea Horse, RIRA-EN003 Starlight Rare
	// Yu-Gi-Oh: a qualifier copy sent the YCS one's id lands by its Cardmarket id.
	342006: 0,      // Effect Veiler, 25YC-EN002
	342013: 0,      // Card Trooper, 25YC-EN003
	342010: 0,      // Cyber Dragon, 25YC-ENP02
	341993: 0,      // Blackwing - Gale the Whirlwind, 25YC-ENP03
	342004: 0,      // Gagaga Magician, 25YC-ENP04
	342008: 0,      // Dante, 25YC-ENP05
	342005: 0,      // D/D/D Wave High King Caesar, 25YC-ENP06
	342000: 0,      // The Arrival Cyberse @Ignister, 25YC-ENP07
	342011: 0,      // Charge of the Light Brigade, 25YC-ENP08
	341996: 0,      // Shaddoll Fusion, 25YC-ENP09
	342002: 0,      // Pot of Desires, 25YC-ENP10
	346316: 637083, // Cyber Dragon, 25YC-ENP02 YCS Stamp
	// One Piece: the pre-errata, sent the corrected card's 288266; lands by its
	// Cardmarket id.
	245295: 0, // Crocodile, ST03-001
	// One Piece: the id names the Demo Deck copy; lands by its Cardmarket id.
	266511: 0, // Usopp, Revision Pack, OP01-004
	// Pokemon: no id sent.
	422076: 731799, // Kyogre ex, MEP 117
	374072: 704904, // Ultra Ball, League Promo | 131/132, Europe International
	374073: 710279, // Ultra Ball, STAFF | League Promo | 131/132
	351715: 661700, // Spiritomb, Reverse Holo Promo 087/132
	121229: 137281, // Double Colorless Energy, Pokemon League 103/123
	124446: 616999, // Chimchar, POP 8 Holo Promo 12/17
	124453: 616998, // Riolu, POP 8 Holo Promo 16/17
	273208: 480652, // Metal Energy, 2007 Unnumbered Holo Promo
	// Riftbound: the T1 2025 Worlds Player Bundle, T1A, no id sent.
	400787: 716010, // Ambessa, 001
	400788: 716015, // Xin Zhao, 002
	400789: 716020, // Galio, 003
	400790: 716024, // Miss Fortune, 004
	400791: 716034, // Seraphine, 005
	// Gundam: the 3 on 3 Battle Event prints, no id sent.
	423040: 735349, // Mutual Attraction, Winner Pack 06, GD05-106 R+
	423041: 735348, // Mutual Attraction, Participation, GD05-106
	// Yu-Gi-Oh!: no id sent.
	66151: 26690, // Darklord Nurse Reficule, GX Tag Force Evolution
	// Yu-Gi-Oh!: the oversized copies, no id sent.
	69411:  181001, // Ancient Gear Gadjiltron Dragon, SD10-EN001
	71171:  181002, // Machina Fortress, SDMM-EN001
	81555:  181003, // Cyber Dragon Nova, SDCR-EN038
	78162:  181019, // Azure-Eyes Silver Dragon, SDBE-EN040
	108024: 210878, // Tour Guide From the Underworld, Duel Overload
	75775:  538842, // Tiras, Keeper of Genesis, GENF-EN044
	68013:  605078, // Dance Princess of the Ice Barrier, STBL-EN033
	70061:  605079, // Odd-Eyes Vortex Dragon, DOCS-EN045
	72599:  605080, // Dragunity Arma Leyvaten, SDDL-EN001
	// Riftbound: the T1 2025 Worlds Signature Edition Bundle, T1S002.
	400778: 716016, // Xin Zhao, Vigilant, 002 Showcase
	400783: 716018, // Xin Zhao, Vigilant, 002s Showcase, Signed Serialized
	400777: 716012, // Ambessa, 001 Showcase
	400779: 716021, // Galio, 003 Showcase
	400780: 716026, // Miss Fortune, 004 Showcase
	400781: 716035, // Seraphine, 005 Showcase
	400782: 716013, // Ambessa, 001s Showcase, Signed Serialized
	400784: 716022, // Galio, 003s Showcase, Signed Serialized
	400785: 716028, // Miss Fortune, 004s Showcase, Signed Serialized
	400786: 716036, // Seraphine, 005s Showcase, Signed Serialized
	// Riftbound Radiance: the signed card is sent the unsigned Overnumbered id.
	417936: 724638, // Ekko, Boy Who Shattered Time, 168s Showcase, Signed
	// Riftbound: the "b" runes on a promo shelf, none sent; their Cardmarket
	// ids name the same R0Nb showcase prints.
	402934: 709748, // Fury Rune, VEN R01b
	402935: 709746, // Calm Rune, VEN R02b
	402936: 709749, // Mind Rune, VEN R03b
	402937: 709745, // Body Rune, VEN R04b
	402938: 709747, // Chaos Rune, VEN R05b
	402939: 709750, // Order Rune, VEN R06b
	417963: 732648, // Fury Rune, RAD R01b
	417965: 732647, // Calm Rune, RAD R02b
	417966: 732646, // Mind Rune, RAD R03b
	417967: 732643, // Body Rune, RAD R04b
	417968: 732644, // Chaos Rune, RAD R05b
	417969: 732645, // Order Rune, RAD R06b
	// Pokemon: none sent either.
	302130: 180717, // Zoroark, BW19 Jumbo Oversized
	285780: 658742, // Professor Turo's Scenario, Professor Program Stamp | 171/182
	340672: 211449, // Palkia & Dialga LEGEND, Jumbo Oversized
	242584: 250252, // Mewtwo V-UNION, Jumbo Oversized
	242586: 250251, // Greninja V-UNION, Jumbo Oversized
	242587: 250253, // Zacian V-UNION, Jumbo Oversized
	332883: 545663, // Lugia ex, Jumbo Oversized, TCG Classic deck
	171625: 252517, // Charizard, Gold Metal, Celebrations
	171624: 252516, // Pikachu, Gold Metal, Celebrations
	314342: 616824, // Greninja ex, Metal Card, Twilight Masquerade
	228430: 131869, // Arcanine BREAK, Jumbo Oversized, id names no product
	341092: 478425, // Pikachu VMAX, Jumbo Oversized | 286
	323065: 131864, // Snorlax GX, Jumbo Oversized | 069
	// Yu-Gi-Oh: the qualifier copy named the YCS one, which has none.
	341992: 679562, // Blue-Eyes White Dragon, 25YC-ENP01 World Championship Qualifier
	346315: 637082, // Blue-Eyes White Dragon, 25YC-ENP01 YCS Stamp
	346313: 637080, // Effect Veiler, 25YC-EN002 YCS Stamp
	// Lorcana: none sent for the one errata reprint TCGplayer sells.
	311912: 597095, // Bucky - Squirrel Squeak Tutor, Errata Version
	// Pokemon promos: none sent, and the shelf names no set.
	287980: 562025, // Pecharunt, Blister Exclusives | 149
	337180: 645415, // Wellspring Mask Ogerpon ex, Premium Collection | TWM 040
	337178: 645458, // Hearthflame Mask Ogerpon ex, Premium Collection | TWM 040
	374802: 678169, // Bulbasaur, Pokémon Day Promo | 001/132
	131770: 244347, // Rapidash, Pokemon Center Stamped | 51
	111628: 164284, // Tepig, Pokémon League | 15/114
	128302: 123196, // Gyarados, Holo Promo | 19/100
	114420: 145864, // Latias, Stamp Holo Promo | 009/020
	323068: 247362, // Duraludon, Gamestop Promo | 028
	341065: 594468, // Magneton, Pokemon Center Stamped | 159
	124918: 165634, // Blastoise, Cosmos Holo | ©2013 Promo 16/101
	351718: 658354, // Yveltal, EB Games Promo | 088/132
	// One blueprint for both finishes: the Non-Holo is the pick, as on the
	// siblings of this wording that do send an id.
	296379: 565488, // Morpeko, Non-Holo | Cosmos Holo | PAR 121
	296385: 565453, // Counter Catcher, Non-Holo / Cosmos Holo | PAR 160
	296386: 565266, // Earthen Vessel, Non-Holo / Cosmos Holo | PAR 163
	397591: 713261, // Nidorina, MEP 101 | Pokemon Center Stamp
	118520: 153288, // Electabuzz, Toys R Us Promo | 41/108
	354634: 666533, // Suicune, GameStop Promo | 026/132
	358323: 664006, // Flygon, Non-Holo | 053/167
	312388: 515290, // Toxtricity, Non-Holo Prerelase Kit
	399831: 244348, // Ho-Oh, Pokemon Center Stamped | 52
	128303: 125079, // Tyranitar, Holo Promo | 30/100
	399560: 706199, // Zarude, MEP 088 | Pokemon Center Stamp
	391487: 694626, // Ho-Oh, EB Games Promo | 010/086
	392243: 694625, // Ho-Oh, GameStop Promo | 010/086
	364566: 680957, // Eevee, GYM Stamped | 143/191
	357871: 680953, // Reshiram ex, WHT 020
	337188: 639952, // Team Rocket's Giovanni, Holo | DRI 174
	299930: 607999, // Basic Lightning Energy, 004 | Pikachu 7
	299914: 557054, // Jacq, 175 | Armarouge 49
	396495: 716740, // Pikachu, MEP 093 | Winner Stamp
	120070: 136645, // Clefairy, 20th Anniversary Holo Promo 50/83
	// Pokemon: a Non-Holo deck print, which the wording lands on the set's holo.
	365943: 547651, // Orthworm, Non-Holo | 151/193
	118514: 141261, // Poliwrath, Non-Holo Promo | 25/108
	358419: 84763,  // Deoxys, Non-Holo | 16/107
	// One Piece promos: none sent, and a blank or unlabelled version.
	358719: 668182, // Gol.D.Roger P-107, Store Tournament 2025 Vol. 4
	400812: 719661, // DON!! Flame-Flame Fruit Coliseum, Championships Promo
	375614: 710744, // Nefeltari Vivi OP13-012, Heroines Cup Playmat card, Premium Bandai
	337323: 646721, // Kid & Killer EB01-003P2, Offline Regional 25-26 Finalist
	337325: 646726, // Trafalgar Law OP07-047P2, Offline Regional 25-26 Finalist
	337316: 646734, // Tony Tony.Chopper P-089, Offline Regional 25-26 Participant
	337328: 646733, // Chopper P-089P2, Offline Regional 25-26 Finalist
	337329: 646720, // Kid & Killer EB01-003, Offline Regional 25-26 Champion
	337331: 646727, // Trafalgar Law OP07-047, Offline Regional 25-26 Champion
	337334: 646731, // Chopper P-089, Offline Regional 25-26 Champion
	345022: 646743, // Shanks, 25-26 Offline Regionals Top 8
	345023: 646742, // Benn.Beckman, 25-26 Regionals Top 16
	345024: 646741, // Yasopp, 25-26 Regionals Top 16
	413233: 722597, // Portgas.D.Ace OP13-002, Large Scale Extra Grand Battle 2026
	414813: 722594, // Perona OP14-033, Large Scale Extra Grand Battle 2026 Gold
	413234: 722598, // Monkey.D.Luffy OP11-040, Large Scale Extra Grand Battle 2026
	// Riftbound: the Vendetta Regional Qualifier participation promo, none sent.
	406631: 723239, // Jayce, Brilliant Inventor, OPP 068
	// Riftbound tokens: none sent.
	367443: 678186, // Mech // Buff, T01
	408192: 713239, // Shadow Clone // Tentacle, Full Art
	// Yu-Gi-Oh: arts of one number, told apart by the artwork.
	81844: 123620, // Blue-Eyes White Dragon, LDK2-ENK01 Version 4
	81905: 123525, // Blue-Eyes White Dragon, LDK2-ENK01 Version 2
	81937: 123621, // Blue-Eyes White Dragon, LDK2-ENK01 Version 1
	81519: 79484,  // Cyber Dragon, SDCR-EN003 White
	81520: 79485,  // Cyber Dragon, SDCR-EN003 Black
	// Yu-Gi-Oh: a video game promo on a shelf naming no set.
	69769: 22817,  // Riryoku, TSC-002
	75164: 22817,  // Riryoku, TSC-002
	81033: 22941,  // Dark Magician, DDS-002
	72219: 186749, // Meteor B. Dragon, SBLS-EN013
	// Yu-Gi-Oh: the id names the European print, After the Struggle (LOD-EN086).
	63798: 21725, // After Genocide, LOD-086
	// Yu-Gi-Oh: Legendary Collection Kaiba 2025 reprint arts.
	353822: 658908, // Blue-Eyes White Dragon, LCKC-EN001
	353823: 658907, // Blue-Eyes White Dragon, LCKC-EN001
	353824: 658909, // Blue-Eyes White Dragon, LCKC-EN001
	353893: 658910, // Blue-Eyes White Dragon, LCKC-EN001
	353939: 658920, // Crush Card Virus, LCKC-EN046
	353940: 658921, // Crush Card Virus, LCKC-EN046 Alternate Art
	// Flesh and Blood: the TCGplayer id sent is the Cardmarket one.
	281847: 580614, // Cintari Saber (Left) (Golden), FAB184
	281849: 580615, // Cintari Saber (Right) (Golden), FAB185
	// Flesh and Blood: Corrupted Corpse FAB514a-j, the glued letter is the
	// watermark and none is sent.
	413605: 722616, // FAB514a
	413606: 722618, // FAB514b
	413607: 722619, // FAB514c
	413608: 722620, // FAB514d
	413609: 722621, // FAB514e
	413610: 722622, // FAB514f
	413611: 722623, // FAB514g
	413612: 722624, // FAB514h
	413613: 722625, // FAB514i
	413614: 722626, // FAB514j
	// Flesh and Blood: Spectral Shield's plain print, not its token.
	289168: 552843, // Spectral Shield, MST158-A
	// Gundam: the ST11-ST14 release event promos, filed under GD06.
	412578: 717612, // Acguy, ST11-002
	412579: 717613, // Char Aznable, ST11-011
	412580: 717615, // Unicorn Gundam 02 Banshee, ST12-009
	412581: 717617, // Ple-Twelve, ST12-012
	// Gundam: Newtype Challenge Mission 5 and GD06 Release Event promos, none sent.
	413904: 731740, // Char Aznable, GD05-093 Newtype Challenge
	413905: 731741, // Gyunei's Jagd Doga, GD05-057 Newtype Challenge
	413906: 731739, // Sazabi, GD05-049 Newtype Challenge
	415371: 730000, // Elpeo Ple's Qubeley Mk-II, GD06-029 Release Event
	415372: 730001, // Elpeo Ple, GD06-084 Release Event
	// Gundam: Store Tournament and Winner Pack 06 promos, none sent.
	417447: 721540, // Victory Gundam, GD04-011 Participation
	417448: 721541, // GD04-107 Participation
	417449: 721542, // GD05-016 Participation
	417450: 721543, // GD05-019 Participation
	417451: 721544, // GD05-069 Participation
	417452: 721545, // Quess Paraya, GD05-094 Participation
	417453: 721546, // GD05-111 Participation
	417454: 721547, // T-029 Participation
	417438: 721548, // GD04-011 Winner Pack 06
	417440: 721549, // GD04-107 Winner Pack 06
	417441: 721550, // Murasame, GD05-016 Winner Pack 06
	417442: 721551, // GD05-019 Winner Pack 06
	417443: 721552, // GD05-069 Winner Pack 06
	417444: 721553, // GD05-094 Winner Pack 06
	417445: 721554, // GD05-111 Winner Pack 06
	417446: 721555, // T-029 Winner Pack 06
	// Tokens: none sent, and the wording misses the row (T-28 for T-028,
	// Sheep Token for Token: Scapegoat).
	413488: 721037, // GOOhN, ST11 T-028
	413553: 721038, // Bit / Funnel, ST13 T-029
	391101: 694074, // Syrus and Super Vehicroid, TKN5-EN042
	391104: 694073, // Yuri and Starving Venom Fusion Dragon, TKN5-EN045
	62968:  81304,  // Scapegoat (Yellow), TKN1-EN002
	62969:  81305,  // Scapegoat (Orange), TKN1-EN003
	62970:  81306,  // Scapegoat (Red), TKN1-EN004
	// Magic: the Scryfall id names the card before it on the shelf.
	155490: 237359, // Nicol Bolas, God-Pharaoh, PHOU 140p
	// Magic: a prerelease and a pack copy, each sent the other's ids.
	8097:   115405, // Markov Dreadknight, PSOI 122
	8098:   116888, // Markov Dreadknight, PSOI 122s
	10328:  96447,  // Necromaster Dragon, PDTK 226
	10329:  97029,  // Necromaster Dragon, PDTK 226s
	10331:  96444,  // Harbinger of the Hunt, PDTK 223
	10332:  97037,  // Harbinger of the Hunt, PDTK 223s
	161532: 244534, // Vorpal Sword, PAFR 124s
	162477: 244425, // Vorpal Sword, PAFR 124p
	// Magic: the id sent is a sealed product; Cardmarket 914142 names the card.
	415429: 721395, // Aeon Engine, PLST C19-52
	// Magic: the id sent is a sealed product or Aeon Engine's; the Odds and Ends
	// decklist names the List copies.
	415424: 210392, // Fatespinner, PLST MRD-36
	415428: 492689, // Shared Fate, PLST MRD-49
	// Magic: the scryfall id sent is a retired one; Cardmarket's V.1 names the
	// dagger printing.
	33476: 720,   // Monstrous Growth, POR 173
	33487: 21583, // Elite Cat Warrior, POR 163
	33507: 21598, // Raging Goblin, POR 145
	33534: 21582, // Blaze, POR 118
	33558: 690,   // Hand of Death, POR 96
	// Magic: the ids sent name the sibling another blueprint sells; the
	// number names this one.
	28287:  164322, // Mountain, WC01 tvdl343b
	28281:  164337, // Swamp, WC01 tvdl347
	28280:  165081, // Forest, WC01 jt348
	28289:  165090, // Mountain, WC01 jt343a
	28339:  165086, // Kavu Chameleon, WC01 jt191sb
	29562:  164531, // Creeping Mold, WC00 jk220sb
	27444:  173471, // Plains, WC02 bk333
	27411:  173884, // Forest, WC02 shh347
	27420:  173892, // Island, WC02 shh338
	34968:  158641, // Swamp, PTC gb372
	34970:  158642, // Swamp, PTC gb371
	34972:  158640, // Swamp, PTC gb370
	157074: 240185, // Sword of Sinew and Steel, H1R 31, sent the etched one
}

// copyWords are the description words saying a listing's copy is not the one
// its properties describe: an Italian copy, or a lot of mixed languages.
var copyWords = map[string]bool{
	"ita": true, "italian": true, "italiano": true, "italiana": true, "italiani": true, "italiane": true,
	"mix": true, "mixed": true,
}

// poorWords are the description words saying a copy is damaged, signed or
// stamped, and so graded Poor.
var poorWords = map[string]bool{
	"signed": true, "inked": true, "poor": true, "water": true,
	"stamp": true, "stamped": true, "stamps": true, "stamping": true,
}

// describes reads whole words only: a substring test fires inside "Italy",
// "stampa" or "DarkwaterCatacombs", and across "from IXALAN" once spaces
// are stripped.
func describes(description string, words map[string]bool) bool {
	fields := strings.FieldsFunc(strings.ToLower(description), func(r rune) bool {
		return !unicode.IsLetter(r)
	})
	for _, word := range fields {
		if words[word] {
			return true
		}
	}
	return false
}

// notTheListedCopy says a description names an Italian or mixed-language copy.
func notTheListedCopy(description string) bool {
	return describes(description, copyWords)
}

// TCGplayerProductID answers the TCGplayer id a blueprint's listings resolve
// against: its own TCGplayerID, or tcgIDOverrides' correction where Card
// Trader's is wrong or missing.
func (bp *Blueprint) TCGplayerProductID() int {
	if id, found := tcgIDOverrides[bp.ID]; found {
		return id
	}
	return bp.TCGplayerID
}

func (ct *Market) processProducts(channel chan<- resultChan, bpID int, products []Product) {
	blueprint, found := ct.blueprints[bpID]
	if !found {
		return
	}
	// A blueprint whose own game_id disagrees with the scraper's is a
	// vendor catalog error, not a card this game ever sees: Card Trader
	// files a couple of Pokemon blueprints under a Magic expansion.
	if blueprint.GameID != ct.gameID {
		return
	}

	var blueprintCard *matcher.InputCard
	var twins map[string]string
	if ct.gameID == GameMagic {
		var err error
		blueprintCard, err = Preprocess(ct.backend, blueprint)
		if err != nil {
			if !errors.Is(err, matcher.ErrUnsupported) {
				ct.printf("%v for blueprint %d %q [%s]", err, bpID, blueprint.Name, blueprint.Expansion.Name)
			}
			return
		}
		twins = languageTwins(ct.backend, blueprint, blueprintCard.ID)
	}

	// Listings of one blueprint mostly fail alike, so each distinct refusal
	// is logged once.
	refusals := map[string]bool{}
	for _, product := range products {
		switch {
		case product.Quantity < 1,
			product.OnVacation,
			product.Properties.Altered,
			crackedOut(product):
			continue
		case notTheListedCopy(product.Description):
			continue
		}

		cond := product.Properties.Condition
		if product.Properties.Signed || describes(product.Description, poorWords) {
			cond = "Poor"
		}

		conditions, err := ctCondition(cond)
		if err != nil {
			ct.printf("unsupported %s condition", cond)
			continue
		}

		var slab *mtgban.Slab
		var unread string
		if listedAsSlab(product) {
			slab, conditions, unread = ctSlab(product.Description)
		}

		// Build the per-game input card; the match and error handling below are
		// shared. Magic copies the blueprint-derived card (applying the
		// product language), Lorcana builds one from the product's number.
		var theCard *matcher.InputCard
		switch ct.gameID {
		case GameMagic:
			// Match rewrites the card it is given, so each listing is
			// matched on its own copy of the blueprint's
			card := *blueprintCard
			theCard = &card
			if product.Properties.MTGLanguage != "" {
				lang, found := langMap[strings.ToLower(product.Properties.MTGLanguage)]
				if !found {
					ct.printf("unsupported '%s' language", product.Properties.MTGLanguage)
					ct.printf("%s %+v", theCard, product)
					continue
				}
				theCard.Language = lang.input
				theCard.ID = cmp.Or(twins[lang.printed], theCard.ID)
			}
		case GameLorcana, GameRiftbound, GameOnePiece, GameYuGiOh, GameFleshAndBlood,
			GamePokemon, GameGundam, GamePalworld:
			if gameLanguage(ct.gameID, product) != "en" {
				continue
			}
			if unsupportedBlueprint(ct.gameID, blueprint) {
				continue
			}
			// A listing copies the collector number when it is created and
			// never refreshes it, so a blueprint corrected later leaves its
			// older listings quoting a number that now belongs to a
			// different card. The blueprint is the authoritative one.
			number := blueprint.Properties.Number
			if number == "" {
				number = product.Properties.Number
			}
			if ct.gameID == GamePalworld {
				number = palworldNumber(ct.backend, blueprint, number)
			}
			theCard = &matcher.InputCard{
				Name:      gameName(ct.backend, ct.gameID, blueprint),
				Edition:   gameEdition(ct.backend, ct.gameID, blueprint),
				Variation: gameVariation(ct.gameID, blueprint, number),
				// A listing is one printing in one finish, and the games
				// whose properties name it say which; the flag beside it
				// keeps carrying the plain foilness like everywhere else.
				Finish: gameFinish(ct.gameID, blueprint, product),
				Foil:   gameFoil(ct.gameID, product),
			}
		}

		// The blueprint carries the TCGplayer product id, which names the
		// printing outright instead of inferring it. It is worth trying
		// first: for Lorcana it resolves cards the name and number cannot,
		// and for the Riftbound promos it lands on the promo printing where
		// the edition alone leaves the base one. A blueprint no TCGplayer
		// product sells can still name the Cardmarket one a printing was
		// minted from. Magic keeps its own preprocessing, and a blueprint
		// with neither id falls through.
		var cardID string
		if ct.gameID != GameMagic {
			var ids []string
			if tcgID := blueprint.TCGplayerProductID(); tcgID != 0 {
				ids = append(ids, fmt.Sprint(tcgID))
			}
			for _, mkmID := range blueprint.CardMarketIDs {
				uuid := ct.backend.ConvertID(matcher.IDSpaceCardmarket, fmt.Sprint(mkmID))
				if uuid != "" {
					ids = append(ids, uuid)
				}
			}
			for _, id := range ids {
				cardID = listingID(ct.backend, ct.gameID, id, theCard, product)
				if cardID != "" {
					break
				}
			}
		}
		// A foil claim on a Lorcana card sold in no foil names a printing
		// we do not carry: its Panorama is priced from its own blueprint.
		if ct.gameID == GameLorcana && theCard.Foil && cardID != "" {
			co, err := ct.backend.GetUUID(cardID)
			if err == nil && !co.Foil {
				continue
			}
		}

		byName := cardID == ""
		if byName {
			var err error
			cardID, err = ct.backend.Match(theCard)
			if errors.Is(err, matcher.ErrUnsupported) {
				continue
			} else if err != nil {
				// Preprocess already tried the full token-pairing gauntlet;
				// what's left is mtgjson never publishing a combined uuid.
				// Checked against blueprint.Name: Match may have reset
				// theCard's to the one face the listing's id names.
				if isTwoSidedTokenBlueprint(blueprint, blueprint.Name) {
					continue
				}
				// A Flesh and Blood face with no printing of its own has
				// nothing to land on: the datastore files it in pairings
				// only, and in more than one. Skipped when the
				// blueprint's own name already spells both faces: that
				// case is uniquely identifiable, so any refusal is a real
				// bug elsewhere rather than this shape's dead end.
				if ct.gameID == GameFleshAndBlood && !strings.Contains(blueprint.Name, " // ") {
					number := blueprint.Properties.Number
					if number == "" {
						number = product.Properties.Number
					}
					if fabDoubleSidedFace(ct.backend, fabNumber(blueprint, number), gameFoil(ct.gameID, product)) {
						continue
					}
				}
				if refusals[err.Error()] {
					continue
				}
				refusals[err.Error()] = true
				ct.printf("%v", err)
				ct.printf("%q", theCard)
				ct.printf("%d %+v", bpID, blueprint)

				var alias *matcher.AliasingError
				if errors.As(err, &alias) {
					for _, probe := range alias.Probe() {
						co, _ := ct.backend.GetUUID(probe)
						ct.printf("- %s", co)
					}
				}
				continue
			}
		}
		// A sheet of two different tokens whose pairing was not found is
		// neither face alone.
		if ct.gameID == GameMagic && tokenSheetOnFace(ct.backend, blueprint, cardID) {
			continue
		}
		// On a promotional shelf an answer with no promotional label is the
		// number speaking alone; a Yu-Gi-Oh misprint is asked after an id
		// too, since its id can name the genuine card.
		if (byName || ct.gameID == GameYuGiOh) && promoShelfNeedsLabel(ct.backend, ct.gameID, blueprint) {
			co, err := ct.backend.GetUUID(cardID)
			if err != nil || !shelfLabelled(ct.gameID, co) {
				continue
			}
		}
		if ygoNoRow[bpID] {
			co, err := ct.backend.GetUUID(cardID)
			if err != nil || !matcher.Equals(co.Number, ygoBlueprintNumbers[bpID]) {
				continue
			}
		}
		if ct.gameID == GameYuGiOh && ygoQualifier(blueprint) {
			co, err := ct.backend.GetUUID(cardID)
			if err != nil || !slices.Contains(co.PromoTypes, "worldchampionship") {
				continue
			}
		}
		// A Flesh and Blood listing flagged in a treatment a sibling at the
		// number is sold in is that sibling, not this printing: a Regular
		// copy of Volzar's Cold Foil token is its Normal face. It lands on
		// that sibling when no blueprint lists it.
		if ct.gameID == GameFleshAndBlood {
			cardID = fabListingID(ct.backend, ct.fabSiblings, ct.fabListed, cardID, blueprint.TCGplayerProductID(), product)
			if cardID == "" {
				continue
			}
		}

		// A starter deck's exclusive foil is its card's Holofoil, and only
		// the version says a blueprint is one.
		if ct.gameID == GameLorcana && lorcanaStarterFoil(blueprint.Version) {
			holo, err := ct.backend.MatchIDFinish(cardID, "Holofoil")
			if err != nil {
				continue
			}
			cardID = holo
		}

		// Magic only: the other games carry the finish on the input already.
		if ct.gameID == GameMagic && rippleTokenBlueprint(blueprint) {
			cardID = ripplePairingID(ct.backend, blueprint, cardID)
			if cardID == "" {
				continue
			}
		} else if ct.gameID == GameMagic && product.Properties.MTGFoil {
			cardID = foilPrintingID(ct.backend, cardID)
			// "" is a derived token pairing refused in foil: never sold
			// in foil, or printed in two foil treatments.
			if cardID == "" {
				continue
			}
		} else if ct.gameID == GameMagic {
			cardID = nonfoilPrintingID(ct.backend, blueprint, cardID)
		}

		qty := product.Quantity
		if product.Bundle {
			qty *= 4
		}

		link := "https://www.cardtrader.com/cards/" + fmt.Sprint(product.BlueprintID)
		if ct.shareCode != "" {
			link += "?share_code=" + ct.shareCode
		}

		price, err := priceToUSD(product.Price.Cents, product.Price.Currency, ct.exchangeRates)
		if err != nil {
			ct.printf("%v for blueprint %d", err, product.BlueprintID)
			continue
		}

		// Too cheap for a slab: the seller set the graded flag by mistake
		if product.Graded && price < minGradedPrice {
			continue
		}

		// Assign a seller name as required by Market
		sellers := availableMarketNames
		if slab != nil {
			sellers = gradedMarketNames
		}
		sellerName := sellers[0]
		if product.User.SinglesZero {
			sellerName = sellers[1]
			if strings.Contains(strings.ToLower(product.User.Name), "day ready") {
				sellerName = sellers[2]
			}
		} else {
			// Skip non-professional users with excessive shipping options due to geo
			if product.User.UserType == "normal" {
				switch product.User.CountryCode {
				case "GB", "ES", "CH":
					continue
				}
			}
		}

		if unread != "" {
			ct.printf(mtgban.UnreadSlabFormat+" on %d", unread, product.ID)
		}

		channel <- resultChan{
			cardID: cardID,
			invEntry: &mtgban.InventoryEntry{
				Conditions:   conditions,
				Price:        price,
				Quantity:     qty,
				Available:    qty,
				URL:          link,
				SellerName:   sellerName,
				Bundle:       product.User.SinglesZero,
				OriginalID:   fmt.Sprint(product.BlueprintID),
				InstanceID:   fmt.Sprint(product.ID),
				CustomFields: listingFields(ct.gameID, product),
				Slab:         slab,
			},
		}
	}
}

// listingFields are the CustomFields a listing's entry keeps: its seller, its
// price as Card Trader quotes it, and its listingProperties, for a cart to
// find the listings of the card priced at or under this one.
func listingFields(gameID int, product Product) map[string]string {
	return map[string]string{
		"SubSellerName": product.User.Name,
		"SubSellerGeo":  product.User.CountryCode,
		"PriceCents":    strconv.Itoa(product.Price.Cents),
		"PriceCurrency": product.Price.Currency,
		"Properties":    listingProperties(gameID, product).Encode(),
	}
}

// listingProperties are the properties_hash keys and values that tell one
// game's listings of a blueprint apart beside the condition: the language,
// and the finish where the game names it, a false flag as an empty value.
// Gundam and Palworld name no finish: the blueprint is the printing.
func listingProperties(gameID int, product Product) url.Values {
	props := product.Properties
	values := url.Values{}
	switch gameID {
	case GameMagic:
		values.Set("mtg_language", props.MTGLanguage)
		setFlag(values, "mtg_foil", props.MTGFoil)
	case GameLorcana:
		values.Set("lorcana_language", props.LorcanaLanguage)
		setFlag(values, "lorcana_foil", props.LorcanaFoil)
	case GameRiftbound:
		values.Set("riftbound_language", props.RiftboundLanguage)
		setFlag(values, "riftbound_foil", props.RiftboundFoil)
	case GameOnePiece:
		values.Set("onepiece_language", props.OnePieceLanguage)
		setFlag(values, "onepiece_foil", props.OnePieceFoil)
	case GameYuGiOh:
		values.Set("yugioh_language", props.YuGiOhLanguage)
		setFlag(values, "first_edition", props.FirstEdition)
	case GameFleshAndBlood:
		values.Set("fab_language", props.FabLanguage)
		values.Set("fab_foil_new", props.FabFoilNew)
		setFlag(values, "first_edition", props.FirstEdition)
	case GamePokemon:
		values.Set("pokemon_language", props.PokemonLanguage)
		setFlag(values, "pokemon_reverse", props.PokemonReverse)
		setFlag(values, "first_edition", props.FirstEdition)
	case GameGundam:
		values.Set("gundam_language", props.GundamLanguage)
	case GamePalworld:
		values.Set("palworld_language", props.PalworldLanguage)
	}
	return values
}

// setFlag sets a listingProperties flag, "true" when on and empty when off.
func setFlag(values url.Values, key string, on bool) {
	values.Set(key, "")
	if on {
		values.Set(key, "true")
	}
}

func (ct *Market) processExpansion(ctx context.Context, channel chan<- resultChan, expansionID int) error {
	allProducts, err := ct.client.ProductsForExpansion(ctx, expansionID)
	if err != nil {
		return err
	}

	for id, products := range allProducts {
		ct.processProducts(channel, id, products)
	}

	return nil
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (ct *Market) Load(ctx context.Context) error {
	rates, err := mtgban.GetExchangeRates(ctx)
	if err != nil {
		return err
	}
	ct.exchangeRates = rates

	if ct.targetEdition != "" {
		ct.printf("-> only targeting edition %s", ct.targetEdition)
	}
	blueprintsRaw, expansionsRaw, err := BlueprintsForGameID(ctx, ct.client, ct.gameID, ct.targetEdition, ct.maxConcurrency, ct.printf)
	if err != nil {
		return err
	}
	ct.printf("Retrieved %d global sets", len(expansionsRaw))
	ct.printf("Found %d blueprints", len(blueprintsRaw))

	blueprints, expansions := FormatBlueprints(blueprintsRaw, expansionsRaw, false)
	ct.blueprints = blueprints
	if ct.gameID == GameFleshAndBlood {
		ct.fabListed = fabListedIDs(blueprints)
	}
	ct.printf("Parsing %d expansions with %d blueprints", len(expansions), len(blueprints))

	type expItem struct {
		id   int
		name string
	}
	expItems := make([]expItem, 0, len(expansions))
	for id, name := range expansions {
		expItems = append(expItems, expItem{id, name})
	}

	lost := mtgban.WorkerPool(ctx, ct.maxConcurrency, expItems,
		func(ctx context.Context, item expItem, results chan<- resultChan) error {
			ct.printf("Processing %s [%d]", item.name, item.id)
			return ct.processExpansion(ctx, results, item.id)
		},
		func(result resultChan) {
			err := ct.inventory.AddCheapest(result.cardID, result.invEntry)
			if err != nil {
				ct.printf("%v", err)
			}
		},
		ct.printf,
	)
	if lost > 0 {
		ct.printf("Lost %d of %d expansions", lost, len(expItems))
	}

	ct.inventoryDate = time.Now()

	return nil
}

// Inventory returns what Load collected. See mtgban.Seller.
func (ct *Market) Inventory() mtgban.InventoryRecord {
	return ct.inventory
}

// MarketNames names the sub-sellers this market splits into. See
// mtgban.Market.
func (ct *Market) MarketNames() []string {
	return slices.Concat(availableMarketNames, gradedMarketNames)
}

// InfoForScraper describes one of the sub-scrapers named above.
func (ct *Market) InfoForScraper(name string) mtgban.ScraperInfo {
	info := ct.Info()
	info.Name = name
	info.Shorthand = name2shorthand[name]
	i := slices.Index(gradedMarketNames, name)
	if i >= 0 {
		// Named for its tier; GradedMode marks it.
		info.Name = availableMarketNames[i]
		info.GradedMode = true
	}
	return info
}

// Info describes this scraper. See mtgban.Scraper.
func (ct *Market) Info() (info mtgban.ScraperInfo) {
	info.Name = "Card Trader"
	info.Shorthand = "CTMarket"
	info.InventoryTimestamp = &ct.inventoryDate
	info.CountryFlag = "EU"
	info.Family = family
	info.Game = ct.backend.Game
	return
}
