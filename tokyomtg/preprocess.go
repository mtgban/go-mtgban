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

// theList is the set of the reprints Mystery Booster and Secret Lair decks
// hold, which the datastore types as a masters set.
const theList = "PLST"

// regularTypes are the kinds of set sold in boosters and decks of their own.
var regularTypes = []string{
	"commander", "core", "draft_innovation", "eternal", "expansion", "masterpiece", "masters", "starter",
}

var (
	scryfallRE = regexp.MustCompile(`^(?:https?:)?//cards\.scryfall\.io/.*/([0-9a-f]{8}-[0-9a-f-]{27})\.`)
	mcinfoRE   = regexp.MustCompile(`^(?:https?:)?//magiccards\.info/scans/en/[^/]+/(\d+)[a-z]?\.`)
	numberRE   = regexp.MustCompile(`^\d+`)
)

// variantsSuffix ends the name of the shelf holding a set's other frames,
// which its regular printings are filed apart from.
const variantsSuffix = " Variants"

// etchedSuffix ends the name of the shelf holding a set's etched foils, which
// the listing itself calls foil.
const etchedSuffix = " Etched"

// readShelfName splits a shelf's name into the set it holds and which of the
// set's printings are on it. The set is nil for a shelf naming none.
func readShelfName(b *matcher.Backend, shelf string) (set *matcher.Set, variants, etched bool) {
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
	"Stardates Cards":                                        "Stardates",
	"Stellar Sights":                                         "Edge of Eternities: Stellar Sights",
	"Jumpstart 2025":                                         "Foundations Jumpstart",
	"Mystery Booster 2 Playtest Cards":                       "Mystery Booster 2",
	"Modern Horizons 3 Retro Reprints":                       "Modern Horizons 2 Timeshifts",
	"Breaking News Bonus Sheet":                              "Breaking News",
	"Commander Masters Commander":                            "Commander Masters",
	"The Lord of the Rings: Tales of Middle-earth (Holiday)": "The Lord of the Rings: Tales of Middle-earth",
	"Secret Lair 30th Anniversary Countdown Kit":             "Secret Lair Countdown",
	"Time Spiral Remastered Bonus Sheet":                     "Time Spiral Remastered",
	"Divine vs. Demonic (Anthology)":                         "Duel Decks Anthology: Divine vs. Demonic",
	"Elves vs. Goblins (Anthology)":                          "Duel Decks Anthology: Elves vs. Goblins",
	"Garruk vs. Liliana (Anthology)":                         "Duel Decks Anthology: Garruk vs. Liliana",
	"Jace vs. Chandra (Anthology)":                           "Duel Decks Anthology: Jace vs. Chandra",
	"Asia Pacific Lands":                                     "Asia Pacific Land Program",
	"Guru Program":                                           "Guru",
	"HarperPrism Books":                                      "HarperPrism Book Promos",
	"Throne of Eldraine Brawl Decks":                         "Throne of Eldraine",
	"Modern Masters (2017 Edition)":                          "Modern Masters 2017",
	"Modern Masters (2015 Edition)":                          "Modern Masters 2015",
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
// among those sold by grade.
func unsupported(listing tmListing) bool {
	return listing.Language != english ||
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
// have a shelf of their own.
func place(b *matcher.Backend, shelf string, split bool, listings []tmListing) map[string][]candidate {
	set, variants, etched := readShelfName(b, shelf)
	if set == nil {
		return nil
	}

	var rows []placed
	named := map[string]int{}
	for _, listing := range listings {
		id, err := strconv.Atoi(listing.ID)
		if err != nil {
			continue
		}
		all := candidatesOf(b, set, listing, etched)
		if len(all) == 0 {
			continue
		}
		rows = append(rows, placed{listing: listing, id: id, all: all})
		named[listing.Name]++
	}
	slices.SortFunc(rows, func(a, c placed) int { return a.id - c.id })

	for i, row := range rows {
		rows[i].candidates = row.all
		// A regular shelf listing a name twice holds more than its regular
		// printing
		if variants || split && named[row.listing.Name] == 1 {
			rows[i].candidates = onSide(b, set, row, variants)
		}
	}
	// So does one whose neighbors give the regular printing another id
	var reopened []int
	for i, row := range rows {
		if len(row.candidates) == 1 && len(row.all) > 1 && takenElsewhere(rows, row.id, row.candidates[0].number) {
			reopened = append(reopened, i)
		}
	}
	for _, i := range reopened {
		rows[i].candidates = rows[i].all
	}

	for settle(rows) {
	}
	reopenShared(rows)

	out := map[string][]candidate{}
	for _, row := range rows {
		out[row.listing.ID] = row.candidates
	}
	return out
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
		if len(row.candidates) != 1 || len(row.all) == 1 {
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
// name sold in every finish it is in stock in.
func candidatesOf(b *matcher.Backend, set *matcher.Set, listing tmListing, etched bool) []candidate {
	var all []candidate
	for _, card := range b.MatchInSet(canonical(b, listing.Name), set.Code) {
		if card.Language != "" && card.Language != "English" || !soldAs(card, listing, etched) {
			continue
		}
		number, err := strconv.Atoi(numberRE.FindString(card.Number))
		if err != nil {
			continue
		}
		// A serialized copy, "381z", shares its number with the plain one. Any
		// other suffix, "19a" or "118†", is a printing of its own.
		if strings.HasSuffix(card.Number, "z") {
			continue
		}
		all = append(all, candidate{card, number})
	}
	return all
}

// onSide narrows a listing's printings to those on the side of the set its
// shelf holds, or keeps them all when none is.
func onSide(b *matcher.Backend, set *matcher.Set, row placed, variants bool) []candidate {
	lowest := lowestNumber(b, set, row.listing)
	var side []candidate
	for _, c := range row.all {
		if isVariant(set, c, lowest) == variants {
			side = append(side, c)
		}
	}
	if len(side) == 0 {
		return row.all
	}
	return side
}

// canonical spells a name the way the datastore does, which a double-faced
// card's listing may name by either face or both.
func canonical(b *matcher.Backend, name string) string {
	for _, try := range []string{name, strings.Split(name, " // ")[0]} {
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
// the numbers and promo types saying so, a card's lowest number in a set is
// its regular printing, save for the basic lands, printed in several arts.
func isVariant(set *matcher.Set, c candidate, lowest int) bool {
	return set.BaseSetSize > 0 && c.number > set.BaseSetSize ||
		c.card.HasPromoType(magic.PromoTypeBoosterfun) ||
		c.number != lowest && !slices.Contains(c.card.Supertypes, "Basic")
}

func lowestNumber(b *matcher.Backend, set *matcher.Set, listing tmListing) int {
	lowest := 0
	for _, card := range b.MatchInSet(canonical(b, listing.Name), set.Code) {
		number, err := strconv.Atoi(numberRE.FindString(card.Number))
		if err == nil && (lowest == 0 || number < lowest) {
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
		if offer.Foil && !card.HasFinish(matcher.FinishFoil) && !card.HasFinish(matcher.FinishEtched) ||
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

// match finds the printing a listing sells in one finish. A picture hosted by
// Scryfall names it outright, one from magiccards.info by its number, and any
// other leaves it to the listing's name and the place its shelf gave it.
func match(b *matcher.Backend, shelf string, listing tmListing, foil bool, at map[string][]candidate) (string, error) {
	set, _, etched := readShelfName(b, shelf)

	m := scryfallRE.FindStringSubmatch(listing.Image)
	if m != nil {
		cardID, err := inFinish(b, b.ConvertID(matcher.IDSpaceScryfall, m[1]), foil, etched)
		if err == nil && nameAgrees(b, cardID, listing.Name) && checkLanding(b, set, cardID) == nil {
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
		candidates = candidatesOf(b, set, listing, etched)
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
	err = checkLanding(b, set, cardID)
	if err != nil {
		return "", err
	}
	return inFinish(b, cardID, foil, etched)
}

// checkLanding refuses a printing outside the set its shelf names. A shelf
// naming none holds promos or reprints, some of them numbered past the end of
// a regular set, and never the regular printings themselves, which the matcher
// falls back to for an edition it cannot read.
func checkLanding(b *matcher.Backend, set *matcher.Set, cardID string) error {
	co, err := b.GetUUID(cardID)
	if err != nil {
		return err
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
