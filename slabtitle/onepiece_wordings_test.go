package slabtitle

import (
	"maps"
	"slices"
	"testing"
)

// Starter Decks 29 and 30 sell their cards as a plain copy and a Full Art one,
// which the houses call "Alt Art" or "Alternate Art" and CGC's label
// "Borderless" (the set_tags of those wordings). An alternate-art wording names
// a parallel where one is sold and the Full Art elsewhere in those sets;
// "Parallel" names only a parallel, and "Borderless" only the Full Art. A title
// naming no such set reads them as before.
func TestOnePieceAltArtIsAStarterDecksFullArt(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2026 One Piece Starter Deck EX Luffy & Ace Alt Art Crocodile #ST30-010 CGC 10 PRISTINE", Matched, 695434, "Foil", ""},
		{"2026 One Piece Starter Deck Egghead Alternate Art Nami #ST29-008 PSA 10", Matched, 671598, "Foil", ""},
		{"2026 One Piece Starter Deck EX Luffy & Ace Full Art Crocodile #ST30-010 PSA 10", Matched, 695434, "Foil", ""},
		{"2026 One Piece Starter Deck Egghead Borderless Nami #ST29-008 CGC 10 PRISTINE", Matched, 671598, "Foil", ""},
		{"2026 One Piece Starter Deck EX Luffy & Ace Borderless Alt Art Marco #ST30-008 CGC 10 PRISTINE", Matched, 695430, "Foil", ""},
		// A parallel, where the set sells one, is still the parallel.
		{"2026 One Piece Starter Deck EX Luffy & Ace SR Alt Art Portgas D. Ace #ST30-007 PSA 10", Matched, 693395, "Foil", ""},
		{"2026 One Piece Starter Deck EX Luffy & Ace Parallel Portgas D. Ace #ST30-007 PSA 10", Matched, 693395, "Foil", ""},
		// "Parallel" is no grader's word for the Full Art: it names no copy of
		// a number sold plain and Full Art, as at the parent.
		{"2026 One Piece Starter Deck Egghead Parallel Nami #ST29-008 PSA 10", Rejected, 0, "", ReasonVariant},
		{"2026 One Piece Starter Deck Egghead Par Nami #ST29-008 PSA 10", Rejected, 0, "", ReasonVariant},
		{"2026 One Piece Starter Deck EX Luffy & Ace Parallel Rare Crocodile #ST30-010 PSA 10", Rejected, 0, "", ReasonVariant},
		// "Borderless" names no parallel: ST30-012 is sold plain and parallel.
		{"2026 One Piece Starter Deck EX Luffy & Ace Borderless Monkey D. Luffy #ST30-012 PSA 10", Rejected, 0, "", ReasonVariant},
		// The plain copy stays the one a silent title cannot choose.
		{"2026 One Piece Starter Deck EX Luffy & Ace Crocodile #ST30-010 PSA 10", Ambiguous, 0, "", ReasonVariant},
	})
	o := onePiece(t)
	// A title naming no such set gets no Full Art of it, and "Borderless"
	// names no copy elsewhere.
	for _, title := range []string{
		"2026 One Piece Promo ROUND1 Pack Alt Art Jinbe #ST29-005 CGC 10 PRISTINE",
		"2026 One Piece Promo Alt Art Jinbe #ST29-005 PSA 10",
		"2022 One Piece Romance Dawn Borderless Nami #OP01-016 PSA 10",
	} {
		got := o.Match(row(title))
		if got.Status == Matched {
			t.Errorf("%q: matched %d, want no match", title, got.ProductID)
		}
	}
}

