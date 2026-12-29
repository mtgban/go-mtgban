package crystalcommerce

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// listing is a product's name taken apart.
type listing struct {
	name    string
	edition string
	number  string
	// words are what tells a printing from the others, "Extended Art".
	words  []string
	finish string

	// deck is the number of the starter deck a One Piece card is listed of.
	deck string

	foreign, signed bool

	// french tells a Yu-Gi-Oh card of Carta Magica's, whose name is in French
	// where the card is not.
	french bool
}

var (
	errAmbiguous = errors.New("several printings fit")
	errElsewhere = errors.New("landed on another printing")

	// Not the one in "Mr.3(Galdino)"
	bracketRE = regexp.MustCompile(`(?:^|\s+)\(([^()]*)\)`)

	// "143/219", "R06a", "OP03-003", "SDY-024", "TG26/TG30", "4/DIS" and
	// "EBP02-005SR"
	numberRE = regexp.MustCompile(`^T1[AS]\d{3}/\d{3}$|^(?:[A-Z0-9]{1,5}-)?(?:\d?[A-Z]{1,5})?\d{1,4}[a-z]?\*?(?:/[A-Z]{0,5}\d*[A-Z]*)?$|^[A-Z0-9]{3,5}-EN[A-Z]*\d*$|^E[A-Z]{2}\d\d-\d{3}[A-Z]{1,3}$|^\d{1,3}[A-Z]/P\d$`)

	// A number run into the dash beside it: "Skill -14 - Promo", "LART-EN067-
	// Ultra Rare", "Sorcerer -- 209/204"
	dashRE = regexp.MustCompile(`([\w!.)])(?: --? ?|- )([A-Z0-9-]*\d[A-Za-z0-9/]*)\b`)

	// "Cyber Jar Parallel Rare Holo HL2-EN001" and "Goyo Guardian Secret Rare CT05-ENS03"
	yugiohNumberRE = regexp.MustCompile(`^(.+?)(?: Card)?(?: ((?:Parallel|Secret|Super|Ultra) Rare)| Promo Card)*(?: Holo)? ([A-Z0-9]{3,5}-(?:EN[A-Z]*)?\d+)$`)

	// "Darkrai XY114 Full-Art Holo Promo" and "Mew 4/17"
	bareNumberRE = regexp.MustCompile(`^(.+?) ((?:XY|SM|SWSH|BW|DP|HGSS|SVP|MEP)\d+|\d+[a-z]?/\d+)\b ?(.*)$`)

	// A Gundam parallel's rarity, "LR++"
	parallelRE = regexp.MustCompile(`^[A-Z]{1,3}\++$`)

	// The number a shop gives a copy it sells from a photo, "#9465"
	copyRE = regexp.MustCompile(`^#\d+$`)

	// The name's color on a card sold in several, "Zubaba Knight - Red"
	colorRE = regexp.MustCompile(`^(?:Red|Blue|Green|Purple|Yellow|Gold|Silver|Bronze)$`)

	// "BGS 9.5", "Crimped", "PRINT ERROR"
	oneOffRE = regexp.MustCompile(`^(?:(?:AGS|BGS|CGC|PSA|SGC) \d|(?i:crimped|miscut|misprint|print error)$)`)

	// The starter deck a One Piece card is of, "Basil Hawkins - Deck 02"
	deckRE = regexp.MustCompile(` - (?:Starter )?(?:Deck |ST-)(\d+)\b.*$`)

	// The shelves of what is no single card
	goodsRE = regexp.MustCompile(`\b(?:Accessories|Booster Boxes|Box Sets|Bulk|Preconstructed|Sealed|Booster Packs|Special Editions|Structure Decks$|Statues|Topps)\b`)

	// A number run on to a Flesh and Blood name, "Voltic Bolt (Blue) 1HK023"
	fabNumberRE = regexp.MustCompile(`^(.+?) \(?([A-Z0-9]{3}\d{3})\)?$`)

	// "Fabled (Set 9)" and "Fabled (set 9)"
	setNumberRE = regexp.MustCompile(`(?i) \(set \d+\)$`)

	// Untapped Games' code ahead of a Lorcana set's name, "DLC09 Fabled"
	lorcanaCodeRE = regexp.MustCompile(`^DLC\d\d `)

	// The shelves of Pokemon sets sold in Asia alone
	asianRE = regexp.MustCompile(`\bJP\b|\bJAP\b|^GSC - VS$|^M2a: `)

	// The art of a Magic card in an English booster, which is no language
	altArtRE = regexp.MustCompile(`Japanese (?:Alternat(?:e|ive) Arts?|Full Art)`)

	// What a Lorcana name can have before its number
	enchantedRE = regexp.MustCompile(`^(?:Enchanted|Holofoil(?: \([^()]*\))?)$`)

	foreignRE = regexp.MustCompile(`\b(?:Japanese|Korean|Chinese|German|French|Italian|Spanish|Portuguese|Russian)\b`)
)

// finishes are the closing words naming one, and what TCGplayer calls it. A
// bare foil is any the card is sold in.
var finishes = map[string]string{
	"Foil":              "Foil",
	"Cold Foil":         "Cold Foil",
	"Holofoil":          "Holofoil",
	"Holo Foil":         "Holofoil",
	"Reverse Holo":      "Reverse Holofoil",
	"Reverse Holofoil":  "Reverse Holofoil",
	"1st Edition":       "1st Edition",
	"Unlimited Edition": "Unlimited",
	"Unlimited":         "Unlimited",
	"Limited Edition":   "Limited",
	"Limited":           "Limited",

	// Carta Magica's
	"1ere edition":      "1st Edition",
	"edition illimitee": "Unlimited",
	"edition Illimitee": "Unlimited",
	"edition limitee":   "Limited",
	"edition Limitee":   "Limited",
	"1ere Edition":      "1st Edition",
	"Edition Illimitee": "Unlimited",
	"Illimite":          "Unlimited",
	"Limite":            "Limited",
}

// frenchRE finds a rarity run into the print run, "Ultra Rare 1ere edition".
var frenchRE = regexp.MustCompile(`(?i)( - [^-]*rare) (1ere edition)`)

// arts are the wordings the shops give an art of a Yu-Gi-Oh card, and the
// datastore's.
var arts = map[string]string{
	"LOB art":      "Version 1",
	"SDK art":      "Version 2",
	"SDDC art":     "Version 4",
	"original art": "Original Artwork",
}

// misprint is the datastore's word for the Yu-Gi-Oh cards printed wrong in
// numbers enough to be a printing of their own.
const misprint = "Unlimited Misprint"

// french are the words Carta Magica has for a rarity and a color.
var french = map[string]string{
	"Commun":                         "Common",
	"Commune":                        "Common",
	"Communes":                       "Common",
	"Mosaique Rare":                  "Mosaic Rare",
	"Or Rare":                        "Gold Rare",
	"Or rare":                        "Gold Rare",
	"Platine Rare":                   "Platinum Rare",
	"Super rare":                     "Super Rare",
	"Ultra rare":                     "Ultra Rare",
	"Rare de collection prismatique": "Prismatic Collector's Rare",
	"Vert":                           "Green",
	"vert":                           "Green",
	"Rouge":                          "Red",
	"Bleu":                           "Blue",
	"bleu":                           "Blue",
	"Violet":                         "Purple",
}

// spellings are what the shops of a game run into the dashes a name is parted
// at, and how the reader takes it.
var spellings = map[matcher.Game][]struct {
	re   *regexp.Regexp
	with string
}{
	matcher.GameRiftbound: {
		// "T1S 001/005"
		{regexp.MustCompile(`- T1S `), "- T1S"},
	},
	matcher.GameFleshAndBlood: {
		// "GEM Pack 3- Rainbow Foil"
		{regexp.MustCompile(`(GEM Pack \d)- `), "$1 - "},
	},
	matcher.GameOnePiece: {
		{regexp.MustCompile(`\[(Winner|Participant)\]`), "($1)"},
		// Behind a dash, a set's own parallel and manga print. In parentheses
		// an art is worded as the datastore has it
		{regexp.MustCompile(` - Alternate(?: Art)?( - Foil|$)`), " - Parallel$1"},
		{regexp.MustCompile(` - Parallel Art 2\b`), " - Alternate Art"},
		{regexp.MustCompile(` - Manga Art\b|( - OP02-013 - SR) - Parallel Art\b`), "$1 - Parallel Manga Alternate Art"},
		// The cards of the set with a manga print beside the alternate art
		{regexp.MustCompile(`\(Parallel?\)( - OP09-(?:004|051|093|118|119)\b)`), "(Manga)$1"},
		// "DON!! Card (Luffy) (Gold) - Don - Foil"
		{regexp.MustCompile(`^(DON!!.*) - Don\b`), "$1"},
	},
	matcher.GameMagic: {
		// "Abbey Matron [Version 2]"
		{regexp.MustCompile(`\[([^\[\]]*)\]`), "($1)"},
		// "Abrupt Decay (2468) Secret Lair - Foil"
		{regexp.MustCompile(`^([^(]+ \([^()]+\)) (Secret Lair|Store Championship|FNM|P\d\d)\b`), "$1 - $2"},
		// "Emblem - Tamiyo, the Moon Sage"
		{regexp.MustCompile(`^Emblem - ([^/]+?)( - Foil)?$`), "$1 Emblem$2"},
		// "Butcher of the Horde Foil - Prerelease Promo" and "Trap Essence
		// Foil (2014) - Foil - Prerelease Promo"
		{regexp.MustCompile(`(\w) Foil( \(\d{4}\))?(?: - Foil)? - Prerelease`), "$1$2 - Foil - Prerelease"},
		// "Vessel of the All-Consuming- Extended Art"
		{regexp.MustCompile(`(\w)- (Extended Art)\b`), "$1 - $2"},
		// "Anaba Shaman (Looking Left)"
		{regexp.MustCompile(`\(Looking (Left|Right)\)`), "(facing $1)"},
	},
	matcher.GamePokemon: {
		// "Pikachu #58/102", "Mew 8/18- Holo" and "Mew ex - SVP 053"
		{regexp.MustCompile(` #`), " "},
		{regexp.MustCompile(`(\d/\d+) ?- ?`), "$1 - "},
		{regexp.MustCompile(`- (MEP|SVP|SWSH) (\d{3})\b`), "- $1$2"},
		// "Charizard - 20/149 Cosmos Holo Promo"
		{regexp.MustCompile(`( - \d+/\d+) ([A-Z])`), "$1 - $2"},
		// "Alakazam [4] LV.X" and "Raikou ☆"
		{regexp.MustCompile(` \[4\]`), " E4"},
		{regexp.MustCompile(`☆`), "Star"},
		// The prints of an event, as the datastore has them
		{regexp.MustCompile(` Stamp Prerelease `), " Prerelease "},
		{regexp.MustCompile(`Regional Stamped Promo`), "Regional Championships"},
		{regexp.MustCompile(`20\d\d Nationals`), "National Championships"},
		{regexp.MustCompile(`Metal Promo Card`), "Metal Card"},
		// "Cracked Ice Holo Green Tornado Theme Deck Exclusive"
		{regexp.MustCompile(`(Cracked Ice Holo) .+ (Theme Deck Exclusive)`), "$1 $2"},
		{regexp.MustCompile(`Exlcusive`), "Exclusive"},
	},
	matcher.GameYuGiOh: {
		// "FET-EN035 -- Ultimate Rare" and "MGED-EN003 -Gold Rare"
		{regexp.MustCompile(`(-EN[A-Z]*\d+) ?-{1,2} ?`), "$1 - "},
		{regexp.MustCompile(` -Gold Rare`), " - Gold Rare"},
	},
}

