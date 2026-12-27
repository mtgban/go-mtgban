package testrules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/vocabulary"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// pathOfCall finds a call to vocabulary.PathOf.
var pathOfCall = regexp.MustCompile(`\bPathOf\(`)

// ciJob reads a job's one datastore variable and the go test line under it.
var ciJob = regexp.MustCompile(`(?m)^\s+([A-Z]+_PATH): .*\n\s+run: \|\n\s+go test (.*) -v$`)

// TestEveryGatedSuiteRunsUnderItsDatastore fails a package that reads a
// game's datastore variable, by name, through vocabulary.PathOf, or by
// handing the game to gametest.Backend, when the ci.yml job exporting it does
// not run that package - otherwise the gated test just skips there forever
// with CI green. Every vocabulary.Games variable must also have matched ciJob, since
// a differently-shaped job would otherwise drop out of jobs silently and
// disable this very check for whatever it gates.
func TestEveryGatedSuiteRunsUnderItsDatastore(t *testing.T) {
	root := moduleRoot(t)
	ci, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	jobs := map[string][]string{}
	for _, m := range ciJob.FindAllStringSubmatch(string(ci), -1) {
		jobs[m[1]] = strings.Fields(m[2])
	}
	for _, env := range vocabulary.Games {
		if _, ok := jobs[env]; !ok {
			t.Errorf("no ci.yml job's go test line parsed for %s: either no job exports it, or its run block does not match ciJob's single-command shape", env)
		}
	}

	runs := func(pkg string, patterns []string) bool {
		for _, p := range patterns {
			dir := strings.TrimSuffix(strings.TrimPrefix(p, "./"), "/...")
			if pkg == dir || strings.HasPrefix(pkg, dir+"/") {
				return true
			}
		}
		return false
	}
	fset := token.NewFileSet()
	parsed := map[string][]*ast.File{}

	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Skip what the go tool itself skips below the root for ./... - a
		// dot- or underscore-prefixed name, or testdata - so a stray checkout
		// under e.g. .claude/worktrees never reaches this walk.
		name := d.Name()
		if path != root && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		pkg, _ := filepath.Rel(root, filepath.Dir(path))
		file, err := parser.ParseFile(fset, path, body, 0)
		if err != nil {
			return err
		}
		parsed[pkg] = append(parsed[pkg], file)
		// PathOf reads whichever game's variable it is asked for, so a
		// suite calling it reads every one.
		readsAll := pathOfCall.Match(body)
		for env, patterns := range jobs {
			if !readsAll && !strings.Contains(string(body), `"`+env+`"`) {
				continue
			}
			if !runs(pkg, patterns) {
				rel, _ := filepath.Rel(root, path)
				t.Errorf("%s reads %s, but the ci.yml job exporting it does not run ./%s/...", rel, env, pkg)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for pkg, files := range parsed {
		for game := range backendGames(files) {
			// Magic's job runs every package.
			if game == matcher.GameMagic {
				continue
			}
			env := vocabulary.Games[game]
			if !runs(pkg, jobs[env]) {
				t.Errorf("%s hands %s to gametest.Backend, but the ci.yml job exporting %s does not run ./%s/...", pkg, game, env, pkg)
			}
		}
	}
}

// TestEveryTitleGameRunsTheGradersPackage fails when the ci.yml job of a game
// with a title matcher does not run ./gradermatch/..., whose golden table of
// the game needs that job's datastore, or when the job running
// ./cmd/auctionmatch/... does not run ./cmd/gradermatch/... beside it.
func TestEveryTitleGameRunsTheGradersPackage(t *testing.T) {
	ci, err := os.ReadFile(filepath.Join(moduleRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	jobs := map[string][]string{}
	// ciJob expects LF, which a Windows checkout does not have.
	for _, m := range ciJob.FindAllStringSubmatch(strings.ReplaceAll(string(ci), "\r\n", "\n"), -1) {
		jobs[m[1]] = strings.Fields(m[2])
	}
	for _, game := range slabtitle.Games() {
		// Magic's job runs every package.
		if game == matcher.GameMagic {
			continue
		}
		env := vocabulary.Games[game]
		if !slices.Contains(jobs[env], "./gradermatch/...") {
			t.Errorf("the ci.yml job exporting %s (%s) does not run ./gradermatch/...", env, game)
		}
	}
	for env, patterns := range jobs {
		if slices.Contains(patterns, "./cmd/auctionmatch/...") && !slices.Contains(patterns, "./cmd/gradermatch/...") {
			t.Errorf("the ci.yml job exporting %s runs ./cmd/auctionmatch/... but not ./cmd/gradermatch/...", env)
		}
	}
}

// backendGames answers the games a package's tests hand to gametest.Backend,
// directly or through a helper of the package's own that reaches it. A game
// passed through a table field rather than named at the call counts every
// game the calling function's literals name.
func backendGames(files []*ast.File) map[matcher.Game]bool {
	reaches := map[string]bool{"gametest.Backend": true}
	for grown := true; grown; {
		grown = false
		for _, file := range files {
			for _, decl := range file.Decls {
				fn, isFunc := decl.(*ast.FuncDecl)
				if !isFunc || fn.Body == nil || reaches[fn.Name.Name] {
					continue
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					call, isCall := n.(*ast.CallExpr)
					if isCall && reaches[calleeName(call.Fun)] {
						reaches[fn.Name.Name] = true
						grown = true
					}
					return true
				})
			}
		}
	}

	games := map[matcher.Game]bool{}
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, isFunc := decl.(*ast.FuncDecl)
			if !isFunc || fn.Body == nil {
				continue
			}
			inLiterals := map[matcher.Game]bool{}
			viaField := false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CompositeLit:
					for _, elt := range n.Elts {
						kv, isKV := elt.(*ast.KeyValueExpr)
						if isKV {
							elt = kv.Value
						}
						game, ok := gameConstant(elt)
						if ok {
							inLiterals[game] = true
						}
					}
				case *ast.CallExpr:
					if !reaches[calleeName(n.Fun)] {
						return true
					}
					for _, arg := range n.Args {
						game, ok := gameConstant(arg)
						if ok {
							games[game] = true
							continue
						}
						name := callName(arg)
						if name != "" && !strings.HasPrefix(name, "matcher.") {
							viaField = true
						}
					}
				}
				return true
			})
			if viaField {
				maps.Copy(games, inLiterals)
			}
		}
	}
	return games
}

// calleeName names a call's function: pkg.Fn, or a function of the package's
// own, generic instances included.
func calleeName(fun ast.Expr) string {
	switch f := fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.IndexExpr:
		return calleeName(f.X)
	case *ast.IndexListExpr:
		return calleeName(f.X)
	}
	return callName(fun)
}

// gameConstant reads a matcher.Game<X> naming a game with a datastore
// variable.
func gameConstant(expr ast.Expr) (matcher.Game, bool) {
	name, found := strings.CutPrefix(callName(expr), "matcher.Game")
	if !found {
		return "", false
	}
	game := matcher.Game(strings.ToLower(name))
	_, ok := vocabulary.Games[game]
	return game, ok
}
