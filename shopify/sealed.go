package shopify

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/internal/sealedname"
	"github.com/mtgban/go-mtgban/internal/storefront"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// Sealed prices the sealed product of one game a shop sells, converted to
// dollars at the day's rate.
type Sealed struct {
	logCallback mtgban.LogCallbackFunc

	backend *matcher.Backend
	store   store
	client  *storefront.Client
	placer  *sealedname.Placer

	// rates converts each currency to dollars, keyed in lower case.
	rates  map[string]float64
	quoted quoted

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord
}

func newSealedScraper(b *matcher.Backend, s store) (*Sealed, error) {
	if s.sealed[b.Game] == "" {
		return nil, fmt.Errorf("unsupported game %q", b.Game)
	}
	s.url = cmp.Or(s.sealedURL, s.url)
	scraper := &Sealed{
		backend:   b,
		store:     s,
		client:    newClient(s),
		inventory: mtgban.InventoryRecord{},
	}
	scraper.placer = sealedname.NewPlacer(b, s.key+"Id", scraper.printf)
	return scraper, nil
}

func (s *Sealed) printf(format string, a ...any) {
	if s.logCallback != nil {
		s.logCallback("["+s.store.shorthand+"Sealed] "+format, a...)
	}
}

// dearest is the most a product's variants for sale cost, in dollars.
func (s *Sealed) dearest(p product) float64 {
	most := 0.0
	for _, v := range p.Variants.Nodes {
		if v.AvailableForSale {
			most = max(most, v.Price.Amount*s.rates[strings.ToLower(v.Price.CurrencyCode)])
		}
	}
	return most
}

// openedRe matches the variants of a product that is not new.
var openedRe = regexp.MustCompile(`(?i)\b(?:damaged|used|opened)\b`)

var (
	// boosterRE matches the booster a title closes with, some naming two.
	boosterRE = regexp.MustCompile(`(?i)\bbooster (?:packs?|box(?:es)?)(?: & (?:boxes|cases))?$`)
	// oneBoosterRE matches a variant that is a pack or a box.
	oneBoosterRE = regexp.MustCompile(`(?i)^(?:1x? )?(?:sealed )?(booster (?:pack|box))\b`)
	// holdsRE matches a variant holding many of the product.
	holdsRE = regexp.MustCompile(`(?i)^(?:factory )?sealed (case|display) of \d+`)
	// countedRE matches the count a variant opens with.
	countedRE = regexp.MustCompile(`(?i)^(?:(\d+)x? |(?:complete|factory sealed)\b)`)
	// namedRE matches the card a variant's blister shows.
	namedRE = regexp.MustCompile(` \([A-Z][a-z]+\)$`)
	// colorRE matches what a variant says of the card it names.
	colorRE = regexp.MustCompile(` \([^()]*\)$`)
	// plainBoxRE matches a variant that says no more than box.
	plainBoxRE = regexp.MustCompile(`(?i)^1x? box\b`)
	// boxedRE matches a title that says what the product comes in.
	boxedRE = regexp.MustCompile(`(?i)\b(?:box|collection|tin)\b`)
)

// variantTitle is the title of the product a variant is, "" where it is
// several of them.
func variantTitle(title, variant string) string {
	booster := oneBoosterRE.FindStringSubmatch(variant)
	holds := holdsRE.FindStringSubmatch(variant)
	counted := countedRE.FindStringSubmatch(variant)
	random := strings.Contains(strings.ToLower(variant), "(random)")
	switch {
	case variant == "" || variant == "Default Title" || variant == "Original" || variant == "Reprint":
		return title
	case booster != nil && boosterRE.MatchString(title):
		return boosterRE.ReplaceAllString(title, booster[1])
	case booster != nil:
		return title + " " + booster[1]
	case holds != nil:
		return boosterRE.ReplaceAllStringFunc(title, func(s string) string {
			if strings.HasSuffix(strings.ToLower(s), "cases") {
				return "Booster Box"
			}
			return s
		}) + " " + holds[1]
	case counted == nil:
		return title + " (" + colorRE.ReplaceAllString(variant, "") + ")"
	case counted[1] != "1", random && !strings.Contains(variant, "Booster Pack"):
		return ""
	case plainBoxRE.MatchString(variant) && !boxedRE.MatchString(title):
		return title + " Box"
	case random:
		return title
	}
	return title + namedRE.FindString(variant)
}

