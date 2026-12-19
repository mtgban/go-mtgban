package cardmarket

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	cm "github.com/mtgban/go-cardmarket"

	"github.com/mtgban/go-mtgban/matcher"
)

// sameProduct says whether two products of a game's shelves are the same
// card sold twice, for the games whose shelves do that; nil for the rest.
func sameProduct(gameID cm.Game) func(a, b *cm.Product) bool {
	switch gameID {
	case cm.GamePokemon:
		return pokemonSameProduct
	case cm.GameYuGiOh:
		return yugiohSameProduct
	case cm.GameOnePiece:
		return onePieceSameProduct
	case cm.GameFleshAndBlood:
		return fabSameProduct
	}
	return nil
}

// faceOf answers the rule telling a product that names one face of a fused
// printing, for the games whose shelves sell a card face by face.
func faceOf(b *matcher.Backend, gameID cm.Game) func(product *cm.Product, cardID string) bool {
	if gameID == cm.GameFleshAndBlood {
		return func(product *cm.Product, cardID string) bool {
			return fabFaceOf(b, product, cardID)
		}
	}
	return nil
}

// onePieceSameProduct reports whether two One Piece products are the same
// card sold twice: the same name, code tag included, once the version index
// is off it. The shelves sell each event copy of a promo as a version, and
// the name reaches the same family for every one of them.
func onePieceSameProduct(a, b *cm.Product) bool {
	return matcher.Normalize(versionTail.ReplaceAllString(a.Name, "")) == matcher.Normalize(versionTail.ReplaceAllString(b.Name, ""))
}

// resolved is what one product of the walk answered with, held until its
// expansion is read whole, so a product can be judged beside its siblings.
type resolved struct {
	product    *cm.Product
	cardID     string
	cardIDFoil string
	byName     bool
	err        error
}

// mergeList adds to the catalog's products those of the published product
// list it does not carry. The map knows what its last walk found; the list
// knows everything on sale today. A product added since the walk is priced
// from what the list says of it, with the one thing the list never carries
// left empty: its collector number. A product of an expansion the catalog
// does not name is dropped: the catalog leaves some shelves out on purpose,
// and one added since the walk waits for the next.
//
// The Pokemon and Yu-Gi-Oh lists also keep the products Cardmarket retired,
// which the walk no longer lists; one added before the walk and absent from
// it is one of those, so it is left out, except on a shelf the walk did not
// reach.
// Magic's list holds live products the map lacks, so it keeps them all.
func mergeList(gameID cm.Game, catalog *cm.Catalog, list []cm.ProductList, printf func(string, ...any)) map[int]cm.CatalogProduct {
	products := make(map[int]cm.CatalogProduct, len(catalog.Data.Products))
	for id, product := range catalog.Data.Products {
		products[id] = product
	}
	retires := gameID == cm.GamePokemon || gameID == cm.GameYuGiOh
	var unmapped, unnamed int
	for _, entry := range list {
		if _, found := products[entry.IDProduct]; found {
			continue
		}
		if _, named := catalog.Data.Expansions[entry.ExpansionID]; !named {
			unnamed++
			continue
		}
		if retires && entry.DateAdded != "" && entry.DateAdded < catalog.Meta.Date && !slices.Contains(catalog.Meta.Unwalked, entry.ExpansionID) {
			continue
		}
		products[entry.IDProduct] = cm.CatalogProduct{ExpansionID: entry.ExpansionID, Name: entry.Name}
		unmapped++
	}
	if printf != nil {
		printf("%d products of the list are not in the map and resolve by name; %d more are on shelves the map does not name", unmapped, unnamed)
	}
	return products
}

// expansions groups the merged products by the expansion selling them, and
// answers the expansions to walk in id order, with each one's product ids
// sorted.
func (r *resolver) expansions(products map[int]cm.CatalogProduct) ([]cm.Expansion, map[int][]int) {
	byExpansion := map[int][]int{}
	for id, product := range products {
		byExpansion[product.ExpansionID] = append(byExpansion[product.ExpansionID], id)
	}

	var items []cm.Expansion
	for expansionID, ids := range byExpansion {
		sort.Ints(ids)
		entry := r.catalog.Data.Expansions[expansionID]
		if r.targetEdition != "" && entry.Name != r.targetEdition {
			continue
		}
		exp := cm.Expansion{IDExpansion: expansionID, Name: entry.Name, SetCode: entry.Code}
		// The non-English programs are whole separate catalogs (OP01-JP
		// beside OP01, "Metal Raiders (Korean)" beside Metal Raiders) whose
		// prices must not land on the English printings the datastore
		// carries. Yu-Gi-Oh shelves them the same way, and one more besides:
		// the PMT tail marks the European multi-language print of a set,
		// which is a catalog of its own for the same reason. One Piece's
		// duplicate shelves resolve through the shelved table; see offShelf.
		if foreignExpansion(r.gameID, exp) {
			continue
		}
		items = append(items, exp)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].IDExpansion < items[j].IDExpansion })

	if r.gameID == cm.GameOnePiece {
		r.shelved = shelvedSets(r.backend, items)
		r.claimByID(byExpansion, products, items)
	}
	return items, byExpansion
}

