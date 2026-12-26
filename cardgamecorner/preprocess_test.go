package cardgamecorner

import (
	"cmp"
	"errors"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// The older sets' reprints are told apart in the variants table by the
// store's own image name, and the store's "(Version N)" tag names none of
// them. These pin that the tag steps aside there and nowhere else.
func TestInternalPreprocessVersionTag(t *testing.T) {
	tests := []struct {
		desc      string
		name      string
		edition   string
		variation string
		extra     string
		want      string
	}{
		{
			desc:      "version tag yields to the image name",
			name:      "Abbey Matron",
			edition:   "Homelands",
			variation: "Version 1",
			extra:     "OR003",
			want:      "OR003",
		},
		{
			desc:      "the other art reaches its own image name",
			name:      "Abbey Matron",
			edition:   "Homelands",
			variation: "Version 2",
			extra:     "AbbeyMatron",
			want:      "AbbeyMatron",
		},
		{
			desc:      "an empty variation still reaches the image name",
			name:      "Aesthir Glider",
			edition:   "Alliances",
			variation: "",
			extra:     "AZ002",
			want:      "AZ002",
		},
		{
			desc:      "a variation that names something keeps it",
			name:      "Aesthir Glider",
			edition:   "Alliances",
			variation: "Foreign White Border",
			extra:     "AZ002",
			want:      "Foreign White Border",
		},
		{
			desc:      "the tag survives where no table keys on the image",
			name:      "Agent of Treachery",
			edition:   "Core Set 2020 Promos",
			variation: "Version 1",
			extra:     "M20001",
			want:      "Version 1",
		},
	}

	b := &matcher.Backend{}
	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			_, _, got := internalPreprocess(b, tt.name, tt.edition, tt.variation, tt.extra)
			if got != tt.want {
				t.Errorf("variation = %q, want %q", got, tt.want)
			}
		})
	}
}

// Card Game Corner's generic "Promo" shelf sells this card under two different
// physical listings and never tags either one with the "(V.N)" suffix its
// own DCI Promo shelf puts on the same listing, leaving the matcher a bare
// name shared by half a dozen printings - it lands on the Secret Lair Promo
// pair every time. The image name is the only place either listing still
// says which one it is.
func TestInternalPreprocessUginPromoShelf(t *testing.T) {
	tests := []struct {
		desc          string
		extra         string
		wantEdition   string
		wantVariation string
	}{
		{
			desc:          "the MagicFest 2025 foil, shared with the DCI Promo (V.2) listing",
			extra:         "ugin-the-spirit-dragon-v2_823824",
			wantEdition:   "MagicFest 2025",
			wantVariation: "6",
		},
		{
			desc:          "the Ugin's Fate nonfoil, named in Italian with no version at all",
			extra:         "ugin-lo-spirito-drago_271991",
			wantEdition:   "Ugin's Fate",
			wantVariation: "1",
		},
		{
			desc:          "no image to read leaves the shelf as ambiguous as it arrived",
			extra:         "noimage",
			wantEdition:   "Promo",
			wantVariation: "",
		},
	}

	b := &matcher.Backend{}
	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			_, gotEdition, gotVariation := internalPreprocess(b, "Ugin, the Spirit Dragon", "Promo", "", tt.extra)
			if gotEdition != tt.wantEdition || gotVariation != tt.wantVariation {
				t.Errorf("internalPreprocess() = edition %q, variation %q, want %q, %q",
					gotEdition, gotVariation, tt.wantEdition, tt.wantVariation)
			}
		})
	}
}

// The WAR Japanese shelf tags its Prerelease promos "(Version 2)", and every
// other listing there is the booster printing.
func TestInternalPreprocessWarJapanese(t *testing.T) {
	tests := []struct {
		variation     string
		extra         string
		wantEdition   string
		wantVariation string
	}{
		{"Version 2", "jaya-venerated-firemage-version-2_373440", "War of the Spark Promos", "Japanese Prerelease"},
		{"Version 1", "WAR135b", "War of the Spark", "Japanese"},
	}

	b := &matcher.Backend{}
	for _, tt := range tests {
		t.Run(tt.variation, func(t *testing.T) {
			_, gotEdition, gotVariation := internalPreprocess(b, "Jaya, Venerated Firemage", warSparkJapaneseEdition, tt.variation, tt.extra)
			if gotEdition != tt.wantEdition || gotVariation != tt.wantVariation {
				t.Errorf("internalPreprocess() = edition %q, variation %q, want %q, %q",
					gotEdition, gotVariation, tt.wantEdition, tt.wantVariation)
			}
		})
	}
}

