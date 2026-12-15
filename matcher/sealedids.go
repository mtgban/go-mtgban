package matcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
)

// SealedIDs is a curated file of store ids for sealed products, by the
// product's uuid and then the id's name (csiId, scgId, ...) as a datastore
// publishes it in a product's identifiers.
type SealedIDs map[string]map[string]string

// ReadSealedIDs reads a SealedIDs file: an object of uuids, each holding an
// object of id names to ids, and nothing after it. Every uuid, name and id must be non-empty.
func ReadSealedIDs(r io.Reader) (SealedIDs, error) {
	var ids SealedIDs
	dec := json.NewDecoder(r)
	err := dec.Decode(&ids)
	if err != nil {
		return nil, fmt.Errorf("matcher: reading sealed ids: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("matcher: reading sealed ids: data after the object")
	}
	if ids == nil {
		return nil, errors.New("matcher: reading sealed ids: no object")
	}
	for uuid, named := range ids {
		if uuid == "" {
			return nil, errors.New("matcher: reading sealed ids: empty uuid")
		}
		for name, id := range named {
			if name == "" {
				return nil, fmt.Errorf("matcher: reading sealed ids: %s has an empty id name", uuid)
			}
			if id == "" {
				return nil, fmt.Errorf("matcher: reading sealed ids: %s has an empty %s", uuid, name)
			}
		}
	}
	return ids, nil
}

// SealedIDReport counts what merging a SealedIDs file did: ids written,
// ids already held as given, ids that differ from the one held or that the
// TCGplayer index gives to another uuid, and uuids that are no sealed
// product of the backend.
type SealedIDReport struct {
	Filled, Redundant, Conflicts, Unknown int
}

type openConfig struct {
	sealedIDs *SealedIDs
	report    *SealedIDReport
}

// OpenOption changes how Open loads a datastore.
type OpenOption func(*openConfig)

// WithSealedIDs has Open fill the sealed products' missing ids from ids,
// before the backend is handed back. An id a product already holds is never
// changed. report, when not nil, receives the counts.
func WithSealedIDs(ids SealedIDs, report *SealedIDReport) OpenOption {
	return func(cfg *openConfig) {
		cfg.sealedIDs = &ids
		cfg.report = report
	}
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

	for _, uuid := range uuids {
		co := b.UUIDs[uuid]
		if co == nil || !(co.Sealed || slices.Contains(b.AllSealedUUIDs, uuid)) {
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
			if name == "tcgplayerProductId" {
				owner, claimed := b.ExternalIdentifiers[IDSpaceTCGplayer][id]
				if claimed && owner != uuid {
					report.Conflicts++
					continue
				}
				if b.ExternalIdentifiers[IDSpaceTCGplayer] == nil {
					b.ExternalIdentifiers[IDSpaceTCGplayer] = map[string]string{}
				}
				b.ExternalIdentifiers[IDSpaceTCGplayer][id] = uuid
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
