package cardkingdom

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mtgban/go-cardkingdom"
	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
)

var PriceListTest = `
[
    {
      "id": 320768,
      "sku": "PTLE-0305",
      "scryfall_id": null,
      "url": "mtg/promotional/enlightened-tutor-commanders-bundle-promo",
      "name": "Enlightened Tutor",
      "variation": "Commander's Bundle Promo",
      "edition": "Promotional",
      "is_foil": "false"
    },
    {
      "id": 312764,
      "sku": "PLG21-001-JP",
      "scryfall_id": "2c0edd02-181e-4077-9829-1c1ed5035eeb",
      "url": "mtg/promotional/orb-of-dragonkind-001-love-your-lgs-2021-japanese",
      "name": "Orb of Dragonkind",
      "variation": "001 - Love Your LGS 2021 - Japanese",
      "edition": "Promotional",
      "is_foil": "false"
    },
    {
      "id": 312765,
      "sku": "PLG21-002-JP",
      "scryfall_id": "bc9c39d1-1e10-4cd3-a4b1-b6eb7c1a0b65",
      "url": "mtg/promotional/orb-of-dragonkind-002-love-your-lgs-2021-japanese",
      "name": "Orb of Dragonkind",
      "variation": "002 - Love Your LGS 2021 - Japanese",
      "edition": "Promotional",
      "is_foil": "false"
    },
    {
      "id": 312766,
      "sku": "PLG21-003-JP",
      "scryfall_id": "4a5ae275-5983-45c2-85fc-e87747b2198b",
      "url": "mtg/promotional/orb-of-dragonkind-003-love-your-lgs-2021-japanese",
      "name": "Orb of Dragonkind",
      "variation": "003 - Love Your LGS 2021 - Japanese",
      "edition": "Promotional",
      "is_foil": "false"
    },
    {
      "id": 126222,
      "sku": "3ED-107-DE",
      "scryfall_id": "0c59579a-326b-4f82-ac33-1f4912db367b",
      "url": "mtg/promotional/drudge-skeletons-german-misprint",
      "name": "Drudge Skeletons",
      "variation": "German Misprint",
      "edition": "Promotional",
      "is_foil": "false"
    },
    {
      "id": 336574,
      "sku": "PW26-0019",
      "scryfall_id": "dceabd88-d8e0-4e19-a625-e8c5b1a2a33a",
      "url": "mtg/promotional/solemn-simulacrum-magic-presents-promo-non-foil",
      "name": "Solemn Simulacrum",
      "variation": "Magic Presents Promo Non-Foil",
      "edition": "Promotional",
      "is_foil": "false"
    },
    {
      "id": 336575,
      "sku": "FPW26-0019",
      "scryfall_id": "dceabd88-d8e0-4e19-a625-e8c5b1a2a33a",
      "url": "mtg/promotional/solemn-simulacrum-magic-presents-promo-foil",
      "name": "Solemn Simulacrum",
      "variation": "Magic Presents Promo Foil",
      "edition": "Promotional",
      "is_foil": "true"
    }
]
`

var priceListResults = []string{
	"3b00adaa-962a-5316-9b9d-e12e0284f87f_n",
	"18441809-3027-5c19-b373-a85a5629aba1_n",
	"2b1f73ca-a54d-5735-9404-16b397ca88a3_n",
	"12c30aa1-9fcd-542b-a0e8-6d0897c50b76_n",
	"e192bff2-ab8a-5daa-a657-ccf199ac30a8_n",
	"1554d6ae-839b-5de1-ba12-88d2c66f28c3_n",
	"1554d6ae-839b-5de1-ba12-88d2c66f28c3_f",
}

func TestPreprocess(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	var products []cardkingdom.Product
	err := json.NewDecoder(strings.NewReader(PriceListTest)).Decode(&products)
	if err != nil {
		t.Errorf("FAIL: cannot umarshal products: %s", err)
		return
	}

	for i, product := range products {
		test := product
		idx := i
		t.Run(fmt.Sprint(test.Name), func(t *testing.T) {
			t.Parallel()

			theCard, err := Preprocess(b, test)
			if err != nil {
				t.Errorf("FAIL: unxpected Preprocess error: %s", err)
				return
			}

			cardID, err := b.Match(theCard)
			if err != nil {
				t.Errorf("FAIL: unxpected Match error: %s", err)
				return
			}

			if cardID != priceListResults[idx] {
				co, _ := b.GetUUID(cardID)
				t.Errorf("FAIL %s: Expected '%s' got '%s' (%s)", test.Name, priceListResults[idx], cardID, co)
				return
			}
			t.Log("PASS:", product.Name)
		})
	}
}

