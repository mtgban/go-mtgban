package slabtitle

import (
	"maps"
	"regexp"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/yugioh"
	"github.com/mtgban/go-mtgban/mtgban"
)

// yuGiOh answers the Yu-Gi-Oh! matcher every test shares (sharedMatcher),
// skipping the test where the run carries no datastore of the game.
func yuGiOh(t *testing.T) *YuGiOh {
	t.Helper()
	return sharedMatcher(t, matcher.GameYuGiOh, NewYuGiOh)
}

// yuGiOhCase is a title and the verdict it must end with: the product and
// printing when matched, the reason otherwise.
type yuGiOhCase struct {
	title    string
	status   Status
	product  int64
	printing string
	reason   string
}

// yuGiOhRow is a sale row of a title, stating no number. A title that
// grades no slab is graded PSA 9 in the house's own columns, as Alt states
// its slabs.
func yuGiOhRow(title string) Row {
	out := row(title)
	out.Game = string(matcher.GameYuGiOh)
	if !reTitleSlab.MatchString(title) {
		out.Grader, out.Grade = "PSA", 9
	}
	return out
}

// reTitleSlab finds a grader and a grade in a test's title.
var reTitleSlab = regexp.MustCompile(`\b(?:PSA|BGS|CGC|SGC)\b.*[0-9]`)

// checkYuGiOh matches each case's title and fails each whose verdict is not
// the one given.
func checkYuGiOh(t *testing.T, y *YuGiOh, cases []yuGiOhCase) {
	t.Helper()
	for _, tt := range cases {
		got := y.Match(yuGiOhRow(tt.title))
		if got.Status != tt.status || got.ProductID != tt.product || got.Printing != tt.printing || got.Reason != tt.reason {
			t.Errorf("%q:\n got %s %d %q %q (candidates %v)\nwant %s %d %q %q", tt.title,
				got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.status, tt.product, tt.printing, tt.reason)
		}
	}
}

func TestYuGiOhMatchesAProductAndItsPrinting(t *testing.T) {
	y := yuGiOh(t)
	got := y.Match(row("2008 Yu-Gi-Oh! TDGS 1st Edition Ghost Rare Stardust Dragon #TDGS-EN040 BGS 9.5 GEM MINT"))
	if got.Status != Matched || got.ProductID != 57793 || got.Printing != "1st Edition" {
		t.Fatalf("got %s %d %q (%s), want matched 57793 1st Edition", got.Status, got.ProductID, got.Printing, got.Reason)
	}
	at := slices.IndexFunc(y.byNumber["tdgsen40"], func(c *yugiohCard) bool { return c.product == 57793 })
	if at < 0 || got.CardID != y.byNumber["tdgsen40"][at].card.FoilUUIDs["1stedition"] {
		t.Errorf("CardID = %q, want the product's 1st Edition printing", got.CardID)
	}
	if got.Grader != "BGS" || got.Grade != 9.5 || got.GradeLabel != mtgban.GradeLabelGemMint ||
		got.Method != methodNumberNameSetRarity || got.Score != 1 {
		t.Errorf("slab and method = %s %v %s %s %v", got.Grader, got.Grade, got.GradeLabel, got.Method, got.Score)
	}
}

// Each rarity of a card in a set is its own product: FOTB-EN018 is a Rare
// (25742) and an Ultimate Rare (58602). The title must name the rarity, in
// the houses' words, and it must be the product's.
func TestYuGiOhTakesTheRarityTheTitleNames(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2007 Yu-Gi-Oh Force of the Breaker 1st Edition Ultimate Rare Zeradias, Herald of Heaven #FOTB-EN018", Matched, 58602, "1st Edition", ""},
		{"2007 Yu-Gi-Oh Force of the Breaker 1st Edition Utr Zeradias, Herald of Heaven #FOTB-EN018", Matched, 58602, "1st Edition", ""},
		{"2007 Yu-Gi-Oh Force of the Breaker 1st Edition Rare Zeradias, Herald of Heaven #FOTB-EN018", Matched, 25742, "1st Edition", ""},
		// No rarity, and the number holds two.
		{"2007 Yu-Gi-Oh Force of the Breaker 1st Edition Zeradias, Herald of Heaven #FOTB-EN018", Ambiguous, 0, "", ReasonSeveralCards},
		// A rarity the number does not hold.
		{"2007 Yu-Gi-Oh Force of the Breaker 1st Edition Ghost Rare Zeradias, Herald of Heaven #FOTB-EN018", Ambiguous, 0, "", ReasonVariant},
		// Two rarities that are no one product's.
		{"2007 Yu-Gi-Oh Force of the Breaker 1st Edition Rare Ultimate Rare Zeradias, Herald of Heaven #FOTB-EN018", Ambiguous, 0, "", ReasonVariant},
		// "Collector's Rare" of the Rarity Collections is TCGplayer's
		// "Prismatic Collector's Rare", the only one of seven products.
		{"2024 Yu-Gi-Oh! 25th Anniversary Rarity Collection II 1st Edition Collector's Rare Mystical Space Typhoon #RA02EN048", Matched, 551184, "1st Edition", ""},
		// LED7-EN000 is a Ghost Rare and an alternate art Ultra Rare: the
		// alternate art words pick the product, but a number held in two
		// rarities needs the rarity named all the same.
		{"2020 Yu-Gi-Oh! Legendary Duelists Rage of Ra 1st Edition Alternate Art the Winged Dragon of Ra #LED7-EN000", Ambiguous, 0, "", ReasonSeveralCards},
		// A number held in one rarity needs none named.
		{"2012 Yu-Gi-Oh Galactic Overlord 1st Edition Gaia Dragon, the Thunder Charger #GAOV-EN046", Matched, 59044, "1st Edition", ""},
	})
}

// A rarity word inside the card's name or the set's is not the title naming
// a rarity.
func TestYuGiOhReadsNoRarityOutOfANameOrASet(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2019 Yu-Gi-Oh! Duel Power 1st Edition Ghost Ogre & Snow Rabbit #DUPO-EN075", Matched, 186965, "1st Edition", ""},
		{"2006 Yu-Gi-Oh! Ultimate Edition 2 Dragon Master Knight #UE02-EN001", Matched, 26172, "Limited", ""},
	})
}

