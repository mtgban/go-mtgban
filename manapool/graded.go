package manapool

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

// Graded prices the graded slabs among Mana Pool's unique singles, each one
// copy with a page of its own.
type Graded struct {
	logCallback mtgban.LogCallbackFunc
	partner     string

	backend *matcher.Backend

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord
}

// NewScraperGraded returns a scraper pricing the graded slabs Mana Pool sells,
// matching against b.
func NewScraperGraded(b *matcher.Backend) *Graded {
	mp := Graded{backend: b}
	mp.inventory = mtgban.InventoryRecord{}
	return &mp
}

func (mp *Graded) printf(format string, a ...any) {
	if mp.logCallback != nil {
		mp.logCallback("[MPGraded] "+format, a...)
	}
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (mp *Graded) Load(ctx context.Context) error {
	list, err := GetUniqueList(ctx)
	if err != nil {
		return err
	}

	mp.printf("Found %d unique singles", len(list))
	mp.price(list)
	mp.inventoryDate = time.Now()
	return nil
}

// price records every graded row of the list of unique singles.
func (mp *Graded) price(list []Product) {
	for _, card := range list {
		if card.Unique == nil || card.Unique.Grading == nil {
			continue
		}

		cardID, err := resolve(mp.backend, card)
		if err != nil {
			mp.printf("%v", err)
			continue
		}
		if cardID == "" {
			continue
		}

		if card.Unique.URL == "" {
			mp.printf("no page for %s [%s] %s", card.Name, card.SetCode, card.ProductID)
			continue
		}
		u, err := url.Parse(card.Unique.URL)
		if err != nil {
			mp.printf("%v", err)
			continue
		}
		if mp.partner != "" {
			v := u.Query()
			v.Set("ref", mp.partner)
			u.RawQuery = v.Encode()
		}

		// The seller's own condition is left out: nearly every slab claims none
		slab, grade, unread := readSlab(*card.Unique.Grading)
		slab.Cert = strings.TrimSpace(card.Unique.Grading.CertNumber)
		if unread != "" {
			mp.printf(mtgban.UnreadSlabFormat, unread)
		}

		out := &mtgban.InventoryEntry{
			Conditions: grade,
			Price:      float64(card.PriceCents) / 100.0 * buyerFee,
			Quantity:   card.AvailableQuantity,
			Available:  card.AvailableQuantity,
			URL:        u.String(),
			InstanceID: card.ProductID,
			Slab:       slab,
		}
		err = mp.inventory.Add(cardID, out)
		if err != nil {
			mp.printf("%v", err)
		}
	}
}

// readSlab reads a label as a slab and the condition it folds to. A slab it
// cannot read is NM, an UnreadSlab, with its wording returned for the log.
func readSlab(grading Grading) (slab *mtgban.Slab, grade mtgban.Condition, unread string) {
	slab = &mtgban.Slab{Grader: grading.Grader}
	if grading.Grade >= 1 && grading.Grade <= 10 {
		// A Slab's score goes in half steps
		slab.Score = math.Floor(grading.Grade*2) / 2
	}

	grade, found := slab.Fold()
	if found {
		return slab, grade, ""
	}
	if slab.ScoredWithoutFoldTable() {
		return slab, mtgban.NM, ""
	}
	unread = fmt.Sprintf("%s %v", grading.Grader, grading.Grade)
	return mtgban.UnreadSlab(grading.Grader, unread), mtgban.NM, unread
}

// Inventory returns what Load collected. See mtgban.Seller.
func (mp *Graded) Inventory() mtgban.InventoryRecord {
	return mp.inventory
}

// Info describes this scraper. See mtgban.Scraper.
func (mp *Graded) Info() (info mtgban.ScraperInfo) {
	info.Name = "Mana Pool"
	info.Shorthand = "MPGraded"
	info.Family = family
	info.InventoryTimestamp = &mp.inventoryDate
	info.Game = mp.backend.Game
	info.GradedMode = true
	return
}