// The Ravnica guildgates are told apart by the number in their image name,
// and the tag steps aside only where a number is actually there to read.
func TestNamesTheArt(t *testing.T) {
	tests := []struct {
		desc    string
		edition string
		extra   string
		want    bool
	}{
		{
			desc:    "a numbered image says which art",
			edition: "Guilds of Ravnica",
			extra:   "GRN243",
			want:    true,
		},
		{
			desc:    "a slug in the same edition says nothing",
			edition: "Guilds of Ravnica",
			extra:   "guilds-of-ravnica-boros-guildgate-260044",
			want:    false,
		},
		{
			desc:    "the older sets are keyed on the image itself",
			edition: "Homelands",
			extra:   "AbbeyMatron",
			want:    true,
		},
		{
			desc:    "everywhere else the wording is what speaks",
			edition: "Core Set 2020 Promos",
			extra:   "M20001",
			want:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			got := namesTheArt(tt.edition, tt.extra)
			if got != tt.want {
				t.Errorf("namesTheArt(%q, %q) = %v, want %v",
					tt.edition, tt.extra, got, tt.want)
			}
		})
	}
}

// The image name carries the English card name for the listings whose own
// name field does not, along with the art index when it has one.
func TestImageName(t *testing.T) {
	tests := []struct {
		desc          string
		extra         string
		edition       string
		wantName      string
		wantVariation string
	}{
		{
			desc:     "the id comes off the end",
			extra:    "basal-sliver_695839",
			edition:  "Secret Lair Drop Series",
			wantName: "basal sliver",
		},
		{
			desc:     "so does a hexadecimal one",
			extra:    "ember-island-production_0f79a7fc",
			edition:  "Avatar: The Last Airbender",
			wantName: "ember island production",
		},
		{
			desc:     "the edition comes off the front",
			extra:    "the-brothers-war-curate-683384",
			edition:  "The Brothers' War",
			wantName: "curate",
		},
		{
			desc:          "the art index is kept as the variation",
			extra:         "the-brothers-war-island-v3-683345",
			edition:       "The Brothers' War",
			wantName:      "island",
			wantVariation: "V.3",
		},
		{
			desc:    "a collector number names no card",
			extra:   "GRN243",
			edition: "Guilds of Ravnica",
		},
		{
			desc:    "neither does an image with no id",
			extra:   "catToken",
			edition: "Scars of Mirrodin",
		},
	}

	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			name, variation := imageName(tt.extra, tt.edition)
			if name != tt.wantName || variation != tt.wantVariation {
				t.Errorf("imageName(%q, %q) = %q, %q, want %q, %q",
					tt.extra, tt.edition, name, variation,
					tt.wantName, tt.wantVariation)
			}
		})
	}
}

