package slabtitle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// The houses write words beside a card that say nothing of which product it
// is: "FUR" (and "Futuristic Rare") for the 30th Celebration Futuristic Rares,
// "English" for a card printed in English, and the tin or value pack the
// catalog files a promo as coming from ("EX Collector's Window Tin", "EX
// Series Value Pack"). They also list Action Flipz and Artbox lenticulars,
// which are no card of the game. These are house words (house_harmless_words,
// house_rarity_words, house_trait_words, house_rejects): the house reading
// reads them, the marketplace never. Every title below is a real Alt or
// Fanatics Collect title of 2026 with the number and year the house stated
// beside it, unless its comment says it is written for the test.

func TestPokemonReadsTheHousesHarmlessWords(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct {
		title, number string
		year          int
		product       int64
		printing      string
	}{
		// 30th Celebration Mewtwo ex #157 and Mew ex #158 are Futuristic Rares.
		{"2026 Pokemon 30th Celebration FUR Mewtwo Ex #157 CGC 10 GEM MINT", "157", 0, 696687, finishHolofoil},
		{"2026 Pokemon 30th Celebration FUR Mew ex #158 CGC 10 PRISTINE", "158", 2026, 696688, finishHolofoil},
		{"2026 Pokemon 30th Celebration Futuristic Rare Mewtwo Ex #157 PSA 9", "157", 2026, 696687, finishHolofoil},
		{"2026 Pokemon 30th Celebration Futuristic Rare Mew Ex #158 PSA 10", "158", 2026, 696688, finishHolofoil},
		{"2003 Ex Dragon English Reverse Holo Geodude #55 PSA 10", "55", 2003, 85687, "Reverse Holofoil"},
		{"2004 Ex Hidden Legends English Reverse Holo Machoke #41 PSA 9", "41", 2004, 86978, "Reverse Holofoil"},
		{"2005 Black Star Promos - Nintendo English Holo Celebi #029 PSA 9", "029", 2005, 84145, finishHolofoil},
		// The EX Collector's Window Tins' Moltres ex and Articuno ex, and the
		// EX Series Value Pack's Ludicolo: the catalog files each as from that
		// product (its promo type) and sells it as no other product.
		{"2005 Pokemon Black Star Promo EX Collector's Window Tin Holo Moltres Ex #31 CGC 8.5 NM-MT+", "031", 0,
			87567, finishHolofoil},
		{"2005 Pokemon EX Black Star Promo Collector's Window Tin Articuno Ex #32 CGC 5.5 EX+", "032", 2005,
			83655, finishHolofoil},
		{"2004 Pokemon Black Star Promo EX Series Value Pack Ludicolo #20 CGC 9 MINT", "020", 2004,
			86896, finishHolofoil},
	} {
		got := p.Match(stated(tt.title, tt.number, tt.year))
		if got.Status != Matched || got.ProductID != tt.product || got.Printing != tt.printing {
			t.Errorf("%q #%s: got %s %d %q (%s %v), want matched %d %q", tt.title, tt.number,
				got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.product, tt.printing)
		}
	}
}

