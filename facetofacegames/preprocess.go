package facetofacegames

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/mtgban/go-mtgban/internal/storepass"
	"github.com/mtgban/go-mtgban/matcher"
)

// errNoID is a row naming no identifier the datastore could hold.
var errNoID = errors.New("row carries no identifier")

// quotedFinishes lists the finishes an export prices each TCGplayer product
// in, by slug.
func quotedFinishes(game matcher.Game, rows []Row) map[string]map[string]bool {
	quoted := map[string]map[string]bool{}
	if game == matcher.GameMagic {
		return quoted
	}
	for _, row := range rows {
		if row.TCGplayerID == "" {
			continue
		}
		if quoted[row.TCGplayerID] == nil {
			quoted[row.TCGplayerID] = map[string]bool{}
		}
		quoted[row.TCGplayerID][matcher.FinishSlug(finishName(game, row))] = true
	}
	return quoted
}

// resolve answers the uuid of the printing a singles row prices, given the
// finishes the export quotes each product in.
func resolve(b *matcher.Backend, row Row, quoted map[string]map[string]bool) (string, error) {
	if b.Game == matcher.GameMagic {
		return resolveMagic(b, row)
	}
	if row.TCGplayerID == "" && b.Game == matcher.GameYuGiOh {
		return yugiohByNumber(b, row)
	}
	if row.TCGplayerID == "" {
		return "", errNoID
	}
	if b.Game == matcher.GameYuGiOh {
		sibling := statedRarity(b, row)
		if sibling != "" {
			return sibling, nil
		}
	}
	cardID, err := b.MatchIDFinish(row.TCGplayerID, finishName(b.Game, row))
	if err != nil && b.Game == matcher.GameLorcana && row.CardmarketID != "" {
		// Winterspell's Extended Art foils carry the plain card's product, and
		// their own Cardmarket id.
		mkmID, mkmErr := b.MatchIDFinish(b.ConvertID(matcher.IDSpaceCardmarket, row.CardmarketID), finishName(b.Game, row))
		if mkmErr == nil {
			return mkmID, nil
		}
	}
	if !errors.Is(err, matcher.ErrCardWrongFinish) {
		return cardID, err
	}
	if b.Game != matcher.GamePokemon {
		return soleFinish(b, row, quoted, err)
	}
	// Base Set's unlimited print run is a product of its own, sold plain.
	treatment := pokemonTreatment(row.Finish)
	if pokemonRun(row.DisplayTitle) == matcher.RunUnlimited {
		cardID, err = b.MatchIDFinish(row.TCGplayerID, treatment)
		if err == nil {
			return cardID, nil
		}
	}
	// A Poke Ball or Master Ball pattern is sold as a product of its own in
	// Holofoil, and so are a POP Series common's and a numbered energy's
	// holos: the reverse holo the store names is that holo.
	if treatment == "Reverse Holofoil" {
		holoID, holoErr := b.MatchIDFinish(row.TCGplayerID, "Holofoil")
		if holoErr == nil {
			return holoID, nil
		}
	}
	// A POP Series common sold in Normal and Reverse Holofoil has no holo, and
	// the store's Holo is that reverse where the export quotes none.
	if treatment == "Holofoil" && !quoted[row.TCGplayerID]["reverseholofoil"] {
		reverseID, reverseErr := b.MatchIDFinish(row.TCGplayerID, "Reverse Holofoil")
		if reverseErr == nil {
			return reverseID, nil
		}
	}
	return soleFinish(b, row, quoted, err)
}

// soleFinish lands a row whose finish its printing is not sold in on that
// printing where it is sold in one finish alone, or answers err: the store
// calls a holo-only promo Non-Holo, and a Yu-Gi-Oh card's edition one it was
// not printed in, or a holo one TCGplayer sells plain. It does not where the
// export quotes the printing's own finish too, as it prices Pegasus 1/C2
// both Holofoil and Non-Foil, and a print run stays off a printing where
// another at its number is sold in that run.
func soleFinish(b *matcher.Backend, row Row, quoted map[string]map[string]bool, err error) (string, error) {
	cardID, idErr := b.MatchID(row.TCGplayerID)
	if idErr != nil {
		return "", err
	}
	co, idErr := b.GetUUID(cardID)
	if idErr != nil || !soldOnce(co) || quoted[row.TCGplayerID][co.Finish] {
		return "", err
	}
	slug := matcher.FinishSlug(finishName(b.Game, row))
	if runSoldAtNumber(b, co, slug) {
		return "", err
	}
	return cardID, nil
}

// soldOnce reports a printing sold as one uuid alone. Its Finishes are the
// flags it answers, which Yu-Gi-Oh files under both whatever its runs.
func soldOnce(co *matcher.CardObject) bool {
	uuids := map[string]bool{co.UUID: true}
	for _, uuid := range co.FoilUUIDs {
		uuids[uuid] = true
	}
	return len(uuids) == 1
}

