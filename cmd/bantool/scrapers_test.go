package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// TestCardmarketNeedsItsBridge pins that a Cardmarket target Cardmarket cannot
// identify on its own refuses to be built without the CardTrader bridge, all
// three scrapers alike - sealed, singles, and the live-listing market.
//
// The scraper can price by name where the bridge is missing, and that is the
// weaker answer, not the same one: the bridge settles a product by an id both
// catalogs carry, while a name reaches about half of what each datastore holds
// and reaches it on a spelling. A run that quietly delivered the weaker answer
// would be a run nobody was told about, so the failure is loud instead -
// scraperResources returning an error ends the run.
func TestCardmarketNeedsItsBridge(t *testing.T) {
	t.Setenv("CARDTRADER_TOKEN_BEARER", "")
	// The singles and market scrapers read their catalog before they ask for
	// the bridge, so the catalog has to be there for the bridge to be what
	// is missing.
	catalog := filepath.Join(t.TempDir(), "catalog.json")
	err := os.WriteFile(catalog, []byte(`{"data":{"products":{"1":{"expansionId":1,"name":"Blue-Eyes White Dragon"}}}}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CARDMARKET_CATALOG_PATH", catalog)

	_, err = scraperResources(&matcher.Backend{Game: matcher.GamePokemon}, "cardmarket_sealed")
	if err == nil || !strings.Contains(err.Error(), "CARDTRADER_TOKEN_BEARER") {
		t.Errorf("sealed was built without a bridge: %v", err)
	}
	_, err = scraperResources(&matcher.Backend{Game: matcher.GameYuGiOh}, "cardmarket")
	if err == nil || !strings.Contains(err.Error(), "CARDTRADER_TOKEN_BEARER") {
		t.Errorf("singles was built without a bridge: %v", err)
	}
	_, err = scraperResources(&matcher.Backend{Game: matcher.GameYuGiOh}, "cardmarket_market")
	if err == nil || !strings.Contains(err.Error(), "CARDTRADER_TOKEN_BEARER") {
		t.Errorf("market was built without a bridge: %v", err)
	}
	for _, game := range []matcher.Game{matcher.GameOnePiece, matcher.GameGundam} {
		for _, store := range []string{"cardmarket", "cardmarket_market"} {
			_, err = scraperResources(&matcher.Backend{Game: game}, store)
			if err == nil || !strings.Contains(err.Error(), "CARDTRADER_TOKEN_BEARER") {
				t.Errorf("%s %s was built without a bridge: %v", game, store, err)
			}
		}
	}
	// Riftbound and Lorcana are named by the catalog, so they go ahead.
	for _, game := range []matcher.Game{matcher.GameRiftbound, matcher.GameLorcana} {
		for _, store := range []string{"cardmarket", "cardmarket_market"} {
			_, err = scraperResources(&matcher.Backend{Game: game}, store)
			if err != nil {
				t.Errorf("%s %s refused without a bridge: %v", game, store, err)
			}
		}
	}
}

// TestEveryScraperInfoSetsAFamily reads every scraper's Info in the tree, so
// a store whose Info names no Family fails here rather than in NewScraper on
// its first scheduled run.
func TestEveryScraperInfoSetsAFamily(t *testing.T) {
	fset := token.NewFileSet()
	checked := 0
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata") && path != "../.." {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Name.Name != "Info" || !returnsScraperInfo(fn) {
				continue
			}
			checked++
			if !setsFamily(fn.Body) {
				t.Errorf("%s: %s sets no Family", fset.Position(fn.Pos()), fn.Name.Name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("found no scraper Info to check")
	}
}

// returnsScraperInfo reports whether fn returns a mtgban.ScraperInfo alone.
func returnsScraperInfo(fn *ast.FuncDecl) bool {
	results := fn.Type.Results
	if results == nil || len(results.List) != 1 {
		return false
	}
	sel, ok := results.List[0].Type.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "mtgban" && sel.Sel.Name == "ScraperInfo"
}

// setsFamily reports whether body assigns a Family field.
func setsFamily(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok {
			return !found
		}
		for _, lhs := range assign.Lhs {
			sel, ok := lhs.(*ast.SelectorExpr)
			if ok && sel.Sel.Name == "Family" {
				found = true
			}
		}
		return !found
	})
	return found
}
