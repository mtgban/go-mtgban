package games401

import (
	"errors"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"

	_ "github.com/mtgban/go-mtgban/matcher/games"
)

func TestGames401Condition(t *testing.T) {
	for title, want := range map[string]mtgban.Condition{
		"NM":  mtgban.NM,
		"SP":  mtgban.SP,
		"PLD": mtgban.MP,
		"DMG": mtgban.PO,
		"NM-": mtgban.NM,
		"HP+": mtgban.HP,
	} {
		got, err := games401Condition(title)
		if err != nil || got != want {
			t.Errorf("games401Condition(%q) = %s, %v, want %s", title, got, err, want)
		}
	}
}

// Rows read off the live feed of each game whose titles read the way
// TCGplayer writes them, each landing on the number and finish it names.
func TestResolveTCGTitle(t *testing.T) {
	for _, tt := range []struct {
		desc    string
		game    matcher.Game
		product product
		number  string
		finish  string
	}{
		{
			"a reverse holo the feed calls Normal",
			matcher.GamePokemon,
			gameRow("Agatha - 129/198 - Uncommon - Reverse Holo", "Normal", "Pokemon Singles", "TCG_241811"),
			"129", "Reverse Holofoil",
		},
		{
			"a promo whose title writes its number its own way",
			matcher.GamePokemon,
			gameRow("Ampharos - MEP075 - Promo", "Holofoil", "Pokemon Singles", "TCG_694681"),
			"075", "Holofoil",
		},
		{
			"a name TCGplayer spells its own way",
			matcher.GamePokemon,
			gameRow("Drowsee - 32/112 - Uncommon", "Normal", "Pokemon Singles", "TCG_84973"),
			"32", "Normal",
		},
		{
			"a foil the feed calls Normal, which Lorcana prints as Cold Foil",
			matcher.GameLorcana,
			gameRow("99 Puppies - 24/204 - Uncommon (Foil)", "Normal", "Disney Lorcana Singles", "TCG_534480"),
			"24", "Cold Foil",
		},
		{
			"a name carrying a dash, and an edition for a finish",
			matcher.GameYuGiOh,
			gameRow("Adamancipator Crystal - Dragite - MP21-EN229 - Common - 1st Edition", "1st Edition", "Yugioh Singles", "TCG_248932"),
			"MP21-EN229", "1st Edition",
		},
		{
			"a champion's name and title split by a dash",
			matcher.GameRiftbound,
			gameRow("Ahri - Alluring - 066/298 - Rare", "Foil", "Riftbound: League of Legends Singles", "TCG_652842"),
			"66", "Foil",
		},
		{
			"a two-faced token's two numbers",
			matcher.GameRiftbound,
			gameRow("Reflection // Gold - T06 // T05", "Normal", "Riftbound: League of Legends Singles", "TCG_695878"),
			"T6", "Normal",
		},
		{
			"a token naming its back face, numbered where its name brackets a region",
			matcher.GameRiftbound,
			gameRow("Recruit (272) // Buff - 272/298 - Common", "Normal", "Riftbound: League of Legends Singles", "TCG_660170"),
			"272", "Normal",
		},
		{
			"a plain common the feed calls Holofoil",
			matcher.GamePokemon,
			gameRow("Victini - 007/073 - Uncommon", "Holofoil", "Pokemon Singles", "TCG_223003"),
			"7", "Normal",
		},
		{
			"a plain listing the feed calls Reverse Holofoil",
			matcher.GamePokemon,
			gameRow("Misty's Determination - 104/122 - Uncommon", "Reverse Holofoil", "Pokemon Singles", "TCG_111571"),
			"104", "Normal",
		},
		{
			"a print run the title closes on",
			matcher.GamePokemon,
			gameRow("Energy Removal - 92/102 - Common - 1st Edition", "Normal", "Pokemon Singles", "TCG_107089"),
			"92", "1st Edition",
		},
		{
			"a rarity named for its foil, not a finish",
			matcher.GameYuGiOh,
			gameRow("Big Jaws - SP13-EN006 - Starfoil Rare - 1st Edition", "1st Edition", "Yugioh Singles", "TCG_77532"),
			"SP13-EN006", "1st Edition",
		},
		{
			"a print run the store writes for a box set printed in one run",
			matcher.GameYuGiOh,
			gameRow("Merlin - NKRT-EN001 - Platinum Rare - 1st Edition", "1st Edition", "Yugioh Singles", "TCG_94985"),
			"NKRT-EN001", "Limited",
		},
		{
			"a note bracketed after the number",
			matcher.GameOnePiece,
			gameRow("Ice Block Pheasant Peck - OP12-057 (OP12 Release Event) - Common", "Normal", "One Piece Singles", "TCG_649272"),
			"OP12-057", "Normal",
		},
		{
			"a promo whose title spells Non Foil with a space",
			matcher.GameOnePiece,
			gameRow("Nami (Demo Deck 2023) (Non Foil) - OP01-016 - Rare", "Normal", "One Piece Singles", "TCG_602796"),
			"OP01-016", "Normal",
		},
		{
			"a staff copy tagged with its own id",
			matcher.GamePokemon,
			gameRow("Charizard - 11/108 - (Staff) Pre-Release Promo", "Holofoil", "Pokemon Singles", "TCG_126023"),
			"11", "Holofoil",
		},
		{
			"an EB Games promo that also wears a Cosmos Holo sibling",
			matcher.GamePokemon,
			gameRow("Suicune - 026/094 - Promo (EB Games) (Cosmos Holo)", "Reverse Holofoil", "Pokemon Singles", "TCG_671234"),
			"026", "Holofoil",
		},
		{
			"a reverse holo of a product sold in one holo",
			matcher.GamePokemon,
			gameRow("Croagunk - 13/17 - Shattered Reverse Holo", "Normal", "Pokemon Singles", "TCG_84475"),
			"13", "Holofoil",
		},
		{
			"an energy's type spelled out where the datastore letters it",
			matcher.GamePokemon,
			gameRow("Bubbly Water Energy - 084/086 - Rare - Reverse Holo", "Normal", "Pokemon Singles", "TCG_693458"),
			"084", "Reverse Holofoil",
		},
		{
			"a product tagged with another card's id",
			matcher.GamePokemon,
			product{
				ID:          7801740394683,
				DisplayName: "Potion (Latias) - 08/10 - Common",
				Finish:      "Normal",
				Tags:        []string{"TCG_85239"},
				ProductType: "Pokemon Singles",
			},
			"8", "Normal",
		},
		{
			"a one-off copy with no tag, graded at the end of its title",
			matcher.GameRiftbound,
			oneOff("Akali - Rogue Assassin (Signature) - 189*/166 - Showcase - SP", "Foil"),
			"189*", "Foil",
		},
		{
			"a misprint the datastore files as one",
			matcher.GameYuGiOh,
			gameRow("Effect Veiler (Unlimited Misprint) - SDWD-EN018 - Common - Unlimited", "Unlimited", "Yugioh Singles", "TCG_618795"),
			"SDWD-EN018", "Unlimited",
		},
		{
			"a starter deck's rainbow foil, which the datastore files as Holofoil",
			matcher.GameLorcana,
			gameRow("Judy Hopps (Uncovering Clues) - 156/204 - Super Rare (Whispers in the Well Starter Deck Rainbow Foil)", "Normal", "Disney Lorcana Singles", "TCG_653916"),
			"156", "Holofoil",
		},
		{
			"a signed one-off copy named with its set",
			matcher.GameRiftbound,
			oneOff("Lillia, Bashful Bloom (Signature) - Unleashed - 230*/219 - Showcase - NM-", "Foil"),
			"230*", "Foil",
		},
		{
			"a token whose title brackets its number inside the name",
			matcher.GameGundam,
			gameRow("Gundam (T-001) Token - T-001 - Common", "Normal", "Gundam Card Game Singles", "TCG_643280"),
			"T-001", "Normal",
		},
	} {
		// A subtest each, so a job carrying one game's datastore skips the
		// other games' rows and still runs its own.
		t.Run(tt.desc, func(t *testing.T) {
			b := gametest.Backend(t, tt.game)
			g, err := NewScraper(b)
			if err != nil {
				t.Fatal(err)
			}
			cardID, err := g.resolve(tt.product)
			if err != nil {
				t.Fatal(err)
			}
			co, err := b.GetUUID(cardID)
			if err != nil {
				t.Fatal(err)
			}
			if !numbersAgree(co.Number, tt.number) || co.Finish != matcher.FinishSlug(tt.finish) {
				t.Errorf("landed %s %s %s, want %s %s", co.SetCode, co.Number, co.Finish, tt.number, tt.finish)
			}
		})
	}
}