// A title naming no variant is not the untagged product where the set holds the number in the same rarity as a
// tagged one too: the houses leave the variant out of titles. MAGO-EN010 is a plain Premium Gold Rare and an
// Alternate Art one.
func TestYuGiOhTakesNoUntaggedCopyBesideATaggedOne(t *testing.T) {
	y := yuGiOh(t)
	// The verdict lists the products of the rarity: the untagged one and its
	// tagged copies.
	for title, want := range map[string][]int64{
		"2020 Yu-Gi-Oh! Maximum Gold 1st Edition #EN010 Ghost Reaper & Winter Cherries":               {227425, 227426},
		"2026 Yu-Gi-Oh! MAMO 1st Ed Ultra Rare Dark Magician The Pharaoh's Servant #MAMO-EN001 CGC 9": {714701, 714702},
	} {
		got := y.Match(yuGiOhRow(title))
		if !slices.Equal(got.Candidates, want) {
			t.Errorf("%q: candidates %v, want %v", title, got.Candidates, want)
		}
	}
	checkYuGiOh(t, y, []yuGiOhCase{
		{"2020 Yu-Gi-Oh! Maximum Gold 1st Edition #EN010 Ghost Reaper & Winter Cherries", Ambiguous, 0, "", ReasonVariant},
		{"2020 Yu-Gi-Oh Maximum Gold 1st Edition Cyber Dragon Infinity #MAGOEN033", Ambiguous, 0, "", ReasonVariant},
		// The variant word still names its product.
		{"2020 Yu-Gi-Oh! Maximum Gold 1st Edition Alternate Art #EN010 Ghost Reaper & Winter Cherries", Matched, 227426, "1st Edition", ""},
		// A number held in one product of the rarity keeps it.
		{"2012 Yu-Gi-Oh Galactic Overlord 1st Edition Gaia Dragon, the Thunder Charger #GAOV-EN046", Matched, 59044, "1st Edition", ""},
		// Another rarity under the number is no copy of it: FOTB-EN018's Rare.
		{"2007 Yu-Gi-Oh Force of the Breaker 1st Edition Rare Zeradias, Herald of Heaven #FOTB-EN018", Matched, 25742, "1st Edition", ""},
		// A tagged copy not printed in the edition named is no copy of it:
		// SDWD-EN017's Unlimited Misprint.
		{"2025 Yu-Gi-Oh! Structure Deck: Blue-Eyes White Destiny 1st Edition Ash Blossom & Joyous Spring #SDWD-EN017", Matched, 616574, "1st Edition", ""},
		{"2025 Yu-Gi-Oh! Structure Deck: Blue-Eyes White Destiny Unlimited Ash Blossom & Joyous Spring #SDWD-EN017", Ambiguous, 0, "", ReasonVariant},
	})
}

// The edition is the printing: "1st Edition" and "Unlimited" are two
// printings of one product, priced apart, and a title naming neither does
// not choose.
func TestYuGiOhTakesTheEditionTheTitleNames(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #LOB-001", Matched, 21792, "1st Edition", ""},
		{"2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1St Ed Blue-Eyes White Dragon #LOB-001", Matched, 21792, "1st Edition", ""},
		{"2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon Unlimited Blue-Eyes White Dragon #LOB-001", Matched, 21792, "Unlimited", ""},
		{"2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon Blue-Eyes White Dragon #LOB-001", Ambiguous, 0, "", ReasonPrinting},
		{"2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1st Edition Unlimited Blue-Eyes White Dragon #LOB-001", Ambiguous, 0, "", ReasonPrinting},
		// "Limited Edition" is the Limited printing.
		{"2012 Yu-Gi-Oh Gold Series Haunted Mine Limited Edition Naturia Beast #GLD5-EN032", Matched, 59759, "Limited", ""},
		// A product sold in one printing needs none named, and refuses another.
		{"2002 Yu-Gi-Oh Tournament Pack 1 Patrol Robo Sr #TP1-004", Matched, 22963, "Unlimited", ""},
		{"2002 Yu-Gi-Oh Tournament Pack 1 1st Edition Patrol Robo Sr #TP1-004", Ambiguous, 0, "", ReasonPrinting},
	})
}

// An edition the title names picks between products too: the 2020 date
// reprint of King of Games is sold only as Unlimited.
func TestYuGiOhTellsProductsApartByTheEdition(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2015 Yu-Gi-Oh! YGLD 1st Edition Ultra Rare Left Leg Of The Forbidden One #YGLD-ENA19", Matched, 108221, "1st Edition", ""},
		// With no edition the year tells them apart: the 2015 product, sold in
		// two editions, or the 2021 reprint, sold Unlimited alone.
		{"2015 Yu-Gi-Oh! YGLD Ultra Rare Left Leg Of The Forbidden One #YGLD-ENA19", Ambiguous, 0, "", ReasonPrinting},
		{"2021 Yu-Gi-Oh! YGLD Ultra Rare Left Leg Of The Forbidden One #YGLD-ENA19", Matched, 615934, "Unlimited", ""},
	})
}

// A slab of another language or region is refused unless the catalog holds that very print: the words, and the
// region letters of the number, say so. The North American LOB-120 and the worldwide LOB-EN120 are different
// products.
func TestYuGiOhRefusesAnotherLanguageOrRegion(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2002 Yu-Gi-Oh! Starter Deck Kaiba Asian 1st Edition Blue-Eyes White Dragon #SDK-001", Rejected, 0, "", ReasonLanguage},
		{"2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1st Edition Portuguese Blue-Eyes White Dragon #P001", Rejected, 0, "", ReasonLanguage},
		{"2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #LOB-001 Japanese", Rejected, 0, "", ReasonLanguage},
		// The region letters alone: Japanese, Korean, Portuguese.
		{"2026 Yu-Gi-Oh! Limit Over Collection the Heroes Extended Art Dark Magician the Pharaoh's Servant #LOCH-JP001", Rejected, 0, "", ReasonLanguage},
		{"2026 Yu-Gi-Oh! Limit Over Collection the Heroes Dark Magician the Pharaoh's Servant #LOCHJP001", Rejected, 0, "", ReasonLanguage},
		{"2003 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #LOB-K001", Rejected, 0, "", ReasonLanguage},
		{"2002 Yu-Gi-Oh! Starter Deck: Kaiba 1st Edition #DIK-P001 Blue-Eyes White Dragon", Rejected, 0, "", ReasonLanguage},
		// Set letters that end like a region are the set's: SHSP-EN052.
		{"2013 Yu-Gi-Oh Shadow Specters 1st Edition Ultimate Rare Ghostrick Alucard #SHSP052", Matched, 72458, "1st Edition", ""},
		// LOB120 is the North American print; the worldwide LOB-EN120 needs
		// its own set named.
		{"2002 Yu-Gi-Oh Legend of Blue Eyes White Dragon 1st Edition Right Leg of the Forbidden One #LOB120", Matched, 22352, "1st Edition", ""},
		{"2005 Yu-Gi-Oh Legend of Blue Eyes White Dragon Right Leg of the Forbidden One #LOB-EN120", Rejected, 0, "", ReasonNoSetOverlap},
		// The catalog sells the German advent calendar cards: their numbers
		// say German, so a title matches one with the word or without it, and
		// a title naming another language does not.
		{"2011 Yu-Gi-Oh! Advent Calendar 2011 Adventskalender German Black-Winged Dragon Schwarz Geflugelter Drache #AC11-DE003", Matched, 251884, "Limited", ""},
		{"2011 Yu-Gi-Oh! Advent Calendar 2011 Adventskalender Black-Winged Dragon Schwarz Geflugelter Drache #AC11-DE003", Matched, 251884, "Limited", ""},
		{"2011 Yu-Gi-Oh! Advent Calendar 2011 Adventskalender French Black-Winged Dragon Schwarz Geflugelter Drache #AC11-DE003", Rejected, 0, "", ReasonLanguage},
		// "North American" says what an English print is.
		{"2003 Yu-Gi-Oh Starter Deck Joey North American 1st Edition Ultra Rare Red Eyes B. Dragon #SDJ-001", Matched, 22984, "1st Edition", ""},
	})
}

