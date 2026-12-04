// Package gundam loads a Gundam Card Game datastore.
//
// The datastore is built by github.com/mtgban/datastore-gen's cmd/gundam
// from the TCGplayer catalog dump for category 86, annotated with the
// gcg-api mirror of Bandai's own card list. Identity is the catalog's:
// every entry is one priced printing of an English single product, so
// every uuid is priced by construction. Almost every product sells in a
// single finish, and the one sold both plain and holofoil carries an entry
// per finish, the holofoil one's id suffixed with the printing's name.
// Alternate arts and
// event printings share their base card's collector number and are told
// apart by the variant label the builder distills from the product name.
package gundam

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
)

// Datastore is the cmd/gundam output: sets keyed by code, one card entry
// per priced finish, and the sealed products.
type Datastore struct {
	Game string `json:"game"`
	Sets map[string]struct {
		Name        string `json:"name"`
		ReleaseDate string `json:"releaseDate"`
		// Type is "promo" on the sets that hand their cards out rather than
		// sell them in packs, and empty on every other.
		Type string `json:"type,omitempty"`
	} `json:"sets"`
	Cards  []DatastoreCard   `json:"cards"`
	Sealed []DatastoreSealed `json:"sealed"`

	// Properties orders the values a set lists, one list per property named
	// in the singular: rarities rarest first, colours in the game's own order.
	Properties map[string][]string `json:"properties"`
}

// DatastoreCard is one printing as the datastore publishes it.
type DatastoreCard struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Number  string   `json:"number"`
	SetCode string   `json:"setCode"`
	Rarity  string   `json:"rarity"`
	Colors  []string `json:"colors"`
	Type    string   `json:"type"`

	// Variant is the label distilled from the product name's qualifiers:
	// empty for the base printing, "SP", "Link Rare", the name of the event
	// a promo was handed out at, or the mobile suit's form for the cards
	// that print one ("Waverider Mode").
	Variant string `json:"variant,omitempty"`

	// PromoTypes are those same qualifiers as tokens, one per promotion,
	// which is what a query is written in. The variant above is the words
	// a reader is shown, and it carries what the tokens leave out: the
	// builder keeps the card's subject out of them - which part of a
	// multi-part token this is - and that is what tells two printings apart
	// when their promotions are identical.
	PromoTypes []string `json:"promoTypes,omitempty"`

	// Finish is the TCGplayer printing this entry prices, "Normal" or
	// "Holofoil". Entries sharing everything but the finish are the same
	// product sold both ways.
	Finish string `json:"finish"`

	Image         string `json:"image"`
	ExternalLinks struct {
		TcgPlayerID int `json:"tcgPlayerId"`
	} `json:"externalLinks"`

	// Identifiers are the store ids by name; they win over ExternalLinks.
	Identifiers map[string]string `json:"identifiers"`
}

// DatastoreSealed is one sealed product as the datastore publishes it.
type DatastoreSealed struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	SetCode       string `json:"setCode"`
	ReleaseDate   string `json:"releaseDate"`
	Image         string `json:"image"`
	ExternalLinks struct {
		TcgPlayerID int `json:"tcgPlayerId"`
	} `json:"externalLinks"`
	Identifiers map[string]string `json:"identifiers"`
}

// Load reads a Gundam datastore from r and returns a Backend for it, or an
// error when r holds something else. The datastore names its game at the
// root, and every card carries the identity fields the backend is built
// from.
//
// It reads the {"meta":...,"data":...} envelope the builders publish, where
// "data" holds the payload; a bare document reads as empty and is refused.
func Load(r io.Reader) (*matcher.Backend, error) {
	var envelope struct {
		Data Datastore `json:"data"`
	}
	if err := json.NewDecoder(r).Decode(&envelope); err != nil {
		return nil, err
	}
	payload := envelope.Data
	if payload.Game != "gundam" || len(payload.Sets) == 0 || len(payload.Cards) == 0 {
		return nil, errors.New("not a Gundam datastore")
	}
	for _, card := range payload.Cards {
		if card.ID == "" || card.Name == "" || card.Finish == "" {
			return nil, errors.New("not a Gundam datastore")
		}
	}
	for i := range payload.Cards {
		payload.Cards[i].readIdentifiers()
	}
	return payload.newBackend(), nil
}

