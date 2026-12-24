package shopify

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// Why a product is left out.
const (
	sealedOther   = "not the game's sealed product"
	sealedForeign = "language variant"
	sealedSeveral = "names no one product"
	sealedWorn    = "not new"
	sealedNoMatch = "no product of that name"
	sealedHeld    = "product holds its own id"
)

// gameBrands are how the shops write each game's name.
var gameBrands = map[matcher.Game]*regexp.Regexp{
	matcher.GameMagic:         regexp.MustCompile(`(?i)\b(?:magic:? the gathering|mtg)\b(?: universes beyond\b)?`),
	matcher.GamePokemon:       regexp.MustCompile(`(?i)\bpok[eé]?mon\b(?: tcg\b)?`),
	matcher.GameYuGiOh:        regexp.MustCompile(`(?i)(?:\byu-?gi-?oh\b!?|\bygo\b)(?: tcg\b)?`),
	matcher.GameOnePiece:      regexp.MustCompile(`(?i)\bone piece\b(?: (?:card game|tcg|cg)\b)?`),
	matcher.GameLorcana:       regexp.MustCompile(`(?i)(?:\bdisney )?\blorcana\b(?: tcg\b)?`),
	matcher.GameRiftbound:     regexp.MustCompile(`(?i)\[?\briftbound\b(?::? league of legends\b)?(?: (?:tcg|trading card game)\b)?\]?`),
	matcher.GameGundam:        regexp.MustCompile(`(?i)\[?\bgundam\b(?: (?:trading )?(?:card game|tcg|cg)\b)?\]?`),
	matcher.GameFleshAndBlood: regexp.MustCompile(`(?i)\bflesh (?:and|&) blood\b(?: tcg\b)?`),
}

var (
	// notSealedRe matches what the shops shelve beside sealed product.
	notSealedRe = regexp.MustCompile(`(?i)\b(?:sleeves|deck box(?:es)?|deck case|play ?mats?|portfolio|album|toploaders?|deck protectors?|dice|spindown|guide|code card|empty|sticker|puzzle|token|gundam assemble|complete set|legendary deck building|repack|mystery box|dividers|pin|event|storage box|n[mp] promo|art card|card case|acrylic|protector|(?:collector'?s|zip|card) binder|xenoskin|zipfolio|flexxfolio|notebook|goods set|bulk)\b`)
	// foreignRe matches the short marks of a printing that is not English.
	foreignRe = regexp.MustCompile(`\((?:FR|JP|J|DE|IT|ES|KR|CN)\)|\b(?:Boite|Coffret)\b`)
	// severalRe matches a listing that sends any one of several products.
	severalRe = regexp.MustCompile(`(?i)\b(?:random|assorted|styles may vary|box sets|\d+ prerelease packs)\b`)
	// wornRe matches a product whose box is not in new condition.
	wornRe = regexp.MustCompile(`(?i)\b(?:damaged|dented|opened|box wear)\b`)
	// asideRe matches the notes on a sale or on what a product holds.
	asideRe = regexp.MustCompile(`(?i)\s*[\[(](?:en|english|pre[- ]?order|release|limit|limt|ships|\d+/\d+/\d+|\d+ (?:boosters?|cards?|packs?|boxes|decks|units|ct)|\d{1,3})\b[^)\]]*[)\]]|\*+ ?no trade credit[ *]*|\bsealed nib\b`)
	// codeRe matches a set's code, and its number at Lorcana.
	codeRe = regexp.MustCompile(`(?i)[\[(]?\b(?:(OP|EB|ST|GD|SV|ME|SWSH|SM|PRB)-?(\d+(?:\.5)?)|set (\d+)\b)[\])]?`)
	// countRe matches a count of products sold as one.
	countRe = regexp.MustCompile(`(?i)\b(?:set of|all|x) ?(\d+)\b|^(\d+)x? `)
	spaceRe = regexp.MustCompile(`\s+`)
)