// A European print is a product of its own, tagged by the catalog, and a
// title naming Europe where the number holds none is no product.
func TestYuGiOhReadsAEuropeanPrint(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		// MRL-E104 is European only, and sold.
		{"2002 Yu-Gi-Oh! Magic Ruler European 1st Edition Mammoth Graveyard #MRL-E104", Matched, 229392, "1st Edition", ""},
		// MRL-E085 is European only, and TCGplayer sells no product of it.
		{"2002 Yu-Gi-Oh! Magic Ruler European 1st Edition Giant Germ #MRL-E085", Unmatched, 0, "", ReasonNoCard},
		// MRL-085 is the North American print: "European" is no product of it.
		{"2002 Yu-Gi-Oh! Magic Ruler European 1st Edition Giant Germ #MRL-085", Rejected, 0, "", ReasonVariant},
	})
}

// A number written without its set's letters, or its region's, is completed
// from the set the title names, and matches only where that set holds one
// card with those digits and the name.
func TestYuGiOhCompletesANumberFromTheNamedSet(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2003 Yu-Gi-Oh! Magician's Force 1st Edition Dark Magician Girl #000", Matched, 21877, "1st Edition", ""},
		{"2008 Yu-Gi-Oh! Crossroads of Chaos 1st Edition Ghost Rare Black Rose Dragon #EN039", Matched, 28432, "1st Edition", ""},
		{"2007 Yu-Gi-Oh Force of the Breaker 1st Edition Ultimate Rare Zeradias, Herald of Heaven #FOTB18", Matched, 58602, "1st Edition", ""},
		// The named set must hold it.
		{"2003 Yu-Gi-Oh! Metal Raiders 1st Edition Dark Magician Girl #000", Rejected, 0, "", ReasonNoSetOverlap},
		// The Video Game Promotional Cards hold Blue-Eyes as DDS-001 and as
		// PCK-001: the digits name two cards of the set.
		{"2002 Yu-Gi-Oh! Video Game Promotional Cards Prismatic Secret Rare #001 Blue-Eyes White Dragon", Ambiguous, 0, "", ReasonSeveralCards},
		// The Bonds Beyond Time Movie Pack holds Malefic Red-Eyes as
		// YMP1-EN001 and as MOV2-EN001.
		{"2011 Yu-Gi-Oh! Bonds Beyond Time Movie Pack Secret Rare Malefic Red-Eyes B. Dragon #EN001", Ambiguous, 0, "", ReasonSeveralCards},
		// The game's name says which: DDS-001.
		{"2002 Yu-Gi-Oh! Dark Duel Stories Promo Prismatic Secret Rare #001 Blue-Eyes White Dragon", Matched, 22940, "Unlimited", ""},
	})
}

// A title must name the card's set, by its name, the number's set letters
// or the data's words for it; a set code the catalog gives two sets names
// neither alone.
func TestYuGiOhNeedsTheSetNamed(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2002 Yu-Gi-Oh! Metal Raiders 1st Edition Dark Hole #LOB-052", Rejected, 0, "", ReasonNoSetOverlap},
		{"2002 Yu-Gi-Oh! LOB 1st Ed Dark Hole #LOB-052", Matched, 21873, "1st Edition", ""},
		// LCKC-EN071 is in Legendary Collection Kaiba and its 2020 reprint, whose
		// date is not its print's: no year settles which.
		{"2018 Yu-Gi-Oh! LCKC Secret Rare Beelze Of The Diabolic Dragons #LCKC-EN071", Ambiguous, 0, "", ReasonPrinting},
		// A set's name with its year, its "The" or both left out.
		{"2022 Yu-Gi-Oh! Tin of the Pharaoh's Gods 1st Edition Dark Magician Girl #MP22-EN268", Matched, 285210, "1st Edition", ""},
		{"2022 Yu-Gi-Oh! Ghosts From the Past 2nd Haunting 1st Edition Red Dragon Archfiend #EN182", Matched, 269583, "1st Edition", ""},
	})
}

// The card's name must be spelled outside the set's: "Legend of Blue-Eyes
// White Dragon #LOB-001" names a set and no card.
func TestYuGiOhReadsNoCardNameOutOfASetName(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2002 Yu-Gi-Oh! Legend Of Blue-Eyes White Dragon 1st Edition #LOB-001", Rejected, 0, "", ReasonNoSetOverlap},
	})
}

// Tags tell products of one number apart: a product's tag must be named
// where another product of its number lacks it, and a tag the title names
// must be the product's.
func TestYuGiOhReadsTheCatalogTags(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2020 Yu-Gi-Oh! Maximum Gold 1st Edition Alternate Art #EN010 Ghost Reaper & Winter Cherries", Matched, 227426, "1st Edition", ""},
		// LED7-EN000's Ultra Rare is the alternate art: the title must say so.
		{"2020 Yu-Gi-Oh! Legendary Duelists Rage of Ra 1st Edition Ultra Rare the Winged Dragon of Ra #LED7-EN000", Ambiguous, 0, "", ReasonVariant},
		{"2020 Yu-Gi-Oh! Legendary Duelists Rage of Ra 1st Edition Alternate Art Ultra Rare the Winged Dragon of Ra #LED7-EN000", Matched, 223693, "1st Edition", ""},
		// No product of JMP-001 is an alternate art.
		{"2002 Yu-Gi-Oh Shonen Jump Promos Alternate Art Blue-Eyes White Dragon #JMP-001", Rejected, 0, "", ReasonVariant},
		// HAC1-EN016 is a Duel Terminal card only: the number says it.
		{"2022 Yu-Gi-Oh! Hidden Arsenal: Chapter 1 1st Edition #EN016 Card Trooper", Matched, 264889, "1st Edition", ""},
		// The 25th Anniversary Ultra Rare of LC01-EN005 is tagged so; the
		// 2010 one is not.
		{"2023 Yu-Gi-Oh Legendary Collection 25th Anniversary Edition Ultra Rare Dark Magician #LC01-EN005", Matched, 491811, "Limited", ""},
		{"2010 Yu-Gi-Oh! LC01 Limited Edition Ultra Rare The Winged Dragon Of Ra #LC01-EN003", Matched, 79081, "Limited", ""},
	})
}

// A product's variant is a tag like any other: RA04-EN106's Platinum Secret
// Rare is the Arkana and the 6th to 9th Arts, and "Arkana" has no promo type.
// A title naming none of them names no product of the number.
func TestYuGiOhReadsTheVariantAsATag(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2025 Yu-Gi-Oh! RA04 1st Edition Platinum Secret Rare Dark Magician #RA04-EN106 CGC 10 GEM MINT", Ambiguous, 0, "", ReasonSeveralCards},
		{"2025 Yu-Gi-Oh! RA04 1st Edition Quarter Century Secret Rare Dark Magician #RA04-EN106 CGC 10 GEM MINT", Ambiguous, 0, "", ReasonSeveralCards},
		{"2025 Yu-Gi-Oh! RA04 1st Edition Platinum Secret Rare Arkana Dark Magician #RA04-EN106 CGC 10 GEM MINT", Matched, 627267, "1st Edition", ""},
		{"2025 Yu-Gi-Oh! RA04 1st Edition Quarter Century Secret Rare Dark Magician Arkana #RA04-EN106 CGC 10 GEM MINT", Matched, 627272, "1st Edition", ""},
		{"2025 Yu-Gi-Oh! RA04 1st Edition 6th Art Platinum Secret Rare Dark Magician #RA04-EN106 CGC 10 GEM MINT", Matched, 627268, "1st Edition", ""},
	})
}

