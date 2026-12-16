package tcgplayer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
	"github.com/mtgban/go-tcgplayer"
)

// sypGames are the categories Store Your Products is read for, one line per
// game. Magic is absent from tcgGames because its singles are priced through
// scrapers of their own, but its SYP list is served the same way.
var sypGames = map[matcher.Game]int{
	matcher.GameMagic:   tcgplayer.CategoryMagic,
	matcher.GamePokemon: tcgplayer.CategoryPokemon,
}

// skuLanguageEnglish is the language id every English sku carries; Direct
// hosts no other.
const skuLanguageEnglish = 1

// SYPSku is what the catalog says about one sellable sku: the product it
// belongs to, the finish it is sold in and its grade. The list names skus, the
// datastore names products, and this is the step between them.
type SYPSku struct {
	ProductID int
	Finish    string
	Condition mtgban.Condition
}

// SYPCatalog indexes a category's skus by id. It is built from the catalog
// dump published beside each game's datastore, which is the same file the
// datastore generators read, so the ids here are the ids stamped there.
type SYPCatalog map[int]SYPSku

// LoadSYPCatalog reads a category's catalog dump and keeps the English Near
// Mint and Lightly Played skus of it, the only ones the list names. Everything
// else in the dump - and it is the larger part, five million skus for Magic -
// is dropped rather than carried through the run.
func LoadSYPCatalog(reader io.Reader) (SYPCatalog, error) {
	var dump tcgplayer.CatalogDump
	err := json.NewDecoder(reader).Decode(&dump)
	if err != nil {
		return nil, err
	}
	if len(dump.Products) == 0 {
		return nil, errors.New("empty catalog dump")
	}

	// PrintingNames is keyed by product; the printing a sku names is looked
	// up by its own id.
	printings := map[int]string{}
	for _, printing := range dump.Printings {
		printings[printing.PrintingID] = printing.Name
	}

	catalog := SYPCatalog{}
	for _, product := range dump.Products {
		// Read off the name once per product rather than once per sku: the
		// guard that meant to do that tested the result, which is empty for
		// every product not sold etched - almost all of them - so it asked
		// again for every sku of every one.
		finish := productFinish(product.Name)
		for _, sku := range product.Skus {
			condition := SKUConditionMap[sku.ConditionID]
			if sku.LanguageID != skuLanguageEnglish || (condition != mtgban.NM && condition != mtgban.SP) {
				continue
			}
			name := printings[sku.PrintingID]
			if finish != "" {
				name = finish
			}
			catalog[sku.SKUID] = SYPSku{ProductID: product.ProductID, Finish: name, Condition: condition}
		}
	}
	if len(catalog) == 0 {
		return nil, errors.New("catalog dump named no near mint or lightly played skus")
	}
	return catalog, nil
}

// productFinish names a finish the catalog does not print. Magic's etched
// foil is no printing of TCGplayer's - it rides in the title of the product
// itself - and the printing list for the whole category names only Foil and
// Normal, so the title is the only place it is said.
func productFinish(productName string) string {
	if strings.Contains(productName, "(Foil Etched)") {
		return matcher.FinishEtched
	}
	return ""
}

// TCGSYPList reads TCGplayer's Store Your Products, the list of cards they
// can host for you and sell on Direct.
type TCGSYPList struct {
	logCallback mtgban.LogCallbackFunc
	affiliate   string

	// Catalog names the product and finish behind each sku the list refers
	// to. Without it there is nothing to resolve against: the list says a
	// sku id, the datastore knows product ids.
	catalog SYPCatalog

	category    int
	auth        string
	buylistDate time.Time
	buylist     mtgban.BuylistRecord

	backend *matcher.Backend
}

func (tcg *TCGSYPList) printf(format string, a ...any) {
	if tcg.logCallback != nil {
		tcg.logCallback("[TCGSYPList] "+format, a...)
	}
}

// NewScraperSYP returns a SYP scraper for any game the list is read for. The
// list is served against an authorization ticket alone, so this needs no API
// credentials of its own.
func NewScraperSYP(b *matcher.Backend, auth string) (*TCGSYPList, error) {
	game := b.Game
	category, found := sypGames[game]
	if !found {
		return nil, fmt.Errorf("unsupported SYP game %q", game)
	}

	tcg := TCGSYPList{}
	tcg.backend = b
	tcg.buylist = mtgban.BuylistRecord{}
	tcg.auth = auth
	tcg.category = category

	return &tcg, nil
}