// TestPreprocessListPromo pins CK's trailing P on a List sku: the promo copy
// reaches its own P-prefixed PLST row, and stays on the plain row where PLST
// holds no promo row for it.
func TestPreprocessListPromo(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct {
		desc    string
		product cardkingdom.Product
		number  string
	}{
		{
			desc: "a Game Day copy reaches its own PLST row",
			product: cardkingdom.Product{
				SKU:       "MBFZ-050P",
				Name:      "Stasis Snare",
				Variation: "Game Day Promo",
				Edition:   "Mystery Booster/The List",
			},
			number: "PBFZ-50",
		},
		{
			desc: "a promo copy PLST files no row for stays on the plain one",
			product: cardkingdom.Product{
				SKU:       "MHOU-083P",
				Name:      "Abrade",
				Variation: "Game Day Promo",
				Edition:   "Mystery Booster/The List",
			},
			number: "HOU-83",
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			theCard, err := Preprocess(b, tt.product)
			if err != nil {
				t.Fatal(err)
			}
			cardID, err := b.Match(theCard)
			if err != nil {
				t.Fatal(err)
			}
			co, err := b.GetUUID(cardID)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != "PLST" || co.Number != tt.number {
				t.Errorf("%s landed on %s #%s, want PLST #%s", tt.product.SKU, co.SetCode, co.Number, tt.number)
			}
		})
	}
}

// TestPreprocessPromoPackWithoutStampedSet pins a promo pack of a set whose
// stamped P-set is not published yet: it must stay with its own set's promo
// pack printing, never an older set's pack nor the plain main-set copy.
func TestPreprocessPromoPackWithoutStampedSet(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	product := cardkingdom.Product{
		SKU:       "FRA-0176P",
		Name:      "Deserted Beach",
		Variation: "Promo Pack - FRA",
		Edition:   "Promo Pack",
	}
	if !setCodeExists(b, "FRA") {
		t.Skip("datastore carries no FRA")
	}
	theCard, err := Preprocess(b, product)
	if err != nil {
		t.Fatal(err)
	}
	cardID, err := b.Match(theCard)
	if err != nil {
		if !errors.Is(err, matcher.ErrUnsupported) {
			t.Errorf("%s: %v, want a skip", product.SKU, err)
		}
		return
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		t.Fatal(err)
	}
	if co.SetCode != "FRA" && co.SetCode != "PFRA" {
		t.Errorf("%s landed on %s #%s, want FRA or PFRA", product.SKU, co.SetCode, co.Number)
	}
	if !co.HasPromoType(magic.PromoTypePromoPack) {
		t.Errorf("%s landed on %s #%s, which is not a promo pack printing", product.SKU, co.SetCode, co.Number)
	}
}

// TestPreprocessTokens pins that a token sku code the datastore does not
// carry reaches the filing set once its treatment wrapping is stripped.
func TestPreprocessTokens(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct {
		desc    string
		product cardkingdom.Product
		name    string
		setCode string
	}{
		{
			// The surge-foil wrapping is one the older per-treatment
			// strips never knew, so only the wrapping loop reaches it.
			desc: "a surge-foil-wrapped token code reaches the filing set",
			product: cardkingdom.Product{
				SKU:     "SFTWHO-0034",
				Name:    "Alien Token",
				Edition: "Doctor Who",
				IsFoil:  true,
			},
			name:    "Alien Token",
			setCode: "TWHO",
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			theCard, err := Preprocess(b, tt.product)
			if err != nil {
				t.Fatalf("Preprocess(%v) = %v", tt.product, err)
			}
			if theCard.Name != tt.name {
				t.Errorf("Preprocess name = %q, want %q", theCard.Name, tt.name)
			}
			cardID, err := b.Match(theCard)
			if err != nil {
				t.Fatalf("Match(%v) = %v", theCard, err)
			}
			co, err := b.GetUUID(cardID)
			if err != nil {
				t.Fatalf("GetUUID(%s) = %v", cardID, err)
			}
			if co.SetCode != tt.setCode {
				t.Errorf("Match(%v) = %s (%v), want a %s printing", theCard, cardID, co, tt.setCode)
			}
		})
	}
}

// TestPreprocessTokenPairing pins CK's own two-sided token wording resolving
// to the combined entity matcher/magic/tokenpairs.go derives for the same
// physical pairing, anchored by CK's own scryfall_id rather than guessed from
// the name alone. Commander 2018 carries the Angel/Cat pairing under the same
// scryfall_id CK ships for it.
func TestPreprocessTokenPairing(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	theCard, err := Preprocess(b, cardkingdom.Product{
		SKU:        "TC18-003",
		ScryfallID: "6ac609aa-49d1-4330-b718-a90b0560da52",
		Name:       "Angel Token - Cat Token",
		Edition:    "Commander 2018",
	})
	if err != nil {
		t.Fatalf("Preprocess: %v", err)
	}
	cardID, err := b.Match(theCard)
	if err != nil {
		t.Fatalf("Match(%v) = %v", theCard, err)
	}
	const want = "1729f21d-82b0-562d-b5dc-ddab2db5d772_n"
	if cardID != want {
		co, _ := b.GetUUID(cardID)
		t.Errorf("Match(%v) = %s (%v), want the derived Angel // Cat pairing", theCard, cardID, co)
	}
}