// readListing takes a name apart at its dashes: "Dr. Facilier - Remarkable
// Gentleman - 39/204 - Rare - Cold Foil" and "Park Heights Pegasus -
// Extended Art - Foil".
func readListing(game matcher.Game, p product) listing {
	// "Moltres & Zapdos & Articuno Tag Team  GX"
	p.name = strings.Join(strings.Fields(p.name), " ")
	l := listing{edition: setNumberRE.ReplaceAllString(p.category, "")}
	said := p.name + " " + p.category
	if game == matcher.GameMagic {
		// Cards of the English boosters, which are in Japanese all the same
		said = altArtRE.ReplaceAllString(said, "")
	}
	if game == matcher.GameOnePiece {
		// A card, not a language
		said = strings.TrimPrefix(said, "Russian - ")
	}
	l.foreign = foreignRE.MatchString(said)
	if game == matcher.GamePokemon {
		l.foreign = l.foreign || asianRE.MatchString(p.category)
	}

	full := strings.TrimPrefix(p.name, ".")
	if game == matcher.GamePokemon || game == matcher.GameOnePiece {
		// Carta Magica has the name in French ahead of it all in English
		_, english, both := strings.Cut(full, " // ")
		if both && strings.Contains(english, " - ") {
			full = english
		}
	}
	for _, spelling := range spellings[game] {
		full = spelling.re.ReplaceAllString(full, spelling.with)
	}
	full = dashRE.ReplaceAllStringFunc(full, func(s string) string {
		m := dashRE.FindStringSubmatch(s)
		if numberRE.MatchString(m[2]) {
			return m[1] + " - " + m[2]
		}
		return s
	})
	if game == matcher.GameYuGiOh {
		// and the set again behind it, "1ere edition // Shadow of Infinity - SOI"
		full, _, l.french = strings.Cut(full, " // ")
		if l.french {
			full = frenchRE.ReplaceAllString(strings.ReplaceAll(full, " – ", " - "), "$1 - $2")
		}
		if !strings.Contains(full, " - ") {
			full = yugiohNumberRE.ReplaceAllString(full, "$1 - $3 - $2")
		}
	}
	parts := strings.Split(full, " - ")
	// The name runs to the number, or in Magic to the first dash
	end := 1
	if game != matcher.GameMagic {
		end = len(parts)
		for i, part := range parts {
			if i > 0 && numberRE.MatchString(strings.TrimSpace(bracketRE.ReplaceAllString(part, ""))) {
				end = i
				break
			}
		}
	}
	if game == matcher.GameOnePiece && insertRE.MatchString(parts[0]) {
		// It has no number for its name to run to
		end = 1
	}
	if game == matcher.GameLorcana {
		// "Aladdin - Heroic Outlaw - Enchanted - 211/204"
		for end > 1 && enchantedRE.MatchString(parts[end-1]) {
			end--
		}
	}
	l.name = strings.Join(parts[:end], " - ")
	deck := deckRE.FindStringSubmatch(l.name)
	if game == matcher.GameOnePiece && deck != nil {
		l.name, l.deck = deckRE.ReplaceAllString(l.name, ""), deck[1]
	}
	if game == matcher.GameFleshAndBlood {
		// No listing has a number
		l.name, end = parts[0], 1
		if strings.Contains(full, "(Marvel)") && !strings.Contains(l.name, "(Marvel)") {
			l.name += " (Marvel)"
			parts[1] = strings.TrimSuffix(parts[1], " (Marvel)")
		}
		m := fabNumberRE.FindStringSubmatch(l.name)
		if m != nil {
			l.name, l.number = m[1], strings.ToUpper(m[2])
		}
	}
	bare := bareNumberRE.FindStringSubmatch(parts[0])
	if game == matcher.GamePokemon && end == len(parts) && bare != nil {
		l.name, end = bare[1], 1
		l.addWord(bare[2])
		l.addWord(bare[3])
	}
	if game == matcher.GamePokemon {
		l.name = strings.Replace(l.name, " Tag Team GX", " GX", 1)
		l.name = megaRE.ReplaceAllString(l.name, "M $1 EX")
	}
	pitch := ""
	if game != matcher.GameMagic && end < len(parts) {
		number := strings.TrimPrefix(strings.TrimSpace(bracketRE.ReplaceAllString(parts[end], "")), "#")
		if numberRE.MatchString(number) {
			l.number = number
		}
	}
	for _, m := range bracketRE.FindAllStringSubmatch(l.name, -1) {
		if game == matcher.GameFleshAndBlood && (colorRE.MatchString(m[1]) || m[1] == "Marvel") {
			pitch += m[0]
			continue
		}
		l.addWord(m[1])
	}
	l.name = strings.TrimSpace(bracketRE.ReplaceAllString(l.name, "")) + pitch
	color := strings.LastIndex(l.name, " - ")
	if game == matcher.GameYuGiOh && color > 0 && colorRE.MatchString(cmp.Or(french[l.name[color+3:]], l.name[color+3:])) {
		l.addWord(l.name[color+3:])
		l.name = l.name[:color]
	}
	for _, part := range parts[end:] {
		for _, m := range bracketRE.FindAllStringSubmatch(part, -1) {
			l.addWord(m[1])
		}
		l.addWord(bracketRE.ReplaceAllString(part, ""))
	}
	if game == matcher.GamePokemon {
		l.name = strings.TrimSuffix(l.name, " JUMBO OVERSIZED")
	}
	l.name = cmp.Or(misspelt[game][l.name], l.name)
	if game == matcher.GameGundam {
		l.readParallel()
	}
	misprinted := slices.Index(l.words, "Misprint")
	if game == matcher.GameYuGiOh && misprinted >= 0 {
		// The datastore holds some as printings; any other game's is one copy
		l.words[misprinted] = misprint
	}
	if game == matcher.GameFleshAndBlood {
		l.readRun(parts[1:])
	}
	if game == matcher.GamePokemon && l.finish == "1st Edition" && slices.ContainsFunc(l.words, func(word string) bool { return word == "Secret Rare" || pokemonFinish(word) == "Holofoil" }) {
		l.finish = "1st Edition Holofoil"
	}
	if game == matcher.GamePokemon && basicEnergyRE.MatchString(l.name) {
		// A set numbers its own energies without
		l.number = strings.TrimPrefix(l.number, "SVE")
	}
	if game == matcher.GamePokemon && l.finish == "" {
		for _, word := range l.words {
			l.finish = cmp.Or(pokemonFinish(word), l.finish)
			if l.finish == "" && word == "Shadowless Edition" {
				l.finish = "Unlimited"
			}
			// The decks have their holos plain
			if l.finish == "" && word == "Theme Deck Exclusive" {
				l.finish = "Nonfoil"
			}
		}
	}
	return l
}

// gundamRarities are those of the plain cards.
var gundamRarities = []string{"Common", "Uncommon", "Rare", "Legend Rare"}

// readParallel leaves a Gundam parallel its own rarity, "LR+", where the shop
// gives the plain card's as well: "(LR+) - ST03-006 - Legend Rare - Holo".
func (l *listing) readParallel() {
	if slices.Contains(l.words, "Holo") {
		l.finish = "Holofoil"
	}
	if l.parallel() != "" {
		l.words = slices.DeleteFunc(l.words, func(word string) bool {
			return word == "Holo" || slices.Contains(gundamRarities, word)
		})
	}
}

// parallel is the rarity of a Gundam parallel, empty for a plain card.
func (l listing) parallel() string {
	i := slices.IndexFunc(l.words, parallelRE.MatchString)
	if i < 0 {
		return ""
	}
	return l.words[i]
}

// readRun joins a Flesh and Blood print run and foil into the finish the
// datastore has for both: "Unlimited Edition Rainbow Foil", or "Normal" foil.
func (l *listing) readRun(parts []string) {
	run, foil := "", ""
	for _, part := range parts {
		part = strings.TrimSpace(bracketRE.ReplaceAllString(part, ""))
		switch part {
		case "1st Edition", "Unlimited Edition":
			run = part
		case "Rainbow Foil", "Cold Foil", "Gold Foil":
			foil = part
		}
	}
	l.words = slices.DeleteFunc(l.words, func(word string) bool { return word == foil })
	if run != "" {
		foil = cmp.Or(foil, "Normal")
	}
	l.finish = strings.TrimSpace(run + " " + foil)
}

