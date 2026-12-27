// Package sealedname finds the sealed product a card shop's title names, for
// the shops that sell some.
package sealedname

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
	Other   = "not the game's sealed product"
	Foreign = "language variant"
	Several = "names no one product"
	Worn    = "not new"
	NoMatch = "no product of that name"
	Held    = "product holds its own id"
)

// gameBrands are how the shops write each game's name.
var gameBrands = map[matcher.Game]*regexp.Regexp{
	matcher.GameMagic:         regexp.MustCompile(`(?i)\b(?:magic:? the gathering|mtg)\b(?: universes beyond\b)?`),
	matcher.GamePokemon:       regexp.MustCompile(`(?i)\bpok[eé]?mon\b(?: (?:tcg|trading card game)\b)?`),
	matcher.GameYuGiOh:        regexp.MustCompile(`(?i)(?:\byu-?gi-?oh\b!?|\bygo\b)(?: (?:tcg|trading card games?)\b)?`),
	matcher.GameOnePiece:      regexp.MustCompile(`(?i)\bone piece\b(?: (?:(?:trading )?card game|tcg|cg)\b)?`),
	matcher.GameLorcana:       regexp.MustCompile(`(?i)(?:\bdisney )?\blorcana\b(?: tcg\b)?`),
	matcher.GameRiftbound:     regexp.MustCompile(`(?i)\[?\briftbound\b(?::? league of legends\b)?(?: (?:tcg|trading card game)\b)?\]?`),
	matcher.GameGundam:        regexp.MustCompile(`(?i)\[?\bgundam(?:cg)?\b(?: (?:trading )?(?:card game|tcg|cg)\b)?\]?`),
	matcher.GamePalworld:      regexp.MustCompile(`(?i)\bpalworld\b(?: [to]cg\b)?`),
	matcher.GameFleshAndBlood: regexp.MustCompile(`(?i)\bflesh (?:and|&) blood\b(?: tcg\b)?`),
}

var (
	// notSealedRe matches what the shops shelve beside sealed product.
	notSealedRe = regexp.MustCompile(`(?i)\b(?:sleeves?|deck box(?:es)?|deck case|play ?mats?|portfolio|album|toploaders?|deck protectors?|dice|spindown|guide|code card|empty|sticker|puzzle|token|gundam assemble|complete set|legendary deck building|repack|mystery box|dividers|pin|event|storage box|n[mp] promo|art card|card case|acrylic|protector|(?:collector'?s|zip|card) binder|xenoskin|zipfolio|flexxfolio|notebook|goods set|bulk|pro-binder|binder only|life (?:pad|counter)|deckbox|sleeving pack|boulder 100\+?|keychain|jumbo cards?|counter markers?|figure (?:&|and) card|loose cards|portfolios|glimmers? of the realms?|advent calendar of|model kit|grand ship collection|chopper robot|thousand sunny|anime heroes|sound loader|pre-built deck|sealed promos|9 ?pkt|panini|upper deck (?:fleer|dc)|kakawow|overpower|weiss schwarz|hololive|union arena|shadowverse|totym|godzilla card game|one-touch|battlemat|alcove flip|oversized coin|interactive encyclopedia|lorebook|metal coin|3-ring|relic tokens|trading stickers|accessories bundle|gaming trove|sanctum box)\b|\b(?:coins?|die)$`)
	// foreignRe matches the short marks of a printing that is not English.
	foreignRe = regexp.MustCompile(`\((?:FR|JP|JAP|JPN|J|DE|IT|ES|KR|CN)\)|\[(?:SPA|JAP|JPN|KOR|RUS|POR|GER|FRE|ITA)\]|\bFR$|\b(?:Boite|Coffret|(?i:fran[cç]ais))`)
	// severalRe matches a listing that sends any one of several products.
	severalRe = regexp.MustCompile(`(?i)\b(?:random|assorted|styles may vary|box sets|pack lots?|both)\b|(?:^|[^(\d])\d+ prerelease packs\b`)
	// wornRe matches a product whose box is not in new condition.
	wornRe = regexp.MustCompile(`(?i)\b(?:damaged|dented|opened|box (?:wear|damage)|packaging damage)\b`)
	// asideRe matches the notes on a sale or on what a product holds.
	asideRe = regexp.MustCompile(`(?i)\s*[\[(](?:en|english|pre[- ]?order|release|limit|limt|ships|order \d+|\d+/\d+/\d+|\d+ (?:boosters?|cards?|packs?|boxes|decks|units|ct)|\d{1,3})\b[^)\]]*[)\]]|\*+ ?no trade credit[ *]*|^\*\*[^*]+\*\*|\bsealed nib\b| -+ (?:cash|in stock|limit \d|no cards|tcgplayer)\b.*$|\b\d+ct\b|\(\d+ct\)`)
	// codeRe matches a set's code, and its number at Lorcana.
	codeRe = regexp.MustCompile(`(?i)[\[(]?\b(?:(OP|EB|ST|GD|SC|SV|ME|SWSH|SM|PRB)[- ]?(\d+(?:\.5)?)|set (\d+)\b)[\])]?`)
	// countRe matches a count of products sold as one.
	countRe = regexp.MustCompile(`(?i)\b(?:set of|all|x) ?(\d+)\b|^(\d+)x? `)
	// bundledRe matches a bundle's count of packs. Pokemon's booster bundle has six.
	bundledRe = regexp.MustCompile(`(?i)\b(\d+)[- ]packs?(?: booster)? bundle\b`)
	// volumeRe matches a product's number in its series.
	volumeRe = regexp.MustCompile(`(?i)\bvol(?:ume|\.)? ?0*(\d+)\b`)
	// packsRe matches a count of packs, which one pack does not hold.
	packsRe = regexp.MustCompile(`(?i)\((?:[2-9]|[1-9]\d+) packs?\)`)
	// firstRe matches the print run that is not the unlimited one.
	firstRe = regexp.MustCompile(`(?i)\b(?:1st|first)\b`)
	// setNoteRe matches the set some shops repeat behind a title.
	setNoteRe = regexp.MustCompile(`\s*\(([A-Z0-9]{3,5})\)?$`)
	// editionRe matches the print run of a Yu-Gi-Oh product.
	editionRe = regexp.MustCompile(`(?i)[\[(]?\b(?:1st|first|unlimited|unl\.?) edition\b[\])]?|\bunlimited\b`)
	// packArtRe matches the picture on a booster pack, which is one product
	// in all of them.
	packArtRe = regexp.MustCompile(`(?i)(\bbooster pack) -+ ([^-]+)$`)
	// notArtRe matches what else stands there.
	notArtRe = regexp.MustCompile(`(?i)\d|\b(?:set|bundle|edition|unlimited|shadowless|sleeved|blister|case|box)\b`)
	spaceRe  = regexp.MustCompile(`\s+`)
)

