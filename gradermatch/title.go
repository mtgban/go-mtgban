package gradermatch

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mtgban/go-mtgban/auctionmatch"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// Card is one card a grader lists, as gradercardmodel stores it: Grader is
// the grader as stored ("cgc", "psa"), Ref its own key for the card, Game the
// stored name of the game ("Magic"). For CGC, SetName is its set name as
// stored, which ends with the card's language ("Alpha - English"); for PSA it
// is the brand, the game's words first. Number is as
// the grader wrote it, Year 0 for none; Variant, Description and Language may
// be "".
type Card struct {
	Grader, Ref, Game, SetName, Name, Number string
	Year                                     int
	Variant, Description, Language           string
}

// composeRevision counts the changes to how Title writes a card, the alias
// file's included: each moves what a card is matched to, so it raises the
// version (Version) and every stored verdict is matched again. It stays
// between 1 and 99, so that it never reaches the title matcher's count in
// Version; TestComposeRevisionPinsTheAliasFile pins the alias file beside it.
const composeRevision = 4

// titleGrade is the grade every title carries. A grader's card has no grade,
// but the title readers place a title only when it names a slab: 10 is a
// grade CGC and PSA both issue, and alone, with no label word beside it, every
// game reads it as the grade and no label.
const titleGrade = "10"

// Version answers the matcher version the graders' verdicts of a game are
// stored under: "graders-<game>-<n>", n being the count of the game's title
// matcher version times 100 plus composeRevision, so either moving matches
// every card again. A game with no title matcher answers "".
func Version(game matcher.Game) string {
	_, count, err := slabtitle.SplitVersion(slabtitle.Version(game))
	if err != nil {
		return ""
	}
	return auctionmatch.GraderFamily(game) + "-" + strconv.FormatInt(count*100+composeRevision, 10)
}

// storedName is auctionmatch.StoredName: the graders' tables name the games
// as the auction tables do.
func storedName(game matcher.Game) (string, bool) { return auctionmatch.StoredName(game) }

// words are a game's words in a title: those the houses write after the year,
// and the prefixes PSA's brands open with, longest first.
type words struct {
	title  string
	brands []string
}

// gameWords are, by stored name, the words the houses write for the game after
// the year, as their titles in slabtitle's golden tables do, and the words
// PSA's brands open with for it.
var gameWords = map[string]words{
	"Magic":     {"Magic The Gathering MTG", []string{"MAGIC THE GATHERING", "MAGIC"}},
	"Pokemon":   {"Pokemon", []string{"POKEMON"}},
	"One-Piece": {"One Piece", []string{"ONE PIECE CARD GAME", "ONE PIECE"}},
	"Yugioh":    {"Yu-Gi-Oh!", []string{"YU-GI-OH!", "YU-GI-OH", "YUGIOH"}},
	"Lorcana":   {"Disney Lorcana", []string{"DISNEY LORCANA", "LORCANA"}},
	"Riftbound": {"Riftbound League Of Legends LoL", []string{"RIFTBOUND LEAGUE OF LEGENDS", "RIFTBOUND"}},
	"Gundam":    {"Gundam Card Game", []string{"GUNDAM CARD GAME", "GUNDAM"}},
}

// aliases are the set names data/set_names.json maps: by grader as stored, by
// game's stored name, the grader's name for a set to the one the game's title
// matcher reads.
type aliases map[string]map[string]map[string]string

//go:embed data/set_names.json
var setNamesFile []byte

// setNames is data/set_names.json, read when the package loads.
var setNames = mustSetNames()

func mustSetNames() aliases {
	read, err := readSetNames()
	if err != nil {
		panic(err)
	}
	return read
}

// readSetNames reads data/set_names.json, refusing a key it does not know.
func readSetNames() (aliases, error) {
	var read aliases
	decoder := json.NewDecoder(bytes.NewReader(setNamesFile))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&read)
	if err != nil {
		return nil, fmt.Errorf("gradermatch: data/set_names.json: %w", err)
	}
	return read, nil
}

