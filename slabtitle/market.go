package slabtitle

import (
	"fmt"
	"maps"
	"slices"

	"github.com/mtgban/go-mtgban/matcher"
)

// KindListing is the row kind a marketplace listing is matched under.
const KindListing = "listing"

// ProductRow is a marketplace's own record of a card: no copy, so no slab.
type ProductRow struct {
	ID                                         string // the marketplace's product id
	Title, Number, Set, Name, Finish, Language string
}

// ProductMatcher matches one game's marketplace product records.
type ProductMatcher interface {
	Match(ProductRow) Verdict
}

// marketMatcher is what a game with a marketplace reading supplies: its
// version (ebay-<game>-<n>, a family apart from the house reading's), how
// its listing matcher is built and how its product matcher is made from that
// listing matcher, whose index it reads through. product answers false when
// the Matcher given is not the game's listing matcher.
type marketMatcher struct {
	gameMatcher
	product func(listing Matcher) (ProductMatcher, bool)
}

// marketMatchers are the games with a marketplace reading. A game joins with
// its version and both constructors; it must have a title matcher too. It
// joins here, in the literal: the -update-ebay-<game> test flags are made from
// this map when the package's variables are, before any init function runs.
var marketMatchers = map[matcher.Game]marketMatcher{
	matcher.GamePokemon: {
		gameMatcher: gameMatcher{PokemonMarketVersion, func(b *matcher.Backend) (Matcher, error) {
			p, err := NewPokemon(b)
			if err != nil {
				return nil, err
			}
			return NewPokemonMarket(p)
		}},
		product: func(listing Matcher) (ProductMatcher, bool) {
			market, ok := listing.(*PokemonMarket)
			if !ok {
				return nil, false
			}
			return NewPokemonMarketProduct(market), true
		},
	},
}

// MarketplaceGames answers the games with a marketplace reading, sorted.
func MarketplaceGames() []matcher.Game {
	return slices.Sorted(maps.Keys(marketMatchers))
}

// MarketplaceVersion answers a game's marketplace matcher version, "" for a
// game with none.
func MarketplaceVersion(game matcher.Game) string {
	return marketMatchers[game].version
}

// NewMarketplace builds a game's matcher for marketplace listing titles from
// its catalog.
func NewMarketplace(game matcher.Game, b *matcher.Backend) (Matcher, error) {
	known, found := marketMatchers[game]
	if !found {
		return nil, fmt.Errorf("%s has no marketplace reading", game)
	}
	return known.build(b)
}

// NewMarketplaceProduct makes a game's matcher for marketplace product
// records from its listing matcher, the one NewMarketplace built for the
// game: the two read through one index of the catalog. A listing matcher of
// another sort is an error.
func NewMarketplaceProduct(game matcher.Game, listing Matcher) (ProductMatcher, error) {
	known, found := marketMatchers[game]
	if !found {
		return nil, fmt.Errorf("%s has no marketplace reading", game)
	}
	products, ok := known.product(listing)
	if !ok {
		return nil, fmt.Errorf("%s: a %T is not its marketplace listing matcher", game, listing)
	}
	return products, nil
}
