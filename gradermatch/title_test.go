package gradermatch

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/auctionmatch"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// A card the graders list is written as a house writes a slab's title, its
// empty parts left out.
func TestTitle(t *testing.T) {
	for _, tt := range []struct {
		name string
		card Card
		want string
	}{
		{
			// CGC's Alpha record, as its population service sends it.
			name: "cgc alpha",
			card: Card{Grader: "cgc", Ref: "628", Game: "Magic", SetName: "Limited Edition (Alpha)",
				Name: "Air Elemental", Year: 1993, Description: "Uncommon", Language: "English"},
			want: "1993 Magic The Gathering MTG Limited Edition (Alpha) Air Elemental CGC 10",
		},
		{
			// PSA's brand opens with the game's own words, taken off.
			name: "psa brand",
			card: Card{Grader: "psa", Ref: "1", Game: "Magic", SetName: "MAGIC THE GATHERING FINAL FANTASY COMMANDER",
				Name: "SNAPCASTER MAGE", Variant: "CHOCOBO BUNDLE", Number: "0469", Year: 2025},
			want: "2025 Magic The Gathering MTG FINAL FANTASY COMMANDER CHOCOBO BUNDLE SNAPCASTER MAGE #0469 PSA 10",
		},
		{
			// A language other than English is written as the houses write it.
			name: "japanese",
			card: Card{Grader: "cgc", Ref: "2", Game: "Pokemon", SetName: "Base Set", Name: "Pikachu",
				Number: "25", Year: 1996, Language: "japanese"},
			want: "1996 Pokemon Japanese Base Set Pikachu #25 CGC 10",
		},
		{
			// CGC's set names keep their own words, the game's among them.
			name: "cgc keeps its words",
			card: Card{Grader: "cgc", Ref: "4", Game: "Magic", SetName: "Magic 2010", Name: "Lightning Bolt",
				Number: "146", Year: 2009},
			want: "2009 Magic The Gathering MTG Magic 2010 Lightning Bolt #146 CGC 10",
		},
		{
			// CGC's set name loses its language and its code in brackets.
			name: "cgc bracket code",
			card: Card{Grader: "cgc", Ref: "6", Game: "Riftbound", SetName: "Unleashed (UNL) - English", Name: "Nami",
				Number: "052/219", Year: 2026, Description: "Rare (Purple Diamond)", Language: "English"},
			want: "2026 Riftbound League Of Legends LoL Unleashed Nami #052/219 CGC 10",
		},
		{
			// A code with a hyphen, and one of two parts.
			name: "cgc hyphenated code",
			card: Card{Grader: "cgc", Ref: "7", Game: "One-Piece", SetName: "The Azure Sea's Seven (OP14-EB04) - English",
				Name: "Nami", Number: "OP14-001", Year: 2026, Language: "English"},
			want: "2026 One Piece The Azure Sea's Seven Nami #OP14-001 CGC 10",
		},
		{
			// The code CGC writes before "EN", after a dash or a space.
			name: "cgc english code",
			card: Card{Grader: "cgc", Ref: "8", Game: "Pokemon", SetName: "Surging Sparks - SSP EN - English",
				Name: "Pikachu ex", Number: "057/191", Year: 2024, Language: "English"},
			want: "2024 Pokemon Surging Sparks Pikachu ex #057/191 CGC 10",
		},
		{
			name: "cgc english code joined",
			card: Card{Grader: "cgc", Ref: "9", Game: "Pokemon", SetName: "Scarlet & Violet - SV1EN - English",
				Name: "Pawmi", Number: "074/198", Year: 2023, Language: "English"},
			want: "2023 Pokemon Scarlet & Violet Pawmi #074/198 CGC 10",
		},
		{
			// A language and the set's count in brackets ("EN 14") is a code too;
			// a year in brackets is not.
			name: "cgc language count",
			card: Card{Grader: "cgc", Ref: "10", Game: "Lorcana", SetName: "Hyperia City (EN 14) - English",
				Name: "Max Goof", Number: "3/204", Year: 2026, Language: "English"},
			want: "2026 Disney Lorcana Hyperia City Max Goof #3/204 CGC 10",
		},
		{
			name: "cgc year in brackets stays",
			card: Card{Grader: "cgc", Ref: "11", Game: "Lorcana", SetName: "D23 Collection (2024) - English",
				Name: "Mickey Mouse", Number: "1/P3", Year: 2024, Language: "English"},
			want: "2024 Disney Lorcana D23 Collection (2024) Mickey Mouse #1/P3 CGC 10",
		},
		{
			// A Japanese set name keeps no " - Japanese": the title names the
			// language once, before the set.
			name: "cgc japanese suffix",
			card: Card{Grader: "cgc", Ref: "12", Game: "Pokemon", SetName: "Base Set - Japanese", Name: "Pikachu",
				Number: "25", Year: 1996, Language: "Japanese"},
			want: "1996 Pokemon Japanese Base Set Pikachu #25 CGC 10",
		},
		{
			// Each Secret Lair drop is the catalog's one Secret Lair Drop.
			name: "cgc secret lair drop",
			card: Card{Grader: "cgc", Ref: "13", Game: "Magic", SetName: "SLD: Fortnite - English",
				Name: "Supply Llama", Number: "443", Year: 2022, Variant: "Borderless", Language: "English"},
			want: "2022 Magic The Gathering MTG Secret Lair Drop Borderless Supply Llama #443 CGC 10",
		},
		{
			// Gundam's rarity is written, its plus naming the parallel.
			name: "gundam rarity",
			card: Card{Grader: "cgc", Ref: "14", Game: "Gundam", SetName: "Dual Impact (GD02) - English",
				Name: "Gundam Gusion Rebake", Number: "GD02-055", Year: 2025, Variant: "(Holofoil)",
				Description: "LR+", Language: "English"},
			want: "2025 Gundam Card Game Dual Impact (Holofoil) LR+ Gundam Gusion Rebake #GD02-055 CGC 10",
		},
		{
			// CGC's "P" is no rarity the title readers know.
			name: "gundam promo rarity left out",
			card: Card{Grader: "cgc", Ref: "15", Game: "Gundam", SetName: "Promotional Cards - English",
				Name: "Resource", Number: "RP-024", Year: 2026, Description: "P", Language: "English"},
			want: "2026 Gundam Card Game Promotional Cards Resource #RP-024 CGC 10",
		},
		{
			// An alias is keyed on CGC's name with its code: the tin of one
			// year is not the tin of another.
			name: "coded alias",
			card: Card{Grader: "cgc", Ref: "30", Game: "Yugioh", SetName: "Mega-Pack Tin (MP25) - English",
				Name: "Dark Magician", Number: "MP25-EN001", Year: 2025, Language: "English"},
			want: "2025 Yu-Gi-Oh! 2025 Mega-Pack Dark Magician #MP25-EN001 CGC 10",
		},
		{
			name: "coded alias of another code",
			card: Card{Grader: "cgc", Ref: "31", Game: "Yugioh", SetName: "Mega-Pack Tin (MP24) - English",
				Name: "Dark Magician", Number: "MP24-EN001", Year: 2024, Language: "English"},
			want: "2024 Yu-Gi-Oh! Mega-Pack Tin Dark Magician #MP24-EN001 CGC 10",
		},
		{
			// Both of CGC's spellings of the promos' code carry the alias.
			name: "coded alias joined",
			card: Card{Grader: "cgc", Ref: "32", Game: "Pokemon",
				SetName: "Black Star Promos - Scarlet & Violet SVPEN - English", Name: "Pikachu", Number: "027",
				Year: 2023, Language: "English"},
			want: "2023 Pokemon Scarlet & Violet Black Star Promo Pikachu #027 CGC 10",
		},
		{
			// Yu-Gi-Oh!'s rarity in the houses' words.
			name: "yugioh rarity",
			card: Card{Grader: "cgc", Ref: "16", Game: "Yugioh", SetName: "25th Anniversary Rarity Collection - English",
				Name: "Magician's Salvation", Number: "RA01-EN068", Year: 2023, Variant: "1st Edition",
				Description: "Quarter Century (25th Stamp) Sec Rare", Language: "English"},
			want: "2023 Yu-Gi-Oh! 25th Anniversary Rarity Collection 1st Edition Quarter Century Secret Rare " +
				"Magician's Salvation #RA01-EN068 CGC 10",
		},
		{
			// A colour in brackets leaves the rarity out.
			name: "yugioh coloured name left out",
			card: Card{Grader: "cgc", Ref: "17", Game: "Yugioh", SetName: "Legendary Duelists: Season 3 - English",
				Name: "Dark Necrofear", Number: "LDS3-EN002", Year: 2022, Variant: "1st Edition",
				Description: "(Red Name) Ultra Rare", Language: "English"},
			want: "2022 Yu-Gi-Oh! Legendary Duelists: Season 3 1st Edition Dark Necrofear #LDS3-EN002 CGC 10",
		},
		{
			// Lorcana's demo copies are no product of the catalog's: their mark
			// is written, so they are not read as the set's own copy.
			name: "lorcana demo",
			card: Card{Grader: "cgc", Ref: "20", Game: "Lorcana", SetName: "The First Chapter - English",
				Name: "Mickey Mouse", Number: "51/204", Year: 2023, Description: "Demo", Language: "English"},
			want: "2023 Disney Lorcana The First Chapter Demo Mickey Mouse #51/204 CGC 10",
		},
		{
			// A Magic card's number loses the set's count CGC writes after it.
			name: "magic number",
			card: Card{Grader: "cgc", Ref: "21", Game: "Magic", SetName: "The Brothers' War - English",
				Name: "Diabolic Intent", Number: "089/287", Year: 2022, Description: "Rare", Language: "English"},
			want: "2022 Magic The Gathering MTG The Brothers' War Diabolic Intent #089 CGC 10",
		},
		{
			// Magic's rarity is never written.
			name: "magic rarity left out",
			card: Card{Grader: "cgc", Ref: "18", Game: "Magic", SetName: "Mirrodin - English", Name: "Dross Scorpion",
				Number: "164/306", Year: 2003, Description: "Common", Language: "English"},
			want: "2003 Magic The Gathering MTG Mirrodin Dross Scorpion #164 CGC 10",
		},
		{
			// One Piece's variant in the houses' words.
			name: "one piece variant",
			card: Card{Grader: "cgc", Ref: "19", Game: "One-Piece", SetName: "Paramount War (OP02) - English",
				Name: "Buggy", Number: "OP02-058", Year: 2023, Variant: "(Borderless) Alt Art", Description: "R",
				Language: "English"},
			want: "2023 One Piece Paramount War Alt Art Buggy #OP02-058 CGC 10",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := Title(tt.card)
			if got != tt.want {
				t.Errorf("Title = %q\nwant    %q", got, tt.want)
			}
		})
	}
}

