package matcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
)

// ignoredSection is the key of a sealed ids file that holds IgnoredSealedIDs,
// beside the products' keys.
const ignoredSection = "ignored"

// SealedIDs is a curated file of store ids for sealed products, by the
// product's uuid and then the id's name (csiId, scgId, ...) as a datastore
// publishes it in a product's identifiers.
type SealedIDs map[string]map[string]string

// IgnoredSealedIDs are the store products a person settled as no product of
// the datastore: under each id's name (mcmId, scgId, ...), the store's name
// for the product by its id.
type IgnoredSealedIDs map[string]map[string]string

// ReadSealedIDs reads the SealedIDs of a sealed ids file: an object of uuids,
// each holding an object of id names to ids, and nothing after it. Every uuid,
// name and id must be non-empty. The ignored section is left out.
func ReadSealedIDs(r io.Reader) (SealedIDs, error) {
	sections, err := readSections(r)
	if err != nil {
		return nil, err
	}
	delete(sections, ignoredSection)
	ids := SealedIDs{}
	for uuid, section := range sections {
		if uuid == "" {
			return nil, errors.New("matcher: reading sealed ids: empty uuid")
		}
		var named map[string]string
		err := json.Unmarshal(section, &named)
		if err != nil {
			return nil, fmt.Errorf("matcher: reading sealed ids: %s: %w", uuid, err)
		}
		for name, id := range named {
			if name == "" {
				return nil, fmt.Errorf("matcher: reading sealed ids: %s has an empty id name", uuid)
			}
			if id == "" {
				return nil, fmt.Errorf("matcher: reading sealed ids: %s has an empty %s", uuid, name)
			}
		}
		ids[uuid] = named
	}
	return ids, nil
}

// ReadIgnoredSealedIDs reads the ignored section of a sealed ids file of any
// game, whatever the products beside it look like. A file without the section
// ignores nothing.
func ReadIgnoredSealedIDs(r io.Reader) (IgnoredSealedIDs, error) {
	sections, err := readSections(r)
	if err != nil {
		return nil, err
	}
	section, found := sections[ignoredSection]
	if !found {
		return nil, nil
	}
	var ids IgnoredSealedIDs
	err = json.Unmarshal(section, &ids)
	if err != nil {
		return nil, fmt.Errorf("matcher: reading ignored sealed ids: %w", err)
	}
	return ids, nil
}

// readSections reads a sealed ids file's one object, leaving its values raw.
func readSections(r io.Reader) (map[string]json.RawMessage, error) {
	var sections map[string]json.RawMessage
	dec := json.NewDecoder(r)
	err := dec.Decode(&sections)
	if err != nil {
		return nil, fmt.Errorf("matcher: reading sealed ids: %w", err)
	}
	_, err = dec.Token()
	if err != io.EOF {
		return nil, errors.New("matcher: reading sealed ids: data after the object")
	}
	if sections == nil {
		return nil, errors.New("matcher: reading sealed ids: no object")
	}
	return sections, nil
}

// SealedIDReport counts what merging a SealedIDs file did: ids written,
// ids already held as given, ids that differ from the one held or that another
// product holds, and uuids that are no sealed product of the backend.
type SealedIDReport struct {
	Filled, Redundant, Conflicts, Unknown int
}

type openConfig struct {
	sealedIDs SealedIDs
	report    *SealedIDReport
	ignored   IgnoredSealedIDs
}

// OpenOption changes how Open loads a datastore.
type OpenOption func(*openConfig)

// WithSealedIDs has Open fill the sealed products' missing ids from ids,
// before the backend is handed back. An id a product already holds is never
// changed, nor given to a second product. report, when not nil, receives the
// counts. Nil ids merge nothing.
func WithSealedIDs(ids SealedIDs, report *SealedIDReport) OpenOption {
	return func(cfg *openConfig) {
		cfg.sealedIDs = ids
		cfg.report = report
	}
}

// WithIgnoredSealedIDs has Open keep ids for IgnoresSealedID to answer from.
func WithIgnoredSealedIDs(ids IgnoredSealedIDs) OpenOption {
	return func(cfg *openConfig) {
		cfg.ignored = ids
	}
}

// IgnoresSealedID reports whether a person settled the store product with this
// id, under the id's name (mcmId, scgId, ...), as no product of the datastore.
// A sealed scraper asks it for an id no product holds, and skips the product.
func (b *Backend) IgnoresSealedID(name, id string) bool {
	_, found := b.ignoredSealedIDs[name][id]
	return found
}

// mergeSealedIDs fills gaps only, visiting uuids in order so the result
// never depends on map order.
func (b *Backend) mergeSealedIDs(ids SealedIDs) SealedIDReport {
	var report SealedIDReport
	uuids := make([]string, 0, len(ids))
	for uuid := range ids {
		uuids = append(uuids, uuid)
	}
	sort.Strings(uuids)

	// A store's id names one product: the scrapers map it to a single uuid.
	type storeID struct{ name, id string }
	holders := map[storeID]string{}
	for _, uuid := range b.AllSealedUUIDs {
		for name, id := range b.UUIDs[uuid].Identifiers {
			holders[storeID{name, id}] = uuid
		}
	}

	for _, uuid := range uuids {
		co := b.UUIDs[uuid]
		if co == nil || !co.Sealed {
			report.Unknown++
			continue
		}
		var entry *SealedProduct
		if set := b.Sets[co.SetCode]; set != nil {
			for i := range set.SealedProduct {
				if set.SealedProduct[i].UUID == uuid {
					entry = &set.SealedProduct[i]
					break
				}
			}
		}

		names := make([]string, 0, len(ids[uuid]))
		for name := range ids[uuid] {
			names = append(names, name)
		}
		sort.Strings(names)

		for _, name := range names {
			id := ids[uuid][name]
			held := co.Identifiers[name]
			if held == "" && entry != nil {
				held = entry.Identifiers[name]
			}
			switch {
			case held == id:
				report.Redundant++
				continue
			case held != "":
				report.Conflicts++
				continue
			}
			_, taken := holders[storeID{name, id}]
			if taken {
				report.Conflicts++
				continue
			}
			// A TCGplayer id is filed for MatchID only in a game whose loader
			// publishes that space: one that keeps sealed out of MatchID's
			// reach keeps it out here too, and the id lands in identifiers
			// alone.
			index, indexed := b.ExternalIdentifiers[IDSpaceTCGplayer]
			if name == "tcgplayerProductId" && indexed {
				owner, claimed := index[id]
				if claimed && owner != uuid {
					report.Conflicts++
					continue
				}
				index[id] = uuid
			}
			// The two views share one map where the loader made them so, and
			// a product with none gets one both hold from then on.
			if co.Identifiers == nil {
				if entry != nil && entry.Identifiers != nil {
					co.Identifiers = entry.Identifiers
				} else {
					co.Identifiers = map[string]string{}
				}
			}
			co.Identifiers[name] = id
			holders[storeID{name, id}] = uuid
			if entry != nil {
				if entry.Identifiers == nil {
					entry.Identifiers = co.Identifiers
				}
				entry.Identifiers[name] = id
			}
			report.Filled++
		}
	}
	return report
}
