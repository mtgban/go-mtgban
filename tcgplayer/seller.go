package tcgplayer

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// TCGSellerInventory prices the inventory of named sellers, read from the
// storefront's search API rather than from the partner API.
type TCGSellerInventory struct {
	logCallback    mtgban.LogCallbackFunc
	maxConcurrency int
	affiliate      string

	sellerKeys    []string
	onlyDirect    bool
	requestSize   int
	backend       *matcher.Backend
	client        *SellerClient
	inventory     mtgban.InventoryRecord
	inventoryDate time.Time
}

func (tcg *TCGSellerInventory) printf(format string, a ...any) {
	if tcg.logCallback != nil {
		tcg.logCallback("["+tcg.Info().Shorthand+"] "+format, a...)
	}
}

const (
	defaultSellerInventoryConcurrency = 8

	// MaxPagesGlobalScrapingValue caps how many pages a whole-site scrape
	// walks, since the search API keeps answering well past what is useful
	MaxPagesGlobalScrapingValue = 200
)

// NewScraperForSellerIDs returns a scraper over the given seller keys,
// optionally restricted to their Direct listings.
func NewScraperForSellerIDs(b *matcher.Backend, sellerKeys []string, onlyDirect bool) *TCGSellerInventory {
	tcg := TCGSellerInventory{}
	tcg.backend = b
	tcg.inventory = mtgban.InventoryRecord{}
	tcg.sellerKeys = sellerKeys
	tcg.onlyDirect = onlyDirect

	tcg.client = NewSellerClient()
	tcg.maxConcurrency = defaultSellerInventoryConcurrency

	return &tcg
}

type itemsRecap struct {
	TotalResults int
	Pair         []setCountPair
}

type setCountPair struct {
	Idx   int
	Name  string
	Count int
}

func (tcg *TCGSellerInventory) totalItems(ctx context.Context) (*itemsRecap, error) {
	response, err := tcg.client.InventoryForSeller(ctx, tcg.sellerKeys, 0, 0, tcg.onlyDirect, nil)
	if err != nil {
		return nil, err
	}

	if len(response) == 0 {
		return nil, errors.New("empty response")
	}

	var ret itemsRecap

	ret.TotalResults = response[0].TotalResults

	for i, aggregation := range response[0].Aggregations.SetName {
		ret.Pair = append(ret.Pair, setCountPair{
			Idx:   i,
			Name:  aggregation.URLValue,
			Count: int(aggregation.Count),
		})
	}

	return &ret, nil
}

func (tcg *TCGSellerInventory) processEntry(ctx context.Context, channel chan<- responseChan, page int) error {
	for _, finish := range []string{"Normal", "Foil"} {
		response, err := tcg.client.InventoryForSeller(ctx, tcg.sellerKeys, tcg.requestSize, page, tcg.onlyDirect, []string{finish})
		if err != nil {
			tcg.printf("InventoryForSeller (entry) %s %s", finish, err.Error())
			continue
		}
		err = tcg.processInventory(channel, response[0].Results)
		if err != nil {
			tcg.printf("processInventory %s %s", finish, err.Error())
		}
	}
	return nil
}

func (tcg *TCGSellerInventory) processEdition(ctx context.Context, channel chan<- responseChan, setName string, count int) error {
	for i := 0; i <= count/tcg.requestSize; i++ {
		for _, finish := range []string{"Normal", "Foil"} {
			response, err := tcg.client.InventoryForSeller(ctx, tcg.sellerKeys, tcg.requestSize, i, tcg.onlyDirect, []string{finish}, setName)
			if err != nil {
				tcg.printf("InventoryForSeller (edition) %s %s", finish, err.Error())
				continue
			}
			err = tcg.processInventory(channel, response[0].Results)
			if err != nil {
				tcg.printf("processInventory %s %s", finish, err.Error())
			}
		}
	}
	return nil
}

