package starcitygames

import (
	"errors"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// TestResolveTwoSidedTokenPairing pins a two-sided token listing resolving
// to the combined entity matcher/magic/tokenpairs.go derives for the same
// physical pairing, anchored by SCG's own scryfall_id rather than guessed
// from the name alone - the same mechanism cardkingdom uses (see
// magic.MatchTokenPairing), reached here through SCG's own brace-
// wrapped face names ("{X Token}") and ahead of both the promo-shelf table
// and the plain identifier lookup, either of which would otherwise resolve
// only the one face the id happens to anchor.
func TestResolveTwoSidedTokenPairing(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	for _, tt := range []struct {
		desc       string
		sku        string
		name       string
		foil       bool
		scryfallID string
		wantName   string
		wantSet    string
	}{
		{
			desc:       "a nonfoil pairing",
			sku:        "SGL-MTG-AKH-T1T18-ENN",
			name:       "{Angel of Sanctions Token} // {Drake Token}",
			foil:       false,
			scryfallID: "a1786cb3-6f38-4f10-b5f1-8feb20e3baaf",
			wantName:   "Angel of Sanctions Token // Drake",
			wantSet:    "TAKH",
		},
		{
			// The derived pairing's own uuid carries no separate foil
			// identity a bare MatchID(tcgID) would fall back to, so this
			// also pins that the foil flag actually reaches the right
			// finish rather than silently pricing the nonfoil id. Soldier
			// pairs with exactly one partner (Rebel) in today's datastore -
			// picked deliberately over a face like Bear (which pairs with
			// four differently-numbered Food tokens on the same sheet, all
			// colliding on the same normalized name) so this test can never
			// pass by an arbitrary pick among several correct-looking
			// answers; TestTokenPairIndexCollision below pins that case.
			desc:       "a foil pairing",
			sku:        "SGL-MTG-FIC-T01T02-ENF",
			name:       "{Soldier Token} // {Rebel Token}",
			foil:       true,
			scryfallID: "c459f2ec-2aa3-44f6-999f-b1467dd4e27c",
			wantName:   "Soldier // Rebel",
			wantSet:    "TFIC",
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			finish, group := "Non-foil", "Non-foil"
			if tt.foil {
				finish, group = "Foil", "Foil"
			}
			p := CatalogProduct{
				SKU: tt.sku, Name: tt.name, Game: "Magic: The Gathering",
				Set: "Promo", Rarity: "Token", ProductType: ProductTypeSingles,
				Finish: finish, FinishGroup: group, Language: "English",
				ScryfallID: tt.scryfallID,
			}
			id, err := resolveProductID(b, GameMagic, p)
			if err != nil {
				t.Fatalf("resolveProductID(%s) = %v", tt.sku, err)
			}
			co, err := b.GetUUID(id)
			if err != nil {
				t.Fatalf("GetUUID(%s) = %v", id, err)
			}
			if co.Identifiers["derivedTokenPair"] != "true" {
				t.Errorf("%s resolved to %s (%s), want a derived token pairing", tt.sku, id, co.Card.Name)
			}
			if co.Card.Name != tt.wantName || co.SetCode != tt.wantSet {
				t.Errorf("%s resolved to %s [%s], want %s [%s]", tt.sku, co.Card.Name, co.SetCode, tt.wantName, tt.wantSet)
			}
			if co.Foil != tt.foil {
				t.Errorf("%s resolved to foil=%v, want %v", tt.sku, co.Foil, tt.foil)
			}
		})
	}
}