func (l *listing) addWord(word string) {
	word = strings.TrimSpace(word)
	if l.french {
		word = cmp.Or(french[word], word)
	}
	word = cmp.Or(arts[word], word)
	if word == "Foil-Etched" {
		word = "Foil Etched"
	}
	finish, found := finishes[word]
	switch {
	case word == "" || copyRE.MatchString(word):
	case found:
		l.finish = finish
	case l.number == "" && numberRE.MatchString(word):
		l.number = word
	case word == l.number || word == l.edition:
	default:
		l.signed = l.signed || word == "Signed" || word == "Autographed"
		l.words = append(l.words, word)
	}
}

// grades are the conditions the shops word in ways of their own.
var grades = map[string]mtgban.Condition{
	"M/NM":            mtgban.NM,
	"Slight Play":     mtgban.SP,
	"Moderately Play": mtgban.MP,
	"Heavy Played":    mtgban.HP,

	// Priced as the near mint copies beside it
	"Overstock": mtgban.NM,
	// No grade is given, which reads as near mint
	"Any": mtgban.NM,
	"New": mtgban.NM,

	// Amazing MTG sells what it has not graded for what it asks for a lightly
	// played copy, and at times names nothing but the branch
	"Ungraded":    mtgban.SP,
	"Casa Grande": mtgban.SP,
	"Chandler":    mtgban.SP,
	"Gilbert":     mtgban.SP,
	"Glendale":    mtgban.SP,
	"Tucson":      mtgban.SP,
}

// notCards are the variants that are no loose card, or one priced for more
// than its condition.
var notCards = []string{"", "Brand New", "Sealed", "Graded"}

// inStoreRe matches a variant sold over the counter alone.
var inStoreRe = regexp.MustCompile(`(?i)\bin[- ]store\b`)

// branchRE is the branch holding a copy: "Light Play: Tucson", "NM - Boars Hat
// Direct", "NM St-Romuald".
var branchRE = regexp.MustCompile(`^(?:(.+?)(?:: | - ).*|(NM|LP|MP|HP|DMG) .*)$`)

// readVariant is the condition of a variant, and whether it is in English. One
// sold over the counter alone, sealed, graded or signed is unsupported.
func readVariant(description string) (mtgban.Condition, bool, error) {
	grade, language, _ := strings.Cut(description, ", ")
	if grade == "English" {
		grade, language = language, grade
	}
	if slices.Contains(notCards, grade) || inStoreRe.MatchString(description) ||
		strings.Contains(description, "Signed") || strings.Contains(description, "Stamped") {
		return "", false, matcher.ErrUnsupported
	}
	english := language == "" || strings.HasPrefix(language, "English")
	m := branchRE.FindStringSubmatch(grade)
	if m != nil {
		grade = m[1] + m[2]
	}
	cond, found := grades[grade]
	if found {
		return cond, english, nil
	}
	cond, err := mtgban.ParseCondition(grade)
	return cond, english, err
}

// match finds the printing of a listing.
func match(b *matcher.Backend, l listing) (string, error) {
	// The price of a graded or misprinted copy is not the card's
	if goodsRE.MatchString(l.edition) || slices.ContainsFunc(strings.Split(l.name, " - "), oneOffRE.MatchString) || slices.ContainsFunc(l.words, oneOffRE.MatchString) {
		return "", matcher.ErrUnsupported
	}
	if b.Game == matcher.GameMagic {
		return matchMagic(b, l)
	}
	return matchGame(b, l)
}

// matchGame leaves a listing of any game but Magic to the matcher, settles
// what it finds several of and checks what it lands on.
func matchGame(b *matcher.Backend, l listing) (string, error) {
	don := insertRE.MatchString(l.name)
	if don {
		// It has none of its own, "DON!! Card (Luffy) (Gold) - OP15"
		l.name, l.number = "DON!! Card", ""
	}
	if b.Game == matcher.GameLorcana && !strings.Contains(l.name, " - ") {
		// "Elsa - 6/P3 - The Fifth Spirit"
		for _, word := range l.words {
			_, err := b.SearchEquals(l.name + " - " + word)
			if err == nil {
				l.name += " - " + word
				break
			}
		}
	}
	named := []string{setNamed(b.Game, l.edition)}
	switch b.Game {
	case matcher.GamePokemon:
		cardID, academy := battleAcademy(b, l)
		if academy && cardID == "" {
			return "", fmt.Errorf("no place %s in the deck", l.number)
		}
		if academy {
			return cardID, nil
		}
		named = pokemonEditions(l)
	case matcher.GameYuGiOh:
		if l.french {
			// The number is the English card's, and so is its name
			_, err := b.SearchEquals(l.name)
			name := nameNumbered(b, named[0], l.number)
			if err != nil || strings.HasPrefix(name, l.name) {
				l.name = cmp.Or(name, l.name)
			}
		}
		// A number of the worldwide print, "SRL-EN029", under the first's name
		worldwide := b.Sets[strings.Split(l.number, "-")[0]+"-EN"]
		if worldwide != nil && strings.Contains(l.number, "-EN") {
			named = append(named, worldwide.Name)
		}
	case matcher.GameFleshAndBlood:
		pack := gemPackRE.FindString(strings.Join(l.words, " "))
		if pack != "" {
			named, l.words = []string{pack}, nil
		}
		set := setNumbered(b, l)
		if set != "" {
			named = []string{set}
		}
	case matcher.GameOnePiece:
		event := eventNumberRE.FindString(l.number)
		switch {
		case l.deck != "" && b.Sets["ST-"+l.deck] != nil:
			named = []string{b.Sets["ST-"+l.deck].Name}
		case strings.Contains(l.edition, "Prerelease") && event != "":
			for _, suffix := range []string{"-PRE", "-RE", "-ANN"} {
				if b.Sets[event+suffix] != nil {
					named = []string{b.Sets[event+suffix].Name}
				}
			}
		}
		for _, word := range l.words {
			m := releaseRE.FindStringSubmatch(word)
			if m != nil {
				named = []string{m[1] + " Release Event Cards"}
			}
			// The stamped print of a starter deck, "ST01-002"
			m = starterNumberRE.FindStringSubmatch(l.number)
			if strings.Contains(word, "Super Pre-Release Stamp") && m != nil {
				stamped := b.Sets["ST-"+m[1]+"-PRE"]
				if stamped == nil {
					return "", fmt.Errorf("no stamped print of %s", l.number)
				}
				named = []string{stamped.Name}
			}
			set := anniversaries[strings.TrimSuffix(word, " Anniversary Tournament Cards")]
			if set != "" {
				named = []string{set}
			}
		}
	}

	if b.Game == matcher.GameRiftbound && strings.HasSuffix(l.number, "/024") {
		named = []string{"Proving Grounds"}
	}
	if b.Game == matcher.GameLorcana && questRE.MatchString(l.number) {
		named = append(named, "Illumineer's Quest: Deep Trouble")
	}
	// The runes given away have a letter of their own in the set, "R02b"
	short, _, _ := strings.Cut(l.number, "/")
	lettered := short != "" && short[len(short)-1] >= 'a'
	if b.Game == matcher.GameRiftbound && !lettered && (slices.Contains(l.words, "Promo") || strings.Contains(l.edition, "Promo")) {
		named = []string{"Riftbound Organized Play Promotional Cards", "Riftbound Promotional Cards", "Riftbound Judge Promotional Cards"}
	}
	if b.Game == matcher.GameYuGiOh && l.reprint() {
		named = reprints(b, l)
		if named == nil {
			return "", fmt.Errorf("no such reprint of %s", l.number)
		}
	}

	var failed error
	tried := named
	if l.number == "" && b.Game != matcher.GameFleshAndBlood && !don {
		failed = fmt.Errorf("no number in %q", l.name)
		tried = nil
	}
	for _, edition := range tried {
		cardID, err := matchIn(b, l, edition)
		if err == nil {
			return cardID, nil
		}
		failed = cmp.Or(failed, err)
	}
	if b.Game == matcher.GameLorcana && l.number == "" && strings.HasSuffix(l.edition, " Promos") {
		l.number = onlyNumber(b, named[0], l.name)
	}
	for _, edition := range named {
		held, found := l.heldIn(b, edition)
		if !found {
			continue
		}
		cardID, err := matchIn(b, held, edition)
		if err != nil {
			continue
		}
		// The matcher may take another print of the name than the one held
		co, err := b.GetUUID(cardID)
		if err != nil || b.Game == matcher.GamePokemon && l.number == "" && !l.numberless(b, co.Card) {
			continue
		}
		return cardID, nil
	}
	if b.Game == matcher.GameYuGiOh && slices.Contains(l.words, misprint) {
		// One the datastore does not hold is a copy priced for its fault
		return "", matcher.ErrUnsupported
	}
	return "", failed
}

// onlyNumber is the number of a card its set has under one alone.
func onlyNumber(b *matcher.Backend, edition, name string) string {
	number := ""
	set, _ := b.GetSetByName(edition)
	if set == nil {
		return ""
	}
	for _, card := range set.Cards {
		if !strings.HasPrefix(slug(name), slug(card.Name)) {
			continue
		}
		if number != "" && number != card.Number {
			return ""
		}
		number = card.Number
	}
	return number
}

// heldIn spells a listing the way the set it is shelved under has it: the one
// card there whose name its own holds and whose number, or where it gives none
// whose rarity, it has.
func (l listing) heldIn(b *matcher.Backend, edition string) (listing, bool) {
	set, err := b.GetSetByName(edition)
	if err != nil {
		return l, false
	}
	said := slug(l.name + strings.Join(l.words, ""))
	var held matcher.Card
	tied := false
	for _, card := range set.Cards {
		name := slug(card.Name)
		if !strings.Contains(said, name) || len(name) < len(slug(held.Name)) {
			continue
		}
		if l.number != "" && !sameNumber(card.Number, l.number) {
			continue
		}
		if l.number == "" && b.Game == matcher.GamePokemon {
			first, _, _ := strings.Cut(l.name, " - ")
			if name != slug(first) || !l.numberless(b, card) {
				continue
			}
		} else if l.number == "" && !strings.Contains(said, slug(b.RarityLabel(card.Rarity))) && !l.saysPromo(&matcher.CardObject{Card: card}) {
			continue
		}
		// Two of the longest name held are a tie, which a longer one breaks
		asLong := len(name) == len(slug(held.Name))
		if asLong && !sameNumber(card.Number, held.Number) {
			tied = true
			continue
		}
		tied = tied && asLong
		held = card
	}
	if held.Name == "" || tied {
		return l, false
	}
	// What the name ran on into is wording
	_, rest, _ := strings.Cut(l.name, " - ")
	l.words = slices.Clone(l.words)
	for _, part := range strings.Split(rest, " - ") {
		if strings.Contains(slug(held.Name), slug(part)) {
			continue
		}
		l.addWord(part)
		if b.Game == matcher.GamePokemon {
			l.finish = cmp.Or(l.finish, pokemonFinish(part))
		}
	}
	l.name = held.Name
	l.number = held.Number
	if strings.HasPrefix(held.Number, "DA-") {
		// The matcher reads no such number, and the set has one of a name
		l.number = ""
	}
	return l, true
}