// Where Starter Decks 29 and 30 sell a number both as a Full Art and as a
// parallel, an alternate-art wording names both and is left ambiguous; "Full
// Art" names the Full Art. The pinned catalog sells no such number, so the
// parallel of ST29-008 below is written for the test.
func TestOnePieceAStarterDecksAltArtNamesBothWhereBothAreSold(t *testing.T) {
	o := onePiece(t)
	fullArt := slices.IndexFunc(o.byNumber["st29008"], func(c *onePieceCard) bool { return c.product == 671598 })
	if fullArt < 0 {
		t.Fatal("ST29-008's Full Art is not indexed")
	}
	parallel := *o.byNumber["st29008"][fullArt]
	card := *parallel.card
	card.PromoTypes = []string{"parallel"}
	parallel.card, parallel.product = &card, 999999999
	withParallel := *o
	withParallel.byNumber = maps.Clone(o.byNumber)
	withParallel.byNumber["st29008"] = append(slices.Clone(o.byNumber["st29008"]), &parallel)
	for _, title := range []string{
		"2026 One Piece Starter Deck Egghead Alt Art Nami #ST29-008 CGC 10 PRISTINE",
		"2026 One Piece Starter Deck Egghead Alternate Art Nami #ST29-008 PSA 10",
	} {
		got := withParallel.Match(row(title))
		if got.Status != Ambiguous || got.Reason != ReasonSeveralCards ||
			!slices.Equal(slices.Sorted(slices.Values(got.Candidates)), []int64{671598, 999999999}) {
			t.Errorf("%q: got %s %s %d %v, want ambiguous several_cards [671598 999999999]",
				title, got.Status, got.Reason, got.ProductID, got.Candidates)
		}
	}
	checkOnePiece(t, &withParallel, []onePieceCase{
		{"2026 One Piece Starter Deck Egghead Full Art Nami #ST29-008 PSA 10", Matched, 671598, "Foil", ""},
	})
	// "Parallel" names the parallel alone, which the site cannot resolve.
	got := withParallel.Match(row("2026 One Piece Starter Deck Egghead Parallel Nami #ST29-008 PSA 10"))
	if !slices.Equal(got.Candidates, []int64{999999999}) {
		t.Errorf("Parallel: got %s %s %d %v, want the parallel alone", got.Status, got.Reason, got.ProductID, got.Candidates)
	}
}

// A deck set's card is filed under the deck it came in (Luffy Deck, Ace Deck),
// a tag a title naming the set may leave unsaid where the set sells the card
// in one deck; a deck the title names must be the card's.
func TestOnePieceADeckSetsCardIsNamedBySetAndNumber(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2026 One Piece Set Sail Deck Set Leader Portgas D. Ace #OP16-001 CGC 10 GEM MINT", Matched, 716428, "Foil", ""},
		{"2026 One Piece Sail Deck Set Ace Deck Leader Portgas D. Ace #OP16-001 CGC 10 PRISTINE", Matched, 716428, "Foil", ""},
		{"2025 One Piece Learn Together Deck Set Nami #OP11-041 PSA 10", Matched, 656678, "Foil", ""},
		{"2025 One Piece Learn Together Luffy Deck #11 Nico Robin #ST21-010 CGC 10 GEM MINT", Matched, 656659, "Normal", ""},
		{"2025 One Piece Learn Together Deck Luffy Deck #17 Nami #OP10-013 CGC 9 MINT", Matched, 656669, "Normal", ""},
		{"2025 One Piece Learn Together Deck Luffy Deck #16 SR Roronoa Zoro #ST21-015 CGC 10 GEM MINT", Matched, 656665, "Normal", ""},
	})
	o := onePiece(t)
	// The place in the deck is no card number (TestOnePieceAPlaceIsNoTitleNumber):
	// the house's number names the card.
	stated := row("2025 One Piece Learn Together Luffy Deck #16 Roronoa Zoro CGC 10 GEM MINT")
	stated.Number = "ST21-015"
	got := o.Match(stated)
	if got.Status != Matched || got.ProductID != 656665 {
		t.Errorf("Luffy Deck #16 stated ST21-015: got %s %s %d, want matched 656665", got.Status, got.Reason, got.ProductID)
	}
	for _, title := range []string{
		// The deck named is not the card's.
		"2025 One Piece Learn Together Zoro Deck Nico Robin #ST21-010 CGC 10 GEM MINT",
		"2026 One Piece Set Sail Deck Set Luffy Deck Leader Portgas D. Ace #OP16-001 CGC 10",
		// No deck set named: the deck is no set.
		"2025 One Piece Luffy Deck Nico Robin #ST21-010 CGC 10 GEM MINT",
	} {
		got := o.Match(row(title))
		if got.Status == Matched {
			t.Errorf("%q: matched %d, want no match", title, got.ProductID)
		}
	}
}

