package cardtrader

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
	"github.com/mtgban/go-mtgban/mtgban"
)

// priceToUSD converts a CardTrader price to dollars, through a rate table
// fetched once per run by mtgban.GetExchangeRates. A currency the feed does
// not quote is reported rather than being silently multiplied by the wrong
// rate.
//
// The whole table is held rather than a chosen few rates. The quoting currency
// belongs to the authenticating app and not to the listing - the same
// expansion comes back in dollars to one token and euros to another, and an
// app's setting can change between runs - so there is no list of currencies to
// be right about in advance, and being wrong about it costs an expansion at a
// time: one request fetches a whole expansion and the response quotes all of
// it in the one currency.
func priceToUSD(cents int, currency string, rates map[string]float64) (float64, error) {
	price := float64(cents) / 100
	if currency == "USD" {
		return price, nil
	}
	rate, found := rates[strings.ToLower(currency)]
	if !found {
		return 0, fmt.Errorf("unsupported currency %q", currency)
	}
	return price * rate, nil
}

// ExportStock returns your own listings as an InventoryRecord, using the
// Simple API token rather than the full one.
func (ct *CTAuthClient) ExportStock(ctx context.Context, b *matcher.Backend, blueprints map[int]*Blueprint) (mtgban.InventoryRecord, error) {
	products, err := ct.ProductsExport(ctx)
	if err != nil {
		return nil, err
	}

	rates, err := mtgban.GetExchangeRates(ctx)
	if err != nil {
		return nil, err
	}

	inventory := mtgban.InventoryRecord{}
	for _, product := range products {
		blueprint, found := blueprints[product.BlueprintID]
		if !found {
			continue
		}

		theCard, err := Preprocess(b, blueprint)
		if err != nil {
			continue
		}
		theCard.Foil = product.Properties.MTGFoil

		cardID, err := b.Match(theCard)
		if err != nil {
			continue
		}

		price, err := priceToUSD(product.PriceCents, product.PriceCurrency, rates)
		if err != nil {
			continue
		}

		quantity := product.Quantity

		condition, err := ctCondition(product.Properties.Condition)
		if err != nil {
			continue
		}

		inventory.AddRelaxed(cardID, &mtgban.InventoryEntry{
			Price:      price,
			Quantity:   quantity,
			Conditions: condition,
			SellerName: "mtgban",
			OriginalID: fmt.Sprint(product.BlueprintID),
			InstanceID: fmt.Sprint(product.ID),
		})
	}

	return inventory, nil
}

// listingPrice reads whichever of the three price fields a listing carries.
// The endpoints disagree on which one they fill - an export quotes
// price_cents, the marketplace quotes price, and an order quotes buyer_price -
// and each carries the currency it was quoted in, so the two travel together.
func listingPrice(product Product) (int, string) {
	if product.PriceCents != 0 {
		return product.PriceCents, product.PriceCurrency
	}
	if product.Price.Cents != 0 {
		return product.Price.Cents, product.Price.Currency
	}
	return product.BuyerPrice.Cents, product.BuyerPrice.Currency
}

// ConvertProducts turns listings into an InventoryRecord, resolving each
// through the blueprint it was sold against and pricing it in dollars by the
// rate table that mtgban.GetExchangeRates fills. A listing quoted in a
// currency the table does not cover is left out rather than priced by the
// wrong rate.
func ConvertProducts(b *matcher.Backend, blueprints map[int]*Blueprint, products []Product, rates map[string]float64) mtgban.InventoryRecord {
	inventory := mtgban.InventoryRecord{}
	for _, product := range products {
		bp, found := blueprints[product.BlueprintID]
		if !found {
			continue
		}
		theCard, err := Preprocess(b, bp)
		if err != nil {
			continue
		}
		theCard.Foil = product.Properties.MTGFoil

		cardID, err := b.Match(theCard)
		if err != nil {
			continue
		}

		cents, currency := listingPrice(product)
		price, err := priceToUSD(cents, currency, rates)
		if err != nil {
			continue
		}

		quantity := product.Quantity

		conds, err := ctCondition(product.Properties.Condition)
		if err != nil {
			continue
		}

		var customFields map[string]string
		if product.Description != "" || product.UserDataField != "" || product.Tag != "" {
			customFields = map[string]string{}
			if product.Description != "" {
				customFields["description"] = product.Description
			}
			if product.UserDataField != "" {
				customFields["user_data_field"] = product.UserDataField
			}
			if product.Tag != "" {
				customFields["tag"] = product.Tag
			}
		}

		inventory.AddRelaxed(cardID, &mtgban.InventoryEntry{
			Price:        price,
			Quantity:     quantity,
			Conditions:   conds,
			SellerName:   "mtgban",
			OriginalID:   fmt.Sprint(product.BlueprintID),
			InstanceID:   fmt.Sprint(product.ID),
			CustomFields: customFields,
		})
	}

	return inventory
}

