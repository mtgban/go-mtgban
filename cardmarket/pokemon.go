package cardmarket

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	cm "github.com/mtgban/go-cardmarket"

	"github.com/mtgban/go-mtgban/matcher"
)

// pokemonForeignExpansions names the Cardmarket Pokemon expansions that are
// Japanese or other non-English catalogs wearing an English set's name, so
// GetSetByName resolves them onto the English set: "Mystery of the Fossils"
// is Japan's Fossil, "Pokémon Jungle" trims down to Jungle, and "XY Promos"
// is the very name the datastore gives the English promos Cardmarket sells
// as "XY Black Star Promos"; "BW Promos" is likewise Japan's BW-P, the
// English shelf being "BW Black Star Promos". Without the gate their singles
// price English printings from another market's stock - 115 wrong landings
// when measured.
// The list is Cardmarket's own naming, which is why it lives here and not
// in the matcher: other storefronts mean the English set by some of these
// spellings.
//
// What proves each entry is the CardTrader bridge: none of the expansions'
// products link to a TCGplayer id in the English Pokemon catalog, while a
// genuinely English expansion's products overwhelmingly do. The bridge
// route stays open for them and answers nothing for the same reason.
//
// The value says whether a product naming a collector number may pass. The
// datastore's "XY Promos" set itself carries twelve Japanese promos under
// their ##/XY-P numbers - Mega Tokyo's Pikachu, the poncho Pikachus - and
// Cardmarket's numbered products land exactly on them; only its unnumbered
// products land on English printings. Everywhere else the wrong landings
// carry numbers too, so nothing passes.
var pokemonForeignExpansions = map[string]bool{
	"Advent of Arceus":                       false,
	"BW Promos":                              false,
	"Great Detective Pikachu":                false,
	"Magma Gang VS Aqua Gang: Double Crisis": false,
	"Mystery of the Fossils":                 false,
	"Pikachu Legendary Celebration":          false,
	"Pokémon Jungle":                         false,
	"Scarlet & Violet Battle Academy":        false,
	"The Glory of Team Rocket":               false,
	"XY Promos":                              true,
	// A shelf of Japanese vending, CD and magazine promos, the "_____'s
	// Pikachu" and "Imakuni?" kind, with no number on any of them.
	"Unnumbered Promos": false,
}

// pokemonCrossedLinks lists the products whose CardTrader link names another
// card's TCGplayer product, or the one basic energy of many printings; they
// resolve by their wording instead.
var pokemonCrossedLinks = map[int]bool{
	864380: true, // Lunatone, linked to Latios
	883858: true, // Gardevoir ex, linked to Scream Tail
	883865: true, // Scream Tail, linked to Gardevoir ex
	651753: true, // Metal Energy, linked to the HGSS basic
	275330: true, // Ledyba 73, linked to 72
	275331: true, // Ledyba 72, linked to 73
	275343: true, // Pineco 86, linked to 85
	275344: true, // Pineco 85, linked to 86
	275352: true, // Seel 95, linked to 94
	275353: true, // Seel 94, linked to 95
	275372: true, // Weedle 115, linked to 114
	275373: true, // Weedle 114, linked to 115
	865648: true, // Greninja BKP 40, linked to XY 41
	865649: true, // Greninja XY 41, linked to BKP 40
	// The Crown Zenith reverse-only basic energies, linked to the 2022
	// Unnumbered energies, whose own products carry the plain prices.
	695862: true, 695863: true, 695864: true, 695865: true,
	695866: true, 695867: true, 695868: true, 695869: true,
}