// sealedWordings respell a title the way the datastore names its products.
var sealedWordings = map[matcher.Game][]struct {
	re   *regexp.Regexp
	with string
}{
	matcher.GameMagic: {
		{regexp.MustCompile(`(?i)\bpre-release\b`), "Prerelease"},
		{regexp.MustCompile(`(?i)\bTMNT\b`), "Teenage Mutant Ninja Turtles"},
		{regexp.MustCompile(`(?i)\bdungeons (?:&|and) dragons:?|\bout of the vault\b|\bfinal fantasy (?:vi|vii|x|xiv)\b|\s*\([a-z]{3}\)$|\bregular\b`), " "},
		{regexp.MustCompile(`(?i)^strixhaven(?:: school of mages)?(?: -)? commander deck\b`), "Commander 2021 Commander Deck"},
		{regexp.MustCompile(`(?i)\bikoria:? lair of behemoths(?: -)? commander deck\b`), "Commander 2020 Commander Deck"},
		{regexp.MustCompile(`(?i)\bbooster box \(mythic edition\)|\bmythic edition box set\b`), "Mythic Edition"},
		{regexp.MustCompile(`(?i)\bbeyond collector booster\b`), "Collector Booster"},
		{regexp.MustCompile(`(?i)\bbooster(?: packs?)? display\b`), "Booster Box"},
		{regexp.MustCompile(`(?i)\((?:[WUBRG]{1,5}|(?:(?:white|blue|black|red|green)[-/]?)+)\)`), " "},
		{regexp.MustCompile(`(?i)[\[(]?\bnon-?foil\b(?: edition\b)?[\])]?`), " "},
		{regexp.MustCompile(`(?i)\b(?:traditional )?foil edition\b`), "Foil"},
		{regexp.MustCompile(`(?i)\bdrop series\b`), "Drop"},
		{regexp.MustCompile(`(?i)\bplaystation super ?drop\b`), " "},
		{regexp.MustCompile(`(?i)\bcollector commander deck\b`), "Collector's Edition Commander Deck"},
		{regexp.MustCompile(`(?i)\bprerelease kit\b`), "Prerelease Pack"},
		{regexp.MustCompile(`(?i)\b(?:60-card )?themed? deck`), "60-Card Theme Deck"},
		{regexp.MustCompile(`(?i)\bD&D\b`), " "},
	},
	matcher.GamePokemon: {
		{regexp.MustCompile(`(?i)\belite trainer$`), "Elite Trainer Box"},
		{regexp.MustCompile(`(?i)\bbuild & battle$`), "Build & Battle Box"},
		{regexp.MustCompile(`(?i)\bbuild & battle (?:display )?box display\b`), "Build & Battle Display"},
		{regexp.MustCompile(`(?i)\bloose booster\b`), "Booster"},
	},
	matcher.GameYuGiOh: {
		{regexp.MustCompile(`(?i)\bbooster display\b`), "Booster Box"},
		{regexp.MustCompile(`(?i)\bchronicles(?: deck)?:? *-? *spirit charmers\b(?: structure deck\b)?`), "The Chronicles Deck: Spirit Charmers (All-Foil Edition) Deck"},
	},
	matcher.GameLorcana: {
		{regexp.MustCompile(`(?i)(?:\billumineer'?s )?\btrove\b`), "Illumineer's Trove"},
		{regexp.MustCompile(`(?i)\bbooster display\b`), "Booster Box"},
		{regexp.MustCompile(`(?i)\bset of all\b`), "Set of"},
	},
	matcher.GameRiftbound: {
		{regexp.MustCompile(`(?i)\bbooster(?: display)? box\b`), "Booster Display"},
		{regexp.MustCompile(`(?i)\bvault\b(?: bundle\b)?`), "Vault Bundle"},
		{regexp.MustCompile(`(?i)- deck\b`), "Champion Deck"},
		{regexp.MustCompile(`(?i)(?:\b(?:champion|showdown) decks?\b[: -]*)?\b(\w+) vs?\.? (\w+)(?: showdown decks?)?$`), "Showdown Decks: $1 vs $2"},
		{regexp.MustCompile(`(?i)\bproving grounds box set\b`), "Origins - Proving Grounds Box Set"},
	},
	matcher.GameGundam: {
		{regexp.MustCompile(`(?i)\b(?:g )?generation eternal\b( - )?`), " "},
		{regexp.MustCompile(`(?i)\bextra booster\b`), "Booster"},
	},
	matcher.GameFleshAndBlood: {
		{regexp.MustCompile(`(?i)\bfirst edition\b`), "1st Edition"},
		{regexp.MustCompile(`(?i)\b1st strike deck\b`), "1st Strike Blitz Deck"},
		{regexp.MustCompile(`(?i)\bhistory pack 1 blitz\b`), "Historic Pack 1 Blitz"},
		{regexp.MustCompile(`(?i)(?:\bbooster )?\bdisplay$`), "Booster Box"},
	},
}

