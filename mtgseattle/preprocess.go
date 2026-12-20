package mtgseattle

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// resolve answers the uuid of the printing a product is, in its finish.
func resolve(b *matcher.Backend, product Product) (string, error) {
	if product.CustomGraded != nil {
		return "", matcher.ErrUnsupported
	}
	if product.TCGProductID != 0 {
		return b.MatchIDFinish(strconv.FormatInt(product.TCGProductID, 10), product.Finish)
	}
	cardID, err := b.Match(preprocess(product))
	if err == nil {
		return cardID, nil
	}
	return pictured(b, product, err)
}

var scryfallImage = regexp.MustCompile(`/scryfall/([0-9a-f-]{36})_`)

// pictured answers a product with no TCGplayer id, whose wording places no
// card, by the printing its photo shows, and the wording's error otherwise.
func pictured(b *matcher.Backend, product Product, err error) (string, error) {
	shown := scryfallImage.FindStringSubmatch(product.Image)
	if shown == nil {
		return "", err
	}
	cardID, shownErr := b.MatchIDFinish(shown[1], product.Finish)
	if shownErr != nil {
		return "", err
	}
	return cardID, nil
}

// preprocess reads a product carrying no identifier from its wording, "Jace,
// the Mind Sculptor (Foil)".
func preprocess(product Product) *matcher.InputCard {
	s := matcher.SplitVariants(product.CardName)
	variant := strings.Join(s[1:], " ")
	if product.Number != "" {
		variant = strings.TrimSpace(product.Number + " " + variant)
	}
	return &matcher.InputCard{
		Name:      s[0],
		Variation: variant,
		Edition:   product.SetName,
		Foil:      product.Finish == "foil",
	}
}
