package cardtrader

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// Sealed prices sealed product from Card Trader, under the same
// storefronts as the singles.
type Sealed struct {
	logCallback    mtgban.LogCallbackFunc
	maxConcurrency int
	shareCode      string

	// Only retrieve data from a single edition
	targetEdition string

	exchangeRates map[string]float64
	client        *CTAuthClient
	backend       *matcher.Backend

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord

	gameID int
}

// NewScraperSealed returns a sealed scraper for the datastore's game,
// authenticated with a full API token.
func NewScraperSealed(b *matcher.Backend, token string) (*Sealed, error) {
	id, err := sealedGameID(b.Game)
	if err != nil {
		return nil, err
	}
	ct := Sealed{}
	ct.inventory = mtgban.InventoryRecord{}
	// API is strongly rate limited, hardcode a lower amount
	ct.maxConcurrency = 2
	ct.client = NewCTAuthClient(token)
	ct.backend = b
	ct.gameID = id
	return &ct, nil
}

func (ct *Sealed) printf(format string, a ...any) {
	if ct.logCallback != nil {
		ct.logCallback("[CTSealed] "+format, a...)
	}
}

// openedWords are the description words saying a product was opened.
var openedWords = map[string]bool{
	"opened": true, "reopened": true,
}

// notOpenedRe finds the wordings saying a product was not opened.
var notOpenedRe = regexp.MustCompile(`(?i)(?:\b(?:never|not|non|un|neither)|n['’]t)(?:[\s-]+(?:been|yet|ever))*(?:[\s-]+used\s+(?:or|nor))?[\s-]+(?:re-?)?opened\b`)

// saysOpened reports whether a description calls the product opened.
// "unopened" is a word of its own, so describes never reads it as one.
func saysOpened(description string) bool {
	return describes(notOpenedRe.ReplaceAllString(description, " "), openedWords)
}

func (ct *Sealed) processEntry(ctx context.Context, channel chan<- resultChan, expansionID int, expansionName string, productMap map[int][]string) error {
	allProducts, err := ct.client.ProductsForExpansion(ctx, expansionID)
	if err != nil {
		return err
	}

	for _, products := range allProducts {
		for _, product := range products {
			uuids, found := productMap[product.BlueprintID]
			if !found {
				continue
			}

			if gameLanguage(ct.gameID, product) != "en" {
				continue
			}

			uuid := uuids[0]
			if ct.namesSecondUUID(product) && len(uuids) > 1 {
				uuid = uuids[1]
			}

			switch {
			case product.Quantity < 1,
				product.OnVacation,
				product.Bundle,
				product.Properties.Altered,
				product.Graded:
				continue
			case notTheListedCopy(product.Description),
				matcher.Contains(product.Description, "empty booster"),
				matcher.Contains(product.Description, "empty box"),
				saysOpened(product.Description),
				matcher.Contains(product.Description, "only cards"),
				matcher.Contains(product.Description, "missing"),
				matcher.Contains(product.Description, "deck box only"):
				continue
			}

			link := "https://www.cardtrader.com/cards/" + fmt.Sprint(product.BlueprintID)
			if ct.shareCode != "" {
				link += "?share_code=" + ct.shareCode
			}

			price, err := priceToUSD(product.Price.Cents, product.Price.Currency, ct.exchangeRates)
			if err != nil {
				ct.printf("%v for blueprint %d", err, product.BlueprintID)
				continue
			}

			// Assign a seller name as required by Market
			sellerName := availableMarketNames[0]
			if product.User.SealedZero {
				sellerName = availableMarketNames[1]
				if strings.Contains(strings.ToLower(product.User.Name), "day ready") {
					sellerName = availableMarketNames[2]
				}
			}

			channel <- resultChan{
				cardID: uuid,
				invEntry: &mtgban.InventoryEntry{
					Conditions: mtgban.NM,
					Price:      price,
					Quantity:   product.Quantity,
					Available:  product.Quantity,
					URL:        link,
					SellerName: sellerName,
					Bundle:     product.User.SealedZero,
					OriginalID: fmt.Sprint(product.BlueprintID),
					InstanceID: fmt.Sprint(product.ID),
					CustomFields: map[string]string{
						"SubSellerName": product.User.Name,
						"SubSellerGeo":  product.User.CountryCode,
					},
				},
			}
		}
	}

	return nil
}