// seriesRe matches the series Pokemon's shops put before a set's name.
var seriesRe = regexp.MustCompile(`(?i)^(?:scarlet (?:&|and) violet|sword (?:&|and) shield|black (?:&|and) white|sun (?:&|and) moon|mega evolution)\b`)

// sealedProduct is one product of the datastore as the words of its name and
// of its set's.
type sealedProduct struct {
	uuid    string
	setCode string
	length  int
	words   map[string]bool
	set     map[string]bool
}

// sealedFinder finds the datastore's product a listing's title names.
type sealedFinder struct {
	backend  *matcher.Backend
	products []sealedProduct
	sets     []map[string]bool
}

func newSealedFinder(b *matcher.Backend) *sealedFinder {
	f := &sealedFinder{backend: b}
	for _, set := range b.Sets {
		f.sets = append(f.sets, sealedWords(set.Name))
	}
	for _, uuid := range b.GetSealedUUIDs() {
		co, err := b.GetUUID(uuid)
		if err != nil {
			continue
		}
		name := co.Name
		if b.Game == matcher.GameFleshAndBlood {
			name = heroTitleRe.ReplaceAllString(name, "")
		}
		p := sealedProduct{uuid: uuid, setCode: co.SetCode, length: len(strings.Fields(name)), words: sealedWords(name)}
		set, err := b.GetSet(co.SetCode)
		if err == nil {
			p.set = sealedWords(set.Name)
		}
		f.products = append(f.products, p)
	}
	return f
}

// heroTitleRe matches what follows the hero's name in a deck's, "Bravo,
// Flattering Showman (Guardian)".
var heroTitleRe = regexp.MustCompile(`(?:, [^,()\[\]]+)?(?: \([^()]+\))?$`)

// containerWords say what a product comes in, and kindWords what sort of it.
var (
	containerWords = []string{"pack", "box", "boxe", "display", "bundle", "case", "kit", "tin"}
	kindWords      = []string{"foil", "prerelease", "bundle", "collector", "draft", "play", "jumpstart", "commander", "case", "gift", "scene", "sleeved", "blister", "theme"}
)

var sealedWordRe = regexp.MustCompile(`[a-z0-9]+`)

// sealedWords are the words of a name that tell products apart, singular.
func sealedWords(name string) map[string]bool {
	words := map[string]bool{}
	name = strings.NewReplacer("'", "", "\u2019", "", "\u00e9", "e").Replace(strings.ToLower(name))
	for _, word := range sealedWordRe.FindAllString(name, -1) {
		switch word {
		case "the", "a", "of", "and", "x", "disney", "lorcana":
			continue
		case "ii":
			word = "2"
		case "iii":
			word = "3"
		}
		if len(word) > 3 {
			word = strings.TrimSuffix(word, "s")
		}
		words[word] = true
	}
	return words
}