// setIsPromotional reports whether a set hands out promotional printings.
// The datastore types the sets it knows to be promotional; where it says
// nothing the name carries it, every promotional set of this game naming
// itself so ("Gundam Promotional Cards", "Promotional Resource Tokens").
func setIsPromotional(set *matcher.Set) bool {
	return set.Type == "promo" || strings.Contains(strings.ToLower(set.Name), "promotional")
}

// qualifiedName spells a printing the way TCGplayer names the product, the
// card name followed by the qualifier that tells it from its siblings
// ("Gundam (SP)"). A Gundam card is named after a mobile suit or a pilot,
// so a bare name reaches every printing of it and the qualifier is the only
// thing that says which; the catalog spells it out, so it is worth being
// able to search for. Empty for a base printing, which the bare name
// already describes.
func qualifiedName(card *DatastoreCard) string {
	if card.Variant == "" {
		return ""
	}
	return card.Name + " (" + card.Variant + ")"
}

func (payload *Datastore) newBackend() *matcher.Backend {
	b := matcher.NewBackend(matcher.IDSpaceTCGplayer)

	for code, set := range payload.Sets {
		b.AllSets = append(b.AllSets, code)
		releaseDateTime, _ := time.Parse("2006-01-02", set.ReleaseDate)
		b.Sets[code] = &matcher.Set{
			Name:            set.Name,
			Code:            code,
			Type:            set.Type,
			ReleaseDate:     set.ReleaseDate,
			ReleaseDateTime: releaseDateTime,
		}
	}

	printingsByName := map[string][]string{}
	for _, card := range payload.Cards {
		n := matcher.Normalize(card.Name)
		if !slices.Contains(printingsByName[n], card.SetCode) {
			printingsByName[n] = append(printingsByName[n], card.SetCode)
		}
	}

	for _, card := range payload.Cards {
		b.AddCanonicalName(card.Name)
		qualified := qualifiedName(&card)
		if qualified == "" {
			continue
		}
		// A printing wears one token per promotion, and each reads back as
		// itself: pairing a token with the joined variant would show
		// "finalist" as "World Championship Regionals 26-27 Season 2
		// Finalist".
		for _, label := range card.PromoTypes {
			slug := matcher.PromoTypeSlug(label)
			b.AddPromoType(slug, promoTypeLabel(slug))
		}
		b.AddName(qualified)
	}

	// Group sibling entries back into their product: a dual-printing
	// product's Normal and Holofoil entries are the same card twice, and the
	// matcher wants it once, with FoilUUIDs naming the uuid each finish
	// prices.
	for _, group := range matcher.GroupProducts(payload.Cards, (*DatastoreCard).productKey) {
		printings := map[string]*DatastoreCard{}
		uuids := map[string]string{}
		for _, entry := range group {
			finish := matcher.FinishSlug(entry.Finish)
			printings[finish] = entry
			uuids[finish] = entry.ID
		}
		// The set-level card and the product id follow the plain printing
		// where one is sold, and the foil where it is not.
		card, found := matcher.DefaultPrinting(printings, false)
		if !found {
			card, found = matcher.DefaultPrinting(printings, true)
		}
		if !found {
			card = group[0]
		}
		if b.Sets[card.SetCode] == nil {
			continue
		}

		var promoTypes []string
		for _, label := range card.PromoTypes {
			if slug := matcher.PromoTypeSlug(label); slug != "" {
				promoTypes = append(promoTypes, slug)
			}
		}

		finishes, foilUUIDs := matcher.SoldFinishes(uuids)

		convertedCard := matcher.Card{
			UUID:     card.ID,
			Name:     card.Name,
			SetCode:  card.SetCode,
			Finishes: finishes,
			Number:   card.Number,
			Images: map[string]string{
				"full":      card.Image,
				"thumbnail": card.Image,
			},
			Language:   "English",
			Colors:     matcher.ColorNames(card.Colors),
			Rarity:     b.AddRarity(card.Rarity),
			Types:      cardTypes(card.Type),
			PromoTypes: promoTypes,
			IsPromo:    setIsPromotional(b.Sets[card.SetCode]),
			Printings:  printingsByName[matcher.Normalize(card.Name)],

			IsOversized: slices.Contains(promoTypes, "oversized"),

			// The collector number carries no decoration of its own, so the
			// plain number a search matches is the number itself.
			PlainNumber: Rules{}.PlainNumber(card.Number),

			Variant: card.Variant,
		}
		convertedCard.FoilUUIDs = foilUUIDs

		if card.ExternalLinks.TcgPlayerID != 0 {
			pid := fmt.Sprint(card.ExternalLinks.TcgPlayerID)
			convertedCard.Identifiers = map[string]string{
				"tcgplayerProductId": pid,
			}
			// The product id names the product, not one of its finishes, so
			// it points at the plain entry where that exists and at the
			// holofoil one when the card is only sold that way. MatchID
			// re-resolves the finish from the caller's own flag either way.
			b.ExternalIdentifiers[matcher.IDSpaceTCGplayer][pid] = card.ID
		}

		b.Sets[card.SetCode].Cards = append(b.Sets[card.SetCode].Cards, convertedCard)

		for _, entry := range group {
			b.AddPrinting(&convertedCard, entry.ID, matcher.FinishSlug(entry.Finish), card.Name, qualifiedName(card))
		}
	}

	b.Rarities = matcher.RarityNames(payload.Properties["rarity"])
	b.Colors = matcher.ColorNames(payload.Properties["color"])
	for _, set := range b.Sets {
		set.Rarities = matcher.RaritiesOf(set.Cards, b.Rarities)
		set.Colors = matcher.ColorsOf(set.Cards, b.Colors)
	}

	// Sealed products live in the sealed namespace throughout; AddSealed is
	// what files them there.
	for _, product := range payload.Sealed {
		b.AddSealed(product.ID, product.Name, product.SetCode, product.Image, matcher.SealedIdentifiers(product.Identifiers, product.ExternalLinks.TcgPlayerID))
	}
	b.Complete(Rules{})

	return b
}