// resolveExpansion resolves every product of one expansion, each judged
// beside its siblings: the twins, and the games' passes over a whole shelf.
func (r *resolver) resolveExpansion(exp cm.Expansion, ids []int, products map[int]cm.CatalogProduct) []resolved {
	results := make([]resolved, 0, len(ids))
	for _, id := range ids {
		results = append(results, r.resolveMapped(id, products[id], exp))
	}
	if r.gameID == cm.GameFleshAndBlood {
		r.disownBridged(results)
	}
	if same := sameProduct(r.gameID); same != nil {
		twinsAmong(results, same, faceOf(r.backend, r.gameID))
	}
	if r.gameID == cm.GameOnePiece {
		r.giveWay(results)
	}
	return results
}

// priceExpansion resolves the products of one expansion, hands each that
// names a printing to price, reports the refusals, and answers the
// expansion's tally. It stops only on errTooManyBounces, which it returns.
func (r *resolver) priceExpansion(exp cm.Expansion, ids []int, products map[int]cm.CatalogProduct, price func(*resolved) error) (responseChan, error) {
	results := r.resolveExpansion(exp, ids, products)

	// A refusal is named once per name and number: the same
	// card sold as several products refuses as one card.
	var refused []string
	named := map[string]int{}
	var twins, noSet, refusals, matchErrs int
	var unpriced []int
	for i := range results {
		res := &results[i]
		id, mapped := res.product.IDProduct, products[res.product.IDProduct]
		err := res.err
		if err == nil && res.cardID != "" {
			err = price(res)
		}
		switch {
		case errors.Is(err, errTooManyBounces):
			return responseChan{}, err
		case errors.Is(err, errTwin):
			twins++
		case errors.Is(err, errForeign):
			// A product of a language or catalog we do not carry is not ours.
		case errors.Is(err, errNoSet):
			noSet++
		case errors.Is(err, errNoGuide):
			unpriced = append(unpriced, id)
		case errors.Is(err, errNoPrinting):
			refusals++
			key := fmt.Sprintf("%q (%s) in %s", r.refusalName(mapped.Name), mapped.Number, exp.Name)
			if at, seen := named[key]; seen {
				refused[at] += "+"
				continue
			}
			named[key] = len(refused)
			refused = append(refused, fmt.Sprintf("%d %s", id, key))
		case err != nil:
			matchErrs++
			r.logf("product id %d %q (%s) in %s returned %s", id, r.refusalName(mapped.Name), mapped.Number, exp.Name, err)
		}
	}

	r.reportRefused(exp.Name, len(ids), refused, twins, noSet)
	return responseChan{tally: true, walked: len(ids), refused: refusals + twins + noSet + matchErrs, noSet: noSet, unpriced: unpriced}, nil
}

// walkCatalog prices every product of the id map, and of the product list
// beside it, expansion by expansion.
func (mkm *Index) walkCatalog(ctx context.Context) error {
	list, err := cm.DownloadProductListSingles(ctx, mkm.gameID)
	if err != nil {
		return err
	}
	return mkm.priceProducts(ctx, mergeList(mkm.gameID, mkm.catalog, list, mkm.printf))
}

// priceProducts walks the merged products expansion by expansion, resolving
// each and landing its guide prices.
func (mkm *Index) priceProducts(ctx context.Context, products map[int]cm.CatalogProduct) error {
	items, byExpansion := mkm.expansions(products)
	mkm.printf("Parsing %d expansion ids from the id map", len(items))

	walked, refused, noSet := mkm.collectPrices(ctx, items,
		func(ctx context.Context, exp cm.Expansion, channel chan<- responseChan) error {
			mkm.printf("Processing %s (%d)", exp.Name, exp.IDExpansion)
			tally, err := mkm.priceExpansion(exp, byExpansion[exp.IDExpansion], products, func(r *resolved) error {
				return mkm.emitPrices(channel, r.product, r.cardID, r.cardIDFoil, r.byName)
			})
			if err != nil {
				return err
			}
			channel <- tally
			return nil
		})

	mkm.printf("Walked %d products, %d of which named no printing of ours", walked, refused)
	if noSet > 0 {
		mkm.printf("%d of those sat on a shelf naming no set of ours", noSet)
	}
	mkm.inventoryDate = time.Now()
	return nil
}