// BlueprintsForGame fetches every blueprint of a game, a few expansions at
// a time, skipping the expansions that fail to fetch rather than aborting
// the lot. A non-empty targetEdition narrows the fetch to that expansion
// by name or code; logf, when given, reports each skip and then how many
// there were. The expansions are returned too, since callers key edition
// names off them.
func BlueprintsForGame(ctx context.Context, client *CTAuthClient, game matcher.Game, targetEdition string, logf func(string, ...any)) ([]Blueprint, []Expansion, error) {
	gameID, found := ctGames[game]
	if !found {
		return nil, nil, fmt.Errorf("unsupported game %q", game)
	}
	return BlueprintsForGameID(ctx, client, gameID, targetEdition, defaultConcurrency, logf)
}

// BlueprintsForGameID is the same fetch asked by Card Trader's own catalog
// number, which reaches the games above that mtgban models no Game for at
// all - Digimon, Vanguard, Union Arena and the rest of this catalog. It
// fetches up to concurrency expansions at once and returns the blueprints
// in catalog order all the same.
//
// It is also what the scrapers here call, because they already hold the id:
// asking by the typed game would make a run read one field where everything
// else reads the other, and the Game a scraper never set is Magic rather than
// nothing - so a disagreement would fetch Magic's blueprints and process them
// as some other game without saying a word.
func BlueprintsForGameID(ctx context.Context, client *CTAuthClient, gameID int, targetEdition string, concurrency int, logf func(string, ...any)) ([]Blueprint, []Expansion, error) {
	expansions, err := client.Expansions(ctx)
	if err != nil {
		return nil, nil, err
	}

	var wanted []int
	for i, exp := range expansions {
		if exp.GameID != gameID {
			continue
		}
		// The OCG expansions are whole separate Japanese catalogs (bach-jp
		// beside bach) whose prices must not land on the TCG printings the
		// datastore carries.
		if gameID == GameYuGiOh && (strings.HasSuffix(exp.Code, "-jp") || strings.Contains(exp.Name, "OCG")) {
			continue
		}
		if targetEdition != "" && exp.Name != targetEdition && exp.Code != strings.ToLower(targetEdition) {
			continue
		}
		wanted = append(wanted, i)
	}

	type fetched struct {
		index      int
		blueprints []Blueprint
	}
	perExpansion := make([][]Blueprint, len(expansions))
	lost := mtgban.WorkerPool(ctx, concurrency, wanted,
		func(ctx context.Context, i int, results chan<- fetched) error {
			exp := expansions[i]
			bp, err := client.Blueprints(ctx, exp.ID)
			if err != nil {
				return fmt.Errorf("skipping %d %s due to %s", exp.ID, exp.Name, err.Error())
			}
			results <- fetched{i, bp}
			return nil
		},
		func(f fetched) {
			perExpansion[f.index] = f.blueprints
		},
		logf,
	)
	// A cancelled walk leaves expansions undispatched; fail rather than
	// hand back a partial catalog.
	err = ctx.Err()
	if err != nil {
		return nil, nil, err
	}
	if lost > 0 && logf != nil {
		logf("Lost the blueprints of %d of %d expansions", lost, len(wanted))
	}
	return slices.Concat(perExpansion...), expansions, nil
}

// gameLanguage and gameFoil read a listing's language and foil flag for the
// given game: cardtrader keys the properties per game, the Magic fields
// decoding empty for every other one.
func gameLanguage(gameID int, product Product) string {
	switch gameID {
	case GameMagic:
		return product.Properties.MTGLanguage
	case GameLorcana:
		return product.Properties.LorcanaLanguage
	case GameRiftbound:
		return product.Properties.RiftboundLanguage
	case GameOnePiece:
		return product.Properties.OnePieceLanguage
	case GameYuGiOh:
		return product.Properties.YuGiOhLanguage
	case GameFleshAndBlood:
		return product.Properties.FabLanguage
	case GamePokemon:
		return product.Properties.PokemonLanguage
	case GameGundam:
		return product.Properties.GundamLanguage
	}
	return ""
}

