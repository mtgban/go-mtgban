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

	// domesticOnly marks a shop that ships only within its country, and
	// sealedDomesticOnly one that ships its sealed product so.
	domesticOnly, sealedDomesticOnly bool

	// games are the categories holding the shop's singles of each game, as
	// the search box of its home page numbers them.
	games map[matcher.Game]int

	// buys are the games whose singles the shop has a buylist of.
	buys []matcher.Game

	// credit is what the buylist pays in store credit over its cash price.
	credit float64

	// sealed are those holding its sealed product. A shop may have these alone.
	sealed map[matcher.Game][]int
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
		buys:   []matcher.Game{matcher.GameMagic, matcher.GamePokemon, matcher.GameYuGiOh, matcher.GameLorcana, matcher.GameOnePiece, matcher.GameRiftbound},
		credit: 1.3,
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
		buys:   []matcher.Game{matcher.GameMagic},
		credit: 1.2,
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
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:     {12},
			matcher.GamePokemon:   {7971},
			matcher.GameYuGiOh:    {654},
			matcher.GameLorcana:   {12129},
			matcher.GameOnePiece:  {11816},
			matcher.GameRiftbound: {11977},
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
		buys:   []matcher.Game{matcher.GameMagic, matcher.GamePokemon, matcher.GameYuGiOh, matcher.GameLorcana, matcher.GameOnePiece},
		credit: 1.2,
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:     {12},
			matcher.GamePokemon:   {385},
			matcher.GameYuGiOh:    {654},
			matcher.GameLorcana:   {5321, 5322},
			matcher.GameOnePiece:  {5248, 5320},
			matcher.GameRiftbound: {5519, 5520},
			matcher.GameGundam:    {5483, 5484},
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
		buys:   []matcher.Game{matcher.GamePokemon},
		credit: 1.3,
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:   {2981},
			matcher.GamePokemon: {385},
		},
	},
	{
		key: "gamekeeper", name: "Game Keeper", shorthand: "GKEEPER", country: "CA",
		currency: "CAD", url: "https://www.gamekeeperonline.com", domesticOnly: true,
		games: map[matcher.Game]int{
			matcher.GameMagic:     8,
			matcher.GamePokemon:   1983,
			matcher.GameYuGiOh:    856,
			matcher.GameLorcana:   6459,
			matcher.GameRiftbound: 6618,
			matcher.GameGundam:    6580,
		},
		buys: []matcher.Game{matcher.GameMagic, matcher.GamePokemon, matcher.GameYuGiOh, matcher.GameRiftbound, matcher.GameGundam},
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:     {12},
			matcher.GamePokemon:   {1030},
			matcher.GameYuGiOh:    {995},
			matcher.GameLorcana:   {6410},
			matcher.GameRiftbound: {6605},
			matcher.GameGundam:    {6573},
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
		sealed: map[matcher.Game][]int{
			matcher.GameMagic: {12},
		},
	},
	{
		key: "ccghouse", name: "CCGHouse", shorthand: "CCGHOUSE",
		currency: "USD", url: "https://www.ccghouse.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:   8,
			matcher.GamePokemon: 2033,
		},
		buys:   []matcher.Game{matcher.GameMagic},
		credit: 1.2,
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:   {12},
			matcher.GamePokemon: {2030},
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
		buys:   []matcher.Game{matcher.GameLorcana},
		credit: 1.4,
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:     {1311},
			matcher.GamePokemon:   {4809},
			matcher.GameYuGiOh:    {8043},
			matcher.GameLorcana:   {14554, 14634},
			matcher.GameOnePiece:  {14662},
			matcher.GameRiftbound: {14776},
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
		// The search of what it buys of Magic times out
		buys:   []matcher.Game{matcher.GamePokemon, matcher.GameYuGiOh, matcher.GameOnePiece, matcher.GameFleshAndBlood},
		credit: 1.25,
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:     {11906},
			matcher.GamePokemon:   {8063},
			matcher.GameYuGiOh:    {6903},
			matcher.GameRiftbound: {12610},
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
		buys:   []matcher.Game{matcher.GameMagic},
		credit: 1.2,
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:         {12},
			matcher.GamePokemon:       {385},
			matcher.GameLorcana:       {14390},
			matcher.GameRiftbound:     {14529},
			matcher.GameFleshAndBlood: {14193},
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
		buys:   []matcher.Game{matcher.GameMagic, matcher.GamePokemon, matcher.GameYuGiOh, matcher.GameLorcana, matcher.GameGundam},
		credit: 1.1,
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:         {12},
			matcher.GamePokemon:       {338},
			matcher.GameYuGiOh:        {408},
			matcher.GameLorcana:       {6011},
			matcher.GameOnePiece:      {5993},
			matcher.GameRiftbound:     {6190},
			matcher.GameGundam:        {6157},
			matcher.GameFleshAndBlood: {5867},
		},
	},
	{
		key: "levalet", name: "Le Valet d'Coeur", shorthand: "VALET", country: "CA",
		currency: "CAD", url: "https://levalet.crystalcommerce.com",
		games: map[matcher.Game]int{
			matcher.GameMagic: 8,
		},
		buys:   []matcher.Game{matcher.GameMagic},
		credit: 1.25,
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:     {12},
			matcher.GamePokemon:   {385},
			matcher.GameYuGiOh:    {654},
			matcher.GameLorcana:   {3037},
			matcher.GameRiftbound: {3140},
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
		buys:   []matcher.Game{matcher.GameMagic, matcher.GameRiftbound},
		credit: 1.63,
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:     {16170},
			matcher.GamePokemon:   {385},
			matcher.GameLorcana:   {16211},
			matcher.GameOnePiece:  {16193},
			matcher.GameRiftbound: {16426, 16428},
			matcher.GameGundam:    {16403},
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
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:     {12},
			matcher.GamePokemon:   {385},
			matcher.GameYuGiOh:    {654},
			matcher.GameLorcana:   {9888},
			matcher.GameOnePiece:  {9834},
			matcher.GameRiftbound: {10039},
			matcher.GameGundam:    {10045},
		},
	},
	{
		key: "turnzerogames", name: "Turn Zero Games", shorthand: "TURNZERO",
		currency: "USD", url: "https://www.turnzerogames.com",
		games: map[matcher.Game]int{
			matcher.GameMagic: 5899,
		},
		buys:   []matcher.Game{matcher.GameMagic},
		credit: 1.25,
		sealed: map[matcher.Game][]int{
			matcher.GameMagic: {5900, 5906, 5902, 5901, 5903, 5904},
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
			matcher.GameFleshAndBlood: 6295,
		},
		buys:   []matcher.Game{matcher.GameMagic, matcher.GamePokemon, matcher.GameYuGiOh, matcher.GameOnePiece},
		credit: 1.25,
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:     {12},
			matcher.GamePokemon:   {385},
			matcher.GameYuGiOh:    {654},
			matcher.GameLorcana:   {6562},
			matcher.GameOnePiece:  {6821},
			matcher.GameRiftbound: {6801},
			matcher.GameGundam:    {6763},
		},
	},
	{
		key: "hasturgames", name: "Hastur Games", shorthand: "HASTUR",
		currency: "USD", url: "https://www.hasturgames.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:   8,
			matcher.GamePokemon: 226,
		},
		buys: []matcher.Game{matcher.GamePokemon},
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:   {17455},
			matcher.GamePokemon: {13323},
		},
	},
	{
		key: "lesecretdeskorrigans", name: "Le Secret des Korrigans", shorthand: "LSDK", country: "CA",
		currency: "CAD", url: "https://www.lesecretdeskorrigans.com", sealedDomesticOnly: true,
		games: map[matcher.Game]int{
			matcher.GameMagic:     8,
			matcher.GamePokemon:   226,
			matcher.GameRiftbound: 2888,
		},
		buys:   []matcher.Game{matcher.GameMagic},
		credit: 1.2,
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:     {12},
			matcher.GamePokemon:   {385},
			matcher.GameLorcana:   {2739},
			matcher.GameOnePiece:  {2770},
			matcher.GameRiftbound: {2858},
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
		buys:   []matcher.Game{matcher.GameMagic},
		credit: 1.2,
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:         {12},
			matcher.GamePokemon:       {385},
			matcher.GameYuGiOh:        {654},
			matcher.GameLorcana:       {5331},
			matcher.GameFleshAndBlood: {5144},
		},
	},
	{
		key: "sagesshoppe", name: "The Sage's Shoppe", shorthand: "SAGES",
		currency: "USD", url: "https://www.thesagesshoppe.com",
		games: map[matcher.Game]int{
			matcher.GameMagic:  8,
			matcher.GameYuGiOh: 228,
		},
		buys:   []matcher.Game{matcher.GameMagic, matcher.GameYuGiOh},
		credit: 2,
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:     {12},
			matcher.GamePokemon:   {16343},
			matcher.GameOnePiece:  {18020},
			matcher.GameRiftbound: {18223},
			matcher.GameGundam:    {18176},
		},
	},
	{
		key: "terracrux", name: "Terra Crux Games", shorthand: "TCRUX",
		currency: "USD", url: "https://terracruxgames.crystalcommerce.com",
		sealed: map[matcher.Game][]int{
			matcher.GameMagic: {12},
		},
	},
	{
		key: "nextridge", name: "Next Ridge Games", shorthand: "NRIDGE",
		currency: "USD", url: "https://www.nextridgegames.com",
		sealed: map[matcher.Game][]int{
			matcher.GameMagic:   {12},
			matcher.GamePokemon: {385},
		},
	},
}