// namesSecondUUID reports whether a listing prices the second of a blueprint's
// uuids: the foil printing, or the 1st Edition run in a game that sells one.
func (ct *Sealed) namesSecondUUID(product Product) bool {
	if ct.sellsPrintRuns() {
		return product.Properties.FirstEdition
	}
	return gameFoil(ct.gameID, product)
}

// sellsPrintRuns reports whether the game's sealed products come in a 1st
// Edition and an Unlimited run. None of them has a foil.
func (ct *Sealed) sellsPrintRuns() bool {
	return ct.gameID == GameYuGiOh || ct.gameID == GamePokemon
}

// sealedIndex is what the datastore's sealed identifiers say about a
// blueprint: its own cardtraderId, and the TCGplayer id both sides carry.
type sealedIndex struct {
	byID  map[int][]string
	byTCG map[int][]string
	// holders is every product a cardtraderId reaches, outside Magic: no other
	// blueprint is placed on one.
	holders map[string]bool
}

// blueprintMatch is matchBlueprint's answer for one blueprint.
type blueprintMatch struct {
	// uuids is every product the blueprint prices: a foil listing goes on
	// the second where there are two.
	uuids []string
	how   mtgban.SealedVia
	// reason is the drop reason of a skipped blueprint, or the resolver's
	// refusal.
	reason string
}

// looseCardSetRe is the version of a blueprint that sells the cards of a drop
// as a set: "4 Card Set".
var looseCardSetRe = regexp.MustCompile(`(?i)^\d+ cards? set$`)

// sealedUnlinked is the reason for a Magic blueprint no id links. Load never
// counts it, and MatchSealedCatalog does not match Magic.
const sealedUnlinked = "unlinked id"

// subsumedReason is the refusal reported for a blueprint the pruning dropped.
const subsumedReason = "subsumed by another listing"

// matchBlueprint settles one sealed blueprint. The datastore's own
// cardtraderId index settles a blueprint for good; one it does not answer is
// routed through the TCGplayer id both sides carry. The leftovers resolve by
// name, the way the cardmarket sealed scraper resolves the same leftovers -
// except for Magic, whose sealed namespace is too collision-prone to trust a
// name alone. Outside Magic, neither fallback lands on a product that holds
// a cardtraderId of its own. An answer reads its own blueprint alone, so the
// order the blueprints are asked in changes nothing.
func (ct *Sealed) matchBlueprint(id int, bp *Blueprint, index sealedIndex) blueprintMatch {
	if uuids, found := index.byID[id]; found {
		return blueprintMatch{uuids: uuids, how: mtgban.SealedByID}
	}
	if ct.backend.IgnoresSealedID("cardtraderId", strconv.Itoa(id)) {
		return blueprintMatch{how: mtgban.SealedSkipped, reason: mtgban.SealedIgnored}
	}
	match := ct.matchUnlinked(bp, index)
	if slices.ContainsFunc(match.uuids, func(uuid string) bool { return index.holders[uuid] }) {
		return blueprintMatch{how: mtgban.SealedRefused, reason: sealedHoldsOwnID}
	}
	return match
}

// sealedOtherEdition is the refusal of a name whose blueprint version says it
// is another edition than the one the name reaches.
const sealedOtherEdition = "version names another edition"

// namesEUEdition says one part of a blueprint's version, which CardTrader
// joins with " | ", names a European edition: "Empty Tin | European Version".
func namesEUEdition(part string) bool {
	for _, eu := range []string{"EU Version", "European Version", "European Edition"} {
		if matcher.Equals(part, eu) {
			return true
		}
	}
	return false
}

// sealedHoldsOwnID is the refusal of a blueprint that its TCGplayer id or its
// name puts on a product whose cardtraderId the datastore already lists.
const sealedHoldsOwnID = "product holds its own CardTrader id"