// TestPreprocessTokenPairingParenthetical pins normalizeTokenFace stripping
// an artist parenthetical and the " Token" suffix regardless of which order
// CK's own wording puts them in - "X Token (Artist)" needs the parenthetical
// gone before the suffix trim can ever find it at the end of the string.
func TestPreprocessTokenPairingParenthetical(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	theCard, err := Preprocess(b, cardkingdom.Product{
		SKU:        "TPCA-002",
		ScryfallID: "b71177f3-a7cb-4d38-b8c7-daa5b8266a19",
		Name:       "Eldrazi Spawn Token (Briclot) - Eldrazi Token (Proce)",
		Edition:    "Planechase Anthology",
	})
	if err != nil {
		t.Fatalf("Preprocess: %v", err)
	}
	cardID, err := b.Match(theCard)
	if err != nil {
		t.Fatalf("Match(%v) = %v", theCard, err)
	}
	const want = "b3c5b550-44af-59e4-babb-5bf622a5914a_n"
	if cardID != want {
		co, _ := b.GetUUID(cardID)
		t.Errorf("Match(%v) = %s (%v), want the derived Eldrazi // Eldrazi Spawn pairing", theCard, cardID, co)
	}
}

// TestPreprocessTokenPairingSecondHalfAnchored pins matchTokenPairing
// recognizing CK's scryfall_id anchoring the SECOND half of its own listing
// name rather than the first - "Cat Token - Cat Warrior Token" carries CK's
// id against the Cat Warrior face, so the Cat half is the partner to look
// up, not the other way the naming order would otherwise suggest.
func TestPreprocessTokenPairingSecondHalfAnchored(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	theCard, err := Preprocess(b, cardkingdom.Product{
		SKU:        "TC17-001",
		ScryfallID: "29c4e4f2-0040-4490-b357-660d729ad9cc",
		Name:       "Cat Token - Cat Warrior Token",
		Edition:    "Commander 2017",
	})
	if err != nil {
		t.Fatalf("Preprocess: %v", err)
	}
	cardID, err := b.Match(theCard)
	if err != nil {
		t.Fatalf("Match(%v) = %v", theCard, err)
	}
	const want = "8eb8dc6d-0fe3-594e-91ad-92ffc189e4a9_n"
	if cardID != want {
		co, _ := b.GetUUID(cardID)
		t.Errorf("Match(%v) = %s (%v), want the derived Cat // Cat Warrior pairing", theCard, cardID, co)
	}
}

// TestPreprocessTokenPairingBySetNumber pins matchTokenPairingBySetNumber:
// a "Mystery Booster/The List" listing that bundles two independently
// numbered token-sheet entries into one CK sku never carries a scryfall_id
// (no vendor sells that exact ad-hoc pairing as one product), so the first
// face is anchored by its own sku-derived set and number instead.
func TestPreprocessTokenPairingBySetNumber(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	theCard, err := Preprocess(b, cardkingdom.Product{
		SKU:     "MTMKC-0012",
		Name:    "Kobolds of Kher Keep Token // Soldier Token",
		Edition: "Mystery Booster/The List",
	})
	if err != nil {
		t.Fatalf("Preprocess: %v", err)
	}
	cardID, err := b.Match(theCard)
	if err != nil {
		t.Fatalf("Match(%v) = %v", theCard, err)
	}
	const want = "f22a0867-a8fe-502c-ab7d-b41fb57fc3e9_n"
	if cardID != want {
		co, _ := b.GetUUID(cardID)
		t.Errorf("Match(%v) = %s (%v), want the derived Soldier // Kobolds of Kher Keep Token pairing", theCard, cardID, co)
	}
}

