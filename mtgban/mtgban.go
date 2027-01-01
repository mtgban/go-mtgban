// Package mtgban defines interfaces for scrapers and utility functions
// to obtain pricing information from various vendors.
package mtgban

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
)

// GenericEntry is the part an inventory and a buylist entry have in common, so
// that code reading prices need not know which side of the book it holds.
type GenericEntry interface {
	Pricing() float64
	Condition() Condition
	Qty() int
}

// InventoryEntry represents an entry for selling a particular Card
type InventoryEntry struct {
	// Quantity of this entry
	Quantity int `json:"quantity"`

	// Available is every copy of this entry's variant - its condition,
	// finish and language - on sale at any price; zero where the vendor does
	// not say. Quantity is the part of it sold at Price.
	Available int `json:"available,omitempty"`

	// The grade of the current entry
	// Only supported values are listed in FullGradeTags
	Conditions Condition `json:"conditions"`

	// The price of this entry, in USD
	Price float64 `json:"price"`

	// The link for this entry on the scraper website (if available)
	URL string `json:"url"`

	// Only used for a Marketplace inventory
	SellerName string `json:"seller_name,omitempty"`

	// Part of a hub of sellers that can ship directly
	Bundle bool `json:"bundle,omitempty"`

	// Original identifier as available from the scraper
	// This is usually the "product id".
	OriginalID string `json:"original_id,omitempty"`

	// Original instance identifier as available from the scraper
	// This is usually the "SKU", or the id of the entry taking into
	// account different properties, such as conditions, language etc
	InstanceID string `json:"instance_id,omitempty"`

	// Any additional custom fields set by the scraper
	CustomFields map[string]string `json:"custom_fields,omitempty"`

	// Any additional extra floating point values
	ExtraValues map[string]float64 `json:"extra_values,omitempty"`

	// The grading service's label, for a copy sold in a slab; nil for a
	// raw copy. Conditions holds the slab read as a grade, by Slab.Fold.
	Slab *Slab `json:"slab,omitempty"`
}

// Pricing returns the asking price, satisfying GenericEntry so that code
// reading prices need not know which side of the book it was handed.
func (ie InventoryEntry) Pricing() float64 {
	return ie.Price
}

// Condition returns the grade. See GenericEntry.
func (ie InventoryEntry) Condition() Condition {
	return ie.Conditions
}

// Qty returns the quantity on offer. See GenericEntry.
func (ie InventoryEntry) Qty() int {
	return ie.Quantity
}

// BuylistEntry represents an entry for buying a particular Card
type BuylistEntry struct {
	// Quantity of this entry
	Quantity int `json:"quantity"`

	// The grade of the current entry
	// Only supported values are listed in FullGradeTags
	// If empty it is considered "NM".
	Conditions Condition `json:"conditions"`

	// The price at which this entry is bought, in USD
	BuyPrice float64 `json:"buy_price"`

	// The ratio between the sale and buy prices, indicating desirability
	// of the entry by the provider
	PriceRatio float64 `json:"price_ratio,omitempty"`

	// The link for this entry on the scraper website (if available)
	URL string `json:"url"`

	// Name of the vendor providing the entry
	VendorName string `json:"vendor_name,omitempty"`

	// Original identifier as available from the scraper
	OriginalID string `json:"original_id,omitempty"`

	// Original instance identifier as available from the scraper
	// This is usually the "SKU", or the id of the entry taking into
	// account different properties, such as conditions, language etc
	InstanceID string `json:"instance_id,omitempty"`

	// Any additional custom fields set by the scraper
	CustomFields map[string]string `json:"custom_fields,omitempty"`
}

// Pricing returns the price paid, not the price asked: the buylist half of
// GenericEntry, where InventoryEntry returns Price and this returns BuyPrice.
func (be BuylistEntry) Pricing() float64 {
	return be.BuyPrice
}

// Condition returns the grade. See GenericEntry.
func (be BuylistEntry) Condition() Condition {
	return be.Conditions
}

// Qty returns the quantity wanted. See GenericEntry.
func (be BuylistEntry) Qty() int {
	return be.Quantity
}