// A product's variant is read even where the name with it is another card's
// whole name: L5DD-ENS04 is the Token sold as "Yusei" (661254), and
// RA03-EN123's art A is "Dark Magician Girl (A)" in both rarities.
func TestYuGiOhReadsAVariantThatSpellsAnotherCardsName(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2023 Yu-Gi-Oh! Legendary 5D's Decks Secret Rare Yusei Token #L5DD-ENS04 PSA 10", Matched, 661254, "1st Edition", ""},
		{"2023 Yu-Gi-Oh! Legendary 5D's Decks 1st Edition Secret Rare Token Yusei #ENS04 PSA 10", Matched, 661254, "1st Edition", ""},
		{"2024 Yu-Gi-Oh! RA03 1st Edition Platinum Secret Rare Dark Magician Girl A #RA03-EN123 PSA 10", Matched, 592812, "1st Edition", ""},
		{"2024 Yu-Gi-Oh! RA03 1st Edition Quarter Century Secret Rare Dark Magician Girl A #RA03-EN123 PSA 10", Matched, 592813, "1st Edition", ""},
		{"2024 Yu-Gi-Oh! Quarter Century Bonanza 1st Edition Platinum Secret Rare Dark Magician Girl (A) #RA03-EN123 PSA 10", Matched, 592812, "1st Edition", ""},
		{"2024 Yu-Gi-Oh! RA03 1st Edition Platinum Secret Rare Dark Magician Girl #RA03-EN123 PSA 10", Ambiguous, 0, "", ReasonSeveralCards},
	})
}

// The catalog lists the Legendary Duelists cards with no colour beside their
// coloured prints; the card is printed in colours alone, so the colourless
// product is a listing, not a print, and no title names it.
func TestYuGiOhTakesNoColourlessCardBesideColouredOnes(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2022 Yu-Gi-Oh! LDS3 1st Edition Ultra Rare Apprentice Illusion Magician #LDS3-EN087 PSA 9 MINT", Ambiguous, 0, "", ReasonVariant},
		{"2022 Yu-Gi-Oh! LDS3 Red 1st Edition Ultra Rare Apprentice Illusion Magician #LDS3-EN087 PSA 9 MINT", Matched, 276721, "1st Edition", ""},
		// One colour beside a plain product is two prints: BLC1's Silver. A
		// title naming no colour names neither, the Silver by its word.
		{"2024 Yu-Gi-Oh! Battles of Legend Chapter 1 1st Edition Ultra Rare Dogoran The Mad Flame Kaiju #BLC1-EN033 PSA 10", Ambiguous, 0, "", ReasonVariant},
		{"2024 Yu-Gi-Oh! Battles of Legend Chapter 1 1st Edition Silver Ultra Rare Dogoran The Mad Flame Kaiju #BLC1-EN033 PSA 10", Matched, 538666, "1st Edition", ""},
		// A tagged product beside colours is a print: MGED-EN141's Original Art.
		{"2021 Yu-Gi-Oh! Maximum Gold El Dorado 1st Edition Original Art Rare Firewall Dragon #MGED-EN141 PSA 10", Matched, 254481, "1st Edition", ""},
		{"2021 Yu-Gi-Oh! Maximum Gold El Dorado 1st Edition Teal Original Art Rare Firewall Dragon #MGED-EN141 PSA 10", Matched, 254481, "1st Edition", ""},
		// A tagged colourless product is a listing too where two or more
		// coloured products carry its tags: DLCS-EN006's Alternate Art beside
		// the Blue, Green and Purple Alternate Arts.
		{"2021 Yu-Gi-Oh! Dragons of Legend The Complete Series 1st Edition Alternate Art Ultra Rare Dark Magician Girl the Dragon Knight #DLCS-EN006 PSA 10", Ambiguous, 0, "", ReasonVariant},
		{"2021 Yu-Gi-Oh! Dragons of Legend The Complete Series 1st Edition Alternate Art Blue Ultra Rare Dark Magician Girl the Dragon Knight #DLCS-EN006 PSA 10", Matched, 222248, "1st Edition", ""},
	})
}

// A title silent on a tag is not the product without it where another of the set, number and rarity carries the
// first one's tags and that tag too, even where the first one is tagged: BLC1-EN021 is an Alternate Art and an
// Alternate Art Silver, DLCS-EN006 a Blue and an Alternate Art Blue.
func TestYuGiOhTakesNoTaggedCopyBesideOneTaggedMore(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2024 Yu-Gi-Oh! Battles of Legend Chapter 1 1st Edition Ultra Rare Cyber Dragon #BLC1-EN021 PSA 10", Ambiguous, 0, "", ReasonVariant},
		{"2024 Yu-Gi-Oh! Battles of Legend Chapter 1 1st Edition Silver Ultra Rare Cyber Dragon #BLC1-EN021 PSA 10", Matched, 538654, "1st Edition", ""},
		{"2024 Yu-Gi-Oh! Battles of Legend Chapter 1 1st Edition Ultra Rare Number 39: Utopia #BLC1-EN039 PSA 10", Ambiguous, 0, "", ReasonVariant},
		{"2021 Yu-Gi-Oh! Dragons of Legend The Complete Series 1st Edition Blue Ultra Rare Dark Magician Girl the Dragon Knight #DLCS-EN006", Ambiguous, 0, "", ReasonVariant},
		{"2021 Yu-Gi-Oh! DLCS 1st Edition Blue Ultra Rare Dark Magician Girl the Dragon Knight #DLCS-EN006", Ambiguous, 0, "", ReasonVariant},
		{"2021 Yu-Gi-Oh! DLCS 1st Edition Alternate Art Ultra Rare Dark Magician Girl the Dragon Knight #DLCS-EN006 PSA 10", Ambiguous, 0, "", ReasonVariant},
		{"2021 Yu-Gi-Oh! Dragons of Legend The Complete Series 1st Edition Blue Alternate Art Ultra Rare Dark Magician Girl the Dragon Knight #DLCS-EN006", Matched, 222248, "1st Edition", ""},
	})
}

// "Overframe" is no tag of the catalog: a title saying it names no product.
func TestYuGiOhRefusesOverframe(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2026 Yu-Gi-Oh! MAMO 1st Edition Overframe Ultra Rare Dark Magical Curtain #MAMO-EN003 CGC 10 GEM MINT", Ambiguous, 0, "", ReasonVariant},
	})
}

