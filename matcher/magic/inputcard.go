package magic

import (
	"strings"
	"unicode"

	"github.com/mtgban/go-mtgban/matcher"
)

// The functions here are InputCard vocabulary that magic alone reads,
// kept out of the core card type because only Magic code calls them.

// arenaYear returns the year of an Arena league printing, deducing it from the
// artist or set named in the variation when the listing gives no year.
func arenaYear(c *matcher.InputCard, maybeYear string) string {
	if maybeYear == "" {
		switch {
		case strings.Contains(c.Variation, "Tony Roberts"):
			maybeYear = "1996"
		case strings.Contains(c.Variation, "Urza"),
			strings.Contains(c.Variation, "Saga"),
			strings.Contains(c.Variation, "Anthony S. Waters"),
			strings.Contains(c.Variation, "Donato Giancola"):
			maybeYear = "1999"
		case strings.Contains(c.Variation, "Mercadian"),
			strings.Contains(c.Variation, "Masques"):
			maybeYear = "2000"
		case strings.Contains(c.Variation, "Ice Age"),
			strings.Contains(c.Variation, "IA"),
			strings.Contains(c.Variation, "Pat Morrissey"),
			strings.Contains(c.Variation, "Anson Maddocks"),
			strings.Contains(c.Variation, "Tom Wanerstrand"),
			strings.Contains(c.Variation, "Christopher Rush"),
			strings.Contains(c.Variation, "Douglas Shuler"):
			maybeYear = "2001"
		case strings.Contains(c.Variation, "Mark Poole"):
			maybeYear = "2002"
		case strings.Contains(c.Variation, "Rob Alexander"):
			maybeYear = "2003"
		case strings.Contains(c.Variation, "Don Thompson"):
			maybeYear = "2005"
		case strings.Contains(c.Variation, "Beta"):
			switch c.Name {
			case "Forest":
				maybeYear = "2001"
			case "Island":
				maybeYear = "2002"
			}
		}
	} else if c.Name == "Forest" && strings.Contains(maybeYear, "2002") {
		maybeYear = "2001"
	} else if c.Name == "Island" && strings.Contains(maybeYear, "2001") && strings.Contains(c.Variation, "Poole") {
		maybeYear = "2002"
	}
	return maybeYear
}

// duelDecksVariant returns which half of a Duel Decks pairing the listing
// names, or an empty string if it is not a Duel Decks card.
func duelDecksVariant(c *matcher.InputCard) string {
	if !isDuelDecks(c) {
		return ""
	}

	// Variation might contain numbers, strip them away
	variant := c.Variation
	num := matcher.ExtractNumber(variant)
	variant = strings.TrimSpace(strings.Replace(variant, num, "", 1))
	if len(variant) < len("Duel Deck") {
		variant = c.Edition
	}

	if strings.Contains(variant, ": ") {
		fields := strings.Split(variant, ": ")
		variant = fields[len(fields)-1]
	}

	return variant
}

// worldChampPrefix returns the World Championship deck code for this listing,
// looking in the variation first and falling back to the edition.
func worldChampPrefix(c *matcher.InputCard) (string, bool) {
	prefix, sideboard := parseWorldChampPrefix(c.Variation)
	if prefix == "" {
		return parseWorldChampPrefix(c.Edition)
	}
	return prefix, sideboard
}

// playerRewardsYear returns the year of a player rewards printing, falling
// back to the set or artist named in the variation when the listing gives no
// year of its own.
func playerRewardsYear(c *matcher.InputCard, maybeYear string) string {
	if maybeYear == "" {
		switch c.Name {
		case "Bear":
			if matcher.Contains(c.Variation, "Odyssey") {
				maybeYear = "2001"
			} else if matcher.Contains(c.Variation, "Onslaught") {
				maybeYear = "2003"
			}
		case "Beast":
			if matcher.Contains(c.Variation, "Odyssey") {
				maybeYear = "2001"
			} else if matcher.Contains(c.Variation, "Darksteel") {
				maybeYear = "2004"
			}
		case "Elephant":
			if matcher.Contains(c.Variation, "Invasion") {
				maybeYear = "2001"
			} else if matcher.Contains(c.Variation, "Odyssey") {
				maybeYear = "2002"
			}
		case "Spirit":
			if matcher.Contains(c.Variation, "Planeshift") {
				maybeYear = "2001"
			} else if matcher.Contains(c.Variation, "Champions") {
				maybeYear = "2004"
			}
		case "Lightning Bolt":
			if c.Contains("Oversize") {
				maybeYear = "2009"
			} else {
				maybeYear = "2010"
			}
		}
	}
	return maybeYear
}