// splitVariants makes each variant a product of its own, under its own id.
func splitVariants(products []product) []product {
	var split []product
	for _, p := range products {
		variants := p.Variants.Nodes
		if len(variants) == 1 && variants[0].Title == "Default Title" {
			split = append(split, p)
			continue
		}
		title := p.Title
		for _, v := range variants {
			p.Title = variantTitle(title, v.Title)
			if p.Title == "" {
				continue
			}
			p.ID, p.Variants.Nodes = v.ID, []variant{v}
			split = append(split, p)
		}
	}
	return split
}

// price records what each matched product sells for.
func (s *Sealed) price(products []product) {
	if s.store.sealedVariants {
		products = splitVariants(products)
	}
	listings := make([]sealedname.Listing, len(products))
	for i, p := range products {
		listings[i] = sealedname.Listing{ID: lastPart(p.ID), Title: p.Title, Shelf: p.ProductType, Dearest: s.dearest(p)}
	}
	s.placer.Price(listings, func(uuid string, i int) bool { return s.add(uuid, products[i]) })
}

// add records a product's first new copy, and says whether it had one.
func (s *Sealed) add(uuid string, p product) bool {
	for _, v := range p.Variants.Nodes {
		if !v.AvailableForSale || v.Price.Amount <= 0 || openedRe.MatchString(v.Title) {
			continue
		}
		rate, found := s.rates[strings.ToLower(v.Price.CurrencyCode)]
		if !found {
			s.printf("no rate for %q", v.Price.CurrencyCode)
			continue
		}
		id := lastPart(v.ID)
		err := s.inventory.AddUnique(uuid, &mtgban.InventoryEntry{
			Conditions: mtgban.NM,
			Price:      v.Price.Amount * rate,
			URL:        s.store.url + "/products/" + p.Handle + "?variant=" + id,
			OriginalID: lastPart(p.ID),
			InstanceID: id,
		})
		if err != nil {
			s.printf("%s %q: %v", lastPart(p.ID), p.Title, err)
			return false
		}
		s.quoted.add(v.Price.CurrencyCode)
		return true
	}
	return false
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (s *Sealed) Load(ctx context.Context) error {
	rates, err := mtgban.GetExchangeRates(ctx)
	if err != nil {
		return err
	}
	s.rates = rates

	var products []product
	err = s.client.Products(ctx, "available_for_sale:true AND "+s.store.sealed[s.backend.Game], func(p product) {
		products = append(products, p)
	})
	if err != nil {
		return fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err)
	}
	s.price(products)
	if len(s.inventory) == 0 {
		return fmt.Errorf("%w: nothing priced over %d products", mtgban.ErrInventoryLoad, len(products))
	}
	s.inventoryDate = time.Now()
	return nil
}

// Inventory returns what Load collected. See mtgban.Seller.
func (s *Sealed) Inventory() mtgban.InventoryRecord {
	return s.inventory
}

// Info describes this scraper. See mtgban.Scraper.
func (s *Sealed) Info() (info mtgban.ScraperInfo) {
	info.Name = s.store.name
	info.Shorthand = s.store.shorthand + "Sealed"
	info.Family = s.store.shorthand
	info.Game = s.backend.Game
	info.CountryFlag = s.store.country
	// Another shop ships by its own rules.
	info.DomesticOnly = s.store.domesticOnly && s.store.sealedURL == ""
	info.SealedMode = true
	info.NoQuantityInventory = true
	info.InventoryTimestamp = &s.inventoryDate
	s.quoted.describe(&info, s.rates)
	return
}