// A print and its reprint share number, name and rarity (Legendary Collection 1 and its 25th Anniversary Edition,
// Retro Pack and its 2020 Date Reprint): the title tells them apart by the reprint's words, or by a year near one
// set's release and not the other's.
func TestYuGiOhTellsAPrintFromItsReprint(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		// A year near the reprint's names it, whichever set the words name.
		{"2023 Yu-Gi-Oh! LC01 Limited Edition Ultra Rare The Winged Dragon Of Ra #LC01-EN003 CGC 9 MINT", Matched, 491807, "Limited", ""},
		{"2018 Yu-Gi-Oh! LC01 Limited Edition Ultra Rare The Winged Dragon Of Ra #LC01-EN003 CGC 9 MINT", Matched, 79081, "Limited", ""},
		{"2024 Yu-Gi-Oh RP01 Kaibaman #RP01-EN095 PSA 9", Matched, 564242, "Unlimited", ""},
		{"2024 Yu-Gi-Oh Retro Pack 1 Kaibaman #RP01-EN095 PSA 9", Matched, 564242, "Unlimited", ""},
		{"2021 Yu-Gi-Oh! King of Games Yugi's Legendary Decks Unlimited Ultra Rare Left Leg Of The Forbidden One #YGLD-ENA19 PSA 10", Matched, 615934, "Unlimited", ""},
		{"2015 Yu-Gi-Oh! King of Games Yugi's Legendary Decks Unlimited Ultra Rare Left Leg Of The Forbidden One #YGLD-ENA19 PSA 10", Matched, 108221, "Unlimited", ""},
		// A slab older than the later print by more than a year is the earlier
		// print, though a date is untrusted: no 2018 slab is a 2020 Date
		// Reprint, and no 2004 one a 25th Anniversary Edition.
		{"2018 Yu-Gi-Oh! LCKC 1st Edition Secret Rare Beelze Of The Diabolic Dragons #LCKC-EN071", Matched, 161997, "1st Edition", ""},
		{"2010 Yu-Gi-Oh! LC01 Limited Edition Ultra Rare The Winged Dragon Of Ra #LC01-EN003 CGC 9 MINT", Matched, 79081, "Limited", ""},
		{"2023 Yu-Gi-Oh! Legendary Collection 25th Anniversary Edition Ultra Rare #EN003 The Winged Dragon Of Ra - PSA GEM MT 10", Matched, 491807, "Limited", ""},
		{"2024 Yu-Gi-Oh! Retro Pack #EN001 Blue-Eyes White Dragon - PSA MINT 9", Matched, 564148, "Unlimited", ""},
		{"2008 Yu-Gi-Oh! Retro Pack #EN001 Blue-Eyes White Dragon - PSA MINT 9", Matched, 78071, "Unlimited", ""},
		{"2024 Yu-Gi-Oh! Light of Destruction Unlimited Secret Rare Honest #LODT-EN001 PSA 10", Matched, 562177, "Unlimited", ""},
		{"2021 Yu-Gi-Oh! Light of Destruction Unlimited Secret Rare Honest #LODT-EN001 PSA 10", Ambiguous, 0, "", ReasonYear},
		// The set phrase inside the reprint's loses to it.
		{"2024 Yu-Gi-Oh! Retro Pack 2020 Date Reprint Kaibaman #RP01-EN095 PSA 9", Matched, 564242, "Unlimited", ""},
		{"Yu-Gi-Oh! Retro Pack 2020 Date Reprint Kaibaman #RP01-EN095 PSA 9", Matched, 564242, "Unlimited", ""},
		// The worldwide Metal Raiders is dated with the North American one: a
		// year near the 25th Anniversary Edition's does not settle it, a year
		// long before that does.
		{"2004 Yu-Gi-Oh! MRD Unlimited Summoned Skull #MRD-EN003 PSA 9", Matched, 476241, "Unlimited", ""},
		{"2023 Yu-Gi-Oh! MRD Unlimited Summoned Skull #MRD-EN003 PSA 9", Ambiguous, 0, "", ReasonYear},
		{"2004 Yu-Gi-Oh! Metal Raiders Worldwide English #EN003 Summoned Skull - PSA MINT 9", Matched, 476241, "Unlimited", ""},
	})
}

func TestYuGiOhHoldsANameOnlyOneTwinSpellsToTheYear(t *testing.T) {
	// A name only one twin print spells names it unless the year names the
	// other: MRD-EN018 is "Black Skull Dragon" in the 25th Anniversary Edition
	// only, and graders label the worldwide "B. Skull Dragon" with 2002.
	y := yuGiOh(t)
	for _, tt := range []struct {
		title   string
		year    int
		status  Status
		product int64
	}{
		{"Yu-Gi-Oh! MRD Ultra Rare Unlimited Black Skull Dragon CGC 3", 2023, Matched, 486257},
		{"Yu-Gi-Oh! MRD Ultra Rare Unlimited Black Skull Dragon CGC 3", 2002, Ambiguous, 0},
		{"Yu-Gi-Oh! MRD Ultra Rare Unlimited B. Skull Dragon CGC 3", 2002, Matched, 476288},
	} {
		r := yuGiOhRow(tt.title)
		r.Number, r.Year = "MRD-EN018", tt.year
		got := y.Match(r)
		if got.Status != tt.status || got.ProductID != tt.product || got.Status == Ambiguous && got.Reason != ReasonYear {
			t.Errorf("%q in %d: %s %d %s, want %s %d", tt.title, tt.year, got.Status, got.ProductID, got.Reason,
				tt.status, tt.product)
		}
	}
}