// collectorNumberRe matches the collector number shapes One Piece's matcher
// reads out of a variation before it falls back to the first digit-leading
// word. A number of this shape wins that read whatever else the variation
// carries.
//
// The Greek letters belong in the tail because they are how this storefront
// numbers the corrected runs ("OP01-002β"), and those are the numbers whose
// Version cannot be dropped: several corrected printings share one base
// number, and the Version is the only thing that says which of them a
// listing is.
// parallelTail matches a Gundam collector number and the letters Card Trader
// hangs off it for a parallel run, keeping the number the datastore spells.
var parallelTail = regexp.MustCompile(`^([A-Za-z]+[0-9]*-[0-9]+)[a-zA-Z]+$`)

var collectorNumberRe = regexp.MustCompile(`^[A-Za-z]+[0-9]*-[0-9]+[a-zA-Z\x{03b1}\x{03b2}]*$`)

// gameVariation spells the printing a blueprint names. One Piece, Riftbound
// and Yu-Gi-Oh all file several printings under one collector number, so the
// number alone aliases them; the blueprint's Version carries the very wording
// the datastore labels them with ("OP16 Release Event", "Summoner Skirmish |
// Champion", and for Yu-Gi-Oh the rarity itself), which is what tells them
// apart.
//
// The Version rides behind a number, and only then: its wording is full of
// years and volume numbers, and with nothing ahead of them one of those would
// answer as the collector number and select nothing at all.
func gameVariation(gameID int, bp *Blueprint, number string) string {
	if gameID == GameFleshAndBlood {
		number = fabNumber(bp, number)
		if fabPuzzleRe.MatchString(bp.Name) {
			return strings.TrimSpace(number + " " + fabPuzzlePiece(bp.Version))
		}
	}
	if gameID == GameYuGiOh {
		number = ygoNumber(bp, number)
	}
	if gameID == GamePokemon && bp.Expansion.Name == pkmLeagueShelf && !pkmCollectorNumberRe.MatchString(number) {
		return bp.Version
	}
	if gameID == GameOnePiece {
		number = opNumber(bp, number)
		// A leader or DON!! blueprint's number is a placeholder rather than
		// a real collector number, so the Version answers in its place.
		if bp.Version != "" && !collectorNumberRe.MatchString(number) &&
			(!strings.ContainsAny(number, "0123456789") || bp.Name == "DON!!") {
			return bp.Version
		}
	}
	if gameID == GameGundam {
		number = gundamNumber(bp, number)
	}
	// Only the category tells a Lorcana oversized card from the set's own at
	// its number, and a card with no oversized printing is then unsupported.
	if gameID == GameLorcana && bp.CategoryID == CategoryLorcanaOversized {
		return strings.TrimSpace(number + " Oversized")
	}
	if bp.Version == "" || number == "" {
		return number
	}
	switch gameID {
	case GameOnePiece:
		// A number that still fails collectorNumberRe here carries a digit
		// but not in a shape the matcher can read - "OP07-047P2" - so the
		// Version is dropped rather than guessed onto it.
		if !collectorNumberRe.MatchString(number) {
			return number
		}
	case GameRiftbound:
		// Riftbound numbers are bare ("202", "058c", "T05"), always readable.
	case GameYuGiOh:
		// Yu-Gi-Oh's Version is the rarity, which is the game's whole
		// identity beside the number, and the matcher narrows on nothing
		// else. The one wording to leave behind is the literal "Token": it
		// names the game's token products, and the shared token guard reads
		// that word out of the variation and refuses the listing outright.
		if bp.Version == "Token" {
			return number
		}
		// A handful of blueprints carry the copyright line printed at a
		// physical card's bottom instead of a rarity: Harpie Lady MRD-008
		// is filed twice, once original-artwork and once new-art, sharing
		// a name, number and rarity, and "©1996" is the only word Card
		// Trader ever writes for either of them. Spelling out the artwork
		// it names lets the matcher's own wording tiers pick the printing
		// the rarity cannot.
		if wording, found := ygoVersionWording[bp.Version]; found {
			return number + " " + wording
		}
	case GameFleshAndBlood:
		// A blueprint's version crosses the treatment with the wording
		// that picks between same-numbered printings, "Extended Art |
		// Rainbow Foil". The treatment half is already spoken for: the
		// listing states it as its own finish, off FabFoilNew, and saying
		// it twice narrows nothing. Only what the finish cannot say is
		// worth passing on.
		number, classic := fabPlainNumber(number)
		version := fabWording(fabVersions.Replace(bp.Version), number)
		if classic && !matcher.Contains(version, fabCCTag) {
			version = strings.TrimSpace(version + " " + fabCCTag)
		}
		if version == "" {
			return number
		}
		return number + " " + version
	case GameGundam:
		// Card Trader letters a parallel printing's collector number where
		// the datastore does not - "GD01-001a", "GD01-001aa", "ST05-010s" -
		// so the number has to lose the tail to name a printing at all.
		// Trimming alone is worse than nothing: it collapses every parallel
		// onto the base card. What separates them again is the Version,
		// which spells the rarity the way the datastore does, "LR+" beside
		// "LR++", and says what a rarity cannot besides - "Token", "Store
		// Tournament | Winner".
		number = parallelTail.ReplaceAllString(number, "$1")
	case GamePokemon:
		// Pokemon's Version carries what the bare number cannot: the real
		// collector number with its set total ("Holo Promo | 013/025" where
		// the number field says "013h"), the treatment that picks between
		// same-numbered printings ("Non-Holo", "Cosmos Holo", "Reverse
		// Holo"), and the label the promo sets tell their reprints apart by.
		// The matcher reads its numbers from the back, so the Version's
		// full number is asked before the decorated blueprint field.
		if spelled, found := pkmBlueprintVersions[bp.ID]; found {
			return number + " " + spelled
		}
		if spelled, found := pkmBlueprintNumbers[bp.ID]; found {
			number = spelled
		}
		return strings.TrimSpace(number + " " + pkmShelfVersion(bp))
	default:
		return number
	}
	return number + " " + bp.Version
}