func TestPokemonKeepsRefusingWhatTheHousesHarmlessWordsLeaveOpen(t *testing.T) {
	p := pokemon(t)
	for _, tt := range []struct {
		name, title, number string
		year                int
		status              Status
		reason              string
	}{
		// What refuses it is a Zapdos ex in Jumbo Cards (#049, a Scarlet &
		// Violet-era jumbo, not the tin's card): the rule reads any copy of the
		// name in a set of copies, stricter than the tin's card's own copies,
		// and this miss is its cost, by design.
		{"jumbo of the name", "2005 Pokemon Black Star Promo Ex Collector's Window Tin Zapdos Ex #33 CGC 8.5 NM-MT+",
			"033", 0, Ambiguous, ReasonUnexplained},
		// Written for the test: "FUR" names no card but a Futuristic Rare.
		{"fur on another rarity", "2015 Pokemon XY BREAKthrough FUR Full Art Mewtwo EX #157 PSA 10", "157", 2015,
			Ambiguous, ReasonUnexplained},
		// Written for the test: the catalog files Suicune #30 as from the EX
		// Collector's Carry Tin, not the window tin.
		{"window tin on another promo", "2005 Pokemon Black Star Promo EX Collector's Window Tin Holo Suicune #30 PSA 9",
			"030", 2005, Ambiguous, ReasonUnexplained},
		// Written for the test, the three below: "English" beside another
		// language stays that language's; "Non" or "Not" before it is a word
		// left over.
		{"english and japanese", "2002 Pokemon Expedition English/Japanese Vulpix #136 PSA 10", "136", 2002,
			Rejected, ReasonLanguage},
		{"non english", "2002 Pokemon Expedition Non-English Vulpix #136 PSA 10", "136", 2002,
			Ambiguous, ReasonUnexplained},
		{"not english", "2002 Pokemon Expedition Not English Vulpix #136 PSA 10", "136", 2002,
			Ambiguous, ReasonUnexplained},
		// A real Alt title: "Twm En" stays.
		{"set code", "2024 Twilight Masquerade - Twm En English Buddy Buddy Poffin #223 PSA 9", "223", 2024,
			Ambiguous, ReasonUnexplained},
		{"japanese", "2026 Pokemon Japanese 30th Celebration Futuristic Rare Mew Ex #135 TAG 10", "135", 2026,
			Rejected, ReasonLanguage},
		// Action Flipz and Artbox lenticulars are no card of the game.
		{"flipz", "1999 Pokemon Action Flipz Series 1 Artbox Seel Dewgong #37 CGC 5.5 EX+", "37", 0,
			Rejected, ReasonNonSetProduct},
		{"artbox", "1999 Pokemon Artbox Action Flipz Series 1 Ditto #67 CGC 5.5 EX+", "67", 0,
			Rejected, ReasonNonSetProduct},
		{"flipz premier", "1999 Pokemon Action Flipz Premier Edition Artbox Squirtle Wartortle #38 CGC 5.5 EX+", "38", 0,
			Rejected, ReasonNonSetProduct},
	} {
		got := p.Match(stated(tt.title, tt.number, tt.year))
		if got.Status != tt.status || got.Reason != tt.reason {
			t.Errorf("%s: %q: got %s %s %d %v, want %s %s", tt.name, tt.title, got.Status, got.Reason,
				got.ProductID, got.Candidates, tt.status, tt.reason)
		}
	}
}

func TestPokemonHouseTraitWordsReachOnlyALoneProduct(t *testing.T) {
	// A house trait word explains a word only on a card of its promo type
	// that the catalog sells as one product: no other product of the name and
	// number in any set, oversized ones included, none of the name in a set
	// of copies (house_copy_sets: Blister Exclusives, Jumbo Cards,
	// Miscellaneous Cards & Products) and no stamped copy of the name in any set. Every card the words can reach is listed; a
	// catalog adding a copy of one, or a card of the type, fails here.
	p := pokemon(t)
	if len(p.houseTraits) == 0 {
		t.Fatal("the house matcher holds no house trait words")
	}
	var reached, refused []string
	for _, card := range p.cardsOnce() {
		for _, promoType := range card.card.PromoTypes {
			named := p.houseTraits[promoType]
			if len(named) == 0 {
				continue
			}
			left := p.unexplained(card.name+" "+named[0], card.name+" "+named[0], card)
			line := fmt.Sprintf("%s #%s %d", card.name, card.number, card.product)
			switch {
			case p.loneProduct(card) && len(left) == 0:
				reached = append(reached, line)
			case !p.loneProduct(card) && len(left) > 0:
				refused = append(refused, line)
			default:
				t.Errorf("%s: lone %v, leaves %v", line, p.loneProduct(card), left)
			}
		}
	}
	slices.Sort(reached)
	slices.Sort(refused)
	if want := []string{"articuno ex #32 83655", "ludicolo #20 86896", "moltres ex #31 87567"}; !slices.Equal(reached, want) {
		t.Errorf("house trait words reach %v, want %v", reached, want)
	}
	if want := []string{"zapdos ex #33 90724"}; !slices.Equal(refused, want) {
		t.Errorf("house trait words refused on %v, want %v", refused, want)
	}
}

func TestPokemonHouseRarityWordsReachOnlyTheirRarity(t *testing.T) {
	// "FUR" explains a word only on a card the catalog calls a Futuristic
	// Rare and sells as one product of its name and number in its set: the
	// 30th Celebration Mewtwo ex and Mew ex and the Mega Evolution Energies'
	// 30th Celebration energies. A catalog adding one fails here.
	p := pokemon(t)
	if len(p.houseRarities) == 0 {
		t.Fatal("the house matcher holds no house rarity words")
	}
	var reached []string
	for _, card := range p.cardsOnce() {
		left := p.unexplained(card.name+" fur", card.name+" fur", card)
		if slices.Contains(left, "fur") {
			continue
		}
		if !p.soleInSet(card) {
			t.Errorf("%s #%s %d: fur explained on a card with a copy in its set", card.name, card.number, card.product)
		}
		reached = append(reached, fmt.Sprintf("%s #%s", card.card.SetCode, card.number))
	}
	slices.Sort(reached)
	want := []string{"30C #157", "30C #158", "MEE #10", "MEE #11", "MEE #12", "MEE #13", "MEE #14", "MEE #15",
		"MEE #16", "MEE #9"}
	if !slices.Equal(reached, want) {
		t.Errorf("\"fur\" is explained on %v, want %v", reached, want)
	}
}

