package cardgamecorner

import (
	"errors"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
)

// gameMatchers places a listing in the games where its wording alone leaves
// some unplaced, by what else the listing states: the card, the index of the
// variant read, and the matcher input its wording gave. A game named nowhere
// here is matched on its wording alone.
var gameMatchers = map[matcher.Game]func(cgc *Cardgamecorner, card *storeCard, index int, input *matcher.InputCard) (string, error){
	matcher.GameMagic:    matchMagic,
	matcher.GamePokemon:  matchPokemon,
	matcher.GameYuGiOh:   matchYuGiOh,
	matcher.GameOnePiece: matchOnePiece,
}

// matchWording answers a listing on its wording alone.
func matchWording(cgc *Cardgamecorner, _ *storeCard, _ int, input *matcher.InputCard) (string, error) {
	return cgc.backend.Match(input)
}

// matchOnePiece answers a listing from its product image before its
// wording.
func matchOnePiece(cgc *Cardgamecorner, card *storeCard, _ int, input *matcher.InputCard) (string, error) {
	cardID, found := cgc.matchByProductImage(card, input)
	if found {
		return cardID, nil
	}
	retry := *input
	cardID, err := cgc.backend.Match(input)
	if err != nil && !errors.Is(err, matcher.ErrUnsupported) {
		id, found := cgc.matchImage(card, &retry, true)
		if found {
			return id, nil
		}
	}
	return cardID, err
}

// matchPokemon answers from the product image what the wording cannot
// place, or places in another finish than the one listed. Only the store's
// own Promo shelf, whose SKU digits are its own index, takes an image on the
// card's name alone.
func matchPokemon(cgc *Cardgamecorner, card *storeCard, _ int, input *matcher.InputCard) (string, error) {
	// A later version of a number is a promo or an oversized copy of the
	// card the wording names, and only its image says which, unless
	// skuPrintings does
	_, pinned := skuPrintings[matcher.GamePokemon][card.SKU]
	if !pinned && laterVersionRe.MatchString(card.SKU) {
		id, found := cgc.matchByProductImage(card, input)
		if found && cgc.keepsFinish(id, input.Finish) {
			return id, nil
		}
	}
	retry := *input
	cardID, err := cgc.backend.Match(input)
	// An "(Energy Reverse)" is a product of its own, where the plain card
	// the wording names is not sold in the finish listed
	if err == nil && !pinned && !cgc.keepsFinish(cardID, retry.Finish) {
		id, found := cgc.matchByProductImage(card, &retry)
		if found && cgc.keepsFinish(id, retry.Finish) {
			return id, nil
		}
	}
	if err != nil && !errors.Is(err, matcher.ErrUnsupported) {
		id, found := cgc.matchImage(card, &retry, card.Edition == "Pokémon Promo")
		if found {
			return id, nil
		}
	}
	return cardID, err
}

// keepsFinish reports whether a printing has the finish a listing asks for,
// which one asking for none always does.
func (cgc *Cardgamecorner) keepsFinish(id, finish string) bool {
	co, err := cgc.backend.GetUUID(id)
	return err == nil && (finish == "" || co.Finish == matcher.FinishSlug(finish))
}

// matchYuGiOh answers a listing on its wording, then looks for the version
// the product image names: it refines the answer to a printing of the same
// set and rarity, the alt art or colour the store copied from Cardmarket,
// and places what the wording refuses. A refusal the image cannot place is
// retried on the image directory's card name, then on the code its SKU opens
// with where the shelf names no set. The image of a European copy
// on an old shelf names the North American print, so it only places what
// the wording refuses. A listing whose number field is wrong, as it is on a
// few, is retried with the SKU's number while the SKU still ends in the
// card's own.
func matchYuGiOh(cgc *Cardgamecorner, card *storeCard, index int, input *matcher.InputCard) (string, error) {
	retry := *input
	cardID, err := cgc.backend.Match(input)
	if errors.Is(err, matcher.ErrCardWrongVariant) {
		id, found := matchBySKUNumber(cgc.backend, card, index)
		if found {
			return id, nil
		}
	}
	europeanCopy := oldShelfRe.MatchString(card.Edition) && card.Variants[index].Language == "EN"
	if err == nil && !europeanCopy {
		id, found := cgc.matchYuGiOhImage(card, index, &retry)
		if found && cgc.sameSetAndRarity(id, cardID) {
			return id, nil
		}
	}
	if err != nil && !errors.Is(err, matcher.ErrUnsupported) {
		id, found := cgc.matchYuGiOhImage(card, index, &retry)
		if found {
			return id, nil
		}
		id, found = cgc.matchYuGiOhSlug(card, index, retry)
		if found {
			return id, nil
		}
		id, found = matchByShelfCode(cgc.backend, card, index, retry)
		if found {
			return id, nil
		}
	}
	return cardID, err
}