// matchUnlinked settles a blueprint whose id the datastore lacks.
func (ct *Sealed) matchUnlinked(bp *Blueprint, index sealedIndex) blueprintMatch {
	// A complete set of loose cards can carry the TCGplayer id of the sealed
	// drop it was cut from, and would price the drop at the cards' price.
	if bp.CategoryID == CategoryMagicCompleteSets && looseCardSetRe.MatchString(bp.Version) {
		return blueprintMatch{how: mtgban.SealedSkipped, reason: "loose cards"}
	}
	// An unlinked blueprint carries a zero id; the singles path skips
	// those, and looking one up would funnel every such listing onto
	// whatever product shares the missing link.
	if bp.TCGplayerID != 0 {
		if uuids, found := index.byTCG[bp.TCGplayerID]; found {
			return blueprintMatch{uuids: uuids, how: mtgban.SealedByBridge}
		}
	}
	if ct.gameID == GameMagic {
		return blueprintMatch{how: mtgban.SealedSkipped, reason: sealedUnlinked}
	}

	// Cardtrader links only some of its sealed blueprints to a
	// TCGplayer product, and the rest carry no id to route through -
	// most of a set's boxes and kits among them. A sealed catalog is
	// named things. The accessories sharing the sealed side - binders,
	// dice, sleeves, empty boxes - name no product of ours and drop
	// out here.
	skipped, why := sealedNamePassSkips(bp)
	if skipped {
		return blueprintMatch{how: mtgban.SealedSkipped, reason: why}
	}
	// The version is where CardTrader writes what the name leaves out: an
	// 18-booster box is the datastore's half box, and an EU edition is not
	// the plain product its name reaches.
	switch {
	case bp.Version == "18 Boosters":
		half := *bp
		half.Name = strings.Replace(bp.Name, "Booster Box", "Half Booster Box", 1)
		bp = &half
	case slices.ContainsFunc(strings.Split(bp.Version, "|"), namesEUEdition):
		return blueprintMatch{how: mtgban.SealedRefused, reason: sealedOtherEdition}
	}
	// The expansion is the other half of what CardTrader knows about
	// a product: it shelves the two print runs of a Flesh and Blood
	// set apart ("Crucible of War - Unlimited") while naming both
	// blueprints the same, so a name that reaches both runs and
	// refuses can still be settled by the shelf it sits on.
	uuid, err := ct.backend.ResolveSealedWithHint(bp.Name, bp.Expansion.Name)
	// The set code some storefronts open a sealed name with is the
	// vendor's filing, not a word of the product: the resolver's
	// vocabulary is built from set names and never sees a code, so
	// the letters read as the vendor naming something else. Retried
	// and never substituted, so the trim can turn a refusal into an
	// answer and can never turn one answer into another.
	if err != nil {
		trimmed := sealedNameWithoutShelfCode(bp)
		if trimmed != bp.Name {
			uuid, err = ct.backend.ResolveSealedWithHint(trimmed, bp.Expansion.Name)
		}
	}
	if err != nil {
		return blueprintMatch{how: mtgban.SealedRefused, reason: err.Error()}
	}
	// A Pokemon Center version is the edition only when the product reached
	// names it; a plain product reached by the same words is another one.
	if matcher.Equals(bp.Version, "Pokémon Center") {
		co, err := ct.backend.GetUUID(uuid)
		if err != nil || !matcher.Contains(co.Name, "Pokemon Center") {
			return blueprintMatch{how: mtgban.SealedRefused, reason: sealedOtherEdition}
		}
	}
	return blueprintMatch{uuids: []string{uuid}, how: mtgban.SealedByName}
}

// shared is the answer as every sealed scraper reports it. Of several uuids,
// it names the first, the one the landing settled on, which for a product
// routed across print runs is not always the one processEntry prices a
// listing onto.
func (match blueprintMatch) shared(id int, bp *Blueprint) mtgban.SealedMatch {
	out := mtgban.SealedMatch{
		StoreID: strconv.Itoa(id),
		Name:    bp.Name,
		Via:     match.how,
		Reason:  match.reason,
	}
	if len(match.uuids) > 0 {
		out.UUID = match.uuids[0]
	}
	return out
}

// sealedPlacement is what placeBlueprints builds from the blueprints.
type sealedPlacement struct {
	// productMap is the products to price by blueprint id, every product
	// the datastore's cardtraderIds name included.
	productMap map[int][]string
	// matches holds what each blueprint settled as, with the pruned ones
	// refused: what MatchSealedCatalog reports.
	matches map[int]mtgban.SealedMatch
}