// TestImageProductID pins the guards the image-carried id is resolved
// under, on rows copied verbatim from the datastore: same-name collapse,
// cross-set image reuse, a Phyrexian-language hit let through, a same-set jpn
// twin resolving to the English printing, a basic land told apart by its id,
// and a listing that may not take another card's image.
func TestImageProductID(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)

	t.Run("the id picks the treatment an ambiguous wording could not", func(t *testing.T) {
		got := imageProductID(b, "Dominaria United", "/x/ertai-resurrected_672617.jpg", "Ertai Resurrected", "Dominaria United", "", false)
		if got == "" {
			t.Fatal("imageProductID returned no id, want DMU 298")
		}
		co, err := b.GetUUID(got)
		if err != nil || co.SetCode != "DMU" || co.Number != "298" {
			t.Errorf("imageProductID resolved to %v, want DMU 298", co)
		}
	})

	t.Run("a bare numeric image name carries the id too", func(t *testing.T) {
		got := imageProductID(b, "The Lord of the Rings: Tales of Middle-earth: Extras", "/prodotti/magic_the_gathering/717774.jpeg",
			"Faramir, Field Commander", "The Lord of the Rings: Tales of Middle-earth", "", false)
		if got == "" {
			t.Fatal("imageProductID returned no id, want LTR 303")
		}
		co, err := b.GetUUID(got)
		if err != nil || co.SetCode != "LTR" || co.Number != "303" {
			t.Errorf("imageProductID resolved to %v, want LTR 303", co)
		}
	})

	t.Run("the Scryfall digits in the image name pick the treatment", func(t *testing.T) {
		const name = "Aang, at the Crossroads // Aang, Destined Savior"
		for image, number := range map[string]string{
			"/prodotti/1/tla/aang-at-the-crossroads--aang-destined-savior_fea89ca0.jpg": "203",
			"/prodotti/1/tla/aang-at-the-crossroads--aang-destined-savior_d7f35cd9.jpg": "346",
			"/prodotti/1/tla/aang-at-the-crossroads--aang-destined-savior_ea886239.jpg": "304",
		} {
			got := imageProductID(b, "Avatar: The Last Airbender", image, name, "Avatar: The Last Airbender", "", false)
			co, err := b.GetUUID(got)
			if err != nil || co.SetCode != "TLA" || co.Number != number {
				t.Errorf("%s resolved to %v, want TLA %s", image, co, number)
			}
		}
	})

	t.Run("a whole Scryfall id names the printing", func(t *testing.T) {
		got := imageProductID(b, "Ikoria: Lair of Behemoths", "/prodotti/1/IKO2/9c348494-f60c-4bd1-9077-bff24f2e634b.jpg",
			"Forest", "Ikoria: Lair of Behemoths", "V.1", false)
		co, err := b.GetUUID(got)
		if err != nil || co.Identifiers["scryfallId"] != "9c348494-f60c-4bd1-9077-bff24f2e634b" {
			t.Errorf("imageProductID resolved to %v, want the printing that Scryfall id names", co)
		}
	})

	t.Run("a Scryfall id naming another card is refused", func(t *testing.T) {
		got := imageProductID(b, "Avatar: The Last Airbender", "/prodotti/1/tla/aang-at-the-crossroads--aang-destined-savior_d7f35cd9.jpg",
			"Zuko, Conflicted", "Avatar: The Last Airbender", "", false)
		if got != "" {
			co, _ := b.GetUUID(got)
			t.Errorf("imageProductID = %v, want \"\" - the id names Aang", co)
		}
	})

	t.Run("an image in the wording set's promo set is accepted", func(t *testing.T) {
		got := imageProductID(b, "Adventures in the Forgotten Realms: Promos",
			"/prodotti/1/pafr/a-adventures-in-the-forgotten-realms-promos-treasure-vault-v3-574677.jpg",
			"Treasure Vault", "Adventures in the Forgotten Realms", "Bundle", true)
		co, err := b.GetUUID(got)
		if err != nil || co.SetCode != "PAFR" || co.Number != "261a" {
			t.Errorf("imageProductID resolved to %v, want PAFR 261a", co)
		}
	})

	t.Run("a cross-set id is refused, deferring to the wording", func(t *testing.T) {
		got := imageProductID(b, "Secret Lair Drop Series", "/x/ertai-resurrected_672617.jpg", "Ertai Resurrected", "Secret Lair Drop Series", "", false)
		if got != "" {
			co, _ := b.GetUUID(got)
			t.Errorf("imageProductID = %v, want \"\" - the id names DMU 298, not a Secret Lair printing", co)
		}
	})

	t.Run("a promo shelf naming no set takes the id's printing", func(t *testing.T) {
		for _, tt := range []struct{ shelf, image, name, want string }{
			{"Promo", "/prodotti/singles/magic/pmf/lightning-bolt-v1_367404.jpg", "Lightning Bolt", "PF19 1"},
			{"MagicFest Promos", "/prodotti/singles/magic/pmf/swords-to-plowshares-v1_755366.jpg", "Swords to Plowshares", "SLP 20"},
			{"Marvel's Spider-Man Promos", "/prodotti/1/pw25/mary-jane-watson_a513b54a.jpg", "Mary Jane Watson", "PW25 11"},
			{"Star Trek", "/prodotti/1/trk/storied-veteran-v2_918830.jpg", "Storied Veteran", "TRK 439"},
		} {
			got := imageProductID(b, tt.shelf, tt.image, tt.name, tt.shelf, "", false)
			co, err := b.GetUUID(got)
			if err != nil || co.SetCode+" "+co.Number != tt.want {
				t.Errorf("imageProductID(%s) resolved to %v, want %s", tt.shelf, co, tt.want)
			}
		}
	})

	t.Run("an Italian shelf takes an id naming the Italian printing", func(t *testing.T) {
		got := imageProductID(b, "Rinascimento", "/prodotti/singles/magic/ri/urzas-mine_19398.jpg", "Urza's Mine", "Rinascimento", "053", false)
		co, err := b.GetUUID(got)
		if err != nil || co.SetCode != "RIN" || co.Number != "178" {
			t.Errorf("imageProductID resolved to %v, want RIN 178", co)
		}
	})

	t.Run("a serialized hit lands on its plain twin unless the wording says so", func(t *testing.T) {
		image := "/prodotti/singles/magic/xmh3/emrakul-the-world-anew-v4_774085.jpg"
		got := imageProductID(b, "Modern Horizons 3: Extras", image, "Emrakul, the World Anew", "Modern Horizons 3: Extras", "V.1", false)
		co, err := b.GetUUID(got)
		if err != nil || co.SetCode != "MH3" || co.Number != "381" {
			t.Errorf("imageProductID resolved to %v, want MH3 381", co)
		}

		got = imageProductID(b, "Modern Horizons 3: Extras", image, "Emrakul, the World Anew", "Modern Horizons 3: Extras", "Serial Numbered", false)
		co, err = b.GetUUID(got)
		if err != nil || co.SetCode != "MH3" || co.Number != "381z" {
			t.Errorf("imageProductID resolved to %v, want MH3 381z", co)
		}
	})

	t.Run("a Promos shelf with no stated variation takes the id's printing", func(t *testing.T) {
		got := imageProductID(b, "Wilds of Eldraine: Promos", "/prodotti/1/pwoe/horned-loch-whale_730621.jpg",
			"Horned Loch-Whale // Lagoon Breach", "Wilds of Eldraine", "", false)
		co, err := b.GetUUID(got)
		if err != nil || co.SetCode != "PWOE" || co.Number != "53s" {
			t.Errorf("imageProductID resolved to %v, want PWOE 53s", co)
		}
	})

	t.Run("a Phyrexian-language hit is accepted for an English listing", func(t *testing.T) {
		got := imageProductID(b, "Phyrexia: All Will Be One: Extras",
			"/x/phyrexia-all-will-be-one-extras-jace-the-perfected-mind-v5-692910.jpg",
			"Jace, the Perfected Mind", "Phyrexia: All Will Be One: Extras", "V.5", true)
		if got == "" {
			t.Fatal("imageProductID returned no id, want ONE 429")
		}
		co, err := b.GetUUID(got)
		if err != nil || co.SetCode != "ONE" || co.Number != "429" || co.Language != "Phyrexian" {
			t.Errorf("imageProductID resolved to %v, want ONE 429 Phyrexian", co)
		}
	})

	t.Run("a same-set jpn twin resolves to the English printing", func(t *testing.T) {
		got := imageProductID(b, "Secret Lair Drop Series", "/x/the-royal-scions_791211.jpg", "The Royal Scions", "Secret Lair Drop Series", "", false)
		if got == "" {
			t.Fatal("imageProductID returned no id, want SLD 1600")
		}
		co, err := b.GetUUID(got)
		if err != nil || co.SetCode != "SLD" || co.Number != "1600" || co.Language != "English" {
			t.Errorf("imageProductID resolved to %v, want SLD 1600 English", co)
		}
	})

	t.Run("a basic land is told apart by its image id", func(t *testing.T) {
		got := imageProductID(b, "Phyrexia: All Will Be One", "/x/phyrexia-all-will-be-one-plains-v2-689730.jpg", "Plains", "Phyrexia: All Will Be One", "V.2", false)
		co, err := b.GetUUID(got)
		if err != nil || co.Identifiers["mcmId"] != "689730" {
			t.Errorf("imageProductID resolved to %v, want the printing Cardmarket 689730 names", co)
		}
	})

	t.Run("a basic land does not take a same-set sibling's image", func(t *testing.T) {
		got := imageProductID(b, "Kaldheim", "/x/kaldheim-snow-covered-plains-530262.jpg", "Plains", "Kaldheim", "", false)
		if got != "" {
			co, _ := b.GetUUID(got)
			t.Errorf("imageProductID = %v, want \"\" - the id names Snow-Covered Plains", co)
		}
	})

	t.Run("a failed wording does not take another card's image", func(t *testing.T) {
		got := imageProductID(b, "Dominaria United", "/x/wastescape-battlemage_772110.jpg", "Wastes", "Dominaria United", "", false)
		if got != "" {
			co, _ := b.GetUUID(got)
			t.Errorf("imageProductID = %v, want \"\" - the id names Wastescape Battlemage", co)
		}
	})
}