// "Participant" says the copy of an anniversary tournament's card given to
// every player, not its winner's (denying_words): it is read on the copy
// carrying neither, and the winner's copy beside it is no copy the title is
// silent on.
func TestOnePieceAParticipantIsNoWinner(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2026 One Piece Tournament Promo 4th Anniversary Participant Monkey D. Luffy #P-110 CGC 10 GEM MINT", Matched, 712742, "Normal", ""},
		{"2026 One Piece Tournament Promo 4th Anniv. Participant Monkey D. Luffy #P-110 CGC 10 PRISTINE", Matched, 712742, "Normal", ""},
		{"2026 One Piece Promo 4th Anniversary Participation Monkey D. Luffy #P-110 PSA 10", Matched, 712742, "Normal", ""},
		{"2026 One Piece Tournament Promo 4th Anniversary Winner Monkey D. Luffy #P-110 PSA 10", Matched, 712743, "Foil", ""},
		// Silent, the title cannot tell the two.
		{"2026 One Piece Tournament Promo 4th Anniversary Monkey D. Luffy #P-110 PSA 10", Ambiguous, 0, "", ReasonVariant},
	})
	o := onePiece(t)
	for _, title := range []string{
		// The 3rd anniversary's participant copy is not sold: only its winner's.
		"2025 One Piece Promo 3rd Anniversary Participant Monkey D. Luffy #ST01-012 PSA 10",
		"2026 One Piece Promo 4th Anniversary Participant Winner Monkey D. Luffy #P-110 PSA 10",
		// No anniversary named: "Participant" names no copy.
		"2026 One Piece Promo Participant Monkey D. Luffy #P-110 PSA 10",
	} {
		got := o.Match(row(title))
		if got.Status == Matched {
			t.Errorf("%q: matched %d, want no match", title, got.ProductID)
		}
	}
}

// "Anniv." is "Anniversary" wherever it stands (onepiece_aliases.json), which
// reads three titles beyond the participant's P-110 besides the participant's.
func TestOnePieceAnnivIsAnniversary(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		// The Japanese 3rd Anniversary Set's Kuma (680497, secret rare): beside it
		// at OP12-119 are only the English plain copy (643868) and alternate art
		// (643869), which a title saying "Japanese" names neither. "Alt Art" is
		// the anniversary set's own art (promo_art_phrases): no product of the
		// set at that number carries an alternate-art tag.
		{"2025 One Piece Japanese 3rd Anniv. Set SEC Alt Art Bartholomew Kuma #OP12-119 CGC 10 PRISTINE", Matched, 680497, "Foil", ""},
		// The 3rd anniversary winner's Luffy (657798), beside the Tournament
		// Pack Vol. 5 and its winner's pack (519814, 519815), the CS 2024
		// Celebration Pack's (580050), the 3 Brothers Pack's (661882) and the
		// set copies of ST01, ST01's pre-release, OP03 and OP05.
		{"2025 One Piece Promo 3rd Anniv. Winner Monkey D. Luffy #ST01-012 PSA 10", Matched, 657798, "Foil", ""},
	})
	o := onePiece(t)
	// The 3rd anniversary's SP Silver Teach (646572), beside its SP Gold
	// (646573), the Emperors in the New World plain, manga, alternate art and
	// wanted poster copies (597034 to 597037), the 2nd Anniversary Set's
	// (635478) and PRB-02's reprint (656089); the house states the number
	// "093" the title writes "OP09-93".
	teach := row("2025 One Piece Legacy Of Master 3rd Anniv. Silver SP Alt Art Marshall D. Teach #OP09-93 PSA 10")
	teach.Number = "093"
	got := o.Match(teach)
	if got.Status != Matched || got.ProductID != 646572 || got.Printing != "Foil" {
		t.Errorf("%q: got %s %s %d %q, want matched 646572 Foil", teach.Title, got.Status, got.Reason, got.ProductID, got.Printing)
	}
	for _, title := range []string{
		// A rarity or variant the anniversary set's Kuma is not.
		"2025 One Piece Japanese 3rd Anniv. Set SR Alt Art Bartholomew Kuma #OP12-119 CGC 10 PRISTINE",
		"2025 One Piece Japanese 3rd Anniv. Set SEC Manga Bartholomew Kuma #OP12-119 CGC 10 PRISTINE",
		// No language said: the English alternate art is not the set's.
		"2025 One Piece 3rd Anniv. Set SEC Alt Art Bartholomew Kuma #OP12-119 CGC 10 PRISTINE",
	} {
		got := o.Match(row(title))
		if got.Status == Matched {
			t.Errorf("%q: matched %d, want no match", title, got.ProductID)
		}
	}
}