// runSoldAtNumber reports whether a finish names a print run that another
// printing at the same set and number is sold in.
func runSoldAtNumber(b *matcher.Backend, co *matcher.CardObject, slug string) bool {
	named, found := matcher.FinishOf(slug)
	if !found || named.Run == "" {
		return false
	}
	for _, card := range b.MatchInSetNumber(co.Name, co.SetCode, co.Number) {
		for _, uuid := range card.FoilUUIDs {
			sibling, err := b.GetUUID(uuid)
			if err == nil && sibling.Finish == slug && sibling.Rarity == co.Rarity {
				return true
			}
		}
	}
	return false
}

// yugiohTitle reads the number and rarity a Yu-Gi-Oh! title states, with or
// without the print run that ends it.
var yugiohTitle = regexp.MustCompile(` - ([A-Z0-9]+-[A-Z]*[0-9]+[A-Za-z]*) - (.+?)(?: - (?:1st Edition|Unlimited|Limited|Duel Terminal))?$`)

// yugiohRarity reads the rarity a title states, "Emblazoned" included.
func yugiohRarity(title string) string {
	m := yugiohTitle.FindStringSubmatch(title)
	if m == nil {
		return ""
	}
	if strings.Contains(title, " - Emblazoned - ") {
		return "Emblazoned " + m[2]
	}
	return m[2]
}

// saysRarity reports whether a stated rarity is label: the early promos the
// store calls Prismatic Secret Rare are filed as Secret Rare.
func saysRarity(stated, label string) bool {
	stated, label = matcher.Normalize(stated), matcher.Normalize(label)
	return stated == label || strings.TrimPrefix(stated, "prismatic") == label
}

// statedRarity answers the printing at the id's own set, number and name
// whose rarity is the one the title states, where the export gave two
// rarities of a number the same product. It answers "" to keep the id.
func statedRarity(b *matcher.Backend, row Row) string {
	stated := yugiohRarity(row.DisplayTitle)
	cardID, err := b.MatchID(row.TCGplayerID)
	if err != nil || stated == "" {
		return ""
	}
	co, err := b.GetUUID(cardID)
	if err != nil || matcher.Normalize(b.RarityLabel(co.Rarity)) == matcher.Normalize(stated) {
		return ""
	}
	slug := matcher.FinishSlug(finishName(b.Game, row))
	var found []string
	for _, card := range b.MatchWithNumber(co.Name, co.SetCode, co.Number) {
		if !matcher.Equals(card.Name, co.Name) {
			continue
		}
		for _, uuid := range card.FoilUUIDs {
			sibling, err := b.GetUUID(uuid)
			if err != nil || matcher.Normalize(b.RarityLabel(sibling.Rarity)) != matcher.Normalize(stated) {
				continue
			}
			if (sibling.Finish == slug || soldOnce(sibling)) && !slices.Contains(found, uuid) {
				found = append(found, uuid)
			}
		}
	}
	if len(found) != 1 {
		return ""
	}
	return found[0]
}

// yugiohByNumber matches a row without an id on its name, set and the number
// and rarity its title states, and keeps the answer only where it lands on
// that number and rarity.
func yugiohByNumber(b *matcher.Backend, row Row) (string, error) {
	m := yugiohTitle.FindStringSubmatch(row.DisplayTitle)
	if m == nil {
		return "", errNoID
	}
	cardID, err := b.Match(&matcher.InputCard{
		Name:      row.CardName,
		Edition:   row.SetName,
		Variation: m[1] + " " + m[2],
		Finish:    finishName(b.Game, row),
	})
	if err != nil {
		return "", errNoID
	}
	co, err := b.GetUUID(cardID)
	if err != nil || co.Number != m[1] || !saysRarity(yugiohRarity(row.DisplayTitle), b.RarityLabel(co.Rarity)) {
		return "", errNoID
	}
	return cardID, nil
}