// Title writes a card as a house writes a slab's title: the year, the game's
// words, a language other than English, the set name, the variant
// (variantOf), the rarity, the name, "#" and the number (numberOf), the
// grader in capitals and titleGrade, each part left out where the card has
// none. The set name is the alias file's where it names the grader's
// (setNames: CGC's name keyed without its language but with its code, so
// that no alias takes in a set of another code), otherwise CGC's without the
// words it adds (cgcLanguage, cgcCode); PSA's brand loses the game's words
// it opens with. Description is written only as the rarity of a game whose
// rarity tells its products apart (rarityOf): elsewhere CGC writes a rarity
// there ("Uncommon", "Basic Land") that no house writes in a slab's title
// and the title readers would count as words the card does not explain. A
// card with no set wording left is never matched (verdictOf).
func Title(c Card) string {
	game := gameWords[c.Game]
	var parts []string
	if c.Year > 0 {
		parts = append(parts, strconv.Itoa(c.Year))
	}
	parts = append(parts, game.title, language(c.Language), setName(c, game), variantOf(c), rarityOf(c), c.Name)
	if number := numberOf(c); number != "" {
		parts = append(parts, "#"+number)
	}
	parts = append(parts, strings.ToUpper(strings.TrimSpace(c.Grader)), titleGrade)
	var kept []string
	for _, part := range parts {
		if part = strings.Join(strings.Fields(part), " "); part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, " ")
}

// setName answers the card's set name as the title writes it.
func setName(c Card, game words) string {
	name := strings.TrimSpace(c.SetName)
	if c.Grader == "cgc" {
		name = cgcLanguage(name, c.Language)
	}
	if alias, found := setNames[c.Grader][c.Game][name]; found {
		return alias
	}
	if c.Grader == "cgc" {
		name = cgcCode(name)
	}
	if c.Grader != "psa" {
		return cgcSetFamily(c.Game, name)
	}
	for _, brand := range game.brands {
		if len(name) < len(brand) || !strings.EqualFold(name[:len(brand)], brand) {
			continue
		}
		if rest := name[len(brand):]; rest == "" || rest[0] == ' ' {
			return strings.TrimSpace(rest)
		}
	}
	return name
}

// CGC's set names carry words of CGC's own after the set's: the card's
// language (" - English"), and the set's code, in brackets ("Unleashed (UNL)",
// "Newtype Rising (GD01)", "Premium Booster: The Best (PRB-01)") or before
// "EN" ("Surging Sparks - SSP EN", "Scarlet & Violet - SV1EN", "Black Star
// Promos - Mega Evolution MEP EN"). No house writes either, and the title
// readers count them as words the card does not explain.
var (
	// cgcBracketCode is a code in brackets ending the name: capitals, digits
	// and hyphens, a capital among them ("LD-01", "OP14-EB04"), or a language
	// and the set's count ("Hyperia City (EN 14)"). A year in brackets ("D23
	// Collection (2024)") is no code and stays.
	cgcBracketCode = regexp.MustCompile(`\s*\((?:[A-Z0-9-]*[A-Z][A-Z0-9-]*|EN [0-9]+)\)$`)
	// cgcEnglishCode is a code before "EN" ending the name, after a dash or a
	// space: two to five capitals and digits, a capital among them.
	cgcEnglishCode = regexp.MustCompile(`(?:\s+-)?\s+(?:[0-9]{0,2}[A-Z][A-Z0-9]{1,3}|[0-9]{1,2}[A-Z])\s?EN$`)
)

// cgcSetFamilies are, by stored name, the openings of CGC's set names that
// name one of the catalog's sets and a part of it the catalog does not name,
// and the catalog's set: CGC names each Secret Lair drop ("SLD: Fortnite"),
// which the catalog sells as one set, numbered across its drops.
var cgcSetFamilies = map[string]map[string]string{
	"Magic": {"SLD: ": "Secret Lair Drop"},
}

// cgcSetFamily answers the catalog's set a CGC set name opens with
// (cgcSetFamilies), the name itself where it opens with none.
func cgcSetFamily(game, name string) string {
	for opening, set := range cgcSetFamilies[game] {
		if strings.HasPrefix(name, opening) {
			return set
		}
	}
	return name
}