// The houses' wordings of a playmat's volume, the PSA Collectors Club's
// magazine promo, the BVB campaign's match day, the 3rd anniversary's silver,
// the treasure campaign's pack and the Bandai Card Games Fest's season.
func TestOnePieceReadsMoreLabelWordings(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2026 One Piece Promo Official Playmat Limited Volume 4 Roronoa Zoro #OP12-020 PSA 10", Matched, 657221, "Foil", ""},
		{"2026 One Piece Promo Psa Collectors Club Exclusive Dracule Mihawk #OP14-020 CGC 10", Matched, 710762, "Foil", ""},
		{"2025 One Piece X Bvb Collaboration Promo Match Day '25 Monkey D. Luffy #ST13-003 PSA 10", Matched, 624989, "Foil", ""},
		{"2025 One Piece EN BVB x One Piece Match Day '25 #003 Monkey D. Luffy - PSA 10", Matched, 624989, "Foil", ""},
		{"2025 One Piece Carrying On His Will 3rd Anniversary Silver Shanks #OP09-004 PSA 10", Matched, 657443, "Foil", ""},
		{"2026 One Piece Promo 4th Anniversary Treasure SR Charlotte Linlin #ST20-005 CGC 10 PRISTINE", Matched, 714355, "Foil", ""},
		{"2024 One Piece Promo Bandai Card Games Fest Monkey D. Luffy #P-080 PSA 9 MINT", Matched, 580056, "Normal", ""},
		// A volume the catalog's playmat card is not.
		{"2026 One Piece Promo Official Playmat Limited Volume 3 Roronoa Zoro #OP12-020 PSA 10", Ambiguous, 0, "", ReasonVariant},
	})
}

// Data naming a tag no product carries is reported: a variant's set tag no
// product of its set carries, a deck tag, a denying entry's tag.
func TestOnePieceDataTagsAreTheCatalogs(t *testing.T) {
	o := onePiece(t)
	var vocabulary onePieceWords
	err := readData("data/onepiece_words.json", &vocabulary)
	if err != nil {
		t.Fatal(err)
	}
	problems, err := o.checkCatalogTags(vocabulary)
	if err != nil || len(problems) != 0 {
		t.Fatalf("the data's own tags: problems %q, error %v", problems, err)
	}
	variant := vocabulary
	variant.Variants = slices.Clone(variant.Variants)
	variant.Variants[0].SetTags = map[string][]string{"ST-28": {"fullart"}}
	deck := vocabulary
	deck.DeckTags = []string{"usoppdeck"}
	denying := vocabulary
	denying.DenyingWords = slices.Clone(denying.DenyingWords)
	denying.DenyingWords[0].Denies = []string{"winners"}
	for name, bad := range map[string]onePieceWords{"set tag": variant, "deck tag": deck, "denied tag": denying} {
		problems, err := o.checkCatalogTags(bad)
		if err != nil || len(problems) != 1 {
			t.Errorf("%s no product carries: problems %q, error %v", name, problems, err)
		}
	}
}

// The pinned datastore carries every tag of the data: one it no longer
// carries fails here, before a run reads its titles without it.
func TestThePinnedCatalogBearsOutEveryOnePieceTag(t *testing.T) {
	problems := onePiece(t).CatalogProblems()
	if len(problems) != 0 {
		t.Errorf("catalog problems: %q", problems)
	}
}