// shouldIgnoreNumber reports whether the collector number, where one was
// given, is too unreliable to narrow with: some storefronts publish a number
// that belongs to a different printing of the same set.
func shouldIgnoreNumber(b *matcher.Backend, c *matcher.InputCard, setName, num string) bool {
	// No misprints or WCD
	if c.Contains("Misprint") || isWorldChamp(c) {
		return true
	}

	// This is better handled in thelistCheck()
	if isMysteryList(c) && !c.Contains("Unfinity") {
		return true
	}

	// Unfinity numbers could refer to Attractions
	if matcher.Contains(c.Edition, "unf") {
		if hasAttractionPrinting(b, c.Name) && (strings.Contains(c.Variation, "/") || strings.Contains(c.Variation, "-")) {
			return true
		}
	}

	// If the number is the same as in the edition, there might be
	// variation pollution, therefore unreliable (unless they are years)
	if num != "" && strings.Contains(setName, num) && matcher.ExtractYear(setName) == "" {
		return true
	}
	// Same for the number a storefront's own name for the set adds, as the
	// "1" of "Modern Horizons 1 Buy-a-Box"
	retronym := setName + " " + num
	if num != "" && EditionTable[retronym] == setName && matcher.Contains(c.Variation, retronym) {
		return true
	}

	return false

}

// isPremiereShop reports a Magic Premiere Shop basic land. It compares the raw
// strings because the folded form is too short to be safe.
func isPremiereShop(c *matcher.InputCard) bool {
	return isExactBasicLand(c.Name) &&
		// XXX: do not use c.Contains here
		(strings.Contains(c.Variation, "MPS") ||
			strings.Contains(c.Variation, "Premier") || // csi
			strings.Contains(c.Edition, "MPS") ||
			strings.Contains(c.Edition, "Premiere Shop")) // mkm
}

// isFNM reports a Friday Night Magic promo, abbreviated or spelled out.
func isFNM(c *matcher.InputCard) bool {
	return c.Contains("FNM") ||
		c.Contains("Friday Night Magic")
}

// isRewards reports a player rewards promo: the textless ones, minus the
// unrelated series that are also textless, or anything else calling itself a
// reward that is not a judge card.
func isRewards(c *matcher.InputCard) bool {
	return (matcher.Contains(c.Variation, "Textless") &&
		!matcher.Contains(c.Variation, "Year of") &&
		!matcher.Contains(c.Variation, "Lunar") &&
		!matcher.Contains(c.Variation, "Store")) ||
		(c.Contains("Reward") && !isJudge(c))
}

// isDuelsOfThePW reports a Duels of the Planeswalkers promo. It compares the
// raw strings so the fold does not equate Duels with Duel Decks.
func isDuelsOfThePW(c *matcher.InputCard) bool {
	// XXX: do not use c.Contains here
	return strings.Contains(c.Variation, "Duels") ||
		strings.Contains(c.Edition, "Duels") ||
		matcher.Contains(c.Variation, "DotP") // tat
}

// isBorderless reports a borderless printing, from the variation only.
func isBorderless(c *matcher.InputCard) bool {
	return matcher.Contains(c.Variation, "Borderless")
}

// isShowcase reports a showcase frame; binderpos storefronts say Sketch.
func isShowcase(c *matcher.InputCard) bool {
	return matcher.Contains(c.Variation, "Showcase") ||
		matcher.Contains(c.Variation, "Sketch") // binderpos
}

// isExtendedArt reports extended art, from the variation only.
func isExtendedArt(c *matcher.InputCard) bool {
	return matcher.Contains(c.Variation, "Extended")
}

// isGenericExtendedArt reports extended or full art, from the variation only.
func isGenericExtendedArt(c *matcher.InputCard) bool {
	return matcher.Contains(c.Variation, "Art") &&
		(matcher.Contains(c.Variation, "Extended") ||
			matcher.Contains(c.Variation, "Full"))
}