// gameName spells the card a blueprint names, which is not always its Name
// field. Yu-Gi-Oh's token blueprints say "Token" in the Version and leave the
// bare art in the name - "Dual Avatar Spirit", "Generaider" - while the
// catalog files those printings as "Token: Dual Avatar Spirit". The word
// cannot ride in the variation, where the shared token guard reads it and
// refuses the listing outright, so it moves into the name instead. A name
// already saying it is left alone: "Grinder Token" must not become
// "Token: Grinder Token".
// promoShelfNeedsLabel reports whether a blueprint matched by name alone
// has to answer with a promotional printing rather than an ordinary card.
//
// It answers yes for Gundam and for One Piece's promotional shelves
// (opPromoShelves), only because those games' numbers are not unique. Their
// promotional shelves reprint another set's card under that card's own
// number, and Card Trader files them under shelves the datastore names no set
// for - "Premium Accessory and Card Set", "Gundam Championships", "Reprints".
// The edition then narrows nothing and the number answers alone, with the
// ordinary card. A shelf that sells nothing but promotional reprints
// answering with a card carrying no promotional label is a contradiction, and
// publishing it files a promo's price at the ordinary card's identity.
//
// Yu-Gi-Oh asks of a blueprint whose version says misprint or counterfeit,
// which TCGplayer sells none of: the name and number reach the genuine card.
// Its answer must be a misprint printing (shelfLabelled), not any promo.
//
// One Piece asks only the closed list. For Gundam, a shelf that names a set
// is never asked, and so is one that opens with the game's own set code:
// Bandai brands its sets that way and the catalog spells the code into the
// set name too, so "GD-01: Newtype Rising" is a set's shelf even though no
// exact lookup answers for it. The starter decks are why the code has to be
// read rather than the name looked up - the catalog files them as "Starter
// Deck 01: Heroic Beginnings", which "ST-01: Heroic Beginnings" never reaches
// by name. Of Card Trader's 37 Gundam shelves, 4 name a set, 22 carry a code,
// and the 11 left are the promotional ones this asks about.
func promoShelfNeedsLabel(b *matcher.Backend, gameID int, bp *Blueprint) bool {
	if gameID == GameOnePiece {
		return opPromoShelves[bp.Expansion.Name]
	}
	if gameID == GameYuGiOh {
		return matcher.Contains(bp.Version, "misprint") || matcher.Contains(bp.Version, "counterfeit")
	}
	if gameID != GameGundam {
		return false
	}
	if codedShelf.MatchString(bp.Expansion.Name) {
		return false
	}
	// A mapped shelf names a set, so the number no longer answers alone
	// and there is nothing left to refuse.
	_, mapped := gundamShelfSets[bp.Expansion.Name]
	if mapped {
		return false
	}
	set, err := b.GetSetByName(bp.Expansion.Name)
	return err != nil || set == nil
}