// TestPreprocessSurgeFoilStarredDuplicate pins the skuFixupTable entries
// redirecting these Warhammer 40,000 surge-foil skus to the ★-suffixed
// duplicate number the token set actually catalogues as the foil printing -
// the bare number these skus name is filed nonfoil-only - and the sheet
// being anchored there rather than at the scryfall id's nonfoil face.
func TestPreprocessSurgeFoilStarredDuplicate(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct {
		sku        string
		scryfallID string
		name       string
		want       string
	}{
		// The Astartes Warrior on its back, T40K 12, is filed nonfoil
		// only, so no pairing of the two is sold in foil
		{"SFT40K-015", "b19d2866-87e7-40ab-9684-0593caeb223e", "Plaguebearer of Nurgle Token // Astartes Warrior Token", ""},
		{"SFT40K-016", "bc938f2e-2d6e-4afd-9a88-34eeaf0b51e3", "Spawn Token // Plaguebearer of Nurgle Token", "57472526-d8d2-554f-8e42-c7c7b36d7de1_f"},
	} {
		t.Run(tt.sku, func(t *testing.T) {
			theCard, err := Preprocess(b, cardkingdom.Product{
				SKU:        tt.sku,
				ScryfallID: tt.scryfallID,
				Name:       tt.name,
				Edition:    "Warhammer 40,000",
				IsFoil:     true,
			})
			if tt.want == "" {
				if !errors.Is(err, matcher.ErrUnsupported) {
					t.Fatalf("Preprocess = %v, %v, want ErrUnsupported", theCard, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Preprocess: %v", err)
			}
			cardID, err := b.Match(theCard)
			if err != nil {
				t.Fatalf("Match(%v) = %v", theCard, err)
			}
			if cardID != tt.want {
				co, _ := b.GetUUID(cardID)
				t.Errorf("Match(%v) = %s (%v), want the pairing of the ★-suffixed foil printings", theCard, cardID, co)
			}
		})
	}
}

// TestPreprocessTokenSurgeFoil pins a surge-foil sku to the token of its own
// number, beside the plain Treasure at 26, and refuses a number the Star Trek
// token sheet does not hold.
func TestPreprocessTokenSurgeFoil(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	product := func(number string) cardkingdom.Product {
		return cardkingdom.Product{
			SKU:       "SFTTRK-" + number,
			Name:      "Treasure Token",
			Variation: number + " - Surge Foil",
			Edition:   "Star Trek",
			IsFoil:    true,
		}
	}

	theCard, err := Preprocess(b, product("0039"))
	if err != nil {
		t.Fatal(err)
	}
	cardID, err := b.Match(theCard)
	if err != nil {
		t.Fatalf("Match(%v) = %v", theCard, err)
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		t.Fatal(err)
	}
	if co.SetCode != "TTRK" || co.Number != "39" || !co.Foil {
		t.Errorf("Match(%v) = %v, want the foil TTRK 39", theCard, co)
	}

	theCard, err = Preprocess(b, product("0040"))
	if !errors.Is(err, matcher.ErrCardWrongVariant) {
		t.Errorf("Preprocess = %v, %v, want ErrCardWrongVariant", theCard, err)
	}
}

// TestPreprocessTokenPairingTreated pins the treated sheets CK sells beside
// a plain pairing: the two ripple-foil Eldrazi // Spirit, told apart by the
// face named first, and a surge-foil Final Fantasy pairing.
func TestPreprocessTokenPairingTreated(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct {
		sku        string
		scryfallID string
		name       string
		variation  string
		edition    string
		tcgID      string
	}{
		{"RFTM3C-0001", "209a3cfb-2c5a-4a9f-87f8-f9f6e290a88b", "Eldrazi Token // Spirit Token", "0001 // 0005 - Ripple Foil", "Modern Horizons 3 Commander Decks", "555175"},
		{"RFTM3C-0005", "3df8b9f6-f500-4bd5-b53e-c457c6cf0052", "Spirit Token // Eldrazi Token", "0005 // 0001 - Ripple Foil", "Modern Horizons 3 Commander Decks", "555172"},
		{"SFTFIC-0002", "c459f2ec-2aa3-44f6-999f-b1467dd4e27c", "Soldier Token // Rebel Token", "0002 // 0007 - Surge Foil", "Final Fantasy Commander Decks", "637423"},
	} {
		t.Run(tt.sku, func(t *testing.T) {
			theCard, err := Preprocess(b, cardkingdom.Product{
				SKU:        tt.sku,
				ScryfallID: tt.scryfallID,
				Name:       tt.name,
				Variation:  tt.variation,
				Edition:    tt.edition,
				IsFoil:     true,
			})
			if err != nil {
				t.Fatalf("Preprocess: %v", err)
			}
			cardID, err := b.Match(theCard)
			if err != nil {
				t.Fatalf("Match(%v) = %v", theCard, err)
			}
			want := b.ConvertID(matcher.IDSpaceTCGplayer, tt.tcgID)
			if cardID != want {
				co, _ := b.GetUUID(cardID)
				t.Errorf("Match(%v) = %s (%s), want %s, TCGplayer's %s", theCard, cardID, co.Name, want, tt.tcgID)
			}
		})
	}
}

// TestPreprocessTokenSheetPairs pins the two-sided sheets that reach the
// printing carrying both faces: an emblem backed by a token, named in a
// parenthetical or in the variation; mtgjson's own double-faced token named
// by the scryfall id; and The List's own copy of a face, anchored in PLST.
func TestPreprocessTokenSheetPairs(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct {
		desc    string
		product cardkingdom.Product
		want    string
	}{
		{
			desc: "an emblem in a parenthetical",
			product: cardkingdom.Product{
				SKU:        "TC14-035",
				ScryfallID: "4c29f6a1-42a5-433f-9c09-c160b096f8e1",
				Name:       "Emblem (Nixilis) - Zombie (Black) Token",
				Edition:    "Commander 2014",
			},
			want: "b7c1cfb6-550e-5d4f-a7fc-88a41cced5d5_n",
		},
		{
			desc: "an emblem in the variation",
			product: cardkingdom.Product{
				SKU:        "TMD1-004",
				ScryfallID: "8360fc12-57c0-4701-8e19-0878ed5abb4f",
				Name:       "Emblem - Soldier Token",
				Edition:    "Modern Event Deck",
				Variation:  "Elspeth, Knight-Errant",
			},
			want: "abc55646-c4b7-5786-a695-9ed06a31f543_n",
		},
		{
			desc: "a double-faced token the id names",
			product: cardkingdom.Product{
				SKU:        "F17-010",
				ScryfallID: "05934d59-7e98-4fff-8ccb-70cd1a61c6fd",
				Name:       "Vampire Token - Treasure Token",
				Edition:    "Promotional",
				Variation:  "FNM Foil",
				IsFoil:     true,
			},
			want: "942f48a1-c4aa-5d19-9c4f-3fcce06d77f8_f",
		},
		{
			desc: "The List's own copy of the face",
			product: cardkingdom.Product{
				SKU:       "MTC18-022",
				Name:      "Horror Token // Inkling Token",
				Edition:   "Mystery Booster/The List",
				Variation: "022 // 004",
			},
			want: "46e091d8-5c18-5a6a-962d-75fad308ea66_n",
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			theCard, err := Preprocess(b, tt.product)
			if err != nil {
				t.Fatalf("Preprocess(%v) = %v", tt.product, err)
			}
			cardID, err := b.Match(theCard)
			if err != nil {
				t.Fatalf("Match(%v) = %v", theCard, err)
			}
			if cardID != tt.want {
				co, _ := b.GetUUID(cardID)
				t.Errorf("Match(%v) = %s (%v), want %s", theCard, cardID, co, tt.want)
			}
		})
	}
}

// TestPreprocessTokenSheetRefused pins that a two-sided sheet the datastore
// pairs no printing for is refused rather than priced as one of its faces.
func TestPreprocessTokenSheetRefused(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct {
		desc    string
		product cardkingdom.Product
	}{
		{
			desc: "a face paired with other partners only",
			product: cardkingdom.Product{
				SKU:        "TC15-016",
				ScryfallID: "bf6cf1cf-3efa-409f-84ec-783621566000",
				Name:       "Saproling Token - Snake Token",
				Edition:    "Commander 2015",
				Variation:  "Green/Blue",
			},
		},
		{
			desc: "a face paired with nothing",
			product: cardkingdom.Product{
				SKU:        "TGK2-001",
				ScryfallID: "a813c741-d0d4-48cd-9bbf-8a04a544ce8e",
				Name:       "Bird Token - Sphinx Token",
				Edition:    "Ravnica Allegiance: Guild Kits",
			},
		},
		{
			desc: "a foil sheet paired only with a nonfoil face",
			product: cardkingdom.Product{
				SKU:        "SFT40K-015",
				ScryfallID: "b19d2866-87e7-40ab-9684-0593caeb223e",
				Name:       "Plaguebearer of Nurgle Token // Astartes Warrior Token",
				Edition:    "Universes Beyond: Warhammer 40,000",
				Variation:  "Surge Foil",
				IsFoil:     true,
			},
		},
		{
			desc: "a foil row on a double-faced token sold nonfoil only",
			product: cardkingdom.Product{
				SKU:        "TGK1-001",
				ScryfallID: "a020dc47-3747-4123-9954-f0e87a858b8c",
				Name:       "Copy Token - Horror Token",
				Edition:    "Guilds of Ravnica: Guild Kits",
				IsFoil:     true,
			},
		},
		{
			desc: "a List sheet with no pairing",
			product: cardkingdom.Product{
				SKU:        "MTAFR-001",
				ScryfallID: "323dd323-2ca2-4c85-9ef6-34341cd40d96",
				Name:       "Angel Token // Spirit Token",
				Edition:    "Mystery Booster/The List",
				Variation:  "001 // 1341",
			},
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			theCard, err := Preprocess(b, tt.product)
			if !errors.Is(err, matcher.ErrUnsupported) {
				t.Errorf("Preprocess(%v) = %v, %v, want %v", tt.product, theCard, err, matcher.ErrUnsupported)
			}
		})
	}
}