// A region in either number the row carries is that region's print: the
// house's number without it does not replace the title's, and two numbers
// with different region letters are different prints.
func TestYuGiOhReadsTheRegionOfEitherNumber(t *testing.T) {
	y := yuGiOh(t)
	for _, tt := range []struct {
		title, stated string
		status        Status
		product       int64
		reason        string
	}{
		{"2021 Yu-Gi-Oh! DAMA Starlight Stardust Dragon #DAMA-JP100 PSA 9 MINT", "DAMA100", Rejected, 0, ReasonLanguage},
		{"2021 Yu-Gi-Oh! DAMA Starlight Stardust Dragon #DAMA-KR100 PSA 9 MINT", "DAMA100", Rejected, 0, ReasonLanguage},
		{"2021 Yu-Gi-Oh! DAMA Starlight Stardust Dragon #DAMA-AE100 PSA 9 MINT", "DAMA100", Rejected, 0, ReasonLanguage},
		{"2021 Yu-Gi-Oh! DAMA Starlight Stardust Dragon #DAMA-DE100 PSA 9 MINT", "DAMA100", Rejected, 0, ReasonLanguage},
		{"2021 Yu-Gi-Oh! DAMA Starlight Stardust Dragon #DAMA-SP100 PSA 9 MINT", "DAMA100", Rejected, 0, ReasonLanguage},
		{"2021 Yu-Gi-Oh! DAMA Starlight Stardust Dragon #DAMA-FR100 PSA 9 MINT", "DAMA100", Rejected, 0, ReasonLanguage},
		{"2021 Yu-Gi-Oh! DAMA 1st Edition Starlight Stardust Dragon #DAMA-EN100 PSA 9 MINT", "DAMA100", Matched, 245854, ""},
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Ed Dark Hole #LOB-G052 BGS 8", "LOB52", Rejected, 0, ReasonLanguage},
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #LOB-G001 PSA 9", "001", Rejected, 0, ReasonLanguage},
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #LOB-G001 PSA 9", "LOB-001", Rejected, 0, ReasonLanguage},
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #LOB-001 PSA 9", "LOB-G001", Rejected, 0, ReasonLanguage},
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #LOB-001 PSA 9", "LOB-JP001", Rejected, 0, ReasonLanguage},
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #LOB-001 PSA 9", "LOB-E001", Ambiguous, 0, ReasonNumberMismatch},
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #LOB-001 PSA 9", "LOB-EN001", Ambiguous, 0, ReasonNumberMismatch},
		// The house's fuller number is read: SDK-001 is no card of LOB.
		{"2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #001 PSA 9 MINT", "SDK-001", Rejected, 0, ReasonNoSetOverlap},
		// A title number without region letters, a stated number in another
		// language's region the catalog does not hold: no English match.
		{"2021 Yu-Gi-Oh! DAMA Starlight Rare Stardust Dragon #DAMA100 PSA 9 MINT", "DAMA-JP100", Rejected, 0, ReasonLanguage},
		{"2021 Yu-Gi-Oh! DAMA Starlight Rare Stardust Dragon #DAMA100 PSA 9 MINT", "DAMA-KR100", Rejected, 0, ReasonLanguage},
		{"2021 Yu-Gi-Oh! DAMA Starlight Rare Stardust Dragon #DAMA100 PSA 9 MINT", "DAMA-DE100", Rejected, 0, ReasonLanguage},
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #001 PSA 9", "LOB-G001", Rejected, 0, ReasonLanguage},
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #001 PSA 9", "LOB-JP001", Rejected, 0, ReasonLanguage},
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #001 PSA 9", "LOB-F001", Rejected, 0, ReasonLanguage},
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #LOB1 PSA 9", "LOB-G001", Rejected, 0, ReasonLanguage},
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #LOB001 PSA 9", "LOB-JP001", Rejected, 0, ReasonLanguage},
		{"2008 Yu-Gi-Oh! The Duelist Genesis 1st Edition Ultimate Rare Stardust Dragon #TDGS040 PSA 9", "TDGS-JP040", Rejected, 0, ReasonLanguage},
		{"2008 Yu-Gi-Oh! The Duelist Genesis 1st Edition Ultimate Rare Stardust Dragon #TDGS040 PSA 9", "TDGS-SP040", Rejected, 0, ReasonLanguage},
		{"2008 Yu-Gi-Oh! The Duelist Genesis 1st Edition Ultimate Rare Stardust Dragon #TDGS040 PSA 9", "TDGS-DE040", Rejected, 0, ReasonLanguage},
		{"2008 Yu-Gi-Oh! The Duelist Genesis 1st Edition Ultimate Rare Stardust Dragon #TDGS040 PSA 9", "TDGS040", Matched, 58518, ""},
		// Letters inside a set code are no region: SP13 is Star Pack 2013,
		// YSKR Kaiba Reloaded.
		{"2013 Yu-Gi-Oh! Star Pack 2013 1st Edition Common Zubaba Knight #SP13-EN001 PSA 10", "SP13001", Matched, 77475, ""},
		{"2013 Yu-Gi-Oh! Starter Deck Kaiba Reloaded 1st Edition Ultimate Rare Blue-Eyes White Dragon #YSKR-EN001 PSA 10", "YSKR001", Matched, 77739, ""},
		// The catalog holds the World Championship JPP prints, as English: a
		// stated "JPP01" names no language, and the set words decide.
		{"2018 Yu-Gi-Oh! World Championship 2018 Parallel Rare Blue-Eyes White Dragon #2018-JPP01 PSA 10", "JPP01", Rejected, 0, ReasonNoSetOverlap},
		{"2018 Yu-Gi-Oh! World Championship JPP Cards Parallel Rare Blue-Eyes White Dragon #2018-JPP01 PSA 10", "JPP01", Matched, 178044, ""},
		// A number written without its region reaches no European print.
		{"2002 Yu-Gi-Oh! Magic Ruler 1st Edition Mammoth Graveyard #MRL104 PSA 9", "", Unmatched, 0, ReasonNoCard},
		{"2002 Yu-Gi-Oh! Magic Ruler 1st Edition #MRL-104 Mammoth Graveyard - PSA MINT 9", "", Unmatched, 0, ReasonNoCard},
	} {
		in := row(tt.title)
		in.Number = tt.stated
		got := y.Match(in)
		if got.Status != tt.status || got.ProductID != tt.product || got.Reason != tt.reason {
			t.Errorf("%q (%s): got %s %d %q, want %s %d %q", tt.title, tt.stated, got.Status, got.ProductID, got.Reason, tt.status, tt.product, tt.reason)
		}
	}
}

// WJMP-JP018 is the Japanese print the catalog holds: its number says so,
// and a title matches it with or without the word.
func TestYuGiOhReadsAProductsRegionAsItsLanguage(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2011 Yu-Gi-Oh! Miscellaneous Promotional Cards Magi Magi Magician Gal #WJMP-JP018 PSA 10", Matched, 606744, "1st Edition", ""},
		{"2011 Yu-Gi-Oh! Japanese Miscellaneous Promotional Cards Magi Magi Magician Gal #WJMP-JP018 PSA 10", Matched, 606744, "1st Edition", ""},
		{"2011 Yu-Gi-Oh! Korean Miscellaneous Promotional Cards Magi Magi Magician Gal #WJMP-JP018 PSA 10", Rejected, 0, "", ReasonLanguage},
	})
}

// "Promo" is explained only by a promotion product - of a set the catalog
// types as one, of a set handed out by nature (PromoSets), or tagged as one -
// and names the promotion copy where the number has one.
func TestYuGiOhReadsPromoOnlyOfAPromo(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2002 Yu-Gi-Oh! Starter Deck Yugi Unlimited Promo Summoned Skull #SDY-004 PSA 9", Ambiguous, 0, "", ReasonVariant},
		{"2002 Yu-Gi-Oh! Starter Deck Yugi Sample Promo Summoned Skull #SDY-004 PSA 8", Matched, 228257, "Unlimited", ""},
		// Nor is a title naming no promotion the pack card beside its Sample
		// Promo: the houses leave the copy out.
		{"2002 Yu-Gi-Oh! Starter Deck Yugi Unlimited Summoned Skull #SDY-004 PSA 9", Ambiguous, 0, "", ReasonVariant},
		{"2026 Yu-Gi-Oh! RA05 1st Edition Promo Ultra Rare Raigeki #RA05-EN110 CGC 10", Ambiguous, 0, "", ReasonVariant},
		// A Starter Deck is sold, not handed out.
		{"2003 Yu-Gi-Oh! Promo Starter Deck Joey 1st Edition Ultra Rare Holofoil #SDJ-001 Red-Eyes Black Dragon - PSA MINT 9", Ambiguous, 0, "", ReasonUnexplained},
		{"2002 Yu-Gi-Oh! Dark Duel Stories Promo Prismatic Secret Rare #001 Blue-Eyes White Dragon", Matched, 22940, "Unlimited", ""},
		// Sets handed out by nature: a tournament pack, a video game's cards,
		// a binder's, a guide book's.
		{"2002 Yu-Gi-Oh! Promo Tournament Pack 1 White Hole #TP1-005 PSA 9", Matched, 22964, "Unlimited", ""},
		{"2003 Yu-Gi-Oh! Promo Game Boy Advance Secret Rare Obelisk the Tormentor #002 PSA 10", Matched, 156037, "Unlimited", ""},
		{"2003 Yu-Gi-Oh! Promo Duelists of the Roses #002 Beta The Magnet Warrior - PSA EX-MT 6", Matched, 22952, "Unlimited", ""},
		{"2006 Yu-Gi-Oh! Promo Ultimate Edition 2 Dragon Master Knight #UE02-EN001", Matched, 26172, "Limited", ""},
		{"2003 Yu-Gi-Oh! Promo Duel Master's Guide #DMG-001 Dark Paladin – PSA NM-MT 8", Matched, 25366, "Limited", ""},
	})
}