// resolve names the printing a sku belongs to. The finish name is what a game
// with more than one foil needs - Pokemon tells holo from reverse holo by it -
// but a name is only answered where the card is sold in it, and the oldest
// Magic printings answer the plain flag alone. Ask by name, then by flag.
func (tcg *TCGSYPList) resolve(sku SYPSku) (string, error) {
	id := fmt.Sprint(sku.ProductID)
	cardID, err := tcg.backend.MatchIDFinish(id, sku.Finish)
	if err == nil {
		return cardID, nil
	}
	canonical := matcher.FinishSlug(sku.Finish)
	if canonical != matcher.FinishNonfoil && canonical != matcher.FinishFoil && sku.Finish != matcher.FinishEtched {
		// A finish only the game names, and it did not answer: there is no
		// flag that says it, so there is nothing left to ask.
		return "", err
	}
	return tcg.backend.MatchID(id,
		canonical == matcher.FinishFoil || sku.Finish == matcher.FinishEtched,
		sku.Finish == matcher.FinishEtched)
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (tcg *TCGSYPList) Load(ctx context.Context) error {
	if tcg.catalog == nil {
		return errors.New("catalog not loaded")
	}
	tcg.printf("Found %d near mint and lightly played skus in the catalog", len(tcg.catalog))

	sypList, err := LoadSYP(ctx, tcg.category, tcg.auth)
	if err != nil {
		return err
	}
	tcg.printf("Found syp list of %d entries", len(sypList))

	var uncataloged, unowned int
	for _, syp := range sypList {
		// The list names a sku, the catalog names its product, and the
		// datastore stamps that product id on the printing it belongs to.
		sku, found := tcg.catalog[syp.SkuID]
		if !found {
			uncataloged++
			continue
		}

		cardID, err := tcg.resolve(sku)
		if errors.Is(err, matcher.ErrCardUnknownID) {
			unowned++
			continue
		}
		if err != nil {
			tcg.printf("%v for sku %d (product %d %s)", err, syp.SkuID, sku.ProductID, sku.Finish)
			continue
		}

		printing := "Normal"
		if sku.Finish != "" && !strings.EqualFold(sku.Finish, "Normal") {
			printing = "Foil"
		}
		entry := mtgban.BuylistEntry{
			Conditions: sku.Condition,
			BuyPrice:   syp.MarketPrice,
			Quantity:   syp.MaxQty,
			URL:        GenerateProductURL(sku.ProductID, printing, tcg.affiliate, "", "English", true),
			OriginalID: fmt.Sprint(sku.ProductID),
			InstanceID: fmt.Sprint(syp.SkuID),
		}
		err = tcg.buylist.Add(cardID, &entry)
		if err != nil {
			tcg.printf("%s", err.Error())
		}
	}
	tcg.printf("Skipped %d skus the catalog does not name, and %d of a product no card owns", uncataloged, unowned)

	dropped := preferNearMint(tcg.buylist)
	tcg.printf("Dropped %d lightly played entries of cards listed near mint", dropped)

	tcg.buylistDate = time.Now()

	return nil
}

// preferNearMint leaves a card its Lightly Played entries only where it has no
// Near Mint one, since an index shows its price without a grade. It answers how
// many entries it dropped.
func preferNearMint(buylist mtgban.BuylistRecord) int {
	var dropped int
	for cardID, entries := range buylist {
		// Near Mint sorts first
		if entries[0].Conditions != mtgban.NM {
			continue
		}
		kept := slices.DeleteFunc(entries, func(entry mtgban.BuylistEntry) bool {
			return entry.Conditions != mtgban.NM
		})
		dropped += len(entries) - len(kept)
		buylist[cardID] = kept
	}
	return dropped
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (tcg *TCGSYPList) Buylist() mtgban.BuylistRecord {
	return tcg.buylist
}

// Info describes this scraper. See mtgban.Scraper.
func (tcg *TCGSYPList) Info() (info mtgban.ScraperInfo) {
	info.Name = "TCGplayer SYP"
	info.Shorthand = "SYP"
	info.Family = family
	info.BuylistTimestamp = &tcg.buylistDate
	info.MetadataOnly = true
	info.QuantityPriority = true
	info.Game = tcg.backend.Game
	return
}