// isThickDisplay reports the thick display commander cards.
func isThickDisplay(c *matcher.InputCard) bool {
	return c.Contains("Display") || c.Contains("Thick")
}

// isSerialized reports a serialized printing, in either field.
func isSerialized(c *matcher.InputCard) bool {
	return strings.Contains(strings.ToLower(c.Variation), "serial") ||
		strings.Contains(strings.ToLower(c.Edition), "serial")
}

// isGalaxyFoil reports the galaxy foiling.
func isGalaxyFoil(c *matcher.InputCard) bool {
	return matcher.Contains(c.Variation, "Galaxy")
}

// isRainbowFoil reports a rainbow foil, which a double rainbow foil is not.
func isRainbowFoil(c *matcher.InputCard) bool {
	return c.Contains("Rainbow") && !c.Contains("Double Rainbow")
}

// isSurgeFoil reports the surge foiling, in either field.
func isSurgeFoil(c *matcher.InputCard) bool {
	return strings.Contains(strings.ToLower(c.Variation), "surge") ||
		strings.Contains(strings.ToLower(c.Edition), "surge")
}

// isOilSlick reports the oil slick foiling, in either field.
func isOilSlick(c *matcher.InputCard) bool {
	return strings.Contains(strings.ToLower(c.Variation), "slick") ||
		strings.Contains(strings.ToLower(c.Edition), "slick")
}

// isStepAndCompleat reports the step-and-compleat foiling.
func isStepAndCompleat(c *matcher.InputCard) bool {
	return matcher.Contains(c.Variation, "Compleat")
}

// isPhyrexian reports a Phyrexian language printing.
func isPhyrexian(c *matcher.InputCard) bool {
	return matcher.Contains(c.Variation, "Phyrexian")
}

// isChineseAltArt reports the Chinese alternate art printings.
func isChineseAltArt(c *matcher.InputCard) bool {
	return (c.Contains("Chinese") || strings.Contains(c.Variation, "CS")) && isGenericAltArt(c)
}

// isBasicFullArt reports a full art basic land, refusing the negations that
// storefronts write in the same field.
func isBasicFullArt(c *matcher.InputCard) bool {
	return isExactBasicLand(c.Name) &&
		(matcher.Contains(c.Variation, "full art") ||
			c.Variation == "FA") && // csi
		!matcher.Contains(c.Variation, "non") &&
		!matcher.Contains(c.Variation, "not") // csi
}

// isBasicNonFullArt reports a basic land explicitly marked as not full art.
func isBasicNonFullArt(c *matcher.InputCard) bool {
	return isExactBasicLand(c.Name) &&
		matcher.Contains(c.Variation, "non-full art") ||
		matcher.Contains(c.Variation, "Intro") || // abu
		matcher.Contains(c.Variation, "NOT the full art") // csi
}

// isPortalAlt reports the Portal alternates, which differ by carrying reminder
// text or by lacking flavor text.
func isPortalAlt(c *matcher.InputCard) bool {
	return (matcher.Contains(c.Variation, "Reminder Text") &&
		!matcher.Contains(c.Variation, "No")) ||
		matcher.Contains(c.Variation, "No Flavor Text") || // csi
		matcher.Contains(c.Variation, "Without Flavor Text") // csi
}

// isARNDarkMana reports the dark mana symbol variant of Arabian Nights.
func isARNDarkMana(c *matcher.InputCard) bool {
	return matcher.Contains(c.Variation, "dark")
}

// isARNLightMana reports the light mana symbol variant of Arabian Nights,
// which some storefronts mark with a dagger instead of a word.
func isARNLightMana(c *matcher.InputCard) bool {
	return matcher.Contains(c.Variation, "light") || strings.Contains(c.Variation, "†")
}

// isDCIPromo reports a DCI promo, excluding judge rewards, which carry the
// same mark.
func isDCIPromo(c *matcher.InputCard) bool {
	return c.Contains("DCI") && !c.Contains("Judge")
}

// isWPNGateway reports a Wizards Play Network or Gateway promo, including the
// Commander Party and Moonlit Lands series that ran under it.
func isWPNGateway(c *matcher.InputCard) bool {
	return c.Contains("WPN") ||
		c.Contains("Gateway") ||
		matcher.Contains(c.Variation, "Wizards Play Network") ||
		matcher.Contains(c.Variation, "Commander Party") || // scg
		matcher.Contains(c.Variation, "Moonlit Lands") // ck
}