// cgcLanguage answers CGC's set name without its stated language.
func cgcLanguage(name, stated string) string {
	name = strings.TrimSpace(name)
	if suffix := " - " + strings.TrimSpace(stated); strings.TrimSpace(stated) != "" && len(name) > len(suffix) &&
		strings.EqualFold(name[len(name)-len(suffix):], suffix) {
		name = strings.TrimSpace(name[:len(name)-len(suffix)])
	}
	return name
}

// cgcCode answers CGC's set name, its language already gone, without its code.
func cgcCode(name string) string {
	name = cgcBracketCode.ReplaceAllString(name, "")
	name = cgcEnglishCode.ReplaceAllString(name, "")
	return strings.TrimSpace(name)
}

// cgcVariants are, by stored name, CGC's words for a variant that the houses
// write otherwise, and the houses' words. One Piece: CGC says where the
// parallel's art runs ("(Borderless) Alt Art", "(Map Text Box) Alt Art"), which
// the houses' "Alt Art" says of every parallel, the title readers refusing
// "Borderless" outside the starter decks that sell a full art apart; its
// "Post-Errata" carries the text the errata changed, its "SP Ver." where
// the SP mark is, and its "Super Pre-Release" leaves out the "Edition" of
// the set the starter decks' early copies are sold under.
var cgcVariants = map[string]map[string]string{
	"One-Piece": {
		"(Borderless) Alt Art":        "Alt Art",
		"(Map Text Box) Alt Art":      "Alt Art",
		"Post-Errata (\"Up to\")":     "Post Errata",
		"SP Ver. (SP next to number)": "SP",
		"Manga Alt. Art Parallel":     "Manga",
		"Super Pre-Release":           "Super Pre-Release Edition",
	},
}

// variantOf answers the card's variant as the title writes it: CGC's in the
// houses' words where cgcVariants holds them.
func variantOf(c Card) string {
	variant := strings.Join(strings.Fields(c.Variant), " ")
	if written, found := cgcVariants[c.Game][variant]; found && c.Grader == "cgc" {
		return written
	}
	return variant
}

// plain is how a game's plain printing is read where CGC names every other
// printing of a card and leaves the plain one unsaid.
type plain struct {
	// variants are the variants besides none whose cards are read again:
	// words CGC writes with a finish too ("Borderless" beside "Foil
	// Borderless"), so that without one they name the plain printing. A
	// variant of other words ("Lorcana Challenge", which CGC also writes
	// "Lorcana Challenge (Non-Holo)") says nothing of the printing, and its
	// card is not read again.
	variants []string
	// words are written in turn into the variant of a card read again, each
	// the houses' words for one plain printing.
	words []string
	// printings are the plain printings, as TCGplayer names them: a reading
	// again places a card only on one of them.
	printings []string
	// finishes are CGC's words for the game's other printings. Only a set in
	// which CGC writes one of them in a card's variant (namedSets) is one
	// whose silence names the plain printing: elsewhere (one Buy-a-Box
	// promo, a Secret Lair drop of borderless cards only) nothing shows CGC
	// names finishes there. A card left on several products is read with
	// each too, and placed only where every product is one of its finishes.
	finishes []string
}

// setKey is a set as a grader stores its name.
type setKey struct{ grader, set string }

// namedSets answers the CGC sets, among the cards', in which a card's
// variant names one of its game's other printings (plain.finishes, as words
// in any case, namesFinish): the sets whose cards of no finish plainVerdict
// reads as the plain printing.
func namedSets(cards []Card) map[setKey]bool {
	named := map[setKey]bool{}
	for _, c := range cards {
		plain, known := plainPrintings[c.Game]
		if c.Grader != "cgc" || !known {
			continue
		}
		names := func(finish string) bool { return namesFinish(c.Variant, finish) }
		if slices.ContainsFunc(plain.finishes, names) {
			named[setKey{c.Grader, strings.TrimSpace(c.SetName)}] = true
		}
	}
	return named
}

// finishWords match each of plainPrintings' finishes as words of a variant,
// in any case, the "Non" that denies it ("Non-Foil", "Non Foil", "Nonfoil")
// in the first group.
var finishWords = finishPatterns()

