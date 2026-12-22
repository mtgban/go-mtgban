package crystalcommerce

import "github.com/mtgban/go-mtgban/matcher"

// store is one shop. Adding a shop takes a row here and one per game in the
// workflow table.
type store struct {
	// key is the name the scraper registers under.
	key       string
	name      string
	shorthand string
	country   string
	currency  string
	url       string

	// games are the categories holding the shop's singles of each game, as
	// the search box of its home page numbers them.
	games map[matcher.Game]int
}

var stores = []store{
	{
		key: "capefeargames", name: "Cape Fear Games", shorthand: "CFG",
		currency: "USD", url: "https://www.capefeargames.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:     8,
			matcher.GamePokemon:   226,
			matcher.GameYuGiOh:    228,
			matcher.GameLorcana:   4966,
			matcher.GameOnePiece:  5108,
			matcher.GameRiftbound: 5234,
		},
	},
	{
		key: "pastimes", name: "Pastimes", shorthand: "PTIMES",
		currency: "USD", url: "https://www.pastimes.net",
		games: map[matcher.Game]int{
			matcher.GameMagic: 8,
		},
	},
	{
		key: "hotsaucegames", name: "Hot Sauce Games", shorthand: "HOTSAUCE",
		currency: "USD", url: "https://www.hotsaucegames.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:     8,
			matcher.GamePokemon:   5145,
			matcher.GameLorcana:   5332,
			matcher.GameOnePiece:  5351,
			matcher.GameRiftbound: 5473,
		},
	},
	{
		key: "alternateuniverses", name: "Alternate Universes", shorthand: "ALTU",
		currency: "USD", url: "https://store.alternateu.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:     8,
			matcher.GamePokemon:   2833,
			matcher.GameYuGiOh:    228,
			matcher.GameRiftbound: 11972,
		},
	},
	{
		key: "collectorscache", name: "Collector's Cache", shorthand: "CCACHE",
		currency: "USD", url: "https://www.collectorscache.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:     8,
			matcher.GamePokemon:   226,
			matcher.GameYuGiOh:    228,
			matcher.GameLorcana:   5303,
			matcher.GameOnePiece:  5254,
			matcher.GameRiftbound: 5598,
			matcher.GameGundam:    5646,
		},
	},
	{
		key: "fullgripgames", name: "Full Grip Games", shorthand: "FULLGRIP",
		currency: "USD", url: "https://www.fullgripgames.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:     8,
			matcher.GamePokemon:   226,
			matcher.GameRiftbound: 3181,
		},
	},
	{
		key: "gamekeeper", name: "Game Keeper", shorthand: "GKEEPER", country: "CA",
		currency: "CAD", url: "https://www.gamekeeperonline.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:     8,
			matcher.GamePokemon:   1983,
			matcher.GameYuGiOh:    856,
			matcher.GameLorcana:   6459,
			matcher.GameRiftbound: 6618,
			matcher.GameGundam:    6580,
		},
	},
	{
		key: "boarshatgaming", name: "Boar's Hat Gaming", shorthand: "BOARSHAT",
		currency: "USD", url: "https://www.boarshatgaming.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:     8,
			matcher.GamePokemon:   226,
			matcher.GameLorcana:   14858,
			matcher.GameRiftbound: 15032,
		},
	},
	{
		key: "ccghouse", name: "CCGHouse", shorthand: "CCGHOUSE",
		currency: "USD", url: "https://www.ccghouse.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:   8,
			matcher.GamePokemon: 2033,
		},
	},
	{
		key: "amazingmtg", name: "Amazing MTG", shorthand: "AMAZING",
		currency: "USD", url: "https://www.amazingmtg.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:     8,
			matcher.GamePokemon:   5663,
			matcher.GameYuGiOh:    721,
			matcher.GameLorcana:   14553,
			matcher.GameOnePiece:  14465,
			matcher.GameRiftbound: 14786,
		},
	},
	{
		key: "theendgames", name: "The End Games", shorthand: "ENDGAMES",
		currency: "USD", url: "https://shop.theendgames.co",
		games: map[matcher.Game]int{
			matcher.GameMagic:         8,
			matcher.GamePokemon:       8053,
			matcher.GameYuGiOh:        228,
			matcher.GameOnePiece:      12791,
			matcher.GameRiftbound:     12609,
			matcher.GameFleshAndBlood: 12000,
		},
	},
	{
		key: "godsarena", name: "L'arène des Dieux", shorthand: "ARENE", country: "CA",
		currency: "CAD", url: "https://www.godsarena.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:         8,
			matcher.GamePokemon:       226,
			matcher.GameLorcana:       14395,
			matcher.GameOnePiece:      14459,
			matcher.GameRiftbound:     14531,
			matcher.GameFleshAndBlood: 14198,
		},
	},
	{
		key: "untappedgames", name: "Untapped Games", shorthand: "UNTAPPED",
		currency: "USD", url: "https://www.untappedgames.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:   8,
			matcher.GamePokemon: 318,
			matcher.GameYuGiOh:  228,
			matcher.GameLorcana: 6041,
			matcher.GameGundam:  6250,
		},
	},
	{
		key: "levalet", name: "Le Valet d'Coeur", shorthand: "VALET", country: "CA",
		currency: "CAD", url: "https://levalet.crystalcommerce.com",
		games: map[matcher.Game]int{
			matcher.GameMagic: 8,
		},
	},
	{
		key: "freegame", name: "Free Game", shorthand: "FREEGAME", country: "CA",
		currency: "CAD", url: "https://www.entreprisesfreegame.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:     8,
			matcher.GamePokemon:   226,
			matcher.GameOnePiece:  16437,
			matcher.GameRiftbound: 16452,
		},
	},
	{
		key: "cartamagica", name: "Carta Magica", shorthand: "CMAGICA", country: "CA",
		currency: "CAD", url: "https://www.cartamagica.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:    8,
			matcher.GamePokemon:  226,
			matcher.GameYuGiOh:   228,
			matcher.GameOnePiece: 9873,
		},
	},
	{
		key: "turnzerogames", name: "Turn Zero Games", shorthand: "TURNZERO",
		currency: "USD", url: "https://www.turnzerogames.com",
		games: map[matcher.Game]int{
			matcher.GameMagic: 5899,
		},
	},
	{
		key: "dollys", name: "Dolly's Toys and Games", shorthand: "DOLLYS", country: "CA",
		currency: "CAD", url: "https://www.dollys.ca",
		games: map[matcher.Game]int{
			matcher.GameMagic:         8,
			matcher.GamePokemon:       226,
			matcher.GameYuGiOh:        228,
			matcher.GameLorcana:       6523,
			matcher.GameOnePiece:      6409,
			matcher.GameGundam:        6761,
			matcher.GamePalworld:      6918,
			matcher.GameFleshAndBlood: 6295,
		},
	},
	{
		key: "hasturgames", name: "Hastur Games", shorthand: "HASTUR",
		currency: "USD", url: "https://www.hasturgames.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:   8,
			matcher.GamePokemon: 226,
		},
	},
	{
		key: "lesecretdeskorrigans", name: "Le Secret des Korrigans", shorthand: "LSDK", country: "CA",
		currency: "CAD", url: "https://www.lesecretdeskorrigans.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:     8,
			matcher.GamePokemon:   226,
			matcher.GameRiftbound: 2888,
		},
	},
	{
		key: "ahiddenfortress", name: "A Hidden Fortress", shorthand: "HFORT",
		currency: "USD", url: "https://www.ahiddenfortress.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:     8,
			matcher.GamePokemon:   5127,
			matcher.GameLorcana:   5370,
			matcher.GameOnePiece:  5305,
			matcher.GameRiftbound: 5593,
		},
	},
	{
		key: "sagesshoppe", name: "The Sage's Shoppe", shorthand: "SAGES",
		currency: "USD", url: "https://www.thesagesshoppe.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:  8,
			matcher.GameYuGiOh: 228,
		},
	},
}