// isRelease reports a release or launch promo, and refuses a prerelease,
// whose wording otherwise contains this one.
func isRelease(c *matcher.InputCard) bool {
	return !c.Contains("Prerelease") &&
		(c.Contains("Release") ||
			c.Contains("Draft Weekend") ||
			c.Contains("Launch"))
}

// isJudge reports a judge reward.
func isJudge(c *matcher.InputCard) bool {
	return c.Contains("Judge")
}

// isMagicFest reports a MagicFest or MagicCon promo, including TCGplayer's
// MFP code.
func isMagicFest(c *matcher.InputCard) bool {
	return c.Contains("Magic Fest") ||
		c.Contains("MagicCon") || // scg
		c.Contains("CommandFest") || // abu
		strings.Contains(c.Edition, "MFP") || // tcg collection
		strings.Contains(c.Variation, "MFP") // tcg collection
}

// isArena reports an Arena league promo.
func isArena(c *matcher.InputCard) bool {
	return c.Contains("Arena")
}

// isResale reports a resale or repack promo, refusing championship cards,
// whose wording collides.
func isResale(c *matcher.InputCard) bool {
	return !c.Contains("Championship") && (c.Contains("Repack") || c.Contains("Store") || c.Contains("Resale"))
}

// namesSLDDeck reports a listing whose edition or variation names a Secret
// Lair deck.
func namesSLDDeck(b *matcher.Backend, c *matcher.InputCard) bool {
	for _, name := range b.SLDDeckNames {
		if matcher.Contains(c.Edition, name) || matcher.Contains(c.Variation, name) {
			return true
		}
	}
	return false
}

// isMysteryList reports a Mystery Booster or The List printing. The List is
// matched raw, since folded it also matches The Little.
func isMysteryList(c *matcher.InputCard) bool {
	return saysMysteryList(c.Edition, c.Variation)
}

// playtestPrinting returns the playtest card the loader filed as "<name>
// Playtest" when the listing spells its name exactly and its wording reads
// as that card: it says playtest, names the card's set, or says Mystery for
// a Mystery Booster playtest card. A number prefixed with another set's code
// ("MKM-170") is not the playtest card; any other number ("97", "97-f",
// "CMB1-97") is left to the card, as CK numbers playtest cards on its own
// index.
func playtestPrinting(b *matcher.Backend, c *matcher.InputCard) *matcher.CardObject {
	prefix, _, found := strings.Cut(matcher.ExtractNumber(c.Variation), "-")
	_, setErr := b.GetSet(prefix)
	namesSet := found && setErr == nil
	for _, uuid := range b.Hashes[matcher.Normalize(c.Name+" Playtest")] {
		co, err := b.GetUUID(uuid)
		if err != nil || !strings.EqualFold(co.Name, c.Name+" Playtest") {
			continue
		}
		if c.Contains("Playtest") ||
			(c.Edition != "" && (matcher.Contains(co.Edition, c.Edition) || matcher.Contains(c.Edition, co.Edition))) ||
			(isMysteryList(c) && strings.Contains(co.Edition, "Mystery Booster") &&
				(!namesSet || matcher.Equals(prefix, co.SetCode))) {
			return co
		}
	}
	return nil
}

// saysMysteryList is isMysteryList over the wording alone, for the edition
// alias, which has no card to read.
func saysMysteryList(edition, variation string) bool {
	return matcher.Contains(edition, "Mystery") || matcher.Contains(variation, "Mystery") ||
		matcher.Contains(edition, "Planeswalker Symbol Reprints") ||
		matcher.Contains(variation, "Planeswalker Symbol Reprints") ||
		strings.Contains(edition, "The List") || strings.Contains(variation, "The List")
}

// isDuelDecks reports a Duel Decks printing, named by the two sides it pits
// against each other, and refuses the Anthology reprints.
func isDuelDecks(c *matcher.InputCard) bool {
	return ((c.Contains(" vs ")) ||
		(strings.Contains(c.Variation, " v. "))) && // tcg
		!c.Contains("Anthology")
}