// The promo sets of the data are the catalog's sets, by code and name.
func TestYuGiOhPromoSetsAreTheCatalogs(t *testing.T) {
	y := yuGiOh(t)
	for _, code := range []string{"TP1", "OP07", "GBI", "DOR", "UE02"} {
		if !y.promoSets[code] {
			t.Errorf("%s is not among the promo sets", code)
		}
	}
	if y.promoSets["SDJ"] {
		t.Error("Starter Deck: Joey is a promo set")
	}
}

// The Duel Terminal rarities are named in the houses' words.
func TestYuGiOhReadsTheDuelTerminalRarities(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2009 Yu-Gi-Oh! Duel Terminal 1 #EN031 Brionac, Dragon of the Ice Barrier - PSA 9", Matched, 80926, "Limited", ""},
		{"2009 Yu-Gi-Oh! Duel Terminal 1 Ultra Parallel Rare #EN031 Brionac, Dragon of the Ice Barrier - PSA 9", Matched, 80926, "Limited", ""},
		{"2009 Yu-Gi-Oh! Duel Terminal 1 Super Parallel Rare #EN031 Brionac, Dragon of the Ice Barrier - PSA 9", Ambiguous, 0, "", ReasonVariant},
	})
}

// A reject or oddity word inside the card's own name does not reject.
func TestYuGiOhReadsARejectWordInACardName(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2014 Yu-Gi-Oh! Dragons of Legend 1st Edition Super Rare Pair Cycroid #DRLG-EN019", Matched, 82573, "1st Edition", ""},
		{"2009 Yu-Gi-Oh! Raging Battle 1st Edition Proof of Powerlessness #RGBT-EN076", Matched, 31919, "1st Edition", ""},
		{"2025 Yu-Gi-Oh! Duelist's Advance 1st Edition Shipping Error #DUAD-EN079", Matched, 639416, "1st Edition", ""},
		// The name's other spellings too: "Dark Hex-Sealed Fusion" with no "The".
		{"2005 Yu-Gi-Oh! Flaming Eternity 1st Edition Dark Hex-Sealed Fusion #FET-EN028 PSA 10", Matched, 23504, "1st Edition", ""},
		{"2014 Yu-Gi-Oh! Dragons of Legend 1st Edition Super Rare Pair Cycroid #DRLG-EN019 Error", Rejected, 0, "", ReasonVariant},
	})
}

// Each word gate holds wherever the word stands and whatever the product.
func TestYuGiOhReadsEveryWordThroughTheGates(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		// A word after the grade is read as the body's.
		{"2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #LOB-001 PSA 10 Reprint", Ambiguous, 0, "", ReasonUnexplained},
		// A foil word explains no Rare or Common.
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Holofoil Pot Of Greed #LOB-119", Ambiguous, 0, "", ReasonUnexplained},
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Ultra Rare Holofoil #LOB-120 Right Leg Of The Forbidden One", Matched, 22352, "1st Edition", ""},
		// "North American" explains no European print.
		{"2002 Yu-Gi-Oh! Magic Ruler European North American 1st Edition Mammoth Graveyard #MRL-E104", Ambiguous, 0, "", ReasonUnexplained},
		// An altered card is not the card.
		{"2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #LOB-001 PSA 10 Altered", Rejected, 0, "", ReasonVariant},
	})
}

// A product TCGplayer does not sell is named but never matched, and its
// siblings are not it.
func TestYuGiOhDoesNotFileAProductTCGplayerDoesNotSell(t *testing.T) {
	y := yuGiOh(t)
	if !slices.ContainsFunc(y.byNumber["mrle85"], func(c *yugiohCard) bool { return c.product == 0 }) {
		t.Fatal("MRL-E085 is not indexed without a product")
	}
	checkYuGiOh(t, y, []yuGiOhCase{
		{"2002 Yu-Gi-Oh! Magic Ruler European 1st Edition Giant Germ #MRL-E085", Unmatched, 0, "", ReasonNoCard},
	})
}

// A name the title spells that another card of the number holds whole
// names neither: LOD-050 is "Luster Dragon #2", and also "Luster Dragon".
func TestYuGiOhRefusesANameAnotherCardOfTheNumberHolds(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2003 Yu-Gi-Oh Legacy of Darkness 1st Edition Luster Dragon #LOD50", Ambiguous, 0, "", ReasonSeveralCards},
		{"2003 Yu-Gi-Oh Legacy of Darkness 1st Edition Luster Dragon #2 #LOD-050", Matched, 22166, "1st Edition", ""},
	})
}

// The houses spell some names otherwise: the name the card was renamed to,
// no "The", "No." for "Number". A longer name wins over one inside it.
func TestYuGiOhReadsTheNamesSpellings(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1st Edition Red Eyes Black Dragon #LOB-070", Matched, 22341, "1st Edition", ""},
		{"2003 Yu-Gi-Oh! Game Boy Advance Secret Rare Winged Dragon Of Ra #GBI-003", Matched, 156038, "Unlimited", ""},
		{"2026 Yu-Gi-Oh! Rarity Collection 5 1st Edition Starlight Rare No. 99 Utopia Dragonar #RA05-EN144", Matched, 687319, "1st Edition", ""},
		{"2020 Yu-Gi-Oh! 1st Edition Maximum Gold #EN003 Red-Eyes Black Dragon", Matched, 227416, "1st Edition", ""},
	})
}

// A number written with no "#", three digits alone, is read where the house
// states none and it is the only one.
func TestYuGiOhReadsABareNumber(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2002 Yu-Gi-Oh! Mrd-Metal Raiders 1st Edition 013 Armored Zombie – PSA GEM MT 10", Matched, 21755, "1st Edition", ""},
		{"2002 Yu-Gi-Oh! Mrd-Metal Raiders 1st Edition 013 014 Armored Zombie – PSA GEM MT 10", Unmatched, 0, "", ReasonNoCard},
	})
}

// A card name holding a grader's word is not read for a grader: Alt states
// PSA in its column, and "Ace" is Sky Striker's.
func TestYuGiOhReadsNoGraderOutOfACardName(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2018 Yu-Gi-Oh! OTS Tournament Pack 8 Sky Striker Ace - Kagari #OP08-EN002", Matched, 174405, "Unlimited", ""},
	})
}

// Every word must be explained; a "Reprint" or a misprint is not the card,
// and a serial-numbered copy is left ambiguous for its variant.
func TestYuGiOhRefusesWhatItCannotSettle(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2017 Yu-Gi-Oh! Metal Raiders Reprint Kuriboh #MRD-071", Ambiguous, 0, "", ReasonUnexplained},
		{"2002 Yu-Gi-Oh! Metal Raiders 1st Edition Kuriboh #MRD-071 Error", Rejected, 0, "", ReasonVariant},
		{"2026 Yu-Gi-Oh! Magnificent Monsters 1st Edition Grand Master Rare Dark Magician the Pharaoh's Servant " +
			"#MAMOEN001 /100", Ambiguous, 0, "", ReasonVariant},
		{"2002 Yu-Gi-Oh! Metal Raiders 1st Edition Kuriboh #MRD-071 PSA 10 Signed", Rejected, 0, "", ReasonVariant},
	})
}