// matchYuGiOhSlug retries a refused listing with the card its image directory
// names, for the few whose English name is another real card's. It answers
// only where the listing states the printing's number, its print run, and
// the printing sits in the set the SKU opens with.
func (cgc *Cardgamecorner) matchYuGiOhSlug(card *storeCard, index int, input matcher.InputCard) (string, bool) {
	name := slugName(cgc.backend, card.Extra)
	listed, _, _ := strings.Cut(input.Name, " (")
	if name == "" || matcher.Equals(name, listed) {
		return "", false
	}
	input.Name = name
	id, err := cgc.backend.Match(&input)
	if err != nil {
		return "", false
	}
	co, err := cgc.backend.GetUUID(id)
	if err != nil || !cgc.statesNumber(card, co.Number) {
		return "", false
	}
	if len(card.SKU) < len(co.SetCode) || !matcher.Equals(card.SKU[:len(co.SetCode)], co.SetCode) {
		return "", false
	}
	return id, sameYuGiOhRun(card, index, co)
}

// sameYuGiOhRun reports whether a printing is in the print run the variant
// lists.
func sameYuGiOhRun(card *storeCard, index int, co *matcher.CardObject) bool {
	return (card.Variants[index].Print == "First Edition") == (co.Finish == "1stedition")
}

// sameSetAndRarity reports whether two printings sit in one set with one
// rarity.
func (cgc *Cardgamecorner) sameSetAndRarity(a, b string) bool {
	first, err := cgc.backend.GetUUID(a)
	if err != nil {
		return false
	}
	second, err := cgc.backend.GetUUID(b)
	return err == nil && first.SetCode == second.SetCode && first.Rarity == second.Rarity
}

// matchYuGiOhImage answers from the product image, accepting the printing
// only when it is the card the listing names, in the print run it lists. The
// store's version tail is not part of the name.
func (cgc *Cardgamecorner) matchYuGiOhImage(card *storeCard, index int, input *matcher.InputCard) (string, bool) {
	name, _, _ := strings.Cut(input.Name, " (")
	id, found := cgc.matchByProductImage(card, input)
	if !found {
		return "", false
	}
	co, err := cgc.backend.GetUUID(id)
	if err != nil || !matcher.Equals(co.Name, name) {
		return "", false
	}
	return id, sameYuGiOhRun(card, index, co)
}

// matchMagic retries what the wording cannot place with the number the
// listing states. The basic lands carry nothing but the store's own version
// tag, so they are retried with the number their SKU spells, then the one
// their image names, and the ones neither places are unsupported.
func matchMagic(cgc *Cardgamecorner, card *storeCard, _ int, input *matcher.InputCard) (string, error) {
	retry := *input
	cardID, err := cgc.backend.Match(input)
	if err == nil || errors.Is(err, matcher.ErrUnsupported) {
		return cardID, err
	}
	if magic.IsBasicLand(card.Name) {
		id, found := matchBasicByImage(cgc.backend, card, retry)
		if !found {
			return "", matcher.ErrUnsupported
		}
		return id, nil
	}
	id, found := matchByListedNumber(cgc.backend, card, retry)
	if found {
		return id, nil
	}
	return cardID, err
}
