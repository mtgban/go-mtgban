package cardtrader

// gundamShelfSets names the Card Trader Gundam shelves that sell one set of
// the catalog under a name the catalog does not use. Card Trader sells the
// deck build box's reprints as "Reprints", and files every card on that
// shelf under the number of the card it reprints, so a shelf naming no set
// narrows nothing and the number aliases onto the original printing.
var gundamShelfSets = map[string]string{
	"Reprints": "SC01",
}

// gundamBlueprintNumbers are the collector numbers Card Trader gets wrong on
// two Reprints-shelf blueprints, keyed by the blueprint since the number it
// wrote is a real card's number from an unrelated set, not an SC01 one:
// Aile Strike Gundam wears GD03's own GD03-072, and Davao wears ST05's own
// Isaribi at ST05-015.
var gundamBlueprintNumbers = map[int]string{
	400427: "ST04-001",
	400433: "ST08-015",
}

// gundamNumber spells a Gundam blueprint's collector number the way the
// card wears it, where Card Trader wrote another set's number instead.
func gundamNumber(bp *Blueprint, number string) string {
	if spelled, found := gundamBlueprintNumbers[bp.ID]; found {
		return spelled
	}
	return number
}

// gundamInserts are the products Card Trader sells as Gundam singles that are
// not cards.
var gundamInserts = map[string]bool{
	"Damage Counter Punch Card": true,
}