// isDuelDecksAnthology reports the Duel Decks Anthology reprints.
func isDuelDecksAnthology(c *matcher.InputCard) bool {
	return strings.Contains(c.Edition, "DDA") ||
		(matcher.Contains(c.Edition, "Duel Decks") && matcher.Contains(c.Edition, "Anthology"))
}

// hasSecretLairTag reports whether the listing belongs to the given Secret
// Lair set, which each need their own rule: the drops differ in what they
// reprint and in how storefronts spell them.
func hasSecretLairTag(b *matcher.Backend, c *matcher.InputCard, code string) bool {
	var tag bool
	switch code {
	case "SLU":
		// SLU is mostly static and cards are unlikely to reappear elsewhere
		tag = c.Contains("Ultimate") || len(b.MatchInSet(c.Name, "SLU")) == 1
	case "SLX":
		// SLX only has plain cards, if they are reskinned, they are from SLD
		tag = !isReskin(c) || c.Contains("Within") || c.Contains("SLX")
	case "SLC":
		// Some of these cards are numbered after the year they represent.
		// The same numbers double as plain collector numbers in SLD (e.g.
		// Sol Ring is SLD #1993), so only treat the year as an SLC signal
		// when that exact card actually exists in SLC at that number.
		yearStr := matcher.ExtractYear(c.Variation)
		tag = c.Contains("30th") || c.Contains("Countdown") ||
			(yearStr != "" && len(b.MatchInSetNumber(c.Name, "SLC", yearStr)) > 0)
	case "SLP":
		// Simple check the variations
		tag = c.Contains("Showdown") || c.Contains("Prize") || c.Contains("Finish") || c.Contains("Play")
	}

	return isSecretLair(c) && tag
}

// isIDWMagazineBook reports a promo that came with print media: comics,
// magazines, novels, and the retail tie-ins storefronts file alongside them.
func isIDWMagazineBook(c *matcher.InputCard) bool {
	return strings.HasPrefix(c.Variation, "IDW") || strings.HasPrefix(c.Edition, "IDW") ||
		c.Contains("Magazine") ||
		c.Contains("Duelist") ||
		// Catches Comic and Comics, but skips San Diego Comic-Con
		(c.Contains("Comic") && !c.Contains("Diego")) ||
		// Cannot use Contains because it may trigger a false positive
		// for cards with "book" in their variation (insidious bookworms)
		c.Variation == "Book" ||
		c.Variation == "Insert" || // mmc
		c.Variation == "Japanese Promo" || // tcg
		c.Contains("Book Insert") ||
		c.Contains("Walmart") ||
		c.Contains("Coro Coro") || // stks
		c.Contains("Graphic Novel") || // stks
		strings.Contains(c.Variation, "Book Promo") || // sz
		c.Contains("Top Deck") || // csi
		c.Contains("Hobby Japan") || // abu+tcg
		matcher.Contains(c.Edition, "CardZ") || // mkm
		matcher.Contains(c.Edition, "Dengeki") || // mkm
		c.Variation == "Insert Foil" || // ck
		c.Contains("Beadle & Grimm Phyrexian") || // scg
		c.Contains("Stance Socks") || // scg
		c.Contains("Manga Promo") || // csi
		c.Contains("Media Promo") || // tcg
		c.Contains("Media Insert") // mm+nf
}

// possibleNumberSuffix returns a lone letter from the variation, lowercased,
// which is how storefronts often carry the suffix of a collector number.
func possibleNumberSuffix(c *matcher.InputCard) string {
	fields := strings.FieldsSeq(c.Variation)
	for field := range fields {
		if len(field) == 1 && unicode.IsLetter(rune(field[0])) {
			return strings.ToLower(field)
		}
	}
	return ""
}

// isReskin reports a reskinned printing, named outright or by its Dracula or
// Godzilla series. Basic lands are excluded so the Secret Lair Godzilla lands
// stay ordinary lands.
func isReskin(c *matcher.InputCard) bool {
	return (matcher.Contains(c.Variation, "Reskin") ||
		matcher.Contains(c.Variation, "Dracula") ||
		matcher.Contains(c.Variation, "Godzilla")) &&
		// Needed to distinguish the SLD godzilla lands
		!isExactBasicLand(c.Name)
}