// A name holding an apostrophe sometimes arrives quoted the way a database
// quotes it.
func TestUnquote(t *testing.T) {
	tests := []struct {
		desc string
		name string
		want string
	}{
		{
			desc: "the quoting comes off",
			name: "'Skyseer''s Chariot (V.1)'",
			want: "Skyseer's Chariot (V.1)",
		},
		{
			desc: "a plain name is left alone",
			name: "Skyseer's Chariot",
			want: "Skyseer's Chariot",
		},
		{
			desc: "so is a name that only starts with one",
			name: "'Ol' Buzzbark",
			want: "'Ol' Buzzbark",
		},
	}

	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			got := unquote(tt.name)
			if got != tt.want {
				t.Errorf("unquote(%q) = %q, want %q", tt.name, got, tt.want)
			}
		})
	}
}

// A basic land's image names its set code, of 2 to 4 characters, then its
// number. Anything else yields no number.
func TestBasicImageNumber(t *testing.T) {
	for extra, want := range map[string]string{
		"LO299":   "299",
		"BFZ250":  "250",
		"SVSC078": "78",
		"ELD402":  "",
		"817906":  "",
		"571283":  "",
		"10E123":  "123",
		"C13345":  "345",
		"noimage": "",
	} {
		got := basicImageNumber(extra)
		if got != want {
			t.Errorf("basicImageNumber(%q) = %q, want %q", extra, got, want)
		}
	}
}

