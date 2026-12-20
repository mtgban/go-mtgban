// Package yugioh loads a Yu-Gi-Oh! datastore.
//
// The datastore is built from the TCGplayer catalog dump for category 2,
// annotated with the YGOPRODeck card database. Identity is the catalog's:
// every English single product is one card, and the same collector number
// recurs as several products told apart by rarity (the Rarity Collection
// sets print one number in half a dozen rarities). The print runs a product
// sold in (1st Edition, Unlimited, Limited) are priced separately, so each
// entry is one run of one product, its id suffixed _1e, _unl or _lim, and
// sibling entries share their product's tcgPlayerId. The run is data about
// the same printing, never foilness, exactly as the foil stamping is for
// One Piece.
package yugioh

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
)

// Datastore is the builder output: sets keyed by code, one card entry per
// priced print run, and the sealed products.
type Datastore struct {
	Game string `json:"game"`
	Sets map[string]struct {
		Name        string `json:"name"`
		ReleaseDate string `json:"releaseDate"`
		// Type is "promo" on the sets that hand their cards out rather
		// than sell them in packs, and empty on every other. Yu-Gi-Oh
		// rarities name the foil treatment and never the promotion, so
		// this is the only thing that says so.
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
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Number     string   `json:"number"`
	SetCode    string   `json:"setCode"`
	Rarity     string   `json:"rarity"`
	Attributes []string `json:"attributes"`
	Type       string   `json:"type"`

	// Variant is the name-qualifier residue the builder distills from the
	// product name: empty for most printings, "Alternate Art", a color
	// ("Red") or an event label for the others.
	Variant string `json:"variant,omitempty"`

	// PromoTypes is the same residue as the labels it is made of, which
	// the joined Variant cannot be read back into: "OTS Stamp Blue" is two
	// tags, and a query naming either has to reach the printing.
	PromoTypes []string `json:"promoTypes,omitempty"`

	// OriginalReleaseDate is when this printing released, published only
	// where its set's date does not cover it - the Back to Duel field
	// centres are handed out monthly at events and filed under a set the
	// catalog dates to 2006. Empty means the set dates the printing, which
	// is what CardReleaseDate falls back to.
	OriginalReleaseDate string `json:"originalReleaseDate,omitempty"`

	// Language is what the printing is printed in, where that is not
	// English: the advent calendars are sold in German and their cards are
	// named in it, "Junk Synchron - \"Gerumpelsynchronisierer\"" at
	// AC11-DE001. Empty means English, which is what every other entry is.
	Language string `json:"language,omitempty"`

	// Watermark is the mark saying which printing of a number this is: the
	// ink it was made in ("blue", one of six Duelist League foils), the
	// version ("version1", one of four Blue-Eyes at LCKC-EN001), or the
	// letter its artwork is filed under ("a", one of three Dark Magician
	// Girls at RA03-EN123). For those printings it is the only thing
	// telling one from its siblings, and no printing wears two.
	//
	// It is not the card's own LIGHT or DARK, which is Attribute, and it
	// is not a promotion, which is why it is not among the promo types.
	Watermark string `json:"watermark,omitempty"`

	// Finish is the TCGplayer printing this entry prices, "1st Edition",
	// "Unlimited" or "Limited". Entries sharing everything but the finish
	// are the same product sold in several print runs.
	Finish string `json:"finish"`

	Image         string `json:"image"`
	ExternalLinks struct {
		TcgPlayerID int `json:"tcgPlayerId"`
		KonamiID    int `json:"konamiId"`
		// CardmarketID is the Cardmarket product a printing no TCGplayer
		// product sells is priced by.
		CardmarketID int `json:"cardmarketId,omitempty"`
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

// Load reads a Yu-Gi-Oh! datastore from r and returns a Backend for it, or
// an error when r holds something else. The datastore names its game at
// the root, and every card carries the identity fields the backend is built
// from. The collector number is not among them: the game never numbered the
// Yugi's Legendary Decks reprints, and a card the catalog sells under no
// number still has to be sold.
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
	if payload.Game != "yugioh" || len(payload.Sets) == 0 || len(payload.Cards) == 0 {
		return nil, errors.New("not a Yu-Gi-Oh datastore")
	}
	for _, card := range payload.Cards {
		if card.ID == "" || card.Name == "" || card.Finish == "" {
			return nil, errors.New("not a Yu-Gi-Oh datastore")
		}
	}
	for i := range payload.Cards {
		payload.Cards[i].readIdentifiers()
	}
	return payload.newBackend(), nil
}

// setTypePromo is what the builder types a set that hands its cards out.
const setTypePromo = "promo"

// promoTypeSlugs is a printing's promo types as the tokens a query can carry,
// which is what a card stores: a search splits its words apart before a
// filter sees them, so a tag only survives the trip as one. A printing that
// publishes none has none; its variant is the prose they were distilled out
// of, and reading it back would put on what the builder took off.
func promoTypeSlugs(card *DatastoreCard) []string {
	labels := card.PromoTypes
	if len(labels) == 0 {
		return nil
	}
	out := make([]string, 0, len(labels))
	for _, label := range labels {
		out = append(out, matcher.PromoTypeSlug(label))
	}
	return out
}

// qualifiedName spells a printing the way TCGplayer names the product, the
// card name followed by the qualifier that tells it from the siblings
// sharing its number ("Dark Magician (Purple)"). The rarity stays out of the
// spelling: it is a field of its own that the card already carries, and four
// Duelist League printings of Dark Magician share the number DL11-EN001 and
// the rarity Rare, so on the very printings that need telling apart it is
// the color and nothing else that does it. Empty for a printing the catalog
// qualifies with nothing, which the bare name already describes.
//
// Empty too for a spelling the datastore already carries as a name of its
// own: some rows keep the qualifier inside the name where others split it
// into the variant, and indexing the split row's spelling would pour its
// printings into the bucket the whole name answers with.
func qualifiedName(card *DatastoreCard, printingsByName map[string][]string) string {
	if card.Variant == "" {
		return ""
	}
	qualified := card.Name + " (" + card.Variant + ")"
	if printingsByName[matcher.Normalize(qualified)] != nil {
		return ""
	}
	return qualified
}

func (payload *Datastore) newBackend() *matcher.Backend {
	b := matcher.NewBackend(matcher.IDSpaceTCGplayer, matcher.IDSpaceCardmarket)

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
		// The builder folds a qualifier to lower case on the way in, so the
		// words are title-cased back and the acronyms looked up.
		for _, promoType := range card.PromoTypes {
			slug := matcher.PromoTypeSlug(promoType)
			b.AddPromoType(slug, promoTypeLabel(slug))
		}
		if qualified := qualifiedName(&card, printingsByName); qualified != "" {
			b.AddName(qualified)
		}
	}

	// Group sibling entries back into their product: a product priced in
	// several print runs is the same card several times, and the matcher
	// wants it once, with FoilUUIDs naming the uuid each run prices. Which
	// entries are one product is read off the identifiers they publish,
	// never off the shape of their ids.
	for _, group := range matcher.GroupProducts(payload.Cards, (*DatastoreCard).productKey) {
		printings := map[string]*DatastoreCard{}
		for _, entry := range group {
			printings[matcher.FinishSlug(entry.Finish)] = entry
		}
		// The run both flag values resolve to: a run is not foilness, so a
		// vendor's foil flag must neither strand a match nor select a run.
		card, found := matcher.DefaultPrinting(printings, false)
		if !found {
			card = group[0]
		}
		if b.Sets[card.SetCode] == nil {
			continue
		}

		promoTypes := promoTypeSlugs(card)

		colors := matcher.ColorNames(card.Attributes)

		convertedCard := matcher.Card{
			UUID:    card.ID,
			Name:    card.Name,
			SetCode: card.SetCode,
			// One product is one printing regardless of print run, so both
			// flag values resolve to the default run's uuid; only the run
			// wording selectFinish reads can re-key onto a sibling.
			Finishes: []string{matcher.FinishNonfoil, matcher.FinishFoil},
			Number:   card.Number,
			Images: map[string]string{
				"full":      card.Image,
				"thumbnail": card.Image,
			},
			// English unless the printing says otherwise, which only the
			// German advent calendars do. A language is not a promotion and
			// is not among the promo types; the matcher already refuses a
			// printing whose language a listing did not ask for.
			Language: cmp.Or(card.Language, "English"),
			Colors:   colors,
			Rarity:   b.AddRarity(card.Rarity),

			OriginalReleaseDate: card.OriginalReleaseDate,

			// The one field on a Card for a mark a printing wears that is
			// neither a promotion nor a property of the card - Magic tells
			// the Guild Kits apart by it the same way. Colors is the card's
			// Attribute and stays that: a printing's ink beside a monster's
			// DARK would be two vocabularies in one field, and the site
			// filters colours through it.
			Watermark: card.Watermark,

			Types:      []string{card.Type},
			PromoTypes: promoTypes,
			IsPromo:    payload.Sets[card.SetCode].Type == setTypePromo,
			Printings:  printingsByName[matcher.Normalize(card.Name)],

			IsOversized: slices.Contains(promoTypes, "oversized"),

			PlainNumber: Rules{}.PlainNumber(card.Number),

			Variant: card.Variant,
		}
		// Register the uuid each run prices under the name the game's rules
		// give it, beside the flag-driven defaults, so an input naming a run
		// reaches every sibling.
		foilUUIDs := map[string]string{
			matcher.FinishNonfoil: card.ID,
			matcher.FinishFoil:    card.ID,
		}
		for finish, entry := range printings {
			foilUUIDs[finish] = entry.ID
		}
		convertedCard.FoilUUIDs = foilUUIDs

		links := card.ExternalLinks
		if links.TcgPlayerID != 0 || links.KonamiID != 0 || links.CardmarketID != 0 {
			convertedCard.Identifiers = map[string]string{}
		}
		if card.ExternalLinks.TcgPlayerID != 0 {
			pid := fmt.Sprint(card.ExternalLinks.TcgPlayerID)
			convertedCard.Identifiers["tcgplayerProductId"] = pid
			// The product id names the product, not one of its runs, so it
			// points at the same default entry the flags resolve to.
			b.ExternalIdentifiers[matcher.IDSpaceTCGplayer][pid] = card.ID
		}
		if card.ExternalLinks.KonamiID != 0 {
			// Konami's own id, which ties a rename together (Darkfall/Dark
			// Trap Hole) across sets nameRespellings cannot: not indexed
			// through ExternalIdentifiers, since nothing looks it up by
			// itself the way a vendor id is looked up.
			convertedCard.Identifiers["konamiId"] = fmt.Sprint(card.ExternalLinks.KonamiID)
		}
		if links.CardmarketID != 0 {
			mcmID := fmt.Sprint(links.CardmarketID)
			convertedCard.Identifiers["mcmId"] = mcmID
			b.ExternalIdentifiers[matcher.IDSpaceCardmarket][mcmID] = card.ID
		}

		b.Sets[card.SetCode].Cards = append(b.Sets[card.SetCode].Cards, convertedCard)

		qualified := qualifiedName(card, printingsByName)
		for _, entry := range group {
			b.AddPrinting(&convertedCard, entry.ID, matcher.FinishSlug(entry.Finish), card.Name, qualified)
		}
	}

	b.Rarities = matcher.RarityNames(payload.Properties["rarity"])
	b.Colors = matcher.ColorNames(payload.Properties["attribute"])
	for _, set := range b.Sets {
		set.Rarities = matcher.RaritiesOf(set.Cards, b.Rarities)
		set.Colors = matcher.ColorsOf(set.Cards, b.Colors)
	}

	// Sealed products live in the sealed namespace throughout; AddSealed
	// is what files them there.
	for _, product := range payload.Sealed {
		b.AddSealed(product.ID, product.Name, product.SetCode, product.Image, matcher.SealedIdentifiers(product.Identifiers, product.ExternalLinks.TcgPlayerID))
	}
	b.Complete(Rules{})

	return b
}

// productKey names the product an entry is a printing of, read off what the
// entry publishes. A product the catalog sells stamps its product id on every
// printing of it, and one minted from a Cardmarket product that product's id;
// an entry the builder mints from neither names the European code its print
// runs were minted together from as its number. An entry naming none of them
// is a product of one printing, and stands for itself.
//
// Nothing here takes an id apart. The tail an id ends in is the builder's to
// spell, and a loader that reads one stops folding the day the spelling
// changes.
func (card *DatastoreCard) productKey() string {
	if card.ExternalLinks.TcgPlayerID != 0 {
		return fmt.Sprint(card.ExternalLinks.TcgPlayerID)
	}
	if card.ExternalLinks.CardmarketID != 0 {
		return "cardmarket " + fmt.Sprint(card.ExternalLinks.CardmarketID)
	}
	if card.Number != "" {
		return "number " + card.Number
	}
	return card.ID
}

// readIdentifiers fills the card's links from its identifiers, which win.
func (card *DatastoreCard) readIdentifiers() {
	links := &card.ExternalLinks
	links.TcgPlayerID = matcher.LinkID(card.Identifiers, "tcgplayerProductId", links.TcgPlayerID)
	links.KonamiID = matcher.LinkID(card.Identifiers, "konamiId", links.KonamiID)
	links.CardmarketID = matcher.LinkID(card.Identifiers, "mcmId", links.CardmarketID)
}