// TestResolveNativeTokenPair pins a two-sided token listing SCG never
// publishes a scryfall_id for at all, resolving instead to a real printing
// mtgjson already files under one combined "X // Y" name of its own - not a
// synthetic tokenProducts-derived pairing (magic.MatchNativeTokenPair,
// not MatchTokenPairing) - anchored by the sku's own filing set and number,
// with the datastore's own face order ("Weird // Goblin") differing from
// SCG's own listing order ("Goblin Token} // {Weird Token").
func TestResolveNativeTokenPair(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	p := CatalogProduct{
		SKU: "SGL-MTG-GK1-T01-ENN", Name: "{Copy Token} // {Horror Token}",
		Game: "Magic: The Gathering", Set: "Guild Kit - Guilds of Ravnica",
		Rarity: "Token", ProductType: ProductTypeSingles,
		Finish: "Non-foil", FinishGroup: "Non-foil", Language: "English",
	}
	id, err := resolveProductID(b, GameMagic, p)
	if err != nil {
		t.Fatalf("resolveProductID(%s) = %v", p.SKU, err)
	}
	co, err := b.GetUUID(id)
	if err != nil {
		t.Fatalf("GetUUID(%s) = %v", id, err)
	}
	if co.Identifiers["derivedTokenPair"] == "true" {
		t.Errorf("%s resolved to a synthetic derived pairing (%s), want mtgjson's own native combined printing", p.SKU, id)
	}
	if co.Card.Name != "Copy // Horror" || co.SetCode != "TGK1" || co.Number != "1" {
		t.Errorf("%s resolved to %s #%s [%s], want Copy // Horror #1 [TGK1]", p.SKU, co.Card.Name, co.Number, co.SetCode)
	}
}

// TestResolveTokenPairingBySetNumber pins a two-sided token listing SCG
// never publishes a scryfall_id for, resolving to a synthetic
// tokenProducts-derived pairing (magic.MatchTokenPairingBySetNumber)
// anchored by the sku's own filing set and number for the first face alone
// - the same mechanism cardkingdom's own Mystery Booster/List fallback
// uses, reached here through a sku that names its filing set directly
// rather than bundling two unrelated sets into one sku.
func TestResolveTokenPairingBySetNumber(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	p := CatalogProduct{
		SKU: "SGL-MTG-AFC-T03_AFR_T06-ENN", Name: "{Illusion Token} // {Skeleton Token}",
		Game: "Magic: The Gathering", Set: "Adventures in the Forgotten Realms Commander",
		Rarity: "Token", ProductType: ProductTypeSingles,
		Finish: "Non-foil", FinishGroup: "Non-foil", Language: "English",
	}
	id, err := resolveProductID(b, GameMagic, p)
	if err != nil {
		t.Fatalf("resolveProductID(%s) = %v", p.SKU, err)
	}
	co, err := b.GetUUID(id)
	if err != nil {
		t.Fatalf("GetUUID(%s) = %v", id, err)
	}
	if co.Identifiers["derivedTokenPair"] != "true" {
		t.Errorf("%s resolved to %s (%s), want a derived token pairing", p.SKU, id, co.Card.Name)
	}
	if co.Card.Name != "Illusion // Skeleton" || co.SetCode != "TAFR" {
		t.Errorf("%s resolved to %s [%s], want Illusion // Skeleton [TAFR]", p.SKU, co.Card.Name, co.SetCode)
	}
}

