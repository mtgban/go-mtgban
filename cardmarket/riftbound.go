package cardmarket

import (
	"errors"
	"fmt"
	"strings"

	cm "github.com/mtgban/go-cardmarket"

	"github.com/mtgban/go-mtgban/matcher"
)

// bridgeNamesCard reports whether a bridged printing is the card the
// product names, allowing for the datastore's own shortened or misspelt
// wording. It is what keeps a bridge link to a fused-token product (whose
// TCGplayer id names an unrelated dual-faced card) from landing.
func bridgeNamesCard(b *matcher.Backend, product *cm.Product, cardID string) bool {
	co, err := b.GetUUID(cardID)
	if err != nil {
		return false
	}
	name, _, _ := strings.Cut(product.Name, " (V.")
	// A promo's name carries what sets it apart, "(JP Exclusive)" and the like.
	cardName := co.Name
	for {
		if matcher.CloseName(cardName, name) {
			return true
		}
		bare, decorated := strings.CutSuffix(cardName, ")")
		i := strings.LastIndex(bare, " (")
		if !decorated || i <= 0 {
			return false
		}
		cardName = bare[:i]
	}
}

// riftboundChineseShelf is the expansion id of Project K (Cardmarket spells its
// code FND), the Chinese demo prints. The shelf reuses Origins names and
// numbers for prints the datastore does not carry, so walking it would price
// them onto the Origins printings.
const riftboundChineseShelf = 6480

// riftboundNonEnglish holds the products Cardmarket shelves among the English
// cards that were printed in another language alone: the Korean Ahri,
// Nine-Tailed Fox showcases (303a) and Jinx and Yasuo promos, the Chinese
// Exclusive Kennen and Seraphine showcases and Master Yi, Tempered (113b),
// the Chinese regional top-cut promos and Secret Garden tokens, and the
// French Altar to Unity.
var riftboundNonEnglish = map[int]bool{
	907588: true,
	916878: true,
	916943: true,
	917605: true,
	917606: true,
	924950: true,
	866421: true,
	900480: true,
	900504: true,
	873230: true,
	891137: true,
	914323: true,
	914324: true,
	914325: true,
	914326: true,
	891913: true,
	916668: true,
	916669: true,
	916670: true,
	914327: true,
	867775: true,
	891138: true,
	900392: true,
	900393: true,
	900394: true,
	900395: true,
	900396: true,
}

// riftboundFoilLinks names the TCGplayer product of the Vendetta: Promos
// runes (R01-R06, V.2): the shelf sells as its own product the foil rune that
// TCGplayer sells as the Foil of Vendetta's rune.
var riftboundFoilLinks = map[int]int{
	917119: 706028, // Fury Rune
	917120: 706010, // Calm Rune
	917123: 706067, // Mind Rune
	917140: 706006, // Body Rune
	917141: 706011, // Chaos Rune
	917151: 706078, // Order Rune
}

// riftboundShelves spells a Cardmarket shelf of promotional prints as the set
// the datastore files them in and the bundle it labels them with; a starred
// number is the bundle's serial-numbered print.
var riftboundShelves = map[string]struct{ edition, label, starLabel string }{
	"Riftbound x T1 Worlds 2025": {
		edition:   "T1 2025 Worlds Champion Bundles",
		label:     "T1 Worlds Champion Signature Edition Bundle",
		starLabel: "T1 Worlds Champion Signature Edition Bundle Serial Numbered",
	},
}

// riftboundUnpricedShelves are the shelves whose wording names no printing:
// Plated Legends' metal cards name no set, so it reaches the base sets' own
// printings, which other products already price. Only a productLinks row
// prices one of their products.
var riftboundUnpricedShelves = map[string]bool{
	"Plated Legends - Metal Cards": true,
}

// otherSetPromo reports whether a product on a "<Set>: Promos" shelf landed
// on a printing promoted for another set of the datastore. The matcher folds
// every such shelf into one "Promos" heading, so a set's promo can reach
// another set's printing at the same number, which that set's own shelf
// already prices. A shelf naming its own set keeps its printings.
func (r *resolver) otherSetPromo(product *cm.Product, cardID string) bool {
	set, promos := strings.CutSuffix(product.ExpansionName, ": Promos")
	if r.gameID != cm.GameRiftbound || !promos {
		return false
	}
	co, err := r.backend.GetUUID(cardID)
	if err != nil {
		return false
	}
	for _, promoType := range co.PromoTypes {
		_, namesSet := r.backend.NormalizedSets[matcher.Normalize(promoType)]
		if namesSet && !matcher.Equals(promoType, set) {
			return true
		}
	}
	return false
}