// pokemonStampLinks names, by Cardmarket product id, the TCGplayer product
// of the stamped, league, Countdown Calendar and promo copies Cardmarket
// sells under the plain card's name and number, or under a deck slot's
// number, which neither the bridge nor the wording tells from the plain
// card, and of the 2009 World Championship Dialga G and Dialga G LV.X, which
// CardTrader links to each other and the wording does not reach.
var pokemonStampLinks = map[int]int{
	280585: 488813, 295325: 131300, 295411: 131301, 295426: 131303,
	319255: 131861, 371657: 158422, 567076: 145860, 722693: 635612,
	722697: 600060, 722699: 681598, 749041: 527882, 749909: 545659,
	762531: 586555, 800144: 599656, 800837: 620552, 804338: 604492,
	819347: 628291, 833946: 634333, 841258: 664140, 841273: 663020,
	858716: 610125, 858724: 616155, 858734: 654647, 862171: 658501,
	882856: 232876, 901195: 181559,
	709526: 277675, 819261: 682462, 833291: 542066, 882903: 164204,
	705108: 475984, 705110: 476015, 705123: 476009, 705138: 475992,
	359292: 168219, 359295: 168220, 359322: 168222, 359325: 168221,
	550116: 219066, 550326: 219188, 764550: 658742, 833950: 219067,
	833952: 219065, 833969: 219099, 834011: 219165, 855028: 696170,
	855691: 702301, 868033: 724661, 868432: 681248, 882196: 153104, 882197: 153094,
	882198: 153106, 882199: 153108, 882200: 153083, 882201: 153089,
	882202: 153092, 882203: 153095, 882205: 153084, 882207: 153085,
	882210: 153096, 882214: 153105, 882215: 153107, 882216: 153110,
	882217: 153087, 882218: 153091, 882219: 153086, 882220: 153093,
	882221: 153088, 882222: 153090, 882223: 153097, 882224: 153102,
	882225: 153109, 894193: 704471, 916454: 714875, 916463: 714846,
	916469: 714870, 917602: 723261, 275578: 125567,
	450323: 227091, 450353: 251200, 671274: 126022, 671277: 126020,
	901314: 131305, 450558: 181195, 866035: 666591, 866037: 666603,
	790698: 617801, 804345: 617803, 888578: 695405,
	868953: 479894, 868955: 479895,
	865204: 663284, 742042: 499365, 726923: 681225, 838393: 649940,
	791827: 586830, 280579: 224355, 547906: 220092, 576708: 618732,
	727118: 515291, 727120: 515288, 766960: 547651, 789025: 576969,
	794900: 591109, 799715: 594469, 799716: 594470, 799718: 594471,
	800148: 599649, 801568: 604897, 801569: 598050, 828100: 637651,
	828101: 635481, 841266: 664145, 841269: 664056, 841271: 664141,
	841276: 664147, 854291: 659592, 921294: 734563, 873099: 704904,
	873102: 710279,
	766656: 599455, 766657: 599454, 766658: 599458, 766659: 599456,
	766660: 599457, 766661: 599453, 766662: 599460, 766663: 599459,
	805356: 604499, 805357: 604500, 805358: 604496, 805359: 604498,
	805360: 604497, 805361: 604501, 805362: 604494, 805363: 604495,
	835638: 703821, 835647: 703830, 835648: 703818, 835652: 703821,
	835655: 703811, 835656: 703814, 835658: 703824, 835679: 703877,
	835663: 703816, 835664: 703825, 835665: 703812, 835667: 703882,
	835668: 703807, 835670: 703873, 835673: 703810, 835674: 703874,
	835675: 703811, 835676: 703814, 835678: 703806, 835682: 703816,
	835683: 703812, 835684: 703813, 835686: 703882, 835687: 703882,
	835689: 703873, 835696: 703874, 835702: 703877, 835711: 703880,
	835642: 703837, 835649: 703808, 835650: 703819, 835671: 703808,
	835681: 703878, 835688: 703872, 368674: 481946, 398104: 181196,
	842736: 651098, 842738: 651037, 842740: 651115, 842742: 651100,
	842744: 651109, 842746: 651096, 842748: 651036, 842750: 651102,
	864381: 703861,
	371629: 166678, 576682: 228483, 671275: 126018, 769412: 563315,
	769414: 563316, 889722: 694695, 899735: 206825,
	275568: 123633, 275579: 125568, 275580: 125569, 275581: 127501,
	275582: 127502, 275583: 127503, 275584: 127505, 275586: 125897,
	280570: 167081, 280571: 107877, 280581: 236462, 280583: 240133,
	280584: 213023, 280586: 228153, 280587: 228158, 281812: 94751,
	281814: 94750, 281821: 94747, 281832: 131323, 281836: 94749,
	283081: 167078, 283082: 117599, 283084: 107876, 283085: 167077,
	295315: 133824, 295332: 133826, 295349: 133827, 311404: 148346,
	359270: 168174, 359271: 168175, 359272: 168176, 359273: 168177,
	359274: 168178, 359275: 168179, 359276: 168187, 359277: 168189,
	359278: 168190, 359279: 168191, 359280: 168192, 359281: 168194,
	359282: 168196, 359299: 168225, 359300: 168226, 359301: 168227,
	359302: 168228, 359303: 168229, 359304: 168230, 359305: 168231,
	359306: 168232, 359307: 168233, 359308: 168234, 359309: 168235,
	359310: 168236, 359311: 168237, 362859: 211500, 363930: 211491,
	371545: 153233, 371546: 178008, 371556: 116005, 371569: 164280,
	371571: 164284, 371573: 164215, 371576: 136746, 371577: 168539,
	371578: 136748, 371579: 136747, 371580: 168542, 371581: 168543,
	371582: 168540, 371583: 136749, 371602: 126179, 371624: 155064,
	371625: 155563, 371626: 158032, 371634: 177708, 371652: 134919,
	371654: 139858, 371659: 181786, 449138: 247303, 449198: 162816,
	449358: 520084, 449583: 153249, 449868: 519139, 450428: 130327,
	450433: 130328, 450443: 130330, 450608: 209336, 547876: 227649,
	549371: 126035, 562451: 234560, 562453: 234559, 562454: 234562,
	573478: 276377, 573479: 701479, 653294: 270479, 653295: 499397,
	660946: 279328, 671276: 126024, 684384: 187215, 700343: 449536,
	700345: 449535, 701490: 256322, 701491: 247422, 701495: 242775,
	701496: 242774, 701498: 213477, 701499: 213478, 701500: 209081,
	701501: 209438, 708073: 162459, 712643: 497055, 712644: 505059,
	721846: 505057, 722695: 257770, 722696: 723260, 734363: 516562,
	743884: 528309, 743885: 528307, 743886: 528428, 743888: 528308,
	748482: 557100, 749045: 546428, 749046: 505072, 750082: 91460,
	752372: 144670, 759873: 531251, 764517: 557104, 769416: 563317,
	769418: 563318, 770505: 557098, 774319: 557106, 780803: 562155,
	780804: 562160, 780805: 563014, 780806: 562157, 780807: 562158,
	780808: 562152, 780809: 562154, 780810: 562159, 785700: 610743,
	786105: 646871, 789015: 588382, 800149: 599651, 809704: 599740,
	809705: 599738, 809706: 599745, 809707: 599741, 809708: 599743,
	809709: 599746, 809710: 599747, 809711: 599742, 814544: 626637,
	833942: 634336, 833945: 634335, 833948: 634334, 850137: 688892,
	855023: 118404, 857388: 735415, 858506: 671234, 858712: 685652,
	858722: 599650, 858723: 604489, 858729: 654775, 858730: 654776,
	862172: 659941, 867791: 670788, 867902: 714387, 868431: 735417,
	868759: 690647, 870996: 681249, 882857: 232882, 882863: 286614,
	882888: 277680, 882905: 232870, 882906: 232881, 882908: 213015,
	882909: 213009, 882911: 221178, 882912: 213013, 882913: 211517,
	882914: 221177, 882915: 224195, 883872: 689029, 885517: 704880,
	886516: 624648, 886625: 694625, 886725: 228812, 886903: 189762,
	887470: 196992, 888623: 162458, 895743: 478252, 901915: 211497,
	905263: 714598, 905504: 249767, 912747: 730125, 913948: 735425,
	916464: 714849, 926311: 562023, 926319: 599734, 927184: 189761,
	928739: 123469, 929178: 125065,
}