func TestPokemonHouseRejectsNameNoCard(t *testing.T) {
	// No card or set of the catalog holds a house reject phrase.
	p := pokemon(t)
	if len(p.houseRejects) == 0 {
		t.Fatal("the house matcher holds no house reject phrases")
	}
	for _, card := range p.cardsOnce() {
		for _, phrase := range p.houseRejects {
			if hasPhrase(card.name, phrase) || hasPhrase(card.set, phrase) ||
				strings.Contains(strings.ReplaceAll(card.name+" "+card.set, " ", ""), strings.ReplaceAll(phrase, " ", "")) {
				t.Errorf("%q names %s #%s of %s", phrase, card.name, card.number, card.set)
			}
		}
	}
}

func TestPokemonMarketDoesNotReadTheHousesHarmlessWords(t *testing.T) {
	// The marketplace's matcher holds none of the house words; a seller's
	// title keeps the verdict a matcher with none of them gives it.
	p := pokemon(t)
	market, err := NewPokemonMarket(p)
	if err != nil {
		t.Fatal(err)
	}
	m := market.pokemon
	if len(m.houseHarmless) != 0 || len(m.houseRarities) != 0 || len(m.houseTraits) != 0 || len(m.houseRejects) != 0 {
		t.Errorf("the marketplace's matcher holds house words %v %v %v %v",
			m.houseHarmless, m.houseRarities, m.houseTraits, m.houseRejects)
	}
	bare := *p
	bare.houseHarmless, bare.houseRarities, bare.houseTraits, bare.houseRejects = nil, nil, nil, nil
	bare.housed = nil
	plain, err := NewPokemonMarket(&bare)
	if err != nil {
		t.Fatal(err)
	}
	// Seller-style titles, written for the test.
	for _, title := range []string{
		"Pokemon 30th Celebration Mewtwo ex FUR 157/128 PSA 10",
		"Pokemon 30th Celebration Mew ex FUR PSA 10",
		"Pokemon Expedition Dragonite English 43/165 PSA 9",
		"Pokemon EX Collector's Window Tin Moltres ex Promo #31 PSA 9",
		"Pokemon Action Flipz Artbox Seel Dewgong PSA 9",
	} {
		r := Row{Kind: "listing", Source: "ebay", ID: "x", Game: "pokemon", Title: title}
		got, want := market.Match(r), plain.Match(r)
		if got.Status != want.Status || got.Reason != want.Reason || got.ProductID != want.ProductID ||
			!slices.Equal(got.Candidates, want.Candidates) {
			t.Errorf("%q: got %s %s %d %v, without the house words %s %s %d %v", title,
				got.Status, got.Reason, got.ProductID, got.Candidates, want.Status, want.Reason, want.ProductID,
				want.Candidates)
		}
	}
}

// cardOfProduct answers the indexed card of a product.
func cardOfProduct(t *testing.T, p *Pokemon, product int64) *pokemonCard {
	t.Helper()
	for _, card := range p.cardsOnce() {
		if card.product == product {
			return card
		}
	}
	t.Fatalf("no card of product %d", product)
	return nil
}