// isGenericAltArt reports alternate art, matching Alternative as well as Alt.
func isGenericAltArt(c *matcher.InputCard) bool {
	// "Alt" includes Alternative
	return c.Contains("Alt") && c.Contains("Art")
}

// isUnsupported reports whether the listing is for something with no printing
// at all behind it: art cards, memorabilia, misprint lots, sealed product and
// the like.
func isUnsupported(c *matcher.InputCard) bool {
	return c.Contains("Art Series") ||
		strings.HasSuffix(c.Edition, "Art Variants") || // toa
		(c.Contains("Art Card") && !c.Contains("Chinese")) || // Art Series, except a well-known edition
		c.Contains("Complete") || // a complete collection
		c.Contains("Fallen Empires: Wyvern Misprints") ||
		c.Contains("Ultra-Pro Puzzle") ||
		c.Contains("Player Cards") || // scg pro players
		(c.Contains("Foreign White Border") && (c.Contains("Fourth") || c.Contains("4th"))) ||
		c.Contains("Filler Cards") || // Misprints from mkm and ct
		c.Contains("Salvat") || // Salvat-Hachette 2005/2011
		c.Contains("Redemption Program") || // PRES
		c.Contains("Heroes of the Realm") || // HTR*
		c.Contains("Memorabilia") ||
		c.Contains("Front Card") || // Jumpstart
		matcher.Contains(c.Name, "Strategy Card") || // Portal rules-teaching inserts
		matcher.Contains(c.Name, "Card List") || // Portal's own checklist insert
		matcher.Contains(c.Name, "Planeswalkers Part") || // Lorwyn rules-teaching inserts
		// Helper Card, Punch Card and Jumpstart Pack Summary Card: no real
		// card Name/FaceName carries any of these three substrings - checked
		// directly against the loaded backend, not assumed safe from the
		// insert's own wording alone.
		matcher.Contains(c.Name, "Helper Card") || // Double-Faced Helper Card, M19's planeswalker deck insert
		// The space is kept, unlike every clause around it: Contains
		// normalizes it away, and the two-word insert vendors sell then
		// reads the same as the one-word Punchcard the token sheets carry.
		strings.Contains(strings.ToLower(c.Name), "punch card") || // hole-punch checklist inserts, Amonkhet block onward
		matcher.Contains(c.Name, "Jumpstart Pack Summary Card") || // Jumpstart's deck-summary insert
		matcher.Contains(c.Name, "Theme Card") || // Theme Booster/deck checklist inserts, no real card carries this substring either
		c.Name == "Red Mana Counter" || // Cardmarket's own "Tokens for MTG" gaming accessory, not a card
		c.Name == "Magic Guru" || // Guru program promo sold by Cardmarket and Hareruya, no card carries it
		strings.HasPrefix(c.Name, "Secret Lair Countdown Kit:") || // the kit's lettered face cards
		strings.HasPrefix(c.Name, "Ravnica: Clue Edition Front Card:") || // front_card layout, dropped by the loader
		strings.HasPrefix(c.Name, "Virtual Ticket to ") || // Magic 30's virtual event ticket
		(c.Contains("Duel Masters") && c.Contains("Not Tournament Legal")) || // scg
		c.Contains("Sealed") ||
		c.Contains("Un-Known Event Playtest") ||
		c.Contains("Charlie Brown") || // abu
		// Oversized are usually ok, but 8th and 9th ed box topper variants
		// conflict with the actual edition name, so skip them
		(c.Contains("Oversize") && (c.Contains("8th") || c.Contains("9th")))
}

// isSpecificUnsupported reports the named cards unsupported only in one
// edition or one misprint, rather than as a whole class.
func isSpecificUnsupported(c *matcher.InputCard) bool {
	switch c.Name {
	case "Spined Wurm":
		return matcher.Contains(c.Edition, "Starter 2000")
	case "Drudge Skeletons",
		"Emerald Medallion",
		"Forest",
		"Ruby Medallion",
		"Sapphire Medallion",
		"Serra Angel",
		"Time Elemental",
		"Winged Sliver":
		return c.Contains("Misprint")
	// Erroneous release information
	case "Zombify":
		return c.Contains("Game Night")
	default:
		if matcher.Contains(c.Name, "Sticker Sheet") {
			return true
		}
	}
	return false
}