// pokemonUnmade lists Cardmarket products no English printing was made for.
var pokemonUnmade = map[int]bool{
	278858: true, // Pokemon Rumble Eevee, a list-only product beside the 16 cards
	278860: true, // Pokemon Rumble Croagunk, likewise
	690801: true, // XY Black Star Promos Delphox, no such promo
	690803: true, // XY Black Star Promos Kecleon, French attack names
	728280: true, // Prize Pack Series Three Vitality Band, not on TPCi's card list
}

// pokemonHoloLinks names, by Cardmarket product id, the TCGplayer product
// whose Holofoil printing a product sells. TCGplayer files the holo and the
// plain card of a McDonald's Collection 25th Anniversary card or a Prize
// Pack Series card under one product, and Cardmarket sells them as two,
// which the plain card's product holds. The rows go once datastore-gen
// publishes these products' cardmarketId.
var pokemonHoloLinks = map[int]int{
	538783: 232316, 538793: 232317, 538803: 232318, 538813: 232319,
	538823: 232320, 538833: 232321, 538843: 232322, 538853: 232323,
	538863: 232324, 538873: 232325, 538883: 232326, 538893: 232327,
	538903: 232328, 538913: 232329, 538923: 232341, 538933: 232330,
	538943: 232331, 538953: 232332, 538963: 232333, 538973: 232334,
	538983: 232335, 538993: 232336, 539003: 232337, 539013: 232338,
	539023: 232339, 782313: 515640, 782315: 515639, 782317: 515644,
	782319: 515641, 782321: 515643, 782323: 515638, 782325: 515635,
	782327: 515642, 835690: 489332, 835691: 515539, 835692: 515463,
	835693: 515464, 835694: 515349, 835697: 515470, 835698: 515474,
	835699: 515476, 835703: 489354, 835704: 489322, 835705: 515480,
	835707: 515582, 835708: 515583, 835710: 515452, 835712: 515458,
	835783: 489333, 835784: 489332, 835787: 476104, 835788: 489334,
	835789: 489335, 835790: 476106, 835791: 489355, 835792: 489347,
	835793: 476011, 835794: 476117, 835795: 489356, 835796: 489348,
	835797: 476051, 835798: 476003, 835799: 476079, 835800: 489354,
	835801: 476025, 835802: 489322, 835803: 489323, 835804: 475994,
	835805: 476100, 835806: 489336, 835807: 489350, 835808: 476110,
	835809: 476134, 835810: 476115, 835811: 476123, 835812: 476124,
	835813: 476135, 835814: 489337, 835815: 476038, 835816: 489328,
	835817: 476086, 835818: 476131, 835819: 476095, 835820: 476132,
	835821: 476082, 835822: 476104, 835824: 476106, 835825: 476001,
	835826: 476113, 835827: 476011, 835828: 476117, 835829: 476003,
	835830: 476002, 835831: 476079, 835832: 476025, 835833: 476085,
	835834: 476091, 835835: 476038, 835836: 476098, 835837: 476100,
	835838: 476103, 835839: 476107, 835840: 476110, 835841: 476134,
	835842: 476115, 835843: 476122, 835844: 476135, 835845: 476076,
	835846: 476123, 835847: 476124, 835848: 476137, 894237: 703865,
	894239: 703866, 894241: 703867, 894243: 703868, 894245: 703869,
	894248: 703870, 894250: 703871,
	864333: 703864, 835823: 476105, 835849: 476144, 835850: 476141, 835851: 476143,
	835852: 476145, 835853: 476138, 835854: 476139, 835855: 476142,
	835856: 476140,
	926193: 492719, 926206: 492718, 926207: 492723, 926208: 492720,
	926209: 492722, 926210: 492717, 926211: 492596, 926212: 492721,
}

