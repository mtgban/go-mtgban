package sealedname

import (
	"maps"
	"slices"
	"strconv"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// Listing is a product as a shop lists it.
type Listing struct {
	// ID is the shop's id of the product, a number, or empty where it gives none.
	ID    string
	Title string
	// Shelf is where the shop files it.
	Shelf string
	// Dearest is the most a variant of it costs.
	Dearest float64
}

// Placer decides which datastore product each of a shop's listings is.
type Placer struct {
	finder *Finder
	// idName is the identifier a datastore carries the shop's product id under.
	idName string
	// products holds the datastore's products by that id.
	products map[string]string
	printf   func(format string, a ...any)
}

// NewPlacer returns a placer for the shop whose ids are named idName.
func NewPlacer(b *matcher.Backend, idName string, printf func(format string, a ...any)) *Placer {
	p := &Placer{finder: New(b), idName: idName, products: map[string]string{}, printf: printf}
	for _, uuid := range b.GetSealedUUIDs() {
		co, err := b.GetUUID(uuid)
		if err != nil || co.Identifiers[idName] == "" {
			continue
		}
		p.products[co.Identifiers[idName]] = uuid
	}
	return p
}

// Match places a listing by the shop's id where the datastore has it, by name
// otherwise. A product holding an id of the shop's is another listing's, but for
// a listing with none to compare.
func (p *Placer) Match(l Listing) mtgban.SealedMatch {
	match := mtgban.SealedMatch{StoreID: l.ID, Name: l.Title}
	uuid, found := p.products[l.ID]
	if found {
		match.UUID = uuid
		match.Via = mtgban.SealedByID
		return match
	}
	if p.finder.backend.IgnoresSealedID(p.idName, l.ID) {
		match.Via = mtgban.SealedSkipped
		match.Reason = mtgban.SealedIgnored
		return match
	}

	uuid, reason := p.finder.Find(l.Title, l.Shelf, l.Dearest)
	if reason == Other || reason == Foreign {
		match.Via = mtgban.SealedSkipped
		match.Reason = reason
		return match
	}
	if reason == "" {
		co, err := p.finder.backend.GetUUID(uuid)
		if err == nil && l.ID != "" && co.Identifiers[p.idName] != "" {
			reason = Held
		}
	}
	if reason != "" {
		match.Via = mtgban.SealedRefused
		match.Reason = reason
		return match
	}
	match.UUID = uuid
	match.Via = mtgban.SealedByName
	return match
}

// Price places the listings, hands each one placed to add with its position,
// and logs what was refused and how the rest was placed. add says whether the
// listing had something to price.
func (p *Placer) Price(listings []Listing, add func(uuid string, i int) bool) {
	p.printf("Loaded %d sealed products", len(p.products))

	via := map[int]mtgban.SealedVia{}
	names := map[int]string{}
	placed := map[int][]string{}
	named := map[string][]int{}
	dropped := map[string]int{}
	ids := make([]int, len(listings))
	for i, l := range listings {
		match := p.Match(l)
		if match.UUID == "" {
			if match.Via == mtgban.SealedRefused {
				dropped[match.Reason]++
				p.printf("%s %q: %s", match.StoreID, match.Name, match.Reason)
			}
			continue
		}
		// One of no id is told by its position, which no id can be
		id := -1 - i
		if l.ID != "" {
			var err error
			id, err = strconv.Atoi(l.ID)
			if err != nil {
				p.printf("%q: %v", l.Title, err)
				continue
			}
		}
		ids[i] = id
		via[id] = match.Via
		names[id] = l.Title
		placed[id] = []string{match.UUID}
		if match.Via == mtgban.SealedByName {
			named[match.UUID] = append(named[match.UUID], id)
		}
	}
	mtgban.DropSealedExtras(p.finder.backend, names, placed, named, p.printf)

	// A product goes to the listing holding its id before one of its name
	priced := map[int]mtgban.SealedVia{}
	for _, first := range []bool{true, false} {
		for i, id := range ids {
			if len(placed[id]) > 0 && (via[id] == mtgban.SealedByID) == first && add(placed[id][0], i) {
				priced[id] = via[id]
			}
		}
	}
	for _, reason := range slices.Sorted(maps.Keys(dropped)) {
		p.printf("Dropped %d of %d products: %s", dropped[reason], len(listings), reason)
	}
	byID, bridged, byName := mtgban.CountSealedVia(priced)
	p.printf("Priced %d products by id, %d through a bridge, %d by name", byID, bridged, byName)
}
