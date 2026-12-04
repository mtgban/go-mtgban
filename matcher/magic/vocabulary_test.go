package magic

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// constantValues answers the string constants mtgjson.go declares whose
// name opens with the prefix, by name; a constant set to another constant
// of the file takes its value.
func constantValues(t *testing.T, prefix string) map[string]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "mtgjson.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	values, aliases := map[string]string{}, map[string]string{}
	for _, decl := range file.Decls {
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
			t.Errorf("mtgjson.go declares no %s constant", prefix)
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
