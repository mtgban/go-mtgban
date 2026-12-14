package starcitygames

import "testing"

// TestEveryGameHasAResolver keeps the resolver table in step with the games
// the scrapers register for, whose catalog products would otherwise all be
// skipped as unsupported.
func TestEveryGameHasAResolver(t *testing.T) {
	for _, game := range starcitygamesGames {
		id, found := scgGames[game]
		if !found {
			t.Errorf("%s has no id in scgGames", game)
			continue
		}
		_, found = catalogResolvers[id]
		if !found {
			t.Errorf("%s has no resolver in catalogResolvers", game)
		}
	}
}