func (tcg *TCGSellerInventory) processInventory(channel chan<- responseChan, results []SellerInventoryResult) error {
	for _, result := range results {
		if result.Sealed {
			continue
		}

		tcgProductID := fmt.Sprint(int(result.ProductID))
		uuid := tcg.backend.ConvertID(matcher.IDSpaceTCGplayer, tcgProductID)
		if uuid == "" {
			continue
		}

		for _, listing := range result.Listings {
			isFoil := listing.Printing == "Foil"
			isEtched := strings.Contains(result.ProductName, "Foil Etched")
			cardID, err := tcg.backend.MatchID(uuid, isFoil, isEtched)
			if err != nil {
				continue
			}

			// The product is filed at one printing and sold in every language
			if listing.Language != "English" {
				cardID, err = tcg.backend.MatchIDLanguage(cardID, listing.Language)
				if err != nil {
					continue
				}
			}

			cond, err := mtgban.ParseCondition(listing.Condition)
			if err != nil {
				return fmt.Errorf("unsupported %s condition", listing.Condition)
			}

			if listing.Price == 0 || listing.Quantity == 0 {
				continue
			}

			customFields := map[string]string{
				"sellerKey": listing.SellerKey,
			}

			isDirect := listing.DirectSeller && listing.DirectProduct && listing.DirectInventory > 0
			if isDirect {
				customFields["directInventory"] = fmt.Sprint(int(listing.DirectInventory))
			}

			link := GenerateProductURL(int(result.ProductID), listing.Printing, tcg.affiliate, cond, listing.Language, isDirect)

			out := responseChan{
				cardID: cardID,
				entry: mtgban.InventoryEntry{
					Price:        listing.Price,
					Quantity:     int(listing.Quantity),
					Conditions:   cond,
					URL:          link,
					SellerName:   listing.SellerName,
					Bundle:       isDirect,
					OriginalID:   fmt.Sprint(int(listing.ProductID)),
					InstanceID:   fmt.Sprint(int(listing.ProductConditionID)),
					CustomFields: customFields,
				},
			}

			channel <- out
		}
	}

	return nil
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (tcg *TCGSellerInventory) Load(ctx context.Context) error {
	ret, err := tcg.totalItems(ctx)
	if err != nil {
		return err
	}

	tcg.requestSize = DefaultSellerRequestSize
	tcg.printf("Found %d results for seller id %s", ret.TotalResults, tcg.Info().Shorthand)

	consume := func(result responseChan) {
		err := tcg.inventory.AddRelaxed(result.cardID, &result.entry)
		if err != nil {
			tcg.printf("%s", err.Error())
		}
	}

	if ret.TotalResults/tcg.requestSize < MaxPagesGlobalScrapingValue {
		tcg.printf("Using global scraping")

		pageNums := make([]int, 0, ret.TotalResults/tcg.requestSize+1)
		for i := 0; i <= ret.TotalResults/tcg.requestSize; i++ {
			pageNums = append(pageNums, i)
		}

		mtgban.WorkerPool(ctx, tcg.maxConcurrency, pageNums,
			func(ctx context.Context, page int, results chan<- responseChan) error {
				tcg.printf("processing page %d/%d", page, ret.TotalResults/tcg.requestSize)
				return tcg.processEntry(ctx, results, page)
			},
			consume,
			tcg.printf,
		)
	} else {
		tcg.printf("Using per-edition scraping, this might take a while")

		mtgban.WorkerPool(ctx, tcg.maxConcurrency, ret.Pair,
			func(ctx context.Context, pair setCountPair, results chan<- responseChan) error {
				tcg.printf("processing edition %d/%d (%s)", pair.Idx+1, len(ret.Pair), pair.Name)
				return tcg.processEdition(ctx, results, pair.Name, pair.Count)
			},
			consume,
			tcg.printf,
		)
	}

	tcg.inventoryDate = time.Now()

	return nil
}

// Inventory returns what Load collected. See mtgban.Seller.
func (tcg *TCGSellerInventory) Inventory() mtgban.InventoryRecord {
	return tcg.inventory
}

// Info describes this scraper. See mtgban.Scraper.
func (tcg *TCGSellerInventory) Info() (info mtgban.ScraperInfo) {
	info.Name = "TCG Seller Inventory"
	tag := strings.Join(tcg.sellerKeys, ",")
	if tcg.onlyDirect {
		if tag != "" {
			tag += "+"
		}
		tag += "direct"
	}
	if tag != "" {
		tag = "_" + tag
	}
	info.Shorthand = "TCGSI" + tag
	info.Family = family
	info.InventoryTimestamp = &tcg.inventoryDate
	info.CountryFlag = "EU"
	info.Game = tcg.backend.Game
	return
}