// ScraperInfo describes a scraper: the store it prices, when its records were
// collected, and how they are to be read.
type ScraperInfo struct {
	// Full name of the store
	Name string `json:"name"`

	// Shorthand or ID of the store
	Shorthand string `json:"shorthand"`

	// Symbol for worldwide stores
	CountryFlag string `json:"country,omitempty"`

	// The store ships what it sells only within its own country or region,
	// the one of CountryFlag, or the US where that is empty. It says nothing
	// of where the store buys from.
	DomesticOnly bool `json:"domestic_only,omitempty"`

	// The currency the store quotes, upper case; empty where that is USD, or
	// where its prices do not all share one. CurrencyRate is the dollars one
	// unit of it was worth when the prices were converted, the same for every
	// price of the run. See LocalPrice.
	Currency     string  `json:"currency,omitempty"`
	CurrencyRate float64 `json:"currency_rate,omitempty"`

	// Timestamp of the last Inventory() execution
	InventoryTimestamp *time.Time `json:"inventory_ts,omitempty"`

	// Timestamp of the last Buylist() execution
	BuylistTimestamp *time.Time `json:"buylist_ts,omitempty"`

	// Only index-style data is available, no quantities or conditions
	MetadataOnly bool `json:"metadata,omitempty"`

	// Percentage multiplier for the store credit
	CreditMultiplier float64 `json:"credit_multiplier,omitempty"`

	// Inventory quantities are not available
	NoQuantityInventory bool `json:"no_qty_inventory,omitempty"`

	// Quantity is more important than prices for this scraper
	QuantityPriority bool `json:"quantity_priority,omitempty"`

	// Scraper contains sealed information instead of singles
	SealedMode bool `json:"sealed,omitempty"`

	// Scraper lists graded slabs only: singles, every entry with its Slab
	GradedMode bool `json:"graded,omitempty"`

	// Scraper is a live auction house: every entry's Price is a current or
	// opening bid, not an ask. Consumers must leave such sellers out of price
	// comparisons. See ADR-0007.
	AuctionMode bool `json:"auction,omitempty"`

	// The store this scraper belongs to, as a short code ("CK", "TCG"):
	// every scraper of one store carries the same one, singles, sealed,
	// graded and index alike, on every game. Never rename one: lowercased,
	// it is the store's key in the site's API plans, which subscriptions
	// store and the price list's bundled_store names.
	Family string `json:"family,omitempty"`

	// Which game the scraper belongs to
	Game matcher.Game `json:"game"`
}

// LocalPrice turns one of the scraper's USD prices back into the one the
// store quotes, in Currency, to the cent, or to the yen. It reports false
// where the scraper names no currency of its own.
func (info ScraperInfo) LocalPrice(usd float64) (float64, bool) {
	if info.Currency == "" || info.CurrencyRate <= 0 {
		return 0, false
	}
	units := 100.0
	if info.Currency == "JPY" {
		units = 1
	}
	return math.Round(usd/info.CurrencyRate*units) / units, true
}

// Condition is the grade of an entry, spelled as the records and the dumps
// carry it.
type Condition string

// The grades an entry can carry, best first.
const (
	NM Condition = "NM"
	SP Condition = "SP"
	MP Condition = "MP"
	HP Condition = "HP"
	PO Condition = "PO"
)

// DefaultGradeTags are the conditions most scrapers report.
var DefaultGradeTags = []Condition{
	NM, SP, MP, HP,
}

// FullGradeTags are every condition the records accept, the graded ones
// included.
var FullGradeTags = []Condition{
	NM, SP, MP, HP, PO,
}

// conditionWords are the grade words stores share, lowercase, with "lp" read
// on the US scale. A word read differently per store - CardTrader's or SCG's
// own "Played", or Cardmarket's scale - is the scraper's to map first.
var conditionWords = map[string]Condition{
	"nm":             NM,
	"near mint":      NM,
	"mint":           NM,
	"nm-mint":        NM,
	"nm/m":           NM,
	"mint/near mint": NM,

	"sp":              SP,
	"lp":              SP,
	"ex":              SP,
	"slightly played": SP,
	"lightly played":  SP,
	"light play":      SP,
	"very fine":       SP,

	"mp":                MP,
	"gd":                MP,
	"moderately played": MP,
	"moderate play":     MP,
	"medium play":       MP,
	"used":              MP,
	"played":            MP,
	"fine":              MP,

	"hp":             HP,
	"heavily played": HP,
	"heavy play":     HP,

	"po":      PO,
	"d":       PO,
	"dmg":     PO,
	"damaged": PO,
	"poor":    PO,
}

// ParseCondition reads a grade in the spellings stores share, ignoring case
// and surrounding space. A store-specific reading, like CardTrader's "Played", is the
// scraper's to map first; anything else returns "" and an error wrapping
// ErrInvalidCondition.
func ParseCondition(s string) (Condition, error) {
	grade, found := conditionWords[strings.ToLower(strings.TrimSpace(s))]
	if !found {
		return "", fmt.Errorf("%w: %q", ErrInvalidCondition, s)
	}
	return grade, nil
}