// pokemonByID answers a Pokemon product the datastore records by its
// Cardmarket id or pokemonStampLinks and pokemonHoloLinks name; an empty id
// leaves the product to the bridge and its wording. A table row the
// datastore cannot answer is an error rather than a fall through to the
// plain card the row exists to keep the product off.
func (r *resolver) pokemonByID(product *cm.Product) (string, error) {
	uuid := r.backend.ConvertID(matcher.IDSpaceCardmarket, strconv.Itoa(product.IDProduct))
	if uuid != "" {
		return uuid, nil
	}
	tcgID, found := pokemonStampLinks[product.IDProduct]
	if found {
		return r.backend.MatchID(strconv.Itoa(tcgID), false)
	}
	tcgID, found = pokemonHoloLinks[product.IDProduct]
	if !found {
		return "", nil
	}
	return r.backend.MatchIDFinish(strconv.Itoa(tcgID), "Holofoil")
}

// pokemonForeign reports whether an expansion is one of those catalogs.
func pokemonForeign(expansion string) bool {
	_, found := pokemonForeignExpansions[expansion]
	return found
}

// pokemonForeignDenied reports whether a Pokemon product from a foreign
// expansion must not reach the name path.
func pokemonForeignDenied(expansion, number string) bool {
	numberedOK, found := pokemonForeignExpansions[expansion]
	if !found {
		return false
	}
	return !(numberedOK && number != "")
}

// pokemonEnergyTypes are the nine kinds of basic energy. The catalog names
// one either way round - "Grass Energy" and "Basic Grass Energy" are both on
// the shelves - and the datastore carries both spellings too.
var pokemonEnergyTypes = []string{
	"Grass", "Fire", "Water", "Lightning", "Psychic",
	"Fighting", "Darkness", "Metal", "Fairy",
}

