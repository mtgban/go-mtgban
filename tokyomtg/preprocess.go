package tokyomtg

import (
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

// errUnplaced is a listing whose name fits several printings of its set and
// whose id tells none of them apart.
var errUnplaced = errors.New("several printings fit")

// errElsewhere is a listing matched to a set its shelf does not hold.
var errElsewhere = errors.New("not on its shelf")

// errNotSerialized is a listing matched to a serialized copy without saying it
// is one, or the other way around.
var errNotSerialized = errors.New("serialized copies disagree")

// theList is the set of the reprints Mystery Booster and Secret Lair decks
// hold, which the datastore types as a masters set.
const theList = "PLST"

// commanderSet is the kind of set Commander decks come in.
const commanderSet = "commander"

// regularTypes are the kinds of set sold in boosters and decks of their own.
var regularTypes = []string{
	commanderSet, "core", "draft_innovation", "eternal", "expansion", "masterpiece", "masters", "starter",
}

var (
	scryfallRE = regexp.MustCompile(`^(?:https?:)?//cards\.scryfall\.io/.*/([0-9a-f]{8}-[0-9a-f-]{27})\.`)
	mcinfoRE   = regexp.MustCompile(`^(?:https?:)?//magiccards\.info/scans/en/[^/]+/(\d+)[a-z]?\.`)
	numberRE   = regexp.MustCompile(`^\d+`)
)

// variantsSuffix ends the name of the shelf holding a set's other frames,
// which its regular printings are filed apart from.
const variantsSuffix = " Variants"

// holidaySuffix ends the names of the shelves holding the frames a set's holiday
// release added.
const holidaySuffix = " (Holiday)"

// etchedSuffix ends the name of the shelf holding a set's etched foils, which
// the listing itself calls foil.
const etchedSuffix = " Etched"

// The foilings that are no treatment of the foil itself.
const (
	plainFoil      = "Foil"
	etchedFoil     = "Etched"
	serializedFoil = "Serialized"
)

// foilings maps what the storefront calls a foil to the promo type of the
// printings sold in it.
var foilings = map[string]string{
	"Chocobo Track": magic.PromoTypeChocoboTrackFoil,
	"Confetti":      magic.PromoTypeConfettiFoil,
	"Dragonscale":   magic.PromoTypeDragonScaleFoil,
	"Emblem":        magic.PromoTypeEmbossed,
	"Facet":         magic.PromoTypeFacetFoil,
	"First-Place":   magic.PromoTypeFirstPlaceFoil,
	"Fractured":     magic.PromoTypeFractureFoil,
	"Galaxy":        magic.PromoTypeGalaxyFoil,
	"Gilded":        magic.PromoTypeGilded,
	"Halo":          magic.PromoTypeHaloFoil,
	"Invisible Ink": magic.PromoTypeInvisibleInk,
	"Mana":          magic.PromoTypeManaFoil,
	"Neon Ink":      magic.PromoTypeNeonInk,
	"Oil Slick":     magic.PromoTypeOilSlick,
	"Rainbow":       magic.PromoTypeRainbowFoil,
	"Raised":        magic.PromoTypeRaisedFoil,
	"Ripple":        magic.PromoTypeRippleFoil,
	serializedFoil:  magic.PromoTypeSerialized,
	"Silver":        magic.PromoTypeSilverFoil,
	"Step&Compleat": magic.PromoTypeStepAndCompleat,
	"Surge":         magic.PromoTypeSurgeFoil,
	"Textured":      magic.PromoTypeTextured,
}

// readShelfName splits a shelf's name into the set it holds and which of the
// set's printings are on it. The set is nil for a shelf naming none.
func readShelfName(b *matcher.Backend, shelf string) (set *matcher.Set, variants, etched bool) {
	shelf = strings.TrimSuffix(shelf, holidaySuffix)
	name, etched := strings.CutSuffix(shelf, etchedSuffix)
	name, variants = strings.CutSuffix(name, variantsSuffix)
	set, err := b.GetSetByName(editionOf(name))
	if err != nil {
		return nil, variants, etched
	}
	return set, variants, etched
}

// shelfNames maps the shelves named in a way the matcher does not read.
var shelfNames = map[string]string{
	"Stardates Cards":                            "Stardates",
	"Summer / Edgar":                             "Summer Magic / Edgar",
	"Stellar Sights":                             "Edge of Eternities: Stellar Sights",
	"Jumpstart 2025":                             "Foundations Jumpstart",
	"World Cup Qualifiers":                       "World Magic Cup Qualifiers",
	"Mystery Booster 2 Playtest Cards":           "Mystery Booster 2",
	"Modern Horizons 3 Retro Reprints":           "Modern Horizons 2 Timeshifts",
	"Breaking News Bonus Sheet":                  "Breaking News",
	"Commander Masters Commander":                "Commander Masters",
	"Secret Lair 30th Anniversary Countdown Kit": "Secret Lair Countdown",
	"Time Spiral Remastered Bonus Sheet":         "Time Spiral Remastered",
	"Divine vs. Demonic (Anthology)":             "Duel Decks Anthology: Divine vs. Demonic",
	"Elves vs. Goblins (Anthology)":              "Duel Decks Anthology: Elves vs. Goblins",
	"Garruk vs. Liliana (Anthology)":             "Duel Decks Anthology: Garruk vs. Liliana",
	"Jace vs. Chandra (Anthology)":               "Duel Decks Anthology: Jace vs. Chandra",
	"Asia Pacific Lands":                         "Asia Pacific Land Program",
	"Guru Program":                               "Guru",
	"HarperPrism Books":                          "HarperPrism Book Promos",
	"Throne of Eldraine Brawl Decks":             "Throne of Eldraine",
	"Modern Masters (2017 Edition)":              "Modern Masters 2017",
	"Modern Masters (2015 Edition)":              "Modern Masters 2015",
}

// printing names a card of the datastore by set code and collector number.
type printing struct{ set, number string }

// listingPrintings tells the printing of the listings whose name, page and
// picture name do not, or not rightly, by the store's permanent listing id:
// one of several arts, or a printing made in another language alone.
var listingPrintings = map[string]printing{
	"170652": {"40K", "181"},
	"220552": {"ACR", "104"},
	"220558": {"ACR", "107"},
	"51190":  {"AER", "52"},
	"827":    {"ALL", "57a"},
	"828":    {"ALL", "57b"},
	"839":    {"ALL", "74a"},
	"841":    {"ALL", "74b"},
	"32477":  {"ALL", "63a"},
	"32478":  {"ALL", "63b"},
	"32483":  {"ALL", "92a"},
	"32489":  {"ALL", "103b"},
	"32501":  {"ALL", "118a"},
	"32502":  {"ALL", "118b"},
	"74176":  {"ALL", "92b"},
	"74178":  {"ALL", "103a"},
	"74198":  {"ALL", "9a"},
	"74199":  {"ALL", "9b"},
	"174333": {"BOT", "6"},
	"174341": {"BOT", "10"},
	"174351": {"BOT", "15"},
	"174361": {"BOT", "24"},
	"68516":  {"CHK", "160a"},
	"151189": {"CMB1", "109"},
	"245043": {"EOE", "177"},
	"20055":  {"FEM", "27b"},
	"274954": {"FRA", "101"},
	"10694":  {"G00", "2"},
	"67417":  {"GRN", "252"},
	"144805": {"H1R", "1"},
	"144815": {"H1R", "6"},
	"144831": {"H1R", "14"},
	"144845": {"H1R", "21"},
	"145750": {"H1R", "14"},
	"145754": {"H1R", "16"},
	"19933":  {"HML", "27a"},
	"19934":  {"HML", "27b"},
	"19994":  {"HML", "19a"},
	"19995":  {"HML", "19b"},
	"272642": {"HOB", "318"},
	"272643": {"HOB", "319"},
	"272644": {"HOB", "320"},
	"272830": {"HOC", "93"},
	"272831": {"HOC", "94"},
	"272832": {"HOC", "95"},
	"272833": {"HOC", "96"},
	"272834": {"HOC", "97"},
	"127218": {"JMP", "58"},
	"135943": {"KHM", "333"},
	"48103":  {"KLD", "107"},
	"48219":  {"KLD", "70"},
	"191153": {"LTR", "399"},
	"191165": {"LTR", "448"},
	"201812": {"LTR", "675"},
	"201827": {"LTR", "690"},
	"218437": {"M3C", "25"},
	"208384": {"MKC", "48"},
	"207451": {"MKM", "7"},
	"207509": {"MKM", "36"},
	"207581": {"MKM", "72"},
	"207583": {"MKM", "73"},
	"207595": {"MKM", "79"},
	"207601": {"MKM", "82"},
	"207729": {"MKM", "146"},
	"207863": {"MKM", "213"},
	"207915": {"MKM", "239"},
	"208057": {"MKM", "310"},
	"269125": {"MSH", "394"},
	"156381": {"NEO", "307"},
	"156382": {"NEO", "308"},
	"42281":  {"OGW", "183"},
	"179639": {"ONE", "271"},
	"179730": {"ONE", "325"},
	"179731": {"ONE", "326"},
	"179732": {"ONE", "327"},
	"179785": {"ONE", "365"},
	"179786": {"ONE", "366"},
	"179788": {"ONE", "368"},
	"179789": {"ONE", "369"},
	"180366": {"ONE", "283"},
	"191176": {"P30A", "3"},
	"191180": {"P30A", "7"},
	"191182": {"P30A", "9"},
	"191186": {"P30A", "13"},
	"191194": {"P30A", "21"},
	"52569":  {"PAL01", "5"},
	"166988": {"ALA", "250"},
	"18293":  {"POR", "67"},
	"18297":  {"POR", "69"},
	"18350":  {"POR", "6"},
	"18260":  {"POR", "96"},
	"40625":  {"POR", "96†"},
	"40630":  {"POR", "158†"},
	"44676":  {"POR", "118†"},
	"259670": {"PW25", "15"},
	"70343":  {"RNA", "249"},
	"146005": {"SLD", "210"},
	"146006": {"SLD", "211"},
	"146007": {"SLD", "212"},
	"146008": {"SLD", "213"},
	"148789": {"SLD", "560"},
	"187054": {"SLD", "1203"},
	"187055": {"SLD", "1204"},
	"187056": {"SLD", "1205"},
	"187057": {"SLD", "1206"},
	"187058": {"SLD", "1207"},
	"226783": {"SLD", "1604"},
	"226785": {"SLD", "1607"},
	"236880": {"SLD", "1589"},
	"160689": {"SNC", "360"},
	"180355": {"SNC", "468"},
	"180357": {"SNC", "469"},
	"282752": {"SUM", "304"},
	"282753": {"SUM", "297"},
	"282754": {"SUM", "293"},
	"282756": {"SUM", "292"},
	"282758": {"SUM", "301"},
	"278146": {"TRK", "437"},
	"278147": {"TRK", "438"},
	"278148": {"TRK", "439"},
	"278150": {"TRK", "441"},
	"278152": {"TRK", "443"},
	"278153": {"TRK", "444"},
	"278154": {"TRK", "445"},
	"169502": {"UNF", "241"},
	"169504": {"UNF", "242"},
	"169507": {"UNF", "243"},
	"169591": {"UNF", "213a"},
	"169593": {"UNF", "213b"},
	"169597": {"UNF", "214a"},
	"169598": {"UNF", "214b"},
	"169612": {"UNF", "221a"},
	"169614": {"UNF", "221b"},
	"169625": {"UNF", "224a"},
	"169626": {"UNF", "224b"},
	"169640": {"UNF", "234a"},
	"169641": {"UNF", "234b"},
	"169645": {"UNF", "494"},
	"169646": {"UNF", "495"},
	"170211": {"UNF", "207a"},
	"170212": {"UNF", "207b"},
	"170213": {"UNF", "207c"},
	"170214": {"UNF", "207d"},
	"170215": {"UNF", "208a"},
	"170216": {"UNF", "208b"},
	"170217": {"UNF", "208c"},
	"170218": {"UNF", "208d"},
	"170235": {"UNF", "215a"},
	"170236": {"UNF", "215b"},
	"170237": {"UNF", "215c"},
	"170238": {"UNF", "215d"},
	"170249": {"UNF", "223a"},
	"170250": {"UNF", "223b"},
	"170251": {"UNF", "223c"},
	"170253": {"UNF", "223e"},
	"170254": {"UNF", "223f"},
	"170259": {"UNF", "226a"},
	"170260": {"UNF", "226b"},
	"170261": {"UNF", "226c"},
	"170262": {"UNF", "226d"},
	"170263": {"UNF", "226e"},
	"170264": {"UNF", "226f"},
	"170271": {"UNF", "228a"},
	"170272": {"UNF", "228b"},
	"170273": {"UNF", "228c"},
	"170274": {"UNF", "228d"},
	"170275": {"UNF", "228e"},
	"170276": {"UNF", "228f"},
	"170277": {"UNF", "230a"},
	"170278": {"UNF", "230b"},
	"170279": {"UNF", "230c"},
	"170280": {"UNF", "230d"},
	"170281": {"UNF", "230e"},
	"170282": {"UNF", "230f"},
	"170287": {"UNF", "233a"},
	"170288": {"UNF", "233b"},
	"170289": {"UNF", "233c"},
	"170290": {"UNF", "233d"},
	"170291": {"UNF", "233e"},
	"170292": {"UNF", "233f"},
	"61652":  {"UST", "49e"},
	"70957":  {"UST", "49b"},
	"70958":  {"UST", "49c"},
	"70959":  {"UST", "49d"},
	"70960":  {"UST", "49f"},
	"109043": {"UST", "98a"},
	"109044": {"UST", "98b"},
	"109046": {"UST", "98d"},
	"109104": {"UST", "147a"},
	"109105": {"UST", "147b"},
	"109106": {"UST", "147c"},
	"109107": {"UST", "147d"},
	"109108": {"UST", "147e"},
	"109109": {"UST", "147f"},
}

// highEnd is the folder of the photos of the copies sold one by one, which
// state no grade.
const highEnd = "/images/highend/"

// scanRE reads the name of such a copy, "Moat (32915) (Inked)": the card,
// the number of its photo, and what was done to it.
var scanRE = regexp.MustCompile(`^(.+?) \(\d+\)(?: \(([^()]+)\))?$`)

func isScan(listing tmListing) bool {
	return strings.Contains(listing.Image, highEnd)
}

// readScan returns a copy sold by its photo under its card's own name, and
// the grade to file it at: NM for want of one, as the photo is all the store
// says, PO where the name tells the card was inked, and HP where signed.
func readScan(listing tmListing) (tmListing, mtgban.Condition, error) {
	m := scanRE.FindStringSubmatch(listing.Name)
	if m == nil {
		return listing, "", fmt.Errorf("unsupported %q name", listing.Name)
	}
	listing.Name = m[1]
	switch m[2] {
	case "":
		return listing, mtgban.NM, nil
	case "Inked":
		return listing, mtgban.PO, nil
	case "Signed":
		return listing, mtgban.HP, nil
	}
	return listing, "", fmt.Errorf("unsupported %s condition", m[2])
}

// unsupported reports whether a listing is no English single, or a signed one
// among those sold by grade. A listing listingPrintings tells is taken in any
// language.
func unsupported(listing tmListing) bool {
	_, told := listingPrintings[listing.ID]
	return listing.Language != english && !told ||
		!isScan(listing) && strings.Contains(listing.Name, "(Signed)")
}

// candidate is a printing a listing may be.
type candidate struct {
	card   matcher.Card
	number int
}

// placed is a listing with the printings it may be, one once it is settled.
type placed struct {
	listing    tmListing
	id         int
	candidates []candidate

	// all is every printing of the listing's name in the set, those its shelf
	// says it is not included.
	all []candidate
}

// splitShelves names the shelves whose variants have a shelf of their own.
func splitShelves(sets []tmSet) map[string]bool {
	split := map[string]bool{}
	for _, set := range sets {
		name, found := strings.CutSuffix(strings.TrimSuffix(set.Name, etchedSuffix), variantsSuffix)
		if found {
			split[name] = true
		}
	}
	return split
}

// place finds the printings every listing of a shelf may be, keyed by listing
// id: one where it is told, several where it is not. The storefront gave a
// set's cards their ids in collector number order, so the listings around one
// say which number its id stands for. split tells that the set's variants
// have a shelf of their own. A listing its id leaves open is told by its own
// page, read through details, unless listingPrintings tells it.
func place(b *matcher.Backend, shelf string, split bool, listings []tmListing, details func(id string) (tmDetails, bool)) map[string][]candidate {
	set, variants, etched := readShelfName(b, shelf)
	if set == nil {
		return nil
	}

	holiday := strings.HasSuffix(shelf, holidaySuffix)

	var rows []placed
	seen := map[[2]string]bool{}
	repeated := map[string]bool{}
	for _, listing := range listings {
		id, err := strconv.Atoi(listing.ID)
		if err != nil {
			continue
		}
		all := candidatesOf(b, set, listing, etched)
		if len(all) == 0 {
			continue
		}
		if holiday {
			// The datastore dates the printings released after their set
			all = narrow(all, func(c candidate) bool { return c.card.OriginalReleaseDate != "" })
		}
		rows = append(rows, placed{listing: listing, id: id, all: all})
		sold := [2]string{listing.Name, treatment(listing)}
		repeated[listing.Name] = repeated[listing.Name] || seen[sold]
		seen[sold] = true
	}
	slices.SortFunc(rows, func(a, c placed) int { return a.id - c.id })

	for i, row := range rows {
		rows[i].candidates = row.all
		// A regular shelf listing a name twice in one treatment holds more than
		// its regular printing
		if variants || split && !repeated[row.listing.Name] {
			rows[i].candidates = onSide(b, set, row, variants)
		}
	}
	// A printing the listings in the same treatment give another id was a wrong
	// pick, unless it is the only one its regular shelf can hold
	peers := map[string][]placed{}
	for _, row := range rows {
		kind := treatment(row.listing)
		peers[kind] = append(peers[kind], row)
	}
	var reopened []int
	for i, row := range rows {
		if len(row.candidates) == 1 && len(row.all) > 1 && (variants || countPlain(row.all) > 1) &&
			takenElsewhere(peers[treatment(row.listing)], row.id, row.candidates[0].number) {
			reopened = append(reopened, i)
		}
	}
	for _, i := range reopened {
		rows[i].candidates = rows[i].all
	}

	settleAll(rows)
	narrowed := false
	for i, row := range rows {
		_, told := listingPrintings[row.listing.ID]
		if told || len(row.candidates) < 2 {
			continue
		}
		page, found := details(row.listing.ID)
		if !found {
			continue
		}
		fits := asDescribed(row.all, page)
		if len(fits) < len(row.all) {
			rows[i].all, rows[i].candidates = fits, fits
			narrowed = true
		}
	}
	if narrowed {
		settleAll(rows)
	}

	// What neither the ids nor the pages tell is left to the frame, plain on a
	// set's own shelf and special on its Variants one
	if variants || split {
		for i, row := range rows {
			framed := narrow(row.candidates, func(c candidate) bool { return isFramed(c.card) == variants })
			if len(framed) == 1 {
				rows[i].candidates = framed
			}
		}
		reopenShared(rows)
	}

	out := map[string][]candidate{}
	for _, row := range rows {
		out[row.listing.ID] = row.candidates
	}
	return out
}

func settleAll(rows []placed) {
	for settle(rows) {
	}
	reopenShared(rows)
}

// asDescribed narrows printings to those by the artist, then those with the
// flavor text, their listing's page shows. One no printing agrees with says
// nothing, as the storefront credits some artists its own way.
func asDescribed(all []candidate, page tmDetails) []candidate {
	if page.Artist != "" {
		all = narrow(all, func(c candidate) bool { return matcher.Equals(c.card.Artist, page.Artist) })
	}
	if page.Flavor != "" {
		all = narrow(all, func(c candidate) bool {
			// The page's text has no line breaks left
			return matcher.Equals(strings.ReplaceAll(c.card.FlavorText, "\n", ""), page.Flavor)
		})
	}
	return all
}

// reopenShared takes back a printing settled for two listings selling it in
// the same finish, as the storefront lists a printing once.
func reopenShared(rows []placed) {
	type sale struct {
		uuid string
		foil bool
	}
	holders := map[sale]map[int]bool{}
	for i, row := range rows {
		if len(row.candidates) != 1 {
			continue
		}
		for _, offer := range row.listing.Offers {
			key := sale{row.candidates[0].card.UUID, offer.Foil}
			if holders[key] == nil {
				holders[key] = map[int]bool{}
			}
			holders[key][i] = true
		}
	}
	for _, shared := range holders {
		if len(shared) < 2 {
			continue
		}
		for i := range shared {
			rows[i].candidates = rows[i].all
		}
	}
}

func editionOf(shelf string) string {
	name, found := shelfNames[shelf]
	if found {
		return name
	}
	return shelf
}

// candidatesOf lists the printings of a set a listing may be: those of its
// name sold in every finish it is in stock in, and in the foiling it states.
func candidatesOf(b *matcher.Backend, set *matcher.Set, listing tmListing, etched bool) []candidate {
	name := canonical(b, listing.Name)
	cards := b.MatchInSet(name, set.Code)
	// A reprint may be filed under a double-faced card's front name alone
	front, _, twoFaced := strings.Cut(name, " // ")
	if twoFaced {
		for _, card := range b.MatchInSet(front, set.Code) {
			if card.Name == front {
				cards = append(cards, card)
			}
		}
	}

	var all []candidate
	for _, card := range cards {
		if card.Language != "" && card.Language != "English" || !soldAs(card, listing, etched) {
			continue
		}
		number, err := strconv.Atoi(numberRE.FindString(card.Number))
		if err != nil {
			continue
		}
		if isSerialized(card) != (listing.Foiling == serializedFoil) {
			continue
		}
		all = append(all, candidate{card, number})
	}
	return asFoiled(b, asNamed(all, listing), listing)
}

// isSerialized reports whether a printing is a numbered copy of another, most
// of them sharing its number, "381z". Only a listing saying so is one.
func isSerialized(card matcher.Card) bool {
	return card.HasPromoType(magic.PromoTypeSerialized)
}

// asFoiled narrows printings to those in the foiling a listing states, or to
// those in none where it only says foil. It keeps them all when none is, as
// the datastore does not type every treatment.
func asFoiled(b *matcher.Backend, all []candidate, listing tmListing) []candidate {
	if !slices.ContainsFunc(listing.Offers, func(offer tmOffer) bool { return offer.Foil }) {
		return all
	}
	want, treated := foilings[listing.Foiling]
	if !treated && listing.Foiling != plainFoil {
		return all
	}
	return narrow(all, func(c candidate) bool {
		foil := foilOf(b, c.card)
		return treated && foil.HasPromoType(want) || !treated && !isTreated(foil)
	})
}

// foilOf returns the foil copy of a printing, the only one the datastore keeps
// a foil treatment on where the printing is sold in nonfoil too.
func foilOf(b *matcher.Backend, card matcher.Card) matcher.Card {
	id, err := b.MatchID(card.UUID, true)
	if err != nil {
		return card
	}
	co, err := b.GetUUID(id)
	if err != nil {
		return card
	}
	return co.Card
}

// treatment is the foiling setting a listing apart from its printing's plain
// copies, or nothing.
func treatment(listing tmListing) string {
	_, treated := foilings[listing.Foiling]
	if !treated {
		return ""
	}
	return listing.Foiling
}

func isTreated(card matcher.Card) bool {
	for _, promoType := range foilings {
		if card.HasPromoType(promoType) {
			return true
		}
	}
	return false
}

// onSide narrows a listing's printings to those on the side of the set its
// shelf holds, or keeps them all when none is.
func onSide(b *matcher.Backend, set *matcher.Set, row placed, variants bool) []candidate {
	// A Commander set's treated foils are variants in any frame
	if variants && set.Type == commanderSet && treatment(row.listing) != "" {
		return row.all
	}
	lowest := lowestNumber(b, set, row.listing)
	return narrow(row.all, func(c candidate) bool {
		return isVariant(set, c, lowest) == variants
	})
}

// flavorNameRE reads the name of a card sold under another, "Bridge of
// Khazad-dûm (Ensnaring Bridge)".
var flavorNameRE = regexp.MustCompile(`^(.+) \((.+)\)$`)

// asNamed narrows printings to those with the flavor name a listing gives, or
// to those without one where it gives none.
func asNamed(all []candidate, listing tmListing) []candidate {
	m := flavorNameRE.FindStringSubmatch(listing.Name)
	if m == nil {
		return narrow(all, func(c candidate) bool { return c.card.FlavorName == "" })
	}
	front := strings.Split(m[1], " // ")[0]
	return slices.DeleteFunc(all, func(c candidate) bool {
		return matcher.Equals(c.card.Name, m[2]) &&
			!matcher.Equals(c.card.FlavorName, m[1]) && !matcher.Equals(c.card.FlavorName, front)
	})
}

// narrow keeps the printings that fit, or all of them when none does.
func narrow(all []candidate, fits func(c candidate) bool) []candidate {
	var kept []candidate
	for _, c := range all {
		if fits(c) {
			kept = append(kept, c)
		}
	}
	if len(kept) == 0 {
		return all
	}
	return kept
}

// canonical spells a name the way the datastore does, which a double-faced
// card's listing may name by either face or both.
func canonical(b *matcher.Backend, name string) string {
	tries := []string{name, strings.Split(name, " // ")[0]}
	m := flavorNameRE.FindStringSubmatch(name)
	if m != nil {
		tries = append(tries, m[2])
	}
	for _, try := range tries {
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

// isVariant reports whether a printing belongs on a set's Variants shelf. Past
// the numbers and frames saying so, a card's lowest number in a set is its
// regular printing, save for the basic lands, printed in several arts. In a
// Commander set only the frame says so, as some regular printings are numbered
// past its base size.
func isVariant(set *matcher.Set, c candidate, lowest int) bool {
	if isFramed(c.card) || set.Type == commanderSet {
		return isFramed(c.card)
	}
	return set.BaseSetSize > 0 && c.number > set.BaseSetSize ||
		c.number != lowest && !slices.Contains(c.card.Supertypes, "Basic")
}

// isFramed reports whether a printing has a frame of its own.
func isFramed(card matcher.Card) bool {
	return slices.ContainsFunc([]string{
		magic.PromoTypeBoosterfun, magic.FrameEffectExtendedArt, magic.FrameEffectShowcase, magic.BorderColorBorderless,
	}, card.HasPromoType)
}

// countPlain counts the printings in the regular frame.
func countPlain(all []candidate) int {
	count := 0
	for _, c := range all {
		if !isFramed(c.card) {
			count++
		}
	}
	return count
}

// lowestNumber returns the first number a set gives a listing's card in the
// regular frame.
func lowestNumber(b *matcher.Backend, set *matcher.Set, listing tmListing) int {
	lowest := 0
	for _, card := range b.MatchInSet(canonical(b, listing.Name), set.Code) {
		number, err := strconv.Atoi(numberRE.FindString(card.Number))
		if err == nil && !isFramed(card) && (lowest == 0 || number < lowest) {
			lowest = number
		}
	}
	return lowest
}

func soldAs(card matcher.Card, listing tmListing, etched bool) bool {
	if etched {
		return card.HasFinish(matcher.FinishEtched)
	}
	for _, offer := range listing.Offers {
		if offer.Foil && listing.Foiling == etchedFoil && !card.HasFinish(matcher.FinishEtched) ||
			offer.Foil && !card.HasFinish(matcher.FinishFoil) && !card.HasFinish(matcher.FinishEtched) ||
			!offer.Foil && !card.HasFinish(matcher.FinishNonfoil) {
			return false
		}
	}
	return true
}

const (
	// reach is how many listings on either side speak for a listing's number.
	reach = 25

	// A listing whose name fits one printing says more than one still open.
	settledVote = 3
	openVote    = 1

	// minVotes is the least a number needs behind it. One settled neighbor can
	// agree by chance.
	minVotes = 2 * settledVote

	// span is how far on either side of a number a run's settled listings may
	// be and still show the number is one of the run's.
	span = 10
)

// run is a stretch of listings whose ids follow their collector numbers: step
// apart for consecutive numbers, start being the id number zero would have.
// The step is two where each card is listed in English and Japanese, and one
// where it is not.
type run struct {
	step, start int
}

func (r run) holds(id int, candidates []candidate) bool {
	return slices.ContainsFunc(candidates, func(c candidate) bool {
		return r.start+r.step*c.number == id
	})
}

// settle narrows the listings fitting several printings to the one whose
// number puts it in the same run as the listings around it, and reports
// whether it settled any. A listing two numbers fit about as well stays open.
func settle(rows []placed) bool {
	settled := false
	for i, row := range rows {
		if len(row.candidates) < 2 {
			continue
		}
		var best candidate
		var most, second int
		for _, c := range row.candidates {
			if takenElsewhere(rows, row.id, c.number) {
				continue
			}
			votes := 0
			for _, step := range []int{1, 2} {
				votes = max(votes, votesFor(rows, i, run{step, row.id - step*c.number}))
			}
			if votes > most {
				best, most, second = c, votes, most
			} else {
				second = max(second, votes)
			}
		}
		if most >= minVotes && most >= 2*second {
			rows[i].candidates = []candidate{best}
			settled = true
		}
	}
	return settled
}

// takenElsewhere reports whether a run settled on both sides of a number
// gives it another id, so that the listing holding id is another printing.
func takenElsewhere(rows []placed, id, number int) bool {
	for _, step := range []int{1, 2} {
		below, above := map[int]bool{}, map[int]bool{}
		for _, row := range rows {
			if len(row.candidates) != 1 {
				continue
			}
			settled := row.candidates[0].number
			start := row.id - step*settled
			if start+step*number == id {
				continue
			}
			if settled <= number && settled >= number-span {
				below[start] = true
			}
			if settled >= number && settled <= number+span {
				above[start] = true
			}
		}
		for start := range below {
			if above[start] {
				return true
			}
		}
	}
	return false
}

// votesFor weighs the listings around one that are in the run r.
func votesFor(rows []placed, i int, r run) int {
	votes := 0
	for j := max(0, i-reach); j < min(len(rows), i+reach+1); j++ {
		if j == i || !r.holds(rows[j].id, rows[j].candidates) {
			continue
		}
		if len(rows[j].candidates) == 1 {
			votes += settledVote
		} else {
			votes += openVote
		}
	}
	return votes
}

// match finds the printing a listing sells in one finish. listingPrintings
// tells it outright, as does a picture hosted by Scryfall, one from
// magiccards.info does by its number, and any other leaves it to the listing's
// name and the place its shelf gave it.
func match(b *matcher.Backend, shelf string, listing tmListing, foil bool, at map[string][]candidate) (string, error) {
	set, _, onEtchedShelf := readShelfName(b, shelf)
	etched := onEtchedShelf || foil && listing.Foiling == etchedFoil

	told, found := listingPrintings[listing.ID]
	if found {
		cards := b.MatchInSetNumber(canonical(b, listing.Name), told.set, told.number)
		if len(cards) == 0 {
			return "", fmt.Errorf("%w: %s %s", matcher.ErrCardDoesNotExist, told.set, told.number)
		}
		return inFinish(b, cards[0].UUID, foil, etched)
	}

	m := scryfallRE.FindStringSubmatch(listing.Image)
	if m != nil {
		cardID, err := inFinish(b, b.ConvertID(matcher.IDSpaceScryfall, m[1]), foil, etched)
		if err == nil && nameAgrees(b, cardID, listing.Name) && checkLanding(b, set, listing, cardID) == nil {
			return cardID, nil
		}
	}

	m = mcinfoRE.FindStringSubmatch(listing.Image)
	if m != nil && set != nil {
		cards := b.MatchInSetNumber(canonical(b, listing.Name), set.Code, m[1])
		if len(cards) == 1 {
			cardID, err := inFinish(b, cards[0].UUID, foil, etched)
			if err == nil {
				return cardID, nil
			}
		}
	}

	candidates := at[listing.ID]
	if candidates == nil && set != nil {
		candidates = candidatesOf(b, set, listing, onEtchedShelf)
	}
	if len(candidates) == 1 {
		return inFinish(b, candidates[0].card.UUID, foil, etched)
	}
	if len(candidates) > 1 {
		numbers := make([]string, 0, len(candidates))
		for _, c := range candidates {
			numbers = append(numbers, c.card.Number)
		}
		return "", fmt.Errorf("%w: %s %s", errUnplaced, set.Code, strings.Join(numbers, " "))
	}

	in := matcher.InputCard{Name: listing.Name, Edition: editionOf(shelf), Foil: foil}
	cardID, err := b.Match(&in)
	if err != nil {
		return "", err
	}
	err = checkLanding(b, set, listing, cardID)
	if err != nil {
		return "", err
	}
	return inFinish(b, cardID, foil, etched)
}

// checkLanding refuses a printing outside the set its shelf names. A shelf
// naming none holds promos or reprints, some of them numbered past the end of
// a regular set, and never the regular printings themselves, which the matcher
// falls back to for an edition it cannot read. It refuses a serialized copy
// too, unless the listing says it is one.
func checkLanding(b *matcher.Backend, set *matcher.Set, listing tmListing, cardID string) error {
	co, err := b.GetUUID(cardID)
	if err != nil {
		return err
	}
	if isSerialized(co.Card) != (listing.Foiling == serializedFoil) {
		return fmt.Errorf("%w: landed on %s", errNotSerialized, co)
	}
	landed, err := b.GetSet(co.SetCode)
	if err != nil {
		return err
	}
	var fits bool
	if set != nil {
		fits = landed.Code == set.Code || landed.ParentCode == set.Code ||
			strings.HasPrefix(landed.Name, set.Name)
	} else {
		number, _ := strconv.Atoi(numberRE.FindString(co.Number))
		fits = landed.Code == theList || !slices.Contains(regularTypes, landed.Type) ||
			landed.BaseSetSize > 0 && number > landed.BaseSetSize
	}
	if !fits {
		return fmt.Errorf("%w: landed on %s", errElsewhere, co)
	}
	return nil
}

// inFinish returns a printing's sibling in the finish asked for, refusing one
// not sold in it. The storefront calls an etched card foil, wherever it keeps
// no shelf for a set's etched copies.
func inFinish(b *matcher.Backend, uuid string, foil, etched bool) (string, error) {
	co, err := b.GetUUID(uuid)
	if err != nil {
		return "", err
	}
	etchedShelf := etched
	etched = etched || foil && !co.HasFinish(matcher.FinishFoil)
	cardID, err := b.MatchID(uuid, foil, etched)
	if err != nil {
		return "", err
	}
	landed, err := b.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	if (landed.Foil || landed.Etched) != foil || etchedShelf && !landed.Etched {
		return "", fmt.Errorf("%w: %s", matcher.ErrCardWrongFinish, landed)
	}
	return cardID, nil
}

func nameAgrees(b *matcher.Backend, cardID, name string) bool {
	co, err := b.GetUUID(cardID)
	return err == nil && matcher.Equals(co.Name, canonical(b, name))
}