// shelfLabelled reports whether an answer carries the label
// promoShelfNeedsLabel asks for. Yu-Gi-Oh needs a misprint promo type
// ("misprint", "unlimitedmisprint", "chaosneosmisprint"); every other game
// any promo type.
func shelfLabelled(gameID int, co *matcher.CardObject) bool {
	if gameID != GameYuGiOh {
		return len(co.PromoTypes) > 0
	}
	return slices.ContainsFunc(co.PromoTypes, func(promoType string) bool {
		return strings.HasSuffix(promoType, "misprint")
	})
}

// codedShelf matches a shelf named for the set it sells, opening with that
// set's code: "GD-01: Newtype Rising", "EB-01: Eternal Nexus", and the
// lowercase "St-14: Heavy Dominion" Card Trader writes for one of them. The
// code is captured in two halves, the letters that name the line and the
// number that names the set, for the sealed names that open the same way.
var codedShelf = regexp.MustCompile(`(?i)^([a-z]{1,4})-?([0-9]{1,2})\s*[:-]\s+`)

func gameName(b *matcher.Backend, gameID int, bp *Blueprint) string {
	if gameID == GameYuGiOh && bp.Version == "Token" &&
		!matcher.Contains(bp.Name, "token") {
		return "Token: " + bp.Name
	}
	if gameID == GameFleshAndBlood {
		if spelled, found := fabNames[bp.Name]; found {
			return spelled
		}
		if name := fabPuzzleName(b, bp); name != "" {
			return name
		}
	}
	if gameID == GameYuGiOh {
		if spelled, found := ygoBlueprintNames[bp.ID]; found {
			return spelled
		}
		if spelled, found := ygoNames[bp.Name]; found {
			return spelled
		}
	}
	if gameID == GamePokemon {
		if spelled, found := pkmNames[bp.Name]; found {
			return spelled
		}
		if bp.Expansion.Name == pkmProfessorProgramShelf {
			if energy, found := strings.CutPrefix(bp.Name, "Basic "); found && strings.HasSuffix(energy, " Energy") {
				return energy
			}
		}
	}
	return bp.Name
}

func gameFoil(gameID int, product Product) bool {
	switch gameID {
	case GameMagic:
		return product.Properties.MTGFoil
	case GameLorcana:
		return product.Properties.LorcanaFoil
	case GameRiftbound:
		return product.Properties.RiftboundFoil
	case GameOnePiece:
		return product.Properties.OnePieceFoil
	case GameFleshAndBlood:
		// Every treatment the listing names is a foil, and the print run
		// beside it is not one, so the treatment alone answers the flag.
		// Yu-Gi-Oh deliberately has no arm: the rarity is its treatment,
		// so every listing reads nonfoil through the default below.
		return fabTreatment(product) != "Normal"
	case GamePokemon:
		// Only the reverse holo is a foil treatment the flag can stand for;
		// a first-edition listing is whatever its rarity makes it, and the
		// named finish above is what actually resolves either one. This
		// answers the fallback that matches on text when the blueprint
		// carries no TCGplayer id.
		return product.Properties.PokemonReverse
	}
	return false
}

// unlimitedShelf matches the Card Trader shelves that sell the unlimited run
// of a set, which it names apart from the first one ("Monarch - Unlimited"
// beside "Monarch - First").
var unlimitedShelf = regexp.MustCompile(`(?i)\bUnlimited\b`)