// pokemonBasicEnergy reports whether a name is a basic energy's. The whole
// name is read rather than a substring of it: "Rainbow Energy", "Jet Energy"
// and "Luminous Energy" are special energies that a shelf sells on their own
// account, and "Superior Energy Retrieval" is not an energy at all.
func pokemonBasicEnergy(name string) bool {
	name = strings.TrimSpace(name)
	if len(name) > len("Basic ") && strings.EqualFold(name[:len("Basic ")], "Basic ") {
		name = name[len("Basic "):]
	}
	for _, kind := range pokemonEnergyTypes {
		if strings.EqualFold(name, kind+" Energy") {
			return true
		}
	}
	return false
}

// pokemonExpansion is what a Cardmarket expansion name means in the
// catalog's terms: the sets its products may be printings of, tried in
// order, and the programme prefix the promo numbers are written without.
type pokemonExpansion struct {
	sets   []string
	prefix string
}

// pokemonExpansions maps the Cardmarket Pokemon expansions the matcher
// resolves to no set onto the sets their bridged products land on. Each
// entry was read off the cardtrader bridge: the products of the expansion
// that carry a TCGplayer id land in the set named, and the name path is
// held to the same set.
var pokemonExpansions = map[string]pokemonExpansion{
	"Scarlet & Violet":          {sets: []string{"SV01: Scarlet & Violet Base Set"}},
	"Sword & Shield":            {sets: []string{"SWSH01: Sword & Shield Base Set"}},
	"Sun & Moon":                {sets: []string{"SM Base Set"}},
	"151":                       {sets: []string{"SV: Scarlet & Violet 151"}},
	"XY Black Star Promos":      {sets: []string{"XY Promos"}, prefix: "XY"},
	"SM Black Star Promos":      {sets: []string{"SM Promos"}, prefix: "SM"},
	"SWSH Black Star Promos":    {sets: []string{"SWSH: Sword & Shield Promo Cards"}, prefix: "SWSH"},
	"SV Black Star Promos":      {sets: []string{"SV: Scarlet & Violet Promo Cards"}},
	"MEP Black Star Promos":     {sets: []string{"ME: Mega Evolution Promo"}},
	"BW Black Star Promos":      {sets: []string{"Black and White Promos"}, prefix: "BW"},
	"DP Black Star Promos":      {sets: []string{"Diamond and Pearl Promos"}, prefix: "DP"},
	"Southeast Asia Promos":     {sets: []string{"Southeast Asia Exclusives"}},
	"Professor Program":         {sets: []string{"Professor Program Promos"}},
	"Best of Game Cards Promos": {sets: []string{"Best of Promos"}},
	"Promos":                    {sets: []string{"League & Championship Cards", pokemonJumbo}},
	"XY Trainer Kit":            {sets: []string{"XY Trainer Kit: Sylveon & Noivern"}},
	"Futsal Promos":             {sets: []string{"Miscellaneous Cards & Products"}},
}

// pokemonJumbo is the set the datastore files the oversized cards in.
const pokemonJumbo = "Jumbo Cards"

// pokemonAdditionals are the sets an "Additionals" expansion draws on: the
// stamped, cosmos, deck and blister printings the base set's own products
// are not. The base set is left out on purpose - the products here that
// are its own printings are its pattern reprints, which the name cannot
// tell from the plain card.
var pokemonAdditionals = []string{"Miscellaneous Cards & Products", "Deck Exclusives", "Blister Exclusives", pokemonJumbo}

var (
	pokemonPrizePack = "Play! Pokémon Prize Pack Series "
	pokemonWorlds    = regexp.MustCompile(`^WCD (\d{4})$`)
	pokemonBracket   = regexp.MustCompile(`\s*\[[^\]]*\]\s*$`)
)

// pokemonEditions answers the sets a Cardmarket expansion may hold and the
// number prefix its promos need.
func pokemonEditions(b *matcher.Backend, expansion string) ([]string, string) {
	if alias, found := pokemonExpansions[expansion]; found {
		return alias.sets, alias.prefix
	}
	if strings.HasPrefix(expansion, pokemonPrizePack) {
		return []string{"Prize Pack Series Cards"}, ""
	}
	if m := pokemonWorlds.FindStringSubmatch(expansion); m != nil {
		return []string{m[1] + " World Championship Decks"}, ""
	}
	if base, found := strings.CutSuffix(expansion, ": Additionals"); found {
		if _, err := b.GetSetByName(base); err == nil {
			return pokemonAdditionals, ""
		}
	}
	return []string{expansion}, ""
}

