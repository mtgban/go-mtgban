package mtgban

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// SealedCatalog describes a store whose sealed catalog can be matched to a
// datastore, for a tool that collects the store's product ids.
type SealedCatalog struct {
	// IDName is the identifier a sealed product carries the store's id under.
	IDName string
	// Numeric is true when the store's ids are positive whole numbers.
	Numeric bool
	// Complete is true when matching reads the store's whole catalog, so an
	// id missing from the answer is one the store dropped. A store searched
	// in parts, or listing only what it stocks, is not complete.
	Complete bool
}

// SealedMatcher places every product of a store's sealed catalog for b's
// game, pricing nothing. An answer that came back short is an error.
type SealedMatcher func(ctx context.Context, b *matcher.Backend, opts Options) ([]SealedMatch, error)

type sealedRegistration struct {
	catalog SealedCatalog
	games   []matcher.Game
	match   SealedMatcher
}

var registeredCatalogs []sealedRegistration

// RegisterSealedCatalog files the sealed catalog of a scraper already
// registered under name, for that scraper's games but Magic, whose sealed
// product is placed by id alone. A scraper package calls it from init, after
// Register. An id name registered twice panics.
func RegisterSealedCatalog(name string, catalog SealedCatalog, match SealedMatcher) {
	if match == nil {
		panic("mtgban: RegisterSealedCatalog matcher is nil for " + name)
	}
	if catalog.IDName == "" || catalog.IDName == "tcgplayerProductId" {
		panic(fmt.Sprintf("mtgban: RegisterSealedCatalog called with id name %q for %s", catalog.IDName, name))
	}
	for _, reg := range registeredCatalogs {
		if reg.catalog.IDName == catalog.IDName {
			panic("mtgban: RegisterSealedCatalog called twice for " + catalog.IDName)
		}
	}
	var games []matcher.Game
	for _, reg := range registeredScrapers {
		if reg.name == name {
			games = append(games, reg.games...)
		}
	}
	games = slices.DeleteFunc(games, func(game matcher.Game) bool { return game == matcher.GameMagic })
	if len(games) == 0 {
		panic("mtgban: RegisterSealedCatalog found no games registered for " + name)
	}
	registeredCatalogs = append(registeredCatalogs, sealedRegistration{catalog: catalog, games: games, match: match})
}

// SealedCatalogs lists the sealed catalogs registered for a game, sorted by
// id name.
func SealedCatalogs(game matcher.Game) []SealedCatalog {
	var catalogs []SealedCatalog
	for _, reg := range registeredCatalogs {
		if slices.Contains(reg.games, game) {
			catalogs = append(catalogs, reg.catalog)
		}
	}
	slices.SortFunc(catalogs, func(a, b SealedCatalog) int { return strings.Compare(a.IDName, b.IDName) })
	return catalogs
}

// MatchSealedCatalog asks the store registered under idName where it places
// its sealed catalog in the datastore. It takes the options NewScraper does,
// for the secrets and resources the store needs.
func MatchSealedCatalog(ctx context.Context, b *matcher.Backend, idName string, opts ...Option) ([]SealedMatch, error) {
	if b == nil {
		return nil, errors.New("mtgban: MatchSealedCatalog needs a datastore")
	}
	for _, reg := range registeredCatalogs {
		if reg.catalog.IDName != idName || !slices.Contains(reg.games, b.Game) {
			continue
		}
		var options Options
		for _, opt := range opts {
			opt.apply(&options)
		}
		return reg.match(ctx, b, options)
	}
	return nil, fmt.Errorf("mtgban: no sealed catalog under %q for %q", idName, b.Game)
}
