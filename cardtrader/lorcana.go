package cardtrader

// lorcanaStarterFoils are the versions Card Trader gives a Lorcana starter
// deck's exclusive foil: its own words on the set's shelf, and "Rainbow Foil"
// on the promo shelves it files some of them on instead.
var lorcanaStarterFoils = map[string]bool{
	"Starter Deck Exclusive Foil": true,
	"Rainbow Foil":                true,
}

// lorcanaInserts are products Card Trader sells as Lorcana singles that are
// not cards.
var lorcanaInserts = map[string]bool{
	"Discard Filler Card": true,
}

// lorcanaErrataShelf is where Card Trader sells Lorcana's misprints and
// pre-errata runs. TCGplayer sells none apart from the card, so the datastore
// has no printing of them, and their names reach a row another blueprint owns.
const lorcanaErrataShelf = "Errata Cards"