// pokemonName reads the card's name off a product name: Cardmarket tells
// same-name products apart by their attacks in brackets ("Tapu Koko [Flying
// Flip | Electric Ball]"), writes an energy symbol inside a name as its
// letter in brackets ("Magnetic [M] Energy", "Unit Energy [LPM]") where the
// catalog spells one letter out and keeps several as they are, and pads
// some names with a trailing space.
func pokemonName(name string) string {
	name = pokemonBracket.ReplaceAllString(name, "")
	name = pokemonSymbol.ReplaceAllStringFunc(name, func(symbol string) string {
		letters := strings.Trim(symbol, "[]")
		if word, found := pokemonEnergyLetters[letters]; found {
			return word
		}
		return letters
	})
	return strings.Join(strings.Fields(name), " ")
}

var pokemonSymbol = regexp.MustCompile(`\[[A-Z]+\]`)

var pokemonEnergyLetters = map[string]string{
	"G": "Grass", "R": "Fire", "W": "Water", "L": "Lightning", "P": "Psychic",
	"F": "Fighting", "D": "Darkness", "M": "Metal", "Y": "Fairy", "N": "Dragon", "C": "Colorless",
}

// pokemonNonCards are the products a Pokemon shelf sells that are not cards.
// A booster box's VSTAR marker is a counter, printed on card stock and
// shelved beside the singles, and no catalog has a row for one.
var pokemonNonCards = []string{
	"Code Card",
	"VSTAR Marker",
}

// pokemonCodeCard reports whether a product is something other than a card -
// a code for the online game, or one of the markers a set ships with.
func pokemonCodeCard(name string) bool {
	for _, kind := range pokemonNonCards {
		if strings.Contains(name, kind) {
			return true
		}
	}
	return false
}

// twinsAmong refuses the by-name results whose printing a product the game
// calls the same in the same expansion already holds. Cardmarket sells a
// stamped, cosmos or deck variant as a second product with the same name and
// number and nothing else to tell it by, an unnumbered product beside a
// numbered one of the same name, and a print run as a version index; the
// name reaches the plain printing for all of them. An id-resolved sibling
// holds its printing outright; among by-name siblings the first holds it
// and the rest give way. A printing held by a product of another name is
// left to the inventory to refuse out loud, since that is a disagreement
// worth reading.
func twinsAmong(results []resolved, same func(a, b *cm.Product) bool, face func(product *cm.Product, cardID string) bool) {
	held := map[string][]int{}
	var holders []int
	for i, r := range results {
		if r.err == nil && r.cardID != "" && !r.byName {
			held[r.cardID] = append(held[r.cardID], i)
			holders = append(holders, i)
		}
	}
	for i, r := range results {
		if r.err == nil && r.cardID != "" && r.byName {
			twin := false
			for _, j := range held[r.cardID] {
				if same(results[j].product, r.product) || (face != nil && face(r.product, r.cardID)) {
					twin = true
					break
				}
			}
			if twin {
				results[i].cardID, results[i].cardIDFoil, results[i].err = "", "", errTwin
				continue
			}
			held[r.cardID] = append(held[r.cardID], i)
			holders = append(holders, i)
		}
	}
	// A miss beside a same-named product that holds a printing is the
	// same twin: the legacy unnumbered product of a card the expansion
	// sells numbered too, or the version of a promo the name alone cannot
	// tell from the versions already priced.
	for i, r := range results {
		if r.err == nil || errors.Is(r.err, errForeign) || errors.Is(r.err, errNoSet) {
			continue
		}
		for _, j := range holders {
			if same(results[j].product, r.product) || (face != nil && face(r.product, results[j].cardID)) {
				results[i].err = errTwin
				break
			}
		}
	}
}

// pokemonSameProduct reports whether two products are named alike: the same
// card name once the shelf's own decorations are off it - the "(Theme
// Deck)" parenthetical, the "Basic" an energy is sometimes written with -
// and the same number, or none, once the letter a shelf hangs off it and
// the zeros it pads with are off.
func pokemonSameProduct(a, b *cm.Product) bool {
	if pokemonPlainName(a.Name) != pokemonPlainName(b.Name) {
		return false
	}
	return a.Number == "" || b.Number == "" || pokemonPlainNumber(a.Number) == pokemonPlainNumber(b.Number)
}

var pokemonParenthetical = regexp.MustCompile(`\s*\([^)]*\)`)

