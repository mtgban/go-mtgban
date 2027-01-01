package shopify

import (
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// store is one shop. Adding a shop that spells its stock like another takes
// a row here and one per game in the workflow table.
type store struct {
	// key is the name the scraper registers under.
	key       string
	name      string
	shorthand string
	country   string
	url       string

	// domesticOnly marks a shop at url that ships only within its country.
	domesticOnly bool

	// sealedURL is the shop its sealed product sells on, where that is another.
	sealedURL string

	// games are the searches selecting the shop's singles of each game.
	games map[matcher.Game]string

	// sealed are those selecting its sealed product.
	sealed map[matcher.Game]string

	// sealedVariants marks a shop whose variants of a sealed product are
	// products of their own, "Booster Pack" and "Booster Box", rather than
	// conditions or branches of one.
	sealedVariants bool

	// buylistURL is the site of its StorePass buylist, and storepassID the
	// shop's name there.
	buylistURL, storepassID string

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

// types is the search of products shelved under any of the types.
func types(names ...string) string {
	for i, name := range names {
		names[i] = "product_type:'" + strings.ReplaceAll(name, "'", `\'`) + "'"
	}
	return "(" + strings.Join(names, " OR ") + ")"
}

// sealedVendor is the search of a shop naming the game as the vendor of its
// sealed product.
func sealedVendor(vendor string) string {
	return types("Beginner Box", "Blister", "Booster Box", "Booster Pack", "Bundle", "Collection Box", "Deck",
		"Elite Trainer Box", "Gift Set", "Pre-Release Kit", "Promo Box", "Secret Lair", "Special Pack",
		"Theme Booster", "Tin") + " AND vendor:'" + vendor + "'"
}

// tagged is the search of products carrying every one of the tags.
func tagged(names ...string) string {
	for i, name := range names {
		names[i] = "tag:'" + name + "'"
	}
	return strings.Join(names, " AND ")
}

// taggedSingles is the search of singles whose game is a tag.
func taggedSingles(tag string) string {
	return types("Single") + " AND " + tagged(tag)
}

// titledSealed is the search of the products of a vendor whose titles name the
// game any of these ways, for a shop selling the vendor's other lines and the
// game's merchandise beside it.
func titledSealed(vendor string, names ...string) string {
	query := "vendor:'" + vendor + "' AND NOT " + types("Single", "Graded Card", "Event", "Playmat", "Sleeves", "Deck Box",
		"Binder", "Portfolio", "Supplies", "Books", "Manga", "Board Games", "Statue", "Toy", "Homeware", "Blind Box")
	for i, name := range names {
		names[i] = "title:'" + name + "'"
	}
	if len(names) > 0 {
		query += " AND (" + strings.Join(names, " OR ") + ")"
	}
	return query
}

// shelves is the search of a shop spelling the way to each type out.
func shelves(path string, names ...string) string {
	for i, name := range names {
		names[i] = path + name
	}
	return types(names...)
}

var stores = []store{
	{
		key: "astralgames", name: "Astral Comics & Games", shorthand: "ASTRAL", domesticOnly: true,
		url: "https://www.astralgamesonline.com",
		games: map[matcher.Game]string{
			matcher.GameMagic: mtgSingles,
		},
		sealed: map[matcher.Game]string{
			matcher.GameMagic:         types("MTG Sealed", "Magic the Gathering"),
			matcher.GameFleshAndBlood: types("Flesh And Blood Sealed", "Flesh & Blood TCG"),
			matcher.GameLorcana:       types("Lorcana Sealed"),
			matcher.GameYuGiOh:        types("Yugioh Sealed"),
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
		sealed: map[matcher.Game]string{
			matcher.GameMagic:     types("Sealed") + " AND tag:'Magic'",
			matcher.GameLorcana:   types("Sealed") + " AND tag:'Lorcana'",
			matcher.GameRiftbound: types("Sealed") + " AND tag:'Riftbound'",
		},
		read: cardCompanion, readGame: companionGame,
	},
	{
		key: "cardmonstergames", name: "Card Monster Games", shorthand: "CMG", domesticOnly: true,
		url:   "https://cardmonstergames.com",
		games: map[matcher.Game]string{matcher.GameMagic: mtgSingles},
		read:  gradeTitle,
	},
	{
		key: "collectorstore", name: "CollectorStore", shorthand: "CSTORE",
		url: "https://collectorstore.com",
		sealed: map[matcher.Game]string{
			matcher.GameMagic:         types("Games - Magic The Gathering"),
			matcher.GameFleshAndBlood: types("Games - Other") + " AND title:Flesh",
			matcher.GameGundam:        types("Games - Other") + " AND title:Gundam",
			matcher.GameLorcana:       types("Games - Lorcana"),
			matcher.GameOnePiece:      types("Games - One Piece"),
			matcher.GamePokemon:       types("Games - Pokemon", "Games - Pokemon (English)"),
			matcher.GameRiftbound:     types("Games - Riftbound"),
			matcher.GameYuGiOh:        types("Games - Yu-Gi-Oh!"),
		},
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
		sealed: map[matcher.Game]string{
			matcher.GameMagic:         types("MTG Sealed", "Magic Booster Packs"),
			matcher.GameFleshAndBlood: types("Flesh And Blood Sealed"),
			matcher.GameGundam:        types("Gundam TCG Sealed Product"),
			matcher.GameLorcana:       types("Lorcana Sealed"),
			matcher.GamePokemon:       types("Pokemon Sealed"),
			matcher.GameRiftbound:     types("Riftbound Sealed"),
			matcher.GameYuGiOh:        types("Yugioh Sealed"),
		},
		read: binderPOS, readGame: bracketGame,
	},
	{
		key: "gametheory", name: "Game Theory", shorthand: "GTHEORY", domesticOnly: true,
		url: "https://shop.gametheorystore.com",
		games: map[matcher.Game]string{
			matcher.GameMagic: mtgSingles,
		},
		read: binderPOS,
	},
	{
		key: "gamezilla", name: "Gamezilla", shorthand: "GZILLA", country: "CA", domesticOnly: true,
		url: "https://gamezilla.ca",
		games: map[matcher.Game]string{
			matcher.GameMagic:    mtgSingles,
			matcher.GameLorcana:  lorcanaSingles,
			matcher.GameOnePiece: onePieceSingles,
			matcher.GamePokemon:  pokemonSingles,
			matcher.GameYuGiOh:   yugiohSingles,
		},
		sealed: map[matcher.Game]string{
			matcher.GameMagic:     types("MTG Booster Boxes", "MTG Booster Packs", "MTG Box Sets", "MTG Bundles", "MTG Commander Decks", "MTG Starter Decks"),
			matcher.GameLorcana:   types("Disney Lorcana"),
			matcher.GameOnePiece:  types("One Piece TCG"),
			matcher.GamePokemon:   types("Pokemon Booster Boxes", "Pokemon Booster Packs", "Pokemon Box Sets", "Pokemon Elite Trainer Boxes"),
			matcher.GameRiftbound: types("League of Legends: Riftbound"),
			matcher.GameYuGiOh:    types("Yu-Gi-Oh! Booster Boxes", "Yu-Gi-Oh! Booster Packs", "Yu-Gi-Oh! Collector's Sets & Tins", "Yu-Gi-Oh! Starter & Structure Decks"),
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
		sealed: map[matcher.Game]string{
			matcher.GameMagic:     types("MTG Sealed", "MTG Booster Boxes"),
			matcher.GameGundam:    types("Gundam Card Game"),
			matcher.GameOnePiece:  types("One Piece CG Booster Box", "One Piece CG Booster Pack", "One Piece CG Decks"),
			matcher.GamePokemon:   types("Pokemon Sealed"),
			matcher.GameRiftbound: types("Card Games", "Trading Card Games") + " AND title:Riftbound",
		},
		read: binderPOS, readGame: bracketGame,
	},
	{
		key: "hobbiesville", name: "Hobbiesville", shorthand: "HOBBIES", country: "CA",
		url: "https://hobbiesville.com",
		games: map[matcher.Game]string{
			matcher.GameMagic:         taggedSingles("Brands_Magicthegathering"),
			matcher.GameFleshAndBlood: taggedSingles("Brands_FAB"),
			matcher.GameGundam:        taggedSingles("Brands_Gundam"),
			matcher.GameLorcana:       taggedSingles("Brands:Lorcana"),
			matcher.GameOnePiece:      taggedSingles("Brands_Onepiece"),
			matcher.GamePokemon:       taggedSingles("Brands_Pokemon"),
			matcher.GameRiftbound:     taggedSingles("Brand_Riftbound"),
			matcher.GameYuGiOh:        taggedSingles("Brands_Yugioh"),
		},
		sealed: map[matcher.Game]string{
			matcher.GameMagic:         titledSealed("Wizards Of The Coast", "MTG", "Magic The Gathering"),
			matcher.GameFleshAndBlood: titledSealed("Flesh and Blood"),
			matcher.GameGundam:        titledSealed("Bandai", "Gundam CG", "Gundam Card Game"),
			matcher.GameLorcana:       titledSealed("Ravensburger", "Lorcana"),
			matcher.GameOnePiece:      titledSealed("Bandai", "One Piece"),
			matcher.GamePokemon:       titledSealed("Pokemon"),
			matcher.GameRiftbound:     titledSealed("UVS Games", "Riftbound"),
			matcher.GameYuGiOh:        titledSealed("Konami"),
		},
		buylistURL: "https://buylist.hobbiesville.com", storepassID: "cGCfZUZiX0",
		read: skuTitle, readGame: skuGame,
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
		sealed: map[matcher.Game]string{
			matcher.GameMagic:     "(product_type:'MTG Sealed Products' OR (product_type:'Grand Archive Sealed Products' AND vendor:'Magic The Gathering'))",
			matcher.GameGundam:    types("Gundam CG Sealed Products"),
			matcher.GameLorcana:   types("Lorcana Sealed Products"),
			matcher.GameOnePiece:  types("One Piece CG Sealed Products"),
			matcher.GamePokemon:   types("Pokemon TCG Sealed Products"),
			matcher.GameRiftbound: types("Riftbound Sealed Products"),
			matcher.GameYuGiOh:    types("Yu-Gi-Oh! Sealed Products"),
		},
		read: pairTitle, readGame: pairGame,
	},
	{
		// It shelves nothing by game, so its Pokemon goes by name alone.
		key: "paladincards", name: "Paladin Cards", shorthand: "PALADIN", domesticOnly: true,
		url: "https://paladincards20.com",
		sealed: map[matcher.Game]string{
			matcher.GamePokemon: "NOT tag:'Supply' AND NOT tag:'Yu-Gi-Oh!' AND NOT tag:'Hololive'",
			matcher.GameYuGiOh:  tagged("Yu-Gi-Oh!"),
		},
	},
	{
		key: "pokemonplug", name: "Pokemon Plug", shorthand: "PKPLUG",
		url: "https://pokemonplug.com",
		games: map[matcher.Game]string{
			matcher.GamePokemon: types("Single Card", "Pokemon Single"),
		},
		sealed: map[matcher.Game]string{
			matcher.GamePokemon: types("Sealed Product") + " AND " + tagged("Pokemon"),
			matcher.GameYuGiOh:  types("Sealed Product") + " AND " + tagged("YuGiOh"),
		},
		sealedVariants: true,
		readGame:       bracketGame,
	},
	{
		key: "smokeandmirrors", name: "Smoke and Mirrors Hobby", shorthand: "SMOKE", domesticOnly: true,
		url: "https://www.smokeandmirrorshobby.com",
		games: map[matcher.Game]string{
			matcher.GameMagic:    mtgSingles,
			matcher.GameOnePiece: "product_type:'One Piece Card Game Single'",
			matcher.GamePokemon:  pokemonSingles,
		},
		sealed: map[matcher.Game]string{
			matcher.GameMagic:   types("MTG Booster Box", "MTG Booster Packs", "MTG Bundle", "MTG Commander Deck", "MTG Sealed", "MTG Theme Booster"),
			matcher.GamePokemon: types("Battle Deck", "Booster Box", "Booster Packs", "Collection Box", "Elite Trainer Box", "Pokemon Sealed", "Theme Deck", "Tin") + " AND vendor:'Pokémon'",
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
		sealed: map[matcher.Game]string{
			matcher.GameMagic:     types("MTG Sealed", "Magic Sealed Product", "Booster Boxes", "MTG Booster pack"),
			matcher.GameGundam:    types("Gundam Sealed", "Gundam Sealed Product"),
			matcher.GameLorcana:   types("Lorcana Sealed"),
			matcher.GameOnePiece:  types("One Piece Sealed"),
			matcher.GamePokemon:   types("Pokemon Sealed"),
			matcher.GameRiftbound: types("Riftbound Sealed"),
		},
		read: hashSKU, readGame: bracketGame,
	},
	{
		key: "stompinggrounds", name: "Stomping Grounds", shorthand: "SG", domesticOnly: true,
		url: "https://singles.stompinggroundstcg.com",
		games: map[matcher.Game]string{
			matcher.GameMagic:         mtgSingles,
			matcher.GameFleshAndBlood: fleshBloodSingles,
			matcher.GameLorcana:       lorcanaSingles,
			matcher.GameOnePiece:      onePieceSingles,
			matcher.GamePokemon:       pokemonSingles,
			matcher.GameRiftbound:     "product_type:'Riftbound: League of Legends TCG'",
		},
		sealedURL: "https://www.stompinggroundstcg.com",
		sealed: map[matcher.Game]string{
			matcher.GameMagic:         types("MTG Sealed"),
			matcher.GameFleshAndBlood: types("Flesh And Blood Sealed"),
			matcher.GameGundam:        types("Gundam Sealed"),
			matcher.GameLorcana:       types("Lorcana TCG Sealed"),
			matcher.GameOnePiece:      types("One Piece"),
			matcher.GamePokemon:       types("Pokemon Sealed"),
			matcher.GameRiftbound:     types("Riftbound Sealed"),
			matcher.GameYuGiOh:        types("Yu Gi Oh Sealed"),
		},
		read: vendorTitle, readGame: vendorGame,
	},
	{
		key: "thegamecapital", name: "The Game Capital", shorthand: "GAMECAP",
		url: "https://thegamecapital.com",
		sealed: map[matcher.Game]string{
			matcher.GameMagic:         tagged("Sealed", "Magic the Gathering"),
			matcher.GameFleshAndBlood: tagged("Sealed", "Flesh and Blood"),
			matcher.GameGundam:        tagged("Sealed", "Gundam Card Game"),
			matcher.GameLorcana:       tagged("Sealed", "Lorcana"),
			matcher.GameOnePiece:      tagged("Sealed", "One Piece TCG"),
			matcher.GamePokemon:       tagged("Sealed", "Pokemon", "English"),
			matcher.GameRiftbound:     tagged("Sealed", "Riftbound TCG"),
		},
		sealedVariants: true,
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
		sealed: map[matcher.Game]string{
			matcher.GameMagic:         sealedVendor("Magic The Gathering"),
			matcher.GameFleshAndBlood: sealedVendor("Flesh & Blood"),
			matcher.GameGundam:        sealedVendor("Gundam"),
			matcher.GameLorcana:       sealedVendor("Lorcana"),
			matcher.GameOnePiece:      sealedVendor("One Piece"),
			matcher.GamePokemon:       sealedVendor("Pokemon"),
			matcher.GameYuGiOh:        sealedVendor("Yugioh"),
		},
		read: dashTitle, readGame: dashGame,
	},
	{
		key: "unioncounty", name: "Union County Games", shorthand: "UCG", country: "GB", domesticOnly: true,
		url: "https://www.unioncountygames.com",
		games: map[matcher.Game]string{
			matcher.GameMagic:     cardCompanionMagic,
			matcher.GameLorcana:   vendorSingles("Singles", "Disney Lorcana"),
			matcher.GameOnePiece:  vendorSingles("Singles", "One Piece"),
			matcher.GamePokemon:   vendorSingles("Singles", "Pokémon"),
			matcher.GameRiftbound: vendorSingles("Singles", "Riftbound"),
			matcher.GameYuGiOh:    vendorSingles("Singles", "Yu-Gi-Oh!"),
		},
		sealed: map[matcher.Game]string{
			matcher.GameMagic:   "tag:'sealed'",
			matcher.GamePokemon: "tag:'sealed'",
		},
		read: cardCompanion, readGame: companionGame,
	},
	{
		key: "wizardtower", name: "Wizard's Tower", shorthand: "WTOWER", country: "CA", domesticOnly: true,
		url: "https://www.wizardtower.com",
		games: map[matcher.Game]string{
			matcher.GameMagic:   "product_type:'Magic the Gathering Singles'",
			matcher.GameLorcana: "product_type:'Disney Lorcana Singles'",
		},
		sealed: map[matcher.Game]string{
			matcher.GameMagic:         shelves("Magic the Gathering Sealed Products > Magic the Gathering ", "Booster Boxes", "Booster Packs", "Boxed Products", "Bundles", "Commander Decks", "Prerelease Kits"),
			matcher.GameFleshAndBlood: shelves("Flesh and Blood TCG > Flesh and Blood ", "Booster Boxes", "Booster Packs", "Decks"),
			matcher.GameGundam:        shelves("Gundam TCG > Gundam ", "Booster Boxes", "Booster Packs", "Starter Decks"),
			matcher.GameLorcana:       shelves("Disney Lorcana Sealed Products > Disney Lorcana ", "Booster Boxes", "Booster Packs", "Boxed Products", "Starter Decks"),
			matcher.GameOnePiece:      shelves("One Piece TCG > One Piece ", "Booster Boxes", "Booster Packs"),
			matcher.GamePokemon:       shelves("Pokemon TCG > Pokemon ", "Booster Boxes", "Booster Packs", "Box Sets", "Decks", "Elite Trainer Boxes", "Tins"),
			matcher.GameRiftbound:     shelves("Riftbound: League of Legends TCG > Riftbound: League of Legends ", "Booster Boxes", "Booster Packs", "Boxed Products", "Starter Decks"),
			matcher.GameYuGiOh:        shelves("Yu-Gi-Oh TCG > Yu-Gi-Oh ", "Booster Boxes", "Booster Packs", "Decks"),
		},
		read: parenTitle, readGame: parenGame,
	},
	{
		key: "trolltrader", name: "Troll Trader Cards", shorthand: "TTC", country: "GB",
		url: "https://www.trolltradercards.com",
		games: map[matcher.Game]string{
			matcher.GameMagic: cardCompanionMagic,
		},
		sealed: map[matcher.Game]string{
			matcher.GameMagic:   types("Booster Box", "Booster Pack", "Bundle", "Commander Deck", "Sealed Set") + " AND vendor:'Magic: The Gathering'",
			matcher.GamePokemon: types("Pokémon Booster", "Pokémon Booster Box", "Pokémon Sealed Set"),
		},
		read: cardCompanion,
	},
}