// A card with no set wording left, no set name or a PSA brand that is only
// the game's words, is not matched: it is unmatched for no_set, and the title
// matcher is never asked.
func TestACardWithNoSetIsNotMatched(t *testing.T) {
	for _, card := range []Card{
		{Grader: "psa", Ref: "3", Game: "Pokemon", SetName: "POKEMON", Name: "PIKACHU", Number: "1"},
		{Grader: "psa", Ref: "4", Game: "Magic", SetName: " MAGIC THE GATHERING ", Name: "BLACK LOTUS"},
		{Grader: "cgc", Ref: "5", Game: "Magic", SetName: "", Name: "Black Lotus", Year: 1993},
	} {
		asked := false
		match := func(slabtitle.Row) slabtitle.Verdict {
			asked = true
			return slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 1}
		}
		got := verdictOf(match, nil, card)
		want := slabtitle.Verdict{Status: slabtitle.Unmatched, Reason: ReasonNoSet}
		if asked || got.Status != want.Status || got.Reason != want.Reason || got.ProductID != 0 {
			t.Errorf("%+v: verdict %+v, matcher asked %v; want %+v, not asked", card, got, asked, want)
		}
	}
}

// Yu-Gi-Oh! rarities CGC writes are read in the houses' words; one still
// carrying brackets, and a Short Print, are left out.
func TestYugiohRarity(t *testing.T) {
	for stated, want := range map[string]string{
		"Ultra Rare":                            "Ultra Rare",
		"(Diag. Pat) Sec Rare":                  "Secret Rare",
		"Quarter Century (25th Stamp) Sec Rare": "Quarter Century Secret Rare",
		"Platinum Sec. Rare":                    "Platinum Secret Rare",
		"DT Parallel Ultra Rare":                "Duel Terminal Ultra Parallel Rare",
		"DT Parallel UR":                        "Duel Terminal Ultra Parallel Rare",
		"DT Parallel Common":                    "Duel Terminal Normal Parallel Rare",
		"(Gold Name) Rare":                      "",
		"Grand Master Rare (Serialized)":        "",
		"Short Print":                           "",
		"":                                      "",
	} {
		if got := yugiohRarity(stated); got != want {
			t.Errorf("yugiohRarity(%q) = %q, want %q", stated, got, want)
		}
	}
}