func pokemonPlainName(name string) string {
	name = pokemonParenthetical.ReplaceAllString(pokemonName(name), "")
	name = strings.TrimPrefix(name, "Basic ")
	return matcher.Normalize(name)
}

// pokemonPlainNumber is the number two products are compared on: the
// programme a promo's number is written with comes off first, and what is
// left is reduced the way the Pokemon rules reduce a plain number - the
// letters behind it and the zeros before it. The reduction is spelled here
// rather than asked of the matcher because the comparison runs on products
// before any backend is installed, in the tests that pin the twins.
func pokemonPlainNumber(number string) string {
	if m := pokemonPromoNumber.FindStringSubmatch(strings.TrimSpace(number)); m != nil {
		number = m[2]
	}
	number = strings.TrimRight(strings.TrimSpace(number), "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")
	if trimmed := strings.TrimLeft(number, "0"); trimmed != "" {
		number = trimmed
	}
	return number
}

// pokemonPromoCodes are the programmes a promo's number is written with
// when the card is sold on another shelf ("Flareon V SWSH 149" in a prize
// pack series): the number names the promo set outright.
var pokemonPromoCodes = map[string]string{
	"SWSH": "SWSH Black Star Promos",
	"SVP":  "SV Black Star Promos",
	"SM":   "SM Black Star Promos",
	"XY":   "XY Black Star Promos",
	"MEP":  "MEP Black Star Promos",
	"BW":   "BW Black Star Promos",
	"DP":   "DP Black Star Promos",
}

var pokemonPromoNumber = regexp.MustCompile(`^([A-Z]+) (\S+)$`)

// pokemonLettered matches a collector number with a letter hung off it,
// which is how the alternate-art promos are numbered after the card they
// reprint: "92a", and "XY198a" where the programme's prefix is written too.
var pokemonLettered = regexp.MustCompile(`^[A-Za-z]*\d+[a-z]$`)

// pokemonLetteredSets are the two sets those numbers belong to. Cardmarket
// shelves such a product under the set it reprints - "Field Blower 125a" on
// Guardians Rising - while the datastore files it with the programme that
// handed it out, and the two programmes number their cards the same way.
var pokemonLetteredSets = []string{"Alternate Art Promos", "League & Championship Cards"}

// pokemonFinishCell reports the (isFirstEd, isReverseHolo) Cardmarket query
// cell a Pokemon finish name projects onto. Cardmarket exposes only these
// two article-level flags for the game; holo-ness on its own has no flag at
// all, so several of the matcher's own finish names collapse onto the same
// cell - Normal, Holofoil, Unlimited and Unlimited Holofoil all read
// (false, false), confirmed live: Cardmarket sells an EX-era holo rare's
// plain and holofoil printings as one product, told apart only by which
// physical card is in hand, never a flag on the listing. The matcher's own
// vocabulary carries no finish crossing both axes at once, matching what
// was found live: zero real products carry both a 1st Edition and a Reverse
// Holofoil finish, so (true, true) is never produced here.
func pokemonFinishCell(finish string) (isFirstEd, isReverseHolo bool) {
	switch matcher.FinishSlug(finish) {
	case "reverseholofoil":
		return false, true
	case "1stedition", "1steditionholofoil":
		return true, false
	}
	return false, false
}

// pokemonFinishTarget is one Cardmarket query Market will make for a
// Pokemon product: the uuid to file the result under, and the flags to ask
// for and verify.
type pokemonFinishTarget struct {
	cardID        string
	isFirstEd     bool
	isReverseHolo bool
}

// pokemonFinishPlan groups cardID's own finish siblings (matcher.
// FinishSiblings, which already carries the game's whole vocabulary and
// handles finish twins) by the Cardmarket cell each projects onto (see
// pokemonFinishCell), keeping one anchor uuid per occupied cell - cardID
// itself for its own cell, otherwise the first FinishSiblings returns for
// that cell, which is already ordered base finish first, then the game's
// own vocabulary alphabetically. Any other sibling sharing that cell is a
// real, distinct printing this scraper cannot separately price:
// Cardmarket's own flags cannot tell it from the anchor, so querying it
// again would file the same listings under two uuids instead of one -
// confirmed live: 349 real products (EX-era holo rares) carry both a
// Normal and a Holofoil sibling as one Cardmarket product.
func pokemonFinishPlan(b *matcher.Backend, cardID string) []pokemonFinishTarget {
	type cell struct{ isFirstEd, isReverseHolo bool }
	anchors := map[cell]int{}
	var targets []pokemonFinishTarget
	for _, sibling := range b.FinishSiblings(cardID) {
		co, err := b.GetUUID(sibling)
		if err != nil {
			continue
		}
		isFirstEd, isReverseHolo := pokemonFinishCell(co.Finish)
		c := cell{isFirstEd, isReverseHolo}
		i, found := anchors[c]
		if found {
			if sibling == cardID {
				targets[i].cardID = cardID
			}
			continue
		}
		anchors[c] = len(targets)
		targets = append(targets, pokemonFinishTarget{cardID: sibling, isFirstEd: isFirstEd, isReverseHolo: isReverseHolo})
	}
	return targets
}