// TestPreprocessTokenSheetWithoutTokenWord pins the sheets whose name never
// says Token and whose set code carries a treatment ahead of the T: each
// reaches its pairing, or is refused, and is never priced as one face.
func TestPreprocessTokenSheetWithoutTokenWord(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct {
		desc    string
		product cardkingdom.Product
		want    string
	}{
		{
			desc: "an emblem backed by an emblem",
			product: cardkingdom.Product{
				SKU:        "SFTFRA-0017",
				ScryfallID: "ce0ece65-ba13-4243-b343-b4da443fceff",
				Name:       "Chandra, Chill of Compliance Emblem // Chandra, Torch of Defiance Emblem",
				Edition:    "Reality Fracture",
				IsFoil:     true,
			},
			want: "3b7fe803-ba5a-580a-b282-d327457332c1_f",
		},
		{
			desc: "a dungeon backed by a dungeon",
			product: cardkingdom.Product{
				SKU:        "MTAFR-020",
				ScryfallID: "6f509dbe-6ec7-4438-ab36-e20be46c9922",
				Name:       "Dungeon of the Mad Mage // Tomb of Annihilation",
				Edition:    "Mystery Booster/The List",
			},
			want: "a3776053-a614-5c21-81f0-b6ed2d719c5c_n",
		},
		{
			desc: "faces whose names say neither word",
			product: cardkingdom.Product{
				SKU:        "SFTAFR-022",
				ScryfallID: "70b284bd-7a8f-4b60-8238-f746bdc5b236",
				Name:       "Tomb of Annihilation // The Atropal",
				Edition:    "Adventures in the Forgotten Realms",
				IsFoil:     true,
			},
			want: "117e7d0f-7e06-58e0-a168-ef8b8f9c0b7b_f",
		},
		{
			desc: "an emblem and a dungeon paired nowhere",
			product: cardkingdom.Product{
				SKU:        "SFTAFR-020",
				ScryfallID: "6f509dbe-6ec7-4438-ab36-e20be46c9922",
				Name:       "Dungeon of the Mad Mage // Mordenkainen Emblem",
				Edition:    "Adventures in the Forgotten Realms",
				IsFoil:     true,
			},
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			theCard, err := Preprocess(b, tt.product)
			if tt.want == "" {
				if !errors.Is(err, matcher.ErrUnsupported) {
					t.Fatalf("Preprocess(%v) = %v, %v, want ErrUnsupported", tt.product, theCard, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Preprocess(%v) = %v", tt.product, err)
			}
			cardID, err := b.Match(theCard)
			if err != nil {
				t.Fatalf("Match(%v) = %v", theCard, err)
			}
			if cardID != tt.want {
				co, _ := b.GetUUID(cardID)
				t.Errorf("Match(%v) = %s (%v), want %s", theCard, cardID, co, tt.want)
			}
		})
	}
}

// TestPreprocessSplitCardKeepsItsSet checks that a split card of a T-coded
// set lands in the set its sku names when its scryfall id names another's.
func TestPreprocessSplitCardKeepsItsSet(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	theCard, err := Preprocess(b, cardkingdom.Product{
		SKU:        "TSR-161",
		ScryfallID: "96fd8d8e-8f2a-4240-bcb7-18f73fd47bd5", // PLC 113
		Name:       "Dead // Gone",
		Edition:    "Time Spiral Remastered",
	})
	if err != nil {
		t.Fatal(err)
	}
	cardID, err := b.Match(theCard)
	if err != nil {
		t.Fatalf("Match(%v) = %v", theCard, err)
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		t.Fatal(err)
	}
	if co.SetCode != "TSR" || co.Number != "161" {
		t.Errorf("Match(%v) = %v, want TSR 161", theCard, co)
	}
}

// TestPreprocessSplitCardNamingAToken checks that a split card with one half
// named like a token is not read as a token sheet.
func TestPreprocessSplitCardNamingAToken(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct {
		product cardkingdom.Product
		number  string
	}{
		{cardkingdom.Product{
			SKU:        "MDGM-128",
			ScryfallID: "e23faf50-64e5-4989-96ba-1048c7e5ef23",
			Name:       "Flesh // Blood",
			Edition:    "Mystery Booster/The List",
		}, "DGM-128"},
		{cardkingdom.Product{
			SKU:        "MAPC-131",
			ScryfallID: "0b642120-9d56-448d-b969-588ebb735ea2",
			Name:       "Night // Day",
			Edition:    "Mystery Booster/The List",
		}, "APC-131"},
		{cardkingdom.Product{
			SKU:        "MAPC-129",
			ScryfallID: "d1280bdf-c718-4fd2-8504-5dac3a7b5f9f",
			Name:       "Illusion // Reality",
			Edition:    "Mystery Booster/The List",
		}, "APC-129"},
	} {
		t.Run(tt.product.SKU, func(t *testing.T) {
			theCard, err := Preprocess(b, tt.product)
			if err != nil {
				t.Fatal(err)
			}
			cardID, err := b.Match(theCard)
			if err != nil {
				t.Fatalf("Match(%v) = %v", theCard, err)
			}
			co, err := b.GetUUID(cardID)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != "PLST" || co.Number != tt.number {
				t.Errorf("Match(%v) = %v, want PLST %s", theCard, co, tt.number)
			}
		})
	}
}

// TestPreprocessTokenCrossesSets checks that a double-faced token is taken
// from the set its scryfall id names when its sku spells another.
func TestPreprocessTokenCrossesSets(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct {
		product cardkingdom.Product
		set     string
		number  string
	}{
		{cardkingdom.Product{
			SKU:        "TGRN-004",
			ScryfallID: "64f4dc68-060b-4c63-8f43-00f53c52a251",
			Name:       "Goblin Token - Soldier Token",
			Edition:    "Guilds of Ravnica: Guild Kits",
			Variation:  "RW",
		}, "TGK1", "4"},
		{cardkingdom.Product{
			SKU:        "PXLN-011",
			ScryfallID: "21f5880d-6272-4ba8-bdf8-f9a7e54a3336",
			Name:       "Dinosaur Token - Treasure Token",
			Edition:    "Promotional",
			Variation:  "FNM Foil",
			IsFoil:     true,
		}, "F17", "11"},
	} {
		t.Run(tt.product.SKU, func(t *testing.T) {
			theCard, err := Preprocess(b, tt.product)
			if err != nil {
				t.Fatal(err)
			}
			cardID, err := b.Match(theCard)
			if err != nil {
				t.Fatalf("Match(%v) = %v", theCard, err)
			}
			co, err := b.GetUUID(cardID)
			if err != nil {
				t.Fatal(err)
			}
			if co.SetCode != tt.set || co.Number != tt.number {
				t.Errorf("Match(%v) = %v, want %s %s", theCard, co, tt.set, tt.number)
			}
		})
	}
}

// TestPreprocessEmblems pins the three shapes CK spells an emblem in, each
// against the uuid the datastore files at the address the sku names: the
// planeswalker left in the variation, the planeswalker abbreviated into a
// parenthetical, and the Mythic Edition
// numbering that diverges from mtgjson's so only the name can carry the row.
func TestPreprocessEmblems(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct {
		desc    string
		product cardkingdom.Product
		name    string
		uuid    string
	}{
		{
			desc: "the planeswalker rides in the variation",
			product: cardkingdom.Product{
				SKU:       "TDKA-003",
				Name:      "Emblem",
				Edition:   "Dark Ascension",
				Variation: "Sorin, Lord of Innistrad",
			},
			name: "Sorin, Lord of Innistrad Emblem",
			uuid: "1d0792f5-6ed6-5385-9a96-87b472909d1c_n",
		},
		{
			desc: "a parenthetical short name against the full one",
			product: cardkingdom.Product{
				SKU:     "TAKH-025",
				Name:    "Emblem (Gideon)",
				Edition: "Amonkhet",
			},
			name: "Gideon of the Trials Emblem",
			uuid: "84f5dfde-13b4-5244-9a34-938d9e470857_n",
		},
		{
			// CK numbers this G6 printing 006A, so the number cannot
			// reach it and the respelled name has to.
			desc: "a number the set does not carry",
			product: cardkingdom.Product{
				SKU:       "TMED-006A",
				Name:      "Emblem",
				Edition:   "Masterpiece Series: Mythic Edition",
				Variation: "Ral",
			},
			name: "Ral, Izzet Viceroy Emblem",
			uuid: "2bcf14e3-ff8f-58b7-acbd-9f96dd49ee6d_n",
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			theCard, err := Preprocess(b, tt.product)
			if err != nil {
				t.Fatalf("Preprocess(%v) = %v", tt.product, err)
			}
			if theCard.Name != tt.name {
				t.Errorf("Preprocess name = %q, want %q", theCard.Name, tt.name)
			}
			cardID, err := b.Match(theCard)
			if err != nil {
				t.Fatalf("Match(%v) = %v", theCard, err)
			}
			if cardID != tt.uuid {
				co, _ := b.GetUUID(cardID)
				t.Errorf("Match(%v) = %s (%v), want %s", theCard, cardID, co, tt.uuid)
			}
		})
	}
}