// TestResolveCompositeSkuTokenPairing pins a two-sided token listing whose
// sku names BOTH faces' own filing set and number directly, composited
// together rather than bundled under one shared set the way the
// single-anchor shape above expects (e.g. "LCI-T03_REX_T02" - faceA files
// under LCI, faceB under the embedded REX code; "T01_LCI_T18" anchors
// faceA to the sku's own leading set instead). Each face is anchored
// independently by identity via matcher.MatchInSetNumber and joined
// through the uuid-pair-keyed magic.MatchTokenPairingByUUIDs, sidestepping
// Backend.TokenPairIndex's name-collision-blanking entirely - see
// tokenPairSkuAnchors and resolveProductID's own comment on this shape.
func TestResolveCompositeSkuTokenPairing(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	for _, tt := range []struct {
		desc     string
		sku      string
		name     string
		foil     bool
		wantName string
	}{
		{
			desc:     "faceA anchors to the sku's own leading code, faceB to an embedded one",
			sku:      "SGL-MTG-LCI-T03_REX_T02-ENF",
			name:     "{Gnome Soldier Token} // {Treasure Token} (#002)",
			foil:     true,
			wantName: "Treasure // Gnome Soldier",
		},
		{
			desc:     "an embedded code names faceA, the leading one falls back for faceB",
			sku:      "SGL-MTG-REX-T01_LCI_T18-ENF",
			name:     "{Dinosaur Token} (#001) // {Treasure Token} (#018)",
			foil:     true,
			wantName: "Dinosaur // Treasure",
		},
		{
			desc:     "both faces fuse under the sku's own leading code, no underscore",
			sku:      "SGL-MTG-LTC-T04_LTR_T01-ENN",
			name:     "{Human Token} // {Human Soldier Token} (#001)",
			foil:     false,
			wantName: "Human Soldier // Human",
		},
		{
			desc:     "both faces carry foil, as the collector booster's foil-only sheet",
			sku:      "SGL-MTG-PIP-T22T04-ENF",
			name:     "{Radiation Token} // {Soldier Token} (#004)",
			foil:     true,
			wantName: "Soldier // Radiation",
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			finish, group := "Non-foil", "Non-foil"
			if tt.foil {
				finish, group = "Foil", "Foil"
			}
			p := CatalogProduct{
				SKU: tt.sku, Name: tt.name, Game: "Magic: The Gathering",
				Set: "Promo", Rarity: "Token", ProductType: ProductTypeSingles,
				Finish: finish, FinishGroup: group, Language: "English",
			}
			id, err := resolveProductID(b, GameMagic, p)
			if err != nil {
				t.Fatalf("resolveProductID(%s) = %v", tt.sku, err)
			}
			co, err := b.GetUUID(id)
			if err != nil {
				t.Fatalf("GetUUID(%s) = %v", id, err)
			}
			if co.Identifiers["derivedTokenPair"] != "true" {
				t.Errorf("%s resolved to %s (%s), want a derived token pairing", tt.sku, id, co.Card.Name)
			}
			if co.Card.Name != tt.wantName {
				t.Errorf("%s resolved to %q, want %q", tt.sku, co.Card.Name, tt.wantName)
			}
		})
	}
}

// TestResolveCompositeSkuTokenPairingRefusals pins two ways the same
// composite-sku mechanism above correctly declines rather than guesses:
// a genuine SCG-vs-mtgjson numbering disagreement (one face's own leading
// number names no real printing at all), and a listing that claims a
// finish one of its two real faces was never sold in - tokenPairingFinishOK
// requiring both source faces to agree, not just the derived entity's own
// unioned finish list. See matcher/magic/tokenpairs.go's own comment on
// why the union is deliberately not good enough for this specific check.
func TestResolveCompositeSkuTokenPairingRefusals(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	for _, tt := range []struct {
		desc string
		sku  string
		name string
		foil bool
	}{
		{
			desc: "SCG's own number disagrees with mtgjson's for this face",
			sku:  "SGL-MTG-2X2-T03T15-ENF",
			name: "{Aven Initiate Token} // {Boar Token}",
			foil: true,
		},
		{
			desc: "the listing claims a foil one of its faces was never printed in",
			sku:  "SGL-MTG-CLB-T12T36-ENF",
			name: "{Boar Token} // {Ogre Token}",
			foil: true,
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			finish, group := "Non-foil", "Non-foil"
			if tt.foil {
				finish, group = "Foil", "Foil"
			}
			p := CatalogProduct{
				SKU: tt.sku, Name: tt.name, Game: "Magic: The Gathering",
				Set: "Promo", Rarity: "Token", ProductType: ProductTypeSingles,
				Finish: finish, FinishGroup: group, Language: "English",
			}
			if _, err := resolveProductID(b, GameMagic, p); err == nil {
				t.Errorf("resolveProductID(%s) resolved, want a refusal", tt.sku)
			}
		})
	}
}

