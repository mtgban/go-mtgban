package shopify

import "github.com/mtgban/go-mtgban/matcher"

// store is one shop. Adding a shop that spells its stock like another takes
// a row here and one per game in the workflow table.
type store struct {
	// key is the name the scraper registers under.
	key       string
	name      string
	shorthand string
	country   string
	url       string

	// games are the searches selecting the shop's singles of each game.
	games map[matcher.Game]string

	// read reads its Magic listings, readGame those of every other game.
	read     format
	readGame gameFormat
}

// gameFormat reads one variant's listing of a game that is not Magic.
type gameFormat func(game matcher.Game, p product, v variant) (listing, bool)

// The searches of shops that name a product type after the game.
const (
	mtgSingles         = "product_type:'MTG Single'"
	lorcanaSingles     = "product_type:'Lorcana Single'"
	onePieceSingles    = "product_type:'One Piece Single'"
	yugiohSingles      = "product_type:'Yugioh Single'"
	fleshBloodSingles  = "product_type:'Flesh And Blood Single'"
	pokemonSingles     = "product_type:'Pokemon Single'"
	cardCompanionMagic = "product_type:'Singles' AND tag:'Magic'"
)

// vendorSingles is the search of shops that name the game as the vendor.
func vendorSingles(productType, vendor string) string {
	return "product_type:'" + productType + "' AND vendor:'" + vendor + "'"
}

