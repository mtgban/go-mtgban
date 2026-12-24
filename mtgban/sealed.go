package mtgban

import "github.com/mtgban/go-mtgban/matcher"

// SealedVia says how a store's sealed product reached a datastore product, or
// why it did not. The zero value is none of these, a match left unfilled.
type SealedVia int

const (
	// SealedByID means the datastore carries the store's own id.
	SealedByID SealedVia = iota + 1
	// SealedByBridge means it was placed through another store's id.
	SealedByBridge
	// SealedByName means it was placed by the name resolver.
	SealedByName
	// SealedSkipped means a rule says the datastore does not carry it.
	SealedSkipped
	// SealedRefused means the resolver could not place it.
	SealedRefused
)

// SealedIgnored is the Reason of a product skipped because
// Backend.IgnoresSealedID knows its id. A run neither logs nor counts one.
const SealedIgnored = "ignored id"

// String names the value, for logs and test failures.
func (via SealedVia) String() string {
	switch via {
	case SealedByID:
		return "by id"
	case SealedByBridge:
		return "by bridge"
	case SealedByName:
		return "by name"
	case SealedSkipped:
		return "skipped"
	case SealedRefused:
		return "refused"
	}
	return "unknown"
}

// SealedMatch is what a sealed scraper's matching decided for one product of
// a store's catalog, before any stock or price was looked at.
type SealedMatch struct {
	// StoreID is the store's id for the product, as the store writes it.
	StoreID string
	// Name is the product's name, as the store writes it.
	Name string
	// UUID is the datastore product it was placed on, set for SealedByID,
	// SealedByBridge and SealedByName. Where the store maps one id to
	// several, it is the one a plain nonfoil listing is priced onto.
	UUID string
	// Via says how it was placed, or that it was not.
	Via SealedVia
	// Reason says why, set for SealedSkipped and SealedRefused.
	Reason string
}

// CountSealedVia counts the priced products of a run, keyed by the store's
// id, by how each was placed; skipped and refused ones count nowhere.
func CountSealedVia[K comparable](priced map[K]SealedVia) (byID, bridged, named int) {
	for _, via := range priced {
		switch via {
		case SealedByID:
			byID++
		case SealedByBridge:
			bridged++
		case SealedByName:
			named++
		}
	}
	return byID, bridged, named
}

// DropSealedExtras keeps a bundle's price off the plain product. A store's
// "Booster Box" and "Booster Box Bundle" can both match the datastore's
// Booster Box by name; this drops the bundle, whose name says something extra,
// from productMap and returns how many products it dropped. A name stays when
// nothing plainer matched the same product, or when its only extra words are
// the set's own name (see Backend.SealedNameSubsumed).
//
// names holds the store's names by its product id, productMap the datastore
// products each id prices, and named the ids placed by name, by the product
// they reached. A product missing from named is never dropped, but its name can
// still show another one to be the extra.
func DropSealedExtras(b *matcher.Backend, names map[int]string, productMap map[int][]string, named map[string][]int, logf LogCallbackFunc) int {
	var pruned int
	for uuid, ids := range named {
		co, err := b.GetUUID(uuid)
		if err != nil {
			continue
		}
		var beside []string
		for id, uuids := range productMap {
			// The map can hold a product the store's catalog did not list
			name, known := names[id]
			if known && len(uuids) > 0 && uuids[0] == uuid {
				beside = append(beside, name)
			}
		}
		for _, id := range ids {
			if !b.SealedNameSubsumed(names[id], beside, co.Edition) {
				continue
			}
			logf("%q (%d): names a product built on %s", names[id], id, uuid)
			delete(productMap, id)
			pruned++
		}
	}
	return pruned
}
