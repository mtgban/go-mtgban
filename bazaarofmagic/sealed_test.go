package bazaarofmagic

import (
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"

	_ "github.com/mtgban/go-mtgban/matcher/magic"
)

// sealedBackend is a game of one set holding the named products, each under
// its name as uuid; ids gives some of them a store id.
func sealedBackend(game matcher.Game, ids map[string]string, names ...string) *matcher.Backend {
	b := &matcher.Backend{
		Game:           game,
		UUIDs:          map[string]*matcher.CardObject{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets:           map[string]*matcher.Set{"SET": {Name: "Some Set", Code: "SET"}},
	}
	for _, name := range names {
		var identifiers map[string]string
		if ids[name] != "" {
			identifiers = map[string]string{sealedIDName: ids[name]}
		}
		b.AddSealed(name, name, "SET", "", identifiers)
	}
	b.SortSealed()
	b.IndexSets()
	return b
}

func TestSealedMatchProduct(t *testing.T) {
	type listing struct {
		id, title, want string
		via             mtgban.SealedVia
		reason          string
	}
	for game, test := range map[matcher.Game]struct {
		ids      map[string]string
		names    []string
		listings []listing
	}{
		matcher.GameMagic: {
			map[string]string{"Theros Booster Box": "7"},
			[]string{"Theros Booster Box", "Star Trek Bundle"},
			[]listing{
				{"7", "Anything the id names", "Theros Booster Box", mtgban.SealedByID, ""},
				{"8", "Magic: The Gathering - Star Trek Bundle", "Star Trek Bundle", mtgban.SealedByName, ""},
				{"9", "Boosterbox Theros (36 boosters)", "", mtgban.SealedRefused, sealedHoldsOwnID},
				// Loose cards the store packs itself.
				{"10", "Foil Basic Land Pack Kaldheim (40 cards)", "", mtgban.SealedRefused, sealedNotSealed},
				{"11", "Magic: The Gathering - Star Trek: Complete Set", "", mtgban.SealedRefused, sealedNotSealed},
				// Every deck of a release is a product, here one these words do not reach.
				{"12", "Commander 2018 complete set of decks", "", mtgban.SealedRefused, sealedNoMatch},
				{"13", "Booster Morningtide (Italian)", "", mtgban.SealedRefused, sealedLanguage},
			},
		},
		matcher.GamePokemon: {
			nil,
			[]string{
				"Chaos Rising Booster Box", "Mega Evolution Booster Pack", "League Battle Decks [Set of 2]",
				"Scarlet & Violet Premium Checklane Blister [Set of 2]", "Lumiose City Mini Tin [Set of 5]",
			},
			[]listing{
				{"1", "Pokémon: Mega Evolution - Chaos Rising Booster Box (36 boosters)", "Chaos Rising Booster Box", mtgban.SealedByName, ""},
				{"2", "Pokemon - Mega Evolution Booster", "Mega Evolution Booster Pack", mtgban.SealedByName, ""},
				{"3", "Pokémon - Lumiose City Mini Tin (set of 5)", "Lumiose City Mini Tin [Set of 5]", mtgban.SealedByName, ""},
				// Two sets of two, neither of them the one in the catalog.
				{"4", "Pokémon: 30th Celebration - Battle Deck (set of 2)", "", mtgban.SealedRefused, sealedNoMatch},
				{"5", "Pokemon - Scarlet & Violet Journey Together Premium Checklane Blister (set of 2)", "", mtgban.SealedRefused, sealedNoMatch},
				{"6", "Pokémon - Mini Portfolio: Scarlet & Violet Journey Together", "", mtgban.SealedRefused, sealedNotSealed},
				{"7", "Pokémon: Mega Evolution - Chaos Rising Booster Box (36 boosters - Korean)", "", mtgban.SealedRefused, sealedLanguage},
			},
		},
		matcher.GameOnePiece: {
			nil,
			[]string{"Carrying On His Will - Booster Box", "Starter Deck 22: Ace & Newgate"},
			[]listing{
				{"1", "One Piece - Carrying On His Will Boosterbox OP-13 (24 boosters)", "Carrying On His Will - Booster Box", mtgban.SealedByName, ""},
				{"2", "One Piece - Starter Deck: Ace & Newgate ST-22", "Starter Deck 22: Ace & Newgate", mtgban.SealedByName, ""},
				{"3", "One Piece - Starter Deck: Ace & Newgate ST-22 (French)", "", mtgban.SealedRefused, sealedLanguage},
			},
		},
		matcher.GameGundam: {
			nil,
			[]string{"Starter Deck 05: Iron Bloom", "Starter Deck 05: Iron Bloom Display", "Starter Deck 08: Flash of Radiance", "Dual Impact Booster Pack"},
			[]listing{
				{"1", "Gundam Card Game - Dual Impact Starter Deck ST-05: Iron Bloom", "Starter Deck 05: Iron Bloom", mtgban.SealedByName, ""},
				{"2", "Gundam Card Game - Flash of Radiance Starter Deck ST-08", "Starter Deck 08: Flash of Radiance", mtgban.SealedByName, ""},
				{"3", "Gundam Card Game - Dual Impact Booster GD-02", "Dual Impact Booster Pack", mtgban.SealedByName, ""},
			},
		},
	} {
		bom, err := NewScraperSealed(sealedBackend(game, test.ids, test.names...))
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range test.listings {
			got := bom.matchProduct(storeRow{ID: row.id, Title: row.title})
			want := mtgban.SealedMatch{StoreID: row.id, Name: row.title, UUID: row.want, Via: row.via, Reason: row.reason}
			if got != want {
				t.Errorf("%s: got %+v, want %+v", game, got, want)
			}
		}
	}
}

func TestSealedIndexFind(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	index := newSealedIndex(b)

	tests := []struct {
		listing string
		want    string // the datastore's name, or "" for no match
	}{
		{"Magic: The Gathering - Star Trek Play Booster Box (30 boosters)", "Star Trek Play Booster Box"},
		{"Boosterbox Theros (36 boosters)", "Theros Booster Box"},
		{"Fat Pack Journey into Nyx", "Journey into Nyx Fat Pack"},
		{"Commander 2014: Peer Through Time", "Commander 2014 Commander Deck Peer Through Time"},
		{"Duel Decks: Mind vs. Might", "Duel Decks: Mind vs. Might"},
		// A booster of no kind on a set with several is its draft booster.
		{"Booster Throne of Eldraine", "Throne of Eldraine Draft Booster Pack"},
		// The deck, not the kit of the same name.
		{"Magic: The Gathering - Marvel Super Heroes Commander Deck: Avengers Assemble", "Marvel Super Heroes Commander Deck Avengers Assemble"},
		{"Magic: The Gathering - Tarkir: Dragonstorm Prerelease Pack (set of 5)", "Tarkir: Dragonstorm Prerelease Kit Set of 5"},
		{"Magic: The Gathering - Secret Lair Drop Series: Secret Lair x Fallout: Beyond Vault 33 (foil)", "Secret Lair Drop Fallout Beyond Vault 33 Foil"},
		// Two drops whose names are the same words in another order.
		{"Magic: The Gathering - Secret Lair Drop Series: Cats Are Better Than Dogs", "Secret Lair Drop Cats Are Better Than Dogs"},
		{"Magic: The Gathering - Secret Lair Drop Series: Dogs Are Better Than Cats (foil)", "Secret Lair Drop Dogs Are Better Than Cats Rainbow Foil"},
		// The datastore holds neither a Japanese box nor a land pack.
		{"Magic: The Gathering - Final Fantasy Collector Booster Box (12 boosters - Japanese)", ""},
		{"Foil Basic Land Pack Kaldheim (40 cards)", ""},
		// Nor the English box in another language.
		{"Boosterbox Theros (36 boosters - Korean)", ""},
		{"Boosterbox Theros (36 boosters - Italian)", ""},
	}
	for _, test := range tests {
		uuid, found := index.find(test.listing)
		var got string
		if found {
			co, err := b.GetUUID(uuid)
			if err != nil {
				t.Fatal(err)
			}
			got = co.Name
		}
		if got != test.want {
			t.Errorf("%q: got %q, want %q", test.listing, got, test.want)
		}
	}
}