var stores = []store{
	{
		key: "astralgames", name: "Astral Comics & Games", shorthand: "ASTRAL",
		url: "https://www.astralgamesonline.com",
		games: map[matcher.Game]string{
			matcher.GameMagic: mtgSingles,
		},
		read: binderPOS,
	},
	{
		key: "axionnow", name: "Axion Now", shorthand: "AXION", country: "GB",
		url: "https://axionnow.com",
		games: map[matcher.Game]string{
			matcher.GameMagic:     cardCompanionMagic,
			matcher.GameLorcana:   vendorSingles("Singles", "Disney Lorcana"),
			matcher.GameRiftbound: vendorSingles("Singles", "Riftbound"),
		},
		read: cardCompanion, readGame: companionGame,
	},
	{
		key: "fusiongaming", name: "Fusion Gaming", shorthand: "FUSION", country: "CA",
		url: "https://fusiongamingonline.com",
		games: map[matcher.Game]string{
			matcher.GameMagic:         mtgSingles,
			matcher.GameFleshAndBlood: fleshBloodSingles,
			matcher.GameLorcana:       lorcanaSingles,
			matcher.GamePokemon:       pokemonSingles,
			matcher.GameRiftbound:     "product_type:'Riftbound Single'",
			matcher.GameYuGiOh:        yugiohSingles,
		},
		read: binderPOS, readGame: bracketGame,
	},
	{
		key: "gametheory", name: "Game Theory", shorthand: "GTHEORY",
		url: "https://shop.gametheorystore.com",
		games: map[matcher.Game]string{
			matcher.GameMagic: mtgSingles,
		},
		read: binderPOS,
	},
	{
		key: "gamezilla", name: "Gamezilla", shorthand: "GZILLA", country: "CA",
		url: "https://gamezilla.ca",
		games: map[matcher.Game]string{
			matcher.GameMagic:    mtgSingles,
			matcher.GameLorcana:  lorcanaSingles,
			matcher.GameOnePiece: onePieceSingles,
			matcher.GamePokemon:  pokemonSingles,
			matcher.GameYuGiOh:   yugiohSingles,
		},
		read: binderPOS, readGame: bracketGame,
	},
	{
		key: "hairyt", name: "Hairy Tarantula", shorthand: "HAIRYT", country: "CA",
		url: "https://us.hairyt.com",
		games: map[matcher.Game]string{
			matcher.GameMagic:         mtgSingles,
			matcher.GameFleshAndBlood: fleshBloodSingles,
			matcher.GameLorcana:       lorcanaSingles,
			matcher.GameOnePiece:      onePieceSingles,
			matcher.GamePokemon:       pokemonSingles,
		},
		read: binderPOS, readGame: bracketGame,
	},
	{
		key: "kingdomtitans", name: "Kingdom of the Titans", shorthand: "KTITANS", country: "CA",
		url: "https://kingdomtitans.cards",
		games: map[matcher.Game]string{
			matcher.GameMagic:         "product_type:'Magic: The Gathering Singles'",
			matcher.GameFleshAndBlood: "product_type:'Flesh and Blood TCG Singles'",
			matcher.GameGundam:        "product_type:'Gundam Card Game Singles'",
			matcher.GameLorcana:       "product_type:'Disney Lorcana Singles'",
			matcher.GameOnePiece:      "product_type:'One Piece Card Game Singles'",
			matcher.GamePokemon:       "product_type:'Pokemon Singles'",
			matcher.GameYuGiOh:        "product_type:'YuGiOh Singles'",
		},
		read: pairTitle, readGame: pairGame,
	},
	{
		key: "smokeandmirrors", name: "Smoke and Mirrors Hobby", shorthand: "SMOKE",
		url: "https://www.smokeandmirrorshobby.com",
		games: map[matcher.Game]string{
			matcher.GameMagic:    mtgSingles,
			matcher.GameOnePiece: "product_type:'One Piece Card Game Single'",
			matcher.GamePokemon:  pokemonSingles,
		},
		read: codeTitle, readGame: codeGame,
	},
	{
		key: "spankys", name: "Spanky's Card Shop", shorthand: "SPANKY",
		url: "https://spankyscardshop.com",
		games: map[matcher.Game]string{
			matcher.GameMagic:     mtgSingles,
			matcher.GameLorcana:   lorcanaSingles,
			matcher.GameOnePiece:  onePieceSingles,
			matcher.GamePokemon:   pokemonSingles,
			matcher.GameRiftbound: "product_type:'Riftbound Singles'",
		},
		read: hashSKU, readGame: bracketGame,
	},
	{
		key: "totalcards", name: "Total Cards", shorthand: "TOTAL", country: "GB",
		url: "https://totalcards.net",
		games: map[matcher.Game]string{
			matcher.GameMagic:         vendorSingles("Single Card", "Magic The Gathering"),
			matcher.GameFleshAndBlood: vendorSingles("Single Card", "Flesh & Blood"),
			matcher.GameGundam:        vendorSingles("Single Card", "Gundam"),
			matcher.GameLorcana:       vendorSingles("Single Card", "Lorcana"),
			matcher.GameOnePiece:      vendorSingles("Single Card", "One Piece"),
			matcher.GamePokemon:       vendorSingles("Single Card", "Pokemon"),
			matcher.GameRiftbound:     vendorSingles("Single Card", "Riftbound: League of Legends"),
			matcher.GameYuGiOh:        vendorSingles("Single Card", "Yugioh"),
		},
		read: dashTitle, readGame: dashGame,
	},
	{
		key: "unioncounty", name: "Union County Games", shorthand: "UCG", country: "GB",
		url: "https://www.unioncountygames.com",
		games: map[matcher.Game]string{
			matcher.GameMagic:     cardCompanionMagic,
			matcher.GameLorcana:   vendorSingles("Singles", "Disney Lorcana"),
			matcher.GameOnePiece:  vendorSingles("Singles", "One Piece"),
			matcher.GamePokemon:   vendorSingles("Singles", "Pokémon"),
			matcher.GameRiftbound: vendorSingles("Singles", "Riftbound"),
			matcher.GameYuGiOh:    vendorSingles("Singles", "Yu-Gi-Oh!"),
		},
		read: cardCompanion, readGame: companionGame,
	},
	{
		key: "wizardtower", name: "Wizard's Tower", shorthand: "WTOWER", country: "CA",
		url: "https://www.wizardtower.com",
		games: map[matcher.Game]string{
			matcher.GameMagic:   "product_type:'Magic the Gathering Singles'",
			matcher.GameLorcana: "product_type:'Disney Lorcana Singles'",
		},
		read: parenTitle, readGame: parenGame,
	},
}
