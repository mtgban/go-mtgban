package yugioh

import (
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// TestPrintRunUUIDs walks every printing and asks each print run it carries
// for the uuid pricing it. Each has to answer with the entry stamped with
// that run, no two runs of a printing and no two printings may answer with
// one uuid, and every stored entry has to be some printing's run - a run
// silently overwritten in FoilUUIDs would leave a uuid nothing can reach.
// The shared names stay refused throughout: they are the flag slots aimed
// at the default run, and answering one with a run would hand a bare foil
// flag a printing nobody asked for.
func TestPrintRunUUIDs(t *testing.T) {
	b := gametest.Backend(t, matcher.GameYuGiOh)

	owner := map[string]string{}
	var printings, runs int
	for _, code := range b.AllSets {
		for _, card := range b.Sets[code].Cards {
			printings++

			runOf := map[string]string{}
			for key, target := range card.FoilUUIDs {
				if key == matcher.FinishNonfoil || key == matcher.FinishFoil {
					continue
				}
				if other, found := runOf[target]; found {
					t.Errorf("%s: runs %q and %q share uuid %s", card.UUID, other, key, target)
				}
				runOf[target] = key
				if prev, found := owner[target]; found && prev != card.UUID {
					t.Errorf("uuid %s answers for printings %s and %s", target, prev, card.UUID)
				}
				owner[target] = card.UUID

				co, err := b.GetUUID(target)
				if err != nil {
					t.Errorf("%s: run %q names unknown uuid %s", card.UUID, key, target)
					continue
				}
				if co.Finish != key {
					t.Errorf("%s: run %q names uuid %s carrying finish %q",
						card.UUID, key, target, co.Finish)
				}
				got, err := b.MatchIDFinish(card.UUID, key)
				if err != nil || got != target {
					t.Errorf("MatchIDFinish(%s, %q) = (%q, %v), want %q",
						card.UUID, key, got, err, target)
				}
				runs++
			}

			// The flag slots are a compatibility layer, never a run of
			// their own: they have to land on a run the printing carries.
			for _, slot := range []string{matcher.FinishNonfoil, matcher.FinishFoil} {
				target := card.FoilUUIDs[slot]
				if target == "" {
					t.Errorf("%s: flag slot %q names no run", card.UUID, slot)
					continue
				}
				if _, found := runOf[target]; !found {
					t.Errorf("%s: flag slot %q names uuid %s that no run carries",
						card.UUID, slot, target)
				}
			}

			// The shared names name no run and answer as the flags do
			for _, shared := range [][2]string{
				{"Nonfoil", matcher.FinishNonfoil},
				{"Normal", matcher.FinishNonfoil},
				{"Foil", matcher.FinishFoil},
			} {
				got, err := b.MatchIDFinish(card.UUID, shared[0])
				if want := card.FoilUUIDs[shared[1]]; err != nil || got != want {
					t.Errorf("MatchIDFinish(%s, %q) = (%q, %v), want the %s slot's %q",
						card.UUID, shared[0], got, err, shared[1], want)
				}
			}
		}
	}

	var orphans int
	for uuid, co := range b.UUIDs {
		if co.Sealed {
			continue
		}
		if _, found := owner[uuid]; !found {
			orphans++
			t.Errorf("uuid %s carries finish %q but no printing names it", uuid, co.Finish)
		}
	}
	if printings == 0 || runs == 0 {
		t.Fatalf("datastore carries no print runs: %d printings, %d runs", printings, runs)
	}
	t.Logf("%d printings, %d print runs, %d orphaned entries", printings, runs, orphans)
}

// mintedRunsFixture is the two runs datastore-gen mints for one European
// print, copied from its build: neither carries a TCGplayer product id.
const mintedRunsFixture = `{"data": {
	"game": "yugioh",
	"properties": {"rarity": ["Ultra Rare"], "attribute": ["SPELL"]},
	"sets": {"MRL": {"name": "Magic Ruler", "releaseDate": "2002-09-16"}},
	"cards": [
		{"id": "mrl-e047_unlimited", "name": "Mystical Space Typhoon", "setCode": "MRL", "number": "MRL-E047", "rarity": "Ultra Rare", "finish": "Unlimited", "variant": "European", "promoTypes": ["european"], "type": "Quick-Play Spell", "attribute": "SPELL", "attributes": ["SPELL"], "externalLinks": {"konamiId": 5318639}},
		{"id": "mrl-e047_1stedition", "name": "Mystical Space Typhoon", "setCode": "MRL", "number": "MRL-E047", "rarity": "Ultra Rare", "finish": "1st Edition", "variant": "European", "promoTypes": ["european"], "type": "Quick-Play Spell", "attribute": "SPELL", "attributes": ["SPELL"], "externalLinks": {"konamiId": 5318639}}
	]
}}`

// TestMintedRunsShareAPrinting pins that the runs of a print minted without
// a product id load as one printing whose FoilUUIDs names each run.
func TestMintedRunsShareAPrinting(t *testing.T) {
	b, err := Load(strings.NewReader(mintedRunsFixture))
	if err != nil {
		t.Fatal(err)
	}
	cards := b.Sets["MRL"].Cards
	if len(cards) != 1 {
		t.Fatalf("MRL-E047 loaded as %d printings, want 1", len(cards))
	}
	for _, run := range [][2]string{
		{matcher.RunUnlimited, "mrl-e047_unlimited"},
		{matcher.Run1stEdition, "mrl-e047_1stedition"},
	} {
		got, err := b.MatchIDFinish(cards[0].UUID, matcher.FinishSlug(run[0]))
		if err != nil || got != run[1] {
			t.Errorf("run %q = (%q, %v), want %q", run[0], got, err, run[1])
		}
	}
}

// TestCardmarketIDIsIndexed pins that a printing published with a Cardmarket
// id is found by it, and that two at one number stay two products.
func TestCardmarketIDIsIndexed(t *testing.T) {
	fixture := strings.Replace(mintedRunsFixture, `"externalLinks": {"konamiId": 5318639}}`,
		`"identifiers": {"mcmId": "829739"}}`, 1)
	fixture = strings.Replace(fixture, `"externalLinks": {"konamiId": 5318639}}`,
		`"identifiers": {"mcmId": "829740"}}`, 1)
	b, err := Load(strings.NewReader(fixture))
	if err != nil {
		t.Fatal(err)
	}
	for mcmID, want := range map[string]string{"829739": "mrl-e047_unlimited", "829740": "mrl-e047_1stedition"} {
		got := b.ConvertID(matcher.IDSpaceCardmarket, mcmID)
		if got != want {
			t.Errorf("Cardmarket %s resolved to %q, want %q", mcmID, got, want)
		}
		co, err := b.GetUUID(got)
		if err != nil || co.Identifiers["mcmId"] != mcmID {
			t.Errorf("%s carries identifiers %v (%v), want mcmId %s", want, co, err, mcmID)
		}
	}
	n := len(b.Sets["MRL"].Cards)
	if n != 2 {
		t.Errorf("two Cardmarket products loaded as %d printings, want 2", n)
	}
}