// A basic land's image is sometimes another SKU's picture, so the number its
// SKU spells wins where the two differ, and is left alone where they agree or
// the SKU names none.
func TestBasicSKUNumber(t *testing.T) {
	tests := []struct {
		name, edition, variation, extra, sku, want string
	}{
		{"Island", "Invasion", "335", "IV335", "IV337", "337"},
		{"Plains", "Lorwyn", "283", "LO283", "LO282", "282"},
		{"Plains", "Battle for Zendikar", "250", "BFZ250", "BFZ250", "250"},
		{"Plains", "Battle for Zendikar", "250", "BFZ250", "noimage", "250"},
		{"Plains", "Battle for Zendikar", "Version 1", "BFZ250", "BFZ251", "Version 1"},
		{"Plains", "Battle for Zendikar", "", "noimage", "BFZ251", ""},
		{"Lightning Bolt", "Invasion", "335", "IV335", "IV337", "335"},
		{"Plains", "Foreign Black Border", "293", "FBB293", "FBB294", "293"},
		{"Swamp", "Collector's Edition", "295", "CED295", "CED296", "295"},
		{"Plains", "Modern Horizons 3", "V.2", "noimage", "MH30310", "310"},
	}

	for _, tt := range tests {
		got := basicSKUNumber(tt.name, tt.edition, tt.variation, tt.extra, tt.sku)
		if got != tt.want {
			t.Errorf("basicSKUNumber(%q, %q, %q, %q, %q) = %q, want %q", tt.name, tt.edition, tt.variation, tt.extra, tt.sku, got, tt.want)
		}
	}
}