// A CGC card left Ambiguous on its printing, whose variant names no finish,
// is read again with each of the game's plain words, and placed where
// exactly one plain printing of a product the first reading left comes of
// them.
func TestPlainVerdict(t *testing.T) {
	first := slabtitle.Verdict{Status: slabtitle.Ambiguous, Reason: slabtitle.ReasonPrinting, Candidates: []int64{7}}
	matchedAs := func(product int64, printing string) slabtitle.Verdict {
		return slabtitle.Verdict{Status: slabtitle.Matched, ProductID: product, Printing: printing, Method: "title"}
	}
	several := slabtitle.Verdict{Status: slabtitle.Ambiguous, Reason: slabtitle.ReasonSeveralCards,
		Candidates: []int64{7, 8}}
	pokemon := Card{Grader: "cgc", Ref: "1", Game: "Pokemon", SetName: "Legends Awakened - English", Name: "Pineco",
		Number: "113/146", Year: 2008, Language: "English"}
	// The sets in which CGC is seen to name a finish: each test card's but
	// the Buy-a-Box set's.
	named := namedSets([]Card{
		{Grader: "cgc", Game: "Pokemon", SetName: "Legends Awakened - English", Variant: "Reverse Holo"},
		{Grader: "cgc", Game: "Lorcana", SetName: "Tournament Promos - English", Variant: "Lorcana Challenge (Foil)"},
		{Grader: "cgc", Game: "Yugioh", SetName: "Legendary Collection Kaiba Mega Pack - English",
			Variant: "1st Edition Mega Pack"},
		{Grader: "cgc", Game: "Magic", SetName: "Dominaria Remastered - English", Variant: "Foil"},
		{Grader: "cgc", Game: "Magic", SetName: "Buy-a-Box, Theros: Beyond Death - English", Variant: "Prerelease"},
		{Grader: "cgc", Game: "Gundam", SetName: "Edition Beta - English", Variant: "Foil"},
	})
	for _, tt := range []struct {
		name    string
		card    Card
		first   slabtitle.Verdict
		answers map[string]slabtitle.Verdict // by the variant the title is read again with
		want    slabtitle.Verdict
		asked   []string
	}{
		{
			name: "non-holo only", card: pokemon, first: first,
			answers: map[string]slabtitle.Verdict{"Non-Holo": matchedAs(7, "Normal"), "Holo": first},
			want:    slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 7, Printing: "Normal", Method: "title" + MethodPlainPrinting},
			asked:   []string{"Non-Holo", "Holo"},
		},
		{
			name: "holo only", card: pokemon, first: first,
			answers: map[string]slabtitle.Verdict{"Non-Holo": first, "Holo": matchedAs(7, "Holofoil")},
			want:    slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 7, Printing: "Holofoil", Method: "title" + MethodPlainPrinting},
			asked:   []string{"Non-Holo", "Holo"},
		},
		{
			name: "both plain printings stay ambiguous", card: pokemon, first: first,
			answers: map[string]slabtitle.Verdict{"Non-Holo": matchedAs(7, "Normal"), "Holo": matchedAs(7, "Holofoil")},
			want:    first, asked: []string{"Non-Holo", "Holo"},
		},
		{
			name: "a reverse holo is never the plain one", card: pokemon, first: first,
			answers: map[string]slabtitle.Verdict{"Non-Holo": first, "Holo": matchedAs(7, "Reverse Holofoil")},
			want:    first, asked: []string{"Non-Holo", "Holo"},
		},
		{
			name: "a product the first reading did not leave", card: pokemon, first: first,
			answers: map[string]slabtitle.Verdict{"Non-Holo": matchedAs(8, "Normal"), "Holo": first},
			want:    first, asked: []string{"Non-Holo", "Holo"},
		},
		{
			name: "finishes sold as products of their own", card: pokemon, first: several,
			answers: map[string]slabtitle.Verdict{"Non-Holo": matchedAs(7, "Normal"), "Holo": several,
				"Reverse Holo": matchedAs(8, "Reverse Holofoil"), "1st Edition": several},
			want:  slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 7, Printing: "Normal", Method: "title" + MethodPlainPrinting},
			asked: []string{"Non-Holo", "Holo", "Reverse Holo", "1st Edition"},
		},
		{
			// Two reverse holo patterns, each a product of its own: the reverse
			// holo reading leaves both, and both are finishes of the card.
			name: "finishes of several patterns", card: pokemon,
			first: slabtitle.Verdict{Status: slabtitle.Ambiguous, Reason: slabtitle.ReasonSeveralCards,
				Candidates: []int64{7, 8, 9}},
			answers: map[string]slabtitle.Verdict{"Non-Holo": matchedAs(7, "Normal"), "Holo": several,
				"Reverse Holo": {Status: slabtitle.Ambiguous, Reason: slabtitle.ReasonSeveralCards,
					Candidates: []int64{8, 9}},
				"1st Edition": several},
			want:  slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 7, Printing: "Normal", Method: "title" + MethodPlainPrinting},
			asked: []string{"Non-Holo", "Holo", "Reverse Holo", "1st Edition"},
		},
		{
			// A product no finish reaches is another card, not a finish of this
			// one: the card stays as it was.
			name: "several cards beside the finishes stay ambiguous", card: pokemon,
			first: slabtitle.Verdict{Status: slabtitle.Ambiguous, Reason: slabtitle.ReasonSeveralCards,
				Candidates: []int64{7, 8, 9}},
			answers: map[string]slabtitle.Verdict{"Non-Holo": matchedAs(7, "Normal"), "Holo": several,
				"Reverse Holo": matchedAs(8, "Reverse Holofoil"), "1st Edition": several},
			want: slabtitle.Verdict{Status: slabtitle.Ambiguous, Reason: slabtitle.ReasonSeveralCards,
				Candidates: []int64{7, 8, 9}},
			asked: []string{"Non-Holo", "Holo", "Reverse Holo", "1st Edition"},
		},
		{
			// A set in which CGC names no finish on any card gives no sign that
			// its silence means the plain printing.
			name: "a set where no finish is named is not read again",
			card: Card{Grader: "cgc", Ref: "8", Game: "Magic", SetName: "Buy-a-Box, Theros: Beyond Death - English",
				Name: "Athreos, Shroud-Veiled", Year: 2020, Description: "Promo", Language: "English"},
			first: first, want: first,
		},
		{
			name: "a variant naming a finish is not read again",
			card: Card{Grader: "cgc", Ref: "2", Game: "Pokemon", SetName: "Legends Awakened - English", Name: "Pineco",
				Number: "113/146", Year: 2008, Variant: "Reverse Holo", Language: "English"},
			first: first, want: first,
		},
		{
			name: "a variant saying nothing of the printing is not read again",
			card: Card{Grader: "cgc", Ref: "6", Game: "Lorcana", SetName: "Tournament Promos - English",
				Name: "Rapunzel", Number: "4/C1", Year: 2024, Variant: "Lorcana Challenge", Language: "English"},
			first: first, want: first,
		},
		{
			name: "a variant naming a frame CGC writes with a foil too",
			card: Card{Grader: "cgc", Ref: "7", Game: "Yugioh", SetName: "Legendary Collection Kaiba Mega Pack - English",
				Name: "Warrior Elimination", Number: "LCKC-EN099", Year: 2018, Variant: "Mega Pack", Language: "English"},
			first:   first,
			answers: map[string]slabtitle.Verdict{"Mega Pack Unlimited": matchedAs(7, "Unlimited")},
			want:    slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 7, Printing: "Unlimited", Method: "title" + MethodPlainPrinting},
			asked:   []string{"Mega Pack Unlimited"},
		},
		{
			name: "another reason is not read again", card: pokemon,
			first: slabtitle.Verdict{Status: slabtitle.Ambiguous, Reason: slabtitle.ReasonVariant, Candidates: []int64{7}},
			want:  slabtitle.Verdict{Status: slabtitle.Ambiguous, Reason: slabtitle.ReasonVariant, Candidates: []int64{7}},
		},
		{
			name: "another grader is not read again",
			card: Card{Grader: "psa", Ref: "3", Game: "Pokemon", SetName: "POKEMON LEGENDS AWAKENED", Name: "PINECO",
				Number: "113", Year: 2008},
			first: first, want: first,
		},
		{
			name: "a game with no plain printing",
			card: Card{Grader: "cgc", Ref: "4", Game: "Gundam", SetName: "Edition Beta - English", Name: "Gundam",
				Number: "ST01-001", Year: 2025, Language: "English"},
			first: first, want: first,
		},
		{
			name: "magic non-foil beside a frame word",
			card: Card{Grader: "cgc", Ref: "5", Game: "Magic", SetName: "Dominaria Remastered - English",
				Name: "Enlightened Tutor", Number: "412", Year: 2023, Variant: "Borderless", Language: "English"},
			first:   first,
			answers: map[string]slabtitle.Verdict{"Borderless Non-Foil": matchedAs(7, "Normal")},
			want:    slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 7, Printing: "Normal", Method: "title" + MethodPlainPrinting},
			asked:   []string{"Borderless Non-Foil"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var asked []string
			match := func(row slabtitle.Row) slabtitle.Verdict {
				if row.Title == Title(tt.card) {
					return tt.first
				}
				for variant, answer := range tt.answers {
					again := tt.card
					again.Variant = variant
					if row.Title == Title(again) {
						asked = append(asked, variant)
						return answer
					}
				}
				t.Fatalf("unexpected title %q", row.Title)
				return slabtitle.Verdict{}
			}
			got := verdictOf(match, named, tt.card)
			if !sameVerdict(got, tt.want) {
				t.Errorf("verdict %+v, want %+v", got, tt.want)
			}
			if !slices.Equal(asked, tt.asked) {
				t.Errorf("read again with %q, want %q", asked, tt.asked)
			}
		})
	}
}

