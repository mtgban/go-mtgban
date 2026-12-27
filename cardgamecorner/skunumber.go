package cardgamecorner

import (
	"regexp"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// skuPrinting is the printing a SKU sells: its name where the store's is
// another card's, its set code and its number.
type skuPrinting struct{ name, set, number string }

// skuPrintings names the printings whose listing states a wrong number,
// name or shelf, by game and SKU.
var skuPrintings = map[matcher.Game]map[string]skuPrinting{
	matcher.GameMagic: {
		"PELD0392V3":    {"", "ELD", "392"},
		"PFDN0001V2":    {"", "PFDN", "1s"},
		"PMKM0212V1":    {"", "PMKM", "212s"},
		"PO081":         {"", "POR", "158†"},
		"PO087":         {"", "POR", "163†"},
		"PO098":         {"", "POR", "173†"},
		"PO200":         {"", "POR", "38†"},
		"PPAFR0397V3":   {"", "AFR", "397"},
		"RMH20031v2":    {"", "H1R", "31 Foil Etched"},
		"SLD2057":       {"", "SLD", "2057"},
		"SLDAN0288":     {"", "SLD", "288 Foil Etched"},
		"SLDAUS1061V.2": {"", "SLD", "1061 Foil Etched"},
		"SLDMCON01":     {"", "PF25", "1"},
		"SLDOS0159V2":   {"", "SLD", "159★"},
		"SLDRCD1555":    {"", "SLD", "1555"},
		"WOC0143":       {"Pollenbright Wings", "WOC", "143"},
		"XNEO0425":      {"", "NEO", "425"},
		"p2015ORI064":   {"", "PORI", "64"},
		"p2018PRWK03":   {"Island", "PRWK", "A03"},
		"p2018PRWK08":   {"Plains", "PRWK", "A08"},
		"p2019ELD030":   {"", "PELD", "111s"},
		"p2019prwk01":   {"Plains", "PRW2", "B01"},
		"p2019prwk10":   {"Island", "PRW2", "B10"},
	},
	matcher.GamePokemon: {
		"BCR0134V2": {"", "PR-1539", "134"},
		"FO0001V1":  {"", "PR-1418", "01 Prerelease"},
		"HS0039V2":  {"", "PR-1539", "039"},
		"PR0012":    {"", "PR-1539", "WotC League Promo"},
		"RR0097V2":  {"", "PR-1539", "097"},
		"SV0017V2":  {"Butterfree FB", "PR-1539", "017"},
		"TR0008V1":  {"", "PR-1418", "08 Prerelease"},
		"UD0079V2":  {"", "PR-1539", "079"},
		"UL0024V2":  {"", "PR-1539", "024"},
	},
	matcher.GameRiftbound: {
		"OGNX0202": {"", "OPP", "202"},
	},
	matcher.GameYuGiOh: {
		"GX10003":    {"", "GX1", "GX1-EN001"},
		"GX020001":   {"", "GX02", "GX02-EN003"},
		"GX050001":   {"Nurse Reficule the Fallen One", "GX05", "GX05-EN001"},
		"JUMP0002":   {"Red-Eyes B. Dragon", "JMP", "JMP-002"},
		"LDS20109V2": {"", "LDS2", "LDS2-EN109 Ultra Rare Blue"},
		"MAMS0013V2": {"Starving Venom Fusion Dragon, Four Heavenly Dragons", "MAMS", "MAMS-EN013 Extended Art"},
		"RA04V5234":  {"", "RA04", "RA04-EN235 Quarter Century Secret Rare"},
		"RA04V5235":  {"", "RA04", "RA04-EN234 Quarter Century Secret Rare"},
		"RA05V6016":  {"", "RA05", "RA05-EN016 Ultimate Rare"},
		"RA05V6029":  {"", "RA05", "RA05-EN029 Ultimate Rare"},
		"RA05V6045":  {"", "RA05", "RA05-EN045 Ultimate Rare"},
		"RA05V6051":  {"", "RA05", "RA05-EN051 Ultimate Rare"},
		"RA05V6057":  {"", "RA05", "RA05-EN057 Ultimate Rare"},
		"RA05V7016":  {"", "RA05", "RA05-EN016 Collector's Rare"},
		"RA05V7045":  {"", "RA05", "RA05-EN045 Collector's Rare"},
		"RA05V7048":  {"", "RA05", "RA05-EN048 Collector's Rare"},
		"RA05V7051":  {"", "RA05", "RA05-EN051 Collector's Rare"},
		"RA05V7055":  {"", "RA05", "RA05-EN055 Collector's Rare"},
		"RA05V7057":  {"", "RA05", "RA05-EN057 Collector's Rare"},
		"TKN40015":   {"Official Judge Token: TKN4-EN015", "JPRC", "TKN4-EN015"},
		"TKN40020":   {"Official Judge Token: TKN4-EN020", "JPRC", "TKN4-EN020"},
		"TKN40023":   {"Official Judge Token: TKN4-EN023", "JPRC", "TKN4-EN023"},
		"TKN40026":   {"Official Judge Token: TKN4-EN026", "JPRC", "TKN4-EN026"},
		"TKN40032":   {"Official Judge Token: TKN4-EN032", "JPRC", "TKN4-EN032"},
	},
}

// numberedSKUPrefixes open the SKUs of the shelves whose version tag counts
// the store's own index, where the number the listing states names the
// printing: the Lord of the Rings Holiday Release and the Secret Lair
// Promos. The Modern Horizons 3 Commander Extras shelf needs it too, since
// its name alone lands on the regular printing, not the extended art.
var numberedSKUPrefixes = []string{"LTRH", "SLP", "XM3C"}

// skuNumberRe matches the three digits a SKU ends with, ahead of the version
// the store appends to a card it lists more than once.
var skuNumberRe = regexp.MustCompile(`([0-9]{3})(?:V[0-9]+)?$`)

// laterVersionRe matches a SKU the store closes with the second to ninth
// version of a number.
var laterVersionRe = regexp.MustCompile(`[0-9]V[2-9]$`)

// skuDigits returns the three digits the card's SKU ends with, which spell
// its collector number where the number field is wrong or empty.
func skuDigits(sku string) string {
	m := skuNumberRe.FindStringSubmatch(sku)
	if m == nil {
		return ""
	}
	return m[1]
}

// matchBySKUNumber answers a listing again with the number its SKU ends in
// instead of the one the store's number field gives. The answer is accepted
// only when the printing's number ends in those digits.
func matchBySKUNumber(b *matcher.Backend, card *storeCard, index int) (string, bool) {
	digits := skuDigits(card.SKU)
	if digits == "" || trailingNumber(card.Number) == trailingNumber(digits) {
		return "", false
	}

	probe := *card
	probe.Number = digits
	input, err := preprocess(b, &probe, index)
	if err != nil {
		return "", false
	}
	cardID, err := b.Match(input)
	if err != nil {
		return "", false
	}
	co, err := b.GetUUID(cardID)
	if err != nil || !strings.HasSuffix(co.Number, digits) {
		return "", false
	}
	return cardID, true
}

// matchByShelfCode answers a refused listing whose shelf resolved to no set by
// the number its SKU's all-letter code prefixes, as the catalog files the
// video game promos under one set, numbered PCK-001. Only a printing carrying
// that very number, in the print run the listing states, is taken.
func matchByShelfCode(b *matcher.Backend, card *storeCard, index int, input matcher.InputCard) (string, bool) {
	_, err := b.GetSetByName(input.Edition)
	loc := skuNumberRe.FindStringSubmatchIndex(card.SKU)
	if err == nil || loc == nil {
		return "", false
	}
	digits := card.SKU[loc[2]:loc[3]]
	code := strings.TrimRight(card.SKU[:loc[2]], "0123456789")
	if code == "" {
		return "", false
	}
	name, _, _ := strings.Cut(input.Name, " (")
	for _, number := range []string{code + "-" + digits, code + "-EN" + digits} {
		probe := matcher.InputCard{Name: name, Variation: number, Finish: input.Finish}
		id, err := b.Match(&probe)
		if err != nil {
			continue
		}
		co, err := b.GetUUID(id)
		if err == nil && matcher.Equals(co.Number, number) {
			return id, sameYuGiOhRun(card, index, co)
		}
	}
	return "", false
}