// ownSetPromo places a promo rune of a "<Set>: Promos" shelf among the set's
// own printings, where TCGplayer files them (Vendetta's R04b, Origins' 126b).
// The matcher keeps every promo heading off the main sets, so the set is
// asked by name, and only a lettered number is kept: the plain printing at a
// promo's number is the main-set card. Runes alone: a champion's lettered
// art on these shelves is the main shelf's own product, already priced there.
func (r *resolver) ownSetPromo(product *cm.Product, cardName, number string) (string, string) {
	name, promos := strings.CutSuffix(product.ExpansionName, ": Promos")
	if !promos || !strings.HasSuffix(cardName, " Rune") {
		return "", ""
	}
	set, err := r.backend.GetSetByName(name)
	if err != nil {
		return "", ""
	}
	cardID, cardIDFoil, err := r.matchNumbered(cardName, set.Name, number, false)
	if err != nil {
		return "", ""
	}
	for _, id := range []string{cardID, cardIDFoil} {
		if id == "" {
			continue
		}
		co, err := r.backend.GetUUID(id)
		if err != nil || co.SetCode != set.Code || co.Number == "" {
			return "", ""
		}
		last := co.Number[len(co.Number)-1]
		if last >= '0' && last <= '9' {
			return "", ""
		}
	}
	return cardID, cardIDFoil
}

// resolveRiftbound names a Riftbound product's printing: the one the
// datastore records under the product's id; else, for a Vendetta promo rune,
// the foil TCGplayer sells it as; else the one the bridge links, where the
// name still agrees with it; else the one its name and number reach, on the
// shelf riftboundShelves files it under.
func resolveRiftbound(r *resolver, product *cm.Product) (string, string, bool, error) {
	if riftboundNonEnglish[product.IDProduct] {
		return "", "", false, errForeign
	}
	cardID := r.backend.ConvertID(matcher.IDSpaceCardmarket, fmt.Sprint(product.IDProduct))
	if cardID != "" {
		return r.withFoil(cardID)
	}
	// The foil is the whole product: the nonfoil of the same TCGplayer
	// product is priced by the set's own rune.
	foilLink, linked := riftboundFoilLinks[product.IDProduct]
	if linked {
		id, err := r.backend.MatchIDFinish(fmt.Sprint(foilLink), "foil")
		if err != nil {
			return "", "", false, err
		}
		return id, id, false, nil
	}
	id, found := r.bridged(product)
	if found && bridgeNamesCard(r.backend, product, id) {
		if r.offShelf(product, id) {
			return "", "", false, errNoPrinting
		}
		return r.withFoil(id)
	}
	if riftboundUnpricedShelves[product.ExpansionName] {
		return "", "", false, nil
	}

	fields := strings.SplitN(product.Name, " (V.", 2)
	cardName := fields[0]
	number := product.Number
	edition := product.ExpansionName
	if len(fields) > 1 {
		number = strings.TrimSpace(number + " V." + strings.TrimSuffix(fields[1], ")"))
	}
	// Only the rarity tells an oversized card from the set's own at its
	// number; a card with no oversized printing is then unsupported.
	if product.Rarity == "Oversized" {
		number = strings.TrimSpace(number + " Oversized")
	}
	if shelf, found := riftboundShelves[product.ExpansionName]; found {
		label := shelf.label
		if strings.HasSuffix(product.Number, "*") {
			label = shelf.starLabel
		}
		edition, number = shelf.edition, strings.TrimSpace(number+" "+label)
	}

	cardID, cardIDFoil, err := r.matchNumbered(cardName, edition, number, true)
	if cardID == "" && errors.Is(err, matcher.ErrCardWrongVariant) {
		cardID, cardIDFoil = r.ownSetPromo(product, cardName, number)
		if cardID != "" {
			err = nil
		}
	}
	if err != nil || cardID == "" {
		return "", "", false, err
	}
	if r.otherSetPromo(product, cardID) {
		return "", "", false, errNoPrinting
	}
	return cardID, cardIDFoil, false, nil
}