// placeBlueprints settles every blueprint through matchBlueprint, logging
// each one the resolver refuses - a skipped blueprint is not ours and says
// nothing - and prunes the names that reached a product
// another blueprint names in fewer words. Every blueprint is settled before
// the pruning looks at any of them, as it was when the id, bridge and name
// passes ran one after the other.
func (ct *Sealed) placeBlueprints(blueprints map[int]*Blueprint) sealedPlacement {
	productMap := ct.backend.BuildSealedProductMap("cardtraderId")
	ct.printf("Loaded %d sealed products", len(productMap))
	index := sealedIndex{
		byID:  maps.Clone(productMap),
		byTCG: ct.backend.BuildSealedProductMap("tcgplayerProductId"),
	}
	if ct.gameID != GameMagic {
		index.holders = map[string]bool{}
		for _, uuids := range index.byID {
			for _, uuid := range uuids {
				index.holders[uuid] = true
			}
		}
	}

	ids := slices.Sorted(maps.Keys(blueprints))
	settled := make(map[int]blueprintMatch, len(ids))
	matches := make(map[int]mtgban.SealedMatch, len(ids))
	var bridged int
	for _, id := range ids {
		match := ct.matchBlueprint(id, blueprints[id], index)
		settled[id] = match
		matches[id] = match.shared(id, blueprints[id])
		if match.how == mtgban.SealedByBridge {
			productMap[id] = match.uuids
			bridged++
		}
	}
	ct.printf("Mapped %d sealed products through the TCGplayer id", bridged)

	if ct.gameID == GameMagic {
		return sealedPlacement{productMap: productMap, matches: matches}
	}

	var resolved int
	dropped := map[string]int{}
	named := map[string][]int{}
	for _, id := range ids {
		match := settled[id]
		switch match.how {
		case mtgban.SealedRefused:
			// A name the resolver turns down is the whole reason this
			// scraper prices a fraction of the catalog, so say which
			// name and which refusal, the way the singles path does.
			ct.printf("%q (%d): %s", blueprints[id].Name, id, match.reason)
			dropped[match.reason]++
		case mtgban.SealedByName:
			productMap[id] = match.uuids
			named[match.uuids[0]] = append(named[match.uuids[0]], id)
			resolved++
		}
	}
	names := make(map[int]string, len(blueprints))
	for id, bp := range blueprints {
		names[id] = bp.Name
	}
	pruned := mtgban.DropSealedExtras(ct.backend, names, productMap, named, ct.printf)
	resolved -= pruned
	if pruned > 0 {
		dropped["names a product built on another"] += pruned
	}
	if resolved > 0 {
		ct.printf("Resolved %d more sealed products by name", resolved)
	}
	for _, reason := range slices.Sorted(maps.Keys(dropped)) {
		ct.printf("Dropped %d blueprints: %s", dropped[reason], reason)
	}

	for id, match := range matches {
		_, kept := productMap[id]
		if match.UUID != "" && !kept {
			match.UUID, match.Via, match.Reason = "", mtgban.SealedRefused, subsumedReason
			matches[id] = match
		}
	}
	if ct.sellsPrintRuns() {
		ct.backend.RoutePrintRuns(productMap, index.holders)
	}
	return sealedPlacement{productMap: productMap, matches: matches}
}

// matchCatalog is MatchSealedCatalog past the fetch: one match per blueprint,
// sorted by blueprint id.
func (ct *Sealed) matchCatalog(blueprints map[int]*Blueprint) []mtgban.SealedMatch {
	placed := ct.placeBlueprints(blueprints)
	out := make([]mtgban.SealedMatch, 0, len(placed.matches))
	for _, id := range slices.Sorted(maps.Keys(placed.matches)) {
		out = append(out, placed.matches[id])
	}
	return out
}

// sealedGameID is the Card Trader catalog number of a game the sealed
// scraper is built for.
func sealedGameID(game matcher.Game) (int, error) {
	id, found := ctGames[game]
	// An unknown game would not error anywhere later: its listings would
	// simply all fail the language read and the scraper would run empty.
	if !found {
		return 0, fmt.Errorf("unsupported game %q", game)
	}
	return id, nil
}