// TestPreprocessSplitCard pins that a T-prefixed set code keeps split cards
// out of the double-faced token split, which would rename them after their
// first face and lose the row.
func TestPreprocessSplitCard(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	theCard, err := Preprocess(b, cardkingdom.Product{
		SKU:     "TSR-186",
		Name:    "Rough // Tumble",
		Edition: "Time Spiral Remastered",
	})
	if err != nil {
		t.Fatalf("Preprocess: %v", err)
	}
	if theCard.Name != "Rough // Tumble" {
		t.Errorf("Preprocess name = %q, want the whole split card", theCard.Name)
	}
	cardID, err := b.Match(theCard)
	if err != nil {
		t.Fatalf("Match(%v) = %v", theCard, err)
	}
	const want = "609b3e64-4e46-595c-a99d-bcbb04691d4f_n"
	if cardID != want {
		co, _ := b.GetUUID(cardID)
		t.Errorf("Match(%v) = %s (%v), want the Time Spiral Remastered split card", theCard, cardID, co)
	}
}

// TestPreprocessTexturedFoilSplitCard pins the "TF" textured-foil prefix
// being unwrapped before token-sheet status is decided: the wrapped code
// "TFOTP" still starts with the token prefix "T", and without the unwrap a
// split card's textured foil reads as a two-faced token sheet and loses its
// second name entirely.
func TestPreprocessTexturedFoilSplitCard(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	theCard, err := Preprocess(b, cardkingdom.Product{
		SKU:        "TFOTP-0075",
		ScryfallID: "301f6df1-1b97-4a63-8043-8b97147b200b",
		Name:       "Crime // Punishment",
		Variation:  "0075 - Textured Foil",
		Edition:    "Outlaws of Thunder Junction Breaking News",
		IsFoil:     true,
	})
	if err != nil {
		t.Fatalf("Preprocess: %v", err)
	}
	if theCard.Name != "Crime // Punishment" {
		t.Errorf("Preprocess name = %q, want the whole split card", theCard.Name)
	}
	cardID, err := b.Match(theCard)
	if err != nil {
		t.Fatalf("Match(%v) = %v", theCard, err)
	}
	const want = "94f58721-0540-530a-a179-bb7240b5b2e3_f"
	if cardID != want {
		co, _ := b.GetUUID(cardID)
		t.Errorf("Match(%v) = %s (%v), want the OTP textured foil printing", theCard, cardID, co)
	}
}

