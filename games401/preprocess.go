package games401

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/mtgban/go-mtgban/internal/storepass"
	"github.com/mtgban/go-mtgban/matcher"
)

// promoLetters are the letters the catalog closes a promo's number with.
const promoLetters = "abcdefghijklmnopqrstuvwxyz"

// tcgTag is the Shopify tag carrying a product's TCGplayer id.
const tcgTag = "TCG_"

// conditionSuffixes are what a variant sku ends in past its collector number
// when the variant is not near mint.
var conditionSuffixes = []string{"DMG", "HP+", "HP", "MP", "SP", "NM-"}

// bracketed is a parenthesized group of a title, "(Rainbow Foil)" or "(MH3)".
var bracketed = regexp.MustCompile(`\(([^()]*)\)`)

// resolve names the printing a product is: by the TCGplayer id its tag
// carries, by the card record's id where the tag's does not land, and by its
// wording where neither does. A language copy is the English printing's,
// since TCGplayer sells it under the English product.
func (g *Games401) resolve(product storepass.Product) (string, error) {
	if notACard(product.DisplayName) {
		return "", matcher.ErrUnsupported
	}
	finish := magicFinish(product)
	code, number := magicPrinting(product)
	name := magicName(product.DisplayName)
	language := magicLanguage(product)

	// Wording is read only where no id is known: where one is and lands
	// elsewhere, wording would only file the price on a printing the id
	// disagrees with.
	var refused error
	for _, id := range tcgIDs(product) {
		cardID, err := g.backend.MatchIDFinish(id, finish)
		if err != nil {
			if !errors.Is(err, matcher.ErrCardUnknownID) {
				refused = fmt.Errorf("id %s: %w", id, err)
			}
			continue
		}
		if !g.idLands(cardID, product.DisplayName, name, code, number) {
			co, _ := g.backend.GetUUID(cardID)
			refused = fmt.Errorf("id %s names %s %s, not %s %s", id, co.SetCode, co.Number, code, number)
			continue
		}
		if language == "" {
			return cardID, nil
		}
		// A language copy the datastore does not carry is not one to report;
		// a foreign name it carries no printing for answers the English card.
		copyID, err := g.backend.MatchIDLanguage(cardID, language)
		if err == nil {
			copyCo, err := g.backend.GetUUID(copyID)
			if err == nil && strings.Contains(copyCo.Language, language) {
				return copyID, nil
			}
		}
		return "", fmt.Errorf("%w: no %s copy", matcher.ErrUnsupported, language)
	}
	if refused != nil {
		return "", refused
	}

	theCard := &matcher.InputCard{
		Name:      name,
		Edition:   code,
		Variation: number,
		Foil:      finish == matcher.FinishFoil,
		Language:  language,
	}
	if finish == matcher.FinishEtched {
		theCard.Variation = strings.TrimSpace(number + " Etched")
	}
	cardID, err := g.backend.Match(theCard)
	if err != nil {
		return "", err
	}
	co, err := g.backend.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(co.SetCode, code) || !numbersAgree(co.Number, number) {
		return "", fmt.Errorf("wording landed %s %s, not %s %s", co.SetCode, co.Number, code, number)
	}
	return cardID, nil
}

// idLands reports whether the printing an id names is the one a product's
// title and sku describe: it is the card the title names, under its own name
// or a flavor name, in the set the title ends on, and the sku's number names
// no other printing of it there. The store numbers some printings its own
// way, so a plain number alone that differs is no evidence.
func (g *Games401) idLands(cardID, display, name, code, number string) bool {
	co, err := g.backend.GetUUID(cardID)
	if err != nil {
		return false
	}
	named := storepass.NamesCard(g.backend, cardID, display, name) ||
		(co.FlavorName != "" && storepass.ContainsWords(display, co.FlavorName))
	if !named || !g.setAgrees(co.SetCode, code) {
		return false
	}
	// The sku drops the letter the catalog gives a promo, 164 for 164s. A
	// List number names its origin, EVG-33, and has to agree outright.
	if number == "" || numbersAgree(co.Number, number) || numbersAgree(strings.TrimRight(co.Number, promoLetters), number) {
		return true
	}
	if strings.Contains(number, "-") {
		return false
	}
	for _, card := range g.backend.MatchInSet(co.Name, co.SetCode) {
		if numbersAgree(card.Number, number) {
			return false
		}
	}
	return true
}