// A basic the store tags only by its own version index is placed by the number
// its SKU spells, then the one its image names, and only where the landed card
// carries that number. Editions whose SKUs count in the store's own order skip
// the SKU.
func TestMatchBasicByImage(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	tests := []struct {
		desc    string
		image   string
		sku     string
		edition string
		want    string
	}{
		{"the image number places the land", "/prodotti/1/1050/BFZ250.jpg", "", "", "BFZ 250"},
		{"a number the land was never printed with is refused", "/prodotti/1/1050/BFZ300.jpg", "", "", ""},
		{"an image naming no number is refused", "/prodotti/1/1050/noimage.jpg", "", "", ""},
		{"the SKU number places the land when the image names none", "/prodotti/1/1050/noimage.jpg", "BFZ250", "", "BFZ 250"},
		{"the SKU number places the land over a wrong image number", "/prodotti/1/1050/BFZ300.jpg", "BFZ0250", "", "BFZ 250"},
		{"a SKU number the land was never printed with is refused", "/prodotti/1/1050/noimage.jpg", "BFZ300", "", ""},
		{"a store-order edition skips the SKU number", "/prodotti/1/1050/noimage.jpg", "FBB293", "Foreign Black Border", ""},
		{"a promo run's SKU places the land in the run's set", "/prodotti/1/1113/p2018PRWK10.jpg", "p2018PRWK10", "Promo", "PRWK A10"},
		{"a promo run's SKU index is its collector number", "/prodotti/1/1113/p2017GIFT01.jpg", "p2017GIFT01", "Promo", "G17 1"},
		{"a promo run's SKU naming another land is refused", "/prodotti/1/1113/p2017GIFT02.jpg", "p2017GIFT02", "Promo", ""},
	}

	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			input := matcher.InputCard{Name: "Plains", Edition: cmp.Or(tt.edition, "Battle for Zendikar"), Variation: "Version 1"}
			id, found := matchBasicByImage(b, &storeCard{Extra: tt.image, SKU: tt.sku}, input)
			if tt.want == "" {
				if found {
					co, _ := b.GetUUID(id)
					t.Errorf("matchBasicByImage() = %v, want no match", co)
				}
				return
			}
			co, err := b.GetUUID(id)
			if !found || err != nil || co.SetCode+" "+co.Number != tt.want {
				t.Errorf("matchBasicByImage() = %v, want %s", co, tt.want)
			}
		})
	}
}

// A Holiday Release or Secret Lair Promo SKU counts the store's own index, so
// the number the listing states names the printing over its version tag. On a
// promo shelf the image of the base or boosterfun card does not outrank the
// promo the listing is.
func TestNumberedSKUPrefix(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct {
		name, edition, number, sku, want, extra, finish string
	}{
		{"Goldberry, River-Daughter (V.1)", "The Lord of The Rings: Tales of Middle-earth Holiday Release", "503", "LTRH0503A", "LTR 503", "", ""},
		{"Innkeeper's Talent", "DCI Promo", "45", "SLP0040", "SLP 45", "", ""},
		{"Sawhorn Nemesis", "Commander: Modern Horizons 3: Extras", "60", "XM3C0060", "M3C 60", "", ""},
		{"Sanctifier of Souls (Version 2)", "Promo", "", "p2016EMNINTRO01", "PEMN 39", "/prodotti/singles/magic/promo/sanctifier-of-souls-version-2_290940.jpg", "Foil"},
		{"Tyrant of Valakut (Version 2)", "Promo", "", "p2016OGWINTRO04", "POGW 119", "/prodotti/singles/magic/promo/tyrant-of-valakut-version-2_287192.jpg", "Foil"},
		{"Nephalia Moondrakes (V.2)", "Promo", "", "p2016SOIINTRO02", "PSOI 75", "/prodotti/singles/magic/promo/nephalia-moondrakes-v2_288888.jpg", "Foil"},
		{"Boltwing Marauder (Version 2)", "Dragons Of Tarkir: Promos", "", "p2015DTKINTRO02", "PDTK 214", "/prodotti/singles/magic/pdtk/boltwing-marauder_282108.jpg", "Foil"},
		{"Sanctifier of Souls (Pre-Release Promo)", "Promo", "", "p2016EMN039", "PEMN 39s", "/prodotti/singles/magic/promo/sanctifier-of-souls-pre-release-promo_291257.jpg", "Foil"},
		{"Hixus, Prison Warden (Version 2)", "Promo", "", "p2015ORIINTRO01", "PORI 19", "/prodotti/singles/magic/promo/hixus-prison-warden-version-2_283794.jpg", "Foil"},
		{"Ass Whuppin'", "Promo", "", "p2004REL01", "PUNH 117★", "/prodotti/singles/magic/rel/ass-whuppin_17729.jpg", "Foil"},
		{"Defiant Strike (V.3)", "Mystical Archive", "3", "STA0003ETCH", "STA 3 etched", "/prodotti/1/sta/mystical-archive-defiant-strike-v3-559252.jpg", "Foil"},
		{"Horned Loch-Whale // Lagoon Breach", "Wilds of Eldraine: Promos", "53", "PWOE0053V1", "PWOE 53s", "/prodotti/singles/magic/pwoe/horned-loch-whale-lagoon-breach-v1_730621.jpg", "Foil"},
		{"Caves of Chaos Adventurer", "Commander Legends: Battle for Baldur's Gate: Promos", "167", "PCLB0167", "PCLB 167p", "/prodotti/1/pclb/commander-legends-battle-for-baldurs-gate-promos-caves-of-chaos-adventurer-662171.jpg", ""},
		{"Horned Loch-Whale // Lagoon Breach", "Wilds of Eldraine: Promos", "53", "PWOE0053", "PWOE 53p", "/prodotti/1/pwoe/horned-loch-whale-lagoon-breach_729941.jpg", "Foil"},
		{"Lasyd Prowler", "Tarkir: Dragonstorm Promos", "149", "PTDM0149", "PTDM 149p", "/prodotti/1/ptdm/lasyd-prowler_818657.jpg", ""},
	} {
		card := storeCard{Name: tt.name, Edition: tt.edition, Number: tt.number, SKU: tt.sku, Extra: tt.extra, Variants: []storeVariant{{Foil: cmp.Or(tt.finish, "Non Foil"), Language: "EN"}}}
		input, err := preprocess(b, &card, 0)
		if err != nil {
			t.Fatal(err)
		}
		id, err := b.Match(input)
		if err != nil {
			t.Fatal(err)
		}
		co, err := b.GetUUID(id)
		if err != nil {
			t.Fatal(err)
		}
		got := co.SetCode + " " + co.Number
		if co.Etched {
			got += " etched"
		}
		if got != tt.want {
			t.Errorf("%s (%s) = %v, want %s", tt.name, tt.sku, got, tt.want)
		}
	}
}