// matchIn finds the printing of a listing in one of the sets it can be of.
func matchIn(b *matcher.Backend, l listing, edition string) (string, error) {
	in := matcher.InputCard{
		Name:      l.name,
		Edition:   edition,
		Variation: l.number + " " + strings.Join(l.words, " "),
		Foil:      matcher.IsFoilFinish(matcher.FinishSlug(l.finish)),
	}
	// A bare foil is any the card is sold in
	if l.finish != "Foil" {
		in.Finish = l.finish
	}
	cardID, err := b.Match(&in)
	var aliasing *matcher.AliasingError
	if errors.As(err, &aliasing) {
		held := settleGame(b, l, edition, aliasing.Probe())
		if len(held) == 1 {
			cardID, err = held[0].UUID, nil
		}
	}
	if err != nil {
		return "", err
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	// A promo has the number of the card it reprints
	set, _ := b.GetSetByName(edition)
	told := b.Game == matcher.GamePokemon || b.Game == matcher.GameFleshAndBlood || edition != setNamed(b.Game, l.edition)
	elsewhere := told && set != nil && set.Code != co.SetCode || b.Game == matcher.GameFleshAndBlood && set == nil
	landed := b.Sets[co.SetCode].Name
	switch {
	case b.Game == matcher.GameFleshAndBlood && strings.HasSuffix(l.edition, " Promos"):
		// The shelf takes in the cards of several products, told by the number
		elsewhere = l.number == "" && !fabPromos(landed) || edition != setNamed(b.Game, l.edition) && set != nil && set.Code != co.SetCode
	case b.Game == matcher.GameOnePiece && strings.Contains(l.edition, "Promo") && len(co.PromoTypes) == 0 && boosterRE.MatchString(co.SetCode):
		// A promo of no wording, and the card it reprints
		elsewhere = true
	case b.Game == matcher.GameOnePiece && strings.Contains(l.edition, "Prerelease"):
		elsewhere = elsewhere || !strings.Contains(landed, "Release") && co.SetCode != "OP-PR"
	}
	if b.Game == matcher.GameFleshAndBlood && strings.EqualFold(l.number, co.Number) {
		// A number there is of one set
		elsewhere = false
	}
	if b.Game == matcher.GameFleshAndBlood && strings.HasSuffix(l.name, "(Marvel)") && !co.HasPromoType("marvel") && !strings.Contains(co.Name, "Marvel") {
		elsewhere = true
	}
	misprinted := slices.ContainsFunc(co.PromoTypes, func(mark string) bool { return strings.Contains(mark, "misprint") })
	if b.Game == matcher.GameYuGiOh && misprinted != slices.Contains(l.words, misprint) {
		elsewhere = true
	}
	if elsewhere || !l.agrees(b, co) {
		return "", fmt.Errorf("%w: %q %q on %s", errElsewhere, l.words, l.finish, co)
	}
	if b.Game == matcher.GameYuGiOh {
		return marked(b, l, co)
	}
	return cardID, nil
}

// starterNumberRE finds the starter deck of a One Piece number.
var starterNumberRE = regexp.MustCompile(`^ST(\d\d)-`)

// questRE matches the numbers past Ursula's Return's own, of its boxed quest.
var questRE = regexp.MustCompile(`^22[345]/204$`)

// productWordRE finds the wording of a card given out with something.
var productWordRE = regexp.MustCompile(`\b(?:Pack|Collection|Event|Set|Tournament|Promo)\b`)

// saysPromo reports whether a listing words every mark of a printing that has
// some, "Mini Case Set Vol. 3 Ryuda Artwork".
func (l listing) saysPromo(co *matcher.CardObject) bool {
	said := slug(strings.Join(l.words, " "))
	marks := slices.DeleteFunc(slices.Clone(co.PromoTypes), func(mark string) bool { return strings.Contains(said, mark) })
	if len(co.PromoTypes) == 0 || len(marks) == len(co.PromoTypes) && len(l.words) == 0 {
		return false
	}
	joined := strings.Join(co.PromoTypes, "")
	return len(marks) == 0 || slices.ContainsFunc(l.words, func(word string) bool {
		return !slices.ContainsFunc(words(word), func(w string) bool { return !strings.Contains(joined, w) }) && len(words(word)) > 2
	})
}

// nameNumbered is the name of the Yu-Gi-Oh card with a number, in the set of
// its shelf or else in any: the number has the code of its set in it.
func nameNumbered(b *matcher.Backend, edition, number string) string {
	if number == "" {
		return ""
	}
	codes := b.AllSets
	set, err := b.GetSetByName(edition)
	if err == nil && slices.ContainsFunc(set.Cards, func(card matcher.Card) bool { return card.Number == number }) {
		codes = []string{set.Code}
	}
	name := ""
	for _, code := range codes {
		for _, card := range b.Sets[code].Cards {
			if card.Number != number || card.Name == name {
				continue
			}
			if name != "" {
				return ""
			}
			name = card.Name
		}
	}
	return name
}

// setNumbered is the set holding the Flesh and Blood card a listing numbers:
// the numbers are of one set.
func setNumbered(b *matcher.Backend, l listing) string {
	if l.number == "" {
		return ""
	}
	for _, code := range b.AllSets {
		for _, card := range b.Sets[code].Cards {
			if card.Number == l.number && slug(card.Name) == slug(l.name) {
				return b.Sets[code].Name
			}
		}
	}
	return ""
}

// gemPackRE finds the giveaway pack a Flesh and Blood wording names.
var gemPackRE = regexp.MustCompile(`GEM Pack \d`)

// eventNumberRE finds the booster set of one.
var eventNumberRE = regexp.MustCompile(`^OP\d\d`)

// boosterRE matches the codes of the One Piece booster sets, not those of their
// events, "OP16-RE".
var boosterRE = regexp.MustCompile(`^(?:OP|EB)\d\d(?:-EB\d\d)?$`)

// fabPromos reports whether a Flesh and Blood set is of nothing but promos.
func fabPromos(set string) bool {
	return strings.HasPrefix(set, "GEM Pack") || strings.Contains(set, "Promo") || strings.Contains(set, "Blitz Deck")
}

// reprintRE finds the year of a Yu-Gi-Oh set's later print, "2020 Date
// Reprint" or "Unlimited 25th Anniversary Edition", which has the numbers of
// the first.
var reprintRE = regexp.MustCompile(`\b(20\d\d) (?:Date )?Reprint\b|\b(25th Anniversary) Edition\b`)

func (l listing) reprint() bool {
	return slices.ContainsFunc(l.words, reprintRE.MatchString)
}

// reprints are the sets of the print a listing names holding its number.
func reprints(b *matcher.Backend, l listing) []string {
	run := reprintRE.FindStringSubmatch(strings.Join(l.words, " "))
	var named []string
	for _, code := range b.AllSets {
		set := b.Sets[code]
		m := reprintRE.FindStringSubmatch(set.Name)
		if m != nil && m[2] == run[2] && (m[1] == run[1] || strings.HasPrefix(set.ReleaseDate, run[1])) && slices.ContainsFunc(set.Cards, func(card matcher.Card) bool { return card.Number == l.number }) {
			named = append(named, set.Name)
		}
	}
	return named
}

// marked trades a printing for the one of its number having the mark a
// listing words, "Emblazoned Alternate Art": the matcher settles on the rarity
// first, which the shops give of the plain card.
func marked(b *matcher.Backend, l listing, co *matcher.CardObject) (string, error) {
	var fits []*matcher.CardObject
	for _, card := range b.Sets[co.SetCode].Cards {
		if card.Number != co.Number || card.Name != co.Name {
			continue
		}
		cardID, err := b.MatchID(card.UUID)
		if err != nil {
			continue
		}
		other, err := b.GetUUID(cardID)
		if err == nil && other.Finish == co.Finish && slices.ContainsFunc(l.words, func(word string) bool { return other.HasPromoType(slug(word)) }) {
			fits = append(fits, other)
		}
	}
	if slices.ContainsFunc(l.words, func(word string) bool {
		return word != "" && word != b.RarityLabel(co.Rarity) && strings.HasPrefix(slug(b.RarityLabel(co.Rarity)), slug(word))
	}) {
		// "Emblazoned", of an Emblazoned Secret Rare
		fits = nil
	}
	if len(fits) == 0 || slices.ContainsFunc(fits, func(other *matcher.CardObject) bool { return other.UUID == co.UUID }) {
		return co.UUID, nil
	}
	if len(fits) == 1 {
		return fits[0].UUID, nil
	}
	return "", fmt.Errorf("%w: %s and %s", errAmbiguous, fits[0], fits[1])
}

// settleGame narrows the printings the matcher could not tell apart to those
// that agree with the listing, then to its set and rarity. A later print run
// is one only where the listing says so.
func settleGame(b *matcher.Backend, l listing, edition string, cardIDs []string) []*matcher.CardObject {
	var held []*matcher.CardObject
	for _, cardID := range cardIDs {
		co, err := b.GetUUID(cardID)
		if err == nil && l.agrees(b, co) {
			held = append(held, co)
		}
	}
	held = keep(held, func(co *matcher.CardObject) bool {
		name := setName(b, co)
		return !slices.ContainsFunc([]string{"Reprint", "25th Anniversary"}, func(run string) bool {
			return strings.Contains(name, run) && !strings.Contains(l.edition, run)
		})
	})
	if b.Game == matcher.GameFleshAndBlood && strings.HasSuffix(l.edition, " Promos") {
		held = slices.DeleteFunc(held, func(co *matcher.CardObject) bool { return !fabPromos(setName(b, co)) })
	}
	if b.Game == matcher.GameOnePiece {
		held = keep(held, func(co *matcher.CardObject) bool { return l.saysPromo(co) })
		if strings.Contains(l.edition, "Starter") && !slices.ContainsFunc(l.words, productWordRE.MatchString) {
			held = keep(held, func(co *matcher.CardObject) bool { return strings.HasPrefix(co.SetCode, "ST-") })
		}
	}
	set, _ := b.GetSetByName(edition)
	if set != nil {
		held = keep(held, func(co *matcher.CardObject) bool { return co.SetCode == set.Code })
	}
	return keep(held, func(co *matcher.CardObject) bool { return slices.Contains(l.words, b.RarityLabel(co.Rarity)) })
}

// agrees reports whether a printing has the number and finish of a listing,
// which the matcher passes over where the set has no such card.
func (l listing) agrees(b *matcher.Backend, co *matcher.CardObject) bool {
	if l.number != "" && !sameNumber(co.Number, l.number) || b.Game == matcher.GamePokemon && !l.stamped(b, co) {
		return false
	}
	if b.Game == matcher.GameGundam {
		parallel := l.parallel()
		if (parallel != "") != strings.HasSuffix(co.Rarity, "+") || parallel != "" && !strings.EqualFold(parallel, co.Rarity) {
			return false
		}
	}
	said := matcher.FinishSlug(l.finish)
	first := strings.HasPrefix(co.Finish, "1stedition")
	switch {
	case said == "1steditionholofoil":
		return co.Finish == said
	case said == "1stedition":
		return first
	case said == "limited":
		// The datastore calls some promos of one run unlimited
		return co.Finish == said || !first && !severalFinishes(b, co)
	case strings.HasPrefix(said, "unlimited"):
		return !first && (co.Finish != "limited" || !severalFinishes(b, co))
	case said != "" && matcher.IsFoilFinish(said) != matcher.IsFoilFinish(co.Finish):
		return false
	}
	// A card of one foil has it called either
	_, sold := co.FoilUUIDs["reverseholofoil"]
	reverse := co.Finish == "reverseholofoil"
	return reverse == (said == "reverseholofoil") || !reverse && !sold || !severalFinishes(b, co)
}

// severalFinishes reports whether a printing is sold in another finish too.
func severalFinishes(b *matcher.Backend, co *matcher.CardObject) bool {
	for _, foil := range []bool{false, true} {
		cardID, err := b.MatchID(co.UUID, foil)
		if err == nil && cardID != co.UUID {
			return true
		}
	}
	for _, cardID := range co.FoilUUIDs {
		if cardID != co.UUID {
			return true
		}
	}
	return false
}

// releaseRE finds the set of a One Piece release event, "Wings of the Captain
// Pre-release Promo".
var releaseRE = regexp.MustCompile(`^(.+) Pre-release Promo$`)

// anniversaries are the sets of the cards given out at a One Piece
// anniversary tournament.
var anniversaries = map[string]string{
	"1st": "Awakening of the New Era Release Event Cards (1st Anniversary Tournament)",
	"2nd": "Emperors in the New World Release Event Cards (2nd Anniversary Tournament)",
	"3rd": "Carrying On His Will Release Event Cards (3rd Anniversary Tournament)",
}

// insertRE finds what comes in a pack and is no card.
var insertRE = regexp.MustCompile(`^(?i:DON!!)|^Your Turn \+1000`)

// misspelt are the names CrystalCommerce's own catalog has wrong, which every
// shop lists by, and the card's.
var misspelt = map[matcher.Game]map[string]string{
	matcher.GamePokemon: {
		"Palkia & Dialgia LEGEND":      "Palkia & Dialga Legend",
		"Rotom Dex Pok Finder Mode":    "Rotom Dex Poke Finder Mode",
		"Unit Energy GFW":              "Unit Energy GRW",
		"Barbacle":                     "Barbaracle",
		"Basic Dark Energy":            "Basic Darkness Energy",
		"Blend Energy GRPD":            "Blend Energy GFPD",
		"Delta Species Rainbow Energy": "Delta Rainbow Energy",
		"Giovanni's Nidoran♀":          "Giovanni's Nidoran F",
		"Giovanni's Nidoran♂":          "Giovanni's Nidoran M",
		"Letter of Encuragement":       "Letter of Encouragement",
		"Powerful Colorless Energy":    "Powerful C Energy",
		"Rapid Strike Scroll of Skies": "Rapid Strike Scroll of the Skies",
	},
	matcher.GameRiftbound: {
		"Bushwack":             "Bushwhack",
		"Mischevious Marai":    "Mischievous Marai",
		"Shadowcloaked Lurker": "Shadowblade Lurker",
	},
	matcher.GameYuGiOh: {
		"Dark Magician A":  "Dark Magician",
		"Fissue":           "Fissure",
		"Minefielddriller": "Minefieldriller",
	},
	matcher.GameLorcana: {
		"Magic Carpet - The Flying Rug":   "Magic Carpet - Flying Rug",
		"Little John - Robin's Companion": "Little John - Robin's Pal",
	},
	matcher.GameOnePiece: {
		"Mr. 2 Bon Clay":            "Mr.2.Bon.Kurei",
		"I Can Smell the Adventure": "I Smell Adventure Ahead!",
		"ShanksShanks":              "Shanks",
	},
	matcher.GameFleshAndBlood: {
		"Backup Protocol (Blue)":                "Backup Protocol: BLU",
		"Backup Protocol (Yellow)":              "Backup Protocol: YEL",
		"Backup Protocol (Red)":                 "Backup Protocol: RED",
		"Arakni, 5L!p3d 7hRu 73h cR4X":          "Arakni, 5L!p3d 7hRu 7h3 cR4X",
		"Arakni, 5L!p3d 7hRu 73h cR4X (Marvel)": "Arakni, 5L!p3d 7hRu 7h3 cR4X (Marvel)",
		"Kayo, Berseker Runt":                   "Kayo, Berserker Runt",
		"Rugged Roiler":                         "Rugged Roller",
		"Florian, Rotwood Harbringer":           "Florian, Rotwood Harbinger",
		"Florian, Rotwood Harbringer (Marvel)":  "Florian, Rotwood Harbinger (Marvel)",
		"Chain Brutality (Red)":                 "Chain of Brutality (Red)",
		"Olympia, Prize Fighter":                "Olympia, Prized Fighter",
	},
}

// editions are the names the shops give a set the datastore calls otherwise.
var editions = map[matcher.Game]map[string]string{
	matcher.GameMagic: {
		"Rise of Eldrazi":                                          "Rise of the Eldrazi",
		"Duel of the Planeswalker":                                 "Duels of the Planeswalkers",
		"Planechase (2012)":                                        "Planechase 2012",
		"Commander: Fallout":                                       "Fallout",
		"Commander: The Lord of the Rings (2023)":                  "Tales of Middle-earth Commander",
		"Commander: The Lord of the Rings Alternate Frame (2023)":  "Tales of Middle-earth Commander",
		"Commander: Universes Beyond: Doctor Who (2023)":           "Doctor Who",
		"Commander: Universes Beyond: Doctor Who Alt Frame (2023)": "Doctor Who",
		"Commander: Universes Beyond: Fallout (2024)":              "Fallout",
		"Commander: Universes Beyond: Fallout Alt Frame (2024)":    "Fallout",
		"Coldsnap Theme Deck":                                      "Coldsnap Theme Decks",
		"Coldsnap Theme Reprints [2006]":                           "Coldsnap Theme Decks",
		"Commander Anthologies":                                    "Commander Anthology",
		"Commander Anthologies 2":                                  "Commander Anthology Volume II",
		"Marvel Eternal-Legal (2025)":                              "Marvel's Spider-Man Eternal",
		"Pioneer Challenger Deck 2021":                             "Pioneer Challenger Decks 2021",
		"Pioneer Challenger Deck 2022":                             "Pioneer Challenger Decks 2022",
		"Portal 2 - Second Age [1998]":                             "Portal Second Age",
		"Ravnica Allegience":                                       "Ravnica Allegiance",
		"The Lord of the Rings (2023)":                             "The Lord of the Rings: Tales of Middle-earth",
		"The Lord of the Rings Alt Frame (2023)":                   "The Lord of the Rings: Tales of Middle-earth",
		"Throne of Eldraine Brawl Exclusives":                      "Throne of Eldraine",
		"JSS Promos":                                               "Junior Super Series",
		"Guru Land Promos":                                         "Guru",
		"Ikoria Alternate Art Variants":                            "Ikoria: Lair of Behemoths",
		"Ikoria Collector Pack Exclusives":                         "Ikoria: Lair of Behemoths",
		"Zendikar Rising Group":                                    "Zendikar Rising",
		"Adventure in the Forgotten Realms":                        "Adventures in the Forgotten Realms",
		"Archenemy: Duskmourn":                                     "Duskmourn: House of Horror Commander",
		"Duskmourn Archenemy":                                      "Duskmourn: House of Horror Commander",
		"Avatar: the Last Airbender: Eternal-Legal":                "Avatar: The Last Airbender Eternal",
		"Pioneer Challenge Decks 2021":                             "Pioneer Challenger Decks 2021",
		"2021 Pioneer Challenge Decks":                             "Pioneer Challenger Decks 2021",
		"Planes":                                                   "Planechase Planes",
		"Innistrad: Crimson Vow: Dracula Series":                   "Innistrad: Crimson Vow",
		"Unsantionned":                                             "Unsanctioned",
		"3rd Edition (Revised)":                                    "Revised Edition",
		"Revised (3rd) Edition":                                    "Revised Edition",
		"Unlimited (2nd) Edition":                                  "Unlimited Edition",
		"4th Edition (Alternate Edition)":                          "Alternate Fourth Edition",
		"Alt 4th Edition":                                          "Alternate Fourth Edition",
		"Collector Edition - Domestic":                             "Collectors' Edition",
		"Collector's Edition: International":                       "Intl. Collectors' Edition",
		"Collector's Edition: International Edition":               "Intl. Collectors' Edition",
		"4th edition - FBB":                                        "Fourth Edition Foreign Black Border",
		"Foreign Black Border Revised":                             "Foreign Black Border",
		"Renaissance Français":                                     "Renaissance",
		"Magic 2019":                                               "Core Set 2019",
		"Magic 2020":                                               "Core Set 2020",
		"Magic 2021":                                               "Core Set 2021",
		"Magic Game Night 2018":                                    "Game Night",
		"Game Night 2":                                             "Game Night 2019",
		"MTG Game Night: Free-for-All":                             "Game Night: Free-for-All",
		"Battle for Zendikar Expedition Lands":                     "Zendikar Expeditions",
		"Zendikar Expedition Lands":                                "Zendikar Expeditions",
		"Expedition - Zendikar Rising":                             "Zendikar Rising Expeditions",
		"Masterpiece Series: Amonkhet and Hour of Devastation":     "Amonkhet Invocations",
		"Masterpiece Series: Kaladesh & Aether Revolt":             "Kaladesh Inventions",
		"Ultimate Master Box Toppers":                              "Ultimate Box Topper",
		"Ultimate Masters Box Toppers":                             "Ultimate Box Topper",
		"Commander Doctor Who":                                     "Doctor Who",
		"Commander: Doctor Who":                                    "Doctor Who",
		"Doctor Who Planes":                                        "Doctor Who",
		"Planechase: Doctor Who":                                   "Doctor Who",
		"Planechase: Universes Beyond: Doctor Who":                 "Doctor Who",
		"Dr. Who":                              "Doctor Who",
		"Commander Fallout":                    "Fallout",
		"Universe Beyond: Fallout":             "Fallout",
		"Universe Beyond: Assassin's Creed":    "Assassin's Creed",
		"Universe Beyond: Final Fantasy":       "Final Fantasy",
		"Universe Beyond: Marvel's Spider-man": "Marvel's Spider-Man",
		"Marvel Spider-Man":                    "Marvel's Spider-Man",
		"Universe Beyond: The Lord of the Rings: Tales of Middle Earth": "The Lord of the Rings: Tales of Middle-earth",
		"Universes Beyond - Warhammer 40,000":                           "Warhammer 40,000 Commander",
		"Universes Beyond: Warhammer 40,000":                            "Warhammer 40,000 Commander",
		"Commander: Universe Beyond: 40,000":                            "Warhammer 40,000 Commander",
		"Commander: The Hobbit":                                         "The Hobbit Eternal",
		"Commander: Lord of the Ring":                                   "Tales of Middle-earth Commander",
		"Commander Lord of the Rings":                                   "Tales of Middle-earth Commander",
		"Commander: The Lord of the Rings: Tales of Middle Earth":       "Tales of Middle-earth Commander",
		"Lord of the Rings Tales of Middle-Earth":                       "The Lord of the Rings: Tales of Middle-earth",
		"Lord of the Rings: Tales of Middle-earth":                      "The Lord of the Rings: Tales of Middle-earth",
		"Commander Modern Horizon 3":                                    "Modern Horizons 3 Commander",
		"Commander : Brother's War":                                     "The Brothers' War Commander",
		"Commander: Foundation":                                         "Foundations Commander",
		"Commander: Commander Legends":                                  "Commander Legends",
		"Commander: Innistrad - Crimson Vow":                            "Crimson Vow Commander",
		"Commander: Innistrad - Midnight Hunt":                          "Midnight Hunt Commander",
		"Commander: Kamigawa - Neon Dynasty":                            "Neon Dynasty Commander",
		"Commander: Mystery Booster Edition":                            "Mystery Booster Commander Edition",
		"Commander: Ravnica - Murders at Karlov Manor":                  "Murders at Karlov Manor Commander",
		"Commander: Tarkir - Dragonstorm":                               "Tarkir: Dragonstorm Commander",
		"Commander Anthology Vol 1":                                     "Commander Anthology",
		"Conspiracy 2 Take the Crown":                                   "Conspiracy: Take the Crown",
		"Deckmasters: Garfield vs Finkel":                               "Deckmasters",
		"DD: Phyrexia vs Coalition":                                     "Duel Decks: Phyrexia vs. the Coalition",
		"Duel Decks: Heros vs Monsters":                                 "Duel Decks: Heroes vs. Monsters",
		"Duel Decks: Jace vs Varaska":                                   "Duel Decks: Jace vs. Vraska",
		"Duel Decks: Merfolks vs. Goblins":                              "Duel Decks: Merfolk vs. Goblins",
		"Duel Decks: Ob Nixilis vs. Nissa":                              "Duel Decks: Nissa vs. Ob Nixilis",
		"Duel Decks: Sorin vs Tobalt":                                   "Duel Decks: Sorin vs. Tibalt",
		"Duel Decks: Zendikar vs Edrazi":                                "Duel Decks: Zendikar vs. Eldrazi",
		"Double Feature: Innistrad":                                     "Innistrad: Double Feature",
		"Duskmourn: House of Horrors":                                   "Duskmourn: House of Horror",
		"Explorer of Ixalan":                                            "Explorers of Ixalan",
		"Final Fantasy: Throught the Ages":                              "Final Fantasy: Through the Ages",
		"MTG Final Fantasy":                                             "Final Fantasy",
		"Foundation Jump Start":                                         "Foundations Jumpstart",
		"GS: Jiang Yanggu & Mu Yanling":                                 "Global Series Jiang Yanggu & Mu Yanling",
		"Global Series Jiang & Mu":                                      "Global Series Jiang Yanggu & Mu Yanling",
		"Ikoria: Lair of the Behemoths":                                 "Ikoria: Lair of Behemoths",
		"Kamigawa: Neon Destiny":                                        "Kamigawa: Neon Dynasty",
		"Ravnica: Murders at Karlov Manor":                              "Murders at Karlov Manor",
		"March of the Machine: Aftermath":                               "March of the Machine: The Aftermath",
		"Magic's History: Retro or Schematic Artifact":                  "The Brothers' War Retro Artifacts",
		"Nicol Bolas Archenemy":                                         "Archenemy: Nicol Bolas",
		"OTJ: The Big Score":                                            "The Big Score",
		"Outlaws of Thunder Junction: Big Score":                        "The Big Score",
		"Planechase Plane Cards":                                        "Planechase Planes",
		"Planechase Planes 2009":                                        "Planechase Planes",
		"Planechase Planes & Phenomena 2012":                            "Planechase 2012 Planes",
		"Oversized Archenemy Schemes":                                   "Archenemy Schemes",
		"MtG Star Trek - Stardates":                                     "Stardates",
		"Star Trek Stardates":                                           "Stardates",
		"Stellar Sights":                                                "Edge of Eternities: Stellar Sights",
		"Street of New Capenna":                                         "Streets of New Capenna",
		"Secrets of Strixhaven: Mystical Archives":                      "Secrets of Strixhaven Mystical Archive",
		"Strixhaven: Mytical Archives":                                  "Strixhaven Mystical Archive",
		"Teenage Mutant Ninja Turtles Source Material Cards":            "Teenage Mutant Ninja Turtles Source Material",
		"Teenage Mutant Ninja Turtles: (PZA) Source Material":           "Teenage Mutant Ninja Turtles Source Material",
		"Teenage Mutant Ninja Turtles Eternal-Legal":                    "Teenage Mutant Ninja Turtles Commander",
		"Teenage Mutant Ninja Turtles: Eternal":                         "Teenage Mutant Ninja Turtles Commander",
		"Universes Beyond: Teenage Mutant Ninja Turtles Eternal-Legal":  "Teenage Mutant Ninja Turtles Commander",
		"War of the Spark Japanesse Alt Art":                            "War of the Spark",
		"Welcome Decks 2016":                                            "Welcome Deck 2016",
		"Welcome Decks 2017":                                            "Welcome Deck 2017",
		"Commander Legends: Commander Decks":                            "Commander Legends",
		"Commander: Battle for Baldur's Gate":                           "Commander Legends: Battle for Baldur's Gate",
		"Portal 1":                                                      "Portal",
		"Commander: AFR":                                                "Forgotten Realms Commander",
		"Commander: Lord of the Rings":                                  "Tales of Middle-earth Commander",
		"Conspiracy 2: Take the Crown":                                  "Conspiracy: Take the Crown",
		"Double Masters 2020":                                           "Double Masters",
		"Jumpstart 2020":                                                "Jumpstart",
		"Modern Event Deck":                                             "Modern Event Deck 2014",
		"Adventures in the Forgotten Realm":                             "Adventures in the Forgotten Realms",
		"Dungeons & Dragons: Adventures in the Forgotten Realms":        "Adventures in the Forgotten Realms",
		"Forgotten Realms":                                              "Adventures in the Forgotten Realms",
		"Duskmourn":                                                     "Duskmourn: House of Horror",
		"Final Fantasy Magic The Gathering":                             "Final Fantasy",
		"Marvel Super Heros":                                            "Marvel Super Heroes",
		"Modern Horizon":                                                "Modern Horizons",
		"Planechase 2009 Oversized":                                     "Planechase Planes",
		"Planechase 2012 Oversized":                                     "Planechase 2012 Planes",
		"Strixhaven":                                                    "Strixhaven: School of Mages",
		"Strixhaven: School for Mages":                                  "Strixhaven: School of Mages",
		"Secret Lair":                                                   "Secret Lair Drop",
		"Foundations - Jumpstart":                                       "Foundations Jumpstart",
		"Promo: Ugin's Fate":                                            "Ugin's Fate",
		"The Hobbit: Eternal Legal":                                     "The Hobbit Eternal",
		"Universes Beyond: LOTR: Tales of Middle-earth":                 "The Lord of the Rings: Tales of Middle-earth",
	},
	matcher.GameOnePiece: {
		"Anime 25th Collection":    "Extra Booster Anime 25th Collection",
		"Heroine's Edition Vol. 2": "Extra Booster One Piece Heroines Edition Vol. 2",
		"Heroines Edition":         "Extra Booster One Piece Heroines Edition",
		"Kingdom of Intrigue":      "Kingdoms of Intrigue",
		"Memorial Collection":      "Extra Booster Memorial Collection",
		"Premium Booster":          "Premium Booster -The Best-",
		"Premium Booster Vol. 2":   "Premium Booster -The Best- Vol. 2",
		"Promos":                   "One Piece Promotion Cards",
		"One Piece TCG Promos":     "One Piece Promotion Cards",
		"One Piece Demo Decks":     "One Piece Demo Deck Cards",
		"One Piece Promos":         "One Piece Promotion Cards",
		"One Piece Promo Cards":    "One Piece Promotion Cards",
		"Starter Deck 10: Ultra Deck: The Three Captains": "Ultra Deck The Three Captains",
	},
	matcher.GameYuGiOh: {
		"Legendary Collection: 25th Anniversary": "Legendary Collection: 25th Anniversary Edition",
		"Legendary Decks I":                      "King of Games: Yugi's Legendary Decks",
		"Yugi's Legendary Decks":                 "King of Games: Yugi's Legendary Decks",
	},
	matcher.GameFleshAndBlood: {
		"Round the Table":                 "Round the Table: TCCxLSS",
		"Blitz Deck: 1st Strike - Terra":  "1st Strike",
		"Blitz Deck: 1st Strike - Aurora": "1st Strike",
		"Blitz Deck : Lexi":               "Blitz Deck: Tales of Aria - Lexi",
	},
	matcher.GameLorcana: {
		"Disney Lorcana Promos": "Disney Lorcana Promo Cards",
		"Reign of Jafar":        "The Reign of Jafar",
	},
	matcher.GamePokemon: {
		"EX Trainer Kit 1 Blue":                                 "EX Trainer Kit 1: Latias & Latios",
		"EX Trainer Kit 1 Red":                                  "EX Trainer Kit 1: Latias & Latios",
		"EX Trainter Kit 1 Red":                                 "EX Trainer Kit 1: Latias & Latios",
		"EX Trainer Kit: Latias":                                "EX Trainer Kit 1: Latias & Latios",
		"EX Trainer Kit: Latios":                                "EX Trainer Kit 1: Latias & Latios",
		"EX Trainer Kit: Latias & Latios":                       "EX Trainer Kit 1: Latias & Latios",
		"Trainer Kit: EX: Latias & Latios":                      "EX Trainer Kit 1: Latias & Latios",
		"EX Trainer Kit: Minun & Plusle":                        "EX Trainer Kit 2: Plusle & Minun",
		"EX Trainer Kit 2: Minun & Plusle":                      "EX Trainer Kit 2: Plusle & Minun",
		"Trainer Kit: EX: Minun & Plusle":                       "EX Trainer Kit 2: Plusle & Minun",
		"HS Trainer Kit: Gyarados vs Raichu":                    "HGSS Trainer Kit: Gyarados & Raichu",
		"Trainer Kit: XY: Latias & Latios":                      "XY Trainer Kit: Latias & Latios",
		"XY Trainer Kit - Latios and Latias":                    "XY Trainer Kit: Latias & Latios",
		"XY Trainer Kit: Latios & Latias":                       "XY Trainer Kit: Latias & Latios",
		"XY Trainer Kit: Latios and Latias":                     "XY Trainer Kit: Latias & Latios",
		"XY Trainer Kit: Noivern & Sylveon":                     "XY Trainer Kit: Sylveon & Noivern",
		"Noivern & Sylveon":                                     "XY Trainer Kit: Sylveon & Noivern",
		"SM-Trainer Kit: Alolan Sandslash and Alolan Ninetails": "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales",
		"Gym Challange":                                         "Gym Challenge",
		"Legend Makers":                                         "EX Legend Maker",
		"HS Tirumphant":                                         "Triumphant",
		"Unbroken Bounds":                                       "SM - Unbroken Bonds",
		"Diamond and Pearl Black Star Promos":                   "Diamond and Pearl Promos",
		"Diamond & Pearl Black Star Promos":                     "Diamond and Pearl Promos",
		"Diamond & Pearl - Black Star Promos":                   "Diamond and Pearl Promos",
		"DPP - Black Star Promos":                               "Diamond and Pearl Promos",
		"B&W Black Star Promos":                                 "Black and White Promos",
		"Black & White Promo Cards":                             "Black and White Promos",
		"Black & White - Black Star Promos":                     "Black and White Promos",
		"HeartGold & SoulSilver - Black Star Promos":            "HGSS Promos",
		"HeartGold SoulSilver Promo Cards":                      "HGSS Promos",
		"Sun & Moon - Black Star Promos":                        "SM Promos",
		"Scarlet & Violet Black Star Promos":                    "SV: Scarlet & Violet Promo Cards",
		"Black Star Promos: Nintendo":                           "Nintendo Promos",
		"Ninetendo Black Star Promos":                           "Nintendo Promos",
		"Black Star Promos: WotC":                               "WoTC Promo",
		"WOTC Promos":                                           "WoTC Promo",
		"Wizards Black Stars Promos":                            "WoTC Promo",
		"Base Set - 1st Edition Shadowless":                     "Base Set (Shadowless)",
		"Base Set 2nd":                                          "Base Set 2",
		"BW - Base":                                             "Black and White",
		"HGSS - Base":                                           "HeartGold SoulSilver",
		"Pokemon TCG Classic":                                   "Trading Card Game Classic",
		"Pokemon Classic":                                       "Trading Card Game Classic",
		"CLB Pokemon TCG Classic - Blastoise Deck":              "Trading Card Game Classic",
		"CLC Pokemon TCG Classic - Charizard Deck":              "Trading Card Game Classic",
		"CLV Pokemon TCG Classic - Venusaur Deck":               "Trading Card Game Classic",
		"Trading Card Pokemon Game Classic Singles - SV":        "Trading Card Game Classic",
		"Celebrations (25th Anniversary Set)":                   "Celebrations",
		"Creator Pack Promos":                                   "Kids WB Promos",
		"Detective Pikachu - SM":                                "Detective Pikachu",
		"Dragon Majesty - SM":                                   "Dragon Majesty",
		"Hidden Fates - SM":                                     "Hidden Fates",
		"Shining Legends - SM":                                  "Shining Legends",
		"Generations - XY":                                      "Generations",
		"Legendary Collection Pokemon":                          "Legendary Collection",
		"RSE - Sandstorm":                                       "EX Sandstorm",
		"Southern Islands Promo":                                "Southern Islands",
		"Southern Islands Promos":                               "Southern Islands",
		"M26 McDonald's Collection 2026":                        "McDonald's Promos 2026",
		"McDonald's Pokemon Promo 2017":                         "McDonald's Promos 2017",
		"McDonald's Promo 2024":                                 "McDonald's Promos 2024",
		"MEE Mega Evolution Basic Energies":                     "MEE: Mega Evolution Energies",
		"League & Championship Cards (Promos)":                  "League & Championship Cards",
		"League & Tournament Promos":                            "League & Championship Cards",
		"Deck Exclusives (Promos)":                              "Deck Exclusives",
		"Blister Exclusives (Promos)":                           "Blister Exclusives",
		"Prize Pack Series One":                                 "Prize Pack Series Cards",
		"Trick or Trade BOOster Bundles":                        "Trick or Trade BOOster Bundle",
		"2023 Trick or Trade BOOster":                           "Trick or Trade BOOster Bundle 2023",
		"Mega Evolution: Base Set":                              "ME01: Mega Evolution",
		"Celebrations Core Set":                                 "Celebrations",
		"B&W - Base Set":                                        "Black and White",
		"B&W - Black Star Promos":                               "Black and White Promos",
		"Black & White Base Set":                                "Black and White",
		"BW Promos":                                             "Black and White Promos",
		"DP Promos":                                             "Diamond and Pearl Promos",
		"Mega Evolution Base Set":                               "ME01: Mega Evolution",
		"Mega Evolution Promos":                                 "ME: Mega Evolution Promo",
		"MEP Black Star Promos":                                 "ME: Mega Evolution Promo",
		"Pokemon Oversized Promos":                              "Jumbo Cards",
		"Oversized Promos":                                      "Jumbo Cards",
		"SWSH: Lost Origins":                                    "SWSH11: Lost Origin",
		"SWSH Base Set":                                         "SWSH01: Sword & Shield Base Set",
		"First Partner Pack (Oversized)":                        "First Partner Pack",
		"Pokemon - Classic Collection":                          "Trading Card Game Classic",
		"TCG Classic Collection":                                "Trading Card Game Classic",
		"Hidden fates":                                          "Hidden Fates",
		"Nintendo Black Star Promos":                            "Nintendo Promos",
		"Best of Game Promos":                                   "Best of Promos",
		"Scarlet & Violet Promos":                               "SV: Scarlet & Violet Promo Cards",
		"Sun & Moon - Promos":                                   "SM Promos",
		"Sun & Moon Base Set":                                   "SM Base Set",
		"SV Black Star Promos":                                  "SV: Scarlet & Violet Promo Cards",
		"Sword & Shield - Promos":                               "SWSH: Sword & Shield Promo Cards",
		"SWSH Black Star Promos":                                "SWSH: Sword & Shield Promo Cards",
		"WoTC Promos":                                           "WoTC Promo",

		"Black Star Promos: Sun & Moon":           "SM Promos",
		"Black Star Promos: Sword & Shield":       "SWSH: Sword & Shield Promo Cards",
		"Black Star Promos: XY":                   "XY Promos",
		"MEP Black Star Promos: Mega Evolution":   "ME: Mega Evolution Promo",
		"SVP Black Star Promos: Scarlet & Violet": "SV: Scarlet & Violet Promo Cards",
		"XY Black Star Promos":                    "XY Promos",
		"XY - Black Star Promos":                  "XY Promos",
		"XY Promo Cards":                          "XY Promos",
		"S&M Black Star Promos":                   "SM Promos",
		"SM Black Star Promos":                    "SM Promos",
		"Sun & Moon Black Star Promos":            "SM Promos",
		"Sun & Moon Promo Cards":                  "SM Promos",
		"SV - Black Star Promo":                   "SV: Scarlet & Violet Promo Cards",
		"SVP Black Star Promos":                   "SV: Scarlet & Violet Promo Cards",
		"Sword & Shield Black Star Promos":        "SWSH: Sword & Shield Promo Cards",
		"Sword & Shield Promos":                   "SWSH: Sword & Shield Promo Cards",
		"EX Battle Stadium Promos":                "EX Battle Stadium",
		"Prize Pack Series Promos":                "Prize Pack Series Cards",

		"SV - Scarlet & Violet":       "SV01: Scarlet & Violet Base Set",
		"SV: Base Set":                "SV01: Scarlet & Violet Base Set",
		"Scarlet & Violet - Base Set": "SV01: Scarlet & Violet Base Set",
		"Scarlet & Violet Base":       "SV01: Scarlet & Violet Base Set",
		"Scarlet & Violet Base Set":   "SV01: Scarlet & Violet Base Set",
		"SWSH - Base Set":             "SWSH01: Sword & Shield Base Set",
		"Sword & Shield - Base Set":   "SWSH01: Sword & Shield Base Set",
		"Sword & Shield Base":         "SWSH01: Sword & Shield Base Set",
		"Sword & Shield Base Set":     "SWSH01: Sword & Shield Base Set",
		"S&M Base Set":                "SM Base Set",
		"SM - Sun & Moon":             "SM Base Set",
		"Sun & Moon - Base Set":       "SM Base Set",
		"Sun & Moon Base":             "SM Base Set",
		"Sun and Moon Base Set":       "SM Base Set",
		"XY (Base Set)":               "XY Base Set",
		"Mega Evolution Base":         "ME01: Mega Evolution",

		"151":                  "SV: Scarlet & Violet 151",
		"Pokemon 151":          "SV: Scarlet & Violet 151",
		"Pokemon 151 set":      "SV: Scarlet & Violet 151",
		"Pokémon 151":          "SV: Scarlet & Violet 151",
		"Scarlet & Violet 151": "SV: Scarlet & Violet 151",
		"Lost Origins":         "Lost Origin",
		"Shrouded Fables":      "Shrouded Fable",
	},
	matcher.GameRiftbound: {
		"Riftbound Origins":               "Origins",
		"Origins: Proving Grounds":        "Proving Grounds",
		"Origins Proving Grounds":         "Proving Grounds",
		"Origins Proving Ground":          "Proving Grounds",
		"Riftbound Organized Play Promos": "Riftbound Organized Play Promotional Cards",
		"Riftbound Promos":                "Riftbound Promotional Cards",
		"Promotional Cards":               "Riftbound Promotional Cards",
	},
}

// codeRE finds the code ahead of a One Piece or Gundam set's name, "Booster
// OP-17: ".
var codeRE = regexp.MustCompile(`^(?:Booster )?(?:OP|EB|PRB|GD)-?\d+(?:/EB-?\d+)?(?: ?:| -)? `)

// starterRE finds the one ahead of a Gundam starter deck's, "ST04 - SEED
// Strike", which the datastore spells out.
var starterRE = regexp.MustCompile(`^ST(\d\d) - `)

// productRE finds the promo shelf ahead of a Magic product's name, "WotC
// Shooting Star Symbol - SLD Secret Lair Drop".
var productRE = regexp.MustCompile(`^(?:Promo|WotC Shooting Star Symbol) - (?:SL[A-Z] )?`)

// variantsRE finds what a shop sets the special frames of a Magic set apart by,
// "Kaldheim: Alternate Frame", which the names of the cards have too.
var variantsRE = regexp.MustCompile(`(?: ?:)? (?:(?:Japanese )?(?:Alternate|Alternative|Alt) (?:Art|Frame)s?(?: (?:Editions|Variants?))?|Variants|(?:Borderless|Showcase) ?/ ?(?:Extended|Alt)[ /A-Za-z]*|Extended Art Variants|JP Singles|Collector Pack Exclusives?|[Ss]ingles)$`)

// magicSeries are the series of small sets the shops name in ways of their own.
var magicSeries = strings.NewReplacer(
	"FTV: ", "From the Vault: ",
	"Ftv ", "From the Vault: ",
	"Transfom", "Transform",
	" v. ", " vs. ",
)

var (
	guestRE     = regexp.MustCompile(`Special Guests?(?: Cards)?$`)
	spellbookRE = regexp.MustCompile(`^(Chandra|Gideon|Jace)(?:'s)?(?: Signature)? Spellbooks?$`)
)

// eraRE finds the era ahead of a Pokemon set's name, "Sword & Shield - ". Its
// own first set and its promos go by it.
var eraRE = regexp.MustCompile(`^(?:Scarlet & Violet|Sword & Shield|Sun & Moon|XY|B&W|Black & White|Diamond & Pearl|Mega Evolution)(?: -|:)? (.+)$`)

// runRE finds the print run after one, which the name of a card has too.
var runRE = regexp.MustCompile(`(?: -)? (?:(?:1st|Unlimited|Shadowless) Edition|Unlimited(?: Shadowless)?)(?: - Holos)?$`)

// setCodeRE finds the code ahead of one, "TWM Twilight Masquerade" and "SV3.5:
// 151".
var setCodeRE = regexp.MustCompile(`^(?:[A-Z]{3} ([A-Z][a-z].+)|(?:BW|ME|SM|SS|SV|SWSH|XY)\d+(?:\.\d+)?:? ?(.+))$`)

// suffixRE finds the code after a set's name, "Reality Fracture (FRA)" and
// "Unleashed - UNL".
var suffixRE = regexp.MustCompile(` (?:\([A-Z0-9-]{2,6}\)|- [A-Z][A-Z0-9]{2,3})$`)

// shelfRE finds what the shops put around a set's name whatever the game: the
// game's own, the year and what kind of goods it is.
var shelfRE = regexp.MustCompile(`^(?:MtG|MTG|One Piece Singles|Riftbound Singles): | ?[\[({](?:19|20)\d\d[\])}]| Singles(?: Extras)?$`)

// setNamed is what the datastore calls the set of a shelf.
func setNamed(game matcher.Game, shelf string) string {
	steps := []func(string) string{
		func(s string) string { return shelfRE.ReplaceAllString(strings.ReplaceAll(s, "—", " - "), "") },
		func(s string) string { return suffixRE.ReplaceAllString(s, "") },
	}
	switch game {
	case matcher.GameMagic:
		steps = append(steps,
			func(s string) string { return productRE.ReplaceAllString(s, "") },
			func(s string) string { return variantsRE.ReplaceAllString(s, "") },
			func(s string) string {
				if guestRE.MatchString(s) {
					return "Special Guests"
				}
				return spellbookRE.ReplaceAllString(magicSeries.Replace(s), "Signature Spellbook: $1")
			},
		)
	case matcher.GamePokemon:
		steps = append(steps,
			func(s string) string { return runRE.ReplaceAllString(s, "") },
			func(s string) string { return popRE.ReplaceAllString(s, "POP Series $1") },
			func(s string) string { return worldsRE.ReplaceAllString(s, "$1 World Championship Decks") },
			func(s string) string { return setCodeRE.ReplaceAllString(s, "$1$2") },
			func(s string) string {
				m := eraRE.FindStringSubmatch(s)
				if m == nil || m[1] == "Base Set" || strings.Contains(m[1], "Promo") || strings.HasPrefix(m[1], "Trainer Kit") {
					return s
				}
				return m[1]
			},
		)
	case matcher.GameLorcana:
		steps = append(steps, func(s string) string { return lorcanaCodeRE.ReplaceAllString(s, "") })
	case matcher.GameRiftbound:
		steps = append(steps, func(s string) string { return setCodeRE.ReplaceAllString(s, "$1$2") })
	case matcher.GameOnePiece:
		steps = append(steps, func(s string) string { return codeRE.ReplaceAllString(s, "") })
	case matcher.GameGundam:
		steps = append(steps, func(s string) string {
			return starterRE.ReplaceAllString(codeRE.ReplaceAllString(s, ""), "Starter Deck $1: ")
		})
	}
	for _, step := range steps {
		// A name known as it is needs no more taken off
		if editions[game][shelf] != "" {
			break
		}
		shelf = step(shelf)
	}
	return cmp.Or(editions[game][shelf], shelf)
}

// slug spells a wording the way the datastore spells a promo type.
func slug(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, s)
}

