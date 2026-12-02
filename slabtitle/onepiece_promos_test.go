package slabtitle

import (
	"fmt"
	"regexp"
	"slices"
	"testing"
)

// A promo, event or product phrase picks the copy whose label says the
// same, where exactly one copy of the set the title names fits everything
// the title says and no word is left over. The houses' spellings are read
// through the aliases (data/onepiece_aliases.json).
func TestOnePieceAPromoPhrasePicksItsCopy(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		// "Round 1 Promotion Pack" is the catalog's "Round 1 Promo".
		{"2026 One Piece Promo Round 1 Promotion Pack Nami #ST29-008 PSA 10", Matched, 707242, "Foil", ""},
		{"2026 One Piece Promos Round 1 Promotion Pack Roronoa Zoro #PRB02-006 PSA 10", Matched, 707252, "Foil", ""},
		{"2026 One Piece Promo Round 1 Sanji #OP15047 PSA 10", Matched, 707246, "Foil", ""},
		// A label named in part, where one copy alone carries it: the
		// Illustration Box Vol. 1 copy is the textured one.
		{"2025 One Piece Promo Illustration Box Volume 1 Boa Hancock #ST17-004 PSA 10", Matched, 623069, "Foil", ""},
		{"2025 One Piece Promo 3rd Anniversary Treasure Monkey D. Luffy #OP07-033 CGC 10 GEM MINT", Matched, 661695, "Foil", ""},
		// The houses' wordings of a label.
		{"2025 One Piece Promo Dodgers X One Piece Night Monkey D. Luffy #EB02-010 PSA 10", Matched, 641620, "Foil", ""},
		{"2025 One Piece Promo X Dodgers Night Monkey D. Luffy #EB02-010 PSA 9 MINT", Matched, 641620, "Foil", ""},
		// The convention promo is sold Normal and Foil: "Foil" names one.
		{"2024 One Piece Promo Convention Exclusive Monkey D. Luffy #P-043 CGC 10 GEM MINT", Ambiguous, 0, "", ReasonPrinting},
		{"2024 One Piece Promo Convention Exclusive Foil Monkey D. Luffy #P-043 PSA 10", Matched, 552131, "Foil", ""},
		{"2024 One Piece Promo Premium Collection Live Action Edition Shanks #P-051 CGC 10 GEM MINT", Matched, 546720, "Foil", ""},
		{"2022-23 One Piece Premium Card Collection Film Red Edition Promo #ST01011 Brook - BGS PRISTINE 10 Black Label", Matched, 504478, "Foil", ""},
		// An SP the houses call "SP Alt Art", "SP SR Alt Art" or "3rd
		// Anniversary Gold".
		{"2026 One Piece The Azure Sea's Seven SP Alt Art Roronoa Zoro #PRB02-006 PSA 10 GEM MINT", Matched, 670642, "Foil", ""},
		{"2026 One Piece Adventure On Kami's Island SP SR Alt Art Boa Hancock #OP12-014 PSA 10 GEM MINT", Matched, 685011, "Foil", ""},
		{"2025 One Piece A Fist of Divine Speed 3rd Anniversary Gold Monkey D. Luffy #OP05-119 PSA 10", Matched, 632504, "Foil", ""},
	})
}

// What a promo phrase does not settle stays refused: a label a sibling
// carries with a word more the title is silent on, a title naming no label,
// and a phrase two copies fit.
func TestOnePieceAPromoPhraseSettlesNoMoreThanItSays(t *testing.T) {
	o := onePiece(t)
	for _, title := range []string{
		// The Uta Deck Battle copy and its winner's copy.
		"2024 One Piece Promo Uta Deck Battle #P-061 Monkey D. Luffy - PSA GEM MT 10",
		// The CS 25-26 Event Pack and its Finalist Ver.
		"2025 One Piece CS 25-26 Event Pack #OP05-067 Zoro-Juurou - PSA GEM MT 10",
		// Silent on the copy: Royal Blood holds Law plain, parallel and manga.
		"2025 One Piece Royal Blood Trafalgar Law #OP10-119 PSA 10",
		// "Promo" alone names none of the promotion set's copies of P-001.
		"2023 One Piece Promo Monkey D. Luffy #P-001 PSA 10",
	} {
		if got := o.Match(row(title)); got.Status == Matched {
			t.Errorf("%q: matched %d, want a refusal", title, got.ProductID)
		}
	}
}