func TestPokemonHouseTraitWordsStopAtAStampedCopyInAnySet(t *testing.T) {
	// A stamped copy is a promo type of the catalog's (stamped_copies), not a
	// set: it files them in Battle Academy, Miscellaneous Cards & Products,
	// Jumbo Cards, SM Promos, Deck Exclusives and other sets. A stamped copy
	// of a card's name in any set makes it no lone product, so the tin's words
	// stay left over. The stamped Moltres ex of SM Promos below is written for
	// the test: the catalog sells none.
	p := pokemon(t)
	moltres := cardOfProduct(t, p, 87567)
	named := p.houseTraits["excollectorswindowtins"]
	if len(named) == 0 || !p.loneProduct(moltres) {
		t.Fatalf("the window tin's Moltres ex #31 is no lone product, or the tin has no words (%v)", named)
	}
	withCopy := *p
	withCopy.byNumber = maps.Clone(p.byNumber)
	withCopy.byNumber["sm999"] = []*pokemonCard{{
		card:     &matcher.Card{Name: "Moltres ex", Number: "SM999", PromoTypes: []string{p.stampType}},
		name:     moltres.name,
		set:      "sm promos",
		promoSet: true,
		product:  -1,
		number:   "sm999",
	}}
	if withCopy.loneProduct(moltres) {
		t.Error("a stamped Moltres ex of SM Promos leaves the window tin's Moltres ex a lone product")
	}
	text := moltres.name + " " + named[0]
	left := withCopy.unexplained(text, text, moltres)
	if len(left) == 0 {
		t.Errorf("%q: the tin's words are explained beside a stamped copy of the name", text)
	}
}

func TestPokemonHouseCopySetsNameCatalogSets(t *testing.T) {
	// Each house copy set names a set of the catalog, and the pinned catalog
	// bears every house word out: the matcher reports no problem with them.
	p := pokemon(t)
	problems := p.CatalogProblems()
	if len(problems) != 0 {
		t.Errorf("the pinned catalog: problems %q, want none", problems)
	}
	for _, copySet := range p.houseCopySets {
		named := func(card *pokemonCard) bool { return hasPhrase(card.set, copySet) }
		if !slices.ContainsFunc(p.cardsOnce(), named) {
			t.Errorf("house copy set %q names no set of the catalog", copySet)
		}
	}
}

// pokemonWithCards answers a Pokemon matcher over a copy of the pinned catalog
// whose every set's cards change gives.
func pokemonWithCards(t *testing.T, change func(set *matcher.Set, cards []matcher.Card) []matcher.Card) *Pokemon {
	t.Helper()
	b := gametest.Backend(t, matcher.GamePokemon)
	copied := *b
	copied.Sets = maps.Clone(b.Sets)
	for code, set := range b.Sets {
		changed := *set
		changed.Cards = change(set, slices.Clone(set.Cards))
		copied.Sets[code] = &changed
	}
	p, err := NewPokemon(&copied)
	if err != nil {
		t.Fatalf("a changed catalog: %v", err)
	}
	return p
}

func TestHouseWordsTheCatalogNoLongerBearsOutAreReportedAndNotRead(t *testing.T) {
	// A datastore with no card of a house rarity or promo type, or with no set
	// a house copy set names, does not stop the matcher: the words that rest on
	// it explain nothing (a copy set gone turns every trait word off, as
	// loneProduct cannot be trusted without it), and each is reported.
	windowTin := stated("2005 Pokemon Black Star Promo EX Collector's Window Tin Holo Moltres Ex #31 CGC 8.5 NM-MT+",
		"031", 0)
	fur := stated("2026 Pokemon 30th Celebration FUR Mewtwo Ex #157 CGC 10 GEM MINT", "157", 0)
	pikachuRare := stated("2026 Pokemon 30th Celebration Pikachu Rare #28 Pikachu #50 CGC 10 GEM MINT", "050", 2026)
	for _, tt := range []struct {
		name   string
		change func(set *matcher.Set, cards []matcher.Card) []matcher.Card
		// problems are the words each problem names, in order.
		problems []string
		// unread is a title the change leaves unmatched.
		unread Row
	}{
		{"no Futuristic Rare", rarityTo("Futuristic Rare", "Ultra Rare"), []string{"house_rarity_words"}, fur},
		{"no Pikachu Rare", rarityTo("Pikachu Rare", "Rare"),
			[]string{"house_rarity_words", "house_series_numbers"}, pikachuRare},
		{"no window tin promo", func(_ *matcher.Set, cards []matcher.Card) []matcher.Card {
			for i := range cards {
				cards[i].PromoTypes = slices.DeleteFunc(slices.Clone(cards[i].PromoTypes), func(promoType string) bool {
					return promoType == "excollectorswindowtins"
				})
			}
			return cards
		}, []string{"house_trait_words"}, windowTin},
		{"no Jumbo Cards", func(set *matcher.Set, cards []matcher.Card) []matcher.Card {
			if set.Name == "Jumbo Cards" {
				return nil
			}
			return cards
		}, []string{"house_copy_sets"}, windowTin},
	} {
		p := pokemonWithCards(t, tt.change)
		problems := p.CatalogProblems()
		if len(problems) != len(tt.problems) {
			t.Errorf("%s: problems %q, want %d", tt.name, problems, len(tt.problems))
			continue
		}
		for i, named := range tt.problems {
			if !strings.Contains(problems[i], named) {
				t.Errorf("%s: problem %q, want one naming %s", tt.name, problems[i], named)
			}
		}
		got := p.Match(tt.unread)
		if got.Status == Matched {
			t.Errorf("%s: %q matched %d", tt.name, tt.unread.Title, got.ProductID)
		}
		market, err := NewPokemonMarket(p)
		if err != nil {
			t.Fatalf("%s: the marketplace's matcher: %v", tt.name, err)
		}
		reported := market.CatalogProblems()
		if len(reported) != 0 {
			t.Errorf("%s: the marketplace reports %q, which concern the house reading only", tt.name, reported)
		}
	}
	// A copy set gone, no trait word is read.
	p := pokemonWithCards(t, func(set *matcher.Set, cards []matcher.Card) []matcher.Card {
		if set.Name == "Jumbo Cards" {
			return nil
		}
		return cards
	})
	if len(p.houseTraits) != 0 {
		t.Errorf("no Jumbo Cards: trait words %v still read", p.houseTraits)
	}
}