func TestYuGiOhRejectsWhatIsNotACard(t *testing.T) {
	checkYuGiOh(t, yuGiOh(t), []yuGiOhCase{
		{"2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1st Edition Booster Box", Rejected, 0, "", ReasonNonSetProduct},
		{"Lot of 32 Yu-Gi-Oh Cards Including The Five Pieces of Exodia (210)", Rejected, 0, "", ReasonNonSetProduct},
		{"2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1st Edition #LOB-120 #LOB-121 Exodia Legs", Rejected, 0, "", ReasonNonSetProduct},
	})
}

// The house's stated number replaces a title's that names no card, and two
// numbers naming different cards are the house's fields disagreeing.
func TestYuGiOhReadsTheStatedNumber(t *testing.T) {
	y := yuGiOh(t)
	for _, tt := range []struct {
		title, stated string
		status        Status
		product       int64
		reason        string
	}{
		// Fanatics cuts its stated number.
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Pot Of Greed #LOB-119 PSA 9 MINT", "119", Matched, 22310, ""},
		{"2003 Yu-Gi-Oh! Tournament Pack 4 Megamorph #TP4-003 PSA 8 NM-MT", "003", Matched, 22774, ""},
		{"2012 Yu-Gi-Oh! Gold Series Haunted Mine Ghost Rare Mystical Space Typhoon PSA 5 EX", "EN038", Matched, 59765, ""},
		{"2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Pot Of Greed #LOB-119 PSA 9 MINT", "LOB-053", Ambiguous, 0, ReasonNumberMismatch},
	} {
		in := row(tt.title)
		in.Number = tt.stated
		got := y.Match(in)
		if got.Status != tt.status || got.ProductID != tt.product || got.Reason != tt.reason {
			t.Errorf("%q (%s): got %s %d %q, want %s %d %q", tt.title, tt.stated, got.Status, got.ProductID, got.Reason, tt.status, tt.product, tt.reason)
		}
	}
}

// A printing the site's own call resolves to another printing, or to none,
// is not stored.
func TestYuGiOhStoresOnlyWhatTheSiteResolves(t *testing.T) {
	y := yuGiOh(t)
	at := slices.IndexFunc(y.byNumber["tdgsen40"], func(c *yugiohCard) bool { return c.product == 57793 })
	if at < 0 {
		t.Fatal("TDGS-EN040's Ghost Rare is not indexed")
	}
	chosen := *y.byNumber["tdgsen40"][at]
	card := *chosen.card
	card.FoilUUIDs = maps.Clone(card.FoilUUIDs)
	card.FoilUUIDs["1stedition"] = "another printing"
	chosen.card = &card
	got := printedAs(y.backend, Verdict{}, chosen.product, chosen.card, "1st Edition")
	if got.Status != Ambiguous || got.Reason != ReasonPrinting {
		t.Errorf("got %s %s %d, want ambiguous printing", got.Status, got.Reason, got.ProductID)
	}
	undoctored := y.byNumber["tdgsen40"][at]
	got = printedAs(y.backend, Verdict{}, undoctored.product, undoctored.card, "1st Edition")
	if got.Status != Matched {
		t.Errorf("the undoctored product: got %s %s, want matched", got.Status, got.Reason)
	}
}

func TestYuGiOhNumberWords(t *testing.T) {
	y := yuGiOh(t)
	for number, want := range map[string]string{
		"FOTB-EN018": "fotben18", "FOTBEN18": "fotben18", "LOB-000": "lob0", "#000": "0", "YGLD-ENTKN": "ygldentkn", "": "",
	} {
		got := yugiohNumberWords(number)
		if got != want {
			t.Errorf("yugiohNumberWords(%q) = %q, want %q", number, got, want)
		}
	}
	for _, tt := range []struct {
		a, b string
		same bool
	}{
		{"LOB-007", "007", true}, {"TP4-003", "003", true}, {"FOTB-EN016", "EN016", true}, {"GLAS-EN036", "GLAS36", true},
		{"LOB-007", "MRL-007", false}, {"LOB-017", "007", false}, {"LOB-119", "LOB-053", false},
		// Region letters on both sides tell two prints apart.
		{"LOB-001", "LOB-G001", false}, {"LOB-001", "LOB-JP001", false}, {"LOB-001", "LOB-E001", false},
		{"LOB-001", "LOB-EN001", false}, {"DAMA-JP100", "DAMA-EN100", false}, {"EN016", "FOTB-EN016", true},
	} {
		got := y.sameYugiohNumber(tt.a, tt.b)
		if got != tt.same {
			t.Errorf("sameYugiohNumber(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.same)
		}
	}
}

// Every rarity and edition wording names one the catalog has: NewYuGiOh
// refuses data that does not.
func TestYuGiOhRaritiesAreTheCatalogs(t *testing.T) {
	y := yuGiOh(t)
	for phrase, rarities := range y.rarities {
		for _, rarity := range rarities {
			if !slices.Contains(y.backend.Rarities, rarity) {
				t.Errorf("%q names %q, which the catalog does not have", phrase, rarity)
			}
		}
	}
	for phrase, edition := range y.editions {
		if !slices.Contains([]string{"1st Edition", "Unlimited", "Limited"}, edition) {
			t.Errorf("%q names the edition %q", phrase, edition)
		}
	}
}

func TestYuGiOhGolden(t *testing.T) {
	runGolden(t, matcher.GameYuGiOh, yuGiOh(t).Match)
}

// A title carrying a serial number is left ambiguous for its variant,
// listing the product the rest of it names.
func TestYuGiOhDoesNotMatchASerialNumberedCopy(t *testing.T) {
	got := yuGiOh(t).Match(row("2008 Yu-Gi-Oh! TDGS 1st Edition Ghost Rare Stardust Dragon #TDGS-EN040 /100 PSA 10"))
	if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, []int64{57793}) {
		t.Errorf("got %s %s %v, want ambiguous variant [57793]", got.Status, got.Reason, got.Candidates)
	}
}

// A stated number that disagrees with the title's is answered through
// disagreement: where both numbers name no card, the row has none.
func TestYuGiOhAnswersANumberMismatchThroughDisagreement(t *testing.T) {
	stated := row("2008 Yu-Gi-Oh! TDGS 1st Edition Ghost Rare Stardust Dragon #ZZZZ-EN999 PSA 10")
	stated.Number = "YYYY-EN998"
	got := yuGiOh(t).Match(stated)
	if got.Status != Unmatched || got.Reason != ReasonNoCard {
		t.Errorf("got %s %s %v, want unmatched no_card", got.Status, got.Reason, got.Candidates)
	}
}

// The twin sets twin_sets_shared finds are the ones a card fewer or a card
// more finds too, so one datastore fix neither splits twins nor joins others.
func TestYuGiOhTwinsHoldACardEitherWay(t *testing.T) {
	y := yuGiOh(t)
	var vocabulary yugiohWords
	err := readData("data/yugioh_words.json", &vocabulary)
	if err != nil {
		t.Fatal(err)
	}
	shared := vocabulary.TwinSetsShared
	if len(y.twins) == 0 {
		t.Fatal("no twin sets found")
	}
	for other := shared - 1; other <= shared+2; other++ {
		got := y.twinsSharing(other)
		if !maps.EqualFunc(got, y.twins, slices.Equal) {
			t.Errorf("twins sharing %d cards are not those sharing %d: %v, want %v", other, shared, got, y.twins)
		}
	}
}