// within says whether every word is in one of the sets.
func within(words map[string]bool, sets ...map[string]bool) bool {
	for word := range words {
		if !slices.ContainsFunc(sets, func(set map[string]bool) bool { return set[word] }) {
			return false
		}
	}
	return true
}

// find returns the product a listing's title names, or why there is none. The
// dearest is the most a variant for sale costs, in dollars.
func (f *sealedFinder) find(p product, dearest float64) (uuid, reason string) {
	b := f.backend
	own := gameBrands[b.Game].MatchString(p.Title)
	for game, brand := range gameBrands {
		if !own && game != b.Game && brand.MatchString(p.Title) {
			return "", sealedOther
		}
	}
	if foreignRe.MatchString(p.Title) || matcher.SealedIsLanguageVariant(p.Title) || matcher.SealedIsLanguageVariant(p.ProductType) {
		return "", sealedForeign
	}
	if severalRe.MatchString(p.Title) {
		return "", sealedSeveral
	}
	if wornRe.MatchString(p.Title) {
		return "", sealedWorn
	}

	names, set := f.names(p.Title)
	// A dear "Play Booster" is the box
	said, most := sealedWords(p.Title), 75.0
	if said["collector"] {
		most = 225
	}
	if said["booster"] && !saysAny(said, containerWords) && dearest > most {
		return "", sealedSeveral
	}
	for _, name := range names {
		uuid := f.byWords(name, set)
		if uuid != "" {
			return uuid, ""
		}
	}
	// Only now, as "Event Deck" and "Token Triumph" are products too
	if notSealedRe.MatchString(p.Title) {
		return "", sealedOther
	}
	for _, name := range names {
		uuid, err := b.ResolveSealed(name)
		if err != nil {
			continue
		}
		co, err := b.GetUUID(uuid)
		if err != nil {
			continue
		}
		// A product filed outside the set the code gives has to be spelled out
		if set != "" && co.SetCode != set && !within(sealedWords(co.Name), sealedWords(name)) {
			continue
		}
		said, words := sealedWords(name), sealedWords(co.Name)
		agree := !slices.ContainsFunc(kindWords, func(kind string) bool { return said[kind] != words[kind] })
		// A display of boxes is not one of them
		if said["box"] && said["display"] && !words["display"] {
			continue
		}
		if agree && saidCount(p.Title) == saidCount(co.Name) {
			return uuid, ""
		}
	}
	return "", sealedNoMatch
}

// byWords returns the one product a name spells out, where the name may leave
// out words of the product's set and say others of it. A code the title gave
// already settled the set.
func (f *sealedFinder) byWords(name, setCode string) string {
	said := sealedWords(name)
	if len(said) == 0 {
		return ""
	}
	boxed := saysAny(said, containerWords)
	if said["booster"] && !boxed {
		said["pack"] = true
	}
	// "Booster Pack" alone is no product, whatever set is left with one
	telling := setCode != "" || slices.ContainsFunc(slices.Collect(maps.Keys(said)), func(word string) bool {
		return word != "booster" && word != "deck" && !slices.Contains(containerWords, word) && !slices.Contains(kindWords, word)
	})
	var exact, near []sealedProduct
	for _, p := range f.products {
		if setCode != "" && p.setCode != setCode {
			continue
		}
		if maps.Equal(said, p.words) {
			exact = append(exact, p)
			continue
		}
		free := map[string]bool{"deck": said["commander"] && p.set["commander"], "box": !boxed && !said["booster"], "set": !boxed && !said["booster"]}
		if !telling || !within(said, p.words, p.set) || !within(p.words, said, p.set, free) {
			continue
		}
		if setCode == "" && !within(p.words, said, free) && f.namesNarrower(said, p.set) {
			continue
		}
		near = append(near, p)
	}
	// "Duel Decks: Jace vs. Vraska" and its "Jace Deck" have the same words
	slices.SortStableFunc(exact, func(a, b sealedProduct) int { return cmp.Compare(a.length, b.length) })
	switch {
	case len(exact) == 1, len(exact) > 1 && exact[0].length < exact[1].length:
		return exact[0].uuid
	case len(exact) == 0 && len(near) == 1:
		return near[0].uuid
	}
	return ""
}

