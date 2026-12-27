package tcgplayer

import (
	"slices"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"

	"github.com/mtgban/go-tcgplayer"
)

// productIDKeys are the identifiers that give a card a TCGplayer product.
var productIDKeys = [...]string{"tcgplayerProductId", "tcgplayerEtchedProductId", "tcgplayerAlternativeFoilProductId"}

// catalogLinkKey is what a product and a card must agree on to be linked.
func catalogLinkKey(setName, name, number string) string {
	return matcher.Normalize(setName) + "|" + matcher.Normalize(name) + "|" + strings.TrimLeft(number, "0")
}

// namedGroups lists, for each group whose products carry no number and are
// linked by name, the sets a product may land in.
var namedGroups = map[string][]string{
	"Revised Edition (Foreign White Border)": {"FWB"},
	"Renaissance":                            {"REN", "RENDE", "RIN"},
}

// namedGroupCard answers the card with no product of its own that a product
// of one of the namedGroups sells. Match reads the language off the product's
// name, "Abomination (German)", and picks that language's set.
func namedGroupCard(b *matcher.Backend, product tcgplayer.Product, group string) string {
	name, variant := GetProductNameAndVariant(&product)
	uuid, err := b.Match(&matcher.InputCard{Name: name, Variation: variant, Edition: group})
	if err != nil {
		return ""
	}
	co, err := b.GetUUID(uuid)
	if err != nil || !slices.Contains(namedGroups[group], co.SetCode) {
		return ""
	}
	// A language copy carries its original's product id, which prices the original
	if b.ConvertID(matcher.IDSpaceTCGplayer, co.Identifiers["tcgplayerProductId"]) == uuid {
		return ""
	}
	return uuid
}

// catalogLinks ties each catalog product the datastore names no card for to
// the one card it sells, by product id.
//
// The datastore takes Magic's product ids from Scryfall, which can leave a
// printing TCGplayer shelves in a group of its own without one, as a set's
// promo pack cards sold from "Promo Pack: <set>". A product is tied to a
// card only when nothing is in doubt: no card claims the product, the card
// has no product of its own, the two share an English name and a collector
// number, the product's group is named for the card's set (whole, or after
// a "Promo Pack: "-style prefix), and each is the other's only candidate.
//
// The namedGroups are the exception: their products carry no number and their
// cards are not English, so Match ties each by name, language and art letter.
// Each is still the other's only candidate.
func catalogLinks(b *matcher.Backend, dump *tcgplayer.CatalogDump) map[int]string {
	claimed := map[string]bool{}
	unlinked := map[string][]matcher.Card{}
	for _, code := range b.GetAllSets() {
		set, err := b.GetSet(code)
		if err != nil {
			continue
		}
		for _, card := range set.Cards {
			owned := false
			for _, key := range productIDKeys {
				id := card.Identifiers[key]
				if id != "" {
					claimed[id] = true
					owned = true
				}
			}
			if owned || card.Language != "English" {
				continue
			}
			key := catalogLinkKey(set.Name, card.Name, card.Number)
			unlinked[key] = append(unlinked[key], card)
		}
	}

	groups := map[int]string{}
	for _, group := range dump.Groups {
		groups[group.GroupID] = group.Name
	}

	products := map[string][]tcgplayer.Product{}
	for _, product := range dump.Products {
		if claimed[strconv.Itoa(product.ProductID)] {
			continue
		}
		group := groups[product.GroupID]
		if namedGroups[group] != nil {
			uuid := namedGroupCard(b, product, group)
			if uuid != "" {
				products[uuid] = append(products[uuid], product)
			}
			continue
		}
		number := product.Extended("Number")
		if number == "" {
			continue
		}
		setNames := []string{group}
		_, after, found := strings.Cut(group, ": ")
		if found {
			setNames = append(setNames, after)
		}
		var hits []matcher.Card
		for _, setName := range setNames {
			hits = append(hits, unlinked[catalogLinkKey(setName, product.Name, number)]...)
		}
		if len(hits) != 1 {
			continue
		}
		products[hits[0].UUID] = append(products[hits[0].UUID], product)
	}

	links := map[int]string{}
	for uuid, list := range products {
		if len(list) == 1 {
			links[list[0].ProductID] = uuid
		}
	}
	return links
}
