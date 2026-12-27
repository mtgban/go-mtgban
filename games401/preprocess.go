package games401

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/mtgban/go-mtgban/internal/storepass"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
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

// resolve names the printing a product is, the way its game's titles read.
func (g *Games401) resolve(product product) (string, error) {
	if g.backend.Game == matcher.GameMagic {
		return g.resolveMagic(product)
	}
	return g.resolveTCGTitle(product)
}

// resolveMagic names a Magic printing: by the TCGplayer id its tag carries,
// by the card record's id where the tag's does not land, and by its wording
// where neither does. A language copy is the English printing's, since
// TCGplayer sells it under the English product.
func (g *Games401) resolveMagic(product product) (string, error) {
	if notACard(product) {
		return "", matcher.ErrUnsupported
	}
	finish := magicFinish(product)
	code, sku, number := magicPrinting(product)
	name := magicName(product.DisplayName)
	language := magicLanguage(product)
	if unprinted[product.ID] || g.neverPrinted(name, code) {
		return "", matcher.ErrUnsupported
	}

	// Wording is read only where no id is known: where one is and lands
	// elsewhere, wording would only file the price on a printing the id
	// disagrees with.
	_, pinned := storefrontIDs[product.ID]
	var refused error
	for _, id := range tcgIDs(product) {
		cardID, err := g.backend.MatchIDFinish(id, finish)
		if err != nil {
			if !errors.Is(err, matcher.ErrCardUnknownID) {
				refused = fmt.Errorf("id %s: %w", id, err)
			}
			continue
		}
		if !pinned {
			err = g.idLands(cardID, product.DisplayName, name, code, sku, number)
		}
		if err != nil {
			listed, found := g.listReprint(name, code, number, finish)
			if !found {
				refused = fmt.Errorf("id %s %w", id, err)
				continue
			}
			cardID = listed
		}
		// The id can name the copy itself, whose language the datastore
		// spells in full: "Portuguese (Brazil)", "Chinese Simplified".
		co, _ := g.backend.GetUUID(cardID)
		if language == "" || strings.Contains(co.Language, language) {
			return cardID, nil
		}
		// A language copy the datastore does not carry is not one to report;
		// a foreign name it carries no printing for answers the English card.
		copyID, err := g.backend.MatchIDLanguage(cardID, language)
		if err != nil {
			copyID, err = g.lettered(co, language, finish)
		}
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
	// numbersAgree refuses wherever wording lands without the sku's number,
	// as on a hand-written slab title: "Island (A) - Summer Magic - PSA".
	if number == "" {
		cardID, placed := g.magicOneOff(product)
		if placed {
			return cardID, nil
		}
		return "", errors.New("no sku number to place the title by")
	}

	// A List number the set holds no printing at would alias every basic.
	if strings.Contains(number, "-") {
		held := g.backend.MatchInSet(name, code)
		agreeing := slices.ContainsFunc(held, func(card matcher.Card) bool {
			return numbersAgree(card.Number, number)
		})
		if len(held) > 0 && !agreeing {
			return "", fmt.Errorf("%s has no %s %s", code, name, number)
		}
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
	// The sku drops a promo's letter here too: PBIG 3p is MTGN-115-PBIG-003.
	if !g.copyOfSet(co, code, language) ||
		!numbersAgree(co.Number, number) && !numbersAgree(strings.TrimRight(co.Number, promoLetters), number) {
		return "", fmt.Errorf("wording landed %s %s, not %s %s", co.SetCode, co.Number, code, number)
	}
	return cardID, nil
}

// unprintedPromoSets are the promo sets whose stamped double-faced cards the
// store lists although Scryfall deleted them as never printed.
var unprintedPromoSets = []string{"PLCI", "PECL"}

// unprinted are the store's listings of printings that were never made.
var unprinted = map[int64]bool{
	// Teferi, Master of Time (#275, #276, #277) - Promo Pack (PM21), plain and
	// foil: the promo pack holds number 75 alone.
	6633840509115: true,
	6633840935099: true,
	6633840312507: true,
	6633843884219: true,
	6633843392699: true,
	6633841950907: true,
	// Akki Coalflinger - EVG Reprint (PLST): The List holds DD1-33 alone.
	7359059558587: true,
	// Iroh, Firebending Instructor (TLE), nonfoil: number 240 is foil only.
	8237399539899: true,
}

// neverPrinted reports a double-faced card of one of those sets the datastore
// holds no printing of: a new set's missing promo is still refused loudly.
func (g *Games401) neverPrinted(name, code string) bool {
	return strings.Contains(name, " // ") && slices.Contains(unprintedPromoSets, code) &&
		len(g.backend.MatchInSet(name, code)) == 0
}

// listReprint is the List printing a sku names by its origin, PLST DMR-24,
// where the tag names another origin's: the title spells it out too, "DMR
// Reprint (PLST)".
func (g *Games401) listReprint(name, code, number, finish string) (string, bool) {
	if !strings.Contains(number, "-") {
		return "", false
	}
	for _, card := range g.backend.MatchInSet(name, code) {
		if numbersAgree(card.Number, number) {
			cardID, err := g.backend.MatchIDFinish(card.UUID, finish)
			return cardID, err == nil
		}
	}
	return "", false
}

// copyOfSet reports whether a printing is in the set a title names, or in
// that set's copy in the language the title names, Legends Italian's LEGITA
// for an Italian (LEG).
func (g *Games401) copyOfSet(co *matcher.CardObject, code, language string) bool {
	if strings.EqualFold(co.SetCode, code) {
		return true
	}
	if language == "" || !strings.Contains(co.Language, language) {
		return false
	}
	set, err := g.backend.GetSet(co.SetCode)
	return err == nil && strings.EqualFold(set.ParentCode, code)
}

// lettered is the one copy of a printing in a language that the datastore
// files as a card of its own, its number lettered, The List's M19-185j for
// M19-185, and that no foreign name on the English card leads to.
func (g *Games401) lettered(co *matcher.CardObject, language, finish string) (string, error) {
	var found []string
	for _, card := range g.backend.MatchInSet(co.Name, co.SetCode) {
		base := strings.TrimRight(card.Number, promoLetters)
		if card.Number != base && base == co.Number && strings.Contains(card.Language, language) {
			found = append(found, card.UUID)
		}
	}
	if len(found) != 1 {
		return "", matcher.ErrCardUnknownID
	}
	return g.backend.MatchIDFinish(found[0], finish)
}

// idLands reports, as an error naming the check that failed, where the
// printing an id names is not the one a product's title and sku describe: it
// is the card the title names, under its own name, a flavor or printed name,
// or as a token or both faces of a token sheet in either order, in the set
// the title ends on, the sku names or a face of the sheet is in, and the
// sku's number names no other printing of it there. The store numbers some
// printings its own way, so a plain number alone that differs is no evidence.
func (g *Games401) idLands(cardID, display, name, code, sku, number string) error {
	co, err := g.backend.GetUUID(cardID)
	if err != nil {
		return err
	}
	named := storepass.NamesCard(g.backend, cardID, display, name) ||
		slices.ContainsFunc([]string{co.FlavorName, co.PrintedName, co.FacePrintedName}, func(alias string) bool {
			return alias != "" && storepass.ContainsWords(display, alias)
		}) ||
		namesToken(co.Name, name) ||
		magic.TokenPairAgrees(g.backend, cardID, display)
	if !named {
		return fmt.Errorf("names %q (%s %s), not the card the title names", co.Name, co.SetCode, co.Number)
	}
	// The catalog files a Game Day promo in DCI, the store under the
	// expansion it was given out with, Memnite (SOM).
	gameDay := co.HasPromoType(magic.PromoTypeGameDay) && strings.Contains(display, "Game Day")
	// A Launch Party or Release Event promo is filed in the expansion, its
	// title and TCGplayer group naming the promo set, "(P2X2)" for 2X2.
	// A sibling in P<set> stays refused: its sku writes the sibling's number.
	eventPromo := strings.EqualFold(code, "P"+co.SetCode) &&
		(co.HasPromoType(magic.PromoTypeRelease) || co.HasPromoType(magic.PromoTypeBuyABox))
	// A sheet pairing two sets' tokens is filed under one of them: "(TFIC)"
	// for a Commander token backed by its expansion's, which lands TFIN.
	sets := []string{co.SetCode}
	for _, part := range []string{"tokenPairPartA", "tokenPairPartB"} {
		face, err := g.backend.GetUUID(co.Identifiers[part])
		if err == nil {
			sets = append(sets, face.SetCode)
		}
	}
	agrees := slices.ContainsFunc(sets, func(set string) bool {
		return g.setAgrees(set, code, sku)
	})
	if !gameDay && !eventPromo && !agrees {
		return fmt.Errorf("names %s %s, not the title's set %s", co.SetCode, co.Number, code)
	}
	// The sku drops the letter the catalog gives a promo, 164 for 164s. A
	// List number names its origin, EVG-33, and has to agree outright.
	if number == "" || numbersAgree(co.Number, number) || numbersAgree(strings.TrimRight(co.Number, promoLetters), number) {
		return nil
	}
	if strings.Contains(number, "-") {
		return fmt.Errorf("names %s %s, not the sku's number %s", co.SetCode, co.Number, number)
	}
	for _, card := range g.backend.MatchInSet(co.Name, co.SetCode) {
		if numbersAgree(card.Number, number) {
			return fmt.Errorf("names %s %s, where the sku's number %s is %s", co.SetCode, co.Number, number, card.Number)
		}
	}
	return nil
}

// namesToken reports whether every token a title names, "Dog Token // Cat
// Token", is a face of the card, "Dog // Cat", which the catalog spells
// without the word.
func namesToken(cardName, title string) bool {
	faces := strings.Split(cardName, " // ")
	for side := range strings.SplitSeq(title, " // ") {
		token, found := strings.CutSuffix(side, " Token")
		if !found {
			return false
		}
		if !slices.ContainsFunc(faces, func(face string) bool { return matcher.Equals(face, token) }) {
			return false
		}
	}
	return true
}

// setAgrees reports whether a printing's set is the one a title ends on, or
// that set's promos. A code the datastore does not know, such as RMH1 for its H1R, says nothing,
// unless it is the landed set's promo code: a promo pack or prerelease
// listing tagged with the plain card's id names PECL or PLCI over ECL or LCI.
// A sku naming the landed set agrees where the title names another.
func (g *Games401) setAgrees(landed, code, sku string) bool {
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
	// "Calamity Bearer - Resale Promo (Foil) (KLD)" is MTGF-F086-PKHM-125.
	if strings.EqualFold(landed, sku) {
		return true
	}
	_, err := g.backend.GetSet(code)
	return err != nil
}

// numbersAgree compares collector numbers the way the store and the catalog
// both write them, leading zeros, case and the marks the catalog adds aside:
// 0341 is 341, 115★ is 115, 267† is 267 and 681Φ is 681, but The List's
// SNC-51 is not 51.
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
		// Φ marks a Step-and-Compleat foil; the sku spells it as a suffix.
		if r == 'Φ' {
			return -1
		}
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
// a title naming it in a bracket or any word past the card's name,
// "(Japanese)" or "M20 Reprint Spanish", or the sku's suffix,
// MTGN-SEA_000-PLST-VIS-152_ITALIAN.
func magicLanguage(product product) string {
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
		// Phyrexian also names Secret Lair drops and showcase frames,
		// "Phyrexian Faves", so only a segment of its own reads as one.
		if segment == "Phyrexian" {
			return "Phyrexian"
		}
		words := strings.FieldsFunc(segment, func(r rune) bool { return !unicode.IsLetter(r) })
		for _, word := range words {
			tag := languageName(word)
			if tag != "" && tag != "Phyrexian" {
				return tag
			}
		}
	}
	for _, variant := range product.Variants {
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
	// "Chinese" names either script the datastore spells out.
	for tag := range matcher.LanguageTag2LanguageCode {
		if strings.HasPrefix(tag, title+" ") {
			return title
		}
	}
	return ""
}

// notACard reports a World Championship deck's biography, decklist or
// advertisement card, sold with the deck but never played, an Ultra Pro
// accessory puzzle piece, which no Magic datastore carries, or an art card,
// which the Magic loader does not load. So are a bulk lot, a graded slab, a
// theme card and a misprint listed as an error card or a misstamp.
func notACard(product product) bool {
	display := product.DisplayName
	if strings.Contains(display, "(Ultra Pro Puzzle Quest)") ||
		strings.Contains(display, "Art Series") || strings.Contains(display, "Art Card") ||
		strings.Contains(display, "Error Card") || strings.HasSuffix(display, "- Misstamp") {
		return true
	}
	for _, tag := range product.Tags {
		if tag == "BulkCards" || tag == "Card Type_Theme Card" || strings.HasPrefix(tag, "Cert Number_") {
			return true
		}
	}
	// The store's graded slabs are filed under its Collector's Corner.
	if slices.Contains(product.Tags, "Collector's Corner") && slabWording.MatchString(display) {
		return true
	}
	head := strings.TrimSpace(bracketed.ReplaceAllString(display, ""))
	for _, suffix := range []string{"Biography Card", "Decklist Card", "Advertisement Card"} {
		if strings.HasSuffix(head, suffix) {
			return true
		}
	}
	return false
}

// resolveTCGTitle names a printing of a game whose titles read the way
// TCGplayer writes them, "Name - Number - Rarity", with the finish in a
// bracket or a closing segment: "Agatha - 129/198 - Uncommon - Reverse Holo",
// "99 Puppies - 24/204 - Uncommon (Foil)", "Abaddon - JUSH-EN040 - Starlight
// Rare - 1st Edition". These titles name no set, so only an id places one:
// a row whose ids the datastore does not know is refused.
func (g *Games401) resolveTCGTitle(product product) (string, error) {
	// A misprint the store lists beside its card shares the card's id, and
	// is skipped unless that printing is the misprint itself.
	_, pinned := storefrontIDs[product.ID]
	if strings.Contains(product.DisplayName, "Misprint") && !pinned && !g.tagsMisprint(product) {
		return "", matcher.ErrUnsupported
	}
	language := titleLanguage(product.DisplayName)
	ids := tcgIDs(product)
	if len(ids) == 0 {
		grade, oneOff := g.oneOffGrade(product)
		if oneOff {
			return g.resolveOneOff(product, grade)
		}
		// A printing the datastore holds with no id of its own stays loud.
		if g.holdsTitleNumber(product.DisplayName) {
			return "", errors.New("no TCGplayer id, and the datastore holds the printing without one")
		}
		return "", fmt.Errorf("%w: no TCGplayer id", matcher.ErrUnsupported)
	}
	var refused error
	for _, id := range ids {
		cardID, err := g.matchTitleFinish(id, product)
		if err != nil {
			if !errors.Is(err, matcher.ErrCardUnknownID) {
				refused = fmt.Errorf("id %s: %w", id, err)
			}
			continue
		}
		if pinned {
			return cardID, nil
		}
		co, err := g.backend.GetUUID(cardID)
		if err != nil {
			return "", err
		}
		if !g.titleNamesCard(cardID, product.DisplayName) && !g.respelledAs(co, product.DisplayName) {
			refused = fmt.Errorf("id %s names %q", id, co.Name)
			// Lorcana's puzzle inserts are no cards, however the store words them.
			if strings.Contains(co.Name, "Puzzle Insert") {
				refused = fmt.Errorf("%w: %w", matcher.ErrUnsupported, refused)
			}
			continue
		}
		if !g.titleNumberLands(co, product.DisplayName) {
			refused = fmt.Errorf("id %s names %s %s", id, co.SetCode, co.Number)
			if g.namesUnheldNumber(co, product.DisplayName) {
				refused = fmt.Errorf("%w: %w", matcher.ErrUnsupported, refused)
			}
			continue
		}
		// One Piece titles name a label only in part, "Signature" for
		// Gold-Stamped Signature, so only Pokemon's are read this way.
		if g.backend.Game == matcher.GamePokemon && g.titleNamesSibling(co, product.DisplayName) {
			refused = fmt.Errorf("id %s names %s, not the printing the title labels", id, co)
			continue
		}
		if g.backend.Game == matcher.GamePokemon && namesUnwornRank(co, product.DisplayName) {
			refused = fmt.Errorf("id %s names %s, without the rank the title brackets", id, co)
			continue
		}
		if language == "" {
			return cardID, nil
		}
		return g.languageCopy(cardID, language)
	}
	if refused != nil {
		return "", refused
	}
	// A foreign copy is not one to report, unless the datastore holds the
	// printing by another id.
	if language != "" && !g.holdsTitleNumber(product.DisplayName) {
		return "", fmt.Errorf("%w: no %s copy", matcher.ErrUnsupported, language)
	}
	return "", errors.New("no TCGplayer id the datastore knows")
}

// tagsMisprint reports whether a product's id lands a printing the datastore
// files as a misprint, Yu-Gi-Oh's Unlimited Misprint.
func (g *Games401) tagsMisprint(product product) bool {
	for _, id := range tcgIDs(product) {
		cardID, err := g.matchTitleFinish(id, product)
		if err != nil {
			continue
		}
		co, err := g.backend.GetUUID(cardID)
		if err == nil && slices.ContainsFunc(co.PromoTypes, func(promoType string) bool {
			return strings.Contains(promoType, "misprint")
		}) {
			return true
		}
	}
	return false
}

// slabWording marks a title graded by a company, whose copy is no raw card.
var slabWording = regexp.MustCompile(`\b(PSA|BGS|CGC|TAG|Graded|GEM MT)\b`)

// titleNumber is the collector number a title writes before the set size,
// "189*" of "189*/166".
var titleNumber = regexp.MustCompile(`\b(\w+\*?)/\d+\b`)

// oneOffGrade reads the grade of a copy the store lists on its own: a single
// "Default Title" variant under a 999 sku, the grade the title's last word,
// "Akali - Rogue Assassin (Signature) - 189*/166 - Showcase - SP". Only
// Magic, Riftbound and Yu-Gi-Oh! list such copies. The word is the title's
// last, whether or not it is a grade.
func (g *Games401) oneOffGrade(product product) (string, bool) {
	switch g.backend.Game {
	case matcher.GameMagic, matcher.GameRiftbound, matcher.GameYuGiOh:
	default:
		return "", false
	}
	if len(product.Variants) != 1 || product.Variants[0].Title != "Default Title" ||
		!strings.Contains(product.Variants[0].SKU, "-999-") || slabWording.MatchString(product.DisplayName) {
		return "", false
	}
	words := strings.Fields(product.DisplayName)
	if len(words) == 0 {
		return "", false
	}
	// "Howling Mine - Limited Edition Alpha -HP-" glues a dash to the grade.
	return strings.TrimLeft(words[len(words)-1], "-"), true
}

// magicOneOff places a one-off Magic copy, whose sku writes no number, only
// where its title is exactly "Name - Set - Grade": "Plateau - Unlimited
// Edition - SP". A longer title names a variant, a serial or a misprint the
// name and set cannot tell apart, and a language copy is left alone too.
func (g *Games401) magicOneOff(product product) (string, bool) {
	grade, oneOff := g.oneOffGrade(product)
	_, err := games401Condition(grade)
	if !oneOff || err != nil || magicLanguage(product) != "" {
		return "", false
	}
	display := strings.TrimRight(strings.TrimSuffix(product.DisplayName, grade), " -")
	segments := strings.Split(display, " - ")
	if len(segments) != 2 {
		return "", false
	}
	// A bracket other than the finish names a variant of the card.
	name := magicName(segments[0])
	if strings.TrimSuffix(segments[0], " (Foil)") != name {
		return "", false
	}
	set, err := g.backend.GetSetByName(segments[1])
	if err != nil {
		return "", false
	}
	foil := magicFinish(product) == matcher.FinishFoil
	cardID, err := g.backend.Match(&matcher.InputCard{
		Name:    name,
		Edition: set.Code,
		Foil:    foil,
	})
	if err != nil {
		return "", false
	}
	co, err := g.backend.GetUUID(cardID)
	if err != nil || co.SetCode != set.Code || co.Foil != foil {
		return "", false
	}
	// Name and set decide only where the set prints the card once.
	for _, otherID := range g.backend.GetUUIDsInSet(set.Code) {
		other, err := g.backend.GetUUID(otherID)
		if err == nil && other.Name == co.Name && other.Number != co.Number {
			return "", false
		}
	}
	return cardID, true
}

// resolveOneOff places a one-off copy by its name and number, and refuses a
// printing whose number is not the title's: the wording alone lands a card's
// only signed copy whatever number the title gives.
func (g *Games401) resolveOneOff(product product, grade string) (string, error) {
	_, err := games401Condition(grade)
	if err != nil {
		// A title with no collector number is no card, a bundle or an envelope.
		if !titleNumber.MatchString(product.DisplayName) {
			return "", matcher.ErrUnsupported
		}
		return "", fmt.Errorf("one-off copy closes on %q, no grade the store maps", grade)
	}
	display := strings.TrimSpace(strings.TrimSuffix(product.DisplayName, grade))
	segments := strings.Split(strings.TrimSuffix(display, " -"), " - ")
	name, rest := segments[0], segments[1:]
	// Riftbound's "Akali - Rogue Assassin" is the card "Akali, Rogue Assassin".
	if g.backend.Game == matcher.GameRiftbound && !strings.Contains(name, ",") && len(rest) > 1 {
		name += ", " + rest[0]
		rest = rest[1:]
	}
	// The number places the printing; a title without one names its set.
	written := titleNumber.FindStringSubmatch(display)
	parts := matcher.SplitVariants(name)
	variation := strings.Join(append(parts[1:], rest...), " ")
	if written != nil {
		variation = strings.Join(append(parts[1:], written[1]), " ")
	}
	// A segment naming a set, "Unleashed", reaches its signed copies.
	edition := ""
	for _, segment := range rest {
		set, err := g.backend.GetSetByName(segment)
		if err == nil {
			edition = set.Name
			break
		}
	}
	cardID, err := g.backend.Match(&matcher.InputCard{
		Name:      parts[0],
		Edition:   edition,
		Variation: variation,
		Foil:      product.Finish == matcher.FinishFoil,
	})
	if err != nil {
		return "", err
	}
	co, err := g.backend.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	if written != nil && (!numbersAgree(co.Number, written[1]) ||
		strings.HasSuffix(co.Number, "*") != strings.HasSuffix(written[1], "*")) {
		return "", fmt.Errorf("wording landed %s %s, not the title's %s", co.SetCode, co.Number, written[1])
	}
	if written == nil && !slices.Contains(bracketGroups(display), co.SetCode) {
		return "", fmt.Errorf("wording landed %s %s, in no set the title brackets", co.SetCode, co.Number)
	}
	return cardID, nil
}

// titlePrintings lists the printings of the card a title names, by its name
// before the first dash and outside its brackets.
func (g *Games401) titlePrintings(display string) []string {
	head, _, _ := strings.Cut(display, " - ")
	ids, err := g.backend.SearchEquals(strings.TrimSpace(bracketed.ReplaceAllString(head, "")))
	if err != nil {
		return nil
	}
	return ids
}

// holdsTitleNumber reports whether the datastore holds a printing of the card
// a title names at a promo number the title writes (one with letters, "DL1-E002"
// or "DP54", not a "8/102" every reprint shares), with no TCGplayer product of
// its own: the row is that printing, which wants an id rather than a skip.
// A plain number is not read, so a different finish of a printing without an
// id ("8/102") skips quietly.
func (g *Games401) holdsTitleNumber(display string) bool {
	ids := g.titlePrintings(display)
	for _, written := range titleNumbers(display) {
		if !strings.ContainsFunc(written, unicode.IsLetter) {
			continue
		}
		for _, id := range ids {
			co, err := g.backend.GetUUID(id)
			if err == nil && co.Identifiers["tcgplayerProductId"] == "" && numbersAgree(co.Number, written) {
				return true
			}
		}
	}
	return false
}

// languageCopy is the printing of a card in another language than English,
// and unsupported where the datastore carries none: a foreign name it
// carries no printing for answers with the English card.
func (g *Games401) languageCopy(cardID, language string) (string, error) {
	copyID, err := g.backend.MatchIDLanguage(cardID, language)
	if err == nil {
		co, err := g.backend.GetUUID(copyID)
		if err == nil && strings.Contains(co.Language, language) {
			return copyID, nil
		}
	}
	return "", fmt.Errorf("%w: no %s copy", matcher.ErrUnsupported, language)
}

// titleLanguage is the language a title brackets in full, "(Chinese)", and
// empty for English.
func titleLanguage(display string) string {
	for _, group := range bracketed.FindAllStringSubmatch(display, -1) {
		tag := languageName(group[1])
		if tag != "" {
			return tag
		}
	}
	return ""
}

// matchTitleFinish lands an id on the finish the title names, then on the
// others titleFinishes lists. Where none is one the printing is sold in, it
// lands where the id does if that printing is sold in one finish alone, and
// no printing at its number is sold in a print run the title names: the
// feed calls a holo-only promo Normal, and a Yu-Gi-Oh title and the feed
// can name different editions of a card printed in one. A title naming a
// foil treatment lands that way only on a foil, so a cold foil or a reverse
// holo is never priced as a plain-only printing.
func (g *Games401) matchTitleFinish(id string, product product) (string, error) {
	finishes, held := titleFinishes(product.DisplayName, product.Finish)
	// A finish the game does not name at all, Normal for Yu-Gi-Oh, is
	// skipped rather than reported.
	var err error
	for _, finish := range finishes {
		cardID, finishErr := g.backend.MatchIDFinish(id, finish)
		switch {
		case finishErr == nil:
			return cardID, nil
		case errors.Is(finishErr, matcher.ErrCardUnknownID):
			return "", finishErr
		case errors.Is(finishErr, matcher.ErrCardUnnamedFinish):
			if err == nil {
				err = finishErr
			}
		default:
			err = finishErr
		}
	}
	if err != nil && !errors.Is(err, matcher.ErrCardWrongFinish) && !errors.Is(err, matcher.ErrCardUnnamedFinish) {
		return "", err
	}
	// A product sold in Normal and Holofoil alone has one holo, the reverse
	// holo a title names: POP Series' shattered holos, the numbered Scarlet
	// & Violet basic energies.
	if held && errors.Is(err, matcher.ErrCardWrongFinish) && slices.Contains(finishes, "Reverse Holofoil") {
		holoID, holoErr := g.backend.MatchIDFinish(id, "Holofoil")
		_, normalErr := g.backend.MatchIDFinish(id, "Normal")
		if holoErr == nil && normalErr == nil {
			return holoID, nil
		}
	}
	// A treatment the game names no finish for is one the datastore does not
	// sell.
	if held && errors.Is(err, matcher.ErrCardUnnamedFinish) {
		err = fmt.Errorf("%w: %w", matcher.ErrUnsupported, err)
	}
	cardID, idErr := g.backend.MatchID(id)
	if idErr != nil {
		return "", idErr
	}
	co, idErr := g.backend.GetUUID(cardID)
	if idErr != nil {
		return "", idErr
	}
	if len(finishes) > 0 && (!soldOnce(co) || g.runSoldAtNumber(co, finishes)) {
		return "", err
	}
	if held && !matcher.IsFoilFinish(co.Finish) {
		return "", err
	}
	return cardID, nil
}

// runSoldAtNumber reports whether a printing at the same set and number is
// sold in a print run one of the finishes names: 401 tags an Unlimited MFC-105
// with the 1st Edition Artwork's id, sold in 1st Edition alone, where the
// reprint art sells Unlimited.
func (g *Games401) runSoldAtNumber(co *matcher.CardObject, finishes []string) bool {
	runs := map[string]bool{}
	for _, finish := range finishes {
		slug := matcher.FinishSlug(finish)
		named, found := matcher.FinishOf(slug)
		if found && named.Run != "" {
			runs[slug] = true
		}
	}
	if len(runs) == 0 {
		return false
	}
	for _, card := range g.backend.MatchInSetNumber(co.Name, co.SetCode, co.Number) {
		for _, uuid := range card.FoilUUIDs {
			sibling, err := g.backend.GetUUID(uuid)
			if err == nil && runs[sibling.Finish] {
				return true
			}
		}
	}
	return false
}

// soldOnce reports a printing sold as one uuid alone. Its Finishes are
// the flags it answers, which Yu-Gi-Oh files under both whatever its runs.
func soldOnce(co *matcher.CardObject) bool {
	uuids := map[string]bool{co.UUID: true}
	for _, uuid := range co.FoilUUIDs {
		uuids[uuid] = true
	}
	return len(uuids) == 1
}

// titleFinishes are the finishes to ask an id for, most trusted first. The
// title's own wording comes first, its print run ("1st Edition",
// "Unlimited", "Limited Edition") joined to its treatment ("Reverse Holo",
// "Holo", "(Foil)", "Non-Holo"), since two listings the feed tags and
// finishes alike are told apart only there. A title naming a treatment is
// held to it, so a reverse holo the datastore does not keep is not priced as
// the plain card. A starter deck's "Rainbow Foil" is its Holofoil. Otherwise
// the feed's finish follows, spelled the way the matcher reads it, without a
// Reverse Holofoil the title does not name, as every reverse holo title
// does; and a title naming nothing at all is last read as Normal. It also reports whether the title
// named a treatment other than Normal.
func titleFinishes(display, feed string) ([]string, bool) {
	run, treatment := "", ""
	segments := strings.Split(display, " - ")
	for _, segment := range segments[1:] {
		switch strings.TrimSpace(bracketed.ReplaceAllString(segment, "")) {
		case "1st Edition":
			run = "1st Edition"
		case "Unlimited":
			run = "Unlimited"
		case "Limited Edition":
			run = "Limited"
		}
	}
	wording := strings.ToLower(strings.Join(segments[1:], " - ") + " " +
		strings.Join(bracketGroups(segments[0]), " "))
	switch {
	case strings.Contains(wording, "reverse holo"):
		treatment = "Reverse Holofoil"
	case strings.Contains(wording, "rainbow foil"):
		treatment = "Holofoil"
	case strings.Contains(wording, "cold foil"):
		treatment = "Cold Foil"
	case nonFoilWord.MatchString(wording):
		treatment = "Normal"
	case foilWord.MatchString(wording):
		treatment = "Foil"
	case holoWord.MatchString(wording):
		treatment = "Holofoil"
	}

	var finishes []string
	switch {
	case run != "" && (treatment == "" || treatment == "Normal"):
		finishes = append(finishes, run)
	case run != "" && run != "Limited":
		finishes = append(finishes, run+" "+treatment)
	case treatment != "":
		finishes = append(finishes, treatment)
	}
	if treatment != "" && treatment != "Normal" {
		return finishes, true
	}

	switch strings.ToLower(feed) {
	case "":
	case "nonfoil":
		finishes = append(finishes, "Normal")
	case "foil":
		finishes = append(finishes, "Foil")
	case "reverse holofoil":
		finishes = append(finishes, "Normal")
	default:
		finishes = append(finishes, feed)
	}
	if run == "" && treatment == "" {
		finishes = append(finishes, "Normal")
	}
	return finishes, false
}

// holoWord and foilWord are a holo or a foil a title's rarity or bracket
// names, "Holo Rare", "(Cosmos Holo)" or "(Foil)", as whole words: a
// Yu-Gi-Oh "Shatterfoil Rare" is a rarity, not a finish.
var (
	holoWord = regexp.MustCompile(`\bholo\b`)
	foilWord = regexp.MustCompile(`\bfoil\b`)
	// One Piece writes "(Non Foil)", Pokemon "Non-Holo".
	nonFoilWord = regexp.MustCompile(`\bnon[- ]?(foil|holo)\b`)
)

// bracketGroups are what a title's name brackets, "(Foil)" or "(Non-Foil)".
func bracketGroups(name string) []string {
	var groups []string
	for _, group := range bracketed.FindAllStringSubmatch(name, -1) {
		groups = append(groups, group[1])
	}
	return groups
}

// titleNamesCard reports whether a printing is the card a title names. The
// name runs up to a dash, but a card's own name can carry one ("Ahri -
// Alluring"), and a bracket can sit inside it ("Gundam (T-001) Token"), so
// the title is read whole and without its brackets too. A star the title
// writes into a name ("Cooky☆Yummy", "Evil★Twin") the datastore writes
// either as nothing or as a space, and a Pokemon Gold Star as Star.
func (g *Games401) titleNamesCard(cardID, display string) bool {
	display = strings.ReplaceAll(display, " Gold Star", " Star")
	plain := strings.Join(strings.Fields(bracketed.ReplaceAllString(display, "")), " ")
	stars := strings.NewReplacer("☆", "", "★", "")
	spaced := strings.NewReplacer("☆", " ", "★", " ")
	for _, title := range []string{display, plain, stars.Replace(plain), spaced.Replace(plain)} {
		head, _, _ := strings.Cut(title, " - ")
		if storepass.NamesCard(g.backend, cardID, title, head) {
			return true
		}
	}
	return false
}

// respelledAs reports whether the game's own respellings read the title's
// name as the printing an id names: TCGplayer's "Drowsee" is the datastore's
// Drowzee. Only a title that writes the id's own number is probed, so a title
// naming a neighbouring card at its own number is never read as this one, and
// the probe has to land on that very name, set and number. A two-faced title
// is also probed a face at a time: "Recruit (272) // Buff" is Riftbound's
// Recruit (NX) at 272.
func (g *Games401) respelledAs(co *matcher.CardObject, display string) bool {
	writes := false
	for _, written := range titleNumbers(display) {
		writes = writes || numbersAgree(co.Number, written)
	}
	if !writes {
		return false
	}
	set, err := g.backend.GetSet(co.SetCode)
	if err != nil {
		return false
	}
	head, _, _ := strings.Cut(bracketed.ReplaceAllString(display, ""), " - ")
	names := []string{head}
	if strings.Contains(head, "//") {
		names = append(names, strings.Split(head, "//")...)
	}
	for _, name := range names {
		probe := &matcher.InputCard{Name: strings.TrimSpace(name), Edition: set.Name, Variation: co.Number}
		id, err := g.backend.Match(probe)
		if err != nil {
			continue
		}
		landed, err := g.backend.GetUUID(id)
		if err == nil && landed.Name == co.Name && landed.SetCode == co.SetCode && landed.Number == co.Number {
			return true
		}
	}
	return false
}

// titleNumberLands reports whether a printing's number is one a title
// writes, in any of its segments and either half of a two-faced one
// ("T06 // T05"). A set-coded number, Yu-Gi-Oh's BPW2-EN033 or One Piece's
// ST22-014, has to agree outright: it names the set too. A plain one that
// differs refuses the id only where it names another printing of the card
// in the set, since some titles write a promo's number their own way,
// "MEP075" for 075.
func (g *Games401) titleNumberLands(co *matcher.CardObject, display string) bool {
	if co.Number == "" {
		return true
	}
	numbers := titleNumbers(display)
	agrees := func(number string) bool {
		for _, written := range numbers {
			if numbersAgree(number, written) {
				return true
			}
		}
		return false
	}
	if agrees(co.Number) {
		return true
	}
	for _, written := range numbers {
		if setCoded(written) {
			return false
		}
	}
	for _, card := range g.backend.MatchInSet(co.Name, co.SetCode) {
		if card.Number != co.Number && agrees(card.Number) {
			return false
		}
	}
	return true
}

// namesUnheldNumber reports whether a title writes a set-coded number that
// neither the id's printing nor any printing of the title's card carries:
// WGRT-EN033 names a set TCGplayer never listed, as matcher/yugioh's
// unsupported editions say, while LCYW-EN001 is a number the datastore holds.
// A set the datastore does not hold yet reads the same way.
func (g *Games401) namesUnheldNumber(co *matcher.CardObject, display string) bool {
	ids, err := g.backend.SearchEquals(co.Name)
	if err != nil {
		return false
	}
	for _, written := range titleNumbers(display) {
		if !setCoded(written) {
			continue
		}
		code, _, _ := strings.Cut(written, "-")
		prefix := strings.ToUpper(code) + "-"
		held := strings.HasPrefix(strings.ToUpper(co.Number), prefix)
		for _, id := range ids {
			printing, err := g.backend.GetUUID(id)
			if err == nil && strings.HasPrefix(strings.ToUpper(printing.Number), prefix) {
				held = true
				break
			}
		}
		if !held {
			return true
		}
	}
	return false
}

// titleNamesSibling reports whether a title describes another printing of
// the card at its number better: one wearing a label the title names, every
// named label this one wears, and no unnamed label this one does not. The
// store tags "Pre-Release Promo" and "(Staff) Pre-Release Promo" alike with
// the staff copy's id, and some staff copies with the plain one's.
func (g *Games401) titleNamesSibling(co *matcher.CardObject, display string) bool {
	named, unnamed := splitLabels(co.PromoTypes, display)
	for _, card := range g.backend.MatchInSetNumber(co.Name, co.SetCode, co.Number) {
		if containsAll(co.PromoTypes, card.PromoTypes) && containsAll(card.PromoTypes, co.PromoTypes) {
			continue
		}
		cardNamed, cardUnnamed := splitLabels(card.PromoTypes, display)
		if len(cardNamed) > 0 && containsAll(cardNamed, named) && containsAll(unnamed, cardUnnamed) {
			return true
		}
	}
	return false
}

// namesUnwornRank reports whether a bracket of the title says Staff or
// Quarter-Finalist where no label of the printing does: a stamped copy the
// datastore holds no row for, which must not price the plain card.
func namesUnwornRank(co *matcher.CardObject, display string) bool {
	groups := strings.Join(bracketGroups(display), " ")
	for _, rank := range []string{"staff", "quarterfinalist"} {
		worn := slices.ContainsFunc(co.PromoTypes, func(promoType string) bool {
			return strings.Contains(promoType, rank)
		})
		if matcher.SlugDescribes(groups, rank) && !worn {
			return true
		}
	}
	return false
}

// splitLabels parts a printing's labels into those a title names and the rest.
// The store's "(EB Games)" is the label's "(EB Games Exclusive)".
func splitLabels(promoTypes []string, display string) (named, unnamed []string) {
	display = strings.ReplaceAll(display, "(EB Games)", "(EB Games Exclusive)")
	for _, promoType := range promoTypes {
		if matcher.SlugDescribes(display, promoType) {
			named = append(named, promoType)
		} else {
			unnamed = append(unnamed, promoType)
		}
	}
	return named, unnamed
}

// containsAll reports whether every one of the labels is in the set.
func containsAll(set, labels []string) bool {
	for _, label := range labels {
		if !slices.Contains(set, label) {
			return false
		}
	}
	return true
}

// setCoded reports a number that carries its set's code, one word holding a
// letter, a digit and a dash: BPW2-EN033, not "Pre-Release Promo".
func setCoded(number string) bool {
	return strings.Contains(number, "-") && !strings.Contains(number, " ") &&
		strings.ContainsFunc(number, unicode.IsLetter) && strings.ContainsFunc(number, unicode.IsDigit)
}

// titleNumbers are the collector numbers a title's segments write, past the
// name and without a set size or a note: "129/198" is 129, "OP12-057 (OP12
// Release Event)" is OP12-057.
func titleNumbers(display string) []string {
	var numbers []string
	segments := strings.Split(bracketed.ReplaceAllString(display, ""), " - ")
	for _, segment := range segments[1:] {
		for side := range strings.SplitSeq(segment, "//") {
			number, _, _ := strings.Cut(strings.TrimSpace(side), "/")
			if number != "" {
				numbers = append(numbers, number)
			}
		}
	}
	return numbers
}

// storefrontIDs pins products whose TCG_ tag names another printing, or that
// carry none, to a TCGplayer id, or to the datastore's own id where TCGplayer
// has no product. A pinned product is read without the title checks, so the
// table also holds a rightly tagged product whose title those would refuse.
var storefrontIDs = map[int64]string{
	7701989261499:  "599769", // Monkey.D.Luffy (Foil) (Errata) ST01-001
	15445489352891: "736391", // O-Robi - EB05-033, tagged the Nico Robin print
	6950382436539:  "599734", // Metal Energy - 94/109 - Holo Rare - Promo, tagged 87356
	7774294671547:  "279155", // Boss's Orders - 132/172 - Theme Deck Exclusive, tagged Pikachu
	7801740394683:  "88335",  // Potion (Latias) - 08/10, tagged Energy Search
	7801740656827:  "88336",  // Potion (Latios) - 08/10, tagged Energy Search
	7801739706555:  "85239",  // Energy Search (Latias) - 09/10, tagged the Latios one
	4672355565643:  "254761", // Zapdos - 15/62 (Cosmos Holo), tagged the Fossil card
	5954293006523:  "86435",  // Keldeo - BW60 - Holo Promo, tagged the plain card
	6821299486907:  "90051",  // Tropical Tidal Wave - 036 - Worlds '06, tagged Top 16
	6925360103611:  "179683", // Dragonite - 52/108 - Alternate Holo, tagged the plain card
	7277885817019:  "497048", // Flapple - 022/192 - Holo Promo (EB Games), tagged GameStop's
	7771218575547:  "200193", // PokeGear 3.0 - 182a/214 (Staff League Cup), tagged the plain one
	7747482517691:  "227405", // Tropius - 5/101 (National Championships) [Staff], tagged the plain copy
	8410497351867:  "681244", // Celebratory Fanfare (Ace Trainer), tagged no id
	15593047818427: "729819", // Eevee - 118/128 - Reverse Holo, tagged the holo
	15593049817275: "729916", // Eevee - 117/128 - Reverse Holo, tagged the holo
	15593062465723: "729917", // Ultra Ball - 128/128 - Reverse Holo, tagged the holo
	4593885806667:  "88065",  // Pikachu - 1 - 1st Edition Stamp "Ivy Pikachu" Misprint
	6202422067387:  "126022", // Charizard - 11/108 - Pre-Release Promo, tagged the staff copy
	1520482058315:  "86271",  // Imposter Professor Oak, spelled "Impostor" by the datastore
	7741726326971:  "188354", // Blend Energy [GFPD] - 117/124 - League Promo
	8110215299259:  "638515", // Zidane, Tantalus Thief (PW25), filed in PMEI
	7129831014587:  "202657", // Puresteel Angel - CMB1 Reprint (PLST)
	7129830555835:  "202747", // Kaya, Ghost Haunter - CMB1 Reprint (PLST)
	6234930610363:  "662553", // Sakura-Tribe Elder - JSS (PSUS), tagged the European one
	6814364565691:  "173819", // Island (cr337b) (WC02), its sku writing cr337a
	6814365483195:  "173854", // Island (rl336b) (WC02), its sku writing rl336a
	7526238191803:  "487403", // Relentless Rats - URL Promo - Italian, filed in PM11
	15584780484795: "662898", // Teemo - Scout (GG EZ) - 197b/298, untagged
	11829889871:    "186262", // Tamiyo's Journal (Foil) (SOI), tagged the nonfoil entry 434
	15494174638267: "488290", // Sol Ring - Elven (408), untagged
	7999824593083:  "189587", // Vivien, Champion of the Wilds, Japanese prerelease, untagged
	15518902649019: "591814", // Llanowar Elves - Japan Showcase Fracture Foil, untagged
	15502795178171: "641851", // Gemstone Caverns - Borderless (Galaxy Foil) - NM-, untagged
	7981576290491:  "581066", // Token (Kaiba) - MP24-EN052, filed as MP24-EN02
	7741697654971:  "739639", // Scraggy - 67/108 - Mirror Reverse Holo, untagged

	// Printings TCGplayer has no product for, by the datastore's id.
	8234967728315:  "svp-148",                  // Miraidon - SVP148, tagged an unheld id
	7733222834363:  "64-92_mkm679290",          // Skitty - 64/92 (Kraze Club Magazine)
	7733113913531:  "35-106_mkm449698",         // Loudred - 35/106 (Regional Championships)
	7146496196795:  "22-83_mkm722694_holofoil", // Magikarp - 22/83 (20th Anniversary Stamp)
	7146553704635:  "8-83_mkm722692_holofoil",  // Tangela - 8/83 (20th Anniversary Stamp)
	7736190402747:  "78-123_mkm573477",         // Pikachu - 78/123 (Pokemon Day 2010)
	6821301584059:  "dpp-dp54_holofoil",        // Beginning Door - DP54 (French Only)
	6821305123003:  "dpp-dp55_holofoil",        // Ultimate Zone - DP55 (French Only)
	7625385640123:  "dl1-e001_limited",         // Time Wizard - DL1-E001
	7625394225339:  "dl1-e002_limited",         // Barrel Dragon - DL1-E002
	15487251611835: "tp1-e001_unlimited",       // Mechanicalchaser (European English), tagged TP1-001

	// Reality Fracture's promo pack pair, each tagged with the other's id.
	15459619078331: "719580", // Dark Matter Manipulator - Promo Pack (PFRA)
	15459619111099: "719580", // Dark Matter Manipulator - Promo Pack (Foil) (PFRA)
	15459619176635: "719581", // Darklight Phoenix - Promo Pack (PFRA)
	15459619209403: "719581", // Darklight Phoenix - Promo Pack (Foil) (PFRA)
}

// tcgIDs lists the TCGplayer ids a product's tags carry. A product the table
// pins is read by that one id alone.
func tcgIDs(product product) []string {
	fixed, found := storefrontIDs[product.ID]
	if found {
		return []string{fixed}
	}
	var ids []string
	for _, tag := range product.Tags {
		id, found := strings.CutPrefix(tag, tcgTag)
		if found && id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// magicFinish reads the finish a title brackets, "(Foil)", "(Etched)" or
// "(Rainbow Foil)", folded to the three the datastore sells; where it
// brackets none, the letter closing the sku's MTGN, MTGF or MTGE, and only
// then the storefront's Finish_ tag.
func magicFinish(product product) string {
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
	for _, variant := range product.Variants {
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
	switch strings.ToLower(product.Finish) {
	case "foil":
		return matcher.FinishFoil
	case "etched":
		return matcher.FinishEtched
	}
	return matcher.FinishNonfoil
}

// setTag is the set code a title ends on, "(MH3)" or "(PLST)".
var setTag = regexp.MustCompile(`\(([0-9A-Z]{2,6})\)$`)

// magicPrinting reads the set code a product's title ends on, the one its
// near mint sku carries and the sku's collector number: "(MH3)" and
// MTGF-FNR_009-MH3-177 are MH3 177, and The List writes the origin set into
// the number, MTGN-SEA_000-PLST-SNC-51. The sku's set code stands in for the
// title's only where the title ends on none, since it is the store's
// spelling: prerelease promos are PREFIN where the title says PFIN.
func magicPrinting(product product) (code, sku, number string) {
	match := setTag.FindStringSubmatch(strings.TrimSpace(product.DisplayName))
	if match != nil {
		code = match[1]
	}
	for _, variant := range product.Variants {
		fields := strings.Split(variant.SKU, "-")
		if len(fields) < 4 || !strings.HasPrefix(fields[0], "MTG") {
			continue
		}
		number = strings.Join(fields[3:], "-")
		number, _, _ = strings.Cut(number, "_")
		for _, suffix := range conditionSuffixes {
			trimmed, found := strings.CutSuffix(number, suffix)
			if found {
				number = trimmed
				break
			}
		}
		sku = fields[2]
		if code == "" {
			code = sku
		}
		return code, sku, number
	}
	return code, "", ""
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