// newSealedMatcher is the part of a sealed scraper the matching needs: the
// backend and its game, which must not be Magic, whose sealed map is ids
// alone. It holds no client and no credential.
func newSealedMatcher(b *matcher.Backend) (*Sealed, error) {
	id, err := sealedGameID(b.Game)
	if err != nil {
		return nil, err
	}
	if id == GameMagic {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	// API is strongly rate limited, as NewScraperSealed has it
	return &Sealed{backend: b, gameID: id, maxConcurrency: 2}, nil
}

// MatchSealedCatalog fetches the sealed blueprints of the backend's game and
// reports how each one is matched to the datastore, the way Load matches it,
// pricing nothing. It refuses Magic and the games the sealed scraper is not
// built for. It is strict where Load is tolerant: an expansion that fails to
// fetch fails the call, naming how many were skipped and the first, rather
// than leaving its blueprints out of the answer.
func MatchSealedCatalog(ctx context.Context, b *matcher.Backend, token string) ([]mtgban.SealedMatch, error) {
	ct, err := newSealedMatcher(b)
	if err != nil {
		return nil, err
	}
	if token == "" {
		return nil, errors.New("missing Card Trader token")
	}
	return ct.matchSealedCatalog(ctx, NewCTAuthClient(token))
}

// matchSealedCatalog is the export's fetch and match, over client.
func (ct *Sealed) matchSealedCatalog(ctx context.Context, client *CTAuthClient) ([]mtgban.SealedMatch, error) {
	var skips expansionSkips
	blueprintsRaw, expansionsRaw, err := BlueprintsForGameID(ctx, client, ct.gameID, "", ct.maxConcurrency, skips.logf)
	if err != nil {
		return nil, err
	}
	err = skips.err()
	if err != nil {
		return nil, err
	}
	blueprints, _ := FormatBlueprints(blueprintsRaw, expansionsRaw, true)
	// An empty answer would read as every id of the game withdrawn.
	if len(blueprints) == 0 {
		return nil, fmt.Errorf("no sealed blueprints for %q", ct.backend.Game)
	}
	return ct.matchCatalog(blueprints), nil
}

// sealedNameWithoutShelfCode takes the letters of a set code off the head of a
// product name, when they are the letters of the code its own shelf opens
// with. The number stays: the catalog spells it into the product's own name
// ("Starter Deck 10: Generation Pulse"), and dropping it loses the one word
// that tells the starter decks apart.
func sealedNameWithoutShelfCode(bp *Blueprint) string {
	name := codedShelf.FindStringSubmatch(bp.Name)
	if name == nil {
		return bp.Name
	}
	shelf := codedShelf.FindStringSubmatch(bp.Expansion.Name)
	if shelf == nil || !strings.EqualFold(name[1], shelf[1]) || name[2] != shelf[2] {
		return bp.Name
	}
	return name[2] + " " + bp.Name[len(name[0]):]
}

// accessoryWords name what CardTrader files in each of its accessory
// categories. An empty word skips the whole category: no blueprint filed there
// lands on a product by id, bridge or name, and every refusal in it is an
// accessory. For the rest a category alone is not enough to turn a blueprint
// down, since CardTrader files real sealed product among the accessories by
// mistake often enough to matter, and a blueprint resolving to the product it
// actually is should keep doing so.
//
// A blueprint that is filed as an accessory and named as one is the case
// there is no doubt about. Every sealed product a set holds shares its
// wording, so a deck box named for the collection it was packed in resolves
// to that collection and prices a ten-euro box at the collection's fifty:
// "Marnie Premium Tournament Collection Deck Box" is not the Marnie Premium
// Tournament Collection Box, whatever the resolver forgives.
var accessoryWords = map[int]string{
	CategoryMagicDeckBoxes: "deck box", CategoryYuGiOhDeckBoxes: "deck box",
	CategoryPokemonDeckBoxes: "", CategoryLorcanaDeckBoxes: "deck box",
	CategoryOnePieceDeckBoxes: "", CategoryRiftboundDeckBoxes: "",
	CategoryGundamDeckBoxes: "",

	CategoryMagicSleeves: "sleeve", CategoryYuGiOhSleeves: "sleeve",
	CategoryPokemonSleeves: "", CategoryLorcanaSleeves: "sleeve",
	CategoryOnePieceSleeves: "sleeve", CategoryRiftboundSleeves: "sleeve",
	CategoryFleshAndBloodSleeves: "sleeve",
	CategoryGundamSleeves:        "sleeve",

	CategoryMagicPlaymats: "playmat", CategoryYuGiOhPlaymats: "",
	CategoryPokemonPlaymats: "", CategoryLorcanaPlaymats: "playmat",
	CategoryOnePiecePlaymats: "playmat", CategoryRiftboundPlaymats: "playmat",
	CategoryFleshAndBloodPlaymats: "playmat",
	CategoryGundamPlaymats:        "playmat",

	CategoryMagicAlbums: "album", CategoryYuGiOhAlbums: "",
	CategoryPokemonAlbums: "", CategoryLorcanaAlbums: "",
	CategoryOnePieceAlbums: "album", CategoryRiftboundAlbums: "",

	CategoryMagicDice: "dice", CategoryYuGiOhDice: "",
	CategoryPokemonDice: "", CategoryFleshAndBloodDice: "",
	CategoryGundamDice: "", CategoryLorcanaDice: "",

	CategoryMagicDividers: "divider", CategoryYuGiOhDividers: "divider",
	CategoryPokemonDividers: "divider",

	CategoryPokemonMemorabilia: "", CategoryLorcanaMemorabilia: "",
	CategoryOnePieceMemorabilia: "", CategoryRiftboundMemorabilia: "",
	CategoryGundamMemorabilia: "", CategoryYuGiOhMemorabilia: "field center card",

	CategoryPokemonEmptyBoxsStorage: "", CategoryLorcanaStorageBoxes: "",

	CategoryLorcanaBooks: "", CategoryFleshAndBloodBooksGuides: "",
	CategoryOnePieceUncutSheets: "",

	CategoryLorcanaCompleteSets: "", CategoryFleshAndBloodCompleteSets: "",
}

// sealedNamePassSkips reports whether a blueprint must not be asked of the
// sealed-name resolver at all, and what to call the refusal in the tally.
func sealedNamePassSkips(bp *Blueprint) (bool, string) {
	if matcher.SealedIsLanguageVariant(bp.Name) || bp.soldOnlyAbroad() {
		return true, "language variant"
	}
	if matcher.SealedIsEmptyPackaging(bp.Name) {
		return true, "empty packaging"
	}
	word, filed := accessoryWords[bp.CategoryID]
	if filed && (word == "" || strings.Contains(strings.ToLower(bp.Name), word)) {
		return true, "accessory"
	}
	return false, ""
}

// soldOnlyAbroad reports whether a blueprint names the languages it is sold in
// and English is not one of them. A blueprint naming none says nothing.
func (bp *Blueprint) soldOnlyAbroad() bool {
	return len(bp.Languages) > 0 && !slices.Contains(bp.Languages, "en")
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (ct *Sealed) Load(ctx context.Context) error {
	rates, err := mtgban.GetExchangeRates(ctx)
	if err != nil {
		return err
	}
	ct.exchangeRates = rates

	if ct.targetEdition != "" {
		ct.printf("-> only targeting edition %s", ct.targetEdition)
	}
	var skips expansionSkips
	logf := func(format string, a ...any) {
		ct.printf(format, a...)
		skips.logf(format, a...)
	}
	blueprintsRaw, expansionsRaw, err := BlueprintsForGameID(ctx, ct.client, ct.gameID, ct.targetEdition, ct.maxConcurrency, logf)
	if err != nil {
		return err
	}
	ct.printf("Retrieved %d global sets", len(expansionsRaw))
	ct.printf("Found %d blueprints", len(blueprintsRaw))

	blueprints, expansions := FormatBlueprints(blueprintsRaw, expansionsRaw, true)
	ct.printf("Parsing %d expansions", len(expansions))

	placed := ct.placeBlueprints(blueprints)
	// An id missing from part of the catalog may be in the rest of it
	if ct.targetEdition == "" && skips.err() == nil {
		ct.logMissingIDs(blueprints)
	}
	ct.priceSealed(ctx, placed, expansions)

	ct.inventoryDate = time.Now()

	return nil
}

// logMissingIDs names each product whose cardtraderId is none of the sealed
// blueprints, which have to be the game's whole catalog: CardTrader withdrew
// the blueprint, or the id is wrong. The product goes unpriced, and outside
// Magic the id still keeps every other blueprint off it.
func (ct *Sealed) logMissingIDs(blueprints map[int]*Blueprint) {
	// An empty catalog is a broken fetch, not every id withdrawn
	if len(blueprints) == 0 {
		return
	}
	productMap := ct.backend.BuildSealedProductMap("cardtraderId")
	for _, id := range slices.Sorted(maps.Keys(productMap)) {
		_, listed := blueprints[id]
		if listed {
			continue
		}
		co, err := ct.backend.GetUUID(productMap[id][0])
		if err != nil {
			continue
		}
		ct.printf("%s holds cardtraderId %d, which CardTrader does not list as sealed", co, id)
	}
}

// priceSealed reads every expansion's listings onto the placed blueprints,
// then says how many blueprints it priced, by how each was placed.
func (ct *Sealed) priceSealed(ctx context.Context, placed sealedPlacement, expansions map[int]string) {
	productMap := placed.productMap

	type expItem struct {
		id   int
		name string
	}
	expItems := make([]expItem, 0, len(expansions))
	for id, name := range expansions {
		expItems = append(expItems, expItem{id, name})
	}

	lost := mtgban.WorkerPool(ctx, ct.maxConcurrency, expItems,
		func(ctx context.Context, item expItem, results chan<- resultChan) error {
			ct.printf("Processing %s [%d]", item.name, item.id)
			return ct.processEntry(ctx, results, item.id, item.name, productMap)
		},
		func(result resultChan) {
			err := ct.inventory.AddCheapest(result.cardID, result.invEntry)
			if err != nil {
				ct.printf("%v", err)
			}
		},
		ct.printf,
	)
	if lost > 0 {
		ct.printf("Lost %d of %d expansions", lost, len(expItems))
	}

	byID, bridged, named := pricedBlueprints(ct.inventory, placed)
	ct.printf("Priced %d products by id, %d through a bridge, %d by name", byID, bridged, named)
}

// pricedBlueprints counts the placed blueprints the inventory holds an entry
// for, each once however many entries it holds, by how it was placed. A
// blueprint the catalog did not list is placed by the datastore's id. It
// undercounts by design: AddCheapest keeps one entry per uuid,
// condition and storefront, so two blueprints priced onto one uuid can
// leave one entry, and the blueprint it dropped is not counted.
func pricedBlueprints(inventory mtgban.InventoryRecord, placed sealedPlacement) (byID, bridged, named int) {
	priced := map[string]bool{}
	for _, entries := range inventory {
		for _, entry := range entries {
			priced[entry.OriginalID] = true
		}
	}
	via := map[int]mtgban.SealedVia{}
	for id := range placed.productMap {
		if !priced[strconv.Itoa(id)] {
			continue
		}
		via[id] = mtgban.SealedByID
		if match, found := placed.matches[id]; found {
			via[id] = match.Via
		}
	}
	return mtgban.CountSealedVia(via)
}

// Inventory returns what Load collected. See mtgban.Seller.
func (ct *Sealed) Inventory() mtgban.InventoryRecord {
	return ct.inventory
}

// MarketNames names the sub-sellers this market splits into. See
// mtgban.Market.
func (ct *Sealed) MarketNames() []string {
	return availableMarketNames
}

var name2shorthandSealed = map[string]string{
	"Card Trader":      "CTSealed",
	"Card Trader Zero": "CT0Sealed",
	"Card Trader 1DR":  "CT1DRSealed",
}

// InfoForScraper describes one of the sub-scrapers named above.
func (ct *Sealed) InfoForScraper(name string) mtgban.ScraperInfo {
	info := ct.Info()
	info.Name = name
	info.Shorthand = name2shorthandSealed[name]
	return info
}

// Info describes this scraper. See mtgban.Scraper.
func (ct *Sealed) Info() (info mtgban.ScraperInfo) {
	info.Name = "Card Trader Sealed"
	info.Shorthand = "CTSealedWrapper"
	info.Family = family
	info.InventoryTimestamp = &ct.inventoryDate
	info.CountryFlag = "EU"
	info.SealedMode = true
	info.Game = ct.backend.Game
	return
}