// setAgrees reports whether a printing's set is the one a title ends on, or
// that set's promos. A code the datastore does not know, such as RMH1 for its H1R, says nothing,
// unless it is the landed set's promo code: a promo pack or prerelease
// listing tagged with the plain card's id names PECL or PLCI over ECL or LCI.
func (g *Games401) setAgrees(landed, code string) bool {
	if code == "" || strings.EqualFold(landed, code) {
		return true
	}
	if strings.EqualFold(code, "P"+landed) {
		return false
	}
	// The reverse is a promo the title files under its set, "Intro Pack
	// (SOI)", which the id places in PSOI.
	if strings.EqualFold(landed, "P"+code) {
		return true
	}
	_, err := g.backend.GetSet(code)
	return err != nil
}

// numbersAgree compares collector numbers the way the store and the catalog
// both write them, leading zeros, case and the marks the catalog adds aside:
// 0341 is 341, 115★ is 115 and 267† is 267, but The List's SNC-51 is not 51.
// A double-faced token agrees with either of its numbers, 148//153 with 153.
func numbersAgree(catalog, store string) bool {
	want := canonicalNumber(store)
	for side := range strings.SplitSeq(catalog, "//") {
		if canonicalNumber(side) == want {
			return true
		}
	}
	return false
}

func canonicalNumber(number string) string {
	number = strings.Map(func(r rune) rune {
		if r == '-' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToUpper(r)
		}
		return -1
	}, number)
	parts := strings.Split(number, "-")
	for i, part := range parts {
		trimmed := strings.TrimLeft(part, "0")
		if trimmed == "" && part != "" {
			trimmed = "0"
		}
		parts[i] = trimmed
	}
	return strings.Join(parts, "-")
}

// magicLanguage is the language a product is printed in, empty for English:
// a retail row's own code, a title naming it in its wording or a bracket,
// "Japan Showcase - Japanese Language" or "(Japanese)", or the sku's
// suffix, MTGN-SEA_000-PLST-VIS-152_ITALIAN.
func magicLanguage(product storepass.Product) string {
	lang := product.ProductData.Lang
	if lang != "" && lang != "en" {
		tag, found := matcher.LanguageCode2LanguageTag[lang]
		if found {
			return tag
		}
		return lang
	}
	for _, group := range bracketed.FindAllStringSubmatch(product.DisplayName, -1) {
		tag := languageName(group[1])
		if tag != "" {
			return tag
		}
	}
	wording := bracketed.ReplaceAllString(product.DisplayName, "")
	segments := strings.Split(wording, " - ")
	for _, segment := range segments[1:] {
		segment = strings.TrimSpace(segment)
		switch {
		case storepass.ContainsWords(segment, "Japanese"):
			return "Japanese"
		case segment == "Phyrexian":
			return "Phyrexian"
		}
	}
	for _, variant := range product.RetailVariants {
		// The suffix closes the sku, MTGN-000-SLD-1112_JP, where an
		// underscore inside the sku's batch, SEA_000, is not one.
		idx := strings.LastIndex(variant.SKU, "_")
		if idx == -1 || strings.Contains(variant.SKU[idx:], "-") {
			continue
		}
		suffix := variant.SKU[idx+1:]
		for _, cond := range conditionSuffixes {
			trimmed, found := strings.CutSuffix(suffix, cond)
			if found {
				suffix = trimmed
				break
			}
		}
		tag, found := matcher.LanguageCode2LanguageTag[strings.ToLower(suffix)]
		if found && tag != "" {
			return tag
		}
		tag = languageName(suffix)
		if tag != "" {
			return tag
		}
	}
	return ""
}

// languageName is the language a word names in full, "Japanese" or
// "ITALIAN", and empty for English or any other word. Codes are not read,
// since a bracketed set code can spell one.
func languageName(word string) string {
	word = strings.TrimSpace(word)
	if word == "" {
		return ""
	}
	title := strings.ToUpper(word[:1]) + strings.ToLower(word[1:])
	code, found := matcher.LanguageTag2LanguageCode[title]
	if found && code != "en" {
		return title
	}
	return ""
}

