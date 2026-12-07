package cardtrader

// opBlueprintNumbers are the collector numbers Card Trader gets wrong on a
// handful of ROUND1 promo blueprints, keyed by the blueprint since the
// number it wrote is itself a real card's number, just not this one's.
var opBlueprintNumbers = map[int]string{
	399332: "OP09-068",
	399334: "ST21-011",
	399335: "OP11-056",
	399336: "ST29-005",
}

// opNumber spells a One Piece blueprint's collector number the way the card
// wears it, where Card Trader wrote its own instead.
func opNumber(bp *Blueprint, number string) string {
	if spelled, found := opBlueprintNumbers[bp.ID]; found {
		return spelled
	}
	return number
}

// opPromoShelves are the One Piece shelves that sell nothing but promotional
// (or, on Pre-Errata Cards, pre-errata) printings of other sets' cards, so an
// answer with no promotional label is the base card answering for a promo the
// datastore does not carry yet.
var opPromoShelves = map[string]bool{
	"Winner Pack":              true,
	"Tournament Pack":          true,
	"Store Tournaments Promos": true,
	"Championships Promo":      true,
	"Pre-Errata Cards":         true,
	"Premium Card Collection":  true,
	"Premium Bandai Products":  true,
}

// opDemoDeckShelf is where Card Trader sells the Demo Deck cards. Its 2026
// stamped blueprints carry no TCGplayer or Cardmarket id and neither the
// datastore nor TCGplayer has a row for them, while the 2022 deck's
// same-numbered card would answer.
const opDemoDeckShelf = "Demo Deck"

// opBlueprintEditions are the One Piece blueprints Card Trader shelves under
// an edition the card's own wording cannot reach otherwise: ST-17's reprints
// of two ST-03 cards carry TCGplayer ids the catalog has since dropped, so
// they need the parent starter spelled out the way their shelf-mates already
// land it; Radical Beam!!'s Version is "Demo Deck", which the matcher does
// not read as wording for OP-DD, and its shelf, "One Piece Promos", names no
// set to fall back on either. ST-01's fixed-text Luffy is the Revision Pack
// reprint, which the starter's own shelf never reaches.
var opBlueprintEditions = map[int]string{
	305520: "Starter Deck 3: The Seven Warlords of The Sea",
	305524: "Starter Deck 3: The Seven Warlords of The Sea",
	377503: "One Piece Demo Deck Cards",
	318404: "Revision Pack Cards",
}
