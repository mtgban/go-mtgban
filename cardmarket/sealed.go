package cardmarket

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	cm "github.com/mtgban/go-cardmarket"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// Sealed prices sealed product from Cardmarket's marketplace,
// reading the listings themselves rather than a price guide.
type Sealed struct {
	logCallback    mtgban.LogCallbackFunc
	maxConcurrency int
	affiliate      string

	// Optional field to select a single edition to go through
	targetEdition string
	// Optional field to select a single product name to go through
	targetProduct string

	// tcgBridge maps a Cardmarket product id to the TCGplayer id of the
	// same sealed product, for datastores that do not catalog cardmarket's
	// own ids (riftbound, lorcana). bantool builds it from cardtrader's
	// blueprints, the one source linking the two marketplaces; the scraper
	// itself stays vendor-pure and receives it as plain data.
	tcgBridge map[int]int

	inventoryDate time.Time
	exchangeRate  float64

	inventory mtgban.InventoryRecord

	client *cm.Client

	gameID cm.Game

	// backend is the datastore this scraper matches against.
	backend *matcher.Backend
}

func (mkm *Sealed) printf(format string, a ...any) {
	if mkm.logCallback != nil {
		mkm.logCallback("[MKMSealed] "+format, a...)
	}
}

// NewScraperSealed returns a sealed scraper matching against b,
// authenticated with an app token and secret.
func NewScraperSealed(b *matcher.Backend, appToken, appSecret string) (*Sealed, error) {
	game := b.Game
	id, found := mkmGames[game]
	if !found {
		return nil, fmt.Errorf("unsupported game %q", game)
	}
	mkm := Sealed{}
	mkm.inventory = mtgban.InventoryRecord{}
	mkm.client = cm.NewClient(appToken, appSecret)
	mkm.maxConcurrency = defaultConcurrency
	mkm.gameID = id
	mkm.backend = b
	return &mkm, nil
}

// List of comments commonly used to describe something that it is not
// actually sealed (usually offered at a lower price)
var notSealedComments = []string{
	"abierto",
	"all cards sleeved",
	"cards only",
	"damaged",
	"deck only",
	"empty",
	"just",
	"missing",
	"no box",
	"no rulebook",
	"no scellé",
	"not sealed",
	"only 60 cards",
	"only box",
	"only cards",
	"only the deck",
	"ouvert",
	"sampler",
	"sans",
	"seulement",
	"unsealed",
	"without",
}

// openedRe finds the whole words saying a product was opened or used, in
// English and Dutch.
var openedRe = regexp.MustCompile(`(?i)(?:^|\PL)(?:open|opened|openned|opening|openbox|reopened|used|geopende?|opengemaakt)(?:\PL|$)`)

// notOpenedRe finds the wordings saying it was not. "unopened" and "unused"
// are words of their own, which openedRe never reads.
var notOpenedRe = regexp.MustCompile(`(?i)(?:\b(?:never|not|non|un|neither|niet|nooit)|n['’]t)(?:[\s-]+(?:been|yet|ever))*[\s-]+` +
	`(?:re-?)?(?:open|opened|used|geopend)(?:\s+(?:or|nor|of)\s+(?:re-?)?(?:open|opened|used|geopend))*\b`)

// saysOpened reports whether a comment calls the product opened or used.
func saysOpened(comments string) bool {
	return openedRe.MatchString(notOpenedRe.ReplaceAllString(comments, " "))
}

func (mkm *Sealed) processProduct(ctx context.Context, channel chan<- responseChan, idProduct int, uuids []string) error {
	var done bool
	var page int
	var foundNF, foundF bool

	// Query max 5 pages (500 articles) if prices aren't found
	for !done && page < 5 {
		// We process a tenth of the typical request because we only need the first few results
		// But if there are multiple ids for the same product (ie foil SLDs), then we query more
		entities := cm.MaxEntities / 10
		if len(uuids) > 1 {
			entities = cm.MaxEntities
		}

		articles, total, _, err := mkm.client.Articles(ctx, idProduct, defaultArticleFilter, page, entities)
		if err != nil {
			return err
		}
		page++

		if len(articles) == 0 {
			break
		}

		for _, article := range articles {
			if article.Price == 0 {
				continue
			}

			// The second uuid is the foil printing, or the 1st Edition run.
			second := mkm.namesSecondUUID(article)
			uuid := uuids[0]
			if second && len(uuids) > 1 {
				uuid = uuids[1]
			}

			// Skip if we already found the related price
			if len(uuids) > 1 && ((foundNF && !second) || (foundF && second)) {
				continue
			}

			// Skip all the silly non-really-sealed listings
			skip := saysOpened(article.Comments)
			for _, comment := range notSealedComments {
				if matcher.Contains(article.Comments, comment) {
					skip = true
					break
				}
			}
			if skip {
				continue
			}

			link := cm.BuildURL(mkm.gameID, article.IDProduct, cm.URLOption{
				Foil:        onlyIf(article.IsFoil),
				FirstEd:     onlyIf(article.IsFirstEd),
				ReverseHolo: onlyIf(article.IsReverseHolo),
				Signed:      cm.None,
				Altered:     cm.None,
				Language:    cm.LanguageEnglish,
				Affiliate:   mkm.affiliate,
			})
			out := responseChan{
				cardID: uuid,
				entry: mtgban.InventoryEntry{
					Conditions: mtgban.NM,
					Price:      article.Price * mkm.exchangeRate,
					Quantity:   article.Count,
					SellerName: article.Seller.Username,
					URL:        link,
					OriginalID: fmt.Sprint(article.IDProduct),
					InstanceID: fmt.Sprint(article.IDArticle),
				},
			}
			channel <- out

			// Only keep the first price found for each uuid
			if second {
				foundF = true
			} else {
				foundNF = true
			}
			if len(uuids) == 1 || (foundNF && foundF) {
				done = true
				break
			}
		}

		// Content-Range says the listing's true total up front; once this
		// page has covered it, another page can only come back empty.
		if contentRangeCovered(page, entities, total) {
			break
		}
	}

	return nil
}