// More of the houses' wordings of a label, each from stored titles.
func TestOnePieceReadsTheHousesLabelWordings(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2026 One Piece 4th Anniversary Treasure Campaign Promo Monkey D. Luffy #P-099 CGC 10 GEM MINT", Matched, 714352, "Foil", ""},
		{"2026 One Piece 4th Anniversary Treasure Pack Promo Buggy #OP12-049 CGC 10 PRISTINE", Matched, 714350, "Foil", ""},
		{"2026 One Piece Promo Tin Pack Volume 2 Monkey D. Luffy #P-075 CGC 10 PRISTINE", Matched, 669279, "Foil", ""},
		{"2025 One Piece Seven Warlords Of The Sea Promo Binder Trafalgar Law #OP07-047 BGS 10 PRISTINE", Matched, 648094, "Foil", ""},
		{"2024 One Piece Promo Psa Magazine Exclusive Monkey D. Luffy #OP05060 PSA 10", Matched, 557296, "Foil", ""},
		{"2026 One Piece The Azure Sea's Seven SP Ver. Sengoku #OP07-046 CGC 10 PRISTINE", Matched, 671452, "Foil", ""},
		{"2025 One Piece Promos Cs 25 To 26 Celebration Pack Sanji #EB01-014 PSA 10", Matched, 649632, "Foil", ""},
		{"2025 One Piece Anime 25th Collection Extra Booster Special Vegapunk #OP07-097 PSA 10", Matched, 629184, "Foil", ""},
	})
}

// "Errata" alone is not read: a stored title writes it for a copy the
// catalog calls "Pre-Errata Demo Deck", so its meaning is not settled.
// "Post-Errata", which a stored title spells, says the copy is not the
// pre-errata printing.
func TestOnePieceErrataIsNotRead(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2022 One Piece Romance Dawn Alternate Art Errata Kaido #OP01-061 PSA 10", Ambiguous, 0, "", ReasonUnexplained},
		{"2022 One Piece Romance Dawn Alternate Art Kaido #OP01-061 PSA 10", Ambiguous, 0, "", ReasonVariant},
		{"2022 One Piece Romance Dawn Errata Leader Monkey D. Luffy #OP01-003 PSA 10 GEM MINT", Ambiguous, 0, "", ReasonUnexplained},
		{"2022 One Piece Romance Dawn Post-Errata Alternate Art Kaido #OP01-061 PSA 10", Matched, 454587, "Foil", ""},
	})
}

// Carrying On His Will prints Luffy, Ace and Sabo as "Super Alternate Art"
// and "Red Super Alternate Art": the houses' "Manga" and "Red Manga". The
// reading holds in that set only.
func TestOnePieceReadsCarryingOnHisWillsMangaCopies(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2025 One Piece Carrying On His Will Manga Alternate Art Monkey D. Luffy #OP13-118 PSA 10", Matched, 657402, "Foil", ""},
		{"2025 One Piece Carrying On His Will Red Manga Alternate Art Monkey D. Luffy #OP13-118 PSA 10", Matched, 657401, "Foil", ""},
		{"2025 One Piece Carrying On His Will SEC Red Manga Art Sabo #OP13-120 PSA 10 GEM MINT", Matched, 657411, "Foil", ""},
		// Elsewhere "Red Manga" names no copy.
		{"2023 One Piece Awakening of the New Era Red Manga Alternate Art Monkey D. Luffy #OP05-119 PSA 10", Rejected, 0, "", ReasonVariant},
	})
}

// Fanatics writes "Alt Art" on a promo whose label it names; the promo's
// art is its own. It is excused only where no copy of the promotion set
// carries an alternate art of its own.
func TestOnePieceExcusesAltArtOnANamedPromo(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2025 One Piece Promo Illustration Box Volume 1 SR Alt Art Boa Hancock #ST17-004 CGC 10 PRISTINE", Matched, 623069, "Foil", ""},
		{"2025 One Piece Promo Dash Pack SR Alt Art Boa Hancock #ST17-004 CGC 10 PRISTINE", Matched, 712035, "Foil", ""},
		{"2025 One Piece Carrying On His Will TR Alt Art Monkey D. Luffy #OP11-058 CGC 10 PRISTINE", Matched, 659982, "Foil", ""},
		// OP-PR holds P-001 as an "Alternate Art" promo: "Alt Art" may name it.
		{"2023 One Piece Promo Gift Collection Alt Art Monkey D. Luffy #P-001 CGC 10 GEM MINT", Ambiguous, 0, "", ReasonVariant},
	})
}

// The starter decks the houses name by their decks' names, and card names
// the houses spell their own way.
func TestOnePieceReadsDeckNamesAndHouseSpellings(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2022 One Piece Straw Hat Crew SR Roronoa Zoro #ST01-013 CGC 8.5 NM-MT+", Matched, 288242, "Foil", ""},
		{"2022 One Piece Straw Hat Crew Super Pre-Release Leader Monkey D. Luffy #ST01-001 PSA 10 GEM", Matched, 412113, "Foil", ""},
		{"2024 One Piece Extra Booster Memorial Collection Alternate Art Kozuki Oden #EB01-001 PSA 10", Matched, 544524, "Foil", ""},
		{"2024 One Piece Memorial Collection SEC Alt Art Mr. 2 Bon Clay #EB01-061 PSA 10 GEM MINT", Matched, 544602, "Foil", ""},
	})
}