// resolveMagic answers the printing a Magic row prices, in the row's own
// finish and language, errNotHeld where the datastore carries neither the
// printing nor its finish, or matcher.ErrUnsupported for a copy in a language
// the datastore holds none in.
func resolveMagic(b *matcher.Backend, row Row) (string, error) {
	// A retired listing still carries the ids of the one replacing it.
	if strings.HasPrefix(row.DisplayTitle, "[Deprecated]") {
		return "", errNotHeld
	}
	cardID, err := magicID(b, row)
	if errors.Is(err, errNoID) || errors.Is(err, matcher.ErrCardUnknownID) {
		byNumber := magicByNumber(b, row)
		if byNumber != "" {
			cardID, err = byNumber, nil
		}
	}
	if err != nil {
		return "", err
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	// The flags land on a finish the printing is sold in even when the row's
	// is not, which would price one finish as another.
	foil, etched := magicFinish(row.Finish)
	if co.Foil != foil || co.Etched != etched {
		return "", errNotHeld
	}
	// The four foil Store Championship prizes stamped with the store's name
	// are cards the datastore does not carry, and the plain foil is another.
	if foil && strings.Contains(row.DisplayTitle, " - Store Stamp ") {
		return "", errNotHeld
	}
	// An oversized card is filed under the regular one's ids, and a token
	// sheet can land on one of its faces.
	if strings.Contains(row.DisplayTitle, "OVERSIZED") && !co.IsOversized {
		return "", errNotHeld
	}
	set, err := b.GetSet(co.SetCode)
	if err == nil && set.Type == "token" && strings.Contains(row.CardName, " // ") &&
		!namesCard(b, cardID, row.CardName) {
		return "", errNotHeld
	}
	// A foreign copy carries the English printing's ids, or the ids of
	// another language's copy where the datastore holds one.
	lang := magicLanguage(row.DisplayTitle)
	if lang != "" && !strings.Contains(co.Language, lang) {
		cardID, err = b.MatchIDLanguage(cardID, lang)
		if err != nil {
			return "", matcher.ErrUnsupported
		}
	}
	return cardID, nil
}

// errNotHeld is a row whose printing the datastore does not carry.
var errNotHeld = errors.New("printing not in the datastore")

// languages are the languages a title names after the card's name.
var languages = []string{
	"Chinese", "French", "German", "Italian", "Japanese", "Korean",
	"Phyrexian", "Portuguese", "Russian", "Spanish",
}

// magicLanguage reads the language a title names before its first bracket:
// "Fellwar Stone - Korean [319] [Fourth Edition Black Border: Korean]",
// "Burrowing - Spanish - (Strip Mine Misprint) [180]".
func magicLanguage(title string) string {
	head, _, _ := strings.Cut(title, " [")
	parts := strings.Split(head, " - ")
	for _, part := range parts[1:] {
		if part == "Portugese" {
			return "Portuguese"
		}
		if slices.Contains(languages, part) {
			return part
		}
	}
	return ""
}

// magicID answers the uuid the row's ids name. The scryfall id names the
// printing in its language, and the TCGplayer product stands in where a row
// has none. Where the two land on different cards, the one the row's name
// agrees with wins: the scryfall id can name another token, or one face of a
// two-sided token the product pairs.
func magicID(b *matcher.Backend, row Row) (string, error) {
	foil, etched := magicFinish(row.Finish)
	finish := matcher.FinishNonfoil
	if foil || etched {
		finish = matcher.FinishFoil
	}
	if row.ScryfallID == "" {
		if row.TCGplayerID == "" {
			return "", errNoID
		}
		return b.MatchIDFinish(row.TCGplayerID, finish)
	}

	cardID, err := b.MatchID(b.ConvertID(matcher.IDSpaceScryfall, row.ScryfallID), foil, etched)
	if row.TCGplayerID == "" {
		return cardID, err
	}
	tcgID, tcgErr := b.MatchIDFinish(row.TCGplayerID, finish)
	if err != nil || tcgErr != nil {
		if err != nil && tcgErr == nil && namesCard(b, tcgID, row.CardName) {
			return tcgID, nil
		}
		return cardID, err
	}
	if sameCard(b, cardID, tcgID) {
		// An English row can carry a foreign copy's scryfall id.
		if magicLanguage(row.DisplayTitle) == "" && !english(b, cardID) && english(b, tcgID) {
			return tcgID, nil
		}
		return cardID, nil
	}
	if namesCard(b, cardID, row.CardName) {
		return cardID, nil
	}
	if namesCard(b, tcgID, row.CardName) {
		return tcgID, nil
	}
	return "", errIDsDisagree
}

// english reports whether a uuid is a printing in English.
func english(b *matcher.Backend, cardID string) bool {
	co, err := b.GetUUID(cardID)
	return err == nil && co.Language == "English"
}

// magicByNumber answers the one printing a row's set code and collector
// number name, in the row's language and finish, for a row whose ids reach
// no printing. A Revised copy needs a language, as the sets of the foreign
// ones are told apart by it.
func magicByNumber(b *matcher.Backend, row Row) string {
	codes := magicSets[row.SetCode]
	if codes == nil {
		codes = []string{strings.ToUpper(row.SetCode)}
	}
	lang := magicLanguage(row.DisplayTitle)
	if row.SetCode == "3ED" && lang == "" {
		return ""
	}
	if lang == "" {
		lang = "English"
	}
	number := row.Number
	alias, found := magicNumbers[row.SetCode+" "+number]
	if found {
		number = alias
	}
	foil, etched := magicFinish(row.Finish)
	name, _, _ := strings.Cut(row.CardName, " - ")
	var matches []string
	for _, code := range codes {
		for _, cardID := range b.GetUUIDsInSet(code) {
			co, err := b.GetUUID(cardID)
			if err != nil || co.Number != number || !strings.Contains(co.Language, lang) || co.Foil != foil || co.Etched != etched {
				continue
			}
			if namesCard(b, cardID, name) {
				matches = append(matches, cardID)
			}
		}
	}
	if len(matches) != 1 {
		return ""
	}
	return matches[0]
}

// errIDsDisagree is a row whose two ids land on different cards, neither of
// them the one it names.
var errIDsDisagree = errors.New("scryfall and tcgplayer ids name different cards")

// sameCard reports whether two uuids are printings of one card.
func sameCard(b *matcher.Backend, a, c string) bool {
	coA, errA := b.GetUUID(a)
	coC, errC := b.GetUUID(c)
	return errA == nil && errC == nil && coA.Name == coC.Name
}

// namesCard reports whether every face a row names is a face of the card
// cardID prints, by name or by flavor name: "Eldrazi Token (01) // Human
// Soldier Token (02)" names both faces of a token pairing, and "Zombie Token
// (11) // Zombie Token (12)" is not a lone Zombie. A reversible card names
// one face twice without numbering them, and is one card.
func namesCard(b *matcher.Backend, cardID, name string) bool {
	co, err := b.GetUUID(cardID)
	if err != nil {
		return false
	}
	named := strings.Split(name, " // ")
	if strings.Contains(name, " (") && strings.Count(co.Name, " // ")+1 != len(named) {
		return false
	}
	faces := map[string]bool{}
	for _, face := range strings.Split(co.Name+" // "+co.FlavorName, " // ") {
		faces[faceKey(face)] = true
	}
	for _, face := range named {
		if !faces[faceKey(face)] {
			return false
		}
	}
	return true
}

// faceKey spells a face without its position on a sheet or the word that
// calls it a token or an emblem.
func faceKey(face string) string {
	face, _, _ = strings.Cut(face, " (")
	face = strings.TrimSuffix(strings.TrimSpace(face), " Token")
	face = strings.TrimSuffix(face, " Emblem")
	return matcher.Normalize(face)
}

// magicFinish reads the foil and etched flags off a Magic finish. Every
// treatment the store names ("Surge Foil", "Invisible Ink") is a foil, and an
// Art Series card's stamp is no finish at all.
func magicFinish(finish string) (foil, etched bool) {
	switch finish {
	case "Non-Foil", "Gold-Stamped", "Non-Stamped":
		return false, false
	case "Etched Foil":
		return false, true
	}
	return true, false
}

// finishName names the printing a row prices in TCGplayer's words.
func finishName(game matcher.Game, row Row) string {
	switch game {
	case matcher.GamePokemon:
		run := pokemonRun(row.DisplayTitle)
		treatment := pokemonTreatment(row.Finish)
		// A print run's plain printing is called by the run alone.
		if run != "" && treatment == "Normal" {
			return run
		}
		return matcher.PrintingFinish(run, treatment)
	case matcher.GameYuGiOh:
		// The finish is the print run, and TCGplayer sells Duel Terminal
		// cards as Limited.
		if row.Finish == "Duel Terminal" {
			return matcher.RunLimited
		}
		return row.Finish
	}
	if row.Finish == "Non-Foil" {
		return "Normal"
	}
	return row.Finish
}

// titleNumber is a collector number over its set's total: "74a/147".
var titleNumber = regexp.MustCompile(`(\d+)[a-z]*/[A-Z]*\d+`)

// titleWritesNumber reports whether a title writes number, by its digits
// alone, or writes no number at all. A title can write two, as "Pikachu -
// 01/30 - 023/128" does, and either may be the one.
func titleWritesNumber(title, number string) bool {
	written := titleNumber.FindAllStringSubmatch(title, -1)
	for _, match := range written {
		if storepass.NumberDigits(match[1]) == storepass.NumberDigits(number) {
			return true
		}
	}
	return len(written) == 0
}

// pokemonTreatment reads the store's finish, which mixes in the rarity:
// "Ultra", "Secret" and "BREAK" are all sold as Holofoil.
func pokemonTreatment(finish string) string {
	switch finish {
	case "Non-Holo":
		return "Normal"
	case "Reverse Holo":
		return "Reverse Holofoil"
	}
	return "Holofoil"
}

// pokemonRun reads the print run a title names after its rarity: "Vileplume
// - 15/64 - Rare Holo - 1st Edition [base2-15]".
func pokemonRun(title string) string {
	for _, run := range []string{matcher.Run1stEdition, matcher.RunUnlimited} {
		if strings.Contains(title, " - "+run) {
			return run
		}
	}
	return ""
}
