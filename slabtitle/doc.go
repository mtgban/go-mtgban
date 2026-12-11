// Package slabtitle reads the titles auction houses give graded cards and
// matches them to a card and printing in a game's catalog.
//
// The houses write one shape:
//
//	2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5 GEM MINT
//	year game    set                  finish       name     no. grader grade label
//
// Parse splits a title into those pieces without looking at a catalog. A
// per-game matcher (Gundam, Lorcana, Magic, OnePiece, Pokemon, Riftbound and
// YuGiOh, the games Games answers) then finds the card: New builds the
// matcher of a game, and Version answers the matcher version its verdicts
// are stored under. The gates every game repeats run once, in run
// (runner.go); what the matchers share besides (the data files, word
// spelling, the slab, the stated number and year) is in shared.go.
// SPECIFICATIONS.md §2.8 describes the stages, and ADR-0009 why titles are
// read here and not through matcher's Match. A wrong card under a real price
// is worse than no row, so a matcher answers Matched only when one card and
// one printing are left, confirmed through Match; anything else is
// Ambiguous, Rejected or Unmatched, with the reason kept.
//
// A house may state a collector number and a year beside its title
// (Row.Number, Row.Year). The stated year replaces the title's for the
// near-year rule. The stated number supplies a number the title lacks, or
// replaces one that names no card. Where it disagrees with a title number
// that names a card, or with a number the title carries without a "#", two
// of the house's own fields disagree and the row is Ambiguous with
// ReasonNumberMismatch (number_mismatch), unless both numbers end the same
// unmatched way for another reason, which is then the reason kept. A store's
// wording with a digit ("2-Pack") is not a number the title carries, nor the
// wording of a series a promo set's cards are sold in ("First Partner
// Illustration S1", Pokemon), though a card outside the series it names
// disagrees as a number would; that check is the house reading's only, and
// the marketplace reading holds a card to its number, not to the series its
// title names. Nor is a plausible print year (1995 to the year after the
// catalog's latest set), but only where the title opened with no year or the
// word is the house's stated year.
//
// Some wordings only the houses write ("Sword & Shield GO" for Pokemon GO,
// "Sun & Moon" alone for SM Base Set: Pokemon's house_aliases and
// house_era_sets) are read in the house reading only, which reads a title
// holding one with and without them and takes the match only one makes; two
// readings matching different products leave the title ambiguous
// (several_cards), and one product in two printings open on its printing. An
// era alone reads exactly as the title naming the era's first set would,
// except that a card of the same name and number in another expansion of the
// era leaves the title ambiguous among them; a copy in a set that is no
// expansion (a Prize Pack's, a deck's) is decided as for the set's name.
// The houses' harmless words ("English", "FUR" on a Futuristic Rare, a tin a
// catalog promo type names on a card sold as one product) and their reject
// phrases ("Action Flipz") are read in the house reading only too, as are a
// series number they write after a series' wording ("Pikachu Rare #28
// Pikachu #50", "Play! Prize Pack #7"), the series' and no second card's,
// a range of numbers ("#1-30"), refused as several cards, and a promo box's
// shorter name ("Tech Sticker" for the Tech Sticker Collection), read as the
// box's, the title of the box a promo came in ("Paldea Adventure Chest"),
// explained on any promo, whatever box held it, that is the one product of
// its set and number with no other numbered product of its name and number in
// any set and was not given out only at an event (the set, name and number
// fix the card; the box's title picks none), and a finish they
// leave unnamed (Cosmos Holo), or name in their own words ("Cosmos"), on a
// product sold only in foil printings that is the one of its set and number,
// with no other numbered product of its name and number in any set (a copy
// under another name, or with no number, is not seen). So are the words they
// name a variant by besides the shared ones ("Pokemon Center Elite Trainer
// Box", "ETB Center": Pokemon's house_variant_words).
//
// A game may have a second reading, for the titles sellers write on a
// marketplace, where nothing is stated beside the title (market.go):
// NewMarketplace builds its matcher for listings and NewMarketplaceProduct
// makes, from that matcher, the one for the marketplace's own product records
// (ProductRow), reading through the same index.
// MarketplaceGames answers the games with one. Its version,
// MarketplaceVersion, is ebay-<game>-<n>, a family apart from the house
// reading's, and it keeps golden tables of its own.
package slabtitle