// IsJPN reports a Japanese printing, by language or by the magazines that
// carried them, Gotta and Dengeki.
func IsJPN(c *matcher.InputCard) bool {
	return strings.Contains(c.Variation, "JPN") ||
		strings.Contains(c.Variation, "JP") ||
		c.Contains("Japanese") ||
		matcher.Contains(c.Variation, "Gotta") ||
		matcher.Contains(c.Variation, "Dengeki")
}

// isBundle reports a bundle promo.
func isBundle(c *matcher.InputCard) bool {
	return c.Contains("Bundle")
}

// isWorldChamp reports a World Championship or Pro Tour deck card, from the
// edition alone.
func isWorldChamp(c *matcher.InputCard) bool {
	return matcher.Contains(c.Edition, "Pro Tour Collect") ||
		matcher.Contains(c.Edition, "Pro Tour 1996") ||
		matcher.Contains(c.Edition, "World Championship") ||
		matcher.Contains(c.Edition, "Championship Deck") ||
		matcher.Contains(c.Edition, "WCD")
}

// isSecretLair reports a Secret Lair printing, by name or by set code.
func isSecretLair(c *matcher.InputCard) bool {
	return c.Contains("Secret Lair") || strings.Contains(c.Edition, "SLD")
}

// IsPromoPack reports a promo pack printing, by name, by the stamp it carries,
// or by a collector number ending in p, which the 30th Anniversary numbers
// reuse for something else.
func IsPromoPack(c *matcher.InputCard) bool {
	return c.Contains("Promo Pack") ||
		c.Variation == "Dark Frame Promo" ||
		matcher.Contains(c.Variation, "Planeswalker Stamp") ||
		matcher.Contains(c.Variation, "Silver Stamped") ||
		(strings.HasSuffix(matcher.ExtractNumber(c.Variation), "p") && !c.Contains("30th"))
}

// IsPrerelease reports a prerelease printing; SCG spells it Preview.
func IsPrerelease(c *matcher.InputCard) bool {
	return c.Contains("Prerelease") ||
		c.Contains("Preview") // scg
}

// isBaB reports a buy-a-box promo, by name, by TCGplayer's BABP or
// Strikezone's BIBB, or by Box Promos where it is not an Xbox tie-in or a gift
// box.
func isBaB(c *matcher.InputCard) bool {
	return c.Contains("Buy a Box") ||
		strings.Contains(c.Variation, "BABP") || // tcg collection
		strings.Contains(c.Variation, "BIBB") || // sz
		(c.Contains("Box Promos") && // ha+sz
			!c.Contains("Xbox") && // ck+abu
			!c.Contains("Gift")) // csi
}

// isSDCC reports a San Diego Comic-Con promo.
func isSDCC(c *matcher.InputCard) bool {
	return c.Contains("SDCC") ||
		c.Contains("San Diego Comic-Con")
}

// isRetro reports a retro frame printing.
func isRetro(c *matcher.InputCard) bool {
	return c.Contains("Retro")
}

// isGenericPromo reports a promo with no more specific kind, one that
// probably needs further analysis to categorize: it excludes every promo the
// other predicates recognise, and tokens, then accepts the leftovers that say
// Promo or name a store event. Token names are resolved against this backend,
// so a rule reads the snapshot it was handed.
func isGenericPromo(b *matcher.Backend, c *matcher.InputCard) bool {
	return !isBaB(c) && !IsPromoPack(c) && !IsPrerelease(c) && !isSDCC(c) &&
		!isRetro(c) &&
		!c.Contains("Year of the") && // tcg
		!c.Contains("Deckmasters") && // no real promos here, just foils
		!c.Contains("Token") && !b.IsToken(c.Name) &&
		(matcher.Contains(c.Variation, "Promo") || // catch-all (*not* Edition)
			c.Contains("Gift Box") || // ck+scg
			(c.Contains("Promo") && c.Contains("Intro Pack")) || // scg
			c.Contains("League") ||
			c.Contains("Play Draft") || // scg
			c.Contains("Miscellaneous") ||
			c.Contains("Open House") || // tcg
			(c.Contains("Other") && !c.Contains("Brother")) ||
			c.Contains("Planeswalker Event") || // tcg
			c.Contains("Planeswalker Weekend") || // scg
			c.Contains("Store Challenge") || // scg
			c.Contains("Unique")) // mtgs
}