// A label named in part settles nothing it leaves unsaid of who got the card
// or what makes the copy special: a winner's, finalist's or participant's
// copy, a trophy, a stamp or signature, a placing. Nor does a generic word
// ("Vol. 1", "Anniversary", "CS 25-26", "Textured Foil") name a label.
func TestOnePieceAPartLabelSettlesNoSpecialCopy(t *testing.T) {
	o := onePiece(t)
	for _, title := range []string{
		"2024 One Piece Promo Premium Card Collection Ryuma #P-072 PSA 10",
		"2023 One Piece Promo Store Championship Monkey D. Luffy #P-001 PSA 10",
		"2023 One Piece Promo Store Championship Eustass \"Captain\" Kid #P-003 PSA 10",
		"2026 One Piece Promo Textured Foil Monkey D. Luffy #PRB02-005 PSA 10",
		"2026 One Piece Promo Heroines Battle Nami #P-112 PSA 10",
		"2025 One Piece Promo 3rd Anniversary Sabo #OP09-027 PSA 10",
		"2025 One Piece Promo Anniversary Portgas D. Ace #OP07-053 PSA 10",
		"2024 One Piece Promo CS 2024 Monkey D. Luffy #P-041 PSA 10",
		"2025 One Piece Promo CS 25-26 Trafalgar Law #OP07-047 PSA 10",
		"2025 One Piece Promo CS 25-26 Buggy #ST17-003 PSA 10",
		"2025 One Piece Promo Vol. 1 Boa Hancock #ST17-004 PSA 10",
		// Stored: the Heroines Battle Pack and its Winner Pack both fit.
		"2026 One Piece Tournament Promo Heroines Battle Alt Art Jewelry Bonney #P-113 CGC 10 PRISTINE",
		// The Heroines Battle Pack named in full is still silent on the
		// winner's copy the catalog sells beside it.
		"2026 One Piece Tournament Promo Heroines Battle Pack Jewelry Bonney #P-113 CGC 10 PRISTINE",
	} {
		if got := o.Match(row(title)); got.Status == Matched {
			t.Errorf("%q: matched %d, want a refusal", title, got.ProductID)
		}
	}
}

// For every label tag of every promotion card, a title naming that tag
// alone matches no special copy the title does not name: no copy carrying a
// tag that says who got it or what makes it special (unless the title named
// that very tag), and no copy beside such a copy of it in its set (a
// placing copy carrying its label and more, or one the catalog slices
// otherwise: a Winner Pack, a Top Player Pack's card sets).
func TestOnePieceOneLabelTagNamesNoSpecialCopy(t *testing.T) {
	o := onePiece(t)
	byProduct := map[int64]*onePieceCard{}
	tried, besideSpecial := 0, 0
	for _, cards := range o.byNumber {
		for _, card := range cards {
			byProduct[card.product] = card
		}
	}
	// specialBeside answers a copy of the number in the set that is a special
	// copy of the one given, nil for none.
	specialBeside := func(card *onePieceCard) *onePieceCard {
		label := o.labelOf(card)
		for _, other := range o.byNumber[numberWords(card.card.Number)] {
			more := o.labelOf(other)
			if other == card || other.set != card.set {
				continue
			}
			superset := carriesTags(more, label) && slices.ContainsFunc(more, func(tag string) bool { return !slices.Contains(label, tag) && o.special(tag) })
			if superset || o.moreBySpecial(label, more) {
				return other
			}
		}
		return nil
	}
	for _, cards := range o.byNumber {
		for _, card := range cards {
			if !card.promoSet || card.product == 0 {
				continue
			}
			for _, tag := range o.labelOf(card) {
				tried++
				if specialBeside(card) != nil {
					besideSpecial++
				}
				title := fmt.Sprintf("2027 One Piece Promo %s %s #%s PSA 10", tag, card.card.Name, card.card.Number)
				got := o.Match(row(title))
				if got.Status != Matched {
					continue
				}
				matched := byProduct[got.ProductID]
				for _, other := range o.labelOf(matched) {
					if other != tag && o.special(other) {
						t.Errorf("%q: matched %d, which carries %q the title does not name", title, got.ProductID, other)
					}
				}
				if beside := specialBeside(matched); beside != nil {
					t.Errorf("%q: matched %d beside its special copy %d %v", title, got.ProductID, beside.product, beside.card.PromoTypes)
				}
			}
		}
	}
	if tried == 0 || besideSpecial == 0 {
		t.Fatalf("tried %d promotion labels, %d beside a special copy: want some of each", tried, besideSpecial)
	}
}

