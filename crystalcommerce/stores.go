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
}