// cardTypes is the card's type, as the one-element list a Card carries. The
// catalog writes a couple of them in capitals ("EX BASE" beside "EX Base"),
// which are the same type shouted, so they fold onto the spelling the rest
// of the game uses.
func cardTypes(cardType string) []string {
	if cardType == "" {
		return nil
	}
	if folded, found := typeSpellings[strings.ToLower(cardType)]; found {
		return []string{folded}
	}
	return []string{cardType}
}

// typeSpellings maps a type's lowercased spelling onto the one the datastore
// writes most, keyed lowercased so a new shouting spelling folds too.
var typeSpellings = map[string]string{
	"unit":        "Unit",
	"pilot":       "Pilot",
	"command":     "Command",
	"base":        "Base",
	"resource":    "Resource",
	"ex base":     "EX Base",
	"ex resource": "EX Resource",
}

// productKey names the product an entry is a printing of, read off what the
// entry publishes: the product id the catalog stamps on every printing it
// sells. An entry the builder mints carries none - it is minted one printing
// at a time, from an upstream record nothing else is minted from - so it is a
// product of one printing and stands for itself.
//
// Nothing here takes an id apart. The tail an id ends in is the builder's to
// spell, and a loader that reads one stops folding the day the spelling
// changes - which is exactly what "_holo" becoming "_holofoil" did here.
func (card *DatastoreCard) productKey() string {
	if card.ExternalLinks.TcgPlayerID != 0 {
		return fmt.Sprint(card.ExternalLinks.TcgPlayerID)
	}
	return card.ID
}

// readIdentifiers fills the card's links from its identifiers, which win.
func (card *DatastoreCard) readIdentifiers() {
	card.ExternalLinks.TcgPlayerID = matcher.LinkID(card.Identifiers, "tcgplayerProductId", card.ExternalLinks.TcgPlayerID)
}
