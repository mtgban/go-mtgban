package cardgamecorner

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// listedCodeRe matches the collector code a One Piece name carries, ahead of
// the store's "(V.N)" index; some are written without the dash.
var listedCodeRe = regexp.MustCompile(`\(([A-Za-z]+[0-9]*-?[0-9]+[a-zA-Z]*)\)`)

// swappedImageIDs holds the image ids the store crossed between two products
// of one card: its ST02-001 Kid leaders, where the plain card's picture is
// named after the Super Pre-Release product and the stamped one after the
// plain product.
var swappedImageIDs = map[string]string{"691015": "691016", "691016": "691015"}

// foilImageIDs holds the Cardmarket ids of the One Piece products sold in foil
// alone whose TCGplayer product also has a non-foil: the store lists every One
// Piece card as Non Foil.
var foilImageIDs = map[string]bool{
	"700885": true, // Brook, OP02-040
	"700886": true, // Monkey.D.Luffy, OP02-041
	"792749": true, // Monkey.D.Luffy, P-043 V.2
	"852255": true, // DON!! Lim V.2
	"852264": true, // DON!! Nami V.2
	"852285": true, // DON!! Smoker V.2
	"852388": true, // Roronoa Zoro, OP06-118
}

// matchByProductImage answers a listing from the Cardmarket product id its
// image is named after: the id the datastore publishes, else the TCGplayer id
// the bridge links it to. The store numbers its versions the way Cardmarket
// does, which the datastore cannot derive. The answer is accepted only when
// the printing carries a collector number the listing itself states, since
// the store also reuses one image across products.
func (cgc *Cardgamecorner) matchByProductImage(card *storeCard, input *matcher.InputCard) (string, bool) {
	return cgc.matchImage(card, input, false)
}

// matchImage is matchByProductImage, which with unnumbered also takes a
// listing stating no number at all on its name.
func (cgc *Cardgamecorner) matchImage(card *storeCard, input *matcher.InputCard, unnumbered bool) (string, bool) {
	image := mcmImageIDRe.FindStringSubmatch(card.Extra)
	if image == nil {
		return "", false
	}

	b := cgc.backend
	imageID := image[1]
	if swapped, found := swappedImageIDs[imageID]; found {
		imageID = swapped
	}
	id := b.ConvertID(matcher.IDSpaceCardmarket, imageID)
	if id == "" {
		productID, err := strconv.Atoi(imageID)
		if err != nil {
			return "", false
		}
		tcgID, found := cgc.bridge[productID]
		if !found {
			return "", false
		}
		id = fmt.Sprint(tcgID)
	}

	var cardID string
	var err error
	if input.Finish != "" {
		cardID, err = b.MatchIDFinish(id, input.Finish)
	} else {
		cardID, err = b.MatchID(id, input.Foil || foilImageIDs[imageID])
	}
	if err != nil {
		return "", false
	}
	co, err := b.GetUUID(cardID)
	if err != nil || !cgc.statesNumber(card, co.Number) && !(unnumbered && namesUnnumbered(card, co.Name)) {
		return "", false
	}
	return cardID, true
}

// statesNumber reports whether the listing states the collector number a
// printing carries. A One Piece name states its code, which the store cuts
// short or gets wrong on a few, where the number field still holds the right
// card's; a Yu-Gi-Oh number field states the end of the code or its digits.
// A Yu-Gi-Oh or Pokemon listing with no number states the one its SKU ends in.
func (cgc *Cardgamecorner) statesNumber(card *storeCard, number string) bool {
	switch cgc.backend.Game {
	case matcher.GameOnePiece:
		// A DON!! printing has no number to state; its image is the only
		// witness it has
		if number == "" && strings.HasPrefix(strings.ToUpper(card.Name), "DON!!") {
			return true
		}
		code := listedCodeRe.FindStringSubmatch(card.Name)
		if code != nil && sameCode(number, code[1]) {
			return true
		}
		field := strings.TrimSpace(card.Number)
		if field == "" {
			return false
		}
		// A bare "057" is the part of "OP06-057" after the set
		return sameCode(number, field) || strings.HasSuffix(number, "-"+field)
	case matcher.GameYuGiOh:
		listed := strings.ToUpper(strings.TrimSpace(card.Number))
		if listed == "" {
			listed = skuDigits(card.SKU)
		}
		if listed == "" {
			return false
		}
		digits := trailingNumber(listed)
		if digits != "" && trailingNumber(number) == digits {
			return true
		}
		// The end of the code starts at a boundary: "1" is not the end of EN011
		head, found := strings.CutSuffix(strings.ToUpper(number), listed)
		return found && (head == "" || !isDigit(listed[0]) || !isDigit(head[len(head)-1]))
	case matcher.GamePokemon:
		listed := trailingNumber(card.Number)
		if card.Number == "" {
			listed = trailingNumber(skuDigits(card.SKU))
		}
		return listed != "" && trailingNumber(number) == listed
	}
	return false
}

// versionFieldRe matches a number field holding only the store's version tag.
var versionFieldRe = regexp.MustCompile(`^(?:V[0-9]+)?$`)

// namesUnnumbered reports whether a listing's name and number field state no
// collector number, only an optional version tag, leaving the card's name as
// what its image has to agree with. Pokemon takes digits in a SKU as a stated
// number, so it reaches here only for the listings whose number field is empty.
func namesUnnumbered(card *storeCard, name string) bool {
	if listedCodeRe.MatchString(card.Name) || !versionFieldRe.MatchString(strings.TrimSpace(card.Number)) {
		return false
	}
	listed, _, _ := strings.Cut(card.Name, " (")
	return matcher.Equals(listed, name)
}

// sameCode reports whether two collector codes are one, ignoring dashes.
func sameCode(a, b string) bool {
	return strings.EqualFold(strings.ReplaceAll(a, "-", ""), strings.ReplaceAll(b, "-", ""))
}

// trailingNumber returns the digits a collector number ends with, without
// their leading zeros: "SWSH144" and "BS 58" are 144 and 58, "058" is 58.
func trailingNumber(number string) string {
	i := len(number)
	for i > 0 && isDigit(number[i-1]) {
		i--
	}
	return strings.TrimLeft(number[i:], "0")
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}
