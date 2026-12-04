package magic

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// packageDecls answers the declarations of every non-test file of the
// package. parser.ParseDir is deprecated, so the files are listed here.
func packageDecls(t *testing.T) []ast.Decl {
	t.Helper()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fileSet := token.NewFileSet()
	var decls []ast.Decl
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fileSet, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		decls = append(decls, file.Decls...)
	}
	return decls
}

// constantValues answers the string constants the package declares whose
// name opens with the prefix, by name; a constant set to another constant
// takes its value.
func constantValues(t *testing.T, prefix string) map[string]string {
	t.Helper()
	values, aliases := map[string]string{}, map[string]string{}
	for _, decl := range packageDecls(t) {
		general, ok := decl.(*ast.GenDecl)
		if !ok || general.Tok != token.CONST {
			continue
		}
		for _, spec := range general.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Values) != len(value.Names) {
				continue
			}
			for i, name := range value.Names {
				switch expr := value.Values[i].(type) {
				case *ast.BasicLit:
					values[name.Name], _ = strconv.Unquote(expr.Value)
				case *ast.Ident:
					aliases[name.Name] = expr.Name
				}
			}
		}
	}
	for name, other := range aliases {
		values[name] = values[other]
	}
	out := map[string]string{}
	for name, value := range values {
		if strings.HasPrefix(name, prefix) {
			out[name] = value
		}
	}
	return out
}

// Every PromoType constant is among PromoTypes, and every FrameEffect
// constant among FrameEffects, so a constant added alone fails here.
func TestVocabularyHoldsEveryConstant(t *testing.T) {
	for prefix, known := range map[string][]string{"PromoType": PromoTypes(), "FrameEffect": FrameEffects()} {
		constants := constantValues(t, prefix)
		if len(constants) == 0 {
			t.Errorf("the package declares no %s constant", prefix)
		}
		for name, value := range constants {
			if !slices.Contains(known, value) {
				t.Errorf("%s = %q is not in the list of %s values", name, value, prefix)
			}
		}
	}
	if !slices.IsSorted(FrameEffects()) {
		t.Errorf("FrameEffects is not sorted: %v", FrameEffects())
	}
}