// namesSecondUUID reports whether a listing prices the second of a product's
// uuids: the foil printing, or the 1st Edition run in a game that sells one.
func (mkm *Sealed) namesSecondUUID(article cm.Article) bool {
	if mkm.sellsPrintRuns() {
		return article.IsFirstEd
	}
	return article.IsFoil
}

// sellsPrintRuns reports whether the game's sealed products come in a 1st
// Edition and an Unlimited run. None of them has a foil.
func (mkm *Sealed) sellsPrintRuns() bool {
	return mkm.gameID == cm.GameYuGiOh || mkm.gameID == cm.GamePokemon
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (mkm *Sealed) Load(ctx context.Context) error {
	rate, err := mtgban.GetExchangeRate(ctx, "EUR")
	if err != nil {
		return err
	}
	mkm.exchangeRate = rate

	lookup := mkm.newLookup()
	mkm.printf("Loaded %d sealed products", len(lookup.byID))
	if lookup.bridged != nil {
		mkm.printf("Bridged %d sealed products through the TCGplayer id", len(lookup.bridged))
	}

	productList, err := cm.DownloadProductListSealed(ctx, mkm.gameID)
	if err != nil {
		return err
	}
	mkm.printf("Loaded %d mkm products", len(productList))

	mkm.addPrintRuns(&lookup, productList)
	placed := mkm.placeProducts(productList, lookup)
	mkm.logMissingIDs(productList, lookup.byID)
	if placed.resolved > 0 {
		mkm.printf("Resolved %d more sealed products by name", placed.resolved)
	}
	for _, reason := range slices.Sorted(maps.Keys(placed.dropped)) {
		mkm.printf("Dropped %d products: %s", placed.dropped[reason], reason)
	}
	productMap, productIDs := placed.productMap, placed.productIDs
	mkm.printf("Mapped %d mkm products to sealed products", len(productIDs))

	lost := mtgban.WorkerPool(ctx, mkm.maxConcurrency, productIDs,
		func(ctx context.Context, idProduct int, channel chan<- responseChan) error {
			uuids := productMap[idProduct]
			co, err := mkm.backend.GetUUID(uuids[0])
			if err != nil {
				return nil
			}
			if mkm.targetEdition != "" && mkm.targetEdition != co.Edition && mkm.targetEdition != co.SetCode {
				return nil
			}

			mkm.printf("Processing %s (%d/%d)...", co, slices.Index(productIDs, idProduct)+1, len(productIDs))

			err = mkm.processProduct(ctx, channel, idProduct, uuids)
			if err != nil {
				return fmt.Errorf("%s (%d) %w", co, idProduct, err)
			}
			return nil
		},
		mkm.addResult,
		mkm.printf,
	)
	if lost > 0 {
		mkm.printf("Lost %d of %d products", lost, len(productIDs))
	}

	mkm.printf("Total number of requests: %d", mkm.client.RequestNo())
	mkm.printf("Total number of products found: %d", len(mkm.inventory))
	mkm.printPriced(placed)
	mkm.inventoryDate = time.Now()
	return nil
}

// logMissingIDs names each product whose mcmId, a key of byID, is not in
// Cardmarket's sealed product list: Cardmarket withdrew it, or the id is
// wrong. The product goes unpriced, and outside Magic the id still keeps every
// other listing off it.
func (mkm *Sealed) logMissingIDs(productList []cm.ProductList, byID map[int][]string) {
	// An empty catalog is a broken fetch, not every id withdrawn
	if len(productList) == 0 {
		return
	}
	listed := map[int]bool{}
	for _, product := range productList {
		listed[product.IDProduct] = true
	}
	for _, id := range slices.Sorted(maps.Keys(byID)) {
		if listed[id] {
			continue
		}
		co, err := mkm.backend.GetUUID(byID[id][0])
		if err != nil {
			continue
		}
		mkm.printf("%s holds mcmId %d, which Cardmarket does not list as sealed", co, id)
	}
}

// addResult records one listing processProduct found.
func (mkm *Sealed) addResult(result responseChan) {
	err := mkm.inventory.AddStrict(result.cardID, &result.entry)
	if err != nil {
		_, cerr := mkm.backend.GetUUID(result.cardID)
		if cerr != nil {
			mkm.printf("%s - %s: %s", result.entry.OriginalID, cerr.Error(), result.cardID)
			return
		}
		mkm.printf("%s - %s", result.entry.OriginalID, err.Error())
	}
}

// printPriced says how many Cardmarket products the run priced, by how each
// was placed. The print runs count by name, since their index reads a name.
func (mkm *Sealed) printPriced(placed sealedPlacement) {
	byID, bridged, named := pricedProducts(mkm.inventory, placed)
	mkm.printf("Priced %d products by id, %d through a bridge, %d by name", byID, bridged, named)
}

// pricedProducts counts the placed products the inventory holds an entry for,
// each once however many entries it holds, by how it was placed.
func pricedProducts(inventory mtgban.InventoryRecord, placed sealedPlacement) (byID, bridged, named int) {
	priced := map[string]bool{}
	for _, entries := range inventory {
		for _, entry := range entries {
			priced[entry.OriginalID] = true
		}
	}
	via := map[int]mtgban.SealedVia{}
	for id := range placed.productMap {
		if priced[strconv.Itoa(id)] {
			via[id] = placed.matches[id].Via
		}
	}
	return mtgban.CountSealedVia(via)
}

// nameFallback reports whether what the datastore has no Cardmarket id for
// resolves by name instead, as it does in every game but Magic. The TCGplayer
// bridge settles what an id can settle and the resolver catches the rest. The
// name pass itself runs without a bridge; the registered scraper is refused
// one short of it (see SealedBridgeUseOf), a name being the weaker evidence.
func (mkm *Sealed) nameFallback() bool {
	return mkm.gameID != cm.GameMagic
}

// newLookup is the part of matchProduct's lookup that needs no catalog: the
// datastore's Cardmarket ids, and the bridge where the game falls back on
// names and one was given, and the products no fallback may land on.
func (mkm *Sealed) newLookup() sealedLookup {
	lookup := sealedLookup{byID: mkm.backend.BuildSealedProductMap("mcmId")}
	if !mkm.nameFallback() {
		return lookup
	}
	lookup.holders = sealedHolders(lookup.byID)
	if len(mkm.tcgBridge) > 0 {
		tcgMap := mkm.backend.BuildSealedProductMap("tcgplayerProductId")
		lookup.bridged = bridgedProducts(mkm.tcgBridge, tcgMap, lookup.byID)
	}
	return lookup
}

// addPrintRuns fills in the products Cardmarket marks as an earlier print run,
// keyed by what the name says apart from that mark, so a plain name can be
// recognised as the run its marked sibling is not.
func (mkm *Sealed) addPrintRuns(lookup *sealedLookup, productList []cm.ProductList) {
	if !mkm.nameFallback() {
		return
	}
	lookup.printRuns = newPrintRunIndex(mkm.backend)
	lookup.earlyRuns = map[string]bool{}
	for _, product := range productList {
		if namesEarlyPrintRun(product.Name) {
			lookup.earlyRuns[sealedBaseKey(product.Name)] = true
		}
	}
}

// bridgedProducts is the bridge Load hands matchProduct: each Cardmarket id
// the CardTrader bridge links to a TCGplayer id the datastore holds, less the
// ones the datastore already carries, which their id settles.
func bridgedProducts(tcgBridge map[int]int, tcgMap, byID map[int][]string) map[int][]string {
	bridged := map[int][]string{}
	for mkmID, tcgID := range tcgBridge {
		uuids, found := tcgMap[tcgID]
		if !found {
			continue
		}
		_, settled := byID[mkmID]
		if settled {
			continue
		}
		bridged[mkmID] = uuids
	}
	return bridged
}

// sealedHolders is the set of products a Cardmarket id in byID reaches.
func sealedHolders(byID map[int][]string) map[string]bool {
	holders := map[string]bool{}
	for _, uuids := range byID {
		for _, uuid := range uuids {
			holders[uuid] = true
		}
	}
	return holders
}

// sealedPlacement is what placeProducts builds from the catalog.
type sealedPlacement struct {
	// productMap and productIDs are the products to price, by Cardmarket
	// id, and the order the worker pool walks them in.
	productMap map[int][]string
	productIDs []int
	// resolved counts the products the resolver placed by name and the
	// pruning kept.
	resolved int
	// dropped counts the products left unpriced, by reason: the refused
	// ones, and the Magic products no id links.
	dropped map[string]int
	// matches holds what each product settled as, by Cardmarket id, with
	// the pruned ones refused: what MatchSealedCatalog reports.
	matches map[int]mtgban.SealedMatch
}

// subsumedReason is the refusal reported for a product the pruning dropped.
const subsumedReason = "subsumed by another listing"

// placeProducts settles every product of the catalog through matchProduct,
// logging each one it cannot place - a skipped product is not ours and says
// nothing - and prunes the names that reached a
// product another entry names in fewer words.
func (mkm *Sealed) placeProducts(productList []cm.ProductList, lookup sealedLookup) sealedPlacement {
	var resolved int
	var productIDs []int
	productMap := map[int][]string{}
	dropped := map[string]int{}
	named := map[string][]int{}
	names := map[int]string{}
	matches := map[int]mtgban.SealedMatch{}
	// A product listed twice is fetched and counted once, on the row it
	// is priced on.
	type placedRow struct {
		match sealedMatch
		name  string
	}
	var order []int
	placedRows := map[int]placedRow{}
	for _, product := range productList {
		if mkm.targetProduct != "" && mkm.targetProduct != product.Name {
			continue
		}
		match := mkm.matchProduct(product, lookup)
		// A product listed twice is priced on its last placed row, so a
		// later row placing nothing does not overwrite one that did.
		shared := match.shared(product)
		prev, seen := matches[product.IDProduct]
		if !seen || prev.UUID == "" || shared.UUID != "" {
			matches[product.IDProduct] = shared
		}
		switch match.how {
		case settledSkipped:
			// A skipped product is not ours and says nothing, but a Magic
			// product no id links is a real one left unpriced.
			if match.reason == sealedUnlinked {
				mkm.printf("%q (%d): no id links it to a product", product.Name, product.IDProduct)
				dropped[match.reason]++
			}
			continue
		case settledRefused:
			// A name the resolver turns down is the whole reason this
			// scraper prices a fraction of the catalog, so say which
			// name and which refusal, the way the singles path does.
			mkm.printf("%q (%d): %s", product.Name, product.IDProduct, match.reason)
			dropped[match.reason]++
			continue
		}
		_, seen = placedRows[product.IDProduct]
		if !seen {
			order = append(order, product.IDProduct)
		}
		placedRows[product.IDProduct] = placedRow{match: match, name: product.Name}
	}
	for _, id := range order {
		row := placedRows[id]
		if row.match.how == settledByName && !row.match.printRun {
			named[row.match.uuids[0]] = append(named[row.match.uuids[0]], id)
			resolved++
		}
		productMap[id] = row.match.uuids
		names[id] = row.name
		productIDs = append(productIDs, id)
	}
	subsumed := mtgban.DropSealedExtras(mkm.backend, names, productMap, named, mkm.printf)
	if subsumed > 0 {
		// The worker pool walks the ids, not the map
		productIDs = slices.DeleteFunc(productIDs, func(id int) bool {
			_, kept := productMap[id]
			return !kept
		})
		resolved -= subsumed
		dropped["names a product built on another"] += subsumed
	}
	for id, match := range matches {
		_, kept := productMap[id]
		if match.UUID != "" && !kept {
			match.UUID, match.Via, match.Reason = "", mtgban.SealedRefused, subsumedReason
			matches[id] = match
		}
	}
	if mkm.sellsPrintRuns() {
		mkm.backend.RoutePrintRuns(productMap, lookup.holders)
	}
	return sealedPlacement{
		productMap: productMap,
		productIDs: productIDs,
		resolved:   resolved,
		dropped:    dropped,
		matches:    matches,
	}
}

// sealedUnlinked is the drop reason for a Magic product no id links. It never
// leaves the scraper: MatchSealedCatalog does not match Magic.
const sealedUnlinked = "unlinked id"

// sealedHoldsOwnID is the refusal of a listing that the bridge or its name
// puts on a product whose Cardmarket id the datastore already lists.
const sealedHoldsOwnID = "product holds its own Cardmarket id"

// sealedSettled says how a Cardmarket product was settled: the shared value
// every sealed scraper reports.
type sealedSettled = mtgban.SealedVia

const (
	// settledByID: the datastore holds the product's Cardmarket id.
	settledByID = mtgban.SealedByID
	// settledByBridge: its TCGplayer id, through the CardTrader bridge.
	settledByBridge = mtgban.SealedByBridge
	// settledByName: its name, through the resolver or the print-run index.
	settledByName = mtgban.SealedByName
	// settledSkipped: a rule refused it before anything was asked.
	settledSkipped = mtgban.SealedSkipped
	// settledRefused: the resolver turned its name down.
	settledRefused = mtgban.SealedRefused
)

// sealedLookup is what Load prepares for matchProduct: the datastore's
// Cardmarket ids, the bridge, and the print runs.
type sealedLookup struct {
	byID map[int][]string
	// holders is every product byID reaches: no other listing is placed on
	// one.
	holders   map[string]bool
	bridged   map[int][]string
	printRuns printRunIndex
	// earlyRuns holds the base names Cardmarket also lists marked as an
	// earlier print run.
	earlyRuns map[string]bool
}

// sealedMatch is matchProduct's answer for one product.
type sealedMatch struct {
	uuids []string
	how   sealedSettled
	// reason is the drop reason of a skipped product, or the resolver's
	// refusal.
	reason string
	// printRun marks a name the print-run index answered: like an id, it is
	// never pruned and is not counted as resolved by name.
	printRun bool
}

// shared is the answer as every sealed scraper reports it. Of several uuids,
// it names the first, the one the landing settled on, which for a product
// routed across print runs is not always the one processProduct prices a
// listing onto.
func (match sealedMatch) shared(product cm.ProductList) mtgban.SealedMatch {
	out := mtgban.SealedMatch{
		StoreID: strconv.Itoa(product.IDProduct),
		Name:    product.Name,
		Via:     match.how,
		Reason:  match.reason,
	}
	if len(match.uuids) > 0 {
		out.UUID = match.uuids[0]
	}
	return out
}

// matchProduct settles one Cardmarket product: by the id the datastore holds,
// before any guard, or else through matchUnlinked, whose answer is refused
// when it lands on a product holding a Cardmarket id of its own.
func (mkm *Sealed) matchProduct(product cm.ProductList, lookup sealedLookup) sealedMatch {
	if uuids, found := lookup.byID[product.IDProduct]; found {
		return sealedMatch{uuids: uuids, how: settledByID}
	}
	if mkm.backend.IgnoresSealedID("mcmId", strconv.Itoa(product.IDProduct)) {
		return sealedMatch{how: settledSkipped, reason: mtgban.SealedIgnored}
	}
	match := mkm.matchUnlinked(product, lookup)
	for _, uuid := range match.uuids {
		if lookup.holders[uuid] {
			return sealedMatch{how: settledRefused, reason: sealedHoldsOwnID}
		}
	}
	return match
}

// matchUnlinked settles a product whose Cardmarket id the datastore lacks.
// What the catalog sells that is no product of ours is skipped first. Then
// Magic, whose sealed names collide too readily, stops; the other games try
// the remaining guards, the print runs, the bridge and the name, in that
// order.
func (mkm *Sealed) matchUnlinked(product cm.ProductList, lookup sealedLookup) sealedMatch {
	reason, holds := sealedShelfHoldsNoProduct(product.CategoryName)
	if holds {
		return sealedMatch{how: settledSkipped, reason: reason}
	}
	if sealedIsLooseSet(product) {
		return sealedMatch{how: settledSkipped, reason: "loose cards, not a sealed product"}
	}
	if sealedNotOurs(mkm.gameID, product.Name) {
		return sealedMatch{how: settledSkipped, reason: "not a product of the English datastore"}
	}
	if mkm.gameID == cm.GameMagic {
		return sealedMatch{how: settledSkipped, reason: sealedUnlinked}
	}
	// The English-only datastores never carry the printings made for
	// another market, whose prices must not land on the English product's
	// uuid - and the bridge links them there, since a blueprint lists an
	// English and a non-English id together.
	if sealedIsForeignPrinting(product.Name) {
		return sealedMatch{how: settledSkipped, reason: "foreign printing"}
	}
	// A product Cardmarket keeps in two print runs beats the bridge, which
	// speaks through blueprints that lump them: the "(Pre-Errata)" boxes
	// and the reboxed ones share a single blueprint, and a single TCGplayer
	// id between them, so the bridge can only put both on one run and leave
	// the other unpriced.
	//
	// Which run a name means is not in the name - "Romance Dawn Booster
	// Box" says nothing - but it is in the catalogue: a plain name is the
	// later boxing exactly when Cardmarket also lists the same product
	// marked as the earlier one.
	early := namesEarlyPrintRun(product.Name)
	if early || lookup.earlyRuns[sealedBaseKey(product.Name)] {
		uuid, named := lookup.printRuns.resolve(product.Name, early)
		if named {
			return sealedMatch{uuids: []string{uuid}, how: settledByName, printRun: true}
		}
	}
	if uuids, found := lookup.bridged[product.IDProduct]; found {
		return sealedMatch{uuids: uuids, how: settledByBridge}
	}
	uuid, err := mkm.resolveSealedName(product.Name)
	if err != nil {
		return sealedMatch{how: settledRefused, reason: err.Error()}
	}
	return sealedMatch{uuids: []string{uuid}, how: settledByName}
}

// MatchSealedCatalog downloads Cardmarket's sealed product list for the
// backend's game and reports where Load would place each product, through the
// same matching and pruning, one match per product id sorted by id. It reads
// no listing and needs no credential. bridge is the one WithBridge takes.
// Magic is refused: its products are placed by id alone. A failed download,
// or an empty list, is an error.
func MatchSealedCatalog(ctx context.Context, b *matcher.Backend, bridge map[int]int) ([]mtgban.SealedMatch, error) {
	mkm, err := newSealedMatcher(b, bridge)
	if err != nil {
		return nil, err
	}
	return mkm.matchSealedCatalog(ctx, cm.DownloadProductListSealed)
}

// matchSealedCatalog is the export over the list download hands back.
func (mkm *Sealed) matchSealedCatalog(ctx context.Context, download func(context.Context, cm.Game) ([]cm.ProductList, error)) ([]mtgban.SealedMatch, error) {
	productList, err := download(ctx, mkm.gameID)
	if err != nil {
		return nil, err
	}
	// An empty list is a download gone wrong, not a store selling nothing.
	if len(productList) == 0 {
		return nil, fmt.Errorf("empty sealed product list for %q", mkm.backend.Game)
	}
	return mkm.matchCatalog(productList), nil
}

// newSealedMatcher is a Sealed that can match but not price: it holds no
// client, and logs nothing.
func newSealedMatcher(b *matcher.Backend, bridge map[int]int) (*Sealed, error) {
	id, found := mkmGames[b.Game]
	if !found {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	if id == cm.GameMagic {
		return nil, fmt.Errorf("sealed matching is not exported for %q, placed by id alone", b.Game)
	}
	return &Sealed{backend: b, gameID: id, tcgBridge: bridge}, nil
}

// matchCatalog is MatchSealedCatalog past the download: Load's lookup and
// placing over the given catalog.
func (mkm *Sealed) matchCatalog(productList []cm.ProductList) []mtgban.SealedMatch {
	lookup := mkm.newLookup()
	mkm.addPrintRuns(&lookup, productList)
	placed := mkm.placeProducts(productList, lookup)
	out := make([]mtgban.SealedMatch, 0, len(placed.matches))
	for _, id := range slices.Sorted(maps.Keys(placed.matches)) {
		out = append(out, placed.matches[id])
	}
	return out
}

// Inventory returns what Load collected. See mtgban.Seller.
func (mkm *Sealed) Inventory() mtgban.InventoryRecord {
	return mkm.inventory
}

// Info describes this scraper. See mtgban.Scraper.
func (mkm *Sealed) Info() (info mtgban.ScraperInfo) {
	info.Name = "Cardmarket"
	info.Shorthand = "MKMSealed"
	info.Family = family
	info.CountryFlag = "EU"
	info.Currency, info.CurrencyRate = "EUR", mkm.exchangeRate
	info.InventoryTimestamp = &mkm.inventoryDate
	info.SealedMode = true
	info.Game = mkm.backend.Game
	return
}

// resolveSealedName names the sealed product a Cardmarket name describes. The
// name as written is asked for first and answers for most of the catalog; what
// is left over is not a different product but the same one spelled the way the
// marketplace spells it, so the two spellings it differs by are tried in turn.
func (mkm *Sealed) resolveSealedName(name string) (string, error) {
	// Cardmarket counts the boosters of the box the datastore calls half.
	name = strings.Replace(name, "Booster Box (18 Boosters)", "Half Booster Box", 1)
	uuid, err := mkm.backend.ResolveSealed(name)
	if err == nil {
		return uuid, nil
	}
	if uuid, found := resolveSealedRun(mkm.backend, name); found {
		return uuid, nil
	}
	if renamed, found := sealedRenamed(mkm.gameID, name); found {
		uuid, rerr := mkm.backend.ResolveSealed(renamed)
		if rerr == nil {
			return uuid, nil
		}
	}
	// The refusal reported is the one the name as written earned: that is
	// the name the catalog holds and the one a reader has to go looking for.
	return "", err
}

// asiaRegionMark is how Cardmarket says a product is the Asian market's
// printing rather than the English one. The wording is matched short of the
// word it usually ends on, which the catalog has misspelt ("Asia Region
// Lega") often enough to matter.
const asiaRegionMark = "asia region"

// sealedShelves are the catalog's own headings for the things it sells that no
// datastore holds a product for: the collectible coins packed inside a Pokemon
// box rather than sold as one, the event tickets, and the shelves of loose
// cards and complete sets of them. Each game prefixes its own name onto the
// heading, so the tail is what names the shelf, and a shelf of one game's own
// is named whole.
//
// A heading earns its place here only by resolving nothing at all - 689 rows
// across the games, every one of them otherwise reported as a name nobody
// could place. The lots of One Piece and the sets of Lorcana stay off it, each
// holding a real product among the loose cards: shelving the heading would stop
// pricing it to quiet a log. What the datastore is merely missing stays off
// this list and keeps saying so.
var sealedShelves = map[string]string{
	"Coins":                "coins, which are not a sealed product",
	"Event Tickets":        "an event ticket rather than a product",
	"Miscellaneous":        "merchandise and other games, not a sealed product",
	"RB Set":               "loose cards, not a sealed product",
	"Flesh And Blood Lots": "loose cards, not a sealed product",
	"PCG Set":              "loose cards, not a sealed product",
}

// sealedShelfHoldsNoProduct reports whether a catalog heading is one of them,
// and what to say about it. A heading is the shelf itself or ends on it.
func sealedShelfHoldsNoProduct(category string) (string, bool) {
	for shelf, reason := range sealedShelves {
		if category == shelf || strings.HasSuffix(category, " "+shelf) {
			return reason, true
		}
	}
	return "", false
}

// sealedLooseSetShelf is Magic's shelf of complete sets, which mixes the sets
// of loose cards ("Portal: Rare Set", "Zendikar: Land Set (Full Art)") with
// the boxed products.
const sealedLooseSetShelf = "MtG Set"

// sealedBoxedSets are the names on that shelf that read like a set of loose
// cards and are the boxed product, sold sealed.
var sealedBoxedSets = []string{
	"Comic-Con San Diego 2013 Promos: Full Set",
	"San Diego Comic-Con 2014 Promos: Full Set",
	"San Diego Comic-Con 2015 Promos: Full Set",
	"San Diego Comic-Con 2016 Promos: Full Set",
	"Hascon 2017 Promos: Full Set",
	"Ponies: The Galloping: Full Set",
}

// sealedIsLooseSet reports whether a product of that shelf is a set of loose
// cards: its name ends on "Set", or on "Set" and a version, and neither says
// "(Sealed)" nor is one of the boxed sets. No other shelf is read this way,
// since a set of decks or of boxes ends the same.
func sealedIsLooseSet(product cm.ProductList) bool {
	if product.CategoryName != sealedLooseSetShelf {
		return false
	}
	name := strings.TrimSpace(product.Name)
	if slices.Contains(sealedBoxedSets, name) {
		return false
	}
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, "(sealed)") {
		return false
	}
	return strings.HasSuffix(lower, " set") ||
		strings.Contains(lower, " set (") || strings.Contains(lower, " set v.")
}

// sealedNotOursMarks are the words of a product name that no datastore product
// carries: Yu-Gi-Oh's Rush Duel, OCG and Japanese structure decks, and the
// loose cards a listing says are not sealed. Magic's are what MTGJSON never
// lists: third-party tokens, lots, single promo cards in a wrapper, the packs
// of a Secret Lair kit, sleeved and Omega boosters, the Spanish Salvat decks
// and a deck sold without its planeswalker. Pokemon's is the case of 24
// sleeved boosters, where the datastore's sleeved case holds 144.
var sealedNotOursMarks = map[cm.Game][]string{
	cm.GameMagic: {
		"relic tokens", "creature forge", "gnd cards", "tokens for mtg",
		" random ", "bulk lot", " bulk - ", "chaos draft",
		"collection (up to", "collection (more than",
		"prerelease promo", "promo card booster", "\"foil rare/mythic\"",
		"30th anniversary countdown kit: ", "an encyclopedia of magic: \"",
		"secret lair 295: serialized",
		"(sleeve", "(omega", "oversized", "customset",
		"salvat", "(without ",
	},
	cm.GamePokemon: {"24 sleeved booster case"},
	cm.GameYuGiOh:  {"rush duel", "(ocg)", "structure deck r:", "(non-sealed)"},
}

// sealedNotOursEndings are the same for a name that ends on them. A deck's own
// "Card Pack" or "Deck Pack" is its loose cards; the same words inside a name
// ("Card Pack Booster", "Decks Only (4 Card Packs)") are products the
// datastore may lack.
var sealedNotOursEndings = map[cm.Game][]string{
	cm.GameGundam:   {" deck pack"},
	cm.GameOnePiece: {" deck pack"},
	cm.GameYuGiOh:   {" card pack"},
}

// sealedNotOurs reports whether a product name is empty packaging, or carries
// one of its game's marks.
func sealedNotOurs(gameID cm.Game, name string) bool {
	if matcher.SealedIsEmptyPackaging(name) {
		return true
	}
	lower := strings.ToLower(name)
	return slices.ContainsFunc(sealedNotOursMarks[gameID], func(mark string) bool {
		return strings.Contains(lower, mark)
	}) || slices.ContainsFunc(sealedNotOursEndings[gameID], func(mark string) bool {
		return strings.HasSuffix(lower, mark)
	})
}

// sealedIsForeignPrinting reports whether a storefront's product name marks a
// printing an English-only datastore does not carry: one in another language,
// or one made for another market.
//
// The market is worth saying separately from the language because Cardmarket
// does: it files the Asian printings of One Piece under their English names
// with a parenthetical, and a parenthetical is the kind of thing a resolver
// is free to forgive. Naming them here is what keeps them off the English
// row however much the spellings below loosen.
func sealedIsForeignPrinting(name string) bool {
	return matcher.SealedIsLanguageVariant(name) ||
		strings.Contains(strings.ToLower(name), asiaRegionMark)
}

// sealedRename rewrites the name a marketplace sells a product under into the
// one the datastore files it as.
type sealedRename struct {
	vendor  *regexp.Regexp
	product string
}

// sealedRenames are the products a marketplace sells under a name of its own.
// Cardmarket lists One Piece's Premium Booster sets as "The Best", the name
// Bandai gives them in Japan, and follows it with the rest of the product's
// wording unchanged - so the vendor's name for the set is all that has to
// come off for the rest to be read as usual.
//
// A rename is keyed by game because a marketplace's word for one game's
// product says nothing about another's.
var sealedRenames = map[cm.Game][]sealedRename{
	cm.GameOnePiece: {
		{regexp.MustCompile(`(?i)^the best\b`), "Premium Booster"},
	},
}

// sealedRenamed returns the name with the marketplace's own word for the
// product replaced by the datastore's, and whether any applied.
func sealedRenamed(gameID cm.Game, name string) (string, bool) {
	for _, rename := range sealedRenames[gameID] {
		if rename.vendor.MatchString(name) {
			return rename.vendor.ReplaceAllString(name, rename.product), true
		}
	}
	return "", false
}

// editionRuns are the print runs a datastore splits a reprinted product into,
// spelled the way it spells them inside the product's own name. Both rows
// carry the bracket, so a marketplace name that says nothing about the run
// reaches neither of them - it is missing a word both candidates have.
var editionRuns = []string{"1st Edition", "Unlimited Edition"}

// namedRunRe matches the run a Cardmarket name spells out for itself. Flesh
// and Blood is the catalog that does: it files each run as its own expansion
// ("Tales of Aria - First") and writes the expansion's tail into the name of
// every product under it. Alpha is Welcome to Rathe's word for the run every
// other set calls First, exactly as fabPrintRun reads it for the singles.
var namedRunRe = regexp.MustCompile(`(?i)(?: - (First|Unlimited|Alpha)\b:?| (First|Unlimited|Alpha) Edition\b)`)

// namedRunBrackets translate that word into the datastore's bracket.
var namedRunBrackets = map[string]string{
	"first":     "1st Edition",
	"alpha":     "1st Edition",
	"unlimited": "Unlimited Edition",
}

// editionRunSpellings returns the datastore spellings of a name the resolver
// turned down. A name that says which run it is has exactly one: its own
// wording with the marketplace's run word traded for the datastore's bracket.
// A name that says nothing has one per run, and which of them is meant is
// decided by whether they name the same product, below.
func editionRunSpellings(name string) []string {
	if match := namedRunRe.FindStringSubmatch(name); match != nil {
		word := match[1]
		if word == "" {
			word = match[2]
		}
		plain := strings.Join(strings.Fields(namedRunRe.ReplaceAllString(name, " ")), " ")
		return []string{plain + " [" + namedRunBrackets[strings.ToLower(word)] + "]"}
	}
	spellings := make([]string, 0, len(editionRuns))
	for _, run := range editionRuns {
		spellings = append(spellings, name+" ["+run+"]")
	}
	return spellings
}

// resolveSealedRun names the run a Cardmarket product is, for a name the
// resolver reached nothing with. A spelling counts only when it lands on a
// product saying the very words it does: the bracket is a word the vendor
// never wrote, and a candidate reached by handing it one has to answer for
// everything else the vendor did write. Two runs answering equally well is a
// name that does not say which it is, and stays unresolved.
func resolveSealedRun(b *matcher.Backend, name string) (string, bool) {
	var found string
	seen := map[string]bool{}
	for _, spelling := range editionRunSpellings(name) {
		uuid, err := b.ResolveSealed(spelling)
		if err != nil {
			continue
		}
		co, err := b.GetUUID(uuid)
		if err != nil {
			continue
		}
		if !sealedSaysSameWords(spelling, co.Name) {
			continue
		}
		if !seen[uuid] {
			seen[uuid] = true
			found = uuid
		}
	}
	if len(seen) != 1 {
		return "", false
	}
	return found, true
}

// sealedWordRe splits a name the way the sealed resolver does, and
// sealedFillerWords drop the same words it drops.
var sealedWordRe = regexp.MustCompile(`[a-z0-9]+`)

var sealedFillerWords = map[string]bool{
	"the": true, "a": true, "an": true, "of": true, "and": true,
	"disney": true, "lorcana": true, "riftbound": true, "league": true,
	"legends": true, "tcg": true, "trading": true, "game": true,
	"card": true, "cards": true, "one": true, "piece": true,
	"bandai": true, "pokemon": true,
}

// sealedWords reduces a name to the words that carry it, folding the
// spellings a marketplace and a datastore differ on without meaning anything
// by it - a box is a display, a booster is a pack.
//
// This is a copy of what the resolver does, on purpose and deliberately no
// looser than it: every fold made here the resolver makes too, so a word this
// one fails to fold costs a match rather than buying a wrong one. It is not
// the resolver's job either way - the resolver is asked which product a name
// describes, and this is asked whether two names describe it in the same
// words, which is a question only a caller adding words of its own has.
func sealedWords(name string) []string {
	set := map[string]bool{}
	for _, word := range sealedWordRe.FindAllString(strings.ToLower(name), -1) {
		if sealedFillerWords[word] {
			continue
		}
		switch word {
		case "box", "boxes":
			word = "display"
		case "booster", "boosters", "packs":
			word = "pack"
		case "decks":
			word = "deck"
		case "blisters":
			word = "blister"
		case "versus":
			word = "vs"
		case "volume":
			word = "vol"
		}
		set[word] = true
	}
	return slices.Sorted(maps.Keys(set))
}

// sealedSaysSameWords reports whether two names say the same words.
func sealedSaysSameWords(a, b string) bool {
	return slices.Equal(sealedWords(a), sealedWords(b))
}

// printRunRe matches the qualifier a datastore adds to a product it holds in
// more than one print run: "Romance Dawn - Booster Box (Wave 1 - Blue)".
//
// The wording is the datastore's, and only One Piece writes it so far, which
// is why this lives beside the scraper that has to read it rather than in the
// matcher: a run is not a thing the matcher knows about, and a marketplace
// calling one "(Pre-Errata)" is not a thing any datastore knows about.
var printRunRe = regexp.MustCompile(`\(\s*wave\s+([0-9]+)[^)]*\)`)

// earlyPrintRunWords are how a storefront says it means the first boxing of a
// product that was later reboxed. Cardmarket files the original Romance Dawn
// boxes as "(Pre-Errata)" and leaves the reboxed ones plain.
//
// An ordinal is deliberately not one of these. A storefront writes plenty of
// them for other reasons - "1st Anniversary Tournament Pack" - and a run is
// named for the errata that caused the reboxing wherever one is named at all.
var earlyPrintRunWords = map[string]bool{
	"errata": true,
}

// namesEarlyPrintRun reads the words as written, not as sealedNameTokens
// leaves them: that one drops the run mark, which is the very word being
// looked for here.
func namesEarlyPrintRun(name string) bool {
	for _, tok := range splitWords(name) {
		if earlyPrintRunWords[tok] {
			return true
		}
	}
	return false
}

func splitWords(name string) []string {
	return strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// sealedNameTokens reduces a name to the words that carry it, dropping the
// print-run marks, the counts, and any word said twice: "Booster Box Case
// (12x Booster Box) (Pre-Errata)" and "Booster Box Case (Wave 1 - Blue)" both
// come down to the same words, which is what lets one be recognised as the
// other - and the first says "Booster Box" twice.
func sealedNameTokens(name string) []string {
	seen := map[string]bool{}
	var out []string
	for _, tok := range splitWords(name) {
		switch tok {
		case "pre", "errata", "wave":
			continue
		}
		if sealedCountRe.MatchString(tok) || seen[tok] {
			continue
		}
		seen[tok] = true
		out = append(out, tok)
	}
	sort.Strings(out)
	return out
}

// printRunIndex holds the sealed products a datastore keeps in more than one
// print run, keyed by what their names say apart from the run.
type printRunIndex map[string][]printRunEntry

type printRunEntry struct {
	uuid string
	wave int
}

func newPrintRunIndex(b *matcher.Backend) printRunIndex {
	index := printRunIndex{}
	for _, uuid := range b.GetSealedUUIDs() {
		co, err := b.GetUUID(uuid)
		if err != nil {
			continue
		}
		match := printRunRe.FindStringSubmatch(strings.ToLower(co.Name))
		if match == nil {
			continue
		}
		wave, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		key := strings.Join(sealedNameTokens(printRunRe.ReplaceAllString(strings.ToLower(co.Name), "")), " ")
		index[key] = append(index[key], printRunEntry{uuid: uuid, wave: wave})
	}
	return index
}

// resolve names the run a vendor's product is, with the caller saying whether
// it holds the earliest: a name never says which run it is, and only a reader
// of a whole catalogue can tell, having seen the sibling that names the run
// this one is not.
func (index printRunIndex) resolve(name string, early bool) (string, bool) {
	entries := index[strings.Join(sealedNameTokens(name), " ")]
	if len(entries) < 2 {
		return "", false
	}
	best := entries[0]
	for _, entry := range entries[1:] {
		if (early && entry.wave < best.wave) || (!early && entry.wave > best.wave) {
			best = entry
		}
	}
	return best.uuid, true
}

// sealedBaseKey reduces a product name to what it says apart from the print
// run and how many the box holds, so the two runs of one product answer to
// one key.
func sealedBaseKey(name string) string {
	return strings.Join(sealedNameTokens(name), " ")
}

var sealedCountRe = regexp.MustCompile(`^\d+x?$`)