// The Revised EU editions hold every language a border was printed in, told
// apart by the copy's own.
func TestRevisedEULanguages(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct{ edition, language, want string }{
		{"Revised EU FBB", "IT", "FBB"},
		{"Revised EU FBB", "FR", "FBBFR"},
		{"Revised EU FWB", "IT", "FWB"},
		{"Revised EU FWB", "DE", "FWBDE"},
	} {
		card := storeCard{Name: "Volcanic Island", Edition: tt.edition, Variants: []storeVariant{{Foil: "Non Foil", Language: tt.language}}}
		input, err := preprocess(b, &card, 0)
		if err != nil {
			t.Fatal(err)
		}
		id, err := b.Match(input)
		if err != nil {
			t.Fatal(err)
		}
		co, err := b.GetUUID(id)
		if err != nil || co.SetCode != tt.want {
			t.Errorf("%s in %s = %v, want %s", tt.edition, tt.language, co, tt.want)
		}
	}
}

// A card the store's version tag cannot place is retried with the number the
// listing states, and answered only where the landed printing carries it.
func TestMatchByListedNumber(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	tests := []struct {
		desc    string
		name    string
		edition string
		number  string
		sku     string
		wantSet string
		wantNum string
	}{
		{"a number settles the version tag", "Ransom Note (V.2)", "Commander: Murders at Karlov Manor", "46", "", "MKC", "46"},
		{"a The List number is the tail of its own", "Rout (V.1)", "The List", "34", "", "PLST", "INV-34"},
		{"a number the card was never printed with is refused", "Ransom Note (V.2)", "Commander: Murders at Karlov Manor", "999", "", "", ""},
		{"a listing stating no number is refused", "Ransom Note (V.2)", "Commander: Murders at Karlov Manor", "", "", "", ""},
		{"the SKU's number settles a wrong one", "Vivien Reid (Pre-Release Promo)", "Promo", "0", "p2018M19208", "PM19", "208s"},
		{"a Secret Lair deck sells The List's printing", "Rhys the Redeemed", "Secret Lair Commander Deck: From Cute to Brute", "237", "SLCFCB0237", "PLST", "SHM-237"},
		{"and only one a deck holds", "Rhys the Redeemed", "Secret Lair Commander Deck: From Cute to Brute", "999", "SLCFCB0999", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			card := storeCard{Name: tt.name, Edition: tt.edition, Number: tt.number, SKU: tt.sku, Variants: []storeVariant{{Foil: "Non Foil", Language: "EN"}}}
			input, err := preprocess(b, &card, 0)
			if err != nil {
				t.Fatal(err)
			}
			retry := *input

			id, found := matchByListedNumber(b, &card, retry)
			if tt.wantSet == "" {
				if found {
					co, _ := b.GetUUID(id)
					t.Errorf("matchByListedNumber() = %v, want no match", co)
				}
				return
			}
			co, err := b.GetUUID(id)
			if !found || err != nil || co.SetCode != tt.wantSet || co.Number != tt.wantNum {
				t.Errorf("matchByListedNumber() = %v, want %s %s", co, tt.wantSet, tt.wantNum)
			}
		})
	}
}