// What the partial-label rule may leave unsaid is in the data, each entry
// with the tags the title must name beside it.
func TestOnePieceAPartLabelExcusesOnlyWhatTheDataAllows(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		// Illustration Box named with its volume: the textured copy.
		{"2025 One Piece Promo Illustration Box Volume 1 Boa Hancock #ST17-004 PSA 10", Matched, 623069, "Foil", ""},
		// Without its volume the box names no copy.
		{"2025 One Piece Promo Illustration Box Boa Hancock #ST17-004 PSA 10", Ambiguous, 0, "", ReasonVariant},
		{"2025 One Piece Promo 3rd Anniversary Treasure Monkey D. Luffy #OP07-033 CGC 10 GEM MINT", Matched, 661695, "Foil", ""},
		// The Top Player Pack is read in part, and refused beside the number's
		// Finalist Card Set (SpecialCopies).
		{"2025 One Piece Card Game Promos Top Player Pack Buggy #ST17-003 PSA 10", Ambiguous, 0, "", ReasonVariant},
	})
}

// Carrying On His Will's "Manga" names its Super Alternate Art only where the
// card has one; elsewhere "Manga" names no Super Alternate Art.
func TestOnePieceMangaIsNoSuperAlternateArtWhereNoneIs(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2025 One Piece Carrying On His Will Manga Alt Art St. Ethanbaron V. Nusjuro #OP13-080 PSA 10", Rejected, 0, "", ReasonVariant},
		{"2026 One Piece The World's Strongest Warriors Manga Alt Art Rocks D. Xebec #OP17-118 PSA 10", Rejected, 0, "", ReasonVariant},
	})
}

// The Seven Warlords Binder Set holds Boa Hancock's OP07-051 plain and as an
// alternate art: a house's "Alt Art" on a promo is no evidence between them.
func TestOnePieceAltArtDoesNotChooseBetweenAPromosCopies(t *testing.T) {
	got := onePiece(t).Match(row("2025 One Piece Seven Warlords Binder Set Alt Art Boa Hancock #OP07-051 CGC 10 GEM MINT"))
	if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, []int64{648100, 648101}) {
		t.Errorf("got %s %s %d %v, want ambiguous variant [648100 648101]", got.Status, got.Reason, got.ProductID, got.Candidates)
	}
}

// "Extra Booster" describes a set the title names; alone it names none.
func TestOnePieceExtraBoosterNamesNoSet(t *testing.T) {
	got := onePiece(t).Match(row("2024 One Piece Extra Booster Alternate Art Kouzuki Oden #EB01-001 PSA 10"))
	if got.Status != Rejected || got.Reason != ReasonNoSetOverlap {
		t.Errorf("got %s %s %d, want rejected no_set_overlap", got.Status, got.Reason, got.ProductID)
	}
}

// The aliases rewrite only the phrasing their titles show.
func TestOnePieceAliasesRewriteOnlyTheirPhrasing(t *testing.T) {
	o := onePiece(t)
	for raw, want := range map[string]string{
		"4th Anniversary Campaign Promo": "4th anniversary treasure campaign pack promo",
		"Anniversary Campaign Promo":     "anniversary campaign promo",
		"4th Anniversary Treasure Pack":  "4th anniversary treasure campaign pack",
		"Treasure Pack":                  "treasure pack",
		"Tin Pack Vol. 2":                "tin pack set vol 2",
		"Tin Pack":                       "tin pack",
		"3rd Anniversary Gold":           "sp gold",
		"Round 1 Promotion Pack":         "round 1 promo",
		"Promo Round 1":                  "round 1 promo",
	} {
		if got := o.readBody(raw); got != want {
			t.Errorf("readBody(%q) = %q, want %q", raw, got, want)
		}
	}
}

// A tag is excused only beside the tags its entry names, and never where it
// says who got the card or what makes the copy special, whatever the data
// lists.
func TestOnePieceExcusedTags(t *testing.T) {
	o := &OnePiece{
		specialTags: []*regexp.Regexp{regexp.MustCompile("^winner")},
		excusable: []partLabelTags{
			{tags: []string{"texturedfoil"}, with: []string{"illustrationbox"}},
			{tags: []string{"winnerpack"}, with: []string{"heroinesbattle"}},
		},
	}
	for _, tt := range []struct {
		tag     string
		sibling []string
		want    bool
	}{
		{"texturedfoil", []string{"illustrationbox", "vol1"}, true},
		{"texturedfoil", []string{"vol1"}, false},
		{"winnerpack", []string{"heroinesbattle"}, false},
		{"campaignpack", []string{"anniversarytreasure"}, false},
	} {
		if got := o.excused(tt.tag, tt.sibling); got != tt.want {
			t.Errorf("excused(%q, %v) = %v, want %v", tt.tag, tt.sibling, got, tt.want)
		}
	}
}