// TestResolveDungeonPairings pins AFR's dungeon cards, a shape neither
// face of which is a token: SCG spells its own dungeon-card listings the
// same brace-and-suffix way it spells tokens ("{X Dungeon}" rather than
// "{X Token}"), which the two-sided trigger and cleanFaceName both
// recognize specifically, and which OAFR (Forgotten Realms Oversized
// Cards, a memorabilia sibling of AFR) duplicates the ids of under its
// own uuids - see matcher/magic/tokenpairs.go's idCanonicalKey. The
// foil case (no scryfall_id at all) exercises MatchTokenPairingBySetNumber
// rather than MatchTokenPairing; the third case pins catalogNames' own
// fixup for a real SCG typo ("Lost Mine of THE Phandelver" - the real
// card carries no "the") that would otherwise make this exact pairing
// unreachable regardless of how well the rest of the matching works.
func TestResolveDungeonPairings(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	for _, tt := range []struct {
		desc       string
		sku        string
		name       string
		foil       bool
		scryfallID string
		wantName   string
	}{
		{
			desc:     "dungeon // dungeon, no token on either face",
			sku:      "SGL-MTG-AFR-T20T22-ENN",
			name:     "{Dungeon of the Mad Mage Dungeon} // {Tomb of Annihilation Dungeon}",
			foil:     false,
			wantName: "Dungeon of the Mad Mage // Tomb of Annihilation",
		},
		{
			desc:     "dungeon // token, no scryfall_id (foil)",
			sku:      "SGL-MTG-AFR-T20T12-ENF",
			name:     "{Dungeon of the Mad Mage Dungeon} // {Goblin Token}",
			foil:     true,
			wantName: "Goblin // Dungeon of the Mad Mage",
		},
		{
			desc:     "dungeon // dungeon, SCG's own \"Lost Mine of THE Phandelver\" typo",
			sku:      "SGL-MTG-AFR-T20T21-ENN",
			name:     "{Dungeon of the Mad Mage Dungeon} // {Lost Mine of the Phandelver Dungeon}",
			foil:     false,
			wantName: "Dungeon of the Mad Mage // Lost Mine of Phandelver",
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			finish, group := "Non-foil", "Non-foil"
			if tt.foil {
				finish, group = "Foil", "Foil"
			}
			p := CatalogProduct{
				SKU: tt.sku, Name: tt.name, Game: "Magic: The Gathering",
				Set: "Adventures in the Forgotten Realms", Rarity: "Token", ProductType: ProductTypeSingles,
				Finish: finish, FinishGroup: group, Language: "English",
				ScryfallID: tt.scryfallID,
			}
			id, err := resolveProductID(b, GameMagic, p)
			if err != nil {
				t.Fatalf("resolveProductID(%s) = %v", tt.sku, err)
			}
			co, err := b.GetUUID(id)
			if err != nil {
				t.Fatalf("GetUUID(%s) = %v", id, err)
			}
			if co.Identifiers["derivedTokenPair"] != "true" {
				t.Errorf("%s resolved to %s (%s), want a derived token pairing", tt.sku, id, co.Card.Name)
			}
			if co.Card.Name != tt.wantName || co.SetCode != "TAFR" {
				t.Errorf("%s resolved to %s [%s], want %s [TAFR]", tt.sku, co.Card.Name, co.SetCode, tt.wantName)
			}
			if co.Foil != tt.foil {
				t.Errorf("%s resolved to foil=%v, want %v", tt.sku, co.Foil, tt.foil)
			}
		})
	}
}

