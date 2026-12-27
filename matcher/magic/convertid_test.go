package magic

import (
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// The identifiers are shared by every finish sibling, so ConvertID's answer
// is a contract, not an accident of load order: a shared id resolves to the
// base sibling, and the etched product id to the etched one.
func TestConvertIDFilesTheBaseSibling(t *testing.T) {
	realDatastore(t)
	var checkedBase, checkedEtched bool
	for _, uuid := range testBackend.AllUUIDs {
		co, err := testBackend.GetUUID(uuid)
		if err != nil {
			t.Fatal(err)
		}

		if !checkedBase {
			scryfallID := co.Identifiers["scryfallId"]
			nonfoil, hasNonfoil := co.FoilUUIDs[matcher.FinishNonfoil]
			foil, hasFoil := co.FoilUUIDs[matcher.FinishFoil]
			if scryfallID != "" && hasNonfoil && hasFoil && nonfoil != foil {
				got := testBackend.ConvertID(matcher.IDSpaceScryfall, scryfallID)
				if got != nonfoil {
					t.Errorf("shared scryfall id %s resolved to %s, want the nonfoil sibling %s", scryfallID, got, nonfoil)
				}
				checkedBase = true
			}
		}

		if !checkedEtched {
			etchedID := co.Identifiers["tcgplayerEtchedProductId"]
			etched, hasEtched := co.FoilUUIDs[matcher.FinishEtched]
			nonfoil, hasNonfoil := co.FoilUUIDs[matcher.FinishNonfoil]
			if etchedID != "" && hasEtched && hasNonfoil && etched != nonfoil {
				got := testBackend.ConvertID(matcher.IDSpaceTCGplayer, etchedID)
				if got != etched {
					t.Errorf("etched product id %s resolved to %s, want the etched sibling %s", etchedID, got, etched)
				}
				checkedEtched = true
			}
		}

		if checkedBase && checkedEtched {
			break
		}
	}
	if !checkedBase || !checkedEtched {
		t.Fatalf("datastore offered no card to check with (base %v, etched %v)", checkedBase, checkedEtched)
	}

	// An id asked for in the wrong space stays unknown.
	if uuid := testBackend.ConvertID(matcher.IDSpaceScryfall, "272554"); uuid != "" {
		t.Errorf("a TCGplayer id resolved through the scryfall space, to %q", uuid)
	}
}

// uncorrected holds what the datastore itself gives each printing of
// scryfallCorrections, by scryfall id and tag, read before the loader
// corrects it.
var uncorrected map[[2]string]string

func readUncorrected(sets map[string]*Set) map[[2]string]string {
	ids := map[[2]string]string{}
	for _, set := range sets {
		for _, card := range slices.Concat(set.Cards, set.Tokens) {
			scryfallID := card.Identifiers["scryfallId"]
			for _, fix := range scryfallCorrections[scryfallID] {
				ids[[2]string{scryfallID, fix.tag}] = card.Identifiers[fix.tag]
			}
		}
	}
	return ids
}

// Every scryfallCorrections row reaches its printing, and a TCGplayer
// product resolves to it. A row the datastore already agrees with is
// logged as due to be deleted.
func TestScryfallCorrections(t *testing.T) {
	realDatastore(t)
	for scryfallID, fixes := range scryfallCorrections {
		uuid := testBackend.ConvertID(matcher.IDSpaceScryfall, scryfallID)
		co, err := testBackend.GetUUID(uuid)
		if err != nil {
			t.Errorf("scryfall id %s: %v", scryfallID, err)
			continue
		}
		for _, fix := range fixes {
			if uncorrected[[2]string{scryfallID, fix.tag}] == fix.is {
				t.Logf("due: scryfall id %s already carries %s %s; delete its scryfallCorrections row", scryfallID, fix.tag, fix.is)
			}
			id, found := co.Identifiers[fix.tag]
			if id != fix.is || found != (fix.is != "") {
				t.Errorf("%s %s: %s is %q (carried: %v), want %q", co.SetCode, co.Number, fix.tag, id, found, fix.is)
			}
			if fix.tag != "tcgplayerProductId" || fix.is == "" {
				continue
			}
			got := testBackend.ConvertID(matcher.IDSpaceTCGplayer, fix.is)
			if got != uuid {
				t.Errorf("%s %s: product %s resolved to %q, want %q", co.SetCode, co.Number, fix.is, got, uuid)
			}
		}
	}
}