func finishPatterns() map[string]*regexp.Regexp {
	patterns := map[string]*regexp.Regexp{}
	for _, plain := range plainPrintings {
		for _, finish := range plain.finishes {
			patterns[finish] = regexp.MustCompile(`(?i)\b(non[- ]?)?` + regexp.QuoteMeta(finish) + `\b`)
		}
	}
	return patterns
}

// namesFinish reports whether a variant names the finish: as words, and not
// denied. CGC writes "Winner (Non-Foil)" of a plain printing, which names no
// foil, and "Foiled" is no "Foil".
func namesFinish(variant, finish string) bool {
	for _, found := range finishWords[finish].FindAllStringSubmatch(variant, -1) {
		if found[1] == "" {
			return true
		}
	}
	return false
}

// reads answers whether a card of the variant is read again.
func (p plain) reads(variant string) bool {
	variant = strings.Join(strings.Fields(variant), " ")
	return variant == "" || slices.Contains(p.variants, variant)
}

// plainPrintings are, by stored name, the games whose CGC cards name every
// printing but the plain one. In CGC's own lists, beside a card of no variant
// of the same set, number and name: Pokemon's "Reverse Holo" 10,461 times (of
// 12,711 such cards) and "Holo" 23, and CGC writes "Holo" of 3,788 cards; so
// a card of no finish is no reverse holo, and its non-holo printing, or its
// holo where it has no other. Magic's "Foil" 3,284 times, and beside its
// frames the same frame with "Foil" (of "Borderless" cards 1,630 of 1,966,
// "Extended Art" 332 of 848, "Showcase" 436 of 631, "Retro-Frame" 107 of 461,
// "Shattered Glass" 14 of 14); Lorcana's "Cold Foil" 945; Yu-Gi-Oh!'s "1st
// Edition" 1,235 and "Limited Edition" 10, a card of no edition being its
// Unlimited, and its Mega Packs' "1st Edition Mega Pack" beside "Mega Pack";
// Riftbound's "Foil" on each of its 15 foil cards, all commons and uncommons,
// the rarities sold both ways.
var plainPrintings = map[string]plain{
	"Pokemon": {words: []string{"Non-Holo", "Holo"}, printings: []string{"Normal", "Holofoil", "1st Edition",
		"1st Edition Holofoil", "Unlimited", "Unlimited Holofoil"}, finishes: []string{"Reverse Holo", "1st Edition"}},
	"Magic": {variants: []string{"Borderless", "Extended Art", "Showcase", "Retro-Frame", "Shattered Glass"},
		words: []string{"Non-Foil"}, printings: []string{"Normal"}, finishes: []string{"Foil"}},
	"Lorcana":   {words: []string{"Non-Foil"}, printings: []string{"Normal"}, finishes: []string{"Foil"}},
	"Riftbound": {words: []string{"Non-Foil"}, printings: []string{"Normal"}, finishes: []string{"Foil"}},
	"Yugioh": {variants: []string{"Mega Pack"}, words: []string{"Unlimited"}, printings: []string{"Unlimited"},
		finishes: []string{"1st Edition"}},
}

// rarityOf answers the card's description as the title writes it: the
// rarity of a game whose products of one number differ by it, Lorcana's
// "Demo" (below), and "" elsewhere. Gundam's ("LR", "LR+": the plus is the
// parallel; gundamRarity) is written as CGC writes it, and Yu-Gi-Oh!'s
// ("Quarter Century (25th Stamp) Sec Rare") in the houses' words
// (yugiohRarity). The rarity is written whether or not the title needs
// it to tell products apart: a title without it is placed on the one product
// of its number where the catalog lacks the rarity CGC names (CGC's "R+"
// Gundam Aerial of Newtype Rising, which the catalog sells only as the Rare),
// and with it is left Ambiguous.
func rarityOf(c Card) string {
	if c.Grader != "cgc" {
		return ""
	}
	switch c.Game {
	case "Gundam":
		if rarity := strings.TrimSpace(c.Description); gundamRarity.MatchString(rarity) {
			return rarity
		}
	case "Yugioh":
		return yugiohRarity(c.Description)
	case "Lorcana":
		// CGC's "Demo" is no rarity: it marks The First Chapter's demo
		// copies, which the catalog does not sell. Written, it leaves the
		// card to the title readers as a word they cannot place; left out,
		// the card would be read as the set's own copy.
		if rarity := strings.TrimSpace(c.Description); strings.EqualFold(rarity, "Demo") {
			return "Demo"
		}
	}
	return ""
}