// TestResolveTokenPairingBehindScryfallID pins a two-sided listing whose
// scryfall id finds no pairing - the face pairs with several tokens of the
// partner's name, or the id names a face of another number - landing on the
// pairing both sku numbers anchor rather than on the face the id names. An
// emblem sheet takes the same path.
func TestResolveTokenPairingBehindScryfallID(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	for _, tt := range []struct {
		p       CatalogProduct
		want    string
		wantSet string
		wantNum string
	}{
		{
			p: CatalogProduct{
				SKU: "SGL-MTG-HOB-T03T12-ENN", ScryfallID: "0045408d-4ab9-48bf-84aa-c6d827682090",
				Name: "{Goblin Army Token} (#003) // {Treasure Token} (#012)", Set: "The Hobbit",
				Finish: "Non-foil", FinishGroup: "Non-foil", CollectorNumber: "T03",
			},
			want: "Goblin Army // Treasure", wantSet: "THOB", wantNum: "3//12",
		},
		{
			p: CatalogProduct{
				SKU: "SGL-MTG-SNC-T02T13-ENF", ScryfallID: "39bae778-0dee-47d5-a7cd-f2be11b5e79b",
				TCGPlayerID: "269767", Name: "{Angel Token} // {Treasure Token} (#13)",
				Set: "Streets of New Capenna", Finish: "Foil", FinishGroup: "Foil", CollectorNumber: "002",
			},
			want: "Angel // Treasure", wantSet: "TSNC", wantNum: "2//13",
		},
		{
			p: CatalogProduct{
				SKU: "SGL-MTG-TLA-T02_T11-ENN", ScryfallID: "2b3d7795-3fc3-4b78-bdf4-0a79981f1eee",
				Name: "{Copy Token} (#002) // {Soldier Token}", Set: "Avatar: The Last Airbender",
				Finish: "Non-foil", FinishGroup: "Non-foil", CollectorNumber: "T02",
			},
			want: "Copy // Soldier", wantSet: "TTLA", wantNum: "2//11",
		},
		{
			p: CatalogProduct{
				SKU: "SGL-MTG-FRA-T17T18-ENN", ScryfallID: "ce0ece65-ba13-4243-b343-b4da443fceff",
				Name: "{Chandra, Chill of Compliance Emblem} // {Chandra, Torch of Defiance Emblem}",
				Set:  "Reality Fracture", Finish: "Non-foil", FinishGroup: "Non-foil", CollectorNumber: "017",
			},
			want: "Chandra, Chill of Compliance Emblem // Chandra, Torch of Defiance Emblem", wantSet: "TFRA", wantNum: "17//18",
		},
		{
			p: CatalogProduct{
				SKU: "SGL-MTG-PIP-T22T16-ENF", ScryfallID: "0886657d-afb0-4f1f-9af7-960724793077",
				Name: "{Radiation Token} // {Robot Token}", Set: "Fallout Commander",
				Finish: "Foil", FinishGroup: "Foil", CollectorNumber: "T22",
			},
			want: "Robot // Radiation", wantSet: "TPIP", wantNum: "16//22",
		},
	} {
		p := tt.p
		p.Game, p.Rarity, p.ProductType, p.Language = "Magic: The Gathering", "Token", ProductTypeSingles, "English"
		id, err := resolveProduct(b, GameMagic, p)
		if err != nil {
			t.Errorf("resolveProduct(%s) = %v", p.SKU, err)
			continue
		}
		co, err := b.GetUUID(id)
		if err != nil {
			t.Errorf("GetUUID(%s) = %v", id, err)
			continue
		}
		if co.Card.Name != tt.want || co.SetCode != tt.wantSet || co.Card.Number != tt.wantNum {
			t.Errorf("%s resolved to %s #%s [%s], want %s #%s [%s]", p.SKU,
				co.Card.Name, co.Card.Number, co.SetCode, tt.want, tt.wantNum, tt.wantSet)
		}
		if co.Foil != catalogFoil(p) {
			t.Errorf("%s resolved to foil=%v, want %v", p.SKU, co.Foil, catalogFoil(p))
		}
	}
}

