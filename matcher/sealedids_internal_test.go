package matcher

import "testing"

// A game whose loader publishes no TCGplayer space keeps its sealed products
// out of MatchID's reach; a filled TCGplayer id must not open that space.
func TestMergeSealedIDsLeavesAnUnpublishedTCGplayerSpaceAlone(t *testing.T) {
	b := NewBackend()
	b.Sets["AAA"] = &Set{Name: "Set A"}
	b.AddSealed("s1", "Booster Box", "AAA", "", nil)

	report := b.mergeSealedIDs(SealedIDs{"s1": {"tcgplayerProductId": "500"}})

	if _, found := b.ExternalIdentifiers[IDSpaceTCGplayer]; found {
		t.Errorf("the merge opened the TCGplayer space: %v", b.ExternalIdentifiers)
	}
	if got := b.UUIDs["s1"].Identifiers["tcgplayerProductId"]; got != "500" {
		t.Errorf("s1 tcgplayerProductId = %q, want 500", got)
	}
	if report != (SealedIDReport{Filled: 1}) {
		t.Errorf("report = %+v, want {Filled:1}", report)
	}
}