// A foil listing that landed on the nonfoil printing of a card the set also
// prints as a foil-only star twin is answered with the twin.
func TestFoilStarTwin(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct {
		name    string
		edition string
		wantNum string
	}{
		{"Professional Face-Breaker", "Commander: Modern Horizons 3", "216★"},
		{"Hourglass of the Lost", "Commander: Modern Horizons 3", "92"},
	} {
		input := matcher.InputCard{Name: tt.name, Edition: tt.edition, Foil: true}
		id, err := b.Match(&input)
		if err != nil {
			t.Fatal(err)
		}
		co, err := b.GetUUID(foilStarTwin(b, id))
		if err != nil || co.Number != tt.wantNum {
			t.Errorf("foilStarTwin(%s) = %v, want %s", tt.name, co, tt.wantNum)
		}
	}
}

// A two-sided token lands on the pairing the datastore derives for it, never
// on one of its faces, and is unsupported where no face anchors a pairing.
func TestTokenPair(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tt := range []struct {
		desc    string
		card    storeCard
		foil    bool
		wantSet string
		wantNum string
	}{
		{"both numbers stated", storeCard{Name: "Goat Token (W 0/1) // Construct Token (A 1/1)", Edition: "Commander: The Brothers' War: Extras", Number: "T 3/8", SetCode: "BRC"}, false, "TBRC", "3//8"},
		{"the second face cut short", storeCard{Name: "Cat Warrior Token (G 2/2) // Elemental Token (G */", Edition: "Commander 2018", Number: "T 15/16", SetCode: "c18"}, false, "TC18", "15//16"},
		{"a single slash", storeCard{Name: "Angel Token (W 4/4) / Cat Token (W 2/2)", Edition: "Commander 2018", Number: "T 03/05", SetCode: "c18"}, false, "TC18", "3//5"},
		{"the first number wrong, the second face anchors", storeCard{Name: "Knight Token (WU 2/2) // Assassin Token (B 1/1 Dea", Edition: "Commander: March of the Machine: Extras", Number: "T 10/17", SetCode: "moc"}, false, "TMOM", "10//17"},
		{"a shelf named by its set code alone", storeCard{Name: "Dog Token (W 1/1) // Cat Token (G 1/1)", Edition: "Secret Lair Commander Deck: Raining Cats and Dogs", Number: "1516", SetCode: "sld"}, true, "SLD", "1516//1517"},
		{"a partner cut past its name", storeCard{Name: "Warrior Token (W 1/1) // Elspeth, Sun's Champion E", Edition: "Commander: March of the Machine: Extras", Number: "T 10/43", SetCode: "moc"}, false, "", ""},
		{"a foil native card printed only nonfoil", storeCard{Name: "Copy Token // Horror Token", Edition: "Guilds of Ravnica: Guild Kits", Number: "T 1/2", SetCode: "gk1"}, true, "", ""},
		{"a pairing the datastore lacks", storeCard{Name: "Human Soldier Token (W 1/1) // Food Token (V.1)", Edition: "The Lord of the Rings: Tales of Middle-earth: Extras", Number: "T 1/9", SetCode: "LTR"}, false, "", ""},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			finish := "Non Foil"
			if tt.foil {
				finish = "Foil"
			}
			card := tt.card
			card.Variants = []storeVariant{{Foil: finish, Language: "EN"}}
			input, err := preprocess(b, &card, 0)
			if tt.wantSet == "" {
				if !errors.Is(err, matcher.ErrUnsupported) {
					t.Errorf("preprocess() = %v, %v, want unsupported", input, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			id, err := b.Match(input)
			if err != nil {
				t.Fatal(err)
			}
			co, err := b.GetUUID(id)
			if err != nil || co.SetCode != tt.wantSet || co.Number != tt.wantNum || co.Foil != tt.foil || co.Identifiers["derivedTokenPair"] != "true" {
				t.Errorf("landed on %v, want the %s %s pairing", co, tt.wantSet, tt.wantNum)
			}
		})
	}
}