// TestRefuseTwoSidedTokenWithoutPrinting pins two-sided listings with no
// printing of their own refused rather than priced as one face: both sku
// numbers anchor a face but no pairing joins them in that finish, or one
// token fills both sides of a sheet sold beside its single. Commander
// 2015's same-face sheet is its single's own product and still lands.
func TestRefuseTwoSidedTokenWithoutPrinting(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	for _, p := range []CatalogProduct{
		{
			SKU: "SGL-MTG-GRN-T4T2-ENN", ScryfallID: "b27dc0bd-ba46-4a5c-9559-7c11eb4ec37b",
			TCGPlayerID: "176795", Name: "{Goblin Token} // {Soldier Token}", Set: "Guilds of Ravnica",
			Finish: "Non-foil", FinishGroup: "Non-foil", CollectorNumber: "T4T2",
		},
		{
			SKU: "SGL-MTG-CLB-T27T17-ENF", ScryfallID: "770b988d-4f31-4746-8c23-4ed8d9a6b393",
			Name: "{Kor Warrior Token} // {Treasure Token}", Set: "Commander Legends: Battle for Baldur's Gate",
			Finish: "Foil", FinishGroup: "Foil", CollectorNumber: "T27",
		},
		{
			SKU: "SGL-MTG-BLB-T03T03-ENN", ScryfallID: "81de52ef-7515-4958-abea-fb8ebdcef93c",
			TCGPlayerID: "561349", Name: "{Rabbit Token} // {Rabbit Token}", Set: "Bloomburrow",
			Finish: "Non-foil", FinishGroup: "Non-foil", CollectorNumber: "T03T03",
		},
	} {
		p.Game, p.Rarity, p.ProductType, p.Language = "Magic: The Gathering", "Token", ProductTypeSingles, "English"
		id, err := resolveProduct(b, GameMagic, p)
		if !errors.Is(err, matcher.ErrUnsupported) {
			t.Errorf("resolveProduct(%s) = %q, %v, want ErrUnsupported", p.SKU, id, err)
		}
	}

	p := CatalogProduct{
		SKU: "SGL-MTG-C15-T9T9-ENN", ScryfallID: "e290b7f1-1598-4581-96b1-f57419ec408e",
		TCGPlayerID: "108187", Name: "{Dragon Token} // {Dragon Token}", Game: "Magic: The Gathering",
		Set: "Commander 2015", Rarity: "Token", Finish: "Non-foil", FinishGroup: "Non-foil",
		Language: "English", CollectorNumber: "T9T9", ProductType: ProductTypeSingles,
	}
	id, err := resolveProduct(b, GameMagic, p)
	if err != nil {
		t.Fatalf("resolveProduct(%s) = %v", p.SKU, err)
	}
	co, err := b.GetUUID(id)
	if err != nil {
		t.Fatalf("GetUUID(%s) = %v", id, err)
	}
	if co.Card.Name != "Dragon" || co.SetCode != "TC15" || co.Card.Number != "9" {
		t.Errorf("%s resolved to %s #%s [%s], want Dragon #9 [TC15]", p.SKU, co.Card.Name, co.Card.Number, co.SetCode)
	}
}

// TestResolveRippleFoilByFaceOrder pins SCG's ripple foils of a pairing
// rippled on either face onto the ripple of the face each names first.
func TestResolveRippleFoilByFaceOrder(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	for _, tt := range []struct {
		sku        string
		name       string
		number     string
		scryfallID string
		tcgID      string
	}{
		{"SGL-MTG-M3C3-T01T05-ENF", "{Eldrazi Token} // {Spirit Token} (Colorless)", "001", "209a3cfb-2c5a-4a9f-87f8-f9f6e290a88b", "555175"},
		{"SGL-MTG-M3C3-T05T01-ENF", "{Spirit Token} (Colorless) // {Eldrazi Token}", "005", "3df8b9f6-f500-4bd5-b53e-c457c6cf0052", "555172"},
	} {
		p := CatalogProduct{
			SKU: tt.sku, Name: tt.name, Game: "Magic: The Gathering",
			Set: "Modern Horizons 3 Commander", Rarity: "Token", ProductType: ProductTypeSingles,
			Finish: "Ripple Foil", FinishGroup: "Alt Foil", Language: "English",
			CollectorNumber: tt.number, ScryfallID: tt.scryfallID,
		}
		id, err := resolveProductID(b, GameMagic, p)
		want := b.ConvertID(matcher.IDSpaceTCGplayer, tt.tcgID)
		if err != nil || id != want {
			t.Errorf("resolveProductID(%s) = %q, %v, want %s", tt.sku, id, err, want)
		}
	}
}