// slabGrades is the condition Slab.Fold reads each grader's whole scores and
// labels as.
var slabGrades = map[string]map[string]Condition{
	"PSA": {
		"10": NM,
		"9":  NM,
		"8":  NM,
		"7":  NM,
		"6":  SP,
		"5":  SP,
		"4":  MP,
		"3":  MP,
		"2":  HP,
		"1":  HP,
	},
	"BGS": {
		"10": NM,
		"9":  NM,
		"8":  SP,
		"7":  SP,
		"6":  MP,
		"5":  MP,
		"4":  MP,
		"3":  HP,
		"2":  HP,
		"1":  PO,
	},
	"CGC": {
		"Pristine":          NM,
		"Pristine 10":       NM,
		"10":                NM,
		"9":                 NM,
		"8":                 NM,
		"7":                 SP,
		"6":                 SP,
		"5":                 MP,
		"4":                 MP,
		"3":                 HP,
		"2":                 HP,
		"1":                 PO,
		"Authentic Altered": PO,
	},
	"GRAAD": {
		"10": NM,
		"9":  NM,
		"8":  NM,
		"7":  NM,
		"6":  SP,
		"5":  SP,
		"4":  MP,
		"3":  MP,
		"2":  HP,
		"1":  PO,
	},
	"AiGrading": {
		"10": NM,
		"9":  NM,
		"8":  NM,
		"7":  NM,
		"6":  SP,
		"5":  SP,
		"4":  MP,
		"3":  MP,
		"2":  HP,
		"1":  PO,
	},
}

// Scraper is the interface both Sellers and Vendors need to implement
type Scraper interface {
	// Load the scraper with data according to the configuration
	Load(ctx context.Context) error

	// Retrieve the ScraperInfo associated with the scraper
	Info() ScraperInfo
}

// MultiScraper is the interface both Market and Trader need to implement
type MultiScraper interface {
	// Retrieve the ScraperInfo for an internal scraper with the given name
	InfoForScraper(name string) ScraperInfo

	// MultiScraper implements the Scraper interface
	Scraper
}

// Carter is the interface used to identify Seller scrapers that can
// add entries to the online cart of the provider.
type Carter interface {
	// Enable the cart interface (loading the existing cart for example).
	Activate(ctx context.Context, cuser, pass string) error

	// Add an InventoryEntry to the online cart.
	Add(ctx context.Context, entry InventoryEntry) error
}

// InventoryRecord is what a Seller offers: a uuid to the entries on sale for
// it, one per condition and seller. A uuid is present only with at least one
// entry, as the Add methods write it; readers take its first entry as given.
type InventoryRecord map[string][]InventoryEntry

// Market is the interface describing actions to be performed on the
// inventory available on a platform, usually combining different sellers
type Market interface {
	// Return all names for the sellers present in the Market
	MarketNames() []string

	// Market implements the Seller interface
	Seller

	// Market implements the MultiScraper interface
	MultiScraper
}

// Trader is the interface describing actions to be performed on the
// buylist available on a platform, usually combining different vendors
type Trader interface {
	// Return all names for the sellers present in the Trader
	TraderNames() []string

	// Trader implements the Vendor interface
	Vendor

	// Trader implements the MultiScraper interface
	MultiScraper
}

// Seller is the interface describing actions to be performed on a seller inventory
type Seller interface {
	// Return the inventory Load collected, empty before it has run.
	Inventory() InventoryRecord

	// Seller implements the Scraper interface
	Scraper
}

// BuylistRecord is what a Vendor buys: a uuid to the entries it will pay for,
// one per condition and vendor. A uuid is present only with at least one
// entry, as the Add methods write it; readers take its first entry as given.
type BuylistRecord map[string][]BuylistEntry

// Vendor is the interface describing actions to be performed on a vendor buylist
type Vendor interface {
	// Return the buylist Load collected, empty before it has run.
	Buylist() BuylistRecord

	// Vendor implements the Scraper interface
	Scraper
}

// ScraperOptions are the settings a scraper accepts through ScraperConfig.
type ScraperOptions struct {
	DisableRetail  bool
	DisableBuylist bool
}

// ScraperConfig is implemented by scrapers that accept ScraperOptions after
// they have been initialized.
type ScraperConfig interface {
	SetConfig(ScraperOptions)
}