// A set is one where CGC names finishes when a card's variant there names
// one of its game's other finishes, whatever the case; a game with no plain
// printing, and another grader, have none.
func TestNamedSets(t *testing.T) {
	got := namedSets([]Card{
		{Grader: "cgc", Game: "Magic", SetName: " Alpha - English ", Variant: "Foil Etched"},
		{Grader: "cgc", Game: "Magic", SetName: "Beta - English", Variant: "Prerelease"},
		{Grader: "cgc", Game: "Pokemon", SetName: "Base Set - English", Variant: "1st edition"},
		{Grader: "cgc", Game: "Pokemon", SetName: "Jungle - English", Variant: "Holo"},
		{Grader: "cgc", Game: "Gundam", SetName: "Edition Beta - English", Variant: "Foil"},
		{Grader: "psa", Game: "Magic", SetName: "Gamma", Variant: "Foil"},
		// A finish counts as a word, and never after "Non": CGC's "Winner
		// (Non-Foil)" names the plain printing, not the foil.
		{Grader: "cgc", Game: "Magic", SetName: "Delta - English", Variant: "Winner (Non-Foil)"},
		{Grader: "cgc", Game: "Magic", SetName: "Delta - English", Variant: "Nonfoil"},
		{Grader: "cgc", Game: "Magic", SetName: "Delta - English", Variant: "Non Foil"},
		{Grader: "cgc", Game: "Magic", SetName: "Delta - English", Variant: "Foiled"},
		{Grader: "cgc", Game: "Pokemon", SetName: "Fossil - English", Variant: "Non-Reverse Holo"},
		{Grader: "cgc", Game: "Magic", SetName: "Epsilon - English", Variant: "Non-Foil / Foil"},
		{Grader: "cgc", Game: "Lorcana", SetName: "The First Chapter - English", Variant: "Cold Foil"},
	})
	want := map[setKey]bool{{"cgc", "Alpha - English"}: true, {"cgc", "Base Set - English"}: true,
		{"cgc", "Epsilon - English"}: true, {"cgc", "The First Chapter - English"}: true}
	if !maps.Equal(got, want) {
		t.Errorf("namedSets = %v, want %v", got, want)
	}
}