func setName(b *matcher.Backend, co *matcher.CardObject) string {
	set, err := b.GetSet(co.SetCode)
	if err != nil {
		return ""
	}
	return set.Name
}

// keep drops the printings failing a test some of them pass.
func keep(held []*matcher.CardObject, test func(*matcher.CardObject) bool) []*matcher.CardObject {
	if !slices.ContainsFunc(held, test) {
		return held
	}
	return slices.DeleteFunc(held, func(co *matcher.CardObject) bool { return !test(co) })
}

// partsRE parts a number from its set and the zeros ahead of it.
var partsRE = regexp.MustCompile(`^(.*?)0*(\d+)([A-Za-z]?\*?)$`)

// sameNumber compares two numbers past their padding, and past the set where
// one of them leaves it out.
func sameNumber(number, listed string) bool {
	number, _, _ = strings.Cut(strings.TrimSuffix(number, "★"), "/")
	listed, _, _ = strings.Cut(listed, "/")
	a, z := partsRE.FindStringSubmatch(number), partsRE.FindStringSubmatch(listed)
	if a == nil || z == nil {
		return strings.EqualFold(number, listed)
	}
	if !strings.EqualFold(a[2]+a[3], z[2]+z[3]) {
		return false
	}
	return a[1] == "" || z[1] == "" || strings.EqualFold(a[1], z[1])
}