// TestMatchPrereleaseSKU pins matchPrereleaseSKU rescuing a PREL sku Match
// denies as unsupported: CK titles Force of Nature "Prerelease Foil" but the
// row it sells is the Release promo, which the prerelease tag on the
// request refuses. A non-PREL sku, or a PREL sku whose id resolves to a
// printing that is not a Release promo, must still refuse.
func TestMatchPrereleaseSKU(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	t.Run("a PREL sku rescues to its Release promo", func(t *testing.T) {
		cardID, err := matchPrereleaseSKU(b, "PREL-005", "4638a30d-48e9-42cb-bf5f-001b4259391c", true)
		if err != nil {
			t.Fatalf("matchPrereleaseSKU: %v", err)
		}
		const want = "1e5da536-89b0-5682-8ac2-c48ccd4853e6_f"
		if cardID != want {
			co, _ := b.GetUUID(cardID)
			t.Errorf("matchPrereleaseSKU = %s (%v), want the P9ED release promo", cardID, co)
		}
	})
	t.Run("a non-PREL sku is refused", func(t *testing.T) {
		_, err := matchPrereleaseSKU(b, "PLST-005", "4638a30d-48e9-42cb-bf5f-001b4259391c", true)
		if !errors.Is(err, matcher.ErrUnsupported) {
			t.Errorf("matchPrereleaseSKU = %v, want ErrUnsupported", err)
		}
	})
	t.Run("a PREL sku whose id is not a Release promo is refused", func(t *testing.T) {
		_, err := matchPrereleaseSKU(b, "PREL-999", "72449552-aa2c-4ae3-846f-df523c5e6078", false)
		if !errors.Is(err, matcher.ErrUnsupported) {
			t.Errorf("matchPrereleaseSKU = %v, want ErrUnsupported", err)
		}
	})
}