// pokemonStamped answers the stamped printing of a plain card that
// Cardmarket's own rarity, "Promo", says a product sells: the one row of the
// same name, number and set total in another set that carries a promo type.
// Rows spanning more than one TCGplayer product, or with a row of no
// TCGplayer product among them, name nothing, and the product stays with the
// plain card's other siblings.
func (r *resolver) pokemonStamped(plain *matcher.CardObject) string {
	if plain.IsPromo || len(plain.PromoTypes) > 0 || plain.Rarity == matcher.RarityName("Promo") {
		return ""
	}
	uuids, _ := r.backend.SearchEquals(plain.Name)
	var found, tcgID string
	for _, uuid := range uuids {
		co, err := r.backend.GetUUID(uuid)
		if err != nil || co.SetCode == plain.SetCode || co.Name != plain.Name {
			continue
		}
		if strings.TrimLeft(co.Number, "0") != strings.TrimLeft(plain.Number, "0") ||
			strings.TrimLeft(co.SetTotal, "0") != strings.TrimLeft(plain.SetTotal, "0") {
			continue
		}
		if len(co.PromoTypes) == 0 {
			continue
		}
		id := co.Identifiers["tcgplayerProductId"]
		if id == "" || (found != "" && id != tcgID) {
			return ""
		}
		if found == "" || co.Finish != matcher.FinishSlug(pokemonReverseHolo) {
			found, tcgID = uuid, id
		}
	}
	return found
}

// bridgeHolds reports whether the bridge links a product other than the one
// given to the TCGplayer product of cardID, which that product then prices.
func (r *resolver) bridgeHolds(cardID string, product int) bool {
	co, err := r.backend.GetUUID(cardID)
	if err != nil {
		return false
	}
	tcgID, err := strconv.Atoi(co.Identifiers["tcgplayerProductId"])
	if err != nil {
		return false
	}
	for id, linked := range r.tcgBridge {
		if linked == tcgID && id != product {
			return true
		}
	}
	return false
}

// resolvePokemon names a Pokemon product's printing. Same-name products
// abound in the catalog, so a product resolves through an id first - the
// datastore's own or a stamp link (pokemonByID), then the TCGplayer id the
// bridge knows it by - and only falls back on what the catalog says of it.
func resolvePokemon(r *resolver, product *cm.Product) (string, string, bool, error) {
	if pokemonCodeCard(product.Name) || pokemonUnmade[product.IDProduct] {
		return "", "", false, nil
	}
	cardID, err := r.pokemonByID(product)
	if err != nil {
		return "", "", false, err
	}
	tcgID, found := r.tcgBridge[product.IDProduct]
	if cardID == "" && found && !pokemonCrossedLinks[product.IDProduct] {
		cardID, _ = r.backend.MatchID(fmt.Sprint(tcgID), false)
	}
	var byName bool
	if cardID == "" {
		cardID, err = r.matchPokemon(product)
		if err != nil {
			if errors.Is(err, errNoPrinting) {
				err = r.noPrinting(product)
			}
			return "", "", false, err
		}
		byName = cardID != ""
	}
	if cardID == "" {
		return "", "", false, r.noPrinting(product)
	}
	// The second column is the reverse holo's, which the flag cannot name:
	// a holo rare's own printing is already a foil one, so both flags answer
	// it and the reverse beside it is never reached. Only Index reads this
	// one: Market's own path (queryPokemonPrintings, pokemonFinishPlan)
	// resolves cardID's whole finish set from the matcher instead.
	cardIDFoil, _ := r.backend.MatchIDFinish(cardID, pokemonReverseHolo)
	return cardID, cardIDFoil, byName, nil
}