// carriesPromoTypes reports whether co carries every one of promoTypes.
func carriesPromoTypes(co *matcher.CardObject, promoTypes []string) bool {
	for _, pt := range promoTypes {
		if !slices.Contains(co.PromoTypes, pt) {
			return false
		}
	}
	return true
}

// gameFinish names the finish a listing prices, for the games whose
// properties name one rather than flagging it. Flesh and Blood is the only
// one so far: its treatment is a string, and the name reaches the printing's
// own Cold Foil sibling, which the boolean cannot - it has one bit for a
// game selling three treatments. A Normal listing is left to the flag.
func gameFinish(gameID int, bp *Blueprint, product Product) string {
	switch gameID {
	case GameFleshAndBlood:
		// The treatment and the print run cross, and the datastore gives
		// each crossing its own printing, so a first-edition listing has
		// to name both. Only the run is worth naming on its own: the
		// unlimited one is what a product answers with by default. A shelf
		// can state the first run where a listing leaves the flag unset.
		treatment := fabTreatment(product)
		if product.Properties.FirstEdition || (bp != nil && strings.HasSuffix(bp.Expansion.Name, " - First")) {
			return matcher.PrintingFinish("1st Edition", treatment)
		}
		if treatment == "Normal" {
			// The flag only says "not first", which names a printing
			// wherever the unlimited run exists and names nothing where
			// it does not - and Card Trader shelves the runs apart, so
			// the shelf is what can say the run outright.
			if bp != nil && unlimitedShelf.MatchString(bp.Expansion.Name) {
				return matcher.PrintingFinish("Unlimited Edition", treatment)
			}
			return ""
		}
		return treatment
	case GameYuGiOh:
		// The rarity is Yu-Gi-Oh's treatment and the print run is its
		// finish, so the run is the whole of what a listing names. Only
		// the first edition is worth naming: a product answers a lowered
		// flag with its unlimited printing already.
		if product.Properties.FirstEdition {
			return "1st Edition"
		}
	case GamePokemon:
		// Both flags name a printing the foilness cannot reach. The reverse
		// holo sits beside a holo rare's own printing, which is foil too, so
		// the flag lands on the wrong one of the pair; the first-edition run
		// sits beside the unlimited one, which the flag cannot tell it from
		// at all.
		if product.Properties.PokemonReverse {
			return "Reverse Holofoil"
		}
		// The listing flags never say a card is a holo, the blueprint's
		// version does, and a product sold in Normal and Holofoil answers
		// a listing naming neither with its Normal printing.
		treatment := ""
		if bp != nil && pkmHoloVersion.MatchString(bp.Version) && !pkmNotHoloVersion.MatchString(bp.Version) {
			treatment = "Holofoil"
		}
		if product.Properties.FirstEdition {
			return matcher.PrintingFinish("1st Edition", treatment)
		}
		return treatment
	}
	return ""
}

// foilPrintingID adopts the foil printing's id for a foil listing, which
// CardTrader files under the plain printing's. A printing that already
// carries a finish keeps its own id: an etched listing raises the same foil
// flag, and the flag has one bit for a card sold in two premium finishes, so
// answering it would walk the etched printing back onto the foil one. The
// resolved card's own name is asked, since the vendor's spelling of it may
// not be one the datastore sells in foil.
func foilPrintingID(b *matcher.Backend, cardID string) string {
	co, err := b.GetUUID(cardID)
	if err != nil || co.Foil || co.Etched {
		return cardID
	}

	// A derived token pairing's name is in no name index, so its foil is
	// asked by its TCGplayer id: its one foil treatment where it has one,
	// and "" where it was never sold in foil or is printed in two.
	if co.Identifiers["derivedTokenPair"] == "true" {
		verified := magic.VerifyTokenPairingFinish(b, co.Identifiers["tcgplayerProductId"], true)
		if verified == "" {
			return ""
		}
		foilID, err := b.MatchID(verified, true)
		if err != nil {
			return ""
		}
		return foilID
	}

	if !b.HasFoilPrinting(co.Name) {
		return cardID
	}
	foilID, err := b.MatchID(cardID, true)
	if err != nil {
		return cardID
	}
	return foilID
}

// rippleTokenBlueprint reports whether a blueprint sells a token pairing
// printed in ripple foil on one face, "Ripple Foil Front".
func rippleTokenBlueprint(bp *Blueprint) bool {
	return isTwoSidedTokenBlueprint(bp, bp.Name) && strings.Contains(bp.Version, "Ripple Foil")
}

