package mtgseattle

import (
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
	return b.Match(preprocess(product))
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