func saysAny(said map[string]bool, words []string) bool {
	return slices.ContainsFunc(words, func(word string) bool { return said[word] })
}

// namesNarrower says whether a name spells out a set whose name is only a
// part of another's, "Double Masters" beside "Double Masters 2022".
func (f *sealedFinder) namesNarrower(said, wider map[string]bool) bool {
	return slices.ContainsFunc(f.sets, func(set map[string]bool) bool {
		return len(set) > 0 && len(set) < len(wider) && within(set, wider) && within(set, said)
	})
}

// saidCount is how many products a name says it sells together.
func saidCount(name string) string {
	m := countRe.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	return cmp.Or(m[1], m[2])
}

// names rewrites a title toward the datastore's wording, most telling first,
// and returns the set its code gives.
func (f *sealedFinder) names(title string) (names []string, set string) {
	game := f.backend.Game
	name := gameBrands[game].ReplaceAllString(title, " ")
	name = asideRe.ReplaceAllString(name, " ")
	name = strings.NewReplacer("é", "e", "™", "", "’", "'", "Booster Display Box", "Booster Box", "Booster Box Display", "Booster Box").Replace(name)
	tidy := func(s string) string { return strings.Trim(spaceRe.ReplaceAllString(s, " "), " :-|*") }
	name = tidy(name)
	plain := name
	for _, wording := range sealedWordings[game] {
		name = tidy(wording.re.ReplaceAllString(name, wording.with))
	}

	code := codeRe.FindStringSubmatch(name)
	if code != nil {
		number := cmp.Or(code[3], strings.ToUpper(code[1])+code[2])
		for _, try := range []string{number, strings.ToUpper(code[1]) + "-" + code[2]} {
			found, err := f.backend.GetSet(cmp.Or(gameSets[game][try], try))
			if err == nil {
				set = found.Code
				break
			}
		}
		names = append(names, tidy(codeRe.ReplaceAllString(name, " ")))
	}
	names = append(names, name)
	if game == matcher.GamePokemon {
		for _, name := range slices.Clone(names) {
			if bare := tidy(seriesRe.ReplaceAllString(name, "")); bare != name {
				names = slices.Insert(names, 0, bare)
			}
		}
	}
	if game == matcher.GameMagic {
		if foil := strings.ReplaceAll(name, "Rainbow Foil", "Foil"); foil != name {
			names = append(names, foil)
		}
		names = append(names, f.draftBooster(name)...)
	}
	return append(names, plain), set
}

var (
	plainBoosterRe = regexp.MustCompile(`(?i)\bbooster (?:pack|box)\b`)
	boosterKindRe  = regexp.MustCompile(`(?i)\b(draft|set|collector|play|theme|jumpstart|vip|beyond|sleeved) booster\b`)
)

// draftBooster reads a booster of no named kind as a draft booster, where its
// set has no set booster it could be instead, and a draft booster as the plain
// one of the sets that had no other.
func (f *sealedFinder) draftBooster(name string) []string {
	kind := boosterKindRe.FindStringSubmatch(name)
	if kind != nil && strings.EqualFold(kind[1], "draft") {
		return []string{boosterKindRe.ReplaceAllString(name, "Booster")}
	}
	as := func(kind string) string {
		return plainBoosterRe.ReplaceAllStringFunc(name, func(s string) string { return kind + " " + s })
	}
	if kind != nil || as("Draft") == name || f.byWords(as("Set"), "") != "" {
		return nil
	}
	return []string{as("Draft")}
}