// notACard reports a World Championship deck's biography, decklist or
// advertisement card, sold with the deck but never played.
func notACard(display string) bool {
	head := strings.TrimSpace(bracketed.ReplaceAllString(display, ""))
	for _, suffix := range []string{"Biography Card", "Decklist Card", "Advertisement Card"} {
		if strings.HasSuffix(head, suffix) {
			return true
		}
	}
	return false
}

// tcgIDs lists the TCGplayer ids a product carries, the tag first: the card
// record names the plain printing where the store sells another finish of it
// under a product of its own, such as a Secret Lair rainbow foil.
func tcgIDs(product storepass.Product) []string {
	var ids []string
	for _, tag := range product.Tags {
		id, found := strings.CutPrefix(tag, tcgTag)
		if found && id != "" {
			ids = append(ids, id)
		}
	}
	record := product.ProductData.TCGProductID
	if record != 0 {
		id := strconv.FormatInt(record, 10)
		if len(ids) == 0 || ids[0] != id {
			ids = append(ids, id)
		}
	}
	return ids
}

// magicFinish reads the finish a title brackets, "(Foil)", "(Etched)" or
// "(Rainbow Foil)", folded to the three the datastore sells; where it
// brackets none, the letter closing the sku's MTGN, MTGF or MTGE, and only
// then the feed's own finish, which can disagree with both.
func magicFinish(product storepass.Product) string {
	for _, group := range bracketed.FindAllStringSubmatch(product.DisplayName, -1) {
		words := strings.ToLower(group[1])
		switch {
		case strings.Contains(words, "etched"):
			return matcher.FinishEtched
		case strings.Contains(words, "non-foil"), strings.Contains(words, "nonfoil"):
			return matcher.FinishNonfoil
		case strings.Contains(words, "foil"):
			return matcher.FinishFoil
		}
	}
	for _, variant := range product.RetailVariants {
		marker, _, _ := strings.Cut(variant.SKU, "-")
		if !strings.HasPrefix(marker, "MTG") || len(marker) < 4 {
			continue
		}
		switch marker[len(marker)-1] {
		case 'F':
			return matcher.FinishFoil
		case 'E':
			return matcher.FinishEtched
		case 'N':
			return matcher.FinishNonfoil
		}
		break
	}
	switch strings.ToLower(product.SelectedFinish) {
	case "foil":
		return matcher.FinishFoil
	case "etched":
		return matcher.FinishEtched
	}
	return matcher.FinishNonfoil
}

// setTag is the set code a title ends on, "(MH3)" or "(PLST)".
var setTag = regexp.MustCompile(`\(([0-9A-Z]{2,6})\)$`)

// magicPrinting reads the set code a product's title ends on and the
// collector number its near mint sku carries: "(MH3)" and
// MTGF-FNR_009-MH3-177 are MH3 177, and The List writes the origin set into
// the number, MTGN-SEA_000-PLST-SNC-51. The sku's own set code is read only
// where the title ends on none, since it is the store's spelling: prerelease
// promos are PREFIN where the title says PFIN.
func magicPrinting(product storepass.Product) (string, string) {
	var code string
	match := setTag.FindStringSubmatch(strings.TrimSpace(product.DisplayName))
	if match != nil {
		code = match[1]
	}
	for _, variant := range product.RetailVariants {
		fields := strings.Split(variant.SKU, "-")
		if len(fields) < 4 || !strings.HasPrefix(fields[0], "MTG") {
			continue
		}
		number := strings.Join(fields[3:], "-")
		number, _, _ = strings.Cut(number, "_")
		for _, suffix := range conditionSuffixes {
			trimmed, found := strings.CutSuffix(number, suffix)
			if found {
				number = trimmed
				break
			}
		}
		if code == "" {
			code = fields[2]
		}
		return code, number
	}
	return code, ""
}

// magicName is the card name a title writes, up to its first dash or
// bracket: "Accursed Marauder - Retro Frame (Foil) (MH3)". The catalog's own
// name on a retail row carries the variant too, "Accursed Marauder (Retro
// Frame)", so it is not read.
func magicName(displayName string) string {
	name := displayName
	idx := strings.Index(name, " - ")
	if idx != -1 {
		name = name[:idx]
	}
	idx = strings.Index(name, " (")
	if idx != -1 {
		name = name[:idx]
	}
	return strings.TrimSpace(name)
}