// gundamRarity is a Gundam rarity CGC writes as the title readers read it:
// "C", "U", "R" or "LR", with a plus or two for the parallel. CGC's "P" (a
// promo) is no rarity the readers know, and tells no products apart.
var gundamRarity = regexp.MustCompile(`^(?:C|U|R|LR)\+{0,2}$`)

// CGC's words in a Yu-Gi-Oh! rarity that the houses write otherwise. The
// bracketed patterns describe the foil of the rarity named beside them (the
// diagonal pattern of every Secret Rare, the stamp of every Quarter Century);
// "Sec" is "Secret" and "DT Parallel" the houses' "Duel Terminal ... Parallel".
var (
	yugiohFoilNotes  = regexp.MustCompile(`\((?:Diag\. Pat|Cross Pat|25th Stamp|25th watermark)\)`)
	yugiohSecret     = regexp.MustCompile(`\bSec\.?(\s)`)
	yugiohDTParallel = regexp.MustCompile(`^DT Parallel (Ultra|Super|Rare|Common)(?: Rare)?$`)
)

// yugiohDTRarities are the houses' words for CGC's Duel Terminal rarities.
var yugiohDTRarities = map[string]string{
	"Ultra":  "Duel Terminal Ultra Parallel Rare",
	"Super":  "Duel Terminal Super Parallel Rare",
	"Rare":   "Duel Terminal Rare Parallel Rare",
	"Common": "Duel Terminal Normal Parallel Rare",
}

// yugiohRarity answers CGC's Yu-Gi-Oh! rarity in the houses' words, "" for
// one still carrying words in brackets (CGC's "(Red Name) Ultra Rare" names a
// colour a product of its own may carry; leaving the rarity out leaves the
// products of its number to tell apart, as before) and for "Short Print", a
// Common's print run that no product is sold apart by.
func yugiohRarity(stated string) string {
	written := strings.Join(strings.Fields(stated), " ")
	if strings.EqualFold(written, "Short Print") {
		return ""
	}
	written = strings.ReplaceAll(written, "DT Parallel UR", "DT Parallel Ultra Rare")
	if found := yugiohDTParallel.FindStringSubmatch(written); found != nil {
		return yugiohDTRarities[found[1]]
	}
	written = yugiohFoilNotes.ReplaceAllString(written, "")
	written = yugiohSecret.ReplaceAllString(written+" ", "Secret$1")
	written = strings.Join(strings.Fields(written), " ")
	if strings.ContainsAny(written, "()") {
		return ""
	}
	return written
}

// magicNumber is a Magic card's number as CGC writes it from the card: its
// collector number, a slash and the set's count ("089/287").
var magicNumber = regexp.MustCompile(`^([0-9]+[a-z]?)/[0-9]+$`)

// numberOf answers the card's number as the title writes it: a Magic card's
// collector number without the set's count CGC writes after it, which the
// card prints ("089/287") but the title readers do not read as a collector
// number, so that a title of "#089/287" leaves the set's other cards of the
// name (its extended art at 324) beside the one numbered 89.
func numberOf(c Card) string {
	number := strings.TrimPrefix(strings.TrimSpace(c.Number), "#")
	if c.Grader == "cgc" && c.Game == "Magic" {
		if found := magicNumber.FindStringSubmatch(number); found != nil {
			return found[1]
		}
	}
	return number
}

// language answers a language other than English as the houses write it
// ("Japanese"), "" for English or none.
func language(stated string) string {
	fields := strings.Fields(stated)
	for i, word := range fields {
		first, size := utf8.DecodeRuneInString(word)
		fields[i] = string(unicode.ToUpper(first)) + strings.ToLower(word[size:])
	}
	written := strings.Join(fields, " ")
	if written == "English" {
		return ""
	}
	return written
}