// ripplePairingID is the pairing cardID names printed in ripple foil on the
// face the blueprint names first, which is the front; "" when the datastore
// has no such printing.
func ripplePairingID(b *matcher.Backend, bp *Blueprint, cardID string) string {
	first, _ := magic.SplitTokenPairName(ctPairName(bp.Name))
	return magic.TreatedTokenPairing(b, cardID, magic.PromoTypeRippleFoil, first)
}

// nonfoilPrintingID adopts the nonfoil printing's id for a nonfoil listing of
// a blueprint sold in both finishes, "Non-Foil / Etched Foil": its version
// names the etched finish, so every one of its listings first resolves etched.
func nonfoilPrintingID(b *matcher.Backend, bp *Blueprint, cardID string) string {
	if !strings.Contains(bp.Version, "Non-Foil") {
		return cardID
	}
	nonfoilID, err := b.MatchID(cardID, false)
	if err != nil {
		return cardID
	}
	return nonfoilID
}

// FormatBlueprints indexes blueprints by id and expansions by name, keeping
// either the sealed products or the singles.
func FormatBlueprints(blueprints []Blueprint, inExpansions []Expansion, sealed bool) (map[int]*Blueprint, map[int]string) {
	// Create a map to be able to retrieve edition name in the blueprint
	formatted := map[int]*Blueprint{}
	expansions := map[int]string{}
	for i := range blueprints {
		// Sealed is selected by exclusion, so a category cardtrader adds
		// later lands on the sealed side rather than silently vanishing;
		// accessories arrive with it and are dropped downstream by the
		// product-map resolution, which only names real sealed products.
		// A token and an oversized card are singles, whichever game
		// prints them: the sealed side would otherwise be asked about a
		// card by a name it shares with the set it came in.
		singles := false
		switch blueprints[i].CategoryID {
		case CategoryMagicSingles, CategoryMagicTokens, CategoryMagicOversized,
			CategoryLorcanaSingles, CategoryLorcanaOversized, CategoryLorcanaTokens,
			CategoryRiftboundSingles, CategoryRiftboundOversized,
			CategoryOnePieceSingles, CategoryOnePieceOversized, CategoryOnePieceDon,
			CategoryYuGiOhSingles, CategoryYuGiOhOversized,
			CategoryFleshAndBloodSingles, CategoryFleshAndBloodArtCardTokens,
			CategoryPokemonSingles, CategoryPokemonOversized,
			CategoryGundamSingles:
			singles = true
		}
		if singles == sealed {
			continue
		}

		// Keep track of blueprints as they are more accurate that the
		// information found in product
		formatted[blueprints[i].ID] = &blueprints[i]

		// Load expansions array
		_, found := expansions[blueprints[i].ExpansionID]
		if !found {
			for j := range inExpansions {
				if inExpansions[j].ID == blueprints[i].ExpansionID {
					expansions[blueprints[i].ExpansionID] = inExpansions[j].Name
				}
			}
		}

		// The name is missing from the blueprints endpoint, fill it with data
		// retrieved from the expansions endpoint
		formatted[blueprints[i].ID].Expansion.Name = expansions[blueprints[i].ExpansionID]

		// Move the blueprint properties from the custom structure from blueprints
		// to the place as expected by Preprocess()
		formatted[blueprints[i].ID].Properties = formatted[blueprints[i].ID].FixedProperties
	}

	return formatted, expansions
}

