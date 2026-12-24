package bigcommerce

import "github.com/mtgban/go-mtgban/matcher"

// store is one shop. Adding one takes a row here and one per game in the
// workflow table.
type store struct {
	// key is the name the scraper registers under.
	key       string
	name      string
	shorthand string
	country   string
	currency  string
	url       string

	// games are the categories holding the singles of each game.
	games map[matcher.Game]int
	// sealed are the categories holding the sealed product of each game.
	sealed map[matcher.Game][]int
}

var stores = []store{
	{
		key: "magicmadhouse", name: "Magic Madhouse", shorthand: "MMADHOUSE",
		country: "GB", currency: "GBP", url: "https://magicmadhouse.co.uk",
		games: map[matcher.Game]int{
			matcher.GameMagic:   1267,
			matcher.GameLorcana: 59612,
			matcher.GamePokemon: 1272,
			matcher.GameYuGiOh:  1275,
		},
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:     {1274},
			matcher.GameGundam:    {113763},
			matcher.GameLorcana:   {87789, 87788, 87790, 121971},
			matcher.GameOnePiece:  {40070},
			matcher.GamePalworld:  {122136},
			matcher.GamePokemon:   {1269},
			matcher.GameRiftbound: {114939},
			matcher.GameYuGiOh:    {1276},
		},
	},
}