// rarityTo answers a change of every card of one rarity to another.
func rarityTo(from, to string) func(*matcher.Set, []matcher.Card) []matcher.Card {
	return func(_ *matcher.Set, cards []matcher.Card) []matcher.Card {
		for i := range cards {
			if matcher.RarityName(cards[i].Rarity) == matcher.RarityName(from) {
				cards[i].Rarity = matcher.RarityName(to)
			}
		}
		return cards
	}
}

func TestPokemonHouseRarityWordsNeedTheSetGate(t *testing.T) {
	// "FUR" is read where its card is the one product of its name and number
	// in its set (soleInSet), a check weaker than loneProduct: the Mega
	// Evolution Energies' eight Futuristic Rare energies (#9 to #16) have
	// copies of the same name and number in Scarlet & Violet Energies, the
	// Prize Pack Series Cards and (#9, #10, #12, #15) 2024 World Championship
	// Decks, none a Futuristic Rare. What keeps a twin from being matched is
	// that the word is explained only on a card of its rarity, and that the
	// set gate (resolve) refuses a title whose set it cannot read before the
	// leftover-word check (choose) reads the word on one card: without that
	// refusal, "2026 Pokemon FUR Basic Fire Energy #10" matches the Mega
	// Evolution Energies' Fire Energy, its year leaving that card alone.
	// Written for the test.
	p := pokemon(t)
	for _, tt := range []struct {
		name, title, number string
		year                int
		status              Status
		reason              string
		product             int64
	}{
		{"no set", "2026 Pokemon FUR Basic Fire Energy #10 PSA 10", "10", 2026, Rejected, ReasonNoSetOverlap, 0},
		{"a twin's set, unread", "2024 Pokemon Scarlet Violet Energies FUR Basic Fire Energy #10 PSA 10", "10", 2024,
			Rejected, ReasonNoSetOverlap, 0},
		{"no set, another rarity", "Pokemon FUR Mewtwo EX #157 PSA 10", "157", 0, Rejected, ReasonNoSetOverlap, 0},
		// Scarlet & Violet Energies' Fire Energy #10 is no Futuristic Rare:
		// "FUR" is left over on it.
		{"a twin's set", "2024 Pokemon Scarlet & Violet Energies FUR Basic Fire Energy #10 PSA 10", "10", 2024,
			Ambiguous, ReasonUnexplained, 0},
		{"its own set", "2026 Pokemon Mega Evolution Energies FUR Basic Fire Energy #10 PSA 10", "10", 2026,
			Matched, "", 713249},
	} {
		got := p.Match(stated(tt.title, tt.number, tt.year))
		if got.Status != tt.status || got.Reason != tt.reason || got.ProductID != tt.product {
			t.Errorf("%s: %q: got %s %s %d %v, want %s %s %d", tt.name, tt.title, got.Status, got.Reason,
				got.ProductID, got.Candidates, tt.status, tt.reason, tt.product)
		}
	}
}

// cardsOnce answers every indexed card once, by product.
func (p *Pokemon) cardsOnce() []*pokemonCard {
	seen := map[int64]bool{}
	var out []*pokemonCard
	for _, number := range slices.Sorted(maps.Keys(p.byNumber)) {
		for _, card := range p.byNumber[number] {
			if !seen[card.product] {
				seen[card.product] = true
				out = append(out, card)
			}
		}
	}
	return out
}