// gameEdition names the set a blueprint is sold under: its expansion's own
// name, unless gundamShelfSets or pkmShelfEditions (Jumbo versions aside)
// renames the expansion, opBlueprintEditions or ygoBlueprintEditions the
// blueprint, it is a DON!! card of "One Piece Promos", or its Pokemon version
// opens with pkmAsiaStamp.
func gameEdition(b *matcher.Backend, gameID int, bp *Blueprint) string {
	if gameID == GameGundam {
		code, found := gundamShelfSets[bp.Expansion.Name]
		if found {
			set, err := b.GetSet(code)
			if err == nil {
				return set.Name
			}
		}
	}
	if gameID == GameOnePiece {
		if edition, found := opBlueprintEditions[bp.ID]; found {
			return edition
		}
		// DON!! cards on the general promos shelf carry no number the
		// matcher can read (see the placeholder-number branch in
		// gameVariation), so the edition is the only thing left to narrow
		// them - and "One Piece Promos" itself names no set.
		if bp.Name == "DON!!" && bp.Expansion.Name == "One Piece Promos" {
			return "One Piece Promotion Cards"
		}
	}
	if gameID == GameYuGiOh {
		if edition, found := ygoBlueprintEditions[bp.ID]; found {
			return edition
		}
	}
	if gameID == GamePokemon {
		if strings.HasPrefix(bp.Version, pkmAsiaStamp) {
			return pkmSoutheastAsiaSet
		}
		if edition, found := pkmShelfEditions[bp.Expansion.Name]; found && !strings.Contains(bp.Version, "Jumbo") {
			return edition
		}
	}
	return bp.Expansion.Name
}

// unsupportedBlueprints are the blueprints whose printing no datastore
// carries, whose name or id alone would answer with another printing.
var unsupportedBlueprints = map[int]bool{
	354468: true, // Nami EB02-017, Japanese
	76010:  true, // Tour Bus From the Underworld, Oversized, sent ORCS-EN086's id
	76619:  true, // Shadow of the Six Samurai - Shien, Oversized, sent SDWA-EN041's id
	// Video game promos sold as Super Rare; TCGplayer sells the Ultra Rare only.
	80134: true, // Supersonic Skull Flame, WB01-EN001
	80136: true, // Skull Flame, WB01-EN002
	85474: true, // Infernity Archfiend, WC09-EN001
	85478: true, // Infernity Dwarf, WC09-EN002
	85476: true, // Infernity Guardian, WC09-EN003
	75605: true, // Stygian Security, WC10-EN002
	78218: true, // Warm Worm, TF04-EN001
	78220: true, // Worm Bait, TF04-EN002
	78222: true, // Regretful Rebirth, TF04-EN003
	78115: true, // Fleur Synchron, TF05-EN001
	78117: true, // Chevalier de Fleur, TF05-EN002
	78119: true, // Liberty at Last!, TF05-EN003
	76688: true, // Ape Fighter, YDT1-EN001
	76690: true, // Closed Forest, YDT1-EN002
	76692: true, // Roaring Earth, YDT1-EN003
	80138: true, // Burning Skull Head, WB01-EN003
	75603: true, // Samurai Sword Baron, WC10-EN001
	75607: true, // Stygian Sergeants, WC10-EN003
	77187: true, // Necro Fleur, WC11-EN001
	77186: true, // Sorcière de Fleur, WC11-EN002
	77188: true, // Z-One, WC11-EN003
	// Duelist of the Roses, Spanish.
	70988: true, // Blue-Eyes White Dragon, S001
	70990: true, // Dark Magician, S002
	70989: true, // Exodia the Forbidden One, S003
	// Oversized prints no datastore carries.
	238768: true, // Latias, Jumbo Oversized, Japanese
	238776: true, // Oricorio, Jumbo Oversized, Japanese
}

// riftboundPrototypeShelf holds the SAMPLE demo cards, which no datastore
// carries.
const riftboundPrototypeShelf = "Project K"

// unsupportedBlueprint reports a blueprint no datastore carries a card for.
func unsupportedBlueprint(gameID int, bp *Blueprint) bool {
	if unsupportedBlueprints[bp.ID] {
		return true
	}
	switch gameID {
	case GamePokemon:
		return pkmInserts[bp.Name] || pkmUnrowedShelves[bp.Expansion.Name]
	case GameLorcana:
		// The shelf's one printing the datastore carries has a TCGplayer id.
		return lorcanaInserts[bp.Name] || (bp.Expansion.Name == lorcanaErrataShelf && bp.TCGplayerProductID() == 0)
	case GameYuGiOh:
		return ygoInserts[bp.Name] || ygoForeignShelves[bp.Expansion.Name]
	case GameGundam:
		return gundamInserts[bp.Name]
	case GameRiftbound:
		return bp.Expansion.Name == riftboundPrototypeShelf
	case GameOnePiece:
		return bp.Expansion.Name == opDemoDeckShelf && bp.TCGplayerProductID() == 0 && len(bp.CardMarketIDs) == 0
	default:
		return false
	}
}