// oneOff is a copy the store lists alone: one variant, no TCG_ tag.
func oneOff(display, finish string) product {
	return product{
		DisplayName: display,
		Finish:      finish,
		ProductType: "Riftbound: League of Legends Singles",
		Variants:    []variant{{Title: "Default Title", SKU: "RFB-999-023", Price: 1750, Available: true}},
	}
}

func gameRow(display, finish, productType string, tags ...string) product {
	return product{
		DisplayName: display,
		Finish:      finish,
		Tags:        tags,
		ProductType: productType,
	}
}

// Rows whose id names another printing than the title, or a printing the
// datastore does not keep, are refused, and a language copy it does not
// carry is unsupported.
func TestResolveTCGTitleRefusals(t *testing.T) {
	for _, tt := range []struct {
		desc        string
		game        matcher.Game
		product     product
		unsupported bool
	}{
		{
			// The id is the BPW2 printing's; the title writes WGRT's number,
			// a set TCGplayer never listed.
			"a set-coded number naming a set the datastore never had",
			matcher.GameYuGiOh,
			gameRow("Playful Possum - WGRT-EN033 - Common - Limited Edition", "1st Edition", "Yugioh Singles", "TCG_78889"),
			true,
		},
		{
			// The id is Dark Magician's LOB printing; LCYW-EN001 is a number
			// the datastore holds.
			"a set-coded number of a set the datastore holds",
			matcher.GameYuGiOh,
			gameRow("Dark Magician - LCYW-EN001 - Secret Rare - 1st Edition", "1st Edition", "Yugioh Singles", "TCG_21876"),
			false,
		},
		{
			// A name carrying a dash still finds its own printings.
			"a set-coded number of a dashed name the datastore holds",
			matcher.GameYuGiOh,
			gameRow("\"Infernoble Arms - Durendal\" - MP21-EN136 - Common - 1st Edition", "1st Edition", "Yugioh Singles", "TCG_218949"),
			false,
		},
		{
			// The id's artwork is sold in 1st Edition alone; MFC-105 sells
			// Unlimited as the reprint artwork.
			"a print run another printing at the number is sold in",
			matcher.GameYuGiOh,
			gameRow("Dark Paladin (1st Edition Artwork) - MFC-105 - Ultra Rare - Unlimited", "Unlimited", "Yugioh Singles", "TCG_21879"),
			false,
		},
		{
			// The id is Charizard VSTAR's BRS 018; the title writes 017.
			"a title naming the neighbouring card at its own number",
			matcher.GamePokemon,
			gameRow("Charizard V - 017/172 - Ultra Rare", "Holofoil", "Pokemon Singles", "TCG_257293"),
			false,
		},
		{
			// The datastore keeps this promo as a plain printing alone.
			"a holo title whose id names a plain-only printing",
			matcher.GamePokemon,
			gameRow("Keldeo - BW60 - Holo Promo", "Normal", "Pokemon Singles", "TCG_96885"),
			false,
		},
		{
			"a prerelease tagged with its staff copy's id",
			matcher.GamePokemon,
			gameRow("Charizard - 11/108 - Pre-Release Promo", "Holofoil", "Pokemon Singles", "TCG_126023"),
			false,
		},
		{
			"a staff copy tagged with the plain copy's id",
			matcher.GamePokemon,
			gameRow("Tropius - 5/101 - Promo (Staff National Championships 2013-14)", "Normal", "Pokemon Singles", "TCG_227404"),
			false,
		},
		{
			"a staff copy the datastore holds no row for, tagged with the plain copy's id",
			matcher.GamePokemon,
			gameRow("Exploud - 3/106 - Promo (Staff National Championships)", "Normal", "Pokemon Singles", "TCG_251243"),
			false,
		},
		{
			// The name and variants land VEN 189*, the title writes 188*.
			"a one-off copy whose number the wording lands elsewhere",
			matcher.GameRiftbound,
			oneOff("Akali - Rogue Assassin (Signature) - 188*/166 - Showcase - SP", "Foil"),
			false,
		},
		{
			// The name lands TP4-002, the title brackets TP2.
			"a one-off copy whose set the wording lands elsewhere",
			matcher.GameYuGiOh,
			oneOff("Morphing Jar - Tournament Pack 2 (TP2) - SP", "Normal"),
			false,
		},
		{
			"a one-off copy stating no grade",
			matcher.GameRiftbound,
			oneOff("Ziggs - Hexplosives Expert (Signature) - 169*/167 - Showcase", "Foil"),
			false,
		},
		{
			"a Chinese promo the datastore carries in English alone",
			matcher.GameGundam,
			gameRow("EX Resource (EXRP-014) (GAMA Expo 2026) (Chinese) - EXRP-014 - Promo", "Holofoil", "Gundam Card Game Singles", "TCG_681981"),
			true,
		},
		{
			"a Chinese card tagged with an id the datastore does not know",
			matcher.GamePokemon,
			gameRow("Taipei's Pikachu (Chinese) - 057/SV-P - Promo", "Holofoil", "Pokemon Singles", "TCG_587815"),
			true,
		},
		{
			"a Japanese promo the datastore holds, tagged with an id it does not know",
			matcher.GameOnePiece,
			gameRow("Monkey.D.Luffy (Japanese) - P-159 - 29th Anniversary Edition Promo - Sealed", "", "One Piece Singles", "TCG_999999999"),
			false,
		},
		{
			"an untagged row the datastore holds without a TCGplayer id",
			matcher.GameYuGiOh,
			gameRow("Barrel Dragon - DL1-E002 - Super Rare", "Unlimited", "Yugioh Singles"),
			false,
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			b := gametest.Backend(t, tt.game)
			g, err := NewScraper(b)
			if err != nil {
				t.Fatal(err)
			}
			_, err = g.resolve(tt.product)
			switch {
			case err == nil:
				t.Error("landed")
			case tt.unsupported != errors.Is(err, matcher.ErrUnsupported):
				t.Errorf("%v, want unsupported %v", err, tt.unsupported)
			}
		})
	}
}