// sameVerdict answers whether two verdicts are the same, candidates included.
func sameVerdict(a, b slabtitle.Verdict) bool {
	return slices.Equal(a.Candidates, b.Candidates) && a.Status == b.Status && a.ProductID == b.ProductID &&
		a.Printing == b.Printing && a.CardID == b.CardID && a.Grader == b.Grader && a.Grade == b.Grade &&
		a.GradeLabel == b.GradeLabel && a.Method == b.Method && a.Reason == b.Reason && a.Score == b.Score
}

// composeRevision stays between 1 and 99, so the graders' count in Version
// never reaches into the title matcher's count.
func TestComposeRevisionStaysBelowAHundred(t *testing.T) {
	if composeRevision < 1 || composeRevision > 99 {
		t.Errorf("composeRevision %d is not between 1 and 99", composeRevision)
	}
}

// pinnedAliases is the hash of the alias file's mappings (aliasesHash) at
// composeRevision pinnedRevision. A change to the file moves what cards are
// matched to, so it must raise composeRevision.
const (
	pinnedRevision = 4
	pinnedAliases  = "e0eea0a599e72bb6025351252af66832a26baac107d7f0a8d01053769205bc08"
)

// aliasesHash hashes the alias file's mappings, not its bytes, so its line
// ends and spacing do not count.
func aliasesHash(t *testing.T) string {
	t.Helper()
	read, err := readSetNames()
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(read)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// The alias file is pinned beside composeRevision: changing either alone
// fails. The guard ties composeRevision to the alias file's hash only: a
// change to how Title writes a card in code (its tables and regular
// expressions) is caught by the golden tables, which run only under the
// games' datastores.
func TestComposeRevisionPinsTheAliasFile(t *testing.T) {
	got := aliasesHash(t)
	if got != pinnedAliases || composeRevision != pinnedRevision {
		t.Errorf("data/set_names.json hashes to %s at composeRevision %d; pinned %s at %d. A change to the alias "+
			"file moves verdicts: raise composeRevision, then set pinnedRevision to it and pinnedAliases to %s, "+
			"together", got, composeRevision, pinnedAliases, pinnedRevision, got)
	}
}

// The alias file maps a grader's set name to the one the title matcher reads.
func TestTitleReadsTheSetNameAliases(t *testing.T) {
	saved := setNames
	t.Cleanup(func() { setNames = saved })
	setNames = aliases{"cgc": {"Magic": {"Their Name": "Our Name"}}}
	got := Title(Card{Grader: "cgc", Game: "Magic", SetName: "Their Name", Name: "Card", Number: "1"})
	if want := "Magic The Gathering MTG Our Name Card #1 CGC 10"; got != want {
		t.Errorf("Title = %q, want %q", got, want)
	}
	got = Title(Card{Grader: "psa", Game: "Magic", SetName: "Their Name", Name: "Card", Number: "1"})
	if want := "Magic The Gathering MTG Their Name Card #1 PSA 10"; got != want {
		t.Errorf("another grader's name: Title = %q, want %q", got, want)
	}
}

// The alias file as shipped reads, and names only graders and games known.
func TestTheAliasFileReads(t *testing.T) {
	read, err := readSetNames()
	if err != nil {
		t.Fatal(err)
	}
	for grader, games := range read {
		if grader != "cgc" && grader != "psa" {
			t.Errorf("alias file names grader %q", grader)
		}
		for game := range games {
			if _, known := gameWords[game]; !known {
				t.Errorf("alias file names game %q", game)
			}
		}
	}
}

// Every game with a title matcher has its words, and a version of the
// graders' family over the game's title matcher count.
func TestEveryGameHasWordsAndAVersion(t *testing.T) {
	for _, game := range slabtitle.Games() {
		stored, ok := storedName(game)
		if !ok {
			t.Errorf("%s has no stored name", game)
			continue
		}
		if gameWords[stored].title == "" {
			t.Errorf("%s has no title words", stored)
		}
		family, count, err := slabtitle.SplitVersion(Version(game))
		if err != nil {
			t.Fatal(err)
		}
		_, titleCount, err := slabtitle.SplitVersion(slabtitle.Version(game))
		if err != nil {
			t.Fatal(err)
		}
		if family != "graders-"+string(game) || family != auctionmatch.GraderFamily(game) ||
			count != titleCount*100+composeRevision {
			t.Errorf("Version(%s) = %q", game, Version(game))
		}
	}
	if Version(matcher.GameFleshAndBlood) != "" {
		t.Errorf("a game with no title matcher has version %q", Version(matcher.GameFleshAndBlood))
	}
}