// The houses' wordings of a Premium Card Collection: "Film Red" without its
// "Edition", "Best Selection Vol. N" with or without the collection's name,
// "Bandai Games Fest '23-'24" and "Live Action". A volume or season is read
// and must be the copy's; a wording that states none, or names a collection
// the catalog does not file a card under, names no copy.
func TestOnePieceReadsPremiumCardCollectionWordings(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2023 One Piece Premium Collection Film Red Alt Art Brook #ST01-011 PSA 10", Matched, 504478, "Foil", ""},
		{"2023 One Piece Premium Card Collection FILM RED Franky #OP01-021 PSA 10", Matched, 504471, "Foil", ""},
		{"2023 One Piece Promo Premium Collection Film Red Alt Art Shanks #P-016 PSA 10", Matched, 504472, "Foil", ""},
		{"2026 One Piece Best Selection Vol.6 Alt Art Otama #OP13-043 PSA 10", Matched, 694878, "Foil", ""},
		{"2026 One Piece PC Best Selection Vol. 6 Alt Art Roronoa Zoro #OP13-037 PSA 10", Matched, 694877, "Foil", ""},
		{"2026 One Piece Premium Best Selection Vol. 6 Alt Art Buggy #OP13-072 PSA 10", Matched, 694879, "Foil", ""},
		{"2025 One Piece Premium Coll. Best Vol. 4 Alt Art Kouzuki Momonosuke #OP10-028 PSA 10", Matched, 649691, "Foil", ""},
		{"2024 One Piece Bandai Games Fest '23-'24 Black Maria #ST04-011 PSA 10", Matched, 564259, "Foil", ""},
		{"2024 One Piece Premium Card Collection Bandai Games Fest 23 To 24 Monkey D. Luffy #P001 PSA 10", Matched, 564250, "Foil", ""},
		{"2024 One Piece Promo Premium Live Action Alt Art Monkey D. Luffy #P-047 PSA 10", Matched, 546710, "Foil", ""},
		{"2024 One Piece Promo Premium Coll. Live Action Edition Alt Art Monkey D. Luffy #P-047 PSA 10", Matched, 546710, "Foil", ""},
		{"2024 One Piece Premium Collection Promo Live Action Ed Monkey D. Luffy #P-055 PSA 10", Matched, 546715, "Foil", ""},
	})
	o := onePiece(t)
	for _, title := range []string{
		// A volume or season the card is not of.
		"2026 One Piece Best Selection Vol.5 Alt Art Otama #OP13-043 PSA 10",
		"2024 One Piece Bandai Games Fest '24-'25 Black Maria #ST04-011 PSA 10",
		// No volume stated.
		"2026 One Piece Promo Premium Card Collection Best Selection Nami #OP15-108 PSA 10",
		// "Premium Best Vol. 2" is the Premium Booster The Best's too.
		"2025 One Piece Promo Premium Best Vol.2 Pirate Foil Monkey D. Luffy #P-075 PSA 10",
		"2025 One Piece Promo Premium Best Vol. 3 Alt Art Monkey D Luffy #P-075 PSA 10",
		// The catalog sells the volume's card only signed.
		"2025 One Piece Premium Collection Best Selection Volume 3 Ryuma #P-072 PSA 10",
		// An alternate art copy of the card is sold apart.
		"2024 One Piece Promo Bandai Card Games Fest '23-'24 Alt Art Monkey D. Luffy #P-001 PSA 10",
		// Without the collection's name, "Film Red" is the Film Red promo's
		// as much as the collection's.
		"2023 One Piece Promo Film Red Shanks #P-016 PSA 10",
		// The catalog files no card under the 25th anniversary collection,
		// nor under a World Tour edition at a leader's number.
		"2022 One Piece Premium Collection 25th Anniversary Manga Alt Art Brook #OP01-022 PSA 10",
		"2022 One Piece Premium Collection 25th Anniversary Alt Art Jinbe #ST01-005 PSA 10",
		"2024 One Piece Premium Collection BCG Fest World Tour Leader Kaido #ST04-001 PSA 10",
	} {
		got := o.Match(row(title))
		if got.Status == Matched {
			t.Errorf("%q: matched %d, want no match", title, got.ProductID)
		}
	}
}