func TestPreprocessTokenFoilRefused(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct {
		desc    string
		product cardkingdom.Product
	}{
		{
			// The sheet holds one nonfoil emblem, so the foil row would
			// be served as the price of the plain one
			desc: "a foil-wrapped code whose sheet was never sold foil",
			product: cardkingdom.Product{
				SKU:     "FTNEO-019",
				Name:    "Tezzeret, Betrayer of Flesh Emblem",
				Edition: "Kamigawa: Neon Dynasty",
				IsFoil:  true,
			},
		},
		{
			desc: "the same for a surge-foil wrapping",
			product: cardkingdom.Product{
				SKU:     "SFT40K-011",
				Name:    "Arco-Flagellant Token // Soldier Token",
				Edition: "Warhammer 40,000",
				IsFoil:  true,
			},
		},
		{
			// No real card is named Astartes Warrior, so the sheet files
			// the token without the suffix the row spells it with
			desc: "a token the datastore files without a Token suffix",
			product: cardkingdom.Product{
				SKU:     "SFT40K-012",
				Name:    "Astartes Warrior Token // Spawn Token",
				Edition: "Warhammer 40,000",
				IsFoil:  true,
			},
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			theCard, err := Preprocess(b, tt.product)
			if !errors.Is(err, matcher.ErrUnsupported) {
				t.Errorf("Preprocess(%v) = %v, %v, want ErrUnsupported", tt.product, theCard, err)
			}
		})
	}
}

func TestUnindexedTokenSheet(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct {
		sku  string
		want bool
	}{
		// The Jumpstart sheets the datastore has no set for
		{"TJMP-001", true},
		{"TJ22-014", true},
		{"FTJMP-001", true},
		// A sheet it does carry, so a failure there is worth hearing
		{"TNCC-021", false},
		{"THOU-004", false},
		{"FTAER-001", false},
		// A foil card of an existing set is not a token sheet
		{"FTRK-0090", false},
		{"SFTRK-0498", false},
		// Not a sheet at all
		{"JMP-001", false},
		{"PLST-TAFR-1", false},
		{"CMB1-042", false},
		{"nosku", false},
	} {
		t.Run(tt.sku, func(t *testing.T) {
			if got := unindexedTokenSheet(b, tt.sku); got != tt.want {
				t.Errorf("unindexedTokenSheet(%q) = %v, want %v", tt.sku, got, tt.want)
			}
		})
	}
}