// wording respells a part of a title.
type wording struct {
	re   *regexp.Regexp
	with string
}

// englishLabels respell what reads as another language on an English product.
var englishLabels = []wording{
	{regexp.MustCompile(`(?i) \(boite / box\)|\bboite booster / booster box\b`), " Booster Box"},
	{regexp.MustCompile(`(?i)\(paquet / pack\)`), "Booster Pack"},
	{regexp.MustCompile(`(?i)[- ]+jp (raging bolt)\b`), " (JP $1)"},
}

// wordings respell a title the way the datastore names its products.
var wordings = map[matcher.Game][]wording{
	matcher.GameMagic: {
		{regexp.MustCompile(`(?i)\buniverses beyond\b:?`), " "},
		{regexp.MustCompile(`(?i)^strixhaven ((?:collector|set|draft) booster)\b`), "Strixhaven: School of Mages $1"},
		{regexp.MustCompile(`(?i)\b(double masters) vip booster\b`), "$1 VIP Edition Booster"},
		{regexp.MustCompile(`(?i)\bgame night 2019 edition\b`), "Magic Game Night 2019 Set"},
		{regexp.MustCompile(`(?i)\bsan diego comic-con planeswalker box set\s+- 2013\b`), "SDCC 2013 Black Planeswalkers Set"},
		{regexp.MustCompile(`(?i)\bsan diego comic-con planeswalker box set\s+- 2018\b`), "SDCC 2018 Planeswalker Set"},
		{regexp.MustCompile(`(?i)^ikoria commander:`), "Commander 2020 Commander Deck"},
		{regexp.MustCompile(`(?i)\(FF[IVX]+\)`), " "},
		{regexp.MustCompile(`(?i)\bcollector edition\b`), "Collector's Edition"},
		{regexp.MustCompile(`(?i)\bwarhammer 40k\b`), "Warhammer 40,000"},
		{regexp.MustCompile(`(?i)\b(secret lair x warhammer) 40,000\b`), "$1 40000"},
		{regexp.MustCompile(`(?i)\bsecret lair x sonic:`), "Secret Lair x Sonic the Hedgehog"},
		{regexp.MustCompile(`(?i)\bgod of war norse myth\b`), "God of War Norse"},
		{regexp.MustCompile(`(?i)\bthe last of us part one\b`), "The Last of Us Part I"},
		{regexp.MustCompile(`(?i)\betched foil\b`), "Etched"},
		{regexp.MustCompile(`(?i)\bprelease\b`), "Prerelease"},
		{regexp.MustCompile(`(?i)\bprerelease$`), "Prerelease Pack"},
		{regexp.MustCompile(`(?i)\b3rd edition/revised\b`), "Revised Edition"},
		{regexp.MustCompile(`(?i)\bportal: three kingdoms 2-player starter set\b`), "Portal Three Kingdoms Two Player Starter"},
		{regexp.MustCompile(`(?i)\b2[- ]player starter set\b`), "Two Player Starter Set"},
		{regexp.MustCompile(`(?i)\bplanechase 2012 game pack\b`), "Planechase 2012 Deck"},
		{regexp.MustCompile(`(?i)\bkaladesh - booster battle pack\b`), "Kaladesh Two Player Booster Battle Pack"},
		{regexp.MustCompile(`(?i)\b1996 pro tour collector set\b.*`), "Pro Tour Collector Set"},
		{regexp.MustCompile(`(?i)\bholiday collector booster\b`), "Special Edition Collector Booster"},
		{regexp.MustCompile(`(?i)\bholiday scene box\b`), "Scene Box"},
		{regexp.MustCompile(`(?i)\((?:abzan|jeskai|sultai|mardu|temur)\)`), " "},
		{regexp.MustCompile(`(?i)\bral, caller of storms\b`), "Ral"},
		{regexp.MustCompile(`(?i)^(duels of the planeswalkers) - (\D+)$`), "$1 $2 Deck"},
		{regexp.MustCompile(`(?i)\bpre-release\b`), "Prerelease"},
		{regexp.MustCompile(`(?i)\bspiderman\b`), "Spider-Man"},
		{regexp.MustCompile(`(?i)\bsecret lair series\b:?`), "Secret Lair Drop"},
		{regexp.MustCompile(`(?i)\bscene boxes\b`), "Scene Box"},
		{regexp.MustCompile(`(?i)\bLOTR\b|\bsecret lair x playstation -`), " "},
		{regexp.MustCompile(`(?i)\b(?:M\d\d )?magic (20\d\d)(?: \(?M\d\d\)?)?`), "$1 Core Set"},
		{regexp.MustCompile(`(?i)\bportal 3 kingdoms\b`), "Portal Three Kingdoms"},
		{regexp.MustCompile(`(?i)^(duel decks\b.*\w)[ -]+box$`), "$1"},
		{regexp.MustCompile(`(?i)\b10th edition\b`), "Tenth Edition"},
		{regexp.MustCompile(`(?i)\b9th edition\b`), "Ninth Edition"},
		{regexp.MustCompile(`(?i)\b8th edition\b`), "Eighth Edition"},
		{regexp.MustCompile(`(?i)\b7th edition\b`), "Seventh Edition"},
		{regexp.MustCompile(`(?i)\b6th edition\b`), "Classic Sixth Edition"},
		{regexp.MustCompile(`(?i)\b5th edition\b`), "Fifth Edition"},
		{regexp.MustCompile(`(?i)\b4th edition\b`), "Fourth Edition"},
		{regexp.MustCompile(`(?i)^strixhaven commander 2021\b`), "Commander 2021 Commander Deck"},
		{regexp.MustCompile(`(?i)\bbooster case\b`), "Booster Box Case"},
		{regexp.MustCompile(`(?i)\bplanechase game pack\b`), "Planechase 2009 Deck"},
		{regexp.MustCompile(`\bEN\b`), "English"},
		{regexp.MustCompile(`(?i)\bTMNT\b`), "Teenage Mutant Ninja Turtles"},
		{regexp.MustCompile(`(?i)\bdungeons (?:&|and) dragons:?|\bout of the vault\b|\bfinal fantasy (?:vi|vii|x|xiv)\b|\s*\([a-z]{3}\)$|\bregular\b`), " "},
		{regexp.MustCompile(`(?i)^strixhaven(?:: school of mages)?(?: 2021)?(?: -)? commander deck\b`), "Commander 2021 Commander Deck"},
		{regexp.MustCompile(`(?i)\bikoria:? lair of behemoths(?: -)? commander (?:deck|2020)\b|\bcommander 2020:? ikoria\b`), "Commander 2020 Commander Deck"},
		{regexp.MustCompile(`(?i)\bbooster box \(mythic edition\)|\bmythic edition box set\b`), "Mythic Edition"},
		{regexp.MustCompile(`(?i)\bbeyond collector booster\b`), "Collector Booster"},
		{regexp.MustCompile(`(?i)\bbooster(?: packs?)? display\b`), "Booster Box"},
		{regexp.MustCompile(`(?i)\((?:[WUBRG]{1,5}|(?:(?:white|blue|black|red|green)[-/]?)+)\)`), " "},
		{regexp.MustCompile(`(?i)[\[(]?\bnon-?foil\b(?: edition\b)?[\])]?`), " "},
		{regexp.MustCompile(`(?i)\b(?:traditional )?foil edition\b`), "Foil"},
		{regexp.MustCompile(`(?i)\bdrop series\b`), "Drop"},
		{regexp.MustCompile(`(?i)\bplaystation super ?drop\b`), " "},
		{regexp.MustCompile(`(?i)\bcollector(?:'s)? commander deck\b`), "Collector's Edition Commander Deck"},
		{regexp.MustCompile(`(?i)\bprerelease kit\b`), "Prerelease Pack"},
		{regexp.MustCompile(`(?i)\b(?:60-card )?themed? deck`), "60-Card Theme Deck"},
		{regexp.MustCompile(`(?i)\bD&D\b`), " "},
	},
	matcher.GamePokemon: {
		{regexp.MustCompile(`(?i)\b(?:2023|2024) (charizard ex (?:super-)?premium)`), "$1"},
		{regexp.MustCompile(`(?i)^2022 SWSH ultra premium collection charizard$`), "Sword & Shield Ultra-Premium Collection: Charizard"},
		{regexp.MustCompile(`(?i)\bdeck crafter's collection(?: \[2026\])?$`), "Deck Crafter's Collection - Meowth ex"},
		{regexp.MustCompile(`(?i)\bbuild and battle\b`), "Build & Battle"},
		{regexp.MustCompile(`(?i)\b3pk blister\b`), "3 Pack Blister"},
		{regexp.MustCompile(`^(?:SWSH|SM|SV|ME) `), ""},
		{regexp.MustCompile(`(?i)\bprerelease kit - build & battle box\b`), "Build & Battle Box"},
		{regexp.MustCompile(`(?i)\b1[- ]pack blister\b(:? \w)`), "Single Pack Blister$1"},
		{regexp.MustCompile(`(?i)\bchampions? path (\w+ V) box\b`), "Champion's Path Collection $1"},
		{regexp.MustCompile(`(?i)\bchampions? path special collection\b`), "Champion's Path Premium Collection"},
		{regexp.MustCompile(`(?i)\b(shiny crobat) VMAX premium collection\b`), "$1"},
		{regexp.MustCompile(`(?i)\(wave \d reprint\)`), " "},
		{regexp.MustCompile(`(?i)\b(shining fates mini tin - \w+) & .*`), "$1"},
		{regexp.MustCompile(`(?i)\b(trainer'?s toolkit 20\d\d) \([a-z]+\)`), "$1"},
		{regexp.MustCompile(`(?i)\b(team \w+) \((?:red|blue|yellow)\)`), "$1"},
		{regexp.MustCompile(`(?i)\bpremiere deck holder\b`), "Premier Deck Holder"},
		{regexp.MustCompile(`(?i)^.*\bcollector'?s chest \((?:autumn|fall) (20\d\d)\)`), "Fall $1 Collector Chest"},
		{regexp.MustCompile(`(?i)^world championship deck (20\d\d) (?:masters?|seniors?|juniors?) (?:winners?|champion|runner-up|(?:semi)?finalist) `), "$1 World Championship Deck: "},
		{regexp.MustCompile(`(?i)\((?:blue|green|red|yellow|purple|pink) & (?:blue|green|red|yellow|purple|pink)\)`), " "},
		{regexp.MustCompile(`(?i)\b(stacking tin - \w+) \([a-z]+\)`), "$1"},
		{regexp.MustCompile(`(?i)\bback to school (20\d\d) eraser set\b`), "Back to School Eraser Blister $1"},
		{regexp.MustCompile(`(?i)\btrick or trade booster pack (20\d\d)\b`), "Trick or Trade BOOster Bundle $1 - Mini Booster Pack"},
		{regexp.MustCompile(`(?i)\b(prize pack series \w+) booster pack\b`), "Play! Pokemon $1"},
		{regexp.MustCompile(`(?i)\b(mega battle deck: mega \w+)$`), "$1 ex"},
		{regexp.MustCompile(`(?i)^(.*\belite trainer box) - mega \w+(?: [xy])?$`), "$1"},
		{regexp.MustCompile(`(?i)\belite trainer$|\b(?:elite trainer box )?ETB\b`), "Elite Trainer Box"},
		{regexp.MustCompile(`(?i) -+ ?(?:scarlet (?:&|and) violet|sword (?:&|and) shield|sun (?:&|and) moon|mega evolution) - `), " - "},
		{regexp.MustCompile(`(?i)\b30th celebration anniversary\b`), "30th Celebration"},
		{regexp.MustCompile(`(?i)\bcollection box\b`), "Collection"},
		{regexp.MustCompile(`(?i)\((?:black bolt & white flare|30th anniversary)\)`), " "},
		{regexp.MustCompile(`(?i)\b(?:pack booster blister|pack blister booster)\b`), "Pack Blister"},
		{regexp.MustCompile(`(?i)\b(sword (?:&|and) shield|mega evolution)(?: -)? base set\b`), "$1"},
		{regexp.MustCompile(`(?i)\bknockout\b`), "Knock Out"},
		{regexp.MustCompile(`(?i)\bsleeved booster case\b`), "Sleeved Booster Pack Case"},
		{regexp.MustCompile(`(?i)\bprerelease build & battle (?:kit|box)\b|\bbuild & battle kit\b`), "Build & Battle Box"},
		{regexp.MustCompile(`(?i)\bbuild & battle$`), "Build & Battle Box"},
		{regexp.MustCompile(`(?i)\bbuild & battle (?:display )?box display\b`), "Build & Battle Display"},
		{regexp.MustCompile(`(?i)\bloose booster\b`), "Booster"},
	},
	matcher.GameOnePiece: {
		{regexp.MustCompile(`(?i) - english$`), ""},
		{regexp.MustCompile(`(?i)\bheroines special set$`), "One Piece Heroines Special Set (Sealed Promotional Bundle)"},
		{regexp.MustCompile(`(?i)^(?:one piece )?\[DP-\d+\] double pack (vol\. \d+) \[OP-?\d+\]`), "Double Pack Set $1"},
		{regexp.MustCompile(`(?i)\(?\b(?:IB|DP)-0?(\d+)\b\)?`), "Vol. $1"},
		{regexp.MustCompile(`(?i)[\[(]SD-\d+[\])]:?`), " "},
		{regexp.MustCompile(`(?i)\bbooster display\b`), "Booster Box"},
		{regexp.MustCompile(`(?i)\bbooster case\b`), "Booster Box Case"},
	},
	matcher.GameYuGiOh: {
		{regexp.MustCompile(`(?i)^2023 (speed duel gx) box`), "$1"},
		{regexp.MustCompile(`(?i)\bkaiba legendary collection box unlimited edition \(2025 reprint\)`), "Legendary Collection Kaiba Box Set [Unlimited] (2020 Date Reprint)"},
		{regexp.MustCompile(`(?i)\bbattles of legend: chapter 1 - 1st edition case of 8$`), "Battles of Legend: Chapter 1 Box Display"},
		{regexp.MustCompile(`(?i)\btuckbox\b`), "Tuck Box (Retail Exclusive)"},
		{regexp.MustCompile(`(?i)\begyptian gods? structure deck\b`), "Egyptian God Deck"},
		{regexp.MustCompile(`(?i)\blegendary 5D'?s deck collection\b`), "Legendary 5D's: Box Set"},
		{regexp.MustCompile(`(?i)\b5D'?s starter deck: 2010 duelist toolbox\b`), "Duelist Toolbox Starter Deck"},
		{regexp.MustCompile(`(?i)\bholiday box 20\d\d: (.+)$`), "$1 Box"},
		{regexp.MustCompile(`(?i)\bfirst edition\b`), "1st Edition"},
		{regexp.MustCompile(`(?i)\bmega[- ]tin mega[- ]pack\b`), "Mega-Pack"},
		{regexp.MustCompile(`(?i)\bdisplay box\b|\b\d+-box display\b`), "Display"},
		{regexp.MustCompile(`\([A-Z]{4}\)`), " "},
		{regexp.MustCompile(`(?i)\bbooster case\b`), "Booster Box Case"},
		{regexp.MustCompile(`(?i)\bbooster display\b`), "Booster Box"},
		{regexp.MustCompile(`(?i)\bchronicles(?: deck)?:? *-? *(?:structure deck *-? *)?spirit charmers\b(?: structure deck\b)?`), "The Chronicles Deck: Spirit Charmers (All-Foil Edition) Deck"},
	},
	matcher.GameLorcana: {
		{regexp.MustCompile(`(?i)\busula's\b`), "Ursula's"},
		{regexp.MustCompile(`(?i)^(?:reign of jafar gift set|ursula's return)[: ]+(illumineer's quest\b)`), "$1"},
		{regexp.MustCompile(`(?i)\bstarter deck(?::| -) (?:[^()/]+ \()?(amber|amethyst|emerald|ruby|sapphire|steel) ?/ ?(amber|amethyst|emerald|ruby|sapphire|steel)(?:\)| - \w+$)`), "Starter Deck ($1 & $2)"},
		{regexp.MustCompile(`(?i)^[^()]+ \((amber|amethyst|emerald|ruby|sapphire|steel) ?/ ?(amber|amethyst|emerald|ruby|sapphire|steel)\) (.+ starter deck)\b`), "$3 ($1 & $2)"},
		{regexp.MustCompile(`(?i)\b(amber|amethyst|emerald|ruby|sapphire|steel) ?/ ?(amber|amethyst|emerald|ruby|sapphire|steel) starter deck \([^()]+\)`), "Starter Deck ($1 & $2)"},
		{regexp.MustCompile(`(?i)\bdisney 100 collector's set\b`), "Disney100 Collector's Edition"},
		{regexp.MustCompile(`(?i)\bstarter deck - (\w+ & \w+) \([^()]+\)`), "Starter Deck ($1)"},
		{regexp.MustCompile(`(?i)(?:\b[il]llumineer'?s )?\btrove\b`), "Illumineer's Trove"},
		{regexp.MustCompile(`(?i)\bbooster display\b`), "Booster Box"},
		{regexp.MustCompile(`(?i)\bset of all\b`), "Set of"},
		{regexp.MustCompile(`(?i)\bpre-?release (?:pack|kit)\b`), "Prerelease Box"},
	},
	matcher.GameRiftbound: {
		{regexp.MustCompile(`(?i)\bbooster(?: display)? box\b`), "Booster Display"},
		{regexp.MustCompile(`(?i)\bbooster case\b`), "Booster Display Case"},
		{regexp.MustCompile(`(?i)\bvault\b(?: bundle\b)?`), "Vault Bundle"},
		{regexp.MustCompile(`(?i)- deck\b`), "Champion Deck"},
		{regexp.MustCompile(`(?i)(?:\b(?:champion|showdown) decks?\b[: -]*)?\b(\w+) vs?\.? (\w+)(?: showdown decks?)?$`), "Showdown Decks: $1 vs $2"},
		{regexp.MustCompile(`(?i)\bproving grounds\b(?: box set\b)?`), "Origins - Proving Grounds Box Set"},
	},
	matcher.GamePalworld: {
		{regexp.MustCompile(`(?i)[\[(]?\b1st edition\b[\])]?`), " "},
	},
	matcher.GameGundam: {
		{regexp.MustCompile(`(?i)\bultimate deck\b`), "Starter Deck"},
		{regexp.MustCompile(`(?i)\bpremium collection\b.*? assemble set -\s+(.+) \((PC\w+)\)`), "Premium Card Collection Gundam Assemble - Mobile Suit Gundam $1 [$2]"},
		{regexp.MustCompile(`(?i)\bpremium accessory set - (.+) \((PB\w+)\)`), "[$2] Premium Accessory Set - Mobile Suit Gundam: $1"},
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

// entry is one product of the datastore as the words of its name and
// of its set's.
type entry struct {
	uuid    string
	setCode string
	length  int
	foreign bool
	words   map[string]bool
	set     map[string]bool
}

// Finder finds the datastore's product a listing's title names.
type Finder struct {
	backend  *matcher.Backend
	products []entry
	sets     []map[string]bool
}

// New returns a finder over the backend's sealed products.
func New(b *matcher.Backend) *Finder {
	f := &Finder{backend: b}
	for _, set := range b.Sets {
		f.sets = append(f.sets, wordsOf(set.Name))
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
		if b.Game == matcher.GameOnePiece || b.Game == matcher.GameRiftbound {
			name = gameBrands[b.Game].ReplaceAllString(name, " ")
		}
		p := entry{uuid: uuid, setCode: co.SetCode, length: len(strings.Fields(name)), foreign: matcher.SealedIsLanguageVariant(name), words: wordsOf(name)}
		set, err := b.GetSet(co.SetCode)
		if err == nil {
			p.set = wordsOf(set.Name)
		}
		f.products = append(f.products, p)
	}
	return f
}

// themeShelfRe matches a shelf of theme decks, which some shops title by the
// deck's name alone.
var themeShelfRe = regexp.MustCompile(`(?i)\btheme decks?\b`)

var (
	// commanderCaseRe matches a set's commander decks sold as one.
	commanderCaseRe = regexp.MustCompile(`(?i)\bcommander(?: decks?)?(?: ((?:collector'?s|premium) edition))? (?:case|display|set|bundle)(?: \(?((?:collector'?s|premium) edition)\)?)?(?: [(\[](?:set of )?\d[^)\]]*[)\]])?$`)
	// commanderSetRe matches the ones not said to be a case.
	commanderSetRe = regexp.MustCompile(`(?i)\bcommander(?: decks?)?(?: (?:collector'?s|premium) edition)? (?:set|bundle)\b`)
)

// packShelfRe matches a shelf of booster packs.
var packShelfRe = regexp.MustCompile(`(?i)\bbooster packs?\b`)

// heroTitleRe matches what follows the hero's name in a deck's, "Bravo,
// Flattering Showman (Guardian)".
var heroTitleRe = regexp.MustCompile(`(?:, [^,()\[\]]+)?(?: \([^()]+\))?$`)

// containerWords say what a product comes in, and kindWords what sort of it.
var (
	containerWords = []string{"pack", "box", "boxe", "display", "bundle", "case", "kit", "tin"}
	kindWords      = []string{"foil", "prerelease", "bundle", "collector", "draft", "play", "jumpstart", "commander", "case", "gift", "scene", "sleeved", "blister", "special", "premium", "theme"}
)

var wordRe = regexp.MustCompile(`[a-z0-9]+`)

// wordsOf are the words of a name that tell products apart, singular.
func wordsOf(name string) map[string]bool {
	words := map[string]bool{}
	name = strings.NewReplacer("'", "", "\u2019", "", "\u00e9", "e").Replace(strings.ToLower(name))
	for _, word := range wordRe.FindAllString(name, -1) {
		switch word {
		case "the", "a", "of", "and", "x", "disney", "lorcana":
			continue
		case "ii":
			word = "2"
		case "iii":
			word = "3"
		case "volume":
			word = "vol"
		}
		if len(word) > 3 {
			word = strings.TrimSuffix(word, "s")
		}
		words[word] = true
	}
	return words
}

// phraseOf is a name in lower case, stripped of its punctuation.
func phraseOf(name string) string {
	return " " + strings.Join(wordRe.FindAllString(strings.ToLower(strings.ReplaceAll(name, "'", "")), -1), " ") + " "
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

// Find returns the product a listing's title names, or why there is none. The
// shelf is where the shop files it, and dearest the most a variant for sale
// costs, in dollars. A title that names none as written is asked again respelled.
func (f *Finder) Find(title, shelf string, dearest float64) (uuid, reason string) {
	own := gameBrands[f.backend.Game].MatchString(title)
	for game, brand := range gameBrands {
		if !own && game != f.backend.Game && brand.MatchString(title) {
			return "", Other
		}
	}
	for _, wording := range englishLabels {
		title = wording.re.ReplaceAllString(title, wording.with)
	}
	uuid, reason = f.find(title, shelf, dearest)
	if uuid != "" {
		return uuid, ""
	}
	// No respelling makes a worn product new, or a foreign one English
	if wornRe.MatchString(title) {
		return "", reason
	}
	for _, again := range f.respell(title) {
		if reason == Foreign {
			uuid = f.namesLanguage(again)
		} else {
			uuid, _ = f.find(again, shelf, dearest)
		}
		if uuid != "" {
			return uuid, ""
		}
	}
	return "", reason
}

// respell rewrites a title by the wordings that only one that names nothing
// needs, most telling first.
func (f *Finder) respell(title string) []string {
	game := f.backend.Game
	plain := tidy(plainChars.Replace(gameBrands[game].ReplaceAllString(title, " ")))
	name := plain
	for _, wording := range slices.Concat(respellings[""], respellings[game]) {
		name = tidy(wording.re.ReplaceAllString(name, wording.with))
	}
	if losesKind(plain, name) {
		return nil
	}
	var names []string
	// A case holds one of each deck, which the datastore calls their set too
	if game == matcher.GameMagic && commanderCaseRe.MatchString(name) {
		if !commanderSetRe.MatchString(name) {
			names = append(names, commanderCaseRe.ReplaceAllString(name, "Commander Deck Display $1$2"))
		}
		names = append(names,
			commanderCaseRe.ReplaceAllString(name, "Commander Decks $1$2 Set of 4"),
			commanderCaseRe.ReplaceAllString(name, "Commander Decks $1$2 Set of 5"))
	}
	if name != plain {
		names = append(names, name)
	}
	return names
}

// tellingRe matches the words that tell a product from another of the same name.
var tellingRe = regexp.MustCompile(`\b(?:case|binder|spring|summer|autumn|fall|winter|20\d\d|(?:collector'?s|premium) edition|half|lot|poster)\b`)

// losesKind says whether a respelling drops one of those words, or an
// accessory's. A booster display is a box, and a case or a display may be the
// set of all it holds.
func losesKind(title, again string) bool {
	title, again = strings.ToLower(title), strings.ToLower(again)
	left := wordsOf(again)
	set := left["set"] && countRe.MatchString(again)
	if wordsOf(title)["display"] && !left["display"] && !set && !(left["booster"] && left["box"]) {
		return true
	}
	for _, word := range slices.Concat(tellingRe.FindAllString(title, -1), notSealedRe.FindAllString(title, -1)) {
		if !strings.Contains(again, word) && !(word == "case" && set) {
			return true
		}
	}
	return false
}

// find returns the product a title names as written, or why there is none.
func (f *Finder) find(title, shelf string, dearest float64) (uuid, reason string) {
	b := f.backend
	if foreignRe.MatchString(title) || matcher.SealedIsLanguageVariant(title) || matcher.SealedIsLanguageVariant(shelf) {
		uuid := f.namesLanguage(title)
		if uuid != "" {
			return uuid, ""
		}
		return "", Foreign
	}
	if severalRe.MatchString(title) {
		return "", Several
	}
	if wornRe.MatchString(title) {
		return "", Worn
	}

	names, set := f.names(title)
	if themeShelfRe.MatchString(shelf) && !wordsOf(title)["deck"] {
		names = append(names, names[0]+" Theme Deck")
	}
	// A dear "Play Booster" is the box
	said, most := wordsOf(title), 75.0
	switch {
	case said["collector"]:
		most = 225
	case b.Game != matcher.GameMagic:
		most = 40
	}
	if said["booster"] && !said["blister"] && !saysAny(said, containerWords) && dearest > most {
		return "", Several
	}
	// A box among the packs at a pack's price is one
	if said["booster"] && said["box"] && dearest < 30 && packShelfRe.MatchString(shelf) && !wordsOf(shelf)["box"] {
		return "", Several
	}
	for _, name := range names {
		uuid := f.byWords(name, set)
		if uuid != "" && f.fits(title, uuid) {
			co, err := b.GetUUID(uuid)
			// "Playmat Collection - Playmat" is out of the box
			if err == nil && endsAsAccessory(name) && !endsAsAccessory(co.Name) {
				return "", Other
			}
			if dearest > most && f.packBySet(said, uuid) {
				return "", Several
			}
			return uuid, ""
		}
	}
	// Only now, as "Event Deck" and "Token Triumph" are products too
	if notSealedRe.MatchString(title) {
		return "", Other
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
		if set != "" && co.SetCode != set && !within(wordsOf(co.Name), wordsOf(name)) {
			continue
		}
		said, words := wordsOf(name), wordsOf(co.Name)
		agree := !slices.ContainsFunc(kindWords, func(kind string) bool { return said[kind] != words[kind] })
		if f.namesAnother(name, uuid) || f.namesNumber(name, uuid) {
			continue
		}
		// Nor is one of them a display, though a booster box is
		if words["display"] && !said["display"] && !(said["booster"] && said["box"] && !said["bundle"]) {
			continue
		}
		if f.namesBoth(said, co.SetCode, words) {
			return "", Several
		}
		// A display of boxes is not one of them
		if said["display"] && !words["display"] && !words["set"] && (said["box"] || !words["box"]) {
			continue
		}
		if agree && saidCount(title) == saidCount(co.Name) && f.fits(title, uuid) {
			if dearest > most && f.packBySet(wordsOf(title), uuid) {
				return "", Several
			}
			return uuid, ""
		}
	}
	return "", NoMatch
}

// packBySet says whether a title found a booster pack by the "pack" of its
// set's name alone, "Mastery Pack - Guardian", which the box goes by too.
func (f *Finder) packBySet(said map[string]bool, uuid string) bool {
	i := slices.IndexFunc(f.products, func(p entry) bool { return p.uuid == uuid })
	if i < 0 || said["booster"] {
		return false
	}
	p := f.products[i]
	return p.set["pack"] && p.words["booster"] && p.words["pack"] && !p.words["box"]
}

// endsAsAccessory says whether a name closes with what is not sealed product.
func endsAsAccessory(name string) bool {
	found := notSealedRe.FindAllStringIndex(name, -1)
	return len(found) > 0 && found[len(found)-1][1] == len(name)
}

// fits says whether a product can be what a title counts out in packs and is of
// the volume and, in Yu-Gi-Oh, the print run it names, where both name one.
func (f *Finder) fits(title, uuid string) bool {
	co, err := f.backend.GetUUID(uuid)
	if err != nil {
		return false
	}
	words := wordsOf(co.Name)
	if packsRe.MatchString(title) && words["pack"] && !words["box"] && !words["display"] && !words["case"] && !words["bundle"] && !words["set"] {
		return false
	}
	ourVol, theirVol := volumeRe.FindStringSubmatch(title), volumeRe.FindStringSubmatch(co.Name)
	if ourVol != nil && theirVol != nil && ourVol[1] != theirVol[1] {
		return false
	}
	bundled := bundledRe.FindStringSubmatch(title)
	if f.backend.Game == matcher.GamePokemon && bundled != nil && bundled[1] != "6" && words["bundle"] {
		return false
	}
	if f.backend.Game != matcher.GameYuGiOh {
		return true
	}
	ours, theirs := editionRe.FindString(title), editionRe.FindString(co.Name)
	return ours == "" || theirs == "" || firstRe.MatchString(ours) == firstRe.MatchString(theirs)
}

// namesLanguage returns the one product whose own name says the language of a
// title that has the same words, "Duel Decks: Jace vs. Chandra Japanese".
func (f *Finder) namesLanguage(title string) string {
	names, _ := f.names(title)
	var found []string
	for _, p := range f.products {
		if p.foreign && slices.ContainsFunc(names, func(name string) bool { return maps.Equal(wordsOf(name), p.words) }) {
			found = append(found, p.uuid)
		}
	}
	if len(found) != 1 {
		return ""
	}
	return found[0]
}

// byWords returns the one product a name spells out, where the name may leave
// out words of the product's set and say others of it. A code the title gave
// already settled the set.
func (f *Finder) byWords(name, setCode string) string {
	said := wordsOf(name)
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
	var exact, near []entry
	for _, p := range f.products {
		if setCode != "" && p.setCode != setCode {
			continue
		}
		if maps.Equal(said, p.words) {
			exact = append(exact, p)
			continue
		}
		free := map[string]bool{"deck": said["commander"] && p.set["commander"], "box": !boxed && !said["booster"], "set": !boxed && !said["booster"], "theme": !boxed && !said["booster"]}
		if !telling || !within(said, p.words, p.set) || !within(p.words, said, p.set, free) {
			continue
		}
		if setCode == "" && !within(p.words, said, free) && f.namesNarrower(said, p.set) {
			continue
		}
		near = append(near, p)
	}
	// "Duel Decks: Jace vs. Vraska" and its "Jace Deck" have the same words
	slices.SortStableFunc(exact, func(a, b entry) int { return cmp.Compare(a.length, b.length) })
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
// part of another's, "Double Masters" beside "Double Masters 2022", and says
// no number that only the other has.
func (f *Finder) namesNarrower(said, wider map[string]bool) bool {
	return slices.ContainsFunc(f.sets, func(set map[string]bool) bool {
		if len(set) == 0 || len(set) >= len(wider) || !within(set, wider) || !within(set, said) {
			return false
		}
		for word := range wider {
			if numberRe.MatchString(word) && said[word] && !set[word] {
				return false
			}
		}
		return true
	})
}

var (
	numberRe = regexp.MustCompile(`^\d+$`)
	// numberedRe matches the number of a series a name opens with.
	numberedRe = regexp.MustCompile(`(?i)^(?:[a-z']+ )+?([2-9])(?: [a-z]|:|$)`)
)

// namesNumber says whether a name opens with a number in a series that the
// product found, its set and its set's code do not have, "Hidden Arsenal 5".
func (f *Finder) namesNumber(name, uuid string) bool {
	m := numberedRe.FindStringSubmatch(name)
	i := slices.IndexFunc(f.products, func(p entry) bool { return p.uuid == uuid })
	if m == nil || i < 0 {
		return false
	}
	p := f.products[i]
	return !p.words[m[1]] && !p.set[m[1]] && !strings.HasSuffix(p.setCode, m[1])
}

// eraRe matches the code or era Pokemon's sets are listed under.
var eraRe = regexp.MustCompile(`^[A-Z]+\d*(?::| -) `)

// namesAnother says whether a name spells out a set, of two words or more, that
// is not the product's. Pokemon's series are named beside a set, and Lorcana's quests are sold under the set of their season.
func (f *Finder) namesAnother(name, uuid string) bool {
	i := slices.IndexFunc(f.products, func(p entry) bool { return p.uuid == uuid })
	if i < 0 || f.backend.Game == matcher.GameLorcana {
		return false
	}
	p, said := f.products[i], phraseOf(name)
	if f.backend.Game == matcher.GamePokemon {
		// Two sets share some collections, and others are filed under neither
		own, err := f.backend.GetSet(p.setCode)
		if err == nil && strings.Contains(said, phraseOf(eraRe.ReplaceAllString(own.Name, ""))) ||
			p.set["miscellaneou"] && within(p.words, wordsOf(name)) && !f.setSells(said, p) {
			return false
		}
	}
	for _, set := range f.backend.Sets {
		title := set.Name
		if f.backend.Game == matcher.GamePokemon {
			title = eraRe.ReplaceAllString(title, "")
			if seriesRe.MatchString(title) {
				continue
			}
		}
		words := wordsOf(title)
		if len(words) > 1 && strings.Contains(said, phraseOf(title)) && !within(words, p.words, p.set) {
			return true
		}
	}
	return false
}

// setSells says whether a set the name spells out has its own product of the
// sort found, as 30th Celebration has "ex Battle Decks".
func (f *Finder) setSells(said string, found entry) bool {
	sort := maps.Clone(found.words)
	maps.DeleteFunc(sort, func(word string, _ bool) bool { return word[0] >= '0' && word[0] <= '9' })
	return slices.ContainsFunc(f.products, func(p entry) bool {
		set, err := f.backend.GetSet(p.setCode)
		if err != nil || p.setCode == found.setCode || !within(sort, p.words) {
			return false
		}
		title := eraRe.ReplaceAllString(set.Name, "")
		return len(wordsOf(title)) > 1 && !seriesRe.MatchString(title) && strings.Contains(said, phraseOf(title))
	})
}

// namesBoth says whether a name spells out a second product of the set beside
// the one found, "Heroes United & Villains Unleashed".
func (f *Finder) namesBoth(said map[string]bool, setCode string, found map[string]bool) bool {
	if !within(found, said) {
		return false
	}
	// lacks says whether words tell of something the others do not
	lacks := func(words, others map[string]bool) bool {
		for word := range words {
			if !others[word] && word != "booster" && !slices.Contains(containerWords, word) && !slices.Contains(kindWords, word) {
				return true
			}
		}
		return false
	}
	return slices.ContainsFunc(f.products, func(p entry) bool {
		return p.setCode == setCode && within(p.words, said) && lacks(p.words, found) && lacks(found, p.words)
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

var (
	// plainChars writes the shops' characters one way, and boxWords their boxes.
	plainChars = strings.NewReplacer("é", "e", "™", "", "’", "'")
	boxWords   = strings.NewReplacer("Booster Display Box", "Booster Box", "Booster Box Display", "Booster Box", "et of Two", "et of 2")
)

// tidy closes the gaps a rewrite leaves.
func tidy(name string) string {
	return strings.Trim(spaceRe.ReplaceAllString(name, " "), " :-|*")
}

// names rewrites a title toward the datastore's wording, most telling first,
// and returns the set its code gives.
func (f *Finder) names(title string) (names []string, set string) {
	game := f.backend.Game
	name := gameBrands[game].ReplaceAllString(title, " ")
	name = asideRe.ReplaceAllString(name, " ")
	if note := setNoteRe.FindStringSubmatch(name); note != nil {
		noted, err := f.backend.GetSet(note[1])
		if err == nil {
			name = strings.TrimSuffix(strings.TrimSuffix(name, note[0]), " - "+noted.Name)
		}
	}
	name = tidy(boxWords.Replace(plainChars.Replace(name)))
	plain := name
	for _, wording := range wordings[game] {
		name = tidy(wording.re.ReplaceAllString(name, wording.with))
	}

	code := codeRe.FindStringSubmatch(name)
	if code != nil {
		number := cmp.Or(code[3], strings.ToUpper(code[1])+code[2])
		for _, try := range []string{number, strings.ToUpper(code[1]) + "0" + code[2], strings.ToUpper(code[1]) + "-" + code[2]} {
			found, err := f.backend.GetSet(cmp.Or(SetCodes[game][try], try))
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
		for _, name := range slices.Clone(names) {
			if art := packArtRe.FindStringSubmatch(name); art != nil && !notArtRe.MatchString(art[2]) {
				names = append(names, packArtRe.ReplaceAllString(name, "$1"))
			}
			// A set has several, each of its own card
			at := checklaneRe.FindStringIndex(name)
			if at != nil && wordRe.MatchString(strings.ToLower(name[at[1]:])) {
				names = append(names, checklaneRe.ReplaceAllString(name, "Single Pack Blister"), checklaneRe.ReplaceAllString(name, "Premium Checklane Blister"), name+" Line")
			}
		}
	}
	// The print run is said of products the datastore has in one alone
	if bare := tidy(editionRe.ReplaceAllString(name, " ")); game == matcher.GameYuGiOh && bare != name {
		names = append(names, bare)
	}
	if game == matcher.GameMagic {
		if foil := strings.ReplaceAll(name, "Rainbow Foil", "Foil"); foil != name {
			names = append(names, foil)
		}
		// Some drops have a rainbow foil alone, which a shop may not say
		if !strings.Contains(name, "Rainbow Foil") && !traditionalRe.MatchString(title) && strings.HasSuffix(name, " Foil") {
			names = append(names, strings.TrimSuffix(name, "Foil")+"Rainbow Foil")
		}
		// The datastore says the language of the drops it has in two
		if englishRe.MatchString(title) {
			for _, name := range slices.Clone(names) {
				names = append(names, name+" English")
			}
		}
		if foil := foilEditionRe.ReplaceAllString(plain, "Foil"); foil != plain {
			names = append(names, foil)
		}
		if kit := strings.ReplaceAll(name, "Prerelease Pack", "Prerelease Kit"); kit != name {
			names = append(names, kit)
		}
		names = append(names, f.draftBooster(name)...)
		if bare := boxSetRe.ReplaceAllString(name, ""); bare != name {
			names = append(names, bare)
		}
	}
	return append(names, plain), set
}

var (
	traditionalRe = regexp.MustCompile(`(?i)\btraditional\b`)
	foilEditionRe = regexp.MustCompile(`(?i)\b(?:traditional )?foil edition\b`)
	englishRe     = regexp.MustCompile(`(?i)[\[(]english[\])]`)

	checklaneRe = regexp.MustCompile(`(?i)\b(?:premium )?checklane blister\b(?: pack\b)?`)
	// boxSetRe matches what the datastore leaves out of a boxed product's name.
	boxSetRe       = regexp.MustCompile(`(?i)[ -]+(?:2-player )?box set$`)
	plainBoosterRe = regexp.MustCompile(`(?i)\bbooster (?:pack|box)\b`)
	boosterKindRe  = regexp.MustCompile(`(?i)\b(draft|set|collector|play|theme|jumpstart|vip|beyond|sleeved) booster\b`)
)

// draftBooster reads a booster of no named kind as a draft booster, where its
// set has no set booster it could be instead, and a draft booster as the plain
// one of the sets that had no other.
func (f *Finder) draftBooster(name string) []string {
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
